package main

import (
	"testing"

	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

func TestMonitorPayloadFromSessionTraceDropsRawUserInput(t *testing.T) {
	messageType, payload, ok := monitorPayloadFromSessionTrace(runtimepkg.SessionTraceRecord{
		SessionID: "session-1",
		Name:      "turn_started",
		Attributes: map[string]interface{}{
			"user_input":       "please inspect a secret prompt",
			"estimated_tokens": 123,
		},
	}, "/tmp/work")
	if !ok {
		t.Fatal("payload not produced")
	}
	if messageType != monitorpkg.MessageTurnEvent {
		t.Fatalf("message type = %q, want turn_event", messageType)
	}
	if payload.SessionID != "session-1" || payload.Workspace != "/tmp/work" || payload.Kind != "turn_started" {
		t.Fatalf("payload = %+v", payload)
	}
	if _, ok := payload.Attributes["user_input"]; ok {
		t.Fatalf("raw user input should be dropped: %+v", payload.Attributes)
	}
	if got := payload.Attributes["user_input_chars"]; got != 30 {
		t.Fatalf("user_input_chars = %v, want 30", got)
	}
	if got := payload.Attributes["estimated_tokens"]; got != 123 {
		t.Fatalf("estimated_tokens = %v, want 123", got)
	}
}

func TestMonitorPayloadFromTelemetryEventMapsToolEvent(t *testing.T) {
	event := runtimepkg.NewSessionTraceTelemetryEvent(runtimepkg.SessionTraceRecord{
		SessionID: "session-1",
		Name:      "tool_execution_finished",
		Attributes: map[string]interface{}{
			"tool_name":   "bash",
			"is_error":    true,
			"duration_ms": int64(42),
		},
	})
	messageType, payload, ok := monitorPayloadFromTelemetryEvent(event, "/tmp/work")
	if !ok {
		t.Fatal("payload not produced")
	}
	if messageType != monitorpkg.MessageToolEvent {
		t.Fatalf("message type = %q, want tool_event", messageType)
	}
	if payload.ToolName != "bash" || payload.Severity != "error" || payload.Attributes["duration_ms"] != int64(42) {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestMonitorPayloadFromSessionTraceMapsLLMUsageToTurnEvent(t *testing.T) {
	messageType, payload, ok := monitorPayloadFromSessionTrace(runtimepkg.SessionTraceRecord{
		SessionID: "session-1",
		Name:      "llm_usage",
		Attributes: map[string]interface{}{
			"provider":     "openai",
			"model":        "gpt-test",
			"total_tokens": uint32(150),
		},
	}, "/tmp/work")
	if !ok {
		t.Fatal("payload not produced")
	}
	if messageType != monitorpkg.MessageTurnEvent {
		t.Fatalf("message type = %q, want turn_event", messageType)
	}
	if payload.Kind != "llm_usage" || payload.Attributes["total_tokens"] != uint32(150) {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestMonitorPayloadFromSessionTraceMarksDeniedPermissionWarning(t *testing.T) {
	messageType, payload, ok := monitorPayloadFromSessionTrace(runtimepkg.SessionTraceRecord{
		SessionID: "session-1",
		Name:      "permission_decision",
		Attributes: map[string]interface{}{
			"tool_name": "bash",
			"allowed":   false,
			"reason":    "permission denied",
		},
	}, "/tmp/work")
	if !ok {
		t.Fatal("payload not produced")
	}
	if messageType != monitorpkg.MessageToolEvent {
		t.Fatalf("message type = %q, want tool_event", messageType)
	}
	if payload.Severity != "warning" || payload.ToolName != "bash" {
		t.Fatalf("payload = %+v", payload)
	}
}
