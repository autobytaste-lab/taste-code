// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// ── BlockExpandRegistry tests ────────────────────────────────────────────────

func TestBlockExpandRegistryTracksPerBlockState(t *testing.T) {
	// Reset session-level flag
	SetSessionExpandTools(false)

	registry := NewBlockExpandRegistry()

	// Initially not expanded (session-level is false)
	if registry.IsExpanded(1) {
		t.Error("block 1 should not be expanded initially")
	}

	// Toggle specific block
	registry.ToggleBlock(1)
	if !registry.IsExpanded(1) {
		t.Error("block 1 should be expanded after toggle")
	}
	if registry.IsExpanded(2) {
		t.Error("block 2 should not be expanded (different block unaffected)")
	}

	// Set another block
	registry.SetBlock(3, true)
	if !registry.IsExpanded(3) {
		t.Error("block 3 should be expanded after set")
	}

	// Clear all
	registry.ClearAll()
	if registry.IsExpanded(1) {
		t.Error("block 1 should not be expanded after clear")
	}
	if registry.IsExpanded(2) {
		t.Error("block 2 should not be expanded after clear")
	}
	if registry.IsExpanded(3) {
		t.Error("block 3 should not be expanded after clear")
	}
}

// TestBlockExpandRegistryRespectsSessionLevel verifies the behavior covered by block expand
// registry respects session level.
func TestBlockExpandRegistryRespectsSessionLevel(t *testing.T) {
	// Reset
	SetSessionExpandTools(false)
	registry := NewBlockExpandRegistry()

	// Session level is false by default
	if registry.IsExpanded(1) {
		t.Error("block 1 should not be expanded when session-level is false")
	}

	// Set session level to true
	SetSessionExpandTools(true)
	if !registry.IsExpanded(1) {
		t.Error("block 1 should be expanded when session-level is true")
	}
	if !registry.IsExpanded(2) {
		t.Error("block 2 should be expanded when session-level is true")
	}

	// Reset
	SetSessionExpandTools(false)
}

// ── Session expand tools tests ───────────────────────────────────────────────

func TestToggleSessionExpandTools(t *testing.T) {
	SetSessionExpandTools(false)
	if SessionExpandToolsFlag() {
		t.Error("session expand should start false")
	}

	result := ToggleSessionExpandTools()
	if !result {
		t.Error("toggle should return true (new state)")
	}
	if !SessionExpandToolsFlag() {
		t.Error("session expand should be true after toggle")
	}

	result = ToggleSessionExpandTools()
	if result {
		t.Error("toggle should return false (new state)")
	}
	if SessionExpandToolsFlag() {
		t.Error("session expand should be false after second toggle")
	}
}

// ── EnvForceExpandTools tests ────────────────────────────────────────────────

func TestEnvForceExpandTools(t *testing.T) {
	// Clean env
	os.Unsetenv(clawToolExpandEnv)
	if EnvForceExpandTools() {
		t.Error("should be false when env not set")
	}

	// Test "1"
	os.Setenv(clawToolExpandEnv, "1")
	if !EnvForceExpandTools() {
		t.Error("should be true for '1'")
	}

	// Test "true"
	os.Setenv(clawToolExpandEnv, "true")
	if !EnvForceExpandTools() {
		t.Error("should be true for 'true'")
	}

	// Test "TRUE" (case-insensitive)
	os.Setenv(clawToolExpandEnv, "TRUE")
	if !EnvForceExpandTools() {
		t.Error("should be true for 'TRUE'")
	}

	// Test "yes"
	os.Setenv(clawToolExpandEnv, "yes")
	if !EnvForceExpandTools() {
		t.Error("should be true for 'yes'")
	}

	// Test "no"
	os.Setenv(clawToolExpandEnv, "no")
	if EnvForceExpandTools() {
		t.Error("should be false for 'no'")
	}

	// Test "0"
	os.Setenv(clawToolExpandEnv, "0")
	if EnvForceExpandTools() {
		t.Error("should be false for '0'")
	}

	// Clean up
	os.Unsetenv(clawToolExpandEnv)
}

// ── ToolsShowFullBody tests ──────────────────────────────────────────────────

func TestToolsShowFullBody(t *testing.T) {
	SetSessionExpandTools(false)
	os.Unsetenv(clawToolExpandEnv)

	// Tool error → always expand
	if !ToolsShowFullBody(true, true) {
		t.Error("tool error should force full body")
	}

	// Command not OK → always expand
	if !ToolsShowFullBody(false, false) {
		t.Error("command exit not OK should force full body")
	}

	// Both OK, no env, no session → collapse
	if ToolsShowFullBody(false, true) {
		t.Error("should collapse when all conditions are false")
	}
}

// ── SyntaxTokenForPath tests ─────────────────────────────────────────────────

func TestSyntaxTokenForPath(t *testing.T) {
	cases := []struct {
		path     string
		expected string
	}{
		{"main.rs", "rust"},
		{"Cargo.toml", "toml"},
		{"README.md", "markdown"},
		{"data.json", "json"},
		{"config.jsonc", "jsonc"},
		{"app.js", "javascript"},
		{"app.ts", "typescript"},
		{"app.tsx", "typescript"},
		{"App.jsx", "jsx"},
		{"script.py", "python"},
		{"main.go", "go"},
		{"main.c", "c"},
		{"main.cpp", "cpp"},
		{"script.sh", "bash"},
		{"config.yaml", "yaml"},
		{"config.yml", "yaml"},
		{"index.html", "html"},
		{"style.css", "css"},
		{"style.scss", "scss"},
		{"query.sql", "sql"},
		{"data.xml", "xml"},
		{"main.swift", "swift"},
		{"Main.kt", "kotlin"},
		{"Main.java", "java"},
		{"app.rb", "ruby"},
		{"index.php", "php"},
		{"Program.cs", "cs"},
		{"main.zig", "zig"},
		{"init.lua", "lua"},
		{".vimrc", "text"},
		{"Makefile", "text"},
		{"noext", "text"},
	}

	for _, tc := range cases {
		result := SyntaxTokenForPath(tc.path)
		if result != tc.expected {
			t.Errorf("SyntaxTokenForPath(%q) = %q, want %q", tc.path, result, tc.expected)
		}
	}
}

// ── RenderToolFrame tests ────────────────────────────────────────────────────

func TestCollapsedFrameShowsEllipsis(t *testing.T) {
	lines := make([]string, 12)
	for i := 0; i < 12; i++ {
		lines[i] = fmt.Sprintf("line%d", i)
	}
	body := strings.Join(lines, "\n")

	frame := RenderToolFrame("bash", "✓", strPtr("$ echo"), body, 12, false)

	if !strings.Contains(frame, "⎿") {
		t.Error("frame should contain corner glyph")
	}
	if !strings.Contains(frame, "$ echo") {
		t.Error("frame should contain meta line")
	}
	if !strings.Contains(frame, "line0") {
		t.Error("frame should contain first line")
	}
	if !strings.Contains(frame, "hidden") {
		t.Error("frame should contain 'hidden' indicator")
	}
}

// TestExpandedFrameShowsAllLines verifies the behavior covered by expanded frame shows all lines.
func TestExpandedFrameShowsAllLines(t *testing.T) {
	lines := make([]string, 12)
	for i := 0; i < 12; i++ {
		lines[i] = fmt.Sprintf("line%d", i)
	}
	body := strings.Join(lines, "\n")

	frame := RenderToolFrame("bash", "✓", strPtr("$ echo"), body, 12, true)

	if strings.Contains(frame, "hidden") {
		t.Error("expanded frame should not contain 'hidden'")
	}
	if !strings.Contains(frame, "line11") {
		t.Error("expanded frame should contain last line")
	}
}

// TestToolFrameOverflowIndicatorShowsCharCount verifies the behavior covered by tool frame
// overflow indicator shows char count.
func TestToolFrameOverflowIndicatorShowsCharCount(t *testing.T) {
	body := strings.Repeat("a", 200)
	frame := RenderToolFrame("bash", "✓", strPtr("$ echo"), body, 1, true)

	if !strings.Contains(frame, "…") {
		t.Error("overflow frame should contain ellipsis indicator")
	}
}

// TestToolFrameHiddenLinesShowCharEstimate verifies the behavior covered by tool frame hidden
// lines show char estimate.
func TestToolFrameHiddenLinesShowCharEstimate(t *testing.T) {
	lines := make([]string, 20)
	for i := 0; i < 20; i++ {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	body := strings.Join(lines, "\n")

	frame := RenderToolFrame("bash", "✓", strPtr("$ echo"), body, 20, false)

	if !strings.Contains(frame, "hidden") {
		t.Error("collapsed frame should contain 'hidden'")
	}
	if !strings.Contains(frame, "chars") {
		t.Error("collapsed frame should contain 'chars' estimate")
	}
}

// TestRenderToolFrameWithShortBody verifies the behavior covered by render tool frame with short body.
func TestRenderToolFrameWithShortBody(t *testing.T) {
	body := "short output"
	frame := RenderToolFrame("bash", "✓", strPtr("$ echo"), body, 1, false)

	if strings.Contains(frame, "hidden") {
		t.Error("short body should not show 'hidden'")
	}
	if !strings.Contains(frame, "short output") {
		t.Error("frame should contain body content")
	}
}

// ── RenderDiffFrame tests ────────────────────────────────────────────────────

func TestDiffFrameColorsRemovedLines(t *testing.T) {
	hunks := []DiffHunk{
		{
			OldStart: 1,
			NewStart: 1,
			Lines: []DiffLine{
				{Type: "context", Content: " context"},
				{Type: "removed", Content: "removed"},
				{Type: "added", Content: "added"},
			},
		},
	}

	frame := RenderDiffFrame("Removed 1 line", hunks, true)

	if !strings.Contains(frame, "⎿") {
		t.Error("diff frame should contain corner glyph")
	}
	if !strings.Contains(frame, "Removed 1 line") {
		t.Error("diff frame should contain summary")
	}
	if !strings.Contains(frame, "removed") {
		t.Error("diff frame should contain removed content")
	}
	if !strings.Contains(frame, "added") {
		t.Error("diff frame should contain added content")
	}
}

// TestDiffFrameCollapsed verifies the behavior covered by diff frame collapsed.
func TestDiffFrameCollapsed(t *testing.T) {
	lines := make([]DiffLine, 20)
	for i := 0; i < 20; i++ {
		lines[i] = DiffLine{Type: "context", Content: fmt.Sprintf("line %d", i)}
	}
	hunks := []DiffHunk{
		{
			OldStart: 1,
			NewStart: 1,
			Lines:    lines,
		},
	}

	frame := RenderDiffFrame("20 lines changed", hunks, false)

	if !strings.Contains(frame, "hidden") {
		t.Error("collapsed diff frame should contain 'hidden'")
	}
}

// ── BuildSummary tests ───────────────────────────────────────────────────────

func TestBuildSummary(t *testing.T) {
	// Meta only
	meta := "some meta"
	result := buildSummary(&meta, "")
	if result != "some meta" {
		t.Errorf("buildSummary(meta, \"\") = %q, want \"some meta\"", result)
	}

	// Status only
	result = buildSummary(nil, "✓")
	if result != "✓" {
		t.Errorf("buildSummary(nil, \"✓\") = %q, want \"✓\"", result)
	}

	// Both
	result = buildSummary(&meta, "✓")
	if result != "some meta  ✓" {
		t.Errorf("buildSummary(meta, \"✓\") = %q, want \"some meta  ✓\"", result)
	}

	// Empty meta
	empty := ""
	result = buildSummary(&empty, "✓")
	if result != "✓" {
		t.Errorf("buildSummary(empty, \"✓\") = %q, want \"✓\"", result)
	}

	// Both nil/empty
	result = buildSummary(nil, "")
	if result != "" {
		t.Errorf("buildSummary(nil, \"\") = %q, want empty", result)
	}
}

// ── FormatToolHeader tests ───────────────────────────────────────────────────

func TestToolHeaderFormat(t *testing.T) {
	h := FormatToolHeader("Update", "src/main.rs")
	if !strings.Contains(h, "⏺") {
		t.Error("tool header should contain bullet")
	}
	if !strings.Contains(h, "Update") {
		t.Error("tool header should contain display name")
	}
	if !strings.Contains(h, "src/main.rs") {
		t.Error("tool header should contain args")
	}
}

// TestToolHeaderFormatNoArgs verifies the behavior covered by tool header format no args.
func TestToolHeaderFormatNoArgs(t *testing.T) {
	h := FormatToolHeader("Status", "")
	if !strings.Contains(h, "⏺") {
		t.Error("tool header should contain bullet")
	}
	if !strings.Contains(h, "Status") {
		t.Error("tool header should contain display name")
	}
	// Should not contain empty parens
	if strings.Contains(h, "()") {
		t.Error("tool header should not contain empty parens when no args")
	}
}

// TestRunningToolHeaderRevealShimmersWholeDisplay verifies the behavior covered by running
// tool header reveal shimmers whole display.
func TestRunningToolHeaderRevealShimmersWholeDisplay(t *testing.T) {
	entry := bubbleEntry{
		ToolName:  "read_file",
		ToolInput: `{"path":"go/internal/tui/tool_display.go"}`,
		Running:   true,
	}

	lines := renderToolBlockRowWithFrame(entry, 120, false, 3, 1, 2)
	if len(lines) == 0 {
		t.Fatal("expected rendered tool lines")
	}
	header := lines[0]
	plain := stripANSI(header)

	for _, want := range []string{"◆ read running", "tool_display.go", "1/2"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("running header should contain %q after stripping ANSI; got %q", want, plain)
		}
	}
	if !strings.Contains(header, "[") {
		t.Fatalf("running header should include shimmer ANSI styling; got %q", header)
	}
	if visibleRuneLen(header) != len([]rune(plain)) {
		t.Fatalf("shimmer should not change visible width: visible=%d plain=%d header=%q", visibleRuneLen(header), len([]rune(plain)), header)
	}
}

// TestDoneToolHeaderDoesNotUseRunningReveal verifies the behavior covered by done tool header
// does not use running reveal.
func TestDoneToolHeaderDoesNotUseRunningReveal(t *testing.T) {
	entry := bubbleEntry{
		ToolName:  "read_file",
		ToolInput: `{"path":"go/internal/tui/tool_display.go"}`,
	}

	lines := renderToolBlockRowWithFrame(entry, 120, false, 3, 0, 0)
	if len(lines) == 0 {
		t.Fatal("expected rendered tool lines")
	}
	header := lines[0]
	plain := stripANSI(header)

	if strings.Contains(plain, "running") {
		t.Fatalf("done header should not contain running status; got %q", plain)
	}
	if !strings.Contains(plain, "◆ read") || !strings.Contains(plain, "tool_display.go") {
		t.Fatalf("done header should preserve tool label/detail; got %q", plain)
	}
}

// ── Helper ───────────────────────────────────────────────────────────────────

func strPtr(s string) *string {
	return &s
}
