// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"strings"
	"testing"
)

// TestWorkforceEventParsesTeamOrchestration verifies the behavior covered by workforce event
// parses team orchestration.
func TestWorkforceEventParsesTeamOrchestration(t *testing.T) {
	output := `{
		"team_id":"team-a",
		"name":"Implementation team",
		"status":"completed",
		"agent_count":1,
		"summary":{"completed":1},
		"orchestration":{
			"status":"recovering",
			"current_activity":"recovering failed lanes",
			"merged_branches":["tastecode/agent-a"],
			"verification":{"status":"passed"}
		},
		"agents":[{"agent_id":"agent-a","status":"completed"}]
	}`
	event, ok := WorkforceEventFromToolResult("team_get", output)
	if !ok {
		t.Fatal("expected workforce event")
	}
	if len(event.Teams) != 1 {
		t.Fatalf("expected one team, got %+v", event.Teams)
	}
	team := event.Teams[0]
	if team.Status != "running" {
		t.Fatalf("team status = %q, want running while orchestration is active", team.Status)
	}
	if team.Orchestration.Status != "recovering" || team.Orchestration.CurrentActivity != "recovering failed lanes" {
		t.Fatalf("unexpected orchestration: %+v", team.Orchestration)
	}
	line := formatLiveWorkforceTeamLine(team, 120)
	if !strings.Contains(line, "coord: recovering failed lanes") {
		t.Fatalf("team line missing orchestration detail: %q", line)
	}
}
