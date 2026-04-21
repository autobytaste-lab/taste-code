package git

import (
	"fmt"
	"os/exec"
	"strings"
)

// Context holds information about the current Git repository state.
type Context struct {
	RootPath   string // Absolute path to the repository root
	Branch     string // Current branch name
	Dirty      bool   // Whether there are uncommitted changes
	RemoteURL  string // Remote origin URL (if available)
	RecentCommits []CommitInfo // Last N commits
}

// CommitInfo holds metadata about a single commit.
type CommitInfo struct {
	Hash    string
	Message string
	Author  string
	Date    string
}

// DetectContext runs git commands to gather repository information.
func DetectContext() (*Context, error) {
	ctx := &Context{}

	// Get repository root
	rootOutput, err := runGit("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("not a git repository: %w", err)
	}
	ctx.RootPath = strings.TrimSpace(rootOutput)

	// Get current branch
	branchOutput, err := runGit("rev-parse", "--abbrev-ref", "HEAD")
	if err == nil {
		ctx.Branch = strings.TrimSpace(branchOutput)
	}

	// Check if working directory is dirty
	dirtyOutput, err := runGit("status", "--porcelain")
	ctx.Dirty = err == nil && len(strings.TrimSpace(dirtyOutput)) > 0

	// Get remote URL
	remoteOutput, err := runGit("remote", "get-url", "origin")
	if err == nil {
		ctx.RemoteURL = strings.TrimSpace(remoteOutput)
	}

	// Get recent commits (last 10)
	commits, _ := getRecentCommits(10)
	ctx.RecentCommits = commits

	return ctx, nil
}

// runGit executes a git command and returns its stdout.
func runGit(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(output), nil
}

// getRecentCommits returns the last N commits from git log.
func getRecentCommits(n int) ([]CommitInfo, error) {
	output, err := runGit("log", "--oneline", "-n", fmt.Sprintf("%d", n))
	if err != nil {
		return nil, err
	}

	var commits []CommitInfo
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, " ", 2)
		if len(parts) < 2 {
			continue
		}
		commits = append(commits, CommitInfo{
			Hash:    parts[0],
			Message: parts[1],
		})
	}

	return commits, nil
}
