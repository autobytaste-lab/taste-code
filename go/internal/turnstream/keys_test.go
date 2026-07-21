package turnstream

import "testing"

func TestStreamEventKey(t *testing.T) {
	key := StreamEventKey("ws", "session", "turn", "event")
	want := "stream/v1/ws/ws/session/session/turn/turn/event/event"
	if key != want {
		t.Fatalf("StreamEventKey() = %q, want %q", key, want)
	}
}

func TestStreamTurnPrefix(t *testing.T) {
	prefix := StreamTurnPrefix("ws", "session", "turn")
	want := "stream/v1/ws/ws/session/session/turn/turn/event/"
	if prefix != want {
		t.Fatalf("StreamTurnPrefix() = %q, want %q", prefix, want)
	}
}

func TestViewAssistantKey(t *testing.T) {
	key := ViewAssistantKey("ws", "session", "turn", "assistant")
	want := "view/v1/ws/ws/session/session/turn/turn/assistant/assistant"
	if key != want {
		t.Fatalf("ViewAssistantKey() = %q, want %q", key, want)
	}
}
