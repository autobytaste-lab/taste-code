// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
)

// corsAllowedOrigins returns the set of allowed CORS origins.
// Returns ["*"] for local/dev; otherwise uses the configured public base URL
// plus common tunnel hostnames. Falls back to env var TASTECODE_CORS_ORIGINS (comma-separated).
func corsAllowedOrigins() []string {
	if v := strings.TrimSpace(os.Getenv("TASTECODE_CORS_ORIGINS")); v != "" {
		var origins []string
		for _, o := range strings.Split(v, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				origins = append(origins, o)
			}
		}
		if len(origins) > 0 {
			return origins
		}
	}
	publicURL := strings.TrimSpace(os.Getenv("TASTECODE_PUBLIC_BASE_URL"))
	if publicURL == "" || isLoopbackURL(publicURL) {
		return []string{"*"}
	}
	// Parse the public URL to extract the origin
	parsed, err := url.Parse(publicURL)
	if err != nil {
		return []string{publicURL}
	}
	origin := parsed.Scheme + "://" + strings.TrimSuffix(parsed.Host, "/")
	return []string{origin}
}

// withRuntimeAPICORS implements the with runtime apicors operation.
func withRuntimeAPICORS(next http.Handler) http.Handler {
	allowedOrigins := corsAllowedOrigins()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			// Always set X-Content-Type-Options as a defense-in-depth measure
			w.Header().Set("X-Content-Type-Options", "nosniff")

			// Use the request Origin if it's in our allowed list, otherwise check local/dev
			requestOrigin := r.Header.Get("Origin")
			var allowOrigin string
			if requestOrigin != "" {
				for _, o := range allowedOrigins {
					if strings.EqualFold(o, "*") || strings.EqualFold(o, requestOrigin) {
						allowOrigin = requestOrigin
						break
					}
				}
			}
			if allowOrigin == "" {
				// No matching origin — use wildcard only for local/dev URLs
				if len(allowedOrigins) > 0 && strings.EqualFold(allowedOrigins[0], "*") {
					publicURL := strings.TrimSpace(os.Getenv("TASTECODE_PUBLIC_BASE_URL"))
					if publicURL == "" || isLoopbackURL(publicURL) {
						allowOrigin = "*"
					}
				}
				// Check if request origin is a known safe pattern (loopback or same-host)
				if allowOrigin == "" && requestOrigin != "" {
					if isLoopbackOrigin(requestOrigin) || isSameHostOrigin(requestOrigin, r) {
						allowOrigin = requestOrigin
					}
				}
				// Final fallback for same-origin requests (no Origin header)
				if allowOrigin == "" && requestOrigin == "" {
					allowOrigin = "*"
				}
				// For remaining unmatched origins, deny by omitting the header
				if allowOrigin == "" {
					// Deny by not echoing back the origin
					allowOrigin = "null"
				}
			}
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
			allowHeaders := strings.TrimSpace(r.Header.Get("Access-Control-Request-Headers"))
			if allowHeaders == "" {
				allowHeaders = "Content-Type, Authorization, X-TasteCode-Confirm"
			}
			w.Header().Set("Access-Control-Allow-Headers", allowHeaders)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Max-Age", "600")
			if strings.EqualFold(strings.TrimSpace(r.Header.Get("Access-Control-Request-Private-Network")), "true") {
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
			}
			w.Header().Set("Vary", "Origin, Access-Control-Request-Method, Access-Control-Request-Headers")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Server.withPairingAuth implements the with pairing auth operation for the Server receiver.
func (s *Server) withPairingAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.Method == http.MethodOptions || isPairingPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if !s.requiresPairingAuth(r) {
			next.ServeHTTP(w, r)
			return
		}
		// Accept shared secret header as an alternative to token-based auth.
		if s.validSharedSecretHeader(r) {
			next.ServeHTTP(w, r)
			return
		}
		// Accept Cloudflare Access service token headers for service-to-service auth
		// through Cloudflare Access-protected domains (e.g. code.autobytaste.uk).
		if s.validCFAccessServiceToken(r) {
			next.ServeHTTP(w, r)
			return
		}
		// Accept Flutter client signature as an auth method.
		// When enforcement is enabled, this is handled by withClientSignature
		// middleware (outermost). When not enforced, this allows the Flutter
		// client signature to serve as an alternative auth method alongside
		// pairing tokens, runtime auth, and admin credentials.
		if s.validClientSignatureAuth(r) {
			next.ServeHTTP(w, r)
			return
		}
		if !s.validPairingToken(bearerToken(r)) && !s.validRuntimeAuthToken(r) && !s.validAdminCredentials(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "runtime pairing token or signed-in session required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isPairingPath implements the is pairing path operation.
func isPairingPath(path string) bool {
	return path == "/api/pairing" || path == "/api/pairing/verify" || path == "/api/health" || path == "/api/gateway/status" || path == "/api/openclaw/manifest" || strings.HasPrefix(path, "/api/auth/") || strings.HasPrefix(path, "/api/license/") || strings.HasPrefix(path, "/api/transcriber/") || strings.HasPrefix(path, "/api/trellis/")
}

// Server.requiresPairingAuth implements the requires pairing auth operation for the Server receiver.
func (s *Server) requiresPairingAuth(r *http.Request) bool {
	if s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required {
		return true
	}
	if s.cfg.RequirePairingAuth {
		return true
	}
	if envBool("TASTECODE_REQUIRE_PAIRING_AUTH") {
		return true
	}
	publicURL := strings.TrimSpace(firstNonEmpty(s.cfg.PublicBaseURL, os.Getenv("TASTECODE_PUBLIC_BASE_URL"), os.Getenv("TASTECODE_CLOUDFLARE_URL")))
	if publicURL != "" && !isLoopbackURL(publicURL) && sameRequestHost(r, publicURL) {
		return true
	}
	return isCloudflareForwardedRequest(r)
}

// bearerToken implements the bearer token operation.
func bearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) < len("Bearer ") || !strings.EqualFold(auth[:len("Bearer ")], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(auth[len("Bearer "):])
}

// Server.validPairingToken implements the valid pairing token operation for the Server receiver.
func (s *Server) validPairingToken(token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	s.pairingMu.Lock()
	defer s.pairingMu.Unlock()
	now := time.Now()
	dirty := false
	for existing, expires := range s.pairedTokens {
		if now.After(expires) {
			delete(s.pairedTokens, existing)
			dirty = true
			continue
		}
		if existing == token {
			if dirty {
				s.savePairedTokensLocked(now)
			}
			return true
		}
	}
	if dirty {
		s.savePairedTokensLocked(now)
	}
	return token == s.pairingToken && now.Before(s.pairingExpires)
}

// Server.handleAuthProviders implements the handle auth providers operation for the Server receiver.
func (s *Server) handleAuthProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	providers := []map[string]any{
		{"id": gatewaypkg.AuthProviderTailscale, "label": "Tailscale", "type": "header", "loginUrl": "/api/auth/tailscale/login", "enabled": s.cfg.GatewayAuth != nil},
		{"id": gatewaypkg.AuthProviderGoogle, "label": "Google", "type": "oidc", "loginUrl": "/api/auth/google/exchange", "enabled": s.googleAuthEnabled()},
		// The desktop Flutter client (tastecode_ui) selects Google sign-in mode when it sees
		// a provider with id "google-sign-in" and enabled=true. Emit it alongside the canonical
		// "google" entry so both the client auto-detection and provider listings agree.
		{"id": "google-sign-in", "label": "Google", "type": "oidc", "loginUrl": "/api/auth/google/exchange", "enabled": s.googleAuthEnabled()},
		{"id": gatewaypkg.AuthProviderApple, "label": "Apple", "type": "oidc", "enabled": false},
		{"id": gatewaypkg.AuthProviderMicrosoft, "label": "Microsoft", "type": "oidc", "enabled": false},
		{"id": gatewaypkg.AuthProviderGitHub, "label": "GitHub", "type": "oauth", "enabled": false},
	}
	clerk := s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Providers.Clerk
	if clerk.Enabled {
		providers = append(providers, map[string]any{
			"id":              gatewaypkg.AuthProviderClerk,
			"label":           "Clerk",
			"type":            "managed_auth",
			"loginUrl":        "/api/auth/clerk/exchange",
			"enabled":         s.cfg.GatewayAuth != nil,
			"required":        s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required,
			"nativeProviders": []string{"google", "apple", "microsoft", "github"},
		})
	}
	if os.Getenv("TASTECODE_DEV_AUTH") == "1" {
		providers = append(providers, map[string]any{"id": gatewaypkg.AuthProviderDev, "label": "Development", "type": "local", "loginUrl": "/api/auth/dev/login", "enabled": s.cfg.GatewayAuth != nil})
	}
	if adminPasswordFromEnv() != "" {
		admUser := adminUserFromEnv()
		label := "Admin"
		if admUser != "" {
			label = admUser
		}
		providers = append(providers, map[string]any{
			"id":       "admin-password",
			"label":    label,
			"type":     "password",
			"loginUrl": "/api/auth/admin/login",
			"enabled":  true,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

// Server.handleAuthMe implements the handle auth me operation for the Server receiver.
func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	session, ok, err := s.validateRuntimeAuthRequest(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session validation failed"})
		return
	}
	if !ok {
		// When GatewayAuth is not configured (e.g. admin-password setups),
		// accept valid pairing tokens as authenticated so the client can
		// verify its stored token without re-entering credentials.
		if pairingToken := bearerToken(r); pairingToken != "" && s.validPairingToken(pairingToken) {
			writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	var user any
	var identity any
	if s.cfg.GatewayRepository != nil {
		if u, userOK, err := s.cfg.GatewayRepository.GetRuntimeUser(r.Context(), session.UserID); err == nil && userOK {
			user = u
		}
		if i, identityOK, err := s.cfg.GatewayRepository.GetRuntimeIdentity(r.Context(), session.IdentityID); err == nil && identityOK {
			identity = i
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "session": session, "user": user, "identity": identity})
}

// Server.handleAuthLogout implements the handle auth logout operation for the Server receiver.
func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if token := runtimeAuthToken(r); token != "" && s.cfg.GatewayAuth != nil {
		if err := s.cfg.GatewayAuth.RevokeRuntimeAuthSession(r.Context(), token); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session could not be revoked"})
			return
		}
	}
	clearRuntimeSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Server.handleClerkExchange implements the handle clerk exchange operation for the Server receiver.
func (s *Server) handleClerkExchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.GatewayAuth == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "runtime auth is not configured"})
		return
	}
	clerkCfg := s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Providers.Clerk
	if !clerkCfg.Enabled {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "clerk auth is disabled"})
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if strings.TrimSpace(req.Token) == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "clerk token is required"})
		return
	}
	verifier := gatewaypkg.NewClerkVerifier(gatewaypkg.ClerkVerifierConfig{
		Issuer:           clerkCfg.Issuer,
		JWKSURL:          clerkCfg.JWKSURL,
		Audience:         clerkCfg.Audience,
		ClientIDs:        clerkCfg.ClientIDs,
		KeyCacheTTL:      time.Duration(clerkCfg.KeyCacheTTLSeconds) * time.Second,
		AllowedClockSkew: time.Duration(clerkCfg.AllowedClockSkewSeconds) * time.Second,
	}, nil, time.Now)
	claims, err := verifier.Verify(r.Context(), req.Token)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "clerk token is invalid"})
		return
	}
	s.issueRuntimeLogin(w, r, gatewaypkg.ExternalIdentityInput{
		Provider:        gatewaypkg.AuthProviderClerk,
		ProviderSubject: claims.Subject,
		Email:           claims.Email,
		EmailVerified:   claims.EmailVerified,
		DisplayName:     claims.DisplayName,
		AvatarURL:       claims.AvatarURL,
		Groups:          claims.Groups,
	})
}

// Server.handleTailscaleLogin implements the handle tailscale login operation for the Server receiver.
func (s *Server) handleTailscaleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	input := webTailscaleIdentityFromRequest(r)
	if input.ProviderSubject == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Tailscale identity headers were not present"})
		return
	}
	s.issueRuntimeLogin(w, r, input)
}

// handleAdminLogin implements admin password login with rate limiting,
// lockout protection, and audit logging.
func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}

	ip := requestIP(r)
	userAgent := r.UserAgent()

	// Check lockout before processing
	cfg := AuthSecurityConfigFromEnv()
	if s.authSecurity != nil && s.authSecurity.bruteForce != nil {
		if remaining := s.authSecurity.bruteForce.remainingLockout(ip); remaining > 0 {
			logger.Default().Info(AuthEventLockoutTrigger,
				"ip", ip,
				"endpoint", "/api/auth/admin/login",
				"remaining", remaining.String(),
			)
			w.Header().Set("Retry-After", fmt.Sprintf("%.0f", remaining.Seconds()))
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error":           "account temporarily locked due to too many failed attempts",
				"retryAfter":      fmt.Sprintf("%.0f", remaining.Seconds()),
				"retryAfterHuman": remaining.Round(time.Second).String(),
			})
			return
		}
	}

	adminPass := adminPasswordFromEnv()
	if adminPass == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	// Artificial delay on failed auth to slow down brute-force
	start := time.Now()
	passwordValid := strings.TrimSpace(req.Password) == adminPass
	userValid := true

	admUser := strings.TrimSpace(adminUserFromEnv())
	if admUser != "" && strings.TrimSpace(req.Username) != admUser {
		userValid = false
	}

	if !passwordValid || !userValid {
		// Record failure
		if s.authSecurity != nil && s.authSecurity.bruteForce != nil {
			s.authSecurity.bruteForce.recordFailure(ip)
		}

		// Artificial delay (100-300ms jitter) to slow brute-force attempts
		elapsed := time.Since(start)
		minDelay := 200 * time.Millisecond
		if elapsed < minDelay {
			time.Sleep(minDelay - elapsed)
		}

		// Audit log the failure
		logger.Default().Info(AuthEventAdminFail,
			"ip", ip,
			"endpoint", "/api/auth/admin/login",
			"userAgent", userAgent,
			"username", req.Username,
			"reason", "invalid credentials",
		)

		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}

	// Success — record to clear failures
	if s.authSecurity != nil && s.authSecurity.bruteForce != nil {
		s.authSecurity.bruteForce.recordSuccess(ip)
	}

	// Generate an in-memory pairing token with configurable TTL.
	s.pairingMu.Lock()
	now := time.Now()
	token := randomURLToken(24)
	tokenTTL := cfg.TokenTTL
	if tokenTTL <= 0 {
		tokenTTL = pairedRuntimeTokenTTL
	}
	s.pairedTokens[token] = now.Add(tokenTTL)
	s.savePairedTokensLocked(now)
	s.pairingMu.Unlock()

	displayName := firstNonEmpty(admUser, strings.TrimSpace(req.Username), "Admin")

	// Audit log the success
	logger.Default().Info(AuthEventAdminLogin,
		"ip", ip,
		"endpoint", "/api/auth/admin/login",
		"userAgent", userAgent,
		"username", req.Username,
		"tokenTTL", tokenTTL.String(),
	)

	writeJSON(w, http.StatusOK, map[string]any{
		"token":       token,
		"expiresAt":   now.Add(tokenTTL).UTC().Format(time.RFC3339),
		"displayName": displayName,
	})
}

// validAdminCredentials checks if the request contains valid admin username/password via Basic Auth header.
func (s *Server) validAdminCredentials(r *http.Request) bool {
	adminPass := adminPasswordFromEnv()
	if adminPass == "" {
		return false
	}
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(authHeader, "Basic ") {
		return false
	}
	// Decode Basic auth: username:password
	encoded := strings.TrimPrefix(authHeader, "Basic ")
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 {
		return false
	}
	username := strings.TrimSpace(parts[0])
	password := strings.TrimSpace(parts[1])
	// Check password first (constant-time comparison for security)
	if !secureCompare(password, adminPass) {
		return false
	}
	// If username is set in env, verify it matches
	admUser := adminUserFromEnv()
	if admUser != "" && strings.TrimSpace(username) != admUser {
		return false
	}
	return true
}

// secureCompare performs a constant-time comparison of two strings.
func secureCompare(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	hash := byte(0)
	for i := 0; i < len(a); i++ {
		hash |= a[i] ^ b[i]
	}
	return hash == 0
}

// validSharedSecretHeader checks if the request contains a valid shared secret header.
func (s *Server) validSharedSecretHeader(r *http.Request) bool {
	secret := os.Getenv("TASTECODE_SHARED_SECRET")
	if secret == "" {
		return false
	}
	header := strings.TrimSpace(r.Header.Get("X-TasteCode-Secret"))
	return header != "" && secureCompare(header, secret)
}

// validCFAccessServiceToken checks if the request contains valid Cloudflare Access
// service token headers (CF-Access-Client-Id and CF-Access-Client-Secret).
// This is used for service-to-service auth through Cloudflare Access-protected
// domains (e.g. code.autobytaste.uk, backend.autobytaste.uk).
//
// When Cloudflare Access is configured on a domain with a service token,
// Cloudflare injects these headers into every request. The receiving server
// validates them against the known token values, providing authentication
// without needing user-level sessions.
//
// Environment variables:
//
//	TASTECODE_CF_ACCESS_CLIENT_ID     – the service token client ID (e.g. "xxx.access")
//	TASTECODE_CF_ACCESS_CLIENT_SECRET – the service token client secret
func (s *Server) validCFAccessServiceToken(r *http.Request) bool {
	expectedClientID := strings.TrimSpace(os.Getenv("TASTECODE_CF_ACCESS_CLIENT_ID"))
	expectedClientSecret := strings.TrimSpace(os.Getenv("TASTECODE_CF_ACCESS_CLIENT_SECRET"))
	if expectedClientID == "" || expectedClientSecret == "" {
		return false
	}
	clientID := strings.TrimSpace(r.Header.Get("CF-Access-Client-Id"))
	clientSecret := strings.TrimSpace(r.Header.Get("CF-Access-Client-Secret"))
	return clientID != "" && clientSecret != "" &&
		secureCompare(clientID, expectedClientID) &&
		secureCompare(clientSecret, expectedClientSecret)
}

// adminPasswordFromEnv returns TASTECODE_ADMIN_PASSWORD from the process
// environment, falling back to the nearest .env file when not set.
func adminPasswordFromEnv() string {
	if v := strings.TrimSpace(os.Getenv("TASTECODE_ADMIN_PASSWORD")); v != "" {
		return v
	}
	v, _ := api.DotEnvValue("TASTECODE_ADMIN_PASSWORD")
	return strings.TrimSpace(v)
}

// adminUserFromEnv returns TASTECODE_ADMIN_USER from the process
// environment, falling back to the nearest .env file when not set.
func adminUserFromEnv() string {
	if v := strings.TrimSpace(os.Getenv("TASTECODE_ADMIN_USER")); v != "" {
		return v
	}
	v, _ := api.DotEnvValue("TASTECODE_ADMIN_USER")
	return strings.TrimSpace(v)
}
func (s *Server) handleDevLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if os.Getenv("TASTECODE_DEV_AUTH") != "1" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	var req struct {
		Email       string `json:"email"`
		Name        string `json:"name"`
		Subject     string `json:"subject"`
		DisplayName string `json:"display_name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		email = "dev@localhost"
	}
	name := firstNonEmpty(req.DisplayName, req.Name, "TasteCode Developer")
	subject := firstNonEmpty(req.Subject, email)
	s.issueRuntimeLogin(w, r, gatewaypkg.ExternalIdentityInput{Provider: gatewaypkg.AuthProviderDev, ProviderSubject: subject, Email: email, EmailVerified: true, DisplayName: name})
}

// Server.issueRuntimeLogin implements the issue runtime login operation for the Server receiver.
func (s *Server) issueRuntimeLogin(w http.ResponseWriter, r *http.Request, input gatewaypkg.ExternalIdentityInput) {
	if s.cfg.GatewayAuth == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "runtime auth is not configured"})
		return
	}
	user, identity, err := s.cfg.GatewayAuth.UpsertExternalIdentity(r.Context(), input)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := s.cfg.GatewayAuth.CreateRuntimeAuthSession(r.Context(), user, identity, r.UserAgent(), r.RemoteAddr, pairedRuntimeTokenTTL)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session could not be created"})
		return
	}
	setRuntimeSessionCookie(w, result.Token, result.Session.ExpiresAt)
	writeJSON(w, http.StatusOK, result)
}

// Server.validateRuntimeAuthRequest implements the validate runtime auth request operation for
// the Server receiver.
func (s *Server) validateRuntimeAuthRequest(r *http.Request) (gatewaypkg.RuntimeAuthSession, bool, error) {
	if s.cfg.GatewayAuth == nil {
		return gatewaypkg.RuntimeAuthSession{}, false, nil
	}
	token := runtimeAuthToken(r)
	if token == "" {
		return gatewaypkg.RuntimeAuthSession{}, false, nil
	}
	return s.cfg.GatewayAuth.ValidateRuntimeAuthSession(r.Context(), token)
}

// Server.validRuntimeAuthToken implements the valid runtime auth token operation for the
// Server receiver.
func (s *Server) validRuntimeAuthToken(r *http.Request) bool {
	_, ok, err := s.validateRuntimeAuthRequest(r)
	return err == nil && ok
}

// runtimeAuthToken implements the runtime auth token operation.
func runtimeAuthToken(r *http.Request) string {
	if token := bearerToken(r); strings.HasPrefix(token, "tcsess_") {
		return token
	}
	if cookie, err := r.Cookie("tastecode_session"); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

// setRuntimeSessionCookie implements the set runtime session cookie operation.
func setRuntimeSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: "tastecode_session", Value: token, Path: "/", Expires: expires, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// clearRuntimeSessionCookie implements the clear runtime session cookie operation.
func clearRuntimeSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "tastecode_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// webTailscaleIdentityFromRequest implements the web tailscale identity from request operation.
func webTailscaleIdentityFromRequest(r *http.Request) gatewaypkg.ExternalIdentityInput {
	loginName := firstHeader(r, "Tailscale-User-Login", "X-Tailscale-User-Login", "Tailscale-Login", "X-Webauth-User")
	name := firstHeader(r, "Tailscale-User-Name", "X-Tailscale-User-Name", "Tailscale-Name", "X-Webauth-Name")
	email := firstHeader(r, "Tailscale-User-Email", "X-Tailscale-User-Email", "Tailscale-Email", "X-Webauth-Email")
	nodeID := firstHeader(r, "Tailscale-Node-ID", "X-Tailscale-Node-ID")
	device := firstHeader(r, "Tailscale-Device-Name", "X-Tailscale-Device-Name", "Tailscale-Hostname", "X-Tailscale-Hostname")
	if email == "" && strings.Contains(loginName, "@") {
		email = loginName
	}
	subject := firstNonEmpty(nodeID, loginName, email, device)
	return gatewaypkg.ExternalIdentityInput{Provider: gatewaypkg.AuthProviderTailscale, ProviderSubject: subject, Email: strings.ToLower(strings.TrimSpace(email)), EmailVerified: email != "", DisplayName: firstNonEmpty(name, loginName, email, device), TailnetUser: loginName, TailnetDevice: device, TailnetNodeID: nodeID}
}

// firstHeader implements the first header operation.
func firstHeader(r *http.Request, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(r.Header.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

// Server.handlePairing implements the handle pairing operation for the Server receiver.
func (s *Server) handlePairing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.currentPairingResponse(r, false))
}

// Server.handlePairingVerify implements the handle pairing verify operation for the Server receiver.
func (s *Server) handlePairingVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pairingVerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid pairing request"})
		return
	}
	s.pairingMu.Lock()
	defer s.pairingMu.Unlock()
	now := time.Now()
	if now.After(s.pairingExpires) {
		s.rotatePairingLocked(now)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "pairing code expired"})
		return
	}
	if strings.TrimSpace(req.Code) != s.pairingCode {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid pairing code"})
		return
	}
	s.pairedTokens[s.pairingToken] = now.Add(pairedRuntimeTokenTTL)
	s.savePairedTokensLocked(now)
	writeJSON(w, http.StatusOK, s.pairingResponseLocked(r, true))
}

// Server.currentPairingResponse implements the current pairing response operation for the
// Server receiver.
func (s *Server) currentPairingResponse(r *http.Request, includeToken bool) pairingResponse {
	s.pairingMu.Lock()
	defer s.pairingMu.Unlock()
	now := time.Now()
	if s.pairingCode == "" || now.After(s.pairingExpires) {
		s.rotatePairingLocked(now)
	}
	return s.pairingResponseLocked(r, includeToken)
}

// Server.pairingResponseLocked implements the pairing response locked operation for the Server
// receiver.
func (s *Server) pairingResponseLocked(r *http.Request, includeToken bool) pairingResponse {
	token := ""
	if includeToken {
		token = s.pairingToken
	}
	baseURL := requestBaseURL(r)
	publicURL := strings.TrimSpace(firstNonEmpty(s.cfg.PublicBaseURL, os.Getenv("TASTECODE_PUBLIC_BASE_URL"), os.Getenv("TASTECODE_CLOUDFLARE_URL")))
	if publicURL == "" && isCloudflareForwardedRequest(r) {
		publicURL = requestForwardedBaseURL(r)
	}
	publicURL = strings.TrimRight(publicURL, "/")
	lanURLs := prioritizedNetworkURLs(baseURL, localNetworkURLs(r))
	return pairingResponse{
		Code:      s.pairingCode,
		Token:     token,
		ExpiresAt: s.pairingExpires.UTC().Format(time.RFC3339),
		BaseURL:   baseURL,
		PublicURL: publicURL,
		LANURLs:   lanURLs,
		Message:   "Enter this code in the TasteCode mobile app to pair with this Mac runtime.",
	}
}

// Server.rotatePairingLocked implements the rotate pairing locked operation for the Server receiver.
func (s *Server) rotatePairingLocked(now time.Time) {
	s.pairingCode = randomDigits(6)
	s.pairingToken = randomURLToken(24)
	s.pairingExpires = now.Add(10 * time.Minute)
}

type pairedTokenRecord struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
}

type pairedTokenStore struct {
	Tokens []pairedTokenRecord `json:"tokens"`
}

// loadPairedTokens implements the load paired tokens operation.
func loadPairedTokens(configHome string, now time.Time) map[string]time.Time {
	tokens := make(map[string]time.Time)
	path := pairedTokensPath(configHome)
	if path == "" {
		return tokens
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return tokens
	}
	var store pairedTokenStore
	if err := json.Unmarshal(raw, &store); err != nil {
		return tokens
	}
	for _, record := range store.Tokens {
		token := strings.TrimSpace(record.Token)
		if token == "" {
			continue
		}
		expires, err := time.Parse(time.RFC3339, strings.TrimSpace(record.ExpiresAt))
		if err != nil || now.After(expires) {
			continue
		}
		tokens[token] = expires
	}
	return tokens
}

// Server.savePairedTokensLocked implements the save paired tokens locked operation.
func (s *Server) savePairedTokensLocked(now time.Time) {
	path := pairedTokensPath(s.cfg.ConfigHome)
	if path == "" {
		return
	}
	store := pairedTokenStore{Tokens: make([]pairedTokenRecord, 0, len(s.pairedTokens))}
	for token, expires := range s.pairedTokens {
		if strings.TrimSpace(token) == "" || now.After(expires) {
			continue
		}
		store.Tokens = append(store.Tokens, pairedTokenRecord{
			Token:     token,
			ExpiresAt: expires.UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(store.Tokens, func(i, j int) bool {
		return store.Tokens[i].ExpiresAt < store.Tokens[j].ExpiresAt
	})
	raw, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

// pairedTokensPath implements the paired tokens path operation.
func pairedTokensPath(configHome string) string {
	configHome = strings.TrimSpace(configHome)
	if configHome == "" {
		return ""
	}
	return filepath.Join(configHome, "paired-runtime-tokens.json")
}

// requestBaseURL implements the request base url operation.
func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwardedProto := firstForwardedValue(r.Header.Get("X-Forwarded-Proto")); forwardedProto == "https" || forwardedProto == "http" {
		scheme = forwardedProto
	}
	host := r.Host
	if host == "" {
		host = r.URL.Host
	}
	return scheme + "://" + host
}

// requestForwardedBaseURL implements the request forwarded base url operation.
func requestForwardedBaseURL(r *http.Request) string {
	scheme := firstForwardedValue(r.Header.Get("X-Forwarded-Proto"))
	if scheme == "" {
		scheme = "https"
	}
	host := firstForwardedValue(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = r.Host
	}
	if host == "" {
		host = r.URL.Host
	}
	return strings.TrimRight(scheme+"://"+host, "/")
}

// firstForwardedValue implements the first forwarded value operation.
func firstForwardedValue(value string) string {
	if idx := strings.Index(value, ","); idx >= 0 {
		value = value[:idx]
	}
	return strings.ToLower(strings.TrimSpace(value))
}

// sameRequestHost implements the same request host operation.
func sameRequestHost(r *http.Request, rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	requestHost, requestPort, requestExplicitPort := normalizedAuthority(firstNonEmpty(r.Host, r.URL.Host), requestScheme(r))
	targetHost, targetPort, targetExplicitPort := normalizedAuthority(parsed.Host, parsed.Scheme)
	if requestHost == "" || targetHost == "" || requestHost != targetHost {
		return false
	}
	if !requestExplicitPort && !targetExplicitPort {
		return true
	}
	return requestPort == targetPort
}

// requestScheme implements the request scheme operation.
func requestScheme(r *http.Request) string {
	if forwardedProto := firstForwardedValue(r.Header.Get("X-Forwarded-Proto")); forwardedProto == "https" || forwardedProto == "http" {
		return forwardedProto
	}
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

// normalizedAuthority implements the normalized authority operation.
func normalizedAuthority(host, scheme string) (string, string, bool) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "", "", false
	}
	port := ""
	explicitPort := false
	if strings.HasPrefix(host, "[") {
		if parsed, parsedPort, err := net.SplitHostPort(host); err == nil {
			host, port = strings.Trim(parsed, "[]"), parsedPort
			explicitPort = true
		} else {
			host = strings.Trim(host, "[]")
		}
	} else if parsed, parsedPort, err := net.SplitHostPort(host); err == nil {
		host, port = parsed, parsedPort
		explicitPort = true
	} else if idx := strings.LastIndex(host, ":"); idx > -1 && strings.Count(host, ":") == 1 {
		host, port = host[:idx], host[idx+1:]
		explicitPort = true
	}

	if port == "" {
		switch strings.ToLower(strings.TrimSpace(scheme)) {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	return strings.ToLower(strings.Trim(host, "[]")), port, explicitPort
}

// isLoopbackURL implements the is loopback url operation.
func isLoopbackURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host, _, _ := normalizedAuthority(parsed.Host, parsed.Scheme)
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// isLoopbackOrigin checks if the origin is a loopback origin (localhost, 127.0.0.1, ::1).
func isLoopbackOrigin(origin string) bool {
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return isLoopbackURL(origin) || parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "::1"
}

// isSameHostOrigin checks if the origin matches the request host.
func isSameHostOrigin(origin string, r *http.Request) bool {
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	originHost := strings.ToLower(strings.TrimSpace(parsed.Host))
	requestHost := strings.ToLower(strings.TrimSpace(r.Host))
	if originHost == requestHost {
		return true
	}
	// Also check against X-Forwarded-Host
	if fwdHost := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))); fwdHost == originHost {
		return true
	}
	return false
}

// isCloudflareForwardedRequest implements the is cloudflare forwarded request operation.
func isCloudflareForwardedRequest(r *http.Request) bool {
	return strings.TrimSpace(r.Header.Get("CF-Ray")) != "" ||
		strings.TrimSpace(r.Header.Get("CF-Connecting-IP")) != "" ||
		strings.TrimSpace(r.Header.Get("CF-Visitor")) != ""
}

// envBool implements the env bool operation.
func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// localNetworkURLs implements the local network ur ls operation.
func localNetworkURLs(r *http.Request) []string {
	_, port, err := net.SplitHostPort(r.Host)
	if err != nil || port == "" {
		port = "8765"
	}
	urls := make([]string, 0)
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip == nil || ip.To4() == nil {
				continue
			}
			urls = append(urls, "http://"+net.JoinHostPort(ip.String(), port))
		}
	}
	sort.Strings(urls)
	return urls
}

// requestIP extracts the client IP from an HTTP request, respecting proxy headers.
func requestIP(r *http.Request) string {
	// Check X-Forwarded-For first
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if idx := strings.Index(xff, ","); idx >= 0 {
			return strings.TrimSpace(xff[:idx])
		}
		return xff
	}
	// Check X-Real-IP
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	// Check CF-Connecting-IP (Cloudflare)
	if cfi := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfi != "" {
		return cfi
	}
	// Fall back to RemoteAddr (strip port)
	addr := r.RemoteAddr
	if idx := strings.LastIndex(addr, ":"); idx >= 0 {
		return addr[:idx]
	}
	return addr
}

// prioritizedNetworkURLs implements the prioritized network ur ls operation.
func prioritizedNetworkURLs(primary string, urls []string) []string {
	primary = strings.TrimSpace(primary)
	seen := make(map[string]bool, len(urls)+1)
	ordered := make([]string, 0, len(urls)+1)
	if primary != "" {
		seen[primary] = true
		ordered = append(ordered, primary)
	}
	for _, url := range urls {
		url = strings.TrimSpace(url)
		if url == "" || seen[url] {
			continue
		}
		seen[url] = true
		ordered = append(ordered, url)
	}
	return ordered
}
