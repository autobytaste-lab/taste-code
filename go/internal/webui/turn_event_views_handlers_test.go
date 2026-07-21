// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

func TestHandleTurnAssistantViewReturnsMaterializedView(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()
	store := turnstream.NewStore(kv)
	views, _, err := turnstream.MaterializeTurn([]turnstream.Event{testTurnstreamEventForWebUITest("event-001", "Hello")}, turnstream.MaterializeOptions{AuthorizedModelProducerID: "model-stream"})
	if err != nil {
		t.Fatalf("MaterializeTurn() error = %v", err)
	}
	if err := store.SaveTurnViews(views); err != nil {
		t.Fatalf("SaveTurnViews() error = %v", err)
	}

	srv := newServer(Config{CWD: t.TempDir()})
	srv.turnStreamStoreForTest = store
	handler := srv.routes()
	req := httptest.NewRequest(http.MethodGet, "/api/turn/views/assistant?workspaceId=workspace&sessionId=chat-a&turnId=turn-1&assistantMessageId=assistant-1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var view turnstream.AssistantView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.Text != "Hello" {
		t.Fatalf("view.Text = %q, want Hello", view.Text)
	}
}

func TestHandleTurnRawEventsReturnsEvents(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()
	store := turnstream.NewStore(kv)
	if err := store.Append(testTurnstreamEventForWebUITest("event-001", "Hello")); err != nil {
		t.Fatalf("Append() error = %v", err)
	}

	srv := newServer(Config{CWD: t.TempDir()})
	srv.turnStreamStoreForTest = store
	handler := srv.routes()
	req := httptest.NewRequest(http.MethodGet, "/api/turn/raw-events?workspaceId=workspace&sessionId=chat-a&turnId=turn-1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "assistant.content.delta") {
		t.Fatalf("response missing event: %s", rec.Body.String())
	}
}

func testTurnstreamEventForWebUITest(eventID string, text string) turnstream.Event {
	return turnstream.Event{
		SchemaVersion:      turnstream.SchemaVersion,
		Codec:              turnstream.CodecJSON,
		EventID:            eventID,
		WorkspaceID:        "workspace",
		SessionID:          "chat-a",
		TurnID:             "turn-1",
		ProducerID:         "model-stream",
		ProducerType:       turnstream.ProducerModelStream,
		ProducerSeq:        1,
		EventType:          turnstream.EventAssistantContentDelta,
		CreatedAt:          "2026-07-21T00:00:00Z",
		AssistantMessageID: "assistant-1",
		Payload:            []byte(`{"text":"` + text + `"}`),
	}
}
