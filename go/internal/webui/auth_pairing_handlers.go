package webui

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
)

// withRuntimeAPICORS implements the with runtime apicors operation.
func withRuntimeAPICORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-TasteCode-Confirm")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Vary", "Origin")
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
		if !s.validPairingToken(bearerToken(r)) && !s.validRuntimeAuthToken(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "runtime pairing token or signed-in session required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isPairingPath implements the is pairing path operation.
func isPairingPath(path string) bool {
	return path == "/api/pairing" || path == "/api/pairing/verify" || path == "/api/health" || path == "/api/gateway/status" || strings.HasPrefix(path, "/api/auth/")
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
	if publicURL != "" && sameRequestHost(r, publicURL) {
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
	for existing, expires := range s.pairedTokens {
		if now.After(expires) {
			delete(s.pairedTokens, existing)
			continue
		}
		if existing == token {
			return true
		}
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
		{"id": gatewaypkg.AuthProviderGoogle, "label": "Google", "type": "oidc", "enabled": false},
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

// Server.handleDevLogin implements the handle dev login operation for the Server receiver.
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
	host := strings.ToLower(stripPort(firstNonEmpty(r.Host, r.URL.Host)))
	target := strings.ToLower(stripPort(parsed.Host))
	return host != "" && target != "" && host == target
}

// stripPort implements the strip port operation.
func stripPort(host string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") {
		if parsed, _, err := net.SplitHostPort(host); err == nil {
			return strings.Trim(parsed, "[]")
		}
		return strings.Trim(host, "[]")
	}
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		return parsed
	}
	if idx := strings.LastIndex(host, ":"); idx > -1 && strings.Count(host, ":") == 1 {
		return host[:idx]
	}
	return host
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
