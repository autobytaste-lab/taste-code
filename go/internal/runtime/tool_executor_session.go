// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Session utility, notebook, configuration, and plan-mode adapters used by toolExecutor.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/tools/notebook"
)

// handleSkill dispatches a Skill tool call.
func (t *toolExecutor) handleSkill(input string) (string, error) {
	var params tools.SkillInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Skill input: %w", err)
	}

	output, err := tools.ExecuteSkill(params)
	if err != nil {
		return "", err
	}

	return toJSON(output)
}

// handleToolSearch dispatches a ToolSearch tool call.
func (t *toolExecutor) handleToolSearch(input string) (string, error) {
	var params struct {
		Query      string `json:"query"`
		MaxResults int    `json:"max_results,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid ToolSearch input: %w", err)
	}

	if params.MaxResults == 0 {
		params.MaxResults = 5
	}

	// Return the list of available tools matching the query.
	availableTools := filterHostCompatibleToolNames([]string{
		"read_file", "write_file", "edit_file", "glob_search", "grep_search", "rg",
		"bash", "web_fetch", "web_search", "lsp", "TodoWrite", "Skill",
		"ToolSearch", "NotebookEdit", "Sleep", "Brief", "Config",
		"EnterPlanMode", "ExitPlanMode", "StructuredOutput", "REPL",
		"PowerShell", "Agent", "WorkerCreate", "WorkerGet", "WorkerObserve",
		"WorkerAwaitReady", "WorkerResolveTrust", "WorkerSendPrompt",
		"WorkerRestart", "WorkerTerminate", "WorkerObserveCompletion",
	})

	lowered := strings.ToLower(params.Query)
	var matches []string
	for _, tool := range availableTools {
		if strings.Contains(strings.ToLower(tool), lowered) {
			matches = append(matches, tool)
		}
	}

	if len(matches) > params.MaxResults {
		matches = matches[:params.MaxResults]
	}

	return toJSON(map[string]interface{}{
		"query":   params.Query,
		"results": matches,
	})
}

// handleNotebookEdit dispatches a NotebookEdit tool call.
func (t *toolExecutor) handleNotebookEdit(input string) (string, error) {
	var params struct {
		NotebookPath string `json:"notebook_path"`
		CellID       string `json:"cell_id,omitempty"`
		CellType     string `json:"cell_type,omitempty"`
		EditMode     string `json:"edit_mode,omitempty"`
		NewSource    string `json:"new_source,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid NotebookEdit input: %w", err)
	}

	if params.NotebookPath == "" {
		return "", fmt.Errorf("notebook_path is required")
	}

	// Delegate to the notebook edit tool.
	nbInput := notebook.NotebookEditInput{
		NotebookPath: params.NotebookPath,
	}
	if params.CellID != "" {
		nbInput.CellID = &params.CellID
	}
	if params.CellType != "" {
		nbInput.CellType = &params.CellType
	}
	if params.EditMode != "" {
		nbInput.EditMode = &params.EditMode
	}
	if params.NewSource != "" {
		nbInput.NewSource = &params.NewSource
	}
	output, err := notebook.ExecuteNotebookEdit(nbInput)
	if err != nil {
		return "", fmt.Errorf("notebook edit failed: %w", err)
	}

	return toJSON(output)
}

// handleSleep dispatches a Sleep tool call.
const maxSleepDurationMs = 60_000 // 1 minute max, matching Rust's MAX_SLEEP_DURATION_MS

// toolExecutor.handleSleep implements the handle sleep operation for the toolExecutor receiver.
func (t *toolExecutor) handleSleep(input string) (string, error) {
	var params struct {
		DurationMs uint64 `json:"duration_ms"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Sleep input: %w", err)
	}

	if params.DurationMs > maxSleepDurationMs {
		return "", fmt.Errorf("duration_ms %d exceeds maximum allowed sleep of %dms", params.DurationMs, maxSleepDurationMs)
	}

	time.Sleep(time.Duration(params.DurationMs) * time.Millisecond)

	return toJSON(map[string]interface{}{
		"duration_ms": params.DurationMs,
		"message":     fmt.Sprintf("Slept for %dms", params.DurationMs),
	})
}

// handleBrief dispatches a Brief (SendUserMessage) tool call.
func (t *toolExecutor) handleBrief(input string) (string, error) {
	var params struct {
		Message     string   `json:"message"`
		Status      string   `json:"status,omitempty"`
		Attachments []string `json:"attachments,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Brief input: %w", err)
	}

	if strings.TrimSpace(params.Message) == "" {
		return "", fmt.Errorf("message must not be empty")
	}

	if params.Status == "" {
		params.Status = "normal"
	}

	// Resolve attachments.
	type resolvedAttachment struct {
		Path    string `json:"path"`
		Size    int64  `json:"size"`
		IsImage bool   `json:"is_image"`
	}
	var resolved []resolvedAttachment
	for _, p := range params.Attachments {
		info, err := os.Stat(p)
		if err != nil {
			continue // skip unresolvable attachments
		}
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(p), "."))
		isImage := ext == "png" || ext == "jpg" || ext == "jpeg" || ext == "gif" || ext == "webp" || ext == "bmp" || ext == "svg"
		resolved = append(resolved, resolvedAttachment{
			Path:    p,
			Size:    info.Size(),
			IsImage: isImage,
		})
	}

	return toJSON(map[string]interface{}{
		"message":     params.Message,
		"status":      params.Status,
		"attachments": resolved,
		"sent_at":     time.Now().UTC().Format(time.RFC3339),
	})
}

// handleConfig dispatches a Config tool call.
func (t *toolExecutor) handleConfig(input string) (string, error) {
	var params struct {
		Setting string      `json:"setting"`
		Value   interface{} `json:"value,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Config input: %w", err)
	}

	if strings.TrimSpace(params.Setting) == "" {
		return "", fmt.Errorf("setting must not be empty")
	}

	// Supported settings (matching Rust's supported_config_setting).
	supportedSettings := map[string]bool{
		"verbose": true,
		"model":   true,
		"theme":   true,
	}

	if !supportedSettings[params.Setting] {
		return toJSON(map[string]interface{}{
			"success": false,
			"error":   fmt.Sprintf("Unknown setting: \"%s\"", params.Setting),
		})
	}

	// For now, return a simple get/set response.
	if params.Value != nil {
		return toJSON(map[string]interface{}{
			"success":   true,
			"operation": "set",
			"setting":   params.Setting,
			"value":     params.Value,
		})
	}

	return toJSON(map[string]interface{}{
		"success":   true,
		"operation": "get",
		"setting":   params.Setting,
		"value":     nil,
	})
}

// handleEnterPlanMode dispatches an EnterPlanMode tool call.
func (t *toolExecutor) handleEnterPlanMode() (string, error) {
	current := config.PermissionWorkspaceWrite
	if cfg, err := config.LoadFromDir(t.baseDir); err == nil && cfg.FeatureConfig.PermissionMode != nil {
		current = *cfg.FeatureConfig.PermissionMode
	}
	state, err := config.SetPlanModeInSettings(t.baseDir, true, current)
	if err != nil {
		return "", err
	}
	return toJSON(map[string]interface{}{
		"success":                  true,
		"operation":                "enter",
		"changed":                  state.Changed,
		"active":                   state.Enabled,
		"managed":                  true,
		"permission_mode":          PermissionReadOnly,
		"previous_permission_mode": runtimePermissionModeFromConfigState(state.PreviousPermissionMode),
		"settings_path":            state.SettingsPath,
		"message":                  "Enabled worktree-local plan mode override.",
	})
}

// handleExitPlanMode dispatches an ExitPlanMode tool call.
func (t *toolExecutor) handleExitPlanMode() (string, error) {
	current := config.PermissionWorkspaceWrite
	if cfg, err := config.LoadFromDir(t.baseDir); err == nil && cfg.FeatureConfig.PermissionMode != nil {
		current = *cfg.FeatureConfig.PermissionMode
	}
	state, err := config.SetPlanModeInSettings(t.baseDir, false, current)
	if err != nil {
		return "", err
	}
	return toJSON(map[string]interface{}{
		"success":         true,
		"operation":       "exit",
		"changed":         state.Changed,
		"active":          state.Enabled,
		"managed":         true,
		"permission_mode": runtimePermissionModeFromConfig(state.ActivePermissionMode),
		"settings_path":   state.SettingsPath,
		"message":         "Cleared worktree-local plan mode override.",
	})
}

// runtimePermissionModeFromConfig implements the runtime permission mode from config operation.
func runtimePermissionModeFromConfig(mode config.PermissionMode) PermissionMode {
	switch mode {
	case config.PermissionReadOnly:
		return PermissionReadOnly
	case config.PermissionDangerFullAccess:
		return PermissionDangerFull
	default:
		return PermissionWorkspaceWrite
	}
}

// runtimePermissionModeFromConfigState implements the runtime permission mode from config
// state operation.
func runtimePermissionModeFromConfigState(mode *config.PermissionMode) PermissionMode {
	if mode == nil {
		return ""
	}
	return runtimePermissionModeFromConfig(*mode)
}

// handleStructuredOutput dispatches a StructuredOutput tool call.
func (t *toolExecutor) handleStructuredOutput(input string) (string, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(input), &payload); err != nil {
		return "", fmt.Errorf("invalid StructuredOutput input: %w", err)
	}

	if len(payload) == 0 {
		return "", fmt.Errorf("structured output payload must not be empty")
	}

	return toJSON(map[string]interface{}{
		"data":              "Structured output provided successfully",
		"structured_output": payload,
	})
}
