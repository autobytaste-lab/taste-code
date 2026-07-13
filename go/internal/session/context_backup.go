// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ContextBackupSnapshot is the on-disk checkpoint written before aggressive
// proactive compaction. Messages are intentionally omitted from list metadata.
type ContextBackupSnapshot struct {
	SessionID          string                      `json:"session_id"`
	CreatedAt          string                      `json:"created_at"`
	Reason             string                      `json:"reason"`
	TaskKind           string                      `json:"task_kind"`
	CurrentTokens      int                         `json:"current_tokens"`
	RequiredFreeTokens int                         `json:"required_free_tokens"`
	MessageCount       int                         `json:"message_count"`
	Messages           []types.ConversationMessage `json:"messages"`
}

// ContextBackupMetadata is safe to display in command output.
type ContextBackupMetadata struct {
	ID                 string `json:"id"`
	Path               string `json:"path"`
	SessionID          string `json:"session_id"`
	CreatedAt          string `json:"created_at"`
	Reason             string `json:"reason"`
	TaskKind           string `json:"task_kind"`
	CurrentTokens      int    `json:"current_tokens"`
	RequiredFreeTokens int    `json:"required_free_tokens"`
	MessageCount       int    `json:"message_count"`
}

// ContextBackupBaseDir returns the workspace-local directory that stores
// pre-compaction context snapshots. Backups live under the workspace instead of
// the global session store so they are easy to inspect, copy, or delete with the
// project that produced them.
func ContextBackupBaseDir(workspaceRoot string) string {
	return filepath.Join(workspaceRoot, ".tastecode", "context-backups")
}

// ListContextBackups returns metadata for saved context backups, newest first.
//
// When sessionID is provided, only that session's backup directory is scanned.
// When it is empty, all session-* backup directories in the workspace are
// searched. The returned metadata intentionally excludes message bodies so CLI
// list commands can display backup history without loading entire transcripts.
func ListContextBackups(workspaceRoot string, sessionID string) ([]ContextBackupMetadata, error) {
	baseDir := ContextBackupBaseDir(workspaceRoot)
	var paths []string
	if strings.TrimSpace(sessionID) != "" {
		dir := filepath.Join(baseDir, "session-"+sanitizeContextBackupComponent(sessionID))
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
				paths = append(paths, filepath.Join(dir, entry.Name()))
			}
		}
	} else {
		sessionDirs, err := os.ReadDir(baseDir)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		for _, dir := range sessionDirs {
			if !dir.IsDir() || !strings.HasPrefix(dir.Name(), "session-") {
				continue
			}
			entries, err := os.ReadDir(filepath.Join(baseDir, dir.Name()))
			if err != nil {
				return nil, err
			}
			for _, entry := range entries {
				if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
					paths = append(paths, filepath.Join(baseDir, dir.Name(), entry.Name()))
				}
			}
		}
	}
	sort.Strings(paths)
	metadata := make([]ContextBackupMetadata, 0, len(paths))
	for _, path := range paths {
		item, err := ReadContextBackupMetadata(path)
		if err != nil {
			return nil, err
		}
		metadata = append(metadata, item)
	}
	sort.SliceStable(metadata, func(i, j int) bool {
		return metadata[i].CreatedAt > metadata[j].CreatedAt
	})
	return metadata, nil
}

// ReadContextBackupMetadata loads the lightweight, display-safe fields from a
// backup file. It avoids unmarshalling full conversation messages unless the
// stored message_count is missing and the count must be recovered for older
// backup files.
func ReadContextBackupMetadata(path string) (ContextBackupMetadata, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ContextBackupMetadata{}, err
	}
	var payload struct {
		SessionID          string          `json:"session_id"`
		CreatedAt          string          `json:"created_at"`
		Reason             string          `json:"reason"`
		TaskKind           string          `json:"task_kind"`
		CurrentTokens      int             `json:"current_tokens"`
		RequiredFreeTokens int             `json:"required_free_tokens"`
		MessageCount       int             `json:"message_count"`
		Messages           json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return ContextBackupMetadata{}, err
	}
	messageCount := payload.MessageCount
	if messageCount == 0 && len(payload.Messages) > 0 {
		var messages []json.RawMessage
		if err := json.Unmarshal(payload.Messages, &messages); err == nil {
			messageCount = len(messages)
		}
	}
	id := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return ContextBackupMetadata{
		ID:                 id,
		Path:               path,
		SessionID:          payload.SessionID,
		CreatedAt:          payload.CreatedAt,
		Reason:             payload.Reason,
		TaskKind:           payload.TaskKind,
		CurrentTokens:      payload.CurrentTokens,
		RequiredFreeTokens: payload.RequiredFreeTokens,
		MessageCount:       messageCount,
	}, nil
}

// ReadContextBackupSnapshot loads a full backup, including conversation
// messages, for restore operations. It backfills MessageCount for snapshots
// produced before the explicit message_count field existed.
func ReadContextBackupSnapshot(path string) (*ContextBackupSnapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var snapshot ContextBackupSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	if snapshot.MessageCount == 0 {
		snapshot.MessageCount = len(snapshot.Messages)
	}
	return &snapshot, nil
}

// FindContextBackup resolves a user-provided backup identifier to metadata.
// The identifier may be the short backup ID, the full backup path, or a suffix
// of the path, matching the forms commonly copied from list command output.
func FindContextBackup(workspaceRoot string, sessionID string, id string) (ContextBackupMetadata, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ContextBackupMetadata{}, fmt.Errorf("backup id is required")
	}
	backups, err := ListContextBackups(workspaceRoot, sessionID)
	if err != nil {
		return ContextBackupMetadata{}, err
	}
	for _, backup := range backups {
		if backup.ID == id || strings.HasSuffix(backup.Path, id) || backup.Path == id {
			return backup, nil
		}
	}
	return ContextBackupMetadata{}, fmt.Errorf("context backup %q not found", id)
}

// RestoreContextBackup replaces the session transcript with the messages from a
// backup snapshot. Restored messages are passed through the same repair pipeline
// used when loading sessions so malformed tool-use/tool-result pairs do not get
// reintroduced, and prior compaction metadata is cleared because the transcript
// is no longer compacted.
func RestoreContextBackup(sess *Session, snapshot *ContextBackupSnapshot) error {
	if sess == nil {
		return fmt.Errorf("session is nil")
	}
	if snapshot == nil {
		return fmt.Errorf("context backup snapshot is nil")
	}
	messages := make([]types.ConversationMessage, len(snapshot.Messages))
	copy(messages, snapshot.Messages)
	sess.Messages = RepairMalformedMessages(messages)
	sess.Compaction = nil
	touch(sess)
	return nil
}

// sanitizeContextBackupComponent implements the sanitize context backup component operation.
func sanitizeContextBackupComponent(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	sanitized := strings.Trim(b.String(), "-")
	if sanitized == "" {
		return "unknown"
	}
	return sanitized
}
