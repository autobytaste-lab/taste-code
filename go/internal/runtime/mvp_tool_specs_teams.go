// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

func mvpTeamIntegrationToolSpecs() []ToolSpec {
	return []ToolSpec{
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
