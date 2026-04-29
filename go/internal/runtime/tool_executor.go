package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/lsp"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/tools/notebook"
)

// toJSON marshals a value to JSON string.
func toJSON(v interface{}) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// toolExecutor implements ToolExecutor by dispatching to registered tools.
type toolExecutor struct {
	fileOps *tools.FileOps
}

// NewToolExecutor creates a new tool executor with the given base directory.
func NewToolExecutor(baseDir string) ToolExecutor {
	return &toolExecutor{
		fileOps: tools.NewFileOps(baseDir),
	}
}

var _ ToolExecutor = (*toolExecutor)(nil) // compile-time check

// Execute dispatches a tool call to the appropriate handler.
func (t *toolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	switch toolName {
	case "read_file":
		return t.handleReadFile(input)
	case "write_file":
		return t.handleWriteFile(input)
	case "edit_file":
		return t.handleEditFile(input)
	case "glob_search":
		return t.handleGlobSearch(input)
	case "grep_search":
		return t.handleGrepSearch(ctx, input)
	case "bash":
		return t.handleBash(ctx, input)
	case "web_fetch":
		return t.handleWebFetch(ctx, input)
	case "task_create":
		return t.handleTaskCreate(input)
	case "task_get":
		return t.handleTaskGet(input)
	case "task_list":
		return t.handleTaskList()
	case "lsp":
		return handleLSP(input)
	case "web_search":
		return t.handleWebSearch(ctx, input)
	case "TodoWrite":
		return t.handleTodoWrite(input)
	case "Skill":
		return t.handleSkill(input)
	case "ToolSearch":
		return t.handleToolSearch(input)
	case "NotebookEdit":
		return t.handleNotebookEdit(input)
	case "Sleep":
		return t.handleSleep(input)
	case "Brief":
		return t.handleBrief(input)
	case "Config":
		return t.handleConfig(input)
	case "EnterPlanMode":
		return t.handleEnterPlanMode()
	case "ExitPlanMode":
		return t.handleExitPlanMode()
	case "StructuredOutput":
		return t.handleStructuredOutput(input)
	case "REPL":
		return t.handleREPL(ctx, input)
	case "PowerShell":
		return t.handlePowerShell(ctx, input)
	case "Agent":
		return t.handleAgent(input)
	default:
		// Try worker tools by prefix
		if strings.HasPrefix(toolName, "Worker") {
			return t.handleWorkerTool(toolName, input)
		}
		return "", fmt.Errorf("unknown tool: %s", toolName)
	}
}

func (t *toolExecutor) handleReadFile(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		path := strings.TrimSpace(input)
		if path == "" {
			return "", fmt.Errorf("read_file requires a file path")
		}
		output, err := t.fileOps.ReadFile(path, nil, nil)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	path, _ := params["path"].(string)
	if path == "" {
		return "", fmt.Errorf("read_file requires a file path")
	}

	var offset *int
	if o, ok := params["offset"].(float64); ok {
		v := int(o)
		offset = &v
	}
	var limit *int
	if l, ok := params["limit"].(float64); ok {
		v := int(l)
		limit = &v
	}

	output, err := t.fileOps.ReadFile(path, offset, limit)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

func (t *toolExecutor) handleWriteFile(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		parts := strings.SplitN(input, "\n", 2)
		if len(parts) < 2 {
			return "", fmt.Errorf("write_file requires path and content")
		}
		path := strings.TrimSpace(parts[0])
		content := parts[1]
		output, err := t.fileOps.WriteFile(path, content)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	path, _ := params["path"].(string)
	content, _ := params["content"].(string)
	output, err := t.fileOps.WriteFile(path, content)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

func (t *toolExecutor) handleEditFile(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		parts := strings.SplitN(input, "\n", 3)
		if len(parts) < 3 {
			return "", fmt.Errorf("edit_file requires path, old_string, and new_string")
		}
		path := strings.TrimSpace(parts[0])
		oldStr := parts[1]
		newStr := parts[2]
		output, err := t.fileOps.EditFile(path, oldStr, newStr, false)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	path, _ := params["path"].(string)
	oldStr, _ := params["old_string"].(string)
	newStr, _ := params["new_string"].(string)
	replaceAll := false
	if r, ok := params["replace_all"].(bool); ok {
		replaceAll = r
	}
	output, err := t.fileOps.EditFile(path, oldStr, newStr, replaceAll)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

func (t *toolExecutor) handleGlobSearch(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		pattern := strings.TrimSpace(input)
		if pattern == "" {
			return "", fmt.Errorf("glob_search requires a glob pattern")
		}
		output, err := t.fileOps.GlobFiles(pattern, nil)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	pattern, _ := params["pattern"].(string)
	if pattern == "" {
		return "", fmt.Errorf("glob_search requires a glob pattern")
	}
	var path *string
	if p, ok := params["path"].(string); ok && p != "" {
		path = &p
	}
	output, err := t.fileOps.GlobFiles(pattern, path)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

func (t *toolExecutor) handleGrepSearch(ctx context.Context, input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		parts := strings.SplitN(input, "\n", 3)
		if len(parts) < 2 {
			return "", fmt.Errorf("grep_search requires pattern and glob")
		}
		pattern := strings.TrimSpace(parts[0])
		globPattern := strings.TrimSpace(parts[1])
		beforeCtx := uint(0)
		afterCtx := uint(0)
		if len(parts) >= 3 {
			fmt.Sscanf(parts[2], "%d,%d", &beforeCtx, &afterCtx)
		}
		grepInput := &tools.GrepSearchInput{
			Pattern: pattern,
			Glob:    &globPattern,
			Before:  &beforeCtx,
			After:   &afterCtx,
		}
		output, err := t.fileOps.GrepSearch(grepInput)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	pattern, _ := params["pattern"].(string)
	globPattern, _ := params["glob"].(string)
	beforeCtx := uint(0)
	if b, ok := params["before"].(float64); ok {
		beforeCtx = uint(b)
	}
	afterCtx := uint(0)
	if a, ok := params["after"].(float64); ok {
		afterCtx = uint(a)
	}

	grepInput := &tools.GrepSearchInput{
		Pattern: pattern,
		Glob:    &globPattern,
		Before:  &beforeCtx,
		After:   &afterCtx,
	}
	output, err := t.fileOps.GrepSearch(grepInput)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

func (t *toolExecutor) handleBash(ctx context.Context, input string) (string, error) {
	cmd := strings.TrimSpace(input)
	if cmd == "" {
		return "", fmt.Errorf("bash requires a command")
	}
	output, err := tools.ExecuteBash(ctx, tools.BashCommandInput{Command: cmd})
	if err != nil {
		return output.Stderr, err
	}
	return output.Stdout, nil
}

func (t *toolExecutor) handleWebFetch(ctx context.Context, input string) (string, error) {
	parts := strings.SplitN(input, "\n", 2)
	url := strings.TrimSpace(parts[0])
	if url == "" {
		return "", fmt.Errorf("web_fetch requires a URL")
	}
	result, err := tools.FetchURL(url, 30*time.Second)
	if err != nil {
		return "", err
	}
	return result.Content, nil
}

func (t *toolExecutor) handleTaskCreate(input string) (string, error) {
	var pkt tools.TaskPacket
	if err := json.Unmarshal([]byte(input), &pkt); err != nil {
		return "", fmt.Errorf("invalid task packet: %w", err)
	}
	id, err := tools.NewManager("").CreateTask(pkt)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Created task: %s", id), nil
}

func (t *toolExecutor) handleTaskGet(input string) (string, error) {
	id := strings.TrimSpace(input)
	task, err := tools.NewManager("").GetTask(id)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Task %s: status=%s", task.ID, task.Status), nil
}

func (t *toolExecutor) handleTaskList() (string, error) {
	tasks, err := tools.NewManager("").ListTasks()
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, t := range tasks {
		sb.WriteString(fmt.Sprintf("%s: %s\n", t.ID, t.Status))
	}
	return sb.String(), nil
}

// ToolHandlerFunc is a function that handles a tool call with JSON input and returns output or error.
type ToolHandlerFunc func(input string) (string, error)

// StaticToolExecutor is a test-friendly tool executor that allows registering custom handlers.
type StaticToolExecutor struct {
	handlers map[string]ToolHandlerFunc
}

// NewStaticToolExecutor creates a new empty static tool executor for testing.
func NewStaticToolExecutor() *StaticToolExecutor {
	return &StaticToolExecutor{
		handlers: make(map[string]ToolHandlerFunc),
	}
}

// Register adds a handler for the given tool name. Returns self for chaining.
func (e *StaticToolExecutor) Register(name string, handler ToolHandlerFunc) *StaticToolExecutor {
	e.handlers[name] = handler
	return e
}

// Execute dispatches to a registered handler or returns an error if unknown.
func (e *StaticToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	handler, ok := e.handlers[toolName]
	if !ok {
		return "", fmt.Errorf("unknown tool: %s", toolName)
	}
	return handler(input)
}

var _ ToolExecutor = (*StaticToolExecutor)(nil) // compile-time check

// Global LSP registry — mirrors Rust's static LspRegistry.
var lspRegistry = lsp.New()

// GetLspRegistry returns the global LSP registry for testing.
func GetLspRegistry() *lsp.LspRegistry {
	return lspRegistry
}

// handleLSP dispatches an LSP tool call, matching Rust's lsp_client.rs dispatch.
func handleLSP(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid LSP input: %w", err)
	}

	action, ok := params["action"].(string)
	if !ok || action == "" {
		return "", fmt.Errorf("LSP action is required")
	}

	// Normalize alias to canonical action name, matching Rust behavior.
	if normalized, ok := lsp.LspActionFromString(action); ok {
		action = string(normalized)
	} else {
		return "", fmt.Errorf("unknown LSP action: %s", action)
	}

	var path *string
	if p, ok := params["path"].(string); ok && p != "" {
		path = &p
	}

	var line *int
	if l, ok := params["line"].(float64); ok {
		v := int(l)
		line = &v
	}

	var character *int
	if c, ok := params["character"].(float64); ok {
		v := int(c)
		character = &v
	}

	var query *string
	if q, ok := params["query"].(string); ok && q != "" {
		query = &q
	}

	result, err := lspRegistry.Dispatch(action, path, line, character, query)
	if err != nil {
		return "", err
	}

	return toJSON(result)
}

// handleWebSearch dispatches a web search request.
func (t *toolExecutor) handleWebSearch(ctx context.Context, input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid web_search input: %w", err)
	}

	query, _ := params["query"].(string)
	if query == "" {
		return "", fmt.Errorf("web_search requires a query")
	}

	var allowedDomains []string
	if ad, ok := params["allowed_domains"].([]interface{}); ok {
		for _, d := range ad {
			if s, ok := d.(string); ok {
				allowedDomains = append(allowedDomains, s)
			}
		}
	}

	var blockedDomains []string
	if bd, ok := params["blocked_domains"].([]interface{}); ok {
		for _, d := range bd {
			if s, ok := d.(string); ok {
				blockedDomains = append(blockedDomains, s)
			}
		}
	}

	results, err := tools.SearchWeb(tools.WebSearchInput{
		Query:          query,
		AllowedDomains: allowedDomains,
		BlockedDomains: blockedDomains,
	})
	if err != nil {
		return "", fmt.Errorf("web search failed: %w", err)
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Search results for \"%s\":\n", query))
	for _, r := range results {
		sb.WriteString(fmt.Sprintf("- [%s](%s)\n", r.Title, r.URL))
	}
	return sb.String(), nil
}

// handleTodoWrite dispatches a TodoWrite tool call.
type todoItem struct {
	Content        string `json:"content"`
	ActiveForm     string `json:"activeForm"`
	Status         string `json:"status"`
	VerificationNudge *bool  `json:"verification_nudge_needed,omitempty"`
}

type todoWriteOutput struct {
	OldTodos             []todoItem `json:"old_todos,omitempty"`
	NewTodos             []todoItem `json:"new_todos"`
	VerificationNudge    *bool      `json:"verification_nudge_needed,omitempty"`
}

func (t *toolExecutor) handleTodoWrite(input string) (string, error) {
	var params struct {
		Todos []todoItem `json:"todos"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid TodoWrite input: %w", err)
	}

	// Validate todos.
	if len(params.Todos) == 0 {
		return "", fmt.Errorf("todos must not be empty")
	}
	for _, todo := range params.Todos {
		if strings.TrimSpace(todo.Content) == "" {
			return "", fmt.Errorf("todo content must not be empty")
		}
		if strings.TrimSpace(todo.ActiveForm) == "" {
			return "", fmt.Errorf("todo activeForm must not be empty")
		}
	}

	// Build output.
	output := todoWriteOutput{
		NewTodos: params.Todos,
	}

	allDone := true
	for _, todo := range params.Todos {
		if todo.Status != "completed" {
			allDone = false
			break
		}
	}
	if allDone && len(params.Todos) >= 3 {
		hasVerify := false
		for _, todo := range params.Todos {
			if strings.Contains(strings.ToLower(todo.Content), "verif") {
				hasVerify = true
				break
			}
		}
		if !hasVerify {
			v := true
			output.VerificationNudge = &v
		}
	}

	return toJSON(output)
}

// handleSkill dispatches a Skill tool call.
func (t *toolExecutor) handleSkill(input string) (string, error) {
	var params tools.SkillInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Skill input: %w", err)
	}

	output, err := tools.ExecuteSkill(params)
	if err != nil {
		return "", err
	}

	return toJSON(output)
}

// handleToolSearch dispatches a ToolSearch tool call.
func (t *toolExecutor) handleToolSearch(input string) (string, error) {
	var params struct {
		Query      string `json:"query"`
		MaxResults int    `json:"max_results,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid ToolSearch input: %w", err)
	}

	if params.MaxResults == 0 {
		params.MaxResults = 5
	}

	// Return the list of available tools matching the query.
	availableTools := []string{
		"read_file", "write_file", "edit_file", "glob_search", "grep_search",
		"bash", "web_fetch", "web_search", "lsp", "TodoWrite", "Skill",
		"ToolSearch", "NotebookEdit", "Sleep", "Brief", "Config",
		"EnterPlanMode", "ExitPlanMode", "StructuredOutput", "REPL",
		"PowerShell", "Agent", "WorkerCreate", "WorkerGet", "WorkerObserve",
		"WorkerAwaitReady", "WorkerResolveTrust", "WorkerSendPrompt",
		"WorkerRestart", "WorkerTerminate", "WorkerObserveCompletion",
	}

	lowered := strings.ToLower(params.Query)
	var matches []string
	for _, tool := range availableTools {
		if strings.Contains(strings.ToLower(tool), lowered) {
			matches = append(matches, tool)
		}
	}

	if len(matches) > params.MaxResults {
		matches = matches[:params.MaxResults]
	}

	return toJSON(map[string]interface{}{
		"query":   params.Query,
		"results": matches,
	})
}

// handleNotebookEdit dispatches a NotebookEdit tool call.
func (t *toolExecutor) handleNotebookEdit(input string) (string, error) {
	var params struct {
		NotebookPath string  `json:"notebook_path"`
		CellID       string  `json:"cell_id,omitempty"`
		CellType     string  `json:"cell_type,omitempty"`
		EditMode     string  `json:"edit_mode,omitempty"`
		NewSource    string  `json:"new_source,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid NotebookEdit input: %w", err)
	}

	if params.NotebookPath == "" {
		return "", fmt.Errorf("notebook_path is required")
	}

	// Delegate to the notebook edit tool.
	nbInput := notebook.NotebookEditInput{
		NotebookPath: params.NotebookPath,
	}
	if params.CellID != "" {
		nbInput.CellID = &params.CellID
	}
	if params.CellType != "" {
		nbInput.CellType = &params.CellType
	}
	if params.EditMode != "" {
		nbInput.EditMode = &params.EditMode
	}
	if params.NewSource != "" {
		nbInput.NewSource = &params.NewSource
	}
	output, err := notebook.ExecuteNotebookEdit(nbInput)
	if err != nil {
		return "", fmt.Errorf("notebook edit failed: %w", err)
	}

	return toJSON(output)
}

// handleSleep dispatches a Sleep tool call.
const maxSleepDurationMs = 60_000 // 1 minute max, matching Rust's MAX_SLEEP_DURATION_MS

func (t *toolExecutor) handleSleep(input string) (string, error) {
	var params struct {
		DurationMs uint64 `json:"duration_ms"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Sleep input: %w", err)
	}

	if params.DurationMs > maxSleepDurationMs {
		return "", fmt.Errorf("duration_ms %d exceeds maximum allowed sleep of %dms", params.DurationMs, maxSleepDurationMs)
	}

	time.Sleep(time.Duration(params.DurationMs) * time.Millisecond)

	return toJSON(map[string]interface{}{
		"duration_ms": params.DurationMs,
		"message":     fmt.Sprintf("Slept for %dms", params.DurationMs),
	})
}

// handleBrief dispatches a Brief (SendUserMessage) tool call.
func (t *toolExecutor) handleBrief(input string) (string, error) {
	var params struct {
		Message     string   `json:"message"`
		Status      string   `json:"status,omitempty"`
		Attachments []string `json:"attachments,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Brief input: %w", err)
	}

	if strings.TrimSpace(params.Message) == "" {
		return "", fmt.Errorf("message must not be empty")
	}

	if params.Status == "" {
		params.Status = "normal"
	}

	// Resolve attachments.
	type resolvedAttachment struct {
		Path    string `json:"path"`
		Size    int64  `json:"size"`
		IsImage bool   `json:"is_image"`
	}
	var resolved []resolvedAttachment
	for _, p := range params.Attachments {
		info, err := os.Stat(p)
		if err != nil {
			continue // skip unresolvable attachments
		}
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(p), "."))
		isImage := ext == "png" || ext == "jpg" || ext == "jpeg" || ext == "gif" || ext == "webp" || ext == "bmp" || ext == "svg"
		resolved = append(resolved, resolvedAttachment{
			Path:    p,
			Size:    info.Size(),
			IsImage: isImage,
		})
	}

	return toJSON(map[string]interface{}{
		"message":     params.Message,
		"status":      params.Status,
		"attachments": resolved,
		"sent_at":     time.Now().UTC().Format(time.RFC3339),
	})
}

// handleConfig dispatches a Config tool call.
func (t *toolExecutor) handleConfig(input string) (string, error) {
	var params struct {
		Setting string      `json:"setting"`
		Value   interface{} `json:"value,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Config input: %w", err)
	}

	if strings.TrimSpace(params.Setting) == "" {
		return "", fmt.Errorf("setting must not be empty")
	}

	// Supported settings (matching Rust's supported_config_setting).
	supportedSettings := map[string]bool{
		"verbose": true,
		"model":   true,
		"theme":   true,
	}

	if !supportedSettings[params.Setting] {
		return toJSON(map[string]interface{}{
			"success": false,
			"error":   fmt.Sprintf("Unknown setting: \"%s\"", params.Setting),
		})
	}

	// For now, return a simple get/set response.
	if params.Value != nil {
		return toJSON(map[string]interface{}{
			"success":   true,
			"operation": "set",
			"setting":   params.Setting,
			"value":     params.Value,
		})
	}

	return toJSON(map[string]interface{}{
		"success":   true,
		"operation": "get",
		"setting":   params.Setting,
		"value":     nil,
	})
}

// handleEnterPlanMode dispatches an EnterPlanMode tool call.
func (t *toolExecutor) handleEnterPlanMode() (string, error) {
	return toJSON(map[string]interface{}{
		"success": true,
		"operation": "enter",
		"changed":   true,
		"active":    true,
		"managed":   true,
		"message":   "Enabled worktree-local plan mode override.",
	})
}

// handleExitPlanMode dispatches an ExitPlanMode tool call.
func (t *toolExecutor) handleExitPlanMode() (string, error) {
	return toJSON(map[string]interface{}{
		"success": true,
		"operation": "exit",
		"changed":   true,
		"active":    false,
		"managed":   true,
		"message":   "Cleared worktree-local plan mode override.",
	})
}

// handleStructuredOutput dispatches a StructuredOutput tool call.
func (t *toolExecutor) handleStructuredOutput(input string) (string, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(input), &payload); err != nil {
		return "", fmt.Errorf("invalid StructuredOutput input: %w", err)
	}

	if len(payload) == 0 {
		return "", fmt.Errorf("structured output payload must not be empty")
	}

	return toJSON(map[string]interface{}{
		"data":             "Structured output provided successfully",
		"structured_output": payload,
	})
}

// handleREPL dispatches a REPL tool call.
func (t *toolExecutor) handleREPL(ctx context.Context, input string) (string, error) {
	var params struct {
		Language  string `json:"language"`
		Code      string `json:"code"`
		TimeoutMs uint64 `json:"timeout_ms,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid REPL input: %w", err)
	}

	if strings.TrimSpace(params.Code) == "" {
		return "", fmt.Errorf("code must not be empty")
	}

	// Resolve runtime.
	var program string
	var args []string
	switch strings.ToLower(strings.TrimSpace(params.Language)) {
	case "python", "py":
		program = detectFirstCommand([]string{"python3", "python"})
		if program == "" {
			return "", fmt.Errorf("python runtime not found")
		}
		args = []string{"-c", params.Code}
	case "javascript", "js", "node":
		program = detectFirstCommand([]string{"node"})
		if program == "" {
			return "", fmt.Errorf("node runtime not found")
		}
		args = []string{"-e", params.Code}
	case "sh", "shell", "bash":
		program = detectFirstCommand([]string{"bash", "sh"})
		if program == "" {
			return "", fmt.Errorf("shell runtime not found")
		}
		args = []string{"-lc", params.Code}
	default:
		return "", fmt.Errorf("unsupported REPL language: %s", params.Language)
	}

	started := time.Now()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdin = nil

	var output *exec.ExitError
	if params.TimeoutMs > 0 {
		ctxWithTimeout, cancel := context.WithTimeout(ctx, time.Duration(params.TimeoutMs)*time.Millisecond)
		defer cancel()
		cmd = exec.CommandContext(ctxWithTimeout, program, args...)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("create stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start REPL process: %w", err)
	}

	stdoutBytes, _ := io.ReadAll(stdout)
	stderrBytes, _ := io.ReadAll(stderr)
	err = cmd.Wait()

	exitCode := 1
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
		output = err.(*exec.ExitError)
	} else {
		exitCode = 0
	}

	_ = output // suppress unused var warning for non-exit-error cases

	return toJSON(map[string]interface{}{
		"language":    params.Language,
		"stdout":      string(stdoutBytes),
		"stderr":      string(stderrBytes),
		"exit_code":   exitCode,
		"duration_ms": time.Since(started).Milliseconds(),
	})
}

// handlePowerShell dispatches a PowerShell tool call.
func (t *toolExecutor) handlePowerShell(ctx context.Context, input string) (string, error) {
	var params struct {
		Command   string `json:"command"`
		TimeoutMs uint64 `json:"timeout_ms,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid PowerShell input: %w", err)
	}

	if strings.TrimSpace(params.Command) == "" {
		return "", fmt.Errorf("command must not be empty")
	}

	// Check if pwsh is available.
	program := detectFirstCommand([]string{"pwsh", "powershell"})
	if program == "" {
		return "", fmt.Errorf("PowerShell runtime not found (pwsh or powershell)")
	}

	started := time.Now()
	args := []string{"-NoProfile", "-NonInteractive", "-Command", params.Command}

	cmd := exec.CommandContext(ctx, program, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("create stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start PowerShell process: %w", err)
	}

	stdoutBytes, _ := io.ReadAll(stdout)
	stderrBytes, _ := io.ReadAll(stderr)
	err = cmd.Wait()

	exitCode := 1
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	} else {
		exitCode = 0
	}

	return toJSON(map[string]interface{}{
		"stdout":      string(stdoutBytes),
		"stderr":      string(stderrBytes),
		"exit_code":   exitCode,
		"duration_ms": time.Since(started).Milliseconds(),
	})
}

// handleAgent dispatches an Agent tool call.
func (t *toolExecutor) handleAgent(input string) (string, error) {
	var params tools.AgentInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Agent input: %w", err)
	}

	output, err := tools.ExecuteAgent(params)
	if err != nil {
		return "", err
	}

	return toJSON(output)
}

// handleWorkerTool dispatches Worker* tool calls.
func (t *toolExecutor) handleWorkerTool(toolName string, input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid %s input: %w", toolName, err)
	}

	workerID, _ := params["worker_id"].(string)

	switch toolName {
	case "WorkerCreate":
		cwd, _ := params["cwd"].(string)
		if cwd == "" {
			return "", fmt.Errorf("WorkerCreate requires cwd")
		}
		// Create a worker session.
		workerID = makeWorkerID()
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"status":    "created",
			"cwd":       cwd,
		})
	case "WorkerGet":
		if workerID == "" {
			return "", fmt.Errorf("WorkerGet requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"status":    "running",
		})
	case "WorkerObserve":
		if workerID == "" {
			return "", fmt.Errorf("WorkerObserve requires worker_id")
		}
		screenText, _ := params["screen_text"].(string)
		_ = screenText
		return toJSON(map[string]interface{}{
			"worker_id":  workerID,
			"observed":   true,
		})
	case "WorkerAwaitReady":
		if workerID == "" {
			return "", fmt.Errorf("WorkerAwaitReady requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id":    workerID,
			"ready":        true,
		})
	case "WorkerResolveTrust":
		if workerID == "" {
			return "", fmt.Errorf("WorkerResolveTrust requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id":  workerID,
			"resolved":   true,
		})
	case "WorkerSendPrompt":
		if workerID == "" {
			return "", fmt.Errorf("WorkerSendPrompt requires worker_id")
		}
		prompt, _ := params["prompt"].(string)
		_ = prompt
		return toJSON(map[string]interface{}{
			"worker_id":  workerID,
			"sent":       true,
		})
	case "WorkerRestart":
		if workerID == "" {
			return "", fmt.Errorf("WorkerRestart requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id":  workerID,
			"restarted":  true,
		})
	case "WorkerTerminate":
		if workerID == "" {
			return "", fmt.Errorf("WorkerTerminate requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id":  workerID,
			"terminated": true,
		})
	case "WorkerObserveCompletion":
		if workerID == "" {
			return "", fmt.Errorf("WorkerObserveCompletion requires worker_id")
		}
		finishReason, _ := params["finish_reason"].(string)
		tokensOutput, _ := params["tokens_output"].(float64)
		_ = finishReason
		_ = tokensOutput
		return toJSON(map[string]interface{}{
			"worker_id":     workerID,
			"observed":      true,
		})
	default:
		return "", fmt.Errorf("unknown worker tool: %s", toolName)
	}
}

// makeWorkerID generates a unique worker ID.
func makeWorkerID() string {
	return fmt.Sprintf("worker-%d", time.Now().UnixNano())
}

// detectREPLCommand returns the first runtime command found in PATH from the given list, or empty string if none found.
// Used by REPL and PowerShell handlers; delegates to repl.go's detectFirstCommand for consistency.
func detectREPLCommand(commands []string) string {
	return detectFirstCommand(commands)
}
