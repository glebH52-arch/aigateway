package generation

import (
	"context"
	"errors"
	"strings"
	"time"

	"aigateway/internal/gatewayerr"
	"aigateway/internal/models"
	"aigateway/internal/provider"
	"aigateway/internal/structuredoutput"
)

func Run(ctx context.Context, adapter provider.Provider, request models.GenerateRequest) (result models.GenerateResponse, err error) {
	started := time.Now()
	defer func() {
		result.Duration = time.Since(started)
	}()

	if err := ctx.Err(); err != nil {
		return result, err
	}
	if adapter == nil {
		return result, &gatewayerr.Error{
			Code:    gatewayerr.Internal,
			Message: "provider adapter is required",
		}
	}
	if strings.TrimSpace(request.Provider) == "" {
		return result, &gatewayerr.Error{
			Code:    gatewayerr.InvalidArgument,
			Field:   "provider",
			Message: "provider is required",
		}
	}
	if request.Provider != adapter.Name() {
		return result, &gatewayerr.Error{
			Code:    gatewayerr.Internal,
			Message: "selected adapter does not match request provider",
		}
	}
	if strings.TrimSpace(request.Model) == "" {
		return result, &gatewayerr.Error{
			Code:    gatewayerr.InvalidArgument,
			Field:   "model",
			Message: "model is required",
		}
	}
	if len(request.Messages) == 0 {
		return result, &gatewayerr.Error{
			Code:    gatewayerr.InvalidArgument,
			Field:   "messages",
			Message: "messages must not be empty",
		}
	}
	if request.Limits != nil {
		if request.Limits.MaxTotalTokens != nil {
			return result, &gatewayerr.Error{
				Code:    gatewayerr.Unsupported,
				Field:   "limits.max_total_tokens",
				Message: "total token limit is not implemented yet",
			}
		}
		if request.Limits.MaxCost != nil {
			return result, &gatewayerr.Error{
				Code:    gatewayerr.Unsupported,
				Field:   "limits.max_cost",
				Message: "cost limit is not implemented yet",
			}
		}
		if request.Limits.MaxOutputTokens != nil && *request.Limits.MaxOutputTokens == 0 {
			return result, &gatewayerr.Error{
				Code:    gatewayerr.InvalidArgument,
				Field:   "limits.max_output_tokens",
				Message: "max_output_tokens must be greater than zero",
			}
		}
	}

	var schema *structuredoutput.Schema
	if request.JSONSchema != nil {
		schema, err = structuredoutput.Compile(*request.JSONSchema)
		if err != nil {
			return result, &gatewayerr.Error{
				Code:    gatewayerr.InvalidArgument,
				Field:   "json_schema",
				Message: "invalid JSON schema",
				Cause:   err,
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}

	result, generationErr := adapter.Generate(ctx, request)
	result.Status = models.GenerationStatusUnspecified
	result.StructuredJSON = nil
	result.ValidationErrors = nil

	var finishErr *provider.FinishReasonError
	truncated := errors.As(generationErr, &finishErr) && finishErr.Reason == "length"
	if generationErr != nil && !truncated {
		return result, generationErr
	}
	if err := ctx.Err(); err != nil {
		return result, errors.Join(generationErr, err)
	}

	if schema != nil {
		validationErrors, validationErr := schema.Validate(result.RawText)
		if validationErr != nil {
			return result, errors.Join(generationErr, validationErr)
		}
		if err := ctx.Err(); err != nil {
			return result, errors.Join(generationErr, err)
		}
		if len(validationErrors) > 0 {
			result.Status = models.GenerationStatusInvalidStructuredOutput
			result.ValidationErrors = validationErrors
			return result, nil
		}
		if generationErr == nil {
			structuredJSON := result.RawText
			result.StructuredJSON = &structuredJSON
		}
	}
	if generationErr != nil {
		return result, generationErr
	}
	result.Status = models.GenerationStatusSucceeded
	return result, nil
}
