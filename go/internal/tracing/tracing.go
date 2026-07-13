// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// EventType enum (session_start/end, message_sent/received, tool_use, compaction, error) and TelemetryEvent struct with TraceStore providing per-session JSONL trace file management with rotation.
package tracing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// EventType identifies a telemetry event.
type EventType string

const (
	EventSessionStart    EventType = "session_start"
	EventSessionEnd      EventType = "session_end"
	EventMessageSent     EventType = "message_sent"
	EventMessageReceived EventType = "message_received"
	EventToolUse         EventType = "tool_use"
	EventCompaction      EventType = "compaction"
	EventError           EventType = "error"
)

// TelemetryEvent represents a single telemetry record.
type TelemetryEvent struct {
	Type         EventType              `json:"type"`
	Timestamp    time.Time              `json:"timestamp"`
	SessionID    string                 `json:"session_id,omitempty"`
	Provider     string                 `json:"provider,omitempty"`
	Model        string                 `json:"model,omitempty"`
	DurationMs   int64                  `json:"duration_ms,omitempty"`
	InputTokens  int                    `json:"input_tokens,omitempty"`
	OutputTokens int                    `json:"output_tokens,omitempty"`
	ErrorMsg     string                 `json:"error_msg,omitempty"`
	Details      map[string]interface{} `json:"details,omitempty"`
}

// TelemetrySession tracks per-session telemetry.
type TelemetrySession struct {
	ID       string           `json:"id"`
	StartAt  time.Time        `json:"start_at"`
	EndAt    *time.Time       `json:"end_at,omitempty"`
	Events   []TelemetryEvent `json:"events"`
	Model    string           `json:"model"`
	Provider string           `json:"provider"`
}

// TelemetrySession.AddEvent implements the add event operation for the TelemetrySession receiver.
func (s *TelemetrySession) AddEvent(event TelemetryEvent) {
	event.SessionID = s.ID
	s.Events = append(s.Events, event)
}

// SessionTracer records telemetry events for a session.
type SessionTracer struct {
	mu       sync.Mutex
	session  *TelemetrySession
	filePath string
	file     *os.File
}

// NewSessionTracer constructs and returns session tracer.
func NewSessionTracer(sessionID, model, provider string, dir string) (*SessionTracer, error) {
	if dir == "" {
		dir = os.TempDir()
	}

	tracer := &SessionTracer{
		session: &TelemetrySession{
			ID:       sessionID,
			StartAt:  time.Now(),
			Model:    model,
			Provider: provider,
			Events:   make([]TelemetryEvent, 0),
		},
		filePath: filepath.Join(dir, fmt.Sprintf("trace_%s.jsonl", sessionID)),
	}

	f, err := os.OpenFile(tracer.filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("open trace file: %w", err)
	}
	tracer.file = f

	// Write session start event
	startEvent := TelemetryEvent{
		Type:      EventSessionStart,
		Timestamp: time.Now(),
		SessionID: sessionID,
		Model:     model,
		Provider:  provider,
	}
	tracer.session.AddEvent(startEvent)
	if err := tracer.writeEvent(startEvent); err != nil {
		f.Close()
		return nil, fmt.Errorf("write start event: %w", err)
	}

	return tracer, nil
}

// SessionTracer.RecordMessageSent implements the record message sent operation for the
// SessionTracer receiver.
func (t *SessionTracer) RecordMessageSent(provider, model string, inputTokens int) error {
	event := TelemetryEvent{
		Type:        EventMessageSent,
		Timestamp:   time.Now(),
		SessionID:   t.session.ID,
		Provider:    provider,
		Model:       model,
		InputTokens: inputTokens,
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	t.session.AddEvent(event)
	return t.writeEvent(event)
}

// SessionTracer.RecordMessageReceived implements the record message received operation for the
// SessionTracer receiver.
func (t *SessionTracer) RecordMessageReceived(provider, model string, outputTokens int, durationMs int64) error {
	event := TelemetryEvent{
		Type:         EventMessageReceived,
		Timestamp:    time.Now(),
		SessionID:    t.session.ID,
		Provider:     provider,
		Model:        model,
		OutputTokens: outputTokens,
		DurationMs:   durationMs,
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	t.session.AddEvent(event)
	return t.writeEvent(event)
}

// SessionTracer.RecordToolUse implements the record tool use operation for the SessionTracer receiver.
func (t *SessionTracer) RecordToolUse(toolName string, input map[string]interface{}, durationMs int64) error {
	event := TelemetryEvent{
		Type:       EventToolUse,
		Timestamp:  time.Now(),
		SessionID:  t.session.ID,
		DurationMs: durationMs,
		Details:    map[string]interface{}{"tool": toolName},
	}
	if input != nil {
		event.Details["input"] = input
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	t.session.AddEvent(event)
	return t.writeEvent(event)
}

// SessionTracer.RecordCompaction implements the record compaction operation for the
// SessionTracer receiver.
func (t *SessionTracer) RecordCompaction(beforeTokens, afterTokens int, durationMs int64) error {
	event := TelemetryEvent{
		Type:       EventCompaction,
		Timestamp:  time.Now(),
		SessionID:  t.session.ID,
		DurationMs: durationMs,
		Details: map[string]interface{}{
			"before_tokens": beforeTokens,
			"after_tokens":  afterTokens,
		},
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	t.session.AddEvent(event)
	return t.writeEvent(event)
}

// SessionTracer.RecordError implements the record error operation for the SessionTracer receiver.
func (t *SessionTracer) RecordError(err error) error {
	event := TelemetryEvent{
		Type:      EventError,
		Timestamp: time.Now(),
		SessionID: t.session.ID,
		ErrorMsg:  err.Error(),
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	t.session.AddEvent(event)
	return t.writeEvent(event)
}

// SessionTracer.Close closes resources used by close for the SessionTracer receiver.
func (t *SessionTracer) Close() error {
	now := time.Now()
	t.session.EndAt = &now

	endEvent := TelemetryEvent{
		Type:      EventSessionEnd,
		Timestamp: now,
		SessionID: t.session.ID,
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if err := t.writeEvent(endEvent); err != nil {
		return fmt.Errorf("write end event: %w", err)
	}
	return t.file.Close()
}

// SessionTracer.writeEvent implements the write event operation for the SessionTracer receiver.
func (t *SessionTracer) writeEvent(event TelemetryEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal telemetry event: %w", err)
	}
	_, err = t.file.Write(append(data, '\n'))
	return err
}

// SessionTracer.GetSession returns session for the SessionTracer receiver.
func (t *SessionTracer) GetSession() *TelemetrySession {
	t.mu.Lock()
	defer t.mu.Unlock()
	cp := *t.session
	cp.Events = make([]TelemetryEvent, len(t.session.Events))
	copy(cp.Events, t.session.Events)
	return &cp
}

// TelemetryManager manages multiple session tracers.
type TelemetryManager struct {
	mu      sync.Mutex
	tracers map[string]*SessionTracer
	logDir  string
	enabled bool
}

// NewTelemetryManager constructs and returns telemetry manager.
func NewTelemetryManager(logDir string, enabled bool) *TelemetryManager {
	return &TelemetryManager{
		tracers: make(map[string]*SessionTracer),
		logDir:  logDir,
		enabled: enabled,
	}
}

// StartSession creates a new session tracer. Returns nil if telemetry is disabled.
func (m *TelemetryManager) StartSession(sessionID, model, provider string) (*SessionTracer, error) {
	if !m.enabled {
		return nil, nil
	}

	tracer, err := NewSessionTracer(sessionID, model, provider, m.logDir)
	if err != nil {
		return nil, fmt.Errorf("create session tracer: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.tracers[sessionID] = tracer
	return tracer, nil
}

// EndSession closes and removes a session tracer.
func (m *TelemetryManager) EndSession(sessionID string) error {
	if !m.enabled {
		return nil
	}

	m.mu.Lock()
	tracer, ok := m.tracers[sessionID]
	delete(m.tracers, sessionID)
	m.mu.Unlock()

	if !ok || tracer == nil {
		return nil
	}
	return tracer.Close()
}

// GetTracer returns an existing session tracer.
func (m *TelemetryManager) GetTracer(sessionID string) (*SessionTracer, bool) {
	if !m.enabled {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	tracer, ok := m.tracers[sessionID]
	return tracer, ok
}

// ListSessions returns all active session IDs.
func (m *TelemetryManager) ListSessions() []string {
	if !m.enabled {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	sessions := make([]string, 0, len(m.tracers))
	for id := range m.tracers {
		sessions = append(sessions, id)
	}
	return sessions
}
