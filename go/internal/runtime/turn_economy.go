// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

type TurnEconomyMode string

const (
	TurnEconomyOff          TurnEconomyMode = "off"
	TurnEconomyConservative TurnEconomyMode = "conservative"
	TurnEconomyBalanced     TurnEconomyMode = "balanced"
	TurnEconomyAggressive   TurnEconomyMode = "aggressive"
)

type TurnEconomyPolicy struct {
	mode TurnEconomyMode
}

func NewTurnEconomyPolicy(cfg config.TurnEconomyConfig) TurnEconomyPolicy {
	return TurnEconomyPolicy{mode: normalizeTurnEconomyMode(cfg.Mode)}
}

func normalizeTurnEconomyMode(mode string) TurnEconomyMode {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "off":
		return TurnEconomyOff
	case "conservative":
		return TurnEconomyConservative
	case "balanced":
		return TurnEconomyBalanced
	case "aggressive":
		return TurnEconomyAggressive
	default:
		return TurnEconomyBalanced
	}
}

func (p TurnEconomyPolicy) Mode() TurnEconomyMode {
	return p.mode
}

func (p TurnEconomyPolicy) Enabled() bool {
	return p.mode != TurnEconomyOff
}

func (p TurnEconomyPolicy) InitialGuidance() string {
	switch p.mode {
	case TurnEconomyOff:
		return ""
	case TurnEconomyConservative:
		return strings.TrimSpace(`Turn economy guidance: Gather evidence efficiently. Batch independent read-only lookups when safe. Preserve quality over speed, and only synthesize when evidence is sufficient. For requested code work, act on sufficient evidence with the appropriate tool and only provide the final answer after the requested work is complete.`)
	case TurnEconomyAggressive:
		return strings.TrimSpace(`Turn economy guidance: Gather evidence efficiently. Batch independent read-only lookups in one tool round when possible. After one useful evidence round, strongly prefer either the next concrete implementation action or a final answer, depending on the user's request. Do not call more tools unless you can name the specific missing fact. If blocked, ask one focused follow-up.`)
	default:
		return strings.TrimSpace(`Turn economy guidance: Gather evidence efficiently. Batch independent read-only lookups when possible instead of inspecting one file at a time. After one useful evidence-gathering round, either synthesize the answer or proceed with the next concrete implementation action, depending on the user's request. Do not call more tools unless you can name the specific missing fact. If blocked, ask one focused follow-up.`)
	}
}

type TurnEconomyToolKind string

const (
	TurnEconomyToolRead     TurnEconomyToolKind = "read"
	TurnEconomyToolWrite    TurnEconomyToolKind = "write"
	TurnEconomyToolExternal TurnEconomyToolKind = "external"
	TurnEconomyToolUnknown  TurnEconomyToolKind = "unknown"
)

type TurnEconomyToolObservation struct {
	ToolName string
	Kind     TurnEconomyToolKind
	Success  bool
	Empty    bool
}

type TurnEconomyDiagnostics struct {
	Mode                   string
	ModelRequests          int
	ToolRounds             int
	ToolCalls              int
	ReadToolCalls          int
	WriteToolCalls         int
	ExternalToolCalls      int
	UnknownToolCalls       int
	UsefulEvidenceObserved bool
	FinalAnswerNudgeSent   bool
	TerminalOutcome        string
}

type TurnEconomyTurnState struct {
	ModelRequests          int
	ToolRounds             int
	ToolCalls              int
	ReadToolCalls          int
	WriteToolCalls         int
	ExternalToolCalls      int
	UnknownToolCalls       int
	UsefulEvidenceObserved bool
	FinalAnswerNudgeSent   bool
	TerminalOutcome        string
}

func NewTurnEconomyTurnState() *TurnEconomyTurnState {
	return &TurnEconomyTurnState{}
}

func (s *TurnEconomyTurnState) RecordModelRequest() {
	if s == nil {
		return
	}
	s.ModelRequests++
}

func (s *TurnEconomyTurnState) RecordToolRound(observations []TurnEconomyToolObservation) {
	if s == nil {
		return
	}
	s.ToolRounds++
	usefulRead := false
	unsafe := false
	for _, obs := range observations {
		s.ToolCalls++
		switch obs.Kind {
		case TurnEconomyToolRead:
			s.ReadToolCalls++
			if obs.Success && !obs.Empty {
				usefulRead = true
			}
		case TurnEconomyToolWrite:
			s.WriteToolCalls++
			unsafe = true
		case TurnEconomyToolExternal:
			s.ExternalToolCalls++
			unsafe = true
		default:
			s.UnknownToolCalls++
			unsafe = true
		}
		if !obs.Success {
			unsafe = true
		}
	}
	if usefulRead && !unsafe {
		s.UsefulEvidenceObserved = true
	}
}

func (s *TurnEconomyTurnState) Diagnostics(mode TurnEconomyMode) TurnEconomyDiagnostics {
	if s == nil {
		return TurnEconomyDiagnostics{Mode: string(mode)}
	}
	return TurnEconomyDiagnostics{
		Mode:                   string(mode),
		ModelRequests:          s.ModelRequests,
		ToolRounds:             s.ToolRounds,
		ToolCalls:              s.ToolCalls,
		ReadToolCalls:          s.ReadToolCalls,
		WriteToolCalls:         s.WriteToolCalls,
		ExternalToolCalls:      s.ExternalToolCalls,
		UnknownToolCalls:       s.UnknownToolCalls,
		UsefulEvidenceObserved: s.UsefulEvidenceObserved,
		FinalAnswerNudgeSent:   s.FinalAnswerNudgeSent,
		TerminalOutcome:        s.TerminalOutcome,
	}
}

func classifyTurnEconomyTool(toolName string) TurnEconomyToolKind {
	switch strings.TrimSpace(toolName) {
	case "read_file", "grep_search", "rg", "glob_search", "codebase_explore", "knowledge_graph_search", "knowledge_graph_query", "knowledge_graph_status", "knowledge_graph_related_context", "knowledge_graph_architecture", "lsp", "model_registry_status", "model_route_preview":
		return TurnEconomyToolRead
	case "write_file", "edit_file", "notebook_edit", "config", "remote_trigger":
		return TurnEconomyToolWrite
	case "web_fetch", "web_search", "browser_start", "browser_navigate", "browser_click", "browser_type", "browser_press", "mcp", "list_mcp_resources", "read_mcp_resource", "mcp_auth":
		return TurnEconomyToolExternal
	default:
		return TurnEconomyToolUnknown
	}
}

func (p TurnEconomyPolicy) FinalAnswerNudge(state *TurnEconomyTurnState) string {
	return p.FinalAnswerNudgeForPrompt(state, "")
}

func (p TurnEconomyPolicy) FinalAnswerNudgeForPrompt(state *TurnEconomyTurnState, prompt string) string {
	if !p.Enabled() || state == nil || state.FinalAnswerNudgeSent || !state.UsefulEvidenceObserved {
		return ""
	}
	if turnEconomyPromptNeedsImplementation(prompt) {
		state.FinalAnswerNudgeSent = true
		return "Turn economy: You have completed a useful safe evidence round. The user's request is code work; if evidence is sufficient, make the next appropriate code or tool change now. Only provide the final answer after the requested work is complete. Do not call more read-only tools unless you can name the specific missing fact."
	}
	var nudge string
	switch p.mode {
	case TurnEconomyConservative:
		nudge = "Turn economy: If the evidence is sufficient, synthesize the final answer now. If a specific fact is missing, ask one focused follow-up instead of broad exploration."
	case TurnEconomyAggressive:
		nudge = "Turn economy: You have completed a useful safe evidence round. Strongly prefer to synthesize the final answer now. Do not call more tools unless you can name the exact missing fact. Mention uncertainty when evidence is incomplete."
	default:
		nudge = "Turn economy: You have completed a useful safe evidence round. If the evidence is sufficient, synthesize the final answer now. Do not call more tools unless you can name the specific missing fact. Mention uncertainty when evidence is incomplete."
	}
	state.FinalAnswerNudgeSent = true
	return nudge
}

func turnEconomyPromptNeedsImplementation(prompt string) bool {
	return searchPromptImpliesImplementation(prompt)
}
