// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Lane / GitWorkflow manages lane-based git workflows with configurable branch prefixes (default claude/). Creates, checks out, commits, and pushes lanes for task isolation across concurrent sub-agents.
package runtime

import (
	"fmt"
	"os/exec"
	"strings"
)

// Lane represents a git branch for task isolation.
type Lane struct {
	Name    string
	BaseRef string
	Created bool
}

// GitWorkflow manages lane-based git workflows.
type GitWorkflow struct {
	repoPath    string
	currentLane *Lane
	config      map[string]string // branch_prefix, auto_create_repo, etc.
}

// NewGitWorkflow creates a new git workflow manager.
func NewGitWorkflow(repoPath string) *GitWorkflow {
	return &GitWorkflow{
		repoPath: repoPath,
		config: map[string]string{
			"branch_prefix": "claude/",
		},
	}
}

// CreateLane creates a new lane (git branch) from the current HEAD.
func (gw *GitWorkflow) CreateLane(name string) (*Lane, error) {
	prefix := gw.config["branch_prefix"]
	if !strings.HasPrefix(name, prefix) {
		name = prefix + name
	}

	cmd := exec.Command("git", "checkout", "-b", name)
	cmd.Dir = gw.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("create lane %s: %w\n%s", name, err, string(output))
	}

	lane := &Lane{
		Name:    name,
		BaseRef: name,
		Created: true,
	}
	gw.currentLane = lane
	return lane, nil
}

// SwitchLane switches to an existing lane.
func (gw *GitWorkflow) SwitchLane(name string) error {
	cmd := exec.Command("git", "checkout", name)
	cmd.Dir = gw.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("switch lane %s: %w\n%s", name, err, string(output))
	}

	gw.currentLane = &Lane{Name: name, BaseRef: name}
	return nil
}

// ListLanes lists all local branches.
func (gw *GitWorkflow) ListLanes() ([]string, error) {
	cmd := exec.Command("git", "branch", "--list")
	cmd.Dir = gw.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("list lanes: %w\n%s", err, string(output))
	}

	var lanes []string
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Remove leading asterisk for current branch marker
		line = strings.TrimPrefix(line, "* ")
		lanes = append(lanes, line)
	}

	return lanes, nil
}

// CurrentLane returns the currently active lane.
func (gw *GitWorkflow) CurrentLane() *Lane {
	return gw.currentLane
}

// CommitStage stages and commits changes with an auto-generated message.
func (gw *GitWorkflow) CommitStage(message string) error {
	// Stage all changes
	cmd := exec.Command("git", "add", "-A")
	cmd.Dir = gw.repoPath
	if _, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git add: %w", err)
	}

	// Check if there are changes to commit
	statusCmd := exec.Command("git", "status", "--porcelain")
	statusCmd.Dir = gw.repoPath
	output, err := statusCmd.CombinedOutput()
	if err != nil || len(strings.TrimSpace(string(output))) == 0 {
		return nil // No changes to commit
	}

	// Commit
	commitCmd := exec.Command("git", "commit", "-m", message)
	commitCmd.Dir = gw.repoPath
	commitOut, err := commitCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git commit: %w\n%s", err, string(commitOut))
	}

	return nil
}

// Push pushes the current lane to remote.
func (gw *GitWorkflow) Push() error {
	cmd := exec.Command("git", "push", "-u", "origin", gw.currentLane.Name)
	cmd.Dir = gw.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("push lane %s: %w\n%s", gw.currentLane.Name, err, string(output))
	}

	return nil
}

// CreatePR creates a pull request from the current lane to main.
func (gw *GitWorkflow) CreatePR(title, body string) error {
	if gw.currentLane == nil {
		return fmt.Errorf("no active lane")
	}

	cmd := exec.Command(
		"gh", "pr", "create",
		"--base", "main",
		"--head", gw.currentLane.Name,
		"--title", title,
		"--body", body,
	)
	cmd.Dir = gw.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("create PR: %w\n%s", err, string(output))
	}

	return nil
}

// Status returns the current git status as a string.
func (gw *GitWorkflow) Status() (string, error) {
	cmd := exec.Command("git", "status", "--short")
	cmd.Dir = gw.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git status: %w\n%s", err, string(output))
	}

	status := string(output)
	if status == "" {
		status = "working tree clean"
	}

	return status, nil
}

// Diff returns the diff between current lane and base.
func (gw *GitWorkflow) Diff() (string, error) {
	cmd := exec.Command("git", "diff")
	cmd.Dir = gw.repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git diff: %w\n%s", err, string(output))
	}

	return string(output), nil
}
