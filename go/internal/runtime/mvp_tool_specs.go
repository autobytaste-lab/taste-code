// mvpToolSpecs returns all built-in MVP tool definitions (bash, read/write/edit file, glob/grep search, web_fetch/search, agent, skill, etc.) as SearchableToolSpec entries for registration in the GlobalToolRegistry.
package runtime

import (
	"sort"
	"strings"
	"sync"
)

var mvpToolSpecCache struct {
	once   sync.Once
	byName map[string]ToolSpec
}

// mvpToolSpecs returns all built-in MVP tool specifications.
func mvpToolSpecs() []ToolSpec {
	return []ToolSpec{
		{
			Name:               "bash",
			Description:        "Execute a Unix shell command in the current workspace. Available on macOS/Linux builds; on Windows use powershell instead. Use absolute paths for workspace files and directories inside the command; join repo-relative paths with the absolute workspace/git root before calling find, rg, cat, sed, dart, flutter, go, or python.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"command"},
				"properties": map[string]interface{}{
					"command":                   map[string]interface{}{"type": "string", "description": "Shell command to run. Use absolute workspace file paths, not repo-relative paths, when the command references files or directories."},
					"stdin":                     map[string]interface{}{"type": "string", "description": "Text to send to the command's standard input. Use newline-separated answers for commands that prompt for input."},
					"input":                     map[string]interface{}{"type": "string", "description": "Alias for stdin."},
					"interactive":               map[string]interface{}{"type": "boolean", "description": "When true and stdin/input is omitted, ask the chat user for text to send to stdin before starting the command. Use for commands requiring a password, secret, token, or confirmation."},
					"interactivePrompt":         map[string]interface{}{"type": "string", "description": "Optional prompt shown to the user when interactive is true."},
					"description":               map[string]interface{}{"type": "string"},
					"run_in_background":         map[string]interface{}{"type": "boolean"},
					"dangerouslyDisableSandbox": map[string]interface{}{"type": "boolean"},
					"namespaceRestrictions":     map[string]interface{}{"type": "boolean"},
					"isolateNetwork":            map[string]interface{}{"type": "boolean"},
					"filesystemMode":            map[string]interface{}{"type": "string", "enum": []string{"off", "workspace-only", "allow-list"}},
					"allowedMounts":             map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"autoInstallMissingTools":   map[string]interface{}{"type": "boolean", "description": "Set false to skip the automatic install-and-retry path when a shell command exits because an executable is missing."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.open",
			Description:        "Open or locate a Windows terminal session through a configured Windows-MCP computer-use provider. Available on Windows when the provider is healthy.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"shell":   map[string]interface{}{"type": "string", "enum": []string{"powershell", "cmd", "pwsh", "wsl", "default"}},
					"cwd":     map[string]interface{}{"type": "string"},
					"command": map[string]interface{}{"type": "string"},
					"title":   map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.focus",
			Description:        "Focus a known Windows terminal session through the configured Windows-MCP provider.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.snapshot",
			Description:        "Return terminal-focused observation data from a Windows terminal session using UI Automation snapshots, with optional screenshot/raw UI tree details.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id"},
				"properties": map[string]interface{}{
					"session_id":          map[string]interface{}{"type": "string"},
					"include_screenshot":  map[string]interface{}{"type": "boolean"},
					"include_raw_ui_tree": map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.send_text",
			Description:        "Type text into a focused Windows terminal session without pressing Enter.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id", "text"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
					"text":       map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.send_command",
			Description:        "Type a command into a Windows terminal session, press Enter, and optionally wait for prompt/text/timeout observation.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id", "command"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
					"command":    map[string]interface{}{"type": "string"},
					"wait": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"mode":            map[string]interface{}{"type": "string", "enum": []string{"none", "prompt", "text", "timeout"}},
							"text":            map[string]interface{}{"type": "string"},
							"timeout_seconds": map[string]interface{}{"type": "integer", "minimum": 0},
						},
						"additionalProperties": false,
					},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.shortcut",
			Description:        "Send an allowlisted terminal-scoped keyboard shortcut such as Ctrl+C or Ctrl+L to a Windows terminal session.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id", "keys"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
					"keys":       map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.close",
			Description:        "Close or force-kill a Windows terminal session. Force kill requires dangerous tool permission.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
					"force":      map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_computer.use",
			Description:        "Call any CursorTouch Windows-MCP computer-use tool by provider tool name. Supports App, PowerShell, Screenshot, Snapshot, Click, Type, Scroll, Move, Shortcut, Wait, WaitFor, MultiSelect, MultiEdit, Clipboard, Process, Notification, FileSystem, Registry, and Scrape. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"tool"},
				"properties": map[string]interface{}{
					"tool":      map[string]interface{}{"type": "string"},
					"arguments": map[string]interface{}{"type": "object", "additionalProperties": true},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_computer.app",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP app tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.powershell",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP powershell tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.screenshot",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP screenshot tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionReadOnly,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.snapshot",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP snapshot tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionReadOnly,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.click",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP click tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.type",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP type tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.scroll",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP scroll tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.move",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP move tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.shortcut",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP shortcut tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.wait",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP wait tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionReadOnly,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.wait_for",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP wait for tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionReadOnly,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.multi_select",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP multi select tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.multi_edit",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP multi edit tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.clipboard",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP clipboard tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.process",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP process tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionReadOnly,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.notification",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP notification tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.filesystem",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP filesystem tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.registry",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP registry tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "windows_computer.scrape",
			Description:        "Convenience wrapper for the CursorTouch Windows-MCP scrape tool. Pass the provider tool arguments directly. Available only on Windows with the windows-mcp plugin enabled.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "additionalProperties": true},
		},
		{
			Name:               "read_file",
			Description:        "Read a text file from the workspace. The path argument should be an absolute path under the workspace/git root.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"path"},
				"properties": map[string]interface{}{
					"path":   map[string]interface{}{"type": "string", "description": "Absolute path to the file. Convert repo-relative paths such as clients/flutter/tastecode_ui/lib/main.dart to /absolute/workspace/root/clients/flutter/tastecode_ui/lib/main.dart before calling this tool."},
					"offset": map[string]interface{}{"type": "integer", "minimum": 0},
					"limit":  map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "write_file",
			Description:        "Write a text file in the workspace. The path argument should be an absolute path under the workspace/git root.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"path", "content"},
				"properties": map[string]interface{}{
					"path":    map[string]interface{}{"type": "string", "description": "Absolute path to the file. Convert repo-relative paths to absolute paths before calling this tool."},
					"content": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "edit_file",
			Description:        "Replace text in a workspace file. The path argument should be an absolute path under the workspace/git root.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"path", "old_string", "new_string"},
				"properties": map[string]interface{}{
					"path":        map[string]interface{}{"type": "string", "description": "Absolute path to the file. Convert repo-relative paths to absolute paths before calling this tool."},
					"old_string":  map[string]interface{}{"type": "string"},
					"new_string":  map[string]interface{}{"type": "string"},
					"replace_all": map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "glob_search",
			Description:        "Find files by glob pattern. If path is provided, it should be an absolute directory path under the workspace/git root.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"pattern"},
				"properties": map[string]interface{}{
					"pattern": map[string]interface{}{"type": "string"},
					"path":    map[string]interface{}{"type": "string", "description": "Absolute directory path to search. Convert repo-relative paths to absolute paths before calling this tool."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "grep_search",
			Description:        "Search file contents with a regex pattern. If path is provided, it should be an absolute directory or file path under the workspace/git root. Use output_mode=implementation with symbol when the user asks to inspect, build, fix, continue, or edit an implementation, or asks for a function, class, method, or implementation body.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"pattern"},
				"properties": map[string]interface{}{
					"pattern":     map[string]interface{}{"type": "string"},
					"path":        map[string]interface{}{"type": "string", "description": "Absolute directory or file path to search. Convert repo-relative paths to absolute paths before calling this tool."},
					"glob":        map[string]interface{}{"type": "string"},
					"output_mode": map[string]interface{}{"type": "string", "enum": []string{"files_with_matches", "content", "count", "implementation"}, "description": "Use implementation to return enclosing implementation bodies for likely definition matches; implementation mode is allowed to return full broad results unless head_limit is provided."},
					"intent":      searchIntentSchema(),
					"symbol":      map[string]interface{}{"type": "string", "description": "Optional exact symbol name used with output_mode=implementation to prioritize definitions over call sites."},
					"-B":          map[string]interface{}{"type": "integer", "minimum": 0},
					"-A":          map[string]interface{}{"type": "integer", "minimum": 0},
					"-C":          map[string]interface{}{"type": "integer", "minimum": 0},
					"context":     map[string]interface{}{"type": "integer", "minimum": 0},
					"-n":          map[string]interface{}{"type": "boolean"},
					"-i":          map[string]interface{}{"type": "boolean"},
					"type":        map[string]interface{}{"type": "string"},
					"head_limit":  map[string]interface{}{"type": "integer", "minimum": 1},
					"offset":      map[string]interface{}{"type": "integer", "minimum": 0},
					"multiline":   map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "rg",
			Description:        "Search file contents with ripgrep-style regex semantics using the workspace-bounded built-in search. Alias-friendly alternative to grep_search; if path is provided, it should be an absolute directory or file path under the workspace/git root. Use output_mode=implementation with symbol when the user asks to inspect, build, fix, continue, or edit an implementation, or asks for a function, class, method, or implementation body.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"pattern"},
				"properties": map[string]interface{}{
					"pattern":     map[string]interface{}{"type": "string"},
					"path":        map[string]interface{}{"type": "string", "description": "Absolute directory or file path to search. Convert repo-relative paths to absolute paths before calling this tool."},
					"glob":        map[string]interface{}{"type": "string"},
					"output_mode": map[string]interface{}{"type": "string", "enum": []string{"files_with_matches", "content", "count", "implementation"}, "description": "Use implementation to return enclosing implementation bodies for likely definition matches; implementation mode is allowed to return full broad results unless head_limit is provided."},
					"intent":      searchIntentSchema(),
					"symbol":      map[string]interface{}{"type": "string", "description": "Optional exact symbol name used with output_mode=implementation to prioritize definitions over call sites."},
					"-B":          map[string]interface{}{"type": "integer", "minimum": 0},
					"-A":          map[string]interface{}{"type": "integer", "minimum": 0},
					"-C":          map[string]interface{}{"type": "integer", "minimum": 0},
					"context":     map[string]interface{}{"type": "integer", "minimum": 0},
					"-n":          map[string]interface{}{"type": "boolean"},
					"-i":          map[string]interface{}{"type": "boolean"},
					"type":        map[string]interface{}{"type": "string"},
					"head_limit":  map[string]interface{}{"type": "integer", "minimum": 1},
					"offset":      map[string]interface{}{"type": "integer", "minimum": 0},
					"multiline":   map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "web_fetch",
			Description:        "Fetch a URL, convert it into readable text, and answer a prompt about it.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"url", "prompt"},
				"properties": map[string]interface{}{
					"url":    map[string]interface{}{"type": "string", "format": "uri"},
					"prompt": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "web_search",
			Description:        "Search the web for current information and return cited results.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"query":           map[string]interface{}{"type": "string", "minLength": 2},
					"allowed_domains": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"blocked_domains": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "todo_write",
			Description:        "Update the structured task list for the current session.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"todos"},
				"properties": map[string]interface{}{
					"todos": map[string]interface{}{
						"type": "array",
						"items": map[string]interface{}{
							"type":     "object",
							"required": []string{"content", "activeForm", "status"},
							"properties": map[string]interface{}{
								"content":    map[string]interface{}{"type": "string"},
								"activeForm": map[string]interface{}{"type": "string"},
								"status":     map[string]interface{}{"type": "string", "enum": []string{"pending", "in_progress", "completed"}},
							},
						},
					},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "skill",
			Description:        "Load a local skill definition and its instructions.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"skill"},
				"properties": map[string]interface{}{
					"skill": map[string]interface{}{"type": "string"},
					"args":  map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "agent",
			Description:        "Launch a specialized agent task and persist its handoff metadata.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"description", "prompt"},
				"properties": map[string]interface{}{
					"description":   map[string]interface{}{"type": "string"},
					"prompt":        map[string]interface{}{"type": "string"},
					"subagent_type": map[string]interface{}{"type": "string"},
					"name":          map[string]interface{}{"type": "string"},
					"model":         map[string]interface{}{"type": "string"},
					"provider":      map[string]interface{}{"type": "string", "description": "Override the LLM provider for this agent lane, such as openai, anthropic, xai, or dashscope."},
					"base_url":      map[string]interface{}{"type": "string", "description": "Override the API base URL for this agent lane."},
					"baseURL":       map[string]interface{}{"type": "string", "description": "Alias for base_url."},
					"responsibility": map[string]interface{}{
						"type":        "string",
						"description": "Optional route metadata for the agent lane responsibility.",
					},
					"privacy":                map[string]interface{}{"type": "string"},
					"model_entry_id":         map[string]interface{}{"type": "string"},
					"selected_by":            map[string]interface{}{"type": "string"},
					"selection_reason":       map[string]interface{}{"type": "string"},
					"required_capabilities":  map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"preferred_capabilities": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"capabilities":           map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"fallback_chain":         map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"isolate_workspace": map[string]interface{}{
						"type":        "boolean",
						"description": "Create a git worktree for this agent lane when possible.",
					},
					"workspace_dir": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "autonomous",
			Description:        "Start or inspect autonomous multi-agent cowork mode for a complete task.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"action": map[string]interface{}{"type": "string", "enum": []string{"start", "run", "status", "get", "show"}},
					"objective": map[string]interface{}{
						"type":        "string",
						"description": "The end-to-end task the autonomous cowork team should complete.",
					},
					"team_id": map[string]interface{}{"type": "string"},
					"cwd":     map[string]interface{}{"type": "string"},
					"model":   map[string]interface{}{"type": "string"},
					"provider": map[string]interface{}{
						"type":        "string",
						"description": "Default LLM provider for all autonomous lanes unless a lane overrides it.",
					},
					"base_url": map[string]interface{}{"type": "string", "description": "Default API base URL for all autonomous lanes unless a lane overrides it."},
					"baseURL":  map[string]interface{}{"type": "string", "description": "Alias for base_url."},
					"privacy":  map[string]interface{}{"type": "string", "description": "Default privacy routing hint for all autonomous lanes."},
					"lane_count": map[string]interface{}{
						"type":        "integer",
						"minimum":     1,
						"maximum":     5,
						"description": "Number of default coworker lanes to launch when lanes is omitted.",
					},
					"isolate_workspace": map[string]interface{}{
						"type":        "boolean",
						"description": "Create isolated worktrees for coworker lanes when possible.",
					},
					"wait":            map[string]interface{}{"type": "boolean"},
					"timeout_seconds": map[string]interface{}{"type": "integer", "minimum": 1},
					"lanes": map[string]interface{}{
						"type": "array",
						"items": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"name":           map[string]interface{}{"type": "string"},
								"description":    map[string]interface{}{"type": "string"},
								"prompt":         map[string]interface{}{"type": "string"},
								"subagent_type":  map[string]interface{}{"type": "string"},
								"model":          map[string]interface{}{"type": "string"},
								"provider":       map[string]interface{}{"type": "string"},
								"base_url":       map[string]interface{}{"type": "string"},
								"baseURL":        map[string]interface{}{"type": "string"},
								"responsibility": map[string]interface{}{"type": "string"},
								"privacy":        map[string]interface{}{"type": "string"},
								"complexity":     map[string]interface{}{"type": "string"},
								"required_capabilities": map[string]interface{}{
									"type":  "array",
									"items": map[string]interface{}{"type": "string"},
								},
								"preferred_capabilities": map[string]interface{}{
									"type":  "array",
									"items": map[string]interface{}{"type": "string"},
								},
								"has_image_input": map[string]interface{}{"type": "boolean"},
								"output_kind":     map[string]interface{}{"type": "string"},
								"tool_using":      map[string]interface{}{"type": "boolean"},
							},
							"additionalProperties": false,
						},
					},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "automation",
			Description:        "Run resumable roadmap-driven automation mode using planning phases and autonomous coworker teams.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"action":       map[string]interface{}{"type": "string", "enum": []string{"start", "run", "status", "get", "show", "continue", "next", "resume"}},
					"objective":    map[string]interface{}{"type": "string", "description": "Overall objective when ROADMAP.md is missing or as extra phase context."},
					"run_id":       map[string]interface{}{"type": "string"},
					"cwd":          map[string]interface{}{"type": "string"},
					"planning_dir": map[string]interface{}{"type": "string", "description": "Planning artifact directory. Defaults to .planning."},
					"from_phase":   map[string]interface{}{"type": "string"},
					"to_phase":     map[string]interface{}{"type": "string"},
					"only_phase":   map[string]interface{}{"type": "string"},
					"interactive":  map[string]interface{}{"type": "boolean", "description": "Allow the automation prompt to pause for user decisions."},
					"model":        map[string]interface{}{"type": "string"},
					"provider":     map[string]interface{}{"type": "string"},
					"base_url":     map[string]interface{}{"type": "string"},
					"baseURL":      map[string]interface{}{"type": "string"},
					"privacy":      map[string]interface{}{"type": "string"},
					"lane_count": map[string]interface{}{
						"type":        "integer",
						"minimum":     1,
						"maximum":     5,
						"description": "Number of default coworker lanes to launch for each phase.",
					},
					"isolate_workspace": map[string]interface{}{"type": "boolean"},
					"wait":              map[string]interface{}{"type": "boolean"},
					"timeout_seconds":   map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "railway",
			Description:        "Connect to Railway for deployment automation: generate MCP server config, use TasteCode-managed RAILWAY_API_TOKEN, connect BYO OAuth with PKCE, refresh tokens, read the user profile, and execute Railway GraphQL API calls.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"action": map[string]interface{}{
						"type":        "string",
						"description": "Railway action to run.",
						"enum":        []string{"mcp_config", "mcp_setup", "mcp", "begin_auth", "auth_url", "exchange_code", "refresh", "status", "me", "graphql", "clear_auth", "logout"},
					},
					"server_name":   map[string]interface{}{"type": "string", "description": "MCP server name to render for action=mcp_config. Defaults to railway-mcp-server."},
					"client_id":     map[string]interface{}{"type": "string", "description": "Railway OAuth app client ID. Defaults to RAILWAY_OAUTH_CLIENT_ID."},
					"client_secret": map[string]interface{}{"type": "string", "description": "Railway OAuth client secret for confidential apps. Native PKCE apps can omit this."},
					"redirect_uri":  map[string]interface{}{"type": "string", "description": "Registered Railway OAuth redirect URI. Defaults to RAILWAY_OAUTH_REDIRECT_URI or http://127.0.0.1:3000/callback."},
					"scopes":        map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"state":         map[string]interface{}{"type": "string"},
					"prompt":        map[string]interface{}{"type": "string"},
					"code":          map[string]interface{}{"type": "string", "description": "Authorization code returned by Railway."},
					"code_verifier": map[string]interface{}{"type": "string", "description": "PKCE verifier if exchanging without the pending auth file."},
					"query":         map[string]interface{}{"type": "string", "description": "Railway GraphQL query or mutation for action graphql."},
					"variables":     map[string]interface{}{"type": "object", "description": "Variables for the Railway GraphQL operation."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "video",
			Description:        "Plan short-form video production, load bundled video workflows, create .planning/video artifacts, and smart-reframe local videos to 9:16.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema:        videoToolInputSchema(),
		},
		{
			Name:               "voice",
			Description:        "Plan and execute production voice workflows: transcription, translation, TTS, voice cloning planning, dubbing, vocal isolation, and YouTube audio extraction.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema:        voiceToolInputSchema(),
		},
		{
			Name:               "tool_search",
			Description:        "Search for deferred or specialized tools by exact name or keywords.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"query":       map[string]interface{}{"type": "string"},
					"max_results": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "codebase_explore",
			Description:        "Build a structured, evidence-backed read-only map of the current codebase for a task or focus area before doing targeted file reads.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":       map[string]interface{}{"type": "string", "description": "Workspace root or subdirectory to explore. Must stay under the current workspace."},
					"root":      map[string]interface{}{"type": "string", "description": "Alias for cwd."},
					"objective": map[string]interface{}{"type": "string", "description": "The task, bug, or question the exploration should optimize for."},
					"focus": map[string]interface{}{
						"type":        "string",
						"enum":        []string{"all", "stack", "architecture", "quality", "risks", "entrypoints"},
						"description": "Optional exploration lens.",
					},
					"paths": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional repo-relative or absolute paths to scope the map.",
					},
					"max_files":        map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 50},
					"include_snippets": map[string]interface{}{"type": "boolean"},
					"refresh":          map[string]interface{}{"type": "boolean", "description": "Reserved for callers that want a fresh map; this tool is read-only."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "model_registry_status",
			Description:        "Inspect configured model providers, model entries, routing policy, and routing diagnostics.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":               map[string]interface{}{"type": "string"},
					"check_health":      map[string]interface{}{"type": "boolean"},
					"health_timeout_ms": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "model_route_preview",
			Description:        "Preview which configured model route would be selected for an agent responsibility without launching work.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":                    map[string]interface{}{"type": "string"},
					"responsibility":         map[string]interface{}{"type": "string"},
					"subagent_type":          map[string]interface{}{"type": "string"},
					"lane_name":              map[string]interface{}{"type": "string"},
					"description":            map[string]interface{}{"type": "string"},
					"prompt":                 map[string]interface{}{"type": "string"},
					"complexity":             map[string]interface{}{"type": "string"},
					"privacy":                map[string]interface{}{"type": "string", "description": "Optional privacy routing hint: local_only, allow_cloud, or cloud_preferred."},
					"tool_using":             map[string]interface{}{"type": "boolean"},
					"has_image_input":        map[string]interface{}{"type": "boolean"},
					"output_kind":            map[string]interface{}{"type": "string"},
					"required_capabilities":  map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"preferred_capabilities": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"model":                  map[string]interface{}{"type": "string"},
					"provider":               map[string]interface{}{"type": "string"},
					"base_url":               map[string]interface{}{"type": "string"},
					"baseURL":                map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_build",
			Description:        "Build the local code knowledge graph index for the workspace.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":  map[string]interface{}{"type": "string"},
					"root": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_update",
			Description:        "Refresh the local code knowledge graph only when it is missing, stale, or explicitly forced.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":   map[string]interface{}{"type": "string"},
					"root":  map[string]interface{}{"type": "string"},
					"force": map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_status",
			Description:        "Inspect whether the local code knowledge graph exists and whether it is stale.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":  map[string]interface{}{"type": "string"},
					"root": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_search",
			Description:        "Search the local code knowledge graph for files, packages, types, functions, methods, and tests.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"cwd":         map[string]interface{}{"type": "string"},
					"root":        map[string]interface{}{"type": "string"},
					"query":       map[string]interface{}{"type": "string"},
					"max_results": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_query",
			Description:        "Query graph relationships for a file or symbol, including callers, callees, imports, tests, and contained nodes.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"cwd":   map[string]interface{}{"type": "string"},
					"root":  map[string]interface{}{"type": "string"},
					"query": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_impact",
			Description:        "Compute impacted symbols, files, and tests from changed files or symbols.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":     map[string]interface{}{"type": "string"},
					"root":    map[string]interface{}{"type": "string"},
					"files":   map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"symbols": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"depth":   map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 5},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_review_context",
			Description:        "Build compact review context from changed files or symbols using graph impact analysis.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":       map[string]interface{}{"type": "string"},
					"root":      map[string]interface{}{"type": "string"},
					"files":     map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"symbols":   map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"depth":     map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 5},
					"max_files": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_related_context",
			Description:        "Find graph-ranked files and symbols related to a natural language task or code query.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"cwd":          map[string]interface{}{"type": "string"},
					"root":         map[string]interface{}{"type": "string"},
					"query":        map[string]interface{}{"type": "string"},
					"max_results":  map[string]interface{}{"type": "integer", "minimum": 1},
					"max_files":    map[string]interface{}{"type": "integer", "minimum": 1},
					"use_semantic": map[string]interface{}{"type": "boolean", "description": "When true, blend configured graph embeddings into related context if an embedding index exists."},
					"provider":     map[string]interface{}{"type": "string", "description": "Optional embedding provider override for semantic context."},
					"model":        map[string]interface{}{"type": "string", "description": "Optional embedding model override for semantic context."},
					"base_url":     map[string]interface{}{"type": "string"},
					"baseUrl":      map[string]interface{}{"type": "string"},
					"baseURL":      map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_architecture",
			Description:        "Summarize graph communities, language coverage, hub symbols, and likely entry points.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":             map[string]interface{}{"type": "string"},
					"root":            map[string]interface{}{"type": "string"},
					"max_communities": map[string]interface{}{"type": "integer", "minimum": 1},
					"max_hubs":        map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_embed",
			Description:        "Build optional node embeddings for semantic graph search. Supports local-hash and OpenAI-compatible embedding endpoints.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":        map[string]interface{}{"type": "string"},
					"root":       map[string]interface{}{"type": "string"},
					"provider":   map[string]interface{}{"type": "string", "description": "Supports local-hash and openai-compatible."},
					"model":      map[string]interface{}{"type": "string"},
					"base_url":   map[string]interface{}{"type": "string"},
					"baseUrl":    map[string]interface{}{"type": "string"},
					"baseURL":    map[string]interface{}{"type": "string"},
					"dimensions": map[string]interface{}{"type": "integer", "minimum": 16, "maximum": 1024},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_semantic_search",
			Description:        "Search optional local node embeddings. Use normal knowledge_graph_search when embeddings are not built.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"cwd":         map[string]interface{}{"type": "string"},
					"root":        map[string]interface{}{"type": "string"},
					"query":       map[string]interface{}{"type": "string"},
					"provider":    map[string]interface{}{"type": "string"},
					"model":       map[string]interface{}{"type": "string"},
					"base_url":    map[string]interface{}{"type": "string"},
					"baseUrl":     map[string]interface{}{"type": "string"},
					"baseURL":     map[string]interface{}{"type": "string"},
					"max_results": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_export",
			Description:        "Export bounded graph data for MCP/resource adapters or offline inspection.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":           map[string]interface{}{"type": "string"},
					"root":          map[string]interface{}{"type": "string"},
					"include_nodes": map[string]interface{}{"type": "boolean"},
					"include_edges": map[string]interface{}{"type": "boolean"},
					"max_nodes":     map[string]interface{}{"type": "integer", "minimum": 1},
					"max_edges":     map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_multi_search",
			Description:        "Search symbols and files across explicitly provided graph roots.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"roots", "query"},
				"properties": map[string]interface{}{
					"cwd":         map[string]interface{}{"type": "string"},
					"roots":       map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"query":       map[string]interface{}{"type": "string"},
					"max_results": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_mcp_manifest",
			Description:        "Describe TasteCode knowledge graph tools and resources for thin MCP adapters.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":  map[string]interface{}{"type": "string"},
					"root": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "notebook_edit",
			Description:        "Replace, insert, or delete a cell in a Jupyter notebook.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"notebook_path"},
				"properties": map[string]interface{}{
					"notebook_path": map[string]interface{}{"type": "string"},
					"cell_id":       map[string]interface{}{"type": "string"},
					"new_source":    map[string]interface{}{"type": "string"},
					"cell_type":     map[string]interface{}{"type": "string", "enum": []string{"code", "markdown"}},
					"edit_mode":     map[string]interface{}{"type": "string", "enum": []string{"replace", "insert", "delete"}},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "sleep",
			Description:        "Wait for a specified duration without holding a shell process.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"duration_ms"},
				"properties": map[string]interface{}{
					"duration_ms": map[string]interface{}{"type": "integer", "minimum": 0},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "send_user_message",
			Description:        "Send a message to the user.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"message", "status"},
				"properties": map[string]interface{}{
					"message":     map[string]interface{}{"type": "string"},
					"attachments": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"status":      map[string]interface{}{"type": "string", "enum": []string{"normal", "proactive"}},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "config",
			Description:        "Get or set Claude Code settings.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"setting"},
				"properties": map[string]interface{}{
					"setting": map[string]interface{}{"type": "string"},
					"value":   map[string]interface{}{"type": "string"}, // simplified — Rust uses union
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "enter_plan_mode",
			Description:        "Enable a worktree-local planning mode override and remember the previous local setting for ExitPlanMode.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":                 "object",
				"properties":           map[string]interface{}{},
				"additionalProperties": false,
			},
		},
		{
			Name:               "exit_plan_mode",
			Description:        "Restore or clear the worktree-local planning mode override created by EnterPlanMode.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":                 "object",
				"properties":           map[string]interface{}{},
				"additionalProperties": false,
			},
		},
		{
			Name:               "structured_output",
			Description:        "Return structured output in the requested format.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":                 "object",
				"additionalProperties": true,
			},
		},
		{
			Name:               "repl",
			Description:        "Execute code in a REPL-like subprocess.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"code", "language"},
				"properties": map[string]interface{}{
					"code":     map[string]interface{}{"type": "string"},
					"language": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "powershell",
			Description:        "Execute a PowerShell command and wait until it exits. Available on Windows builds; on macOS/Linux use bash instead.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"command"},
				"properties": map[string]interface{}{
					"command":           map[string]interface{}{"type": "string"},
					"description":       map[string]interface{}{"type": "string"},
					"run_in_background": map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "cmd",
			Description:        "Execute a Windows cmd.exe command and wait until it exits. Available on Windows builds for batch-file and legacy command workflows; prefer powershell for modern Windows shell work.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"command"},
				"properties": map[string]interface{}{
					"command":           map[string]interface{}{"type": "string"},
					"description":       map[string]interface{}{"type": "string"},
					"run_in_background": map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_status",
			Description:        "Inspect Windows-oriented runtime readiness, including current host OS, PowerShell/cmd availability, Windows Terminal helper commands, uvx, Go, MSVC cl, and Windows-MCP provider health when configured.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":                 "object",
				"properties":           map[string]interface{}{},
				"additionalProperties": false,
			},
		},
		{
			Name:               "macos_system_profiler",
			Description:        "Run macOS system_profiler for selected data types and return JSON output.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"data_types":      map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "system_profiler data types such as SPSoftwareDataType or SPHardwareDataType."},
					"detail_level":    map[string]interface{}{"type": "string", "enum": []string{"mini", "basic", "full"}},
					"timeout_seconds": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "macos_spotlight_search",
			Description:        "Search files on macOS with Spotlight metadata indexing, scoped to the workspace by default.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"query":           map[string]interface{}{"type": "string"},
					"path":            map[string]interface{}{"type": "string", "description": "Optional directory to search. Relative paths are resolved from the workspace."},
					"max_results":     map[string]interface{}{"type": "integer", "minimum": 1},
					"timeout_seconds": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "macos_app_list",
			Description:        "List installed macOS .app bundles from standard Applications directories.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"max_results": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "macos_open",
			Description:        "Open a file, directory, URL, or reveal a path in Finder on macOS.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"target"},
				"properties": map[string]interface{}{
					"target":          map[string]interface{}{"type": "string"},
					"app":             map[string]interface{}{"type": "string", "description": "Optional app name passed to open -a."},
					"reveal":          map[string]interface{}{"type": "boolean", "description": "Reveal the target in Finder instead of opening it."},
					"background":      map[string]interface{}{"type": "boolean", "description": "Do not bring the opened app to the foreground."},
					"timeout_seconds": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "macos_screen_record",
			Description:        "Record the macOS screen using the built-in screencapture command and save a .mov file.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"output_path":     map[string]interface{}{"type": "string", "description": "Output .mov path. Relative paths are resolved from the workspace. Defaults under .tastecode/recordings/."},
					"duration":        map[string]interface{}{"type": "integer", "minimum": 0, "maximum": 3600, "description": "Optional recording duration in seconds. When omitted, screencapture records until stopped by the user or timeout."},
					"display_id":      map[string]interface{}{"type": "integer", "minimum": 1, "description": "Optional display ID passed to screencapture -D."},
					"region":          map[string]interface{}{"type": "string", "description": "Optional capture rectangle x,y,width,height passed to screencapture -R."},
					"capture_cursor":  map[string]interface{}{"type": "boolean", "description": "Whether to include the cursor when supported. Defaults to screencapture behavior."},
					"open_after":      map[string]interface{}{"type": "boolean", "description": "Open the recording after it is saved."},
					"timeout_seconds": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "macos_vm_service_screenshot",
			Description:        "Capture a Flutter/Dart VM Service screenshot on macOS and save it as a .png file.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"vm_service_uri":  map[string]interface{}{"type": "string", "description": "Dart/Flutter VM Service URI, such as http://127.0.0.1:XXXXX/xxxx=/ or ws://127.0.0.1:XXXXX/xxxx=/ws."},
					"output_path":     map[string]interface{}{"type": "string", "description": "Output .png path. Relative paths are resolved from the workspace. Defaults under .tastecode/screenshots/."},
					"timeout_seconds": map[string]interface{}{"type": "integer", "minimum": 1},
					"open_after":      map[string]interface{}{"type": "boolean", "description": "Open the screenshot after it is saved."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "ask_user_question",
			Description:        "Ask the user a question and wait for their response.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"question"},
				"properties": map[string]interface{}{
					"question": map[string]interface{}{"type": "string"},
					"options":  map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "task_create",
			Description:        "Create a background task that runs in a separate subprocess.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"prompt"},
				"properties": map[string]interface{}{
					"prompt":      map[string]interface{}{"type": "string"},
					"description": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "run_task_packet",
			Description:        "Create a background task from a structured task packet.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"objective", "scope", "repo", "branch_policy", "acceptance_tests", "commit_policy", "reporting_contract", "escalation_policy"},
				"properties": map[string]interface{}{
					"objective":          map[string]interface{}{"type": "string"},
					"scope":              map[string]interface{}{"type": "string"},
					"repo":               map[string]interface{}{"type": "string"},
					"branch_policy":      map[string]interface{}{"type": "string"},
					"acceptance_tests":   map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"commit_policy":      map[string]interface{}{"type": "string"},
					"reporting_contract": map[string]interface{}{"type": "string"},
					"escalation_policy":  map[string]interface{}{"type": "string"},
					"responsibility":     map[string]interface{}{"type": "string"},
					"privacy":            map[string]interface{}{"type": "string"},
					"complexity":         map[string]interface{}{"type": "string"},
					"model":              map[string]interface{}{"type": "string"},
					"provider":           map[string]interface{}{"type": "string"},
					"base_url":           map[string]interface{}{"type": "string"},
					"baseURL":            map[string]interface{}{"type": "string"},
					"required_capabilities": map[string]interface{}{
						"type":  "array",
						"items": map[string]interface{}{"type": "string"},
					},
					"preferred_capabilities": map[string]interface{}{
						"type":  "array",
						"items": map[string]interface{}{"type": "string"},
					},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "task_get",
			Description:        "Get the status and details of a background task by ID.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"task_id"},
				"properties": map[string]interface{}{
					"task_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "task_list",
			Description:        "List all background tasks and their current status.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":                 "object",
				"properties":           map[string]interface{}{},
				"additionalProperties": false,
			},
		},
		{
			Name:               "task_stop",
			Description:        "Stop a running background task by ID.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"task_id"},
				"properties": map[string]interface{}{
					"task_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "task_update",
			Description:        "Send a message or update to a running background task.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"task_id", "message"},
				"properties": map[string]interface{}{
					"task_id": map[string]interface{}{"type": "string"},
					"message": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "task_output",
			Description:        "Retrieve the output produced by a background task.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"task_id"},
				"properties": map[string]interface{}{
					"task_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "worker_create",
			Description:        "Create a coding worker boot session with trust-gate and prompt-delivery guards.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"cwd"},
				"properties": map[string]interface{}{
					"cwd":                             map[string]interface{}{"type": "string"},
					"trusted_roots":                   map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"auto_recover_prompt_misdelivery": map[string]interface{}{"type": "boolean"},
					"description":                     map[string]interface{}{"type": "string"},
					"prompt":                          map[string]interface{}{"type": "string"},
					"responsibility":                  map[string]interface{}{"type": "string"},
					"privacy":                         map[string]interface{}{"type": "string"},
					"complexity":                      map[string]interface{}{"type": "string"},
					"model":                           map[string]interface{}{"type": "string"},
					"provider":                        map[string]interface{}{"type": "string"},
					"base_url":                        map[string]interface{}{"type": "string"},
					"baseURL":                         map[string]interface{}{"type": "string"},
					"required_capabilities":           map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"preferred_capabilities":          map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "worker_get",
			Description:        "Fetch the current worker boot state, last error, and event history.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"worker_id"},
				"properties": map[string]interface{}{
					"worker_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "worker_observe",
			Description:        "Feed a terminal snapshot into worker boot detection to resolve trust gates, ready handshakes, and prompt misdelivery.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"worker_id", "screen_text"},
				"properties": map[string]interface{}{
					"worker_id":   map[string]interface{}{"type": "string"},
					"screen_text": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "worker_resolve_trust",
			Description:        "Resolve a detected trust prompt so worker boot can continue.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"worker_id"},
				"properties": map[string]interface{}{
					"worker_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "worker_await_ready",
			Description:        "Return the current ready-handshake verdict for a coding worker.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"worker_id"},
				"properties": map[string]interface{}{
					"worker_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "worker_send_prompt",
			Description:        "Send a task prompt only after the worker reaches ready_for_prompt; can replay a recovered prompt.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"worker_id"},
				"properties": map[string]interface{}{
					"worker_id": map[string]interface{}{"type": "string"},
					"prompt":    map[string]interface{}{"type": "string"},
					"task_receipt": map[string]interface{}{
						"type":     "object",
						"required": []string{"repo", "task_kind", "source_surface", "objective_preview"},
						"properties": map[string]interface{}{
							"repo":               map[string]interface{}{"type": "string"},
							"task_kind":          map[string]interface{}{"type": "string"},
							"source_surface":     map[string]interface{}{"type": "string"},
							"expected_artifacts": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
							"objective_preview":  map[string]interface{}{"type": "string"},
							"route": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"responsibility":         map[string]interface{}{"type": "string"},
									"privacy":                map[string]interface{}{"type": "string"},
									"model_entry_id":         map[string]interface{}{"type": "string"},
									"selected_by":            map[string]interface{}{"type": "string"},
									"selection_reason":       map[string]interface{}{"type": "string"},
									"provider":               map[string]interface{}{"type": "string"},
									"model":                  map[string]interface{}{"type": "string"},
									"base_url":               map[string]interface{}{"type": "string"},
									"required_capabilities":  map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
									"preferred_capabilities": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
									"capabilities":           map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
									"fallback_chain":         map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
								},
								"additionalProperties": false,
							},
						},
						"additionalProperties": false,
					},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "worker_restart",
			Description:        "Restart worker boot state after a failed or stale startup.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"worker_id"},
				"properties": map[string]interface{}{
					"worker_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "worker_terminate",
			Description:        "Terminate a worker and mark the lane finished from the control plane.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"worker_id"},
				"properties": map[string]interface{}{
					"worker_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "worker_observe_completion",
			Description:        "Report session completion to the worker, classifying finish_reason into Finished or Failed (provider-degraded). Use after the opencode session completes to advance the worker to its terminal state.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"worker_id", "finish_reason", "tokens_output"},
				"properties": map[string]interface{}{
					"worker_id":     map[string]interface{}{"type": "string"},
					"finish_reason": map[string]interface{}{"type": "string"},
					"tokens_output": map[string]interface{}{"type": "integer", "minimum": 0},
				},
				"additionalProperties": false,
			},
		},

		{
			Name:               "work_ledger",
			Description:        "Query the durable work ledger for workforce lifecycle events or a reduced snapshot.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"action":         map[string]interface{}{"type": "string", "enum": []string{"events", "replay", "list", "snapshot", "status", "summary", "get", "show"}},
					"workspace_root": map[string]interface{}{"type": "string"},
					"workspace":      map[string]interface{}{"type": "string"},
					"cwd":            map[string]interface{}{"type": "string"},
					"team_id":        map[string]interface{}{"type": "string"},
					"agent_id":       map[string]interface{}{"type": "string"},
					"type":           map[string]interface{}{"type": "string"},
					"limit":          map[string]interface{}{"type": "integer", "minimum": 1},
					"snapshot":       map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "work_ledger_prune",
			Description:        "Prune the durable work ledger using safe retention constraints. Requires before and/or keep_last; dry_run previews without rewriting.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"workspace_root": map[string]interface{}{"type": "string"},
					"workspace":      map[string]interface{}{"type": "string"},
					"cwd":            map[string]interface{}{"type": "string"},
					"team_id":        map[string]interface{}{"type": "string"},
					"agent_id":       map[string]interface{}{"type": "string"},
					"type":           map[string]interface{}{"type": "string"},
					"before":         map[string]interface{}{"type": "string", "description": "RFC3339 timestamp; matching events before this time are eligible for pruning."},
					"keep_last":      map[string]interface{}{"type": "integer", "minimum": 0, "description": "Keep the newest N matching events even if they are before the cutoff."},
					"dry_run":        map[string]interface{}{"type": "boolean", "description": "Preview prune counts without rewriting the ledger."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "team_create",
			Description:        "Create a team of sub-agents for parallel task execution. When tasks is empty or omitted, creates lanes from .planning/ROADMAP.md (optionally filtered by phase). Before calling this tool, keep narration brief and do not list planned lane setup. After this tool returns, report only the returned user_report to the user; do not list agent IDs, merge policy, workspace mode, worktrees, or creation mechanics.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{},
				"properties": map[string]interface{}{
					"name":         map[string]interface{}{"type": "string", "description": "Optional team name. If omitted, a name is generated from the first task."},
					"planning_dir": map[string]interface{}{"type": "string", "description": "Optional .planning directory. Defaults to cwd/.planning when tasks are omitted."},
					"cwd":          map[string]interface{}{"type": "string", "description": "Workspace root used to resolve planning_dir and launch planning-derived lanes."},
					"phase":        map[string]interface{}{"type": "string", "description": "Optional roadmap phase number or title filter for planning-derived lanes."},
					"tasks":        teamCreateLaneArraySchema("Task lanes to launch. Each item can reference task_id or provide prompt/description/instructions."),
					"agents":       teamCreateLaneArraySchema("Alias for tasks; direct agent lane definitions to launch in this team."),
					"lanes":        teamCreateLaneArraySchema("Alias for tasks; direct coworker lane definitions to launch in this team."),
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "team_delete",
			Description:        "Delete a team, cancel its running agents, stop orchestration, and remove managed worktrees.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"team_id"},
				"properties": map[string]interface{}{
					"team_id":            map[string]interface{}{"type": "string"},
					"delete_agent_files": map[string]interface{}{"type": "boolean", "description": "Also delete persisted agent output, manifest, session, and conversation files for this team."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "team_orchestrate",
			Description:        "Start or retry the built-in team orchestrator for an existing team after agents finish.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"team_id"},
				"properties": map[string]interface{}{
					"team_id":       map[string]interface{}{"type": "string"},
					"workspace_dir": map[string]interface{}{"type": "string", "description": "Workspace root used for managed worktree merges and post-merge verification. Defaults to the previous orchestration workspace or current process cwd."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "team_cleanup",
			Description:        "Remove managed team-agent worktrees and optionally delete persisted agent files without deleting the team record.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"team_id"},
				"properties": map[string]interface{}{
					"team_id":            map[string]interface{}{"type": "string"},
					"delete_agent_files": map[string]interface{}{"type": "boolean", "description": "Also delete persisted agent output, manifest, session, and conversation files for this team."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "team_list",
			Description:        "List teams and aggregate status for their parallel agent lanes.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":                 "object",
				"properties":           map[string]interface{}{},
				"additionalProperties": false,
			},
		},
		{
			Name:               "team_get",
			Description:        "Get a team and aggregate status for its parallel agent lanes. Returns bounded summaries by default; full agent conversations and detailed results are opt-in and capped.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"team_id"},
				"properties": map[string]interface{}{
					"team_id":                     map[string]interface{}{"type": "string"},
					"include_full_conversation":   map[string]interface{}{"type": "boolean", "description": "Opt in to full agent conversation lines. Defaults to false; output is capped."},
					"include_result_detail":       map[string]interface{}{"type": "boolean", "description": "Opt in to detailed agent results. Defaults to false; output is capped."},
					"max_result_detail_chars":     map[string]interface{}{"type": "integer", "minimum": 1},
					"max_full_conversation_lines": map[string]interface{}{"type": "integer", "minimum": 1},
					"max_lane_events":             map[string]interface{}{"type": "integer", "minimum": 1},
					"max_orchestration_events":    map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "cron_create",
			Description:        "Create a scheduled recurring task.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"schedule", "prompt"},
				"properties": map[string]interface{}{
					"schedule":    map[string]interface{}{"type": "string"},
					"prompt":      map[string]interface{}{"type": "string"},
					"description": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "cron_delete",
			Description:        "Delete a scheduled recurring task by ID.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"cron_id"},
				"properties": map[string]interface{}{
					"cron_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "cron_list",
			Description:        "List all scheduled recurring tasks.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":                 "object",
				"properties":           map[string]interface{}{},
				"additionalProperties": false,
			},
		},
		{
			Name:               "lsp",
			Description:        "Query Language Server Protocol for code intelligence (symbols, references, diagnostics).",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"action"},
				"properties": map[string]interface{}{
					"action":    map[string]interface{}{"type": "string", "enum": []string{"symbols", "references", "diagnostics", "definition", "hover"}},
					"path":      map[string]interface{}{"type": "string"},
					"line":      map[string]interface{}{"type": "integer", "minimum": 0},
					"character": map[string]interface{}{"type": "integer", "minimum": 0},
					"query":     map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "list_mcp_resources",
			Description:        "List available resources from connected MCP servers.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"server": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "read_mcp_resource",
			Description:        "Read a specific resource from an MCP server by URI.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"uri"},
				"properties": map[string]interface{}{
					"server": map[string]interface{}{"type": "string"},
					"uri":    map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "mcp_auth",
			Description:        "Authenticate with an MCP server that requires OAuth or credentials.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"server"},
				"properties": map[string]interface{}{
					"server":       map[string]interface{}{"type": "string"},
					"action":       map[string]interface{}{"type": "string", "enum": []string{"status", "begin", "login", "exchange", "clear", "logout"}},
					"code":         map[string]interface{}{"type": "string", "description": "OAuth authorization code returned to the callback URL. Required for action=exchange."},
					"redirect_uri": map[string]interface{}{"type": "string", "description": "Optional loopback redirect URI override for action=begin."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "remote_trigger",
			Description:        "Trigger a remote action or webhook endpoint.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"url"},
				"properties": map[string]interface{}{
					"url":     map[string]interface{}{"type": "string"},
					"method":  map[string]interface{}{"type": "string", "enum": []string{"GET", "POST", "PUT", "DELETE"}},
					"headers": map[string]interface{}{"type": "object"},
					"body":    map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "mcp",
			Description:        "Execute a tool provided by a connected MCP server. Use tool \"__list_tools\" to discover a server's tools.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"server", "tool"},
				"properties": map[string]interface{}{
					"server":    map[string]interface{}{"type": "string"},
					"tool":      map[string]interface{}{"type": "string"},
					"arguments": map[string]interface{}{"type": "object", "additionalProperties": true},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "testing_permission",
			Description:        "Test-only tool for verifying permission enforcement behavior.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"action"},
				"properties": map[string]interface{}{
					"action": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},

		{
			Name:               "browser_start",
			Description:        "Start a headless Chrome/Chromium browser session for web page control.",
			RequiredPermission: PermissionDangerFull,
			InputSchema:        map[string]interface{}{"type": "object", "properties": map[string]interface{}{"headless": map[string]interface{}{"type": "boolean"}, "url": map[string]interface{}{"type": "string"}, "viewport": map[string]interface{}{"type": "object"}}, "additionalProperties": false},
		},
		{Name: "browser_navigate", Description: "Navigate an active browser session to an http(s) URL and return a page observation.", RequiredPermission: PermissionDangerFull, InputSchema: map[string]interface{}{"type": "object", "required": []string{"url"}, "properties": map[string]interface{}{"session_id": map[string]interface{}{"type": "string"}, "url": map[string]interface{}{"type": "string"}, "timeout_ms": map[string]interface{}{"type": "integer", "minimum": 1}}, "additionalProperties": false}},
		{Name: "browser_snapshot", Description: "Return the current browser page title, URL, visible text, links, buttons, and inputs.", RequiredPermission: PermissionReadOnly, InputSchema: map[string]interface{}{"type": "object", "properties": map[string]interface{}{"session_id": map[string]interface{}{"type": "string"}, "include_html": map[string]interface{}{"type": "boolean"}, "max_text_chars": map[string]interface{}{"type": "integer", "minimum": 1}}, "additionalProperties": false}},
		{Name: "browser_screenshot", Description: "Capture a browser screenshot and save it under .tastecode/browser in the workspace.", RequiredPermission: PermissionWorkspaceWrite, InputSchema: map[string]interface{}{"type": "object", "properties": map[string]interface{}{"session_id": map[string]interface{}{"type": "string"}, "full_page": map[string]interface{}{"type": "boolean"}}, "additionalProperties": false}},
		{Name: "browser_click", Description: "Click an element in the browser by CSS selector or visible text, then return a page observation.", RequiredPermission: PermissionDangerFull, InputSchema: map[string]interface{}{"type": "object", "properties": map[string]interface{}{"session_id": map[string]interface{}{"type": "string"}, "selector": map[string]interface{}{"type": "string"}, "text": map[string]interface{}{"type": "string"}}, "additionalProperties": false}},
		{Name: "browser_type", Description: "Type text into a non-password browser input selected by CSS selector.", RequiredPermission: PermissionDangerFull, InputSchema: map[string]interface{}{"type": "object", "required": []string{"selector", "text"}, "properties": map[string]interface{}{"session_id": map[string]interface{}{"type": "string"}, "selector": map[string]interface{}{"type": "string"}, "text": map[string]interface{}{"type": "string"}, "clear": map[string]interface{}{"type": "boolean"}}, "additionalProperties": false}},
		{Name: "browser_press", Description: "Send a keyboard key press to the active browser page.", RequiredPermission: PermissionDangerFull, InputSchema: map[string]interface{}{"type": "object", "required": []string{"key"}, "properties": map[string]interface{}{"session_id": map[string]interface{}{"type": "string"}, "key": map[string]interface{}{"type": "string"}}, "additionalProperties": false}},
		{Name: "browser_close", Description: "Close a browser automation session and remove its temporary profile.", RequiredPermission: PermissionWorkspaceWrite, InputSchema: map[string]interface{}{"type": "object", "properties": map[string]interface{}{"session_id": map[string]interface{}{"type": "string"}}, "additionalProperties": false}},
	}
}

func searchIntentSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "string",
		"enum": []string{
			string(SearchIntentCode),
			string(SearchIntentDocs),
			string(SearchIntentTests),
			string(SearchIntentSessions),
			string(SearchIntentLogs),
			string(SearchIntentGenerated),
			string(SearchIntentAll),
		},
		"description": "Search intent. Defaults to code, which excludes sessions, logs, generated files, build outputs, and dependency folders.",
	}
}

// teamCreateLaneArraySchema implements the team create lane array schema operation.
func teamCreateLaneArraySchema(description string) map[string]interface{} {
	return map[string]interface{}{
		"type":        "array",
		"description": description,
		"items": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"task_id":       map[string]interface{}{"type": "string"},
				"taskId":        map[string]interface{}{"type": "string"},
				"id":            map[string]interface{}{"type": "string"},
				"prompt":        map[string]interface{}{"type": "string"},
				"instructions":  map[string]interface{}{"type": "string"},
				"goal":          map[string]interface{}{"type": "string"},
				"objective":     map[string]interface{}{"type": "string"},
				"task":          map[string]interface{}{"type": "string"},
				"description":   map[string]interface{}{"type": "string"},
				"subagent_type": map[string]interface{}{"type": "string"},
				"subagentType":  map[string]interface{}{"type": "string"},
				"type":          map[string]interface{}{"type": "string"},
				"name":          map[string]interface{}{"type": "string"},
				"agent_name":    map[string]interface{}{"type": "string"},
				"agentName":     map[string]interface{}{"type": "string"},
				"model":         map[string]interface{}{"type": "string"},
				"provider":      map[string]interface{}{"type": "string"},
				"base_url":      map[string]interface{}{"type": "string"},
				"baseURL":       map[string]interface{}{"type": "string"},
				"openAIAPI":     map[string]interface{}{"type": "string"},
				"openaiAPI":     map[string]interface{}{"type": "string"},
				"openai_api":    map[string]interface{}{"type": "string"},
				"api":           map[string]interface{}{"type": "string"},
				"auth":          map[string]interface{}{"type": "string"},
				"authMode":      map[string]interface{}{"type": "string"},
				"auth_mode":     map[string]interface{}{"type": "string"},
				"oauthProvider": map[string]interface{}{"type": "string"},
				"oauth_provider": map[string]interface{}{
					"type": "string",
				},
				"oauthTokenEnv":   map[string]interface{}{"type": "string"},
				"oauth_token_env": map[string]interface{}{"type": "string"},
				"oauthTokenPath":  map[string]interface{}{"type": "string"},
				"oauth_token_path": map[string]interface{}{
					"type": "string",
				},
				"responsibility": map[string]interface{}{
					"type":        "string",
					"description": "Optional routing responsibility such as research, plan, architecture, implement, qa, review, debug, summary, docs, or multimodal.",
				},
				"role":       map[string]interface{}{"type": "string"},
				"complexity": map[string]interface{}{"type": "string"},
				"privacy":    map[string]interface{}{"type": "string"},
				"merge_policy": map[string]interface{}{
					"type":        "string",
					"enum":        []string{"none", "auto", "required"},
					"description": "Controls coordinator merge behavior: none summarizes only, auto merges only when the branch has meaningful changes, required must merge or coordination fails.",
				},
				"mergePolicy": map[string]interface{}{
					"type": "string",
					"enum": []string{"none", "auto", "required"},
				},
				"required_capabilities":  map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				"preferred_capabilities": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				"has_image_input":        map[string]interface{}{"type": "boolean"},
				"hasImageInput":          map[string]interface{}{"type": "boolean"},
				"output_kind":            map[string]interface{}{"type": "string"},
				"outputKind":             map[string]interface{}{"type": "string"},
				"tool_using":             map[string]interface{}{"type": "boolean"},
				"toolUsing":              map[string]interface{}{"type": "boolean"},
				"isolate_workspace": map[string]interface{}{
					"type":        "boolean",
					"description": "Override workspace isolation for this lane.",
				},
				"isolateWorkspace": map[string]interface{}{"type": "boolean"},
				"workspace_dir":    map[string]interface{}{"type": "string"},
				"workspaceDir":     map[string]interface{}{"type": "string"},
				"cwd":              map[string]interface{}{"type": "string"},
			},
			"additionalProperties": false,
		},
	}
}

// mvpToolSpecsByName returns a map of tool name to spec for fast lookup.
func mvpToolSpecsByName() map[string]ToolSpec {
	ensureMVPToolSpecCache()
	m := make(map[string]ToolSpec, len(mvpToolSpecCache.byName))
	for name, spec := range mvpToolSpecCache.byName {
		m[name] = spec
	}
	return m
}

// isMVPToolName implements the is mvp tool name operation.
func isMVPToolName(name string) bool {
	ensureMVPToolSpecCache()
	_, ok := mvpToolSpecCache.byName[name]
	return ok
}

// ensureMVPToolSpecCache implements the ensure mvp tool spec cache operation.
func ensureMVPToolSpecCache() {
	mvpToolSpecCache.once.Do(func() {
		specs := mvpToolSpecs()
		byName := make(map[string]ToolSpec, len(specs))
		for _, spec := range specs {
			byName[spec.Name] = spec
		}
		mvpToolSpecCache.byName = byName
	})
}

// --- Tool search output types ---

// ToolSearchMatch represents a single match from tool search.
type ToolSearchMatch struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Score       float64 `json:"score"`
}

// ToolSearchOutput is the result of a tool search query.
type ToolSearchOutput struct {
	Matches            []ToolSearchMatch `json:"matches"`
	Query              string            `json:"query"`
	NormalizedQuery    string            `json:"normalized_query"`
	TotalDeferredTools int               `json:"total_deferred_tools"`
}

// NormalizeToolSearchQuery normalizes a search query for keyword matching.
func NormalizeToolSearchQuery(query string) string {
	normalized := strings.ToLower(strings.TrimSpace(query))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	return normalized
}

// canonicalToolToken normalizes a tool name or search term by stripping non-alphanumeric
// characters and removing trailing "tool" suffix — matching Rust's canonical_tool_token().
func canonicalToolToken(value string) string {
	var buf []rune
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			buf = append(buf, toLowerRune(ch))
		}
	}
	canonical := string(buf)
	// Remove trailing "tool" suffix
	if len(canonical) > 4 {
		stripped := canonical[:len(canonical)-4]
		if strings.HasSuffix(canonical, "tool") {
			canonical = stripped
		}
	}
	return canonical
}

// toLowerRune implements the to lower rune operation.
func toLowerRune(ch rune) rune {
	if ch >= 'A' && ch <= 'Z' {
		return ch + ('a' - 'A')
	}
	return ch
}

// normalizeDescriptionForSearch normalizes a description for search by splitting on
// common token separators and converting each term to canonical form.
func normalizeDescriptionForSearch(desc string) string {
	var canonical []string
	for _, term := range toolSearchTokens(desc) {
		if c := canonicalToolToken(term); c != "" {
			canonical = append(canonical, c)
		}
	}
	return strings.Join(canonical, " ")
}

// toolSearchTokens implements the tool search tokens operation.
func toolSearchTokens(value string) []string {
	return strings.FieldsFunc(strings.TrimSpace(value), func(ch rune) bool {
		switch ch {
		case ' ', '\t', '\n', '\r', ',', '.', ':', ';', '(', ')', '[', ']', '{', '}', '"', '\'', '`', '/', '\\', '|':
			return true
		default:
			return false
		}
	})
}

// canonicalToolSearchTokens implements the canonical tool search tokens operation.
func canonicalToolSearchTokens(value string) []string {
	rawTokens := toolSearchTokens(value)
	tokens := make([]string, 0, len(rawTokens))
	for _, token := range rawTokens {
		if canonical := canonicalToolToken(token); canonical != "" {
			tokens = append(tokens, canonical)
		}
	}
	return tokens
}

// toolSearchTokenMatches implements the tool search token matches operation.
func toolSearchTokenMatches(tokens []string, canonicalTerm string) bool {
	if canonicalTerm == "" {
		return false
	}
	for _, token := range tokens {
		if token == canonicalTerm || strings.HasPrefix(token, canonicalTerm) {
			return true
		}
	}
	return false
}

// toolSearchTermScore implements the tool search term score operation.
func toolSearchTermScore(term string, spec SearchableToolSpec) int {
	canonicalTerm := canonicalToolToken(term)
	if canonicalTerm == "" {
		return 0
	}

	name := strings.ToLower(spec.Name)
	canonicalName := canonicalToolToken(spec.Name)
	nameTokens := canonicalToolSearchTokens(strings.ReplaceAll(spec.Name, "_", " "))
	descTokens := canonicalToolSearchTokens(spec.Description)

	score := 0
	if name == term {
		score += 8
	}
	if canonicalName == canonicalTerm {
		score += 12
	}
	if toolSearchTokenMatches(nameTokens, canonicalTerm) {
		score += 4
	}
	if toolSearchTokenMatches(descTokens, canonicalTerm) {
		score += 5
	}
	return score
}

// searchToolSpecs searches tool specs using keyword scoring from the Rust implementation.
func searchToolSpecs(query string, maxResults int, specs []SearchableToolSpec) []ToolSearchMatch {
	lowered := strings.ToLower(strings.TrimSpace(query))

	// Handle "select:" prefix — direct tool selection by comma-separated names
	if sel, ok := strings.CutPrefix(lowered, "select:"); ok {
		var matches []ToolSearchMatch
		count := 0
		for _, part := range strings.Split(sel, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			wanted := canonicalToolToken(part)
			for _, spec := range specs {
				if canonicalToolToken(spec.Name) == wanted {
					matches = append(matches, ToolSearchMatch{
						Name:        spec.Name,
						Description: spec.Description,
						Score:       100.0, // Highest possible — exact selection
					})
					count++
					if count >= maxResults {
						return matches
					}
					break
				}
			}
		}
		return matches
	}

	// Parse required (+term) and optional terms
	var required, optional []string
	for _, term := range strings.Fields(lowered) {
		if rest, ok := strings.CutPrefix(term, "+"); ok && len(rest) > 0 {
			required = append(required, rest)
		}
		if !strings.HasPrefix(term, "+") {
			optional = append(optional, term)
		}
	}
	terms := optional
	if len(required) > 0 {
		terms = make([]string, 0, len(required)+len(optional))
		terms = append(terms, required...)
		terms = append(terms, optional...)
	}
	if len(required) == 0 && len(terms) > 1 {
		required = append(required, terms...)
	}

	type scored struct {
		spec  SearchableToolSpec
		score int
	}

	var candidates []scored
	for _, spec := range specs {
		// Required terms must all match the tool name or description tokens.
		if len(required) > 0 {
			skip := false
			for _, term := range required {
				if toolSearchTermScore(term, spec) == 0 {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
		}

		score := 0
		for _, term := range terms {
			score += toolSearchTermScore(term, spec)
		}

		if score == 0 && len(lowered) > 0 {
			continue
		}
		candidates = append(candidates, scored{spec, score})
	}

	// Sort by score descending, then by name ascending for stable ordering
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score == candidates[j].score {
			return candidates[i].spec.Name < candidates[j].spec.Name
		}
		return candidates[i].score > candidates[j].score
	})

	if len(candidates) > maxResults {
		candidates = candidates[:maxResults]
	}

	matches := make([]ToolSearchMatch, 0, len(candidates))
	for _, c := range candidates {
		matches = append(matches, ToolSearchMatch{
			Name:        c.spec.Name,
			Description: c.spec.Description,
			Score:       float64(c.score),
		})
	}

	return matches
}
