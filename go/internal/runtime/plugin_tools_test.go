package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

func TestPluginToolsFromManifestsAdvertisesAndExecutes(t *testing.T) {
	root := t.TempDir()
	workspace := t.TempDir()
	script := filepath.Join(root, "tool.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s' \"$CLAWD_PLUGIN_ID:$CLAWD_TOOL_INPUT:$TASTECODE_WORKSPACE\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	tools := PluginToolsFromManifestsForWorkspace([]*pluginpkg.PluginTool{{
		PluginID:    "demo@external",
		PluginName:  "demo",
		Name:        "demo_echo",
		Description: "Echo plugin",
		InputSchema: []byte(`{"type":"object","properties":{"message":{"type":"string"}}}`),
		Command:     script,
		Permission:  pluginpkg.WorkspaceWrite,
		Root:        root,
	}}, workspace)
	if len(tools) != 1 {
		t.Fatalf("plugin tool adapter count = %d, want 1", len(tools))
	}
	def := tools[0].Definition()
	if def.Name != "demo_echo" || def.InputSchema["type"] != "object" {
		t.Fatalf("unexpected definition: %#v", def)
	}
	if tools[0].RequiredPermission() != "workspace-write" {
		t.Fatalf("required permission = %q", tools[0].RequiredPermission())
	}
	out, err := tools[0].Execute(`{"message":"hello"}`)
	if err != nil {
		t.Fatalf("execute plugin tool: %v", err)
	}
	if !strings.Contains(out, `demo@external:{"message":"hello"}`) {
		t.Fatalf("unexpected output: %s", out)
	}
	if !strings.Contains(out, workspace) {
		t.Fatalf("workspace env not passed to plugin tool: %s", out)
	}
}

func TestPluginToolsFromManifestsSkipsBuiltinToolConflicts(t *testing.T) {
	tools := PluginToolsFromManifestsForWorkspace([]*pluginpkg.PluginTool{{
		PluginID:    "video@bundled",
		PluginName:  "video",
		Name:        "video",
		Description: "legacy plugin video tool",
		InputSchema: []byte(`{"type":"object"}`),
		Permission:  pluginpkg.WorkspaceWrite,
	}}, t.TempDir())
	if len(tools) != 0 {
		t.Fatalf("conflicting plugin tools should not be advertised to the assistant, got %d", len(tools))
	}
}

func TestBundledHiggsfieldPluginToolAdvertisesToRuntime(t *testing.T) {
	root := filepath.Join("..", "..", "plugins")
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = root
	mgr := pluginpkg.NewPluginManagerWithConfig(cfg)
	plugins, failures := mgr.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("unexpected plugin discovery failures: %v", failures)
	}
	found := false
	for _, p := range plugins {
		if p.Metadata.ID == "higgsfield@bundled" {
			found = true
			if !p.Active {
				t.Fatalf("bundled higgsfield plugin should be active by default")
			}
			if len(p.UI.RightSidebarTabs) == 0 || p.UI.RightSidebarTabs[0].Tool != "higgsfield" {
				t.Fatalf("higgsfield plugin should declare a right-sidebar tab using higgsfield tool: %#v", p.UI.RightSidebarTabs)
			}
		}
	}
	if !found {
		t.Fatalf("higgsfield@bundled was not discovered; plugins=%#v", plugins)
	}
	tools := PluginToolsFromManifestsForWorkspace(mgr.EnabledTools(), t.TempDir())
	for _, tool := range tools {
		def := tool.Definition()
		if def.Name == "higgsfield" {
			if tool.RequiredPermission() != "read-only" {
				t.Fatalf("higgsfield permission = %q, want read-only", tool.RequiredPermission())
			}
			props, ok := def.InputSchema["properties"].(map[string]interface{})
			if !ok {
				t.Fatalf("higgsfield schema should include properties: %#v", def.InputSchema)
			}
			if _, ok := props["action"]; !ok {
				t.Fatalf("higgsfield schema should include action property: %#v", props)
			}
			return
		}
	}
	t.Fatalf("higgsfield plugin tool was not advertised to runtime; tools=%#v", tools)
}
func TestBundledGitHubPluginToolAdvertisesToRuntime(t *testing.T) {
	root := filepath.Join("..", "..", "plugins")
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = root
	mgr := pluginpkg.NewPluginManagerWithConfig(cfg)
	plugins, failures := mgr.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("unexpected plugin discovery failures: %v", failures)
	}
	found := false
	for _, p := range plugins {
		if p.Metadata.ID == "github@bundled" {
			found = true
			if !p.Active {
				t.Fatalf("bundled github plugin should be active by default")
			}
			if len(p.UI.RightSidebarTabs) == 0 || p.UI.RightSidebarTabs[0].Tool != "github" {
				t.Fatalf("github plugin should declare a right-sidebar tab using github tool: %#v", p.UI.RightSidebarTabs)
			}
		}
	}
	if !found {
		t.Fatalf("github@bundled was not discovered; plugins=%#v", plugins)
	}
	tools := PluginToolsFromManifestsForWorkspace(mgr.EnabledTools(), t.TempDir())
	for _, tool := range tools {
		def := tool.Definition()
		if def.Name == "github" {
			if tool.RequiredPermission() != "read-only" {
				t.Fatalf("github permission = %q, want read-only", tool.RequiredPermission())
			}
			if _, ok := def.InputSchema["properties"]; !ok {
				t.Fatalf("github schema should include properties: %#v", def.InputSchema)
			}
			return
		}
	}
	t.Fatalf("github plugin tool was not advertised to runtime; tools=%#v", tools)
}
