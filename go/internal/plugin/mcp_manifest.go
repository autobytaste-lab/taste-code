// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package plugin

import (
	"fmt"
	"strings"
)

// ValidatePluginMcpServers validates plugin mcp servers.
func ValidatePluginMcpServers(pluginID string, servers map[string]PluginMcpServerSpec) error {
	for declaredName, server := range servers {
		name := strings.TrimSpace(declaredName)
		if name == "" {
			return fmt.Errorf("plugin %s mcpServers contains an empty server name", pluginID)
		}
		transport := strings.ToLower(strings.TrimSpace(server.Transport))
		if transport == "" {
			transport = "stdio"
		}
		switch transport {
		case "stdio":
			if strings.TrimSpace(server.Command) == "" {
				return fmt.Errorf("plugin %s mcp server %s: stdio command is required", pluginID, name)
			}
		case "http", "streamable_http", "sse", "websocket", "ws", "wss":
			if strings.TrimSpace(server.URL) == "" {
				return fmt.Errorf("plugin %s mcp server %s: url is required for %s", pluginID, name, transport)
			}
		default:
			return fmt.Errorf("plugin %s mcp server %s: unsupported transport %q", pluginID, name, transport)
		}
		if len(server.SmokeTests) == 0 {
			return fmt.Errorf("plugin %s mcp server %s: smokeTests is required", pluginID, name)
		}
		for _, smoke := range server.SmokeTests {
			if strings.TrimSpace(smoke.Name) == "" {
				return fmt.Errorf("plugin %s mcp server %s: smoke test name is required", pluginID, name)
			}
			if strings.TrimSpace(smoke.Tool) == "" {
				return fmt.Errorf("plugin %s mcp server %s smoke test %s: tool is required", pluginID, name, smoke.Name)
			}
		}
		if err := validatePluginMcpSecrets(pluginID, name, "env", server.Env); err != nil {
			return err
		}
		if err := validatePluginMcpSecrets(pluginID, name, "headers", server.Headers); err != nil {
			return err
		}
	}
	return nil
}

// validatePluginMcpSecrets implements the validate plugin mcp secrets operation.
func validatePluginMcpSecrets(pluginID, serverName, location string, values map[string]PluginMcpSecretSpec) error {
	for key, spec := range values {
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("plugin %s mcp server %s: empty %s secret key", pluginID, serverName, location)
		}
		if spec.Secret {
			if strings.TrimSpace(spec.Scope) != "user" {
				return fmt.Errorf("plugin %s mcp server %s %s %s: only user secret scope is supported", pluginID, serverName, location, key)
			}
			if strings.TrimSpace(spec.Value) != "" {
				return fmt.Errorf("plugin %s mcp server %s %s %s: secret entries must not include values", pluginID, serverName, location, key)
			}
			continue
		}
		if spec.Required && strings.TrimSpace(spec.Value) == "" {
			return fmt.Errorf("plugin %s mcp server %s %s %s: required non-secret entries must include a value", pluginID, serverName, location, key)
		}
	}
	return nil
}

// PluginMcpRuntimeServerName implements the plugin mcp runtime server name operation.
func PluginMcpRuntimeServerName(pluginID, declaredName string) string {
	return sanitizePluginMcpName(pluginID) + "__" + sanitizePluginMcpName(declaredName)
}

// sanitizePluginMcpName implements the sanitize plugin mcp name operation.
func sanitizePluginMcpName(value string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	lastUnderscore := false
	for _, r := range value {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
		if valid {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}
