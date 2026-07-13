// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

// ChangedFile describes one path changed by a git diff summary.
type ChangedFile struct {
	Path    string
	OldPath string
	Status  string
	Added   int
	Removed int
}

// DiffSummary describes the files changed between a git baseline and head.
type DiffSummary struct {
	RepoRoot      string
	BaseRef       string
	HeadRef       string
	Baseline      string
	DefaultBranch string
	Files         []ChangedFile
	Warning       string
}

// HeadRef returns the full commit hash for HEAD in cwd.
func HeadRef(ctx context.Context, cwd string) (string, error) {
	out, err := gitOutputAt(ctx, cwd, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// RepoRoot returns the repository root containing cwd.
func RepoRoot(ctx context.Context, cwd string) (string, error) {
	out, err := gitOutputAt(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(out)), nil
}

// gitOutputAt implements the git output at operation.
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

// gitOutputStringAt implements the git output string at operation.
func gitOutputStringAt(ctx context.Context, cwd string, args ...string) string {
	out, err := gitOutputAt(ctx, cwd, args...)
	if err != nil {
		return ""
	}
	return out
}

// parseNameStatus implements the parse name status operation.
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

// parseNumstat implements the parse numstat operation.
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

// normalizeStatus implements the normalize status operation.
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

// normalizeBraceRenamePath implements the normalize brace rename path operation.
func normalizeBraceRenamePath(path string) string {
	if idx := strings.LastIndex(path, " => "); idx >= 0 {
		path = path[idx+4:]
	}
	path = strings.Trim(path, "{} ")
	return path
}

// mergeChangedFiles implements the merge changed files operation.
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

// TurnDiffSummary returns files changed between the start and end refs plus
// working-tree changes made after endRef.
func TurnDiffSummary(ctx context.Context, cwd, startRef, endRef string) (DiffSummary, error) {
	return TurnDiffSummarySince(ctx, cwd, startRef, endRef, nil)
}

// WorkingTreeSummary returns files currently changed in the working tree relative to HEAD.
func WorkingTreeSummary(ctx context.Context, cwd string) ([]ChangedFile, error) {
	root, err := RepoRoot(ctx, cwd)
	if err != nil {
		return nil, err
	}
	return workingTreeFiles(ctx, root, "HEAD"), nil
}

// TurnDiffSummarySince returns files changed in the latest turn. It includes
// commits between startRef and endRef, plus working-tree changes after endRef
// with unchanged pre-turn working-tree files filtered out.
func TurnDiffSummarySince(ctx context.Context, cwd, startRef, endRef string, preTurnWorkingTree []ChangedFile) (DiffSummary, error) {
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

	committed := mergeChangedFiles(parseNameStatus(committedNames), parseNumstat(committedStats))
	working := mergeChangedFiles(
		mergeChangedFiles(parseNameStatus(unstagedNames), parseNumstat(unstagedStats)),
		mergeChangedFiles(parseNameStatus(stagedNames), parseNumstat(stagedStats)),
		untracked,
	)
	working = filterPreTurnWorkingTree(working, preTurnWorkingTree)
	files := mergeChangedFiles(committed, working)
	return DiffSummary{RepoRoot: root, BaseRef: startRef, HeadRef: endRef, Files: files}, nil
}

// filterPreTurnWorkingTree implements the filter pre turn working tree operation.
func filterPreTurnWorkingTree(files []ChangedFile, preTurn []ChangedFile) []ChangedFile {
	if len(files) == 0 || len(preTurn) == 0 {
		return files
	}
	pre := make(map[string]ChangedFile, len(preTurn))
	for _, file := range preTurn {
		if path := strings.TrimSpace(file.Path); path != "" {
			pre[path] = file
		}
	}
	out := make([]ChangedFile, 0, len(files))
	for _, file := range files {
		before, ok := pre[file.Path]
		if ok && before.Added == file.Added && before.Removed == file.Removed && before.Status == file.Status {
			continue
		}
		out = append(out, file)
	}
	return out
}

// untrackedChangedFiles implements the untracked changed files operation.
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

// ReviewDiffSummary returns the files changed by the current branch compared
// with the merge base of the repository's default branch, plus working-tree changes.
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

// ResolveDefaultBranch finds the local or remote default branch to use as a review baseline.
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

// workingTreeFiles implements the working tree files operation.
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
