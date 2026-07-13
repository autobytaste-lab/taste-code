// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"encoding/json"
	"fmt"
	"strings"
)

// WorkforceEventFromToolResult converts agent/team tool output into a compact
// TUI status event. It intentionally accepts partially-shaped payloads because
// autonomous and automation tools wrap team snapshots differently.
func WorkforceEventFromToolResult(toolName, output string) (*BubbleREPLWorkforceEvent, bool) {
	toolName = normalizeWorkforceToolName(toolName)
	if !isWorkforceTool(toolName) {
		return nil, false
	}
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &payload); err != nil {
		return nil, false
	}
	event := workforceEventFromPayload(toolName, payload)
	if workforceEventEmpty(event) {
		return nil, false
	}
	event.Source = toolName
	return &event, true
}

// workforceEventFromPayload implements the workforce event from payload operation.
func workforceEventFromPayload(toolName string, payload map[string]interface{}) BubbleREPLWorkforceEvent {
	var event BubbleREPLWorkforceEvent
	switch toolName {
	case "team_list":
		for _, teamMap := range workforceMapSlice(payload["teams"]) {
			if team := normalizeWorkforceTeam(workforceTeamFromMap(teamMap)); team.TeamID != "" {
				event.Teams = append(event.Teams, team)
			}
		}
	case "team_create", "team_get":
		if team := normalizeWorkforceTeam(workforceTeamFromMap(payload)); team.TeamID != "" {
			event.Teams = append(event.Teams, team)
		}
	case "autonomous", "automation":
		teamMap := workforceMap(payload["team"])
		if teamMap == nil && workforceStringField(payload, "team_id", "teamId") != "" {
			teamMap = payload
		}
		if teamMap != nil {
			team := workforceTeamFromMap(teamMap)
			if team.TeamID == "" {
				team.TeamID = workforceStringField(payload, "team_id", "teamId")
			}
			if team.Status == "" {
				team.Status = workforceStringField(payload, "status")
			}
			if len(team.Agents) == 0 {
				for _, lane := range workforceMapSlice(payload["lanes"]) {
					if agent := normalizeWorkforceAgent(workforceAgentFromMap(lane)); agent.AgentID != "" {
						team.Agents = append(team.Agents, agent)
					}
				}
			}
			if team = normalizeWorkforceTeam(team); team.TeamID != "" {
				event.Teams = append(event.Teams, team)
			}
		}
	case "agent":
		if agent := normalizeWorkforceAgent(workforceAgentFromMap(payload)); agent.AgentID != "" {
			event.Agents = append(event.Agents, agent)
		}
	}
	return event
}

// normalizeWorkforceToolName implements the normalize workforce tool name operation.
func normalizeWorkforceToolName(toolName string) string {
	token := strings.ToLower(strings.TrimSpace(toolName))
	token = strings.NewReplacer("-", "", "_", "", " ", "").Replace(token)
	switch token {
	case "teamcreate":
		return "team_create"
	case "teamget", "teamstatus":
		return "team_get"
	case "teamlist":
		return "team_list"
	case "autonomous":
		return "autonomous"
	case "automation":
		return "automation"
	case "agent":
		return "agent"
	default:
		return strings.ToLower(strings.TrimSpace(toolName))
	}
}

// isWorkforceTool implements the is workforce tool operation.
func isWorkforceTool(toolName string) bool {
	switch normalizeWorkforceToolName(toolName) {
	case "team_create", "team_get", "team_list", "autonomous", "automation", "agent":
		return true
	default:
		return false
	}
}

// workforceEventEmpty implements the workforce event empty operation.
func workforceEventEmpty(event BubbleREPLWorkforceEvent) bool {
	return len(event.Teams) == 0 && len(event.Agents) == 0
}

// workforceTeamFromMap implements the workforce team from map operation.
func workforceTeamFromMap(payload map[string]interface{}) BubbleREPLTeamStatus {
	if payload == nil {
		return BubbleREPLTeamStatus{}
	}
	team := BubbleREPLTeamStatus{
		TeamID:     workforceStringField(payload, "team_id", "teamId", "id"),
		Name:       workforceStringField(payload, "name"),
		Status:     workforceStringField(payload, "status"),
		TaskCount:  workforceIntField(payload, "task_count", "taskCount"),
		AgentCount: workforceIntField(payload, "agent_count", "agentCount"),
	}
	if summary := workforceMap(payload["summary"]); summary != nil {
		team.Summary = BubbleREPLTeamSummary{
			Running:   workforceIntField(summary, "running"),
			Completed: workforceIntField(summary, "completed"),
			Failed:    workforceIntField(summary, "failed"),
			Unknown:   workforceIntField(summary, "unknown"),
		}
	}
	if orchestration := workforceMap(payload["orchestration"]); orchestration != nil {
		team.Orchestration = workforceTeamOrchestrationFromMap(orchestration)
	}
	for _, agentMap := range workforceMapSlice(payload["agents"]) {
		if agent := normalizeWorkforceAgent(workforceAgentFromMap(agentMap)); agent.AgentID != "" {
			team.Agents = append(team.Agents, agent)
		}
	}
	return team
}

// workforceAgentFromMap implements the workforce agent from map operation.
func workforceAgentFromMap(payload map[string]interface{}) BubbleREPLAgentStatus {
	if payload == nil {
		return BubbleREPLAgentStatus{}
	}
	usage := workforceMap(payload["usage"])
	return BubbleREPLAgentStatus{
		AgentID:          workforceStringField(payload, "agent_id", "agentId", "id"),
		TeamID:           workforceStringField(payload, "team_id", "teamId"),
		Name:             workforceStringField(payload, "name"),
		Status:           workforceStringField(payload, "status", "derivedState", "derived_state"),
		Activity:         workforceStringField(payload, "current_activity", "currentActivity", "activity"),
		Responsibility:   workforceStringField(payload, "responsibility"),
		Model:            workforceStringField(payload, "model"),
		Provider:         workforceStringField(payload, "provider"),
		WorkspaceMode:    workforceStringField(payload, "workspace_mode", "workspaceMode"),
		OutputFile:       workforceStringField(payload, "output_file", "outputFile"),
		ManifestFile:     workforceStringField(payload, "manifest_file", "manifestFile"),
		Error:            workforceStringField(payload, "error", "err"),
		Blocker:          workforceBlockerText(payload["current_blocker"], payload["currentBlocker"], payload["blocker"]),
		DerivedState:     workforceStringField(payload, "derived_state", "derivedState"),
		ResultSummary:    workforceStringField(payload, "result_summary", "resultSummary", "summary", "result"),
		ResultDetail:     workforceStringField(payload, "result_detail", "resultDetail", "full_result", "fullResult"),
		Conversation:     workforceConversationLines(payload["conversation"], payload["conversation_preview"], payload["conversationPreview"]),
		FullConversation: workforceConversationLines(payload["full_conversation"], payload["fullConversation"], payload["FullConversation"]),
		LaneEvents:       workforceLaneEvents(payload["lane_events"], payload["laneEvents"], payload["LaneEvents"]),
		InputTokens:      uint32(workforceFirstIntField(payload, usage, "input_tokens", "inputTokens", "InputTokens", "prompt_tokens", "promptTokens")),
		OutputTokens:     uint32(workforceFirstIntField(payload, usage, "output_tokens", "outputTokens", "OutputTokens", "completion_tokens", "completionTokens")),
	}
}

// normalizeWorkforceTeam implements the normalize workforce team operation.
func normalizeWorkforceTeam(team BubbleREPLTeamStatus) BubbleREPLTeamStatus {
	team.TeamID = strings.TrimSpace(team.TeamID)
	team.Name = strings.TrimSpace(team.Name)
	team.Status = normalizeWorkforceStatus(team.Status)
	team.Orchestration = normalizeWorkforceTeamOrchestration(team.Orchestration)
	agents := make([]BubbleREPLAgentStatus, 0, len(team.Agents))
	summary := BubbleREPLTeamSummary{}
	for _, agent := range team.Agents {
		agent = normalizeWorkforceAgent(agent)
		if agent.AgentID == "" {
			continue
		}
		agents = append(agents, agent)
		switch normalizeWorkforceStatus(agent.Status) {
		case "running", "created", "working", "in_progress", "active", "queued", "pending", "waiting":
			summary.Running++
		case "completed", "complete", "done":
			summary.Completed++
		case "failed", "error":
			summary.Failed++
		default:
			summary.Unknown++
		}
	}
	team.Agents = agents
	if team.AgentCount <= 0 {
		team.AgentCount = len(agents)
	}
	if team.Summary == (BubbleREPLTeamSummary{}) && len(agents) > 0 {
		team.Summary = summary
	}
	if team.Status == "" && len(agents) > 0 {
		switch {
		case summary.Failed > 0:
			team.Status = "failed"
		case summary.Completed == len(agents):
			team.Status = "completed"
		case summary.Running > 0:
			team.Status = "running"
		default:
			team.Status = "unknown"
		}
	}
	switch team.Orchestration.Status {
	case "waiting", "recovering", "merging", "verifying", "synthesizing":
		team.Status = "running"
	case "failed":
		if team.Status != "completed" {
			team.Status = "failed"
		}
	}
	return team
}

// workforceTeamOrchestrationFromMap implements the workforce team orchestration from map operation.
func workforceTeamOrchestrationFromMap(payload map[string]interface{}) BubbleREPLTeamOrchestration {
	if payload == nil {
		return BubbleREPLTeamOrchestration{}
	}
	verification := ""
	if verificationMap := workforceMap(payload["verification"]); verificationMap != nil {
		verification = workforceStringField(verificationMap, "status")
	}
	return BubbleREPLTeamOrchestration{
		Status:          workforceStringField(payload, "status"),
		CurrentActivity: workforceStringField(payload, "current_activity", "currentActivity", "activity"),
		ResultSummary:   workforceStringField(payload, "result_summary", "resultSummary", "summary", "result"),
		ResultFile:      workforceStringField(payload, "result_file", "resultFile"),
		Error:           workforceStringField(payload, "error", "err"),
		Verification:    verification,
		MergedCount:     len(workforceStringSlice(payload["merged_branches"], payload["mergedBranches"])),
		SkippedCount:    len(workforceStringSlice(payload["skipped_branches"], payload["skippedBranches"])),
	}
}

// normalizeWorkforceTeamOrchestration implements the normalize workforce team orchestration operation.
func normalizeWorkforceTeamOrchestration(orchestration BubbleREPLTeamOrchestration) BubbleREPLTeamOrchestration {
	orchestration.Status = normalizeWorkforceStatus(orchestration.Status)
	orchestration.CurrentActivity = strings.TrimSpace(orchestration.CurrentActivity)
	orchestration.ResultSummary = strings.TrimSpace(orchestration.ResultSummary)
	orchestration.ResultFile = strings.TrimSpace(orchestration.ResultFile)
	orchestration.Error = strings.TrimSpace(orchestration.Error)
	orchestration.Verification = normalizeWorkforceStatus(orchestration.Verification)
	if orchestration.Error != "" {
		orchestration.Status = "failed"
	}
	return orchestration
}

// normalizeWorkforceAgent implements the normalize workforce agent operation.
func normalizeWorkforceAgent(agent BubbleREPLAgentStatus) BubbleREPLAgentStatus {
	agent.AgentID = strings.TrimSpace(agent.AgentID)
	agent.TeamID = strings.TrimSpace(agent.TeamID)
	agent.Name = strings.TrimSpace(agent.Name)
	agent.Status = normalizeWorkforceStatus(agent.Status)
	agent.Activity = strings.TrimSpace(agent.Activity)
	agent.Responsibility = strings.TrimSpace(agent.Responsibility)
	agent.Model = strings.TrimSpace(agent.Model)
	agent.Provider = strings.TrimSpace(agent.Provider)
	agent.WorkspaceMode = strings.TrimSpace(agent.WorkspaceMode)
	agent.OutputFile = strings.TrimSpace(agent.OutputFile)
	agent.ManifestFile = strings.TrimSpace(agent.ManifestFile)
	agent.Error = strings.TrimSpace(agent.Error)
	agent.Blocker = strings.TrimSpace(agent.Blocker)
	agent.DerivedState = strings.TrimSpace(agent.DerivedState)
	agent.ResultSummary = strings.TrimSpace(agent.ResultSummary)
	agent.ResultDetail = strings.TrimSpace(agent.ResultDetail)
	agent.Conversation = normalizeWorkforceConversation(agent.Conversation, 6)
	agent.FullConversation = normalizeWorkforceConversation(agent.FullConversation, 200)
	agent.LaneEvents = normalizeWorkforceLaneEvents(agent.LaneEvents)
	if agent.Error != "" {
		agent.Status = "failed"
	} else if agent.Status == "" && agent.DerivedState != "" {
		agent.Status = normalizeWorkforceStatus(agent.DerivedState)
	}
	if agent.Status == "" {
		agent.Status = "unknown"
	}
	return agent
}

// normalizeWorkforceStatus implements the normalize workforce status operation.
func normalizeWorkforceStatus(status string) string {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case "in-progress":
		return "in_progress"
	default:
		return status
	}
}

// isActiveWorkforceStatus implements the is active workforce status operation.
func isActiveWorkforceStatus(status string) bool {
	switch normalizeWorkforceStatus(status) {
	case "created", "running", "working", "in_progress", "active", "queued", "pending", "waiting":
		return true
	default:
		return false
	}
}

// formatWorkforceEventNotice implements the format workforce event notice operation.
func formatWorkforceEventNotice(event BubbleREPLWorkforceEvent) string {
	if workforceEventEmpty(event) {
		return ""
	}
	var lines []string
	lines = append(lines, "Team and agent work")
	for i, team := range event.Teams {
		if i >= 3 {
			lines = append(lines, fmt.Sprintf("... %d more teams", len(event.Teams)-i))
			break
		}
		team = normalizeWorkforceTeam(team)
		lines = append(lines, formatWorkforceTeamLine(team))
		for j, agent := range team.Agents {
			if j >= 4 {
				lines = append(lines, fmt.Sprintf("  ... %d more agents", len(team.Agents)-j))
				break
			}
			lines = append(lines, "  - "+formatWorkforceAgentLine(agent))
		}
	}
	for i, agent := range event.Agents {
		if i >= 4 {
			lines = append(lines, fmt.Sprintf("... %d more agents", len(event.Agents)-i))
			break
		}
		lines = append(lines, "- "+formatWorkforceAgentLine(agent))
	}
	if len(lines) == 1 {
		return ""
	}
	return strings.Join(lines, "\n")
}

// formatWorkforceTeamLine implements the format workforce team line operation.
func formatWorkforceTeamLine(team BubbleREPLTeamStatus) string {
	team = normalizeWorkforceTeam(team)
	label := team.Name
	if label == "" {
		label = team.TeamID
	}
	if label == "" {
		label = "team"
	}
	status := defaultString(team.Status, "unknown")
	agentCount := team.AgentCount
	if agentCount <= 0 {
		agentCount = len(team.Agents)
	}
	return fmt.Sprintf("team %s  %s  agents:%d", label, status, agentCount)
}

// formatWorkforceAgentLine implements the format workforce agent line operation.
func formatWorkforceAgentLine(agent BubbleREPLAgentStatus) string {
	agent = normalizeWorkforceAgent(agent)
	label := workforceAgentLabel(agent)
	status := defaultString(agent.Status, "unknown")
	var route []string
	if agent.Responsibility != "" {
		route = append(route, agent.Responsibility)
	}
	if agent.Model != "" {
		route = append(route, agent.Model)
	}
	if agent.Provider != "" {
		route = append(route, agent.Provider)
	}
	if len(route) > 0 {
		return fmt.Sprintf("%s  %s  %s", label, status, strings.Join(route, " · "))
	}
	return fmt.Sprintf("%s  %s", label, status)
}

// workforceAgentLabel implements the workforce agent label operation.
func workforceAgentLabel(agent BubbleREPLAgentStatus) string {
	agent = normalizeWorkforceAgent(agent)
	if agent.Name != "" {
		return agent.Name
	}
	if agent.Responsibility != "" {
		return agent.Responsibility
	}
	if agent.AgentID != "" {
		return agent.AgentID
	}
	return "agent"
}

// workforceAgentFooterLabel implements the workforce agent footer label operation.
func workforceAgentFooterLabel(agent BubbleREPLAgentStatus) string {
	agent = normalizeWorkforceAgent(agent)
	label := workforceAgentLabel(agent)
	if agent.Responsibility == "" || strings.EqualFold(agent.Responsibility, label) {
		return label
	}
	return label + " (" + agent.Responsibility + ")"
}

// formatWorkforceTeamFooter implements the format workforce team footer operation.
func formatWorkforceTeamFooter(team BubbleREPLTeamStatus) string {
	team = normalizeWorkforceTeam(team)
	total := team.AgentCount
	if total <= 0 {
		total = len(team.Agents)
	}
	running := team.Summary.Running
	if running == 0 && isActiveWorkforceStatus(team.Status) && total > 0 {
		running = total
	}
	names := make([]string, 0, min(3, len(team.Agents)))
	for _, agent := range team.Agents {
		if !isActiveWorkforceStatus(agent.Status) {
			continue
		}
		names = append(names, workforceAgentFooterLabel(agent))
		if len(names) >= 3 {
			break
		}
	}
	detail := ""
	if len(names) > 0 {
		detail = " · " + strings.Join(names, ", ")
	}
	label := team.Name
	if label == "" {
		label = team.TeamID
	}
	if label == "" {
		label = "team"
	}
	return fmt.Sprintf("team %s %s · agents %d/%d%s", label, defaultString(team.Status, "unknown"), running, total, detail)
}

// formatLiveWorkforceTeamLine implements the format live workforce team line operation.
func formatLiveWorkforceTeamLine(team BubbleREPLTeamStatus, width int) string {
	team = normalizeWorkforceTeam(team)
	total := team.AgentCount
	if total <= 0 {
		total = len(team.Agents)
	}
	completed := team.Summary.Completed
	running := team.Summary.Running
	failed := team.Summary.Failed
	if total <= 0 {
		total = completed + running + failed + team.Summary.Unknown
	}
	if total <= 0 {
		total = 1
	}
	label := team.Name
	if label == "" {
		label = team.TeamID
	}
	if label == "" {
		label = "team"
	}
	barWidth := 12
	if width > 96 {
		barWidth = 18
	}
	bar := workforceProgressBar(completed, failed, total, barWidth)
	parts := []string{
		fmt.Sprintf("team %s", label),
		defaultString(team.Status, "unknown"),
		bar,
		fmt.Sprintf("done %d/%d", completed, total),
	}
	if running > 0 {
		parts = append(parts, fmt.Sprintf("run %d", running))
	}
	if failed > 0 {
		parts = append(parts, fmt.Sprintf("fail %d", failed))
	}
	if detail := workforceTeamOrchestrationDetail(team.Orchestration); detail != "" {
		parts = append(parts, detail)
	}
	return workforceStatusStyle.Render(strings.Join(parts, " · "))
}

// workforceTeamOrchestrationDetail implements the workforce team orchestration detail operation.
func workforceTeamOrchestrationDetail(orchestration BubbleREPLTeamOrchestration) string {
	orchestration = normalizeWorkforceTeamOrchestration(orchestration)
	if orchestration.Status == "" {
		return ""
	}
	if orchestration.CurrentActivity != "" {
		return "coord: " + orchestration.CurrentActivity
	}
	switch orchestration.Status {
	case "waiting", "recovering", "merging", "verifying", "synthesizing":
		return "coord: " + orchestration.Status
	case "failed":
		if orchestration.Error != "" {
			return "coord failed: " + orchestration.Error
		}
		return "coord failed"
	case "completed":
		if orchestration.ResultSummary != "" {
			return "coord done: " + orchestration.ResultSummary
		}
		return "coord done"
	default:
		return ""
	}
}

// formatLiveWorkforceAgentLine implements the format live workforce agent line operation.
func formatLiveWorkforceAgentLine(agent BubbleREPLAgentStatus) string {
	return formatLiveWorkforceAgentLineWithFrame(agent, 0)
}

// formatLiveWorkforceAgentLineWithFrame implements the format live workforce agent line with
// frame operation.
func formatLiveWorkforceAgentLineWithFrame(agent BubbleREPLAgentStatus, frame int) string {
	agent = normalizeWorkforceAgent(agent)
	status := defaultString(agent.Status, "unknown")
	parts := []string{workforceAgentLabel(agent), liveWorkforceAgentStatusLabel(status, frame)}
	if agent.Activity != "" {
		parts = append(parts, "now: "+agent.Activity)
	}
	if agent.Responsibility != "" {
		parts = append(parts, agent.Responsibility)
	}
	if agent.Model != "" {
		parts = append(parts, agent.Model)
	}
	if agent.Provider != "" {
		parts = append(parts, agent.Provider)
	}
	if agent.WorkspaceMode != "" {
		parts = append(parts, agent.WorkspaceMode)
	}
	return workforceAgentStyle.Render(strings.Join(parts, "  "))
}

// renderLiveWorkforceAgentBlock implements the render live workforce agent block operation.
func renderLiveWorkforceAgentBlock(agent BubbleREPLAgentStatus, frame, width int) []string {
	agent = normalizeWorkforceAgent(agent)
	lines := []string{fitLine("    "+formatLiveWorkforceAgentLineWithFrame(agent, frame), width)}
	if width < 56 || len(agent.Conversation) == 0 {
		return lines
	}
	const maxConversationLines = 3
	blockWidth := max(24, width-8)
	lines = append(lines, workforceAgentStyle.Render(fitLine("      conversation", width)))
	for i, item := range agent.Conversation {
		if i >= maxConversationLines {
			lines = append(lines, workforceAgentStyle.Render(fitLine(fmt.Sprintf("      | ... %d hidden", len(agent.Conversation)-i), width)))
			break
		}
		prefix := compactWorkforceRole(item.Role) + ": "
		text := strings.Join(strings.Fields(item.Text), " ")
		if text == "" {
			continue
		}
		lines = append(lines, workforceAgentStyle.Render(fitLine("      | "+prefix+text, blockWidth)))
	}
	return lines
}

// compactWorkforceRole implements the compact workforce role operation.
func compactWorkforceRole(role string) string {
	role = strings.ToLower(strings.TrimSpace(role))
	switch role {
	case "assistant":
		return "asst"
	case "user", "tool", "system":
		return role
	case "":
		return "msg"
	default:
		return role
	}
}

// liveWorkforceAgentStatusLabel implements the live workforce agent status label operation.
func liveWorkforceAgentStatusLabel(status string, frame int) string {
	status = normalizeWorkforceStatus(status)
	if status == "" {
		status = "unknown"
	}
	switch status {
	case "completed", "complete", "done":
		return "ok completed"
	case "failed", "error":
		return "x failed"
	case "running", "working", "in_progress", "active":
		return toolRunningStatusStyle(frame).Render("running")
	case "created", "queued", "pending", "waiting":
		return toolRunningStatusStyle(frame).Render(status)
	default:
		return "? " + status
	}
}

// workforceProgressBar implements the workforce progress bar operation.
func workforceProgressBar(completed, failed, total, width int) string {
	if width <= 0 {
		width = 12
	}
	if total <= 0 {
		total = 1
	}
	if completed < 0 {
		completed = 0
	}
	if failed < 0 {
		failed = 0
	}
	if completed > total {
		completed = total
	}
	if failed > total-completed {
		failed = total - completed
	}
	doneCells := completed * width / total
	failedCells := failed * width / total
	if completed > 0 && doneCells == 0 {
		doneCells = 1
	}
	if failed > 0 && failedCells == 0 && doneCells+failedCells < width {
		failedCells = 1
	}
	if doneCells+failedCells > width {
		failedCells = width - doneCells
	}
	pendingCells := width - doneCells - failedCells
	return "[" + strings.Repeat("#", doneCells) + strings.Repeat("!", failedCells) + strings.Repeat("-", pendingCells) + "]"
}

// renderWorkforceBlock implements the render workforce block operation.
func renderWorkforceBlock(content string, width int) []string {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}
	var lines []string
	for i, line := range wrapText(content, max(20, width-2)) {
		if i == 0 {
			lines = append(lines, workforceHeaderStyle.Render("◆ "+line))
			continue
		}
		lines = append(lines, workforceAgentStyle.Render("  "+line))
	}
	lines = append(lines, "")
	return lines
}

// formatWorkforceToolOutput implements the format workforce tool output operation.
func formatWorkforceToolOutput(toolName, output string) []string {
	if normalizeWorkforceToolName(toolName) == "team_create" {
		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &payload); err == nil {
			if report := workforceStringField(payload, "user_report", "userReport"); report != "" {
				return strings.Split(report, "\n")
			}
		}
	}
	event, ok := WorkforceEventFromToolResult(toolName, output)
	if !ok {
		return nil
	}
	notice := formatWorkforceEventNotice(*event)
	if notice == "" {
		return nil
	}
	return strings.Split(notice, "\n")
}

// workforceStringField implements the workforce string field operation.
func workforceStringField(payload map[string]interface{}, names ...string) string {
	for _, name := range names {
		value, ok := payload[name]
		if !ok || value == nil {
			continue
		}
		switch typed := value.(type) {
		case string:
			if trimmed := strings.TrimSpace(typed); trimmed != "" {
				return trimmed
			}
		default:
			text := strings.TrimSpace(fmt.Sprint(typed))
			if text != "" && text != "<nil>" {
				return text
			}
		}
	}
	return ""
}

// workforceStringSlice implements the workforce string slice operation.
func workforceStringSlice(values ...interface{}) []string {
	var out []string
	for _, value := range values {
		switch typed := value.(type) {
		case []interface{}:
			for _, item := range typed {
				if text := strings.TrimSpace(fmt.Sprint(item)); text != "" && text != "<nil>" {
					out = append(out, text)
				}
			}
			return out
		case []string:
			for _, item := range typed {
				if text := strings.TrimSpace(item); text != "" {
					out = append(out, text)
				}
			}
			return out
		case string:
			if text := strings.TrimSpace(typed); text != "" {
				return []string{text}
			}
		}
	}
	return nil
}

// workforceIntField implements the workforce int field operation.
func workforceIntField(payload map[string]interface{}, names ...string) int {
	for _, name := range names {
		value, ok := payload[name]
		if !ok || value == nil {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return int(typed)
		case int:
			return typed
		case json.Number:
			n, _ := typed.Int64()
			return int(n)
		}
	}
	return 0
}

func workforceFirstIntField(payload, nested map[string]interface{}, names ...string) int {
	if value := workforceIntField(payload, names...); value > 0 {
		return value
	}
	if value := workforceIntField(nested, names...); value > 0 {
		return value
	}
	return 0
}

// workforceConversationLines implements the workforce conversation lines operation.
func workforceConversationLines(values ...interface{}) []BubbleREPLAgentConversationLine {
	for _, value := range values {
		switch typed := value.(type) {
		case []interface{}:
			lines := make([]BubbleREPLAgentConversationLine, 0, len(typed))
			for _, item := range typed {
				switch line := item.(type) {
				case string:
					if text := strings.TrimSpace(line); text != "" {
						lines = append(lines, BubbleREPLAgentConversationLine{Role: "message", Text: text})
					}
				case map[string]interface{}:
					role := workforceStringField(line, "role")
					text := workforceStringField(line, "text", "content", "message")
					if strings.TrimSpace(text) != "" {
						lines = append(lines, BubbleREPLAgentConversationLine{Role: role, Text: text})
					}
				}
			}
			if len(lines) > 0 {
				return normalizeWorkforceConversation(lines, 6)
			}
		case []string:
			lines := make([]BubbleREPLAgentConversationLine, 0, len(typed))
			for _, item := range typed {
				if text := strings.TrimSpace(item); text != "" {
					lines = append(lines, BubbleREPLAgentConversationLine{Role: "message", Text: text})
				}
			}
			if len(lines) > 0 {
				return normalizeWorkforceConversation(lines, 6)
			}
		}
	}
	return nil
}

// workforceBlockerText implements the workforce blocker text operation.
func workforceBlockerText(values ...interface{}) string {
	for _, value := range values {
		switch typed := value.(type) {
		case map[string]interface{}:
			message := workforceStringField(typed, "message", "detail", "reason")
			class := workforceStringField(typed, "class", "type", "kind")
			switch {
			case class != "" && message != "":
				return class + ": " + message
			case message != "":
				return message
			case class != "":
				return class
			}
		case string:
			if text := strings.TrimSpace(typed); text != "" {
				return text
			}
		}
	}
	return ""
}

// normalizeWorkforceConversation implements the normalize workforce conversation operation.
func normalizeWorkforceConversation(lines []BubbleREPLAgentConversationLine, maxLines int) []BubbleREPLAgentConversationLine {
	if len(lines) == 0 {
		return nil
	}
	if maxLines <= 0 {
		maxLines = 6
	}
	out := make([]BubbleREPLAgentConversationLine, 0, min(maxLines, len(lines)))
	for _, line := range lines {
		role := strings.TrimSpace(line.Role)
		text := strings.Join(strings.Fields(strings.TrimSpace(line.Text)), " ")
		if text == "" {
			continue
		}
		out = append(out, BubbleREPLAgentConversationLine{Role: role, Text: text})
		if len(out) >= maxLines {
			break
		}
	}
	return out
}

// workforceLaneEvents implements the workforce lane events operation.
func workforceLaneEvents(values ...interface{}) []BubbleREPLLaneEvent {
	for _, value := range values {
		switch typed := value.(type) {
		case []BubbleREPLLaneEvent:
			if len(typed) > 0 {
				return normalizeWorkforceLaneEvents(typed)
			}
		case []interface{}:
			events := make([]BubbleREPLLaneEvent, 0, len(typed))
			for _, item := range typed {
				switch event := item.(type) {
				case string:
					if detail := strings.TrimSpace(event); detail != "" {
						events = append(events, BubbleREPLLaneEvent{Detail: detail})
					}
				case map[string]interface{}:
					events = append(events, BubbleREPLLaneEvent{
						Name:   workforceStringField(event, "name", "event", "type"),
						At:     workforceStringField(event, "at", "time", "timestamp"),
						Detail: workforceStringField(event, "detail", "message", "activity", "text"),
						Data:   event,
					})
				}
			}
			if len(events) > 0 {
				return normalizeWorkforceLaneEvents(events)
			}
		}
	}
	return nil
}

// normalizeWorkforceLaneEvents implements the normalize workforce lane events operation.
func normalizeWorkforceLaneEvents(events []BubbleREPLLaneEvent) []BubbleREPLLaneEvent {
	if len(events) == 0 {
		return nil
	}
	const maxEvents = 20
	start := 0
	if len(events) > maxEvents {
		start = len(events) - maxEvents
	}
	out := make([]BubbleREPLLaneEvent, 0, len(events)-start)
	for _, event := range events[start:] {
		event.Name = strings.TrimSpace(event.Name)
		event.At = strings.TrimSpace(event.At)
		event.Detail = strings.Join(strings.Fields(strings.TrimSpace(event.Detail)), " ")
		if event.Name == "" && event.At == "" && event.Detail == "" && len(event.Data) == 0 {
			continue
		}
		out = append(out, event)
	}
	return out
}

// workforceMap implements the workforce map operation.
func workforceMap(value interface{}) map[string]interface{} {
	item, _ := value.(map[string]interface{})
	return item
}

// workforceMapSlice implements the workforce map slice operation.
func workforceMapSlice(value interface{}) []map[string]interface{} {
	raw, ok := value.([]interface{})
	if !ok {
		return nil
	}
	items := make([]map[string]interface{}, 0, len(raw))
	for _, value := range raw {
		if item := workforceMap(value); item != nil {
			items = append(items, item)
		}
	}
	return items
}
