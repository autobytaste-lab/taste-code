// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Team creation routing, provider inheritance, isolation, cleanup, and planning tests.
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
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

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
		Provider:      "deepseek",
		Model:         "deepseek-chat",
		BaseURL:       "https://api.deepseek.com",
		OpenAIAPI:     "chat_completions",
		Auth:          "api_key",
		OAuthProvider: "",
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
	if !strings.Contains(raw, `"provider":"deepseek"`) {
		t.Fatalf("team_create output should include chat composer provider deepseek: %s", raw)
	}
	if !strings.Contains(raw, `"model":"deepseek-chat"`) {
		t.Fatalf("team_create output should include chat composer model: %s", raw)
	}
	select {
	case manifest := <-seen:
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
		if manifest.Provider == nil || *manifest.Provider != "deepseek" {
			t.Fatalf("manifest provider = %v, want deepseek", manifest.Provider)
		}
		if manifest.Model == nil || *manifest.Model != "deepseek-chat" {
			t.Fatalf("manifest model = %v, want chat composer model", manifest.Model)
		}
		if manifest.BaseURL == nil || *manifest.BaseURL != "https://api.deepseek.com" {
			t.Fatalf("manifest baseURL = %v, want chat composer base URL", manifest.BaseURL)
		}
		if manifest.OpenAIAPI == nil || *manifest.OpenAIAPI != "chat_completions" {
			t.Fatalf("manifest openAIAPI = %v, want chat_completions", manifest.OpenAIAPI)
		}
		if manifest.Auth == nil || *manifest.Auth != "api_key" {
			t.Fatalf("manifest auth = %v, want api_key", manifest.Auth)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}

// TestTeamCreateBlankLaneInheritsWorkspaceDefaultProvider verifies the behavior covered by
// team create blank lane inherits workspace default provider.
func TestTeamCreateBlankLaneInheritsWorkspaceDefaultProvider(t *testing.T) {
	resetTeamCreateTestRegistries(t)
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "false")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_DEFAULT_PROFILE", "")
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
		if manifest.Model == nil || *manifest.Model != "configured-model-should-inherit" {
			t.Fatalf("manifest model = %v, want configured workspace default model", manifest.Model)
		}
		if manifest.BaseURL == nil || *manifest.BaseURL != "https://workspace-provider.example.test/v1" {
			t.Fatalf("manifest baseURL = %v, want configured workspace default base URL", manifest.BaseURL)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for team lane launch")
	}
}

// TestTeamCreateGenericOpenAIChildLaneUsesChatComposerDefaultProvider verifies that
// OpenAI-compatible child lanes inherit the concrete active Agent Brain route.
func TestTeamCreateGenericOpenAIChildLaneUsesChatComposerDefaultProvider(t *testing.T) {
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
		Provider:  "deepseek",
		Model:     "deepseek-chat",
		BaseURL:   "https://api.deepseek.com",
		OpenAIAPI: "chat_completions",
		Auth:      "api_key",
	})
	raw, err := exec.Execute(context.Background(), "team_create", fmt.Sprintf(`{
		"name":"generic openai child lane team",
		"tasks":[{
			"name":"generic-openai-lane",
			"prompt":"inspect generic provider override",
			"provider":"openai",
			"workspace_dir":%q,
			"isolate_workspace":false
		}]
	}`, workspaceDir))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if strings.Contains(raw, `"provider":"openai"`) {
		t.Fatalf("team_create output should not keep generic openai provider when chat composer selected deepseek: %s", raw)
	}
	if !strings.Contains(raw, `"provider":"deepseek"`) {
		t.Fatalf("team_create output should include chat composer provider deepseek: %s", raw)
	}
	select {
	case manifest := <-seen:
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
		if manifest.Provider == nil || *manifest.Provider != "deepseek" {
			t.Fatalf("manifest provider = %v, want deepseek", manifest.Provider)
		}
		if manifest.Model == nil || *manifest.Model != "deepseek-chat" {
			t.Fatalf("manifest model = %v, want deepseek-chat", manifest.Model)
		}
		if manifest.BaseURL == nil || *manifest.BaseURL != "https://api.deepseek.com" {
			t.Fatalf("manifest baseURL = %v, want DeepSeek base URL", manifest.BaseURL)
		}
		if manifest.OpenAIAPI == nil || *manifest.OpenAIAPI != "chat_completions" {
			t.Fatalf("manifest openAIAPI = %v, want chat_completions", manifest.OpenAIAPI)
		}
		if manifest.Auth == nil || *manifest.Auth != "api_key" {
			t.Fatalf("manifest auth = %v, want api_key", manifest.Auth)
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
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "false")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_DEFAULT_PROFILE", "")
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

func TestTeamCreateRejectsTooManyLanes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv(maxTeamCreateAgentsEnvVar, "2")
	defaultTeamRegistry = NewTeamRegistry()
	defaultTaskRegistry = taskregistry.NewTaskRegistry()

	rawTasks := []map[string]string{
		{"name": "one", "prompt": "do one"},
		{"name": "two", "prompt": "do two"},
		{"name": "three", "prompt": "do three"},
	}
	payload, err := json.Marshal(map[string]any{"name": "too-many", "tasks": rawTasks})
	if err != nil {
		t.Fatal(err)
	}
	_, err = handleTeamCreateBuiltin(string(payload))
	if err == nil || !strings.Contains(err.Error(), "would launch 3 agents") {
		t.Fatalf("expected too-many-lanes error, got %v", err)
	}
}

func TestTeamCreateMaxLanesCanBeRaised(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv(maxTeamCreateAgentsEnvVar, "3")
	defaultTeamRegistry = NewTeamRegistry()
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, _ *tools.AgentJob) error { return nil })
	defer restore()

	rawTasks := []map[string]string{
		{"name": "one", "prompt": "do one"},
		{"name": "two", "prompt": "do two"},
		{"name": "three", "prompt": "do three"},
	}
	payload, err := json.Marshal(map[string]any{"name": "allowed", "tasks": rawTasks})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := handleTeamCreateBuiltin(string(payload))
	if err != nil {
		t.Fatalf("team_create should allow raised limit: %v", err)
	}
	var got struct {
		AgentCount int `json:"agent_count"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, raw)
	}
	if got.AgentCount != 3 {
		t.Fatalf("expected 3 agents, got %+v output=%s", got, raw)
	}
}
