// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// EvictionPolicy defines how entries are evicted from registries (max entries cap, stale TTL in seconds, auto-remove terminal states). DefaultEvictionPolicy matches Rust defaults with 30-minute stale TTL.
package runtime

import "time"

// DefaultStaleTTLSeconds is the default stale TTL in seconds (30 minutes).
const DefaultStaleTTLSeconds = 1800

// EvictionPolicy defines how entries are evicted from registries.
type EvictionPolicy struct {
	// MaxEntries limits the number of entries before a forced sweep.
	MaxEntries *int `json:"max_entries,omitempty"`

	// StaleTTLSeconds is the seconds after which a stale entry (e.g. disconnected server) is evicted.
	StaleTTLSeconds *int64 `json:"stale_ttl_secs,omitempty"`

	// AutoRemoveTerminal automatically removes terminal-state tasks/teams/crons.
	AutoRemoveTerminal bool `json:"auto_remove_terminal,omitempty"`
}

// DefaultEvictionPolicy returns the default eviction policy matching Rust's defaults.
func DefaultEvictionPolicy() EvictionPolicy {
	ttl := int64(DefaultStaleTTLSeconds)
	return EvictionPolicy{
		MaxEntries:         nil,
		StaleTTLSeconds:    &ttl,
		AutoRemoveTerminal: false,
	}
}

// WithMaxEntries sets the maximum number of entries before a forced sweep.
func (p EvictionPolicy) WithMaxEntries(max int) EvictionPolicy {
	p.MaxEntries = &max
	return p
}

// WithStaleTTLSeconds sets the stale TTL in seconds.
func (p EvictionPolicy) WithStaleTTLSeconds(secs int64) EvictionPolicy {
	p.StaleTTLSeconds = &secs
	return p
}

// EnableAutoRemoveTerminal enables automatic removal of terminal-state entries.
func (p EvictionPolicy) EnableAutoRemoveTerminal(enabled bool) EvictionPolicy {
	p.AutoRemoveTerminal = enabled
	return p
}

// ShouldSweep checks whether a forced sweep should be triggered based on entry count.
func (p EvictionPolicy) ShouldSweep(currentLen int) bool {
	if p.MaxEntries != nil {
		return currentLen >= *p.MaxEntries
	}
	return false
}

// StaleDuration returns the stale TTL as a time.Duration, or 0 if not set.
func (p EvictionPolicy) StaleDuration() time.Duration {
	if p.StaleTTLSeconds != nil {
		return time.Duration(*p.StaleTTLSeconds) * time.Second
	}
	return 0
}
