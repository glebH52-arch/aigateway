package models

type ModelInfo struct {
	Provider            string
	ModelID             string
	DisplayName         string
	ContextWindowTokens *uint64
	MaxOutputTokens     *uint64
	Capabilities        *ModelCapabilities
	Pricing             *ModelPricing
}
