// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/knowledgegraph"
	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// TestParseRoadmapPhasesFiltersCompletedAndSorts verifies the behavior covered by parse
// roadmap phases filters completed and sorts.
func TestParseRoadmapPhasesFiltersCompletedAndSorts(t *testing.T) {
	phases := parseRoadmapPhases(`# Roadmap

| Phase | Name | Status |
| --- | --- | --- |
| 2 | Runtime automation | In progress |
| 1 | Old setup | Complete |

## Phase 3: MCP lifecycle
### 4. Slash command depth ✅
`)
	filtered := filterAutomationPhases(phases, "2", "3", "")
	if len(filtered) != 2 {
		t.Fatalf("filtered phases = %d, want 2: %+v", len(filtered), filtered)
	}
	if filtered[0].Number != "2" || filtered[1].Number != "3" {
		t.Fatalf("unexpected phase ordering/filtering: %+v", filtered)
	}
}

// TestAutomationStartDiscoversRoadmapAndPersistsState verifies the behavior covered by
// automation start discovers roadmap and persists state.
func TestAutomationStartDiscoversRoadmapAndPersistsState(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	defaultWorkerRegistry = NewWorkerRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	planning := filepath.Join(tmp, ".planning")
	if err := os.MkdirAll(planning, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(planning, "ROADMAP.md"), []byte(`| Phase | Name | Status |
| --- | --- | --- |
| 1 | Historical setup | Complete |
| 2 | Automation mode | Not started |
| 3 | MCP lifecycle | Todo |
`), 0o644); err != nil {
		t.Fatal(err)
	}

	raw, err := handleAutomationBuiltin(`{"action":"start","cwd":"` + tmp + `","only_phase":"2","provider":"openai","model":"gpt-test"}`)
	if err != nil {
		t.Fatalf("start automation: %v", err)
	}
	var got struct {
		Mode      string                `json:"mode"`
		Action    string                `json:"action"`
		RunID     string                `json:"run_id"`
		Status    string                `json:"status"`
		TeamID    string                `json:"team_id"`
		StatePath string                `json:"state_path"`
		Current   automationPhase       `json:"current_phase"`
		Phases    []automationPhase     `json:"phases"`
		Profile   automationTaskProfile `json:"profile"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode automation output: %v; %s", err, raw)
	}
	if got.Mode != "automation" || got.Action != "start" || got.RunID == "" || got.TeamID == "" {
		t.Fatalf("unexpected automation envelope: %+v", got)
	}
	if got.Current.Number != "2" || !strings.Contains(got.Current.Name, "Automation") {
		t.Fatalf("current phase mismatch: %+v", got.Current)
	}
	if len(got.Phases) != 1 {
		t.Fatalf("expected only filtered phase, got %+v", got.Phases)
	}
	if got.Profile.Kind != "implementation" || got.Profile.LaneCount == 0 {
		t.Fatalf("expected automation profile in result, got %+v", got.Profile)
	}
	if _, err := os.Stat(got.StatePath); err != nil {
		t.Fatalf("state file not written: %v", err)
	}
}

// TestAutomationProfilesComplexIntegrationWithWorkersAndSpecializedLanes verifies the behavior
// covered by automation profiles complex integration with workers and specialized lanes.
func TestAutomationProfilesComplexIntegrationWithWorkersAndSpecializedLanes(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	defaultWorkerRegistry = NewWorkerRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	planning := filepath.Join(tmp, ".planning")
	if err := os.MkdirAll(planning, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(planning, "ROADMAP.md"), []byte(`| Phase | Name | Status |
| --- | --- | --- |
| 3 | Production integration hardening for provider streaming persistence config and recovery | Todo |
`), 0o644); err != nil {
		t.Fatal(err)
	}

	raw, err := handleAutomationBuiltin(`{"action":"start","cwd":"` + tmp + `","objective":"Implement multi-provider streaming persistence config recovery and production hardening"}`)
	if err != nil {
		t.Fatalf("start automation: %v", err)
	}
	var got struct {
		Profile   automationTaskProfile `json:"profile"`
		WorkerIDs []string              `json:"worker_ids"`
		Team      struct {
			Agents []struct {
				Name         string `json:"name"`
				ManifestFile string `json:"manifest_file"`
			} `json:"agents"`
		} `json:"team"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode automation output: %v; %s", err, raw)
	}
	if got.Profile.Kind != "integration_hardening" || got.Profile.Complexity != "very_high" {
		t.Fatalf("unexpected profile: %+v raw=%s", got.Profile, raw)
	}
	if got.Profile.LaneCount < 4 || got.Profile.WorkerCount == 0 || len(got.WorkerIDs) != got.Profile.WorkerCount {
		t.Fatalf("expected complex profile to create workers and multiple lanes: %+v workers=%v", got.Profile, got.WorkerIDs)
	}
	names := []string{}
	for _, agent := range got.Team.Agents {
		names = append(names, agent.Name)
		if agent.ManifestFile != "" {
			waitForRuntimeAgentManifestStatus(t, agent.ManifestFile, "completed")
		}
	}
	joined := strings.Join(names, ",")
	if !strings.Contains(joined, "system-engineer") || !strings.Contains(joined, "qa") {
		t.Fatalf("expected specialized integration lanes, got %v raw=%s", names, raw)
	}
}

// TestAutomationProfilesVerificationPhase verifies the behavior covered by automation profiles
// verification phase.
func TestAutomationProfilesVerificationPhase(t *testing.T) {
	state := automationState{
		Objective: "Ship production feature",
		Current:   &automationPhase{Number: "4", Name: "Verification and release readiness", Status: "Todo"},
		Phases: []automationPhase{
			{Number: "1", Name: "Baseline"},
			{Number: "2", Name: "Implementation"},
			{Number: "3", Name: "Hardening"},
			{Number: "4", Name: "Verification and release readiness"},
		},
	}
	profile := profileAutomationPhase("Run QA review tests docs and release verification", state, automationInput{})
	if profile.Kind != "verification_release" || profile.LaneCount < 3 {
		t.Fatalf("unexpected verification profile: %+v", profile)
	}
	lanes := automationProfileLanes("Run QA review tests docs and release verification", state, profile, automationInput{})
	if len(lanes) != profile.LaneCount || lanes[0].Name != "qa" || lanes[1].Name != "reviewer" {
		t.Fatalf("unexpected verification lanes: %+v profile=%+v", lanes, profile)
	}
	if lanes[0].Responsibility != "qa" || lanes[1].Responsibility != "review" || lanes[0].Complexity != profile.Complexity {
		t.Fatalf("verification lanes should carry route metadata: %+v profile=%+v", lanes, profile)
	}
}

// TestAutomationProfileIncludesKnowledgeGraphAndLaneGuidance verifies the behavior covered by
// automation profile includes knowledge graph and lane guidance.
func TestAutomationProfileIncludesKnowledgeGraphAndLaneGuidance(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(`package main

// Run runs run.
func Run() {}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := knowledgegraph.Build(tmp); err != nil {
		t.Fatalf("build graph: %v", err)
	}
	state := automationState{
		CWD:     tmp,
		Current: &automationPhase{Number: "2", Name: "Implement graph review guidance", Status: "Todo"},
	}
	profile := profileAutomationPhase("Run QA review for graph-guided feature", state, automationInput{})
	profile.Graph = automationGraphProfileForCWD(tmp)
	if profile.Graph == nil || !profile.Graph.Exists || profile.Graph.NodeCount == 0 {
		t.Fatalf("expected graph profile, got %+v", profile.Graph)
	}
	prompt := automationLanePrompt("Complete phase", state, profile, autonomousLaneIn{
		Name:        "reviewer",
		Description: "Review changes",
	})
	for _, want := range []string{"Knowledge graph: fresh", "knowledge_graph_status", "knowledge_graph_update", "knowledge_graph_architecture", "knowledge_graph_review_context", "QA/reviewer", "plan items to evidence", "unverified critical requirements"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("automation lane prompt missing %q:\n%s", want, prompt)
		}
	}
}

// TestAutomationStartBootstrapsNewProjectPlanning verifies the behavior covered by automation
// start bootstraps new project planning.
func TestAutomationStartBootstrapsNewProjectPlanning(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	defaultWorkerRegistry = NewWorkerRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleAutomationBuiltin(`{"action":"start","cwd":"` + tmp + `"}`)
	if err != nil {
		t.Fatalf("start automation bootstrap: %v", err)
	}
	var got struct {
		Status   string            `json:"status"`
		Current  automationPhase   `json:"current_phase"`
		Phases   []automationPhase `json:"phases"`
		Warnings []string          `json:"warnings"`
		Team     struct {
			Agents []struct {
				ManifestFile string `json:"manifest_file"`
			} `json:"agents"`
		} `json:"team"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode automation output: %v; %s", err, raw)
	}
	if got.Current.Number != "1" || !strings.Contains(got.Current.Name, "Project baseline") {
		t.Fatalf("current phase mismatch after bootstrap: %+v", got.Current)
	}
	if len(got.Phases) != 4 {
		t.Fatalf("bootstrapped phase count = %d, want 4: %+v", len(got.Phases), got.Phases)
	}
	if len(got.Warnings) == 0 || !strings.Contains(got.Warnings[0], "bootstrapped") {
		t.Fatalf("expected bootstrap warning, got %+v", got.Warnings)
	}
	for _, agent := range got.Team.Agents {
		if agent.ManifestFile != "" {
			waitForRuntimeAgentManifestStatus(t, agent.ManifestFile, "completed")
		}
	}
	for _, name := range []string{"PROJECT.md", "REQUIREMENTS.md", "ROADMAP.md", "STATE.md"} {
		if _, err := os.Stat(filepath.Join(tmp, ".planning", name)); err != nil {
			t.Fatalf("expected bootstrapped %s: %v", name, err)
		}
	}
}

// TestAutomationStatusLoadsLatestRun verifies the behavior covered by automation status loads
// latest run.
func TestAutomationStatusLoadsLatestRun(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	defaultWorkerRegistry = NewWorkerRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleAutomationBuiltin(`{"action":"start","cwd":"` + tmp + `","objective":"single objective"}`)
	if err != nil {
		t.Fatalf("start automation: %v", err)
	}
	var started struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(raw), &started); err != nil {
		t.Fatal(err)
	}
	statusRaw, err := handleAutomationBuiltin(`{"action":"status","cwd":"` + tmp + `"}`)
	if err != nil {
		t.Fatalf("status automation: %v", err)
	}
	if !strings.Contains(statusRaw, started.RunID) || !strings.Contains(statusRaw, `"action":"status"`) {
		t.Fatalf("unexpected status output: %s", statusRaw)
	}
}
