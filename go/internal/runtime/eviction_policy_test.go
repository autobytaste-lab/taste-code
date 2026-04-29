package runtime

import (
	"testing"
	"time"
)

func TestDefaultEvictionPolicyHas30minStaleTTL(t *testing.T) {
	policy := DefaultEvictionPolicy()

	if policy.MaxEntries != nil {
		t.Errorf("MaxEntries = %v, want nil", *policy.MaxEntries)
	}

	if policy.StaleTTLSeconds == nil || *policy.StaleTTLSeconds != 1800 {
		t.Errorf("StaleTTLSeconds = %v, want 1800", policy.StaleTTLSeconds)
	}

	if policy.AutoRemoveTerminal {
		t.Error("AutoRemoveTerminal should be false by default")
	}
}

func TestShouldSweepWhenOverMax(t *testing.T) {
	policy := DefaultEvictionPolicy().WithMaxEntries(100)

	if policy.ShouldSweep(50) {
		t.Error("should not sweep at 50, max is 100")
	}
	if !policy.ShouldSweep(100) {
		t.Error("should sweep at exactly 100 (>= max)")
	}
	if !policy.ShouldSweep(200) {
		t.Error("should sweep at 200, well over max")
	}
}

func TestShouldSweepDisabledWhenNoMax(t *testing.T) {
	policy := DefaultEvictionPolicy()

	if policy.ShouldSweep(999_999) {
		t.Error("should not sweep when no MaxEntries is set")
	}
}

func TestWithStaleTTLSeconds(t *testing.T) {
	policy := DefaultEvictionPolicy().WithStaleTTLSeconds(3600)

	if policy.StaleTTLSeconds == nil || *policy.StaleTTLSeconds != 3600 {
		t.Errorf("StaleTTLSeconds = %v, want 3600", policy.StaleTTLSeconds)
	}
}

func TestAutoRemoveTerminal(t *testing.T) {
	policy := DefaultEvictionPolicy().EnableAutoRemoveTerminal(true)

	if !policy.AutoRemoveTerminal {
		t.Error("AutoRemoveTerminal should be true")
	}
}

func TestStaleDuration(t *testing.T) {
	policy := DefaultEvictionPolicy()
	dur := policy.StaleDuration()
	want := 30 * time.Minute
	if dur != want {
		t.Errorf("StaleDuration = %v, want %v", dur, want)
	}

	policy2 := DefaultEvictionPolicy().WithStaleTTLSeconds(60)
	dur2 := policy2.StaleDuration()
	if dur2 != 1*time.Minute {
		t.Errorf("StaleDuration = %v, want 1m", dur2)
	}

	// Clear stale TTL — should return 0.
	policy3 := DefaultEvictionPolicy().WithMaxEntries(50)
	policy3.StaleTTLSeconds = nil
	dur3 := policy3.StaleDuration()
	if dur3 != 0 {
		t.Errorf("StaleDuration with nil TTL = %v, want 0", dur3)
	}
}

func TestChainedBuilders(t *testing.T) {
	policy := DefaultEvictionPolicy().
		WithMaxEntries(200).
		WithStaleTTLSeconds(900).
		EnableAutoRemoveTerminal(true)

	if policy.MaxEntries == nil || *policy.MaxEntries != 200 {
		t.Errorf("MaxEntries = %v, want 200", policy.MaxEntries)
	}
	if policy.StaleTTLSeconds == nil || *policy.StaleTTLSeconds != 900 {
		t.Errorf("StaleTTLSeconds = %v, want 900", policy.StaleTTLSeconds)
	}
	if !policy.AutoRemoveTerminal {
		t.Error("AutoRemoveTerminal should be true")
	}
	if !policy.ShouldSweep(200) {
		t.Error("should sweep at 200")
	}
	if policy.StaleDuration() != 15*time.Minute {
		t.Errorf("StaleDuration = %v, want 15m", policy.StaleDuration())
	}
}
