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

func TestPersistentTurnEventSinkMaterializesFinishReason(t *testing.T) {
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
	// vLLM streams the tool-call text first, then the finish (stop) frame
	// carrying the model stop reason. The finish frame must be projected onto
	// the assistant view so the materialized-view retirement path on the
	// client can detect that the assistant message is terminal.
	textInvalidations := sink.Publish(streamEvent{Type: "text", Text: "Calling bash"})
	if len(textInvalidations) == 0 {
		t.Fatal("expected at least one text invalidation")
	}
	finishInvalidations := sink.Publish(streamEvent{Type: "finish", FinishReason: "tool_calls"})
	if len(finishInvalidations) == 0 {
		t.Fatal("expected at least one finish invalidation")
	}
	view, found, err := sink.store.GetAssistantView("workspace", "chat-a", "turn-1", "assistant")
	if err != nil {
		t.Fatalf("GetAssistantView() error = %v", err)
	}
	if !found {
		t.Fatal("assistant view not found")
	}
	if view.Text != "Calling bash" {
		t.Fatalf("view.Text = %q, want \"Calling bash\"", view.Text)
	}
	if view.FinishReason != "tool_calls" {
		t.Fatalf("view.FinishReason = %q, want tool_calls", view.FinishReason)
	}
}
