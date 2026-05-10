package main

import (
	"strings"
	"time"

	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

type multiTelemetrySink struct {
	sinks []runtimepkg.TelemetrySink
}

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

func (s monitorTelemetrySink) Record(event runtimepkg.TelemetryEvent) error {
	if s.agent == nil {
		return nil
	}
	messageType, payload, ok := monitorPayloadFromTelemetryEvent(event, s.workspace)
	if !ok {
		return nil
	}
	s.agent.RecordEvent(messageType, payload)
	return nil
}

func monitorPayloadFromTelemetryEvent(event runtimepkg.TelemetryEvent, workspace string) (string, monitorpkg.EventPayload, bool) {
	if event.SessionTraceRecord == nil {
		return "", monitorpkg.EventPayload{}, false
	}
	return monitorPayloadFromSessionTrace(*event.SessionTraceRecord, workspace)
}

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
	if isError, ok := boolAttribute(attrs, "is_error"); ok && isError {
		payload.Severity = "error"
	} else if strings.Contains(strings.ToLower(record.Name), "failed") {
		payload.Severity = "error"
	}
	return monitorMessageTypeForTrace(record.Name), payload, true
}

func monitorMessageTypeForTrace(name string) string {
	switch name {
	case "tool_execution_started", "tool_execution_finished":
		return monitorpkg.MessageToolEvent
	case "turn_started", "assistant_iteration_completed", "turn_completed", "turn_failed",
		"http_request_started", "http_request_succeeded", "http_request_failed":
		return monitorpkg.MessageTurnEvent
	case "context_compaction", "provider_context_projection", "analytics":
		return monitorpkg.MessageSessionEvent
	default:
		return monitorpkg.MessageSessionEvent
	}
}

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

func shouldDropMonitorTraceAttribute(key string) bool {
	switch key {
	case "user_input", "raw_input", "raw_output", "input", "output", "prompt", "content", "text":
		return true
	default:
		return false
	}
}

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

func boolAttribute(attrs map[string]any, key string) (bool, bool) {
	value, ok := attrs[key]
	if !ok {
		return false, false
	}
	v, ok := value.(bool)
	return v, ok
}

func timeFromUnixMillis(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.Unix(0, ms*int64(time.Millisecond)).UTC()
}

func truncateMonitorMessage(text string) string {
	text = strings.TrimSpace(text)
	const max = 512
	if len(text) <= max {
		return text
	}
	return text[:max]
}
