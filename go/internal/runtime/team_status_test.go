package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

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
