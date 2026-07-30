// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Team status result-detail and conversation-size contract tests.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// TestTeamGetDefaultsOmitBulkyAgentFields verifies team_get is safe for context by default.
func TestTeamGetDefaultsOmitBulkyAgentFields(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()

	agentID := "agent-bulky-default"
	path, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	largeDetail := strings.Repeat("large result detail ", 2000)
	manifest := tools.AgentOutput{
		AgentID:      agentID,
		Name:         agentID,
		Status:       "completed",
		OutputFile:   path + ".md",
		ManifestFile: path,
		LaneEvents: []tools.LaneEvent{
			{Name: "started", At: "2026-01-01T00:00:00Z"},
			{Name: "finished", At: "2026-01-01T00:00:01Z", Data: map[string]interface{}{"detail": largeDetail}},
		},
		DerivedState: "completed",
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	team := defaultTeamRegistry.Create("bulky", []string{"task-a"}, []string{agentID})
	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if len(got.Agents) != 1 {
		t.Fatalf("agents = %d, want 1; output=%s", len(got.Agents), raw)
	}
	agent := got.Agents[0]
	if agent.ResultDetail != "" {
		t.Fatalf("default team_get must omit result_detail, got %d chars", len(agent.ResultDetail))
	}
	if len(agent.FullConversation) != 0 {
		t.Fatalf("default team_get must omit full_conversation, got %d lines", len(agent.FullConversation))
	}
	if agent.ResultSummary == "" || len(agent.ResultSummary) > 260 {
		t.Fatalf("result_summary should be compact, got %d chars: %q", len(agent.ResultSummary), agent.ResultSummary)
	}
	if strings.Contains(raw, largeDetail[:1000]) {
		t.Fatalf("default team_get leaked large detail into output")
	}
}

// TestTeamGetFullFieldsAreOptInAndCapped verifies bulky fields require explicit opt-in and caps.
func TestTeamGetFullFieldsAreOptInAndCapped(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()

	agentID := "agent-bulky-optin"
	path, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	largeDetail := strings.Repeat("detail-token ", 500)
	laneEvents := make([]tools.LaneEvent, 0, 5)
	for i := 0; i < 5; i++ {
		laneEvents = append(laneEvents, tools.LaneEvent{Name: fmt.Sprintf("event-%d", i), At: "2026-01-01T00:00:00Z"})
	}
	laneEvents = append(laneEvents, tools.LaneEvent{Name: "finished", At: "2026-01-01T00:00:01Z", Data: map[string]interface{}{"detail": largeDetail}})
	manifest := tools.AgentOutput{
		AgentID:      agentID,
		Name:         agentID,
		Status:       "completed",
		OutputFile:   path + ".md",
		ManifestFile: path,
		LaneEvents:   laneEvents,
		DerivedState: "completed",
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	liveConversation := make([]teamAgentConversationLine, 0, 5)
	for i := 0; i < 5; i++ {
		liveConversation = append(liveConversation, teamAgentConversationLine{Role: "assistant", Text: fmt.Sprintf("line-%d %s", i, strings.Repeat("x", 20))})
	}
	convData, err := json.Marshal(liveConversation)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), agentID+".conversation.json"), convData, 0o644); err != nil {
		t.Fatal(err)
	}

	team := defaultTeamRegistry.Create("bulky optin", []string{"task-a"}, []string{agentID})
	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q,"include_result_detail":true,"include_full_conversation":true,"max_result_detail_chars":120,"max_full_conversation_lines":2,"max_lane_events":3}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	agent := got.Agents[0]
	if agent.ResultDetail == "" || len(agent.ResultDetail) > 140 || !strings.Contains(agent.ResultDetail, "[truncated]") {
		t.Fatalf("result_detail should be opt-in and capped, len=%d detail=%q", len(agent.ResultDetail), agent.ResultDetail)
	}
	if len(agent.FullConversation) != 2 || !strings.Contains(agent.FullConversation[0].Text, "line-3") || !strings.Contains(agent.FullConversation[1].Text, "line-4") {
		t.Fatalf("full_conversation should keep last 2 lines, got %+v", agent.FullConversation)
	}
	if len(agent.LaneEvents) != 3 || agent.LaneEvents[0].Name != "event-3" || agent.LaneEvents[2].Name != "finished" {
		t.Fatalf("lane_events should keep last 3 entries, got %+v", agent.LaneEvents)
	}
}

// TestTeamGetSynthesizesCompletedAgentConversationWhenSidecarsMissing verifies
// completed agent details remain visible in workforce/chat history snapshots when
// session and live-conversation sidecars are unavailable.
func TestTeamGetSynthesizesCompletedAgentConversationWhenSidecarsMissing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()

	agentID := "agent-completed-sidecarless"
	path, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	result := "Implemented the requested background fix and verified the result."
	responsibility := "implementation"
	manifest := tools.AgentOutput{
		AgentID:        agentID,
		Name:           "implementation lane",
		Description:    "Fix the completed history replay issue",
		Responsibility: &responsibility,
		Status:         "completed",
		OutputFile:     path + ".md",
		ManifestFile:   path,
		LaneEvents: []tools.LaneEvent{
			{Name: "finished", At: "2026-01-01T00:00:01Z", Data: map[string]interface{}{"detail": result}},
		},
		DerivedState: "completed",
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	team := defaultTeamRegistry.Create("completed sidecarless", []string{"task-a"}, []string{agentID})
	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q,"include_full_conversation":true}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if len(got.Agents) != 1 {
		t.Fatalf("agents = %d, want 1; output=%s", len(got.Agents), raw)
	}
	agent := got.Agents[0]
	if len(agent.Conversation) != 2 {
		t.Fatalf("conversation should include synthesized prompt+result, got %+v", agent.Conversation)
	}
	if agent.Conversation[0].Role != "user" || agent.Conversation[0].Text != manifest.Description {
		t.Fatalf("conversation[0] = %+v, want delegated task prompt", agent.Conversation[0])
	}
	if agent.Conversation[1].Role != "assistant" || agent.Conversation[1].Text != result {
		t.Fatalf("conversation[1] = %+v, want result", agent.Conversation[1])
	}
	if len(agent.FullConversation) != 2 || agent.FullConversation[1].Text != result {
		t.Fatalf("full_conversation should also synthesize durable result, got %+v", agent.FullConversation)
	}
	if agent.ResultSummary != result {
		t.Fatalf("result_summary = %q, want %q", agent.ResultSummary, result)
	}
}
