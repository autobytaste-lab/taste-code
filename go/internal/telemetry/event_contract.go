// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package telemetry

import "encoding/json"

// AnalyticsEvent represents an analytics event for tracking user behavior.
type AnalyticsEvent struct {
	Namespace  string                 `json:"namespace"`
	Action     string                 `json:"action"`
	Properties map[string]interface{} `json:"properties,omitempty"`
}

// NewAnalyticsEvent creates a new analytics event with the given namespace and action.
func NewAnalyticsEvent(namespace, action string) AnalyticsEvent {
	return AnalyticsEvent{
		Namespace:  namespace,
		Action:     action,
		Properties: make(map[string]interface{}),
	}
}

// WithProperty adds a property to the event.
func (e AnalyticsEvent) WithProperty(key string, value interface{}) AnalyticsEvent {
	e.Properties[key] = value
	return e
}

// SessionTraceRecord represents a single trace record within a session.
type SessionTraceRecord struct {
	SessionID   string                 `json:"session_id"`
	Sequence    uint64                 `json:"sequence"`
	Name        string                 `json:"name"`
	TimestampMs int64                  `json:"timestamp_ms"`
	Attributes  map[string]interface{} `json:"attributes,omitempty"`
}

// TelemetryEvent is a union type representing different kinds of telemetry events.
type TelemetryEvent struct {
	Type                 string                `json:"type"`
	HTTPRequestStarted   *HTTPRequestStarted   `json:"-"`
	HTTPRequestSucceeded *HTTPRequestSucceeded `json:"-"`
	HTTPRequestFailed    *HTTPRequestFailed    `json:"-"`
	AnalyticsEvent       *AnalyticsEvent       `json:"-"`
	SessionTraceRecord   *SessionTraceRecord   `json:"-"`
}

// HTTPRequestStarted represents an HTTP request that has begun.
type HTTPRequestStarted struct {
	SessionID  string                 `json:"session_id"`
	Attempt    uint32                 `json:"attempt"`
	Method     string                 `json:"method"`
	Path       string                 `json:"path"`
	Attributes map[string]interface{} `json:"attributes,omitempty"`
}

// HTTPRequestSucceeded represents a successful HTTP request.
type HTTPRequestSucceeded struct {
	SessionID  string                 `json:"session_id"`
	Attempt    uint32                 `json:"attempt"`
	Method     string                 `json:"method"`
	Path       string                 `json:"path"`
	Status     uint16                 `json:"status"`
	RequestID  *string                `json:"request_id,omitempty"`
	Attributes map[string]interface{} `json:"attributes,omitempty"`
}

// HTTPRequestFailed represents a failed HTTP request.
type HTTPRequestFailed struct {
	SessionID  string                 `json:"session_id"`
	Attempt    uint32                 `json:"attempt"`
	Method     string                 `json:"method"`
	Path       string                 `json:"path"`
	Error      string                 `json:"error"`
	Retryable  bool                   `json:"retryable"`
	Attributes map[string]interface{} `json:"attributes,omitempty"`
}

// NewHTTPRequestStartedEvent creates a TelemetryEvent for an HTTP request start.
func NewHTTPRequestStartedEvent(sessionID string, attempt uint32, method, path string, attrs map[string]interface{}) TelemetryEvent {
	return TelemetryEvent{
		Type:               "http_request_started",
		HTTPRequestStarted: &HTTPRequestStarted{SessionID: sessionID, Attempt: attempt, Method: method, Path: path, Attributes: attrs},
	}
}

// NewHTTPRequestSucceededEvent creates a TelemetryEvent for a successful HTTP request.
func NewHTTPRequestSucceededEvent(sessionID string, attempt uint32, method, path string, status uint16, requestID *string, attrs map[string]interface{}) TelemetryEvent {
	return TelemetryEvent{
		Type:                 "http_request_succeeded",
		HTTPRequestSucceeded: &HTTPRequestSucceeded{SessionID: sessionID, Attempt: attempt, Method: method, Path: path, Status: status, RequestID: requestID, Attributes: attrs},
	}
}

// NewHTTPRequestFailedEvent creates a TelemetryEvent for a failed HTTP request.
func NewHTTPRequestFailedEvent(sessionID string, attempt uint32, method, path, errorMessage string, retryable bool, attrs map[string]interface{}) TelemetryEvent {
	return TelemetryEvent{
		Type:              "http_request_failed",
		HTTPRequestFailed: &HTTPRequestFailed{SessionID: sessionID, Attempt: attempt, Method: method, Path: path, Error: errorMessage, Retryable: retryable, Attributes: attrs},
	}
}

// NewAnalyticsTelemetryEvent creates a TelemetryEvent for an analytics event.
func NewAnalyticsTelemetryEvent(event AnalyticsEvent) TelemetryEvent {
	return TelemetryEvent{Type: "analytics", AnalyticsEvent: &event}
}

// NewSessionTraceTelemetryEvent creates a TelemetryEvent for a session trace record.
func NewSessionTraceTelemetryEvent(record SessionTraceRecord) TelemetryEvent {
	return TelemetryEvent{Type: "session_trace", SessionTraceRecord: &record}
}

// MarshalJSON implements custom JSON marshaling for the TelemetryEvent union type.
func (e TelemetryEvent) MarshalJSON() ([]byte, error) {
	switch e.Type {
	case "http_request_started":
		if e.HTTPRequestStarted != nil {
			return json.Marshal(map[string]interface{}{
				"type":       "http_request_started",
				"session_id": e.HTTPRequestStarted.SessionID,
				"attempt":    e.HTTPRequestStarted.Attempt,
				"method":     e.HTTPRequestStarted.Method,
				"path":       e.HTTPRequestStarted.Path,
				"attributes": e.HTTPRequestStarted.Attributes,
			})
		}
	case "http_request_succeeded":
		if e.HTTPRequestSucceeded != nil {
			result := map[string]interface{}{
				"type":       "http_request_succeeded",
				"session_id": e.HTTPRequestSucceeded.SessionID,
				"attempt":    e.HTTPRequestSucceeded.Attempt,
				"method":     e.HTTPRequestSucceeded.Method,
				"path":       e.HTTPRequestSucceeded.Path,
				"status":     e.HTTPRequestSucceeded.Status,
				"attributes": e.HTTPRequestSucceeded.Attributes,
			}
			if e.HTTPRequestSucceeded.RequestID != nil {
				result["request_id"] = *e.HTTPRequestSucceeded.RequestID
			}
			return json.Marshal(result)
		}
	case "http_request_failed":
		if e.HTTPRequestFailed != nil {
			return json.Marshal(map[string]interface{}{
				"type":       "http_request_failed",
				"session_id": e.HTTPRequestFailed.SessionID,
				"attempt":    e.HTTPRequestFailed.Attempt,
				"method":     e.HTTPRequestFailed.Method,
				"path":       e.HTTPRequestFailed.Path,
				"error":      e.HTTPRequestFailed.Error,
				"retryable":  e.HTTPRequestFailed.Retryable,
				"attributes": e.HTTPRequestFailed.Attributes,
			})
		}
	case "analytics":
		if e.AnalyticsEvent != nil {
			return json.Marshal(map[string]interface{}{
				"type":       "analytics",
				"namespace":  e.AnalyticsEvent.Namespace,
				"action":     e.AnalyticsEvent.Action,
				"properties": e.AnalyticsEvent.Properties,
			})
		}
	case "session_trace":
		if e.SessionTraceRecord != nil {
			return json.Marshal(map[string]interface{}{
				"type":         "session_trace",
				"session_id":   e.SessionTraceRecord.SessionID,
				"sequence":     e.SessionTraceRecord.Sequence,
				"name":         e.SessionTraceRecord.Name,
				"timestamp_ms": e.SessionTraceRecord.TimestampMs,
				"attributes":   e.SessionTraceRecord.Attributes,
			})
		}
	}
	return json.Marshal(map[string]string{"type": e.Type})
}

// TelemetrySink receives telemetry events.
type TelemetrySink interface {
	Record(event TelemetryEvent) error
}
