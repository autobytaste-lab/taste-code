// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Runtime-backed agent progress, activity, usage, and failure event persistence.
package runtime

import (
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

// logRuntimeAgentProgressEvent implements the log runtime agent progress event operation.
func logRuntimeAgentProgressEvent(agentID string, event types.AssistantEvent, streamedChars int) {
	switch event.Type {
	case types.EventMessageStart, types.EventPromptProcessing, types.EventPromptProcessingDone, types.EventToolUse, types.EventToolResult, types.EventMessageStop, types.EventAutoCompaction, "error":
	default:
		if !event.IsText() {
			return
		}
	}
	args := []any{
		"agent_id", agentID,
		"event_type", event.Type,
		"streamed_chars", streamedChars,
	}
	if strings.TrimSpace(event.ToolName) != "" {
		args = append(args, "tool_name", event.ToolName)
	}
	if event.IsError {
		args = append(args, "is_error", true)
	}
	if event.IsText() {
		args = append(args, "text_delta_chars", len(event.TextDelta))
	}
	logger.Default().Debug("runtime agent progress event", args...)
}

// updateAgentUsageFromEvent accumulates provider token usage for this child-agent
// run and persists the latest total into the manifest for live team status.
func updateAgentUsageFromEvent(manifest *tools.AgentOutput, total *types.TokenUsage, event types.AssistantEvent) {
	if manifest == nil || total == nil || event.Type != types.EventUsage || event.Usage == nil {
		return
	}
	usage := *event.Usage
	total.InputTokens += usage.InputTokens
	total.OutputTokens += usage.OutputTokens
	total.CacheReadInput += usage.CacheReadInput
	total.CacheCreation += usage.CacheCreation
	if usage.TotalTokens > 0 {
		total.TotalTokens += usage.TotalTokens
	} else {
		total.TotalTokens += usage.InputTokens + usage.OutputTokens + usage.CacheReadInput + usage.CacheCreation
	}
	persistAgentUsage(manifest, *total)
}

func persistAgentUsage(manifest *tools.AgentOutput, usage types.TokenUsage) {
	if manifest == nil {
		return
	}
	latest := latestAgentManifestForUpdate(manifest)
	latest.Usage = &usage
	manifest.Usage = &usage
	manifest.HeartbeatAt = latest.HeartbeatAt
	manifest.LaneEvents = append([]tools.LaneEvent(nil), latest.LaneEvents...)
	if err := tools.SaveAgentManifest(latest); err != nil {
		logger.Default().Debug("runtime agent usage save failed",
			"agent_id", latest.AgentID,
			"manifest_file", latest.ManifestFile,
			"error", err.Error(),
		)
	}
}

// updateAgentActivityFromEvent implements the update agent activity from event operation.
func updateAgentActivityFromEvent(manifest *tools.AgentOutput, event types.AssistantEvent) {
	if manifest == nil {
		return
	}
	switch event.Type {
	case types.EventMessageStart:
		updateAgentCurrentActivity(manifest, "thinking")
	case types.EventPromptProcessing:
		updateAgentCurrentActivity(manifest, "provider processing prompt")
	case types.EventPromptProcessingDone:
		updateAgentCurrentActivity(manifest, "reading provider response")
	case types.EventReasoningDelta:
		updateAgentCurrentActivity(manifest, "reasoning")
	case types.EventTextDelta:
		updateAgentCurrentActivity(manifest, "writing response")
	case types.EventToolUse:
		toolName := strings.TrimSpace(event.ToolName)
		if toolName == "" {
			toolName = "tool"
		}
		updateAgentCurrentActivity(manifest, "using "+toolName)
	case types.EventToolResult:
		toolName := strings.TrimSpace(event.ToolName)
		if toolName == "" {
			toolName = "tool"
		}
		if event.IsError {
			updateAgentCurrentActivity(manifest, "tool failed: "+toolName)
		} else {
			updateAgentCurrentActivity(manifest, "finished "+toolName)
		}
	case types.EventMessageStop:
		updateAgentCurrentActivity(manifest, "finishing")
	case types.EventAutoCompaction:
		updateAgentCurrentActivity(manifest, "compacting context")
	case "error":
		updateAgentCurrentActivity(manifest, "provider error")
	}
}

// recordAgentLaneEventFromAssistantEvent persists high-signal child-agent runtime
// activity into the agent manifest so live team_status polling can display tool calls
// even when the session JSONL has not flushed a complete message yet.
func recordAgentLaneEventFromAssistantEvent(manifest *tools.AgentOutput, event types.AssistantEvent) {
	if manifest == nil {
		return
	}
	var laneEvent tools.LaneEvent
	switch event.Type {
	case types.EventToolUse:
		toolName := strings.TrimSpace(event.ToolName)
		if toolName == "" {
			toolName = "tool"
		}
		detail := strings.TrimSpace(event.ToolInput)
		laneEvent = tools.LaneEvent{
			Name:   "tool_use",
			At:     time.Now().UTC().Format(time.RFC3339),
			Detail: optionalStringPtr(truncateTeamStatusText(detail, defaultTeamStatusMaxEventTextChars)),
			Data: map[string]interface{}{
				"tool":          toolName,
				"tool_name":     toolName,
				"tool_use_id":   event.ToolUseID,
				"input":         detail,
				"input_summary": compactAgentConversationText(detail),
			},
		}
	case types.EventToolResult:
		toolName := strings.TrimSpace(event.ToolName)
		if toolName == "" {
			toolName = "tool"
		}
		detail := strings.TrimSpace(event.ToolOutput)
		name := "tool_result"
		if event.IsError {
			name = "tool_error"
		}
		laneEvent = tools.LaneEvent{
			Name:   name,
			At:     time.Now().UTC().Format(time.RFC3339),
			Detail: optionalStringPtr(truncateTeamStatusText(detail, defaultTeamStatusMaxEventTextChars)),
			Data: map[string]interface{}{
				"tool":           toolName,
				"tool_name":      toolName,
				"tool_use_id":    event.ToolUseID,
				"output":         detail,
				"output_summary": compactAgentConversationText(detail),
				"is_error":       event.IsError,
			},
		}
	default:
		return
	}
	recordAgentLaneEvent(manifest, laneEvent)
}

func recordAgentLaneEvent(manifest *tools.AgentOutput, event tools.LaneEvent) {
	if manifest == nil || strings.TrimSpace(event.Name) == "" {
		return
	}
	if strings.TrimSpace(event.At) == "" {
		event.At = time.Now().UTC().Format(time.RFC3339)
	}
	publisher := manifest.LaneEventPublisher
	latest := latestAgentManifestForUpdate(manifest)
	latest.LaneEvents = append(latest.LaneEvents, event)
	const maxPersistedLaneEvents = 200
	if len(latest.LaneEvents) > maxPersistedLaneEvents {
		latest.LaneEvents = latest.LaneEvents[len(latest.LaneEvents)-maxPersistedLaneEvents:]
	}
	manifest.LaneEvents = append([]tools.LaneEvent(nil), latest.LaneEvents...)
	if err := tools.SaveAgentManifest(latest); err != nil {
		logger.Default().Debug("runtime agent lane event save failed",
			"agent_id", latest.AgentID,
			"event", event.Name,
			"manifest_file", latest.ManifestFile,
			"error", err.Error(),
		)
		return
	}
	publishRuntimeAgentLaneEvent(latest, publisher, event)
}

func optionalStringPtr(text string) *string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return &text
}

func agentToolUsePreviewText(event types.AssistantEvent) string {
	toolName := strings.TrimSpace(event.ToolName)
	if toolName == "" {
		toolName = "tool"
	}
	detail := compactAgentConversationText(event.ToolInput)
	if detail == "" {
		return "Using tool: " + toolName
	}
	return "Using tool: " + toolName + " — " + detail
}

func agentToolResultPreviewText(event types.AssistantEvent) string {
	toolName := strings.TrimSpace(event.ToolName)
	if toolName == "" {
		toolName = "tool"
	}
	label := "Tool finished"
	if event.IsError {
		label = "Tool failed"
	}
	detail := compactAgentConversationText(event.ToolOutput)
	if detail == "" {
		return label + ": " + toolName
	}
	return label + ": " + toolName + " — " + detail
}

// updateAgentCurrentActivity implements the update agent current activity operation.
func updateAgentCurrentActivity(manifest *tools.AgentOutput, activity string) {
	if manifest == nil {
		return
	}
	activity = strings.TrimSpace(activity)
	if activity == "" || manifest.CurrentActivity == activity {
		return
	}
	publisher := manifest.LaneEventPublisher
	latest := latestAgentManifestForUpdate(manifest)
	previous := latest.CurrentActivity
	if previous == activity {
		manifest.CurrentActivity = activity
		return
	}
	latest.CurrentActivity = activity
	manifest.CurrentActivity = activity
	manifest.HeartbeatAt = latest.HeartbeatAt
	manifest.LaneEvents = append([]tools.LaneEvent(nil), latest.LaneEvents...)
	if err := tools.SaveAgentManifest(latest); err != nil {
		logger.Default().Debug("runtime agent activity save failed",
			"agent_id", latest.AgentID,
			"previous_activity", previous,
			"current_activity", activity,
			"manifest_file", latest.ManifestFile,
			"error", err.Error(),
		)
		return
	}
	logger.Default().Debug("runtime agent activity updated",
		"agent_id", latest.AgentID,
		"previous_activity", previous,
		"current_activity", activity,
		"manifest_file", latest.ManifestFile,
	)
	publishRuntimeAgentLaneEvent(latest, publisher, tools.LaneEvent{
		Name:   "activity_changed",
		At:     time.Now().UTC().Format(time.RFC3339),
		Detail: optionalStringPtr(activity),
		Data: map[string]interface{}{
			"activity": activity,
		},
	})
}

func publishRuntimeAgentLaneEvent(manifest *tools.AgentOutput, publisher tools.LaneEventPublisher, event tools.LaneEvent) {
	if manifest == nil || publisher == nil || strings.TrimSpace(event.Name) == "" {
		return
	}
	copy := *manifest
	copy.LaneEventPublisher = publisher
	publisher(copy, event)
}

// latestAgentManifestForUpdate returns the freshest manifest from disk before applying
// an incremental runner update. Agent runners update activity/lane-events while a
// heartbeat goroutine also reloads and saves the same manifest; saving the runner's
// older in-memory copy can otherwise clobber fields that changed milliseconds ago
// and make the UI appear permanently stuck on the initial queued activity.
func latestAgentManifestForUpdate(manifest *tools.AgentOutput) *tools.AgentOutput {
	if manifest == nil {
		return nil
	}
	path := strings.TrimSpace(manifest.ManifestFile)
	if path == "" {
		return manifest
	}
	latest, err := tools.LoadAgentManifestFile(path)
	if err != nil || latest == nil {
		return manifest
	}
	return latest
}

// markRuntimeAgentFailed implements the mark runtime agent failed operation.
func markRuntimeAgentFailed(manifest *tools.AgentOutput, cause error) {
	if manifest == nil {
		return
	}
	message := "runtime error"
	if cause != nil && strings.TrimSpace(cause.Error()) != "" {
		message = cause.Error()
	}
	now := time.Now().UTC().Format(time.RFC3339)
	blocker := tools.ClassifyLaneBlockerForRuntime(message)
	latest := latestAgentManifestForUpdate(manifest)
	latest.Status = "failed"
	latest.DerivedState = "failed"
	latest.CompletedAt = &now
	latest.CurrentActivity = "failed: " + blocker.Class
	latest.CurrentBlocker = &blocker
	latest.Error = &message
	latest.LaneEvents = append(latest.LaneEvents,
		tools.LaneEvent{Name: "blocked", At: now, Detail: &blocker.Message},
		tools.LaneEvent{Name: "failed", At: now, Detail: &blocker.Message},
	)
	*manifest = *latest
	if err := tools.SaveAgentManifest(latest); err != nil {
		logger.Default().Debug("runtime agent failure save failed",
			"agent_id", latest.AgentID,
			"manifest_file", latest.ManifestFile,
			"error", err.Error(),
			"cause", message,
		)
		return
	}
	logger.Default().Debug("runtime agent marked failed",
		"agent_id", latest.AgentID,
		"manifest_file", latest.ManifestFile,
		"blocker_class", blocker.Class,
		"error", message,
	)
	_, _ = workledger.Append(workledger.Event{
		Type:          "lane.failed",
		WorkspaceRoot: manifest.WorkspaceDir,
		AgentID:       manifest.AgentID,
		Status:        "failed",
		Message:       message,
		Data: map[string]any{
			"name":           manifest.Name,
			"blocker_class":  blocker.Class,
			"workspace_mode": manifest.WorkspaceMode,
			"manifest_file":  manifest.ManifestFile,
		},
	})
}
