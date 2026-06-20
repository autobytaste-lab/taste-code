// Built-in tool handlers: handleBashBuiltin, handleReadFile, handleWriteFile, handleEditFile, glob_search, grep_search, web_fetch/search, agent spawn, team/cron/task management — dispatched by ToolExecutor.
package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/runtime/modelrouting"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/tools/notebook"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

var defaultTaskRegistry = taskregistry.NewTaskRegistry()

// handleBashBuiltin handles bash tool calls.
func handleBashBuiltin(input string) (string, error) {
	bashInput := parseBashToolInput(input)
	if strings.TrimSpace(bashInput.Command) == "" {
		return "", fmt.Errorf("bash requires a command")
	}
	bashInput = disableModelBashTimeouts(bashInput)
	// Check for workspace test branch preflight
	if output := workspaceTestBranchPreflight(bashInput.Command); output != nil {
		result, _ := toJSON(output)
		return result, nil
	}
	out, err := tools.ExecuteBash(context.Background(), bashInput)
	if err != nil {
		return out.Stderr, err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleWebSearchBuiltin handles web search tool calls with domain filtering.
func handleWebSearchBuiltin(input string) (string, error) {
	var params struct {
		Query          string   `json:"query"`
		AllowedDomains []string `json:"allowed_domains,omitempty"`
		BlockedDomains []string `json:"blocked_domains,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Query = input
	}
	if params.Query == "" {
		return "", fmt.Errorf("web_search requires a query")
	}
	searchInput := tools.WebSearchInput{
		Query:          params.Query,
		AllowedDomains: normalizeDomains(params.AllowedDomains),
		BlockedDomains: normalizeDomains(params.BlockedDomains),
	}
	output, err := tools.SearchWebOutput(searchInput)
	if err != nil {
		return "", err
	}
	return toJSON(output)
}

// normalizeDomains lowercases and trims domain names for consistent matching.
func optionalStringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// normalizeDomains implements the normalize domains operation.
func normalizeDomains(domains []string) []string {
	if len(domains) == 0 {
		return nil
	}
	normed := make([]string, 0, len(domains))
	seen := make(map[string]bool)
	for _, d := range domains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" || seen[d] {
			continue
		}
		normed = append(normed, d)
		seen[d] = true
	}
	return normed
}

// filterSearchResults filters search results based on allowed/blocked domain lists.
func filterSearchResults(results []tools.SearchResult, allowedDomains, blockedDomains []string) []tools.SearchResult {
	if len(allowedDomains) == 0 && len(blockedDomains) == 0 {
		return results
	}

	var filtered []tools.SearchResult
	for _, r := range results {
		domain := extractDomain(r.URL)
		if domain == "" {
			continue // skip results with unparseable URLs
		}

		// Check blocked domains first (deny takes precedence).
		blocked := false
		for _, bd := range blockedDomains {
			if domainMatches(domain, bd) {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}

		// If allowed domains are specified, only keep matching ones.
		if len(allowedDomains) > 0 {
			matched := false
			for _, ad := range allowedDomains {
				if domainMatches(domain, ad) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}

		filtered = append(filtered, r)
	}
	return filtered
}

// extractDomain extracts the host portion from a URL.
func extractDomain(url string) string {
	schemeEnd := strings.Index(url, "://")
	if schemeEnd < 0 {
		schemeEnd = -1 // treat as no scheme (e.g., example.com/path)
	} else {
		schemeEnd += 3
	}
	hostStart := schemeEnd
	pathIdx := strings.IndexByte(url[hostStart:], '/')
	if pathIdx >= 0 {
		return url[hostStart : hostStart+pathIdx]
	}
	return url[hostStart:]
}

// domainMatches checks if a domain matches an allowed/blocked pattern.
func domainMatches(domain, pattern string) bool {
	if domain == pattern {
		return true
	}
	// Subdomain matching: "*.example.com" matches "sub.example.com"
	if strings.HasPrefix(pattern, "*.") {
		parent := pattern[2:]
		if strings.HasSuffix(domain, "."+parent) || domain == parent {
			return true
		}
	}
	// Wildcard suffix: if pattern starts with ".", match as subdomain.
	if strings.HasPrefix(pattern, ".") {
		parent := pattern[1:]
		if strings.HasSuffix(domain, "."+parent) || domain == parent {
			return true
		}
	}
	return false
}

// handleReadFileBuiltin handles read_file tool calls.
func handleReadFileBuiltin(input string) (string, error) {
	var params struct {
		Path   string `json:"path"`
		Offset *int   `json:"offset,omitempty"`
		Limit  *int   `json:"limit,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Path = input
	}
	if params.Path == "" {
		return "", fmt.Errorf("read_file requires a path")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	out, err := ops.ReadFile(params.Path, params.Offset, params.Limit)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleWriteFileBuiltin handles write_file tool calls.
func handleWriteFileBuiltin(input string) (string, error) {
	var params struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid write_file input: %w", err)
	}
	if params.Path == "" {
		return "", fmt.Errorf("write_file requires a path")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	out, err := ops.WriteFile(params.Path, params.Content)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleEditFileBuiltin handles edit_file tool calls.
func handleEditFileBuiltin(input string) (string, error) {
	var params struct {
		Path       string `json:"path"`
		OldString  string `json:"old_string"`
		NewString  string `json:"new_string"`
		ReplaceAll bool   `json:"replace_all,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid edit_file input: %w", err)
	}
	if params.Path == "" {
		return "", fmt.Errorf("edit_file requires a path")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	out, err := ops.EditFile(params.Path, params.OldString, params.NewString, params.ReplaceAll)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleGlobSearchBuiltin handles glob_search tool calls.
func handleGlobSearchBuiltin(input string) (string, error) {
	var params struct {
		Pattern string  `json:"pattern"`
		Path    *string `json:"path,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Pattern = input
	}
	if params.Pattern == "" {
		return "", fmt.Errorf("glob_search requires a pattern")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	out, err := ops.GlobFiles(params.Pattern, params.Path)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleGrepSearchBuiltin handles grep_search tool calls.
func handleGrepSearchBuiltin(input string) (string, error) {
	var grepInput tools.GrepSearchInput
	if err := json.Unmarshal([]byte(input), &grepInput); err != nil {
		grepInput.Pattern = input
	}
	if grepInput.Pattern == "" {
		return "", fmt.Errorf("grep_search requires a pattern")
	}
	cwd, _ := os.Getwd()
	ops := tools.NewFileOps(cwd)
	policy := applySearchPolicyToGrepInput(cwd, &grepInput)
	out, err := ops.GrepSearch(&grepInput)
	if err != nil {
		return "", err
	}
	applySearchPolicyToGrepOutput(policy, out)
	result, _ := toJSON(out)
	return result, nil
}

// handleRgBuiltin handles rg tool calls using the same workspace-safe search
// implementation as grep_search.
func handleRgBuiltin(input string) (string, error) {
	return handleGrepSearchBuiltin(input)
}

// handleWebFetchBuiltin handles web_fetch tool calls.
func handleWebFetchBuiltin(input string) (string, error) {
	var params struct {
		URL    string `json:"url"`
		Prompt string `json:"prompt,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.URL = input
	}
	if params.URL == "" {
		return "", fmt.Errorf("web_fetch requires a url")
	}
	fetched, err := tools.FetchURL(params.URL, 30*time.Second)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(fetched)
	return result, nil
}

// handleTodoWriteBuiltin handles todo write tool calls.
func handleTodoWriteBuiltin(input string) (string, error) {
	return executeTodoWrite("", input)
}

// handleSleepBuiltin handles sleep tool calls.
func handleSleepBuiltin(input string) (string, error) {
	var params struct {
		DurationMs int `json:"duration_ms"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.DurationMs = 0
		// try to parse as integer from raw input
		fmt.Sscanf(input, "%d", &params.DurationMs)
	}
	if params.DurationMs <= 0 || params.DurationMs > 300000 {
		return "", fmt.Errorf("invalid duration_ms: %d (must be between 1 and 300000)", params.DurationMs)
	}
	duration := time.Duration(params.DurationMs) * time.Millisecond
	time.Sleep(duration)
	result, _ := toJSON(map[string]interface{}{
		"status":      "slept",
		"duration_ms": params.DurationMs,
	})
	return result, nil
}

// handleEnterPlanModeBuiltin enables planning mode.
func handleEnterPlanModeBuiltin(_ string) (string, error) {
	cwd, _ := os.Getwd()
	state, err := config.SetPlanModeInSettings(cwd, true, config.PermissionWorkspaceWrite)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(map[string]interface{}{
		"status":                   "plan_mode_enabled",
		"active":                   state.Enabled,
		"permission_mode":          PermissionReadOnly,
		"previous_permission_mode": runtimePermissionModeFromConfigState(state.PreviousPermissionMode),
		"settings_path":            state.SettingsPath,
	})
	return result, nil
}

// handleExitPlanModeBuiltin disables planning mode.
func handleExitPlanModeBuiltin(_ string) (string, error) {
	cwd, _ := os.Getwd()
	state, err := config.SetPlanModeInSettings(cwd, false, config.PermissionWorkspaceWrite)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(map[string]interface{}{
		"status":          "plan_mode_disabled",
		"active":          state.Enabled,
		"permission_mode": runtimePermissionModeFromConfig(state.ActivePermissionMode),
		"settings_path":   state.SettingsPath,
	})
	return result, nil
}

// handleStructuredOutputBuiltin returns structured output.
func handleStructuredOutputBuiltin(input string) (string, error) {
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(input), &data); err != nil {
		data = map[string]interface{}{"raw": input}
	}
	result, _ := toJSON(data)
	return result, nil
}

// handleTaskCreateBuiltin handles task creation.
func handleTaskCreateBuiltin(input string) (string, error) {
	var params struct {
		Prompt      string `json:"prompt"`
		Description string `json:"description,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Prompt = input
	}
	if params.Prompt == "" {
		return "", fmt.Errorf("task_create requires a prompt")
	}
	task := defaultTaskRegistry.Create(params.Prompt, params.Description)
	return toJSON(task)
}

// handleTaskGetBuiltin gets a task by ID.
func handleTaskGetBuiltin(input string) (string, error) {
	var params struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.TaskID = input
	}
	if params.TaskID == "" {
		return "", fmt.Errorf("task_get requires task_id")
	}
	task := defaultTaskRegistry.Get(params.TaskID)
	if task == nil {
		return "", fmt.Errorf("task not found: %s", params.TaskID)
	}
	return toJSON(task)
}

// handleTaskListBuiltin lists all tasks.
func handleTaskListBuiltin() (string, error) {
	tasks := defaultTaskRegistry.List(nil)
	return toJSON(map[string]interface{}{
		"tasks": tasks,
		"count": len(tasks),
	})
}

// handleTaskStopBuiltin stops a running task.
func handleTaskStopBuiltin(input string) (string, error) {
	var params struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TaskID == "" {
		return "", fmt.Errorf("task_stop requires task_id")
	}
	task, err := defaultTaskRegistry.Stop(params.TaskID)
	if err != nil {
		return "", err
	}
	return toJSON(task)
}

// handleTaskUpdateBuiltin sends a message to a running task.
func handleTaskUpdateBuiltin(input string) (string, error) {
	var params struct {
		TaskID  string `json:"task_id"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TaskID == "" || params.Message == "" {
		return "", fmt.Errorf("task_update requires task_id and message")
	}
	task, err := defaultTaskRegistry.Update(params.TaskID, params.Message)
	if err != nil {
		return "", err
	}
	return toJSON(task)
}

// handleTaskOutputBuiltin retrieves task output.
func handleTaskOutputBuiltin(input string) (string, error) {
	var params struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TaskID == "" {
		return "", fmt.Errorf("task_output requires task_id")
	}
	output, err := defaultTaskRegistry.Output(params.TaskID)
	if err != nil {
		return "", err
	}
	return toJSON(map[string]interface{}{"task_id": params.TaskID, "output": output})
}

// handleRunTaskPacketBuiltin handles structured task packet creation.
func handleRunTaskPacketBuiltin(input string) (string, error) {
	var params struct {
		Objective             string   `json:"objective"`
		Scope                 string   `json:"scope"`
		Repo                  string   `json:"repo,omitempty"`
		Cwd                   string   `json:"cwd,omitempty"`
		Responsibility        string   `json:"responsibility,omitempty"`
		Privacy               string   `json:"privacy,omitempty"`
		Complexity            string   `json:"complexity,omitempty"`
		Model                 string   `json:"model,omitempty"`
		Provider              string   `json:"provider,omitempty"`
		BaseURL               string   `json:"base_url,omitempty"`
		BaseURLCamel          string   `json:"baseURL,omitempty"`
		RequiredCapabilities  []string `json:"required_capabilities,omitempty"`
		PreferredCapabilities []string `json:"preferred_capabilities,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid run_task_packet input: %w", err)
	}
	if params.Objective == "" || params.Scope == "" {
		return "", fmt.Errorf("run_task_packet requires objective and scope")
	}
	if strings.TrimSpace(params.BaseURL) == "" {
		params.BaseURL = params.BaseURLCamel
	}
	route, err := resolveTaskPacketRoute(taskPacketRouteInput{
		Objective:             params.Objective,
		Scope:                 params.Scope,
		Repo:                  params.Repo,
		Cwd:                   params.Cwd,
		Responsibility:        params.Responsibility,
		Privacy:               params.Privacy,
		Complexity:            params.Complexity,
		Model:                 params.Model,
		Provider:              params.Provider,
		BaseURL:               params.BaseURL,
		RequiredCapabilities:  params.RequiredCapabilities,
		PreferredCapabilities: params.PreferredCapabilities,
	})
	if err != nil {
		return "", err
	}
	task, err := defaultTaskRegistry.CreateFromPacketWithRoute(params.Objective, params.Scope, route)
	if err != nil {
		return "", err
	}
	return toJSON(task)
}

type taskPacketRouteInput struct {
	Objective             string
	Scope                 string
	Repo                  string
	Cwd                   string
	Responsibility        string
	Privacy               string
	MergePolicy           string
	Complexity            string
	Model                 string
	Provider              string
	BaseURL               string
	RequiredCapabilities  []string
	PreferredCapabilities []string
}

// resolveTaskPacketRoute implements the resolve task packet route operation.
func resolveTaskPacketRoute(params taskPacketRouteInput) (map[string]interface{}, error) {
	workspaceDir := strings.TrimSpace(firstNonEmpty(params.Cwd, params.Repo))
	if workspaceDir == "" {
		var err error
		workspaceDir, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("task packet route failed: get cwd: %w", err)
		}
	}
	if st, err := os.Stat(workspaceDir); err != nil || !st.IsDir() {
		if cwd, err := os.Getwd(); err == nil {
			workspaceDir = cwd
		}
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return nil, fmt.Errorf("task packet route failed: load config: %w", err)
	}
	explicit := strings.TrimSpace(params.Model) != "" ||
		strings.TrimSpace(params.Provider) != "" ||
		strings.TrimSpace(params.BaseURL) != ""
	if !cfg.FeatureConfig.AgentModelRouting.Enabled && !explicit {
		return nil, nil
	}
	decision, err := modelrouting.Resolve(cfg, modelrouting.RouteRequest{
		Responsibility: modelrouting.NormalizeResponsibility(params.Responsibility),
		Description:    params.Scope,
		Prompt:         params.Objective,
		Complexity:     params.Complexity,
		Privacy:        modelrouting.NormalizePrivacyHint(params.Privacy),
		ToolUsing:      true,
		Required:       parseRouteCapabilities(params.RequiredCapabilities),
		Preferred:      parseRouteCapabilities(params.PreferredCapabilities),
		Explicit: modelrouting.ExplicitModelOverride{
			Provider: params.Provider,
			Model:    params.Model,
			BaseURL:  params.BaseURL,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("task packet route failed: %w", err)
	}
	return routeDecisionOutput(decision), nil
}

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

type planningRoadmapPhase struct {
	Number string
	Title  string
	Body   string
}

// resolvePlanningDir implements the resolve planning dir operation.
func resolvePlanningDir(cwd, planningDir string) (string, string, error) {
	workspaceDir := strings.TrimSpace(cwd)
	if workspaceDir == "" {
		var err error
		workspaceDir, err = os.Getwd()
		if err != nil {
			return "", "", fmt.Errorf("team_create planning failed: get cwd: %w", err)
		}
	}
	if !filepath.IsAbs(workspaceDir) {
		abs, err := filepath.Abs(workspaceDir)
		if err == nil {
			workspaceDir = abs
		}
	}
	resolved := strings.TrimSpace(planningDir)
	if resolved == "" {
		resolved = filepath.Join(workspaceDir, ".planning")
	} else if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(workspaceDir, resolved)
	}
	st, err := os.Stat(resolved)
	if err != nil || !st.IsDir() {
		return "", workspaceDir, fmt.Errorf("team_create planning requires readable planning_dir (default .planning): %s", resolved)
	}
	return resolved, workspaceDir, nil
}

// parsePlanningRoadmapPhases implements the parse planning roadmap phases operation.
func parsePlanningRoadmapPhases(roadmap, phaseFilter string) []planningRoadmapPhase {
	lines := strings.Split(roadmap, "\n")
	var phases []planningRoadmapPhase
	var current *planningRoadmapPhase
	flush := func() {
		if current == nil {
			return
		}
		current.Body = strings.TrimSpace(current.Body)
		if phaseFilter == "" || strings.EqualFold(current.Number, phaseFilter) || strings.Contains(strings.ToLower(current.Title), strings.ToLower(phaseFilter)) {
			phases = append(phases, *current)
		}
		current = nil
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## Phase ") {
			flush()
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			number := ""
			rest := strings.TrimSpace(strings.TrimPrefix(title, "Phase "))
			for _, r := range rest {
				if r < '0' || r > '9' {
					break
				}
				number += string(r)
			}
			current = &planningRoadmapPhase{Number: number, Title: title}
			continue
		}
		if current != nil {
			if strings.HasPrefix(trimmed, "## ") {
				flush()
				continue
			}
			current.Body += line + "\n"
		}
	}
	flush()
	return phases
}

// planningPhasePrompt implements the planning phase prompt operation.
func planningPhasePrompt(planningDir, workspaceDir, roadmapPath string, phase planningRoadmapPhase) string {
	body := strings.TrimSpace(phase.Body)
	if body == "" {
		body = "Follow the phase objective from the roadmap and update implementation, tests, and docs as needed."
	}
	return fmt.Sprintf(`Execute this task from the workspace planning artifacts.

Workspace root: %s
Planning directory: %s
Roadmap: %s
Task: %s

Roadmap task details:
%s

Instructions:
- Read the relevant files in .planning before editing.
- Use absolute paths under the workspace root for file and directory operations.
- Implement the task end to end where possible.
- Run targeted verification when practical.
- Report changed files, commands run, and any blockers.`, workspaceDir, planningDir, roadmapPath, phase.Title, body)
}

// buildFallbackPlanningLaunch implements the build fallback planning launch operation.
func buildFallbackPlanningLaunch(planningDir, workspaceDir string, roadmapErr error) ([]teamAgentLaunch, []string, error) {
	entries, err := os.ReadDir(planningDir)
	if err != nil {
		return nil, nil, fmt.Errorf("team_create planning failed: read planning_dir: %w", err)
	}
	var docs []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		docs = append(docs, filepath.Join(planningDir, entry.Name()))
	}
	if len(docs) == 0 {
		return nil, nil, fmt.Errorf("team_create planning found no ROADMAP.md or markdown tasks in %s", planningDir)
	}
	warnings := []string{}
	if roadmapErr != nil {
		warnings = append(warnings, fmt.Sprintf("ROADMAP.md unavailable; created a general .planning task: %v", roadmapErr))
	}
	prompt := fmt.Sprintf(`Execute the work described by the planning artifacts.

Workspace root: %s
Planning directory: %s
Planning documents:
- %s

Instructions:
- Read the listed .planning documents before editing.
- Identify the next concrete implementation task and complete it end to end where possible.
- Use absolute paths under the workspace root for file and directory operations.
- Run targeted verification when practical.
- Report changed files, commands run, and any blockers.`, workspaceDir, planningDir, strings.Join(docs, "\n- "))
	return []teamAgentLaunch{{
		Prompt:         prompt,
		Description:    "Execute .planning task",
		Name:           "planning task",
		Responsibility: "implement",
		WorkspaceDir:   workspaceDir,
		Isolate:        boolPtr(true),
	}}, warnings, nil
}

// compactTeamName implements the compact team name operation.
func compactTeamName(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	words := strings.Fields(value)
	if len(words) > 6 {
		words = words[:6]
	}
	name := strings.Join(words, " ")
	if len(name) > 48 {
		name = strings.TrimSpace(name[:48])
	}
	if name == "" {
		return ""
	}
	return name
}

// teamLaunchResponsibility implements the team launch responsibility operation.
func teamLaunchResponsibility(launch teamAgentLaunch) string {
	if responsibility := modelrouting.NormalizeResponsibility(launch.Responsibility); responsibility != "" {
		return string(responsibility)
	}
	return string(modelrouting.ClassifyResponsibility(modelrouting.ResponsibilityInput{
		SubagentType: launch.SubagentType,
		LaneName:     launch.Name,
		Description:  launch.Description,
		Prompt:       launch.Prompt,
		ToolUsing:    true,
	}))
}

// teamLaunchMergePolicy implements the team launch merge policy operation.
func teamLaunchMergePolicy(launch teamAgentLaunch) string {
	if policy := normalizeTeamMergePolicy(launch.MergePolicy); policy != "" {
		return policy
	}
	return "auto"
}

// normalizeTeamMergePolicy implements the normalize team merge policy operation.
func normalizeTeamMergePolicy(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	normalized = strings.ReplaceAll(normalized, " ", "_")
	switch normalized {
	case "none", "no_merge", "readonly", "read_only", "summary_only":
		return "none"
	case "auto", "automatic":
		return "auto"
	case "required", "require", "must_merge", "merge":
		return "required"
	default:
		return ""
	}
}

// inheritTeamLaunchDefaultProvider implements the inherit team launch default provider operation.
func inheritTeamLaunchDefaultProvider(launch teamAgentLaunch, defaults AgentDefaultRoute) (teamAgentLaunch, []string) {
	defaults = trimAgentDefaultRoute(defaults)
	defaultProvider := strings.TrimSpace(defaults.Provider)
	launchProvider := strings.TrimSpace(launch.Provider)
	if defaultProvider != "" {
		// The active chat/Agent Brain route is the safest default for child lanes.
		// Tool calls often contain a generic provider such as "openai" because many
		// OpenAI-compatible providers use that API shape. If the parent selected a
		// concrete provider (for example DeepSeek), keep children on that route
		// unless they have supplied a non-generic provider themselves.
		if launchProvider == "" || shouldPreferAgentDefaultProvider(launchProvider, defaultProvider) {
			launch.Provider = defaultProvider
			launchProvider = defaultProvider
		}
		if providerMatchesDefaultRoute(launchProvider, defaultProvider) {
			inheritTeamLaunchDefaultModelEndpoint(&launch, defaults)
			inheritTeamLaunchDefaultAuth(&launch, defaults)
			return launch, nil
		}
		return launch, nil
	}
	if launchProvider != "" {
		return launch, nil
	}
	workspaceDir := strings.TrimSpace(launch.WorkspaceDir)
	if workspaceDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return launch, []string{fmt.Sprintf("task %s provider inheritance skipped: get cwd: %v", launch.TaskID, err)}
		}
		workspaceDir = cwd
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return launch, []string{fmt.Sprintf("task %s provider inheritance skipped: load config: %v", launch.TaskID, err)}
	}
	if cfg.FeatureConfig.AgentModelRouting.Enabled {
		return launch, nil
	}
	provider := teamExplicitDefaultProvider(cfg)
	if provider == "" {
		return launch, nil
	}
	launch.Provider = provider
	if cfg.FeatureConfig.Model != nil {
		if model := strings.TrimSpace(*cfg.FeatureConfig.Model); model != "" {
			launch.Model = model
		}
	}
	if cfg.FeatureConfig.BaseURL != nil {
		if baseURL := strings.TrimSpace(*cfg.FeatureConfig.BaseURL); baseURL != "" {
			launch.BaseURL = baseURL
		}
	}
	launch.OpenAIAPI = strings.TrimSpace(cfg.FeatureConfig.OpenAIAPI)
	launch.Auth = strings.TrimSpace(cfg.FeatureConfig.Auth)
	launch.OAuthProvider = strings.TrimSpace(cfg.FeatureConfig.OAuthProvider)
	launch.OAuthTokenEnv = strings.TrimSpace(cfg.FeatureConfig.OAuthTokenEnv)
	launch.OAuthTokenPath = strings.TrimSpace(cfg.FeatureConfig.OAuthTokenPath)
	return launch, nil
}

// shouldPreferAgentDefaultProvider returns true when a child lane supplied a
// generic OpenAI-compatible provider but the parent turn has a concrete route.
func shouldPreferAgentDefaultProvider(launchProvider, defaultProvider string) bool {
	launchProvider = strings.ToLower(strings.TrimSpace(launchProvider))
	defaultProvider = strings.ToLower(strings.TrimSpace(defaultProvider))
	if launchProvider == "" || defaultProvider == "" || launchProvider == defaultProvider {
		return false
	}
	return launchProvider == "openai"
}

func providerMatchesDefaultRoute(launchProvider, defaultProvider string) bool {
	launchProvider = strings.TrimSpace(launchProvider)
	defaultProvider = strings.TrimSpace(defaultProvider)
	return launchProvider == "" || strings.EqualFold(launchProvider, defaultProvider)
}

func inheritTeamLaunchDefaultModelEndpoint(launch *teamAgentLaunch, defaults AgentDefaultRoute) {
	if launch == nil {
		return
	}
	if model := strings.TrimSpace(defaults.Model); model != "" && strings.TrimSpace(launch.Model) == "" {
		launch.Model = model
	}
	if baseURL := strings.TrimSpace(defaults.BaseURL); baseURL != "" && strings.TrimSpace(launch.BaseURL) == "" {
		launch.BaseURL = baseURL
	}
}

// inheritTeamLaunchDefaultAuth copies auth metadata from the active chat route
// into inherited lanes. This is necessary for OpenAI-compatible aliases such as
// DeepSeek: provider/model/base_url alone can accidentally select Codex OAuth in
// a child process, while the parent route knows the API mode and key env.
func inheritTeamLaunchDefaultAuth(launch *teamAgentLaunch, defaults AgentDefaultRoute) {
	if launch == nil {
		return
	}
	if openAIAPI := strings.TrimSpace(defaults.OpenAIAPI); openAIAPI != "" && strings.TrimSpace(launch.OpenAIAPI) == "" {
		launch.OpenAIAPI = openAIAPI
	}
	if auth := strings.TrimSpace(defaults.Auth); auth != "" && strings.TrimSpace(launch.Auth) == "" {
		launch.Auth = auth
	}
	if oauthProvider := strings.TrimSpace(defaults.OAuthProvider); oauthProvider != "" && strings.TrimSpace(launch.OAuthProvider) == "" {
		launch.OAuthProvider = oauthProvider
	}
	if oauthTokenEnv := strings.TrimSpace(defaults.OAuthTokenEnv); oauthTokenEnv != "" && strings.TrimSpace(launch.OAuthTokenEnv) == "" {
		launch.OAuthTokenEnv = oauthTokenEnv
	}
	if oauthTokenPath := strings.TrimSpace(defaults.OAuthTokenPath); oauthTokenPath != "" && strings.TrimSpace(launch.OAuthTokenPath) == "" {
		launch.OAuthTokenPath = oauthTokenPath
	}
}

// teamExplicitDefaultProvider implements the team explicit default provider operation.
func teamExplicitDefaultProvider(cfg *config.RuntimeConfig) string {
	if cfg == nil {
		return ""
	}
	for i := len(cfg.LoadedEntries) - 1; i >= 0; i-- {
		entry := cfg.LoadedEntries[i]
		data, err := os.ReadFile(entry.Path)
		if err != nil || strings.TrimSpace(string(data)) == "" {
			continue
		}
		var doc map[string]interface{}
		if err := json.Unmarshal(data, &doc); err != nil {
			continue
		}
		raw, ok := doc["defaultProvider"].(string)
		if !ok {
			continue
		}
		provider := strings.TrimSpace(raw)
		if provider == "" || teamSettingsDocumentIsGeneratedDefault(doc) {
			continue
		}
		return provider
	}
	return ""
}

// teamSettingsDocumentIsGeneratedDefault implements the team settings document is generated
// default operation.
func teamSettingsDocumentIsGeneratedDefault(doc map[string]interface{}) bool {
	var defaults map[string]interface{}
	if err := json.Unmarshal([]byte(config.DefaultSettingsJSON), &defaults); err != nil {
		return false
	}
	docData, err := json.Marshal(doc)
	if err != nil {
		return false
	}
	defaultData, err := json.Marshal(defaults)
	if err != nil {
		return false
	}
	return string(docData) == string(defaultData)
}

// resolveTeamAgentRoute implements the resolve team agent route operation.
func resolveTeamAgentRoute(launch teamAgentLaunch, inheritedLaunch ...teamAgentLaunch) (*modelrouting.RouteDecision, []string) {
	workspaceDir := strings.TrimSpace(launch.WorkspaceDir)
	if workspaceDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, []string{fmt.Sprintf("task %s route skipped: get cwd: %v", launch.TaskID, err)}
		}
		workspaceDir = cwd
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return nil, []string{fmt.Sprintf("task %s route skipped: load config: %v", launch.TaskID, err)}
	}
	if !cfg.FeatureConfig.AgentModelRouting.Enabled && len(inheritedLaunch) > 0 {
		launch = inheritedLaunch[0]
	}
	toolUsing := true
	if launch.ToolUsing != nil {
		toolUsing = *launch.ToolUsing
	}
	provider := strings.TrimSpace(launch.Provider)
	model := strings.TrimSpace(launch.Model)
	baseURL := strings.TrimSpace(launch.BaseURL)
	provider, model, baseURL = agentExplicitRouteOverride(cfg, provider, model, baseURL)
	decision, err := modelrouting.Resolve(cfg, modelrouting.RouteRequest{
		Responsibility: modelrouting.NormalizeResponsibility(launch.Responsibility),
		SubagentType:   launch.SubagentType,
		LaneName:       launch.Name,
		Description:    launch.Description,
		Prompt:         launch.Prompt,
		Complexity:     launch.Complexity,
		Privacy:        modelrouting.NormalizePrivacyHint(launch.Privacy),
		ToolUsing:      toolUsing,
		HasImageInput:  launch.HasImageInput,
		OutputKind:     launch.OutputKind,
		Required:       parseRouteCapabilities(launch.RequiredCapabilities),
		Preferred:      parseRouteCapabilities(launch.PreferredCapabilities),
		Explicit: modelrouting.ExplicitModelOverride{
			Provider: provider,
			Model:    model,
			BaseURL:  baseURL,
		},
	})
	if err != nil {
		return nil, []string{fmt.Sprintf("task %s route skipped: %v", launch.TaskID, err)}
	}
	warnings := make([]string, 0, len(decision.Warnings))
	for _, warning := range decision.Warnings {
		warnings = append(warnings, fmt.Sprintf("task %s route warning: %s", launch.TaskID, warning))
	}
	return &decision, warnings
}

// applyTeamRouteToAgentInput implements the apply team route to agent input operation.
func applyTeamRouteToAgentInput(input *tools.AgentInput, decision modelrouting.RouteDecision) {
	if input == nil {
		return
	}
	if model := strings.TrimSpace(decision.Model); model != "" {
		input.Model = &model
	}
	if provider := strings.TrimSpace(decision.Provider); provider != "" {
		input.Provider = &provider
	}
	if baseURL := strings.TrimSpace(decision.BaseURL); baseURL != "" {
		input.BaseURL = &baseURL
	}
	if responsibility := strings.TrimSpace(string(decision.Responsibility)); responsibility != "" {
		input.Responsibility = &responsibility
	}
	if privacy := strings.TrimSpace(string(decision.Privacy)); privacy != "" {
		input.Privacy = &privacy
	}
	if modelEntryID := strings.TrimSpace(decision.ModelEntryID); modelEntryID != "" {
		input.ModelEntryID = &modelEntryID
	}
	if openAIAPI := strings.TrimSpace(decision.OpenAIAPI); openAIAPI != "" {
		input.OpenAIAPI = &openAIAPI
	}
	if auth := strings.TrimSpace(decision.Auth); auth != "" {
		input.Auth = &auth
	}
	if oauthProvider := strings.TrimSpace(decision.OAuthProvider); oauthProvider != "" {
		input.OAuthProvider = &oauthProvider
	}
	if oauthTokenEnv := strings.TrimSpace(decision.OAuthTokenEnv); oauthTokenEnv != "" {
		input.OAuthTokenEnv = &oauthTokenEnv
	}
	if oauthTokenPath := strings.TrimSpace(decision.OAuthTokenPath); oauthTokenPath != "" {
		input.OAuthTokenPath = &oauthTokenPath
	}
	if selectedBy := strings.TrimSpace(decision.SelectedBy); selectedBy != "" {
		input.SelectedBy = &selectedBy
	}
	if reason := strings.TrimSpace(decision.SelectionReason); reason != "" {
		input.SelectionReason = &reason
	}
	input.RequiredCapabilities = capabilityStrings(decision.RequiredCapabilities)
	input.PreferredCapabilities = capabilityStrings(decision.PreferredCapabilities)
	input.Capabilities = capabilityStrings(decision.Capabilities)
	input.FallbackChain = append([]string(nil), decision.FallbackChain...)
}

// parseRawStringList implements the parse raw string list operation.
func parseRawStringList(value interface{}) []string {
	seen := map[string]bool{}
	var values []string
	add := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" || seen[part] {
				continue
			}
			seen[part] = true
			values = append(values, part)
		}
	}
	switch typed := value.(type) {
	case []interface{}:
		for _, item := range typed {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, item := range typed {
			add(item)
		}
	case string:
		add(typed)
	}
	return values
}

// optionalBool implements the optional bool operation.
func optionalBool(value interface{}) *bool {
	if typed, ok := value.(bool); ok {
		return &typed
	}
	return nil
}

// boolValue implements the bool value operation.
func boolValue(value interface{}) bool {
	if typed, ok := value.(bool); ok {
		return typed
	}
	return false
}

// firstOptionalBool implements the first optional bool operation.
func firstOptionalBool(values ...interface{}) *bool {
	for _, value := range values {
		if typed, ok := value.(bool); ok {
			return &typed
		}
	}
	return nil
}

// firstOptionalInt implements the first optional int operation.
func firstOptionalInt(values ...interface{}) *int {
	for _, value := range values {
		switch typed := value.(type) {
		case int:
			result := typed
			return &result
		case int64:
			result := int(typed)
			return &result
		case float64:
			result := int(typed)
			if float64(result) == typed {
				return &result
			}
		case string:
			trimmed := strings.TrimSpace(typed)
			if trimmed == "" {
				continue
			}
			if parsed, err := strconv.Atoi(trimmed); err == nil {
				result := parsed
				return &result
			}
		}
	}
	return nil
}

// sortInts implements the sort ints operation.
func sortInts(values []int) {
	for i := 1; i < len(values); i++ {
		current := values[i]
		j := i - 1
		for j >= 0 && values[j] > current {
			values[j+1] = values[j]
			j--
		}
		values[j+1] = current
	}
}

// parseRouteCapabilities implements the parse route capabilities operation.
func parseRouteCapabilities(values []string) []api.ModelCapability {
	caps := make([]api.ModelCapability, 0, len(values))
	for _, value := range values {
		if cap, ok := api.ParseModelCapability(value); ok {
			caps = append(caps, cap)
		}
	}
	return caps
}

// capabilityStrings implements the capability strings operation.
func capabilityStrings(values []api.ModelCapability) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			out = append(out, string(value))
		}
	}
	return out
}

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

// handleSkillBuiltin loads a skill definition from the filesystem.
func handleSkillBuiltin(input string) (string, error) {
	var params tools.SkillInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Skill = input
	}
	if params.Skill == "" {
		return "", fmt.Errorf("skill requires a skill name")
	}
	output, err := tools.ExecuteSkill(params)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// handleAgentBuiltin launches a sub-agent subprocess.
func handleAgentBuiltin(input string) (string, error) {
	var params tools.AgentInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid agent input: %w", err)
	}
	_ = routeAgentInputForWorkspace(&params, "")
	output, err := tools.ExecuteAgent(params)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// handleToolSearchBuiltin searches for tools by keyword.
func handleToolSearchBuiltin(input string) (string, error) {
	var params struct {
		Query      string `json:"query"`
		MaxResults int    `json:"max_results,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Query = input
	}
	if params.Query == "" {
		return "", fmt.Errorf("tool_search requires a query")
	}
	if params.MaxResults < 1 {
		params.MaxResults = 5
	}
	reg := NewGlobalToolRegistry()
	out := reg.Search(params.Query, params.MaxResults)
	result, _ := toJSON(out)
	return result, nil
}

// handleNotebookEditBuiltin handles Jupyter notebook cell edits.
func handleNotebookEditBuiltin(input string) (string, error) {
	var params struct {
		NotebookPath string  `json:"notebook_path"`
		CellID       *string `json:"cell_id,omitempty"`
		NewSource    *string `json:"new_source,omitempty"`
		CellType     *string `json:"cell_type,omitempty"`
		EditMode     *string `json:"edit_mode,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid notebook_edit input: %w", err)
	}
	if params.NotebookPath == "" {
		return "", fmt.Errorf("notebook_edit requires notebook_path")
	}

	editInput := notebook.NotebookEditInput{
		NotebookPath: params.NotebookPath,
		CellID:       params.CellID,
		NewSource:    params.NewSource,
		CellType:     params.CellType,
		EditMode:     params.EditMode,
	}

	output, err := notebook.ExecuteNotebookEdit(editInput)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// handleSendUserMessageBuiltin sends a message to the user, resolving attachments.
func handleSendUserMessageBuiltin(input string) (string, error) {
	var params struct {
		Message     string   `json:"message"`
		Attachments []string `json:"attachments,omitempty"`
		Status      string   `json:"status,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Message = input
	}
	if strings.TrimSpace(params.Message) == "" {
		return "", fmt.Errorf("send_user_message requires a message")
	}

	// Resolve attachments: canonicalize paths and check for image types.
	type resolvedAttachment struct {
		Path    string `json:"path"`
		Size    int64  `json:"size"`
		IsImage bool   `json:"is_image"`
	}

	var attachments []resolvedAttachment
	if len(params.Attachments) > 0 {
		for _, p := range params.Attachments {
			a, err := resolveAttachment(p)
			if err != nil {
				return "", fmt.Errorf("failed to resolve attachment %q: %w", p, err)
			}
			attachments = append(attachments, *a)
		}
	}

	status := strings.ToLower(params.Status)
	if status == "" {
		status = "normal"
	}

	sentAt := time.Now().UTC().Format(time.RFC3339)
	result, _ := toJSON(map[string]interface{}{
		"message":     params.Message,
		"attachments": attachments,
		"sent_at":     sentAt,
	})
	return result, nil
}

// resolveAttachment canonicalizes a file path and returns metadata about the attachment.
func resolveAttachment(path string) (*struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	IsImage bool   `json:"is_image"`
}, error) {
	resolved, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}
	meta, err := os.Stat(resolved)
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(resolved))
	isImage := isImagePath(ext)

	return &struct {
		Path    string `json:"path"`
		Size    int64  `json:"size"`
		IsImage bool   `json:"is_image"`
	}{
		Path:    resolved,
		Size:    meta.Size(),
		IsImage: isImage,
	}, nil
}

// isImagePath returns true if the file extension indicates an image.
func isImagePath(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		return true
	default:
		return false
	}
}

// handleConfigBuiltin handles config get/set operations with disk persistence.
func handleConfigBuiltin(input string) (string, error) {
	var params struct {
		Setting string `json:"setting"`
		Value   any    `json:"value,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Setting = input
	}
	if params.Setting == "" {
		return "", fmt.Errorf("config requires a setting name")
	}

	// Determine config file path (~/.tastecode/config.json).
	configPath, err := configFilePath()
	if err != nil {
		return "", fmt.Errorf("resolve config path: %w", err)
	}

	doc := readJSONObject(configPath)

	if params.Value != nil {
		// SET operation.
		previousValue := getNestedValue(doc, params.Setting)
		setNestedValue(doc, params.Setting, params.Value)
		if err := writeJSONObject(configPath, doc); err != nil {
			return "", fmt.Errorf("write config: %w", err)
		}
		result, _ := toJSON(map[string]interface{}{
			"setting":        params.Setting,
			"value":          params.Value,
			"previous_value": previousValue,
			"operation":      "set",
		})
		return result, nil
	}

	// GET operation.
	val := getNestedValue(doc, params.Setting)
	if val == nil {
		result, _ := toJSON(map[string]interface{}{
			"setting":   params.Setting,
			"value":     nil,
			"operation": "get",
		})
		return result, nil
	}
	result, _ := toJSON(map[string]interface{}{
		"setting":   params.Setting,
		"value":     val,
		"operation": "get",
	})
	return result, nil
}

// configFilePath returns the path to the tastecode config file.
func configFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	configDir := filepath.Join(home, ".tastecode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", fmt.Errorf("create config dir: %w", err)
	}
	return filepath.Join(configDir, "config.json"), nil
}

// readJSONObject reads a JSON file and returns it as a map.
func readJSONObject(path string) map[string]interface{} {
	doc := make(map[string]interface{})
	data, err := os.ReadFile(path)
	if err != nil {
		return doc // return empty on error (file may not exist yet).
	}
	_ = json.Unmarshal(data, &doc)
	return doc
}

// writeJSONObject writes a map as formatted JSON to a file.
func writeJSONObject(path string, doc map[string]interface{}) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create dir for config: %w", err)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	// Write atomically via temp file + rename.
	tmpFile, err := os.CreateTemp(filepath.Dir(path), ".config-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	name := tmpFile.Name()
	if _, writeErr := tmpFile.Write(data); writeErr != nil {
		tmpFile.Close()
		os.Remove(name)
		return fmt.Errorf("write temp config: %w", writeErr)
	}
	if closeErr := tmpFile.Close(); closeErr != nil {
		os.Remove(name)
		return fmt.Errorf("close temp config: %w", closeErr)
	}
	if renameErr := os.Rename(name, path); renameErr != nil {
		os.Remove(name)
		return fmt.Errorf("rename config: %w", renameErr)
	}
	return nil
}

// getNestedValue retrieves a value from a map using dot-separated keys.
func getNestedValue(doc map[string]interface{}, key string) interface{} {
	parts := strings.Split(key, ".")
	curr := interface{}(doc)
	for _, part := range parts {
		switch m := curr.(type) {
		case map[string]interface{}:
			curr = m[part]
		default:
			return nil
		}
	}
	return curr
}

// setNestedValue sets a value in a map using dot-separated keys, creating intermediate maps as needed.
func setNestedValue(doc map[string]interface{}, key string, value interface{}) {
	parts := strings.Split(key, ".")
	curr := doc
	for _, part := range parts[:len(parts)-1] {
		if _, ok := curr[part]; !ok {
			curr[part] = make(map[string]interface{})
		}
		var next map[string]interface{}
		switch v := curr[part].(type) {
		case map[string]interface{}:
			next = v
		default:
			newMap := make(map[string]interface{})
			curr[part] = newMap
			next = newMap
		}
		curr = next
	}
	lastKey := parts[len(parts)-1]
	curr[lastKey] = value
}

// handleReplBuiltin handles REPL code execution by delegating to ExecuteREPL.
func handleReplBuiltin(input string) (string, error) {
	var params struct {
		Code      string `json:"code"`
		Language  string `json:"language"`
		TimeoutMs *int64 `json:"timeout_ms,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid repl input: %w", err)
	}

	replInput := ReplInput{
		Code:     params.Code,
		Language: params.Language,
	}

	out, err := ExecuteREPL(context.Background(), replInput)
	if err != nil {
		return "", fmt.Errorf("repl execution failed: %w", err)
	}

	s, err := out.ToJSON()
	if err != nil {
		return "", fmt.Errorf("marshal repl output: %w", err)
	}
	return s, nil
}

// handlePowershellBuiltin handles PowerShell command execution.
func handlePowershellBuiltin(input string) (string, error) {
	var params struct {
		Command         string `json:"command"`
		Timeout         int    `json:"timeout,omitempty"`
		Description     string `json:"description,omitempty"`
		RunInBackground bool   `json:"run_in_background,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Command = input
	}
	if params.Command == "" {
		return "", fmt.Errorf("powershell requires a command")
	}
	cmd := fmt.Sprintf("pwsh -Command %q", params.Command)
	bashInput := fmt.Sprintf(`{"command":%q}`, cmd)
	return handleBashBuiltin(bashInput)
}

func handleCmdBuiltin(input string) (string, error) {
	exec := NewToolExecutor(".").(*toolExecutor)
	return exec.handleCmd(context.Background(), input)
}

// handleAskUserQuestionBuiltin renders a question with numbered options to stdout and reads user input.
func handleAskUserQuestionBuiltin(input string) (string, error) {
	var params struct {
		Question string   `json:"question"`
		Options  []string `json:"options,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Question = input
	}
	if params.Question == "" {
		return "", fmt.Errorf("ask_user_question requires a question")
	}

	stdout := os.Stdout
	stdin := os.Stdin

	// Display the question to the user via stdout.
	fmt.Fprintf(stdout, "\n[Question] %s\n", params.Question)

	var answer string
	if len(params.Options) > 0 {
		for i, opt := range params.Options {
			fmt.Fprintf(stdout, "  %d. %s\n", i+1, opt)
		}
		fmt.Fprintf(stdout, "Enter choice (1-%d): ", len(params.Options))
	} else {
		fmt.Fprint(stdout, "Your answer: ")
	}

	// Read user response from stdin.
	reader := bufio.NewReader(stdin)
	response, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("failed to read user input: %w", err)
	}
	answer = strings.TrimSpace(response)

	// If options were provided, resolve the numeric choice.
	resolvedAnswer := answer
	if len(params.Options) > 0 {
		idx, parseErr := strconv.Atoi(answer)
		if parseErr == nil && idx >= 1 && idx <= len(params.Options) {
			resolvedAnswer = params.Options[idx-1]
		}
	}

	result, _ := toJSON(map[string]interface{}{
		"question": params.Question,
		"answer":   resolvedAnswer,
		"status":   "answered",
	})
	return result, nil
}

// handleWorkLedgerPruneBuiltin implements the handle work ledger prune builtin operation.
func handleWorkLedgerPruneBuiltin(input string) (string, error) {
	var params struct {
		WorkspaceRoot string `json:"workspace_root,omitempty"`
		Workspace     string `json:"workspace,omitempty"`
		CWD           string `json:"cwd,omitempty"`
		TeamID        string `json:"team_id,omitempty"`
		AgentID       string `json:"agent_id,omitempty"`
		Type          string `json:"type,omitempty"`
		Before        string `json:"before,omitempty"`
		KeepLast      int    `json:"keep_last,omitempty"`
		DryRun        bool   `json:"dry_run,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid work_ledger_prune input: %w", err)
	}
	workspaceRoot := firstNonEmpty(params.WorkspaceRoot, params.Workspace, params.CWD)
	if abs, err := filepath.Abs(strings.TrimSpace(workspaceRoot)); err == nil && strings.TrimSpace(workspaceRoot) != "" {
		workspaceRoot = abs
	}
	var before time.Time
	if strings.TrimSpace(params.Before) != "" {
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(params.Before))
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, strings.TrimSpace(params.Before))
		}
		if err != nil {
			return "", fmt.Errorf("invalid before timestamp %q: %w", params.Before, err)
		}
		before = parsed
	}
	result, err := workledger.Prune(workledger.PruneOptions{
		Filter: workledger.Filter{
			WorkspaceRoot: workspaceRoot,
			TeamID:        strings.TrimSpace(params.TeamID),
			AgentID:       strings.TrimSpace(params.AgentID),
			Type:          strings.TrimSpace(params.Type),
		},
		Before:   before,
		KeepLast: params.KeepLast,
		DryRun:   params.DryRun,
	})
	if err != nil {
		return "", err
	}
	return toJSON(map[string]any{
		"source":         "work-ledger",
		"workspace_root": workspaceRoot,
		"result":         result,
	})
}

// handleWorkLedgerBuiltin implements the handle work ledger builtin operation.
func handleWorkLedgerBuiltin(input string) (string, error) {
	var params struct {
		Action        string `json:"action,omitempty"`
		WorkspaceRoot string `json:"workspace_root,omitempty"`
		Workspace     string `json:"workspace,omitempty"`
		CWD           string `json:"cwd,omitempty"`
		TeamID        string `json:"team_id,omitempty"`
		AgentID       string `json:"agent_id,omitempty"`
		Type          string `json:"type,omitempty"`
		Limit         int    `json:"limit,omitempty"`
		Snapshot      *bool  `json:"snapshot,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid work_ledger input: %w", err)
	}
	action := strings.ToLower(strings.TrimSpace(params.Action))
	if action == "" {
		action = "snapshot"
	}
	workspaceRoot := firstNonEmpty(params.WorkspaceRoot, params.Workspace, params.CWD)
	if abs, err := filepath.Abs(strings.TrimSpace(workspaceRoot)); err == nil && strings.TrimSpace(workspaceRoot) != "" {
		workspaceRoot = abs
	}
	filter := workledger.Filter{
		WorkspaceRoot: workspaceRoot,
		TeamID:        strings.TrimSpace(params.TeamID),
		AgentID:       strings.TrimSpace(params.AgentID),
		Type:          strings.TrimSpace(params.Type),
		Limit:         params.Limit,
	}
	switch action {
	case "events", "replay", "list":
		events, err := workledger.Replay(filter)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]any{
			"source":         "work-ledger",
			"workspace_root": workspaceRoot,
			"path":           workledger.Default().Path(),
			"events":         events,
			"count":          len(events),
		})
	case "snapshot", "status", "summary", "get", "show":
		events, err := workledger.Replay(filter)
		if err != nil {
			return "", err
		}
		snapshot := workledger.Reduce(events)
		if strings.TrimSpace(snapshot.WorkspaceRoot) == "" {
			snapshot.WorkspaceRoot = workspaceRoot
		}
		return toJSON(map[string]any{
			"source":         "work-ledger",
			"workspace_root": workspaceRoot,
			"path":           workledger.Default().Path(),
			"snapshot":       snapshot,
			"events":         events,
			"count":          len(events),
		})
	default:
		return "", fmt.Errorf("unknown work_ledger action %q", params.Action)
	}
}

// handleListMcpResourcesBuiltin lists resources from MCP servers.
func handleListMcpResourcesBuiltin(input string) (string, error) {
	var params struct {
		Server string `json:"server,omitempty"`
	}
	_ = json.Unmarshal([]byte(input), &params)
	if params.Server != "" {
		if resolved, ok := defaultMcpRegistry.ResolveServerName(params.Server); ok {
			params.Server = resolved
		}
		resources, err := defaultMcpRegistry.ListResources(params.Server)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{
			"server":    params.Server,
			"resources": resources,
			"count":     len(resources),
		})
	}

	type serverResources struct {
		Server    string            `json:"server"`
		Resources []McpResourceInfo `json:"resources"`
		Status    string            `json:"status"`
	}
	servers := defaultMcpRegistry.ListServers()
	out := make([]serverResources, 0, len(servers))
	count := 0
	for _, server := range servers {
		item := serverResources{
			Server:    server.ServerName,
			Resources: nil,
			Status:    server.Status.String(),
		}
		if server.Status == McpConnected {
			item.Resources = server.Resources
			count += len(server.Resources)
		}
		out = append(out, item)
	}
	return toJSON(map[string]interface{}{
		"servers":   out,
		"resources": out,
		"count":     count,
	})
}

// handleReadMcpResourceBuiltin reads a resource from an MCP server.
func handleReadMcpResourceBuiltin(input string) (string, error) {
	var params struct {
		Server string `json:"server,omitempty"`
		URI    string `json:"uri"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.URI == "" {
		return "", fmt.Errorf("read_mcp_resource requires uri")
	}
	if params.Server != "" {
		if resolved, ok := defaultMcpRegistry.ResolveServerName(params.Server); ok {
			params.Server = resolved
		}
		resource, err := defaultMcpRegistry.ReadResource(params.Server, params.URI)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{
			"server":   params.Server,
			"resource": resource,
		})
	}
	for _, server := range defaultMcpRegistry.ListServers() {
		if server.Status != McpConnected {
			continue
		}
		for _, resource := range server.Resources {
			if resource.URI == params.URI {
				return toJSON(map[string]interface{}{
					"server":   server.ServerName,
					"resource": resource,
				})
			}
		}
	}
	return "", fmt.Errorf("resource %q not found on connected MCP servers", params.URI)
}

// handleMcpAuthBuiltin handles MCP server authentication.
func handleMcpAuthBuiltin(input string) (string, error) {
	var params struct {
		Server string `json:"server"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.Server == "" {
		return "", fmt.Errorf("mcp_auth requires server")
	}
	if resolved, ok := defaultMcpRegistry.ResolveServerName(params.Server); ok {
		params.Server = resolved
	}
	server, ok := defaultMcpRegistry.GetServer(params.Server)
	if !ok {
		return toJSON(map[string]interface{}{
			"server":  params.Server,
			"status":  McpDisconnected.String(),
			"message": "server not registered",
		})
	}
	return toJSON(map[string]interface{}{
		"server":  params.Server,
		"status":  server.Status.String(),
		"message": "authentication must be completed by the configured MCP transport",
	})
}

// handleRemoteTriggerBuiltin triggers a remote action.
func handleRemoteTriggerBuiltin(input string) (string, error) {
	var params struct {
		URL     string            `json:"url"`
		Method  string            `json:"method,omitempty"`
		Headers map[string]string `json:"headers,omitempty"`
		Body    string            `json:"body,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.URL == "" {
		return "", fmt.Errorf("remote_trigger requires url")
	}
	method := strings.ToUpper(strings.TrimSpace(params.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodHead:
	default:
		return "", fmt.Errorf("unsupported HTTP method: %s", method)
	}
	var body io.Reader
	if params.Body != "" {
		body = strings.NewReader(params.Body)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, params.URL, body)
	if err != nil {
		return "", fmt.Errorf("create remote trigger request: %w", err)
	}
	req.Header.Set("User-Agent", "tastecode-go-tools/0.1")
	for key, value := range params.Headers {
		if strings.TrimSpace(key) != "" {
			req.Header.Set(key, value)
		}
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return toJSON(map[string]interface{}{
			"url":     params.URL,
			"method":  method,
			"error":   err.Error(),
			"success": false,
		})
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return toJSON(map[string]interface{}{
			"url":         params.URL,
			"method":      method,
			"status_code": resp.StatusCode,
			"error":       readErr.Error(),
			"success":     false,
		})
	}
	text := string(data)
	if len(text) > 8192 {
		text = fmt.Sprintf("%s\n\n[response truncated - %d bytes total]", text[:8192], len(data))
	}
	return toJSON(map[string]interface{}{
		"url":         params.URL,
		"method":      method,
		"status_code": resp.StatusCode,
		"body":        text,
		"success":     resp.StatusCode >= 200 && resp.StatusCode < 300,
	})
}

// handleMcpToolBuiltin executes a tool from an MCP server.
func handleMcpToolBuiltin(input string) (string, error) {
	var params struct {
		Server    string                 `json:"server"`
		Tool      string                 `json:"tool"`
		Arguments map[string]interface{} `json:"arguments,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid mcp input: %w", err)
	}
	if params.Server == "" || params.Tool == "" {
		return "", fmt.Errorf("mcp requires server and tool")
	}
	if resolved, ok := defaultMcpRegistry.ResolveServerName(params.Server); ok {
		params.Server = resolved
	}
	tools, err := defaultMcpRegistry.ListTools(params.Server)
	if err != nil {
		return "", err
	}
	if params.Tool == "__list_tools" || params.Tool == "list_tools" {
		return toJSON(map[string]interface{}{
			"server": params.Server,
			"tools":  tools,
			"count":  len(tools),
		})
	}
	for _, tool := range tools {
		if tool.Name == params.Tool {
			return toJSON(map[string]interface{}{
				"server": params.Server,
				"tool":   params.Tool,
				"status": "error",
				"error":  "tool execution requires an active MCP client transport",
			})
		}
	}
	return "", fmt.Errorf("tool %q not found on MCP server %q", params.Tool, params.Server)
}

// handleTestingPermissionBuiltin is a test-only permission verification tool.
func handleTestingPermissionBuiltin(input string) (string, error) {
	var params struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.Action == "" {
		return "", fmt.Errorf("testing_permission requires action")
	}
	result, _ := toJSON(map[string]interface{}{
		"action":  params.Action,
		"allowed": true,
	})
	return result, nil
}
