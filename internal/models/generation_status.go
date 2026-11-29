package models

type GenerationStatus int32

const (
	GenerationStatusUnspecified             GenerationStatus = 0
	GenerationStatusSucceeded               GenerationStatus = 1
	GenerationStatusInvalidStructuredOutput GenerationStatus = 2
)
