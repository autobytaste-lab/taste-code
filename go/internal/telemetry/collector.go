// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Event struct and TelemetryCollector provides in-memory event buffer with configurable batching (batchSize), enable/disable toggle, JSONL disk flush at outputPath scoped to session IDs.
package telemetry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Event represents a telemetry event.
type Event struct {
	ID        string                 `json:"id"`
	Type      string                 `json:"type"`
	Timestamp time.Time              `json:"timestamp"`
	SessionID string                 `json:"session_id,omitempty"`
	Data      map[string]interface{} `json:"data,omitempty"`
}

// TelemetryCollector collects and manages telemetry events.
type TelemetryCollector struct {
	events     []Event
	sessionID  string
	outputPath string
	mu         sync.Mutex
	enabled    bool
	batchSize  int
}

// NewTelemetryCollector creates a new telemetry collector.
func NewTelemetryCollector(sessionID, outputPath string) *TelemetryCollector {
	return &TelemetryCollector{
		events:     make([]Event, 0),
		sessionID:  sessionID,
		outputPath: outputPath,
		batchSize:  50,
		enabled:    true,
	}
}

// Record logs a telemetry event.
func (tc *TelemetryCollector) Record(eventType string, data map[string]interface{}) {
	if !tc.enabled {
		return
	}

	tc.mu.Lock()
	defer tc.mu.Unlock()

	event := Event{
		ID:        fmt.Sprintf("evt-%d", len(tc.events)),
		Type:      eventType,
		Timestamp: time.Now(),
		SessionID: tc.sessionID,
		Data:      data,
	}

	tc.events = append(tc.events, event)

	// Auto-flush when batch size is reached
	if len(tc.events) >= tc.batchSize {
		go tc.flushLocked()
	}
}

// RecordTokenUsage logs token consumption.
func (tc *TelemetryCollector) RecordTokenUsage(model string, inputTokens, outputTokens int) {
	tc.Record("token_usage", map[string]interface{}{
		"model":         model,
		"input_tokens":  inputTokens,
		"output_tokens": outputTokens,
	})
}

// RecordToolCall logs a tool execution.
func (tc *TelemetryCollector) RecordToolCall(toolName string, success bool, duration time.Duration) {
	tc.Record("tool_call", map[string]interface{}{
		"tool":     toolName,
		"success":  success,
		"duration": duration.Milliseconds(),
	})
}

// RecordCompaction logs a session compaction event.
func (tc *TelemetryCollector) RecordCompaction(beforeTokens, afterTokens int) {
	tc.Record("compaction", map[string]interface{}{
		"before_tokens": beforeTokens,
		"after_tokens":  afterTokens,
	})
}

// Flush writes all pending events to disk.
func (tc *TelemetryCollector) Flush() error {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	return tc.flushLocked()
}

// flushLocked writes events to disk (caller must hold lock).
func (tc *TelemetryCollector) flushLocked() error {
	if len(tc.events) == 0 {
		return nil
	}

	data, err := json.MarshalIndent(tc.events, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal telemetry: %w", err)
	}

	dir := filepath.Dir(tc.outputPath)
	if dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create telemetry dir: %w", err)
		}
	}

	if err := os.WriteFile(tc.outputPath, data, 0644); err != nil {
		return fmt.Errorf("write telemetry file: %w", err)
	}

	tc.events = tc.events[:0] // Clear buffer
	return nil
}

// Count returns the number of recorded events.
func (tc *TelemetryCollector) Count() int {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return len(tc.events)
}

// Summary returns a summary of collected telemetry.
func (tc *TelemetryCollector) Summary() map[string]interface{} {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	summary := map[string]interface{}{
		"total_events": 0,
		"by_type":      make(map[string]int),
	}

	for _, e := range tc.events {
		summary["total_events"] = summary["total_events"].(int) + 1
		summary["by_type"].(map[string]int)[e.Type]++
	}

	return summary
}
