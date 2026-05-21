package webui

import (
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
