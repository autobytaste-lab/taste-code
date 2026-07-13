// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"strings"
	"testing"
)

func TestFormatLiveToolActionKnownTools(t *testing.T) {
	tests := []struct {
		name string
		tool BubbleREPLToolBlock
		want string
	}{
		{"read file", BubbleREPLToolBlock{Name: "read_file", Input: `{"path":"go/internal/tui/bubble_repl.go"}`, Running: true}, "Reading go/internal/tui/bubble_repl.go"},
		{"write file", BubbleREPLToolBlock{Name: "write_file", Input: `{"path":"docs/spec.md"}`, Running: true}, "Writing docs/spec.md"},
		{"edit file", BubbleREPLToolBlock{Name: "edit_file", Input: `{"path":"go/internal/tui/tool_display.go"}`, Running: true}, "Editing go/internal/tui/tool_display.go"},
		{"rg search", BubbleREPLToolBlock{Name: "rg", Input: `{"pattern":"ToolUseID","path":"go/internal/tui"}`, Running: true}, "Searching for \"ToolUseID\" in go/internal/tui"},
		{"grep search", BubbleREPLToolBlock{Name: "grep_search", Input: `{"pattern":"tool call","path":"go/internal"}`, Running: true}, "Searching for \"tool call\" in go/internal"},
		{"glob search", BubbleREPLToolBlock{Name: "glob_search", Input: `{"pattern":"**/*tui*.go"}`, Running: true}, "Finding files matching **/*tui*.go"},
		{"bash", BubbleREPLToolBlock{Name: "bash", Input: `{"command":"go test ./go/internal/tui"}`, Running: true}, "Running go test ./go/internal/tui"},
		{"todo", BubbleREPLToolBlock{Name: "todo_write", Input: `{"todos":[]}`, Running: true}, "Updating task list"},
		{"AutoByTaste", BubbleREPLToolBlock{Name: "AutoByTaste", Input: `{"action":"run","name":"brainstorming"}`, Running: true}, "Running AutoByTaste brainstorming"},
		{"gsd", BubbleREPLToolBlock{Name: "gsd", Input: `{"action":"roadmap"}`, Running: true}, "Running GSD roadmap"},
		{"team create", BubbleREPLToolBlock{Name: "team_create", Input: `{"name":"demo"}`, Running: true}, "Starting agent team"},
		{"team get", BubbleREPLToolBlock{Name: "team_get", Input: `{"team_id":"abc"}`, Running: true}, "Checking agent team status"},
		{"team list", BubbleREPLToolBlock{Name: "team_list", Input: `{}`, Running: true}, "Checking agent team status"},
		{"team orchestrate", BubbleREPLToolBlock{Name: "team_orchestrate", Input: `{"team_id":"abc"}`, Running: true}, "Orchestrating agent team"},
		{"team cleanup", BubbleREPLToolBlock{Name: "team_cleanup", Input: `{"team_id":"abc"}`, Running: true}, "Cleaning up agent team"},
		{"team delete", BubbleREPLToolBlock{Name: "team_delete", Input: `{"team_id":"abc"}`, Running: true}, "Cleaning up agent team"},
		{"autonomous", BubbleREPLToolBlock{Name: "autonomous", Input: `{"action":"start"}`, Running: true}, "Running autonomous agents"},
		{"multi tool", BubbleREPLToolBlock{Name: "multi_tool_use.parallel", Input: `{"tool_uses":[]}`, Running: true}, "Running multiple tools"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatLiveToolAction(tt.tool)
			if !got.Known {
				t.Fatalf("Known = false, want true")
			}
			if got.Action != tt.want {
				t.Fatalf("Action = %q, want %q", got.Action, tt.want)
			}
		})
	}
}

func TestFormatLiveToolActionFallbacks(t *testing.T) {
	tests := []struct {
		name string
		tool BubbleREPLToolBlock
		want string
	}{
		{"read missing", BubbleREPLToolBlock{Name: "read_file", Input: `{}`, Running: true}, "Reading file"},
		{"write malformed", BubbleREPLToolBlock{Name: "write_file", Input: `{`, Running: true}, "Writing file"},
		{"search missing", BubbleREPLToolBlock{Name: "rg", Input: `{}`, Running: true}, "Searching"},
		{"glob missing", BubbleREPLToolBlock{Name: "glob_search", Input: `{}`, Running: true}, "Finding files"},
		{"bash missing", BubbleREPLToolBlock{Name: "bash", Input: `{}`, Running: true}, "Running shell command"},
		{"AutoByTaste missing", BubbleREPLToolBlock{Name: "AutoByTaste", Input: `{}`, Running: true}, "Running AutoByTaste"},
		{"gsd malformed", BubbleREPLToolBlock{Name: "gsd", Input: `{`, Running: true}, "Running GSD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatLiveToolAction(tt.tool)
			if !got.Known || got.Action != tt.want {
				t.Fatalf("summary = %#v, want known action %q", got, tt.want)
			}
		})
	}
}

func TestFormatLiveToolActionRedactsAndTruncates(t *testing.T) {
	secret := FormatLiveToolAction(BubbleREPLToolBlock{Name: "bash", Input: `{"command":"echo ok","token":"secret-token","stdin":"password=secret"}`, Running: true})
	if secret.Action != "Running echo ok" {
		t.Fatalf("Action = %q, want safe command only", secret.Action)
	}
	for _, forbidden := range []string{"secret-token", "password=secret", "stdin", "token"} {
		if strings.Contains(secret.Action, forbidden) {
			t.Fatalf("Action leaked %q: %q", forbidden, secret.Action)
		}
	}

	longPath := "go/internal/tui/" + strings.Repeat("very-long-directory/", 8) + "bubble_repl.go"
	pathSummary := FormatLiveToolAction(BubbleREPLToolBlock{Name: "read_file", Input: `{"path":"` + longPath + `"}`, Running: true})
	if !pathSummary.Known {
		t.Fatal("long path summary should be known")
	}
	if len(pathSummary.Action) > 96 {
		t.Fatalf("Action should be truncated to a compact length, got len=%d action=%q", len(pathSummary.Action), pathSummary.Action)
	}
	if !strings.Contains(pathSummary.Action, "…") {
		t.Fatalf("truncated action should contain ellipsis: %q", pathSummary.Action)
	}
}

func TestFormatLiveToolActionUnknownTool(t *testing.T) {
	got := FormatLiveToolAction(BubbleREPLToolBlock{Name: "custom_plugin", Input: `{"path":"x"}`, Running: true})
	if got.Known {
		t.Fatalf("Known = true, want false for unknown tool: %#v", got)
	}
	if got.Action != "" {
		t.Fatalf("Action = %q, want empty for unknown tool", got.Action)
	}
}

func TestSearchToolDisplayIsFriendly(t *testing.T) {
	if got := displayToolName("rg"); got != "search" {
		t.Fatalf("displayToolName(rg) = %q, want search", got)
	}

	entry := bubbleEntry{
		Role:      "tool",
		ToolName:  "rg",
		ToolInput: `{"pattern":"ToolUseID","path":"go/internal/tui","output_mode":"content"}`,
		Content: `{
			"mode":"content",
			"numFiles":6,
			"numLines":120,
			"appliedLimit":120,
			"filenames":["a.go","b.go","c.go","d.go","e.go","f.go"],
			"content":"go/internal/tui/bubble_repl.go: ToolUseID",
			"note":"Search narrowed with intent=code. Use intent=all to include those paths."
		}`,
	}
	view := stripANSI(strings.Join(renderToolBlock(entry, 100, true), "\n"))
	for _, want := range []string{"◆ search ToolUseID", "Found 120 lines across 6 files."} {
		if !strings.Contains(view, want) {
			t.Fatalf("friendly search view should contain %q:\n%s", want, view)
		}
	}
	for _, hidden := range []string{"◆ rg", "applied limit", "content 120 lines", "filenames 6 items", "mode content", "Search narrowed", "intent=all"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("search view leaked internal detail %q:\n%s", hidden, view)
		}
	}
}
