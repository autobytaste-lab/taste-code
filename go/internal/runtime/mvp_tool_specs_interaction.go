// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

func mvpInteractionPrimaryToolSpecs() []ToolSpec {
	return []ToolSpec{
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
	}
}

func mvpInteractionQuestionToolSpecs() []ToolSpec {
	return []ToolSpec{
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
	}
}
