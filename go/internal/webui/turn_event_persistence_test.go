// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

func TestPersistentTurnEventSinkAppendsAndMaterializesText(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()

	sink := newPersistentTurnEventSink(turnstream.NewStore(kv), persistentTurnScope{
		WorkspaceID:               "workspace",
		SessionID:                 "chat-a",
		TurnID:                    "turn-1",
		AuthorizedModelProducerID: "model-stream",
	})
	invalidations := sink.Publish(streamEvent{Type: "text", Text: "Hello"})
	if len(invalidations) == 0 {
		t.Fatal("expected at least one invalidation")
	}
	view, found, err := sink.store.GetAssistantView("workspace", "chat-a", "turn-1", "assistant")
	if err != nil {
		t.Fatalf("GetAssistantView() error = %v", err)
	}
	if !found {
		t.Fatal("assistant view not found")
	}
	if view.Text != "Hello" {
		t.Fatalf("view.Text = %q, want Hello", view.Text)
	}
}
