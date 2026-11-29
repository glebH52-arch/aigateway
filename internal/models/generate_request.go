package models

type GenerateRequest struct {
	Provider         string
	Model            string
	Messages         []Message
	GenerationParams *GenerationParams
	JSONSchema       *string
	Limits           *GenerationLimits
}
