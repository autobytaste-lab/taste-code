// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import "strings"

const liveToolActionMaxRunes = 88

// ToolDisplaySummary is the safe live display summary for one TUI tool call.
type ToolDisplaySummary struct {
	Action string
	Detail string
	Known  bool
}

// FormatLiveToolAction returns a plain-English live action sentence for known tools.
func FormatLiveToolAction(block BubbleREPLToolBlock) ToolDisplaySummary {
	name := normalizeLiveToolName(block.Name)
	input, _ := parseJSONMap(block.Input)
	switch name {
	case "read_file", "read":
		return knownToolAction("Reading", safeField(input, "path"), "Reading file")
	case "write_file", "create_file", "write":
		return knownToolAction("Writing", safeField(input, "path"), "Writing file")
	case "edit_file", "notebook_edit", "edit":
		return knownToolAction("Editing", safeField(input, "path"), "Editing file")
	case "rg", "grep_search", "grep":
		pattern := safeField(input, "pattern")
		if pattern == "" {
			return ToolDisplaySummary{Action: "Searching", Known: true}
		}
		action := "Searching for \"" + pattern + "\""
		if path := safeField(input, "path"); path != "" {
			action += " in " + path
		}
		return ToolDisplaySummary{Action: compactLiveToolAction(action), Known: true}
	case "glob_search", "glob":
		pattern := safeField(input, "pattern")
		if pattern == "" {
			return ToolDisplaySummary{Action: "Finding files", Known: true}
		}
		return ToolDisplaySummary{Action: compactLiveToolAction("Finding files matching " + pattern), Known: true}
	case "bash", "run_shell_command", "shell", "powershell":
		command := safeShellCommand(input)
		if command == "" {
			return ToolDisplaySummary{Action: "Running shell command", Known: true}
		}
		return ToolDisplaySummary{Action: compactLiveToolAction("Running " + command), Known: true}
	case "todo_write", "todowrite", "todo":
		return ToolDisplaySummary{Action: "Updating task list", Known: true}
	case "autobytaste":
		return formatNamedActionTool("Running AutoByTaste", input)
	case "gsd":
		return formatNamedActionTool("Running GSD", input)
	case "team_create":
		return ToolDisplaySummary{Action: "Starting agent team", Known: true}
	case "team_get", "team_list", "team_status":
		return ToolDisplaySummary{Action: "Checking agent team status", Known: true}
	case "team_orchestrate":
		return ToolDisplaySummary{Action: "Orchestrating agent team", Known: true}
	case "team_cleanup", "team_delete":
		return ToolDisplaySummary{Action: "Cleaning up agent team", Known: true}
	case "autonomous":
		return ToolDisplaySummary{Action: "Running autonomous agents", Known: true}
	case "multi_tool_use.parallel", "parallel":
		return ToolDisplaySummary{Action: "Running multiple tools", Known: true}
	default:
		return ToolDisplaySummary{}
	}
}

func knownToolAction(verb, value, fallback string) ToolDisplaySummary {
	if strings.TrimSpace(value) == "" {
		return ToolDisplaySummary{Action: fallback, Known: true}
	}
	return ToolDisplaySummary{Action: compactLiveToolAction(verb + " " + value), Known: true}
}

func normalizeLiveToolName(name string) string {
	return canonicalToolName(name)
}

func canonicalToolName(name string) string {
	token := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{"functions.", "tools."} {
		if strings.HasPrefix(token, prefix) {
			return strings.TrimPrefix(token, prefix)
		}
	}
	return token
}

func formatNamedActionTool(prefix string, input map[string]interface{}) ToolDisplaySummary {
	for _, key := range []string{"name", "action", "mode"} {
		if value := safeField(input, key); value != "" {
			return ToolDisplaySummary{Action: compactLiveToolAction(prefix + " " + strings.ReplaceAll(value, "_", " ")), Known: true}
		}
	}
	return ToolDisplaySummary{Action: prefix, Known: true}
}

func safeField(input map[string]interface{}, key string) string {
	if input == nil || isSecretLikeKey(key) {
		return ""
	}
	value, ok := input[key]
	if !ok {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return compactLiveToolValue(text)
}

func safeShellCommand(input map[string]interface{}) string {
	if input == nil {
		return ""
	}
	command := safeField(input, "command")
	if command == "" {
		command = safeField(input, "cmd")
	}
	if command == "" {
		return ""
	}
	return command
}

func compactLiveToolValue(value string) string {
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	return shortenLiveToolMiddle(value, 64)
}

func compactLiveToolAction(value string) string {
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	return shortenLiveToolMiddle(value, liveToolActionMaxRunes)
}

func shortenLiveToolMiddle(value string, maxRunes int) string {
	runes := []rune(value)
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return value
	}
	if maxRunes <= 1 {
		return "…"
	}
	keep := maxRunes - 1
	prefix := keep / 2
	suffix := keep - prefix
	return string(runes[:prefix]) + "…" + string(runes[len(runes)-suffix:])
}

func isSecretLikeKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, token := range []string{"token", "password", "secret", "key", "auth", "credential"} {
		if strings.Contains(key, token) {
			return true
		}
	}
	return false
}

// displayToolName implements the display tool name operation.
func displayToolName(name string) string {
	token := canonicalToolName(name)
	switch token {
	case "bash", "run_shell_command", "shell":
		return "bash"
	case "powershell":
		return "powershell"
	case "read_file", "read":
		return "read"
	case "write_file", "create_file", "write":
		return "write"
	case "edit_file", "notebook_edit", "edit":
		return "edit"
	case "rg", "grep_search", "grep":
		return "search"
	case "glob_search", "glob":
		return "glob"
	case "web_search", "tool_search", "search":
		return "search"
	case "web_fetch", "fetch_url", "fetch":
		return "fetch"
	case "todo_write", "todowrite", "todo":
		return "todo"
	case "ask_user_question", "askuserquestion":
		return "ask"
	case "team_create":
		return "team create"
	case "team_status":
		return "team status"
	case "team_list":
		return "team list"
	case "agent", "task_create":
		return "agent"
	case "automation", "autonomous", "mcp", "lsp", "skill", "repl", "video":
		return token
	default:
		if token == "" {
			return "tool"
		}
		return strings.ReplaceAll(token, "_", " ")
	}
}
