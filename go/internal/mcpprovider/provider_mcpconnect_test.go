// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpprovider

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

func TestCompileShowsPluginMCPViaMCPConnectOnlyAndDedupesManualRuntime(t *testing.T) {
	root := t.TempDir()
	pluginDir := filepath.Join(root, "plugins", "demo")
	writeProviderTestPlugin(t, pluginDir, true)

	mgrCfg := pluginpkg.NewManagerConfig(root)
	mgrCfg.ExternalDirs = []string{filepath.Dir(pluginDir)}
	mgrCfg.EnabledPlugins["demo@external"] = true
	mgr := pluginpkg.NewPluginManagerWithConfig(mgrCfg)
	_, failures := mgr.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("DiscoverConfigured failures = %+v", failures)
	}
	registry := mcpconnect.NewRegistry(filepath.Join(root, "clients.json"))
	mgr.SetMCPConnectRegistry(registry)
	if _, err := mcpconnect.ImportPluginMCPServers(registry, providerTestImports(mgr.MCPDescriptorImports())); err != nil {
		t.Fatalf("ImportPluginMCPServers: %v", err)
	}

	cfg := config.RuntimeConfig{}
	cfg.FeatureConfig.Mcp = config.McpConfigCollection{Servers: map[string]config.ScopedMcpServerConfig{
		"tastecode-plugin-demo-external-remote": {Config: config.McpRemoteServerConfig{URL: "https://manual-duplicate.example.test/mcp"}},
	}}
	response := Compile(CompileInput{PluginManager: mgr, RuntimeConfig: cfg})

	if len(response.Providers) != 1 {
		t.Fatalf("providers len = %d: %+v", len(response.Providers), response.Providers)
	}
	provider := response.Providers[0]
	if provider.Origin != OriginMCPConnect || provider.ID != "tastecode-plugin-demo-external-remote" {
		t.Fatalf("provider should come from MCP Connect only: %+v", provider)
	}
	if provider.PluginID != "demo@external" || provider.DeclaredName != "remote" || provider.RuntimeName != "tastecode-plugin-demo-external-remote" {
		t.Fatalf("provider missing plugin metadata: %+v", provider)
	}
	if provider.Transport != "http" || provider.Status == StatusDisabled {
		t.Fatalf("unexpected provider transport/status: %+v", provider)
	}
}

func TestCompileMarksDisabledPluginMCPConnectProviderDisabled(t *testing.T) {
	root := t.TempDir()
	pluginDir := filepath.Join(root, "plugins", "demo")
	writeProviderTestPlugin(t, pluginDir, false)

	mgrCfg := pluginpkg.NewManagerConfig(root)
	mgrCfg.ExternalDirs = []string{filepath.Dir(pluginDir)}
	mgrCfg.EnabledPlugins["demo@external"] = false
	mgr := pluginpkg.NewPluginManagerWithConfig(mgrCfg)
	_, failures := mgr.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("DiscoverConfigured failures = %+v", failures)
	}
	registry := mcpconnect.NewRegistry(filepath.Join(root, "clients.json"))
	mgr.SetMCPConnectRegistry(registry)
	if _, err := mcpconnect.ImportPluginMCPServers(registry, providerTestImports(mgr.MCPDescriptorImports())); err != nil {
		t.Fatalf("ImportPluginMCPServers: %v", err)
	}

	response := Compile(CompileInput{PluginManager: mgr})
	if len(response.Providers) != 1 {
		t.Fatalf("providers len = %d: %+v", len(response.Providers), response.Providers)
	}
	if response.Providers[0].Status != StatusDisabled || response.Providers[0].Active {
		t.Fatalf("disabled plugin MCP provider = %+v", response.Providers[0])
	}
}

func writeProviderTestPlugin(t *testing.T, dir string, defaultEnabled bool) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "name": "demo",
  "version": "1.0.0",
  "defaultEnabled": ` + boolString(defaultEnabled) + `,
  "mcpServers": {
    "remote": {"transport": "http", "url": "https://plugin.example.test/mcp", "smokeTests": [{"name":"list tools","tool":"__list_tools","expect":{"success":true}}]}
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
}

func providerTestImports(imports []pluginpkg.MCPDescriptorImport) []mcpconnect.PluginMCPImport {
	converted := make([]mcpconnect.PluginMCPImport, 0, len(imports))
	for _, in := range imports {
		converted = append(converted, mcpconnect.PluginMCPImport{
			PluginID:     in.PluginID,
			PluginName:   in.PluginName,
			DeclaredName: in.DeclaredName,
			ModuleRoot:   in.ModuleRoot,
			SourceURL:    in.SourceURL,
			ServerConfig: in.ServerConfig,
			AuthStatus:   in.AuthStatus,
			Active:       in.Active,
		})
	}
	return converted
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
