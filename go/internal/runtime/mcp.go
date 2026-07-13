// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// NormalizeNameForMCP / McpConnectionStatus helpers used by the runtime to sanitize MCP server names and track connection state during tool invocation lifecycle.
package runtime

import (
	"fmt"
	"strings"
)

const (
	claudeAIServerPrefix = "claude.ai "
)

var ccrProxyPathMarkers = []string{
	"/v2/session_ingress/shttp/mcp/",
	"/v2/ccr-sessions/",
}

// NormalizeNameForMCP sanitizes a server or tool name for use in MCP tool names.
func NormalizeNameForMCP(name string) string {
	normalized := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, name)

	if strings.HasPrefix(name, claudeAIServerPrefix) {
		normalized = trimUnderscores(collapseUnderscores(normalized))
	}

	return normalized
}

// McpToolPrefix returns the mcp__<server>__ prefix for a server.
func McpToolPrefix(serverName string) string {
	return fmt.Sprintf("mcp__%s__", NormalizeNameForMCP(serverName))
}

// McpToolName returns the full MCP tool name: mcp__<server>__<tool>
func McpToolName(serverName, toolName string) string {
	return fmt.Sprintf("%s%s", McpToolPrefix(serverName), NormalizeNameForMCP(toolName))
}

// UnwrapCCRProxyURL extracts the real MCP URL from a CCR proxy-wrapped URL.
func UnwrapCCRProxyURL(url string) string {
	isCCR := false
	for _, marker := range ccrProxyPathMarkers {
		if strings.Contains(url, marker) {
			isCCR = true
			break
		}
	}
	if !isCCR {
		return url
	}

	idx := strings.IndexByte(url, '?')
	if idx < 0 {
		return url
	}

	query := url[idx+1:]
	for _, pair := range strings.Split(query, "&") {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) == 2 && parts[0] == "mcp_url" {
			return mcpPercentDecode(parts[1])
		}
	}

	return url
}

// McpServerSignature computes a stable signature for an MCP server config.
// Used to detect when the underlying configuration changes.
func McpServerSignature(config interface{}) string {
	switch cfg := config.(type) {

	case *McpStdioConfig:
		cmd := append([]string{cfg.Command}, cfg.Args...)
		return fmt.Sprintf("stdio:%s", renderCommandSignature(cmd))
	case *McpRemoteConfig:
		unwrapped := UnwrapCCRProxyURL(cfg.URL)
		return fmt.Sprintf("url:%s", unwrapped)
	default:
		// SDK config has no signature
		return ""
	}
}

// ScopedMcpConfigHash computes a stable hex hash of a scoped MCP server config,
// ignoring the scope (user vs local) but tracking all configuration content.
func ScopedMcpConfigHash(config *ScopedMcpServerConfig) string {
	var rendered string
	switch cfg := config.Config.(type) {
	case *McpStdioConfig:
		rendered = fmt.Sprintf("stdio|%s|%s|%s|%s",
			cfg.Command,
			renderCommandSignature(cfg.Args),
			renderEnvSignature(cfg.Env),
			formatTimeout(cfg.ToolCallTimeoutMS))
	case *McpRemoteConfig:
		rendered = fmt.Sprintf("sse|%s|%s|%s|%s",
			cfg.URL,
			renderEnvSignature(cfg.Headers),
			cfg.HeadersHelper,
			renderOAuthSignature(cfg.OAuth))
	case *McpWebSocketConfig:
		rendered = fmt.Sprintf("ws|%s|%s|%s",
			cfg.URL,
			renderEnvSignature(cfg.Headers),
			cfg.HeadersHelper)
	default:
		// SDK or unknown
		return ""
	}

	return stableHexHash(rendered)
}

// renderCommandSignature implements the render command signature operation.
func renderCommandSignature(command []string) string {
	escaped := make([]string, len(command))
	for i, part := range command {
		escaped[i] = strings.ReplaceAll(strings.ReplaceAll(part, "\\", "\\\\"), "|", "\\|")
	}
	return fmt.Sprintf("[%s]", strings.Join(escaped, "|"))
}

// renderEnvSignature implements the render env signature operation.
func renderEnvSignature(m map[string]string) string {
	var pairs []string
	for k, v := range m {
		pairs = append(pairs, fmt.Sprintf("%s=%s", k, v))
	}
	return strings.Join(pairs, ";")
}

// renderOAuthSignature implements the render o auth signature operation.
func renderOAuthSignature(oauth interface{}) string {
	// OAuth config rendering for hash computation
	if oauth == nil {
		return ""
	}
	// Simplified — real implementation would match the Go OAuth struct fields
	return fmt.Sprintf("%v", oauth)
}

// formatTimeout implements the format timeout operation.
func formatTimeout(ms uint64) string {
	if ms == 0 {
		return ""
	}
	return fmt.Sprint(ms)
}

// stableHexHash implements the stable hex hash operation.
func stableHexHash(value string) string {
	hash := uint64(0xcbf29ce484222325)
	for i := range value {
		hash ^= uint64(value[i])
		hash = hash * 0x0100000001b3
	}
	return fmt.Sprintf("%016x", hash)
}

// collapseUnderscores implements the collapse underscores operation.
func collapseUnderscores(s string) string {
	var b strings.Builder
	lastWasUnderscore := false
	for _, ch := range s {
		if ch == '_' {
			if !lastWasUnderscore {
				b.WriteRune(ch)
			}
			lastWasUnderscore = true
		} else {
			b.WriteRune(ch)
			lastWasUnderscore = false
		}
	}
	return b.String()
}

// trimUnderscores implements the trim underscores operation.
func trimUnderscores(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r == '_' })
}

// mcpPercentDecode implements the mcp percent decode operation.
func mcpPercentDecode(s string) string {
	b := make([]byte, 0, len(s))
	i := 0
	for i < len(s) {
		if s[i] == '%' && i+2 < len(s) {
			hex := s[i+1 : i+3]
			var byteVal uint64
			for _, c := range hex {
				byteVal <<= 4
				switch {
				case c >= '0' && c <= '9':
					byteVal |= uint64(c - '0')
				case c >= 'a' && c <= 'f':
					byteVal |= uint64(c - 'a' + 10)
				case c >= 'A' && c <= 'F':
					byteVal |= uint64(c - 'A' + 10)
				default:
					b = append(b, s[i])
					i++
					continue
				}
			}
			b = append(b, byte(byteVal))
			i += 3
		} else if s[i] == '+' {
			b = append(b, ' ')
			i++
		} else {
			b = append(b, s[i])
			i++
		}
	}
	return string(b)
}

// --- Config types used by MCP helpers ---

// McpStdioConfig represents a stdio-based MCP server configuration.
type McpStdioConfig struct {
	Command           string            `json:"command"`
	Args              []string          `json:"args,omitempty"`
	Env               map[string]string `json:"env,omitempty"`
	ToolCallTimeoutMS uint64            `json:"tool_call_timeout_ms,omitempty"`
}

// McpRemoteConfig represents an HTTP/SSE-based MCP server configuration.
type McpRemoteConfig struct {
	URL           string            `json:"url"`
	Headers       map[string]string `json:"headers,omitempty"`
	HeadersHelper string            `json:"headers_helper,omitempty"`
	OAuth         interface{}       `json:"oauth,omitempty"`
}

// McpWebSocketConfig represents a WebSocket-based MCP server configuration.
type McpWebSocketConfig struct {
	URL           string            `json:"url"`
	Headers       map[string]string `json:"headers,omitempty"`
	HeadersHelper string            `json:"headers_helper,omitempty"`
}

// ScopedMcpServerConfig holds an MCP server config with its scope.
type ScopedMcpServerConfig struct {
	Scope  ConfigSource `json:"scope"`
	Config interface{}  `json:"config"`
}

// McpServerConfig is the union type for all MCP server configurations.
type McpServerConfig = interface{}

// ConfigSource identifies where a config was loaded from.
type ConfigSource int

const (
	ConfigSourceGlobal ConfigSource = iota
	ConfigSourceUser
	ConfigSourceLocal
)
