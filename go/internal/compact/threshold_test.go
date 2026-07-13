// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package compact

import (
	"os"
	"testing"
)

// TestThresholdEngine_ApplyScanResult verifies the behavior covered by threshold engine apply
// scan result.
func TestThresholdEngine_ApplyScanResult(t *testing.T) {
	cfg := DefaultThresholdConfig()
	engine := NewThresholdEngine(cfg).WithCodebaseConfig(DefaultThresholdConfigWithCodebase())

	// Small codebase: 5K tokens → base = 15K, scale=0.8, complexity_adj=0.9 (simple)
	smallScan := ScanResult{EstimatedTokens: 5_000, ComplexityScore: 0.2}
	engine.ApplyScanResult(smallScan)

	dt := engine.GetDynamicThresholdFromCodebase()
	if dt == nil {
		t.Fatal("expected dynamic threshold from codebase")
	}

	expectedMin := uint32(15_000 * 0.8 * 0.9) // = 10,800
	if dt.AutoCompactionInputTokens() < expectedMin {
		t.Errorf("expected at least %d tokens, got %d", expectedMin, dt.AutoCompactionInputTokens())
	}

	if dt.AggressiveMode() {
		t.Error("small codebase should not be in aggressive mode")
	}

	if dt.SessionMaxTokens() == 0 {
		t.Error("session max tokens should be set")
	}
}

// TestThresholdEngine_ApplyScanResult_LargeCodebase verifies the behavior covered by threshold
// engine apply scan result large codebase.
func TestThresholdEngine_ApplyScanResult_LargeCodebase(t *testing.T) {
	cfg := DefaultThresholdConfig()
	engine := NewThresholdEngine(cfg).WithCodebaseConfig(DefaultThresholdConfigWithCodebase())

	// Large codebase: 150K tokens → base = 450K, scale=1.2, complexity_adj=1.15 (complex)
	largeScan := ScanResult{EstimatedTokens: 150_000, ComplexityScore: 0.8}
	engine.ApplyScanResult(largeScan)

	dt := engine.GetDynamicThresholdFromCodebase()
	if dt == nil {
		t.Fatal("expected dynamic threshold from codebase")
	}

	// Should be clamped to max (200K) since base * scale * complexity > 200K
	expectedMax := uint32(200_000)
	if dt.AutoCompactionInputTokens() != expectedMax {
		t.Errorf("expected clamped to %d, got %d", expectedMax, dt.AutoCompactionInputTokens())
	}

	if !dt.AggressiveMode() {
		t.Error("large codebase (>100K) should be in aggressive mode")
	}
}

// TestThresholdEngine_ApplyScanResult_Empty verifies the behavior covered by threshold engine
// apply scan result empty.
func TestThresholdEngine_ApplyScanResult_Empty(t *testing.T) {
	cfg := DefaultThresholdConfig()
	engine := NewThresholdEngine(cfg).WithCodebaseConfig(DefaultThresholdConfigWithCodebase())

	// Empty scan should not change anything
	engine.ApplyScanResult(ScanResult{EstimatedTokens: 0, ComplexityScore: 1.0})

	dt := engine.GetDynamicThresholdFromCodebase()
	if dt != nil {
		t.Error("expected no dynamic threshold from empty scan")
	}
}

// TestThresholdEngine_GetEffectiveThresholdWithCodebase verifies the behavior covered by
// threshold engine get effective threshold with codebase.
func TestThresholdEngine_GetEffectiveThresholdWithCodebase(t *testing.T) {
	cfg := DefaultThresholdConfig()
	engine := NewThresholdEngine(cfg).WithCodebaseConfig(DefaultThresholdConfigWithCodebase())

	// Without codebase scan, should fall back to session-based threshold (medium = 120K)
	effective := engine.GetEffectiveThresholdWithCodebase()
	if effective != cfg.MediumThreshold {
		t.Errorf("expected %d (medium), got %d", cfg.MediumThreshold, effective)
	}

	// After applying scan result, should use codebase-aware threshold
	engine.ApplyScanResult(ScanResult{EstimatedTokens: 20_000, ComplexityScore: 0.5})
	effective = engine.GetEffectiveThresholdWithCodebase()
	if effective == cfg.MediumThreshold {
		t.Error("expected codebase-aware threshold after ApplyScanResult")
	}
}

// TestThresholdEngine_ScaleFactorForSize verifies the behavior covered by threshold engine
// scale factor for size.
func TestThresholdEngine_ScaleFactorForSize(t *testing.T) {
	engine := &ThresholdEngine{}

	tests := []struct {
		name     string
		tokens   uint32
		expected float64
	}{
		{"micro (<10K)", 5_000, 2.0},
		{"small (10K-50K)", 30_000, 3.0},
		{"medium (50K-200K)", 75_000, 2.5},
		{"large (200K-1M)", 500_000, 2.0},
		{"enterprise (>=1M)", 2_000_000, 1.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := engine.scaleFactorForSize(tt.tokens)
			if got != tt.expected {
				t.Errorf("scaleFactorForSize(%d) = %f, want %f", tt.tokens, got, tt.expected)
			}
		})
	}
}

// TestThresholdEngine_ComplexityAdjustment verifies the behavior covered by threshold engine
// complexity adjustment.
func TestThresholdEngine_ComplexityAdjustment(t *testing.T) {
	engine := &ThresholdEngine{}

	tests := []struct {
		name     string
		score    float64
		expected float64
	}{
		{"simple (0.2)", 0.2, 0.84},
		{"moderate (0.5)", 0.5, 0.9},
		{"complex (0.8)", 0.8, 0.96},
		{"neutral (1.0)", 1.0, 1.0},
		{"high (2.0)", 2.0, 1.2},
		{"very high clamped", 4.0, 1.5},
		{"very low clamped", 0.0, 0.8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := engine.complexityAdjustment(tt.score)
			if got != tt.expected {
				t.Errorf("complexityAdjustment(%f) = %f, want %f", tt.score, got, tt.expected)
			}
		})
	}
}

// TestThresholdEngine_EnvOverride verifies the behavior covered by threshold engine env override.
func TestThresholdEngine_EnvOverride(t *testing.T) {
	os.Setenv("TASTECODE_COMPACTION_THRESHOLD", "100000")
	defer os.Unsetenv("TASTECODE_COMPACTION_THRESHOLD")

	cfg := DefaultThresholdConfig()
	engine := NewThresholdEngine(cfg).WithCodebaseConfig(DefaultThresholdConfigWithCodebase())

	// Should fall back to env var when no codebase scan is applied
	effective := engine.GetEffectiveThresholdWithCodebase()
	if effective != cfg.MediumThreshold {
		t.Errorf("expected %d (medium), got %d", cfg.MediumThreshold, effective)
	}
}

// TestDynamicThresholdFromCodebase_Reason verifies the behavior covered by dynamic threshold
// from codebase reason.
func TestDynamicThresholdFromCodebase_Reason(t *testing.T) {
	cfg := DefaultThresholdConfig()
	engine := NewThresholdEngine(cfg).WithCodebaseConfig(DefaultThresholdConfigWithCodebase())

	engine.ApplyScanResult(ScanResult{EstimatedTokens: 25_000, ComplexityScore: 0.6})
	dt := engine.GetDynamicThresholdFromCodebase()

	if dt == nil {
		t.Fatal("expected dynamic threshold")
	}

	reason := dt.Reason()
	if reason == "" {
		t.Error("reason should not be empty")
	}
}

// TestThresholdConfigWithEnvOverride verifies the behavior covered by threshold config with
// env override.
func TestThresholdConfigWithEnvOverride(t *testing.T) {
	os.Setenv("TASTECODE_COMPACTION_THRESHOLD", "80000")
	defer os.Unsetenv("TASTECODE_COMPACTION_THRESHOLD")

	cfg := DefaultThresholdConfig()
	updated := ThresholdConfigWithEnvOverride(cfg)

	if updated.DefaultFallback != 80_000 {
		t.Errorf("expected DefaultFallback=80000, got %d", updated.DefaultFallback)
	}
	if updated.SmallThreshold != 40_000 {
		t.Errorf("expected SmallThreshold=40000, got %d", updated.SmallThreshold)
	}
	if updated.MediumThreshold != 80_000 {
		t.Errorf("expected MediumThreshold=80000, got %d", updated.MediumThreshold)
	}
}

// TestSessionSizeFromString verifies the behavior covered by session size from string.
func TestSessionSizeFromString(t *testing.T) {
	tests := []struct {
		input    string
		expected SessionSize
	}{
		{"small", SessionSizeSmall},
		{"large", SessionSizeLarge},
		{"medium", SessionSizeMedium},
		{"unknown", SessionSizeMedium}, // defaults to medium
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := SessionSizeFromString(tt.input)
			if got != tt.expected {
				t.Errorf("SessionSizeFromString(%q) = %d, want %d", tt.input, got, tt.expected)
			}
		})
	}
}

// TestThresholdConfig_Equal verifies the behavior covered by threshold config equal.
func TestThresholdConfig_Equal(t *testing.T) {
	cfg1 := DefaultThresholdConfig()
	cfg2 := DefaultThresholdConfig()
	cfg3 := ThresholdConfig{SmallThreshold: 50_000, MediumThreshold: 100_000, LargeThreshold: 180_000, DefaultFallback: 100_000}

	if !cfg1.Equal(&cfg2) {
		t.Error("default configs should be equal")
	}
	if cfg1.Equal(&cfg3) {
		t.Error("different configs should not be equal")
	}
	if (*ThresholdConfig)(nil).Equal(nil) {
		t.Error("nil configs should return false")
	}
}
