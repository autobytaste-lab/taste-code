// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// strPtr implements the str ptr operation.
func strPtr(s string) *string {
	return &s
}

// sampleRequest implements the sample request operation.
func sampleRequest(text string) *MessageRequest {
	return &MessageRequest{
		Model:     "claude-3-7-sonnet-latest",
		MaxTokens: 64,
		Messages:  []InputMessage{UserText(text)},
		System:    strPtr("system"),
		Stream:    false,
	}
}

// sampleResponse implements the sample response operation.
func sampleResponse(cacheReadInputTokens, outputTokens uint32, text string) *MessageResponse {
	return &MessageResponse{
		ID:   "msg_test",
		Kind: "message",
		Role: "assistant",
		Content: []OutputContentBlock{
			{Type: "text", Text: strPtr(text)},
		},
		Model:      "claude-3-7-sonnet-latest",
		StopReason: strPtr("end_turn"),
		Usage: Usage{
			InputTokens:              10,
			CacheCreationInputTokens: 5,
			CacheReadInputTokens:     cacheReadInputTokens,
			OutputTokens:             outputTokens,
		},
		RequestID: strPtr("req_test"),
	}
}

// TestCompletionTTLIsFiveMinutes verifies the behavior covered by completion ttl is five minutes.
func TestCompletionTTLIsFiveMinutes(t *testing.T) {
	if defaultCompletionTTL != 5*time.Minute {
		t.Errorf("expected 5 minutes, got %v", defaultCompletionTTL)
	}
	cfg := NewPromptCacheConfig("test")
	if cfg.CompletionTTL != 5*time.Minute {
		t.Errorf("expected 5 minutes, got %v", cfg.CompletionTTL)
	}
}

// TestPathBuilderSanitizesSessionIdentifier verifies the behavior covered by path builder
// sanitizes session identifier.
func TestPathBuilderSanitizesSessionIdentifier(t *testing.T) {
	paths := ForSession("session:/with spaces")
	sessionDirName := filepath.Base(paths.SessionDir)
	if sessionDirName != "session--with-spaces" {
		t.Errorf("expected 'session--with-spaces', got %q", sessionDirName)
	}
	if !filepath.IsAbs(paths.CompletionDir) || filepath.Base(paths.CompletionDir) != "completions" {
		t.Errorf("completion dir should end with 'completions', got %q", paths.CompletionDir)
	}
	if filepath.Base(paths.StatsPath) != "stats.json" {
		t.Errorf("stats path should end with 'stats.json', got %q", paths.StatsPath)
	}
	if filepath.Base(paths.SessionStatePath) != "session-state.json" {
		t.Errorf("session state path should end with 'session-state.json', got %q", paths.SessionStatePath)
	}
}

// TestRequestFingerprintDrivesUnexpectedBreakDetection verifies the behavior covered by
// request fingerprint drives unexpected break detection.
func TestRequestFingerprintDrivesUnexpectedBreakDetection(t *testing.T) {
	request := sampleRequest("same")
	previous := trackedPromptStateFromUsage(request, &Usage{
		CacheReadInputTokens: 6000,
	})
	current := trackedPromptStateFromUsage(request, &Usage{
		CacheReadInputTokens: 1000,
	})
	cfg := NewPromptCacheConfig("test")
	event := detectCacheBreak(&cfg, previous, current)
	if event == nil {
		t.Fatal("break should be detected")
	}
	if !event.Unexpected {
		t.Error("expected unexpected break")
	}
	if event.TokenDrop != 5000 {
		t.Errorf("expected token drop 5000, got %d", event.TokenDrop)
	}
}

// TestChangedPromptMarksBreakAsExpected verifies the behavior covered by changed prompt marks
// break as expected.
func TestChangedPromptMarksBreakAsExpected(t *testing.T) {
	previousRequest := sampleRequest("first")
	currentRequest := sampleRequest("second")
	previous := trackedPromptStateFromUsage(previousRequest, &Usage{
		CacheReadInputTokens: 6000,
	})
	current := trackedPromptStateFromUsage(currentRequest, &Usage{
		CacheReadInputTokens: 1000,
	})
	cfg := NewPromptCacheConfig("test")
	event := detectCacheBreak(&cfg, previous, current)
	if event == nil {
		t.Fatal("break should be detected")
	}
	if event.Unexpected {
		t.Error("expected expected (not unexpected) break")
	}
}

// TestCompletionCacheRoundTripPersistsRecentResponse verifies the behavior covered by
// completion cache round trip persists recent response.
func TestCompletionCacheRoundTripPersistsRecentResponse(t *testing.T) {
	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("unit-test-session")
	request := sampleRequest("cache me")
	response := sampleResponse(42, 12, "cached")

	if cached := cache.LookupCompletion(request); cached != nil {
		t.Error("expected no cached response before recording")
	}

	record := cache.RecordResponse(request, response)
	if record.CacheBreak != nil {
		t.Error("first record should not have cache break")
	}

	cached := cache.LookupCompletion(request)
	if cached == nil {
		t.Fatal("cached response should load")
	}
	if len(cached.Content) != 1 || cached.Content[0].Text == nil || *cached.Content[0].Text != "cached" {
		t.Errorf("cached content mismatch: %+v", cached.Content)
	}

	stats := cache.Stats()
	if stats.CompletionCacheHits != 1 {
		t.Errorf("expected 1 hit, got %d", stats.CompletionCacheHits)
	}
	if stats.CompletionCacheMisses != 1 {
		t.Errorf("expected 1 miss, got %d", stats.CompletionCacheMisses)
	}
	if stats.CompletionCacheWrites != 1 {
		t.Errorf("expected 1 write, got %d", stats.CompletionCacheWrites)
	}

	// Verify persistence
	persisted := readJSON[PromptCacheStats](cache.Paths().StatsPath)
	if persisted == nil {
		t.Fatal("stats should persist")
	}
	if persisted.CompletionCacheHits != 1 {
		t.Errorf("persisted hits mismatch: %d", persisted.CompletionCacheHits)
	}
}

// TestDistinctRequestsDoNotCollideInCompletionCache verifies the behavior covered by distinct
// requests do not collide in completion cache.
func TestDistinctRequestsDoNotCollideInCompletionCache(t *testing.T) {
	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("distinct-request-session")
	firstRequest := sampleRequest("first")
	secondRequest := sampleRequest("second")

	response := sampleResponse(42, 12, "cached")
	_ = cache.RecordResponse(firstRequest, response)

	if cached := cache.LookupCompletion(secondRequest); cached != nil {
		t.Error("distinct request should not find cached response")
	}
}

// TestExpiredCompletionEntriesAreNotReused verifies the behavior covered by expired completion
// entries are not reused.
func TestExpiredCompletionEntriesAreNotReused(t *testing.T) {
	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cfg := NewPromptCacheConfig("expired-session")
	cfg.CompletionTTL = 0 // expire immediately
	cache := NewPromptCacheWithConfig(cfg)

	request := sampleRequest("expire me")
	response := sampleResponse(7, 3, "stale")

	_ = cache.RecordResponse(request, response)

	if cached := cache.LookupCompletion(request); cached != nil {
		t.Error("expired entry should not be returned")
	}

	stats := cache.Stats()
	if stats.CompletionCacheHits != 0 {
		t.Errorf("expected 0 hits, got %d", stats.CompletionCacheHits)
	}
	if stats.CompletionCacheMisses != 1 {
		t.Errorf("expected 1 miss, got %d", stats.CompletionCacheMisses)
	}
}

// TestSanitizePathCapsLongValues verifies the behavior covered by sanitize path caps long values.
func TestSanitizePathCapsLongValues(t *testing.T) {
	longValue := make([]byte, 200)
	for i := range longValue {
		longValue[i] = 'x'
	}
	sanitized := sanitizePathSegment(string(longValue))
	if len(sanitized) > maxSanitizedLength {
		t.Errorf("sanitized length %d exceeds max %d", len(sanitized), maxSanitizedLength)
	}
}

// TestRequestHashesAreVersionedAndStable verifies the behavior covered by request hashes are
// versioned and stable.
func TestRequestHashesAreVersionedAndStable(t *testing.T) {
	request := sampleRequest("stable")
	first := requestHashHex(request)
	second := requestHashHex(request)
	if first != second {
		t.Errorf("hashes not stable: %s vs %s", first, second)
	}
	if len(first) < len(requestFingerprintPrefix) || first[:len(requestFingerprintPrefix)] != requestFingerprintPrefix {
		t.Errorf("hash should start with %q, got %q", requestFingerprintPrefix, first)
	}
}

// TestCacheBreakMinDropBelowThreshold verifies the behavior covered by cache break min drop
// below threshold.
func TestCacheBreakMinDropBelowThreshold(t *testing.T) {
	request := sampleRequest("same")
	previous := trackedPromptStateFromUsage(request, &Usage{
		CacheReadInputTokens: 6000,
	})
	current := trackedPromptStateFromUsage(request, &Usage{
		CacheReadInputTokens: 5500, // drop of 500 < 2000
	})
	cfg := NewPromptCacheConfig("test")
	event := detectCacheBreak(&cfg, previous, current)
	if event != nil {
		t.Errorf("expected no break for small token drop, got: %v", event)
	}
}

// TestCacheBreakFingerprintVersionChange verifies the behavior covered by cache break
// fingerprint version change.
func TestCacheBreakFingerprintVersionChange(t *testing.T) {
	request := sampleRequest("same")
	previous := trackedPromptStateFromUsage(request, &Usage{
		CacheReadInputTokens: 6000,
	})
	previous.FingerprintVersion = 0 // simulate version mismatch
	current := trackedPromptStateFromUsage(request, &Usage{
		CacheReadInputTokens: 1000,
	})
	cfg := NewPromptCacheConfig("test")
	event := detectCacheBreak(&cfg, previous, current)
	if event == nil {
		t.Fatal("break should be detected for version change")
	}
	if event.Unexpected {
		t.Error("version change should be expected, not unexpected")
	}
}

// TestRecordUsageWithoutCompletion verifies the behavior covered by record usage without completion.
func TestRecordUsageWithoutCompletion(t *testing.T) {
	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("usage-only-session")
	request := sampleRequest("usage only")
	usage := &Usage{
		InputTokens:              100,
		CacheCreationInputTokens: 50,
		CacheReadInputTokens:     3000,
		OutputTokens:             200,
	}

	record := cache.RecordUsage(request, usage)
	if record.CacheBreak != nil {
		t.Error("first usage should not have cache break")
	}
	if record.Stats.TrackedRequests != 1 {
		t.Errorf("expected 1 tracked request, got %d", record.Stats.TrackedRequests)
	}
	if record.Stats.CompletionCacheWrites != 0 {
		t.Errorf("expected 0 writes, got %d", record.Stats.CompletionCacheWrites)
	}
	if record.Stats.TotalCacheCreationInputTokens != 50 {
		t.Errorf("expected 50 creation tokens, got %d", record.Stats.TotalCacheCreationInputTokens)
	}
}

// TestNoCacheBreakOnFirstRecord verifies the behavior covered by no cache break on first record.
func TestNoCacheBreakOnFirstRecord(t *testing.T) {
	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("first-record-session")
	request := sampleRequest("first")
	response := sampleResponse(6000, 100, "first")

	record := cache.RecordResponse(request, response)
	if record.CacheBreak != nil {
		t.Errorf("first record should not have cache break, got: %v", record.CacheBreak)
	}
}

// TestExpectedInvalidationOnModelChange verifies the behavior covered by expected invalidation
// on model change.
func TestExpectedInvalidationOnModelChange(t *testing.T) {
	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("model-change-session")

	// First request with one model
	request1 := sampleRequest("hello")
	response1 := sampleResponse(6000, 100, "first")
	_ = cache.RecordResponse(request1, response1)

	// Second request with different model
	request2 := sampleRequest("hello")
	request2.Model = "claude-3-5-sonnet-latest"
	response2 := sampleResponse(1000, 50, "second")
	record := cache.RecordResponse(request2, response2)

	if record.CacheBreak == nil {
		t.Fatal("expected cache break on model change")
	}
	if record.CacheBreak.Unexpected {
		t.Error("model change should be expected, not unexpected")
	}
	stats := cache.Stats()
	if stats.ExpectedInvalidations != 1 {
		t.Errorf("expected 1 expected invalidation, got %d", stats.ExpectedInvalidations)
	}
}

// TestUnexpectedCacheBreakStableFingerprint verifies the behavior covered by unexpected cache
// break stable fingerprint.
func TestUnexpectedCacheBreakStableFingerprint(t *testing.T) {
	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("unexpected-break-session")

	// First request
	request1 := sampleRequest("hello")
	response1 := sampleResponse(6000, 100, "first")
	_ = cache.RecordResponse(request1, response1)

	// Second request with same content but lower cache read tokens
	request2 := sampleRequest("hello")
	response2 := sampleResponse(1000, 50, "second")
	record := cache.RecordResponse(request2, response2)

	if record.CacheBreak == nil {
		t.Fatal("expected cache break")
	}
	if !record.CacheBreak.Unexpected {
		t.Error("same fingerprint with token drop should be unexpected")
	}
}

// TestCacheBreakTTLExpiry verifies the behavior covered by cache break ttl expiry.
func TestCacheBreakTTLExpiry(t *testing.T) {
	request := sampleRequest("same")
	previous := trackedPromptStateFromUsage(request, &Usage{
		CacheReadInputTokens: 6000,
	})
	current := trackedPromptStateFromUsage(request, &Usage{
		CacheReadInputTokens: 1000,
	})
	current.ObservedAtUnixSecs = previous.ObservedAtUnixSecs + 600 // 10 minutes later

	cfg := NewPromptCacheConfig("test")
	event := detectCacheBreak(&cfg, previous, current)
	if event == nil {
		t.Fatal("expected cache break for TTL expiry")
	}
	if event.Unexpected {
		t.Error("TTL expiry should be expected, not unexpected")
	}
}

// TestStableHashBytes verifies the behavior covered by stable hash bytes.
func TestStableHashBytes(t *testing.T) {
	// FNV-1a hash is deterministic
	h1 := stableHashBytes([]byte("hello"))
	h2 := stableHashBytes([]byte("hello"))
	if h1 != h2 {
		t.Errorf("hash not stable: %x vs %x", h1, h2)
	}
	h3 := stableHashBytes([]byte("world"))
	if h1 == h3 {
		t.Error("different inputs should produce different hashes")
	}
}

// TestHashSerializable verifies the behavior covered by hash serializable.
func TestHashSerializable(t *testing.T) {
	h1 := hashSerializable("hello")
	h2 := hashSerializable("hello")
	if h1 != h2 {
		t.Errorf("hash not stable: %x vs %x", h1, h2)
	}
	h3 := hashSerializable(42)
	if h1 == h3 {
		t.Error("different values should produce different hashes")
	}
}

// TestForSessionCreatesUniquePaths verifies the behavior covered by for session creates unique paths.
func TestForSessionCreatesUniquePaths(t *testing.T) {
	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	paths1 := ForSession("session-a")
	paths2 := ForSession("session-b")

	if paths1.SessionDir == paths2.SessionDir {
		t.Error("different sessions should have different paths")
	}
}
