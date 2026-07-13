// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// McpClientTransport, StdioTransport, RemoteTransport: transport config parsing from settings.json with timeout defaults and auth configuration. Defines DefaultMCPToolCallTimeoutMs constant.
package mcp

import (
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

const DefaultMCPToolCallTimeoutMs = uint64(60_000)

// McpClientTransport represents the transport type for an MCP client.
type McpClientTransport struct {
	Kind    string // "stdio", "sse", "http", "websocket", "sdk", "managed_proxy"
	Payload interface{}
}

// StdioTransport holds stdio-based MCP server configuration.
type StdioTransport struct {
	Command           string
	Args              []string
	Env               map[string]string
	ToolCallTimeoutMs *uint64
}

// RemoteTransport holds HTTP/SSE/WS-based MCP server configuration.
type RemoteTransport struct {
	URL           string
	Headers       map[string]string
	HeadersHelper *string
	Auth          McpClientAuth
}

// SdkTransport holds SDK-based MCP server configuration.
type SdkTransport struct {
	Name string
}

// ManagedProxyTransport holds managed proxy MCP server configuration.
type ManagedProxyTransport struct {
	URL string
	ID  string
}

// McpClientAuth represents authentication configuration for an MCP client.
type McpClientAuth struct {
	Kind   string // "none", "oauth"
	Config *config.McpOAuthConfig
}

// McpClientBootstrap holds the resolved configuration needed to spawn an MCP client.
type McpClientBootstrap struct {
	ServerName     string
	NormalizedName string
	ToolPrefix     string
	Signature      *string
	Transport      McpClientTransport
}

// FromScopedConfig creates a bootstrap from a scoped MCP server config.
func (b *McpClientBootstrap) FromScopedConfig(serverName string, cfg *config.ScopedMcpServerConfig) {
	b.ServerName = serverName
	b.NormalizedName = normalizeNameForMCP(serverName)
	b.ToolPrefix = McpToolPrefix(serverName)
	b.Signature = mcpServerSignature(cfg.Config)
	b.Transport = McpClientTransportFromConfig(cfg.Config)
}

// McpClientAuthNone creates a no-auth client auth.
func McpClientAuthNone() McpClientAuth {
	return McpClientAuth{Kind: "none", Config: nil}
}

// McpClientAuthOAuth creates an OAuth client auth.
func McpClientAuthOAuth(oauth *config.McpOAuthConfig) McpClientAuth {
	return McpClientAuth{Kind: "oauth", Config: oauth}
}

// RequiresUserAuth returns true if this auth requires user interaction.
func (a McpClientAuth) RequiresUserAuth() bool {
	return a.Kind == "oauth" && a.Config != nil
}

// FromOAuth creates an auth from optional OAuth config.
func FromOAuth(oauth *config.McpOAuthConfig) McpClientAuth {
	if oauth == nil {
		return McpClientAuthNone()
	}
	return McpClientAuthOAuth(oauth)
}

// ResolvedToolCallTimeoutMs returns the effective timeout, using the default if not set.
func (t *StdioTransport) ResolvedToolCallTimeoutMs() uint64 {
	if t.ToolCallTimeoutMs != nil {
		return *t.ToolCallTimeoutMs
	}
	return DefaultMCPToolCallTimeoutMs
}

// McpClientTransportFromConfig creates a transport from an MCP server config.
func McpClientTransportFromConfig(cfg config.McpServerConfig) McpClientTransport {
	switch c := cfg.(type) {
	case *config.McpStdioServerConfig:
		return McpClientTransport{
			Kind: "stdio",
			Payload: StdioTransport{
				Command:           c.Command,
				Args:              c.Args,
				Env:               c.Env,
				ToolCallTimeoutMs: c.ToolCallTimeoutMs,
			},
		}
	case *config.McpRemoteServerConfig:
		kind := strings.TrimSpace(c.Transport)
		if kind == "" {
			kind = "http"
		}
		return McpClientTransport{
			Kind: kind,
			Payload: RemoteTransport{
				URL:           c.URL,
				Headers:       c.Headers,
				HeadersHelper: c.HeadersHelper,
				Auth:          FromOAuth(c.OAuth),
			},
		}
	case *config.McpWebSocketServerConfig:
		return McpClientTransport{
			Kind: "websocket",
			Payload: RemoteTransport{
				URL:           c.URL,
				Headers:       c.Headers,
				HeadersHelper: c.HeadersHelper,
				Auth:          McpClientAuthNone(),
			},
		}
	case *config.McpSdkServerConfig:
		return McpClientTransport{
			Kind: "sdk",
			Payload: SdkTransport{
				Name: c.Name,
			},
		}
	case *config.McpManagedProxyServerConfig:
		return McpClientTransport{
			Kind: "managed_proxy",
			Payload: ManagedProxyTransport{
				URL: c.URL,
				ID:  c.ID,
			},
		}
	default:
		return McpClientTransport{}
	}
}

// mcpServerSignature returns a human-readable signature for the server config.
func mcpServerSignature(cfg config.McpServerConfig) *string {
	switch c := cfg.(type) {
	case *config.McpStdioServerConfig:
		cmdParts := append([]string{c.Command}, c.Args...)
		s := "stdio:" + renderCommandSignature(cmdParts)
		return &s
	case *config.McpRemoteServerConfig:
		s := "url:" + unwrapCCRProxyURL(c.URL)
		return &s
	case *config.McpWebSocketServerConfig:
		s := "url:" + unwrapCCRProxyURL(c.URL)
		return &s
	case *config.McpManagedProxyServerConfig:
		s := "url:" + unwrapCCRProxyURL(c.URL)
		return &s
	case *config.McpSdkServerConfig:
		return nil
	default:
		return nil
	}
}

// renderCommandSignature renders a command and args into a signature string.
func renderCommandSignature(parts []string) string {
	result := parts[0]
	for _, arg := range parts[1:] {
		result += "|" + arg
	}
	return result
}

// unwrapCCRProxyURL extracts the actual MCP URL from a CCR proxy URL.
func unwrapCCRProxyURL(url string) string {
	if !containsAny(url, "/v2/session_ingress/shttp/mcp/", "/v2/ccr-sessions/") {
		return url
	}

	queryStart := -1
	for i, ch := range url {
		if ch == '?' {
			queryStart = i
			break
		}
	}
	if queryStart < 0 {
		return url
	}

	query := url[queryStart+1:]
	for _, pair := range splitString(query, '&') {
		parts := splitN(pair, '=', 2)
		if len(parts) == 2 && parts[0] == "mcp_url" {
			return percentDecode(parts[1])
		}
	}

	return url
}

// Helper functions for string manipulation.
func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if len(s) >= len(sub) && findSubstring(s, sub) >= 0 {
			return true
		}
	}
	return false
}

// findSubstring implements the find substring operation.
func findSubstring(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

// splitString implements the split string operation.
func splitString(s string, sep byte) []string {
	var result []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == sep {
			result = append(result, s[start:i])
			start = i + 1
		}
	}
	result = append(result, s[start:])
	return result
}

// splitN implements the split n operation.
func splitN(s string, sep byte, n int) []string {
	if n <= 0 {
		return nil
	}
	var result []string
	start := 0
	for i := 0; i < len(s) && len(result) < n-1; i++ {
		if s[i] == sep {
			result = append(result, s[start:i])
			start = i + 1
		}
	}
	result = append(result, s[start:])
	return result
}

// percentDecode implements the percent decode operation.
func percentDecode(s string) string {
	var result []byte
	i := 0
	for i < len(s) {
		if s[i] == '%' && i+2 < len(s) {
			hex := s[i+1 : i+3]
			var b byte
			for _, c := range hex {
				b <<= 4
				switch {
				case c >= '0' && c <= '9':
					b |= byte(c - '0')
				case c >= 'a' && c <= 'f':
					b |= byte(c - 'a' + 10)
				case c >= 'A' && c <= 'F':
					b |= byte(c - 'A' + 10)
				}
			}
			result = append(result, b)
			i += 3
		} else {
			result = append(result, s[i])
			i++
		}
	}
	return string(result)
}
