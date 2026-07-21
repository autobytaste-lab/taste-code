package turnstream

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

func TestStoreSaveAndLoadTurnViews(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()
	store := NewStore(kv)

	events := []Event{testEvent("event-001", 1, "Hello")}
	views, _, err := MaterializeTurn(events, MaterializeOptions{AuthorizedModelProducerID: "model-a"})
	if err != nil {
		t.Fatalf("MaterializeTurn() error = %v", err)
	}
	if err := store.SaveTurnViews(views); err != nil {
		t.Fatalf("SaveTurnViews() error = %v", err)
	}

	assistant, found, err := store.GetAssistantView("workspace", "chat-a", "turn-1", "assistant-1")
	if err != nil {
		t.Fatalf("GetAssistantView() error = %v", err)
	}
	if !found {
		t.Fatal("assistant view not found")
	}
	if assistant.Text != "Hello" {
		t.Fatalf("assistant.Text = %q, want Hello", assistant.Text)
	}
}
