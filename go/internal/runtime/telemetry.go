// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SessionTracer / JsonlTelemetrySink writes per-session JSONL trace of tool calls, LLM usage, compaction events, and errors for debugging. Traces are scoped to session IDs with configurable flush intervals.
package runtime

import (
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// SessionTracer records telemetry events during conversation turns.
type SessionTracer struct {
	sessionID string
	sink      TelemetrySink
	sequence  uint64
	mu        sync.Mutex
}

// NewSessionTracer creates a new session tracer.
func NewSessionTracer(sessionID string, sink TelemetrySink) *SessionTracer {
	return &SessionTracer{
		sessionID: sessionID,
		sink:      sink,
	}
}

// SessionID returns the session ID for this tracer.
func (t *SessionTracer) SessionID() string {
	return t.sessionID
}

// RecordTurnStarted records that a turn has begun with the given user input.
func (t *SessionTracer) RecordTurnStarted(userInput string) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"user_input": userInput,
	}
	t.record("turn_started", attrs)
}

// RecordAssistantIteration records that an assistant iteration completed.
func (t *SessionTracer) RecordAssistantIteration(iteration int, blockCount int, pendingToolUseCount int) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"iteration":              iteration,
		"assistant_blocks":       blockCount,
		"pending_tool_use_count": pendingToolUseCount,
	}
	t.record("assistant_iteration_completed", attrs)
}

// RecordToolStarted records that a tool execution has started.
func (t *SessionTracer) RecordToolStarted(iteration int, toolName string) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"iteration": iteration,
		"tool_name": toolName,
	}
	t.record("tool_execution_started", attrs)
}

// RecordToolFinished records that a tool execution has finished.
func (t *SessionTracer) RecordToolFinished(iteration int, toolName string, isError bool) {
	t.RecordToolFinishedWithDuration(iteration, toolName, isError, -1)
}

// RecordToolFinishedWithDuration records that a tool execution has finished with elapsed runtime.
func (t *SessionTracer) RecordToolFinishedWithDuration(iteration int, toolName string, isError bool, durationMs int64) {
	t.recordToolFinished(iteration, toolName, isError, durationMs, "", "", "", "")
}

// RecordToolResultContext records how much of a tool result is kept in the provider-facing
// transcript after local/session compaction.
func (t *SessionTracer) RecordToolResultContext(iteration int, toolName string, rawOutput string, providerOutput string, compacted bool) {
	if t.sink == nil {
		return
	}
	rawTokens := estimateRuntimeSerializedTokens(rawOutput)
	providerTokens := estimateRuntimeSerializedTokens(providerOutput)
	rawBytes := len(rawOutput)
	providerBytes := len(providerOutput)
	attrs := map[string]interface{}{
		"iteration":              iteration,
		"tool_name":              toolName,
		"raw_output_bytes":       rawBytes,
		"provider_output_bytes":  providerBytes,
		"raw_output_tokens":      rawTokens,
		"provider_output_tokens": providerTokens,
		"saved_output_tokens":    max(0, rawTokens-providerTokens),
		"compacted":              compacted,
	}
	if rawTokens > 0 {
		attrs["compaction_ratio"] = float64(providerTokens) / float64(rawTokens)
	}
	t.record("tool_result_context", attrs)
}

// RecordToolFailedWithDetails records a failed tool execution with local-only
// diagnostic detail. Raw input and output are useful for monitor debugging and
// are redacted by the monitor coordinator before storage.
func (t *SessionTracer) RecordToolFailedWithDetails(iteration int, toolName string, durationMs int64, rawInput string, rawOutput string, failureOutput string, errMsg string) {
	t.recordToolFinished(iteration, toolName, true, durationMs, rawInput, rawOutput, failureOutput, errMsg)
}

// SessionTracer.recordToolFinished implements the record tool finished operation for the
// SessionTracer receiver.
func (t *SessionTracer) recordToolFinished(iteration int, toolName string, isError bool, durationMs int64, rawInput string, rawOutput string, failureOutput string, errMsg string) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"iteration": iteration,
		"tool_name": toolName,
		"is_error":  isError,
	}
	if durationMs >= 0 {
		attrs["duration_ms"] = durationMs
	}
	if isError {
		if errMsg != "" {
			attrs["error"] = errMsg
		}
		if rawInput != "" {
			attrs["raw_input"] = rawInput
		}
		if rawOutput != "" {
			attrs["raw_output"] = rawOutput
		}
		if failureOutput != "" {
			attrs["failure_output"] = failureOutput
		}
	}
	t.record("tool_execution_finished", attrs)
}

// RecordTurnCompleted records that a turn has completed successfully.
func (t *SessionTracer) RecordTurnCompleted(iterations int, assistantMsgCount int, toolResultCount int, promptCacheEventCount int) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"iterations":          iterations,
		"assistant_messages":  assistantMsgCount,
		"tool_results":        toolResultCount,
		"prompt_cache_events": promptCacheEventCount,
	}
	t.record("turn_completed", attrs)
}

// RecordLLMUsage records provider token usage observed during an assistant iteration.
func (t *SessionTracer) RecordLLMUsage(iteration int, provider string, model string, usage types.TokenUsage) {
	if t.sink == nil {
		return
	}
	totalTokens := usage.TotalTokens
	if totalTokens == 0 {
		totalTokens = usage.InputTokens + usage.OutputTokens + usage.CacheCreation + usage.CacheReadInput
	}
	attrs := map[string]interface{}{
		"iteration":               iteration,
		"provider":                provider,
		"model":                   model,
		"input_tokens":            usage.InputTokens,
		"output_tokens":           usage.OutputTokens,
		"cache_creation_tokens":   usage.CacheCreation,
		"cache_read_input_tokens": usage.CacheReadInput,
		"total_tokens":            totalTokens,
	}
	t.record("llm_usage", attrs)
}

// RecordFeatureEvent records a safe feature-level event for operational monitoring.
func (t *SessionTracer) RecordFeatureEvent(namespace, action string, attributes map[string]interface{}) {
	if t.sink == nil {
		return
	}
	attrs := cloneTraceAttributes(attributes)
	if attrs == nil {
		attrs = map[string]interface{}{}
	}
	attrs["namespace"] = namespace
	attrs["action"] = action
	t.record("feature_event", attrs)
}

// RecordHookResult records hook outcomes without raw tool input or output.
func (t *SessionTracer) RecordHookResult(iteration int, phase string, toolName string, outcome string, messageCount int, modifiedInput bool, permissionOverride bool) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"iteration":           iteration,
		"phase":               phase,
		"tool_name":           toolName,
		"outcome":             outcome,
		"message_count":       messageCount,
		"modified_input":      modifiedInput,
		"permission_override": permissionOverride,
	}
	t.record("hook_result", attrs)
}

// RecordPermissionDecision records a tool authorization decision.
func (t *SessionTracer) RecordPermissionDecision(iteration int, toolName string, activeMode string, allowed bool, reason string) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"iteration":   iteration,
		"tool_name":   toolName,
		"active_mode": activeMode,
		"allowed":     allowed,
	}
	if reason != "" {
		attrs["reason"] = truncateTraceString(reason, 256)
	}
	t.record("permission_decision", attrs)
}

// RecordTurnFailed records that a turn has failed.
func (t *SessionTracer) RecordTurnFailed(iteration int, errMsg string) {
	t.RecordTurnFailedWithStage(iteration, "", errMsg)
}

// RecordTurnFailedWithStage records that a turn has failed at a specific stage.
func (t *SessionTracer) RecordTurnFailedWithStage(iteration int, stage string, errMsg string) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"iteration": iteration,
		"error":     errMsg,
	}
	if stage != "" {
		attrs["stage"] = stage
	}
	t.record("turn_failed", attrs)
}

// RecordContextCompaction records a session compaction decision that changed
// the active conversation context or wrote a backup for later recovery.
func (t *SessionTracer) RecordContextCompaction(stage string, event *types.AutoCompactionEvent) {
	if t.sink == nil || event == nil {
		return
	}
	attrs := map[string]interface{}{
		"stage":                 stage,
		"removed_message_count": event.RemovedMessageCount,
		"reason":                event.Reason,
		"task_kind":             event.TaskKind,
		"before_tokens":         event.BeforeTokens,
		"after_tokens":          event.AfterTokens,
		"required_free_tokens":  event.RequiredFreeTokens,
		"available_free_tokens": event.AvailableFreeTokens,
		"pressure":              event.Pressure,
	}
	if event.BackupPath != "" {
		attrs["backup_path"] = event.BackupPath
	}
	if event.BeforeTokens > 0 && event.AfterTokens > 0 {
		attrs["saved_tokens"] = max(0, event.BeforeTokens-event.AfterTokens)
	}
	t.record("context_compaction", attrs)
}

// RecordProviderContextProjection records provider-facing transcript projection,
// where large local messages stay in the session but are shortened before send.
func (t *SessionTracer) RecordProviderContextProjection(originalTokens, projectedTokens, originalMessages, projectedMessages int) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"original_tokens":    originalTokens,
		"projected_tokens":   projectedTokens,
		"saved_tokens":       max(0, originalTokens-projectedTokens),
		"original_messages":  originalMessages,
		"projected_messages": projectedMessages,
	}
	t.record("provider_context_projection", attrs)
}

// record is an internal helper that records a session trace event.
func (t *SessionTracer) record(name string, attributes map[string]interface{}) {
	if t.sink == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	record := SessionTraceRecord{
		SessionID:   t.sessionID,
		Sequence:    t.sequence,
		Name:        name,
		TimestampMs: currentTimestampMs(),
		Attributes:  cloneTraceAttributes(attributes),
	}
	t.sequence++
	event := NewSessionTraceTelemetryEvent(record)
	if err := t.sink.Record(event); err != nil {
		logger.Default().Error("telemetry.record_failed", err, "event_name", name, "session_id", t.sessionID)
	}
}

// cloneTraceAttributes implements the clone trace attributes operation.
func cloneTraceAttributes(attrs map[string]interface{}) map[string]interface{} {
	if attrs == nil {
		return nil
	}
	cloned := make(map[string]interface{}, len(attrs))
	for k, v := range attrs {
		cloned[k] = v
	}
	return cloned
}

// truncateTraceString implements the truncate trace string operation.
func truncateTraceString(value string, maxLen int) string {
	if maxLen <= 0 || len(value) <= maxLen {
		return value
	}
	return value[:maxLen]
}

// RecordFeatureTelemetry records a safe feature-level event on the runtime's
// configured telemetry tracer, when telemetry is enabled.
func (r *ConversationRuntime) RecordFeatureTelemetry(namespace, action string, attributes map[string]interface{}) {
	if r == nil || r.sessionTracer == nil {
		return
	}
	r.sessionTracer.RecordFeatureEvent(namespace, action, attributes)
}

// RecordHTTPRequestStarted records an HTTP request that has begun.
func (t *SessionTracer) RecordHTTPRequestStarted(attempt uint32, method, path string, attributes map[string]interface{}) {
	if t.sink == nil {
		return
	}
	event := NewHTTPRequestStartedEvent(t.sessionID, attempt, method, path, attributes)
	t.record("http_request_started", mergeTraceFields(method, path, attempt, attributes))
	if err := t.sink.Record(event); err != nil {
		logger.Default().Error("telemetry.http_request_started_failed", err, "session_id", t.sessionID)
	}
}

// RecordHTTPRequestSucceeded records a successful HTTP request.
func (t *SessionTracer) RecordHTTPRequestSucceeded(attempt uint32, method, path string, status uint16, requestID *string, attributes map[string]interface{}) {
	t.RecordHTTPRequestSucceededWithDuration(attempt, method, path, status, requestID, attributes, -1)
}

// RecordHTTPRequestSucceededWithDuration records a successful HTTP request with elapsed runtime.
func (t *SessionTracer) RecordHTTPRequestSucceededWithDuration(attempt uint32, method, path string, status uint16, requestID *string, attributes map[string]interface{}, durationMs int64) {
	if t.sink == nil {
		return
	}
	event := NewHTTPRequestSucceededEvent(t.sessionID, attempt, method, path, status, requestID, attributes)

	traceAttrs := mergeTraceFields(method, path, attempt, attributes)
	traceAttrs["status"] = status
	addDurationTraceField(traceAttrs, durationMs)
	if requestID != nil {
		traceAttrs["request_id"] = *requestID
	}
	t.record("http_request_succeeded", traceAttrs)

	if err := t.sink.Record(event); err != nil {
		logger.Default().Error("telemetry.http_request_succeeded_failed", err, "session_id", t.sessionID)
	}
}

// RecordHTTPRequestFailed records a failed HTTP request.
func (t *SessionTracer) RecordHTTPRequestFailed(attempt uint32, method, path, error string, retryable bool, attributes map[string]interface{}) {
	t.RecordHTTPRequestFailedWithDuration(attempt, method, path, error, retryable, attributes, -1)
}

// RecordHTTPRequestFailedWithDuration records a failed HTTP request with elapsed runtime.
func (t *SessionTracer) RecordHTTPRequestFailedWithDuration(attempt uint32, method, path, error string, retryable bool, attributes map[string]interface{}, durationMs int64) {
	if t.sink == nil {
		return
	}
	event := NewHTTPRequestFailedEvent(t.sessionID, attempt, method, path, error, retryable, attributes)

	traceAttrs := mergeTraceFields(method, path, attempt, attributes)
	traceAttrs["error"] = error
	traceAttrs["retryable"] = retryable
	addDurationTraceField(traceAttrs, durationMs)
	t.record("http_request_failed", traceAttrs)

	if err := t.sink.Record(event); err != nil {
		logger.Default().Error("telemetry.http_request_failed_failed", err, "session_id", t.sessionID)
	}
}

// RecordMCPRequest records MCP request duration and outcome without raw arguments or results.
func (t *SessionTracer) RecordMCPRequest(toolName string, serverName string, method string, mcpTool string, durationMs int64, errMsg string) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"tool_name": toolName,
		"is_error":  errMsg != "",
	}
	if serverName != "" {
		attrs["mcp_server"] = serverName
	}
	if method != "" {
		attrs["mcp_method"] = method
	}
	if mcpTool != "" {
		attrs["mcp_tool"] = mcpTool
	}
	addDurationTraceField(attrs, durationMs)
	if errMsg != "" {
		attrs["error"] = errMsg
	}
	t.record("mcp_request_finished", attrs)
}

// RecordSessionSave records session persistence duration and outcome without file contents.
func (t *SessionTracer) RecordSessionSave(path string, durationMs int64, errMsg string) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"path":     path,
		"is_error": errMsg != "",
	}
	addDurationTraceField(attrs, durationMs)
	if errMsg != "" {
		attrs["error"] = errMsg
	}
	t.record("session_save", attrs)
}

// RecordAnalytics records an analytics event.
func (t *SessionTracer) RecordAnalytics(namespace, action string, properties map[string]interface{}) {
	if t.sink == nil {
		return
	}
	event := AnalyticsEvent{
		Namespace:  namespace,
		Action:     action,
		Properties: properties,
	}

	attrs := make(map[string]interface{})
	for k, v := range properties {
		attrs[k] = v
	}
	attrs["namespace"] = namespace
	attrs["action"] = action
	t.record("analytics", attrs)

	if err := t.sink.Record(NewAnalyticsTelemetryEvent(event)); err != nil {
		logger.Default().Error("telemetry.analytics_failed", err, "session_id", t.sessionID)
	}
}

// mergeTraceFields merges common HTTP trace fields into the attributes map.
func mergeTraceFields(method, path string, attempt uint32, attrs map[string]interface{}) map[string]interface{} {
	if attrs == nil {
		attrs = make(map[string]interface{})
	}
	attrs["method"] = method
	attrs["path"] = path
	attrs["attempt"] = attempt
	return attrs
}

// addDurationTraceField implements the add duration trace field operation.
func addDurationTraceField(attrs map[string]interface{}, durationMs int64) {
	if attrs == nil || durationMs < 0 {
		return
	}
	attrs["duration_ms"] = durationMs
}

// durationSinceMillis implements the duration since millis operation.
func durationSinceMillis(start time.Time) int64 {
	if start.IsZero() {
		return 0
	}
	ms := time.Since(start).Milliseconds()
	if ms < 0 {
		return 0
	}
	return ms
}
