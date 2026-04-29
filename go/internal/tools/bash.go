package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/gobwas/glob"
)

// BashCommandInput is the input schema for bash execution.
type BashCommandInput struct {
	Command                 string            `json:"command"`
	Timeout                 *uint64           `json:"timeout,omitempty"`
	IdleTimeoutMs           *uint64           `json:"idleTimeoutMs,omitempty"`
	RunInBackground         *bool             `json:"run_in_background,omitempty"`
	DangerouslyDisableSandbox *bool          `json:"dangerously_disable_sandbox,omitempty"`
	NamespaceRestrictions   *bool             `json:"namespaceRestrictions,omitempty"`
	IsolateNetwork          *bool             `json:"isolateNetwork,omitempty"`
	FilesystemMode          string            `json:"filesystemMode,omitempty"`
	AllowedMounts           []string          `json:"allowedMounts,omitempty"`
}

// BashCommandOutput is the output returned from a bash tool invocation.
type BashCommandOutput struct {
	Stdout                    string         `json:"stdout"`
	Stderr                    string         `json:"stderr"`
	RawOutputPath             *string        `json:"raw_output_path,omitempty"`
	Interrupted               bool           `json:"interrupted"`
	IsImage                   *bool          `json:"is_image,omitempty"`
	BackgroundTaskID          *string        `json:"background_task_id,omitempty"`
	BackgroundedByUser        *bool          `json:"backgrounded_by_user,omitempty"`
	AssistantAutoBackgrounded *bool          `json:"assistant_auto_backgrounded,omitempty"`
	DangerouslyDisableSandbox *bool          `json:"dangerously_disable_sandbox,omitempty"`
	ReturnCodeInterpretation  *string        `json:"return_code_interpretation,omitempty"`
	NoOutputExpected          *bool          `json:"no_output_expected,omitempty"`
	StructuredContent         []interface{}  `json:"structured_content,omitempty"`
	PersistedOutputPath       *string        `json:"persisted_output_path,omitempty"`
	PersistedOutputSize       *uint64        `json:"persisted_output_size,omitempty"`
}

// truncateOutput limits output to a reasonable size (10 MB).
const maxOutputSize = 10 * 1024 * 1024

func truncateOutput(s string) string {
	if len(s) > maxOutputSize {
		return s[:maxOutputSize] + "\n... [truncated]"
	}
	return s
}

// ExecuteBash runs a shell command with optional timeout and idle detection.
func ExecuteBash(ctx context.Context, input BashCommandInput) (BashCommandOutput, error) {
	if input.RunInBackground != nil && *input.RunInBackground {
		return executeBackground(input)
	}
	return executeForeground(ctx, input)
}

// executeBackground runs a command in the background and returns immediately.
func executeBackground(input BashCommandInput) (BashCommandOutput, error) {
	cmd := exec.CommandContext(context.Background(), "bash", "-c", input.Command)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = nil

	if err := cmd.Start(); err != nil {
		return BashCommandOutput{}, fmt.Errorf("failed to start background command: %w", err)
	}

	pid := fmt.Sprintf("%d", cmd.Process.Pid)
	autoBg := false

	return BashCommandOutput{
		Stdout:                    "",
		Stderr:                    "",
		RawOutputPath:             nil,
		Interrupted:               false,
		IsImage:                   nil,
		BackgroundTaskID:          &pid,
		BackgroundedByUser:        boolPtr(false),
		AssistantAutoBackgrounded: &autoBg,
		DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
		ReturnCodeInterpretation:  nil,
		NoOutputExpected:          boolPtr(true),
	}, nil
}

// executeForeground runs a command with optional timeout and idle detection.
func executeForeground(ctx context.Context, input BashCommandInput) (BashCommandOutput, error) {
	cmd := exec.CommandContext(ctx, "bash", "-c", input.Command)

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	cmd.Stdin = nil

	startTime := time.Now()
	idleTimeoutMs := uint64(30000) // default 30 seconds
	if input.IdleTimeoutMs != nil {
		idleTimeoutMs = *input.IdleTimeoutMs
	}

	err := cmd.Start()
	if err != nil {
		return BashCommandOutput{}, fmt.Errorf("failed to start command: %w", err)
	}

	// Handle timeout/idle detection via goroutine
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	var finalErr error
	idleStart := time.Now()
	hardTimeout := time.Duration(0)
	if input.Timeout != nil {
		hardTimeout = time.Duration(*input.Timeout) * time.Millisecond
	}

	for {
		select {
		case <-ctx.Done():
			cmd.Process.Kill()
			return BashCommandOutput{
				Stdout:                    truncateOutput(stdoutBuf.String()),
				Stderr:                    truncateOutput(stderrBuf.String()),
				Interrupted:               true,
				ReturnCodeInterpretation:  stringPtr("cancelled"),
				DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
			}, nil

		case err := <-done:
			finalErr = err
			goto doneWaiting

		default:
			if hardTimeout > 0 && time.Since(startTime) >= hardTimeout {
				cmd.Process.Kill()
				return BashCommandOutput{
					Stdout:                    truncateOutput(stdoutBuf.String()),
					Stderr:                    truncateOutput(stderrBuf.String()),
					Interrupted:               true,
					ReturnCodeInterpretation:  stringPtr("timeout"),
					DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
				}, nil
			}

			idleElapsed := time.Since(idleStart).Milliseconds()
			if idleElapsed >= int64(idleTimeoutMs) {
				cmd.Process.Kill()
				return BashCommandOutput{
					Stdout:                    truncateOutput(stdoutBuf.String()),
					Stderr:                    truncateOutput(stderrBuf.String()),
					Interrupted:               true,
					ReturnCodeInterpretation:  stringPtr("idle_timeout"),
					DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
				}, nil
			}

			time.Sleep(100 * time.Millisecond)
		}
	}

doneWaiting:

	stdout := truncateOutput(stdoutBuf.String())
	stderr := truncateOutput(stderrBuf.String())

	var returnCodeInterp *string
	if finalErr != nil {
		exitErr, isExit := finalErr.(*exec.ExitError)
		if isExit {
			code := exitErr.ExitCode()
			s := fmt.Sprintf("exit_code:%d", code)
			returnCodeInterp = &s
		} else {
			returnCodeInterp = stringPtr(fmt.Sprintf("error:%v", finalErr))
		}
	}

	noOutputExpected := stdout == "" && stderr == ""

	return BashCommandOutput{
		Stdout:                    stdout,
		Stderr:                    stderr,
		Interrupted:               false,
		ReturnCodeInterpretation:  returnCodeInterp,
		NoOutputExpected:          &noOutputExpected,
		DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
	}, nil
}

// Helper functions
func boolPtr(b bool) *bool { return &b }
func stringPtr(s string) *string { return &s }
func intPtr(i int) *int { return &i }

// parseJSON unmarshals JSON from a string.
func parseJSON(s string, v interface{}) error {
	return json.Unmarshal([]byte(s), v)
}

// toJSON marshals a value to JSON string.
func toJSON(v interface{}) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// splitLines splits content into lines, handling both \n and \r\n.
func splitLines(content string) []string {
	lines := strings.Split(content, "\n")
	// Remove trailing empty element from final newline
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// parseGlobPattern parses a glob pattern string into a glob.Glob.
func parseGlobPattern(pattern string) (glob.Glob, error) {
	return glob.Compile(pattern)
}

// compileRegex compiles a regex pattern with optional multiline flag.
func compileRegex(pattern string, multiline bool) (*regexp.Regexp, error) {
	if multiline {
		pattern = "(?ms)" + pattern
	} else {
		pattern = "(?m)" + pattern
	}
	return regexp.Compile(pattern)
}

// BashExecutor implements the ToolExecutor interface for bash commands.
type BashExecutor struct {
	Cwd string
}

// Execute handles "bash" tool invocations.
func (e *BashExecutor) Execute(ctx context.Context, input string) (string, error) {
	var cmdInput BashCommandInput
	if err := parseJSON(input, &cmdInput); err != nil {
		return "", fmt.Errorf("invalid bash input: %w", err)
	}

	if e.Cwd != "" {
		cmdInput.Command = "cd " + e.Cwd + " && " + cmdInput.Command
	}

	output, err := ExecuteBash(ctx, cmdInput)
	if err != nil {
		return "", fmt.Errorf("bash execution failed: %w", err)
	}

	result := formatBashOutput(output)
	return result, nil
}

// formatBashOutput formats the bash output as a human-readable string.
func formatBashOutput(output BashCommandOutput) string {
	var buf strings.Builder

	if output.Stdout != "" {
		buf.WriteString(output.Stdout)
		if !strings.HasSuffix(output.Stdout, "\n") {
			buf.WriteString("\n")
		}
	}

	if output.Stderr != "" {
		if buf.Len() > 0 && !strings.HasSuffix(buf.String(), "\n\n") {
			buf.WriteString("--- stderr ---\n")
		} else if buf.Len() == 0 {
			buf.WriteString("--- stderr ---\n")
		}
		buf.WriteString(output.Stderr)
		if !strings.HasSuffix(output.Stderr, "\n") {
			buf.WriteString("\n")
		}
	}

	if output.ReturnCodeInterpretation != nil {
		buf.WriteString(fmt.Sprintf("Return code interpretation: %s\n", *output.ReturnCodeInterpretation))
	}

	if output.BackgroundTaskID != nil {
		buf.WriteString(fmt.Sprintf("Background task ID: %s\n", *output.BackgroundTaskID))
	}

	return buf.String()
}

// FileExecutor implements the ToolExecutor interface for file operations.
type FileExecutor struct {
	Cwd string
	fileOps *FileOps
}

// Execute handles "read_file", "write_file", and "edit_file" tool invocations.
func (e *FileExecutor) Execute(ctx context.Context, input string) (string, error) {
	if e.fileOps == nil {
		baseDir := "."
		if e.Cwd != "" {
			baseDir = e.Cwd
		}
		e.fileOps = NewFileOps(baseDir)
	}

	var params map[string]interface{}
	if err := parseJSON(input, &params); err != nil {
		return "", fmt.Errorf("invalid file input: %w", err)
	}

	path, _ := params["path"].(string)
	if path == "" {
		return "", fmt.Errorf("missing required field: path")
	}

	switch params["type"] {
	case "read_file", "":
		offset := 0
		limit := 0
		if o, ok := params["offset"].(float64); ok {
			offset = int(o)
		}
		if l, ok := params["limit"].(float64); ok {
			v := int(l)
			limit = v
		}

		output, err := e.fileOps.ReadFile(path, &offset, &limit)
		if err != nil {
			return "", fmt.Errorf("read_file: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	case "write_file":
		content, _ := params["content"].(string)
		output, err := e.fileOps.WriteFile(path, content)
		if err != nil {
			return "", fmt.Errorf("write_file: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	case "edit_file":
		oldString, _ := params["old_string"].(string)
		newString, _ := params["new_string"].(string)
		replaceAll := false
		if r, ok := params["replace_all"].(bool); ok {
			replaceAll = r
		}
		output, err := e.fileOps.EditFile(path, oldString, newString, replaceAll)
		if err != nil {
			return "", fmt.Errorf("edit_file: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	default:
		return "", fmt.Errorf("unknown file operation type")
	}
}

// SearchExecutor implements the ToolExecutor interface for search operations.
type SearchExecutor struct {
	Cwd string
	fileOps *FileOps
}

// Execute handles "glob_search" and "grep_search" tool invocations.
func (e *SearchExecutor) Execute(ctx context.Context, input string) (string, error) {
	if e.fileOps == nil {
		baseDir := "."
		if e.Cwd != "" {
			baseDir = e.Cwd
		}
		e.fileOps = NewFileOps(baseDir)
	}

	var params map[string]interface{}
	if err := parseJSON(input, &params); err != nil {
		return "", fmt.Errorf("invalid search input: %w", err)
	}

	switch params["type"] {
	case "glob_search", "":
		pattern, _ := params["pattern"].(string)
		if pattern == "" {
			return "", fmt.Errorf("missing required field: pattern")
		}
		var path *string
		if p, ok := params["path"].(string); ok && p != "" {
			path = &p
		}
		output, err := e.fileOps.GlobFiles(pattern, path)
		if err != nil {
			return "", fmt.Errorf("glob_search: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	case "grep_search":
		pattern, _ := params["pattern"].(string)
		if pattern == "" {
			return "", fmt.Errorf("missing required field: pattern")
		}

		var grepInput GrepSearchInput
		grepInput.Pattern = pattern
		if p, ok := params["path"].(string); ok && p != "" {
			grepInput.Path = &p
		}
		if g, ok := params["glob"].(string); ok && g != "" {
			grepInput.Glob = &g
		}
		if o, ok := params["output_mode"].(string); ok {
			grepInput.OutputMode = &o
		}
		if b, ok := params["before"].(float64); ok {
			v := uint(b)
			grepInput.Before = &v
		}
		if a, ok := params["after"].(float64); ok {
			v := uint(a)
			grepInput.After = &v
		}
		if c, ok := params["context"].(float64); ok {
			v := uint(c)
			grepInput.ContextShort = &v
		}
		if n, ok := params["line_numbers"].(bool); ok {
			grepInput.LineNumbers = &n
		}
		if ci, ok := params["case_insensitive"].(bool); ok {
			grepInput.CaseInsensitive = &ci
		}
		if t, ok := params["type"].(string); ok && t != "" {
			grepInput.FileType = &t
		}
		if h, ok := params["head_limit"].(float64); ok {
			v := uint(h)
			grepInput.HeadLimit = &v
		}
		if off, ok := params["offset"].(float64); ok {
			v := uint(off)
			grepInput.Offset = &v
		}

		output, err := e.fileOps.GrepSearch(&grepInput)
		if err != nil {
			return "", fmt.Errorf("grep_search: %w", err)
		}
		result, _ := toJSON(output)
		return result, nil

	default:
		return "", fmt.Errorf("unknown search operation type")
	}
}
