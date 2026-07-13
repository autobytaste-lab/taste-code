// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Built-in team lifecycle and cron registry handlers.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// handleTeamGetBuiltin returns a team status snapshot with aggregated agent lane state.
func handleTeamGetBuiltin(input string) (string, error) {
	var params struct {
		TeamID                   string `json:"team_id"`
		IncludeFullConversation  bool   `json:"include_full_conversation"`
		IncludeResultDetail      bool   `json:"include_result_detail"`
		MaxResultDetailChars     int    `json:"max_result_detail_chars"`
		MaxFullConversationLines int    `json:"max_full_conversation_lines"`
		MaxLaneEvents            int    `json:"max_lane_events"`
		MaxOrchestrationEvents   int    `json:"max_orchestration_events"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || strings.TrimSpace(params.TeamID) == "" {
		return "", fmt.Errorf("team_get requires team_id")
	}
	team, ok := defaultTeamRegistry.Get(params.TeamID)
	if !ok {
		return "", fmt.Errorf("team not found: %s", params.TeamID)
	}
	snapshot := buildTeamStatusSnapshotWithOptions(team, teamStatusSnapshotOptions{
		IncludeFullConversation:  params.IncludeFullConversation,
		IncludeResultDetail:      params.IncludeResultDetail,
		MaxResultDetailChars:     params.MaxResultDetailChars,
		MaxFullConversationLines: params.MaxFullConversationLines,
		MaxLaneEvents:            params.MaxLaneEvents,
		MaxOrchestrationEvents:   params.MaxOrchestrationEvents,
	})
	logger.Default().Debug("team_get snapshot built", "team_id", team.TeamID, "status", snapshot.Status, "agent_count", snapshot.AgentCount, "running", snapshot.Summary.Running, "completed", snapshot.Summary.Completed, "failed", snapshot.Summary.Failed, "unknown", snapshot.Summary.Unknown, "warning_count", len(snapshot.Warnings))
	status := TeamCreated
	switch snapshot.Status {
	case TeamRunning.String():
		status = TeamRunning
	case TeamCompleted.String():
		status = TeamCompleted
	case TeamFailed.String():
		status = TeamFailed
	case TeamDeleted.String():
		status = TeamDeleted
	}
	if updated, ok := defaultTeamRegistry.UpdateStatus(team.TeamID, status); ok {
		snapshot.UpdatedAt = updated.UpdatedAt
	}
	return toJSON(snapshot)
}

// handleTeamListBuiltin returns all teams with aggregate status for each team.
func handleTeamListBuiltin() (string, error) {
	teams := defaultTeamRegistry.List()
	logger.Default().Debug("team_list snapshot requested", "team_count", len(teams))
	snapshots := make([]teamStatusSnapshot, 0, len(teams))
	for _, team := range teams {
		snapshot := buildTeamStatusSnapshot(team)
		status := TeamCreated
		switch snapshot.Status {
		case TeamRunning.String():
			status = TeamRunning
		case TeamCompleted.String():
			status = TeamCompleted
		case TeamFailed.String():
			status = TeamFailed
		case TeamDeleted.String():
			status = TeamDeleted
		}
		if updated, ok := defaultTeamRegistry.UpdateStatus(team.TeamID, status); ok {
			snapshot.UpdatedAt = updated.UpdatedAt
		}
		snapshots = append(snapshots, snapshot)
	}
	result, _ := toJSON(map[string]interface{}{
		"teams": snapshots,
		"count": len(snapshots),
	})
	return result, nil
}

// DeleteTeam cancels and deletes a team using the same implementation as the team_delete tool.
func DeleteTeam(input string) (string, error) {
	return handleTeamDeleteBuiltin(input)
}

// handleTeamDeleteBuiltin handles team deletion.
func handleTeamDeleteBuiltin(input string) (string, error) {
	var params struct {
		TeamID           string `json:"team_id"`
		DeleteAgentFiles bool   `json:"delete_agent_files"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TeamID == "" {
		return "", fmt.Errorf("team_delete requires team_id")
	}
	team, err := defaultTeamRegistry.Delete(params.TeamID)
	if err != nil {
		return "", err
	}
	logger.Default().Debug("team_delete requested", "team_id", team.TeamID, "name", team.Name, "agent_count", len(team.AgentIDs))
	orchestratorCancelled := cancelTeamOrchestrator(team.TeamID)
	cancelledAgents := tools.CancelAgents(team.AgentIDs)
	cleanupWarnings := cleanupTeamManagedWorktrees(team)
	if params.DeleteAgentFiles {
		cleanupWarnings = append(cleanupWarnings, cleanupTeamAgentFiles(team)...)
	}
	if len(cleanupWarnings) > 0 {
		logger.Default().Debug("team_delete cleanup warnings", "team_id", team.TeamID, "warnings", cleanupWarnings)
	}
	recordTeamWorkLedgerEventWithData(team, "", "team.deleted", "team deleted", map[string]any{
		"orchestrator_cancelled": orchestratorCancelled,
		"cancelled_agent_count":  cancelledAgents,
		"agent_files_deleted":    params.DeleteAgentFiles,
		"warnings":               append([]string(nil), cleanupWarnings...),
	})
	result, _ := toJSON(map[string]interface{}{
		"team_id":                team.TeamID,
		"name":                   team.Name,
		"status":                 "deleted",
		"message":                "Team deleted",
		"orchestrator_cancelled": orchestratorCancelled,
		"cancelled_agent_count":  cancelledAgents,
		"agent_files_deleted":    params.DeleteAgentFiles,
		"warnings":               cleanupWarnings,
	})
	return result, nil
}

// handleTeamOrchestrateBuiltin implements the handle team orchestrate builtin operation.
func handleTeamOrchestrateBuiltin(input string) (string, error) {
	var params struct {
		TeamID       string `json:"team_id"`
		WorkspaceDir string `json:"workspace_dir"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || strings.TrimSpace(params.TeamID) == "" {
		return "", fmt.Errorf("team_orchestrate requires team_id")
	}
	team, ok := defaultTeamRegistry.Get(params.TeamID)
	if !ok {
		return "", fmt.Errorf("team not found: %s", params.TeamID)
	}
	if team.Orchestration != nil && team.Orchestration.Status.IsActive() && activeTeamOrchestratorRegistered(team.TeamID) {
		return toJSON(buildTeamStatusSnapshot(team))
	}
	workspaceDir := strings.TrimSpace(params.WorkspaceDir)
	if workspaceDir == "" && team.Orchestration != nil {
		workspaceDir = strings.TrimSpace(team.Orchestration.WorkspaceDir)
	}
	if workspaceDir == "" {
		workspaceDir = resolvedTeamWorkspaceDir("", nil)
	}
	startTeamOrchestrator(defaultTeamRegistry, team, teamOrchestratorOptions{
		WorkspaceDir: workspaceDir,
		Enabled:      true,
	})
	if updated, ok := defaultTeamRegistry.Get(team.TeamID); ok {
		team = updated
	}
	return toJSON(buildTeamStatusSnapshot(team))
}

// handleTeamCleanupBuiltin implements the handle team cleanup builtin operation.
func handleTeamCleanupBuiltin(input string) (string, error) {
	var params struct {
		TeamID           string `json:"team_id"`
		DeleteAgentFiles bool   `json:"delete_agent_files"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || strings.TrimSpace(params.TeamID) == "" {
		return "", fmt.Errorf("team_cleanup requires team_id")
	}
	team, ok := defaultTeamRegistry.Get(params.TeamID)
	if !ok {
		return "", fmt.Errorf("team not found: %s", params.TeamID)
	}
	warnings := cleanupTeamManagedWorktrees(team)
	if params.DeleteAgentFiles {
		warnings = append(warnings, cleanupTeamAgentFiles(team)...)
	}
	recordTeamWorkLedgerEventWithData(team, "", "team.cleaned", "team cleanup completed", map[string]any{
		"agent_files_deleted": params.DeleteAgentFiles,
		"warnings":            append([]string(nil), warnings...),
	})
	return toJSON(map[string]any{
		"team_id":             team.TeamID,
		"name":                team.Name,
		"status":              team.Status.String(),
		"agent_files_deleted": params.DeleteAgentFiles,
		"warnings":            warnings,
	})
}

// handleCronCreateBuiltin handles cron job creation.
func handleCronCreateBuiltin(input string) (string, error) {
	var params struct {
		Schedule    string `json:"schedule"`
		Prompt      string `json:"prompt"`
		Description string `json:"description,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid cron_create input: %w", err)
	}
	if params.Schedule == "" || params.Prompt == "" {
		return "", fmt.Errorf("cron_create requires schedule and prompt")
	}
	var description *string
	if params.Description != "" {
		description = &params.Description
	}
	entry := defaultCronRegistry.Create(params.Schedule, params.Prompt, description)
	result, _ := toJSON(map[string]interface{}{
		"cron_id":     entry.CronID,
		"schedule":    entry.Schedule,
		"prompt":      entry.Prompt,
		"description": entry.Description,
		"enabled":     entry.Enabled,
		"created_at":  entry.CreatedAt,
	})
	return result, nil
}

// handleCronDeleteBuiltin handles cron job deletion.
func handleCronDeleteBuiltin(input string) (string, error) {
	var params struct {
		CronID string `json:"cron_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.CronID == "" {
		return "", fmt.Errorf("cron_delete requires cron_id")
	}
	entry, err := defaultCronRegistry.Delete(params.CronID)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(map[string]interface{}{
		"cron_id":  entry.CronID,
		"schedule": entry.Schedule,
		"status":   "deleted",
		"message":  "Cron entry removed",
	})
	return result, nil
}

// handleCronListBuiltin lists all cron jobs.
func handleCronListBuiltin() (string, error) {
	entries := defaultCronRegistry.List(false)
	crons := make([]map[string]interface{}, 0, len(entries))
	for _, entry := range entries {
		crons = append(crons, map[string]interface{}{
			"cron_id":     entry.CronID,
			"schedule":    entry.Schedule,
			"prompt":      entry.Prompt,
			"description": entry.Description,
			"enabled":     entry.Enabled,
			"run_count":   entry.RunCount,
			"last_run_at": entry.LastRunAt,
			"created_at":  entry.CreatedAt,
		})
	}
	result, _ := toJSON(map[string]interface{}{
		"crons": crons,
		"count": len(crons),
	})
	return result, nil
}
