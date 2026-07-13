// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package runtimestore persists runtime-adjacent state behind a focused
// infrastructure boundary.
package runtimestore

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"

	_ "modernc.org/sqlite"
)

const sqliteFileName = "runtime.sqlite"

// Store persists small runtime state that should survive process restarts.
type Store struct {
	db          *sql.DB
	kv          *kvstore.Store
	kvNamespace string
}

// DefaultPath returns the workspace-local runtime SQLite path.
func DefaultPath(workspaceRoot string) string {
	root := strings.TrimSpace(workspaceRoot)
	if root == "" {
		if cwd, err := os.Getwd(); err == nil {
			root = cwd
		}
	}
	return filepath.Join(root, ".tastecode", sqliteFileName)
}

// Open opens a store and automatically migrates legacy runtime values when
// Badger is available.
func Open(path string) (*Store, error) {
	return open(path, true)
}

// OpenWithoutMigration opens a store without running the automatic legacy
// runtime-values migration. It is intended for storage inspection workflows.
func OpenWithoutMigration(path string) (*Store, error) {
	return open(path, false)
}

func open(path string, autoMigrate bool) (*Store, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("sqlite path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create runtime sqlite dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	store := &Store{db: db, kvNamespace: RuntimeValuesNamespace(path)}
	if err := store.applySchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if kv, err := openBadgerForSQLitePath(path); err == nil {
		store.kv = kv
		if markerFound, markerErr := store.RuntimeValuesMigrationMarked(); autoMigrate && markerErr == nil && !markerFound {
			if _, migrateErr := store.MigrateRuntimeValuesToBadger(); migrateErr != nil {
				_ = kv.Close()
				store.kv = nil
			}
		}
	}
	return store, nil
}

// Close releases the SQLite and Badger resources used by the store.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	var firstErr error
	if s.kv != nil {
		if err := s.kv.Close(); err != nil {
			firstErr = err
		}
		s.kv = nil
	}
	if s.db != nil {
		if err := s.db.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		s.db = nil
	}
	return firstErr
}

func (s *Store) applySchema() error {
	if _, err := s.db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS runtime_values (
	scope TEXT NOT NULL,
	key TEXT NOT NULL,
	value TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY(scope, key)
)`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS ui_errors (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	kind TEXT NOT NULL DEFAULT '',
	message TEXT NOT NULL,
	stack TEXT NOT NULL DEFAULT '',
	library TEXT NOT NULL DEFAULT '',
	context TEXT NOT NULL DEFAULT '',
	chat_id TEXT NOT NULL DEFAULT '',
	route TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT '',
	timestamp TEXT NOT NULL
)`); err != nil {
		return err
	}
	_, err := s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_ui_errors_timestamp ON ui_errors(timestamp)`)
	return err
}
