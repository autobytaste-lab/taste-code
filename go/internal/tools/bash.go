// BashCommandInput/BashCommandOutput executes shell commands via os/exec with configurable timeout, idleTimeoutMs, background mode, sandbox flags (namespaceRestrictions, isolateNetwork), and filesystem isolation modes.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// BashCommandInput is the input schema for bash execution.
type BashCommandInput struct {
	Command                   string   `json:"command"`
	Stdin                     *string  `json:"stdin,omitempty"`
	Input                     *string  `json:"input,omitempty"`
	Timeout                   *uint64  `json:"timeout,omitempty"`
	IdleTimeoutMs             *uint64  `json:"idleTimeoutMs,omitempty"`
	Description               *string  `json:"description,omitempty"`
	RunInBackground           *bool    `json:"run_in_background,omitempty"`
	DangerouslyDisableSandbox *bool    `json:"dangerouslyDisableSandbox,omitempty"`
	NamespaceRestrictions     *bool    `json:"namespaceRestrictions,omitempty"`
	IsolateNetwork            *bool    `json:"isolateNetwork,omitempty"`
	FilesystemMode            string   `json:"filesystemMode,omitempty"`
	AllowedMounts             []string `json:"allowedMounts,omitempty"`
}

// BashCommandOutput is the output returned from a bash tool invocation.
type BashCommandOutput struct {
	Stdout                    string        `json:"stdout"`
	Stderr                    string        `json:"stderr"`
	RawOutputPath             *string       `json:"rawOutputPath,omitempty"`
	Interrupted               bool          `json:"interrupted"`
	IsImage                   *bool         `json:"isImage,omitempty"`
	BackgroundTaskID          *string       `json:"backgroundTaskId,omitempty"`
	BackgroundedByUser        *bool         `json:"backgroundedByUser,omitempty"`
	AssistantAutoBackgrounded *bool         `json:"assistantAutoBackgrounded,omitempty"`
	DangerouslyDisableSandbox *bool         `json:"dangerouslyDisableSandbox,omitempty"`
	ReturnCodeInterpretation  *string       `json:"returnCodeInterpretation,omitempty"`
	NoOutputExpected          *bool         `json:"noOutputExpected,omitempty"`
	StructuredContent         []interface{} `json:"structuredContent,omitempty"`
	PersistedOutputPath       *string       `json:"persistedOutputPath,omitempty"`
	PersistedOutputSize       *uint64       `json:"persistedOutputSize,omitempty"`
}

// maxOutputBytes is the maximum output bytes before truncation (16 KiB, matching upstream Rust).
const maxOutputBytes = 16_384

// truncateOutput limits output to a reasonable size (16 KiB), appending a marker when trimmed.
func truncateOutput(s string) string {
	if len(s) <= maxOutputBytes {
		return s
	}
	// Find the last valid UTF-8 boundary at or before maxOutputBytes
	end := maxOutputBytes
	for end > 0 && !isCharBoundary(s, end) {
		end--
	}
	truncated := s[:end]
	return truncated + "\n\n[output truncated — exceeded 16384 bytes]"
}

// isCharBoundary returns true if the byte offset is a valid UTF-8 character boundary.
func isCharBoundary(s string, i int) bool {
	if i == 0 || i >= len(s) {
		return true
	}
	return (s[i] & 0xc0) != 0x80
}

// ExecuteBash runs a shell command with optional timeout and idle detection.
func ExecuteBash(ctx context.Context, input BashCommandInput) (BashCommandOutput, error) {
	cwd, _ := os.Getwd()
	sandboxStatus := resolveSandboxForInput(&input, cwd)

	if input.RunInBackground != nil && *input.RunInBackground {
		return executeBackground(input, sandboxStatus, cwd)
	}
	return executeForeground(ctx, input, sandboxStatus, cwd)
}

// resolveSandboxForInput computes the sandbox status for a bash input.
func resolveSandboxForInput(input *BashCommandInput, cwd string) SandboxStatus {
	enabledOverride := func() *bool {
		if input.DangerouslyDisableSandbox != nil {
			v := !*input.DangerouslyDisableSandbox
			return &v
		}
		return nil
	}()

	var fsMode *FilesystemIsolationMode
	if input.FilesystemMode != "" {
		m := FilesystemIsolationModeFromString(input.FilesystemMode)
		fsMode = &m
	}

	req := (&SandboxConfig{}).ResolveRequest(
		enabledOverride,
		input.NamespaceRestrictions,
		input.IsolateNetwork,
		fsMode,
		input.AllowedMounts,
	)
	return ResolveSandboxStatusForRequest(&req, cwd)
}

// executeBackground runs a command in the background and returns immediately.
func executeBackground(input BashCommandInput, sandboxStatus SandboxStatus, cwd string) (BashCommandOutput, error) {
	cmd := buildCmdForExecution(context.Background(), input.Command, cwd, &sandboxStatus)
	attachCommandStdin(cmd, input.stdinText())

	// Redirect output to temp files so the caller can inspect them later.
	outPath := fmt.Sprintf("/tmp/bg_task_%d.stdout", os.Getpid())
	errPath := fmt.Sprintf("/tmp/bg_task_%d.stderr", os.Getpid())

	outFile, err := os.Create(outPath)
	if err != nil {
		outFile = os.Stdout
	}
	errFile, err2 := os.Create(errPath)
	if err2 != nil {
		errFile = os.Stderr
	}

	cmd.Stdout = outFile
	cmd.Stderr = errFile

	bgReaperTrack(cmd)

	if err := cmd.Start(); err != nil {
		return BashCommandOutput{}, fmt.Errorf("failed to start background command: %w", err)
	}

	pid := fmt.Sprintf("%d", cmd.Process.Pid)
	autoBg := false

	// Register orphaned output files for cleanup.
	bgReaperRegisterOrphan(outPath)
	bgReaperRegisterOrphan(errPath)

	return BashCommandOutput{
		Stdout:                    "",
		Stderr:                    "",
		RawOutputPath:             &outPath,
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
func executeForeground(ctx context.Context, input BashCommandInput, sandboxStatus SandboxStatus, cwd string) (BashCommandOutput, error) {
	// When no timeouts are set, run to natural completion (simple path).
	if input.Timeout == nil && input.IdleTimeoutMs == nil {
		cmd := buildCmdForExecution(ctx, input.Command, cwd, &sandboxStatus)
		attachCommandStdin(cmd, input.stdinText())
		output, err := cmd.CombinedOutput()
		if err != nil {
			return BashCommandOutput{}, fmt.Errorf("command failed: %w", err)
		}
		split := splitStdoutStderr(output)
		stdout := truncateOutput(split.stdout)
		stderr := truncateOutput(split.stderr)

		var returnCodeInterp *string
		exitErr, isExit := (err).(*exec.ExitError)
		if isExit {
			code := exitErr.ExitCode()
			s := fmt.Sprintf("exit_code:%d", code)
			returnCodeInterp = &s
		}

		stdout, stderr, suppressedExcluded := filterBashExcludedOutput(input.Command, stdout, stderr)
		if suppressedExcluded > 0 {
			stderr = appendSuppressedExcludedNotice(stderr, suppressedExcluded)
		}
		noOutputExpected := strings.TrimSpace(stdout) == "" && strings.TrimSpace(stderr) == ""

		return BashCommandOutput{
			Stdout:                    stdout,
			Stderr:                    stderr,
			Interrupted:               false,
			ReturnCodeInterpretation:  returnCodeInterp,
			NoOutputExpected:          &noOutputExpected,
			DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
		}, nil
	}

	deadline := time.Duration(0)
	deadlineReason := "timeout"
	if input.Timeout != nil && *input.Timeout > 0 {
		deadline = time.Duration(*input.Timeout) * time.Millisecond
	}
	if input.IdleTimeoutMs != nil && *input.IdleTimeoutMs > 0 {
		idleDeadline := time.Duration(*input.IdleTimeoutMs) * time.Millisecond
		if deadline == 0 || idleDeadline < deadline {
			deadline = idleDeadline
			deadlineReason = "idle_timeout"
		}
	}

	runCtx := ctx
	cancel := func() {}
	if deadline > 0 {
		runCtx, cancel = context.WithTimeout(ctx, deadline)
	}
	defer cancel()

	cmd := buildCmdForExecution(runCtx, input.Command, cwd, &sandboxStatus)
	attachCommandStdin(cmd, input.stdinText())
	output, err := cmd.CombinedOutput()

	stdout := truncateOutput(string(output))
	stderr := ""
	interrupted := false
	var returnCodeInterp string

	if runCtx.Err() == context.DeadlineExceeded {
		interrupted = true
		returnCodeInterp = deadlineReason
		stderr = fmt.Sprintf("Command interrupted: %s", deadlineReason)
	} else if err != nil {
		if exitErr, isExit := err.(*exec.ExitError); isExit {
			returnCodeInterp = fmt.Sprintf("exit_code:%d", exitErr.ExitCode())
		} else {
			return BashCommandOutput{}, fmt.Errorf("command failed: %w", err)
		}
	}

	stdout, stderr, suppressedExcluded := filterBashExcludedOutput(input.Command, stdout, stderr)
	if suppressedExcluded > 0 {
		stderr = appendSuppressedExcludedNotice(stderr, suppressedExcluded)
	}
	noOutputExpected := strings.TrimSpace(stdout) == "" && strings.TrimSpace(stderr) == ""

	var returnCodeInterpPtr *string
	if returnCodeInterp != "" {
		returnCodeInterpPtr = &returnCodeInterp
	}

	return BashCommandOutput{
		Stdout:                    stdout,
		Stderr:                    stderr,
		Interrupted:               interrupted,
		ReturnCodeInterpretation:  returnCodeInterpPtr,
		NoOutputExpected:          &noOutputExpected,
		DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
	}, nil
}

// buildCmdForExecution builds an exec.Cmd with proper sandbox handling.
func buildCmdForExecution(ctx context.Context, command string, cwd string, status *SandboxStatus) *exec.Cmd {
	launcher := BuildLinuxSandboxCommand(command, cwd, status)
	if launcher != nil {
		cmdArgs := append([]string{}, launcher.Args...)
		cmd := exec.CommandContext(ctx, launcher.Program, cmdArgs...)
		cmd.Dir = cwd
		cmd.Env = cmd.Environ()
		for _, kv := range launcher.Env {
			cmd.Env = upsertCommandEnv(cmd.Env, kv.Key, kv.Value)
		}
		hardenToolCommand(cmd)
		return cmd
	}

	// Plain shell execution — use -c (not -lc) to avoid sourcing login profiles.
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = cwd
	if path := os.Getenv("PATH"); path != "" {
		cmd.Env = append(cmd.Environ(), "PATH="+path)
	}
	if status.FilesystemActive {
		sandboxDir := ProjectSandboxDir(cwd)
		os.MkdirAll(sandboxDir, 0755)
		os.MkdirAll(filepath.Join(sandboxDir, "sandbox-home"), 0755)
		os.MkdirAll(filepath.Join(sandboxDir, "sandbox-tmp"), 0755)
		cmd.Env = append(cmd.Environ(),
			"HOME="+filepath.Join(sandboxDir, "sandbox-home"),
			"TMPDIR="+filepath.Join(sandboxDir, "sandbox-tmp"))
	}

	hardenToolCommand(cmd)
	return cmd
}

func hardenToolCommand(cmd *exec.Cmd) {
	isolateCommandTerminal(cmd)
	env := cmd.Environ()
	env = upsertCommandEnv(env, "GIT_TERMINAL_PROMPT", "0")
	env = upsertCommandEnv(env, "GCM_INTERACTIVE", "never")
	env = upsertCommandEnv(env, "GIT_ASKPASS", "")
	env = upsertCommandEnv(env, "SSH_ASKPASS", "")
	cmd.Env = env
}

func upsertCommandEnv(env []string, key, value string) []string {
	prefix := key + "="
	entry := prefix + value
	for i, existing := range env {
		if strings.HasPrefix(existing, prefix) {
			env[i] = entry
			return env
		}
	}
	return append(env, entry)
}

func (input BashCommandInput) stdinText() string {
	if input.Stdin != nil {
		return *input.Stdin
	}
	if input.Input != nil {
		return *input.Input
	}
	return ""
}

func attachCommandStdin(cmd *exec.Cmd, stdin string) {
	if stdin == "" {
		cmd.Stdin = nil
		return
	}
	cmd.Stdin = strings.NewReader(stdin)
}

var bashOutputExcludedPathFragments = []string{
	"/.git/",
	"./.git/",
}

func appendSuppressedExcludedNotice(stderr string, count int) string {
	if strings.TrimSpace(stderr) != "" && !strings.HasSuffix(stderr, "\n") {
		stderr += "\n"
	}
	return stderr + fmt.Sprintf("[tastecode] suppressed %d excluded-path output lines", count)
}

func filterBashExcludedOutput(command, stdout, stderr string) (string, string, int) {
	if !shouldFilterExcludedOutput(command) {
		return stdout, stderr, 0
	}
	filteredStdout, suppressedStdout := filterExcludedPathLines(stdout)
	filteredStderr, suppressedStderr := filterExcludedPathLines(stderr)
	return filteredStdout, filteredStderr, suppressedStdout + suppressedStderr
}

func shouldFilterExcludedOutput(command string) bool {
	lower := strings.ToLower(command)
	if strings.Contains(lower, ".git") {
		return false
	}
	for _, field := range strings.Fields(lower) {
		trimmed := strings.Trim(field, "'\"`();|&")
		if trimmed == "find" || strings.HasSuffix(trimmed, "/find") {
			return true
		}
	}
	return false
}

func filterExcludedPathLines(output string) (string, int) {
	if strings.TrimSpace(output) == "" {
		return output, 0
	}
	parts := strings.SplitAfter(output, "\n")
	filtered := make([]string, 0, len(parts))
	suppressed := 0
	for _, part := range parts {
		line := strings.TrimSuffix(part, "\n")
		if isExcludedPathOutputLine(line) {
			suppressed++
			continue
		}
		filtered = append(filtered, part)
	}
	return strings.Join(filtered, ""), suppressed
}

func isExcludedPathOutputLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == ".git" || trimmed == "./.git" || strings.HasPrefix(trimmed, ".git/") {
		return true
	}
	for _, fragment := range bashOutputExcludedPathFragments {
		if strings.Contains(trimmed, fragment) {
			return true
		}
	}
	return false
}

// splitStdoutStderr splits combined output into stdout and stderr portions.
// For the simple path where we use CombinedOutput, all goes to stdout.
type stdoutStderrSplit struct {
	stdout string
	stderr string
}

func splitStdoutStderr(output []byte) stdoutStderrSplit {
	return stdoutStderrSplit{stdout: string(output)}
}

// --- Background reaper for zombie process cleanup ---

type bgChildInfo struct {
	cmd   *exec.Cmd
	child *os.Process
}

var (
	bgReaperMu      sync.Mutex
	bgTracked       = make(map[int64]*bgChildInfo)
	bgOrphanedFiles = make(map[string]time.Time)
	bgReaperStarted = false
)

// bgReaperTrack adds a child process to the background reaper.
func bgReaperTrack(cmd *exec.Cmd) {
	go func() {
		eventually := time.After(24 * time.Hour) // safety timeout
		select {
		case <-eventually:
			cmd.Process.Kill()
		case <-time.After(time.Second):
			// Give it a moment to actually start, then track the PID.
			pid := cmd.Process.Pid
			bgReaperMu.Lock()
			if _, exists := bgTracked[int64(pid)]; !exists {
				bgTracked[int64(pid)] = &bgChildInfo{cmd: cmd, child: cmd.Process}
			}
			bgReaperMu.Unlock()
		}
	}()
}

// bgReaperRegisterOrphan registers a temp file for eventual cleanup.
func bgReaperRegisterOrphan(path string) {
	bgReaperMu.Lock()
	bgOrphanedFiles[path] = time.Now()
	bgReaperMu.Unlock()

	if !bgReaperStarted {
		bgReaperStarted = true
		go startBgReaper()
	}
}

// startBgReaper starts a background goroutine that periodically reaps zombie processes and cleans up orphaned files.
func startBgReaper() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		bgReaperMu.Lock()

		// Reap finished children.
		for pid, info := range bgTracked {
			err := info.child.Signal(os.Kill) // harmless if already dead
			if err == nil {
				info.child.Wait() // reap it
			}
			delete(bgTracked, pid)
		}

		// Clean up orphaned output files older than 1 hour.
		now := time.Now()
		for path, createdAt := range bgOrphanedFiles {
			if now.Sub(createdAt) > time.Hour {
				os.Remove(path)
				delete(bgOrphanedFiles, path)
			}
		}

		bgReaperMu.Unlock()
	}
}

// Helper functions
func boolPtr(b bool) *bool       { return &b }
func stringPtr(s string) *string { return &s }
func intPtr(i int) *int          { return &i }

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
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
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
	// LLM tool calls may include tiny timeout values from provider-side schemas.
	// The interactive runtime owns cancellation, so this wrapper should run
	// until completion or until its parent context is explicitly cancelled.
	cmdInput.Timeout = nil
	cmdInput.IdleTimeoutMs = nil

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
	Cwd     string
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
	Cwd     string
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
