package models

type GenerationLimits struct {
	MaxOutputTokens *uint64
	MaxTotalTokens  *uint64
	MaxCost         *CostLimit
}
