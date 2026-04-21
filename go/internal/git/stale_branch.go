package git

import (
	"fmt"
	"os/exec"
	"strings"
)

// StaleBranchPolicy defines how to handle stale branches.
type StaleBranchPolicy int

const (
	StalePolicyNone    StaleBranchPolicy = iota // No action
	StalePolicyMergeForward                     // Suggest merging from base branch
	StalePolicyBlock                            // Block operations on stale branch
)

// StaleInfo holds information about a potentially stale branch.
type StaleInfo struct {
	IsStale      bool
	DaysBehind   int
	BaseBranch   string
	BaseCommit   string
	LocalCommit  string
	Policy       StaleBranchPolicy
	Message      string
}

// DetectStaleBranch checks if the current local branch is behind its remote tracking branch.
func DetectStaleBranch() (*StaleInfo, error) {
	info := &StaleInfo{Policy: StalePolicyMergeForward}

	// Get current branch name
	branchOutput, err := runGit("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("detect stale branch: %w", err)
	}
	currentBranch := strings.TrimSpace(branchOutput)

	// Check if there's a remote tracking branch
	trackOutput, err := runGit("rev-parse", "--abbrev-ref", "@{upstream}")
	if err != nil {
		// No upstream set — not stale by definition
		return info, nil
	}

	upstreamBranch := strings.TrimSpace(trackOutput)
	info.BaseBranch = upstreamBranch

	// Get the divergence count (how many commits behind/ahead)
	divergeOutput, err := runGit("rev-list", "--count", "--left-right", fmt.Sprintf("%s...%s", currentBranch, upstreamBranch))
	if err != nil {
		return info, nil // Can't determine — assume not stale
	}

	lines := strings.Split(strings.TrimSpace(divergeOutput), "\n")
	if len(lines) < 2 {
		return info, nil
	}

	behindCount := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "<") {
			countStr := strings.TrimPrefix(line, "<")
			fmt.Sscanf(countStr, "%d", &behindCount)
		}
	}

	info.IsStale = behindCount > 0
	info.DaysBehind = calculateDaysBehind(behindCount)

	if info.IsStale {
		// Get base and local commit hashes
		baseCommit, _ := runGit("rev-parse", upstreamBranch)
		localCommit, _ := runGit("rev-parse", currentBranch)
		info.BaseCommit = strings.TrimSpace(baseCommit)
		info.LocalCommit = strings.TrimSpace(localCommit)

		info.Message = fmt.Sprintf("branch %q is %d commits behind %q. Consider merging or rebasing.",
			currentBranch, behindCount, upstreamBranch)
	}

	return info, nil
}

// calculateDaysBehind estimates how many days a branch is behind based on commit count.
func calculateDaysBehind(commits int) int {
	if commits == 0 {
		return 0
	}
	// Rough estimate: assume ~5 commits per day in active development
	days := (commits + 4) / 5 // ceiling division by 5
	if days < 1 {
		days = 1
	}
	return days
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

// IsStaleWithinThreshold checks if a branch is stale beyond the given day threshold.
func IsStaleWithinThreshold(info *StaleInfo, daysThreshold int) bool {
	if info == nil || !info.IsStale {
		return false
	}
	return info.DaysBehind < daysThreshold
}
