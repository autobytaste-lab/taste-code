// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package cli

import (
	"testing"
)

// TestNewRenderer verifies the behavior covered by new renderer.
func TestNewRenderer(t *testing.T) {
	r := NewRenderer(true)
	if r == nil || !r.useColor {
		t.Error("expected renderer with color enabled")
	}

	r2 := NewRenderer(false)
	if r2 == nil || r2.useColor {
		t.Error("expected renderer without color")
	}
}

// TestTruncateString verifies the behavior covered by truncate string.
func TestTruncateString(t *testing.T) {
	if truncateString("hello", 10) != "hello" {
		t.Error("short string should not be truncated")
	}
	result := truncateString("hello world foo bar baz", 10)
	if len(result) > 13 { // maxLen + "..."
		t.Errorf("long string should be truncated to maxLen+3 for ellipsis, got len=%d: %q", len(result), result)
	}

	result = truncateString("abcdefghij", 5)
	expected := "abcde..."
	if result != expected {
		t.Errorf("expected %q, got %q", expected, result)
	}
}

// TestColorize verifies the behavior covered by colorize.
func TestColorize(t *testing.T) {
	// Just verify it doesn't panic and returns a non-empty string
	result := colorize("test", colorGreen)
	if result == "" || result == "test" {
		t.Error("colorized text should contain ANSI codes")
	}

	resetResult := colorize("test", colorReset)
	// reset is "\033[0m", so output will be "\033[0mtest\033[0m" which != "test"
	if resetResult == "test" {
		t.Error("reset color should still wrap with ANSI codes")
	}
}

// TestColorConstants verifies the behavior covered by color constants.
func TestColorConstants(t *testing.T) {
	colors := []string{colorReset, colorGreen, colorRed, colorYellow, colorCyan}
	for _, c := range colors {
		if len(c) == 0 {
			t.Errorf("color constant %q should not be empty", c)
		}
	}
}

// TestExitCommand verifies the behavior covered by exit command.
func TestExitCommand(t *testing.T) {
	var _ InputAction = (*ExitCommand)(nil)
}
