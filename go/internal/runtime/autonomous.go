// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/modelrouting"
)

type autonomousInput struct {
	Action           string             `json:"action,omitempty"`
	Objective        string             `json:"objective,omitempty"`
	TeamID           string             `json:"team_id,omitempty"`
	CWD              string             `json:"cwd,omitempty"`
	Model            string             `json:"model,omitempty"`
	Provider         string             `json:"provider,omitempty"`
	BaseURL          string             `json:"base_url,omitempty"`
	BaseURLCamel     string             `json:"baseURL,omitempty"`
	Privacy          string             `json:"privacy,omitempty"`
	LaneCount        int                `json:"lane_count,omitempty"`
	Lanes            []autonomousLaneIn `json:"lanes,omitempty"`
	IsolateWorkspace *bool              `json:"isolate_workspace,omitempty"`
	Wait             bool               `json:"wait,omitempty"`
	TimeoutSeconds   int                `json:"timeout_seconds,omitempty"`
}

type autonomousLaneIn struct {
	Name                  string   `json:"name,omitempty"`
	Description           string   `json:"description,omitempty"`
	Prompt                string   `json:"prompt,omitempty"`
	SubagentType          string   `json:"subagent_type,omitempty"`
	Responsibility        string   `json:"responsibility,omitempty"`
	Privacy               string   `json:"privacy,omitempty"`
	Complexity            string   `json:"complexity,omitempty"`
	RequiredCapabilities  []string `json:"required_capabilities,omitempty"`
	PreferredCapabilities []string `json:"preferred_capabilities,omitempty"`
	HasImageInput         bool     `json:"has_image_input,omitempty"`
	OutputKind            string   `json:"output_kind,omitempty"`
	ToolUsing             *bool    `json:"tool_using,omitempty"`
	Model                 string   `json:"model,omitempty"`
	Provider              string   `json:"provider,omitempty"`
	BaseURL               string   `json:"base_url,omitempty"`
	BaseURLCamel          string   `json:"baseURL,omitempty"`
}

type autonomousLaunchResult struct {
	Mode           string                   `json:"mode"`
	Action         string                   `json:"action"`
	Objective      string                   `json:"objective,omitempty"`
	TeamID         string                   `json:"team_id,omitempty"`
	Team           map[string]interface{}   `json:"team,omitempty"`
	Lanes          []map[string]interface{} `json:"lanes,omitempty"`
	Status         string                   `json:"status"`
	Waited         bool                     `json:"waited,omitempty"`
	Warnings       []string                 `json:"warnings,omitempty"`
	Next           []string                 `json:"next,omitempty"`
	TimeoutSeconds int                      `json:"timeout_seconds,omitempty"`
}

// handleAutonomousBuiltin implements the handle autonomous builtin operation.
func handleAutonomousBuiltin(input string) (string, error) {
	return handleAutonomousBuiltinWithContext(context.Background(), input)
}

// handleAutonomousBuiltinWithContext implements the handle autonomous builtin with context operation.
func handleAutonomousBuiltinWithContext(ctx context.Context, input string) (string, error) {
	var params autonomousInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Objective = strings.TrimSpace(input)
	}
	params.Action = strings.ToLower(strings.TrimSpace(params.Action))
	if params.Action == "" {
		params.Action = "start"
	}
	switch params.Action {
	case "start", "run":
		return startAutonomousTeam(ctx, params)
	case "status", "get", "show":
		return autonomousTeamStatus(params.TeamID)
	default:
		return "", fmt.Errorf("unknown autonomous action %q", params.Action)
	}
}

// startAutonomousTeam implements the start autonomous team operation.
func startAutonomousTeam(ctx context.Context, params autonomousInput) (string, error) {
	objective := strings.TrimSpace(params.Objective)
	if objective == "" {
		return "", fmt.Errorf("autonomous requires objective")
	}
	lanes := buildAutonomousLanes(params)
	taskInputs := make([]map[string]interface{}, 0, len(lanes))
	for _, lane := range lanes {
		task := map[string]interface{}{
			"name":              lane.Name,
			"description":       lane.Description,
			"prompt":            lane.Prompt,
			"subagent_type":     lane.SubagentType,
			"responsibility":    autonomousLaneResponsibility(lane),
			"isolate_workspace": true,
			"workflow_phase":    0,
		}
		if strings.TrimSpace(lane.Complexity) != "" {
			task["complexity"] = strings.TrimSpace(lane.Complexity)
		}
		privacy := strings.TrimSpace(lane.Privacy)
		if privacy == "" {
			privacy = strings.TrimSpace(params.Privacy)
		}
		if privacy != "" {
			task["privacy"] = privacy
		}
		if len(lane.RequiredCapabilities) > 0 {
			task["required_capabilities"] = lane.RequiredCapabilities
		}
		if len(lane.PreferredCapabilities) > 0 {
			task["preferred_capabilities"] = lane.PreferredCapabilities
		}
		if lane.HasImageInput {
			task["has_image_input"] = true
		}
		if strings.TrimSpace(lane.OutputKind) != "" {
			task["output_kind"] = strings.TrimSpace(lane.OutputKind)
		}
		if lane.ToolUsing != nil {
			task["tool_using"] = *lane.ToolUsing
		}
		if params.IsolateWorkspace != nil {
			task["isolate_workspace"] = *params.IsolateWorkspace
		}
		if strings.TrimSpace(params.CWD) != "" {
			task["workspace_dir"] = params.CWD
		}
		model := strings.TrimSpace(lane.Model)
		if model == "" {
			model = strings.TrimSpace(params.Model)
		}
		if model != "" {
			task["model"] = model
		}
		provider := strings.TrimSpace(lane.Provider)
		if provider == "" {
			provider = strings.TrimSpace(params.Provider)
		}
		if provider != "" {
			task["provider"] = provider
		}
		baseURL := strings.TrimSpace(lane.BaseURL)
		if baseURL == "" {
			baseURL = strings.TrimSpace(lane.BaseURLCamel)
		}
		if baseURL == "" {
			baseURL = strings.TrimSpace(params.BaseURL)
		}
		if baseURL == "" {
			baseURL = strings.TrimSpace(params.BaseURLCamel)
		}
		if baseURL != "" {
			task["base_url"] = baseURL
		}
		taskInputs = append(taskInputs, task)
	}

	payload, _ := json.Marshal(map[string]interface{}{
		"name":  autonomousTeamName(objective),
		"tasks": taskInputs,
	})
	raw, err := handleTeamCreateBuiltin(string(payload))
	if err != nil {
		return "", err
	}
	var team map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &team); err != nil {
		return "", fmt.Errorf("decode team_create output: %w", err)
	}
	result := autonomousLaunchResult{
		Mode:      "autonomous",
		Action:    "start",
		Objective: objective,
		Team:      team,
		Status:    stringValue(team["status"]),
		Next: []string{
			"/autonomous status " + stringValue(team["team_id"]),
			"Use team_get with the returned team_id to inspect coworker lane progress.",
		},
	}
	result.TeamID = stringValue(team["team_id"])
	if warnings, ok := team["warnings"].([]interface{}); ok {
		for _, warning := range warnings {
			if text := strings.TrimSpace(fmt.Sprint(warning)); text != "" {
				result.Warnings = append(result.Warnings, text)
			}
		}
	}
	if agents, ok := team["agents"].([]interface{}); ok {
		for _, agent := range agents {
			if m, ok := agent.(map[string]interface{}); ok {
				result.Lanes = append(result.Lanes, m)
			}
		}
	}
	if params.Wait {
		timeout := params.TimeoutSeconds
		if timeout > 0 {
			result.TimeoutSeconds = timeout
		}
		status, waitErr := waitAutonomousTeam(ctx, result.TeamID, time.Duration(timeout)*time.Second)
		if waitErr != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("wait failed: %v", waitErr))
		}
		if status != nil {
			result.Waited = true
			result.Team = status
			result.Status = stringValue(status["status"])
		}
	}
	return toJSON(result)
}

// autonomousTeamStatus implements the autonomous team status operation.
func autonomousTeamStatus(teamID string) (string, error) {
	teamID = strings.TrimSpace(teamID)
	if teamID == "" {
		return "", fmt.Errorf("autonomous status requires team_id")
	}
	raw, err := handleTeamGetBuiltin(mustJSON(map[string]interface{}{"team_id": teamID}))
	if err != nil {
		return "", err
	}
	var team map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &team); err != nil {
		return "", fmt.Errorf("decode team_get output: %w", err)
	}
	return toJSON(autonomousLaunchResult{
		Mode:   "autonomous",
		Action: "status",
		TeamID: teamID,
		Team:   team,
		Status: stringValue(team["status"]),
	})
}

// waitAutonomousTeam implements the wait autonomous team operation.
func waitAutonomousTeam(parent context.Context, teamID string, timeout time.Duration) (map[string]interface{}, error) {
	if teamID == "" {
		return nil, nil
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx := parent
	cancel := func() {}
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(parent, timeout)
	}
	defer cancel()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		raw, err := handleTeamGetBuiltin(mustJSON(map[string]interface{}{"team_id": teamID}))
		if err == nil {
			var team map[string]interface{}
			if json.Unmarshal([]byte(raw), &team) == nil {
				status := stringValue(team["status"])
				if teamOrchestrationActive(team) {
					status = TeamRunning.String()
				}
				if status == TeamCompleted.String() || status == TeamFailed.String() || status == TeamDeleted.String() {
					return team, nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

// teamOrchestrationActive implements the team orchestration active operation.
func teamOrchestrationActive(team map[string]interface{}) bool {
	if team == nil {
		return false
	}
	orchestration, _ := team["orchestration"].(map[string]interface{})
	if orchestration == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(stringValue(orchestration["status"]))) {
	case "waiting", "merging", "verifying", "synthesizing":
		return true
	default:
		return false
	}
}

// buildAutonomousLanes implements the build autonomous lanes operation.
func buildAutonomousLanes(params autonomousInput) []autonomousLaneIn {
	if len(params.Lanes) > 0 {
		lanes := make([]autonomousLaneIn, 0, len(params.Lanes))
		for _, lane := range params.Lanes {
			lane.Name = strings.TrimSpace(lane.Name)
			lane.Description = strings.TrimSpace(lane.Description)
			lane.Prompt = strings.TrimSpace(lane.Prompt)
			lane.SubagentType = strings.TrimSpace(lane.SubagentType)
			lane.Model = strings.TrimSpace(lane.Model)
			lane.Provider = strings.TrimSpace(lane.Provider)
			lane.BaseURL = strings.TrimSpace(lane.BaseURL)
			lane.BaseURLCamel = strings.TrimSpace(lane.BaseURLCamel)
			lane.Responsibility = strings.TrimSpace(lane.Responsibility)
			lane.Privacy = strings.TrimSpace(lane.Privacy)
			lane.Complexity = strings.TrimSpace(lane.Complexity)
			lane.OutputKind = strings.TrimSpace(lane.OutputKind)
			if lane.Prompt == "" {
				lane.Prompt = autonomousLanePrompt(params.Objective, lane.Name, lane.Description, lane.SubagentType)
			}
			if lane.Description == "" {
				lane.Description = lane.Name
			}
			if lane.Name == "" {
				lane.Name = slugForAutonomousLane(lane.Description)
			}
			if lane.SubagentType == "" {
				lane.SubagentType = "general-purpose"
			}
			if lane.Responsibility == "" {
				lane.Responsibility = autonomousLaneResponsibility(lane)
			}
			if lane.Privacy == "" {
				lane.Privacy = strings.TrimSpace(params.Privacy)
			}
			lanes = append(lanes, lane)
		}
		return lanes
	}
	count := params.LaneCount
	if count <= 0 {
		count = DetectParallelism().AgentLaneParallelism
	}
	maxLanes := DetectParallelism().AgentLaneParallelism
	if maxLanes < 3 {
		maxLanes = 3
	}
	if count > maxLanes {
		count = maxLanes
	}
	defaults := autonomousDefaultLanesFromSettings(params)
	lanes := make([]autonomousLaneIn, 0, count)
	for i := 0; i < count && i < len(defaults); i++ {
		lane := defaults[i]
		lane.Privacy = strings.TrimSpace(params.Privacy)
		lane.Prompt = autonomousLanePrompt(params.Objective, lane.Name, lane.Description, lane.SubagentType)
		lanes = append(lanes, lane)
	}
	return lanes
}

// autonomousDefaultLanesFromSettings loads default coworker lane responsibilities from
// .tastecode/settings.json (teamAgent.responsibilities). Defaults are still supplied by
// config.DefaultTeamAgentSettings for new/missing settings files, but the active
// responsibility list now lives in settings rather than autonomous lane code.
func autonomousDefaultLanesFromSettings(params autonomousInput) []autonomousLaneIn {
	workspace := strings.TrimSpace(params.CWD)
	if workspace == "" {
		if cwd, err := os.Getwd(); err == nil {
			workspace = cwd
		}
	}
	if abs, err := filepath.Abs(workspace); err == nil {
		workspace = abs
	}
	settings := config.DefaultTeamAgentSettings()
	if workspace != "" {
		if view, err := config.LoadWorkspaceSettingsView(workspace); err == nil && view != nil {
			settings = view.Settings.TeamAgent
		}
	}
	lanes := make([]autonomousLaneIn, 0, len(settings.Responsibilities))
	for _, item := range settings.Responsibilities {
		lane := autonomousLaneIn{
			Name:           strings.TrimSpace(item.Name),
			Description:    strings.TrimSpace(item.Description),
			SubagentType:   strings.TrimSpace(item.SubagentType),
			Responsibility: strings.TrimSpace(item.Responsibility),
		}
		if lane.Name == "" && lane.Description == "" && lane.SubagentType == "" && lane.Responsibility == "" {
			continue
		}
		lanes = append(lanes, lane)
	}
	if len(lanes) == 0 {
		for _, item := range config.DefaultTeamAgentSettings().Responsibilities {
			lanes = append(lanes, autonomousLaneIn{Name: item.Name, Description: item.Description, SubagentType: item.SubagentType, Responsibility: item.Responsibility})
		}
	}
	return lanes
}

// autonomousLaneResponsibility implements the autonomous lane responsibility operation.
func autonomousLaneResponsibility(lane autonomousLaneIn) string {
	if normalized := modelrouting.NormalizeResponsibility(lane.Responsibility); normalized != "" {
		return string(normalized)
	}
	return string(modelrouting.ClassifyResponsibility(modelrouting.ResponsibilityInput{
		SubagentType: lane.SubagentType,
		LaneName:     lane.Name,
		Description:  lane.Description,
		Prompt:       lane.Prompt,
		ToolUsing:    true,
	}))
}

// autonomousLanePrompt implements the autonomous lane prompt operation.
func autonomousLanePrompt(objective, name, description, subagentType string) string {
	return fmt.Sprintf(`Autonomous cowork lane: %s

Objective:
%s

Lane responsibility:
%s

Coordination contract:
- You are one coworker lane in a multi-agent autonomous team.
- Work only on your lane responsibility and do not undo changes from other lanes.
- Prefer direct code edits and concrete verification when your lane type allows it.
- Before broad grep/read scans, use knowledge graph tools when available: knowledge_graph_status, knowledge_graph_update when the graph or embeddings are stale/missing and allowed, knowledge_graph_architecture for architecture/discovery, knowledge_graph_related_context, knowledge_graph_impact, and knowledge_graph_review_context.
- QA and review lanes should use knowledge_graph_review_context for changed files before final verification.
- QA and review lanes must map the requested objective/plan items to concrete evidence: files checked, commands run, result, remaining risks, and whether each item is satisfied, blocked, or unverified.
- Do not report absolute "no bugs"; report only the reviewed scope and residual risk. Any blocking defect, failed command, or unverified critical requirement prevents a pass recommendation.
- Report changed files, commands run, blockers, and residual risks.
- If another lane should handle a concern, note the handoff clearly instead of expanding scope.

Subagent type: %s`, strings.TrimSpace(name), strings.TrimSpace(objective), strings.TrimSpace(description), strings.TrimSpace(subagentType))
}

// autonomousTeamName implements the autonomous team name operation.
func autonomousTeamName(objective string) string {
	name := slugForAutonomousLane(objective)
	if name == "" {
		return "autonomous"
	}
	if len(name) > 48 {
		name = strings.Trim(name[:48], "-")
	}
	return "autonomous-" + name
}

// slugForAutonomousLane implements the slug for autonomous lane operation.
func slugForAutonomousLane(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// stringValue implements the string value operation.
func stringValue(value interface{}) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// mustJSON implements the must json operation.
func mustJSON(value interface{}) string {
	data, _ := json.Marshal(value)
	return string(data)
}
