// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package types

import (
	"testing"
	"time"
)

// TestDefaultEvictionPolicy verifies the behavior covered by default eviction policy.
func TestDefaultEvictionPolicy(t *testing.T) {
	p := DefaultEvictionPolicy()

	if p.MaxEntries != nil {
		t.Error("expected MaxEntries to be nil by default")
	}
	if p.StaleTTLSeconds == nil || *p.StaleTTLSeconds != 30*time.Minute {
		t.Errorf("expected StaleTTLSeconds = 30min, got %v", p.StaleTTLSeconds)
	}
	if p.AutoRemoveTerminal {
		t.Error("expected AutoRemoveTerminal to be false by default")
	}
}

// TestNewEvictionPolicy verifies the behavior covered by new eviction policy.
func TestNewEvictionPolicy(t *testing.T) {
	p := NewEvictionPolicy()
	if !p.Equal(DefaultEvictionPolicy()) {
		t.Error("NewEvictionPolicy should return default policy")
	}
}

// TestWithMaxEntries verifies the behavior covered by with max entries.
func TestWithMaxEntries(t *testing.T) {
	p := NewEvictionPolicy().WithMaxEntries(100)
	if p.MaxEntries == nil || *p.MaxEntries != 100 {
		t.Errorf("expected MaxEntries = 100, got %v", p.MaxEntries)
	}
}

// TestWithStaleTTLSeconds verifies the behavior covered by with stale ttl seconds.
func TestWithStaleTTLSeconds(t *testing.T) {
	d := 60 * time.Minute
	p := NewEvictionPolicy().WithStaleTTLSeconds(d)
	if p.StaleTTLSeconds == nil || *p.StaleTTLSeconds != d {
		t.Errorf("expected StaleTTLSeconds = 60min, got %v", p.StaleTTLSeconds)
	}
}

// TestWithAutoRemoveTerminal verifies the behavior covered by with auto remove terminal.
func TestWithAutoRemoveTerminal(t *testing.T) {
	p := NewEvictionPolicy().WithAutoRemoveTerminal(true)
	if !p.AutoRemoveTerminal {
		t.Error("expected AutoRemoveTerminal = true")
	}
}

// TestShouldSweep verifies the behavior covered by should sweep.
func TestShouldSweep(t *testing.T) {
	// No max entries — never sweep
	p := NewEvictionPolicy()
	if p.ShouldSweep(999_999) {
		t.Error("should not sweep when MaxEntries is nil")
	}

	// With max entries
	p = NewEvictionPolicy().WithMaxEntries(100)
	if p.ShouldSweep(50) {
		t.Error("should not sweep at 50 < 100")
	}
	if !p.ShouldSweep(100) {
		t.Error("should sweep at 100 == 100")
	}
	if !p.ShouldSweep(200) {
		t.Error("should sweep at 200 > 100")
	}
}

// TestIsStale verifies the behavior covered by is stale.
func TestIsStale(t *testing.T) {
	p := NewEvictionPolicy() // default: 30min TTL

	// Recent entry — not stale
	recent := time.Now().Add(-5 * time.Minute)
	if p.IsStale(recent) {
		t.Error("entry from 5 min ago should not be stale")
	}

	// Old entry — stale
	old := time.Now().Add(-31 * time.Minute)
	if !p.IsStale(old) {
		t.Error("entry from 31 min ago should be stale")
	}

	// No TTL set — never stale
	p2 := NewEvictionPolicy()
	p2.StaleTTLSeconds = nil
	if p2.IsStale(time.Now().Add(-24 * time.Hour)) {
		t.Error("should not be stale when StaleTTLSeconds is nil")
	}
}
