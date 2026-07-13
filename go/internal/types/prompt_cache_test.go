// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package types

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// testEnvLock ensures tests that set environment variables run serially.
var testEnvLock sync.Mutex

// TestCompletionTTLIsFiveMinutes verifies the behavior covered by completion ttl is five minutes.
func TestCompletionTTLIsFiveMinutes(t *testing.T) {
	config := NewPromptCacheConfig("test")
	if config.CompletionTTL != 5*time.Minute {
		t.Errorf("expected completion TTL 5m, got %v", config.CompletionTTL)
	}
}

// TestPathBuilderSanitizesSessionIdentifier verifies the behavior covered by path builder
// sanitizes session identifier.
func TestPathBuilderSanitizesSessionIdentifier(t *testing.T) {
	paths := ForSessionPaths("session:/with spaces")
	sessionDirName := filepath.Base(paths.SessionDir)
	if sessionDirName != "session--with-spaces" {
		t.Errorf("expected session dir name 'session--with-spaces', got '%s'", sessionDirName)
	}
	if !strings.HasSuffix(paths.CompletionDir, "completions") {
		t.Errorf("completion dir should end with 'completions', got '%s'", paths.CompletionDir)
	}
	if !strings.HasSuffix(paths.StatsPath, "stats.json") {
		t.Errorf("stats path should end with 'stats.json', got '%s'", paths.StatsPath)
	}
	if !strings.HasSuffix(paths.SessionStatePath, "session-state.json") {
		t.Errorf("session state path should end with 'session-state.json', got '%s'", paths.SessionStatePath)
	}
}

// TestRequestFingerprintDrivesUnexpectedBreakDetection verifies the behavior covered by
// request fingerprint drives unexpected break detection.
func TestRequestFingerprintDrivesUnexpectedBreakDetection(t *testing.T) {
	// Same hashes (same request), but cache read tokens drop significantly
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1001,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 1000,
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event == nil {
		t.Fatal("expected cache break to be detected")
	}
	if !event.Unexpected {
		t.Error("expected unexpected break when fingerprint is stable but tokens drop")
	}
	if !strings.Contains(event.Reason, "stable") {
		t.Errorf("expected reason to contain 'stable', got '%s'", event.Reason)
	}
}

// TestChangedPromptMarksBreakAsExpected verifies the behavior covered by changed prompt marks
// break as expected.
func TestChangedPromptMarksBreakAsExpected(t *testing.T) {
	// Different messages hash → expected break
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1001,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         500, // changed!
		CacheReadInputTokens: 1000,
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event == nil {
		t.Fatal("expected cache break to be detected")
	}
	if event.Unexpected {
		t.Error("expected expected (not unexpected) break when prompt changes")
	}
	if !strings.Contains(event.Reason, "message payload changed") {
		t.Errorf("expected reason to contain 'message payload changed', got '%s'", event.Reason)
	}
}

// TestCompletionCacheRoundTripPersistsRecentResponse verifies the behavior covered by
// completion cache round trip persists recent response.
func TestCompletionCacheRoundTripPersistsRecentResponse(t *testing.T) {
	testEnvLock.Lock()
	defer testEnvLock.Unlock()

	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("unit-test-session")
	requestHash := "v1-0000000000000001"
	responseJSON := `{"id":"msg_test","content":[{"type":"text","text":"cached"}]}`
	usage := TokenUsage{
		InputTokens:    10,
		OutputTokens:   42,
		CacheReadInput: 12,
		CacheCreation:  5,
	}

	// Lookup before recording — should miss
	entry, _ := cache.LookupCompletion(requestHash, usage)
	if entry != nil {
		t.Error("expected nil entry before recording")
	}

	// Record response
	record := cache.RecordResponse(requestHash, responseJSON, usage)
	if record.CacheBreak != nil {
		t.Error("first record should not have cache break")
	}

	// Lookup after recording — should hit
	cached, _ := cache.LookupCompletion(requestHash, usage)
	if cached == nil {
		t.Fatal("expected cached entry after recording")
	}
	if cached.Response != responseJSON {
		t.Errorf("expected cached response to match, got '%s'", cached.Response)
	}

	// Check stats
	stats := cache.Stats()
	if stats.CompletionCacheHits != 1 {
		t.Errorf("expected 1 cache hit, got %d", stats.CompletionCacheHits)
	}
	if stats.CompletionCacheMisses != 1 {
		t.Errorf("expected 1 cache miss, got %d", stats.CompletionCacheMisses)
	}
	if stats.CompletionCacheWrites != 1 {
		t.Errorf("expected 1 cache write, got %d", stats.CompletionCacheWrites)
	}

	// Verify stats persist to disk
	persisted := readJSON[PromptCacheStats](cache.Paths().StatsPath)
	if persisted == nil {
		t.Fatal("expected stats to persist to disk")
	}
	if persisted.CompletionCacheHits != 1 {
		t.Errorf("expected persisted stats to have 1 hit, got %d", persisted.CompletionCacheHits)
	}
}

// TestDistinctRequestsDoNotCollideInCompletionCache verifies the behavior covered by distinct
// requests do not collide in completion cache.
func TestDistinctRequestsDoNotCollideInCompletionCache(t *testing.T) {
	testEnvLock.Lock()
	defer testEnvLock.Unlock()

	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("distinct-request-session")
	firstHash := "v1-0000000000000001"
	secondHash := "v1-0000000000000002"
	responseJSON := `{"id":"msg_test","content":[{"type":"text","text":"cached"}]}`
	usage := TokenUsage{
		InputTokens:    10,
		OutputTokens:   42,
		CacheReadInput: 12,
	}

	cache.RecordResponse(firstHash, responseJSON, usage)

	// Lookup with different hash — should miss
	entry, _ := cache.LookupCompletion(secondHash, usage)
	if entry != nil {
		t.Error("expected nil entry for different request hash")
	}
}

// TestExpiredCompletionEntriesAreNotReused verifies the behavior covered by expired completion
// entries are not reused.
func TestExpiredCompletionEntriesAreNotReused(t *testing.T) {
	testEnvLock.Lock()
	defer testEnvLock.Unlock()

	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	config := NewPromptCacheConfig("expired-session")
	config.CompletionTTL = 0 // immediate expiry
	cache := WithConfig(config)

	requestHash := "v1-0000000000000003"
	responseJSON := `{"id":"msg_test","content":[{"type":"text","text":"stale"}]}`
	usage := TokenUsage{
		InputTokens:    10,
		OutputTokens:   7,
		CacheReadInput: 3,
	}

	cache.RecordResponse(requestHash, responseJSON, usage)

	// Lookup — should miss due to expiry
	entry, _ := cache.LookupCompletion(requestHash, usage)
	if entry != nil {
		t.Error("expected nil entry for expired cache")
	}

	stats := cache.Stats()
	if stats.CompletionCacheHits != 0 {
		t.Errorf("expected 0 cache hits, got %d", stats.CompletionCacheHits)
	}
	if stats.CompletionCacheMisses != 1 {
		t.Errorf("expected 1 cache miss, got %d", stats.CompletionCacheMisses)
	}
}

// TestSanitizePathCapsLongValues verifies the behavior covered by sanitize path caps long values.
func TestSanitizePathCapsLongValues(t *testing.T) {
	longValue := strings.Repeat("x", 200)
	sanitized := sanitizePathSegment(longValue)
	if len(sanitized) > 80 {
		t.Errorf("expected sanitized length <= 80, got %d", len(sanitized))
	}
}

// TestRequestHashesAreVersionedAndStable verifies the behavior covered by request hashes are
// versioned and stable.
func TestRequestHashesAreVersionedAndStable(t *testing.T) {
	fingerprint := uint64(12345)
	first := requestHashHex(fingerprint)
	second := requestHashHex(fingerprint)
	if first != second {
		t.Errorf("expected stable hash, got '%s' and '%s'", first, second)
	}
	if !strings.HasPrefix(first, "v1") {
		t.Errorf("expected hash to start with 'v1', got '%s'", first)
	}
}

// TestStableHashBytesFNV1a verifies the behavior covered by stable hash bytes fn 1 a.
func TestStableHashBytesFNV1a(t *testing.T) {
	// Verify FNV-1a produces consistent results
	hash1 := stableHashBytes([]byte("hello"))
	hash2 := stableHashBytes([]byte("hello"))
	if hash1 != hash2 {
		t.Errorf("FNV-1a not stable: %x vs %x", hash1, hash2)
	}

	// Different input → different hash
	hash3 := stableHashBytes([]byte("world"))
	if hash1 == hash3 {
		t.Error("different inputs produced same hash")
	}

	// Empty input
	hash4 := stableHashBytes([]byte{})
	if hash4 != fnvOffsetBasis {
		t.Errorf("empty input should produce offset basis, got %x", hash4)
	}
}

// TestHashSerializable verifies the behavior covered by hash serializable.
func TestHashSerializable(t *testing.T) {
	// Same value → same hash
	h1 := hashSerializable("test")
	h2 := hashSerializable("test")
	if h1 != h2 {
		t.Errorf("serializable hash not stable: %x vs %x", h1, h2)
	}

	// Different values → different hash
	h3 := hashSerializable("other")
	if h1 == h3 {
		t.Error("different values produced same hash")
	}

	// Struct hashing
	type testStruct struct {
		Name  string `json:"name"`
		Value int    `json:"value"`
	}
	s1 := testStruct{Name: "a", Value: 1}
	s2 := testStruct{Name: "a", Value: 1}
	s3 := testStruct{Name: "b", Value: 2}
	if hashSerializable(s1) != hashSerializable(s2) {
		t.Error("same structs should produce same hash")
	}
	if hashSerializable(s1) == hashSerializable(s3) {
		t.Error("different structs should produce different hash")
	}
}

// TestDetectCacheBreakNoPrevious verifies the behavior covered by detect cache break no previous.
func TestDetectCacheBreakNoPrevious(t *testing.T) {
	config := NewPromptCacheConfig("test")
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		CacheReadInputTokens: 5000,
	}
	event := detectCacheBreak(&config, nil, current)
	if event != nil {
		t.Error("expected nil when no previous state")
	}
}

// TestDetectCacheBreakSmallTokenDrop verifies the behavior covered by detect cache break small
// token drop.
func TestDetectCacheBreakSmallTokenDrop(t *testing.T) {
	// Token drop below threshold → no break
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1001,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 5000, // only 1000 drop, below threshold of 2000
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event != nil {
		t.Errorf("expected no break for small token drop, got: %v", event)
	}
}

// TestDetectCacheBreakFingerprintVersionChange verifies the behavior covered by detect cache
// break fingerprint version change.
func TestDetectCacheBreakFingerprintVersionChange(t *testing.T) {
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1001,
		FingerprintVersion:   2, // version changed
		ModelHash:            100,
		SystemHash:           200,
		CacheReadInputTokens: 1000,
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event == nil {
		t.Fatal("expected cache break for fingerprint version change")
	}
	if event.Unexpected {
		t.Error("fingerprint version change should be expected (not unexpected)")
	}
	if !strings.Contains(event.Reason, "fingerprint version changed") {
		t.Errorf("expected reason to contain 'fingerprint version changed', got '%s'", event.Reason)
	}
}

// TestDetectCacheBreakModelChange verifies the behavior covered by detect cache break model change.
func TestDetectCacheBreakModelChange(t *testing.T) {
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1001,
		FingerprintVersion:   1,
		ModelHash:            200, // model changed
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 1000,
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event == nil {
		t.Fatal("expected cache break for model change")
	}
	if event.Unexpected {
		t.Error("model change should be expected (not unexpected)")
	}
	if !strings.Contains(event.Reason, "model changed") {
		t.Errorf("expected reason to contain 'model changed', got '%s'", event.Reason)
	}
}

// TestDetectCacheBreakSystemChange verifies the behavior covered by detect cache break system change.
func TestDetectCacheBreakSystemChange(t *testing.T) {
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1001,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           300, // system changed
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 1000,
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event == nil {
		t.Fatal("expected cache break for system change")
	}
	if !strings.Contains(event.Reason, "system prompt changed") {
		t.Errorf("expected reason to contain 'system prompt changed', got '%s'", event.Reason)
	}
}

// TestDetectCacheBreakToolsChange verifies the behavior covered by detect cache break tools change.
func TestDetectCacheBreakToolsChange(t *testing.T) {
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1001,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            400, // tools changed
		MessagesHash:         400,
		CacheReadInputTokens: 1000,
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event == nil {
		t.Fatal("expected cache break for tools change")
	}
	if !strings.Contains(event.Reason, "tool definitions changed") {
		t.Errorf("expected reason to contain 'tool definitions changed', got '%s'", event.Reason)
	}
}

// TestDetectCacheBreakTTLExpiry verifies the behavior covered by detect cache break ttl expiry.
func TestDetectCacheBreakTTLExpiry(t *testing.T) {
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   0, // long ago
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   301, // 301 seconds later, beyond 300s TTL
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 1000,
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event == nil {
		t.Fatal("expected cache break for TTL expiry")
	}
	if event.Unexpected {
		t.Error("TTL expiry should be expected (not unexpected)")
	}
	if !strings.Contains(event.Reason, "TTL expiry") {
		t.Errorf("expected reason to contain 'TTL expiry', got '%s'", event.Reason)
	}
}

// TestRecordUsageWithoutResponse verifies the behavior covered by record usage without response.
func TestRecordUsageWithoutResponse(t *testing.T) {
	testEnvLock.Lock()
	defer testEnvLock.Unlock()

	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("usage-only-session")
	requestHash := "v1-0000000000000004"
	usage := TokenUsage{
		InputTokens:    10,
		OutputTokens:   42,
		CacheReadInput: 12,
		CacheCreation:  5,
	}

	record := cache.RecordUsage(requestHash, usage)
	if record.CacheBreak != nil {
		t.Error("first usage record should not have cache break")
	}

	stats := cache.Stats()
	if stats.TrackedRequests != 1 {
		t.Errorf("expected 1 tracked request, got %d", stats.TrackedRequests)
	}
	if stats.CompletionCacheWrites != 0 {
		t.Errorf("expected 0 cache writes for RecordUsage, got %d", stats.CompletionCacheWrites)
	}
}

// TestApplyUsageToStats verifies the behavior covered by apply usage to stats.
func TestApplyUsageToStats(t *testing.T) {
	stats := PromptCacheStats{}
	usage := TokenUsage{
		CacheCreation:  5,
		CacheReadInput: 12,
	}
	requestHash := "test-hash"
	applyUsageToStats(&stats, usage, requestHash, "test-source")

	if stats.TotalCacheCreationInputTokens != 5 {
		t.Errorf("expected total cache creation 5, got %d", stats.TotalCacheCreationInputTokens)
	}
	if stats.TotalCacheReadInputTokens != 12 {
		t.Errorf("expected total cache read 12, got %d", stats.TotalCacheReadInputTokens)
	}
	if *stats.LastCacheCreationInputTokens != 5 {
		t.Errorf("expected last cache creation 5, got %d", *stats.LastCacheCreationInputTokens)
	}
	if *stats.LastCacheReadInputTokens != 12 {
		t.Errorf("expected last cache read 12, got %d", *stats.LastCacheReadInputTokens)
	}
	if *stats.LastRequestHash != requestHash {
		t.Errorf("expected last request hash '%s', got '%s'", requestHash, *stats.LastRequestHash)
	}
	if *stats.LastCacheSource != "test-source" {
		t.Errorf("expected last cache source 'test-source', got '%s'", *stats.LastCacheSource)
	}
}

// TestCacheBreakTokenDropCalculation verifies the behavior covered by cache break token drop
// calculation.
func TestCacheBreakTokenDropCalculation(t *testing.T) {
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1001,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 1000,
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event == nil {
		t.Fatal("expected cache break")
	}
	if event.TokenDrop != 5000 {
		t.Errorf("expected token drop 5000, got %d", event.TokenDrop)
	}
	if event.PreviousCacheReadInputTokens != 6000 {
		t.Errorf("expected previous tokens 6000, got %d", event.PreviousCacheReadInputTokens)
	}
	if event.CurrentCacheReadInputTokens != 1000 {
		t.Errorf("expected current tokens 1000, got %d", event.CurrentCacheReadInputTokens)
	}
}

// TestMultipleCacheBreakReasons verifies the behavior covered by multiple cache break reasons.
func TestMultipleCacheBreakReasons(t *testing.T) {
	previous := &TrackedPromptState{
		ObservedAtUnixSecs:   1000,
		FingerprintVersion:   1,
		ModelHash:            100,
		SystemHash:           200,
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 6000,
	}
	current := &TrackedPromptState{
		ObservedAtUnixSecs:   1001,
		FingerprintVersion:   1,
		ModelHash:            200, // changed
		SystemHash:           300, // changed
		ToolsHash:            300,
		MessagesHash:         400,
		CacheReadInputTokens: 1000,
	}
	config := NewPromptCacheConfig("test")
	event := detectCacheBreak(&config, previous, current)
	if event == nil {
		t.Fatal("expected cache break")
	}
	if !strings.Contains(event.Reason, "model changed") {
		t.Errorf("expected 'model changed' in reason, got '%s'", event.Reason)
	}
	if !strings.Contains(event.Reason, "system prompt changed") {
		t.Errorf("expected 'system prompt changed' in reason, got '%s'", event.Reason)
	}
}

// TestCompletionCacheFingerprintVersionMismatch verifies the behavior covered by completion
// cache fingerprint version mismatch.
func TestCompletionCacheFingerprintVersionMismatch(t *testing.T) {
	testEnvLock.Lock()
	defer testEnvLock.Unlock()

	tempRoot := t.TempDir()
	os.Setenv("CLAUDE_CONFIG_HOME", tempRoot)
	defer os.Unsetenv("CLAUDE_CONFIG_HOME")

	cache := NewPromptCache("fingerprint-version-session")
	requestHash := "v1-0000000000000005"
	responseJSON := `{"id":"msg_test"}`
	usage := TokenUsage{InputTokens: 10, OutputTokens: 5}

	cache.RecordResponse(requestHash, responseJSON, usage)

	// Manually corrupt the fingerprint version in the cached file
	paths := cache.Paths()
	entryPath := filepath.Join(paths.CompletionDir, requestHash+".json")
	data, err := os.ReadFile(entryPath)
	if err != nil {
		t.Fatalf("failed to read cache entry: %v", err)
	}
	// Replace fingerprint_version: 1 with 99
	corrupted := strings.Replace(string(data), `"fingerprint_version": 1`, `"fingerprint_version": 99`, 1)
	os.WriteFile(entryPath, []byte(corrupted), 0644)

	// Lookup — should miss due to version mismatch
	entry, _ := cache.LookupCompletion(requestHash, usage)
	if entry != nil {
		t.Error("expected nil entry for fingerprint version mismatch")
	}

	stats := cache.Stats()
	if stats.CompletionCacheMisses != 1 {
		t.Errorf("expected 1 cache miss, got %d", stats.CompletionCacheMisses)
	}
}
