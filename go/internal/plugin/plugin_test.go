package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

func TestPluginRegistry_Summaries(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "a"}, Active: true})
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "b"}, Active: false})

	summaries := reg.Summaries()
	if len(summaries) != 2 {
		t.Errorf("expected 2 summaries, got %d", len(summaries))
	}
}

func TestPluginRegistry_Plugins(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "a"}})
	reg.Add(&RegisteredPlugin{Metadata: PluginMetadata{ID: "b"}})

	plugins := reg.Plugins()
	if len(plugins) != 2 {
		t.Errorf("expected 2 plugins, got %d", len(plugins))
	}
}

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
