// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"testing"
	"time"

	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

func TestWorkforceStreamEventFromTeamMonitorTeamCompletedIsTerminal(t *testing.T) {
	event := workforceStreamEventFromTeamMonitorEvent(runtimepkg.TeamMonitorEvent{
		Type:      runtimepkg.TeamMonitorEventTeamCompleted,
		TeamID:    "team-done",
		Timestamp: time.Unix(1700000000, 0).UTC(),
		Payload: map[string]any{
			"message": "team finished",
		},
	})
	if event.Type != "workforce" || event.Workforce == nil {
		t.Fatalf("expected workforce event, got %#v", event)
	}
	if len(event.Workforce.Teams) != 1 {
		t.Fatalf("team count = %d, want 1", len(event.Workforce.Teams))
	}
	team := event.Workforce.Teams[0]
	if team.TeamID != "team-done" {
		t.Fatalf("team id = %q", team.TeamID)
	}
	if team.Status != "completed" {
		t.Fatalf("team status = %q, want completed", team.Status)
	}
	if team.Summary.Completed != 1 || team.Summary.Running != 0 || team.Summary.Failed != 0 {
		t.Fatalf("summary = %+v, want completed terminal", team.Summary)
	}
	if team.AgentCount != 0 || len(team.Agents) != 0 {
		t.Fatalf("team-level completion should not create synthetic active agent: count=%d agents=%+v", team.AgentCount, team.Agents)
	}
}

func TestWorkforceStreamEventFromTeamMonitorTeamFailedIsTerminal(t *testing.T) {
	event := workforceStreamEventFromTeamMonitorEvent(runtimepkg.TeamMonitorEvent{
		Type:   runtimepkg.TeamMonitorEventTeamFailed,
		TeamID: "team-failed",
		Payload: map[string]any{
			"message": "merge failed",
		},
	})
	if event.Workforce == nil || len(event.Workforce.Teams) != 1 {
		t.Fatalf("expected one workforce team, got %#v", event)
	}
	team := event.Workforce.Teams[0]
	if team.Status != "failed" {
		t.Fatalf("team status = %q, want failed", team.Status)
	}
	if team.Summary.Failed != 1 || team.Summary.Running != 0 || team.Summary.Completed != 0 {
		t.Fatalf("summary = %+v, want failed terminal", team.Summary)
	}
	if team.AgentCount != 0 || len(team.Agents) != 0 {
		t.Fatalf("team-level failure should not create synthetic active agent: count=%d agents=%+v", team.AgentCount, team.Agents)
	}
}

func TestWorkforceStreamEventFromTeamMonitorAgentActivityKeepsSyntheticAgent(t *testing.T) {
	event := workforceStreamEventFromTeamMonitorEvent(runtimepkg.TeamMonitorEvent{
		Type:    runtimepkg.TeamMonitorEventAgentActivityChanged,
		TeamID:  "team-live",
		AgentID: "agent-live",
		Payload: map[string]any{
			"activity": "editing files",
			"name":     "Builder",
		},
	})
	if event.Workforce == nil || len(event.Workforce.Teams) != 1 {
		t.Fatalf("expected one workforce team, got %#v", event)
	}
	team := event.Workforce.Teams[0]
	if team.Status != "running" || team.Summary.Running != 1 {
		t.Fatalf("team = %+v, want running synthetic activity", team)
	}
	if team.AgentCount != 1 || len(team.Agents) != 1 {
		t.Fatalf("agent count = %d agents=%+v, want one synthetic agent", team.AgentCount, team.Agents)
	}
	agent := team.Agents[0]
	if agent.AgentID != "agent-live" || agent.Status != "running" || agent.Activity != "editing files" {
		t.Fatalf("agent = %+v", agent)
	}
}
