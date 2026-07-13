// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestListContextBackupsMetadataOmitsTranscript verifies the behavior covered by list context
// backups metadata omits transcript.
func TestListContextBackupsMetadataOmitsTranscript(t *testing.T) {
	root := t.TempDir()
	sess := New().WithWorkspaceRoot(root)
	dir := filepath.Join(ContextBackupBaseDir(root), "session-"+sanitizeContextBackupComponent(sess.SessionID))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir backup dir: %v", err)
	}
	snapshot := ContextBackupSnapshot{
		SessionID:          sess.SessionID,
		CreatedAt:          "2026-05-03T00:00:00Z",
		Reason:             "reserve_compact",
		TaskKind:           "debug",
		CurrentTokens:      1234,
		RequiredFreeTokens: 5678,
		MessageCount:       2,
		Messages: []types.ConversationMessage{
			types.NewUserText("secret transcript text"),
			types.NewAssistant([]types.ContentBlock{types.NewTextBlock("assistant transcript text")}),
		},
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	path := filepath.Join(dir, "20260503T000000.000000000Z-reserve-compact.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write backup: %v", err)
	}

	backups, err := ListContextBackups(root, sess.SessionID)
	if err != nil {
		t.Fatalf("ListContextBackups: %v", err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %d, want 1", len(backups))
	}
	encoded, err := json.Marshal(backups[0])
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}
	if strings.Contains(string(encoded), "secret transcript text") {
		t.Fatalf("metadata leaked transcript content: %s", encoded)
	}
	if backups[0].Reason != "reserve_compact" || backups[0].MessageCount != 2 {
		t.Fatalf("metadata = %+v", backups[0])
	}
}

// TestRestoreContextBackupReplacesMessages verifies the behavior covered by restore context
// backup replaces messages.
func TestRestoreContextBackupReplacesMessages(t *testing.T) {
	sess := New()
	_ = sess.PushUserText("current message")
	snapshot := &ContextBackupSnapshot{
		SessionID: sess.SessionID,
		Messages: []types.ConversationMessage{
			types.NewUserText("restored message"),
		},
	}

	if err := RestoreContextBackup(sess, snapshot); err != nil {
		t.Fatalf("RestoreContextBackup: %v", err)
	}
	if len(sess.Messages) != 1 || !strings.Contains(sess.Messages[0].TextContent(), "restored message") {
		t.Fatalf("messages not restored: %#v", sess.Messages)
	}
	if sess.Compaction != nil {
		t.Fatalf("compaction metadata should be cleared after restore: %#v", sess.Compaction)
	}
}
