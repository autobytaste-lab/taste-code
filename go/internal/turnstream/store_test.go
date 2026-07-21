package turnstream

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

func TestStoreAppendAndListTurnEvents(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()

	store := NewStore(kv)
	first := testEvent("event-001", 1, "Hello, ")
	second := testEvent("event-002", 2, "world")
	if err := store.Append(first); err != nil {
		t.Fatalf("Append(first) error = %v", err)
	}
	if err := store.Append(second); err != nil {
		t.Fatalf("Append(second) error = %v", err)
	}

	events, err := store.ListTurnEvents("workspace", "chat-a", "turn-1")
	if err != nil {
		t.Fatalf("ListTurnEvents() error = %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("len(events) = %d, want 2", len(events))
	}
	if string(events[0].Payload) != `{"text":"Hello, "}` || string(events[1].Payload) != `{"text":"world"}` {
		t.Fatalf("events not replayed in order: %#v", events)
	}
}

func TestStoreAppendRejectsInvalidEvent(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()

	store := NewStore(kv)
	if err := store.Append(Event{}); err == nil {
		t.Fatal("Append(Event{}) succeeded")
	}
}

func testEvent(eventID string, seq uint64, text string) Event {
	return Event{
		SchemaVersion:      SchemaVersion,
		Codec:              CodecJSON,
		EventID:            eventID,
		WorkspaceID:        "workspace",
		SessionID:          "chat-a",
		TurnID:             "turn-1",
		ProducerID:         "model-a",
		ProducerType:       ProducerModelStream,
		ProducerSeq:        seq,
		EventType:          EventAssistantContentDelta,
		CreatedAt:          "2026-07-21T00:00:00Z",
		AssistantMessageID: "assistant-1",
		Payload:            []byte(`{"text":"` + text + `"}`),
	}
}
