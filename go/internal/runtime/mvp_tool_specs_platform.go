// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

func mvpPlatformPrimaryToolSpecs() []ToolSpec {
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
	}
}

func mvpPlatformSecondaryToolSpecs() []ToolSpec {
	return []ToolSpec{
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
	}
}
