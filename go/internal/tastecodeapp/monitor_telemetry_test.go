// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"testing"

	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

// TestMonitorPayloadFromSessionTraceDropsRawUserInput verifies the behavior covered by monitor
// payload from session trace drops raw user input.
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

// TestMonitorPayloadFromTelemetryEventMapsToolEvent verifies the behavior covered by monitor
// payload from telemetry event maps tool event.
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

// TestMonitorPayloadFromTelemetryEventMapsFailedToolDetails verifies the behavior covered by
// monitor payload from telemetry event maps failed tool details.
func TestMonitorPayloadFromTelemetryEventMapsFailedToolDetails(t *testing.T) {
	event := runtimepkg.NewSessionTraceTelemetryEvent(runtimepkg.SessionTraceRecord{
		SessionID: "session-1",
		Name:      "tool_execution_finished",
		Attributes: map[string]interface{}{
			"tool_name":      "bash",
			"is_error":       true,
			"duration_ms":    int64(42),
			"error":          "exit status 1",
			"raw_input":      "TOKEN=abc command",
			"raw_output":     "stderr with api_key",
			"failure_output": "tool failed with stderr",
		},
	})
	messageType, payload, ok := monitorPayloadFromTelemetryEvent(event, "/tmp/work")
	if !ok {
		t.Fatal("payload not produced")
	}
	if messageType != monitorpkg.MessageToolEvent {
		t.Fatalf("message type = %q, want tool_event", messageType)
	}
	if payload.ToolName != "bash" || payload.Severity != "error" || payload.Message != "exit status 1" {
		t.Fatalf("payload summary fields = %+v", payload)
	}
	if payload.RawInput != "TOKEN=abc command" || payload.RawOutput != "stderr with api_key" {
		t.Fatalf("payload raw fields = %+v", payload)
	}
	for _, key := range []string{"raw_input", "raw_output", "failure_output"} {
		if _, ok := payload.Attributes[key]; ok {
			t.Fatalf("raw detail %q should not remain in attributes: %+v", key, payload.Attributes)
		}
	}
	if payload.Attributes["raw_input_chars"] != len("TOKEN=abc command") || payload.Attributes["raw_output_chars"] != len("stderr with api_key") {
		t.Fatalf("payload should retain raw detail sizes in attributes: %+v", payload.Attributes)
	}
}

// TestMonitorPayloadFromTelemetryEventMapsMCPRequestToToolEvent verifies the behavior covered
// by monitor payload from telemetry event maps mcp request to tool event.
func TestMonitorPayloadFromTelemetryEventMapsMCPRequestToToolEvent(t *testing.T) {
	event := runtimepkg.NewSessionTraceTelemetryEvent(runtimepkg.SessionTraceRecord{
		SessionID: "session-1",
		Name:      "mcp_request_finished",
		Attributes: map[string]interface{}{
			"tool_name":   "mcp",
			"mcp_server":  "github",
			"mcp_method":  "tools/call",
			"mcp_tool":    "search",
			"duration_ms": int64(31),
			"is_error":    false,
		},
	})
	messageType, payload, ok := monitorPayloadFromTelemetryEvent(event, "/tmp/work")
	if !ok {
		t.Fatal("payload not produced")
	}
	if messageType != monitorpkg.MessageToolEvent {
		t.Fatalf("message type = %q, want tool_event", messageType)
	}
	if payload.ToolName != "mcp" || payload.Kind != "mcp_request_finished" || payload.Severity != "" {
		t.Fatalf("payload summary fields = %+v", payload)
	}
	if payload.Attributes["mcp_server"] != "github" || payload.Attributes["mcp_method"] != "tools/call" || payload.Attributes["duration_ms"] != int64(31) {
		t.Fatalf("payload attributes = %+v", payload.Attributes)
	}
}

// TestMonitorPayloadFromSessionTraceMapsLLMUsageToTurnEvent verifies the behavior covered by
// monitor payload from session trace maps llm usage to turn event.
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

// TestMonitorPayloadFromSessionTraceMarksDeniedPermissionWarning verifies the behavior covered
// by monitor payload from session trace marks denied permission warning.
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

// TestDiagnosticPayloadFromSessionTraceStartsForFailedToolTelemetry verifies the behavior
// covered by diagnostic payload from session trace starts for failed tool telemetry.
func TestDiagnosticPayloadFromSessionTraceStartsForFailedToolTelemetry(t *testing.T) {
	payload, ok := diagnosticPayloadFromSessionTrace(runtimepkg.SessionTraceRecord{
		SessionID:   "session-1",
		Name:        "tool_execution_finished",
		TimestampMs: 1700000000000,
		Attributes: map[string]interface{}{
			"tool_name":      "bash",
			"is_error":       true,
			"duration_ms":    int64(42),
			"error":          "exit status 1",
			"raw_input":      "TOKEN=abc command",
			"raw_output":     "stderr with api_key",
			"failure_output": "tool failed with stderr",
		},
	}, "/tmp/work")
	if !ok {
		t.Fatal("diagnostic payload not produced")
	}
	if payload.Kind != "tool_error_diagnostics_started" || payload.Severity != "error" || payload.ToolName != "bash" {
		t.Fatalf("payload summary fields = %+v", payload)
	}
	if payload.SessionID != "session-1" || payload.Workspace != "/tmp/work" || payload.Message != "exit status 1" {
		t.Fatalf("payload identity fields = %+v", payload)
	}
	if payload.RawInput != "TOKEN=abc command" || payload.RawOutput != "stderr with api_key" {
		t.Fatalf("payload raw fields = %+v", payload)
	}
	for _, key := range []string{"raw_input", "raw_output", "failure_output"} {
		if _, ok := payload.Attributes[key]; ok {
			t.Fatalf("raw detail %q should not remain in attributes: %+v", key, payload.Attributes)
		}
	}
	if payload.Attributes["raw_input_chars"] != len("TOKEN=abc command") || payload.Attributes["raw_output_chars"] != len("stderr with api_key") {
		t.Fatalf("payload should retain raw detail sizes in attributes: %+v", payload.Attributes)
	}
}

// TestDiagnosticPayloadFromSessionTraceSkipsSuccessfulToolTelemetry verifies the behavior
// covered by diagnostic payload from session trace skips successful tool telemetry.
func TestDiagnosticPayloadFromSessionTraceSkipsSuccessfulToolTelemetry(t *testing.T) {
	_, ok := diagnosticPayloadFromSessionTrace(runtimepkg.SessionTraceRecord{
		SessionID: "session-1",
		Name:      "tool_execution_finished",
		Attributes: map[string]interface{}{
			"tool_name": "bash",
			"is_error":  false,
		},
	}, "/tmp/work")
	if ok {
		t.Fatal("diagnostic payload should not be produced for successful tool telemetry")
	}
}
