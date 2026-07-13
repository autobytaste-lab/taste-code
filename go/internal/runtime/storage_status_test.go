// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

func TestOpenRuntimeSQLiteStoreAutomaticallyMigratesRuntimeValues(t *testing.T) {
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("scope", "key", "legacy-value"); err != nil {
		t.Fatalf("put legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}
	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)

	store, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open migrating store: %v", err)
	}
	defer store.Close()
	if !store.BadgerAvailable() {
		t.Fatal("badger store not opened")
	}
	got, found, err := store.GetValue("scope", "key")
	if err != nil {
		t.Fatalf("read badger value: %v", err)
	}
	if !found || got != "legacy-value" {
		t.Fatalf("badger value = %q found=%v, want legacy-value true", got, found)
	}
	marked, err := store.RuntimeValuesMigrationMarked()
	if err != nil {
		t.Fatalf("read migration marker: %v", err)
	}
	if !marked {
		t.Fatal("runtime values migration marker not written")
	}
}

func TestRuntimeStorageStatusToolReportsAndMigrates(t *testing.T) {
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("alpha", "one", "1"); err != nil {
		t.Fatalf("put first legacy value: %v", err)
	}
	if err := legacy.PutValue("beta", "two", "2"); err != nil {
		t.Fatalf("put second legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}
	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)

	exec := NewToolExecutor(workspace)
	input := `{"sqlite_path":` + mustStorageStatusJSON(sqlitePath) + `,"migrate":true}`
	raw, err := exec.Execute(nil, "storage_status", input)
	if err != nil {
		t.Fatalf("storage_status: %v", err)
	}
	var status RuntimeStorageStatus
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatalf("decode status: %v\n%s", err, raw)
	}
	if !status.BadgerEnabled || !status.BadgerAvailable || status.FallbackMode != "badger" {
		t.Fatalf("unexpected badger status: %+v", status)
	}
	if status.RuntimeValuesLegacyCount != 2 || status.RuntimeValuesBadgerCount != 2 || !status.RuntimeValuesMigrationMarked {
		t.Fatalf("unexpected runtime migration status: %+v", status)
	}
	if status.BadgerPath != kvPath {
		t.Fatalf("badger path = %q, want %q", status.BadgerPath, kvPath)
	}

	kv, err := kvstore.Open(kvPath)
	if err != nil {
		t.Fatalf("open kvstore: %v", err)
	}
	defer kv.Close()
	got, found, err := kv.GetString(runtimeValuesNamespace(sqlitePath), runtimeValueKey("beta", "two"))
	if err != nil {
		t.Fatalf("read migrated value: %v", err)
	}
	if !found || got != "2" {
		t.Fatalf("migrated value = %q found=%v, want 2 true", got, found)
	}
}

func TestRuntimeStorageStatusReportsDisabledFallback(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	workspace := t.TempDir()
	status, err := RuntimeStorageStatusForWorkspace(RuntimeStorageStatusOptions{WorkspaceRoot: workspace})
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.BadgerEnabled || status.BadgerAvailable || status.FallbackMode != "sqlite_file" {
		t.Fatalf("unexpected disabled status: %+v", status)
	}
}

func mustStorageStatusJSON(value string) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
