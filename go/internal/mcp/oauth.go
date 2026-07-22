// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

const defaultMcpOAuthCallbackPort = uint16(8765)

type McpOAuthRequest struct {
	Server      string `json:"server"`
	Action      string `json:"action,omitempty"`
	Code        string `json:"code,omitempty"`
	State       string `json:"state,omitempty"`
	RedirectURI string `json:"redirect_uri,omitempty"`
}

type mcpOAuthMetadata struct {
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint,omitempty"`
	ScopesSupported       []string `json:"scopes_supported,omitempty"`
}

type mcpOAuthProtectedResourceMetadata struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
	ScopesSupported      []string `json:"scopes_supported,omitempty"`
}

type mcpOAuthClientRegistration struct {
	ClientID string `json:"client_id"`
}

type mcpOAuthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	ExpiresIn    int64  `json:"expires_in,omitempty"`
	Scope        string `json:"scope,omitempty"`
}

type mcpOAuthStoredToken struct {
	Server       string   `json:"server"`
	ServerURL    string   `json:"server_url"`
	ClientID     string   `json:"client_id"`
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token,omitempty"`
	ExpiresAt    int64    `json:"expires_at,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
	UpdatedAt    string   `json:"updated_at"`
}

type mcpOAuthPendingAuth struct {
	Server        string   `json:"server"`
	ServerURL     string   `json:"server_url"`
	ClientID      string   `json:"client_id"`
	RedirectURI   string   `json:"redirect_uri"`
	State         string   `json:"state"`
	CodeVerifier  string   `json:"code_verifier"`
	TokenEndpoint string   `json:"token_endpoint"`
	Scopes        []string `json:"scopes,omitempty"`
	CreatedAt     string   `json:"created_at"`
}

// McpServerManager.Auth implements the auth operation for the McpServerManager receiver.
func (sm *McpServerManager) Auth(ctx context.Context, req McpOAuthRequest) (map[string]interface{}, error) {
	serverName := strings.TrimSpace(req.Server)
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		action = "status"
	}
	if resolved, ok := sm.ResolveServerName(serverName); ok {
		serverName = resolved
	}
	if serverName == "" && action == "exchange" && strings.TrimSpace(req.State) != "" {
		pending, err := loadMcpOAuthPendingByState(strings.TrimSpace(req.State))
		if err != nil {
			return nil, err
		}
		if pending == nil {
			return nil, fmt.Errorf("no pending OAuth login found for callback state")
		}
		serverName = strings.TrimSpace(pending.Server)
		if resolved, ok := sm.ResolveServerName(serverName); ok {
			serverName = resolved
		}
	}
	if serverName == "" {
		return nil, fmt.Errorf("mcp auth requires server")
	}
	cfg, ok := sm.serverConfigForAuth(serverName)
	if !ok {
		if action == "exchange" {
			return nil, fmt.Errorf("MCP server %q is not registered", serverName)
		}
		return map[string]interface{}{
			"server":  serverName,
			"status":  "disconnected",
			"message": "server not registered",
		}, nil
	}
	if !isHTTPMcpTransport(nonEmpty(cfg.Transport, "http")) && !isSSEMcpTransport(cfg.Transport) {
		return map[string]interface{}{
			"server":    serverName,
			"status":    "not_required",
			"transport": nonEmpty(cfg.Transport, "stdio"),
			"message":   "MCP OAuth login is only used for remote HTTP/SSE servers",
		}, nil
	}
	switch action {
	case "status":
		return sm.mcpOAuthStatus(serverName, cfg), nil
	case "begin", "login":
		return sm.beginMcpOAuth(ctx, serverName, cfg, strings.TrimSpace(req.RedirectURI))
	case "exchange":
		return sm.exchangeMcpOAuth(ctx, serverName, cfg, strings.TrimSpace(req.Code), strings.TrimSpace(req.State))
	case "clear", "logout":
		if err := deleteMcpOAuthFiles(serverName); err != nil {
			return nil, err
		}
		return map[string]interface{}{"server": serverName, "status": "cleared"}, nil
	default:
		return nil, fmt.Errorf("unsupported mcp_auth action %q", req.Action)
	}
}

// McpServerManager.serverConfigForAuth implements the server config for auth operation for the
// McpServerManager receiver.
func (sm *McpServerManager) serverConfigForAuth(serverName string) (ServerConfig, bool) {
	sm.mu.RLock()
	if server, ok := sm.servers[serverName]; ok {
		cfg := server.config
		sm.mu.RUnlock()
		return cfg, true
	}
	sm.mu.RUnlock()
	if unsupported, ok := sm.UnsupportedServer(serverName); ok {
		return ServerConfig{
			Name:      unsupported.ServerName,
			Transport: unsupported.Transport,
			URL:       "",
			OAuth:     unsupported.OAuth,
		}, true
	}
	return ServerConfig{}, false
}

// McpServerManager.mcpOAuthStatus implements the mcp o auth status operation for the
// McpServerManager receiver.
func (sm *McpServerManager) mcpOAuthStatus(serverName string, cfg ServerConfig) map[string]interface{} {
	token, _ := loadMcpOAuthToken(serverName)
	out := map[string]interface{}{
		"server":        serverName,
		"transport":     nonEmpty(cfg.Transport, "http"),
		"status":        "configured",
		"auth_required": cfg.OAuth != nil,
		"auth":          MCPAuthDiagnosticForServer(serverName, cfg),
	}
	if cfg.OAuth == nil {
		out["message"] = "remote MCP server has no OAuth config"
		return out
	}
	if token == nil || strings.TrimSpace(token.AccessToken) == "" {
		out["status"] = "auth_required"
		out["message"] = "OAuth required; run mcp_auth with action=begin"
		out["oauth"] = mcpOAuthConfigSummary(cfg)
		return out
	}
	out["status"] = "authenticated"
	out["token_path"] = mcpOAuthTokenPath(serverName)
	out["expires_at"] = token.ExpiresAt
	out["scopes"] = token.Scopes
	return out
}

// McpServerManager.beginMcpOAuth implements the begin mcp o auth operation for the
// McpServerManager receiver.
func (sm *McpServerManager) beginMcpOAuth(ctx context.Context, serverName string, cfg ServerConfig, redirectURI string) (map[string]interface{}, error) {
	if cfg.OAuth == nil {
		return map[string]interface{}{"server": serverName, "status": "not_required"}, nil
	}
	metadata, err := discoverMcpOAuthMetadata(ctx, cfg.URL, cfg.OAuth)
	if err != nil {
		return nil, err
	}
	if redirectURI == "" {
		redirectURI = defaultMcpOAuthRedirectURI(cfg.OAuth)
	}
	clientID := optString(cfg.OAuth.ClientID)
	if clientID == "" {
		clientID = defaultMcpOAuthClientID(serverName, cfg)
	}
	if clientID == "" {
		clientID, err = registerMcpOAuthClient(ctx, metadata, redirectURI)
		if err != nil {
			return nil, err
		}
	}
	state, err := randomMcpOAuthToken(32)
	if err != nil {
		return nil, err
	}
	verifier, err := randomMcpOAuthToken(48)
	if err != nil {
		return nil, err
	}
	scopes := requestedMcpOAuthScopes(serverName, cfg, metadata.ScopesSupported)
	authURL, err := buildMcpOAuthAuthorizeURL(metadata.AuthorizationEndpoint, clientID, redirectURI, state, verifier, scopes)
	if err != nil {
		return nil, err
	}
	pending := mcpOAuthPendingAuth{
		Server:        serverName,
		ServerURL:     cfg.URL,
		ClientID:      clientID,
		RedirectURI:   redirectURI,
		State:         state,
		CodeVerifier:  verifier,
		TokenEndpoint: metadata.TokenEndpoint,
		Scopes:        scopes,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339Nano),
	}
	if err := saveMcpOAuthPending(serverName, pending); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"server":            serverName,
		"status":            "authorization_required",
		"authorization_url": authURL,
		"redirect_uri":      redirectURI,
		"state":             state,
		"client_id":         clientID,
		"scopes":            scopes,
		"message":           "Open authorization_url, approve access, then call mcp_auth with action=exchange and the returned code.",
	}, nil
}

// McpServerManager.exchangeMcpOAuth implements the exchange mcp o auth operation for the
// McpServerManager receiver.
func (sm *McpServerManager) exchangeMcpOAuth(ctx context.Context, serverName string, cfg ServerConfig, code string, state string) (map[string]interface{}, error) {
	if code == "" {
		return nil, fmt.Errorf("mcp_auth exchange requires code")
	}
	pending, err := loadMcpOAuthPending(serverName)
	if err != nil {
		return nil, err
	}
	if pending == nil {
		return nil, fmt.Errorf("no pending OAuth login for MCP server %q; run action=begin first", serverName)
	}
	if state != "" && !constantTimeStringEqual(pending.State, state) {
		return nil, fmt.Errorf("OAuth state mismatch for MCP server %q", serverName)
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("client_id", pending.ClientID)
	if clientSecret := mcpOAuthClientSecret(serverName, cfg); clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	form.Set("redirect_uri", pending.RedirectURI)
	form.Set("code_verifier", pending.CodeVerifier)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, pending.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("exchange MCP OAuth token: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("exchange MCP OAuth token: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var tokenResp mcpOAuthTokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("parse MCP OAuth token response: %w", err)
	}
	if strings.TrimSpace(tokenResp.AccessToken) == "" {
		return nil, fmt.Errorf("MCP OAuth token response missing access_token")
	}
	expiresAt := int64(0)
	if tokenResp.ExpiresIn > 0 {
		expiresAt = time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second).Unix()
	}
	scopes := pending.Scopes
	if tokenResp.Scope != "" {
		scopes = strings.Fields(tokenResp.Scope)
	}
	token := mcpOAuthStoredToken{
		Server:       serverName,
		ServerURL:    firstNonEmptyString(pending.ServerURL, cfg.URL),
		ClientID:     pending.ClientID,
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		ExpiresAt:    expiresAt,
		Scopes:       scopes,
		UpdatedAt:    time.Now().UTC().Format(time.RFC3339Nano),
	}
	if err := saveMcpOAuthToken(serverName, token); err != nil {
		return nil, err
	}
	_ = deleteMcpOAuthPending(serverName)
	return map[string]interface{}{
		"server":     serverName,
		"status":     "authenticated",
		"token_path": mcpOAuthTokenPath(serverName),
		"expires_at": expiresAt,
		"scopes":     scopes,
		"message":    "OAuth token saved; restart or reconnect MCP servers to use it.",
	}, nil
}

// discoverMcpOAuthMetadata implements the discover mcp o auth metadata operation.
func discoverMcpOAuthMetadata(ctx context.Context, serverURL string, oauth *config.McpOAuthConfig) (*mcpOAuthMetadata, error) {
	if oauth != nil && oauth.XAA != nil && *oauth.XAA {
		metadata, err := discoverMcpXAAOAuthMetadata(ctx, serverURL)
		if err == nil {
			return metadata, nil
		}
		if strings.TrimSpace(optString(oauth.AuthServerMetadataURL)) == "" {
			return nil, err
		}
	}
	metadataURL := optString(oauth.AuthServerMetadataURL)
	if metadataURL == "" {
		metadataURL = defaultMcpOAuthMetadataURL(serverURL)
	}
	if metadataURL == "" {
		return nil, fmt.Errorf("MCP OAuth metadata URL is required")
	}
	return fetchMcpOAuthMetadata(ctx, metadataURL)
}

// fetchMcpOAuthMetadata implements the fetch mcp o auth metadata operation.
func fetchMcpOAuthMetadata(ctx context.Context, metadataURL string) (*mcpOAuthMetadata, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metadataURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch MCP OAuth metadata: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch MCP OAuth metadata: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var metadata mcpOAuthMetadata
	if err := json.Unmarshal(body, &metadata); err != nil {
		return nil, fmt.Errorf("parse MCP OAuth metadata: %w", err)
	}
	if metadata.AuthorizationEndpoint == "" || metadata.TokenEndpoint == "" {
		return nil, fmt.Errorf("MCP OAuth metadata missing authorization_endpoint or token_endpoint")
	}
	return &metadata, nil
}

// discoverMcpXAAOAuthMetadata implements the discover mcp xaao auth metadata operation.
func discoverMcpXAAOAuthMetadata(ctx context.Context, serverURL string) (*mcpOAuthMetadata, error) {
	metadataURL := defaultMcpOAuthProtectedResourceMetadataURL(serverURL)
	if metadataURL == "" {
		return nil, fmt.Errorf("MCP OAuth protected resource metadata URL is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metadataURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch MCP OAuth protected resource metadata: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch MCP OAuth protected resource metadata: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var protected mcpOAuthProtectedResourceMetadata
	if err := json.Unmarshal(body, &protected); err != nil {
		return nil, fmt.Errorf("parse MCP OAuth protected resource metadata: %w", err)
	}
	if len(protected.AuthorizationServers) == 0 {
		return nil, fmt.Errorf("MCP OAuth protected resource metadata missing authorization_servers")
	}
	var lastErr error
	for _, server := range protected.AuthorizationServers {
		authServer := strings.TrimSpace(server)
		if authServer == "" {
			continue
		}
		if metadata := knownMcpOAuthAuthorizationServerMetadata(authServer, protected.ScopesSupported); metadata != nil {
			return metadata, nil
		}
		metadataURL := strings.TrimRight(authServer, "/") + "/.well-known/oauth-authorization-server"
		metadata, err := fetchMcpOAuthMetadata(ctx, metadataURL)
		if err == nil {
			if len(metadata.ScopesSupported) == 0 {
				metadata.ScopesSupported = protected.ScopesSupported
			}
			return metadata, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("MCP OAuth protected resource metadata did not include a usable authorization server")
}

// registerMcpOAuthClient implements the register mcp o auth client operation.
func registerMcpOAuthClient(ctx context.Context, metadata *mcpOAuthMetadata, redirectURI string) (string, error) {
	if strings.TrimSpace(metadata.RegistrationEndpoint) == "" {
		return "", fmt.Errorf("MCP OAuth client_id missing and authorization server has no registration_endpoint")
	}
	payload := map[string]interface{}{
		"client_name":                "TasteCode",
		"redirect_uris":              []string{redirectURI},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
		"application_type":           "native",
	}
	data, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, metadata.RegistrationEndpoint, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("register MCP OAuth client: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("register MCP OAuth client: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var registration mcpOAuthClientRegistration
	if err := json.Unmarshal(body, &registration); err != nil {
		return "", fmt.Errorf("parse MCP OAuth client registration: %w", err)
	}
	if strings.TrimSpace(registration.ClientID) == "" {
		return "", fmt.Errorf("MCP OAuth registration response missing client_id")
	}
	return registration.ClientID, nil
}

// OAuthHeadersForServer implements the o auth headers for server operation.
func OAuthHeadersForServer(serverName string) map[string]string {
	token, err := loadMcpOAuthToken(serverName)
	if err != nil || token == nil || strings.TrimSpace(token.AccessToken) == "" {
		return nil
	}
	if token.ExpiresAt > 0 && time.Now().Unix() >= token.ExpiresAt {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + strings.TrimSpace(token.AccessToken)}
}

type MCPAuthDiagnostic struct {
	Configured bool   `json:"configured"`
	Source     string `json:"source,omitempty"`
	Header     string `json:"header,omitempty"`
	Redacted   bool   `json:"redacted,omitempty"`
	Required   bool   `json:"required,omitempty"`
	Message    string `json:"message,omitempty"`
}

// MCPAuthDiagnosticForServer implements the mcp auth diagnostic for server operation.
func MCPAuthDiagnosticForServer(serverName string, cfg ServerConfig) MCPAuthDiagnostic {
	if hasMcpHeader(cfg.Headers, "Authorization") {
		return MCPAuthDiagnostic{Configured: true, Source: "configured_header", Header: "Authorization", Redacted: true, Required: cfg.OAuth != nil}
	}
	if token, err := loadMcpOAuthToken(serverName); err == nil && token != nil && strings.TrimSpace(token.AccessToken) != "" {
		if token.ExpiresAt == 0 || time.Now().Unix() < token.ExpiresAt {
			return MCPAuthDiagnostic{Configured: true, Source: "stored_oauth", Header: "Authorization", Redacted: true, Required: cfg.OAuth != nil}
		}
		return MCPAuthDiagnostic{Configured: false, Source: "stored_oauth_expired", Header: "Authorization", Redacted: true, Required: true, Message: "stored OAuth token is expired"}
	}
	if envName := mcpAuthEnvNameWithToken(serverName); envName != "" {
		return MCPAuthDiagnostic{Configured: true, Source: "env:" + envName, Header: "Authorization", Redacted: true, Required: cfg.OAuth != nil}
	}
	if cfg.OAuth != nil {
		return MCPAuthDiagnostic{Configured: false, Source: "missing", Header: "Authorization", Required: true, Message: "OAuth required; run MCP OAuth setup or provide a token env var"}
	}
	return MCPAuthDiagnostic{Configured: false, Source: "none", Required: false}
}

// mcpAuthEnvNameWithToken implements the mcp auth env name with token operation.
func mcpAuthEnvNameWithToken(serverName string) string {
	for _, envName := range mcpAuthEnvNames(serverName) {
		if strings.TrimSpace(os.Getenv(envName)) != "" {
			return envName
		}
	}
	return ""
}

// mcpEnvAuthHeaders implements the mcp env auth headers operation.
func mcpEnvAuthHeaders(serverName string) map[string]string {
	if envName := mcpAuthEnvNameWithToken(serverName); envName != "" {
		return map[string]string{"Authorization": "Bearer " + strings.TrimSpace(os.Getenv(envName))}
	}
	return nil
}

// mcpAuthEnvNames implements the mcp auth env names operation.
func mcpAuthEnvNames(serverName string) []string {
	serverName = strings.TrimSpace(serverName)
	envNames := []string{}
	if strings.EqualFold(serverName, "github") {
		envNames = append(envNames, "GITHUB_MCP_TOKEN", "GITHUB_PERSONAL_ACCESS_TOKEN", "GITHUB_PAT_TOKEN", "GITHUB_TOKEN")
	}
	if normalized := normalizeMcpEnvServerName(serverName); normalized != "" {
		envNames = append(envNames,
			"MCP_"+normalized+"_TOKEN",
			normalized+"_MCP_TOKEN",
		)
	}
	return dedupeMcpEnvNames(envNames)
}

// normalizeMcpEnvServerName implements the normalize mcp env server name operation.
func normalizeMcpEnvServerName(serverName string) string {
	serverName = strings.TrimSpace(serverName)
	if serverName == "" {
		return ""
	}
	var builder strings.Builder
	lastUnderscore := false
	for _, r := range serverName {
		switch {
		case r >= 'a' && r <= 'z':
			builder.WriteRune(r - 'a' + 'A')
			lastUnderscore = false
		case r >= 'A' && r <= 'Z':
			builder.WriteRune(r)
			lastUnderscore = false
		case r >= '0' && r <= '9':
			builder.WriteRune(r)
			lastUnderscore = false
		default:
			if !lastUnderscore && builder.Len() > 0 {
				builder.WriteByte('_')
				lastUnderscore = true
			}
		}
	}
	return strings.Trim(builder.String(), "_")
}

// dedupeMcpEnvNames implements the dedupe mcp env names operation.
func dedupeMcpEnvNames(envNames []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(envNames))
	for _, envName := range envNames {
		envName = strings.TrimSpace(envName)
		if envName == "" || seen[envName] {
			continue
		}
		seen[envName] = true
		out = append(out, envName)
	}
	return out
}

// hasMcpHeader implements the has mcp header operation.
func hasMcpHeader(headers map[string]string, name string) bool {
	for key, value := range headers {
		if strings.EqualFold(strings.TrimSpace(key), name) && strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

// buildMcpOAuthAuthorizeURL implements the build mcp o auth authorize url operation.
func buildMcpOAuthAuthorizeURL(endpoint, clientID, redirectURI, state, verifier string, scopes []string) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("response_type", "code")
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("state", state)
	query.Set("code_challenge", mcpOAuthCodeChallenge(verifier))
	query.Set("code_challenge_method", "S256")
	if len(scopes) > 0 {
		query.Set("scope", strings.Join(scopes, " "))
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// defaultMcpOAuthRedirectURI implements the default mcp o auth redirect uri operation.
func defaultMcpOAuthRedirectURI(oauth *config.McpOAuthConfig) string {
	port := defaultMcpOAuthCallbackPort
	if oauth != nil && oauth.CallbackPort != nil && *oauth.CallbackPort > 0 {
		port = *oauth.CallbackPort
	}
	return fmt.Sprintf("http://localhost:%d/callback", port)
}

// defaultMcpOAuthMetadataURL implements the default mcp o auth metadata url operation.
func defaultMcpOAuthMetadataURL(serverURL string) string {
	parsed, err := url.Parse(serverURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host + "/.well-known/oauth-authorization-server"
}

// defaultMcpOAuthProtectedResourceMetadataURL implements the default mcp o auth protected
// resource metadata url operation.
func defaultMcpOAuthProtectedResourceMetadataURL(serverURL string) string {
	parsed, err := url.Parse(serverURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	path := strings.TrimRight(parsed.EscapedPath(), "/")
	if path == "" {
		return parsed.Scheme + "://" + parsed.Host + "/.well-known/oauth-protected-resource"
	}
	return parsed.Scheme + "://" + parsed.Host + "/.well-known/oauth-protected-resource" + path
}

// knownMcpOAuthAuthorizationServerMetadata implements the known mcp o auth authorization
// server metadata operation.
func knownMcpOAuthAuthorizationServerMetadata(authServer string, scopes []string) *mcpOAuthMetadata {
	parsed, err := url.Parse(authServer)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil
	}
	path := strings.TrimRight(parsed.Path, "/")
	if strings.EqualFold(parsed.Host, "github.com") && path == "/login/oauth" {
		base := parsed.Scheme + "://" + parsed.Host + "/login/oauth"
		return &mcpOAuthMetadata{
			AuthorizationEndpoint: base + "/authorize",
			TokenEndpoint:         base + "/access_token",
			ScopesSupported:       scopes,
		}
	}
	return nil
}

// defaultMcpOAuthClientID implements the default mcp o auth client id operation.
func defaultMcpOAuthClientID(serverName string, cfg ServerConfig) string {
	if isGitHubMcpOAuthServer(serverName, cfg.URL) {
		if clientID := strings.TrimSpace(os.Getenv("GITHUB_MCP_OAUTH_CLIENT_ID")); clientID != "" {
			return clientID
		}
		return strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_ID"))
	}
	return ""
}

// mcpOAuthClientSecret implements the mcp o auth client secret operation.
func mcpOAuthClientSecret(serverName string, cfg ServerConfig) string {
	if cfg.OAuth != nil {
		if clientSecret := optString(cfg.OAuth.ClientSecret); clientSecret != "" {
			return clientSecret
		}
	}
	if isGitHubMcpOAuthServer(serverName, cfg.URL) {
		if clientSecret := strings.TrimSpace(os.Getenv("GITHUB_MCP_OAUTH_CLIENT_SECRET")); clientSecret != "" {
			return clientSecret
		}
		return strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_SECRET"))
	}
	return ""
}

// isGitHubMcpOAuthServer implements the is git hub mcp o auth server operation.
func isGitHubMcpOAuthServer(serverName string, serverURL string) bool {
	if strings.EqualFold(strings.TrimSpace(serverName), "github") {
		return true
	}
	parsed, err := url.Parse(serverURL)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Host, "api.githubcopilot.com")
}

// requestedMcpOAuthScopes returns configured scopes first, then chooses safe defaults.
func requestedMcpOAuthScopes(serverName string, cfg ServerConfig, supported []string) []string {
	if cfg.OAuth != nil && len(cfg.OAuth.Scopes) > 0 {
		return normalizeMcpOAuthScopes(cfg.OAuth.Scopes)
	}
	if isGitHubMcpOAuthServer(serverName, cfg.URL) {
		return preferredGitHubMcpOAuthScopes(supported)
	}
	return preferredMcpOAuthScopes(supported)
}

// preferredGitHubMcpOAuthScopes chooses repository access for GitHub OAuth Apps.
// GitHub OAuth App authorization uses scope strings such as "repo" and
// "read:org" in the authorize URL. The repo scope is the documented grant for
// full repository access, including private repositories.
func preferredGitHubMcpOAuthScopes(supported []string) []string {
	supportedSet := map[string]bool{}
	for _, scope := range supported {
		if trimmed := strings.TrimSpace(scope); trimmed != "" {
			supportedSet[trimmed] = true
		}
	}
	if len(supportedSet) == 0 || supportedSet["repo"] {
		return []string{"repo"}
	}
	for _, scope := range []string{"public_repo", "read:org"} {
		if supportedSet[scope] {
			return []string{scope}
		}
	}
	return preferredMcpOAuthScopes(supported)
}

// preferredMcpOAuthScopes implements the preferred mcp o auth scopes operation.
func preferredMcpOAuthScopes(supported []string) []string {
	if len(supported) == 0 {
		return nil
	}
	preferred := []string{}
	for _, scope := range supported {
		scope = strings.TrimSpace(scope)
		if scope == "openid" || scope == "profile" || scope == "email" || scope == "offline_access" {
			preferred = append(preferred, scope)
		}
	}
	if len(preferred) > 0 {
		return preferred
	}
	return normalizeMcpOAuthScopes([]string{supported[0]})
}

func normalizeMcpOAuthScopes(scopes []string) []string {
	out := make([]string, 0, len(scopes))
	seen := map[string]struct{}{}
	for _, scope := range scopes {
		for _, field := range strings.Fields(scope) {
			field = strings.TrimSpace(field)
			if field == "" {
				continue
			}
			if _, ok := seen[field]; ok {
				continue
			}
			seen[field] = struct{}{}
			out = append(out, field)
		}
	}
	return out
}

// mcpOAuthConfigSummary implements the mcp o auth config summary operation.
func mcpOAuthConfigSummary(cfg ServerConfig) map[string]interface{} {
	out := map[string]interface{}{}
	if cfg.OAuth == nil {
		return out
	}
	if cfg.OAuth.ClientID != nil {
		out["client_id"] = *cfg.OAuth.ClientID
	}
	out["redirect_uri"] = defaultMcpOAuthRedirectURI(cfg.OAuth)
	if cfg.OAuth.AuthServerMetadataURL != nil {
		out["auth_server_metadata_url"] = *cfg.OAuth.AuthServerMetadataURL
	} else if inferred := defaultMcpOAuthMetadataURL(cfg.URL); inferred != "" {
		out["auth_server_metadata_url"] = inferred
	}
	if cfg.OAuth.XAA != nil {
		out["xaa"] = *cfg.OAuth.XAA
	}
	if scopes := normalizeMcpOAuthScopes(cfg.OAuth.Scopes); len(scopes) > 0 {
		out["scopes"] = scopes
	}
	return out
}

// saveMcpOAuthToken implements the save mcp o auth token operation.
func saveMcpOAuthToken(serverName string, token mcpOAuthStoredToken) error {
	return writeMcpOAuthJSON(mcpOAuthTokenPath(serverName), token)
}

// loadMcpOAuthToken implements the load mcp o auth token operation.
func loadMcpOAuthToken(serverName string) (*mcpOAuthStoredToken, error) {
	var token mcpOAuthStoredToken
	if ok, err := readMcpOAuthJSON(mcpOAuthTokenPath(serverName), &token); err != nil || !ok {
		return nil, err
	}
	return &token, nil
}

// saveMcpOAuthPending implements the save mcp o auth pending operation.
func saveMcpOAuthPending(serverName string, pending mcpOAuthPendingAuth) error {
	return writeMcpOAuthJSON(mcpOAuthPendingPath(serverName), pending)
}

// loadMcpOAuthPending implements the load mcp o auth pending operation.
func loadMcpOAuthPending(serverName string) (*mcpOAuthPendingAuth, error) {
	var pending mcpOAuthPendingAuth
	if ok, err := readMcpOAuthJSON(mcpOAuthPendingPath(serverName), &pending); err != nil || !ok {
		return nil, err
	}
	return &pending, nil
}

// loadMcpOAuthPendingByState implements the load mcp o auth pending by state operation.
func loadMcpOAuthPendingByState(state string) (*mcpOAuthPendingAuth, error) {
	state = strings.TrimSpace(state)
	if state == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(mcpOAuthDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".pending.json") {
			continue
		}
		var pending mcpOAuthPendingAuth
		ok, err := readMcpOAuthJSON(filepath.Join(mcpOAuthDir(), entry.Name()), &pending)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if constantTimeStringEqual(pending.State, state) {
			return &pending, nil
		}
	}
	return nil, nil
}

// deleteMcpOAuthFiles implements the delete mcp o auth files operation.
func deleteMcpOAuthFiles(serverName string) error {
	if err := deleteMcpOAuthPending(serverName); err != nil {
		return err
	}
	if err := os.Remove(mcpOAuthTokenPath(serverName)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// deleteMcpOAuthPending implements the delete mcp o auth pending operation.
func deleteMcpOAuthPending(serverName string) error {
	if err := os.Remove(mcpOAuthPendingPath(serverName)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// readMcpOAuthJSON implements the read mcp o auth json operation.
func readMcpOAuthJSON(path string, out interface{}) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return false, err
	}
	return true, nil
}

// writeMcpOAuthJSON implements the write mcp o auth json operation.
func writeMcpOAuthJSON(path string, value interface{}) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// mcpOAuthTokenPath implements the mcp o auth token path operation.
func mcpOAuthTokenPath(serverName string) string {
	return filepath.Join(mcpOAuthDir(), safeMcpOAuthName(serverName)+".json")
}

// mcpOAuthPendingPath implements the mcp o auth pending path operation.
func mcpOAuthPendingPath(serverName string) string {
	return filepath.Join(mcpOAuthDir(), safeMcpOAuthName(serverName)+".pending.json")
}

// mcpOAuthDir implements the mcp o auth dir operation.
func mcpOAuthDir() string {
	if home := strings.TrimSpace(os.Getenv("TASTECODE_HOME")); home != "" {
		return filepath.Join(home, "mcp_oauth")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".tastecode", "mcp_oauth")
	}
	return filepath.Join(".tastecode", "mcp_oauth")
}

// safeMcpOAuthName implements the safe mcp o auth name operation.
func safeMcpOAuthName(name string) string {
	normalized := normalizeNameForMCP(name)
	if normalized == "" {
		return "server"
	}
	return normalized
}

// constantTimeStringEqual implements the constant time string equal operation.
func constantTimeStringEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

// mcpOAuthCodeChallenge implements the mcp o auth code challenge operation.
func mcpOAuthCodeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return strings.TrimRight(base64.URLEncoding.EncodeToString(sum[:]), "=")
}

// randomMcpOAuthToken implements the random mcp o auth token operation.
func randomMcpOAuthToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return strings.TrimRight(base64.URLEncoding.EncodeToString(buf), "="), nil
}

// optString implements the opt string operation.
func optString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// firstNonEmptyString implements the first non empty string operation.
func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
