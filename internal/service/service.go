package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"aigateway/internal/gatewayerr"
	"aigateway/internal/generation"
	"aigateway/internal/models"
	"aigateway/internal/provider"
)

type Service struct {
	providers map[string]provider.Provider
	retry     provider.RetryConfig
}

func New(adapters ...provider.Provider) (*Service, error) {
	providers := make(map[string]provider.Provider, len(adapters))

	for _, adapter := range adapters {
		if adapter == nil {
			return nil, fmt.Errorf("provider adapter is required")
		}

		name := adapter.Name()
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("provider name is required")
		}

		if _, exists := providers[name]; exists {
			return nil, fmt.Errorf("duplicate provider %q", name)
		}

		providers[name] = adapter
	}

	return &Service{
		providers: providers,
	}, nil
}

func (s *Service) SetRetry(cfg provider.RetryConfig) { s.retry = cfg }

func (s *Service) Generate(ctx context.Context, request models.GenerateRequest) (models.GenerateResponse, error) {
	if err := ctx.Err(); err != nil {
		return models.GenerateResponse{}, err
	}

	if strings.TrimSpace(request.Provider) == "" {
		return models.GenerateResponse{}, &gatewayerr.Error{
			Code:    gatewayerr.InvalidArgument,
			Field:   "provider",
			Message: "provider is required",
		}
	}

	adapter, exists := s.providers[request.Provider]
	if !exists {
		return models.GenerateResponse{}, &gatewayerr.Error{
			Code:    gatewayerr.NotFound,
			Field:   "provider",
			Message: "provider is not registered",
		}
	}

	started := time.Now()
	var result models.GenerateResponse
	err := provider.Retry(ctx, s.retry, func() (err error) { result, err = generation.Run(ctx, adapter, request); return err })
	result.Duration = time.Since(started)
	return result, err
}

func (s *Service) ListModels(ctx context.Context) (models.ListModelResponse, error) {
	if err := ctx.Err(); err != nil {
		return models.ListModelResponse{}, err
	}

	names := make([]string, 0, len(s.providers))
	for name := range s.providers {
		names = append(names, name)
	}
	slices.Sort(names)

	result := models.ListModelResponse{
		Models: make([]models.ModelInfo, 0),
	}

	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return models.ListModelResponse{}, err
		}

		adapter := s.providers[name]

		var providerModels []models.ModelInfo
		err := provider.Retry(ctx, s.retry, func() (err error) {
			providerModels, err = adapter.ListModels(ctx)
			return provider.ClassifyCatalog(name, err)
		})
		if err != nil {
			return models.ListModelResponse{},
				fmt.Errorf("list models from %q: %w", name, err)
		}

		result.Models = append(result.Models, providerModels...)
	}

	if err := ctx.Err(); err != nil {
		return models.ListModelResponse{}, err
	}

	return result, nil
}
