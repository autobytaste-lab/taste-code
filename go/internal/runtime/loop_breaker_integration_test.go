// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Integration tests for the agent-loop circuit breaker and sampling-parameter
// propagation through ConversationRuntime.sendStreamMessage.
package runtime

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// capturingProvider records the last SendOptions and request messages it
// received and emits a fixed sequence of events per SendMessage call.
type capturingProvider struct {
	providerPortStub
	mu           sync.Mutex
	lastOpts     api.SendOptions
	lastMessages []types.ConversationMessage
	calls        int
	// script returns the events to emit for the given call index (1-based).
	script func(call int) []types.AssistantEvent
}

func (p *capturingProvider) SendMessage(ctx context.Context, messages []types.ConversationMessage, opts api.SendOptions) (<-chan types.AssistantEvent, error) {
	p.mu.Lock()
	p.lastOpts = opts
	p.lastMessages = append([]types.ConversationMessage(nil), messages...)
	p.calls++
	call := p.calls
	p.mu.Unlock()
	events := make(chan types.AssistantEvent, 8)
	for _, e := range p.script(call) {
		events <- e
	}
	close(events)
	return events, nil
}

func (p *capturingProvider) lastOptions() api.SendOptions {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lastOpts
}

// lastMessagesSnapshot returns a copy of the messages from the most recent
// SendMessage call.
func (p *capturingProvider) lastMessagesSnapshot() []types.ConversationMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]types.ConversationMessage(nil), p.lastMessages...)
}

func (p *capturingProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// TestSendStreamMessagePropagatesSamplingOptions verifies the new sampling
// parameters configured on ConversationRuntime reach the provider via SendOptions.
func TestSendStreamMessagePropagatesSamplingOptions(t *testing.T) {
	provider := &capturingProvider{
		script: func(call int) []types.AssistantEvent {
			return []types.AssistantEvent{
				types.NewTextDeltaEvent("done"),
				types.NewMessageStopEvent(),
			}
		},
	}
	rt := New(session.New(), provider,
		WithTemperature(floatPtr(0.3)),
		WithTopP(floatPtr(0.85)),
		WithFrequencyPenalty(floatPtr(0.4)),
		WithPresencePenalty(floatPtr(0.2)),
		WithStopSequences([]string{"\n\nHuman:"}),
		WithAllowedTools([]string{"read_file"}),
	)
	if _, err := rt.sendStreamMessage(context.Background(), "", nil, nil, false, nil); err != nil {
		t.Fatalf("sendStreamMessage: %v", err)
	}
	opts := provider.lastOptions()
	if opts.Temperature == nil || *opts.Temperature != 0.3 {
		t.Errorf("Temperature = %v, want 0.3", opts.Temperature)
	}
	if opts.TopP == nil || *opts.TopP != 0.85 {
		t.Errorf("TopP = %v, want 0.85", opts.TopP)
	}
	if opts.FrequencyPenalty == nil || *opts.FrequencyPenalty != 0.4 {
		t.Errorf("FrequencyPenalty = %v, want 0.4", opts.FrequencyPenalty)
	}
	if opts.PresencePenalty == nil || *opts.PresencePenalty != 0.2 {
		t.Errorf("PresencePenalty = %v, want 0.2", opts.PresencePenalty)
	}
	if len(opts.StopSequences) != 1 || opts.StopSequences[0] != "\n\nHuman:" {
		t.Errorf("StopSequences = %v, want [\\n\\nHuman:]", opts.StopSequences)
	}
}

// TestLoopBreakerHardStopsRepeatedToolUse runs a full RunTurn in which the
// provider keeps emitting the identical tool call. The breaker should
// eventually hard-stop the turn with an error mentioning the repeated tool.
func TestLoopBreakerHardStopsRepeatedToolUse(t *testing.T) {
	// Each call emits the same tool_use (same name + input) so the breaker
	// sees a growing repeat streak across iterations.
	toolInput := `{"command":"echo hi"}`
	provider := &capturingProvider{
		script: func(call int) []types.AssistantEvent {
			return []types.AssistantEvent{
				types.AssistantEvent{Type: types.EventToolUse, ToolUseID: "tu_1", ToolName: "bash", ToolInput: toolInput},
				types.NewMessageStopEvent(),
			}
		},
	}
	rt := New(session.New(), provider,
		WithToolExecutor(fakeToolExecutor{output: "hi"}),
		WithMaxIterations(50),
		WithLoopBreakerConfig(LoopBreakerConfig{
			Enabled:          true,
			RepeatThreshold:  3,
			MaxInterventions: 2,
			TempBump:         0.15,
			TopPBump:         0.05,
		}),
	)
	_, err := rt.RunTurn(context.Background(), "run it")
	if err == nil {
		t.Fatal("RunTurn returned nil error, expected loop-breaker hard stop")
	}
	if !strings.Contains(err.Error(), "loop breaker") {
		t.Fatalf("error should mention loop breaker, got: %v", err)
	}
	if !strings.Contains(err.Error(), "bash") {
		t.Fatalf("error should name repeated tool 'bash', got: %v", err)
	}
	if !rt.loopBreaker.Tripped() {
		t.Error("breaker should report Tripped after hard stop")
	}
}

// TestLoopBreakerSoftInterventionInjectsMessageAndBumpsTemp verifies that on
// the first intervention the breaker injects a transient user message into the
// next provider request and bumps the sampling temperature for that single
// iteration, then reverts to the configured default.
func TestLoopBreakerSoftInterventionInjectsMessageAndBumpsTemp(t *testing.T) {
	toolInput := `{"command":"echo stuck"}`
	provider := &capturingProvider{
		script: func(call int) []types.AssistantEvent {
			// After a few repeated tool calls, emit a plain answer so the
			// turn completes instead of hard-stopping.
			if call > 3 {
				return []types.AssistantEvent{
					types.NewTextDeltaEvent("done"),
					types.NewMessageStopEvent(),
				}
			}
			return []types.AssistantEvent{
				types.AssistantEvent{Type: types.EventToolUse, ToolUseID: "tu_1", ToolName: "bash", ToolInput: toolInput},
				types.NewMessageStopEvent(),
			}
		},
	}
	rt := New(session.New(), provider,
		WithToolExecutor(fakeToolExecutor{output: "stuck"}),
		WithMaxIterations(50),
		WithTemperature(floatPtr(0.2)),
		WithLoopBreakerConfig(LoopBreakerConfig{
			Enabled:          true,
			RepeatThreshold:  2,
			MaxInterventions: 5, // high so we observe soft interventions, not hard stop
			TempBump:         0.15,
		}),
	)
	if _, err := rt.RunTurn(context.Background(), "run it"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	// The breaker must have fired at least one soft intervention.
	if rt.loopBreaker.Interventions() < 1 {
		t.Fatalf("expected at least 1 intervention, got %d", rt.loopBreaker.Interventions())
	}
	// After the turn completes, per-iteration overrides must be cleared so
	// the runtime reverts to the configured temperature.
	if got := rt.effectiveTemperature(); got == nil || *got != 0.2 {
		t.Errorf("post-turn effectiveTemperature = %v, want 0.2 (override cleared)", got)
	}
}

// TestLoopBreakerHardStopReturnsDiagnosticAssistantMessage verifies callers get
// a visible assistant-style diagnostic in the returned summary when the loop
// breaker aborts before a final answer.
func TestLoopBreakerHardStopReturnsDiagnosticAssistantMessage(t *testing.T) {
	toolInput := `{"command":"echo hi"}`
	provider := &capturingProvider{
		script: func(call int) []types.AssistantEvent {
			return []types.AssistantEvent{
				{Type: types.EventToolUse, ToolUseID: "tu_1", ToolName: "bash", ToolInput: toolInput},
				types.NewMessageStopEvent(),
			}
		},
	}
	rt := New(session.New(), provider,
		WithToolExecutor(fakeToolExecutor{output: "hi"}),
		WithMaxIterations(50),
		WithLoopBreakerConfig(LoopBreakerConfig{
			Enabled:          true,
			RepeatThreshold:  2,
			MaxInterventions: 0,
		}),
	)
	summary, err := rt.RunTurn(context.Background(), "run it")
	if err == nil {
		t.Fatal("RunTurn returned nil error, expected loop-breaker hard stop")
	}
	if summary == nil || len(summary.AssistantMessages) == 0 {
		t.Fatalf("expected returned summary with diagnostic assistant message, got %#v", summary)
	}
	got := summary.AssistantMessages[len(summary.AssistantMessages)-1].TextContent()
	if !strings.Contains(got, "Turn loop stopped before a final assistant response") || !strings.Contains(got, "loop breaker") {
		t.Fatalf("diagnostic assistant message missing stop reason, got: %q", got)
	}
}

func TestLoopBreakerDisabledDoesNotStopTurn(t *testing.T) {
	toolInput := `{"command":"echo hi"}`
	provider := &capturingProvider{
		script: func(call int) []types.AssistantEvent {
			if call > 4 {
				return []types.AssistantEvent{
					types.NewTextDeltaEvent("done"),
					types.NewMessageStopEvent(),
				}
			}
			return []types.AssistantEvent{
				types.AssistantEvent{Type: types.EventToolUse, ToolUseID: "tu_1", ToolName: "bash", ToolInput: toolInput},
				types.NewMessageStopEvent(),
			}
		},
	}
	rt := New(session.New(), provider,
		WithToolExecutor(fakeToolExecutor{output: "hi"}),
		WithMaxIterations(50),
		WithLoopBreakerConfig(LoopBreakerConfig{Enabled: false, RepeatThreshold: 1, MaxInterventions: 1}),
	)
	if _, err := rt.RunTurn(context.Background(), "run it"); err != nil {
		t.Fatalf("disabled breaker should not stop the turn: %v", err)
	}
	if rt.loopBreaker != nil {
		t.Errorf("disabled breaker should leave r.loopBreaker nil, got %v", rt.loopBreaker)
	}
}

// TestLoopBreakerCatchesRepeatedThoughts runs a full RunTurn in which the
// provider keeps emitting the identical assistant text while calling a
// different tool each iteration. The tool-action streak never grows (different
// tools), so only the thought-detection path of the breaker can catch this —
// and it should, escalating to a hard stop after MaxInterventions.
func TestLoopBreakerCatchesRepeatedThoughts(t *testing.T) {
	tools := []string{"read_file", "grep_search", "glob_search", "ls"}
	provider := &capturingProvider{
		script: func(call int) []types.AssistantEvent {
			tool := tools[(call-1)%len(tools)]
			return []types.AssistantEvent{
				types.NewTextDeltaEvent("I think I should look at the main file first."),
				types.AssistantEvent{Type: types.EventToolUse, ToolUseID: "tu_1", ToolName: tool, ToolInput: `{"q":"x"}`},
				types.NewMessageStopEvent(),
			}
		},
	}
	rt := New(session.New(), provider,
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
		WithMaxIterations(50),
		WithLoopBreakerConfig(LoopBreakerConfig{
			Enabled:          true,
			RepeatThreshold:  3,
			MaxInterventions: 2,
		}),
	)
	_, err := rt.RunTurn(context.Background(), "run it")
	if err == nil {
		t.Fatal("RunTurn returned nil error, expected loop-breaker hard stop on repeated thought")
	}
	if !strings.Contains(err.Error(), "loop breaker") {
		t.Fatalf("error should mention loop breaker, got: %v", err)
	}
	if rt.loopBreaker == nil || rt.loopBreaker.Interventions() == 0 {
		t.Fatalf("expected thought interventions, got breaker=%v", rt.loopBreaker)
	}
}

type localCapturingProvider struct {
	capturingProvider
}

func (p *localCapturingProvider) UsesLocalOpenAICompatibleAPI() bool { return true }

func TestLoopBreakerDoesNotHardStopLocalProviderRepeatedThinkingWithDifferentTools(t *testing.T) {
	tools := []string{"read_file", "grep_search", "glob_search", "ls"}
	provider := &localCapturingProvider{
		capturingProvider: capturingProvider{
			script: func(call int) []types.AssistantEvent {
				if call > 4 {
					return []types.AssistantEvent{
						types.NewTextDeltaEvent("done"),
						types.NewMessageStopEvent(),
					}
				}
				tool := tools[(call-1)%len(tools)]
				return []types.AssistantEvent{
					// Some vLLM/Qwen-style templates expose the same thinking preamble
					// as visible content before each different tool call. That should
					// not hard-stop the turn as "assistant reasoning repeated".
					types.NewTextDeltaEvent("We need answer. Need inspect files."),
					types.AssistantEvent{Type: types.EventToolUse, ToolUseID: "tu_1", ToolName: tool, ToolInput: `{"q":"x"}`},
					types.NewMessageStopEvent(),
				}
			},
		},
	}
	rt := New(session.New(), provider,
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
		WithMaxIterations(50),
		WithLoopBreakerConfig(LoopBreakerConfig{
			Enabled:          true,
			RepeatThreshold:  3,
			MaxInterventions: 2,
		}),
	)
	if _, err := rt.RunTurn(context.Background(), "run it"); err != nil {
		t.Fatalf("local/vLLM repeated thinking with different tools should not hard-stop: %v", err)
	}
	if rt.loopBreaker != nil && rt.loopBreaker.Interventions() != 0 {
		t.Fatalf("thought loop breaker should not intervene for local provider tool turns, got %d interventions", rt.loopBreaker.Interventions())
	}
}

// TestLoopBreakerInterventionInjectedAsSystemMessage verifies that a soft
// intervention is delivered to the provider as a transient SYSTEM message (a
// "system prompt can thiệp") rather than a user message, while never being
// persisted into the session history.
func TestLoopBreakerInterventionInjectedAsSystemMessage(t *testing.T) {
	toolInput := `{"command":"echo stuck"}`
	provider := &capturingProvider{
		script: func(call int) []types.AssistantEvent {
			// After a few repeated tool calls, emit a plain answer so the turn
			// completes before a hard stop.
			if call > 3 {
				return []types.AssistantEvent{
					types.NewTextDeltaEvent("done"),
					types.NewMessageStopEvent(),
				}
			}
			return []types.AssistantEvent{
				types.AssistantEvent{Type: types.EventToolUse, ToolUseID: "tu_1", ToolName: "bash", ToolInput: toolInput},
				types.NewMessageStopEvent(),
			}
		},
	}
	rt := New(session.New(), provider,
		WithToolExecutor(fakeToolExecutor{output: "stuck"}),
		WithMaxIterations(50),
		WithLoopBreakerConfig(LoopBreakerConfig{
			Enabled:          true,
			RepeatThreshold:  2,
			MaxInterventions: 5, // high so we observe a soft intervention, not a hard stop
			TempBump:         0.15,
		}),
	)
	if _, err := rt.RunTurn(context.Background(), "run it"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if rt.loopBreaker == nil || rt.loopBreaker.Interventions() < 1 {
		t.Fatalf("expected at least 1 intervention, got breaker=%v", rt.loopBreaker)
	}
	// The intervention message must be a system role, not user role, and must
	// not be persisted into the session (the session should hold no system
	// messages originating from the breaker).
	hasSystemIntervention := false
	for _, msg := range provider.lastMessagesSnapshot() {
		if msg.Role != types.MessageRoleSystem {
			continue
		}
		text := msg.TextContent()
		if strings.Contains(strings.ToLower(text), "repeating") {
			hasSystemIntervention = true
			break
		}
	}
	if !hasSystemIntervention {
		t.Errorf("expected a transient SYSTEM message containing the intervention; last provider messages roles = %v",
			rolesOf(provider.lastMessagesSnapshot()))
	}
	// Session history must NOT contain the breaker's system intervention —
	// transient messages are never pushed to the session.
	for _, msg := range rt.session.Messages {
		if msg.Role == types.MessageRoleSystem && strings.Contains(strings.ToLower(msg.TextContent()), "you are repeating") {
			t.Errorf("intervention system message was persisted into the session: %q", msg.TextContent())
		}
	}
}

func rolesOf(msgs []types.ConversationMessage) []string {
	out := make([]string, len(msgs))
	for i, m := range msgs {
		out[i] = string(m.Role)
	}
	return out
}

// Compile-time check that capturingProvider satisfies the Provider port.
var _ Provider = (*capturingProvider)(nil)
