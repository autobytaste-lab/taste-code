// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// NormalizeNameForMcp, UnwrapCcrProxyURL, McpServerSignature: exported helpers for server name normalization, CCR proxy URL unwrapping, and signature generation for deduplication.
package mcp

import (
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// NormalizeNameForMcp normalizes a server or tool name for MCP naming.
// Non-alphanumeric characters (except _ and -) are replaced with _.
// For claude.ai servers, consecutive underscores are collapsed and trimmed.
// This is the exported version of normalizeNameForMCP.
func NormalizeNameForMcp(name string) string {
	return normalizeNameForMCP(name)
}

// UnwrapCcrProxyURL extracts the real MCP URL from a CCR proxy URL.
// If the URL doesn't contain a CCR proxy marker, it is returned unchanged.
// This is the exported version of unwrapCCRProxyURL.
func UnwrapCcrProxyURL(urlStr string) string {
	return unwrapCCRProxyURL(urlStr)
}

// McpServerSignature returns a signature string for an MCP server config.
// Stdio servers use "stdio:[command|arg1|arg2]" format.
// Remote servers use "url:<unwrapped-url>" format.
// SDK servers return nil.
// This is the exported version of mcpServerSignature from util.go (Rust-matching).
func McpServerSignature(cfg config.McpServerConfig) *string {
	sig := mcpServerSignatureRust(cfg)
	if sig == "" {
		return nil
	}
	return &sig
}

// ScopedMcpConfigHash returns a stable hex hash for a scoped MCP server config.
// The hash is computed from the config content only (not the scope), using FNV-1a.
func ScopedMcpConfigHash(cfg config.ScopedMcpServerConfig) string {
	rendered := renderConfigSignature(cfg)
	return stableHexHash(rendered)
}

// McpToolNameRust returns the Rust-matching MCP tool name.
// Format: "mcp__<normalized-server-name>__<normalized-tool-name>"
// This differs from the bridge's McpToolName which uses "server::tool" format.
func McpToolNameRust(serverName, toolName string) string {
	return fmt.Sprintf("%s%s", McpToolPrefix(serverName), NormalizeNameForMcp(toolName))
}

// --- Internal helpers ---

// mcpServerSignatureRust matches the Rust mcp_server_signature behavior.
func mcpServerSignatureRust(cfg config.McpServerConfig) string {
	switch c := cfg.(type) {
	case config.McpStdioServerConfig:
		command := append([]string{c.Command}, c.Args...)
		return fmt.Sprintf("stdio:%s", renderCommandSignatureRust(command))
	case config.McpRemoteServerConfig:
		return fmt.Sprintf("url:%s", UnwrapCcrProxyURL(c.URL))
	case config.McpWebSocketServerConfig:
		return fmt.Sprintf("url:%s", UnwrapCcrProxyURL(c.URL))
	case config.McpManagedProxyServerConfig:
		return fmt.Sprintf("url:%s", UnwrapCcrProxyURL(c.URL))
	case config.McpSdkServerConfig:
		return ""
	default:
		return ""
	}
}

// renderCommandSignatureRust produces [arg1|arg2|arg3] with backslash escaping.
// This matches the Rust render_command_signature behavior.
func renderCommandSignatureRust(command []string) string {
	escaped := make([]string, 0, len(command))
	for _, part := range command {
		part = strings.ReplaceAll(part, "\\", "\\\\")
		part = strings.ReplaceAll(part, "|", "\\|")
		escaped = append(escaped, part)
	}
	return fmt.Sprintf("[%s]", strings.Join(escaped, "|"))
}

// renderCommandSignature produces [arg1|arg2|arg3] with backslash escaping.
// NOTE: this function already exists in client_bootstrap.go; use that one.

func renderEnvSignature(env map[string]string) string {
	// Sort keys for deterministic output
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	// Simple insertion sort (maps are typically small)
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}

	pairs := make([]string, 0, len(env))
	for _, k := range keys {
		pairs = append(pairs, fmt.Sprintf("%s=%s", k, env[k]))
	}
	return strings.Join(pairs, ";")
}

// renderOAuthSignature implements the render o auth signature operation.
func renderOAuthSignature(oauth *config.McpOAuthConfig) string {
	if oauth == nil {
		return ""
	}
	clientID := ""
	if oauth.ClientID != nil {
		clientID = *oauth.ClientID
	}
	callbackPort := ""
	if oauth.CallbackPort != nil {
		callbackPort = fmt.Sprintf("%d", *oauth.CallbackPort)
	}
	authURL := ""
	if oauth.AuthServerMetadataURL != nil {
		authURL = *oauth.AuthServerMetadataURL
	}
	xaa := ""
	if oauth.XAA != nil {
		xaa = fmt.Sprintf("%t", *oauth.XAA)
	}
	return fmt.Sprintf("%s|%s|%s|%s", clientID, callbackPort, authURL, xaa)
}

// renderConfigSignature implements the render config signature operation.
func renderConfigSignature(cfg config.ScopedMcpServerConfig) string {
	switch c := cfg.Config.(type) {
	case config.McpStdioServerConfig:
		timeout := ""
		if c.ToolCallTimeoutMs != nil {
			timeout = fmt.Sprintf("%d", *c.ToolCallTimeoutMs)
		}
		return fmt.Sprintf("stdio|%s|%s|%s|%s",
			c.Command,
			renderCommandSignature(c.Args),
			renderEnvSignature(c.Env),
			timeout,
		)
	case config.McpRemoteServerConfig:
		transport := strings.TrimSpace(c.Transport)
		if transport == "" {
			transport = "http"
		}
		return fmt.Sprintf("%s|%s|%s|%s|%s",
			transport,
			c.URL,
			renderEnvSignature(c.Headers),
			optrString(c.HeadersHelper),
			renderOAuthSignature(c.OAuth),
		)
	case config.McpWebSocketServerConfig:
		return fmt.Sprintf("ws|%s|%s|%s",
			c.URL,
			renderEnvSignature(c.Headers),
			optrString(c.HeadersHelper),
		)
	case config.McpSdkServerConfig:
		return fmt.Sprintf("sdk|%s", c.Name)
	case config.McpManagedProxyServerConfig:
		return fmt.Sprintf("claudeai-proxy|%s|%s", c.URL, c.ID)
	default:
		return ""
	}
}

// optrString implements the optr string operation.
func optrString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// stableHexHash computes an FNV-1a hash and returns it as a 16-char hex string.
func stableHexHash(value string) string {
	const (
		fnvOffsetBasis = uint64(0xcbf29ce484222325)
		fnvPrime       = uint64(0x0100000001b3)
	)
	hash := fnvOffsetBasis
	for i := 0; i < len(value); i++ {
		hash ^= uint64(value[i])
		hash *= fnvPrime
	}
	return fmt.Sprintf("%016x", hash)
}
