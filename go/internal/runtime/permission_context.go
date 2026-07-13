// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// PermissionOverride / PermissionContext structs carry contextual data (tool name, input payload, hook results) for structured permission decisions during tool call authorization.
package runtime

import (
	"encoding/json"
	"strings"
)

// PermissionOverride represents a hook-provided override decision.
type PermissionOverride int

const (
	PermissionOverrideAllow PermissionOverride = iota
	PermissionOverrideDeny
	PermissionOverrideAsk
)

// PermissionOverride.String returns the string representation used for display and logging.
func (o PermissionOverride) String() string {
	switch o {
	case PermissionOverrideAllow:
		return "allow"
	case PermissionOverrideDeny:
		return "deny"
	case PermissionOverrideAsk:
		return "ask"
	default:
		return "unknown"
	}
}

// PermissionContext holds hook-provided override information.
type PermissionContext struct {
	overrideDecision *PermissionOverride
	overrideReason   string
}

// NewPermissionContext creates a new PermissionContext with optional override.
func NewPermissionContext(override *PermissionOverride, reason string) *PermissionContext {
	return &PermissionContext{
		overrideDecision: override,
		overrideReason:   reason,
	}
}

// OverrideDecision returns the hook-provided override decision, if any.
func (pc *PermissionContext) OverrideDecision() *PermissionOverride {
	if pc == nil {
		return nil
	}
	return pc.overrideDecision
}

// OverrideReason returns the hook-provided reason for the override.
func (pc *PermissionContext) OverrideReason() string {
	if pc == nil {
		return ""
	}
	return pc.overrideReason
}

// PermissionRequest holds details for a permission prompt.
type PermissionRequest struct {
	ToolName     string
	Input        string
	CurrentMode  PermissionMode
	RequiredMode PermissionMode
	Reason       string
}

// PermissionPromptDecision is the result of a permission prompt.
type PermissionPromptDecision int

const (
	PromptAllow PermissionPromptDecision = iota
	PromptDeny
)

// PermissionOutcome represents the final authorization decision.
type PermissionOutcome struct {
	Allowed bool
	Reason  string
}

// AllowOutcome returns an allowed outcome with the given reason.
func AllowOutcome(reason string) PermissionOutcome {
	return PermissionOutcome{Allowed: true, Reason: reason}
}

// DenyOutcome returns a denied outcome with the given reason.
func DenyOutcome(reason string) PermissionOutcome {
	return PermissionOutcome{Allowed: false, Reason: reason}
}

// extractPermissionSubject extracts a meaningful subject from tool input JSON.
// It looks for common field names like path, command, url, pattern, etc.
func extractPermissionSubject(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}

	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(input), &obj); err != nil {
		return input
	}

	for _, key := range []string{
		"command", "path", "file_path", "filePath",
		"notebook_path", "notebookPath", "url",
		"pattern", "code", "message",
	} {
		if val, ok := obj[key]; ok {
			if s, ok := val.(string); ok && s != "" {
				return s
			}
		}
	}

	return input
}
