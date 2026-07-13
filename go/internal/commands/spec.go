// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// CommandSource enum (Builtin/InternalOnly/FeatureGated) and SlashCommandSpec: declarative command metadata including name, description, aliases, help text, and source classification.
package commands

import (
	"fmt"
	"strings"
)

// CommandSource indicates where a command definition originates.
type CommandSource int

const (
	CommandSourceBuiltin      CommandSource = iota
	CommandSourceInternalOnly               // hidden from help
	CommandSourceFeatureGated               // requires feature flag
)

// CommandSource.String returns the string representation used for display and logging.
func (s CommandSource) String() string {
	switch s {
	case CommandSourceBuiltin:
		return "builtin"
	case CommandSourceInternalOnly:
		return "internal_only"
	case CommandSourceFeatureGated:
		return "feature_gated"
	default:
		return "unknown"
	}
}

// CommandManifestEntry describes a single command in the registry manifest.
type CommandManifestEntry struct {
	Name   string        `json:"name"`
	Source CommandSource `json:"source"`
}

// SlashCommandSpec is the static descriptor for a slash command.
type SlashCommandSpec struct {
	Name            string
	Aliases         []string
	Summary         string
	ArgumentHint    *string // nil when no argument expected
	ResumeSupported bool
}

type SlashCommandArgumentSuggestion struct {
	Command string
	Summary string
	Hint    string
}

// SkillSlashDispatch describes how a skill-based slash command is dispatched.
type SkillSlashDispatch int

const (
	SkillDispatchLocal  SkillSlashDispatch = iota // handled in-process
	SkillDispatchInvoke                           // invokes an external skill
)

// strPtr implements the str ptr operation.
func strPtr(s string) *string { return &s }

// slashCommandSpecs returns all slash command static specs.
var slashCommandSpecs = []SlashCommandSpec{
	{Name: "help", Summary: "Show available slash commands", ResumeSupported: true},
	{Name: "status", Summary: "Show current session status", ResumeSupported: true},
	{Name: "sandbox", Summary: "Show sandbox isolation status", ResumeSupported: true},
	{Name: "compact", Summary: "Compact local session history", ArgumentHint: strPtr("[status|backups|restore <id>]"), ResumeSupported: true},
	{Name: "model", Summary: "Show or switch the active model", ArgumentHint: strPtr("[model]")},
	{Name: "models", Summary: "Inspect model routing and preview model assignment", ArgumentHint: strPtr("[status|health|route <responsibility> [task]]"), ResumeSupported: true},
	{Name: "provider", Aliases: []string{"providers"}, Summary: "List or switch the active provider", ArgumentHint: strPtr("[list|use <codex|local|openai|configured-id>] [model]")},
	{Name: "permissions", Summary: "Show or switch the active permission mode", ArgumentHint: strPtr("[read-only|workspace-write|danger-full-access]")},
	{Name: "economy", Aliases: []string{"turn-economy", "turneconomy"}, Summary: "Show or switch turn economy mode", ArgumentHint: strPtr("[off|conservative|balanced|aggressive]"), ResumeSupported: true},
	{Name: "clear", Summary: "Start a fresh local session", ArgumentHint: strPtr("[--confirm]"), ResumeSupported: true},
	{Name: "cost", Summary: "Show cumulative token usage for this session", ResumeSupported: true},
	{Name: "resume", Summary: "Load a saved session into the REPL", ArgumentHint: strPtr("<session-path>")},
	{Name: "config", Summary: "Inspect Claude config files or merged sections", ArgumentHint: strPtr("[env|hooks|model|plugins]"), ResumeSupported: true},
	{Name: "mcp", Summary: "Inspect and restart configured MCP servers", ArgumentHint: strPtr("[list|status|show <server>|tools|resources|restart <server|all>|help]"), ResumeSupported: true},
	{Name: "memory", Summary: "Inspect loaded Claude instruction memory files", ResumeSupported: true},
	{Name: "init", Summary: "Create a starter CLAUDE.md for this repo", ResumeSupported: true},
	{Name: "diff", Summary: "Show git diff for current workspace changes", ResumeSupported: true},
	{Name: "version", Summary: "Show CLI version and build information", ResumeSupported: true},
	{Name: "bughunter", Summary: "Inspect the codebase for likely bugs", ArgumentHint: strPtr("[scope]")},
	{Name: "commit", Summary: "Generate a commit message and create a git commit"},
	{Name: "pr", Summary: "Draft or create a pull request from the conversation", ArgumentHint: strPtr("[context]")},
	{Name: "issue", Summary: "Draft or create a GitHub issue from the conversation", ArgumentHint: strPtr("[context]")},
	{Name: "ultraplan", Summary: "Run a deep planning prompt with multi-step reasoning", ArgumentHint: strPtr("[task]")},
	{Name: "teleport", Summary: "Jump to a file or symbol by searching the workspace", ArgumentHint: strPtr("<symbol-or-path>")},
	{Name: "debug-tool-call", Summary: "Replay the last tool call with debug details"},
	{Name: "export", Summary: "Export the current conversation to markdown, text, or JSON", ArgumentHint: strPtr("[--format markdown|text|json] [file|-]"), ResumeSupported: true},
	{Name: "session", Summary: "List, switch, fork, or delete managed local sessions", ArgumentHint: strPtr("[list|switch <session-id>|fork [branch-name]|delete <session-id> [--force]]")},
	{Name: "plugin", Aliases: []string{"plugins", "marketplace"}, Summary: "Manage TasteCode plugins", ArgumentHint: strPtr("[list|status|tools|run <tool> [json|action args]|install <path>|enable <name>|disable <name>|uninstall <id>|update <id>]")},
	{Name: "gsd", Summary: "Interact with the bundled GSD workflow plugin", ArgumentHint: strPtr("<action> [args]"), ResumeSupported: true},
	{Name: "AutoByTaste", Aliases: []string{"AutoByTaste"}, Summary: "Use bundled AutoByTaste software-development skills", ArgumentHint: strPtr("<guide|list|search|load|run> [skill] [args]"), ResumeSupported: true},
	{Name: "video", Summary: "Plan or build short-form video workflows", ArgumentHint: strPtr("<new|ugc|clip|reframe|demo|youtube|storyboard|render-plan|status> [args]"), ResumeSupported: true},
	{Name: "voice", Summary: "Plan or execute speech, TTS, dubbing, and audio workflows", ArgumentHint: strPtr("<plan|build|status|tts|stt|translate|dub|isolate|youtube> [args]"), ResumeSupported: true},
	{Name: "agents", Summary: "List configured agents", ArgumentHint: strPtr("[list|help]"), ResumeSupported: true},
	{Name: "autonomous", Aliases: []string{"auto"}, Summary: "Start or inspect autonomous multi-agent cowork mode", ArgumentHint: strPtr("[start <task>|status <team-id>]"), ResumeSupported: true},
	{Name: "automation", Aliases: []string{"automate"}, Summary: "Run the next planned roadmap phase", ArgumentHint: strPtr("[status|continue]"), ResumeSupported: true},
	{Name: "skills", Aliases: []string{"skill"}, Summary: "List, install, or invoke available skills", ArgumentHint: strPtr("[list|install <path>|help|<skill> [args]]"), ResumeSupported: true},
	{Name: "doctor", Summary: "Diagnose setup issues and environment health", ResumeSupported: true},
	{Name: "thinking", Summary: "Toggle showing full extended-thinking text after each thought block", ResumeSupported: true},
	{Name: "expand", Summary: "Toggle or set full-width tool output (bash/read/grep) instead of a 5-line preview", ArgumentHint: strPtr("[on|off]"), ResumeSupported: true},
	{Name: "plan", Summary: "Toggle or inspect planning mode", ArgumentHint: strPtr("[on|off]"), ResumeSupported: true},
	{Name: "review", Summary: "Run a code review on current changes", ArgumentHint: strPtr("[scope]")},
	{Name: "tasks", Summary: "List and manage background tasks", ArgumentHint: strPtr("[list|get <id>|stop <id>]"), ResumeSupported: true},
	{Name: "theme", Summary: "Switch the terminal color theme", ArgumentHint: strPtr("[theme-name]"), ResumeSupported: true},
	{Name: "vim", Summary: "Toggle vim keybinding mode", ResumeSupported: true},
	{Name: "voice", Summary: "Toggle voice input mode", ArgumentHint: strPtr("[on|off]")},
	{Name: "upgrade", Summary: "Check for and install CLI updates"},
	{Name: "usage", Summary: "Show detailed API usage statistics", ResumeSupported: true},
	{Name: "stats", Summary: "Show workspace and session statistics", ResumeSupported: true},
	{Name: "rename", Summary: "Rename the current session", ArgumentHint: strPtr("<name>")},
	{Name: "copy", Summary: "Copy conversation or output to clipboard", ArgumentHint: strPtr("[last|all]"), ResumeSupported: true},
	{Name: "share", Summary: "Share the current conversation"},
	{Name: "feedback", Summary: "Submit feedback about the current session"},
	{Name: "hooks", Summary: "List and manage lifecycle hooks", ArgumentHint: strPtr("[list|run <hook>]"), ResumeSupported: true},
	{Name: "files", Summary: "List files in the current context window", ResumeSupported: true},
	{Name: "context", Summary: "Inspect or manage the conversation context", ArgumentHint: strPtr("[show|clear]"), ResumeSupported: true},
	{Name: "color", Summary: "Configure terminal color settings", ArgumentHint: strPtr("[scheme]"), ResumeSupported: true},
	{Name: "effort", Summary: "Set the effort level for responses", ArgumentHint: strPtr("[low|medium|high]"), ResumeSupported: true},
	{Name: "fast", Summary: "Toggle fast/concise response mode", ResumeSupported: true},
	{Name: "exit", Summary: "Exit the REPL session"},
	{Name: "branch", Summary: "Create or switch git branches", ArgumentHint: strPtr("[name]")},
	{Name: "rewind", Summary: "Rewind the conversation to a previous state", ArgumentHint: strPtr("<message-index>|--steps <count>|last-turn")},
	{Name: "summary", Summary: "Generate a summary of the conversation", ResumeSupported: true},
	{Name: "desktop", Summary: "Open or manage the desktop app integration"},
	{Name: "ide", Summary: "Open or configure IDE integration", ArgumentHint: strPtr("[vscode|cursor]")},
	{Name: "tag", Summary: "Tag the current conversation point", ArgumentHint: strPtr("[label]"), ResumeSupported: true},
	{Name: "brief", Summary: "Toggle brief output mode", ResumeSupported: true},
	{Name: "advisor", Summary: "Toggle advisor mode for guidance-only responses", ResumeSupported: true},
	{Name: "stickers", Summary: "Browse and manage sticker packs", ResumeSupported: true},
	{Name: "insights", Summary: "Show AI-generated insights about the session", ResumeSupported: true},
	{Name: "thinkback", Summary: "Replay the thinking process of the last response", ResumeSupported: true},
	{Name: "release-notes", Summary: "Generate release notes from recent changes"},
	{Name: "security-review", Summary: "Run a security review on the codebase", ArgumentHint: strPtr("[scope]")},
	{Name: "keybindings", Summary: "Show or configure keyboard shortcuts", ResumeSupported: true},
	{Name: "privacy-settings", Summary: "View or modify privacy settings", ResumeSupported: true},
	{Name: "output-style", Summary: "Switch output formatting style", ArgumentHint: strPtr("[style]"), ResumeSupported: true},
	{Name: "add-dir", Summary: "Add an additional directory to the context", ArgumentHint: strPtr("<path>")},
	{Name: "allowed-tools", Summary: "Show or modify the allowed tools list", ArgumentHint: strPtr("[add|remove|list] [tool]"), ResumeSupported: true},
	{Name: "api-key", Summary: "Show or set the Anthropic API key", ArgumentHint: strPtr("[key]")},
	{Name: "approve", Aliases: []string{"yes", "y"}, Summary: "Approve a pending tool execution"},
	{Name: "deny", Aliases: []string{"no", "n"}, Summary: "Deny a pending tool execution"},
	{Name: "undo", Summary: "Remove the last assistant response from session history"},
	{Name: "stop", Summary: "Stop the current generation"},
	{Name: "retry", Summary: "Prepare the last user prompt for retry"},
	{Name: "paste", Summary: "Paste clipboard content as input"},
	{Name: "screenshot", Summary: "Take a screenshot and add to conversation"},
	{Name: "image", Summary: "Add an image file to the conversation", ArgumentHint: strPtr("<path>")},
	{Name: "terminal-setup", Summary: "Configure terminal integration settings", ResumeSupported: true},
	{Name: "search", Summary: "Search files in the workspace", ArgumentHint: strPtr("<query>")},
	{Name: "listen", Summary: "Listen for voice input"},
	{Name: "speak", Summary: "Read the last response aloud"},
	{Name: "language", Summary: "Set the interface language", ArgumentHint: strPtr("[language]"), ResumeSupported: true},
	{Name: "profile", Summary: "Show or switch user profile", ArgumentHint: strPtr("[name]")},
	{Name: "max-tokens", Summary: "Show or set the max output tokens", ArgumentHint: strPtr("[count]"), ResumeSupported: true},
	{Name: "temperature", Summary: "Show or set the sampling temperature", ArgumentHint: strPtr("[value]"), ResumeSupported: true},
	{Name: "system-prompt", Summary: "Show the active system prompt", ResumeSupported: true},
	{Name: "tool-details", Summary: "Show detailed info about a specific tool", ArgumentHint: strPtr("<tool-name>"), ResumeSupported: true},
	{Name: "format", Summary: "Format the last response in a different style", ArgumentHint: strPtr("[markdown|plain|json]")},
	{Name: "pin", Summary: "Pin a message to persist across compaction", ArgumentHint: strPtr("[message-index]")},
	{Name: "unpin", Summary: "Unpin a previously pinned message", ArgumentHint: strPtr("[message-index]")},
	{Name: "bookmarks", Summary: "List or manage conversation bookmarks", ArgumentHint: strPtr("[add|remove|list]"), ResumeSupported: true},
	{Name: "workspace", Aliases: []string{"cwd"}, Summary: "Show or change the working directory", ArgumentHint: strPtr("[path]"), ResumeSupported: true},
	{Name: "history", Summary: "Show conversation history summary", ArgumentHint: strPtr("[count]"), ResumeSupported: true},
	{Name: "tokens", Summary: "Show token count for the current conversation", ResumeSupported: true},
	{Name: "cache", Summary: "Show prompt cache statistics", ResumeSupported: true},
	{Name: "providers", Summary: "List available model providers", ResumeSupported: true},
	{Name: "notifications", Summary: "Show or configure notification settings", ArgumentHint: strPtr("[on|off|status]"), ResumeSupported: true},
	{Name: "changelog", Summary: "Show recent changes to the codebase", ArgumentHint: strPtr("[count]"), ResumeSupported: true},
	{Name: "test", Summary: "Run tests for the current project", ArgumentHint: strPtr("[filter]")},
	{Name: "lint", Summary: "Run linting for the current project", ArgumentHint: strPtr("[filter]")},
	{Name: "build", Summary: "Build the current project", ArgumentHint: strPtr("[target]")},
	{Name: "run", Summary: "Run a command in the project context", ArgumentHint: strPtr("<command>")},
	{Name: "git", Summary: "Run a git command in the workspace", ArgumentHint: strPtr("<subcommand>")},
	{Name: "stash", Summary: "Stash or unstash workspace changes", ArgumentHint: strPtr("[pop|list|apply]")},
	{Name: "blame", Summary: "Show git blame for a file", ArgumentHint: strPtr("<file> [line]"), ResumeSupported: true},
	{Name: "log", Summary: "Show git log for the workspace", ArgumentHint: strPtr("[count]"), ResumeSupported: true},
	{Name: "cron", Summary: "Manage scheduled tasks", ArgumentHint: strPtr("[list|add|remove]"), ResumeSupported: true},
	{Name: "team", Summary: "Manage agent teams", ArgumentHint: strPtr("[list|create|delete]"), ResumeSupported: true},
	{Name: "benchmark", Summary: "Run performance benchmarks", ArgumentHint: strPtr("[suite]")},
	{Name: "migrate", Summary: "Run pending data migrations"},
	{Name: "reset", Summary: "Reset configuration to defaults", ArgumentHint: strPtr("[section]")},
	{Name: "telemetry", Summary: "Show or configure telemetry settings", ArgumentHint: strPtr("[on|off|status]"), ResumeSupported: true},
	{Name: "env", Summary: "Show environment variables visible to tools", ResumeSupported: true},
	{Name: "project", Summary: "Show project detection info", ResumeSupported: true},
	{Name: "templates", Summary: "List or apply prompt templates", ArgumentHint: strPtr("[list|apply <name>]")},
	{Name: "explain", Summary: "Explain a file or code snippet", ArgumentHint: strPtr("<path> [line-range]")},
	{Name: "refactor", Summary: "Suggest refactoring for a file or function", ArgumentHint: strPtr("<path> [scope]")},
	{Name: "docs", Summary: "Generate or show documentation", ArgumentHint: strPtr("[path]")},
	{Name: "fix", Summary: "Fix errors in a file or project", ArgumentHint: strPtr("[path]")},
	{Name: "perf", Summary: "Analyze performance of a function or file", ArgumentHint: strPtr("<path>")},
	{Name: "chat", Summary: "Switch to free-form chat mode"},
	{Name: "focus", Summary: "Focus context on specific files or directories", ArgumentHint: strPtr("<path> [path...]")},
	{Name: "unfocus", Summary: "Remove focus from files or directories", ArgumentHint: strPtr("[path...]")},
	{Name: "web", Summary: "Fetch and summarize a web page", ArgumentHint: strPtr("<url>")},
	{Name: "map", Summary: "Show a visual map of the codebase structure", ArgumentHint: strPtr("[depth]"), ResumeSupported: true},
	{Name: "symbols", Summary: "List symbols (functions, classes, etc.) in a file", ArgumentHint: strPtr("<path>"), ResumeSupported: true},
	{Name: "references", Summary: "Find all references to a symbol", ArgumentHint: strPtr("<symbol>")},
	{Name: "definition", Summary: "Go to the definition of a symbol", ArgumentHint: strPtr("<symbol>")},
	{Name: "hover", Summary: "Show hover information for a symbol", ArgumentHint: strPtr("<symbol>"), ResumeSupported: true},
	{Name: "lsp", Summary: "Inspect and reset configured LSP servers", ArgumentHint: strPtr("[list|diagnostics|restart]"), ResumeSupported: true},
	{Name: "diagnostics", Summary: "Show LSP diagnostics for a file", ArgumentHint: strPtr("[path]"), ResumeSupported: true},
	{Name: "autofix", Summary: "Auto-fix all fixable diagnostics", ArgumentHint: strPtr("[path]")},
	{Name: "multi", Summary: "Execute multiple slash commands in sequence", ArgumentHint: strPtr("<commands>")},
	{Name: "macro", Summary: "Record or replay command macros", ArgumentHint: strPtr("[record|stop|play <name>]")},
	{Name: "alias", Summary: "Create a command alias", ArgumentHint: strPtr("<name> <command>"), ResumeSupported: true},
	{Name: "parallel", Summary: "Run commands in parallel subagents", ArgumentHint: strPtr("<count> <prompt>")},
	{Name: "agent", Summary: "Manage sub-agents and spawned sessions", ArgumentHint: strPtr("[list|spawn|kill]"), ResumeSupported: true},
	{Name: "subagent", Summary: "Control active subagent execution", ArgumentHint: strPtr("[list|steer <target> <msg>|kill <id>]"), ResumeSupported: true},
	{Name: "reasoning", Summary: "Toggle extended reasoning mode", ArgumentHint: strPtr("[on|off|stream]"), ResumeSupported: true},
	{Name: "budget", Summary: "Show or set token budget limits", ArgumentHint: strPtr("[show|set <limit>]"), ResumeSupported: true},
	{Name: "rate-limit", Summary: "Configure API rate limiting", ArgumentHint: strPtr("[status|set <rpm>]"), ResumeSupported: true},
	{Name: "metrics", Summary: "Show performance and usage metrics", ResumeSupported: true},
}

// SlashCommandSpecs returns all slash command static specs.
func SlashCommandSpecs() []SlashCommandSpec {
	return slashCommandSpecs
}

// FindSlashCommandSpec finds a spec by name or alias (case-insensitive).
func FindSlashCommandSpec(name string) *SlashCommandSpec {
	lower := strings.ToLower(name)
	for i := range slashCommandSpecs {
		spec := &slashCommandSpecs[i]
		if strings.ToLower(spec.Name) == lower {
			return spec
		}
		for _, alias := range spec.Aliases {
			if strings.ToLower(alias) == lower {
				return spec
			}
		}
	}
	return nil
}

// ResumeSupportedSlashCommands returns specs that support --resume.
func ResumeSupportedSlashCommands() []*SlashCommandSpec {
	var result []*SlashCommandSpec
	for i := range slashCommandSpecs {
		if slashCommandSpecs[i].ResumeSupported {
			result = append(result, &slashCommandSpecs[i])
		}
	}
	return result
}

// CommandRootName extracts the root command name from an input string
// (strips leading / and trailing arguments).
func CommandRootName(command string) string {
	cmd := strings.TrimSpace(command)
	cmd = strings.TrimPrefix(cmd, "/")
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

// SlashCommandUsage returns the usage summary for a spec.
func SlashCommandUsage(spec *SlashCommandSpec) string {
	if spec.ArgumentHint != nil {
		return fmt.Sprintf("/%s %s", spec.Name, *spec.ArgumentHint)
	}
	return "/" + spec.Name
}

// slashCommandCategory classifies a command name into a help category.
func slashCommandCategory(name string) string {
	switch name {
	case "help", "status", "cost", "resume", "session", "version", "usage", "stats",
		"rename", "clear", "compact", "history", "tokens", "cache", "exit", "summary",
		"tag", "thinkback", "copy", "share", "feedback", "rewind", "pin", "unpin",
		"bookmarks", "context", "files", "focus", "unfocus", "retry", "stop", "undo":
		return "Session"
	case "model", "models", "permissions", "economy", "turn-economy", "turneconomy", "config", "memory", "theme", "vim", "voice", "color",
		"effort", "fast", "brief", "output-style", "keybindings", "privacy-settings",
		"stickers", "language", "profile", "max-tokens", "temperature", "system-prompt",
		"api-key", "terminal-setup", "notifications", "telemetry", "providers", "env",
		"project", "reasoning", "budget", "rate-limit", "workspace", "reset", "ide",
		"desktop", "upgrade":
		return "Config"
	case "debug-tool-call", "doctor", "sandbox", "diagnostics", "tool-details", "changelog",
		"metrics", "hooks":
		return "Debug"
	default:
		return "Tools"
	}
}

// slashCommandDetailLines produces multi-line detail for a command spec.
func slashCommandDetailLines(spec *SlashCommandSpec) []string {
	lines := []string{fmt.Sprintf("/%s", spec.Name)}
	lines = append(lines, fmt.Sprintf("  Summary          %s", spec.Summary))
	lines = append(lines, fmt.Sprintf("  Usage            %s", SlashCommandUsage(spec)))
	lines = append(lines, fmt.Sprintf("  Category         %s", slashCommandCategory(spec.Name)))
	if len(spec.Aliases) > 0 {
		aliases := make([]string, len(spec.Aliases))
		for i, a := range spec.Aliases {
			aliases[i] = "/" + a
		}
		lines = append(lines, fmt.Sprintf("  Aliases          %s", strings.Join(aliases, ", ")))
	}
	if spec.ResumeSupported {
		lines = append(lines, "  Resume           Supported with --resume SESSION.jsonl")
	}
	return lines
}

// RenderSlashCommandHelpDetail renders full detail for a single command.
// Returns empty string if not found.
func RenderSlashCommandHelpDetail(name string) string {
	spec := FindSlashCommandSpec(name)
	if spec == nil {
		return ""
	}
	return strings.Join(slashCommandDetailLines(spec), "\n")
}

// formatSlashCommandHelpLine formats a single command for the help listing.
func formatSlashCommandHelpLine(spec *SlashCommandSpec) string {
	name := SlashCommandUsage(spec)
	aliasSuffix := ""
	if len(spec.Aliases) > 0 {
		parts := make([]string, len(spec.Aliases))
		for i, a := range spec.Aliases {
			parts[i] = "/" + a
		}
		aliasSuffix = fmt.Sprintf(" (aliases: %s)", strings.Join(parts, ", "))
	}
	resumeMark := ""
	if spec.ResumeSupported {
		resumeMark = " [resume]"
	}
	return fmt.Sprintf("  %-66s %s%s%s", name, spec.Summary, aliasSuffix, resumeMark)
}

// RenderSlashCommandHelpFiltered renders the help text excluding specified command names.
func RenderSlashCommandHelpFiltered(exclude []string) string {
	excludeSet := make(map[string]struct{}, len(exclude))
	for _, e := range exclude {
		excludeSet[e] = struct{}{}
	}

	lines := []string{
		"Slash commands",
		"  Start here        /status, /diff, /agents, /skills, /commit",
		"  [resume]          also works with --resume SESSION.jsonl",
		"",
	}

	categories := []string{"Session", "Tools", "Config", "Debug"}
	for _, category := range categories {
		lines = append(lines, category)
		for i := range slashCommandSpecs {
			spec := &slashCommandSpecs[i]
			if slashCommandCategory(spec.Name) != category {
				continue
			}
			if _, skip := excludeSet[spec.Name]; skip {
				continue
			}
			lines = append(lines, formatSlashCommandHelpLine(spec))
		}
		lines = append(lines, "")
	}

	// Trim trailing blank lines
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// RenderSlashCommandHelp renders the full help text for all commands.
func RenderSlashCommandHelp() string {
	lines := []string{
		"Slash commands",
		"  Start here        /status, /diff, /agents, /skills, /commit",
		"  [resume]          also works with --resume SESSION.jsonl",
		"",
	}

	categories := []string{"Session", "Tools", "Config", "Debug"}
	for _, category := range categories {
		lines = append(lines, category)
		for i := range slashCommandSpecs {
			spec := &slashCommandSpecs[i]
			if slashCommandCategory(spec.Name) == category {
				lines = append(lines, formatSlashCommandHelpLine(spec))
			}
		}
		lines = append(lines, "")
	}

	lines = append(lines,
		"Keyboard shortcuts",
		"  Up/Down              Navigate prompt history",
		"  Tab                  Complete commands, modes, and recent sessions",
		"  Ctrl-C               Clear input (or exit on empty prompt)",
	)

	// Trim trailing blank lines
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

var defaultSlashCommandGuide = []string{"help", "status", "gsd", "video", "economy", "AutoByTaste", "voice", "provider", "models"}

// DefaultSlashCommandSuggestions returns the curated command guide shown for an
// empty slash prompt in the TUI.
func DefaultSlashCommandSuggestions(limit int) []string {
	if limit <= 0 {
		return nil
	}
	seen := make(map[string]bool)
	result := make([]string, 0, limit)
	add := func(name string) {
		if len(result) >= limit || seen[name] || FindSlashCommandSpec(name) == nil {
			return
		}
		seen[name] = true
		result = append(result, "/"+name)
	}
	for _, name := range defaultSlashCommandGuide {
		add(name)
	}
	for _, spec := range slashCommandSpecs {
		add(spec.Name)
	}
	return result
}

// LevenshteinDistance computes the Levenshtein edit distance between two strings.
func LevenshteinDistance(left, right string) int {
	if left == right {
		return 0
	}
	leftRunes := []rune(left)
	rightRunes := []rune(right)
	if len(leftRunes) == 0 {
		return len(rightRunes)
	}
	if len(rightRunes) == 0 {
		return len(leftRunes)
	}

	prev := make([]int, len(rightRunes)+1)
	curr := make([]int, len(rightRunes)+1)
	for i := range prev {
		prev[i] = i
	}

	for li, lc := range leftRunes {
		curr[0] = li + 1
		for ri, rc := range rightRunes {
			subCost := 1
			if lc == rc {
				subCost = 0
			}
			curr[ri+1] = min3(curr[ri]+1, prev[ri+1]+1, prev[ri]+subCost)
		}
		prev, curr = curr, prev
	}
	return prev[len(rightRunes)]
}

// min3 implements the min 3 operation.
func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

// SuggestSlashCommands returns up to limit fuzzy-matched command suggestions for input.
func SuggestSlashCommands(input string, limit int) []string {
	query := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(input), "/")))
	if query == "" || limit <= 0 {
		return nil
	}

	type candidate struct {
		prefixRank int
		distance   int
		nameLen    int
		name       string
	}

	var suggestions []candidate
	for _, spec := range slashCommandSpecs {
		names := append([]string{spec.Name}, spec.Aliases...)
		var best *candidate
		for _, n := range names {
			lower := strings.ToLower(n)
			prefixRank := 2
			if strings.HasPrefix(lower, query) || strings.HasPrefix(query, lower) {
				prefixRank = 0
			} else if strings.Contains(lower, query) || strings.Contains(query, lower) {
				prefixRank = 1
			}
			dist := LevenshteinDistance(lower, query)
			if prefixRank <= 1 || dist <= 2 {
				if best == nil || prefixRank < best.prefixRank || (prefixRank == best.prefixRank && dist < best.distance) {
					c := candidate{prefixRank: prefixRank, distance: dist, nameLen: len(spec.Name), name: spec.Name}
					best = &c
				}
			}
		}
		if best != nil {
			suggestions = append(suggestions, *best)
		}
	}

	// Sort by (prefixRank, distance, nameLen)
	for i := 1; i < len(suggestions); i++ {
		key := suggestions[i]
		j := i - 1
		for j >= 0 && compareCandidates(suggestions[j], key) > 0 {
			suggestions[j+1] = suggestions[j]
			j--
		}
		suggestions[j+1] = key
	}

	result := make([]string, 0, limit)
	for _, s := range suggestions {
		if len(result) >= limit {
			break
		}
		result = append(result, "/"+s.name)
	}
	return result
}

// SuggestSlashCommandArguments implements the suggest slash command arguments operation.
func SuggestSlashCommandArguments(input string, limit int) []SlashCommandArgumentSuggestion {
	if limit <= 0 {
		return nil
	}
	trimmed := strings.TrimPrefix(strings.TrimLeft(input, " \t"), "/")
	parts := strings.SplitN(trimmed, " ", 2)
	if len(parts) < 2 {
		return nil
	}
	command := strings.ToLower(strings.TrimSpace(parts[0]))
	remainder := strings.TrimLeft(parts[1], " \t")
	switch command {
	case "gsd":
		return suggestGSDArguments(remainder, limit)
	case "AutoByTaste", "autobytaste":
		return suggestAutoByTasteArguments(remainder, limit)
	case "video":
		return suggestVideoArguments(remainder, limit)
	case "voice":
		return suggestVoiceArguments(remainder, limit)
	case "models":
		return suggestModelsArguments(remainder, limit)
	case "provider", "providers":
		return suggestProviderArguments(remainder, limit)
	case "economy", "turn-economy", "turneconomy":
		return suggestEconomyArguments(remainder, limit)
	default:
		return nil
	}
}

// suggestEconomyArguments implements argument suggestions for /economy mode selection.
func suggestEconomyArguments(remainder string, limit int) []SlashCommandArgumentSuggestion {
	items := []SlashCommandArgumentSuggestion{
		{Command: "/economy off", Summary: "Disable turn-economy guidance and nudges"},
		{Command: "/economy conservative", Summary: "Prefer quality while lightly reducing extra model turns"},
		{Command: "/economy balanced", Summary: "Batch safe evidence and nudge after useful read rounds"},
		{Command: "/economy aggressive", Summary: "Strongly minimize extra read/model turns when evidence is sufficient"},
		{Command: "/economy status", Summary: "Show the active turn economy mode"},
	}
	query := strings.ToLower(strings.TrimSpace(remainder))
	if strings.Contains(query, " ") {
		return nil
	}
	result := make([]SlashCommandArgumentSuggestion, 0, min(limit, len(items)))
	for _, item := range items {
		name := strings.TrimPrefix(item.Command, "/economy ")
		if query == "" || strings.HasPrefix(name, query) || strings.Contains(name, query) {
			result = append(result, item)
			if len(result) >= limit {
				break
			}
		}
	}
	return result
}

// suggestAutoByTasteArguments implements the suggest AutoByTaste arguments operation.
func suggestAutoByTasteArguments(remainder string, limit int) []SlashCommandArgumentSuggestion {
	items := []SlashCommandArgumentSuggestion{
		{Command: "/AutoByTaste guide", Summary: "Show the full AutoByTaste software-development flow"},
		{Command: "/AutoByTaste run", Hint: "using-AutoByTaste", Summary: "Bootstrap AutoByTaste skill-selection rules"},
		{Command: "/AutoByTaste run", Hint: "brainstorming \"<idea>\"", Summary: "Refine a rough feature idea into an approved design"},
		{Command: "/AutoByTaste run", Hint: "writing-plans <spec>", Summary: "Create an implementation plan from a spec or requirements"},
		{Command: "/AutoByTaste run", Hint: "test-driven-development \"<task>\"", Summary: "Use red-green-refactor for a feature or bugfix"},
		{Command: "/AutoByTaste run", Hint: "systematic-debugging \"<issue>\"", Summary: "Investigate an issue through root-cause debugging"},
		{Command: "/AutoByTaste run", Hint: "subagent-driven-development <plan>", Summary: "Execute an implementation plan with subagent review loops"},
		{Command: "/AutoByTaste run", Hint: "finishing-a-development-branch", Summary: "Verify, integrate, and clean up completed work"},
		{Command: "/AutoByTaste search", Hint: "<query>", Summary: "Search bundled AutoByTaste skills"},
		{Command: "/AutoByTaste load", Hint: "<skill>", Summary: "Load a bundled AutoByTaste skill"},
		{Command: "/AutoByTaste list", Summary: "List bundled AutoByTaste skills"},
	}
	remainder = strings.ToLower(strings.TrimSpace(remainder))
	result := make([]SlashCommandArgumentSuggestion, 0, min(limit, len(items)))
	for _, item := range items {
		candidate := strings.TrimPrefix(item.Command, "/AutoByTaste ")
		text := strings.ToLower(strings.TrimSpace(candidate + " " + item.Hint + " " + item.Summary))
		if remainder == "" || strings.Contains(text, remainder) || strings.HasPrefix(candidate, remainder) {
			result = append(result, item)
			if len(result) >= limit {
				break
			}
		}
	}
	return result
}

// suggestVideoArguments implements the suggest video arguments operation.
func suggestVideoArguments(remainder string, limit int) []SlashCommandArgumentSuggestion {
	items := []SlashCommandArgumentSuggestion{
		{Command: "/video new", Hint: "\"<objective>\"", Summary: "Create a short-form video production session"},
		{Command: "/video ugc", Hint: "product_url=<url> [objective]", Summary: "Plan an AI UGC product short"},
		{Command: "/video clip", Hint: "<source-url-or-path> [focus]", Summary: "Plan long-video to short clip generation"},
		{Command: "/video reframe", Hint: "input_path=<video> [output_path=<mp4>]", Summary: "Smart reframe a local video to 9:16"},
		{Command: "/video demo", Hint: "input_path=<desktop-recording> [objective]", Summary: "Create a mobile 9:16 app demo with subtitles and narration"},
		{Command: "/video youtube", Hint: "\"<topic>\"", Summary: "Plan title, thumbnail, description, and publishing metadata"},
		{Command: "/video storyboard", Hint: "[objective]", Summary: "Create or update storyboard planning artifacts"},
		{Command: "/video render-plan", Hint: "[objective]", Summary: "Create a Remotion/FFmpeg render plan"},
		{Command: "/video status", Summary: "Show latest video planning session"},
		{Command: "/video workflow", Hint: "<ai-shorts|clip-generator|desktop-demo|render-pipeline|youtube-studio>", Summary: "Load a bundled video workflow"},
		{Command: "/video list", Summary: "List bundled video assets"},
		{Command: "/video search", Hint: "<query>", Summary: "Search bundled video assets"},
	}
	query := strings.ToLower(strings.TrimSpace(remainder))
	if strings.Contains(query, " ") {
		return nil
	}
	result := make([]SlashCommandArgumentSuggestion, 0, min(limit, len(items)))
	for _, item := range items {
		name := strings.TrimPrefix(item.Command, "/video ")
		if query == "" || strings.HasPrefix(name, query) || strings.Contains(name, query) {
			result = append(result, item)
			if len(result) >= limit {
				break
			}
		}
	}
	return result
}

// suggestVoiceArguments implements the suggest voice arguments operation.
func suggestVoiceArguments(remainder string, limit int) []SlashCommandArgumentSuggestion {
	items := []SlashCommandArgumentSuggestion{
		{Command: "/voice plan", Hint: "\"<objective>\"", Summary: "Create a voice/audio planning session"},
		{Command: "/voice build", Hint: "profile=<core|stt|isolation|clone|full> [install=true]", Summary: "Scaffold or build a local voice production runtime"},
		{Command: "/voice status", Summary: "Show voice dependency and session status"},
		{Command: "/voice tts", Hint: "text=\"<script>\" [engine=edge-tts] [voice=<id>]", Summary: "Generate or plan text-to-speech audio"},
		{Command: "/voice stt", Hint: "input_path=<audio> [engine=faster-whisper]", Summary: "Transcribe speech to subtitles or text"},
		{Command: "/voice translate", Hint: "text_path=<file> target_language=<lang>", Summary: "Translate text or subtitle artifacts"},
		{Command: "/voice dub", Hint: "input_path=<video> target_language=<lang>", Summary: "Plan an end-to-end dubbed media pipeline"},
		{Command: "/voice isolate", Hint: "input_path=<audio|video>", Summary: "Separate vocals and accompaniment stems"},
		{Command: "/voice youtube", Hint: "url=<video-url> [format=mp3]", Summary: "Download or plan YouTube audio extraction"},
		{Command: "/voice workflow", Hint: "<speech-to-text|tts|dub-video|voice-clone|batch-pipeline>", Summary: "Load a bundled voice workflow"},
		{Command: "/voice list", Summary: "List bundled voice assets"},
		{Command: "/voice search", Hint: "<query>", Summary: "Search bundled voice assets"},
	}
	query := strings.ToLower(strings.TrimSpace(remainder))
	if strings.Contains(query, " ") {
		return nil
	}
	result := make([]SlashCommandArgumentSuggestion, 0, min(limit, len(items)))
	for _, item := range items {
		name := strings.TrimPrefix(item.Command, "/voice ")
		if query == "" || strings.HasPrefix(name, query) || strings.Contains(name, query) {
			result = append(result, item)
			if len(result) >= limit {
				break
			}
		}
	}
	return result
}

// suggestProviderArguments implements the suggest provider arguments operation.
func suggestProviderArguments(remainder string, limit int) []SlashCommandArgumentSuggestion {
	items := []SlashCommandArgumentSuggestion{
		{Command: "/provider list", Summary: "Show selectable provider profiles"},
		{Command: "/provider use codex", Hint: "[model]", Summary: "Switch live session to Codex/ChatGPT OAuth"},
		{Command: "/provider use local", Hint: "[model] [--base-url URL]", Summary: "Switch live session to local OpenAI-compatible provider"},
		{Command: "/provider use openai", Hint: "[model]", Summary: "Switch live session to OpenAI API-key provider"},
	}
	query := strings.ToLower(strings.TrimSpace(remainder))
	result := make([]SlashCommandArgumentSuggestion, 0, min(limit, len(items)))
	for _, item := range items {
		name := strings.TrimPrefix(item.Command, "/provider ")
		if query == "" || strings.HasPrefix(name, query) || strings.Contains(name, query) {
			result = append(result, item)
			if len(result) >= limit {
				break
			}
		}
	}
	return result
}

// suggestModelsArguments implements the suggest models arguments operation.
func suggestModelsArguments(remainder string, limit int) []SlashCommandArgumentSuggestion {
	items := []SlashCommandArgumentSuggestion{
		{Command: "/models status", Summary: "List configured providers, models, policy, and diagnostics"},
		{Command: "/models health", Summary: "Check provider endpoints with cached /models probes"},
		{Command: "/models route", Hint: "<responsibility> [task]", Summary: "Preview the selected model for a task responsibility"},
	}
	query := strings.ToLower(strings.TrimSpace(remainder))
	if strings.Contains(query, " ") {
		return nil
	}
	result := make([]SlashCommandArgumentSuggestion, 0, min(limit, len(items)))
	for _, item := range items {
		name := strings.TrimPrefix(item.Command, "/models ")
		if query == "" || strings.HasPrefix(name, query) || strings.Contains(name, query) {
			result = append(result, item)
			if len(result) >= limit {
				break
			}
		}
	}
	return result
}

// suggestGSDArguments implements the suggest gsd arguments operation.
func suggestGSDArguments(remainder string, limit int) []SlashCommandArgumentSuggestion {
	items := []SlashCommandArgumentSuggestion{
		{Command: "/gsd new", Hint: "\"<objective>\"", Summary: "Start interactive project discovery before creating .planning files"},
		{Command: "/gsd explore", Hint: "[focus]", Summary: "Explore a cloned codebase and initialize .planning/codebase metadata"},
		{Command: "/gsd map", Hint: "[focus]", Summary: "Map codebase stack, structure, use cases, tests, and risks"},
		{Command: "/gsd discovery status", Summary: "Show current GSD discovery progress and next question"},
		{Command: "/gsd start", Hint: "[objective]", Summary: "Start autonomous GSD execution"},
		{Command: "/gsd improve", Hint: "[objective]", Summary: "Autonomously discover and build the next project improvement"},
		{Command: "/gsd copy", Hint: "<url> [feature|style|fidelity]", Summary: "Analyze a website reference and implement a high-fidelity original version in this project"},
		{Command: "/gsd collaborate", Hint: "[setup|status|sync|pr] [workstream]", Summary: "Coordinate multi-developer GitHub work without conflicts"},
		{Command: "/gsd workstreams", Hint: "[list|create|status|switch|github]", Summary: "Manage parallel GSD workstreams"},
		{Command: "/gsd debug", Hint: "\"<issue>\"", Summary: "Debug an issue with persistent .planning/debug sessions"},
		{Command: "/gsd status", Summary: "Show current GSD automation state"},
		{Command: "/gsd next", Summary: "Advance to the next GSD phase"},
		{Command: "/gsd complete", Hint: "<phase>", Summary: "Mark a phase complete"},
		{Command: "/gsd begin", Hint: "<phase>", Summary: "Begin a specific phase"},
		{Command: "/gsd roadmap", Summary: "Analyze .planning/ROADMAP.md"},
		{Command: "/gsd workflow", Hint: "<name>", Summary: "Load a bundled GSD workflow"},
		{Command: "/gsd list", Summary: "List bundled GSD assets"},
		{Command: "/gsd state", Summary: "Show or create GSD state"},
		{Command: "/gsd search", Hint: "<query>", Summary: "Search bundled GSD assets"},
		{Command: "/gsd load", Hint: "<type> <name>", Summary: "Load a bundled asset"},
	}
	query := strings.ToLower(strings.TrimSpace(remainder))
	if strings.Contains(query, " ") {
		return nil
	}
	result := make([]SlashCommandArgumentSuggestion, 0, min(limit, len(items)))
	for _, item := range items {
		name := strings.TrimPrefix(item.Command, "/gsd ")
		if query == "" || strings.HasPrefix(name, query) || strings.Contains(name, query) {
			result = append(result, item)
			if len(result) >= limit {
				break
			}
		}
	}
	return result
}

// compareCandidates implements the compare candidates operation.
func compareCandidates(a, b struct {
	prefixRank int
	distance   int
	nameLen    int
	name       string
}) int {
	if a.prefixRank != b.prefixRank {
		return a.prefixRank - b.prefixRank
	}
	if a.distance != b.distance {
		return a.distance - b.distance
	}
	return a.nameLen - b.nameLen
}

// --- Validation ---

// SlashCommandParseError represents a validation error for slash command input.
type SlashCommandParseError struct {
	Message string
}

// SlashCommandParseError.Error returns the error message for this error value.
func (e *SlashCommandParseError) Error() string { return e.Message }

// ValidateSlashCommandInput validates that a slash command input is well-formed.
// Returns nil if valid, *SlashCommandParseError if invalid.
func ValidateSlashCommandInput(input string) error {
	input = strings.TrimSpace(input)
	if !strings.HasPrefix(input, "/") {
		return &SlashCommandParseError{Message: fmt.Sprintf("slash command must start with /: %q", input)}
	}
	parts := strings.Fields(input)
	if len(parts) == 0 {
		return &SlashCommandParseError{Message: "empty slash command"}
	}
	name := strings.TrimPrefix(parts[0], "/")
	if name == "" {
		return &SlashCommandParseError{Message: "missing command name after /"}
	}
	spec := FindSlashCommandSpec(name)
	if spec == nil {
		// Suggest alternatives
		suggestions := SuggestSlashCommands(name, 3)
		if len(suggestions) > 0 {
			return &SlashCommandParseError{
				Message: fmt.Sprintf("unknown command /%s — did you mean: %s?", name, strings.Join(suggestions, ", ")),
			}
		}
		return &SlashCommandParseError{
			Message: fmt.Sprintf("unknown command /%s", name),
		}
	}
	return nil
}

// ParsePermissionsMode parses a permission mode string from args.
// Returns (modeString, error). modeString is empty when no mode was provided.
func ParsePermissionsMode(args string) (string, error) {
	mode := strings.TrimSpace(args)
	if mode == "" {
		return "", nil
	}
	switch strings.ToLower(mode) {
	case "read-only", "readonly":
		return "read-only", nil
	case "workspace-write", "workspace_write":
		return "workspace-write", nil
	case "danger-full-access", "danger_full_access":
		return "danger-full-access", nil
	default:
		return "", &SlashCommandParseError{
			Message: fmt.Sprintf("invalid permission mode %q — expected read-only, workspace-write, or danger-full-access", mode),
		}
	}
}

// ParseClearArgs parses /clear arguments. Returns (confirmed, error).
func ParseClearArgs(args string) (bool, error) {
	a := strings.TrimSpace(args)
	if a == "" {
		return false, nil
	}
	for _, flag := range strings.Fields(a) {
		switch flag {
		case "--confirm", "-y", "--yes":
			return true, nil
		default:
			return false, &SlashCommandParseError{
				Message: fmt.Sprintf("unknown argument to /clear: %q (use --confirm to confirm)", flag),
			}
		}
	}
	return false, nil
}

// ParseConfigSection parses the optional section argument for /config.
// Returns (section, error). section is empty when no argument given.
func ParseConfigSection(args string) (string, error) {
	section := strings.TrimSpace(args)
	if section == "" {
		return "", nil
	}
	valid := map[string]struct{}{
		"env": {}, "hooks": {}, "model": {}, "plugins": {},
		"all": {}, "compaction": {}, "mcp": {},
	}
	lower := strings.ToLower(section)
	if _, ok := valid[lower]; !ok {
		return "", &SlashCommandParseError{
			Message: fmt.Sprintf("unknown config section %q — expected one of: env, hooks, model, plugins, compaction, mcp", section),
		}
	}
	return lower, nil
}

// ParseSkillsArgs parses the optional filter argument for /skills.
func ParseSkillsArgs(args string) (string, error) {
	filter := strings.TrimSpace(args)
	return filter, nil
}

// SlashCommandResult carries the parsed outcome of a slash command invocation.
type SlashCommandResult struct {
	Command string  // root command name
	Action  *string // sub-action (list, show, delete, …)
	Target  *string // argument for the action
}

// PluginsCommandResult carries the parsed outcome of a /plugin invocation.
type PluginsCommandResult = SlashCommandResult

// optStr implements the opt str operation.
func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ParseSessionCommand parses /session sub-command args.
func ParseSessionCommand(args string) (*SlashCommandResult, error) {
	parts := strings.Fields(strings.TrimSpace(args))
	res := &SlashCommandResult{Command: "session"}
	switch {
	case len(parts) == 0:
		return res, nil
	case parts[0] == "list" && len(parts) == 1:
		res.Action = optStr("list")
		return res, nil
	case parts[0] == "list":
		return nil, &SlashCommandParseError{Message: "usage: /session list"}
	case parts[0] == "switch" && len(parts) == 1:
		return nil, &SlashCommandParseError{Message: "usage: /session switch <session-id>"}
	case parts[0] == "switch" && len(parts) == 2:
		res.Action, res.Target = optStr("switch"), optStr(parts[1])
		return res, nil
	case parts[0] == "switch":
		return nil, &SlashCommandParseError{Message: "unexpected arguments for /session switch"}
	case parts[0] == "fork" && len(parts) == 1:
		res.Action = optStr("fork")
		return res, nil
	case parts[0] == "fork" && len(parts) == 2:
		res.Action, res.Target = optStr("fork"), optStr(parts[1])
		return res, nil
	case parts[0] == "fork":
		return nil, &SlashCommandParseError{Message: "unexpected arguments for /session fork"}
	case parts[0] == "delete" && len(parts) == 1:
		return nil, &SlashCommandParseError{Message: "usage: /session delete <session-id> [--force]"}
	case parts[0] == "delete" && len(parts) == 2:
		res.Action, res.Target = optStr("delete"), optStr(parts[1])
		return res, nil
	case parts[0] == "delete" && len(parts) == 3 && parts[2] == "--force":
		res.Action, res.Target = optStr("delete-force"), optStr(parts[1])
		return res, nil
	case parts[0] == "delete":
		return nil, &SlashCommandParseError{Message: fmt.Sprintf("unexpected arguments for /session delete")}
	default:
		return nil, &SlashCommandParseError{
			Message: fmt.Sprintf("unknown /session action %q — use list, switch <id>, fork [branch], or delete <id> [--force]", parts[0]),
		}
	}
}

// ParseMcpCommand parses /mcp sub-command args.
func ParseMcpCommand(args string) (*SlashCommandResult, error) {
	parts := strings.Fields(strings.TrimSpace(args))
	res := &SlashCommandResult{Command: "mcp"}
	switch {
	case len(parts) == 0:
		return res, nil
	case parts[0] == "list" && len(parts) == 1:
		res.Action = optStr("list")
		return res, nil
	case parts[0] == "list":
		return nil, &SlashCommandParseError{Message: "usage: /mcp list"}
	case parts[0] == "status" && len(parts) <= 2:
		res.Action = optStr("status")
		if len(parts) == 2 {
			res.Target = optStr(parts[1])
		}
		return res, nil
	case parts[0] == "status":
		return nil, &SlashCommandParseError{Message: "unexpected arguments for /mcp status"}
	case parts[0] == "show" && len(parts) == 1:
		return nil, &SlashCommandParseError{Message: "usage: /mcp show <server>"}
	case parts[0] == "show" && len(parts) == 2:
		res.Action, res.Target = optStr("show"), optStr(parts[1])
		return res, nil
	case parts[0] == "show":
		return nil, &SlashCommandParseError{Message: "unexpected arguments for /mcp show"}
	case (parts[0] == "tools" || parts[0] == "resources") && len(parts) <= 2:
		res.Action = optStr(parts[0])
		if len(parts) == 2 {
			res.Target = optStr(parts[1])
		}
		return res, nil
	case parts[0] == "tools" || parts[0] == "resources":
		return nil, &SlashCommandParseError{Message: fmt.Sprintf("unexpected arguments for /mcp %s", parts[0])}
	case (parts[0] == "restart" || parts[0] == "reset" || parts[0] == "reconnect") && len(parts) == 1:
		return nil, &SlashCommandParseError{Message: "usage: /mcp restart <server|all>"}
	case (parts[0] == "restart" || parts[0] == "reset" || parts[0] == "reconnect") && len(parts) == 2:
		res.Action, res.Target = optStr(parts[0]), optStr(parts[1])
		return res, nil
	case parts[0] == "restart" || parts[0] == "reset" || parts[0] == "reconnect":
		return nil, &SlashCommandParseError{Message: "unexpected arguments for /mcp restart"}
	case parts[0] == "help" || parts[0] == "-h" || parts[0] == "--help":
		res.Action = optStr("help")
		return res, nil
	default:
		return nil, &SlashCommandParseError{
			Message: fmt.Sprintf("unknown /mcp action %q — use list, show <server>, restart <server|all>, or help", parts[0]),
		}
	}
}

// ParsePluginCommand parses /plugin sub-command args.
func ParsePluginCommand(args string) (*SlashCommandResult, error) {
	parts := strings.Fields(strings.TrimSpace(args))
	res := &SlashCommandResult{Command: "plugin"}
	switch {
	case len(parts) == 0:
		return res, nil
	case parts[0] == "list" && len(parts) == 1:
		res.Action = optStr("list")
		return res, nil
	case (parts[0] == "tools") && len(parts) == 1:
		res.Action = optStr("tools")
		return res, nil
	case (parts[0] == "run" || parts[0] == "call" || parts[0] == "exec" || parts[0] == "tool") && len(parts) < 2:
		return nil, &SlashCommandParseError{Message: fmt.Sprintf("usage: /plugin %s <tool> [json|action args]", parts[0])}
	case parts[0] == "run" || parts[0] == "call" || parts[0] == "exec" || parts[0] == "tool":
		res.Action, res.Target = optStr(parts[0]), optStr(parts[1])
		return res, nil
	case (parts[0] == "status" || parts[0] == "health") && len(parts) == 1:
		res.Action = optStr(parts[0])
		return res, nil
	case parts[0] == "status" || parts[0] == "health":
		return nil, &SlashCommandParseError{Message: fmt.Sprintf("usage: /plugin %s", parts[0])}
	case parts[0] == "list":
		return nil, &SlashCommandParseError{Message: "usage: /plugin list"}
	case parts[0] == "install" && len(parts) == 1:
		return nil, &SlashCommandParseError{Message: "usage: /plugin install <path>"}
	case parts[0] == "install":
		res.Action, res.Target = optStr("install"), optStr(strings.Join(parts[1:], " "))
		return res, nil
	case (parts[0] == "enable" || parts[0] == "disable" || parts[0] == "uninstall" || parts[0] == "update") && len(parts) == 1:
		return nil, &SlashCommandParseError{Message: fmt.Sprintf("usage: /plugin %s <name>", parts[0])}
	case (parts[0] == "enable" || parts[0] == "disable" || parts[0] == "uninstall" || parts[0] == "update") && len(parts) == 2:
		res.Action, res.Target = optStr(parts[0]), optStr(parts[1])
		return res, nil
	case parts[0] == "enable" || parts[0] == "disable" || parts[0] == "uninstall" || parts[0] == "update":
		return nil, &SlashCommandParseError{Message: fmt.Sprintf("unexpected arguments for /plugin %s", parts[0])}
	default:
		return nil, &SlashCommandParseError{
			Message: fmt.Sprintf("unknown /plugin action %q — use list, status, tools, run <tool>, install <path>, enable <name>, disable <name>, uninstall <id>, or update <id>", parts[0]),
		}
	}
}

// ParseListOrHelpArgs parses a command that accepts only list/help sub-args.
func ParseListOrHelpArgs(command string, args string) (string, error) {
	a := strings.TrimSpace(args)
	if a == "" || a == "list" || a == "help" || a == "-h" || a == "--help" {
		return a, nil
	}
	return "", &SlashCommandParseError{
		Message: fmt.Sprintf("unexpected arguments for /%s: %q — use /%s, /%s list, or /%s help", command, a, command, command, command),
	}
}
