// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package teammonitor

import (
	"testing"
	"time"
)

func TestBrokerPublishesAndReplaysFilteredEvents(t *testing.T) {
	broker := NewBroker(3)
	events, unsubscribe := broker.Subscribe(Filter{TeamID: "team-a"})
	defer unsubscribe()

	broker.Publish(Event{Type: EventTeamStarted, TeamID: "team-b"})
	published := broker.Publish(Event{Type: EventAgentStarted, TeamID: "team-a", AgentID: "agent-a"})
	if published.ID == "" || published.Sequence != 2 || published.Timestamp.IsZero() {
		t.Fatalf("missing broker metadata: %#v", published)
	}

	select {
	case got := <-events:
		if got.ID != published.ID {
			t.Fatalf("subscriber event = %#v, want %#v", got, published)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for filtered event")
	}

	replayed, ok := broker.ReplaySince(0, Filter{TeamID: "team-a"})
	if !ok || len(replayed) != 1 || replayed[0].ID != published.ID {
		t.Fatalf("ReplaySince() = %#v, %v", replayed, ok)
	}
}

func TestBrokerRequiresResyncForExpiredCursor(t *testing.T) {
	broker := NewBroker(1)
	broker.Publish(Event{Type: EventTeamStarted, TeamID: "team-a"})
	broker.Publish(Event{Type: EventTeamStarted, TeamID: "team-b"})
	if replayed, ok := broker.ReplaySince(0, Filter{}); ok {
		t.Fatalf("ReplaySince() = %#v, true; want stale cursor", replayed)
	}
}
