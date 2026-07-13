// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package workledger

import (
	"path/filepath"
	"testing"
)

// TestReduceBuildsTeamAndAgentSnapshot verifies the behavior covered by reduce builds team and
// agent snapshot.
func TestReduceBuildsTeamAndAgentSnapshot(t *testing.T) {
	workspace := filepath.Join(t.TempDir(), "repo")
	events := []Event{
		{ID: "evt1", Type: "team.created", At: "2026-01-01T00:00:00Z", WorkspaceRoot: workspace, TeamID: "team1", Status: "created", Data: map[string]any{
			"name":        "Build ledger",
			"task_count":  1,
			"agent_count": 1,
			"task_ids":    []any{"task1"},
			"agent_ids":   []any{"agent1"},
		}},
		{ID: "evt2", Type: "lane.started", At: "2026-01-01T00:01:00Z", WorkspaceRoot: workspace, TeamID: "team1", AgentID: "agent1", TaskID: "task1", Status: "running", Data: map[string]any{
			"name": "Implementer",
		}},
		{ID: "evt3", Type: "lane.completed", At: "2026-01-01T00:02:00Z", WorkspaceRoot: workspace, TeamID: "team1", AgentID: "agent1", Status: "completed", Message: "done"},
	}

	snapshot := Reduce(events)
	if snapshot.WorkspaceRoot != workspace || snapshot.Counts.Events != 3 || snapshot.Counts.Teams != 1 || snapshot.Counts.Agents != 1 {
		t.Fatalf("unexpected counts/root: %#v", snapshot)
	}
	if snapshot.LastEventID != "evt3" || snapshot.LastEventAt != "2026-01-01T00:02:00Z" {
		t.Fatalf("unexpected last event: %#v", snapshot)
	}
	team := snapshot.Teams[0]
	if team.TeamID != "team1" || team.Name != "Build ledger" || team.Status != "created" || team.TaskCount != 1 || team.AgentCount != 1 {
		t.Fatalf("unexpected team snapshot: %#v", team)
	}
	if len(team.TaskIDs) != 1 || team.TaskIDs[0] != "task1" || len(team.AgentIDs) != 1 || team.AgentIDs[0] != "agent1" {
		t.Fatalf("unexpected team ids: %#v", team)
	}
	agent := snapshot.Agents[0]
	if agent.AgentID != "agent1" || agent.TeamID != "team1" || agent.Status != "completed" || agent.Name != "Implementer" || agent.TaskID != "task1" || agent.Message != "done" {
		t.Fatalf("unexpected agent snapshot: %#v", agent)
	}
}

// TestLedgerSnapshotUsesReplayFilter verifies the behavior covered by ledger snapshot uses
// replay filter.
func TestLedgerSnapshotUsesReplayFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	ledger := New(path)
	if _, err := ledger.Append(Event{Type: "team.created", WorkspaceRoot: "/tmp/work", TeamID: "team1", Status: "created"}); err != nil {
		t.Fatalf("append team1: %v", err)
	}
	if _, err := ledger.Append(Event{Type: "team.created", WorkspaceRoot: "/tmp/other", TeamID: "team2", Status: "created"}); err != nil {
		t.Fatalf("append team2: %v", err)
	}
	snapshot, err := ledger.Snapshot(Filter{WorkspaceRoot: "/tmp/work"})
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snapshot.Counts.Events != 1 || snapshot.Counts.Teams != 1 || snapshot.Teams[0].TeamID != "team1" {
		t.Fatalf("unexpected filtered snapshot: %#v", snapshot)
	}
}
