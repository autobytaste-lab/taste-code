// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpconnect

import "testing"

func TestRegistryPersistsTasteCodeModuleFields(t *testing.T) {
	path := t.TempDir() + "/mcp-connect-clients.json"
	registry := NewRegistry(path)
	entry := ClientEntry{
		ID:          "tastecode-plugin-officeskills-office-skills",
		DisplayName: "Office Skills",
		ServerKey:   "tastecode-plugin-officeskills-office-skills",
		ServerConfig: map[string]any{
			"type":    "stdio",
			"command": "bin/tastecode-office-skills-mcp",
			"args":    []string{"--stdio"},
		},
		AuthStatus:   "no credentials required",
		Status:       StatusNotConnected,
		Origin:       OriginTasteCodeMCPModule,
		PluginID:     "officeskills",
		PluginName:   "Office Skills",
		DeclaredName: "office-skills",
		ModuleRoot:   "/tmp/plugins/officeskills",
		Active:       true,
	}
	if _, err := registry.Upsert(entry); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	entries, err := registry.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d", len(entries))
	}
	stored := entries[0]
	if stored.Origin != OriginTasteCodeMCPModule {
		t.Fatalf("Origin = %q", stored.Origin)
	}
	if stored.PluginID != entry.PluginID || stored.PluginName != entry.PluginName || stored.DeclaredName != entry.DeclaredName || stored.ModuleRoot != entry.ModuleRoot {
		t.Fatalf("stored plugin metadata = %+v", stored)
	}
	if !stored.Active {
		t.Fatalf("Active = false, want true")
	}
	if stored.ServerConfig["command"] != "bin/tastecode-office-skills-mcp" {
		t.Fatalf("ServerConfig command = %#v", stored.ServerConfig["command"])
	}
}

func TestImportPluginMCPServersCreatesEntry(t *testing.T) {
	registry := NewRegistry(t.TempDir() + "/clients.json")
	entries, err := ImportPluginMCPServers(registry, []PluginMCPImport{{
		PluginID:     "officeskills",
		PluginName:   "Office Skills",
		DeclaredName: "office-skills-mcp",
		ModuleRoot:   "/plugins/officeskills",
		ServerConfig: map[string]any{"type": "stdio", "command": "./bin/tastecode-office-skills-mcp"},
		AuthStatus:   "no credentials required",
		Active:       true,
	}})
	if err != nil {
		t.Fatalf("ImportPluginMCPServers: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d", len(entries))
	}
	entry := entries[0]
	if entry.ID != "tastecode-plugin-officeskills-office-skills-mcp" || entry.ServerKey != entry.ID {
		t.Fatalf("unexpected id/serverKey: %+v", entry)
	}
	if entry.DisplayName != "Office Skills: office-skills-mcp" {
		t.Fatalf("DisplayName = %q", entry.DisplayName)
	}
	if entry.Origin != OriginTasteCodeMCPModule || !entry.Active {
		t.Fatalf("origin/active = %q/%v", entry.Origin, entry.Active)
	}
	if entry.ServerConfig["command"] != "./bin/tastecode-office-skills-mcp" {
		t.Fatalf("command = %#v", entry.ServerConfig["command"])
	}
}

func TestImportPluginMCPServersUsesStablePluginManifestNameID(t *testing.T) {
	registry := NewRegistry(t.TempDir() + "/clients.json")
	entries, err := ImportPluginMCPServers(registry, []PluginMCPImport{{
		PluginID:     "tiktok-mcp@bundled",
		PluginName:   "TikTok MCP",
		DeclaredName: "tiktok",
		ModuleRoot:   "/plugins/tiktok-mcp",
		ServerConfig: map[string]any{"type": "stdio", "command": "./bin/tiktok-mcp"},
		Active:       true,
	}})
	if err != nil {
		t.Fatalf("ImportPluginMCPServers: %v", err)
	}
	entry := entries[0]
	if entry.ID != "tastecode-plugin-tiktok-mcp-tiktok" {
		t.Fatalf("entry ID = %q", entry.ID)
	}
	if entry.PluginID != "tiktok-mcp@bundled" {
		t.Fatalf("plugin metadata ID should preserve discovery ID, got %q", entry.PluginID)
	}
}

func TestImportPluginMCPServersIsIdempotent(t *testing.T) {
	registry := NewRegistry(t.TempDir() + "/clients.json")
	imports := []PluginMCPImport{{PluginID: "AutoByTaste", PluginName: "AutoByTaste", DeclaredName: "skills", Active: true}}
	if _, err := ImportPluginMCPServers(registry, imports); err != nil {
		t.Fatalf("first import: %v", err)
	}
	if _, err := ImportPluginMCPServers(registry, imports); err != nil {
		t.Fatalf("second import: %v", err)
	}
	entries, err := registry.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d, entries = %+v", len(entries), entries)
	}
}

func TestImportPluginMCPServersPreservesTestStateOnReimport(t *testing.T) {
	registry := NewRegistry(t.TempDir() + "/clients.json")
	imports := []PluginMCPImport{{PluginID: "espressif", PluginName: "Espressif", DeclaredName: "docs", Active: true}}
	entries, err := ImportPluginMCPServers(registry, imports)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if _, err := registry.MarkTested(entries[0].ID, StatusConnected, "connected", 3, 2); err != nil {
		t.Fatalf("MarkTested: %v", err)
	}
	imports[0].Active = false
	stored, err := ImportPluginMCPServers(registry, imports)
	if err != nil {
		t.Fatalf("reimport: %v", err)
	}
	entry := stored[0]
	if entry.Status != StatusConnected || entry.DiscoveredToolCount != 3 || entry.DiscoveredResourceCount != 2 || entry.LastTestTimestamp == "" {
		t.Fatalf("test state not preserved: %+v", entry)
	}
	if entry.Active {
		t.Fatalf("Active should update from import")
	}
}
