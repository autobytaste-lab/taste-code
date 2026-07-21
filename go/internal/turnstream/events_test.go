package turnstream

import "testing"

func TestEventValidateRequiresCanonicalFields(t *testing.T) {
	event := Event{
		SchemaVersion: 1,
		Codec:         CodecJSON,
		EventID:       "01J-test",
		WorkspaceID:   "workspace",
		SessionID:     "chat-a",
		TurnID:        "turn-1",
		ProducerID:    "model-a",
		ProducerType:  ProducerModelStream,
		ProducerSeq:   1,
		EventType:     EventAssistantContentDelta,
		CreatedAt:     "2026-07-21T00:00:00Z",
		Payload:       []byte(`{"text":"hi"}`),
	}
	if err := event.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	event.WorkspaceID = ""
	if err := event.Validate(); err == nil {
		t.Fatal("Validate() succeeded without workspace id")
	}
}

func TestAssistantContentDeltaRequiresAuthorizedModelProducer(t *testing.T) {
	event := Event{
		SchemaVersion:      1,
		Codec:              CodecJSON,
		EventID:            "01J-test",
		WorkspaceID:        "workspace",
		SessionID:          "chat-a",
		TurnID:             "turn-1",
		ProducerID:         "tool-a",
		ProducerType:       ProducerToolRunner,
		ProducerSeq:        1,
		EventType:          EventAssistantContentDelta,
		CreatedAt:          "2026-07-21T00:00:00Z",
		AssistantMessageID: "assistant-1",
		Payload:            []byte(`{"text":"bad"}`),
	}
	if event.AssistantDeltaAuthorized("model-a") {
		t.Fatal("tool runner was authorized to emit assistant content")
	}
	event.ProducerID = "model-a"
	event.ProducerType = ProducerModelStream
	if !event.AssistantDeltaAuthorized("model-a") {
		t.Fatal("model stream producer was not authorized")
	}
}

func TestNewEventIDSortsByLogicalOrder(t *testing.T) {
	first := NewEventID(EventIDParts{TurnEpoch: 1, LogicalTimeUnixNano: 100, ProducerPriority: 20, ProducerID: "model", ProducerSeq: 1, RandomSuffix: "aaa"})
	second := NewEventID(EventIDParts{TurnEpoch: 1, LogicalTimeUnixNano: 100, ProducerPriority: 20, ProducerID: "model", ProducerSeq: 2, RandomSuffix: "aaa"})
	if !(first < second) {
		t.Fatalf("event IDs not lexicographically ordered: %q !< %q", first, second)
	}
}
