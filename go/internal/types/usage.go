// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// TokenUsage / CostEstimate: per-request token breakdown (input tokens, output tokens, cache creation/read hits) with cost estimation using ModelPricing for Anthropic models.
package types

// TokenUsage tracks token consumption for a single API call or turn.
type TokenUsage struct {
	InputTokens    uint32 `json:"input_tokens"`
	OutputTokens   uint32 `json:"output_tokens"`
	CacheReadInput uint32 `json:"cache_read_input_tokens,omitempty"`
	CacheCreation  uint32 `json:"cache_creation_input_tokens,omitempty"`
	TotalTokens    uint32 `json:"total_tokens,omitempty"`
}

// CumulativeUsage tracks total token consumption across all turns in a session.
type CumulativeUsage struct {
	InputTokens    uint64 `json:"input_tokens"`
	OutputTokens   uint64 `json:"output_tokens"`
	CacheReadInput uint64 `json:"cache_read_input_tokens,omitempty"`
	CacheCreation  uint64 `json:"cache_creation_input_tokens,omitempty"`
	TotalTokens    uint64 `json:"total_tokens"`
	TurnCount      uint32 `json:"turn_count"`
}

// Add accumulates a single turn's usage into the cumulative total.
func (c *CumulativeUsage) Add(u TokenUsage) {
	c.InputTokens += uint64(u.InputTokens)
	c.OutputTokens += uint64(u.OutputTokens)
	c.CacheReadInput += uint64(u.CacheReadInput)
	c.CacheCreation += uint64(u.CacheCreation)
	c.TotalTokens += uint64(u.TotalTokens)
	if u.TotalTokens == 0 {
		c.TotalTokens = c.InputTokens + c.OutputTokens
	}
	c.TurnCount++
}

// IsZero returns true if no tokens have been consumed.
func (c *CumulativeUsage) IsZero() bool {
	return c.TotalTokens == 0 && c.TurnCount == 0
}
