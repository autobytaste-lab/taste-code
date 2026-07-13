// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// TaskContextProfile captures task-specific signals used to trim broad workspace
// context before it is sent to a sub-agent.
type TaskContextProfile struct {
	Query          string
	Paths          []string
	RelevantPaths  []string
	SubagentType   string
	Responsibility string
	Fallback       bool
}

// PromptContextFilterStats reports context filtering impact.
type PromptContextFilterStats struct {
	OriginalChars    int      `json:"original_chars"`
	FilteredChars    int      `json:"filtered_chars"`
	RemovedChars     int      `json:"removed_chars"`
	IncludedSections []string `json:"included_sections,omitempty"`
	OmittedSections  []string `json:"omitted_sections,omitempty"`
}

// PromptContextFilterPolicy controls first-PR prompt-context filtering behavior.
type PromptContextFilterPolicy struct {
	KeepMandatoryInstructions bool
}

// FilteredProjectContext is a filtered context plus stats for observability.
type FilteredProjectContext struct {
	Context *ProjectContext
	Profile TaskContextProfile
	Stats   PromptContextFilterStats
}

var taskPathPattern = regexp.MustCompile(`(?:^|[\s\"'(:])([A-Za-z0-9._@+-]+(?:/[A-Za-z0-9._@+-]+)+)`) // repo-like paths

// BuildTaskContextProfile derives paths and agent metadata from the delegated task.
func BuildTaskContextProfile(query, subagentType, responsibility string) TaskContextProfile {
	profile := TaskContextProfile{
		Query:          strings.TrimSpace(query),
		SubagentType:   strings.TrimSpace(subagentType),
		Responsibility: strings.TrimSpace(responsibility),
	}
	seen := map[string]bool{}
	for _, match := range taskPathPattern.FindAllStringSubmatch(profile.Query, -1) {
		if len(match) < 2 {
			continue
		}
		path := strings.Trim(match[1], "`.,;:!?)]}")
		if path == "" || seen[path] || strings.Contains(path, "://") {
			continue
		}
		seen[path] = true
		profile.Paths = append(profile.Paths, path)
	}
	profile.RelevantPaths = append([]string(nil), profile.Paths...)
	profile.Fallback = len(profile.RelevantPaths) == 0
	return profile
}

// FilterProjectContext trims git status/diff to task-relevant paths while keeping
// mandatory instructions (IMPORTANT/mandatory) intact.
func FilterProjectContext(pc *ProjectContext, profile TaskContextProfile, policy PromptContextFilterPolicy) FilteredProjectContext {
	if pc == nil {
		return FilteredProjectContext{Profile: profile}
	}
	filtered := *pc
	filtered.InstructionFiles = append([]ContextFile(nil), pc.InstructionFiles...)
	stats := PromptContextFilterStats{}
	stats.OriginalChars = projectContextChars(pc)

	if policy.KeepMandatoryInstructions {
		stats.IncludedSections = append(stats.IncludedSections, "mandatory instructions")
	}
	if pc.GitStatus != nil {
		if status := filterGitStatusByTask(*pc.GitStatus, profile); strings.TrimSpace(status) != "" {
			filtered.GitStatus = &status
			stats.IncludedSections = append(stats.IncludedSections, "GitStatus")
		} else {
			filtered.GitStatus = nil
			stats.OmittedSections = append(stats.OmittedSections, "GitStatus")
		}
	}
	if !profile.Fallback {
		if diff := readTaskScopedGitDiff(pc.CWD, profile.RelevantPaths); strings.TrimSpace(diff) != "" {
			filtered.GitDiff = &diff
			stats.IncludedSections = append(stats.IncludedSections, "git diff")
		} else if pc.GitDiff != nil {
			filtered.GitDiff = nil
			stats.OmittedSections = append(stats.OmittedSections, "git diff")
		}
	} else if pc.GitDiff != nil {
		stats.IncludedSections = append(stats.IncludedSections, "fallback git diff")
	}
	stats.FilteredChars = projectContextChars(&filtered)
	if stats.OriginalChars > stats.FilteredChars {
		stats.RemovedChars = stats.OriginalChars - stats.FilteredChars
	}
	return FilteredProjectContext{Context: &filtered, Profile: profile, Stats: stats}
}

// filterGitStatusByTask implements the filter git status by task operation.
func filterGitStatusByTask(status string, profile TaskContextProfile) string {
	if profile.Fallback || len(profile.RelevantPaths) == 0 {
		return strings.TrimSpace(status)
	}
	var kept []string
	for _, line := range strings.Split(status, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "##") || pathLineRelevant(trimmed, profile.RelevantPaths) {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// readTaskScopedGitDiff implements the read task scoped git diff operation.
func readTaskScopedGitDiff(cwd string, paths []string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" || len(paths) == 0 {
		return ""
	}
	cleaned := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "-") || filepath.IsAbs(p) {
			continue
		}
		cleaned = append(cleaned, filepath.ToSlash(p))
	}
	if len(cleaned) == 0 {
		return ""
	}
	sort.Strings(cleaned)
	args := append([]string{"diff", "--"}, cleaned...)
	cmd := exec.Command("git", args...)
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// pathLineRelevant implements the path line relevant operation.
func pathLineRelevant(line string, paths []string) bool {
	line = filepath.ToSlash(line)
	for _, p := range paths {
		p = filepath.ToSlash(strings.TrimSpace(p))
		if p != "" && strings.Contains(line, p) {
			return true
		}
	}
	return false
}

// projectContextChars implements the project context chars operation.
func projectContextChars(pc *ProjectContext) int {
	if pc == nil {
		return 0
	}
	total := len(pc.CWD) + len(pc.CurrentDate)
	if pc.GitStatus != nil {
		total += len(*pc.GitStatus)
	}
	if pc.GitDiff != nil {
		total += len(*pc.GitDiff)
	}
	for _, f := range pc.InstructionFiles {
		total += len(f.Path) + len(f.Content)
	}
	return total
}

// staticProjectContextProvider adapts ProjectContext to the prompt.ContextProvider interface.
type staticProjectContextProvider struct{ pc *ProjectContext }

// staticProjectContextProvider.GetGitBranch returns git branch for the
// staticProjectContextProvider receiver.
func (p staticProjectContextProvider) GetGitBranch() (string, error) {
	if p.pc == nil || p.pc.GitContext == nil || p.pc.GitContext.Branch == nil {
		return "", nil
	}
	return strings.TrimSpace(*p.pc.GitContext.Branch), nil
}

// staticProjectContextProvider.GetGitStatus returns git status for the
// staticProjectContextProvider receiver.
func (p staticProjectContextProvider) GetGitStatus() (string, error) {
	if p.pc == nil || p.pc.GitStatus == nil {
		return "", nil
	}
	return *p.pc.GitStatus, nil
}

// staticProjectContextProvider.GetFileTree returns file tree for the
// staticProjectContextProvider receiver.
func (p staticProjectContextProvider) GetFileTree(root string) (string, error) { return "", nil }

// staticProjectContextProvider.GetRecentFiles returns recent files for the
// staticProjectContextProvider receiver.
func (p staticProjectContextProvider) GetRecentFiles(limit int) ([]string, error) { return nil, nil }

// staticProjectContextProvider.GetWorkspaceInfo returns workspace info for the
// staticProjectContextProvider receiver.
func (p staticProjectContextProvider) GetWorkspaceInfo() (string, error) {
	if p.pc == nil {
		return "", nil
	}
	parts := []string{fmt.Sprintf("Root directory: %s", p.pc.CWD)}
	for _, file := range p.pc.InstructionFiles {
		content := strings.TrimSpace(file.Content)
		if content == "" {
			continue
		}
		label := "Instruction file"
		if strings.Contains(strings.ToUpper(content), "IMPORTANT") || strings.Contains(strings.ToLower(content), "mandatory") {
			label = "IMPORTANT mandatory instruction file"
		}
		parts = append(parts, fmt.Sprintf("%s %s:\n%s", label, file.Path, content))
	}
	if p.pc.GitDiff != nil && strings.TrimSpace(*p.pc.GitDiff) != "" {
		parts = append(parts, "Task-scoped git diff:\n"+strings.TrimSpace(*p.pc.GitDiff))
	}
	return strings.Join(parts, "\n"), nil
}

// filteredProjectContextForAgent implements the filtered project context for agent operation.
func filteredProjectContextForAgent(workspaceDir string, profile TaskContextProfile) FilteredProjectContext {
	pc := DiscoverProjectContext(workspaceDir, time.Now().Format("2006-01-02"))
	return FilterProjectContext(pc, profile, PromptContextFilterPolicy{KeepMandatoryInstructions: true})
}
