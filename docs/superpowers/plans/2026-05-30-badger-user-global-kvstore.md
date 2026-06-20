# Badger User-Global KV Store Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a new isolated `go/internal/kvstore` package backed by Badger for user-global, namespaced key-value persistence with byte, string, JSON, TTL, listing, and namespace cleanup APIs.

**Architecture:** The new package owns all Badger-specific code and is not wired into runtime, web UI, config, session, or gateway packages in this version. `Store` wraps `*badger.DB`, validates required namespace/key input, encodes namespace/key into private Badger keys, copies values out of read transactions, and exposes helpers over the byte core. The default path is user-global via `os.UserConfigDir()/tastecode/badger-kv`.

**Tech Stack:** Go 1.26.2, `github.com/dgraph-io/badger/v4`, standard `encoding/json`, `os`, `path/filepath`, `strings`, `sync`, `time`, and Go `testing`.

---

## File structure

- Create `go/internal/kvstore/store.go`
  - Defines `Store`, `Entry`, path/open/close functions, validation helpers, private key encoding/decoding, byte API, string helpers, JSON helpers, TTL behavior, list, and namespace deletion.
- Create `go/internal/kvstore/store_test.go`
  - Covers path behavior, open behavior, byte/string/JSON round trips, validation, namespace isolation, listing, namespace deletion, TTL expiry, and close behavior.
- Modify `go/go.mod`
  - Add `github.com/dgraph-io/badger/v4` as a direct dependency via `go get` or `go mod tidy` after imports exist.
- Modify `go/go.sum`
  - Updated automatically by Go tooling for Badger and its transitive dependencies.

No existing runtime, web UI, config, session, gateway, or CLI files should change.

---

### Task 1: Add package tests for path, open, validation, and byte operations

**Files:**
- Create: `go/internal/kvstore/store_test.go`
- Create later in Task 2: `go/internal/kvstore/store.go`

- [ ] **Step 1: Create the test file with failing tests**

Create `/Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go` with this content:

```go
package kvstore

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
```

- [ ] **Step 2: Run tests to verify they fail before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
```

Expected: FAIL because package `./internal/kvstore` has no implementation files or functions like `DefaultPath`, `Open`, `Store`, `Put`, `Get`, and `Delete` are undefined.

- [ ] **Step 3: Commit the failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test(kvstore): define badger store core behavior"
```

---

### Task 2: Implement open, close, validation, and byte operations

**Files:**
- Create: `go/internal/kvstore/store.go`
- Modify: `go/go.mod`
- Modify: `go/go.sum`
- Test: `go/internal/kvstore/store_test.go`

- [ ] **Step 1: Add the Badger dependency**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go get github.com/dgraph-io/badger/v4
```

Expected: `go.mod` gains `github.com/dgraph-io/badger/v4` and `go.sum` gains Badger checksums.

- [ ] **Step 2: Create the implementation file**

Create `/Users/dev/autobytaste/taste-code/go/internal/kvstore/store.go` with this content:

```go
package kvstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	badger "github.com/dgraph-io/badger/v4"
)

const keySeparator = "\x00"

// Store wraps a Badger database for user-global, namespaced key-value persistence.
type Store struct {
	mu     sync.RWMutex
	db     *badger.DB
	closed bool
}

// Entry is a decoded key-value record returned by List.
type Entry struct {
	Namespace string
	Key       string
	Value     []byte
}

// DefaultPath returns the user-global TasteCode Badger KV directory.
func DefaultPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(configDir, "tastecode", "badger-kv"), nil
}

// OpenDefault opens the store at DefaultPath.
func OpenDefault() (*Store, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return Open(path)
}

// Open opens a Badger-backed Store at path.
func Open(path string) (*Store, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("kvstore path is required")
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, fmt.Errorf("create kvstore dir: %w", err)
	}
	opts := badger.DefaultOptions(path)
	opts.Logger = nil
	db, err := badger.Open(opts)
	if err != nil {
		return nil, fmt.Errorf("open badger kvstore: %w", err)
	}
	return &Store{db: db}, nil
}

// Close releases the underlying Badger database. It is safe to call more than once.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.db == nil {
		s.closed = true
		return nil
	}
	err := s.db.Close()
	s.closed = true
	s.db = nil
	if err != nil {
		return fmt.Errorf("close badger kvstore: %w", err)
	}
	return nil
}

// Put stores value permanently under namespace and key.
func (s *Store) Put(namespace, key string, value []byte) error {
	encoded, err := encodeKey(namespace, key)
	if err != nil {
		return err
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	valueCopy := append([]byte(nil), value...)
	if err := db.Update(func(txn *badger.Txn) error {
		return txn.Set(encoded, valueCopy)
	}); err != nil {
		return fmt.Errorf("put kvstore value namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return nil
}

// PutWithTTL stores value under namespace and key with Badger TTL expiry.
func (s *Store) PutWithTTL(namespace, key string, value []byte, ttl time.Duration) error {
	if ttl <= 0 {
		return fmt.Errorf("ttl must be positive")
	}
	encoded, err := encodeKey(namespace, key)
	if err != nil {
		return err
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	valueCopy := append([]byte(nil), value...)
	if err := db.Update(func(txn *badger.Txn) error {
		entry := badger.NewEntry(encoded, valueCopy).WithTTL(ttl)
		return txn.SetEntry(entry)
	}); err != nil {
		return fmt.Errorf("put ttl kvstore value namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return nil
}

// Get returns a copied value for namespace and key. Missing keys return found=false.
func (s *Store) Get(namespace, key string) ([]byte, bool, error) {
	encoded, err := encodeKey(namespace, key)
	if err != nil {
		return nil, false, err
	}
	db, err := s.database()
	if err != nil {
		return nil, false, err
	}
	var out []byte
	err = db.View(func(txn *badger.Txn) error {
		item, err := txn.Get(encoded)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return badger.ErrKeyNotFound
		}
		if err != nil {
			return err
		}
		return item.Value(func(value []byte) error {
			out = append([]byte(nil), value...)
			return nil
		})
	})
	if errors.Is(err, badger.ErrKeyNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("get kvstore value namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return out, true, nil
}

// Delete removes namespace and key. Missing keys are treated as successful no-ops.
func (s *Store) Delete(namespace, key string) error {
	encoded, err := encodeKey(namespace, key)
	if err != nil {
		return err
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	if err := db.Update(func(txn *badger.Txn) error {
		err := txn.Delete(encoded)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return nil
		}
		return err
	}); err != nil {
		return fmt.Errorf("delete kvstore value namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return nil
}

// List returns all entries in namespace.
func (s *Store) List(namespace string) ([]Entry, error) {
	namespace, err := validatePart("namespace", namespace)
	if err != nil {
		return nil, err
	}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	prefix := []byte(namespace + keySeparator)
	entries := []Entry{}
	if err := db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = true
		iterator := txn.NewIterator(opts)
		defer iterator.Close()
		for iterator.Seek(prefix); iterator.ValidForPrefix(prefix); iterator.Next() {
			item := iterator.Item()
			decodedNamespace, decodedKey, err := decodeKey(item.KeyCopy(nil))
			if err != nil {
				return err
			}
			var copied []byte
			if err := item.Value(func(value []byte) error {
				copied = append([]byte(nil), value...)
				return nil
			}); err != nil {
				return err
			}
			entries = append(entries, Entry{Namespace: decodedNamespace, Key: decodedKey, Value: copied})
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("list kvstore namespace=%q: %w", namespace, err)
	}
	return entries, nil
}

// DeleteNamespace removes all entries in namespace.
func (s *Store) DeleteNamespace(namespace string) error {
	namespace, err := validatePart("namespace", namespace)
	if err != nil {
		return err
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	prefix := []byte(namespace + keySeparator)
	for {
		keys := make([][]byte, 0, 100)
		if err := db.View(func(txn *badger.Txn) error {
			opts := badger.DefaultIteratorOptions
			opts.PrefetchValues = false
			iterator := txn.NewIterator(opts)
			defer iterator.Close()
			for iterator.Seek(prefix); iterator.ValidForPrefix(prefix) && len(keys) < cap(keys); iterator.Next() {
				keys = append(keys, iterator.Item().KeyCopy(nil))
			}
			return nil
		}); err != nil {
			return fmt.Errorf("scan kvstore namespace=%q for delete: %w", namespace, err)
		}
		if len(keys) == 0 {
			return nil
		}
		if err := db.Update(func(txn *badger.Txn) error {
			for _, key := range keys {
				if err := txn.Delete(key); err != nil && !errors.Is(err, badger.ErrKeyNotFound) {
					return err
				}
			}
			return nil
		}); err != nil {
			return fmt.Errorf("delete kvstore namespace=%q: %w", namespace, err)
		}
	}
}

// PutString stores a string value permanently.
func (s *Store) PutString(namespace, key, value string) error {
	return s.Put(namespace, key, []byte(value))
}

// PutStringWithTTL stores a string value with Badger TTL expiry.
func (s *Store) PutStringWithTTL(namespace, key, value string, ttl time.Duration) error {
	return s.PutWithTTL(namespace, key, []byte(value), ttl)
}

// GetString returns a string value for namespace and key.
func (s *Store) GetString(namespace, key string) (string, bool, error) {
	value, found, err := s.Get(namespace, key)
	if err != nil || !found {
		return "", found, err
	}
	return string(value), true, nil
}

// PutJSON marshals and stores value permanently.
func (s *Store) PutJSON(namespace, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal kvstore json namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return s.Put(namespace, key, encoded)
}

// PutJSONWithTTL marshals and stores value with Badger TTL expiry.
func (s *Store) PutJSONWithTTL(namespace, key string, value any, ttl time.Duration) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal ttl kvstore json namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return s.PutWithTTL(namespace, key, encoded, ttl)
}

// GetJSON unmarshals a JSON value into target. Missing keys return found=false.
func (s *Store) GetJSON(namespace, key string, target any) (bool, error) {
	value, found, err := s.Get(namespace, key)
	if err != nil || !found {
		return found, err
	}
	if err := json.Unmarshal(value, target); err != nil {
		return true, fmt.Errorf("unmarshal kvstore json namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return true, nil
}

func (s *Store) database() (*badger.DB, error) {
	if s == nil {
		return nil, fmt.Errorf("kvstore is nil")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed || s.db == nil {
		return nil, fmt.Errorf("kvstore is closed")
	}
	return s.db, nil
}

func encodeKey(namespace, key string) ([]byte, error) {
	namespace, err := validatePart("namespace", namespace)
	if err != nil {
		return nil, err
	}
	key, err = validatePart("key", key)
	if err != nil {
		return nil, err
	}
	return []byte(namespace + keySeparator + key), nil
}

func decodeKey(encoded []byte) (string, string, error) {
	parts := strings.SplitN(string(encoded), keySeparator, 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("decode kvstore key %q: missing separator", string(encoded))
	}
	return parts[0], parts[1], nil
}

func validatePart(name, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	if strings.Contains(value, keySeparator) {
		return "", fmt.Errorf("%s contains reserved separator", name)
	}
	return value, nil
}
```

- [ ] **Step 3: Run gofmt**

```bash
gofmt -w /Users/dev/autobytaste/taste-code/go/internal/kvstore/store.go /Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go
```

Expected: command exits successfully with no output.

- [ ] **Step 4: Run the targeted tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
```

Expected: PASS for `./internal/kvstore`.

- [ ] **Step 5: Commit the core implementation**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/go.mod /Users/dev/autobytaste/taste-code/go/go.sum /Users/dev/autobytaste/taste-code/go/internal/kvstore/store.go /Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat(kvstore): add badger-backed core store"
```

---

### Task 3: Add tests for string helpers, JSON helpers, namespace listing, and namespace deletion

**Files:**
- Modify: `go/internal/kvstore/store_test.go`
- Verify: `go/internal/kvstore/store.go`

- [ ] **Step 1: Append helper and namespace tests**

Append this content to `/Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go`:

```go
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
```

- [ ] **Step 2: Run targeted tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
```

Expected: PASS. If any test fails, fix only the relevant `store.go` behavior while preserving public signatures from the spec.

- [ ] **Step 3: Run gofmt**

```bash
gofmt -w /Users/dev/autobytaste/taste-code/go/internal/kvstore/store.go /Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go
```

Expected: command exits successfully with no output.

- [ ] **Step 4: Re-run targeted tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
```

Expected: PASS.

- [ ] **Step 5: Commit helper and namespace coverage**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/kvstore/store.go /Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test(kvstore): cover helpers and namespace operations"
```

---

### Task 4: Add TTL and close behavior tests, then harden implementation if needed

**Files:**
- Modify: `go/internal/kvstore/store_test.go`
- Modify if tests reveal a gap: `go/internal/kvstore/store.go`

- [ ] **Step 1: Append TTL and close tests**

Append this content to `/Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go`:

```go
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
```

Also add `time` to the import block in `store_test.go`:

```go
import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)
```

- [ ] **Step 2: Run targeted tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
```

Expected: PASS. If the compiler reports `undefined: time`, confirm `time` is present in the test import block exactly as shown.

- [ ] **Step 3: Run gofmt**

```bash
gofmt -w /Users/dev/autobytaste/taste-code/go/internal/kvstore/store.go /Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go
```

Expected: command exits successfully with no output.

- [ ] **Step 4: Re-run targeted tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
```

Expected: PASS.

- [ ] **Step 5: Commit TTL and close coverage**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/kvstore/store.go /Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test(kvstore): cover ttl and close behavior"
```

---

### Task 5: Run final dependency cleanup and verification

**Files:**
- Modify if needed: `go/go.mod`
- Modify if needed: `go/go.sum`
- Verify: `go/internal/kvstore/store.go`
- Verify: `go/internal/kvstore/store_test.go`

- [ ] **Step 1: Tidy Go dependencies**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go mod tidy
```

Expected: command exits successfully. `go.mod` keeps `github.com/dgraph-io/badger/v4` as a direct requirement because `store.go` imports it.

- [ ] **Step 2: Run targeted package tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
```

Expected: PASS.

- [ ] **Step 3: Run broad Go tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./...
```

Expected: PASS. If unrelated pre-existing failures appear outside `go/internal/kvstore`, capture the failing package and error text in the implementation summary and still ensure `go test ./internal/kvstore` passes.

- [ ] **Step 4: Inspect changed files**

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/go/go.mod /Users/dev/autobytaste/taste-code/go/go.sum /Users/dev/autobytaste/taste-code/go/internal/kvstore/store.go /Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go
```

Expected: only `go/go.mod`, `go/go.sum`, `go/internal/kvstore/store.go`, and `go/internal/kvstore/store_test.go` are modified or newly created for implementation.

- [ ] **Step 5: Commit final dependency cleanup if there are uncommitted changes**

If `go mod tidy` or verification changed `go.mod` or `go.sum`, run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/go.mod /Users/dev/autobytaste/taste-code/go/go.sum /Users/dev/autobytaste/taste-code/go/internal/kvstore/store.go /Users/dev/autobytaste/taste-code/go/internal/kvstore/store_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "chore(kvstore): tidy badger dependencies"
```

If there are no uncommitted changes, do not create an empty commit.

---

## Self-review notes

Spec coverage:

- User-global path: Task 1 tests `DefaultPath`; Task 2 implements `os.UserConfigDir()/tastecode/badger-kv`.
- Focused isolated package: File structure and every task only touch `go/internal/kvstore`, `go/go.mod`, and `go/go.sum`.
- Badger-backed store: Task 2 imports `github.com/dgraph-io/badger/v4`, wraps `*badger.DB`, and opens with `Options.Logger = nil`.
- Required namespaces and keys: Task 1 tests invalid input; Task 2 implements `validatePart` and private key encoding.
- Byte API: Task 1 and Task 2 cover `Put`, `Get`, `Delete`, value copying, and missing keys.
- String and JSON helpers: Task 3 tests helper behavior; Task 2 implements the helper methods.
- TTL: Task 4 tests expiry and non-positive rejection; Task 2 implements native Badger TTL writes.
- List and namespace cleanup: Task 3 tests namespace isolation, list, and delete namespace; Task 2 implements prefix scans and chunked deletion.
- Close behavior: Task 4 tests idempotent close and closed-store errors; Task 2 implements guarded close and state checks.
- Verification: Task 5 runs targeted and broad Go tests.

Placeholder scan: no deferred implementation markers are intentionally left in this plan. The implementation code and tests are provided inline.

Type consistency: The plan consistently uses `Store`, `Entry`, `DefaultPath`, `Open`, `OpenDefault`, `Put`, `PutWithTTL`, `Get`, `Delete`, `List`, `DeleteNamespace`, `Close`, `PutString`, `PutStringWithTTL`, `GetString`, `PutJSON`, `PutJSONWithTTL`, and `GetJSON` with the signatures from the approved spec.
