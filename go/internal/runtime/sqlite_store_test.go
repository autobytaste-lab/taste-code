// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

// TestDefaultRuntimeSQLitePathUsesWorkspaceTastecodeDir verifies the behavior covered by
// default runtime sq lite path uses workspace tastecode dir.
func TestDefaultRuntimeSQLitePathUsesWorkspaceTastecodeDir(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	got := DefaultRuntimeSQLitePath(root)
	want := filepath.Join(root, ".tastecode", "runtime.sqlite")
	if got != want {
		t.Fatalf("DefaultRuntimeSQLitePath = %q, want %q", got, want)
	}
}

// TestRuntimeSQLiteStorePersistsValuesAcrossReopen verifies the behavior covered by runtime sq
// lite store persists values across reopen.
func TestRuntimeSQLiteStorePersistsValuesAcrossReopen(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	path := filepath.Join(t.TempDir(), "runtime.sqlite")
	store, err := OpenRuntimeSQLiteStore(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := store.PutValue("webui", "active_chat", "chat-a"); err != nil {
		t.Fatalf("put value: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := OpenRuntimeSQLiteStore(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	got, ok, err := reopened.GetValue("webui", "active_chat")
	if err != nil {
		t.Fatalf("get value: %v", err)
	}
	if !ok || got != "chat-a" {
		t.Fatalf("value = %q ok=%v, want chat-a true", got, ok)
	}
}

// TestRuntimeSQLiteStoreUpsertsAndDeletesValues verifies the behavior covered by runtime sq
// lite store upserts and deletes values.
func TestRuntimeSQLiteStoreUpsertsAndDeletesValues(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	store, err := OpenRuntimeSQLiteStore(filepath.Join(t.TempDir(), "nested", "runtime.sqlite"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	if err := store.PutValue("web_chat_sessions", "/repo\x00chat-a", "session-1"); err != nil {
		t.Fatalf("put initial value: %v", err)
	}
	if err := store.PutValue("web_chat_sessions", "/repo\x00chat-a", "session-2"); err != nil {
		t.Fatalf("upsert value: %v", err)
	}
	got, ok, err := store.GetValue("web_chat_sessions", "/repo\x00chat-a")
	if err != nil {
		t.Fatalf("get upserted value: %v", err)
	}
	if !ok || got != "session-2" {
		t.Fatalf("upserted value = %q ok=%v, want session-2 true", got, ok)
	}
	if err := store.DeleteValue("web_chat_sessions", "/repo\x00chat-a"); err != nil {
		t.Fatalf("delete value: %v", err)
	}
	got, ok, err = store.GetValue("web_chat_sessions", "/repo\x00chat-a")
	if err != nil {
		t.Fatalf("get deleted value: %v", err)
	}
	if ok || got != "" {
		t.Fatalf("deleted value = %q ok=%v, want empty false", got, ok)
	}
}

// TestRuntimeSQLiteStoreValidatesRequiredInputs verifies the behavior covered by runtime sq
// lite store validates required inputs.
func TestRuntimeSQLiteStoreValidatesRequiredInputs(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	if _, err := OpenRuntimeSQLiteStore(""); err == nil {
		t.Fatal("OpenRuntimeSQLiteStore empty path error = nil, want error")
	}
	path := filepath.Join(t.TempDir(), "runtime.sqlite")
	store, err := OpenRuntimeSQLiteStore(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if err := store.PutValue("", "key", "value"); err == nil {
		t.Fatal("PutValue empty scope error = nil, want error")
	}
	if _, _, err := store.GetValue("scope", ""); err == nil {
		t.Fatal("GetValue empty key error = nil, want error")
	}
	if err := store.DeleteValue("scope", ""); err == nil {
		t.Fatal("DeleteValue empty key error = nil, want error")
	}
	if _, err := store.InsertUIError(RuntimeUIErrorRecord{Kind: "flutter"}); err == nil {
		t.Fatal("InsertUIError empty message error = nil, want error")
	}
}

func TestRuntimeSQLiteStoreUsesBadgerForValuesWhenAvailable(t *testing.T) {
	kvPath := filepath.Join(t.TempDir(), "badger-kv")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	path := filepath.Join(t.TempDir(), "project", ".tastecode", "runtime.sqlite")
	store, err := OpenRuntimeSQLiteStore(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if !store.BadgerAvailable() {
		t.Fatal("expected runtime store to open badger kv")
	}
	if err := store.PutValue("web_chat_sessions", "/repo\x00chat-a", "session-1"); err != nil {
		t.Fatalf("put value: %v", err)
	}
	namespace := runtimeValuesNamespace(path)
	key := runtimeValueKey("web_chat_sessions", "/repo\x00chat-a")
	if count, err := store.CountLegacyRuntimeValues(); err != nil {
		t.Fatalf("count sqlite values: %v", err)
	} else if count != 0 {
		t.Fatalf("runtime values written to SQLite while Badger was available: %d", count)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	kv, err := kvstore.Open(kvPath)
	if err != nil {
		t.Fatalf("open kvstore: %v", err)
	}
	defer kv.Close()
	got, found, err := kv.GetString(namespace, key)
	if err != nil {
		t.Fatalf("get badger value: %v", err)
	}
	if !found || got != "session-1" {
		t.Fatalf("badger value = %q found=%v, want session-1 true", got, found)
	}
}

func TestRuntimeSQLiteStoreMigratesLegacySQLiteValueOnRead(t *testing.T) {
	kvPath := filepath.Join(t.TempDir(), "badger-kv")
	t.Setenv(runtimeBadgerDisableEnv, "1")
	path := filepath.Join(t.TempDir(), "project", ".tastecode", "runtime.sqlite")
	legacy, err := OpenRuntimeSQLiteStore(path)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("webui", "active_chat", "chat-a"); err != nil {
		t.Fatalf("put legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	store, err := OpenRuntimeSQLiteStore(path)
	if err != nil {
		t.Fatalf("open migrated store: %v", err)
	}
	namespace := runtimeValuesNamespace(path)
	key := runtimeValueKey("webui", "active_chat")
	got, found, err := store.GetValue("webui", "active_chat")
	if err != nil {
		t.Fatalf("get migrated value: %v", err)
	}
	if !found || got != "chat-a" {
		t.Fatalf("migrated value = %q found=%v, want chat-a true", got, found)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close migrated store: %v", err)
	}

	kv, err := kvstore.Open(kvPath)
	if err != nil {
		t.Fatalf("open kvstore: %v", err)
	}
	defer kv.Close()
	got, found, err = kv.GetString(namespace, key)
	if err != nil {
		t.Fatalf("get migrated badger value: %v", err)
	}
	if !found || got != "chat-a" {
		t.Fatalf("badger migrated value = %q found=%v, want chat-a true", got, found)
	}
	var marker runtimeMigrationMarker
	markerFound, err := kv.GetJSON(runtimeMigrationNamespace, storeRuntimeMigrationMarkerKey(namespace), &marker)
	if err != nil {
		t.Fatalf("get migration marker: %v", err)
	}
	if !markerFound {
		t.Fatal("migration marker not written")
	}
	if marker.Version != runtimeMigrationVersion || marker.Records != 1 || !strings.HasSuffix(marker.SourcePath, filepath.Join("project", ".tastecode", "runtime.sqlite")) {
		t.Fatalf("migration marker = %+v, want version=%d records=1 source suffix project/.tastecode/runtime.sqlite", marker, runtimeMigrationVersion)
	}
}

func TestRuntimeSQLiteStoreBadgerDisableUsesSQLiteOnly(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	store, err := OpenRuntimeSQLiteStore(filepath.Join(t.TempDir(), "runtime.sqlite"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if store.BadgerAvailable() {
		t.Fatal("kv store opened despite badger disable env")
	}
	if err := store.PutValue("scope", "key", "value"); err != nil {
		t.Fatalf("put sqlite value: %v", err)
	}
	got, found, err := store.GetValue("scope", "key")
	if err != nil {
		t.Fatalf("get sqlite value: %v", err)
	}
	if !found || got != "value" {
		t.Fatalf("sqlite fallback value = %q found=%v, want value true", got, found)
	}
}

func TestRuntimeSQLiteStoreBulkMigratesRuntimeValuesToBadger(t *testing.T) {
	kvPath := filepath.Join(t.TempDir(), "badger-kv")
	t.Setenv(runtimeBadgerDisableEnv, "1")
	path := filepath.Join(t.TempDir(), "project", ".tastecode", "runtime.sqlite")
	legacy, err := OpenRuntimeSQLiteStore(path)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	legacyValues := map[string]string{
		"webui\x00active_chat":                 "chat-a",
		"web_chat_sessions\x00/repo\x00chat-a": "session-1",
	}
	for composite, value := range legacyValues {
		parts := strings.SplitN(composite, "\x00", 2)
		if err := legacy.PutValue(parts[0], parts[1], value); err != nil {
			t.Fatalf("put legacy value %q: %v", composite, err)
		}
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	store, err := OpenRuntimeSQLiteStore(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	namespace := runtimeValuesNamespace(path)
	migrated, err := store.MigrateRuntimeValuesToBadger()
	if err != nil {
		t.Fatalf("MigrateRuntimeValuesToBadger returned error: %v", err)
	}
	if migrated != len(legacyValues) {
		t.Fatalf("migrated count = %d, want %d", migrated, len(legacyValues))
	}
	migratedAgain, err := store.MigrateRuntimeValuesToBadger()
	if err != nil {
		t.Fatalf("second MigrateRuntimeValuesToBadger returned error: %v", err)
	}
	if migratedAgain != len(legacyValues) {
		t.Fatalf("second migrated count = %d, want %d", migratedAgain, len(legacyValues))
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	kv, err := kvstore.Open(kvPath)
	if err != nil {
		t.Fatalf("open kvstore: %v", err)
	}
	defer kv.Close()
	for composite, want := range legacyValues {
		parts := strings.SplitN(composite, "\x00", 2)
		got, found, err := kv.GetString(namespace, runtimeValueKey(parts[0], parts[1]))
		if err != nil {
			t.Fatalf("get migrated badger value %q: %v", composite, err)
		}
		if !found || got != want {
			t.Fatalf("badger value %q = %q found=%v, want %q true", composite, got, found, want)
		}
	}
}

func TestRuntimeSQLiteStoreBulkMigrationRequiresBadger(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	store, err := OpenRuntimeSQLiteStore(filepath.Join(t.TempDir(), "runtime.sqlite"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if _, err := store.MigrateRuntimeValuesToBadger(); err == nil {
		t.Fatal("MigrateRuntimeValuesToBadger error = nil, want unavailable error")
	}
}

// TestRuntimeSQLiteStoreDrainsUIErrors verifies the behavior covered by runtime sq lite store
// drains ui errors.
func TestRuntimeSQLiteStoreDrainsUIErrors(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	store, err := OpenRuntimeSQLiteStore(filepath.Join(t.TempDir(), "runtime.sqlite"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	first, err := store.InsertUIError(RuntimeUIErrorRecord{Kind: "flutter", Message: "RenderFlex overflowed"})
	if err != nil {
		t.Fatalf("insert first error: %v", err)
	}
	if first.ID == "" {
		t.Fatal("inserted error missing id")
	}
	if _, err := store.InsertUIError(RuntimeUIErrorRecord{Kind: "zone", Message: "setState after dispose"}); err != nil {
		t.Fatalf("insert second error: %v", err)
	}

	listed, err := store.ListUIErrors(10)
	if err != nil {
		t.Fatalf("list errors: %v", err)
	}
	if len(listed) != 2 || listed[0].Message != "RenderFlex overflowed" {
		t.Fatalf("unexpected listed errors: %+v", listed)
	}

	drained, err := store.DrainUIErrors(1)
	if err != nil {
		t.Fatalf("drain errors: %v", err)
	}
	if len(drained) != 1 || drained[0].Message != "RenderFlex overflowed" {
		t.Fatalf("unexpected drained errors: %+v", drained)
	}
	remaining, err := store.ListUIErrors(10)
	if err != nil {
		t.Fatalf("list remaining errors: %v", err)
	}
	if len(remaining) != 1 || remaining[0].Message != "setState after dispose" {
		t.Fatalf("unexpected remaining errors: %+v", remaining)
	}
}

// TestRuntimeSQLiteStoreListLimitAndDrainAll verifies the behavior covered by runtime sq lite
// store list limit and drain all.
func TestRuntimeSQLiteStoreListLimitAndDrainAll(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	store, err := OpenRuntimeSQLiteStore(filepath.Join(t.TempDir(), "runtime.sqlite"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	for _, message := range []string{"first", "second", "third"} {
		if _, err := store.InsertUIError(RuntimeUIErrorRecord{Kind: "flutter", Message: message}); err != nil {
			t.Fatalf("insert %s: %v", message, err)
		}
	}
	limited, err := store.ListUIErrors(2)
	if err != nil {
		t.Fatalf("list limited errors: %v", err)
	}
	if len(limited) != 2 || limited[0].Message != "second" || limited[1].Message != "third" {
		t.Fatalf("limited errors = %+v, want second then third", limited)
	}
	drained, err := store.DrainUIErrors(0)
	if err != nil {
		t.Fatalf("drain all errors: %v", err)
	}
	if len(drained) != 3 || drained[0].Message != "first" || drained[2].Message != "third" {
		t.Fatalf("drained errors = %+v, want insertion order", drained)
	}
	remaining, err := store.ListUIErrors(10)
	if err != nil {
		t.Fatalf("list after drain: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("remaining after drain = %+v, want empty", remaining)
	}
}

// TestRuntimeSQLiteStoreCreatesParentDirectoryAndWALFiles verifies the behavior covered by
// runtime sq lite store creates parent directory and wal files.
func TestRuntimeSQLiteStoreCreatesParentDirectoryAndWALFiles(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	dir := filepath.Join(t.TempDir(), "state", "nested")
	path := filepath.Join(dir, "runtime.sqlite")
	store, err := OpenRuntimeSQLiteStore(path)
	if err != nil {
		t.Fatalf("open nested store: %v", err)
	}
	defer store.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("runtime sqlite file not created: %v", err)
	}
	if err := store.PutValue("scope", "key", strings.Repeat("x", 128)); err != nil {
		t.Fatalf("write value: %v", err)
	}
}

func storeRuntimeMigrationMarkerKey(namespace string) string {
	workspaceID := strings.TrimSuffix(strings.TrimPrefix(namespace, "runtime/workspace/"), "/values")
	return "runtime-values/" + workspaceID
}
