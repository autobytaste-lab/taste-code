// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package plugintool

import (
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

func TestMCPConfigPayloadUsesAbsoluteCommandPath(t *testing.T) {
	root := t.TempDir()
	payload := MCPConfigPayload(root, MCPServerSpec{Name: "office-skills-mcp", Command: "./bin/tastecode-office-skills-mcp", Tools: []string{"office_skill_list"}})
	server := payload.MCPServers["office-skills-mcp"]
	want := filepath.Join(root, "bin", "tastecode-office-skills-mcp")
	if server.Type != "stdio" || server.Command != want || len(server.Args) != 0 {
		t.Fatalf("server = %#v, want command %q", server, want)
	}
}

func TestMCPConfigPayloadExpandsPlatformCommandPlaceholder(t *testing.T) {
	root := t.TempDir()
	payload := MCPConfigPayload(root, MCPServerSpec{Name: "office-skills-mcp", Command: "./bin/${platform}/tastecode-office-skills-mcp"})
	server := payload.MCPServers["office-skills-mcp"]
	want := filepath.Join(root, "bin", plugin.PluginCommandPlatform(), "tastecode-office-skills-mcp")
	if server.Command != want {
		t.Fatalf("server command = %q, want %q", server.Command, want)
	}
}

func TestMCPSetupPayloadReportsBinaryReadiness(t *testing.T) {
	root := t.TempDir()
	payload := MCPSetupPayload(root, MCPServerSpec{Name: "office-skills-mcp", Command: "./bin/tastecode-office-skills-mcp", Tools: []string{"office_skill_list"}})
	if payload.Server != "office-skills-mcp" || payload.Transport != "stdio" || !payload.PluginDeclaredMCPServer {
		t.Fatalf("unexpected setup payload: %#v", payload)
	}
	if payload.Status["mcp_command_exists"] != false {
		t.Fatalf("expected missing binary status, got %#v", payload.Status)
	}
	if payload.ToolDiscovery["tool"] != "__list_tools" {
		t.Fatalf("unexpected discovery info: %#v", payload.ToolDiscovery)
	}
}

func TestMCPConfigPayloadUsesManagedPluginBinRootForBinCommands(t *testing.T) {
	root := t.TempDir()
	binRoot := filepath.Join(t.TempDir(), ".tastecode", "bin")
	t.Setenv("TASTECODE_PLUGIN_BIN_ROOT", binRoot)
	payload := MCPConfigPayload(root, MCPServerSpec{Name: "office-skills-mcp", Command: "./bin/tastecode-office-skills-mcp"})
	server := payload.MCPServers["office-skills-mcp"]
	want := filepath.Join(binRoot, "tastecode-office-skills-mcp")
	if server.Command != want {
		t.Fatalf("server command = %q, want managed bin command %q", server.Command, want)
	}
}
