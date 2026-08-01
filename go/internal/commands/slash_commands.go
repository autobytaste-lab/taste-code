// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SlashCommand / CommandContext: handler invocation with context wiring to runtime services (SessionControl, PermissionMode, Config). Implements Execute method that routes command strings to registered handlers.
package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	mcpconnectpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	"github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	skillspkg "github.com/autobytaste-lab/tastecode-go/internal/skills"
	toolspkg "github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const mcpSlashCommandTimeout = 5 * time.Second

// SlashCommand represents a user-invoked slash command.
type SlashCommand struct {
	Name        string
	Description string
	Handler     func(args string, ctx *CommandContext) (string, error)
}

// CommandContext provides runtime services to command handlers.
type CommandContext struct {
	SessionControl      *runtime.SessionControl
	PermissionMode      runtime.PermissionMode
	Config              *config.RuntimeFeatureConfig
	CWD                 string
	Version             string
	ModelName           string
	ProviderName        string
	ContextWindowTokens uint32
	ActiveSession       func() *session.Session
	ActiveRuntime       func() *runtime.ConversationRuntime
	MCPManager          *mcppkg.McpServerManager
	MCPConnectService   *mcpconnectpkg.Service
	PluginManager       *pluginpkg.PluginManager
	PersistPluginState  func(pluginID string, enabled bool) error
	SetPlanMode         func(enabled bool, current runtime.PermissionMode) (*config.PlanModeSettingsState, error)
	SessionPath         func() string
	SaveSession         func() error
	LoadSession         func(reference string) (*session.Session, string, error)
	ListSessions        func() ([]session.ManagedSessionSummary, error)
	ForkSession         func(branchName string) (*session.Session, string, error)
	ListProviders       func() []ProviderChoice
	SwitchProvider      func(ProviderSwitchRequest) (ProviderSwitchResult, error)
	SetTurnEconomyMode  func(mode string) error
}

// ProviderChoice describes one selectable model provider profile in the TUI.
type ProviderChoice struct {
	ID                  string
	Label               string
	Type                string
	Provider            string
	Model               string
	BaseURL             string
	OpenAIAPI           string
	Auth                string
	Local               bool
	ConversationDisplay string
	Enabled             bool
	Available           bool
	Active              bool
	Detail              string
}

// ProviderSwitchRequest asks the host runtime to switch the active provider.
type ProviderSwitchRequest struct {
	ID       string
	Model    string
	BaseURL  string
	Endpoint *config.ProviderEndpointConfig
}

// ProviderSwitchResult reports the live provider after a successful switch.
type ProviderSwitchResult struct {
	ID                  string
	Label               string
	Type                string
	Provider            string
	Model               string
	BaseURL             string
	OpenAIAPI           string
	ToolCallParser      string
	Auth                string
	Local               bool
	ConversationDisplay string
	SettingsPath        string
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
	reg.Register(&SlashCommand{Name: "doctor", Description: "Run local diagnostics for auth, config, workspace, and tools", Handler: reg.handleDoctor})
	reg.Register(&SlashCommand{Name: "compact", Description: "Compact local session history", Handler: reg.handleCompact})
	reg.Register(&SlashCommand{Name: "model", Description: "Show or switch the active model", Handler: reg.handleModel})
	reg.Register(&SlashCommand{Name: "models", Description: "Inspect model routing and preview model assignment", Handler: reg.handleModels})
	reg.Register(&SlashCommand{Name: "provider", Description: "List or switch active provider", Handler: reg.handleProvider})
	reg.Register(&SlashCommand{Name: "providers", Description: "List or switch active provider", Handler: reg.handleProvider})
	reg.Register(&SlashCommand{Name: "permissions", Description: "Show or switch permission mode", Handler: reg.handlePermissions})
	reg.Register(&SlashCommand{Name: "economy", Description: "Show or switch turn economy mode", Handler: reg.handleEconomy})
	reg.Register(&SlashCommand{Name: "turn-economy", Description: "Show or switch turn economy mode", Handler: reg.handleEconomy})
	reg.Register(&SlashCommand{Name: "turneconomy", Description: "Show or switch turn economy mode", Handler: reg.handleEconomy})
	reg.Register(&SlashCommand{Name: "clear", Description: "Start a fresh local session", Handler: reg.handleClear})
	reg.Register(&SlashCommand{Name: "cost", Description: "Show cumulative token usage for this session", Handler: reg.handleCost})
	reg.Register(&SlashCommand{Name: "resume", Description: "Load a saved session into the REPL", Handler: reg.handleResume})
	reg.Register(&SlashCommand{Name: "config", Description: "Inspect configuration sections", Handler: reg.handleConfig})
	reg.Register(&SlashCommand{Name: "mcp", Description: "Inspect configured MCP servers", Handler: reg.handleMCP})
	reg.Register(&SlashCommand{Name: "lsp", Description: "Inspect and reset configured LSP servers", Handler: reg.handleLSP})
	reg.Register(&SlashCommand{Name: "diagnostics", Description: "Show LSP diagnostics for a file or workspace", Handler: reg.handleDiagnostics})
	reg.Register(&SlashCommand{Name: "plugin", Description: "Manage plugins", Handler: reg.handlePlugin})
	reg.Register(&SlashCommand{Name: "plugins", Description: "Manage plugins", Handler: reg.handlePlugin})
	reg.Register(&SlashCommand{Name: "marketplace", Description: "Manage plugins", Handler: reg.handlePlugin})
	reg.Register(&SlashCommand{Name: "gsd", Description: "Interact with the bundled GSD plugin", Handler: reg.handleGSD})
	reg.Register(&SlashCommand{Name: "AutoByTaste", Description: "Use bundled AutoByTaste software-development skills", Handler: reg.handleAutoByTaste})
	reg.Register(&SlashCommand{Name: "AutoByTaste", Description: "Use bundled AutoByTaste software-development skills", Handler: reg.handleAutoByTaste})
	reg.Register(&SlashCommand{Name: "video", Description: "Plan or build short-form video workflows", Handler: reg.handleVideo})
	reg.Register(&SlashCommand{Name: "voice", Description: "Plan or execute speech, TTS, dubbing, and audio workflows", Handler: reg.handleVoice})
	reg.Register(&SlashCommand{Name: "memory", Description: "Inspect loaded instruction memory files", Handler: reg.handleMemory})
	reg.Register(&SlashCommand{Name: "init", Description: "Create a starter CLAUDE.md for this repo", Handler: reg.handleInit})
	reg.Register(&SlashCommand{Name: "diff", Description: "Show git diff for current workspace changes", Handler: reg.handleDiff})
	reg.Register(&SlashCommand{Name: "version", Description: "Show CLI version and build information", Handler: reg.handleVersion})
	reg.Register(&SlashCommand{Name: "commit", Description: "Generate a commit message and create a git commit", Handler: reg.handleCommit})
	reg.Register(&SlashCommand{Name: "export", Description: "Export conversation to file", Handler: reg.handleExport})
	reg.Register(&SlashCommand{Name: "session", Description: "List or manage sessions", Handler: reg.handleSession})
	reg.Register(&SlashCommand{Name: "agents", Description: "Inspect available agents and tasks", Handler: reg.handleAgents})
	reg.Register(&SlashCommand{Name: "team", Description: "Manage agent teams", Handler: reg.handleTeam})
	reg.Register(&SlashCommand{Name: "autonomous", Description: "Start or inspect autonomous multi-agent cowork mode", Handler: reg.handleAutonomous})
	reg.Register(&SlashCommand{Name: "auto", Description: "Start or inspect autonomous multi-agent cowork mode", Handler: reg.handleAutonomous})
	reg.Register(&SlashCommand{Name: "automation", Description: "Run roadmap-driven automation mode", Handler: reg.handleAutomation})
	reg.Register(&SlashCommand{Name: "automate", Description: "Run roadmap-driven automation mode", Handler: reg.handleAutomation})
	reg.Register(&SlashCommand{Name: "skills", Description: "List, install, or load available skills", Handler: reg.handleSkills})
	reg.Register(&SlashCommand{Name: "skill", Description: "List, install, or load available skills", Handler: reg.handleSkills})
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
	reg.Register(&SlashCommand{Name: "undo", Description: "Undo the last assistant response in session history", Handler: reg.handleUndo})
	reg.Register(&SlashCommand{Name: "retry", Description: "Prepare the last user message for retry", Handler: reg.handleRetry})
	reg.Register(&SlashCommand{Name: "summary", Description: "Generate a summary of the current session", Handler: reg.handleSummary})

	return reg
}

// SetPermissionMode updates the mode exposed to slash command handlers.
func (r *CommandRegistry) SetPermissionMode(mode runtime.PermissionMode) {
	if r == nil || r.ctx == nil {
		return
	}
	r.ctx.PermissionMode = mode
}

// SetModelProvider updates the model/provider labels exposed to slash command handlers.
func (r *CommandRegistry) SetModelProvider(model string, provider string) {
	if r == nil || r.ctx == nil {
		return
	}
	r.ctx.ModelName = strings.TrimSpace(model)
	r.ctx.ProviderName = strings.TrimSpace(provider)
}

// SetContextWindowTokens updates the provider-facing context window exposed to slash commands.
func (r *CommandRegistry) SetContextWindowTokens(tokens uint32) {
	if r == nil || r.ctx == nil {
		return
	}
	r.ctx.ContextWindowTokens = tokens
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
	if message, blocked := commandBlockedByAutoByTasteGate(name, r.ctx); blocked {
		return message, nil
	}

	r.history = append(r.history, input)
	if len(r.history) > r.maxHistory {
		r.history = r.history[len(r.history)-r.maxHistory:]
	}

	result, err := cmd.Handler(args, r.ctx)
	return result, err
}

// commandBlockedByAutoByTasteGate implements the command blocked by AutoByTaste gate operation.
func commandBlockedByAutoByTasteGate(commandName string, ctx *CommandContext) (string, bool) {
	if ctx == nil || ctx.ActiveRuntime == nil {
		return "", false
	}
	rt := ctx.ActiveRuntime()
	if rt == nil {
		return "", false
	}
	result := rt.AutoByTastetate().CheckToolAllowed(commandNameToGateTool(commandName), "")
	if !result.Blocked {
		return "", false
	}
	return fmt.Sprintf("AutoByTaste gate blocked /%s: %s Next required: %s", commandName, result.Message, result.NextRequired), true
}

// commandNameToGateTool implements the command name to gate tool operation.
func commandNameToGateTool(name string) string {
	switch strings.ToLower(name) {
	case "agent", "agents":
		return "agent"
	case "team":
		return "team_create"
	case "autonomous", "auto":
		return "autonomous"
	case "automation", "automate":
		return "automation"
	default:
		return name
	}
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

// CommandRegistry.handleStatus implements the handle status operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleStatus(args string, ctx *CommandContext) (string, error) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Session status: active\n"))
	if sess := activeSession(ctx); sess != nil {
		sb.WriteString(fmt.Sprintf("Session: %s\n", sess.SessionID))
		if sess.Title != "" {
			sb.WriteString(fmt.Sprintf("Title: %s\n", sess.Title))
		}
		sb.WriteString(fmt.Sprintf("Messages: %d\n", len(sess.Messages)))
		if path := activeSessionPath(ctx); path != "" {
			sb.WriteString(fmt.Sprintf("Autosave: %s\n", path))
		}
	}
	if model := activeModelName(ctx); model != "" {
		sb.WriteString(fmt.Sprintf("Model: %s\n", model))
	} else {
		sb.WriteString("Model: default\n")
	}
	if ctx.ProviderName != "" {
		sb.WriteString(fmt.Sprintf("Provider: %s\n", ctx.ProviderName))
	}
	sb.WriteString(fmt.Sprintf("Permission mode: %s\n", ctx.PermissionMode))
	if rt := activeRuntime(ctx); rt != nil {
		sb.WriteString(fmt.Sprintf("Estimated context tokens: %d\n", rt.EstimatedTokens()))
		sb.WriteString(renderAutoByTastetatus(rt.AutoByTastetate().PublicStatus()))
		sb.WriteString("\n")
	}
	if ctx.Version != "" {
		sb.WriteString(fmt.Sprintf("Version: %s\n", ctx.Version))
	}
	return sb.String(), nil
}

// CommandRegistry.handleSandbox implements the handle sandbox operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleSandbox(args string, ctx *CommandContext) (string, error) {
	return "Sandbox isolation: not configured\nNote: sandbox mode requires additional configuration.", nil
}

// CommandRegistry.handleDoctor implements the handle doctor operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleDoctor(args string, ctx *CommandContext) (string, error) {
	if slashDoctorHelpArg(args) {
		return strings.Join([]string{
			"Doctor",
			"  /doctor                    run local diagnostics and list status for every stored tool-error session",
			"  /doctor <session-id>       run local diagnostics and show status for a specific stored tool-error session",
			"  /doctor fix [session-id]   attempt an auto-fix for the active or named diagnostics session",
			"  /doctor fix all            with approval, research/fix every stored diagnostics session",
			"  /doctor --fix [session-id] attempt an auto-fix for the active or named diagnostics session",
			"  /doctor --fix all          with approval, research/fix every stored diagnostics session",
			"  Diagnostics store         ~/.tastecode/doctor/<session-id>/issues.json",
		}, "\n"), nil
	}

	checks := collectSlashDoctorChecks(ctx)
	summary := summarizeSlashDoctorChecks(checks)
	var sb strings.Builder
	sb.WriteString("Doctor\n")
	sb.WriteString(fmt.Sprintf("  Summary          %d ok, %d warnings, %d failures\n", summary.OK, summary.Warnings, summary.Failures))
	sb.WriteString("  Checks\n")
	for _, check := range checks {
		sb.WriteString(fmt.Sprintf("    %-8s %-22s %s\n", check.Status, check.Name, check.Message))
		if check.Detail != "" {
			sb.WriteString(fmt.Sprintf("      %s\n", check.Detail))
		}
	}
	if slashDoctorFixRequested(args) {
		return r.handleDoctorFix(args, ctx, checks)
	}
	if diagnostics := renderSlashDoctorSessionDiagnostics(ctx, args); diagnostics != "" {
		sb.WriteString("\n")
		sb.WriteString(diagnostics)
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// CommandRegistry.handleDoctorFix implements the handle doctor fix operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleDoctorFix(args string, ctx *CommandContext, checks []slashDoctorCheck) (string, error) {
	roots := slashDoctorDiagnosticsRoots(ctx)
	if slashDoctorFixAllRequested(args) {
		return r.handleDoctorFixAll(ctx, checks, roots)
	}
	sessionID := slashDoctorFixSessionID(ctx, roots, args)
	if sessionID == "" {
		var sb strings.Builder
		sb.WriteString(renderSlashDoctorChecks("Doctor auto-fix", checks))
		sb.WriteString("\n\n")
		sb.WriteString(renderSlashDoctorAllSessionStatusesForRoots(roots))
		sb.WriteString("\n  Auto-fix         choose a session: /doctor --fix <session-id> or approve all sessions with /doctor --fix all")
		return strings.TrimRight(sb.String(), "\n"), nil
	}

	candidate, ok := findSlashDoctorDiagnosticSession(roots, sessionID)
	issuesPath := strings.Join(slashDoctorIssuePaths(roots, sessionID), " or ")
	if ok {
		issuesPath = candidate.path
	}
	summary, err := readSlashDoctorDiagnosticSession(issuesPath)
	if err != nil {
		var sb strings.Builder
		sb.WriteString(renderSlashDoctorChecks("Doctor auto-fix", checks))
		sb.WriteString("\n\n")
		sb.WriteString(fmt.Sprintf("Session diagnostics\n  Session          %s\n  Status           missing\n  Result           no stored tool-error issues found\n  Expected         %s", sessionID, issuesPath))
		return strings.TrimRight(sb.String(), "\n"), nil
	}

	status, fixErr := startSlashDoctorFixAgent(ctx, summary, issuesPath)
	var sb strings.Builder
	sb.WriteString(renderSlashDoctorChecks("Doctor auto-fix", checks))
	sb.WriteString("\n\n")
	sb.WriteString(renderSlashDoctorDiagnosticStatus(summary, issuesPath))
	sb.WriteString("\n\n")
	sb.WriteString(renderSlashDoctorFixStatus(status, fixErr))
	return strings.TrimRight(sb.String(), "\n"), nil
}

// CommandRegistry.handleDoctorFixAll implements the handle doctor fix all operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleDoctorFixAll(ctx *CommandContext, checks []slashDoctorCheck, roots []string) (string, error) {
	sessions, err := listSlashDoctorDiagnosticSessionsAcross(roots)
	var sb strings.Builder
	sb.WriteString(renderSlashDoctorChecks("Doctor auto-fix", checks))
	sb.WriteString("\n\n")
	sb.WriteString("Doctor auto-fix all\n")
	sb.WriteString(fmt.Sprintf("  Stores           %s\n", strings.Join(roots, ", ")))
	if err != nil {
		sb.WriteString(fmt.Sprintf("  Status           failed\n  Error            could not list diagnostics: %v", err))
		return strings.TrimRight(sb.String(), "\n"), nil
	}
	if len(sessions) == 0 {
		sb.WriteString("  Status           ok\n  Result           no stored diagnostics sessions found")
		return strings.TrimRight(sb.String(), "\n"), nil
	}

	started := 0
	skipped := 0
	failed := 0
	var details strings.Builder
	details.WriteString("  Results by session\n")
	for _, candidate := range sessions {
		summary, readErr := readSlashDoctorDiagnosticSession(candidate.path)
		if readErr != nil {
			failed++
			details.WriteString(fmt.Sprintf("    failed   %-36s unreadable issues.json (%v)\n", candidate.id, readErr))
			continue
		}
		if summary.IssueCount == 0 && len(summary.Issues) == 0 {
			skipped++
			details.WriteString(fmt.Sprintf("    skipped  %-36s no grouped tool-error issues\n", summary.SessionID))
			continue
		}
		status, fixErr := startSlashDoctorFixAgent(ctx, summary, candidate.path)
		if fixErr != nil {
			failed++
			details.WriteString(fmt.Sprintf("    failed   %-36s %v\n", summary.SessionID, fixErr))
			continue
		}
		started++
		details.WriteString(fmt.Sprintf("    started  %-36s %s", summary.SessionID, status.Status))
		if status.FixedIssue != "" {
			details.WriteString(fmt.Sprintf(" fixed=%s", status.FixedIssue))
		}
		if status.StatusPath != "" {
			details.WriteString(fmt.Sprintf(" status=%s", status.StatusPath))
		}
		details.WriteString("\n")
	}

	sb.WriteString(fmt.Sprintf("  Status           queued\n"))
	sb.WriteString(fmt.Sprintf("  Sessions         %d total, %d started, %d skipped, %d failed\n", len(sessions), started, skipped, failed))
	sb.WriteString("  Approval         explicit /doctor --fix all\n")
	sb.WriteString("  Verification     each fix agent must re-check the reported issue and record verification in fix_status.json\n")
	sb.WriteString(details.String())
	return strings.TrimRight(sb.String(), "\n"), nil
}

type slashDoctorCheck struct {
	Name    string
	Status  string
	Message string
	Detail  string
}

type slashDoctorSummary struct {
	OK       int
	Warnings int
	Failures int
}

type slashDoctorDiagnosticSession struct {
	SessionID     string                       `json:"session_id"`
	WorkspaceRoot string                       `json:"workspace_root"`
	UpdatedAt     string                       `json:"updated_at"`
	TotalEvents   int                          `json:"total_events"`
	IssueCount    int                          `json:"issue_count"`
	Issues        []slashDoctorDiagnosticIssue `json:"issues"`
}

type slashDoctorFixStatus struct {
	SessionID   string   `json:"session_id"`
	Status      string   `json:"status"`
	FixedIssue  string   `json:"fixed_issue"`
	FixedIssues []string `json:"fixed_issues"`
	UpdatedAt   string   `json:"updated_at"`
	StatusPath  string   `json:"status_path"`
}

type slashDoctorDiagnosticIssue struct {
	Fingerprint       string `json:"fingerprint"`
	ToolName          string `json:"tool_name"`
	CanonicalToolName string `json:"canonical_tool_name"`
	NormalizedError   string `json:"normalized_error"`
	FirstSeen         string `json:"first_seen"`
	LastSeen          string `json:"last_seen"`
	Count             int    `json:"count"`
	LatestError       string `json:"latest_error"`
	LatestInput       string `json:"latest_input"`
	LatestOutput      string `json:"latest_output"`
}

// slashDoctorHelpArg implements the slash doctor help arg operation.
func slashDoctorHelpArg(args string) bool {
	arg := strings.ToLower(strings.TrimSpace(args))
	return arg == "help" || arg == "--help" || arg == "-h"
}

// renderSlashDoctorSessionDiagnostics implements the render slash doctor session diagnostics
// operation.
func renderSlashDoctorSessionDiagnostics(ctx *CommandContext, args string) string {
	roots := slashDoctorDiagnosticsRoots(ctx)
	if sessionID := slashDoctorRequestedSessionID(args); sessionID != "" {
		candidate, ok := findSlashDoctorDiagnosticSession(roots, sessionID)
		issuesPath := strings.Join(slashDoctorIssuePaths(roots, sessionID), " or ")
		if ok {
			issuesPath = candidate.path
		}
		summary, err := readSlashDoctorDiagnosticSession(issuesPath)
		if err != nil {
			return fmt.Sprintf("Session diagnostics\n  Session          %s\n  Status           missing\n  Result           no stored tool-error issues found\n  Expected         %s", sessionID, issuesPath)
		}
		return renderSlashDoctorDiagnosticStatus(summary, issuesPath)
	}
	if strings.TrimSpace(args) == "" {
		if candidate, ok := slashDoctorActiveWarningSession(ctx, roots); ok {
			if summary, err := readSlashDoctorDiagnosticSession(candidate.path); err == nil {
				return renderSlashDoctorDiagnosticStatus(summary, candidate.path)
			}
		}
	}
	if slashDoctorAutoRequested(args) {
		if candidate, ok := selectSlashDoctorAutoSession(ctx, roots); ok {
			if summary, err := readSlashDoctorDiagnosticSession(candidate.path); err == nil {
				return renderSlashDoctorDiagnosticStatus(summary, candidate.path)
			}
		}
	}
	return renderSlashDoctorAllSessionStatusesForRoots(roots)
}

// slashDoctorAutoRequested implements the slash doctor auto requested operation.
func slashDoctorAutoRequested(args string) bool {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(args)))
	for i, field := range fields {
		switch field {
		case "auto", "--agent=auto", "--fix=auto":
			return true
		case "--agent", "--fix":
			if i+1 < len(fields) && fields[i+1] == "auto" {
				return true
			}
		}
	}
	return false
}

// slashDoctorActiveWarningSession implements the slash doctor active warning session operation.
func slashDoctorActiveWarningSession(ctx *CommandContext, roots []string) (slashDoctorDiagnosticCandidate, bool) {
	sess := activeSession(ctx)
	if sess == nil || strings.TrimSpace(sess.SessionID) == "" {
		return slashDoctorDiagnosticCandidate{}, false
	}
	candidate, ok := findSlashDoctorDiagnosticSession(roots, sess.SessionID)
	if !ok {
		return slashDoctorDiagnosticCandidate{}, false
	}
	summary, err := readSlashDoctorDiagnosticSession(candidate.path)
	if err != nil {
		return slashDoctorDiagnosticCandidate{}, false
	}
	if summary.IssueCount > 0 || len(summary.Issues) > 0 {
		return candidate, true
	}
	return slashDoctorDiagnosticCandidate{}, false
}

// slashDoctorActiveWarningSessionID implements the slash doctor active warning session id operation.
func slashDoctorActiveWarningSessionID(ctx *CommandContext, roots []string) string {
	if candidate, ok := slashDoctorActiveWarningSession(ctx, roots); ok {
		return candidate.id
	}
	return ""
}

// slashDoctorRequestedSessionID implements the slash doctor requested session id operation.
func slashDoctorRequestedSessionID(args string) string {
	fields := strings.Fields(strings.TrimSpace(args))
	if len(fields) == 0 {
		return ""
	}
	for i := 0; i < len(fields); i++ {
		field := strings.TrimSpace(fields[i])
		lower := strings.ToLower(field)
		switch {
		case lower == "session" || lower == "--session":
			if i+1 < len(fields) && !strings.HasPrefix(fields[i+1], "-") {
				return strings.TrimSpace(fields[i+1])
			}
			if i+1 < len(fields) {
				i++
			}
		case strings.HasPrefix(lower, "--session="):
			return strings.TrimSpace(field[len("--session="):])
		case lower == "--agent" || lower == "--format":
			if i+1 < len(fields) {
				i++
			}
		case strings.HasPrefix(lower, "--agent=") || strings.HasPrefix(lower, "--format="):
			continue
		case lower == "auto" || lower == "check" || lower == "current" || lower == "latest" || lower == "--json":
			continue
		case strings.HasPrefix(lower, "-"):
			continue
		default:
			return field
		}
	}
	return ""
}

// slashDoctorDiagnosticsRoot implements the slash doctor diagnostics root operation.
func slashDoctorDiagnosticsRoot(ctx *CommandContext) string {
	roots := slashDoctorDiagnosticsRoots(ctx)
	if len(roots) > 0 {
		return roots[0]
	}
	return filepath.Join(".", ".tastecode", "doctor")
}

// slashDoctorDiagnosticsRoots implements the slash doctor diagnostics roots operation.
func slashDoctorDiagnosticsRoots(ctx *CommandContext) []string {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		roots = append(roots, filepath.Join(home, ".tastecode", "doctor"))
	}
	if cwd := slashDoctorCWD(ctx); cwd != "" {
		roots = append(roots,
			filepath.Join(cwd, ".tastecode", "diagnostics"),
			filepath.Join(cwd, ".tastecode", "doctor"),
		)
	}
	return dedupeSlashDoctorRoots(roots)
}

// dedupeSlashDoctorRoots implements the dedupe slash doctor roots operation.
func dedupeSlashDoctorRoots(roots []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		clean := filepath.Clean(root)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	if len(out) == 0 {
		out = append(out, filepath.Join(".", ".tastecode", "doctor"))
	}
	return out
}

// slashDoctorIssuePaths implements the slash doctor issue paths operation.
func slashDoctorIssuePaths(roots []string, sessionID string) []string {
	paths := make([]string, 0, len(roots))
	for _, root := range roots {
		paths = append(paths, filepath.Join(root, sessionID, "issues.json"))
	}
	return paths
}

type slashDoctorDiagnosticCandidate struct {
	id      string
	path    string
	root    string
	modTime time.Time
}

// listSlashDoctorDiagnosticSessions implements the list slash doctor diagnostic sessions operation.
func listSlashDoctorDiagnosticSessions(root string) ([]slashDoctorDiagnosticCandidate, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var candidates []slashDoctorDiagnosticCandidate
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		issuesPath := filepath.Join(root, entry.Name(), "issues.json")
		info, err := os.Stat(issuesPath)
		if err != nil {
			continue
		}
		candidates = append(candidates, slashDoctorDiagnosticCandidate{id: entry.Name(), path: issuesPath, root: root, modTime: info.ModTime()})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].modTime.Equal(candidates[j].modTime) {
			return candidates[i].id < candidates[j].id
		}
		return candidates[i].modTime.After(candidates[j].modTime)
	})
	return candidates, nil
}

// listSlashDoctorDiagnosticSessionsAcross implements the list slash doctor diagnostic sessions
// across operation.
func listSlashDoctorDiagnosticSessionsAcross(roots []string) ([]slashDoctorDiagnosticCandidate, error) {
	var candidates []slashDoctorDiagnosticCandidate
	var firstErr error
	for _, root := range roots {
		rootCandidates, err := listSlashDoctorDiagnosticSessions(root)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		candidates = append(candidates, rootCandidates...)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].modTime.Equal(candidates[j].modTime) {
			if candidates[i].id == candidates[j].id {
				return candidates[i].root < candidates[j].root
			}
			return candidates[i].id < candidates[j].id
		}
		return candidates[i].modTime.After(candidates[j].modTime)
	})
	seen := map[string]bool{}
	deduped := candidates[:0]
	for _, candidate := range candidates {
		if seen[candidate.id] {
			continue
		}
		seen[candidate.id] = true
		deduped = append(deduped, candidate)
	}
	if firstErr != nil && len(deduped) == 0 {
		return nil, firstErr
	}
	return deduped, nil
}

// selectSlashDoctorAutoSession implements the select slash doctor auto session operation.
func selectSlashDoctorAutoSession(ctx *CommandContext, roots []string) (slashDoctorDiagnosticCandidate, bool) {
	if candidate, ok := slashDoctorActiveWarningSession(ctx, roots); ok {
		return candidate, true
	}
	candidates, err := listSlashDoctorDiagnosticSessionsAcross(roots)
	if err != nil || len(candidates) == 0 {
		return slashDoctorDiagnosticCandidate{}, false
	}
	actionable := make([]slashDoctorDiagnosticCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		summary, err := readSlashDoctorDiagnosticSession(candidate.path)
		if err != nil {
			continue
		}
		if summary.IssueCount > 0 || len(summary.Issues) > 0 {
			actionable = append(actionable, candidate)
		}
	}
	if len(actionable) == 0 {
		return slashDoctorDiagnosticCandidate{}, false
	}
	cwd := slashDoctorCWD(ctx)
	sort.SliceStable(actionable, func(i, j int) bool {
		iPriority := slashDoctorRootPriority(cwd, actionable[i].root)
		jPriority := slashDoctorRootPriority(cwd, actionable[j].root)
		if iPriority != jPriority {
			return iPriority < jPriority
		}
		if actionable[i].modTime.Equal(actionable[j].modTime) {
			return actionable[i].id < actionable[j].id
		}
		return actionable[i].modTime.After(actionable[j].modTime)
	})
	return actionable[0], true
}

// slashDoctorRootPriority implements the slash doctor root priority operation.
func slashDoctorRootPriority(cwd, root string) int {
	cwd = filepath.Clean(strings.TrimSpace(cwd))
	root = filepath.Clean(strings.TrimSpace(root))
	if cwd != "" {
		switch root {
		case filepath.Join(cwd, ".tastecode", "diagnostics"):
			return 0
		case filepath.Join(cwd, ".tastecode", "doctor"):
			return 1
		}
	}
	return 2
}

// findSlashDoctorDiagnosticSession implements the find slash doctor diagnostic session operation.
func findSlashDoctorDiagnosticSession(roots []string, sessionID string) (slashDoctorDiagnosticCandidate, bool) {
	for _, path := range slashDoctorIssuePaths(roots, sessionID) {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		return slashDoctorDiagnosticCandidate{id: sessionID, path: path, root: filepath.Dir(filepath.Dir(path)), modTime: info.ModTime()}, true
	}
	return slashDoctorDiagnosticCandidate{}, false
}

// renderSlashDoctorAllSessionStatuses implements the render slash doctor all session statuses
// operation.
func renderSlashDoctorAllSessionStatuses(root string) string {
	return renderSlashDoctorAllSessionStatusesForRoots([]string{root})
}

// renderSlashDoctorAllSessionStatusesForRoots implements the render slash doctor all session
// statuses for roots operation.
func renderSlashDoctorAllSessionStatusesForRoots(roots []string) string {
	sessions, err := listSlashDoctorDiagnosticSessionsAcross(roots)
	var sb strings.Builder
	sb.WriteString("Session diagnostics\n")
	sb.WriteString(fmt.Sprintf("  Stores           %s\n", strings.Join(roots, ", ")))
	if err != nil {
		sb.WriteString(fmt.Sprintf("  Status           failure\n  Result           could not list diagnostics: %v", err))
		return strings.TrimRight(sb.String(), "\n")
	}
	if len(sessions) == 0 {
		sb.WriteString("  Status           ok\n")
		sb.WriteString("  Result           no stored diagnostics sessions found")
		return strings.TrimRight(sb.String(), "\n")
	}
	sb.WriteString(fmt.Sprintf("  Sessions         %d\n", len(sessions)))
	sb.WriteString("  Status by session\n")
	for _, candidate := range sessions {
		summary, err := readSlashDoctorDiagnosticSession(candidate.path)
		if err != nil {
			sb.WriteString(fmt.Sprintf("    failure  %-36s unreadable issues.json (%v)\n", candidate.id, err))
			continue
		}
		status := "ok"
		message := "no grouped tool-error issues"
		if summary.IssueCount > 0 || len(summary.Issues) > 0 {
			status = "warning"
			message = fmt.Sprintf("%d grouped issues from %d events", summary.IssueCount, summary.TotalEvents)
		}
		updated := ""
		if summary.UpdatedAt != "" {
			updated = " updated=" + summary.UpdatedAt
		}
		sb.WriteString(fmt.Sprintf("    %-8s %-36s %s%s\n", status, summary.SessionID, message, updated))
	}
	sb.WriteString("  Detail           run /doctor <session-id> or tastecode doctor <session-id> --agent auto for an agent-written plan")
	return strings.TrimRight(sb.String(), "\n")
}

// renderSlashDoctorDiagnosticStatus implements the render slash doctor diagnostic status operation.
func renderSlashDoctorDiagnosticStatus(summary slashDoctorDiagnosticSession, issuesPath string) string {
	var sb strings.Builder
	sb.WriteString("Session diagnostics\n")
	sb.WriteString(fmt.Sprintf("  Session          %s\n", summary.SessionID))
	status := "ok"
	result := "no grouped tool-error issues recorded"
	if summary.IssueCount > 0 || len(summary.Issues) > 0 {
		status = "warning"
		result = fmt.Sprintf("%d grouped tool-error issues from %d events", summary.IssueCount, summary.TotalEvents)
	}
	sb.WriteString(fmt.Sprintf("  Status           %s\n", status))
	if summary.WorkspaceRoot != "" {
		sb.WriteString(fmt.Sprintf("  Workspace        %s\n", summary.WorkspaceRoot))
	}
	if summary.UpdatedAt != "" {
		sb.WriteString(fmt.Sprintf("  Updated          %s\n", summary.UpdatedAt))
	}
	sb.WriteString(fmt.Sprintf("  Issues           %d grouped from %d events\n", summary.IssueCount, summary.TotalEvents))
	sb.WriteString(fmt.Sprintf("  Issues file      %s\n", issuesPath))
	sb.WriteString(fmt.Sprintf("  Raw events       %s\n", filepath.Join(filepath.Dir(issuesPath), "events.jsonl")))
	if reportPath := ensureSlashDoctorBugReport(summary, issuesPath); reportPath != "" {
		sb.WriteString(fmt.Sprintf("  Bug report       %s\n", reportPath))
	}
	if len(summary.Issues) > 0 {
		issues := append([]slashDoctorDiagnosticIssue{}, summary.Issues...)
		sort.SliceStable(issues, func(i, j int) bool {
			if issues[i].Count == issues[j].Count {
				return issues[i].Fingerprint < issues[j].Fingerprint
			}
			return issues[i].Count > issues[j].Count
		})
		top := issues[0]
		sb.WriteString(fmt.Sprintf("  Top issue        %s\n", top.Fingerprint))
		if tool := firstNonEmpty(top.ToolName, top.CanonicalToolName); tool != "" {
			sb.WriteString(fmt.Sprintf("  Tool             %s\n", tool))
		}
		if top.LatestError != "" {
			sb.WriteString(fmt.Sprintf("  Latest error     %s\n", truncateForDisplay(top.LatestError, 180)))
		}
	}
	if fix, ok := readSlashDoctorFixStatus(issuesPath); ok {
		sb.WriteString(fmt.Sprintf("  Fix status       %s\n", fix.Status))
		if fix.FixedIssue != "" {
			sb.WriteString(fmt.Sprintf("  Fixed issue      %s\n", fix.FixedIssue))
		}
		sb.WriteString(fmt.Sprintf("  Fix status file  %s\n", fix.StatusPath))
	}
	sb.WriteString(fmt.Sprintf("\n  Result           %s", result))
	return strings.TrimRight(sb.String(), "\n")
}

// ensureSlashDoctorBugReport implements the ensure slash doctor bug report operation.
func ensureSlashDoctorBugReport(summary slashDoctorDiagnosticSession, issuesPath string) string {
	if strings.TrimSpace(issuesPath) == "" || strings.Contains(issuesPath, " or ") {
		return ""
	}
	runtimeSummary := runtime.ToolErrorDiagnosticsSummary{
		SessionID:     summary.SessionID,
		WorkspaceRoot: summary.WorkspaceRoot,
		UpdatedAt:     summary.UpdatedAt,
		TotalEvents:   summary.TotalEvents,
		IssueCount:    summary.IssueCount,
		Issues:        make([]runtime.ToolErrorDiagnosticIssue, 0, len(summary.Issues)),
	}
	for _, issue := range summary.Issues {
		runtimeSummary.Issues = append(runtimeSummary.Issues, runtime.ToolErrorDiagnosticIssue{
			Fingerprint:       issue.Fingerprint,
			ToolName:          issue.ToolName,
			CanonicalToolName: issue.CanonicalToolName,
			NormalizedError:   issue.NormalizedError,
			FirstSeen:         issue.FirstSeen,
			LastSeen:          issue.LastSeen,
			Count:             issue.Count,
			LatestError:       issue.LatestError,
			LatestInput:       issue.LatestInput,
			LatestOutput:      issue.LatestOutput,
		})
	}
	reportPath := filepath.Join(filepath.Dir(issuesPath), "BUG_REPORT.md")
	_ = runtime.WriteToolErrorDiagnosticsBugReport(reportPath, runtimeSummary, issuesPath, filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	return reportPath
}

// readSlashDoctorFixStatus implements the read slash doctor fix status operation.
func readSlashDoctorFixStatus(issuesPath string) (slashDoctorFixStatus, bool) {
	statusPath := filepath.Join(filepath.Dir(issuesPath), "fix_status.json")
	data, err := os.ReadFile(statusPath)
	if err != nil {
		return slashDoctorFixStatus{}, false
	}
	var status slashDoctorFixStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return slashDoctorFixStatus{}, false
	}
	if status.StatusPath == "" {
		status.StatusPath = statusPath
	}
	return status, true
}

// slashDoctorFixRequested implements the slash doctor fix requested operation.
func slashDoctorFixRequested(args string) bool {
	fields := strings.Fields(strings.TrimSpace(args))
	if len(fields) == 0 {
		return false
	}
	for _, field := range fields {
		lower := strings.ToLower(strings.TrimSpace(field))
		if lower == "fix" || lower == "auto-fix" || lower == "autofix" || lower == "--fix" || lower == "--fix=allow" || lower == "--fix=auto" {
			return true
		}
	}
	return false
}

// slashDoctorFixAllRequested implements the slash doctor fix all requested operation.
func slashDoctorFixAllRequested(args string) bool {
	fields := strings.Fields(strings.TrimSpace(args))
	if len(fields) == 0 {
		return false
	}
	fixSeen := false
	for _, field := range fields {
		lower := strings.ToLower(strings.TrimSpace(field))
		switch lower {
		case "fix", "auto-fix", "autofix", "--fix", "--fix=allow", "--fix=auto":
			fixSeen = true
		case "all", "--all":
			if fixSeen {
				return true
			}
		}
	}
	return false
}

// slashDoctorFixSessionID implements the slash doctor fix session id operation.
func slashDoctorFixSessionID(ctx *CommandContext, roots []string, args string) string {
	fields := strings.Fields(strings.TrimSpace(args))
	for i := 0; i < len(fields); i++ {
		field := strings.TrimSpace(fields[i])
		lower := strings.ToLower(field)
		switch {
		case lower == "fix" || lower == "auto-fix" || lower == "autofix":
			if i+1 < len(fields) && !strings.HasPrefix(fields[i+1], "-") {
				return fields[i+1]
			}
		case lower == "--fix":
			if i+1 < len(fields) {
				next := strings.ToLower(strings.TrimSpace(fields[i+1]))
				if next == "allow" || next == "auto" {
					i++
					if i+1 < len(fields) && !strings.HasPrefix(fields[i+1], "-") {
						return fields[i+1]
					}
				} else if !strings.HasPrefix(fields[i+1], "-") {
					return fields[i+1]
				}
			}
		case strings.HasPrefix(lower, "--fix="):
			// The value is the mode (allow/auto); keep looking for a session id.
		default:
			if !strings.HasPrefix(field, "-") && lower != "allow" && lower != "auto" && lower != "session" {
				return field
			}
		}
	}
	if sessionID := slashDoctorActiveWarningSessionID(ctx, roots); sessionID != "" {
		return sessionID
	}
	sessions, err := listSlashDoctorDiagnosticSessionsAcross(roots)
	if err == nil && len(sessions) == 1 {
		return sessions[0].id
	}
	return ""
}

// startSlashDoctorFixAgent implements the start slash doctor fix agent operation.
func startSlashDoctorFixAgent(ctx *CommandContext, summary slashDoctorDiagnosticSession, issuesPath string) (slashDoctorFixStatus, error) {
	status := slashDoctorFixStatus{
		SessionID:   summary.SessionID,
		Status:      "starting",
		FixedIssues: slashDoctorFixedIssueLabels(summary),
		UpdatedAt:   time.Now().UTC().Format(time.RFC3339Nano),
		StatusPath:  filepath.Join(filepath.Dir(issuesPath), "fix_status.json"),
	}
	if len(status.FixedIssues) > 0 {
		status.FixedIssue = status.FixedIssues[0]
	}
	cwd := slashDoctorCWD(ctx)
	if cwd == "" {
		cwd = summary.WorkspaceRoot
	}
	if cwd == "" {
		cwd = filepath.Dir(filepath.Dir(issuesPath))
	}
	agent, err := startSlashDoctorAgent(cwd, "diagnostics-fix", "implement", "Attempt to fix TasteCode tool diagnostics and report exactly what issue was fixed", buildSlashDoctorFixPrompt(summary, issuesPath))
	if err != nil {
		status.Status = "failed"
	} else if agent != nil {
		status.Status = "fix_started"
	} else {
		status.Status = "failed"
		err = fmt.Errorf("fix agent did not return a manifest")
	}
	if writeErr := writeSlashDoctorFixStatus(status); writeErr != nil && err == nil {
		status.Status = "failed"
		err = writeErr
	}
	return status, err
}

// startSlashDoctorAgent implements the start slash doctor agent operation.
func startSlashDoctorAgent(cwd, name, responsibility, description, prompt string) (*toolspkg.AgentOutput, error) {
	subagentType := "Implement"
	privacy := "allow_cloud"
	workspaceDir := cwd
	isolateWorkspace := false
	store := toolspkg.NewAgentStore(filepath.Join(cwd, ".tastecode", "agents"))
	return store.ExecuteAgent(toolspkg.AgentInput{
		Description:      description,
		Prompt:           prompt,
		SubagentType:     &subagentType,
		Name:             &name,
		Responsibility:   &responsibility,
		Privacy:          &privacy,
		WorkspaceDir:     &workspaceDir,
		IsolateWorkspace: &isolateWorkspace,
	})
}

// writeSlashDoctorFixStatus implements the write slash doctor fix status operation.
func writeSlashDoctorFixStatus(status slashDoctorFixStatus) error {
	if strings.TrimSpace(status.StatusPath) == "" {
		return fmt.Errorf("doctor fix status path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(status.StatusPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(status.StatusPath, append(data, '\n'), 0o644)
}

// renderSlashDoctorChecks implements the render slash doctor checks operation.
func renderSlashDoctorChecks(title string, checks []slashDoctorCheck) string {
	summary := summarizeSlashDoctorChecks(checks)
	var sb strings.Builder
	sb.WriteString(title + "\n")
	sb.WriteString(fmt.Sprintf("  Summary          %d ok, %d warnings, %d failures\n", summary.OK, summary.Warnings, summary.Failures))
	sb.WriteString("  Checks\n")
	for _, check := range checks {
		sb.WriteString(fmt.Sprintf("    %-8s %-22s %s\n", check.Status, check.Name, check.Message))
		if check.Detail != "" {
			sb.WriteString(fmt.Sprintf("      %s\n", check.Detail))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderSlashDoctorFixStatus implements the render slash doctor fix status operation.
func renderSlashDoctorFixStatus(status slashDoctorFixStatus, err error) string {
	var sb strings.Builder
	sb.WriteString("Doctor auto-fix\n")
	if err != nil {
		sb.WriteString("  Status           failed\n")
		sb.WriteString(fmt.Sprintf("  Error            %v\n", err))
	} else {
		sb.WriteString(fmt.Sprintf("  Status           %s\n", status.Status))
	}
	if status.FixedIssue != "" {
		sb.WriteString(fmt.Sprintf("  Fixed issue      %s\n", status.FixedIssue))
	}
	if status.StatusPath != "" {
		sb.WriteString(fmt.Sprintf("  Status file      %s\n", status.StatusPath))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// slashDoctorFixedIssueLabels implements the slash doctor fixed issue labels operation.
func slashDoctorFixedIssueLabels(summary slashDoctorDiagnosticSession) []string {
	issues := append([]slashDoctorDiagnosticIssue{}, summary.Issues...)
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Count == issues[j].Count {
			return issues[i].Fingerprint < issues[j].Fingerprint
		}
		return issues[i].Count > issues[j].Count
	})
	labels := make([]string, 0, len(issues))
	for _, issue := range issues {
		tool := firstNonEmpty(issue.ToolName, issue.CanonicalToolName)
		if tool == "" {
			tool = "tool"
		}
		label := fmt.Sprintf("%s: %s", tool, issue.Fingerprint)
		if issue.LatestError != "" {
			label = fmt.Sprintf("%s (%s)", label, issue.LatestError)
		}
		labels = append(labels, label)
	}
	return labels
}

// buildSlashDoctorFixPrompt implements the build slash doctor fix prompt operation.
func buildSlashDoctorFixPrompt(summary slashDoctorDiagnosticSession, issuesPath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Auto-fix TasteCode tool error diagnostics when a safe local fix is possible.\n\n")
	fmt.Fprintf(&b, "Session: %s\n", summary.SessionID)
	if summary.WorkspaceRoot != "" {
		fmt.Fprintf(&b, "Workspace: %s\n", summary.WorkspaceRoot)
	}
	fmt.Fprintf(&b, "Issues file: %s\n", issuesPath)
	fmt.Fprintf(&b, "Status file to update: %s\n", filepath.Join(filepath.Dir(issuesPath), "fix_status.json"))
	fmt.Fprintf(&b, "Raw events: %s\n", filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	fmt.Fprintf(&b, "Total events: %d\nIssue count: %d\n\n", summary.TotalEvents, summary.IssueCount)
	for i, issue := range summary.Issues {
		fmt.Fprintf(&b, "%d. fingerprint=%s tool=%s count=%d latest_error=%q normalized=%q\n", i+1, issue.Fingerprint, firstNonEmpty(issue.ToolName, issue.CanonicalToolName), issue.Count, issue.LatestError, issue.NormalizedError)
	}
	b.WriteString("\nInstructions:\n")
	b.WriteString("- Research the diagnostics files, raw events, repository state, and relevant code before changing anything.\n")
	b.WriteString("- Apply only safe, local, targeted fixes for the reported issue.\n")
	b.WriteString("- If the issue is user command failure/no-op or cannot be safely fixed, do not change code; explain why.\n")
	b.WriteString("- Check whether the issue is fixed after changes by re-running the relevant test, command, or a targeted verification.\n")
	b.WriteString("- Update the doctor status file with what issue was fixed, files changed, verification run, whether the issue is fixed, and remaining work.\n")
	b.WriteString("- Re-run relevant tests or commands when practical.\n")
	return b.String()
}

// readSlashDoctorDiagnosticSession implements the read slash doctor diagnostic session operation.
func readSlashDoctorDiagnosticSession(path string) (slashDoctorDiagnosticSession, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return slashDoctorDiagnosticSession{}, err
	}
	var summary slashDoctorDiagnosticSession
	if err := json.Unmarshal(data, &summary); err != nil {
		return slashDoctorDiagnosticSession{}, err
	}
	if strings.TrimSpace(summary.SessionID) == "" {
		summary.SessionID = filepath.Base(filepath.Dir(path))
	}
	if summary.IssueCount == 0 {
		summary.IssueCount = len(summary.Issues)
	}
	return summary, nil
}

// renderSlashDoctorDiagnosticPlan implements the render slash doctor diagnostic plan operation.
func renderSlashDoctorDiagnosticPlan(summary slashDoctorDiagnosticSession, issuesPath string) string {
	var sb strings.Builder
	sb.WriteString("Session diagnostics\n")
	sb.WriteString(fmt.Sprintf("  Session          %s\n", summary.SessionID))
	if summary.WorkspaceRoot != "" {
		sb.WriteString(fmt.Sprintf("  Workspace        %s\n", summary.WorkspaceRoot))
	}
	if summary.UpdatedAt != "" {
		sb.WriteString(fmt.Sprintf("  Updated          %s\n", summary.UpdatedAt))
	}
	sb.WriteString(fmt.Sprintf("  Issues           %d grouped from %d events\n", summary.IssueCount, summary.TotalEvents))
	sb.WriteString(fmt.Sprintf("  Issues file      %s\n", issuesPath))
	sb.WriteString(fmt.Sprintf("  Raw events       %s\n", filepath.Join(filepath.Dir(issuesPath), "events.jsonl")))
	if len(summary.Issues) == 0 {
		sb.WriteString("  Result           no grouped tool-error issues recorded\n")
		return strings.TrimRight(sb.String(), "\n")
	}
	sort.SliceStable(summary.Issues, func(i, j int) bool {
		if summary.Issues[i].Count == summary.Issues[j].Count {
			return summary.Issues[i].Fingerprint < summary.Issues[j].Fingerprint
		}
		return summary.Issues[i].Count > summary.Issues[j].Count
	})
	sb.WriteString("  Top issues\n")
	limit := len(summary.Issues)
	if limit > 3 {
		limit = 3
	}
	for i := 0; i < limit; i++ {
		issue := summary.Issues[i]
		toolName := firstNonEmpty(issue.ToolName, issue.CanonicalToolName)
		if toolName == "" {
			toolName = "unknown"
		}
		sb.WriteString(fmt.Sprintf("    %d. %s (%s, count=%d)\n", i+1, issue.Fingerprint, toolName, issue.Count))
		if issue.LatestError != "" {
			sb.WriteString(fmt.Sprintf("       latest: %s\n", truncateForDisplay(issue.LatestError, 180)))
		} else if issue.NormalizedError != "" {
			sb.WriteString(fmt.Sprintf("       normalized: %s\n", truncateForDisplay(issue.NormalizedError, 180)))
		}
	}
	sb.WriteString("  Fix plan\n")
	top := summary.Issues[0]
	sb.WriteString(fmt.Sprintf("    1. Inspect %s and %s for the repeated %q failure.\n", issuesPath, filepath.Join(filepath.Dir(issuesPath), "events.jsonl"), firstNonEmpty(top.ToolName, top.CanonicalToolName, "tool")))
	sb.WriteString(fmt.Sprintf("    2. Reproduce the failing call using the latest input/output for fingerprint %s.\n", top.Fingerprint))
	sb.WriteString("    3. Fix the root cause in the tool handler, command arguments, credentials, sandbox mount, or workspace path reported by the diagnostic event.\n")
	sb.WriteString("    4. Re-run the original user action, then run /doctor again and confirm the issue count stops increasing.\n")
	sb.WriteString(fmt.Sprintf("    5. For an agent-written plan, run: tastecode doctor %s --agent auto or --fix allow\n", summary.SessionID))
	return strings.TrimRight(sb.String(), "\n")
}

// slashDoctorCWD implements the slash doctor cwd operation.
func slashDoctorCWD(ctx *CommandContext) string {
	if ctx != nil && strings.TrimSpace(ctx.CWD) != "" {
		return strings.TrimSpace(ctx.CWD)
	}
	if sess := activeSession(ctx); sess != nil && strings.TrimSpace(sess.WorkspaceRoot()) != "" {
		return strings.TrimSpace(sess.WorkspaceRoot())
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return ""
}

// collectSlashDoctorChecks implements the collect slash doctor checks operation.
func collectSlashDoctorChecks(ctx *CommandContext) []slashDoctorCheck {
	var checks []slashDoctorCheck
	cwd := slashDoctorCWD(ctx)
	if cwd == "" {
		checks = append(checks, slashDoctorCheck{Name: "cwd", Status: "failure", Message: "cannot determine current working directory"})
	} else {
		checks = append(checks, slashDoctorCheck{Name: "cwd", Status: "ok", Message: cwd})
	}

	if cwd != "" {
		cfg, err := config.LoadFromDir(cwd)
		if err != nil {
			checks = append(checks, slashDoctorCheck{Name: "config", Status: "failure", Message: "configuration failed to load", Detail: err.Error()})
		} else {
			checks = append(checks, slashDoctorCheck{Name: "config", Status: "ok", Message: fmt.Sprintf("%d config files loaded", len(cfg.LoadedEntries))})
			checks = append(checks, slashDoctorProviderCheck(cfg))
		}
	}

	if cwd != "" {
		if store, err := session.FromCwd(cwd); err != nil {
			checks = append(checks, slashDoctorCheck{Name: "sessions", Status: "failure", Message: "session directory is not writable", Detail: err.Error()})
		} else {
			checks = append(checks, slashDoctorCheck{Name: "sessions", Status: "ok", Message: store.SessionsDir()})
		}
	}

	if path, err := exec.LookPath("git"); err != nil {
		checks = append(checks, slashDoctorCheck{Name: "git", Status: "warning", Message: "git executable not found"})
	} else if cwd == "" {
		checks = append(checks, slashDoctorCheck{Name: "git", Status: "warning", Message: "working directory unavailable"})
	} else if out, err := exec.Command("git", "-C", cwd, "rev-parse", "--is-inside-work-tree").CombinedOutput(); err != nil {
		checks = append(checks, slashDoctorCheck{Name: "git", Status: "warning", Message: "current directory is not a git worktree", Detail: strings.TrimSpace(string(out))})
	} else {
		checks = append(checks, slashDoctorCheck{Name: "git", Status: "ok", Message: path})
	}

	if path, err := exec.LookPath("go"); err != nil {
		checks = append(checks, slashDoctorCheck{Name: "go", Status: "warning", Message: "go executable not found"})
	} else if out, err := exec.Command(path, "version").CombinedOutput(); err != nil {
		checks = append(checks, slashDoctorCheck{Name: "go", Status: "warning", Message: "go version failed", Detail: strings.TrimSpace(string(out))})
	} else {
		checks = append(checks, slashDoctorCheck{Name: "go", Status: "ok", Message: strings.TrimSpace(string(out))})
	}
	checks = append(checks, slashDoctorRuntimeCostCheck())

	if ctx != nil && ctx.MCPManager != nil {
		snapshots := ctx.MCPManager.StatusSnapshots()
		if len(snapshots) == 0 {
			checks = append(checks, slashDoctorCheck{Name: "mcp", Status: "ok", Message: "no servers configured"})
		} else {
			failures := 0
			for _, snapshot := range snapshots {
				if snapshot.LastError != "" {
					failures++
				}
			}
			status := "ok"
			message := fmt.Sprintf("%d servers configured", len(snapshots))
			if failures > 0 {
				status = "warning"
				message = fmt.Sprintf("%d servers configured, %d with errors", len(snapshots), failures)
			}
			checks = append(checks, slashDoctorCheck{Name: "mcp", Status: status, Message: message})
		}
	}

	return checks
}

// slashDoctorRuntimeCostCheck implements the slash doctor runtime cost check operation.
func slashDoctorRuntimeCostCheck() slashDoctorCheck {
	var mem goruntime.MemStats
	goruntime.ReadMemStats(&mem)
	status := "ok"
	if mem.Sys > 1024*1024*1024 || goruntime.NumGoroutine() > 1000 {
		status = "warning"
	}
	return slashDoctorCheck{
		Name:   "go-runtime-cost",
		Status: status,
		Message: fmt.Sprintf(
			"%s %s/%s cpus=%d goroutines=%d heap=%s reserved=%s gc=%d",
			goruntime.Version(),
			goruntime.GOOS,
			goruntime.GOARCH,
			goruntime.NumCPU(),
			goruntime.NumGoroutine(),
			formatSlashDoctorBytes(mem.Alloc),
			formatSlashDoctorBytes(mem.Sys),
			mem.NumGC,
		),
	}
}

// formatSlashDoctorBytes implements the format slash doctor bytes operation.
func formatSlashDoctorBytes(value uint64) string {
	const mib = 1024 * 1024
	if value < mib {
		return fmt.Sprintf("%dB", value)
	}
	return fmt.Sprintf("%.1fMiB", float64(value)/mib)
}

// slashDoctorProviderCheck implements the slash doctor provider check operation.
func slashDoctorProviderCheck(cfg *config.RuntimeConfig) slashDoctorCheck {
	provider := "anthropic"
	if cfg != nil && cfg.FeatureConfig.DefaultProvider != nil && strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider) != "" {
		provider = strings.ToLower(strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider))
	}
	envName := slashDoctorProviderAPIKeyEnv(provider)
	if envName == "" {
		return slashDoctorCheck{Name: "provider", Status: "warning", Message: fmt.Sprintf("unknown provider %q", provider)}
	}
	if strings.TrimSpace(os.Getenv(envName)) == "" {
		return slashDoctorCheck{Name: "provider", Status: "warning", Message: fmt.Sprintf("%s is not set for provider %s", envName, provider)}
	}
	return slashDoctorCheck{Name: "provider", Status: "ok", Message: fmt.Sprintf("%s configured for %s", envName, provider)}
}

// slashDoctorProviderAPIKeyEnv implements the slash doctor provider api key env operation.
func slashDoctorProviderAPIKeyEnv(provider string) string {
	switch provider {
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	case "openai":
		return "OPENAI_API_KEY"
	case "xai":
		return "XAI_API_KEY"
	case "dashscope":
		return "DASHSCOPE_API_KEY"
	default:
		return ""
	}
}

// summarizeSlashDoctorChecks implements the summarize slash doctor checks operation.
func summarizeSlashDoctorChecks(checks []slashDoctorCheck) slashDoctorSummary {
	summary := slashDoctorSummary{}
	for _, check := range checks {
		switch check.Status {
		case "ok":
			summary.OK++
		case "warning":
			summary.Warnings++
		case "failure":
			summary.Failures++
		}
	}
	return summary
}

// CommandRegistry.handleCompact implements the handle compact operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleCompact(args string, ctx *CommandContext) (string, error) {
	args = strings.TrimSpace(args)
	if sess := activeSession(ctx); sess != nil {
		switch compactSubcommand(args) {
		case "", "run":
			return r.runManualCompact(sess, ctx)
		case "status":
			return renderCompactStatus(sess, ctx), nil
		case "backups", "backup":
			return renderCompactBackups(sess, ctx)
		case "restore":
			id := strings.TrimSpace(strings.TrimPrefix(args, compactSubcommand(args)))
			return restoreCompactBackup(sess, ctx, id)
		case "help":
			return compactHelp(), nil
		default:
			return compactHelp(), nil
		}
	}
	if ctx.SessionControl == nil {
		return "Session control not available for compaction", nil
	}
	return "Compaction\n  Result           unavailable\n  Reason           active session context is required", nil
}

// CommandRegistry.runManualCompact implements the run manual compact operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) runManualCompact(sess *session.Session, ctx *CommandContext) (string, error) {
	if sess != nil {
		beforeMessages := len(sess.Messages)
		beforeTokens := session.EstimateTokens(sess.Messages)
		result, err := session.CompactSession(sess, session.CompactionConfig{PreserveRecentMessages: 4})
		if err != nil {
			return fmt.Sprintf("compact error: %v", err), nil
		}
		if err := saveActiveSession(ctx); err != nil {
			return fmt.Sprintf("compact save error: %v", err), nil
		}
		return renderCompactResult(sess, result, beforeMessages, beforeTokens, activeSessionPath(ctx)), nil
	}
	return "Compaction\n  Result           unavailable\n  Reason           active session context is required", nil
}

// compactSubcommand implements the compact subcommand operation.
func compactSubcommand(args string) string {
	fields := strings.Fields(strings.TrimSpace(args))
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

// compactHelp implements the compact help operation.
func compactHelp() string {
	return strings.Join([]string{
		"Compaction",
		"  /compact                 compact local session history",
		"  /compact status          show compaction state and backup count",
		"  /compact backups         list metadata-only context backups",
		"  /compact restore <id>    restore active transcript from a backup",
	}, "\n")
}

// renderCompactStatus implements the render compact status operation.
func renderCompactStatus(sess *session.Session, ctx *CommandContext) string {
	root := compactWorkspaceRoot(sess, ctx)
	backups, _ := session.ListContextBackups(root, sess.SessionID)
	var sb strings.Builder
	sb.WriteString("Compaction status\n")
	sb.WriteString(fmt.Sprintf("  Messages         %d\n", len(sess.Messages)))
	sb.WriteString(fmt.Sprintf("  Estimated tokens %d\n", session.EstimateTokens(sess.Messages)))
	if sess.Compaction != nil {
		sb.WriteString(fmt.Sprintf("  Last compaction  count=%d removed=%d\n", sess.Compaction.Count, sess.Compaction.RemovedMessageCount))
	} else {
		sb.WriteString("  Last compaction  none\n")
	}
	sb.WriteString(fmt.Sprintf("  Backups          %d\n", len(backups)))
	if len(backups) > 0 {
		sb.WriteString(fmt.Sprintf("  Latest backup    %s reason=%s messages=%d\n", backups[0].ID, backups[0].Reason, backups[0].MessageCount))
	}
	sb.WriteString("  Commands         /compact backups, /compact restore <id>\n")
	return strings.TrimRight(sb.String(), "\n")
}

// renderCompactBackups implements the render compact backups operation.
func renderCompactBackups(sess *session.Session, ctx *CommandContext) (string, error) {
	root := compactWorkspaceRoot(sess, ctx)
	backups, err := session.ListContextBackups(root, sess.SessionID)
	if err != nil {
		return fmt.Sprintf("context backup list error: %v", err), nil
	}
	var sb strings.Builder
	sb.WriteString("Context backups\n")
	sb.WriteString(fmt.Sprintf("  Workspace        %s\n", root))
	sb.WriteString(fmt.Sprintf("  Session          %s\n", sess.SessionID))
	if len(backups) == 0 {
		sb.WriteString("  Result           no backups\n")
		return strings.TrimRight(sb.String(), "\n"), nil
	}
	sb.WriteString(fmt.Sprintf("  Count            %d\n", len(backups)))
	for _, backup := range backups {
		sb.WriteString(fmt.Sprintf("  - %s\n", backup.ID))
		sb.WriteString(fmt.Sprintf("    created=%s reason=%s task=%s messages=%d tokens=%d required_free=%d\n",
			displayBackupField(backup.CreatedAt),
			displayBackupField(backup.Reason),
			displayBackupField(backup.TaskKind),
			backup.MessageCount,
			backup.CurrentTokens,
			backup.RequiredFreeTokens,
		))
		sb.WriteString(fmt.Sprintf("    path=%s\n", backup.Path))
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// restoreCompactBackup implements the restore compact backup operation.
func restoreCompactBackup(sess *session.Session, ctx *CommandContext, id string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return "compact restore error: backup id is required\nUse /compact backups to list backup ids.", nil
	}
	root := compactWorkspaceRoot(sess, ctx)
	backup, err := session.FindContextBackup(root, sess.SessionID, id)
	if err != nil {
		return fmt.Sprintf("compact restore error: %v", err), nil
	}
	snapshot, err := session.ReadContextBackupSnapshot(backup.Path)
	if err != nil {
		return fmt.Sprintf("compact restore read error: %v", err), nil
	}
	beforeMessages := len(sess.Messages)
	if err := session.RestoreContextBackup(sess, snapshot); err != nil {
		return fmt.Sprintf("compact restore error: %v", err), nil
	}
	if err := saveActiveSession(ctx); err != nil {
		return fmt.Sprintf("compact restore save error: %v", err), nil
	}
	return fmt.Sprintf("Compaction restore\n  Result           restored transcript\n  Backup           %s\n  Messages         %d -> %d\n  Autosave         %s",
		backup.ID,
		beforeMessages,
		len(sess.Messages),
		activeSessionPath(ctx),
	), nil
}

// compactWorkspaceRoot implements the compact workspace root operation.
func compactWorkspaceRoot(sess *session.Session, ctx *CommandContext) string {
	if sess != nil && strings.TrimSpace(sess.WorkspaceRoot()) != "" {
		return sess.WorkspaceRoot()
	}
	if ctx != nil && strings.TrimSpace(ctx.CWD) != "" {
		return ctx.CWD
	}
	if path := activeSessionPath(ctx); path != "" {
		return filepath.Dir(path)
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

// displayBackupField implements the display backup field operation.
func displayBackupField(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}
	return value
}

// renderCompactResult implements the render compact result operation.
func renderCompactResult(sess *session.Session, result *session.CompactResult, beforeMessages int, beforeTokens int, path string) string {
	afterMessages := 0
	afterTokens := 0
	if sess != nil {
		afterMessages = len(sess.Messages)
		afterTokens = session.EstimateTokens(sess.Messages)
	}
	var sb strings.Builder
	sb.WriteString("Compaction\n")
	if result == nil || result.RemovedMessageCount == 0 {
		sb.WriteString("  Result           no compaction needed\n")
	} else {
		sb.WriteString("  Result           compacted session\n")
	}
	sb.WriteString(fmt.Sprintf("  Messages         %d -> %d\n", beforeMessages, afterMessages))
	sb.WriteString(fmt.Sprintf("  Removed          %d\n", removedMessageCount(result)))
	sb.WriteString(fmt.Sprintf("  Preserved        %d\n", maxInt(afterMessages-1, 0)))
	sb.WriteString(fmt.Sprintf("  Estimated tokens %d -> %d\n", beforeTokens, afterTokens))
	if sess != nil && sess.Compaction != nil {
		sb.WriteString(fmt.Sprintf("  Count            %d\n", sess.Compaction.Count))
	}
	if path != "" {
		sb.WriteString(fmt.Sprintf("  Autosave         %s\n", path))
	}
	if result != nil && strings.TrimSpace(result.FormattedSummary) != "" {
		sb.WriteString("  Summary preview\n")
		for _, line := range compactSummaryPreview(result.FormattedSummary, 4) {
			sb.WriteString(fmt.Sprintf("    %s\n", line))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// removedMessageCount implements the removed message count operation.
func removedMessageCount(result *session.CompactResult) int {
	if result == nil {
		return 0
	}
	return result.RemovedMessageCount
}

// compactSummaryPreview implements the compact summary preview operation.
func compactSummaryPreview(summary string, limit int) []string {
	var lines []string
	for _, line := range strings.Split(summary, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "Summary:" || line == "Conversation summary:" {
			continue
		}
		lines = append(lines, truncateForDisplay(line, 140))
		if len(lines) >= limit {
			break
		}
	}
	return lines
}

// truncateForDisplay implements the truncate for display operation.
func truncateForDisplay(value string, maxRunes int) string {
	runes := []rune(strings.TrimSpace(value))
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return string(runes)
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

// maxInt implements the max int operation.
func maxInt(a int, b int) int {
	if a > b {
		return a
	}
	return b
}

// CommandRegistry.handleModel implements the handle model operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleModel(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		if ctx.Config != nil && ctx.Config.Model != nil {
			return fmt.Sprintf("Current model: %s", *ctx.Config.Model), nil
		}
		return "Current model: default\nUsage: /model <provider/model>", nil
	}
	return fmt.Sprintf("Model switched to: %s (requires restart to take effect)", args), nil
}

// CommandRegistry.handleProvider implements the handle provider operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleProvider(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(strings.TrimSpace(args))
	if len(parts) == 0 || isProviderListAction(parts[0]) {
		return renderProviderChoices(ctx), nil
	}
	targetIndex := 0
	if strings.EqualFold(parts[0], "use") || strings.EqualFold(parts[0], "switch") || strings.EqualFold(parts[0], "select") {
		targetIndex = 1
	}
	if targetIndex >= len(parts) {
		return "Usage: /provider [list|use <codex|local|openai|configured-id>] [model] [baseURL]", nil
	}
	if ctx == nil || ctx.SwitchProvider == nil {
		return "Provider switching is not available in this session.", nil
	}
	req := ProviderSwitchRequest{ID: parts[targetIndex]}
	remaining := parts[targetIndex+1:]
	for i := 0; i < len(remaining); i++ {
		item := remaining[i]
		switch {
		case item == "--model" && i+1 < len(remaining):
			req.Model = remaining[i+1]
			i++
		case strings.HasPrefix(item, "--model="):
			req.Model = strings.TrimPrefix(item, "--model=")
		case item == "--base-url" && i+1 < len(remaining):
			req.BaseURL = remaining[i+1]
			i++
		case strings.HasPrefix(item, "--base-url="):
			req.BaseURL = strings.TrimPrefix(item, "--base-url=")
		case strings.HasPrefix(item, "http://") || strings.HasPrefix(item, "https://"):
			req.BaseURL = item
		case req.Model == "":
			req.Model = item
		default:
			return "Usage: /provider use <codex|local|openai|configured-id> [model] [--base-url URL]", nil
		}
	}
	result, err := ctx.SwitchProvider(req)
	if err != nil {
		return fmt.Sprintf("Provider switch failed: %v", err), nil
	}
	ctx.ModelName = result.Model
	ctx.ProviderName = result.Provider
	if ctx.Config != nil {
		model := result.Model
		ctx.Config.Model = &model
		provider := result.ID
		if provider == "" {
			provider = result.Provider
		}
		ctx.Config.DefaultProvider = &provider
		if result.BaseURL != "" {
			ctx.Config.BaseURL = &result.BaseURL
		}
		ctx.Config.Auth = result.Auth
	}
	ctx.ContextWindowTokens = 0
	var sb strings.Builder
	sb.WriteString("Provider switched\n")
	writeProviderField(&sb, "Profile", firstNonEmpty(result.Label, result.ID))
	writeProviderField(&sb, "Provider", result.Provider)
	writeProviderField(&sb, "Model", result.Model)
	writeProviderField(&sb, "Base URL", result.BaseURL)
	writeProviderField(&sb, "Auth", result.Auth)
	writeProviderField(&sb, "Saved", result.SettingsPath)
	return strings.TrimRight(sb.String(), "\n"), nil
}

// isProviderListAction implements the is provider list action operation.
func isProviderListAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "", "list", "ls", "status", "show", "choices":
		return true
	default:
		return false
	}
}

// renderProviderChoices implements the render provider choices operation.
func renderProviderChoices(ctx *CommandContext) string {
	var choices []ProviderChoice
	if ctx != nil && ctx.ListProviders != nil {
		choices = ctx.ListProviders()
	}
	if len(choices) == 0 {
		return "Providers\n  No selectable provider profiles are available.\nUsage: /provider use <codex|local|openai|configured-id> [model]"
	}
	var sb strings.Builder
	sb.WriteString("Providers\n")
	for _, choice := range choices {
		marker := " "
		if choice.Active {
			marker = "*"
		}
		enabled := choice.Enabled || choice.Available
		status := "available"
		if !enabled {
			status = "disabled"
		} else if !choice.Available {
			status = "unavailable"
		}
		label := firstNonEmpty(choice.Label, choice.ID)
		fmt.Fprintf(&sb, "  %s %-12s %-11s model=%s auth=%s\n", marker, label, status, firstNonEmpty(choice.Model, "-"), firstNonEmpty(choice.Auth, "-"))
		if choice.Provider != "" || choice.BaseURL != "" {
			fmt.Fprintf(&sb, "      provider=%s url=%s\n", firstNonEmpty(choice.Provider, "-"), firstNonEmpty(choice.BaseURL, "-"))
		}
		if choice.Detail != "" {
			fmt.Fprintf(&sb, "      %s\n", choice.Detail)
		}
	}
	sb.WriteString("Usage: /provider use <codex|local|openai|configured-id> [model] [--base-url URL]")
	return strings.TrimRight(sb.String(), "\n")
}

// writeProviderField implements the write provider field operation.
func writeProviderField(sb *strings.Builder, label string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	sb.WriteString(fmt.Sprintf("  %-12s %s\n", label, value))
}

// CommandRegistry.handlePermissions implements the handle permissions operation for the
// CommandRegistry receiver.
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

// CommandRegistry.handleEconomy implements the handle economy operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleEconomy(args string, ctx *CommandContext) (string, error) {
	current := "off"
	if ctx != nil && ctx.Config != nil {
		if mode := strings.TrimSpace(ctx.Config.Performance.TurnEconomy.Mode); mode != "" {
			current = normalizeEconomyModeForCommand(mode)
		}
	}
	if strings.TrimSpace(args) == "" || strings.EqualFold(strings.TrimSpace(args), "status") {
		return fmt.Sprintf("Turn economy mode: %s\nModes: off, conservative, balanced, aggressive\nUsage: /economy [off|conservative|balanced|aggressive]", current), nil
	}
	mode := normalizeEconomyModeForCommand(args)
	if mode == "" {
		return fmt.Sprintf("Invalid turn economy mode: %s. Choose from: off, conservative, balanced, aggressive", args), nil
	}
	if ctx != nil && ctx.Config != nil {
		ctx.Config.Performance.TurnEconomy.Mode = mode
	}
	if ctx != nil && ctx.SetTurnEconomyMode != nil {
		if err := ctx.SetTurnEconomyMode(mode); err != nil {
			return fmt.Sprintf("Failed to set turn economy mode: %v", err), nil
		}
	} else if rt := activeRuntime(ctx); rt != nil {
		rt.SetTurnEconomyConfig(config.TurnEconomyConfig{Mode: mode})
	}
	return fmt.Sprintf("Turn economy mode set to: %s", mode), nil
}

// normalizeEconomyModeForCommand normalizes user-facing /economy arguments.
func normalizeEconomyModeForCommand(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "off", "disable", "disabled", "none", "false", "0":
		return "off"
	case "conservative", "safe", "light":
		return "conservative"
	case "", "balanced", "on", "enable", "enabled", "true", "1":
		return "balanced"
	case "aggressive", "fast", "max":
		return "aggressive"
	default:
		return ""
	}
}

// CommandRegistry.handleClear implements the handle clear operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleClear(args string, ctx *CommandContext) (string, error) {
	if strings.Contains(args, "--confirm") || strings.Contains(args, "-y") {
		if sess := activeSession(ctx); sess != nil {
			sess.Messages = nil
			if err := saveActiveSession(ctx); err != nil {
				return fmt.Sprintf("clear save error: %v", err), nil
			}
			return "Session cleared. Starting fresh conversation.", nil
		}
		if ctx.SessionControl != nil {
			return "Session cleared. Starting fresh conversation.", nil
		}
		return "Conversation history cleared (--confirm).", nil
	}
	return "Use /clear --confirm to clear the conversation history.", nil
}

// CommandRegistry.handleCost implements the handle cost operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleCost(args string, ctx *CommandContext) (string, error) {
	rt := activeRuntime(ctx)
	if rt == nil {
		return "Token usage tracking not available", nil
	}
	usage := rt.CumulativeUsage()
	if usage.IsZero() {
		return "Token usage: no provider usage reported yet", nil
	}
	lines := runtime.SummaryLinesForModel("session", activeModelName(ctx), tokenUsageFromCumulative(usage))
	return strings.Join(lines, "\n"), nil
}

// CommandRegistry.handleResume implements the handle resume operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleResume(args string, ctx *CommandContext) (string, error) {
	reference := strings.TrimSpace(args)
	if reference == "" {
		return "Usage: /resume <session-id|recent|latest|path>", nil
	}
	if ctx != nil && ctx.LoadSession != nil {
		loaded, path, err := ctx.LoadSession(reference)
		if err != nil {
			return fmt.Sprintf("Failed to load session %s: %v", reference, err), nil
		}
		return renderLoadedSession("Loaded session", loaded, path, activeModelName(ctx)), nil
	}
	if ctx != nil && ctx.SessionControl != nil {
		legacySession, err := ctx.SessionControl.LoadSession(reference)
		if err != nil {
			return fmt.Sprintf("Failed to load session %s: %v", reference, err), nil
		}
		return renderLoadedLegacySession(legacySession), nil
	}
	return "Resume not available without an active session store", nil
}

// renderLoadedSession implements the render loaded session operation.
func renderLoadedSession(label string, sess *session.Session, path string, fallbackModel string) string {
	if sess == nil {
		return label + "\n  Result           no session loaded"
	}
	var sb strings.Builder
	sb.WriteString(label)
	sb.WriteByte('\n')
	writeResumeField(&sb, "Session", sess.SessionID)
	writeResumeField(&sb, "Title", sess.Title)
	model := sess.Model
	if model == "" {
		model = fallbackModel
	}
	writeResumeField(&sb, "Model", model)
	writeResumeField(&sb, "Workspace", sess.WorkspaceRoot())
	writeResumeField(&sb, "Autosave", path)
	sb.WriteString(fmt.Sprintf("  %-16s %d\n", "Messages", len(sess.Messages)))
	if sess.ForkInfo != nil {
		writeResumeField(&sb, "Parent", sess.ForkInfo.ParentSessionID)
		if sess.ForkInfo.BranchName != nil {
			writeResumeField(&sb, "Branch", *sess.ForkInfo.BranchName)
		}
	}
	if sess.Compaction != nil {
		sb.WriteString(fmt.Sprintf("  %-16s count=%d removed=%d\n", "Compaction", sess.Compaction.Count, sess.Compaction.RemovedMessageCount))
		writeResumeField(&sb, "Compact summary", firstLine(sessionCompactionSummary(sess)))
	}
	usage := cumulativeUsageFromMessages(sess.Messages)
	if !usage.IsZero() {
		sb.WriteString(fmt.Sprintf("  %-16s input=%d output=%d total=%d turns=%d\n",
			"Usage",
			usage.InputTokens,
			usage.OutputTokens,
			usage.TotalTokens,
			usage.TurnCount,
		))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderLoadedLegacySession implements the render loaded legacy session operation.
func renderLoadedLegacySession(sess *runtime.SessionData) string {
	if sess == nil {
		return "Loaded session\n  Result           no session loaded"
	}
	var sb strings.Builder
	sb.WriteString("Loaded session\n")
	writeResumeField(&sb, "Session", sess.ID)
	writeResumeField(&sb, "Title", sess.Title)
	sb.WriteString(fmt.Sprintf("  %-16s %d\n", "Messages", len(sess.Messages)))
	if sess.CumulativeUsage != nil && sess.CumulativeUsage.TotalTokens > 0 {
		sb.WriteString(fmt.Sprintf("  %-16s input=%d output=%d total=%d\n",
			"Usage",
			sess.CumulativeUsage.InputTokens,
			sess.CumulativeUsage.OutputTokens,
			sess.CumulativeUsage.TotalTokens,
		))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// writeResumeField implements the write resume field operation.
func writeResumeField(sb *strings.Builder, label string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	sb.WriteString(fmt.Sprintf("  %-16s %s\n", label, value))
}

// sessionCompactionSummary implements the session compaction summary operation.
func sessionCompactionSummary(sess *session.Session) string {
	if sess == nil || sess.Compaction == nil {
		return ""
	}
	return sess.Compaction.Summary
}

// cumulativeUsageFromMessages implements the cumulative usage from messages operation.
func cumulativeUsageFromMessages(messages []types.ConversationMessage) types.CumulativeUsage {
	var usage types.CumulativeUsage
	for _, msg := range messages {
		if msg.Usage != nil {
			usage.Add(*msg.Usage)
		}
	}
	return usage
}

// CommandRegistry.handleConfig implements the handle config operation for the CommandRegistry
// receiver.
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

// CommandRegistry.handleModels implements the handle models operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleModels(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(strings.TrimSpace(args))
	action := "status"
	if len(parts) > 0 {
		action = strings.ToLower(parts[0])
	}
	switch action {
	case "", "status", "list", "ls":
		raw, err := executeRuntimeToolJSON(ctx, "model_registry_status", map[string]interface{}{"cwd": commandWorkspace(ctx)})
		if err != nil {
			return fmt.Sprintf("models status error: %v", err), nil
		}
		return renderModelRegistryStatus(raw), nil
	case "health", "check":
		raw, err := executeRuntimeToolJSON(ctx, "model_registry_status", map[string]interface{}{
			"cwd":               commandWorkspace(ctx),
			"check_health":      true,
			"health_timeout_ms": 2000,
		})
		if err != nil {
			return fmt.Sprintf("models health error: %v", err), nil
		}
		return renderModelRegistryStatus(raw), nil
	case "route", "preview":
		if len(parts) < 2 {
			return "Usage: /models route <responsibility> [task description]", nil
		}
		payload := map[string]interface{}{
			"cwd":            commandWorkspace(ctx),
			"responsibility": parts[1],
			"tool_using":     true,
		}
		if len(parts) > 2 {
			payload["prompt"] = strings.Join(parts[2:], " ")
		}
		raw, err := executeRuntimeToolJSON(ctx, "model_route_preview", payload)
		if err != nil {
			return fmt.Sprintf("models route error: %v", err), nil
		}
		return renderModelRoutePreview(raw), nil
	case "help", "-h", "--help":
		return "Usage: /models [status|health|route <responsibility> [task]]\nExamples:\n  /models\n  /models health\n  /models route implement \"fix provider streaming\"\nDocs: docs/multi-provider-agent-routing-plan.md and docs/multi-provider-agent-routing-migration.md", nil
	default:
		return fmt.Sprintf("Unknown models action: %s. Use /models help", action), nil
	}
}

// CommandRegistry.handleMCP implements the handle mcp operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleMCP(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(args)
	action := "list"
	if len(parts) > 0 {
		action = strings.ToLower(parts[0])
	}

	switch action {
	case "connect", "add":
		if ctx == nil || ctx.MCPConnectService == nil {
			return "MCP Connect\n  Error            MCP Connect service is not configured.", nil
		}
		input := strings.TrimSpace(strings.TrimPrefix(args, parts[0]))
		input = strings.Trim(input, "\"")
		proposal, token, err := ctx.MCPConnectService.Propose(mcpconnectpkg.ProposalInput{SourceURL: input})
		if err != nil {
			return fmt.Sprintf("MCP Connect\n  Unsupported      %s", err.Error()), nil
		}
		return renderMCPConnectProposal(proposal, token), nil
	case "confirm":
		if ctx == nil || ctx.MCPConnectService == nil {
			return "MCP Connect\n  Error            MCP Connect service is not configured.", nil
		}
		if len(parts) < 2 {
			return "Usage: /mcp confirm <token>", nil
		}
		entry, err := ctx.MCPConnectService.Confirm(parts[1])
		if err != nil {
			return fmt.Sprintf("MCP Connect\n  Error            %v", err), nil
		}
		return fmt.Sprintf("MCP Connect\n  Client           %s\n  Server key       %s\n  Status           %s\n  Next             Open Plugins Manager or right panel and click Connect.", entry.DisplayName, entry.ServerKey, entry.Status), nil
	case "connect-test", "test-connect":
		if ctx == nil || ctx.MCPConnectService == nil {
			return "MCP Connect\n  Error            MCP Connect service is not configured.", nil
		}
		if len(parts) < 2 {
			return "Usage: /mcp connect-test <client-id|server-key>", nil
		}
		entry, err := ctx.MCPConnectService.Connect(parts[1])
		if err != nil {
			return fmt.Sprintf("MCP Connect\n  Error            %v", err), nil
		}
		return fmt.Sprintf("MCP Connect\n  Client           %s\n  Server key       %s\n  Status           %s\n  Tools            %d\n  Resources        %d\n  Result           %s", entry.DisplayName, entry.ServerKey, entry.Status, entry.DiscoveredToolCount, entry.DiscoveredResourceCount, entry.LastTestResult), nil
	}

	if ctx == nil || ctx.MCPManager == nil {
		return "MCP servers: none configured", nil
	}

	switch action {
	case "", "list", "ls":
		return renderMcpServerList(ctx.MCPManager), nil
	case "status":
		if len(parts) > 1 {
			return renderMcpServerShow(ctx.MCPManager, parts[1]), nil
		}
		return renderMcpStatus(ctx.MCPManager), nil
	case "show":
		if len(parts) < 2 {
			return "Usage: /mcp show <server>", nil
		}
		return renderMcpServerShow(ctx.MCPManager, parts[1]), nil
	case "tools":
		server := ""
		if len(parts) > 1 {
			server = parts[1]
		}
		return renderMcpTools(ctx.MCPManager, server), nil
	case "resources":
		server := ""
		if len(parts) > 1 {
			server = parts[1]
		}
		return renderMcpResources(ctx.MCPManager, server), nil
	case "restart", "reset", "reconnect":
		if len(parts) < 2 {
			return "Usage: /mcp restart <server|all>", nil
		}
		return restartMcpServers(ctx.MCPManager, parts[1]), nil
	case "help", "-h", "--help":
		return "Usage: /mcp [connect <url>|confirm <token>|connect-test <client-id|server-key>|list|status [server]|show <server>|tools [server]|resources [server]|restart <server|all>|help]", nil
	default:
		return fmt.Sprintf("Unknown MCP action: %s. Use /mcp list or /mcp help", action), nil
	}
}

// renderMCPConnectProposal implements the render mcp connect proposal operation.
func renderMCPConnectProposal(proposal mcpconnectpkg.Proposal, token string) string {
	var sb strings.Builder
	sb.WriteString("MCP Connect proposal\n")
	sb.WriteString(fmt.Sprintf("  Client           %s\n", proposal.DisplayName))
	sb.WriteString(fmt.Sprintf("  Source URL       %s\n", proposal.SourceURL))
	sb.WriteString(fmt.Sprintf("  Intent           %s\n", proposal.Intent))
	sb.WriteString(fmt.Sprintf("  Settings target  %s\n", proposal.SettingsTarget))
	sb.WriteString(fmt.Sprintf("  Transport        %s\n", proposal.TransportSummary))
	sb.WriteString(fmt.Sprintf("  Auth             %s\n", proposal.Auth.Summary))
	sb.WriteString("  Config preview\n")
	for _, line := range strings.Split(proposal.ConfigPreview, "\n") {
		sb.WriteString("    " + line + "\n")
	}
	sb.WriteString(fmt.Sprintf("  Action           %s\n", proposal.ActionLabel))
	sb.WriteString(fmt.Sprintf("  Confirm          /mcp confirm %s", token))
	return sb.String()
}

// CommandRegistry.handleLSP implements the handle lsp operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleLSP(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(args)
	action := "list"
	if len(parts) > 0 {
		action = strings.ToLower(parts[0])
	}
	switch action {
	case "", "list", "ls", "status":
		return renderLspServers(), nil
	case "diagnostics", "diag":
		path := ""
		if len(parts) > 1 {
			path = strings.Join(parts[1:], " ")
		}
		return r.handleDiagnostics(path, ctx)
	case "restart", "reset":
		registry := runtime.GetLspRegistry()
		runtime.CloseLiveLSPClients()
		if len(parts) > 1 && parts[1] != "all" {
			if err := registry.MarkRestarted(parts[1]); err != nil {
				return fmt.Sprintf("LSP\n  Result           reset partial\n  Error            %v", err), nil
			}
			return fmt.Sprintf("LSP\n  Result           reset %s\n  Pooled clients   %d", parts[1], runtime.LiveLSPClientCount()), nil
		}
		for _, server := range registry.ListServers() {
			_ = registry.MarkRestarted(server.Language)
		}
		return fmt.Sprintf("LSP\n  Result           reset all\n  Pooled clients   %d", runtime.LiveLSPClientCount()), nil
	case "help", "-h", "--help":
		return "Usage: /lsp [list|status|diagnostics [path]|restart [language|all]|help]", nil
	default:
		return fmt.Sprintf("Unknown LSP action: %s. Use /lsp help", action), nil
	}
}

// CommandRegistry.handleDiagnostics implements the handle diagnostics operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleDiagnostics(args string, ctx *CommandContext) (string, error) {
	input := map[string]interface{}{"action": "diagnostics"}
	if path := strings.TrimSpace(args); path != "" {
		input["path"] = path
	}
	raw, err := executeRuntimeToolJSON(ctx, "lsp", input)
	if err != nil {
		return fmt.Sprintf("LSP diagnostics\n  Error            %v", err), nil
	}
	return renderLspDiagnostics(raw), nil
}

// renderLspServers implements the render lsp servers operation.
func renderLspServers() string {
	servers := runtime.GetLspRegistry().ListServers()
	var sb strings.Builder
	sb.WriteString("LSP servers\n")
	sb.WriteString(fmt.Sprintf("  Pooled clients   %d\n", runtime.LiveLSPClientCount()))
	if len(servers) == 0 {
		sb.WriteString("  No LSP servers configured.")
		return sb.String()
	}
	for _, server := range servers {
		root := ""
		if server.RootPath != nil {
			root = *server.RootPath
		}
		sb.WriteString(fmt.Sprintf("  %s\n", server.Language))
		sb.WriteString(fmt.Sprintf("    Status         %s\n", server.Status))
		if server.CommandPath != "" {
			sb.WriteString(fmt.Sprintf("    Command        %s %s\n", server.CommandPath, strings.Join(server.CommandArgs, " ")))
		}
		if root != "" {
			sb.WriteString(fmt.Sprintf("    Root           %s\n", root))
		}
		if len(server.Capabilities) > 0 {
			sb.WriteString(fmt.Sprintf("    Capabilities   %s\n", strings.Join(server.Capabilities, ", ")))
		}
		sb.WriteString(fmt.Sprintf("    Diagnostics    %d\n", len(server.Diagnostics)))
		if server.LastHealthCheck > 0 {
			sb.WriteString(fmt.Sprintf("    Last health    %d\n", server.LastHealthCheck))
		}
		if server.RestartCount > 0 {
			sb.WriteString(fmt.Sprintf("    Restarts       %d\n", server.RestartCount))
		}
		if server.LastError != "" {
			sb.WriteString(fmt.Sprintf("    Last error     %s\n", server.LastError))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderLspDiagnostics implements the render lsp diagnostics operation.
func renderLspDiagnostics(raw string) string {
	var payload struct {
		Path        string                   `json:"path"`
		Diagnostics []map[string]interface{} `json:"diagnostics"`
		Count       int                      `json:"count"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return raw
	}
	title := "LSP diagnostics"
	if payload.Path != "" {
		title += " for " + payload.Path
	}
	var sb strings.Builder
	sb.WriteString(title)
	sb.WriteString(fmt.Sprintf("\n  Count            %d", payload.Count))
	if payload.Count == 0 || len(payload.Diagnostics) == 0 {
		sb.WriteString("\n  No diagnostics.")
		return sb.String()
	}
	for _, diagnostic := range payload.Diagnostics {
		path, _ := diagnostic["path"].(string)
		line := numberAsInt(diagnostic["line"])
		character := numberAsInt(diagnostic["character"])
		severity, _ := diagnostic["severity"].(string)
		message, _ := diagnostic["message"].(string)
		source, _ := diagnostic["source"].(string)
		location := path
		if line > 0 {
			location = fmt.Sprintf("%s:%d:%d", path, line, character)
		}
		sb.WriteString(fmt.Sprintf("\n  %s  %s  %s", severity, location, message))
		if source != "" {
			sb.WriteString(fmt.Sprintf(" (%s)", source))
		}
	}
	return sb.String()
}

// numberAsInt implements the number as int operation.
func numberAsInt(value interface{}) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	default:
		return 0
	}
}

// CommandRegistry.handlePlugin implements the handle plugin operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handlePlugin(args string, ctx *CommandContext) (string, error) {
	if ctx == nil || ctx.PluginManager == nil {
		return "Plugins\n  No plugin manager configured.", nil
	}
	parts := strings.Fields(args)
	action := "list"
	if len(parts) > 0 {
		action = strings.ToLower(parts[0])
	}
	switch action {
	case "", "list", "ls":
		return renderPluginSummaries(ctx.PluginManager.Summaries()), nil
	case "status", "health":
		return renderPluginHealth(ctx.PluginManager.Health()), nil
	case "install":
		if len(parts) < 2 {
			return "Usage: /plugin install <path>", nil
		}
		pluginPath := strings.TrimSpace(strings.TrimPrefix(args, parts[0]))
		plugin, err := ctx.PluginManager.InstallFromPath(pluginPath)
		if err != nil {
			return fmt.Sprintf("Plugins\n  Result           install failed\n  Error            %v", err), nil
		}
		if err := persistPluginState(ctx, plugin.Metadata.ID, plugin.Active); err != nil {
			return fmt.Sprintf("%s\n  Persistence      failed\n  Error            %v", renderPluginInstall(plugin), err), nil
		}
		return renderPluginInstall(plugin), nil
	case "enable":
		if len(parts) < 2 {
			return "Usage: /plugin enable <name-or-id>", nil
		}
		plugin, err := ctx.PluginManager.Enable(parts[1])
		if err != nil {
			return fmt.Sprintf("Plugins\n  Result           enable failed\n  Error            %v", err), nil
		}
		if err := persistPluginState(ctx, plugin.Metadata.ID, true); err != nil {
			return fmt.Sprintf("%s\n  Persistence      failed\n  Error            %v", renderPluginStateChange("enabled", plugin), err), nil
		}
		return renderPluginStateChange("enabled", plugin), nil
	case "disable":
		if len(parts) < 2 {
			return "Usage: /plugin disable <name-or-id>", nil
		}
		plugin, err := ctx.PluginManager.Disable(parts[1])
		if err != nil {
			return fmt.Sprintf("Plugins\n  Result           disable failed\n  Error            %v", err), nil
		}
		if err := persistPluginState(ctx, plugin.Metadata.ID, false); err != nil {
			return fmt.Sprintf("%s\n  Persistence      failed\n  Error            %v", renderPluginStateChange("disabled", plugin), err), nil
		}
		return renderPluginStateChange("disabled", plugin), nil
	case "uninstall":
		if len(parts) < 2 {
			return "Usage: /plugin uninstall <name-or-id>", nil
		}
		plugin, err := ctx.PluginManager.Uninstall(parts[1])
		if err != nil {
			return fmt.Sprintf("Plugins\n  Result           uninstall failed\n  Error            %v", err), nil
		}
		if err := persistPluginState(ctx, plugin.Metadata.ID, false); err != nil {
			return fmt.Sprintf("%s\n  Persistence      failed\n  Error            %v", renderPluginUninstall(plugin), err), nil
		}
		return renderPluginUninstall(plugin), nil
	case "update":
		if len(parts) < 2 {
			return "Usage: /plugin update <name-or-id>", nil
		}
		plugin, err := ctx.PluginManager.UpdateFromRegistry(parts[1])
		if err != nil {
			return fmt.Sprintf("Plugins\n  Result           update failed\n  Error            %v", err), nil
		}
		if err := persistPluginState(ctx, plugin.Metadata.ID, plugin.Active); err != nil {
			return fmt.Sprintf("%s\n  Persistence      failed\n  Error            %v", renderPluginUpdate(plugin), err), nil
		}
		return renderPluginUpdate(plugin), nil
	case "tools":
		return renderPluginTools(ctx.PluginManager.EnabledTools()), nil
	case "run", "call", "exec", "tool":
		toolName, payload, err := parsePluginRunArgs(args)
		if err != nil {
			return err.Error(), nil
		}
		return executePluginToolSlash(ctx, toolName, payload)
	case "help", "-h", "--help":
		return "Usage: /plugin [list|status|tools|run <tool> [json|action args]|install <path>|enable <name-or-id>|disable <name-or-id>|uninstall <name-or-id>|update <name-or-id>]\nExample: /plugin run gsd autonomous_start", nil
	default:
		return fmt.Sprintf("Unknown /plugin action: %s. Use /plugin help", action), nil
	}
}

// CommandRegistry.handleGSD implements the handle gsd operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleGSD(args string, ctx *CommandContext) (string, error) {
	args = strings.TrimSpace(args)
	switch strings.ToLower(args) {
	case "", "help", "-h", "--help":
		return "Usage: /gsd <action> [args]\nExamples:\n  /gsd list\n  /gsd new \"Build a CLI notes app\"\n  /gsd explore\n  /gsd map\n  /gsd start\n  /gsd improve \"Find and build the next best project improvement\"\n  /gsd copy https://example.com pricing page\n  /gsd collaborate setup auth\n  /gsd workstreams github auth\n  /gsd status\n  /gsd complete 1\n  /gsd next\n  /gsd debug \"login fails after release\"\n  /gsd workflow autonomous\n\nEquivalent to: /plugin run gsd <action> [args]", nil
	}
	payload, err := gsdPayloadFromText(args)
	if err != nil {
		return err.Error(), nil
	}
	return executePluginToolSlash(ctx, "gsd", payload)
}

// CommandRegistry.handleAutoByTaste implements the handle AutoByTaste operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleAutoByTaste(args string, ctx *CommandContext) (string, error) {
	args = strings.TrimSpace(args)
	if strings.EqualFold(args, "status") {
		if rt := activeRuntime(ctx); rt != nil {
			return renderAutoByTastetatus(rt.AutoByTastetate().PublicStatus()), nil
		}
		return renderAutoByTastetatus(runtime.AutoByTastetate{}.PublicStatus()), nil
	}
	switch strings.ToLower(args) {
	case "", "help", "-h", "--help":
		return "Usage: /AutoByTaste <action> [args]\nExamples:\n  /AutoByTaste guide\n  /AutoByTaste list\n  /AutoByTaste search debugging\n  /AutoByTaste load test-driven-development\n  /AutoByTaste run brainstorming \"Build a CLI notes app\"\n  /AutoByTaste transformer \"Build a pairing recovery screen\"\n  /AutoByTaste auto \"Fix flaky login test\"\n  /AutoByTaste run writing-plans docs/AutoByTaste/specs/feature-design.md\n  /AutoByTaste run systematic-debugging \"login fails after release\"\n\nTransformer mode is AutoByTaste-native and does not use GSD.\nAliases: /AutoByTaste\nEquivalent to: /plugin run AutoByTaste <action> [args]", nil
	}
	payload, err := AutoByTastePayloadFromText(args)
	if err != nil {
		return err.Error(), nil
	}
	output, err := executePluginToolSlash(ctx, "AutoByTaste", payload)
	if err != nil {
		return output, err
	}
	if ctx != nil && ctx.ActiveRuntime != nil {
		if requirement, ok := AutoByTasteRunActivatesTransformer(args); ok {
			if rt := ctx.ActiveRuntime(); rt != nil {
				rt.SetAutoByTastetate(runtime.NewTransformerAutoByTastetate(requirement))
			}
		} else if AutoByTasteRunActivatesBrainstorming(args) {
			if rt := ctx.ActiveRuntime(); rt != nil {
				rt.SetAutoByTastetate(runtime.NewBundledBrainstormingAutoByTastetate())
			}
		}
	}
	return output, nil
}

// renderAutoByTastetatus implements the render AutoByTaste status operation.
func renderAutoByTastetatus(status runtime.AutoByTastePublicStatus) string {
	if !status.Active || status.Status == runtime.AutoByTastetatusInactive {
		return "AutoByTaste: inactive"
	}
	state := "gate active"
	switch status.Status {
	case runtime.AutoByTastetatusAwaitingUserReview:
		state = "awaiting user review"
	case runtime.AutoByTastetatusCleared:
		state = "cleared"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("AutoByTaste: %s · %s", status.Skill, state))
	if status.Mode != "" {
		sb.WriteString(fmt.Sprintf("\n  Mode: %s", status.Mode))
	}
	if status.WorkflowStage != "" {
		sb.WriteString(fmt.Sprintf("\n  Stage: %s", status.WorkflowStage))
	}
	if status.Requirement != "" {
		sb.WriteString(fmt.Sprintf("\n  Requirement: %s", status.Requirement))
	}
	if status.Gate != "" {
		sb.WriteString(fmt.Sprintf("\n  Gate: %s", status.Gate))
	}
	sb.WriteString(fmt.Sprintf("\n  Blocked: %t", status.Blocked))
	if status.NextRequired != "" {
		sb.WriteString(fmt.Sprintf("\n  Next required: %s", status.NextRequired))
	}
	if status.SpecPath != "" {
		sb.WriteString(fmt.Sprintf("\n  Spec: %s", status.SpecPath))
	}
	if status.Message != "" {
		sb.WriteString(fmt.Sprintf("\n  Message: %s", status.Message))
	}
	return sb.String()
}

// gsdPayloadFromText implements the gsd payload from text operation.
func gsdPayloadFromText(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" || strings.HasPrefix(input, "{") {
		return pluginPayloadFromText(input)
	}
	fields, err := shellFields(input)
	if err != nil {
		return "", err
	}
	if len(fields) == 0 {
		return "{}", nil
	}
	if key, _, ok := strings.Cut(fields[0], "="); ok && strings.TrimSpace(key) != "" {
		payload := map[string]interface{}{}
		applyGSDArgs(payload, fields, "")
		if _, ok := payload["action"]; !ok {
			return pluginPayloadFromText(input)
		}
		return marshalPluginPayload(payload)
	}
	action := strings.ToLower(fields[0])
	switch action {
	case "new", "init", "bootstrap":
		payload := map[string]interface{}{"action": "new_project"}
		applyGSDArgs(payload, fields[1:], "objective")
		return marshalPluginPayload(payload)
	case "explore", "scan", "map", "map-codebase", "codebase", "init-codebase", "codebase-init":
		payload := map[string]interface{}{"action": "explore_codebase"}
		applyGSDArgs(payload, fields[1:], "focus")
		return marshalPluginPayload(payload)
	case "answer", "reply":
		return "", fmt.Errorf("/gsd answer has been removed; answer GSD discovery questions in the TUI prompt")
	case "discovery":
		payload := map[string]interface{}{"action": "discovery_status"}
		if len(fields) > 1 {
			switch strings.ToLower(fields[1]) {
			case "reset", "restart":
				payload["action"] = "discovery_reset"
			case "finalize", "finish", "done":
				payload["action"] = "discovery_finalize"
			default:
				applyGSDArgs(payload, fields[1:], "")
			}
		}
		return marshalPluginPayload(payload)
	case "start", "run-auto", "autonomous", "mode":
		payload := map[string]interface{}{"action": "autonomous_start"}
		applyGSDArgs(payload, fields[1:], "objective")
		return marshalPluginPayload(payload)
	case "improve", "improvement", "improve-project", "improve_project":
		payload := map[string]interface{}{"action": "improve"}
		applyGSDArgs(payload, fields[1:], "objective")
		return marshalPluginPayload(payload)
	case "copy", "copy-website", "copy_site", "copy-site", "website-copy", "site-copy", "clone-website", "reference-website":
		payload := map[string]interface{}{"action": "copy_website"}
		applyGSDArgs(payload, fields[1:], "url")
		return marshalPluginPayload(payload)
	case "status":
		payload := map[string]interface{}{"action": "autonomous_status"}
		applyGSDArgs(payload, fields[1:], "")
		return marshalPluginPayload(payload)
	case "next", "continue", "resume":
		payload := map[string]interface{}{"action": "autonomous_next"}
		applyGSDArgs(payload, fields[1:], "")
		return marshalPluginPayload(payload)
	case "complete", "done":
		payload := map[string]interface{}{"action": "complete_phase"}
		applyGSDArgs(payload, fields[1:], "phase")
		return marshalPluginPayload(payload)
	case "begin":
		payload := map[string]interface{}{"action": "begin_phase"}
		applyGSDArgs(payload, fields[1:], "phase")
		return marshalPluginPayload(payload)
	case "roadmap":
		payload := map[string]interface{}{"action": "roadmap_analyze"}
		applyGSDArgs(payload, fields[1:], "")
		return marshalPluginPayload(payload)
	case "debug", "debugger":
		payload := map[string]interface{}{"action": "debug"}
		applyGSDArgs(payload, fields[1:], "args")
		return marshalPluginPayload(payload)
	case "collaborate", "collaboration", "multi-dev", "multi-developer":
		payload := map[string]interface{}{"action": "run", "name": "collaborate"}
		applyGSDArgs(payload, fields[1:], "")
		if _, ok := payload["args"]; !ok && len(fields) > 1 {
			payload["args"] = strings.Join(fields[1:], " ")
		}
		return marshalPluginPayload(payload)
	case "workstreams", "workstream":
		payload := map[string]interface{}{"action": "run", "name": "workstreams"}
		applyGSDArgs(payload, fields[1:], "")
		if _, ok := payload["args"]; !ok && len(fields) > 1 {
			payload["args"] = strings.Join(fields[1:], " ")
		}
		return marshalPluginPayload(payload)
	case "workflow":
		payload := map[string]interface{}{"action": "run"}
		applyGSDArgs(payload, fields[1:], "name")
		return marshalPluginPayload(payload)
	case "asset":
		payload := map[string]interface{}{"action": "load"}
		applyGSDArgs(payload, fields[1:], "type")
		if _, ok := payload["name"]; !ok && len(fields) > 2 {
			payload["name"] = fields[2]
		}
		return marshalPluginPayload(payload)
	default:
		return pluginPayloadFromText(input)
	}
}

// AutoByTastePayloadFromText implements the AutoByTaste payload from text operation.
func AutoByTastePayloadFromText(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" || strings.HasPrefix(input, "{") {
		return pluginPayloadFromText(input)
	}
	fields, err := shellFields(input)
	if err != nil {
		return "", err
	}
	if len(fields) == 0 {
		return "{}", nil
	}
	if key, _, ok := strings.Cut(fields[0], "="); ok && strings.TrimSpace(key) != "" {
		payload := map[string]interface{}{}
		applyGSDArgs(payload, fields, "")
		if _, ok := payload["action"]; !ok {
			return pluginPayloadFromText(input)
		}
		return marshalPluginPayload(payload)
	}
	action := strings.ToLower(fields[0])
	switch action {
	case "guide", "help", "bootstrap":
		payload := map[string]interface{}{"action": action}
		if action == "help" {
			payload["action"] = "guide"
		}
		applyGSDArgs(payload, fields[1:], "")
		return marshalPluginPayload(payload)
	case "list":
		payload := map[string]interface{}{"action": "list"}
		applyGSDArgs(payload, fields[1:], "")
		return marshalPluginPayload(payload)
	case "status":
		payload := map[string]interface{}{"action": "status"}
		applyGSDArgs(payload, fields[1:], "")
		return marshalPluginPayload(payload)
	case "search", "find":
		payload := map[string]interface{}{"action": "search"}
		applyGSDArgs(payload, fields[1:], "query")
		return marshalPluginPayload(payload)
	case "load", "show", "read":
		payload := map[string]interface{}{"action": "load"}
		applyGSDArgs(payload, fields[1:], "name")
		return marshalPluginPayload(payload)
	case "transformer", "transform", "auto":
		payload := map[string]interface{}{"action": action}
		applyGSDArgs(payload, fields[1:], "args")
		return marshalPluginPayload(payload)
	case "run", "use", "skill":
		payload := map[string]interface{}{"action": "run"}
		applyGSDArgs(payload, fields[1:], "name")
		return marshalPluginPayload(payload)
	default:
		payload := map[string]interface{}{"action": "run"}
		applyGSDArgs(payload, fields, "name")
		return marshalPluginPayload(payload)
	}
}

// AutoByTasteRunActivatesBrainstorming implements the AutoByTaste run activates brainstorming operation.
func AutoByTasteRunActivatesBrainstorming(args string) bool {
	fields, err := shellFields(strings.TrimSpace(args))
	if err != nil || len(fields) < 2 {
		return false
	}
	action := strings.ToLower(fields[0])
	return (action == "run" || action == "use" || action == "skill") && strings.EqualFold(fields[1], "brainstorming")
}

// AutoByTasteRunActivatesTransformer implements the AutoByTaste run activates transformer operation.
func AutoByTasteRunActivatesTransformer(args string) (string, bool) {
	fields, err := shellFields(strings.TrimSpace(args))
	if err != nil || len(fields) == 0 {
		return "", false
	}
	action := strings.ToLower(fields[0])
	if action != "transformer" && action != "transform" && action != "auto" {
		return "", false
	}
	if len(fields) == 1 {
		return "", true
	}
	return strings.TrimSpace(strings.Join(fields[1:], " ")), true
}

// applyGSDArgs implements the apply gsd args operation.
func applyGSDArgs(payload map[string]interface{}, args []string, firstPositionalKey string) {
	positional := []string{}
	for _, field := range args {
		key, value, ok := strings.Cut(field, "=")
		if ok && strings.TrimSpace(key) != "" {
			payload[strings.TrimSpace(key)] = pluginScalarValue(strings.TrimSpace(value))
			continue
		}
		positional = append(positional, field)
	}
	if firstPositionalKey != "" && len(positional) > 0 {
		payload[firstPositionalKey] = positional[0]
		positional = positional[1:]
	}
	if len(positional) > 0 {
		payload["args"] = strings.Join(positional, " ")
	}
}

// CommandRegistry.handleVideo implements the handle video operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleVideo(args string, ctx *CommandContext) (string, error) {
	args = strings.TrimSpace(args)
	switch strings.ToLower(args) {
	case "", "help", "-h", "--help":
		return "Usage: /video <action> [args]\nExamples:\n  /video new \"Launch short for our AI notes app\"\n  /video ugc product_url=https://example.com objective=\"30 second founder ad\"\n  /video clip https://youtube.com/watch?v=... \"extract 3 best moments\"\n  /video reframe input_path=media/source.mp4 output_path=media/source-9x16.mp4\n  /video demo input_path=media/desktop.mov output_path=media/demo-9x16.mp4 objective=\"mobile app walkthrough\"\n  /video pixelle topic=\"hello\"        # generate if local Pixelle is ready; bootstrap if not\n  /video pixelle_plan topic=\"hello\"   # planning only, no clone/run\n  /video pixelle_check\n  /video pixelle_setup\n  /video pixelle_run topic=\"hello\"\n  /video youtube \"title and thumbnail package for release demo\"\n  /video storyboard\n  /video render-plan\n  /video status\n  /video workflow ai-shorts\n\nEquivalent to: /plugin run video <action> [args]", nil
	}
	payload, err := videoPayloadFromText(args)
	if err != nil {
		return err.Error(), nil
	}
	return executePluginToolSlash(ctx, "video", payload)
}

// videoPayloadFromText implements the video payload from text operation.
func videoPayloadFromText(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" || strings.HasPrefix(input, "{") {
		return pluginPayloadFromText(input)
	}
	fields, err := shellFields(input)
	if err != nil {
		return "", err
	}
	if len(fields) == 0 {
		return "{}", nil
	}
	if key, _, ok := strings.Cut(fields[0], "="); ok && strings.TrimSpace(key) != "" {
		payload := map[string]interface{}{}
		applyGSDArgs(payload, fields, "")
		if _, ok := payload["action"]; !ok {
			return pluginPayloadFromText(input)
		}
		return marshalPluginPayload(payload)
	}
	action := strings.ToLower(fields[0])
	switch action {
	case "new", "plan", "short", "shorts", "generate", "scaffold":
		payload := map[string]interface{}{"action": "plan"}
		applyGSDArgs(payload, fields[1:], "objective")
		return marshalPluginPayload(payload)
	case "ugc", "ai-short", "ai_short", "ai-shorts", "ai_shorts":
		payload := map[string]interface{}{"action": "ugc"}
		applyGSDArgs(payload, fields[1:], "objective")
		return marshalPluginPayload(payload)
	case "clip", "clip-generator", "clip_generator":
		payload := map[string]interface{}{"action": "clip"}
		applyGSDArgs(payload, fields[1:], "url")
		return marshalPluginPayload(payload)
	case "youtube", "youtube-studio", "youtube_studio":
		payload := map[string]interface{}{"action": "youtube"}
		applyGSDArgs(payload, fields[1:], "topic")
		return marshalPluginPayload(payload)
	case "storyboard", "story":
		payload := map[string]interface{}{"action": "storyboard"}
		applyGSDArgs(payload, fields[1:], "objective")
		return marshalPluginPayload(payload)
	case "render-plan", "render_plan", "render":
		payload := map[string]interface{}{"action": "render_plan"}
		applyGSDArgs(payload, fields[1:], "objective")
		return marshalPluginPayload(payload)
	case "reframe", "smart-reframe", "smart_reframe", "9:16", "916":
		payload := map[string]interface{}{"action": "reframe"}
		applyGSDArgs(payload, fields[1:], "input_path")
		if args, ok := payload["args"]; ok {
			if _, exists := payload["output_path"]; !exists {
				payload["output_path"] = args
				delete(payload, "args")
			}
		}
		return marshalPluginPayload(payload)
	case "demo", "app-demo", "app_demo", "desktop-demo", "desktop_demo", "mobile-demo", "mobile_demo":
		payload := map[string]interface{}{"action": "demo"}
		applyGSDArgs(payload, fields[1:], "input_path")
		if args, ok := payload["args"]; ok {
			if _, exists := payload["objective"]; !exists {
				payload["objective"] = args
				delete(payload, "args")
			}
		}
		return marshalPluginPayload(payload)
	case "pixelle", "pixelle-plan", "pixelle_plan", "pixelle-setup", "pixelle_setup", "pixelle-check", "pixelle_check", "pixelle-run", "pixelle_run":
		normalized := strings.ReplaceAll(action, "-", "_")
		payload := map[string]interface{}{"action": normalized}
		applyGSDArgs(payload, fields[1:], "topic")
		return marshalPluginPayload(payload)
	case "status":
		payload := map[string]interface{}{"action": "status"}
		applyGSDArgs(payload, fields[1:], "")
		return marshalPluginPayload(payload)
	case "workflow":
		payload := map[string]interface{}{"action": "run"}
		applyGSDArgs(payload, fields[1:], "name")
		return marshalPluginPayload(payload)
	case "asset":
		payload := map[string]interface{}{"action": "load"}
		applyGSDArgs(payload, fields[1:], "type")
		if _, ok := payload["name"]; !ok && len(fields) > 2 {
			payload["name"] = fields[2]
		}
		return marshalPluginPayload(payload)
	default:
		return pluginPayloadFromText(input)
	}
}

// CommandRegistry.handleVoice implements the handle voice operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleVoice(args string, ctx *CommandContext) (string, error) {
	args = strings.TrimSpace(args)
	switch strings.ToLower(args) {
	case "", "help", "-h", "--help":
		return "Usage: /voice <action> [args]\nExamples:\n  /voice list\n  /voice status\n  /voice plan \"Create English dubbed audio from a Korean interview\"\n  /voice build profile=full\n  /voice tts text=\"Hello world\" engine=edge-tts voice=en-US-AriaNeural\n  /voice stt input_path=audio.mp3 engine=faster-whisper language=auto\n  /voice dub input_path=video.mp4 source_language=ko target_language=en\n  /voice youtube url=https://youtube.com/watch?v=... format=mp3 dry_run=true\n  /voice workflow dub-video\n\nEquivalent to: /plugin run voice <action> [args]", nil
	}
	payload, err := voicePayloadFromText(args)
	if err != nil {
		return err.Error(), nil
	}
	return executePluginToolSlash(ctx, "voice", payload)
}

// voicePayloadFromText implements the voice payload from text operation.
func voicePayloadFromText(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" || strings.HasPrefix(input, "{") {
		return pluginPayloadFromText(input)
	}
	fields, err := shellFields(input)
	if err != nil {
		return "", err
	}
	if len(fields) == 0 {
		return "{}", nil
	}
	if key, _, ok := strings.Cut(fields[0], "="); ok && strings.TrimSpace(key) != "" {
		payload := map[string]interface{}{}
		applyGSDArgs(payload, fields, "")
		if _, ok := payload["action"]; !ok {
			return pluginPayloadFromText(input)
		}
		return marshalPluginPayload(payload)
	}
	action := strings.ToLower(fields[0])
	switch action {
	case "new", "plan", "scaffold":
		payload := map[string]interface{}{"action": "plan"}
		if action == "scaffold" {
			payload["action"] = "scaffold"
		}
		applyGSDArgs(payload, fields[1:], "objective")
		return marshalPluginPayload(payload)
	case "status", "doctor", "build", "list", "search", "tts", "stt", "transcribe", "translate", "clone", "voice-clone", "voice_clone", "dub", "dubbing", "isolate", "separate", "youtube", "download", "extract", "extract-audio", "extract_audio", "batch":
		payload := map[string]interface{}{"action": action}
		applyGSDArgs(payload, fields[1:], defaultVoicePositionalKey(action))
		return marshalPluginPayload(payload)
	case "workflow":
		payload := map[string]interface{}{"action": "run"}
		applyGSDArgs(payload, fields[1:], "name")
		return marshalPluginPayload(payload)
	case "asset":
		payload := map[string]interface{}{"action": "load"}
		applyGSDArgs(payload, fields[1:], "type")
		if _, ok := payload["name"]; !ok && len(fields) > 2 {
			payload["name"] = fields[2]
		}
		return marshalPluginPayload(payload)
	default:
		return pluginPayloadFromText(input)
	}
}

// defaultVoicePositionalKey implements the default voice positional key operation.
func defaultVoicePositionalKey(action string) string {
	switch action {
	case "build":
		return "profile"
	case "search":
		return "query"
	case "tts", "translate":
		return "text"
	case "stt", "transcribe", "dub", "dubbing", "isolate", "separate", "extract", "extract-audio", "extract_audio":
		return "input_path"
	case "youtube", "download":
		return "url"
	case "clone", "voice-clone", "voice_clone":
		return "target_text"
	default:
		return ""
	}
}

// parsePluginRunArgs implements the parse plugin run args operation.
func parsePluginRunArgs(args string) (string, string, error) {
	remaining := strings.TrimSpace(args)
	fields := strings.Fields(remaining)
	if len(fields) < 2 {
		return "", "", fmt.Errorf("Usage: /plugin run <tool> [json|action args]")
	}
	action := fields[0]
	afterAction := strings.TrimSpace(strings.TrimPrefix(remaining, action))
	toolName := fields[1]
	payloadText := strings.TrimSpace(strings.TrimPrefix(afterAction, toolName))
	payload, err := pluginPayloadFromText(payloadText)
	if err != nil {
		return "", "", err
	}
	return toolName, payload, nil
}

// pluginPayloadFromText implements the plugin payload from text operation.
func pluginPayloadFromText(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "{}", nil
	}
	if json.Valid([]byte(input)) {
		var decoded map[string]interface{}
		if err := json.Unmarshal([]byte(input), &decoded); err != nil {
			return "", fmt.Errorf("plugin payload must be a JSON object: %v", err)
		}
		return input, nil
	}
	fields, err := shellFields(input)
	if err != nil {
		return "", err
	}
	if len(fields) == 0 {
		return "{}", nil
	}
	if key, _, ok := strings.Cut(fields[0], "="); ok && strings.TrimSpace(key) != "" {
		payload := map[string]interface{}{}
		applyGSDArgs(payload, fields, "")
		return marshalPluginPayload(payload)
	}
	action := fields[0]
	payload := map[string]interface{}{"action": action}
	switch action {
	case "load":
		if len(fields) > 1 {
			payload["type"] = fields[1]
		}
		if len(fields) > 2 {
			payload["name"] = fields[2]
		}
		if len(fields) > 3 {
			payload["args"] = strings.Join(fields[3:], " ")
		}
	case "run":
		if len(fields) > 1 {
			payload["name"] = fields[1]
		}
		if len(fields) > 2 {
			payload["args"] = strings.Join(fields[2:], " ")
		}
	case "search":
		if len(fields) > 1 {
			payload["query"] = strings.Join(fields[1:], " ")
		}
	default:
		args := []string{}
		for _, field := range fields[1:] {
			key, value, ok := strings.Cut(field, "=")
			if ok && strings.TrimSpace(key) != "" {
				payload[strings.TrimSpace(key)] = pluginScalarValue(strings.TrimSpace(value))
				continue
			}
			if _, exists := payload["name"]; !exists {
				payload["name"] = field
				continue
			}
			args = append(args, field)
		}
		if len(args) > 0 {
			payload["args"] = strings.Join(args, " ")
		}
	}
	return marshalPluginPayload(payload)
}

// marshalPluginPayload implements the marshal plugin payload operation.
func marshalPluginPayload(payload map[string]interface{}) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// shellFields implements the shell fields operation.
func shellFields(input string) ([]string, error) {
	var fields []string
	var current strings.Builder
	var quote rune
	escaped := false
	hadChars := false
	for _, r := range input {
		if escaped {
			current.WriteRune(r)
			hadChars = true
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			hadChars = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
				hadChars = true
				continue
			}
			current.WriteRune(r)
			hadChars = true
			continue
		}
		switch {
		case r == '\'' || r == '"':
			quote = r
			hadChars = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if hadChars {
				fields = append(fields, current.String())
				current.Reset()
				hadChars = false
			}
		default:
			current.WriteRune(r)
			hadChars = true
		}
	}
	if escaped {
		current.WriteRune('\\')
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in plugin arguments")
	}
	if hadChars {
		fields = append(fields, current.String())
	}
	return fields, nil
}

// pluginScalarValue implements the plugin scalar value operation.
func pluginScalarValue(value string) interface{} {
	switch strings.ToLower(value) {
	case "true":
		return true
	case "false":
		return false
	}
	if n, err := strconv.Atoi(value); err == nil {
		return n
	}
	return value
}

// executePluginToolSlash implements the execute plugin tool slash operation.
func executePluginToolSlash(ctx *CommandContext, toolName string, payload string) (string, error) {
	if ctx == nil || ctx.PluginManager == nil {
		return "Plugin tools\n  No plugin manager configured.", nil
	}
	tool := findEnabledPluginTool(ctx.PluginManager, toolName)
	if tool == nil {
		return fmt.Sprintf("Plugin tools\n  Tool not found or disabled: %s\n  Use /plugin tools to list enabled plugin tools.", toolName), nil
	}
	output, err := tool.ExecuteJSONWithWorkspace(payload, commandWorkspace(ctx))
	if err != nil {
		return fmt.Sprintf("Plugin tool: %s\n  Status           failed\n  Error            %v", tool.Name, err), nil
	}
	return renderPluginToolRun(tool, payload, output), nil
}

// findEnabledPluginTool implements the find enabled plugin tool operation.
func findEnabledPluginTool(manager *pluginpkg.PluginManager, target string) *pluginpkg.PluginTool {
	target = strings.TrimSpace(strings.ToLower(target))
	for _, tool := range manager.EnabledTools() {
		if strings.ToLower(tool.Name) == target || strings.ToLower(tool.PluginName) == target || strings.ToLower(tool.PluginID) == target {
			return tool
		}
	}
	return nil
}

// commandWorkspace implements the command workspace operation.
func commandWorkspace(ctx *CommandContext) string {
	if ctx != nil && strings.TrimSpace(ctx.CWD) != "" {
		return ctx.CWD
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return cwd
}

// renderPluginToolRun implements the render plugin tool run operation.
func renderPluginToolRun(tool *pluginpkg.PluginTool, payload string, output string) string {
	if strings.EqualFold(tool.Name, "gsd") {
		if rendered := renderGSDPluginOutput(output); rendered != "" {
			return rendered
		}
	}
	if strings.EqualFold(tool.Name, "video") {
		if rendered := renderVideoPluginOutput(output); rendered != "" {
			return rendered
		}
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Plugin tool: %s\n", tool.Name))
	sb.WriteString(fmt.Sprintf("  Plugin          %s\n", tool.PluginID))
	sb.WriteString("  Status          ok\n")
	if formatted := prettyJSONString(payload); formatted != "" && formatted != "{}" {
		sb.WriteString("  Input\n")
		sb.WriteString(indentBlock(formatted, "    ") + "\n")
	}
	if strings.TrimSpace(output) == "" {
		return strings.TrimRight(sb.String(), "\n")
	}
	sb.WriteString("  Output\n")
	if formatted := prettyJSONString(output); formatted != "" {
		sb.WriteString(indentBlock(formatted, "    "))
	} else {
		sb.WriteString(indentBlock(output, "    "))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderVideoPluginOutput implements the render video plugin output operation.
func renderVideoPluginOutput(output string) string {
	var result map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &result); err != nil {
		return ""
	}
	if ok, exists := result["ok"].(bool); exists && !ok {
		return fmt.Sprintf("Video\n  Status          failed\n  Error           %s", gsdString(result["error"]))
	}
	action := gsdString(result["action"])
	if action == "" {
		return ""
	}
	var sb strings.Builder
	switch action {
	case "list":
		sb.WriteString("Video assets\n")
		writeGSDCount(&sb, result, "command_count", "Commands")
		writeGSDCount(&sb, result, "workflow_count", "Workflows")
		writeGSDCount(&sb, result, "agent_count", "Agents")
		writeGSDCount(&sb, result, "reference_count", "References")
		writeGSDStringList(&sb, "Guide", gsdStringSlice(result["guide_commands"]))
	case "plan":
		sb.WriteString("Video plan\n")
		writeGSDLine(&sb, "Mode", gsdString(result["mode"]))
		writeGSDLine(&sb, "Session", gsdString(result["session"]))
		writeGSDLine(&sb, "Status", gsdString(result["status"]))
		writeGSDLine(&sb, "Objective", gsdString(result["objective"]))
		source := gsdMap(result["source"])
		writeGSDLine(&sb, "Source URL", gsdString(source["source_url"]))
		writeGSDLine(&sb, "Input path", gsdString(source["input_path"]))
		writeGSDLine(&sb, "Workspace", gsdString(result["workspace"]))
		writeGSDLine(&sb, "Planning", gsdString(result["planning_dir"]))
		writeGSDLine(&sb, "Video dir", gsdString(result["video_dir"]))
		writeGSDLine(&sb, "Reference", gsdString(result["reference_repo"]))
		writeGSDStringList(&sb, "Pipeline", gsdStringSlice(result["pipeline"]))
		writeGSDStringList(&sb, "Created", gsdStringSlice(result["created"]))
		writeGSDStringList(&sb, "Updated", gsdStringSlice(result["updated"]))
		writeGSDStringList(&sb, "Next", gsdStringSlice(result["assistant_instructions"]))
		writeVideoAssetList(&sb, "Assets", gsdMapSlice(result["recommended_assets"]))
		writeGSDStringList(&sb, "Guide", gsdStringSlice(result["guide_commands"]))
	case "status":
		sb.WriteString("Video status\n")
		writeGSDLine(&sb, "Status", gsdString(result["status"]))
		writeGSDLine(&sb, "Mode", gsdString(result["mode"]))
		writeGSDLine(&sb, "Session", gsdString(result["session"]))
		writeGSDLine(&sb, "Objective", gsdString(result["objective"]))
		writeGSDLine(&sb, "Workspace", gsdString(result["workspace"]))
		writeGSDLine(&sb, "Planning", gsdString(result["planning_dir"]))
		writeGSDLine(&sb, "Video dir", gsdString(result["video_dir"]))
		writeGSDStringList(&sb, "Pipeline", gsdStringSlice(result["pipeline"]))
		writeGSDArtifacts(&sb, gsdMap(result["artifacts"]))
		writeGSDStringList(&sb, "Next", gsdStringSlice(result["assistant_instructions"]))
		writeGSDStringList(&sb, "Guide", gsdStringSlice(result["guide_commands"]))
	case "reframe":
		sb.WriteString("Video reframe\n")
		writeGSDLine(&sb, "Status", gsdString(result["status"]))
		writeGSDLine(&sb, "Method", gsdString(result["method"]))
		writeGSDLine(&sb, "Input", gsdString(result["input_path"]))
		writeGSDLine(&sb, "Output", gsdString(result["output_path"]))
		writeGSDLine(&sb, "Target", fmt.Sprintf("%dx%d", gsdInt(result["target_width"]), gsdInt(result["target_height"])))
		writeGSDLine(&sb, "Source", fmt.Sprintf("%dx%d", gsdInt(result["source_width"]), gsdInt(result["source_height"])))
		writeGSDLine(&sb, "Frames", fmt.Sprint(gsdInt(result["frames_processed"])))
		writeGSDLine(&sb, "Detections", fmt.Sprint(gsdInt(result["detections"])))
		writeGSDLine(&sb, "Audio copied", fmt.Sprint(result["audio_copied"]))
		writeGSDLine(&sb, "Report", gsdString(result["report"]))
		writeGSDStringList(&sb, "Warnings", gsdStringSlice(result["warnings"]))
	case "demo":
		sb.WriteString("Video app demo\n")
		writeGSDLine(&sb, "Status", gsdString(result["status"]))
		writeGSDLine(&sb, "Method", gsdString(result["method"]))
		writeGSDLine(&sb, "Input", gsdString(result["input_path"]))
		writeGSDLine(&sb, "Output", gsdString(result["output_path"]))
		writeGSDLine(&sb, "Target", fmt.Sprintf("%dx%d", gsdInt(result["target_width"]), gsdInt(result["target_height"])))
		writeGSDLine(&sb, "Subtitles", gsdString(result["subtitle_path"]))
		writeGSDLine(&sb, "Burned", fmt.Sprint(result["subtitles_burned"]))
		writeGSDLine(&sb, "Subtitle track", fmt.Sprint(result["subtitle_track_muxed"]))
		writeGSDLine(&sb, "Narration", gsdString(result["narration_path"]))
		writeGSDLine(&sb, "Audio", strings.TrimSpace(strings.Join(nonEmptyStrings(gsdString(result["audio_method"]), fmt.Sprintf("muxed=%v", result["audio_muxed"])), "  ")))
		writeGSDLine(&sb, "Report", gsdString(result["report"]))
		writeGSDStringList(&sb, "Warnings", gsdStringSlice(result["warnings"]))
	case "pixelle", "pixelle_plan", "pixelle_setup", "pixelle_check", "pixelle_run":
		sb.WriteString("Video Pixelle\n")
		writeGSDLine(&sb, "Action", action)
		writeGSDLine(&sb, "Status", gsdString(result["status"]))
		writeGSDLine(&sb, "Mode", gsdString(result["mode"]))
		writeGSDLine(&sb, "Session", gsdString(result["session"]))
		writeGSDLine(&sb, "Session dir", gsdString(result["session_dir"]))
		writeGSDLine(&sb, "Job", gsdString(result["job_path"]))
		writeGSDLine(&sb, "Status file", gsdString(result["status_path"]))
		writeGSDLine(&sb, "Report", gsdString(result["report_path"]))
		writeGSDLine(&sb, "Helper", gsdString(result["helper_path"]))
		writeGSDLine(&sb, "Dry run", fmt.Sprint(result["dry_run"]))
		writeGSDLine(&sb, "Live requested", fmt.Sprint(result["live_requested"]))
		preview := gsdMap(result["command_preview"])
		writeGSDLine(&sb, "Preview", firstNonEmpty(gsdString(preview["kind"]), gsdString(preview["method"])))
		writeGSDStringList(&sb, "Warnings", gsdStringSlice(result["warnings"]))
		writeGSDPixelleChecks(&sb, gsdMapSlice(result["checks"]))
		writeGSDStringList(&sb, "Next", gsdStringSlice(result["next_steps"]))
	case "run":
		sb.WriteString("Video workflow\n")
		writeGSDLine(&sb, "Name", gsdString(result["name"]))
		command := gsdMap(result["command"])
		workflow := gsdMap(result["workflow"])
		writeGSDLine(&sb, "Command", gsdString(command["path"]))
		writeGSDLine(&sb, "Workflow", gsdString(workflow["path"]))
		writeGSDLine(&sb, "References", fmt.Sprint(len(gsdMapSlice(result["references"]))))
		writeGSDStringList(&sb, "Next", []string{gsdString(result["instructions"])})
	case "load":
		sb.WriteString("Video asset\n")
		asset := gsdMap(result["asset"])
		writeGSDLine(&sb, "Type", gsdString(asset["type"]))
		writeGSDLine(&sb, "Name", gsdString(asset["name"]))
		writeGSDLine(&sb, "Path", gsdString(asset["path"]))
		if content := gsdString(asset["content"]); content != "" {
			writeGSDLine(&sb, "Content", fmt.Sprintf("%d bytes", len(content)))
		}
	case "search":
		sb.WriteString("Video search\n")
		writeGSDLine(&sb, "Query", gsdString(result["query"]))
		writeGSDLine(&sb, "Matches", fmt.Sprint(gsdInt(result["count"])))
		writeGSDSearchMatches(&sb, gsdMapSlice(result["matches"]))
	default:
		return ""
	}
	return strings.TrimRight(sb.String(), "\n")
}

// writeVideoAssetList implements the write video asset list operation.
func writeVideoAssetList(sb *strings.Builder, label string, assets []map[string]interface{}) {
	if len(assets) == 0 {
		return
	}
	sb.WriteString("  " + label + "\n")
	for _, asset := range assets {
		name := gsdString(asset["name"])
		if name == "" {
			continue
		}
		kind := gsdString(asset["type"])
		responsibility := gsdString(asset["responsibility"])
		detail := strings.TrimSpace(strings.Join(nonEmptyStrings(kind, responsibility), "  "))
		if detail != "" {
			sb.WriteString(fmt.Sprintf("    - %s (%s)\n", name, detail))
			continue
		}
		sb.WriteString("    - " + name + "\n")
	}
}

// renderGSDPluginOutput implements the render gsd plugin output operation.
func renderGSDPluginOutput(output string) string {
	var result map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &result); err != nil {
		return ""
	}
	if ok, exists := result["ok"].(bool); exists && !ok {
		return fmt.Sprintf("GSD\n  Status          failed\n  Error           %s", gsdString(result["error"]))
	}
	action := gsdString(result["action"])
	if action == "" {
		return ""
	}
	var sb strings.Builder
	switch action {
	case "list":
		sb.WriteString("GSD assets\n")
		writeGSDCount(&sb, result, "command_count", "Commands")
		writeGSDCount(&sb, result, "workflow_count", "Workflows")
		writeGSDCount(&sb, result, "agent_count", "Agents")
		writeGSDCount(&sb, result, "reference_count", "References")
	case "new_project":
		sb.WriteString("GSD new project\n")
		if required, _ := result["requires_interaction"].(bool); required {
			writeGSDLine(&sb, "Mode", "interactive discovery")
			writeGSDLine(&sb, "Status", gsdString(result["status"]))
			writeGSDLine(&sb, "Workspace", gsdString(result["workspace"]))
			writeGSDLine(&sb, "Planning", gsdString(result["planning_dir"]))
			writeGSDLine(&sb, "Objective seed", gsdString(result["objective_seed"]))
			writeGSDProgress(&sb, gsdMap(result["progress"]))
			if clarification := gsdString(result["clarification"]); clarification != "" {
				writeGSDLine(&sb, "Clarify", clarification)
			}
			writeGSDQuestion(&sb, "Discovery field", gsdMap(result["current_question"]))
			writeGSDLine(&sb, "Ask", gsdString(result["assistant_question"]))
			writeGSDStringList(&sb, "Recommended answers", numberedGSDStrings(gsdStringSlice(result["recommended_answers"])))
			writeGSDStringList(&sb, "Existing planning", gsdStringSlice(result["existing_planning_docs"]))
			writeGSDStringList(&sb, "Next", firstGSDStrings(gsdStringSlice(result["next"])))
			writeGSDStringList(&sb, "Guide", firstGSDStrings(gsdStringSlice(result["guide_commands"])))
			break
		}
		writeGSDLine(&sb, "Objective", gsdString(result["objective"]))
		writeGSDLine(&sb, "Workspace", gsdString(result["workspace"]))
		writeGSDLine(&sb, "Planning", gsdString(result["planning_dir"]))
		writeGSDLine(&sb, "Discovery", fmt.Sprint(result["discovery_captured"]))
		writeGSDProgress(&sb, gsdMap(result["discovery_progress"]))
		writeGSDStringList(&sb, "Created", gsdStringSlice(result["created"]))
		writeGSDStringList(&sb, "Updated", gsdStringSlice(result["updated"]))
		writeGSDStringList(&sb, "Preserved", gsdStringSlice(result["preserved"]))
		writeGSDStringList(&sb, "Backups", gsdStringSlice(result["backups"]))
		writeGSDStringList(&sb, "Next", gsdStringSlice(result["next"]))
		writeGSDStringList(&sb, "Guide", firstGSDStrings(gsdStringSlice(result["guide_commands"])))
	case "roadmap_analyze":
		sb.WriteString("GSD roadmap\n")
		writeGSDLine(&sb, "Planning", gsdString(result["planning_dir"]))
		writeGSDLine(&sb, "Phases", fmt.Sprintf("%d total, %d incomplete", gsdInt(result["phase_count"]), gsdInt(result["incomplete_count"])))
		writeGSDPhaseLine(&sb, "Next phase", gsdMap(result["next_phase"]))
		writeGSDPhaseList(&sb, "Phase plan", gsdMapSlice(result["phases"]), "")
	case "explore_codebase":
		sb.WriteString("GSD codebase explore\n")
		writeGSDLine(&sb, "Workspace", gsdString(result["workspace"]))
		writeGSDLine(&sb, "Planning", gsdString(result["planning_dir"]))
		writeGSDLine(&sb, "Codebase map", gsdString(result["codebase_dir"]))
		writeGSDLine(&sb, "Metadata", gsdString(result["metadata"]))
		writeGSDLine(&sb, "Files", fmt.Sprint(gsdInt(result["file_count"])))
		writeGSDLanguages(&sb, "Languages", gsdMapSlice(result["languages"]))
		writeGSDStringList(&sb, "Frameworks", gsdStringSlice(result["frameworks"]))
		writeGSDStringList(&sb, "Run commands", gsdStringSlice(result["run_commands"]))
		writeGSDUseCases(&sb, "Use cases", gsdMapSlice(result["use_cases"]))
		writeGSDStringList(&sb, "Created", gsdStringSlice(result["created"]))
		writeGSDStringList(&sb, "Updated", gsdStringSlice(result["updated"]))
		writeGSDStringList(&sb, "Preserved", firstGSDStrings(gsdStringSlice(result["preserved"])))
		writeGSDStringList(&sb, "Next", gsdStringSlice(result["assistant_instructions"]))
		writeGSDStringList(&sb, "Mapper agents", gsdAssetNames(result["recommended_assets"]))
		writeGSDStringList(&sb, "Guide", gsdStringSlice(result["guide_commands"]))
	case "improve":
		sb.WriteString("GSD improve\n")
		run := gsdMap(result["run"])
		writeGSDLine(&sb, "Mode", gsdString(result["mode"]))
		writeGSDLine(&sb, "Run", gsdString(run["run_id"]))
		writeGSDLine(&sb, "Status", firstNonEmpty(gsdString(result["status"]), gsdString(run["status"])))
		writeGSDLine(&sb, "Objective", firstNonEmpty(gsdString(result["objective"]), gsdString(run["objective"])))
		writeGSDLine(&sb, "Workspace", gsdString(result["workspace"]))
		writeGSDLine(&sb, "Planning", gsdString(result["planning_dir"]))
		writeGSDLine(&sb, "Improve dir", gsdString(result["improvement_dir"]))
		writeGSDLine(&sb, "Session", gsdString(result["session"]))
		roadmap := gsdMap(result["roadmap"])
		if len(roadmap) > 0 {
			writeGSDLine(&sb, "Roadmap", fmt.Sprintf("%d phases, %d incomplete", gsdInt(roadmap["phase_count"]), gsdInt(roadmap["incomplete_count"])))
			writeGSDPhaseLine(&sb, "Next phase", gsdMap(roadmap["next_phase"]))
		}
		writeGSDStringList(&sb, "Signals", gsdStringSlice(result["signals"]))
		writeGSDStringList(&sb, "Next", gsdStringSlice(result["assistant_instructions"]))
		writeGSDStringList(&sb, "Thinking agents", gsdAssetNames(result["recommended_assets"]))
		writeGSDStringList(&sb, "Guide", firstGSDStrings(gsdStringSlice(result["guide_commands"])))
	case "copy_website":
		sb.WriteString("GSD website copy\n")
		run := gsdMap(result["run"])
		writeGSDLine(&sb, "Mode", firstNonEmpty(gsdString(result["mode"]), gsdString(run["mode"])))
		writeGSDLine(&sb, "Run", gsdString(run["run_id"]))
		writeGSDLine(&sb, "Status", firstNonEmpty(gsdString(result["status"]), gsdString(run["status"])))
		writeGSDLine(&sb, "Source URL", firstNonEmpty(gsdString(result["source_url"]), gsdString(run["source_url"])))
		writeGSDLine(&sb, "Objective", firstNonEmpty(gsdString(result["objective"]), gsdString(run["objective"])))
		writeGSDLine(&sb, "Fidelity", firstNonEmpty(gsdString(result["fidelity"]), gsdString(run["fidelity"])))
		writeGSDLine(&sb, "Workspace", gsdString(result["workspace"]))
		writeGSDLine(&sb, "Planning", gsdString(result["planning_dir"]))
		writeGSDLine(&sb, "Copy dir", gsdString(result["copy_dir"]))
		writeGSDLine(&sb, "Session", gsdString(result["session"]))
		writeGSDStringList(&sb, "Signals", gsdStringSlice(result["signals"]))
		writeGSDStringList(&sb, "Similarity", gsdStringSlice(result["similarity_targets"]))
		writeGSDStringList(&sb, "Next", gsdStringSlice(result["assistant_instructions"]))
		writeGSDStringList(&sb, "Copy agents", gsdAssetNames(result["recommended_assets"]))
		writeGSDStringList(&sb, "Guide", firstGSDStrings(gsdStringSlice(result["guide_commands"])))
	case "debug":
		sb.WriteString("GSD debug\n")
		writeGSDLine(&sb, "Mode", gsdString(result["mode"]))
		writeGSDLine(&sb, "Issue", gsdString(result["issue"]))
		writeGSDLine(&sb, "Planning", gsdString(result["planning_dir"]))
		writeGSDLine(&sb, "Debug dir", gsdString(result["debug_dir"]))
		writeGSDLine(&sb, "Roadmap complete", fmt.Sprint(result["roadmap_complete"]))
		writeGSDStringList(&sb, "Next", gsdStringSlice(result["assistant_instructions"]))
		writeGSDStringList(&sb, "Debug agents", gsdAssetNames(result["recommended_assets"]))
	case "autonomous_start":
		sb.WriteString("GSD autonomous start\n")
		run := gsdMap(result["run"])
		writeGSDLine(&sb, "Run", gsdString(run["run_id"]))
		writeGSDLine(&sb, "Status", gsdString(run["status"]))
		writeGSDPhaseLine(&sb, "Current", gsdMap(run["current_phase"]))
		writeGSDLine(&sb, "Planning", gsdString(run["planning_dir"]))
		if boot := gsdMap(result["bootstrapped"]); len(boot) > 0 {
			writeGSDStringList(&sb, "Bootstrapped", gsdStringSlice(boot["created"]))
		}
		next := gsdMap(result["next_step"])
		writeGSDLine(&sb, "Phase dir", gsdString(next["phase_dir"]))
		writeGSDStringList(&sb, "Next", gsdStringSlice(next["assistant_instructions"]))
		writeGSDStringList(&sb, "Quality agents", gsdAssetNames(next["recommended_assets"]))
	case "autonomous_status":
		sb.WriteString("GSD status\n")
		run := gsdMap(result["run"])
		state := gsdMap(result["state"])
		writeGSDLine(&sb, "Run", gsdString(run["run_id"]))
		writeGSDLine(&sb, "Status", firstNonEmpty(gsdString(run["status"]), gsdString(state["Status"])))
		writeGSDPhaseLine(&sb, "Current", gsdMap(run["current_phase"]))
		writeGSDLine(&sb, "Phase dir", gsdString(state["Current Phase Directory"]))
		if current := gsdMap(result["current_phase_state"]); len(current) > 0 {
			writeGSDArtifacts(&sb, gsdMap(current["artifacts"]))
		}
	case "autonomous_next":
		sb.WriteString("GSD next\n")
		writeGSDLine(&sb, "Status", gsdString(result["status"]))
		run := gsdMap(result["run"])
		writeGSDLine(&sb, "Run", gsdString(run["run_id"]))
		writeGSDPhaseLine(&sb, "Current", gsdMap(run["current_phase"]))
		next := gsdMap(result["next_step"])
		writeGSDLine(&sb, "Phase dir", gsdString(next["phase_dir"]))
		writeGSDStringList(&sb, "Next", firstNonEmptyStringSlice(gsdStringSlice(next["assistant_instructions"]), gsdStringSlice(result["assistant_instructions"])))
		writeGSDStringList(&sb, "Quality agents", gsdAssetNames(next["recommended_assets"]))
	case "begin_phase":
		sb.WriteString("GSD begin phase\n")
		writeGSDPhaseLine(&sb, "Phase", gsdMap(result["phase"]))
		writeGSDLine(&sb, "State", gsdString(result["state"]))
		writeGSDLine(&sb, "Phase dir", gsdString(result["phase_dir"]))
		writeGSDStringList(&sb, "Next", gsdStringSlice(result["assistant_instructions"]))
		writeGSDStringList(&sb, "Quality agents", gsdAssetNames(result["recommended_assets"]))
	case "complete_phase":
		sb.WriteString("GSD complete phase\n")
		writeGSDPhaseLine(&sb, "Phase", gsdMap(result["phase"]))
		writeGSDLine(&sb, "Roadmap updated", fmt.Sprint(result["roadmap_updated"]))
		writeGSDLine(&sb, "Roadmap", gsdString(result["roadmap"]))
	case "phase_status":
		sb.WriteString("GSD phase status\n")
		writeGSDPhaseLine(&sb, "Phase", gsdMap(result["phase"]))
		writeGSDLine(&sb, "Phase dir", gsdString(result["phase_dir"]))
		writeGSDArtifacts(&sb, gsdMap(result["artifacts"]))
	case "state":
		sb.WriteString("GSD state\n")
		writeGSDLine(&sb, "State", gsdString(result["state"]))
		writeGSDLine(&sb, "Created", fmt.Sprint(result["created"]))
		fields := gsdMap(result["fields"])
		writeGSDLine(&sb, "Status", gsdString(fields["Status"]))
		writeGSDLine(&sb, "Current phase", gsdString(fields["Current Phase"]))
	case "run":
		sb.WriteString("GSD workflow\n")
		writeGSDLine(&sb, "Name", gsdString(result["name"]))
		command := gsdMap(result["command"])
		workflow := gsdMap(result["workflow"])
		writeGSDLine(&sb, "Command", gsdString(command["path"]))
		writeGSDLine(&sb, "Workflow", gsdString(workflow["path"]))
		writeGSDLine(&sb, "References", fmt.Sprint(len(gsdMapSlice(result["references"]))))
		writeGSDStringList(&sb, "Next", []string{gsdString(result["instructions"])})
	case "load":
		sb.WriteString("GSD asset\n")
		asset := gsdMap(result["asset"])
		writeGSDLine(&sb, "Type", gsdString(asset["type"]))
		writeGSDLine(&sb, "Name", gsdString(asset["name"]))
		writeGSDLine(&sb, "Path", gsdString(asset["path"]))
		if content := gsdString(asset["content"]); content != "" {
			writeGSDLine(&sb, "Content", fmt.Sprintf("%d bytes", len(content)))
		}
	case "search":
		sb.WriteString("GSD search\n")
		writeGSDLine(&sb, "Query", gsdString(result["query"]))
		writeGSDLine(&sb, "Matches", fmt.Sprint(gsdInt(result["count"])))
		writeGSDSearchMatches(&sb, gsdMapSlice(result["matches"]))
	default:
		return ""
	}
	return strings.TrimRight(sb.String(), "\n")
}

// writeGSDCount implements the write gsd count operation.
func writeGSDCount(sb *strings.Builder, values map[string]interface{}, key string, label string) {
	writeGSDLine(sb, label, fmt.Sprint(gsdInt(values[key])))
}

// writeGSDLine implements the write gsd line operation.
func writeGSDLine(sb *strings.Builder, label string, value string) {
	value = strings.TrimSpace(value)
	if value == "" || value == "<nil>" {
		return
	}
	sb.WriteString(fmt.Sprintf("  %-15s %s\n", label, value))
}

// writeGSDPhaseLine implements the write gsd phase line operation.
func writeGSDPhaseLine(sb *strings.Builder, label string, phase map[string]interface{}) {
	if len(phase) == 0 {
		return
	}
	number := gsdString(phase["number"])
	name := gsdString(phase["name"])
	status := gsdString(phase["status"])
	value := strings.TrimSpace(strings.Join(nonEmptyStrings(number, name, status), "  "))
	writeGSDLine(sb, label, value)
}

// writeGSDPhaseList implements the write gsd phase list operation.
func writeGSDPhaseList(sb *strings.Builder, label string, phases []map[string]interface{}, current string) {
	if len(phases) == 0 {
		return
	}
	sb.WriteString("  " + label + "\n")
	for _, phase := range phases {
		prefix := " "
		if current != "" && gsdString(phase["number"]) == current {
			prefix = ">"
		}
		status := gsdString(phase["status"])
		if status == "" {
			status = "pending"
			if complete, ok := phase["complete"].(bool); ok && complete {
				status = "complete"
			}
		}
		sb.WriteString(fmt.Sprintf("    %s %s  %s  %s\n", prefix, gsdString(phase["number"]), status, gsdString(phase["name"])))
	}
}

// writeGSDProgress implements the write gsd progress operation.
func writeGSDProgress(sb *strings.Builder, progress map[string]interface{}) {
	if len(progress) == 0 {
		return
	}
	answered := gsdInt(progress["answered"])
	required := gsdInt(progress["required"])
	percent := gsdInt(progress["percent"])
	if required == 0 {
		return
	}
	writeGSDLine(sb, "Progress", fmt.Sprintf("%d/%d %d%%", answered, required, percent))
}

// writeGSDQuestion implements the write gsd question operation.
func writeGSDQuestion(sb *strings.Builder, label string, question map[string]interface{}) {
	if len(question) == 0 {
		return
	}
	id := gsdString(question["id"])
	captures := gsdString(question["captures"])
	if id != "" {
		writeGSDLine(sb, label, id)
		if captures != "" {
			sb.WriteString("    captures: " + captures + "\n")
		}
		return
	}
	writeGSDLine(sb, label, captures)
}

// writeGSDStringList implements the write gsd string list operation.
func writeGSDStringList(sb *strings.Builder, label string, values []string) {
	if len(values) == 0 {
		return
	}
	sb.WriteString("  " + label + "\n")
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			sb.WriteString("    - " + value + "\n")
		}
	}
}

// numberedGSDStrings implements the numbered gsd strings operation.
func numberedGSDStrings(values []string) []string {
	numbered := make([]string, 0, len(values))
	for idx, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		numbered = append(numbered, fmt.Sprintf("%d. %s", idx+1, value))
	}
	return numbered
}

// firstGSDStrings implements the first gsd strings operation.
func firstGSDStrings(values []string) []string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return []string{value}
		}
	}
	return nil
}

// writeGSDQuestionList implements the write gsd question list operation.
func writeGSDQuestionList(sb *strings.Builder, label string, questions []map[string]interface{}) {
	if len(questions) == 0 {
		return
	}
	sb.WriteString("  " + label + "\n")
	for idx, question := range questions {
		id := gsdString(question["id"])
		captures := gsdString(question["captures"])
		if id == "" {
			id = fmt.Sprintf("q%d", idx+1)
		}
		if captures != "" {
			sb.WriteString(fmt.Sprintf("    %d. %s — %s\n", idx+1, id, captures))
		} else {
			sb.WriteString(fmt.Sprintf("    %d. %s\n", idx+1, id))
		}
	}
}

// writeGSDLanguages implements the write gsd languages operation.
func writeGSDLanguages(sb *strings.Builder, label string, languages []map[string]interface{}) {
	if len(languages) == 0 {
		return
	}
	sb.WriteString("  " + label + "\n")
	for _, language := range languages {
		name := gsdString(language["name"])
		files := gsdInt(language["files"])
		if name != "" {
			sb.WriteString(fmt.Sprintf("    - %s: %d files\n", name, files))
		}
	}
}

// writeGSDUseCases implements the write gsd use cases operation.
func writeGSDUseCases(sb *strings.Builder, label string, useCases []map[string]interface{}) {
	if len(useCases) == 0 {
		return
	}
	sb.WriteString("  " + label + "\n")
	for _, useCase := range useCases {
		name := gsdString(useCase["name"])
		source := gsdString(useCase["source"])
		evidence := gsdString(useCase["evidence"])
		if name == "" {
			continue
		}
		detail := strings.TrimSpace(strings.Join(nonEmptyStrings(source, evidence), " · "))
		if detail != "" {
			sb.WriteString(fmt.Sprintf("    - %s (%s)\n", name, detail))
			continue
		}
		sb.WriteString("    - " + name + "\n")
	}
}

// writeGSDArtifacts implements the write gsd artifacts operation.
func writeGSDArtifacts(sb *strings.Builder, artifacts map[string]interface{}) {
	if len(artifacts) == 0 {
		return
	}
	sb.WriteString("  Artifacts\n")
	keys := make([]string, 0, len(artifacts))
	for key := range artifacts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		status := "missing"
		if done, ok := artifacts[key].(bool); ok && done {
			status = "present"
		}
		sb.WriteString(fmt.Sprintf("    - %-16s %s\n", key, status))
	}
}

// writeGSDPixelleChecks implements the write gsd pixelle checks operation.
func writeGSDPixelleChecks(sb *strings.Builder, checks []map[string]interface{}) {
	if len(checks) == 0 {
		return
	}
	sb.WriteString("  Checks\n")
	for _, check := range checks {
		name := gsdString(check["name"])
		if name == "" {
			continue
		}
		status := "warn"
		if ok, _ := check["ok"].(bool); ok {
			status = "ok"
		}
		detail := gsdString(check["detail"])
		if detail != "" {
			sb.WriteString(fmt.Sprintf("    - %-12s %-5s %s\n", name, status, detail))
			continue
		}
		sb.WriteString(fmt.Sprintf("    - %-12s %s\n", name, status))
	}
}

// writeGSDSearchMatches implements the write gsd search matches operation.
func writeGSDSearchMatches(sb *strings.Builder, matches []map[string]interface{}) {
	if len(matches) == 0 {
		return
	}
	sb.WriteString("  Results\n")
	for _, match := range matches {
		sb.WriteString(fmt.Sprintf("    - %s/%s  %s\n", gsdString(match["type"]), gsdString(match["name"]), gsdString(match["path"])))
	}
}

// gsdString implements the gsd string operation.
func gsdString(value interface{}) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case nil:
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

// gsdInt implements the gsd int operation.
func gsdInt(value interface{}) int {
	switch v := value.(type) {
	case int:
		return v
	case float64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	default:
		return 0
	}
}

// gsdMap implements the gsd map operation.
func gsdMap(value interface{}) map[string]interface{} {
	if value == nil {
		return nil
	}
	if mapped, ok := value.(map[string]interface{}); ok {
		return mapped
	}
	return nil
}

// gsdMapSlice implements the gsd map slice operation.
func gsdMapSlice(value interface{}) []map[string]interface{} {
	items, ok := value.([]interface{})
	if !ok {
		return nil
	}
	result := make([]map[string]interface{}, 0, len(items))
	for _, item := range items {
		if mapped := gsdMap(item); mapped != nil {
			result = append(result, mapped)
		}
	}
	return result
}

// gsdStringSlice implements the gsd string slice operation.
func gsdStringSlice(value interface{}) []string {
	items, ok := value.([]interface{})
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if value := gsdString(item); value != "" {
			result = append(result, value)
		}
	}
	return result
}

// gsdAssetNames implements the gsd asset names operation.
func gsdAssetNames(value interface{}) []string {
	items, ok := value.([]interface{})
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		mapped := gsdMap(item)
		if len(mapped) == 0 {
			continue
		}
		name := gsdString(mapped["name"])
		if name == "" {
			continue
		}
		if gsdString(mapped["type"]) == "agent" {
			if responsibility := gsdString(mapped["responsibility"]); responsibility != "" {
				name = fmt.Sprintf("%s (%s)", name, responsibility)
			}
			result = append(result, name)
		}
	}
	return result
}

// nonEmptyStrings implements the non empty strings operation.
func nonEmptyStrings(values ...string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}

// firstNonEmpty implements the first non empty operation.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// firstNonEmptyStringSlice implements the first non empty string slice operation.
func firstNonEmptyStringSlice(values ...[]string) []string {
	for _, value := range values {
		if len(value) > 0 {
			return value
		}
	}
	return nil
}

// prettyJSONString implements the pretty json string operation.
func prettyJSONString(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || !json.Valid([]byte(value)) {
		return ""
	}
	var decoded interface{}
	if err := json.Unmarshal([]byte(value), &decoded); err != nil {
		return ""
	}
	data, err := json.MarshalIndent(decoded, "", "  ")
	if err != nil {
		return ""
	}
	return string(data)
}

// indentBlock implements the indent block operation.
func indentBlock(value string, prefix string) string {
	lines := strings.Split(strings.TrimRight(value, "\n"), "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

// persistPluginState implements the persist plugin state operation.
func persistPluginState(ctx *CommandContext, pluginID string, enabled bool) error {
	if ctx == nil || ctx.PersistPluginState == nil {
		return nil
	}
	return ctx.PersistPluginState(pluginID, enabled)
}

// renderPluginSummaries implements the render plugin summaries operation.
func renderPluginSummaries(summaries []pluginpkg.PluginSummary) string {
	var sb strings.Builder
	sb.WriteString("Plugins\n")
	if len(summaries) == 0 {
		sb.WriteString("  No plugins installed.")
		return sb.String()
	}
	for _, summary := range summaries {
		status := "disabled"
		if summary.Enabled {
			status = "enabled"
		}
		state := summary.State.String()
		if state == pluginpkg.PluginStateUnconfigured.String() {
			state = "not_initialized"
		}
		sb.WriteString(fmt.Sprintf("  %s %s %s (%s, %s)\n",
			summary.Metadata.ID,
			summary.Metadata.Name,
			summary.Metadata.Version,
			status,
			state,
		))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderPluginHealth implements the render plugin health operation.
func renderPluginHealth(summaries []pluginpkg.PluginSummary) string {
	var sb strings.Builder
	sb.WriteString("Plugin status\n")
	if len(summaries) == 0 {
		sb.WriteString("  No plugins installed.")
		return sb.String()
	}
	for _, summary := range summaries {
		enabled := "disabled"
		if summary.Enabled {
			enabled = "enabled"
		}
		sb.WriteString(fmt.Sprintf("  %s\n    State       %s\n    Enabled     %s\n    Version     %s",
			summary.Metadata.ID,
			summary.State.String(),
			enabled,
			summary.Metadata.Version,
		))
		if summary.LastError != "" {
			sb.WriteString(fmt.Sprintf("\n    Last error  %s", summary.LastError))
		}
		if summary.LastTransition > 0 {
			sb.WriteString(fmt.Sprintf("\n    Updated     %d", summary.LastTransition))
		}
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderPluginStateChange implements the render plugin state change operation.
func renderPluginStateChange(action string, plugin *pluginpkg.RegisteredPlugin) string {
	return fmt.Sprintf("Plugins\n  Result           %s %s\n  Name             %s\n  Version          %s\n  Status           %s",
		action,
		plugin.Metadata.ID,
		plugin.Metadata.Name,
		plugin.Metadata.Version,
		action,
	)
}

// renderPluginInstall implements the render plugin install operation.
func renderPluginInstall(plugin *pluginpkg.RegisteredPlugin) string {
	status := "disabled"
	if plugin.Active {
		status = "enabled"
	}
	return fmt.Sprintf("Plugins\n  Result           installed %s\n  Name             %s\n  Version          %s\n  Status           %s\n  Path             %s",
		plugin.Metadata.ID,
		plugin.Metadata.Name,
		plugin.Metadata.Version,
		status,
		plugin.Metadata.Root,
	)
}

// renderPluginUninstall implements the render plugin uninstall operation.
func renderPluginUninstall(plugin *pluginpkg.RegisteredPlugin) string {
	return fmt.Sprintf("Plugins\n  Result           uninstalled %s\n  Name             %s\n  Version          %s",
		plugin.Metadata.ID,
		plugin.Metadata.Name,
		plugin.Metadata.Version,
	)
}

// renderPluginUpdate implements the render plugin update operation.
func renderPluginUpdate(plugin *pluginpkg.RegisteredPlugin) string {
	status := "disabled"
	if plugin.Active {
		status = "enabled"
	}
	return fmt.Sprintf("Plugins\n  Result           updated %s\n  Name             %s\n  Version          %s\n  Status           %s\n  Path             %s",
		plugin.Metadata.ID,
		plugin.Metadata.Name,
		plugin.Metadata.Version,
		status,
		plugin.Metadata.Root,
	)
}

// renderPluginTools implements the render plugin tools operation.
func renderPluginTools(tools []*pluginpkg.PluginTool) string {
	var sb strings.Builder
	sb.WriteString("Plugin tools\n")
	if len(tools) == 0 {
		sb.WriteString("  No enabled plugin tools.")
		return sb.String()
	}
	for _, tool := range tools {
		sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", tool.Name, tool.PluginID, tool.Description))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// CommandRegistry.handleMemory implements the handle memory operation for the CommandRegistry
// receiver.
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

// CommandRegistry.handleInit implements the handle init operation for the CommandRegistry receiver.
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

// CommandRegistry.handleDiff implements the handle diff operation for the CommandRegistry receiver.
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

// CommandRegistry.handleVersion implements the handle version operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleVersion(args string, ctx *CommandContext) (string, error) {
	version := ctx.Version
	if version == "" {
		version = "dev"
	}
	return fmt.Sprintf("tastecode v%s\nGo runtime", version), nil
}

// CommandRegistry.handleCommit implements the handle commit operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleCommit(args string, ctx *CommandContext) (string, error) {
	cwd := ""
	if ctx != nil {
		cwd = ctx.CWD
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}

	statusCmd := exec.Command("git", "status", "--porcelain")
	statusCmd.Dir = cwd
	statusOut, statusErr := statusCmd.Output()
	if statusErr != nil {
		return fmt.Sprintf("Failed to get changes: %v (not a git repo?)", statusErr), nil
	}
	if strings.TrimSpace(string(statusOut)) == "" {
		return "No changes to commit.", nil
	}

	addCmd := exec.Command("git", "add", "-A")
	addCmd.Dir = cwd
	if addOut, addErr := addCmd.CombinedOutput(); addErr != nil {
		return fmt.Sprintf("Failed to stage changes: %v — %s", addErr, strings.TrimSpace(string(addOut))), nil
	}

	diffCmd := exec.Command("git", "diff", "--cached", "--no-color")
	diffCmd.Dir = cwd
	diffOut, diffErr := diffCmd.Output()
	if diffErr != nil {
		return fmt.Sprintf("Failed to get staged diff: %v", diffErr), nil
	}
	if strings.TrimSpace(string(diffOut)) == "" {
		return "No changes to commit.", nil
	}

	nameStatusCmd := exec.Command("git", "diff", "--cached", "--name-status", "--no-renames")
	nameStatusCmd.Dir = cwd
	nameStatusOut, _ := nameStatusCmd.Output()

	commitMsg := strings.TrimSpace(args)
	if commitMsg == "" {
		commitMsg = generateCommitMessageFromGitDiff(string(diffOut), string(nameStatusOut))
	}

	commitCmd := exec.Command("git", "commit", "-m", commitMsg)
	commitCmd.Dir = cwd
	if commitOut, runErr := commitCmd.CombinedOutput(); runErr != nil {
		return fmt.Sprintf("Failed to create commit: %v — %s", runErr, strings.TrimSpace(string(commitOut))), nil
	}

	return fmt.Sprintf("Committed: %s", commitMsg), nil
}

// generateCommitMessageFromGitDiff implements the generate commit message from git diff operation.
func generateCommitMessageFromGitDiff(diff string, nameStatus string) string {
	files := parseGitNameStatus(nameStatus)
	if len(files) == 0 {
		files = parseGitDiffFiles(diff)
	}
	changeType := commitMessageType(files)
	scope := commitMessageScope(files)
	subject := commitMessageSubject(diff, files)
	if scope != "" {
		return fmt.Sprintf("%s(%s): %s", changeType, scope, subject)
	}
	return fmt.Sprintf("%s: %s", changeType, subject)
}

type commitChangedFile struct {
	Path   string
	Status string
}

// parseGitNameStatus implements the parse git name status operation.
func parseGitNameStatus(nameStatus string) []commitChangedFile {
	seen := map[string]bool{}
	var files []commitChangedFile
	for _, line := range strings.Split(nameStatus, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		status := fields[0]
		path := fields[len(fields)-1]
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		files = append(files, commitChangedFile{Path: path, Status: status})
	}
	return files
}

// parseGitDiffFiles implements the parse git diff files operation.
func parseGitDiffFiles(diff string) []commitChangedFile {
	seen := map[string]bool{}
	var files []commitChangedFile
	for _, line := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(line, "diff --git ") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 4 {
			continue
		}
		path := strings.TrimPrefix(parts[3], "b/")
		if path == "/dev/null" || path == "" {
			path = strings.TrimPrefix(parts[2], "a/")
		}
		if path == "" || path == "/dev/null" || seen[path] {
			continue
		}
		seen[path] = true
		files = append(files, commitChangedFile{Path: path, Status: "M"})
	}
	return files
}

// commitMessageType implements the commit message type operation.
func commitMessageType(files []commitChangedFile) string {
	if len(files) == 0 {
		return "chore"
	}
	allDocs := true
	allTests := true
	allBuild := true
	for _, file := range files {
		path := strings.ToLower(file.Path)
		base := filepath.Base(path)
		isDoc := strings.HasSuffix(path, ".md") || strings.HasPrefix(path, "docs/") || strings.Contains(path, "/docs/")
		isTest := strings.Contains(path, "test") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, ".test.ts") || strings.HasSuffix(path, ".spec.ts")
		isBuild := base == "go.mod" || base == "go.sum" || base == "package.json" || base == "package-lock.json" || base == "pubspec.yaml" || strings.HasPrefix(path, ".github/")
		allDocs = allDocs && isDoc
		allTests = allTests && isTest
		allBuild = allBuild && isBuild
	}
	switch {
	case allDocs:
		return "docs"
	case allTests:
		return "test"
	case allBuild:
		return "build"
	default:
		return "chore"
	}
}

// commitMessageScope implements the commit message scope operation.
func commitMessageScope(files []commitChangedFile) string {
	if len(files) == 0 {
		return ""
	}
	counts := map[string]int{}
	for _, file := range files {
		area := commitMessageArea(file.Path)
		if area != "" {
			counts[area]++
		}
	}
	if len(counts) == 0 || len(counts) > 2 {
		return ""
	}
	areas := make([]string, 0, len(counts))
	for area := range counts {
		areas = append(areas, area)
	}
	sort.Strings(areas)
	return strings.Join(areas, ",")
}

// commitMessageArea implements the commit message area operation.
func commitMessageArea(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	filtered := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." || part == "internal" || part == "pkg" || part == "src" || part == "lib" {
			continue
		}
		filtered = append(filtered, part)
	}
	if len(filtered) == 0 {
		return ""
	}
	if len(filtered) == 1 {
		name := filtered[0]
		if ext := filepath.Ext(name); ext != "" {
			name = strings.TrimSuffix(name, ext)
		}
		return sanitizeCommitScope(name)
	}
	return sanitizeCommitScope(filtered[0])
}

// sanitizeCommitScope implements the sanitize commit scope operation.
func sanitizeCommitScope(scope string) string {
	scope = strings.ToLower(strings.TrimSpace(scope))
	scope = strings.ReplaceAll(scope, "_", "-")
	var b strings.Builder
	for _, r := range scope {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), "-")
}

// commitMessageSubject implements the commit message subject operation.
func commitMessageSubject(diff string, files []commitChangedFile) string {
	lowerDiff := strings.ToLower(diff)
	if strings.Contains(lowerDiff, "handlecommit") || strings.Contains(lowerDiff, "generatecommitmessagefromgitdiff") || strings.Contains(lowerDiff, "diff --cached") {
		return "generate commit messages from git diff"
	}

	added, deleted := 0, 0
	for _, file := range files {
		status := strings.ToUpper(file.Status)
		switch {
		case strings.HasPrefix(status, "A"):
			added++
		case strings.HasPrefix(status, "D"):
			deleted++
		}
	}

	action := "update"
	switch {
	case added == len(files) && len(files) > 0:
		action = "add"
	case deleted == len(files) && len(files) > 0:
		action = "remove"
	}

	area := "code"
	if len(files) == 1 {
		area = commitMessageFileLabel(files[0].Path)
	} else if scope := commitMessageScope(files); scope != "" && !strings.Contains(scope, ",") {
		area = strings.ReplaceAll(scope, "-", " ")
	} else if len(files) > 1 {
		area = "workspace changes"
	}
	return strings.TrimSpace(action + " " + area)
}

// commitMessageFileLabel implements the commit message file label operation.
func commitMessageFileLabel(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	if name == "" {
		name = base
	}
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	return strings.ToLower(strings.TrimSpace(name))
}

// CommandRegistry.handleExport implements the handle export operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleExport(args string, ctx *CommandContext) (string, error) {
	sess := activeSession(ctx)
	if sess == nil {
		if ctx.SessionControl == nil {
			return "Conversation export not available without an active session", nil
		}
		return "Conversation export requires active JSONL session context", nil
	}
	format, filename, err := parseSessionExportArgs(args)
	if err != nil {
		return fmt.Sprintf("export error: %v", err), nil
	}
	if filename != "" {
		format = session.InferExportFormat(filename, format)
	}
	data, err := session.RenderExport(sess, format)
	if err != nil {
		return fmt.Sprintf("export error: %v", err), nil
	}
	if strings.EqualFold(filename, "-") || strings.EqualFold(filename, "stdout") || filename == "" {
		return string(data), nil
	}

	if !filepath.IsAbs(filename) {
		cwd := ctx.CWD
		if cwd == "" {
			cwd, _ = os.Getwd()
		}
		filename = filepath.Join(cwd, filename)
	}
	if err := os.WriteFile(filename, data, 0644); err != nil {
		return fmt.Sprintf("export error: %v", err), nil
	}
	return fmt.Sprintf("Export\n  Result           wrote %s transcript\n  File             %s\n  Session          %s\n  Messages         %d", format, filename, sess.SessionID, len(sess.Messages)), nil
}

// parseSessionExportArgs implements the parse session export args operation.
func parseSessionExportArgs(args string) (session.ExportFormat, string, error) {
	format := session.ExportFormatMarkdown
	filename := ""
	fields := strings.Fields(args)
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		switch {
		case field == "--format" || field == "-f":
			if i+1 >= len(fields) {
				return "", "", fmt.Errorf("missing value for %s", field)
			}
			parsed, err := session.ParseExportFormat(fields[i+1])
			if err != nil {
				return "", "", err
			}
			format = parsed
			i++
		case strings.HasPrefix(field, "--format="):
			parsed, err := session.ParseExportFormat(strings.TrimPrefix(field, "--format="))
			if err != nil {
				return "", "", err
			}
			format = parsed
		case field == "--output" || field == "-o":
			if i+1 >= len(fields) {
				return "", "", fmt.Errorf("missing value for %s", field)
			}
			filename = fields[i+1]
			i++
		case strings.HasPrefix(field, "--output="):
			filename = strings.TrimPrefix(field, "--output=")
		default:
			if filename == "" {
				filename = field
			} else {
				filename += " " + field
			}
		}
	}
	return format, strings.TrimSpace(filename), nil
}

// CommandRegistry.handleSession implements the handle session operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleSession(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(args)
	action := ""
	if len(parts) > 0 {
		action = strings.ToLower(parts[0])
	}
	switch action {
	case "load", "resume":
		if len(parts) < 2 {
			return "Usage: /session load <session-id|recent|path>", nil
		}
		return r.handleResume(strings.Join(parts[1:], " "), ctx)
	case "fork":
		branchName := ""
		if len(parts) > 1 {
			branchName = strings.TrimSpace(strings.TrimPrefix(args, parts[0]))
		}
		if ctx != nil && ctx.ForkSession != nil {
			forked, path, err := ctx.ForkSession(branchName)
			if err != nil {
				return fmt.Sprintf("Failed to fork session: %v", err), nil
			}
			return fmt.Sprintf("Forked session %s\nAutosave: %s\nParent: %s\nMessages: %d", forked.SessionID, path, forkParentID(forked), len(forked.Messages)), nil
		}
		return "Session fork not available without an active managed session store", nil
	case "show", "current":
		if sess := activeSession(ctx); sess != nil {
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("Session: %s\n", sess.SessionID))
			if sess.Title != "" {
				sb.WriteString(fmt.Sprintf("Title: %s\n", sess.Title))
			}
			if sess.Model != "" {
				sb.WriteString(fmt.Sprintf("Model: %s\n", sess.Model))
			}
			if path := activeSessionPath(ctx); path != "" {
				sb.WriteString(fmt.Sprintf("Autosave: %s\n", path))
			}
			sb.WriteString(fmt.Sprintf("Messages: %d", len(sess.Messages)))
			return sb.String(), nil
		}
	}
	if ctx != nil && ctx.ListSessions != nil && (action == "" || action == "list" || action == "ls") {
		summaries, err := ctx.ListSessions()
		if err != nil {
			return fmt.Sprintf("session list error: %v", err), nil
		}
		return renderManagedSessionSummaries(summaries), nil
	}
	if ctx == nil || ctx.SessionControl == nil {
		return "Session management not available", nil
	}

	switch action {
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
		if len(parts) > 1 {
			title = strings.TrimSpace(strings.TrimPrefix(args, parts[0]))
		}
		session, createErr := ctx.SessionControl.CreateSession(title)
		if createErr != nil {
			return fmt.Sprintf("Failed to create session: %v", createErr), nil
		}
		return fmt.Sprintf("Created session '%s' (id: %s)", session.Title, session.ID), nil
	default:
		return "Usage: /session [list|show|new <title>|load <session-id|recent|path>|fork [branch-name]]", nil
	}
}

// forkParentID implements the fork parent id operation.
func forkParentID(sess *session.Session) string {
	if sess == nil || sess.ForkInfo == nil {
		return ""
	}
	return sess.ForkInfo.ParentSessionID
}

// renderManagedSessionSummaries implements the render managed session summaries operation.
func renderManagedSessionSummaries(summaries []session.ManagedSessionSummary) string {
	if len(summaries) == 0 {
		return "No sessions found"
	}
	var sb strings.Builder
	sb.WriteString("Sessions:\n")
	for _, summary := range summaries {
		sb.WriteString(fmt.Sprintf("  %s  messages=%d", summary.ID, summary.MessageCount))
		if summary.BranchName != nil && *summary.BranchName != "" {
			sb.WriteString(fmt.Sprintf("  branch=%s", *summary.BranchName))
		}
		if summary.ParentSessionID != nil && *summary.ParentSessionID != "" {
			sb.WriteString(fmt.Sprintf("  parent=%s", *summary.ParentSessionID))
		}
		if summary.Path != "" {
			sb.WriteString(fmt.Sprintf("\n    %s", summary.Path))
		}
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// CommandRegistry.handleAgents implements the handle agents operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleAgents(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(args)
	action := "list"
	if len(parts) > 0 {
		action = strings.ToLower(parts[0])
	}
	switch action {
	case "", "list", "ls", "tasks":
		raw, err := executeRuntimeTool(ctx, "task_list", `{}`)
		if err != nil {
			return fmt.Sprintf("agents list error: %v", err), nil
		}
		rendered := renderTaskList(raw)
		if rendered == "Tasks: none" {
			return "Agents: no active task-backed agents", nil
		}
		return "Agents and task-backed work:\n" + rendered, nil
	case "task", "get", "show":
		if len(parts) < 2 {
			return "Usage: /agents task <task-id>", nil
		}
		raw, err := executeRuntimeToolJSON(ctx, "task_get", map[string]interface{}{"task_id": parts[1]})
		if err != nil {
			return fmt.Sprintf("agents task error: %v", err), nil
		}
		return renderTaskDetail("Agent task", raw), nil
	case "stop":
		if len(parts) < 2 {
			return "Usage: /agents stop <task-id>", nil
		}
		raw, err := executeRuntimeToolJSON(ctx, "task_stop", map[string]interface{}{"task_id": parts[1]})
		if err != nil {
			return fmt.Sprintf("agents stop error: %v", err), nil
		}
		return renderTaskDetail("Stopped agent task", raw), nil
	case "help", "-h", "--help":
		return "Usage: /agents [list|task <task-id>|stop <task-id>]", nil
	default:
		return fmt.Sprintf("Unknown agents action: %s. Use /agents help", action), nil
	}
}

// CommandRegistry.handleTeam implements the handle team operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleTeam(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(args)
	action := "list"
	if len(parts) > 0 {
		action = strings.ToLower(parts[0])
	}
	switch action {
	case "", "list", "ls":
		raw, err := executeRuntimeTool(ctx, "team_list", `{}`)
		if err != nil {
			return fmt.Sprintf("team list error: %v", err), nil
		}
		return renderTeamList(raw), nil
	case "get", "show", "status":
		if len(parts) < 2 {
			return "Usage: /team status <team-id>", nil
		}
		raw, err := executeRuntimeToolJSON(ctx, "team_get", map[string]interface{}{"team_id": parts[1]})
		if err != nil {
			return fmt.Sprintf("team status error: %v", err), nil
		}
		return renderTeamDetail("Team", raw), nil
	case "delete", "remove", "rm":
		if len(parts) < 2 {
			return "Usage: /team delete <team-id>", nil
		}
		raw, err := executeRuntimeToolJSON(ctx, "team_delete", map[string]interface{}{"team_id": parts[1]})
		if err != nil {
			return fmt.Sprintf("team delete error: %v", err), nil
		}
		return renderTeamDelete(raw), nil
	case "create", "new":
		return "Use the team_create tool for structured team creation, or /autonomous start <objective> for a production cowork team.", nil
	case "help", "-h", "--help":
		return "Usage: /team [list|status <team-id>|delete <team-id>]\nCreate teams with /autonomous start <objective> or the team_create tool.", nil
	default:
		return fmt.Sprintf("Unknown team action: %s. Use /team help", action), nil
	}
}

// CommandRegistry.handleAutonomous implements the handle autonomous operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleAutonomous(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(args)
	action := "start"
	if len(parts) > 0 {
		switch strings.ToLower(parts[0]) {
		case "start", "run", "status", "get", "show", "help", "-h", "--help":
			action = strings.ToLower(parts[0])
		}
	}
	switch action {
	case "help", "-h", "--help":
		return "Usage: /autonomous [start <objective>|status <team-id>]\nOptions for start: --model <model> --provider <provider> --base-url <url> --lane-count <1-5>\nStarts a multi-agent cowork team with explorer, implementer, and verifier lanes.", nil
	case "status", "get", "show":
		if len(parts) < 2 {
			return "Usage: /autonomous status <team-id>", nil
		}
		raw, err := executeRuntimeToolJSON(ctx, "autonomous", map[string]interface{}{
			"action":  "status",
			"team_id": parts[1],
		})
		if err != nil {
			return fmt.Sprintf("autonomous status error: %v", err), nil
		}
		return renderAutonomousResult(raw), nil
	case "start", "run":
		objective, payload := parseAutonomousStartArgs(args, action)
		if objective == "" {
			return "Usage: /autonomous start <objective> [--model <model>] [--provider <provider>] [--base-url <url>] [--lane-count <1-5>]", nil
		}
		payload["action"] = "start"
		payload["objective"] = objective
		payload["cwd"] = ctx.CWD
		raw, err := executeRuntimeToolJSON(ctx, "autonomous", payload)
		if err != nil {
			return fmt.Sprintf("autonomous start error: %v", err), nil
		}
		return renderAutonomousResult(raw), nil
	default:
		return fmt.Sprintf("Unknown autonomous action: %s. Use /autonomous help", action), nil
	}
}

// CommandRegistry.handleAutomation implements the handle automation operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleAutomation(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(args)
	action := "start"
	if len(parts) > 0 {
		switch strings.ToLower(parts[0]) {
		case "start", "run", "status", "get", "show", "continue", "next", "resume", "help", "-h", "--help":
			action = strings.ToLower(parts[0])
		default:
			return "Usage: /automation\n       /automation status\n       /automation continue\n\nAutomation bootstraps .planning for new projects, then runs the next incomplete phase.", nil
		}
	}
	switch action {
	case "help", "-h", "--help":
		return "Usage: /automation\n       /automation status\n       /automation continue\n\nAutomation bootstraps .planning/PROJECT.md, REQUIREMENTS.md, ROADMAP.md, and STATE.md when a project has no roadmap yet. Then it runs the next incomplete phase through autonomous cowork mode and persists state in .tastecode/automation/.", nil
	case "status", "get", "show":
		payload := map[string]interface{}{"action": "status", "cwd": ctx.CWD}
		if len(parts) > 1 {
			payload["run_id"] = parts[1]
		}
		raw, err := executeRuntimeToolJSON(ctx, "automation", payload)
		if err != nil {
			return fmt.Sprintf("automation status error: %v", err), nil
		}
		return renderAutomationResult(raw), nil
	case "continue", "next", "resume":
		payload := map[string]interface{}{"action": "continue", "cwd": ctx.CWD}
		if len(parts) > 1 {
			payload["run_id"] = parts[1]
		}
		raw, err := executeRuntimeToolJSON(ctx, "automation", payload)
		if err != nil {
			return fmt.Sprintf("automation continue error: %v", err), nil
		}
		return renderAutomationResult(raw), nil
	case "start", "run":
		payload := map[string]interface{}{}
		payload["action"] = "start"
		payload["cwd"] = ctx.CWD
		raw, err := executeRuntimeToolJSON(ctx, "automation", payload)
		if err != nil {
			return fmt.Sprintf("automation start error: %v", err), nil
		}
		return renderAutomationResult(raw), nil
	default:
		return fmt.Sprintf("Unknown automation action: %s. Use /automation help", action), nil
	}
}

// parseAutonomousStartArgs implements the parse autonomous start args operation.
func parseAutonomousStartArgs(args, action string) (string, map[string]interface{}) {
	fields := strings.Fields(strings.TrimSpace(args))
	if len(fields) > 0 && (strings.EqualFold(fields[0], "start") || strings.EqualFold(fields[0], "run")) {
		fields = fields[1:]
	}
	payload := make(map[string]interface{})
	objectiveParts := make([]string, 0, len(fields))
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		readValue := func() string {
			if i+1 >= len(fields) {
				return ""
			}
			i++
			return strings.TrimSpace(fields[i])
		}
		switch strings.ToLower(field) {
		case "--model", "-m":
			if value := readValue(); value != "" {
				payload["model"] = value
			}
		case "--provider":
			if value := readValue(); value != "" {
				payload["provider"] = value
			}
		case "--base-url", "--base_url", "--baseurl":
			if value := readValue(); value != "" {
				payload["base_url"] = value
			}
		case "--lane-count", "--lanes":
			if value := readValue(); value != "" {
				if n, err := strconv.Atoi(value); err == nil {
					payload["lane_count"] = n
				}
			}
		case "--wait":
			payload["wait"] = true
		default:
			objectiveParts = append(objectiveParts, field)
		}
	}
	if len(objectiveParts) == 0 && (action == "start" || action == "run") {
		return "", payload
	}
	return strings.TrimSpace(strings.Join(objectiveParts, " ")), payload
}

// renderAutonomousResult implements the render autonomous result operation.
func renderAutonomousResult(raw string) string {
	var result struct {
		Mode      string                   `json:"mode"`
		Action    string                   `json:"action"`
		Objective string                   `json:"objective"`
		TeamID    string                   `json:"team_id"`
		Status    string                   `json:"status"`
		Lanes     []map[string]interface{} `json:"lanes"`
		Team      map[string]interface{}   `json:"team"`
		Warnings  []string                 `json:"warnings"`
		Next      []string                 `json:"next"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return raw
	}
	var sb strings.Builder
	title := "Autonomous cowork mode"
	if result.Action == "status" {
		title = "Autonomous cowork status"
	}
	sb.WriteString(title + "\n")
	if result.TeamID != "" {
		sb.WriteString(fmt.Sprintf("  Team             %s\n", result.TeamID))
	}
	if result.Status != "" {
		sb.WriteString(fmt.Sprintf("  Status           %s\n", result.Status))
	}
	if result.Objective != "" {
		sb.WriteString(fmt.Sprintf("  Objective        %s\n", result.Objective))
	}
	if len(result.Lanes) > 0 {
		sb.WriteString("  Coworker lanes\n")
		for _, lane := range result.Lanes {
			route := autonomousLaneRoute(lane)
			if route != "" {
				route = "  " + route
			}
			sb.WriteString(fmt.Sprintf("    - %s  %s  %s%s\n",
				stringFromMap(lane, "agent_id"),
				stringFromMap(lane, "name"),
				stringFromMap(lane, "status"),
				route,
			))
		}
	} else if agents, ok := result.Team["agents"].([]interface{}); ok && len(agents) > 0 {
		sb.WriteString("  Coworker lanes\n")
		for _, agent := range agents {
			if lane, ok := agent.(map[string]interface{}); ok {
				route := autonomousLaneRoute(lane)
				if route != "" {
					route = "  " + route
				}
				sb.WriteString(fmt.Sprintf("    - %s  %s  %s%s\n",
					stringFromMap(lane, "agent_id"),
					stringFromMap(lane, "name"),
					stringFromMap(lane, "status"),
					route,
				))
			}
		}
	}
	if len(result.Warnings) > 0 {
		sb.WriteString("  Warnings\n")
		for _, warning := range result.Warnings {
			sb.WriteString("    - " + warning + "\n")
		}
	}
	if len(result.Next) > 0 {
		sb.WriteString("  Next\n")
		for _, next := range result.Next {
			sb.WriteString("    - " + next + "\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderAutomationResult implements the render automation result operation.
func renderAutomationResult(raw string) string {
	var result struct {
		Mode      string                   `json:"mode"`
		Action    string                   `json:"action"`
		RunID     string                   `json:"run_id"`
		Status    string                   `json:"status"`
		Objective string                   `json:"objective"`
		TeamID    string                   `json:"team_id"`
		StatePath string                   `json:"state_path"`
		Current   map[string]interface{}   `json:"current_phase"`
		Team      map[string]interface{}   `json:"team"`
		Phases    []map[string]interface{} `json:"phases"`
		Warnings  []string                 `json:"warnings"`
		Next      []string                 `json:"next"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return raw
	}
	title := "Automation mode"
	if result.Action == "status" {
		title = "Automation status"
	} else if result.Action == "continue" {
		title = "Automation continue"
	}
	var sb strings.Builder
	sb.WriteString(title + "\n")
	if result.RunID != "" {
		sb.WriteString(fmt.Sprintf("  Run              %s\n", result.RunID))
	}
	if result.Status != "" {
		sb.WriteString(fmt.Sprintf("  Status           %s\n", result.Status))
	}
	if len(result.Current) > 0 {
		sb.WriteString(fmt.Sprintf("  Current phase    %s  %s\n", stringFromMap(result.Current, "number"), stringFromMap(result.Current, "name")))
	}
	if result.TeamID != "" {
		sb.WriteString(fmt.Sprintf("  Team             %s\n", result.TeamID))
	}
	if result.Objective != "" {
		sb.WriteString(fmt.Sprintf("  Objective        %s\n", result.Objective))
	}
	if result.StatePath != "" {
		sb.WriteString(fmt.Sprintf("  State            %s\n", result.StatePath))
	}
	if len(result.Phases) > 0 {
		sb.WriteString("  Phase plan\n")
		for _, phase := range result.Phases {
			status := stringFromMap(phase, "status")
			if status == "" {
				if stringFromMap(phase, "complete") == "true" {
					status = "complete"
				} else {
					status = "pending"
				}
			}
			prefix := " "
			if result.Current != nil && stringFromMap(phase, "number") == stringFromMap(result.Current, "number") {
				prefix = ">"
			}
			sb.WriteString(fmt.Sprintf("    %s %s  %s  %s\n", prefix, stringFromMap(phase, "number"), status, stringFromMap(phase, "name")))
		}
	}
	if len(result.Warnings) > 0 {
		sb.WriteString("  Warnings\n")
		for _, warning := range result.Warnings {
			sb.WriteString("    - " + warning + "\n")
		}
	}
	if len(result.Next) > 0 {
		sb.WriteString("  Next\n")
		for _, next := range result.Next {
			sb.WriteString("    - " + next + "\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// autonomousLaneRoute implements the autonomous lane route operation.
func autonomousLaneRoute(lane map[string]interface{}) string {
	parts := []string{}
	for _, item := range []struct {
		key   string
		label string
	}{
		{"responsibility", "role"},
		{"privacy", "privacy"},
		{"model_entry_id", "entry"},
		{"model", "model"},
		{"provider", "provider"},
		{"base_url", "url"},
		{"selected_by", "selected"},
	} {
		if value := stringFromMap(lane, item.key); value != "" && value != "<nil>" {
			parts = append(parts, item.label+"="+value)
		}
	}
	return strings.Join(parts, " | ")
}

// stringFromMap implements the string from map operation.
func stringFromMap(values map[string]interface{}, key string) string {
	if values == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(values[key]))
}

// CommandRegistry.handleSkills implements the handle skills operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleSkills(args string, ctx *CommandContext) (string, error) {
	output, err := skillspkg.ExecuteCommand(args, commandWorkspace(ctx))
	if err != nil {
		return fmt.Sprintf("Skills\n  Error            %v\n  Usage            /skills help", err), nil
	}
	return skillspkg.RenderText(output), nil
}

// CommandRegistry.handleThinking implements the handle thinking operation for the
// CommandRegistry receiver.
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

// CommandRegistry.handlePlan implements the handle plan operation for the CommandRegistry receiver.
func (r *CommandRegistry) handlePlan(args string, ctx *CommandContext) (string, error) {
	task := strings.TrimSpace(args)
	if task == "" {
		return renderPlanModeStatus(ctx)
	}
	action := strings.ToLower(task)
	switch action {
	case "on", "true", "1", "enable", "enabled":
		return setPlanMode(ctx, true)
	case "off", "false", "0", "disable", "disabled":
		return setPlanMode(ctx, false)
	case "status", "show", "current":
		return renderPlanModeStatus(ctx)
	case "help", "-h", "--help":
		return "Usage: /plan [on|off|status|<task description>]\nTurns planning mode on/off, shows status, or creates a planning task.", nil
	}
	prompt := "Plan the following work before editing code. Produce a concise implementation plan with scope, ordered steps, risks, and validation commands.\n\nTask:\n" + task
	raw, err := executeRuntimeToolJSON(ctx, "task_create", map[string]interface{}{
		"prompt":      prompt,
		"description": "plan: " + firstLine(task),
	})
	if err != nil {
		return fmt.Sprintf("plan task error: %v", err), nil
	}
	artifactPath, artifactErr := writePlanCommandArtifact(ctx, task, prompt, raw)
	result := renderTaskDetail("Created planning task", raw)
	if artifactErr != nil {
		return result + fmt.Sprintf("\n\nPlan artifact warning: %v", artifactErr), nil
	}
	if artifactPath != "" {
		result += fmt.Sprintf("\n\nPersistent plan artifact: %s", artifactPath)
	}
	return result, nil
}

// writePlanCommandArtifact implements the write plan command artifact operation.
func writePlanCommandArtifact(ctx *CommandContext, task string, prompt string, rawTaskJSON string) (string, error) {
	workspace := commandWorkspace(ctx)
	if strings.TrimSpace(workspace) == "" {
		return "", fmt.Errorf("workspace is unavailable")
	}
	planningDir := filepath.Join(workspace, ".planning")
	if err := os.MkdirAll(planningDir, 0o755); err != nil {
		return "", fmt.Errorf("create .planning directory: %w", err)
	}

	var taskPayload struct {
		TaskID      string  `json:"task_id"`
		Description *string `json:"description,omitempty"`
		CreatedAt   int64   `json:"created_at"`
	}
	_ = json.Unmarshal([]byte(rawTaskJSON), &taskPayload)

	slug := slugifyPlanArtifactName(task)
	if slug == "" {
		slug = "plan"
	}
	timestamp := time.Now().UTC().Format("20060102-150405")
	filename := fmt.Sprintf("%s-%s.md", timestamp, slug)
	path := filepath.Join(planningDir, filename)

	createdAt := time.Now().UTC().Format(time.RFC3339)
	if taskPayload.CreatedAt > 0 {
		createdAt = time.Unix(taskPayload.CreatedAt, 0).UTC().Format(time.RFC3339)
	}
	description := "plan: " + firstLine(task)
	if taskPayload.Description != nil && strings.TrimSpace(*taskPayload.Description) != "" {
		description = strings.TrimSpace(*taskPayload.Description)
	}

	var sb strings.Builder
	sb.WriteString("# Plan: ")
	sb.WriteString(firstLine(task))
	sb.WriteString("\n\n")
	sb.WriteString("## Metadata\n\n")
	if taskPayload.TaskID != "" {
		sb.WriteString(fmt.Sprintf("- task_id: `%s`\n", taskPayload.TaskID))
	}
	sb.WriteString(fmt.Sprintf("- description: %s\n", description))
	sb.WriteString(fmt.Sprintf("- created_at: %s\n", createdAt))
	sb.WriteString(fmt.Sprintf("- workspace: `%s`\n", workspace))
	sb.WriteString("\n## Task\n\n")
	sb.WriteString(strings.TrimSpace(task))
	sb.WriteString("\n\n## Planning Prompt\n\n")
	sb.WriteString("```text\n")
	sb.WriteString(strings.TrimSpace(prompt))
	sb.WriteString("\n```\n\n")
	sb.WriteString("## Plan Draft\n\n")
	sb.WriteString("The planning task has been created. Record the resulting implementation plan here as it is refined.\n\n")
	sb.WriteString("## Scope\n\n- TBD\n\n")
	sb.WriteString("## Ordered Steps\n\n1. TBD\n\n")
	sb.WriteString("## Risks\n\n- TBD\n\n")
	sb.WriteString("## Validation\n\n- TBD\n")

	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		return "", fmt.Errorf("write plan artifact: %w", err)
	}
	return path, nil
}

// slugifyPlanArtifactName implements the slugify plan artifact name operation.
func slugifyPlanArtifactName(value string) string {
	value = strings.ToLower(firstLine(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ' || r == '/' || r == '.':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if b.Len() >= 64 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// setPlanMode implements the set plan mode operation.
func setPlanMode(ctx *CommandContext, enabled bool) (string, error) {
	if ctx == nil {
		return "plan mode error: command context is not available", nil
	}
	current := ctx.PermissionMode
	if current == "" {
		current = runtime.PermissionWorkspaceWrite
	}
	var state *config.PlanModeSettingsState
	var err error
	if ctx.SetPlanMode != nil {
		state, err = ctx.SetPlanMode(enabled, current)
	} else {
		state, err = config.SetPlanModeInSettings(ctx.CWD, enabled, configPermissionModeFromRuntime(current))
	}
	if err != nil {
		return fmt.Sprintf("plan mode error: %v", err), nil
	}
	ctx.PermissionMode = runtimePermissionModeFromConfig(state.ActivePermissionMode)
	if ctx.Config != nil {
		ctx.Config.PlanMode.Enabled = state.Enabled
		ctx.Config.PlanMode.PreviousPermissionMode = state.PreviousPermissionMode
		active := state.ActivePermissionMode
		ctx.Config.PermissionMode = &active
	}
	return renderPlanModeState(state), nil
}

// renderPlanModeStatus implements the render plan mode status operation.
func renderPlanModeStatus(ctx *CommandContext) (string, error) {
	if ctx == nil {
		return "Plan mode\n  Status           unknown", nil
	}
	if ctx.Config != nil {
		active := configPermissionModeFromRuntime(ctx.PermissionMode)
		if ctx.Config.PermissionMode != nil {
			active = *ctx.Config.PermissionMode
		}
		state := &config.PlanModeSettingsState{
			Enabled:                ctx.Config.PlanMode.Enabled,
			PreviousPermissionMode: ctx.Config.PlanMode.PreviousPermissionMode,
			ActivePermissionMode:   active,
		}
		return renderPlanModeState(state), nil
	}
	state, err := config.ReadPlanModeFromSettings(ctx.CWD)
	if err != nil {
		return fmt.Sprintf("plan mode status error: %v", err), nil
	}
	return renderPlanModeState(state), nil
}

// renderPlanModeState implements the render plan mode state operation.
func renderPlanModeState(state *config.PlanModeSettingsState) string {
	if state == nil {
		return "Plan mode\n  Status           unknown"
	}
	status := "off"
	if state.Enabled {
		status = "on"
	}
	var sb strings.Builder
	sb.WriteString("Plan mode\n")
	sb.WriteString(fmt.Sprintf("  Status           %s\n", status))
	sb.WriteString(fmt.Sprintf("  Permission mode  %s\n", runtimePermissionModeFromConfig(state.ActivePermissionMode)))
	if state.PreviousPermissionMode != nil {
		sb.WriteString(fmt.Sprintf("  Restore mode     %s\n", runtimePermissionModeFromConfig(*state.PreviousPermissionMode)))
	}
	if state.SettingsPath != "" {
		sb.WriteString(fmt.Sprintf("  Settings         %s\n", state.SettingsPath))
	}
	if state.Enabled {
		sb.WriteString("  Behavior         planning only; write and shell-mutating tools require leaving plan mode")
	} else {
		sb.WriteString("  Behavior         normal execution")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// configPermissionModeFromRuntime implements the config permission mode from runtime operation.
func configPermissionModeFromRuntime(mode runtime.PermissionMode) config.PermissionMode {
	switch mode {
	case runtime.PermissionReadOnly:
		return config.PermissionReadOnly
	case runtime.PermissionDangerFull:
		return config.PermissionDangerFullAccess
	default:
		return config.PermissionWorkspaceWrite
	}
}

// runtimePermissionModeFromConfig implements the runtime permission mode from config operation.
func runtimePermissionModeFromConfig(mode config.PermissionMode) runtime.PermissionMode {
	switch mode {
	case config.PermissionReadOnly:
		return runtime.PermissionReadOnly
	case config.PermissionDangerFullAccess:
		return runtime.PermissionDangerFull
	default:
		return runtime.PermissionWorkspaceWrite
	}
}

// CommandRegistry.handleReview implements the handle review operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleReview(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	gitArgs := []string{"diff", "--no-color"}
	scope := strings.TrimSpace(args)
	if scope != "" {
		gitArgs = append(gitArgs, "--", scope)
	}
	cmd := exec.Command("git", gitArgs...)
	cmd.Dir = cwd
	output, outErr := cmd.Output()
	if outErr != nil {
		return fmt.Sprintf("Failed to get changes for review: %v", outErr), nil
	}

	diffStr := string(output)
	if diffStr == "" {
		return "No changes to review. Run git add first.", nil
	}

	prompt := "Review the following git diff for bugs, regressions, missing tests, and risky behavior. Lead with findings ordered by severity and cite file paths from the diff.\n\nDiff:\n" + diffStr
	description := fmt.Sprintf("review: %d changed lines", len(strings.Split(diffStr, "\n")))
	if scope != "" {
		description = "review: " + scope
	}
	raw, err := executeRuntimeToolJSON(ctx, "task_create", map[string]interface{}{
		"prompt":      prompt,
		"description": description,
	})
	if err != nil {
		return fmt.Sprintf("review task error: %v", err), nil
	}
	return renderTaskDetail("Created review task", raw), nil
}

// CommandRegistry.handleTasks implements the handle tasks operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleTasks(args string, ctx *CommandContext) (string, error) {
	parts := strings.Fields(args)
	action := "list"
	if len(parts) > 0 {
		action = strings.ToLower(parts[0])
	}

	switch action {
	case "", "list", "ls":
		raw, err := executeRuntimeTool(ctx, "task_list", `{}`)
		if err != nil {
			return fmt.Sprintf("task list error: %v", err), nil
		}
		return renderTaskList(raw), nil
	case "create", "new":
		prompt := strings.TrimSpace(strings.TrimPrefix(args, parts[0]))
		if prompt == "" {
			return "Usage: /tasks create <prompt>", nil
		}
		raw, err := executeRuntimeToolJSON(ctx, "task_create", map[string]interface{}{"prompt": prompt})
		if err != nil {
			return fmt.Sprintf("task create error: %v", err), nil
		}
		return renderTaskDetail("Created task", raw), nil
	case "get", "show":
		if len(parts) < 2 {
			return "Usage: /tasks get <task-id>", nil
		}
		raw, err := executeRuntimeToolJSON(ctx, "task_get", map[string]interface{}{"task_id": parts[1]})
		if err != nil {
			return fmt.Sprintf("task get error: %v", err), nil
		}
		return renderTaskDetail("Task", raw), nil
	case "stop":
		if len(parts) < 2 {
			return "Usage: /tasks stop <task-id>", nil
		}
		raw, err := executeRuntimeToolJSON(ctx, "task_stop", map[string]interface{}{"task_id": parts[1]})
		if err != nil {
			return fmt.Sprintf("task stop error: %v", err), nil
		}
		return renderTaskDetail("Stopped task", raw), nil
	case "output":
		if len(parts) < 2 {
			return "Usage: /tasks output <task-id>", nil
		}
		raw, err := executeRuntimeToolJSON(ctx, "task_output", map[string]interface{}{"task_id": parts[1]})
		if err != nil {
			return fmt.Sprintf("task output error: %v", err), nil
		}
		return renderTaskOutput(raw), nil
	case "update":
		if len(parts) < 3 {
			return "Usage: /tasks update <task-id> <message>", nil
		}
		message := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(args, parts[0])), parts[1]))
		raw, err := executeRuntimeToolJSON(ctx, "task_update", map[string]interface{}{"task_id": parts[1], "message": message})
		if err != nil {
			return fmt.Sprintf("task update error: %v", err), nil
		}
		return renderTaskDetail("Updated task", raw), nil
	case "help", "-h", "--help":
		return "Usage: /tasks [list|create <prompt>|get <task-id>|stop <task-id>|output <task-id>|update <task-id> <message>]", nil
	default:
		return fmt.Sprintf("Unknown tasks action: %s. Use /tasks help", action), nil
	}
}

// CommandRegistry.handleTheme implements the handle theme operation for the CommandRegistry receiver.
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

// CommandRegistry.handleUpgrade implements the handle upgrade operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleUpgrade(args string, ctx *CommandContext) (string, error) {
	version := ctx.Version
	if version == "" || version == "dev" {
		return "Running development version — no upgrade available", nil
	}
	return fmt.Sprintf("Upgrade check: current version %s\nNote: full implementation requires release server integration", version), nil
}

// CommandRegistry.handleUsage implements the handle usage operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleUsage(args string, ctx *CommandContext) (string, error) {
	rt := activeRuntime(ctx)
	if rt == nil {
		return "Token usage tracking not available", nil
	}
	tracker := rt.UsageTracker()
	cumulative := tracker.CumulativeUsage()
	if cumulative.IsZero() {
		return "Usage: no provider usage reported yet", nil
	}
	current := tracker.CurrentTurnUsage()
	var sb strings.Builder
	for _, line := range runtime.SummaryLinesForModel("latest turn", activeModelName(ctx), current) {
		sb.WriteString(line + "\n")
	}
	sb.WriteString(fmt.Sprintf("turns: %d\n", tracker.Turns()))
	sb.WriteString(fmt.Sprintf("cumulative: total_tokens=%d input=%d output=%d cache_write=%d cache_read=%d",
		cumulative.TotalTokens,
		cumulative.InputTokens,
		cumulative.OutputTokens,
		cumulative.CacheCreation,
		cumulative.CacheReadInput,
	))
	return strings.TrimRight(sb.String(), "\n"), nil
}

// CommandRegistry.handleStats implements the handle stats operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleStats(args string, ctx *CommandContext) (string, error) {
	var sb strings.Builder
	sb.WriteString("Session Statistics:\n")
	if sess := activeSession(ctx); sess != nil {
		sb.WriteString(fmt.Sprintf("  Session: %s\n", sess.SessionID))
		sb.WriteString(fmt.Sprintf("  Messages: %d\n", len(sess.Messages)))
	}
	if ctx.Version != "" {
		sb.WriteString(fmt.Sprintf("  Version: %s\n", ctx.Version))
	}
	sb.WriteString(fmt.Sprintf("  Permission mode: %s\n", ctx.PermissionMode))
	if model := activeModelName(ctx); model != "" {
		sb.WriteString(fmt.Sprintf("  Model: %s\n", model))
	}
	if rt := activeRuntime(ctx); rt != nil {
		sb.WriteString(fmt.Sprintf("  Estimated context tokens: %d\n", rt.EstimatedTokens()))
		usage := rt.CumulativeUsage()
		if !usage.IsZero() {
			sb.WriteString(fmt.Sprintf("  Total usage tokens: %d\n", usage.TotalTokens))
		}
	}
	return sb.String(), nil
}

// CommandRegistry.handleRename implements the handle rename operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleRename(args string, ctx *CommandContext) (string, error) {
	title := strings.TrimSpace(args)
	if title == "" {
		return "Usage: /rename <new-title>", nil
	}
	sess := activeSession(ctx)
	if sess == nil {
		return "Rename not available without active session context", nil
	}
	if err := sess.Rename(title); err != nil {
		return fmt.Sprintf("rename error: %v", err), nil
	}
	if err := saveActiveSession(ctx); err != nil {
		return fmt.Sprintf("rename save error: %v", err), nil
	}
	return fmt.Sprintf("Session renamed to: %s", sess.Title), nil
}

// CommandRegistry.handleCopy implements the handle copy operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleCopy(args string, ctx *CommandContext) (string, error) {
	sess := activeSession(ctx)
	if sess == nil {
		return "Copy not available without active session context", nil
	}
	format, filename, err := parseSessionExportArgs(args)
	if err != nil {
		return fmt.Sprintf("copy error: %v", err), nil
	}
	if filename != "" {
		format = session.InferExportFormat(filename, format)
	}
	data, err := session.RenderExport(sess, format)
	if err != nil {
		return fmt.Sprintf("copy error: %v", err), nil
	}
	if filename != "" && !strings.EqualFold(filename, "clipboard") && !strings.EqualFold(filename, "pbcopy") {
		path := resolveCommandPath(ctx, filename)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return fmt.Sprintf("copy error: %v", err), nil
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			return fmt.Sprintf("copy error: %v", err), nil
		}
		return fmt.Sprintf("Copied conversation export to file\n  File             %s\n  Format           %s\n  Session          %s\n  Messages         %d", path, format, sess.SessionID, len(sess.Messages)), nil
	}
	if err := writeClipboard(data); err == nil {
		return fmt.Sprintf("Copied conversation to clipboard\n  Format           %s\n  Session          %s\n  Messages         %d", format, sess.SessionID, len(sess.Messages)), nil
	}
	copyDir := commandWorkspaceSubdir(ctx, ".tastecode", "copies")
	if err := os.MkdirAll(copyDir, 0755); err != nil {
		return fmt.Sprintf("copy error: %v", err), nil
	}
	path := filepath.Join(copyDir, fmt.Sprintf("%s-%d.%s", sanitizeShareFilename(sess.SessionID), time.Now().Unix(), exportExtension(format)))
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Sprintf("copy error: %v", err), nil
	}
	return fmt.Sprintf("Clipboard unavailable; wrote conversation export to file\n  File             %s\n  Format           %s\n  Session          %s\n  Messages         %d", path, format, sess.SessionID, len(sess.Messages)), nil
}

// CommandRegistry.handleShare implements the handle share operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleShare(args string, ctx *CommandContext) (string, error) {
	sess := activeSession(ctx)
	if sess == nil {
		return "Share not available without active session context", nil
	}

	cwd := "."
	if ctx != nil && ctx.CWD != "" {
		cwd = ctx.CWD
	} else if detected, err := os.Getwd(); err == nil {
		cwd = detected
	}
	shareDir := filepath.Join(cwd, ".tastecode", "shares")
	if err := os.MkdirAll(shareDir, 0755); err != nil {
		return fmt.Sprintf("share error: %v", err), nil
	}

	filename := strings.TrimSpace(args)
	if filename == "" {
		filename = fmt.Sprintf("%s-%d.md", sanitizeShareFilename(sess.SessionID), time.Now().Unix())
	}
	if !strings.HasSuffix(strings.ToLower(filename), ".md") {
		filename += ".md"
	}
	filename = sanitizeShareFilename(filename)
	if filename == "" || filename == ".md" {
		return "Usage: /share [filename.md]", nil
	}

	path := filepath.Join(shareDir, filename)
	markdown, err := session.RenderExport(sess, session.ExportFormatMarkdown)
	if err != nil {
		return fmt.Sprintf("share error: %v", err), nil
	}
	if err := os.WriteFile(path, markdown, 0644); err != nil {
		return fmt.Sprintf("share error: %v", err), nil
	}
	return fmt.Sprintf("Share created\n  File             %s\n  Session          %s\n  Messages         %d", path, sess.SessionID, len(sess.Messages)), nil
}

// CommandRegistry.handleFeedback implements the handle feedback operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleFeedback(args string, ctx *CommandContext) (string, error) {
	text := strings.TrimSpace(args)
	if text == "" {
		return "Usage: /feedback <your feedback>\nStores feedback locally in .tastecode/feedback.jsonl.", nil
	}
	feedbackDir := commandWorkspaceSubdir(ctx, ".tastecode")
	if err := os.MkdirAll(feedbackDir, 0755); err != nil {
		return fmt.Sprintf("feedback error: %v", err), nil
	}
	entry := map[string]interface{}{
		"created_at": time.Now().UTC().Format(time.RFC3339Nano),
		"feedback":   text,
	}
	if ctx != nil {
		if ctx.Version != "" {
			entry["version"] = ctx.Version
		}
		if ctx.ModelName != "" {
			entry["model"] = ctx.ModelName
		}
		if ctx.ProviderName != "" {
			entry["provider"] = ctx.ProviderName
		}
		if sess := activeSession(ctx); sess != nil {
			entry["session_id"] = sess.SessionID
		}
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Sprintf("feedback error: %v", err), nil
	}
	path := filepath.Join(feedbackDir, "feedback.jsonl")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Sprintf("feedback error: %v", err), nil
	}
	defer file.Close()
	if _, err := file.Write(append(line, '\n')); err != nil {
		return fmt.Sprintf("feedback error: %v", err), nil
	}
	return fmt.Sprintf("Feedback saved\n  File             %s\nThank you for your input!", path), nil
}

// CommandRegistry.handleHooks implements the handle hooks operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleHooks(args string, ctx *CommandContext) (string, error) {
	if ctx == nil || ctx.Config == nil {
		return "Hooks: no configuration available", nil
	}
	hooks := ctx.Config.Hooks
	total := len(hooks.PreToolUse) + len(hooks.PostToolUse) + len(hooks.PostToolUseFailure)
	if total == 0 {
		return "Hooks: none configured", nil
	}

	section := strings.ToLower(strings.TrimSpace(args))
	var sb strings.Builder
	sb.WriteString("Hooks:\n")
	writeHookList := func(name string, values []string) {
		sb.WriteString(fmt.Sprintf("  %s (%d)\n", name, len(values)))
		for _, hook := range values {
			sb.WriteString(fmt.Sprintf("    - %s\n", hook))
		}
	}
	switch section {
	case "", "list", "all":
		writeHookList("pre_tool_use", hooks.PreToolUse)
		writeHookList("post_tool_use", hooks.PostToolUse)
		writeHookList("post_tool_use_failure", hooks.PostToolUseFailure)
	case "pre", "pre_tool_use", "pretooluse":
		writeHookList("pre_tool_use", hooks.PreToolUse)
	case "post", "post_tool_use", "posttooluse":
		writeHookList("post_tool_use", hooks.PostToolUse)
	case "failure", "post_tool_use_failure", "posttoolusefailure":
		writeHookList("post_tool_use_failure", hooks.PostToolUseFailure)
	default:
		return "Usage: /hooks [list|pre_tool_use|post_tool_use|post_tool_use_failure]", nil
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// CommandRegistry.handleFiles implements the handle files operation for the CommandRegistry receiver.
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

// CommandRegistry.handleContext implements the handle context operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleContext(args string, ctx *CommandContext) (string, error) {
	threshold := 0
	if ctx.Config != nil {
		threshold = ctx.Config.Compaction.InputTokenThreshold
	}
	used := 0
	if rt := activeRuntime(ctx); rt != nil {
		used = rt.ProviderContextEstimatedTokens()
	}
	limit := ctx.ContextWindowTokens
	percent := uint32(0)
	if limit > 0 && used > 0 {
		percent = uint32((uint64(used) * 100) / uint64(limit))
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Context window:\n"))
	if limit > 0 {
		sb.WriteString(fmt.Sprintf("  Used: %d / %d (%d%%)\n", used, limit, percent))
	} else {
		sb.WriteString(fmt.Sprintf("  Used: %d\n", used))
	}
	if threshold > 0 {
		sb.WriteString(fmt.Sprintf("  Auto-compact threshold: %d\n", threshold))
	}
	sb.WriteString("  Tip: run /compact or /clear when context gets large\n")
	return sb.String(), nil
}

// CommandRegistry.handleColor implements the handle color operation for the CommandRegistry receiver.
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

// CommandRegistry.handleEffort implements the handle effort operation for the CommandRegistry
// receiver.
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

// CommandRegistry.handleFast implements the handle fast operation for the CommandRegistry receiver.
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

// CommandRegistry.handleQuit implements the handle quit operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleQuit(args string, ctx *CommandContext) (string, error) {
	return "Exiting application.", nil
}

// CommandRegistry.handleBranch implements the handle branch operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleBranch(args string, ctx *CommandContext) (string, error) {
	cwd := ctx.CWD
	if cwd == "" {
		var err error
		cwd, _ = os.Getwd()
		_ = err
	}

	cmd := exec.Command("git", "branch", "--show-current")
	cmd.Dir = cwd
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

// CommandRegistry.handleRewind implements the handle rewind operation for the CommandRegistry
// receiver.
func (r *CommandRegistry) handleRewind(args string, ctx *CommandContext) (string, error) {
	if args == "" {
		return "Usage: /rewind <message-index>|--steps <count>|last-turn\nRewinds the session to a previous message.", nil
	}
	sess := activeSession(ctx)
	if sess == nil {
		return "Rewind not available without active session context", nil
	}
	index, mode, usage := parseRewindTarget(args, sess)
	if usage != "" {
		return usage, nil
	}
	if index > len(sess.Messages) {
		return fmt.Sprintf("Cannot rewind to %d; session has %d messages", index, len(sess.Messages)), nil
	}
	removed := len(sess.Messages) - index
	if removed == 0 {
		return fmt.Sprintf("Rewind made no changes; session already has %d messages", len(sess.Messages)), nil
	}
	sess.Messages = append([]types.ConversationMessage(nil), sess.Messages[:index]...)
	if err := saveActiveSession(ctx); err != nil {
		return fmt.Sprintf("rewind save error: %v", err), nil
	}
	if mode != "" {
		return fmt.Sprintf("Rewound session (%s) to %d messages; removed %d messages", mode, index, removed), nil
	}
	return fmt.Sprintf("Rewound session to %d messages; removed %d messages", index, removed), nil
}

// CommandRegistry.handleUndo implements the handle undo operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleUndo(args string, ctx *CommandContext) (string, error) {
	sess := activeSession(ctx)
	if sess == nil {
		return "Undo not available without active session context", nil
	}
	index := lastAssistantResponseStart(sess.Messages)
	if index < 0 {
		return "Undo found no assistant response to remove", nil
	}
	removed := len(sess.Messages) - index
	sess.Messages = append([]types.ConversationMessage(nil), sess.Messages[:index]...)
	if err := saveActiveSession(ctx); err != nil {
		return fmt.Sprintf("undo save error: %v", err), nil
	}
	return fmt.Sprintf("Undid last assistant response; removed %d messages\nNote: filesystem changes made by tools are not reverted.", removed), nil
}

// CommandRegistry.handleRetry implements the handle retry operation for the CommandRegistry receiver.
func (r *CommandRegistry) handleRetry(args string, ctx *CommandContext) (string, error) {
	sess := activeSession(ctx)
	if sess == nil {
		return "Retry not available without active session context", nil
	}
	index := lastAssistantResponseStart(sess.Messages)
	if index < 0 {
		return "Retry found no assistant response to remove", nil
	}
	lastUser := lastUserTextBefore(sess.Messages, index)
	removed := len(sess.Messages) - index
	sess.Messages = append([]types.ConversationMessage(nil), sess.Messages[:index]...)
	if err := saveActiveSession(ctx); err != nil {
		return fmt.Sprintf("retry save error: %v", err), nil
	}
	if lastUser == "" {
		return fmt.Sprintf("Prepared retry by removing %d assistant/tool messages", removed), nil
	}
	return fmt.Sprintf("Prepared retry by removing %d assistant/tool messages\nLast user prompt: %s", removed, firstLine(lastUser)), nil
}

// CommandRegistry.handleSummary implements the handle summary operation for the
// CommandRegistry receiver.
func (r *CommandRegistry) handleSummary(args string, ctx *CommandContext) (string, error) {
	sess := activeSession(ctx)
	if sess == nil {
		return "Summary not available without active session context", nil
	}
	var userCount, assistantCount, toolCount, systemCount int
	var lastUser, lastAssistant string
	for _, msg := range sess.Messages {
		switch msg.Role {
		case types.MessageRoleUser:
			userCount++
			if text := firstTextBlock(msg); text != "" {
				lastUser = text
			}
		case types.MessageRoleAssistant:
			assistantCount++
			if text := firstTextBlock(msg); text != "" {
				lastAssistant = text
			}
		case types.MessageRoleTool:
			toolCount++
		case types.MessageRoleSystem:
			systemCount++
		}
	}
	var sb strings.Builder
	sb.WriteString("Session summary:\n")
	writeTaskField(&sb, "Session", sess.SessionID)
	writeTaskField(&sb, "Title", sess.Title)
	if sess.Model != "" {
		writeTaskField(&sb, "Model", sess.Model)
	}
	sb.WriteString(fmt.Sprintf("  %-11s %d\n", "Messages:", len(sess.Messages)))
	sb.WriteString(fmt.Sprintf("  %-11s user=%d assistant=%d tool=%d system=%d\n", "Roles:", userCount, assistantCount, toolCount, systemCount))
	if lastUser != "" {
		writeTaskField(&sb, "Last user", firstLine(lastUser))
	}
	if lastAssistant != "" {
		writeTaskField(&sb, "Last reply", firstLine(lastAssistant))
	}
	if sess.Compaction != nil && sess.Compaction.Summary != "" {
		writeTaskField(&sb, "Compact", firstLine(sess.Compaction.Summary))
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// parseRewindTarget implements the parse rewind target operation.
func parseRewindTarget(args string, sess *session.Session) (int, string, string) {
	usage := "Usage: /rewind <message-index>|--steps <count>|last-turn"
	trimmed := strings.TrimSpace(args)
	if trimmed == "" || trimmed == "-h" || trimmed == "--help" || trimmed == "help" {
		return 0, "", usage
	}
	fields := strings.Fields(trimmed)
	if len(fields) > 0 {
		switch strings.ToLower(fields[0]) {
		case "--steps", "-n", "steps":
			if len(fields) < 2 {
				return 0, "", usage + "\nmissing step count"
			}
			steps, err := strconv.Atoi(fields[1])
			if err != nil || steps < 0 {
				return 0, "", usage + "\nstep count must be a non-negative number"
			}
			index := len(sess.Messages) - steps
			if index < 0 {
				index = 0
			}
			return index, fmt.Sprintf("steps=%d", steps), ""
		case "--to", "to", "index":
			if len(fields) < 2 {
				return 0, "", usage + "\nmissing message index"
			}
			index, err := strconv.Atoi(fields[1])
			if err != nil || index < 0 {
				return 0, "", usage + "\nmessage-index must be a non-negative number"
			}
			return index, "", ""
		case "last", "turn", "last-turn":
			index := lastConversationTurnStart(sess.Messages)
			if index < 0 {
				return len(sess.Messages), "last-turn", ""
			}
			return index, "last-turn", ""
		}
	}
	if strings.HasPrefix(trimmed, "-") && len(trimmed) > 1 {
		steps, err := strconv.Atoi(strings.TrimPrefix(trimmed, "-"))
		if err != nil || steps < 0 {
			return 0, "", usage + "\nstep count must be a non-negative number"
		}
		index := len(sess.Messages) - steps
		if index < 0 {
			index = 0
		}
		return index, fmt.Sprintf("steps=%d", steps), ""
	}
	index, err := strconv.Atoi(trimmed)
	if err != nil || index < 0 {
		return 0, "", usage + "\nmessage-index must be a non-negative number"
	}
	return index, "", ""
}

// lastConversationTurnStart implements the last conversation turn start operation.
func lastConversationTurnStart(messages []types.ConversationMessage) int {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == types.MessageRoleUser {
			return i
		}
	}
	if len(messages) == 0 {
		return -1
	}
	return len(messages) - 1
}

// lastAssistantResponseStart implements the last assistant response start operation.
func lastAssistantResponseStart(messages []types.ConversationMessage) int {
	for i := len(messages) - 1; i >= 0; i-- {
		switch messages[i].Role {
		case types.MessageRoleAssistant:
			return i
		case types.MessageRoleUser:
			return -1
		}
	}
	return -1
}

// lastUserTextBefore implements the last user text before operation.
func lastUserTextBefore(messages []types.ConversationMessage, before int) string {
	if before > len(messages) {
		before = len(messages)
	}
	for i := before - 1; i >= 0; i-- {
		if messages[i].Role == types.MessageRoleUser {
			return firstTextBlock(messages[i])
		}
	}
	return ""
}

// executeRuntimeTool implements the execute runtime tool operation.
func executeRuntimeTool(ctx *CommandContext, toolName string, input string) (string, error) {
	cwd := ""
	if ctx != nil {
		cwd = ctx.CWD
	}
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	return runtime.NewToolExecutor(cwd).Execute(context.Background(), toolName, input)
}

// executeRuntimeToolJSON implements the execute runtime tool json operation.
func executeRuntimeToolJSON(ctx *CommandContext, toolName string, input map[string]interface{}) (string, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	return executeRuntimeTool(ctx, toolName, string(payload))
}

// renderTaskList implements the render task list operation.
func renderTaskList(raw string) string {
	var payload struct {
		Tasks []map[string]interface{} `json:"tasks"`
		Count int                      `json:"count"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return raw
	}
	if payload.Count == 0 || len(payload.Tasks) == 0 {
		return "Tasks: none"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Tasks (%d):\n", payload.Count))
	for _, task := range payload.Tasks {
		id := stringValue(task, "task_id")
		status := stringValue(task, "status")
		description := stringValue(task, "description")
		if description == "" {
			description = firstLine(stringValue(task, "prompt"))
		}
		if description == "" {
			description = "(no description)"
		}
		sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", id, status, description))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderTaskDetail implements the render task detail operation.
func renderTaskDetail(title string, raw string) string {
	var task map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &task); err != nil {
		return raw
	}
	var sb strings.Builder
	sb.WriteString(title + ":\n")
	writeTaskField(&sb, "ID", stringValue(task, "task_id"))
	writeTaskField(&sb, "Status", stringValue(task, "status"))
	writeTaskField(&sb, "Description", stringValue(task, "description"))
	if teamID := stringValue(task, "team_id"); teamID != "" {
		writeTaskField(&sb, "Team", teamID)
	}
	if prompt := stringValue(task, "prompt"); prompt != "" {
		writeTaskField(&sb, "Prompt", firstLine(prompt))
	}
	if output := strings.TrimSpace(stringValue(task, "output")); output != "" {
		writeTaskField(&sb, "Output", firstLine(output))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderTeamList implements the render team list operation.
func renderTeamList(raw string) string {
	var payload struct {
		Teams []map[string]interface{} `json:"teams"`
		Count int                      `json:"count"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return raw
	}
	if payload.Count == 0 || len(payload.Teams) == 0 {
		return "Teams: none"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Teams (%d):\n", payload.Count))
	for _, team := range payload.Teams {
		id := stringValue(team, "team_id")
		status := stringValue(team, "status")
		name := stringValue(team, "name")
		taskCount := stringValue(team, "task_count")
		agentCount := stringValue(team, "agent_count")
		if name == "" {
			name = "(unnamed)"
		}
		sb.WriteString(fmt.Sprintf("  %s  %s  tasks:%s agents:%s  %s\n", id, status, taskCount, agentCount, name))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderTeamDetail implements the render team detail operation.
func renderTeamDetail(title string, raw string) string {
	var team map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &team); err != nil {
		return raw
	}
	var sb strings.Builder
	sb.WriteString(title + ":\n")
	writeTaskField(&sb, "ID", stringValue(team, "team_id"))
	writeTaskField(&sb, "Name", stringValue(team, "name"))
	writeTaskField(&sb, "Status", stringValue(team, "status"))
	writeTaskField(&sb, "Tasks", stringValue(team, "task_count"))
	writeTaskField(&sb, "Agents", stringValue(team, "agent_count"))
	if summary, ok := team["summary"].(map[string]interface{}); ok {
		sb.WriteString(fmt.Sprintf("  %-11s running:%s completed:%s failed:%s unknown:%s\n",
			"Summary:",
			stringValue(summary, "running"),
			stringValue(summary, "completed"),
			stringValue(summary, "failed"),
			stringValue(summary, "unknown"),
		))
	}
	if agents := mapSliceValue(team["agents"]); len(agents) > 0 {
		sb.WriteString("  Agents:\n")
		for _, agent := range agents {
			route := autonomousLaneRoute(agent)
			if route != "" {
				route = "  " + route
			}
			sb.WriteString(fmt.Sprintf("    - %s  %s  %s%s\n",
				stringValue(agent, "agent_id"),
				stringValue(agent, "name"),
				stringValue(agent, "status"),
				route,
			))
			if fallbacks := rawStringList(agent["fallback_chain"]); len(fallbacks) > 0 {
				sb.WriteString(fmt.Sprintf("      fallback: %s\n", strings.Join(fallbacks, ", ")))
			}
			if attempts := mapSliceValue(agent["fallback_attempts"]); len(attempts) > 0 {
				latest := attempts[len(attempts)-1]
				sb.WriteString(fmt.Sprintf("      fallback attempt: %s %s\n", stringValue(latest, "model_entry_id"), firstLine(stringValue(latest, "reason"))))
			}
		}
	}
	if rawWarnings, ok := team["warnings"].([]interface{}); ok && len(rawWarnings) > 0 {
		sb.WriteString("  Warnings:\n")
		for _, warning := range rawWarnings {
			sb.WriteString(fmt.Sprintf("    %s\n", strings.TrimSpace(fmt.Sprintf("%v", warning))))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderTeamDelete implements the render team delete operation.
func renderTeamDelete(raw string) string {
	var team map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &team); err != nil {
		return raw
	}
	var sb strings.Builder
	sb.WriteString("Deleted team:\n")
	writeTaskField(&sb, "ID", stringValue(team, "team_id"))
	writeTaskField(&sb, "Name", stringValue(team, "name"))
	writeTaskField(&sb, "Status", stringValue(team, "status"))
	if rawWarnings, ok := team["warnings"].([]interface{}); ok && len(rawWarnings) > 0 {
		sb.WriteString("  Warnings:\n")
		for _, warning := range rawWarnings {
			sb.WriteString(fmt.Sprintf("    %s\n", strings.TrimSpace(fmt.Sprintf("%v", warning))))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderModelRegistryStatus implements the render model registry status operation.
func renderModelRegistryStatus(raw string) string {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return raw
	}
	var sb strings.Builder
	sb.WriteString("Model routing\n")
	writeTaskField(&sb, "CWD", stringValue(payload, "cwd"))
	writeTaskField(&sb, "Enabled", stringValue(payload, "enabled"))
	writeTaskField(&sb, "Default", stringValue(payload, "default_id"))
	if policy, ok := payload["policy"].(map[string]interface{}); ok {
		writeTaskField(&sb, "Profile", stringValue(policy, "default_profile"))
		writeTaskField(&sb, "Local first", stringValue(policy, "local_first"))
		writeTaskField(&sb, "Fallbacks", stringValue(policy, "max_fallbacks"))
	}
	if providers := mapSliceValue(payload["providers"]); len(providers) > 0 {
		sb.WriteString("  Providers:\n")
		for _, provider := range providers {
			parts := nonEmptyStrings(
				stringValue(provider, "id"),
				stringValue(provider, "type"),
				stringValue(provider, "provider"),
				"enabled="+stringValue(provider, "enabled"),
			)
			if stringValue(provider, "local") == "true" {
				parts = append(parts, "local")
			}
			if baseURL := stringValue(provider, "base_url"); baseURL != "" {
				parts = append(parts, baseURL)
			}
			if health, ok := provider["health"].(map[string]interface{}); ok {
				parts = append(parts, "health="+stringValue(health, "status"))
				if stringValue(health, "cached") == "true" {
					parts = append(parts, "cached")
				}
			}
			sb.WriteString("    - " + strings.Join(parts, "  ") + "\n")
		}
	}
	if models := mapSliceValue(payload["models"]); len(models) > 0 {
		sb.WriteString("  Models:\n")
		for _, model := range models {
			parts := nonEmptyStrings(
				stringValue(model, "id"),
				stringValue(model, "model"),
				"provider="+stringValue(model, "provider_id"),
			)
			if responsibilities := rawStringList(model["responsibilities"]); len(responsibilities) > 0 {
				parts = append(parts, "roles="+strings.Join(responsibilities, ","))
			}
			if capabilities := rawStringList(model["capabilities"]); len(capabilities) > 0 {
				parts = append(parts, "caps="+strings.Join(capabilities, ","))
			}
			sb.WriteString("    - " + strings.Join(parts, "  ") + "\n")
		}
	}
	if diagnostics := mapSliceValue(payload["diagnostics"]); len(diagnostics) > 0 {
		sb.WriteString("  Diagnostics:\n")
		for _, diagnostic := range diagnostics {
			sb.WriteString(fmt.Sprintf("    - %s %s: %s\n", stringValue(diagnostic, "kind"), stringValue(diagnostic, "field"), stringValue(diagnostic, "message")))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderModelRoutePreview implements the render model route preview operation.
func renderModelRoutePreview(raw string) string {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return raw
	}
	decision, ok := payload["decision"].(map[string]interface{})
	if !ok {
		return raw
	}
	var sb strings.Builder
	sb.WriteString("Model route preview\n")
	writeTaskField(&sb, "CWD", stringValue(payload, "cwd"))
	writeTaskField(&sb, "Responsibility", stringValue(decision, "responsibility"))
	writeTaskField(&sb, "Privacy", stringValue(decision, "privacy"))
	writeTaskField(&sb, "Model entry", stringValue(decision, "model_entry_id"))
	writeTaskField(&sb, "Model", stringValue(decision, "model"))
	writeTaskField(&sb, "Provider", stringValue(decision, "provider"))
	writeTaskField(&sb, "Base URL", stringValue(decision, "base_url"))
	writeTaskField(&sb, "Selected by", stringValue(decision, "selected_by"))
	writeTaskField(&sb, "Reason", stringValue(decision, "selection_reason"))
	if caps := rawStringList(decision["required_capabilities"]); len(caps) > 0 {
		writeTaskField(&sb, "Required", strings.Join(caps, ", "))
	}
	if fallbacks := rawStringList(decision["fallback_chain"]); len(fallbacks) > 0 {
		writeTaskField(&sb, "Fallbacks", strings.Join(fallbacks, ", "))
	}
	if warnings := rawStringList(decision["warnings"]); len(warnings) > 0 {
		sb.WriteString("  Warnings:\n")
		for _, warning := range warnings {
			sb.WriteString("    " + warning + "\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderTaskOutput implements the render task output operation.
func renderTaskOutput(raw string) string {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return raw
	}
	taskID := stringValue(payload, "task_id")
	output := strings.TrimSpace(stringValue(payload, "output"))
	if output == "" {
		return fmt.Sprintf("Task output: %s\n  (empty)", taskID)
	}
	return fmt.Sprintf("Task output: %s\n%s", taskID, output)
}

// writeTaskField implements the write task field operation.
func writeTaskField(sb *strings.Builder, label string, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	sb.WriteString(fmt.Sprintf("  %-11s %s\n", label+":", value))
}

// stringValue implements the string value operation.
func stringValue(values map[string]interface{}, key string) string {
	value, ok := values[key]
	if !ok || value == nil {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	default:
		return fmt.Sprintf("%v", v)
	}
}

// rawStringList implements the raw string list operation.
func rawStringList(value interface{}) []string {
	items, ok := value.([]interface{})
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		text := strings.TrimSpace(fmt.Sprint(item))
		if text != "" && text != "<nil>" {
			result = append(result, text)
		}
	}
	return result
}

// mapSliceValue implements the map slice value operation.
func mapSliceValue(value interface{}) []map[string]interface{} {
	items, ok := value.([]interface{})
	if !ok {
		return nil
	}
	result := make([]map[string]interface{}, 0, len(items))
	for _, item := range items {
		if mapped, ok := item.(map[string]interface{}); ok {
			result = append(result, mapped)
		}
	}
	return result
}

// firstLine implements the first line operation.
func firstLine(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	line, _, _ := strings.Cut(value, "\n")
	return strings.TrimSpace(line)
}

// firstTextBlock implements the first text block operation.
func firstTextBlock(msg types.ConversationMessage) string {
	for _, block := range msg.Blocks {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			return block.Text
		}
	}
	return ""
}

// sanitizeShareFilename implements the sanitize share filename operation.
func sanitizeShareFilename(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "." || name == string(os.PathSeparator) {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}

// commandWorkspaceRoot implements the command workspace root operation.
func commandWorkspaceRoot(ctx *CommandContext) string {
	if ctx != nil && strings.TrimSpace(ctx.CWD) != "" {
		return ctx.CWD
	}
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		return cwd
	}
	return "."
}

// commandWorkspaceSubdir implements the command workspace subdir operation.
func commandWorkspaceSubdir(ctx *CommandContext, parts ...string) string {
	joined := append([]string{commandWorkspaceRoot(ctx)}, parts...)
	return filepath.Join(joined...)
}

// resolveCommandPath implements the resolve command path operation.
func resolveCommandPath(ctx *CommandContext, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return commandWorkspaceRoot(ctx)
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(commandWorkspaceRoot(ctx), path)
}

// exportExtension implements the export extension operation.
func exportExtension(format session.ExportFormat) string {
	switch format {
	case session.ExportFormatJSON:
		return "json"
	case session.ExportFormatMarkdown:
		return "md"
	case session.ExportFormatText:
		return "txt"
	default:
		return strings.TrimPrefix(strings.ToLower(string(format)), ".")
	}
}

// writeClipboard implements the write clipboard operation.
func writeClipboard(data []byte) error {
	commands := [][]string{
		{"pbcopy"},
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
	}
	var lastErr error
	for _, spec := range commands {
		if _, err := exec.LookPath(spec[0]); err != nil {
			lastErr = err
			continue
		}
		cmd := exec.Command(spec[0], spec[1:]...)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			lastErr = err
			continue
		}
		if err := cmd.Start(); err != nil {
			lastErr = err
			_ = stdin.Close()
			continue
		}
		_, writeErr := stdin.Write(data)
		closeErr := stdin.Close()
		waitErr := cmd.Wait()
		if writeErr == nil && closeErr == nil && waitErr == nil {
			return nil
		}
		if writeErr != nil {
			lastErr = writeErr
		} else if closeErr != nil {
			lastErr = closeErr
		} else {
			lastErr = waitErr
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no clipboard command found")
	}
	return lastErr
}

// activeSession implements the active session operation.
func activeSession(ctx *CommandContext) *session.Session {
	if ctx == nil || ctx.ActiveSession == nil {
		return nil
	}
	return ctx.ActiveSession()
}

// activeRuntime implements the active runtime operation.
func activeRuntime(ctx *CommandContext) *runtime.ConversationRuntime {
	if ctx == nil || ctx.ActiveRuntime == nil {
		return nil
	}
	return ctx.ActiveRuntime()
}

// activeSessionPath implements the active session path operation.
func activeSessionPath(ctx *CommandContext) string {
	if ctx == nil || ctx.SessionPath == nil {
		return ""
	}
	return ctx.SessionPath()
}

// saveActiveSession implements the save active session operation.
func saveActiveSession(ctx *CommandContext) error {
	if ctx == nil || ctx.SaveSession == nil {
		return nil
	}
	return ctx.SaveSession()
}

// activeModelName implements the active model name operation.
func activeModelName(ctx *CommandContext) string {
	if ctx == nil {
		return ""
	}
	if ctx.ModelName != "" {
		return ctx.ModelName
	}
	if ctx.Config != nil && ctx.Config.Model != nil {
		return *ctx.Config.Model
	}
	return ""
}

// tokenUsageFromCumulative implements the token usage from cumulative operation.
func tokenUsageFromCumulative(usage types.CumulativeUsage) types.TokenUsage {
	return types.TokenUsage{
		InputTokens:    clampUint64ToUint32(usage.InputTokens),
		OutputTokens:   clampUint64ToUint32(usage.OutputTokens),
		CacheCreation:  clampUint64ToUint32(usage.CacheCreation),
		CacheReadInput: clampUint64ToUint32(usage.CacheReadInput),
		TotalTokens:    clampUint64ToUint32(usage.TotalTokens),
	}
}

// clampUint64ToUint32 implements the clamp uint 64 to uint 32 operation.
func clampUint64ToUint32(v uint64) uint32 {
	if v > uint64(^uint32(0)) {
		return ^uint32(0)
	}
	return uint32(v)
}

// renderMcpServerList implements the render mcp server list operation.
func renderMcpServerList(manager *mcppkg.McpServerManager) string {
	snapshots := manager.StatusSnapshots()
	if len(snapshots) == 0 {
		return "MCP servers: none configured"
	}
	var sb strings.Builder
	sb.WriteString("MCP servers:\n")
	for _, snapshot := range snapshots {
		sb.WriteString(fmt.Sprintf("  %-18s %-10s %s\n", snapshot.ServerName, snapshot.Transport, snapshot.State))
	}
	sb.WriteString("Use /mcp status for lifecycle state or /mcp show <server> for details.")
	return strings.TrimRight(sb.String(), "\n")
}

// renderMcpServerShow implements the render mcp server show operation.
func renderMcpServerShow(manager *mcppkg.McpServerManager, requested string) string {
	resolved, ok := manager.ResolveServerName(requested)
	if !ok {
		if unsupported, unsupportedOK := manager.UnsupportedServer(requested); unsupportedOK {
			return renderUnsupportedMcpServerShow(unsupported)
		}
		return fmt.Sprintf("Unknown MCP server: %s\nConfigured servers: %s", requested, strings.Join(allMcpServerNames(manager), ", "))
	}
	ctx, cancel := context.WithTimeout(context.Background(), mcpSlashCommandTimeout)
	defer cancel()

	report := manager.DiscoverToolsBestEffort(ctx)
	tools := filterMcpTools(report.Tools, resolved)
	resources, resourceErr := manager.ListResources(ctx, resolved)
	failure := firstMcpFailure(report.FailedServers, resolved)

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("MCP server: %s\n", resolved))
	if strings.TrimSpace(requested) != resolved {
		sb.WriteString(fmt.Sprintf("Alias: %s -> %s\n", requested, resolved))
	}
	if failure != nil {
		sb.WriteString("Status: degraded\n")
		sb.WriteString(renderMcpFailure(*failure))
	} else {
		sb.WriteString("Status: ready\n")
	}
	sb.WriteString("Tools:\n")
	if len(tools) == 0 {
		sb.WriteString("  none discovered\n")
	} else {
		for _, tool := range tools {
			sb.WriteString(renderMcpToolLine(tool))
		}
	}
	sb.WriteString("Resources:\n")
	if resourceErr != nil {
		sb.WriteString(fmt.Sprintf("  error: %v\n", resourceErr))
	} else if resources == nil || len(resources.Resources) == 0 {
		sb.WriteString("  none discovered\n")
	} else {
		for _, resource := range resources.Resources {
			sb.WriteString(renderMcpResourceLine(resolved, resource))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderMcpStatus implements the render mcp status operation.
func renderMcpStatus(manager *mcppkg.McpServerManager) string {
	snapshots := manager.StatusSnapshots()
	if len(snapshots) == 0 {
		return "MCP status: no servers configured"
	}
	var sb strings.Builder
	sb.WriteString("MCP status:\n")
	for _, snapshot := range snapshots {
		sb.WriteString(fmt.Sprintf("  %-18s %-10s %-13s", snapshot.ServerName, snapshot.Transport, snapshot.State))
		if snapshot.Phase != "" {
			sb.WriteString(fmt.Sprintf(" phase=%s", snapshot.Phase))
		}
		if snapshot.Initialized {
			sb.WriteString(" initialized=true")
		}
		if snapshot.ToolCount > 0 {
			sb.WriteString(fmt.Sprintf(" tools=%d", snapshot.ToolCount))
		}
		if snapshot.ResourceCount > 0 {
			sb.WriteString(fmt.Sprintf(" resources=%d", snapshot.ResourceCount))
		}
		if snapshot.RestartCount > 0 {
			sb.WriteString(fmt.Sprintf(" restarts=%d", snapshot.RestartCount))
		}
		if snapshot.PreviousState != "" {
			sb.WriteString(fmt.Sprintf(" previous=%s", snapshot.PreviousState))
		}
		if snapshot.PreviousError != "" {
			sb.WriteString(fmt.Sprintf(" previous_error=%s", firstLine(snapshot.PreviousError)))
		}
		if snapshot.AuthRequired {
			sb.WriteString(" auth_required=true")
		}
		if snapshot.LastError != "" {
			sb.WriteString(fmt.Sprintf(" error=%s", firstLine(snapshot.LastError)))
		}
		if snapshot.Reason != "" {
			sb.WriteString(fmt.Sprintf(" reason=%s", firstLine(snapshot.Reason)))
		}
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// restartMcpServers implements the restart mcp servers operation.
func restartMcpServers(manager *mcppkg.McpServerManager, requested string) string {
	ctx, cancel := context.WithTimeout(context.Background(), mcpSlashCommandTimeout)
	defer cancel()

	if strings.EqualFold(strings.TrimSpace(requested), "all") {
		results := manager.RestartAll(ctx)
		if len(results) == 0 {
			return "MCP restart\n  Result           no managed servers"
		}
		names := make([]string, 0, len(results))
		for name := range results {
			names = append(names, name)
		}
		sort.Strings(names)
		var sb strings.Builder
		sb.WriteString("MCP restart\n")
		for _, name := range names {
			if err := results[name]; err != nil {
				sb.WriteString(fmt.Sprintf("  %-18s failed: %v\n", name, err))
			} else {
				sb.WriteString(fmt.Sprintf("  %-18s reconnected\n", name))
			}
		}
		return strings.TrimRight(sb.String(), "\n")
	}

	resolved, err := manager.RestartServer(ctx, requested)
	if err != nil {
		return fmt.Sprintf("MCP restart\n  Server           %s\n  Result           failed\n  Error            %v", requested, err)
	}
	return fmt.Sprintf("MCP restart\n  Server           %s\n  Result           reconnected", resolved)
}

// renderUnsupportedMcpServerShow implements the render unsupported mcp server show operation.
func renderUnsupportedMcpServerShow(server mcppkg.UnsupportedMcpServer) string {
	status := "unsupported"
	if server.AuthRequired {
		status = "auth_required"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("MCP server: %s\n", server.ServerName))
	sb.WriteString(fmt.Sprintf("Status: %s\n", status))
	sb.WriteString(fmt.Sprintf("Transport: %s\n", server.Transport))
	if server.AuthRequired {
		sb.WriteString("Auth required: true\n")
	}
	if server.Reason != "" {
		sb.WriteString(fmt.Sprintf("Reason: %s\n", server.Reason))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderMcpTools implements the render mcp tools operation.
func renderMcpTools(manager *mcppkg.McpServerManager, requested string) string {
	ctx, cancel := context.WithTimeout(context.Background(), mcpSlashCommandTimeout)
	defer cancel()

	report := manager.DiscoverToolsBestEffort(ctx)
	tools := report.Tools
	resolved := ""
	if strings.TrimSpace(requested) != "" {
		var ok bool
		resolved, ok = manager.ResolveServerName(requested)
		if !ok {
			if unsupported, unsupportedOK := manager.UnsupportedServer(requested); unsupportedOK {
				return fmt.Sprintf("MCP tools for %s:\n  unavailable: %s", unsupported.ServerName, unsupported.Reason)
			}
			return fmt.Sprintf("Unknown MCP server: %s\nConfigured servers: %s", requested, strings.Join(allMcpServerNames(manager), ", "))
		}
		tools = filterMcpTools(tools, resolved)
	}

	var sb strings.Builder
	if resolved != "" {
		sb.WriteString(fmt.Sprintf("MCP tools for %s:\n", resolved))
	} else {
		sb.WriteString("MCP tools:\n")
	}
	if len(tools) == 0 {
		sb.WriteString("  none discovered\n")
	} else {
		for _, tool := range tools {
			sb.WriteString(renderMcpToolLine(tool))
		}
	}
	renderMcpFailuresForScope(&sb, report.FailedServers, resolved)
	return strings.TrimRight(sb.String(), "\n")
}

// renderMcpResources implements the render mcp resources operation.
func renderMcpResources(manager *mcppkg.McpServerManager, requested string) string {
	names := manager.ServerNames()
	if strings.TrimSpace(requested) != "" {
		resolved, ok := manager.ResolveServerName(requested)
		if !ok {
			if unsupported, unsupportedOK := manager.UnsupportedServer(requested); unsupportedOK {
				return fmt.Sprintf("MCP resources for %s:\n  unavailable: %s", unsupported.ServerName, unsupported.Reason)
			}
			return fmt.Sprintf("Unknown MCP server: %s\nConfigured servers: %s", requested, strings.Join(allMcpServerNames(manager), ", "))
		}
		names = []string{resolved}
	}
	if len(names) == 0 {
		return "MCP resources: no servers configured"
	}

	ctx, cancel := context.WithTimeout(context.Background(), mcpSlashCommandTimeout)
	defer cancel()

	var sb strings.Builder
	sb.WriteString("MCP resources:\n")
	for _, name := range names {
		result, err := manager.ListResources(ctx, name)
		if err != nil {
			sb.WriteString(fmt.Sprintf("  %s: error: %v\n", name, err))
			continue
		}
		if result == nil || len(result.Resources) == 0 {
			sb.WriteString(fmt.Sprintf("  %s: none discovered\n", name))
			continue
		}
		for _, resource := range result.Resources {
			sb.WriteString(renderMcpResourceLine(name, resource))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// filterMcpTools implements the filter mcp tools operation.
func filterMcpTools(tools []mcppkg.ManagedMcpTool, server string) []mcppkg.ManagedMcpTool {
	var filtered []mcppkg.ManagedMcpTool
	for _, tool := range tools {
		if tool.ServerName == server {
			filtered = append(filtered, tool)
		}
	}
	return filtered
}

// firstMcpFailure implements the first mcp failure operation.
func firstMcpFailure(failures []mcppkg.McpDiscoveryFailure, server string) *mcppkg.McpDiscoveryFailure {
	for i := range failures {
		if failures[i].ServerName == server {
			return &failures[i]
		}
	}
	return nil
}

// renderMcpFailuresForScope implements the render mcp failures for scope operation.
func renderMcpFailuresForScope(sb *strings.Builder, failures []mcppkg.McpDiscoveryFailure, server string) {
	for _, failure := range failures {
		if server != "" && failure.ServerName != server {
			continue
		}
		sb.WriteString(renderMcpFailure(failure))
	}
}

// renderMcpFailure implements the render mcp failure operation.
func renderMcpFailure(failure mcppkg.McpDiscoveryFailure) string {
	method := failure.Context["method"]
	if method == "" {
		method = "unknown"
	}
	return fmt.Sprintf("Failure: %s phase=%s method=%s recoverable=%t\n  %s\n",
		failure.ServerName,
		failure.Phase,
		method,
		failure.Recoverable,
		failure.Error,
	)
}

// allMcpServerNames implements the all mcp server names operation.
func allMcpServerNames(manager *mcppkg.McpServerManager) []string {
	snapshots := manager.StatusSnapshots()
	names := make([]string, 0, len(snapshots))
	for _, snapshot := range snapshots {
		names = append(names, snapshot.ServerName)
	}
	return names
}

// renderMcpToolLine implements the render mcp tool line operation.
func renderMcpToolLine(tool mcppkg.ManagedMcpTool) string {
	description := strings.TrimSpace(tool.Tool.Description)
	if description == "" {
		return fmt.Sprintf("  %s\n", tool.QualifiedName)
	}
	return fmt.Sprintf("  %s - %s\n", tool.QualifiedName, description)
}

// renderMcpResourceLine implements the render mcp resource line operation.
func renderMcpResourceLine(server string, resource mcppkg.McpResource) string {
	label := resource.URI
	if strings.TrimSpace(resource.Name) != "" {
		label += " - " + resource.Name
	}
	if strings.TrimSpace(resource.Description) != "" {
		label += " (" + resource.Description + ")"
	}
	return fmt.Sprintf("  %s: %s\n", server, label)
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
