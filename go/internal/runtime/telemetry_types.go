// Telemetry constants matching Rust defaults: flush interval (5s), max buffer size (1000 events), trace file rotation threshold (256KB). Configurable via TASTECODE_TELEMETRY_* env vars.
package runtime

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Telemetry constants matching Rust defaults.
const (
	DefaultAnthropicVersion       = "2023-06-01"
	DefaultAppName                = "claude-code"
	DefaultRuntime                = "go"
	DefaultAgenticBeta            = "claude-code-20250219"
	DefaultPromptCachingScopeBeta = "prompt-caching-scope-2026-01-05"
)

// ClientIdentity identifies the client application making API requests.
type ClientIdentity struct {
	AppName    string `json:"app_name"`
	AppVersion string `json:"app_version"`
	Runtime    string `json:"runtime"`
}

// NewClientIdentity creates a new ClientIdentity with the given app name and version.
func NewClientIdentity(appName, appVersion string) ClientIdentity {
	return ClientIdentity{
		AppName:    appName,
		AppVersion: appVersion,
		Runtime:    DefaultRuntime,
	}
}

// WithRuntime returns a copy of the identity with the specified runtime.
func (c ClientIdentity) WithRuntime(runtime string) ClientIdentity {
	c.Runtime = runtime
	return c
}

// UserAgent returns the user-agent header value for this identity.
func (c ClientIdentity) UserAgent() string {
	return fmt.Sprintf("%s/%s", c.AppName, c.AppVersion)
}

// DefaultClientIdentity returns a ClientIdentity with default values.
func DefaultClientIdentity() ClientIdentity {
	version := "0.1.0"
	if v := os.Getenv("TASTECODE_VERSION"); v != "" {
		version = v
	}
	return NewClientIdentity(DefaultAppName, version)
}

// AnthropicRequestProfile holds the profile information sent with every Anthropic API request.
type AnthropicRequestProfile struct {
	AnthropicVersion string                 `json:"-"`
	ClientIdentity   ClientIdentity         `json:"client_identity"`
	Betas            []string               `json:"betas,omitempty"`
	ExtraBody        map[string]interface{} `json:"-"` // merged into request body, not serialized directly
}

// NewAnthropicRequestProfile creates a profile with default values.
func NewAnthropicRequestProfile(identity ClientIdentity) AnthropicRequestProfile {
	return AnthropicRequestProfile{
		AnthropicVersion: DefaultAnthropicVersion,
		ClientIdentity:   identity,
		Betas: []string{
			DefaultAgenticBeta,
			DefaultPromptCachingScopeBeta,
		},
		ExtraBody: make(map[string]interface{}),
	}
}

// WithBeta adds a beta feature string if not already present.
func (p AnthropicRequestProfile) WithBeta(beta string) AnthropicRequestProfile {
	for _, b := range p.Betas {
		if b == beta {
			return p
		}
	}
	p.Betas = append(p.Betas, beta)
	return p
}

// WithExtraBody adds a key-value pair to the extra body fields.
func (p AnthropicRequestProfile) WithExtraBody(key string, value interface{}) AnthropicRequestProfile {
	p.ExtraBody[key] = value
	return p
}

// HeaderPairs returns the HTTP header pairs that should be set for requests using this profile.
func (p AnthropicRequestProfile) HeaderPairs() [][2]string {
	headers := [][2]string{
		{"anthropic-version", p.AnthropicVersion},
		{"user-agent", p.ClientIdentity.UserAgent()},
	}
	if len(p.Betas) > 0 {
		betaStr := ""
		for i, b := range p.Betas {
			if i > 0 {
				betaStr += ","
			}
			betaStr += b
		}
		headers = append(headers, [2]string{"anthropic-beta", betaStr})
	}
	return headers
}

// RenderJSONBody merges the profile's extra body and betas into a request JSON object.
func (p AnthropicRequestProfile) RenderJSONBody(request interface{}) ([]byte, error) {
	bodyMap := make(map[string]interface{})
	if reqBytes, err := json.Marshal(request); err == nil {
		json.Unmarshal(reqBytes, &bodyMap)
	}

	// Merge extra body fields
	for k, v := range p.ExtraBody {
		bodyMap[k] = v
	}

	// Add betas array if present
	if len(p.Betas) > 0 {
		betaStrings := make([]interface{}, len(p.Betas))
		for i, b := range p.Betas {
			betaStrings[i] = b
		}
		bodyMap["betas"] = betaStrings
	}

	return json.Marshal(bodyMap)
}

// DefaultAnthropicRequestProfile returns a profile with default identity.
func DefaultAnthropicRequestProfile() AnthropicRequestProfile {
	return NewAnthropicRequestProfile(DefaultClientIdentity())
}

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
	Type string `json:"type"` // "http_request_started", "http_request_succeeded", "http_request_failed", "analytics", "session_trace"
	// HTTP request started fields
	HTTPRequestStarted *HTTPRequestStarted `json:"-"`
	// HTTP request succeeded fields
	HTTPRequestSucceeded *HTTPRequestSucceeded `json:"-"`
	// HTTP request failed fields
	HTTPRequestFailed *HTTPRequestFailed `json:"-"`
	// Analytics event
	AnalyticsEvent *AnalyticsEvent `json:"-"`
	// Session trace record
	SessionTraceRecord *SessionTraceRecord `json:"-"`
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
func NewHTTPRequestFailedEvent(sessionID string, attempt uint32, method, path, error string, retryable bool, attrs map[string]interface{}) TelemetryEvent {
	return TelemetryEvent{
		Type:              "http_request_failed",
		HTTPRequestFailed: &HTTPRequestFailed{SessionID: sessionID, Attempt: attempt, Method: method, Path: path, Error: error, Retryable: retryable, Attributes: attrs},
	}
}

// NewAnalyticsTelemetryEvent creates a TelemetryEvent for an analytics event.
func NewAnalyticsTelemetryEvent(event AnalyticsEvent) TelemetryEvent {
	return TelemetryEvent{
		Type:           "analytics",
		AnalyticsEvent: &event,
	}
}

// NewSessionTraceTelemetryEvent creates a TelemetryEvent for a session trace record.
func NewSessionTraceTelemetryEvent(record SessionTraceRecord) TelemetryEvent {
	return TelemetryEvent{
		Type:               "session_trace",
		SessionTraceRecord: &record,
	}
}

// MarshalJSON implements custom JSON marshaling for TelemetryEvent union type.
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

// TelemetrySink is the interface for receiving telemetry events.
type TelemetrySink interface {
	Record(event TelemetryEvent) error
}

// MemoryTelemetrySink stores all recorded events in memory (for testing).
type MemoryTelemetrySink struct {
	mu     sync.Mutex
	events []TelemetryEvent
	seq    atomic.Uint64
}

// NewMemoryTelemetrySink creates a new in-memory telemetry sink.
func NewMemoryTelemetrySink() *MemoryTelemetrySink {
	return &MemoryTelemetrySink{
		events: make([]TelemetryEvent, 0),
	}
}

// Record stores the event in memory and returns its sequence number.
func (s *MemoryTelemetrySink) Record(event TelemetryEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	seq := s.seq.Add(1) - 1
	if event.SessionTraceRecord != nil {
		record := *event.SessionTraceRecord
		if record.TimestampMs == 0 {
			record.TimestampMs = currentTimestampMs()
		}
		event.SessionTraceRecord = &record
	} else {
		event.SessionTraceRecord = &SessionTraceRecord{
			SessionID:   "memory-sink",
			Sequence:    seq,
			Name:        event.Type,
			TimestampMs: currentTimestampMs(),
		}
	}
	s.events = append(s.events, event)
	return nil
}

// Events returns all recorded events.
func (s *MemoryTelemetrySink) Events() []TelemetryEvent {
	s.mu.Lock()
	defer s.mu.Unlock()

	result := make([]TelemetryEvent, len(s.events))
	copy(result, s.events)
	return result
}

// EventTypes returns the types of all recorded events.
func (s *MemoryTelemetrySink) EventTypes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	types := make([]string, len(s.events))
	for i, e := range s.events {
		types[i] = e.Type
	}
	return types
}

// Clear removes all recorded events.
func (s *MemoryTelemetrySink) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.events = s.events[:0]
	s.seq.Store(0)
}

// JsonlTelemetrySink writes telemetry events as JSON lines to a file.
type JsonlTelemetrySink struct {
	mu           sync.Mutex
	path         string
	file         *os.File
	writer       *bufio.Writer
	pending      int
	lastSync     time.Time
	syncEvery    int
	syncInterval time.Duration
}

const (
	jsonlTelemetrySyncEvery    = 1000
	jsonlTelemetrySyncInterval = 5 * time.Second
)

// NewJsonlTelemetrySink creates a new JSONL sink at the given path, creating parent directories if needed.
func NewJsonlTelemetrySink(path string) (*JsonlTelemetrySink, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("jsonl sink: create dir %s: %w", dir, err)
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("jsonl sink: open %s: %w", path, err)
	}

	return &JsonlTelemetrySink{
		path:         path,
		file:         f,
		writer:       bufio.NewWriterSize(f, 64*1024),
		lastSync:     time.Now(),
		syncEvery:    jsonlTelemetrySyncEvery,
		syncInterval: jsonlTelemetrySyncInterval,
	}, nil
}

// Path returns the file path of this sink.
func (s *JsonlTelemetrySink) Path() string {
	return s.path
}

// Record writes a telemetry event as a JSON line to the file.
func (s *JsonlTelemetrySink) Record(event TelemetryEvent) error {
	line, err := event.MarshalJSON()
	if err != nil {
		return fmt.Errorf("jsonl sink: marshal event: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.writer == nil {
		return fmt.Errorf("jsonl sink: writer is closed")
	}
	if _, err := s.writer.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("jsonl sink: write line: %w", err)
	}
	s.pending++

	if s.pending >= s.syncEvery || time.Since(s.lastSync) >= s.syncInterval {
		if err := s.flushLocked(true); err != nil {
			return err
		}
	}

	return nil
}

// JsonlTelemetrySink.Flush implements the flush operation for the JsonlTelemetrySink receiver.
func (s *JsonlTelemetrySink) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flushLocked(true)
}

// Close flushes and closes the underlying file.
func (s *JsonlTelemetrySink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.file != nil {
		if err := s.flushLocked(true); err != nil {
			return err
		}
		err := s.file.Close()
		s.file = nil
		s.writer = nil
		return err
	}
	return nil
}

// JsonlTelemetrySink.flushLocked implements the flush locked operation for the
// JsonlTelemetrySink receiver.
func (s *JsonlTelemetrySink) flushLocked(syncFile bool) error {
	if s.writer != nil {
		if err := s.writer.Flush(); err != nil {
			return fmt.Errorf("jsonl sink: flush: %w", err)
		}
	}
	if syncFile && s.file != nil {
		if err := s.file.Sync(); err != nil {
			return fmt.Errorf("jsonl sink: sync file: %w", err)
		}
	}
	s.pending = 0
	s.lastSync = time.Now()
	return nil
}

// currentTimestampMs returns the current time as milliseconds since Unix epoch.
func currentTimestampMs() int64 {
	return time.Now().UnixMilli()
}
