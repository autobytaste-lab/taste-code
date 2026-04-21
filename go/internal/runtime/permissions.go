package runtime

import (
	"strings"
)

// PermissionMode defines the level of access granted to tools.
type PermissionMode string

const (
	PermissionReadOnly       PermissionMode = "readonly"
	PermissionWorkspaceWrite PermissionMode = "workspace_write"
	PermissionDangerFull     PermissionMode = "danger_full_access"
)

// permissionPolicy implements PermissionPolicy with mode-based authorization.
type permissionPolicy struct {
	mode          PermissionMode
	allowRules    []string // tool names that are always allowed
	denyRules     []string // tool names that are always denied
	askRules      []string // tool names that require user approval
}

// NewPermissionPolicy creates a new permission policy from the given mode and rules.
func NewPermissionPolicy(mode PermissionMode, allowRules, denyRules, askRules []string) PermissionPolicy {
	return &permissionPolicy{
		mode:       mode,
		allowRules: allowRules,
		denyRules:  denyRules,
		askRules:   askRules,
	}
}

var _ PermissionPolicy = (*permissionPolicy)(nil) // compile-time check

// Check determines whether a tool call is allowed.
func (p *permissionPolicy) Check(toolName string) (allowed bool, reason string) {
	toolLower := strings.ToLower(toolName)

	// Explicit allow rules always win
	for _, rule := range p.allowRules {
		if strings.EqualFold(rule, toolLower) {
			return true, "explicitly allowed"
		}
	}

	// Explicit deny rules
	for _, rule := range p.denyRules {
		if strings.EqualFold(rule, toolLower) {
			return false, "explicitly denied by policy"
		}
	}

	// Ask rules require user approval
	for _, rule := range p.askRules {
		if strings.EqualFold(rule, toolLower) {
			return true, "requires user approval" // allowed=true signals prompter should ask
		}
	}

	switch p.mode {
	case PermissionDangerFull:
		return true, "full access mode"
	case PermissionWorkspaceWrite:
		// Allow read/write/edit/glob/grep/bash; deny task management and web fetch
		switch toolLower {
		case "read_file", "write_file", "edit_file", "glob_search", "grep_search", "bash":
			return true, "allowed in workspace write mode"
		default:
			return false, "not allowed in workspace write mode"
		}
	case PermissionReadOnly:
		switch toolLower {
		case "read_file", "glob_search", "grep_search":
			return true, "allowed in read-only mode"
		default:
			return false, "write operations not allowed in read-only mode"
		}
	default:
		return false, "unknown permission mode"
	}
}
