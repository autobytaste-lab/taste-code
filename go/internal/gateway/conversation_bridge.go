// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ConversationRuntimeBridge is a production RuntimeBridge backed by
// ConversationRuntime.RunTurn. Unlike MemoryRuntimeBridge (which is a no-op
// stand-in), this bridge actually drives the agent loop: each session owns a
// fresh *session.Session + *api.Client + runtime.TurnRunner (backed by
// *runtime.ConversationRuntime), and
// SendMessage runs a full turn whose streamed events (text deltas, tool calls,
// tool results) are published to subscribers as RuntimeEvents.
//
// This is the Phase 3 deliverable from design docs/designs/.../...md §12: it
// connects the Gateway's /sessions/* surface to the real execution engine, so
// those endpoints stop returning 503 runtime_unavailable.
type ConversationRuntimeBridge struct {
	mu          sync.Mutex
	clock       Clock
	cfg         *config.RuntimeConfig
	repo        Repository // resolves projectID → workspace path
	sessions    map[SessionID]*bridgeSession
	subscribers map[SessionID]map[chan RuntimeEvent]struct{}

	// maxIterations caps tool-use iterations per turn. 0 = unbounded (the
	// runtime default). KB callers should set a sane cap.
	maxIterations int
}

type bridgeSession struct {
	view    RuntimeSessionView
	runtime runtime.TurnRunner
	sess    *session.Session
	// turnMu serializes turns within one session: the runtime mutates
	// sess.Messages and is not safe for concurrent turns on the same session.
	turnMu sync.Mutex
}

// NewConversationRuntimeBridge constructs a bridge. cfg must be a loaded
// RuntimeConfig (config.LoadFromDir); repo is used to resolve a project's
// workspace path so file tools operate in the right directory.
func NewConversationRuntimeBridge(cfg *config.RuntimeConfig, repo Repository, clock Clock) *ConversationRuntimeBridge {
	if clock == nil {
		clock = time.Now
	}
	return &ConversationRuntimeBridge{
		clock:         clock,
		cfg:           cfg,
		repo:          repo,
		sessions:      map[SessionID]*bridgeSession{},
		subscribers:   map[SessionID]map[chan RuntimeEvent]struct{}{},
		maxIterations: 50,
	}
}

// WithMaxIterations sets the per-turn tool-use cap. Builder-style.
func (b *ConversationRuntimeBridge) WithMaxIterations(n int) *ConversationRuntimeBridge {
	b.maxIterations = n
	return b
}

// StartSession creates a new agent session bound to the project's workspace.
func (b *ConversationRuntimeBridge) StartSession(ctx context.Context, projectID ProjectID, initialPrompt string) (RuntimeSessionView, error) {
	// Resolve the workspace path for this project.
	workspaceRoot := ""
	if b.repo != nil {
		if project, found, err := b.repo.GetProject(ctx, projectID); err == nil && found {
			workspaceRoot = project.WorkspacePath
		}
	}

	client, err := api.NewClient(b.cfg)
	if err != nil {
		return RuntimeSessionView{}, fmt.Errorf("build api client: %w", err)
	}

	sess := session.New()
	if workspaceRoot != "" {
		sess = sess.WithWorkspaceRoot(workspaceRoot)
	}
	sess.Model = client.Model()

	opts := []runtime.Option{
		runtime.WithMaxIterations(b.maxIterations),
		runtime.WithPermissionPolicy(
			runtime.NewPermissionPolicy(runtime.PermissionWorkspaceWrite, nil, nil, nil)),
	}
	// Inherit sampling parameters and (when explicitly configured) the
	// circuit-breaker settings from the loaded config. The constructor also
	// attaches a default-on breaker, so sessions are protected even when the
	// config omits these keys; applying them here only lets the file settings
	// take precedence.
	opts = append(opts, gatewayRuntimeFeatureOptions(&b.cfg.FeatureConfig)...)
	if workspaceRoot != "" {
		opts = append(opts, runtime.WithWorkspacePromptContext(workspaceRoot))
	}
	rt := runtime.NewWithDependencies(runtime.ConversationRuntimeDependencies{
		Session:       sess,
		Provider:      client,
		ToolExecutor:  runtime.NewToolExecutor(workspaceRoot),
		Logger:        logger.Default(),
		WorkspaceRoot: workspaceRoot,
	}, opts...)

	now := b.clock().UTC()
	view := RuntimeSessionView{
		ID:        SessionID("sess-" + randomToken(9)),
		ProjectID: projectID,
		State:     RuntimeSessionReady,
		CreatedAt: now,
		UpdatedAt: now,
	}

	b.mu.Lock()
	b.sessions[view.ID] = &bridgeSession{view: view, runtime: rt, sess: sess}
	b.mu.Unlock()

	b.publish(view.ID, RuntimeEvent{
		ID:        "evt-" + randomToken(9),
		SessionID: view.ID,
		ProjectID: projectID,
		Event:     RuntimeEventSessionStarted,
		Payload:   map[string]any{"initial_prompt": initialPrompt},
		CreatedAt: now,
	})
	return view, nil
}

// SendMessage kicks off a full RunTurn for the message text. It returns
// immediately with a synthetic message-echo event (matching the memory bridge's
// contract); the actual assistant tokens/tools stream asynchronously to
// subscribers via Subscribe. RunTurn blocks in a goroutine.
func (b *ConversationRuntimeBridge) SendMessage(ctx context.Context, sessionID SessionID, text string) (RuntimeEvent, error) {
	b.mu.Lock()
	bs, ok := b.sessions[sessionID]
	b.mu.Unlock()
	if !ok {
		return RuntimeEvent{}, fmt.Errorf("session not found")
	}

	now := b.clock().UTC()
	echo := RuntimeEvent{
		ID:        "evt-" + randomToken(9),
		SessionID: sessionID,
		ProjectID: bs.view.ProjectID,
		Event:     RuntimeEventMessage,
		Payload:   map[string]any{"text": text},
		CreatedAt: now,
	}
	b.publish(sessionID, echo)

	// Run the turn asynchronously so SendMessage returns 202 Accepted, matching
	// the gateway's existing contract (handleRuntimeMessage returns the echo;
	// clients read /events for the streamed response).
	go b.runTurn(bs, text)

	return echo, nil
}

// runTurn executes a full turn and publishes streamed events. It holds the
// session's turnMu for the duration — one turn at a time per session.
func (b *ConversationRuntimeBridge) runTurn(bs *bridgeSession, userInput string) {
	bs.turnMu.Lock()
	defer bs.turnMu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, err := bs.runtime.RunTurn(ctx, userInput,
		runtime.WithStreamCallback(func(event types.AssistantEvent) {
			b.translateAndPublish(bs, event)
		}),
	)
	if err != nil {
		b.publish(bs.view.ID, RuntimeEvent{
			ID:        "evt-" + randomToken(9),
			SessionID: bs.view.ID,
			ProjectID: bs.view.ProjectID,
			Event:     RuntimeEventMessage,
			Payload:   map[string]any{"error": err.Error()},
			CreatedAt: b.clock().UTC(),
		})
	}
}

// translateAndPublish converts a types.AssistantEvent (the raw turn stream) into
// gateway RuntimeEvents and publishes them to subscribers.
func (b *ConversationRuntimeBridge) translateAndPublish(bs *bridgeSession, event types.AssistantEvent) {
	var payload map[string]any
	var eventType RuntimeEventType
	now := b.clock().UTC()

	switch {
	case event.IsText():
		// Accumulate text deltas into "text". Clients concatenate.
		eventType = RuntimeEventMessage
		payload = map[string]any{"delta": event.TextDelta}
	case event.Type == types.EventToolUse:
		eventType = RuntimeEventMessage
		payload = map[string]any{
			"tool_use_id": event.ToolUseID,
			"tool_name":   event.ToolName,
			"input":       event.ToolInput,
			"kind":        "tool_use",
		}
	case event.Type == types.EventToolResult:
		eventType = RuntimeEventToolResult
		payload = map[string]any{
			"tool_use_id": event.ToolUseID,
			"tool_name":   event.ToolName,
			"output":      event.ToolOutput,
			"is_error":    event.IsError,
		}
	default:
		// Usage, message boundaries, reasoning, compaction — not surfaced on the
		// gateway channel for now. Extend here when the UI needs them.
		return
	}

	b.publish(bs.view.ID, RuntimeEvent{
		ID:        "evt-" + randomToken(9),
		SessionID: bs.view.ID,
		ProjectID: bs.view.ProjectID,
		Event:     eventType,
		Payload:   payload,
		CreatedAt: now,
	})
}

// ExecuteTool runs a single tool by name via the global tool registry. The
// ConversationRuntime does not expose a standalone "run one tool" entrypoint,
// so we delegate to the executor directly (matching the memory bridge's shim).
func (b *ConversationRuntimeBridge) ExecuteTool(ctx context.Context, sessionID SessionID, toolName, input string) (ToolExecutionResult, error) {
	b.mu.Lock()
	bs, ok := b.sessions[sessionID]
	b.mu.Unlock()
	if !ok {
		return ToolExecutionResult{}, fmt.Errorf("session not found")
	}
	// Use the runtime's tool executor if available; otherwise fail clearly.
	exec := runtime.NewToolExecutor(bs.sess.WorkspaceRoot())
	output, err := exec.Execute(ctx, toolName, input)
	if err != nil {
		return ToolExecutionResult{}, err
	}
	result := ToolExecutionResult{
		ID:        "tool-" + randomToken(9),
		SessionID: sessionID,
		ToolName:  toolName,
		Input:     input,
		Output:    output,
		CreatedAt: b.clock().UTC(),
	}
	b.publish(sessionID, RuntimeEvent{
		ID:        "evt-" + randomToken(9),
		SessionID: sessionID,
		ProjectID: bs.view.ProjectID,
		Event:     RuntimeEventToolResult,
		Payload:   map[string]any{"tool_name": toolName, "output": output},
		CreatedAt: result.CreatedAt,
	})
	return result, nil
}

// Subscribe returns a channel of RuntimeEvents for the session. Mirrors
// MemoryRuntimeBridge.Subscribe exactly (buffered size 8, Once cancel).
func (b *ConversationRuntimeBridge) Subscribe(ctx context.Context, sessionID SessionID) (<-chan RuntimeEvent, func()) {
	ch := make(chan RuntimeEvent, 8)
	b.mu.Lock()
	if b.subscribers[sessionID] == nil {
		b.subscribers[sessionID] = map[chan RuntimeEvent]struct{}{}
	}
	b.subscribers[sessionID][ch] = struct{}{}
	b.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subscribers[sessionID], ch)
			b.mu.Unlock()
			close(ch)
		})
	}
	go func() {
		<-ctx.Done()
		cancel()
	}()
	return ch, cancel
}

// publish sends event to all subscribers of sessionID, non-blocking (drops if
// the buffered channel is full, matching the memory bridge).
func (b *ConversationRuntimeBridge) publish(sessionID SessionID, event RuntimeEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subscribers[sessionID] {
		select {
		case ch <- event:
		default:
		}
	}
}

// gatewayRuntimeFeatureOptions translates the parsed feature-config sampling
// parameters (temperature, top_p, frequency/presence penalty, stop sequences)
// and, when explicitly set, the loop-breaker settings into runtime Options for
// a gateway-backed session. Returns nil when cfg is nil so callers can spread
// the result unconditionally.
//
// The circuit breaker is enabled by default by the runtime constructor; this
// helper only applies it when the config explicitly opts in (Enabled=true) or
// out (Enabled=false), so a bare config still yields a protected session.
func gatewayRuntimeFeatureOptions(cfg *config.RuntimeFeatureConfig) []runtime.Option {
	if cfg == nil {
		return nil
	}
	opts := make([]runtime.Option, 0, 7)
	if cfg.Temperature != nil {
		opts = append(opts, runtime.WithTemperature(cfg.Temperature))
	}
	if cfg.TopP != nil {
		opts = append(opts, runtime.WithTopP(cfg.TopP))
	}
	if cfg.FrequencyPenalty != nil {
		opts = append(opts, runtime.WithFrequencyPenalty(cfg.FrequencyPenalty))
	}
	if cfg.PresencePenalty != nil {
		opts = append(opts, runtime.WithPresencePenalty(cfg.PresencePenalty))
	}
	if len(cfg.StopSequences) > 0 {
		opts = append(opts, runtime.WithStopSequences(cfg.StopSequences))
	}
	if cfg.LoopBreaker.Present {
		// An explicit "loop_breaker" block was parsed: honour it verbatim,
		// including an explicit opt-out. This takes precedence over the
		// constructor's default-on breaker.
		opts = append(opts, runtime.WithLoopBreakerConfig(runtime.LoopBreakerConfig{
			Enabled:          cfg.LoopBreaker.Enabled,
			RepeatThreshold:  cfg.LoopBreaker.RepeatThreshold,
			MaxInterventions: cfg.LoopBreaker.MaxInterventions,
			TempBump:         cfg.LoopBreaker.TempBump,
			TopPBump:         cfg.LoopBreaker.TopPBump,
		}))
	}
	// When no "loop_breaker" block exists, fall through: the runtime
	// constructor attaches a default-on breaker by itself.
	return opts
}
