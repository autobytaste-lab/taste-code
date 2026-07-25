// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ProviderUsageRow is the webui-side view of a single monitor usage aggregate.
// tastecodeapp maps monitor.TokenUsageTotal into this shape so that webui never
// imports the monitor package (which would create an import cycle and tighten
// coupling between the HTTP layer and the telemetry store).
type ProviderUsageRow struct {
	Provider     string
	Model        string
	InputTokens  uint64
	OutputTokens uint64
	TotalTokens  uint64
	Requests     uint64
}

// normalizeProviderKey lowercases and trims a provider identifier so that the
// monitor's "provider" string (e.g. "Anthropic") lines up with the Flutter
// provider template ids (e.g. "anthropic").
func normalizeProviderKey(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// AggregateProviderUsage folds per-(provider,model) rows into one
// ProviderUsageSummary per provider, sorted by provider key for stable output.
// Each input row contributes its tokens and a request count; estimated cost is
// derived from runtime.PricingForModel when pricing is known. A row counts as a
// distinct model only when it reported non-zero tokens. Exported so the
// monitor-store bridge in tastecodeapp can call it without webui importing the
// monitor package.
func AggregateProviderUsage(rows []ProviderUsageRow, now time.Time) []ProviderUsageSummary {
	type bucket struct {
		provider     string
		inputTokens  uint64
		outputTokens uint64
		totalTokens  uint64
		requests     uint64
		costMicros   int64
		models       map[string]struct{}
	}
	buckets := map[string]*bucket{}

	addTokens := func(b *bucket, row ProviderUsageRow) {
		b.inputTokens += row.InputTokens
		b.outputTokens += row.OutputTokens
		b.totalTokens += row.TotalTokens
		b.requests += row.Requests
		if pricing := runtime.PricingForModel(row.Model); pricing != nil {
			estimate := runtime.EstimateCostUSDWithPricing(tokenUsageFromRow(row), *pricing)
			b.costMicros += costMicros(estimate.TotalCostUSD())
		}
		if hasTokens(row) {
			b.models[row.Model] = struct{}{}
		}
	}

	for _, row := range rows {
		key := normalizeProviderKey(row.Provider)
		if key == "" {
			continue
		}
		b, ok := buckets[key]
		if !ok {
			b = &bucket{provider: row.Provider, models: map[string]struct{}{}}
			buckets[key] = b
		}
		addTokens(b, row)
	}

	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]ProviderUsageSummary, 0, len(keys))
	updatedAt := now.UTC().Format(time.RFC3339)
	for _, k := range keys {
		b := buckets[k]
		out = append(out, ProviderUsageSummary{
			Provider:     b.provider,
			InputTokens:  b.inputTokens,
			OutputTokens: b.outputTokens,
			TotalTokens:  b.totalTokens,
			Requests:     b.requests,
			CostMicros:   b.costMicros,
			Models:       uint64(len(b.models)),
			UpdatedAt:    updatedAt,
		})
	}
	return out
}

// hasTokens reports whether a row carried any token activity worth counting
// toward the distinct-model tally.
func hasTokens(row ProviderUsageRow) bool {
	return row.InputTokens > 0 || row.OutputTokens > 0 || row.TotalTokens > 0
}

// tokenUsageFromRow adapts a ProviderUsageRow into types.TokenUsage for cost
// estimation. types.TokenUsage is uint32-backed while aggregates can exceed
// that across a long session, so we saturate at math.MaxUint32 rather than wrap.
func tokenUsageFromRow(row ProviderUsageRow) types.TokenUsage {
	return types.TokenUsage{
		InputTokens:  saturateUint32(row.InputTokens),
		OutputTokens: saturateUint32(row.OutputTokens),
		TotalTokens:  saturateUint32(row.TotalTokens),
	}
}

// saturateUint32 clamps a uint64 to the uint32 range.
func saturateUint32(value uint64) uint32 {
	if value > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(value)
}

// costMicros converts a USD amount into micros (USD * 1e6), rounding to the
// nearest whole micro. The dashboard displays this as an estimated cost figure.
func costMicros(usd float64) int64 {
	if usd <= 0 {
		return 0
	}
	return int64(usd*1e6 + 0.5)
}

// usageForProvider returns the summary whose key matches providerOrID after
// normalization, or nil when none match. Tries the provider string first, then
// the provider-choice id (which is usually the same value but can diverge for
// custom providers).
func usageForProvider(summaries []ProviderUsageSummary, provider, id string) *ProviderUsageSummary {
	target := normalizeProviderKey(firstNonEmpty(provider, id))
	if target == "" {
		return nil
	}
	for i := range summaries {
		if normalizeProviderKey(summaries[i].Provider) == target {
			return &summaries[i]
		}
	}
	return nil
}

// attachProviderUsage overlays the latest aggregated usage onto each provider
// choice. It is a no-op when no ProviderUsage callback is wired (e.g. when the
// monitor store is unavailable), leaving choices in their default usage-less
// state so the dashboard renders its "ready" placeholder.
func (s *Server) attachProviderUsage(choices []ProviderChoice) {
	if s == nil || s.cfg.ProviderUsage == nil {
		return
	}
	summaries := s.cfg.ProviderUsage()
	if len(summaries) == 0 {
		return
	}
	for i := range choices {
		if summary := usageForProvider(summaries, choices[i].Provider, choices[i].ID); summary != nil {
			summaryCopy := *summary
			choices[i].Usage = &summaryCopy
		}
	}
}
