// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"fmt"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
)

func TestNormalizeTurnEconomyModeDefaultsToOff(t *testing.T) {
	if got := normalizeTurnEconomyMode(""); got != TurnEconomyOff {
		t.Fatalf("normalizeTurnEconomyMode(empty) = %q, want %q", got, TurnEconomyOff)
	}
}

func TestTurnEconomyGuidanceByMode(t *testing.T) {
	if got := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "off"}).InitialGuidance(); got != "" {
		t.Fatalf("off guidance = %q, want empty", got)
	}
	balanced := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "balanced"}).InitialGuidance()
	for _, want := range []string{"Gather evidence efficiently", "Batch independent read-only", "After one useful evidence"} {
		if !strings.Contains(balanced, want) {
			t.Fatalf("balanced guidance missing %q:\n%s", want, balanced)
		}
	}
	aggressive := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "aggressive"}).InitialGuidance()
	if !strings.Contains(aggressive, "next concrete implementation action or a final answer") {
		t.Fatalf("aggressive guidance missing task-aware action pressure:\n%s", aggressive)
	}
}

func TestClassifyTurnEconomyTool(t *testing.T) {
	cases := map[string]TurnEconomyToolKind{
		"read_file":                 TurnEconomyToolRead,
		"grep_search":               TurnEconomyToolRead,
		"glob_search":               TurnEconomyToolRead,
		"knowledge_graph_search":    TurnEconomyToolRead,
		"lsp":                       TurnEconomyToolRead,
		"write_file":                TurnEconomyToolWrite,
		"edit_file":                 TurnEconomyToolWrite,
		"bash":                      TurnEconomyToolUnknown,
		"web_fetch":                 TurnEconomyToolExternal,
		"browser_navigate":          TurnEconomyToolExternal,
		"mcp":                       TurnEconomyToolExternal,
		"plugin_specific_tool_name": TurnEconomyToolUnknown,
	}
	for name, want := range cases {
		if got := classifyTurnEconomyTool(name); got != want {
			t.Fatalf("classifyTurnEconomyTool(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestTurnEconomyUsefulEvidenceAndNudgeDecision(t *testing.T) {
	state := NewTurnEconomyTurnState()
	state.RecordModelRequest()
	state.RecordToolRound([]TurnEconomyToolObservation{
		{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: true, Empty: false},
	})
	if !state.UsefulEvidenceObserved {
		t.Fatal("UsefulEvidenceObserved = false, want true")
	}
	policy := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "balanced"})
	nudge := policy.FinalAnswerNudge(state)
	if !strings.Contains(nudge, "synthesize the final answer") {
		t.Fatalf("balanced nudge = %q, want final-answer synthesis", nudge)
	}
	if !state.FinalAnswerNudgeSent {
		t.Fatal("FinalAnswerNudgeSent = false, want true after nudge")
	}
}

func TestTurnEconomyNudgeContinuesImplementationPrompt(t *testing.T) {
	state := NewTurnEconomyTurnState()
	state.RecordToolRound([]TurnEconomyToolObservation{
		{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: true, Empty: false},
	})
	policy := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "balanced"})
	nudge := policy.FinalAnswerNudgeForPrompt(state, "let fix it in tastecode")
	for _, want := range []string{"code work", "make the next appropriate code or tool change now", "Only provide the final answer after the requested work is complete"} {
		if !strings.Contains(nudge, want) {
			t.Fatalf("implementation nudge missing %q:\n%s", want, nudge)
		}
	}
	if strings.Contains(nudge, "synthesize the final answer now") {
		t.Fatalf("implementation nudge should not ask for final synthesis:\n%s", nudge)
	}
	if !state.FinalAnswerNudgeSent {
		t.Fatal("FinalAnswerNudgeSent = false, want true after implementation nudge")
	}
}

func TestTurnEconomyOffNeverSendsNudgeForImplementationPrompt(t *testing.T) {
	state := NewTurnEconomyTurnState()
	state.RecordToolRound([]TurnEconomyToolObservation{
		{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: true, Empty: false},
	})
	policy := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "off"})
	if got := policy.FinalAnswerNudgeForPrompt(state, "let fix it in tastecode"); got != "" {
		t.Fatalf("off mode implementation nudge = %q, want empty", got)
	}
	if state.FinalAnswerNudgeSent {
		t.Fatal("FinalAnswerNudgeSent = true, want false when mode is off")
	}
}

func TestTurnEconomyDoesNotNudgeForUnknownOrEmptyResults(t *testing.T) {
	for _, obs := range [][]TurnEconomyToolObservation{
		{{ToolName: "unknown_tool", Kind: TurnEconomyToolUnknown, Success: true, Empty: false}},
		{{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: true, Empty: true}},
		{{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: false, Empty: false}},
	} {
		state := NewTurnEconomyTurnState()
		state.RecordToolRound(obs)
		policy := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "balanced"})
		if got := policy.FinalAnswerNudge(state); got != "" {
			t.Fatalf("FinalAnswerNudge(%+v) = %q, want empty", obs, got)
		}
	}
}

func TestWithTurnEconomyConfigSetsRuntimePolicy(t *testing.T) {
	sess := session.New()
	rt := New(sess, nil, WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "aggressive"}))
	if rt.turnEconomyPolicy.Mode() != TurnEconomyAggressive {
		t.Fatalf("runtime turn economy mode = %q, want aggressive", rt.turnEconomyPolicy.Mode())
	}
}

func TestTurnEconomyDiagnosticsContainOnlyCounts(t *testing.T) {
	state := NewTurnEconomyTurnState()
	state.RecordModelRequest()
	state.RecordToolRound([]TurnEconomyToolObservation{{ToolName: "read_file", Kind: TurnEconomyToolRead, Success: true, Empty: false}})
	diag := state.Diagnostics(TurnEconomyBalanced)
	formatted := fmt.Sprintf("%+v", diag)
	if strings.Contains(formatted, "read_file") || strings.Contains(formatted, "evidence") || strings.Contains(formatted, "prompt") {
		t.Fatalf("diagnostics leaked content or tool names: %s", formatted)
	}
	if diag.ModelRequests != 1 || diag.ToolCalls != 1 || diag.ReadToolCalls != 1 {
		t.Fatalf("unexpected diagnostics counts: %+v", diag)
	}
}
