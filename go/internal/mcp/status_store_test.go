// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

func TestMcpStatusStoreMigratesLegacyFileToBadger(t *testing.T) {
	workspace := t.TempDir()
	statusPath := filepath.Join(workspace, ".tastecode", "mcp-status.json")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(mcpBadgerDisableEnv, "1")
	legacySnapshots := []McpServerStatusSnapshot{{
		ServerName: "github",
		Transport:  "stdio",
		State:      "degraded",
		Phase:      "initialize_handshake",
		LastError:  "boom",
		ToolCount:  3,
	}}
	if err := saveMcpStatusStore(statusPath, legacySnapshots); err != nil {
		t.Fatalf("save legacy MCP status: %v", err)
	}

	t.Setenv(mcpBadgerDisableEnv, "")
	t.Setenv(mcpBadgerPathEnv, kvPath)
	loaded, err := loadMcpStatusStore(statusPath)
	if err != nil {
		t.Fatalf("load migrated MCP status: %v", err)
	}
	if got := loaded["github"]; got.LastError != "boom" || got.ToolCount != 3 || got.State != "degraded" {
		t.Fatalf("loaded snapshot = %+v, want migrated legacy snapshot", got)
	}

	kv, err := kvstore.Open(kvPath)
	if err != nil {
		t.Fatalf("open badger: %v", err)
	}
	defer kv.Close()
	badgerLoaded, found, err := loadMcpStatusStoreFromBadger(statusPath, kv)
	if err != nil {
		t.Fatalf("load from badger: %v", err)
	}
	if !found {
		t.Fatal("migrated MCP status not found in badger")
	}
	if got := badgerLoaded["github"]; got.LastError != "boom" {
		t.Fatalf("badger snapshot = %+v, want migrated legacy snapshot", got)
	}
	if _, found, err := kv.Get(mcpStatusNamespace(statusPath), mcpStatusMetaKey); err != nil {
		t.Fatalf("read MCP status metadata: %v", err)
	} else if !found {
		t.Fatal("MCP status metadata key not written")
	}
	if data, found, err := kv.Get(mcpStatusNamespace(statusPath), mcpStatusServerKey("github")); err != nil {
		t.Fatalf("read MCP status per-server key: %v", err)
	} else if !found {
		t.Fatal("MCP status per-server key not written")
	} else if len(data) == 0 {
		t.Fatal("MCP status per-server key has empty data")
	}
	if _, found, err := kv.Get(mcpMigrationNS, mcpStatusMigrationMarkerKey(statusPath)); err != nil {
		t.Fatalf("read migration marker: %v", err)
	} else if !found {
		t.Fatal("MCP status migration marker not written")
	}
}

func TestMcpStatusStoreBadgerWinsOverLegacyFile(t *testing.T) {
	workspace := t.TempDir()
	statusPath := filepath.Join(workspace, ".tastecode", "mcp-status.json")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(mcpBadgerDisableEnv, "1")
	if err := saveMcpStatusStore(statusPath, []McpServerStatusSnapshot{{ServerName: "github", State: "legacy", Transport: "stdio"}}); err != nil {
		t.Fatalf("save legacy status: %v", err)
	}
	t.Setenv(mcpBadgerDisableEnv, "")
	t.Setenv(mcpBadgerPathEnv, kvPath)
	kv, err := kvstore.Open(kvPath)
	if err != nil {
		t.Fatalf("open badger: %v", err)
	}
	if err := saveMcpStatusStoreToBadger(statusPath, []McpServerStatusSnapshot{{ServerName: "github", State: "badger", Transport: "stdio"}}, kv); err != nil {
		kv.Close()
		t.Fatalf("seed badger status: %v", err)
	}
	kv.Close()

	loaded, err := loadMcpStatusStore(statusPath)
	if err != nil {
		t.Fatalf("load MCP status: %v", err)
	}
	if got := loaded["github"].State; got != "badger" {
		t.Fatalf("loaded state = %q, want badger", got)
	}
}

func TestMcpStatusStoreFallsBackToFileWhenBadgerDisabled(t *testing.T) {
	workspace := t.TempDir()
	statusPath := filepath.Join(workspace, ".tastecode", "mcp-status.json")
	t.Setenv(mcpBadgerDisableEnv, "1")

	if err := saveMcpStatusStore(statusPath, []McpServerStatusSnapshot{{ServerName: "local", State: "ready", Transport: "stdio"}}); err != nil {
		t.Fatalf("save file status: %v", err)
	}
	loaded, err := loadMcpStatusStore(statusPath)
	if err != nil {
		t.Fatalf("load file status: %v", err)
	}
	if got := loaded["local"].State; got != "ready" {
		t.Fatalf("loaded state = %q, want ready", got)
	}
}
