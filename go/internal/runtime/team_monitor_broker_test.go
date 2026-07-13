// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

func TestTeamMonitorEventJSON(t *testing.T) {
	ts := time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC)
	event := TeamMonitorEvent{
		ID:        "evt_000001",
		Sequence:  123,
		Type:      TeamMonitorEventAgentStatusChanged,
		TeamID:    "team_abc",
		AgentID:   "agent_01",
		LaneID:    "lane_01",
		Timestamp: ts,
		Payload: map[string]any{
			"status":   "running",
			"activity": "Searching codebase",
		},
	}

	data, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}

	assertStringField(t, got, "id", "evt_000001")
	assertNumberField(t, got, "sequence", 123)
	assertStringField(t, got, "type", "agent.status_changed")
	assertStringField(t, got, "team_id", "team_abc")
	assertStringField(t, got, "agent_id", "agent_01")
	assertStringField(t, got, "lane_id", "lane_01")
	assertStringField(t, got, "timestamp", "2026-05-26T12:00:00Z")

	payload, ok := got["payload"].(map[string]any)
	if !ok {
		t.Fatalf("payload = %#v, want object", got["payload"])
	}
	assertStringField(t, payload, "status", "running")
	assertStringField(t, payload, "activity", "Searching codebase")
}

func TestTeamMonitorEventOmitOptionalTargets(t *testing.T) {
	event := TeamMonitorEvent{
		ID:        "evt_000002",
		Sequence:  124,
		Type:      TeamMonitorEventTeamStarted,
		TeamID:    "team_abc",
		Timestamp: time.Date(2026, 5, 26, 12, 0, 1, 0, time.UTC),
	}

	data, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}
	if _, ok := got["agent_id"]; ok {
		t.Fatalf("agent_id present for team-only event: %s", string(data))
	}
	if _, ok := got["lane_id"]; ok {
		t.Fatalf("lane_id present for team-only event: %s", string(data))
	}
}

func TestTeamMonitorBrokerPublishSubscribe(t *testing.T) {
	broker := NewTeamMonitorBroker(10)
	events, unsubscribe := broker.Subscribe(TeamMonitorFilter{})
	defer unsubscribe()

	published := broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventTeamStarted, TeamID: "team_abc"})

	select {
	case got := <-events:
		if got.ID == "" {
			t.Fatalf("published ID is empty")
		}
		if got.Sequence != 1 {
			t.Fatalf("sequence = %d, want 1", got.Sequence)
		}
		if got.Timestamp.IsZero() {
			t.Fatalf("timestamp is zero")
		}
		if got.ID != published.ID || got.Sequence != published.Sequence {
			t.Fatalf("subscriber got %#v, published %#v", got, published)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for published event")
	}
}

func TestTeamMonitorBrokerFilterAndUnsubscribe(t *testing.T) {
	broker := NewTeamMonitorBroker(10)
	teamEvents, unsubscribe := broker.Subscribe(TeamMonitorFilter{TeamID: "team_a"})

	broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventTeamStarted, TeamID: "team_b"})
	select {
	case got := <-teamEvents:
		t.Fatalf("unexpected filtered event: %#v", got)
	case <-time.After(25 * time.Millisecond):
	}

	broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventTeamStarted, TeamID: "team_a"})
	select {
	case got := <-teamEvents:
		if got.TeamID != "team_a" {
			t.Fatalf("team_id = %q, want team_a", got.TeamID)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for matching event")
	}

	unsubscribe()
	broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventTeamStatusChanged, TeamID: "team_a"})
	select {
	case got, ok := <-teamEvents:
		if ok {
			t.Fatalf("unexpected event after unsubscribe: %#v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("subscription channel did not close after unsubscribe")
	}
}

func TestTeamMonitorBrokerReplaySince(t *testing.T) {
	broker := NewTeamMonitorBroker(3)
	broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventTeamStarted, TeamID: "team_a"})
	second := broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventAgentStarted, TeamID: "team_a", AgentID: "agent_1"})
	third := broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventTeamStarted, TeamID: "team_b"})

	replayed, ok := broker.ReplaySince(1, TeamMonitorFilter{TeamID: "team_a"})
	if !ok {
		t.Fatal("ReplaySince returned ok=false for buffered sequence")
	}
	if len(replayed) != 1 || replayed[0].Sequence != second.Sequence {
		t.Fatalf("replayed = %#v, want only second team_a event", replayed)
	}

	replayed, ok = broker.ReplaySince(2, TeamMonitorFilter{})
	if !ok {
		t.Fatal("ReplaySince returned ok=false for buffered sequence")
	}
	if len(replayed) != 1 || replayed[0].Sequence != third.Sequence {
		t.Fatalf("replayed = %#v, want only third event", replayed)
	}
}

func TestTeamMonitorBrokerReplayTooOldRequiresResync(t *testing.T) {
	broker := NewTeamMonitorBroker(2)
	broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventTeamStarted, TeamID: "team_1"})
	broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventTeamStarted, TeamID: "team_2"})
	broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventTeamStarted, TeamID: "team_3"})

	if replayed, ok := broker.ReplaySince(0, TeamMonitorFilter{}); ok {
		t.Fatalf("ReplaySince ok=true with replayed=%#v, want stale cursor resync", replayed)
	}
}

func TestTeamCreatePublishesCreatedAndAgentEvents(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	workspace := filepath.Join(tmp, "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	defaultWorkerRegistry = NewWorkerRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	broker := NewTeamMonitorBroker(10)
	raw, err := handleTeamCreateBuiltinWithDefaults(`{"name":"Monitor Team","cwd":"`+workspace+`","tasks":[{"prompt":"watch team activity","name":"Watcher"}]}`, AgentDefaultRoute{}, broker)
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var result struct {
		TeamID   string   `json:"team_id"`
		AgentIDs []string `json:"agent_ids"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatalf("decode team_create result: %v; %s", err, raw)
	}
	if result.TeamID == "" || len(result.AgentIDs) != 1 {
		t.Fatalf("unexpected team_create result: %+v", result)
	}

	events, ok := broker.ReplaySince(0, TeamMonitorFilter{TeamID: result.TeamID})
	if !ok {
		t.Fatal("ReplaySince returned ok=false for fresh broker")
	}
	var teamCreated *TeamMonitorEvent
	var agentCreated *TeamMonitorEvent
	for i := range events {
		event := &events[i]
		switch event.Type {
		case TeamMonitorEventTeamCreated:
			teamCreated = event
		case TeamMonitorEventAgentCreated:
			if event.AgentID == result.AgentIDs[0] {
				agentCreated = event
			}
		}
	}
	if teamCreated == nil {
		t.Fatalf("missing %s event: %#v", TeamMonitorEventTeamCreated, events)
	}
	if teamCreated.Payload["name"] != "Monitor Team" || teamCreated.Payload["workspace_root"] != workspace {
		t.Fatalf("team created payload = %#v", teamCreated.Payload)
	}
	if agentCreated == nil || agentCreated.LaneID != result.AgentIDs[0] {
		t.Fatalf("agent event mismatch: %#v result=%+v", events, result)
	}
	if agentCreated.Payload["status"] != "assigned" || agentCreated.Payload["workspace_root"] != workspace {
		t.Fatalf("agent created payload = %#v", agentCreated.Payload)
	}
}

func assertStringField(t *testing.T, got map[string]any, key, want string) {
	t.Helper()
	if got[key] != want {
		t.Fatalf("%s = %#v, want %q", key, got[key], want)
	}
}

func assertNumberField(t *testing.T, got map[string]any, key string, want float64) {
	t.Helper()
	if got[key] != want {
		t.Fatalf("%s = %#v, want %v", key, got[key], want)
	}
}

func TestTeamMonitorBrokerSubscribeAllReceivesUnfilteredEvents(t *testing.T) {
	broker := NewTeamMonitorBroker(10)
	events, unsubscribe := broker.SubscribeAll()
	defer unsubscribe()

	published := broker.Publish(TeamMonitorEvent{Type: TeamMonitorEventAgentActivityChanged, TeamID: "team-a", AgentID: "agent-a"})

	select {
	case got := <-events:
		if got.ID != published.ID || got.Sequence != published.Sequence || got.TeamID != "team-a" || got.AgentID != "agent-a" {
			t.Fatalf("unexpected listener event: %#v, published %#v", got, published)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for unfiltered monitor event")
	}
}
