// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// BranchFreshness enum (Unknown/Fresh/Stale/Diverged) and StaleBranchInfo for detecting when a feature branch has fallen behind its base, computing commits-behind/ahead metrics used by the green contract system.
package runtime

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// BranchFreshness describes how a feature branch relates to its main reference.
type BranchFreshness int

const (
	BranchFresh BranchFreshness = iota
	BranchStale
	BranchDiverged
)

type BranchFreshnessInfo struct {
	CommitsBehind uint32   `json:"commits_behind,omitempty"`
	MissingFixes  []string `json:"missing_fixes,omitempty"`
	Ahead         uint32   `json:"ahead,omitempty"`
	Behind        uint32   `json:"behind,omitempty"`
}

// StaleBranchPolicy controls how stale branches should be handled.
type StaleBranchPolicy int

const (
	AutoRebase StaleBranchPolicy = iota
	AutoMergeForward
	WarnOnly
	Block
)

type staleBranchEventKind int

const (
	staleAgainstMain staleBranchEventKind = iota
	rebaseAttempted
	mergeForwardAttempted
)

// StaleBranchAction is the result of applying a policy to branch freshness.
type StaleBranchAction int

const (
	ActionNoop StaleBranchAction = iota
	ActionWarn
	ActionBlock
	ActionRebase
	ActionMergeForward
)

type StaleBranchActionResult struct {
	Action  StaleBranchAction
	Message string
}

// CheckFreshness checks the freshness of a branch against main_ref in the repo at ".".
func CheckFreshness(branch, mainRef string) BranchFreshnessInfo {
	return checkFreshnessIn(branch, mainRef, ".")
}

// ApplyPolicy computes the action for a given freshness and policy.
func ApplyPolicy(freshness BranchFreshnessInfo, policy StaleBranchPolicy) StaleBranchActionResult {
	switch {
	case freshness.CommitsBehind == 0 && (freshness.Ahead > 0 || len(freshness.MissingFixes) == 0):
		// Fresh
		return StaleBranchActionResult{Action: ActionNoop}
	case freshness.Ahead > 0 && freshness.Behind > 0:
		// Diverged
		switch policy {
		case WarnOnly:
			return StaleBranchActionResult{
				Action: ActionWarn,
				Message: fmt.Sprintf("Branch has diverged: %d commit(s) ahead, %d commit(s) behind main. Missing fixes: %s",
					freshness.Ahead, freshness.Behind, formatMissingFixes(freshness.MissingFixes)),
			}
		case Block:
			return StaleBranchActionResult{
				Action: ActionBlock,
				Message: fmt.Sprintf("Branch has diverged (%d ahead, %d behind) and must be reconciled before proceeding. Missing fixes: %s",
					freshness.Ahead, freshness.Behind, formatMissingFixes(freshness.MissingFixes)),
			}
		case AutoRebase:
			return StaleBranchActionResult{Action: ActionRebase}
		default:
			return StaleBranchActionResult{Action: ActionMergeForward}
		}
	default:
		// Stale
		switch policy {
		case WarnOnly:
			return StaleBranchActionResult{
				Action: ActionWarn,
				Message: fmt.Sprintf("Branch is %d commit(s) behind main. Missing fixes: %s",
					freshness.CommitsBehind, formatMissingFixes(freshness.MissingFixes)),
			}
		case Block:
			return StaleBranchActionResult{
				Action: ActionBlock,
				Message: fmt.Sprintf("Branch is %d commit(s) behind main and must be updated before proceeding.",
					freshness.CommitsBehind),
			}
		case AutoRebase:
			return StaleBranchActionResult{Action: ActionRebase}
		default:
			return StaleBranchActionResult{Action: ActionMergeForward}
		}
	}
}

// checkFreshnessIn implements the check freshness in operation.
func checkFreshnessIn(branch, mainRef string, repoPath string) BranchFreshnessInfo {
	behind := revListCount(mainRef, branch, repoPath)
	ahead := revListCount(branch, mainRef, repoPath)

	if behind == 0 {
		return BranchFreshnessInfo{}
	}

	missingFixes := missingFixSubjects(mainRef, branch, repoPath)

	if ahead > 0 {
		return BranchFreshnessInfo{
			Ahead:        ahead,
			Behind:       behind,
			MissingFixes: missingFixes,
		}
	}

	return BranchFreshnessInfo{
		CommitsBehind: behind,
		MissingFixes:  missingFixes,
	}
}

// formatMissingFixes implements the format missing fixes operation.
func formatMissingFixes(fixes []string) string {
	if len(fixes) == 0 {
		return "(none)"
	}
	return strings.Join(fixes, "; ")
}

// revListCount implements the rev list count operation.
func revListCount(a, b, repoPath string) uint32 {
	cmd := exec.Command("git", "rev-list", "--count", fmt.Sprintf("%s..%s", b, a))
	cmd.Dir = filepath.Clean(repoPath)
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 32)
	return uint32(n)
}

// missingFixSubjects implements the missing fix subjects operation.
func missingFixSubjects(a, b, repoPath string) []string {
	cmd := exec.Command("git", "log", "--format=%s", fmt.Sprintf("%s..%s", b, a))
	cmd.Dir = filepath.Clean(repoPath)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var subjects []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			subjects = append(subjects, line)
		}
	}
	return subjects
}
