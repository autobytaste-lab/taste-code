// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const todoStoreFileName = "tastecode-todos.json"

// TodoStorePath returns the todo state file for a session.
//
// Todo state is normally scoped by session so separate conversations in the same
// workspace do not overwrite each other. The environment override is preserved
// for tests and explicit integrations. Without a session ID, callers first try
// to infer one from the session persistence path, then fall back to the legacy
// workspace-level file for backwards compatibility.
func TodoStorePath(workspaceRoot, sessionID, persistencePath string) (string, error) {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	sessionID = strings.TrimSpace(sessionID)
	persistencePath = strings.TrimSpace(persistencePath)
	if configured := strings.TrimSpace(os.Getenv("TASTECODE_TODO_STORE")); configured != "" && workspaceRoot == "" && sessionID == "" && persistencePath == "" {
		return configured, nil
	}
	if workspaceRoot == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		workspaceRoot = cwd
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = sessionIDFromPersistencePath(persistencePath)
	}
	if sessionID == "" {
		return filepath.Join(workspaceRoot, ".tastecode-todos.json"), nil
	}
	return filepath.Join(
		workspaceRoot,
		".tastecode",
		"todos",
		sanitizeTodoStoreSessionID(sessionID),
		todoStoreFileName,
	), nil
}

// sessionIDFromPersistencePath implements the session id from persistence path operation.
func sessionIDFromPersistencePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	if ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	return strings.TrimSpace(base)
}

// sanitizeTodoStoreSessionID implements the sanitize todo store session id operation.
func sanitizeTodoStoreSessionID(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	var builder strings.Builder
	for _, r := range sessionID {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_', r == '.':
			builder.WriteRune(r)
		default:
			builder.WriteByte('_')
		}
	}
	safe := strings.TrimSpace(builder.String())
	if safe == "" || safe == "." || safe == ".." {
		return "session"
	}
	return safe
}
