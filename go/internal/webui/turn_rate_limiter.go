// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// turnRateLimiter implements a simple token bucket rate limiter for /api/turn.
// It distinguishes between authenticated and unauthenticated requests, allowing
// higher throughput for clients with valid pairing/admin tokens.
type turnRateLimiter struct {
	mu           sync.Mutex
	tokens       float64
	lastRefill   time.Time
	maxTokens    float64
	refillRate   float64 // tokens per second
}

// newTurnRateLimiter creates a rate limiter with configurable burst and refill.
func newTurnRateLimiter(maxTokens, refillRate float64) *turnRateLimiter {
	return &turnRateLimiter{
		tokens:     maxTokens,
		maxTokens:  maxTokens,
		refillRate: refillRate,
		lastRefill: time.Now(),
	}
}

// Allow checks if a request is allowed under the rate limit.
func (rl *turnRateLimiter) Allow() bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(rl.lastRefill).Seconds()
	if elapsed > 0 {
		rl.tokens += elapsed * rl.refillRate
		if rl.tokens > rl.maxTokens {
			rl.tokens = rl.maxTokens
		}
		rl.lastRefill = now
	}

	if rl.tokens >= 1.0 {
		rl.tokens -= 1.0
		return true
	}
	return false
}

// rateLimiterMap manages per-IP or global rate limiters for /api/turn.
type rateLimiterMap struct {
	mu             sync.Mutex
	unauthLimiters map[string]*turnRateLimiter
	authLimiters   map[string]*turnRateLimiter
	unauthMax      float64
	unauthRefill   float64
	authMax        float64
	authRefill     float64
	maxEntries     int
}

func newRateLimiterMap(unauthMax, unauthRefill, authMax, authRefill float64) *rateLimiterMap {
	return &rateLimiterMap{
		unauthLimiters: make(map[string]*turnRateLimiter),
		authLimiters:   make(map[string]*turnRateLimiter),
		unauthMax:      unauthMax,
		unauthRefill:   unauthRefill,
		authMax:        authMax,
		authRefill:     authRefill,
		maxEntries:     1024,
	}
}

// Allow checks rate limit for a given IP and authentication status.
func (rlm *rateLimiterMap) Allow(ip string, authenticated bool) bool {
	rlm.mu.Lock()
	defer rlm.mu.Unlock()

	var key string
	if ip == "" || strings.Contains(ip, ":") && !strings.HasPrefix(ip, "127.") && !strings.HasPrefix(ip, "::1") {
		key = "global"
	} else {
		key = "ip:" + ip
	}

	var limiter *turnRateLimiter
	if authenticated {
		if l, ok := rlm.authLimiters[key]; ok {
			limiter = l
		} else {
			limiter = newTurnRateLimiter(rlm.authMax, rlm.authRefill)
			rlm.authLimiters[key] = limiter
			rlm.pruneMap("auth")
		}
	} else {
		if l, ok := rlm.unauthLimiters[key]; ok {
			limiter = l
		} else {
			limiter = newTurnRateLimiter(rlm.unauthMax, rlm.unauthRefill)
			rlm.unauthLimiters[key] = limiter
			rlm.pruneMap("unauth")
		}
	}

	return limiter.Allow()
}

func (rlm *rateLimiterMap) pruneMap(prefix string) {
	if prefix == "auth" && len(rlm.authLimiters) > rlm.maxEntries {
		for k := range rlm.authLimiters {
			delete(rlm.authLimiters, k)
			break
		}
	} else if prefix == "unauth" && len(rlm.unauthLimiters) > rlm.maxEntries {
		for k := range rlm.unauthLimiters {
			delete(rlm.unauthLimiters, k)
			break
		}
	}
}

// rateLimitsFromEnv reads rate limit config from environment variables.
func rateLimitsFromEnv() (unauthMax, unauthRefill, authMax, authRefill float64) {
	unauthMax = 3.0       // burst: allow 3 concurrent unauthenticated turns
	unauthRefill = 0.05   // refill: ~1 request per 20 seconds sustained
	authMax = 10.0        // burst: allow 10 concurrent authenticated turns
	authRefill = 0.5      // refill: ~1 request per 2 seconds sustained

	if v := strings.TrimSpace(os.Getenv("TASTECODE_TURN_RATE_LIMIT_BURST")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			unauthMax = math.Min(f, 100)
		}
	}
	if v := strings.TrimSpace(os.Getenv("TASTECODE_TURN_RATE_LIMIT_REFILL")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			unauthRefill = math.Min(f, 10)
		}
	}
	if v := strings.TrimSpace(os.Getenv("TASTECODE_TURN_AUTH_RATE_LIMIT_BURST")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			authMax = math.Min(f, 100)
		}
	}
	if v := strings.TrimSpace(os.Getenv("TASTECODE_TURN_AUTH_RATE_LIMIT_REFILL")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			authRefill = math.Min(f, 10)
		}
	}

	return unauthMax, unauthRefill, authMax, authRefill
}
