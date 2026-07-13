// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestTurnDiffSummaryIncludesCommittedChanges verifies the behavior covered by turn diff
// summary includes committed changes.
func TestTurnDiffSummaryIncludesCommittedChanges(t *testing.T) {
	ctx := context.Background()
	repo := initTempGitRepo(t)
	writeRepoFile(t, repo, "README.md", "base\n")
	gitCmd(t, repo, "add", "README.md")
	gitCmd(t, repo, "commit", "-m", "base")

	start, err := HeadRef(ctx, repo)
	if err != nil {
		t.Fatalf("HeadRef start: %v", err)
	}

	writeRepoFile(t, repo, "README.md", "base\nchanged\n")
	writeRepoFile(t, repo, "docs/spec.md", "spec\n")
	gitCmd(t, repo, "add", "README.md", "docs/spec.md")
	gitCmd(t, repo, "commit", "-m", "task")

	end, err := HeadRef(ctx, repo)
	if err != nil {
		t.Fatalf("HeadRef end: %v", err)
	}

	summary, err := TurnDiffSummary(ctx, repo, start, end)
	if err != nil {
		t.Fatalf("TurnDiffSummary: %v", err)
	}
	assertChangedPaths(t, summary.Files, []string{"README.md", "docs/spec.md"})
}

// TestTurnDiffSummaryIncludesWorkingTreeChangesAfterEndRef verifies the behavior covered by
// turn diff summary includes working tree changes after end ref.
func TestTurnDiffSummaryIncludesWorkingTreeChangesAfterEndRef(t *testing.T) {
	ctx := context.Background()
	repo := initTempGitRepo(t)
	writeRepoFile(t, repo, "README.md", "base\n")
	gitCmd(t, repo, "add", "README.md")
	gitCmd(t, repo, "commit", "-m", "base")

	start, _ := HeadRef(ctx, repo)
	writeRepoFile(t, repo, "README.md", "base\ncommitted\n")
	gitCmd(t, repo, "add", "README.md")
	gitCmd(t, repo, "commit", "-m", "task")
	end, _ := HeadRef(ctx, repo)

	writeRepoFile(t, repo, "README.md", "base\ncommitted\nworking\n")
	writeRepoFile(t, repo, "notes.txt", "untracked\n")

	summary, err := TurnDiffSummary(ctx, repo, start, end)
	if err != nil {
		t.Fatalf("TurnDiffSummary: %v", err)
	}
	assertChangedPaths(t, summary.Files, []string{"README.md", "notes.txt"})
}

// TestTurnDiffSummarySinceFiltersUnchangedPreTurnWorkingTree verifies the behavior covered by
// turn diff summary since filters unchanged pre turn working tree.
func TestTurnDiffSummarySinceFiltersUnchangedPreTurnWorkingTree(t *testing.T) {
	ctx := context.Background()
	repo := initTempGitRepo(t)
	writeRepoFile(t, repo, "README.md", "base\n")
	writeRepoFile(t, repo, "old.txt", "old\n")
	gitCmd(t, repo, "add", "README.md", "old.txt")
	gitCmd(t, repo, "commit", "-m", "base")

	writeRepoFile(t, repo, "old.txt", "old\ndirty before turn\n")
	preTurn, err := WorkingTreeSummary(ctx, repo)
	if err != nil {
		t.Fatalf("WorkingTreeSummary: %v", err)
	}
	start, _ := HeadRef(ctx, repo)

	writeRepoFile(t, repo, "latest.txt", "new this turn\n")
	end, _ := HeadRef(ctx, repo)

	summary, err := TurnDiffSummarySince(ctx, repo, start, end, preTurn)
	if err != nil {
		t.Fatalf("TurnDiffSummarySince: %v", err)
	}
	assertChangedPaths(t, summary.Files, []string{"latest.txt"})
}

// TestReviewDiffSummaryUsesDefaultBranchMergeBase verifies the behavior covered by review diff
// summary uses default branch merge base.
func TestReviewDiffSummaryUsesDefaultBranchMergeBase(t *testing.T) {
	ctx := context.Background()
	repo := initTempGitRepo(t)
	writeRepoFile(t, repo, "README.md", "base\n")
	gitCmd(t, repo, "add", "README.md")
	gitCmd(t, repo, "commit", "-m", "base")
	gitCmd(t, repo, "branch", "-M", "main")
	gitCmd(t, repo, "checkout", "-b", "feature")

	writeRepoFile(t, repo, "README.md", "base\nfeature\n")
	gitCmd(t, repo, "add", "README.md")
	gitCmd(t, repo, "commit", "-m", "feature one")
	writeRepoFile(t, repo, "docs/spec.md", "spec\n")
	gitCmd(t, repo, "add", "docs/spec.md")
	gitCmd(t, repo, "commit", "-m", "AutoByTaste spec")

	summary, err := ReviewDiffSummary(ctx, repo)
	if err != nil {
		t.Fatalf("ReviewDiffSummary: %v", err)
	}
	if summary.Baseline == "" {
		t.Fatal("ReviewDiffSummary baseline should be set")
	}
	assertChangedPaths(t, summary.Files, []string{"README.md", "docs/spec.md"})
}

// initTempGitRepo implements the init temp git repo operation.
func initTempGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, "init")
	gitCmd(t, dir, "config", "user.email", "test@example.com")
	gitCmd(t, dir, "config", "user.name", "Test User")
	return dir
}

// writeRepoFile implements the write repo file operation.
func writeRepoFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	path := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// gitCmd implements the git cmd operation.
func gitCmd(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}

// assertChangedPaths implements the assert changed paths operation.
func assertChangedPaths(t *testing.T, files []ChangedFile, want []string) {
	t.Helper()
	got := map[string]bool{}
	for _, file := range files {
		got[file.Path] = true
	}
	for _, path := range want {
		if !got[path] {
			t.Fatalf("changed files missing %q; got %#v", path, files)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("changed files got %#v, want %v", files, want)
	}
}
