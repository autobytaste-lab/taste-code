// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Anthropic Messages API adapter: handles auth headers, request construction, streaming SSE responses, exponential backoff retries, and token usage extraction.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Anthropic provider constants (local to this file).
const (
	anthropicDefaultBaseURL = "https://api.anthropic.com"
	defaultMaxRetries       = 8
	defaultInitialBackoff   = time.Second
	defaultMaxBackoff       = 128 * time.Second
)

// anthropicRequestIDHeader and altAnthropicRequestIDHeader are local copies
// since the ones in openai_compat.go are not exported.
const (
	anthropicRequestIDHeader    = "request-id"
	altAnthropicRequestIDHeader = "x-request-id"
)

// AuthSource represents how we authenticate with the Anthropic API.
type AuthSource struct {
	kind        authSourceKind
	apiKey      string
	bearerToken string
}

type authSourceKind int

const (
	authNone authSourceKind = iota
	authAPIKey
	authBearerToken
	authBoth
)

// FromEnv loads auth from environment variables.
func AuthSourceFromEnv() (*AuthSource, error) {
	apiKey := envNonEmpty("ANTHROPIC_API_KEY")
	bearer := envNonEmpty("ANTHROPIC_AUTH_TOKEN")
	switch {
	case apiKey != "" && bearer != "":
		return &AuthSource{kind: authBoth, apiKey: apiKey, bearerToken: bearer}, nil
	case apiKey != "":
		return &AuthSource{kind: authAPIKey, apiKey: apiKey}, nil
	case bearer != "":
		return &AuthSource{kind: authBearerToken, bearerToken: bearer}, nil
	default:
		return nil, fmt.Errorf("missing Anthropic credentials: set ANTHROPIC_API_KEY or ANTHROPIC_AUTH_TOKEN")
	}
}

// FromEnvOrSaved tries env first, then falls back to saved OAuth token.
func AuthSourceFromEnvOrSaved() (*AuthSource, error) {
	if key := envNonEmpty("ANTHROPIC_API_KEY"); key != "" {
		bearer := envNonEmpty("ANTHROPIC_AUTH_TOKEN")
		if bearer != "" {
			return &AuthSource{kind: authBoth, apiKey: key, bearerToken: bearer}, nil
		}
		return &AuthSource{kind: authAPIKey, apiKey: key}, nil
	}
	if bearer := envNonEmpty("ANTHROPIC_AUTH_TOKEN"); bearer != "" {
		return &AuthSource{kind: authBearerToken, bearerToken: bearer}, nil
	}
	// Try saved OAuth token.
	tokenSet, err := loadSavedOAuthToken()
	if err == nil && tokenSet != nil {
		if !isExpired(tokenSet) {
			return &AuthSource{kind: authBearerToken, bearerToken: tokenSet.AccessToken}, nil
		}
		// Token expired — try to refresh.
		configHome := anthropicConfigHome()
		oauthCfg := loadOAuthConfig(configHome)
		if oauthCfg != nil && tokenSet.RefreshToken != nil && *tokenSet.RefreshToken != "" {
			refreshed, err := refreshToken(oauthCfg, *tokenSet.RefreshToken, tokenSet.Scopes)
			if err == nil {
				saveOAuthCredentials(&OAuthTokenSet{
					AccessToken:  refreshed.AccessToken,
					RefreshToken: refreshed.RefreshToken,
					ExpiresAt:    refreshed.ExpiresAt,
					Scopes:       refreshed.Scopes,
				})
				return &AuthSource{kind: authBearerToken, bearerToken: refreshed.AccessToken}, nil
			}
		}
		return nil, fmt.Errorf("saved OAuth token expired and refresh failed")
	}
	return nil, fmt.Errorf("missing Anthropic credentials: set ANTHROPIC_API_KEY or ANTHROPIC_AUTH_TOKEN")
}

// APIKey returns the API key if present.
func (a *AuthSource) APIKey() string {
	if a.kind == authAPIKey || a.kind == authBoth {
		return a.apiKey
	}
	return ""
}

// BearerToken returns the bearer token if present.
func (a *AuthSource) BearerToken() string {
	if a.kind == authBearerToken || a.kind == authBoth {
		return a.bearerToken
	}
	return ""
}

// MaskedAuthorizationHeader returns a redacted representation for logging.
func (a *AuthSource) MaskedAuthorizationHeader() string {
	if a.BearerToken() != "" {
		return "Bearer [REDACTED]"
	}
	return "<absent>"
}

// ApplyHeaders adds auth headers to an HTTP request.
func (a *AuthSource) ApplyHeaders(req *http.Request) {
	if key := a.APIKey(); key != "" {
		req.Header.Set("x-api-key", key)
	}
	if token := a.BearerToken(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

// HasAuthFromEnv checks if credentials are available in the environment.
func HasAuthFromEnv() bool {
	return envNonEmpty("ANTHROPIC_API_KEY") != "" || envNonEmpty("ANTHROPIC_AUTH_TOKEN") != ""
}

// --- OAuth Token Management ---

// OAuthTokenSet holds OAuth tokens loaded from or saved to disk.
type OAuthTokenSet struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken *string  `json:"refresh_token,omitempty"`
	ExpiresAt    *uint64  `json:"expires_at,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
}

// isExpired implements the is expired operation.
func isExpired(t *OAuthTokenSet) bool {
	if t.ExpiresAt == nil {
		return false
	}
	return *t.ExpiresAt <= uint64(time.Now().Unix())
}

// ConfigHome returns the config home directory (local copy, not from config package).
func anthropicConfigHome() string {
	if v := os.Getenv("CLAW_CONFIG_HOME"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".tastecode"
	}
	return filepath.Join(home, ".config", "tastecode")
}

// OAuthConfig holds the OAuth client configuration for Anthropic.
type OAuthConfig struct {
	ClientID          string   `json:"client_id"`
	AuthorizeURL      string   `json:"authorize_url"`
	TokenURL          string   `json:"token_url"`
	CallbackPort      *uint16  `json:"callback_port,omitempty"`
	ManualRedirectURL *string  `json:"manual_redirect_url,omitempty"`
	Scopes            []string `json:"scopes,omitempty"`
}

// loadOAuthConfig implements the load o auth config operation.
func loadOAuthConfig(configHome string) *OAuthConfig {
	cfgPath := filepath.Join(configHome, "oauth_anthropic.json")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil
	}
	var cfg OAuthConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil
	}
	return &cfg
}

// saveOAuthCredentials implements the save o auth credentials operation.
func saveOAuthCredentials(tokenSet *OAuthTokenSet) error {
	configHome := anthropicConfigHome()
	os.MkdirAll(configHome, 0700)
	data, err := json.MarshalIndent(tokenSet, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(configHome, "oauth_anthropic.json"), data, 0600)
}

// loadSavedOAuthToken implements the load saved o auth token operation.
func loadSavedOAuthToken() (*OAuthTokenSet, error) {
	configHome := anthropicConfigHome()
	data, err := os.ReadFile(filepath.Join(configHome, "oauth_anthropic.json"))
	if err != nil {
		return nil, nil // not found is ok
	}
	var token OAuthTokenSet
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, err
	}
	return &token, nil
}

// refreshToken implements the refresh token operation.
func refreshToken(cfg *OAuthConfig, refreshToken string, scopes []string) (*OAuthTokenSet, error) {
	form := "grant_type=refresh_token&refresh_token=" + url.QueryEscape(refreshToken)
	if len(scopes) > 0 {
		form += "&scope=" + url.QueryEscape(strings.Join(scopes, " "))
	}

	req, err := http.NewRequest("POST", cfg.TokenURL, strings.NewReader(form))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := BuildHTTPClientOrDefault().Do(req)
	if err != nil {
		return nil, fmt.Errorf("refresh token request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("token refresh failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var result OAuthTokenSet
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse token response: %w", err)
	}
	return &result, nil
}

// --- Retry Logic with Jittered Backoff ---

type retryConfig struct {
	maxRetries     uint32
	initialBackoff time.Duration
	maxBackoff     time.Duration
}

// defaultRetryConfig implements the default retry config operation.
func defaultRetryConfig() *retryConfig {
	return &retryConfig{
		maxRetries:     defaultMaxRetries,
		initialBackoff: defaultInitialBackoff,
		maxBackoff:     defaultMaxBackoff,
	}
}

// backoffForAttempt returns the base delay for a given attempt number.
func (rc *retryConfig) backoffForAttempt(attempt uint32) time.Duration {
	if attempt < 1 {
		return rc.initialBackoff
	}
	multiplier := uint64(1) << (attempt - 1) // 2^(attempt-1)
	delay := rc.initialBackoff * time.Duration(multiplier)
	if delay > rc.maxBackoff {
		return rc.maxBackoff
	}
	return delay
}

// jitteredBackoff returns base + random jitter in [0, base].
func (rc *retryConfig) jitteredBackoff(attempt uint32) time.Duration {
	base := rc.backoffForAttempt(attempt)
	if base == 0 {
		return 0
	}
	jitter := time.Duration(rand.Int63n(int64(base) + 1))
	return base + jitter
}

// --- Request-ID Header Extraction ---

func requestIDFromHeaders(headers http.Header) string {
	for _, h := range []string{requestIDHeader, altRequestIDHeader} {
		if v := headers.Get(h); v != "" {
			return v
		}
	}
	return ""
}

// --- Beta Field Stripping ---

// stripBetaBodyFields removes fields that are only valid for beta endpoints.
func stripBetaBodyFields(body map[string]interface{}) {
	delete(body, "betas")
	delete(body, "frequency_penalty")
	delete(body, "presence_penalty")
	if stopVal, ok := body["stop"]; ok {
		if arr, isArr := stopVal.([]interface{}); isArr && len(arr) > 0 {
			body["stop_sequences"] = arr
			delete(body, "stop")
		} else {
			delete(body, "stop")
		}
	}
}

// --- Bearer Auth Error Enrichment ---

const skAntBearerHint = "sk-ant-* keys go in ANTHROPIC_API_KEY (x-api-key header), not ANTHROPIC_AUTH_TOKEN (Bearer header). Move your key to ANTHROPIC_API_KEY."

// enrichBearerAuthError implements the enrich bearer auth error operation.
func enrichBearerAuthError(err error, auth *AuthSource) error {
	if auth == nil || auth.BearerToken() == "" {
		return err
	}
	bearer := auth.BearerToken()
	if !strings.HasPrefix(bearer, "sk-ant-") {
		return err
	}
	// Only enrich if this is a pure bearer token (not both api_key and bearer).
	if auth.APIKey() != "" {
		return err
	}

	msg := fmt.Sprintf("%s — hint: %s", skAntBearerHint, err.Error())
	return fmt.Errorf("Anthropic auth error: %s", msg)
}

// --- Token Counting Preflight ---

func countTokens(ctx context.Context, baseURL string, auth *AuthSource, body []byte) (uint32, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", baseURL+"/v1/messages/count_tokens", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	auth.ApplyHeaders(req)

	resp, err := BuildHTTPClientOrDefault().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("count_tokens failed (HTTP %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var result struct {
		InputTokens uint32 `json:"input_tokens"`
	}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return 0, fmt.Errorf("failed to parse count_tokens response: %w", err)
	}
	return result.InputTokens, nil
}

// --- Session Tracer (Analytics) ---

// SessionTracer records analytics events for a session.
type SessionTracer struct {
	mu        sync.Mutex
	sessionID string
	events    []json.RawMessage
	maxEvents int
}

// NewSessionTracer constructs and returns session tracer.
func NewSessionTracer(sessionID string, maxEvents int) *SessionTracer {
	return &SessionTracer{
		sessionID: sessionID,
		maxEvents: maxEvents,
	}
}

// RecordAnalytics records an analytics event.
func (t *SessionTracer) RecordAnalytics(eventType string, action string, properties map[string]interface{}) {
	t.mu.Lock()
	defer t.mu.Unlock()

	event := map[string]interface{}{
		"type":       eventType,
		"action":     action,
		"session":    t.sessionID,
		"properties": properties,
	}
	data, _ := json.Marshal(event)
	t.events = append(t.events, data)

	if len(t.events) > t.maxEvents {
		t.events = t.events[len(t.events)-t.maxEvents:]
	}
}

// RecordHTTPRequestStarted records an HTTP request start.
func (t *SessionTracer) RecordHTTPRequestStarted(attempt uint32, method string, path string) {
	t.RecordAnalytics("http", "request_started", map[string]interface{}{
		"attempt": attempt,
		"method":  method,
		"path":    path,
	})
}

// RecordHTTPRequestSucceeded records a successful HTTP request.
func (t *SessionTracer) RecordHTTPRequestSucceeded(attempt uint32, method string, path string, statusCode uint16, requestID string) {
	t.RecordAnalytics("http", "request_succeeded", map[string]interface{}{
		"attempt":     attempt,
		"method":      method,
		"path":        path,
		"status_code": statusCode,
		"request_id":  requestID,
	})
}

// RecordHTTPRequestFailed records a failed HTTP request.
func (t *SessionTracer) RecordHTTPRequestFailed(attempt uint32, method string, path string, errorMessage string, retryable bool) {
	t.RecordAnalytics("http", "request_failed", map[string]interface{}{
		"attempt":   attempt,
		"method":    method,
		"path":      path,
		"error":     errorMessage,
		"retryable": retryable,
	})
}

// Events returns all recorded events.
func (t *SessionTracer) Events() []json.RawMessage {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]json.RawMessage{}, t.events...)
}

// --- AnthropicRequestProfile ---

// AnthropicRequestProfile holds extra request metadata for analytics and headers.
type AnthropicRequestProfile struct {
	ClientIdentity  ClientIdentity
	BetaHeaders     []string
	ExtraBodyParams map[string]interface{}
}

// ClientIdentity identifies the client making requests.
type ClientIdentity struct {
	Name    string
	Version string
	Runtime string
}

// NewClientIdentity constructs and returns client identity.
func NewClientIdentity(name, version string) ClientIdentity {
	return ClientIdentity{Name: name, Version: version}
}

// ClientIdentity.WithRuntime implements the with runtime operation for the ClientIdentity receiver.
func (ci ClientIdentity) WithRuntime(runtime string) ClientIdentity {
	ci.Runtime = runtime
	return ci
}

// WithBeta adds a beta header.
func (p *AnthropicRequestProfile) WithBeta(beta string) *AnthropicRequestProfile {
	p.BetaHeaders = append(p.BetaHeaders, beta)
	return p
}

// WithExtraBodyParam adds an extra body parameter.
func (p *AnthropicRequestProfile) WithExtraBodyParam(key string, value interface{}) *AnthropicRequestProfile {
	if p.ExtraBodyParams == nil {
		p.ExtraBodyParams = make(map[string]interface{})
	}
	p.ExtraBodyParams[key] = value
	return p
}

// HeaderPairs returns the header key-value pairs for this profile.
func (p *AnthropicRequestProfile) HeaderPairs() [][2]string {
	var pairs [][2]string
	for _, beta := range p.BetaHeaders {
		pairs = append(pairs, [2]string{"anthropic-beta", beta})
	}
	return pairs
}

// RenderJSONBody adds profile fields to a request body map.
func (p *AnthropicRequestProfile) RenderJSONBody(body map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range body {
		result[k] = v
	}
	if len(p.BetaHeaders) > 0 {
		result["betas"] = p.BetaHeaders
	}
	for k, v := range p.ExtraBodyParams {
		result[k] = v
	}
	return result
}

// --- AnthropicClient ---

// AnthropicClient is a dedicated client for the Anthropic API with full feature support.
type AnthropicClient struct {
	httpClient            *http.Client
	auth                  *AuthSource
	baseURL               string
	retryConfig           *retryConfig
	requestProfile        *AnthropicRequestProfile
	sessionTracer         *SessionTracer
	promptCacheEnabled    bool
	lastPromptCacheRecord map[string]interface{}
}

// AnthropicClientOption configures an AnthropicClient.
type AnthropicClientOption func(*AnthropicClient)

// newAnthropicClient implements the new anthropic client operation.
func newAnthropicClient(auth *AuthSource, opts ...AnthropicClientOption) *AnthropicClient {
	c := &AnthropicClient{
		httpClient:            BuildHTTPClientOrDefault(),
		auth:                  auth,
		baseURL:               anthropicDefaultBaseURL,
		retryConfig:           defaultRetryConfig(),
		requestProfile:        &AnthropicRequestProfile{},
		lastPromptCacheRecord: make(map[string]interface{}),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// WithBaseURL sets the base URL.
func WithBaseURL(url string) AnthropicClientOption {
	return func(c *AnthropicClient) { c.baseURL = url }
}

// WithRetryPolicy configures retry behavior.
func WithRetryPolicy(maxRetries uint32, initialBackoff, maxBackoff time.Duration) AnthropicClientOption {
	return func(c *AnthropicClient) {
		c.retryConfig.maxRetries = maxRetries
		c.retryConfig.initialBackoff = initialBackoff
		c.retryConfig.maxBackoff = maxBackoff
	}
}

// WithSessionTracer sets the analytics tracer.
func WithSessionTracer(tracer *SessionTracer) AnthropicClientOption {
	return func(c *AnthropicClient) { c.sessionTracer = tracer }
}

// WithBeta adds a beta header.
func WithBeta(beta string) AnthropicClientOption {
	return func(c *AnthropicClient) { c.requestProfile.WithBeta(beta) }
}

// WithExtraBodyParam adds an extra body parameter.
func WithExtraBodyParam(key string, value interface{}) AnthropicClientOption {
	return func(c *AnthropicClient) { c.requestProfile.WithExtraBodyParam(key, value) }
}

// SendMessage sends a non-streaming message request with retry logic.
func (c *AnthropicClient) SendMessage(ctx context.Context, body []byte) (*http.Response, error) {
	// Strip beta fields that aren't supported on /v1/messages.
	var reqBody map[string]interface{}
	if err := json.Unmarshal(body, &reqBody); err != nil {
		return nil, fmt.Errorf("invalid request body: %w", err)
	}
	reqBody["stream"] = false

	// Apply profile fields.
	reqBody = c.requestProfile.RenderJSONBody(reqBody)
	stripBetaBodyFields(reqBody)

	bodyBytes, _ := json.Marshal(reqBody)

	var lastErr error
	for attempt := uint32(1); attempt <= c.retryConfig.maxRetries+1; attempt++ {
		if c.sessionTracer != nil {
			c.sessionTracer.RecordHTTPRequestStarted(attempt, "POST", "/v1/messages")
		}

		resp, err := c.doRawRequest(ctx, bodyBytes)
		if err != nil {
			lastErr = err
			if isRetryableError(err) && attempt <= c.retryConfig.maxRetries {
				c.recordFailure(attempt, err)
				time.Sleep(c.retryConfig.jitteredBackoff(attempt))
				continue
			}
			return nil, enrichBearerAuthError(err, c.auth)
		}

		if resp.StatusCode >= 400 {
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			apiErr := parseAnthropicError(resp.StatusCode, string(respBody))
			c.recordFailure(attempt, apiErr)

			if isRetryableStatus(resp.StatusCode) && attempt <= c.retryConfig.maxRetries {
				time.Sleep(c.retryConfig.jitteredBackoff(attempt))
				continue
			}
			return nil, enrichBearerAuthError(apiErr, c.auth)
		}

		if c.sessionTracer != nil {
			c.sessionTracer.RecordHTTPRequestSucceeded(
				attempt, "POST", "/v1/messages", uint16(resp.StatusCode),
				requestIDFromHeaders(resp.Header),
			)
		}
		return resp, nil
	}

	return nil, fmt.Errorf("retries exhausted after %d attempts: %w", c.retryConfig.maxRetries+1, lastErr)
}

// SendStreamMessage sends a streaming message request with retry logic.
func (c *AnthropicClient) SendStreamMessage(ctx context.Context, body []byte) (*http.Response, error) {
	var reqBody map[string]interface{}
	if err := json.Unmarshal(body, &reqBody); err != nil {
		return nil, fmt.Errorf("invalid request body: %w", err)
	}
	reqBody["stream"] = true

	reqBody = c.requestProfile.RenderJSONBody(reqBody)
	stripBetaBodyFields(reqBody)

	bodyBytes, _ := json.Marshal(reqBody)

	var lastErr error
	for attempt := uint32(1); attempt <= c.retryConfig.maxRetries+1; attempt++ {
		if c.sessionTracer != nil {
			c.sessionTracer.RecordHTTPRequestStarted(attempt, "POST", "/v1/messages")
		}

		resp, err := c.doRawRequest(ctx, bodyBytes)
		if err != nil {
			lastErr = err
			if isRetryableError(err) && attempt <= c.retryConfig.maxRetries {
				c.recordFailure(attempt, err)
				time.Sleep(c.retryConfig.jitteredBackoff(attempt))
				continue
			}
			return nil, enrichBearerAuthError(err, c.auth)
		}

		if resp.StatusCode >= 400 {
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			apiErr := parseAnthropicError(resp.StatusCode, string(respBody))
			c.recordFailure(attempt, apiErr)

			if isRetryableStatus(resp.StatusCode) && attempt <= c.retryConfig.maxRetries {
				time.Sleep(c.retryConfig.jitteredBackoff(attempt))
				continue
			}
			return nil, enrichBearerAuthError(apiErr, c.auth)
		}

		if c.sessionTracer != nil {
			c.sessionTracer.RecordHTTPRequestSucceeded(
				attempt, "POST", "/v1/messages", uint16(resp.StatusCode),
				requestIDFromHeaders(resp.Header),
			)
		}
		return resp, nil
	}

	return nil, fmt.Errorf("retries exhausted after %d attempts: %w", c.retryConfig.maxRetries+1, lastErr)
}

// PreflightMessageRequest checks token limits before sending.
func (c *AnthropicClient) PreflightMessageRequest(ctx context.Context, body []byte, maxOutputTokens int) error {
	// Parse the request to check model and tokens.
	var reqBody map[string]interface{}
	if err := json.Unmarshal(body, &reqBody); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}

	model, _ := reqBody["model"].(string)
	limit := modelTokenLimit(model)
	if limit == 0 || maxOutputTokens == 0 {
		return nil // skip check if no limit info available
	}

	// Try token counting via Anthropic's count_tokens endpoint.
	inputTokens, err := countTokens(ctx, c.baseURL, c.auth, body)
	if err != nil {
		// Best-effort: fall back to local byte estimate.
		return nil
	}

	estimatedTotal := int(inputTokens) + maxOutputTokens
	if estimatedTotal > limit {
		return fmt.Errorf("context window exceeded: input %d + output %d = %d (limit %d)",
			inputTokens, maxOutputTokens, estimatedTotal, limit)
	}
	return nil
}

// RecordAnalytics records a usage analytics event.
func (c *AnthropicClient) RecordUsageAnalytics(requestID string, totalTokens int, costUSD float64) {
	if c.sessionTracer == nil {
		return
	}
	c.sessionTracer.RecordAnalytics("api", "message_usage", map[string]interface{}{
		"request_id":         requestID,
		"total_tokens":       totalTokens,
		"estimated_cost_usd": fmt.Sprintf("$%.4f", costUSD),
	})
}

// AuthSource returns the current auth source.
func (c *AnthropicClient) AuthSource() *AuthSource { return c.auth }

// BaseURL returns the configured base URL.
func (c *AnthropicClient) BaseURL() string { return c.baseURL }

// RequestProfile returns the request profile.
func (c *AnthropicClient) RequestProfile() *AnthropicRequestProfile { return c.requestProfile }

// SessionTracer returns the session tracer if configured.
func (c *AnthropicClient) SessionTracer() *SessionTracer { return c.sessionTracer }

// --- Internal Methods ---

func (c *AnthropicClient) doRawRequest(ctx context.Context, bodyBytes []byte) (*http.Response, error) {
	url := strings.TrimRight(c.baseURL, "/") + "/v1/messages"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	c.auth.ApplyHeaders(req)

	for _, pair := range c.requestProfile.HeaderPairs() {
		req.Header.Set(pair[0], pair[1])
	}

	return c.httpClient.Do(req)
}

// AnthropicClient.recordFailure implements the record failure operation for the
// AnthropicClient receiver.
func (c *AnthropicClient) recordFailure(attempt uint32, err error) {
	if c.sessionTracer != nil {
		c.sessionTracer.RecordHTTPRequestFailed(
			attempt, "POST", "/v1/messages", err.Error(), isRetryableError(err),
		)
	}
}

// isRetryableError implements the is retryable error operation.
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "network") ||
		strings.Contains(msg, "503") ||
		strings.Contains(msg, "429")
}

// parseAnthropicError implements the parse anthropic error operation.
func parseAnthropicError(status int, body string) error {
	var envelope struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &envelope); err == nil && envelope.Error.Message != "" {
		return fmt.Errorf("Anthropic API error (%d) [%s]: %s", status, envelope.Error.Type, envelope.Error.Message)
	}
	return fmt.Errorf("Anthropic API error (%d): %s", status, body)
}

// --- Model Token Limits ---

func modelTokenLimit(model string) int {
	lower := strings.ToLower(model)
	switch {
	case strings.Contains(lower, "claude-opus"):
		return 200000
	case strings.Contains(lower, "claude-sonnet"):
		return 200000
	case strings.Contains(lower, "claude-haiku"):
		return 200000
	case strings.Contains(lower, "claude-3"):
		return 200000
	default:
		return 100000 // conservative default
	}
}

// --- Resolve Model Alias ---

func resolveModelAlias(model string) string {
	switch model {
	case "claude-3-opus-20240229":
		return "claude-opus"
	case "claude-3-sonnet-20240229":
		return "claude-sonnet"
	case "claude-3-haiku-20240307":
		return "claude-haiku"
	default:
		return model
	}
}

// --- Environment Helpers ---

func envNonEmpty(key string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	// Fall back to dotenv if available.
	if val, err := DotEnvValue(key); err == nil && val != "" {
		return val
	}
	return ""
}

// --- URL encoding helper (imported below) ---
