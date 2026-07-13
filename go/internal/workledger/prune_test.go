// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package workledger

import (
	"path/filepath"
	"testing"
	"time"
)

// TestLedgerPruneDryRunDoesNotRewrite verifies the behavior covered by ledger prune dry run
// does not rewrite.
func TestLedgerPruneDryRunDoesNotRewrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	ledger := New(path)
	old := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	newer := old.Add(48 * time.Hour)
	if _, err := ledger.Append(Event{Type: "team.created", At: old.Format(time.RFC3339Nano), WorkspaceRoot: "/tmp/work", TeamID: "team1"}); err != nil {
		t.Fatalf("append old: %v", err)
	}
	if _, err := ledger.Append(Event{Type: "team.deleted", At: newer.Format(time.RFC3339Nano), WorkspaceRoot: "/tmp/work", TeamID: "team1"}); err != nil {
		t.Fatalf("append newer: %v", err)
	}

	result, err := ledger.Prune(PruneOptions{
		Filter: Filter{WorkspaceRoot: "/tmp/work"},
		Before: old.Add(time.Hour),
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("prune dry run: %v", err)
	}
	if !result.DryRun || result.OriginalCount != 2 || result.PrunedCount != 1 || result.RetainedCount != 1 {
		t.Fatalf("unexpected dry-run result: %+v", result)
	}
	events, err := ledger.Replay(Filter{WorkspaceRoot: "/tmp/work"})
	if err != nil {
		t.Fatalf("replay after dry-run: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("dry-run should retain both events, got %#v", events)
	}
}

// TestLedgerPruneBeforeAndKeepLast verifies the behavior covered by ledger prune before and keep last.
func TestLedgerPruneBeforeAndKeepLast(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	ledger := New(path)
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	for i, typ := range []string{"e1", "e2", "e3", "e4"} {
		if _, err := ledger.Append(Event{Type: typ, At: base.Add(time.Duration(i) * time.Hour).Format(time.RFC3339Nano), WorkspaceRoot: "/tmp/work", TeamID: "team1"}); err != nil {
			t.Fatalf("append %s: %v", typ, err)
		}
	}
	if _, err := ledger.Append(Event{Type: "other", At: base.Format(time.RFC3339Nano), WorkspaceRoot: "/tmp/other", TeamID: "team2"}); err != nil {
		t.Fatalf("append other: %v", err)
	}

	result, err := ledger.Prune(PruneOptions{
		Filter:   Filter{WorkspaceRoot: "/tmp/work", TeamID: "team1"},
		Before:   base.Add(24 * time.Hour),
		KeepLast: 2,
	})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if result.OriginalCount != 5 || result.PrunedCount != 2 || result.RetainedCount != 3 {
		t.Fatalf("unexpected prune result: %+v", result)
	}
	events, err := ledger.Replay(Filter{})
	if err != nil {
		t.Fatalf("replay all: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("expected 3 retained events, got %#v", events)
	}
	if events[0].Type != "e3" || events[1].Type != "e4" || events[2].Type != "other" {
		t.Fatalf("unexpected retained events: %#v", events)
	}
}

// TestLedgerPruneRequiresRetentionConstraint verifies the behavior covered by ledger prune
// requires retention constraint.
func TestLedgerPruneRequiresRetentionConstraint(t *testing.T) {
	ledger := New(filepath.Join(t.TempDir(), "events.jsonl"))
	if _, err := ledger.Append(Event{Type: "team.created"}); err != nil {
		t.Fatalf("append: %v", err)
	}
	if _, err := ledger.Prune(PruneOptions{}); err == nil {
		t.Fatal("expected prune without before/keep_last to fail")
	}
	if _, err := ledger.Prune(PruneOptions{KeepLast: -1}); err == nil {
		t.Fatal("expected negative keep_last to fail")
	}
}
