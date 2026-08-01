// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"errors"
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

// init performs package initialization before normal execution starts.
func init() {
	defaultTeamOrchestrate = func(context.Context, *TeamRegistry, Team, teamOrchestratorOptions) {}
}

func TestTeamOrchestrationReportRendersCompletedDuringSynthesis(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	registry := NewTeamRegistry()
	team := registry.Create("report status", []string{"task-a"}, []string{"agent-report-status"})
	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationSynthesizing
		orchestration.CurrentActivity = "writing team synthesis"
	})
	updated, ok := registry.Get(team.TeamID)
	if !ok {
		t.Fatalf("expected team to exist")
	}
	agent := &tools.AgentOutput{
		AgentID:         "agent-report-status",
		Name:            "review",
		Status:          "completed",
		CurrentActivity: "review complete",
	}

	reportPath, _, err := writeTeamOrchestrationReport(registry, updated, []*tools.AgentOutput{agent}, teamMergeResult{}, &TeamVerificationResult{Status: "skipped"})
	if err != nil {
		t.Fatalf("write report: %v", err)
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if !strings.Contains(string(data), "- status: completed\n") {
		t.Fatalf("report should render final completed status, got:\n%s", string(data))
	}
	if strings.Contains(string(data), "- status: synthesizing") || strings.Contains(string(data), "- status: running") {
		t.Fatalf("report should not render transient status, got:\n%s", string(data))
	}
}

// TestTeamCreateStartsTeamOrchestrator verifies the behavior covered by team create starts
// team orchestrator.
func TestTeamCreateStartsTeamOrchestrator(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	restoreAgent := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		job.Result = "lane done"
		return nil
	})
	defer restoreAgent()

	broker := NewTeamMonitorBroker(10)
	started := make(chan Team, 1)
	restoreOrchestrator := InstallTeamOrchestratorForTest(func(_ context.Context, registry *TeamRegistry, team Team, opts teamOrchestratorOptions) {
		started <- team
		updated, ok := registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
			orchestration.Status = TeamOrchestrationCompleted
			orchestration.CurrentActivity = "coordination complete"
			orchestration.ResultSummary = "coordinated"
		})
		if ok {
			publishTeamOrchestrationMonitorUpdate(opts.Publisher, TeamMonitorEventTeamSummaryUpdated, updated)
			publishTeamOrchestrationMonitorUpdate(opts.Publisher, TeamMonitorEventTeamCompleted, updated)
		}
	})
	defer restoreOrchestrator()

	raw, err := handleTeamCreateBuiltinWithDefaults(`{"name":"coordinated","tasks":[{"prompt":"do work","isolate_workspace":false}]}`, AgentDefaultRoute{}, broker)
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var created struct {
		TeamID string `json:"team_id"`
	}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, raw)
	}
	select {
	case team := <-started:
		if team.TeamID != created.TeamID {
			t.Fatalf("orchestrator team id = %q, want %q", team.TeamID, created.TeamID)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for orchestrator start")
	}

	statusJSON, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, created.TeamID))
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var snapshot teamStatusSnapshot
	if err := json.Unmarshal([]byte(statusJSON), &snapshot); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, statusJSON)
	}
	if snapshot.Orchestration == nil || snapshot.Orchestration.Status != TeamOrchestrationCompleted.String() {
		t.Fatalf("expected completed orchestration, got %+v output=%s", snapshot.Orchestration, statusJSON)
	}
	events, ok := broker.ReplaySince(0, TeamMonitorFilter{TeamID: created.TeamID})
	if !ok || len(events) == 0 {
		t.Fatalf("expected monitor events for team %s, ok=%v", created.TeamID, ok)
	}
	if got := events[len(events)-1]; got.Type != TeamMonitorEventTeamCompleted || got.Payload["result_summary"] != "coordinated" {
		t.Fatalf("expected completed monitor event with summary, got %+v in events %+v", got, events)
	}
}

// TestTeamCreatePhasedWorkflowWaitsForImplementationBeforeQAReview verifies the behavior
// covered by team create phased workflow waits for implementation before qa review.
func TestTeamCreatePhasedWorkflowWaitsForImplementationBeforeQAReview(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	defaultTaskRegistry = taskregistry.NewTaskRegistry()

	launched := make(chan string, 4)
	releaseImplement := make(chan struct{})
	restoreAgent := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		responsibility := stringPtrValue(job.Manifest.Responsibility)
		launched <- responsibility
		if responsibility == "implement" {
			<-releaseImplement
		}
		job.Result = responsibility + " done"
		return nil
	})
	defer restoreAgent()

	raw, err := handleTeamCreateBuiltin(`{
		"name":"ordered workflow",
		"tasks":[
			{"prompt":"implement the feature","responsibility":"implement","isolate_workspace":false},
			{"prompt":"run QA on the implemented feature","responsibility":"qa","isolate_workspace":false},
			{"prompt":"review the implementation diff","responsibility":"review","isolate_workspace":false}
		]
	}`)
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var created struct {
		TeamID   string `json:"team_id"`
		Workflow struct {
			Mode       string `json:"mode"`
			Sequential bool   `json:"sequential"`
			Phases     []struct {
				Name  string   `json:"name"`
				Roles []string `json:"roles"`
			} `json:"phases"`
		} `json:"workflow"`
		AgentIDs []string `json:"agent_ids"`
	}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, raw)
	}
	if created.Workflow.Mode != "phased" || !created.Workflow.Sequential || len(created.Workflow.Phases) != 3 {
		t.Fatalf("expected phased workflow, got %+v output=%s", created.Workflow, raw)
	}
	if len(created.AgentIDs) != 1 {
		t.Fatalf("only implementation phase should launch initially, got agent ids %+v output=%s", created.AgentIDs, raw)
	}

	select {
	case got := <-launched:
		if got != "implement" {
			t.Fatalf("first launched responsibility = %q, want implement", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for implementation launch")
	}
	select {
	case got := <-launched:
		t.Fatalf("launched %q before implementation phase completed", got)
	case <-time.After(250 * time.Millisecond):
	}

	close(releaseImplement)
	select {
	case got := <-launched:
		if got != "qa" {
			t.Fatalf("second launched responsibility = %q, want qa", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for QA launch")
	}
	select {
	case got := <-launched:
		if got != "review" {
			t.Fatalf("third launched responsibility = %q, want review", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for review launch")
	}

	deadline := time.Now().Add(3 * time.Second)
	var finalTeam Team
	for time.Now().Before(deadline) {
		if team, ok := defaultTeamRegistry.Get(created.TeamID); ok && len(team.AgentIDs) == 3 {
			finalTeam = team
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(finalTeam.AgentIDs) != 3 {
		if team, ok := defaultTeamRegistry.Get(created.TeamID); !ok || len(team.AgentIDs) != 3 {
			t.Fatalf("expected all phased agents appended, got ok=%v team=%+v", ok, team)
		} else {
			finalTeam = team
		}
	}
	for _, agentID := range finalTeam.AgentIDs {
		manifest, err := tools.LoadAgentManifest(agentID)
		if err != nil {
			t.Fatalf("load agent manifest %s: %v", agentID, err)
		}
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
	}
	waitForRuntimeTeamOrchestrationTerminal(t, created.TeamID)
}

// TestTeamOrchestrateRetriesExistingTeam verifies the behavior covered by team orchestrate
// retries existing team.
func TestTeamOrchestrateRetriesExistingTeam(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	team := defaultTeamRegistry.Create("retry coordination", []string{"task-a"}, []string{"agent-a"})
	defaultTeamRegistry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationFailed
		orchestration.Error = "previous verification failed"
		orchestration.WorkspaceDir = "/tmp/previous-workspace"
	})

	started := make(chan teamOrchestratorOptions, 1)
	restore := InstallTeamOrchestratorForTest(func(_ context.Context, registry *TeamRegistry, team Team, opts teamOrchestratorOptions) {
		started <- opts
		registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
			orchestration.Status = TeamOrchestrationCompleted
			orchestration.CurrentActivity = "coordination complete"
			orchestration.ResultSummary = "retried"
		})
	})
	defer restore()

	raw, err := handleTeamOrchestrateBuiltin(fmt.Sprintf(`{"team_id":%q,"workspace_dir":%q}`, team.TeamID, "/tmp/retry-workspace"))
	if err != nil {
		t.Fatalf("team_orchestrate failed: %v", err)
	}
	var snapshot teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		t.Fatalf("team_orchestrate output should decode: %v; output=%s", err, raw)
	}
	if snapshot.Orchestration == nil {
		t.Fatalf("team_orchestrate should return orchestration snapshot, got nil output=%s", raw)
	}
	if snapshot.Orchestration.Status != TeamOrchestrationWaiting.String() && snapshot.Orchestration.Status != TeamOrchestrationCompleted.String() {
		t.Fatalf("team_orchestrate status = %q, want waiting or completed; output=%s", snapshot.Orchestration.Status, raw)
	}
	if snapshot.Orchestration.Error != "" {
		t.Fatalf("retry orchestration should clear stale error, got %q; output=%s", snapshot.Orchestration.Error, raw)
	}
	select {
	case opts := <-started:
		if opts.WorkspaceDir != "/tmp/retry-workspace" || !opts.Enabled {
			t.Fatalf("orchestrator opts = %+v", opts)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for retry orchestrator")
	}
}

// TestTeamOrchestrateRetriesStaleActiveOrchestration verifies a persisted active
// orchestration record without a live orchestrator does not block explicit retry.
func TestTeamOrchestrateRetriesStaleActiveOrchestration(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	writeAgentManifestForTeamTest(t, "agent-a", "completed", nil)
	team := defaultTeamRegistry.Create("retry stale active coordination", []string{"task-a"}, []string{"agent-a"})
	defaultTeamRegistry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationMerging
		orchestration.CurrentActivity = "stale merge from previous process"
		orchestration.WorkspaceDir = "/tmp/stale-workspace"
	})

	started := make(chan teamOrchestratorOptions, 1)
	restore := InstallTeamOrchestratorForTest(func(_ context.Context, registry *TeamRegistry, team Team, opts teamOrchestratorOptions) {
		started <- opts
		registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
			orchestration.Status = TeamOrchestrationCompleted
			orchestration.CurrentActivity = "coordination complete"
			orchestration.ResultSummary = "retried stale active orchestration"
		})
	})
	defer restore()

	raw, err := handleTeamOrchestrateBuiltin(fmt.Sprintf(`{"team_id":%q}`, team.TeamID))
	if err != nil {
		t.Fatalf("team_orchestrate failed: %v", err)
	}
	var snapshot teamStatusSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		t.Fatalf("team_orchestrate output should decode: %v; output=%s", err, raw)
	}
	if snapshot.Orchestration == nil {
		t.Fatalf("team_orchestrate should return orchestration snapshot, got nil output=%s", raw)
	}
	if snapshot.Orchestration.CurrentActivity == "stale merge from previous process" {
		t.Fatalf("team_orchestrate should restart stale active orchestration, output=%s", raw)
	}
	select {
	case opts := <-started:
		if opts.WorkspaceDir != "/tmp/stale-workspace" || !opts.Enabled {
			t.Fatalf("orchestrator opts = %+v", opts)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for stale active retry orchestrator")
	}
}

// TestTeamOrchestratorSpawnsBackupAgentForFailedLane verifies the behavior covered by team
// orchestrator spawns backup agent for failed lane.
func TestTeamOrchestratorSpawnsBackupAgentForFailedLane(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	restoreOrchestrator := InstallTeamOrchestratorForTest(runTeamOrchestrator)
	defer restoreOrchestrator()
	seen := make(chan string, 4)
	restoreAgent := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest.Description
		if strings.HasPrefix(job.Manifest.Description, "Backup recovery") {
			job.Result = "backup covered failed task"
			return nil
		}
		return errors.New("simulated required lane failure")
	})
	defer restoreAgent()

	raw, err := handleTeamCreateBuiltin(fmt.Sprintf(`{"name":"recoverable","cwd":%q,"tasks":[{"description":"implement required feature","prompt":"do required work","isolate_workspace":false}]}`, t.TempDir()))
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var created struct {
		TeamID string `json:"team_id"`
	}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, raw)
	}

	var snapshot teamStatusSnapshot
	deadline := time.After(5 * time.Second)
	for {
		statusJSON, err := handleTeamGetBuiltin(fmt.Sprintf(`{"team_id":%q}`, created.TeamID))
		if err != nil {
			t.Fatalf("team_get failed: %v", err)
		}
		if err := json.Unmarshal([]byte(statusJSON), &snapshot); err != nil {
			t.Fatalf("team_get output should decode: %v; output=%s", err, statusJSON)
		}
		if snapshot.Orchestration != nil && snapshot.Orchestration.Status == TeamOrchestrationCompleted.String() {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for recovered orchestration; last snapshot=%+v", snapshot.Orchestration)
		case <-time.After(100 * time.Millisecond):
		}
	}

	if snapshot.Status != TeamCompleted.String() {
		t.Fatalf("team status = %q, want completed after backup recovery", snapshot.Status)
	}
	if snapshot.AgentCount != 2 || len(snapshot.Orchestration.RecoveryAttempts) != 1 {
		t.Fatalf("expected original plus backup agent and one recovery attempt, snapshot=%+v", snapshot)
	}
	attempt := snapshot.Orchestration.RecoveryAttempts[0]
	if attempt.Status != "completed" || attempt.BackupAgentID == "" || attempt.OriginalAgentID == "" {
		t.Fatalf("unexpected recovery attempt: %+v", attempt)
	}
	if len(snapshot.Orchestration.TaskCoverage) != 1 || snapshot.Orchestration.TaskCoverage[0].Status != "covered" {
		t.Fatalf("expected covered task after backup recovery, got %+v", snapshot.Orchestration.TaskCoverage)
	}
	seenDescriptions := []string{<-seen, <-seen}
	if !strings.Contains(strings.Join(seenDescriptions, "\n"), "Backup recovery") {
		t.Fatalf("backup agent was not launched, seen descriptions=%+v", seenDescriptions)
	}
}

// TestMergeTeamAgentPolicyDefaultsToAuto verifies the behavior covered by merge team agent
// policy defaults to auto.
func TestMergeTeamAgentPolicyDefaultsToAuto(t *testing.T) {
	if got := teamAgentMergePolicy(nil); got != "auto" {
		t.Fatalf("nil agent merge policy = %q, want auto", got)
	}
	responsibility := "review"
	agent := &tools.AgentOutput{
		AgentID:        "agent-review-default",
		Name:           "review",
		Description:    "Review code and summarize risks.",
		Responsibility: &responsibility,
	}
	if got := teamAgentMergePolicy(agent); got != "auto" {
		t.Fatalf("omitted merge policy should default to auto even for review lanes, got %q", got)
	}
}

// TestMergeTeamAgentWorktreesSkipsReadOnlyLaneWhenParentDirty verifies the behavior covered by
// merge team agent worktrees skips read only lane when parent dirty.
func TestMergeTeamAgentWorktreesSkipsReadOnlyLaneWhenParentDirty(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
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
	runGit("config", "user.email", "team-readonly@example.com")
	runGit("config", "user.name", "Team Readonly")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "initial")
	worktree := filepath.Join(t.TempDir(), "review-worktree")
	branch := "tastecode/agent-review"
	runGit("worktree", "add", "-b", branch, worktree, "HEAD")
	if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("local dirty change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	responsibility := "implement"
	subagentType := "verification"
	mergePolicy := "none"
	agents := []*tools.AgentOutput{{
		AgentID:          "agent-review",
		Name:             "review",
		Description:      "Review code only and summarize risks.",
		SubagentType:     &subagentType,
		Responsibility:   &responsibility,
		MergePolicy:      &mergePolicy,
		Status:           "completed",
		WorkspaceDir:     worktree,
		WorkspaceRepo:    repo,
		WorkspaceBranch:  branch,
		WorkspaceManaged: true,
	}}

	result, err := mergeTeamAgentWorktrees(context.Background(), repo, agents)
	if err != nil {
		t.Fatalf("merge_policy=none lane should skip merge even when parent is dirty: %v", err)
	}
	if len(result.merged) != 0 || len(result.skipped) != 1 || !strings.Contains(result.skipped[0], "merge_policy=none") {
		t.Fatalf("unexpected merge_policy=none merge result: %+v", result)
	}
}

// TestMergeTeamAgentWorktreesAutoSkipsNoDiffBranchWhenParentDirty verifies the behavior
// covered by merge team agent worktrees auto skips no diff branch when parent dirty.
func TestMergeTeamAgentWorktreesAutoSkipsNoDiffBranchWhenParentDirty(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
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
	runGit("config", "user.email", "team-auto@example.com")
	runGit("config", "user.name", "Team Auto")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "initial")
	worktree := filepath.Join(t.TempDir(), "auto-worktree")
	branch := "tastecode/agent-auto"
	runGit("worktree", "add", "-b", branch, worktree, "HEAD")
	if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("local dirty change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	responsibility := "implement"
	mergePolicy := "auto"
	agents := []*tools.AgentOutput{{
		AgentID:          "agent-auto",
		Name:             "optional implementation",
		Description:      "Attempt an optional cleanup only if a change is needed.",
		Responsibility:   &responsibility,
		MergePolicy:      &mergePolicy,
		Status:           "completed",
		WorkspaceDir:     worktree,
		WorkspaceRepo:    repo,
		WorkspaceBranch:  branch,
		WorkspaceManaged: true,
	}}

	result, err := mergeTeamAgentWorktrees(context.Background(), repo, agents)
	if err != nil {
		t.Fatalf("merge_policy=auto no-diff lane should skip before dirty parent merge checks: %v", err)
	}
	if len(result.merged) != 0 || len(result.skipped) != 1 || !strings.Contains(result.skipped[0], "merge_policy=auto with no branch diff") {
		t.Fatalf("unexpected merge_policy=auto merge result: %+v", result)
	}
}

// TestMergeTeamAgentWorktreesCommitsDirtyWorktreeBeforeMerge verifies the behavior covered by
// merge team agent worktrees commits dirty worktree before merge.
func TestMergeTeamAgentWorktreesCommitsDirtyWorktreeBeforeMerge(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	repo := t.TempDir()
	runGit := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(output))
		}
		return string(output)
	}
	runGit(repo, "init")
	runGit(repo, "config", "user.email", "team-merge@example.com")
	runGit(repo, "config", "user.name", "Team Merge")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(repo, "add", "README.md")
	runGit(repo, "commit", "-m", "initial")
	worktree := filepath.Join(t.TempDir(), "dirty-worktree")
	branch := "tastecode/agent-dirty"
	runGit(repo, "worktree", "add", "-b", branch, worktree, "HEAD")
	if err := os.WriteFile(filepath.Join(worktree, "feature.txt"), []byte("agent change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	responsibility := "implement"
	mergePolicy := "required"
	agents := []*tools.AgentOutput{{
		AgentID:          "agent-dirty",
		Name:             "implementation",
		Description:      "Implement feature.",
		Responsibility:   &responsibility,
		MergePolicy:      &mergePolicy,
		Status:           "completed",
		WorkspaceDir:     worktree,
		WorkspaceRepo:    repo,
		WorkspaceBranch:  branch,
		WorkspaceManaged: true,
	}}

	result, err := mergeTeamAgentWorktrees(context.Background(), repo, agents)
	if err != nil {
		t.Fatalf("dirty worktree should be committed and merged: %v", err)
	}
	if len(result.merged) != 1 || result.merged[0] != branch {
		t.Fatalf("expected merged branch %q, got %+v", branch, result)
	}
	if len(result.warnings) != 1 || !strings.Contains(result.warnings[0], "committed worktree changes") {
		t.Fatalf("expected auto-commit warning, got %+v", result.warnings)
	}
	data, err := os.ReadFile(filepath.Join(repo, "feature.txt"))
	if err != nil {
		t.Fatalf("merged file missing from parent repo: %v", err)
	}
	if string(data) != "agent change\n" {
		t.Fatalf("merged file content = %q", string(data))
	}
	log := runGit(repo, "log", "--oneline", "--all", "-5")
	if !strings.Contains(log, "chore: team agent agent-dirty") {
		t.Fatalf("expected coordinator-created agent commit in log:\n%s", log)
	}
	if dirty := strings.TrimSpace(runGit(worktree, "status", "--porcelain")); dirty != "" {
		t.Fatalf("worktree should be clean after coordinator commit, got %q", dirty)
	}
}

// TestTeamOrchestratorVerifiesAfterAllWorktreesMerged verifies the behavior covered by team
// orchestrator verifies after all worktrees merged.
func TestTeamOrchestratorVerifiesAfterAllWorktreesMerged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := t.TempDir()
	runGit := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(output))
		}
		return string(output)
	}
	runGit(repo, "init")
	runGit(repo, "config", "user.email", "team-verify@example.com")
	runGit(repo, "config", "user.name", "Team Verify")
	settingsDir := filepath.Join(repo, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{"teamAgent":{"postMergeCommands":["test -f one.txt","test -f two.txt"]}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(repo, "add", ".")
	runGit(repo, "commit", "-m", "initial")

	agentStore := filepath.Join(home, ".tastecode", "agents")
	if err := os.MkdirAll(agentStore, 0o755); err != nil {
		t.Fatal(err)
	}
	agentIDs := []string{"agent-one", "agent-two"}
	files := []string{"one.txt", "two.txt"}
	for i, agentID := range agentIDs {
		worktree := filepath.Join(t.TempDir(), agentID)
		branch := "tastecode/" + agentID
		runGit(repo, "worktree", "add", "-b", branch, worktree, "HEAD")
		if err := os.WriteFile(filepath.Join(worktree, files[i]), []byte(agentID+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		manifest := &tools.AgentOutput{
			AgentID:          agentID,
			Name:             agentID,
			Description:      "implement " + files[i],
			Status:           "completed",
			WorkspaceDir:     worktree,
			WorkspaceRepo:    repo,
			WorkspaceBranch:  branch,
			WorkspaceManaged: true,
			WorkspaceMode:    "git_worktree",
			OutputFile:       filepath.Join(agentStore, agentID+".md"),
			ManifestFile:     filepath.Join(agentStore, agentID+".json"),
			CurrentActivity:  "completed",
		}
		if err := tools.SaveAgentManifest(manifest); err != nil {
			t.Fatalf("save manifest %s: %v", agentID, err)
		}
	}

	registry := NewTeamRegistry()
	team := registry.Create("verify all merged", []string{"task-one", "task-two"}, agentIDs)
	runTeamOrchestrator(context.Background(), registry, team, teamOrchestratorOptions{
		WorkspaceDir: repo,
		Timeout:      10 * time.Second,
		Enabled:      true,
	})
	updated, ok := registry.Get(team.TeamID)
	if !ok || updated.Orchestration == nil {
		t.Fatalf("missing updated orchestration: ok=%v team=%+v", ok, updated)
	}
	if updated.Orchestration.Status != TeamOrchestrationCompleted {
		t.Fatalf("orchestration status = %s error=%q", updated.Orchestration.Status, updated.Orchestration.Error)
	}
	if got := len(updated.Orchestration.MergedBranches); got != 2 {
		t.Fatalf("merged branches = %d, want 2: %+v", got, updated.Orchestration.MergedBranches)
	}
	if updated.Orchestration.Verification == nil || updated.Orchestration.Verification.Status != "passed" {
		t.Fatalf("verification should pass after all worktrees merge, got %+v", updated.Orchestration.Verification)
	}
	for _, file := range files {
		if _, err := os.Stat(filepath.Join(repo, file)); err != nil {
			t.Fatalf("verification file %s missing from parent repo: %v", file, err)
		}
	}
	mergedEvent, verifyingEvent := -1, -1
	for i, event := range updated.Orchestration.Events {
		switch event.Name {
		case "merged":
			mergedEvent = i
		case "verifying":
			verifyingEvent = i
		}
	}
	if mergedEvent < 0 || verifyingEvent < 0 || verifyingEvent <= mergedEvent {
		t.Fatalf("expected verifying event after merged event: %+v", updated.Orchestration.Events)
	}
}

// TestTeamOrchestratorCompletesWhenPostMergeVerificationFails verifies the behavior covered by
// team orchestrator completes when post merge verification fails.
func TestTeamOrchestratorCompletesWhenPostMergeVerificationFails(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := t.TempDir()
	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(output))
		}
	}
	runGit(repo, "init")
	runGit(repo, "config", "user.email", "team-verify-fail@example.com")
	runGit(repo, "config", "user.name", "Team Verify Fail")
	settingsDir := filepath.Join(repo, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{"teamAgent":{"postMergeCommands":["test -f missing-verification-file.txt"]}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(repo, "add", ".")
	runGit(repo, "commit", "-m", "initial")

	agentStore := filepath.Join(home, ".tastecode", "agents")
	if err := os.MkdirAll(agentStore, 0o755); err != nil {
		t.Fatal(err)
	}
	agentID := "agent-verification-warning"
	worktree := filepath.Join(t.TempDir(), agentID)
	branch := "tastecode/" + agentID
	runGit(repo, "worktree", "add", "-b", branch, worktree, "HEAD")
	if err := os.WriteFile(filepath.Join(worktree, "feature.txt"), []byte("agent change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := &tools.AgentOutput{
		AgentID:          agentID,
		Name:             agentID,
		Description:      "implement feature with verification warning",
		Status:           "completed",
		WorkspaceDir:     worktree,
		WorkspaceRepo:    repo,
		WorkspaceBranch:  branch,
		WorkspaceManaged: true,
		WorkspaceMode:    "git_worktree",
		OutputFile:       filepath.Join(agentStore, agentID+".md"),
		ManifestFile:     filepath.Join(agentStore, agentID+".json"),
		CurrentActivity:  "completed",
	}
	if err := os.WriteFile(manifest.OutputFile, []byte("## Result\n\nImplemented feature.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tools.SaveAgentManifest(manifest); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	registry := NewTeamRegistry()
	team := registry.Create("verify warning", []string{"task-one"}, []string{agentID})
	runTeamOrchestrator(context.Background(), registry, team, teamOrchestratorOptions{
		WorkspaceDir: repo,
		Timeout:      10 * time.Second,
		Enabled:      true,
	})
	updated, ok := registry.Get(team.TeamID)
	if !ok || updated.Orchestration == nil {
		t.Fatalf("missing updated orchestration: ok=%v team=%+v", ok, updated)
	}
	if updated.Orchestration.Status != TeamOrchestrationCompleted {
		t.Fatalf("orchestration status = %s error=%q warnings=%+v", updated.Orchestration.Status, updated.Orchestration.Error, updated.Orchestration.Warnings)
	}
	if updated.Orchestration.CurrentActivity != "coordination complete" || updated.Orchestration.Error != "" {
		t.Fatalf("coordination should complete cleanly with warning, got activity=%q error=%q", updated.Orchestration.CurrentActivity, updated.Orchestration.Error)
	}
	if updated.Orchestration.Verification == nil || updated.Orchestration.Verification.Status != "failed" {
		t.Fatalf("failed verification should be preserved, got %+v", updated.Orchestration.Verification)
	}
	if len(updated.Orchestration.Warnings) == 0 || !strings.Contains(strings.Join(updated.Orchestration.Warnings, "\n"), "post-merge verification failed") {
		t.Fatalf("expected verification warning, got %+v", updated.Orchestration.Warnings)
	}
	warningEvent := false
	for _, event := range updated.Orchestration.Events {
		if event.Name == "verification_warning" {
			warningEvent = true
			break
		}
	}
	if !warningEvent {
		t.Fatalf("expected verification_warning event, got %+v", updated.Orchestration.Events)
	}
}

// TestConfiguredTeamPostMergeCommandWinsOverDiscovery verifies the behavior covered by
// configured team post merge command wins over discovery.
func TestConfiguredTeamPostMergeCommandWinsOverDiscovery(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{"teamAgent":{"postMergeCommands":["go test ./internal/runtime","go test ./internal/tools"]}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "package.json"), []byte(`{"scripts":{"test":"exit 1"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	dir, command, args := discoverTeamVerificationCommand(workspace)
	if dir != workspace || command != "sh" || len(args) != 2 || args[0] != "-lc" {
		t.Fatalf("verification command = dir=%q command=%q args=%v", dir, command, args)
	}
	if got := args[1]; !strings.Contains(got, "go test ./internal/runtime && go test ./internal/tools") {
		t.Fatalf("configured command = %q", got)
	}
}

// TestTeamOrchestrationReportSynthesizesAgentResults verifies the behavior covered by team
// orchestration report synthesizes agent results.
func TestTeamOrchestrationReportSynthesizesAgentResults(t *testing.T) {
	storeDir := t.TempDir()
	registry := &TeamRegistry{storeDir: storeDir}
	team := Team{TeamID: "team-review", Name: "Review team", Status: TeamCompleted}
	outputFile := filepath.Join(t.TempDir(), "agent-review.md")
	longFinding := strings.TrimSpace("Full detail preserved: " + strings.Repeat("route propagation evidence ", 120))
	if err := os.WriteFile(outputFile, []byte("handoff\n\n## Result\n\nFound issue A in routing.\n\nFound issue B in UI reporting.\n\n"+longFinding+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	agents := []*tools.AgentOutput{{
		AgentID:    "agent-review",
		Name:       "codebase-review",
		Status:     "completed",
		OutputFile: outputFile,
	}}

	resultFile, resultSummary, err := writeTeamOrchestrationReport(
		registry,
		team,
		agents,
		teamMergeResult{skipped: []string{"agent-review: merge_policy=none (review)"}},
		&TeamVerificationResult{Status: "skipped", Error: "no managed worktree branches merged"},
	)
	if err != nil {
		t.Fatalf("writeTeamOrchestrationReport failed: %v", err)
	}
	if !strings.Contains(resultSummary, "Subagent results:") ||
		!strings.Contains(resultSummary, "Found issue A in routing") ||
		!strings.Contains(resultSummary, "Found issue B in UI reporting") ||
		!strings.Contains(resultSummary, longFinding) ||
		strings.Contains(resultSummary, "...") {
		t.Fatalf("coordination summary did not synthesize agent result:\n%s", resultSummary)
	}
	data, err := os.ReadFile(resultFile)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	report := string(data)
	if !strings.Contains(report, "## Coordination Summary") ||
		!strings.Contains(report, "## Agent Results") ||
		!strings.Contains(report, "Found issue A in routing") ||
		!strings.Contains(report, longFinding) {
		t.Fatalf("report missing synthesized detail:\n%s", report)
	}
}

// TestStartTeamOrchestratorCancelsPreviousRunForSameTeam verifies the behavior covered by
// start team orchestrator cancels previous run for same team.
func TestStartTeamOrchestratorCancelsPreviousRunForSameTeam(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	defaultTeamRegistry = NewTeamRegistry()
	team := defaultTeamRegistry.Create("duplicate coordination", []string{"task-a"}, []string{"agent-a"})

	started := make(chan context.Context, 2)
	releaseSecond := make(chan struct{})
	restore := InstallTeamOrchestratorForTest(func(ctx context.Context, _ *TeamRegistry, _ Team, _ teamOrchestratorOptions) {
		started <- ctx
		select {
		case <-ctx.Done():
		case <-releaseSecond:
		}
	})
	defer restore()

	startTeamOrchestrator(defaultTeamRegistry, team, teamOrchestratorOptions{Enabled: true, Timeout: time.Second})
	var first context.Context
	select {
	case first = <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for first orchestrator")
	}

	startTeamOrchestrator(defaultTeamRegistry, team, teamOrchestratorOptions{Enabled: true, Timeout: time.Second})
	var second context.Context
	select {
	case second = <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for second orchestrator")
	}
	if first == second {
		t.Fatalf("expected distinct orchestrator contexts")
	}
	select {
	case <-first.Done():
	case <-time.After(2 * time.Second):
		t.Fatalf("first orchestrator was not canceled when replacement started")
	}
	if !cancelTeamOrchestrator(team.TeamID) {
		t.Fatalf("expected current orchestrator to be registered")
	}
	select {
	case <-second.Done():
	case <-time.After(2 * time.Second):
		close(releaseSecond)
		t.Fatalf("second orchestrator was not canceled")
	}
}
