// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

// TestPluginToolsFromManifestsAdvertisesAndExecutes verifies the behavior covered by plugin
// tools from manifests advertises and executes.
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

// TestPluginToolsFromManifestsSkipsBuiltinToolConflicts verifies the behavior covered by
// plugin tools from manifests skips builtin tool conflicts.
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

// assertBundledPluginAdvertises implements the assert bundled plugin advertises operation.
func assertBundledPluginAdvertises(t *testing.T, pluginID, toolName, permission string) {
	t.Helper()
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
		if p.Metadata.ID == pluginID {
			found = true
			if !p.Active {
				t.Fatalf("bundled %s plugin should be active by default", pluginID)
			}
			if len(p.UI.RightSidebarTabs) == 0 || p.UI.RightSidebarTabs[0].Tool != toolName {
				t.Fatalf("%s plugin should declare a right-sidebar tab using %s tool: %#v", pluginID, toolName, p.UI.RightSidebarTabs)
			}
		}
	}
	if !found {
		t.Fatalf("%s was not discovered; plugins=%#v", pluginID, plugins)
	}
	tools := PluginToolsFromManifestsForWorkspace(mgr.EnabledTools(), t.TempDir())
	for _, tool := range tools {
		def := tool.Definition()
		if def.Name == toolName {
			if tool.RequiredPermission() != permission {
				t.Fatalf("%s permission = %q, want %s", toolName, tool.RequiredPermission(), permission)
			}
			if _, ok := def.InputSchema["properties"]; !ok {
				t.Fatalf("%s schema should include properties: %#v", toolName, def.InputSchema)
			}
			return
		}
	}
	t.Fatalf("%s plugin tool was not advertised to runtime; tools=%#v", toolName, tools)
}

// TestBundledHiggsfieldPluginToolAdvertisesToRuntime verifies the behavior covered by bundled
// higgsfield plugin tool advertises to runtime.
func TestBundledHiggsfieldPluginToolAdvertisesToRuntime(t *testing.T) {
	assertBundledPluginAdvertises(t, "higgsfield@bundled", "higgsfield", "read-only")
}

// TestBundledEspressifPluginToolAdvertisesToRuntime verifies the behavior covered by bundled
// espressif plugin tool advertises to runtime.
func TestBundledEspressifPluginToolAdvertisesToRuntime(t *testing.T) {
	assertBundledPluginAdvertises(t, "espressif@bundled", "espressif_docs", "workspace-write")
}

// TestBundledGitHubPluginToolAdvertisesToRuntime verifies the behavior covered by bundled git
// hub plugin tool advertises to runtime.
func TestBundledGitHubPluginToolAdvertisesToRuntime(t *testing.T) {
	assertBundledPluginAdvertises(t, "github@bundled", "github", "read-only")
}

// TestBundledFirecrawlPluginToolAdvertisesToRuntime verifies the behavior covered by bundled
// firecrawl plugin tool advertises to runtime.
func TestBundledFirecrawlPluginToolAdvertisesToRuntime(t *testing.T) {
	assertBundledPluginAdvertises(t, "firecrawl@bundled", "firecrawl", "read-only")
}
