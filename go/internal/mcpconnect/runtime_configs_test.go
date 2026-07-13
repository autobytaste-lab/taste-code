// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpconnect

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestActiveServerConfigsResolvesTasteCodeModuleCommands(t *testing.T) {
	root := t.TempDir()
	configHome := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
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
			"command":       "./bin/${platform}/demo-mcp",
			"headersHelper": "./bin/${platform}/headers --json",
			"env": map[string]any{
				"CODEGRAPH_DATA_DIR":  "${PLUGIN_DIR}/data",
				"CODEGRAPH_REPOS_DIR": "${TASTECODE_CONFIG_HOME}/plugins/codegraph-mcp/repositories",
			},
		},
	}})
	if len(configs) != 1 {
		t.Fatalf("len(configs) = %d", len(configs))
	}
	cfg := configs[0]
	platform := runtime.GOOS + "-" + runtime.GOARCH
	if cfg.Command != filepath.Join(root, "bin", platform, "demo-mcp") {
		t.Fatalf("Command = %q", cfg.Command)
	}
	if cfg.HeadersHelper != filepath.Join(root, "bin", platform, "headers")+" --json" {
		t.Fatalf("HeadersHelper = %q", cfg.HeadersHelper)
	}
	if cfg.Env["CODEGRAPH_DATA_DIR"] != filepath.Join(root, "data") {
		t.Fatalf("CODEGRAPH_DATA_DIR = %q", cfg.Env["CODEGRAPH_DATA_DIR"])
	}
	if cfg.Env["CODEGRAPH_REPOS_DIR"] != filepath.Join(configHome, "plugins", "codegraph-mcp", "repositories") {
		t.Fatalf("CODEGRAPH_REPOS_DIR = %q", cfg.Env["CODEGRAPH_REPOS_DIR"])
	}
	if cfg.Name != "demo_bundled__stdio" {
		t.Fatalf("Name = %q", cfg.Name)
	}
	if cfg.ProviderID != "demo@bundled:stdio" || cfg.DisplayName != "Demo: stdio" {
		t.Fatalf("provider metadata = %q/%q", cfg.ProviderID, cfg.DisplayName)
	}
}

func TestServerConfigFromEntryPreservesEnvAndStdioFraming(t *testing.T) {
	cfg, ok := ServerConfigFromEntry(ClientEntry{
		ID:        "tastecode-plugin-tiktok-mcp-tiktok",
		ServerKey: "tastecode-plugin-tiktok-mcp-tiktok",
		ServerConfig: map[string]any{
			"type":          "stdio",
			"command":       "./bin/tiktok-mcp",
			"args":          []any{"--verbose"},
			"env":           map[string]any{"TIKTOK_CLIENT_SECRET": "${TIKTOK_CLIENT_SECRET}"},
			"stdio_framing": "line",
		},
	})
	if !ok {
		t.Fatal("ServerConfigFromEntry returned ok=false")
	}
	if cfg.StdioFraming != "line" {
		t.Fatalf("StdioFraming = %q", cfg.StdioFraming)
	}
	if cfg.Env["TIKTOK_CLIENT_SECRET"] != "${TIKTOK_CLIENT_SECRET}" {
		t.Fatalf("Env = %#v", cfg.Env)
	}
	if len(cfg.Args) != 1 || cfg.Args[0] != "--verbose" {
		t.Fatalf("Args = %#v", cfg.Args)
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
