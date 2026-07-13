// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Store legacy: simpler workspace-scoped session directory helpers with path validation and traversal protection (rejects .. in raw input before normalization as primary attack vector).
package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Store manages workspace-isolated session files.
type Store struct {
	basePath string // Root directory for all sessions
}

// NewStore creates a new session store rooted at the given path.
func NewStore(basePath string) *Store {
	return &Store{basePath: basePath}
}

// validateWorkspaceRoot checks that workspaceRoot doesn't contain path traversal attempts.
func validateWorkspaceRoot(root string) bool {
	// Check for .. in raw input BEFORE any normalization — this is the primary attack vector
	if strings.Contains(root, "..") {
		return false
	}
	return true
}

// SessionDir returns the directory path for a specific workspace's sessions.
func (s *Store) SessionDir(workspaceRoot string) string {
	if !validateWorkspaceRoot(workspaceRoot) {
		return "" // Reject paths with traversal attempts
	}
	clean := filepath.Clean(workspaceRoot)
	dir := filepath.Join(s.basePath, clean)
	// Auto-create the directory if it doesn't exist
	if err := os.MkdirAll(dir, 0755); err != nil {
		return ""
	}
	return dir
}

// SessionFile returns the full path to a session file.
func (s *Store) SessionFile(workspaceRoot, sessionID string) string {
	dir := s.SessionDir(workspaceRoot)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, fmt.Sprintf("%s.jsonl", sessionID))
}

// ListSessions returns all session IDs for a given workspace.
func (s *Store) ListSessions(workspaceRoot string) ([]string, error) {
	dir := s.SessionDir(workspaceRoot)
	if dir == "" {
		return nil, fmt.Errorf("invalid workspace root")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil // No sessions yet
		}
		return nil, fmt.Errorf("read session dir: %w", err)
	}

	var ids []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".jsonl") {
			id := strings.TrimSuffix(entry.Name(), ".jsonl")
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// EnsureDir creates the session directory for a workspace if it doesn't exist.
func (s *Store) EnsureDir(workspaceRoot string) error {
	if !validateWorkspaceRoot(workspaceRoot) {
		return fmt.Errorf("invalid workspace root: path traversal detected")
	}
	dir := s.SessionDir(workspaceRoot)
	if dir == "" {
		return fmt.Errorf("cannot create session directory for %q", workspaceRoot)
	}
	return os.MkdirAll(dir, 0755)
}

// DeleteSession removes a session file.
func (s *Store) DeleteSession(workspaceRoot, sessionID string) error {
	path := s.SessionFile(workspaceRoot, sessionID)
	if path == "" {
		return fmt.Errorf("invalid session")
	}
	return os.Remove(path)
}
