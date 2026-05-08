package session

import (
	"path/filepath"
	"testing"
)

func TestTodoStorePathIsScopedBySession(t *testing.T) {
	root := t.TempDir()

	path, err := TodoStorePath(root, "session-123", "")
	if err != nil {
		t.Fatalf("TodoStorePath: %v", err)
	}

	want := filepath.Join(root, ".tastecode", "todos", "session-123", "tastecode-todos.json")
	if path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
}

func TestTodoStorePathFallsBackToPersistenceID(t *testing.T) {
	root := t.TempDir()

	path, err := TodoStorePath(root, "", filepath.Join(root, ".tastecode", "sessions", "hash", "session-abc.jsonl"))
	if err != nil {
		t.Fatalf("TodoStorePath: %v", err)
	}

	want := filepath.Join(root, ".tastecode", "todos", "session-abc", "tastecode-todos.json")
	if path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
}

func TestTodoStorePathLegacyFallbackWithoutSession(t *testing.T) {
	root := t.TempDir()

	path, err := TodoStorePath(root, "", "")
	if err != nil {
		t.Fatalf("TodoStorePath: %v", err)
	}

	want := filepath.Join(root, ".tastecode-todos.json")
	if path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
}
