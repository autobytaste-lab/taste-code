// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// GitContext gathers branch, upstream branch, recent commits (last 5), and staged files from the current working directory for injection into system prompts. Returns nil when not in a git repo.
package runtime

import (
	"fmt"
	"os/exec"
	"strings"
)

// GitCommitEntry represents a single commit from the git log.
type GitCommitEntry struct {
	Hash    string
	Subject string
}

// GitContext holds git-aware context gathered at startup for injection into the system prompt.
type GitContext struct {
	Branch         *string          `json:"branch,omitempty"`
	UpstreamBranch *string          `json:"upstream_branch,omitempty"`
	RecentCommits  []GitCommitEntry `json:"recent_commits,omitempty"`
	StagedFiles    []string         `json:"staged_files,omitempty"`
}

const maxRecentCommits = 5

// Detect detects the git context from the given working directory.
// Returns nil when the directory is not inside a git repository.
func (gc *GitContext) Detect(cwd string) *GitContext {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = cwd
	if err := cmd.Run(); err != nil {
		return nil
	}

	gc.Branch = readBranch(cwd)
	gc.UpstreamBranch = readUpstreamBranch(cwd)
	gc.RecentCommits = readRecentCommits(cwd)
	gc.StagedFiles = readStagedFiles(cwd)
	return gc
}

// Render produces a human-readable summary suitable for system-prompt injection.
func (gc *GitContext) Render() string {
	if gc == nil {
		return ""
	}
	var lines []string

	if gc.Branch != nil {
		lines = append(lines, "# Git context")
		lines = append(lines, fmt.Sprintf(" - Current branch: %s", *gc.Branch))
		if gc.UpstreamBranch != nil {
			lines = append(lines, fmt.Sprintf(" - Upstream: %s", *gc.UpstreamBranch))
		}
	} else if len(gc.RecentCommits) > 0 || len(gc.StagedFiles) > 0 {
		lines = append(lines, "# Git context")
	}

	if len(gc.RecentCommits) > 0 {
		lines = append(lines, "")
		lines = append(lines, "Recent commits:")
		for _, entry := range gc.RecentCommits {
			lines = append(lines, fmt.Sprintf("  %s %s", entry.Hash, entry.Subject))
		}
	}

	if len(gc.StagedFiles) > 0 {
		lines = append(lines, "")
		lines = append(lines, "Staged files:")
		for _, file := range gc.StagedFiles {
			lines = append(lines, fmt.Sprintf("  %s", file))
		}
	}

	return strings.Join(lines, "\n")
}

// readBranch implements the read branch operation.
func readBranch(cwd string) *string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" || branch == "HEAD" {
		return nil
	}
	return &branch
}

// readUpstreamBranch implements the read upstream branch operation.
func readUpstreamBranch(cwd string) *string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "@{upstream}")
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" || strings.Contains(branch, "no upstream") {
		return nil
	}
	return &branch
}

// readRecentCommits implements the read recent commits operation.
func readRecentCommits(cwd string) []GitCommitEntry {
	cmd := exec.Command("git", "--no-optional-locks", "log",
		"--oneline", "-n", fmt.Sprint(maxRecentCommits), "--no-decorate")
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var entries []GitCommitEntry
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, " ", 2)
		if len(parts) != 2 {
			continue
		}
		entries = append(entries, GitCommitEntry{
			Hash:    parts[0],
			Subject: parts[1],
		})
	}
	return entries
}

// readStagedFiles implements the read staged files operation.
func readStagedFiles(cwd string) []string {
	cmd := exec.Command("git", "--no-optional-locks", "diff", "--cached", "--name-only")
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var files []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		files = append(files, line)
	}
	return files
}
