// Worker tool handlers: worker_create / worker_get / worker_observe / worker_restart / worker_terminate / worker_send_prompt / worker_observe_completion implementing the full coding worker lifecycle.
package runtime

import (
	"encoding/json"
	"fmt"
)

// --- Worker tool handlers ---

func handleWorkerCreate(input string) (string, error) {
	var params struct {
		Cwd               string   `json:"cwd"`
		TrustedRoots      []string `json:"trusted_roots,omitempty"`
		AutoRecoverPrompt bool     `json:"auto_recover_prompt_misdelivery,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_create input: %w", err)
	}
	if params.Cwd == "" {
		return "", fmt.Errorf("worker_create requires cwd")
	}
	worker := defaultWorkerRegistry.Create(params.Cwd, params.TrustedRoots, params.AutoRecoverPrompt)
	return toJSON(worker)
}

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
