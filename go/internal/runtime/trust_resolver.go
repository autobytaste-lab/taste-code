// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// TrustPromptCues detect trust prompts in terminal output (e.g., 'Are you sure?', 'y/N'). TrustPolicy defines how trust decisions are handled (auto-accept, prompt-user, deny). Used during worker boot sequences.
package runtime

import (
	"path/filepath"
	"strings"
)

// TrustPromptCues are the text patterns that indicate a trust prompt.
var TrustPromptCues = []string{
	"do you trust the files in this folder",
	"trust the files in this folder",
	"trust this folder",
	"allow and continue",
	"yes, proceed",
}

// TrustPolicy defines how trust decisions are handled.
type TrustPolicy int

const (
	TrustAutoTrust       TrustPolicy = iota // Auto-trust allowlisted paths
	TrustRequireApproval                    // Require manual approval
	TrustDeny                               // Explicitly deny
)

// TrustPolicy.String returns the string representation used for display and logging.
func (p TrustPolicy) String() string {
	switch p {
	case TrustAutoTrust:
		return "auto_trust"
	case TrustRequireApproval:
		return "require_approval"
	case TrustDeny:
		return "deny"
	default:
		return "unknown_policy"
	}
}

// TrustEvent represents a trust-related event.
type TrustEvent struct {
	Type   string // "trust_required", "trust_resolved", "trust_denied"
	CWD    string
	Policy TrustPolicy // Only for resolved events
	Reason string      // Only for denied events
}

// TrustConfig holds allowlisted and denied paths.
type TrustConfig struct {
	Allowlisted []string
	Denied      []string
}

// NewTrustConfig constructs and returns trust config.
func NewTrustConfig() *TrustConfig {
	return &TrustConfig{}
}

// TrustConfig.Allowlist implements the allowlist operation for the TrustConfig receiver.
func (c *TrustConfig) Allowlist(path string) *TrustConfig {
	c.Allowlisted = append(c.Allowlisted, path)
	return c
}

// TrustConfig.Deny implements the deny operation for the TrustConfig receiver.
func (c *TrustConfig) Deny(path string) *TrustConfig {
	c.Denied = append(c.Denied, path)
	return c
}

// TrustDecision is the result of resolving trust for a given CWD.
type TrustDecision struct {
	Required bool        // false means no trust prompt detected
	Policy   TrustPolicy // Only set when Required is true
	Events   []TrustEvent
}

// TrustResolver handles trust prompt detection and resolution.
type TrustResolver struct {
	config *TrustConfig
}

// NewTrustResolver constructs and returns trust resolver.
func NewTrustResolver(config *TrustConfig) *TrustResolver {
	return &TrustResolver{config: config}
}

// Resolve checks if a trust prompt is detected in the screen text and returns
// the appropriate decision based on the configuration.
func (r *TrustResolver) Resolve(cwd, screenText string) TrustDecision {
	if !DetectTrustPrompt(screenText) {
		return TrustDecision{}
	}

	events := []TrustEvent{{Type: "trust_required", CWD: cwd}}

	// Check denied paths first (deny takes precedence over allowlist)
	for _, root := range r.config.Denied {
		if pathMatches(cwd, root) {
			reason := "cwd matches denied trust root: " + root
			events = append(events, TrustEvent{
				Type:   "trust_denied",
				CWD:    cwd,
				Reason: reason,
			})
			return TrustDecision{
				Required: true,
				Policy:   TrustDeny,
				Events:   events,
			}
		}
	}

	// Check allowlisted paths
	for _, root := range r.config.Allowlisted {
		if pathMatches(cwd, root) {
			events = append(events, TrustEvent{
				Type:   "trust_resolved",
				CWD:    cwd,
				Policy: TrustAutoTrust,
			})
			return TrustDecision{
				Required: true,
				Policy:   TrustAutoTrust,
				Events:   events,
			}
		}
	}

	// No match — require approval
	return TrustDecision{
		Required: true,
		Policy:   TrustRequireApproval,
		Events:   events,
	}
}

// Trusts returns whether the given CWD is auto-trusted.
func (r *TrustResolver) Trusts(cwd string) bool {
	for _, root := range r.config.Denied {
		if pathMatches(cwd, root) {
			return false
		}
	}
	for _, root := range r.config.Allowlisted {
		if pathMatches(cwd, root) {
			return true
		}
	}
	return false
}

// DetectTrustPrompt checks if the screen text contains a trust prompt.
func DetectTrustPrompt(screenText string) bool {
	lowered := strings.ToLower(screenText)
	for _, cue := range TrustPromptCues {
		if strings.Contains(lowered, cue) {
			return true
		}
	}
	return false
}

// PathMatchesTrustedRoot checks if cwd matches a trusted root path.
func PathMatchesTrustedRoot(cwd, trustedRoot string) bool {
	return pathMatches(cwd, normalizePath(trustedRoot))
}

// pathMatches implements the path matches operation.
func pathMatches(candidate, root string) bool {
	candidate = normalizePath(candidate)
	root = normalizePath(root)
	return candidate == root || strings.HasPrefix(candidate, root+string(filepath.Separator)) || strings.HasPrefix(candidate, root+"/")
}

// normalizePath implements the normalize path operation.
func normalizePath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	// Try canonicalization (resolves symlinks)
	canonical, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return abs
	}
	return canonical
}
