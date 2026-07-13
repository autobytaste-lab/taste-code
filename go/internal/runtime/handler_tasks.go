// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Built-in task lifecycle and task-packet routing handlers.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/modelrouting"
)

// handleTaskCreateBuiltin handles task creation.
func handleTaskCreateBuiltin(input string) (string, error) {
	var params struct {
		Prompt      string `json:"prompt"`
		Description string `json:"description,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Prompt = input
	}
	if params.Prompt == "" {
		return "", fmt.Errorf("task_create requires a prompt")
	}
	task := defaultTaskRegistry.Create(params.Prompt, params.Description)
	return toJSON(task)
}

// handleTaskGetBuiltin gets a task by ID.
func handleTaskGetBuiltin(input string) (string, error) {
	var params struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.TaskID = input
	}
	if params.TaskID == "" {
		return "", fmt.Errorf("task_get requires task_id")
	}
	task := defaultTaskRegistry.Get(params.TaskID)
	if task == nil {
		return "", fmt.Errorf("task not found: %s", params.TaskID)
	}
	return toJSON(task)
}

// handleTaskListBuiltin lists all tasks.
func handleTaskListBuiltin() (string, error) {
	tasks := defaultTaskRegistry.List(nil)
	return toJSON(map[string]interface{}{
		"tasks": tasks,
		"count": len(tasks),
	})
}

// handleTaskStopBuiltin stops a running task.
func handleTaskStopBuiltin(input string) (string, error) {
	var params struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TaskID == "" {
		return "", fmt.Errorf("task_stop requires task_id")
	}
	task, err := defaultTaskRegistry.Stop(params.TaskID)
	if err != nil {
		return "", err
	}
	return toJSON(task)
}

// handleTaskUpdateBuiltin sends a message to a running task.
func handleTaskUpdateBuiltin(input string) (string, error) {
	var params struct {
		TaskID  string `json:"task_id"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TaskID == "" || params.Message == "" {
		return "", fmt.Errorf("task_update requires task_id and message")
	}
	task, err := defaultTaskRegistry.Update(params.TaskID, params.Message)
	if err != nil {
		return "", err
	}
	return toJSON(task)
}

// handleTaskOutputBuiltin retrieves task output.
func handleTaskOutputBuiltin(input string) (string, error) {
	var params struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.TaskID == "" {
		return "", fmt.Errorf("task_output requires task_id")
	}
	output, err := defaultTaskRegistry.Output(params.TaskID)
	if err != nil {
		return "", err
	}
	return toJSON(map[string]interface{}{"task_id": params.TaskID, "output": output})
}

// handleRunTaskPacketBuiltin handles structured task packet creation.
func handleRunTaskPacketBuiltin(input string) (string, error) {
	var params struct {
		Objective             string   `json:"objective"`
		Scope                 string   `json:"scope"`
		Repo                  string   `json:"repo,omitempty"`
		Cwd                   string   `json:"cwd,omitempty"`
		Responsibility        string   `json:"responsibility,omitempty"`
		Privacy               string   `json:"privacy,omitempty"`
		Complexity            string   `json:"complexity,omitempty"`
		Model                 string   `json:"model,omitempty"`
		Provider              string   `json:"provider,omitempty"`
		BaseURL               string   `json:"base_url,omitempty"`
		BaseURLCamel          string   `json:"baseURL,omitempty"`
		RequiredCapabilities  []string `json:"required_capabilities,omitempty"`
		PreferredCapabilities []string `json:"preferred_capabilities,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid run_task_packet input: %w", err)
	}
	if params.Objective == "" || params.Scope == "" {
		return "", fmt.Errorf("run_task_packet requires objective and scope")
	}
	if strings.TrimSpace(params.BaseURL) == "" {
		params.BaseURL = params.BaseURLCamel
	}
	route, err := resolveTaskPacketRoute(taskPacketRouteInput{
		Objective:             params.Objective,
		Scope:                 params.Scope,
		Repo:                  params.Repo,
		Cwd:                   params.Cwd,
		Responsibility:        params.Responsibility,
		Privacy:               params.Privacy,
		Complexity:            params.Complexity,
		Model:                 params.Model,
		Provider:              params.Provider,
		BaseURL:               params.BaseURL,
		RequiredCapabilities:  params.RequiredCapabilities,
		PreferredCapabilities: params.PreferredCapabilities,
	})
	if err != nil {
		return "", err
	}
	task, err := defaultTaskRegistry.CreateFromPacketWithRoute(params.Objective, params.Scope, route)
	if err != nil {
		return "", err
	}
	return toJSON(task)
}

type taskPacketRouteInput struct {
	Objective             string
	Scope                 string
	Repo                  string
	Cwd                   string
	Responsibility        string
	Privacy               string
	MergePolicy           string
	Complexity            string
	Model                 string
	Provider              string
	BaseURL               string
	RequiredCapabilities  []string
	PreferredCapabilities []string
}

// resolveTaskPacketRoute implements the resolve task packet route operation.
func resolveTaskPacketRoute(params taskPacketRouteInput) (map[string]interface{}, error) {
	workspaceDir := strings.TrimSpace(firstNonEmpty(params.Cwd, params.Repo))
	if workspaceDir == "" {
		var err error
		workspaceDir, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("task packet route failed: get cwd: %w", err)
		}
	}
	if st, err := os.Stat(workspaceDir); err != nil || !st.IsDir() {
		if cwd, err := os.Getwd(); err == nil {
			workspaceDir = cwd
		}
	}
	cfg, err := config.LoadFromDir(workspaceDir)
	if err != nil {
		return nil, fmt.Errorf("task packet route failed: load config: %w", err)
	}
	explicit := strings.TrimSpace(params.Model) != "" ||
		strings.TrimSpace(params.Provider) != "" ||
		strings.TrimSpace(params.BaseURL) != ""
	if !cfg.FeatureConfig.AgentModelRouting.Enabled && !explicit {
		return nil, nil
	}
	decision, err := modelrouting.Resolve(cfg, modelrouting.RouteRequest{
		Responsibility: modelrouting.NormalizeResponsibility(params.Responsibility),
		Description:    params.Scope,
		Prompt:         params.Objective,
		Complexity:     params.Complexity,
		Privacy:        modelrouting.NormalizePrivacyHint(params.Privacy),
		ToolUsing:      true,
		Required:       parseRouteCapabilities(params.RequiredCapabilities),
		Preferred:      parseRouteCapabilities(params.PreferredCapabilities),
		Explicit: modelrouting.ExplicitModelOverride{
			Provider: params.Provider,
			Model:    params.Model,
			BaseURL:  params.BaseURL,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("task packet route failed: %w", err)
	}
	return routeDecisionOutput(decision), nil
}
