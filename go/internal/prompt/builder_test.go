// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package prompt

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestFileContextProviderReadsGitContext verifies the behavior covered by file context
// provider reads git context.
func TestFileContextProviderReadsGitContext(t *testing.T) {
	repo := initPromptGitRepo(t)
	writePromptFile(t, repo, "README.md", "updated\n")
	writePromptFile(t, repo, "new.txt", "new\n")

	provider := NewFileContextProvider(repo)

	branch, err := provider.GetGitBranch()
	if err != nil {
		t.Fatalf("git branch: %v", err)
	}
	if branch == "" {
		t.Fatal("expected non-empty git branch")
	}

	status, err := provider.GetGitStatus()
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	if !strings.Contains(status, "README.md") || !strings.Contains(status, "new.txt") {
		t.Fatalf("status should include modified and untracked files:\n%s", status)
	}

	info, err := provider.GetWorkspaceInfo()
	if err != nil {
		t.Fatalf("workspace info: %v", err)
	}
	for _, want := range []string{"Root directory:", repo, "Absolute workspace root:", "Path guidance:", "Every tool-call argument", "read_file.path", "shell commands such as find", filepath.Join(repo, "clients/flutter/tastecode_ui/lib/main.dart"), "Git root:", "Recent commits:", "Diff stat:", "README.md", "Recently modified files:"} {
		if !strings.Contains(info, want) {
			t.Fatalf("workspace info missing %q:\n%s", want, info)
		}
	}
}

// TestWorkspacePathGuidancePrefersGitRootForRepoRelativePaths verifies the behavior covered by
// workspace path guidance prefers git root for repo relative paths.
func TestWorkspacePathGuidancePrefersGitRootForRepoRelativePaths(t *testing.T) {
	workspace := filepath.Join(string(filepath.Separator), "repo", "clients", "flutter", "tastecode_ui")
	gitRoot := filepath.Join(string(filepath.Separator), "repo")

	info := workspacePathGuidanceForRoots(workspace, gitRoot)

	for _, want := range []string{
		"Absolute workspace root: " + workspace,
		"Absolute git root: " + gitRoot,
		"join it with the absolute git root",
		filepath.Join(gitRoot, "clients/flutter/tastecode_ui/lib/main.dart"),
	} {
		if !strings.Contains(info, want) {
			t.Fatalf("workspace guidance missing %q:\n%s", want, info)
		}
	}
	if strings.Contains(info, filepath.Join(workspace, "clients/flutter/tastecode_ui/lib/main.dart")) {
		t.Fatalf("repo-relative example should use git root, not nested workspace root:\n%s", info)
	}
}

// TestFileContextProviderFileTreeAndRecentFilesSkipNoise verifies the behavior covered by file
// context provider file tree and recent files skip noise.
func TestFileContextProviderFileTreeAndRecentFilesSkipNoise(t *testing.T) {
	root := t.TempDir()
	writePromptFile(t, root, "cmd/app.go", "package main\n")
	writePromptFile(t, root, ".git/config", "ignored\n")
	writePromptFile(t, root, "node_modules/pkg/index.js", "ignored\n")
	writePromptFile(t, root, "debug.log", "ignored\n")

	provider := NewFileContextProvider(root)
	tree, err := provider.GetFileTree("")
	if err != nil {
		t.Fatalf("file tree: %v", err)
	}
	if !strings.Contains(tree, "cmd/") || !strings.Contains(tree, "cmd/app.go") {
		t.Fatalf("tree missing workspace files:\n%s", tree)
	}
	for _, blocked := range []string{".git", "node_modules", "debug.log"} {
		if strings.Contains(tree, blocked) {
			t.Fatalf("tree should skip %s:\n%s", blocked, tree)
		}
	}

	recent, err := provider.GetRecentFiles(5)
	if err != nil {
		t.Fatalf("recent files: %v", err)
	}
	if len(recent) == 0 || recent[0] != "cmd/app.go" {
		t.Fatalf("recent files = %#v, want cmd/app.go first", recent)
	}
}

// TestPromptBuilderIncludesFileContext verifies the behavior covered by prompt builder
// includes file context.
func TestPromptBuilderIncludesFileContext(t *testing.T) {
	repo := initPromptGitRepo(t)
	writePromptFile(t, repo, "README.md", "changed\n")
	provider := NewFileContextProvider(repo)
	builder := NewPromptBuilder("base instructions", provider)

	req, err := builder.Build(nil, nil)
	if err != nil {
		t.Fatalf("build prompt: %v", err)
	}
	for _, want := range []string{"base instructions", "## Context", "Current git branch:", "Working directory status:", "Workspace context:", "Diff stat:"} {
		if !strings.Contains(req.System, want) {
			t.Fatalf("prompt missing %q:\n%s", want, req.System)
		}
	}
}

// TestFileContextProviderCachesGitCommands verifies the behavior covered by file context
// provider caches git commands.
func TestFileContextProviderCachesGitCommands(t *testing.T) {
	repo := initPromptGitRepo(t)
	provider := NewFileContextProvider(repo)
	provider.cacheTTL = time.Minute

	first, err := provider.GetGitStatus()
	if err != nil {
		t.Fatalf("first status: %v", err)
	}
	writePromptFile(t, repo, "new-after-cache.txt", "new\n")
	second, err := provider.GetGitStatus()
	if err != nil {
		t.Fatalf("second status: %v", err)
	}
	if second != first {
		t.Fatalf("expected cached status, got\nfirst=%q\nsecond=%q", first, second)
	}

	provider.cacheTTL = -time.Second
	third, err := provider.GetGitStatus()
	if err != nil {
		t.Fatalf("third status: %v", err)
	}
	if !strings.Contains(third, "new-after-cache.txt") {
		t.Fatalf("expired cache should refresh status:\n%s", third)
	}
}

// initPromptGitRepo implements the init prompt git repo operation.
func initPromptGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runPromptGit(t, dir, "init", "-b", "main")
	runPromptGit(t, dir, "config", "user.email", "prompt-test@example.com")
	runPromptGit(t, dir, "config", "user.name", "Prompt Test")
	writePromptFile(t, dir, "README.md", "initial\n")
	runPromptGit(t, dir, "add", "README.md")
	runPromptGit(t, dir, "commit", "-m", "initial")
	return dir
}

// writePromptFile implements the write prompt file operation.
func writePromptFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// runPromptGit implements the run prompt git operation.
func runPromptGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
}
