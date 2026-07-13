// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

func mvpTaskWorkerToolSpecs() []ToolSpec {
	return []ToolSpec{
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
	}
}
