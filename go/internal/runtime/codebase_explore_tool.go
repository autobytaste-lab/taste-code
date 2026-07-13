// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/explorer"
)

const (
	defaultCodebaseExploreMaxFiles = 12
	maxCodebaseExploreFiles        = 50
	maxCodebaseExploreRisks        = 20
	maxCodebaseExploreSnippetChars = 1800
	maxCodebaseExploreScopeFiles   = 10000
)

type codebaseExploreInput struct {
	CWD             string   `json:"cwd,omitempty"`
	Root            string   `json:"root,omitempty"`
	Objective       string   `json:"objective,omitempty"`
	Focus           string   `json:"focus,omitempty"`
	Paths           []string `json:"paths,omitempty"`
	MaxFiles        int      `json:"max_files,omitempty"`
	IncludeSnippets bool     `json:"include_snippets,omitempty"`
	Refresh         bool     `json:"refresh,omitempty"`
}

type codebaseExploreOutput struct {
	Type             string                    `json:"type"`
	Root             string                    `json:"root"`
	Objective        string                    `json:"objective,omitempty"`
	Focus            string                    `json:"focus"`
	Scope            []string                  `json:"scope,omitempty"`
	Summary          string                    `json:"summary"`
	Coverage         codebaseExploreCoverage   `json:"coverage"`
	EntryPoints      []codebaseExploreEvidence `json:"entry_points,omitempty"`
	RecommendedReads []codebaseExploreRead     `json:"recommended_reads,omitempty"`
	Evidence         []codebaseExploreEvidence `json:"evidence,omitempty"`
	Commands         []string                  `json:"commands,omitempty"`
	Risks            []codebaseExploreRisk     `json:"risks,omitempty"`
	Graph            *codebaseExploreGraphInfo `json:"graph,omitempty"`
	Warnings         []string                  `json:"warnings,omitempty"`
	NextSteps        []string                  `json:"next_steps,omitempty"`
	CollectedAt      string                    `json:"collected_at,omitempty"`
}

type codebaseExploreCoverage struct {
	FileCount        int                       `json:"file_count"`
	ScannedFileCount int                       `json:"scanned_file_count"`
	Languages        map[string]int            `json:"languages,omitempty"`
	Packages         []codebaseExploreEvidence `json:"packages,omitempty"`
	Tests            []codebaseExploreEvidence `json:"tests,omitempty"`
	Configs          []codebaseExploreEvidence `json:"configs,omitempty"`
	Features         []codebaseExploreEvidence `json:"features,omitempty"`
}

type codebaseExploreEvidence struct {
	Kind         string `json:"kind"`
	Path         string `json:"path"`
	AbsolutePath string `json:"absolute_path,omitempty"`
	Line         int    `json:"line,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Snippet      string `json:"snippet,omitempty"`
}

type codebaseExploreRead struct {
	Path         string `json:"path"`
	AbsolutePath string `json:"absolute_path"`
	Reason       string `json:"reason"`
	Score        int    `json:"score"`
	Snippet      string `json:"snippet,omitempty"`
}

type codebaseExploreRisk struct {
	Kind         string `json:"kind"`
	Path         string `json:"path"`
	AbsolutePath string `json:"absolute_path"`
	Line         int    `json:"line"`
	Message      string `json:"message"`
	Severity     string `json:"severity"`
}

type codebaseExploreGraphInfo struct {
	Exists           bool     `json:"exists"`
	Disabled         bool     `json:"disabled,omitempty"`
	Stale            bool     `json:"stale,omitempty"`
	BuiltAt          string   `json:"built_at,omitempty"`
	FileCount        int      `json:"file_count,omitempty"`
	NodeCount        int      `json:"node_count,omitempty"`
	EdgeCount        int      `json:"edge_count,omitempty"`
	EmbeddingsExists bool     `json:"embeddings_exists,omitempty"`
	EmbeddingsStale  bool     `json:"embeddings_stale,omitempty"`
	SuggestedReads   []string `json:"suggested_reads,omitempty"`
}

// handleCodebaseExploreBuiltin implements the handle codebase explore builtin operation.
func handleCodebaseExploreBuiltin(input string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return handleCodebaseExploreWithRoot(context.Background(), input, cwd)
}

// toolExecutor.handleCodebaseExplore implements the handle codebase explore operation for the
// toolExecutor receiver.
func (t *toolExecutor) handleCodebaseExplore(ctx context.Context, input string) (string, error) {
	baseDir := ""
	if t != nil {
		baseDir = t.baseDir
	}
	if strings.TrimSpace(baseDir) == "" {
		var err error
		baseDir, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	return handleCodebaseExploreWithRoot(ctx, input, baseDir)
}

// handleCodebaseExploreWithRoot implements the handle codebase explore with root operation.
func handleCodebaseExploreWithRoot(ctx context.Context, input string, defaultRoot string) (string, error) {
	params, warnings, err := parseCodebaseExploreInput(input)
	if err != nil {
		return "", err
	}
	root, err := resolveCodebaseExploreRoot(params, defaultRoot)
	if err != nil {
		return "", err
	}
	focus, focusWarnings := normalizeCodebaseExploreFocus(params.Focus)
	warnings = append(warnings, focusWarnings...)
	maxFiles := clampInt(params.MaxFiles, 1, maxCodebaseExploreFiles)
	if params.MaxFiles <= 0 {
		maxFiles = defaultCodebaseExploreMaxFiles
	}
	scopes, scopeWarnings := normalizeCodebaseExploreScopes(root, params.Paths)
	warnings = append(warnings, scopeWarnings...)

	runner := explorer.NewRunner(explorer.Options{Concurrency: DetectParallelism().ExplorerParallelism})
	snapshot, exploreErr := runner.Explore(ctx, root)
	if exploreErr != nil {
		if snapshot == nil {
			return "", exploreErr
		}
		warnings = append(warnings, "Explorer completed with partial results: "+exploreErr.Error())
	}
	for _, warning := range snapshot.Warnings {
		message := strings.TrimSpace(warning.Message)
		if message == "" {
			continue
		}
		if strings.TrimSpace(warning.Job) != "" {
			message = warning.Job + ": " + message
		}
		warnings = append(warnings, message)
	}

	scopedFiles, scopedWarnings := inventoryCodebaseExploreScopes(ctx, root, scopes, maxCodebaseExploreScopeFiles)
	warnings = append(warnings, scopedWarnings...)
	existingFilePaths := exploreFilePathSet(snapshot.Files)
	snapshot.Files = mergeExploreFileInfos(snapshot.Files, scopedFiles)
	snapshot.Tests = mergeExploreTestInfos(snapshot.Tests, testsFromExploreFiles(scopedFiles))
	for _, file := range scopedFiles {
		rel := filepath.ToSlash(file.Path)
		if existingFilePaths[rel] {
			continue
		}
		if file.Language != "" {
			snapshot.Languages[file.Language]++
		}
	}

	filteredFiles := filterExploreFiles(snapshot.Files, scopes)
	if len(scopes) > 0 && len(filteredFiles) == 0 {
		warnings = append(warnings, "Path scope matched no inventoried files.")
	}
	coverage := buildCodebaseExploreCoverage(root, snapshot, filteredFiles, scopes)
	entryPoints := detectCodebaseExploreEntryPoints(root, filteredFiles, maxFiles)
	commands := inferCodebaseExploreCommands(root, snapshot.Configs)
	risks := scanCodebaseExploreRisks(root, filteredFiles, maxCodebaseExploreRisks)
	graphInfo, graphReads, graphWarnings := collectCodebaseExploreGraph(root, params.Objective, maxFiles)
	warnings = append(warnings, graphWarnings...)

	recommended := rankCodebaseExploreReads(root, filteredFiles, params.Objective, focus, maxFiles, entryPoints, risks, graphReads, params.IncludeSnippets)
	evidence := buildCodebaseExploreEvidence(root, coverage, entryPoints, commands, graphReads, maxFiles)
	output := codebaseExploreOutput{
		Type:             "codebase_explore",
		Root:             root,
		Objective:        strings.TrimSpace(params.Objective),
		Focus:            focus,
		Scope:            scopes,
		Summary:          summarizeCodebaseExplore(root, focus, scopes, coverage, recommended, risks, graphInfo),
		Coverage:         coverage,
		EntryPoints:      entryPoints,
		RecommendedReads: recommended,
		Evidence:         evidence,
		Commands:         commands,
		Risks:            risks,
		Graph:            graphInfo,
		Warnings:         dedupeStrings(warnings),
		NextSteps:        codebaseExploreNextSteps(graphInfo, recommended, risks, coverage),
		CollectedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	return toJSON(output)
}

// parseCodebaseExploreInput implements the parse codebase explore input operation.
func parseCodebaseExploreInput(input string) (codebaseExploreInput, []string, error) {
	var params codebaseExploreInput
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return params, nil, nil
	}
	if err := json.Unmarshal([]byte(trimmed), &params); err != nil {
		params.Objective = trimmed
		return params, []string{"Input was not JSON; treated it as objective text."}, nil
	}
	return params, nil, nil
}

// resolveCodebaseExploreRoot implements the resolve codebase explore root operation.
func resolveCodebaseExploreRoot(params codebaseExploreInput, defaultRoot string) (string, error) {
	base := strings.TrimSpace(defaultRoot)
	if base == "" {
		base = "."
	}
	baseAbs, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	if evaluated, err := filepath.EvalSymlinks(baseAbs); err == nil {
		baseAbs = evaluated
	}
	baseAbs = filepath.Clean(baseAbs)

	candidate := firstKnowledgeGraphRoot(params.Root, params.CWD)
	if candidate == "" {
		candidate = baseAbs
	}
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(baseAbs, candidate)
	}
	candidateAbs, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}
	if evaluated, err := filepath.EvalSymlinks(candidateAbs); err == nil {
		candidateAbs = evaluated
	}
	candidateAbs = filepath.Clean(candidateAbs)
	info, err := os.Stat(candidateAbs)
	if err != nil {
		return "", fmt.Errorf("codebase_explore root is not accessible: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("codebase_explore root must be a directory: %s", candidateAbs)
	}
	if !pathWithinRoot(candidateAbs, baseAbs) {
		return "", fmt.Errorf("codebase_explore root %s is outside workspace %s", candidateAbs, baseAbs)
	}
	return candidateAbs, nil
}

// normalizeCodebaseExploreFocus implements the normalize codebase explore focus operation.
func normalizeCodebaseExploreFocus(value string) (string, []string) {
	focus := strings.ToLower(strings.TrimSpace(value))
	if focus == "" {
		return "all", nil
	}
	switch focus {
	case "all", "stack", "architecture", "quality", "risks", "entrypoints":
		return focus, nil
	case "arch", "structure":
		return "architecture", nil
	case "risk", "concerns":
		return "risks", nil
	case "test", "tests", "testing":
		return "quality", nil
	default:
		return "all", []string{fmt.Sprintf("Unknown focus %q; using all.", value)}
	}
}

// normalizeCodebaseExploreScopes implements the normalize codebase explore scopes operation.
func normalizeCodebaseExploreScopes(root string, paths []string) ([]string, []string) {
	var scopes []string
	var warnings []string
	seen := map[string]bool{}
	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		if strings.ContainsAny(path, "\x00;&|<>`$") {
			warnings = append(warnings, fmt.Sprintf("Ignored unsafe path scope %q.", raw))
			continue
		}
		var rel string
		if filepath.IsAbs(path) {
			abs, err := filepath.Abs(path)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("Ignored invalid path scope %q: %v.", raw, err))
				continue
			}
			if evaluated, err := filepath.EvalSymlinks(abs); err == nil {
				abs = evaluated
			}
			if !pathWithinRoot(abs, root) {
				warnings = append(warnings, fmt.Sprintf("Ignored path scope outside workspace: %q.", raw))
				continue
			}
			var relErr error
			rel, relErr = filepath.Rel(root, abs)
			if relErr != nil {
				warnings = append(warnings, fmt.Sprintf("Ignored invalid path scope %q: %v.", raw, relErr))
				continue
			}
		} else {
			clean := filepath.Clean(path)
			if clean == "." {
				continue
			}
			if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
				warnings = append(warnings, fmt.Sprintf("Ignored path scope outside workspace: %q.", raw))
				continue
			}
			rel = clean
		}
		rel = filepath.ToSlash(strings.TrimPrefix(rel, "./"))
		if rel == "" || rel == "." {
			continue
		}
		if !seen[rel] {
			seen[rel] = true
			scopes = append(scopes, rel)
		}
	}
	sort.Strings(scopes)
	return scopes, warnings
}
