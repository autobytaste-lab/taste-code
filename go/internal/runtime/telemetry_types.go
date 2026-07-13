// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Runtime telemetry compatibility facade. Event contracts and sink adapters
// live in internal/telemetry; SessionTracer remains in the runtime package.
package runtime

import (
	"time"

	telemetrypkg "github.com/autobytaste-lab/tastecode-go/internal/telemetry"
)

const (
	DefaultAnthropicVersion       = telemetrypkg.DefaultAnthropicVersion
	DefaultAppName                = telemetrypkg.DefaultAppName
	DefaultRuntime                = telemetrypkg.DefaultRuntime
	DefaultAgenticBeta            = telemetrypkg.DefaultAgenticBeta
	DefaultPromptCachingScopeBeta = telemetrypkg.DefaultPromptCachingScopeBeta
)

type ClientIdentity = telemetrypkg.ClientIdentity
type AnthropicRequestProfile = telemetrypkg.AnthropicRequestProfile
type AnalyticsEvent = telemetrypkg.AnalyticsEvent
type SessionTraceRecord = telemetrypkg.SessionTraceRecord
type TelemetryEvent = telemetrypkg.TelemetryEvent
type HTTPRequestStarted = telemetrypkg.HTTPRequestStarted
type HTTPRequestSucceeded = telemetrypkg.HTTPRequestSucceeded
type HTTPRequestFailed = telemetrypkg.HTTPRequestFailed
type TelemetrySink = telemetrypkg.TelemetrySink
type MemoryTelemetrySink = telemetrypkg.MemoryTelemetrySink
type JsonlTelemetrySink = telemetrypkg.JsonlTelemetrySink

func NewClientIdentity(appName, appVersion string) ClientIdentity {
	return telemetrypkg.NewClientIdentity(appName, appVersion)
}

func DefaultClientIdentity() ClientIdentity {
	return telemetrypkg.DefaultClientIdentity()
}

func NewAnthropicRequestProfile(identity ClientIdentity) AnthropicRequestProfile {
	return telemetrypkg.NewAnthropicRequestProfile(identity)
}

func DefaultAnthropicRequestProfile() AnthropicRequestProfile {
	return telemetrypkg.DefaultAnthropicRequestProfile()
}

func NewAnalyticsEvent(namespace, action string) AnalyticsEvent {
	return telemetrypkg.NewAnalyticsEvent(namespace, action)
}

func NewHTTPRequestStartedEvent(sessionID string, attempt uint32, method, path string, attrs map[string]interface{}) TelemetryEvent {
	return telemetrypkg.NewHTTPRequestStartedEvent(sessionID, attempt, method, path, attrs)
}

func NewHTTPRequestSucceededEvent(
	sessionID string,
	attempt uint32,
	method string,
	path string,
	status uint16,
	requestID *string,
	attrs map[string]interface{},
) TelemetryEvent {
	return telemetrypkg.NewHTTPRequestSucceededEvent(sessionID, attempt, method, path, status, requestID, attrs)
}

func NewHTTPRequestFailedEvent(
	sessionID string,
	attempt uint32,
	method string,
	path string,
	errorMessage string,
	retryable bool,
	attrs map[string]interface{},
) TelemetryEvent {
	return telemetrypkg.NewHTTPRequestFailedEvent(sessionID, attempt, method, path, errorMessage, retryable, attrs)
}

func NewAnalyticsTelemetryEvent(event AnalyticsEvent) TelemetryEvent {
	return telemetrypkg.NewAnalyticsTelemetryEvent(event)
}

func NewSessionTraceTelemetryEvent(record SessionTraceRecord) TelemetryEvent {
	return telemetrypkg.NewSessionTraceTelemetryEvent(record)
}

func NewMemoryTelemetrySink() *MemoryTelemetrySink {
	return telemetrypkg.NewMemoryTelemetrySink()
}

func NewJsonlTelemetrySink(path string) (*JsonlTelemetrySink, error) {
	return telemetrypkg.NewJsonlTelemetrySink(path)
}

// currentTimestampMs remains local because SessionTracer still belongs to runtime.
func currentTimestampMs() int64 {
	return time.Now().UnixMilli()
}
