// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Request fingerprinting (FNV-1a hash) and cache hit/miss logic for Anthropic prompt caching. Manages in-memory LRU of sanitized fingerprints mapped to original text.
package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	defaultCompletionTTL     = 5 * time.Minute
	defaultPromptTTL         = 5 * time.Minute
	defaultBreakMinDrop      = 2000
	maxSanitizedLength       = 80
	requestFingerprintV      = 1
	requestFingerprintPrefix = "v1"
	fnvOffsetBasis           = uint64(0xcbf29ce484222325)
	fnvPrime                 = uint64(0x100000001b3)
)

// PromptCacheConfig holds configuration for the prompt cache.
type PromptCacheConfig struct {
	SessionID         string
	CompletionTTL     time.Duration
	PromptTTL         time.Duration
	CacheBreakMinDrop uint32
}

// NewPromptCacheConfig creates a config with default TTLs for the given session ID.
func NewPromptCacheConfig(sessionID string) PromptCacheConfig {
	return PromptCacheConfig{
		SessionID:         sessionID,
		CompletionTTL:     defaultCompletionTTL,
		PromptTTL:         defaultPromptTTL,
		CacheBreakMinDrop: defaultBreakMinDrop,
	}
}

// PromptCachePaths holds the filesystem paths used by the prompt cache.
type PromptCachePaths struct {
	Root             string
	SessionDir       string
	CompletionDir    string
	SessionStatePath string
	StatsPath        string
}

// ForSession computes cache paths for the given session ID.
func ForSession(sessionID string) PromptCachePaths {
	root := baseCacheRoot()
	sessionSegment := sanitizePathSegment(sessionID)
	sessionDir := filepath.Join(root, sessionSegment)
	completionDir := filepath.Join(sessionDir, "completions")
	return PromptCachePaths{
		Root:             root,
		SessionDir:       sessionDir,
		CompletionDir:    completionDir,
		SessionStatePath: filepath.Join(sessionDir, "session-state.json"),
		StatsPath:        filepath.Join(sessionDir, "stats.json"),
	}
}

// CompletionEntryPath returns the path for a completion cache entry.
func (p PromptCachePaths) CompletionEntryPath(requestHash string) string {
	return filepath.Join(p.CompletionDir, fmt.Sprintf("%s.json", requestHash))
}

// PromptCacheStats tracks cache hit/miss/write statistics.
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

// CacheBreakEvent records a cache break with metadata.
type CacheBreakEvent struct {
	Unexpected                   bool   `json:"unexpected"`
	Reason                       string `json:"reason"`
	PreviousCacheReadInputTokens uint32 `json:"previous_cache_read_input_tokens"`
	CurrentCacheReadInputTokens  uint32 `json:"current_cache_read_input_tokens"`
	TokenDrop                    uint32 `json:"token_drop"`
}

// PromptCacheRecord is the result of recording a response/usage.
type PromptCacheRecord struct {
	CacheBreak *CacheBreakEvent `json:"cache_break,omitempty"`
	Stats      PromptCacheStats `json:"stats"`
}

// PromptCache provides per-session prompt caching with completion cache and
// cache-break detection. Equivalent to Rust's PromptCache.
type PromptCache struct {
	mu       sync.Mutex
	config   PromptCacheConfig
	paths    PromptCachePaths
	stats    PromptCacheStats
	previous *TrackedPromptState
}

// NewPromptCache creates a prompt cache for the given session ID with default config.
func NewPromptCache(sessionID string) *PromptCache {
	return NewPromptCacheWithConfig(NewPromptCacheConfig(sessionID))
}

// NewPromptCacheWithConfig creates a prompt cache with the given configuration.
func NewPromptCacheWithConfig(config PromptCacheConfig) *PromptCache {
	paths := ForSession(config.SessionID)
	var stats PromptCacheStats
	if s := readJSON[PromptCacheStats](paths.StatsPath); s != nil {
		stats = *s
	}
	previous := readJSON[TrackedPromptState](paths.SessionStatePath)
	return &PromptCache{
		config:   config,
		paths:    paths,
		stats:    stats,
		previous: previous,
	}
}

// Paths returns the cache paths.
func (pc *PromptCache) Paths() PromptCachePaths {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	return pc.paths
}

// Stats returns a copy of the current stats.
func (pc *PromptCache) Stats() PromptCacheStats {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	return pc.stats
}

// LookupCompletion checks the completion cache for a matching request.
// Returns the cached response if found and not expired, nil otherwise.
func (pc *PromptCache) LookupCompletion(request *MessageRequest) *MessageResponse {
	requestHash := requestHashHex(request)
	pc.mu.Lock()
	paths := pc.paths
	ttl := pc.config.CompletionTTL
	pc.mu.Unlock()

	entryPath := paths.CompletionEntryPath(requestHash)
	entry := readJSON[CompletionCacheEntry](entryPath)
	if entry == nil {
		pc.mu.Lock()
		pc.stats.CompletionCacheMisses++
		pc.stats.LastCompletionCacheKey = &requestHash
		persistState(pc)
		pc.mu.Unlock()
		return nil
	}

	if entry.FingerprintVersion != requestFingerprintV {
		pc.mu.Lock()
		pc.stats.CompletionCacheMisses++
		pc.stats.LastCompletionCacheKey = &requestHash
		_ = os.Remove(entryPath)
		persistState(pc)
		pc.mu.Unlock()
		return nil
	}

	expired := time.Since(time.Unix(int64(entry.CachedAtUnixSecs), 0)) >= ttl
	pc.mu.Lock()
	pc.stats.LastCompletionCacheKey = &requestHash
	if expired {
		pc.stats.CompletionCacheMisses++
		_ = os.Remove(entryPath)
		persistState(pc)
		pc.mu.Unlock()
		return nil
	}

	pc.stats.CompletionCacheHits++
	applyUsageToStats(&pc.stats, &entry.Response.Usage, requestHash, "completion-cache")
	pc.previous = trackedPromptStateFromUsage(request, &entry.Response.Usage)
	persistState(pc)
	resp := entry.Response
	pc.mu.Unlock()
	return &resp
}

// RecordResponse records an API response and caches the completion.
func (pc *PromptCache) RecordResponse(request *MessageRequest, response *MessageResponse) PromptCacheRecord {
	return pc.recordUsageInternal(request, &response.Usage, response)
}

// RecordUsage records usage without caching a completion.
func (pc *PromptCache) RecordUsage(request *MessageRequest, usage *Usage) PromptCacheRecord {
	return pc.recordUsageInternal(request, usage, nil)
}

// PromptCache.recordUsageInternal implements the record usage internal operation for the
// PromptCache receiver.
func (pc *PromptCache) recordUsageInternal(
	request *MessageRequest,
	usage *Usage,
	response *MessageResponse,
) PromptCacheRecord {
	requestHash := requestHashHex(request)
	pc.mu.Lock()
	defer pc.mu.Unlock()

	previous := pc.previous
	current := trackedPromptStateFromUsage(request, usage)
	cacheBreak := detectCacheBreak(&pc.config, previous, current)

	pc.stats.TrackedRequests++
	applyUsageToStats(&pc.stats, usage, requestHash, "api-response")
	if cacheBreak != nil {
		if cacheBreak.Unexpected {
			pc.stats.UnexpectedCacheBreaks++
		} else {
			pc.stats.ExpectedInvalidations++
		}
		pc.stats.LastBreakReason = &cacheBreak.Reason
	}

	pc.previous = current
	if response != nil {
		writeCompletionEntry(&pc.paths, requestHash, response)
		pc.stats.CompletionCacheWrites++
	}
	persistState(pc)

	return PromptCacheRecord{
		CacheBreak: cacheBreak,
		Stats:      pc.stats,
	}
}

// --- Internal types ---

type CompletionCacheEntry struct {
	CachedAtUnixSecs   uint64          `json:"cached_at_unix_secs"`
	FingerprintVersion uint32          `json:"fingerprint_version"`
	Response           MessageResponse `json:"response"`
}

type TrackedPromptState struct {
	ObservedAtUnixSecs   uint64 `json:"observed_at_unix_secs"`
	FingerprintVersion   uint32 `json:"fingerprint_version"`
	ModelHash            uint64 `json:"model_hash"`
	SystemHash           uint64 `json:"system_hash"`
	ToolsHash            uint64 `json:"tools_hash"`
	MessagesHash         uint64 `json:"messages_hash"`
	CacheReadInputTokens uint32 `json:"cache_read_input_tokens"`
}

// trackedPromptStateFromUsage implements the tracked prompt state from usage operation.
func trackedPromptStateFromUsage(request *MessageRequest, usage *Usage) *TrackedPromptState {
	h := computeRequestFingerprints(request)
	return &TrackedPromptState{
		ObservedAtUnixSecs:   nowUnixSecs(),
		FingerprintVersion:   requestFingerprintV,
		ModelHash:            h.model,
		SystemHash:           h.system,
		ToolsHash:            h.tools,
		MessagesHash:         h.messages,
		CacheReadInputTokens: usage.CacheReadInputTokens,
	}
}

type requestFingerprints struct {
	model    uint64
	system   uint64
	tools    uint64
	messages uint64
}

// computeRequestFingerprints implements the compute request fingerprints operation.
func computeRequestFingerprints(request *MessageRequest) requestFingerprints {
	return requestFingerprints{
		model:    hashSerializable(request.Model),
		system:   hashSerializable(request.System),
		tools:    hashSerializable(request.Tools),
		messages: hashSerializable(request.Messages),
	}
}

// detectCacheBreak implements the detect cache break operation.
func detectCacheBreak(
	config *PromptCacheConfig,
	previous *TrackedPromptState,
	current *TrackedPromptState,
) *CacheBreakEvent {
	if previous == nil {
		return nil
	}
	if previous.FingerprintVersion != current.FingerprintVersion {
		return &CacheBreakEvent{
			Unexpected:                   false,
			Reason:                       fmt.Sprintf("fingerprint version changed (v%d -> v%d)", previous.FingerprintVersion, current.FingerprintVersion),
			PreviousCacheReadInputTokens: previous.CacheReadInputTokens,
			CurrentCacheReadInputTokens:  current.CacheReadInputTokens,
			TokenDrop:                    previous.CacheReadInputTokens - current.CacheReadInputTokens,
		}
	}

	tokenDrop := previous.CacheReadInputTokens - current.CacheReadInputTokens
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

	elapsed := current.ObservedAtUnixSecs - previous.ObservedAtUnixSecs

	var unexpected bool
	var reason string
	if len(reasons) == 0 {
		if elapsed > uint64(config.PromptTTL.Seconds()) {
			unexpected = false
			reason = fmt.Sprintf("possible prompt cache TTL expiry after %ds", elapsed)
		} else {
			unexpected = true
			reason = "cache read tokens dropped while prompt fingerprint remained stable"
		}
	} else {
		unexpected = false
		reason = strings.Join(reasons, ", ")
	}

	return &CacheBreakEvent{
		Unexpected:                   unexpected,
		Reason:                       reason,
		PreviousCacheReadInputTokens: previous.CacheReadInputTokens,
		CurrentCacheReadInputTokens:  current.CacheReadInputTokens,
		TokenDrop:                    tokenDrop,
	}
}

// applyUsageToStats implements the apply usage to stats operation.
func applyUsageToStats(stats *PromptCacheStats, usage *Usage, requestHash, source string) {
	stats.TotalCacheCreationInputTokens += uint64(usage.CacheCreationInputTokens)
	stats.TotalCacheReadInputTokens += uint64(usage.CacheReadInputTokens)
	stats.LastCacheCreationInputTokens = &usage.CacheCreationInputTokens
	stats.LastCacheReadInputTokens = &usage.CacheReadInputTokens
	stats.LastRequestHash = &requestHash
	stats.LastCacheSource = &source
}

// persistState implements the persist state operation.
func persistState(pc *PromptCache) {
	_ = ensureCacheDirs(&pc.paths)
	_ = writeJSON(pc.paths.StatsPath, pc.stats)
	if pc.previous != nil {
		_ = writeJSON(pc.paths.SessionStatePath, *pc.previous)
	}
}

// writeCompletionEntry implements the write completion entry operation.
func writeCompletionEntry(paths *PromptCachePaths, requestHash string, response *MessageResponse) {
	_ = ensureCacheDirs(paths)
	entry := CompletionCacheEntry{
		CachedAtUnixSecs:   nowUnixSecs(),
		FingerprintVersion: requestFingerprintV,
		Response:           *response,
	}
	_ = writeJSON(paths.CompletionEntryPath(requestHash), entry)
}

// ensureCacheDirs implements the ensure cache dirs operation.
func ensureCacheDirs(paths *PromptCachePaths) error {
	return os.MkdirAll(paths.CompletionDir, 0o755)
}

// writeJSON marshals a typed value with indentation and writes it to the given
// path.
func writeJSON[T any](path string, value T) error {
	jsonBytes, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, jsonBytes, 0o644)
}

// readJSON reads a JSON file into a typed value and returns nil when the file
// is missing or cannot be decoded.
func readJSON[T any](path string) *T {
	bytes, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var v T
	if err := json.Unmarshal(bytes, &v); err != nil {
		return nil
	}
	return &v
}

// requestHashHex implements the request hash hex operation.
func requestHashHex(request *MessageRequest) string {
	h := hashSerializable(request)
	return fmt.Sprintf("%s-%016x", requestFingerprintPrefix, h)
}

// hashSerializable marshals a typed value and hashes the JSON bytes, falling
// back to an empty payload when the value cannot be marshaled.
func hashSerializable[T any](value T) uint64 {
	jsonBytes, err := json.Marshal(value)
	if err != nil {
		jsonBytes = []byte{}
	}
	return stableHashBytes(jsonBytes)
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
	h := hashString(value)
	suffix := fmt.Sprintf("-%x", h)
	return sanitized[:maxSanitizedLength-len(suffix)] + suffix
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

// nowUnixSecs implements the now unix secs operation.
func nowUnixSecs() uint64 {
	return uint64(time.Now().Unix())
}

// stableHashBytes implements the stable hash bytes operation.
func stableHashBytes(bytes []byte) uint64 {
	hash := fnvOffsetBasis
	for _, b := range bytes {
		hash ^= uint64(b)
		hash = hash * fnvPrime
	}
	return hash
}
