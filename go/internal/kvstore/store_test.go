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
