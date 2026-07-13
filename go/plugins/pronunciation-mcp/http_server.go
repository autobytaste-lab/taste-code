// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// tokenBucket is a simple concurrency-safe token-bucket rate limiter
// with no external dependencies.
type tokenBucket struct {
	mu       sync.Mutex
	rate     float64
	burst    float64
	tokens   float64
	lastTime time.Time
}

func newTokenBucket(rate, burst float64) *tokenBucket {
	return &tokenBucket{
		rate:     rate,
		burst:    burst,
		tokens:   burst,
		lastTime: time.Now(),
	}
}

// Allow reports whether one token can be consumed right now.
func (tb *tokenBucket) Allow() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(tb.lastTime).Seconds()
	tb.lastTime = now
	tb.tokens += elapsed * tb.rate
	if tb.tokens > tb.burst {
		tb.tokens = tb.burst
	}
	if tb.tokens >= 1.0 {
		tb.tokens -= 1.0
		return true
	}
	return false
}

// dailyCounter tracks a running count that resets every calendar day.
type dailyCounter struct {
	mu       sync.Mutex
	date     string // YYYY-MM-DD
	count    int
	maxDaily int
}

type httpCheckRequest struct {
	AudioPath    string `json:"audio_path,omitempty"`
	AudioBase64  string `json:"audio_base64,omitempty"`
	ExpectedText string `json:"expected_text,omitempty"`
	ContentType  string `json:"content_type,omitempty"`
	Language     string `json:"language,omitempty"`
}

func (r *Runtime) ServeHTTP(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", r.httpHealthHandler)
	mux.Handle("/status", r.withHTTPGuards(http.HandlerFunc(r.httpStatusHandler), true))
	mux.Handle("/check", r.withHTTPGuards(http.HandlerFunc(r.httpCheckHandler), true))
	mux.Handle("/v1/learning/pronunciation/check", r.withHTTPGuards(http.HandlerFunc(r.httpLearningPronunciationCheckHandler), true))
	mux.Handle("/v1/learning/speaking/check", r.withHTTPGuards(http.HandlerFunc(r.httpLearningSpeakingCheckHandler), true))
	mux.Handle("/v1/learning/pronunciation/speech", r.withHTTPGuards(http.HandlerFunc(r.httpLearningSpeechHandler), true))
	if r.cfg.HTTPServeUI {
		mux.Handle("/", r.withHTTPGuards(r.httpUIHandler(), false))
	}

	addr := net.JoinHostPort(r.cfg.HTTPHost, fmt.Sprintf("%d", r.cfg.HTTPPort))
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       r.cfg.HTTPTimeout,
		WriteTimeout:      r.cfg.HTTPTimeout,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 * 1024,
	}

	errc := make(chan error, 1)
	go func() {
		err := srv.ListenAndServe()
		if err == http.ErrServerClosed {
			err = nil
		}
		errc <- err
	}()

	fmt.Printf("pronunciation HTTP server listening on http://%s\n", addr)
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return <-errc
	case err := <-errc:
		return err
	}
}

func (r *Runtime) httpHealthHandler(w http.ResponseWriter, req *http.Request) {
	r.setSecurityHeaders(w)
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"status": "ok",
		},
	})
}

func (r *Runtime) httpStatusHandler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET")
		return
	}
	if !r.requireHTTPAuth(w, req) {
		return
	}
	writeJSON(w, http.StatusOK, toolResponse{Success: true, Data: r.svc.Status("http")})
}

func (r *Runtime) httpCheckHandler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	if !r.requireHTTPAuth(w, req) {
		return
	}
	defer req.Body.Close()
	var input httpCheckRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, r.cfg.MaxAudioBytes+1024*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "REQUEST_INVALID", err.Error())
		return
	}
	payload, status := r.runHTTPCheck(req.Context(), input)
	writeJSON(w, status, payload)
}

func (r *Runtime) httpLearningPronunciationCheckHandler(w http.ResponseWriter, req *http.Request) {
	r.httpLearningAudioCheckHandler(w, req, "pronunciation")
}

func (r *Runtime) httpLearningSpeakingCheckHandler(w http.ResponseWriter, req *http.Request) {
	r.httpLearningAudioCheckHandler(w, req, "speaking")
}

// httpLearningSpeechHandler proxies TTS requests to the Python learning API.
func (r *Runtime) httpLearningSpeechHandler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	if !r.requireHTTPAuth(w, req) {
		return
	}
	targetURL := r.learningAPIURL("/v1/learning/pronunciation/speech")
	if targetURL == "" {
		writeHTTPError(w, http.StatusServiceUnavailable, "LEARNING_API_UNCONFIGURED", "learning API URL is not configured")
		return
	}
	proxyReq, err := http.NewRequestWithContext(req.Context(), http.MethodPost, targetURL, req.Body)
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "PROXY_CREATE_FAILED", err.Error())
		return
	}
	proxyReq.Header.Set("Content-Type", "application/json")
	httpClient := &http.Client{Timeout: r.cfg.HTTPTimeout}
	resp, err := httpClient.Do(proxyReq)
	if err != nil {
		writeHTTPError(w, http.StatusBadGateway, "LEARNING_API_UNREACHABLE", err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		writeHTTPError(w, resp.StatusCode, "SPEECH_FAILED", strings.TrimSpace(string(body)))
		return
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "audio/wav"
	}
	audio, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "AUDIO_READ_FAILED", err.Error())
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(audio)
}

func (r *Runtime) learningAPIURL(path string) string {
	base := strings.TrimSpace(r.cfg.ModelURL)
	if base == "" {
		base = strings.TrimSpace(r.cfg.LocalAPIURL)
	}
	if base == "" {
		return ""
	}
	base = strings.TrimSuffix(base, "/transcribe")
	base = strings.TrimSuffix(base, "/")
	return base + path
}

func (r *Runtime) httpLearningAudioCheckHandler(w http.ResponseWriter, req *http.Request, kind string) {
	if req.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	// Proxy the multipart request directly to the Python learning API,
	// which returns the rich PronunciationCheckResponse with full
	// scores, teacher_notes, word-level IPA/phoneme data, etc.
	targetURL := r.learningAPIURL("/v1/learning/" + kind + "/check")
	if targetURL == "" {
		writeHTTPError(w, http.StatusServiceUnavailable, "LEARNING_API_UNCONFIGURED", "learning API URL is not configured")
		return
	}
	defer req.Body.Close()
	proxyReq, err := http.NewRequestWithContext(req.Context(), http.MethodPost, targetURL, req.Body)
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "PROXY_CREATE_FAILED", err.Error())
		return
	}
	proxyReq.Header.Set("Content-Type", req.Header.Get("Content-Type"))
	httpClient := &http.Client{Timeout: r.cfg.HTTPTimeout}
	resp, err := httpClient.Do(proxyReq)
	if err != nil {
		writeHTTPError(w, http.StatusBadGateway, "LEARNING_API_UNREACHABLE", err.Error())
		return
	}
	defer resp.Body.Close()
	// Relay the Python learning API response directly to the frontend.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "RESPONSE_READ_FAILED", err.Error())
		return
	}
	if resp.StatusCode != http.StatusOK {
		writeHTTPError(w, resp.StatusCode, "LEARNING_CHECK_FAILED", strings.TrimSpace(string(body)))
		return
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (r *Runtime) runHTTPCheck(ctx context.Context, input httpCheckRequest) (toolResponse, int) {
	if strings.TrimSpace(input.AudioPath) != "" && !r.cfg.HTTPAllowAudioPath {
		return toolResponse{Success: false, Error: &toolError{Code: "AUDIO_PATH_DISABLED", Message: "audio_path is disabled in HTTP mode; upload audio bytes instead"}}, http.StatusBadRequest
	}
	svcReq := PronunciationCheckRequest{
		AudioPath:    strings.TrimSpace(input.AudioPath),
		AudioBase64:  strings.TrimSpace(input.AudioBase64),
		ExpectedText: strings.TrimSpace(input.ExpectedText),
		ContentType:  strings.TrimSpace(input.ContentType),
		Language:     strings.TrimSpace(input.Language),
	}
	result := r.svc.Check(ctx, svcReq)
	if result.Error != nil {
		if result.ErrorCode == "AUDIO_TOO_LARGE" || result.ErrorCode == "AUDIO_INPUT_INVALID" {
			return toolResponse{Success: false, Error: &toolError{Code: result.ErrorCode, Message: redactSecrets(result.Error.Error())}}, http.StatusBadRequest
		}
		return toolResponse{Success: false, Error: &toolError{Code: "CHECK_FAILED", Message: redactSecrets(result.Error.Error())}}, http.StatusInternalServerError
	}
	data := map[string]any{
		"assessment":        result.Assessment,
		"assessment_source": "python",
	}
	if svcReq.Language != "" {
		data["language"] = svcReq.Language
	}
	return toolResponse{Success: true, Data: data}, http.StatusOK
}

func (r *Runtime) withHTTPGuards(next http.Handler, requireOrigin bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.setSecurityHeaders(w)

		// IP allowlist check
		if !r.isIPAllowed(req) {
			r.logRequest(req, http.StatusForbidden, "")
			writeHTTPError(w, http.StatusForbidden, "IP_FORBIDDEN", "your IP is not allowed")
			return
		}

		// Rate limiting
		isAudioEndpoint := strings.HasPrefix(req.URL.Path, "/check") ||
			strings.HasPrefix(req.URL.Path, "/v1/learning/pronunciation/check") ||
			strings.HasPrefix(req.URL.Path, "/v1/learning/speaking/check") ||
			strings.HasPrefix(req.URL.Path, "/v1/learning/pronunciation/speech")
		limiter := r.apiLimiter
		if isAudioEndpoint {
			limiter = r.audioLimiter
		}
		if !limiter.Allow() {
			r.logRequest(req, http.StatusTooManyRequests, "")
			w.Header().Set("Retry-After", "1")
			writeHTTPError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests, slow down")
			return
		}

		if req.Method == http.MethodOptions {
			r.handlePreflight(w, req)
			return
		}
		if requireOrigin && !r.validRequestOrigin(req) {
			r.logRequest(req, http.StatusForbidden, "")
			writeHTTPError(w, http.StatusForbidden, "ORIGIN_FORBIDDEN", "request origin is not allowed")
			return
		}
		if !r.applyCORS(w, req) {
			r.logRequest(req, http.StatusForbidden, "")
			writeHTTPError(w, http.StatusForbidden, "ORIGIN_FORBIDDEN", "request origin is not allowed")
			return
		}
		if req.Method == http.MethodPost {
			req.Body = http.MaxBytesReader(w, req.Body, r.cfg.MaxAudioBytes+1024*1024)
		}
		next.ServeHTTP(w, req)
	})
}

// clientIP returns the client IP address, respecting X-Forwarded-For when
// Cloudflare trust-proxy mode is enabled.
func (r *Runtime) clientIP(req *http.Request) string {
	if r.cfg.CFTrustProxy {
		if fwd := req.Header.Get("X-Forwarded-For"); fwd != "" {
			parts := strings.Split(fwd, ",")
			if ip := strings.TrimSpace(parts[0]); ip != "" {
				return ip
			}
		}
		if cfIP := req.Header.Get("CF-Connecting-IP"); cfIP != "" {
			return cfIP
		}
		if trueClient := req.Header.Get("True-Client-IP"); trueClient != "" {
			return trueClient
		}
	}
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return req.RemoteAddr
	}
	return host
}

// isIPAllowed checks the client IP against the configured IP allowlist.
// If no allowlist is configured (empty), all IPs are allowed.
func (r *Runtime) isIPAllowed(req *http.Request) bool {
	allowedIPs := r.cfg.HTTPAllowedIPs
	if len(allowedIPs) == 0 {
		return true
	}
	clientIP := net.ParseIP(r.clientIP(req))
	if clientIP == nil {
		return false
	}
	for _, cidr := range allowedIPs {
		_, cidrNet, err := net.ParseCIDR(cidr)
		if err != nil {
			continue
		}
		if cidrNet.Contains(clientIP) {
			return true
		}
	}
	return false
}

// logRequest emits a structured access log line to stderr.
func (r *Runtime) logRequest(req *http.Request, status int, user string) {
	host := r.clientIP(req)
	if user == "" {
		user = "-"
	}
	ua := req.UserAgent()
	if ua == "" {
		ua = "-"
	}
	// Log Cloudflare Access identity if available
	cfUser := req.Header.Get("Cf-Access-Authenticated-User-Email")
	cfID := req.Header.Get("Cf-Access-Authenticated-User-Id")
	if cfUser != "" {
		user = "cf:" + cfUser
	} else if cfID != "" {
		user = "cf:" + cfID
	}
	fmt.Fprintf(os.Stderr, "[PRONUNCIATION] %s | %s %s | %d | user=%s | ip=%s | ua=%s\n",
		time.Now().Format(time.RFC3339),
		req.Method, req.URL.Path, status, user, host, ua,
	)
}

// requireHTTPAuth dispatches to the configured authentication mode.
func (r *Runtime) requireHTTPAuth(w http.ResponseWriter, req *http.Request) bool {
	mode := r.effectiveAuthMode()
	switch mode {
	case AuthModeCloudflare:
		return r.requireCloudflareAuth(w, req)
	case AuthModeHybrid:
		// Try Cloudflare first, then fall back to Basic Auth
		if r.tryCloudflareAuth(req) {
			return true
		}
		return r.requireBasicAuth(w, req)
	default:
		return r.requireBasicAuth(w, req)
	}
}

// effectiveAuthMode returns the auth mode to use, defaulting to "basic".
func (r *Runtime) effectiveAuthMode() string {
	if r.cfg.AuthMode == AuthModeCloudflare || r.cfg.AuthMode == AuthModeHybrid {
		return r.cfg.AuthMode
	}
	// Auto-detect: if Cloudflare config is present, default to hybrid so
	// existing Basic Auth still works while Cloudflare Access is being set up.
	if r.cloudflareConfigured() {
		return AuthModeHybrid
	}
	return AuthModeBasic
}

// httpAuthConfigured reports whether any authentication mechanism is configured.
func (r *Runtime) httpAuthConfigured() bool {
	return r.basicAuthConfigured() || r.cloudflareConfigured()
}

func (r *Runtime) basicAuthConfigured() bool {
	return r.cfg.AuthUsername != "" && validSHA256Hex(r.cfg.AuthPasswordSHA256)
}

func (r *Runtime) cloudflareConfigured() bool {
	return r.cfg.CFAccessAuthDomain != "" || r.cfg.CFPolicyAudience != "" ||
		r.cfg.CFServiceTokenID != "" || r.cfg.CFServiceTokenSecret != ""
}

// requireBasicAuth enforces HTTP Basic Authentication.
func (r *Runtime) requireBasicAuth(w http.ResponseWriter, req *http.Request) bool {
	if !r.basicAuthConfigured() {
		writeHTTPError(w, http.StatusServiceUnavailable, "AUTH_NOT_CONFIGURED", "basic authentication is not configured")
		return false
	}
	username, password, ok := req.BasicAuth()
	if !ok || !r.validHTTPBasicCredentials(username, password) {
		r.logRequest(req, http.StatusUnauthorized, username)
		w.Header().Set("WWW-Authenticate", `Basic realm="pronunciation", charset="UTF-8"`)
		if isStaticAssetPath(req.URL.Path) {
			w.WriteHeader(http.StatusUnauthorized)
		} else {
			writeHTTPError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid username or password")
		}
		return false
	}
	return true
}

func (r *Runtime) validHTTPBasicCredentials(username, password string) bool {
	if !r.basicAuthConfigured() {
		return false
	}
	passwordHash := sha256.Sum256([]byte(password))
	passwordHashHex := hex.EncodeToString(passwordHash[:])
	usernameOK := subtle.ConstantTimeCompare([]byte(username), []byte(r.cfg.AuthUsername)) == 1
	passwordOK := subtle.ConstantTimeCompare([]byte(passwordHashHex), []byte(r.cfg.AuthPasswordSHA256)) == 1
	return usernameOK && passwordOK
}

// requireCloudflareAuth enforces Cloudflare Zero Trust authentication.
// It checks for a valid Access JWT or Service Token.
func (r *Runtime) requireCloudflareAuth(w http.ResponseWriter, req *http.Request) bool {
	if !r.cloudflareConfigured() {
		writeHTTPError(w, http.StatusServiceUnavailable, "AUTH_NOT_CONFIGURED", "Cloudflare Access is not configured")
		return false
	}
	if r.tryCloudflareAuth(req) {
		return true
	}
	r.logRequest(req, http.StatusUnauthorized, "")
	writeHTTPError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Cloudflare Access authentication failed")
	return false
}

// tryCloudflareAuth attempts to authenticate via Cloudflare Access headers.
// Returns true if any mechanism succeeds.
func (r *Runtime) tryCloudflareAuth(req *http.Request) bool {
	// 1. Validate Cf-Access-Jwt-Assertion header (JWT from Cloudflare Access)
	if jwtVal := req.Header.Get("Cf-Access-Jwt-Assertion"); jwtVal != "" {
		if r.validateCloudflareJWT(jwtVal) {
			return true
		}
	}
	// 2. Check Cf-Access-Authenticated-User-Email header (set by Cloudflare after validation)
	if email := req.Header.Get("Cf-Access-Authenticated-User-Email"); email != "" {
		return true
	}
	// 3. Validate Service Token via Cf-Access-Client-Id + Cf-Access-Client-Secret
	if clientID := req.Header.Get("Cf-Access-Client-Id"); clientID != "" {
		if r.validateServiceToken(clientID, req.Header.Get("Cf-Access-Client-Secret")) {
			return true
		}
	}
	// 4. For API clients: check Authorization: Bearer <token> matching service token
	if auth := req.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		token := strings.TrimPrefix(auth, "Bearer ")
		if r.cfg.CFServiceTokenSecret != "" && subtle.ConstantTimeCompare([]byte(token), []byte(r.cfg.CFServiceTokenSecret)) == 1 {
			return true
		}
	}
	return false
}

// --- Cloudflare Access JWT Validation ---

// cfPublicKey caches RSA public keys fetched from the Cloudflare Access JWKS endpoint.
type cfPublicKey struct {
	mu       sync.RWMutex
	keys     map[string]*rsa.PublicKey // key ID -> public key
	lastFetch time.Time
}

var cfKeyCache cfPublicKey

// validateCloudflareJWT validates a Cloudflare Access JWT token.
// It parses the JWT, fetches the JWKS, and validates the RSA signature.
func (r *Runtime) validateCloudflareJWT(token string) bool {
	if r.cfg.CFAccessAuthDomain == "" {
		return false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	// Parse header to get the key ID (kid)
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return false
	}
	if header.Alg != "RS256" && header.Alg != "RS384" && header.Alg != "RS512" {
		return false
	}
	// Parse payload for claims validation
	payloadJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var claims struct {
		Iss string `json:"iss"`
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Nbf int64  `json:"nbf,omitempty"`
		Sub string `json:"sub,omitempty"`
		Email string `json:"email,omitempty"`
	}
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return false
	}
	// Validate issuer: must be https://<auth-domain>.cloudflareaccess.com
	expectedIss := fmt.Sprintf("https://%s.cloudflareaccess.com", r.cfg.CFAccessAuthDomain)
	if r.cfg.CFAccessAuthDomain != "" && claims.Iss != expectedIss {
		// Also try without .cloudflareaccess.com suffix (custom auth domains)
		expectedIss2 := fmt.Sprintf("https://%s", r.cfg.CFAccessAuthDomain)
		if claims.Iss != expectedIss2 {
			if !strings.HasPrefix(claims.Iss, "https://") || !strings.Contains(claims.Iss, r.cfg.CFAccessAuthDomain) {
				return false
			}
		}
	}
	// Validate audience (Policy Audience Tag)
	if r.cfg.CFPolicyAudience != "" && claims.Aud != r.cfg.CFPolicyAudience {
		return false
	}
	// Validate expiration
	now := time.Now().Unix()
	if claims.Exp > 0 && now >= claims.Exp {
		return false
	}
	// Validate not-before
	if claims.Nbf > 0 && now < claims.Nbf {
		return false
	}
	// Fetch the public key for this kid
	pubKey, err := r.fetchCFPublicKey(header.Kid)
	if err != nil {
		return false
	}
	// Verify the signature
	signingInput := parts[0] + "." + parts[1]
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	hashAlg := crypto.SHA256
	if header.Alg == "RS384" {
		hashAlg = crypto.SHA384
	} else if header.Alg == "RS512" {
		hashAlg = crypto.SHA512
	}
	h := hashAlg.New()
	h.Write([]byte(signingInput))
	digest := h.Sum(nil)
	err = rsa.VerifyPKCS1v15(pubKey, hashAlg, digest, signature)
	return err == nil
}

// fetchCFPublicKey fetches the JWKS from Cloudflare Access and returns the
// RSA public key for the given key ID. Results are cached for 1 hour.
func (r *Runtime) fetchCFPublicKey(kid string) (*rsa.PublicKey, error) {
	cfKeyCache.mu.RLock()
	if cached, ok := cfKeyCache.keys[kid]; ok && time.Since(cfKeyCache.lastFetch) < time.Hour {
		cfKeyCache.mu.RUnlock()
		return cached, nil
	}
	cfKeyCache.mu.RUnlock()

	cfKeyCache.mu.Lock()
	defer cfKeyCache.mu.Unlock()

	// Double-check after acquiring write lock
	if cached, ok := cfKeyCache.keys[kid]; ok && time.Since(cfKeyCache.lastFetch) < time.Hour {
		return cached, nil
	}

	// Fetch JWKS from Cloudflare
	jwksURL := fmt.Sprintf("https://%s/cdn-cgi/access/certs", r.cfg.CFAccessAuthDomain)
	if !strings.HasPrefix(r.cfg.CFAccessAuthDomain, "http") {
		jwksURL = fmt.Sprintf("https://%s.cloudflareaccess.com/cdn-cgi/access/certs", r.cfg.CFAccessAuthDomain)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(jwksURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch JWKS: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return nil, fmt.Errorf("failed to read JWKS response: %w", err)
	}

	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`  // modulus
			E   string `json:"e"`  // exponent
			Alg string `json:"alg"`
			Use string `json:"use"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &jwks); err != nil {
		return nil, fmt.Errorf("failed to parse JWKS: %w", err)
	}

	if cfKeyCache.keys == nil {
		cfKeyCache.keys = make(map[string]*rsa.PublicKey)
	}
	for _, key := range jwks.Keys {
		if key.Use != "" && key.Use != "sig" {
			continue
		}
		if key.Kty != "RSA" {
			continue
		}
		pubKey, err := rsaPublicKeyFromJWK(key.N, key.E)
		if err != nil {
			continue
		}
		cfKeyCache.keys[key.Kid] = pubKey
	}
	cfKeyCache.lastFetch = time.Now()

	if pubKey, ok := cfKeyCache.keys[kid]; ok {
		return pubKey, nil
	}
	return nil, fmt.Errorf("no public key found for kid: %s", kid)
}

// rsaPublicKeyFromJWK creates an *rsa.PublicKey from base64url-encoded
// modulus (n) and exponent (e) values as used in JWK format.
func rsaPublicKeyFromJWK(nB64, eB64 string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nB64)
	if err != nil {
		return nil, err
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eB64)
	if err != nil {
		return nil, err
	}
	if len(eBytes) < 8 {
		padding := make([]byte, 8-len(eBytes))
		eBytes = append(padding, eBytes...)
	}
	e := new(big.Int).SetBytes(eBytes).Int64()
	n := new(big.Int).SetBytes(nBytes)
	return &rsa.PublicKey{N: n, E: int(e)}, nil
}

// validateServiceToken validates a Cloudflare Access Service Token.
// The Client ID is checked against the configured token ID, and the
// Client Secret is validated as a Bearer token against the configured secret.
func (r *Runtime) validateServiceToken(clientID, clientSecret string) bool {
	if r.cfg.CFServiceTokenID == "" || r.cfg.CFServiceTokenSecret == "" {
		return false
	}
	// Cf-Access-Client-Id should match the configured service token ID
	if subtle.ConstantTimeCompare([]byte(clientID), []byte(r.cfg.CFServiceTokenID)) != 1 {
		return false
	}
	// Cf-Access-Client-Secret should match the configured service token secret
	if subtle.ConstantTimeCompare([]byte(clientSecret), []byte(r.cfg.CFServiceTokenSecret)) != 1 {
		return false
	}
	return true
}

func (r *Runtime) setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Permissions-Policy", "camera=(), geolocation=(), payment=(), usb=(), serial=()")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' https://static.cloudflareinsights.com; style-src 'self' 'unsafe-inline'; img-src 'self' data:; media-src 'self' blob:; connect-src 'self' https://cloudflareinsights.com; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	if r.cfg.HTTPRequireHTTPS {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
}

func (r *Runtime) handlePreflight(w http.ResponseWriter, req *http.Request) {
	r.setSecurityHeaders(w)
	if !r.applyCORS(w, req) {
		writeHTTPError(w, http.StatusForbidden, "ORIGIN_FORBIDDEN", "request origin is not allowed")
		return
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.Header().Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
}

func (r *Runtime) applyCORS(w http.ResponseWriter, req *http.Request) bool {
	origin := strings.TrimSpace(req.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	// Allow same-origin requests (browser may send Origin header
	// when HTML tags use the "crossorigin" attribute).
	if r.isSameOrigin(origin, req) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Add("Vary", "Origin")
		return true
	}
	if !r.originAllowed(origin) {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Add("Vary", "Origin")
	return true
}

func (r *Runtime) validRequestOrigin(req *http.Request) bool {
	origin := strings.TrimSpace(req.Header.Get("Origin"))
	if origin != "" {
		if r.isSameOrigin(origin, req) {
			return true
		}
		return r.originAllowed(origin)
	}
	referer := strings.TrimSpace(req.Header.Get("Referer"))
	if referer != "" {
		if r.isSameOrigin(referer, req) {
			return true
		}
		return r.originAllowed(referer)
	}
	return true
}

func (r *Runtime) isSameOrigin(url string, req *http.Request) bool {
	scheme := "http"
	if req.TLS != nil {
		scheme = "https"
	} else if fp := req.Header.Get("X-Forwarded-Proto"); fp == "https" {
		scheme = "https"
	}
	expected := fmt.Sprintf("%s://%s", scheme, req.Host)
	if url == expected {
		return true
	}
	expectedWithSlash := expected + "/"
	return strings.HasPrefix(url, expectedWithSlash)
}

func (r *Runtime) originAllowed(origin string) bool {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return true
	}
	for _, allowed := range r.cfg.HTTPAllowedOrigins {
		if origin == strings.TrimRight(allowed, "/") {
			return true
		}
	}
	return false
}

func (r *Runtime) httpUIHandler() http.Handler {
	dir := r.cfg.HTTPUIDir
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !r.requireHTTPAuth(w, req) {
			return
		}
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET")
			return
		}
		if dir == "" {
			writeHTTPError(w, http.StatusNotFound, "UI_NOT_CONFIGURED", "web UI directory is not configured")
			return
		}
		clean := filepath.Clean("/" + req.URL.Path)
		path := filepath.Join(dir, strings.TrimPrefix(clean, "/"))
		if !pathWithinDir(dir, path) {
			writeHTTPError(w, http.StatusForbidden, "PATH_FORBIDDEN", "invalid UI path")
			return
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			path = filepath.Join(dir, "index.html")
			info, err = os.Stat(path)
		}
		if err != nil || info.IsDir() {
			writeHTTPError(w, http.StatusNotFound, "UI_NOT_FOUND", "web UI assets are not built")
			return
		}
		file, err := os.Open(path)
		if err != nil {
			writeHTTPError(w, http.StatusNotFound, "UI_NOT_FOUND", "web UI asset is not readable")
			return
		}
		defer file.Close()
		http.ServeContent(w, req, filepath.Base(path), info.ModTime(), file)
	})
}

func pathWithinDir(dir, path string) bool {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absDir, absPath)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../") && !filepath.IsAbs(rel)
}

func validSHA256Hex(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// isStaticAssetPath returns true for request paths that look like
// static web assets (e.g., .css, .js, .png, .svg, .ico, .woff2).
// These are returned without a JSON body on 401 to avoid MIME type
// errors in the browser (e.g., application/json for a .css request).
func isStaticAssetPath(path string) bool {
	switch filepath.Ext(path) {
	case ".css", ".js", ".mjs", ".ts", ".tsx",
		".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".webp",
		".woff", ".woff2", ".ttf", ".eot",
		".json", ".map",
		".html", ".htm":
		return true
	}
	return false
}

func writeHTTPError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, toolResponse{Success: false, Error: &toolError{Code: code, Message: redactSecrets(message)}})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
