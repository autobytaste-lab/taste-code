// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "github.com/autobytaste-lab/tastecode-go/internal/runtimestore"

const (
	runtimeBadgerDisableEnv = runtimestore.BadgerDisableEnv
	runtimeBadgerPathEnv    = runtimestore.BadgerPathEnv
)

const (
	runtimeMigrationNamespace = runtimestore.MigrationNamespace
	runtimeMigrationVersion   = runtimestore.MigrationVersion
)

type runtimeMigrationMarker = runtimestore.MigrationMarker

// RuntimeSQLiteStore is retained as a source-compatible alias. New code should
// depend on runtimestore.Store directly.
type RuntimeSQLiteStore = runtimestore.Store

// RuntimeUIErrorRecord is retained as a source-compatible alias. New code
// should use runtimestore.UIErrorRecord directly.
type RuntimeUIErrorRecord = runtimestore.UIErrorRecord

// DefaultRuntimeSQLitePath returns the workspace-local runtime SQLite path.
func DefaultRuntimeSQLitePath(workspaceRoot string) string {
	return runtimestore.DefaultPath(workspaceRoot)
}

// OpenRuntimeSQLiteStore opens the runtime state store.
func OpenRuntimeSQLiteStore(path string) (*RuntimeSQLiteStore, error) {
	return runtimestore.Open(path)
}

func openRuntimeSQLiteStore(path string, autoMigrate bool) (*RuntimeSQLiteStore, error) {
	if autoMigrate {
		return runtimestore.Open(path)
	}
	return runtimestore.OpenWithoutMigration(path)
}

func badgerDisabled() bool {
	return runtimestore.BadgerDisabled()
}

func runtimeValuesNamespace(sqlitePath string) string {
	return runtimestore.RuntimeValuesNamespace(sqlitePath)
}

func runtimeValueKey(scope, key string) string {
	return runtimestore.RuntimeValueKey(scope, key)
}
