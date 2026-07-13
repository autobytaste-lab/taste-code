// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const SchemaVersion = 1

// DefaultGraphDir implements the default graph dir operation.
func DefaultGraphDir(root string) string {
	if dir := configuredGraphDir(root); dir != "" {
		return dir
	}
	return filepath.Join(root, ".tastecode", "graph")
}

// DefaultIndexPath implements the default index path operation.
func DefaultIndexPath(root string) string {
	return filepath.Join(DefaultGraphDir(root), "graph.json")
}

// DefaultDBPath implements the default db path operation.
func DefaultDBPath(root string) string {
	return filepath.Join(DefaultGraphDir(root), "graph.db")
}

// ResolveRoot resolves root.
func ResolveRoot(root string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	return filepath.Abs(root)
}

// SaveGraph persists data for graph.
func SaveGraph(path string, graph *Graph) error {
	if graph == nil {
		return fmt.Errorf("graph is nil")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadGraph loads data for graph.
func LoadGraph(path string) (*Graph, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var graph Graph
	if err := json.Unmarshal(data, &graph); err != nil {
		return nil, err
	}
	if graph.Languages == nil {
		graph.Languages = map[string]int{}
	}
	if graph.FileHashes == nil {
		graph.FileHashes = map[string]string{}
	}
	return &graph, nil
}

// Build builds the data needed by build.
func Build(root string) (*Graph, BuildResult, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return nil, BuildResult{}, err
	}
	if !GraphEnabled(root) {
		return nil, BuildResult{}, fmt.Errorf("knowledge graph is disabled by .tastecode/settings.json")
	}
	files, err := collectSourceFiles(root)
	if err != nil {
		return nil, BuildResult{}, err
	}
	builder := newGraphBuilder(root)
	parseFiles(builder, files)
	graph := &Graph{
		SchemaVersion: SchemaVersion,
		Root:          root,
		BuiltAt:       nowRFC3339(),
		Nodes:         builder.nodes,
		Edges:         builder.edges,
		Languages:     builder.languages,
		FileHashes:    builder.fileHashes,
	}
	dbPath := DefaultDBPath(root)
	if err := SaveGraphDB(root, graph); err != nil {
		return nil, BuildResult{}, err
	}
	indexPath := DefaultIndexPath(root)
	_ = SaveGraph(indexPath, graph)
	return graph, BuildResult{
		Root:      root,
		IndexPath: dbPath,
		DBPath:    dbPath,
		FileCount: len(files),
		NodeCount: len(graph.Nodes),
		EdgeCount: len(graph.Edges),
		BuiltAt:   graph.BuiltAt,
	}, nil
}

// newGraphBuilder implements the new graph builder operation.
func newGraphBuilder(root string) *graphBuilder {
	return &graphBuilder{
		root:       root,
		nodeByQN:   map[string]Node{},
		edgeSeen:   map[string]bool{},
		languages:  map[string]int{},
		fileHashes: map[string]string{},
	}
}

// parseFiles implements the parse files operation.
func parseFiles(builder *graphBuilder, files []string) {
	for _, file := range files {
		language := sourceLanguage(file)
		var parseErr error
		switch language {
		case "go":
			parseErr = builder.parseGoFile(file)
		case "typescript", "javascript", "python":
			parseErr = builder.parseLightweightFile(file, language)
		default:
			builder.addFileOnly(file, language)
			continue
		}
		if parseErr != nil {
			builder.addFileOnly(file, language)
		}
	}
}

// Update updates update.
func Update(root string, force bool) (UpdateResult, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return UpdateResult{}, err
	}
	cfg := ConfigForRoot(root)
	before, err := Status(root)
	if err != nil {
		return UpdateResult{}, err
	}
	result := UpdateResult{
		Root:         root,
		IndexPath:    DefaultDBPath(root),
		DBPath:       DefaultDBPath(root),
		StatusBefore: before,
	}
	reason := "fresh"
	switch {
	case force:
		reason = "forced"
	case !before.Exists:
		reason = "graph_missing"
	case before.Stale:
		reason = "stale"
	default:
		if embeddingShouldAutoUpdate(cfg, before.Embeddings, force) {
			result.Reason = embeddingUpdateReason(before.Embeddings)
			embeddingBuild, embeddingErr := BuildEmbeddingsWithOptions(root, cfg.Embeddings.Provider, cfg.Embeddings.Model, cfg.Embeddings.BaseURL, cfg.Embeddings.Dimensions)
			if embeddingErr != nil {
				result.EmbeddingError = embeddingErr.Error()
			} else {
				result.Updated = true
				result.EmbeddingBuild = &embeddingBuild
			}
			after, statusErr := Status(root)
			if statusErr != nil {
				return UpdateResult{}, statusErr
			}
			result.StatusAfter = after
			return result, nil
		}
		result.Reason = reason
		result.StatusAfter = before
		return result, nil
	}
	var build BuildResult
	if reason == "stale" {
		build, err = updateIncremental(root)
	} else {
		_, build, err = Build(root)
	}
	if err != nil {
		return UpdateResult{}, err
	}
	after, err := Status(root)
	if err != nil {
		return UpdateResult{}, err
	}
	result.Updated = true
	result.Reason = reason
	result.StatusAfter = after
	result.Build = &build
	if embeddingShouldAutoUpdate(cfg, after.Embeddings, force) {
		embeddingBuild, embeddingErr := BuildEmbeddingsWithOptions(root, cfg.Embeddings.Provider, cfg.Embeddings.Model, cfg.Embeddings.BaseURL, cfg.Embeddings.Dimensions)
		if embeddingErr != nil {
			result.EmbeddingError = embeddingErr.Error()
		} else {
			result.EmbeddingBuild = &embeddingBuild
			after, err = Status(root)
			if err != nil {
				return UpdateResult{}, err
			}
			result.StatusAfter = after
		}
	}
	return result, nil
}

// embeddingShouldAutoUpdate implements the embedding should auto update operation.
func embeddingShouldAutoUpdate(cfg Config, status *EmbeddingStats, force bool) bool {
	if !cfg.Embeddings.Enabled || !cfg.AutoUpdate {
		return false
	}
	if force {
		return true
	}
	return status != nil && status.Stale
}

// embeddingUpdateReason implements the embedding update reason operation.
func embeddingUpdateReason(status *EmbeddingStats) string {
	if status == nil || strings.TrimSpace(status.Reason) == "" {
		return "embeddings_stale"
	}
	switch status.Reason {
	case "missing":
		return "embeddings_missing"
	default:
		return "embeddings_" + status.Reason
	}
}

type graphChanges struct {
	Changed   []string
	Untracked []string
	Missing   []string
}

// detectChanges implements the detect changes operation.
func detectChanges(root string, graph *Graph) (graphChanges, error) {
	files, err := collectSourceFiles(root)
	if err != nil {
		return graphChanges{}, err
	}
	current := map[string]string{}
	var changes graphChanges
	for _, file := range files {
		hash, err := fileHash(file)
		if err != nil {
			continue
		}
		current[file] = hash
		if prior, ok := graph.FileHashes[file]; !ok {
			changes.Untracked = append(changes.Untracked, file)
		} else if prior != hash {
			changes.Changed = append(changes.Changed, file)
		}
	}
	for file := range graph.FileHashes {
		if _, ok := current[file]; !ok {
			changes.Missing = append(changes.Missing, file)
		}
	}
	sort.Strings(changes.Changed)
	sort.Strings(changes.Untracked)
	sort.Strings(changes.Missing)
	return changes, nil
}

// updateIncremental implements the update incremental operation.
func updateIncremental(root string) (BuildResult, error) {
	graph, err := LoadGraphDefault(root)
	if err != nil {
		return BuildResult{}, err
	}
	changes, err := detectChanges(root, graph)
	if err != nil {
		return BuildResult{}, err
	}
	filesToParse := append([]string{}, changes.Changed...)
	filesToParse = append(filesToParse, changes.Untracked...)
	sort.Strings(filesToParse)
	affected := map[string]bool{}
	for _, file := range changes.Changed {
		affected[file] = true
	}
	for _, file := range changes.Untracked {
		affected[file] = true
	}
	for _, file := range changes.Missing {
		affected[file] = true
	}

	builder := newGraphBuilder(root)
	parseFiles(builder, filesToParse)

	removedQualified := map[string]bool{}
	for _, node := range graph.Nodes {
		if affected[node.FilePath] {
			removedQualified[node.QualifiedName] = true
		}
	}

	mergedNodes := make([]Node, 0, len(graph.Nodes)+len(builder.nodes))
	existingQualified := map[string]bool{}
	for _, node := range graph.Nodes {
		if affected[node.FilePath] {
			continue
		}
		mergedNodes = append(mergedNodes, node)
		existingQualified[node.QualifiedName] = true
	}
	for _, node := range builder.nodes {
		if existingQualified[node.QualifiedName] {
			continue
		}
		mergedNodes = append(mergedNodes, node)
		existingQualified[node.QualifiedName] = true
	}

	mergedEdges := make([]Edge, 0, len(graph.Edges)+len(builder.edges))
	for _, edge := range graph.Edges {
		if affected[edge.FilePath] || removedQualified[edge.SourceQualified] || removedQualified[edge.TargetQualified] {
			continue
		}
		mergedEdges = append(mergedEdges, edge)
	}
	mergedEdges = append(mergedEdges, builder.edges...)

	reassignGraphIDs(mergedNodes, mergedEdges)
	graph.Nodes = mergedNodes
	graph.Edges = mergedEdges
	graph.BuiltAt = nowRFC3339()
	graph.FileHashes = mergeFileHashes(graph.FileHashes, builder.fileHashes, changes)
	graph.Languages = languagesFromHashes(graph.FileHashes)

	if err := SaveGraphDB(root, graph); err != nil {
		return BuildResult{}, err
	}
	_ = SaveGraph(DefaultIndexPath(root), graph)
	return BuildResult{
		Root:      root,
		IndexPath: DefaultDBPath(root),
		DBPath:    DefaultDBPath(root),
		FileCount: len(filesToParse) + len(changes.Missing),
		NodeCount: len(graph.Nodes),
		EdgeCount: len(graph.Edges),
		BuiltAt:   graph.BuiltAt,
	}, nil
}

// reassignGraphIDs implements the reassign graph i ds operation.
func reassignGraphIDs(nodes []Node, edges []Edge) {
	for i := range nodes {
		nodes[i].ID = i + 1
	}
	for i := range edges {
		edges[i].ID = i + 1
	}
}

// mergeFileHashes implements the merge file hashes operation.
func mergeFileHashes(existing, parsed map[string]string, changes graphChanges) map[string]string {
	merged := make(map[string]string, len(existing)+len(parsed))
	for file, hash := range existing {
		merged[file] = hash
	}
	for _, file := range changes.Changed {
		delete(merged, file)
	}
	for _, file := range changes.Missing {
		delete(merged, file)
	}
	for file, hash := range parsed {
		merged[file] = hash
	}
	return merged
}

// languagesFromHashes implements the languages from hashes operation.
func languagesFromHashes(hashes map[string]string) map[string]int {
	languages := map[string]int{}
	for file := range hashes {
		if language := sourceLanguage(file); language != "" {
			languages[language]++
		}
	}
	return languages
}

// Status implements the status operation.
func Status(root string) (Stats, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return Stats{}, err
	}
	indexPath := DefaultIndexPath(root)
	dbPath := DefaultDBPath(root)
	cfg := ConfigForRoot(root)
	if !cfg.Enabled {
		return Stats{Exists: false, Disabled: true, Root: root, IndexPath: indexPath, DBPath: dbPath}, nil
	}
	graph, err := LoadGraphDefault(root)
	if err != nil {
		if os.IsNotExist(err) {
			return Stats{Exists: false, Root: root, IndexPath: indexPath, DBPath: dbPath}, nil
		}
		return Stats{}, err
	}
	stats := Stats{
		Exists:    true,
		Root:      root,
		IndexPath: dbPath,
		DBPath:    dbPath,
		BuiltAt:   graph.BuiltAt,
		FileCount: len(graph.FileHashes),
		NodeCount: len(graph.Nodes),
		EdgeCount: len(graph.Edges),
		Languages: cloneStringIntMap(graph.Languages),
	}
	changes, err := detectChanges(root, graph)
	if err != nil {
		return stats, nil
	}
	stats.UntrackedFiles = len(changes.Untracked)
	stats.ChangedFiles = len(changes.Changed)
	stats.MissingFiles = len(changes.Missing)
	stats.Stale = stats.MissingFiles > 0 || stats.ChangedFiles > 0 || stats.UntrackedFiles > 0
	if cfg.Embeddings.Enabled {
		embeddingStats, embeddingErr := embeddingStatusForConfig(root, cfg, stats.NodeCount, stats.Stale)
		if embeddingErr == nil {
			stats.Embeddings = &embeddingStats
		}
	}
	return stats, nil
}

// Search searches for search.
func Search(root, query string, limit int) ([]SearchResult, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(DefaultDBPath(root)); err == nil {
		return SearchDB(root, query, limit)
	}
	graph, err := LoadGraphDefault(root)
	if err != nil {
		return nil, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}
	if limit <= 0 {
		limit = 20
	}
	results := searchGraphNodes(graph.Nodes, query, limit)
	return results, nil
}

// sortSearchResults implements the sort search results operation.
func sortSearchResults(results []SearchResult) {
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].Node.QualifiedName < results[j].Node.QualifiedName
		}
		return results[i].Score > results[j].Score
	})
}

// scoreNode implements the score node operation.
func scoreNode(node Node, query string) (float64, string) {
	name := strings.ToLower(node.Name)
	qn := strings.ToLower(node.QualifiedName)
	path := strings.ToLower(node.FilePath)
	signature := strings.ToLower(node.Signature)
	switch {
	case name == query:
		return 100, "name"
	case strings.Contains(name, query):
		return 80, "name"
	case strings.Contains(qn, query):
		return 60, "qualified_name"
	case strings.Contains(path, query):
		return 40, "file_path"
	case signature != "" && strings.Contains(signature, query):
		return 30, "signature"
	default:
		return 0, ""
	}
}

// collectSourceFiles implements the collect source files operation.
func collectSourceFiles(root string) ([]string, error) {
	files := []string{}
	allowed := allowedLanguageSet(root)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == root {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() && shouldSkipDir(name, path) {
			return filepath.SkipDir
		}
		language := sourceLanguage(path)
		if entry.IsDir() || language == "" {
			return nil
		}
		if len(allowed) > 0 && !allowed[language] {
			return nil
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil
		}
		files = append(files, abs)
		return nil
	})
	sort.Strings(files)
	return files, err
}

// collectGoFiles implements the collect go files operation.
func collectGoFiles(root string) ([]string, error) {
	files, err := collectSourceFiles(root)
	if err != nil {
		return nil, err
	}
	goFiles := make([]string, 0, len(files))
	for _, file := range files {
		if sourceLanguage(file) == "go" {
			goFiles = append(goFiles, file)
		}
	}
	return goFiles, nil
}

// sourceLanguage implements the source language operation.
func sourceLanguage(path string) string {
	name := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(name, ".test.ts") || strings.HasSuffix(name, ".spec.ts") ||
		strings.HasSuffix(name, ".test.tsx") || strings.HasSuffix(name, ".spec.tsx") {
		return "typescript"
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		if strings.HasSuffix(name, ".d.ts") {
			return ""
		}
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".py":
		return "python"
	default:
		return ""
	}
}

// shouldSkipDir implements the should skip dir operation.
func shouldSkipDir(name, path string) bool {
	switch name {
	case ".git", "node_modules", "vendor", "dist", "build", "out", "target", ".venv", "venv", "__pycache__":
		return true
	case "graph":
		return strings.Contains(path, filepath.Join(".tastecode", "graph"))
	default:
		return false
	}
}

// fileHash implements the file hash operation.
func fileHash(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// cloneStringIntMap implements the clone string int map operation.
func cloneStringIntMap(values map[string]int) map[string]int {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]int, len(values))
	for k, v := range values {
		cloned[k] = v
	}
	return cloned
}
