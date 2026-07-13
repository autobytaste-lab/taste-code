// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package acpx integrates TasteCode with the external acpx headless ACP client.
package acpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	// LatestNPMPackage is used when no acpx binary is installed locally.
	LatestNPMPackage = "acpx@latest"
)

// LookPathFunc resolves executables. It is injected in tests.
type LookPathFunc func(string) (string, error)

// VersionFunc runs a small version command. It is injected in tests.
type VersionFunc func(ctx context.Context, name string, args []string) (string, error)

// Invocation is the concrete command used to launch acpx.
type Invocation struct {
	Name   string   `json:"name"`
	Args   []string `json:"args,omitempty"`
	Source string   `json:"source"`
}

// Command returns the argv prefix for the invocation.
func (i Invocation) Command() []string {
	if i.Name == "" {
		return nil
	}
	argv := []string{i.Name}
	argv = append(argv, i.Args...)
	return argv
}

// ResolveInvocation prefers an explicit env override, then acpx from PATH,
// then the npx fallback recommended by the acpx project.
func ResolveInvocation(env []string, lookPath LookPathFunc) (Invocation, error) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if raw := firstEnv(env, "TASTECODE_ACPX_BIN", "ACPX_BIN"); strings.TrimSpace(raw) != "" {
		parts, err := SplitCommandLine(raw)
		if err != nil {
			return Invocation{}, fmt.Errorf("parse ACPX_BIN: %w", err)
		}
		if len(parts) == 0 {
			return Invocation{}, errors.New("ACPX_BIN is empty")
		}
		return Invocation{Name: parts[0], Args: parts[1:], Source: "env"}, nil
	}
	if path, err := lookPath("acpx"); err == nil && strings.TrimSpace(path) != "" {
		return Invocation{Name: path, Source: "path"}, nil
	}
	if path, err := lookPath("npx"); err == nil && strings.TrimSpace(path) != "" {
		return Invocation{Name: path, Args: []string{"-y", LatestNPMPackage}, Source: "npx"}, nil
	}
	return Invocation{}, errors.New("acpx is not installed and npx was not found")
}

// RunOptions controls an acpx subprocess launch.
type RunOptions struct {
	Args     []string
	Cwd      string
	Env      []string
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
	LookPath LookPathFunc
}

// CaptureOptions controls an acpx subprocess launch where stdout/stderr are captured.
type CaptureOptions struct {
	Args     []string
	Cwd      string
	Env      []string
	Stdin    io.Reader
	LookPath LookPathFunc
	Stream   func(string)
}

// CommandResult is the captured output from an acpx command.
type CommandResult struct {
	Stdout     string
	Stderr     string
	Invocation Invocation
	Args       []string
}

// ExitError preserves a child process exit status for CLI dispatch.
type ExitError struct {
	Code int
	Err  error
}

// ExitError.Error returns the error message for this error value.
func (e *ExitError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

// ExitError.Unwrap exposes the wrapped error for standard errors.Unwrap handling.
func (e *ExitError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ExitCode extracts a process-like exit code from an error.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *ExitError
	if errors.As(err, &exitErr) && exitErr.Code > 0 {
		return exitErr.Code
	}
	return 1
}

// Run launches acpx with TasteCode's resolved invocation and forwarded args.
func Run(ctx context.Context, opts RunOptions) error {
	invocation, err := ResolveInvocation(opts.Env, opts.LookPath)
	if err != nil {
		return err
	}
	argv := append([]string{}, invocation.Args...)
	argv = append(argv, opts.Args...)
	cmd := exec.CommandContext(ctx, invocation.Name, argv...)
	if opts.Cwd != "" {
		cmd.Dir = opts.Cwd
	}
	cmd.Env = append(os.Environ(), opts.Env...)
	cmd.Env = append(cmd.Env, "TASTECODE_ACPX=1")
	cmd.Stdin = opts.Stdin
	cmd.Stdout = defaultWriter(opts.Stdout, os.Stdout)
	cmd.Stderr = defaultWriter(opts.Stderr, os.Stderr)
	if err := cmd.Run(); err != nil {
		code := 1
		var execErr *exec.ExitError
		if errors.As(err, &execErr) {
			code = execErr.ExitCode()
		}
		if ctx.Err() != nil {
			code = 124
		}
		return &ExitError{Code: code, Err: err}
	}
	return nil
}

// RunCapture launches acpx and captures stdout/stderr. If Stream is set, stdout
// chunks are also forwarded as they arrive.
func RunCapture(ctx context.Context, opts CaptureOptions) (CommandResult, error) {
	invocation, err := ResolveInvocation(opts.Env, opts.LookPath)
	if err != nil {
		return CommandResult{}, err
	}
	argv := append([]string{}, invocation.Args...)
	argv = append(argv, opts.Args...)
	cmd := exec.CommandContext(ctx, invocation.Name, argv...)
	if opts.Cwd != "" {
		cmd.Dir = opts.Cwd
	}
	cmd.Env = append(os.Environ(), opts.Env...)
	cmd.Env = append(cmd.Env, "TASTECODE_ACPX=1")
	cmd.Stdin = opts.Stdin
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if opts.Stream != nil {
		cmd.Stdout = io.MultiWriter(&stdout, streamWriter{fn: opts.Stream})
	} else {
		cmd.Stdout = &stdout
	}
	cmd.Stderr = &stderr
	result := CommandResult{Invocation: invocation, Args: argv}
	if err := cmd.Run(); err != nil {
		result.Stdout = stdout.String()
		result.Stderr = stderr.String()
		code := 1
		var execErr *exec.ExitError
		if errors.As(err, &execErr) {
			code = execErr.ExitCode()
		}
		if ctx.Err() != nil {
			code = 124
		}
		if detail := strings.TrimSpace(result.Stderr); detail != "" {
			err = fmt.Errorf("%w: %s", err, detail)
		}
		return result, &ExitError{Code: code, Err: err}
	}
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()
	return result, nil
}

type streamWriter struct {
	fn func(string)
}

// streamWriter.Write writes data for write for the streamWriter receiver.
func (w streamWriter) Write(p []byte) (int, error) {
	if w.fn != nil && len(p) > 0 {
		w.fn(string(p))
	}
	return len(p), nil
}

// defaultWriter implements the default writer operation.
func defaultWriter(candidate io.Writer, fallback io.Writer) io.Writer {
	if candidate != nil {
		return candidate
	}
	return fallback
}

// Check describes one acpx integration diagnostic.
type Check struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// DoctorReport describes local acpx readiness without requiring a network call.
type DoctorReport struct {
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Invocation Invocation `json:"invocation"`
	Checks     []Check    `json:"checks"`
}

// DoctorOptions customizes the readiness check.
type DoctorOptions struct {
	Env      []string
	LookPath LookPathFunc
	Version  VersionFunc
}

// BuildDoctorReport checks local acpx readiness and command resolution.
func BuildDoctorReport(ctx context.Context, opts DoctorOptions) DoctorReport {
	lookPath := opts.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	version := opts.Version
	if version == nil {
		version = runVersionCommand
	}
	report := DoctorReport{Kind: "acpx", Status: "ok"}
	if invocation, err := ResolveInvocation(opts.Env, lookPath); err == nil {
		report.Invocation = invocation
		report.Checks = append(report.Checks, Check{Name: "invocation", Status: "ok", Message: strings.Join(invocation.Command(), " ")})
	} else {
		report.Status = "failure"
		report.Checks = append(report.Checks, Check{Name: "invocation", Status: "failure", Message: err.Error()})
	}
	if path, err := lookPath("node"); err == nil && path != "" {
		status, message := nodeVersionCheck(ctx, path, version)
		report.Checks = append(report.Checks, Check{Name: "node", Status: status, Message: message})
		if status == "failure" {
			report.Status = "failure"
		} else if status == "warning" && report.Status == "ok" {
			report.Status = "warning"
		}
	} else {
		report.Checks = append(report.Checks, Check{Name: "node", Status: "warning", Message: "node not found; acpx npm package requires Node.js >= 22.12"})
		if report.Status == "ok" {
			report.Status = "warning"
		}
	}
	if path, err := lookPath("acpx"); err == nil && path != "" {
		status, message := commandVersionCheck(ctx, path, []string{"--version"}, version)
		report.Checks = append(report.Checks, Check{Name: "acpx", Status: status, Message: message})
		if status == "warning" && report.Status == "ok" {
			report.Status = "warning"
		}
	} else if path, err := lookPath("npx"); err == nil && path != "" {
		report.Checks = append(report.Checks, Check{Name: "npx", Status: "ok", Message: path + " will run " + LatestNPMPackage})
	} else {
		report.Checks = append(report.Checks, Check{Name: "npx", Status: "failure", Message: "npx not found; install acpx globally or install Node.js/npm"})
		report.Status = "failure"
	}
	return report
}

// nodeVersionCheck implements the node version check operation.
func nodeVersionCheck(ctx context.Context, path string, version VersionFunc) (string, string) {
	output, err := version(ctx, path, []string{"--version"})
	if err != nil {
		return "warning", fmt.Sprintf("%s found but version check failed: %v", path, err)
	}
	trimmed := strings.TrimSpace(output)
	if nodeVersionAtLeast(trimmed, 22, 12) {
		return "ok", trimmed
	}
	return "warning", fmt.Sprintf("%s found, but acpx requires Node.js >= 22.12", defaultString(trimmed, path))
}

// commandVersionCheck implements the command version check operation.
func commandVersionCheck(ctx context.Context, path string, args []string, version VersionFunc) (string, string) {
	output, err := version(ctx, path, args)
	if err != nil {
		return "warning", fmt.Sprintf("%s found but version check failed: %v", path, err)
	}
	return "ok", strings.TrimSpace(output)
}

// runVersionCommand implements the run version command operation.
func runVersionCommand(ctx context.Context, name string, args []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return "", fmt.Errorf("%w: %s", err, detail)
		}
		return "", err
	}
	return strings.TrimSpace(stdout.String()), nil
}

// nodeVersionAtLeast implements the node version at least operation.
func nodeVersionAtLeast(raw string, major int, minor int) bool {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "v"))
	parts := strings.Split(raw, ".")
	if len(parts) < 2 {
		return false
	}
	gotMajor, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}
	gotMinor, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	if gotMajor != major {
		return gotMajor > major
	}
	return gotMinor >= minor
}

// RenderText renders a human-readable doctor report.
func RenderText(report DoctorReport) string {
	var b strings.Builder
	b.WriteString("ACPX\n")
	b.WriteString(fmt.Sprintf("  Status      %s\n", report.Status))
	if command := strings.Join(report.Invocation.Command(), " "); command != "" {
		b.WriteString(fmt.Sprintf("  Command     %s\n", command))
		b.WriteString(fmt.Sprintf("  Source      %s\n", report.Invocation.Source))
	}
	b.WriteString("  Checks\n")
	for _, check := range report.Checks {
		b.WriteString(fmt.Sprintf("    %-11s %-7s %s\n", check.Name, check.Status, check.Message))
	}
	return strings.TrimRight(b.String(), "\n")
}

// RenderJSON renders a doctor report as stable JSON.
func RenderJSON(report DoctorReport) (string, error) {
	data, err := json.Marshal(report)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// Help returns TasteCode's local acpx integration help.
func Help() string {
	return strings.TrimSpace(`ACPX
  Usage            tastecode acpx [doctor|install-skill|repl|run] [acpx args...]
  Purpose          run ACP-compatible coding agents through openclaw/acpx without PTY scraping
  Reference        https://github.com/openclaw/acpx

  Local commands
    tastecode acpx doctor
        Check local acpx, npx, and Node.js readiness without network access.
    tastecode acpx install-skill
        Run: acpx --skill install acpx
    tastecode acpx repl [agent] [-s name] [acpx global flags...]
        Start TasteCode's interactive TUI and send turns through acpx/ACP.
    tastecode acpx run <args...>
        Force passthrough when an acpx argument matches a local TasteCode command.

  Passthrough examples
    tastecode acpx codex sessions new
    tastecode acpx codex "fix the failing tests"
    tastecode acpx codex -s backend "implement pagination"
    tastecode acpx codex cancel
    tastecode acpx exec "summarize this repo"
    tastecode acpx --format json codex exec "machine-readable review"

  Interactive ACP REPL examples
    tastecode acpx repl codex
    tastecode acpx repl claude -s frontend
    tastecode acpx repl --agent "./bin/my-acp-server"

  Resolution
    1. TASTECODE_ACPX_BIN or ACPX_BIN, if set
    2. acpx from PATH
    3. npx -y acpx@latest fallback`)
}

// InstallSkillArgs returns the acpx command used to install its bundled skill.
func InstallSkillArgs() []string {
	return []string{"--skill", "install", "acpx"}
}

// ReplPlan describes how TasteCode's REPL maps turns to acpx commands.
type ReplPlan struct {
	AgentArgs   []string
	SessionName string
	AgentLabel  string
}

// BuildReplPlan parses `tastecode acpx repl ...` arguments.
func BuildReplPlan(args []string) (ReplPlan, error) {
	var plan ReplPlan
	var globalArgs []string
	var agentToken string
	agentOverride := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-s" || arg == "--session":
			if i+1 >= len(args) {
				return ReplPlan{}, fmt.Errorf("%s requires a session name", arg)
			}
			plan.SessionName = strings.TrimSpace(args[i+1])
			if plan.SessionName == "" {
				return ReplPlan{}, errors.New("session name must not be empty")
			}
			i++
		case strings.HasPrefix(arg, "--session="):
			plan.SessionName = strings.TrimSpace(strings.TrimPrefix(arg, "--session="))
			if plan.SessionName == "" {
				return ReplPlan{}, errors.New("session name must not be empty")
			}
		case arg == "--agent":
			if i+1 >= len(args) {
				return ReplPlan{}, errors.New("--agent requires a command")
			}
			agentOverride = true
			globalArgs = append(globalArgs, arg, args[i+1])
			i++
		case strings.HasPrefix(arg, "--agent="):
			agentOverride = true
			globalArgs = append(globalArgs, arg)
		case acpxFlagTakesValue(arg):
			if i+1 >= len(args) {
				return ReplPlan{}, fmt.Errorf("%s requires a value", arg)
			}
			globalArgs = append(globalArgs, arg, args[i+1])
			i++
		case acpxFlagHasInlineValue(arg) || strings.HasPrefix(arg, "-"):
			globalArgs = append(globalArgs, arg)
		default:
			if agentToken != "" || agentOverride {
				return ReplPlan{}, fmt.Errorf("unexpected acpx repl argument %q", arg)
			}
			agentToken = arg
			plan.AgentLabel = arg
		}
	}
	plan.AgentArgs = append(plan.AgentArgs, globalArgs...)
	if agentToken != "" {
		plan.AgentArgs = append(plan.AgentArgs, agentToken)
	} else if !agentOverride {
		plan.AgentArgs = append(plan.AgentArgs, "codex")
		plan.AgentLabel = "codex"
	}
	if plan.AgentLabel == "" {
		plan.AgentLabel = "custom-agent"
	}
	return plan, nil
}

// acpxFlagTakesValue implements the acpx flag takes value operation.
func acpxFlagTakesValue(arg string) bool {
	switch arg {
	case "--cwd", "--auth-policy", "--non-interactive-permissions", "--format",
		"--model", "--allowed-tools", "--max-turns", "--timeout", "--ttl",
		"--system-prompt", "--append-system-prompt", "--prompt-retries":
		return true
	default:
		return false
	}
}

// acpxFlagHasInlineValue implements the acpx flag has inline value operation.
func acpxFlagHasInlineValue(arg string) bool {
	for _, prefix := range []string{
		"--cwd=", "--auth-policy=", "--non-interactive-permissions=", "--format=",
		"--model=", "--allowed-tools=", "--max-turns=", "--timeout=", "--ttl=",
		"--system-prompt=", "--append-system-prompt=", "--prompt-retries=",
	} {
		if strings.HasPrefix(arg, prefix) {
			return true
		}
	}
	return false
}

// EnsureArgs returns the acpx command used to ensure the persistent session.
func (p ReplPlan) EnsureArgs() []string {
	args := append([]string{}, p.AgentArgs...)
	args = append(args, "sessions", "ensure")
	if p.SessionName != "" {
		args = append(args, "--name", p.SessionName)
	}
	return args
}

// PromptArgs returns the acpx command used for one REPL turn.
func (p ReplPlan) PromptArgs(prompt string) []string {
	args := append([]string{}, p.AgentArgs...)
	args = append(args, "prompt")
	if p.SessionName != "" {
		args = append(args, "-s", p.SessionName)
	}
	args = append(args, prompt)
	return args
}

// StatusArgs returns the acpx command used for REPL /status.
func (p ReplPlan) StatusArgs() []string {
	args := append([]string{}, p.AgentArgs...)
	args = append(args, "status")
	if p.SessionName != "" {
		args = append(args, "-s", p.SessionName)
	}
	return args
}

// CancelArgs returns the acpx command used for REPL /cancel.
func (p ReplPlan) CancelArgs() []string {
	args := append([]string{}, p.AgentArgs...)
	args = append(args, "cancel")
	if p.SessionName != "" {
		args = append(args, "-s", p.SessionName)
	}
	return args
}

// SessionsArgs returns the acpx command used for REPL /sessions.
func (p ReplPlan) SessionsArgs() []string {
	args := append([]string{}, p.AgentArgs...)
	args = append(args, "sessions", "list")
	return args
}

// DisplaySessionID returns a compact session label for the TUI footer.
func (p ReplPlan) DisplaySessionID() string {
	if p.SessionName != "" {
		return "acpx:" + p.AgentLabel + ":" + p.SessionName
	}
	return "acpx:" + p.AgentLabel + ":default"
}

// ReplHelp returns the local slash command help for acpx-backed REPL sessions.
func ReplHelp(plan ReplPlan) string {
	return strings.TrimSpace(fmt.Sprintf(`ACPX REPL
  Agent      %s
  Session    %s

  Slash commands
    /help       Show this help
    /status     Show acpx session/process status
    /sessions   List acpx sessions for this agent
    /cancel     Cancel the active ACP turn
    /exit       Leave the TasteCode TUI

  Normal messages are sent to acpx over ACP.`, plan.AgentLabel, plan.DisplaySessionID()))
}

// SplitCommandLine splits a simple shell-like command override without invoking a shell.
func SplitCommandLine(input string) ([]string, error) {
	var args []string
	var current strings.Builder
	var quote rune
	escaped := false
	for _, r := range input {
		if escaped {
			current.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			current.WriteRune(r)
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if current.Len() > 0 {
				args = append(args, current.String())
				current.Reset()
			}
			continue
		}
		current.WriteRune(r)
	}
	if escaped {
		current.WriteRune('\\')
	}
	if quote != 0 {
		return nil, errors.New("unterminated quote")
	}
	if current.Len() > 0 {
		args = append(args, current.String())
	}
	return args, nil
}

// firstEnv implements the first env operation.
func firstEnv(env []string, keys ...string) string {
	values := map[string]string{}
	for _, item := range append(os.Environ(), env...) {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			values[key] = value
		}
	}
	for _, key := range keys {
		if value := values[key]; strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// defaultString implements the default string operation.
func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
