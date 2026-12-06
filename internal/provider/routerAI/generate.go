package routerai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"aigateway/internal/models"
	"aigateway/internal/provider"
)

var _ provider.Provider = (*Provider)(nil)

func (p *Provider) Generate(ctx context.Context, source models.GenerateRequest) (result models.GenerateResponse, err error) {
	started := time.Now()
	defer func() {
		result.Duration = time.Since(started)
	}()

	if err := ctx.Err(); err != nil {
		return result, err
	}
	if p == nil || p.client == nil {
		return result, fmt.Errorf("RouterAI HTTP client is required")
	}
	if source.Provider != p.Name() {
		return result, fmt.Errorf("provider must be %q", p.Name())
	}
	if strings.TrimSpace(p.apiKey) == "" {
		return result, fmt.Errorf("RouterAI API key is required")
	}

	request, err := buildChatRequest(source)
	if err != nil {
		return result, err
	}
	response, err := p.sendChatRequest(ctx, request)
	if err != nil {
		return result, err
	}

	decoded, readErr := readChatResponse(response)
	var conversionErr error
	if decoded != nil {
		result, conversionErr = toGenerateResponse(decoded)
	}
	if readErr != nil || conversionErr != nil {
		return result, provider.ClassifyResponse(p.Name(), errors.Join(readErr, conversionErr))
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := checkFinishReason(decoded); err != nil {
		return result, provider.ClassifyResponse(p.Name(), err)
	}
	return result, nil
}

func buildChatRequest(source models.GenerateRequest) (*chatRequest, error) {
	if strings.TrimSpace(source.Model) == "" {
		return nil, fmt.Errorf("model is required")
	}
	if len(source.Messages) == 0 {
		return nil, fmt.Errorf("messages must not be empty")
	}

	request := &chatRequest{
		Model:    source.Model,
		Messages: make([]chatMessage, 0, len(source.Messages)),
		Stream:   false,
	}
	for _, message := range source.Messages {
		request.Messages = append(request.Messages, chatMessage{
			Role:    message.Role,
			Content: message.Content,
		})
	}
	if source.GenerationParams != nil {
		request.Temperature = source.GenerationParams.Temperature
		request.TopP = source.GenerationParams.TopP
	}
	if source.Limits != nil {
		request.MaxCompletionTokens = source.Limits.MaxOutputTokens
	}
	if source.JSONSchema != nil {
		if !json.Valid([]byte(*source.JSONSchema)) {
			return nil, fmt.Errorf("invalid JSON schema: malformed JSON")
		}
		request.ResponseFormat = &chatResponseFormat{
			Type: "json_schema",
			JSONSchema: chatJSONSchema{
				Name:   "result",
				Strict: true,
				Schema: json.RawMessage(*source.JSONSchema),
			},
		}
	}
	return request, nil
}

func (p *Provider) sendChatRequest(ctx context.Context, request *chatRequest) (*http.Response, error) {
	if request == nil {
		return nil, fmt.Errorf("RouterAI chat request is nil")
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("encode RouterAI chat request: %w", err)
	}
	url := strings.TrimRight(p.baseURL, "/") + "/chat/completions"
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create RouterAI chat request: %w", err)
	}
	httpRequest.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")

	response, err := provider.Send(p.client, httpRequest, p.Name())
	if err != nil {
		return nil, err
	}

	return response, nil
}

func readChatResponse(response *http.Response) (*chatResponse, error) {
	if response == nil {
		return nil, fmt.Errorf("RouterAI HTTP response is nil")
	}
	responseErr := &chatResponseError{
		HTTPStatus: response.StatusCode,
		RetryAfter: response.Header.Get("Retry-After"),
	}
	if response.Body == nil {
		responseErr.Cause = fmt.Errorf("response body is nil")
		return nil, responseErr
	}
	defer response.Body.Close()

	var result *chatResponse
	decoder := json.NewDecoder(response.Body)
	if err := decoder.Decode(&result); err != nil {
		responseErr.Cause = fmt.Errorf("decode chat response: %w", err)
		return nil, responseErr
	}
	if result == nil {
		responseErr.Cause = fmt.Errorf("chat response is null")
		return nil, responseErr
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			responseErr.Cause = fmt.Errorf("response contains more than one JSON value")
		} else {
			responseErr.Cause = fmt.Errorf("read end of chat response: %w", err)
		}
		return result, responseErr
	}
	if hasAPIError(result.Error) {
		responseErr.APIError = result.Error
		return result, responseErr
	}
	for _, choice := range result.Choices {
		if hasAPIError(choice.Error) {
			responseErr.APIError = choice.Error
			return result, responseErr
		}
	}
	if response.StatusCode != http.StatusOK {
		return result, responseErr
	}
	if len(result.Choices) == 0 {
		responseErr.Cause = fmt.Errorf("response contains no choices")
		return result, responseErr
	}
	return result, nil
}

func hasAPIError(raw json.RawMessage) bool {
	value := bytes.TrimSpace(raw)
	return len(value) > 0 && !bytes.Equal(value, []byte("null"))
}

func toGenerateResponse(source *chatResponse) (models.GenerateResponse, error) {
	result := models.GenerateResponse{}
	if source == nil {
		return result, fmt.Errorf("RouterAI chat response is nil")
	}
	if len(source.Choices) > 0 && source.Choices[0].Message != nil {
		message := source.Choices[0].Message
		if message.Content != nil {
			result.RawText = *message.Content
		}
		for _, annotation := range message.Annotations {
			if annotation.Type != "url_citation" || annotation.URLCitation == nil {
				continue
			}
			citation := annotation.URLCitation
			result.Citations = append(result.Citations, models.Citation{
				URL:   citation.URL,
				Title: citation.Title,
				Quote: citation.Content,
			})
		}
	}
	if source.Usage == nil {
		return result, nil
	}

	input, inputErr := tokenCount(source.Usage.InputTokens, source.Usage.PromptTokens, "input")
	output, outputErr := tokenCount(source.Usage.OutputTokens, source.Usage.CompletionTokens, "output")
	result.Usage = &models.TokenUsage{InputTokens: input, OutputTokens: output}
	conversionErr := errors.Join(inputErr, outputErr)

	if source.Usage.Cost != nil {
		amount := source.Usage.Cost.String()
		if !json.Valid([]byte(amount)) {
			return result, errors.Join(conversionErr, fmt.Errorf("invalid RouterAI request cost %q", amount))
		}
		cost, ok := new(big.Rat).SetString(amount)
		if !ok || cost.Sign() < 0 {
			return result, errors.Join(conversionErr, fmt.Errorf("invalid non-negative RouterAI request cost %q", amount))
		}
		result.Cost = &models.RequestCost{Amount: amount, Currency: "RUB"}
	}
	return result, conversionErr
}

func tokenCount(documented, compatible *uint64, name string) (*uint64, error) {
	if documented != nil && compatible != nil && *documented != *compatible {
		return nil, fmt.Errorf("conflicting RouterAI %s token counts", name)
	}
	if documented != nil {
		return documented, nil
	}
	return compatible, nil
}

func checkFinishReason(response *chatResponse) error {
	if response == nil || len(response.Choices) != 1 {
		return fmt.Errorf("expected exactly one RouterAI completion")
	}
	choice := response.Choices[0]
	if choice.Message != nil && choice.Message.Refusal != nil && *choice.Message.Refusal != "" {
		return &provider.FinishReasonError{Reason: "refusal"}
	}
	if choice.Message != nil && len(choice.Message.ToolCalls) > 0 {
		return &provider.FinishReasonError{Reason: "tool_calls"}
	}
	if choice.FinishReason == nil || *choice.FinishReason == "" {
		return &provider.FinishReasonError{Reason: "missing"}
	}
	if choice.Message == nil || choice.Message.Content == nil {
		if *choice.FinishReason != "stop" {
			return &provider.FinishReasonError{Reason: *choice.FinishReason}
		}
		return fmt.Errorf("RouterAI completion contains no text message")
	}
	if choice.Message.Role != "assistant" {
		return fmt.Errorf("unexpected RouterAI message role %q", choice.Message.Role)
	}
	if *choice.FinishReason != "stop" {
		return &provider.FinishReasonError{Reason: *choice.FinishReason}
	}
	return nil
}
