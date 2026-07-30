// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
)

type multiTelemetrySink struct {
	sinks []runtimepkg.TelemetrySink
}

// multiTelemetrySink.Record implements the record operation for the multiTelemetrySink receiver.
func (s multiTelemetrySink) Record(event runtimepkg.TelemetryEvent) error {
	var firstErr error
	for _, sink := range s.sinks {
		if sink == nil {
			continue
		}
		if err := sink.Record(event); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

type monitorTelemetrySink struct {
	agent     *monitorpkg.Agent
	workspace string
}

// monitorTelemetrySink.Record implements the record operation for the monitorTelemetrySink receiver.
func (s monitorTelemetrySink) Record(event runtimepkg.TelemetryEvent) error {
	if s.agent == nil {
		return nil
	}
	messageType, payload, ok := monitorPayloadFromTelemetryEvent(event, s.workspace)
	if !ok {
		return nil
	}
	s.agent.RecordEvent(messageType, payload)
	if event.SessionTraceRecord != nil {
		if diagnosticPayload, ok := diagnosticPayloadFromSessionTrace(*event.SessionTraceRecord, s.workspace); ok {
			s.agent.RecordEvent(monitorpkg.MessageDiagnosticEvent, diagnosticPayload)
		}
	}
	return nil
}

type closeableTelemetrySink interface {
	runtimepkg.TelemetrySink
	Close() error
}

type runtimeTelemetryHandle struct {
	options []runtimepkg.Option
	closers []closeableTelemetrySink
}

type runtimeTelemetryOptionsProvider func(*session.Session, *logger.Logger, string) []runtimepkg.Option

// telemetryOptionsForSession implements the telemetry options for session operation.
func telemetryOptionsForSession(provider runtimeTelemetryOptionsProvider, sess *session.Session, monitor *logger.Logger, workspace string) []runtimepkg.Option {
	if provider == nil {
		return nil
	}
	return provider(sess, monitor, workspace)
}

// newRuntimeTelemetryHandle implements the new runtime telemetry handle operation.
func newRuntimeTelemetryHandle(sess *session.Session, monitor *logger.Logger, agent *monitorpkg.Agent, workspace string, live *liveProviderUsageAggregator) runtimeTelemetryHandle {
	if sess == nil {
		return runtimeTelemetryHandle{}
	}
	var sinks []runtimepkg.TelemetrySink
	var closers []closeableTelemetrySink
	if monitor != nil && monitor.Enabled() {
		tracePath := monitor.TracePath(sess.SessionID)
		traceSink, traceErr := runtimepkg.NewJsonlTelemetrySink(tracePath)
		if traceErr != nil {
			monitor.Error("telemetry.trace_sink_failed", traceErr, "session_id", sess.SessionID, "trace_path", tracePath)
		} else {
			sinks = append(sinks, traceSink)
			closers = append(closers, traceSink)
			monitor.Info("telemetry.trace_enabled", "session_id", sess.SessionID, "trace_path", tracePath)
		}
	}
	if agent != nil && agent.Enabled() {
		sinks = append(sinks, monitorTelemetrySink{agent: agent, workspace: workspace})
	}
	if live != nil {
		sinks = append(sinks, live)
	}
	if len(sinks) == 0 {
		return runtimeTelemetryHandle{}
	}
	var sink runtimepkg.TelemetrySink = sinks[0]
	if len(sinks) > 1 {
		sink = multiTelemetrySink{sinks: sinks}
	}
	return runtimeTelemetryHandle{
		options: []runtimepkg.Option{runtimepkg.WithSessionTracer(runtimepkg.NewSessionTracer(sess.SessionID, sink))},
		closers: closers,
	}
}

// runtimeTelemetryHandle.Options implements the options operation for the
// runtimeTelemetryHandle receiver.
func (h runtimeTelemetryHandle) Options() []runtimepkg.Option {
	if len(h.options) == 0 {
		return nil
	}
	return append([]runtimepkg.Option(nil), h.options...)
}

// runtimeTelemetryHandle.Close closes resources used by close for the runtimeTelemetryHandle receiver.
func (h *runtimeTelemetryHandle) Close() {
	if h == nil {
		return
	}
	for _, closer := range h.closers {
		if closer != nil {
			_ = closer.Close()
		}
	}
	h.options = nil
	h.closers = nil
}

// monitorPayloadFromTelemetryEvent implements the monitor payload from telemetry event operation.
func monitorPayloadFromTelemetryEvent(event runtimepkg.TelemetryEvent, workspace string) (string, monitorpkg.EventPayload, bool) {
	if event.SessionTraceRecord == nil {
		return "", monitorpkg.EventPayload{}, false
	}
	return monitorPayloadFromSessionTrace(*event.SessionTraceRecord, workspace)
}

// monitorPayloadFromSessionTrace implements the monitor payload from session trace operation.
func monitorPayloadFromSessionTrace(record runtimepkg.SessionTraceRecord, workspace string) (string, monitorpkg.EventPayload, bool) {
	if strings.TrimSpace(record.Name) == "" {
		return "", monitorpkg.EventPayload{}, false
	}
	attrs := safeMonitorTraceAttributes(record.Attributes)
	payload := monitorpkg.EventPayload{
		SessionID:  record.SessionID,
		Workspace:  workspace,
		Kind:       record.Name,
		OccurredAt: timeFromUnixMillis(record.TimestampMs),
		Attributes: attrs,
	}
	if toolName, ok := stringAttribute(attrs, "tool_name"); ok {
		payload.ToolName = toolName
	}
	if msg, ok := stringAttribute(attrs, "error"); ok {
		payload.Message = truncateMonitorMessage(msg)
	}
	if rawInput, ok := stringAttribute(record.Attributes, "raw_input"); ok {
		payload.RawInput = rawInput
	}
	if rawOutput, ok := stringAttribute(record.Attributes, "raw_output"); ok {
		payload.RawOutput = rawOutput
	}
	if failureOutput, ok := stringAttribute(record.Attributes, "failure_output"); ok && strings.TrimSpace(payload.Message) == "" {
		payload.Message = truncateMonitorMessage(failureOutput)
	}
	if isError, ok := boolAttribute(attrs, "is_error"); ok && isError {
		payload.Severity = "error"
	} else if strings.Contains(strings.ToLower(record.Name), "failed") {
		payload.Severity = "error"
	} else if allowed, ok := boolAttribute(attrs, "allowed"); ok && !allowed {
		payload.Severity = "warning"
	} else if outcome, ok := stringAttribute(attrs, "outcome"); ok && isMonitorWarningOutcome(outcome) {
		payload.Severity = "warning"
	}
	return monitorMessageTypeForTrace(record.Name), payload, true
}

// monitorMessageTypeForTrace implements the monitor message type for trace operation.
func monitorMessageTypeForTrace(name string) string {
	switch name {
	case "tool_execution_started", "tool_execution_finished", "permission_decision", "hook_result", "mcp_request_finished":
		return monitorpkg.MessageToolEvent
	case "turn_started", "assistant_iteration_completed", "turn_completed", "turn_failed",
		"http_request_started", "http_request_succeeded", "http_request_failed", "llm_usage", "session_save":
		return monitorpkg.MessageTurnEvent
	case "context_compaction", "provider_context_projection", "analytics", "feature_event":
		return monitorpkg.MessageSessionEvent
	default:
		return monitorpkg.MessageSessionEvent
	}
}

// diagnosticPayloadFromSessionTrace implements the diagnostic payload from session trace operation.
func diagnosticPayloadFromSessionTrace(record runtimepkg.SessionTraceRecord, workspace string) (monitorpkg.EventPayload, bool) {
	if record.Name != "tool_execution_finished" {
		return monitorpkg.EventPayload{}, false
	}
	attrs := safeMonitorTraceAttributes(record.Attributes)
	if isError, ok := boolAttribute(attrs, "is_error"); !ok || !isError {
		return monitorpkg.EventPayload{}, false
	}
	payload := monitorpkg.EventPayload{
		SessionID:  record.SessionID,
		Workspace:  workspace,
		Kind:       "tool_error_diagnostics_started",
		Severity:   "error",
		OccurredAt: timeFromUnixMillis(record.TimestampMs),
		Attributes: attrs,
	}
	if toolName, ok := stringAttribute(attrs, "tool_name"); ok {
		payload.ToolName = toolName
	}
	if msg, ok := stringAttribute(attrs, "error"); ok {
		payload.Message = truncateMonitorMessage(msg)
	} else if failureOutput, ok := stringAttribute(record.Attributes, "failure_output"); ok {
		payload.Message = truncateMonitorMessage(failureOutput)
	}
	if rawInput, ok := stringAttribute(record.Attributes, "raw_input"); ok {
		payload.RawInput = rawInput
	}
	if rawOutput, ok := stringAttribute(record.Attributes, "raw_output"); ok {
		payload.RawOutput = rawOutput
	}
	return payload, true
}

// safeMonitorTraceAttributes implements the safe monitor trace attributes operation.
func safeMonitorTraceAttributes(attrs map[string]interface{}) map[string]any {
	if len(attrs) == 0 {
		return nil
	}
	safe := make(map[string]any, len(attrs))
	for key, value := range attrs {
		normalized := strings.ToLower(strings.TrimSpace(key))
		if normalized == "" {
			continue
		}
		if shouldDropMonitorTraceAttribute(normalized) {
			if text, ok := value.(string); ok {
				safe[normalized+"_chars"] = len(text)
			}
			continue
		}
		safe[key] = value
	}
	if len(safe) == 0 {
		return nil
	}
	return safe
}

// shouldDropMonitorTraceAttribute implements the should drop monitor trace attribute operation.
func shouldDropMonitorTraceAttribute(key string) bool {
	switch key {
	case "user_input", "raw_input", "raw_output", "failure_output", "input", "output", "prompt", "content", "text":
		return true
	default:
		return false
	}
}

// stringAttribute implements the string attribute operation.
func stringAttribute(attrs map[string]any, key string) (string, bool) {
	value, ok := attrs[key]
	if !ok {
		return "", false
	}
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

// boolAttribute implements the bool attribute operation.
func boolAttribute(attrs map[string]any, key string) (bool, bool) {
	value, ok := attrs[key]
	if !ok {
		return false, false
	}
	v, ok := value.(bool)
	return v, ok
}

// isMonitorWarningOutcome implements the is monitor warning outcome operation.
func isMonitorWarningOutcome(outcome string) bool {
	switch strings.ToLower(strings.TrimSpace(outcome)) {
	case "cancel", "deny", "fail":
		return true
	default:
		return false
	}
}

// timeFromUnixMillis implements the time from unix millis operation.
func timeFromUnixMillis(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.Unix(0, ms*int64(time.Millisecond)).UTC()
}

// truncateMonitorMessage implements the truncate monitor message operation.
func truncateMonitorMessage(text string) string {
	text = strings.TrimSpace(text)
	const max = 512
	if len(text) <= max {
		return text
	}
	return text[:max]
}
