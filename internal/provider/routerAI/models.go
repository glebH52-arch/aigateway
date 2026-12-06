package routerai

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

func (o *Provider) fetchModels(ctx context.Context) ([]model, error) {
	url := strings.TrimRight(o.baseURL, "/") + "/models"

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

	if err != nil {
		return nil, fmt.Errorf("create RouterAi models request: %w", err)
	}

	request.Header.Set("Accept", "application/json")

	response, err := o.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch RouterAi  models: %w", err)
	}
	defer response.Body.Close()

	responseErr := &chatResponseError{HTTPStatus: response.StatusCode, RetryAfter: response.Header.Get("Retry-After")}
	if response.StatusCode != http.StatusOK {
		return nil, responseErr
	}
	var result *modelResponse
	decoder := json.NewDecoder(response.Body)
	if err := decoder.Decode(&result); err != nil {
		responseErr.Cause = fmt.Errorf("decode RouterAI models: %w", err)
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

	capabilities := &models.ModelCapabilities{}

	if source.Architecture != nil &&
		source.Architecture.OutputModalities != nil {
		supported := slices.Contains(
			source.Architecture.OutputModalities,
			"text",
		)
		capabilities.TextGeneration = &supported
	}

	if source.SupportedParameters != nil {
		supported := slices.Contains(
			source.SupportedParameters,
			"structured_outputs",
		)
		capabilities.JSONSchema = &supported
	}

	result.Capabilities = capabilities

	if source.Pricing == nil || source.PricingUnits == nil {
		return result, nil
	}

	inputPrice, err := pricePerMillion(
		source.Pricing.Prompt,
		source.PricingUnits.Prompt,
	)
	if err != nil {
		return models.ModelInfo{}, fmt.Errorf(
			"convert RouterAI model %q input price: %w",
			source.ID, err,
		)
	}

	outputPrice, err := pricePerMillion(
		source.Pricing.Completion,
		source.PricingUnits.Completion,
	)
	if err != nil {
		return models.ModelInfo{}, fmt.Errorf(
			"convert RouterAI model %q output price: %w",
			source.ID, err,
		)
	}

	if inputPrice != nil || outputPrice != nil {
		result.Pricing = &models.ModelPricing{
			InputPerMillionTokens:  inputPrice,
			OutputPerMillionTokens: outputPrice,
			Currency:               "RUB",
		}
	}
	return result, nil
}

func pricePerMillion(value *json.Number, unit string) (*string, error) {
	if value == nil || unit != "token" {
		return nil, nil
	}

	raw := value.String()
	if !json.Valid([]byte(raw)) {
		return nil, fmt.Errorf("invalid decimal price %q", raw)
	}

	price, ok := new(big.Rat).SetString(raw)
	if !ok || price.Sign() < 0 {
		return nil, fmt.Errorf("invalid non-negative price %q", raw)
	}

	price.Mul(price, big.NewRat(1_000_000, 1))

	precision, exact := price.FloatPrec()
	if !exact {
		return nil, fmt.Errorf(
			"price %q cannot be represented as an exact decimal",
			raw,
		)
	}

	result := price.FloatString(precision)
	return &result, nil
}

func (o *Provider) ListModels(ctx context.Context) ([]models.ModelInfo, error) {
	source, err := o.fetchModels(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]models.ModelInfo, 0, len(source))

	for _, item := range source {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		modelInfo, err := o.toModelInfo(item)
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
