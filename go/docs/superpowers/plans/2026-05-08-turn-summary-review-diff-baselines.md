# Turn Summary Review Diff Baselines Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make right-sidebar Review diff compare against the default branch while Turn summary reports files changed between the git hash at turn start and turn end.

**Architecture:** Add a reusable `internal/git` diff summary helper that owns git baseline resolution and changed-file parsing. Wire the helper into `internal/webui/server.go` for branch Review diffs and into `internal/tui/bubble_repl.go` for per-turn git snapshots, while preserving current tool-derived changed-file fallback.

**Tech Stack:** Go, standard library `os/exec`, temporary git repositories in tests, existing Bubble Tea TUI, existing Web UI HTTP handlers.

---

## File Structure

- Create `internal/git/diff_summary.go`: git diff summary types and functions for `HEAD`, default branch resolution, merge-base review baseline, changed files, numstat, untracked files, and turn/review summaries.
- Create `internal/git/diff_summary_test.go`: temporary git repository tests for turn and review diff behavior.
- Modify `internal/tui/bubble_repl.go`: capture turn start/end refs, attach git-derived changed files to the assistant summary, and fall back to existing tool-derived summaries.
- Modify `internal/tui/bubble_repl_test.go`: tests for git-derived turn summary behavior in the TUI model.
- Modify `internal/tui/turn_summary.go`: allow non-TUI summary rendering to accept injected changed files while preserving current tool extraction fallback.
- Create `internal/tui/turn_summary_test.go`: unit tests for injected changed files and fallback behavior.
- Modify `internal/webui/server.go`: use branch review diff helper in `/api/diff` and branch-baseline stats in `/api/git/status`.
- Modify `internal/webui/server_test.go`: tests for web diff/status behavior against a temporary branch repository.

---

### Task 1: Add reusable git diff summary helper

**Files:**
- Create: `internal/git/diff_summary.go`
- Test: `internal/git/diff_summary_test.go`

- [ ] **Step 1: Write failing helper tests for committed turn changes**

Create `internal/git/diff_summary_test.go` with this initial test scaffolding:

```go
package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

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

func initTempGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, "init")
	gitCmd(t, dir, "config", "user.email", "test@example.com")
	gitCmd(t, dir, "config", "user.name", "Test User")
	return dir
}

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
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/git -run 'TestTurnDiffSummary|TestReviewDiffSummary' -count=1
```

Expected: FAIL because `HeadRef`, `TurnDiffSummary`, `ReviewDiffSummary`, and `ChangedFile` are undefined.

- [ ] **Step 3: Implement helper types and git command wrapper**

Create `internal/git/diff_summary.go`:

```go
package git

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ChangedFile struct {
	Path    string
	OldPath string
	Status  string
	Added   int
	Removed int
}

type DiffSummary struct {
	RepoRoot      string
	BaseRef       string
	HeadRef       string
	Baseline      string
	DefaultBranch string
	Files         []ChangedFile
	Warning       string
}

func HeadRef(ctx context.Context, cwd string) (string, error) {
	out, err := gitOutputAt(ctx, cwd, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func RepoRoot(ctx context.Context, cwd string) (string, error) {
	out, err := gitOutputAt(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(out)), nil
}

func gitOutputAt(ctx context.Context, cwd string, args ...string) (string, error) {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return "", fmt.Errorf("workspace cwd is not configured")
	}
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "git", args...)
	cmd.Dir = cwd
	data, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(data))
	if runCtx.Err() == context.DeadlineExceeded {
		return text, fmt.Errorf("git %s timed out", strings.Join(args, " "))
	}
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("%s", text)
		}
		return text, err
	}
	return text, nil
}
```

- [ ] **Step 4: Implement changed-file parsing and merge/dedupe**

Append to `internal/git/diff_summary.go`:

```go
func parseNameStatus(output string) []ChangedFile {
	var files []ChangedFile
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		status := strings.TrimSpace(parts[0])
		file := ChangedFile{Status: normalizeStatus(status)}
		if strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C") {
			if len(parts) >= 3 {
				file.OldPath = strings.TrimSpace(parts[1])
				file.Path = strings.TrimSpace(parts[2])
			}
		} else {
			file.Path = strings.TrimSpace(parts[len(parts)-1])
		}
		if file.Path != "" {
			files = append(files, file)
		}
	}
	return files
}

func parseNumstat(output string) []ChangedFile {
	var files []ChangedFile
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		path := strings.TrimSpace(parts[len(parts)-1])
		if strings.Contains(path, " => ") && strings.HasPrefix(path, "{") {
			path = normalizeBraceRenamePath(path)
		}
		added, _ := strconv.Atoi(parts[0])
		removed, _ := strconv.Atoi(parts[1])
		if path != "" {
			files = append(files, ChangedFile{Path: path, Added: added, Removed: removed})
		}
	}
	return files
}

func normalizeStatus(status string) string {
	if status == "" {
		return "modified"
	}
	switch status[0] {
	case 'A':
		return "added"
	case 'D':
		return "deleted"
	case 'R':
		return "renamed"
	case 'C':
		return "copied"
	case 'T':
		return "type_changed"
	case 'U':
		return "unmerged"
	case '?':
		return "untracked"
	default:
		return "modified"
	}
}

func normalizeBraceRenamePath(path string) string {
	if idx := strings.LastIndex(path, " => "); idx >= 0 {
		path = path[idx+4:]
	}
	path = strings.Trim(path, "{} ")
	return path
}

func mergeChangedFiles(groups ...[]ChangedFile) []ChangedFile {
	merged := map[string]ChangedFile{}
	for _, group := range groups {
		for _, file := range group {
			file.Path = strings.TrimSpace(filepath.ToSlash(file.Path))
			file.OldPath = strings.TrimSpace(filepath.ToSlash(file.OldPath))
			if file.Path == "" {
				continue
			}
			current := merged[file.Path]
			if current.Path == "" {
				current = file
			} else {
				current.Added += file.Added
				current.Removed += file.Removed
				if current.Status == "" || current.Status == "modified" {
					current.Status = file.Status
				}
				if current.OldPath == "" {
					current.OldPath = file.OldPath
				}
			}
			merged[file.Path] = current
		}
	}
	out := make([]ChangedFile, 0, len(merged))
	for _, file := range merged {
		out = append(out, file)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
```

- [ ] **Step 5: Implement turn summary diff**

Append to `internal/git/diff_summary.go`:

```go
func TurnDiffSummary(ctx context.Context, cwd, startRef, endRef string) (DiffSummary, error) {
	root, err := RepoRoot(ctx, cwd)
	if err != nil {
		return DiffSummary{}, err
	}
	startRef = strings.TrimSpace(startRef)
	endRef = strings.TrimSpace(endRef)
	if startRef == "" || endRef == "" {
		return DiffSummary{}, fmt.Errorf("turn diff requires start and end refs")
	}

	committedNames, err := gitOutputAt(ctx, root, "diff", "--name-status", startRef, endRef, "--")
	if err != nil {
		return DiffSummary{}, err
	}
	committedStats := gitOutputStringAt(ctx, root, "diff", "--numstat", startRef, endRef, "--")
	unstagedNames := gitOutputStringAt(ctx, root, "diff", "--name-status", endRef, "--")
	unstagedStats := gitOutputStringAt(ctx, root, "diff", "--numstat", endRef, "--")
	stagedNames := gitOutputStringAt(ctx, root, "diff", "--cached", "--name-status", endRef, "--")
	stagedStats := gitOutputStringAt(ctx, root, "diff", "--cached", "--numstat", endRef, "--")
	untracked := untrackedChangedFiles(ctx, root)

	files := mergeChangedFiles(
		mergeChangedFiles(parseNameStatus(committedNames), parseNumstat(committedStats)),
		mergeChangedFiles(parseNameStatus(unstagedNames), parseNumstat(unstagedStats)),
		mergeChangedFiles(parseNameStatus(stagedNames), parseNumstat(stagedStats)),
		untracked,
	)
	return DiffSummary{RepoRoot: root, BaseRef: startRef, HeadRef: endRef, Files: files}, nil
}

func gitOutputStringAt(ctx context.Context, cwd string, args ...string) string {
	out, err := gitOutputAt(ctx, cwd, args...)
	if err != nil {
		return ""
	}
	return out
}

func untrackedChangedFiles(ctx context.Context, cwd string) []ChangedFile {
	out := gitOutputStringAt(ctx, cwd, "ls-files", "--others", "--exclude-standard")
	var files []ChangedFile
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		path := strings.TrimSpace(line)
		if path != "" {
			files = append(files, ChangedFile{Path: path, Status: "untracked"})
		}
	}
	return files
}
```

- [ ] **Step 6: Implement review default branch baseline**

Append to `internal/git/diff_summary.go`:

```go
func ReviewDiffSummary(ctx context.Context, cwd string) (DiffSummary, error) {
	root, err := RepoRoot(ctx, cwd)
	if err != nil {
		return DiffSummary{}, err
	}
	head, headErr := HeadRef(ctx, root)
	if headErr != nil {
		return DiffSummary{}, headErr
	}
	defaultBranch, branchErr := ResolveDefaultBranch(ctx, root)
	if branchErr != nil {
		files := workingTreeFiles(ctx, root, "HEAD")
		return DiffSummary{RepoRoot: root, HeadRef: head, Files: files, Warning: "Review baseline unavailable; showing working tree changes only."}, nil
	}
	baseline, baseErr := gitOutputAt(ctx, root, "merge-base", defaultBranch, "HEAD")
	if baseErr != nil {
		files := workingTreeFiles(ctx, root, "HEAD")
		return DiffSummary{RepoRoot: root, DefaultBranch: defaultBranch, HeadRef: head, Files: files, Warning: "Review baseline unavailable; showing working tree changes only."}, nil
	}
	baseline = strings.TrimSpace(baseline)
	committedNames := gitOutputStringAt(ctx, root, "diff", "--name-status", baseline, "HEAD", "--")
	committedStats := gitOutputStringAt(ctx, root, "diff", "--numstat", baseline, "HEAD", "--")
	files := mergeChangedFiles(
		mergeChangedFiles(parseNameStatus(committedNames), parseNumstat(committedStats)),
		workingTreeFiles(ctx, root, "HEAD"),
	)
	return DiffSummary{RepoRoot: root, BaseRef: baseline, HeadRef: head, Baseline: baseline, DefaultBranch: defaultBranch, Files: files}, nil
}

func ResolveDefaultBranch(ctx context.Context, cwd string) (string, error) {
	candidates := []string{}
	if upstream := strings.TrimSpace(gitOutputStringAt(ctx, cwd, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")); upstream != "" {
		if remote, _, ok := strings.Cut(upstream, "/"); ok && remote != "" {
			remoteHead := strings.TrimSpace(gitOutputStringAt(ctx, cwd, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+remote+"/HEAD"))
			if remoteHead != "" {
				candidates = append(candidates, remoteHead)
			}
		}
	}
	if originHead := strings.TrimSpace(gitOutputStringAt(ctx, cwd, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD")); originHead != "" {
		candidates = append(candidates, originHead)
	}
	candidates = append(candidates, "origin/main", "origin/master", "main", "master")
	seen := map[string]bool{}
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		if _, err := gitOutputAt(ctx, cwd, "rev-parse", "--verify", candidate+"^{commit}"); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("default branch not found")
}

func workingTreeFiles(ctx context.Context, root, baseRef string) []ChangedFile {
	unstagedNames := gitOutputStringAt(ctx, root, "diff", "--name-status", baseRef, "--")
	unstagedStats := gitOutputStringAt(ctx, root, "diff", "--numstat", baseRef, "--")
	stagedNames := gitOutputStringAt(ctx, root, "diff", "--cached", "--name-status", baseRef, "--")
	stagedStats := gitOutputStringAt(ctx, root, "diff", "--cached", "--numstat", baseRef, "--")
	return mergeChangedFiles(
		mergeChangedFiles(parseNameStatus(unstagedNames), parseNumstat(unstagedStats)),
		mergeChangedFiles(parseNameStatus(stagedNames), parseNumstat(stagedStats)),
		untrackedChangedFiles(ctx, root),
	)
}
```

- [ ] **Step 7: Run helper tests**

Run:

```bash
go test ./internal/git -run 'TestTurnDiffSummary|TestReviewDiffSummary' -count=1
```

Expected: PASS.

- [ ] **Step 8: Commit helper**

```bash
git add internal/git/diff_summary.go internal/git/diff_summary_test.go
git commit -m "feat: add git diff summary helper"
```

---

### Task 2: Use branch baseline diff for Web UI Review

**Files:**
- Modify: `internal/webui/server.go`
- Test: `internal/webui/server_test.go`

- [ ] **Step 1: Add failing web diff test**

Append to `internal/webui/server_test.go`:

```go
func TestHandleDiffUsesDefaultBranchBaseline(t *testing.T) {
	repo := initWebUITempGitRepo(t)
	writeWebUIRepoFile(t, repo, "README.md", "base\n")
	webUIGitCmd(t, repo, "add", "README.md")
	webUIGitCmd(t, repo, "commit", "-m", "base")
	webUIGitCmd(t, repo, "branch", "-M", "main")
	webUIGitCmd(t, repo, "checkout", "-b", "feature")
	writeWebUIRepoFile(t, repo, "README.md", "base\nfeature\n")
	webUIGitCmd(t, repo, "add", "README.md")
	webUIGitCmd(t, repo, "commit", "-m", "feature")
	writeWebUIRepoFile(t, repo, "docs/AutoByTaste/specs/demo-design.md", "spec\n")
	webUIGitCmd(t, repo, "add", "docs/AutoByTaste/specs/demo-design.md")
	webUIGitCmd(t, repo, "commit", "-m", "AutoByTaste spec")

	handler := NewHandler(Config{Submit: func(context.Context, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		return tui.BubbleREPLSubmitResult{}, nil
	}, CWD: repo})
	req := httptest.NewRequest(http.MethodGet, "/api/diff", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp diffResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.HasChanges {
		t.Fatalf("HasChanges = false, body = %s", rec.Body.String())
	}
	if !strings.Contains(resp.Diff, "docs/AutoByTaste/specs/demo-design.md") {
		t.Fatalf("diff should include committed spec change, got:\n%s", resp.Diff)
	}
}
```

If `server_test.go` does not already import these packages, add:

```go
import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)
```

Add helpers if they do not already exist in `server_test.go`:

```go
func initWebUITempGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	webUIGitCmd(t, dir, "init")
	webUIGitCmd(t, dir, "config", "user.email", "test@example.com")
	webUIGitCmd(t, dir, "config", "user.name", "Test User")
	return dir
}

func writeWebUIRepoFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	path := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func webUIGitCmd(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/webui -run TestHandleDiffUsesDefaultBranchBaseline -count=1
```

Expected: FAIL because `/api/diff` currently only shows unstaged/staged working tree diffs and misses committed branch changes.

- [ ] **Step 3: Import git helper in webui server**

Modify `internal/webui/server.go` imports to add an alias:

```go
gitpkg "github.com/autobytaste-lab/tastecode-go/internal/git"
```

- [ ] **Step 4: Extend diff response metadata**

Modify `diffResponse` in `internal/webui/server.go`:

```go
type diffResponse struct {
	Diff          string `json:"diff"`
	HasChanges    bool   `json:"hasChanges"`
	Truncated     bool   `json:"truncated,omitempty"`
	BaseRef       string `json:"baseRef,omitempty"`
	HeadRef       string `json:"headRef,omitempty"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
	Warning       string `json:"warning,omitempty"`
	Error         string `json:"error,omitempty"`
}
```

- [ ] **Step 5: Replace `workspaceGitDiff` implementation**

Replace `workspaceGitDiff` in `internal/webui/server.go` with:

```go
func workspaceGitDiff(ctx context.Context, cwd string) (gitpkg.DiffSummary, string, bool, error) {
	if strings.TrimSpace(cwd) == "" {
		return gitpkg.DiffSummary{}, "", false, fmt.Errorf("workspace cwd is not configured")
	}
	summary, err := gitpkg.ReviewDiffSummary(ctx, cwd)
	if err != nil {
		return summary, "", false, err
	}
	root := summary.RepoRoot
	base := summary.BaseRef
	if strings.TrimSpace(base) == "" {
		base = "HEAD"
	}
	var out strings.Builder
	var firstErr error
	parts := []struct {
		Title string
		Args  []string
	}{
		{Title: "Branch changes", Args: []string{"diff", "--no-ext-diff", base, "HEAD", "--"}},
		{Title: "Unstaged changes", Args: []string{"diff", "--no-ext-diff", "HEAD", "--"}},
		{Title: "Staged changes", Args: []string{"diff", "--cached", "--no-ext-diff", "HEAD", "--"}},
	}
	if summary.Warning != "" {
		parts = parts[1:]
	}
	for _, part := range parts {
		cmd := exec.CommandContext(ctx, "git", part.Args...)
		cmd.Dir = root
		data, err := cmd.CombinedOutput()
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", part.Title, err)
		}
		if strings.TrimSpace(string(data)) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString("## ")
		out.WriteString(part.Title)
		out.WriteString("\n")
		out.Write(data)
	}
	untracked := gitUntrackedDiffSection(ctx, root, summary.Files)
	if untracked != "" {
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString(untracked)
	}
	diff := out.String()
	const maxDiffBytes = 512 * 1024
	if len(diff) > maxDiffBytes {
		return summary, diff[:maxDiffBytes] + "\n\n[diff truncated]\n", true, firstErr
	}
	return summary, diff, false, firstErr
}

func gitUntrackedDiffSection(ctx context.Context, root string, files []gitpkg.ChangedFile) string {
	var paths []string
	for _, file := range files {
		if file.Status == "untracked" && strings.TrimSpace(file.Path) != "" {
			paths = append(paths, file.Path)
		}
	}
	if len(paths) == 0 {
		return ""
	}
	sort.Strings(paths)
	var out strings.Builder
	out.WriteString("## Untracked files\n")
	for _, path := range paths {
		out.WriteString("diff --git a/")
		out.WriteString(path)
		out.WriteString(" b/")
		out.WriteString(path)
		out.WriteString("\n")
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			out.WriteString("[untracked file unavailable]\n")
			continue
		}
		out.WriteString("--- /dev/null\n")
		out.WriteString("+++ b/")
		out.WriteString(path)
		out.WriteString("\n")
		for _, line := range strings.Split(string(data), "\n") {
			if line == "" {
				continue
			}
			out.WriteString("+")
			out.WriteString(line)
			out.WriteString("\n")
		}
	}
	return out.String()
}
```

- [ ] **Step 6: Update `handleDiff` to use metadata and warning**

Replace the body after `workspaceRoot := s.requestWorkspaceRoot(r)` in `handleDiff`:

```go
	summary, diff, truncated, err := workspaceGitDiff(r.Context(), workspaceRoot)
	resp := diffResponse{
		Diff:          diff,
		HasChanges:    strings.TrimSpace(diff) != "" || len(summary.Files) > 0,
		Truncated:     truncated,
		BaseRef:       summary.BaseRef,
		HeadRef:       summary.HeadRef,
		DefaultBranch: summary.DefaultBranch,
		Warning:       summary.Warning,
	}
	if err != nil {
		resp.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
```

- [ ] **Step 7: Update `workspaceGitStatus` changed stats to use review summary**

In `workspaceGitStatus`, replace:

```go
	resp.Dirty, resp.ChangedFiles, resp.Added, resp.Removed = gitWorkspaceChangeStats(ctx, root)
```

with:

```go
	resp.Dirty, resp.ChangedFiles, resp.Added, resp.Removed = gitReviewChangeStats(ctx, root)
```

Add this helper near `gitWorkspaceChangeStats`:

```go
func gitReviewChangeStats(ctx context.Context, cwd string) (bool, int, int, int) {
	summary, err := gitpkg.ReviewDiffSummary(ctx, cwd)
	if err != nil {
		return gitWorkspaceChangeStats(ctx, cwd)
	}
	added, removed := 0, 0
	for _, file := range summary.Files {
		added += file.Added
		removed += file.Removed
	}
	if added == 0 && removed == 0 {
		_, _, added, removed = gitWorkspaceChangeStats(ctx, cwd)
	}
	return len(summary.Files) > 0, len(summary.Files), added, removed
}
```

- [ ] **Step 8: Run webui tests**

Run:

```bash
go test ./internal/webui -run 'TestHandleDiffUsesDefaultBranchBaseline|Test.*Git' -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit Web UI review diff change**

```bash
git add internal/webui/server.go internal/webui/server_test.go
git commit -m "fix: review diff against default branch"
```

---

### Task 3: Add git-derived changed files to turn summary renderer

**Files:**
- Modify: `internal/tui/turn_summary.go`
- Create: `internal/tui/turn_summary_test.go`

- [ ] **Step 1: Write failing renderer tests**

Create `internal/tui/turn_summary_test.go`:

```go
package tui

import (
	"strings"
	"testing"
)

func TestRenderTurnSummaryUsesInjectedChangedFiles(t *testing.T) {
	summary := &MessageTurnSummary{
		AssistantMessages: []AssistantMessage{{Blocks: []ContentBlock{{BlockType: "tool_use", Name: "bash", Input: `{}`}}}},
		ChangedFiles: []string{"README.md", "docs/spec.md"},
	}
	out := stripTurnSummaryANSI(RenderTurnSummary(summary))
	if !strings.Contains(out, "2 files") {
		t.Fatalf("summary should show injected changed files, got:\n%s", out)
	}
	if !strings.Contains(out, "README.md") || !strings.Contains(out, "spec.md") {
		t.Fatalf("summary should list injected basenames, got:\n%s", out)
	}
}

func TestRenderTurnSummaryFallsBackToToolPaths(t *testing.T) {
	summary := &MessageTurnSummary{AssistantMessages: []AssistantMessage{{Blocks: []ContentBlock{{
		BlockType: "tool_use",
		Name:      "write_file",
		Input:     `{"path":"internal/tui/example.go"}`,
	}}}}}
	out := stripTurnSummaryANSI(RenderTurnSummary(summary))
	if !strings.Contains(out, "1 file") || !strings.Contains(out, "example.go") {
		t.Fatalf("summary should fall back to tool path extraction, got:\n%s", out)
	}
}

func stripTurnSummaryANSI(s string) string {
	var b strings.Builder
	inEscape := false
	for _, r := range s {
		if inEscape {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEscape = false
			}
			continue
		}
		if r == '\x1b' {
			inEscape = true
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
```

- [ ] **Step 2: Run tests to verify first test fails**

Run:

```bash
go test ./internal/tui -run TestRenderTurnSummary -count=1
```

Expected: FAIL because `MessageTurnSummary` has no `ChangedFiles` field.

- [ ] **Step 3: Add injected changed-file fields**

Modify `MessageTurnSummary` in `internal/tui/turn_summary.go`:

```go
type MessageTurnSummary struct {
	AssistantMessages []AssistantMessage
	ChangedFiles      []string
	CostDelta         *float64
}
```

- [ ] **Step 4: Prefer injected changed files in renderer**

In `RenderTurnSummary`, after `toolCounts := make(map[string]int)`, replace:

```go
	var changedFiles []string
```

with:

```go
	changedFiles := uniqueStrings(summary.ChangedFiles)
```

Then change the write-tool extraction block from:

```go
				if IsWriteTool(block.Name) {
					if path := ExtractFilePath(block.Input); path != nil && !containsString(changedFiles, *path) {
						changedFiles = append(changedFiles, *path)
					}
				}
```

to:

```go
				if len(changedFiles) == 0 && IsWriteTool(block.Name) {
					if path := ExtractFilePath(block.Input); path != nil && !containsString(changedFiles, *path) {
						changedFiles = append(changedFiles, *path)
					}
				}
```

Add helper near `containsString`:

```go
func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
```

- [ ] **Step 5: Run renderer tests**

Run:

```bash
go test ./internal/tui -run TestRenderTurnSummary -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit renderer change**

```bash
git add internal/tui/turn_summary.go internal/tui/turn_summary_test.go
git commit -m "fix: allow git changed files in turn summary"
```

---

### Task 4: Capture turn start/end git refs in Bubble REPL

**Files:**
- Modify: `internal/tui/bubble_repl.go`
- Modify: `internal/tui/bubble_repl_test.go`

- [ ] **Step 1: Add failing Bubble REPL test for committed turn change**

Append to `internal/tui/bubble_repl_test.go`:

```go
func TestBubbleREPLTurnSummaryIncludesCommittedGitChanges(t *testing.T) {
	repo := initBubbleTempGitRepo(t)
	writeBubbleRepoFile(t, repo, "README.md", "base\n")
	bubbleGitCmd(t, repo, "add", "README.md")
	bubbleGitCmd(t, repo, "commit", "-m", "base")

	model := newBubbleREPLModel(context.Background(), BubbleREPLConfig{CWD: repo}, func(ctx context.Context, input string, emit BubbleREPLEmit) (BubbleREPLSubmitResult, error) {
		writeBubbleRepoFile(t, repo, "README.md", "base\nchanged\n")
		writeBubbleRepoFile(t, repo, "docs/spec.md", "spec\n")
		bubbleGitCmd(t, repo, "add", "README.md", "docs/spec.md")
		bubbleGitCmd(t, repo, "commit", "-m", "turn change")
		return BubbleREPLSubmitResult{Output: "done"}, nil
	})

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("change files")})
	model = next.(bubbleREPLModel)
	next, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(bubbleREPLModel)
	if cmd == nil {
		t.Fatal("enter should start submit command")
	}
	model = applyBubbleTestCmd(t, model, cmd)
	view := stripANSI(model.View())
	if !strings.Contains(view, "Changed files") || !strings.Contains(view, "README.md") || !strings.Contains(view, "docs/spec.md") {
		t.Fatalf("turn summary should include committed files, got:\n%s", view)
	}
}
```

Add helpers if missing:

```go
func initBubbleTempGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bubbleGitCmd(t, dir, "init")
	bubbleGitCmd(t, dir, "config", "user.email", "test@example.com")
	bubbleGitCmd(t, dir, "config", "user.name", "Test User")
	return dir
}

func writeBubbleRepoFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	path := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func bubbleGitCmd(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}
```

Ensure imports include:

```go
import (
	"os"
	"os/exec"
	"path/filepath"
)
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/tui -run TestBubbleREPLTurnSummaryIncludesCommittedGitChanges -count=1
```

Expected: FAIL because Bubble REPL does not capture git refs around the turn.

- [ ] **Step 3: Import git helper in Bubble REPL**

Modify imports in `internal/tui/bubble_repl.go`:

```go
gitpkg "github.com/autobytaste-lab/tastecode-go/internal/git"
```

- [ ] **Step 4: Carry turn diff summary on submit done message**

Modify `bubbleSubmitDoneMsg`:

```go
type bubbleSubmitDoneMsg struct {
	Result   BubbleREPLSubmitResult
	Err      error
	Duration time.Duration
	TurnDiff *gitpkg.DiffSummary
}
```

- [ ] **Step 5: Capture refs in non-streaming and streaming submit commands**

Replace `submitBubbleCmd` with:

```go
func submitBubbleCmd(ctx context.Context, submit BubbleREPLSubmit, input string, cwd string) tea.Cmd {
	return func() tea.Msg {
		started := time.Now()
		startRef, _ := gitpkg.HeadRef(ctx, cwd)
		result, err := submit(ctx, input, func(BubbleREPLStreamEvent) {})
		turnDiff := collectTurnDiff(ctx, cwd, startRef)
		return bubbleResponseMsg{Input: input, Result: result, Err: err, Duration: time.Since(started), TurnDiff: turnDiff}
	}
}
```

Modify `bubbleResponseMsg` similarly:

```go
type bubbleResponseMsg struct {
	Input    string
	Result   BubbleREPLSubmitResult
	Err      error
	Duration time.Duration
	TurnDiff *gitpkg.DiffSummary
}
```

Replace the final send in `startBubbleSubmitCmd` goroutine:

```go
			startRef, _ := gitpkg.HeadRef(ctx, cwd)
			output, err := submit(ctx, input, func(event BubbleREPLStreamEvent) {
```

and:

```go
			turnDiff := collectTurnDiff(ctx, cwd, startRef)
			_ = sendBubbleStreamMsg(ctx, streamCh, bubbleSubmitDoneMsg{Result: output, Err: err, Duration: time.Since(started), TurnDiff: turnDiff})
```

Change function signature:

```go
func startBubbleSubmitCmd(ctx context.Context, submit BubbleREPLSubmit, input string, cwd string, streamCh chan tea.Msg) tea.Cmd
```

Update caller in `startSubmittedTurn`:

```go
return tea.Batch(startBubbleSubmitCmd(m.ctx, m.submit, submittedText, m.cfg.CWD, m.streamCh), waitBubbleStreamCmd(m.ctx, m.streamCh))
```

If `submitBubbleCmd` has callers, pass `m.cfg.CWD` or the configured cwd at those call sites.

Add helper:

```go
func collectTurnDiff(ctx context.Context, cwd string, startRef string) *gitpkg.DiffSummary {
	if strings.TrimSpace(cwd) == "" || strings.TrimSpace(startRef) == "" {
		return nil
	}
	endRef, err := gitpkg.HeadRef(ctx, cwd)
	if err != nil {
		return nil
	}
	summary, err := gitpkg.TurnDiffSummary(ctx, cwd, startRef, endRef)
	if err != nil {
		return nil
	}
	return &summary
}
```

- [ ] **Step 6: Apply git summary to current assistant entry**

Add helper in `internal/tui/bubble_repl.go`:

```go
func (m *bubbleREPLModel) applyTurnDiffSummary(summary *gitpkg.DiffSummary) {
	if summary == nil || len(summary.Files) == 0 {
		return
	}
	stats := make([]changedFileSummary, 0, len(summary.Files))
	for _, file := range summary.Files {
		stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: file.Path, Added: file.Added, Removed: file.Removed})
	}
	m.turnChangedStats = stats
	m.turnChangedFiles = changedFilePathsFromSummaries(stats)
	m.applyTurnChangedFilesToSummary()
}
```

In the `bubbleResponseMsg` case, before `m.applyTurnChangedFilesToSummary()`, add:

```go
		m.applyTurnDiffSummary(msg.TurnDiff)
```

In the `bubbleSubmitDoneMsg` case, before `m.applyTurnChangedFilesToSummary()`, add:

```go
		m.applyTurnDiffSummary(msg.TurnDiff)
```

- [ ] **Step 7: Run Bubble REPL test**

Run:

```bash
go test ./internal/tui -run TestBubbleREPLTurnSummaryIncludesCommittedGitChanges -count=1
```

Expected: PASS.

- [ ] **Step 8: Run all TUI tests**

Run:

```bash
go test ./internal/tui -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit Bubble REPL turn snapshot change**

```bash
git add internal/tui/bubble_repl.go internal/tui/bubble_repl_test.go
git commit -m "fix: summarize committed changes per turn"
```

---

### Task 5: Final integration and regression checks

**Files:**
- Modify only if tests reveal necessary import/signature cleanups.

- [ ] **Step 1: Run focused package tests**

```bash
go test ./internal/git ./internal/tui ./internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 2: Run broader regression tests**

```bash
go test ./... -count=1
```

Expected: PASS. If unrelated pre-existing failures appear, capture the failing package and command output in the final handoff.

- [ ] **Step 3: Manual verification for turn summary**

Run TasteCode locally, ask it to modify and commit a small temporary file in a test repository, and verify the post-turn summary shows the committed file count. If using this repository, use a throwaway file and remove it in a follow-up commit.

Expected visible behavior:

```text
Changed files:
  README.md +N -M
```

or equivalent changed-file summary that is not `No file edits`.

- [ ] **Step 4: Manual verification for Review panel**

Open the Web UI right-sidebar Review on a branch with multiple commits after `main`, including a committed AutoByTaste spec. Verify `/api/diff` includes committed branch files and `/api/git/status` reports changed files even when the working tree is clean.

Expected API behavior:

```bash
curl 'http://localhost:8765/api/diff' | jq '.hasChanges, .defaultBranch, .diff'
curl 'http://localhost:8765/api/git/status' | jq '.changedFiles, .dirty'
```

Expected: `hasChanges` is true and `changedFiles` is greater than zero on a branch with committed changes versus default branch.

- [ ] **Step 5: Commit any final cleanup**

If formatting or small integration fixes were needed:

```bash
git add internal/git internal/tui internal/webui
git commit -m "test: cover turn and review diff baselines"
```

If no files changed, skip this commit.

---

## Self-Review Checklist

- Spec coverage: Tasks cover turn start/end refs, committed turn changes, Review default-branch baseline, working tree fallback, untracked files, graceful baseline warnings, and tests.
- Placeholder scan: No placeholder tasks are left; each task has exact files, commands, and expected results.
- Type consistency: `gitpkg.DiffSummary`, `gitpkg.ChangedFile`, `HeadRef`, `TurnDiffSummary`, `ReviewDiffSummary`, and `ResolveDefaultBranch` are consistently named across tasks.
- Scope check: The plan focuses only on git diff baselines for Turn summary and Review; it does not redesign AutoByTaste or the UI visuals.
