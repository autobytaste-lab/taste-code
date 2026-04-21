package git

import (
	"testing"
)

func TestHasCollisions_NoCollisions(t *testing.T) {
	intents := []BranchLockIntent{
		{LaneID: "lane-a", Prefix: "claude/lane-a", BranchName: "claude/lane-a/feature-1"},
		{LaneID: "lane-b", Prefix: "claude/lane-b", BranchName: "claude/lane-b/feature-2"},
	}
	if HasCollisions(intents) {
		t.Error("expected no collisions for different prefixes")
	}
}

func TestHasCollisions_SamePrefix(t *testing.T) {
	intents := []BranchLockIntent{
		{LaneID: "lane-a", Prefix: "claude/lane-a", BranchName: "claude/lane-a/feature-1"},
		{LaneID: "lane-b", Prefix: "claude/lane-a", BranchName: "claude/lane-a/feature-2"},
	}
	if !HasCollisions(intents) {
		t.Error("expected collision for same prefix")
	}
}

func TestHasCollisions_SameLane(t *testing.T) {
	intents := []BranchLockIntent{
		{LaneID: "lane-a", Prefix: "claude/lane-a", BranchName: "claude/lane-a/feature-1"},
		{LaneID: "lane-a", Prefix: "claude/lane-a", BranchName: "claude/lane-a/feature-2"},
	}
	if HasCollisions(intents) {
		t.Error("same lane should not collide with itself")
	}
}

func TestHasCollisions_Empty(t *testing.T) {
	if HasCollisions(nil) {
		t.Error("empty intents should have no collisions")
	}
	if HasCollisions([]BranchLockIntent{}) {
		t.Error("empty slice should have no collisions")
	}
}

func TestDetectBranchLockCollisions_Multiple(t *testing.T) {
	intents := []BranchLockIntent{
		{LaneID: "a", Prefix: "claude/x", BranchName: "claude/x/1"},
		{LaneID: "b", Prefix: "claude/x", BranchName: "claude/x/2"},
		{LaneID: "c", Prefix: "claude/y", BranchName: "claude/y/3"},
	}
	collisions, err := DetectBranchLockCollisions(intents)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(collisions) != 1 {
		t.Errorf("expected 1 collision, got %d", len(collisions))
	}
	c := collisions[0]
	if c.LaneA != "a" || c.LaneB != "b" || c.Prefix != "claude/x" {
		t.Errorf("unexpected collision: %+v", c)
	}
}

func TestBranchLockCollision_String(t *testing.T) {
	c := BranchLockCollision{
		LaneA:   "lane-a",
		LaneB:   "lane-b",
		Prefix:  "claude/x",
		BranchA: "claude/x/1",
		BranchB: "claude/x/2",
	}
	s := c.String()
	if s == "" {
		t.Error("String should not be empty")
	}
	for _, substr := range []string{"lane-a", "lane-b", "claude/x"} {
		if !containsStr(s, substr) {
			t.Errorf("collision string should contain %q", substr)
		}
	}
}

func TestExtractLanePrefix(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"claude/lane-a/feature", "claude/lane-a"},
		{"claude/lane-b/main", "claude/lane-b"},
		{"main", "main"},
		{"feat/my-feature", "feat/my-feature"},
		{"claude/x", "claude/x"},
	}

	for _, tt := range tests {
		result := ExtractLanePrefix(tt.input)
		if result != tt.expected {
			t.Errorf("ExtractLanePrefix(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestExtractLanePrefix_EdgeCases(t *testing.T) {
	if ExtractLanePrefix("") != "" {
		t.Error("empty input should return empty")
	}
	if ExtractLanePrefix("claude") != "claude" {
		t.Errorf("single part 'claude' should return itself, got %q", ExtractLanePrefix("claude"))
	}
	if ExtractLanePrefix("claude/") != "claude/" {
		t.Error("trailing slash should not produce a valid prefix")
	}
}

func TestDetectBranchLockCollisions_SingleIntent(t *testing.T) {
	intents := []BranchLockIntent{
		{LaneID: "lane-a", Prefix: "claude/lane-a", BranchName: "claude/lane-a/feature"},
	}
	collisions, err := DetectBranchLockCollisions(intents)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(collisions) != 0 {
		t.Errorf("single intent should have no collisions, got %d", len(collisions))
	}
}

func TestBranchLockIntent_Structure(t *testing.T) {
	intent := BranchLockIntent{
		LaneID:     "test-lane",
		Prefix:     "claude/test-lane",
		BranchName: "claude/test-lane/my-feature",
	}
	if intent.LaneID != "test-lane" || intent.Prefix != "claude/test-lane" {
		t.Error("struct fields should be set correctly")
	}
}

func containsStr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
