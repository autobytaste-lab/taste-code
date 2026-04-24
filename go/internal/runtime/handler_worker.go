package runtime

import (
	"encoding/json"
	"fmt"
)

// --- Worker tool handlers (stub implementations) ---

func handleWorkerCreate(input string) (string, error) {
	var params struct {
		Cwd                 string   `json:"cwd"`
		TrustedRoots        []string `json:"trusted_roots,omitempty"`
		AutoRecoverPrompt   bool     `json:"auto_recover_prompt_misdelivery,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_create input: %w", err)
	}
	if params.Cwd == "" {
		return "", fmt.Errorf("worker_create requires cwd")
	}
	// TODO: wire up real worker creation
	id := "worker-0"
	result, _ := toJSON(map[string]interface{}{
		"worker_id": id,
		"status":    "created",
	})
	return result, nil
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
	// TODO: wire up real worker state
	result, _ := toJSON(map[string]interface{}{
		"worker_id":      params.WorkerID,
		"status":         "created",
		"last_error":     nil,
		"event_history":  []interface{}{},
	})
	return result, nil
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
	// TODO: wire up real worker boot detection
	result, _ := toJSON(map[string]interface{}{
		"status":  "analyzed",
	})
	return result, nil
}

func handleWorkerResolveTrust(input string) (string, error) {
	var params struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_resolve_trust input: %w", err)
	}
	result, _ := toJSON(map[string]interface{}{
		"status":  "trust_resolved",
	})
	return result, nil
}

func handleWorkerAwaitReady(input string) (string, error) {
	var params struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_await_ready input: %w", err)
	}
	result, _ := toJSON(map[string]interface{}{
		"verdict":  "not_yet",
	})
	return result, nil
}

func handleWorkerSendPrompt(input string) (string, error) {
	var params struct {
		WorkerID   string `json:"worker_id"`
		Prompt     string `json:"prompt,omitempty"`
		TaskReceipt *struct {
			Repo                string   `json:"repo"`
			TaskKind            string   `json:"task_kind"`
			SourceSurface       string   `json:"source_surface"`
			ExpectedArtifacts  []string `json:"expected_artifacts,omitempty"`
			ObjectivePreview   string   `json:"objective_preview"`
		} `json:"task_receipt,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_send_prompt input: %w", err)
	}
	result, _ := toJSON(map[string]interface{}{
		"status":  "prompt_sent",
	})
	return result, nil
}

func handleWorkerRestart(input string) (string, error) {
	var params struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_restart input: %w", err)
	}
	result, _ := toJSON(map[string]interface{}{
		"status":  "restarted",
	})
	return result, nil
}

func handleWorkerTerminate(input string) (string, error) {
	var params struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_terminate input: %w", err)
	}
	result, _ := toJSON(map[string]interface{}{
		"status":  "terminated",
	})
	return result, nil
}

func handleWorkerObserveCompletion(input string) (string, error) {
	var params struct {
		WorkerID    string `json:"worker_id"`
		FinishReason string `json:"finish_reason"`
		TokensOutput int    `json:"tokens_output"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid worker_observe_completion input: %w", err)
	}
	result, _ := toJSON(map[string]interface{}{
		"status":  "completed",
	})
	return result, nil
}
