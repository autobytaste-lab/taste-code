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
	"github.com/autobytaste-lab/tastecode-go/internal/knowledgegraph"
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

// collectCodebaseExploreGraph implements the collect codebase explore graph operation.
func collectCodebaseExploreGraph(root string, objective string, maxFiles int) (*codebaseExploreGraphInfo, []string, []string) {
	stats, err := knowledgegraph.Status(root)
	if err != nil {
		return nil, nil, []string{"Knowledge graph status unavailable: " + err.Error()}
	}
	info := &codebaseExploreGraphInfo{
		Exists:    stats.Exists,
		Disabled:  stats.Disabled,
		Stale:     stats.Stale,
		BuiltAt:   stats.BuiltAt,
		FileCount: stats.FileCount,
		NodeCount: stats.NodeCount,
		EdgeCount: stats.EdgeCount,
	}
	if stats.Embeddings != nil {
		info.EmbeddingsExists = stats.Embeddings.Exists
		info.EmbeddingsStale = stats.Embeddings.Stale
	}
	if !stats.Exists || strings.TrimSpace(objective) == "" {
		return info, nil, nil
	}
	related, err := knowledgegraph.RelatedContextFor(root, objective, clampInt(maxFiles*2, 6, 30), clampInt(maxFiles, 1, 16))
	if err != nil {
		return info, nil, []string{"Knowledge graph related context unavailable: " + err.Error()}
	}
	var suggested []string
	for _, path := range related.SuggestedReads {
		rel := normalizeExploreRelPath(root, path)
		if rel != "" {
			suggested = append(suggested, rel)
		}
	}
	info.SuggestedReads = dedupeStrings(suggested)
	return info, info.SuggestedReads, related.Warnings
}

// rankCodebaseExploreReads implements the rank codebase explore reads operation.
func rankCodebaseExploreReads(root string, files []explorer.FileInfo, objective string, focus string, maxFiles int, entryPoints []codebaseExploreEvidence, risks []codebaseExploreRisk, graphReads []string, includeSnippets bool) []codebaseExploreRead {
	entrySet := evidencePathSet(entryPoints)
	riskSet := riskPathSet(risks)
	graphSet := stringSet(graphReads)
	terms := objectiveTerms(objective)
	recentCutoff := recentFileCutoff(files)
	var candidates []codebaseExploreRead
	for _, file := range files {
		rel := filepath.ToSlash(file.Path)
		score := 0
		var reasons []string
		if graphSet[rel] {
			score += 100
			reasons = append(reasons, "knowledge graph related to objective")
		}
		if entrySet[rel] {
			score += 80
			reasons = append(reasons, "likely entry point")
		}
		if riskSet[rel] {
			score += 70
			reasons = append(reasons, "contains TODO/FIXME/HACK risk signal")
		}
		if isWorkspaceManifest(rel) {
			if focus == "stack" || focus == "all" {
				score += 70
			} else {
				score += 35
			}
			reasons = append(reasons, "workspace manifest or configuration")
		}
		if isTestPath(rel) {
			if focus == "quality" {
				score += 70
			} else {
				score += 25
			}
			reasons = append(reasons, "test coverage")
		}
		if focus == "entrypoints" && entrySet[rel] {
			score += 60
		}
		if focus == "architecture" && isArchitecturePath(rel) {
			score += 30
			reasons = append(reasons, "architecture-relevant path")
		}
		if focus == "risks" && riskSet[rel] {
			score += 30
		}
		if matchesObjectiveTerms(rel, terms) {
			score += 30
			reasons = append(reasons, "path matches objective terms")
		}
		if !recentCutoff.IsZero() && !file.ModTime.Before(recentCutoff) {
			score += 10
			reasons = append(reasons, "recently modified")
		}
		if score <= 0 {
			continue
		}
		candidates = append(candidates, codebaseExploreRead{
			Path:         rel,
			AbsolutePath: filepath.Join(root, filepath.FromSlash(rel)),
			Reason:       strings.Join(dedupeStrings(reasons), "; "),
			Score:        score,
		})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score == candidates[j].Score {
			return candidates[i].Path < candidates[j].Path
		}
		return candidates[i].Score > candidates[j].Score
	})
	if len(candidates) == 0 {
		for _, file := range files {
			candidates = append(candidates, codebaseExploreRead{
				Path:         filepath.ToSlash(file.Path),
				AbsolutePath: filepath.Join(root, filepath.FromSlash(file.Path)),
				Reason:       "representative inventoried file",
				Score:        1,
			})
			if len(candidates) >= maxFiles {
				break
			}
		}
	}
	if maxFiles > 0 && len(candidates) > maxFiles {
		candidates = candidates[:maxFiles]
	}
	if includeSnippets {
		for i := range candidates {
			candidates[i].Snippet = readExploreSnippet(root, candidates[i].Path, 0)
		}
	}
	return candidates
}

// buildCodebaseExploreEvidence implements the build codebase explore evidence operation.
func buildCodebaseExploreEvidence(root string, coverage codebaseExploreCoverage, entryPoints []codebaseExploreEvidence, commands []string, graphReads []string, limit int) []codebaseExploreEvidence {
	var evidence []codebaseExploreEvidence
	evidence = append(evidence, coverage.Configs...)
	evidence = append(evidence, coverage.Packages...)
	evidence = append(evidence, entryPoints...)
	for _, path := range graphReads {
		evidence = append(evidence, codebaseExploreEvidence{
			Kind:         "graph_suggestion",
			Path:         path,
			AbsolutePath: filepath.Join(root, filepath.FromSlash(path)),
			Reason:       "knowledge graph related context suggested this read",
		})
	}
	for _, command := range commands {
		evidence = append(evidence, codebaseExploreEvidence{
			Kind:   "verification_command",
			Path:   "",
			Reason: command,
		})
	}
	if limit > 0 && len(evidence) > limit*2 {
		evidence = evidence[:limit*2]
	}
	return evidence
}

// summarizeCodebaseExplore implements the summarize codebase explore operation.
func summarizeCodebaseExplore(root string, focus string, scopes []string, coverage codebaseExploreCoverage, reads []codebaseExploreRead, risks []codebaseExploreRisk, graph *codebaseExploreGraphInfo) string {
	scopeText := "workspace"
	if len(scopes) > 0 {
		scopeText = strings.Join(scopes, ", ")
	}
	graphText := "graph missing"
	if graph != nil {
		switch {
		case graph.Disabled:
			graphText = "graph disabled"
		case graph.Exists && graph.Stale:
			graphText = "graph stale"
		case graph.Exists:
			graphText = "graph ready"
		}
	}
	return fmt.Sprintf("Mapped %d/%d files under %s for focus=%s (%s); languages: %s; recommended reads: %d; risk signals: %d; %s.",
		coverage.FileCount,
		coverage.ScannedFileCount,
		filepath.Base(root),
		focus,
		scopeText,
		languageSummary(coverage.Languages, 4),
		len(reads),
		len(risks),
		graphText,
	)
}

// codebaseExploreNextSteps implements the codebase explore next steps operation.
func codebaseExploreNextSteps(graph *codebaseExploreGraphInfo, reads []codebaseExploreRead, risks []codebaseExploreRisk, coverage codebaseExploreCoverage) []string {
	var steps []string
	if len(reads) > 0 {
		steps = append(steps, "Read the recommended files before editing.")
	}
	if graph != nil && (!graph.Exists || graph.Stale) && !graph.Disabled {
		steps = append(steps, "Run knowledge_graph_update if deeper symbol context is needed and workspace-write tools are allowed.")
	}
	if len(coverage.Tests) == 0 {
		steps = append(steps, "Identify targeted verification commands before implementation.")
	}
	if len(risks) > 0 {
		steps = append(steps, "Inspect risk signals and decide whether they are in scope.")
	}
	if len(steps) == 0 {
		steps = append(steps, "Use targeted read_file or grep_search follow-ups for any unresolved gaps.")
	}
	return steps
}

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
