// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Path, classification, snippet, and collection helpers for codebase exploration.
package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/explorer"
)

// matchesCodebaseExploreScope implements the matches codebase explore scope operation.
func matchesCodebaseExploreScope(rel string, scopes []string) bool {
	rel = filepath.ToSlash(strings.TrimPrefix(filepath.Clean(rel), "./"))
	for _, scope := range scopes {
		scope = filepath.ToSlash(strings.TrimPrefix(filepath.Clean(scope), "./"))
		if rel == scope || strings.HasPrefix(rel, strings.TrimSuffix(scope, "/")+"/") {
			return true
		}
	}
	return false
}

// pathWithinRoot implements the path within root operation.
func pathWithinRoot(path string, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// normalizeExploreRelPath implements the normalize explore rel path operation.
func normalizeExploreRelPath(root string, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return ""
		}
		path = rel
	}
	path = filepath.ToSlash(strings.TrimPrefix(filepath.Clean(path), "./"))
	if path == "." || strings.HasPrefix(path, "../") {
		return ""
	}
	return path
}

// codebaseEntryPointReason implements the codebase entry point reason operation.
func codebaseEntryPointReason(rel string) string {
	rel = filepath.ToSlash(rel)
	base := filepath.Base(rel)
	switch base {
	case "package.json":
		return "node package manifest"
	case "main.go":
		return "Go main package entry point"
	case "server.go":
		return "server bootstrap candidate"
	case "app.go", "app.py":
		return "application bootstrap candidate"
	case "main.ts", "main.tsx", "index.ts", "index.tsx", "main.js", "index.js", "index.jsx":
		return "frontend or Node entry point"
	}
	if strings.HasSuffix(rel, "/route.ts") || strings.HasSuffix(rel, "/route.tsx") {
		return "route handler"
	}
	if strings.HasSuffix(rel, "/page.tsx") {
		return "application route page"
	}
	if strings.HasPrefix(rel, "cmd/") && strings.HasSuffix(rel, ".go") {
		return "Go command package"
	}
	return ""
}

// isWorkspaceManifest implements the is workspace manifest operation.
func isWorkspaceManifest(rel string) bool {
	switch filepath.ToSlash(rel) {
	case "go.mod", "go.work", "package.json", "Cargo.toml", "pyproject.toml", "requirements.txt", "pnpm-lock.yaml", "package-lock.json", "yarn.lock":
		return true
	default:
		return false
	}
}

// isTestPath implements the is test path operation.
func isTestPath(rel string) bool {
	rel = strings.ToLower(filepath.ToSlash(rel))
	return strings.HasSuffix(rel, "_test.go") ||
		strings.Contains(rel, ".test.") ||
		strings.Contains(rel, ".spec.") ||
		strings.HasPrefix(rel, "test/") ||
		strings.Contains(rel, "/test/")
}

// isArchitecturePath implements the is architecture path operation.
func isArchitecturePath(rel string) bool {
	rel = filepath.ToSlash(rel)
	return strings.HasPrefix(rel, "cmd/") ||
		strings.HasPrefix(rel, "internal/") ||
		strings.HasPrefix(rel, "pkg/") ||
		strings.HasPrefix(rel, "src/") ||
		strings.Contains(rel, "/service") ||
		strings.Contains(rel, "/runtime")
}

// isTextLikeExploreFile implements the is text like explore file operation.
func isTextLikeExploreFile(rel string) bool {
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".go", ".rs", ".ts", ".tsx", ".js", ".jsx", ".py", ".md", ".json", ".toml", ".yaml", ".yml", ".txt", ".sh":
		return true
	default:
		return false
	}
}

// riskKindForLine implements the risk kind for line operation.
func riskKindForLine(line string) string {
	upper := strings.ToUpper(line)
	for _, kind := range []string{"FIXME", "TODO", "HACK", "XXX"} {
		if strings.Contains(upper, kind) {
			return kind
		}
	}
	return ""
}

// evidencePathSet implements the evidence path set operation.
func evidencePathSet(values []codebaseExploreEvidence) map[string]bool {
	set := map[string]bool{}
	for _, value := range values {
		if value.Path != "" {
			set[filepath.ToSlash(value.Path)] = true
		}
	}
	return set
}

// riskPathSet implements the risk path set operation.
func riskPathSet(values []codebaseExploreRisk) map[string]bool {
	set := map[string]bool{}
	for _, value := range values {
		if value.Path != "" {
			set[filepath.ToSlash(value.Path)] = true
		}
	}
	return set
}

// stringSet implements the string set operation.
func stringSet(values []string) map[string]bool {
	set := map[string]bool{}
	for _, value := range values {
		value = filepath.ToSlash(strings.TrimSpace(value))
		if value != "" {
			set[value] = true
		}
	}
	return set
}

// objectiveTerms implements the objective terms operation.
func objectiveTerms(value string) []string {
	seen := map[string]bool{}
	var terms []string
	for _, raw := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	}) {
		if len(raw) < 3 || seen[raw] {
			continue
		}
		seen[raw] = true
		terms = append(terms, raw)
	}
	return terms
}

// matchesObjectiveTerms implements the matches objective terms operation.
func matchesObjectiveTerms(path string, terms []string) bool {
	lower := strings.ToLower(path)
	for _, term := range terms {
		if strings.Contains(lower, term) {
			return true
		}
	}
	return false
}

// recentFileCutoff implements the recent file cutoff operation.
func recentFileCutoff(files []explorer.FileInfo) time.Time {
	if len(files) == 0 {
		return time.Time{}
	}
	recent := append([]explorer.FileInfo(nil), files...)
	sort.Slice(recent, func(i, j int) bool { return recent[i].ModTime.After(recent[j].ModTime) })
	index := 10
	if len(recent) < index {
		index = len(recent)
	}
	if index == 0 {
		return time.Time{}
	}
	return recent[index-1].ModTime
}

// readExploreSnippet implements the read explore snippet operation.
func readExploreSnippet(root string, rel string, lineHint int) string {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil || len(data) == 0 || len(data) > 1_000_000 {
		return ""
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if strings.Contains(text, "\x00") {
		return ""
	}
	lines := strings.Split(text, "\n")
	start := 0
	end := len(lines)
	if lineHint > 0 {
		start = lineHint - 6
		if start < 0 {
			start = 0
		}
		end = lineHint + 10
		if end > len(lines) {
			end = len(lines)
		}
	} else if end > 40 {
		end = 40
	}
	snippet := strings.Join(lines[start:end], "\n")
	if len(snippet) > maxCodebaseExploreSnippetChars {
		snippet = snippet[:maxCodebaseExploreSnippetChars] + "\n... truncated ..."
	}
	return snippet
}

// languageSummary implements the language summary operation.
func languageSummary(languages map[string]int, limit int) string {
	if len(languages) == 0 {
		return "unknown"
	}
	type languageCount struct {
		name  string
		count int
	}
	items := make([]languageCount, 0, len(languages))
	for name, count := range languages {
		items = append(items, languageCount{name: name, count: count})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].count == items[j].count {
			return items[i].name < items[j].name
		}
		return items[i].count > items[j].count
	})
	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}
	parts := make([]string, 0, limit)
	for _, item := range items[:limit] {
		parts = append(parts, fmt.Sprintf("%s=%d", item.name, item.count))
	}
	return strings.Join(parts, ", ")
}

// trimExploreLine implements the trim explore line operation.
func trimExploreLine(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return strings.TrimSpace(value[:limit]) + "..."
}

// sortExploreEvidence implements the sort explore evidence operation.
func sortExploreEvidence(values []codebaseExploreEvidence) {
	sort.Slice(values, func(i, j int) bool {
		if values[i].Path == values[j].Path {
			if values[i].Kind == values[j].Kind {
				return values[i].Reason < values[j].Reason
			}
			return values[i].Kind < values[j].Kind
		}
		return values[i].Path < values[j].Path
	})
}

// dedupeStrings implements the dedupe strings operation.
func dedupeStrings(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}
