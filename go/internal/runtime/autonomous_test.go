// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// TestAutonomousStartCreatesDefaultCoworkTeam verifies the behavior covered by autonomous
// start creates default cowork team.
func TestAutonomousStartCreatesDefaultCoworkTeam(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	restoreOrchestrator := InstallTeamOrchestratorForTest(runTeamOrchestrator)
	defer restoreOrchestrator()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleAutonomousBuiltin(`{"objective":"finish phase 3 migration"}`)
	if err != nil {
		t.Fatalf("handleAutonomousBuiltin: %v", err)
	}
	var got struct {
		Mode      string `json:"mode"`
		Action    string `json:"action"`
		Objective string `json:"objective"`
		TeamID    string `json:"team_id"`
		Status    string `json:"status"`
		Lanes     []struct {
			ManifestFile string `json:"manifest_file"`
		} `json:"lanes"`
		Team map[string]interface{} `json:"team"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode autonomous output: %v; %s", err, raw)
	}
	if got.Mode != "autonomous" || got.Action != "start" || got.TeamID == "" {
		t.Fatalf("unexpected autonomous envelope: %+v", got)
	}
	if got.Objective != "finish phase 3 migration" {
		t.Fatalf("objective mismatch: %+v", got)
	}
	if got.Status != "running" {
		t.Fatalf("status = %q, want running; raw=%s", got.Status, raw)
	}
	wantLanes := DetectParallelism().AgentLaneParallelism
	if wantLanes < 3 {
		wantLanes = 3
	}
	if wantLanes > 5 {
		wantLanes = 5
	}
	team := waitForTeamWorkflowLaunchProgress(defaultTeamRegistry, got.TeamID, wantLanes, 5*time.Second)
	if len(team.AgentIDs) != wantLanes {
		t.Fatalf("expected %d default cowork lanes, got %d: %s", wantLanes, len(team.AgentIDs), raw)
	}
	if len(defaultTaskRegistry.List(nil)) != wantLanes {
		t.Fatalf("expected %d task registry entries", wantLanes)
	}
	if registered, ok := defaultTeamRegistry.Get(got.TeamID); !ok || len(registered.AgentIDs) != wantLanes {
		t.Fatalf("team registry missing agent lanes: ok=%v team=%+v", ok, registered)
	}
	for _, agentID := range team.AgentIDs {
		manifest, err := tools.LoadAgentManifest(agentID)
		if err != nil {
			t.Fatalf("load agent manifest %s: %v", agentID, err)
		}
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
	}
	waitForRuntimeTeamOrchestrationTerminal(t, got.TeamID)
}

// TestAutonomousCustomLanesAndStatus verifies the behavior covered by autonomous custom lanes
// and status.
func TestAutonomousCustomLanesAndStatus(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	restoreOrchestrator := InstallTeamOrchestratorForTest(runTeamOrchestrator)
	defer restoreOrchestrator()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleAutonomousBuiltin(`{
		"objective":"ship feature",
		"lanes":[
			{"name":"scan","description":"inspect scope","subagent_type":"Explore"},
			{"name":"patch","prompt":"make code change","subagent_type":"general-purpose"}
		]
	}`)
	if err != nil {
		t.Fatalf("start autonomous: %v", err)
	}
	var started struct {
		TeamID string `json:"team_id"`
		Lanes  []struct {
			ManifestFile string `json:"manifest_file"`
		} `json:"lanes"`
	}
	if err := json.Unmarshal([]byte(raw), &started); err != nil {
		t.Fatal(err)
	}
	statusRaw, err := handleAutonomousBuiltin(`{"action":"status","team_id":"` + started.TeamID + `"}`)
	if err != nil {
		t.Fatalf("status autonomous: %v", err)
	}
	if !strings.Contains(statusRaw, `"action":"status"`) || !strings.Contains(statusRaw, started.TeamID) {
		t.Fatalf("unexpected status output: %s", statusRaw)
	}
	for _, lane := range started.Lanes {
		waitForRuntimeAgentManifestStatus(t, lane.ManifestFile, "completed")
	}
	waitForRuntimeTeamOrchestrationTerminal(t, started.TeamID)
}

// TestAutonomousLanePromptGuidesKnowledgeGraphUse verifies the behavior covered by autonomous
// lane prompt guides knowledge graph use.
func TestAutonomousLanePromptGuidesKnowledgeGraphUse(t *testing.T) {
	prompt := autonomousLanePrompt("ship feature", "review", "review final changes", "verification")
	for _, want := range []string{"knowledge_graph_status", "knowledge_graph_update", "knowledge_graph_architecture", "knowledge_graph_related_context", "knowledge_graph_review_context", "QA and review lanes", "concrete evidence", "unverified critical requirement"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("autonomous lane prompt missing %q:\n%s", want, prompt)
		}
	}
}

// TestAutonomousDefaultLanesCarryRoutingResponsibilities verifies the behavior covered by
// autonomous default lanes carry routing responsibilities.
func TestAutonomousDefaultLanesCarryRoutingResponsibilities(t *testing.T) {
	lanes := buildAutonomousLanes(autonomousInput{Objective: "ship feature", LaneCount: 5})
	if len(lanes) < 5 {
		t.Fatalf("expected default lanes, got %+v", lanes)
	}
	wants := map[string]string{
		"explore":   "research",
		"implement": "implement",
		"verify":    "qa",
		"docs":      "docs",
		"review":    "review",
	}
	for _, lane := range lanes {
		if wants[lane.Name] != lane.Responsibility {
			t.Fatalf("lane %s responsibility = %q, want %q; lanes=%+v", lane.Name, lane.Responsibility, wants[lane.Name], lanes)
		}
	}
}

// TestAutonomousLanesCarryProviderRouting verifies the behavior covered by autonomous lanes
// carry provider routing.
func TestAutonomousLanesCarryProviderRouting(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleAutonomousBuiltin(`{
		"objective":"ship mixed-provider team",
		"provider":"anthropic",
		"base_url":"http://unused.example",
		"lanes":[
			{
				"name":"openai-lane",
				"description":"use a different provider",
				"subagent_type":"general-purpose",
				"model":"gpt-test",
				"provider":"openai",
				"base_url":"http://localhost:8080/v1"
			}
		]
	}`)
	if err != nil {
		t.Fatalf("start autonomous: %v", err)
	}
	if !strings.Contains(raw, `"provider":"openai"`) || !strings.Contains(raw, `"base_url":"http://localhost:8080/v1"`) {
		t.Fatalf("autonomous output should expose lane provider routing: %s", raw)
	}
	select {
	case manifest := <-seen:
		if manifest.Provider == nil || *manifest.Provider != "openai" {
			t.Fatalf("provider = %v, want openai", manifest.Provider)
		}
		if manifest.BaseURL == nil || *manifest.BaseURL != "http://localhost:8080/v1" {
			t.Fatalf("base_url = %v, want http://localhost:8080/v1", manifest.BaseURL)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for autonomous lane launch")
	}
}
