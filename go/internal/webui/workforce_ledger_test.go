// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

// TestWorkforceCurrentFallsBackToWorkLedger verifies the Flutter-facing workforce endpoint
// returns durable team and child-agent activity when no in-memory TUI workforce exists.
func TestWorkforceCurrentFallsBackToWorkLedger(t *testing.T) {
	workspace := t.TempDir()
	ledger := workledger.New(filepath.Join(t.TempDir(), "events.jsonl"))
	restore := workledger.SetDefaultForTest(ledger)
	defer restore()
	if _, err := workledger.Append(workledger.Event{
		Type:          "team.created",
		WorkspaceRoot: workspace,
		TeamID:        "team1",
		Status:        "running",
		Message:       "team created",
		Data: map[string]any{
			"name":        "Team One",
			"agent_count": 1,
			"agent_ids":   []string{"agent1"},
		},
	}); err != nil {
		t.Fatalf("append team event: %v", err)
	}
	if _, err := workledger.Append(workledger.Event{
		Type:          "lane.running",
		WorkspaceRoot: workspace,
		TeamID:        "team1",
		AgentID:       "agent1",
		Status:        "running",
		Message:       "reading files",
		Data: map[string]any{
			"name":             "Research Lane",
			"responsibility":   "research",
			"current_activity": "reading files",
			"model":            "gpt-test",
			"provider":         "test-provider",
		},
	}); err != nil {
		t.Fatalf("append lane event: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	req := httptest.NewRequest(http.MethodGet, "/api/workforce?workspaceRoot="+workspace, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response workforceDTO
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Source != "work-ledger" {
		t.Fatalf("source = %q body=%s", response.Source, rec.Body.String())
	}
	if len(response.Teams) != 1 || response.Teams[0].TeamID != "team1" || response.Teams[0].Name != "Team One" {
		t.Fatalf("unexpected teams: %#v", response.Teams)
	}
	if len(response.Teams[0].Agents) != 1 {
		t.Fatalf("expected nested child agent, got %#v", response.Teams[0].Agents)
	}
	agent := response.Teams[0].Agents[0]
	if agent.AgentID != "agent1" || agent.TeamID != "team1" || agent.Status != "running" || agent.Activity != "reading files" || agent.Responsibility != "research" {
		t.Fatalf("unexpected child agent: %#v", agent)
	}
	if len(agent.LaneEvents) != 1 || agent.LaneEvents[0].Name != "lane.running" || agent.LaneEvents[0].Detail != "reading files" {
		t.Fatalf("unexpected lane events: %#v", agent.LaneEvents)
	}
}

// TestWorkforceEventsStreamPublishesUpdatedChildAgentActivity verifies the Flutter-facing
// workforce SSE API emits fresh child-agent activity instead of leaving the UI stuck on queued.
func TestWorkforceEventsStreamPublishesUpdatedChildAgentActivity(t *testing.T) {
	workspace := t.TempDir()
	previousInterval := workforcePubSubInterval
	workforcePubSubInterval = 10 * time.Millisecond
	t.Cleanup(func() { workforcePubSubInterval = previousInterval })

	var mu sync.Mutex
	status := "queued"
	activity := "queued"
	provider := func() *tui.BubbleREPLWorkforceEvent {
		mu.Lock()
		defer mu.Unlock()
		agent := tui.BubbleREPLAgentStatus{
			AgentID:        "agent-builder",
			TeamID:         "team-live",
			Name:           "Builder",
			Status:         status,
			Activity:       activity,
			Responsibility: "implement",
			Provider:       "openai",
			Model:          "gpt-test",
			LaneEvents: []tui.BubbleREPLLaneEvent{{
				Name:   "activity",
				At:     "2026-05-26T12:00:00Z",
				Detail: activity,
			}},
		}
		summary := tui.BubbleREPLTeamSummary{Unknown: 1}
		if status == "running" {
			summary = tui.BubbleREPLTeamSummary{Running: 1}
		}
		return &tui.BubbleREPLWorkforceEvent{
			Source: "test-provider",
			Teams: []tui.BubbleREPLTeamStatus{{
				TeamID:     "team-live",
				Name:       "Live Team",
				Status:     "running",
				TaskCount:  1,
				AgentCount: 1,
				Summary:    summary,
				Agents:     []tui.BubbleREPLAgentStatus{agent},
			}},
		}
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, WorkforceStatus: provider})
	server := httptest.NewServer(handler)
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/workforce/events?workspaceRoot="+workspace, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	scanner := bufio.NewScanner(resp.Body)
	readWorkforce := func(wantActivity string) streamEvent {
		t.Helper()
		deadline := time.After(2 * time.Second)
		lines := make(chan string, 1)
		go func() {
			for scanner.Scan() {
				line := scanner.Text()
				if strings.HasPrefix(line, "data: ") {
					lines <- strings.TrimPrefix(line, "data: ")
					return
				}
			}
			lines <- ""
		}()
		for {
			select {
			case raw := <-lines:
				if raw == "" {
					t.Fatalf("stream ended before activity %q", wantActivity)
				}
				var event streamEvent
				if err := json.Unmarshal([]byte(raw), &event); err != nil {
					t.Fatalf("decode SSE data %q: %v", raw, err)
				}
				if event.Type == "workforce" && event.Workforce != nil && len(event.Workforce.Teams) == 1 &&
					len(event.Workforce.Teams[0].Agents) == 1 && event.Workforce.Teams[0].Agents[0].Activity == wantActivity {
					return event
				}
				go func() {
					for scanner.Scan() {
						line := scanner.Text()
						if strings.HasPrefix(line, "data: ") {
							lines <- strings.TrimPrefix(line, "data: ")
							return
						}
					}
					lines <- ""
				}()
			case <-deadline:
				t.Fatalf("timed out waiting for activity %q", wantActivity)
			}
		}
	}

	initial := readWorkforce("queued")
	if got := initial.Workforce.Teams[0].Agents[0].Status; got != "queued" {
		t.Fatalf("initial status = %q", got)
	}
	mu.Lock()
	status = "running"
	activity = "using tool: read_file"
	mu.Unlock()
	updated := readWorkforce("using tool: read_file")
	agent := updated.Workforce.Teams[0].Agents[0]
	if agent.Status != "running" || len(agent.LaneEvents) != 1 || agent.LaneEvents[0].Detail != "using tool: read_file" {
		t.Fatalf("updated agent did not include live status/activity/lane event: %#v", agent)
	}
}

// TestWorkforceEventsStreamPublishesMonitorBrokerUpdate verifies monitor updates are
// published immediately to the Flutter-facing workforce SSE API rather than waiting for
// the polling interval or leaving a lane stuck in queued state.
func TestWorkforceEventsStreamPublishesMonitorBrokerUpdate(t *testing.T) {
	workspace := t.TempDir()
	previousInterval := workforcePubSubInterval
	workforcePubSubInterval = time.Hour
	t.Cleanup(func() { workforcePubSubInterval = previousInterval })

	broker := runtime.NewTeamMonitorBroker(10)
	var mu sync.Mutex
	status := "queued"
	activity := "queued"
	provider := func() *tui.BubbleREPLWorkforceEvent {
		mu.Lock()
		defer mu.Unlock()
		return &tui.BubbleREPLWorkforceEvent{
			Source: "test-provider",
			Teams: []tui.BubbleREPLTeamStatus{{
				TeamID:     "team-live",
				Name:       "Live Team",
				Status:     "running",
				TaskCount:  1,
				AgentCount: 1,
				Summary:    tui.BubbleREPLTeamSummary{Running: 1},
				Agents: []tui.BubbleREPLAgentStatus{{
					AgentID:        "agent-builder",
					TeamID:         "team-live",
					Name:           "Builder",
					Status:         status,
					Activity:       activity,
					Responsibility: "implement",
					Provider:       "openai",
					Model:          "gpt-test",
					LaneEvents: []tui.BubbleREPLLaneEvent{{
						Name:   "activity",
						At:     "2026-05-26T12:00:00Z",
						Detail: activity,
					}},
				}},
			}},
		}
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, TeamMonitorBroker: broker, WorkforceStatus: provider})
	server := httptest.NewServer(handler)
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/workforce/events?workspaceRoot="+workspace, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}

	updates := make(chan streamEvent, 4)
	errs := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var event streamEvent
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
				errs <- err
				return
			}
			updates <- event
		}
		if err := scanner.Err(); err != nil {
			errs <- err
		}
	}()

	waitForInitial := func() {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case event := <-updates:
				if event.Type == "workforce" {
					return
				}
			case err := <-errs:
				t.Fatalf("stream read: %v", err)
			case <-deadline:
				t.Fatal("timed out waiting for initial workforce event")
			}
		}
	}
	waitForInitial()

	mu.Lock()
	status = "running"
	activity = "using tool: rg"
	mu.Unlock()
	broker.Publish(runtime.TeamMonitorEvent{
		Type:    runtime.TeamMonitorEventAgentActivityChanged,
		TeamID:  "team-live",
		AgentID: "agent-builder",
		Payload: map[string]any{
			"workspace_root": workspace,
			"activity":       "using tool: rg",
			"status":         "running",
		},
	})

	deadline := time.After(2 * time.Second)
	for {
		select {
		case event := <-updates:
			if event.Type != "workforce" || event.Workforce == nil || len(event.Workforce.Teams) == 0 || len(event.Workforce.Teams[0].Agents) == 0 {
				continue
			}
			agent := event.Workforce.Teams[0].Agents[0]
			if agent.AgentID == "agent-builder" && agent.Status == "running" && agent.Activity == "using tool: rg" && len(agent.LaneEvents) == 1 && agent.LaneEvents[0].Detail == "using tool: rg" {
				return
			}
		case err := <-errs:
			t.Fatalf("stream read: %v", err)
		case <-deadline:
			t.Fatal("timed out waiting for monitor broker workforce update")
		}
	}
}

// TestWorkforceFromLedgerSnapshotKeepsAgentWithUnknownTeam verifies child-agent activity is
// still exposed when a filtered/replayed ledger contains a lane event but not its team event.
func TestWorkforceFromLedgerSnapshotKeepsAgentWithUnknownTeam(t *testing.T) {
	workforce := workforceFromLedgerSnapshot(workledger.Snapshot{
		Agents: []workledger.AgentSnapshot{{
			AgentID:       "agent1",
			TeamID:        "team1",
			Status:        "running",
			Message:       "still running",
			LastEventType: "lane.running",
			Data: map[string]any{
				"name":             "Worker Lane",
				"current_activity": "still running",
			},
		}},
	})
	if workforce == nil {
		t.Fatal("expected workforce DTO")
	}
	if len(workforce.Teams) != 0 {
		t.Fatalf("expected no teams, got %#v", workforce.Teams)
	}
	if len(workforce.Agents) != 1 {
		t.Fatalf("expected standalone agent, got %#v", workforce.Agents)
	}
	agent := workforce.Agents[0]
	if agent.AgentID != "agent1" || agent.TeamID != "team1" || agent.Status != "running" || agent.Activity != "still running" {
		t.Fatalf("unexpected standalone agent: %#v", agent)
	}
}

func TestActiveWorkforceEventFiltersHistoricalTeams(t *testing.T) {
	event := &tui.BubbleREPLWorkforceEvent{
		Source: "team_list",
		Teams: []tui.BubbleREPLTeamStatus{
			{
				TeamID: "old-complete",
				Status: "completed",
				Agents: []tui.BubbleREPLAgentStatus{{
					AgentID: "agent-complete",
					Status:  "completed",
				}},
			},
			{
				TeamID: "old-failed",
				Status: "failed",
				Agents: []tui.BubbleREPLAgentStatus{{
					AgentID: "agent-failed",
					Status:  "failed",
				}},
			},
			{
				TeamID: "live-team",
				Status: "running",
				Agents: []tui.BubbleREPLAgentStatus{{
					AgentID:  "agent-live",
					Status:   "running",
					Activity: "using tool",
				}},
			},
			{
				TeamID: "stale-assigned-team",
				Status: "running",
				Agents: []tui.BubbleREPLAgentStatus{{
					AgentID: "agent-stale-assigned",
					Status:  "assigned",
					LaneEvents: []tui.BubbleREPLLaneEvent{{
						Name: "lane.assigned",
						At:   time.Now().Add(-2 * activeWorkforceFallbackMaxAge).Format(time.RFC3339),
					}},
				}},
			},
		},
		Agents: []tui.BubbleREPLAgentStatus{
			{AgentID: "root-complete", Status: "completed"},
			{AgentID: "root-live", Status: "queued"},
		},
	}

	filtered := activeWorkforceEvent(event)
	if filtered == nil {
		t.Fatal("expected filtered event")
	}
	if len(filtered.Teams) != 1 || filtered.Teams[0].TeamID != "live-team" {
		t.Fatalf("expected only active team, got %#v", filtered.Teams)
	}
	if len(filtered.Teams[0].Agents) != 1 || filtered.Teams[0].Agents[0].AgentID != "agent-live" {
		t.Fatalf("expected only active nested agent, got %#v", filtered.Teams[0].Agents)
	}
	if len(filtered.Agents) != 1 || filtered.Agents[0].AgentID != "root-live" {
		t.Fatalf("expected only active root agent, got %#v", filtered.Agents)
	}
}

func TestCurrentWorkforceSkipsHistoricalLedgerSnapshot(t *testing.T) {
	workspace := t.TempDir()
	ledger := workledger.New(filepath.Join(t.TempDir(), "events.jsonl"))
	restore := workledger.SetDefaultForTest(ledger)
	defer restore()
	if _, err := workledger.Append(workledger.Event{
		Type:          "team.completed",
		WorkspaceRoot: workspace,
		TeamID:        "old-team",
		Status:        "completed",
		Message:       "done",
	}); err != nil {
		t.Fatalf("append team event: %v", err)
	}
	if _, err := workledger.Append(workledger.Event{
		Type:          "lane.completed",
		WorkspaceRoot: workspace,
		TeamID:        "old-team",
		AgentID:       "old-agent",
		Status:        "completed",
		Message:       "done",
	}); err != nil {
		t.Fatalf("append lane event: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	req := httptest.NewRequest(http.MethodGet, "/api/workforce?workspaceRoot="+workspace, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response workforceDTO
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Teams) != 0 || len(response.Agents) != 0 {
		t.Fatalf("historical workforce should not be returned as current: %#v", response)
	}
}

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

func TestWorkforceLedgerSnapshotIncludesTeamLaneEventsFromChildWorktree(t *testing.T) {
	workspace := t.TempDir()
	childWorktree := filepath.Join(t.TempDir(), "worktrees", "agent1")
	ledger := workledger.New(filepath.Join(t.TempDir(), "events.jsonl"))
	restore := workledger.SetDefaultForTest(ledger)
	defer restore()
	if _, err := workledger.Append(workledger.Event{
		Type:          "team.created",
		WorkspaceRoot: workspace,
		TeamID:        "team1",
		Status:        "running",
		Data: map[string]any{
			"name":      "Team One",
			"agent_ids": []string{"agent1"},
		},
	}); err != nil {
		t.Fatalf("append team event: %v", err)
	}
	if _, err := workledger.Append(workledger.Event{
		Type:          "lane.completed",
		WorkspaceRoot: childWorktree,
		TeamID:        "team1",
		AgentID:       "agent1",
		Status:        "completed",
		Message:       "done",
		Data:          map[string]any{"name": "Agent One"},
	}); err != nil {
		t.Fatalf("append lane event: %v", err)
	}

	events, snapshot, err := workforceLedgerSnapshot(workledger.Filter{WorkspaceRoot: workspace, Limit: 500}, workspace)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("events = %d, want parent team plus child lane: %#v", len(events), events)
	}
	if len(snapshot.Agents) != 1 || snapshot.Agents[0].AgentID != "agent1" || snapshot.Agents[0].Status != "completed" {
		t.Fatalf("snapshot did not include child worktree lane completion: %+v", snapshot)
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
