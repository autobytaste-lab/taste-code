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

func writeOAuthTestJSON(t *testing.T, w http.ResponseWriter, value interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}
