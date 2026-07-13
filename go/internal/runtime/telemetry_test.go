// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestSessionTracerRecordsContextCompaction verifies the behavior covered by session tracer
// records context compaction.
func TestSessionTracerRecordsContextCompaction(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)

	tracer.RecordContextCompaction("preflight", &types.AutoCompactionEvent{
		RemovedMessageCount: 4,
		Reason:              string(ContextCompactionEmergency),
		TaskKind:            string(ContextTaskDebug),
		BeforeTokens:        1200,
		AfterTokens:         700,
		RequiredFreeTokens:  300,
		AvailableFreeTokens: 100,
		Pressure:            1.5,
	})

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil {
		t.Fatal("missing session trace record")
	}
	if record.SessionID != "session-1" {
		t.Fatalf("session id = %q, want session-1", record.SessionID)
	}
	if record.Sequence != 0 {
		t.Fatalf("sequence = %d, want 0", record.Sequence)
	}
	if record.Name != "context_compaction" {
		t.Fatalf("trace name = %q, want context_compaction", record.Name)
	}
	if got := record.Attributes["stage"]; got != "preflight" {
		t.Fatalf("stage = %v, want preflight", got)
	}
	if got := record.Attributes["saved_tokens"]; got != 500 {
		t.Fatalf("saved_tokens = %v, want 500", got)
	}
	if got := record.Attributes["removed_message_count"]; got != 4 {
		t.Fatalf("removed_message_count = %v, want 4", got)
	}
}

// TestSessionTracerRecordsProviderContextProjection verifies the behavior covered by session
// tracer records provider context projection.
func TestSessionTracerRecordsProviderContextProjection(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)

	tracer.RecordProviderContextProjection(2000, 1250, 12, 12)

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "provider_context_projection" {
		t.Fatalf("trace record = %#v, want provider_context_projection", record)
	}
	if got := record.Attributes["saved_tokens"]; got != 750 {
		t.Fatalf("saved_tokens = %v, want 750", got)
	}
	if got := record.Attributes["projected_messages"]; got != 12 {
		t.Fatalf("projected_messages = %v, want 12", got)
	}
}

// TestSessionTracerRecordsTurnFailureStage verifies the behavior covered by session tracer
// records turn failure stage.
func TestSessionTracerRecordsTurnFailureStage(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)

	tracer.RecordTurnFailedWithStage(2, "build_assistant", "stream error: broken json")

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "turn_failed" {
		t.Fatalf("trace record = %#v, want turn_failed", record)
	}
	if got := record.Attributes["stage"]; got != "build_assistant" {
		t.Fatalf("stage = %v, want build_assistant", got)
	}
	if got := record.Attributes["iteration"]; got != 2 {
		t.Fatalf("iteration = %v, want 2", got)
	}
	if got := record.Attributes["error"]; got != "stream error: broken json" {
		t.Fatalf("error = %v, want stream error", got)
	}
}

// TestSessionTracerRecordsToolDuration verifies the behavior covered by session tracer records
// tool duration.
func TestSessionTracerRecordsToolDuration(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)

	tracer.RecordToolFinishedWithDuration(3, "bash", true, 42)

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "tool_execution_finished" {
		t.Fatalf("trace record = %#v, want tool_execution_finished", record)
	}
	if got := record.Attributes["duration_ms"]; got != int64(42) {
		t.Fatalf("duration_ms = %v, want 42", got)
	}
	if got := record.Attributes["is_error"]; got != true {
		t.Fatalf("is_error = %v, want true", got)
	}
}

// TestSessionTracerRecordsToolResultContext verifies per-tool output context sizing telemetry.
func TestSessionTracerRecordsToolResultContext(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)

	tracer.RecordToolResultContext(4, "read_file", strings.Repeat("x", 4000), strings.Repeat("x", 1000), true)

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "tool_result_context" {
		t.Fatalf("trace record = %#v, want tool_result_context", record)
	}
	if got := record.Attributes["tool_name"]; got != "read_file" {
		t.Fatalf("tool_name = %v, want read_file", got)
	}
	if got := record.Attributes["raw_output_tokens"]; got == nil || got == 0 {
		t.Fatalf("raw_output_tokens = %v, want nonzero", got)
	}
	if got := record.Attributes["provider_output_tokens"]; got == nil || got == 0 {
		t.Fatalf("provider_output_tokens = %v, want nonzero", got)
	}
	if got := record.Attributes["saved_output_tokens"]; got == nil || got == 0 {
		t.Fatalf("saved_output_tokens = %v, want nonzero", got)
	}
	if got := record.Attributes["compacted"]; got != true {
		t.Fatalf("compacted = %v, want true", got)
	}
	ratio, ok := record.Attributes["compaction_ratio"].(float64)
	if !ok || ratio <= 0 || ratio >= 1 {
		t.Fatalf("compaction_ratio = %v, want between 0 and 1", record.Attributes["compaction_ratio"])
	}
}

// TestSessionTracerRecordsMCPRequestDuration verifies the behavior covered by session tracer
// records mcp request duration.
func TestSessionTracerRecordsMCPRequestDuration(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)

	tracer.RecordMCPRequest("mcp", "github", "tools/call", "search", 37, "")

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "mcp_request_finished" {
		t.Fatalf("trace record = %#v, want mcp_request_finished", record)
	}
	if got := record.Attributes["tool_name"]; got != "mcp" {
		t.Fatalf("tool_name = %v, want mcp", got)
	}
	if got := record.Attributes["mcp_server"]; got != "github" {
		t.Fatalf("mcp_server = %v, want github", got)
	}
	if got := record.Attributes["mcp_method"]; got != "tools/call" {
		t.Fatalf("mcp_method = %v, want tools/call", got)
	}
	if got := record.Attributes["mcp_tool"]; got != "search" {
		t.Fatalf("mcp_tool = %v, want search", got)
	}
	if got := record.Attributes["duration_ms"]; got != int64(37) {
		t.Fatalf("duration_ms = %v, want 37", got)
	}
	if got := record.Attributes["is_error"]; got != false {
		t.Fatalf("is_error = %v, want false", got)
	}
}

// TestSessionTracerRecordsLLMUsage verifies the behavior covered by session tracer records llm usage.
func TestSessionTracerRecordsLLMUsage(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)

	tracer.RecordLLMUsage(2, "anthropic", "claude-test", types.TokenUsage{
		InputTokens:    100,
		OutputTokens:   40,
		CacheCreation:  10,
		CacheReadInput: 5,
	})

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "llm_usage" {
		t.Fatalf("trace record = %#v, want llm_usage", record)
	}
	if got := record.Attributes["total_tokens"]; got != uint32(155) {
		t.Fatalf("total_tokens = %v, want 155", got)
	}
	if got := record.Attributes["provider"]; got != "anthropic" {
		t.Fatalf("provider = %v, want anthropic", got)
	}
}

// TestConversationRuntimeRecordsFeatureTelemetry verifies the behavior covered by conversation
// runtime records feature telemetry.
func TestConversationRuntimeRecordsFeatureTelemetry(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithSessionTracer(tracer))

	rt.RecordFeatureTelemetry("command", "handled", map[string]interface{}{"command": "/status"})

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "feature_event" {
		t.Fatalf("trace record = %#v, want feature_event", record)
	}
	if got := record.Attributes["namespace"]; got != "command" {
		t.Fatalf("namespace = %v, want command", got)
	}
	if got := record.Attributes["command"]; got != "/status" {
		t.Fatalf("command = %v, want /status", got)
	}
}

// TestRecordPreflightCompactionEventWritesSessionTrace verifies the behavior covered by record
// preflight compaction event writes session trace.
func TestRecordPreflightCompactionEventWritesSessionTrace(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithSessionTracer(tracer))

	rt.recordPreflightCompactionEvent(&types.AutoCompactionEvent{
		RemovedMessageCount: 2,
		Reason:              string(ContextCompactionRelevance),
		BeforeTokens:        900,
		AfterTokens:         600,
	})

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "context_compaction" {
		t.Fatalf("trace record = %#v, want context_compaction", record)
	}
	if got := record.Attributes["stage"]; got != "preflight" {
		t.Fatalf("stage = %v, want preflight", got)
	}
	if rt.preflightAutoCompaction == nil || rt.preflightAutoCompaction.RemovedMessageCount != 2 {
		t.Fatalf("preflight event = %#v, want removed count 2", rt.preflightAutoCompaction)
	}
}

// TestJsonlTelemetrySinkFlushesBufferedRecords verifies the behavior covered by jsonl
// telemetry sink flushes buffered records.
func TestJsonlTelemetrySinkFlushesBufferedRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace.jsonl")
	sink, err := NewJsonlTelemetrySink(path)
	if err != nil {
		t.Fatalf("NewJsonlTelemetrySink: %v", err)
	}
	t.Cleanup(func() { _ = sink.Close() })

	event := NewSessionTraceTelemetryEvent(SessionTraceRecord{
		SessionID: "session-1",
		Sequence:  1,
		Name:      "test_event",
	})
	if err := sink.Record(event); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if err := sink.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read trace: %v", err)
	}
	if !strings.Contains(string(data), "test_event") {
		t.Fatalf("trace file = %q, want test_event", string(data))
	}
}

// TestSessionTracerRecordsHTTPRequestDuration verifies the behavior covered by session tracer
// records http request duration.
func TestSessionTracerRecordsHTTPRequestDuration(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)

	tracer.RecordHTTPRequestSucceededWithDuration(2, "POST", "/provider/messages", 200, nil, map[string]interface{}{"provider": "openai"}, 123)

	events := sink.Events()
	if len(events) != 2 {
		t.Fatalf("events = %d, want trace and http event", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "http_request_succeeded" {
		t.Fatalf("trace record = %#v, want http_request_succeeded", record)
	}
	if got := record.Attributes["duration_ms"]; got != int64(123) {
		t.Fatalf("duration_ms = %v, want 123", got)
	}
	if got := record.Attributes["attempt"]; got != uint32(2) {
		t.Fatalf("attempt = %v, want 2", got)
	}
}

// TestSessionTracerRecordsSessionSaveDuration verifies the behavior covered by session tracer
// records session save duration.
func TestSessionTracerRecordsSessionSaveDuration(t *testing.T) {
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-1", sink)

	tracer.RecordSessionSave("/tmp/session.jsonl", 7, "")

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	record := events[0].SessionTraceRecord
	if record == nil || record.Name != "session_save" {
		t.Fatalf("trace record = %#v, want session_save", record)
	}
	if got := record.Attributes["duration_ms"]; got != int64(7) {
		t.Fatalf("duration_ms = %v, want 7", got)
	}
	if got := record.Attributes["is_error"]; got != false {
		t.Fatalf("is_error = %v, want false", got)
	}
}
