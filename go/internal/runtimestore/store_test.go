// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtimestore

import (
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

func TestStorePersistsSQLiteValuesAcrossReopen(t *testing.T) {
	t.Setenv(BadgerDisableEnv, "1")
	path := filepath.Join(t.TempDir(), "state", "runtime.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := store.PutValue("webui", "active_chat", "chat-a"); err != nil {
		t.Fatalf("put value: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	got, found, err := reopened.GetValue("webui", "active_chat")
	if err != nil {
		t.Fatalf("get value: %v", err)
	}
	if !found || got != "chat-a" {
		t.Fatalf("value = %q found=%v, want chat-a true", got, found)
	}
}

func TestStoreWritesRuntimeValuesToBadgerWhenAvailable(t *testing.T) {
	kvPath := filepath.Join(t.TempDir(), "badger")
	t.Setenv(BadgerPathEnv, kvPath)
	path := filepath.Join(t.TempDir(), "project", ".tastecode", "runtime.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if !store.BadgerAvailable() {
		t.Fatal("expected Badger to be available")
	}
	if err := store.PutValue("scope", "key", "value"); err != nil {
		t.Fatalf("put value: %v", err)
	}
	if count, err := store.CountLegacyRuntimeValues(); err != nil {
		t.Fatalf("count SQLite values: %v", err)
	} else if count != 0 {
		t.Fatalf("SQLite value count = %d, want 0", count)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	kv, err := kvstore.Open(kvPath)
	if err != nil {
		t.Fatalf("open Badger verification store: %v", err)
	}
	defer kv.Close()
	got, found, err := kv.GetString(RuntimeValuesNamespace(path), RuntimeValueKey("scope", "key"))
	if err != nil {
		t.Fatalf("get Badger value: %v", err)
	}
	if !found || got != "value" {
		t.Fatalf("Badger value = %q found=%v, want value true", got, found)
	}
}

func TestStoreAutomaticallyMigratesLegacyRuntimeValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project", ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")
	t.Setenv(BadgerDisableEnv, "1")
	legacy, err := Open(path)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("scope", "key", "legacy"); err != nil {
		t.Fatalf("put legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	t.Setenv(BadgerDisableEnv, "")
	t.Setenv(BadgerPathEnv, kvPath)
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open migrating store: %v", err)
	}
	defer store.Close()
	got, found, err := store.GetValue("scope", "key")
	if err != nil {
		t.Fatalf("get migrated value: %v", err)
	}
	if !found || got != "legacy" {
		t.Fatalf("migrated value = %q found=%v, want legacy true", got, found)
	}
	marked, err := store.RuntimeValuesMigrationMarked()
	if err != nil {
		t.Fatalf("get migration marker: %v", err)
	}
	if !marked {
		t.Fatal("migration marker was not written")
	}
}

func TestStoreDrainsUIErrorsInInsertionOrder(t *testing.T) {
	t.Setenv(BadgerDisableEnv, "1")
	store, err := Open(filepath.Join(t.TempDir(), "runtime.sqlite"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	for _, message := range []string{"first", "second"} {
		if _, err := store.InsertUIError(UIErrorRecord{Kind: "flutter", Message: message}); err != nil {
			t.Fatalf("insert %q: %v", message, err)
		}
	}

	drained, err := store.DrainUIErrors(1)
	if err != nil {
		t.Fatalf("drain UI errors: %v", err)
	}
	if len(drained) != 1 || drained[0].Message != "first" {
		t.Fatalf("drained errors = %+v, want first", drained)
	}
	remaining, err := store.ListUIErrors(10)
	if err != nil {
		t.Fatalf("list UI errors: %v", err)
	}
	if len(remaining) != 1 || remaining[0].Message != "second" {
		t.Fatalf("remaining errors = %+v, want second", remaining)
	}
}
