package monitor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestAgentDisabledWithoutConfig(t *testing.T) {
	agent := NewAgent(AgentConfig{})
	if agent.Enabled() {
		t.Fatal("agent enabled with empty config")
	}
}

func TestAgentBuildsHelloAndSnapshot(t *testing.T) {
	agent := NewAgent(AgentConfig{
		CoordinatorURL:   "ws://example.invalid",
		Token:            "secret",
		RuntimeID:        "runtime-1",
		Name:             "Runtime",
		Workspace:        "/tmp/work",
		SnapshotInterval: time.Second,
		SnapshotProvider: func(snapshot RuntimeSnapshotPayload) RuntimeSnapshotPayload {
			snapshot.ActiveTurns = 1
			snapshot.ActiveTools = 2
			return snapshot
		},
	})
	hello := agent.helloEnvelope()
	if hello.Type != MessageRuntimeHello || hello.RuntimeID != "runtime-1" {
		t.Fatalf("hello = %+v", hello)
	}
	var helloPayload RuntimeHelloPayload
	if err := json.Unmarshal(hello.Payload, &helloPayload); err != nil {
		t.Fatal(err)
	}
	if helloPayload.Name != "Runtime" || helloPayload.Workspace != "/tmp/work" {
		t.Fatalf("hello payload = %+v", helloPayload)
	}
	snapshot := agent.snapshotEnvelope()
	if snapshot.Type != MessageRuntimeSnapshot || snapshot.Sequence <= hello.Sequence {
		t.Fatalf("snapshot = %+v hello = %+v", snapshot, hello)
	}
	var snapshotPayload RuntimeSnapshotPayload
	if err := json.Unmarshal(snapshot.Payload, &snapshotPayload); err != nil {
		t.Fatal(err)
	}
	if snapshotPayload.Goroutines <= 0 || snapshotPayload.UptimeSeconds < 0 || snapshotPayload.HeapAllocBytes == 0 || snapshotPayload.HeapSysBytes == 0 {
		t.Fatalf("snapshot payload = %+v", snapshotPayload)
	}
	if snapshotPayload.ActiveTurns != 1 || snapshotPayload.ActiveTools != 2 {
		t.Fatalf("snapshot provider not applied: %+v", snapshotPayload)
	}
}

func TestAgentStreamsHelloToCoordinator(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	received := make(chan Envelope, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()
		var env Envelope
		if err := conn.ReadJSON(&env); err != nil {
			t.Errorf("read: %v", err)
			return
		}
		received <- env
	}))
	defer server.Close()

	agent := NewAgent(AgentConfig{CoordinatorURL: "ws" + server.URL[len("http"):], Token: "secret", RuntimeID: "runtime-1", SnapshotInterval: time.Hour})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go agent.Run(ctx)
	select {
	case env := <-received:
		if env.Type != MessageRuntimeHello || env.RuntimeID != "runtime-1" {
			t.Fatalf("env = %+v", env)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for hello")
	}
}
