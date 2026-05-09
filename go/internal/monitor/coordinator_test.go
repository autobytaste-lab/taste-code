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

func TestCoordinatorRejectsMissingToken(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/monitor/v1/runtimes", nil)
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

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

func TestCoordinatorRecordsSnapshotAndEvents(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: time.Now().UTC(), Type: MessageRuntimeHello, Payload: mustRawMessage(t, RuntimeHelloPayload{Name: "Runtime"})}); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 2, SentAt: time.Now().UTC(), Type: MessageRuntimeSnapshot, Payload: mustRawMessage(t, RuntimeSnapshotPayload{CPUPercent: 40, Goroutines: 12, ActiveTools: 2})}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 3, SentAt: time.Now().UTC(), Type: MessageToolEvent, Payload: mustRawMessage(t, EventPayload{Kind: "failed", ToolName: "bash", Message: "exit status 1"})}); err != nil {
		t.Fatalf("event: %v", err)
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

func newTestCoordinator(t *testing.T, token string) *Coordinator {
	t.Helper()
	store := openTestStore(t)
	t.Cleanup(func() { _ = store.Close() })
	return NewCoordinator(CoordinatorConfig{Store: store, AdminToken: token, MaxPayloadBytes: 64 * 1024})
}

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
