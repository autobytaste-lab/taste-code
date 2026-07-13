// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package policy

import (
	"strings"
	"testing"
)

// TestNewPolicyEngine verifies the behavior covered by new policy engine.
func TestNewPolicyEngine(t *testing.T) {
	e := NewPolicyEngine(ModeEnforce, []string{"rm -rf"}, []string{"/project"}, 100)
	if e == nil {
		t.Fatal("expected non-nil PolicyEngine")
	}
	if e.Mode() != ModeEnforce {
		t.Errorf("mode = %q, want %q", e.Mode(), ModeEnforce)
	}
}

// TestPolicyEngineCheckOffMode verifies the behavior covered by policy engine check off mode.
func TestPolicyEngineCheckOffMode(t *testing.T) {
	e := NewPolicyEngine(ModeOff, nil, nil, 0)
	decision := e.Check(ActionBashCommand, "ls -la")
	if !decision.Allowed {
		t.Error("expected allowed in off mode")
	}
	if decision.Reason != "policy disabled" {
		t.Errorf("reason = %q, want %q", decision.Reason, "policy disabled")
	}
}

// TestPolicyEngineCheckBashCommand verifies the behavior covered by policy engine check bash command.
func TestPolicyEngineCheckBashCommand(t *testing.T) {
	e := NewPolicyEngine(ModeEnforce, []string{"rm -rf"}, nil, 0)

	// Blocked command
	decision := e.CheckBashCommand("rm -rf /tmp/test")
	if decision.Allowed {
		t.Error("expected blocked for rm -rf")
	}
	if !strings.Contains(decision.Reason, "blocked command pattern") {
		t.Errorf("reason should mention blocked: %s", decision.Reason)
	}

	// Allowed command
	decision2 := e.CheckBashCommand("ls -la")
	if !decision2.Allowed {
		t.Error("expected allowed for ls")
	}
}

// TestPolicyEngineCheckFileAccess verifies the behavior covered by policy engine check file access.
func TestPolicyEngineCheckFileAccess(t *testing.T) {
	e := NewPolicyEngine(ModeEnforce, nil, []string{"/project"}, 0)

	// Allowed path
	decision := e.CheckFileAccess(ActionFileRead, "/project/file.txt")
	if !decision.Allowed {
		t.Error("expected allowed for path in allowed list")
	}

	// Disallowed path
	decision2 := e.CheckFileAccess(ActionFileWrite, "/etc/passwd")
	if decision2.Allowed {
		t.Error("expected denied for path not in allowed list")
	}
}

// TestPolicyEngineCheckToolCall verifies the behavior covered by policy engine check tool call.
func TestPolicyEngineCheckToolCall(t *testing.T) {
	e := NewPolicyEngine(ModeEnforce, nil, nil, 3)

	// Under limit
	decision := e.CheckToolCall("bash", 2)
	if !decision.Allowed {
		t.Error("expected allowed under limit")
	}

	// At limit
	decision2 := e.CheckToolCall("bash", 3)
	if decision2.Allowed {
		t.Error("expected denied at limit")
	}
}

// TestPolicyEngineAddRemoveRule verifies the behavior covered by policy engine add remove rule.
func TestPolicyEngineAddRemoveRule(t *testing.T) {
	e := NewPolicyEngine(ModeEnforce, nil, nil, 0)

	rule := Rule{
		Name:        "test-rule",
		Description: "A test rule",
		Pattern:     "*.go",
		Action:      ActionFileWrite,
		Effect:      false, // deny
	}
	e.AddRule(rule)

	if len(e.Rules()) != 1 {
		t.Errorf("expected 1 rule, got %d", len(e.Rules()))
	}

	// Remove the rule
	if !e.RemoveRule("test-rule") {
		t.Error("expected successful removal")
	}
	if len(e.Rules()) != 0 {
		t.Errorf("expected 0 rules after removal, got %d", len(e.Rules()))
	}

	// Try to remove non-existent rule
	if e.RemoveRule("nonexistent") {
		t.Error("should return false for non-existent rule")
	}
}

// TestPolicyEngineSetMode verifies the behavior covered by policy engine set mode.
func TestPolicyEngineSetMode(t *testing.T) {
	e := NewPolicyEngine(ModeEnforce, nil, nil, 0)
	e.SetMode(ModeAudit)
	if e.Mode() != ModeAudit {
		t.Errorf("mode = %q, want %q", e.Mode(), ModeAudit)
	}

	// In audit mode, denied actions are allowed but logged
	decision := e.Check(ActionBashCommand, "test")
	if !decision.Allowed {
		t.Error("audit mode should allow all actions")
	}
	if !strings.Contains(decision.Reason, "audited") {
		t.Errorf("reason should mention audited: %s", decision.Reason)
	}
}

// TestPolicyEngineOnDecision verifies the behavior covered by policy engine on decision.
func TestPolicyEngineOnDecision(t *testing.T) {
	e := NewPolicyEngine(ModeEnforce, nil, nil, 0)
	var received []Decision
	e.OnDecision(func(d Decision) {
		received = append(received, d)
	})

	e.Check(ActionBashCommand, "test")
	if len(received) != 1 {
		t.Errorf("expected 1 decision callback, got %d", len(received))
	}
	if received[0].Action != ActionBashCommand {
		t.Errorf("action = %q, want %q", received[0].Action, ActionBashCommand)
	}
}

// TestDefaultRules verifies the behavior covered by default rules.
func TestDefaultRules(t *testing.T) {
	rules := DefaultRules()
	if len(rules) == 0 {
		t.Error("expected non-empty default rules")
	}

	// Check for expected rule names
	names := make(map[string]bool)
	for _, r := range rules {
		names[r.Name] = true
	}
	if !names["block-destructive-rm"] {
		t.Error("missing block-destructive-rm rule")
	}
	if !names["block-sudo"] {
		t.Error("missing block-sudo rule")
	}
}

// TestPolicyEngineEvaluateRules verifies the behavior covered by policy engine evaluate rules.
func TestPolicyEngineEvaluateRules(t *testing.T) {
	e := NewPolicyEngine(ModeEnforce, nil, nil, 0)

	// Add a deny rule for *.go files
	e.AddRule(Rule{
		Name:        "deny-go-write",
		Description: "Deny writing to .go files",
		Pattern:     "*.go",
		Action:      ActionFileWrite,
		Effect:      false,
	})

	decision := e.Check(ActionFileWrite, "main.go")
	if decision.Allowed {
		t.Error("expected denied for *.go pattern")
	}
	if !strings.Contains(decision.Reason, "deny-go-write") {
		t.Errorf("reason should mention rule name: %s", decision.Reason)
	}

	// Non-matching file should be allowed (no matching deny rules)
	decision2 := e.Check(ActionFileWrite, "readme.md")
	if !decision2.Allowed {
		t.Error("expected allowed for non-matching pattern")
	}
}

// TestLanePolicy verifies the behavior covered by lane policy.
func TestLanePolicy(t *testing.T) {
	lp := NewLanePolicy()

	err := lp.RegisterLane("feature-1", "feat/", "main", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Duplicate lane should fail
	err = lp.RegisterLane("feature-1", "feat/", "main", true)
	if err == nil {
		t.Error("expected error for duplicate lane")
	}

	err = lp.SetCurrentLane("feature-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if lp.GetCurrentLane() != "feature-1" {
		t.Errorf("current lane = %q, want %q", lp.GetCurrentLane(), "feature-1")
	}

	// Validate branch name with prefix
	if !lp.ValidateBranchName("feat/my-feature") {
		t.Error("expected valid branch name with prefix")
	}
	if lp.ValidateBranchName("other/branch") {
		t.Error("expected invalid branch name without prefix")
	}

	// Validate action
	if !lp.ValidateAction("read") {
		t.Error("expected read to be allowed")
	}
	if lp.ValidateAction("delete") {
		t.Error("expected delete to not be in default allowed actions")
	}

	// Get lane config
	cfg, err := lp.GetLaneConfig("feature-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Name != "feature-1" || cfg.AutoCommit != true {
		t.Errorf("unexpected config: %+v", cfg)
	}

	// Non-existent lane
	_, err = lp.GetLaneConfig("nonexistent")
	if err == nil {
		t.Error("expected error for non-existent lane")
	}
}

// TestLanePolicyInvalidSetCurrent verifies the behavior covered by lane policy invalid set current.
func TestLanePolicyInvalidSetCurrent(t *testing.T) {
	lp := NewLanePolicy()
	err := lp.SetCurrentLane("nonexistent")
	if err == nil {
		t.Error("expected error for setting non-existent current lane")
	}
}

// TestMatchesPattern verifies the behavior covered by matches pattern.
func TestMatchesPattern(t *testing.T) {
	tests := []struct {
		pattern string
		value   string
		want    bool
	}{
		{"*", "anything", true},
		{"", "anything", true},
		{"exact", "exact", true},
		{"exact", "other", false},
		{"*.go", "main.go", true},
		{"*.go", "readme.md", false},
		{"src/*", "src/main.go", true},
		{"src/*", "pkg/main.go", false},
	}

	for _, tt := range tests {
		t.Run(tt.pattern+"-"+tt.value, func(t *testing.T) {
			got := matchesPattern(tt.pattern, tt.value)
			if got != tt.want {
				t.Errorf("matchesPattern(%q, %q) = %v, want %v", tt.pattern, tt.value, got, tt.want)
			}
		})
	}
}

// TestSimpleGlobMatch verifies the behavior covered by simple glob match.
func TestSimpleGlobMatch(t *testing.T) {
	tests := []struct {
		pattern string
		value   string
		want    bool
	}{
		{"*", "anything", true},
		{"a*b", "axb", true},
		{"a*b", "ab", true}, // * matches zero or more characters
		{"*.txt", "file.txt", true},
		{"src/*test*", "src/test_file.go", true},
	}

	for _, tt := range tests {
		t.Run(tt.pattern+"-"+tt.value, func(t *testing.T) {
			got := simpleGlobMatch(tt.pattern, tt.value)
			if got != tt.want {
				t.Errorf("simpleGlobMatch(%q, %q) = %v, want %v", tt.pattern, tt.value, got, tt.want)
			}
		})
	}
}

// TestOptionalString verifies the behavior covered by optional string.
func TestOptionalString(t *testing.T) {
	nilStr := optionalString("")
	if nilStr != nil {
		t.Error("empty string should return nil pointer")
	}

	s := "test"
	ptr := optionalString(s)
	if ptr == nil || *ptr != s {
		t.Errorf("non-empty string should return valid pointer, got %v", ptr)
	}
}

// optionalString implements the optional string operation.
func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// matchesPattern checks if value matches pattern using simple glob matching.
func matchesPattern(pattern, value string) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	return simpleGlobMatch(pattern, value)
}

// simpleGlobMatch implements basic glob matching with * and ? wildcards.
func simpleGlobMatch(pattern, value string) bool {
	pLen := len(pattern)
	vLen := len(value)

	// Build DP table
	dp := make([][]bool, pLen+1)
	for i := range dp {
		dp[i] = make([]bool, vLen+1)
	}
	dp[0][0] = true

	for i := 1; i <= pLen; i++ {
		if pattern[i-1] == '*' {
			dp[i][0] = dp[i-1][0]
		}
	}

	for i := 1; i <= pLen; i++ {
		for j := 1; j <= vLen; j++ {
			if pattern[i-1] == '?' || pattern[i-1] == value[j-1] {
				dp[i][j] = dp[i-1][j-1]
			} else if pattern[i-1] == '*' {
				dp[i][j] = dp[i-1][j] || dp[i][j-1]
			}
		}
	}

	return dp[pLen][vLen]
}
