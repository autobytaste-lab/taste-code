// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// BranchFreshness enum (Unknown/Fresh/Stale/Diverged) and StaleBranchInfo: determines if a feature branch has fallen behind its base, computing commits-behind/ahead and missing fix subjects.
package git

import (
	"fmt"
	"os/exec"
	"strings"
)

// BranchFreshness represents the freshness state of a branch relative to its base.
type BranchFreshness int

const (
	FreshnessUnknown BranchFreshness = iota
	FreshnessFresh
	FreshnessStale
	FreshnessDiverged
)

// StaleBranchInfo holds detailed information about a stale or diverged branch.
type StaleBranchInfo struct {
	BranchName    string
	BaseBranch    string // base branch name (e.g., origin/main)
	Freshness     BranchFreshness
	CommitsBehind int               // commits behind base branch
	CommitsAhead  int               // commits ahead of base branch (only for Diverged)
	MissingFixes  []string          // commit subjects from base that aren't in this branch
	BaseCommit    string            // base branch commit hash
	LocalCommit   string            // current local commit hash
	Policy        StaleBranchPolicy // policy to apply when stale
	Message       string            // human-readable status message
}

// StaleBranchPolicy defines how to handle stale branches.
type StaleBranchPolicy int

const (
	StalePolicyNone             StaleBranchPolicy = iota // No action
	StalePolicyWarnOnly                                  // Warn but allow proceeding
	StalePolicyBlock                                     // Block operations on stale branch
	StalePolicyAutoRebase                                // Auto-rebase onto base branch
	StalePolicyAutoMergeForward                          // Auto-merge base into current branch
)

// StaleBranchAction represents the action to take based on policy evaluation.
type StaleBranchAction int

const (
	ActionNoop StaleBranchAction = iota
	ActionWarn
	ActionBlock
	ActionRebase
	ActionMergeForward
)

// formatMissingFixes implements the format missing fixes operation.
func formatMissingFixes(fixes []string) string {
	if len(fixes) == 0 {
		return "(none)"
	}
	return strings.Join(fixes, "; ")
}

// CheckFreshness checks if a branch is stale or diverged relative to the main ref.
func CheckFreshness(branch, mainRef string) *StaleBranchInfo {
	return checkFreshnessIn(branch, mainRef, ".")
}

// CheckFreshnessIn checks freshness within a specific repository path.
func checkFreshnessIn(branch, mainRef, repoPath string) *StaleBranchInfo {
	behind := revListCount(mainRef, branch, repoPath)
	ahead := revListCount(branch, mainRef, repoPath)

	if behind == 0 {
		return &StaleBranchInfo{
			BranchName: branch,
			Freshness:  FreshnessFresh,
		}
	}

	info := &StaleBranchInfo{
		BranchName:    branch,
		CommitsBehind: behind,
		MissingFixes:  missingFixSubjects(mainRef, branch, repoPath),
	}

	if ahead > 0 {
		info.Freshness = FreshnessDiverged
		info.CommitsAhead = ahead
		return info
	}

	info.Freshness = FreshnessStale
	return info
}

// ApplyPolicy evaluates the freshness against a policy and returns the action to take.
func ApplyPolicy(freshness *StaleBranchInfo, policy StaleBranchPolicy) (StaleBranchAction, string) {
	if freshness == nil || freshness.Freshness == FreshnessFresh {
		return ActionNoop, ""
	}

	msg := staleMessage(freshness, policy)
	switch policy {
	case StalePolicyWarnOnly:
		return ActionWarn, msg
	case StalePolicyBlock:
		return ActionBlock, msg
	case StalePolicyAutoRebase:
		return ActionRebase, fmt.Sprintf("Branch %q is stale — rebasing onto base", freshness.BranchName)
	case StalePolicyAutoMergeForward:
		return ActionMergeForward, fmt.Sprintf("Branch %q is stale — merging base into current branch", freshness.BranchName)
	default:
		return ActionNoop, ""
	}
}

// staleMessage implements the stale message operation.
func staleMessage(info *StaleBranchInfo, policy StaleBranchPolicy) string {
	switch info.Freshness {
	case FreshnessStale:
		switch policy {
		case StalePolicyWarnOnly:
			return fmt.Sprintf("Branch %q is %d commit(s) behind base. Missing fixes: %s",
				info.BranchName, info.CommitsBehind, formatMissingFixes(info.MissingFixes))
		case StalePolicyBlock:
			return fmt.Sprintf("Branch %q is %d commit(s) behind base and must be updated before proceeding.",
				info.BranchName, info.CommitsBehind)
		default:
			return ""
		}
	case FreshnessDiverged:
		switch policy {
		case StalePolicyWarnOnly:
			return fmt.Sprintf("Branch %q has diverged: %d commit(s) ahead, %d commit(s) behind base. Missing fixes: %s",
				info.BranchName, info.CommitsAhead, info.CommitsBehind, formatMissingFixes(info.MissingFixes))
		case StalePolicyBlock:
			return fmt.Sprintf("Branch %q has diverged (%d ahead, %d behind) and must be reconciled before proceeding. Missing fixes: %s",
				info.BranchName, info.CommitsAhead, info.CommitsBehind, formatMissingFixes(info.MissingFixes))
		default:
			return ""
		}
	case FreshnessFresh:
		return ""
	default:
		return "Unknown branch state"
	}
}

// DetectStaleBranch checks if the current local branch is behind its remote tracking branch.
func DetectStaleBranch() (*StaleBranchInfo, error) {
	branchOutput, err := gitExec("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("detect stale branch: %w", err)
	}
	currentBranch := strings.TrimSpace(branchOutput)

	trackOutput, err := gitExec("rev-parse", "--abbrev-ref", "@{upstream}")
	if err != nil {
		// No upstream set — can't determine freshness
		return &StaleBranchInfo{
			BranchName: currentBranch,
			Freshness:  FreshnessUnknown,
		}, nil
	}

	upstreamBranch := strings.TrimSpace(trackOutput)

	divergeOutput, err := gitExec("rev-list", "--count", "--left-right", fmt.Sprintf("%s...%s", currentBranch, upstreamBranch))
	if err != nil {
		return &StaleBranchInfo{
			BranchName: currentBranch,
			Freshness:  FreshnessUnknown,
		}, nil
	}

	lines := strings.Split(strings.TrimSpace(divergeOutput), "\n")
	if len(lines) < 2 {
		return &StaleBranchInfo{
			BranchName: currentBranch,
			Freshness:  FreshnessUnknown,
		}, nil
	}

	behindCount := 0
	aheadCount := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "<") {
			countStr := strings.TrimPrefix(line, "<")
			fmt.Sscanf(countStr, "%d", &behindCount)
		} else if strings.HasPrefix(line, ">") {
			countStr := strings.TrimPrefix(line, ">")
			fmt.Sscanf(countStr, "%d", &aheadCount)
		}
	}

	info := &StaleBranchInfo{
		BranchName:    currentBranch,
		BaseBranch:    upstreamBranch,
		CommitsBehind: behindCount,
		CommitsAhead:  aheadCount,
		Policy:        StalePolicyAutoMergeForward,
	}

	if behindCount == 0 && aheadCount == 0 {
		info.Freshness = FreshnessFresh
		return info, nil
	}

	if aheadCount > 0 {
		info.Freshness = FreshnessDiverged
		baseCommit, _ := gitExec("rev-parse", upstreamBranch)
		localCommit, _ := gitExec("rev-parse", currentBranch)
		info.BaseCommit = strings.TrimSpace(baseCommit)
		info.LocalCommit = strings.TrimSpace(localCommit)
		info.Message = fmt.Sprintf("branch %q has diverged: %d ahead, %d behind %q.",
			currentBranch, aheadCount, behindCount, upstreamBranch)
	} else {
		info.Freshness = FreshnessStale
		baseCommit, _ := gitExec("rev-parse", upstreamBranch)
		localCommit, _ := gitExec("rev-parse", currentBranch)
		info.BaseCommit = strings.TrimSpace(baseCommit)
		info.LocalCommit = strings.TrimSpace(localCommit)
		info.Message = fmt.Sprintf("branch %q is %d commits behind %q. Consider merging or rebasing.",
			currentBranch, behindCount, upstreamBranch)
	}

	return info, nil
}

// FetchRemote updates local tracking branches from the remote.
func FetchRemote() error {
	cmd := exec.Command("git", "fetch", "--all")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("fetch remote: %w (output: %s)", err, string(output))
	}
	return nil
}

// MergeForward merges the base branch into the current branch.
func MergeForward(baseBranch string) error {
	cmd := exec.Command("git", "merge", baseBranch)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("merge forward: %w (output: %s)", err, string(output))
	}
	return nil
}

// RebaseOnto rebases the current branch onto the specified ref.
func RebaseOnto(ref string) error {
	cmd := exec.Command("git", "rebase", ref)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("rebase: %w (output: %s)", err, string(output))
	}
	return nil
}

// IsStaleWithinThreshold checks if a branch is stale beyond the given day threshold.
func IsStaleWithinThreshold(info *StaleBranchInfo, daysThreshold int) bool {
	if info == nil || !info.IsStale() {
		return false
	}
	return info.DaysBehind() < daysThreshold
}

// IsStale returns true if the branch is stale or diverged.
func (i *StaleBranchInfo) IsStale() bool {
	return i.Freshness == FreshnessStale || i.Freshness == FreshnessDiverged
}

// DaysBehind estimates how many days a branch is behind based on commit count.
func (i *StaleBranchInfo) DaysBehind() int {
	commits := i.CommitsBehind
	if commits <= 0 {
		return 0
	}
	// Rough estimate: assume ~5 commits per day in active development
	days := (commits + 4) / 5 // ceiling division by 5
	if days < 1 {
		days = 1
	}
	return days
}

// revListCount implements the rev list count operation.
func revListCount(a, b, repoPath string) int {
	output, err := gitExecIn(repoPath, "rev-list", "--count", fmt.Sprintf("%s..%s", b, a))
	if err != nil {
		return 0
	}
	countStr := strings.TrimSpace(output)
	var count int
	fmt.Sscanf(countStr, "%d", &count)
	return count
}

// missingFixSubjects implements the missing fix subjects operation.
func missingFixSubjects(a, b, repoPath string) []string {
	output, err := gitExecIn(repoPath, "log", "--format=%s", fmt.Sprintf("%s..%s", b, a))
	if err != nil {
		return nil
	}
	var subjects []string
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			subjects = append(subjects, line)
		}
	}
	return subjects
}

// gitExec implements the git exec operation.
func gitExec(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w (output: %s)", strings.Join(args, " "), err, string(output))
	}
	return string(output), nil
}

// gitExecIn implements the git exec in operation.
func gitExecIn(repoPath string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w (output: %s)", strings.Join(args, " "), err, string(output))
	}
	return string(output), nil
}
