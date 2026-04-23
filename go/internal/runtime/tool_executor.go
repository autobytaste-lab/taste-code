package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/lsp"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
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
	default:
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
