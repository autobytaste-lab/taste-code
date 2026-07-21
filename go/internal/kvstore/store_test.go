// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package kvstore

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultPathIsUserGlobal(t *testing.T) {
	path, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath returned error: %v", err)
	}
	if strings.TrimSpace(path) == "" {
		t.Fatalf("DefaultPath returned empty path")
	}
	wantSuffix := filepath.Join("tastecode", "badger-kv")
	if !strings.HasSuffix(path, wantSuffix) {
		t.Fatalf("DefaultPath = %q, want suffix %q", path, wantSuffix)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if rel, err := filepath.Rel(cwd, path); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		t.Fatalf("DefaultPath = %q is under current workspace %q", path, cwd)
	}
}

func TestOpenCreatesDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "badger-kv")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open returned error: %v", err)
	}
	defer store.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected store directory to exist: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("store path %q is not a directory", path)
	}
}

func TestOpenSamePathSharesLiveDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "badger-kv")
	first, err := Open(path)
	if err != nil {
		t.Fatalf("Open first store returned error: %v", err)
	}
	defer first.Close()
	second, err := Open(path)
	if err != nil {
		t.Fatalf("Open second store returned error: %v", err)
	}
	defer second.Close()

	if err := first.PutString("shared", "key", "value"); err != nil {
		t.Fatalf("first PutString returned error: %v", err)
	}
	got, found, err := second.GetString("shared", "key")
	if err != nil {
		t.Fatalf("second GetString returned error: %v", err)
	}
	if !found || got != "value" {
		t.Fatalf("second store read %q found=%v, want value true", got, found)
	}

	if err := first.Close(); err != nil {
		t.Fatalf("first Close returned error: %v", err)
	}
	if err := second.PutString("shared", "after-first-close", "still-open"); err != nil {
		t.Fatalf("second PutString after first close returned error: %v", err)
	}
	got, found, err = second.GetString("shared", "after-first-close")
	if err != nil {
		t.Fatalf("second GetString after first close returned error: %v", err)
	}
	if !found || got != "still-open" {
		t.Fatalf("second store after first close read %q found=%v, want still-open true", got, found)
	}
}

func TestPutGetDeleteBytes(t *testing.T) {
	store := openTestStore(t)
	if err := store.Put("runtime-cache", "answer", []byte("forty-two")); err != nil {
		t.Fatalf("Put returned error: %v", err)
	}
	got, found, err := store.Get("runtime-cache", "answer")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !found {
		t.Fatalf("Get found=false, want true")
	}
	if string(got) != "forty-two" {
		t.Fatalf("Get value = %q, want %q", string(got), "forty-two")
	}
	got[0] = 'F'
	gotAgain, found, err := store.Get("runtime-cache", "answer")
	if err != nil {
		t.Fatalf("second Get returned error: %v", err)
	}
	if !found || string(gotAgain) != "forty-two" {
		t.Fatalf("stored value was mutated through returned slice: found=%v value=%q", found, string(gotAgain))
	}
	if err := store.Delete("runtime-cache", "answer"); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	_, found, err = store.Get("runtime-cache", "answer")
	if err != nil {
		t.Fatalf("Get after Delete returned error: %v", err)
	}
	if found {
		t.Fatalf("Get after Delete found=true, want false")
	}
}

func TestMissingKeyReturnsFoundFalse(t *testing.T) {
	store := openTestStore(t)
	value, found, err := store.Get("runtime-cache", "missing")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if found {
		t.Fatalf("Get found=true, want false")
	}
	if value != nil {
		t.Fatalf("Get missing value = %v, want nil", value)
	}
}

func TestValidationRejectsInvalidNamespaceAndKey(t *testing.T) {
	store := openTestStore(t)
	cases := []struct {
		name      string
		namespace string
		key       string
	}{
		{name: "empty namespace", namespace: "", key: "key"},
		{name: "space namespace", namespace: "   ", key: "key"},
		{name: "empty key", namespace: "namespace", key: ""},
		{name: "space key", namespace: "namespace", key: "   "},
		{name: "separator namespace", namespace: "bad\x00namespace", key: "key"},
		{name: "separator key", namespace: "namespace", key: "bad\x00key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := store.Put(tc.namespace, tc.key, []byte("value"))
			if err == nil {
				t.Fatalf("Put returned nil error for invalid namespace/key")
			}
		})
	}
}

func TestEmptyValueRoundTrip(t *testing.T) {
	store := openTestStore(t)
	if err := store.Put("runtime-cache", "empty", []byte{}); err != nil {
		t.Fatalf("Put empty value returned error: %v", err)
	}
	got, found, err := store.Get("runtime-cache", "empty")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if !found {
		t.Fatalf("Get found=false, want true")
	}
	if !bytes.Equal(got, []byte{}) {
		t.Fatalf("Get value = %v, want empty byte slice", got)
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "badger-kv"))
	if err != nil {
		t.Fatalf("Open test store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("Close test store: %v", err)
		}
	})
	return store
}

func TestStringHelpersRoundTrip(t *testing.T) {
	store := openTestStore(t)
	if err := store.PutString("providers", "active", "openai"); err != nil {
		t.Fatalf("PutString returned error: %v", err)
	}
	got, found, err := store.GetString("providers", "active")
	if err != nil {
		t.Fatalf("GetString returned error: %v", err)
	}
	if !found {
		t.Fatalf("GetString found=false, want true")
	}
	if got != "openai" {
		t.Fatalf("GetString = %q, want %q", got, "openai")
	}
}

func TestJSONHelpersRoundTrip(t *testing.T) {
	store := openTestStore(t)
	type profile struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	want := profile{Provider: "openai", Model: "gpt-4.1"}
	if err := store.PutJSON("profiles", "default", want); err != nil {
		t.Fatalf("PutJSON returned error: %v", err)
	}
	var got profile
	found, err := store.GetJSON("profiles", "default", &got)
	if err != nil {
		t.Fatalf("GetJSON returned error: %v", err)
	}
	if !found {
		t.Fatalf("GetJSON found=false, want true")
	}
	if got != want {
		t.Fatalf("GetJSON = %#v, want %#v", got, want)
	}
}

func TestGetJSONMissingDoesNotMutateTarget(t *testing.T) {
	store := openTestStore(t)
	target := struct {
		Name string `json:"name"`
	}{Name: "unchanged"}
	found, err := store.GetJSON("profiles", "missing", &target)
	if err != nil {
		t.Fatalf("GetJSON returned error: %v", err)
	}
	if found {
		t.Fatalf("GetJSON found=true, want false")
	}
	if target.Name != "unchanged" {
		t.Fatalf("target mutated to %q", target.Name)
	}
}

func TestGetJSONDecodeError(t *testing.T) {
	store := openTestStore(t)
	if err := store.PutString("profiles", "bad-json", "not-json"); err != nil {
		t.Fatalf("PutString returned error: %v", err)
	}
	var target struct {
		Name string `json:"name"`
	}
	found, err := store.GetJSON("profiles", "bad-json", &target)
	if err == nil {
		t.Fatalf("GetJSON returned nil error for invalid JSON")
	}
	if !found {
		t.Fatalf("GetJSON found=false, want true for invalid stored JSON")
	}
	if !strings.Contains(err.Error(), "unmarshal kvstore json") {
		t.Fatalf("GetJSON error = %q, want unmarshal context", err.Error())
	}
}

func TestNamespaceIsolationAndList(t *testing.T) {
	store := openTestStore(t)
	if err := store.PutString("namespace-a", "shared", "a"); err != nil {
		t.Fatalf("PutString namespace-a returned error: %v", err)
	}
	if err := store.PutString("namespace-b", "shared", "b"); err != nil {
		t.Fatalf("PutString namespace-b returned error: %v", err)
	}
	if err := store.PutString("namespace-a", "second", "2"); err != nil {
		t.Fatalf("PutString second returned error: %v", err)
	}
	gotA, found, err := store.GetString("namespace-a", "shared")
	if err != nil || !found || gotA != "a" {
		t.Fatalf("namespace-a shared = %q found=%v err=%v", gotA, found, err)
	}
	gotB, found, err := store.GetString("namespace-b", "shared")
	if err != nil || !found || gotB != "b" {
		t.Fatalf("namespace-b shared = %q found=%v err=%v", gotB, found, err)
	}
	entries, err := store.List("namespace-a")
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	got := map[string]string{}
	for _, entry := range entries {
		if entry.Namespace != "namespace-a" {
			t.Fatalf("List returned namespace %q, want namespace-a", entry.Namespace)
		}
		got[entry.Key] = string(entry.Value)
	}
	want := map[string]string{"shared": "a", "second": "2"}
	if len(got) != len(want) {
		t.Fatalf("List entries = %#v, want %#v", got, want)
	}
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("List key %q = %q, want %q", key, got[key], value)
		}
	}
}

func TestDeleteNamespaceRemovesOnlyThatNamespace(t *testing.T) {
	store := openTestStore(t)
	if err := store.PutString("delete-me", "one", "1"); err != nil {
		t.Fatalf("PutString one returned error: %v", err)
	}
	if err := store.PutString("delete-me", "two", "2"); err != nil {
		t.Fatalf("PutString two returned error: %v", err)
	}
	if err := store.PutString("keep-me", "one", "1"); err != nil {
		t.Fatalf("PutString keep returned error: %v", err)
	}
	if err := store.DeleteNamespace("delete-me"); err != nil {
		t.Fatalf("DeleteNamespace returned error: %v", err)
	}
	entries, err := store.List("delete-me")
	if err != nil {
		t.Fatalf("List delete-me returned error: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("delete-me entries = %#v, want empty", entries)
	}
	got, found, err := store.GetString("keep-me", "one")
	if err != nil {
		t.Fatalf("GetString keep returned error: %v", err)
	}
	if !found || got != "1" {
		t.Fatalf("keep-me one = %q found=%v, want 1 true", got, found)
	}
}

func TestTTLEntriesExpire(t *testing.T) {
	store := openTestStore(t)
	if err := store.PutStringWithTTL("ttl", "short", "value", 25*time.Millisecond); err != nil {
		t.Fatalf("PutStringWithTTL returned error: %v", err)
	}
	got, found, err := store.GetString("ttl", "short")
	if err != nil {
		t.Fatalf("GetString before expiry returned error: %v", err)
	}
	if !found || got != "value" {
		t.Fatalf("before expiry got %q found=%v, want value true", got, found)
	}
	time.Sleep(75 * time.Millisecond)
	_, found, err = store.GetString("ttl", "short")
	if err != nil {
		t.Fatalf("GetString after expiry returned error: %v", err)
	}
	if found {
		t.Fatalf("after expiry found=true, want false")
	}
}

func TestTTLRejectsNonPositiveDuration(t *testing.T) {
	store := openTestStore(t)
	if err := store.PutWithTTL("ttl", "zero", []byte("value"), 0); err == nil {
		t.Fatalf("PutWithTTL accepted zero TTL")
	}
	if err := store.PutStringWithTTL("ttl", "negative", "value", -time.Second); err == nil {
		t.Fatalf("PutStringWithTTL accepted negative TTL")
	}
	if err := store.PutJSONWithTTL("ttl", "zero-json", map[string]string{"k": "v"}, 0); err == nil {
		t.Fatalf("PutJSONWithTTL accepted zero TTL")
	}
}

func TestCloseIsIdempotentAndOperationsAfterCloseFail(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "badger-kv"))
	if err != nil {
		t.Fatalf("Open returned error: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("first Close returned error: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("second Close returned error: %v", err)
	}
	if err := store.PutString("closed", "key", "value"); err == nil {
		t.Fatalf("PutString after Close returned nil error")
	}
	if _, _, err := store.GetString("closed", "key"); err == nil {
		t.Fatalf("GetString after Close returned nil error")
	}
}

func TestNilStoreCloseIsSafe(t *testing.T) {
	var store *Store
	if err := store.Close(); err != nil {
		t.Fatalf("nil Store Close returned error: %v", err)
	}
}

func TestStoreListPrefixReturnsOnlyMatchingKeysInOrder(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	for _, key := range []string{"stream/a/002", "stream/a/001", "stream/b/001"} {
		if err := store.Put("turnstream", key, []byte(key)); err != nil {
			t.Fatalf("Put(%q) error = %v", key, err)
		}
	}

	entries, err := store.ListPrefix("turnstream", "stream/a/")
	if err != nil {
		t.Fatalf("ListPrefix() error = %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}
	if entries[0].Key != "stream/a/001" || entries[1].Key != "stream/a/002" {
		t.Fatalf("entries not ordered by key: %#v", entries)
	}
}
