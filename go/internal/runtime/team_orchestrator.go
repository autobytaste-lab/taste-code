// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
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
