// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Engine: lane-based git workflow operations including branch creation, checkout, commit, push, status queries, and worktree management for task isolation across concurrent lanes.
package git

import (
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// Engine manages Git workflow operations for lane-based task isolation.
type Engine struct {
	repoPath string
	mu       sync.Mutex
}

// NewEngine creates a new Git engine for the given repository path.
func NewEngine(repoPath string) *Engine {
	return &Engine{repoPath: repoPath}
}

// BranchState represents the current state of a git branch.
type BranchState struct {
	Name       string `json:"name"`
	IsCurrent  bool   `json:"is_current"`
	Remote     string `json:"remote,omitempty"`
	Ahead      int    `json:"ahead,omitempty"`
	Behind     int    `json:"behind,omitempty"`
	LastCommit string `json:"last_commit,omitempty"`
}

// GitStatus represents the working directory status.
type GitStatus struct {
	Branch    string       `json:"branch"`
	Modified  []FileChange `json:"modified,omitempty"`
	Added     []FileChange `json:"added,omitempty"`
	Deleted   []FileChange `json:"deleted,omitempty"`
	Untracked []string     `json:"untracked,omitempty"`
}

// FileChange represents a single file modification.
type FileChange struct {
	Path   string `json:"path"`
	Status string `json:"status"` // "M", "A", "D"
}

// PRInfo holds information about a pull request.
type PRInfo struct {
	Number     int    `json:"number"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	State      string `json:"state"` // "open", "closed", "merged"
	BaseBranch string `json:"base_branch"`
	HeadBranch string `json:"head_branch"`
}

// CreateBranch creates a new branch from the current HEAD or specified base.
func (e *Engine) CreateBranch(name, baseBranch string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	args := []string{"checkout", "-b", name}
	if baseBranch != "" {
		args = append(args, baseBranch)
	}

	cmd := exec.Command("git", args...)
	cmd.Dir = e.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("create branch %s: %w — %s", name, err, string(output))
	}

	return nil
}

// SwitchBranch switches to the specified branch.
func (e *Engine) SwitchBranch(name string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	cmd := exec.Command("git", "checkout", name)
	cmd.Dir = e.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("switch to branch %s: %w — %s", name, err, string(output))
	}

	return nil
}

// GetCurrentBranch returns the current branch name.
func (e *Engine) GetCurrentBranch() (string, error) {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = e.repoPath
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("get current branch: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

// GetBranches lists all local branches with their state.
func (e *Engine) GetBranches() ([]BranchState, error) {
	cmd := exec.Command("git", "branch", "-v")
	cmd.Dir = e.repoPath
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list branches: %w", err)
	}

	var branches []BranchState
	currentBranch, _ := e.GetCurrentBranch()

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		isCurrent := strings.HasPrefix(line, "* ")
		name := strings.TrimPrefix(line, "* ")
		name = strings.TrimPrefix(name, "  ")

		parts := strings.SplitN(name, " ", 2)
		branchName := parts[0]
		lastCommit := ""
		if len(parts) > 1 {
			lastCommit = parts[1]
		}

		branches = append(branches, BranchState{
			Name:       branchName,
			IsCurrent:  isCurrent || branchName == currentBranch,
			LastCommit: lastCommit,
		})
	}

	return branches, nil
}

// GetStatus returns the working directory status.
func (e *Engine) GetStatus() (*GitStatus, error) {
	status := &GitStatus{}

	// Get branch
	branchCmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	branchCmd.Dir = e.repoPath
	output, err := branchCmd.Output()
	if err == nil {
		status.Branch = strings.TrimSpace(string(output))
	}

	// Get modified files
	modCmd := exec.Command("git", "status", "--porcelain", "-m")
	modCmd.Dir = e.repoPath
	output, err = modCmd.Output()
	if err == nil {
		lines := strings.Split(strings.TrimSpace(string(output)), "\n")
		for _, line := range lines {
			if len(line) < 4 {
				continue
			}

			changeStatus := line[0:2]
			filePath := strings.TrimSpace(line[3:])

			fc := FileChange{Path: filePath, Status: changeStatus}

			switch {
			case strings.Contains(changeStatus, "M"):
				status.Modified = append(status.Modified, fc)
			case strings.Contains(changeStatus, "A") || strings.Contains(changeStatus, "?"):
				if !strings.Contains(changeStatus, "?") {
					status.Added = append(status.Added, fc)
				} else {
					status.Untracked = append(status.Untracked, filePath)
				}
			case strings.Contains(changeStatus, "D"):
				status.Deleted = append(status.Deleted, fc)
			}
		}
	}

	return status, nil
}

// Commit stages all changes and creates a commit with the given message.
func (e *Engine) Commit(message string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Stage all changes
	stageCmd := exec.Command("git", "add", "-A")
	stageCmd.Dir = e.repoPath
	if _, err := stageCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("stage changes: %w", err)
	}

	// Commit
	commitCmd := exec.Command("git", "commit", "-m", message)
	commitCmd.Dir = e.repoPath
	output, err := commitCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("commit: %w — %s", err, string(output))
	}

	return nil
}

// Push pushes the current branch to its upstream.
func (e *Engine) Push() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	cmd := exec.Command("git", "push", "-u", "origin", "--set-upstream")
	cmd.Dir = e.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("push: %w — %s", err, string(output))
	}

	return nil
}

// CreatePR creates a pull request from the current branch to the base branch.
func (e *Engine) CreatePR(title, baseBranch string) (*PRInfo, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	headBranch, err := e.GetCurrentBranch()
	if err != nil {
		return nil, fmt.Errorf("get head branch: %w", err)
	}

	cmd := exec.Command("gh", "pr", "create",
		"--title", title,
		"--base", baseBranch,
		"--head", headBranch,
	)
	cmd.Dir = e.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("create PR: %w — %s", err, string(output))
	}

	prInfo := &PRInfo{
		HeadBranch: headBranch,
		BaseBranch: baseBranch,
		Title:      title,
		State:      "open",
		URL:        strings.TrimSpace(strconv.Itoa(bytes.LastIndexByte(output, '\n'))),
	}

	return prInfo, nil
}

// Merge merges the specified branch into the current branch.
func (e *Engine) Merge(branch string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	cmd := exec.Command("git", "merge", "--no-ff", "-m", fmt.Sprintf("Merge %s", branch))
	cmd.Dir = e.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("merge %s: %w — %s", branch, err, string(output))
	}

	return nil
}

// Revert reverts the last commit.
func (e *Engine) Revert(message string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	cmd := exec.Command("git", "revert", "HEAD", "--no-edit")
	cmd.Dir = e.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("revert: %w — %s", err, string(output))
	}

	if message != "" {
		// Amend the revert commit message
		amendCmd := exec.Command("git", "commit", "--amend", "-m", message)
		amendCmd.Dir = e.repoPath
		_, _ = amendCmd.CombinedOutput()
	}

	return nil
}

// Log returns recent commits.
func (e *Engine) Log(limit int) ([]string, error) {
	cmd := exec.Command("git", "log", fmt.Sprintf("--max-count=%d", limit), "--oneline")
	cmd.Dir = e.repoPath
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("get log: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var result []string
	for _, line := range lines {
		if line != "" {
			result = append(result, line)
		}
	}

	return result, nil
}

// Diff returns the diff between two refs.
func (e *Engine) Diff(from, to string) (string, error) {
	cmd := exec.Command("git", "diff", from, to)
	cmd.Dir = e.repoPath
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("diff %s..%s: %w", from, to, err)
	}

	return string(output), nil
}

// IsClean checks if the working directory has uncommitted changes.
func (e *Engine) IsClean() bool {
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = e.repoPath
	output, err := cmd.Output()
	if err != nil {
		return false
	}

	return len(bytes.TrimSpace(output)) == 0
}
