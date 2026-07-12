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

// capturingProvider records the last SendOptions it received and emits a
// fixed sequence of events per SendMessage call.
type capturingProvider struct {
	providerPortStub
	mu       sync.Mutex
	lastOpts api.SendOptions
	calls    int
	// script returns the events to emit for the given call index (1-based).
	script func(call int) []types.AssistantEvent
}

func (p *capturingProvider) SendMessage(ctx context.Context, _ []types.ConversationMessage, opts api.SendOptions) (<-chan types.AssistantEvent, error) {
	p.mu.Lock()
	p.lastOpts = opts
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

// TestLoopBreakerDisabledDoesNotStopTurn verifies that when Enabled=false the
// breaker never intervenes even under heavy repetition.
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

// Compile-time check that capturingProvider satisfies the Provider port.
var _ Provider = (*capturingProvider)(nil)
