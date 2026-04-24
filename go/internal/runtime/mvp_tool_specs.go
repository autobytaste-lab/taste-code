package runtime

import (
	"strings"
)

// mvpToolSpecs returns all built-in MVP tool specifications.
func mvpToolSpecs() []ToolSpec {
	return []ToolSpec{
		{
			Name:               "bash",
			Description:        "Execute a shell command in the current workspace.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"command"},
				"properties": map[string]interface{}{
					"command":                   map[string]interface{}{"type": "string"},
					"timeout":                   map[string]interface{}{"type": "integer", "minimum": 1},
					"description":               map[string]interface{}{"type": "string"},
					"run_in_background":         map[string]interface{}{"type": "boolean"},
					"dangerouslyDisableSandbox": map[string]interface{}{"type": "boolean"},
					"namespaceRestrictions":     map[string]interface{}{"type": "boolean"},
					"isolateNetwork":            map[string]interface{}{"type": "boolean"},
					"filesystemMode":            map[string]interface{}{"type": "string", "enum": []string{"off", "workspace-only", "allow-list"}},
					"allowedMounts":             map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "read_file",
			Description:        "Read a text file from the workspace.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"path"},
				"properties": map[string]interface{}{
					"path":   map[string]interface{}{"type": "string"},
					"offset": map[string]interface{}{"type": "integer", "minimum": 0},
					"limit":  map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "write_file",
			Description:        "Write a text file in the workspace.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"path", "content"},
				"properties": map[string]interface{}{
					"path":    map[string]interface{}{"type": "string"},
					"content": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "edit_file",
			Description:        "Replace text in a workspace file.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"path", "old_string", "new_string"},
				"properties": map[string]interface{}{
					"path":       map[string]interface{}{"type": "string"},
					"old_string": map[string]interface{}{"type": "string"},
					"new_string": map[string]interface{}{"type": "string"},
					"replace_all": map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "glob_search",
			Description:        "Find files by glob pattern.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"pattern"},
				"properties": map[string]interface{}{
					"pattern": map[string]interface{}{"type": "string"},
					"path":    map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "grep_search",
			Description:        "Search file contents with a regex pattern.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"pattern"},
				"properties": map[string]interface{}{
					"pattern":       map[string]interface{}{"type": "string"},
					"path":          map[string]interface{}{"type": "string"},
					"glob":          map[string]interface{}{"type": "string"},
					"output_mode":   map[string]interface{}{"type": "string"},
					"-B":            map[string]interface{}{"type": "integer", "minimum": 0},
					"-A":            map[string]interface{}{"type": "integer", "minimum": 0},
					"-C":            map[string]interface{}{"type": "integer", "minimum": 0},
					"context":       map[string]interface{}{"type": "integer", "minimum": 0},
					"-n":            map[string]interface{}{"type": "boolean"},
					"-i":            map[string]interface{}{"type": "boolean"},
					"type":          map[string]interface{}{"type": "string"},
					"head_limit":    map[string]interface{}{"type": "integer", "minimum": 1},
					"offset":        map[string]interface{}{"type": "integer", "minimum": 0},
					"multiline":     map[string]interface{}{"type": "boolean"},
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
						"type":  "array",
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
				},
				"additionalProperties": false,
			},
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
					"code":       map[string]interface{}{"type": "string"},
					"language":   map[string]interface{}{"type": "string"},
					"timeout_ms": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "powershell",
			Description:        "Execute a PowerShell command with optional timeout.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"command"},
				"properties": map[string]interface{}{
					"command":          map[string]interface{}{"type": "string"},
					"timeout":          map[string]interface{}{"type": "integer", "minimum": 1},
					"description":      map[string]interface{}{"type": "string"},
					"run_in_background": map[string]interface{}{"type": "boolean"},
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
					"cwd":                          map[string]interface{}{"type": "string"},
					"trusted_roots":                map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"auto_recover_prompt_misdelivery": map[string]interface{}{"type": "boolean"},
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
					"worker_id": map[string]interface{}{"type": "string"},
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
							"repo":                map[string]interface{}{"type": "string"},
							"task_kind":           map[string]interface{}{"type": "string"},
							"source_surface":      map[string]interface{}{"type": "string"},
							"expected_artifacts":  map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
							"objective_preview":   map[string]interface{}{"type": "string"},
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
					"worker_id":   map[string]interface{}{"type": "string"},
					"finish_reason": map[string]interface{}{"type": "string"},
					"tokens_output": map[string]interface{}{"type": "integer", "minimum": 0},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "team_create",
			Description:        "Create a team of sub-agents for parallel task execution.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"name", "tasks"},
				"properties": map[string]interface{}{
					"name": map[string]interface{}{"type": "string"},
					"tasks": map[string]interface{}{
						"type":  "array",
						"items": map[string]interface{}{
							"type":     "object",
							"required": []string{"prompt"},
							"properties": map[string]interface{}{
								"prompt":      map[string]interface{}{"type": "string"},
								"description": map[string]interface{}{"type": "string"},
							},
						},
					},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "team_delete",
			Description:        "Delete a team and stop all its running tasks.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"team_id"},
				"properties": map[string]interface{}{
					"team_id": map[string]interface{}{"type": "string"},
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
				"type":                 "object",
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
					"server": map[string]interface{}{"type": "string"},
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
			Description:        "Execute a tool provided by a connected MCP server.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"server", "tool"},
				"properties": map[string]interface{}{
					"server":    map[string]interface{}{"type": "string"},
					"tool":      map[string]interface{}{"type": "string"},
					"arguments": map[string]interface{}{"type": "object"},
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
	}
}

// mvpToolSpecsByName returns a map of tool name to spec for fast lookup.
func mvpToolSpecsByName() map[string]ToolSpec {
	specs := mvpToolSpecs()
	m := make(map[string]ToolSpec, len(specs))
	for _, s := range specs {
		m[s.Name] = s
	}
	return m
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

// searchToolSpecs searches tool specs using keyword scoring from the Rust implementation.
func searchToolSpecs(query string, maxResults int, specs []SearchableToolSpec) []ToolSearchMatch {
	queryWords := strings.Fields(NormalizeToolSearchQuery(query))
	if len(queryWords) == 0 {
		return nil
	}

	type scored struct {
		spec  SearchableToolSpec
		score float64
	}

	var candidates []scored
	for _, spec := range specs {
		score := keywordSearchScore(queryWords, spec.Name, spec.Description)
		if score > 0 {
			candidates = append(candidates, scored{spec, score})
		}
	}

	// Sort by score descending (simple insertion sort for small slices)
	for i := 1; i < len(candidates); i++ {
		key := candidates[i]
		j := i - 1
		for j >= 0 && candidates[j].score < key.score {
			candidates[j+1] = candidates[j]
			j--
		}
		candidates[j+1] = key
	}

	if len(candidates) > maxResults {
		candidates = candidates[:maxResults]
	}

	matches := make([]ToolSearchMatch, 0, len(candidates))
	for _, c := range candidates {
		matches = append(matches, ToolSearchMatch{
			Name:        c.spec.Name,
			Description: c.spec.Description,
			Score:       c.score,
		})
	}

	return matches
}

// keywordSearchScore implements the Rust tool search scoring algorithm.
func keywordSearchScore(queryWords []string, name string, description string) float64 {
	normalizedName := strings.ToLower(strings.ReplaceAll(name, "-", "_"))
	normalizedDesc := strings.ToLower(description)
	var score float64
	for _, word := range queryWords {
		switch {
		case normalizedName == word:
			// Exact tool name match (highest weight: 10.0)
			score += 10.0
		case strings.HasPrefix(normalizedName, word):
			// Tool name starts with the query word (weight: 5.0)
			score += 5.0
		default:
			if strings.Contains(normalizedName, word) {
				// Query word is a substring of tool name (weight: 3.0)
				score += 3.0
			}
		}
		// Tool name contains the query word as a component separated by _ or -
		for _, sep := range []string{"_", "-"} {
			parts := strings.Split(normalizedName, sep)
			for _, part := range parts {
				if part == word {
					score += 4.0
				}
			}
		}
		// Description contains the query word (weight: 1.0)
		if strings.Contains(normalizedDesc, word) {
			score += 1.0
		}
	}
	return score
}
