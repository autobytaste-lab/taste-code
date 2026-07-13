// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import "testing"

// TestUsageTokenUsageAndEstimatedCost verifies the behavior covered by usage token usage and
// estimated cost.
func TestUsageTokenUsageAndEstimatedCost(t *testing.T) {
	usage := Usage{
		InputTokens:              1_000_000,
		CacheCreationInputTokens: 100_000,
		CacheReadInputTokens:     200_000,
		OutputTokens:             500_000,
	}

	tokenUsage := usage.TokenUsage()
	if tokenUsage.InputTokens != 1_000_000 {
		t.Errorf("input tokens = %d, want 1000000", tokenUsage.InputTokens)
	}
	if tokenUsage.OutputTokens != 500_000 {
		t.Errorf("output tokens = %d, want 500000", tokenUsage.OutputTokens)
	}
	if tokenUsage.CacheCreation != 100_000 {
		t.Errorf("cache creation tokens = %d, want 100000", tokenUsage.CacheCreation)
	}
	if tokenUsage.CacheReadInput != 200_000 {
		t.Errorf("cache read tokens = %d, want 200000", tokenUsage.CacheReadInput)
	}
	if tokenUsage.TotalTokens != 1_800_000 {
		t.Errorf("total tokens = %d, want 1800000", tokenUsage.TotalTokens)
	}

	cost := usage.EstimatedCostUSD("claude-sonnet-4-20250514")
	if got := cost.TotalCostUSD(); got != 54.675 {
		t.Errorf("total cost = %.4f, want 54.6750", got)
	}
}
