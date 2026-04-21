package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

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
	default:
		return "", fmt.Errorf("unknown tool: %s", toolName)
	}
}

func (t *toolExecutor) handleReadFile(input string) (string, error) {
	path := strings.TrimSpace(input)
	if path == "" {
		return "", fmt.Errorf("read_file requires a file path")
	}
	content, err := t.fileOps.ReadFile(path)
	if err != nil {
		return "", err
	}
	return content, nil
}

func (t *toolExecutor) handleWriteFile(input string) (string, error) {
	parts := strings.SplitN(input, "\n", 2)
	if len(parts) < 2 {
		return "", fmt.Errorf("write_file requires path and content")
	}
	path := strings.TrimSpace(parts[0])
	content := parts[1]
	if err := t.fileOps.WriteFile(path, content); err != nil {
		return "", err
	}
	return fmt.Sprintf("Wrote %d bytes to %s", len(content), path), nil
}

func (t *toolExecutor) handleEditFile(input string) (string, error) {
	parts := strings.SplitN(input, "\n", 3)
	if len(parts) < 3 {
		return "", fmt.Errorf("edit_file requires path, old_string, and new_string")
	}
	path := strings.TrimSpace(parts[0])
	oldStr := parts[1]
	newStr := parts[2]
	if err := t.fileOps.EditFile(path, oldStr, newStr); err != nil {
		return "", err
	}
	return "File edited successfully", nil
}

func (t *toolExecutor) handleGlobSearch(input string) (string, error) {
	pattern := strings.TrimSpace(input)
	if pattern == "" {
		return "", fmt.Errorf("glob_search requires a glob pattern")
	}
	matches, err := t.fileOps.GlobFiles(pattern)
	if err != nil {
		return "", err
	}
	if len(matches) == 0 {
		return "No matches found", nil
	}
	var sb strings.Builder
	for _, m := range matches {
		sb.WriteString(m + "\n")
	}
	return sb.String(), nil
}

func (t *toolExecutor) handleGrepSearch(ctx context.Context, input string) (string, error) {
	parts := strings.SplitN(input, "\n", 3)
	if len(parts) < 2 {
		return "", fmt.Errorf("grep_search requires pattern and glob")
	}
	pattern := strings.TrimSpace(parts[0])
	globPattern := strings.TrimSpace(parts[1])
	beforeCtx := 0
	afterCtx := 0
	if len(parts) >= 3 {
		fmt.Sscanf(parts[2], "%d,%d", &beforeCtx, &afterCtx)
	}
	results, err := t.fileOps.GrepSearch(pattern, globPattern, beforeCtx, afterCtx)
	if err != nil {
		return "", err
	}
	if len(results) == 0 {
		return "No matches found", nil
	}
	var sb strings.Builder
	for _, r := range results {
		sb.WriteString(r + "\n")
	}
	return sb.String(), nil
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
