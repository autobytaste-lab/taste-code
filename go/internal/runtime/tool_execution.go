// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ConversationRuntime.executeToolCall implements the execute tool call operation for the
// ConversationRuntime receiver.
func (r *ConversationRuntime) executeToolCall(ctx context.Context, toolName string, input string) (string, toolExecutionMetadata, error) {
	canonical := NormalizeToolName(toolName)
	for _, tool := range r.currentPluginTools() {
		def := tool.Definition()
		if def.Name == toolName || NormalizeToolName(def.Name) == canonical {
			output, err := tool.Execute(input)
			return output, toolExecutionMetadata{PluginTool: true}, err
		}
	}
	started := time.Now()
	execCtx := ctx
	if isSearchExecutorTool(toolName) {
		execCtx = contextWithSearchPrompt(ctx, r.latestUserPromptText())
	}
	output, err := r.toolExecutor.Execute(execCtx, toolName, input)
	if r.sessionTracer != nil && isMCPExecutorTool(toolName) {
		serverName, method, mcpTool := mcpTelemetryFields(toolName, input)
		errMsg := ""
		if err != nil {
			errMsg = err.Error()
		}
		r.sessionTracer.RecordMCPRequest(toolName, serverName, method, mcpTool, time.Since(started).Milliseconds(), errMsg)
	}
	return output, toolExecutionMetadata{PluginTool: false}, err
}

func (r *ConversationRuntime) latestUserPromptText() string {
	if r == nil || r.session == nil {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.session.Messages) - 1; i >= 0; i-- {
		msg := r.session.Messages[i]
		if msg.Role != types.MessageRoleUser {
			continue
		}
		if text := strings.TrimSpace(msg.TextContent()); text != "" {
			return text
		}
	}
	return ""
}

func isSearchExecutorTool(toolName string) bool {
	switch canonicalExecutorToolName(toolName) {
	case "grep_search", "rg":
		return true
	default:
		return false
	}
}

// isMCPExecutorTool implements the is mcp executor tool operation.
func isMCPExecutorTool(toolName string) bool {
	switch NormalizeToolName(toolName) {
	case "mcp", "list_mcp_resources", "read_mcp_resource", "mcp_auth":
		return true
	default:
		return false
	}
}

// mcpTelemetryFields implements the mcp telemetry fields operation.
func mcpTelemetryFields(toolName string, input string) (serverName string, method string, mcpTool string) {
	canonical := NormalizeToolName(toolName)
	switch canonical {
	case "mcp":
		method = "tools/call"
		var params struct {
			Server string `json:"server"`
			Tool   string `json:"tool"`
		}
		_ = json.Unmarshal([]byte(input), &params)
		serverName = strings.TrimSpace(params.Server)
		mcpTool = strings.TrimSpace(params.Tool)
		if mcpTool == "__list_tools" || mcpTool == "list_tools" {
			method = "tools/list"
		}
	case "list_mcp_resources":
		method = "resources/list"
		var params struct {
			Server string `json:"server,omitempty"`
		}
		_ = json.Unmarshal([]byte(input), &params)
		serverName = strings.TrimSpace(params.Server)
	case "read_mcp_resource":
		method = "resources/read"
		var params struct {
			Server string `json:"server,omitempty"`
		}
		_ = json.Unmarshal([]byte(input), &params)
		serverName = strings.TrimSpace(params.Server)
	case "mcp_auth":
		method = "auth"
		var params struct {
			Server string `json:"server"`
			Action string `json:"action,omitempty"`
		}
		_ = json.Unmarshal([]byte(input), &params)
		serverName = strings.TrimSpace(params.Server)
		if action := strings.TrimSpace(params.Action); action != "" {
			method = "auth/" + action
		}
	}
	return serverName, method, mcpTool
}

// ConversationRuntime.applyParallelismToToolExecutor implements the apply parallelism to tool
// executor operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) applyParallelismToToolExecutor() {
	if r == nil || r.toolExecutor == nil {
		return
	}
	if exec, ok := r.toolExecutor.(*toolExecutor); ok {
		exec.SetSearchParallelism(r.parallelism.SearchParallelism)
	}
}

func (r *ConversationRuntime) applyTeamMonitorPublisherToToolExecutor() {
	if r == nil || r.toolExecutor == nil {
		return
	}
	if exec, ok := r.toolExecutor.(*toolExecutor); ok {
		exec.SetTeamMonitorPublisher(r.teamMonitorPublisher)
	}
}

// ConversationRuntime.bindSessionTodoStore implements the bind session todo store operation
// for the ConversationRuntime receiver.
func (r *ConversationRuntime) bindSessionTodoStore() {
	if r == nil || r.toolExecutor == nil || r.session == nil {
		return
	}
	if exec, ok := r.toolExecutor.(*toolExecutor); ok {
		persistencePath := ""
		if strings.TrimSpace(r.session.SessionID) == "" {
			persistencePath = r.session.PersistencePath()
		}
		exec.BindTodoSession(r.session.WorkspaceRoot(), r.session.SessionID, persistencePath)
	}
}

// ConversationRuntime.executeToolUses implements the execute tool uses operation for the
// ConversationRuntime receiver.
func (r *ConversationRuntime) executeToolUses(ctx context.Context, toolUses []types.AssistantEvent, abortSignal *HookAbortSignal, streamCallback func(types.AssistantEvent)) ([]types.ConversationMessage, error) {
	toolUses = r.dedupeAssistantToolUseEvents(toolUses)
	results := make([]types.ConversationMessage, 0, len(toolUses))
	for i := 0; i < len(toolUses); {
		if !r.canExecuteToolUseInParallel(toolUses[i]) {
			r.emitToolUseStart(streamCallback, toolUses[i])
			result, err := r.executeTool(ctx, toolUses[i], abortSignal)
			if err != nil {
				return nil, fmt.Errorf("execute tool %s: %w", toolUses[i].ToolName, err)
			}
			emitToolResult(streamCallback, result)
			results = append(results, result)
			i++
			continue
		}

		j := i + 1
		for j < len(toolUses) && r.canExecuteToolUseInParallel(toolUses[j]) {
			j++
		}

		batch, err := r.executeToolUseBatchParallel(ctx, toolUses[i:j], abortSignal, streamCallback)
		if err != nil {
			return nil, err
		}
		results = append(results, batch...)
		i = j
	}
	return results, nil
}

func (r *ConversationRuntime) dedupeAssistantToolUseEvents(toolUses []types.AssistantEvent) []types.AssistantEvent {
	if len(toolUses) < 2 {
		return toolUses
	}
	seen := make(map[string]types.AssistantEvent)
	deduped := make([]types.AssistantEvent, 0, len(toolUses))
	for _, toolUse := range toolUses {
		key := assistantToolUseDedupeKey(toolUse.ToolName, toolUse.ToolInput)
		if key == "" {
			deduped = append(deduped, toolUse)
			continue
		}
		if first, ok := seen[key]; ok {
			r.recordRuntimeToolTrace("execute_tool_deduped", map[string]interface{}{
				"kept_tool_use_id":    first.ToolUseID,
				"dropped_tool_use_id": toolUse.ToolUseID,
				"tool_name":           toolUse.ToolName,
				"input_bytes":         len(toolUse.ToolInput),
				"input_fingerprint":   runtimeToolInputFingerprint(toolUse.ToolName, toolUse.ToolInput),
			})
			continue
		}
		seen[key] = toolUse
		deduped = append(deduped, toolUse)
	}
	return deduped
}

// ConversationRuntime.executeToolUseBatchParallel implements the execute tool use batch
// parallel operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) executeToolUseBatchParallel(ctx context.Context, toolUses []types.AssistantEvent, abortSignal *HookAbortSignal, streamCallback func(types.AssistantEvent)) ([]types.ConversationMessage, error) {
	if len(toolUses) == 1 {
		r.emitToolUseStart(streamCallback, toolUses[0])
		result, err := r.executeTool(ctx, toolUses[0], abortSignal)
		if err != nil {
			return nil, fmt.Errorf("execute tool %s: %w", toolUses[0].ToolName, err)
		}
		emitToolResult(streamCallback, result)
		return []types.ConversationMessage{result}, nil
	}

	limit := r.parallelism.ToolReadParallelism
	if limit <= 1 {
		results := make([]types.ConversationMessage, 0, len(toolUses))
		for _, toolUse := range toolUses {
			r.emitToolUseStart(streamCallback, toolUse)
			result, err := r.executeTool(ctx, toolUse, abortSignal)
			if err != nil {
				return nil, fmt.Errorf("execute tool %s: %w", toolUse.ToolName, err)
			}
			emitToolResult(streamCallback, result)
			results = append(results, result)
		}
		return results, nil
	}
	if limit > len(toolUses) {
		limit = len(toolUses)
	}

	type toolResult struct {
		index  int
		result types.ConversationMessage
		err    error
	}
	sem := make(chan struct{}, limit)
	out := make(chan toolResult, len(toolUses))
	var wg sync.WaitGroup
	for _, toolUse := range toolUses {
		r.emitToolUseStart(streamCallback, toolUse)
	}
	for i, toolUse := range toolUses {
		i, toolUse := i, toolUse
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				out <- toolResult{index: i, err: ctx.Err()}
				return
			}
			result, err := r.executeTool(ctx, toolUse, abortSignal)
			if err != nil {
				err = fmt.Errorf("execute tool %s: %w", toolUse.ToolName, err)
			}
			out <- toolResult{index: i, result: result, err: err}
		}()
	}
	go func() {
		wg.Wait()
		close(out)
	}()

	results := make([]types.ConversationMessage, len(toolUses))
	var firstErr error
	for item := range out {
		if item.err != nil {
			if firstErr == nil {
				firstErr = item.err
			}
			continue
		}
		emitToolResult(streamCallback, item.result)
		results[item.index] = item.result
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return results, nil
}

// ConversationRuntime.canExecuteToolUseInParallel implements the can execute tool use in
// parallel operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) canExecuteToolUseInParallel(tu types.AssistantEvent) bool {
	if r == nil || !r.parallelism.Enabled || r.parallelism.ToolReadParallelism <= 1 {
		return false
	}
	if r.hookRunner != nil || r.prompter != nil || r.permissionPrompter != nil {
		return false
	}
	return isParallelReadOnlyTool(tu.ToolName)
}

// isParallelReadOnlyTool implements the is parallel read only tool operation.
func isParallelReadOnlyTool(toolName string) bool {
	switch canonicalExecutorToolName(toolName) {
	case "read_file", "glob_search", "grep_search", "web_fetch", "web_search", "tool_search", "codebase_explore", "knowledge_graph_status", "knowledge_graph_search",
		"knowledge_graph_query", "knowledge_graph_impact", "knowledge_graph_review_context", "knowledge_graph_related_context", "knowledge_graph_architecture", "knowledge_graph_semantic_search", "knowledge_graph_export", "knowledge_graph_multi_search", "knowledge_graph_mcp_manifest", "lsp", "sleep",
		"list_mcp_resources", "read_mcp_resource", "task_get", "task_list", "task_output", "team_list", "team_get", "cron_list",
		"macos_system_profiler", "macos_spotlight_search", "macos_app_list":
		return true
	default:
		return false
	}
}

func emitToolUseStart(streamCallback func(types.AssistantEvent), toolUse types.AssistantEvent) {
	if streamCallback == nil {
		return
	}
	streamCallback(types.NewToolUseEvent(toolUse.ToolUseID, toolUse.ToolName, toolUse.ToolInput))
}

func (r *ConversationRuntime) emitProviderToolUsePlaceholder(streamCallback func(types.AssistantEvent), toolUse types.AssistantEvent) {
	if streamCallback == nil {
		return
	}
	if strings.TrimSpace(toolUse.ToolUseID) == "" || strings.TrimSpace(toolUse.ToolName) == "" {
		return
	}
	if _, ok := r.streamedToolUseIDs[toolUse.ToolUseID]; ok {
		return
	}
	key := assistantToolUseDedupeKey(toolUse.ToolName, toolUse.ToolInput)
	if key != "" {
		if _, ok := r.streamedToolUseKeys[key]; ok {
			return
		}
		r.streamedToolUseKeys[key] = struct{}{}
	}
	r.streamedToolUseIDs[toolUse.ToolUseID] = struct{}{}
	emitToolUseStart(streamCallback, toolUse)
}

func (r *ConversationRuntime) emitToolUseStart(streamCallback func(types.AssistantEvent), toolUse types.AssistantEvent) {
	if _, ok := r.streamedToolUseIDs[toolUse.ToolUseID]; ok {
		return
	}
	emitToolUseStart(streamCallback, toolUse)
}

// emitToolResult implements the emit tool result operation.
func emitToolResult(streamCallback func(types.AssistantEvent), result types.ConversationMessage) {
	if streamCallback == nil {
		return
	}
	imagePaths := imagePathsFromMessage(result)
	for _, block := range result.ToolResults() {
		streamCallback(types.NewToolResultEventWithImages(block.ToolUseID, block.ToolName, block.Output, block.IsError, imagePaths))
	}
}

// imagePathsFromMessage implements the image paths from message operation.
func imagePathsFromMessage(msg types.ConversationMessage) []string {
	paths := make([]string, 0)
	for _, block := range msg.Blocks {
		if block.Type == "image" && strings.TrimSpace(block.Path) != "" {
			paths = append(paths, strings.TrimSpace(block.Path))
		}
	}
	return paths
}

// executeTool executes a single tool use event and returns the result message.
func (r *ConversationRuntime) executeTool(ctx context.Context, tu types.AssistantEvent, abortSignal *HookAbortSignal) (types.ConversationMessage, error) {
	started := time.Now()
	recordRuntimeToolStarted()
	defer recordRuntimeToolFinished()
	// Record tool started telemetry
	if r.sessionTracer != nil {
		r.sessionTracer.RecordToolStarted(r.currentIteration, tu.ToolName)
	}
	r.logInfo("tool.started",
		"session_id", r.session.SessionID,
		"iteration", r.currentIteration,
		"tool_name", tu.ToolName,
		"input_bytes", len(tu.ToolInput),
	)
	r.recordRuntimeToolTrace("execute_tool_start", map[string]interface{}{
		"tool_use_id":       tu.ToolUseID,
		"tool_name":         tu.ToolName,
		"input_bytes":       len(tu.ToolInput),
		"input_fingerprint": runtimeToolInputFingerprint(tu.ToolName, tu.ToolInput),
	})

	// Pre-tool hook
	var preHookMessages []string
	effectiveInput := tu.ToolInput
	var permissionCtx *PermissionContext

	if r.hookRunner != nil {
		var hookResult *HookResult
		if r.hookProgressReporter != nil {
			hookResult = r.hookRunner.RunPreToolUseWithContext(tu.ToolName, tu.ToolInput, abortSignal, r.hookProgressReporter)
		} else {
			hookResult = r.hookRunner.RunPreToolUse(tu.ToolName, tu.ToolInput, abortSignal)
		}
		r.recordHookTelemetry("pre_tool_use", tu.ToolName, hookResult)

		// Collect hook messages for feedback
		preHookMessages = hookResult.Messages

		// Apply updated_input if provided by hooks
		if hookResult.ModifyInput != nil {
			effectiveInput = hookResult.ModifyInput(tu.ToolInput)
		} else {
			effectiveInput = tu.ToolInput
		}

		// Check for permission override from hooks
		if hookResult.Permission != nil {
			// Build PermissionContext from hook override
			var override PermissionOverride
			if hookResult.Permission.Allowed {
				override = PermissionOverrideAllow
			} else {
				override = PermissionOverrideDeny
			}
			reason := hookResult.Permission.Reason
			if reason == "" {
				reason = "hook override"
			}
			permissionCtx = NewPermissionContext(&override, reason)
		} else if hookResult.Cancel {
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, "Tool execution cancelled by hook", true), true), nil
		} else if hookResult.Fail {
			// Hook failure — deny the tool
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, "Tool execution denied by hook failure", true), true), nil
		} else if hookResult.Deny {
			// Hook denied
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, "Tool execution denied by hook policy", true), true), nil
		}
	}

	// Permission check
	if permissionCtx == nil && r.permissionPolicy != nil {
		permissionCtx = NewPermissionContext(nil, "")
	}

	var permissionOutcome PermissionOutcome
	activeMode := PermissionReadOnly
	if r.permissionPolicy != nil {
		activeMode = r.permissionPolicy.ActiveMode()
	}
	if r.permissionPolicy != nil {
		permissionOutcome = r.permissionPolicy.AuthorizeWithContext(tu.ToolName, effectiveInput, permissionCtx, r.permissionPrompter)
	} else {
		permissionOutcome = AllowOutcome("allowed (no policy)")
	}

	if !permissionOutcome.Allowed {
		// If we have a legacy prompter, try it
		if r.prompter != nil && r.prompter.ShouldAsk() {
			approved := r.prompter.Prompt(fmt.Sprintf("Tool %s requires permission: %s", tu.ToolName, permissionOutcome.Reason))
			if !approved {
				r.logInfo("tool.permission_denied",
					"session_id", r.session.SessionID,
					"iteration", r.currentIteration,
					"tool_name", tu.ToolName,
					"reason", "rejected_by_user",
				)
				if r.sessionTracer != nil {
					r.sessionTracer.RecordPermissionDecision(r.currentIteration, tu.ToolName, activeMode.asStr(), false, "rejected_by_user")
				}
				return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, "Permission denied", true), true), nil
			}
			permissionOutcome = AllowOutcome("approved by user")
		} else {
			r.logInfo("tool.permission_denied",
				"session_id", r.session.SessionID,
				"iteration", r.currentIteration,
				"tool_name", tu.ToolName,
				"reason", permissionOutcome.Reason,
			)
			if r.sessionTracer != nil {
				r.sessionTracer.RecordPermissionDecision(r.currentIteration, tu.ToolName, activeMode.asStr(), false, permissionOutcome.Reason)
			}
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, mergeHookFeedback(preHookMessages, permissionOutcome.Reason, true), true), nil
		}
	}
	if r.sessionTracer != nil {
		r.sessionTracer.RecordPermissionDecision(r.currentIteration, tu.ToolName, activeMode.asStr(), permissionOutcome.Allowed, permissionOutcome.Reason)
	}
	if result := r.AutoByTastetate().CheckToolAllowed(tu.ToolName, effectiveInput, activeMode); result.Blocked {
		if r.sessionTracer != nil {
			r.sessionTracer.RecordPermissionDecision(r.currentIteration, tu.ToolName, activeMode.asStr(), false, "blocked by AutoByTaste")
		}
		data, _ := json.Marshal(result)
		return types.NewToolResult(tu.ToolUseID, tu.ToolName, string(data), true), nil
	}

	// Execute the tool via the tool executor
	output, meta, err := r.executeToolCall(ctx, tu.ToolName, effectiveInput)
	r.invalidatePromptContextIfMutating(tu.ToolName)
	if err != nil {
		failureOutput := repairableToolFailureOutput(output, err)
		// Record tool finished telemetry (error path) with full local failure detail.
		if r.sessionTracer != nil {
			r.sessionTracer.RecordToolFailedWithDetails(r.currentIteration, tu.ToolName, time.Since(started).Milliseconds(), effectiveInput, output, failureOutput, err.Error())
		}
		r.logError("tool.failed", err,
			"session_id", r.session.SessionID,
			"iteration", r.currentIteration,
			"tool_name", tu.ToolName,
			"duration_ms", time.Since(started).Milliseconds(),
		)
		r.recordRuntimeToolTrace("execute_tool_failed", map[string]interface{}{
			"tool_use_id":       tu.ToolUseID,
			"tool_name":         tu.ToolName,
			"input_bytes":       len(effectiveInput),
			"input_fingerprint": runtimeToolInputFingerprint(tu.ToolName, effectiveInput),
			"output_bytes":      len(output),
			"duration_ms":       time.Since(started).Milliseconds(),
			"error":             err.Error(),
		})

		pluginTool := meta.PluginTool
		r.recordToolErrorDiagnostics(ToolErrorDiagnosticEvent{
			ToolUseID:     tu.ToolUseID,
			Iteration:     r.currentIteration,
			ToolName:      tu.ToolName,
			Input:         effectiveInput,
			RawOutput:     output,
			FailureOutput: failureOutput,
			Error:         err.Error(),
			DurationMs:    time.Since(started).Milliseconds(),
			PluginTool:    &pluginTool,
		})

		// Post-failure hook: notify hooks about the error
		if r.hookRunner != nil {
			var postFailResult *HookResult
			if r.hookProgressReporter != nil {
				postFailResult = r.hookRunner.RunPostToolUseFailureWithContext(tu.ToolName, effectiveInput, failureOutput, abortSignal, r.hookProgressReporter)
			} else {
				postFailResult = r.hookRunner.RunPostToolUseFailure(tu.ToolName, effectiveInput, failureOutput, abortSignal)
			}
			r.recordHookTelemetry("post_tool_use_failure", tu.ToolName, postFailResult)

			// Merge post-failure hook messages into error output
			output = mergeHookFeedback(append(preHookMessages, postFailResult.Messages...), failureOutput, true)
			return types.NewToolResult(tu.ToolUseID, tu.ToolName, output, true), nil
		}

		// Fallback when no hook runner — return error directly
		output = mergeHookFeedback(preHookMessages, failureOutput, true)
		return types.NewToolResult(tu.ToolUseID, tu.ToolName, output, true), nil
	}

	r.InferAutoByTasteFromToolResult(tu.ToolName, effectiveInput, output)

	// Post-tool hook (success path)
	var postHookMessages []string
	if r.hookRunner != nil {
		var postHookResult *HookResult
		if r.hookProgressReporter != nil {
			postHookResult = r.hookRunner.RunPostToolUseWithContext(tu.ToolName, effectiveInput, output, abortSignal, r.hookProgressReporter)
		} else {
			postHookResult = r.hookRunner.RunPostToolUse(tu.ToolName, effectiveInput, output, abortSignal)
		}
		r.recordHookTelemetry("post_tool_use", tu.ToolName, postHookResult)
		postHookMessages = postHookResult.Messages
	}

	// Merge hook feedback into tool output
	output = mergeHookFeedback(append(preHookMessages, postHookMessages...), output, false)

	// Record tool finished telemetry (success path)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordToolFinishedWithDuration(r.currentIteration, tu.ToolName, false, time.Since(started).Milliseconds())
	}
	r.logInfo("tool.completed",
		"session_id", r.session.SessionID,
		"iteration", r.currentIteration,
		"tool_name", tu.ToolName,
		"duration_ms", time.Since(started).Milliseconds(),
		"output_bytes", len(output),
	)
	r.recordRuntimeToolTrace("execute_tool_done", map[string]interface{}{
		"tool_use_id":       tu.ToolUseID,
		"tool_name":         tu.ToolName,
		"input_bytes":       len(effectiveInput),
		"input_fingerprint": runtimeToolInputFingerprint(tu.ToolName, effectiveInput),
		"output_bytes":      len(output),
		"duration_ms":       time.Since(started).Milliseconds(),
	})

	imagePaths := ImagePathsForToolResult(tu.ToolName, output)
	return types.NewToolResultWithImages(tu.ToolUseID, tu.ToolName, output, false, imagePaths), nil
}

// ConversationRuntime.recordHookTelemetry implements the record hook telemetry operation for
// the ConversationRuntime receiver.
func (r *ConversationRuntime) recordHookTelemetry(phase string, toolName string, result *HookResult) {
	if r == nil || r.sessionTracer == nil || result == nil {
		return
	}
	outcome := "ok"
	switch {
	case result.Cancel:
		outcome = "cancel"
	case result.Deny:
		outcome = "deny"
	case result.Fail:
		outcome = "fail"
	}
	r.sessionTracer.RecordHookResult(
		r.currentIteration,
		phase,
		toolName,
		outcome,
		len(result.Messages),
		result.ModifyInput != nil,
		result.Permission != nil,
	)
}

// repairableToolFailureOutput implements the repairable tool failure output operation.
func repairableToolFailureOutput(output string, err error) string {
	errText := fmt.Sprintf("Error: %v", err)
	trimmedOutput := strings.TrimSpace(output)
	if trimmedOutput == "" {
		return "Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\n" + errText
	}
	if strings.Contains(trimmedOutput, errText) {
		return "Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\nOutput:\n" + strings.TrimRight(output, "\n")
	}
	return "Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\nOutput:\n" +
		strings.TrimRight(output, "\n") + "\n" + errText
}

// ConversationRuntime.invalidatePromptContextIfMutating implements the invalidate prompt
// context if mutating operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) invalidatePromptContextIfMutating(toolName string) {
	if r == nil || r.promptContextProvider == nil {
		return
	}
	if !toolMayMutateWorkspace(toolName) {
		return
	}
	invalidator, ok := r.promptContextProvider.(promptContextInvalidator)
	if !ok {
		return
	}
	invalidator.Invalidate()
}

// toolMayMutateWorkspace implements the tool may mutate workspace operation.
func toolMayMutateWorkspace(toolName string) bool {
	switch NormalizeToolName(toolName) {
	case "bash", "powershell", "cmd", "write_file", "edit_file", "notebook_edit", "config", "knowledge_graph_build", "knowledge_graph_update", "knowledge_graph_embed":
		return true
	default:
		return false
	}
}

// mergeHookFeedback merges hook messages into tool output, following the Rust pattern.
func mergeHookFeedback(messages []string, output string, isError bool) string {
	if len(messages) == 0 {
		return output
	}

	var sections []string
	if strings.TrimSpace(output) != "" {
		sections = append(sections, output)
	}
	label := "Hook feedback (error)"
	if !isError {
		label = "Hook feedback"
	}
	sections = append(sections, fmt.Sprintf("%s:\n%s", label, strings.Join(messages, "\n")))
	return strings.Join(sections, "\n\n")
}
