package turnstream

import (
	"encoding/json"
	"testing"
)

func TestMaterializerBuildsAssistantTextView(t *testing.T) {
	events := []Event{
		testEvent("event-001", 1, "Hello, "),
		testEvent("event-002", 2, "world"),
	}
	views, invalidations, err := MaterializeTurn(events, MaterializeOptions{AuthorizedModelProducerID: "model-a"})
	if err != nil {
		t.Fatalf("MaterializeTurn() error = %v", err)
	}
	assistant := views.Assistants["assistant-1"]
	if assistant.Text != "Hello, world" {
		t.Fatalf("assistant.Text = %q, want %q", assistant.Text, "Hello, world")
	}
	if assistant.ViewVersion != 2 {
		t.Fatalf("assistant.ViewVersion = %d, want 2", assistant.ViewVersion)
	}
	if len(invalidations) != 4 {
		t.Fatalf("len(invalidations) = %d, want 4", len(invalidations))
	}
}

func TestMaterializerRejectsUnauthorizedAssistantDelta(t *testing.T) {
	event := testEvent("event-001", 1, "bad")
	event.ProducerID = "tool-a"
	event.ProducerType = ProducerToolRunner
	views, _, err := MaterializeTurn([]Event{event}, MaterializeOptions{AuthorizedModelProducerID: "model-a"})
	if err != nil {
		t.Fatalf("MaterializeTurn() error = %v", err)
	}
	if got := views.Assistants["assistant-1"].Text; got != "" {
		t.Fatalf("unauthorized delta was materialized: %q", got)
	}
	if len(views.Errors) != 1 {
		t.Fatalf("len(views.Errors) = %d, want 1", len(views.Errors))
	}
}

func TestDecodeAssistantDeltaPayload(t *testing.T) {
	payload, _ := json.Marshal(AssistantDeltaPayload{Text: "hello"})
	got, err := DecodeAssistantDeltaPayload(payload)
	if err != nil {
		t.Fatalf("DecodeAssistantDeltaPayload() error = %v", err)
	}
	if got.Text != "hello" {
		t.Fatalf("Text = %q, want hello", got.Text)
	}
}
