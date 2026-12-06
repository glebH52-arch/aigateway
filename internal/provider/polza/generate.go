package polza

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
		return result, fmt.Errorf("Polza HTTP client is required")
	}
	if source.Provider != p.Name() {
		return result, fmt.Errorf("provider must be %q", p.Name())
	}
	if strings.TrimSpace(p.apiKey) == "" {
		return result, fmt.Errorf("Polza API key is required")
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
		Provider: chatProviderPreferences{RequireParameters: true, AllowFallbacks: false},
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
		return nil, fmt.Errorf("Polza chat request is nil")
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("encode Polza chat request: %w", err)
	}
	url := strings.TrimRight(p.baseURL, "/") + "/chat/completions"
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create Polza chat request: %w", err)
	}
	httpRequest.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")
	httpRequest.Header.Set("Accept-Language", "ru")

	response, err := provider.Send(p.client, httpRequest, p.Name())
	if err != nil {
		return nil, err
	}

	return response, nil
}

func readChatResponse(response *http.Response) (*chatResponse, error) {
	if response == nil {
		return nil, fmt.Errorf("Polza HTTP response is nil")
	}
	responseErr := &responseError{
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
	responseErr.TraceID = result.TraceID
	responseErr.APIError = result.Error
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			responseErr.Cause = fmt.Errorf("response contains more than one JSON value")
		} else {
			responseErr.Cause = fmt.Errorf("read end of chat response: %w", err)
		}
		return result, responseErr
	}
	if result.Error != nil {
		responseErr.APIError = result.Error
		return result, responseErr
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

func toGenerateResponse(source *chatResponse) (models.GenerateResponse, error) {
	result := models.GenerateResponse{}
	if source == nil {
		return result, fmt.Errorf("Polza chat response is nil")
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

	result.Usage = &models.TokenUsage{
		InputTokens:  source.Usage.PromptTokens,
		OutputTokens: source.Usage.CompletionTokens,
	}
	cost, err := requestCost(source.Usage)
	if err != nil {
		return result, err
	}
	result.Cost = cost
	return result, nil
}

// cost_rub и cost — синонимы: сравниваем числа, а не их строковое оформление.
func requestCost(usage *chatUsage) (*models.RequestCost, error) {
	if usage == nil {
		return nil, nil
	}
	var selected *json.Number
	var selectedAmount *big.Rat
	for _, value := range []*json.Number{usage.CostRUB, usage.Cost} {
		if value == nil {
			continue
		}
		amount, err := parseAmount(value.String())
		if err != nil {
			return nil, fmt.Errorf("invalid Polza request cost: %w", err)
		}
		if selectedAmount != nil && selectedAmount.Cmp(amount) != 0 {
			return nil, fmt.Errorf("conflicting Polza cost_rub and cost")
		}
		if selected == nil {
			selected = value
			selectedAmount = amount
		}
	}
	if selected == nil {
		return nil, nil
	}
	return &models.RequestCost{Amount: selected.String(), Currency: "RUB"}, nil
}

func checkFinishReason(response *chatResponse) error {
	if response == nil || len(response.Choices) != 1 {
		return fmt.Errorf("expected exactly one Polza completion")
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
		return fmt.Errorf("Polza completion contains no text message")
	}
	if choice.Message.Role != "assistant" {
		return fmt.Errorf("unexpected Polza message role %q", choice.Message.Role)
	}
	if *choice.FinishReason != "stop" {
		return &provider.FinishReasonError{Reason: *choice.FinishReason}
	}
	return nil
}
