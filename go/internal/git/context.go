// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Context / CommitEntry: gathers current branch name, last 5 commits, and staged files from git. Used for system-prompt injection so the LLM knows repository state at turn start.
package git

import (
	"os/exec"
	"strings"
)

// CommitEntry represents a single git commit from the log.
type CommitEntry struct {
	Hash    string
	Subject string
}

// Context holds Git-aware information gathered at startup for injection into the system prompt.
// Mirrors rust/crates/runtime/src/git_context.rs::GitContext.
type Context struct {
	Branch        string        // Current branch name (empty if not in a git repo)
	RecentCommits []CommitEntry // Last 5 commits
	StagedFiles   []string      // Files currently staged for commit
}

const maxRecentCommits = 5

// DetectContext detects the Git context from the current working directory.
// Returns nil when the directory is not inside a git repository.
func DetectContext() *Context {
	if !isGitRepo(".") {
		return nil
	}

	return &Context{
		Branch:        readBranch(),
		RecentCommits: readRecentCommits(),
		StagedFiles:   readStagedFiles(),
	}
}

// DetectContextAt runs git commands in the given directory.
func DetectContextAt(cwd string) *Context {
	if !isGitRepo(cwd) {
		return nil
	}

	return &Context{
		Branch:        readBranchAt(cwd),
		RecentCommits: readRecentCommitsAt(cwd),
		StagedFiles:   readStagedFilesAt(cwd),
	}
}

// Render produces a human-readable summary suitable for system-prompt injection.
func (c *Context) Render() string {
	var lines []string

	if c.Branch != "" {
		lines = append(lines, "Git branch: "+c.Branch)
	}

	if len(c.RecentCommits) > 0 {
		lines = append(lines, "")
		lines = append(lines, "Recent commits:")
		for _, entry := range c.RecentCommits {
			lines = append(lines, "  "+entry.Hash+" "+entry.Subject)
		}
	}

	if len(c.StagedFiles) > 0 {
		lines = append(lines, "")
		lines = append(lines, "Staged files:")
		for _, file := range c.StagedFiles {
			lines = append(lines, "  "+file)
		}
	}

	return strings.Join(lines, "\n")
}

// isGitRepo checks whether the given directory is inside a git repository.
func isGitRepo(cwd string) bool {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	if cwd != "" {
		cmd.Dir = cwd
	}
	output, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(output)) == "true"
}

// readBranch returns the current branch name.
func readBranch() string {
	return readBranchAt("")
}

// readBranchAt implements the read branch at operation.
func readBranchAt(cwd string) string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	if cwd != "" {
		cmd.Dir = cwd
	}
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(output))
	if branch == "" || branch == "HEAD" {
		return ""
	}
	return branch
}

// readRecentCommits returns the last N commits as a slice of CommitEntry.
func readRecentCommits() []CommitEntry {
	return readRecentCommitsAt("")
}

// readRecentCommitsAt implements the read recent commits at operation.
func readRecentCommitsAt(cwd string) []CommitEntry {
	cmd := exec.Command("git", "--no-optional-locks", "log", "--oneline", "-n",
		string(rune('0'+maxRecentCommits)), "--no-decorate")
	if cwd != "" {
		cmd.Dir = cwd
	}

	output, err := cmd.Output()
	if err != nil {
		return nil
	}

	return parseCommitOutput(string(output))
}

// readStagedFiles returns files currently staged for commit.
func readStagedFiles() []string {
	return readStagedFilesAt("")
}

// readStagedFilesAt implements the read staged files at operation.
func readStagedFilesAt(cwd string) []string {
	cmd := exec.Command("git", "--no-optional-locks", "diff", "--cached", "--name-only")
	if cwd != "" {
		cmd.Dir = cwd
	}
	output, err := cmd.Output()
	if err != nil {
		return nil
	}

	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, line)
		}
	}
	return files
}

// parseCommitOutput parses git log --oneline output into CommitEntry slices.
func parseCommitOutput(stdout string) []CommitEntry {
	var entries []CommitEntry
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		hash, subject, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		entries = append(entries, CommitEntry{
			Hash:    hash,
			Subject: subject,
		})
	}
	return entries
}
