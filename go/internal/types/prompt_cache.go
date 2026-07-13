// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// PromptCacheEntry / CacheControl: Anthropic cache-control metadata for request optimization — marks which parts of the system prompt and message history should be cached to reduce latency.
package types

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Prompt cache constants.
const (
	defaultCompletionTTL             = 5 * time.Minute
	defaultPromptTTL                 = 5 * time.Minute
	defaultCacheBreakMinDrop  uint32 = 2000
	maxSanitizedLength               = 80
	requestFingerprintVersion uint32 = 1
	requestFingerprintPrefix         = "v1"
)

// PromptCacheConfig holds configuration for the prompt cache.
type PromptCacheConfig struct {
	SessionID         string
	CompletionTTL     time.Duration
	PromptTTL         time.Duration
	CacheBreakMinDrop uint32
}

// NewPromptCacheConfig constructs and returns prompt cache config.
func NewPromptCacheConfig(sessionID string) PromptCacheConfig {
	return PromptCacheConfig{
		SessionID:         sessionID,
		CompletionTTL:     defaultCompletionTTL,
		PromptTTL:         defaultPromptTTL,
		CacheBreakMinDrop: defaultCacheBreakMinDrop,
	}
}

// PromptCachePaths holds filesystem paths for cache storage.
type PromptCachePaths struct {
	Root             string `json:"root"`
	SessionDir       string `json:"session_dir"`
	CompletionDir    string `json:"completion_dir"`
	SessionStatePath string `json:"session_state_path"`
	StatsPath        string `json:"stats_path"`
}

// ForSessionPaths implements the for session paths operation.
func ForSessionPaths(sessionID string) PromptCachePaths {
	root := baseCacheRoot()
	sanitized := sanitizePathSegment(sessionID)
	sessionDir := filepath.Join(root, sanitized)
	completionDir := filepath.Join(sessionDir, "completions")
	return PromptCachePaths{
		Root:             root,
		SessionDir:       sessionDir,
		CompletionDir:    completionDir,
		SessionStatePath: filepath.Join(sessionDir, "session-state.json"),
		StatsPath:        filepath.Join(sessionDir, "stats.json"),
	}
}

// PromptCachePaths.CompletionEntryPath implements the completion entry path operation for the
// PromptCachePaths receiver.
func (p *PromptCachePaths) CompletionEntryPath(requestHash string) string {
	return filepath.Join(p.CompletionDir, requestHash+".json")
}

// PromptCacheStats tracks cache statistics.
type PromptCacheStats struct {
	TrackedRequests               uint64  `json:"tracked_requests"`
	CompletionCacheHits           uint64  `json:"completion_cache_hits"`
	CompletionCacheMisses         uint64  `json:"completion_cache_misses"`
	CompletionCacheWrites         uint64  `json:"completion_cache_writes"`
	ExpectedInvalidations         uint64  `json:"expected_invalidations"`
	UnexpectedCacheBreaks         uint64  `json:"unexpected_cache_breaks"`
	TotalCacheCreationInputTokens uint64  `json:"total_cache_creation_input_tokens"`
	TotalCacheReadInputTokens     uint64  `json:"total_cache_read_input_tokens"`
	LastCacheCreationInputTokens  *uint32 `json:"last_cache_creation_input_tokens,omitempty"`
	LastCacheReadInputTokens      *uint32 `json:"last_cache_read_input_tokens,omitempty"`
	LastRequestHash               *string `json:"last_request_hash,omitempty"`
	LastCompletionCacheKey        *string `json:"last_completion_cache_key,omitempty"`
	LastBreakReason               *string `json:"last_break_reason,omitempty"`
	LastCacheSource               *string `json:"last_cache_source,omitempty"`
}

// CacheBreakEvent records when the prompt cache breaks.
type CacheBreakEvent struct {
	Unexpected                   bool   `json:"unexpected"`
	Reason                       string `json:"reason"`
	PreviousCacheReadInputTokens uint32 `json:"previous_cache_read_input_tokens"`
	CurrentCacheReadInputTokens  uint32 `json:"current_cache_read_input_tokens"`
	TokenDrop                    uint32 `json:"token_drop"`
}

// PromptCacheRecord is the result of recording usage.
type PromptCacheRecord struct {
	CacheBreak *CacheBreakEvent `json:"cache_break,omitempty"`
	Stats      PromptCacheStats `json:"stats"`
}

// TrackedPromptState tracks state for cache break detection.
type TrackedPromptState struct {
	ObservedAtUnixSecs   uint64 `json:"observed_at_unix_secs"`
	FingerprintVersion   uint32 `json:"fingerprint_version"`
	ModelHash            uint64 `json:"model_hash"`
	SystemHash           uint64 `json:"system_hash"`
	ToolsHash            uint64 `json:"tools_hash"`
	MessagesHash         uint64 `json:"messages_hash"`
	CacheReadInputTokens uint32 `json:"cache_read_input_tokens"`
}

// CompletionCacheEntry is a cached API response.
type CompletionCacheEntry struct {
	CachedAtUnixSecs   uint64 `json:"cached_at_unix_secs"`
	FingerprintVersion uint32 `json:"fingerprint_version"`
	Response           string `json:"response"` // JSON-serialized MessageResponse
}

// PromptCache is a file-based prompt cache with completion caching and break detection.
type PromptCache struct {
	mu       sync.Mutex
	config   PromptCacheConfig
	paths    PromptCachePaths
	stats    PromptCacheStats
	previous *TrackedPromptState
}

// NewPromptCache constructs and returns prompt cache.
func NewPromptCache(sessionID string) *PromptCache {
	return WithConfig(NewPromptCacheConfig(sessionID))
}

// WithConfig implements the with config operation.
func WithConfig(config PromptCacheConfig) *PromptCache {
	paths := ForSessionPaths(config.SessionID)
	stats := readJSON[PromptCacheStats](paths.StatsPath)
	if stats == nil {
		stats = &PromptCacheStats{}
	}
	return &PromptCache{
		config:   config,
		paths:    paths,
		stats:    *stats,
		previous: nil,
	}
}

// PromptCache.Paths implements the paths operation for the PromptCache receiver.
func (pc *PromptCache) Paths() PromptCachePaths {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	return pc.paths
}

// PromptCache.Stats implements the stats operation for the PromptCache receiver.
func (pc *PromptCache) Stats() PromptCacheStats {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	return pc.stats
}

// LookupCompletion checks if a cached response exists for the given request.
func (pc *PromptCache) LookupCompletion(requestHash string, usage TokenUsage) (*CompletionCacheEntry, error) {
	pc.mu.Lock()
	paths := pc.paths
	ttl := pc.config.CompletionTTL
	pc.mu.Unlock()

	entryPath := paths.CompletionEntryPath(requestHash)
	data, err := os.ReadFile(entryPath)
	if err != nil {
		pc.mu.Lock()
		pc.stats.CompletionCacheMisses++
		pc.stats.LastCompletionCacheKey = &requestHash
		persistState(pc)
		pc.mu.Unlock()
		return nil, nil
	}

	var entry CompletionCacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		pc.mu.Lock()
		pc.stats.CompletionCacheMisses++
		pc.stats.LastCompletionCacheKey = &requestHash
		persistState(pc)
		pc.mu.Unlock()
		return nil, nil
	}

	if entry.FingerprintVersion != requestFingerprintVersion {
		pc.mu.Lock()
		pc.stats.CompletionCacheMisses++
		key := requestHash
		pc.stats.LastCompletionCacheKey = &key
		os.Remove(entryPath)
		persistState(pc)
		pc.mu.Unlock()
		return nil, nil
	}

	now := uint64(time.Now().Unix())
	if now-entry.CachedAtUnixSecs >= uint64(ttl.Seconds()) {
		pc.mu.Lock()
		pc.stats.CompletionCacheMisses++
		key := requestHash
		pc.stats.LastCompletionCacheKey = &key
		os.Remove(entryPath)
		persistState(pc)
		pc.mu.Unlock()
		return nil, nil
	}

	pc.mu.Lock()
	defer pc.mu.Unlock()
	pc.stats.CompletionCacheHits++
	key := requestHash
	pc.stats.LastCompletionCacheKey = &key
	applyUsageToStats(&pc.stats, usage, key, "completion-cache")
	pc.previous = &TrackedPromptState{
		CacheReadInputTokens: usage.CacheReadInput,
	}
	persistState(pc)
	return &entry, nil
}

// RecordResponse records a response and caches it.
func (pc *PromptCache) RecordResponse(requestHash string, responseJSON string, usage TokenUsage) PromptCacheRecord {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	previous := pc.previous
	current := TrackedPromptState{
		CacheReadInputTokens: usage.CacheReadInput,
	}
	cacheBreak := detectCacheBreak(&pc.config, previous, &current)

	pc.stats.TrackedRequests++
	applyUsageToStats(&pc.stats, usage, requestHash, "api-response")
	if cacheBreak != nil {
		if cacheBreak.Unexpected {
			pc.stats.UnexpectedCacheBreaks++
		} else {
			pc.stats.ExpectedInvalidations++
		}
		reason := cacheBreak.Reason
		pc.stats.LastBreakReason = &reason
	}

	pc.previous = &current
	writeCompletionEntry(&pc.paths, requestHash, responseJSON)
	pc.stats.CompletionCacheWrites++
	persistState(pc)

	return PromptCacheRecord{
		CacheBreak: cacheBreak,
		Stats:      pc.stats,
	}
}

// RecordUsage records usage without caching the full response.
func (pc *PromptCache) RecordUsage(requestHash string, usage TokenUsage) PromptCacheRecord {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	previous := pc.previous
	current := TrackedPromptState{
		CacheReadInputTokens: usage.CacheReadInput,
	}
	cacheBreak := detectCacheBreak(&pc.config, previous, &current)

	pc.stats.TrackedRequests++
	applyUsageToStats(&pc.stats, usage, requestHash, "api-response")
	if cacheBreak != nil {
		if cacheBreak.Unexpected {
			pc.stats.UnexpectedCacheBreaks++
		} else {
			pc.stats.ExpectedInvalidations++
		}
		reason := cacheBreak.Reason
		pc.stats.LastBreakReason = &reason
	}

	pc.previous = &current
	persistState(pc)

	return PromptCacheRecord{
		CacheBreak: cacheBreak,
		Stats:      pc.stats,
	}
}

// detectCacheBreak implements the detect cache break operation.
func detectCacheBreak(config *PromptCacheConfig, previous *TrackedPromptState, current *TrackedPromptState) *CacheBreakEvent {
	if previous == nil {
		return nil
	}
	if previous.FingerprintVersion != current.FingerprintVersion {
		reason := fmt.Sprintf("fingerprint version changed (v%d -> v%d)",
			previous.FingerprintVersion, current.FingerprintVersion)
		tokenDrop := prevCacheRead(previous) - current.CacheReadInputTokens
		return &CacheBreakEvent{
			Unexpected:                   false,
			Reason:                       reason,
			PreviousCacheReadInputTokens: prevCacheRead(previous),
			CurrentCacheReadInputTokens:  current.CacheReadInputTokens,
			TokenDrop:                    tokenDrop,
		}
	}

	tokenDrop := prevCacheRead(previous) - current.CacheReadInputTokens
	if tokenDrop < config.CacheBreakMinDrop {
		return nil
	}

	var reasons []string
	if previous.ModelHash != current.ModelHash {
		reasons = append(reasons, "model changed")
	}
	if previous.SystemHash != current.SystemHash {
		reasons = append(reasons, "system prompt changed")
	}
	if previous.ToolsHash != current.ToolsHash {
		reasons = append(reasons, "tool definitions changed")
	}
	if previous.MessagesHash != current.MessagesHash {
		reasons = append(reasons, "message payload changed")
	}

	elapsed := current.ObservedAtUnixSecs - prevObserved(previous)
	if len(reasons) == 0 {
		if elapsed > uint64(config.PromptTTL.Seconds()) {
			reason := fmt.Sprintf("possible prompt cache TTL expiry after %ds", elapsed)
			return &CacheBreakEvent{
				Unexpected:                   false,
				Reason:                       reason,
				PreviousCacheReadInputTokens: prevCacheRead(previous),
				CurrentCacheReadInputTokens:  current.CacheReadInputTokens,
				TokenDrop:                    tokenDrop,
			}
		}
		reason := "cache read tokens dropped while prompt fingerprint remained stable"
		return &CacheBreakEvent{
			Unexpected:                   true,
			Reason:                       reason,
			PreviousCacheReadInputTokens: prevCacheRead(previous),
			CurrentCacheReadInputTokens:  current.CacheReadInputTokens,
			TokenDrop:                    tokenDrop,
		}
	}

	reason := strings.Join(reasons, ", ")
	return &CacheBreakEvent{
		Unexpected:                   false,
		Reason:                       reason,
		PreviousCacheReadInputTokens: prevCacheRead(previous),
		CurrentCacheReadInputTokens:  current.CacheReadInputTokens,
		TokenDrop:                    tokenDrop,
	}
}

// applyUsageToStats implements the apply usage to stats operation.
func applyUsageToStats(stats *PromptCacheStats, usage TokenUsage, requestHash string, source string) {
	stats.TotalCacheCreationInputTokens += uint64(usage.CacheCreation)
	stats.TotalCacheReadInputTokens += uint64(usage.CacheReadInput)
	stats.LastCacheCreationInputTokens = &usage.CacheCreation
	stats.LastCacheReadInputTokens = &usage.CacheReadInput
	stats.LastRequestHash = &requestHash
	stats.LastCacheSource = &source
}

// persistState implements the persist state operation.
func persistState(pc *PromptCache) {
	os.MkdirAll(pc.paths.CompletionDir, 0755)
	writeJSON(pc.paths.StatsPath, pc.stats)
	if pc.previous != nil {
		writeJSON(pc.paths.SessionStatePath, pc.previous)
	}
}

// writeCompletionEntry implements the write completion entry operation.
func writeCompletionEntry(paths *PromptCachePaths, requestHash string, responseJSON string) {
	os.MkdirAll(paths.CompletionDir, 0755)
	entry := CompletionCacheEntry{
		CachedAtUnixSecs:   uint64(time.Now().Unix()),
		FingerprintVersion: requestFingerprintVersion,
		Response:           responseJSON,
	}
	writeJSON(paths.CompletionEntryPath(requestHash), entry)
}

// readJSON reads a JSON file into a typed value and returns nil when the file
// is missing or cannot be decoded.
func readJSON[T any](path string) *T {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return nil
	}
	return &v
}

// writeJSON marshals a typed value with indentation and writes it to the given
// path.
func writeJSON[T any](path string, value T) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}

// requestHashHex implements the request hash hex operation.
func requestHashHex(fingerprint uint64) string {
	return fmt.Sprintf("%s-%016x", requestFingerprintPrefix, fingerprint)
}

// sanitizePathSegment implements the sanitize path segment operation.
func sanitizePathSegment(value string) string {
	sanitized := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, value)
	if len(sanitized) <= maxSanitizedLength {
		return sanitized
	}
	suffix := fmt.Sprintf("-%x", hashString(value))
	prefixLen := maxSanitizedLength - len(suffix)
	if prefixLen < 0 {
		prefixLen = 0
	}
	return sanitized[:prefixLen] + suffix
}

// hashString implements the hash string operation.
func hashString(value string) uint64 {
	return stableHashBytes([]byte(value))
}

// baseCacheRoot implements the base cache root operation.
func baseCacheRoot() string {
	if configHome := os.Getenv("CLAUDE_CONFIG_HOME"); configHome != "" {
		return filepath.Join(configHome, "cache", "prompt-cache")
	}
	if home := os.Getenv("HOME"); home != "" {
		return filepath.Join(home, ".claude", "cache", "prompt-cache")
	}
	return filepath.Join(os.TempDir(), "claude-prompt-cache")
}

// prevCacheRead implements the prev cache read operation.
func prevCacheRead(state *TrackedPromptState) uint32 {
	if state == nil {
		return 0
	}
	return state.CacheReadInputTokens
}

// prevObserved implements the prev observed operation.
func prevObserved(state *TrackedPromptState) uint64 {
	if state == nil {
		return 0
	}
	return state.ObservedAtUnixSecs
}

// hashSerializable computes a stable FNV-1a hash of any JSON-serializable value.
func hashSerializable(value any) uint64 {
	jsonBytes, err := json.Marshal(value)
	if err != nil {
		jsonBytes = []byte{}
	}
	return stableHashBytes(jsonBytes)
}
