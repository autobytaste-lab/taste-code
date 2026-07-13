// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	gitpkg "github.com/autobytaste-lab/tastecode-go/internal/git"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
)

type turnGitSnapshot struct {
	CWD                string
	StartRef           string
	PreTurnWorkingTree []gitpkg.ChangedFile
}

// captureTurnGitSnapshot implements the capture turn git snapshot operation.
func captureTurnGitSnapshot(ctx context.Context, cwd string) turnGitSnapshot {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return turnGitSnapshot{}
	}
	startRef, err := gitpkg.HeadRef(ctx, cwd)
	if err != nil {
		return turnGitSnapshot{}
	}
	preTurnWorkingTree, _ := gitpkg.WorkingTreeSummary(ctx, cwd)
	return turnGitSnapshot{
		CWD:                cwd,
		StartRef:           startRef,
		PreTurnWorkingTree: preTurnWorkingTree,
	}
}

// finishTurnGitSnapshot implements the finish turn git snapshot operation.
func finishTurnGitSnapshot(ctx context.Context, snapshot turnGitSnapshot) *turnSummaryDTO {
	if strings.TrimSpace(snapshot.CWD) == "" || strings.TrimSpace(snapshot.StartRef) == "" {
		return nil
	}
	summary, diff, truncated, err := workspaceTurnGitDiff(ctx, snapshot.CWD, snapshot.StartRef, snapshot.PreTurnWorkingTree)
	if err != nil && len(summary.Files) == 0 && strings.TrimSpace(diff) == "" {
		return nil
	}
	if len(summary.Files) == 0 && strings.TrimSpace(diff) == "" {
		return nil
	}
	dto := turnSummaryFromGit(summary, diff, truncated)
	if err != nil {
		dto.Error = err.Error()
	}
	return dto
}

// turnSummaryFromGit implements the turn summary from git operation.
func turnSummaryFromGit(summary gitpkg.DiffSummary, diff string, truncated bool) *turnSummaryDTO {
	files := make([]turnChangedFileDTO, 0, len(summary.Files))
	for _, file := range summary.Files {
		path := strings.TrimSpace(file.Path)
		if path == "" {
			continue
		}
		files = append(files, turnChangedFileDTO{
			Path:    path,
			Status:  file.Status,
			Added:   file.Added,
			Removed: file.Removed,
		})
	}
	return &turnSummaryDTO{
		ChangedFiles: files,
		GitDiff:      diff,
		Truncated:    truncated,
	}
}

// workspaceTurnGitDiff implements the workspace turn git diff operation.
func workspaceTurnGitDiff(ctx context.Context, cwd string, startRef string, preTurnWorkingTree []gitpkg.ChangedFile) (gitpkg.DiffSummary, string, bool, error) {
	if strings.TrimSpace(cwd) == "" || strings.TrimSpace(startRef) == "" {
		return gitpkg.DiffSummary{}, "", false, fmt.Errorf("turn git snapshot is not configured")
	}
	endRef, err := gitpkg.HeadRef(ctx, cwd)
	if err != nil {
		return gitpkg.DiffSummary{}, "", false, err
	}
	summary, err := gitpkg.TurnDiffSummarySince(ctx, cwd, startRef, endRef, preTurnWorkingTree)
	if err != nil {
		return summary, "", false, err
	}
	root := summary.RepoRoot
	if strings.TrimSpace(root) == "" {
		root = cwd
	}
	paths := trackedTurnDiffPaths(summary.Files)
	var out strings.Builder
	var firstErr error
	parts := []struct {
		Title string
		Args  []string
		Paths []string
	}{
		{Title: "Committed changes", Args: []string{"diff", "--no-ext-diff", startRef, endRef, "--"}},
		{Title: "Unstaged changes", Args: []string{"diff", "--no-ext-diff", endRef, "--"}, Paths: paths},
		{Title: "Staged changes", Args: []string{"diff", "--cached", "--no-ext-diff", endRef, "--"}, Paths: paths},
	}
	for _, part := range parts {
		if len(part.Paths) == 0 && part.Title != "Committed changes" {
			continue
		}
		args := append([]string(nil), part.Args...)
		args = append(args, part.Paths...)
		data, err := gitCombinedOutput(ctx, root, args...)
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

// trackedTurnDiffPaths implements the tracked turn diff paths operation.
func trackedTurnDiffPaths(files []gitpkg.ChangedFile) []string {
	seen := map[string]bool{}
	var paths []string
	for _, file := range files {
		if file.Status == "untracked" {
			continue
		}
		path := strings.TrimSpace(file.Path)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// gitCombinedOutput implements the git combined output operation.
func gitCombinedOutput(ctx context.Context, cwd string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = cwd
	return cmd.CombinedOutput()
}

// workspaceGitDiff implements the workspace git diff operation.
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

// gitUntrackedDiffSection implements the git untracked diff section operation.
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
		lines := strings.Split(string(data), "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		if len(lines) == 0 {
			continue
		}
		out.WriteString(fmt.Sprintf("@@ -0,0 +1,%d @@\n", len(lines)))
		for _, line := range lines {
			out.WriteString("+")
			out.WriteString(line)
			out.WriteString("\n")
		}
	}
	return out.String()
}

// workspaceGitStatus implements the workspace git status operation.
func workspaceGitStatus(ctx context.Context, cwd string) (gitStatusResponse, error) {
	root, err := gitOutput(ctx, cwd, "rev-parse", "--show-toplevel")
	resp := gitStatusResponse{Branches: []gitBranchDTO{}}
	if err != nil {
		return resp, fmt.Errorf("git repository not found: %w", err)
	}
	root = strings.TrimSpace(root)
	resp.Root = filepath.ToSlash(root)
	resp.CurrentBranch = strings.TrimSpace(gitOutputString(ctx, root, "branch", "--show-current"))
	resp.Head = strings.TrimSpace(gitOutputString(ctx, root, "rev-parse", "--short", "HEAD"))
	resp.Upstream = strings.TrimSpace(gitOutputString(ctx, root, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"))
	resp.Ahead, resp.Behind = gitAheadBehind(ctx, root, resp.Upstream)
	resp.Branches = gitBranchList(ctx, root, resp.CurrentBranch)
	resp.Dirty, resp.ChangedFiles, resp.Added, resp.Removed = gitReviewChangeStats(ctx, root)
	comments, commentErr := readGitReviewComments(root)
	if commentErr == nil {
		resp.ReviewComments = comments
	} else if resp.Error == "" {
		resp.Error = commentErr.Error()
	}
	return resp, nil
}

// gitOutput implements the git output operation.
func gitOutput(ctx context.Context, cwd string, args ...string) (string, error) {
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

// gitOutputString implements the git output string operation.
func gitOutputString(ctx context.Context, cwd string, args ...string) string {
	out, err := gitOutput(ctx, cwd, args...)
	if err != nil {
		return ""
	}
	return out
}

// validateGitBranchName implements the validate git branch name operation.
func validateGitBranchName(ctx context.Context, cwd string, branch string) error {
	if branch == "" {
		return fmt.Errorf("branch is required")
	}
	if strings.HasPrefix(branch, "-") || strings.ContainsAny(branch, "\x00\r\n") {
		return fmt.Errorf("invalid branch name")
	}
	if _, err := gitOutput(ctx, cwd, "check-ref-format", "--branch", branch); err != nil {
		return fmt.Errorf("invalid branch name: %w", err)
	}
	return nil
}

// checkoutGitBranch implements the checkout git branch operation.
func checkoutGitBranch(ctx context.Context, cwd string, branch string) error {
	branch = strings.TrimSpace(branch)
	if gitRefExists(ctx, cwd, "refs/heads/"+branch) {
		_, err := gitOutput(ctx, cwd, "switch", branch)
		return err
	}
	if gitRefExists(ctx, cwd, "refs/remotes/"+branch) {
		local := remoteTrackingLocalName(branch)
		if local == "" {
			return fmt.Errorf("cannot derive local branch name for remote branch %q", branch)
		}
		if gitRefExists(ctx, cwd, "refs/heads/"+local) {
			_, err := gitOutput(ctx, cwd, "switch", local)
			return err
		}
		_, err := gitOutput(ctx, cwd, "switch", "--track", branch)
		return err
	}
	_, err := gitOutput(ctx, cwd, "switch", branch)
	return err
}

// runWorkspaceGitAction implements the run workspace git action operation.
func runWorkspaceGitAction(ctx context.Context, cwd string, req gitActionRequest) (string, string, error) {
	root, err := gitOutput(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", fmt.Errorf("git repository not found: %w", err)
	}
	root = strings.TrimSpace(root)
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "commit", "auto_commit":
		return commitWorkspaceChanges(ctx, root, strings.TrimSpace(req.Message))
	case "push":
		return pushWorkspaceBranch(ctx, root)
	case "merge_default":
		return mergeWorkspaceDefaultBranch(ctx, root, strings.TrimSpace(req.Target))
	case "tag", "create_tag":
		return createWorkspaceTag(ctx, root, strings.TrimSpace(req.Tag), strings.TrimSpace(req.Message))
	default:
		return "", "", fmt.Errorf("unsupported git action %q", req.Action)
	}
}

// applyWorkspaceGitPatch implements the apply workspace git patch operation.
func applyWorkspaceGitPatch(ctx context.Context, cwd string, patch string, reverse bool) (string, error) {
	if strings.TrimSpace(patch) == "" {
		return "", fmt.Errorf("patch is required")
	}
	root, err := gitOutput(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("git repository not found: %w", err)
	}
	root = strings.TrimSpace(root)
	args := []string{"apply", "--whitespace=nowarn"}
	if reverse {
		args = append(args, "--reverse")
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(patch)
	data, err := cmd.CombinedOutput()
	output := strings.TrimSpace(string(data))
	if err != nil {
		if output != "" {
			return output, fmt.Errorf("git apply failed: %s", output)
		}
		return output, fmt.Errorf("git apply failed: %w", err)
	}
	return output, nil
}

// commitWorkspaceChanges implements the commit workspace changes operation.
func commitWorkspaceChanges(ctx context.Context, root string, message string) (string, string, error) {
	if strings.TrimSpace(gitOutputString(ctx, root, "status", "--porcelain=v1")) == "" {
		return "", "Working tree clean", nil
	}
	if message == "" {
		message = generateWorkspaceCommitMessage(ctx, root)
	}
	if message == "" {
		message = "chore: update workspace"
	}
	if _, err := gitOutput(ctx, root, "add", "-A"); err != nil {
		return message, "", fmt.Errorf("git add failed: %w", err)
	}
	out, err := gitOutput(ctx, root, "commit", "-m", message)
	if err != nil {
		return message, out, fmt.Errorf("git commit failed: %w", err)
	}
	return message, out, nil
}

// pushWorkspaceBranch implements the push workspace branch operation.
func pushWorkspaceBranch(ctx context.Context, root string) (string, string, error) {
	branch := strings.TrimSpace(gitOutputString(ctx, root, "branch", "--show-current"))
	if branch == "" {
		return "", "", fmt.Errorf("cannot push detached HEAD")
	}
	upstream := strings.TrimSpace(gitOutputString(ctx, root, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"))
	args := []string{"push"}
	if upstream == "" {
		args = append(args, "-u", "origin", branch)
	}
	out, err := gitOutput(ctx, root, args...)
	if err != nil {
		return "", out, fmt.Errorf("git push failed: %w", err)
	}
	return "", out, nil
}

// mergeWorkspaceDefaultBranch implements the merge workspace default branch operation.
func mergeWorkspaceDefaultBranch(ctx context.Context, root string, target string) (string, string, error) {
	if target == "" {
		target = workspaceDefaultBranchRef(ctx, root)
	}
	if target == "" {
		return "", "", fmt.Errorf("default branch not found")
	}
	if strings.HasPrefix(target, "-") || strings.ContainsAny(target, "\x00\r\n") {
		return "", "", fmt.Errorf("invalid merge target")
	}
	if _, err := gitOutput(ctx, root, "fetch", "--all", "--prune"); err != nil {
		// Keep merge usable offline or with remotes that cannot be fetched.
		logger.Default().Debug("webui.git_fetch_before_merge_failed", "error", err.Error(), "target", target)
	}
	out, err := gitOutput(ctx, root, "merge", "--no-edit", target)
	if err != nil {
		return "", out, fmt.Errorf("git merge %s failed: %w", target, err)
	}
	return "", out, nil
}

// createWorkspaceTag implements the create workspace tag operation.
func createWorkspaceTag(ctx context.Context, root string, tag string, message string) (string, string, error) {
	if tag == "" {
		tag = time.Now().Format("v2006.01.02-150405")
	}
	if strings.HasPrefix(tag, "-") || strings.ContainsAny(tag, "\x00\r\n") {
		return "", "", fmt.Errorf("invalid tag name")
	}
	if _, err := gitOutput(ctx, root, "check-ref-format", "refs/tags/"+tag); err != nil {
		return "", "", fmt.Errorf("invalid tag name: %w", err)
	}
	if message == "" {
		message = "Release " + tag
	}
	out, err := gitOutput(ctx, root, "tag", "-a", tag, "-m", message)
	if err != nil {
		return message, out, fmt.Errorf("git tag failed: %w", err)
	}
	return message, out, nil
}

// generateWorkspaceCommitMessage implements the generate workspace commit message operation.
func generateWorkspaceCommitMessage(ctx context.Context, root string) string {
	out := strings.TrimSpace(gitOutputString(ctx, root, "diff", "--cached", "--name-only"))
	if out == "" {
		out = strings.TrimSpace(gitOutputString(ctx, root, "diff", "--name-only"))
	}
	if out == "" {
		out = strings.TrimSpace(gitOutputString(ctx, root, "status", "--porcelain=v1"))
	}
	files := strings.Fields(out)
	if len(files) == 0 {
		return "chore: update workspace"
	}
	area := commitAreaFromPath(files[0])
	if len(files) == 1 {
		return fmt.Sprintf("chore: update %s", area)
	}
	return fmt.Sprintf("chore: update %s and related files", area)
}

// commitAreaFromPath implements the commit area from path operation.
func commitAreaFromPath(path string) string {
	path = strings.Trim(filepath.ToSlash(path), "/")
	if path == "" {
		return "workspace"
	}
	parts := strings.Split(path, "/")
	if len(parts) >= 2 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// workspaceDefaultBranchRef implements the workspace default branch ref operation.
func workspaceDefaultBranchRef(ctx context.Context, root string) string {
	for _, ref := range []string{"origin/HEAD", "refs/remotes/origin/HEAD"} {
		out := strings.TrimSpace(gitOutputString(ctx, root, "symbolic-ref", "--short", ref))
		if out != "" && !strings.HasSuffix(out, "/HEAD") {
			return out
		}
	}
	for _, candidate := range []string{"origin/main", "origin/master", "main", "master"} {
		if gitRefExists(ctx, root, "refs/remotes/"+candidate) || gitRefExists(ctx, root, "refs/heads/"+candidate) {
			return candidate
		}
	}
	return ""
}

// gitRefExists implements the git ref exists operation.
func gitRefExists(ctx context.Context, cwd string, ref string) bool {
	if strings.TrimSpace(ref) == "" {
		return false
	}
	_, err := gitOutput(ctx, cwd, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// remoteTrackingLocalName implements the remote tracking local name operation.
func remoteTrackingLocalName(branch string) string {
	branch = strings.TrimSpace(branch)
	remote, local, ok := strings.Cut(branch, "/")
	if !ok || strings.TrimSpace(remote) == "" {
		return ""
	}
	local = strings.TrimSpace(local)
	if local == "" || local == "HEAD" || strings.HasSuffix(local, "/HEAD") {
		return ""
	}
	return local
}

// gitBranchList implements the git branch list operation.
func gitBranchList(ctx context.Context, cwd string, current string) []gitBranchDTO {
	format := "%(refname:short)%09%(refname)%09%(HEAD)%09%(upstream:short)%09%(objectname:short)%09%(subject)%09%(committerdate:relative)"
	out := gitOutputString(ctx, cwd, "for-each-ref", "--sort=-committerdate", "--format="+format, "refs/heads", "refs/remotes")
	if strings.TrimSpace(out) == "" {
		return []gitBranchDTO{}
	}
	branches := make([]gitBranchDTO, 0)
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		parts := strings.SplitN(line, "\t", 7)
		if len(parts) < 1 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		if name == "" || strings.HasSuffix(name, "/HEAD") || seen[name] {
			continue
		}
		seen[name] = true
		refname := ""
		if len(parts) > 1 {
			refname = strings.TrimSpace(parts[1])
		}
		item := gitBranchDTO{Name: name, Current: name == current, Remote: strings.HasPrefix(refname, "refs/remotes/")}
		if len(parts) > 2 && strings.TrimSpace(parts[2]) == "*" {
			item.Current = true
		}
		if len(parts) > 3 {
			item.Upstream = strings.TrimSpace(parts[3])
		}
		if len(parts) > 4 {
			item.Commit = strings.TrimSpace(parts[4])
		}
		if len(parts) > 5 {
			item.Subject = strings.TrimSpace(parts[5])
		}
		if len(parts) > 6 {
			item.LastCommit = strings.TrimSpace(parts[6])
		}
		item.Ahead, item.Behind = gitAheadBehind(ctx, cwd, item.Upstream)
		branches = append(branches, item)
	}
	sort.SliceStable(branches, func(i, j int) bool {
		if branches[i].Current != branches[j].Current {
			return branches[i].Current
		}
		if branches[i].Remote != branches[j].Remote {
			return !branches[i].Remote
		}
		return strings.ToLower(branches[i].Name) < strings.ToLower(branches[j].Name)
	})
	return branches
}

// gitAheadBehind implements the git ahead behind operation.
func gitAheadBehind(ctx context.Context, cwd string, upstream string) (int, int) {
	upstream = strings.TrimSpace(upstream)
	if upstream == "" {
		return 0, 0
	}
	out := gitOutputString(ctx, cwd, "rev-list", "--left-right", "--count", upstream+"...HEAD")
	fields := strings.Fields(out)
	if len(fields) < 2 {
		return 0, 0
	}
	behind, _ := strconv.Atoi(fields[0])
	ahead, _ := strconv.Atoi(fields[1])
	return ahead, behind
}

// gitWorkspaceChangeStats implements the git workspace change stats operation.
func gitWorkspaceChangeStats(ctx context.Context, cwd string) (bool, int, int, int) {
	status := gitOutputString(ctx, cwd, "status", "--porcelain=v1")
	changed := map[string]bool{}
	for _, line := range strings.Split(status, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) < 3 {
			continue
		}
		path := strings.TrimSpace(line[2:])
		if idx := strings.Index(path, " -> "); idx >= 0 {
			path = strings.TrimSpace(path[idx+4:])
		}
		if path != "" {
			changed[path] = true
		}
	}
	added, removed := 0, 0
	for _, args := range [][]string{
		{"diff", "--numstat", "--"},
		{"diff", "--cached", "--numstat", "--"},
	} {
		out := gitOutputString(ctx, cwd, args...)
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			if value, err := strconv.Atoi(fields[0]); err == nil {
				added += value
			}
			if value, err := strconv.Atoi(fields[1]); err == nil {
				removed += value
			}
			changed[strings.Join(fields[2:], " ")] = true
		}
	}
	return strings.TrimSpace(status) != "", len(changed), added, removed
}

// gitReviewChangeStats implements the git review change stats operation.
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

// gitReviewCommentsPath implements the git review comments path operation.
func gitReviewCommentsPath(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return filepath.Join(".tastecode", "review-comments.json")
	}
	return filepath.Join(cwd, ".tastecode", "review-comments.json")
}

// readGitReviewComments implements the read git review comments operation.
func readGitReviewComments(cwd string) ([]gitReviewComment, error) {
	path := gitReviewCommentsPath(cwd)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []gitReviewComment{}, nil
		}
		return []gitReviewComment{}, err
	}
	var comments []gitReviewComment
	if err := json.Unmarshal(data, &comments); err == nil {
		return normalizeGitReviewComments(comments), nil
	}
	var wrapped struct {
		Comments []gitReviewComment `json:"comments"`
	}
	if err := json.Unmarshal(data, &wrapped); err != nil {
		return []gitReviewComment{}, err
	}
	return normalizeGitReviewComments(wrapped.Comments), nil
}

// appendGitReviewComment implements the append git review comment operation.
func appendGitReviewComment(cwd string, comment gitReviewComment) ([]gitReviewComment, error) {
	comments, err := readGitReviewComments(cwd)
	if err != nil {
		return nil, err
	}
	comments = append(comments, comment)
	path := gitReviewCommentsPath(cwd)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(comments, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return nil, err
	}
	return comments, nil
}

// normalizeGitReviewComments implements the normalize git review comments operation.
func normalizeGitReviewComments(comments []gitReviewComment) []gitReviewComment {
	out := make([]gitReviewComment, 0, len(comments))
	for _, comment := range comments {
		comment.Body = strings.TrimSpace(comment.Body)
		if comment.Body == "" {
			continue
		}
		if comment.ID == "" {
			comment.ID = fmt.Sprintf("comment-%d", len(out)+1)
		}
		if comment.State == "" {
			comment.State = "open"
		}
		out = append(out, comment)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out
}
