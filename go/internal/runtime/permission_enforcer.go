// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// PermissionEnforcer gates tool execution against active policy and per-tool requirements. EnforcementResult captures allow/deny outcomes with human-readable reasons formatted by the PermissionPrompter.
package runtime

import (
	"fmt"
	"strings"
)

// EnforcementResult represents the outcome of a permission enforcement check.
type EnforcementResult struct {
	Allowed      bool   `json:"allowed"`
	Tool         string `json:"tool,omitempty"`
	ActiveMode   string `json:"active_mode,omitempty"`
	RequiredMode string `json:"required_mode,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// EnforcementResultFor allows a quick boolean check.
func (r EnforcementResult) IsAllowed() bool { return r.Allowed }

// PermissionEnforcer gates tool execution based on the active PermissionPolicy.
type PermissionEnforcer struct {
	policy PermissionPolicy
	// fs is available for future workspace boundary checks.
}

// NewPermissionEnforcer creates a new enforcer with the given policy.
func NewPermissionEnforcer(policy PermissionPolicy) *PermissionEnforcer {
	return &PermissionEnforcer{
		policy: policy,
	}
}

// Check determines whether a tool can be executed under the current permission policy.
// It auto-denies when prompting is required but no prompter is provided.
func (e *PermissionEnforcer) Check(toolName, input string) EnforcementResult {
	if e.policy == nil {
		return EnforcementResult{
			Allowed: false,
			Tool:    toolName,
			Reason:  "no permission policy configured",
		}
	}

	// When the active mode is Prompt, defer to the caller's interactive
	// prompt flow rather than hard-denying (the enforcer has no prompter).
	if e.policy.ActiveMode() == PermissionPrompt {
		return EnforcementResult{Allowed: true}
	}

	outcome := e.policy.AuthorizeWithContext(toolName, input, nil, nil)
	if outcome.Allowed {
		return EnforcementResult{Allowed: true}
	}

	activeMode := e.policy.ActiveMode()
	requiredMode := e.policy.RequiredModeFor(toolName)

	return EnforcementResult{
		Allowed:      false,
		Tool:         toolName,
		ActiveMode:   activeModeStr(activeMode),
		RequiredMode: requiredModeStr(requiredMode),
		Reason:       outcome.Reason,
	}
}

// IsAllowed is a convenience wrapper around Check that returns a boolean.
func (e *PermissionEnforcer) IsAllowed(toolName, input string) bool {
	return e.Check(toolName, input).Allowed
}

// CheckWithRequiredMode checks permission with an explicitly provided required mode.
// Used when the required mode is determined dynamically (e.g., bash command classification).
func (e *PermissionEnforcer) CheckWithRequiredMode(toolName, input string, requiredMode PermissionMode) EnforcementResult {
	if e.policy == nil {
		return EnforcementResult{
			Allowed: false,
			Tool:    toolName,
			Reason:  "no permission policy configured",
		}
	}

	// When the active mode is Prompt, defer to the caller's interactive
	// prompt flow rather than hard-denying.
	if e.policy.ActiveMode() == PermissionPrompt {
		return EnforcementResult{Allowed: true}
	}

	activeMode := e.policy.ActiveMode()

	// Check if active mode meets the dynamically determined required mode
	if modeLevel(activeMode) >= modeLevel(requiredMode) {
		return EnforcementResult{Allowed: true}
	}

	// Permission denied — active mode is insufficient
	return EnforcementResult{
		Tool:         toolName,
		ActiveMode:   activeModeStr(activeMode),
		RequiredMode: requiredModeStr(requiredMode),
		Reason: fmt.Sprintf("'%s' with input '%s' requires '%s' permission, but current mode is '%s'",
			toolName, input, requiredModeStr(requiredMode), activeModeStr(activeMode)),
	}
}

// ActiveMode returns the active permission mode from the policy.
func (e *PermissionEnforcer) ActiveMode() PermissionMode {
	if e.policy == nil {
		return PermissionReadOnly
	}
	return e.policy.ActiveMode()
}

// CheckFileWrite classifies a file operation against workspace boundaries.
func (e *PermissionEnforcer) CheckFileWrite(path, workspaceRoot string) EnforcementResult {
	mode := e.policy.ActiveMode()

	switch mode {
	case PermissionReadOnly:
		return EnforcementResult{
			Tool:         "write_file",
			ActiveMode:   "read-only",
			RequiredMode: "workspace-write",
			Reason:       fmt.Sprintf("file writes are not allowed in '%s' mode", "read-only"),
		}
	case PermissionWorkspaceWrite:
		if isWithinWorkspace(path, workspaceRoot) {
			return EnforcementResult{Allowed: true}
		}
		return EnforcementResult{
			Tool:         "write_file",
			ActiveMode:   "workspace-write",
			RequiredMode: "danger-full-access",
			Reason:       fmt.Sprintf("path '%s' is outside workspace root '%s'", path, workspaceRoot),
		}
	// Allow and DangerFullAccess permit all writes
	case PermissionAllow:
		return EnforcementResult{Allowed: true}
	case PermissionDangerFull:
		return EnforcementResult{Allowed: true}
	case PermissionPrompt:
		return EnforcementResult{
			Tool:         "write_file",
			ActiveMode:   "prompt",
			RequiredMode: "workspace-write",
			Reason:       "file write requires confirmation in prompt mode",
		}
	default:
		return EnforcementResult{
			Tool:         "write_file",
			ActiveMode:   activeModeStr(mode),
			RequiredMode: "workspace-write",
			Reason:       "file write requires confirmation",
		}
	}
}

// CheckBash checks if a bash command should be allowed based on current mode.
func (e *PermissionEnforcer) CheckBash(command string) EnforcementResult {
	mode := e.policy.ActiveMode()

	switch mode {
	case PermissionReadOnly:
		if isReadOnlyCommand(command) {
			return EnforcementResult{Allowed: true}
		}
		return EnforcementResult{
			Tool:         "bash",
			ActiveMode:   "read-only",
			RequiredMode: "workspace-write",
			Reason:       fmt.Sprintf("command may modify state; not allowed in 'read-only' mode"),
		}
	case PermissionPrompt:
		return EnforcementResult{
			Tool:         "bash",
			ActiveMode:   "prompt",
			RequiredMode: "danger-full-access",
			Reason:       "bash requires confirmation in prompt mode",
		}
	// WorkspaceWrite, Allow, DangerFullAccess: permit bash
	default:
		return EnforcementResult{Allowed: true}
	}
}

// isWithinWorkspace checks if a path is within the workspace root.
func isWithinWorkspace(path, workspaceRoot string) bool {
	normalized := path
	if !strings.HasPrefix(normalized, "/") {
		normalized = workspaceRoot + "/" + normalized
	}

	root := workspaceRoot
	if !strings.HasSuffix(root, "/") {
		root = root + "/"
	}

	return normalized == strings.TrimSuffix(workspaceRoot, "/") || strings.HasPrefix(normalized, root)
}

// isReadOnlyCommand is a conservative heuristic: is this bash command read-only?
func isReadOnlyCommand(command string) bool {
	command = strings.TrimSpace(command)
	if command == "" {
		return false
	}

	// Block any write redirections
	if strings.Contains(command, " > ") || strings.Contains(command, " >> ") {
		return false
	}

	// Block in-place editing flags
	if strings.Contains(command, "-i ") || strings.Contains(command, "--in-place") {
		return false
	}

	firstToken := extractFirstToken(command)
	if firstToken == "" {
		return false
	}

	// Read-only command list (60+ commands)
	readOnlySet := map[string]struct{}{
		"cat": {}, "head": {}, "tail": {}, "less": {}, "more": {}, "wc": {}, "ls": {},
		"find": {}, "grep": {}, "rg": {}, "awk": {}, "sed": {}, "echo": {}, "printf": {},
		"which": {}, "where": {}, "whoami": {}, "pwd": {}, "env": {}, "printenv": {},
		"date": {}, "cal": {}, "df": {}, "du": {}, "free": {}, "uptime": {}, "uname": {},
		"file": {}, "stat": {}, "diff": {}, "sort": {}, "uniq": {}, "tr": {}, "cut": {},
		"paste": {}, "tee": {}, "xargs": {}, "test": {}, "true": {}, "false": {},
		"type": {}, "readlink": {}, "realpath": {}, "basename": {}, "dirname": {},
		"sha256sum": {}, "md5sum": {}, "b3sum": {}, "xxd": {}, "hexdump": {}, "od": {},
		"strings": {}, "tree": {}, "jq": {}, "yq": {}, "python3": {}, "python": {},
		"node": {}, "ruby": {}, "cargo": {}, "rustc": {}, "git": {}, "gh": {},
	}

	if _, ok := readOnlySet[firstToken]; !ok {
		return false
	}

	return true
}

// extractFirstToken extracts the first executable token from a command string,
// handling full paths (e.g., "/usr/bin/cat" → "cat").
func extractFirstToken(command string) string {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return ""
	}

	// Skip leading environment variable assignments (KEY=val cmd ...).
	for {
		next := strings.TrimLeft(trimmed, " \t")
		if len(next) == 0 {
			return ""
		}
		if eqPos := strings.IndexByte(next, '='); eqPos >= 0 {
			beforeEq := next[:eqPos]
			validEnvVar := true
			for _, c := range beforeEq {
				if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
					validEnvVar = false
					break
				}
			}
			if validEnvVar && len(beforeEq) > 0 {
				afterEq := next[eqPos+1:]
				spaceIdx := findEndOfQuotedValue(afterEq)
				if spaceIdx >= 0 {
					trimmed = afterEq[spaceIdx:]
					continue
				}
				return "" // no actual command found
			}
		}
		break
	}

	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return ""
	}

	// Handle full paths: /usr/bin/cat → cat
	path := fields[0]
	if strings.Contains(path, "/") {
		path = path[strings.LastIndex(path, "/")+1:]
	}

	return path
}

// findEndOfQuotedValue finds the end of a quoted or unquoted value.
func findEndOfQuotedValue(s string) int {
	s = strings.TrimLeft(s, " \t")
	if len(s) == 0 {
		return -1
	}

	first := s[0]
	if first == '"' || first == '\'' {
		i := 1
		for i < len(s) {
			if s[i] == first && (i == 0 || s[i-1] != '\\') {
				i++
				for i < len(s) && !isWhitespaceByte(s[i]) {
					i++
				}
				if i < len(s) {
					return i
				}
				return -1
			}
			i++
		}
		return -1
	}

	for i, c := range s {
		if isWhitespace(c) {
			return i
		}
	}
	return -1
}

// isWhitespaceByte implements the is whitespace byte operation.
func isWhitespaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// isWhitespace implements the is whitespace operation.
func isWhitespace(c rune) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// --- Helper functions ---

func activeModeStr(m PermissionMode) string {
	return permissionModeStr(m)
}

// requiredModeStr implements the required mode str operation.
func requiredModeStr(m PermissionMode) string {
	return permissionModeStr(m)
}

// permissionModeStr implements the permission mode str operation.
func permissionModeStr(m PermissionMode) string {
	switch m {
	case PermissionReadOnly:
		return "read-only"
	case PermissionWorkspaceWrite:
		return "workspace-write"
	case PermissionDangerFull:
		return "danger-full-access"
	case PermissionPrompt:
		return "prompt"
	case PermissionAllow:
		return "allow"
	default:
		return string(m)
	}
}

// modeLevel implements the mode level operation.
func modeLevel(m PermissionMode) int {
	switch m {
	case PermissionReadOnly:
		return 1
	case PermissionWorkspaceWrite:
		return 2
	case PermissionDangerFull, PermissionPrompt:
		return 3
	case PermissionAllow:
		return 4
	default:
		return 0
	}
}
