package runtime

import (
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

type teamAgentSnapshot struct {
	AgentID          string                       `json:"agent_id"`
	Name             string                       `json:"name,omitempty"`
	Status           string                       `json:"status"`
	OutputFile       string                       `json:"output_file,omitempty"`
	ManifestFile     string                       `json:"manifest_file,omitempty"`
	Responsibility   *string                      `json:"responsibility,omitempty"`
	Privacy          *string                      `json:"privacy,omitempty"`
	ModelEntryID     *string                      `json:"model_entry_id,omitempty"`
	Model            *string                      `json:"model,omitempty"`
	Provider         *string                      `json:"provider,omitempty"`
	BaseURL          *string                      `json:"base_url,omitempty"`
	SelectedBy       *string                      `json:"selected_by,omitempty"`
	SelectionReason  *string                      `json:"selection_reason,omitempty"`
	FallbackChain    []string                     `json:"fallback_chain,omitempty"`
	FallbackAttempts []tools.AgentFallbackAttempt `json:"fallback_attempts,omitempty"`
	WorkspaceDir     string                       `json:"workspace_dir,omitempty"`
	WorkspaceMode    string                       `json:"workspace_mode,omitempty"`
	WorkspaceRepo    string                       `json:"workspace_repo,omitempty"`
	WorkspaceBranch  string                       `json:"workspace_branch,omitempty"`
	WorkspaceManaged bool                         `json:"workspace_managed,omitempty"`
	WorkspaceNote    *string                      `json:"workspace_note,omitempty"`
	StartedAt        *string                      `json:"started_at,omitempty"`
	CompletedAt      *string                      `json:"completed_at,omitempty"`
	CurrentActivity  string                       `json:"current_activity,omitempty"`
	DerivedState     string                       `json:"derived_state,omitempty"`
	Error            *string                      `json:"error,omitempty"`
	CurrentBlocker   *tools.LaneEventBlocker      `json:"current_blocker,omitempty"`
}

type teamStatusSummary struct {
	Total     int `json:"total"`
	Running   int `json:"running"`
	Completed int `json:"completed"`
	Failed    int `json:"failed"`
	Unknown   int `json:"unknown"`
}

type teamStatusSnapshot struct {
	TeamID     string              `json:"team_id"`
	Name       string              `json:"name"`
	Status     string              `json:"status"`
	TaskCount  int                 `json:"task_count"`
	TaskIDs    []string            `json:"task_ids"`
	AgentCount int                 `json:"agent_count"`
	AgentIDs   []string            `json:"agent_ids"`
	Agents     []teamAgentSnapshot `json:"agents"`
	Summary    teamStatusSummary   `json:"summary"`
	CreatedAt  uint64              `json:"created_at"`
	UpdatedAt  uint64              `json:"updated_at"`
	Warnings   []string            `json:"warnings,omitempty"`
}

func buildTeamStatusSnapshot(team Team) teamStatusSnapshot {
	agents := make([]teamAgentSnapshot, 0, len(team.AgentIDs))
	warnings := []string{}
	summary := teamStatusSummary{Total: len(team.AgentIDs)}

	for _, agentID := range team.AgentIDs {
		agent, err := tools.LoadAgentManifest(agentID)
		if err != nil {
			summary.Unknown++
			agents = append(agents, teamAgentSnapshot{
				AgentID: agentID,
				Status:  "unknown",
				Error:   strPtr(fmt.Sprintf("%v", err)),
			})
			warnings = append(warnings, fmt.Sprintf("agent %s manifest unavailable: %v", agentID, err))
			continue
		}
		status := strings.TrimSpace(agent.Status)
		if status == "" {
			status = "unknown"
		}
		switch status {
		case "completed":
			summary.Completed++
		case "failed":
			summary.Failed++
		case "running":
			summary.Running++
		default:
			summary.Unknown++
		}
		agents = append(agents, teamAgentSnapshot{
			AgentID:          agent.AgentID,
			Name:             agent.Name,
			Status:           status,
			OutputFile:       agent.OutputFile,
			ManifestFile:     agent.ManifestFile,
			Responsibility:   agent.Responsibility,
			Privacy:          agent.Privacy,
			ModelEntryID:     agent.ModelEntryID,
			Model:            agent.Model,
			Provider:         agent.Provider,
			BaseURL:          agent.BaseURL,
			SelectedBy:       agent.SelectedBy,
			SelectionReason:  agent.SelectionReason,
			FallbackChain:    append([]string(nil), agent.FallbackChain...),
			FallbackAttempts: append([]tools.AgentFallbackAttempt(nil), agent.FallbackAttempts...),
			WorkspaceDir:     agent.WorkspaceDir,
			WorkspaceMode:    agent.WorkspaceMode,
			WorkspaceRepo:    agent.WorkspaceRepo,
			WorkspaceBranch:  agent.WorkspaceBranch,
			WorkspaceManaged: agent.WorkspaceManaged,
			WorkspaceNote:    agent.WorkspaceNote,
			StartedAt:        agent.StartedAt,
			CompletedAt:      agent.CompletedAt,
			CurrentActivity:  agent.CurrentActivity,
			DerivedState:     agent.DerivedState,
			Error:            agent.Error,
			CurrentBlocker:   agent.CurrentBlocker,
		})
	}

	status := aggregateTeamStatus(team.Status, summary)
	return teamStatusSnapshot{
		TeamID:     team.TeamID,
		Name:       team.Name,
		Status:     status.String(),
		TaskCount:  len(team.TaskIDs),
		TaskIDs:    append([]string(nil), team.TaskIDs...),
		AgentCount: len(team.AgentIDs),
		AgentIDs:   append([]string(nil), team.AgentIDs...),
		Agents:     agents,
		Summary:    summary,
		CreatedAt:  team.CreatedAt,
		UpdatedAt:  team.UpdatedAt,
		Warnings:   warnings,
	}
}

func aggregateTeamStatus(current TeamStatus, summary teamStatusSummary) TeamStatus {
	if current == TeamDeleted {
		return TeamDeleted
	}
	if summary.Total == 0 {
		return current
	}
	if summary.Failed > 0 || summary.Unknown > 0 {
		return TeamFailed
	}
	if summary.Completed == summary.Total {
		return TeamCompleted
	}
	return TeamRunning
}
