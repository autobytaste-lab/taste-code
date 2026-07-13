// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import (
	"encoding/json"
	"regexp"
	"strings"
)

const redactedValue = "[REDACTED]"

var secretAssignmentPattern = regexp.MustCompile(`(?i)\b(api[_-]?key|authorization|bearer|password|secret|token)\b\s*[:=]\s*([^\s,;]+)`)
var bearerTokenPattern = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)

// redactMonitorEnvelopePayload implements the redact monitor envelope payload operation.
func redactMonitorEnvelopePayload(env Envelope) Envelope {
	switch env.Type {
	case MessageSessionEvent, MessageTurnEvent, MessageToolEvent, MessageDiagnosticEvent, MessageLogEvent:
		env.Payload = redactMonitorPayload(env.Payload)
	}
	return env
}

// redactMonitorPayload implements the redact monitor payload operation.
func redactMonitorPayload(payload json.RawMessage) json.RawMessage {
	var event EventPayload
	if err := json.Unmarshal(payload, &event); err == nil && event.Kind != "" {
		event.RawInput = redactString(event.RawInput)
		event.RawOutput = redactString(event.RawOutput)
		event.Message = redactString(event.Message)
		event.Attributes = redactAttributes(event.Attributes)
		if data, err := json.Marshal(event); err == nil {
			return data
		}
	}

	var generic map[string]any
	if err := json.Unmarshal(payload, &generic); err != nil {
		return payload
	}
	redacted := redactAny(generic)
	data, err := json.Marshal(redacted)
	if err != nil {
		return payload
	}
	return data
}

// redactAttributes implements the redact attributes operation.
func redactAttributes(attrs map[string]any) map[string]any {
	if attrs == nil {
		return nil
	}
	redacted, _ := redactAny(attrs).(map[string]any)
	return redacted
}

// redactAny implements the redact any operation.
func redactAny(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			if isSecretKey(key) && !isTelemetryTokenCountKey(key, item) {
				out[key] = redactedValue
				continue
			}
			out[key] = redactAny(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = redactAny(item)
		}
		return out
	case string:
		return redactString(v)
	default:
		return value
	}
}

// redactString implements the redact string operation.
func redactString(value string) string {
	if value == "" {
		return value
	}
	value = bearerTokenPattern.ReplaceAllString(value, "Bearer "+redactedValue)
	return secretAssignmentPattern.ReplaceAllString(value, "$1="+redactedValue)
}

// isSecretKey implements the is secret key operation.
func isSecretKey(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "-", "_"), " ", "_"))
	return strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "password") ||
		strings.Contains(normalized, "api_key") ||
		normalized == "authorization"
}

// isTelemetryTokenCountKey implements the is telemetry token count key operation.
func isTelemetryTokenCountKey(key string, value any) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "-", "_"), " ", "_"))
	if !(strings.HasSuffix(normalized, "_tokens") ||
		strings.HasSuffix(normalized, "_token_count") ||
		strings.HasSuffix(normalized, "_token_counts") ||
		strings.HasSuffix(normalized, "tokens_total")) {
		return false
	}
	switch value.(type) {
	case float64, float32, int, int64, int32, int16, int8, uint, uint64, uint32, uint16, uint8, json.Number:
		return true
	default:
		return false
	}
}
