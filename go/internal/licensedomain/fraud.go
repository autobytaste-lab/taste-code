// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package licensedomain

import (
	"errors"
	"sync"
	"time"
)

// FraudDetector flags suspicious activation patterns. The MVP implementation
// is an in-memory sliding-window rate limiter keyed by remote address and by
// device thumbprint. A future revision (Phase 6) will persist fraud signals
// to the repository and add fingerprint-clustering detection across accounts.
//
// The detector is intentionally lenient on legit-looking traffic and strict
// on burst patterns: a single user activating two devices in a minute is
// fine; fifty activation attempts from one IP in a minute is not.
type FraudDetector struct {
	mu sync.Mutex

	// per-IP sliding window: ip -> []attempt timestamps.
	byIP map[string][]time.Time
	// per-thumbprint sliding window.
	byThumbprint map[string][]time.Time

	window  time.Duration
	ipLimit int
	tpLimit int
	now     func() time.Time
}

// FraudConfig tunes the detector.
type FraudConfig struct {
	// Window is the sliding-window length. Defaults to 1 minute.
	Window time.Duration
	// MaxAttemptsPerIP is the maximum activations allowed from one IP within
	// Window. Defaults to 20.
	MaxAttemptsPerIP int
	// MaxAttemptsPerThumbprint is the maximum activations allowed for one
	// device thumbprint within Window. Defaults to 10 (reactivations count).
	MaxAttemptsPerThumbprint int
}

// DefaultFraudConfig returns sensible MVP defaults.
func DefaultFraudConfig() FraudConfig {
	return FraudConfig{
		Window:                   time.Minute,
		MaxAttemptsPerIP:         20,
		MaxAttemptsPerThumbprint: 10,
	}
}

// NewFraudDetector constructs a detector. A zero cfg uses defaults.
func NewFraudDetector(cfg FraudConfig) *FraudDetector {
	if cfg.Window <= 0 {
		cfg = DefaultFraudConfig()
	}
	if cfg.MaxAttemptsPerIP <= 0 {
		cfg.MaxAttemptsPerIP = 20
	}
	if cfg.MaxAttemptsPerThumbprint <= 0 {
		cfg.MaxAttemptsPerThumbprint = 10
	}
	return &FraudDetector{
		byIP:         map[string][]time.Time{},
		byThumbprint: map[string][]time.Time{},
		window:       cfg.Window,
		ipLimit:      cfg.MaxAttemptsPerIP,
		tpLimit:      cfg.MaxAttemptsPerThumbprint,
		now:          time.Now,
	}
}

// ErrTooManyAttempts is returned by Check when an activation would exceed the
// rate limit. Handlers map it to HTTP 429.
var ErrTooManyAttempts = errors.New("licensedomain: too many activation attempts")

// Check records an activation attempt and reports whether it exceeds the rate
// limit. The caller passes the request's IP and device thumbprint; an empty
// value for either skips that dimension (so a missing forwarded-IP header
// does not silently disable IP-based limiting — it just falls back to
// thumbprint-only).
func (d *FraudDetector) Check(ip, thumbprint string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	cutoff := now.Add(-d.window)

	if ip != "" {
		d.byIP[ip] = prune(d.byIP[ip], cutoff)
		if len(d.byIP[ip]) >= d.ipLimit {
			return ErrTooManyAttempts
		}
		d.byIP[ip] = append(d.byIP[ip], now)
	}
	if thumbprint != "" {
		d.byThumbprint[thumbprint] = prune(d.byThumbprint[thumbprint], cutoff)
		if len(d.byThumbprint[thumbprint]) >= d.tpLimit {
			return ErrTooManyAttempts
		}
		d.byThumbprint[thumbprint] = append(d.byThumbprint[thumbprint], now)
	}
	return nil
}

// prune returns slice with all entries after cutoff preserved; entries at or
// before cutoff are dropped. Returns the pruned slice (may be empty).
func prune(times []time.Time, cutoff time.Time) []time.Time {
	// In practice these slices are tiny (≤tens); a linear scan is fine and
	// avoids sort overhead.
	out := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}
