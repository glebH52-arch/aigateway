package grpcserver

import (
	aiv1 "aigateway/api/gen/ai/v1"
	"aigateway/internal/gatewayerr"
	"aigateway/internal/models"
	"fmt"

	"google.golang.org/protobuf/types/known/durationpb"
)

func toProtoModelInfo(source models.ModelInfo) *aiv1.ModelInfo {
	v1ModelInfo := &aiv1.ModelInfo{
		Provider:            source.Provider,
		ModelId:             source.ModelID,
		DisplayName:         source.DisplayName,
		ContextWindowTokens: source.ContextWindowTokens,
		MaxOutputTokens:     source.MaxOutputTokens,
	}
	if source.Capabilities != nil {
		v1ModelInfo.Capabilities = &aiv1.ModelCapabilities{
			TextGeneration: source.Capabilities.TextGeneration,
			JsonSchema:     source.Capabilities.JSONSchema,
		}
	}

	if source.Pricing != nil {
		v1ModelInfo.Pricing = &aiv1.ModelPricing{
			InputPerMillionTokens:  source.Pricing.InputPerMillionTokens,
			OutputPerMillionTokens: source.Pricing.OutputPerMillionTokens,
			Currency:               source.Pricing.Currency,
		}
	}

	return v1ModelInfo
}

func fromProtoGenerateRequest(source *aiv1.GenerateRequest) (*models.GenerateRequest, error) {
	if source == nil {
		return nil, &gatewayerr.Error{
			Code:    gatewayerr.InvalidArgument,
			Message: "request must not be nil",
		}
	}
	request := models.GenerateRequest{
		Provider:   source.Provider,
		Model:      source.Model,
		JSONSchema: source.JsonSchema,
	}
	request.Messages = make([]models.Message, 0, len(source.Messages))
	for i, message := range source.Messages {
		if message == nil {
			return nil, &gatewayerr.Error{
				Code:    gatewayerr.InvalidArgument,
				Field:   fmt.Sprintf("messages[%d]", i),
				Message: "message must not be nil",
			}
		}
		request.Messages = append(request.Messages, models.Message{Role: message.Role, Content: message.Content})
	}
	if source.GenerationParams != nil {
		request.GenerationParams = &models.GenerationParams{Temperature: source.GenerationParams.Temperature, TopP: source.GenerationParams.TopP}
	}
	if source.Limits != nil {
		request.Limits = &models.GenerationLimits{MaxOutputTokens: source.Limits.MaxOutputTokens, MaxTotalTokens: source.Limits.MaxTotalTokens}
		if source.Limits.MaxCost != nil {
			request.Limits.MaxCost = &models.CostLimit{
				Amount:   source.Limits.MaxCost.Amount,
				Currency: source.Limits.MaxCost.Currency,
			}
		}
	}
	return &request, nil
}
func toProtoGenerateResponse(source models.GenerateResponse) *aiv1.GenerateResponse {
	response := &aiv1.GenerateResponse{
		RawText:        source.RawText,
		StructuredJson: source.StructuredJSON,
		Duration:       durationpb.New(source.Duration),
	}
	if source.Usage != nil {
		response.Usage = &aiv1.TokenUsage{
			InputTokens:  source.Usage.InputTokens,
			OutputTokens: source.Usage.OutputTokens,
		}
	}
	if source.Cost != nil {
		response.Cost = &aiv1.RequestCost{Amount: source.Cost.Amount, Currency: source.Cost.Currency}
	}
	switch source.Status {
	case models.GenerationStatusSucceeded:
		response.Status = aiv1.GenerationStatus_GENERATION_STATUS_SUCCEEDED
	case models.GenerationStatusInvalidStructuredOutput:
		response.Status = aiv1.GenerationStatus_GENERATION_STATUS_INVALID_STRUCTURED_OUTPUT
	default:
		response.Status = aiv1.GenerationStatus_GENERATION_STATUS_UNSPECIFIED
	}
	response.Citations = make([]*aiv1.Citation, 0, len(source.Citations))

	for _, citation := range source.Citations {
		response.Citations = append(response.Citations, &aiv1.Citation{
			Url:   citation.URL,
			Title: citation.Title,
			Quote: citation.Quote,
		})
	}
	response.ValidationErrors = make([]*aiv1.ValidationError, 0, len(source.ValidationErrors))

	for _, validationError := range source.ValidationErrors {
		response.ValidationErrors = append(
			response.ValidationErrors,
			&aiv1.ValidationError{
				InstancePath: validationError.InstancePath,
				Message:      validationError.Message,
			},
		)
	}
	return response
}
