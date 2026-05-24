package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// writeAgentManifestForTeamTest implements the write agent manifest for team test operation.
func writeAgentManifestForTeamTest(t *testing.T, agentID, status string, errMsg *string) {
	t.Helper()
	path, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	manifest := tools.AgentOutput{
		AgentID:         agentID,
		Name:            agentID,
		Status:          status,
		OutputFile:      path + ".md",
		ManifestFile:    path,
		CurrentActivity: "testing " + status,
		DerivedState:    status,
		Error:           errMsg,
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}

// writeTeamProviderSettings implements the write team provider settings operation.
func writeTeamProviderSettings(t *testing.T, workspaceDir, provider string) {
	t.Helper()
	settingsDir := filepath.Join(workspaceDir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := fmt.Sprintf(`{"defaultProvider":%q,"model":"configured-model-should-not-inherit"}`, provider)
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
}

// resetTeamCreateTestRegistries implements the reset team create test registries operation.
func resetTeamCreateTestRegistries(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
}

// TestTeamGetAggregatesCompletedAgentManifests verifies the behavior covered by team get
// aggregates completed agent manifests.
func TestTeamGetAggregatesCompletedAgentManifests(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	writeAgentManifestForTeamTest(t, "agent-a", "completed", nil)
	writeAgentManifestForTeamTest(t, "agent-b", "completed", nil)
	team := defaultTeamRegistry.Create("ship", []string{"task-a", "task-b"}, []string{"agent-a", "agent-b"})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if got.Status != "completed" || got.Summary.Completed != 2 || got.Summary.Total != 2 {
		t.Fatalf("unexpected completed aggregate: %+v output=%s", got, raw)
	}
	if len(got.Agents) != 2 || got.Agents[0].CurrentActivity == "" {
		t.Fatalf("team_get should expose agent current activity: %+v output=%s", got.Agents, raw)
	}
	updated, ok := defaultTeamRegistry.Get(team.TeamID)
	if !ok || updated.Status != TeamCompleted {
		t.Fatalf("registry status should update to completed, got ok=%v team=%+v", ok, updated)
	}
}

// TestTeamRegistryPersistsTeamsAcrossRegistryInstances verifies the behavior covered by team
// registry persists teams across registry instances.
func TestTeamRegistryPersistsTeamsAcrossRegistryInstances(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	registry := NewTeamRegistry()
	team := registry.Create("durable team", []string{"task-a"}, []string{"agent-a"})
	if _, ok := registry.UpdateStatus(team.TeamID, TeamRunning); !ok {
		t.Fatalf("expected status update to succeed")
	}
	data, err := os.ReadFile(teamManifestPath(registry.storeDir, team.TeamID))
	if err != nil {
		t.Fatalf("read persisted team: %v", err)
	}
	if !strings.Contains(string(data), `"status": "running"`) {
		t.Fatalf("persisted team should use readable status strings: %s", string(data))
	}

	reloaded := NewTeamRegistry()
	got, ok := reloaded.Get(team.TeamID)
	if !ok {
		t.Fatalf("reloaded registry should include team %s", team.TeamID)
	}
	if got.Name != "durable team" || got.Status != TeamRunning || len(got.AgentIDs) != 1 || got.AgentIDs[0] != "agent-a" {
		t.Fatalf("unexpected reloaded team: %+v", got)
	}

	if _, err := reloaded.Delete(team.TeamID); err != nil {
		t.Fatalf("delete persisted team: %v", err)
	}
	afterDelete := NewTeamRegistry()
	if _, ok := afterDelete.Get(team.TeamID); ok {
		t.Fatalf("deleted team should not reload")
	}
}

// TestTeamRegistryPersistsOrchestrationState verifies the behavior covered by team registry
// persists orchestration state.
func TestTeamRegistryPersistsOrchestrationState(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	registry := NewTeamRegistry()
	team := registry.Create("coordinated team", []string{"task-a"}, []string{"agent-a"})
	if _, ok := registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationWaiting
		orchestration.CurrentActivity = "waiting for agents"
		orchestration.WorkspaceDir = "/tmp/workspace"
	}); !ok {
		t.Fatalf("expected orchestration update to succeed")
	}

	reloaded := NewTeamRegistry()
	got, ok := reloaded.Get(team.TeamID)
	if !ok {
		t.Fatalf("reloaded registry should include team %s", team.TeamID)
	}
	if got.Orchestration == nil || got.Orchestration.Status != TeamOrchestrationWaiting || got.Orchestration.CurrentActivity != "waiting for agents" {
		t.Fatalf("unexpected reloaded orchestration: %+v", got.Orchestration)
	}
}

// TestTeamGetKeepsStatusRunningWhileOrchestrationActive verifies the behavior covered by team
// get keeps status running while orchestration active.
func TestTeamGetKeepsStatusRunningWhileOrchestrationActive(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	writeAgentManifestForTeamTest(t, "agent-a", "completed", nil)
	team := defaultTeamRegistry.Create("coordinated team", []string{"task-a"}, []string{"agent-a"})
	defaultTeamRegistry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationMerging
		orchestration.CurrentActivity = "merging managed worktrees"
	})
	_, cancel := context.WithCancel(context.Background())
	seq := registerTeamOrchestratorCancel(team.TeamID, cancel)
	defer func() {
		cancel()
		unregisterTeamOrchestratorCancel(team.TeamID, seq)
	}()

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if got.Status != TeamRunning.String() {
		t.Fatalf("team_get status = %q, want running while orchestration is active; output=%s", got.Status, raw)
	}
	if got.Orchestration == nil || got.Orchestration.Status != TeamOrchestrationMerging.String() {
		t.Fatalf("team_get should expose orchestration snapshot: %+v output=%s", got.Orchestration, raw)
	}
}

// TestTeamGetDoesNotKeepStatusRunningForStaleActiveOrchestration verifies terminal agent
// lanes are not displayed as running forever when a persisted active orchestration record is
// stale because no orchestrator is registered in this process.
func TestTeamGetDoesNotKeepStatusRunningForStaleActiveOrchestration(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	writeAgentManifestForTeamTest(t, "agent-a", "completed", nil)
	team := defaultTeamRegistry.Create("stale coordination", []string{"task-a"}, []string{"agent-a"})
	defaultTeamRegistry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationMerging
		orchestration.CurrentActivity = "stale merge from previous process"
	})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if got.Status != TeamCompleted.String() {
		t.Fatalf("team_get status = %q, want completed when active orchestration is stale and agents are terminal; output=%s", got.Status, raw)
	}
	if got.Orchestration == nil || got.Orchestration.Status != TeamOrchestrationMerging.String() {
		t.Fatalf("team_get should preserve stale orchestration details for diagnosis: %+v output=%s", got.Orchestration, raw)
	}
	updated, ok := defaultTeamRegistry.Get(team.TeamID)
	if !ok || updated.Status != TeamCompleted {
		t.Fatalf("registry status should update to completed despite stale orchestration, got ok=%v team=%+v", ok, updated)
	}
}

// TestTeamGetKeepsCompletedStatusWhenCoordinationFailsAfterAgentsComplete verifies the
// behavior covered by team get keeps completed status when coordination fails after agents
// complete.
func TestTeamGetKeepsCompletedStatusWhenCoordinationFailsAfterAgentsComplete(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	writeAgentManifestForTeamTest(t, "agent-a", "completed", nil)
	writeAgentManifestForTeamTest(t, "agent-b", "completed", nil)
	team := defaultTeamRegistry.Create("coordination failed", []string{"task-a", "task-b"}, []string{"agent-a", "agent-b"})
	defaultTeamRegistry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationFailed
		orchestration.CurrentActivity = "coordination failed"
		orchestration.Error = "post-merge verification failed"
	})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if got.Status != TeamCompleted.String() {
		t.Fatalf("team_get status = %q, want completed when all agents completed but coordination failed; output=%s", got.Status, raw)
	}
	if got.Orchestration == nil || got.Orchestration.Status != TeamOrchestrationFailed.String() || got.Orchestration.Error == "" {
		t.Fatalf("team_get should keep failed coordination details: %+v output=%s", got.Orchestration, raw)
	}
}

// TestTeamDeleteCancelsRunningAgents verifies the behavior covered by team delete cancels
// running agents.
func TestTeamDeleteCancelsRunningAgents(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	started := make(chan string, 1)
	cancelled := make(chan string, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		started <- job.Manifest.AgentID
		<-job.Context.Done()
		cancelled <- job.Manifest.AgentID
		return job.Context.Err()
	})
	defer restore()

	raw, err := handleTeamCreateBuiltin(`{"name":"cancel team","tasks":[{"prompt":"wait for cancellation","isolate_workspace":false}]}`)
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var created struct {
		TeamID string `json:"team_id"`
	}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, raw)
	}
	var agentID string
	select {
	case agentID = <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for agent start")
	}

	deletedRaw, err := handleTeamDeleteBuiltin(fmt.Sprintf(`{"team_id":%q}`, created.TeamID))
	if err != nil {
		t.Fatalf("team_delete failed: %v", err)
	}
	var deleted struct {
		CancelledAgentCount int `json:"cancelled_agent_count"`
	}
	if err := json.Unmarshal([]byte(deletedRaw), &deleted); err != nil {
		t.Fatalf("team_delete output should decode: %v; output=%s", err, deletedRaw)
	}
	if deleted.CancelledAgentCount != 1 {
		t.Fatalf("cancelled_agent_count = %d, want 1; output=%s", deleted.CancelledAgentCount, deletedRaw)
	}
	select {
	case got := <-cancelled:
		if got != agentID {
			t.Fatalf("cancelled agent = %q, want %q", got, agentID)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for agent cancellation")
	}
}

// TestTeamCleanupDeletesAgentFilesWhenRequested verifies the behavior covered by team cleanup
// deletes agent files when requested.
func TestTeamCleanupDeletesAgentFilesWhenRequested(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	agentID := "agent-cleanup"
	writeAgentManifestForTeamTest(t, agentID, "completed", nil)
	manifestPath, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{
		manifestPath,
		manifestPath + ".md",
		filepath.Join(filepath.Dir(manifestPath), agentID+".session.jsonl"),
		filepath.Join(filepath.Dir(manifestPath), agentID+".conversation.json"),
	}
	for _, path := range paths[1:] {
		if err := os.WriteFile(path, []byte("cleanup me"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	team := defaultTeamRegistry.Create("cleanup", []string{"task-a"}, []string{agentID})

	raw, err := handleTeamCleanupBuiltin(fmt.Sprintf(`{"team_id":%q,"delete_agent_files":true}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_cleanup failed: %v", err)
	}
	if !strings.Contains(raw, `"agent_files_deleted":true`) {
		t.Fatalf("team_cleanup should report agent file deletion: %s", raw)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be deleted, stat err=%v", path, err)
		}
	}
	if _, ok := defaultTeamRegistry.Get(team.TeamID); !ok {
		t.Fatalf("team_cleanup should not delete the team record")
	}
}

// TestTeamGetIncludesAgentConversationPreview verifies the behavior covered by team get
// includes agent conversation preview.
func TestTeamGetIncludesAgentConversationPreview(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	agentID := "agent-chat"
	writeAgentManifestForTeamTest(t, agentID, "running", nil)
	manifestPath, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	agentSession := session.New().WithPersistencePath(filepath.Join(filepath.Dir(manifestPath), agentID+".session.jsonl"))
	if err := agentSession.PushUserText("please inspect the gateway files"); err != nil {
		t.Fatal(err)
	}
	if err := agentSession.PushMessage(types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "I am reading the gateway runtime and checking tests."}})); err != nil {
		t.Fatal(err)
	}
	if err := agentSession.SaveToPath(agentSession.PersistencePath()); err != nil {
		t.Fatal(err)
	}
	team := defaultTeamRegistry.Create("chat", []string{"task-a"}, []string{agentID})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if len(got.Agents) != 1 || len(got.Agents[0].Conversation) != 2 {
		t.Fatalf("team_get should include conversation preview: %+v output=%s", got.Agents, raw)
	}
	if got.Agents[0].Conversation[0].Role != "user" || !strings.Contains(got.Agents[0].Conversation[1].Text, "gateway runtime") {
		t.Fatalf("unexpected conversation preview: %+v", got.Agents[0].Conversation)
	}
}

// TestTeamGetIncludesLiveAgentConversationPreviewBeforeSessionSave verifies the behavior
// covered by team get includes live agent conversation preview before session save.
func TestTeamGetIncludesLiveAgentConversationPreviewBeforeSessionSave(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	agentID := "agent-live-chat"
	writeAgentManifestForTeamTest(t, agentID, "running", nil)
	manifestPath, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	preview := []teamAgentConversationLine{
		{Role: "user", Text: "inspect the team progress"},
		{Role: "assistant", Text: "I am checking the agent status files now."},
	}
	data, err := json.Marshal(preview)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(manifestPath), agentID+".conversation.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
	team := defaultTeamRegistry.Create("live chat", []string{"task-a"}, []string{agentID})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if len(got.Agents) != 1 || len(got.Agents[0].Conversation) != 2 {
		t.Fatalf("team_get should include live conversation preview: %+v output=%s", got.Agents, raw)
	}
	if got.Agents[0].Conversation[1].Role != "assistant" || !strings.Contains(got.Agents[0].Conversation[1].Text, "status files") {
		t.Fatalf("unexpected live conversation preview: %+v", got.Agents[0].Conversation)
	}
}

// TestTeamGetIncludesAgentResultSummary verifies the behavior covered by team get includes
// agent result summary.
func TestTeamGetIncludesAgentResultSummary(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	agentID := "agent-result"
	writeAgentManifestForTeamTest(t, agentID, "completed", nil)
	manifestPath, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := tools.LoadAgentManifestFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	manifest.LaneEvents = append(manifest.LaneEvents, tools.LaneEvent{
		Name: "finished",
		Data: map[string]interface{}{"detail": "Implemented the team report and ran targeted verification."},
	})
	if err := tools.SaveAgentManifest(manifest); err != nil {
		t.Fatal(err)
	}
	team := defaultTeamRegistry.Create("result", []string{"task-a"}, []string{agentID})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if len(got.Agents) != 1 || !strings.Contains(got.Agents[0].ResultSummary, "team report") {
		t.Fatalf("team_get should include agent result summary: %+v output=%s", got.Agents, raw)
	}
}

// TestTeamGetAggregatesFailedAndMissingAgentManifests verifies the behavior covered by team
// get aggregates failed and missing agent manifests.
func TestTeamGetAggregatesFailedAndMissingAgentManifests(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	failure := "tool failed"
	writeAgentManifestForTeamTest(t, "agent-failed", "failed", &failure)
	team := defaultTeamRegistry.Create("ship", []string{"task-a", "task-b"}, []string{"agent-failed", "agent-missing"})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if got.Status != "failed" || got.Summary.Failed != 1 || got.Summary.Unknown != 1 || len(got.Warnings) != 1 {
		t.Fatalf("unexpected failed aggregate: %+v output=%s", got, raw)
	}
}

// TestRuntimeAgentFailureImmediatelyMarksManifestFailed verifies the behavior covered by
// runtime agent failure immediately marks manifest failed.
func TestRuntimeAgentFailureImmediatelyMarksManifestFailed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	agentID := "agent-provider-failed"
	writeAgentManifestForTeamTest(t, agentID, "running", nil)
	manifestPath, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := tools.LoadAgentManifestFile(manifestPath)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	markRuntimeAgentFailed(manifest, fmt.Errorf("send stream message: stream error: API error: Post %q: dial tcp [::1]:1234: connect: connection refused", "http://localhost:1234/v1/responses"))
	team := defaultTeamRegistry.Create("provider failure", []string{"task-a"}, []string{agentID})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if got.Status != "failed" || got.Summary.Failed != 1 {
		t.Fatalf("team_get should reflect immediate agent failure: %+v output=%s", got, raw)
	}
	if len(got.Agents) != 1 || got.Agents[0].Status != "failed" || got.Agents[0].Error == nil {
		t.Fatalf("agent snapshot should expose failed status and error: %+v output=%s", got.Agents, raw)
	}
	if got.Agents[0].CurrentBlocker == nil || got.Agents[0].CurrentBlocker.Class != "network" {
		t.Fatalf("provider connection refused should classify as network blocker: %+v", got.Agents[0].CurrentBlocker)
	}
}

// TestRuntimeAgentFailureWritesConversationPreview verifies the behavior covered by runtime
// agent failure writes conversation preview.
func TestRuntimeAgentFailureWritesConversationPreview(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	agentID := "agent-failure-preview"
	writeAgentManifestForTeamTest(t, agentID, "running", nil)
	manifestPath, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := tools.LoadAgentManifestFile(manifestPath)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	job := &tools.AgentJob{
		Manifest: *manifest,
		Prompt:   "inspect the provider setup",
	}
	writeAgentFailureConversationPreview(job, fmt.Errorf("stream error: API error: connect: connection refused"))
	markRuntimeAgentFailed(&job.Manifest, fmt.Errorf("stream error: API error: connect: connection refused"))
	team := defaultTeamRegistry.Create("provider failure preview", []string{"task-a"}, []string{agentID})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if len(got.Agents) != 1 || len(got.Agents[0].Conversation) != 2 {
		t.Fatalf("team_get should include failure conversation preview: %+v output=%s", got.Agents, raw)
	}
	if got.Agents[0].Conversation[0].Role != "user" || !strings.Contains(got.Agents[0].Conversation[0].Text, "provider setup") {
		t.Fatalf("conversation should include user prompt: %+v", got.Agents[0].Conversation)
	}
	if got.Agents[0].Conversation[1].Role != "error" || !strings.Contains(got.Agents[0].Conversation[1].Text, "connection refused") {
		t.Fatalf("conversation should include provider failure: %+v", got.Agents[0].Conversation)
	}
}

// TestTeamGetKeepsRunningTeamRunningWhenManifestTemporarilyMissing verifies the behavior
// covered by team get keeps running team running when manifest temporarily missing.
func TestTeamGetKeepsRunningTeamRunningWhenManifestTemporarilyMissing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	writeAgentManifestForTeamTest(t, "agent-running", "running", nil)
	team := defaultTeamRegistry.Create("ship", []string{"task-a", "task-b"}, []string{"agent-running", "agent-not-yet-readable"})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if got.Status != "running" || got.Summary.Running != 1 || got.Summary.Unknown != 1 {
		t.Fatalf("running team should not fail for transient unknown lane: %+v output=%s", got, raw)
	}
}

// TestTeamListRecoversFailedRegistryWhenAgentsAreStillRunning verifies the behavior covered by
// team list recovers failed registry when agents are still running.
func TestTeamListRecoversFailedRegistryWhenAgentsAreStillRunning(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	writeAgentManifestForTeamTest(t, "agent-running-recover", "running", nil)
	team := defaultTeamRegistry.Create("ship", []string{"task-a", "task-b"}, []string{"agent-running-recover", "agent-not-yet-readable"})
	if _, ok := defaultTeamRegistry.UpdateStatus(team.TeamID, TeamFailed); !ok {
		t.Fatalf("expected team status update to succeed")
	}

	raw, err := handleTeamListBuiltin()
	if err != nil {
		t.Fatalf("team_list failed: %v", err)
	}
	var got struct {
		Teams []teamStatusSnapshot `json:"teams"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_list output should decode: %v; output=%s", err, raw)
	}
	if len(got.Teams) != 1 || got.Teams[0].Status != "running" {
		t.Fatalf("team_list should recover to running when agents are active: %+v output=%s", got.Teams, raw)
	}
	updated, ok := defaultTeamRegistry.Get(team.TeamID)
	if !ok || updated.Status != TeamRunning {
		t.Fatalf("registry status should recover to running, got ok=%v team=%+v", ok, updated)
	}
}

// TestTeamGetTreatsWorkingAgentStatusAsRunning verifies the behavior covered by team get
// treats working agent status as running.
func TestTeamGetTreatsWorkingAgentStatusAsRunning(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	writeAgentManifestForTeamTest(t, "agent-working", "working", nil)
	team := defaultTeamRegistry.Create("ship", []string{"task-a"}, []string{"agent-working"})

	raw, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var got teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, raw)
	}
	if got.Status != "running" || got.Summary.Running != 1 || got.Summary.Unknown != 0 {
		t.Fatalf("working agent should count as running: %+v output=%s", got, raw)
	}
}

// TestTeamListReturnsAggregatedTeamSnapshots verifies the behavior covered by team list
// returns aggregated team snapshots.
func TestTeamListReturnsAggregatedTeamSnapshots(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	writeAgentManifestForTeamTest(t, "agent-list-a", "completed", nil)
	writeAgentManifestForTeamTest(t, "agent-list-b", "running", nil)
	completed := defaultTeamRegistry.Create("done", []string{"task-a"}, []string{"agent-list-a"})
	running := defaultTeamRegistry.Create("active", []string{"task-b"}, []string{"agent-list-b"})

	raw, err := handleTeamListBuiltin()
	if err != nil {
		t.Fatalf("team_list failed: %v", err)
	}
	var got struct {
		Teams []teamStatusSnapshot `json:"teams"`
		Count int                  `json:"count"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_list output should decode: %v; output=%s", err, raw)
	}
	if got.Count != 2 || len(got.Teams) != 2 {
		t.Fatalf("team_list count = %d len=%d output=%s", got.Count, len(got.Teams), raw)
	}
	statuses := map[string]string{}
	for _, team := range got.Teams {
		statuses[team.TeamID] = team.Status
	}
	if statuses[completed.TeamID] != "completed" || statuses[running.TeamID] != "running" {
		t.Fatalf("unexpected team statuses: %+v output=%s", statuses, raw)
	}
}

// TestTeamCreateBlankLaneInheritsChatComposerDefaultProvider verifies the behavior covered by
// team create blank lane inherits chat composer default provider.
func TestTeamCreateBlankLaneInheritsChatComposerDefaultProvider(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	workspaceDir := t.TempDir()
	writeTeamProviderSettings(t, workspaceDir, "openai")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	exec := NewToolExecutorWithAskUserQuestionMCPApprovalAndAgentDefaults(workspaceDir, nil, nil, nil, AgentDefaultRoute{
		Provider: "anthropic",
		Model:    "claude-sonnet-4-20250514",
		BaseURL:  "https://chat.example.test/v1",
	})
	raw, err := exec.Execute(context.Background(), "team_create", fmt.Sprintf(`{
		"name":"chat composer provider team",
		"tasks":[{
			"name":"blank-lane",
			"prompt":"inspect chat composer provider inheritance",
			"workspace_dir":%q,
			"isolate_workspace":false
		}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if !strings.Contains(raw, `"provider":"anthropic"`) {
		t.Fatalf("team_create output should include chat composer provider anthropic: %s", raw)
	}
	if !strings.Contains(raw, `"model":"claude-sonnet-4-20250514"`) {
		t.Fatalf("team_create output should include chat composer model: %s", raw)
	}
	select {
	case manifest := <-seen:
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
		if manifest.Provider == nil || *manifest.Provider != "anthropic" {
			t.Fatalf("manifest provider = %v, want anthropic", manifest.Provider)
		}
		if manifest.Model == nil || *manifest.Model != "claude-sonnet-4-20250514" {
			t.Fatalf("manifest model = %v, want chat composer model", manifest.Model)
		}
		if manifest.BaseURL == nil || *manifest.BaseURL != "https://chat.example.test/v1" {
			t.Fatalf("manifest baseURL = %v, want chat composer base URL", manifest.BaseURL)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}

// TestTeamCreateBlankLaneInheritsWorkspaceDefaultProvider verifies the behavior covered by
// team create blank lane inherits workspace default provider.
func TestTeamCreateBlankLaneInheritsWorkspaceDefaultProvider(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	workspaceDir := t.TempDir()
	writeTeamProviderSettings(t, workspaceDir, "openai")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{
		"name":"default provider team",
		"tasks":[{
			"name":"blank-lane",
			"prompt":"inspect provider inheritance",
			"workspace_dir":%q,
			"isolate_workspace":false
		}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if !strings.Contains(raw, `"provider":"openai"`) {
		t.Fatalf("team_create output should include inherited provider openai: %s", raw)
	}
	select {
	case manifest := <-seen:
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
		if manifest.Provider == nil || *manifest.Provider != "openai" {
			t.Fatalf("manifest provider = %v, want openai", manifest.Provider)
		}
		if manifest.Model != nil && *manifest.Model == "configured-model-should-not-inherit" {
			t.Fatalf("provider inheritance must not copy configured default model, got %q", *manifest.Model)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}

// TestTeamCreateBlankLaneInheritsGlobalCodexDefaultProvider verifies the behavior covered by
// team create blank lane inherits global codex default provider.
func TestTeamCreateBlankLaneInheritsGlobalCodexDefaultProvider(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	workspaceDir := t.TempDir()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	settingsDir := filepath.Join(home, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(`{"defaultProvider":"codex","model":"gpt-5.5","auth":"oauth","oauthProvider":"codex","openAIAPI":"responses"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{
		"name":"global codex provider team",
		"tasks":[{
			"name":"blank-lane",
			"prompt":"inspect global codex provider inheritance",
			"workspace_dir":%q,
			"isolate_workspace":false
		}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if !strings.Contains(raw, `"provider":"codex"`) {
		t.Fatalf("team_create output should include inherited provider codex: %s", raw)
	}
	select {
	case manifest := <-seen:
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
		if manifest.Provider == nil || *manifest.Provider != "codex" {
			t.Fatalf("manifest provider = %v, want codex", manifest.Provider)
		}
		if manifest.Auth == nil || *manifest.Auth != "oauth" {
			t.Fatalf("manifest auth = %v, want oauth", manifest.Auth)
		}
		if manifest.OAuthProvider == nil || *manifest.OAuthProvider != "codex" {
			t.Fatalf("manifest oauthProvider = %v, want codex", manifest.OAuthProvider)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}

// TestTeamCreateExplicitLaneProviderWinsOverWorkspaceDefault verifies the behavior covered by
// team create explicit lane provider wins over workspace default.
func TestTeamCreateExplicitLaneProviderWinsOverWorkspaceDefault(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	workspaceDir := t.TempDir()
	writeTeamProviderSettings(t, workspaceDir, "openai")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{
		"name":"explicit provider team",
		"tasks":[{
			"name":"explicit-lane",
			"prompt":"inspect explicit provider precedence",
			"workspace_dir":%q,
			"provider":"anthropic",
			"isolate_workspace":false
		}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if !strings.Contains(raw, `"provider":"anthropic"`) {
		t.Fatalf("team_create output should preserve explicit provider anthropic: %s", raw)
	}
	select {
	case manifest := <-seen:
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
		if manifest.Provider == nil || *manifest.Provider != "anthropic" {
			t.Fatalf("manifest provider = %v, want anthropic", manifest.Provider)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}

// TestTeamCreateWithoutWorkspaceDefaultProviderKeepsBlankProvider verifies the behavior
// covered by team create without workspace default provider keeps blank provider.
func TestTeamCreateWithoutWorkspaceDefaultProviderKeepsBlankProvider(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	workspaceDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspaceDir, ".tastecode"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspaceDir, ".tastecode", "settings.json"), []byte(`{"model":"configured-default-model"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		job.Result = "done"
		return nil
	})
	defer restore()

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{
		"name":"blank provider team",
		"tasks":[{
			"name":"blank-lane",
			"prompt":"inspect no default provider behavior",
			"workspace_dir":%q,
			"isolate_workspace":false
		}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if strings.Contains(raw, `Using explicit provider/model override`) {
		t.Fatalf("team_create should not treat a blank lane as an inherited explicit provider when no defaultProvider exists: %s", raw)
	}
	select {
	case manifest := <-seen:
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
		if manifest.SelectedBy == nil || *manifest.SelectedBy != "default" {
			t.Fatalf("manifest selected_by = %v, want default routing without inherited explicit provider", manifest.SelectedBy)
		}
		if manifest.SelectionReason != nil && strings.Contains(*manifest.SelectionReason, "explicit provider/model override") {
			t.Fatalf("manifest should not use explicit provider override when no defaultProvider exists: %q", *manifest.SelectionReason)
		}
		if manifest.Model == nil || *manifest.Model != "configured-default-model" {
			t.Fatalf("manifest model = %v, want configured default model from normal routing", manifest.Model)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}

// TestTeamCreateHonorsIsolationWhenWorkspaceDirProvided verifies the behavior covered by team
// create honors isolation when workspace dir provided.
func TestTeamCreateHonorsIsolationWhenWorkspaceDirProvided(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, _ *tools.AgentJob) error { return nil })
	defer restore()

	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(output))
		}
	}
	runGit("init")
	runGit("config", "user.email", "team-isolation@example.com")
	runGit("config", "user.name", "Team Isolation")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("root\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "initial")

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{"name":"isolated","tasks":[{"prompt":"inspect workspace","description":"isolated lane","workspace_dir":%q,"isolate_workspace":true}]}`, repo))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var got struct {
		Agents []struct {
			WorkspaceDir     string `json:"workspace_dir"`
			WorkspaceMode    string `json:"workspace_mode"`
			WorkspaceRepo    string `json:"workspace_repo"`
			WorkspaceManaged bool   `json:"workspace_managed"`
			ManifestFile     string `json:"manifest_file"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, raw)
	}
	if len(got.Agents) != 1 {
		t.Fatalf("expected one launched agent, got %+v output=%s", got.Agents, raw)
	}
	agent := got.Agents[0]
	if agent.WorkspaceMode != "git_worktree" || !agent.WorkspaceManaged {
		t.Fatalf("team agent should use managed worktree, got %+v output=%s", agent, raw)
	}
	if agent.WorkspaceRepo != repo {
		t.Fatalf("workspace repo = %q, want %q", agent.WorkspaceRepo, repo)
	}
	if agent.WorkspaceDir == "" || agent.WorkspaceDir == repo {
		t.Fatalf("workspace dir should be distinct managed worktree, got %+v", agent)
	}
	waitForRuntimeAgentManifestStatus(t, agent.ManifestFile, "completed")
}

// TestTeamDeleteCleansManagedAgentWorktrees verifies the behavior covered by team delete
// cleans managed agent worktrees.
func TestTeamDeleteCleansManagedAgentWorktrees(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()

	repo := t.TempDir()
	runGit := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(output))
		}
		return string(output)
	}
	runGit(repo, "init")
	runGit(repo, "config", "user.email", "team-cleanup@example.com")
	runGit(repo, "config", "user.name", "Team Cleanup")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("root\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runGit(repo, "add", "README.md")
	runGit(repo, "commit", "-m", "initial")

	agentID := "agent-cleanup"
	branch := "tastecode/" + agentID
	worktreeDir := filepath.Join(t.TempDir(), "worktree")
	runGit(repo, "worktree", "add", "-b", branch, worktreeDir, "HEAD")
	manifestPath, err := tools.AgentManifestPath(agentID)
	if err != nil {
		t.Fatal(err)
	}
	manifest := tools.AgentOutput{
		AgentID:          agentID,
		Status:           "running",
		ManifestFile:     manifestPath,
		WorkspaceDir:     worktreeDir,
		WorkspaceMode:    "git_worktree",
		WorkspaceRepo:    repo,
		WorkspaceBranch:  branch,
		WorkspaceManaged: true,
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, data, 0644); err != nil {
		t.Fatal(err)
	}
	team := defaultTeamRegistry.Create("cleanup", []string{"task-cleanup"}, []string{agentID})

	raw, err := handleTeamDeleteBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_delete failed: %v", err)
	}
	if strings.Contains(raw, "failed") {
		t.Fatalf("team_delete should not report cleanup failure: %s", raw)
	}
	if _, err := os.Stat(worktreeDir); !os.IsNotExist(err) {
		t.Fatalf("managed worktree should be removed, stat err=%v", err)
	}
	branches := runGit(repo, "branch", "--list", branch)
	if strings.TrimSpace(branches) != "" {
		t.Fatalf("managed branch should be deleted, got %q", branches)
	}
}

// TestTeamCreateBuildsAgentsFromPlanningRoadmap verifies the behavior covered by team create
// builds agents from planning roadmap.
func TestTeamCreateBuildsAgentsFromPlanningRoadmap(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, _ *tools.AgentJob) error { return nil })
	defer restore()

	workspace := t.TempDir()
	planningDir := filepath.Join(workspace, ".planning")
	if err := os.MkdirAll(planningDir, 0755); err != nil {
		t.Fatal(err)
	}
	roadmap := `# Roadmap

## Phase 1: First task

- Implement the first workflow.
- Verify it works.

## Phase 2: Second task

- Harden the behavior.
`
	if err := os.WriteFile(filepath.Join(planningDir, "ROADMAP.md"), []byte(roadmap), 0644); err != nil {
		t.Fatal(err)
	}

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{"name":"planning","cwd":%q,"tasks":[]}`, workspace))
	if err != nil {
		t.Fatalf("team_create planning failed: %v", err)
	}
	var got struct {
		TaskCount int `json:"task_count"`
		Agents    []struct {
			Name         string  `json:"name"`
			WorkspaceDir string  `json:"workspace_dir"`
			Description  *string `json:"description"`
			ManifestFile string  `json:"manifest_file"`
		} `json:"agents"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, raw)
	}
	if got.TaskCount != 2 || len(got.Agents) != 2 {
		t.Fatalf("expected two planning agents, got %+v output=%s", got, raw)
	}
	if got.Agents[0].WorkspaceDir != workspace || !strings.Contains(got.Agents[0].Name, "phase-1") {
		t.Fatalf("planning agent should use workspace and phase name: %+v output=%s", got.Agents[0], raw)
	}
	for _, agent := range got.Agents {
		waitForRuntimeAgentManifestStatus(t, agent.ManifestFile, "completed")
	}
}

// TestTeamCreatePlanningPhaseFilter verifies the behavior covered by team create planning
// phase filter.
func TestTeamCreatePlanningPhaseFilter(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, _ *tools.AgentJob) error { return nil })
	defer restore()

	workspace := t.TempDir()
	planningDir := filepath.Join(workspace, ".planning")
	if err := os.MkdirAll(planningDir, 0755); err != nil {
		t.Fatal(err)
	}
	roadmap := "# Roadmap\n\n## Phase 1: Baseline\n\n- Map the code.\n\n## Phase 2: Implementation\n\n- Build the workflow.\n"
	if err := os.WriteFile(filepath.Join(planningDir, "ROADMAP.md"), []byte(roadmap), 0644); err != nil {
		t.Fatal(err)
	}

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{"cwd":%q,"phase":"2"}`, workspace))
	if err != nil {
		t.Fatalf("team_create planning phase failed: %v", err)
	}
	var got struct {
		TaskCount int `json:"task_count"`
		Agents    []struct {
			Name         string `json:"name"`
			ManifestFile string `json:"manifest_file"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, raw)
	}
	if got.TaskCount != 1 || len(got.Agents) != 1 || !strings.Contains(got.Agents[0].Name, "phase-2") {
		t.Fatalf("expected only phase 2 agent, got %+v output=%s", got, raw)
	}
	waitForRuntimeAgentManifestStatus(t, got.Agents[0].ManifestFile, "completed")
}
