// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// BashCommandInput/BashCommandOutput executes shell commands via os/exec with background mode, sandbox flags (namespaceRestrictions, isolateNetwork), and filesystem isolation modes.
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BashCommandInput is the input schema for bash execution.
type BashCommandInput struct {
	Command string  `json:"command"`
	Stdin   *string `json:"stdin,omitempty"`
	Input   *string `json:"input,omitempty"`
	// Interactive asks the chat/user interface for stdin before starting the
	// command when stdin/input was not already supplied. This keeps shell
	// execution deterministic while allowing commands that prompt for a password,
	// token, or other one-line secret to receive user-provided input.
	Interactive       *bool   `json:"interactive,omitempty"`
	InteractivePrompt *string `json:"interactivePrompt,omitempty"`
	// Timeout and IdleTimeoutMs are accepted for compatibility with older
	// provider/tool schemas, but foreground execution intentionally ignores
	// them. The caller's context is the only automatic cancellation mechanism.
	Timeout                   *uint64  `json:"timeout,omitempty"`
	IdleTimeoutMs             *uint64  `json:"idleTimeoutMs,omitempty"`
	Description               *string  `json:"description,omitempty"`
	RunInBackground           *bool    `json:"run_in_background,omitempty"`
	DangerouslyDisableSandbox *bool    `json:"dangerouslyDisableSandbox,omitempty"`
	NamespaceRestrictions     *bool    `json:"namespaceRestrictions,omitempty"`
	IsolateNetwork            *bool    `json:"isolateNetwork,omitempty"`
	FilesystemMode            string   `json:"filesystemMode,omitempty"`
	AllowedMounts             []string `json:"allowedMounts,omitempty"`
	AutoInstallMissingTools   *bool    `json:"autoInstallMissingTools,omitempty"`
}

// BashCommandOutput is the output returned from a bash tool invocation.
type BashCommandOutput struct {
	Stdout                    string                 `json:"stdout"`
	Stderr                    string                 `json:"stderr"`
	RawOutputPath             *string                `json:"rawOutputPath,omitempty"`
	Interrupted               bool                   `json:"interrupted"`
	IsImage                   *bool                  `json:"isImage,omitempty"`
	BackgroundTaskID          *string                `json:"backgroundTaskId,omitempty"`
	BackgroundedByUser        *bool                  `json:"backgroundedByUser,omitempty"`
	AssistantAutoBackgrounded *bool                  `json:"assistantAutoBackgrounded,omitempty"`
	DangerouslyDisableSandbox *bool                  `json:"dangerouslyDisableSandbox,omitempty"`
	ReturnCodeInterpretation  *string                `json:"returnCodeInterpretation,omitempty"`
	NoOutputExpected          *bool                  `json:"noOutputExpected,omitempty"`
	StructuredContent         []interface{}          `json:"structuredContent,omitempty"`
	PersistedOutputPath       *string                `json:"persistedOutputPath,omitempty"`
	PersistedOutputSize       *uint64                `json:"persistedOutputSize,omitempty"`
	AutoInstall               *BashAutoInstallResult `json:"autoInstall,omitempty"`
	RetriedAfterAutoInstall   bool                   `json:"retriedAfterAutoInstall,omitempty"`
}

// BashAutoInstallResult records an automatic missing-tool install attempt.
type BashAutoInstallResult struct {
	MissingCommand string `json:"missingCommand"`
	Package        string `json:"package,omitempty"`
	Manager        string `json:"manager,omitempty"`
	Command        string `json:"command,omitempty"`
	Attempted      bool   `json:"attempted"`
	Succeeded      bool   `json:"succeeded"`
	Stdout         string `json:"stdout,omitempty"`
	Stderr         string `json:"stderr,omitempty"`
	Error          string `json:"error,omitempty"`
	SkippedReason  string `json:"skippedReason,omitempty"`
}

// maxOutputBytes is the maximum output bytes before truncation (16 KiB, matching upstream Rust).
const maxOutputBytes = 16_384

const (
	bashToolMaxRuntimeEnvVar  = "TASTECODE_BASH_TOOL_TIMEOUT_SECONDS"
	bashToolIdleTimeoutEnvVar = "TASTECODE_BASH_TOOL_IDLE_TIMEOUT_SECONDS"
)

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

// ExecuteBash runs a shell command until it exits or the parent context is cancelled.
func ExecuteBash(ctx context.Context, input BashCommandInput) (BashCommandOutput, error) {
	input.Timeout = nil
	input.IdleTimeoutMs = nil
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
	outFile, err := os.CreateTemp("", "tastecode-bg-*.stdout")
	if err != nil {
		return BashCommandOutput{}, fmt.Errorf("create background stdout file: %w", err)
	}
	outPath := outFile.Name()
	errFile, err := os.CreateTemp("", "tastecode-bg-*.stderr")
	if err != nil {
		_ = outFile.Close()
		_ = os.Remove(outPath)
		return BashCommandOutput{}, fmt.Errorf("create background stderr file: %w", err)
	}
	errPath := errFile.Name()

	cmd.Stdout = outFile
	cmd.Stderr = errFile

	if err := cmd.Start(); err != nil {
		_ = outFile.Close()
		_ = errFile.Close()
		_ = os.Remove(outPath)
		_ = os.Remove(errPath)
		return BashCommandOutput{}, fmt.Errorf("failed to start background command: %w", err)
	}
	_ = outFile.Close()
	_ = errFile.Close()
	bgReaperTrack(cmd)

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

// executeForeground runs a command until it exits or the parent context is cancelled.
func executeForeground(ctx context.Context, input BashCommandInput, sandboxStatus SandboxStatus, cwd string) (BashCommandOutput, error) {
	output, err := executeForegroundOnce(ctx, input, sandboxStatus, cwd)
	if err != nil || !shouldAutoInstallMissingTool(input, output) {
		return output, err
	}
	missing := DetectMissingCommandForAutoInstall(output.Stdout, output.Stderr, input.Command)
	if missing == "" {
		return output, err
	}
	install := InstallMissingCommandForBash(ctx, missing)
	output.AutoInstall = &install
	if !install.Succeeded {
		return output, err
	}
	retry, retryErr := executeForegroundOnce(ctx, input, sandboxStatus, cwd)
	retry.AutoInstall = &install
	retry.RetriedAfterAutoInstall = true
	return retry, retryErr
}

// executeForegroundOnce implements the execute foreground once operation.
func executeForegroundOnce(ctx context.Context, input BashCommandInput, sandboxStatus SandboxStatus, cwd string) (BashCommandOutput, error) {
	execCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	interruptReason := &bashInterruptReason{}
	policy := bashActivityTimeoutPolicy(input.Command)
	cmd := buildCmdForExecution(execCtx, input.Command, cwd, &sandboxStatus)
	configureCommandCancellation(cmd)
	attachCommandStdin(cmd, input.stdinText())

	// Do not capture foreground output with os/exec pipes. Shell snippets often
	// start long-lived background children (for example: `server & echo $! && curl ...`).
	// Those children inherit stdout/stderr unless the snippet redirects every
	// descriptor, and Go's Cmd.Wait waits for pipe-copy goroutines to observe EOF.
	// A background child that keeps an inherited pipe open therefore makes the
	// foreground tool call look stuck even after the shell itself has exited.
	// Temporary files avoid that EOF dependency while preserving separate stdout
	// and stderr capture for the shell's foreground work.
	stdoutFile, stderrFile, cleanup, err := createForegroundCaptureFiles()
	if err != nil {
		return BashCommandOutput{}, err
	}
	defer cleanup()
	cmd.Stdout = stdoutFile
	cmd.Stderr = stderrFile

	err = cmd.Start()
	if err == nil {
		stopMonitor := startBashActivityTimeoutMonitor(execCtx, cancel, stdoutFile.Name(), stderrFile.Name(), policy, interruptReason)
		err = cmd.Wait()
		stopMonitor()
	}
	_ = stdoutFile.Close()
	_ = stderrFile.Close()

	stdoutRaw, stdoutReadErr := readLimitedFileString(stdoutFile.Name(), maxOutputBytes+1)
	stderrRaw, stderrReadErr := readLimitedFileString(stderrFile.Name(), maxOutputBytes+1)
	if stdoutReadErr != nil {
		return BashCommandOutput{}, fmt.Errorf("read command stdout: %w", stdoutReadErr)
	}
	if stderrReadErr != nil {
		return BashCommandOutput{}, fmt.Errorf("read command stderr: %w", stderrReadErr)
	}
	stdout := truncateOutput(stdoutRaw)
	stderr := truncateOutput(stderrRaw)
	interrupted := false
	var returnCodeInterp *string

	if execCtx.Err() != nil {
		interrupted = true
		reason := interruptReason.get()
		if reason == "" {
			reason = "cancelled"
			if ctx.Err() == context.DeadlineExceeded {
				reason = "timeout"
			}
		}
		returnCodeInterp = &reason
		if strings.TrimSpace(stderr) != "" && !strings.HasSuffix(stderr, "\n") {
			stderr += "\n"
		}
		stderr += "Command interrupted: " + reason
	} else if err != nil {
		if exitErr, isExit := err.(*exec.ExitError); isExit {
			reason := fmt.Sprintf("exit_code:%d", exitErr.ExitCode())
			returnCodeInterp = &reason
		} else {
			return BashCommandOutput{}, fmt.Errorf("command failed: %w", err)
		}
	}

	stdout, stderr, suppressedExcluded := filterBashExcludedOutput(input.Command, stdout, stderr)
	if suppressedExcluded > 0 {
		stderr = appendSuppressedExcludedNotice(stderr, suppressedExcluded)
	}
	noOutputExpected := strings.TrimSpace(stdout) == "" && strings.TrimSpace(stderr) == ""

	return BashCommandOutput{
		Stdout:                    stdout,
		Stderr:                    stderr,
		Interrupted:               interrupted,
		ReturnCodeInterpretation:  returnCodeInterp,
		NoOutputExpected:          &noOutputExpected,
		DangerouslyDisableSandbox: input.DangerouslyDisableSandbox,
	}, nil
}

type bashTimeoutPolicy struct {
	IdleTimeout time.Duration
	MaxRuntime  time.Duration
}

type bashInterruptReason struct {
	mu     sync.Mutex
	reason string
}

// bashInterruptReason.set stores the first terminal reason.
func (r *bashInterruptReason) set(reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reason == "" {
		r.reason = reason
	}
}

// bashInterruptReason.get returns the stored terminal reason.
func (r *bashInterruptReason) get() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reason
}

// bashActivityTimeoutPolicy chooses timeouts by command shape, then applies
// explicit runtime overrides. Model-supplied timeout fields are ignored before
// this point, so prompt content cannot silently shorten command execution.
func bashActivityTimeoutPolicy(command string) bashTimeoutPolicy {
	lower := strings.ToLower(command)
	policy := bashTimeoutPolicy{
		IdleTimeout: 90 * time.Second,
		MaxRuntime:  20 * time.Minute,
	}

	switch {
	case bashCommandLooksLikeForegroundServer(lower):
		policy.IdleTimeout = 45 * time.Second
		policy.MaxRuntime = 10 * time.Minute
	case bashCommandLooksLikeInstallOrBuild(lower):
		policy.IdleTimeout = 5 * time.Minute
		policy.MaxRuntime = 45 * time.Minute
	case bashCommandLooksLikeSmokeOrAcceptance(lower):
		policy.IdleTimeout = 45 * time.Second
		policy.MaxRuntime = 10 * time.Minute
	case bashCommandLooksLikeTest(lower):
		policy.IdleTimeout = 2 * time.Minute
		policy.MaxRuntime = 30 * time.Minute
	}

	policy.MaxRuntime = durationOverrideSeconds(bashToolMaxRuntimeEnvVar, policy.MaxRuntime)
	policy.IdleTimeout = durationOverrideSeconds(bashToolIdleTimeoutEnvVar, policy.IdleTimeout)
	return policy
}

func bashCommandLooksLikeSmokeOrAcceptance(lower string) bool {
	return strings.Contains(lower, "smoke") ||
		strings.Contains(lower, "acceptance") ||
		strings.Contains(lower, "mcp_server_test") ||
		strings.Contains(lower, "server_test.py")
}

func bashCommandLooksLikeTest(lower string) bool {
	for _, needle := range []string{
		"go test", "pytest", "unittest", "python -m test", "python3 -m test",
		"npm test", "npm run test", "pnpm test", "yarn test", "bun test",
		"cargo test", "flutter test", "dart test", "swift test",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return strings.Contains(lower, "_test.py") || strings.Contains(lower, " test/")
}

func bashCommandLooksLikeInstallOrBuild(lower string) bool {
	for _, needle := range []string{
		"go build", "go install", "go mod download",
		"npm install", "npm ci", "pnpm install", "yarn install", "bun install",
		"pip install", "pip3 install", "uv sync", "poetry install",
		"cargo build", "cargo install", "flutter build", "dart compile",
		"brew install", "apt-get install", "apt install",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func bashCommandLooksLikeForegroundServer(lower string) bool {
	for _, needle := range []string{
		"npm run dev", "pnpm dev", "yarn dev", "vite", "next dev",
		"rails server", "python -m http.server", "python3 -m http.server",
		"uvicorn", "flask run", "tail -f", "watch ",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func durationOverrideSeconds(envName string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(envName))
	if raw == "" {
		return fallback
	}
	seconds, err := strconv.ParseFloat(raw, 64)
	if err != nil || seconds < 0 {
		return fallback
	}
	if seconds == 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

func startBashActivityTimeoutMonitor(ctx context.Context, cancel context.CancelFunc, stdoutPath string, stderrPath string, policy bashTimeoutPolicy, reason *bashInterruptReason) func() {
	if policy.IdleTimeout <= 0 && policy.MaxRuntime <= 0 {
		return func() {}
	}
	done := make(chan struct{})
	interval := bashActivityMonitorInterval(policy)
	started := time.Now()
	lastActivity := started
	lastSize := bashCaptureFileSize(stdoutPath) + bashCaptureFileSize(stderrPath)

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case now := <-ticker.C:
				if policy.MaxRuntime > 0 && now.Sub(started) >= policy.MaxRuntime {
					reason.set("timeout")
					cancel()
					return
				}
				size := bashCaptureFileSize(stdoutPath) + bashCaptureFileSize(stderrPath)
				if size != lastSize {
					lastSize = size
					lastActivity = now
				}
				if policy.IdleTimeout > 0 && now.Sub(lastActivity) >= policy.IdleTimeout {
					reason.set("idle_timeout")
					cancel()
					return
				}
			}
		}
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
		})
	}
}

func bashActivityMonitorInterval(policy bashTimeoutPolicy) time.Duration {
	interval := time.Second
	if policy.IdleTimeout > 0 && policy.IdleTimeout/4 < interval {
		interval = policy.IdleTimeout / 4
	}
	if policy.MaxRuntime > 0 && policy.MaxRuntime/4 < interval {
		interval = policy.MaxRuntime / 4
	}
	if interval < 10*time.Millisecond {
		return 10 * time.Millisecond
	}
	return interval
}

func bashCaptureFileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

type boundedOutputBuffer struct {
	buf   bytes.Buffer
	limit int
}

// boundedOutputBuffer.Write writes data for write for the boundedOutputBuffer receiver.
func (b *boundedOutputBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		return len(p), nil
	}
	if remaining := b.limit - b.buf.Len(); remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

// boundedOutputBuffer.String returns the string representation used for display and logging.
func (b *boundedOutputBuffer) String() string {
	return b.buf.String()
}

// createForegroundCaptureFiles implements the create foreground capture files operation.
func createForegroundCaptureFiles() (*os.File, *os.File, func(), error) {
	stdoutFile, err := os.CreateTemp("", "tastecode-fg-*.stdout")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create foreground stdout file: %w", err)
	}
	stderrFile, err := os.CreateTemp("", "tastecode-fg-*.stderr")
	if err != nil {
		_ = stdoutFile.Close()
		_ = os.Remove(stdoutFile.Name())
		return nil, nil, nil, fmt.Errorf("create foreground stderr file: %w", err)
	}
	cleanup := func() {
		_ = stdoutFile.Close()
		_ = stderrFile.Close()
		_ = os.Remove(stdoutFile.Name())
		_ = os.Remove(stderrFile.Name())
	}
	return stdoutFile, stderrFile, cleanup, nil
}

// readLimitedFileString implements the read limited file string operation.
func readLimitedFileString(path string, limit int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// shouldAutoInstallMissingTool implements the should auto install missing tool operation.
func shouldAutoInstallMissingTool(input BashCommandInput, output BashCommandOutput) bool {
	if input.AutoInstallMissingTools != nil && !*input.AutoInstallMissingTools {
		return false
	}
	if strings.TrimSpace(os.Getenv("TASTECODE_AUTO_INSTALL_MISSING_TOOLS")) == "0" {
		return false
	}
	if output.Interrupted || output.ReturnCodeInterpretation == nil {
		return false
	}
	return strings.TrimSpace(*output.ReturnCodeInterpretation) == "exit_code:127"
}

var (
	bashAutoInstallLookPath   = exec.LookPath
	bashAutoInstallRunCommand = runBashAutoInstallCommand
	bashAutoInstallGOOS       = func() string { return goruntime.GOOS }
)

var missingCommandPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(?:^|\s)(?:sh|bash|zsh|fish|dash|/bin/sh):\s+([^:\s]+):\s+command not found`),
	regexp.MustCompile(`(?i)(?:^|\s)(?:sh|bash|zsh|fish|dash|/bin/sh):\s+([^:\s]+):\s+not found`),
	regexp.MustCompile(`(?i)(?:^|\s)zsh:\s+command not found:\s+([^:\s]+)`),
	regexp.MustCompile(`(?i)(?:^|\s)env:\s+([^:\s]+):\s+No such file or directory`),
	regexp.MustCompile(`(?i)exec:\s+["']([^"']+)["']:\s+executable file not found`),
	regexp.MustCompile(`(?i)executable file not found.*["']([^"']+)["']`),
	regexp.MustCompile(`(?i)(?:^|\s)([^:\s]+):\s+command not found`),
	regexp.MustCompile(`(?i)(?:^|\s)([^:\s]+):\s+not found$`),
}

var missingCommandPackageAliases = map[string]string{
	"rg":         "ripgrep",
	"fd":         "fd",
	"fdfind":     "fd",
	"jq":         "jq",
	"yq":         "yq",
	"ffmpeg":     "ffmpeg",
	"yt-dlp":     "yt-dlp",
	"gh":         "gh",
	"git":        "git",
	"go":         "go",
	"gofmt":      "go",
	"node":       "node",
	"npm":        "node",
	"npx":        "node",
	"pnpm":       "pnpm",
	"yarn":       "yarn",
	"bun":        "bun",
	"deno":       "deno",
	"python":     "python",
	"python3":    "python",
	"pip":        "python",
	"pip3":       "python",
	"uv":         "uv",
	"poetry":     "poetry",
	"rustc":      "rust",
	"cargo":      "rust",
	"shellcheck": "shellcheck",
	"hadolint":   "hadolint",
	"sqlite3":    "sqlite",
	"psql":       "libpq",
	"convert":    "imagemagick",
	"magick":     "imagemagick",
	"redis-cli":  "redis",
	"mysql":      "mysql-client",
	"kubectl":    "kubectl",
	"helm":       "helm",
	"terraform":  "terraform",
	"parallel":   "parallel",
	"watchman":   "watchman",
	"pkg-config": "pkg-config",
	"cmake":      "cmake",
	"ninja":      "ninja",
	"protoc":     "protobuf",
}

var linuxPackageAliases = map[string]string{
	"fd":         "fd-find",
	"fdfind":     "fd-find",
	"go":         "golang-go",
	"gofmt":      "golang-go",
	"node":       "nodejs",
	"npm":        "npm",
	"npx":        "npm",
	"python":     "python3",
	"python3":    "python3",
	"pip":        "python3-pip",
	"pip3":       "python3-pip",
	"rustc":      "rustc",
	"cargo":      "cargo",
	"sqlite3":    "sqlite3",
	"convert":    "imagemagick",
	"magick":     "imagemagick",
	"psql":       "postgresql-client",
	"mysql":      "mysql-client",
	"pkg-config": "pkg-config",
}

type bashAutoInstallPlan struct {
	MissingCommand string
	Package        string
	Manager        string
	Program        string
	Args           []string
	SkippedReason  string
}

// DetectMissingCommandForAutoInstall extracts a missing executable name from
// shell error output. It intentionally accepts only exit-code-127 style shell
// diagnostics supplied by the caller.
func DetectMissingCommandForAutoInstall(stdout, stderr, command string) string {
	combined := strings.TrimSpace(stdout + "\n" + stderr)
	if combined == "" {
		return ""
	}
	for _, line := range strings.Split(combined, "\n") {
		line = strings.TrimSpace(line)
		for _, pattern := range missingCommandPatterns {
			match := pattern.FindStringSubmatch(line)
			if len(match) < 2 {
				continue
			}
			if cmd := sanitizeMissingCommand(match[1]); cmd != "" {
				return cmd
			}
		}
	}
	return ""
}

// sanitizeMissingCommand implements the sanitize missing command operation.
func sanitizeMissingCommand(candidate string) string {
	value := strings.TrimSpace(candidate)
	value = strings.Trim(value, "`'\"“”‘’.,;:()[]{}<>")
	if value == "" || strings.ContainsAny(value, `/\`) || strings.HasPrefix(value, "-") {
		return ""
	}
	if len(value) > 80 {
		return ""
	}
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+-]*$`).MatchString(value) {
		return ""
	}
	switch value {
	case "sh", "bash", "zsh", "fish", "dash", "cd", "source", "alias", "export":
		return ""
	}
	return value
}

// InstallMissingCommandForBash attempts to install a missing executable using a
// local package manager. The caller is responsible for deciding whether this
// automatic mutation is allowed for the current permission mode.
func InstallMissingCommandForBash(ctx context.Context, missing string) BashAutoInstallResult {
	missing = sanitizeMissingCommand(missing)
	result := BashAutoInstallResult{
		MissingCommand: missing,
		Attempted:      false,
	}
	if missing == "" {
		result.SkippedReason = "missing command name could not be parsed safely"
		return result
	}
	if _, err := bashAutoInstallLookPath(missing); err == nil {
		result.SkippedReason = "command is already available"
		return result
	}
	plan := buildBashAutoInstallPlan(missing)
	result.Package = plan.Package
	result.Manager = plan.Manager
	result.Command = shellCommandForDisplay(plan.Program, plan.Args)
	if plan.SkippedReason != "" {
		result.SkippedReason = plan.SkippedReason
		return result
	}
	result.Attempted = true
	stdout, stderr, err := bashAutoInstallRunCommand(ctx, plan.Program, plan.Args)
	result.Stdout = truncateOutput(stdout)
	result.Stderr = truncateOutput(stderr)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if _, err := bashAutoInstallLookPath(missing); err != nil {
		result.Error = fmt.Sprintf("install finished but %s is still not on PATH", missing)
		return result
	}
	result.Succeeded = true
	return result
}

// buildBashAutoInstallPlan implements the build bash auto install plan operation.
func buildBashAutoInstallPlan(missing string) bashAutoInstallPlan {
	pkg := bashPackageNameForCommand(missing, bashAutoInstallGOOS())
	plan := bashAutoInstallPlan{MissingCommand: missing, Package: pkg}
	switch bashAutoInstallGOOS() {
	case "darwin":
		brew, err := bashAutoInstallLookPath("brew")
		if err != nil {
			plan.SkippedReason = "Homebrew is not installed"
			return plan
		}
		plan.Manager = "brew"
		plan.Program = brew
		plan.Args = []string{"install", pkg}
	case "linux":
		return buildLinuxAutoInstallPlan(plan)
	default:
		plan.SkippedReason = "automatic install is not supported on this OS"
	}
	return plan
}

// buildLinuxAutoInstallPlan implements the build linux auto install plan operation.
func buildLinuxAutoInstallPlan(plan bashAutoInstallPlan) bashAutoInstallPlan {
	if program, err := bashAutoInstallLookPath("apt-get"); err == nil {
		plan.Manager = "apt-get"
		plan.Program, plan.Args = privilegedInstallCommand(program, "apt-get", "install", "-y", plan.Package)
		if plan.Program == "" {
			plan.SkippedReason = "apt-get requires root or passwordless sudo"
		}
		return plan
	}
	if program, err := bashAutoInstallLookPath("dnf"); err == nil {
		plan.Manager = "dnf"
		plan.Program, plan.Args = privilegedInstallCommand(program, "dnf", "install", "-y", plan.Package)
		if plan.Program == "" {
			plan.SkippedReason = "dnf requires root or passwordless sudo"
		}
		return plan
	}
	if program, err := bashAutoInstallLookPath("yum"); err == nil {
		plan.Manager = "yum"
		plan.Program, plan.Args = privilegedInstallCommand(program, "yum", "install", "-y", plan.Package)
		if plan.Program == "" {
			plan.SkippedReason = "yum requires root or passwordless sudo"
		}
		return plan
	}
	if program, err := bashAutoInstallLookPath("pacman"); err == nil {
		plan.Manager = "pacman"
		plan.Program, plan.Args = privilegedInstallCommand(program, "pacman", "-S", "--noconfirm", plan.Package)
		if plan.Program == "" {
			plan.SkippedReason = "pacman requires root or passwordless sudo"
		}
		return plan
	}
	plan.SkippedReason = "no supported package manager found"
	return plan
}

// privilegedInstallCommand implements the privileged install command operation.
func privilegedInstallCommand(program string, args ...string) (string, []string) {
	if os.Geteuid() == 0 {
		return program, args
	}
	sudo, err := bashAutoInstallLookPath("sudo")
	if err != nil {
		return "", nil
	}
	return sudo, append([]string{"-n", program}, args...)
}

// bashPackageNameForCommand implements the bash package name for command operation.
func bashPackageNameForCommand(command string, goos string) string {
	command = sanitizeMissingCommand(command)
	if command == "" {
		return ""
	}
	if goos == "linux" {
		if pkg, ok := linuxPackageAliases[command]; ok {
			return pkg
		}
	}
	if pkg, ok := missingCommandPackageAliases[command]; ok {
		return pkg
	}
	return command
}

// runBashAutoInstallCommand implements the run bash auto install command operation.
func runBashAutoInstallCommand(ctx context.Context, program string, args []string) (string, string, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	hardenToolCommand(cmd)
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// shellCommandForDisplay implements the shell command for display operation.
func shellCommandForDisplay(program string, args []string) string {
	if strings.TrimSpace(program) == "" {
		return ""
	}
	parts := append([]string{program}, args...)
	for i, part := range parts {
		if part == "" || strings.ContainsAny(part, " \t\n'\"\\$`") {
			parts[i] = "'" + strings.ReplaceAll(part, "'", "'\"'\"'") + "'"
		}
	}
	return strings.Join(parts, " ")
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

// hardenToolCommand implements the harden tool command operation.
func hardenToolCommand(cmd *exec.Cmd) {
	isolateCommandTerminal(cmd)
	env := cmd.Environ()
	env = upsertCommandEnv(env, "GIT_TERMINAL_PROMPT", "0")
	env = upsertCommandEnv(env, "GCM_INTERACTIVE", "never")
	env = upsertCommandEnv(env, "GIT_ASKPASS", "")
	env = upsertCommandEnv(env, "SSH_ASKPASS", "")
	env = upsertCommandEnv(env, "TASTECODE_RUNTIME", "1")
	cmd.Env = env
}

// upsertCommandEnv implements the upsert command env operation.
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

// BashCommandInput.stdinText implements the stdin text operation for the BashCommandInput receiver.
func (input BashCommandInput) stdinText() string {
	if input.Stdin != nil {
		return *input.Stdin
	}
	if input.Input != nil {
		return *input.Input
	}
	return ""
}

// attachCommandStdin implements the attach command stdin operation.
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

// appendSuppressedExcludedNotice implements the append suppressed excluded notice operation.
func appendSuppressedExcludedNotice(stderr string, count int) string {
	if strings.TrimSpace(stderr) != "" && !strings.HasSuffix(stderr, "\n") {
		stderr += "\n"
	}
	return stderr + fmt.Sprintf("[tastecode] suppressed %d excluded-path output lines", count)
}

// filterBashExcludedOutput implements the filter bash excluded output operation.
func filterBashExcludedOutput(command, stdout, stderr string) (string, string, int) {
	if !shouldFilterExcludedOutput(command) {
		return stdout, stderr, 0
	}
	filteredStdout, suppressedStdout := filterExcludedPathLines(stdout)
	filteredStderr, suppressedStderr := filterExcludedPathLines(stderr)
	return filteredStdout, filteredStderr, suppressedStdout + suppressedStderr
}

// shouldFilterExcludedOutput implements the should filter excluded output operation.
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

// filterExcludedPathLines implements the filter excluded path lines operation.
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

// isExcludedPathOutputLine implements the is excluded path output line operation.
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

// splitStdoutStderr implements the split stdout stderr operation.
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
	bgReaperOnce    sync.Once
)

// bgReaperTrack adds a child process to the background reaper.
func bgReaperTrack(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := int64(cmd.Process.Pid)
	bgReaperMu.Lock()
	bgTracked[pid] = &bgChildInfo{cmd: cmd, child: cmd.Process}
	bgReaperMu.Unlock()
	bgReaperOnce.Do(func() {
		go startBgReaper()
	})

	go func() {
		done := make(chan error, 1)
		go func() {
			done <- cmd.Wait()
		}()
		timer := time.NewTimer(24 * time.Hour)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
			_ = cmd.Process.Kill()
			<-done
		}
		bgReaperMu.Lock()
		delete(bgTracked, pid)
		bgReaperMu.Unlock()
	}()
}

// bgReaperRegisterOrphan registers a temp file for eventual cleanup.
func bgReaperRegisterOrphan(path string) {
	bgReaperMu.Lock()
	bgOrphanedFiles[path] = time.Now()
	bgReaperMu.Unlock()

	bgReaperOnce.Do(func() {
		go startBgReaper()
	})
}

// startBgReaper starts a background goroutine that periodically reaps zombie processes and cleans up orphaned files.
func startBgReaper() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		bgReaperMu.Lock()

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
func boolPtr(b bool) *bool { return &b }

// stringPtr implements the string ptr operation.
func stringPtr(s string) *string { return &s }

// intPtr implements the int ptr operation.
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
