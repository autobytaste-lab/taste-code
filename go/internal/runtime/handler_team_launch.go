// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Built-in team creation, lane launch, and workflow planning handlers.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/modelrouting"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

const (
	defaultMaxTeamCreateAgents = 16
	maxTeamCreateAgentsEnvVar  = "TASTECODE_MAX_TEAM_AGENTS"
)

type teamAgentLaunch struct {
	TaskID                string
	Prompt                string
	Description           string
	SubagentType          string
	Name                  string
	Model                 string
	Provider              string
	BaseURL               string
	OpenAIAPI             string
	Auth                  string
	OAuthProvider         string
	OAuthTokenEnv         string
	OAuthTokenPath        string
	Responsibility        string
	Privacy               string
	MergePolicy           string
	Complexity            string
	RequiredCapabilities  []string
	PreferredCapabilities []string
	HasImageInput         bool
	OutputKind            string
	ToolUsing             *bool
	Isolate               *bool
	WorkspaceDir          string
	WorkflowPhase         *int
}

type teamWorkflowPlan struct {
	Mode       string              `json:"mode"`
	Phases     []teamWorkflowPhase `json:"phases"`
	Sequential bool                `json:"sequential"`
}

type teamWorkflowPhase struct {
	Index    int               `json:"index"`
	Name     string            `json:"name"`
	Launches []teamAgentLaunch `json:"-"`
	Tasks    []string          `json:"tasks"`
	Roles    []string          `json:"roles"`
}

// handleTeamCreateBuiltin handles team creation.
func handleTeamCreateBuiltin(input string) (string, error) {
	return handleTeamCreateBuiltinWithDefaults(input, AgentDefaultRoute{}, nil)
}

// handleTeamCreateBuiltinWithDefaults implements the handle team create builtin with defaults
// operation.
func handleTeamCreateBuiltinWithDefaults(input string, defaults AgentDefaultRoute, publisher TeamMonitorPublisher) (string, error) {
	var params struct {
		Name        string        `json:"name"`
		Tasks       []interface{} `json:"tasks"`
		Agents      []interface{} `json:"agents"`
		Lanes       []interface{} `json:"lanes"`
		PlanningDir string        `json:"planning_dir"`
		Cwd         string        `json:"cwd"`
		Phase       string        `json:"phase"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid team_create input: %w", err)
	}
	params.Name = strings.TrimSpace(params.Name)
	rawItems := make([]interface{}, 0, len(params.Tasks)+len(params.Agents)+len(params.Lanes))
	rawItems = append(rawItems, params.Tasks...)
	rawItems = append(rawItems, params.Agents...)
	rawItems = append(rawItems, params.Lanes...)
	logger.Default().Debug("team_create requested", "name", params.Name, "raw_task_count", len(params.Tasks), "raw_agent_count", len(params.Agents), "raw_lane_count", len(params.Lanes), "raw_item_count", len(rawItems))

	taskIDs := make([]string, 0, len(rawItems))
	launches := make([]teamAgentLaunch, 0, len(rawItems))
	warnings := []string{}
	for _, task := range rawItems {
		taskMap, ok := task.(map[string]interface{})
		if !ok {
			continue
		}
		if taskID := teamCreateTaskID(taskMap); taskID != "" {
			taskIDs = append(taskIDs, taskID)
			if existing := defaultTaskRegistry.Get(taskID); existing != nil {
				description := ""
				if existing.Description != nil {
					description = *existing.Description
				}
				launch := teamAgentLaunchFromMap(taskMap, params.Cwd, existing.Prompt, description)
				launch.TaskID = taskID
				launches = append(launches, launch)
			} else if launch := teamAgentLaunchFromMap(taskMap, params.Cwd, "", ""); strings.TrimSpace(launch.Prompt) != "" {
				launch.TaskID = taskID
				launches = append(launches, launch)
				warnings = append(warnings, fmt.Sprintf("task %s is not in the local task registry; launching from provided lane prompt", taskID))
			} else {
				warnings = append(warnings, fmt.Sprintf("task %s is not in the local task registry; skipped agent launch", taskID))
			}
			continue
		}
		launch := teamAgentLaunchFromMap(taskMap, params.Cwd, "", "")
		if strings.TrimSpace(launch.Prompt) == "" {
			continue
		}
		created := defaultTaskRegistry.Create(launch.Prompt, launch.Description)
		taskIDs = append(taskIDs, created.TaskID)
		launch.TaskID = created.TaskID
		launches = append(launches, launch)
	}
	if len(taskIDs) == 0 {
		planningLaunches, planningWarnings, err := buildPlanningTeamLaunches(params.Cwd, params.PlanningDir, params.Phase)
		warnings = append(warnings, planningWarnings...)
		if err != nil {
			return "", err
		}
		for _, launch := range planningLaunches {
			created := defaultTaskRegistry.Create(launch.Prompt, launch.Description)
			launch.TaskID = created.TaskID
			taskIDs = append(taskIDs, created.TaskID)
			launches = append(launches, launch)
		}
	}
	if len(taskIDs) == 0 {
		return "", fmt.Errorf("team_create requires at least one task prompt, task_id, or readable .planning roadmap")
	}
	if err := validateTeamCreateLaunchLimit(len(launches)); err != nil {
		return "", err
	}
	if params.Name == "" {
		for _, launch := range launches {
			for _, candidate := range []string{launch.Name, launch.Description, launch.Prompt, launch.TaskID} {
				if name := compactTeamName(candidate); name != "" {
					params.Name = name
					break
				}
			}
			if params.Name != "" {
				break
			}
		}
		for _, taskID := range taskIDs {
			if params.Name != "" {
				break
			}
			params.Name = compactTeamName(taskID)
		}
		if params.Name == "" {
			params.Name = "team"
		}
	}

	workflow := planTeamWorkflow(launches)
	initialLaunches := launches
	if workflow.Sequential && len(workflow.Phases) > 0 {
		initialLaunches = workflow.Phases[0].Launches
	}
	workspaceRoot := resolvedTeamWorkspaceDir(params.Cwd, launches)
	team := defaultTeamRegistry.Create(params.Name, taskIDs)
	agentIDs, agents, launchWarnings := launchTeamAgentBatch(initialLaunches, defaults, team.TeamID, workspaceRoot, publisher)
	warnings = append(warnings, launchWarnings...)
	if len(agentIDs) > 0 {
		if updated, ok := defaultTeamRegistry.AppendAgentIDs(team.TeamID, agentIDs...); ok {
			team = updated
		}
	}
	for _, agentID := range agentIDs {
		if manifest, err := tools.AssignAgentToTeam(agentID, team.TeamID); err != nil {
			warnings = append(warnings, fmt.Sprintf("agent %s team assignment metadata could not be persisted: %v", agentID, err))
		} else if strings.EqualFold(strings.TrimSpace(manifest.Status), "failed") {
			message := "agent lane failed"
			if manifest.Error != nil && strings.TrimSpace(*manifest.Error) != "" {
				message = strings.TrimSpace(*manifest.Error)
			}
			_, _ = workledger.Append(workledger.Event{
				Type:          "lane.failed",
				WorkspaceRoot: workspaceRoot,
				TeamID:        team.TeamID,
				AgentID:       agentID,
				Status:        "failed",
				Message:       message,
				Data: map[string]any{
					"manifest_file": manifest.ManifestFile,
					"output_file":   manifest.OutputFile,
				},
			})
		}
	}
	recordTeamWorkLedgerEvent(team, workspaceRoot, "team.created", "team created")
	publishTeamMonitorEvent(publisher, TeamMonitorEvent{
		Type:   TeamMonitorEventTeamCreated,
		TeamID: team.TeamID,
		Payload: map[string]any{
			"name":                team.Name,
			"status":              team.Status.String(),
			"task_ids":            append([]string(nil), team.TaskIDs...),
			"agent_ids":           append([]string(nil), team.AgentIDs...),
			"planned_agent_count": len(launches),
			"workspace_root":      workspaceRoot,
		},
	})
	for _, agentID := range agentIDs {
		publishTeamMonitorEvent(publisher, TeamMonitorEvent{
			Type:    TeamMonitorEventAgentCreated,
			TeamID:  team.TeamID,
			AgentID: agentID,
			LaneID:  agentID,
			Payload: map[string]any{
				"status":         "assigned",
				"message":        "agent lane assigned to team",
				"workspace_root": workspaceRoot,
			},
		})
		_, _ = workledger.Append(workledger.Event{
			Type:          "lane.assigned",
			WorkspaceRoot: workspaceRoot,
			TeamID:        team.TeamID,
			AgentID:       agentID,
			Status:        "assigned",
			Message:       "agent lane assigned to team",
		})
	}
	orchestratorOpts := teamOrchestratorOptions{
		WorkspaceDir: workspaceRoot,
		Enabled:      true,
		Publisher:    publisher,
	}
	if workflow.Sequential {
		startTeamWorkflowOrchestrator(defaultTeamRegistry, team, workflow, orchestratorOpts, defaults, agentIDs)
		team = waitForTeamWorkflowLaunchProgress(defaultTeamRegistry, team.TeamID, len(launches), 750*time.Millisecond)
		agentIDs = append([]string(nil), team.AgentIDs...)
		agents = teamAgentSummariesFromManifests(agentIDs, taskIDs)
	} else {
		startTeamOrchestrator(defaultTeamRegistry, team, orchestratorOpts)
	}
	if updated, ok := defaultTeamRegistry.Get(team.TeamID); ok {
		team = updated
	}
	logger.Default().Debug("team_create completed", "team_id", team.TeamID, "name", team.Name, "task_count", len(taskIDs), "agent_count", len(agentIDs), "warnings", warnings)
	for _, taskID := range taskIDs {
		if err := defaultTaskRegistry.AssignTeam(taskID, team.TeamID); err != nil {
			// Existing external task IDs may not be in the local registry yet.
			continue
		}
	}
	result, _ := toJSON(map[string]interface{}{
		"team_id":              team.TeamID,
		"name":                 team.Name,
		"user_report":          teamCreateUserReport(team, len(agentIDs), len(launches)),
		"task_count":           len(team.TaskIDs),
		"task_ids":             team.TaskIDs,
		"agent_count":          len(agentIDs),
		"planned_agent_count":  len(launches),
		"launched_agent_count": len(agentIDs),
		"agent_ids":            agentIDs,
		"agents":               agents,
		"status":               team.Status.String(),
		"orchestration":        buildTeamOrchestrationSnapshot(team.Orchestration),
		"workflow":             buildTeamWorkflowSnapshot(workflow),
		"created_at":           team.CreatedAt,
		"warnings":             warnings,
	})
	return result, nil
}

func validateTeamCreateLaunchLimit(count int) error {
	limit := maxTeamCreateAgents()
	if limit <= 0 || count <= limit {
		return nil
	}
	return fmt.Errorf("team_create would launch %d agents, above %s=%d; reduce tasks/lanes or raise %s intentionally", count, maxTeamCreateAgentsEnvVar, limit, maxTeamCreateAgentsEnvVar)
}

func maxTeamCreateAgents() int {
	raw := strings.TrimSpace(os.Getenv(maxTeamCreateAgentsEnvVar))
	if raw == "" {
		return defaultMaxTeamCreateAgents
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return defaultMaxTeamCreateAgents
	}
	if value < 0 {
		return defaultMaxTeamCreateAgents
	}
	return value
}

// teamCreateUserReport returns the short, user-facing status that assistants
// should show after team_create instead of narrating creation internals.
func teamCreateUserReport(team Team, launchedAgents, plannedAgents int) string {
	count := launchedAgents
	if count <= 0 {
		count = plannedAgents
	}
	agentLabel := "agents"
	if count == 1 {
		agentLabel = "agent"
	}
	name := strings.TrimSpace(team.Name)
	if name == "" {
		name = "Team"
	}
	if count <= 0 {
		return fmt.Sprintf("%s started. You can monitor progress in the sidebar.", name)
	}
	return fmt.Sprintf("%s started with %d %s. You can monitor progress in the sidebar.", name, count, agentLabel)
}

func publishTeamMonitorEvent(publisher TeamMonitorPublisher, event TeamMonitorEvent) {
	if publisher == nil {
		return
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	publisher.Publish(event)
}

// recordTeamWorkLedgerEvent implements the record team work ledger event operation.
func recordTeamWorkLedgerEvent(team Team, workspaceRoot, eventType, message string) {
	recordTeamWorkLedgerEventWithData(team, workspaceRoot, eventType, message, nil)
}

// recordTeamWorkLedgerEventWithData implements the record team work ledger event with data operation.
func recordTeamWorkLedgerEventWithData(team Team, workspaceRoot, eventType, message string, extra map[string]any) {
	data := map[string]any{
		"name":        team.Name,
		"task_count":  len(team.TaskIDs),
		"agent_count": len(team.AgentIDs),
		"task_ids":    append([]string(nil), team.TaskIDs...),
		"agent_ids":   append([]string(nil), team.AgentIDs...),
	}
	if team.Orchestration != nil {
		data["orchestration_status"] = team.Orchestration.Status.String()
		data["orchestration_activity"] = team.Orchestration.CurrentActivity
		data["orchestration_error"] = team.Orchestration.Error
		data["orchestration_result_summary"] = team.Orchestration.ResultSummary
		data["orchestration_workspace_dir"] = team.Orchestration.WorkspaceDir
	}
	for key, value := range extra {
		if strings.TrimSpace(key) != "" {
			data[key] = value
		}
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

// buildPlanningTeamLaunches implements the build planning team launches operation.
func buildPlanningTeamLaunches(cwd, planningDir, phaseFilter string) ([]teamAgentLaunch, []string, error) {
	resolved, workspaceDir, err := resolvePlanningDir(cwd, planningDir)
	if err != nil {
		return nil, nil, err
	}
	roadmapPath := filepath.Join(resolved, "ROADMAP.md")
	roadmap, err := os.ReadFile(roadmapPath)
	if err != nil {
		return buildFallbackPlanningLaunch(resolved, workspaceDir, err)
	}
	phases := parsePlanningRoadmapPhases(string(roadmap), strings.TrimSpace(phaseFilter))
	if len(phases) == 0 {
		return buildFallbackPlanningLaunch(resolved, workspaceDir, nil)
	}
	launches := make([]teamAgentLaunch, 0, len(phases))
	for _, phase := range phases {
		prompt := planningPhasePrompt(resolved, workspaceDir, roadmapPath, phase)
		description := compactTeamName("Planning " + phase.Title)
		if description == "" {
			description = "Execute .planning roadmap task"
		}
		name := compactTeamName(phase.Title)
		launches = append(launches, teamAgentLaunch{
			Prompt:         prompt,
			Description:    description,
			Name:           name,
			Responsibility: "implement",
			WorkspaceDir:   workspaceDir,
			Isolate:        boolPtr(true),
		})
	}
	return launches, nil, nil
}

// resolvedTeamWorkspaceDir implements the resolved team workspace dir operation.
func resolvedTeamWorkspaceDir(cwd string, launches []teamAgentLaunch) string {
	if workspace := strings.TrimSpace(cwd); workspace != "" {
		if abs, err := filepath.Abs(workspace); err == nil {
			return abs
		}
		return workspace
	}
	for _, launch := range launches {
		if workspace := strings.TrimSpace(launch.WorkspaceDir); workspace != "" {
			if abs, err := filepath.Abs(workspace); err == nil {
				return abs
			}
			return workspace
		}
	}
	if workspace, err := os.Getwd(); err == nil {
		return workspace
	}
	return ""
}

// teamCreateTaskID implements the team create task id operation.
func teamCreateTaskID(taskMap map[string]interface{}) string {
	return firstNonEmpty(
		stringValue(taskMap["task_id"]),
		stringValue(taskMap["taskId"]),
		stringValue(taskMap["id"]),
	)
}

// teamAgentLaunchFromMap implements the team agent launch from map operation.
func teamAgentLaunchFromMap(taskMap map[string]interface{}, fallbackWorkspace, existingPrompt, existingDescription string) teamAgentLaunch {
	prompt := firstNonEmpty(
		existingPrompt,
		stringValue(taskMap["prompt"]),
		stringValue(taskMap["instructions"]),
		stringValue(taskMap["instruction"]),
		stringValue(taskMap["goal"]),
		stringValue(taskMap["objective"]),
		stringValue(taskMap["task"]),
		stringValue(taskMap["description"]),
	)
	description := firstNonEmpty(
		existingDescription,
		stringValue(taskMap["description"]),
		stringValue(taskMap["title"]),
		stringValue(taskMap["name"]),
		prompt,
	)
	workspaceDir := firstNonEmpty(
		stringValue(taskMap["workspace_dir"]),
		stringValue(taskMap["workspaceDir"]),
		stringValue(taskMap["cwd"]),
		fallbackWorkspace,
	)
	baseURL := firstNonEmpty(stringValue(taskMap["base_url"]), stringValue(taskMap["baseURL"]))
	isolate := true
	if raw, ok := taskMap["isolate_workspace"].(bool); ok {
		isolate = raw
	} else if raw, ok := taskMap["isolateWorkspace"].(bool); ok {
		isolate = raw
	}
	return teamAgentLaunch{
		Prompt:                prompt,
		Description:           description,
		SubagentType:          firstNonEmpty(stringValue(taskMap["subagent_type"]), stringValue(taskMap["subagentType"]), stringValue(taskMap["type"])),
		Name:                  firstNonEmpty(stringValue(taskMap["name"]), stringValue(taskMap["agent_name"]), stringValue(taskMap["agentName"])),
		Model:                 stringValue(taskMap["model"]),
		Provider:              stringValue(taskMap["provider"]),
		BaseURL:               baseURL,
		OpenAIAPI:             firstNonEmpty(stringValue(taskMap["openAIAPI"]), stringValue(taskMap["openaiAPI"]), stringValue(taskMap["openai_api"]), stringValue(taskMap["api"])),
		Auth:                  firstNonEmpty(stringValue(taskMap["auth"]), stringValue(taskMap["authMode"]), stringValue(taskMap["auth_mode"])),
		OAuthProvider:         firstNonEmpty(stringValue(taskMap["oauthProvider"]), stringValue(taskMap["oauth_provider"])),
		OAuthTokenEnv:         firstNonEmpty(stringValue(taskMap["oauthTokenEnv"]), stringValue(taskMap["oauth_token_env"])),
		OAuthTokenPath:        firstNonEmpty(stringValue(taskMap["oauthTokenPath"]), stringValue(taskMap["oauth_token_path"])),
		Responsibility:        firstNonEmpty(stringValue(taskMap["responsibility"]), stringValue(taskMap["role"])),
		Privacy:               stringValue(taskMap["privacy"]),
		MergePolicy:           firstNonEmpty(stringValue(taskMap["merge_policy"]), stringValue(taskMap["mergePolicy"])),
		Complexity:            stringValue(taskMap["complexity"]),
		RequiredCapabilities:  parseRawStringList(taskMap["required_capabilities"]),
		PreferredCapabilities: parseRawStringList(taskMap["preferred_capabilities"]),
		HasImageInput:         boolValue(taskMap["has_image_input"]) || boolValue(taskMap["hasImageInput"]),
		OutputKind:            firstNonEmpty(stringValue(taskMap["output_kind"]), stringValue(taskMap["outputKind"])),
		ToolUsing:             firstOptionalBool(taskMap["tool_using"], taskMap["toolUsing"]),
		Isolate:               &isolate,
		WorkspaceDir:          workspaceDir,
		WorkflowPhase:         firstOptionalInt(taskMap["workflow_phase"], taskMap["workflowPhase"], taskMap["phase"]),
	}
}

type teamAgentLaneLauncher func(teamAgentLaunch, AgentDefaultRoute, string, string, TeamMonitorPublisher) (*tools.AgentOutput, map[string]interface{}, []string, error)

var launchTeamAgentLaneFunc teamAgentLaneLauncher = launchTeamAgentLane

type teamAgentLaunchResult struct {
	agent    *tools.AgentOutput
	summary  map[string]interface{}
	warnings []string
	err      error
}

// launchTeamAgentBatch implements the launch team agent batch operation.
func launchTeamAgentBatch(launches []teamAgentLaunch, defaults AgentDefaultRoute, teamID, teamWorkspaceRoot string, publisher TeamMonitorPublisher) ([]string, []map[string]interface{}, []string) {
	agentIDs := make([]string, 0, len(launches))
	agents := make([]map[string]interface{}, 0, len(launches))
	warnings := []string{}
	logger.Default().Debug("team_create launching agent batch", "launch_count", len(launches))
	if len(launches) == 0 {
		return agentIDs, agents, warnings
	}

	parallelism := DetectParallelism().AgentLaneParallelism
	if parallelism < 1 {
		parallelism = 1
	}
	if parallelism > len(launches) {
		parallelism = len(launches)
	}
	logger.Default().Debug("team_create agent batch parallelism selected", "launch_count", len(launches), "parallelism", parallelism)

	results := make([]teamAgentLaunchResult, len(launches))
	sem := make(chan struct{}, parallelism)
	var wg sync.WaitGroup
	for i, launch := range launches {
		i, launch := i, launch
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			agent, summary, launchWarnings, err := launchTeamAgentLaneFunc(launch, defaults, teamID, teamWorkspaceRoot, publisher)
			results[i] = teamAgentLaunchResult{agent: agent, summary: summary, warnings: launchWarnings, err: err}
		}()
	}
	wg.Wait()

	for i, result := range results {
		launch := launches[i]
		warnings = append(warnings, result.warnings...)
		if result.err != nil {
			logger.Default().Error("team_create agent launch failed", result.err, "task_id", launch.TaskID, "name", launch.Name)
			warnings = append(warnings, fmt.Sprintf("task %s agent launch failed: %v", launch.TaskID, result.err))
			continue
		}
		if result.agent == nil || result.summary == nil {
			logger.Default().Error("team_create agent launch failed", fmt.Errorf("agent launcher returned empty result"), "task_id", launch.TaskID, "name", launch.Name)
			warnings = append(warnings, fmt.Sprintf("task %s agent launch failed: empty launch result", launch.TaskID))
			continue
		}
		agentIDs = append(agentIDs, result.agent.AgentID)
		agents = append(agents, result.summary)
	}
	return agentIDs, agents, warnings
}

// launchTeamAgentLane implements the launch team agent lane operation.
func launchTeamAgentLane(launch teamAgentLaunch, defaults AgentDefaultRoute, teamID, teamWorkspaceRoot string, publisher TeamMonitorPublisher) (*tools.AgentOutput, map[string]interface{}, []string, error) {
	warnings := []string{}
	routeLaunch := launch
	var inheritanceWarnings []string
	launch, inheritanceWarnings = inheritTeamLaunchDefaultProvider(launch, defaults)
	warnings = append(warnings, inheritanceWarnings...)
	description := strings.TrimSpace(launch.Description)
	if description == "" {
		description = launch.Prompt
	}
	agentInput := tools.AgentInput{
		Description:        description,
		TeamID:             strings.TrimSpace(teamID),
		Prompt:             launch.Prompt,
		IsolateWorkspace:   launch.Isolate,
		TeamWorkspaceRoot:  strings.TrimSpace(teamWorkspaceRoot),
		LaneEventPublisher: teamAgentLaneEventPublisher(publisher),
	}
	if strings.TrimSpace(launch.WorkspaceDir) != "" {
		agentInput.WorkspaceDir = &launch.WorkspaceDir
	}
	if strings.TrimSpace(launch.SubagentType) != "" {
		agentInput.SubagentType = &launch.SubagentType
	}
	if strings.TrimSpace(launch.Name) != "" {
		agentInput.Name = &launch.Name
	}
	if responsibility := teamLaunchResponsibility(launch); responsibility != "" {
		agentInput.Responsibility = &responsibility
	}
	if privacy := strings.TrimSpace(launch.Privacy); privacy != "" {
		agentInput.Privacy = &privacy
	}
	if mergePolicy := teamLaunchMergePolicy(launch); mergePolicy != "" {
		agentInput.MergePolicy = &mergePolicy
	}
	agentInput.RequiredCapabilities = append([]string(nil), launch.RequiredCapabilities...)
	agentInput.PreferredCapabilities = append([]string(nil), launch.PreferredCapabilities...)
	if strings.TrimSpace(launch.Model) != "" {
		agentInput.Model = &launch.Model
	}
	if strings.TrimSpace(launch.Provider) != "" {
		agentInput.Provider = &launch.Provider
	}
	if strings.TrimSpace(launch.BaseURL) != "" {
		agentInput.BaseURL = &launch.BaseURL
	}
	if strings.TrimSpace(launch.OpenAIAPI) != "" {
		agentInput.OpenAIAPI = &launch.OpenAIAPI
	}
	if strings.TrimSpace(launch.Auth) != "" {
		agentInput.Auth = &launch.Auth
	}
	if strings.TrimSpace(launch.OAuthProvider) != "" {
		agentInput.OAuthProvider = &launch.OAuthProvider
	}
	if strings.TrimSpace(launch.OAuthTokenEnv) != "" {
		agentInput.OAuthTokenEnv = &launch.OAuthTokenEnv
	}
	if strings.TrimSpace(launch.OAuthTokenPath) != "" {
		agentInput.OAuthTokenPath = &launch.OAuthTokenPath
	}
	// Resolve model routing from the original lane request, before inheriting the
	// parent Agent Brain route. Inherited parent provider/model values are ambient
	// defaults for routing-disabled workspaces; treating them as explicit route
	// overrides here prevents agentModelRouting/defaultProfile from selecting the
	// configured sub-agent brain.
	routeDecision, routeWarnings := resolveTeamAgentRoute(routeLaunch, launch)
	warnings = append(warnings, routeWarnings...)
	if routeDecision != nil {
		logger.Default().Debug("team_create route selected",
			"task_id", launch.TaskID,
			"lane_name", launch.Name,
			"responsibility", string(routeDecision.Responsibility),
			"privacy", string(routeDecision.Privacy),
			"model_entry_id", routeDecision.ModelEntryID,
			"provider", routeDecision.Provider,
			"model", routeDecision.Model,
			"selected_by", routeDecision.SelectedBy,
			"fallback_chain", routeDecision.FallbackChain,
		)
		applyTeamRouteToAgentInput(&agentInput, *routeDecision)
	}
	logger.Default().Debug("team_create launching agent lane",
		"task_id", launch.TaskID,
		"description", description,
		"name", launch.Name,
		"workspace_dir", launch.WorkspaceDir,
		"isolate_workspace", launch.Isolate != nil && *launch.Isolate,
		"responsibility", optionalStringValue(agentInput.Responsibility),
		"privacy", optionalStringValue(agentInput.Privacy),
		"model", optionalStringValue(agentInput.Model),
		"provider", optionalStringValue(agentInput.Provider),
		"model_entry_id", optionalStringValue(agentInput.ModelEntryID),
	)
	agent, err := tools.ExecuteAgent(agentInput)
	if err != nil {
		return nil, nil, warnings, err
	}
	logger.Default().Debug("team_create agent lane launched", "task_id", launch.TaskID, "agent_id", agent.AgentID, "name", agent.Name, "manifest_file", agent.ManifestFile, "workspace_dir", agent.WorkspaceDir, "workspace_mode", agent.WorkspaceMode)
	return agent, teamAgentSummary(launch, agent), warnings, nil
}

func teamAgentLaneEventPublisher(publisher TeamMonitorPublisher) tools.LaneEventPublisher {
	if publisher == nil {
		return nil
	}
	return func(manifest tools.AgentOutput, event tools.LaneEvent) {
		publishTeamMonitorEvent(publisher, teamMonitorEventFromAgentLaneEvent(manifest, event))
	}
}

func teamMonitorEventFromAgentLaneEvent(manifest tools.AgentOutput, event tools.LaneEvent) TeamMonitorEvent {
	eventType := TeamMonitorEventAgentActivityChanged
	switch strings.TrimSpace(event.Name) {
	case "runner_started":
		eventType = TeamMonitorEventAgentStarted
	case "finished":
		eventType = TeamMonitorEventAgentCompleted
	case "runner_failed", "blocked", "failed":
		eventType = TeamMonitorEventAgentFailed
	}
	payload := map[string]any{
		"event":          event.Name,
		"status":         manifest.Status,
		"activity":       manifest.CurrentActivity,
		"name":           manifest.Name,
		"workspace_root": firstNonEmpty(manifest.TeamWorkspaceRoot, manifest.WorkspaceDir),
		"workspace_dir":  manifest.WorkspaceDir,
		"workspace_mode": manifest.WorkspaceMode,
		"manifest_file":  manifest.ManifestFile,
		"output_file":    manifest.OutputFile,
	}
	if event.Detail != nil && strings.TrimSpace(*event.Detail) != "" {
		payload["message"] = strings.TrimSpace(*event.Detail)
	}
	if len(event.Data) > 0 {
		payload["data"] = event.Data
	}
	if manifest.CurrentBlocker != nil {
		payload["blocker"] = map[string]any{
			"class":   manifest.CurrentBlocker.Class,
			"message": manifest.CurrentBlocker.Message,
		}
	}
	monitorEvent := TeamMonitorEvent{
		Type:    eventType,
		TeamID:  manifest.TeamID,
		AgentID: manifest.AgentID,
		LaneID:  manifest.AgentID,
		Payload: payload,
	}
	if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(event.At)); err == nil {
		monitorEvent.Timestamp = parsed.UTC()
	}
	return monitorEvent
}

// teamAgentSummary implements the team agent summary operation.
func teamAgentSummary(launch teamAgentLaunch, agent *tools.AgentOutput) map[string]interface{} {
	return teamAgentSummaryFromManifest(launch.TaskID, agent)
}

// teamAgentSummariesFromManifests implements the team agent summaries from manifests operation.
func teamAgentSummariesFromManifests(agentIDs, taskIDs []string) []map[string]interface{} {
	agents := make([]map[string]interface{}, 0, len(agentIDs))
	for i, agentID := range agentIDs {
		agent, err := tools.LoadAgentManifest(agentID)
		if err != nil {
			continue
		}
		taskID := ""
		if i < len(taskIDs) {
			taskID = taskIDs[i]
		}
		agents = append(agents, teamAgentSummaryFromManifest(taskID, agent))
	}
	return agents
}

// teamAgentSummaryFromManifest implements the team agent summary from manifest operation.
func teamAgentSummaryFromManifest(taskID string, agent *tools.AgentOutput) map[string]interface{} {
	return map[string]interface{}{
		"task_id":                taskID,
		"agent_id":               agent.AgentID,
		"name":                   agent.Name,
		"status":                 agent.Status,
		"current_activity":       agent.CurrentActivity,
		"model":                  agent.Model,
		"provider":               agent.Provider,
		"base_url":               agent.BaseURL,
		"merge_policy":           agent.MergePolicy,
		"responsibility":         agent.Responsibility,
		"privacy":                agent.Privacy,
		"model_entry_id":         agent.ModelEntryID,
		"selected_by":            agent.SelectedBy,
		"selection_reason":       agent.SelectionReason,
		"required_capabilities":  agent.RequiredCapabilities,
		"preferred_capabilities": agent.PreferredCapabilities,
		"capabilities":           agent.Capabilities,
		"fallback_chain":         agent.FallbackChain,
		"workspace_dir":          agent.WorkspaceDir,
		"team_workspace_root":    agent.TeamWorkspaceRoot,
		"workspace_mode":         agent.WorkspaceMode,
		"workspace_repo":         agent.WorkspaceRepo,
		"workspace_branch":       agent.WorkspaceBranch,
		"workspace_managed":      agent.WorkspaceManaged,
		"workspace_note":         agent.WorkspaceNote,
		"output_file":            agent.OutputFile,
		"manifest_file":          agent.ManifestFile,
	}
}

// waitForTeamWorkflowLaunchProgress implements the wait for team workflow launch progress operation.
func waitForTeamWorkflowLaunchProgress(registry *TeamRegistry, teamID string, planned int, timeout time.Duration) Team {
	deadline := time.Now().Add(timeout)
	var latest Team
	for {
		if team, ok := registry.Get(teamID); ok {
			latest = team
			if planned <= 0 || len(team.AgentIDs) >= planned {
				return team
			}
		}
		if time.Now().After(deadline) {
			return latest
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// planTeamWorkflow implements the plan team workflow operation.
func planTeamWorkflow(launches []teamAgentLaunch) teamWorkflowPlan {
	plan := teamWorkflowPlan{Mode: "parallel"}
	if len(launches) == 0 {
		return plan
	}
	hasExplicit := false
	hasBuild := false
	for _, launch := range launches {
		if launch.WorkflowPhase != nil {
			hasExplicit = true
		}
		switch modelrouting.NormalizeResponsibility(teamLaunchResponsibility(launch)) {
		case modelrouting.ResponsibilityImplement, modelrouting.ResponsibilityDebug:
			hasBuild = true
		}
	}
	phaseMap := map[int]*teamWorkflowPhase{}
	order := []int{}
	for _, launch := range launches {
		phase := 0
		if launch.WorkflowPhase != nil {
			phase = *launch.WorkflowPhase
			if phase < 0 {
				phase = 0
			}
		} else if hasBuild {
			phase = inferredTeamWorkflowPhase(launch)
		}
		if _, ok := phaseMap[phase]; !ok {
			name := teamWorkflowPhaseName(phase)
			phaseMap[phase] = &teamWorkflowPhase{Index: phase, Name: name}
			order = append(order, phase)
		}
		responsibility := teamLaunchResponsibility(launch)
		phaseMap[phase].Launches = append(phaseMap[phase].Launches, launch)
		phaseMap[phase].Tasks = append(phaseMap[phase].Tasks, launch.TaskID)
		phaseMap[phase].Roles = appendUniqueStrings(phaseMap[phase].Roles, []string{responsibility})
	}
	sortInts(order)
	for _, index := range order {
		plan.Phases = append(plan.Phases, *phaseMap[index])
	}
	if hasExplicit || len(plan.Phases) > 1 {
		plan.Mode = "phased"
		plan.Sequential = len(plan.Phases) > 1
	}
	if !plan.Sequential {
		plan.Mode = "parallel"
	}
	return plan
}

// inferredTeamWorkflowPhase implements the inferred team workflow phase operation.
func inferredTeamWorkflowPhase(launch teamAgentLaunch) int {
	switch modelrouting.NormalizeResponsibility(teamLaunchResponsibility(launch)) {
	case modelrouting.ResponsibilityResearch,
		modelrouting.ResponsibilityBusinessAnalysis,
		modelrouting.ResponsibilityPlan,
		modelrouting.ResponsibilityArchitecture,
		modelrouting.ResponsibilityClassification,
		modelrouting.ResponsibilityMultimodal:
		return 0
	case modelrouting.ResponsibilityImplement,
		modelrouting.ResponsibilityDebug,
		modelrouting.ResponsibilityDocs:
		return 1
	case modelrouting.ResponsibilityQA:
		return 2
	case modelrouting.ResponsibilityReview:
		return 3
	case modelrouting.ResponsibilitySummary:
		return 4
	default:
		return 1
	}
}

// teamWorkflowPhaseName implements the team workflow phase name operation.
func teamWorkflowPhaseName(phase int) string {
	switch phase {
	case 0:
		return "research and planning"
	case 1:
		return "implementation"
	case 2:
		return "qa"
	case 3:
		return "review"
	case 4:
		return "summary"
	default:
		return fmt.Sprintf("phase %d", phase)
	}
}

// buildTeamWorkflowSnapshot implements the build team workflow snapshot operation.
func buildTeamWorkflowSnapshot(plan teamWorkflowPlan) map[string]interface{} {
	phases := make([]map[string]interface{}, 0, len(plan.Phases))
	for _, phase := range plan.Phases {
		phases = append(phases, map[string]interface{}{
			"index": phase.Index,
			"name":  phase.Name,
			"tasks": append([]string(nil), phase.Tasks...),
			"roles": append([]string(nil), phase.Roles...),
			"count": len(phase.Launches),
		})
	}
	return map[string]interface{}{
		"mode":       plan.Mode,
		"sequential": plan.Sequential,
		"phases":     phases,
	}
}
