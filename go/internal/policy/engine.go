package policy

import (
	"fmt"
	"os/exec"
	"strings"
)

// Permission defines a granular permission that can be granted or denied.
type Permission string

const (
	PermissionBash        Permission = "bash"
	PermissionReadFile    Permission = "read_file"
	PermissionWriteFile   Permission = "write_file"
	PermissionGlobSearch  Permission = "glob_search"
	PermissionGrepSearch  Permission = "grep_search"
	PermissionWebFetch    Permission = "web_fetch"
	PermissionEdit        Permission = "edit"
	PermissionMCP         Permission = "mcp"
	PermissionToolUse     Permission = "tool_use"
)

// Policy defines the access control rules for tool execution.
type Policy struct {
	DefaultAction Action          `json:"default_action"`
	Rules         []PolicyRule    `json:"rules,omitempty"`
}

// Action determines whether a permission is allowed or denied by default.
type Action string

const (
	ActionAllow  Action = "allow"
	ActionDeny   Action = "deny"
)

// PolicyRule defines a specific permission rule with optional patterns.
type PolicyRule struct {
	Permission Permission `json:"permission"`
	Action     Action     `json:"action"`
	Pattern    *string    `json:"pattern,omitempty"` // glob or regex pattern for matching
}

// DefaultPolicy returns a permissive policy that allows all tool use by default.
func DefaultPolicy() *Policy {
	return &Policy{
		DefaultAction: ActionAllow,
		Rules: []PolicyRule{
			{Permission: PermissionBash, Action: ActionDeny}, // bash requires explicit approval
		},
	}
}

// CheckPermission evaluates whether a given permission is allowed under this policy.
func (p *Policy) CheckPermission(perm Permission, pattern string) bool {
	// Check specific rules first — last matching rule wins (most recent explicit override)
	var matchedAction *Action
	for _, rule := range p.Rules {
		if rule.Permission == perm {
			if rule.Pattern != nil && pattern != "" {
				if !matchesPattern(*rule.Pattern, pattern) {
					continue
				}
			}
			matchedAction = &rule.Action
		}
	}

	// Return the last matching rule's action, or fall back to default
	if matchedAction != nil {
		return *matchedAction == ActionAllow
	}
	return p.DefaultAction == ActionAllow
}

// AllowPermission adds a rule allowing the given permission.
func (p *Policy) AllowPermission(perm Permission, pattern string) {
	p.Rules = append(p.Rules, PolicyRule{
		Permission: perm,
		Action:     ActionAllow,
		Pattern:    optionalString(pattern),
	})
}

// DenyPermission adds a rule denying the given permission.
func (p *Policy) DenyPermission(perm Permission, pattern string) {
	p.Rules = append(p.Rules, PolicyRule{
		Permission: perm,
		Action:     ActionDeny,
		Pattern:    optionalString(pattern),
	})
}

// matchesPattern checks if a value matches a glob or regex pattern.
func matchesPattern(pattern, value string) bool {
	if pattern == "*" || pattern == "" {
		return true
	}

	// Simple glob matching for common patterns
	if strings.Contains(pattern, "*") {
		return simpleGlobMatch(pattern, value)
	}

	// Exact match fallback
	return pattern == value
}

func simpleGlobMatch(pattern, value string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == value
	}

	if !strings.HasPrefix(value, parts[0]) {
		return false
	}

	remaining := value[len(parts[0]):]
	for i := 1; i < len(parts); i++ {
		idx := strings.Index(remaining, parts[i])
		if idx == -1 {
			return false
		}
		remaining = remaining[idx+len(parts[i]):]
	}

	return true
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// LanePolicy governs lane-based task isolation and branch governance.
type LanePolicy struct {
	LaneName        string `json:"lane_name"`
	BranchPrefix    string `json:"branch_prefix"`
	AutoReconcile   bool   `json:"auto_reconcile"`
	LockTimeoutSecs int    `json:"lock_timeout_secs"`
}

// DefaultLanePolicy returns a lane policy with sensible defaults.
func DefaultLanePolicy(laneName string) *LanePolicy {
	return &LanePolicy{
		LaneName:        laneName,
		BranchPrefix:    "claude/",
		AutoReconcile:   true,
		LockTimeoutSecs: 3600, // 1 hour
	}
}

// BranchInfo holds information about a git branch.
type BranchInfo struct {
	Name        string `json:"name"`
	IsCurrent   bool   `json:"is_current"`
	CommitHash  string `json:"commit_hash,omitempty"`
	LastUpdated int64  `json:"last_updated_ms,omitempty"`
}

// DetectBranchLockCollisions checks if multiple lanes are trying to use the same branch.
func DetectBranchLockCollisions(lanes []*LanePolicy) []string {
	var collisions []string
	branchMap := make(map[string][]string)

	for _, lane := range lanes {
		branchName := fmt.Sprintf("%s%s", lane.BranchPrefix, lane.LaneName)
		branchMap[branchName] = append(branchMap[branchName], lane.LaneName)
	}

	for branch, laneNames := range branchMap {
		if len(laneNames) > 1 {
			collisions = append(collisions, fmt.Sprintf("Branch %q claimed by lanes: %v", branch, laneNames))
		}
	}

	return collisions
}

// GitOps provides a thin abstraction over git operations for the policy engine.
type GitOps struct{}

// GetCurrentBranch returns the name of the current git branch.
func (g *GitOps) GetCurrentBranch() (string, error) {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

// CreateBranch creates a new git branch and checks it out.
func (g *GitOps) CreateBranch(name string) error {
	cmd := exec.Command("git", "checkout", "-b", name)
	return cmd.Run()
}

// CommitWithMessage creates a commit with the given message.
func (g *GitOps) CommitWithMessage(message string) error {
	cmd := exec.Command("git", "commit", "--allow-empty", "-m", message)
	return cmd.Run()
}
