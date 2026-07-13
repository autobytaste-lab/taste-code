// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// normalizeNameForMCP sanitizes server/tool names for safe MCP identifiers by replacing non-alphanumeric chars with underscores and collapsing consecutive underscores.
package mcp

import (
	"strings"
)

const claudeAIServerPrefix = "claude.ai "

// normalizeNameForMCP normalizes a server/tool name for use in MCP identifiers.
func normalizeNameForMCP(name string) string {
	var normalized strings.Builder
	for _, ch := range name {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			normalized.WriteRune(ch)
		} else {
			normalized.WriteRune('_')
		}
	}

	if strings.HasPrefix(name, claudeAIServerPrefix) {
		result := normalized.String()
		result = collapseUnderscores(result)
		result = strings.Trim(result, "_")
		return result
	}

	return normalized.String()
}

// collapseUnderscores replaces consecutive underscores with a single one.
func collapseUnderscores(s string) string {
	var result strings.Builder
	prevUnderscore := false
	for _, ch := range s {
		if ch == '_' {
			if !prevUnderscore {
				result.WriteRune(ch)
			}
			prevUnderscore = true
		} else {
			result.WriteRune(ch)
			prevUnderscore = false
		}
	}
	return result.String()
}

// McpToolPrefix returns the tool prefix for an MCP server.
func McpToolPrefix(serverName string) string {
	return "mcp__" + normalizeNameForMCP(serverName) + "__"
}
