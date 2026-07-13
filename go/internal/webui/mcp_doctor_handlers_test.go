// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

// TestMCPDoctorEndpointReportsMissingOAuthNextAction verifies the behavior covered by mcp
// doctor endpoint reports missing o auth next action.
func TestMCPDoctorEndpointReportsMissingOAuthNextAction(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	for _, envName := range []string{"GITHUB_MCP_TOKEN", "GITHUB_PERSONAL_ACCESS_TOKEN", "GITHUB_PAT_TOKEN", "GITHUB_TOKEN", "MCP_GITHUB_TOKEN", "GITHUB_MCP_TOKEN"} {
		t.Setenv(envName, "")
	}
	clientID := "client-id"
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{
		{
			Name:      "github",
			Transport: "http",
			URL:       "https://api.githubcopilot.com/mcp/",
			OAuth:     &config.McpOAuthConfig{ClientID: &clientID},
		},
	}, 1000, 1000)
	handler := NewHandler(Config{Submit: noopSubmit, MCPManager: manager})

	req := httptest.NewRequest(http.MethodGet, "/api/mcp/doctor", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp mcpDoctorResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Ready {
		t.Fatalf("doctor ready = true, want false")
	}
	if resp.ServerCount != 1 || resp.BlockedCount != 1 || len(resp.Servers) != 1 {
		t.Fatalf("unexpected counts: %+v", resp)
	}
	server := resp.Servers[0]
	if server.ServerName != "github" || server.Ready {
		t.Fatalf("unexpected server: %+v", server)
	}
	if server.Auth.Source != "missing" || !server.Auth.Required || server.Auth.Configured {
		t.Fatalf("unexpected auth diagnostic: %+v", server.Auth)
	}
	if server.NextAction == nil || server.NextAction.Kind != "connect_oauth" {
		t.Fatalf("unexpected next action: %+v", server.NextAction)
	}
}

// TestMCPDoctorEndpointReportsEnvAuthSource verifies the behavior covered by mcp doctor
// endpoint reports env auth source.
func TestMCPDoctorEndpointReportsEnvAuthSource(t *testing.T) {
	t.Setenv("TASTECODE_HOME", t.TempDir())
	t.Setenv("GITHUB_MCP_TOKEN", "token")
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{
		{Name: "github", Transport: "http", URL: "https://api.githubcopilot.com/mcp/"},
	}, 1000, 1000)
	handler := NewHandler(Config{Submit: noopSubmit, MCPManager: manager})

	req := httptest.NewRequest(http.MethodGet, "/api/mcp/doctor", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp mcpDoctorResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Servers) != 1 {
		t.Fatalf("servers = %+v", resp.Servers)
	}
	server := resp.Servers[0]
	if server.Auth.Source != "env:GITHUB_MCP_TOKEN" || !server.Auth.Configured || !server.Auth.Redacted {
		t.Fatalf("unexpected auth diagnostic: %+v", server.Auth)
	}
	if server.NextAction == nil || server.NextAction.Kind != "wait_or_retry" {
		t.Fatalf("unexpected next action for configured server: %+v", server.NextAction)
	}
}

// TestMCPDoctorWithoutManagerReportsConfigureAction verifies the behavior covered by mcp
// doctor without manager reports configure action.
func TestMCPDoctorWithoutManagerReportsConfigureAction(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit})
	req := httptest.NewRequest(http.MethodGet, "/api/mcp/doctor", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp mcpDoctorResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Ready || len(resp.Servers) != 1 || resp.Servers[0].NextAction == nil || resp.Servers[0].NextAction.Kind != "configure_mcp" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}
