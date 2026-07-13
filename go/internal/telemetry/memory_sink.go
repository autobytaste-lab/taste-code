// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package telemetry

import (
	"sync"
	"sync/atomic"
	"time"
)

// MemoryTelemetrySink stores all recorded events in memory.
type MemoryTelemetrySink struct {
	mu     sync.Mutex
	events []TelemetryEvent
	seq    atomic.Uint64
}

// NewMemoryTelemetrySink creates a new in-memory telemetry sink.
func NewMemoryTelemetrySink() *MemoryTelemetrySink {
	return &MemoryTelemetrySink{events: make([]TelemetryEvent, 0)}
}

// Record stores an event in memory.
func (s *MemoryTelemetrySink) Record(event TelemetryEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	seq := s.seq.Add(1) - 1
	if event.SessionTraceRecord != nil {
		record := *event.SessionTraceRecord
		if record.TimestampMs == 0 {
			record.TimestampMs = currentTimestampMs()
		}
		event.SessionTraceRecord = &record
	} else {
		event.SessionTraceRecord = &SessionTraceRecord{
			SessionID:   "memory-sink",
			Sequence:    seq,
			Name:        event.Type,
			TimestampMs: currentTimestampMs(),
		}
	}
	s.events = append(s.events, event)
	return nil
}

// Events returns a copy of all recorded events.
func (s *MemoryTelemetrySink) Events() []TelemetryEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]TelemetryEvent, len(s.events))
	copy(result, s.events)
	return result
}

// EventTypes returns the types of all recorded events.
func (s *MemoryTelemetrySink) EventTypes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	types := make([]string, len(s.events))
	for i, event := range s.events {
		types[i] = event.Type
	}
	return types
}

// Clear removes all recorded events and resets generated sequence numbers.
func (s *MemoryTelemetrySink) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = s.events[:0]
	s.seq.Store(0)
}

func currentTimestampMs() int64 {
	return time.Now().UnixMilli()
}

var _ TelemetrySink = (*MemoryTelemetrySink)(nil)
