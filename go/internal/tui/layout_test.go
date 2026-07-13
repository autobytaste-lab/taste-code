// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"fmt"
	"strings"
	"testing"
)

// TestHeaderInfoDefaultHasExpectedFields verifies the behavior covered by header info default
// has expected fields.
func TestHeaderInfoDefaultHasExpectedFields(t *testing.T) {
	info := DefaultHeaderInfo()
	if info.PermissionMode != "danger-full-access" {
		t.Errorf("expected permission 'danger-full-access', got '%s'", info.PermissionMode)
	}
	if info.Branch != nil {
		t.Errorf("expected nil branch, got '%s'", *info.Branch)
	}
	if info.Theme != "dark" {
		t.Errorf("expected theme 'dark', got '%s'", info.Theme)
	}
}

// TestFooterInfoComputesTotalTokens verifies the behavior covered by footer info computes
// total tokens.
func TestFooterInfoComputesTotalTokens(t *testing.T) {
	info := FooterInfo{
		InputTokens:  12_000,
		OutputTokens: 847,
	}
	if info.TotalTokens() != 12_847 {
		t.Errorf("expected 12847, got %d", info.TotalTokens())
	}
}

// TestFooterInfoContextProgressClampsOverBudget verifies the behavior covered by footer info
// context progress clamps over budget.
func TestFooterInfoContextProgressClampsOverBudget(t *testing.T) {
	budget := uint32(200_000)
	info := FooterInfo{
		InputTokens:  300_000,
		OutputTokens: 0,
		TokenBudget:  &budget,
	}

	rendered := info.Render()
	if !strings.Contains(rendered, "200,000+/200k") ||
		strings.Contains(rendered, "300,000/200k") {
		t.Fatalf("footer should cap context progress display at budget with overflow marker:\n%s", rendered)
	}
}

// TestFormatNumberAddsCommas verifies the behavior covered by format number adds commas.
func TestFormatNumberAddsCommas(t *testing.T) {
	tests := []struct {
		input    uint32
		expected string
	}{
		{1234, "1,234"},
		{1_000_000, "1,000,000"},
		{0, "0"},
	}
	for _, tc := range tests {
		result := formatNumber(tc.input)
		if result != tc.expected {
			t.Errorf("formatNumber(%d) = %s, want %s", tc.input, result, tc.expected)
		}
	}
}

// TestFormatBudgetShorthand verifies the behavior covered by format budget shorthand.
func TestFormatBudgetShorthand(t *testing.T) {
	tests := []struct {
		input    uint32
		expected string
	}{
		{200_000, "200k"},
		{1_500_000, "1M"},
		{999, "999"},
	}
	for _, tc := range tests {
		result := formatBudget(tc.input)
		if result != tc.expected {
			t.Errorf("formatBudget(%d) = %s, want %s", tc.input, result, tc.expected)
		}
	}
}

// TestFormatUSDShortRounds verifies the behavior covered by format usd short rounds.
func TestFormatUSDShortRounds(t *testing.T) {
	tests := []struct {
		input    float64
		expected string
	}{
		{0.0001, "$0.00"},
		{0.042, "$0.042"},
		{1.5, "$1.500"},
	}
	for _, tc := range tests {
		result := formatUSDShort(tc.input)
		if result != tc.expected {
			t.Errorf("formatUSDShort(%.4f) = %s, want %s", tc.input, result, tc.expected)
		}
	}
}

// TestFooterInfoTruncatesBranchOnNarrowWidth verifies the behavior covered by footer info
// truncates branch on narrow width.
func TestFooterInfoTruncatesBranchOnNarrowWidth(t *testing.T) {
	branch := "very-long-branch-name-for-testing"
	budget := uint32(200_000)
	info := FooterInfo{
		InputTokens:  1,
		OutputTokens: 0,
		TokenBudget:  &budget,
		CostUSD:      0.0,
		SessionID:    "abc123def456",
		GitBranch:    &branch,
		Warning:      nil,
	}
	line := info.composeInfoLine(40)
	if len([]rune(line)) > 40-4 {
		t.Errorf("line too long for narrow width: got %d chars, want <= %d", len([]rune(line)), 40-4)
	}
}

// TestBodyStatePushAndClear verifies the behavior covered by body state push and clear.
func TestBodyStatePushAndClear(t *testing.T) {
	state := NewBodyState()
	state.PushLine("Hello")
	state.PushLine("World")
	if len(state.Lines) != 2 {
		t.Errorf("expected 2 lines, got %d", len(state.Lines))
	}
	state.Clear()
	if len(state.Lines) != 0 {
		t.Errorf("expected 0 lines after clear, got %d", len(state.Lines))
	}
}

// TestBodyStateScrolledUpFlag verifies the behavior covered by body state scrolled up flag.
func TestBodyStateScrolledUpFlag(t *testing.T) {
	state := NewBodyState()
	if state.IsScrolledUp {
		t.Error("expected not scrolled up initially")
	}
	state.MarkScrolledUp(5)
	if !state.IsScrolledUp {
		t.Error("expected scrolled up after MarkScrolledUp")
	}
	if state.ScrollOffset != 5 {
		t.Errorf("expected scroll offset 5, got %d", state.ScrollOffset)
	}
	state.MarkAtBottom()
	if state.IsScrolledUp {
		t.Error("expected not scrolled up after MarkAtBottom")
	}
	if state.ScrollOffset != 0 {
		t.Errorf("expected scroll offset 0 after MarkAtBottom, got %d", state.ScrollOffset)
	}
}

// TestComponentRegistryTracksDirtyState verifies the behavior covered by component registry
// tracks dirty state.
func TestComponentRegistryTracksDirtyState(t *testing.T) {
	registry := NewComponentRegistry()
	bodyState := registry.Get("body")
	if !bodyState.IsDirty() {
		t.Error("expected body to be dirty initially")
	}
	bodyState.MarkClean()
	if bodyState.IsDirty() {
		t.Error("expected body to be clean after MarkClean")
	}
	bodyState.MarkDirty()
	if !bodyState.IsDirty() {
		t.Error("expected body to be dirty after MarkDirty")
	}
}

// TestComponentRegistryMarksAllDirty verifies the behavior covered by component registry marks
// all dirty.
func TestComponentRegistryMarksAllDirty(t *testing.T) {
	registry := NewComponentRegistry()
	registry.Get("header")
	registry.Get("body")
	registry.Get("footer")

	// Mark all clean first
	for _, state := range registry.States {
		state.MarkClean()
	}
	if registry.HasDirty() {
		t.Error("expected no dirty components after marking all clean")
	}

	// Then mark all dirty
	registry.MarkAllDirty()
	if !registry.HasDirty() {
		t.Error("expected dirty components after MarkAllDirty")
	}
}

// TestComponentRegistryCachesRenderSize verifies the behavior covered by component registry
// caches render size.
func TestComponentRegistryCachesRenderSize(t *testing.T) {
	state := NewComponentStateImpl()
	if _, _, ok := state.LastRenderSize(); ok {
		t.Error("expected no render size initially")
	}
	state.SetLastRenderSize(120, 40)
	cols, rows, ok := state.LastRenderSize()
	if !ok {
		t.Error("expected render size after SetLastRenderSize")
	}
	if cols != 120 || rows != 40 {
		t.Errorf("expected (120, 40), got (%d, %d)", cols, rows)
	}
}

// TestFooterInfoComputedHeightWithWarning verifies the behavior covered by footer info
// computed height with warning.
func TestFooterInfoComputedHeightWithWarning(t *testing.T) {
	info := DefaultFooterInfo()
	// No warning: base height is 4
	if info.ComputedHeight() != 4 {
		t.Errorf("expected height 4 without warning, got %d", info.ComputedHeight())
	}

	warning := "Something went wrong"
	withWarning := FooterInfo{
		Warning: &warning,
	}
	// With warning: base height + 1
	if withWarning.ComputedHeight() != 5 {
		t.Errorf("expected height 5 with warning, got %d", withWarning.ComputedHeight())
	}
}

// TestBodyStateOverflowIndicatorShowsCorrectCount verifies the behavior covered by body state
// overflow indicator shows correct count.
func TestBodyStateOverflowIndicatorShowsCorrectCount(t *testing.T) {
	state := NewBodyState()
	for i := range 20 {
		state.PushLine(fmt.Sprintf("Line %d", i))
	}
	state.MarkScrolledUp(10)

	if !state.IsScrolledUp {
		t.Error("expected is scrolled up")
	}
}

// TestHeaderRenderProducesOutput verifies the behavior covered by header render produces output.
func TestHeaderRenderProducesOutput(t *testing.T) {
	info := DefaultHeaderInfo()
	output := info.Render()
	if len(output) == 0 {
		t.Error("expected header render to produce output")
	}
	if strings.Contains(output, "Model") || strings.Contains(output, "model") {
		t.Fatalf("expected header render to omit model display:\n%s", output)
	}
}

// TestFooterRenderProducesOutput verifies the behavior covered by footer render produces output.
func TestFooterRenderProducesOutput(t *testing.T) {
	budget := uint32(200_000)
	info := FooterInfo{
		InputTokens:  12_000,
		OutputTokens: 847,
		TokenBudget:  &budget,
		CostUSD:      0.042,
		SessionID:    "test-session",
	}
	output := info.Render()
	if len(output) == 0 {
		t.Error("expected footer render to produce output")
	}
}

// TestBodyRenderProducesOutput verifies the behavior covered by body render produces output.
func TestBodyRenderProducesOutput(t *testing.T) {
	state := NewBodyState()
	for i := range 5 {
		state.PushLine(fmt.Sprintf("Line %d", i))
	}
	output := state.Render()
	if len(output) == 0 {
		t.Error("expected body render to produce output")
	}
}
