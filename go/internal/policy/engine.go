// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Mode enum (Enforce/Audit/Off) and Action enum (BashCommand/FileRead/FileWrite/FileDelete/ToolCall/GitOperation). Engine checks whether a given action is permitted under the active policy with configurable enforcement.
package policy

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
)

// Mode defines the enforcement mode for the policy engine.
type Mode string

const (
	ModeEnforce Mode = "enforce" // Block disallowed actions
	ModeAudit   Mode = "audit"   // Log but allow
	ModeOff     Mode = "off"     // No checks
)

// Action represents a type of action being checked.
type Action string

const (
	ActionBashCommand  Action = "bash_command"
	ActionFileRead     Action = "file_read"
	ActionFileWrite    Action = "file_write"
	ActionFileDelete   Action = "file_delete"
	ActionToolCall     Action = "tool_call"
	ActionGitOperation Action = "git_operation"
)

// Decision represents the result of a policy check.
type Decision struct {
	Allowed  bool   `json:"allowed"`
	Reason   string `json:"reason"`
	Action   Action `json:"action"`
	Resource string `json:"resource,omitempty"`
}

// Rule defines a single policy rule.
type Rule struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Pattern     string `json:"pattern"` // glob or regex pattern to match
	Action      Action `json:"action"`  // which action type this applies to
	Effect      bool   `json:"effect"`  // true = allow, false = deny
}

// PolicyEngine enforces access control and lane governance rules.
type PolicyEngine struct {
	mu           sync.RWMutex
	mode         Mode
	rules        []Rule
	blockedCmds  []string
	allowedPaths []string
	maxToolCalls int
	hooks        []func(Decision)
}

// NewPolicyEngine creates a new policy engine with the given mode.
func NewPolicyEngine(mode Mode, blockedCommands []string, allowedPaths []string, maxToolCalls int) *PolicyEngine {
	return &PolicyEngine{
		mode:         mode,
		rules:        make([]Rule, 0),
		blockedCmds:  blockedCommands,
		allowedPaths: allowedPaths,
		maxToolCalls: maxToolCalls,
	}
}

// Check validates an action against the policy rules.
func (e *PolicyEngine) Check(action Action, resource string) Decision {
	if e.mode == ModeOff {
		return Decision{Allowed: true, Reason: "policy disabled", Action: action}
	}

	decision := e.evaluateRules(action, resource)

	if e.mode == ModeAudit && !decision.Allowed {
		// In audit mode, allow but log
		decision.Allowed = true
		decision.Reason += " (audited)"
	} else if e.mode == ModeAudit && decision.Allowed {
		// Even allowed actions in audit mode should be noted as audited
		if !strings.HasSuffix(decision.Reason, "(audited)") {
			decision.Reason += " (audited)"
		}
	}

	e.fireHooks(decision)
	return decision
}

// CheckBashCommand validates a bash command against policy.
func (e *PolicyEngine) CheckBashCommand(cmd string) Decision {
	if e.mode == ModeOff {
		return Decision{Allowed: true, Reason: "policy disabled", Action: ActionBashCommand}
	}

	// Check blocked commands
	for _, blocked := range e.blockedCmds {
		if strings.Contains(strings.ToLower(cmd), strings.ToLower(blocked)) {
			decision := Decision{
				Allowed:  false,
				Reason:   fmt.Sprintf("blocked command pattern: %s", blocked),
				Action:   ActionBashCommand,
				Resource: cmd,
			}
			e.fireHooks(decision)
			return decision
		}
	}

	return Decision{Allowed: true, Reason: "command allowed", Action: ActionBashCommand, Resource: cmd}
}

// CheckFileAccess validates file read/write access against policy.
func (e *PolicyEngine) CheckFileAccess(action Action, path string) Decision {
	if e.mode == ModeOff {
		return Decision{Allowed: true, Reason: "policy disabled", Action: action}
	}

	if len(e.allowedPaths) > 0 {
		absPath, err := filepath.Abs(path)
		if err != nil {
			return Decision{Allowed: false, Reason: fmt.Sprintf("cannot resolve path: %s", path), Action: action}
		}

		allowed := false
		for _, allowedPath := range e.allowedPaths {
			matched, _ := filepath.Match(allowedPath, absPath)
			if matched || strings.HasPrefix(absPath, allowedPath) {
				allowed = true
				break
			}
		}

		if !allowed {
			return Decision{
				Allowed:  false,
				Reason:   fmt.Sprintf("path not in allowed list: %s", path),
				Action:   action,
				Resource: path,
			}
		}
	}

	return Decision{Allowed: true, Reason: "file access allowed", Action: action, Resource: path}
}

// CheckToolCall validates a tool call against policy limits.
func (e *PolicyEngine) CheckToolCall(toolName string, currentCount int) Decision {
	if e.mode == ModeOff {
		return Decision{Allowed: true, Reason: "policy disabled", Action: ActionToolCall}
	}

	if e.maxToolCalls > 0 && currentCount >= e.maxToolCalls {
		return Decision{
			Allowed:  false,
			Reason:   fmt.Sprintf("tool call limit reached (%d/%d)", currentCount, e.maxToolCalls),
			Action:   ActionToolCall,
			Resource: toolName,
		}
	}

	return Decision{Allowed: true, Reason: "tool call allowed", Action: ActionToolCall, Resource: toolName}
}

// AddRule adds a custom policy rule.
func (e *PolicyEngine) AddRule(rule Rule) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.rules = append(e.rules, rule)
}

// RemoveRule removes a rule by name.
func (e *PolicyEngine) RemoveRule(name string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	for i, rule := range e.rules {
		if rule.Name == name {
			e.rules = append(e.rules[:i], e.rules[i+1:]...)
			return true
		}
	}
	return false
}

// SetMode changes the enforcement mode.
func (e *PolicyEngine) SetMode(mode Mode) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.mode = mode
}

// Mode returns the current enforcement mode.
func (e *PolicyEngine) Mode() Mode {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.mode
}

// Rules returns all registered rules.
func (e *PolicyEngine) Rules() []Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()

	result := make([]Rule, len(e.rules))
	copy(result, e.rules)
	return result
}

// OnDecision registers a callback for policy decisions.
func (e *PolicyEngine) OnDecision(fn func(Decision)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.hooks = append(e.hooks, fn)
}

// evaluateRules checks all rules against the action and resource.
func (e *PolicyEngine) evaluateRules(action Action, resource string) Decision {
	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, rule := range e.rules {
		if rule.Action != action {
			continue
		}

		matched, _ := filepath.Match(rule.Pattern, resource)
		if !matched && !strings.Contains(resource, rule.Pattern) {
			continue
		}

		return Decision{
			Allowed:  rule.Effect,
			Reason:   fmt.Sprintf("rule '%s': %s", rule.Name, rule.Description),
			Action:   action,
			Resource: resource,
		}
	}

	return Decision{Allowed: true, Reason: "no matching deny rules", Action: action}
}

// fireHooks notifies all registered decision listeners.
func (e *PolicyEngine) fireHooks(decision Decision) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, fn := range e.hooks {
		fn(decision)
	}
}

// --- Built-in Policy Rules ---

// DefaultRules returns the default set of policy rules.
func DefaultRules() []Rule {
	return []Rule{
		{
			Name:        "block-destructive-rm",
			Description: "Block rm -rf on system directories",
			Pattern:     "*rm*rf*/usr*",
			Action:      ActionBashCommand,
			Effect:      false, // deny
		},
		{
			Name:        "block-sudo",
			Description: "Block sudo commands",
			Pattern:     "*sudo*",
			Action:      ActionBashCommand,
			Effect:      false,
		},
		{
			Name:        "allow-project-files",
			Description: "Allow read/write within project directory",
			Pattern:     "*",
			Action:      ActionFileWrite,
			Effect:      true, // allow (checked after deny rules)
		},
	}
}

// LanePolicy provides lane-based governance for Git workflows.
type LanePolicy struct {
	mu          sync.RWMutex
	lanes       map[string]*LaneConfig
	currentLane string
}

// LaneConfig defines the policy settings for a specific lane.
type LaneConfig struct {
	Name           string   `json:"name"`
	BranchPrefix   string   `json:"branch_prefix"`
	AutoCommit     bool     `json:"auto_commit"`
	PRBaseBranch   string   `json:"pr_base_branch"`
	AllowedActions []string `json:"allowed_actions,omitempty"`
}

// NewLanePolicy creates a new lane-based policy engine.
func NewLanePolicy() *LanePolicy {
	return &LanePolicy{
		lanes: make(map[string]*LaneConfig),
	}
}

// RegisterLane registers a new lane with its configuration.
func (p *LanePolicy) RegisterLane(name, branchPrefix, prBaseBranch string, autoCommit bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, exists := p.lanes[name]; exists {
		return fmt.Errorf("lane already registered: %s", name)
	}

	p.lanes[name] = &LaneConfig{
		Name:           name,
		BranchPrefix:   branchPrefix,
		PRBaseBranch:   prBaseBranch,
		AutoCommit:     autoCommit,
		AllowedActions: []string{"read", "write", "execute"},
	}

	return nil
}

// SetCurrentLane sets the active lane.
func (p *LanePolicy) SetCurrentLane(name string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, exists := p.lanes[name]; !exists {
		return fmt.Errorf("lane not found: %s", name)
	}

	p.currentLane = name
	return nil
}

// GetCurrentLane returns the active lane name.
func (p *LanePolicy) GetCurrentLane() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.currentLane
}

// ValidateBranchName checks if a branch name conforms to the current lane's prefix.
func (p *LanePolicy) ValidateBranchName(name string) bool {
	p.mu.RLock()
	lane, exists := p.lanes[p.currentLane]
	p.mu.RUnlock()

	if !exists || lane.BranchPrefix == "" {
		return true // no prefix configured
	}

	return strings.HasPrefix(name, lane.BranchPrefix)
}

// ValidateAction checks if an action is allowed in the current lane.
func (p *LanePolicy) ValidateAction(action string) bool {
	p.mu.RLock()
	lane, exists := p.lanes[p.currentLane]
	p.mu.RUnlock()

	if !exists {
		return true // no lane active
	}

	for _, allowed := range lane.AllowedActions {
		if allowed == action {
			return true
		}
	}

	return false
}

// GetLaneConfig returns the configuration for a specific lane.
func (p *LanePolicy) GetLaneConfig(name string) (*LaneConfig, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	lane, exists := p.lanes[name]
	if !exists {
		return nil, fmt.Errorf("lane not found: %s", name)
	}

	configCopy := *lane
	return &configCopy, nil
}
