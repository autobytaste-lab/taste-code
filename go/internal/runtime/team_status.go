// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

type teamAgentConversationLine struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type teamAgentSnapshot struct {
	AgentID           string                       `json:"agent_id"`
	Name              string                       `json:"name,omitempty"`
	Status            string                       `json:"status"`
	OutputFile        string                       `json:"output_file,omitempty"`
	ManifestFile      string                       `json:"manifest_file,omitempty"`
	Responsibility    *string                      `json:"responsibility,omitempty"`
	Privacy           *string                      `json:"privacy,omitempty"`
	MergePolicy       *string                      `json:"merge_policy,omitempty"`
	ModelEntryID      *string                      `json:"model_entry_id,omitempty"`
	Model             *string                      `json:"model,omitempty"`
	Provider          *string                      `json:"provider,omitempty"`
	BaseURL           *string                      `json:"base_url,omitempty"`
	OpenAIAPI         *string                      `json:"openAIAPI,omitempty"`
	Auth              *string                      `json:"auth,omitempty"`
	OAuthProvider     *string                      `json:"oauthProvider,omitempty"`
	OAuthTokenEnv     *string                      `json:"oauthTokenEnv,omitempty"`
	OAuthTokenPath    *string                      `json:"oauthTokenPath,omitempty"`
	SelectedBy        *string                      `json:"selected_by,omitempty"`
	SelectionReason   *string                      `json:"selection_reason,omitempty"`
	FallbackChain     []string                     `json:"fallback_chain,omitempty"`
	FallbackAttempts  []tools.AgentFallbackAttempt `json:"fallback_attempts,omitempty"`
	WorkspaceDir      string                       `json:"workspace_dir,omitempty"`
	TeamWorkspaceRoot string                       `json:"team_workspace_root,omitempty"`
	BadgerPath        string                       `json:"badger_path,omitempty"`
	WorkspaceMode     string                       `json:"workspace_mode,omitempty"`
	WorkspaceRepo     string                       `json:"workspace_repo,omitempty"`
	WorkspaceBranch   string                       `json:"workspace_branch,omitempty"`
	WorkspaceManaged  bool                         `json:"workspace_managed,omitempty"`
	WorkspaceNote     *string                      `json:"workspace_note,omitempty"`
	StartedAt         *string                      `json:"started_at,omitempty"`
	CompletedAt       *string                      `json:"completed_at,omitempty"`
	Usage             *types.TokenUsage            `json:"usage,omitempty"`
	CurrentActivity   string                       `json:"current_activity,omitempty"`
	LaneEvents        []tools.LaneEvent            `json:"lane_events,omitempty"`
	DerivedState      string                       `json:"derived_state,omitempty"`
	Error             *string                      `json:"error,omitempty"`
	CurrentBlocker    *tools.LaneEventBlocker      `json:"current_blocker,omitempty"`
	ResultSummary     string                       `json:"result_summary,omitempty"`
	ResultDetail      string                       `json:"result_detail,omitempty"`
	Conversation      []teamAgentConversationLine  `json:"conversation,omitempty"`
	FullConversation  []teamAgentConversationLine  `json:"full_conversation,omitempty"`
}

type teamStatusSummary struct {
	Total     int `json:"total"`
	Running   int `json:"running"`
	Completed int `json:"completed"`
	Failed    int `json:"failed"`
	Unknown   int `json:"unknown"`
}

type teamOrchestrationSnapshot struct {
	Status           string                   `json:"status,omitempty"`
	StartedAt        string                   `json:"started_at,omitempty"`
	CompletedAt      string                   `json:"completed_at,omitempty"`
	WorkspaceDir     string                   `json:"workspace_dir,omitempty"`
	CurrentActivity  string                   `json:"current_activity,omitempty"`
	ResultFile       string                   `json:"result_file,omitempty"`
	ResultSummary    string                   `json:"result_summary,omitempty"`
	MergedBranches   []string                 `json:"merged_branches,omitempty"`
	SkippedBranches  []string                 `json:"skipped_branches,omitempty"`
	Verification     *TeamVerificationResult  `json:"verification,omitempty"`
	Error            string                   `json:"error,omitempty"`
	Warnings         []string                 `json:"warnings,omitempty"`
	RecoveryAttempts []TeamRecoveryAttempt    `json:"recovery_attempts,omitempty"`
	TaskCoverage     []TeamTaskCoverage       `json:"task_coverage,omitempty"`
	Events           []TeamOrchestrationEvent `json:"events,omitempty"`
}

type teamStatusSnapshot struct {
	TeamID        string                     `json:"team_id"`
	Name          string                     `json:"name"`
	Status        string                     `json:"status"`
	TaskCount     int                        `json:"task_count"`
	TaskIDs       []string                   `json:"task_ids"`
	AgentCount    int                        `json:"agent_count"`
	AgentIDs      []string                   `json:"agent_ids"`
	Agents        []teamAgentSnapshot        `json:"agents"`
	Summary       teamStatusSummary          `json:"summary"`
	Orchestration *teamOrchestrationSnapshot `json:"orchestration,omitempty"`
	CreatedAt     uint64                     `json:"created_at"`
	UpdatedAt     uint64                     `json:"updated_at"`
	Warnings      []string                   `json:"warnings,omitempty"`
}

type teamStatusSnapshotOptions struct {
	IncludeFullConversation  bool
	IncludeResultDetail      bool
	MaxResultDetailChars     int
	MaxFullConversationLines int
	MaxLaneEvents            int
	MaxOrchestrationEvents   int
}

const (
	defaultTeamStatusMaxLaneEvents            = 20
	defaultTeamStatusMaxOrchestrationEvents   = 40
	defaultTeamStatusMaxResultDetailChars     = 12_000
	defaultTeamStatusMaxFullConversationLines = 80
	defaultTeamStatusMaxEventTextChars        = 1_000
	teamAgentStaleRunnerGrace                 = 45 * time.Second
)

// buildTeamStatusSnapshot implements the build team status snapshot operation.
func buildTeamStatusSnapshot(team Team) teamStatusSnapshot {
	return buildTeamStatusSnapshotWithOptions(team, teamStatusSnapshotOptions{})
}

func normalizeTeamStatusSnapshotOptions(opts teamStatusSnapshotOptions) teamStatusSnapshotOptions {
	if opts.MaxLaneEvents <= 0 {
		opts.MaxLaneEvents = defaultTeamStatusMaxLaneEvents
	}
	if opts.MaxOrchestrationEvents <= 0 {
		opts.MaxOrchestrationEvents = defaultTeamStatusMaxOrchestrationEvents
	}
	if opts.MaxResultDetailChars <= 0 {
		opts.MaxResultDetailChars = defaultTeamStatusMaxResultDetailChars
	}
	if opts.MaxFullConversationLines <= 0 {
		opts.MaxFullConversationLines = defaultTeamStatusMaxFullConversationLines
	}
	return opts
}

func buildTeamStatusSnapshotWithOptions(team Team, opts teamStatusSnapshotOptions) teamStatusSnapshot {
	opts = normalizeTeamStatusSnapshotOptions(opts)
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
			summary.Failed++
			message := fmt.Sprintf("agent %s manifest unavailable: %v", agentID, err)
			blocker := tools.LaneEventBlocker{Class: "missing_manifest", Message: message}
			agents = append(agents, teamAgentSnapshot{
				AgentID:         agentID,
				Status:          "failed",
				CurrentActivity: "failed: missing_manifest",
				DerivedState:    "failed",
				Error:           strPtr(message),
				CurrentBlocker:  &blocker,
			})
			warnings = append(warnings, message)
			logger.Default().Debug("team_status agent manifest unavailable",
				"team_id", team.TeamID,
				"agent_id", agentID,
				"blocker_class", blocker.Class,
				"error", err.Error(),
			)
			continue
		}
		status := normalizeTeamAgentStatus(agent.Status)
		if status == "" {
			status = "unknown"
		}
		if teamAgentStatusIsRunning(status) && agentStartedLongEnoughToBeStale(agent.StartedAt) && !tools.AgentRunning(agent.AgentID) {
			message := fmt.Sprintf("agent %s is marked %s but no active runner is registered in this process", agent.AgentID, status)
			updated, marked, err := tools.MarkAgentStaleRunnerFailed(agent.AgentID, message)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("agent %s stale runner status could not be persisted: %v", agent.AgentID, err))
				logger.Default().Debug("team_status stale running agent persist failed",
					"team_id", team.TeamID,
					"agent_id", agent.AgentID,
					"error", err.Error(),
				)
			} else {
				agent = updated
				status = normalizeTeamAgentStatus(agent.Status)
				if marked {
					warnings = append(warnings, message)
				}
			}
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
		var fullConversation []teamAgentConversationLine
		if opts.IncludeFullConversation {
			fullConversation = limitAgentConversationLines(loadAgentFullConversation(agent), opts.MaxFullConversationLines)
		}
		resultSummary := loadAgentResultSummary(agent)
		resultDetail := ""
		if opts.IncludeResultDetail {
			resultDetail = truncateTeamStatusText(loadAgentFullResultDetail(agent), opts.MaxResultDetailChars)
		}
		derivedState := deriveTeamAgentSnapshotState(status, agent.DerivedState)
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
			"full_conversation_lines", len(fullConversation),
			"result_summary_chars", len(resultSummary),
			"result_detail_chars", len(resultDetail),
			"has_error", agent.Error != nil && strings.TrimSpace(*agent.Error) != "",
			"has_blocker", agent.CurrentBlocker != nil,
		)
		agents = append(agents, teamAgentSnapshot{
			AgentID:           agent.AgentID,
			Name:              agent.Name,
			Status:            status,
			OutputFile:        agent.OutputFile,
			ManifestFile:      agent.ManifestFile,
			Responsibility:    agent.Responsibility,
			Privacy:           agent.Privacy,
			MergePolicy:       agent.MergePolicy,
			ModelEntryID:      agent.ModelEntryID,
			Model:             agent.Model,
			Provider:          agent.Provider,
			BaseURL:           agent.BaseURL,
			OpenAIAPI:         agent.OpenAIAPI,
			Auth:              agent.Auth,
			OAuthProvider:     agent.OAuthProvider,
			OAuthTokenEnv:     agent.OAuthTokenEnv,
			OAuthTokenPath:    agent.OAuthTokenPath,
			SelectedBy:        agent.SelectedBy,
			SelectionReason:   agent.SelectionReason,
			FallbackChain:     append([]string(nil), agent.FallbackChain...),
			FallbackAttempts:  append([]tools.AgentFallbackAttempt(nil), agent.FallbackAttempts...),
			WorkspaceDir:      agent.WorkspaceDir,
			TeamWorkspaceRoot: agent.TeamWorkspaceRoot,
			BadgerPath:        agent.BadgerPath,
			WorkspaceMode:     agent.WorkspaceMode,
			WorkspaceRepo:     agent.WorkspaceRepo,
			WorkspaceBranch:   agent.WorkspaceBranch,
			WorkspaceManaged:  agent.WorkspaceManaged,
			WorkspaceNote:     agent.WorkspaceNote,
			StartedAt:         agent.StartedAt,
			CompletedAt:       agent.CompletedAt,
			Usage:             agent.Usage,
			CurrentActivity:   agent.CurrentActivity,
			LaneEvents:        recentLaneEvents(agent.LaneEvents, opts.MaxLaneEvents),
			DerivedState:      derivedState,
			Error:             agent.Error,
			CurrentBlocker:    agent.CurrentBlocker,
			ResultSummary:     resultSummary,
			ResultDetail:      resultDetail,
			Conversation:      conversation,
			FullConversation:  fullConversation,
		})
	}

	orchestration := buildTeamOrchestrationSnapshotWithOptions(team.Orchestration, opts)
	status := aggregateTeamStatusWithOrchestration(team.TeamID, team.Status, summary, team.Orchestration)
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
		TeamID:        team.TeamID,
		Name:          team.Name,
		Status:        status.String(),
		TaskCount:     len(team.TaskIDs),
		TaskIDs:       append([]string(nil), team.TaskIDs...),
		AgentCount:    len(team.AgentIDs),
		AgentIDs:      append([]string(nil), team.AgentIDs...),
		Agents:        agents,
		Summary:       summary,
		Orchestration: orchestration,
		CreatedAt:     team.CreatedAt,
		UpdatedAt:     team.UpdatedAt,
		Warnings:      warnings,
	}
}

// buildTeamOrchestrationSnapshot implements the build team orchestration snapshot operation.
func buildTeamOrchestrationSnapshot(orchestration *TeamOrchestration) *teamOrchestrationSnapshot {
	return buildTeamOrchestrationSnapshotWithOptions(orchestration, teamStatusSnapshotOptions{})
}

func buildTeamOrchestrationSnapshotWithOptions(orchestration *TeamOrchestration, opts teamStatusSnapshotOptions) *teamOrchestrationSnapshot {
	if orchestration == nil {
		return nil
	}
	opts = normalizeTeamStatusSnapshotOptions(opts)
	snapshot := &teamOrchestrationSnapshot{
		Status:           orchestration.Status.String(),
		StartedAt:        orchestration.StartedAt,
		CompletedAt:      orchestration.CompletedAt,
		WorkspaceDir:     orchestration.WorkspaceDir,
		CurrentActivity:  orchestration.CurrentActivity,
		ResultFile:       orchestration.ResultFile,
		ResultSummary:    orchestration.ResultSummary,
		MergedBranches:   append([]string(nil), orchestration.MergedBranches...),
		SkippedBranches:  append([]string(nil), orchestration.SkippedBranches...),
		Error:            orchestration.Error,
		Warnings:         append([]string(nil), orchestration.Warnings...),
		RecoveryAttempts: append([]TeamRecoveryAttempt(nil), orchestration.RecoveryAttempts...),
		TaskCoverage:     append([]TeamTaskCoverage(nil), orchestration.TaskCoverage...),
		Events:           recentOrchestrationEvents(orchestration.Events, opts.MaxOrchestrationEvents),
	}
	if orchestration.Verification != nil {
		verification := *orchestration.Verification
		snapshot.Verification = &verification
	}
	return snapshot
}

func recentLaneEvents(events []tools.LaneEvent, maxEvents int) []tools.LaneEvent {
	if len(events) == 0 {
		return nil
	}
	if maxEvents > 0 && len(events) > maxEvents {
		events = events[len(events)-maxEvents:]
	}
	out := make([]tools.LaneEvent, 0, len(events))
	for _, event := range events {
		out = append(out, compactLaneEventForTeamStatus(event))
	}
	return out
}

func compactLaneEventForTeamStatus(event tools.LaneEvent) tools.LaneEvent {
	if event.Detail != nil {
		detail := truncateTeamStatusText(*event.Detail, defaultTeamStatusMaxEventTextChars)
		event.Detail = &detail
	}
	if len(event.Data) == 0 {
		return event
	}
	data := make(map[string]interface{}, len(event.Data))
	for key, value := range event.Data {
		switch typed := value.(type) {
		case string:
			data[key] = truncateTeamStatusText(typed, defaultTeamStatusMaxEventTextChars)
		case []byte:
			data[key] = truncateTeamStatusText(string(typed), defaultTeamStatusMaxEventTextChars)
		default:
			data[key] = typed
		}
	}
	event.Data = data
	return event
}

func recentOrchestrationEvents(events []TeamOrchestrationEvent, maxEvents int) []TeamOrchestrationEvent {
	if len(events) == 0 {
		return nil
	}
	if maxEvents <= 0 || len(events) <= maxEvents {
		return append([]TeamOrchestrationEvent(nil), events...)
	}
	return append([]TeamOrchestrationEvent(nil), events[len(events)-maxEvents:]...)
}

func limitAgentConversationLines(lines []teamAgentConversationLine, maxLines int) []teamAgentConversationLine {
	if len(lines) == 0 {
		return nil
	}
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return append([]teamAgentConversationLine(nil), lines...)
}

func truncateTeamStatusText(text string, maxChars int) string {
	text = strings.TrimSpace(text)
	if text == "" || maxChars <= 0 || len(text) <= maxChars {
		return text
	}
	truncated := strings.TrimSpace(text[:maxChars])
	if lastNewline := strings.LastIndex(truncated, "\n"); lastNewline > maxChars/2 {
		truncated = strings.TrimSpace(truncated[:lastNewline])
	} else if lastSpace := strings.LastIndex(truncated, " "); lastSpace > maxChars/2 {
		truncated = strings.TrimSpace(truncated[:lastSpace])
	}
	return truncated + "\n... [truncated]"
}

// loadAgentResultSummary implements the load agent result summary operation.
func loadAgentResultSummary(agent *tools.AgentOutput) string {
	return compactAgentConversationText(loadAgentFullResultDetail(agent))
}

// loadAgentFullResultDetail implements the load agent full result detail operation.
func loadAgentFullResultDetail(agent *tools.AgentOutput) string {
	if agent == nil {
		return ""
	}
	for i := len(agent.LaneEvents) - 1; i >= 0; i-- {
		event := agent.LaneEvents[i]
		if !strings.EqualFold(strings.TrimSpace(event.Name), "finished") || event.Data == nil {
			continue
		}
		if detail, ok := event.Data["detail"].(string); ok && strings.TrimSpace(detail) != "" {
			return strings.TrimSpace(detail)
		}
	}
	outputFile := strings.TrimSpace(agent.OutputFile)
	if outputFile == "" {
		return ""
	}
	data, err := os.ReadFile(outputFile)
	if err != nil {
		logger.Default().Debug("team_status agent result unavailable",
			"agent_id", agent.AgentID,
			"output_file", outputFile,
			"error", err.Error(),
		)
		return ""
	}
	text := string(data)
	marker := "## Result"
	idx := strings.LastIndex(text, marker)
	if idx >= 0 {
		text = text[idx+len(marker):]
	}
	return strings.TrimSpace(strings.TrimLeft(text, "#\r\n \t"))
}

// loadAgentConversationPreview implements the load agent conversation preview operation.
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
		if live := loadAgentLiveConversationPreview(agent); len(live) > 0 {
			return live
		}
		return synthesizeAgentConversationFallback(agent, true)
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
		if live := loadAgentLiveConversationPreview(agent); len(live) > 0 {
			return live
		}
		return synthesizeAgentConversationFallback(agent, true)
	}
	logger.Default().Debug("team_status conversation loaded from session",
		"agent_id", agent.AgentID,
		"session_path", sessionPath,
		"message_count", len(agentSession.Messages),
		"preview_lines", len(lines),
	)
	return lines
}

// loadAgentFullConversation implements the load agent full conversation operation.
func loadAgentFullConversation(agent *tools.AgentOutput) []teamAgentConversationLine {
	if agent == nil || strings.TrimSpace(agent.ManifestFile) == "" || strings.TrimSpace(agent.AgentID) == "" {
		return nil
	}
	sessionPath := filepath.Join(filepath.Dir(agent.ManifestFile), agent.AgentID+".session.jsonl")
	agentSession, err := session.LoadFromPath(sessionPath)
	if err != nil || agentSession == nil {
		if live := loadAgentLiveConversation(agent, false); len(live) > 0 {
			return live
		}
		return synthesizeAgentConversationFallback(agent, false)
	}
	lines := make([]teamAgentConversationLine, 0, len(agentSession.Messages))
	for _, msg := range agentSession.Messages {
		text := strings.TrimSpace(msg.TextContent())
		if text == "" {
			continue
		}
		role := strings.TrimSpace(string(msg.Role))
		if role == "" {
			role = "message"
		}
		lines = append(lines, teamAgentConversationLine{Role: role, Text: text})
	}
	if len(lines) == 0 {
		if live := loadAgentLiveConversation(agent, false); len(live) > 0 {
			return live
		}
		return synthesizeAgentConversationFallback(agent, false)
	}
	return lines
}

// loadAgentLiveConversationPreview implements the load agent live conversation preview operation.
func loadAgentLiveConversationPreview(agent *tools.AgentOutput) []teamAgentConversationLine {
	return loadAgentLiveConversation(agent, true)
}

// loadAgentLiveConversation implements the load agent live conversation operation.
func loadAgentLiveConversation(agent *tools.AgentOutput, preview bool) []teamAgentConversationLine {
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
	if parsed, ok := parseAgentLiveConversationPreview(data); ok {
		raw = parsed
	} else {
		logger.Default().Debug("team_status live conversation parse failed",
			"agent_id", agent.AgentID,
			"path", path,
		)
		return nil
	}
	lines := make([]teamAgentConversationLine, 0, len(raw))
	start := 0
	if preview {
		const maxLines = 6
		if len(raw) > maxLines {
			start = len(raw) - maxLines
		}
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
		if preview {
			text = compactAgentConversationText(text)
		}
		lines = append(lines, teamAgentConversationLine{Role: role, Text: text})
	}
	logger.Default().Debug("team_status conversation loaded from live preview",
		"agent_id", agent.AgentID,
		"path", path,
		"raw_lines", len(raw),
		"preview", preview,
		"lines", len(lines),
	)
	return lines
}

// synthesizeAgentConversationFallback builds a small durable transcript for completed
// agents when the richer session/live preview files are unavailable. This keeps
// completed background-task details visible in chat history and workforce snapshots
// even after preview sidecars are missing, pruned, or produced by an older runner.
func synthesizeAgentConversationFallback(agent *tools.AgentOutput, preview bool) []teamAgentConversationLine {
	if agent == nil {
		return nil
	}
	result := loadAgentFullResultDetail(agent)
	if strings.TrimSpace(result) == "" {
		result = agent.CurrentActivity
	}
	if strings.TrimSpace(result) == "" {
		result = deriveTeamAgentSnapshotState(agent.Status, agent.DerivedState)
	}
	lines := make([]teamAgentConversationLine, 0, 2)
	if prompt := agentPromptFallbackText(agent); strings.TrimSpace(prompt) != "" {
		if preview {
			prompt = compactAgentConversationText(prompt)
		}
		lines = append(lines, teamAgentConversationLine{Role: "user", Text: prompt})
	}
	if strings.TrimSpace(result) != "" {
		if preview {
			result = compactAgentConversationText(result)
		}
		lines = append(lines, teamAgentConversationLine{Role: "assistant", Text: result})
	}
	if len(lines) == 0 {
		return nil
	}
	logger.Default().Debug("team_status conversation synthesized from durable agent metadata",
		"agent_id", agent.AgentID,
		"preview", preview,
		"lines", len(lines),
	)
	return lines
}

func agentPromptFallbackText(agent *tools.AgentOutput) string {
	if agent == nil {
		return ""
	}
	for _, value := range []string{agent.Description, agentStatusStringPtrValue(agent.Responsibility), agent.Name} {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func agentStatusStringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// parseAgentLiveConversationPreview decodes the current structured preview format and
// legacy previews that accidentally stored each line as a JSON string. Supporting both
// keeps team_get from dropping child-agent conversation details when an older writer
// produced entries like "{\"role\":\"error\",\"text\":\"...\"}".
func parseAgentLiveConversationPreview(data []byte) ([]teamAgentConversationLine, bool) {
	var structured []teamAgentConversationLine
	if err := json.Unmarshal(data, &structured); err == nil {
		return structured, true
	}

	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return nil, false
	}
	lines := make([]teamAgentConversationLine, 0, len(rawItems))
	for _, item := range rawItems {
		var line teamAgentConversationLine
		if err := json.Unmarshal(item, &line); err == nil {
			lines = append(lines, line)
			continue
		}
		var encoded string
		if err := json.Unmarshal(item, &encoded); err != nil {
			continue
		}
		encoded = strings.TrimSpace(encoded)
		if encoded == "" {
			continue
		}
		if err := json.Unmarshal([]byte(encoded), &line); err == nil {
			lines = append(lines, line)
		} else {
			lines = append(lines, teamAgentConversationLine{Role: "message", Text: encoded})
		}
	}
	return lines, true
}

// compactAgentConversationText implements the compact agent conversation text operation.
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

// aggregateTeamStatus implements the aggregate team status operation.
func aggregateTeamStatus(current TeamStatus, summary teamStatusSummary) TeamStatus {
	if current == TeamDeleted {
		return TeamDeleted
	}
	if summary.Total == 0 {
		return current
	}
	if summary.Running > 0 {
		return TeamRunning
	}
	if summary.Failed > 0 {
		return TeamFailed
	}
	if summary.Completed == summary.Total {
		return TeamCompleted
	}
	if summary.Completed > 0 {
		return TeamRunning
	}
	if summary.Unknown > 0 {
		return TeamFailed
	}
	if current == TeamRunning || current == TeamCreated {
		return TeamRunning
	}
	return TeamRunning
}

// aggregateTeamStatusWithOrchestration implements the aggregate team status with orchestration
// operation.
func aggregateTeamStatusWithOrchestration(teamID string, current TeamStatus, summary teamStatusSummary, orchestration *TeamOrchestration) TeamStatus {
	status := aggregateTeamStatus(current, summary)
	if orchestration == nil {
		return status
	}
	if orchestration.Status.IsActive() {
		if (status == TeamCompleted || status == TeamFailed) && !activeTeamOrchestratorRegistered(teamID) {
			return status
		}
		return TeamRunning
	}
	if orchestration.Status == TeamOrchestrationFailed {
		if status == TeamCompleted {
			return TeamCompleted
		}
		return TeamFailed
	}
	if orchestration.Status == TeamOrchestrationCompleted && len(orchestration.RecoveryAttempts) > 0 {
		return TeamCompleted
	}
	return status
}

// activeTeamOrchestratorRegistered reports whether this process still has a live
// orchestrator cancel hook for the team. Persisted teams can contain stale active
// orchestration statuses after a process restart or orchestrator crash; those stale
// records must not keep terminal agent lanes displayed as running forever.
func activeTeamOrchestratorRegistered(teamID string) bool {
	teamID = strings.TrimSpace(teamID)
	if teamID == "" {
		return false
	}
	teamOrchestratorCancelMu.Lock()
	defer teamOrchestratorCancelMu.Unlock()
	entry, ok := teamOrchestratorCancels[teamID]
	return ok && entry.cancel != nil
}

func teamAgentStatusIsRunning(status string) bool {
	switch normalizeTeamAgentStatus(status) {
	case "running", "working", "created", "pending", "queued", "in_progress", "active":
		return true
	default:
		return false
	}
}

func agentStartedLongEnoughToBeStale(startedAt *string) bool {
	if startedAt == nil {
		return false
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*startedAt))
	if err != nil {
		return true
	}
	return time.Since(parsed) >= teamAgentStaleRunnerGrace
}

func deriveTeamAgentSnapshotState(status, derivedState string) string {
	normalizedStatus := normalizeTeamAgentStatus(status)
	switch normalizedStatus {
	case "completed", "failed", "cancelled", "canceled":
		return normalizedStatus
	}
	derivedState = normalizeTeamAgentStatus(derivedState)
	if derivedState != "" {
		return derivedState
	}
	return normalizedStatus
}

// normalizeTeamAgentStatus implements the normalize team agent status operation.
func normalizeTeamAgentStatus(status string) string {
	status = strings.ToLower(strings.TrimSpace(status))
	status = strings.ReplaceAll(status, "-", "_")
	return status
}
