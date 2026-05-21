package tui

import "strings"

// displayToolName implements the display tool name operation.
func displayToolName(name string) string {
	token := strings.ToLower(strings.TrimSpace(name))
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
	case "grep_search", "grep":
		return "grep"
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
