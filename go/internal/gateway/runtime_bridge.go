// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type RuntimeSessionState string

type RuntimeEventType string

const (
	RuntimeSessionReady  RuntimeSessionState = "ready"
	RuntimeSessionClosed RuntimeSessionState = "closed"

	RuntimeEventSessionStarted RuntimeEventType = "session_started"
	RuntimeEventMessage        RuntimeEventType = "message"
	RuntimeEventToolResult     RuntimeEventType = "tool_result"
)

type GatewayToolExecutor interface {
	Execute(ctx context.Context, toolName string, input string) (string, error)
}

type RuntimeSessionView struct {
	ID        SessionID           `json:"id"`
	ProjectID ProjectID           `json:"project_id"`
	State     RuntimeSessionState `json:"state"`
	CreatedAt time.Time           `json:"created_at"`
	UpdatedAt time.Time           `json:"updated_at"`
}

type RuntimeEvent struct {
	ID        string           `json:"id"`
	SessionID SessionID        `json:"session_id"`
	ProjectID ProjectID        `json:"project_id"`
	Event     RuntimeEventType `json:"event"`
	Payload   map[string]any   `json:"payload"`
	CreatedAt time.Time        `json:"created_at"`
}

type ToolExecutionResult struct {
	ID        string    `json:"id"`
	SessionID SessionID `json:"session_id"`
	ToolName  string    `json:"tool_name"`
	Input     string    `json:"input"`
	Output    string    `json:"output"`
	CreatedAt time.Time `json:"created_at"`
}

type RuntimeBridge interface {
	StartSession(ctx context.Context, projectID ProjectID, initialPrompt string) (RuntimeSessionView, error)
	SendMessage(ctx context.Context, sessionID SessionID, text string) (RuntimeEvent, error)
	ExecuteTool(ctx context.Context, sessionID SessionID, toolName string, input string) (ToolExecutionResult, error)
	Subscribe(ctx context.Context, sessionID SessionID) (<-chan RuntimeEvent, func())
}

type MemoryRuntimeBridge struct {
	mu          sync.Mutex
	clock       Clock
	executor    GatewayToolExecutor
	sessions    map[SessionID]RuntimeSessionView
	subscribers map[SessionID]map[chan RuntimeEvent]struct{}
}

// NewMemoryRuntimeBridge constructs and returns memory runtime bridge.
func NewMemoryRuntimeBridge(clock Clock) *MemoryRuntimeBridge {
	if clock == nil {
		clock = time.Now
	}
	return &MemoryRuntimeBridge{
		clock:       clock,
		sessions:    map[SessionID]RuntimeSessionView{},
		subscribers: map[SessionID]map[chan RuntimeEvent]struct{}{},
	}
}

// MemoryRuntimeBridge.SetToolExecutor sets tool executor for the MemoryRuntimeBridge receiver.
func (b *MemoryRuntimeBridge) SetToolExecutor(executor GatewayToolExecutor) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.executor = executor
}

// MemoryRuntimeBridge.StartSession starts session for the MemoryRuntimeBridge receiver.
func (b *MemoryRuntimeBridge) StartSession(_ context.Context, projectID ProjectID, initialPrompt string) (RuntimeSessionView, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.clock().UTC()
	session := RuntimeSessionView{ID: SessionID("sess-" + randomToken(9)), ProjectID: projectID, State: RuntimeSessionReady, CreatedAt: now, UpdatedAt: now}
	b.sessions[session.ID] = session
	b.publishLocked(RuntimeEvent{ID: "evt-" + randomToken(9), SessionID: session.ID, ProjectID: projectID, Event: RuntimeEventSessionStarted, Payload: map[string]any{"initial_prompt": initialPrompt}, CreatedAt: now})
	return session, nil
}

// MemoryRuntimeBridge.SendMessage implements the send message operation for the
// MemoryRuntimeBridge receiver.
func (b *MemoryRuntimeBridge) SendMessage(_ context.Context, sessionID SessionID, text string) (RuntimeEvent, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	session, ok := b.sessions[sessionID]
	if !ok {
		return RuntimeEvent{}, fmt.Errorf("session not found")
	}
	now := b.clock().UTC()
	event := RuntimeEvent{ID: "evt-" + randomToken(9), SessionID: sessionID, ProjectID: session.ProjectID, Event: RuntimeEventMessage, Payload: map[string]any{"text": text}, CreatedAt: now}
	session.UpdatedAt = now
	b.sessions[sessionID] = session
	b.publishLocked(event)
	return event, nil
}

// MemoryRuntimeBridge.ExecuteTool implements the execute tool operation for the
// MemoryRuntimeBridge receiver.
func (b *MemoryRuntimeBridge) ExecuteTool(ctx context.Context, sessionID SessionID, toolName string, input string) (ToolExecutionResult, error) {
	b.mu.Lock()
	session, ok := b.sessions[sessionID]
	executor := b.executor
	b.mu.Unlock()
	if !ok {
		return ToolExecutionResult{}, fmt.Errorf("session not found")
	}
	if executor == nil {
		return ToolExecutionResult{}, fmt.Errorf("tool executor not configured")
	}
	output, err := executor.Execute(ctx, toolName, input)
	if err != nil {
		return ToolExecutionResult{}, err
	}
	now := b.clock().UTC()
	result := ToolExecutionResult{ID: "tool-" + randomToken(9), SessionID: sessionID, ToolName: toolName, Input: input, Output: output, CreatedAt: now}
	b.mu.Lock()
	b.publishLocked(RuntimeEvent{ID: "evt-" + randomToken(9), SessionID: sessionID, ProjectID: session.ProjectID, Event: RuntimeEventToolResult, Payload: map[string]any{"tool_name": toolName, "output": output}, CreatedAt: now})
	b.mu.Unlock()
	return result, nil
}

// MemoryRuntimeBridge.Subscribe implements the subscribe operation for the MemoryRuntimeBridge
// receiver.
func (b *MemoryRuntimeBridge) Subscribe(ctx context.Context, sessionID SessionID) (<-chan RuntimeEvent, func()) {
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

// MemoryRuntimeBridge.publishLocked implements the publish locked operation for the
// MemoryRuntimeBridge receiver.
func (b *MemoryRuntimeBridge) publishLocked(event RuntimeEvent) {
	for ch := range b.subscribers[event.SessionID] {
		select {
		case ch <- event:
		default:
		}
	}
}
