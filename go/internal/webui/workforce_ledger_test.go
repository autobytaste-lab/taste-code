package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

// TestWorkforceEventsReplayReadsWorkLedger verifies the behavior covered by workforce events
// replay reads work ledger.
func TestWorkforceEventsReplayReadsWorkLedger(t *testing.T) {
	workspace := t.TempDir()
	ledger := workledger.New(filepath.Join(t.TempDir(), "events.jsonl"))
	restore := workledger.SetDefaultForTest(ledger)
	defer restore()
	if _, err := workledger.Append(workledger.Event{Type: "team.created", WorkspaceRoot: workspace, TeamID: "team1", Status: "running"}); err != nil {
		t.Fatalf("append event: %v", err)
	}
	if _, err := workledger.Append(workledger.Event{Type: "lane.completed", WorkspaceRoot: workspace, TeamID: "team1", AgentID: "agent1", Status: "completed"}); err != nil {
		t.Fatalf("append event: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	req := httptest.NewRequest(http.MethodGet, "/api/workforce/events?replay=1&limit=1&workspaceRoot="+workspace, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Source   string              `json:"source"`
		Events   []workledger.Event  `json:"events"`
		Snapshot workledger.Snapshot `json:"snapshot"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Source != "work-ledger" {
		t.Fatalf("source = %q", response.Source)
	}
	if len(response.Events) != 1 || response.Events[0].Type != "lane.completed" || response.Events[0].AgentID != "agent1" {
		t.Fatalf("unexpected events: %#v", response.Events)
	}
	if response.Snapshot.Counts.Events != 1 || response.Snapshot.Counts.Agents != 1 || response.Snapshot.Agents[0].AgentID != "agent1" {
		t.Fatalf("unexpected snapshot: %#v", response.Snapshot)
	}
}

// TestWorkforceSnapshotReadsWorkLedger verifies the behavior covered by workforce snapshot
// reads work ledger.
func TestWorkforceSnapshotReadsWorkLedger(t *testing.T) {
	workspace := t.TempDir()
	otherWorkspace := t.TempDir()
	ledger := workledger.New(filepath.Join(t.TempDir(), "events.jsonl"))
	restore := workledger.SetDefaultForTest(ledger)
	defer restore()
	if _, err := workledger.Append(workledger.Event{Type: "team.created", WorkspaceRoot: workspace, TeamID: "team1", Status: "running", Data: map[string]any{"name": "Team One"}}); err != nil {
		t.Fatalf("append event: %v", err)
	}
	if _, err := workledger.Append(workledger.Event{Type: "team.orchestration.completed", WorkspaceRoot: workspace, TeamID: "team1", Status: "completed", Message: "done", Data: map[string]any{"name": "Team One", "agent_count": 1}}); err != nil {
		t.Fatalf("append event: %v", err)
	}
	if _, err := workledger.Append(workledger.Event{Type: "team.created", WorkspaceRoot: otherWorkspace, TeamID: "team2", Status: "running"}); err != nil {
		t.Fatalf("append other event: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	req := httptest.NewRequest(http.MethodGet, "/api/workforce/snapshot?workspaceRoot="+workspace, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Source        string              `json:"source"`
		WorkspaceRoot string              `json:"workspace_root"`
		Path          string              `json:"path"`
		Events        []workledger.Event  `json:"events"`
		Snapshot      workledger.Snapshot `json:"snapshot"`
		Count         int                 `json:"count"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Source != "work-ledger" || response.WorkspaceRoot != workspace || response.Path == "" {
		t.Fatalf("unexpected response metadata: %+v", response)
	}
	if response.Count != 2 || len(response.Events) != 2 {
		t.Fatalf("expected two workspace events, got count=%d events=%#v", response.Count, response.Events)
	}
	if len(response.Snapshot.Teams) != 1 || response.Snapshot.Teams[0].TeamID != "team1" || response.Snapshot.Teams[0].Status != "completed" {
		t.Fatalf("unexpected snapshot: %#v", response.Snapshot)
	}
}

// TestWorkforceSnapshotRejectsUnsupportedMethod verifies the behavior covered by workforce
// snapshot rejects unsupported method.
func TestWorkforceSnapshotRejectsUnsupportedMethod(t *testing.T) {
	workspace := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	req := httptest.NewRequest(http.MethodPost, "/api/workforce/snapshot?workspaceRoot="+workspace, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// TestWorkforceLedgerPruneDryRunEndpoint verifies the behavior covered by workforce ledger
// prune dry run endpoint.
func TestWorkforceLedgerPruneDryRunEndpoint(t *testing.T) {
	workspace := t.TempDir()
	ledger := workledger.New(filepath.Join(t.TempDir(), "events.jsonl"))
	restore := workledger.SetDefaultForTest(ledger)
	defer restore()
	if _, err := workledger.Append(workledger.Event{Type: "team.created", At: "2026-05-01T12:00:00Z", WorkspaceRoot: workspace, TeamID: "team1"}); err != nil {
		t.Fatalf("append old event: %v", err)
	}
	if _, err := workledger.Append(workledger.Event{Type: "team.deleted", At: "2026-05-03T12:00:00Z", WorkspaceRoot: workspace, TeamID: "team1"}); err != nil {
		t.Fatalf("append new event: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	body := strings.NewReader(`{"workspace_root":"` + workspace + `","before":"2026-05-02T00:00:00Z","dry_run":true}`)
	req := httptest.NewRequest(http.MethodPost, "/api/workforce/ledger/prune", body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Result workledger.PruneResult `json:"result"`
		Count  int                    `json:"count"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Result.DryRun || response.Result.PrunedCount != 1 || response.Count != 2 {
		t.Fatalf("unexpected prune response: %+v body=%s", response, rec.Body.String())
	}
	events, err := ledger.Replay(workledger.Filter{WorkspaceRoot: workspace})
	if err != nil {
		t.Fatalf("replay after dry-run: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("dry-run should not rewrite ledger, got %#v", events)
	}
}

// TestWorkforceLedgerPruneApplyEndpoint verifies the behavior covered by workforce ledger
// prune apply endpoint.
func TestWorkforceLedgerPruneApplyEndpoint(t *testing.T) {
	workspace := t.TempDir()
	ledger := workledger.New(filepath.Join(t.TempDir(), "events.jsonl"))
	restore := workledger.SetDefaultForTest(ledger)
	defer restore()
	if _, err := workledger.Append(workledger.Event{Type: "team.created", At: "2026-05-01T12:00:00Z", WorkspaceRoot: workspace, TeamID: "team1"}); err != nil {
		t.Fatalf("append old event: %v", err)
	}
	if _, err := workledger.Append(workledger.Event{Type: "team.deleted", At: "2026-05-03T12:00:00Z", WorkspaceRoot: workspace, TeamID: "team1"}); err != nil {
		t.Fatalf("append new event: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	body := strings.NewReader(`{"workspace_root":"` + workspace + `","before":"2026-05-02T00:00:00Z"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/workforce/ledger/prune", body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	events, err := ledger.Replay(workledger.Filter{WorkspaceRoot: workspace})
	if err != nil {
		t.Fatalf("replay after prune: %v", err)
	}
	if len(events) != 1 || events[0].Type != "team.deleted" {
		t.Fatalf("expected only new event after prune, got %#v", events)
	}
}

// TestWorkforceLedgerPruneRejectsUnsafeRequest verifies the behavior covered by workforce
// ledger prune rejects unsafe request.
func TestWorkforceLedgerPruneRejectsUnsafeRequest(t *testing.T) {
	workspace := t.TempDir()
	ledger := workledger.New(filepath.Join(t.TempDir(), "events.jsonl"))
	restore := workledger.SetDefaultForTest(ledger)
	defer restore()
	if _, err := workledger.Append(workledger.Event{Type: "team.created", WorkspaceRoot: workspace}); err != nil {
		t.Fatalf("append event: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	req := httptest.NewRequest(http.MethodPost, "/api/workforce/ledger/prune", strings.NewReader(`{"workspace_root":"`+workspace+`"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// TestWorkforceLedgerPruneRejectsUnsupportedMethod verifies the behavior covered by workforce
// ledger prune rejects unsupported method.
func TestWorkforceLedgerPruneRejectsUnsupportedMethod(t *testing.T) {
	workspace := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	req := httptest.NewRequest(http.MethodGet, "/api/workforce/ledger/prune?workspaceRoot="+workspace, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}
