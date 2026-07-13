// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ThresholdConfig with small/medium/large token thresholds for dynamic compaction decisions. Supports env var overrides (TASTECODE_COMPACT_SMALL/MEDIUM/LARGE) and reads from .tastecode/settings.json.
package compact

import (
	"fmt"
	"os"
	"strconv"
	"sync"
)

// ThresholdConfig holds the configurable thresholds for different session sizes.
type ThresholdConfig struct {
	SmallThreshold  uint32 `json:"small_threshold"`
	MediumThreshold uint32 `json:"medium_threshold"`
	LargeThreshold  uint32 `json:"large_threshold"`
	DefaultFallback uint32 `json:"default_fallback"`
}

// DefaultThresholdConfig returns the default threshold configuration.
func DefaultThresholdConfig() ThresholdConfig {
	return ThresholdConfig{
		SmallThreshold:  60_000,
		MediumThreshold: 120_000,
		LargeThreshold:  200_000,
		DefaultFallback: 120_000,
	}
}

// ThresholdConfigWithEnvOverride returns a config with env var override applied.
func ThresholdConfigWithEnvOverride(cfg ThresholdConfig) ThresholdConfig {
	if envVal := os.Getenv("TASTECODE_COMPACTION_THRESHOLD"); envVal != "" {
		if val, err := strconv.ParseUint(envVal, 10, 32); err == nil && val > 0 {
			cfg.DefaultFallback = uint32(val)
			cfg.SmallThreshold = cfg.DefaultFallback / 2
			cfg.MediumThreshold = cfg.DefaultFallback
			cfg.LargeThreshold = cfg.DefaultFallback * 5 / 3
		}
	}
	return cfg
}

// Equal reports whether two ThresholdConfigs are equal.
func (c *ThresholdConfig) Equal(other *ThresholdConfig) bool {
	if c == nil || other == nil {
		return false
	}
	return c.SmallThreshold == other.SmallThreshold &&
		c.MediumThreshold == other.MediumThreshold &&
		c.LargeThreshold == other.LargeThreshold &&
		c.DefaultFallback == other.DefaultFallback
}

// SessionSize represents the size category of a session.
type SessionSize int

const (
	SessionSizeSmall  SessionSize = 0
	SessionSizeMedium SessionSize = 1
	SessionSizeLarge  SessionSize = 2
)

// SessionSizeFromString converts a string to a SessionSize, defaulting to Medium for unknown values.
func SessionSizeFromString(s string) SessionSize {
	switch s {
	case "small":
		return SessionSizeSmall
	case "large":
		return SessionSizeLarge
	default:
		return SessionSizeMedium
	}
}

// DynamicThreshold represents a dynamically computed compaction threshold with metadata.
type DynamicThreshold struct {
	threshold uint32
	reason    string
}

// Threshold returns the dynamic threshold value in input tokens.
func (d *DynamicThreshold) Threshold() uint32 { return d.threshold }

// Reason returns why this threshold was chosen.
func (d *DynamicThreshold) Reason() string { return d.reason }

// ThresholdConfigWithCodebase holds the configurable thresholds for codebase-aware dynamic calculation.
type ThresholdConfigWithCodebase struct {
	BaseMultiplier float64 `json:"base_multiplier"` // e.g., 3.0 means threshold = 3 × codebase_tokens
	MinThreshold   uint32  `json:"min_threshold"`   // never go below this value
	MaxThreshold   uint32  `json:"max_threshold"`   // never exceed this value
}

// DefaultThresholdConfigWithCodebase returns the default configuration for codebase-aware thresholds.
func DefaultThresholdConfigWithCodebase() ThresholdConfigWithCodebase {
	return ThresholdConfigWithCodebase{
		BaseMultiplier: 3.0,
		MinThreshold:   50_000,
		MaxThreshold:   200_000,
	}
}

// ScanResult holds the outcome of a codebase scan (imported from runtime package).
type ScanResult struct {
	TotalBytes      uint64  `json:"total_bytes"`
	TotalLines      uint64  `json:"total_lines"`
	EstimatedTokens uint32  `json:"estimated_tokens"`
	FileCount       uint32  `json:"file_count"`
	ComplexityScore float64 `json:"complexity_score"`
}

// DynamicThresholdFromCodebase represents a dynamically computed compaction threshold based on codebase metrics.
type DynamicThresholdFromCodebase struct {
	autoCompactionInputTokens uint32
	sessionMaxTokens          uint32
	aggressiveMode            bool
	reason                    string
}

// AutoCompactionInputTokens returns the auto-compaction input token threshold.
func (d *DynamicThresholdFromCodebase) AutoCompactionInputTokens() uint32 {
	return d.autoCompactionInputTokens
}

// SessionMaxTokens returns the estimated session max tokens (1.5× compaction threshold).
func (d *DynamicThresholdFromCodebase) SessionMaxTokens() uint32 { return d.sessionMaxTokens }

// AggressiveMode returns whether to use aggressive mode for large codebases (> 100K tokens).
func (d *DynamicThresholdFromCodebase) AggressiveMode() bool { return d.aggressiveMode }

// Reason returns why this threshold was chosen.
func (d *DynamicThresholdFromCodebase) Reason() string { return d.reason }

// ThresholdEngine manages dynamic compaction thresholds based on session state, codebase metrics, and environment.
type ThresholdEngine struct {
	mu   sync.RWMutex
	cfg  ThresholdConfig
	cb   ThresholdConfigWithCodebase
	size SessionSize
	// currentThresholdFromCodebase stores the most recently computed threshold from a codebase scan.
	currentThresholdFromCodebase *DynamicThresholdFromCodebase
}

// NewThresholdEngine creates a new threshold engine with the given config.
func NewThresholdEngine(cfg ThresholdConfig) *ThresholdEngine {
	return &ThresholdEngine{
		cfg:  cfg,
		size: SessionSizeMedium, // default to medium
		cb:   DefaultThresholdConfigWithCodebase(),
	}
}

// WithCodebaseConfig sets the codebase-aware threshold configuration.
func (e *ThresholdEngine) WithCodebaseConfig(cb ThresholdConfigWithCodebase) *ThresholdEngine {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cb = cb
	return e
}

// GetDynamicThreshold returns the current dynamic threshold if available.
func (e *ThresholdEngine) GetDynamicThreshold() *DynamicThreshold {
	e.mu.RLock()
	defer e.mu.RUnlock()
	switch e.size {
	case SessionSizeSmall:
		return &DynamicThreshold{threshold: e.cfg.SmallThreshold, reason: "small session"}
	case SessionSizeLarge:
		return &DynamicThreshold{threshold: e.cfg.LargeThreshold, reason: "large session"}
	default:
		return &DynamicThreshold{threshold: e.cfg.MediumThreshold, reason: "medium session (default)"}
	}
}

// SetSessionSize sets the session size category.
func (e *ThresholdEngine) SetSessionSize(size SessionSize) {
	e.mu.Lock()
	defer e.mu.Unlock()
	switch size {
	case SessionSizeSmall, SessionSizeMedium, SessionSizeLarge:
		e.size = size
	default:
		// Unknown size — keep current
	}
}

// GetEffectiveThreshold returns the effective threshold: dynamic if set, otherwise falls back to environment variable.
func (e *ThresholdEngine) GetEffectiveThreshold() uint32 {
	dt := e.GetDynamicThreshold()
	if dt != nil {
		return dt.Threshold()
	}

	// Fall back to environment variable
	if envVal := os.Getenv("TASTECODE_COMPACTION_THRESHOLD"); envVal != "" {
		val, err := strconv.ParseUint(envVal, 10, 32)
		if err == nil && val > 0 {
			return uint32(val)
		}
	}

	return e.cfg.DefaultFallback
}

// AdjustForSessionSize adjusts the threshold based on current session message count.
func (e *ThresholdEngine) AdjustForSessionSize(messageCount int) {
	var size SessionSize
	if messageCount < 10 {
		size = SessionSizeSmall
	} else if messageCount < 50 {
		size = SessionSizeMedium
	} else {
		size = SessionSizeLarge
	}
	e.SetSessionSize(size)
}

// GetConfig returns the current config.
func (e *ThresholdEngine) GetConfig() ThresholdConfig {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.cfg
}

// ApplyScanResult computes and stores a dynamic threshold from a codebase scan result,
// matching the Rust implementation's approach of using estimated_tokens and complexity_score.
func (e *ThresholdEngine) ApplyScanResult(scan ScanResult) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if scan.EstimatedTokens == 0 {
		return // nothing to compute from empty scan
	}

	dt := e.calculateFromCodebase(scan, e.cb)
	e.currentThresholdFromCodebase = &dt
}

// calculateFromCodebase computes a dynamic threshold from codebase metrics.
func (e *ThresholdEngine) calculateFromCodebase(scan ScanResult, cfg ThresholdConfigWithCodebase) DynamicThresholdFromCodebase {
	// Step 1: Calculate base from codebase size
	base := uint32(float64(scan.EstimatedTokens) * cfg.BaseMultiplier)

	// Step 2: Determine scale factor by category (matching Rust's scale_factor_for_size)
	scaleFactor := e.scaleFactorForSize(scan.EstimatedTokens)

	// Step 3: Apply complexity adjustment (matching Rust's complexity_adjustment)
	complexityAdj := e.complexityAdjustment(scan.ComplexityScore)

	// Step 4: Calculate final threshold with min/max clamping
	var threshold float64 = float64(base) * scaleFactor * complexityAdj
	if threshold < float64(cfg.MinThreshold) {
		threshold = float64(cfg.MinThreshold)
	} else if threshold > float64(cfg.MaxThreshold) {
		threshold = float64(cfg.MaxThreshold)
	}

	autoCompactionInputTokens := uint32(threshold)
	sessionMaxTokens := uint32(float64(autoCompactionInputTokens) * 1.5)
	aggressiveMode := scan.EstimatedTokens > 100_000

	reason := fmt.Sprintf("codebase-aware: %d estimated tokens, multiplier=%.1f, scale=%.2f, complexity_adj=%.2f",
		scan.EstimatedTokens, cfg.BaseMultiplier, scaleFactor, complexityAdj)

	return DynamicThresholdFromCodebase{
		autoCompactionInputTokens: autoCompactionInputTokens,
		sessionMaxTokens:          sessionMaxTokens,
		aggressiveMode:            aggressiveMode,
		reason:                    reason,
	}
}

// scaleFactorForSize returns a scale factor based on codebase token count,
// matching the Rust implementation's category boundaries exactly.
func (e *ThresholdEngine) scaleFactorForSize(tokens uint32) float64 {
	switch {
	case tokens < 10_000:
		return 2.0 // Micro (<10K)
	case tokens < 50_000:
		return 3.0 // Small (10K–50K)
	case tokens < 200_000:
		return 2.5 // Medium (50K–200K)
	case tokens < 1_000_000:
		return 2.0 // Large (200K–1M)
	default:
		return 1.5 // Enterprise (>=1M)
	}
}

// complexityAdjustment returns an adjustment factor based on the codebase complexity score,
// matching the Rust formula: 1.0 + (score - 1.0) * 0.2, clamped to [0.8, 1.5].
func (e *ThresholdEngine) complexityAdjustment(score float64) float64 {
	adjustment := 1.0 + (score-1.0)*0.2
	if adjustment < 0.8 {
		return 0.8
	}
	if adjustment > 1.5 {
		return 1.5
	}
	return adjustment
}

// GetDynamicThresholdFromCodebase returns the most recently computed codebase-aware dynamic threshold, if available.
func (e *ThresholdEngine) GetDynamicThresholdFromCodebase() *DynamicThresholdFromCodebase {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.currentThresholdFromCodebase
}

// GetEffectiveThresholdWithCodebase returns the effective threshold: codebase-aware if set, otherwise falls back to session-based or environment variable.
func (e *ThresholdEngine) GetEffectiveThresholdWithCodebase() uint32 {
	e.mu.RLock()
	defer e.mu.RUnlock()

	// Priority 1: Codebase-aware threshold (most accurate for the project)
	if e.currentThresholdFromCodebase != nil {
		return e.currentThresholdFromCodebase.autoCompactionInputTokens
	}

	// Priority 2: Session-based dynamic threshold
	switch e.size {
	case SessionSizeSmall:
		return e.cfg.SmallThreshold
	case SessionSizeLarge:
		return e.cfg.LargeThreshold
	default:
		return e.cfg.MediumThreshold
	}
}
