// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ParseArgs: converts os.Args into typed action structs (Help, Version, Status, Sandbox, Doctor, Acp, Acpx, State, Init, Repl, Prompt, ResumeSession, Export). Defines OutputFormat enum and all CLI flag parsing.
package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// OutputFormat represents the output format for CLI commands.
type OutputFormat int

const (
	OutputText OutputFormat = iota
	OutputJSON
)

// OutputFormat.String returns the string representation used for display and logging.
func (f OutputFormat) String() string {
	switch f {
	case OutputText:
		return "text"
	case OutputJSON:
		return "json"
	default:
		return "unknown"
	}
}

// ParseOutputFormat parses an output format string.
func ParseOutputFormat(s string) (OutputFormat, error) {
	switch strings.ToLower(s) {
	case "text":
		return OutputText, nil
	case "json":
		return OutputJSON, nil
	default:
		return 0, fmt.Errorf("unsupported value for --output-format: %s (expected text or json)", s)
	}
}

// CliAction represents a parsed CLI action to execute.
type CliAction interface {
	isCliAction()
}

// DumpManifests dumps tool/command manifests.
type DumpManifests struct {
	OutputFormat OutputFormat
	ManifestsDir string
}

// DumpManifests.isCliAction implements the is cli action operation for the DumpManifests receiver.
func (*DumpManifests) isCliAction() {}

// BootstrapPlan prints the bootstrap plan phases.
type BootstrapPlan struct {
	OutputFormat OutputFormat
}

// BootstrapPlan.isCliAction implements the is cli action operation for the BootstrapPlan receiver.
func (*BootstrapPlan) isCliAction() {}

// Agents handles agents subcommand.
type Agents struct {
	Args         string
	OutputFormat OutputFormat
}

// Agents.isCliAction implements the is cli action operation for the Agents receiver.
func (*Agents) isCliAction() {}

// Mcp handles MCP server management.
type Mcp struct {
	Args         string
	OutputFormat OutputFormat
}

// Mcp.isCliAction implements the is cli action operation for the Mcp receiver.
func (*Mcp) isCliAction() {}

// Skills handles skills subcommand.
type Skills struct {
	Args         string
	OutputFormat OutputFormat
}

// Skills.isCliAction implements the is cli action operation for the Skills receiver.
func (*Skills) isCliAction() {}

// PluginCommand manages local plugin bundles.
type PluginCommand struct {
	Command      string
	Args         []string
	OutputFormat OutputFormat
}

// PluginCommand.isCliAction implements the is cli action operation for the PluginCommand receiver.
func (*PluginCommand) isCliAction() {}

// Auth handles provider authentication commands.
type Auth struct {
	Args         string
	OutputFormat OutputFormat
}

// Auth.isCliAction implements the is cli action operation for the Auth receiver.
func (*Auth) isCliAction() {}

// PrintSystemPrompt prints the system prompt.
type PrintSystemPrompt struct {
	Cwd          string
	Date         string
	OutputFormat OutputFormat
}

// PrintSystemPrompt.isCliAction implements the is cli action operation for the
// PrintSystemPrompt receiver.
func (*PrintSystemPrompt) isCliAction() {}

// Version prints version information.
type Version struct {
	OutputFormat OutputFormat
}

// Version.isCliAction implements the is cli action operation for the Version receiver.
func (*Version) isCliAction() {}

// ResumeSession resumes a saved session with optional slash commands.
type ResumeSession struct {
	SessionPath  string
	Commands     []string
	OutputFormat OutputFormat
}

// ResumeSession.isCliAction implements the is cli action operation for the ResumeSession receiver.
func (*ResumeSession) isCliAction() {}

// Status shows the current workspace status snapshot.
type Status struct {
	Model          string
	PermissionMode config.PermissionMode
	OutputFormat   OutputFormat
}

// Status.isCliAction implements the is cli action operation for the Status receiver.
func (*Status) isCliAction() {}

// Sandbox shows sandbox isolation status.
type Sandbox struct {
	OutputFormat OutputFormat
}

// Sandbox.isCliAction implements the is cli action operation for the Sandbox receiver.
func (*Sandbox) isCliAction() {}

// Prompt sends a single prompt and exits (non-interactive).
type Prompt struct {
	Prompt          string
	Model           string
	BaseURL         string
	OutputFormat    OutputFormat
	AllowedTools    []string
	PermissionMode  config.PermissionMode
	Compact         bool
	BaseCommit      string
	ReasoningEffort string
	AllowBroadCwd   bool
}

// Prompt.isCliAction implements the is cli action operation for the Prompt receiver.
func (*Prompt) isCliAction() {}

// Doctor runs diagnostics on local auth, config, workspace, sandbox, and stored tool errors.
type Doctor struct {
	SessionID    string
	AgentMode    string
	FixMode      string
	ReportMode   string
	OutputFormat OutputFormat
}

// Doctor.isCliAction implements the is cli action operation for the Doctor receiver.
func (*Doctor) isCliAction() {}

// Acp shows ACP/Zed editor integration status.
type Acp struct {
	OutputFormat OutputFormat
}

// Acp.isCliAction implements the is cli action operation for the Acp receiver.
func (*Acp) isCliAction() {}

// Acpx runs or diagnoses the openclaw/acpx headless ACP client.
type Acpx struct {
	Args         []string
	OutputFormat OutputFormat
}

// Acpx.isCliAction implements the is cli action operation for the Acpx receiver.
func (*Acpx) isCliAction() {}

// State reads and prints worker state file.
type State struct {
	OutputFormat OutputFormat
}

// State.isCliAction implements the is cli action operation for the State receiver.
func (*State) isCliAction() {}

// Init initializes tastecode in the current directory.
type Init struct {
	OutputFormat OutputFormat
}

// Init.isCliAction implements the is cli action operation for the Init receiver.
func (*Init) isCliAction() {}

// Export exports a session to markdown or text.
type Export struct {
	SessionReference string
	OutputPath       string
	OutputFormat     OutputFormat
}

// Export.isCliAction implements the is cli action operation for the Export receiver.
func (*Export) isCliAction() {}

// SessionPersistenceCommand manages session persistence import/export utilities.
type SessionPersistenceCommand struct {
	Args         []string
	OutputFormat OutputFormat
}

// SessionPersistenceCommand.isCliAction implements the is cli action operation for the
// SessionPersistenceCommand receiver.
func (*SessionPersistenceCommand) isCliAction() {}

// Repl starts the interactive REPL.
type Repl struct {
	Model           string
	AllowedTools    []string
	PermissionMode  config.PermissionMode
	BaseCommit      string
	ReasoningEffort string
	AllowBroadCwd   bool
	Theme           string
}

// Repl.isCliAction implements the is cli action operation for the Repl receiver.
func (*Repl) isCliAction() {}

// Monitor starts the central read-only runtime monitor coordinator.
type Monitor struct {
	Host          string
	Port          int
	Token         string
	RetentionDays int
	StorePath     string
	Pprof         bool
}

// Monitor.isCliAction implements the is cli action operation for the Monitor receiver.
func (*Monitor) isCliAction() {}

// Web starts the HTTP runtime API used by Flutter clients.
type Web struct {
	Model            string
	AllowedTools     []string
	PermissionMode   config.PermissionMode
	BaseCommit       string
	ReasoningEffort  string
	AllowBroadCwd    bool
	Theme            string
	Host             string
	Port             int
	Open             bool
	PublicURL        string
	CloudflareTunnel bool
	AutoTunnel       bool
	NoTunnel         bool
}

// Web.isCliAction implements the is cli action operation for the Web receiver.
func (*Web) isCliAction() {}

// HelpTopic shows help for a specific topic.
type HelpTopic struct {
	Topic string
}

// HelpTopic.isCliAction implements the is cli action operation for the HelpTopic receiver.
func (*HelpTopic) isCliAction() {}

// Help shows general help.
type Help struct {
	OutputFormat OutputFormat
}

// Help.isCliAction implements the is cli action operation for the Help receiver.
func (*Help) isCliAction() {}

// ChatAction represents the legacy chat command (kept for backward compatibility).
type ChatAction struct{}

// ChatAction.isCliAction implements the is cli action operation for the ChatAction receiver.
func (*ChatAction) isCliAction() {}

// ParseArgs parses command-line arguments and returns a CliAction.
// This mirrors the Rust parse_args function in main.rs.
func ParseArgs(args []string) (CliAction, error) {
	var model string
	var outputFormat OutputFormat = OutputText
	var permissionModeOverride *config.PermissionMode
	var wantsHelp bool
	var wantsVersion bool
	var allowedToolValues []string
	var compact bool
	var baseCommit string
	var reasoningEffort string
	var allowBroadCwd bool
	var baseURL string
	var themeName string
	var rest []string

	index := 0
	for index < len(args) {
		arg := args[index]

		switch {
		case arg == "--help" || arg == "-h":
			if len(rest) == 0 {
				wantsHelp = true
			} else if len(rest) > 0 && rest[0] == "acpx" {
				rest = append(rest, arg)
			} else if len(rest) > 0 && isLocalHelpSubcommand(rest[0]) {
				// --help following a local subcommand shows that topic's help
				return parseLocalHelpAction(rest, outputFormat)
			} else if len(rest) == 1 {
				// For status/sandbox/doctor/acp/mcp/agents/skills --help patterns
				// Add --help to rest so the len(rest)==2 check below handles it
				rest = append(rest, "--help")
			}
			index++

		case arg == "--version" || arg == "-V":
			if len(rest) > 0 && rest[0] == "acpx" {
				rest = append(rest, arg)
			} else {
				wantsVersion = true
			}
			index++

		case arg == "--model":
			if index+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --model")
			}
			model = resolveModelAliasWithConfig(args[index+1])
			index += 2

		case strings.HasPrefix(arg, "--model="):
			model = resolveModelAliasWithConfig(arg[8:])
			index++

		case arg == "--base-url":
			if index+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --base-url")
			}
			baseURL = args[index+1]
			index += 2

		case strings.HasPrefix(arg, "--base-url="):
			baseURL = arg[11:]
			index++

		case arg == "--output-format":
			if index+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --output-format")
			}
			var err error
			outputFormat, err = ParseOutputFormat(args[index+1])
			if err != nil {
				return nil, err
			}
			index += 2

		case strings.HasPrefix(arg, "--output-format="):
			var err error
			outputFormat, err = ParseOutputFormat(arg[16:])
			if err != nil {
				return nil, err
			}
			index++

		case arg == "--permission-mode":
			if index+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --permission-mode")
			}
			mode, err := config.ParsePermissionMode(args[index+1])
			if err != nil {
				return nil, err
			}
			permissionModeOverride = &mode
			index += 2

		case strings.HasPrefix(arg, "--permission-mode="):
			mode, err := config.ParsePermissionMode(arg[18:])
			if err != nil {
				return nil, err
			}
			permissionModeOverride = &mode
			index++

		case arg == "--dangerously-skip-permissions":
			mode := config.PermissionDangerFullAccess
			permissionModeOverride = &mode
			index++

		case arg == "--compact":
			compact = true
			index++

		case arg == "--base-commit":
			if index+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --base-commit")
			}
			baseCommit = args[index+1]
			index += 2

		case strings.HasPrefix(arg, "--base-commit="):
			baseCommit = arg[14:]
			index++

		case arg == "--reasoning-effort":
			if index+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --reasoning-effort")
			}
			value := args[index+1]
			if !isValidReasoningEffort(value) {
				return nil, fmt.Errorf(
					"invalid value for --reasoning-effort: '%s'; must be one of none, minimal, low, medium, high, or xhigh",
					value,
				)
			}
			reasoningEffort = value
			index += 2

		case strings.HasPrefix(arg, "--reasoning-effort="):
			value := arg[19:]
			if !isValidReasoningEffort(value) {
				return nil, fmt.Errorf(
					"invalid value for --reasoning-effort: '%s'; must be one of none, minimal, low, medium, high, or xhigh",
					value,
				)
			}
			reasoningEffort = value
			index++

		case arg == "--allow-broad-cwd":
			allowBroadCwd = true
			index++

		case arg == "--theme":
			if index+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --theme")
			}
			themeName = args[index+1]
			index += 2

		case strings.HasPrefix(arg, "--theme="):
			themeName = arg[8:]
			index++

		case arg == "-p":
			// TasteCode compat: -p "prompt" = one-shot prompt
			if index+1 >= len(args) {
				return nil, fmt.Errorf("-p requires a prompt string")
			}
			prompt := strings.Join(args[index+1:], " ")
			return &Prompt{
				Prompt:          prompt,
				Model:           resolveModelAliasWithConfig(model),
				BaseURL:         baseURL,
				OutputFormat:    outputFormat,
				AllowedTools:    allowedToolValues,
				PermissionMode:  permissionModeOverrideOrDefault(permissionModeOverride),
				Compact:         compact,
				BaseCommit:      baseCommit,
				ReasoningEffort: reasoningEffort,
				AllowBroadCwd:   allowBroadCwd,
			}, nil

		case arg == "--print":
			outputFormat = OutputText
			index++

		case arg == "--resume":
			rest = append(rest, "--resume")
			index++

		case strings.HasPrefix(arg, "--resume="):
			rest = append(rest, "--resume", arg[9:])
			index++

		case arg == "--acp" || arg == "-acp":
			rest = append(rest, "acp")
			index++

		case arg == "--acpx":
			rest = append(rest, "acpx")
			index++

		case arg == "--allowedTools" || arg == "--allowed-tools":
			if index+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --allowedTools")
			}
			allowedToolValues = append(allowedToolValues, args[index+1])
			index += 2

		case strings.HasPrefix(arg, "--allowedTools="):
			allowedToolValues = append(allowedToolValues, arg[15:])
			index++

		case strings.HasPrefix(arg, "--allowed-tools="):
			allowedToolValues = append(allowedToolValues, arg[16:])
			index++

		default:
			if strings.HasPrefix(arg, "-") {
				// Only pass through flags if we've already consumed a subcommand
				// (e.g., export --session, dump-manifests --manifests-dir)
				if len(rest) > 0 && isSubcommand(rest[0]) {
					rest = append(rest, arg)
				} else {
					return nil, fmtUnknownOption(arg)
				}
			} else {
				rest = append(rest, arg)
			}
			index++
		}
	}

	if wantsHelp {
		return &Help{OutputFormat: outputFormat}, nil
	}

	if wantsVersion {
		return &Version{OutputFormat: outputFormat}, nil
	}

	if len(rest) == 0 {
		// Default to REPL mode
		mode := permissionModeOverrideOrDefault(permissionModeOverride)
		return &Repl{
			Model:           resolveModel(model),
			AllowedTools:    allowedToolValues,
			PermissionMode:  mode,
			BaseCommit:      baseCommit,
			ReasoningEffort: reasoningEffort,
			AllowBroadCwd:   allowBroadCwd,
			Theme:           themeName,
		}, nil
	}

	// Handle --resume flag
	if rest[0] == "--resume" {
		return parseResumeArgs(rest[1:], outputFormat)
	}

	// Handle local help subcommands (status --help, sandbox --help, etc.)
	if len(rest) == 2 && isHelpFlag(rest[1]) {
		topic := rest[0]
		switch topic {
		case "status", "sandbox", "doctor", "acp", "acpx", "mcp", "agents", "skills", "plugin", "plugins", "monitor", "web", "gateway", "desktop":
			if topic == "gateway" || topic == "desktop" {
				topic = "web"
			}
			if topic == "plugins" {
				topic = "plugin"
			}
			return &HelpTopic{Topic: topic}, nil
		}
	}

	// Handle single-word command aliases
	if len(rest) == 1 {
		action := parseSingleWordCommandAlias(rest[0], model, permissionModeOverride, outputFormat)
		if action != nil {
			return action, nil
		}
	}

	mode := permissionModeOverrideOrDefault(permissionModeOverride)

	// Handle subcommands
	switch rest[0] {
	case "dump-manifests":
		return parseDumpManifestsArgs(rest[1:], outputFormat)

	case "bootstrap-plan":
		return &BootstrapPlan{OutputFormat: outputFormat}, nil

	case "agents":
		args := joinOptionalArgs(rest[1:])
		return &Agents{Args: args, OutputFormat: outputFormat}, nil

	case "mcp":
		args := joinOptionalArgs(rest[1:])
		return &Mcp{Args: args, OutputFormat: outputFormat}, nil

	case "skills":
		args := joinOptionalArgs(rest[1:])
		// Check if this is a skill invocation (starts with $) or local command
		if strings.HasPrefix(args, "$") {
			return &Prompt{
				Prompt:          args,
				Model:           resolveModelAliasWithConfig(model),
				BaseURL:         baseURL,
				OutputFormat:    outputFormat,
				AllowedTools:    allowedToolValues,
				PermissionMode:  mode,
				Compact:         compact,
				BaseCommit:      baseCommit,
				ReasoningEffort: reasoningEffort,
				AllowBroadCwd:   allowBroadCwd,
			}, nil
		}
		return &Skills{Args: args, OutputFormat: outputFormat}, nil

	case "plugin", "plugins":
		if len(rest) < 2 {
			return nil, fmt.Errorf("plugin command is required: list, validate, install, enable, disable, or uninstall")
		}
		if rest[1] == "--help" || rest[1] == "help" {
			return &HelpTopic{Topic: "plugin"}, nil
		}
		return &PluginCommand{Command: rest[1], Args: append([]string(nil), rest[2:]...), OutputFormat: outputFormat}, nil

	case "auth":
		return &Auth{Args: joinOptionalArgs(rest[1:]), OutputFormat: outputFormat}, nil

	case "doctor":
		return parseDoctorArgs(rest[1:], outputFormat)

	case "system-prompt":
		return parseSystemPromptArgs(rest[1:], outputFormat)

	case "acp":
		if len(rest) > 1 && rest[1] == "serve" {
			return &Acp{OutputFormat: outputFormat}, nil
		}
		return &Acp{OutputFormat: outputFormat}, nil

	case "acpx":
		return &Acpx{Args: append([]string(nil), rest[1:]...), OutputFormat: outputFormat}, nil

	case "init":
		return &Init{OutputFormat: outputFormat}, nil

	case "export":
		return parseExportArgs(rest[1:], outputFormat)

	case "session", "sessions":
		return &SessionPersistenceCommand{Args: append([]string(nil), rest[1:]...), OutputFormat: outputFormat}, nil

	case "monitor":
		return parseMonitorArgs(rest[1:])

	case "web", "gateway", "desktop":
		return parseWebArgs(rest[1:], model, allowedToolValues, mode, baseCommit, reasoningEffort, allowBroadCwd, themeName)

	case "prompt":
		if len(rest) < 2 {
			return nil, fmt.Errorf("prompt subcommand requires a prompt string")
		}
		prompt := strings.Join(rest[1:], " ")
		return &Prompt{
			Prompt:          prompt,
			Model:           resolveModelAliasWithConfig(model),
			BaseURL:         baseURL,
			OutputFormat:    outputFormat,
			AllowedTools:    allowedToolValues,
			PermissionMode:  mode,
			Compact:         compact,
			BaseCommit:      baseCommit,
			ReasoningEffort: reasoningEffort,
			AllowBroadCwd:   allowBroadCwd,
		}, nil

	case "chat":
		return &ChatAction{}, nil

	default:
		// Check if it's a slash command
		if strings.HasPrefix(rest[0], "/") {
			return parseDirectSlashCLIAction(
				rest, model, outputFormat, allowedToolValues, mode,
				compact, baseCommit, reasoningEffort, allowBroadCwd,
			)
		}

		// Bare prompt shorthand: treat as a one-shot prompt
		prompt := strings.Join(rest, " ")
		return &Prompt{
			Prompt:          prompt,
			Model:           resolveModelAliasWithConfig(model),
			BaseURL:         baseURL,
			OutputFormat:    outputFormat,
			AllowedTools:    allowedToolValues,
			PermissionMode:  mode,
			Compact:         compact,
			BaseCommit:      baseCommit,
			ReasoningEffort: reasoningEffort,
			AllowBroadCwd:   allowBroadCwd,
		}, nil
	}
}

// --- Helper functions ---

func isLocalHelpSubcommand(arg string) bool {
	switch arg {
	case "prompt", "version", "state", "init", "export", "session", "sessions", "commit", "pr", "issue", "agents", "skills", "plugin", "plugins", "auth", "acpx", "monitor", "web", "gateway", "desktop":
		return true
	default:
		return false
	}
}

// isSubcommand implements the is subcommand operation.
func isSubcommand(arg string) bool {
	switch arg {
	case "dump-manifests", "bootstrap-plan", "agents", "mcp", "skills", "plugin", "plugins",
		"auth", "doctor", "system-prompt", "acp", "acpx", "init", "export", "session", "sessions", "prompt", "chat", "monitor", "web", "gateway", "desktop":
		return true
	default:
		return false
	}
}

// parseLocalHelpAction implements the parse local help action operation.
func parseLocalHelpAction(rest []string, outputFormat OutputFormat) (CliAction, error) {
	if len(rest) != 1 {
		return nil, fmt.Errorf("invalid help flag usage")
	}

	topic := rest[0]
	switch topic {
	case "gateway", "desktop":
		return &HelpTopic{Topic: "web"}, nil
	case "status":
		return &HelpTopic{Topic: "status"}, nil
	case "sandbox":
		return &HelpTopic{Topic: "sandbox"}, nil
	case "doctor":
		return &HelpTopic{Topic: "doctor"}, nil
	case "acp":
		return &HelpTopic{Topic: "acp"}, nil
	case "acpx":
		return &HelpTopic{Topic: "acpx"}, nil
	case "mcp":
		return &HelpTopic{Topic: "mcp"}, nil
	case "agents":
		return &HelpTopic{Topic: "agents"}, nil
	case "skills":
		return &HelpTopic{Topic: "skills"}, nil
	case "auth":
		return &HelpTopic{Topic: "auth"}, nil
	case "monitor":
		return &HelpTopic{Topic: "monitor"}, nil
	case "web":
		return &HelpTopic{Topic: "web"}, nil
	case "session", "sessions":
		return &HelpTopic{Topic: "session"}, nil
	default:
		return nil, fmt.Errorf("unknown help topic: %s", topic)
	}
}

// isHelpFlag implements the is help flag operation.
func isHelpFlag(value string) bool {
	return value == "--help" || value == "-h"
}

// parseSingleWordCommandAlias implements the parse single word command alias operation.
func parseSingleWordCommandAlias(
	arg, model string,
	permissionModeOverride *config.PermissionMode,
	outputFormat OutputFormat,
) CliAction {
	mode := permissionModeOverrideOrDefault(permissionModeOverride)

	switch arg {
	case "help":
		return &Help{OutputFormat: outputFormat}
	case "version":
		return &Version{OutputFormat: outputFormat}
	case "status":
		return &Status{
			Model:          resolveModelAliasWithConfig(model),
			PermissionMode: mode,
			OutputFormat:   outputFormat,
		}
	case "sandbox":
		return &Sandbox{OutputFormat: outputFormat}
	case "doctor":
		return &Doctor{OutputFormat: outputFormat}
	case "state":
		return &State{OutputFormat: outputFormat}
	default:
		return nil
	}
}

// parseDoctorArgs implements the parse doctor args operation.
func parseDoctorArgs(args []string, outputFormat OutputFormat) (CliAction, error) {
	var sessionID string
	var agentMode string
	var fixMode string
	var reportMode string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--session":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --session")
			}
			if sessionID != "" {
				return nil, fmt.Errorf("doctor accepts at most one session id")
			}
			sessionID = args[i+1]
			i++
		case strings.HasPrefix(arg, "--session="):
			if sessionID != "" {
				return nil, fmt.Errorf("doctor accepts at most one session id")
			}
			sessionID = arg[len("--session="):]
			if sessionID == "" {
				return nil, fmt.Errorf("missing value for --session")
			}
		case arg == "--agent":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --agent")
			}
			mode := strings.ToLower(strings.TrimSpace(args[i+1]))
			if mode != "allow" && mode != "auto" {
				return nil, fmt.Errorf("unsupported value for --agent: %s (expected allow or auto)", args[i+1])
			}
			agentMode = mode
			i++
		case strings.HasPrefix(arg, "--agent="):
			mode := strings.ToLower(strings.TrimSpace(arg[len("--agent="):]))
			if mode == "" {
				return nil, fmt.Errorf("missing value for --agent")
			}
			if mode != "allow" && mode != "auto" {
				return nil, fmt.Errorf("unsupported value for --agent: %s (expected allow or auto)", mode)
			}
			agentMode = mode
		case arg == "--fix":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --fix")
			}
			mode := strings.ToLower(strings.TrimSpace(args[i+1]))
			if mode != "allow" && mode != "auto" {
				return nil, fmt.Errorf("unsupported value for --fix: %s (expected allow or auto)", args[i+1])
			}
			fixMode = mode
			i++
		case strings.HasPrefix(arg, "--fix="):
			mode := strings.ToLower(strings.TrimSpace(arg[len("--fix="):]))
			if mode == "" {
				return nil, fmt.Errorf("missing value for --fix")
			}
			if mode != "allow" && mode != "auto" {
				return nil, fmt.Errorf("unsupported value for --fix: %s (expected allow or auto)", mode)
			}
			fixMode = mode
		case arg == "--report":
			reportMode = "all"
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				mode := strings.ToLower(strings.TrimSpace(args[i+1]))
				if mode != "all" {
					return nil, fmt.Errorf("unsupported value for --report: %s (expected all)", args[i+1])
				}
				i++
			}
		case strings.HasPrefix(arg, "--report="):
			mode := strings.ToLower(strings.TrimSpace(arg[len("--report="):]))
			if mode == "" {
				return nil, fmt.Errorf("missing value for --report")
			}
			if mode != "all" {
				return nil, fmt.Errorf("unsupported value for --report: %s (expected all)", mode)
			}
			reportMode = mode
		case arg == "--json":
			outputFormat = OutputJSON
		default:
			if strings.HasPrefix(arg, "-") {
				return nil, fmtUnknownOption(arg)
			}
			switch strings.ToLower(strings.TrimSpace(arg)) {
			case "auto":
				if agentMode == "" {
					agentMode = "auto"
				}
				continue
			case "report":
				reportMode = "all"
				continue
			case "check", "current", "latest":
				continue
			}
			if sessionID != "" {
				return nil, fmt.Errorf("doctor accepts at most one session id")
			}
			sessionID = arg
		}
	}
	if reportMode == "all" && (sessionID != "" || agentMode != "" || fixMode != "") {
		return nil, fmt.Errorf("doctor --report all cannot be combined with a session id, --agent, or --fix")
	}
	return &Doctor{SessionID: sessionID, AgentMode: agentMode, FixMode: fixMode, ReportMode: reportMode, OutputFormat: outputFormat}, nil
}

// parseMonitorArgs implements the parse monitor args operation.
func parseMonitorArgs(args []string) (CliAction, error) {
	monitor := &Monitor{Host: "127.0.0.1", Port: 8775, RetentionDays: 30}
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--host":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --host")
			}
			monitor.Host = args[i+1]
			i++
		case strings.HasPrefix(arg, "--host="):
			monitor.Host = strings.TrimPrefix(arg, "--host=")
		case arg == "--port":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --port")
			}
			port, err := parseWebPort(args[i+1])
			if err != nil {
				return nil, err
			}
			monitor.Port = port
			i++
		case strings.HasPrefix(arg, "--port="):
			port, err := parseWebPort(strings.TrimPrefix(arg, "--port="))
			if err != nil {
				return nil, err
			}
			monitor.Port = port
		case arg == "--token":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --token")
			}
			monitor.Token = args[i+1]
			i++
		case strings.HasPrefix(arg, "--token="):
			monitor.Token = strings.TrimPrefix(arg, "--token=")
		case arg == "--retention-days":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --retention-days")
			}
			days, err := strconv.Atoi(args[i+1])
			if err != nil || days <= 0 {
				return nil, fmt.Errorf("invalid value for --retention-days: %s", args[i+1])
			}
			monitor.RetentionDays = days
			i++
		case strings.HasPrefix(arg, "--retention-days="):
			value := strings.TrimPrefix(arg, "--retention-days=")
			days, err := strconv.Atoi(value)
			if err != nil || days <= 0 {
				return nil, fmt.Errorf("invalid value for --retention-days: %s", value)
			}
			monitor.RetentionDays = days
		case arg == "--store":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --store")
			}
			monitor.StorePath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--store="):
			monitor.StorePath = strings.TrimPrefix(arg, "--store=")
		case arg == "--pprof":
			monitor.Pprof = true
		default:
			return nil, fmt.Errorf("unknown monitor option: %s", arg)
		}
	}
	if strings.TrimSpace(monitor.Token) == "" {
		return nil, fmt.Errorf("--token is required for monitor")
	}
	if strings.TrimSpace(monitor.Host) == "" {
		return nil, fmt.Errorf("--host cannot be empty")
	}
	return monitor, nil
}

// parseWebArgs implements the parse web args operation.
func parseWebArgs(args []string, model string, allowedTools []string, mode config.PermissionMode, baseCommit, reasoningEffort string, allowBroadCwd bool, theme string) (CliAction, error) {
	host := "0.0.0.0"
	port := config.DefaultWebUIPort
	open := false
	publicURL := ""
	cloudflareTunnel := false
	autoTunnel := true
	noTunnel := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--host":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --host")
			}
			host = args[i+1]
			i++
		case strings.HasPrefix(arg, "--host="):
			host = arg[7:]
		case arg == "--port":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --port")
			}
			parsed, err := parseWebPort(args[i+1])
			if err != nil {
				return nil, err
			}
			port = parsed
			i++
		case strings.HasPrefix(arg, "--port="):
			parsed, err := parseWebPort(arg[7:])
			if err != nil {
				return nil, err
			}
			port = parsed
		case arg == "--open":
			open = true
		case arg == "--no-open":
			open = false
		case arg == "--public-url":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --public-url")
			}
			publicURL = args[i+1]
			i++
		case strings.HasPrefix(arg, "--public-url="):
			publicURL = arg[len("--public-url="):]
		case arg == "--cloudflare-tunnel" || arg == "--tunnel":
			cloudflareTunnel = true
			autoTunnel = false
			noTunnel = false
		case arg == "--auto-tunnel":
			cloudflareTunnel = false
			autoTunnel = true
			noTunnel = false
		case arg == "--no-tunnel" || arg == "--local-only":
			cloudflareTunnel = false
			autoTunnel = false
			noTunnel = true
		default:
			return nil, fmt.Errorf("unknown web option: %s", arg)
		}
	}
	if strings.TrimSpace(host) == "" {
		return nil, fmt.Errorf("--host cannot be empty")
	}
	return &Web{
		Model:            resolveModel(model),
		AllowedTools:     allowedTools,
		PermissionMode:   mode,
		BaseCommit:       baseCommit,
		ReasoningEffort:  reasoningEffort,
		AllowBroadCwd:    allowBroadCwd,
		Theme:            theme,
		Host:             host,
		Port:             port,
		Open:             open,
		PublicURL:        publicURL,
		CloudflareTunnel: cloudflareTunnel,
		AutoTunnel:       autoTunnel,
		NoTunnel:         noTunnel,
	}, nil
}

// parseWebPort implements the parse web port operation.
func parseWebPort(value string) (int, error) {
	port, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid value for --port: %s", value)
	}
	if port < 0 || port > 65535 {
		return 0, fmt.Errorf("invalid value for --port: %d (expected 0-65535)", port)
	}
	return port, nil
}

// parseResumeArgs implements the parse resume args operation.
func parseResumeArgs(args []string, outputFormat OutputFormat) (CliAction, error) {
	sessionPath := "latest"
	var commands []string

	if len(args) > 0 && !strings.HasPrefix(args[0], "/") {
		sessionPath = args[0]
		args = args[1:]
	}

	// Parse slash commands from remaining args
	currentCommand := ""
	for _, token := range args {
		if strings.HasPrefix(token, "/") {
			if currentCommand != "" {
				commands = append(commands, currentCommand)
			}
			currentCommand = token
			continue
		}

		if currentCommand == "" {
			return nil, fmt.Errorf("--resume trailing arguments must be slash commands")
		}

		currentCommand += " " + token
	}

	if currentCommand != "" {
		commands = append(commands, currentCommand)
	}

	return &ResumeSession{
		SessionPath:  sessionPath,
		Commands:     commands,
		OutputFormat: outputFormat,
	}, nil
}

// parseDumpManifestsArgs implements the parse dump manifests args operation.
func parseDumpManifestsArgs(args []string, outputFormat OutputFormat) (CliAction, error) {
	var manifestsDir string

	for i := 0; i < len(args); i++ {
		if args[i] == "--manifests-dir" {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--manifests-dir requires a path")
			}
			manifestsDir = args[i+1]
			i++
		} else if strings.HasPrefix(args[i], "--manifests-dir=") {
			manifestsDir = args[i][16:]
			if manifestsDir == "" {
				return nil, fmt.Errorf("--manifests-dir requires a path")
			}
		} else {
			return nil, fmt.Errorf("unknown dump-manifests option: %s", args[i])
		}
	}

	return &DumpManifests{
		OutputFormat: outputFormat,
		ManifestsDir: manifestsDir,
	}, nil
}

// parseSystemPromptArgs implements the parse system prompt args operation.
func parseSystemPromptArgs(args []string, outputFormat OutputFormat) (CliAction, error) {
	cwd, _ := os.Getwd()
	date := "unknown"

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--cwd":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --cwd")
			}
			cwd = args[i+1]
			i++
		case "--date":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --date")
			}
			date = args[i+1]
			i++
		default:
			return nil, fmt.Errorf("unknown system-prompt option: %s", args[i])
		}
	}

	return &PrintSystemPrompt{
		Cwd:          cwd,
		Date:         date,
		OutputFormat: outputFormat,
	}, nil
}

// parseExportArgs implements the parse export args operation.
func parseExportArgs(args []string, outputFormat OutputFormat) (CliAction, error) {
	sessionReference := "latest"
	var outputPath string

	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--session":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --session")
			}
			sessionReference = args[i+1]
			i++

		case strings.HasPrefix(args[i], "--session="):
			sessionReference = args[i][10:]

		case args[i] == "--output" || args[i] == "-o":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for %s", args[i])
			}
			outputPath = args[i+1]
			i++

		case strings.HasPrefix(args[i], "--output="):
			outputPath = args[i][9:]

		default:
			if strings.HasPrefix(args[i], "-") {
				return nil, fmt.Errorf("unknown export option: %s", args[i])
			}
			if outputPath == "" {
				outputPath = args[i]
			} else {
				return nil, fmt.Errorf("unexpected export argument: %s", args[i])
			}
		}
	}

	return &Export{
		SessionReference: sessionReference,
		OutputPath:       outputPath,
		OutputFormat:     outputFormat,
	}, nil
}

// parseDirectSlashCLIAction implements the parse direct slash cli action operation.
func parseDirectSlashCLIAction(
	rest []string, model string, outputFormat OutputFormat,
	allowedTools []string, mode config.PermissionMode,
	compact bool, baseCommit, reasoningEffort string, allowBroadCwd bool,
) (CliAction, error) {
	raw := strings.Join(rest, " ")

	switch raw {
	case "/help":
		return &Help{OutputFormat: outputFormat}, nil
	case "/agents":
		return &Agents{Args: "", OutputFormat: outputFormat}, nil
	case "/mcp":
		return &Mcp{Args: "", OutputFormat: outputFormat}, nil
	case "/skills":
		return &Skills{Args: "", OutputFormat: outputFormat}, nil
	default:
		if strings.HasPrefix(raw, "/agents ") {
			return &Agents{Args: raw[8:], OutputFormat: outputFormat}, nil
		}
		if strings.HasPrefix(raw, "/mcp ") {
			return &Mcp{Args: raw[5:], OutputFormat: outputFormat}, nil
		}
		if strings.HasPrefix(raw, "/skills ") {
			args := raw[8:]
			if strings.HasPrefix(args, "$") {
				return &Prompt{
					Prompt:          args,
					Model:           resolveModelAliasWithConfig(model),
					OutputFormat:    outputFormat,
					AllowedTools:    allowedTools,
					PermissionMode:  mode,
					Compact:         compact,
					BaseCommit:      baseCommit,
					ReasoningEffort: reasoningEffort,
					AllowBroadCwd:   allowBroadCwd,
				}, nil
			}
			return &Skills{Args: args, OutputFormat: outputFormat}, nil
		}

		// For other slash commands that are interactive-only, return an error
		cmdName := strings.TrimPrefix(rest[0], "/")
		spaceIdx := strings.Index(cmdName, " ")
		if spaceIdx > 0 {
			cmdName = cmdName[:spaceIdx]
		}

		return nil, fmt.Errorf(
			"slash command /%s is interactive-only. Start `tastecode` and run it there, or use `claw --resume SESSION.jsonl /%s` when the command is marked [resume]",
			cmdName, cmdName,
		)
	}
}

// resolveModelAliasWithConfig implements the resolve model alias with config operation.
func resolveModelAliasWithConfig(model string) string {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return getDefaultModel()
	}

	// Check for config-defined aliases first (from settings.json aliases section)
	if resolved := getConfigAlias(trimmed); resolved != "" {
		return resolveModel(resolved)
	}

	return resolveModel(trimmed)
}

// resolveModel implements the resolve model operation.
func resolveModel(model string) string {
	switch strings.ToLower(model) {
	case "opus":
		return "claude-opus-4-6"
	case "sonnet":
		return "claude-sonnet-4-6"
	case "haiku":
		return "claude-haiku-4-5-20251213"
	default:
		return model
	}
}

// getDefaultModel implements the get default model operation.
func getDefaultModel() string {
	return "claude-opus-4-6"
}

// getConfigAlias checks for user-defined model aliases in the config.
// This would read from .tastecode/settings.json aliases section.
func getConfigAlias(alias string) string {
	// In a full implementation, this would load and parse the config
	// For now, return empty to fall back to built-in aliases
	// Note: We skip config file loading to avoid blocking filesystem
	// operations (os.Stat) in sandboxed test environments.
	_ = alias // unused — config loading is disabled
	return ""
}

// isValidReasoningEffort implements the is valid reasoning effort operation.
func isValidReasoningEffort(value string) bool {
	switch value {
	case "none", "minimal", "low", "medium", "high", "xhigh":
		return true
	default:
		return false
	}
}

// permissionModeOverrideOrDefault implements the permission mode override or default operation.
func permissionModeOverrideOrDefault(override *config.PermissionMode) config.PermissionMode {
	if override != nil {
		return *override
	}

	// Check environment variable first
	if envMode := os.Getenv("TASTECODE_PERMISSION_MODE"); envMode != "" {
		mode, err := config.ParsePermissionMode(envMode)
		if err == nil {
			return mode
		}
	}

	// Fall back to default (danger-full-access for CLI, or config-based)
	mode := config.PermissionDangerFullAccess
	return mode
}

// joinOptionalArgs implements the join optional args operation.
func joinOptionalArgs(args []string) string {
	joined := strings.Join(args, " ")
	trimmed := strings.TrimSpace(joined)
	if trimmed == "" {
		return ""
	}
	return trimmed
}

// fmtUnknownOption implements the fmt unknown option operation.
func fmtUnknownOption(option string) error {
	message := fmt.Sprintf("unknown option: %s", option)

	// Suggest closest matching option
	suggestions := []string{
		"--help", "-h", "--version", "-V", "--model",
		"--output-format", "--permission-mode", "--dangerously-skip-permissions",
		"--allowedTools", "--allowed-tools", "--resume", "--acp", "--acpx",
		"--print", "--compact", "--base-commit", "--theme", "-p",
	}

	for _, suggestion := range suggestions {
		if levenshteinDistance(strings.ToLower(option), strings.ToLower(suggestion)) <= 2 {
			message += fmt.Sprintf("\nDid you mean %s?", suggestion)
			break
		}
	}

	message += "\nRun `tastecode --help` for usage."
	return fmt.Errorf("%s", message)
}

// levenshteinDistance implements the levenshtein distance operation.
func levenshteinDistance(a, b string) int {
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}

	matrix := make([][]int, len(a)+1)
	for i := range matrix {
		matrix[i] = make([]int, len(b)+1)
		matrix[i][0] = i
	}
	for j := 0; j <= len(b); j++ {
		matrix[0][j] = j
	}

	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			matrix[i][j] = min(
				matrix[i-1][j]+1,      // deletion
				matrix[i][j-1]+1,      // insertion
				matrix[i-1][j-1]+cost, // substitution
			)
		}
	}

	return matrix[len(a)][len(b)]
}

// defaultConfigHome implements the default config home operation.
func defaultConfigHome() string {
	if home := os.Getenv("TASTECODE_CONFIG_HOME"); home != "" {
		return home
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".tastecode")
	}
	return ".tastecode"
}
