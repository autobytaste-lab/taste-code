// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const ProtocolVersion = 1

const (
	MessageRuntimeHello    = "runtime_hello"
	MessageRuntimeSnapshot = "runtime_snapshot"
	MessageSessionEvent    = "session_event"
	MessageTurnEvent       = "turn_event"
	MessageToolEvent       = "tool_event"
	MessageDiagnosticEvent = "diagnostic_event"
	MessageLogEvent        = "log_event"
	MessageRuntimeShutdown = "runtime_shutdown"
)

var validMessageTypes = map[string]struct{}{
	MessageRuntimeHello:    {},
	MessageRuntimeSnapshot: {},
	MessageSessionEvent:    {},
	MessageTurnEvent:       {},
	MessageToolEvent:       {},
	MessageDiagnosticEvent: {},
	MessageLogEvent:        {},
	MessageRuntimeShutdown: {},
}

type Envelope struct {
	Version   int             `json:"version"`
	RuntimeID string          `json:"runtime_id"`
	Sequence  uint64          `json:"sequence"`
	SentAt    time.Time       `json:"sent_at"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

// Envelope.Validate validates validate for the Envelope receiver.
func (e Envelope) Validate(maxPayloadBytes int) error {
	if e.Version != ProtocolVersion {
		return fmt.Errorf("unsupported monitor protocol version: %d", e.Version)
	}
	if strings.TrimSpace(e.RuntimeID) == "" {
		return fmt.Errorf("runtime_id is required")
	}
	if e.SentAt.IsZero() {
		return fmt.Errorf("sent_at is required")
	}
	if _, ok := validMessageTypes[e.Type]; !ok {
		return fmt.Errorf("unsupported monitor message type: %s", e.Type)
	}
	if len(e.Payload) == 0 {
		return fmt.Errorf("payload is required")
	}
	if maxPayloadBytes > 0 && len(e.Payload) > maxPayloadBytes {
		return fmt.Errorf("payload too large: %d bytes exceeds %d", len(e.Payload), maxPayloadBytes)
	}
	return nil
}

type RuntimeHelloPayload struct {
	Name         string            `json:"name,omitempty"`
	Version      string            `json:"version,omitempty"`
	Host         string            `json:"host,omitempty"`
	Workspace    string            `json:"workspace,omitempty"`
	Labels       map[string]string `json:"labels,omitempty"`
	Capabilities []string          `json:"capabilities,omitempty"`
}

type RuntimeSnapshotPayload struct {
	CPUPercent           float64 `json:"cpuPercent"`
	MemoryBytes          uint64  `json:"memoryBytes"`
	HeapAllocBytes       uint64  `json:"heapAllocBytes,omitempty"`
	HeapSysBytes         uint64  `json:"heapSysBytes,omitempty"`
	HeapObjects          uint64  `json:"heapObjects,omitempty"`
	GCCycles             uint32  `json:"gcCycles,omitempty"`
	LastGCPauseNS        uint64  `json:"lastGCPauseNs,omitempty"`
	Goroutines           int     `json:"goroutines"`
	UptimeSeconds        int64   `json:"uptimeSeconds"`
	ActiveSessions       int     `json:"activeSessions"`
	ActiveTurns          int     `json:"activeTurns"`
	ActiveTools          int     `json:"activeTools"`
	DroppedMonitorEvents uint64  `json:"droppedMonitorEvents,omitempty"`
	Provider             string  `json:"provider,omitempty"`
	Model                string  `json:"model,omitempty"`
}

type EventPayload struct {
	ID         string         `json:"id,omitempty"`
	SessionID  string         `json:"sessionId,omitempty"`
	Workspace  string         `json:"workspace,omitempty"`
	Kind       string         `json:"kind"`
	Severity   string         `json:"severity,omitempty"`
	ToolName   string         `json:"toolName,omitempty"`
	Message    string         `json:"message,omitempty"`
	RawInput   string         `json:"rawInput,omitempty"`
	RawOutput  string         `json:"rawOutput,omitempty"`
	OccurredAt time.Time      `json:"occurredAt,omitempty"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

type LogPayload struct {
	Level      string    `json:"level,omitempty"`
	Line       string    `json:"line"`
	SessionID  string    `json:"sessionId,omitempty"`
	Workspace  string    `json:"workspace,omitempty"`
	OccurredAt time.Time `json:"occurredAt,omitempty"`
}
