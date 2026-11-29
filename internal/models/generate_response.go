package models

import "time"

type GenerateResponse struct {
	RawText          string
	StructuredJSON   *string
	Usage            *TokenUsage
	Cost             *RequestCost
	Citations        []Citation
	Duration         time.Duration
	Status           GenerationStatus
	ValidationErrors []ValidationError
}
