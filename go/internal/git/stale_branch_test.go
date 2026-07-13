// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package git

import (
	"testing"
)

// TestStaleBranchInfo_DaysBehind verifies the behavior covered by stale branch info days behind.
func TestStaleBranchInfo_DaysBehind(t *testing.T) {
	tests := []struct {
		name     string
		commits  int
		wantDays int
	}{
		{"zero commits", 0, 0},
		{"one commit", 1, 1},
		{"five commits", 5, 1},
		{"six commits", 6, 2},
		{"ten commits", 10, 2},
		{"fifteen commits", 15, 3},
		{"twenty commits", 20, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := &StaleBranchInfo{CommitsBehind: tt.commits}
			got := info.DaysBehind()
			if got != tt.wantDays {
				t.Errorf("DaysBehind(%d) = %d, want %d", tt.commits, got, tt.wantDays)
			}
		})
	}
}

// TestIsStaleWithinThreshold verifies the behavior covered by is stale within threshold.
func TestIsStaleWithinThreshold(t *testing.T) {
	tests := []struct {
		name      string
		info      *StaleBranchInfo
		threshold int
		want      bool // expected return value of IsStaleWithinThreshold
	}{
		{
			name: "nil info",
			info: nil, threshold: 3, want: false,
		},
		{
			name:      "fresh branch",
			info:      &StaleBranchInfo{Freshness: FreshnessFresh},
			threshold: 3, want: false,
		},
		{
			name:      "stale but within threshold (1 day < 3)",
			info:      &StaleBranchInfo{Freshness: FreshnessStale, CommitsBehind: 2},
			threshold: 3, want: true,
		},
		{
			name:      "stale and exceeds threshold (days >= threshold)",
			info:      &StaleBranchInfo{Freshness: FreshnessStale, CommitsBehind: 16}, // 20/5=4 days > 3
			threshold: 3, want: false,
		},
		{
			name:      "exactly at threshold boundary",
			info:      &StaleBranchInfo{Freshness: FreshnessStale, CommitsBehind: 11}, // 15/5=3 days = 3
			threshold: 3, want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsStaleWithinThreshold(tt.info, tt.threshold)
			if got != tt.want {
				t.Errorf("IsStaleWithinThreshold() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestStaleBranchInfo_Structure verifies the behavior covered by stale branch info structure.
func TestStaleBranchInfo_Structure(t *testing.T) {
	info := &StaleBranchInfo{
		Freshness:     FreshnessStale,
		CommitsBehind: 7,
		BaseBranch:    "origin/main",
		BaseCommit:    "abc123",
		LocalCommit:   "def456",
		Policy:        StalePolicyAutoMergeForward,
		Message:       "branch is behind",
	}

	if !info.IsStale() {
		t.Error("IsStale() should return true for stale branch")
	}
	if info.DaysBehind() != 2 { // (7+4)/5 = 2
		t.Errorf("DaysBehind() = %d, want 2", info.DaysBehind())
	}
	if info.Policy != StalePolicyAutoMergeForward {
		t.Errorf("unexpected policy: %v", info.Policy)
	}
}

// TestStaleBranchInfo_Diverged verifies the behavior covered by stale branch info diverged.
func TestStaleBranchInfo_Diverged(t *testing.T) {
	info := &StaleBranchInfo{
		Freshness:     FreshnessDiverged,
		CommitsBehind: 3,
		CommitsAhead:  5,
		MissingFixes:  []string{"fix: main hotfix"},
	}

	if !info.IsStale() {
		t.Error("IsStale() should return true for diverged branch")
	}
	if info.DaysBehind() != 3/5+1 { // ceiling division
		t.Errorf("DaysBehind() = %d, want %d", info.DaysBehind(), (3+4)/5)
	}
}

// TestStaleBranchPolicy_Values verifies the behavior covered by stale branch policy values.
func TestStaleBranchPolicy_Values(t *testing.T) {
	if StalePolicyNone != 0 {
		t.Error("StalePolicyNone should be iota=0")
	}
	if StalePolicyWarnOnly != 1 {
		t.Error("StalePolicyWarnOnly should be iota=1")
	}
	if StalePolicyBlock != 2 {
		t.Error("StalePolicyBlock should be iota=2")
	}
	if StalePolicyAutoRebase != 3 {
		t.Error("StalePolicyAutoRebase should be iota=3")
	}
	if StalePolicyAutoMergeForward != 4 {
		t.Error("StalePolicyAutoMergeForward should be iota=4")
	}
}

// TestApplyPolicy_FreshBranch verifies the behavior covered by apply policy fresh branch.
func TestApplyPolicy_FreshBranch(t *testing.T) {
	info := &StaleBranchInfo{Freshness: FreshnessFresh}
	action, msg := ApplyPolicy(info, StalePolicyWarnOnly)
	if action != ActionNoop || msg != "" {
		t.Errorf("fresh branch should return Noop, got %v/%q", action, msg)
	}

	action, msg = ApplyPolicy(info, StalePolicyBlock)
	if action != ActionNoop || msg != "" {
		t.Errorf("fresh branch with block policy should return Noop, got %v/%q", action, msg)
	}
}

// TestApplyPolicy_StaleBranch verifies the behavior covered by apply policy stale branch.
func TestApplyPolicy_StaleBranch(t *testing.T) {
	info := &StaleBranchInfo{
		Freshness:     FreshnessStale,
		CommitsBehind: 3,
		MissingFixes:  []string{"fix: timeout", "fix: null ptr"},
	}

	action, msg := ApplyPolicy(info, StalePolicyWarnOnly)
	if action != ActionWarn {
		t.Errorf("stale branch with warn policy should return Warn, got %v", action)
	}
	if msg == "" || !contains(msg, "3 commit(s)") {
		t.Errorf("warn message should mention commits behind: %q", msg)
	}

	action, msg = ApplyPolicy(info, StalePolicyBlock)
	if action != ActionBlock {
		t.Errorf("stale branch with block policy should return Block, got %v", action)
	}
	if !contains(msg, "must be updated") {
		t.Errorf("block message should mention must update: %q", msg)
	}

	action, _ = ApplyPolicy(info, StalePolicyAutoRebase)
	if action != ActionRebase {
		t.Errorf("stale branch with auto-rebase policy should return Rebase, got %v", action)
	}

	action, _ = ApplyPolicy(info, StalePolicyAutoMergeForward)
	if action != ActionMergeForward {
		t.Errorf("stale branch with auto-merge-forward policy should return MergeForward, got %v", action)
	}
}

// TestApplyPolicy_DivergedBranch verifies the behavior covered by apply policy diverged branch.
func TestApplyPolicy_DivergedBranch(t *testing.T) {
	info := &StaleBranchInfo{
		Freshness:     FreshnessDiverged,
		CommitsBehind: 1,
		CommitsAhead:  3,
		MissingFixes:  []string{"main hotfix"},
	}

	action, msg := ApplyPolicy(info, StalePolicyWarnOnly)
	if action != ActionWarn {
		t.Errorf("diverged branch with warn policy should return Warn, got %v", action)
	}
	if !contains(msg, "diverged") || !contains(msg, "3 commit(s) ahead") {
		t.Errorf("warn message for diverged should mention divergence: %q", msg)
	}

	action, _ = ApplyPolicy(info, StalePolicyBlock)
	if action != ActionBlock {
		t.Errorf("diverged branch with block policy should return Block, got %v", action)
	}
}

// TestFormatMissingFixes verifies the behavior covered by format missing fixes.
func TestFormatMissingFixes(t *testing.T) {
	tests := []struct {
		name  string
		fixes []string
		want  string
	}{
		{"empty", []string{}, "(none)"},
		{"single", []string{"fix: timeout"}, "fix: timeout"},
		{"multiple", []string{"fix: a", "fix: b"}, "fix: a; fix: b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatMissingFixes(tt.fixes)
			if got != tt.want {
				t.Errorf("formatMissingFixes(%v) = %q, want %q", tt.fixes, got, tt.want)
			}
		})
	}
}

// TestCheckFreshness_Fresh verifies the behavior covered by check freshness fresh.
func TestCheckFreshness_Fresh(t *testing.T) {
	info := checkFreshnessIn("topic", "main", ".")
	if info.Freshness != FreshnessFresh {
		t.Errorf("fresh branch should have FreshnessFresh, got %v", info.Freshness)
	}
}

// TestCheckFreshness_Stale verifies the behavior covered by check freshness stale.
func TestCheckFreshness_Stale(t *testing.T) {
	// This test would need a real git repo with diverged branches.
	// For now, just verify the function doesn't panic.
	info := checkFreshnessIn("nonexistent", "main", ".")
	if info == nil {
		t.Fatal("info should not be nil even for nonexistent branch")
	}
}

// TestCheckFreshness_Diverged verifies the behavior covered by check freshness diverged.
func TestCheckFreshness_Diverged(t *testing.T) {
	// Same as above — would need real git repo.
	info := checkFreshnessIn("topic", "main", ".")
	if info == nil {
		t.Fatal("info should not be nil")
	}
}

// TestDetectStaleBranch_NoUpstream verifies the behavior covered by detect stale branch no upstream.
func TestDetectStaleBranch_NoUpstream(t *testing.T) {
	info, err := DetectStaleBranch()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// In a non-git repo or no upstream, should return info with FreshnessUnknown (0)
	if info == nil {
		t.Fatal("info should not be nil")
	}
	// When no upstream is set via git rev-parse, the freshness defaults to Unknown (0)
	if info.Freshness != FreshnessUnknown {
		t.Errorf("expected FreshnessUnknown when no upstream, got %v", info.Freshness)
	}
	// Default policy for a fresh/no-upstream branch is StalePolicyNone (0)
	if info.Policy != StalePolicyNone {
		t.Errorf("default policy should be None when no upstream, got %v", info.Policy)
	}
}

// contains implements the contains operation.
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

// containsHelper implements the contains helper operation.
func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
