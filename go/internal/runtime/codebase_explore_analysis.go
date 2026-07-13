// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Knowledge-graph analysis, read ranking, evidence, and summaries for codebase exploration.
package runtime

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/explorer"
	"github.com/autobytaste-lab/tastecode-go/internal/knowledgegraph"
)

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
