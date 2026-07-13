// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// TestCoordinatorRejectsMissingToken verifies the behavior covered by coordinator rejects
// missing token.
func TestCoordinatorRejectsMissingToken(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/monitor/v1/runtimes", nil)
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// TestCoordinatorAcceptsRuntimeHelloAndListsRuntime verifies the behavior covered by
// coordinator accepts runtime hello and lists runtime.
func TestCoordinatorAcceptsRuntimeHelloAndListsRuntime(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	server := httptest.NewServer(coord)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/admin/monitor/v1/runtime-stream"
	header := http.Header{"Authorization": []string{"Bearer secret"}}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	env := Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: time.Now().UTC(), Type: MessageRuntimeHello, Payload: mustRawMessage(t, RuntimeHelloPayload{Name: "Runtime One", Host: "host-a"})}
	if err := conn.WriteJSON(env); err != nil {
		t.Fatalf("write hello: %v", err)
	}
	var ack map[string]string
	if err := conn.ReadJSON(&ack); err != nil {
		t.Fatalf("read ack: %v", err)
	}
	if ack["status"] != "ok" {
		t.Fatalf("ack = %+v", ack)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/monitor/v1/runtimes", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Runtimes []RuntimeRecord `json:"runtimes"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Runtimes) != 1 || body.Runtimes[0].RuntimeID != "runtime-1" || body.Runtimes[0].Name != "Runtime One" {
		t.Fatalf("body = %+v", body)
	}
}

// TestCoordinatorRecordsSnapshotAndEvents verifies the behavior covered by coordinator records
// snapshot and events.
func TestCoordinatorRecordsSnapshotAndEvents(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: time.Now().UTC(), Type: MessageRuntimeHello, Payload: mustRawMessage(t, RuntimeHelloPayload{Name: "Runtime", Workspace: "/workspace/project-a"})}); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 2, SentAt: time.Now().UTC(), Type: MessageRuntimeSnapshot, Payload: mustRawMessage(t, RuntimeSnapshotPayload{CPUPercent: 40, Goroutines: 12, ActiveTools: 2})}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 3, SentAt: time.Now().UTC(), Type: MessageToolEvent, Payload: mustRawMessage(t, EventPayload{Kind: "tool_execution_finished", ToolName: "bash", Message: "exit status 1", Attributes: map[string]any{"duration_ms": float64(42), "is_error": true}})}); err != nil {
		t.Fatalf("event: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 4, SentAt: time.Now().UTC(), Type: MessageTurnEvent, Payload: mustRawMessage(t, EventPayload{Kind: "llm_usage", Attributes: map[string]any{"provider": "openai", "model": "gpt", "input_tokens": float64(100), "output_tokens": float64(50), "total_tokens": float64(150)}})}); err != nil {
		t.Fatalf("usage event: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/monitor/v1/runtimes/runtime-1", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"activeTools":2`) {
		t.Fatalf("detail body = %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/admin/monitor/v1/events?runtime_id=runtime-1", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("events status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), MessageToolEvent) {
		t.Fatalf("events body = %s", rec.Body.String())
	}
}

// TestCoordinatorServesPrometheusMetrics verifies the behavior covered by coordinator serves
// prometheus metrics.
func TestCoordinatorServesPrometheusMetrics(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: time.Now().UTC(), Type: MessageRuntimeHello, Payload: mustRawMessage(t, RuntimeHelloPayload{Name: "Runtime", Workspace: "/workspace/project-a"})}); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 2, SentAt: time.Now().UTC(), Type: MessageRuntimeSnapshot, Payload: mustRawMessage(t, RuntimeSnapshotPayload{CPUPercent: 40, MemoryBytes: 1024, HeapSysBytes: 2048, Goroutines: 12, ActiveTools: 2, Provider: "openai", Model: "gpt"})}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 3, SentAt: time.Now().UTC(), Type: MessageToolEvent, Payload: mustRawMessage(t, EventPayload{Kind: "tool_execution_finished", ToolName: "bash", Message: "exit status 1", Attributes: map[string]any{"duration_ms": float64(42), "is_error": true}})}); err != nil {
		t.Fatalf("event: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 4, SentAt: time.Now().UTC(), Type: MessageTurnEvent, Payload: mustRawMessage(t, EventPayload{Kind: "llm_usage", Attributes: map[string]any{"provider": "openai", "model": "gpt", "input_tokens": float64(100), "output_tokens": float64(50), "total_tokens": float64(150)}})}); err != nil {
		t.Fatalf("usage event: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/monitor/metrics", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"tastecode_runtime_cpu_percent{runtime_id=\"runtime-1\"} 40",
		"tastecode_runtime_memory_bytes{runtime_id=\"runtime-1\"} 1024",
		"tastecode_runtime_status{runtime_id=\"runtime-1\",status=\"online\"} 1",
		"tastecode_runtime_last_seen_age_seconds{runtime_id=\"runtime-1\"}",
		"tastecode_runtime_heap_sys_bytes{runtime_id=\"runtime-1\"} 2048",
		"tastecode_runtime_active_tools{runtime_id=\"runtime-1\"} 2",
		"tastecode_monitor_events_total{runtime_id=\"runtime-1\",type=\"tool_event\"} 1",
		"tastecode_monitor_event_kinds_total{runtime_id=\"runtime-1\",type=\"tool_event\",kind=\"tool_execution_finished\",severity=\"error\"} 1",
		"tastecode_monitor_event_duration_ms_bucket{runtime_id=\"runtime-1\",type=\"tool_event\",kind=\"tool_execution_finished\",tool_name=\"bash\",status=\"error\",le=\"50\"} 1",
		"tastecode_monitor_event_duration_ms_sum{runtime_id=\"runtime-1\",type=\"tool_event\",kind=\"tool_execution_finished\",tool_name=\"bash\",status=\"error\"} 42",
		"tastecode_monitor_llm_tokens_total{runtime_id=\"runtime-1\",project=\"project-a\",provider=\"openai\",model=\"gpt\",direction=\"total\"} 150",
		"tastecode_monitor_llm_tokens_all_total{direction=\"total\"} 150",
		"tastecode_monitor_project_llm_tokens_total{project=\"project-a\",direction=\"total\"} 150",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q:\n%s", want, body)
		}
	}
}

// TestCoordinatorRedactsStoredMonitorEvents verifies the behavior covered by coordinator
// redacts stored monitor events.
func TestCoordinatorRedactsStoredMonitorEvents(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: time.Now().UTC(), Type: MessageRuntimeHello, Payload: mustRawMessage(t, RuntimeHelloPayload{Name: "Runtime"})}); err != nil {
		t.Fatalf("hello: %v", err)
	}
	payload := EventPayload{
		Kind:      "failed",
		ToolName:  "bash",
		Message:   "authorization: Bearer abc123",
		RawInput:  "TOKEN=abc123 command",
		RawOutput: "api_key: secret-value",
		Attributes: map[string]any{
			"token":  "abc123",
			"nested": map[string]any{"password": "pw"},
		},
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 2, SentAt: time.Now().UTC(), Type: MessageToolEvent, Payload: mustRawMessage(t, payload)}); err != nil {
		t.Fatalf("event: %v", err)
	}
	events, err := coord.store.ListEvents(EventFilter{RuntimeID: "runtime-1", Type: MessageToolEvent})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	body := string(events[0].Payload)
	if strings.Contains(body, "abc123") || strings.Contains(body, "secret-value") || strings.Contains(body, `"pw"`) {
		t.Fatalf("event payload was not redacted: %s", body)
	}
	if !strings.Contains(body, redactedValue) {
		t.Fatalf("event payload missing redaction marker: %s", body)
	}
}

// TestCoordinatorPprofIsOptIn verifies the behavior covered by coordinator pprof is opt in.
func TestCoordinatorPprofIsOptIn(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	req := httptest.NewRequest(http.MethodGet, "/admin/monitor/debug/pprof/goroutine?debug=1", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled pprof status = %d body=%s", rec.Code, rec.Body.String())
	}

	enabled := newTestCoordinator(t, "secret")
	enabled.enablePprof = true
	rec = httptest.NewRecorder()
	enabled.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("enabled pprof status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// newTestCoordinator implements the new test coordinator operation.
func newTestCoordinator(t *testing.T, token string) *Coordinator {
	t.Helper()
	store := openTestStore(t)
	t.Cleanup(func() { _ = store.Close() })
	return NewCoordinator(CoordinatorConfig{Store: store, AdminToken: token, MaxPayloadBytes: 64 * 1024})
}

// TestCoordinatorServesDashboardHTML verifies the behavior covered by coordinator serves
// dashboard html.
func TestCoordinatorServesDashboardHTML(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	req := httptest.NewRequest(http.MethodGet, "/admin/monitor", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "TasteCode Runtime Monitor") || !strings.Contains(body, "/admin/monitor/v1/runtimes") {
		t.Fatalf("dashboard body = %s", body)
	}
}
