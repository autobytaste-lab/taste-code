// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package kvstore

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"path/filepath"
	"testing"
)

func TestWorkspaceIDUsesCleanAbsolutePathHash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project", ".")
	abs, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		t.Fatalf("Abs: %v", err)
	}
	sum := sha256.Sum256([]byte(abs))
	want := hex.EncodeToString(sum[:])
	if got := WorkspaceID(path); got != want {
		t.Fatalf("WorkspaceID = %q, want %q", got, want)
	}
}

func TestRuntimeValuesNamespaceForSQLitePathUsesWorkspaceRoot(t *testing.T) {
	workspace := filepath.Join(t.TempDir(), "project")
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	want := RuntimeValuesNamespace(workspace)
	if got := RuntimeValuesNamespaceForSQLitePath(sqlitePath); got != want {
		t.Fatalf("RuntimeValuesNamespaceForSQLitePath = %q, want %q", got, want)
	}
}

func TestRuntimeValuesNamespaceForNonDefaultSQLitePathUsesParent(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "state")
	sqlitePath := filepath.Join(parent, "custom.sqlite")
	want := RuntimeValuesNamespace(parent)
	if got := RuntimeValuesNamespaceForSQLitePath(sqlitePath); got != want {
		t.Fatalf("RuntimeValuesNamespaceForSQLitePath = %q, want %q", got, want)
	}
}

func TestEncodeCompositeKeyEncodesArbitraryParts(t *testing.T) {
	got, err := EncodeCompositeKey("web_chat_sessions", "/repo\x00chat-a")
	if err != nil {
		t.Fatalf("EncodeCompositeKey returned error: %v", err)
	}
	want := base64.RawURLEncoding.EncodeToString([]byte("web_chat_sessions")) + "." + base64.RawURLEncoding.EncodeToString([]byte("/repo\x00chat-a"))
	if got != want {
		t.Fatalf("EncodeCompositeKey = %q, want %q", got, want)
	}
}

func TestEncodeCompositeKeyValidatesParts(t *testing.T) {
	cases := [][]string{
		{},
		{"scope", ""},
		{"scope", "   "},
	}
	for _, parts := range cases {
		if got, err := EncodeCompositeKey(parts...); err == nil {
			t.Fatalf("EncodeCompositeKey(%q) = %q nil error, want error", parts, got)
		}
	}
}
