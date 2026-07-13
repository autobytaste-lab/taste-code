// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"strings"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

const WindowsMCPPluginServerName = "windows-mcp"

// ConfigureWindowsTerminalBackendFromMCPPlugins attaches the windows_terminal.*
// executor backend when an independent Windows MCP plugin/server is available.
// The server is discovered through the normal plugin/MCP Connect path (for
// example go/plugins/windows-mcp/plugin.json), not through runtime feature
// configuration.
func ConfigureWindowsTerminalBackendFromMCPPlugins(executor ToolExecutor, manager *mcppkg.McpServerManager) bool {
	te, ok := executor.(*toolExecutor)
	if !ok || te == nil || manager == nil {
		return false
	}
	serverName := resolveWindowsMCPServerName(manager)
	if serverName == "" {
		return false
	}
	te.SetWindowsTerminalBackend(NewMCPWindowsTerminalBackend(manager, NormalizeWindowsComputerUseProviderConfig(WindowsComputerUseProviderConfig{
		Enabled:   true,
		ID:        serverName,
		Kind:      WindowsComputerUseProviderKind,
		Backend:   WindowsComputerUseBackendWindowsMCP,
		Transport: "stdio",
	})))
	return true
}

func resolveWindowsMCPServerName(manager *mcppkg.McpServerManager) string {
	if manager == nil {
		return ""
	}
	candidates := []string{
		WindowsMCPPluginServerName,
		"tastecode-plugin-windows-mcp-windows-mcp",
		"windows",
	}
	for _, candidate := range candidates {
		if resolved, ok := manager.ResolveServerName(candidate); ok {
			return resolved
		}
	}
	return ""
}

func isWindowsMCPServerName(name string) bool {
	key := strings.ToLower(strings.TrimSpace(name))
	key = strings.ReplaceAll(key, "_", "-")
	return key == "windows-mcp" || key == "tastecode-plugin-windows-mcp-windows-mcp" || key == "windows"
}
