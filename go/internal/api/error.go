// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Error classification helpers: detects context-window-exceeded errors and generic fatal provider errors by matching response text markers.
package api

import (
	"fmt"
	"net/http"
	"strings"
)

// GenericFatalWrapperMarkers are phrases that indicate a generic provider error.
var GenericFatalWrapperMarkers = []string{
	"something went wrong while processing your request",
	"please try again, or use /new to start a fresh session",
}

// ContextWindowErrorMarkers are phrases indicating context window exceeded.
var ContextWindowErrorMarkers = []string{
	"maximum context length",
	"context window",
	"context length",
	"too many tokens",
	"prompt is too long",
	"input is too long",
	"request is too large",
}

// ApiError represents various API failure modes.
type ApiError struct {
	Kind ApiErrorKind

	// MissingCredentials fields
	MissingCredsProvider string
	MissingCredsEnvVars  []string
	MissingCredsHint     string

	// ContextWindowExceeded fields
	ContextModel        string
	ContextInputTokens  uint32
	ContextOutputTokens uint32
	ContextTotalTokens  uint32
	ContextWindowTokens uint32

	// Auth fields
	AuthMessage string

	// Http fields
	HttpError string

	// Io fields
	IoError string

	// Json fields
	JsonProvider    string
	JsonModel       string
	JsonBodySnippet string
	JsonSource      string

	// Api response fields
	ApiStatus          int
	ApiErrorType       *string
	ApiMessage         *string
	ApiRequestId       *string
	ApiBody            string
	ApiRetryable       bool
	ApiSuggestedAction *string

	// RetriesExhausted fields
	RetriesAttempts uint32
	RetriesLastErr  *ApiError

	// InvalidSseFrame field
	InvalidSseFrameMsg string

	// BackoffOverflow fields
	BackoffAttempt     uint32
	BackoffBaseDelayMs int64

	// RequestBodySizeExceeded fields
	RequestBodyEstimatedBytes int
	RequestBodyMaxBytes       int
	RequestBodyProvider       string
}

// ApiErrorKind classifies the type of API error.
type ApiErrorKind int

const (
	KindMissingCredentials ApiErrorKind = iota
	KindContextWindowExceeded
	KindExpiredOAuthToken
	KindAuth
	KindInvalidApiKeyEnv
	KindHttp
	KindIo
	KindJson
	KindApi
	KindRetriesExhausted
	KindInvalidSseFrame
	KindBackoffOverflow
	KindRequestBodySizeExceeded
)

// MissingCredentials creates a missing credentials error.
func MissingCredentials(provider string, envVars []string) *ApiError {
	return &ApiError{
		Kind:                 KindMissingCredentials,
		MissingCredsProvider: provider,
		MissingCredsEnvVars:  envVars,
	}
}

// MissingCredentialsWithHint creates a missing credentials error with a hint.
func MissingCredentialsWithHint(provider string, envVars []string, hint string) *ApiError {
	return &ApiError{
		Kind:                 KindMissingCredentials,
		MissingCredsProvider: provider,
		MissingCredsEnvVars:  envVars,
		MissingCredsHint:     hint,
	}
}

// ContextWindowExceeded creates a context window exceeded error.
func ContextWindowExceeded(model string, inputTokens, outputTokens, totalTokens, windowTokens uint32) *ApiError {
	return &ApiError{
		Kind:                KindContextWindowExceeded,
		ContextModel:        model,
		ContextInputTokens:  inputTokens,
		ContextOutputTokens: outputTokens,
		ContextTotalTokens:  totalTokens,
		ContextWindowTokens: windowTokens,
	}
}

// ExpiredOAuthToken creates an expired OAuth token error.
func ExpiredOAuthToken() *ApiError {
	return &ApiError{Kind: KindExpiredOAuthToken}
}

// Auth creates an auth error.
func Auth(message string) *ApiError {
	return &ApiError{Kind: KindAuth, AuthMessage: message}
}

// HttpError creates an HTTP error from a string description.
func HttpError(errStr string) *ApiError {
	return &ApiError{Kind: KindHttp, HttpError: errStr}
}

// IoError creates an I/O error.
func IoError(err error) *ApiError {
	return &ApiError{Kind: KindIo, IoError: err.Error()}
}

// JsonError creates a JSON deserialization error with context.
func JsonError(provider, model, bodySnippet string, source error) *ApiError {
	return &ApiError{
		Kind:            KindJson,
		JsonProvider:    provider,
		JsonModel:       model,
		JsonBodySnippet: truncateBodySnippet(bodySnippet, 200),
		JsonSource:      source.Error(),
	}
}

// Api creates an API response error.
func Api(status int, requestId, errorType, message, body string, retryable bool, suggestedAction *string) *ApiError {
	e := &ApiError{
		Kind:               KindApi,
		ApiStatus:          status,
		ApiBody:            body,
		ApiRetryable:       retryable,
		ApiSuggestedAction: suggestedAction,
	}
	if requestId != "" {
		e.ApiRequestId = &requestId
	}
	if errorType != "" {
		e.ApiErrorType = &errorType
	}
	if message != "" {
		e.ApiMessage = &message
	}
	return e
}

// RetriesExhausted creates a retries exhausted error.
func RetriesExhausted(attempts uint32, lastErr *ApiError) *ApiError {
	return &ApiError{Kind: KindRetriesExhausted, RetriesAttempts: attempts, RetriesLastErr: lastErr}
}

// InvalidSseFrame creates an invalid SSE frame error.
func InvalidSseFrame(message string) *ApiError {
	return &ApiError{Kind: KindInvalidSseFrame, InvalidSseFrameMsg: message}
}

// BackoffOverflow creates a backoff overflow error.
func BackoffOverflow(attempt uint32, baseDelayMs int64) *ApiError {
	return &ApiError{Kind: KindBackoffOverflow, BackoffAttempt: attempt, BackoffBaseDelayMs: baseDelayMs}
}

// RequestBodySizeExceeded creates a request body size exceeded error.
func RequestBodySizeExceeded(estimatedBytes, maxBytes int, provider string) *ApiError {
	return &ApiError{
		Kind:                      KindRequestBodySizeExceeded,
		RequestBodyEstimatedBytes: estimatedBytes,
		RequestBodyMaxBytes:       maxBytes,
		RequestBodyProvider:       provider,
	}
}

// IsRetryable returns true if the error is considered retryable.
func (e *ApiError) IsRetryable() bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case KindHttp:
		msg := strings.ToLower(e.HttpError)
		return strings.Contains(msg, "connect") ||
			strings.Contains(msg, "timeout") ||
			strings.Contains(msg, "request") ||
			strings.Contains(msg, "eof") ||
			strings.Contains(msg, "connection reset") ||
			strings.Contains(msg, "broken pipe") ||
			strings.Contains(msg, "network is unreachable") ||
			strings.Contains(msg, "no such host") ||
			strings.Contains(msg, "temporary failure in name resolution")
	case KindIo:
		msg := strings.ToLower(e.IoError)
		return strings.Contains(msg, "connect") ||
			strings.Contains(msg, "timeout") ||
			strings.Contains(msg, "eof") ||
			strings.Contains(msg, "connection reset") ||
			strings.Contains(msg, "broken pipe") ||
			strings.Contains(msg, "network is unreachable") ||
			strings.Contains(msg, "no such host") ||
			strings.Contains(msg, "temporary failure in name resolution")
	case KindApi:
		return e.ApiRetryable
	case KindRetriesExhausted:
		if e.RetriesLastErr != nil {
			return e.RetriesLastErr.IsRetryable()
		}
		return false
	default:
		return false
	}
}

// RequestID returns the request ID associated with this error, if any.
func (e *ApiError) RequestID() string {
	if e == nil {
		return ""
	}
	switch e.Kind {
	case KindApi:
		if e.ApiRequestId != nil {
			return *e.ApiRequestId
		}
	case KindRetriesExhausted:
		if e.RetriesLastErr != nil {
			return e.RetriesLastErr.RequestID()
		}
	}
	return ""
}

// SafeFailureClass returns a safe classification of the error for telemetry.
func (e *ApiError) SafeFailureClass() string {
	if e == nil {
		return "unknown"
	}
	switch e.Kind {
	case KindRetriesExhausted:
		if e.isContextWindowFailure() {
			return "context_window"
		}
		if e.isGenericFatalWrapper() {
			return "provider_retry_exhausted"
		}
		if e.RetriesLastErr != nil {
			return e.RetriesLastErr.SafeFailureClass()
		}
	case KindMissingCredentials, KindExpiredOAuthToken, KindAuth:
		return "provider_auth"
	case KindApi:
		switch e.ApiStatus {
		case 401, 403:
			return "provider_auth"
		}
		if e.isContextWindowFailure() {
			return "context_window"
		}
		if e.ApiStatus == 429 {
			return "provider_rate_limit"
		}
		if e.isGenericFatalWrapper() {
			return "provider_internal"
		}
		return "provider_error"
	case KindContextWindowExceeded:
		return "context_window"
	case KindHttp, KindInvalidSseFrame, KindBackoffOverflow:
		return "provider_transport"
	case KindInvalidApiKeyEnv, KindIo, KindJson:
		return "runtime_io"
	case KindRequestBodySizeExceeded:
		return "request_size"
	default:
		return "unknown"
	}
	return "unknown"
}

// IsGenericFatalWrapper returns true if the error looks like a generic fatal wrapper.
func (e *ApiError) isGenericFatalWrapper() bool {
	switch e.Kind {
	case KindApi:
		if e.ApiMessage != nil && looksLikeGenericFatalWrapper(*e.ApiMessage) {
			return true
		}
		return looksLikeGenericFatalWrapper(e.ApiBody)
	case KindRetriesExhausted:
		if e.RetriesLastErr != nil {
			return e.RetriesLastErr.isGenericFatalWrapper()
		}
	}
	return false
}

// IsContextWindowFailure returns true if the error is a context window exceeded.
func (e *ApiError) isContextWindowFailure() bool {
	switch e.Kind {
	case KindContextWindowExceeded:
		return true
	case KindApi:
		if e.ApiStatus == 400 || e.ApiStatus == 413 || e.ApiStatus == 422 {
			if e.ApiMessage != nil && looksLikeContextWindowError(*e.ApiMessage) {
				return true
			}
			return looksLikeContextWindowError(e.ApiBody)
		}
	case KindRetriesExhausted:
		if e.RetriesLastErr != nil {
			return e.RetriesLastErr.isContextWindowFailure()
		}
	}
	return false
}

// Error implements the error interface.
func (e *ApiError) Error() string {
	if e == nil {
		return "<nil>"
	}
	switch e.Kind {
	case KindMissingCredentials:
		msg := fmt.Sprintf("missing %s credentials; export %s before calling the %s API",
			e.MissingCredsProvider, strings.Join(e.MissingCredsEnvVars, " or "), e.MissingCredsProvider)
		if e.MissingCredsHint != "" {
			msg += fmt.Sprintf(" — hint: %s", e.MissingCredsHint)
		}
		return msg
	case KindContextWindowExceeded:
		return fmt.Sprintf(
			"context_window_blocked for %s: estimated input %d + requested output %d = %d tokens exceeds the %d-token context window; compact the session or reduce request size before retrying",
			e.ContextModel, e.ContextInputTokens, e.ContextOutputTokens, e.ContextTotalTokens, e.ContextWindowTokens)
	case KindExpiredOAuthToken:
		return "saved OAuth token is expired and no refresh token is available"
	case KindAuth:
		return fmt.Sprintf("auth error: %s", e.AuthMessage)
	case KindHttp:
		return fmt.Sprintf("http error: %s", e.HttpError)
	case KindIo:
		return fmt.Sprintf("io error: %s", e.IoError)
	case KindJson:
		return fmt.Sprintf("failed to parse %s response for model %s: %s; first 200 chars of body: %s",
			e.JsonProvider, e.JsonModel, e.JsonSource, e.JsonBodySnippet)
	case KindApi:
		if e.ApiErrorType != nil && e.ApiMessage != nil {
			msg := fmt.Sprintf("api returned %d (%s)", e.ApiStatus, *e.ApiErrorType)
			if e.ApiRequestId != nil {
				msg += fmt.Sprintf(" [trace %s]", *e.ApiRequestId)
			}
			msg += fmt.Sprintf(": %s", *e.ApiMessage)
			return msg
		}
		msg := fmt.Sprintf("api returned %d", e.ApiStatus)
		if e.ApiRequestId != nil {
			msg += fmt.Sprintf(" [trace %s]", *e.ApiRequestId)
		}
		msg += fmt.Sprintf(": %s", e.ApiBody)
		return msg
	case KindRetriesExhausted:
		return fmt.Sprintf("api failed after %d attempts: %v", e.RetriesAttempts, e.RetriesLastErr)
	case KindInvalidSseFrame:
		return fmt.Sprintf("invalid sse frame: %s", e.InvalidSseFrameMsg)
	case KindBackoffOverflow:
		return fmt.Sprintf("retry backoff overflowed on attempt %d with base delay %dms", e.BackoffAttempt, e.BackoffBaseDelayMs)
	case KindRequestBodySizeExceeded:
		return fmt.Sprintf("request body size (%d bytes) exceeds %s limit (%d bytes); reduce prompt length or context before retrying",
			e.RequestBodyEstimatedBytes, e.RequestBodyProvider, e.RequestBodyMaxBytes)
	default:
		return "unknown api error"
	}
}

// Is returns whether this error matches the target.
func (e *ApiError) Is(target error) bool {
	t, ok := target.(*ApiError)
	if !ok {
		return false
	}
	if e == nil && t == nil {
		return true
	}
	if e == nil || t == nil {
		return false
	}
	return e.Kind == t.Kind
}

// As returns whether this error can be cast to the target type.
func (e *ApiError) As(target any) bool {
	switch v := target.(type) {
	case **ApiError:
		*v = e
		return true
	}
	return false
}

// StatusCode returns the HTTP status code for API errors, or 0 otherwise.
func (e *ApiError) StatusCode() int {
	if e == nil || e.Kind != KindApi {
		return 0
	}
	return e.ApiStatus
}

// SuggestedAction returns a suggested user action if available.
func (e *ApiError) SuggestedAction() string {
	if e == nil || e.ApiSuggestedAction == nil {
		return ""
	}
	return *e.ApiSuggestedAction
}

// looksLikeGenericFatalWrapper checks if text matches generic fatal wrapper markers.
func looksLikeGenericFatalWrapper(text string) bool {
	lowered := strings.ToLower(text)
	for _, marker := range GenericFatalWrapperMarkers {
		if strings.Contains(lowered, marker) {
			return true
		}
	}
	return false
}

// looksLikeContextWindowError checks if text matches context window error markers.
func looksLikeContextWindowError(text string) bool {
	lowered := strings.ToLower(text)
	for _, marker := range ContextWindowErrorMarkers {
		if strings.Contains(lowered, marker) {
			return true
		}
	}
	return false
}

// truncateBodySnippet truncates body to at most maxChars characters.
func truncateBodySnippet(body string, maxChars int) string {
	runes := []rune(body)
	if len(runes) <= maxChars {
		return body
	}
	truncated := string(runes[:maxChars]) + "…"
	return truncated
}

// IsHttpConnect returns true if the error is an HTTP connection error.
func (e *ApiError) IsHttpConnect() bool {
	return e != nil && e.Kind == KindHttp && strings.Contains(e.HttpError, "connect")
}

// IsHttpTimeout returns true if the error is an HTTP timeout error.
func (e *ApiError) IsHttpTimeout() bool {
	return e != nil && e.Kind == KindHttp && strings.Contains(e.HttpError, "timeout")
}

// NewStatusError creates an ApiError from an HTTP status code and body.
func NewStatusError(status int, body string) *ApiError {
	msg := http.StatusText(status)
	if msg == "" || status >= 500 {
		msg = body
	}
	return Api(status, "", "", msg, body, isRetryableStatus(status), nil)
}

// isRetryableStatus returns true for HTTP statuses that are typically retryable.
func isRetryableStatus(status int) bool {
	return status == 429 || (status >= 500 && status < 600)
}
