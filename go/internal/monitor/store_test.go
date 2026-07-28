// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

// TestStoreUpsertsRuntimeAndListsSummary verifies the behavior covered by store upserts
// runtime and lists summary.
func TestStoreUpsertsRuntimeAndListsSummary(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()

	hello := RuntimeHelloPayload{Name: "Prod One", Host: "host-a", Version: "v1", Labels: map[string]string{"team": "ops"}}
	if err := store.UpsertRuntime("runtime-1", hello, time.Now().UTC()); err != nil {
		t.Fatalf("UpsertRuntime: %v", err)
	}
	if err := store.MarkRuntimeStatus("runtime-1", RuntimeStatusOnline, time.Now().UTC()); err != nil {
		t.Fatalf("MarkRuntimeStatus: %v", err)
	}

	runtimes, err := store.ListRuntimes()
	if err != nil {
		t.Fatalf("ListRuntimes: %v", err)
	}
	if len(runtimes) != 1 || runtimes[0].RuntimeID != "runtime-1" || runtimes[0].Status != RuntimeStatusOnline {
		t.Fatalf("runtimes = %+v", runtimes)
	}
	if runtimes[0].Labels["team"] != "ops" {
		t.Fatalf("labels = %+v", runtimes[0].Labels)
	}
}

// TestStoreRecordsSnapshotAndEvents verifies the behavior covered by store records snapshot
// and events.
func TestStoreRecordsSnapshotAndEvents(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()
	now := time.Now().UTC()
	if err := store.UpsertRuntime("runtime-1", RuntimeHelloPayload{Name: "Runtime"}, now); err != nil {
		t.Fatalf("UpsertRuntime: %v", err)
	}
	if err := store.RecordSnapshot("runtime-1", RuntimeSnapshotPayload{CPUPercent: 11, MemoryBytes: 22, Goroutines: 3, ActiveSessions: 1}, now); err != nil {
		t.Fatalf("RecordSnapshot: %v", err)
	}
	payload := json.RawMessage(`{"kind":"failed","message":"boom"}`)
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: now, Type: MessageToolEvent, Payload: payload}); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}

	detail, err := store.GetRuntime("runtime-1")
	if err != nil {
		t.Fatalf("GetRuntime: %v", err)
	}
	if detail == nil || detail.LatestSnapshot.Goroutines != 3 || detail.LatestSnapshot.ActiveSessions != 1 {
		t.Fatalf("detail = %+v", detail)
	}
	events, err := store.ListEvents(EventFilter{RuntimeID: "runtime-1", Limit: 10})
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 1 || events[0].Type != MessageToolEvent || string(events[0].Payload) != string(payload) {
		t.Fatalf("events = %+v", events)
	}
	counts, err := store.CountEventsByRuntimeType()
	if err != nil {
		t.Fatalf("CountEventsByRuntimeType: %v", err)
	}
	if len(counts) != 1 || counts[0].RuntimeID != "runtime-1" || counts[0].Type != MessageToolEvent || counts[0].Count != 1 {
		t.Fatalf("counts = %+v", counts)
	}
	kindCounts, err := store.CountEventsByRuntimeTypeKind()
	if err != nil {
		t.Fatalf("CountEventsByRuntimeTypeKind: %v", err)
	}
	if len(kindCounts) != 1 || kindCounts[0].Kind != "failed" || kindCounts[0].Severity != "error" || kindCounts[0].Count != 1 {
		t.Fatalf("kind counts = %+v", kindCounts)
	}
}

// TestStoreListsEventDurationMeasurements verifies the behavior covered by store lists event
// duration measurements.
func TestStoreListsEventDurationMeasurements(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()
	now := time.Now().UTC()
	if err := store.UpsertRuntime("runtime-1", RuntimeHelloPayload{Name: "Runtime"}, now); err != nil {
		t.Fatalf("UpsertRuntime: %v", err)
	}
	payload := EventPayload{
		Kind:     "tool_execution_finished",
		ToolName: "bash",
		Attributes: map[string]any{
			"duration_ms": float64(42),
			"is_error":    true,
		},
	}
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: now, Type: MessageToolEvent, Payload: mustRawMessage(t, payload)}); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 2, SentAt: now, Type: MessageTurnEvent, Payload: json.RawMessage(`{"kind":"turn_started"}`)}); err != nil {
		t.Fatalf("RecordEvent without duration: %v", err)
	}

	measurements, err := store.ListEventDurationMeasurements()
	if err != nil {
		t.Fatalf("ListEventDurationMeasurements: %v", err)
	}
	if len(measurements) != 1 {
		t.Fatalf("measurements = %+v, want one duration measurement", measurements)
	}
	got := measurements[0]
	if got.RuntimeID != "runtime-1" || got.Type != MessageToolEvent || got.Kind != "tool_execution_finished" || got.ToolName != "bash" || got.Status != "error" || got.DurationMS != 42 {
		t.Fatalf("measurement = %+v", got)
	}
}

// TestStoreSumsLLMTokenUsage verifies the behavior covered by store sums llm token usage.
func TestStoreSumsLLMTokenUsage(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()
	now := time.Now().UTC()
	if err := store.UpsertRuntime("runtime-1", RuntimeHelloPayload{Name: "Runtime", Workspace: "/workspace/runtime-project"}, now); err != nil {
		t.Fatalf("UpsertRuntime: %v", err)
	}
	payload := EventPayload{
		Kind: "llm_usage",
		Attributes: map[string]any{
			"provider":                "anthropic",
			"model":                   "claude-test",
			"input_tokens":            float64(100),
			"output_tokens":           float64(40),
			"cache_creation_tokens":   float64(10),
			"cache_read_input_tokens": float64(5),
			"total_tokens":            float64(155),
		},
	}
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: now, Type: MessageTurnEvent, Payload: mustRawMessage(t, payload)}); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}
	payload.Attributes["input_tokens"] = float64(20)
	payload.Attributes["output_tokens"] = float64(10)
	payload.Attributes["cache_creation_tokens"] = float64(0)
	payload.Attributes["cache_read_input_tokens"] = float64(0)
	payload.Attributes["total_tokens"] = float64(30)
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 2, SentAt: now, Type: MessageTurnEvent, Payload: mustRawMessage(t, payload)}); err != nil {
		t.Fatalf("RecordEvent second runtime project usage: %v", err)
	}
	payload.Workspace = "/workspace/override-project"
	payload.Attributes["input_tokens"] = float64(10)
	payload.Attributes["output_tokens"] = float64(5)
	payload.Attributes["cache_creation_tokens"] = float64(0)
	payload.Attributes["cache_read_input_tokens"] = float64(0)
	payload.Attributes["total_tokens"] = float64(15)
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 3, SentAt: now, Type: MessageTurnEvent, Payload: mustRawMessage(t, payload)}); err != nil {
		t.Fatalf("RecordEvent override project: %v", err)
	}

	totals, err := store.SumLLMTokenUsage()
	if err != nil {
		t.Fatalf("SumLLMTokenUsage: %v", err)
	}
	if len(totals) != 2 {
		t.Fatalf("totals = %+v, want two project totals", totals)
	}
	got := totals[0]
	if got.RuntimeID != "runtime-1" || got.Project != "override-project" || got.Provider != "anthropic" || got.Model != "claude-test" || got.InputTokens != 10 || got.OutputTokens != 5 || got.CacheCreationTokens != 0 || got.CacheReadTokens != 0 || got.TotalTokens != 15 || got.Requests != 1 {
		t.Fatalf("override project total = %+v", got)
	}
	got = totals[1]
	if got.RuntimeID != "runtime-1" || got.Project != "runtime-project" || got.Provider != "anthropic" || got.Model != "claude-test" || got.InputTokens != 120 || got.OutputTokens != 50 || got.CacheCreationTokens != 10 || got.CacheReadTokens != 5 || got.TotalTokens != 185 || got.Requests != 2 {
		t.Fatalf("runtime project total = %+v", got)
	}
}

// TestStoreRetentionDeletesOldRows verifies the behavior covered by store retention deletes old rows.
func TestStoreRetentionDeletesOldRows(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()
	old := time.Now().UTC().Add(-40 * 24 * time.Hour)
	fresh := time.Now().UTC()
	if err := store.UpsertRuntime("runtime-1", RuntimeHelloPayload{Name: "Runtime"}, fresh); err != nil {
		t.Fatalf("UpsertRuntime: %v", err)
	}
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: old, Type: MessageLogEvent, Payload: json.RawMessage(`{"line":"old"}`)}); err != nil {
		t.Fatalf("RecordEvent old: %v", err)
	}
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 2, SentAt: fresh, Type: MessageLogEvent, Payload: json.RawMessage(`{"line":"fresh"}`)}); err != nil {
		t.Fatalf("RecordEvent fresh: %v", err)
	}
	deleted, err := store.CleanupBefore(fresh.Add(-30 * 24 * time.Hour))
	if err != nil {
		t.Fatalf("CleanupBefore: %v", err)
	}
	if deleted == 0 {
		t.Fatal("CleanupBefore deleted 0 rows, want at least 1")
	}
	events, err := store.ListEvents(EventFilter{Limit: 10})
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 1 || events[0].Sequence != 2 {
		t.Fatalf("events after cleanup = %+v", events)
	}
}

// openTestStore implements the open test store operation.
func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "monitor.sqlite"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return store
}
