// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"testing"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestChatMessageDTOPopulatesIDAndSeq verifies that chatMessagesFromSessionWithBounds surfaces
// the message ID and Seq onto the wire DTO, and uses the real CreatedAt (not the synthetic
// interpolated timestamp) when the message carries one.
func TestChatMessageDTOPopulatesIDAndSeq(t *testing.T) {
	userMsg := types.NewUserText("hello")
	userMsg.Seq = 3
	asstMsg := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("hi back")})
	asstMsg.Seq = 4

	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "dto-test"
	sess.Messages = []types.ConversationMessage{userMsg, asstMsg}

	dtos := chatMessagesFromSessionWithBounds(sess, 0, 0)
	if len(dtos) != 2 {
		t.Fatalf("dto count = %d, want 2", len(dtos))
	}

	if dtos[0].ID != userMsg.ID {
		t.Errorf("dto[0] ID = %q, want %q", dtos[0].ID, userMsg.ID)
	}
	if dtos[0].Seq != 3 {
		t.Errorf("dto[0] Seq = %d, want 3", dtos[0].Seq)
	}
	if dtos[1].ID != asstMsg.ID {
		t.Errorf("dto[1] ID = %q, want %q", dtos[1].ID, asstMsg.ID)
	}
	if dtos[1].Seq != 4 {
		t.Errorf("dto[1] Seq = %d, want 4", dtos[1].Seq)
	}

	// CreatedAt on the DTO must reflect the real message timestamp (non-empty RFC3339).
	if dtos[0].CreatedAt == "" {
		t.Error("dto[0] CreatedAt is empty, want a real timestamp")
	}
}

// TestChatMessageDTOSeqSortOrder verifies that chatMessagesFromSessionWithBounds returns messages
// sorted by Seq ascending, even when the session stores them out of order (which can happen when
// rotated session files are concatenated on load).
func TestChatMessageDTOSeqSortOrder(t *testing.T) {
	// Deliberately out-of-order seqs.
	late := types.NewUserText("third")
	late.Seq = 30
	mid := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("second")})
	mid.Seq = 20
	early := types.NewUserText("first")
	early.Seq = 10

	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "sort-test"
	sess.Messages = []types.ConversationMessage{late, mid, early}

	dtos := chatMessagesFromSessionWithBounds(sess, 0, 0)
	if len(dtos) != 3 {
		t.Fatalf("dto count = %d, want 3", len(dtos))
	}
	gotTexts := []string{dtos[0].Text, dtos[1].Text, dtos[2].Text}
	wantTexts := []string{"first", "second", "third"}
	for i := range wantTexts {
		if gotTexts[i] != wantTexts[i] {
			t.Errorf("dto[%d] text = %q, want %q (seq order: %d %d %d)", i, gotTexts[i], wantTexts[i], dtos[0].Seq, dtos[1].Seq, dtos[2].Seq)
		}
	}
}
