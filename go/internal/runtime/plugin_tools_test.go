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
