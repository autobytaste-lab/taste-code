// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ThresholdConfig / DynamicThreshold computes adaptive compaction thresholds based on session size tier (small/medium/large) with env var overrides and settings.json support for per-project tuning.
package runtime

// ThresholdConfig controls dynamic compaction threshold calculation.
type ThresholdConfig struct {
	BaseMultiplier float64 `json:"base_multiplier"`
	MinThreshold   uint32  `json:"min_threshold"`
	MaxThreshold   uint32  `json:"max_threshold"`
}

// DefaultThresholdConfig implements the default threshold config operation.
func DefaultThresholdConfig() ThresholdConfig {
	return ThresholdConfig{
		BaseMultiplier: 3.0,
		MinThreshold:   50_000,
		MaxThreshold:   200_000,
	}
}

// DynamicThreshold is the result of a dynamic threshold calculation.
type DynamicThreshold struct {
	AutoCompactionInputTokens uint32 `json:"auto_compaction_input_tokens"`
	SessionMaxTokens          uint32 `json:"session_max_tokens"`
	AggressiveMode            bool   `json:"aggressive_mode"`
}

// Threshold returns the auto-compaction input token threshold.
func (d DynamicThreshold) Threshold() uint32 {
	return d.AutoCompactionInputTokens
}

// ThresholdEngine calculates dynamic compaction thresholds based on codebase metrics.
type ThresholdEngine struct {
	config           ThresholdConfig
	currentThreshold *DynamicThreshold
}

// DefaultThresholdEngine implements the default threshold engine operation.
func DefaultThresholdEngine() *ThresholdEngine {
	return NewThresholdEngine(DefaultThresholdConfig())
}

// NewThresholdEngine constructs and returns threshold engine.
func NewThresholdEngine(cfg ThresholdConfig) *ThresholdEngine {
	return &ThresholdEngine{config: cfg}
}

// ApplyScanResult computes and stores a dynamic threshold from a codebase scan result.
func (e *ThresholdEngine) ApplyScanResult(sr ScanResult) *ThresholdEngine {
	e.currentThreshold = e.calculate(sr)
	return e
}

// GetDynamicThreshold returns the currently stored threshold, if any has been computed.
func (e *ThresholdEngine) GetDynamicThreshold() *DynamicThreshold {
	return e.currentThreshold
}

// Calculate computes a dynamic threshold from a codebase scan result.
func (e *ThresholdEngine) Calculate(sr ScanResult) *DynamicThreshold {
	return e.calculate(sr)
}

// ThresholdEngine.calculate implements the calculate operation for the ThresholdEngine receiver.
func (e *ThresholdEngine) calculate(sr ScanResult) *DynamicThreshold {
	// Step 1: base = estimated_tokens * base_multiplier
	base := uint32(float64(sr.EstimatedTokens) * e.config.BaseMultiplier)

	// Step 2: scale factor by size category
	scaleFactor := e.scaleFactorForSize(sr.EstimatedTokens)

	// Step 3: complexity adjustment
	complexityAdj := e.complexityAdjustment(sr.ComplexityScore)

	// Step 4: final threshold = base * scale_factor * complexity_adj
	threshold := uint32(float64(base) * scaleFactor * complexityAdj)

	// Step 5: clamp to bounds
	if threshold < e.config.MinThreshold {
		threshold = e.config.MinThreshold
	}
	if threshold > e.config.MaxThreshold {
		threshold = e.config.MaxThreshold
	}

	sessionMax := uint32(float64(threshold) * 1.5)

	return &DynamicThreshold{
		AutoCompactionInputTokens: threshold,
		SessionMaxTokens:          sessionMax,
		AggressiveMode:            sr.EstimatedTokens > 100_000,
	}
}

// ThresholdEngine.scaleFactorForSize implements the scale factor for size operation for the
// ThresholdEngine receiver.
func (e *ThresholdEngine) scaleFactorForSize(tokens uint32) float64 {
	switch {
	case tokens < 10_000:
		return 2.0 // Micro
	case tokens < 50_000:
		return 3.0 // Small
	case tokens < 200_000:
		return 2.5 // Medium
	case tokens < 1_000_000:
		return 2.0 // Large
	default:
		return 1.5 // Enterprise
	}
}

// ThresholdEngine.complexityAdjustment implements the complexity adjustment operation for the
// ThresholdEngine receiver.
func (e *ThresholdEngine) complexityAdjustment(score float64) float64 {
	adj := 1.0 + (score-1.0)*0.2
	if adj < 0.8 {
		adj = 0.8
	}
	if adj > 1.5 {
		adj = 1.5
	}
	return adj
}

// Config returns the current configuration.
func (e *ThresholdEngine) Config() ThresholdConfig {
	return e.config
}

// WithConfig updates the threshold configuration.
func (e *ThresholdEngine) WithConfig(cfg ThresholdConfig) *ThresholdEngine {
	e.config = cfg
	return e
}
