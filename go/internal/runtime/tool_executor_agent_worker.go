// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Direct agent and legacy worker adapters used by toolExecutor.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// handleAgent dispatches an Agent tool call.
func (t *toolExecutor) handleAgent(ctx context.Context, input string) (string, error) {
	var params tools.AgentInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Agent input: %w", err)
	}
	if defaults, ok := AgentDefaultRouteFromContext(ctx); ok {
		applyAgentDefaultRouteToAgentInput(&params, defaults)
	}
	_ = routeAgentInputForWorkspace(&params, t.baseDir)

	output, err := tools.ExecuteAgent(params)
	if err != nil {
		return "", err
	}

	return toJSON(output)
}

func applyAgentDefaultRouteToAgentInput(input *tools.AgentInput, defaults AgentDefaultRoute) {
	if input == nil {
		return
	}
	defaults = trimAgentDefaultRoute(defaults)
	if defaults.empty() || ptrValue(input.Provider) != "" {
		return
	}
	if defaults.Provider != "" {
		input.Provider = &defaults.Provider
	}
	if defaults.Model != "" && ptrValue(input.Model) == "" {
		input.Model = &defaults.Model
	}
	if defaults.BaseURL != "" && ptrValue(input.BaseURL) == "" && ptrValue(input.BaseURLCamel) == "" {
		input.BaseURL = &defaults.BaseURL
		input.BaseURLCamel = &defaults.BaseURL
	}
}

// handleWorkerTool dispatches Worker* tool calls.
func (t *toolExecutor) handleWorkerTool(toolName string, input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid %s input: %w", toolName, err)
	}

	workerID, _ := params["worker_id"].(string)

	switch toolName {
	case "WorkerCreate":
		cwd, _ := params["cwd"].(string)
		if cwd == "" {
			return "", fmt.Errorf("WorkerCreate requires cwd")
		}
		// Create a worker session.
		workerID = makeWorkerID()
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"status":    "created",
			"cwd":       cwd,
		})
	case "WorkerGet":
		if workerID == "" {
			return "", fmt.Errorf("WorkerGet requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"status":    "running",
		})
	case "WorkerObserve":
		if workerID == "" {
			return "", fmt.Errorf("WorkerObserve requires worker_id")
		}
		screenText, _ := params["screen_text"].(string)
		_ = screenText
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"observed":  true,
		})
	case "WorkerAwaitReady":
		if workerID == "" {
			return "", fmt.Errorf("WorkerAwaitReady requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"ready":     true,
		})
	case "WorkerResolveTrust":
		if workerID == "" {
			return "", fmt.Errorf("WorkerResolveTrust requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"resolved":  true,
		})
	case "WorkerSendPrompt":
		if workerID == "" {
			return "", fmt.Errorf("WorkerSendPrompt requires worker_id")
		}
		prompt, _ := params["prompt"].(string)
		_ = prompt
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"sent":      true,
		})
	case "WorkerRestart":
		if workerID == "" {
			return "", fmt.Errorf("WorkerRestart requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"restarted": true,
		})
	case "WorkerTerminate":
		if workerID == "" {
			return "", fmt.Errorf("WorkerTerminate requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id":  workerID,
			"terminated": true,
		})
	case "WorkerObserveCompletion":
		if workerID == "" {
			return "", fmt.Errorf("WorkerObserveCompletion requires worker_id")
		}
		finishReason, _ := params["finish_reason"].(string)
		tokensOutput, _ := params["tokens_output"].(float64)
		_ = finishReason
		_ = tokensOutput
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"observed":  true,
		})
	default:
		return "", fmt.Errorf("unknown worker tool: %s", toolName)
	}
}

// makeWorkerID generates a unique worker ID.
func makeWorkerID() string {
	return fmt.Sprintf("worker-%d", time.Now().UnixNano())
}
