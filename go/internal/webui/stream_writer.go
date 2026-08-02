// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

const activeWorkforceFallbackMaxAge = 30 * time.Minute

type streamWriter struct {
	mu            sync.Mutex
	encoder       *json.Encoder
	flusher       http.Flusher
	flushInterval time.Duration
	lastFlush     time.Time
	pendingFlush  bool
}

// streamWriter.Write writes data for write for the streamWriter receiver.
func (w *streamWriter) Write(event streamEvent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.encoder.Encode(event); err != nil {
		return
	}
	if w.shouldFlushLocked(event) {
		w.flushLocked()
	}
}

// streamWriter.shouldFlushLocked implements the should flush locked operation for the
// streamWriter receiver.
func (w *streamWriter) shouldFlushLocked(event streamEvent) bool {
	if w.flusher == nil {
		return false
	}
	if streamEventFlushesImmediately(event) {
		return true
	}
	interval := w.flushInterval
	if interval == 0 {
		interval = turnStreamFlushInterval
	}
	if interval <= 0 {
		return true
	}
	now := time.Now()
	if w.lastFlush.IsZero() || now.Sub(w.lastFlush) >= interval {
		return true
	}
	w.pendingFlush = true
	return false
}

// streamWriter.flushLocked implements the flush locked operation for the streamWriter receiver.
func (w *streamWriter) flushLocked() {
	w.flusher.Flush()
	w.lastFlush = time.Now()
	w.pendingFlush = false
}

// streamWriter.Flush implements the flush operation for the streamWriter receiver.
func (w *streamWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.flusher == nil || !w.pendingFlush {
		return
	}
	w.flushLocked()
}

// streamEventFlushesImmediately implements the stream event flushes immediately operation.
func streamEventFlushesImmediately(event streamEvent) bool {
	switch event.Type {
	case "text", "thinking", "reasoning", "context", "token_speed":
		return false
	default:
		return true
	}
}

// submitResultFromTUI implements the submit result from tui operation.
func submitResultFromTUI(result tui.BubbleREPLSubmitResult, turnSummary *turnSummaryDTO) *submitResultDTO {
	tools := make([]toolDTO, 0, len(result.Tools))
	for _, tool := range result.Tools {
		tools = append(tools, *toolFromTUI(tool))
	}
	return &submitResultDTO{
		ChatID:      result.ChatID,
		Output:      result.Output,
		Tools:       tools,
		Context:     contextFromTUI(result.ContextWindow),
		Provider:    providerFromTUI(result.Provider),
		TurnSummary: turnSummary,
	}
}

// contextFromTUI implements the context from tui operation.
func contextFromTUI(contextWindow tui.BubbleREPLContextWindow) contextDTO {
	used := contextWindow.Used
	rawUsed := uint32(0)
	overLimit := contextWindow.Max > 0 && contextWindow.Used > contextWindow.Max
	if overLimit {
		rawUsed = contextWindow.Used
		used = contextWindow.Max
	}
	return contextDTO{
		Used:      used,
		Max:       contextWindow.Max,
		RawUsed:   rawUsed,
		OverLimit: overLimit,
	}
}

// toolFromTUI implements the tool from tui operation.
func toolFromTUI(tool tui.BubbleREPLToolBlock) *toolDTO {
	name := strings.TrimSpace(tool.Name)
	if name == "" {
		name = "tool"
	}
	return &toolDTO{
		ID:         tool.ToolUseID,
		Name:       name,
		Input:      tool.Input,
		Output:     tool.Output,
		ImagePaths: append([]string(nil), tool.ImagePaths...),
		ImageURLs:  imageAssetURLs(tool.ImagePaths),
		IsError:    tool.IsError,
		Running:    tool.Running,
	}
}

// tokenSpeedFromTUI implements the token speed from tui operation.
func tokenSpeedFromTUI(speed tui.BubbleREPLTokenSpeed) *tokenSpeedDTO {
	return &tokenSpeedDTO{
		OutputTokens:       speed.OutputTokens,
		TokensPerSecond:    speed.TokensPerSecond,
		PromptProcessingMS: speed.PromptProcessingTime.Milliseconds(),
		TimeToFirstTokenMS: speed.TimeToFirstToken.Milliseconds(),
		DecodeMS:           speed.DecodeTime.Milliseconds(),
	}
}

// compactionFromTUI implements the compaction from tui operation.
func compactionFromTUI(event tui.BubbleREPLCompactionEvent) *compactionDTO {
	return &compactionDTO{
		Reason:              event.Reason,
		TaskKind:            event.TaskKind,
		BackupID:            event.BackupID,
		RemovedMessageCount: event.RemovedMessageCount,
		BeforeTokens:        event.BeforeTokens,
		AfterTokens:         event.AfterTokens,
	}
}

// workforceFromTUI implements the workforce from tui operation.
func workforceFromTUI(event tui.BubbleREPLWorkforceEvent) *workforceDTO {
	return &workforceDTO{
		Source: event.Source,
		Teams:  append([]tui.BubbleREPLTeamStatus(nil), event.Teams...),
		Agents: append([]tui.BubbleREPLAgentStatus(nil), event.Agents...),
	}
}

func activeWorkforceEvent(event *tui.BubbleREPLWorkforceEvent) *tui.BubbleREPLWorkforceEvent {
	if event == nil {
		return nil
	}
	filtered := tui.BubbleREPLWorkforceEvent{Source: event.Source}
	for _, team := range event.Teams {
		agents := make([]tui.BubbleREPLAgentStatus, 0, len(team.Agents))
		for _, agent := range team.Agents {
			if workforceAgentActive(agent) {
				agents = append(agents, agent)
			}
		}
		team.Agents = agents
		team.AgentCount = len(agents)
		team.Summary = workforceSummaryForAgents(agents)
		if workforceTeamActive(team) || len(agents) > 0 {
			filtered.Teams = append(filtered.Teams, team)
		}
	}
	for _, agent := range event.Agents {
		if workforceAgentActive(agent) {
			filtered.Agents = append(filtered.Agents, agent)
		}
	}
	return &filtered
}

func workforceTeamActive(team tui.BubbleREPLTeamStatus) bool {
	if len(team.Agents) == 0 {
		return false
	}
	if team.Summary.Running > 0 {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(team.Status)) {
	case "running", "working", "in_progress", "active", "created", "queued", "pending", "waiting", "stopping":
		return true
	default:
		return false
	}
}

func workforceAgentActive(agent tui.BubbleREPLAgentStatus) bool {
	status := strings.ToLower(strings.TrimSpace(firstNonEmpty(agent.Status, agent.DerivedState)))
	switch status {
	case "running", "working", "in_progress", "active", "created", "queued", "pending", "waiting", "assigned", "stopping":
		return workforceAgentRecentlyActive(agent, time.Now())
	default:
		return false
	}
}

func workforceAgentRecentlyActive(agent tui.BubbleREPLAgentStatus, now time.Time) bool {
	if len(agent.LaneEvents) == 0 {
		return true
	}
	latest := time.Time{}
	for _, event := range agent.LaneEvents {
		at := strings.TrimSpace(event.At)
		if at == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, at)
		}
		if err != nil {
			continue
		}
		if parsed.After(latest) {
			latest = parsed
		}
	}
	if latest.IsZero() {
		return true
	}
	if now.IsZero() {
		now = time.Now()
	}
	return now.Sub(latest) <= activeWorkforceFallbackMaxAge
}

type workforceRequestScope struct {
	ChatID  string
	TeamID  string
	AgentID string
}

func workforceRequestScopeFromRequest(r *http.Request) workforceRequestScope {
	if r == nil {
		return workforceRequestScope{}
	}
	query := r.URL.Query()
	return workforceRequestScope{
		ChatID:  firstNonEmpty(query.Get("chat_id"), query.Get("chatId"), query.Get("chat"), query.Get("session_group_id"), query.Get("sessionGroupId")),
		TeamID:  firstNonEmpty(query.Get("team_id"), query.Get("teamId"), query.Get("team")),
		AgentID: firstNonEmpty(query.Get("agent_id"), query.Get("agentId"), query.Get("agent")),
	}
}

func filterWorkforceDTOByRequest(workforce *workforceDTO, r *http.Request) *workforceDTO {
	return filterWorkforceDTO(workforce, workforceRequestScopeFromRequest(r))
}

func filterWorkforceDTO(workforce *workforceDTO, scope workforceRequestScope) *workforceDTO {
	if workforce == nil {
		return nil
	}
	scope.ChatID = strings.TrimSpace(scope.ChatID)
	scope.TeamID = strings.TrimSpace(scope.TeamID)
	scope.AgentID = strings.TrimSpace(scope.AgentID)
	if scope.ChatID != "" {
		workforce = filterWorkforceDTOByChatID(workforce, scope.ChatID)
		if workforce == nil {
			return nil
		}
	}
	if scope.TeamID == "" && scope.AgentID == "" {
		return workforce
	}
	filtered := &workforceDTO{Source: workforce.Source}
	matchedAgentIDs := map[string]bool{}
	for _, team := range workforce.Teams {
		teamMatches := scope.TeamID != "" && strings.TrimSpace(team.TeamID) == scope.TeamID
		agents := make([]tui.BubbleREPLAgentStatus, 0, len(team.Agents))
		for _, agent := range team.Agents {
			agentMatches := scope.AgentID != "" && strings.TrimSpace(agent.AgentID) == scope.AgentID
			if teamMatches || agentMatches {
				agents = append(agents, agent)
				if agentID := strings.TrimSpace(agent.AgentID); agentID != "" {
					matchedAgentIDs[agentID] = true
				}
			}
		}
		if teamMatches || len(agents) > 0 {
			team.Agents = agents
			team.AgentCount = len(agents)
			team.Summary = workforceSummaryForAgents(agents)
			filtered.Teams = append(filtered.Teams, team)
		}
	}
	for _, agent := range workforce.Agents {
		agentID := strings.TrimSpace(agent.AgentID)
		teamMatches := scope.TeamID != "" && strings.TrimSpace(agent.TeamID) == scope.TeamID
		agentMatches := scope.AgentID != "" && agentID == scope.AgentID
		if (teamMatches || agentMatches) && !matchedAgentIDs[agentID] {
			filtered.Agents = append(filtered.Agents, agent)
		}
	}
	return filtered
}

func filterWorkforceDTOByChatID(workforce *workforceDTO, chatID string) *workforceDTO {
	chatID = strings.TrimSpace(chatID)
	if workforce == nil || chatID == "" {
		return workforce
	}
	filtered := &workforceDTO{Source: workforce.Source}
	matchedAgentIDs := map[string]bool{}
	for _, team := range workforce.Teams {
		teamMatches := workforceTeamChatID(team) == chatID
		agents := make([]tui.BubbleREPLAgentStatus, 0, len(team.Agents))
		for _, agent := range team.Agents {
			if teamMatches || workforceAgentChatID(agent) == chatID {
				agents = append(agents, agent)
				if agentID := strings.TrimSpace(agent.AgentID); agentID != "" {
					matchedAgentIDs[agentID] = true
				}
			}
		}
		if teamMatches || len(agents) > 0 {
			team.Agents = agents
			team.AgentCount = len(agents)
			team.Summary = workforceSummaryForAgents(agents)
			filtered.Teams = append(filtered.Teams, team)
		}
	}
	for _, agent := range workforce.Agents {
		agentID := strings.TrimSpace(agent.AgentID)
		if workforceAgentChatID(agent) == chatID && !matchedAgentIDs[agentID] {
			filtered.Agents = append(filtered.Agents, agent)
		}
	}
	return filtered
}

func workforceTeamChatID(team tui.BubbleREPLTeamStatus) string {
	return ""
}

func workforceAgentChatID(agent tui.BubbleREPLAgentStatus) string {
	for _, event := range agent.LaneEvents {
		if chatID := firstNonEmpty(
			workforceStringFromMap(event.Data, "chat_id"),
			workforceStringFromMap(event.Data, "chatId"),
			workforceStringFromMap(event.Data, "session_group_id"),
			workforceStringFromMap(event.Data, "sessionGroupId"),
			workforceStringFromMap(event.Data, "session_id"),
			workforceStringFromMap(event.Data, "sessionId"),
		); chatID != "" {
			return chatID
		}
	}
	return ""
}

// workforceFromLedgerSnapshot converts the durable work ledger state into the same compact
// workforce DTO consumed by the Flutter UI for live team/child-agent activity.
func workforceFromLedgerSnapshot(snapshot workledger.Snapshot) *workforceDTO {
	teams := make([]tui.BubbleREPLTeamStatus, 0, len(snapshot.Teams))
	knownTeamIDs := make(map[string]bool, len(snapshot.Teams))
	for _, team := range snapshot.Teams {
		if teamID := strings.TrimSpace(team.TeamID); teamID != "" {
			knownTeamIDs[teamID] = true
		}
	}
	agentsByTeam := make(map[string][]tui.BubbleREPLAgentStatus)
	rootAgents := make([]tui.BubbleREPLAgentStatus, 0)
	for _, agent := range snapshot.Agents {
		mapped := workforceAgentFromLedger(agent)
		teamID := strings.TrimSpace(agent.TeamID)
		if teamID == "" || !knownTeamIDs[teamID] {
			rootAgents = append(rootAgents, mapped)
			continue
		}
		agentsByTeam[teamID] = append(agentsByTeam[teamID], mapped)
	}
	for _, team := range snapshot.Teams {
		mapped := workforceTeamFromLedger(team)
		mapped.Agents = append([]tui.BubbleREPLAgentStatus(nil), agentsByTeam[team.TeamID]...)
		if mapped.AgentCount <= 0 {
			mapped.AgentCount = len(mapped.Agents)
		}
		mapped.Summary = workforceSummaryForAgents(mapped.Agents)
		teams = append(teams, mapped)
	}
	return &workforceDTO{Source: "work-ledger", Teams: teams, Agents: rootAgents}
}

// workforceTeamFromLedger implements the workforce team from ledger operation.
func workforceTeamFromLedger(team workledger.TeamSnapshot) tui.BubbleREPLTeamStatus {
	return tui.BubbleREPLTeamStatus{
		TeamID:     strings.TrimSpace(team.TeamID),
		Name:       firstNonEmpty(workforceStringFromMap(team.Data, "name"), team.Name, team.TeamID),
		Status:     firstNonEmpty(team.Status, "unknown"),
		TaskCount:  team.TaskCount,
		AgentCount: team.AgentCount,
		Orchestration: tui.BubbleREPLTeamOrchestration{
			Status:          workforceStringFromMap(team.Data, "orchestration_status"),
			CurrentActivity: firstNonEmpty(workforceStringFromMap(team.Data, "orchestration_activity"), team.Message),
			ResultSummary:   workforceStringFromMap(team.Data, "orchestration_result_summary"),
			Error:           workforceStringFromMap(team.Data, "orchestration_error"),
		},
	}
}

// workforceAgentFromLedger implements the workforce agent from ledger operation.
func workforceAgentFromLedger(agent workledger.AgentSnapshot) tui.BubbleREPLAgentStatus {
	activity := firstNonEmpty(
		workforceStringFromMap(agent.Data, "current_activity"),
		workforceStringFromMap(agent.Data, "activity"),
		agent.Message,
		strings.TrimPrefix(agent.LastEventType, "lane."),
	)
	mapped := tui.BubbleREPLAgentStatus{
		AgentID:        strings.TrimSpace(agent.AgentID),
		TeamID:         strings.TrimSpace(agent.TeamID),
		Name:           firstNonEmpty(workforceStringFromMap(agent.Data, "name"), agent.Name, agent.AgentID),
		Status:         firstNonEmpty(agent.Status, "unknown"),
		Activity:       activity,
		Responsibility: workforceStringFromMap(agent.Data, "responsibility"),
		Model:          workforceStringFromMap(agent.Data, "model"),
		Provider:       workforceStringFromMap(agent.Data, "provider"),
		WorkspaceMode:  workforceStringFromMap(agent.Data, "workspace_mode"),
		OutputFile:     workforceStringFromMap(agent.Data, "output_file"),
		ManifestFile:   workforceStringFromMap(agent.Data, "manifest_file"),
		Error:          firstNonEmpty(workforceStringFromMap(agent.Data, "error"), failureMessageForStatus(agent.Status, agent.Message)),
		Blocker:        workforceStringFromMap(agent.Data, "blocker_class"),
		DerivedState:   firstNonEmpty(workforceStringFromMap(agent.Data, "derived_state"), agent.Status),
		ResultSummary:  firstNonEmpty(workforceStringFromMap(agent.Data, "result_summary"), terminalResultSummary(agent.Status, agent.Message)),
		LaneEvents: []tui.BubbleREPLLaneEvent{{
			Name:   strings.TrimSpace(agent.LastEventType),
			At:     strings.TrimSpace(agent.UpdatedAt),
			Detail: firstNonEmpty(agent.Message, activity),
			Data:   agent.Data,
		}},
	}
	return mapped
}

// workforceSummaryForAgents implements the workforce summary for agents operation.
func workforceSummaryForAgents(agents []tui.BubbleREPLAgentStatus) tui.BubbleREPLTeamSummary {
	var summary tui.BubbleREPLTeamSummary
	for _, agent := range agents {
		switch strings.ToLower(strings.TrimSpace(firstNonEmpty(agent.Status, agent.DerivedState))) {
		case "completed", "complete", "done", "merged", "closed":
			summary.Completed++
		case "failed", "error", "blocked":
			summary.Failed++
		case "assigned", "created", "queued", "pending", "waiting", "running", "working", "in_progress", "ready", "red", "green", "reconciled", "superseded":
			summary.Running++
		default:
			summary.Unknown++
		}
	}
	return summary
}

// stringFromMap returns a trimmed string value from a generic event data map.
func workforceStringFromMap(data map[string]any, key string) string {
	if len(data) == 0 {
		return ""
	}
	if value, ok := data[key]; ok {
		if s, ok := value.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// failureMessageForStatus returns a message only for failed/error statuses.
func failureMessageForStatus(status, message string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "failed", "error", "blocked":
		return strings.TrimSpace(message)
	default:
		return ""
	}
}

// terminalResultSummary returns a message only for terminal successful statuses.
func terminalResultSummary(status, message string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "complete", "done", "merged", "closed":
		return strings.TrimSpace(message)
	default:
		return ""
	}
}

// providerFromTUI implements the provider from tui operation.
func providerFromTUI(provider *tui.BubbleREPLProviderInfo) *providerDTO {
	if provider == nil {
		return nil
	}
	return &providerDTO{
		Model:          provider.Model,
		Provider:       provider.Provider,
		ProviderHealth: provider.ProviderHealth,
		ProviderError:  provider.ProviderError,
		ContextMax:     provider.ContextMax,
	}
}
