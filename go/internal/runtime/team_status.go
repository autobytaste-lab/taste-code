package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

type teamAgentConversationLine struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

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
	Conversation     []teamAgentConversationLine  `json:"conversation,omitempty"`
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
	logger.Default().Debug("team_status snapshot building",
		"team_id", team.TeamID,
		"name", team.Name,
		"stored_status", team.Status.String(),
		"task_count", len(team.TaskIDs),
		"agent_count", len(team.AgentIDs),
	)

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
			logger.Default().Debug("team_status agent manifest unavailable",
				"team_id", team.TeamID,
				"agent_id", agentID,
				"error", err.Error(),
			)
			continue
		}
		status := normalizeTeamAgentStatus(agent.Status)
		if status == "" {
			status = "unknown"
		}
		switch status {
		case "completed":
			summary.Completed++
		case "failed":
			summary.Failed++
		case "running", "working", "created", "pending", "queued", "in_progress", "active":
			summary.Running++
		default:
			summary.Unknown++
		}
		conversation := loadAgentConversationPreview(agent)
		logger.Default().Debug("team_status agent snapshot",
			"team_id", team.TeamID,
			"agent_id", agent.AgentID,
			"name", agent.Name,
			"raw_status", agent.Status,
			"normalized_status", status,
			"derived_state", agent.DerivedState,
			"current_activity", agent.CurrentActivity,
			"manifest_file", agent.ManifestFile,
			"output_file", agent.OutputFile,
			"workspace_dir", agent.WorkspaceDir,
			"workspace_mode", agent.WorkspaceMode,
			"conversation_lines", len(conversation),
			"has_error", agent.Error != nil && strings.TrimSpace(*agent.Error) != "",
			"has_blocker", agent.CurrentBlocker != nil,
		)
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
			Conversation:     conversation,
		})
	}

	status := aggregateTeamStatus(team.Status, summary)
	logger.Default().Debug("team_status snapshot built",
		"team_id", team.TeamID,
		"stored_status", team.Status.String(),
		"aggregate_status", status.String(),
		"total", summary.Total,
		"running", summary.Running,
		"completed", summary.Completed,
		"failed", summary.Failed,
		"unknown", summary.Unknown,
		"warning_count", len(warnings),
	)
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

func loadAgentConversationPreview(agent *tools.AgentOutput) []teamAgentConversationLine {
	if agent == nil || strings.TrimSpace(agent.ManifestFile) == "" || strings.TrimSpace(agent.AgentID) == "" {
		logger.Default().Debug("team_status conversation preview skipped",
			"agent_nil", agent == nil,
		)
		return nil
	}
	sessionPath := filepath.Join(filepath.Dir(agent.ManifestFile), agent.AgentID+".session.jsonl")
	agentSession, err := session.LoadFromPath(sessionPath)
	if err != nil || agentSession == nil {
		if err != nil {
			logger.Default().Debug("team_status conversation session unavailable",
				"agent_id", agent.AgentID,
				"session_path", sessionPath,
				"error", err.Error(),
			)
		}
		return loadAgentLiveConversationPreview(agent)
	}
	const maxLines = 6
	lines := make([]teamAgentConversationLine, 0, maxLines)
	for i := len(agentSession.Messages) - 1; i >= 0 && len(lines) < maxLines; i-- {
		msg := agentSession.Messages[i]
		text := strings.TrimSpace(msg.TextContent())
		if text == "" {
			continue
		}
		role := strings.TrimSpace(string(msg.Role))
		if role == "" {
			role = "message"
		}
		lines = append(lines, teamAgentConversationLine{
			Role: role,
			Text: compactAgentConversationText(text),
		})
	}
	for left, right := 0, len(lines)-1; left < right; left, right = left+1, right-1 {
		lines[left], lines[right] = lines[right], lines[left]
	}
	if len(lines) == 0 {
		logger.Default().Debug("team_status conversation session empty",
			"agent_id", agent.AgentID,
			"session_path", sessionPath,
			"message_count", len(agentSession.Messages),
		)
		return loadAgentLiveConversationPreview(agent)
	}
	logger.Default().Debug("team_status conversation loaded from session",
		"agent_id", agent.AgentID,
		"session_path", sessionPath,
		"message_count", len(agentSession.Messages),
		"preview_lines", len(lines),
	)
	return lines
}

func loadAgentLiveConversationPreview(agent *tools.AgentOutput) []teamAgentConversationLine {
	if agent == nil || strings.TrimSpace(agent.ManifestFile) == "" || strings.TrimSpace(agent.AgentID) == "" {
		return nil
	}
	path := filepath.Join(filepath.Dir(agent.ManifestFile), agent.AgentID+".conversation.json")
	data, err := os.ReadFile(path)
	if err != nil {
		logger.Default().Debug("team_status live conversation unavailable",
			"agent_id", agent.AgentID,
			"path", path,
			"error", err.Error(),
		)
		return nil
	}
	var raw []teamAgentConversationLine
	if err := json.Unmarshal(data, &raw); err != nil {
		logger.Default().Debug("team_status live conversation parse failed",
			"agent_id", agent.AgentID,
			"path", path,
			"error", err.Error(),
		)
		return nil
	}
	lines := make([]teamAgentConversationLine, 0, len(raw))
	const maxLines = 6
	start := 0
	if len(raw) > maxLines {
		start = len(raw) - maxLines
	}
	for _, line := range raw[start:] {
		role := strings.TrimSpace(line.Role)
		text := strings.TrimSpace(line.Text)
		if text == "" {
			continue
		}
		if role == "" {
			role = "message"
		}
		lines = append(lines, teamAgentConversationLine{Role: role, Text: compactAgentConversationText(text)})
	}
	logger.Default().Debug("team_status conversation loaded from live preview",
		"agent_id", agent.AgentID,
		"path", path,
		"raw_lines", len(raw),
		"preview_lines", len(lines),
	)
	return lines
}

func compactAgentConversationText(text string) string {
	text = strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	const maxLen = 240
	if len(text) <= maxLen {
		return text
	}
	truncated := strings.TrimSpace(text[:maxLen])
	if lastSpace := strings.LastIndex(truncated, " "); lastSpace > maxLen/2 {
		truncated = truncated[:lastSpace]
	}
	return truncated + "..."
}

func aggregateTeamStatus(current TeamStatus, summary teamStatusSummary) TeamStatus {
	if current == TeamDeleted {
		return TeamDeleted
	}
	if summary.Total == 0 {
		return current
	}
	if summary.Failed > 0 {
		return TeamFailed
	}
	if summary.Completed == summary.Total {
		return TeamCompleted
	}
	if summary.Running > 0 || summary.Completed > 0 || current == TeamRunning || current == TeamCreated {
		return TeamRunning
	}
	if summary.Unknown > 0 {
		return TeamFailed
	}
	return TeamRunning
}

func normalizeTeamAgentStatus(status string) string {
	status = strings.ToLower(strings.TrimSpace(status))
	status = strings.ReplaceAll(status, "-", "_")
	return status
}
