package webui

import (
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

func TestTurnEventHubRetainsBoundedHistoryByEventCount(t *testing.T) {
	hub := newTurnEventHub()
	for i := 0; i < turnEventHubMaxRetainedEvents+128; i++ {
		hub.Publish(streamEvent{Type: "text", Text: "x"})
	}
	if got := hub.EventCount(); got != turnEventHubMaxRetainedEvents {
		t.Fatalf("EventCount() = %d, want %d", got, turnEventHubMaxRetainedEvents)
	}
	if got := hub.LastSeq(); got != int64(turnEventHubMaxRetainedEvents+128) {
		t.Fatalf("LastSeq() = %d", got)
	}
	if got := hub.RetainedStartSeq(); got != 128 {
		t.Fatalf("RetainedStartSeq() = %d, want 128", got)
	}
	snapshot := hub.Snapshot()
	if len(snapshot) != turnEventHubMaxRetainedEvents {
		t.Fatalf("Snapshot len = %d", len(snapshot))
	}
	if snapshot[0].Seq != 129 {
		t.Fatalf("first retained seq = %d, want 129", snapshot[0].Seq)
	}

	replay, unsubscribe := hub.Subscribe(0)
	defer unsubscribe()
	for i := 0; i < turnEventHubMaxRetainedEvents; i++ {
		select {
		case event := <-replay:
			if i == 0 && event.Seq != 129 {
				t.Fatalf("first replay seq = %d, want 129", event.Seq)
			}
		default:
			t.Fatalf("replay ended at %d events", i)
		}
	}
}

func TestTurnEventHubRetainsBoundedHistoryByEstimatedBytes(t *testing.T) {
	hub := newTurnEventHub()
	chunk := strings.Repeat("x", 256*1024)
	for i := 0; i < 32; i++ {
		hub.Publish(streamEvent{Type: "text", Text: chunk})
	}
	if got := hub.EventCount(); got >= 32 {
		t.Fatalf("EventCount() = %d, want byte cap to prune history", got)
	}
	if hub.RetainedStartSeq() == 0 {
		t.Fatal("RetainedStartSeq() = 0, want pruning to advance retained start")
	}
}

func TestPersistentTurnEventSinkDoesNotRetainCanonicalEventLog(t *testing.T) {
	sink := newPersistentTurnEventSink(nil, persistentTurnScope{
		WorkspaceID:               "workspace",
		SessionID:                 "chat",
		TurnID:                    "turn",
		AuthorizedModelProducerID: "model-stream",
	})
	start, ok := sink.canonicalEvent(streamEvent{Type: "start"})
	if !ok {
		t.Fatal("canonical start not produced")
	}
	if _, _, err := sink.materializeEventLocked(start); err != nil {
		t.Fatalf("materialize start: %v", err)
	}
	for _, text := range []string{"hello", " ", "world"} {
		event, ok := sink.canonicalEvent(streamEvent{Type: "text", Text: text})
		if !ok {
			t.Fatalf("canonical text %q not produced", text)
		}
		if _, _, err := sink.materializeEventLocked(event); err != nil {
			t.Fatalf("materialize text: %v", err)
		}
	}
	done, ok := sink.canonicalEvent(streamEvent{Type: "done"})
	if !ok {
		t.Fatal("canonical done not produced")
	}
	views, _, err := sink.materializeEventLocked(done)
	if err != nil {
		t.Fatalf("materialize done: %v", err)
	}
	if views.Turn.Status != "completed" {
		t.Fatalf("turn status = %q, want completed", views.Turn.Status)
	}
	assistant := views.Assistants["assistant"]
	if assistant.Text != "hello world" {
		t.Fatalf("assistant text = %q", assistant.Text)
	}
	if len(assistant.TypedParts) != 1 || assistant.TypedParts[0] != (turnstream.Part{Type: "markdown", Text: "hello world"}) {
		t.Fatalf("assistant typed parts = %#v", assistant.TypedParts)
	}
}
