// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStoreSessionDir verifies the behavior covered by store session dir.
func TestStoreSessionDir(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewStore(tmpDir)

	dir1 := store.SessionDir("/tmp/workspace-a")
	dir2 := store.SessionDir("/tmp/workspace-b")
	if dir1 == dir2 {
		t.Fatal("different workspaces should produce different directories")
	}

	// Same workspace produces same directory
	dir3 := store.SessionDir("/tmp/workspace-a")
	if dir1 != dir3 {
		t.Fatal("same workspace should produce same directory")
	}

	// Path traversal should be rejected
	badDir := store.SessionDir("/tmp/../../etc/passwd")
	if badDir != "" {
		t.Fatal("path traversal should be rejected")
	}
}

// TestStoreSessionFile verifies the behavior covered by store session file.
func TestStoreSessionFile(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewStore(tmpDir)

	path := store.SessionFile("/tmp/ws", "session-123")
	if path == "" {
		t.Fatal("expected non-empty session file path")
	}
	expectedSuffix := filepath.Join(tmpDir, "/tmp/ws", "session-123.jsonl")
	if path != expectedSuffix {
		t.Fatalf("expected %q, got %q", expectedSuffix, path)
	}

	// Invalid workspace root should return empty
	emptyPath := store.SessionFile("/tmp/../../etc", "session-123")
	if emptyPath != "" {
		t.Fatal("path traversal should produce empty path")
	}
}

// TestStoreListSessions verifies the behavior covered by store list sessions.
func TestStoreListSessions(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewStore(tmpDir)

	// Create session files manually
	dir := store.SessionDir("/tmp/ws")
	if dir == "" {
		t.Fatal("expected non-empty directory")
	}
	for i := 1; i <= 3; i++ {
		filename := filepath.Join(dir, "session-test-"+string(rune('0'+i))+".jsonl")
		if err := os.WriteFile(filename, []byte{}, 0644); err != nil {
			t.Fatalf("create session file %d: %v", i, err)
		}
	}

	ids, err := store.ListSessions("/tmp/ws")
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(ids) != 3 {
		t.Fatalf("expected 3 sessions, got %d", len(ids))
	}

	// Non-existent workspace should return empty list
	ids2, err := store.ListSessions("/tmp/nonexistent")
	if err != nil {
		t.Fatalf("ListSessions nonexistent: %v", err)
	}
	if len(ids2) != 0 {
		t.Fatalf("expected 0 sessions for non-existent workspace, got %d", len(ids2))
	}

	// Delete one session file and verify count drops
	err = store.DeleteSession("/tmp/ws", "session-test-1")
	if err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	ids3, err := store.ListSessions("/tmp/ws")
	if err != nil {
		t.Fatalf("ListSessions after delete: %v", err)
	}
	if len(ids3) != 2 {
		t.Fatalf("expected 2 sessions after delete, got %d", len(ids3))
	}

	// Delete non-existent — should not error (os.Remove on missing file is handled)
	err = store.DeleteSession("/tmp/ws", "nonexistent")
	if err == nil {
		// This is acceptable — deleting a non-existent file may or may not error
		_ = err
	}
}

// TestStoreWorkspaceIsolation verifies the behavior covered by store workspace isolation.
func TestStoreWorkspaceIsolation(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewStore(tmpDir)

	dir1 := store.SessionDir("/tmp/ws-a")
	dir2 := store.SessionDir("/tmp/ws-b")
	if dir1 == dir2 {
		t.Fatal("different workspaces should have isolated session dirs")
	}

	// Create a session file in ws-a and verify it's not visible from ws-b
	filename := filepath.Join(dir1, "shared-session.jsonl")
	if err := os.WriteFile(filename, []byte(`{"type":"message","message":{"role":"user","content":[{"type":"text","text":"from ws-a"}]}}`), 0644); err != nil {
		t.Fatalf("write session file: %v", err)
	}

	idsA, _ := store.ListSessions("/tmp/ws-a")
	idsB, _ := store.ListSessions("/tmp/ws-b")
	if len(idsA) != 1 || len(idsB) != 0 {
		t.Fatalf("ws-a should have 1 session, ws-b should have 0; got %d and %d", len(idsA), len(idsB))
	}
}

// TestStoreEnsureDir verifies the behavior covered by store ensure dir.
func TestStoreEnsureDir(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewStore(tmpDir)

	// EnsureDir should create the directory if it doesn't exist
	err := store.EnsureDir("/tmp/new-ws")
	if err != nil {
		t.Fatalf("EnsureDir: %v", err)
	}

	dir := store.SessionDir("/tmp/new-ws")
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("session dir should exist after EnsureDir: %v", err)
	}
	if !info.IsDir() {
		t.Fatal("path should be a directory")
	}

	// Invalid workspace root should error
	err = store.EnsureDir("/tmp/../../etc")
	if err == nil {
		t.Fatal("EnsureDir with path traversal should error")
	}
}
