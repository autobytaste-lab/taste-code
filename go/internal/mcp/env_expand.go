// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"os"
	"strings"
)

// expandMcpEnvRefs expands MCP configuration environment references.
//
// In addition to Go/os.ExpandEnv's $VAR and ${VAR} forms, MCP configs commonly
// use shell-style defaults such as ${TIKTOK_MCP_DIST:-$HOME/path}. The MCP
// runtime launches subprocesses directly instead of through a shell, so those
// defaults must be resolved before command args/env/header values are handed to
// exec.Command or HTTP clients.
func expandMcpEnvRefs(value string) string {
	return os.Expand(value, func(name string) string {
		key, fallback, hasFallback, emptyUsesFallback := parseMcpEnvExpansion(name)
		if key == "" {
			return ""
		}
		current, ok := os.LookupEnv(key)
		if ok && (!emptyUsesFallback || current != "") {
			return current
		}
		if hasFallback && (!ok || emptyUsesFallback) {
			return expandMcpEnvRefs(fallback)
		}
		return ""
	})
}

// parseMcpEnvExpansion parses a variable name captured by os.Expand. For braced
// expressions os.Expand passes the full body (for example "VAR:-fallback"), so
// this supports the shell-compatible default forms needed by bundled MCP plugin
// manifests.
func parseMcpEnvExpansion(name string) (key string, fallback string, hasFallback bool, emptyUsesFallback bool) {
	if before, after, ok := strings.Cut(name, ":-"); ok {
		return before, after, true, true
	}
	if before, after, ok := strings.Cut(name, "-"); ok {
		return before, after, true, false
	}
	return name, "", false, false
}

// expandMcpEnvMap implements the expand mcp env map operation.
func expandMcpEnvMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		out[key] = expandMcpEnvRefs(value)
	}
	return out
}
