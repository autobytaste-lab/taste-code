// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
)

// TestBundledPronunciationMCPPluginManifestDiscovers verifies the bundled pronunciation MCP
// plugin is discoverable and exposes the expected stdio MCP server contract.
func TestBundledPronunciationMCPPluginManifestDiscovers(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	pluginsRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "plugins"))
	cfg := NewManagerConfig(t.TempDir())
	cfg.BundledRoot = pluginsRoot
	pm := NewPluginManagerWithConfig(cfg)
	_, failures := pm.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}

	registered, err := pm.Get("pronunciation-mcp@bundled")
	if err != nil {
		t.Fatalf("pronunciation-mcp@bundled was not discovered: %v", err)
	}
	plugin, ok := registered.(*RegisteredPlugin)
	if !ok {
		t.Fatalf("discovered plugin type = %T, want *RegisteredPlugin", registered)
	}
	if plugin.Active {
		t.Fatal("pronunciation-mcp should be disabled by default until explicitly enabled/configured")
	}
	if plugin.Metadata.Name != "Pronunciation MCP" {
		t.Fatalf("display name = %q", plugin.Metadata.Name)
	}
	server, ok := plugin.McpServers["pronunciation"]
	if !ok {
		t.Fatalf("pronunciation MCP server missing: %+v", plugin.McpServers)
	}
	if server.Transport != "stdio" || server.Command != "./bin/pronunciation-mcp" || server.StdioFraming != "line" {
		t.Fatalf("unexpected pronunciation server contract: %+v", server)
	}
	if got := server.Env["PRONUNCIATION_MODEL_URL"].Value; got != DefaultPronunciationModelURLForTest {
		t.Fatalf("PRONUNCIATION_MODEL_URL = %q", got)
	}
	if token := server.Env["HF_API_TOKEN"]; !token.Secret || token.Required {
		t.Fatalf("HF_API_TOKEN env spec = %+v, want optional secret", token)
	}
	if len(server.SmokeTests) == 0 || server.SmokeTests[0].Tool != "pronunciation_status" {
		t.Fatalf("unexpected smoke tests: %+v", server.SmokeTests)
	}
	if len(server.Tools) != 2 || server.Tools[0].Name != "pronunciation_status" || server.Tools[1].Name != "pronunciation_check" {
		t.Fatalf("unexpected declared tools: %+v", server.Tools)
	}
}

const DefaultPronunciationModelURLForTest = "http://127.0.0.1:18765/transcribe"

// TestPluginRegistry_AddAndGet verifies the behavior covered by plugin registry add and get.
func TestPluginRegistry_AddAndGet(t *testing.T) {
	reg := NewPluginRegistry()

	p := &RegisteredPlugin{
		Metadata: PluginMetadata{ID: "test@builtin", Name: "Test"},
		Active:   true,
	}

	if err := reg.Add(p); err != nil {
		t.Fatalf("Add failed: %v", err)
	}

	got, ok := reg.Get("test@builtin")
	if !ok {
		t.Fatal("plugin not found")
	}
	if got.Metadata.Name != "Test" {
		t.Errorf("expected Test, got %s", got.Metadata.Name)
	}

	// Duplicate should fail
	if err := reg.Add(p); err == nil {
		t.Error("expected error for duplicate plugin")
	}
}

// TestPluginRegistry_Remove verifies the behavior covered by plugin registry remove.
func TestPluginRegistry_Remove(t *testing.T) {
	reg := NewPluginRegistry()
	p := &RegisteredPlugin{Metadata: PluginMetadata{ID: "remove-me"}}
	if err := reg.Add(p); err != nil {
		t.Fatal(err)
	}

	reg.Remove("remove-me")
	if _, ok := reg.Get("remove-me"); ok {
		t.Error("plugin should be removed")
	}
}

// TestPluginRegistry_EnabledPlugins verifies the behavior covered by plugin registry enabled plugins.
func TestPluginRegistry_EnabledPlugins(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "a"}, Active: true})
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "b"}, Active: false})
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "c"}, Active: true})

	enabled := reg.EnabledPlugins()
	if len(enabled) != 2 {
		t.Errorf("expected 2 enabled, got %d", len(enabled))
	}
}

// TestPluginRegistry_AggregatedHooks verifies the behavior covered by plugin registry
// aggregated hooks.
func TestPluginRegistry_AggregatedHooks(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Add(&RegisteredPlugin{
		Metadata: PluginMetadata{ID: "p1"}, Active: true,
		Hooks: PluginHooks{PreToolUse: []string{"hook1"}},
	})
	reg.Add(&RegisteredPlugin{
		Metadata: PluginMetadata{ID: "p2"}, Active: false,
		Hooks: PluginHooks{PostToolUse: []string{"hook2"}},
	})

	hooks, err := reg.AggregatedHooks()
	if err != nil {
		t.Fatal(err)
	}
	if len(hooks.PreToolUse) != 1 || hooks.PostToolUse != nil {
		t.Error("disabled plugin hooks should not be aggregated")
	}
}

// TestPluginRegistry_ToolConflict verifies the behavior covered by plugin registry tool conflict.
func TestPluginRegistry_ToolConflict(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Add(&RegisteredPlugin{
		Metadata: PluginMetadata{ID: "p1"}, Active: true,
		Tools: []*PluginTool{{Name: "tool-a", PluginID: "p1"}},
	})

	err := reg.Add(&RegisteredPlugin{
		Metadata: PluginMetadata{ID: "p2"}, Active: true,
		Tools: []*PluginTool{{Name: "tool-a", PluginID: "p2"}},
	})
	if err == nil {
		t.Error("expected tool conflict error")
	}
}

// TestPluginToolFailureIncludesStdoutWhenStderrEmpty verifies the behavior covered by plugin
// tool failure includes stdout when stderr empty.
func TestPluginToolFailureIncludesStdoutWhenStderrEmpty(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "tool.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '{\"ok\":false,\"error\":\"unknown action: map\"}'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	tool := &PluginTool{
		PluginID:   "gsd@bundled",
		PluginName: "gsd",
		Name:       "gsd",
		Command:    script,
		Root:       dir,
	}
	_, err := tool.ExecuteJSONWithWorkspace(`{"action":"map"}`, t.TempDir())
	if err == nil {
		t.Fatal("expected plugin failure")
	}
	if !strings.Contains(err.Error(), "unknown action: map") {
		t.Fatalf("expected stdout JSON error in failure message, got %v", err)
	}
}

// TestValidatePluginMcpServersAllowsRequiredLiteralNonSecrets verifies the behavior covered by
// validate plugin mcp servers allows required literal non secrets.
func TestValidatePluginMcpServersAllowsRequiredLiteralNonSecrets(t *testing.T) {
	servers := map[string]PluginMcpServerSpec{
		"tiktok": {
			Transport: "stdio",
			Command:   "node",
			Env: map[string]PluginMcpSecretSpec{
				"TIKTOK_CLIENT_KEY": {
					Required: true,
					Secret:   false,
					Value:    "${TIKTOK_CLIENT_KEY:-default-client-key}",
				},
			},
			SmokeTests: []PluginMcpSmokeTestSpec{{Name: "status", Tool: "tiktok_token_status"}},
		},
	}

	if err := ValidatePluginMcpServers("tiktok@bundled", servers); err != nil {
		t.Fatalf("ValidatePluginMcpServers rejected required literal non-secret env: %v", err)
	}
}

// TestValidatePluginMcpServersRejectsRequiredLiteralNonSecretsWithoutValue verifies the
// behavior covered by validate plugin mcp servers rejects required literal non secrets without
// value.
func TestValidatePluginMcpServersRejectsRequiredLiteralNonSecretsWithoutValue(t *testing.T) {
	servers := map[string]PluginMcpServerSpec{
		"demo": {
			Transport: "stdio",
			Command:   "node",
			Env: map[string]PluginMcpSecretSpec{
				"DEMO_REQUIRED": {Required: true, Secret: false},
			},
			SmokeTests: []PluginMcpSmokeTestSpec{{Name: "status", Tool: "demo_status"}},
		},
	}

	err := ValidatePluginMcpServers("demo@bundled", servers)
	if err == nil {
		t.Fatal("expected required non-secret env without value to be rejected")
	}
	if !strings.Contains(err.Error(), "required non-secret entries must include a value") {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

// TestMCPServerConfigFromPluginSpecKeepsSecretEnvInEnvironment verifies secret MCP env
// entries are forwarded as environment references so the launched plugin process can inherit
// TIKTOK_CLIENT_KEY/TIKTOK_CLIENT_SECRET without embedding values in plugin manifests.
func TestMCPServerConfigFromPluginSpecKeepsSecretEnvInEnvironment(t *testing.T) {
	cfg := MCPServerConfigFromPluginSpec("tiktok", PluginMcpServerSpec{
		Transport: "stdio",
		Command:   "./bin/tiktok-mcp",
		Env: map[string]PluginMcpSecretSpec{
			"TIKTOK_CLIENT_KEY":    {Required: true, Secret: false, Value: "${TIKTOK_CLIENT_KEY}"},
			"TIKTOK_CLIENT_SECRET": {Required: true, Secret: true, Scope: "user"},
		},
	})

	if got := cfg.Env["TIKTOK_CLIENT_KEY"]; got != "${TIKTOK_CLIENT_KEY}" {
		t.Fatalf("TIKTOK_CLIENT_KEY env = %q, want ${TIKTOK_CLIENT_KEY}", got)
	}
	if got := cfg.Env["TIKTOK_CLIENT_SECRET"]; got != "${TIKTOK_CLIENT_SECRET}" {
		t.Fatalf("TIKTOK_CLIENT_SECRET env = %q, want ${TIKTOK_CLIENT_SECRET}", got)
	}
}

// TestPluginManagerMCPDescriptorImportsExposeDescriptors verifies descriptor export for MCP Connect.
func TestPluginManagerMCPDescriptorImportsExposeDescriptors(t *testing.T) {
	dir := t.TempDir()
	pm := NewPluginManager()
	if err := pm.Register(&RegisteredPlugin{
		Metadata: PluginMetadata{ID: "demo@bundled", Name: "Demo", Root: dir, Source: "builtin://demo"},
		Active:   false,
		State:    PluginStateValidated,
		McpServers: map[string]PluginMcpServerSpec{
			"stdio": {
				Transport:    "stdio",
				Command:      "./bin/demo-mcp",
				Args:         []string{"--stdio"},
				StdioFraming: "line",
				Env: map[string]PluginMcpSecretSpec{
					"CODEGRAPH_DATA_DIR": {Value: "${PLUGIN_DIR}/data"},
					"DEMO_TOKEN":         {Required: true, Secret: true},
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	imports := pm.MCPDescriptorImports()
	if len(imports) != 1 {
		t.Fatalf("len(imports) = %d", len(imports))
	}
	imp := imports[0]
	if imp.PluginID != "demo@bundled" || imp.PluginName != "Demo" || imp.DeclaredName != "stdio" || imp.ModuleRoot != dir || imp.SourceURL != "builtin://demo" {
		t.Fatalf("unexpected import metadata: %+v", imp)
	}
	if imp.Active {
		t.Fatalf("inactive plugin should export inactive descriptor")
	}
	if imp.ServerConfig["command"] != "./bin/demo-mcp" {
		t.Fatalf("descriptor command should not be resolved, got %#v", imp.ServerConfig["command"])
	}
	if imp.ServerConfig["stdio_framing"] != "line" {
		t.Fatalf("descriptor stdio_framing = %#v, want line", imp.ServerConfig["stdio_framing"])
	}
	env, ok := imp.ServerConfig["env"].(map[string]string)
	if !ok {
		t.Fatalf("descriptor env = %#v, want string map", imp.ServerConfig["env"])
	}
	if got := env["CODEGRAPH_DATA_DIR"]; got != filepath.Join(dir, "data") {
		t.Fatalf("CODEGRAPH_DATA_DIR = %q, want plugin data folder", got)
	}
	if got := env["DEMO_TOKEN"]; got != "${DEMO_TOKEN}" {
		t.Fatalf("DEMO_TOKEN = %q, want env reference", got)
	}
	if imp.AuthStatus != "requires credentials: DEMO_TOKEN" {
		t.Fatalf("AuthStatus = %q", imp.AuthStatus)
	}
}

// TestPluginManagerEnabledMCPServerConfigsResolvePluginRelativePaths verifies the behavior
// covered by plugin manager enabled mcp server configs resolve plugin relative paths.
func TestPluginManagerEnabledMCPServerConfigsResolvePluginRelativePaths(t *testing.T) {
	dir := t.TempDir()
	toolsDir := filepath.Join(dir, "tools")
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	serverScript := filepath.Join(toolsDir, "server.sh")
	helperScript := filepath.Join(toolsDir, "headers-helper.sh")
	if err := os.WriteFile(serverScript, []byte("#!/bin/sh\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helperScript, []byte("#!/bin/sh\nprintf '{\"Authorization\":\"Bearer x\"}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	pm := NewPluginManager()
	if err := pm.Register(&RegisteredPlugin{
		Metadata: PluginMetadata{ID: "demo@bundled", Name: "Demo", Root: dir},
		Active:   true,
		State:    PluginStateValidated,
		McpServers: map[string]PluginMcpServerSpec{
			"stdio": {
				Transport:    "stdio",
				Command:      "./tools/server.sh",
				StdioFraming: "line",
			},
			"remote": {
				Transport:     "http",
				URL:           "https://example.test/mcp",
				HeadersHelper: "./tools/headers-helper.sh --json",
			},
			"path": {
				Transport: "stdio",
				Command:   "npx",
				Args:      []string{"-y", "@example/server"},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	configs := pm.EnabledMCPServerConfigs()
	byName := map[string]string{}
	for _, cfg := range configs {
		byName[cfg.Name] = cfg.Command
		if strings.Contains(cfg.Name, "stdio") && cfg.StdioFraming != "line" {
			t.Fatalf("stdio framing = %q, want line", cfg.StdioFraming)
		}
		if strings.Contains(cfg.Name, "remote") {
			wantHelperPrefix := helperScript
			if !strings.HasPrefix(cfg.HeadersHelper, wantHelperPrefix) || !strings.HasSuffix(cfg.HeadersHelper, " --json") {
				t.Fatalf("headers helper = %q, want absolute helper with args", cfg.HeadersHelper)
			}
		}
	}
	if got := byName[PluginMcpRuntimeServerName("demo@bundled", "stdio")]; got != serverScript {
		t.Fatalf("stdio command = %q, want %q", got, serverScript)
	}
	if got := byName[PluginMcpRuntimeServerName("demo@bundled", "path")]; got != "npx" {
		t.Fatalf("PATH command = %q, want npx", got)
	}
}

func TestPluginManagerBundledDiscoveryUsesManagedBinRoot(t *testing.T) {
	dir := t.TempDir()
	bundledRoot := filepath.Join(dir, "bundled")
	pluginRoot := filepath.Join(bundledRoot, "AutoByTaste")
	binDir := filepath.Join(pluginRoot, "bin", PluginCommandPlatform())
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "AutoByTaste-tool"), []byte("#!/bin/sh\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{
		"name":"AutoByTaste",
		"version":"1.0.0",
		"description":"demo",
		"defaultEnabled":true,
		"permissions":["read","write","execute"],
		"tools":[{"name":"AutoByTaste","description":"tool","inputSchema":{"type":"object"},"command":"./bin/${platform}/AutoByTaste-tool","requiredPermission":"workspace-write"}],
		"mcpServers":{"skills":{"transport":"stdio","command":"./bin/${platform}/AutoByTaste-tool","smokeTests":[{"name":"status","tool":"AutoByTaste_status","expect":{"success":true}}]}}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	managedBinRoot := filepath.Join(dir, ".tastecode", "bin")
	sourceToolPath := filepath.Join(pluginRoot, "bin", PluginCommandPlatform(), "AutoByTaste-tool")
	pm := NewPluginManagerWithConfig(&ManagerConfig{
		ConfigHome:     filepath.Join(dir, ".tastecode"),
		BundledRoot:    bundledRoot,
		BinRoot:        managedBinRoot,
		EnabledPlugins: map[string]bool{},
	})
	discovered, failures := pm.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("unexpected failures: %+v", failures)
	}
	if len(discovered) != 1 || len(discovered[0].Tools) != 1 {
		t.Fatalf("unexpected discovery: %+v", discovered)
	}

	// When the managed binary does not exist, fall back to source path.
	got := discovered[0].Tools[0].Command
	if got != sourceToolPath {
		t.Fatalf("uninstalled bundled tool command = %q, want source path %q", got, sourceToolPath)
	}

	// After copying the managed binary into BinRoot, a fresh discovery should prefer it.
	if err := os.MkdirAll(managedBinRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(filepath.Join(binDir, "AutoByTaste-tool"), filepath.Join(managedBinRoot, "AutoByTaste-tool")); err != nil {
		t.Fatal(err)
	}

	managedToolPath := filepath.Join(managedBinRoot, "AutoByTaste-tool")
	pm2 := NewPluginManagerWithConfig(&ManagerConfig{
		ConfigHome:     filepath.Join(dir, ".tastecode"),
		BundledRoot:    bundledRoot,
		BinRoot:        managedBinRoot,
		EnabledPlugins: map[string]bool{},
	})
	discovered2, failures2 := pm2.DiscoverConfigured()
	if len(failures2) != 0 {
		t.Fatalf("unexpected failures on re-discovery: %+v", failures2)
	}
	if len(discovered2) != 1 || len(discovered2[0].Tools) != 1 {
		t.Fatalf("unexpected discovery after install: %+v", discovered2)
	}

	got2 := discovered2[0].Tools[0].Command
	if got2 != managedToolPath {
		t.Fatalf("installed bundled tool command = %q, want managed binary %q", got2, managedToolPath)
	}

	configs := pm2.EnabledMCPServerConfigs()
	if len(configs) != 1 || configs[0].Command != managedToolPath {
		t.Fatalf("bundled MCP command = %+v, want %q", configs, managedToolPath)
	}
}

func TestPluginManagerBundledAutoByTasteUsesLegacySourceBinaryNames(t *testing.T) {
	dir := t.TempDir()
	bundledRoot := filepath.Join(dir, "bundled")
	pluginRoot := filepath.Join(bundledRoot, "AutoByTaste")
	binDir := filepath.Join(pluginRoot, "bin", PluginCommandPlatform())
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyToolPath := filepath.Join(binDir, "superpower-tool")
	legacyMCPPath := filepath.Join(binDir, "tastecode-superpower-skills-mcp")
	if err := os.WriteFile(legacyToolPath, []byte("#!/bin/sh\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyMCPPath, []byte("#!/bin/sh\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{
		"name":"AutoByTaste",
		"version":"1.0.0",
		"description":"demo",
		"defaultEnabled":true,
		"permissions":["read","write","execute"],
		"tools":[{"name":"AutoByTaste","description":"tool","inputSchema":{"type":"object"},"command":"./bin/${platform}/AutoByTaste-tool","requiredPermission":"workspace-write"}],
		"mcpServers":{"skills":{"transport":"stdio","command":"./bin/${platform}/tastecode-AutoByTaste-skills-mcp","smokeTests":[{"name":"status","tool":"AutoByTaste_status","expect":{"success":true}}]}}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	pm := NewPluginManagerWithConfig(&ManagerConfig{
		ConfigHome:     filepath.Join(dir, ".tastecode"),
		BundledRoot:    bundledRoot,
		BinRoot:        filepath.Join(dir, ".tastecode", "bin"),
		EnabledPlugins: map[string]bool{},
	})
	discovered, failures := pm.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("unexpected failures: %+v", failures)
	}
	if len(discovered) != 1 || len(discovered[0].Tools) != 1 {
		t.Fatalf("unexpected discovery: %+v", discovered)
	}
	if got := discovered[0].Tools[0].Command; got != legacyToolPath {
		t.Fatalf("tool command = %q, want legacy source path %q", got, legacyToolPath)
	}
	configs := pm.EnabledMCPServerConfigs()
	if len(configs) != 1 || configs[0].Command != legacyMCPPath {
		t.Fatalf("bundled MCP command = %+v, want %q", configs, legacyMCPPath)
	}
}

// TestFindManifestPath verifies the behavior covered by find manifest path.
func TestFindManifestPath(t *testing.T) {
	dir := t.TempDir()

	// Direct plugin.json
	os.WriteFile(filepath.Join(dir, "plugin.json"), []byte("{}"), 0644)
	if got := findManifestPath(dir); got != filepath.Join(dir, "plugin.json") {
		t.Errorf("expected direct path, got %s", got)
	}

	// .claude-plugin/plugin.json
	os.Remove(filepath.Join(dir, "plugin.json"))
	os.MkdirAll(filepath.Join(dir, ".claude-plugin"), 0755)
	os.WriteFile(filepath.Join(dir, ".claude-plugin", "plugin.json"), []byte("{}"), 0644)
	if got := findManifestPath(dir); got != filepath.Join(dir, ".claude-plugin", "plugin.json") {
		t.Errorf("expected packaged path, got %s", got)
	}

	// No manifest
	os.Remove(filepath.Join(dir, ".claude-plugin", "plugin.json"))
	os.RemoveAll(filepath.Join(dir, ".claude-plugin"))
	if got := findManifestPath(dir); got != "" {
		t.Error("expected empty string for no manifest")
	}
}

// TestPluginTool_Execute verifies the behavior covered by plugin tool execute.
func TestPluginTool_Execute(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "echo.sh")
	os.WriteFile(script, []byte("#!/bin/sh\ncat\n"), 0755)

	tool := &PluginTool{
		PluginID:   "test",
		PluginName: "Test",
		Name:       "echo-tool",
		Command:    script,
	}

	result, err := tool.Execute(map[string]interface{}{"msg": "hello"})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	// Tool sends JSON to stdin via cat, so output is the raw JSON string
	if result == "" {
		t.Error("expected non-empty output")
	}
}

// TestPluginLoadFailure_Error verifies the behavior covered by plugin load failure error.
func TestPluginLoadFailure_Error(t *testing.T) {
	f := &PluginLoadFailure{
		PluginRoot: "/tmp/plugin",
		Kind:       External,
		Source:     "external",
		Err:        os.ErrNotExist,
	}
	msg := f.Error()
	if msg == "" {
		t.Error("expected non-empty error message")
	}
}

// TestPluginManifest_RightSidebarActionExecution verifies the behavior covered by plugin
// manifest right sidebar action execution.
func TestPluginManifest_RightSidebarActionExecution(t *testing.T) {
	var manifest PluginManifest
	data := []byte(`{
		"name": "github",
		"version": "0.1.0",
		"ui": {
			"rightSidebarTabs": [
				{
					"id": "github",
					"title": "GitHub",
					"renderer": "workflowPanel",
					"tool": "github",
					"actions": [
						{
							"id": "issue-plan",
							"label": "Issue Plan",
							"action": "issue_plan",
							"execution": "assistant_workflow",
							"primary": true
						},
						{
							"id": "status",
							"label": "Status",
							"action": "status",
							"execution": "direct"
						}
					]
				}
			]
		}
	}`)
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	actions := manifest.UI.RightSidebarTabs[0].Actions
	if got := actions[0].Execution; got != "assistant_workflow" {
		t.Fatalf("issue plan execution = %q, want assistant_workflow", got)
	}
	if got := actions[1].Execution; got != "direct" {
		t.Fatalf("status execution = %q, want direct", got)
	}
}

// TestBundledGitHubManifest_RightSidebarActionExecution verifies the behavior covered by
// bundled git hub manifest right sidebar action execution.
func TestBundledGitHubManifest_RightSidebarActionExecution(t *testing.T) {
	manifestPath := filepath.Join("..", "..", "plugins", "github", "plugin.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("bundled GitHub plugin fixture not present: %s", manifestPath)
		}
		t.Fatalf("read github plugin manifest: %v", err)
	}
	var manifest PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("unmarshal github plugin manifest: %v", err)
	}
	if len(manifest.UI.RightSidebarTabs) != 1 {
		t.Fatalf("right sidebar tab count = %d, want 1", len(manifest.UI.RightSidebarTabs))
	}
	actions := map[string]string{}
	for _, action := range manifest.UI.RightSidebarTabs[0].Actions {
		actions[action.Action] = action.Execution
	}
	want := map[string]string{
		"issue_plan":    "assistant_workflow",
		"pr_review":     "assistant_workflow",
		"release_notes": "assistant_workflow",
		"mcp_setup":     "direct",
		"status":        "direct",
	}
	for action, execution := range want {
		if got := actions[action]; got != execution {
			t.Fatalf("github action %s execution = %q, want %q", action, got, execution)
		}
	}
	server := manifest.McpServers["github"]
	if server.ToolsetsHeader != "X-MCP-Toolsets" {
		t.Fatalf("github toolsets header = %q, want X-MCP-Toolsets", server.ToolsetsHeader)
	}
	if server.LockdownHeader != "X-MCP-Lockdown" {
		t.Fatalf("github lockdown header = %q, want X-MCP-Lockdown", server.LockdownHeader)
	}
	if len(server.DefaultToolsets) != 5 || server.DefaultToolsets[0] != "context" || server.DefaultToolsets[1] != "repos" {
		t.Fatalf("unexpected github default toolsets: %+v", server.DefaultToolsets)
	}
	toolsets := map[string]PluginMcpToolsetSpec{}
	for _, toolset := range server.Toolsets {
		toolsets[toolset.Name] = toolset
	}
	for _, name := range []string{"all", "context", "repos", "issues", "pull_requests", "copilot_spaces", "github_support_docs_search"} {
		if _, ok := toolsets[name]; !ok {
			t.Fatalf("github MCP toolset %q missing from manifest metadata", name)
		}
	}
	if toolsets["github_support_docs_search"].Availability != "remote_only" {
		t.Fatalf("github_support_docs_search availability = %q, want remote_only", toolsets["github_support_docs_search"].Availability)
	}
}

// TestPluginManifest_Validation verifies the behavior covered by plugin manifest validation.
func TestPluginManifest_Validation(t *testing.T) {
	cfg := NewManagerConfig("")

	// Empty name should fail — write into a subdirectory
	dir1 := t.TempDir()
	subdir1 := filepath.Join(dir1, "bad-plugin")
	os.MkdirAll(subdir1, 0755)
	manifestPath := filepath.Join(subdir1, "plugin.json")
	os.WriteFile(manifestPath, []byte(`{"version":"1.0"}`), 0644)
	mgr := NewPluginManagerWithConfig(cfg)
	plugins, failures := mgr.discoverDirectory(dir1, Builtin)
	if len(plugins) != 0 || len(failures) == 0 {
		t.Error("empty name should cause failure")
	}

	// Valid manifest — write into a subdirectory
	dir2 := t.TempDir()
	subdir2 := filepath.Join(dir2, "good-plugin")
	os.MkdirAll(subdir2, 0755)
	manifestPath = filepath.Join(subdir2, "plugin.json")
	os.WriteFile(manifestPath, []byte(`{"name":"valid","version":"1.0"}`), 0644)
	mgr2 := NewPluginManagerWithConfig(cfg)
	plugins, failures = mgr2.discoverDirectory(dir2, Builtin)
	if len(plugins) != 1 {
		t.Errorf("expected 1 plugin, got %d (failures: %v)", len(plugins), failures)
	}
	if plugins[0].Metadata.Name != "valid" {
		t.Errorf("expected 'valid', got '%s'", plugins[0].Metadata.Name)
	}

	// Invalid JSON should fail — write into a subdirectory
	dir3 := t.TempDir()
	subdir3 := filepath.Join(dir3, "bad-json")
	os.MkdirAll(subdir3, 0755)
	manifestPath = filepath.Join(subdir3, "plugin.json")
	os.WriteFile(manifestPath, []byte(`{invalid}`), 0644)
	mgr3 := NewPluginManagerWithConfig(cfg)
	plugins, failures = mgr3.discoverDirectory(dir3, Builtin)
	if len(plugins) != 0 || len(failures) == 0 {
		t.Error("invalid JSON should cause failure")
	}
}

// TestPluginManagerDiscoversRustStyleManifestAndEnabledTools verifies the behavior covered by
// plugin manager discovers rust style manifest and enabled tools.
func TestPluginManagerDiscoversRustStyleManifestAndEnabledTools(t *testing.T) {
	root := t.TempDir()
	externalDir := filepath.Join(root, "external")
	pluginRoot := filepath.Join(externalDir, "demo")
	toolsDir := filepath.Join(pluginRoot, "tools")
	if err := os.MkdirAll(toolsDir, 0755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(toolsDir, "echo.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s' \"$CLAWD_PLUGIN_ID:$CLAWD_TOOL_NAME:$(cat)\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "name": "demo",
  "version": "1.2.3",
  "description": "demo plugin",
  "defaultEnabled": true,
  "tools": [{
    "name": "demo_echo",
    "description": "Echoes JSON",
    "inputSchema": {"type":"object","properties":{"message":{"type":"string"}}},
    "command": "./tools/echo.sh",
    "requiredPermission": "workspace-write"
  }]
}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := NewManagerConfig(root)
	cfg.ExternalDirs = []string{externalDir}
	cfg.EnabledPlugins["demo@external"] = true
	mgr := NewPluginManagerWithConfig(cfg)
	plugins, failures := mgr.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("unexpected failures: %v", failures)
	}
	if len(plugins) != 1 || plugins[0].Metadata.ID != "demo@external" {
		t.Fatalf("unexpected plugins: %#v", plugins)
	}
	tools := mgr.EnabledTools()
	if len(tools) != 1 || tools[0].Name != "demo_echo" || tools[0].Permission != WorkspaceWrite {
		t.Fatalf("unexpected tools: %#v", tools)
	}
	out, err := tools[0].ExecuteJSON(`{"message":"hello"}`)
	if err != nil {
		t.Fatalf("execute plugin tool: %v", err)
	}
	if !strings.Contains(out, `demo@external:demo_echo:{"message":"hello"}`) {
		t.Fatalf("unexpected plugin output: %s", out)
	}
}

// TestPluginManagerEnabledMCPServerConfigsOnlyIncludesEnabledPlugins verifies the behavior
// covered by plugin manager enabled mcp server configs only includes enabled plugins.
func TestPluginManagerEnabledMCPServerConfigsOnlyIncludesEnabledPlugins(t *testing.T) {
	root := t.TempDir()
	externalDir := filepath.Join(root, "external")
	enabledRoot := filepath.Join(externalDir, "enabled")
	disabledRoot := filepath.Join(externalDir, "disabled")
	for _, dir := range []string{enabledRoot, disabledRoot} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	enabledManifest := `{
  "name": "enabled",
  "version": "1.0.0",
  "defaultEnabled": true,
  "mcpServers": {
    "remote": {
      "transport": "http",
      "url": "https://enabled.example.test/mcp",
      "smokeTests": [{"name":"list tools","tool":"__list_tools","expect":{"success":true}}],
      "headersHelper": "printf '{\"Authorization\":\"Bearer test\"}'"
    }
  }
}`
	disabledManifest := `{
  "name": "disabled",
  "version": "1.0.0",
  "defaultEnabled": true,
  "mcpServers": {
    "remote": {
      "transport": "http",
      "url": "https://disabled.example.test/mcp",
      "smokeTests": [{"name":"list tools","tool":"__list_tools","expect":{"success":true}}]
    }
  }
}`
	if err := os.WriteFile(filepath.Join(enabledRoot, "plugin.json"), []byte(enabledManifest), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(disabledRoot, "plugin.json"), []byte(disabledManifest), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := NewManagerConfig(root)
	cfg.ExternalDirs = []string{externalDir}
	cfg.EnabledPlugins["enabled@external"] = true
	cfg.EnabledPlugins["disabled@external"] = false
	mgr := NewPluginManagerWithConfig(cfg)
	_, failures := mgr.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("unexpected failures: %v", failures)
	}

	configs := mgr.EnabledMCPServerConfigs()
	if len(configs) != 1 {
		t.Fatalf("configs len = %d, want 1: %+v", len(configs), configs)
	}
	if configs[0].Name != "enabled_external__remote" {
		t.Fatalf("config name = %q, want enabled_external__remote", configs[0].Name)
	}
	if configs[0].Transport != "http" || configs[0].URL != "https://enabled.example.test/mcp" {
		t.Fatalf("unexpected enabled MCP config: %+v", configs[0])
	}
	if configs[0].HeadersHelper == "" {
		t.Fatalf("headers helper should be preserved: %+v", configs[0])
	}

	if _, err := mgr.Disable("enabled"); err != nil {
		t.Fatalf("disable plugin by name: %v", err)
	}
	if configs := mgr.EnabledMCPServerConfigs(); len(configs) != 0 {
		t.Fatalf("disabled plugin MCP configs should be hidden, got %+v", configs)
	}
}

// TestPluginManagerExternalDefaultsDisabled verifies the behavior covered by plugin manager
// external defaults disabled.
func TestPluginManagerExternalDefaultsDisabled(t *testing.T) {
	root := t.TempDir()
	externalDir := filepath.Join(root, "external")
	pluginRoot := filepath.Join(externalDir, "disabled")
	if err := os.MkdirAll(pluginRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"disabled","version":"1.0.0","defaultEnabled":true,"tools":[{"name":"disabled_tool","description":"x","inputSchema":{"type":"object"},"command":"echo"}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := NewManagerConfig(root)
	cfg.ExternalDirs = []string{externalDir}
	mgr := NewPluginManagerWithConfig(cfg)
	_, failures := mgr.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("unexpected failures: %v", failures)
	}
	if len(mgr.EnabledTools()) != 0 {
		t.Fatalf("external plugins should default disabled until enabled in config")
	}
	if _, err := mgr.Enable("disabled"); err != nil {
		t.Fatalf("enable plugin by name: %v", err)
	}
	if len(mgr.EnabledTools()) != 1 {
		t.Fatalf("enabled plugin tool should be available")
	}
}

// TestPluginManagerInitializeMarksFailedAndHidesTools verifies the behavior covered by plugin
// manager initialize marks failed and hides tools.
func TestPluginManagerInitializeMarksFailedAndHidesTools(t *testing.T) {
	root := t.TempDir()
	externalDir := filepath.Join(root, "external")
	pluginRoot := filepath.Join(externalDir, "broken")
	toolsDir := filepath.Join(pluginRoot, "tools")
	if err := os.MkdirAll(toolsDir, 0755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(toolsDir, "echo.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat\n"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "name": "broken",
  "version": "1.0.0",
  "description": "broken plugin",
  "lifecycle": {"init": ["printf init failed >&2; exit 1"]},
  "tools": [{
    "name": "broken_tool",
    "description": "hidden after init failure",
    "inputSchema": {"type":"object"},
    "command": "./tools/echo.sh"
  }]
}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := NewManagerConfig(root)
	cfg.ExternalDirs = []string{externalDir}
	cfg.EnabledPlugins["broken@external"] = true
	mgr := NewPluginManagerWithConfig(cfg)
	if _, failures := mgr.DiscoverConfigured(); len(failures) != 0 {
		t.Fatalf("unexpected discovery failures: %v", failures)
	}
	if len(mgr.EnabledTools()) != 1 {
		t.Fatalf("enabled plugin tool should be visible before init")
	}
	err := mgr.Initialize()
	if err == nil || !strings.Contains(err.Error(), "init failed") {
		t.Fatalf("expected init failure, got %v", err)
	}
	if len(mgr.EnabledTools()) != 0 {
		t.Fatalf("failed plugin tools should be hidden")
	}
	health := mgr.Health()
	if len(health) != 1 || health[0].State != PluginStateFailed || !strings.Contains(health[0].LastError, "init failed") {
		t.Fatalf("unexpected plugin health: %#v", health)
	}
}

// TestPluginManagerInitializeHealthyAndCleanupStopped verifies the behavior covered by plugin
// manager initialize healthy and cleanup stopped.
func TestPluginManagerInitializeHealthyAndCleanupStopped(t *testing.T) {
	root := t.TempDir()
	externalDir := filepath.Join(root, "external")
	pluginRoot := filepath.Join(externalDir, "healthy")
	if err := os.MkdirAll(pluginRoot, 0755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(pluginRoot, "marker.txt")
	manifest := fmt.Sprintf(`{
  "name": "healthy",
  "version": "1.0.0",
  "description": "healthy plugin",
  "lifecycle": {
    "init": ["printf init > %s"],
    "shutdown": ["printf shutdown > %s"]
  }
}`, marker, marker)
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := NewManagerConfig(root)
	cfg.ExternalDirs = []string{externalDir}
	cfg.EnabledPlugins["healthy@external"] = true
	mgr := NewPluginManagerWithConfig(cfg)
	mgr.DiscoverConfigured()
	if err := mgr.Initialize(); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	health := mgr.Health()
	if len(health) != 1 || health[0].State != PluginStateHealthy {
		t.Fatalf("expected healthy state, got %#v", health)
	}
	if err := mgr.Cleanup(); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	health = mgr.Health()
	if len(health) != 1 || health[0].State != PluginStateStopped {
		t.Fatalf("expected stopped state, got %#v", health)
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "shutdown" {
		t.Fatalf("shutdown hook should update marker, got %q", data)
	}
}

// TestPluginManagerInstallAndUninstallLocalPlugin verifies the behavior covered by plugin
// manager install and uninstall local plugin.
func TestPluginManagerInstallAndUninstallLocalPlugin(t *testing.T) {
	root := t.TempDir()
	sourceRoot := filepath.Join(root, "source", "demo")
	toolsDir := filepath.Join(sourceRoot, "tools")
	if err := os.MkdirAll(toolsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(toolsDir, "echo.sh"), []byte("#!/bin/sh\ncat\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceRoot, "plugin.json"), []byte(`{"name":"demo","version":"1.0.0","description":"demo","tools":[{"name":"demo_tool","description":"tool","inputSchema":{"type":"object"},"command":"./tools/echo.sh"}]}`), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := NewManagerConfig(root)
	cfg.InstallRoot = filepath.Join(root, "installed")
	mgr := NewPluginManagerWithConfig(cfg)

	installed, err := mgr.InstallFromPath(sourceRoot)
	if err != nil {
		t.Fatalf("InstallFromPath: %v", err)
	}
	if installed.Metadata.ID != "demo@external" {
		t.Fatalf("installed plugin id = %s", installed.Metadata.ID)
	}
	if installed.Active {
		t.Fatalf("installed external plugin should default disabled")
	}
	if _, err := os.Stat(filepath.Join(cfg.InstallRoot, "demo", "plugin.json")); err != nil {
		t.Fatalf("expected plugin copied to install root: %v", err)
	}
	if _, err := mgr.InstallFromPath(sourceRoot); err == nil {
		t.Fatalf("duplicate install should fail")
	}

	removed, err := mgr.Uninstall("demo")
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if removed.Metadata.ID != "demo@external" {
		t.Fatalf("removed plugin id = %s", removed.Metadata.ID)
	}
	if _, err := os.Stat(filepath.Join(cfg.InstallRoot, "demo")); !os.IsNotExist(err) {
		t.Fatalf("expected installed plugin directory removed, err=%v", err)
	}
	if _, err := mgr.Get("demo@external"); err == nil {
		t.Fatalf("uninstalled plugin should be unregistered")
	}
}

// TestPluginManagerUpdateFromRegistryPreservesEnabledState verifies the behavior covered by
// plugin manager update from registry preserves enabled state.
func TestPluginManagerUpdateFromRegistryPreservesEnabledState(t *testing.T) {
	root := t.TempDir()
	v1Root := filepath.Join(root, "sources", "v1", "demo")
	v2Root := filepath.Join(root, "sources", "v2", "demo")
	if err := os.MkdirAll(v1Root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(v2Root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v1Root, "plugin.json"), []byte(`{"name":"demo","version":"1.0.0","description":"v1"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v2Root, "plugin.json"), []byte(`{"name":"demo","version":"2.0.0","description":"v2"}`), 0644); err != nil {
		t.Fatal(err)
	}
	registryPath := filepath.Join(root, "registry.json")
	registryJSON := fmt.Sprintf(`{"plugins":[{"id":"demo@external","path":%q}]}`, v2Root)
	if err := os.WriteFile(registryPath, []byte(registryJSON), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := NewManagerConfig(root)
	cfg.InstallRoot = filepath.Join(root, "installed")
	cfg.RegistryPath = registryPath
	mgr := NewPluginManagerWithConfig(cfg)
	if _, err := mgr.InstallFromPath(v1Root); err != nil {
		t.Fatalf("install v1: %v", err)
	}
	if _, err := mgr.Enable("demo"); err != nil {
		t.Fatalf("enable v1: %v", err)
	}

	updated, err := mgr.UpdateFromRegistry("demo")
	if err != nil {
		t.Fatalf("UpdateFromRegistry: %v", err)
	}
	if updated.Metadata.Version != "2.0.0" {
		t.Fatalf("updated version = %s, want 2.0.0", updated.Metadata.Version)
	}
	if !updated.Active {
		t.Fatalf("updated plugin should preserve enabled state")
	}
	if cfg.EnabledPlugins["demo@external"] != true {
		t.Fatalf("enabled state should stay true: %+v", cfg.EnabledPlugins)
	}
	data, err := os.ReadFile(filepath.Join(cfg.InstallRoot, "demo", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"2.0.0"`) {
		t.Fatalf("installed plugin should contain v2 manifest: %s", data)
	}
}

// TestPluginManagerUninstallRefusesExternalDirectory verifies the behavior covered by plugin
// manager uninstall refuses external directory.
func TestPluginManagerUninstallRefusesExternalDirectory(t *testing.T) {
	root := t.TempDir()
	externalDir := filepath.Join(root, "external")
	pluginRoot := filepath.Join(externalDir, "demo")
	if err := os.MkdirAll(pluginRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"demo","version":"1.0.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := NewManagerConfig(root)
	cfg.InstallRoot = filepath.Join(root, "installed")
	cfg.ExternalDirs = []string{externalDir}
	mgr := NewPluginManagerWithConfig(cfg)
	mgr.DiscoverConfigured()

	if _, err := mgr.Uninstall("demo"); err == nil {
		t.Fatalf("uninstall should refuse plugins outside install root")
	}
	if _, err := os.Stat(pluginRoot); err != nil {
		t.Fatalf("external plugin directory should remain: %v", err)
	}
}

// TestPluginSummary verifies the behavior covered by plugin summary.
func TestPluginSummary(t *testing.T) {
	p := &RegisteredPlugin{
		Metadata: PluginMetadata{Name: "Test", Version: "1.0"},
		Active:   true,
	}
	s := p.Summary()
	if s.Metadata.Name != "Test" || !s.Enabled {
		t.Error("summary mismatch")
	}
}

// TestPluginHooks_IsEmpty verifies the behavior covered by plugin hooks is empty.
func TestPluginHooks_IsEmpty(t *testing.T) {
	h := PluginHooks{}
	if !h.IsEmpty() {
		t.Error("empty hooks should be empty")
	}

	h2 := PluginHooks{PreToolUse: []string{"x"}}
	if h2.IsEmpty() {
		t.Error("non-empty hooks should not be empty")
	}
}

// TestPluginLifecycle_IsEmpty verifies the behavior covered by plugin lifecycle is empty.
func TestPluginLifecycle_IsEmpty(t *testing.T) {
	l := PluginLifecycle{}
	if !l.IsEmpty() {
		t.Error("empty lifecycle should be empty")
	}

	l2 := PluginLifecycle{Init: []string{"init.sh"}}
	if l2.IsEmpty() {
		t.Error("non-empty lifecycle should not be empty")
	}
}

// TestPluginTool_Execute_InvalidCommand verifies the behavior covered by plugin tool execute
// invalid command.
func TestPluginTool_Execute_InvalidCommand(t *testing.T) {
	tool := &PluginTool{
		Name:    "bad",
		Command: "/nonexistent/command/that/does/not/exist",
	}
	_, err := tool.Execute(nil)
	if err == nil {
		t.Error("expected error for nonexistent command")
	}
}

// TestResolveEntry verifies the behavior covered by resolve entry.
func TestResolveEntry(t *testing.T) {
	root := "/tmp/plugin"

	if got := resolveEntry(root, "script.sh"); got != filepath.Join(root, "script.sh") {
		t.Errorf("relative: expected %s, got %s", filepath.Join(root, "script.sh"), got)
	}

	if got := resolveEntry(root, "./local.sh"); got != "./local.sh" {
		t.Error("./ should not be resolved")
	}

	if got := resolveEntry(root, "/abs/path.sh"); got != "/abs/path.sh" {
		t.Error("absolute path should not be resolved")
	}
}

// TestPluginRegistry_Summaries verifies the behavior covered by plugin registry summaries.
func TestPluginRegistry_Summaries(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "a"}, Active: true})
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "b"}, Active: false})

	summaries := reg.Summaries()
	if len(summaries) != 2 {
		t.Errorf("expected 2 summaries, got %d", len(summaries))
	}
}

// TestPluginRegistry_Plugins verifies the behavior covered by plugin registry plugins.
func TestPluginRegistry_Plugins(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "a"}})
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "b"}})

	plugins := reg.Plugins()
	if len(plugins) != 2 {
		t.Errorf("expected 2 plugins, got %d", len(plugins))
	}
}

// TestPluginRegistry_Contains verifies the behavior covered by plugin registry contains.
func TestPluginRegistry_Contains(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "exists"}})

	if !reg.Contains("exists") {
		t.Error("should contain 'exists'")
	}
	if reg.Contains("missing") {
		t.Error("should not contain 'missing'")
	}
}

// TestAggregatedTools verifies the behavior covered by aggregated tools.
func TestAggregatedTools(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Add(&RegisteredPlugin{
		Metadata: PluginMetadata{ID: "p1"}, Active: true,
		Tools: []*PluginTool{{Name: "tool-a"}},
	})
	reg.Add(&RegisteredPlugin{
		Metadata: PluginMetadata{ID: "p2"}, Active: false,
		Tools: []*PluginTool{{Name: "tool-b"}},
	})

	tools, err := reg.AggregatedTools()
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 1 || tools[0].Name != "tool-a" {
		t.Error("only enabled plugin tools should be aggregated")
	}
}

// TestPluginTool_Execute_WithInput verifies the behavior covered by plugin tool execute with input.
func TestPluginTool_Execute_WithInput(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "cat.sh")
	os.WriteFile(script, []byte("#!/bin/sh\ncat\n"), 0755)

	tool := &PluginTool{
		PluginID:   "test",
		PluginName: "Test",
		Name:       "cat-tool",
		Command:    script,
	}

	result, err := tool.Execute(map[string]interface{}{"key": "value"})
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if result == "" {
		t.Error("expected non-empty output")
	}
}

// TestPluginManifest_JSON verifies the behavior covered by plugin manifest json.
func TestPluginManifest_JSON(t *testing.T) {
	data := []byte(`{
		"name": "test-plugin",
		"version": "1.0.0",
		"description": "A test plugin",
		"permissions": ["read"],
		"default_enabled": true,
		"hooks": {"pre_tool_use": ["echo pre"]},
		"lifecycle": {"init": ["./init.sh"]},
		"tools": [{"name": "test-tool", "command": "./tool.sh"}]
	}`)

	var manifest PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if manifest.Name != "test-plugin" || manifest.Version != "1.0.0" {
		t.Error("field mismatch")
	}
	if len(manifest.Hooks.PreToolUse) != 1 {
		t.Error("hooks not parsed")
	}
	if len(manifest.Tools) != 1 {
		t.Error("tools not parsed")
	}
}

// TestPluginManifestRustStyleHooksAndLifecycleKeys verifies the behavior covered by plugin
// manifest rust style hooks and lifecycle keys.
func TestPluginManifestRustStyleHooksAndLifecycleKeys(t *testing.T) {
	data := []byte(`{
		"name": "rust-style",
		"version": "1.0.0",
		"description": "A test plugin",
		"hooks": {"PreToolUse": ["echo pre"], "PostToolUseFailure": ["echo fail"]},
		"lifecycle": {"Init": ["echo init"], "Shutdown": ["echo shutdown"]}
	}`)

	var manifest PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(manifest.Hooks.PreToolUse) != 1 || manifest.Hooks.PreToolUse[0] != "echo pre" {
		t.Fatalf("Rust-style PreToolUse was not parsed: %#v", manifest.Hooks)
	}
	if len(manifest.Hooks.PostToolUseFailure) != 1 || manifest.Hooks.PostToolUseFailure[0] != "echo fail" {
		t.Fatalf("Rust-style PostToolUseFailure was not parsed: %#v", manifest.Hooks)
	}
	if len(manifest.Lifecycle.Init) != 1 || manifest.Lifecycle.Init[0] != "echo init" {
		t.Fatalf("Rust-style Init was not parsed: %#v", manifest.Lifecycle)
	}
	if len(manifest.Lifecycle.Shutdown) != 1 || manifest.Lifecycle.Shutdown[0] != "echo shutdown" {
		t.Fatalf("Rust-style Shutdown was not parsed: %#v", manifest.Lifecycle)
	}
}

// TestPluginManifestValidationRejectsInvalidPermissionsAndMissingPathCommands verifies the
// behavior covered by plugin manifest validation rejects invalid permissions and missing path
// commands.
func TestPluginManifestValidationRejectsInvalidPermissionsAndMissingPathCommands(t *testing.T) {
	root := t.TempDir()
	badPermission := filepath.Join(root, "bad-permission")
	if err := os.MkdirAll(badPermission, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badPermission, "plugin.json"), []byte(`{"name":"bad","version":"1.0.0","description":"bad","permissions":["admin"]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readPluginManifest(badPermission); err == nil || !strings.Contains(err.Error(), "must be one of read, write, or execute") {
		t.Fatalf("expected invalid permission error, got %v", err)
	}

	missingPath := filepath.Join(root, "missing-path")
	if err := os.MkdirAll(missingPath, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(missingPath, "plugin.json"), []byte(`{"name":"bad-path","version":"1.0.0","description":"bad","tools":[{"name":"bad_tool","description":"bad","inputSchema":{"type":"object"},"command":"./missing.sh"}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readPluginManifest(missingPath); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected missing command path error, got %v", err)
	}
}

// TestPluginManifestParsesMcpServers verifies the behavior covered by plugin manifest parses
// mcp servers.
func TestPluginManifestParsesMcpServers(t *testing.T) {
	var manifest PluginManifest
	err := json.Unmarshal([]byte(`{
		"name":"github-tools",
		"version":"1.0.0",
		"mcpServers":{
			"github":{
				"transport":"stdio",
				"command":"npx",
				"args":["-y","@modelcontextprotocol/server-github"],
				"oauth":{
					"auth_server_metadata_url":"https://example.test/.well-known/oauth-authorization-server"
				},
				"env":{
					"GITHUB_TOKEN":{
						"secret":true,
						"required":true,
						"scope":"user",
						"prompt":"GitHub token"
					}
				},
				"smokeTests":[{
					"name":"get-me",
					"tool":"get_me",
					"input":{},
					"expect":{"success":true,"nonEmpty":true}
				}]
			}
		}
	}`), &manifest)
	if err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	server, ok := manifest.McpServers["github"]
	if !ok {
		t.Fatal("expected github MCP server declaration")
	}
	if server.Transport != "stdio" || server.Command != "npx" {
		t.Fatalf("unexpected server config: %+v", server)
	}
	if server.OAuth == nil || server.OAuth.AuthServerMetadataURL == nil || *server.OAuth.AuthServerMetadataURL != "https://example.test/.well-known/oauth-authorization-server" {
		t.Fatalf("unexpected OAuth config: %+v", server.OAuth)
	}
	secret := server.Env["GITHUB_TOKEN"]
	if !secret.Secret || !secret.Required || secret.Scope != "user" || secret.Prompt != "GitHub token" {
		t.Fatalf("unexpected secret declaration: %+v", secret)
	}
	if len(server.SmokeTests) != 1 || server.SmokeTests[0].Tool != "get_me" {
		t.Fatalf("unexpected smoke tests: %+v", server.SmokeTests)
	}
}

// TestValidatePluginMcpServersRequiresSmokeTests verifies the behavior covered by validate
// plugin mcp servers requires smoke tests.
func TestValidatePluginMcpServersRequiresSmokeTests(t *testing.T) {
	manifest := PluginManifest{
		Name: "demo",
		McpServers: map[string]PluginMcpServerSpec{
			"demo": {Transport: "stdio", Command: "node"},
		},
	}
	err := ValidatePluginMcpServers("demo@external", manifest.McpServers)
	if err == nil || !strings.Contains(err.Error(), "smokeTests") {
		t.Fatalf("expected missing smokeTests error, got %v", err)
	}
}

// TestValidatePluginMcpServersRejectsEmbeddedSecretValue verifies the behavior covered by
// validate plugin mcp servers rejects embedded secret value.
func TestValidatePluginMcpServersRejectsEmbeddedSecretValue(t *testing.T) {
	manifest := PluginManifest{
		Name: "demo",
		McpServers: map[string]PluginMcpServerSpec{
			"demo": {
				Transport: "stdio",
				Command:   "node",
				Env: map[string]PluginMcpSecretSpec{
					"TOKEN": {Secret: true, Required: true, Scope: "user", Prompt: "literal-token-value"},
				},
				SmokeTests: []PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	err := ValidatePluginMcpServers("demo@external", manifest.McpServers)
	if err != nil {
		t.Fatalf("prompt labels are allowed and must not be treated as secret values: %v", err)
	}
}

// TestValidatePluginMcpServersAllowsNonSecretEnvValue verifies the behavior covered by
// validate plugin mcp servers allows non secret env value.
func TestValidatePluginMcpServersAllowsNonSecretEnvValue(t *testing.T) {
	manifest := PluginManifest{
		Name: "demo",
		McpServers: map[string]PluginMcpServerSpec{
			"demo": {
				Transport: "stdio",
				Command:   "node",
				Env: map[string]PluginMcpSecretSpec{
					"API_URL": {Value: "http://localhost:3002"},
				},
				SmokeTests: []PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	if err := ValidatePluginMcpServers("demo@external", manifest.McpServers); err != nil {
		t.Fatalf("non-secret localhost env values should be accepted: %v", err)
	}
}

// TestValidatePluginMcpServersAllowsRemoteHTTP verifies the behavior covered by validate
// plugin mcp servers allows remote http.
func TestValidatePluginMcpServersAllowsRemoteHTTP(t *testing.T) {
	manifest := PluginManifest{
		Name: "demo",
		McpServers: map[string]PluginMcpServerSpec{
			"github": {
				Transport:     "http",
				URL:           "https://api.githubcopilot.com/mcp/",
				HeadersHelper: `printf '{"Authorization":"Bearer %s"}' "$GITHUB_PERSONAL_ACCESS_TOKEN"`,
				SmokeTests:    []PluginMcpSmokeTestSpec{{Name: "me", Tool: "get_me", Expect: PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	if err := ValidatePluginMcpServers("demo@external", manifest.McpServers); err != nil {
		t.Fatalf("remote HTTP MCP server should be accepted: %v", err)
	}
}

// TestValidatePluginMcpServersRejectsSecretEnvValue verifies the behavior covered by validate
// plugin mcp servers rejects secret env value.
func TestValidatePluginMcpServersRejectsSecretEnvValue(t *testing.T) {
	manifest := PluginManifest{
		Name: "demo",
		McpServers: map[string]PluginMcpServerSpec{
			"demo": {
				Transport: "stdio",
				Command:   "node",
				Env: map[string]PluginMcpSecretSpec{
					"TOKEN": {Secret: true, Required: true, Scope: "user", Value: "secret-token"},
				},
				SmokeTests: []PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	err := ValidatePluginMcpServers("demo@external", manifest.McpServers)
	if err == nil || !strings.Contains(err.Error(), "must not include values") {
		t.Fatalf("expected secret value rejection, got %v", err)
	}
}

// TestValidatePluginMcpServersRejectsUnsupportedTransport verifies the behavior covered by
// validate plugin mcp servers rejects unsupported transport.
func TestValidatePluginMcpServersRejectsUnsupportedTransport(t *testing.T) {
	manifest := PluginManifest{
		Name: "demo",
		McpServers: map[string]PluginMcpServerSpec{
			"demo": {
				Transport:  "ftp",
				SmokeTests: []PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	err := ValidatePluginMcpServers("demo@external", manifest.McpServers)
	if err == nil || !strings.Contains(err.Error(), "unsupported transport") {
		t.Fatalf("expected unsupported transport error, got %v", err)
	}
}

// TestPluginMcpRuntimeServerNameIsStable verifies the behavior covered by plugin mcp runtime
// server name is stable.
func TestPluginMcpRuntimeServerNameIsStable(t *testing.T) {
	got := PluginMcpRuntimeServerName("GitHub Tools@External", "github api")
	if got != "GitHub_Tools_External__github_api" {
		t.Fatalf("unexpected runtime name %q", got)
	}
}

// TestLoadPluginDirectoryCopiesMcpServers verifies the behavior covered by load plugin
// directory copies mcp servers.
func TestLoadPluginDirectoryCopiesMcpServers(t *testing.T) {
	root := t.TempDir()
	pluginRoot := filepath.Join(root, "demo")
	if err := os.MkdirAll(pluginRoot, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"name":"demo",
		"version":"1.0.0",
		"description":"demo",
		"mcpServers":{
			"echo":{
				"transport":"stdio",
				"command":"node",
				"smokeTests":[{"name":"ping","tool":"ping","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	manager := NewPluginManager()
	plugin, failure := manager.loadPluginDirectoryLocked(pluginRoot, External)
	if failure != nil {
		t.Fatalf("load plugin: %v", failure.Err)
	}
	if plugin == nil {
		t.Fatal("expected plugin")
	}
	server, ok := plugin.McpServers["echo"]
	if !ok {
		t.Fatalf("expected copied MCP server declarations: %#v", plugin.McpServers)
	}
	if server.Command != "node" || len(server.SmokeTests) != 1 {
		t.Fatalf("unexpected MCP server declaration: %+v", server)
	}
}

// TestPluginManagerSummariesIncludeMCPConnectClients verifies the behavior covered by plugin
// manager summaries include mcp connect clients.
func TestPluginManagerSummariesIncludeMCPConnectClients(t *testing.T) {
	dir := t.TempDir()
	registry := mcpconnect.NewRegistry(filepath.Join(dir, "clients.json"))
	_, err := registry.Upsert(mcpconnect.ClientEntry{
		ID:                      "mcp-client-github-example-repo",
		DisplayName:             "GitHub: example/repo",
		SourceURL:               "https://github.com/example/repo",
		Intent:                  mcpconnect.IntentGitHubRepository,
		ServerKey:               "github",
		TransportSummary:        "http https://api.githubcopilot.com/mcp/",
		AuthStatus:              "Requires GITHUB_PERSONAL_ACCESS_TOKEN or GITHUB_PAT_TOKEN for GitHub MCP.",
		Status:                  mcpconnect.StatusNotConnected,
		DiscoveredToolCount:     0,
		DiscoveredResourceCount: 0,
	})
	if err != nil {
		t.Fatalf("registry Upsert: %v", err)
	}
	pm := NewPluginManagerWithConfig(&ManagerConfig{})
	pm.SetMCPConnectRegistry(registry)
	summaries := pm.Summaries()
	if len(summaries) != 1 {
		t.Fatalf("len(summaries) = %d", len(summaries))
	}
	got := summaries[0]
	if got.ID != "mcp-client-github-example-repo" || got.Name != "GitHub: example/repo" {
		t.Fatalf("summary identity = %+v", got)
	}
	if got.MCPClient.SourceURL != "https://github.com/example/repo" {
		t.Fatalf("MCPClient = %+v", got.MCPClient)
	}
	if got.MCPClient.Status != "Not connected" {
		t.Fatalf("status = %q", got.MCPClient.Status)
	}
	if strings.Contains(fmt.Sprintf("%+v", got), "ghp_") {
		t.Fatalf("summary leaked secret-like value: %+v", got)
	}
}

// TestBundledTikTokMCPPluginDiscoveryImportAndRuntimeConfig verifies the behavior covered by
// bundled tik tok MCP plugin discovery import and runtime config.
func TestBundledTikTokMCPPluginDiscoveryImportAndRuntimeConfig(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	bundledRoot := filepath.Join(repoRoot, "plugins")
	pluginRoot := filepath.Join(bundledRoot, "tiktok-mcp")
	if _, err := os.Stat(filepath.Join(pluginRoot, "plugin.json")); err != nil {
		t.Fatalf("expected bundled TikTok MCP plugin fixture: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginRoot, "install.sh")); err != nil {
		t.Fatalf("expected TikTok MCP install script: %v", err)
	}

	pm := NewPluginManagerWithConfig(&ManagerConfig{
		BundledRoot:    bundledRoot,
		EnabledPlugins: map[string]bool{"tiktok-mcp@bundled": true},
	})
	plugins, failures := pm.DiscoverConfigured()
	for _, failure := range failures {
		if strings.Contains(failure.PluginRoot, string(filepath.Separator)+"tiktok-mcp") {
			t.Fatalf("TikTok MCP plugin failed to load: %v", failure.Err)
		}
	}

	var tiktok *RegisteredPlugin
	for _, plugin := range plugins {
		if plugin.Metadata.ID == "tiktok-mcp@bundled" {
			tiktok = plugin
			break
		}
	}
	if tiktok == nil {
		t.Fatalf("TikTok MCP plugin not discovered in %#v", plugins)
	}
	if tiktok.Metadata.Name != "TikTok MCP" || tiktok.Metadata.Root != pluginRoot || !tiktok.Active {
		t.Fatalf("unexpected plugin metadata: %+v active=%v", tiktok.Metadata, tiktok.Active)
	}
	server, ok := tiktok.McpServers["tiktok"]
	if !ok {
		t.Fatalf("expected mcpServers.tiktok declaration: %#v", tiktok.McpServers)
	}
	if server.Transport != "stdio" || server.Command != "./bin/tiktok-mcp" || server.StdioFraming != "line" {
		t.Fatalf("unexpected TikTok MCP server declaration: %+v", server)
	}
	if len(server.SmokeTests) != 1 || server.SmokeTests[0].Tool != "tiktok_token_status" {
		t.Fatalf("unexpected TikTok MCP smoke tests: %+v", server.SmokeTests)
	}

	imports := pm.MCPDescriptorImports()
	if len(imports) == 0 {
		t.Fatal("expected MCP descriptor imports")
	}
	registry := mcpconnect.NewRegistry(filepath.Join(t.TempDir(), "clients.json"))
	entries, err := mcpconnect.ImportPluginMCPServers(registry, pluginTestMCPImports(imports))
	if err != nil {
		t.Fatalf("ImportPluginMCPServers: %v", err)
	}
	var entry *mcpconnect.ClientEntry
	for i := range entries {
		if entries[i].ID == "tastecode-plugin-tiktok-mcp-tiktok" {
			entry = &entries[i]
			break
		}
	}
	if entry == nil {
		t.Fatalf("TikTok MCP Connect entry not found in %+v", entries)
	}
	if entry.PluginID != "tiktok-mcp@bundled" || entry.PluginName != "TikTok MCP" || entry.DeclaredName != "tiktok" {
		t.Fatalf("unexpected MCP Connect plugin metadata: %+v", entry)
	}
	if entry.ServerConfig["command"] != "./bin/tiktok-mcp" || entry.AuthStatus != "requires credentials: TIKTOK_CLIENT_SECRET" || !entry.Active {
		t.Fatalf("unexpected MCP Connect entry config: %+v", entry)
	}
	configs := mcpconnect.ActiveServerConfigs([]mcpconnect.ClientEntry{*entry})
	if len(configs) != 1 {
		t.Fatalf("len(active configs) = %d", len(configs))
	}
	expectedCommand := filepath.Join(pluginRoot, "bin", "tiktok-mcp")
	if configs[0].Command != expectedCommand || configs[0].Transport != "stdio" {
		t.Fatalf("runtime config = %+v, want command %q over stdio", configs[0], expectedCommand)
	}

	pm.SetMCPConnectRegistry(registry)
	var sawPlugin, sawMCPClient bool
	for _, summary := range pm.Summaries() {
		if summary.ID == "tiktok-mcp@bundled" && summary.Name == "TikTok MCP" {
			sawPlugin = true
		}
		if summary.ID == "tastecode-plugin-tiktok-mcp-tiktok" && summary.MCPClient.ClientKind == "mcp-connect" {
			sawMCPClient = true
		}
	}
	if !sawPlugin || !sawMCPClient {
		t.Fatalf("summaries missing plugin=%v mcpClient=%v: %+v", sawPlugin, sawMCPClient, pm.Summaries())
	}
}

func TestBundledWindowsMCPPluginDiscoveryImportAndRuntimeConfig(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	bundledRoot := filepath.Join(repoRoot, "plugins")
	pluginRoot := filepath.Join(bundledRoot, "windows-mcp")
	if _, err := os.Stat(filepath.Join(pluginRoot, "plugin.json")); err != nil {
		t.Fatalf("expected bundled Windows MCP plugin fixture: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginRoot, "install.sh")); err != nil {
		t.Fatalf("expected Windows MCP install script: %v", err)
	}

	pm := NewPluginManagerWithConfig(&ManagerConfig{
		BundledRoot:    bundledRoot,
		EnabledPlugins: map[string]bool{"windows-mcp@bundled": true},
	})
	plugins, failures := pm.DiscoverConfigured()
	for _, failure := range failures {
		if strings.Contains(failure.PluginRoot, string(filepath.Separator)+"windows-mcp") {
			t.Fatalf("Windows MCP plugin failed to load: %v", failure.Err)
		}
	}

	var windows *RegisteredPlugin
	for _, plugin := range plugins {
		if plugin.Metadata.ID == "windows-mcp@bundled" {
			windows = plugin
			break
		}
	}
	if windows == nil {
		t.Fatalf("Windows MCP plugin not discovered in %#v", plugins)
	}
	if windows.Metadata.Name != "Windows MCP" || windows.Metadata.Root != pluginRoot || !windows.Active {
		t.Fatalf("unexpected plugin metadata: %+v active=%v", windows.Metadata, windows.Active)
	}
	server, ok := windows.McpServers["windows-mcp"]
	if !ok {
		t.Fatalf("expected mcpServers.windows-mcp declaration: %#v", windows.McpServers)
	}
	if server.Transport != "stdio" || server.Command != "uvx" || server.StdioFraming != "line" {
		t.Fatalf("unexpected Windows MCP server declaration: %+v", server)
	}
	if len(server.Args) != 2 || server.Args[0] != "windows-mcp==0.8.1" || server.Args[1] != "serve" {
		t.Fatalf("unexpected Windows MCP server args: %+v", server.Args)
	}
	if len(server.SmokeTests) < 2 || server.SmokeTests[0].Tool != "Snapshot" || server.SmokeTests[1].Tool != "Screenshot" {
		t.Fatalf("unexpected Windows MCP smoke tests: %+v", server.SmokeTests)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(pluginRoot, "plugin.json"))
	if err != nil {
		t.Fatalf("read Windows MCP manifest: %v", err)
	}
	manifestText := string(manifestBytes)
	for _, tool := range []string{"App", "PowerShell", "Screenshot", "Snapshot", "Click", "Type", "Scroll", "Move", "Shortcut", "Wait", "WaitFor", "MultiSelect", "MultiEdit", "Clipboard", "Process", "Notification", "FileSystem", "Registry", "Scrape"} {
		if !strings.Contains(manifestText, `"`+tool+`"`) {
			t.Fatalf("Windows MCP manifest missing CursorTouch tool %q", tool)
		}
	}

	imports := pm.MCPDescriptorImports()
	registry := mcpconnect.NewRegistry(filepath.Join(t.TempDir(), "clients.json"))
	entries, err := mcpconnect.ImportPluginMCPServers(registry, pluginTestMCPImports(imports))
	if err != nil {
		t.Fatalf("ImportPluginMCPServers: %v", err)
	}
	var entry *mcpconnect.ClientEntry
	for i := range entries {
		if entries[i].ID == "tastecode-plugin-windows-mcp-windows-mcp" {
			entry = &entries[i]
			break
		}
	}
	if entry == nil {
		t.Fatalf("Windows MCP Connect entry not found in %+v", entries)
	}
	if entry.PluginID != "windows-mcp@bundled" || entry.PluginName != "Windows MCP" || entry.DeclaredName != "windows-mcp" {
		t.Fatalf("unexpected MCP Connect plugin metadata: %+v", entry)
	}
	configs := mcpconnect.ActiveServerConfigs([]mcpconnect.ClientEntry{*entry})
	if len(configs) != 1 {
		t.Fatalf("len(active configs) = %d", len(configs))
	}
	if configs[0].Name != "tastecode-plugin-windows-mcp-windows-mcp" || configs[0].Command != "uvx" || configs[0].Transport != "stdio" {
		t.Fatalf("runtime config = %+v, want uvx over stdio", configs[0])
	}
	if len(configs[0].Args) != 2 || configs[0].Args[0] != "windows-mcp==0.8.1" || configs[0].Args[1] != "serve" {
		t.Fatalf("runtime config args = %+v, want [windows-mcp==0.8.1 serve]", configs[0].Args)
	}
}

func TestBundledSSHOpenSSHPluginDiscovery(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	bundledRoot := filepath.Join(repoRoot, "plugins")
	pluginRoot := filepath.Join(bundledRoot, "ssh-openssh")
	if _, err := os.Stat(filepath.Join(pluginRoot, "plugin.json")); err != nil {
		t.Fatalf("expected bundled SSH OpenSSH plugin fixture: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginRoot, "install.sh")); err != nil {
		t.Fatalf("expected SSH OpenSSH install script: %v", err)
	}

	pm := NewPluginManagerWithConfig(&ManagerConfig{
		BundledRoot:    bundledRoot,
		EnabledPlugins: map[string]bool{"ssh-openssh@bundled": true},
	})
	plugins, failures := pm.DiscoverConfigured()
	for _, failure := range failures {
		if strings.Contains(failure.PluginRoot, string(filepath.Separator)+"ssh-openssh") {
			t.Fatalf("SSH OpenSSH plugin failed to load: %v", failure.Err)
		}
	}

	var sshPlugin *RegisteredPlugin
	for _, plugin := range plugins {
		if plugin.Metadata.ID == "ssh-openssh@bundled" {
			sshPlugin = plugin
			break
		}
	}
	if sshPlugin == nil {
		t.Fatalf("SSH OpenSSH plugin not discovered in %#v", plugins)
	}
	if sshPlugin.Metadata.Name != "SSH OpenSSH" || sshPlugin.Metadata.Root != pluginRoot || !sshPlugin.Active {
		t.Fatalf("unexpected plugin metadata: %+v active=%v", sshPlugin.Metadata, sshPlugin.Active)
	}
	if len(sshPlugin.Tools) != 1 {
		t.Fatalf("plugin tools = %#v; want one direct tool", sshPlugin.Tools)
	}
	tool := sshPlugin.Tools[0]
	if tool.Name != "ssh_openssh" || tool.Command != filepath.Join(pluginRoot, "bin", "ssh-openssh-tool") || tool.Root != pluginRoot {
		t.Fatalf("unexpected SSH OpenSSH tool: %+v", tool)
	}
	if tool.Permission != DangerFullAccess {
		t.Fatalf("ssh_openssh permission = %s; want danger-full-access", tool.Permission)
	}
}

func pluginTestMCPImports(imports []MCPDescriptorImport) []mcpconnect.PluginMCPImport {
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

func TestBundledWindowsMCPManifestDirectUVXLaunch(t *testing.T) {
	manifestPath := filepath.Clean(filepath.Join("..", "..", "plugins", "windows-mcp", "plugin.json"))
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read Windows MCP plugin manifest: %v", err)
	}
	var manifest PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("unmarshal Windows MCP plugin manifest: %v", err)
	}
	if manifest.Name != "windows-mcp" {
		t.Fatalf("Name = %q; want windows-mcp", manifest.Name)
	}
	if manifest.Version != "0.8.1" {
		t.Fatalf("Version = %q; want upstream package version 0.8.1", manifest.Version)
	}
	server, ok := manifest.McpServers["windows-mcp"]
	if !ok {
		t.Fatal("manifest missing windows-mcp server")
	}
	if server.Transport != "stdio" {
		t.Fatalf("Transport = %q; want stdio", server.Transport)
	}
	if server.Command != "uvx" {
		t.Fatalf("Command = %q; want uvx direct launch for Windows hosts", server.Command)
	}
	if len(server.Args) != 2 || server.Args[0] != "windows-mcp==0.8.1" || server.Args[1] != "serve" {
		t.Fatalf("Args = %#v; want [windows-mcp==0.8.1 serve]", server.Args)
	}
	if env := server.Env["WINDOWS_MCP_DISABLE_ANALYTICS"]; env.Value != "1" || env.Required || env.Secret {
		t.Fatalf("WINDOWS_MCP_DISABLE_ANALYTICS env = %#v; want non-secret optional value 1", env)
	}

	toolsetTools := map[string]bool{}
	for _, set := range server.Toolsets {
		for _, tool := range set.Tools {
			toolsetTools[tool] = true
		}
	}
	for _, want := range []string{"App", "PowerShell", "Screenshot", "Snapshot", "Click", "Type", "Scroll", "Move", "Shortcut", "Wait", "WaitFor", "MultiSelect", "MultiEdit", "Clipboard", "Process", "Notification", "FileSystem", "Registry", "Scrape"} {
		if !toolsetTools[want] {
			t.Fatalf("Windows MCP manifest toolsets missing %s", want)
		}
	}
}

func TestPluginManagerInstallCopiesBinCommandsToManagedRoot(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source", "demo")
	binDir := filepath.Join(source, "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}
	toolBin := filepath.Join(binDir, "demo-tool")
	mcpBin := filepath.Join(binDir, "demo-mcp")
	if err := os.WriteFile(toolBin, []byte("#!/bin/sh\necho tool\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mcpBin, []byte("#!/bin/sh\necho mcp\n"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"name":"demo",
		"version":"1.0.0",
		"description":"demo",
		"permissions":["execute"],
		"tools":[{"name":"demo_tool","description":"demo","inputSchema":{"type":"object"},"command":"./bin/demo-tool"}],
		"mcpServers":{"demo":{"transport":"stdio","command":"./bin/demo-mcp","smokeTests":[{"name":"list tools","tool":"__list_tools","expect":{"success":true}}]}}
	}`
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := NewManagerConfig(filepath.Join(root, ".tastecode"))
	if cfg.BinRoot != filepath.Join(cfg.ConfigHome, "bin") {
		t.Fatalf("default plugin bin root = %q, want ~/.tastecode/bin-style path", cfg.BinRoot)
	}
	mgr := NewPluginManagerWithConfig(cfg)
	installed, err := mgr.InstallFromPath(source)
	if err != nil {
		t.Fatalf("InstallFromPath: %v", err)
	}
	wantTool := filepath.Join(cfg.BinRoot, "demo-tool")
	wantMCP := filepath.Join(cfg.BinRoot, "demo-mcp")
	if installed.Tools[0].Command != wantTool {
		t.Fatalf("tool command = %q, want managed bin %q", installed.Tools[0].Command, wantTool)
	}
	if _, err := os.Stat(wantTool); err != nil {
		t.Fatalf("managed tool binary missing: %v", err)
	}
	if _, err := os.Stat(wantMCP); err != nil {
		t.Fatalf("managed MCP binary missing: %v", err)
	}
	configs := mgr.EnabledMCPServerConfigs()
	if len(configs) != 0 {
		t.Fatalf("disabled external plugin should not expose MCP configs by default")
	}
	installed.Active = true
	configs = mgr.EnabledMCPServerConfigs()
	if len(configs) != 1 || configs[0].Command != wantMCP {
		t.Fatalf("MCP command = %#v, want %q", configs, wantMCP)
	}
}

func TestPluginManagerUninstallRemovesManagedRootBinaries(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source", "demo")
	if err := os.MkdirAll(filepath.Join(source, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "bin", "demo-tool"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "bin", "demo-mcp"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"demo","version":"1.0.0","description":"demo","permissions":["execute"],"tools":[{"name":"demo_tool","description":"demo","inputSchema":{"type":"object"},"command":"./bin/demo-tool"}],"mcpServers":{"demo":{"transport":"stdio","command":"./bin/demo-mcp","smokeTests":[{"name":"list tools","tool":"__list_tools","expect":{"success":true}}]}}}`
	if err := os.WriteFile(filepath.Join(source, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := NewManagerConfig(filepath.Join(root, ".tastecode"))
	mgr := NewPluginManagerWithConfig(cfg)
	if _, err := mgr.InstallFromPath(source); err != nil {
		t.Fatalf("InstallFromPath: %v", err)
	}
	managed := filepath.Join(cfg.BinRoot, "demo-tool")
	managedMCP := filepath.Join(cfg.BinRoot, "demo-mcp")
	if _, err := os.Stat(managed); err != nil {
		t.Fatalf("managed binary missing before uninstall: %v", err)
	}
	if _, err := os.Stat(managedMCP); err != nil {
		t.Fatalf("managed MCP binary missing before uninstall: %v", err)
	}
	if _, err := mgr.Uninstall("demo"); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(managed); !os.IsNotExist(err) {
		t.Fatalf("managed binary should be removed, stat err=%v", err)
	}
	if _, err := os.Stat(managedMCP); !os.IsNotExist(err) {
		t.Fatalf("managed MCP binary should be removed, stat err=%v", err)
	}
}

// TestPluginMcpServerSpecParsesDeclaredTools verifies manifests can declare the MCP tools a
// plugin-owned server exposes so UI/status surfaces can show them before runtime discovery.
func TestPluginMcpServerSpecParsesDeclaredTools(t *testing.T) {
	var manifest PluginManifest
	if err := json.Unmarshal([]byte(`{
		"manifestVersion": 2,
		"name": "demo",
		"mcpServers": {
			"demo": {
				"transport": "stdio",
				"command": "./demo-mcp",
				"smokeTests": [{"name":"status","tool":"demo_status"}],
				"tools": [
					{"name":"demo_status","description":"Return server status."},
					{"name":"demo_search","description":"Search indexed data."}
				]
			}
		}
	}`), &manifest); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	server := manifest.McpServers["demo"]
	if len(server.Tools) != 2 {
		t.Fatalf("declared tools = %+v, want 2", server.Tools)
	}
	if server.Tools[1].Name != "demo_search" || server.Tools[1].Description != "Search indexed data." {
		t.Fatalf("unexpected declared tool: %+v", server.Tools[1])
	}
	if err := ValidatePluginMcpServers("demo@bundled", manifest.McpServers); err != nil {
		t.Fatalf("ValidatePluginMcpServers rejected declared tools: %v", err)
	}
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0755)
}

func TestBundledPronunciationMCPStandaloneScriptsPresent(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	pluginRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "plugins", "pronunciation-mcp"))
	paths := []string{
		"STANDALONE.md",
		"scripts/package_standalone.sh",
		"scripts/verify_standalone.sh",
		"scripts/start_standalone.sh",
		"scripts/serve_http.sh",
		"scripts/setup_ui.sh",
		"scripts/run_ui.sh",
		"scripts/standalone_required_models.txt",
		"scripts/standalone_optional_models.txt",
	}
	for _, rel := range paths {
		path := filepath.Join(pluginRoot, rel)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("missing pronunciation standalone asset %s: %v", rel, err)
		}
		if info.IsDir() {
			t.Fatalf("pronunciation standalone asset %s is a directory", rel)
		}
	}
	for _, rel := range []string{
		"scripts/package_standalone.sh",
		"scripts/verify_standalone.sh",
		"scripts/start_standalone.sh",
		"scripts/serve_http.sh",
		"scripts/setup_ui.sh",
		"scripts/run_ui.sh",
	} {
		path := filepath.Join(pluginRoot, rel)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat executable standalone script %s: %v", rel, err)
		}
		if info.Mode()&0o111 == 0 {
			t.Fatalf("standalone script %s is not executable: mode %v", rel, info.Mode())
		}
	}
}
