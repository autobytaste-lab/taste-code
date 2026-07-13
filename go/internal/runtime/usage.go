// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ModelPricing holds per-million-token pricing for cost estimation across Anthropic models (Sonnet 3.5/4, Opus, Haiku) with input/output/cache-hit breakdowns used by the telemetry system.
package runtime

import (
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ModelPricing holds per-million-token pricing for cost estimation.
type ModelPricing struct {
	InputCostPerMillion         float64
	OutputCostPerMillion        float64
	CacheCreationCostPerMillion float64
	CacheReadCostPerMillion     float64
}

// DefaultSonnetTier returns the default pricing for Claude Sonnet models.
func DefaultSonnetTier() ModelPricing {
	return ModelPricing{
		InputCostPerMillion:         15.0,
		OutputCostPerMillion:        75.0,
		CacheCreationCostPerMillion: 18.75,
		CacheReadCostPerMillion:     1.5,
	}
}

// UsageCostEstimate holds the estimated dollar cost for a token usage sample.
type UsageCostEstimate struct {
	InputCostUSD         float64
	OutputCostUSD        float64
	CacheCreationCostUSD float64
	CacheReadCostUSD     float64
}

// TotalCostUSD returns the sum of all cost components.
func (e UsageCostEstimate) TotalCostUSD() float64 {
	return e.InputCostUSD + e.OutputCostUSD + e.CacheCreationCostUSD + e.CacheReadCostUSD
}

// PricingForModel returns pricing metadata for a known model alias or family,
// or nil if the model is unknown.
func PricingForModel(model string) *ModelPricing {
	norm := strings.ToLower(model)
	if strings.Contains(norm, "haiku") {
		return &ModelPricing{
			InputCostPerMillion:         1.0,
			OutputCostPerMillion:        5.0,
			CacheCreationCostPerMillion: 1.25,
			CacheReadCostPerMillion:     0.1,
		}
	}
	if strings.Contains(norm, "opus") {
		return &ModelPricing{
			InputCostPerMillion:         15.0,
			OutputCostPerMillion:        75.0,
			CacheCreationCostPerMillion: 18.75,
			CacheReadCostPerMillion:     1.5,
		}
	}
	if strings.Contains(norm, "sonnet") {
		tier := DefaultSonnetTier()
		return &tier
	}
	return nil
}

// EstimateCostUSD estimates the dollar cost for this usage using default Sonnet pricing.
func EstimateCostUSD(u types.TokenUsage) UsageCostEstimate {
	return EstimateCostUSDWithPricing(u, DefaultSonnetTier())
}

// EstimateCostUSDWithPricing estimates the dollar cost using the given pricing.
func EstimateCostUSDWithPricing(u types.TokenUsage, pricing ModelPricing) UsageCostEstimate {
	return UsageCostEstimate{
		InputCostUSD:         costForTokens(u.InputTokens, pricing.InputCostPerMillion),
		OutputCostUSD:        costForTokens(u.OutputTokens, pricing.OutputCostPerMillion),
		CacheCreationCostUSD: costForTokens(u.CacheCreation, pricing.CacheCreationCostPerMillion),
		CacheReadCostUSD:     costForTokens(u.CacheReadInput, pricing.CacheReadCostPerMillion),
	}
}

// SummaryLines returns human-readable summary lines for this usage.
func SummaryLines(label string, u types.TokenUsage) []string {
	return SummaryLinesForModel(label, "", u)
}

// SummaryLinesForModel returns summary lines with optional model-specific pricing.
func SummaryLinesForModel(label, model string, u types.TokenUsage) []string {
	pricing := PricingForModel(model)
	cost := estimateCost(pricing, u)
	modelSuffix := ""
	if model != "" {
		modelSuffix = fmt.Sprintf(" model=%s", model)
	}
	pricingSuffix := ""
	if pricing == nil && model != "" {
		pricingSuffix = " pricing=estimated-default"
	}
	return []string{
		fmt.Sprintf(
			"%s: total_tokens=%d input=%d output=%d cache_write=%d cache_read=%d estimated_cost=%s%s%s",
			label,
			u.InputTokens+u.OutputTokens+u.CacheCreation+u.CacheReadInput,
			u.InputTokens,
			u.OutputTokens,
			u.CacheCreation,
			u.CacheReadInput,
			formatUSD(cost.TotalCostUSD()),
			modelSuffix,
			pricingSuffix,
		),
		fmt.Sprintf(
			"  cost breakdown: input=%s output=%s cache_write=%s cache_read=%s",
			formatUSD(cost.InputCostUSD),
			formatUSD(cost.OutputCostUSD),
			formatUSD(cost.CacheCreationCostUSD),
			formatUSD(cost.CacheReadCostUSD),
		),
	}
}

// estimateCost implements the estimate cost operation.
func estimateCost(pricing *ModelPricing, u types.TokenUsage) UsageCostEstimate {
	if pricing == nil {
		return EstimateCostUSD(u)
	}
	return EstimateCostUSDWithPricing(u, *pricing)
}

// costForTokens implements the cost for tokens operation.
func costForTokens(tokens uint32, usdPerMillion float64) float64 {
	return float64(tokens) / 1_000_000.0 * usdPerMillion
}

// formatUSD formats a dollar-denominated value for CLI display.
func formatUSD(amount float64) string {
	return fmt.Sprintf("$%.4f", amount)
}

// UsageTracker accumulates token usage across conversation turns.
type UsageTracker struct {
	LatestTurn types.TokenUsage
	Cumulative types.CumulativeUsage
	TurnCount  uint32
}

// NewUsageTracker creates an empty tracker.
func NewUsageTracker() *UsageTracker {
	return &UsageTracker{}
}

// Record adds a turn's usage to the tracker.
func (t *UsageTracker) Record(u types.TokenUsage) {
	t.LatestTurn = u
	t.Cumulative.InputTokens += uint64(u.InputTokens)
	t.Cumulative.OutputTokens += uint64(u.OutputTokens)
	t.Cumulative.CacheCreation += uint64(u.CacheCreation)
	t.Cumulative.CacheReadInput += uint64(u.CacheReadInput)
	if u.TotalTokens == 0 {
		t.Cumulative.TotalTokens = t.Cumulative.InputTokens + t.Cumulative.OutputTokens
	} else {
		t.Cumulative.TotalTokens += uint64(u.TotalTokens)
	}
	t.TurnCount++
	t.Cumulative.TurnCount = t.TurnCount
}

// CurrentTurnUsage returns the most recent turn's usage.
func (t *UsageTracker) CurrentTurnUsage() types.TokenUsage {
	return t.LatestTurn
}

// CumulativeUsage returns the total accumulated usage.
func (t *UsageTracker) CumulativeUsage() types.CumulativeUsage {
	return t.Cumulative
}

// Turns returns the number of recorded turns.
func (t *UsageTracker) Turns() uint32 {
	return t.TurnCount
}
