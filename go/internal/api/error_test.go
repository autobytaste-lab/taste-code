// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"fmt"
	"strings"
	"testing"
)

// TestMissingCredentials verifies the behavior covered by missing credentials.
func TestMissingCredentials(t *testing.T) {
	err := MissingCredentials("anthropic", []string{"ANTHROPIC_API_KEY"})
	if err.SafeFailureClass() != "provider_auth" {
		t.Errorf("expected provider_auth, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "missing anthropic credentials") {
		t.Errorf("unexpected error message: %s", msg)
	}
	if !strings.Contains(msg, "ANTHROPIC_API_KEY") {
		t.Errorf("expected env var in message: %s", msg)
	}
}

// TestMissingCredentialsWithHint verifies the behavior covered by missing credentials with hint.
func TestMissingCredentialsWithHint(t *testing.T) {
	err := MissingCredentialsWithHint("anthropic", []string{"ANTHROPIC_API_KEY"}, "get one at anthropic.com")
	msg := err.Error()
	if !strings.Contains(msg, "hint: get one at anthropic.com") {
		t.Errorf("expected hint in message: %s", msg)
	}
}

// TestContextWindowExceeded verifies the behavior covered by context window exceeded.
func TestContextWindowExceeded(t *testing.T) {
	err := ContextWindowExceeded("claude-opus-4-6", 100_000, 8_000, 108_000, 200_000)
	if err.SafeFailureClass() != "context_window" {
		t.Errorf("expected context_window, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "claude-opus-4-6") {
		t.Errorf("expected model in message: %s", msg)
	}
	if !strings.Contains(msg, "108000 tokens exceeds the 200000-token context window") {
		t.Errorf("unexpected message: %s", msg)
	}
}

// TestExpiredOAuthToken verifies the behavior covered by expired o auth token.
func TestExpiredOAuthToken(t *testing.T) {
	err := ExpiredOAuthToken()
	if err.SafeFailureClass() != "provider_auth" {
		t.Errorf("expected provider_auth, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "expired") {
		t.Errorf("unexpected message: %s", msg)
	}
}

// TestAuthError verifies the behavior covered by auth error.
func TestAuthError(t *testing.T) {
	err := Auth("invalid token")
	if err.SafeFailureClass() != "provider_auth" {
		t.Errorf("expected provider_auth, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "auth error: invalid token") {
		t.Errorf("unexpected message: %s", msg)
	}
}

// TestHttpError verifies the behavior covered by http error.
func TestHttpError(t *testing.T) {
	err := HttpError("connection refused")
	if err.SafeFailureClass() != "provider_transport" {
		t.Errorf("expected provider_transport, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "http error: connection refused") {
		t.Errorf("unexpected message: %s", msg)
	}
}

// TestIoError verifies the behavior covered by io error.
func TestIoError(t *testing.T) {
	err := IoError(fmt.Errorf("file not found"))
	if err.SafeFailureClass() != "runtime_io" {
		t.Errorf("expected runtime_io, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "io error: file not found") {
		t.Errorf("unexpected message: %s", msg)
	}
}

// TestJsonError verifies the behavior covered by json error.
func TestJsonError(t *testing.T) {
	srcErr := fmt.Errorf("invalid character 'x' at position 0")
	err := JsonError("Anthropic", "claude-opus-4-6", strings.Repeat("x", 250), srcErr)
	if err.SafeFailureClass() != "runtime_io" {
		t.Errorf("expected runtime_io, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "failed to parse Anthropic response for model claude-opus-4-6") {
		t.Errorf("unexpected message: %s", msg)
	}
	if !strings.Contains(msg, "first 200 chars of body:") {
		t.Errorf("expected body snippet label in message: %s", msg)
	}
	snippet := err.JsonBodySnippet
	if len([]rune(snippet)) > 201 {
		t.Errorf("snippet too long: %d runes", len([]rune(snippet)))
	}
	if !strings.HasSuffix(snippet, "…") {
		t.Errorf("expected snippet to end with ellipsis: %s", snippet)
	}
}

// TestJsonErrorShortBody verifies the behavior covered by json error short body.
func TestJsonErrorShortBody(t *testing.T) {
	srcErr := fmt.Errorf("invalid json")
	err := JsonError("Anthropic", "claude-3-5", "short body", srcErr)
	if len([]rune(err.JsonBodySnippet)) > 200 {
		t.Errorf("short body should not be truncated: %s", err.JsonBodySnippet)
	}
}

// TestApiErrorWithAllFields verifies the behavior covered by api error with all fields.
func TestApiErrorWithAllFields(t *testing.T) {
	reqID := "req_jobdori_123"
	errType := "api_error"
	msg := "Something went wrong while processing your request. Please try again, or use /new to start a fresh session."
	apiErr := Api(500, reqID, errType, msg, "", true, nil)

	if apiErr.SafeFailureClass() != "provider_internal" {
		t.Errorf("expected provider_internal, got %s", apiErr.SafeFailureClass())
	}
	if !apiErr.isGenericFatalWrapper() {
		t.Error("expected isGenericFatalWrapper to be true")
	}
	if !strings.Contains(apiErr.Error(), "[trace req_jobdori_123]") {
		t.Errorf("expected trace ID in error: %s", apiErr.Error())
	}
}

// TestApiErrorWithoutOptionalFields verifies the behavior covered by api error without
// optional fields.
func TestApiErrorWithoutOptionalFields(t *testing.T) {
	apiErr := Api(502, "", "", "", "Bad Gateway", false, nil)
	if apiErr.SafeFailureClass() != "provider_error" {
		t.Errorf("expected provider_error, got %s", apiErr.SafeFailureClass())
	}
	msg := apiErr.Error()
	if !strings.Contains(msg, "api returned 502") {
		t.Errorf("unexpected message: %s", msg)
	}
	if strings.Contains(msg, "[trace") {
		t.Errorf("should not contain trace ID: %s", msg)
	}
}

// TestApiErrorSuggestedAction verifies the behavior covered by api error suggested action.
func TestApiErrorSuggestedAction(t *testing.T) {
	action := "Try /new to start a fresh session"
	apiErr := Api(500, "", "", "", "", true, &action)
	if apiErr.SuggestedAction() != action {
		t.Errorf("expected suggested action: %s", apiErr.SuggestedAction())
	}

	apiErr2 := Api(500, "", "", "", "", true, nil)
	if apiErr2.SuggestedAction() != "" {
		t.Errorf("expected empty suggested action")
	}
}

// TestRetriesExhausted verifies the behavior covered by retries exhausted.
func TestRetriesExhausted(t *testing.T) {
	lastErr := HttpError("connection refused")
	err := RetriesExhausted(3, lastErr)
	if err.SafeFailureClass() != "provider_transport" {
		t.Errorf("expected provider_transport (from last error), got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "api failed after 3 attempts") {
		t.Errorf("unexpected message: %s", msg)
	}
	if !err.IsRetryable() {
		t.Error("expected retries exhausted to be retryable when last error is retryable")
	}
}

// TestRetriesExhaustedNonRetryable verifies the behavior covered by retries exhausted non retryable.
func TestRetriesExhaustedNonRetryable(t *testing.T) {
	lastErr := MissingCredentials("anthropic", []string{"KEY"})
	err := RetriesExhausted(3, lastErr)
	if err.IsRetryable() {
		t.Error("expected retries exhausted to not be retryable when last error is non-retryable")
	}
}

// TestInvalidSseFrame verifies the behavior covered by invalid sse frame.
func TestInvalidSseFrame(t *testing.T) {
	err := InvalidSseFrame("missing data field")
	if err.SafeFailureClass() != "provider_transport" {
		t.Errorf("expected provider_transport, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "invalid sse frame: missing data field") {
		t.Errorf("unexpected message: %s", msg)
	}
}

// TestBackoffOverflow verifies the behavior covered by backoff overflow.
func TestBackoffOverflow(t *testing.T) {
	err := BackoffOverflow(5, 30000)
	if err.SafeFailureClass() != "provider_transport" {
		t.Errorf("expected provider_transport, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "retry backoff overflowed on attempt 5 with base delay 30000ms") {
		t.Errorf("unexpected message: %s", msg)
	}
}

// TestRequestBodySizeExceeded verifies the behavior covered by request body size exceeded.
func TestRequestBodySizeExceeded(t *testing.T) {
	err := RequestBodySizeExceeded(1_200_000, 1_000_000, "Anthropic")
	if err.SafeFailureClass() != "request_size" {
		t.Errorf("expected request_size, got %s", err.SafeFailureClass())
	}
	msg := err.Error()
	if !strings.Contains(msg, "request body size (1200000 bytes) exceeds Anthropic limit (1000000 bytes)") {
		t.Errorf("unexpected message: %s", msg)
	}
}

// TestIsRetryable verifies the behavior covered by is retryable.
func TestIsRetryable(t *testing.T) {
	tests := []struct {
		name     string
		err      *ApiError
		expected bool
	}{
		{"nil error", nil, false},
		{"http connect", HttpError("connect: connection refused"), true},
		{"http timeout", HttpError("request timeout exceeded"), true},
		{"http 404", HttpError("not found"), false},
		{"api retryable", Api(503, "", "", "", "Service Unavailable", true, nil), true},
		{"api not retryable", Api(400, "", "", "", "Bad Request", false, nil), false},
		{"context window", ContextWindowExceeded("model", 100, 10, 110, 200), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.IsRetryable(); got != tt.expected {
				t.Errorf("IsRetryable() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestRequestID verifies the behavior covered by request id.
func TestRequestID(t *testing.T) {
	reqID := "req_abc123"
	apiErr := Api(500, reqID, "", "", "", false, nil)
	if apiErr.RequestID() != reqID {
		t.Errorf("expected request ID %s, got %s", reqID, apiErr.RequestID())
	}

	noReqID := Api(500, "", "", "", "", false, nil)
	if noReqID.RequestID() != "" {
		t.Errorf("expected empty request ID")
	}

	var nilErr *ApiError
	if nilErr.RequestID() != "" {
		t.Errorf("nil error should return empty request ID")
	}
}

// TestSafeFailureClass verifies the behavior covered by safe failure class.
func TestSafeFailureClass(t *testing.T) {
	tests := []struct {
		name     string
		err      *ApiError
		expected string
	}{
		{"nil", nil, "unknown"},
		{"missing creds", MissingCredentials("anthropic", []string{"KEY"}), "provider_auth"},
		{"expired oauth", ExpiredOAuthToken(), "provider_auth"},
		{"auth error", Auth("bad token"), "provider_auth"},
		{"http error", HttpError("timeout"), "provider_transport"},
		{"io error", IoError(fmt.Errorf("fail")), "runtime_io"},
		{"json error", JsonError("", "", "", fmt.Errorf("fail")), "runtime_io"},
		{"api 401", Api(401, "", "", "", "", false, nil), "provider_auth"},
		{"api 403", Api(403, "", "", "", "", false, nil), "provider_auth"},
		{"api 429", Api(429, "", "", "", "", true, nil), "provider_rate_limit"},
		{"context window exceeded", ContextWindowExceeded("model", 100, 10, 110, 200), "context_window"},
		{"sse frame", InvalidSseFrame("bad"), "provider_transport"},
		{"backoff overflow", BackoffOverflow(5, 30000), "provider_transport"},
		{"request size", RequestBodySizeExceeded(1000, 500, "X"), "request_size"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.SafeFailureClass(); got != tt.expected {
				t.Errorf("SafeFailureClass() = %s, want %s", got, tt.expected)
			}
		})
	}
}

// TestIsContextWindowFailure verifies the behavior covered by is context window failure.
func TestIsContextWindowFailure(t *testing.T) {
	err := ContextWindowExceeded("model", 100, 10, 110, 200)
	if !err.isContextWindowFailure() {
		t.Error("expected context window failure")
	}

	apiErr := Api(400, "", "", "maximum context length exceeded", "", false, nil)
	if !apiErr.isContextWindowFailure() {
		t.Error("expected API 400 with context message to be context window failure")
	}

	apiErr2 := Api(500, "", "", "server error", "", false, nil)
	if apiErr2.isContextWindowFailure() {
		t.Error("expected 500 server error not to be context window failure")
	}
}

// TestIsGenericFatalWrapper verifies the behavior covered by is generic fatal wrapper.
func TestIsGenericFatalWrapper(t *testing.T) {
	err := Api(500, "", "", "Something went wrong while processing your request. Please try again", "", false, nil)
	if !err.isGenericFatalWrapper() {
		t.Error("expected generic fatal wrapper")
	}

	err2 := Api(500, "", "", "normal error message", "", false, nil)
	if err2.isGenericFatalWrapper() {
		t.Error("expected normal error not to be generic fatal wrapper")
	}
}

// TestIsGenericFatalWrapperInRetriesExhausted verifies the behavior covered by is generic
// fatal wrapper in retries exhausted.
func TestIsGenericFatalWrapperInRetriesExhausted(t *testing.T) {
	lastErr := Api(500, "", "", "Something went wrong while processing your request", "", false, nil)
	err := RetriesExhausted(3, lastErr)
	if !err.isGenericFatalWrapper() {
		t.Error("expected retries exhausted to propagate generic fatal wrapper")
	}
}

// TestIsContextWindowFailureInRetriesExhausted verifies the behavior covered by is context
// window failure in retries exhausted.
func TestIsContextWindowFailureInRetriesExhausted(t *testing.T) {
	lastErr := Api(400, "", "", "maximum context length exceeded", "", false, nil)
	err := RetriesExhausted(3, lastErr)
	if !err.isContextWindowFailure() {
		t.Error("expected retries exhausted to propagate context window failure")
	}
}

// TestStatusCode verifies the behavior covered by status code.
func TestStatusCode(t *testing.T) {
	apiErr := Api(404, "", "", "", "Not Found", false, nil)
	if apiErr.StatusCode() != 404 {
		t.Errorf("expected status code 404, got %d", apiErr.StatusCode())
	}

	httpErr := HttpError("timeout")
	if httpErr.StatusCode() != 0 {
		t.Error("http error should return 0 for StatusCode")
	}

	var nilErr *ApiError
	if nilErr.StatusCode() != 0 {
		t.Error("nil error should return 0 for StatusCode")
	}
}

// TestNewStatusError verifies the behavior covered by new status error.
func TestNewStatusError(t *testing.T) {
	err := NewStatusError(429, "rate limited")
	if err.ApiStatus != 429 {
		t.Errorf("expected status 429, got %d", err.ApiStatus)
	}
	if !err.IsRetryable() {
		t.Error("429 should be retryable")
	}

	err500 := NewStatusError(500, "server error body")
	if err500.ApiBody != "server error body" {
		t.Errorf("expected body to be used for 500: %s", err500.ApiBody)
	}
}

// TestTruncateBodySnippet verifies the behavior covered by truncate body snippet.
func TestTruncateBodySnippet(t *testing.T) {
	result := truncateBodySnippet("hello", 200)
	if result != "hello" {
		t.Errorf("short body should be unchanged: got %q", result)
	}

	result = truncateBodySnippet("", 200)
	if result != "" {
		t.Errorf("empty body should remain empty: got %q", result)
	}

	long := strings.Repeat("a", 250)
	result = truncateBodySnippet(long, 200)
	if len([]rune(result)) != 201 {
		t.Errorf("long body truncated to wrong length: got %d runes, want 201", len([]rune(result)))
	}
	if !strings.HasSuffix(result, "…") {
		t.Error("expected ellipsis at end of truncated body")
	}
}

// TestTruncateBodySnippetMultibyte verifies the behavior covered by truncate body snippet multibyte.
func TestTruncateBodySnippetMultibyte(t *testing.T) {
	body := "한글한글한글"
	result := truncateBodySnippet(body, 4)
	if len([]rune(result)) != 5 {
		t.Errorf("expected 5 runes for Korean text: got %d", len([]rune(result)))
	}
	if !strings.HasSuffix(result, "…") {
		t.Error("expected ellipsis at end")
	}
}

// TestIs verifies the behavior covered by is.
func TestIs(t *testing.T) {
	err1 := MissingCredentials("anthropic", []string{"KEY"})
	err2 := MissingCredentials("openai", []string{"OPENAI_API_KEY"})
	err3 := Auth("bad token")

	if !err1.Is(err2) {
		t.Error("same kind errors should match via Is")
	}
	if err1.Is(err3) {
		t.Error("different kind errors should not match via Is")
	}

	var target error = fmt.Errorf("plain error")
	if err1.Is(target) {
		t.Error("ApiError should not match plain error types")
	}
}

// TestAs verifies the behavior covered by as.
func TestAs(t *testing.T) {
	err := MissingCredentials("anthropic", []string{"KEY"})
	var target *ApiError
	if !err.As(&target) {
		t.Error("As should return true for *ApiError target")
	}
	if target != err {
		t.Error("As should set the target to this error")
	}

	var otherTarget *string
	if err.As(&otherTarget) {
		t.Error("As should return false for non-matching type")
	}
}

// TestIsHttpConnect verifies the behavior covered by is http connect.
func TestIsHttpConnect(t *testing.T) {
	err := HttpError("connect: connection refused")
	if !err.IsHttpConnect() {
		t.Error("expected IsHttpConnect to be true")
	}

	err2 := HttpError("timeout")
	if err2.IsHttpConnect() {
		t.Error("expected IsHttpConnect to be false for timeout error")
	}

	var nilErr *ApiError
	if nilErr.IsHttpConnect() {
		t.Error("nil error should return false for IsHttpConnect")
	}
}

// TestIsHttpTimeout verifies the behavior covered by is http timeout.
func TestIsHttpTimeout(t *testing.T) {
	err := HttpError("request timeout exceeded")
	if !err.IsHttpTimeout() {
		t.Error("expected IsHttpTimeout to be true")
	}

	err2 := HttpError("connect: connection refused")
	if err2.IsHttpTimeout() {
		t.Error("expected IsHttpTimeout to be false for connect error")
	}
}

// TestNilErrorMethods verifies the behavior covered by nil error methods.
func TestNilErrorMethods(t *testing.T) {
	var nilErr *ApiError
	if nilErr.Error() != "<nil>" {
		t.Errorf("nil Error() should return '<nil>', got %q", nilErr.Error())
	}
	if !strings.EqualFold(nilErr.SafeFailureClass(), "unknown") {
		t.Errorf("nil SafeFailureClass() should return 'unknown', got %q", nilErr.SafeFailureClass())
	}
	if nilErr.IsRetryable() {
		t.Error("nil IsRetryable() should be false")
	}
	if nilErr.RequestID() != "" {
		t.Error("nil RequestID() should be empty")
	}
	if nilErr.StatusCode() != 0 {
		t.Error("nil StatusCode() should be 0")
	}
	if nilErr.SuggestedAction() != "" {
		t.Error("nil SuggestedAction() should be empty")
	}
}

// TestLooksLikeGenericFatalWrapper verifies the behavior covered by looks like generic fatal wrapper.
func TestLooksLikeGenericFatalWrapper(t *testing.T) {
	tests := []struct {
		text   string
		expect bool
	}{
		{"Something went wrong while processing your request. Please try again", true},
		{"SOMETHING WENT WRONG WHILE PROCESSING YOUR REQUEST", true},
		{"normal error message", false},
		{"please try again, or use /new to start a fresh session", true},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			if got := looksLikeGenericFatalWrapper(tt.text); got != tt.expect {
				t.Errorf("looksLikeGenericFatalWrapper(%q) = %v, want %v", tt.text, got, tt.expect)
			}
		})
	}
}

// TestLooksLikeContextWindowError verifies the behavior covered by looks like context window error.
func TestLooksLikeContextWindowError(t *testing.T) {
	tests := []struct {
		text   string
		expect bool
	}{
		{"maximum context length exceeded", true},
		{"context window is full", true},
		{"too many tokens in input", true},
		{"prompt is too long", true},
		{"request is too large", true},
		{"normal error message", false},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			if got := looksLikeContextWindowError(tt.text); got != tt.expect {
				t.Errorf("looksLikeContextWindowError(%q) = %v, want %v", tt.text, got, tt.expect)
			}
		})
	}
}

// TestApiErrorInRetriesExhaustedChain verifies the behavior covered by api error in retries
// exhausted chain.
func TestApiErrorInRetriesExhaustedChain(t *testing.T) {
	lastErr := Api(503, "req_abc", "", "Service Unavailable", "", true, nil)
	middleErr := RetriesExhausted(2, lastErr)
	topErr := RetriesExhausted(3, middleErr)

	if topErr.SafeFailureClass() != "provider_error" {
		t.Errorf("expected provider_error through chain, got %s", topErr.SafeFailureClass())
	}
	if !topErr.IsRetryable() {
		t.Error("expected retryable through chain")
	}
	if topErr.RequestID() != "req_abc" {
		t.Errorf("expected request ID 'req_abc' through chain, got %s", topErr.RequestID())
	}
}

// TestErrorTypeAndMessageFormatting verifies the behavior covered by error type and message
// formatting.
func TestErrorTypeAndMessageFormatting(t *testing.T) {
	errType := "invalid_request_error"
	msg := "The model `claude-opus-4-6` does not exist"
	apiErr := Api(400, "", errType, msg, "", false, nil)

	expected := fmt.Sprintf("api returned 400 (%s): %s", errType, msg)
	if apiErr.Error() != expected {
		t.Errorf("unexpected error format: got %q, want %q", apiErr.Error(), expected)
	}
}

// TestErrorWithOnlyBody verifies the behavior covered by error with only body.
func TestErrorWithOnlyBody(t *testing.T) {
	apiErr := Api(502, "req_xyz", "", "", "Bad Gateway from upstream", false, nil)
	msg := apiErr.Error()
	if !strings.Contains(msg, "api returned 502") {
		t.Errorf("unexpected message: %s", msg)
	}
	if !strings.Contains(msg, "[trace req_xyz]") {
		t.Errorf("expected trace ID in message: %s", msg)
	}
	if !strings.Contains(msg, ": Bad Gateway from upstream") {
		t.Errorf("expected body in message: %s", msg)
	}
}

// TestSafeFailureClassRetriesExhaustedContextWindow verifies the behavior covered by safe
// failure class retries exhausted context window.
func TestSafeFailureClassRetriesExhaustedContextWindow(t *testing.T) {
	lastErr := ContextWindowExceeded("model", 100, 10, 110, 200)
	err := RetriesExhausted(3, lastErr)
	if err.SafeFailureClass() != "context_window" {
		t.Errorf("expected context_window for retries exhausted wrapping context window error, got %s", err.SafeFailureClass())
	}
}

// TestSafeFailureClassRetriesExhaustedGenericFatal verifies the behavior covered by safe
// failure class retries exhausted generic fatal.
func TestSafeFailureClassRetriesExhaustedGenericFatal(t *testing.T) {
	lastErr := Api(500, "", "", "Something went wrong while processing your request. Please try again", "", false, nil)
	err := RetriesExhausted(3, lastErr)
	if err.SafeFailureClass() != "provider_retry_exhausted" {
		t.Errorf("expected provider_retry_exhausted for retries exhausted wrapping generic fatal wrapper, got %s", err.SafeFailureClass())
	}
}

// TestSafeFailureClassRetriesExhaustedNoLastErr verifies the behavior covered by safe failure
// class retries exhausted no last err.
func TestSafeFailureClassRetriesExhaustedNoLastErr(t *testing.T) {
	err := RetriesExhausted(3, nil)
	if err.SafeFailureClass() != "unknown" {
		t.Errorf("expected unknown for retries exhausted with no last error, got %s", err.SafeFailureClass())
	}
}

// TestSafeFailureClassRetriesExhaustedContextWindowViaApi verifies the behavior covered by
// safe failure class retries exhausted context window via api.
func TestSafeFailureClassRetriesExhaustedContextWindowViaApi(t *testing.T) {
	lastErr := Api(400, "", "", "maximum context length exceeded", "", false, nil)
	err := RetriesExhausted(3, lastErr)
	if err.SafeFailureClass() != "context_window" {
		t.Errorf("expected context_window for retries exhausted wrapping API context window error, got %s", err.SafeFailureClass())
	}
}

// TestSafeFailureClassRetriesExhaustedGenericFatalViaApiBody verifies the behavior covered by
// safe failure class retries exhausted generic fatal via api body.
func TestSafeFailureClassRetriesExhaustedGenericFatalViaApiBody(t *testing.T) {
	lastErr := Api(500, "req_abc", "", "", "Something went wrong while processing your request. Please try again", false, nil)
	err := RetriesExhausted(3, lastErr)
	if err.SafeFailureClass() != "provider_retry_exhausted" {
		t.Errorf("expected provider_retry_exhausted for retries exhausted wrapping API body generic fatal wrapper, got %s", err.SafeFailureClass())
	}
}

// TestSafeFailureClassRetriesExhaustedNonFatal verifies the behavior covered by safe failure
// class retries exhausted non fatal.
func TestSafeFailureClassRetriesExhaustedNonFatal(t *testing.T) {
	lastErr := Api(503, "", "", "", "Service Unavailable", true, nil)
	err := RetriesExhausted(3, lastErr)
	if err.SafeFailureClass() != "provider_error" {
		t.Errorf("expected provider_error for retries exhausted wrapping non-fatal API error, got %s", err.SafeFailureClass())
	}
}
