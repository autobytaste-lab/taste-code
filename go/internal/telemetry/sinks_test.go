// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package telemetry

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestMemoryTelemetrySinkRecordsConcurrentlyAndClears(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	const eventCount = 24
	var wait sync.WaitGroup
	for i := 0; i < eventCount; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := sink.Record(NewAnalyticsTelemetryEvent(NewAnalyticsEvent("test", "record"))); err != nil {
				t.Errorf("Record: %v", err)
			}
		}()
	}
	wait.Wait()

	events := sink.Events()
	if len(events) != eventCount || len(sink.EventTypes()) != eventCount {
		t.Fatalf("event counts = %d/%d, want %d", len(events), len(sink.EventTypes()), eventCount)
	}
	seen := make(map[uint64]bool, eventCount)
	for _, event := range events {
		if event.SessionTraceRecord == nil || event.SessionTraceRecord.TimestampMs == 0 {
			t.Fatalf("generated trace metadata missing: %#v", event)
		}
		if seen[event.SessionTraceRecord.Sequence] {
			t.Fatalf("duplicate generated sequence: %d", event.SessionTraceRecord.Sequence)
		}
		seen[event.SessionTraceRecord.Sequence] = true
	}

	sink.Clear()
	if len(sink.Events()) != 0 {
		t.Fatalf("Clear left events behind")
	}
	if err := sink.Record(NewAnalyticsTelemetryEvent(NewAnalyticsEvent("test", "after-clear"))); err != nil {
		t.Fatalf("Record after Clear: %v", err)
	}
	if got := sink.Events()[0].SessionTraceRecord.Sequence; got != 0 {
		t.Fatalf("sequence after Clear = %d, want 0", got)
	}
}

func TestJsonlTelemetrySinkFlushesAndRejectsRecordAfterClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "trace.jsonl")
	sink, err := NewJsonlTelemetrySink(path)
	if err != nil {
		t.Fatalf("NewJsonlTelemetrySink: %v", err)
	}
	event := NewSessionTraceTelemetryEvent(SessionTraceRecord{
		SessionID:   "session-1",
		Sequence:    7,
		Name:        "turn_completed",
		TimestampMs: 123,
	})
	if err := sink.Record(event); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if err := sink.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if sink.Path() != path {
		t.Fatalf("Path = %q, want %q", sink.Path(), path)
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open JSONL: %v", err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		t.Fatalf("JSONL has no event: %v", scanner.Err())
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(scanner.Bytes(), &decoded); err != nil {
		t.Fatalf("decode JSONL: %v", err)
	}
	if decoded["type"] != "session_trace" || decoded["name"] != "turn_completed" {
		t.Fatalf("unexpected JSONL event: %#v", decoded)
	}

	if err := sink.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := sink.Record(event); err == nil {
		t.Fatalf("Record after Close succeeded")
	}
}

var _ TelemetrySink = (*MemoryTelemetrySink)(nil)
var _ TelemetrySink = (*JsonlTelemetrySink)(nil)
