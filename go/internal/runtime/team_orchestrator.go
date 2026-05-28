package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

const (
	defaultTeamOrchestratorTimeout = 30 * time.Minute
	teamOrchestratorPollInterval   = 200 * time.Millisecond
	teamOrchestratorCommandTimeout = 5 * time.Minute
	teamOrchestratorLogLimit       = 4000
	defaultTeamRecoveryMaxAttempts = 2
)

type teamOrchestratorOptions struct {
	WorkspaceDir string
	Timeout      time.Duration
	Enabled      bool
	Publisher    TeamMonitorPublisher
}

type TeamOrchestratorRunner func(context.Context, *TeamRegistry, Team, teamOrchestratorOptions)

var (
	teamOrchestratorMu       sync.RWMutex
	defaultTeamOrchestrate   TeamOrchestratorRunner = runTeamOrchestrator
	teamOrchestratorCancelMu sync.Mutex
	teamOrchestratorCancels  = map[string]teamOrchestratorCancelEntry{}
	teamOrchestratorSeq      uint64
)

type teamOrchestratorCancelEntry struct {
	cancel context.CancelFunc
	seq    uint64
}

// InstallTeamOrchestratorForTest implements the install team orchestrator for test operation.
func InstallTeamOrchestratorForTest(runner TeamOrchestratorRunner) func() {
	teamOrchestratorMu.Lock()
	previous := defaultTeamOrchestrate
	if runner == nil {
		defaultTeamOrchestrate = runTeamOrchestrator
	} else {
		defaultTeamOrchestrate = runner
	}
	teamOrchestratorMu.Unlock()
	return func() {
		teamOrchestratorMu.Lock()
		defaultTeamOrchestrate = previous
		teamOrchestratorMu.Unlock()
	}
}

// currentTeamOrchestratorRunner implements the current team orchestrator runner operation.
func currentTeamOrchestratorRunner() TeamOrchestratorRunner {
	teamOrchestratorMu.RLock()
	defer teamOrchestratorMu.RUnlock()
	return defaultTeamOrchestrate
}

// startTeamOrchestrator implements the start team orchestrator operation.
func startTeamOrchestrator(registry *TeamRegistry, team Team, opts teamOrchestratorOptions) {
	if registry == nil || len(team.AgentIDs) == 0 || !opts.Enabled {
		return
	}
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTeamOrchestratorTimeout
	}
	started := teamOrchestratorTimestamp()
	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationWaiting
		orchestration.StartedAt = started
		orchestration.CompletedAt = ""
		orchestration.WorkspaceDir = strings.TrimSpace(opts.WorkspaceDir)
		orchestration.CurrentActivity = "waiting for agents"
		orchestration.ResultFile = ""
		orchestration.ResultSummary = ""
		orchestration.Error = ""
		orchestration.Verification = nil
		appendTeamOrchestrationEvent(orchestration, "waiting", "waiting for agent lanes", nil)
	})
	if updated, ok := registry.Get(team.TeamID); ok {
		team = updated
	}
	ctx, cancel := context.WithCancel(context.Background())
	seq := registerTeamOrchestratorCancel(team.TeamID, cancel)
	go func() {
		defer func() {
			cancel()
			unregisterTeamOrchestratorCancel(team.TeamID, seq)
		}()
		currentTeamOrchestratorRunner()(ctx, registry, team, opts)
	}()
}

// startTeamWorkflowOrchestrator implements the start team workflow orchestrator operation.
func startTeamWorkflowOrchestrator(registry *TeamRegistry, team Team, workflow teamWorkflowPlan, opts teamOrchestratorOptions, defaults AgentDefaultRoute, initialAgentIDs []string) {
	if registry == nil || !opts.Enabled {
		return
	}
	if !workflow.Sequential || len(workflow.Phases) == 0 {
		startTeamOrchestrator(registry, team, opts)
		return
	}
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTeamOrchestratorTimeout
	}
	started := teamOrchestratorTimestamp()
	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationWaiting
		orchestration.StartedAt = started
		orchestration.CompletedAt = ""
		orchestration.WorkspaceDir = strings.TrimSpace(opts.WorkspaceDir)
		orchestration.CurrentActivity = "running team workflow"
		orchestration.ResultFile = ""
		orchestration.ResultSummary = ""
		orchestration.Error = ""
		orchestration.Verification = nil
		appendTeamOrchestrationEvent(orchestration, "workflow_started", "running phased team workflow", map[string]any{
			"phase_count": len(workflow.Phases),
		})
	})
	if updated, ok := registry.Get(team.TeamID); ok {
		team = updated
	}
	ctx, cancel := context.WithCancel(context.Background())
	seq := registerTeamOrchestratorCancel(team.TeamID, cancel)
	go func() {
		defer func() {
			cancel()
			unregisterTeamOrchestratorCancel(team.TeamID, seq)
		}()
		runTeamWorkflowOrchestrator(ctx, registry, team, workflow, opts, defaults, initialAgentIDs)
	}()
}

// registerTeamOrchestratorCancel implements the register team orchestrator cancel operation.
func registerTeamOrchestratorCancel(teamID string, cancel context.CancelFunc) uint64 {
	teamOrchestratorCancelMu.Lock()
	defer teamOrchestratorCancelMu.Unlock()
	teamOrchestratorSeq++
	seq := teamOrchestratorSeq
	if previous, ok := teamOrchestratorCancels[teamID]; ok && previous.cancel != nil {
		previous.cancel()
	}
	teamOrchestratorCancels[teamID] = teamOrchestratorCancelEntry{cancel: cancel, seq: seq}
	return seq
}

// unregisterTeamOrchestratorCancel implements the unregister team orchestrator cancel operation.
func unregisterTeamOrchestratorCancel(teamID string, seq uint64) {
	teamOrchestratorCancelMu.Lock()
	defer teamOrchestratorCancelMu.Unlock()
	if current, ok := teamOrchestratorCancels[teamID]; ok && current.seq == seq {
		delete(teamOrchestratorCancels, teamID)
	}
}

// cancelTeamOrchestrator implements the cancel team orchestrator operation.
func cancelTeamOrchestrator(teamID string) bool {
	teamID = strings.TrimSpace(teamID)
	if teamID == "" {
		return false
	}
	teamOrchestratorCancelMu.Lock()
	entry, ok := teamOrchestratorCancels[teamID]
	teamOrchestratorCancelMu.Unlock()
	if ok && entry.cancel != nil {
		entry.cancel()
	}
	return ok
}

// runTeamWorkflowOrchestrator implements the run team workflow orchestrator operation.
func runTeamWorkflowOrchestrator(parent context.Context, registry *TeamRegistry, team Team, workflow teamWorkflowPlan, opts teamOrchestratorOptions, defaults AgentDefaultRoute, initialAgentIDs []string) {
	ctx := parent
	cancel := func() {}
	if opts.Timeout > 0 {
		ctx, cancel = context.WithTimeout(parent, opts.Timeout)
	}
	defer cancel()

	phaseAgentIDs := map[int][]string{}
	if len(workflow.Phases) > 0 {
		phaseAgentIDs[workflow.Phases[0].Index] = append([]string(nil), initialAgentIDs...)
	}
	for i, phase := range workflow.Phases {
		ids := append([]string(nil), phaseAgentIDs[phase.Index]...)
		if len(ids) == 0 && len(phase.Launches) > 0 {
			markTeamOrchestrationFailed(registry, team.TeamID, fmt.Sprintf("workflow phase %s launched no agents", phase.Name), opts.Publisher)
			return
		}
		registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
			orchestration.Status = TeamOrchestrationWaiting
			orchestration.CurrentActivity = fmt.Sprintf("waiting for workflow phase %d/%d: %s", i+1, len(workflow.Phases), phase.Name)
			appendTeamOrchestrationEvent(orchestration, "workflow_phase_waiting", orchestration.CurrentActivity, map[string]any{
				"phase":     phase.Index,
				"name":      phase.Name,
				"agent_ids": append([]string(nil), ids...),
				"roles":     append([]string(nil), phase.Roles...),
			})
		})
		phaseTeam := team
		phaseTeam.AgentIDs = ids
		agents, failed, err := waitForTeamAgentsTerminal(ctx, registry, phaseTeam)
		if err != nil {
			markTeamOrchestrationFailed(registry, team.TeamID, fmt.Sprintf("wait for workflow phase %s: %v", phase.Name, err), opts.Publisher)
			return
		}
		if len(failed) > 0 {
			agents, failed, err = recoverFailedTeamLanes(ctx, registry, phaseTeam, opts, agents, failed)
			if err != nil {
				markTeamOrchestrationFailed(registry, team.TeamID, fmt.Sprintf("recover workflow phase %s: %v", phase.Name, err), opts.Publisher)
				return
			}
			if len(failed) > 0 {
				messages := failedTeamAgentMessages(failed)
				if updated, ok := registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
					orchestration.Status = TeamOrchestrationSkipped
					orchestration.CompletedAt = teamOrchestratorTimestamp()
					orchestration.CurrentActivity = "skipped after unrecovered workflow phase failure"
					orchestration.Error = fmt.Sprintf("workflow phase %s had unrecovered failed lanes", phase.Name)
					orchestration.Warnings = append(orchestration.Warnings, messages...)
					appendTeamOrchestrationEvent(orchestration, "workflow_phase_failed", orchestration.Error, map[string]any{"failed_lanes": messages})
				}); ok {
					recordTeamOrchestrationWorkLedgerEvent(updated, "team.orchestration.skipped", updated.Orchestration.Error)
					publishTeamOrchestrationMonitorUpdate(opts.Publisher, TeamMonitorEventTeamSummaryUpdated, updated)
				}
				return
			}
		}
		registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
			appendTeamOrchestrationEvent(orchestration, "workflow_phase_completed", fmt.Sprintf("workflow phase completed: %s", phase.Name), map[string]any{
				"phase":           phase.Index,
				"name":            phase.Name,
				"completed_count": len(agents),
			})
		})
		if updated, ok := registry.Get(team.TeamID); ok {
			team = updated
		}
		if i+1 >= len(workflow.Phases) {
			continue
		}
		next := workflow.Phases[i+1]
		registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
			orchestration.Status = TeamOrchestrationWaiting
			orchestration.CurrentActivity = fmt.Sprintf("launching workflow phase %d/%d: %s", i+2, len(workflow.Phases), next.Name)
			appendTeamOrchestrationEvent(orchestration, "workflow_phase_launching", orchestration.CurrentActivity, map[string]any{
				"phase": next.Index,
				"name":  next.Name,
				"roles": append([]string(nil), next.Roles...),
			})
		})
		nextIDs, _, warnings := launchTeamAgentBatch(next.Launches, defaults, team.TeamID, opts.WorkspaceDir, opts.Publisher)
		if len(warnings) > 0 {
			registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
				orchestration.Warnings = append(orchestration.Warnings, warnings...)
			})
		}
		if len(nextIDs) == 0 && len(next.Launches) > 0 {
			markTeamOrchestrationFailed(registry, team.TeamID, fmt.Sprintf("workflow phase %s launched no agents", next.Name), opts.Publisher)
			return
		}
		phaseAgentIDs[next.Index] = append([]string(nil), nextIDs...)
		if updated, ok := registry.AppendAgentIDs(team.TeamID, nextIDs...); ok {
			team = updated
		}
	}
	if updated, ok := registry.Get(team.TeamID); ok {
		team = updated
	}
	runTeamOrchestrator(ctx, registry, team, opts)
}

// runTeamOrchestrator implements the run team orchestrator operation.
func runTeamOrchestrator(parent context.Context, registry *TeamRegistry, team Team, opts teamOrchestratorOptions) {
	ctx := parent
	cancel := func() {}
	if opts.Timeout > 0 {
		ctx, cancel = context.WithTimeout(parent, opts.Timeout)
	}
	defer cancel()

	logger.Default().Debug("team orchestrator waiting", "team_id", team.TeamID, "agent_count", len(team.AgentIDs))
	agents, failed, err := waitForTeamAgentsTerminal(ctx, registry, team)
	if err != nil {
		markTeamOrchestrationFailed(registry, team.TeamID, fmt.Sprintf("wait for agents: %v", err), opts.Publisher)
		return
	}
	if len(failed) > 0 {
		agents, failed, err = recoverFailedTeamLanes(ctx, registry, team, opts, agents, failed)
		if err != nil {
			markTeamOrchestrationFailed(registry, team.TeamID, fmt.Sprintf("recover failed lanes: %v", err), opts.Publisher)
			return
		}
		if updated, ok := registry.Get(team.TeamID); ok {
			team = updated
		}
		if len(failed) > 0 {
			messages := failedTeamAgentMessages(failed)
			if updated, ok := registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
				orchestration.Status = TeamOrchestrationSkipped
				orchestration.CompletedAt = teamOrchestratorTimestamp()
				orchestration.CurrentActivity = "skipped after unrecovered lane failure"
				orchestration.Error = "one or more required agent lanes remained failed after recovery"
				orchestration.Warnings = append(orchestration.Warnings, messages...)
				appendTeamOrchestrationEvent(orchestration, "skipped", orchestration.Error, map[string]any{"failed_lanes": messages})
			}); ok {
				recordTeamOrchestrationWorkLedgerEvent(updated, "team.orchestration.skipped", updated.Orchestration.Error)
				publishTeamOrchestrationMonitorUpdate(opts.Publisher, TeamMonitorEventTeamSummaryUpdated, updated)
			}
			return
		}
	}

	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationMerging
		orchestration.CurrentActivity = "merging managed worktrees"
		appendTeamOrchestrationEvent(orchestration, "merging", "merging managed worktrees", nil)
	})
	mergeResult, err := mergeTeamAgentWorktrees(ctx, opts.WorkspaceDir, agents)
	if err != nil {
		markTeamOrchestrationFailed(registry, team.TeamID, fmt.Sprintf("merge managed worktrees: %v", err), opts.Publisher)
		return
	}
	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.MergedBranches = appendUniqueStrings(orchestration.MergedBranches, mergeResult.merged)
		orchestration.SkippedBranches = appendUniqueStrings(orchestration.SkippedBranches, mergeResult.skipped)
		orchestration.Warnings = append(orchestration.Warnings, mergeResult.warnings...)
		appendTeamOrchestrationEvent(orchestration, "merged", "managed worktree merge completed", map[string]any{
			"merged":  append([]string(nil), mergeResult.merged...),
			"skipped": append([]string(nil), mergeResult.skipped...),
		})
	})

	verification := &TeamVerificationResult{Status: "skipped", Error: "no managed worktree branches merged"}
	if len(mergeResult.merged) == 0 {
		registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
			orchestration.Verification = verification
			appendTeamOrchestrationEvent(orchestration, "verification_skipped", verification.Error, nil)
		})
	} else {
		registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
			orchestration.Status = TeamOrchestrationVerifying
			orchestration.CurrentActivity = "running post-merge verification"
			appendTeamOrchestrationEvent(orchestration, "verifying", "running post-merge verification", nil)
		})
		verification = runTeamPostMergeVerification(ctx, opts.WorkspaceDir)
		if verification.Status == "failed" || verification.Status == "timeout" {
			warning := fmt.Sprintf("post-merge verification %s: %s", verification.Status, verification.Error)
			registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
				orchestration.Verification = verification
				orchestration.Warnings = append(orchestration.Warnings, warning)
				appendTeamOrchestrationEvent(orchestration, "verification_warning", warning, map[string]any{"status": verification.Status})
			})
		}
	}
	markTeamCoverageVerification(registry, team.TeamID, verification)

	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationSynthesizing
		orchestration.CurrentActivity = "writing team synthesis"
		orchestration.Verification = verification
		appendTeamOrchestrationEvent(orchestration, "synthesizing", "writing team synthesis report", nil)
	})
	resultFile, resultSummary, err := writeTeamOrchestrationReport(registry, team, agents, mergeResult, verification)
	if err != nil {
		markTeamOrchestrationFailed(registry, team.TeamID, fmt.Sprintf("write synthesis report: %v", err), opts.Publisher)
		return
	}
	if updated, ok := registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationCompleted
		orchestration.CompletedAt = teamOrchestratorTimestamp()
		orchestration.CurrentActivity = "coordination complete"
		orchestration.ResultFile = resultFile
		orchestration.ResultSummary = resultSummary
		orchestration.Error = ""
		appendTeamOrchestrationEvent(orchestration, "completed", resultSummary, map[string]any{"result_file": resultFile})
	}); ok {
		recordTeamOrchestrationWorkLedgerEvent(updated, "team.orchestration.completed", resultSummary)
		publishTeamOrchestrationMonitorUpdate(opts.Publisher, TeamMonitorEventTeamSummaryUpdated, updated)
		publishTeamOrchestrationMonitorUpdate(opts.Publisher, TeamMonitorEventTeamCompleted, updated)
	}
	logger.Default().Debug("team orchestrator completed", "team_id", team.TeamID, "result_file", resultFile)
}

type failedTeamAgent struct {
	Agent   *tools.AgentOutput
	Message string
}

// waitForTeamAgentsTerminal implements the wait for team agents terminal operation.
func waitForTeamAgentsTerminal(ctx context.Context, registry *TeamRegistry, team Team) ([]*tools.AgentOutput, []failedTeamAgent, error) {
	for {
		if registry != nil {
			current, ok := registry.Get(team.TeamID)
			if !ok || current.Status == TeamDeleted {
				return nil, nil, fmt.Errorf("team %s was deleted", team.TeamID)
			}
		}
		agents := make([]*tools.AgentOutput, 0, len(team.AgentIDs))
		failed := []failedTeamAgent{}
		pending := 0
		pendingDetails := []string{}
		for _, agentID := range team.AgentIDs {
			agent, err := tools.LoadAgentManifest(agentID)
			if err != nil {
				pending++
				pendingDetails = append(pendingDetails, fmt.Sprintf("%s:manifest_unavailable", agentID))
				continue
			}
			agents = append(agents, agent)
			switch normalizeTeamAgentStatus(agent.Status) {
			case "completed":
			case "failed":
				message := fmt.Sprintf("%s failed", agentID)
				if agent.Error != nil && strings.TrimSpace(*agent.Error) != "" {
					message = fmt.Sprintf("%s failed: %s", agentID, strings.TrimSpace(*agent.Error))
				}
				failed = append(failed, failedTeamAgent{Agent: agent, Message: message})
			default:
				pending++
				pendingDetails = append(pendingDetails, fmt.Sprintf("%s:%s", agentID, normalizeTeamAgentStatus(agent.Status)))
			}
		}
		if pending == 0 && len(agents) == len(team.AgentIDs) {
			sort.Slice(agents, func(i, j int) bool {
				return agents[i].AgentID < agents[j].AgentID
			})
			return agents, failed, nil
		}
		if registry != nil {
			pendingDetail := fmt.Sprintf("waiting for %d/%d agent lanes", pending, len(team.AgentIDs))
			if len(pendingDetails) > 0 {
				pendingDetail = fmt.Sprintf("%s (%s)", pendingDetail, strings.Join(pendingDetails, ", "))
			}
			registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
				if orchestration.Status == TeamOrchestrationWaiting {
					orchestration.CurrentActivity = pendingDetail
				}
			})
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(teamOrchestratorPollInterval):
		}
	}
}

// recoverFailedTeamLanes implements the recover failed team lanes operation.
func recoverFailedTeamLanes(ctx context.Context, registry *TeamRegistry, team Team, opts teamOrchestratorOptions, agents []*tools.AgentOutput, failed []failedTeamAgent) ([]*tools.AgentOutput, []failedTeamAgent, error) {
	if registry == nil || len(failed) == 0 {
		return completedTeamAgents(agents), failed, nil
	}
	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationRecovering
		orchestration.CurrentActivity = "recovering failed lanes"
		orchestration.Warnings = append(orchestration.Warnings, failedTeamAgentMessages(failed)...)
		appendTeamOrchestrationEvent(orchestration, "recovering", "spawning backup lanes for failed required tasks", map[string]any{"failed_lanes": failedTeamAgentMessages(failed)})
	})

	for _, failure := range failed {
		if failure.Agent == nil {
			continue
		}
		agentID := failure.Agent.AgentID
		if completedRecoveryAgentID(registry, team.TeamID, agentID) != "" {
			continue
		}
		if recoveryAttemptCount(registry, team.TeamID, agentID) >= defaultTeamRecoveryMaxAttempts {
			continue
		}
		backup, err := spawnBackupTeamAgent(team, opts, failure)
		if err != nil {
			recordTeamRecoveryFailure(registry, team, failure, "", err)
			continue
		}
		if updated, ok := registry.AppendAgentIDs(team.TeamID, backup.AgentID); ok {
			team = updated
		}
		recordTeamRecoveryStart(registry, team, failure, backup)
	}

	if updated, ok := registry.Get(team.TeamID); ok {
		team = updated
	}
	agents, failed, err := waitForTeamAgentsTerminal(ctx, registry, team)
	if err != nil {
		return nil, nil, err
	}
	recordTeamRecoveryResults(registry, team, agents)
	covered := completedRecoveryOriginals(registry, team.TeamID)
	unresolved := make([]failedTeamAgent, 0, len(failed))
	for _, failure := range failed {
		if failure.Agent != nil {
			if _, ok := covered[failure.Agent.AgentID]; ok {
				continue
			}
		}
		unresolved = append(unresolved, failure)
	}
	return completedTeamAgents(agents), unresolved, nil
}

// spawnBackupTeamAgent implements the spawn backup team agent operation.
func spawnBackupTeamAgent(team Team, opts teamOrchestratorOptions, failure failedTeamAgent) (*tools.AgentOutput, error) {
	agent := failure.Agent
	if agent == nil {
		return nil, fmt.Errorf("failed agent manifest unavailable")
	}
	workspaceDir := strings.TrimSpace(opts.WorkspaceDir)
	if workspaceDir == "" {
		workspaceDir = strings.TrimSpace(agent.WorkspaceRepo)
	}
	if workspaceDir == "" {
		workspaceDir = strings.TrimSpace(agent.WorkspaceDir)
	}
	isolate := agent.WorkspaceManaged
	subagentType := optionalStringValue(agent.SubagentType)
	name := "backup-" + strings.TrimSpace(agent.Name)
	if strings.TrimSpace(name) == "backup-" {
		name = "backup-" + strings.TrimSpace(agent.AgentID)
	}
	description := "Backup recovery for " + strings.TrimSpace(agent.Description)
	if strings.TrimSpace(agent.Description) == "" {
		description = "Backup recovery for failed team lane " + agent.AgentID
	}
	prompt := buildBackupAgentPrompt(team, failure)
	input := tools.AgentInput{
		Description:           description,
		TeamID:                strings.TrimSpace(team.TeamID),
		Prompt:                prompt,
		SubagentType:          strPtrOrNil(subagentType),
		Name:                  strPtrOrNil(name),
		Model:                 cloneStringPtr(agent.Model),
		Provider:              cloneStringPtr(agent.Provider),
		BaseURL:               cloneStringPtr(agent.BaseURL),
		OpenAIAPI:             cloneStringPtr(agent.OpenAIAPI),
		APIKeyEnv:             cloneStringPtr(agent.APIKeyEnv),
		Auth:                  cloneStringPtr(agent.Auth),
		OAuthProvider:         cloneStringPtr(agent.OAuthProvider),
		OAuthTokenEnv:         cloneStringPtr(agent.OAuthTokenEnv),
		OAuthTokenPath:        cloneStringPtr(agent.OAuthTokenPath),
		ModelEntryID:          cloneStringPtr(agent.ModelEntryID),
		SelectedBy:            cloneStringPtr(agent.SelectedBy),
		SelectionReason:       cloneStringPtr(agent.SelectionReason),
		Responsibility:        cloneStringPtr(agent.Responsibility),
		Privacy:               cloneStringPtr(agent.Privacy),
		RequiredCapabilities:  append([]string(nil), agent.RequiredCapabilities...),
		PreferredCapabilities: append([]string(nil), agent.PreferredCapabilities...),
		IsolateWorkspace:      &isolate,
		TeamWorkspaceRoot:     strings.TrimSpace(opts.WorkspaceDir),
	}
	if workspaceDir != "" {
		input.WorkspaceDir = &workspaceDir
	}
	return tools.ExecuteAgent(input)
}

// buildBackupAgentPrompt implements the build backup agent prompt operation.
func buildBackupAgentPrompt(team Team, failure failedTeamAgent) string {
	agent := failure.Agent
	var b strings.Builder
	fmt.Fprintf(&b, "You are a backup agent for team %s (%s).\n\n", team.TeamID, team.Name)
	fmt.Fprintf(&b, "The original required lane failed and this task still needs correct completion.\n\n")
	fmt.Fprintf(&b, "Original agent: %s\n", agent.AgentID)
	if strings.TrimSpace(agent.Description) != "" {
		fmt.Fprintf(&b, "Original task: %s\n", strings.TrimSpace(agent.Description))
	}
	if strings.TrimSpace(failure.Message) != "" {
		fmt.Fprintf(&b, "Failure: %s\n", strings.TrimSpace(failure.Message))
	}
	if strings.TrimSpace(agent.ManifestFile) != "" {
		fmt.Fprintf(&b, "Failed manifest: %s\n", strings.TrimSpace(agent.ManifestFile))
	}
	if strings.TrimSpace(agent.OutputFile) != "" {
		fmt.Fprintf(&b, "Failed handoff/output: %s\n", strings.TrimSpace(agent.OutputFile))
	}
	fmt.Fprintf(&b, "\nRecover only this failed task. Reuse useful context from the failed manifest/output, avoid reverting teammate work, and finish with a concise summary of what is now covered.")
	return b.String()
}

// recordTeamRecoveryStart implements the record team recovery start operation.
func recordTeamRecoveryStart(registry *TeamRegistry, team Team, failure failedTeamAgent, backup *tools.AgentOutput) {
	if registry == nil || failure.Agent == nil || backup == nil {
		return
	}
	now := teamOrchestratorTimestamp()
	originalID := failure.Agent.AgentID
	taskID := teamTaskIDForAgent(team, originalID)
	attempt := recoveryAttemptCount(registry, team.TeamID, originalID) + 1
	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.RecoveryAttempts = append(orchestration.RecoveryAttempts, TeamRecoveryAttempt{
			OriginalAgentID: originalID,
			BackupAgentID:   backup.AgentID,
			TaskID:          taskID,
			Attempt:         attempt,
			Strategy:        "backup_agent",
			Status:          "running",
			StartedAt:       now,
		})
		upsertTeamTaskCoverage(orchestration, TeamTaskCoverage{
			TaskID:           taskID,
			Status:           "recovering",
			OriginalAgentID:  originalID,
			CoveredByAgentID: "",
			RecoveryAgentID:  backup.AgentID,
			Verification:     "pending",
		})
		appendTeamOrchestrationEvent(orchestration, "backup_agent_started", "backup agent started for failed lane", map[string]any{
			"original_agent_id": originalID,
			"backup_agent_id":   backup.AgentID,
			"task_id":           taskID,
			"attempt":           attempt,
		})
	})
}

// recordTeamRecoveryFailure implements the record team recovery failure operation.
func recordTeamRecoveryFailure(registry *TeamRegistry, team Team, failure failedTeamAgent, backupAgentID string, err error) {
	if registry == nil || failure.Agent == nil || err == nil {
		return
	}
	now := teamOrchestratorTimestamp()
	originalID := failure.Agent.AgentID
	taskID := teamTaskIDForAgent(team, originalID)
	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		orchestration.RecoveryAttempts = append(orchestration.RecoveryAttempts, TeamRecoveryAttempt{
			OriginalAgentID: originalID,
			BackupAgentID:   backupAgentID,
			TaskID:          taskID,
			Attempt:         recoveryAttemptCountInOrchestration(orchestration, originalID) + 1,
			Strategy:        "backup_agent",
			Status:          "failed",
			StartedAt:       now,
			CompletedAt:     now,
			Error:           err.Error(),
		})
		upsertTeamTaskCoverage(orchestration, TeamTaskCoverage{
			TaskID:          taskID,
			Status:          "uncovered",
			OriginalAgentID: originalID,
			RecoveryAgentID: backupAgentID,
			Verification:    "failed",
		})
		appendTeamOrchestrationEvent(orchestration, "backup_agent_failed", "backup agent could not be started", map[string]any{
			"original_agent_id": originalID,
			"task_id":           taskID,
			"error":             err.Error(),
		})
	})
}

// recordTeamRecoveryResults implements the record team recovery results operation.
func recordTeamRecoveryResults(registry *TeamRegistry, team Team, agents []*tools.AgentOutput) {
	if registry == nil {
		return
	}
	byID := map[string]*tools.AgentOutput{}
	for _, agent := range agents {
		if agent != nil {
			byID[agent.AgentID] = agent
		}
	}
	now := teamOrchestratorTimestamp()
	registry.UpdateOrchestration(team.TeamID, func(orchestration *TeamOrchestration) {
		for i := range orchestration.RecoveryAttempts {
			attempt := &orchestration.RecoveryAttempts[i]
			if strings.TrimSpace(attempt.BackupAgentID) == "" || attempt.Status == "completed" || attempt.Status == "failed" {
				continue
			}
			backup := byID[attempt.BackupAgentID]
			if backup == nil {
				continue
			}
			switch normalizeTeamAgentStatus(backup.Status) {
			case "completed":
				attempt.Status = "completed"
				attempt.CompletedAt = now
				upsertTeamTaskCoverage(orchestration, TeamTaskCoverage{
					TaskID:           attempt.TaskID,
					Status:           "covered",
					OriginalAgentID:  attempt.OriginalAgentID,
					CoveredByAgentID: attempt.BackupAgentID,
					RecoveryAgentID:  attempt.BackupAgentID,
					Verification:     "pending",
				})
				appendTeamOrchestrationEvent(orchestration, "backup_agent_completed", "backup agent covered failed lane", map[string]any{
					"original_agent_id": attempt.OriginalAgentID,
					"backup_agent_id":   attempt.BackupAgentID,
					"task_id":           attempt.TaskID,
				})
			case "failed":
				attempt.Status = "failed"
				attempt.CompletedAt = now
				if backup.Error != nil {
					attempt.Error = strings.TrimSpace(*backup.Error)
				}
				upsertTeamTaskCoverage(orchestration, TeamTaskCoverage{
					TaskID:          attempt.TaskID,
					Status:          "uncovered",
					OriginalAgentID: attempt.OriginalAgentID,
					RecoveryAgentID: attempt.BackupAgentID,
					Verification:    "failed",
				})
			}
		}
	})
}

// markTeamCoverageVerification implements the mark team coverage verification operation.
func markTeamCoverageVerification(registry *TeamRegistry, teamID string, verification *TeamVerificationResult) {
	if registry == nil || verification == nil {
		return
	}
	status := strings.TrimSpace(verification.Status)
	if status == "" {
		status = "skipped"
	}
	registry.UpdateOrchestration(teamID, func(orchestration *TeamOrchestration) {
		for i := range orchestration.TaskCoverage {
			if orchestration.TaskCoverage[i].Status == "covered" {
				orchestration.TaskCoverage[i].Verification = status
			}
		}
	})
}

// completedRecoveryAgentID implements the completed recovery agent id operation.
func completedRecoveryAgentID(registry *TeamRegistry, teamID, originalAgentID string) string {
	team, ok := registry.Get(teamID)
	if !ok || team.Orchestration == nil {
		return ""
	}
	for _, attempt := range team.Orchestration.RecoveryAttempts {
		if attempt.OriginalAgentID == originalAgentID && attempt.Status == "completed" && strings.TrimSpace(attempt.BackupAgentID) != "" {
			return attempt.BackupAgentID
		}
	}
	return ""
}

// completedRecoveryOriginals implements the completed recovery originals operation.
func completedRecoveryOriginals(registry *TeamRegistry, teamID string) map[string]struct{} {
	covered := map[string]struct{}{}
	team, ok := registry.Get(teamID)
	if !ok || team.Orchestration == nil {
		return covered
	}
	for _, attempt := range team.Orchestration.RecoveryAttempts {
		if attempt.Status == "completed" && strings.TrimSpace(attempt.OriginalAgentID) != "" {
			covered[attempt.OriginalAgentID] = struct{}{}
		}
	}
	return covered
}

// recoveryAttemptCount implements the recovery attempt count operation.
func recoveryAttemptCount(registry *TeamRegistry, teamID, originalAgentID string) int {
	team, ok := registry.Get(teamID)
	if !ok || team.Orchestration == nil {
		return 0
	}
	return recoveryAttemptCountInOrchestration(team.Orchestration, originalAgentID)
}

// recoveryAttemptCountInOrchestration implements the recovery attempt count in orchestration
// operation.
func recoveryAttemptCountInOrchestration(orchestration *TeamOrchestration, originalAgentID string) int {
	if orchestration == nil {
		return 0
	}
	count := 0
	for _, attempt := range orchestration.RecoveryAttempts {
		if attempt.OriginalAgentID == originalAgentID {
			count++
		}
	}
	return count
}

// upsertTeamTaskCoverage implements the upsert team task coverage operation.
func upsertTeamTaskCoverage(orchestration *TeamOrchestration, coverage TeamTaskCoverage) {
	if orchestration == nil {
		return
	}
	for i := range orchestration.TaskCoverage {
		current := &orchestration.TaskCoverage[i]
		if strings.TrimSpace(coverage.TaskID) != "" && current.TaskID == coverage.TaskID {
			*current = coverage
			return
		}
		if strings.TrimSpace(coverage.TaskID) == "" && current.OriginalAgentID == coverage.OriginalAgentID {
			*current = coverage
			return
		}
	}
	orchestration.TaskCoverage = append(orchestration.TaskCoverage, coverage)
}

// completedTeamAgents implements the completed team agents operation.
func completedTeamAgents(agents []*tools.AgentOutput) []*tools.AgentOutput {
	completed := make([]*tools.AgentOutput, 0, len(agents))
	for _, agent := range agents {
		if agent != nil && normalizeTeamAgentStatus(agent.Status) == "completed" {
			completed = append(completed, agent)
		}
	}
	sort.Slice(completed, func(i, j int) bool {
		return completed[i].AgentID < completed[j].AgentID
	})
	return completed
}

// failedTeamAgentMessages implements the failed team agent messages operation.
func failedTeamAgentMessages(failed []failedTeamAgent) []string {
	messages := make([]string, 0, len(failed))
	for _, failure := range failed {
		if strings.TrimSpace(failure.Message) != "" {
			messages = append(messages, failure.Message)
		}
	}
	return messages
}

// teamTaskIDForAgent implements the team task id for agent operation.
func teamTaskIDForAgent(team Team, agentID string) string {
	for i, id := range team.AgentIDs {
		if id == agentID && i < len(team.TaskIDs) {
			return team.TaskIDs[i]
		}
	}
	return ""
}

// strPtrOrNil implements the str ptr or nil operation.
func strPtrOrNil(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

// cloneStringPtr implements the clone string ptr operation.
func cloneStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := strings.TrimSpace(*value)
	if cloned == "" {
		return nil
	}
	return &cloned
}

type teamMergeResult struct {
	merged   []string
	skipped  []string
	warnings []string
}

// mergeTeamAgentWorktrees implements the merge team agent worktrees operation.
func mergeTeamAgentWorktrees(ctx context.Context, workspaceDir string, agents []*tools.AgentOutput) (teamMergeResult, error) {
	result := teamMergeResult{}
	for _, agent := range agents {
		if agent == nil {
			continue
		}
		mergePolicy := teamAgentMergePolicy(agent)
		if mergePolicy == "none" {
			result.skipped = append(result.skipped, fmt.Sprintf("%s: merge_policy=none (%s)", agent.AgentID, readOnlyTeamAgentReason(agent)))
			continue
		}
		branch := strings.TrimSpace(agent.WorkspaceBranch)
		if !agent.WorkspaceManaged || strings.TrimSpace(agent.WorkspaceDir) == "" || branch == "" {
			result.skipped = append(result.skipped, fmt.Sprintf("%s: no managed worktree branch", agent.AgentID))
			continue
		}
		parent := strings.TrimSpace(agent.WorkspaceRepo)
		if parent == "" {
			parent = strings.TrimSpace(workspaceDir)
		}
		if parent == "" {
			return result, fmt.Errorf("agent %s has no parent workspace for branch %s", agent.AgentID, branch)
		}
		commitHash, err := commitTeamAgentWorktreeChanges(ctx, agent.WorkspaceDir, agent.AgentID)
		if err != nil {
			return result, fmt.Errorf("agent %s branch %s: commit worktree changes: %w", agent.AgentID, branch, err)
		}
		if commitHash != "" {
			result.warnings = append(result.warnings, fmt.Sprintf("%s: committed worktree changes as %s", agent.AgentID, commitHash))
		}
		if mergePolicy == "auto" {
			hasDiff, err := teamAgentBranchHasDiff(ctx, parent, branch)
			if err != nil {
				return result, fmt.Errorf("agent %s branch %s: check branch diff: %w", agent.AgentID, branch, err)
			}
			if !hasDiff {
				result.skipped = append(result.skipped, fmt.Sprintf("%s: merge_policy=auto with no branch diff", agent.AgentID))
				continue
			}
		}
		if err := mergeTeamAgentBranch(ctx, parent, agent.WorkspaceDir, branch); err != nil {
			return result, fmt.Errorf("agent %s branch %s: %w", agent.AgentID, branch, err)
		}
		result.merged = append(result.merged, branch)
	}
	return result, nil
}

// teamAgentMergePolicy implements the team agent merge policy operation.
func teamAgentMergePolicy(agent *tools.AgentOutput) string {
	if agent == nil {
		return "auto"
	}
	if policy := normalizeTeamMergePolicy(optionalStringValue(agent.MergePolicy)); policy != "" {
		return policy
	}
	return "auto"
}

// isReadOnlyTeamAgent implements the is read only team agent operation.
func isReadOnlyTeamAgent(agent *tools.AgentOutput) bool {
	if agent == nil {
		return false
	}
	responsibility := strings.ToLower(strings.TrimSpace(optionalStringValue(agent.Responsibility)))
	subagentType := strings.ToLower(strings.TrimSpace(optionalStringValue(agent.SubagentType)))
	for _, value := range []string{responsibility, subagentType, strings.ToLower(strings.TrimSpace(agent.Name)), strings.ToLower(strings.TrimSpace(agent.Description))} {
		if value == "" {
			continue
		}
		if value == "review" || value == "qa" || value == "research" || value == "architecture" || value == "summary" || value == "plan" {
			return true
		}
		if strings.Contains(value, "review") ||
			strings.Contains(value, "qa") ||
			strings.Contains(value, "quality") ||
			strings.Contains(value, "research") ||
			strings.Contains(value, "analysis") ||
			strings.Contains(value, "architecture") ||
			strings.Contains(value, "summar") ||
			strings.Contains(value, "plan") ||
			strings.Contains(value, "inspect") ||
			strings.Contains(value, "audit") {
			return true
		}
	}
	return false
}

// readOnlyTeamAgentReason implements the read only team agent reason operation.
func readOnlyTeamAgentReason(agent *tools.AgentOutput) string {
	if agent == nil {
		return "read-only"
	}
	for _, value := range []string{
		optionalStringValue(agent.Responsibility),
		optionalStringValue(agent.SubagentType),
		agent.Name,
		agent.Description,
	} {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return "read-only"
}

// teamAgentBranchHasDiff implements the team agent branch has diff operation.
func teamAgentBranchHasDiff(ctx context.Context, parentDir, branch string) (bool, error) {
	if _, err := gitOutput(ctx, parentDir, "rev-parse", "--verify", branch); err != nil {
		return false, fmt.Errorf("branch does not exist: %w", err)
	}
	_, err := runCommand(ctx, parentDir, "git", "diff", "--quiet", "HEAD..."+branch)
	if err == nil {
		return false, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return true, nil
	}
	return false, err
}

// commitTeamAgentWorktreeChanges implements the commit team agent worktree changes operation.
func commitTeamAgentWorktreeChanges(ctx context.Context, worktreeDir, agentID string) (string, error) {
	worktreeDir = strings.TrimSpace(worktreeDir)
	if worktreeDir == "" {
		return "", fmt.Errorf("worktree path is empty")
	}
	if _, err := os.Stat(worktreeDir); err != nil {
		return "", fmt.Errorf("worktree unavailable: %w", err)
	}
	dirty, err := gitOutput(ctx, worktreeDir, "status", "--porcelain")
	if err != nil {
		return "", fmt.Errorf("check worktree status: %w", err)
	}
	if strings.TrimSpace(dirty) == "" {
		return "", nil
	}
	if _, err := gitOutput(ctx, worktreeDir, "add", "-A"); err != nil {
		return "", fmt.Errorf("stage worktree changes: %w", err)
	}
	_, diffErr := runCommand(ctx, worktreeDir, "git", "diff", "--cached", "--quiet")
	if diffErr == nil {
		return "", nil
	}
	var exitErr *exec.ExitError
	if !errors.As(diffErr, &exitErr) || exitErr.ExitCode() != 1 {
		return "", fmt.Errorf("check staged worktree diff: %w", diffErr)
	}
	message := fmt.Sprintf("chore: team agent %s", strings.TrimSpace(agentID))
	if strings.TrimSpace(agentID) == "" {
		message = "chore: team agent changes"
	}
	if _, err := gitOutput(ctx, worktreeDir,
		"-c", "user.name=TasteCode Team Agent",
		"-c", "user.email=tastecode-team-agent@local",
		"commit", "-m", message,
	); err != nil {
		return "", fmt.Errorf("commit staged worktree changes: %w", err)
	}
	if dirty, err := gitOutput(ctx, worktreeDir, "status", "--porcelain"); err != nil {
		return "", fmt.Errorf("check committed worktree status: %w", err)
	} else if strings.TrimSpace(dirty) != "" {
		return "", fmt.Errorf("worktree still has uncommitted changes after commit")
	}
	commitHash, err := gitOutput(ctx, worktreeDir, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read worktree commit hash: %w", err)
	}
	return strings.TrimSpace(commitHash), nil
}

// mergeTeamAgentBranch implements the merge team agent branch operation.
func mergeTeamAgentBranch(ctx context.Context, parentDir, worktreeDir, branch string) error {
	if _, err := os.Stat(worktreeDir); err != nil {
		return fmt.Errorf("worktree unavailable: %w", err)
	}
	if dirty, err := gitOutput(ctx, worktreeDir, "status", "--porcelain"); err != nil {
		return fmt.Errorf("check worktree status: %w", err)
	} else if strings.TrimSpace(dirty) != "" {
		return fmt.Errorf("worktree has uncommitted changes")
	}
	if dirty, err := gitOutput(ctx, parentDir, "status", "--porcelain"); err != nil {
		return fmt.Errorf("check parent status: %w", err)
	} else if strings.TrimSpace(dirty) != "" {
		return fmt.Errorf("parent workspace has uncommitted changes")
	}
	if _, err := gitOutput(ctx, parentDir, "rev-parse", "--verify", branch); err != nil {
		return fmt.Errorf("branch does not exist: %w", err)
	}
	if deletions, err := gitOutput(ctx, parentDir, "diff", "--diff-filter=D", "--name-only", "HEAD..."+branch); err != nil {
		return fmt.Errorf("check branch deletions: %w", err)
	} else if strings.TrimSpace(deletions) != "" {
		return fmt.Errorf("branch deletes files: %s", strings.Join(strings.Fields(deletions), ", "))
	}

	backups := snapshotOrchestratorOwnedFiles(parentDir)
	if _, err := gitOutput(ctx, parentDir, "merge", branch, "--no-ff", "--no-edit", "-m", fmt.Sprintf("chore: merge team agent (%s)", branch)); err != nil {
		return err
	}
	restored := restoreOrchestratorOwnedFiles(parentDir, backups)
	if len(restored) > 0 {
		args := append([]string{"add"}, restored...)
		if _, err := gitOutput(ctx, parentDir, args...); err != nil {
			return fmt.Errorf("stage restored orchestrator files: %w", err)
		}
		if _, err := gitOutput(ctx, parentDir, "commit", "--amend", "--no-edit"); err != nil {
			return fmt.Errorf("amend merge with restored orchestrator files: %w", err)
		}
	}
	return nil
}

type fileSnapshot struct {
	path   string
	data   []byte
	exists bool
}

// snapshotOrchestratorOwnedFiles implements the snapshot orchestrator owned files operation.
func snapshotOrchestratorOwnedFiles(parentDir string) []fileSnapshot {
	paths := []string{
		filepath.Join(".planning", "STATE.md"),
		filepath.Join(".planning", "ROADMAP.md"),
		filepath.Join(".tastecode", "settings.json"),
	}
	snapshots := make([]fileSnapshot, 0, len(paths))
	for _, rel := range paths {
		full := filepath.Join(parentDir, rel)
		data, err := os.ReadFile(full)
		snapshots = append(snapshots, fileSnapshot{
			path:   rel,
			data:   data,
			exists: err == nil,
		})
	}
	return snapshots
}

// restoreOrchestratorOwnedFiles implements the restore orchestrator owned files operation.
func restoreOrchestratorOwnedFiles(parentDir string, snapshots []fileSnapshot) []string {
	restored := []string{}
	for _, snapshot := range snapshots {
		full := filepath.Join(parentDir, snapshot.path)
		if !snapshot.exists {
			if _, err := os.Stat(full); err == nil {
				_ = os.Remove(full)
				restored = append(restored, snapshot.path)
			}
			continue
		}
		current, err := os.ReadFile(full)
		if err == nil && bytes.Equal(current, snapshot.data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0755); err == nil {
			if writeErr := os.WriteFile(full, snapshot.data, 0644); writeErr == nil {
				restored = append(restored, snapshot.path)
			}
		}
	}
	return restored
}

// runTeamPostMergeVerification implements the run team post merge verification operation.
func runTeamPostMergeVerification(ctx context.Context, workspaceDir string) *TeamVerificationResult {
	dir, command, args := discoverTeamVerificationCommand(workspaceDir)
	if command == "" {
		return &TeamVerificationResult{Status: "skipped", Error: "no safe verification command discovered"}
	}
	start := time.Now()
	output, err := runCommand(ctx, dir, command, args...)
	result := &TeamVerificationResult{
		Status:     "passed",
		Command:    strings.Join(append([]string{command}, args...), " "),
		Dir:        dir,
		DurationMS: time.Since(start).Milliseconds(),
		Stdout:     capLog(output.stdout),
		Stderr:     capLog(output.stderr),
	}
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			result.Status = "timeout"
		}
	}
	return result
}

// discoverTeamVerificationCommand implements the discover team verification command operation.
func discoverTeamVerificationCommand(workspaceDir string) (string, string, []string) {
	workspaceDir = strings.TrimSpace(workspaceDir)
	if workspaceDir == "" {
		return "", "", nil
	}
	if configured := configuredTeamPostMergeCommand(workspaceDir); configured != "" {
		return workspaceDir, "sh", []string{"-lc", configured}
	}
	if teamOrchestratorFileExists(filepath.Join(workspaceDir, "go", "go.mod")) {
		return filepath.Join(workspaceDir, "go"), "go", []string{"test", "./..."}
	}
	if teamOrchestratorFileExists(filepath.Join(workspaceDir, "go.mod")) {
		return workspaceDir, "go", []string{"test", "./..."}
	}
	if teamOrchestratorFileExists(filepath.Join(workspaceDir, "package.json")) {
		if teamOrchestratorFileExists(filepath.Join(workspaceDir, "pnpm-lock.yaml")) {
			return workspaceDir, "pnpm", []string{"test"}
		}
		if teamOrchestratorFileExists(filepath.Join(workspaceDir, "yarn.lock")) {
			return workspaceDir, "yarn", []string{"test"}
		}
		return workspaceDir, "npm", []string{"test"}
	}
	return "", "", nil
}

// configuredTeamPostMergeCommand implements the configured team post merge command operation.
func configuredTeamPostMergeCommand(workspaceDir string) string {
	data, err := os.ReadFile(filepath.Join(workspaceDir, ".tastecode", "settings.json"))
	if err != nil {
		return ""
	}
	var doc struct {
		TeamAgent struct {
			PostMergeCommands []string `json:"postMergeCommands"`
		} `json:"teamAgent"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return ""
	}
	commands := make([]string, 0, len(doc.TeamAgent.PostMergeCommands))
	for _, command := range doc.TeamAgent.PostMergeCommands {
		if command = strings.TrimSpace(command); command != "" {
			commands = append(commands, command)
		}
	}
	return strings.Join(commands, " && ")
}

// writeTeamOrchestrationReport implements the write team orchestration report operation.
func writeTeamOrchestrationReport(registry *TeamRegistry, team Team, agents []*tools.AgentOutput, mergeResult teamMergeResult, verification *TeamVerificationResult) (string, string, error) {
	if registry == nil || strings.TrimSpace(registry.storeDir) == "" {
		return "", "", fmt.Errorf("team registry store directory is unavailable")
	}
	if current, ok := registry.Get(team.TeamID); ok {
		team = current
	}
	agentResults := collectTeamAgentResultDetails(agents)
	summary := buildTeamCoordinationSummary(team, agentResults, mergeResult, verification)
	path := filepath.Join(registry.storeDir, team.TeamID+"-orchestration.md")
	var b strings.Builder
	fmt.Fprintf(&b, "# Team Orchestration\n\n")
	fmt.Fprintf(&b, "- team_id: %s\n", team.TeamID)
	fmt.Fprintf(&b, "- name: %s\n", team.Name)
	status := team.Status.String()
	if team.Orchestration != nil {
		orchestrationStatus := strings.TrimSpace(team.Orchestration.Status.String())
		if orchestrationStatus != "" {
			status = orchestrationStatus
		}
		// The synthesis report is written immediately before the registry is marked
		// completed. Render that final artifact as completed so the markdown report
		// agrees with the subsequent JSON/team status instead of preserving the
		// transient "synthesizing" state.
		if team.Orchestration.Status == TeamOrchestrationSynthesizing {
			status = TeamOrchestrationCompleted.String()
		}
	}
	fmt.Fprintf(&b, "- status: %s\n\n", status)
	fmt.Fprintf(&b, "## Coordination Summary\n\n%s\n\n", summary)
	fmt.Fprintf(&b, "## Lanes\n\n")
	for _, result := range agentResults {
		fmt.Fprintf(&b, "- %s (%s): %s", result.AgentID, result.Name, result.Status)
		if strings.TrimSpace(result.Branch) != "" {
			fmt.Fprintf(&b, " [%s]", result.Branch)
		}
		if result.Summary != "" {
			fmt.Fprintf(&b, " - %s", result.Summary)
		}
		if result.Blocker != "" {
			fmt.Fprintf(&b, " blocker=%s", result.Blocker)
		}
		fmt.Fprintf(&b, "\n")
	}
	fmt.Fprintf(&b, "\n## Agent Results\n\n")
	for _, result := range agentResults {
		fmt.Fprintf(&b, "### %s\n\n", result.DisplayName())
		if result.Detail != "" {
			fmt.Fprintf(&b, "%s\n\n", result.Detail)
			continue
		}
		if result.Summary != "" {
			fmt.Fprintf(&b, "%s\n\n", result.Summary)
			continue
		}
		fmt.Fprintf(&b, "%s\n\n", result.Status)
	}
	fmt.Fprintf(&b, "\n## Integration\n\n")
	fmt.Fprintf(&b, "- merged_branches: %s\n", strings.Join(mergeResult.merged, ", "))
	fmt.Fprintf(&b, "- skipped_branches: %s\n", strings.Join(mergeResult.skipped, ", "))
	if verification != nil {
		fmt.Fprintf(&b, "- verification: %s\n", verification.Status)
		if verification.Command != "" {
			fmt.Fprintf(&b, "- verification_command: %s\n", verification.Command)
		}
		if verification.Error != "" {
			fmt.Fprintf(&b, "- verification_error: %s\n", verification.Error)
		}
	}
	fmt.Fprintf(&b, "\n## Result\n\n%s\n", summary)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(path, []byte(b.String()), 0644); err != nil {
		return "", "", err
	}
	return path, summary, nil
}

type teamAgentResultDetail struct {
	AgentID string
	Name    string
	Status  string
	Summary string
	Detail  string
	Blocker string
	Branch  string
}

// teamAgentResultDetail.DisplayName implements the display name operation for the
// teamAgentResultDetail receiver.
func (r teamAgentResultDetail) DisplayName() string {
	if strings.TrimSpace(r.Name) != "" {
		return strings.TrimSpace(r.Name)
	}
	if strings.TrimSpace(r.AgentID) != "" {
		return strings.TrimSpace(r.AgentID)
	}
	return "agent"
}

// collectTeamAgentResultDetails implements the collect team agent result details operation.
func collectTeamAgentResultDetails(agents []*tools.AgentOutput) []teamAgentResultDetail {
	results := make([]teamAgentResultDetail, 0, len(agents))
	for _, agent := range agents {
		if agent == nil {
			continue
		}
		summary := loadAgentResultSummary(agent)
		if summary == "" {
			summary = strings.TrimSpace(agent.CurrentActivity)
		}
		detail := loadAgentResultDetail(agent)
		blocker := ""
		if agent.CurrentBlocker != nil {
			blocker = strings.TrimSpace(agent.CurrentBlocker.Class)
		}
		results = append(results, teamAgentResultDetail{
			AgentID: strings.TrimSpace(agent.AgentID),
			Name:    strings.TrimSpace(agent.Name),
			Status:  normalizeTeamAgentStatus(agent.Status),
			Summary: summary,
			Detail:  detail,
			Blocker: blocker,
			Branch:  strings.TrimSpace(agent.WorkspaceBranch),
		})
	}
	return results
}

// buildTeamCoordinationSummary implements the build team coordination summary operation.
func buildTeamCoordinationSummary(team Team, results []teamAgentResultDetail, mergeResult teamMergeResult, verification *TeamVerificationResult) string {
	var b strings.Builder
	name := strings.TrimSpace(team.Name)
	if name == "" {
		name = strings.TrimSpace(team.TeamID)
	}
	if name == "" {
		name = "team"
	}
	completed, failed := 0, 0
	for _, result := range results {
		switch result.Status {
		case "completed":
			completed++
		case "failed":
			failed++
		}
	}
	if failed == 0 {
		fmt.Fprintf(&b, "Completed coordination for %s: all %d lane(s) finished.", name, len(results))
	} else {
		fmt.Fprintf(&b, "Completed coordination for %s: %d/%d lane(s) finished and %d failed.", name, completed, len(results), failed)
	}
	fmt.Fprintf(&b, "\n\nSubagent results:\n")
	for _, result := range results {
		detail := firstNonEmptyTeamString(result.Detail, result.Summary, result.Status)
		detail = normalizeTeamReportText(detail)
		if detail == "" {
			detail = result.Status
		}
		fmt.Fprintf(&b, "\n### %s\n\n%s", result.DisplayName(), detail)
		if result.Blocker != "" {
			fmt.Fprintf(&b, "\n\nBlocker: %s", result.Blocker)
		}
		fmt.Fprintf(&b, "\n")
	}
	integration := teamIntegrationSummary(mergeResult, verification)
	if integration != "" {
		fmt.Fprintf(&b, "\nIntegration and verification:\n%s\n", integration)
	}
	return strings.TrimSpace(b.String())
}

// firstNonEmptyTeamString implements the first non empty team string operation.
func firstNonEmptyTeamString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// teamIntegrationSummary implements the team integration summary operation.
func teamIntegrationSummary(mergeResult teamMergeResult, verification *TeamVerificationResult) string {
	parts := []string{}
	if len(mergeResult.merged) > 0 {
		parts = append(parts, fmt.Sprintf("- Merged %d managed branch(es): %s.", len(mergeResult.merged), strings.Join(mergeResult.merged, ", ")))
	} else if len(mergeResult.skipped) > 0 {
		parts = append(parts, "- No managed branches were merged.")
	}
	if len(mergeResult.skipped) > 0 {
		parts = append(parts, fmt.Sprintf("- Skipped %d branch(es): %s.", len(mergeResult.skipped), strings.Join(mergeResult.skipped, "; ")))
	}
	if verification != nil && strings.TrimSpace(verification.Status) != "" {
		line := fmt.Sprintf("- Verification %s.", strings.TrimSpace(verification.Status))
		if strings.TrimSpace(verification.Command) != "" {
			line = fmt.Sprintf("- Verification %s with `%s`.", strings.TrimSpace(verification.Status), strings.TrimSpace(verification.Command))
		}
		if strings.TrimSpace(verification.Error) != "" {
			line += " " + normalizeTeamReportText(verification.Error)
		}
		parts = append(parts, line)
	}
	return strings.Join(parts, "\n")
}

// loadAgentResultDetail implements the load agent result detail operation.
func loadAgentResultDetail(agent *tools.AgentOutput) string {
	if agent == nil {
		return ""
	}
	outputFile := strings.TrimSpace(agent.OutputFile)
	if outputFile == "" {
		return ""
	}
	data, err := os.ReadFile(outputFile)
	if err != nil {
		return ""
	}
	text := extractAgentResultText(string(data))
	return normalizeTeamReportText(text)
}

// extractAgentResultText implements the extract agent result text operation.
func extractAgentResultText(text string) string {
	marker := "## Result"
	idx := strings.LastIndex(text, marker)
	if idx >= 0 {
		text = text[idx+len(marker):]
	}
	text = strings.TrimSpace(strings.TrimLeft(text, "#\r\n \t"))
	return text
}

// normalizeTeamReportText implements the normalize team report text operation.
func normalizeTeamReportText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	cleaned := make([]string, 0, len(lines))
	blank := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			if !blank && len(cleaned) > 0 {
				cleaned = append(cleaned, "")
				blank = true
			}
			continue
		}
		cleaned = append(cleaned, line)
		blank = false
	}
	text = strings.TrimSpace(strings.Join(cleaned, "\n"))
	return text
}

type commandOutput struct {
	stdout string
	stderr string
}

// gitOutput implements the git output operation.
func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	output, err := runCommand(ctx, dir, "git", args...)
	if strings.TrimSpace(output.stderr) != "" && err != nil {
		return output.stdout, fmt.Errorf("%w: %s", err, strings.TrimSpace(output.stderr))
	}
	return output.stdout, err
}

// runCommand implements the run command operation.
func runCommand(parent context.Context, dir, name string, args ...string) (commandOutput, error) {
	ctx, cancel := context.WithTimeout(parent, teamOrchestratorCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return commandOutput{stdout: stdout.String(), stderr: stderr.String()}, err
}

// markTeamOrchestrationFailed implements the mark team orchestration failed operation.
func markTeamOrchestrationFailed(registry *TeamRegistry, teamID, msg string, publishers ...TeamMonitorPublisher) {
	if registry == nil {
		return
	}
	team, ok := registry.UpdateOrchestration(teamID, func(orchestration *TeamOrchestration) {
		orchestration.Status = TeamOrchestrationFailed
		orchestration.CompletedAt = teamOrchestratorTimestamp()
		orchestration.CurrentActivity = "coordination failed"
		orchestration.Error = strings.TrimSpace(msg)
		appendTeamOrchestrationEvent(orchestration, "failed", orchestration.Error, nil)
	})
	if ok {
		recordTeamOrchestrationWorkLedgerEvent(team, "team.orchestration.failed", strings.TrimSpace(msg))
		var publisher TeamMonitorPublisher
		if len(publishers) > 0 {
			publisher = publishers[0]
		}
		publishTeamOrchestrationMonitorUpdate(publisher, TeamMonitorEventTeamSummaryUpdated, team)
		publishTeamOrchestrationMonitorUpdate(publisher, TeamMonitorEventTeamFailed, team)
	}
}

// publishTeamOrchestrationMonitorUpdate publishes a team-level orchestration snapshot for live workforce streams.
func publishTeamOrchestrationMonitorUpdate(publisher TeamMonitorPublisher, eventType string, team Team) {
	if publisher == nil || strings.TrimSpace(team.TeamID) == "" {
		return
	}
	payload := map[string]any{
		"name":          team.Name,
		"status":        team.Status.String(),
		"task_ids":      append([]string(nil), team.TaskIDs...),
		"agent_ids":     append([]string(nil), team.AgentIDs...),
		"agent_count":   len(team.AgentIDs),
		"orchestration": buildTeamOrchestrationSnapshot(team.Orchestration),
	}
	if team.Orchestration != nil {
		payload["orchestration_status"] = team.Orchestration.Status.String()
		payload["activity"] = team.Orchestration.CurrentActivity
		payload["result_summary"] = team.Orchestration.ResultSummary
		payload["result_file"] = team.Orchestration.ResultFile
		payload["error"] = team.Orchestration.Error
	}
	publishTeamMonitorEvent(publisher, TeamMonitorEvent{
		Type:    eventType,
		TeamID:  team.TeamID,
		Payload: payload,
	})
}

// recordTeamOrchestrationWorkLedgerEvent implements the record team orchestration work ledger
// event operation.
func recordTeamOrchestrationWorkLedgerEvent(team Team, eventType, message string) {
	workspaceRoot := ""
	data := map[string]any{
		"name":        team.Name,
		"task_count":  len(team.TaskIDs),
		"agent_count": len(team.AgentIDs),
		"task_ids":    append([]string(nil), team.TaskIDs...),
		"agent_ids":   append([]string(nil), team.AgentIDs...),
	}
	if team.Orchestration != nil {
		workspaceRoot = strings.TrimSpace(team.Orchestration.WorkspaceDir)
		data["orchestration_status"] = team.Orchestration.Status.String()
		data["orchestration_activity"] = team.Orchestration.CurrentActivity
		data["orchestration_error"] = team.Orchestration.Error
		data["orchestration_result_summary"] = team.Orchestration.ResultSummary
		data["orchestration_workspace_dir"] = team.Orchestration.WorkspaceDir
	}
	_, _ = workledger.Append(workledger.Event{
		Type:          eventType,
		WorkspaceRoot: workspaceRoot,
		TeamID:        team.TeamID,
		Status:        team.Status.String(),
		Message:       message,
		Data:          data,
	})
}

// appendTeamOrchestrationEvent implements the append team orchestration event operation.
func appendTeamOrchestrationEvent(orchestration *TeamOrchestration, name, detail string, data map[string]any) {
	if orchestration == nil {
		return
	}
	orchestration.Events = append(orchestration.Events, TeamOrchestrationEvent{
		Name:   strings.TrimSpace(name),
		At:     teamOrchestratorTimestamp(),
		Detail: strings.TrimSpace(detail),
		Data:   data,
	})
	if len(orchestration.Events) > 50 {
		orchestration.Events = append([]TeamOrchestrationEvent(nil), orchestration.Events[len(orchestration.Events)-50:]...)
	}
}

// appendUniqueStrings implements the append unique strings operation.
func appendUniqueStrings(existing []string, values []string) []string {
	seen := make(map[string]struct{}, len(existing)+len(values))
	out := make([]string, 0, len(existing)+len(values))
	for _, value := range append(existing, values...) {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

// capLog implements the cap log operation.
func capLog(text string) string {
	text = strings.TrimSpace(text)
	if len(text) <= teamOrchestratorLogLimit {
		return text
	}
	return text[:teamOrchestratorLogLimit] + "\n...[truncated]"
}

// teamOrchestratorFileExists implements the team orchestrator file exists operation.
func teamOrchestratorFileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// teamOrchestratorTimestamp implements the team orchestrator timestamp operation.
func teamOrchestratorTimestamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}
