// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

// TestAgentDisabledWithoutConfig verifies the behavior covered by agent disabled without config.
func TestAgentDisabledWithoutConfig(t *testing.T) {
	agent := NewAgent(AgentConfig{})
	if agent.Enabled() {
		t.Fatal("agent enabled with empty config")
	}
}

// TestAgentBuildsHelloAndSnapshot verifies the behavior covered by agent builds hello and snapshot.
func TestAgentBuildsHelloAndSnapshot(t *testing.T) {
	agent := NewAgent(AgentConfig{
		CoordinatorURL:   "ws://example.invalid",
		Token:            "secret",
		RuntimeID:        "runtime-1",
		Name:             "Runtime",
		Workspace:        "/tmp/work",
		SnapshotInterval: time.Second,
		QueueSize:        2,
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

// TestAgentQueuesMonitorEventsAndReportsDrops verifies the behavior covered by agent queues
// monitor events and reports drops.
func TestAgentQueuesMonitorEventsAndReportsDrops(t *testing.T) {
	agent := NewAgent(AgentConfig{
		CoordinatorURL: "ws://example.invalid",
		Token:          "secret",
		RuntimeID:      "runtime-1",
		Workspace:      "/tmp/work",
		QueueSize:      1,
	})
	if ok := agent.RecordEvent(MessageToolEvent, EventPayload{Kind: "tool_execution_finished", ToolName: "bash"}); !ok {
		t.Fatal("first queued event was dropped")
	}
	if ok := agent.RecordEvent(MessageToolEvent, EventPayload{Kind: "tool_execution_finished", ToolName: "grep"}); ok {
		t.Fatal("second queued event should be dropped when queue is full")
	}
	if agent.DroppedEvents() != 1 {
		t.Fatalf("dropped events = %d, want 1", agent.DroppedEvents())
	}
	env := <-agent.events
	if env.Type != MessageToolEvent {
		t.Fatalf("event type = %q, want %q", env.Type, MessageToolEvent)
	}
	var payload EventPayload
	if err := json.Unmarshal(env.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Workspace != "/tmp/work" || payload.ToolName != "bash" || payload.OccurredAt.IsZero() {
		t.Fatalf("payload = %+v", payload)
	}

	snapshot := agent.snapshotEnvelope()
	var snapshotPayload RuntimeSnapshotPayload
	if err := json.Unmarshal(snapshot.Payload, &snapshotPayload); err != nil {
		t.Fatal(err)
	}
	if snapshotPayload.DroppedMonitorEvents != 1 {
		t.Fatalf("snapshot dropped events = %d, want 1", snapshotPayload.DroppedMonitorEvents)
	}
}

// TestAgentRejectsUnsupportedEventType verifies the behavior covered by agent rejects
// unsupported event type.
func TestAgentRejectsUnsupportedEventType(t *testing.T) {
	agent := NewAgent(AgentConfig{CoordinatorURL: "ws://example.invalid", Token: "secret", RuntimeID: "runtime-1"})
	if agent.RecordEvent(MessageRuntimeHello, EventPayload{Kind: "bad"}) {
		t.Fatal("runtime hello should not be accepted as queued event")
	}
}

// TestAgentStreamsHelloToCoordinator verifies the behavior covered by agent streams hello to
// coordinator.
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

// TestAgentStreamsQueuedEventToCoordinator verifies the behavior covered by agent streams
// queued event to coordinator.
func TestAgentStreamsQueuedEventToCoordinator(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	received := make(chan Envelope, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()
		for i := 0; i < 2; i++ {
			var env Envelope
			if err := conn.ReadJSON(&env); err != nil {
				t.Errorf("read %d: %v", i, err)
				return
			}
			received <- env
		}
	}))
	defer server.Close()

	agent := NewAgent(AgentConfig{CoordinatorURL: "ws" + server.URL[len("http"):], Token: "secret", RuntimeID: "runtime-1", SnapshotInterval: time.Hour})
	if ok := agent.RecordEvent(MessageTurnEvent, EventPayload{Kind: "turn_completed", SessionID: "session-1"}); !ok {
		t.Fatal("queued turn event was dropped")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go agent.Run(ctx)

	var got []Envelope
	for len(got) < 2 {
		select {
		case env := <-received:
			got = append(got, env)
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for queued event")
		}
	}
	if got[0].Type != MessageRuntimeHello || got[1].Type != MessageTurnEvent {
		t.Fatalf("received = %+v", got)
	}
}
