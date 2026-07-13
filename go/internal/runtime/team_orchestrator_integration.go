// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Team worktree integration, verification, and coordination reporting.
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
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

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
