package git

import (
	"testing"
)

func TestCalculateDaysBehind(t *testing.T) {
	tests := []struct {
		commits int
		want    int
	}{
		{0, 0},
		{1, 1},
		{5, 1},
		{6, 2},
		{10, 2},
		{15, 3},
		{20, 4},
	}

	for _, tt := range tests {
		got := calculateDaysBehind(tt.commits)
		if got != tt.want {
			t.Errorf("calculateDaysBehind(%d) = %d, want %d", tt.commits, got, tt.want)
		}
	}
}

func TestIsStaleWithinThreshold(t *testing.T) {
	tests := []struct {
		name          string
		info          *StaleInfo
		threshold     int
		expectedFalse bool // if true, expect false; if false, expect true
	}{
		{
			name: "nil info",
			info: nil, threshold: 3, expectedFalse: true,
		},
		{
			name: "not stale",
			info: &StaleInfo{IsStale: false, DaysBehind: 0},
			threshold: 3, expectedFalse: true,
		},
		{
			name: "stale but within threshold",
			info: &StaleInfo{IsStale: true, DaysBehind: 2},
			threshold: 3, expectedFalse: false,
		},
		{
			name: "stale and exceeds threshold",
			info: &StaleInfo{IsStale: true, DaysBehind: 5},
			threshold: 3, expectedFalse: true,
		},
		{
			name: "exactly at threshold",
			info: &StaleInfo{IsStale: true, DaysBehind: 3},
			threshold: 3, expectedFalse: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsStaleWithinThreshold(tt.info, tt.threshold)
			if got != !tt.expectedFalse {
				t.Errorf("IsStaleWithinThreshold() = %v, want %v", got, !tt.expectedFalse)
			}
		})
	}
}

func TestStaleInfo_Structure(t *testing.T) {
	info := &StaleInfo{
		IsStale:    true,
		DaysBehind: 7,
		BaseBranch: "origin/main",
		BaseCommit: "abc123",
		LocalCommit: "def456",
		Policy:     StalePolicyMergeForward,
		Message:    "branch is behind",
	}

	if !info.IsStale || info.DaysBehind != 7 {
		t.Error("stale info fields not set correctly")
	}
	if info.Policy != StalePolicyMergeForward {
		t.Errorf("unexpected policy: %v", info.Policy)
	}
}

func TestStaleBranchPolicy_Values(t *testing.T) {
	if StalePolicyNone != 0 {
		t.Error("StalePolicyNone should be iota=0")
	}
	if StalePolicyMergeForward != 1 {
		t.Error("StalePolicyMergeForward should be iota=1")
	}
	if StalePolicyBlock != 2 {
		t.Error("StalePolicyBlock should be iota=2")
	}
}

func TestDetectStaleBranch_NoUpstream(t *testing.T) {
	info, err := DetectStaleBranch()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// In a non-git repo or no upstream, should return info with IsStale=false
	if info == nil {
		t.Fatal("info should not be nil")
	}
	if info.Policy != StalePolicyMergeForward {
		t.Errorf("default policy should be MergeForward, got %v", info.Policy)
	}
}
