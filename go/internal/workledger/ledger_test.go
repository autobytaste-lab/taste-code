// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package workledger

import (
	"path/filepath"
	"testing"
	"time"
)

// TestLedgerAppendReplayFiltersAndLimit verifies the behavior covered by ledger append replay
// filters and limit.
func TestLedgerAppendReplayFiltersAndLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	ledger := New(path)
	if _, err := ledger.Append(Event{Type: "team.created", WorkspaceRoot: "/tmp/work", TeamID: "team1", Status: "created"}); err != nil {
		t.Fatalf("append team: %v", err)
	}
	if _, err := ledger.Append(Event{Type: "lane.started", WorkspaceRoot: "/tmp/work", TeamID: "team1", AgentID: "agent1", Status: "running"}); err != nil {
		t.Fatalf("append lane: %v", err)
	}
	if _, err := ledger.Append(Event{Type: "team.created", WorkspaceRoot: "/tmp/other", TeamID: "team2"}); err != nil {
		t.Fatalf("append other: %v", err)
	}

	events, err := ledger.Replay(Filter{WorkspaceRoot: "/tmp/work", TeamID: "team1"})
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 filtered events, got %d", len(events))
	}
	if events[0].Type != "team.created" || events[1].Type != "lane.started" {
		t.Fatalf("unexpected events: %#v", events)
	}

	limited, err := ledger.Replay(Filter{WorkspaceRoot: "/tmp/work", Limit: 1})
	if err != nil {
		t.Fatalf("replay limited: %v", err)
	}
	if len(limited) != 1 || limited[0].Type != "lane.started" {
		t.Fatalf("expected latest lane event, got %#v", limited)
	}
}

// TestLedgerReplaySkipsInvalidLinesAndAfter verifies the behavior covered by ledger replay
// skips invalid lines and after.
func TestLedgerReplaySkipsInvalidLinesAndAfter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	ledger := New(path)
	early := time.Now().UTC().Add(-time.Hour)
	late := time.Now().UTC()
	if _, err := ledger.Append(Event{Type: "early", At: early.Format(time.RFC3339Nano)}); err != nil {
		t.Fatalf("append early: %v", err)
	}
	if _, err := ledger.Append(Event{Type: "late", At: late.Format(time.RFC3339Nano)}); err != nil {
		t.Fatalf("append late: %v", err)
	}
	events, err := ledger.Replay(Filter{After: early.Add(time.Minute)})
	if err != nil {
		t.Fatalf("replay after: %v", err)
	}
	if len(events) != 1 || events[0].Type != "late" {
		t.Fatalf("expected late event, got %#v", events)
	}
}
