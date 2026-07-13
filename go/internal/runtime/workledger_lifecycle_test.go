// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

// installRuntimeWorkLedgerForTest implements the install runtime work ledger for test operation.
func installRuntimeWorkLedgerForTest(t *testing.T) *workledger.Ledger {
	t.Helper()
	ledger := workledger.New(filepath.Join(t.TempDir(), "events.jsonl"))
	restore := workledger.SetDefaultForTest(ledger)
	t.Cleanup(restore)
	return ledger
}

// TestTeamCleanupAndDeleteRecordWorkLedgerEvents verifies the behavior covered by team cleanup
// and delete record work ledger events.
func TestTeamCleanupAndDeleteRecordWorkLedgerEvents(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ledger := installRuntimeWorkLedgerForTest(t)
	defaultTeamRegistry = NewTeamRegistry()

	team := defaultTeamRegistry.Create("ledger lifecycle", []string{"task-a"}, []string{"agent-a"})
	if _, err := handleTeamCleanupBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID)); err != nil {
		t.Fatalf("team_cleanup failed: %v", err)
	}
	if _, err := handleTeamDeleteBuiltin(fmt.Sprintf(`{"team_id":%q,"delete_agent_files":true}`, team.TeamID)); err != nil {
		t.Fatalf("team_delete failed: %v", err)
	}
	events, err := ledger.Replay(workledger.Filter{TeamID: team.TeamID})
	if err != nil {
		t.Fatalf("replay ledger: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected cleanup and delete events, got %#v", events)
	}
	if events[0].Type != "team.cleaned" || events[0].Message != "team cleanup completed" {
		t.Fatalf("unexpected cleanup event: %#v", events[0])
	}
	if events[1].Type != "team.deleted" || events[1].Status != "running" {
		t.Fatalf("unexpected delete event: %#v", events[1])
	}
	if got, ok := events[1].Data["agent_files_deleted"].(bool); !ok || !got {
		t.Fatalf("delete event should record agent_files_deleted=true, got %#v", events[1].Data)
	}
}

// TestMarkTeamOrchestrationFailedRecordsWorkLedgerEvent verifies the behavior covered by mark
// team orchestration failed records work ledger event.
func TestMarkTeamOrchestrationFailedRecordsWorkLedgerEvent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ledger := installRuntimeWorkLedgerForTest(t)
	defaultTeamRegistry = NewTeamRegistry()

	team := defaultTeamRegistry.Create("failed coordination", []string{"task-a"}, []string{"agent-a"})
	defaultTeamRegistry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.WorkspaceDir = "/tmp/ledger-workspace"
	})
	markTeamOrchestrationFailed(defaultTeamRegistry, team.TeamID, "boom")

	events, err := ledger.Replay(workledger.Filter{TeamID: team.TeamID, Type: "team.orchestration.failed"})
	if err != nil {
		t.Fatalf("replay ledger: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected one failed orchestration event, got %#v", events)
	}
	if events[0].WorkspaceRoot != "/tmp/ledger-workspace" || events[0].Message != "boom" {
		t.Fatalf("unexpected failed event: %#v", events[0])
	}
	if got := events[0].Data["orchestration_status"]; got != "failed" {
		t.Fatalf("expected orchestration_status failed, got %#v in %#v", got, events[0].Data)
	}
}

// TestWorkLedgerBuiltinReturnsSnapshotForLifecycleEvents verifies the behavior covered by work
// ledger builtin returns snapshot for lifecycle events.
func TestWorkLedgerBuiltinReturnsSnapshotForLifecycleEvents(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ledger := installRuntimeWorkLedgerForTest(t)
	defaultTeamRegistry = NewTeamRegistry()
	team := defaultTeamRegistry.Create("snapshot team", []string{"task-a"}, []string{"agent-a"})
	if _, err := ledger.Append(workledger.Event{Type: "team.created", WorkspaceRoot: "/tmp/workspace", TeamID: team.TeamID, Status: "running", Message: "created", Data: map[string]any{"name": team.Name}}); err != nil {
		t.Fatalf("append created: %v", err)
	}
	if _, err := ledger.Append(workledger.Event{Type: "team.orchestration.failed", WorkspaceRoot: "/tmp/workspace", TeamID: team.TeamID, Status: "failed", Message: "failed", Data: map[string]any{"name": team.Name, "orchestration_status": "failed"}}); err != nil {
		t.Fatalf("append failed: %v", err)
	}

	raw, err := handleWorkLedgerBuiltin(fmt.Sprintf(`{"action":"snapshot","team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("work_ledger snapshot failed: %v", err)
	}
	var decoded struct {
		Snapshot workledger.Snapshot `json:"snapshot"`
		Count    int                 `json:"count"`
	}
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatalf("decode snapshot: %v output=%s", err, raw)
	}
	if decoded.Count != 2 || len(decoded.Snapshot.Teams) != 1 {
		t.Fatalf("unexpected snapshot: %+v output=%s", decoded, raw)
	}
	if decoded.Snapshot.Teams[0].LastEventType != "team.orchestration.failed" || decoded.Snapshot.Teams[0].Status != "failed" {
		t.Fatalf("unexpected team snapshot: %+v", decoded.Snapshot.Teams[0])
	}
}

// TestWorkLedgerPruneBuiltinDryRun verifies the behavior covered by work ledger prune builtin dry run.
func TestWorkLedgerPruneBuiltinDryRun(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ledger := installRuntimeWorkLedgerForTest(t)
	if _, err := ledger.Append(workledger.Event{Type: "team.created", At: "2026-05-01T12:00:00Z", WorkspaceRoot: "/tmp/workspace", TeamID: "team-prune"}); err != nil {
		t.Fatalf("append old: %v", err)
	}
	if _, err := ledger.Append(workledger.Event{Type: "team.deleted", At: "2026-05-03T12:00:00Z", WorkspaceRoot: "/tmp/workspace", TeamID: "team-prune"}); err != nil {
		t.Fatalf("append new: %v", err)
	}

	raw, err := handleWorkLedgerPruneBuiltin(`{"workspace_root":"/tmp/workspace","team_id":"team-prune","before":"2026-05-02T00:00:00Z","dry_run":true}`)
	if err != nil {
		t.Fatalf("work_ledger_prune dry-run failed: %v", err)
	}
	var decoded struct {
		Result workledger.PruneResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatalf("decode prune result: %v output=%s", err, raw)
	}
	if !decoded.Result.DryRun || decoded.Result.PrunedCount != 1 || decoded.Result.RetainedCount != 1 {
		t.Fatalf("unexpected prune result: %+v output=%s", decoded.Result, raw)
	}
	events, err := ledger.Replay(workledger.Filter{TeamID: "team-prune"})
	if err != nil {
		t.Fatalf("replay after dry-run: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("dry-run should not prune events, got %#v", events)
	}
}
