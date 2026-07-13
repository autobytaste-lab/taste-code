// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// EvictionPolicy enum and constants shared between runtime and registry packages for controlling stale entry cleanup in MCP servers, task registries, and cron schedules.
package types

import "time"

// EvictionPolicy controls how stale or terminal-state entries are cleaned up from in-memory
// registries to prevent unbounded memory growth.
type EvictionPolicy struct {
	// MaxEntries is the maximum number of entries before a forced sweep is triggered.
	MaxEntries *int `json:"max_entries,omitempty"`
	// StaleTTLSeconds is the seconds after which a stale entry (e.g. disconnected server) is evicted.
	StaleTTLSeconds *time.Duration `json:"stale_ttl_seconds,omitempty"`
	// AutoRemoveTerminal indicates whether to automatically remove terminal-state entries
	// (e.g., completed/failed tasks, teams, crons).
	AutoRemoveTerminal bool `json:"auto_remove_terminal"`
}

// DefaultEvictionPolicy returns the default eviction policy matching Rust's defaults.
func DefaultEvictionPolicy() EvictionPolicy {
	staleTTL := 30 * time.Minute // 1800 seconds, matching Rust default
	return EvictionPolicy{
		MaxEntries:         nil,
		StaleTTLSeconds:    &staleTTL,
		AutoRemoveTerminal: false,
	}
}

// NewEvictionPolicy creates a new eviction policy with defaults.
func NewEvictionPolicy() EvictionPolicy {
	return DefaultEvictionPolicy()
}

// WithMaxEntries sets the maximum number of entries before a forced sweep.
func (p EvictionPolicy) WithMaxEntries(max int) EvictionPolicy {
	p.MaxEntries = &max
	return p
}

// WithStaleTTLSeconds sets the stale TTL in seconds for disconnected servers etc.
func (p EvictionPolicy) WithStaleTTLSeconds(secs time.Duration) EvictionPolicy {
	p.StaleTTLSeconds = &secs
	return p
}

// WithAutoRemoveTerminal enables automatic removal of terminal-state entries.
func (p EvictionPolicy) WithAutoRemoveTerminal(enabled bool) EvictionPolicy {
	p.AutoRemoveTerminal = enabled
	return p
}

// ShouldSweep checks whether a forced sweep should be triggered based on entry count.
func (p *EvictionPolicy) ShouldSweep(currentLen int) bool {
	if p.MaxEntries != nil {
		return currentLen >= *p.MaxEntries
	}
	return false
}

// IsStale checks whether an entry with the given last-active time is considered stale.
func (p *EvictionPolicy) IsStale(lastActive time.Time) bool {
	if p.StaleTTLSeconds == nil {
		return false
	}
	return time.Since(lastActive) > *p.StaleTTLSeconds
}

// Equal checks structural equality between two eviction policies.
func (p EvictionPolicy) Equal(o EvictionPolicy) bool {
	if p.AutoRemoveTerminal != o.AutoRemoveTerminal {
		return false
	}
	if p.MaxEntries == nil || o.MaxEntries == nil {
		return p.MaxEntries == o.MaxEntries
	}
	if *p.MaxEntries != *o.MaxEntries {
		return false
	}
	if p.StaleTTLSeconds == nil || o.StaleTTLSeconds == nil {
		return p.StaleTTLSeconds == o.StaleTTLSeconds
	}
	return *p.StaleTTLSeconds == *o.StaleTTLSeconds
}
