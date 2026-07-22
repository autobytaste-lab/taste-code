// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// TestMcpOAuthBeginAndExchangePersistsToken verifies the behavior covered by mcp o auth begin
// and exchange persists token.
func TestMcpOAuthBeginAndExchangePersistsToken(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	var issuedCodeVerifier string
	var serverURL string
	authServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			writeOAuthTestJSON(t, w, map[string]interface{}{
				"authorization_endpoint": serverURL + "/authorize",
				"token_endpoint":         serverURL + "/token",
				"registration_endpoint":  serverURL + "/register",
				"scopes_supported":       []string{"offline_access", "mcp"},
			})
		case "/register":
			writeOAuthTestJSON(t, w, map[string]interface{}{"client_id": "dynamic-client"})
		case "/token":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("ParseForm: %v", err)
			}
			if got := r.Form.Get("client_id"); got != "dynamic-client" {
				t.Fatalf("client_id = %q", got)
			}
			issuedCodeVerifier = r.Form.Get("code_verifier")
			writeOAuthTestJSON(t, w, map[string]interface{}{
				"access_token":  "access-123",
				"refresh_token": "refresh-123",
				"expires_in":    3600,
				"scope":         "mcp offline_access",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer authServer.Close()
	serverURL = authServer.URL

	metadataURL := authServer.URL + "/.well-known/oauth-authorization-server"
	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "cloudflare",
		Transport: "http",
		URL:       authServer.URL + "/mcp",
		OAuth: &config.McpOAuthConfig{
			AuthServerMetadataURL: &metadataURL,
		},
	}}, 1000, 1000)

	begin, err := manager.Auth(context.Background(), McpOAuthRequest{Server: "cloudflare", Action: "begin"})
	if err != nil {
		t.Fatalf("begin OAuth: %v", err)
	}
	authURL, _ := begin["authorization_url"].(string)
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authorization_url: %v", err)
	}
	if parsed.Query().Get("client_id") != "dynamic-client" || parsed.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected authorization URL: %s", authURL)
	}
	if _, err := manager.Auth(context.Background(), McpOAuthRequest{Server: "cloudflare", Action: "exchange", Code: "code-123", State: "wrong-state"}); err == nil || !strings.Contains(err.Error(), "state mismatch") {
		t.Fatalf("exchange with wrong state error = %v, want state mismatch", err)
	}

	exchanged, err := manager.Auth(context.Background(), McpOAuthRequest{Server: "cloudflare", Action: "exchange", Code: "code-123"})
	if err != nil {
		t.Fatalf("exchange OAuth: %v", err)
	}
	if exchanged["status"] != "authenticated" {
		t.Fatalf("exchange status = %+v", exchanged)
	}
	if strings.TrimSpace(issuedCodeVerifier) == "" {
		t.Fatal("token request did not include code_verifier")
	}

	headers := OAuthHeadersForServer("cloudflare")
	if headers["Authorization"] != "Bearer access-123" {
		t.Fatalf("OAuth headers = %+v", headers)
	}
	if _, err := os.Stat(mcpOAuthTokenPath("cloudflare")); err != nil {
		t.Fatalf("token file missing: %v", err)
	}
}

// TestMcpOAuthExchangeCanResolvePendingLoginByState verifies the behavior covered by mcp o
// auth exchange can resolve pending login by state.
func TestMcpOAuthExchangeCanResolvePendingLoginByState(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	var serverURL string
	authServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			writeOAuthTestJSON(t, w, map[string]interface{}{
				"authorization_endpoint": serverURL + "/authorize",
				"token_endpoint":         serverURL + "/token",
				"scopes_supported":       []string{"mcp"},
			})
		case "/token":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("ParseForm: %v", err)
			}
			if got := r.Form.Get("client_secret"); got != "secret-123" {
				t.Fatalf("client_secret = %q", got)
			}
			writeOAuthTestJSON(t, w, map[string]interface{}{
				"access_token": "access-by-state",
				"expires_in":   3600,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer authServer.Close()
	serverURL = authServer.URL

	clientID := "client-123"
	clientSecret := "secret-123"
	metadataURL := authServer.URL + "/.well-known/oauth-authorization-server"
	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "remote",
		Transport: "http",
		URL:       authServer.URL + "/mcp",
		OAuth: &config.McpOAuthConfig{
			ClientID:              &clientID,
			ClientSecret:          &clientSecret,
			AuthServerMetadataURL: &metadataURL,
		},
	}}, 1000, 1000)

	begin, err := manager.Auth(context.Background(), McpOAuthRequest{Server: "remote", Action: "begin"})
	if err != nil {
		t.Fatalf("begin OAuth: %v", err)
	}
	state, _ := begin["state"].(string)
	if strings.TrimSpace(state) == "" {
		t.Fatalf("begin OAuth did not return state: %+v", begin)
	}
	exchanged, err := manager.Auth(context.Background(), McpOAuthRequest{Action: "exchange", Code: "code-123", State: state})
	if err != nil {
		t.Fatalf("exchange OAuth by state: %v", err)
	}
	if exchanged["server"] != "remote" || exchanged["status"] != "authenticated" {
		t.Fatalf("unexpected exchange result: %+v", exchanged)
	}
	if headers := OAuthHeadersForServer("remote"); headers["Authorization"] != "Bearer access-by-state" {
		t.Fatalf("OAuth headers = %+v", headers)
	}
}

// TestMcpOAuthBeginDiscoversXAAGitHubMetadata verifies the behavior covered by mcp o auth
// begin discovers xaa git hub metadata.
func TestMcpOAuthBeginDiscoversXAAGitHubMetadata(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	t.Setenv("GITHUB_MCP_OAUTH_CLIENT_ID", "tastecode-client")
	resourceServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-protected-resource/mcp":
			writeOAuthTestJSON(t, w, map[string]interface{}{
				"resource":              "https://api.githubcopilot.com/mcp",
				"authorization_servers": []string{"https://github.com/login/oauth"},
				"scopes_supported":      []string{"repo", "read:org"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer resourceServer.Close()
	xaa := true
	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "github",
		Transport: "http",
		URL:       resourceServer.URL + "/mcp",
		OAuth:     &config.McpOAuthConfig{XAA: &xaa},
	}}, 1000, 1000)

	begin, err := manager.Auth(context.Background(), McpOAuthRequest{Server: "github", Action: "begin"})
	if err != nil {
		t.Fatalf("begin OAuth: %v", err)
	}
	authURL, _ := begin["authorization_url"].(string)
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authorization_url: %v", err)
	}
	if parsed.Host != "github.com" || parsed.Path != "/login/oauth/authorize" {
		t.Fatalf("unexpected GitHub authorization URL: %s", authURL)
	}
	if parsed.Query().Get("client_id") != "tastecode-client" {
		t.Fatalf("client_id = %q", parsed.Query().Get("client_id"))
	}
	if parsed.Query().Get("scope") != "repo" {
		t.Fatalf("scope = %q", parsed.Query().Get("scope"))
	}
}

func TestMcpOAuthBeginUsesConfiguredGitHubRepositoryScopes(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	t.Setenv("GITHUB_MCP_OAUTH_CLIENT_ID", "tastecode-client")
	resourceServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-protected-resource/mcp":
			writeOAuthTestJSON(t, w, map[string]interface{}{
				"resource":              "https://api.githubcopilot.com/mcp",
				"authorization_servers": []string{"https://github.com/login/oauth"},
				"scopes_supported":      []string{"public_repo", "read:org"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer resourceServer.Close()
	xaa := true
	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "github",
		Transport: "http",
		URL:       resourceServer.URL + "/mcp",
		OAuth: &config.McpOAuthConfig{
			XAA:    &xaa,
			Scopes: []string{"repo", "read:org", "repo"},
		},
	}}, 1000, 1000)

	begin, err := manager.Auth(context.Background(), McpOAuthRequest{Server: "github", Action: "begin"})
	if err != nil {
		t.Fatalf("begin OAuth: %v", err)
	}
	authURL, _ := begin["authorization_url"].(string)
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authorization_url: %v", err)
	}
	if parsed.Query().Get("scope") != "repo read:org" {
		t.Fatalf("scope = %q", parsed.Query().Get("scope"))
	}
	gotScopes, _ := begin["scopes"].([]string)
	if strings.Join(gotScopes, " ") != "repo read:org" {
		t.Fatalf("begin scopes = %#v", begin["scopes"])
	}
}

// TestMcpOAuthHeadersUsedForWebSocketServers verifies the behavior covered by mcp o auth
// headers used for web socket servers.
func TestMcpOAuthHeadersUsedForWebSocketServers(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	if err := os.MkdirAll(filepath.Dir(mcpOAuthTokenPath("cloudflare")), 0o700); err != nil {
		t.Fatalf("create token dir: %v", err)
	}
	if err := os.WriteFile(mcpOAuthTokenPath("cloudflare"), []byte(`{
		"server":"cloudflare",
		"server_url":"https://example.test/mcp",
		"client_id":"client-123",
		"access_token":"ws-access-123",
		"updated_at":"2026-01-01T00:00:00Z"
	}`), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}

	manager := NewMcpServerManager([]ServerConfig{{
		Name:      "cloudflare",
		Transport: "websocket",
		URL:       "ws://example.test/mcp",
		Headers:   map[string]string{"X-Static": "yes"},
	}}, 1000, 1000)
	server := manager.servers["cloudflare"]
	if err := manager.initializeWebSocketServer(context.Background(), "cloudflare", server); err == nil {
		t.Fatal("initializeWebSocketServer unexpectedly succeeded against example.test")
	}
	if server.wsClient == nil {
		t.Fatal("expected websocket client to be constructed")
	}
	if got := server.wsClient.headers["Authorization"]; got != "Bearer ws-access-123" {
		t.Fatalf("websocket OAuth Authorization header = %q", got)
	}
	if got := server.wsClient.headers["X-Static"]; got != "yes" {
		t.Fatalf("websocket static header = %q", got)
	}
}

// TestMergedMcpOAuthHeadersFallsBackToGitHubEnvToken verifies the behavior covered by merged
// mcp o auth headers falls back to git hub env token.
func TestMergedMcpOAuthHeadersFallsBackToGitHubEnvToken(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	t.Setenv("GITHUB_MCP_TOKEN", "env-mcp-token")
	t.Setenv("GITHUB_PERSONAL_ACCESS_TOKEN", "env-pat-token")

	headers := mergedMcpOAuthHeaders("github", map[string]string{"X-Static": "yes"})
	if got := headers["Authorization"]; got != "Bearer env-mcp-token" {
		t.Fatalf("Authorization = %q, want GitHub MCP env token", got)
	}
	if got := headers["X-Static"]; got != "yes" {
		t.Fatalf("X-Static = %q", got)
	}
}

// TestMergedMcpOAuthHeadersPreservesExplicitAuthorization verifies the behavior covered by
// merged mcp o auth headers preserves explicit authorization.
func TestMergedMcpOAuthHeadersPreservesExplicitAuthorization(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	t.Setenv("GITHUB_MCP_TOKEN", "env-mcp-token")

	headers := mergedMcpOAuthHeaders("github", map[string]string{"authorization": "Bearer explicit-token"})
	if got := headers["authorization"]; got != "Bearer explicit-token" {
		t.Fatalf("explicit authorization header = %q", got)
	}
	if _, ok := headers["Authorization"]; ok {
		t.Fatalf("unexpected canonical Authorization header added: %+v", headers)
	}
}

// TestMergedMcpOAuthHeadersUsesStoredOAuthBeforeGitHubEnvToken verifies the behavior covered
// by merged mcp o auth headers uses stored o auth before git hub env token.
func TestMergedMcpOAuthHeadersUsesStoredOAuthBeforeGitHubEnvToken(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	t.Setenv("GITHUB_MCP_TOKEN", "env-mcp-token")
	if err := os.MkdirAll(filepath.Dir(mcpOAuthTokenPath("github")), 0o700); err != nil {
		t.Fatalf("create token dir: %v", err)
	}
	if err := os.WriteFile(mcpOAuthTokenPath("github"), []byte(`{
		"server":"github",
		"server_url":"https://api.githubcopilot.com/mcp/",
		"client_id":"client-123",
		"access_token":"stored-oauth-token",
		"updated_at":"2026-01-01T00:00:00Z"
	}`), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}

	headers := mergedMcpOAuthHeaders("github", nil)
	if got := headers["Authorization"]; got != "Bearer stored-oauth-token" {
		t.Fatalf("Authorization = %q, want stored OAuth token", got)
	}
}

// TestMergedMcpOAuthHeadersEmptyExplicitAuthorizationDoesNotBlockFallback verifies the
// behavior covered by merged mcp o auth headers empty explicit authorization does not block
// fallback.
func TestMergedMcpOAuthHeadersEmptyExplicitAuthorizationDoesNotBlockFallback(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	t.Setenv("GITHUB_MCP_TOKEN", "env-mcp-token")

	headers := mergedMcpOAuthHeaders("github", map[string]string{"authorization": "   "})
	if got := headers["Authorization"]; got != "Bearer env-mcp-token" {
		t.Fatalf("Authorization = %q, want fallback env token; headers=%+v", got, headers)
	}
	if got := strings.TrimSpace(headers["authorization"]); got != "" {
		t.Fatalf("lowercase empty authorization header = %q", headers["authorization"])
	}
}

// TestMergedMcpOAuthHeadersGenericMCPServerTokenFallback verifies the behavior covered by
// merged mcp o auth headers generic mcp server token fallback.
func TestMergedMcpOAuthHeadersGenericMCPServerTokenFallback(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	t.Setenv("MCP_FANCY_SERVER_TOKEN", "generic-token")

	headers := mergedMcpOAuthHeaders("fancy-server", nil)
	if got := headers["Authorization"]; got != "Bearer generic-token" {
		t.Fatalf("Authorization = %q, want generic MCP token", got)
	}
}

// TestMergedMcpOAuthHeadersGitHubTokenDoesNotLeakToOtherServers verifies the behavior covered
// by merged mcp o auth headers git hub token does not leak to other servers.
func TestMergedMcpOAuthHeadersGitHubTokenDoesNotLeakToOtherServers(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	t.Setenv("GITHUB_MCP_TOKEN", "env-mcp-token")

	headers := mergedMcpOAuthHeaders("not-github", nil)
	if hasMcpHeader(headers, "Authorization") {
		t.Fatalf("unexpected Authorization header for non-GitHub server: %+v", headers)
	}
}

// TestMcpAuthEnvNamesNormalizesServerName verifies the behavior covered by mcp auth env names
// normalizes server name.
func TestMcpAuthEnvNamesNormalizesServerName(t *testing.T) {
	names := mcpAuthEnvNames("Firecrawl Local")
	want := []string{"MCP_FIRECRAWL_LOCAL_TOKEN", "FIRECRAWL_LOCAL_MCP_TOKEN"}
	if len(names) != len(want) {
		t.Fatalf("env names = %+v, want %+v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("env names = %+v, want %+v", names, want)
		}
	}
}

// writeOAuthTestJSON implements the write o auth test json operation.
func writeOAuthTestJSON(t *testing.T, w http.ResponseWriter, value interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}
