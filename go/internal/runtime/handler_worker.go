// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Worker tool handlers: worker_create / worker_get / worker_observe / worker_restart / worker_terminate / worker_send_prompt / worker_observe_completion implementing the full coding worker lifecycle.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/modelrouting"
)

// --- Worker tool handlers ---

type workerCreateParams struct {
	Cwd               string   `json:"cwd"`
	TrustedRoots      []string `json:"trusted_roots,omitempty"`
	AutoRecoverPrompt bool     `json:"auto_recover_prompt_misdelivery,omitempty"`

	Description           string   `json:"description,omitempty"`
	Prompt                string   `json:"prompt,omitempty"`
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

// handleWorkerCreate implements the handle worker create operation.
func handleWorkerCreate(input string) (string, error) {
	var params workerCreateParams
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_create input: %w", err)
	}
	if params.Cwd == "" {
		return "", fmt.Errorf("worker_create requires cwd")
	}
	if strings.TrimSpace(params.BaseURL) == "" {
		params.BaseURL = params.BaseURLCamel
	}
	route, err := resolveWorkerModelRoute(params)
	if err != nil {
		return "", err
	}
	worker := defaultWorkerRegistry.CreateWithRoute(params.Cwd, params.TrustedRoots, params.AutoRecoverPrompt, route)
	return toJSON(worker)
}

// handleWorkerGet implements the handle worker get operation.
func handleWorkerGet(input string) (string, error) {
	var params struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_get input: %w", err)
	}
	if params.WorkerID == "" {
		return "", fmt.Errorf("worker_get requires worker_id")
	}
	worker, err := defaultWorkerRegistry.Get(params.WorkerID)
	if err != nil {
		return "", err
	}
	return toJSON(worker)
}

// resolveWorkerModelRoute implements the resolve worker model route operation.
func resolveWorkerModelRoute(params workerCreateParams) (*WorkerModelRoute, error) {
	cfg, err := config.LoadFromDir(params.Cwd)
	if err != nil {
		return nil, fmt.Errorf("worker route skipped: load config: %w", err)
	}
	explicit := strings.TrimSpace(params.Model) != "" ||
		strings.TrimSpace(params.Provider) != "" ||
		strings.TrimSpace(params.BaseURL) != ""
	if !cfg.FeatureConfig.AgentModelRouting.Enabled && !explicit {
		return nil, nil
	}
	decision, err := modelrouting.Resolve(cfg, modelrouting.RouteRequest{
		Responsibility: modelrouting.NormalizeResponsibility(params.Responsibility),
		Description:    params.Description,
		Prompt:         params.Prompt,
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
		return nil, fmt.Errorf("worker route failed: %w", err)
	}
	return workerModelRouteFromDecision(decision), nil
}

// workerModelRouteFromDecision implements the worker model route from decision operation.
func workerModelRouteFromDecision(decision modelrouting.RouteDecision) *WorkerModelRoute {
	route := &WorkerModelRoute{
		RequiredCapabilities:  capabilityStrings(decision.RequiredCapabilities),
		PreferredCapabilities: capabilityStrings(decision.PreferredCapabilities),
		Capabilities:          capabilityStrings(decision.Capabilities),
		FallbackChain:         append([]string(nil), decision.FallbackChain...),
	}
	set := func(value string) *string {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}
		return &value
	}
	route.Responsibility = set(string(decision.Responsibility))
	route.Privacy = set(string(decision.Privacy))
	route.ModelEntryID = set(decision.ModelEntryID)
	route.SelectedBy = set(decision.SelectedBy)
	route.SelectionReason = set(decision.SelectionReason)
	route.Provider = set(decision.Provider)
	route.Model = set(decision.Model)
	route.BaseURL = set(decision.BaseURL)
	return route
}

// handleWorkerObserve implements the handle worker observe operation.
func handleWorkerObserve(input string) (string, error) {
	var params struct {
		WorkerID   string `json:"worker_id"`
		ScreenText string `json:"screen_text"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_observe input: %w", err)
	}
	if params.WorkerID == "" || params.ScreenText == "" {
		return "", fmt.Errorf("worker_observe requires worker_id and screen_text")
	}
	worker, err := defaultWorkerRegistry.Observe(params.WorkerID, params.ScreenText)
	if err != nil {
		return "", err
	}
	return toJSON(worker)
}

// handleWorkerResolveTrust implements the handle worker resolve trust operation.
func handleWorkerResolveTrust(input string) (string, error) {
	var params struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_resolve_trust input: %w", err)
	}
	if params.WorkerID == "" {
		return "", fmt.Errorf("worker_resolve_trust requires worker_id")
	}
	worker, err := defaultWorkerRegistry.ResolveTrust(params.WorkerID)
	if err != nil {
		return "", err
	}
	return toJSON(worker)
}

// handleWorkerAwaitReady implements the handle worker await ready operation.
func handleWorkerAwaitReady(input string) (string, error) {
	var params struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_await_ready input: %w", err)
	}
	if params.WorkerID == "" {
		return "", fmt.Errorf("worker_await_ready requires worker_id")
	}
	snapshot, err := defaultWorkerRegistry.AwaitReady(params.WorkerID)
	if err != nil {
		return "", err
	}
	return toJSON(snapshot)
}

// handleWorkerSendPrompt implements the handle worker send prompt operation.
func handleWorkerSendPrompt(input string) (string, error) {
	var params struct {
		WorkerID    string             `json:"worker_id"`
		Prompt      string             `json:"prompt,omitempty"`
		TaskReceipt *WorkerTaskReceipt `json:"task_receipt,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_send_prompt input: %w", err)
	}
	if params.WorkerID == "" {
		return "", fmt.Errorf("worker_send_prompt requires worker_id")
	}
	var prompt *string
	if params.Prompt != "" {
		prompt = &params.Prompt
	}
	worker, err := defaultWorkerRegistry.SendPrompt(params.WorkerID, prompt, params.TaskReceipt)
	if err != nil {
		return "", err
	}
	return toJSON(worker)
}

// handleWorkerRestart implements the handle worker restart operation.
func handleWorkerRestart(input string) (string, error) {
	var params struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_restart input: %w", err)
	}
	if params.WorkerID == "" {
		return "", fmt.Errorf("worker_restart requires worker_id")
	}
	worker, err := defaultWorkerRegistry.Restart(params.WorkerID)
	if err != nil {
		return "", err
	}
	return toJSON(worker)
}

// handleWorkerTerminate implements the handle worker terminate operation.
func handleWorkerTerminate(input string) (string, error) {
	var params struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_terminate input: %w", err)
	}
	if params.WorkerID == "" {
		return "", fmt.Errorf("worker_terminate requires worker_id")
	}
	worker, err := defaultWorkerRegistry.Terminate(params.WorkerID)
	if err != nil {
		return "", err
	}
	return toJSON(worker)
}

// handleWorkerObserveCompletion implements the handle worker observe completion operation.
func handleWorkerObserveCompletion(input string) (string, error) {
	var params struct {
		WorkerID     string `json:"worker_id"`
		FinishReason string `json:"finish_reason"`
		TokensOutput int    `json:"tokens_output"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_observe_completion input: %w", err)
	}
	if params.WorkerID == "" || params.FinishReason == "" {
		return "", fmt.Errorf("worker_observe_completion requires worker_id and finish_reason")
	}
	if params.TokensOutput < 0 {
		return "", fmt.Errorf("worker_observe_completion requires non-negative tokens_output")
	}
	worker, err := defaultWorkerRegistry.ObserveCompletion(params.WorkerID, params.FinishReason, uint64(params.TokensOutput))
	if err != nil {
		return "", err
	}
	return toJSON(worker)
}
