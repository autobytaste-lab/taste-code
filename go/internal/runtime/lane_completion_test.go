// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"testing"
)

// TestLaneBlockerString verifies the behavior covered by lane blocker string.
func TestLaneBlockerString(t *testing.T) {
	tests := []struct {
		blocker  LaneBlocker
		expected string
	}{
		{LaneBlockerNone, "none"},
		{LaneBlockerTrustGate, "trust_gate"},
		{LaneBlockerPolicyDeny, "policy_deny"},
		{LaneBlockerCompileError, "compile_error"},
		{LaneBlockerTestFailure, "test_failure"},
		{LaneBlockerMcpStartup, "mcp_startup"},
		{LaneBlockerPluginStartup, "plugin_startup"},
		{LaneBlockerBranchDivergence, "branch_divergence"},
		{LaneBlockerWorkspaceMismatch, "workspace_mismatch"},
		{LaneBlocker(99), "lane_blocker(99)"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if got := tt.blocker.String(); got != tt.expected {
				t.Errorf("LaneBlocker.String() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestReviewStatusString verifies the behavior covered by review status string.
func TestReviewStatusString(t *testing.T) {
	tests := []struct {
		status   ReviewStatus
		expected string
	}{
		{ReviewStatusPending, "pending"},
		{ReviewStatusApproved, "approved"},
		{ReviewStatusRejected, "rejected"},
		{ReviewStatusInProgress, "in_progress"},
		{ReviewStatus(99), "review_status(99)"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if got := tt.status.String(); got != tt.expected {
				t.Errorf("ReviewStatus.String() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestDiffScopeString verifies the behavior covered by diff scope string.
func TestDiffScopeString(t *testing.T) {
	tests := []struct {
		scope    DiffScope
		expected string
	}{
		{DiffScopeUnscoped, "unscoped"},
		{DiffScopeScoped, "scoped"},
		{DiffScopeMinimal, "minimal"},
		{DiffScope(99), "diff_scope(99)"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if got := tt.scope.String(); got != tt.expected {
				t.Errorf("DiffScope.String() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestPolicyActionString verifies the behavior covered by policy action string.
func TestPolicyActionString(t *testing.T) {
	tests := []struct {
		action   PolicyAction
		expected string
	}{
		{PolicyActionNone, "none"},
		{PolicyActionCloseoutLane, "closeout_lane"},
		{PolicyActionCleanupSession, "cleanup_session"},
		{PolicyActionNotifyOwner, "notify_owner"},
		{PolicyActionEscalate, "escalate"},
		{PolicyActionAutoMerge, "auto_merge"},
		{PolicyAction(99), "policy_action(99)"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if got := tt.action.String(); got != tt.expected {
				t.Errorf("PolicyAction.String() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestDetectLaneCompletion_AllConditionsMet verifies the behavior covered by detect lane
// completion all conditions met.
func TestDetectLaneCompletion_AllConditionsMet(t *testing.T) {
	output := &AgentOutput{
		AgentID:      "test-lane-1",
		Status:       "Finished",
		DerivedState: "working",
	}

	result := DetectLaneCompletion(output, true, true)
	if result == nil {
		t.Fatal("DetectLaneCompletion returned nil when all conditions met")
	}
	if !result.Completed {
		t.Error("Expected completed lane context")
	}
	if result.GreenLevel != 3 {
		t.Errorf("Expected green_level=3, got %d", result.GreenLevel)
	}
	if result.Blocker != LaneBlockerNone {
		t.Errorf("Expected blocker=None, got %v", result.Blocker)
	}
	if result.ReviewStatus != ReviewStatusApproved {
		t.Errorf("Expected review_status=approved, got %v", result.ReviewStatus)
	}
}

// TestDetectLaneCompletion_CaseInsensitiveStatus verifies the behavior covered by detect lane
// completion case insensitive status.
func TestDetectLaneCompletion_CaseInsensitiveStatus(t *testing.T) {
	tests := []struct {
		status string
	}{
		{"completed"},
		{"Completed"},
		{"COMPLETED"},
		{"finished"},
		{"Finished"},
		{"FINISHED"},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			output := &AgentOutput{
				AgentID:      "test-lane-1",
				Status:       tt.status,
				DerivedState: "working",
			}

			result := DetectLaneCompletion(output, true, true)
			if result == nil {
				t.Errorf("DetectLaneCompletion returned nil for status=%s", tt.status)
			}
		})
	}
}

// TestDetectLaneCompletion_ErrorPresent verifies the behavior covered by detect lane
// completion error present.
func TestDetectLaneCompletion_ErrorPresent(t *testing.T) {
	errMsg := "Build failed"
	output := &AgentOutput{
		AgentID:      "test-lane-1",
		Status:       "Finished",
		DerivedState: "working",
		Error:        &errMsg,
	}

	result := DetectLaneCompletion(output, true, true)
	if result != nil {
		t.Error("Expected nil when error is present")
	}
}

// TestDetectLaneCompletion_EmptyError verifies the behavior covered by detect lane completion
// empty error.
func TestDetectLaneCompletion_EmptyError(t *testing.T) {
	errMsg := ""
	output := &AgentOutput{
		AgentID:      "test-lane-1",
		Status:       "Finished",
		DerivedState: "working",
		Error:        &errMsg,
	}

	result := DetectLaneCompletion(output, true, true)
	if result == nil {
		t.Error("Expected non-nil when error is empty string")
	}
}

// TestDetectLaneCompletion_NullError verifies the behavior covered by detect lane completion
// null error.
func TestDetectLaneCompletion_NullError(t *testing.T) {
	output := &AgentOutput{
		AgentID:      "test-lane-1",
		Status:       "Finished",
		DerivedState: "working",
		Error:        nil,
	}

	result := DetectLaneCompletion(output, true, true)
	if result == nil {
		t.Error("Expected non-nil when error is nil")
	}
}

// TestDetectLaneCompletion_NotFinished verifies the behavior covered by detect lane completion
// not finished.
func TestDetectLaneCompletion_NotFinished(t *testing.T) {
	output := &AgentOutput{
		AgentID:      "test-lane-1",
		Status:       "Running",
		DerivedState: "working",
	}

	result := DetectLaneCompletion(output, true, true)
	if result != nil {
		t.Error("Expected nil when status is not finished/completed")
	}
}

// TestDetectLaneCompletion_CurrentBlocker verifies the behavior covered by detect lane
// completion current blocker.
func TestDetectLaneCompletion_CurrentBlocker(t *testing.T) {
	blocker := "trust_gate"
	output := &AgentOutput{
		AgentID:        "test-lane-1",
		Status:         "Finished",
		DerivedState:   "working",
		CurrentBlocker: &blocker,
	}

	result := DetectLaneCompletion(output, true, true)
	if result != nil {
		t.Error("Expected nil when current blocker is present")
	}
}

// TestDetectLaneCompletion_EmptyCurrentBlocker verifies the behavior covered by detect lane
// completion empty current blocker.
func TestDetectLaneCompletion_EmptyCurrentBlocker(t *testing.T) {
	blocker := ""
	output := &AgentOutput{
		AgentID:        "test-lane-1",
		Status:         "Finished",
		DerivedState:   "working",
		CurrentBlocker: &blocker,
	}

	result := DetectLaneCompletion(output, true, true)
	if result == nil {
		t.Error("Expected non-nil when current blocker is empty string")
	}
}

// TestDetectLaneCompletion_NullCurrentBlocker verifies the behavior covered by detect lane
// completion null current blocker.
func TestDetectLaneCompletion_NullCurrentBlocker(t *testing.T) {
	output := &AgentOutput{
		AgentID:        "test-lane-1",
		Status:         "Finished",
		DerivedState:   "working",
		CurrentBlocker: nil,
	}

	result := DetectLaneCompletion(output, true, true)
	if result == nil {
		t.Error("Expected non-nil when current blocker is nil")
	}
}

// TestDetectLaneCompletion_TestsNotGreen verifies the behavior covered by detect lane
// completion tests not green.
func TestDetectLaneCompletion_TestsNotGreen(t *testing.T) {
	output := &AgentOutput{
		AgentID:      "test-lane-1",
		Status:       "Finished",
		DerivedState: "working",
	}

	result := DetectLaneCompletion(output, false, true)
	if result != nil {
		t.Error("Expected nil when tests are not green")
	}
}

// TestDetectLaneCompletion_NotPushed verifies the behavior covered by detect lane completion
// not pushed.
func TestDetectLaneCompletion_NotPushed(t *testing.T) {
	output := &AgentOutput{
		AgentID:      "test-lane-1",
		Status:       "Finished",
		DerivedState: "working",
	}

	result := DetectLaneCompletion(output, true, false)
	if result != nil {
		t.Error("Expected nil when code not pushed")
	}
}

// TestEvaluateCompletedLane_TriggersCloseout verifies the behavior covered by evaluate
// completed lane triggers closeout.
func TestEvaluateCompletedLane_TriggersCloseout(t *testing.T) {
	context := &LaneContext{
		LaneID:       "completed-lane",
		GreenLevel:   3,
		Blocker:      LaneBlockerNone,
		ReviewStatus: ReviewStatusApproved,
		DiffScope:    DiffScopeScoped,
		Completed:    true,
	}

	actions := EvaluateCompletedLane(context)

	hasCloseout := false
	hasCleanup := false
	for _, action := range actions {
		if action == PolicyActionCloseoutLane {
			hasCloseout = true
		}
		if action == PolicyActionCleanupSession {
			hasCleanup = true
		}
	}

	if !hasCloseout {
		t.Error("Expected CloseoutLane action")
	}
	if !hasCleanup {
		t.Error("Expected CleanupSession action")
	}
}

// TestEvaluateCompletedLane_NoActionsWhenNotComplete verifies the behavior covered by evaluate
// completed lane no actions when not complete.
func TestEvaluateCompletedLane_NoActionsWhenNotComplete(t *testing.T) {
	context := &LaneContext{
		LaneID:       "incomplete-lane",
		GreenLevel:   3,
		Blocker:      LaneBlockerNone,
		ReviewStatus: ReviewStatusApproved,
		DiffScope:    DiffScopeScoped,
		Completed:    false, // Not completed
	}

	actions := EvaluateCompletedLane(context)
	if len(actions) != 0 {
		t.Errorf("Expected no actions for incomplete lane, got %d", len(actions))
	}
}

// TestEvaluateCompletedLane_NoActionsWhenRed verifies the behavior covered by evaluate
// completed lane no actions when red.
func TestEvaluateCompletedLane_NoActionsWhenRed(t *testing.T) {
	context := &LaneContext{
		LaneID:       "red-lane",
		GreenLevel:   0, // Red
		Blocker:      LaneBlockerNone,
		ReviewStatus: ReviewStatusApproved,
		DiffScope:    DiffScopeScoped,
		Completed:    true,
	}

	actions := EvaluateCompletedLane(context)
	// CloseoutLane should NOT trigger (greenLevel < 3), but CleanupSession still triggers
	// because it only checks LaneCompleted
	if len(actions) != 1 {
		t.Errorf("Expected 1 action for red completed lane, got %d", len(actions))
	}
	if actions[0] != PolicyActionCleanupSession {
		t.Errorf("Expected CleanupSession action, got %v", actions[0])
	}
}

// TestIsLaneComplete verifies the behavior covered by is lane complete.
func TestIsLaneComplete(t *testing.T) {
	tests := []struct {
		name     string
		context  LaneContext
		expected bool
	}{
		{
			name: "complete lane",
			context: LaneContext{
				LaneID:       "lane-1",
				GreenLevel:   3,
				Blocker:      LaneBlockerNone,
				ReviewStatus: ReviewStatusApproved,
				DiffScope:    DiffScopeScoped,
				Completed:    true,
			},
			expected: true,
		},
		{
			name: "not completed",
			context: LaneContext{
				LaneID:       "lane-1",
				GreenLevel:   3,
				Blocker:      LaneBlockerNone,
				ReviewStatus: ReviewStatusApproved,
				DiffScope:    DiffScopeScoped,
				Completed:    false,
			},
			expected: false,
		},
		{
			name: "has blocker",
			context: LaneContext{
				LaneID:       "lane-1",
				GreenLevel:   3,
				Blocker:      LaneBlockerTrustGate,
				ReviewStatus: ReviewStatusApproved,
				DiffScope:    DiffScopeScoped,
				Completed:    true,
			},
			expected: false,
		},
		{
			name: "not approved",
			context: LaneContext{
				LaneID:       "lane-1",
				GreenLevel:   3,
				Blocker:      LaneBlockerNone,
				ReviewStatus: ReviewStatusPending,
				DiffScope:    DiffScopeScoped,
				Completed:    true,
			},
			expected: false,
		},
		{
			name: "red tests",
			context: LaneContext{
				LaneID:       "lane-1",
				GreenLevel:   0,
				Blocker:      LaneBlockerNone,
				ReviewStatus: ReviewStatusApproved,
				DiffScope:    DiffScopeScoped,
				Completed:    true,
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsLaneComplete(&tt.context)
			if result != tt.expected {
				t.Errorf("IsLaneComplete() = %v, want %v", result, tt.expected)
			}
		})
	}
}

// TestGetLaneCompletionActions verifies the behavior covered by get lane completion actions.
func TestGetLaneCompletionActions(t *testing.T) {
	context := &LaneContext{
		LaneID:       "completed-lane",
		GreenLevel:   3,
		Blocker:      LaneBlockerNone,
		ReviewStatus: ReviewStatusApproved,
		DiffScope:    DiffScopeScoped,
		Completed:    true,
	}

	actions := GetLaneCompletionActions(context)
	if len(actions) == 0 {
		t.Error("Expected actions for complete lane")
	}

	hasCloseout := false
	for _, action := range actions {
		if action == PolicyActionCloseoutLane {
			hasCloseout = true
		}
	}
	if !hasCloseout {
		t.Error("Expected CloseoutLane in actions")
	}
}

// TestGetLaneCompletionActions_NotComplete verifies the behavior covered by get lane
// completion actions not complete.
func TestGetLaneCompletionActions_NotComplete(t *testing.T) {
	context := &LaneContext{
		LaneID:       "incomplete-lane",
		GreenLevel:   3,
		Blocker:      LaneBlockerNone,
		ReviewStatus: ReviewStatusApproved,
		DiffScope:    DiffScopeScoped,
		Completed:    false,
	}

	actions := GetLaneCompletionActions(context)
	if len(actions) != 0 {
		t.Errorf("Expected no actions for incomplete lane, got %d", len(actions))
	}
}

// TestLanePolicyEngine_EvaluateByPriority verifies the behavior covered by lane policy engine
// evaluate by priority.
func TestLanePolicyEngine_EvaluateByPriority(t *testing.T) {
	engine := NewLanePolicyEngine([]LanePolicyRule{
		NewLanePolicyRule(
			"low-priority-rule",
			[]LanePolicyCondition{LanePolicyConditionLaneCompleted},
			PolicyActionNotifyOwner,
			1, // Low priority
		),
		NewLanePolicyRule(
			"high-priority-rule",
			[]LanePolicyCondition{LanePolicyConditionLaneCompleted, LanePolicyConditionGreenAt},
			PolicyActionCloseoutLane,
			10, // High priority
		),
	})

	context := &LaneContext{
		LaneID:       "test-lane",
		GreenLevel:   3,
		Blocker:      LaneBlockerNone,
		ReviewStatus: ReviewStatusApproved,
		DiffScope:    DiffScopeScoped,
		Completed:    true,
	}

	actions := engine.Evaluate(context)
	if len(actions) != 2 {
		t.Errorf("Expected 2 actions, got %d", len(actions))
	}

	// Verify high priority action comes first
	if actions[0] != PolicyActionCloseoutLane {
		t.Errorf("Expected first action to be CloseoutLane (high priority), got %v", actions[0])
	}
	if actions[1] != PolicyActionNotifyOwner {
		t.Errorf("Expected second action to be NotifyOwner (low priority), got %v", actions[1])
	}
}

// TestLanePolicyEngine_NoMatchingConditions verifies the behavior covered by lane policy
// engine no matching conditions.
func TestLanePolicyEngine_NoMatchingConditions(t *testing.T) {
	engine := NewLanePolicyEngine([]LanePolicyRule{
		NewLanePolicyRule(
			"no-match-rule",
			[]LanePolicyCondition{LanePolicyConditionNoBlocker, LanePolicyConditionApprovedReview},
			PolicyActionCloseoutLane,
			10,
		),
	})

	context := &LaneContext{
		LaneID:       "test-lane",
		GreenLevel:   3,
		Blocker:      LaneBlockerTrustGate, // Has blocker
		ReviewStatus: ReviewStatusApproved,
		DiffScope:    DiffScopeScoped,
		Completed:    true,
	}

	actions := engine.Evaluate(context)
	if len(actions) != 0 {
		t.Errorf("Expected no actions when conditions don't match, got %d", len(actions))
	}
}

// TestLanePolicyEngine_FreshBranchCondition verifies the behavior covered by lane policy
// engine fresh branch condition.
func TestLanePolicyEngine_FreshBranchCondition(t *testing.T) {
	engine := NewLanePolicyEngine([]LanePolicyRule{
		NewLanePolicyRule(
			"fresh-branch-rule",
			[]LanePolicyCondition{LanePolicyConditionFreshBranch},
			PolicyActionNotifyOwner,
			5,
		),
	})

	// Fresh branch (less than 24 hours old)
	context := &LaneContext{
		LaneID:          "test-lane",
		GreenLevel:      3,
		Blocker:         LaneBlockerNone,
		ReviewStatus:    ReviewStatusApproved,
		DiffScope:       DiffScopeScoped,
		Completed:       true,
		BranchFreshness: 3600, // 1 hour old
	}

	actions := engine.Evaluate(context)
	if len(actions) != 1 {
		t.Errorf("Expected action for fresh branch, got %d", len(actions))
	}

	// Stale branch (more than 24 hours old)
	context.BranchFreshness = 100000 // ~27.8 hours old
	actions = engine.Evaluate(context)
	if len(actions) != 0 {
		t.Errorf("Expected no action for stale branch, got %d", len(actions))
	}
}

// TestLanePolicyEngine_ScopedDiffCondition verifies the behavior covered by lane policy engine
// scoped diff condition.
func TestLanePolicyEngine_ScopedDiffCondition(t *testing.T) {
	engine := NewLanePolicyEngine([]LanePolicyRule{
		NewLanePolicyRule(
			"scoped-diff-rule",
			[]LanePolicyCondition{LanePolicyConditionScopedDiff},
			PolicyActionNotifyOwner,
			5,
		),
	})

	tests := []struct {
		scope   DiffScope
		matches bool
	}{
		{DiffScopeScoped, true},
		{DiffScopeMinimal, true},
		{DiffScopeUnscoped, false},
	}

	for _, tt := range tests {
		t.Run(tt.scope.String(), func(t *testing.T) {
			context := &LaneContext{
				LaneID:       "test-lane",
				GreenLevel:   3,
				Blocker:      LaneBlockerNone,
				ReviewStatus: ReviewStatusApproved,
				DiffScope:    tt.scope,
				Completed:    true,
			}

			actions := engine.Evaluate(context)
			if tt.matches && len(actions) != 1 {
				t.Errorf("Expected action for scope %v", tt.scope)
			}
			if !tt.matches && len(actions) != 0 {
				t.Errorf("Expected no action for scope %v", tt.scope)
			}
		})
	}
}

// TestNewLanePolicyRule verifies the behavior covered by new lane policy rule.
func TestNewLanePolicyRule(t *testing.T) {
	rule := NewLanePolicyRule(
		"test-rule",
		[]LanePolicyCondition{LanePolicyConditionLaneCompleted},
		PolicyActionCloseoutLane,
		10,
	)

	if rule.Name != "test-rule" {
		t.Errorf("Expected name 'test-rule', got %s", rule.Name)
	}
	if len(rule.Conditions) != 1 {
		t.Errorf("Expected 1 condition, got %d", len(rule.Conditions))
	}
	if rule.Action != PolicyActionCloseoutLane {
		t.Errorf("Expected action CloseoutLane, got %v", rule.Action)
	}
	if rule.Priority != 10 {
		t.Errorf("Expected priority 10, got %d", rule.Priority)
	}
}

// TestAgentOutput_JSONTags verifies the behavior covered by agent output json tags.
func TestAgentOutput_JSONTags(t *testing.T) {
	output := AgentOutput{
		AgentID:      "test-123",
		Name:         "Test Agent",
		Description:  "A test agent",
		Status:       "Finished",
		OutputFile:   "/tmp/output.txt",
		ManifestFile: "/tmp/manifest.json",
		CreatedAt:    "2024-01-01T00:00:00Z",
		DerivedState: "working",
	}

	if output.AgentID != "test-123" {
		t.Errorf("Expected AgentID 'test-123', got %s", output.AgentID)
	}
	if output.Status != "Finished" {
		t.Errorf("Expected Status 'Finished', got %s", output.Status)
	}
}

// TestLaneContext_JSONTags verifies the behavior covered by lane context json tags.
func TestLaneContext_JSONTags(t *testing.T) {
	context := LaneContext{
		LaneID:          "lane-abc",
		GreenLevel:      3,
		BranchFreshness: 0,
		Blocker:         LaneBlockerNone,
		ReviewStatus:    ReviewStatusApproved,
		DiffScope:       DiffScopeScoped,
		Completed:       true,
		Reconciled:      false,
	}

	if context.LaneID != "lane-abc" {
		t.Errorf("Expected LaneID 'lane-abc', got %s", context.LaneID)
	}
	if !context.Completed {
		t.Error("Expected Completed to be true")
	}
}
