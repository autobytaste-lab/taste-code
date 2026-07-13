// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package prompt

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/explorer"
	"github.com/autobytaste-lab/tastecode-go/internal/knowledgegraph"
)

// ExplorerContextProvider supplies prompt context from a parallel codebase snapshot.
type ExplorerContextProvider struct {
	rootDir string
	runner  *explorer.Runner
	mu      sync.Mutex
	snap    *explorer.CodebaseSnapshot
}

// NewExplorerContextProvider constructs and returns explorer context provider.
func NewExplorerContextProvider(rootDir string) *ExplorerContextProvider {
	if strings.TrimSpace(rootDir) == "" {
		rootDir = "."
	}
	if abs, err := filepath.Abs(rootDir); err == nil {
		rootDir = abs
	}
	return &ExplorerContextProvider{
		rootDir: rootDir,
		runner:  explorer.NewRunner(explorer.Options{}),
	}
}

// ExplorerContextProvider.GetGitBranch returns git branch for the ExplorerContextProvider receiver.
func (p *ExplorerContextProvider) GetGitBranch() (string, error) {
	snapshot, err := p.snapshot()
	if err != nil {
		return "", err
	}
	return snapshot.Git.Branch, nil
}

// ExplorerContextProvider.GetGitStatus returns git status for the ExplorerContextProvider receiver.
func (p *ExplorerContextProvider) GetGitStatus() (string, error) {
	snapshot, err := p.snapshot()
	if err != nil {
		return "", err
	}
	return snapshot.Git.Status, nil
}

// ExplorerContextProvider.GetFileTree returns file tree for the ExplorerContextProvider receiver.
func (p *ExplorerContextProvider) GetFileTree(root string) (string, error) {
	snapshot, err := p.snapshot()
	if err != nil {
		return "", err
	}
	entries := make([]string, 0, len(snapshot.Files))
	for _, file := range snapshot.Files {
		entries = append(entries, file.Path)
		if len(entries) >= maxFileTreeEntries {
			break
		}
	}
	sort.Strings(entries)
	return strings.Join(entries, "\n"), nil
}

// ExplorerContextProvider.GetRecentFiles returns recent files for the ExplorerContextProvider
// receiver.
func (p *ExplorerContextProvider) GetRecentFiles(limit int) ([]string, error) {
	snapshot, err := p.snapshot()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	recent := append([]string(nil), snapshot.RecentFiles...)
	if len(recent) > limit {
		recent = recent[:limit]
	}
	return recent, nil
}

// ExplorerContextProvider.GetWorkspaceInfo returns workspace info for the
// ExplorerContextProvider receiver.
func (p *ExplorerContextProvider) GetWorkspaceInfo() (string, error) {
	snapshot, err := p.snapshot()
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Root directory: %s\n", snapshot.Root))
	sb.WriteString(workspacePathGuidanceForRoots(snapshot.Root, snapshot.Git.Root))
	if snapshot.Git.Root != "" {
		sb.WriteString(fmt.Sprintf("Git root: %s\n", snapshot.Git.Root))
	}
	if snapshot.Git.RecentCommits != "" {
		sb.WriteString("Recent commits:\n")
		sb.WriteString(snapshot.Git.RecentCommits + "\n")
	}
	if snapshot.Git.DiffStat != "" {
		sb.WriteString("Diff stat:\n")
		sb.WriteString(snapshot.Git.DiffStat + "\n")
	}
	if len(snapshot.Languages) > 0 {
		sb.WriteString("Languages:\n")
		langs := make([]string, 0, len(snapshot.Languages))
		for lang := range snapshot.Languages {
			langs = append(langs, lang)
		}
		sort.Strings(langs)
		for _, lang := range langs {
			sb.WriteString(fmt.Sprintf("- %s: %d files\n", lang, snapshot.Languages[lang]))
		}
	}
	if len(snapshot.Configs) > 0 {
		sb.WriteString("Config files:\n")
		for _, cfg := range snapshot.Configs {
			sb.WriteString(fmt.Sprintf("- %s (%s)\n", cfg.Path, cfg.Kind))
		}
	}
	if len(snapshot.RecentFiles) > 0 {
		sb.WriteString("Recently modified files:\n")
		for i, file := range snapshot.RecentFiles {
			if i >= 10 {
				break
			}
			sb.WriteString("- " + file + "\n")
		}
	}
	if graphInfo := p.graphWorkspaceInfo(); graphInfo != "" {
		sb.WriteString("Knowledge graph:\n")
		sb.WriteString(graphInfo + "\n")
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// ExplorerContextProvider.GetTaskContext returns task context for the ExplorerContextProvider
// receiver.
func (p *ExplorerContextProvider) GetTaskContext(query string) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", nil
	}
	stats, err := knowledgegraph.Status(p.rootDir)
	if err != nil || !stats.Exists {
		return "", err
	}
	cfg := knowledgegraph.ConfigForRoot(p.rootDir)
	maxFiles := cfg.MaxContextFiles
	if maxFiles <= 0 {
		maxFiles = 8
	}
	if maxFiles > 20 {
		maxFiles = 20
	}
	maxResults := maxFiles
	if maxResults < 8 {
		maxResults = 8
	}
	related, err := knowledgegraph.RelatedContextForWithOptions(p.rootDir, query, maxResults, maxFiles, knowledgegraph.RelatedContextOptions{
		UseEmbeddings: cfg.Embeddings.Enabled,
		Provider:      cfg.Embeddings.Provider,
		Model:         cfg.Embeddings.Model,
		BaseURL:       cfg.Embeddings.BaseURL,
	})
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Knowledge graph task context for: %s\n", singleLine(query, 180)))
	if stats.Stale {
		sb.WriteString("Graph status: stale; use this as a hint and verify with file reads.\n")
	} else {
		sb.WriteString("Graph status: fresh.\n")
	}
	if stats.Embeddings != nil {
		if stats.Embeddings.Exists {
			status := "fresh"
			if stats.Embeddings.Stale {
				status = "stale"
			}
			sb.WriteString(fmt.Sprintf("Embedding context: %s %s/%s (%s, %d vectors).\n", status, stats.Embeddings.Provider, stats.Embeddings.Model, strings.Join(related.SearchModes, "+"), stats.Embeddings.NodeCount))
		} else if stats.Embeddings.Enabled {
			sb.WriteString("Embedding context: configured but not built; run knowledge_graph_update or knowledge_graph_embed before relying on semantic context.\n")
		}
	}
	if len(related.Matches) > 0 {
		sb.WriteString("Matched symbols:\n")
		for i, match := range related.Matches {
			if i >= 6 {
				break
			}
			sb.WriteString(fmt.Sprintf("- %s %s (%s:%d)\n", match.Node.Kind, match.Node.QualifiedName, displayGraphPath(p.rootDir, match.Node.FilePath), match.Node.LineStart))
		}
	}
	if len(related.SuggestedReads) > 0 {
		sb.WriteString("Graph suggested reads:\n")
		for _, file := range related.SuggestedReads {
			sb.WriteString("- " + displayGraphPath(p.rootDir, file) + "\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// ExplorerContextProvider.Invalidate implements the invalidate operation for the
// ExplorerContextProvider receiver.
func (p *ExplorerContextProvider) Invalidate() {
	p.mu.Lock()
	p.snap = nil
	p.mu.Unlock()
	if p.runner != nil {
		p.runner.Invalidate(p.rootDir)
	}
}

// ExplorerContextProvider.graphWorkspaceInfo implements the graph workspace info operation for
// the ExplorerContextProvider receiver.
func (p *ExplorerContextProvider) graphWorkspaceInfo() string {
	stats, err := knowledgegraph.Status(p.rootDir)
	if err != nil || !stats.Exists {
		return ""
	}
	freshness := "fresh"
	if stats.Stale {
		freshness = "stale"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("- Status: %s\n", freshness))
	sb.WriteString(fmt.Sprintf("- Nodes: %d\n", stats.NodeCount))
	sb.WriteString(fmt.Sprintf("- Edges: %d\n", stats.EdgeCount))
	if stats.BuiltAt != "" {
		sb.WriteString(fmt.Sprintf("- Built at: %s\n", stats.BuiltAt))
	}
	if stats.Embeddings != nil && stats.Embeddings.Enabled {
		embeddingStatus := "missing"
		if stats.Embeddings.Exists {
			embeddingStatus = "fresh"
			if stats.Embeddings.Stale {
				embeddingStatus = "stale"
			}
		}
		sb.WriteString(fmt.Sprintf("- Embeddings: %s %s/%s (%d vectors)\n", embeddingStatus, stats.Embeddings.Provider, stats.Embeddings.Model, stats.Embeddings.NodeCount))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// displayGraphPath implements the display graph path operation.
func displayGraphPath(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(path)
}

// singleLine implements the single line operation.
func singleLine(value string, limit int) string {
	value = strings.Join(strings.Fields(value), " ")
	if limit > 0 && len([]rune(value)) > limit {
		runes := []rune(value)
		return string(runes[:limit]) + "..."
	}
	return value
}

// ExplorerContextProvider.snapshot implements the snapshot operation for the
// ExplorerContextProvider receiver.
func (p *ExplorerContextProvider) snapshot() (*explorer.CodebaseSnapshot, error) {
	p.mu.Lock()
	if p.snap != nil && time.Since(p.snap.CollectedAt) <= defaultGitContextCacheTTL {
		snapshot := p.snap.Clone()
		p.mu.Unlock()
		return snapshot, nil
	}
	p.mu.Unlock()

	snapshot, err := p.runner.Explore(context.Background(), p.rootDir)
	if err != nil && snapshot == nil {
		return nil, err
	}
	p.mu.Lock()
	p.snap = snapshot.Clone()
	p.mu.Unlock()
	return snapshot, err
}
