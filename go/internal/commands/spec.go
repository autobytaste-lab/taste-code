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

// SkillSlashDispatch describes how a skill-based slash command is dispatched.
type SkillSlashDispatch int

const (
	SkillDispatchLocal  SkillSlashDispatch = iota // handled in-process
	SkillDispatchInvoke                           // invokes an external skill
)

func strPtr(s string) *string { return &s }

// slashCommandSpecs returns all slash command static specs.
var slashCommandSpecs = []SlashCommandSpec{
	{Name: "help", Summary: "Show available slash commands", ResumeSupported: true},
	{Name: "status", Summary: "Show current session status", ResumeSupported: true},
	{Name: "sandbox", Summary: "Show sandbox isolation status", ResumeSupported: true},
	{Name: "compact", Summary: "Compact local session history", ResumeSupported: true},
	{Name: "model", Summary: "Show or switch the active model", ArgumentHint: strPtr("[model]")},
	{Name: "permissions", Summary: "Show or switch the active permission mode", ArgumentHint: strPtr("[read-only|workspace-write|danger-full-access]")},
	{Name: "clear", Summary: "Start a fresh local session", ArgumentHint: strPtr("[--confirm]"), ResumeSupported: true},
	{Name: "cost", Summary: "Show cumulative token usage for this session", ResumeSupported: true},
	{Name: "resume", Summary: "Load a saved session into the REPL", ArgumentHint: strPtr("<session-path>")},
	{Name: "config", Summary: "Inspect Claude config files or merged sections", ArgumentHint: strPtr("[env|hooks|model|plugins]"), ResumeSupported: true},
	{Name: "mcp", Summary: "Inspect configured MCP servers", ArgumentHint: strPtr("[list|show <server>|help]"), ResumeSupported: true},
	{Name: "memory", Summary: "Inspect loaded Claude instruction memory files", ResumeSupported: true},
	{Name: "init", Summary: "Create a starter CLAUDE.md for this repo", ResumeSupported: true},
	{Name: "diff", Summary: "Show git diff for current workspace changes", ResumeSupported: true},
	{Name: "version", Summary: "Show CLI version and build information", ResumeSupported: true},
	{Name: "bughunter", Summary: "Inspect the codebase for likely bugs", ArgumentHint: strPtr("[scope]")},
	{Name: "commit", Summary: "Generate a commit message and create a git commit"},
	{Name: "pr", Summary: "Draft or create a pull request from the conversation", ArgumentHint: strPtr("[context]")},
	{Name: "issue", Summary: "Draft or create a GitHub issue from the conversation", ArgumentHint: strPtr("[context]")},
	{Name: "ultraplan", Summary: "Run a deep planning prompt with multi-step reasoning", ArgumentHint: strPtr("[task]")},
	{Name: "export", Summary: "Export conversation to file", ArgumentHint: strPtr("[path]"), ResumeSupported: true},
	{Name: "session", Summary: "List or manage sessions", ArgumentHint: strPtr("[list|new|delete|tag|rename]"), ResumeSupported: true},
	{Name: "agents", Summary: "Inspect available agents and tasks", ResumeSupported: true},
	{Name: "skills", Summary: "List loaded skills from .claude/skills/", ResumeSupported: true},
	{Name: "thinking", Summary: "Toggle thinking mode (deep reasoning)", ResumeSupported: false},
	{Name: "plan", Summary: "Run a planning prompt with multi-step reasoning", ArgumentHint: strPtr("[task]")},
	{Name: "review", Summary: "Review code changes for quality and bugs"},
	{Name: "tasks", Summary: "List or manage background tasks", ArgumentHint: strPtr("[list|get <id>|stop <id>]"), ResumeSupported: true},
	{Name: "theme", Summary: "Change the UI theme (dark|light|auto)", ArgumentHint: strPtr("[dark|light|auto]")},
	{Name: "upgrade", Summary: "Check for and apply CLI upgrades"},
	{Name: "usage", Summary: "Show token usage statistics", ResumeSupported: true},
	{Name: "stats", Summary: "Show session statistics", ResumeSupported: true},
	{Name: "rename", Summary: "Rename the current session", ArgumentHint: strPtr("<name>"), ResumeSupported: true},
	{Name: "copy", Summary: "Copy conversation to clipboard", ResumeSupported: true},
	{Name: "share", Summary: "Share conversation as a gist or link"},
	{Name: "feedback", Summary: "Submit feedback about the CLI"},
	{Name: "hooks", Summary: "Inspect configured hooks", ResumeSupported: true},
	{Name: "files", Summary: "List files in the current directory", ResumeSupported: true},
	{Name: "context", Summary: "Show context window usage info", ResumeSupported: true},
	{Name: "color", Summary: "Toggle color output (on|off)", ArgumentHint: strPtr("[on|off]")},
	{Name: "effort", Summary: "Set effort level for responses (low|medium|high)", ArgumentHint: strPtr("[low|medium|high]")},
	{Name: "fast", Summary: "Toggle fast mode (fewer reasoning steps)"},
	{Name: "exit", Summary: "Exit the application", Aliases: []string{"quit"}},
	{Name: "branch", Summary: "Show or switch git branch", ArgumentHint: strPtr("[branch-name]"), ResumeSupported: true},
	{Name: "rewind", Summary: "Rewind to a previous message in the session", ArgumentHint: strPtr("[n]")},
	{Name: "summary", Summary: "Generate a summary of the current session", ResumeSupported: true},
	{Name: "doctor", Summary: "Diagnose configuration and connectivity issues"},
	{Name: "diagnostics", Summary: "Show detailed runtime diagnostics", ResumeSupported: true},
	{Name: "changelog", Summary: "Show recent changes in the current branch"},
	{Name: "metrics", Summary: "Show performance metrics for the current session", ResumeSupported: true},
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
	case "model", "permissions", "config", "memory", "theme", "vim", "voice", "color",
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
	case parts[0] == "show" && len(parts) == 1:
		return nil, &SlashCommandParseError{Message: "usage: /mcp show <server>"}
	case parts[0] == "show" && len(parts) == 2:
		res.Action, res.Target = optStr("show"), optStr(parts[1])
		return res, nil
	case parts[0] == "show":
		return nil, &SlashCommandParseError{Message: "unexpected arguments for /mcp show"}
	case parts[0] == "help" || parts[0] == "-h" || parts[0] == "--help":
		res.Action = optStr("help")
		return res, nil
	default:
		return nil, &SlashCommandParseError{
			Message: fmt.Sprintf("unknown /mcp action %q — use list, show <server>, or help", parts[0]),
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
			Message: fmt.Sprintf("unknown /plugin action %q — use list, install <path>, enable <name>, disable <name>, uninstall <id>, or update <id>", parts[0]),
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
