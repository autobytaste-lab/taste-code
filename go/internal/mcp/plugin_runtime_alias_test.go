package mcp

import "testing"

func TestResolveServerNameAcceptsLegacyTasteCodePluginKeyForRuntimeServer(t *testing.T) {
	manager := NewMcpServerManager([]ServerConfig{{
		Name:    "pronunciation-mcp_bundled__pronunciation",
		Command: "/bin/echo",
	}}, 0, 0)

	for _, name := range []string{
		"pronunciation",
		"pronunciation-mcp_bundled",
		"tastecode-plugin-pronunciation-mcp-pronunciation",
	} {
		resolved, ok := manager.ResolveServerName(name)
		if !ok {
			t.Fatalf("ResolveServerName(%q) ok=false", name)
		}
		if resolved != "pronunciation-mcp_bundled__pronunciation" {
			t.Fatalf("ResolveServerName(%q) = %q", name, resolved)
		}
	}
}
