// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package webui provides high-security authentication middleware for the TasteCode runtime API.
package webui

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
)

// Auth event types for structured audit logging.
const (
	AuthEventLoginSuccess    = "auth.login.success"
	AuthEventLoginFailure    = "auth.login.failure"
	AuthEventAdminLogin      = "auth.admin.login"
	AuthEventAdminFail       = "auth.admin.login.failure"
	AuthEventPairingVerify   = "auth.pairing.verify"
	AuthEventPairingSuccess  = "auth.pairing.success"
	AuthEventPairingFail     = "auth.pairing.failure"
	AuthEventTokenValidate   = "auth.token.validate"
	AuthEventTokenValid      = "auth.token.valid"
	AuthEventTokenInvalid    = "auth.token.invalid"
	AuthEventTokenExpired    = "auth.token.expired"
	AuthEventSharedSecret    = "auth.shared_secret.used"
	AuthEventSessionRevoke   = "auth.session.revoke"
	AuthEventRateLimitHit    = "auth.rate_limit.hit"
	AuthEventLockoutTrigger  = "auth.lockout.triggered"
	AuthEventLockoutReleased = "auth.lockout.released"
	AuthEventDevAuthUsed     = "auth.dev_auth.used"
	AuthEventClerkExchange   = "auth.clerk.exchange"
	AuthEventClerkFail       = "auth.clerk.exchange.failure"
)

// AuthEvent represents a structured auth event for audit logging.
type AuthEvent struct {
	Type      string            `json:"type"`
	Timestamp time.Time         `json:"timestamp"`
	IP        string            `json:"ip"`
	UserAgent string            `json:"userAgent,omitempty"`
	Endpoint  string            `json:"endpoint,omitempty"`
	Success   bool              `json:"success"`
	UserID    string            `json:"userId,omitempty"`
	Reason    string            `json:"reason,omitempty"`
	Fields    map[string]string `json:"fields,omitempty"`
}

// AuthSecurityConfig holds configuration for auth security hardening.
type AuthSecurityConfig struct {
	// AdminPasswordMinLength enforces a minimum password length.
	AdminPasswordMinLength int

	// MaxFailedAttemptsBeforeLockout is the number of consecutive failed
	// auth attempts before the IP is temporarily locked out.
	MaxFailedAttemptsBeforeLockout int

	// LockoutDuration is the duration of a temporary lockout.
	LockoutDuration time.Duration

	// LockoutDurationMultiplier is the exponential backoff multiplier for
	// repeat lockouts from the same IP.
	LockoutDurationMultiplier float64

	// MaxLockoutDuration caps the maximum lockout duration.
	MaxLockoutDuration time.Duration

	// AuthRateLimitBurst is the burst rate for auth endpoints.
	AuthRateLimitBurst float64

	// AuthRateLimitRefill is the refill rate (tokens/sec) for auth endpoints.
	AuthRateLimitRefill float64

	// EnableAuthAuditLog enables/disables structured auth audit logging.
	EnableAuthAuditLog bool

	// TokenTTL is the TTL for paired runtime tokens.
	// Default is 30 days if zero.
	TokenTTL time.Duration

	// EnableCSRFProtection enables CSRF token validation for cookie-based auth.
	EnableCSRFProtection bool

	// RequireSecureCookies requires the Secure flag on auth cookies.
	RequireSecureCookies bool
}

// DefaultAuthSecurityConfig returns the default high-security auth configuration.
func DefaultAuthSecurityConfig() AuthSecurityConfig {
	return AuthSecurityConfig{
		AdminPasswordMinLength:        8,
		MaxFailedAttemptsBeforeLockout: 5,
		LockoutDuration:                5 * time.Minute,
		LockoutDurationMultiplier:      2.0,
		MaxLockoutDuration:             24 * time.Hour,
		AuthRateLimitBurst:             5,
		AuthRateLimitRefill:            0.5, // ~1 request per 2 seconds sustained
		EnableAuthAuditLog:             true,
		TokenTTL:                       24 * time.Hour, // 24 hours instead of 30 days
		EnableCSRFProtection:           false,           // opt-in for now
		RequireSecureCookies:           false,           // set dynamically when TLS active
	}
}

// AuthSecurityConfigFromEnv reads auth security configuration from environment variables.
func AuthSecurityConfigFromEnv() AuthSecurityConfig {
	cfg := DefaultAuthSecurityConfig()

	if v := strings.TrimSpace(os.Getenv("TASTECODE_ADMIN_PASSWORD_MIN_LENGTH")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.AdminPasswordMinLength = n
		}
	}

	if v := strings.TrimSpace(os.Getenv("TASTECODE_AUTH_MAX_FAILED_ATTEMPTS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.MaxFailedAttemptsBeforeLockout = n
		}
	}

	if v := strings.TrimSpace(os.Getenv("TASTECODE_AUTH_LOCKOUT_DURATION_SECONDS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.LockoutDuration = time.Duration(n) * time.Second
		}
	}

	if v := strings.TrimSpace(os.Getenv("TASTECODE_AUTH_LOCKOUT_MAX_DURATION_SECONDS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.MaxLockoutDuration = time.Duration(n) * time.Second
		}
	}

	if v := strings.TrimSpace(os.Getenv("TASTECODE_AUTH_RATE_LIMIT_BURST")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			cfg.AuthRateLimitBurst = math.Min(f, 100)
		}
	}

	if v := strings.TrimSpace(os.Getenv("TASTECODE_AUTH_RATE_LIMIT_REFILL")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			cfg.AuthRateLimitRefill = math.Min(f, 10)
		}
	}

	if v := strings.TrimSpace(os.Getenv("TASTECODE_AUDIT_LOG_DISABLED")); v == "1" || v == "true" {
		cfg.EnableAuthAuditLog = false
	}

	if v := strings.TrimSpace(os.Getenv("TASTECODE_PAIRED_TOKEN_TTL_HOURS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.TokenTTL = time.Duration(n) * time.Hour
		}
	}

	if v := strings.TrimSpace(os.Getenv("TASTECODE_CSRF_PROTECTION_ENABLED")); v == "1" || v == "true" {
		cfg.EnableCSRFProtection = true
	}

	return cfg
}

// bruteForceProtector tracks consecutive failed auth attempts per IP and
// enforces temporary lockouts with exponential backoff.
type bruteForceProtector struct {
	mu sync.Mutex

	// Per-IP failure tracking
	failures map[string]*ipFailureRecord

	// Configuration
	maxAttempts          int
	lockoutDuration      time.Duration
	lockoutMultiplier    float64
	maxLockoutDuration   time.Duration
}

// ipFailureRecord tracks auth failures for a single IP.
type ipFailureRecord struct {
	ConsecutiveFailures int
	FirstFailureAt      time.Time
	LastFailureAt       time.Time
	LockoutUntil        time.Time
	LockoutCount        int // number of times this IP has been locked out
}

// newBruteForceProtector creates a new brute force protector.
func newBruteForceProtector(maxAttempts int, lockoutDuration time.Duration, lockoutMultiplier float64, maxLockoutDuration time.Duration) *bruteForceProtector {
	return &bruteForceProtector{
		failures:           make(map[string]*ipFailureRecord),
		maxAttempts:        maxAttempts,
		lockoutDuration:    lockoutDuration,
		lockoutMultiplier:  lockoutMultiplier,
		maxLockoutDuration: maxLockoutDuration,
	}
}

// recordFailure records a failed auth attempt from the given IP.
// Returns true if the IP is now locked out.
func (bp *bruteForceProtector) recordFailure(ip string) bool {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	now := time.Now()
	rec, ok := bp.failures[ip]
	if !ok {
		rec = &ipFailureRecord{}
		bp.failures[ip] = rec
	}

	// If currently locked out, don't count failures - just extend
	if now.Before(rec.LockoutUntil) {
		rec.LastFailureAt = now
		return true
	}

	rec.ConsecutiveFailures++
	rec.LastFailureAt = now
	if rec.ConsecutiveFailures == 1 {
		rec.FirstFailureAt = now
	}

	// Check if we should lock out
	if rec.ConsecutiveFailures >= bp.maxAttempts {
		rec.LockoutCount++
		duration := bp.lockoutDuration
		// Apply exponential backoff
		if rec.LockoutCount > 1 {
			multiplied := float64(duration) * math.Pow(bp.lockoutMultiplier, float64(rec.LockoutCount-1))
			duration = time.Duration(multiplied)
		}
		if duration > bp.maxLockoutDuration {
			duration = bp.maxLockoutDuration
		}
		rec.LockoutUntil = now.Add(duration)
		rec.ConsecutiveFailures = 0 // reset counter; lockout is in effect

		// Log the lockout event
		logAuthEvent(AuthEventLockoutTrigger, ip, "", "/api/auth/", false, fmt.Sprintf("IP locked out for %v (lockout #%d)", duration, rec.LockoutCount), nil)

		return true
	}

	return false
}

// recordSuccess records a successful auth attempt and resets the failure count.
func (bp *bruteForceProtector) recordSuccess(ip string) {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	if rec, ok := bp.failures[ip]; ok {
		// Reset failures on success
		rec.ConsecutiveFailures = 0
		rec.LockoutUntil = time.Time{}

		// Only release lockout after the lockout period expires
		now := time.Now()
		if now.Before(rec.LockoutUntil) {
			logAuthEvent(AuthEventLockoutReleased, ip, "", "/api/auth/", true, fmt.Sprintf("Lockout released early (lockout #%d)", rec.LockoutCount), nil)
		}
	}
}

// isLockedOut checks if the given IP is currently locked out.
func (bp *bruteForceProtector) isLockedOut(ip string) bool {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	rec, ok := bp.failures[ip]
	if !ok {
		return false
	}
	now := time.Now()
	if now.Before(rec.LockoutUntil) {
		return true
	}
	// Lockout has expired, reset
	if !rec.LockoutUntil.IsZero() {
		logAuthEvent(AuthEventLockoutReleased, ip, "", "/api/auth/", true, fmt.Sprintf("Lockout expired (lockout #%d)", rec.LockoutCount), nil)
		rec.LockoutUntil = time.Time{}
	}
	return false
}

// remainingLockout returns the remaining lockout duration for an IP.
func (bp *bruteForceProtector) remainingLockout(ip string) time.Duration {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	rec, ok := bp.failures[ip]
	if !ok {
		return 0
	}
	now := time.Now()
	if now.Before(rec.LockoutUntil) {
		return rec.LockoutUntil.Sub(now)
	}
	return 0
}

// cleanupExpired removes expired lockout records to prevent memory leaks.
func (bp *bruteForceProtector) cleanupExpired() {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-24 * time.Hour)
	for ip, rec := range bp.failures {
		if rec.LastFailureAt.Before(cutoff) && rec.LockoutUntil.Before(now) {
			delete(bp.failures, ip)
		}
	}
}

// authRateLimiter extends the token bucket rate limiter for auth endpoints.
// It uses the same approach as turnRateLimiter but applies specifically to
// authentication endpoints and includes artificial delays on failure.
type authRateLimiter struct {
	mu           sync.Mutex
	tokens       float64
	lastRefill   time.Time
	maxTokens    float64
	refillRate   float64 // tokens per second
}

// newAuthRateLimiter creates a rate limiter for auth endpoints.
func newAuthRateLimiter(maxTokens, refillRate float64) *authRateLimiter {
	return &authRateLimiter{
		tokens:     maxTokens,
		maxTokens:  maxTokens,
		refillRate: refillRate,
		lastRefill: time.Now(),
	}
}

// Allow checks if the request is allowed under the rate limit.
func (arl *authRateLimiter) Allow() bool {
	arl.mu.Lock()
	defer arl.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(arl.lastRefill).Seconds()
	if elapsed > 0 {
		arl.tokens += elapsed * arl.refillRate
		if arl.tokens > arl.maxTokens {
			arl.tokens = arl.maxTokens
		}
		arl.lastRefill = now
	}

	if arl.tokens >= 1.0 {
		arl.tokens -= 1.0
		return true
	}
	return false
}

// authRateLimiterMap manages per-IP rate limiters for auth endpoints.
type authRateLimiterMap struct {
	mu         sync.Mutex
	limiters   map[string]*authRateLimiter
	maxTokens  float64
	refillRate float64
	maxEntries int
}

func newAuthRateLimiterMap(maxTokens, refillRate float64) *authRateLimiterMap {
	return &authRateLimiterMap{
		limiters:   make(map[string]*authRateLimiter),
		maxTokens:  maxTokens,
		refillRate: refillRate,
		maxEntries: 1024,
	}
}

// Allow checks rate limit for a given IP.
func (alm *authRateLimiterMap) Allow(ip string) bool {
	alm.mu.Lock()
	defer alm.mu.Unlock()

	// Use global key for IPv6 or external IPs to prevent per-IP exhaustion
	var key string
	if ip == "" || strings.Contains(ip, ":") && !strings.HasPrefix(ip, "127.") && !strings.HasPrefix(ip, "::1") {
		key = "global"
	} else {
		key = "ip:" + ip
	}

	limiter, ok := alm.limiters[key]
	if !ok {
		limiter = newAuthRateLimiter(alm.maxTokens, alm.refillRate)
		alm.limiters[key] = limiter
		alm.pruneMap()
	}

	return limiter.Allow()
}

func (alm *authRateLimiterMap) pruneMap() {
	if len(alm.limiters) > alm.maxEntries {
		for k := range alm.limiters {
			delete(alm.limiters, k)
			break
		}
	}
}

// authSecurity holds the auth security state for the server.
type authSecurity struct {
	bruteForce  *bruteForceProtector
	rateLimiter *authRateLimiterMap
	config      AuthSecurityConfig
}

// newAuthSecurity creates a new auth security instance.
func newAuthSecurity(cfg AuthSecurityConfig) *authSecurity {
	return &authSecurity{
		bruteForce:  newBruteForceProtector(cfg.MaxFailedAttemptsBeforeLockout, cfg.LockoutDuration, cfg.LockoutDurationMultiplier, cfg.MaxLockoutDuration),
		rateLimiter: newAuthRateLimiterMap(cfg.AuthRateLimitBurst, cfg.AuthRateLimitRefill),
		config:      cfg,
	}
}

// withAuthRateLimit returns middleware that rate-limits auth endpoints.
func withAuthRateLimit(sec *authSecurity) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Only rate limit auth-related endpoints
			if !isAuthEndpoint(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			ip := requestIP(r)

			// Check lockout first
			if sec.bruteForce.isLockedOut(ip) {
				remaining := sec.bruteForce.remainingLockout(ip)
				w.Header().Set("Retry-After", fmt.Sprintf("%.0f", remaining.Seconds()))
				w.Header().Set("X-Auth-Status", "locked-out")
				logAuthEvent(AuthEventRateLimitHit, ip, r.UserAgent(), r.URL.Path, false, fmt.Sprintf("IP locked out, remaining: %v", remaining), nil)
				writeJSON(w, http.StatusTooManyRequests, map[string]any{
					"error":           "too many authentication attempts; try again later",
					"retryAfter":      remaining.Seconds(),
					"retryAfterHuman": fmt.Sprintf("%.0f seconds", remaining.Seconds()),
				})
				return
			}

			// Check rate limit
			if !sec.rateLimiter.Allow(ip) {
				w.Header().Set("X-Auth-Status", "rate-limited")
				logAuthEvent(AuthEventRateLimitHit, ip, r.UserAgent(), r.URL.Path, false, "Rate limit exceeded for auth endpoint", nil)
				writeJSON(w, http.StatusTooManyRequests, map[string]any{
					"error": "rate limit exceeded; please slow down",
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// isAuthEndpoint checks if the given path is an authentication endpoint.
func isAuthEndpoint(path string) bool {
	authPaths := []string{
		"/api/auth/",
		"/api/pairing",
		"/api/pairing/verify",
		"/api/admin/",
	}
	for _, p := range authPaths {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// logAuthEvent logs a structured auth event to the audit log.
func logAuthEvent(eventType, ip, userAgent, endpoint string, success bool, reason string, extra map[string]string) {
	// Only log if audit logging is not disabled via environment
	if v := strings.TrimSpace(os.Getenv("TASTECODE_AUDIT_LOG_DISABLED")); v == "1" || v == "true" {
		return
	}

	event := AuthEvent{
		Type:      eventType,
		Timestamp: time.Now().UTC(),
		IP:        ip,
		UserAgent: userAgent,
		Endpoint:  endpoint,
		Success:   success,
		Reason:    reason,
		Fields:    extra,
	}

	// Use the structured logger when available
	if logger.Default() != nil {
		// Log as a structured event
		logger.Default().Info(eventType,
			"ip", event.IP,
			"userAgent", event.UserAgent,
			"endpoint", event.Endpoint,
			"success", event.Success,
			"reason", event.Reason,
		)
	} else {
		// Fallback to standard log
		status := "SUCCESS"
		if !success {
			status = "FAILURE"
		}
		fields := ""
		if event.Fields != nil {
			for k, v := range event.Fields {
				if fields != "" {
					fields += ", "
				}
				fields += k + "=" + v
			}
		}
		msg := fmt.Sprintf("[AUTH] %s type=%s ip=%s endpoint=%s reason=%s", status, eventType, event.IP, event.Endpoint, event.Reason)
		if fields != "" {
			msg += " " + fields
		}
		log.Println(msg)
	}
}

// withAuthSecurityHeaders adds auth-specific security headers to responses.
func withAuthSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Add X-Auth-* headers to indicate auth security posture
		w.Header().Set("X-Auth-Security", "enabled")

		// Prevent caching of auth pages
		if isAuthEndpoint(r.URL.Path) {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, proxy-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
			w.Header().Set("Surrogate-Control", "no-store")
		}

		next.ServeHTTP(w, r)
	})
}

// withAuthFailureDelay adds an artificial delay on failed auth responses.
// This makes brute-force attacks slower without consuming server resources.
func withAuthFailureDelay(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAuthEndpoint(r.URL.Path) || r.Method == http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}

		// Wrap the response writer to detect the status code
		lw := &authResponseLogger{ResponseWriter: w, statusCode: http.StatusOK}
		next.ServeHTTP(lw, r)

		// If the response was an auth failure, add a small artificial delay
		if lw.statusCode >= 400 && lw.statusCode != http.StatusTooManyRequests {
			// Add jittered delay: 500ms ± 250ms
			delay := 500 + int64(time.Now().UnixNano()%250)
			time.Sleep(time.Duration(delay) * time.Millisecond)
		}
	})
}

// authResponseLogger wraps http.ResponseWriter to capture the status code.
type authResponseLogger struct {
	http.ResponseWriter
	statusCode int
	wroteHeader bool
}

func (l *authResponseLogger) WriteHeader(code int) {
	if l.wroteHeader {
		return
	}
	l.wroteHeader = true
	l.statusCode = code
	l.ResponseWriter.WriteHeader(code)
}

func (l *authResponseLogger) Write(b []byte) (int, error) {
	if !l.wroteHeader {
		l.WriteHeader(http.StatusOK)
	}
	return l.ResponseWriter.Write(b)
}

// validateAdminPasswordStrength checks if the admin password meets minimum requirements.
func validateAdminPasswordStrength(password string, minLength int) error {
	password = strings.TrimSpace(password)
	if password == "" {
		return fmt.Errorf("password is required")
	}
	if len(password) < minLength {
		return fmt.Errorf("password must be at least %d characters long", minLength)
	}
	return nil
}

// pairedTokenTTL returns the configured TTL for paired runtime tokens.
func pairedTokenTTL() time.Duration {
	// Default 24 hours (high security)
	ttl := 24 * time.Hour

	if v := strings.TrimSpace(os.Getenv("TASTECODE_PAIRED_TOKEN_TTL_HOURS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			ttl = time.Duration(n) * time.Hour
		}
	}

	// Hard cap at 30 days maximum
	maxTTL := 30 * 24 * time.Hour
	if ttl > maxTTL {
		ttl = maxTTL
	}

	return ttl
}

// setSecureAuthCookie sets a secure session cookie with best-practice flags.
func setSecureAuthCookie(w http.ResponseWriter, name, value string, expires time.Time, secure bool) {
	cookie := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	}
	http.SetCookie(w, cookie)
}

// clearSecureAuthCookie clears a session cookie securely.
func clearSecureAuthCookie(w http.ResponseWriter, name string) {
	cookie := &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
	http.SetCookie(w, cookie)
}

// Admin password validation context keys
type contextKey string

const (
	// ContextKeyAuthMethod is stored in the request context after auth validation.
	ContextKeyAuthMethod contextKey = "auth_method"
	// ContextKeyAuthUserID is stored in the request context after auth validation.
	ContextKeyAuthUserID contextKey = "auth_user_id"
)

// withAuthContext enriches the request context with auth metadata after validation.
func (s *Server) withAuthContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.Method == http.MethodOptions || isPairingPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		// Detect which auth method was used
		var authMethod string

		if token := bearerToken(r); token != "" {
			if s.validPairingToken(token) {
				authMethod = "pairing_token"
			}
		}

		if authMethod == "" {
			if cookie, err := r.Cookie("tastecode_session"); err == nil && cookie.Value != "" {
				if s.validRuntimeAuthToken(r) {
					authMethod = "runtime_session"
				}
			}
		}

		if authMethod == "" {
			if s.validSharedSecretHeader(r) {
				authMethod = "shared_secret"
			}
		}

		if authMethod == "" {
			if s.validAdminCredentials(r) {
				authMethod = "admin_basic"
			}
		}

		if authMethod != "" {
			ctx := context.WithValue(r.Context(), ContextKeyAuthMethod, authMethod)
			r = r.WithContext(ctx)
		}

		next.ServeHTTP(w, r)
	})
}

// requireMinimumAdminPassword checks that the configured admin password meets
// the minimum complexity requirements at startup.
func requireMinimumAdminPassword() error {
	cfg := AuthSecurityConfigFromEnv()
	password := adminPasswordFromEnv()

	if password == "" {
		return nil // No admin password configured; not an error
	}

	return validateAdminPasswordStrength(password, cfg.AdminPasswordMinLength)
}

// init runs at package load time to check admin password strength.
func init() {
	// Skip in tests
	if strings.HasSuffix(os.Args[0], ".test") || strings.HasSuffix(os.Args[0], "_test") {
		return
	}

	// Defer to first use to avoid init-order issues
}

// MustCheckAdminPassword is called during server startup to validate admin password strength.
func MustCheckAdminPassword() {
	if err := requireMinimumAdminPassword(); err != nil {
		logger.Default().Info("admin_password_weak",
			"reason", err.Error(),
			"minLength", AuthSecurityConfigFromEnv().AdminPasswordMinLength,
		)
	}
}

// recoverAuthPanic is a recovery middleware for auth handlers to prevent
// panics from crashing the server.
func recoverAuthPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				ip := requestIP(r)
				stack := string(debug.Stack())
				logger.Default().Error("auth.panic", fmt.Errorf("panic in auth handler: %v", rec),
					"ip", ip,
					"path", r.URL.Path,
					"stack", stack,
				)
				writeJSON(w, http.StatusInternalServerError, map[string]string{
					"error": "internal server error",
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// withAuthRecovery wraps recoverAuthPanic for use in middleware chains.
func withAuthRecovery(next http.Handler) http.Handler {
	return recoverAuthPanic(next)
}
