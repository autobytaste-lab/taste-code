// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"fmt"
	"path/filepath"
	"strings"
)

// ExportGraph implements the export graph operation.
func ExportGraph(root string, includeNodes bool, includeEdges bool, maxNodes int, maxEdges int) (GraphExport, error) {
	graph, err := LoadGraphDefault(root)
	if err != nil {
		return GraphExport{}, err
	}
	if !includeNodes && !includeEdges {
		includeNodes = true
		includeEdges = true
	}
	if maxNodes <= 0 {
		maxNodes = 500
	}
	if maxEdges <= 0 {
		maxEdges = 1000
	}
	export := GraphExport{
		Format:        "tastecode.knowledge_graph.export.v1",
		SchemaVersion: graph.SchemaVersion,
		Root:          graph.Root,
		BuiltAt:       graph.BuiltAt,
		Languages:     cloneStringIntMap(graph.Languages),
		Stats: map[string]int{
			"files": len(graph.FileHashes),
			"nodes": len(graph.Nodes),
			"edges": len(graph.Edges),
		},
	}
	if includeNodes {
		export.Nodes, export.Truncated = boundedNodes(graph.Nodes, maxNodes)
	}
	if includeEdges {
		var truncated bool
		export.Edges, truncated = boundedEdges(graph.Edges, maxEdges)
		export.Truncated = export.Truncated || truncated
	}
	return export, nil
}

// SearchMulti searches for multi.
func SearchMulti(roots []string, query string, limitPerRepo int) (MultiRepoSearchOutput, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return MultiRepoSearchOutput{}, fmt.Errorf("query is required")
	}
	if len(roots) == 0 {
		return MultiRepoSearchOutput{}, fmt.Errorf("at least one root is required")
	}
	if limitPerRepo <= 0 {
		limitPerRepo = 10
	}
	output := MultiRepoSearchOutput{Query: query}
	seenRoots := map[string]bool{}
	for _, rawRoot := range roots {
		root, err := ResolveRoot(rawRoot)
		if err != nil {
			output.Results = append(output.Results, MultiRepoSearchResult{Root: strings.TrimSpace(rawRoot), Error: err.Error()})
			continue
		}
		if seenRoots[root] {
			continue
		}
		seenRoots[root] = true
		output.Roots = append(output.Roots, root)
		results, err := Search(root, query, limitPerRepo)
		repoResult := MultiRepoSearchResult{Root: root}
		if err != nil {
			repoResult.Error = err.Error()
		} else {
			repoResult.Results = results
			repoResult.Count = len(results)
			output.Count += len(results)
		}
		output.Results = append(output.Results, repoResult)
	}
	if len(output.Roots) == 0 && len(output.Results) == 0 {
		return MultiRepoSearchOutput{}, fmt.Errorf("at least one valid root is required")
	}
	return output, nil
}

// MCPManifest implements the mcp manifest operation.
func MCPManifest(root string) GraphMCPManifest {
	root = strings.TrimSpace(root)
	manifest := GraphMCPManifest{
		Name:    "tastecode-knowledge-graph",
		Version: SchemaVersion,
		Root:    root,
		Tools: []GraphToolDescriptor{
			{Name: "knowledge_graph_build", Description: "Build a local workspace graph.", Permission: "workspaceWrite"},
			{Name: "knowledge_graph_update", Description: "Refresh a stale graph when needed.", Permission: "workspaceWrite"},
			{Name: "knowledge_graph_status", Description: "Read graph freshness and coverage.", Permission: "readOnly"},
			{Name: "knowledge_graph_search", Description: "Search symbols and files in one graph.", Permission: "readOnly"},
			{Name: "knowledge_graph_query", Description: "Resolve graph relationships for a symbol or file.", Permission: "readOnly"},
			{Name: "knowledge_graph_impact", Description: "Compute impact radius from files or symbols.", Permission: "readOnly"},
			{Name: "knowledge_graph_review_context", Description: "Assemble compact review context.", Permission: "readOnly"},
			{Name: "knowledge_graph_related_context", Description: "Find task-related files and symbols.", Permission: "readOnly"},
			{Name: "knowledge_graph_architecture", Description: "Summarize graph communities and hubs.", Permission: "readOnly"},
			{Name: "knowledge_graph_embed", Description: "Build optional local graph embeddings.", Permission: "workspaceWrite"},
			{Name: "knowledge_graph_semantic_search", Description: "Search optional local graph embeddings.", Permission: "readOnly"},
			{Name: "knowledge_graph_export", Description: "Export bounded graph data for MCP/resource adapters.", Permission: "readOnly"},
			{Name: "knowledge_graph_multi_search", Description: "Search multiple opted-in graph roots.", Permission: "readOnly"},
			{Name: "knowledge_graph_mcp_manifest", Description: "Describe the graph tool surface for MCP adapters.", Permission: "readOnly"},
		},
	}
	if root != "" {
		manifest.Resources = []string{
			"tastecode://knowledge-graph/" + filepath.ToSlash(root) + "/status",
			"tastecode://knowledge-graph/" + filepath.ToSlash(root) + "/export",
		}
	}
	return manifest
}

// boundedNodes implements the bounded nodes operation.
func boundedNodes(nodes []Node, max int) ([]Node, bool) {
	if max <= 0 || max >= len(nodes) {
		return append([]Node(nil), nodes...), false
	}
	return append([]Node(nil), nodes[:max]...), true
}

// boundedEdges implements the bounded edges operation.
func boundedEdges(edges []Edge, max int) ([]Edge, bool) {
	if max <= 0 || max >= len(edges) {
		return append([]Edge(nil), edges...), false
	}
	return append([]Edge(nil), edges[:max]...), true
}
