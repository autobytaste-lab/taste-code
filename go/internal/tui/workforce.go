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

func isWorkforceTool(toolName string) bool {
	switch normalizeWorkforceToolName(toolName) {
	case "team_create", "team_get", "team_list", "autonomous", "automation", "agent":
		return true
	default:
		return false
	}
}

func workforceEventEmpty(event BubbleREPLWorkforceEvent) bool {
	return len(event.Teams) == 0 && len(event.Agents) == 0
}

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
	for _, agentMap := range workforceMapSlice(payload["agents"]) {
		if agent := normalizeWorkforceAgent(workforceAgentFromMap(agentMap)); agent.AgentID != "" {
			team.Agents = append(team.Agents, agent)
		}
	}
	return team
}

func workforceAgentFromMap(payload map[string]interface{}) BubbleREPLAgentStatus {
	if payload == nil {
		return BubbleREPLAgentStatus{}
	}
	return BubbleREPLAgentStatus{
		AgentID:        workforceStringField(payload, "agent_id", "agentId", "id"),
		Name:           workforceStringField(payload, "name"),
		Status:         workforceStringField(payload, "status", "derivedState", "derived_state"),
		Activity:       workforceStringField(payload, "current_activity", "currentActivity", "activity"),
		Responsibility: workforceStringField(payload, "responsibility"),
		Model:          workforceStringField(payload, "model"),
		Provider:       workforceStringField(payload, "provider"),
		WorkspaceMode:  workforceStringField(payload, "workspace_mode", "workspaceMode"),
	}
}

func normalizeWorkforceTeam(team BubbleREPLTeamStatus) BubbleREPLTeamStatus {
	team.TeamID = strings.TrimSpace(team.TeamID)
	team.Name = strings.TrimSpace(team.Name)
	team.Status = normalizeWorkforceStatus(team.Status)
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
	return team
}

func normalizeWorkforceAgent(agent BubbleREPLAgentStatus) BubbleREPLAgentStatus {
	agent.AgentID = strings.TrimSpace(agent.AgentID)
	agent.Name = strings.TrimSpace(agent.Name)
	agent.Status = normalizeWorkforceStatus(agent.Status)
	agent.Activity = strings.TrimSpace(agent.Activity)
	agent.Responsibility = strings.TrimSpace(agent.Responsibility)
	agent.Model = strings.TrimSpace(agent.Model)
	agent.Provider = strings.TrimSpace(agent.Provider)
	agent.WorkspaceMode = strings.TrimSpace(agent.WorkspaceMode)
	if agent.Status == "" {
		agent.Status = "unknown"
	}
	return agent
}

func normalizeWorkforceStatus(status string) string {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case "in-progress":
		return "in_progress"
	default:
		return status
	}
}

func isActiveWorkforceStatus(status string) bool {
	switch normalizeWorkforceStatus(status) {
	case "created", "running", "working", "in_progress", "active", "queued", "pending", "waiting":
		return true
	default:
		return false
	}
}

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
		names = append(names, workforceAgentLabel(agent))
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
	return workforceStatusStyle.Render(strings.Join(parts, " · "))
}

func formatLiveWorkforceAgentLine(agent BubbleREPLAgentStatus) string {
	agent = normalizeWorkforceAgent(agent)
	status := defaultString(agent.Status, "unknown")
	parts := []string{workforceAgentLabel(agent), status}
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

func formatWorkforceToolOutput(toolName, output string) []string {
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

func workforceMap(value interface{}) map[string]interface{} {
	item, _ := value.(map[string]interface{})
	return item
}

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
