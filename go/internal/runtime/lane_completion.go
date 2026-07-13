// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// AgentOutput represents agent/task execution output with status tracking and manifest file references. LaneBlocker categorizes what blocked a lane (StaleBranch/ContextWindow/ToolFailure) for recovery decisions.
package runtime

import (
	"fmt"
	"strings"
)

// AgentOutput represents the output from an agent/task execution.
type AgentOutput struct {
	AgentID        string      `json:"agent_id"`
	Name           string      `json:"name"`
	Description    string      `json:"description"`
	SubagentType   *string     `json:"subagent_type,omitempty"`
	Model          *string     `json:"model,omitempty"`
	Status         string      `json:"status"`
	OutputFile     string      `json:"output_file"`
	ManifestFile   string      `json:"manifest_file"`
	CreatedAt      string      `json:"created_at"`
	StartedAt      *string     `json:"started_at,omitempty"`
	CompletedAt    *string     `json:"completed_at,omitempty"`
	LaneEvents     []LaneEvent `json:"lane_events"`
	DerivedState   string      `json:"derived_state"`
	CurrentBlocker *string     `json:"current_blocker,omitempty"`
	Error          *string     `json:"error,omitempty"`
}

// LaneBlocker categorizes what blocked a lane.
type LaneBlocker int

const (
	LaneBlockerNone LaneBlocker = iota
	LaneBlockerTrustGate
	LaneBlockerPolicyDeny
	LaneBlockerCompileError
	LaneBlockerTestFailure
	LaneBlockerMcpStartup
	LaneBlockerPluginStartup
	LaneBlockerBranchDivergence
	LaneBlockerWorkspaceMismatch
)

// LaneBlocker.String returns the string representation used for display and logging.
func (b LaneBlocker) String() string {
	switch b {
	case LaneBlockerNone:
		return "none"
	case LaneBlockerTrustGate:
		return "trust_gate"
	case LaneBlockerPolicyDeny:
		return "policy_deny"
	case LaneBlockerCompileError:
		return "compile_error"
	case LaneBlockerTestFailure:
		return "test_failure"
	case LaneBlockerMcpStartup:
		return "mcp_startup"
	case LaneBlockerPluginStartup:
		return "plugin_startup"
	case LaneBlockerBranchDivergence:
		return "branch_divergence"
	case LaneBlockerWorkspaceMismatch:
		return "workspace_mismatch"
	default:
		return fmt.Sprintf("lane_blocker(%d)", b)
	}
}

// ReviewStatus represents the review state of a lane.
type ReviewStatus int

const (
	ReviewStatusPending ReviewStatus = iota
	ReviewStatusApproved
	ReviewStatusRejected
	ReviewStatusInProgress
)

// ReviewStatus.String returns the string representation used for display and logging.
func (r ReviewStatus) String() string {
	switch r {
	case ReviewStatusPending:
		return "pending"
	case ReviewStatusApproved:
		return "approved"
	case ReviewStatusRejected:
		return "rejected"
	case ReviewStatusInProgress:
		return "in_progress"
	default:
		return fmt.Sprintf("review_status(%d)", r)
	}
}

// DiffScope represents the scope of changes in a lane.
type DiffScope int

const (
	DiffScopeUnscoped DiffScope = iota
	DiffScopeScoped
	DiffScopeMinimal
)

// DiffScope.String returns the string representation used for display and logging.
func (d DiffScope) String() string {
	switch d {
	case DiffScopeUnscoped:
		return "unscoped"
	case DiffScopeScoped:
		return "scoped"
	case DiffScopeMinimal:
		return "minimal"
	default:
		return fmt.Sprintf("diff_scope(%d)", d)
	}
}

// LaneContext captures the full state of a lane for policy evaluation.
type LaneContext struct {
	LaneID          string       `json:"lane_id"`
	GreenLevel      int          `json:"green_level"`              // 0-3, where 3 is workspace green
	BranchFreshness int64        `json:"branch_freshness_seconds"` // seconds since last push
	Blocker         LaneBlocker  `json:"blocker"`
	ReviewStatus    ReviewStatus `json:"review_status"`
	DiffScope       DiffScope    `json:"diff_scope"`
	Completed       bool         `json:"completed"`
	Reconciled      bool         `json:"reconciled"`
}

// PolicyAction represents an action to take based on policy evaluation.
type PolicyAction int

const (
	PolicyActionNone PolicyAction = iota
	PolicyActionCloseoutLane
	PolicyActionCleanupSession
	PolicyActionNotifyOwner
	PolicyActionEscalate
	PolicyActionAutoMerge
)

// PolicyAction.String returns the string representation used for display and logging.
func (a PolicyAction) String() string {
	switch a {
	case PolicyActionNone:
		return "none"
	case PolicyActionCloseoutLane:
		return "closeout_lane"
	case PolicyActionCleanupSession:
		return "cleanup_session"
	case PolicyActionNotifyOwner:
		return "notify_owner"
	case PolicyActionEscalate:
		return "escalate"
	case PolicyActionAutoMerge:
		return "auto_merge"
	default:
		return fmt.Sprintf("policy_action(%d)", a)
	}
}

// LanePolicyCondition represents a condition that can be checked for lane policy rules.
type LanePolicyCondition int

const (
	LanePolicyConditionLaneCompleted LanePolicyCondition = iota
	LanePolicyConditionGreenAt
	LanePolicyConditionNoBlocker
	LanePolicyConditionApprovedReview
	LanePolicyConditionScopedDiff
	LanePolicyConditionFreshBranch
)

// LanePolicyRule defines a single lane policy rule with conditions and actions.
type LanePolicyRule struct {
	Name       string
	Conditions []LanePolicyCondition
	Action     PolicyAction
	Priority   int // Higher priority rules are evaluated first
}

// NewLanePolicyRule creates a new lane policy rule.
func NewLanePolicyRule(name string, conditions []LanePolicyCondition, action PolicyAction, priority int) LanePolicyRule {
	return LanePolicyRule{
		Name:       name,
		Conditions: conditions,
		Action:     action,
		Priority:   priority,
	}
}

// LanePolicyEngine evaluates lane policy rules against lane contexts.
type LanePolicyEngine struct {
	rules []LanePolicyRule
}

// NewLanePolicyEngine creates a new lane policy engine with the given rules.
func NewLanePolicyEngine(rules []LanePolicyRule) *LanePolicyEngine {
	return &LanePolicyEngine{rules: rules}
}

// Evaluate evaluates all rules against the given lane context and returns matching actions.
func (pe *LanePolicyEngine) Evaluate(context *LaneContext) []PolicyAction {
	var actions []PolicyAction

	// Sort rules by priority (higher first)
	sortedRules := make([]LanePolicyRule, len(pe.rules))
	copy(sortedRules, pe.rules)
	for i := 0; i < len(sortedRules); i++ {
		for j := i + 1; j < len(sortedRules); j++ {
			if sortedRules[j].Priority > sortedRules[i].Priority {
				sortedRules[i], sortedRules[j] = sortedRules[j], sortedRules[i]
			}
		}
	}

	for _, rule := range sortedRules {
		if pe.matchesAllConditions(rule, context) {
			actions = append(actions, rule.Action)
		}
	}

	return actions
}

// matchesAllConditions checks if all conditions in a rule match the lane context.
func (pe *LanePolicyEngine) matchesAllConditions(rule LanePolicyRule, context *LaneContext) bool {
	for _, cond := range rule.Conditions {
		if !pe.matchesCondition(cond, context) {
			return false
		}
	}
	return true
}

// matchesCondition checks if a single condition matches the lane context.
func (pe *LanePolicyEngine) matchesCondition(condition LanePolicyCondition, context *LaneContext) bool {
	switch condition {
	case LanePolicyConditionLaneCompleted:
		return context.Completed
	case LanePolicyConditionGreenAt:
		return context.GreenLevel >= 3
	case LanePolicyConditionNoBlocker:
		return context.Blocker == LaneBlockerNone
	case LanePolicyConditionApprovedReview:
		return context.ReviewStatus == ReviewStatusApproved
	case LanePolicyConditionScopedDiff:
		return context.DiffScope == DiffScopeScoped || context.DiffScope == DiffScopeMinimal
	case LanePolicyConditionFreshBranch:
		return context.BranchFreshness < 86400 // Less than 24 hours old
	default:
		return true
	}
}

// detectLaneCompletion detects if a lane should be automatically marked as completed.
// Returns a LaneContext with completed=true if all conditions are met, nil otherwise.
func DetectLaneCompletion(output *AgentOutput, testGreen bool, hasPushed bool) *LaneContext {
	// Must be finished without errors
	if output.Error != nil && *output.Error != "" {
		return nil
	}

	// Must have finished status
	if !strings.EqualFold(output.Status, "completed") && !strings.EqualFold(output.Status, "finished") {
		return nil
	}

	// Must have no current blocker
	if output.CurrentBlocker != nil && *output.CurrentBlocker != "" {
		return nil
	}

	// Must have green tests
	if !testGreen {
		return nil
	}

	// Must have pushed code
	if !hasPushed {
		return nil
	}

	// All conditions met — create completed context
	return &LaneContext{
		LaneID:          output.AgentID,
		GreenLevel:      3, // Workspace green
		BranchFreshness: 0,
		Blocker:         LaneBlockerNone,
		ReviewStatus:    ReviewStatusApproved,
		DiffScope:       DiffScopeScoped,
		Completed:       true,
		Reconciled:      false,
	}
}

// EvaluateCompletedLane evaluates policy actions for a completed lane.
func EvaluateCompletedLane(context *LaneContext) []PolicyAction {
	engine := NewLanePolicyEngine([]LanePolicyRule{
		NewLanePolicyRule(
			"closeout-completed-lane",
			[]LanePolicyCondition{LanePolicyConditionLaneCompleted, LanePolicyConditionGreenAt},
			PolicyActionCloseoutLane,
			10,
		),
		NewLanePolicyRule(
			"cleanup-completed-session",
			[]LanePolicyCondition{LanePolicyConditionLaneCompleted},
			PolicyActionCleanupSession,
			5,
		),
	})

	return engine.Evaluate(context)
}

// IsLaneComplete checks if a lane context represents a completed lane.
func IsLaneComplete(context *LaneContext) bool {
	return context.Completed &&
		context.Blocker == LaneBlockerNone &&
		context.ReviewStatus == ReviewStatusApproved &&
		context.GreenLevel >= 3
}

// GetLaneCompletionActions returns the policy actions for completing a lane.
func GetLaneCompletionActions(context *LaneContext) []PolicyAction {
	if !IsLaneComplete(context) {
		return nil
	}
	return EvaluateCompletedLane(context)
}
