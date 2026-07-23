// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package plugin

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBundledGoogleWorkspaceCLIPluginManifest(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	pluginRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "plugins", "google-workspace-cli"))
	manifest, err := readPluginManifest(pluginRoot)
	if err != nil {
		t.Fatalf("readPluginManifest failed: %v", err)
	}
	if manifest.Name != "google-workspace-cli" {
		t.Fatalf("manifest name = %q", manifest.Name)
	}
	if manifest.DisplayName != "Google Workspace CLI" {
		t.Fatalf("display name = %q", manifest.DisplayName)
	}
	if !manifest.DefaultEnabled {
		t.Fatal("Google Workspace CLI plugin should be default-enabled")
	}
	if len(manifest.Tools) != 1 {
		t.Fatalf("tool count = %d, want 1", len(manifest.Tools))
	}
	tool := manifest.Tools[0]
	if tool.Name != "google_workspace_cli" {
		t.Fatalf("tool name = %q", tool.Name)
	}
	if tool.Command != "./bin/google-workspace-cli-tool" {
		t.Fatalf("tool command = %q", tool.Command)
	}
	if tool.RequiredPermission != DangerFullAccess {
		t.Fatalf("permission = %q, want %q", tool.RequiredPermission, DangerFullAccess)
	}
	if manifest.UI.Setup == nil {
		t.Fatal("Google Workspace CLI plugin should expose setup metadata")
	}
	if manifest.UI.Setup.PrimaryActionLabel != "Set up Google access" {
		t.Fatalf("setup action label = %q", manifest.UI.Setup.PrimaryActionLabel)
	}
	if !strings.Contains(manifest.UI.Setup.PrimaryPrompt, "gws auth login") {
		t.Fatalf("setup prompt should guide gws auth login: %q", manifest.UI.Setup.PrimaryPrompt)
	}
	if len(manifest.UI.Setup.Scopes) < 5 {
		t.Fatalf("setup scopes = %v", manifest.UI.Setup.Scopes)
	}
	if len(manifest.UI.RightSidebarTabs) != 1 {
		t.Fatalf("right sidebar tabs = %d, want 1", len(manifest.UI.RightSidebarTabs))
	}
	tab := manifest.UI.RightSidebarTabs[0]
	if tab.ID != "google-workspace-cli" || tab.Tool != "google_workspace_cli" || tab.Renderer != "workflowPanel" {
		t.Fatalf("unexpected right sidebar tab: %+v", tab)
	}
	if len(tab.Actions) == 0 || tab.Actions[0].ID != "setup" || !tab.Actions[0].Primary {
		t.Fatalf("setup should be the primary tab action: %+v", tab.Actions)
	}
	if len(manifest.McpServers) != 0 {
		t.Fatalf("gws plugin should not declare an MCP server until upstream exposes one: %+v", manifest.McpServers)
	}
}
