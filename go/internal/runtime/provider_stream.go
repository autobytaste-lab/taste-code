// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// sendStreamMessage sends a message to the LLM and streams back events.
// It uses session.Messages directly — no need to duplicate user input
// because the user message is already pushed to the session in RunTurn.
func (r *ConversationRuntime) sendStreamMessage(ctx context.Context, systemPrompt string, streamCallback func(types.AssistantEvent), transientMessages []types.ConversationMessage, forceRequiredToolChoice bool, noContentRecovery ProviderNoContentRecoveryHandler) (<-chan types.AssistantEvent, error) {
	sessionMessages := r.session.Messages
	providerMessages := sessionMessages
	if len(transientMessages) > 0 {
		providerMessages = append(append([]types.ConversationMessage(nil), sessionMessages...), transientMessages...)
	}
	tools, err := r.apiToolDefinitionsForSend()
	if err != nil {
		return nil, err
	}

	opts := api.SendOptions{
		SystemPrompt:           r.enrichedSystemPrompt(systemPrompt, latestUserText(sessionMessages)),
		Tools:                  tools,
		Temperature:            r.effectiveTemperature(),
		TopP:                   r.effectiveTopP(),
		FrequencyPenalty:       r.frequencyPenalty,
		PresencePenalty:        r.presencePenalty,
		ReasoningEffort:        r.reasoningEffort,
		MaxTokens:              r.maxTokens,
		EffectiveContextWindow: r.provider.EffectiveContextWindow(),
		StopSequences:          r.stopSequences,
	}
	if len(tools) > 0 {
		toolChoice := "auto"
		if forceRequiredToolChoice {
			toolChoice = "required"
		}
		opts.ToolChoice = &api.ToolChoice{Type: toolChoice}
	}
	providerBudget := r.providerWindowCompactionThreshold()
	if providerBudget > 0 {
		providerBudget -= providerRequestOverheadTokens(opts)
		if providerBudget < 1 {
			providerBudget = 1
		}
	}
	messages, contextCompacted := projectMessagesForProviderContext(providerMessages, providerBudget, r.provider.EstimateTokens)
	rawTokens := r.provider.EstimateTokens(providerMessages)
	projectedTokens := r.provider.EstimateTokens(messages)
	systemPromptTokens := estimateCharsAsTokens(len(opts.SystemPrompt))
	toolSchemaTokens := estimateToolSchemaTokens(tools)
	r.recordTurnLoopTrace("provider_context_attribution", map[string]interface{}{
		"iteration":                                r.currentIteration,
		"context_compacted":                        contextCompacted,
		"provider_budget":                          providerBudget,
		"raw_total_tokens":                         rawTokens,
		"projected_total_tokens":                   projectedTokens,
		"saved_tokens":                             max(0, rawTokens-projectedTokens),
		"system_prompt_tokens":                     systemPromptTokens,
		"tool_schema_tokens":                       toolSchemaTokens,
		"tool_count":                               len(tools),
		"raw_request_total_estimated_tokens":       rawTokens + systemPromptTokens + toolSchemaTokens,
		"projected_request_total_estimated_tokens": projectedTokens + systemPromptTokens + toolSchemaTokens,
		"raw":       tokenAttributionForMessages(providerMessages, rawTokens).traceAttrs(),
		"projected": tokenAttributionForMessages(messages, projectedTokens).traceAttrs(),
	})
	if contextCompacted {
		r.logInfo("turn.provider_context_compacted",
			"session_id", r.session.SessionID,
			"original_message_count", len(r.session.Messages),
			"projected_message_count", len(messages),
			"original_tokens", rawTokens,
			"projected_tokens", projectedTokens,
			"saved_tokens", max(0, rawTokens-projectedTokens),
			"provider_budget", providerBudget,
		)
		if r.sessionTracer != nil {
			r.sessionTracer.RecordProviderContextProjection(rawTokens, projectedTokens, len(providerMessages), len(messages))
		}
	}

	var lastErr error
	delayNextRetry := false // tracks whether to skip delay on next retry
	for attempt := 0; ; attempt++ {
		if attempt > 0 && delayNextRetry {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			default:
				// Server confirmed prompt processing completed — retry immediately
				delayNextRetry = false
			}
		} else if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(emptyStreamRetryDelay):
			}
		}

		if streamCallback != nil {
			streamCallback(types.NewMessageStartEvent())
		}
		attemptNumber := uint32(attempt + 1)
		if r.sessionTracer != nil {
			r.sessionTracer.RecordHTTPRequestStarted(attemptNumber, "POST", "/provider/messages", r.providerRequestTelemetryAttrs())
		}
		requestStart := time.Now()
		attemptCtx, cancelAttempt := context.WithCancel(ctx)
		eventsChan, err := r.provider.SendMessage(attemptCtx, messages, opts)
		if err != nil {
			cancelAttempt()
			lastErr = err
			if r.sessionTracer != nil {
				r.sessionTracer.RecordHTTPRequestFailedWithDuration(attemptNumber, "POST", "/provider/messages", err.Error(), attempt < r.emptyStreamRetries, r.providerRequestTelemetryAttrs(), durationSinceMillis(requestStart))
			}
			if attempt >= r.emptyStreamRetries {
				return nil, lastErr
			}
			continue
		}
		if r.sessionTracer != nil {
			r.sessionTracer.RecordHTTPRequestSucceededWithDuration(attemptNumber, "POST", "/provider/messages", 200, nil, r.providerRequestTelemetryAttrs(), durationSinceMillis(requestStart))
		}
		noContentTimeout := r.effectiveProviderNoContentTimeout()
		r.recordProviderStreamTrace("opened", r.currentIteration, int(attemptNumber), map[string]interface{}{
			"timeout_ms": noContentTimeout.Milliseconds(),
		})

		// Check if stream is empty (retry logic)
		var hasContent bool
		sawProcessingComplete := false
		streamClosed := false
		streamTimedOut := false
		var noContentTimer *time.Timer
		var noContentDeadline <-chan time.Time
		if noContentTimeout > 0 {
			noContentTimer = time.NewTimer(noContentTimeout)
			noContentDeadline = noContentTimer.C
		}
		for !streamClosed {
			var event types.AssistantEvent
			select {
			case <-ctx.Done():
				cancelAttempt()
				stopProviderNoContentTimer(noContentTimer)
				r.recordProviderStreamTrace("context_canceled", r.currentIteration, int(attemptNumber), map[string]interface{}{
					"duration_ms": durationSinceMillis(requestStart),
					"cause":       contextCancelCause(ctx),
				})
				return nil, ctx.Err()
			case <-noContentDeadline:
				lastErr = fmt.Errorf("provider stream produced no assistant content within %s (attempt %d)", noContentTimeout, attempt+1)
				r.recordProviderStreamTrace("no_content_timeout", r.currentIteration, int(attemptNumber), map[string]interface{}{
					"duration_ms": durationSinceMillis(requestStart),
					"timeout_ms":  noContentTimeout.Milliseconds(),
				})
				if noContentRecovery != nil {
					r.recordProviderStreamTrace("no_content_recovery_prompt", r.currentIteration, int(attemptNumber), nil)
					shouldContinue, promptErr := noContentRecovery(ctx, ProviderNoContentRecoveryRequest{
						Timeout: noContentTimeout,
						Attempt: attempt + 1,
						Err:     lastErr,
					})
					if promptErr != nil {
						cancelAttempt()
						stopProviderNoContentTimer(noContentTimer)
						return nil, promptErr
					}
					if shouldContinue {
						r.recordProviderStreamTrace("no_content_keep_waiting", r.currentIteration, int(attemptNumber), nil)
						resetProviderNoContentTimer(noContentTimer, noContentTimeout)
						continue
					}
				}
				r.recordProviderStreamTrace("no_content_stop", r.currentIteration, int(attemptNumber), nil)
				cancelAttempt()
				streamTimedOut = true
				streamClosed = true
				continue
			case next, ok := <-eventsChan:
				if !ok {
					streamClosed = true
					continue
				}
				resetProviderNoContentTimer(noContentTimer, noContentTimeout)
				event = next
			}
			switch event.Type {
			case types.EventTextDelta:
				hasContent = strings.TrimSpace(event.TextDelta) != ""
			case types.EventReasoningDelta:
				hasContent = strings.TrimSpace(event.TextDelta) != ""
			case types.EventToolUse:
				hasContent = strings.TrimSpace(event.ToolName) != "" ||
					strings.TrimSpace(event.ToolInput) != "" ||
					strings.TrimSpace(event.ToolUseID) != ""
			case "error":
				if !hasContent && isCleanTerminalStreamEOFErrorText(event.TextDelta) {
					lastErr = fmt.Errorf("empty stream response: %s", event.TextDelta)
					r.recordProviderStreamTrace("clean_eof_before_content", r.currentIteration, int(attemptNumber), map[string]interface{}{
						"duration_ms": durationSinceMillis(requestStart),
						"error":       event.TextDelta,
					})
					streamClosed = true
					continue
				}
				stopProviderNoContentTimer(noContentTimer)
				cancelAttempt()
				return nil, fmt.Errorf("stream error: %s", event.TextDelta)
			case types.EventUsage, types.EventMessageStop:
				// These are expected at the end
			case types.EventPromptProcessing:
				if streamCallback != nil {
					streamCallback(event)
				}
			case types.EventPromptProcessingDone:
				sawProcessingComplete = true
				if streamCallback != nil {
					streamCallback(event)
				}
			default:
				continue
			}

			if hasContent {
				r.recordProviderStreamTrace("first_content", r.currentIteration, int(attemptNumber), map[string]interface{}{
					"duration_ms": durationSinceMillis(requestStart),
					"event_type":  string(event.Type),
				})
				return prependAssistantEventWithCancel(event, eventsChan, cancelAttempt), nil
			}
		}
		stopProviderNoContentTimer(noContentTimer)
		cancelAttempt()

		if streamTimedOut {
			return nil, lastErr
		} else {
			lastErr = fmt.Errorf("empty stream response (attempt %d)", attempt+1)
		}
		if attempt >= r.emptyStreamRetries {
			return nil, lastErr
		}
		// Use delay only when we have no evidence the server completed
		// processing (sawProcessingComplete means retry immediately).
		delayNextRetry = sawProcessingComplete
	}
}

// ConversationRuntime.providerRequestTelemetryAttrs implements the provider request telemetry
// attrs operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) providerRequestTelemetryAttrs() map[string]interface{} {
	if r == nil || r.provider == nil {
		return nil
	}
	return map[string]interface{}{
		"provider": r.provider.Provider().String(),
		"model":    r.provider.Model(),
	}
}

// ConversationRuntime.apiToolDefinitionsForSend implements the api tool definitions for send
// operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) apiToolDefinitionsForSend() ([]api.ToolDef, error) {
	if r == nil {
		return nil, nil
	}
	if r.pluginToolProvider == nil {
		if _, dynamicRuntimeTools := r.toolExecutor.(RuntimeToolDefinitionProvider); dynamicRuntimeTools {
			return r.buildAPIToolDefinitionsForSend(r.pluginTools)
		}
		key := r.staticToolDefinitionCacheKey()
		r.mu.Lock()
		if key != "" && key == r.toolDefinitionCacheKey && r.toolDefinitionCache != nil {
			cached := cloneAPIToolDefs(r.toolDefinitionCache)
			r.mu.Unlock()
			return cached, nil
		}
		r.mu.Unlock()

		tools, err := r.buildAPIToolDefinitionsForSend(r.pluginTools)
		if err != nil {
			return nil, err
		}
		r.mu.Lock()
		r.toolDefinitionCacheKey = key
		r.toolDefinitionCache = cloneAPIToolDefs(tools)
		r.mu.Unlock()
		return tools, nil
	}
	return r.buildAPIToolDefinitionsForSend(r.currentPluginTools())
}

// ConversationRuntime.buildAPIToolDefinitionsForSend implements the build api tool definitions
// for send operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) buildAPIToolDefinitionsForSend(pluginTools []PluginTool) ([]api.ToolDef, error) {
	registry := NewGlobalToolRegistry()
	if len(pluginTools) > 0 {
		withPlugins, err := registry.WithPluginTools(pluginTools)
		if err != nil {
			return nil, err
		}
		registry = withPlugins
	}
	if provider, ok := r.toolExecutor.(RuntimeToolDefinitionProvider); ok {
		runtimeTools, err := provider.RuntimeToolDefinitions(context.Background())
		if err != nil {
			return nil, err
		}
		if len(runtimeTools) > 0 {
			withRuntime, err := registry.WithRuntimeTools(runtimeTools)
			if err != nil {
				return nil, err
			}
			registry = withRuntime
		}
	}
	allowedTools, err := registry.NormalizeAllowedTools(r.providerContextAllowedToolNames(pluginTools, registry.runtimeTools))
	if err != nil {
		return nil, err
	}
	return apiToolDefinitions(filterHostCompatibleToolDefinitions(registry.Definitions(allowedTools))), nil
}

func (r *ConversationRuntime) providerContextAllowedToolNames(pluginTools []PluginTool, runtimeTools []RuntimeToolDefinition) []string {
	if r == nil || len(r.allowedTools) > 0 {
		return r.allowedTools
	}
	names := append([]string(nil), defaultProviderContextToolNames...)
	if r.windowsComputerUseProviderHealthy() {
		names = append(names, windowsTerminalToolNames()...)
		names = append(names, windowsComputerUseToolNames()...)
	}
	for _, tool := range pluginTools {
		def := tool.Definition()
		if strings.TrimSpace(def.Name) != "" {
			names = append(names, def.Name)
		}
	}
	for _, tool := range runtimeTools {
		if strings.TrimSpace(tool.Name) != "" {
			names = append(names, tool.Name)
		}
	}
	return names
}

func (r *ConversationRuntime) windowsComputerUseProviderHealthy() bool {
	if r == nil || r.toolExecutor == nil {
		return false
	}
	exec, ok := r.toolExecutor.(*toolExecutor)
	if !ok || exec.windowsTerminalBackend == nil {
		return false
	}
	status := exec.windowsTerminalBackend.Status(context.Background())
	return status.Healthy
}

// ConversationRuntime.staticToolDefinitionCacheKey implements the static tool definition cache
// key operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) staticToolDefinitionCacheKey() string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	for _, toolName := range r.allowedTools {
		b.WriteString(toolName)
		b.WriteByte('\x00')
	}
	b.WriteByte('\x01')
	for _, tool := range r.pluginTools {
		def := tool.Definition()
		b.WriteString(def.Name)
		b.WriteByte('\x00')
		if def.Description != nil {
			b.WriteString(*def.Description)
		}
		b.WriteByte('\x00')
	}
	return b.String()
}

// cloneAPIToolDefs implements the clone api tool defs operation.
func cloneAPIToolDefs(defs []api.ToolDef) []api.ToolDef {
	if len(defs) == 0 {
		return nil
	}
	cloned := make([]api.ToolDef, len(defs))
	for i, def := range defs {
		cloned[i] = def
		if def.InputSchema != nil {
			cloned[i].InputSchema = append(json.RawMessage(nil), def.InputSchema...)
		}
	}
	return cloned
}

// prependAssistantEvent implements the prepend assistant event operation.
func prependAssistantEvent(first types.AssistantEvent, rest <-chan types.AssistantEvent) <-chan types.AssistantEvent {
	return prependAssistantEventWithCancel(first, rest, nil)
}

func effectiveProviderNoContentTimeoutFromProvider(provider Provider, configured time.Duration) time.Duration {
	if configured <= 0 {
		return 0
	}
	if provider == nil || !provider.UsesLocalOpenAICompatibleAPI() {
		return configured
	}
	// Local OpenAI-compatible providers, especially vLLM under concurrent load,
	// can legitimately keep an SSE stream open for a long prompt-prefill window
	// before the first assistant-visible token. Do not let an agent-level watchdog
	// cancel those sessions unless the operator explicitly opted into this env var.
	if providerNoContentTimeoutFromEnv() > 0 {
		return configured
	}
	return 0
}

func (r *ConversationRuntime) effectiveProviderNoContentTimeout() time.Duration {
	if r == nil {
		return 0
	}
	return effectiveProviderNoContentTimeoutFromProvider(r.provider, r.providerNoContentTimeout)
}

func resetProviderNoContentTimer(timer *time.Timer, timeout time.Duration) {
	if timer == nil || timeout <= 0 {
		return
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(timeout)
}

func stopProviderNoContentTimer(timer *time.Timer) {
	if timer == nil {
		return
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
}

func prependAssistantEventWithCancel(first types.AssistantEvent, rest <-chan types.AssistantEvent, cancel context.CancelFunc) <-chan types.AssistantEvent {
	out := make(chan types.AssistantEvent, 64)
	go func() {
		defer close(out)
		if cancel != nil {
			defer cancel()
		}
		out <- first
		for event := range rest {
			out <- event
		}
	}()
	return out
}
