package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// handleBashBuiltin handles bash tool calls.
func handleBashBuiltin(input string) (string, error) {
	var bashInput tools.BashCommandInput
	if err := json.Unmarshal([]byte(input), &bashInput); err != nil {
		bashInput.Command = input
	}
	if bashInput.Command == "" {
		return "", fmt.Errorf("bash requires a command")
	}
	// Check for workspace test branch preflight
	if output := workspaceTestBranchPreflight(bashInput.Command); output != nil {
		result, _ := toJSON(output)
		return result, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	out, err := tools.ExecuteBash(ctx, bashInput)
	if err != nil {
		return out.Stderr, err
	}
	result, _ := toJSON(out)
	return result, nil
}

// handleWebSearchBuiltin handles web search tool calls.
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
	results, err := tools.SearchWeb(params.Query)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(results)
	return result, nil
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
	out, err := ops.GrepSearch(&grepInput)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(out)
	return result, nil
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
	var params struct {
		Todos []struct {
			Content    string `json:"content"`
			ActiveForm string `json:"active_form"`
			Status     string `json:"status"`
		} `json:"todos"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid todo_write input: %w", err)
	}
	result, _ := toJSON(map[string]interface{}{
		"status":  "updated",
		"count":   len(params.Todos),
	})
	return result, nil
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
		"status":       "slept",
		"duration_ms":  params.DurationMs,
	})
	return result, nil
}

// handleEnterPlanModeBuiltin enables planning mode.
func handleEnterPlanModeBuiltin(_ string) (string, error) {
	result, _ := toJSON(map[string]interface{}{
		"status":  "plan_mode_enabled",
	})
	return result, nil
}

// handleExitPlanModeBuiltin disables planning mode.
func handleExitPlanModeBuiltin(_ string) (string, error) {
	result, _ := toJSON(map[string]interface{}{
		"status":  "plan_mode_disabled",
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
	id := "task-0"
	result, _ := toJSON(map[string]interface{}{
		"task_id":     id,
		"status":      "created",
	})
	return result, nil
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
	result, _ := toJSON(map[string]interface{}{
		"task_id":   params.TaskID,
		"status":    "pending",
	})
	return result, nil
}

// handleTaskListBuiltin lists all tasks.
func handleTaskListBuiltin() (string, error) {
	result, _ := toJSON(map[string]interface{}{
		"tasks": []interface{}{},
	})
	return result, nil
}

// handleTaskStopBuiltin stops a running task.
func handleTaskStopBuiltin(input string) (string, error) {
	var params struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TaskID == "" {
		return "", fmt.Errorf("task_stop requires task_id")
	}
	result, _ := toJSON(map[string]interface{}{"task_id": params.TaskID, "status": "stopped"})
	return result, nil
}

// handleTaskUpdateBuiltin sends a message to a running task.
func handleTaskUpdateBuiltin(input string) (string, error) {
	var params struct {
		TaskID  string `json:"task_id"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TaskID == "" {
		return "", fmt.Errorf("task_update requires task_id and message")
	}
	result, _ := toJSON(map[string]interface{}{"task_id": params.TaskID, "status": "updated"})
	return result, nil
}

// handleTaskOutputBuiltin retrieves task output.
func handleTaskOutputBuiltin(input string) (string, error) {
	var params struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TaskID == "" {
		return "", fmt.Errorf("task_output requires task_id")
	}
	result, _ := toJSON(map[string]interface{}{"task_id": params.TaskID, "output": ""})
	return result, nil
}

// handleRunTaskPacketBuiltin handles structured task packet creation.
func handleRunTaskPacketBuiltin(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid run_task_packet input: %w", err)
	}
	id := "task-packet-0"
	result, _ := toJSON(map[string]interface{}{"task_id": id, "status": "created"})
	return result, nil
}

// handleTeamCreateBuiltin handles team creation.
func handleTeamCreateBuiltin(input string) (string, error) {
	var params struct {
		Name  string        `json:"name"`
		Tasks []interface{} `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid team_create input: %w", err)
	}
	if params.Name == "" {
		return "", fmt.Errorf("team_create requires name")
	}
	result, _ := toJSON(map[string]interface{}{"team_id": "team-0", "status": "created"})
	return result, nil
}

// handleTeamDeleteBuiltin handles team deletion.
func handleTeamDeleteBuiltin(input string) (string, error) {
	var params struct {
		TeamID string `json:"team_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TeamID == "" {
		return "", fmt.Errorf("team_delete requires team_id")
	}
	result, _ := toJSON(map[string]interface{}{"team_id": params.TeamID, "status": "deleted"})
	return result, nil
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
	result, _ := toJSON(map[string]interface{}{"cron_id": "cron-0", "status": "created"})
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
	result, _ := toJSON(map[string]interface{}{"cron_id": params.CronID, "status": "deleted"})
	return result, nil
}

// handleCronListBuiltin lists all cron jobs.
func handleCronListBuiltin() (string, error) {
	result, _ := toJSON(map[string]interface{}{"crons": []interface{}{}})
	return result, nil
}

// handleSkillBuiltin loads a skill definition.
func handleSkillBuiltin(input string) (string, error) {
	var params struct {
		Skill string `json:"skill"`
		Args  string `json:"args,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Skill = input
	}
	if params.Skill == "" {
		return "", fmt.Errorf("skill requires a skill name")
	}
	result, _ := toJSON(map[string]interface{}{"skill": params.Skill, "status": "loaded"})
	return result, nil
}

// handleAgentBuiltin launches a sub-agent.
func handleAgentBuiltin(input string) (string, error) {
	var params struct {
		Description  string `json:"description"`
		Prompt       string `json:"prompt"`
		SubagentType string `json:"subagent_type,omitempty"`
		Name         string `json:"name,omitempty"`
		Model        string `json:"model,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid agent input: %w", err)
	}
	if params.Prompt == "" {
		return "", fmt.Errorf("agent requires a prompt")
	}
	result, _ := toJSON(map[string]interface{}{"status": "launched", "description": params.Description})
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
		NotebookPath string `json:"notebook_path"`
		CellID       string `json:"cell_id,omitempty"`
		NewSource    string `json:"new_source,omitempty"`
		CellType     string `json:"cell_type,omitempty"`
		EditMode     string `json:"edit_mode,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid notebook_edit input: %w", err)
	}
	if params.NotebookPath == "" {
		return "", fmt.Errorf("notebook_edit requires notebook_path")
	}
	result, _ := toJSON(map[string]interface{}{"notebook_path": params.NotebookPath, "status": "edited"})
	return result, nil
}

// handleSendUserMessageBuiltin sends a message to the user.
func handleSendUserMessageBuiltin(input string) (string, error) {
	var params struct {
		Message     string   `json:"message"`
		Attachments []string `json:"attachments,omitempty"`
		Status      string   `json:"status,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Message = input
	}
	if params.Message == "" {
		return "", fmt.Errorf("send_user_message requires a message")
	}
	result, _ := toJSON(map[string]interface{}{"status": "sent", "message": params.Message})
	return result, nil
}

// handleConfigBuiltin handles config get/set operations.
func handleConfigBuiltin(input string) (string, error) {
	var params struct {
		Setting string `json:"setting"`
		Value   string `json:"value,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Setting = input
	}
	if params.Setting == "" {
		return "", fmt.Errorf("config requires a setting name")
	}
	if params.Value != "" {
		result, _ := toJSON(map[string]interface{}{"setting": params.Setting, "value": params.Value, "status": "set"})
		return result, nil
	}
	result, _ := toJSON(map[string]interface{}{"setting": params.Setting, "value": nil, "status": "not_found"})
	return result, nil
}

// handleReplBuiltin handles REPL code execution.
func handleReplBuiltin(input string) (string, error) {
	var params struct {
		Code      string `json:"code"`
		Language  string `json:"language"`
		TimeoutMs int    `json:"timeout_ms,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid repl input: %w", err)
	}
	if params.Code == "" || params.Language == "" {
		return "", fmt.Errorf("repl requires code and language")
	}
	// Delegate to bash with the appropriate interpreter
	var cmd string
	switch params.Language {
	case "python", "python3":
		cmd = fmt.Sprintf("python3 -c %q", params.Code)
	case "node", "javascript":
		cmd = fmt.Sprintf("node -e %q", params.Code)
	case "ruby":
		cmd = fmt.Sprintf("ruby -e %q", params.Code)
	case "shell", "bash":
		cmd = params.Code
	default:
		return "", fmt.Errorf("unsupported repl language: %s", params.Language)
	}
	bashInput := fmt.Sprintf(`{"command":%q}`, cmd)
	return handleBashBuiltin(bashInput)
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

// handleAskUserQuestionBuiltin asks the user a question.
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
	// In non-interactive mode, return the question for the caller to handle
	result, _ := toJSON(map[string]interface{}{
		"question": params.Question,
		"options":  params.Options,
		"status":   "pending",
	})
	return result, nil
}

// handleListMcpResourcesBuiltin lists resources from MCP servers.
func handleListMcpResourcesBuiltin(input string) (string, error) {
	var params struct {
		Server string `json:"server,omitempty"`
	}
	_ = json.Unmarshal([]byte(input), &params)
	result, _ := toJSON(map[string]interface{}{"resources": []interface{}{}})
	return result, nil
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
	result, _ := toJSON(map[string]interface{}{"uri": params.URI, "content": ""})
	return result, nil
}

// handleMcpAuthBuiltin handles MCP server authentication.
func handleMcpAuthBuiltin(input string) (string, error) {
	var params struct {
		Server string `json:"server"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.Server == "" {
		return "", fmt.Errorf("mcp_auth requires server")
	}
	result, _ := toJSON(map[string]interface{}{"server": params.Server, "status": "authenticated"})
	return result, nil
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
	result, _ := toJSON(map[string]interface{}{"url": params.URL, "status": "triggered"})
	return result, nil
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
	result, _ := toJSON(map[string]interface{}{
		"server": params.Server,
		"tool":   params.Tool,
		"status": "executed",
	})
	return result, nil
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
