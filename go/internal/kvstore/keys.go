// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package kvstore

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WorkspaceID returns the stable hex SHA-256 identifier used to isolate data for
// a workspace-like path in the user-global Badger store.
func WorkspaceID(path string) string {
	path = strings.TrimSpace(path)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = filepath.Clean(path)
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:])
}

// WorkspaceForRuntimeSQLitePath returns the workspace root represented by a
// runtime.sqlite path. The default runtime path lives at
// <workspace>/.tastecode/runtime.sqlite; non-default paths use their parent
// directory as the isolation root.
func WorkspaceForRuntimeSQLitePath(sqlitePath string) string {
	path := strings.TrimSpace(sqlitePath)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = filepath.Clean(path)
	workspace := filepath.Dir(path)
	if filepath.Base(path) == "runtime.sqlite" && filepath.Base(workspace) == ".tastecode" {
		workspace = filepath.Dir(workspace)
	}
	return workspace
}

// RuntimeValuesNamespace returns the namespace for migrated runtime key-value
// rows belonging to workspaceRoot.
func RuntimeValuesNamespace(workspaceRoot string) string {
	return "runtime/workspace/" + WorkspaceID(workspaceRoot) + "/values"
}

// RuntimeValuesNamespaceForSQLitePath returns the runtime values namespace for a
// runtime.sqlite path.
func RuntimeValuesNamespaceForSQLitePath(sqlitePath string) string {
	return RuntimeValuesNamespace(WorkspaceForRuntimeSQLitePath(sqlitePath))
}

// RuntimeBadgerPath returns the workspace-local Badger KV directory for runtime
// state rooted at workspaceRoot.
func RuntimeBadgerPath(workspaceRoot string) string {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		if cwd, err := os.Getwd(); err == nil {
			workspaceRoot = cwd
		}
	}
	if abs, err := filepath.Abs(workspaceRoot); err == nil {
		workspaceRoot = abs
	}
	workspaceRoot = filepath.Clean(workspaceRoot)
	return filepath.Join(workspaceRoot, ".tastecode", "badger-kv")
}

// RuntimeBadgerPathForSQLitePath returns the workspace-local Badger KV directory
// for the workspace represented by a runtime.sqlite path.
func RuntimeBadgerPathForSQLitePath(sqlitePath string) string {
	return RuntimeBadgerPath(WorkspaceForRuntimeSQLitePath(sqlitePath))
}

// SessionTodosNamespace returns the namespace for session-scoped todo JSON
// documents belonging to workspaceRoot.
func SessionTodosNamespace(workspaceRoot string) string {
	return "runtime/workspace/" + WorkspaceID(workspaceRoot) + "/session-todos"
}

// SessionTodoKey returns the key for a session todo JSON document.
func SessionTodoKey(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = "legacy-workspace"
	}
	return MustEncodeCompositeKey(sessionID)
}

// SessionTodosMigrationMarkerKey returns the migration marker key for a session
// todo JSON document in workspaceRoot.
func SessionTodosMigrationMarkerKey(workspaceRoot, sessionID string) string {
	return "session-todos/" + WorkspaceID(workspaceRoot) + "/" + SessionTodoKey(sessionID)
}

// EncodeCompositeKey creates a safe Badger key from arbitrary text parts. It is
// intended for logical composite keys whose original parts may contain the
// Store's reserved key separator or path separators.
func EncodeCompositeKey(parts ...string) (string, error) {
	if len(parts) == 0 {
		return "", fmt.Errorf("at least one key part is required")
	}
	encoded := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return "", fmt.Errorf("key part is required")
		}
		encoded = append(encoded, base64.RawURLEncoding.EncodeToString([]byte(part)))
	}
	return strings.Join(encoded, "."), nil
}

// MustEncodeCompositeKey is a convenience wrapper for call sites that have
// already validated their key parts.
func MustEncodeCompositeKey(parts ...string) string {
	key, err := EncodeCompositeKey(parts...)
	if err != nil {
		panic(err)
	}
	return key
}
