// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Policy integration point wrapping internal/policy Engine for runtime-level action authorization with enforce/audit/off modes and per-action allow/deny decisions.
package runtime

import (
	"fmt"
	"strings"
	"sync"
)

// Permission represents a granular access right.
type Permission string

const (
	PermRead    Permission = "read"
	PermWrite   Permission = "write"
	PermExecute Permission = "execute"
	PermDelete  Permission = "delete"
	PermNetwork Permission = "network"
	PermShell   Permission = "shell"
	PermGit     Permission = "git"
	PermConfig  Permission = "config"
)

// Policy defines access control rules.
type Policy struct {
	Name        string
	Description string
	Rules       []Rule
}

// Rule is a single policy rule with conditions and actions.
type Rule struct {
	Action    string   // "allow", "deny", "prompt"
	Resources []string // glob patterns for resources
	Scopes    []string // tool names or categories
	Condition string   // optional condition expression
}

// LanePolicy governs lane-level access control.
type LanePolicy struct {
	LaneName     string
	AllowedTools []string
	DeniedTools  []string
	AutoCommit   bool
	BranchPrefix string
	BaseRef      string
}

// PolicyEngine manages policy evaluation and enforcement.
type PolicyEngine struct {
	policies     map[string]*Policy
	lanePolicies map[string]*LanePolicy
	defaultDeny  bool
	mu           sync.RWMutex
}

// NewPolicyEngine creates a new policy engine.
func NewPolicyEngine(defaultDeny bool) *PolicyEngine {
	return &PolicyEngine{
		policies:     make(map[string]*Policy),
		lanePolicies: make(map[string]*LanePolicy),
		defaultDeny:  defaultDeny,
	}
}

// RegisterPolicy adds a named policy.
func (pe *PolicyEngine) RegisterPolicy(p *Policy) error {
	pe.mu.Lock()
	defer pe.mu.Unlock()

	if _, exists := pe.policies[p.Name]; exists {
		return fmt.Errorf("policy %s already registered", p.Name)
	}

	pe.policies[p.Name] = p
	return nil
}

// RegisterLanePolicy sets lane-specific governance rules.
func (pe *PolicyEngine) RegisterLanePolicy(lp *LanePolicy) error {
	pe.mu.Lock()
	defer pe.mu.Unlock()

	if lp.LaneName == "" {
		return fmt.Errorf("lane policy requires a lane name")
	}

	pe.lanePolicies[lp.LaneName] = lp
	return nil
}

// Evaluate checks if an action is permitted under the current policy.
func (pe *PolicyEngine) Evaluate(tool string, resource string, lane string) (*EvaluationResult, error) {
	pe.mu.RLock()
	defer pe.mu.RUnlock()

	result := &EvaluationResult{
		Tool:     tool,
		Resource: resource,
		Lane:     lane,
	}

	// Check lane-specific policy first
	if lp, ok := pe.lanePolicies[lane]; ok {
		return pe.evaluateLanePolicy(lp, tool, result)
	}

	// Fall back to global policies
	return pe.evaluateGlobalPolicies(tool, resource, result)
}

// evaluateLanePolicy checks lane-specific rules.
func (pe *PolicyEngine) evaluateLanePolicy(lp *LanePolicy, tool string, result *EvaluationResult) (*EvaluationResult, error) {
	// Check denied tools first
	for _, denied := range lp.DeniedTools {
		if tool == denied || strings.HasPrefix(tool, denied+"/") {
			result.Allowed = false
			result.Reason = fmt.Sprintf("tool %s is denied by lane policy for %s", tool, lp.LaneName)
			return result, nil
		}
	}

	// Check allowed tools (if any are specified, only those are permitted)
	if len(lp.AllowedTools) > 0 {
		allowed := false
		for _, allowedTool := range lp.AllowedTools {
			if tool == allowedTool || strings.HasPrefix(tool, allowedTool+"/") {
				allowed = true
				break
			}
		}
		result.Allowed = allowed
		if !allowed {
			result.Reason = fmt.Sprintf("tool %s is not in the allowed list for lane %s", tool, lp.LaneName)
		} else {
			result.Reason = "allowed by lane policy"
		}
		return result, nil
	}

	// No restrictions — allow
	result.Allowed = true
	result.Reason = "no lane restrictions"
	return result, nil
}

// evaluateGlobalPolicies checks global named policies.
func (pe *PolicyEngine) evaluateGlobalPolicies(tool string, resource string, result *EvaluationResult) (*EvaluationResult, error) {
	if pe.defaultDeny && len(pe.policies) == 0 {
		result.Allowed = false
		result.Reason = "default deny — no policies configured"
		return result, nil
	}

	for _, policy := range pe.policies {
		for _, rule := range policy.Rules {
			if pe.matchesRule(rule, tool, resource) {
				switch rule.Action {
				case "deny":
					result.Allowed = false
					result.Reason = fmt.Sprintf("denied by policy %s: %s", policy.Name, rule.Condition)
					return result, nil
				case "allow":
					result.Allowed = true
					result.Reason = fmt.Sprintf("allowed by policy %s", policy.Name)
					return result, nil
				case "prompt":
					result.PromptRequired = true
					result.Reason = fmt.Sprintf("requires confirmation per policy %s", policy.Name)
				}
			}
		}
	}

	// Default: allow if no deny rules matched and defaultDeny is false
	if pe.defaultDeny {
		result.Allowed = false
		result.Reason = "default deny — no matching allow rule"
	} else {
		result.Allowed = true
		result.Reason = "allowed by default policy"
	}

	return result, nil
}

// matchesRule checks if a tool/resource match a rule's scope and resources.
func (pe *PolicyEngine) matchesRule(rule Rule, tool string, resource string) bool {
	// Check scopes
	for _, scope := range rule.Scopes {
		if scope == "*" || scope == tool {
			return true
		}
	}

	// Check resources
	for _, res := range rule.Resources {
		if res == "*" || strings.Contains(resource, res) {
			return true
		}
	}

	return false
}

// ListPolicies returns all registered policies.
func (pe *PolicyEngine) ListPolicies() []*Policy {
	pe.mu.RLock()
	defer pe.mu.RUnlock()

	result := make([]*Policy, 0, len(pe.policies))
	for _, p := range pe.policies {
		result = append(result, p)
	}
	return result
}

// ListLanePolicies returns all registered lane policies.
func (pe *PolicyEngine) ListLanePolicies() []*LanePolicy {
	pe.mu.RLock()
	defer pe.mu.RUnlock()

	result := make([]*LanePolicy, 0, len(pe.lanePolicies))
	for _, lp := range pe.lanePolicies {
		result = append(result, lp)
	}
	return result
}

// EvaluationResult holds the outcome of a policy evaluation.
type EvaluationResult struct {
	Tool           string
	Resource       string
	Lane           string
	Allowed        bool
	PromptRequired bool
	Reason         string
}

// String returns a human-readable evaluation result.
func (er *EvaluationResult) String() string {
	status := "ALLOWED"
	if !er.Allowed {
		status = "DENIED"
	} else if er.PromptRequired {
		status = "PROMPT_REQUIRED"
	}

	return fmt.Sprintf("[%s] %s (%s): %s", status, er.Tool, er.Lane, er.Reason)
}

// Built-in policies.

func registerDefaultPolicies(pe *PolicyEngine) {
	pe.RegisterPolicy(&Policy{
		Name:        "safe-mode",
		Description: "Restrictive policy for safe operation",
		Rules: []Rule{
			{Action: "deny", Resources: []string{"*"}, Scopes: []string{"rm", "chmod", "chown"}},
			{Action: "prompt", Resources: []string{"*"}, Scopes: []string{"bash"}},
			{Action: "allow", Resources: []string{"*"}, Scopes: []string{"read_file", "write_file", "edit_file", "glob_search", "grep_search"}},
		},
	})

	pe.RegisterPolicy(&Policy{
		Name:        "full-access",
		Description: "Unrestricted policy for trusted environments",
		Rules: []Rule{
			{Action: "allow", Resources: []string{"*"}, Scopes: []string{"*"}},
		},
	})

	pe.RegisterLanePolicy(&LanePolicy{
		LaneName:     "main",
		AllowedTools: []string{"read_file", "grep_search", "glob_search"},
		DeniedTools:  []string{"write_file", "edit_file", "bash", "rm"},
		BaseRef:      "main",
	})

	pe.RegisterLanePolicy(&LanePolicy{
		LaneName:     "claude/*",
		AllowedTools: []string{"read_file", "write_file", "edit_file", "glob_search", "grep_search", "bash"},
		DeniedTools:  []string{},
		BaseRef:      "main",
	})
}
