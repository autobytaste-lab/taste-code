// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// --- AuthSource tests ---

func TestAuthSourceFromEnv(t *testing.T) {
	t.Run("API key only", func(t *testing.T) {
		os.Setenv("ANTHROPIC_API_KEY", "sk-test-key")
		defer os.Unsetenv("ANTHROPIC_API_KEY")

		auth, err := AuthSourceFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if auth.APIKey() != "sk-test-key" {
			t.Errorf("expected API key 'sk-test-key', got '%s'", auth.APIKey())
		}
		if auth.BearerToken() != "" {
			t.Errorf("expected empty bearer token, got '%s'", auth.BearerToken())
		}
	})

	t.Run("Bearer token only", func(t *testing.T) {
		os.Setenv("ANTHROPIC_AUTH_TOKEN", "bearer-token-123")
		defer os.Unsetenv("ANTHROPIC_AUTH_TOKEN")

		auth, err := AuthSourceFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if auth.BearerToken() != "bearer-token-123" {
			t.Errorf("expected bearer token 'bearer-token-123', got '%s'", auth.BearerToken())
		}
	})

	t.Run("Both API key and bearer", func(t *testing.T) {
		os.Setenv("ANTHROPIC_API_KEY", "sk-test-key")
		os.Setenv("ANTHROPIC_AUTH_TOKEN", "bearer-token-123")
		defer func() {
			os.Unsetenv("ANTHROPIC_API_KEY")
			os.Unsetenv("ANTHROPIC_AUTH_TOKEN")
		}()

		auth, err := AuthSourceFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if auth.APIKey() != "sk-test-key" {
			t.Errorf("expected API key 'sk-test-key', got '%s'", auth.APIKey())
		}
		if auth.BearerToken() != "bearer-token-123" {
			t.Errorf("expected bearer token, got '%s'", auth.BearerToken())
		}
	})

	t.Run("No credentials", func(t *testing.T) {
		os.Unsetenv("ANTHROPIC_API_KEY")
		os.Unsetenv("ANTHROPIC_AUTH_TOKEN")

		auth, err := AuthSourceFromEnv()
		if err == nil {
			t.Fatal("expected error for missing credentials")
		}
		if auth != nil {
			t.Fatal("expected nil auth source")
		}
	})
}

// TestAuthSourceApplyHeaders verifies the behavior covered by auth source apply headers.
func TestAuthSourceApplyHeaders(t *testing.T) {
	t.Run("API key header", func(t *testing.T) {
		auth := &AuthSource{kind: authAPIKey, apiKey: "sk-test"}
		req, _ := http.NewRequest("GET", "http://example.com", nil)
		auth.ApplyHeaders(req)
		if got := req.Header.Get("x-api-key"); got != "sk-test" {
			t.Errorf("expected x-api-key 'sk-test', got '%s'", got)
		}
	})

	t.Run("Bearer header", func(t *testing.T) {
		auth := &AuthSource{kind: authBearerToken, bearerToken: "bearer-123"}
		req, _ := http.NewRequest("GET", "http://example.com", nil)
		auth.ApplyHeaders(req)
		if got := req.Header.Get("Authorization"); got != "Bearer bearer-123" {
			t.Errorf("expected Authorization 'Bearer bearer-123', got '%s'", got)
		}
	})

	t.Run("Both headers", func(t *testing.T) {
		auth := &AuthSource{kind: authBoth, apiKey: "sk-test", bearerToken: "bearer-123"}
		req, _ := http.NewRequest("GET", "http://example.com", nil)
		auth.ApplyHeaders(req)
		if got := req.Header.Get("x-api-key"); got != "sk-test" {
			t.Errorf("expected x-api-key 'sk-test', got '%s'", got)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer bearer-123" {
			t.Errorf("expected Authorization 'Bearer bearer-123', got '%s'", got)
		}
	})

	t.Run("No auth", func(t *testing.T) {
		auth := &AuthSource{kind: authNone}
		req, _ := http.NewRequest("GET", "http://example.com", nil)
		auth.ApplyHeaders(req)
		if got := req.Header.Get("x-api-key"); got != "" {
			t.Errorf("expected no x-api-key header, got '%s'", got)
		}
	})
}

// TestAuthSourceMaskedAuthorizationHeader verifies the behavior covered by auth source masked
// authorization header.
func TestAuthSourceMaskedAuthorizationHeader(t *testing.T) {
	auth := &AuthSource{kind: authBearerToken, bearerToken: "secret"}
	if got := auth.MaskedAuthorizationHeader(); got != "Bearer [REDACTED]" {
		t.Errorf("expected 'Bearer [REDACTED]', got '%s'", got)
	}

	auth2 := &AuthSource{kind: authNone}
	if got := auth2.MaskedAuthorizationHeader(); got != "<absent>" {
		t.Errorf("expected '<absent>', got '%s'", got)
	}
}

// TestHasAuthFromEnv verifies the behavior covered by has auth from env.
func TestHasAuthFromEnv(t *testing.T) {
	os.Unsetenv("ANTHROPIC_API_KEY")
	os.Unsetenv("ANTHROPIC_AUTH_TOKEN")
	if HasAuthFromEnv() {
		t.Fatal("expected false with no credentials")
	}

	os.Setenv("ANTHROPIC_API_KEY", "sk-test")
	defer os.Unsetenv("ANTHROPIC_API_KEY")
	if !HasAuthFromEnv() {
		t.Fatal("expected true with API key set")
	}
}

// --- OAuth Token tests ---

func TestIsExpired(t *testing.T) {
	now := uint64(time.Now().Unix())

	t.Run("Not expired", func(t *testing.T) {
		token := &OAuthTokenSet{ExpiresAt: ptrUint64(now + 3600)}
		if isExpired(token) {
			t.Fatal("expected not expired")
		}
	})

	t.Run("Expired", func(t *testing.T) {
		token := &OAuthTokenSet{ExpiresAt: ptrUint64(now - 100)}
		if !isExpired(token) {
			t.Fatal("expected expired")
		}
	})

	t.Run("Nil expires at", func(t *testing.T) {
		token := &OAuthTokenSet{}
		if isExpired(token) {
			t.Fatal("expected not expired with nil ExpiresAt")
		}
	})
}

// TestAnthropicConfigHome verifies the behavior covered by anthropic config home.
func TestAnthropicConfigHome(t *testing.T) {
	os.Setenv("CLAW_CONFIG_HOME", "/custom/config")
	defer os.Unsetenv("CLAW_CONFIG_HOME")

	if got := anthropicConfigHome(); got != "/custom/config" {
		t.Errorf("expected '/custom/config', got '%s'", got)
	}
}

// TestSaveAndLoadOAuthCredentials verifies the behavior covered by save and load o auth credentials.
func TestSaveAndLoadOAuthCredentials(t *testing.T) {
	tmpDir := t.TempDir()
	os.Setenv("CLAW_CONFIG_HOME", tmpDir)
	defer os.Unsetenv("CLAW_CONFIG_HOME")

	tokenSet := &OAuthTokenSet{
		AccessToken:  "test-token",
		RefreshToken: ptrString("refresh-123"),
		ExpiresAt:    ptrUint64(uint64(time.Now().Add(1 * time.Hour).Unix())),
		Scopes:       []string{"anthropic.claude"},
	}

	err := saveOAuthCredentials(tokenSet)
	if err != nil {
		t.Fatalf("save error: %v", err)
	}

	loaded, err := loadSavedOAuthToken()
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if loaded.AccessToken != "test-token" {
		t.Errorf("expected 'test-token', got '%s'", loaded.AccessToken)
	}
	if loaded.RefreshToken == nil || *loaded.RefreshToken != "refresh-123" {
		t.Errorf("unexpected refresh token: %v", loaded.RefreshToken)
	}

	// Verify file permissions (should be 0600)
	info, err := os.Stat(filepath.Join(tmpDir, "oauth_anthropic.json"))
	if err != nil {
		t.Fatalf("stat error: %v", err)
	}
	expectedPerm := os.FileMode(0600)
	if info.Mode().Perm() != expectedPerm {
		t.Errorf("expected permissions %o, got %o", expectedPerm, info.Mode().Perm())
	}
}

// TestLoadSavedOAuthToken_NotFound verifies the behavior covered by load saved o auth token not found.
func TestLoadSavedOAuthToken_NotFound(t *testing.T) {
	tmpDir := t.TempDir()
	os.Setenv("CLAW_CONFIG_HOME", tmpDir)
	defer os.Unsetenv("CLAW_CONFIG_HOME")

	token, err := loadSavedOAuthToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != nil {
		t.Fatal("expected nil for missing file")
	}
}

// --- Retry logic tests ---

func TestRetryConfigBackoffForAttempt(t *testing.T) {
	rc := &retryConfig{
		initialBackoff: time.Second,
		maxBackoff:     128 * time.Second,
	}

	tests := []struct {
		attempt uint32
		want    time.Duration
	}{
		{0, time.Second},
		{1, time.Second},
		{2, 2 * time.Second},
		{3, 4 * time.Second},
		{7, 64 * time.Second},
		{8, 128 * time.Second}, // capped at maxBackoff
		{10, 128 * time.Second},
	}

	for _, tt := range tests {
		got := rc.backoffForAttempt(tt.attempt)
		if got != tt.want {
			t.Errorf("backoffForAttempt(%d) = %v, want %v", tt.attempt, got, tt.want)
		}
	}
}

// TestRetryConfigJitteredBackoff verifies the behavior covered by retry config jittered backoff.
func TestRetryConfigJitteredBackoff(t *testing.T) {
	rc := &retryConfig{
		initialBackoff: time.Second,
		maxBackoff:     2 * time.Second,
	}

	for i := 0; i < 100; i++ {
		backoff := rc.jitteredBackoff(1)
		if backoff < time.Second || backoff > 2*time.Second {
			t.Errorf("jitteredBackoff(1) = %v, expected in [1s, 2s]", backoff)
		}
	}

	// Zero base should return zero
	rc.initialBackoff = 0
	if rc.jitteredBackoff(1) != 0 {
		t.Error("expected zero backoff for zero initial")
	}
}

// TestDefaultRetryConfig verifies the behavior covered by default retry config.
func TestDefaultRetryConfig(t *testing.T) {
	rc := defaultRetryConfig()
	if rc.maxRetries != 8 {
		t.Errorf("expected maxRetries 8, got %d", rc.maxRetries)
	}
	if rc.initialBackoff != time.Second {
		t.Errorf("expected initialBackoff 1s, got %v", rc.initialBackoff)
	}
	if rc.maxBackoff != 128*time.Second {
		t.Errorf("expected maxBackoff 128s, got %v", rc.maxBackoff)
	}
}

// --- Request-ID extraction tests ---

func TestRequestIDFromHeaders(t *testing.T) {
	tests := []struct {
		name     string
		headers  http.Header
		expected string
	}{
		{
			name: "request-id header",
			headers: func() http.Header {
				h := make(http.Header)
				h.Set("Request-Id", "req-123")
				return h
			}(),
			expected: "req-123",
		},
		{
			name: "x-request-id fallback",
			headers: func() http.Header {
				h := make(http.Header)
				h.Set("X-Request-Id", "req-456")
				return h
			}(),
			expected: "req-456",
		},
		{
			name:     "no headers",
			headers:  http.Header{},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := requestIDFromHeaders(tt.headers)
			if got != tt.expected {
				t.Errorf("requestIDFromHeaders() = %q, want %q", got, tt.expected)
			}
		})
	}
}

// --- Beta field stripping tests ---

func TestStripBetaBodyFields(t *testing.T) {
	tests := []struct {
		name     string
		input    map[string]interface{}
		expected map[string]interface{}
	}{
		{
			name: "remove betas",
			input: map[string]interface{}{
				"betas":      []string{"test"},
				"model":      "claude-3-opus",
				"max_tokens": 1024,
			},
			expected: map[string]interface{}{
				"model":      "claude-3-opus",
				"max_tokens": 1024,
			},
		},
		{
			name: "remove frequency_penalty",
			input: map[string]interface{}{
				"frequency_penalty": 0.5,
				"model":             "claude-3-opus",
			},
			expected: map[string]interface{}{
				"model": "claude-3-opus",
			},
		},
		{
			name: "convert stop array to stop_sequences",
			input: map[string]interface{}{
				"stop":  []interface{}{"\n\nHuman:", "\n\nAssistant:"},
				"model": "claude-3-opus",
			},
			expected: map[string]interface{}{
				"model":          "claude-3-opus",
				"stop_sequences": []interface{}{"\n\nHuman:", "\n\nAssistant:"},
			},
		},
		{
			name: "remove stop scalar",
			input: map[string]interface{}{
				"stop":  "\n\nHuman:",
				"model": "claude-3-opus",
			},
			expected: map[string]interface{}{
				"model": "claude-3-opus",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stripBetaBodyFields(tt.input)
			if len(tt.input) != len(tt.expected) {
				t.Errorf("expected %d fields, got %d: %+v", len(tt.expected), len(tt.input), tt.input)
			}
			for k, v := range tt.expected {
				if !equalInterface(v, tt.input[k]) {
					t.Errorf("field %s: expected %v, got %v", k, v, tt.input[k])
				}
			}
		})
	}
}

// equalInterface implements the equal interface operation.
func equalInterface(a, b interface{}) bool {
	aBytes, _ := json.Marshal(a)
	bBytes, _ := json.Marshal(b)
	return string(aBytes) == string(bBytes)
}

// --- Bearer auth error enrichment tests ---

func TestEnrichBearerAuthError(t *testing.T) {
	baseErr := os.ErrNotExist

	t.Run("enrich sk-ant- bearer", func(t *testing.T) {
		auth := &AuthSource{kind: authBearerToken, bearerToken: "sk-ant-test"}
		enriched := enrichBearerAuthError(baseErr, auth)
		if enriched == nil {
			t.Fatal("expected enriched error")
		}
		msg := enriched.Error()
		if !strings.Contains(msg, "sk-ant-* keys go in ANTHROPIC_API_KEY") {
			t.Errorf("expected hint in error message, got: %s", msg)
		}
	})

	t.Run("no enrichment for non-sk-ant bearer", func(t *testing.T) {
		auth := &AuthSource{kind: authBearerToken, bearerToken: "other-token"}
		enriched := enrichBearerAuthError(baseErr, auth)
		if enriched == nil || enriched.Error() != baseErr.Error() {
			t.Error("expected unmodified error")
		}
	})

	t.Run("no enrichment for both auth", func(t *testing.T) {
		auth := &AuthSource{kind: authBoth, apiKey: "sk-test", bearerToken: "sk-ant-test"}
		enriched := enrichBearerAuthError(baseErr, auth)
		if enriched == nil || enriched.Error() != baseErr.Error() {
			t.Error("expected unmodified error for both auth")
		}
	})

	t.Run("nil auth", func(t *testing.T) {
		enriched := enrichBearerAuthError(baseErr, nil)
		if enriched == nil || enriched.Error() != baseErr.Error() {
			t.Error("expected unmodified error for nil auth")
		}
	})

	t.Run("empty bearer", func(t *testing.T) {
		auth := &AuthSource{kind: authNone}
		enriched := enrichBearerAuthError(baseErr, auth)
		if enriched == nil || enriched.Error() != baseErr.Error() {
			t.Error("expected unmodified error for empty bearer")
		}
	})
}

// --- SessionTracer tests ---

func TestSessionTracer(t *testing.T) {
	tracer := NewSessionTracer("session-123", 10)

	tracer.RecordHTTPRequestStarted(1, "POST", "/v1/messages")
	tracer.RecordHTTPRequestSucceeded(1, "POST", "/v1/messages", 200, "req-abc")
	tracer.RecordAnalytics("usage", "token_count", map[string]interface{}{"request_id": "req-abc", "input_tokens": float64(500), "latency_ms": 12.3})

	events := tracer.Events()
	if len(events) != 3 {
		t.Errorf("expected 3 events, got %d", len(events))
	}

	// Verify event structure
	var firstEvent map[string]interface{}
	if err := json.Unmarshal(events[0], &firstEvent); err != nil {
		t.Fatalf("failed to unmarshal event: %v", err)
	}
	if firstEvent["type"] != "http" || firstEvent["action"] != "request_started" {
		t.Errorf("unexpected first event: %+v", firstEvent)
	}

	// Test max events cap
	tracer2 := NewSessionTracer("session-456", 2)
	for i := uint32(1); i <= 5; i++ {
		tracer2.RecordHTTPRequestStarted(i, "POST", "/v1/messages")
	}
	if len(tracer2.Events()) != 2 {
		t.Errorf("expected 2 events (capped), got %d", len(tracer2.Events()))
	}

	// Test thread safety
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			tracer.RecordHTTPRequestStarted(uint32(i), "POST", "/v1/messages")
			done <- true
		}()
	}
	for i := 0; i < 10; i++ {
		<-done
	}
	if len(tracer.Events()) > 10 { // 3 original + 10 concurrent, capped at maxEvents=10
		t.Errorf("expected <=10 events after concurrent writes (capped), got %d", len(tracer.Events()))
	}
}

// --- ClientIdentity tests ---

func TestClientIdentity(t *testing.T) {
	ci := NewClientIdentity("tastecode", "1.0.0")
	if ci.Name != "tastecode" || ci.Version != "1.0.0" {
		t.Errorf("unexpected identity: %+v", ci)
	}

	ci2 := ci.WithRuntime("go")
	if ci2.Runtime != "go" {
		t.Errorf("expected runtime 'go', got '%s'", ci2.Runtime)
	}
}

// TestAnthropicRequestProfile verifies the behavior covered by anthropic request profile.
func TestAnthropicRequestProfile(t *testing.T) {
	profile := &AnthropicRequestProfile{}

	// WithBeta
	profile.WithBeta("test-beta-1")
	profile.WithBeta("test-beta-2")

	pairs := profile.HeaderPairs()
	if len(pairs) != 2 {
		t.Errorf("expected 2 header pairs, got %d", len(pairs))
	}
	if pairs[0] != [2]string{"anthropic-beta", "test-beta-1"} {
		t.Errorf("unexpected pair: %+v", pairs[0])
	}

	// WithExtraBodyParam
	profile.WithExtraBodyParam("custom_param", "value")
	body := profile.RenderJSONBody(map[string]interface{}{
		"model":      "claude-3-opus",
		"max_tokens": 1024,
	})
	if _, ok := body["betas"]; !ok {
		t.Error("expected betas in rendered body")
	}
	if body["custom_param"] != "value" {
		t.Errorf("expected custom_param 'value', got %v", body["custom_param"])
	}
}

// --- Model token limit tests ---

func TestModelTokenLimit(t *testing.T) {
	tests := []struct {
		model string
		limit int
	}{
		{"claude-opus-4", 200000},
		{"claude-sonnet-4", 200000},
		{"claude-haiku-3", 200000},
		{"claude-3-5-sonnet", 200000},
		{"unknown-model", 100000}, // default
	}

	for _, tt := range tests {
		got := modelTokenLimit(tt.model)
		if got != tt.limit {
			t.Errorf("modelTokenLimit(%q) = %d, want %d", tt.model, got, tt.limit)
		}
	}
}

// --- Model alias resolution tests ---

func TestResolveModelAlias(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{
		{"claude-3-opus-20240229", "claude-opus"},
		{"claude-3-sonnet-20240229", "claude-sonnet"},
		{"claude-3-haiku-20240307", "claude-haiku"},
		{"claude-opus-4", "claude-opus-4"}, // no alias
	}

	for _, tt := range tests {
		got := resolveModelAlias(tt.input)
		if got != tt.output {
			t.Errorf("resolveModelAlias(%q) = %q, want %q", tt.input, got, tt.output)
		}
	}
}

// --- parseAnthropicError tests ---

func TestParseAnthropicError(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		expected string
	}{
		{
			name:     "structured error",
			status:   400,
			body:     `{"error": {"type": "invalid_request_error", "message": "bad request"}}`,
			expected: "Anthropic API error (400) [invalid_request_error]: bad request",
		},
		{
			name:     "unstructured error",
			status:   500,
			body:     `Internal Server Error`,
			expected: "Anthropic API error (500): Internal Server Error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := parseAnthropicError(tt.status, tt.body)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.expected) {
				t.Errorf("error message mismatch: got %q, want to contain %q", err.Error(), tt.expected)
			}
		})
	}
}

// --- isRetryableError tests ---

func TestIsRetryableError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"timeout", os.ErrDeadlineExceeded, true}, // contains "deadline" not "timeout" but let's check actual behavior
		{"connection refused", &netError{msg: "connection refused"}, true},
		{"network error", &netError{msg: "network unreachable"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isRetryableError(tt.err)
			if got != tt.want {
				t.Errorf("isRetryableError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}

	// Test specific retryable strings
	if !isRetryableError(&netError{msg: "request timeout"}) {
		t.Error("expected 'timeout' to be retryable")
	}
	if !isRetryableError(&netError{msg: "connection refused by peer"}) {
		t.Error("expected 'connection refused' to be retryable")
	}
	if !isRetryableError(&netError{msg: "network is unreachable"}) {
		t.Error("expected 'network' to be retryable")
	}
}

type netError struct{ msg string }

// netError.Error returns the error message for this error value.
func (e *netError) Error() string { return e.msg }

// netError.Unwrap exposes the wrapped error for standard errors.Unwrap handling.
func (e *netError) Unwrap() error { return nil }

// --- AnthropicClient integration tests with mock server ---

func TestAnthropicClientSendMessage(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount <= 2 {
			w.WriteHeader(503)
			w.Write([]byte(`{"error":{"type":"service_unavailable","message":"temporarily unavailable"}}`))
			return
		}
		w.Header().Set("request-id", "req-success")
		w.WriteHeader(200)
		w.Write([]byte(`{
			"id": "msg-123",
			"type": "message",
			"role": "assistant",
			"content": [{"type": "text", "text": "Hello!"}],
			"model": "claude-3-opus",
			"stop_reason": "end_turn"
		}`))
	}))
	defer server.Close()

	auth := &AuthSource{kind: authAPIKey, apiKey: "sk-test"}
	client := newAnthropicClient(auth, WithBaseURL(server.URL), WithRetryPolicy(3, 10*time.Millisecond, 50*time.Millisecond))

	ctx := context.Background()
	body := []byte(`{"model":"claude-3-opus","max_tokens":1024,"messages":[{"role":"user","content":"Hi"}]}`)

	resp, err := client.SendMessage(ctx, body)
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	defer resp.Body.Close()

	if callCount != 3 {
		t.Errorf("expected 3 calls (2 retries + 1 success), got %d", callCount)
	}
}

// TestAnthropicClientSendStreamMessage verifies the behavior covered by anthropic client send
// stream message.
func TestAnthropicClientSendStreamMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("streaming not supported")
		}

		events := []string{
			`data: {"type":"message_start","id":"msg-1"}`,
			`data: {"type":"content_block_start","content_block":{"type":"text","index":0}}`,
			`data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"Hello"}}`,
			`data: {"type":"content_block_stop","content_block":{"index":0}}`,
			`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}`,
			`data: [DONE]`,
		}

		for _, e := range events {
			w.Write([]byte(e + "\n\n"))
			flusher.Flush()
			time.Sleep(10 * time.Millisecond)
		}
	}))
	defer server.Close()

	auth := &AuthSource{kind: authAPIKey, apiKey: "sk-test"}
	client := newAnthropicClient(auth, WithBaseURL(server.URL))

	ctx := context.Background()
	body := []byte(`{"model":"claude-3-opus","max_tokens":1024,"stream":true}`)

	resp, err := client.SendStreamMessage(ctx, body)
	if err != nil {
		t.Fatalf("SendStreamMessage error: %v", err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	bodyStr := string(bodyBytes)
	if !strings.Contains(bodyStr, "message_start") {
		t.Error("expected message_start in stream response")
	}
	if !strings.Contains(bodyStr, "Hello") {
		t.Error("expected 'Hello' text in stream response")
	}
}

// TestAnthropicClientPreflightMessageRequest verifies the behavior covered by anthropic client
// preflight message request.
func TestAnthropicClientPreflightMessageRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.Write([]byte(`{"input_tokens": 100}`))
	}))
	defer server.Close()

	auth := &AuthSource{kind: authAPIKey, apiKey: "sk-test"}
	client := newAnthropicClient(auth, WithBaseURL(server.URL))

	ctx := context.Background()
	body := []byte(`{"model":"claude-3-opus","max_tokens":1024}`)

	err := client.PreflightMessageRequest(ctx, body, 64000)
	if err != nil {
		t.Fatalf("PreflightMessageRequest error: %v", err)
	}
}

// TestAnthropicClientRecordUsageAnalytics verifies the behavior covered by anthropic client
// record usage analytics.
func TestAnthropicClientRecordUsageAnalytics(t *testing.T) {
	tracer := NewSessionTracer("session-123", 10)
	auth := &AuthSource{kind: authAPIKey, apiKey: "sk-test"}
	client := newAnthropicClient(auth, WithSessionTracer(tracer))

	client.RecordUsageAnalytics("req-abc", 500, 0.0123)

	events := tracer.Events()
	if len(events) != 1 {
		t.Errorf("expected 1 event, got %d", len(events))
	}

	var event map[string]interface{}
	json.Unmarshal(events[0], &event)
	if event["type"] != "api" || event["action"] != "message_usage" {
		t.Errorf("unexpected analytics event: %+v", event)
	}
}

// TestAnthropicClientAccessorMethods verifies the behavior covered by anthropic client
// accessor methods.
func TestAnthropicClientAccessorMethods(t *testing.T) {
	auth := &AuthSource{kind: authAPIKey, apiKey: "sk-test"}
	client := newAnthropicClient(auth, WithBaseURL("https://custom.api.com"))

	if client.AuthSource() != auth {
		t.Error("expected same auth source")
	}
	if client.BaseURL() != "https://custom.api.com" {
		t.Errorf("expected custom base URL, got %s", client.BaseURL())
	}
	if client.RequestProfile() == nil {
		t.Fatal("expected non-nil request profile")
	}

	tracer := NewSessionTracer("session-123", 10)
	client2 := newAnthropicClient(auth, WithSessionTracer(tracer))
	if client2.SessionTracer() != tracer {
		t.Error("expected same session tracer")
	}
}

// --- envNonEmpty tests ---

func TestEnvNonEmpty(t *testing.T) {
	os.Setenv("TEST_VAR", "test-value")
	defer os.Unsetenv("TEST_VAR")

	if got := envNonEmpty("TEST_VAR"); got != "test-value" {
		t.Errorf("expected 'test-value', got '%s'", got)
	}

	if got := envNonEmpty("NONEXISTENT_VAR"); got != "" {
		t.Errorf("expected empty string, got '%s'", got)
	}
}

// --- Helper functions ---

func ptrUint64(v uint64) *uint64 { return &v }

// ptrString implements the ptr string operation.
func ptrString(v string) *string { return &v }
