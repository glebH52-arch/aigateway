package polza

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"aigateway/internal/models"
)

func (p *Provider) ListModels(ctx context.Context) ([]models.ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	source, err := p.fetchModels(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]models.ModelInfo, 0, len(source))
	for _, item := range source {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		modelInfo, err := p.toModelInfo(item)
		if err != nil {
			return nil, err
		}
		result = append(result, modelInfo)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (p *Provider) fetchModels(ctx context.Context) ([]model, error) {
	if p == nil || p.client == nil {
		return nil, fmt.Errorf("Polza HTTP client is required")
	}
	address, err := url.Parse(strings.TrimRight(p.baseURL, "/") + "/models")
	if err != nil {
		return nil, fmt.Errorf("create Polza models URL: %w", err)
	}
	query := address.Query()
	query.Set("include_providers", "true")
	query.Set("include_capabilities", "true")
	address.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create Polza models request: %w", err)
	}
	if p.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Accept-Language", "ru")
	response, err := p.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch Polza models: %w", err)
	}
	responseErr := &responseError{
		HTTPStatus: response.StatusCode,
		RetryAfter: response.Header.Get("Retry-After"),
	}
	if response.Body == nil {
		responseErr.Cause = fmt.Errorf("models response body is nil")
		return nil, responseErr
	}
	defer response.Body.Close()

	var result *modelResponse
	decoder := json.NewDecoder(response.Body)
	if err := decoder.Decode(&result); err != nil {
		responseErr.Cause = fmt.Errorf("decode Polza models: %w", err)
		return nil, responseErr
	}
	if result == nil {
		responseErr.Cause = fmt.Errorf("models response is null")
		return nil, responseErr
	}
	responseErr.TraceID = result.TraceID
	responseErr.APIError = result.Error
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			responseErr.Cause = fmt.Errorf("models response contains more than one JSON value")
		} else {
			responseErr.Cause = fmt.Errorf("read end of models response: %w", err)
		}
		return nil, responseErr
	}
	if result.Error != nil || response.StatusCode != http.StatusOK {
		return nil, responseErr
	}
	if result.Data == nil {
		responseErr.Cause = fmt.Errorf("models response must contain a data array")
		return nil, responseErr
	}
	return result.Data, nil
}

func (p *Provider) toModelInfo(source model) (models.ModelInfo, error) {
	if strings.TrimSpace(source.ID) == "" {
		return models.ModelInfo{}, fmt.Errorf("Polza catalog model has no ID")
	}
	result := models.ModelInfo{
		Provider:     p.Name(),
		ModelID:      source.ID,
		DisplayName:  source.Name,
		Capabilities: &models.ModelCapabilities{},
	}
	if source.Architecture != nil && source.Architecture.OutputModalities != nil {
		supported := slices.Contains(source.Architecture.OutputModalities, "text")
		result.Capabilities.TextGeneration = &supported
	}
	if source.TopProvider == nil {
		return result, nil
	}
	top := source.TopProvider
	result.ContextWindowTokens = top.ContextLength
	result.MaxOutputTokens = top.MaxCompletionTokens
	if top.Capabilities != nil && top.Capabilities.JSONSchemaStrict != nil {
		switch top.Capabilities.JSONSchemaStrict.Status {
		case "supported":
			supported := true
			result.Capabilities.JSONSchema = &supported
		case "rejected", "ignored":
			supported := false
			result.Capabilities.JSONSchema = &supported
		}
	}
	if top.Pricing == nil {
		return result, nil
	}
	pricing := top.Pricing
	for _, price := range []*string{pricing.PromptPerMillion, pricing.CompletionPerMillion} {
		if price != nil {
			if _, err := parseAmount(*price); err != nil {
				return models.ModelInfo{}, fmt.Errorf("convert Polza model %q price: %w", source.ID, err)
			}
		}
	}
	if pricing.PromptPerMillion == nil && pricing.CompletionPerMillion == nil {
		return result, nil
	}
	if pricing.Currency != "" && pricing.Currency != "RUB" {
		return models.ModelInfo{}, fmt.Errorf("unexpected Polza model %q pricing currency %q", source.ID, pricing.Currency)
	}
	result.Pricing = &models.ModelPricing{
		InputPerMillionTokens:  pricing.PromptPerMillion,
		OutputPerMillionTokens: pricing.CompletionPerMillion,
		Currency:               "RUB",
	}
	return result, nil
}

func parseAmount(raw string) (*big.Rat, error) {
	if !json.Valid([]byte(raw)) {
		return nil, fmt.Errorf("invalid decimal amount %q", raw)
	}
	amount, ok := new(big.Rat).SetString(raw)
	if !ok || amount.Sign() < 0 {
		return nil, fmt.Errorf("invalid non-negative amount %q", raw)
	}
	return amount, nil
}
