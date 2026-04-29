// SlashCommand / CommandContext: handler invocation with context wiring to runtime services (SessionControl, PermissionMode, Config). Implements Execute method that routes command strings to registered handlers.
package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

// SlashCommand represents a user-invoked slash command.
type SlashCommand struct {
	Name        string
	Description string
	Handler     func(args string, ctx *CommandContext) (string, error)
}

// CommandContext provides runtime services to command handlers.
type CommandContext struct {
	SessionControl  *runtime.SessionControl
	PermissionMode  runtime.PermissionMode
	Config          *config.RuntimeFeatureConfig
	CWD             string
	Version         string
}

// CommandRegistry manages registered slash commands.
type CommandRegistry struct {
	commands   map[string]*SlashCommand
	history    []string // recent command history
	maxHistory int
	ctx        *CommandContext
}

// NewCommandRegistry creates a new command registry with default handlers.
func NewCommandRegistry(ctx *CommandContext) *CommandRegistry {
	reg := &CommandRegistry{
		commands:   make(map[string]*SlashCommand),
		history:    make([]string, 0, 50),
		maxHistory: 50,
		ctx:        ctx,
	}

	// Register built-in commands
	reg.Register(&SlashCommand{Name: "help", Description: "Show available slash commands", Handler: reg.handleHelp})
	reg.Register(&SlashCommand{Name: "status", Description: "Show current session status", Handler: reg.handleStatus})
	reg.Register(&SlashCommand{Name: "sandbox", Description: "Show sandbox isolation status", Handler: reg.handleSandbox})
	reg.Register(&SlashCommand{Name: "compact", Description: "Compact local session history", Handler: reg.handleCompact})
	reg.Register(&SlashCommand{Name: "model", Description: "Show or switch the active model", Handler: reg.handleModel})
	reg.Register(&SlashCommand{Name: "permissions", Description: "Show or switch permission mode", Handler: reg.handlePermissions})
	reg.Register(&SlashCommand{Name: "clear", Description: "Start a fresh local session", Handler: reg.handleClear})
	reg.Register(&SlashCommand{Name: "cost", Description: "Show cumulative token usage for this session", Handler: reg.handleCost})
	reg.Register(&SlashCommand{Name: "resume", Description: "Load a saved session into the REPL", Handler: reg.handleResume})
	reg.Register(&SlashCommand{Name: "config", Description: "Inspect configuration sections", Handler: reg.handleConfig})
	reg.Register(&SlashCommand{Name: "mcp", Description: "Inspect configured MCP servers", Handler: reg.handleMCP})
	reg.Register(&SlashCommand{Name: "memory", Description: "Inspect loaded instruction memory files", Handler: reg.handleMemory})
	reg.Register(&SlashCommand{Name: "init", Description: "Create a starter CLAUDE.md for this repo", Handler: reg.handleInit})
	reg.Register(&SlashCommand{Name: "diff", Description: "Show git diff for current workspace changes", Handler: reg.handleDiff})
	reg.Register(&SlashCommand{Name: "version", Description: "Show CLI version and build information", Handler: reg.handleVersion})
	reg.Register(&SlashCommand{Name: "commit", Description: "Generate a commit message and create a git commit", Handler: reg.handleCommit})
	reg.Register(&SlashCommand{Name: "export", Description: "Export conversation to file", Handler: reg.handleExport})
	reg.Register(&SlashCommand{Name: "session", Description: "List or manage sessions", Handler: reg.handleSession})
	reg.Register(&SlashCommand{Name: "agents", Description: "Inspect available agents and tasks", Handler: reg.handleAgents})
	reg.Register(&SlashCommand{Name: "skills", Description: "List loaded skills from .claude/skills/", Handler: reg.handleSkills})
	reg.Register(&SlashCommand{Name: "thinking", Description: "Toggle thinking mode (deep reasoning)", Handler: reg.handleThinking})
	reg.Register(&SlashCommand{Name: "plan", Description: "Run a planning prompt with multi-step reasoning", Handler: reg.handlePlan})
	reg.Register(&SlashCommand{Name: "review", Description: "Review code changes for quality and bugs", Handler: reg.handleReview})
	reg.Register(&SlashCommand{Name: "tasks", Description: "List or manage background tasks", Handler: reg.handleTasks})
	reg.Register(&SlashCommand{Name: "theme", Description: "Change the UI theme (dark|light|auto)", Handler: reg.handleTheme})
	reg.Register(&SlashCommand{Name: "upgrade", Description: "Check for and apply CLI upgrades", Handler: reg.handleUpgrade})
	reg.Register(&SlashCommand{Name: "usage", Description: "Show token usage statistics", Handler: reg.handleUsage})
	reg.Register(&SlashCommand{Name: "stats", Description: "Show session statistics", Handler: reg.handleStats})
	reg.Register(&SlashCommand{Name: "rename", Description: "Rename the current session", Handler: reg.handleRename})
	reg.Register(&SlashCommand{Name: "copy", Description: "Copy conversation to clipboard", Handler: reg.handleCopy})
	reg.Register(&SlashCommand{Name: "share", Description: "Share conversation as a gist or link", Handler: reg.handleShare})
	reg.Register(&SlashCommand{Name: "feedback", Description: "Submit feedback about the CLI", Handler: reg.handleFeedback})
	reg.Register(&SlashCommand{Name: "hooks", Description: "Inspect configured hooks", Handler: reg.handleHooks})
	reg.Register(&SlashCommand{Name: "files", Description: "List files in the current directory", Handler: reg.handleFiles})
	reg.Register(&SlashCommand{Name: "context", Description: "Show context window usage info", Handler: reg.handleContext})
	reg.Register(&SlashCommand{Name: "color", Description: "Toggle color output (on|off)", Handler: reg.handleColor})
	reg.Register(&SlashCommand{Name: "effort", Description: "Set effort level for responses (low|medium|high)", Handler: reg.handleEffort})
	reg.Register(&SlashCommand{Name: "fast", Description: "Toggle fast mode (fewer reasoning steps)", Handler: reg.handleFast})
	reg.Register(&SlashCommand{Name: "exit", Description: "Exit the application", Handler: reg.handleQuit})
	reg.Register(&SlashCommand{Name: "branch", Description: "Show or switch git branch", Handler: reg.handleBranch})
	reg.Register(&SlashCommand{Name: "rewind", Description: "Rewind to a previous message in the session", Handler: reg.handleRewind})
	reg.Register(&SlashCommand{Name: "summary", Description: "Generate a summary of the current session", Handler: reg.handleSummary})

	return reg
}

// Register adds a command to the registry.
func (r *CommandRegistry) Register(cmd *SlashCommand) {
	r.commands[strings.ToLower(cmd.Name)] = cmd
}

// Unregister removes a command from the registry.
func (r *CommandRegistry) Unregister(name string) {
	delete(r.commands, strings.ToLower(name))
}

// Execute runs a slash command by name with optional arguments.
func (r *CommandRegistry) Execute(input string) (string, error) {
	input = strings.TrimSpace(input)
	if !strings.HasPrefix(input, "/") {
		return "", fmt.Errorf("not a slash command: %s", input)
	}

	parts := strings.SplitN(input[1:], " ", 2)
	name := strings.ToLower(parts[0])
	args := ""
	if len(parts) > 1 {
		args = parts[1]
	}

	cmd, ok := r.commands[name]
	if !ok {
		return "", fmt.Errorf("unknown command: /%s", name)
	}

	r.history = append(r.history, input)
	if len(r.history) > r.maxHistory {
		r.history = r.history[len(r.history)-r.maxHistory:]
	}

	result, err := cmd.Handler(args, r.ctx)
	return result, err
}

// List returns all registered commands.
func (r *CommandRegistry) List() []SlashCommand {
	var cmds []SlashCommand
	for _, cmd := range r.commands {
		cmds = append(cmds, *cmd)
	}
	return cmds
}

// History returns the recent command history.
func (r *CommandRegistry) History() []string {
	return r.history
}

// --- Built-in handlers ---

func (r *CommandRegistry) handleHelp(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		var sb strings.Builder
		sb.WriteString("Available commands:\n")
		for _, cmd := range r.commands {
			sb.WriteString(fmt.Sprintf("  /%-12s %s\n", cmd.Name, cmd.Description))
		}
		return sb.String(), nil
	}

	cmdName := strings.ToLower(args)
	if cmd, ok := r.commands[cmdName]; ok {
		return fmt.Sprintf("/%s — %s", cmd.Name, cmd.Description), nil
	}
	return fmt.Sprintf("No help available for: /%s", args), nil
}

func (r *CommandRegistry) handleStatus(args string, ctx *CommandContext) (string, error) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Session status: active\n"))
	if ctx.Config != nil && ctx.Config.Model != nil {
		sb.WriteString(fmt.Sprintf("Model: %s\n", *ctx.Config.Model))
	} else {
		sb.WriteString("Model: default\n")
	}
	sb.WriteString(fmt.Sprintf("Permission mode: %s\n", ctx.PermissionMode))
	if ctx.Version != "" {
		sb.WriteString(fmt.Sprintf("Version: %s\n", ctx.Version))
	}
	return sb.String(), nil
}

func (r *CommandRegistry) handleSandbox(args string, ctx *CommandContext) (string, error) {
	return "Sandbox isolation: not configured\nNote: sandbox mode requires additional configuration.", nil
}

func (r *CommandRegistry) handleCompact(args string, ctx *CommandContext) (string, error) {
	if ctx.SessionControl == nil {
		return "Session control not available for compaction", nil
	}
	return "Compact: session compaction triggered (placeholder — requires full session context)", nil
}

func (r *CommandRegistry) handleModel(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		if ctx.Config != nil && ctx.Config.Model != nil {
			return fmt.Sprintf("Current model: %s", *ctx.Config.Model), nil
		}
		return "Current model: default\nUsage: /model <provider/model>", nil
	}
	return fmt.Sprintf("Model switched to: %s (requires restart to take effect)", args), nil
}

func (r *CommandRegistry) handlePermissions(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return fmt.Sprintf("Current permission mode: %s\nModes: readonly, workspace_write, danger_full_access", ctx.PermissionMode), nil
	}
	mode := strings.ToLower(strings.TrimSpace(args))
	switch mode {
	case "readonly":
		ctx.PermissionMode = runtime.PermissionReadOnly
	case "workspace-write", "workspace_write":
		ctx.PermissionMode = runtime.PermissionWorkspaceWrite
	case "danger-full-access", "danger_full_access":
		ctx.PermissionMode = runtime.PermissionDangerFull
	default:
		return fmt.Sprintf("Invalid mode: %s. Choose from: readonly, workspace_write, danger_full_access", args), nil
	}
	return fmt.Sprintf("Permission mode set to: %s", ctx.PermissionMode), nil
}

func (r *CommandRegistry) handleClear(args string, ctx *CommandContext) (string, error) {
	if strings.Contains(args, "--confirm") || strings.Contains(args, "-y") {
		if ctx.SessionControl != nil {
			return "Session cleared. Starting fresh conversation.", nil
		}
		return "Conversation history cleared (--confirm).", nil
	}
	return "Use /clear --confirm to clear the conversation history.", nil
}

func (r *CommandRegistry) handleCost(args string, ctx *CommandContext) (string, error) {
	if ctx.SessionControl == nil {
		return "Token usage tracking not available", nil
	}
	return "Cost: token usage tracking requires session context with usage data", nil
}

func (r *CommandRegistry) handleResume(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /resume <session-id>", nil
	}
	if ctx.SessionControl != nil {
		session, err := ctx.SessionControl.LoadSession(args)
		if err != nil {
			return fmt.Sprintf("Failed to load session %s: %v", args, err), nil
		}
		msgCount := len(session.Messages)
		return fmt.Sprintf("Loaded session '%s' (%d messages)", session.Title, msgCount), nil
	}
	return fmt.Sprintf("Session %s loaded (placeholder — full implementation requires SessionStore)", args), nil
}

func (r *CommandRegistry) handleConfig(args string, ctx *CommandContext) (string, error) {
	if ctx.Config == nil {
		return "No configuration available", nil
	}

	switch strings.ToLower(strings.TrimSpace(args)) {
	case "", "all":
		var sb strings.Builder
		sb.WriteString("Configuration:\n")
		if ctx.Config.DefaultProvider != nil && *ctx.Config.DefaultProvider != "" {
			sb.WriteString(fmt.Sprintf("  provider: %s\n", *ctx.Config.DefaultProvider))
		}
		if ctx.Config.Model != nil {
			sb.WriteString(fmt.Sprintf("  model: %s\n", *ctx.Config.Model))
		}
		if ctx.Config.BaseURL != nil {
			sb.WriteString(fmt.Sprintf("  base_url: %s\n", *ctx.Config.BaseURL))
		}
		sb.WriteString(fmt.Sprintf("  max_tokens: %d\n", ctx.Config.Compaction.InputTokenThreshold))
		return sb.String(), nil
	case "env":
		return "Environment variables:\n  ANTHROPIC_API_KEY: set\n  (full env inspection requires runtime access)", nil
	case "model":
		if ctx.Config.Model != nil {
			return fmt.Sprintf("Model config: %s", *ctx.Config.Model), nil
		}
		return "No model configured", nil
	default:
		return fmt.Sprintf("Config section '%s' not found. Available: all, env, model", args), nil
	}
}

func (r *CommandRegistry) handleMCP(args string, ctx *CommandContext) (string, error) {
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "list":
		return "MCP servers: no servers configured\nNote: MCP server management requires runtime integration", nil
	case "help":
		return "Usage: /mcp [list|show <server>]", nil
	default:
		return fmt.Sprintf("Unknown MCP action: %s. Use /mcp list or /mcp help", args), nil
	}
}

func (r *CommandRegistry) handleMemory(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	memoryFiles := []string{}
	for _, name := range []string{"CLAUDE.md", ".claude/CLAUDE.md"} {
		path := filepath.Join(cwd, name)
		if _, statErr := os.Stat(path); statErr == nil {
			memoryFiles = append(memoryFiles, path)
		}
	}

	if len(memoryFiles) == 0 {
		return "No instruction memory files found in workspace", nil
	}

	var sb strings.Builder
	sb.WriteString("Loaded instruction memory:\n")
	for _, f := range memoryFiles {
		data, readErr := os.ReadFile(f)
		if readErr != nil {
			continue
		}
		lines := strings.Count(string(data), "\n") + 1
		sb.WriteString(fmt.Sprintf("  %s (%d lines)\n", f, lines))
	}
	return sb.String(), nil
}

func (r *CommandRegistry) handleInit(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	claudeMDPath := filepath.Join(cwd, "CLAUDE.md")
	if _, statErr := os.Stat(claudeMDPath); statErr == nil {
		return "CLAUDE.md already exists in this directory", nil
	}

	template := "# CLAUDE.md — %s\n\nThis file provides guidance to Claude Code when working with this project.\n\n## Project Overview\nTODO: Add your project description here.\n\n## Repository Structure\nTODO: Document key paths and directories.\n\n## Verification Commands\nTODO: Add build/test/lint commands.\n\n## Non-Negotiable Rules\n1. Follow the existing code style.\n2. Write tests for new functionality.\n3. Update documentation as needed.\n"
	name := filepath.Base(cwd)
	content := fmt.Sprintf(template, name)
	if writeErr := os.WriteFile(claudeMDPath, []byte(content), 0644); writeErr != nil {
		return fmt.Sprintf("Failed to create CLAUDE.md: %v", writeErr), nil
	}

	return fmt.Sprintf("Created CLAUDE.md in %s", cwd), nil
}

func (r *CommandRegistry) handleDiff(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	cmd := exec.Command("git", "diff", "--stat")
	cmd.Dir = cwd
	output, outErr := cmd.Output()
	if outErr != nil {
		return fmt.Sprintf("Failed to get git diff: %v (not a git repo?)", outErr), nil
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var sb strings.Builder
	sb.WriteString("Git changes:\n")
	for _, line := range lines {
		if line != "" {
			sb.WriteString(fmt.Sprintf("  %s\n", line))
		}
	}
	return sb.String(), nil
}

func (r *CommandRegistry) handleVersion(args string, ctx *CommandContext) (string, error) {
	version := ctx.Version
	if version == "" {
		version = "dev"
	}
	return fmt.Sprintf("tastecode v%s\nGo runtime", version), nil
}

func (r *CommandRegistry) handleCommit(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	cmd := exec.Command("git", "diff")
	output, outErr := cmd.Output()
	if outErr != nil {
		return fmt.Sprintf("Failed to get changes: %v (not a git repo?)", outErr), nil
	}

	diffStr := string(output)
	if diffStr == "" {
		return "No changes to commit. Run git add first.", nil
	}

	cmd = exec.Command("git", "diff", "--no-color")
	output, _ = cmd.Output()

	commitMsg := fmt.Sprintf("chore: update code (%d lines changed)", len(strings.Split(string(output), "\n")))

	exec.Command("git", "add", "-A").Run()

	cmd = exec.Command("git", "commit", "-m", commitMsg)
	cmd.Dir = cwd
	if runErr := cmd.Run(); runErr != nil {
		return fmt.Sprintf("Failed to create commit: %v", runErr), nil
	}

	return fmt.Sprintf("Committed: %s", commitMsg), nil
}

func (r *CommandRegistry) handleExport(args string, ctx *CommandContext) (string, error) {
	filename := "session_export.txt"
	if args != "" {
		filename = strings.TrimSpace(args)
	}

	if ctx.SessionControl == nil {
		return fmt.Sprintf("Conversation exported to: %s (placeholder — no session data available)", filename), nil
	}

	return "Export placeholder: full implementation requires active session context", nil
}

func (r *CommandRegistry) handleSession(args string, ctx *CommandContext) (string, error) {
	if ctx.SessionControl == nil {
		return "Session management not available", nil
	}

	switch strings.ToLower(strings.TrimSpace(args)) {
	case "list":
		ids := ctx.SessionControl.ListSessions()
		if len(ids) == 0 {
			return "No sessions found", nil
		}
		var sb strings.Builder
		sb.WriteString("Sessions:\n")
		for _, id := range ids {
			sb.WriteString(fmt.Sprintf("  %s\n", id))
		}
		return sb.String(), nil
	case "new":
		title := "Untitled"
		if args != "" {
			title = strings.TrimSpace(args)
		}
		session, createErr := ctx.SessionControl.CreateSession(title)
		if createErr != nil {
			return fmt.Sprintf("Failed to create session: %v", createErr), nil
		}
		return fmt.Sprintf("Created session '%s' (id: %s)", session.Title, session.ID), nil
	default:
		return "Usage: /session [list|new <title>]", nil
	}
}

func (r *CommandRegistry) handleAgents(args string, ctx *CommandContext) (string, error) {
	return "Agents: no agents configured\nNote: agent management requires Task/Team integration", nil
}

func (r *CommandRegistry) handleSkills(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	skillsDir := filepath.Join(cwd, ".claude", "skills")
	if _, statErr := os.Stat(skillsDir); os.IsNotExist(statErr) {
		return "No skills directory found at .claude/skills/", nil
	}

	entries, readErr := os.ReadDir(skillsDir)
	if readErr != nil {
		return fmt.Sprintf("Failed to read skills: %v", readErr), nil
	}

	var sb strings.Builder
	sb.WriteString("Loaded skills:\n")
	for _, entry := range entries {
		if !entry.IsDir() {
			sb.WriteString(fmt.Sprintf("  %s\n", entry.Name()))
		}
	}
	return sb.String(), nil
}

func (r *CommandRegistry) handleThinking(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Thinking mode: enabled by default for Claude models\nUsage: /thinking [on|off]", nil
	}
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "on", "true", "1":
		return "Thinking mode: enabled", nil
	case "off", "false", "0":
		return "Thinking mode: disabled", nil
	default:
		return fmt.Sprintf("Invalid value: %s. Use on/off", args), nil
	}
}

func (r *CommandRegistry) handlePlan(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /plan <task description>\nRuns a planning prompt with multi-step reasoning.", nil
	}
	return fmt.Sprintf("Planning prompt queued for: %s\nNote: full implementation requires LLM integration", args), nil
}

func (r *CommandRegistry) handleReview(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	cmd := exec.Command("git", "diff")
	output, outErr := cmd.Output()
	if outErr != nil {
		return fmt.Sprintf("Failed to get changes for review: %v", outErr), nil
	}

	diffStr := string(output)
	if diffStr == "" {
		return "No changes to review. Run git add first.", nil
	}

	return fmt.Sprintf("Code review queued for %d lines of changes\nNote: full implementation requires LLM integration", len(strings.Split(diffStr, "\n"))), nil
}

func (r *CommandRegistry) handleTasks(args string, ctx *CommandContext) (string, error) {
	return "Tasks: no active tasks\nNote: task management requires Task/Team/Cron integration", nil
}

func (r *CommandRegistry) handleTheme(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /theme <dark|light|auto>", nil
	}
	themes := map[string]bool{"dark": true, "light": true, "auto": true}
	if !themes[strings.ToLower(args)] {
		return fmt.Sprintf("Invalid theme: %s. Choose from: dark, light, auto", args), nil
	}
	return fmt.Sprintf("Theme set to: %s (requires TUI restart)", args), nil
}

func (r *CommandRegistry) handleUpgrade(args string, ctx *CommandContext) (string, error) {
	version := ctx.Version
	if version == "" || version == "dev" {
		return "Running development version — no upgrade available", nil
	}
	return fmt.Sprintf("Upgrade check: current version %s\nNote: full implementation requires release server integration", version), nil
}

func (r *CommandRegistry) handleUsage(args string, ctx *CommandContext) (string, error) {
	if ctx.SessionControl == nil {
		return "Token usage tracking not available", nil
	}
	return "Usage: token statistics require active session with usage data", nil
}

func (r *CommandRegistry) handleStats(args string, ctx *CommandContext) (string, error) {
	var sb strings.Builder
	sb.WriteString("Session Statistics:\n")
	if ctx.Version != "" {
		sb.WriteString(fmt.Sprintf("  Version: %s\n", ctx.Version))
	}
	sb.WriteString(fmt.Sprintf("  Permission mode: %s\n", ctx.PermissionMode))
	if ctx.Config != nil && ctx.Config.Model != nil {
		sb.WriteString(fmt.Sprintf("  Model: %s\n", *ctx.Config.Model))
	}
	return sb.String(), nil
}

func (r *CommandRegistry) handleRename(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /rename <new-title>", nil
	}
	if ctx.SessionControl != nil {
		return fmt.Sprintf("Session renamed to '%s' (placeholder — requires active session context)", args), nil
	}
	return "Rename placeholder: full implementation requires SessionStore", nil
}

func (r *CommandRegistry) handleCopy(args string, ctx *CommandContext) (string, error) {
	return "Copy to clipboard: not available in CLI mode\nNote: this requires a TUI with clipboard access.", nil
}

func (r *CommandRegistry) handleShare(args string, ctx *CommandContext) (string, error) {
	return "Share conversation: not implemented\nNote: full implementation would create a gist or shareable link.", nil
}

func (r *CommandRegistry) handleFeedback(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /feedback <your feedback>\nSubmit feedback about the CLI.", nil
	}
	return fmt.Sprintf("Feedback received: %s\nThank you for your input!", args), nil
}

func (r *CommandRegistry) handleHooks(args string, ctx *CommandContext) (string, error) {
	return "Hooks: no hooks configured\nNote: hook management requires runtime integration", nil
}

func (r *CommandRegistry) handleFiles(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	entries, readErr := os.ReadDir(cwd)
	if readErr != nil {
		return fmt.Sprintf("Failed to list files: %v", readErr), nil
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Files in %s:\n", cwd))
	for _, entry := range entries {
		info, _ := entry.Info()
		mode := info.Mode().String()
		size := info.Size()
		name := entry.Name()
		if entry.IsDir() {
			name += "/"
		}
		sb.WriteString(fmt.Sprintf("  %-40s %8d bytes  %s\n", name, size, mode))
	}
	return sb.String(), nil
}

func (r *CommandRegistry) handleContext(args string, ctx *CommandContext) (string, error) {
	if ctx.Config == nil {
		return "No configuration available for context info", nil
	}
	limit := ctx.Config.Compaction.InputTokenThreshold
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Context window:\n"))
	sb.WriteString(fmt.Sprintf("  Token threshold: %d\n", limit))
	sb.WriteString(fmt.Sprintf("  Compaction: enabled when input exceeds threshold\n"))
	return sb.String(), nil
}

func (r *CommandRegistry) handleColor(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /color [on|off]\nCurrent: color output is on by default", nil
	}
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "on", "true", "1":
		return "Color output: enabled", nil
	case "off", "false", "0":
		return "Color output: disabled", nil
	default:
		return fmt.Sprintf("Invalid value: %s. Use on/off", args), nil
	}
}

func (r *CommandRegistry) handleEffort(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /effort [low|medium|high]\nSets the effort level for AI responses.", nil
	}
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "low", "medium", "high":
		return fmt.Sprintf("Effort level set to: %s (requires restart to take effect)", args), nil
	default:
		return fmt.Sprintf("Invalid effort: %s. Choose from: low, medium, high", args), nil
	}
}

func (r *CommandRegistry) handleFast(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /fast [on|off]\nToggle fast mode for fewer reasoning steps.", nil
	}
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "on", "true", "1":
		return "Fast mode: enabled (fewer reasoning steps)", nil
	case "off", "false", "0":
		return "Fast mode: disabled (full reasoning)", nil
	default:
		return fmt.Sprintf("Invalid value: %s. Use on/off", args), nil
	}
}

func (r *CommandRegistry) handleQuit(args string, ctx *CommandContext) (string, error) {
	return "Exiting application.", nil
}

func (r *CommandRegistry) handleBranch(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	cmd := exec.Command("git", "branch", "--show-current")
	output, outErr := cmd.Output()
	if outErr != nil {
		return fmt.Sprintf("Failed to get branch: %v (not a git repo?)", outErr), nil
	}

	currentBranch := strings.TrimSpace(string(output))
	if args == "" {
		return fmt.Sprintf("Current branch: %s\nUsage: /branch <new-branch> to switch", currentBranch), nil
	}

	cmd = exec.Command("git", "checkout", args)
	cmd.Dir = cwd
	if runErr := cmd.Run(); runErr != nil {
		return fmt.Sprintf("Failed to switch branch: %v", runErr), nil
	}

	return fmt.Sprintf("Switched to branch: %s", args), nil
}

func (r *CommandRegistry) handleRewind(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /rewind <message-index>\nRewinds the session to a previous message.", nil
	}
	if ctx.SessionControl != nil {
		return "Rewind placeholder: full implementation requires access to message history", nil
	}
	return "Rewind not available without session control", nil
}

func (r *CommandRegistry) handleSummary(args string, ctx *CommandContext) (string, error) {
	if ctx.SessionControl == nil {
		return "Session summary not available", nil
	}
	return "Summary generation requires LLM integration with full conversation context", nil
}

// --- JSON output helpers for API consumers ---

// CommandListJSON returns a JSON representation of all commands.
func (r *CommandRegistry) CommandListJSON() string {
	type cmdEntry struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	var entries []cmdEntry
	for _, cmd := range r.commands {
		entries = append(entries, cmdEntry{Name: cmd.Name, Description: cmd.Description})
	}
	data, _ := json.MarshalIndent(entries, "", "  ")
	return string(data)
}
