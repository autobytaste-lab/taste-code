// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"strings"
	"testing"
)

// ── StatusBar tests (port of status_bar.rs tests) ─────────────────────────────

func TestDefaultPlainContainsModelAndTokens(t *testing.T) {
	bar := DefaultStatusBar()
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "model:unknown") {
		t.Error("expected 'model:unknown' in status line")
	}
	if !strings.Contains(line, "tokens:0") {
		t.Error("expected 'tokens:0' in status line")
	}
}

// TestFullLineWithBranchAndBudget verifies the behavior covered by full line with branch and budget.
func TestFullLineWithBranchAndBudget(t *testing.T) {
	budget := uint32(200_000)
	branch := "main"
	bar := StatusBar{
		Model:             "claude-sonnet-4",
		InputTokens:       12_000,
		OutputTokens:      847,
		TokenBudget:       &budget,
		CostUSD:           0.042,
		SessionID:         "abc123def456",
		GitBranch:         &branch,
		ContextWindowUsed: 0,
	}
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "model:claude-sonnet-4") {
		t.Error("expected 'model:claude-sonnet-4' in status line")
	}
	if !strings.Contains(line, "tokens:12,847/200k") {
		t.Errorf("expected 'tokens:12,847/200k' in status line, got: %s", line)
	}
	if !strings.Contains(line, "cost:$0.042") {
		t.Error("expected 'cost:$0.042' in status line")
	}
	if !strings.Contains(line, "session:") {
		t.Error("expected 'session:' in status line")
	}
	if !strings.Contains(line, "branch:main") {
		t.Error("expected 'branch:main' in status line")
	}
}

// TestFormatPlainShowsAutoByTastetatus verifies the behavior covered by format plain shows
// AutoByTaste status.
func TestFormatPlainShowsAutoByTastetatus(t *testing.T) {
	bar := DefaultStatusBar()
	bar.AutoByTaste = "brainstorming · gate active"
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "AutoByTaste:brainstorming · gate active") {
		t.Fatalf("expected AutoByTaste status in status line, got: %s", line)
	}
}

// TestFormatPlainShowsTokenSpeed verifies the behavior covered by format plain shows token speed.
func TestFormatPlainShowsTokenSpeed(t *testing.T) {
	bar := DefaultStatusBar()
	bar.TokensPerSecond = 24.5
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "speed:24.5 tok/s") {
		t.Fatalf("expected token speed in status line, got: %s", line)
	}
}

// TestInSegmentShownWithMax verifies the behavior covered by in segment shown with max.
func TestInSegmentShownWithMax(t *testing.T) {
	ctxMax := uint32(200_000)
	bar := DefaultStatusBar()
	bar.ContextWindowUsed = 50_000
	bar.ContextWindowMax = &ctxMax
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "in:") {
		t.Error("expected 'in:' in status line")
	}
	if !strings.Contains(line, "50,000") {
		t.Error("expected '50,000' in status line")
	}
	if !strings.Contains(line, "200k") {
		t.Error("expected '200k' in status line")
	}
}

// TestInSegmentClampsOverLimitUsage verifies the behavior covered by in segment clamps over
// limit usage.
func TestInSegmentClampsOverLimitUsage(t *testing.T) {
	ctxMax := uint32(200_000)
	bar := DefaultStatusBar()
	bar.ContextWindowUsed = 300_000
	bar.ContextWindowMax = &ctxMax

	line := bar.FormatPlain(200)
	if !strings.Contains(line, "in:200,000+/200k") ||
		strings.Contains(line, "300,000/200k") {
		t.Fatalf("expected context window display to cap at max with overflow marker, got: %s", line)
	}
}

// TestInSegmentShownWithoutMax verifies the behavior covered by in segment shown without max.
func TestInSegmentShownWithoutMax(t *testing.T) {
	bar := DefaultStatusBar()
	bar.ContextWindowUsed = 12_345
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "in:12,345") {
		t.Errorf("expected 'in:12,345' in status line, got: %s", line)
	}
}

// TestLlmStatusLineClampsContextPercent verifies the behavior covered by llm status line
// clamps context percent.
func TestLlmStatusLineClampsContextPercent(t *testing.T) {
	ctxMax := uint32(200_000)
	bar := DefaultStatusBar()
	bar.LlmStatus = LlmStreaming
	bar.ContextWindowUsed = 300_000
	bar.ContextWindowMax = &ctxMax

	var out strings.Builder
	bar.queueLlmStatusLine(&out, 160)
	rendered := out.String()
	if !strings.Contains(rendered, "100%") || strings.Contains(rendered, "150%") {
		t.Fatalf("expected live status line to cap context percent at 100%%, got: %s", rendered)
	}
}

// TestWarningAppendedAbove80Percent verifies the behavior covered by warning appended above 80
// percent.
func TestWarningAppendedAbove80Percent(t *testing.T) {
	ctxMax := uint32(200_000)
	bar := DefaultStatusBar()
	bar.ContextWindowUsed = 170_000
	bar.ContextWindowMax = &ctxMax
	line := bar.FormatPlain(300)
	if !strings.Contains(line, "⚠ /compact or /clear") {
		t.Error("expected warning in status line above 80%")
	}
}

// TestNoWarningBelow80Percent verifies the behavior covered by no warning below 80 percent.
func TestNoWarningBelow80Percent(t *testing.T) {
	ctxMax := uint32(200_000)
	bar := DefaultStatusBar()
	bar.ContextWindowUsed = 100_000
	bar.ContextWindowMax = &ctxMax
	line := bar.FormatPlain(200)
	if strings.Contains(line, "⚠") {
		t.Error("did not expect warning in status line below 80%")
	}
}

// TestFormatPlainWithoutCtxMax verifies the behavior covered by format plain without ctx max.
func TestFormatPlainWithoutCtxMax(t *testing.T) {
	bar := StatusBar{
		Model:             "gpt-4",
		InputTokens:       1_000,
		OutputTokens:      200,
		ContextWindowUsed: 5_000,
	}
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "in:5,000") {
		t.Errorf("expected 'in:5,000' in status line, got: %s", line)
	}
	if !strings.Contains(line, "tokens:1,200") {
		t.Errorf("expected 'tokens:1,200' in status line, got: %s", line)
	}
}

// TestDropsBranchWhenNarrow verifies the behavior covered by drops branch when narrow.
func TestDropsBranchWhenNarrow(t *testing.T) {
	budget := uint32(200_000)
	branch := "very-long-branch-name"
	bar := StatusBar{
		Model:             "m",
		InputTokens:       1,
		OutputTokens:      0,
		TokenBudget:       &budget,
		CostUSD:           0.0,
		SessionID:         "sid",
		GitBranch:         &branch,
		ContextWindowUsed: 0,
	}
	wide := bar.FormatPlain(120)
	if !strings.Contains(wide, "branch:") {
		t.Error("expected 'branch:' in wide status line")
	}
	narrow := bar.FormatPlain(40)
	if strings.Contains(narrow, "branch:") {
		t.Error("did not expect 'branch:' in narrow status line")
	}
}

// ── LlmStatus tests ───────────────────────────────────────────────────────────

func TestLlmStatusString(t *testing.T) {
	tests := []struct {
		status LlmStatus
		want   string
	}{
		{LlmIdle, "idle"},
		{LlmWaiting, "waiting"},
		{LlmPromptProcessing, "processing"},
		{LlmThinking, "thinking"},
		{LlmStreaming, "streaming"},
		{LlmPlanning, "planning"},
		{LlmExecutingTool, "executing"},
	}
	for _, tt := range tests {
		if got := tt.status.String(); got != tt.want {
			t.Errorf("LlmStatus(%d).String() = %q, want %q", tt.status, got, tt.want)
		}
	}
}

// TestLlmStatusStepLabel verifies the behavior covered by llm status step label.
func TestLlmStatusStepLabel(t *testing.T) {
	total := uint32(7)
	label := LlmExecutingTool.StepLabel("bash", 3, &total)
	if label != "step 3/7" {
		t.Errorf("expected 'step 3/7', got %q", label)
	}

	// Without total
	label = LlmExecutingTool.StepLabel("bash", 3, nil)
	if label != "step 3" {
		t.Errorf("expected 'step 3', got %q", label)
	}

	// Non-executing status
	label = LlmStreaming.StepLabel("bash", 3, &total)
	if label != "" {
		t.Errorf("expected empty string, got %q", label)
	}
}

// ── Helper function tests ─────────────────────────────────────────────────────

func TestFormatUSDShort(t *testing.T) {
	tests := []struct {
		cost float64
		want string
	}{
		{0.0, "$0.00"},
		{0.0001, "$0.00"},
		{0.042, "$0.042"},
		{1.234, "$1.234"},
		{10.5, "$10.500"},
	}
	for _, tt := range tests {
		got := formatUSDShort(tt.cost)
		if got != tt.want {
			t.Errorf("formatUSDShort(%f) = %q, want %q", tt.cost, got, tt.want)
		}
	}
}

// TestTruncateRuneCount verifies the behavior covered by truncate rune count.
func TestTruncateRuneCount(t *testing.T) {
	// Short string
	got := truncateRuneCount("hello", 10)
	if got != "hello" {
		t.Errorf("expected 'hello', got %q", got)
	}

	// Exact length
	got = truncateRuneCount("hello", 5)
	if got != "hello" {
		t.Errorf("expected 'hello', got %q", got)
	}

	// Truncated
	got = truncateRuneCount(strings.Repeat("a", 100), 10)
	if len([]rune(got)) != 10 {
		t.Errorf("expected 10 runes, got %d", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "…") {
		t.Error("expected truncated string to end with …")
	}
}

// ── StatusBar FormatPlain edge cases ──────────────────────────────────────────

func TestFormatPlainZeroWidth(t *testing.T) {
	bar := DefaultStatusBar()
	line := bar.FormatPlain(0)
	if len([]rune(line)) == 0 {
		t.Error("expected non-empty line even with zero width")
	}
}

// TestFormatPlainShortSessionTruncation verifies the behavior covered by format plain short
// session truncation.
func TestFormatPlainShortSessionTruncation(t *testing.T) {
	bar := DefaultStatusBar()
	bar.SessionID = "very-long-session-id-12345"
	bar.Model = "m"
	bar.InputTokens = 1

	// With enough width, session should be truncated to 8 chars + …
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "very-lon") {
		t.Errorf("expected truncated session ID, got: %s", line)
	}
	if strings.Contains(line, "very-long-session-id-12345") {
		t.Error("expected session ID to be truncated")
	}
}

// TestFormatPlainShortSessionAggressiveTruncation verifies the behavior covered by format
// plain short session aggressive truncation.
func TestFormatPlainShortSessionAggressiveTruncation(t *testing.T) {
	bar := DefaultStatusBar()
	bar.SessionID = "very-long-session-id-12345"
	bar.Model = "m"
	bar.InputTokens = 1

	// With very narrow width, session should be aggressively truncated
	line := bar.FormatPlain(50)
	if strings.Contains(line, "very-long-session-id-12345") {
		t.Error("expected session ID to be aggressively truncated")
	}
}

// TestFormatPlainNoSession verifies the behavior covered by format plain no session.
func TestFormatPlainNoSession(t *testing.T) {
	bar := DefaultStatusBar()
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "session:—") {
		t.Errorf("expected 'session:—' when no session, got: %s", line)
	}
}

// TestFormatPlainShortSessionNotTruncated verifies the behavior covered by format plain short
// session not truncated.
func TestFormatPlainShortSessionNotTruncated(t *testing.T) {
	bar := DefaultStatusBar()
	bar.SessionID = "abc123"
	line := bar.FormatPlain(200)
	if !strings.Contains(line, "session:abc123") {
		t.Errorf("expected 'session:abc123', got: %s", line)
	}
}
