package mcpconnect

import (
	"path/filepath"
	"testing"
)

func TestActiveServerConfigsResolvesTasteCodeModuleCommands(t *testing.T) {
	root := t.TempDir()
	configs := ActiveServerConfigs([]ClientEntry{{
		ID:           "tastecode-plugin-demo-stdio",
		ServerKey:    "tastecode-plugin-demo-stdio",
		Status:       StatusNotConnected,
		Origin:       OriginTasteCodeMCPModule,
		PluginID:     "demo@bundled",
		PluginName:   "Demo",
		DeclaredName: "stdio",
		ModuleRoot:   root,
		Active:       true,
		ServerConfig: map[string]any{
			"type":          "stdio",
			"command":       "./bin/demo-mcp",
			"headersHelper": "./bin/headers --json",
		},
	}})
	if len(configs) != 1 {
		t.Fatalf("len(configs) = %d", len(configs))
	}
	cfg := configs[0]
	if cfg.Command != filepath.Join(root, "bin/demo-mcp") {
		t.Fatalf("Command = %q", cfg.Command)
	}
	if cfg.HeadersHelper != filepath.Join(root, "bin/headers")+" --json" {
		t.Fatalf("HeadersHelper = %q", cfg.HeadersHelper)
	}
	if cfg.ProviderID != "demo@bundled:stdio" || cfg.DisplayName != "Demo: stdio" {
		t.Fatalf("provider metadata = %q/%q", cfg.ProviderID, cfg.DisplayName)
	}
}

func TestActiveServerConfigsSkipsInactiveAndCredentialBlockedEntries(t *testing.T) {
	entries := []ClientEntry{
		{ID: "inactive", ServerKey: "inactive", Active: false, ServerConfig: map[string]any{"type": "http", "url": "https://inactive.test/mcp"}},
		{ID: "missing", ServerKey: "missing", Active: true, Status: StatusMissingCredentials, ServerConfig: map[string]any{"type": "http", "url": "https://missing.test/mcp"}},
		{ID: "needs-auth", ServerKey: "needs-auth", Active: true, Status: StatusNeedsAuth, ServerConfig: map[string]any{"type": "http", "url": "https://auth.test/mcp"}},
		{ID: "ready", ServerKey: "ready", Active: true, Status: StatusConnected, ServerConfig: map[string]any{"type": "http", "url": "https://ready.test/mcp"}},
	}
	configs := ActiveServerConfigs(entries)
	if len(configs) != 1 {
		t.Fatalf("len(configs) = %d", len(configs))
	}
	if configs[0].Name != "ready" || configs[0].URL != "https://ready.test/mcp" {
		t.Fatalf("unexpected config: %+v", configs[0])
	}
}
