// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"path/filepath"
	"testing"
)

// TestTodoStorePathIsScopedBySession verifies the behavior covered by todo store path is
// scoped by session.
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

// TestTodoStorePathFallsBackToPersistenceID verifies the behavior covered by todo store path
// falls back to persistence id.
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

// TestTodoStorePathLegacyFallbackWithoutSession verifies the behavior covered by todo store
// path legacy fallback without session.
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
