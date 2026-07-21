// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtimestore

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

const (
	// BadgerDisableEnv disables the runtime Badger store when truthy.
	BadgerDisableEnv = "TASTECODE_BADGER_KV_DISABLE"
	// BadgerPathEnv overrides the runtime Badger store path.
	BadgerPathEnv = "TASTECODE_BADGER_KV_PATH"
)

const (
	// MigrationNamespace stores runtime migration markers.
	MigrationNamespace = "migration"
	// MigrationVersion is the current runtime storage migration version.
	MigrationVersion = 1
)

// MigrationMarker records a completed legacy-to-Badger migration.
type MigrationMarker struct {
	SourcePath string `json:"source_path"`
	Version    int    `json:"version"`
	MigratedAt string `json:"migrated_at"`
	Records    int    `json:"records"`
}

// BadgerDisabled reports whether runtime Badger storage is disabled by the environment.
func BadgerDisabled() bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(BadgerDisableEnv)))
	return value == "1" || value == "true" || value == "yes" || value == "on"
}

// RuntimeValuesNamespace returns the Badger namespace associated with a runtime SQLite path.
func RuntimeValuesNamespace(sqlitePath string) string {
	return kvstore.RuntimeValuesNamespaceForSQLitePath(sqlitePath)
}

// RuntimeValueKey encodes a scoped runtime value key.
func RuntimeValueKey(scope, key string) string {
	return kvstore.MustEncodeCompositeKey(scope, key)
}

// BadgerAvailable reports whether this store has an open Badger backend.
func (s *Store) BadgerAvailable() bool {
	return s != nil && s.kv != nil
}

// KV returns the underlying Badger KV store when runtime Badger storage is available.
func (s *Store) KV() *kvstore.Store {
	if s == nil {
		return nil
	}
	return s.kv
}

// RuntimeValuesMigrationMarked reports whether this store's runtime-values
// migration marker exists.
func (s *Store) RuntimeValuesMigrationMarked() (bool, error) {
	if s == nil || s.kv == nil {
		return false, nil
	}
	_, found, err := s.kv.Get(MigrationNamespace, s.runtimeValuesMigrationMarkerKey())
	if err != nil {
		return false, fmt.Errorf("get runtime values migration marker: %w", err)
	}
	return found, nil
}

// CountBadgerEntries counts entries in a namespace whose keys match keyPrefix.
func (s *Store) CountBadgerEntries(namespace, keyPrefix string) (int, error) {
	if s == nil || s.kv == nil {
		return 0, fmt.Errorf("runtime badger kv store is unavailable")
	}
	entries, err := s.kv.List(namespace)
	if err != nil {
		return 0, err
	}
	if keyPrefix == "" {
		return len(entries), nil
	}
	count := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Key, keyPrefix) {
			count++
		}
	}
	return count, nil
}

func (s *Store) writeRuntimeValuesMigrationMarker(records int) error {
	if s == nil || s.kv == nil {
		return fmt.Errorf("runtime badger kv store is unavailable")
	}
	marker := MigrationMarker{
		SourcePath: s.sqliteSourcePath(),
		Version:    MigrationVersion,
		MigratedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Records:    records,
	}
	encoded, err := json.Marshal(marker)
	if err != nil {
		return fmt.Errorf("marshal runtime values migration marker: %w", err)
	}
	if err := s.kv.Put(MigrationNamespace, s.runtimeValuesMigrationMarkerKey(), encoded); err != nil {
		return fmt.Errorf("write runtime values migration marker: %w", err)
	}
	return nil
}

func (s *Store) runtimeValuesMigrationMarkerKey() string {
	workspaceID := strings.TrimSuffix(strings.TrimPrefix(s.kvNamespace, "runtime/workspace/"), "/values")
	return "runtime-values/" + workspaceID
}

func (s *Store) sqliteSourcePath() string {
	if s == nil || s.db == nil {
		return ""
	}
	var seq int
	var name, file string
	rows, err := s.db.Query(`PRAGMA database_list`)
	if err != nil {
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&seq, &name, &file); err != nil {
			return ""
		}
		if name == "main" {
			return file
		}
	}
	return ""
}

func openBadgerForSQLitePath(sqlitePath string) (*kvstore.Store, error) {
	workspaceRoot := kvstore.WorkspaceForRuntimeSQLitePath(sqlitePath)
	if BadgerDisabled() {
		return nil, fmt.Errorf("badger kv disabled")
	}
	if path := strings.TrimSpace(os.Getenv(BadgerPathEnv)); path != "" {
		return kvstore.Open(path)
	}
	return kvstore.Open(kvstore.RuntimeBadgerPath(workspaceRoot))
}
