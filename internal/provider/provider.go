package provider

import (
	"aigateway/internal/models"
	"context"
)

type Provider interface {
	Name() string
	Generate(ctx context.Context, request models.GenerateRequest) (models.GenerateResponse, error)
	ListModels(ctx context.Context) ([]models.ModelInfo, error)
}
