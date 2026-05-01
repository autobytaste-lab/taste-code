// SessionTracer / JsonlTelemetrySink writes per-session JSONL trace of tool calls, LLM usage, compaction events, and errors for debugging. Traces are scoped to session IDs with configurable flush intervals.
package runtime

import (
	"sync"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
)

// SessionTracer records telemetry events during conversation turns.
type SessionTracer struct {
	sessionID string
	sink      TelemetrySink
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
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"iteration": iteration,
		"tool_name": toolName,
		"is_error":  isError,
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

// RecordTurnFailed records that a turn has failed.
func (t *SessionTracer) RecordTurnFailed(iteration int, errMsg string) {
	if t.sink == nil {
		return
	}
	attrs := map[string]interface{}{
		"iteration": iteration,
		"error":     errMsg,
	}
	t.record("turn_failed", attrs)
}

// record is an internal helper that records a session trace event.
func (t *SessionTracer) record(name string, attributes map[string]interface{}) {
	if t.sink == nil {
		return
	}
	record := SessionTraceRecord{
		SessionID:   t.sessionID,
		Name:        name,
		TimestampMs: currentTimestampMs(),
		Attributes:  attributes,
	}
	event := NewSessionTraceTelemetryEvent(record)
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.sink.Record(event); err != nil {
		logger.Default().Error("telemetry.record_failed", err, "event_name", name, "session_id", t.sessionID)
	}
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
	if t.sink == nil {
		return
	}
	event := NewHTTPRequestSucceededEvent(t.sessionID, attempt, method, path, status, requestID, attributes)

	traceAttrs := mergeTraceFields(method, path, attempt, attributes)
	traceAttrs["status"] = status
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
	if t.sink == nil {
		return
	}
	event := NewHTTPRequestFailedEvent(t.sessionID, attempt, method, path, error, retryable, attributes)

	traceAttrs := mergeTraceFields(method, path, attempt, attributes)
	traceAttrs["error"] = error
	traceAttrs["retryable"] = retryable
	t.record("http_request_failed", traceAttrs)

	if err := t.sink.Record(event); err != nil {
		logger.Default().Error("telemetry.http_request_failed_failed", err, "session_id", t.sessionID)
	}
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
