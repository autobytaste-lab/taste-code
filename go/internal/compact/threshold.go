package compact

import (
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
	SessionSizeSmall   SessionSize = 0
	SessionSizeMedium  SessionSize = 1
	SessionSizeLarge   SessionSize = 2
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

// ThresholdEngine manages dynamic compaction thresholds based on session state and environment.
type ThresholdEngine struct {
	mu   sync.RWMutex
	cfg  ThresholdConfig
	size SessionSize
}

// NewThresholdEngine creates a new threshold engine with the given config.
func NewThresholdEngine(cfg ThresholdConfig) *ThresholdEngine {
	return &ThresholdEngine{
		cfg:  cfg,
		size: SessionSizeMedium, // default to medium
	}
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
