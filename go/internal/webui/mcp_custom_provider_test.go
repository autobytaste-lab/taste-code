// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// TestBuildCustomRemoteMCPProviderSanitizesAndBuildsRuntimeConfig verifies the behavior
// covered by build custom remote mcp provider sanitizes and builds runtime config.
func TestBuildCustomRemoteMCPProviderSanitizesAndBuildsRuntimeConfig(t *testing.T) {
	serverKey, settingsConfig, runtimeConfig, metadata, err := buildCustomRemoteMCPProvider(mcpProviderInstallCustomRequest{
		ServerKey:      " My Internal Tools! ",
		DisplayName:    "Internal Tools",
		Description:    "Team MCP server",
		URL:            "https://example.com/mcp",
		Transport:      "sse",
		Headers:        map[string]string{"X-Team": " platform ", "Empty": " "},
		HeadersHelper:  "node ./headers.js",
		BearerToken:    "secret-token",
		ApprovalPolicy: "on-request",
	})
	if err != nil {
		t.Fatalf("buildCustomRemoteMCPProvider returned error: %v", err)
	}
	if serverKey != "my-internal-tools" {
		t.Fatalf("serverKey = %q", serverKey)
	}
	if metadata.Origin != "manual" || metadata.DisplayName != "Internal Tools" || metadata.ServerKey != serverKey {
		t.Fatalf("unexpected metadata: %+v", metadata)
	}
	if settingsConfig["type"] != "sse" || settingsConfig["url"] != "https://example.com/mcp" {
		t.Fatalf("unexpected settings config: %#v", settingsConfig)
	}
	headers, ok := settingsConfig["headers"].(map[string]string)
	if !ok {
		t.Fatalf("settings headers missing: %#v", settingsConfig["headers"])
	}
	if headers["X-Team"] != "platform" || headers["Authorization"] != "Bearer secret-token" {
		t.Fatalf("unexpected headers: %#v", headers)
	}
	if _, ok := headers["Empty"]; ok {
		t.Fatalf("empty header should have been removed: %#v", headers)
	}
	remote, ok := runtimeConfig.(*config.McpRemoteServerConfig)
	if !ok {
		t.Fatalf("runtime config type = %T", runtimeConfig)
	}
	if remote.Transport != "sse" || remote.URL != "https://example.com/mcp" {
		t.Fatalf("unexpected runtime config: %+v", remote)
	}
	if remote.Headers["Authorization"] != "Bearer secret-token" || remote.HeadersHelper == nil || *remote.HeadersHelper != "node ./headers.js" {
		t.Fatalf("unexpected runtime auth config: %+v", remote)
	}
}

// TestBuildCustomRemoteMCPProviderRejectsInvalidInputs verifies the behavior covered by build
// custom remote mcp provider rejects invalid inputs.
func TestBuildCustomRemoteMCPProviderRejectsInvalidInputs(t *testing.T) {
	tests := []mcpProviderInstallCustomRequest{
		{ServerKey: "", URL: "https://example.com/mcp"},
		{ServerKey: "ok", URL: "not a url"},
		{ServerKey: "ok", URL: "file:///tmp/mcp"},
		{ServerKey: "ok", URL: "https://example.com/mcp", Transport: "stdio"},
	}
	for _, tt := range tests {
		if _, _, _, _, err := buildCustomRemoteMCPProvider(tt); err == nil {
			t.Fatalf("expected error for request %+v", tt)
		}
	}
}

func TestMCPProviderActionUsesEscapedPathForProviderID(t *testing.T) {
	workspace := t.TempDir()
	providerID := "plugin/declared"
	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    workspace,
		RuntimeConfig: config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{
			Mcp: config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
				providerID: {Config: &config.McpRemoteServerConfig{Transport: "sse", URL: "https://example.com/mcp"}},
			}},
			MCPProviders: config.RuntimeMCPProviderConfig{
				EnabledProviders: map[string]bool{providerID: true},
			},
		}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/mcp/providers/"+url.PathEscape(providerID), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response mcpProviderDetailResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Provider.RuntimeName != providerID {
		t.Fatalf("provider runtime name = %q, want %q (provider id %q)", response.Provider.RuntimeName, providerID, response.Provider.ID)
	}
}
