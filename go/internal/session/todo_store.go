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
// The environment override is preserved for tests and explicit integrations.
// Without a session ID, callers fall back to the legacy workspace-level file.
func TodoStorePath(workspaceRoot, sessionID, persistencePath string) (string, error) {
	if configured := strings.TrimSpace(os.Getenv("TASTECODE_TODO_STORE")); configured != "" {
		return configured, nil
	}
	workspaceRoot = strings.TrimSpace(workspaceRoot)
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
