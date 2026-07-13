// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

type SearchIntent string

const (
	SearchIntentCode      SearchIntent = "code"
	SearchIntentDocs      SearchIntent = "docs"
	SearchIntentTests     SearchIntent = "tests"
	SearchIntentSessions  SearchIntent = "sessions"
	SearchIntentLogs      SearchIntent = "logs"
	SearchIntentGenerated SearchIntent = "generated"
	SearchIntentAll       SearchIntent = "all"
)

type SearchPolicy struct {
	Intent                    SearchIntent
	ExcludeGlobs              []string
	IncludeGlobs              []string
	PreferredRoots            []string
	FileListFirst             bool
	DefaultHeadLimit          *uint
	IncludeDefaultSkippedDirs bool
	Warning                   string
}

const broadImplementationSearchHeadLimit uint = 120

func BuildSearchPolicy(workspaceRoot, requestedPath, pattern, intent string) SearchPolicy {
	return BuildSearchPolicyForInput(workspaceRoot, requestedPath, pattern, "", "", intent)
}

func BuildSearchPolicyForInput(workspaceRoot, requestedPath, pattern, globPattern, typeFilter, intent string) SearchPolicy {
	return BuildSearchPolicyForInputWithOutputMode(workspaceRoot, requestedPath, pattern, globPattern, typeFilter, intent, "")
}

func BuildSearchPolicyForInputWithOutputMode(workspaceRoot, requestedPath, pattern, globPattern, typeFilter, intent, outputMode string) SearchPolicy {
	normalized := normalizeSearchIntent(intent)
	policy := SearchPolicy{Intent: normalized}

	switch normalized {
	case SearchIntentAll:
		policy.IncludeDefaultSkippedDirs = true
	case SearchIntentSessions:
		policy.IncludeGlobs = []string{
			"**/.tastecode/sessions", "**/.tastecode/sessions/**",
			"**/.tastecode/archive", "**/.tastecode/archive/**",
		}
		policy.IncludeDefaultSkippedDirs = true
	case SearchIntentLogs:
		policy.IncludeGlobs = []string{"**/*.log", "**/logs", "**/logs/**"}
		policy.ExcludeGlobs = defaultNonLogNoiseExcludeGlobs()
	case SearchIntentGenerated:
		policy.IncludeGlobs = []string{
			"**/.dart_tool", "**/.dart_tool/**",
			"**/build", "**/build/**",
			"**/dist", "**/dist/**",
			"**/coverage", "**/coverage/**",
		}
		policy.IncludeDefaultSkippedDirs = true
		policy.ExcludeGlobs = defaultSessionExcludeGlobs()
	case SearchIntentDocs:
		policy.IncludeGlobs = []string{"docs", "docs/**", "README*", "**/*.md"}
		policy.ExcludeGlobs = defaultCodeExcludeGlobs()
	case SearchIntentTests:
		policy.IncludeGlobs = []string{
			"test", "test/**", "tests", "tests/**",
			"**/*_test.go", "**/*_test.dart",
			"**/*.test.ts", "**/*.test.js",
			"**/*.spec.ts", "**/*.spec.js",
		}
		policy.ExcludeGlobs = defaultCodeExcludeGlobs()
	default:
		policy.ExcludeGlobs = defaultCodeExcludeGlobs()
	}

	if normalized == SearchIntentCode {
		policy.Warning = "Search narrowed with intent=code. Excluded sessions, logs, generated files, build outputs, and dependencies. Use intent=sessions, intent=generated, intent=logs, or intent=all to include those paths."
	}

	if normalized != SearchIntentAll && isBroadSearch(pattern, requestedPath, workspaceRoot, globPattern, typeFilter) {
		if strings.TrimSpace(outputMode) == "implementation" {
			limit := broadImplementationSearchHeadLimit
			policy.DefaultHeadLimit = &limit
			if policy.Warning != "" {
				policy.Warning += "\n"
			}
			policy.Warning += "Broad workspace-root implementation search detected. Applied a default head_limit to avoid overflowing the context window. Rerun with a narrower path/glob/symbol or an explicit head_limit if more output is needed."
		} else {
			policy.FileListFirst = true
			if policy.Warning != "" {
				policy.Warning += "\n"
			}
			policy.Warning += "Broad workspace-root search detected. Showing file list first to avoid huge noisy output. Rerun with a narrower path, glob, type, or intent=all if line matches are needed."
		}
	}

	return policy
}

func normalizeSearchIntent(intent string) SearchIntent {
	switch SearchIntent(strings.ToLower(strings.TrimSpace(intent))) {
	case SearchIntentDocs:
		return SearchIntentDocs
	case SearchIntentTests:
		return SearchIntentTests
	case SearchIntentSessions:
		return SearchIntentSessions
	case SearchIntentLogs:
		return SearchIntentLogs
	case SearchIntentGenerated:
		return SearchIntentGenerated
	case SearchIntentAll:
		return SearchIntentAll
	default:
		return SearchIntentCode
	}
}

func isBroadSearch(pattern string, requestedPath string, workspaceRoot string, globPattern string, typeFilter string) bool {
	if strings.TrimSpace(globPattern) != "" || strings.TrimSpace(typeFilter) != "" {
		return false
	}
	if !isWorkspaceRootSearch(workspaceRoot, requestedPath) {
		return false
	}
	normalizedPattern := strings.ToLower(strings.TrimSpace(pattern))
	if normalizedPattern == "" {
		return false
	}
	if len([]rune(normalizedPattern)) <= 3 {
		return true
	}
	switch normalizedPattern {
	case "search", "tool", "error", "session", "not found", "no match", "handler", "config":
		return true
	default:
		return false
	}
}

func isWorkspaceRootSearch(workspaceRoot, requestedPath string) bool {
	if strings.TrimSpace(requestedPath) == "" {
		return true
	}
	root := cleanAbsPath(workspaceRoot)
	requested := cleanAbsPath(requestedPath)
	return root != "" && requested != "" && requested == root
}

func cleanAbsPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return filepath.Clean(path)
}

func defaultCodeExcludeGlobs() []string {
	return []string{
		"**/.git", "**/.git/**",
		"**/.tastecode/sessions", "**/.tastecode/sessions/**",
		"**/.tastecode/archive", "**/.tastecode/archive/**",
		"**/.tastecode/context-backups", "**/.tastecode/context-backups/**",
		"**/.tastecode/recordings", "**/.tastecode/recordings/**",
		"**/.tastecode/screenshots", "**/.tastecode/screenshots/**",
		"**/.dart_tool", "**/.dart_tool/**",
		"**/build", "**/build/**",
		"**/node_modules", "**/node_modules/**",
		"**/dist", "**/dist/**",
		"**/coverage", "**/coverage/**",
		"**/*.log",
	}
}

func defaultSessionExcludeGlobs() []string {
	return []string{
		"**/.tastecode/sessions", "**/.tastecode/sessions/**",
		"**/.tastecode/archive", "**/.tastecode/archive/**",
		"**/.tastecode/context-backups", "**/.tastecode/context-backups/**",
	}
}

func defaultNonLogNoiseExcludeGlobs() []string {
	return []string{
		"**/.tastecode/sessions", "**/.tastecode/sessions/**",
		"**/.tastecode/archive", "**/.tastecode/archive/**",
		"**/.tastecode/context-backups", "**/.tastecode/context-backups/**",
		"**/.dart_tool", "**/.dart_tool/**",
		"**/build", "**/build/**",
		"**/node_modules", "**/node_modules/**",
		"**/dist", "**/dist/**",
		"**/coverage", "**/coverage/**",
	}
}

func applySearchPolicyToGrepInput(workspaceRoot string, grepInput *tools.GrepSearchInput) SearchPolicy {
	if grepInput == nil {
		return SearchPolicy{Intent: SearchIntentCode, ExcludeGlobs: defaultCodeExcludeGlobs()}
	}
	requestedPath := ""
	if grepInput.Path != nil {
		requestedPath = *grepInput.Path
	}
	globPattern := ""
	if grepInput.Glob != nil {
		globPattern = *grepInput.Glob
	}
	typeFilter := ""
	if grepInput.FileType != nil {
		typeFilter = *grepInput.FileType
	}
	outputMode := ""
	if grepInput.OutputMode != nil {
		outputMode = *grepInput.OutputMode
	}
	policy := BuildSearchPolicyForInputWithOutputMode(workspaceRoot, requestedPath, grepInput.Pattern, globPattern, typeFilter, grepInput.Intent, outputMode)
	grepInput.Intent = string(policy.Intent)
	grepInput.ExcludeGlobs = appendUniqueSearchPolicyStrings(grepInput.ExcludeGlobs, policy.ExcludeGlobs...)
	grepInput.IncludeGlobs = appendUniqueSearchPolicyStrings(grepInput.IncludeGlobs, policy.IncludeGlobs...)
	grepInput.IncludeDefaultSkippedDirs = policy.IncludeDefaultSkippedDirs
	if policy.FileListFirst {
		mode := "files_with_matches"
		grepInput.OutputMode = &mode
	}
	if policy.DefaultHeadLimit != nil && grepInput.HeadLimit == nil {
		limit := *policy.DefaultHeadLimit
		grepInput.HeadLimit = &limit
	}
	return policy
}

func applyPromptSearchDefaults(prompt string, grepInput *tools.GrepSearchInput) {
	if grepInput == nil || !searchPromptImpliesImplementation(prompt) {
		return
	}
	if grepInput.OutputMode == nil || strings.TrimSpace(*grepInput.OutputMode) == "" {
		mode := "implementation"
		grepInput.OutputMode = &mode
	}
	if grepInput.Symbol == nil {
		if symbol := simpleSearchPatternSymbol(grepInput.Pattern); symbol != "" {
			grepInput.Symbol = &symbol
		}
	}
}

func searchPromptImpliesImplementation(prompt string) bool {
	lower := strings.ToLower(strings.TrimSpace(prompt))
	if lower == "" {
		return false
	}
	if contextContainsAny(lower, "don't do it", "dont do it", "do not do it", "don't fix", "do not fix", "don't build", "do not build") {
		return false
	}
	signal := BuildContextTaskSignal(prompt)
	if signal.TaskKind == ContextTaskImplement {
		return true
	}
	if signal.TaskKind == ContextTaskDebug && contextContainsAny(lower, "fix", "repair", "patch", "resolve", "make the test pass") {
		return true
	}
	return contextContainsAny(lower,
		"start build", "start building", "start implementation", "start implementing", "start coding", "start fixing",
		"let's do it", "lets do it", "let do it", "let's fix it", "lets fix it", "let fix it",
		"do it", "fix it", "build it", "ship it", "make the change", "apply the change", "patch it", "code it",
		"go ahead", "proceed", "continue implementation", "continue building", "continue fixing",
	)
}

func simpleSearchPatternSymbol(pattern string) string {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || len(pattern) > 120 {
		return ""
	}
	if regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(pattern) {
		return pattern
	}
	return ""
}

func applySearchPolicyToGrepOutput(policy SearchPolicy, output *tools.GrepSearchOutput) {
	if output == nil {
		return
	}
	note := ""
	if output.Note != nil {
		note = strings.TrimSpace(*output.Note)
	}
	if warning := strings.TrimSpace(policy.Warning); warning != "" {
		if note != "" {
			note += "\n"
		}
		note += warning
	}
	if policy.Intent == SearchIntentCode && len(output.Filenames) > 0 {
		noisy := 0
		for _, filename := range output.Filenames {
			if isNoisySearchPath(filename) {
				noisy++
			}
		}
		if noisy > len(output.Filenames)/2 {
			output.NumFiles = 0
			output.Filenames = nil
			output.Content = nil
			zeroLines := 0
			output.NumLines = &zeroLines
			zeroMatches := uint(0)
			output.NumMatches = &zeroMatches
			noisyWarning := "Most matches came from session/generated/log paths. Default code search suppressed noisy output. Use intent=sessions, intent=generated, intent=logs, or intent=all if that was intended."
			if note != "" {
				note += "\n"
			}
			note += noisyWarning
		}
	}
	if note != "" {
		output.Note = &note
	}
}

func isNoisySearchPath(path string) bool {
	slashPath := "/" + strings.Trim(filepath.ToSlash(path), "/")
	if strings.HasSuffix(slashPath, ".log") {
		return true
	}
	noisySegments := []string{
		"/.tastecode/sessions/",
		"/.tastecode/archive/",
		"/.tastecode/context-backups/",
		"/.dart_tool/",
		"/build/",
		"/node_modules/",
		"/dist/",
		"/coverage/",
	}
	for _, segment := range noisySegments {
		if strings.Contains(slashPath+"/", segment) {
			return true
		}
	}
	return false
}

func appendUniqueSearchPolicyStrings(values []string, additions ...string) []string {
	seen := make(map[string]struct{}, len(values)+len(additions))
	var result []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	for _, value := range additions {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
