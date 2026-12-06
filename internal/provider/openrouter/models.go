package openrouter

import (
	"aigateway/internal/models"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"slices"
	"strings"
)

func (o *Provider) ListModels(ctx context.Context) ([]models.ModelInfo, error) {
	result, err := o.fetchModels(ctx)
	if err != nil {
		return nil, err
	}
	listResult := make([]models.ModelInfo, 0, len(result))

	for _, m := range result {
		model, err := o.toModelInfo(m)
		if err != nil {
			return nil, err
		}
		listResult = append(listResult, model)
	}
	return listResult, nil
}

func (o *Provider) fetchModels(ctx context.Context) ([]model, error) {
	url := strings.TrimRight(o.baseURL, "/") + "/models"

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create OpenRouter models request: %w", err)
	}

	request.Header.Set("Authorization", "Bearer "+o.apiKey)
	request.Header.Set("Accept", "application/json")

	response, err := o.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch OpenRouter models: %w", err)
	}
	defer response.Body.Close()

	responseErr := &chatResponseError{HTTPStatus: response.StatusCode, RetryAfter: response.Header.Get("Retry-After")}
	if response.StatusCode != http.StatusOK {
		return nil, responseErr
	}
	var result *modelResponse
	decoder := json.NewDecoder(response.Body)
	if err := decoder.Decode(&result); err != nil {
		responseErr.Cause = fmt.Errorf("decode OpenRouter models: %w", err)
		return nil, responseErr
	}
	if result == nil || result.Data == nil {
		responseErr.Cause = fmt.Errorf("models response must contain a data array")
		return nil, responseErr
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		responseErr.Cause = fmt.Errorf("invalid end of models response: %v", err)
		return nil, responseErr
	}

	return result.Data, nil
}

func (o *Provider) toModelInfo(source model) (models.ModelInfo, error) {
	result := models.ModelInfo{
		Provider:            o.Name(),
		ModelID:             source.ID,
		DisplayName:         source.Name,
		ContextWindowTokens: source.ContextLength,
	}

	if source.TopProvider != nil {
		result.MaxOutputTokens = source.TopProvider.MaxCompletionTokens
	}

	capabilities := &models.ModelCapabilities{}
	if source.Architecture != nil && source.Architecture.OutputModalities != nil {
		supported := slices.Contains(source.Architecture.OutputModalities, "text")
		capabilities.TextGeneration = &supported
	}

	if source.SupportedParameters != nil {
		supported := slices.Contains(source.SupportedParameters, "structured_outputs")
		capabilities.JSONSchema = &supported
	}

	result.Capabilities = capabilities

	if source.Pricing == nil {
		return result, nil
	}

	inputPrice, err := pricePerMillion(source.Pricing.Prompt)
	if err != nil {
		return models.ModelInfo{}, fmt.Errorf(
			"convert OpenRouter model %q input price: %w",
			source.ID, err,
		)
	}

	outputPrice, err := pricePerMillion(source.Pricing.Completion)
	if err != nil {
		return models.ModelInfo{}, fmt.Errorf(
			"convert OpenRouter model %q output price: %w",
			source.ID, err,
		)
	}

	result.Pricing = &models.ModelPricing{
		InputPerMillionTokens:  inputPrice,
		OutputPerMillionTokens: outputPrice,
		Currency:               "USD",
	}

	return result, nil

}

func pricePerMillion(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	if *value == "-1" {
		return nil, nil
	}

	if !json.Valid([]byte(*value)) {
		return nil, fmt.Errorf("invalid decimal price %q", *value)
	}

	price, ok := new(big.Rat).SetString(*value)
	if !ok || price.Sign() < 0 {
		return nil, fmt.Errorf("invalid non-negative price %q", *value)
	}

	price.Mul(price, big.NewRat(1_000_000, 1))

	precision, exact := price.FloatPrec()
	if !exact {
		return nil, fmt.Errorf("price %q cannot be represented as an exact decimal", *value)
	}

	result := price.FloatString(precision)
	return &result, nil
}
