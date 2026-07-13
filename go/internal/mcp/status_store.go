// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

const mcpStatusStoreVersion = 1

const (
	mcpBadgerDisableEnv = "TASTECODE_BADGER_KV_DISABLE"
	mcpBadgerPathEnv    = "TASTECODE_BADGER_KV_PATH"
)

const (
	mcpStatusMetaKey     = "__store_meta__"
	mcpMigrationNS       = "migration"
	mcpMigrationVersion  = 1
	mcpStatusMarkerKeyNS = "mcp-status/"
)

type mcpStatusStore struct {
	Version   int                       `json:"version"`
	UpdatedAt string                    `json:"updated_at"`
	Servers   []McpServerStatusSnapshot `json:"servers"`
}

type mcpStatusMigrationMarker struct {
	SourcePath string `json:"source_path"`
	Version    int    `json:"version"`
	MigratedAt string `json:"migrated_at"`
	Records    int    `json:"records"`
}

// loadMcpStatusStore implements the load mcp status store operation.
func loadMcpStatusStore(path string) (map[string]McpServerStatusSnapshot, error) {
	if path == "" {
		return nil, nil
	}
	if kv, err := openMcpBadgerStoreForStatusPath(path); err == nil && kv != nil {
		defer kv.Close()
		loaded, found, err := loadMcpStatusStoreFromBadger(path, kv)
		if err != nil {
			return nil, err
		}
		if found {
			return loaded, nil
		}
		legacy, err := loadMcpStatusStoreFromFile(path)
		if err != nil {
			return nil, err
		}
		if err := saveMcpStatusStoreToBadger(path, snapshotsFromMcpStatusMap(legacy), kv); err != nil {
			return nil, err
		}
		if err := writeMcpStatusMigrationMarker(path, kv, len(legacy)); err != nil {
			return nil, err
		}
		return legacy, nil
	}
	return loadMcpStatusStoreFromFile(path)
}

// saveMcpStatusStore implements the save mcp status store operation.
func saveMcpStatusStore(path string, snapshots []McpServerStatusSnapshot) error {
	if path == "" {
		return nil
	}
	if kv, err := openMcpBadgerStoreForStatusPath(path); err == nil && kv != nil {
		defer kv.Close()
		return saveMcpStatusStoreToBadger(path, snapshots, kv)
	}
	return saveMcpStatusStoreToFile(path, snapshots)
}

func loadMcpStatusStoreFromFile(path string) (map[string]McpServerStatusSnapshot, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read MCP status store: %w", err)
	}
	return decodeMcpStatusStore(data)
}

func saveMcpStatusStoreToFile(path string, snapshots []McpServerStatusSnapshot) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create MCP status store dir: %w", err)
	}
	data, err := encodeMcpStatusStore(snapshots)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write MCP status store: %w", err)
	}
	return nil
}

func loadMcpStatusStoreFromBadger(path string, kv *kvstore.Store) (map[string]McpServerStatusSnapshot, bool, error) {
	if kv == nil {
		return nil, false, nil
	}
	namespace := mcpStatusNamespace(path)
	entries, err := kv.List(namespace)
	if err != nil {
		return nil, false, fmt.Errorf("read MCP status from badger: %w", err)
	}
	out := make(map[string]McpServerStatusSnapshot)
	found := false
	for _, entry := range entries {
		if entry.Key == mcpStatusMetaKey {
			found = true
			continue
		}
		if !strings.HasPrefix(entry.Key, "server/") {
			continue
		}
		found = true
		var snapshot McpServerStatusSnapshot
		if err := json.Unmarshal(entry.Value, &snapshot); err != nil {
			return nil, true, fmt.Errorf("parse MCP status badger server record %q: %w", entry.Key, err)
		}
		if snapshot.ServerName != "" {
			out[snapshot.ServerName] = snapshot
		}
	}
	if found {
		return out, true, nil
	}
	// Backward compatibility for Badger data written by the initial aggregate-key
	// migration draft.
	data, aggregateFound, err := kv.Get("mcp/workspace/"+kvstore.WorkspaceID(mcpStatusWorkspaceRoot(path))+"/status", "status")
	if err != nil {
		return nil, false, fmt.Errorf("read legacy aggregate MCP status from badger: %w", err)
	}
	if !aggregateFound {
		return nil, false, nil
	}
	decoded, err := decodeMcpStatusStore(data)
	if err != nil {
		return nil, true, err
	}
	return decoded, true, nil
}

func saveMcpStatusStoreToBadger(path string, snapshots []McpServerStatusSnapshot, kv *kvstore.Store) error {
	if kv == nil {
		return fmt.Errorf("badger kv store is unavailable")
	}
	namespace := mcpStatusNamespace(path)
	store := mcpStatusStore{
		Version:   mcpStatusStoreVersion,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Servers:   snapshots,
	}
	metaData, err := json.Marshal(store)
	if err != nil {
		return fmt.Errorf("marshal MCP status metadata: %w", err)
	}
	if err := kv.Put(namespace, mcpStatusMetaKey, metaData); err != nil {
		return fmt.Errorf("write MCP status metadata to badger: %w", err)
	}
	for _, snapshot := range snapshots {
		serverName := strings.TrimSpace(snapshot.ServerName)
		if serverName == "" {
			continue
		}
		data, err := json.Marshal(snapshot)
		if err != nil {
			return fmt.Errorf("marshal MCP status server %q: %w", serverName, err)
		}
		if err := kv.Put(namespace, mcpStatusServerKey(serverName), data); err != nil {
			return fmt.Errorf("write MCP status server %q to badger: %w", serverName, err)
		}
	}
	return nil
}

func encodeMcpStatusStore(snapshots []McpServerStatusSnapshot) ([]byte, error) {
	store := mcpStatusStore{
		Version:   mcpStatusStoreVersion,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Servers:   snapshots,
	}
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal MCP status store: %w", err)
	}
	return data, nil
}

func decodeMcpStatusStore(data []byte) (map[string]McpServerStatusSnapshot, error) {
	var store mcpStatusStore
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, fmt.Errorf("parse MCP status store: %w", err)
	}
	out := make(map[string]McpServerStatusSnapshot, len(store.Servers))
	for _, snapshot := range store.Servers {
		if snapshot.ServerName == "" {
			continue
		}
		out[snapshot.ServerName] = snapshot
	}
	return out, nil
}

func snapshotsFromMcpStatusMap(status map[string]McpServerStatusSnapshot) []McpServerStatusSnapshot {
	if len(status) == 0 {
		return nil
	}
	snapshots := make([]McpServerStatusSnapshot, 0, len(status))
	for _, snapshot := range status {
		snapshots = append(snapshots, snapshot)
	}
	return snapshots
}

func writeMcpStatusMigrationMarker(path string, kv *kvstore.Store, records int) error {
	if kv == nil {
		return nil
	}
	marker := mcpStatusMigrationMarker{
		SourcePath: path,
		Version:    mcpMigrationVersion,
		MigratedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Records:    records,
	}
	data, err := json.Marshal(marker)
	if err != nil {
		return err
	}
	return kv.Put(mcpMigrationNS, mcpStatusMigrationMarkerKey(path), data)
}

func mcpStatusMigrationMarkerKey(path string) string {
	return mcpStatusMarkerKeyNS + kvstore.WorkspaceID(mcpStatusWorkspaceRoot(path))
}

func mcpStatusNamespace(path string) string {
	return "runtime/workspace/" + kvstore.WorkspaceID(mcpStatusWorkspaceRoot(path)) + "/mcp-status"
}

func mcpStatusServerKey(serverName string) string {
	return "server/" + kvstore.MustEncodeCompositeKey(serverName)
}

func mcpStatusWorkspaceRoot(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		if cwd, err := os.Getwd(); err == nil {
			return cwd
		}
		return "."
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = filepath.Clean(path)
	dir := filepath.Dir(path)
	if filepath.Base(path) == "mcp-status.json" && filepath.Base(dir) == ".tastecode" {
		return filepath.Dir(dir)
	}
	return dir
}

func openMcpBadgerStoreForStatusPath(statusPath string) (*kvstore.Store, error) {
	if mcpBadgerDisabled() {
		return nil, fmt.Errorf("badger kv disabled")
	}
	if path := strings.TrimSpace(os.Getenv(mcpBadgerPathEnv)); path != "" {
		return kvstore.Open(path)
	}
	return kvstore.Open(kvstore.RuntimeBadgerPath(mcpStatusWorkspaceRoot(statusPath)))
}

func openMcpBadgerStore() (*kvstore.Store, error) {
	return openMcpBadgerStoreForStatusPath("")
}

func mcpBadgerDisabled() bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(mcpBadgerDisableEnv)))
	return value == "1" || value == "true" || value == "yes" || value == "on"
}
