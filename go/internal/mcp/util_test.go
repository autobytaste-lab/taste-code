// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// TestNormalizeNameForMcp verifies the behavior covered by normalize name for mcp.
func TestNormalizeNameForMcp(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"github.com", "github_com"},
		{"tool name!", "tool_name_"},
		{"claude.ai Example   Server!!", "claude_ai_Example_Server"},
		{"simple-name", "simple-name"},
		{"under_score", "under_score"},
		{"UPPERCASE", "UPPERCASE"},
		{"mixed123", "mixed123"},
	}

	for _, tc := range tests {
		result := NormalizeNameForMcp(tc.input)
		if result != tc.expected {
			t.Errorf("NormalizeNameForMcp(%q) = %q, want %q", tc.input, result, tc.expected)
		}
	}
}

// TestMcpToolNameUtils verifies the behavior covered by mcp tool name utils.
func TestMcpToolNameUtils(t *testing.T) {
	result := McpToolNameRust("claude.ai Example Server", "weather tool")
	expected := "mcp__claude_ai_Example_Server__weather_tool"
	if result != expected {
		t.Errorf("McpToolNameRust(...) = %q, want %q", result, expected)
	}

	result = McpToolNameRust("github.com", "list_repos")
	expected = "mcp__github_com__list_repos"
	if result != expected {
		t.Errorf("McpToolNameRust(...) = %q, want %q", result, expected)
	}
}

// TestUnwrapCcrProxyURL verifies the behavior covered by unwrap ccr proxy url.
func TestUnwrapCcrProxyURL(t *testing.T) {
	wrapped := "https://api.anthropic.com/v2/session_ingress/shttp/mcp/123?mcp_url=https%3A%2F%2Fvendor.example%2Fmcp&other=1"
	result := UnwrapCcrProxyURL(wrapped)
	expected := "https://vendor.example/mcp"
	if result != expected {
		t.Errorf("UnwrapCcrProxyURL(wrapped) = %q, want %q", result, expected)
	}

	// Non-proxy URL should pass through unchanged
	plain := "https://vendor.example/mcp"
	result = UnwrapCcrProxyURL(plain)
	if result != plain {
		t.Errorf("UnwrapCcrProxyURL(plain) = %q, want %q", result, plain)
	}

	// CCR session marker
	wrapped2 := "https://api.anthropic.com/v2/ccr-sessions/1?mcp_url=wss%3A%2F%2Fvendor.example%2Fmcp"
	result = UnwrapCcrProxyURL(wrapped2)
	expected2 := "wss://vendor.example/mcp"
	if result != expected2 {
		t.Errorf("UnwrapCcrProxyURL(ccr-sessions) = %q, want %q", result, expected2)
	}
}

// TestMcpServerSignature verifies the behavior covered by mcp server signature.
func TestMcpServerSignature(t *testing.T) {
	// Stdio server
	stdio := config.McpStdioServerConfig{
		Command: "uvx",
		Args:    []string{"mcp-server"},
		Env:     map[string]string{"TOKEN": "secret"},
	}
	sig := McpServerSignature(stdio)
	if sig == nil {
		t.Fatal("stdio signature should not be nil")
	}
	expected := "stdio:[uvx|mcp-server]"
	if *sig != expected {
		t.Errorf("McpServerSignature(stdio) = %q, want %q", *sig, expected)
	}

	// Remote server with CCR proxy URL
	remote := config.McpWebSocketServerConfig{
		URL: "https://api.anthropic.com/v2/ccr-sessions/1?mcp_url=wss%3A%2F%2Fvendor.example%2Fmcp",
	}
	sig = McpServerSignature(remote)
	if sig == nil {
		t.Fatal("remote signature should not be nil")
	}
	expected = "url:wss://vendor.example/mcp"
	if *sig != expected {
		t.Errorf("McpServerSignature(remote) = %q, want %q", *sig, expected)
	}

	// SDK server returns nil
	sdk := config.McpSdkServerConfig{Name: "test-sdk"}
	sig = McpServerSignature(sdk)
	if sig != nil {
		t.Errorf("McpServerSignature(sdk) = %q, want nil", *sig)
	}
}

// TestScopedMcpConfigHash verifies the behavior covered by scoped mcp config hash.
func TestScopedMcpConfigHash(t *testing.T) {
	// Same config, different scopes should produce the same hash
	baseConfig := config.McpRemoteServerConfig{
		URL:           "https://vendor.example/mcp",
		Headers:       map[string]string{"Authorization": "Bearer token"},
		HeadersHelper: strPtrForTest("helper.sh"),
		OAuth:         nil,
	}

	user := config.ScopedMcpServerConfig{
		Scope:  config.ConfigSourceUser,
		Config: baseConfig,
	}
	local := config.ScopedMcpServerConfig{
		Scope:  config.ConfigSourceLocal,
		Config: baseConfig,
	}

	hashUser := ScopedMcpConfigHash(user)
	hashLocal := ScopedMcpConfigHash(local)
	if hashUser != hashLocal {
		t.Errorf("ScopedMcpConfigHash: same config with different scopes should produce same hash, got %q vs %q", hashUser, hashLocal)
	}

	// Different config should produce different hash
	changed := config.ScopedMcpServerConfig{
		Scope: config.ConfigSourceLocal,
		Config: config.McpRemoteServerConfig{
			URL:     "https://vendor.example/v2/mcp",
			Headers: map[string]string{},
		},
	}
	hashChanged := ScopedMcpConfigHash(changed)
	if hashUser == hashChanged {
		t.Errorf("ScopedMcpConfigHash: different configs should produce different hashes, got same: %q", hashUser)
	}

	// Stdio config
	stdio := config.ScopedMcpServerConfig{
		Scope: config.ConfigSourceLocal,
		Config: config.McpStdioServerConfig{
			Command: "npx",
			Args:    []string{"-y", "@modelcontextprotocol/server-filesystem", "/tmp"},
			Env:     map[string]string{},
		},
	}
	hashStdio := ScopedMcpConfigHash(stdio)
	if hashStdio == "" {
		t.Error("ScopedMcpConfigHash(stdio) should not be empty")
	}

	// SDK config
	sdk := config.ScopedMcpServerConfig{
		Scope:  config.ConfigSourceUser,
		Config: config.McpSdkServerConfig{Name: "test-sdk"},
	}
	hashSdk := ScopedMcpConfigHash(sdk)
	if hashSdk == "" {
		t.Error("ScopedMcpConfigHash(sdk) should not be empty")
	}

	// Managed proxy config
	proxy := config.ScopedMcpServerConfig{
		Scope: config.ConfigSourceUser,
		Config: config.McpManagedProxyServerConfig{
			URL: "https://proxy.example.com",
			ID:  "proxy-123",
		},
	}
	hashProxy := ScopedMcpConfigHash(proxy)
	if hashProxy == "" {
		t.Error("ScopedMcpConfigHash(proxy) should not be empty")
	}
}

// TestStableHexHash verifies the behavior covered by stable hex hash.
func TestStableHexHash(t *testing.T) {
	// Basic FNV-1a hash test
	hash := stableHexHash("test")
	if len(hash) != 16 {
		t.Errorf("stableHexHash length = %d, want 16", len(hash))
	}

	// Same input should produce same output
	hash2 := stableHexHash("test")
	if hash != hash2 {
		t.Errorf("stableHexHash not deterministic: %q vs %q", hash, hash2)
	}

	// Different input should produce different output
	hash3 := stableHexHash("other")
	if hash == hash3 {
		t.Errorf("stableHexHash collision for different inputs: %q", hash)
	}
}

// TestCollapseUnderscores verifies the behavior covered by collapse underscores.
func TestCollapseUnderscores(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"hello___world", "hello_world"},
		{"___", "_"},
		{"no_consecutive", "no_consecutive"},
		{"a__b__c", "a_b_c"},
		{"", ""},
	}

	for _, tc := range tests {
		result := collapseUnderscores(tc.input)
		if result != tc.expected {
			t.Errorf("collapseUnderscores(%q) = %q, want %q", tc.input, result, tc.expected)
		}
	}
}

// TestMcpClientTransportFromConfigPreservesRemoteTransport verifies the behavior covered by
// mcp client transport from config preserves remote transport.
func TestMcpClientTransportFromConfigPreservesRemoteTransport(t *testing.T) {
	cfg := &config.McpRemoteServerConfig{
		Transport: "sse",
		URL:       "https://vendor.example/sse",
	}
	transport := McpClientTransportFromConfig(cfg)
	if transport.Kind != "sse" {
		t.Fatalf("transport.Kind = %q, want sse", transport.Kind)
	}
	remote, ok := transport.Payload.(RemoteTransport)
	if !ok {
		t.Fatalf("payload = %T, want RemoteTransport", transport.Payload)
	}
	if remote.URL != cfg.URL {
		t.Fatalf("remote.URL = %q, want %q", remote.URL, cfg.URL)
	}
}

// strPtrForTest implements the str ptr for test operation.
func strPtrForTest(s string) *string {
	return &s
}
