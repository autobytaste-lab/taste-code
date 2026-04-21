package compact

import (
	"os"
	"sync"
	"testing"
)

func TestDefaultThresholdConfig(t *testing.T) {
	cfg := DefaultThresholdConfig()

	if cfg.SmallThreshold != 60_000 {
		t.Errorf("small threshold = %d, want 60000", cfg.SmallThreshold)
	}
	if cfg.MediumThreshold != 120_000 {
		t.Errorf("medium threshold = %d, want 120000", cfg.MediumThreshold)
	}
	if cfg.LargeThreshold != 200_000 {
		t.Errorf("large threshold = %d, want 200000", cfg.LargeThreshold)
	}
	if cfg.DefaultFallback != 120_000 {
		t.Errorf("default fallback = %d, want 120000", cfg.DefaultFallback)
	}
}

func TestNewThresholdEngine(t *testing.T) {
	cfg := DefaultThresholdConfig()
	engine := NewThresholdEngine(cfg)

	if engine == nil {
		t.Fatal("expected non-nil engine")
	}

	if !cfg.Equal(&ThresholdConfig{
		SmallThreshold:  60_000,
		MediumThreshold: 120_000,
		LargeThreshold:  200_000,
		DefaultFallback: 120_000,
	}) {
		t.Error("engine config should match provided config")
	}
}

func TestSetSessionSize(t *testing.T) {
	engine := NewThresholdEngine(DefaultThresholdConfig())

	engine.SetSessionSize(SessionSizeSmall)
	if engine.GetEffectiveThreshold() != 60_000 {
		t.Errorf("small threshold = %d, want 60000", engine.GetEffectiveThreshold())
	}

	engine.SetSessionSize(SessionSizeMedium)
	if engine.GetEffectiveThreshold() != 120_000 {
		t.Errorf("medium threshold = %d, want 120000", engine.GetEffectiveThreshold())
	}

	engine.SetSessionSize(SessionSizeLarge)
	if engine.GetEffectiveThreshold() != 200_000 {
		t.Errorf("large threshold = %d, want 200000", engine.GetEffectiveThreshold())
	}
}

func TestGetDynamicThreshold(t *testing.T) {
	engine := NewThresholdEngine(DefaultThresholdConfig())
	engine.SetSessionSize(SessionSizeSmall)

	thresh := engine.GetDynamicThreshold()
	if thresh.Threshold() != 60_000 {
		t.Errorf("dynamic threshold = %d, want 60000", thresh.Threshold())
	}

	// Default should be medium (120000)
	engine2 := NewThresholdEngine(DefaultThresholdConfig())
	thresh2 := engine2.GetDynamicThreshold()
	if thresh2.Threshold() != 120_000 {
		t.Errorf("default dynamic threshold = %d, want 120000", thresh2.Threshold())
	}
}

func TestSessionSizeFromString(t *testing.T) {
	tests := []struct {
		input string
		want  SessionSize
	}{
		{"small", SessionSizeSmall},
		{"medium", SessionSizeMedium},
		{"large", SessionSizeLarge},
		{"unknown", SessionSizeMedium}, // fallback to medium
		{"", SessionSizeMedium},        // fallback to medium
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := SessionSizeFromString(tt.input)
			if got != tt.want {
				t.Errorf("SessionSizeFromString(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestConfigEqual(t *testing.T) {
	cfg1 := DefaultThresholdConfig()
	cfg2 := ThresholdConfig{
		SmallThreshold:  60_000,
		MediumThreshold: 120_000,
		LargeThreshold:  200_000,
		DefaultFallback: 120_000,
	}

	if !cfg1.Equal(&cfg2) {
		t.Error("default config should equal manually constructed equivalent")
	}

	cfg3 := ThresholdConfig{
		SmallThreshold:  50_000, // different
		MediumThreshold: 120_000,
		LargeThreshold:  200_000,
		DefaultFallback: 120_000,
	}

	if cfg1.Equal(&cfg3) {
		t.Error("different configs should not be equal")
	}
}

func TestConfigWithEnvOverride(t *testing.T) {
	orig := os.Getenv("TASTECODE_COMPACTION_THRESHOLD")
	os.Setenv("TASTECODE_COMPACTION_THRESHOLD", "150000")
	defer os.Setenv("TASTECODE_COMPACTION_THRESHOLD", orig)

	cfg := ThresholdConfigWithEnvOverride(DefaultThresholdConfig())
	if cfg.DefaultFallback != 150_000 {
		t.Errorf("threshold from env = %d, want 150000", cfg.DefaultFallback)
	}
}

func TestThreadSafety(t *testing.T) {
	engine := NewThresholdEngine(DefaultThresholdConfig())

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(2)
		go func(size SessionSize) {
			defer wg.Done()
			engine.SetSessionSize(size)
		}(SessionSizeSmall)
		go func() {
			defer wg.Done()
			_ = engine.GetDynamicThreshold()
		}()
	}

	wg.Wait()

	// Should not panic and should return a valid threshold
	thresh := engine.GetDynamicThreshold()
	if thresh == nil || thresh.Threshold() == 0 {
		t.Error("threshold should be non-zero after concurrent access")
	}
}

func TestConfigWithEnvOverrideInvalidValue(t *testing.T) {
	orig := os.Getenv("TASTECODE_COMPACTION_THRESHOLD")
	os.Setenv("TASTECODE_COMPACTION_THRESHOLD", "not-a-number")
	defer os.Setenv("TASTECODE_COMPACTION_THRESHOLD", orig)

	cfg := ThresholdConfigWithEnvOverride(DefaultThresholdConfig())
	// Should fall back to default when env value is invalid
	if cfg.DefaultFallback != 120_000 {
		t.Errorf("invalid env should fallback to default, got %d", cfg.DefaultFallback)
	}
}

func TestSetSessionSizeUnknown(t *testing.T) {
	engine := NewThresholdEngine(DefaultThresholdConfig())

	// Unknown size should not change the threshold (stays at medium/default)
	engine.SetSessionSize(SessionSize(99))
	thresh := engine.GetEffectiveThreshold()
	if thresh != 120_000 {
		t.Errorf("unknown session size should keep default, got %d", thresh)
	}
}
