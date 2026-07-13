// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// PermissionMode enum (ReadOnly → WorkspaceWrite → DangerFull) with modeLevel comparison and RequiredModeFor tool-requirement mapping that determines the minimum permission level each built-in tool needs to execute.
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
	PermissionPrompt         PermissionMode = "prompt"
	PermissionAllow          PermissionMode = "allow"
)

// modeLevel returns a numeric level for comparing permission modes.
func (m PermissionMode) modeLevel() int {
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

// asStr returns a human-readable string for the permission mode.
func (m PermissionMode) asStr() string {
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

// permissionPolicy implements PermissionPolicy with mode-based authorization.
type permissionPolicy struct {
	mode             PermissionMode
	toolRequirements map[string]PermissionMode // per-tool required modes
	allowRules       []PermissionRule
	denyRules        []PermissionRule
	askRules         []PermissionRule
}

// NewPermissionPolicy creates a new permission policy from the given mode and rules.
func NewPermissionPolicy(mode PermissionMode, allowRules, denyRules, askRules []string) PermissionPolicy {
	p := &permissionPolicy{
		mode:             mode,
		toolRequirements: make(map[string]PermissionMode),
	}
	for _, spec := range mvpToolSpecs() {
		p.toolRequirements[spec.Name] = spec.RequiredPermission
	}

	for _, r := range allowRules {
		p.allowRules = append(p.allowRules, parsePermissionRule(r))
	}
	for _, r := range denyRules {
		p.denyRules = append(p.denyRules, parsePermissionRule(r))
	}
	for _, r := range askRules {
		p.askRules = append(p.askRules, parsePermissionRule(r))
	}

	return p
}

// WithToolRequirement sets a per-tool permission requirement.
func (p *permissionPolicy) WithToolRequirement(toolName string, requiredMode PermissionMode) PermissionPolicy {
	if p == nil {
		return nil
	}
	p.toolRequirements[toolName] = requiredMode
	return p
}

var _ PermissionPolicy = (*permissionPolicy)(nil) // compile-time check

// ActiveMode returns the active permission mode.
func (p *permissionPolicy) ActiveMode() PermissionMode {
	if p == nil {
		return PermissionReadOnly
	}
	return p.mode
}

// RequiredModeFor returns the required mode for a tool, defaulting to DangerFull.
func (p *permissionPolicy) RequiredModeFor(toolName string) PermissionMode {
	if p == nil {
		return PermissionDangerFull
	}
	return p.requiredModeFor(toolName)
}

// Check determines whether a tool call is allowed (legacy interface).
func (p *permissionPolicy) Check(toolName string) (allowed bool, reason string) {
	outcome := p.AuthorizeWithContext(toolName, "", nil, nil)
	return outcome.Allowed, outcome.Reason
}

// AuthorizeWithContext performs full authorization with hook context.
func (p *permissionPolicy) AuthorizeWithContext(toolName, input string, ctx *PermissionContext, prompter PermissionPrompter) PermissionOutcome {
	// Check deny rules first — they always win
	if rule := p.findMatchingRule(p.denyRules, toolName, input); rule != nil {
		reason := "denied by policy"
		if prompter != nil {
			reason = prompter.FormatDenyReason(toolName, rule.Raw())
		}
		return DenyOutcome(reason)
	}

	currentMode := p.mode
	requiredMode := p.requiredModeFor(toolName)

	// Evaluate hook override
	if ctx != nil && ctx.OverrideDecision() != nil {
		switch *ctx.OverrideDecision() {
		case PermissionOverrideDeny:
			reason := ctx.OverrideReason()
			if reason == "" {
				if prompter != nil {
					reason = prompter.FormatHookDenied(toolName)
				} else {
					reason = "denied by hook override"
				}
			}
			return DenyOutcome(reason)

		case PermissionOverrideAsk:
			reason := ctx.OverrideReason()
			if reason == "" {
				if prompter != nil {
					reason = prompter.FormatHookAskReason(toolName)
				} else {
					reason = "ask required by hook override"
				}
			}
			return p.promptOrDeny(toolName, input, currentMode, requiredMode, reason, prompter)

		case PermissionOverrideAllow:
			// Hook allows — but ask rules still apply
			if rule := p.findMatchingRule(p.askRules, toolName, input); rule != nil {
				reason := "ask required"
				if prompter != nil {
					reason = prompter.FormatAskReason(toolName, rule.Raw())
				}
				return p.promptOrDeny(toolName, input, currentMode, requiredMode, reason, prompter)
			}
			if p.isAllowed(currentMode, requiredMode) {
				return AllowOutcome("allowed by hook override")
			}
		}
	}

	// Check ask rules
	if rule := p.findMatchingRule(p.askRules, toolName, input); rule != nil {
		reason := "ask required"
		if prompter != nil {
			reason = prompter.FormatAskReason(toolName, rule.Raw())
		}
		return p.promptOrDeny(toolName, input, currentMode, requiredMode, reason, prompter)
	}

	// Check allow rules or mode escalation
	if p.findMatchingRule(p.allowRules, toolName, input) != nil ||
		p.isAllowed(currentMode, requiredMode) {
		return AllowOutcome("allowed by policy")
	}

	// Escalation check: workspace_write → danger_full_access needs prompt
	if currentMode == PermissionWorkspaceWrite && requiredMode == PermissionDangerFull {
		reason := "escalation needed"
		if prompter != nil {
			reason = prompter.FormatEscalationReason(toolName, currentMode.asStr(), requiredMode.asStr())
		}
		return p.promptOrDeny(toolName, input, currentMode, requiredMode, reason, prompter)
	}

	// Default deny with informative message
	reason := "permission denied"
	if prompter != nil {
		reason = prompter.FormatDefaultDenied(toolName, requiredMode.asStr(), currentMode.asStr())
	}
	return DenyOutcome(reason)
}

// permissionPolicy.isAllowed implements the is allowed operation for the permissionPolicy receiver.
func (p *permissionPolicy) isAllowed(currentMode, requiredMode PermissionMode) bool {
	if currentMode == PermissionAllow {
		return true
	}
	return currentMode.modeLevel() >= requiredMode.modeLevel()
}

// permissionPolicy.requiredModeFor implements the required mode for operation for the
// permissionPolicy receiver.
func (p *permissionPolicy) requiredModeFor(toolName string) PermissionMode {
	if mode, ok := p.toolRequirements[toolName]; ok {
		return mode
	}
	canonicalName := canonicalExecutorToolName(toolName)
	if mode, ok := p.toolRequirements[canonicalName]; ok {
		return mode
	}
	return PermissionDangerFull // default requirement
}

// promptOrDeny attempts to prompt the user; falls back to deny if no prompter.
func (p *permissionPolicy) promptOrDeny(toolName, input string, currentMode, requiredMode PermissionMode, reason string, prompter PermissionPrompter) PermissionOutcome {
	request := &PermissionRequest{
		ToolName:     toolName,
		Input:        input,
		CurrentMode:  currentMode,
		RequiredMode: requiredMode,
		Reason:       reason,
	}

	if prompter == nil {
		return DenyOutcome(reason)
	}

	switch decision := prompter.Decide(request); decision {
	case PromptAllow:
		return AllowOutcome("approved by user")
	default: // PromptDeny
		reason := prompter.GetDeniedReason()
		if reason == "" {
			reason = "permission denied"
		}
		return DenyOutcome(reason)
	}
}

// findMatchingRule finds the first rule that matches the tool name and input.
func (p *permissionPolicy) findMatchingRule(rules []PermissionRule, toolName, input string) *PermissionRule {
	for i := range rules {
		if rules[i].Matches(toolName, input) {
			return &rules[i]
		}
	}
	return nil
}

// PermissionRule represents a rule like "bash(git:*)" or "read_file".
type PermissionRule struct {
	raw     string
	tool    string
	matcher RuleMatcher
}

// PermissionRule.Raw implements the raw operation for the PermissionRule receiver.
func (r *PermissionRule) Raw() string { return r.raw }

// PermissionRule.Tool implements the tool operation for the PermissionRule receiver.
func (r *PermissionRule) Tool() string { return r.tool }

// RuleMatcher defines how a rule matches input.
type RuleMatcher interface {
	Matches(subject string) bool
}

type anyMatcher struct{}

// anyMatcher.Matches implements the matches operation for the anyMatcher receiver.
func (m anyMatcher) Matches(_ string) bool { return true }

type exactMatcher struct{ value string }

// exactMatcher.Matches implements the matches operation for the exactMatcher receiver.
func (m exactMatcher) Matches(subject string) bool { return subject == m.value }

type prefixMatcher struct{ prefix string }

// prefixMatcher.Matches implements the matches operation for the prefixMatcher receiver.
func (m prefixMatcher) Matches(subject string) bool { return strings.HasPrefix(subject, m.prefix) }

// parsePermissionRule parses a rule string like "bash(git:*)" into a PermissionRule.
func parsePermissionRule(raw string) PermissionRule {
	trimmed := strings.TrimSpace(raw)
	open := findFirstUnescaped(trimmed, '(')
	close := findLastUnescaped(trimmed, ')')

	if open >= 0 && close > open && close == len(trimmed)-1 {
		toolName := trimmed[:open]
		content := unescapeRuleContent(trimmed[open+1 : close])
		return PermissionRule{
			raw:     trimmed,
			tool:    strings.TrimSpace(toolName),
			matcher: parseMatcher(content),
		}
	}

	return PermissionRule{
		raw:     trimmed,
		tool:    trimmed,
		matcher: anyMatcher{},
	}
}

// PermissionRule.Matches implements the matches operation for the PermissionRule receiver.
func (r *PermissionRule) Matches(toolName, input string) bool {
	if r.tool != toolName {
		return false
	}
	subject := extractPermissionSubject(input)
	return r.matcher.Matches(subject)
}

// parseMatcher implements the parse matcher operation.
func parseMatcher(content string) RuleMatcher {
	content = strings.TrimSpace(content)
	if content == "" || content == "*" {
		return anyMatcher{}
	}
	if prefix, ok := strings.CutSuffix(content, ":*"); ok {
		return prefixMatcher{prefix: prefix}
	}
	return exactMatcher{value: content}
}

// Helper functions for parsing rule matchers with escape support.
func unescapeRuleContent(s string) string {
	result := make([]byte, 0, len(s))
	i := 0
	for i < len(s) {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '(':
				result = append(result, '(')
				i += 2
				continue
			case ')':
				result = append(result, ')')
				i += 2
				continue
			case '\\':
				result = append(result, '\\')
				i += 2
				continue
			}
		}
		result = append(result, s[i])
		i++
	}
	return string(result)
}

// findFirstUnescaped implements the find first unescaped operation.
func findFirstUnescaped(s string, needle byte) int {
	escaped := false
	for i, c := range s {
		if c == '\\' {
			escaped = !escaped
			continue
		}
		if rune(needle) == c && !escaped {
			return i
		}
		escaped = false
	}
	return -1
}

// findLastUnescaped implements the find last unescaped operation.
func findLastUnescaped(s string, needle byte) int {
	type charPos struct {
		idx int
		ch  byte
	}
	chars := make([]charPos, 0, len(s))
	for i, c := range s {
		chars = append(chars, charPos{i, byte(c)})
	}

	for i := len(chars) - 1; i >= 0; i-- {
		if chars[i].ch != needle {
			continue
		}
		backslashes := 0
		for j := i - 1; j >= 0; j-- {
			if chars[j].ch == '\\' {
				backslashes++
			} else {
				break
			}
		}
		if backslashes%2 == 0 {
			return chars[i].idx
		}
	}
	return -1
}
