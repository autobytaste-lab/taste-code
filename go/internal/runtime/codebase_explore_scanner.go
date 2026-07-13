// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Scoped inventory, coverage, entrypoint, command, and risk scanning for codebase exploration.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/explorer"
)

// filterExploreFiles implements the filter explore files operation.
func filterExploreFiles(files []explorer.FileInfo, scopes []string) []explorer.FileInfo {
	filtered := make([]explorer.FileInfo, 0, len(files))
	for _, file := range files {
		if len(scopes) == 0 || matchesCodebaseExploreScope(file.Path, scopes) {
			filtered = append(filtered, file)
		}
	}
	return filtered
}

// inventoryCodebaseExploreScopes inventories explicit path scopes independently from the general
// workspace inventory so scoped paths are covered even when the workspace-wide file cap is reached
// before those paths are walked.
func inventoryCodebaseExploreScopes(ctx context.Context, root string, scopes []string, limit int) ([]explorer.FileInfo, []string) {
	if len(scopes) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = maxCodebaseExploreScopeFiles
	}
	seen := map[string]bool{}
	var files []explorer.FileInfo
	var warnings []string
	for _, scope := range scopes {
		if len(files) >= limit {
			warnings = append(warnings, fmt.Sprintf("Scoped inventory reached file limit (%d); remaining scoped files were not scanned.", limit))
			break
		}
		relScope := filepath.ToSlash(strings.TrimPrefix(filepath.Clean(scope), "./"))
		if relScope == "" || relScope == "." || strings.HasPrefix(relScope, "../") {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(relScope))
		info, err := os.Stat(abs)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Path scope %q is not accessible: %v.", relScope, err))
			continue
		}
		if !info.IsDir() {
			if !info.Mode().IsRegular() || explorer.ShouldSkipFile(filepath.Base(abs)) {
				continue
			}
			file := codebaseExploreFileInfo(relScope, info)
			if !seen[file.Path] {
				seen[file.Path] = true
				files = append(files, file)
			}
			continue
		}
		err = filepath.WalkDir(abs, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			if path == abs {
				return nil
			}
			name := entry.Name()
			if entry.IsDir() && explorer.ShouldSkipDir(name) {
				return filepath.SkipDir
			}
			if entry.IsDir() || explorer.ShouldSkipFile(name) {
				return nil
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if seen[rel] {
				return nil
			}
			seen[rel] = true
			files = append(files, codebaseExploreFileInfo(rel, info))
			if len(files) >= limit {
				return filepath.SkipAll
			}
			return nil
		})
		if err != nil && ctx.Err() == nil {
			warnings = append(warnings, fmt.Sprintf("Scoped inventory for %q completed with partial results: %v.", relScope, err))
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, warnings
}

// codebaseExploreFileInfo builds a file inventory record for a scoped path.
func codebaseExploreFileInfo(rel string, info os.FileInfo) explorer.FileInfo {
	rel = filepath.ToSlash(rel)
	return explorer.FileInfo{Path: rel, Size: info.Size(), ModTime: info.ModTime(), Language: explorer.LanguageForPath(rel)}
}

// exploreFilePathSet returns normalized file paths present in an inventory slice.
func exploreFilePathSet(files []explorer.FileInfo) map[string]bool {
	set := map[string]bool{}
	for _, file := range files {
		set[filepath.ToSlash(file.Path)] = true
	}
	return set
}

// mergeExploreFileInfos returns the union of file inventory entries keyed by normalized path.
func mergeExploreFileInfos(base []explorer.FileInfo, extra []explorer.FileInfo) []explorer.FileInfo {
	if len(extra) == 0 {
		return base
	}
	merged := append([]explorer.FileInfo(nil), base...)
	seen := map[string]bool{}
	for _, file := range merged {
		seen[filepath.ToSlash(file.Path)] = true
	}
	for _, file := range extra {
		rel := filepath.ToSlash(file.Path)
		if seen[rel] {
			continue
		}
		seen[rel] = true
		file.Path = rel
		merged = append(merged, file)
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].Path < merged[j].Path })
	return merged
}

// testsFromExploreFiles derives test evidence for scoped files added after the general inventory.
func testsFromExploreFiles(files []explorer.FileInfo) []explorer.TestInfo {
	var tests []explorer.TestInfo
	for _, file := range files {
		if strings.HasSuffix(filepath.ToSlash(file.Path), "_test.go") {
			tests = append(tests, explorer.TestInfo{Path: filepath.ToSlash(file.Path), Kind: "go"})
		}
	}
	return tests
}

// mergeExploreTestInfos returns the union of test inventory entries keyed by normalized path.
func mergeExploreTestInfos(base []explorer.TestInfo, extra []explorer.TestInfo) []explorer.TestInfo {
	if len(extra) == 0 {
		return base
	}
	merged := append([]explorer.TestInfo(nil), base...)
	seen := map[string]bool{}
	for _, test := range merged {
		seen[filepath.ToSlash(test.Path)] = true
	}
	for _, test := range extra {
		rel := filepath.ToSlash(test.Path)
		if seen[rel] {
			continue
		}
		seen[rel] = true
		test.Path = rel
		merged = append(merged, test)
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].Path < merged[j].Path })
	return merged
}

// buildCodebaseExploreCoverage implements the build codebase explore coverage operation.
func buildCodebaseExploreCoverage(root string, snapshot *explorer.CodebaseSnapshot, files []explorer.FileInfo, scopes []string) codebaseExploreCoverage {
	languages := map[string]int{}
	for _, file := range files {
		if file.Language != "" {
			languages[file.Language]++
		}
	}
	coverage := codebaseExploreCoverage{
		FileCount:        len(files),
		ScannedFileCount: len(snapshot.Files),
		Languages:        languages,
	}
	for _, pkg := range snapshot.Packages {
		if len(scopes) > 0 && !matchesCodebaseExploreScope(pkg.Path, scopes) && !isWorkspaceManifest(pkg.Path) {
			continue
		}
		coverage.Packages = append(coverage.Packages, codebaseExploreEvidence{
			Kind:         pkg.Kind,
			Path:         filepath.ToSlash(pkg.Path),
			AbsolutePath: filepath.Join(root, filepath.FromSlash(pkg.Path)),
			Reason:       "package manifest",
		})
	}
	for _, test := range snapshot.Tests {
		if len(scopes) > 0 && !matchesCodebaseExploreScope(test.Path, scopes) {
			continue
		}
		coverage.Tests = append(coverage.Tests, codebaseExploreEvidence{
			Kind:         test.Kind,
			Path:         filepath.ToSlash(test.Path),
			AbsolutePath: filepath.Join(root, filepath.FromSlash(test.Path)),
			Reason:       "test file",
		})
	}
	for _, config := range snapshot.Configs {
		if len(scopes) > 0 && !matchesCodebaseExploreScope(config.Path, scopes) && !isWorkspaceManifest(config.Path) {
			continue
		}
		coverage.Configs = append(coverage.Configs, codebaseExploreEvidence{
			Kind:         config.Kind,
			Path:         filepath.ToSlash(config.Path),
			AbsolutePath: filepath.Join(root, filepath.FromSlash(config.Path)),
			Reason:       "workspace configuration",
		})
	}
	for _, feature := range snapshot.Features {
		for _, rel := range feature.Paths {
			if len(scopes) > 0 && !matchesCodebaseExploreScope(rel, scopes) {
				continue
			}
			coverage.Features = append(coverage.Features, codebaseExploreEvidence{
				Kind:         feature.Name,
				Path:         filepath.ToSlash(rel),
				AbsolutePath: filepath.Join(root, filepath.FromSlash(rel)),
				Reason:       "known feature area",
			})
		}
	}
	sortExploreEvidence(coverage.Packages)
	sortExploreEvidence(coverage.Tests)
	sortExploreEvidence(coverage.Configs)
	sortExploreEvidence(coverage.Features)
	return coverage
}

// detectCodebaseExploreEntryPoints implements the detect codebase explore entry points operation.
func detectCodebaseExploreEntryPoints(root string, files []explorer.FileInfo, limit int) []codebaseExploreEvidence {
	var entryPoints []codebaseExploreEvidence
	for _, file := range files {
		reason := codebaseEntryPointReason(file.Path)
		if reason == "" {
			continue
		}
		entryPoints = append(entryPoints, codebaseExploreEvidence{
			Kind:         "entrypoint",
			Path:         filepath.ToSlash(file.Path),
			AbsolutePath: filepath.Join(root, filepath.FromSlash(file.Path)),
			Reason:       reason,
		})
	}
	sortExploreEvidence(entryPoints)
	if limit > 0 && len(entryPoints) > limit {
		entryPoints = entryPoints[:limit]
	}
	return entryPoints
}

// inferCodebaseExploreCommands implements the infer codebase explore commands operation.
func inferCodebaseExploreCommands(root string, configs []explorer.ConfigInfo) []string {
	commands := []string{}
	hasConfig := func(name string) bool {
		for _, config := range configs {
			if filepath.ToSlash(config.Path) == name {
				return true
			}
		}
		return false
	}
	if hasConfig("go.mod") || hasConfig("go.work") {
		commands = append(commands, "go test ./...", "go build ./...")
	}
	if hasConfig("Cargo.toml") {
		commands = append(commands, "cargo test", "cargo build")
	}
	if hasConfig("pyproject.toml") {
		commands = append(commands, "pytest")
	}
	if hasConfig("package.json") {
		commands = append(commands, packageJSONCommands(filepath.Join(root, "package.json"))...)
	}
	return dedupeStrings(commands)
}

// packageJSONCommands implements the package json commands operation.
func packageJSONCommands(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil
	}
	var commands []string
	if _, ok := pkg.Scripts["test"]; ok {
		commands = append(commands, "npm test")
	}
	for _, script := range []string{"lint", "build", "dev"} {
		if _, ok := pkg.Scripts[script]; ok {
			commands = append(commands, "npm run "+script)
		}
	}
	return commands
}

// scanCodebaseExploreRisks implements the scan codebase explore risks operation.
func scanCodebaseExploreRisks(root string, files []explorer.FileInfo, limit int) []codebaseExploreRisk {
	if limit <= 0 {
		limit = maxCodebaseExploreRisks
	}
	var risks []codebaseExploreRisk
	for _, file := range files {
		if len(risks) >= limit {
			break
		}
		if file.Size > 1_000_000 || !isTextLikeExploreFile(file.Path) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file.Path)))
		if err != nil {
			continue
		}
		text := string(data)
		if strings.Contains(text, "\x00") {
			continue
		}
		for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
			if len(risks) >= limit {
				break
			}
			kind := riskKindForLine(line)
			if kind == "" {
				continue
			}
			risks = append(risks, codebaseExploreRisk{
				Kind:         kind,
				Path:         filepath.ToSlash(file.Path),
				AbsolutePath: filepath.Join(root, filepath.FromSlash(file.Path)),
				Line:         i + 1,
				Message:      trimExploreLine(line, 220),
				Severity:     "info",
			})
		}
	}
	sort.Slice(risks, func(i, j int) bool {
		if risks[i].Path == risks[j].Path {
			return risks[i].Line < risks[j].Line
		}
		return risks[i].Path < risks[j].Path
	})
	return risks
}
