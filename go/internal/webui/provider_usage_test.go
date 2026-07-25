// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"testing"
	"time"
)

func TestNormalizeProviderKey(t *testing.T) {
	cases := map[string]string{
		"Anthropic":  "anthropic",
		"  OpenAI ":  "openai",
		"OPENAI":     "openai",
		"":           "",
		"   ":        "",
		"codex-1":    "codex-1",
	}
	for input, want := range cases {
		if got := normalizeProviderKey(input); got != want {
			t.Errorf("normalizeProviderKey(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestAggregateProviderUsage_FoldsRowsByProvider(t *testing.T) {
	rows := []ProviderUsageRow{
		{Provider: "Anthropic", Model: "claude-sonnet-4", InputTokens: 1000, OutputTokens: 500, TotalTokens: 1500, Requests: 1},
		{Provider: "anthropic", Model: "claude-haiku-4", InputTokens: 200, OutputTokens: 100, TotalTokens: 300, Requests: 1},
		{Provider: "OpenAI", Model: "gpt-4o", InputTokens: 800, OutputTokens: 400, TotalTokens: 1200, Requests: 1},
	}
	now := time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)

	got := AggregateProviderUsage(rows, now)

	if len(got) != 2 {
		t.Fatalf("got %d providers, want 2: %+v", len(got), got)
	}
	// Sorted by normalized key: anthropic < openai.
	anthropic := got[0]
	if anthropic.Provider != "Anthropic" {
		t.Errorf("anthropic.Provider = %q, want %q (preserves original casing)", anthropic.Provider, "Anthropic")
	}
	if anthropic.InputTokens != 1200 || anthropic.OutputTokens != 600 || anthropic.TotalTokens != 1800 {
		t.Errorf("anthropic token totals wrong: %+v", anthropic)
	}
	if anthropic.Requests != 2 {
		t.Errorf("anthropic.Requests = %d, want 2", anthropic.Requests)
	}
	if anthropic.Models != 2 {
		t.Errorf("anthropic.Models = %d, want 2 distinct models", anthropic.Models)
	}
	// Sonnet pricing is known, so cost should be non-zero.
	if anthropic.CostMicros <= 0 {
		t.Errorf("anthropic.CostMicros = %d, want > 0 (pricing known for sonnet+haiku)", anthropic.CostMicros)
	}
	if anthropic.UpdatedAt != now.Format(time.RFC3339) {
		t.Errorf("anthropic.UpdatedAt = %q, want %q", anthropic.UpdatedAt, now.Format(time.RFC3339))
	}

	openai := got[1]
	if openai.Models != 1 {
		t.Errorf("openai.Models = %d, want 1", openai.Models)
	}
}

func TestAggregateProviderUsage_DropsBlankProvider(t *testing.T) {
	rows := []ProviderUsageRow{
		{Provider: "", Model: "x", InputTokens: 100},
		{Provider: "anthropic", Model: "sonnet", InputTokens: 100},
	}
	got := AggregateProviderUsage(rows, time.Now())
	if len(got) != 1 || got[0].Provider != "anthropic" {
		t.Fatalf("blank-provider row should be dropped, got %+v", got)
	}
}

func TestAggregateProviderUsage_ZeroTokenRowDoesNotCountAsModel(t *testing.T) {
	rows := []ProviderUsageRow{
		{Provider: "anthropic", Model: "sonnet", InputTokens: 100, Requests: 1},
		{Provider: "anthropic", Model: "ghost", TotalTokens: 0, Requests: 1},
	}
	got := AggregateProviderUsage(rows, time.Now())
	if len(got) != 1 {
		t.Fatalf("got %d providers, want 1", len(got))
	}
	if got[0].Models != 1 {
		t.Errorf("Models = %d, want 1 (zero-token row should not count)", got[0].Models)
	}
	// Requests still accumulate even for zero-token rows.
	if got[0].Requests != 2 {
		t.Errorf("Requests = %d, want 2", got[0].Requests)
	}
}

func TestUsageForProvider_MatchesNormalizedProviderThenID(t *testing.T) {
	summaries := []ProviderUsageSummary{
		{Provider: "Anthropic", InputTokens: 10},
		{Provider: "openai", InputTokens: 20},
	}
	if got := usageForProvider(summaries, "anthropic", ""); got == nil || got.InputTokens != 10 {
		t.Errorf("provider match failed: %+v", got)
	}
	if got := usageForProvider(summaries, "", "OpenAI"); got == nil || got.InputTokens != 20 {
		t.Errorf("id fallback match failed: %+v", got)
	}
	if got := usageForProvider(summaries, "", "unknown"); got != nil {
		t.Errorf("unknown provider should return nil, got %+v", got)
	}
}

func TestAttachProviderUsage_NilCallbackLeavesChoicesUntouched(t *testing.T) {
	s := &Server{cfg: Config{}} // ProviderUsage is nil
	choices := []ProviderChoice{{ID: "anthropic", Provider: "anthropic"}}
	s.attachProviderUsage(choices)
	if choices[0].Usage != nil {
		t.Errorf("Usage should be nil when callback is nil, got %+v", choices[0].Usage)
	}
}

func TestAttachProviderUsage_AttachesByProviderThenID(t *testing.T) {
	s := &Server{cfg: Config{
		ProviderUsage: func() []ProviderUsageSummary {
			return []ProviderUsageSummary{
				{Provider: "Anthropic", InputTokens: 42, TotalTokens: 42, Requests: 1},
			}
		},
	}}
	choices := []ProviderChoice{
		{ID: "anthropic", Provider: "Anthropic"},
		{ID: "openai", Provider: "openai"},     // no usage row
		{ID: "custom", Provider: ""},           // blank provider, won't match
	}
	s.attachProviderUsage(choices)

	if choices[0].Usage == nil || choices[0].Usage.InputTokens != 42 {
		t.Errorf("anthropic usage not attached: %+v", choices[0].Usage)
	}
	if choices[1].Usage != nil {
		t.Errorf("openai should have no usage, got %+v", choices[1].Usage)
	}
	if choices[2].Usage != nil {
		t.Errorf("custom should have no usage, got %+v", choices[2].Usage)
	}
}

func TestAttachProviderUsage_EmptySummaryIsNoop(t *testing.T) {
	s := &Server{cfg: Config{
		ProviderUsage: func() []ProviderUsageSummary { return nil },
	}}
	choices := []ProviderChoice{{ID: "anthropic"}}
	s.attachProviderUsage(choices)
	if choices[0].Usage != nil {
		t.Errorf("empty summaries should not attach usage, got %+v", choices[0].Usage)
	}
}

func TestCostMicros(t *testing.T) {
	if got := costMicros(0); got != 0 {
		t.Errorf("costMicros(0) = %d, want 0", got)
	}
	if got := costMicros(-1); got != 0 {
		t.Errorf("costMicros(-1) = %d, want 0", got)
	}
	if got := costMicros(0.0000015); got != 2 {
		t.Errorf("costMicros(0.0000015) = %d, want 2 (rounds to nearest micro)", got)
	}
}

func TestSaturateUint32(t *testing.T) {
	if got := saturateUint32(0); got != 0 {
		t.Errorf("saturateUint32(0) = %d, want 0", got)
	}
	if got := saturateUint32(100); got != 100 {
		t.Errorf("saturateUint32(100) = %d, want 100", got)
	}
	if got := saturateUint32(5_000_000_000); got != 4294967295 {
		t.Errorf("saturateUint32(5e9) = %d, want math.MaxUint32", got)
	}
}
