// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// BaseCommitState compares worktree HEAD against expected base commit to detect if a lane's working branch has diverged from its intended starting point, triggering stale-branch recovery.
package runtime

import (
	"os/exec"
	"path/filepath"
	"strings"
)

// BaseCommitState represents the outcome of comparing worktree HEAD against expected base.
type BaseCommitState int

const (
	BaseMatches BaseCommitState = iota
	BaseDiverged
	BaseNoExpectedBase
	BaseNotAGitRepo
)

// BaseCommitState.String returns the string representation used for display and logging.
func (s BaseCommitState) String() string {
	switch s {
	case BaseMatches:
		return "matches"
	case BaseDiverged:
		return "diverged"
	case BaseNoExpectedBase:
		return "no_expected_base"
	case BaseNotAGitRepo:
		return "not_a_git_repo"
	default:
		return "unknown_state"
	}
}

// BaseCommitSource indicates where the expected base commit originated.
type BaseCommitSource struct {
	Type  string // "flag" or "file"
	Value string
}

// NewBaseCommitSourceFlag constructs and returns base commit source flag.
func NewBaseCommitSourceFlag(value string) *BaseCommitSource {
	return &BaseCommitSource{Type: "flag", Value: value}
}

// NewBaseCommitSourceFile constructs and returns base commit source file.
func NewBaseCommitSourceFile(value string) *BaseCommitSource {
	return &BaseCommitSource{Type: "file", Value: value}
}

// ReadClawBaseFile reads the .tastecode-base file from the given directory and returns
// the trimmed commit hash, or nil when the file is absent or empty.
func ReadClawBaseFile(cwd string) *string {
	path := filepath.Join(cwd, ".tastecode-base")
	content, err := readFile(path)
	if err != nil || strings.TrimSpace(content) == "" {
		return nil
	}
	val := strings.TrimSpace(content)
	return &val
}

// ResolveExpectedBase resolves the expected base commit: prefer flag value,
// fall back to reading .tastecode-base from cwd.
func ResolveExpectedBase(flagValue *string, cwd string) *BaseCommitSource {
	if flagValue != nil && strings.TrimSpace(*flagValue) != "" {
		return NewBaseCommitSourceFlag(strings.TrimSpace(*flagValue))
	}
	if fileVal := ReadClawBaseFile(cwd); fileVal != nil {
		return NewBaseCommitSourceFile(*fileVal)
	}
	return nil
}

// CheckBaseCommit verifies that the worktree HEAD matches expectedBase.
func CheckBaseCommit(cwd string, expectedBase *BaseCommitSource) BaseCommitState {
	if expectedBase == nil {
		return BaseNoExpectedBase
	}

	expectedRaw := expectedBase.Value
	headSHA := resolveHeadSHA(cwd)
	if headSHA == "" {
		return BaseNotAGitRepo
	}

	expectedSHA := resolveRev(cwd, expectedRaw)
	if expectedSHA == "" {
		// Best-effort fallback: compare raw strings
		if strings.HasPrefix(headSHA, expectedRaw) || strings.HasPrefix(expectedRaw, headSHA) {
			return BaseMatches
		}
		return BaseDiverged
	}

	if headSHA == expectedSHA {
		return BaseMatches
	}
	return BaseDiverged
}

// FormatStaleBaseWarning returns a human-readable warning when the base commit has diverged.
func FormatStaleBaseWarning(state BaseCommitState) string {
	switch state {
	case BaseDiverged:
		return "warning: worktree HEAD does not match expected base commit. Session may run against a stale codebase."
	case BaseNotAGitRepo:
		return "warning: stale-base check skipped — not inside a git repository."
	default:
		return ""
	}
}

// resolveHeadSHA implements the resolve head sha operation.
func resolveHeadSHA(cwd string) string {
	return resolveRev(cwd, "HEAD")
}

// resolveRev implements the resolve rev operation.
func resolveRev(cwd, rev string) string {
	output, err := exec.Command("git", "rev-parse", rev).CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) == "" {
		return ""
	}
	return strings.TrimSpace(string(output))
}

// readFile is a helper to read file contents (extracted for testability).
func readFile(path string) (string, error) {
	data, err := exec.Command("cat", path).CombinedOutput()
	if err != nil {
		return "", err
	}
	return string(data), nil
}
