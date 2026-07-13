// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/knowledgegraph"
)

type knowledgeGraphRootInput struct {
	CWD   string `json:"cwd,omitempty"`
	Root  string `json:"root,omitempty"`
	Force bool   `json:"force,omitempty"`
}

type knowledgeGraphSearchInput struct {
	CWD        string `json:"cwd,omitempty"`
	Root       string `json:"root,omitempty"`
	Query      string `json:"query"`
	MaxResults int    `json:"max_results,omitempty"`
}

type knowledgeGraphQueryInput struct {
	CWD   string `json:"cwd,omitempty"`
	Root  string `json:"root,omitempty"`
	Query string `json:"query"`
}

type knowledgeGraphImpactInput struct {
	CWD     string   `json:"cwd,omitempty"`
	Root    string   `json:"root,omitempty"`
	Files   []string `json:"files,omitempty"`
	Symbols []string `json:"symbols,omitempty"`
	Depth   int      `json:"depth,omitempty"`
}

type knowledgeGraphContextInput struct {
	CWD          string   `json:"cwd,omitempty"`
	Root         string   `json:"root,omitempty"`
	Query        string   `json:"query,omitempty"`
	Files        []string `json:"files,omitempty"`
	Symbols      []string `json:"symbols,omitempty"`
	Depth        int      `json:"depth,omitempty"`
	MaxResults   int      `json:"max_results,omitempty"`
	MaxFiles     int      `json:"max_files,omitempty"`
	UseSemantic  *bool    `json:"use_semantic,omitempty"`
	Provider     string   `json:"provider,omitempty"`
	Model        string   `json:"model,omitempty"`
	BaseURL      string   `json:"base_url,omitempty"`
	BaseURLAlt   string   `json:"baseURL,omitempty"`
	BaseURLCamel string   `json:"baseUrl,omitempty"`
}

type knowledgeGraphArchitectureInput struct {
	CWD            string `json:"cwd,omitempty"`
	Root           string `json:"root,omitempty"`
	MaxCommunities int    `json:"max_communities,omitempty"`
	MaxHubs        int    `json:"max_hubs,omitempty"`
}

type knowledgeGraphEmbeddingInput struct {
	CWD          string `json:"cwd,omitempty"`
	Root         string `json:"root,omitempty"`
	Query        string `json:"query,omitempty"`
	Provider     string `json:"provider,omitempty"`
	Model        string `json:"model,omitempty"`
	BaseURL      string `json:"base_url,omitempty"`
	BaseURLAlt   string `json:"baseURL,omitempty"`
	BaseURLCamel string `json:"baseUrl,omitempty"`
	Dimensions   int    `json:"dimensions,omitempty"`
	MaxResults   int    `json:"max_results,omitempty"`
}

type knowledgeGraphExportInput struct {
	CWD          string `json:"cwd,omitempty"`
	Root         string `json:"root,omitempty"`
	IncludeNodes bool   `json:"include_nodes,omitempty"`
	IncludeEdges bool   `json:"include_edges,omitempty"`
	MaxNodes     int    `json:"max_nodes,omitempty"`
	MaxEdges     int    `json:"max_edges,omitempty"`
}

type knowledgeGraphMultiSearchInput struct {
	CWD        string   `json:"cwd,omitempty"`
	Roots      []string `json:"roots,omitempty"`
	Query      string   `json:"query"`
	MaxResults int      `json:"max_results,omitempty"`
}

// handleKnowledgeGraphBuildBuiltin implements the handle knowledge graph build builtin operation.
func handleKnowledgeGraphBuildBuiltin(input string) (string, error) {
	var params knowledgeGraphRootInput
	if err := json.Unmarshal([]byte(input), &params); err != nil && strings.TrimSpace(input) != "" {
		params.Root = strings.TrimSpace(input)
	}
	root := firstKnowledgeGraphRoot(params.Root, params.CWD)
	_, result, err := knowledgegraph.Build(root)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphUpdateBuiltin implements the handle knowledge graph update builtin operation.
func handleKnowledgeGraphUpdateBuiltin(input string) (string, error) {
	var params knowledgeGraphRootInput
	if err := json.Unmarshal([]byte(input), &params); err != nil && strings.TrimSpace(input) != "" {
		params.Root = strings.TrimSpace(input)
	}
	result, err := knowledgegraph.Update(firstKnowledgeGraphRoot(params.Root, params.CWD), params.Force)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphStatusBuiltin implements the handle knowledge graph status builtin operation.
func handleKnowledgeGraphStatusBuiltin(input string) (string, error) {
	var params knowledgeGraphRootInput
	if err := json.Unmarshal([]byte(input), &params); err != nil && strings.TrimSpace(input) != "" {
		params.Root = strings.TrimSpace(input)
	}
	stats, err := knowledgegraph.Status(firstKnowledgeGraphRoot(params.Root, params.CWD))
	if err != nil {
		return "", err
	}
	return toJSON(stats)
}

// handleKnowledgeGraphSearchBuiltin implements the handle knowledge graph search builtin operation.
func handleKnowledgeGraphSearchBuiltin(input string) (string, error) {
	var params knowledgeGraphSearchInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("knowledge_graph_search requires JSON input: %w", err)
	}
	results, err := knowledgegraph.Search(firstKnowledgeGraphRoot(params.Root, params.CWD), params.Query, params.MaxResults)
	if err != nil {
		return "", err
	}
	return toJSON(map[string]interface{}{
		"query":   strings.TrimSpace(params.Query),
		"results": results,
		"count":   len(results),
	})
}

// handleKnowledgeGraphQueryBuiltin implements the handle knowledge graph query builtin operation.
func handleKnowledgeGraphQueryBuiltin(input string) (string, error) {
	var params knowledgeGraphQueryInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("knowledge_graph_query requires JSON input: %w", err)
	}
	result, err := knowledgegraph.Query(firstKnowledgeGraphRoot(params.Root, params.CWD), params.Query)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphImpactBuiltin implements the handle knowledge graph impact builtin operation.
func handleKnowledgeGraphImpactBuiltin(input string) (string, error) {
	var params knowledgeGraphImpactInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("knowledge_graph_impact requires JSON input: %w", err)
	}
	result, err := knowledgegraph.Impact(firstKnowledgeGraphRoot(params.Root, params.CWD), params.Files, params.Symbols, params.Depth)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphReviewContextBuiltin implements the handle knowledge graph review
// context builtin operation.
func handleKnowledgeGraphReviewContextBuiltin(input string) (string, error) {
	var params knowledgeGraphContextInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("knowledge_graph_review_context requires JSON input: %w", err)
	}
	result, err := knowledgegraph.ReviewContextFor(firstKnowledgeGraphRoot(params.Root, params.CWD), params.Files, params.Symbols, params.Depth, params.MaxFiles)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphRelatedContextBuiltin implements the handle knowledge graph related
// context builtin operation.
func handleKnowledgeGraphRelatedContextBuiltin(input string) (string, error) {
	var params knowledgeGraphContextInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("knowledge_graph_related_context requires JSON input: %w", err)
	}
	root := firstKnowledgeGraphRoot(params.Root, params.CWD)
	options := knowledgeGraphRelatedContextOptions(root, params)
	if params.MaxFiles <= 0 {
		if maxFiles := knowledgegraph.ConfigForRoot(root).MaxContextFiles; maxFiles > 0 {
			params.MaxFiles = maxFiles
		}
	}
	result, err := knowledgegraph.RelatedContextForWithOptions(root, params.Query, params.MaxResults, params.MaxFiles, options)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphArchitectureBuiltin implements the handle knowledge graph architecture
// builtin operation.
func handleKnowledgeGraphArchitectureBuiltin(input string) (string, error) {
	var params knowledgeGraphArchitectureInput
	if err := json.Unmarshal([]byte(input), &params); err != nil && strings.TrimSpace(input) != "" {
		params.Root = strings.TrimSpace(input)
	}
	result, err := knowledgegraph.ArchitectureOverviewFor(firstKnowledgeGraphRoot(params.Root, params.CWD), params.MaxCommunities, params.MaxHubs)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphEmbedBuiltin implements the handle knowledge graph embed builtin operation.
func handleKnowledgeGraphEmbedBuiltin(input string) (string, error) {
	var params knowledgeGraphEmbeddingInput
	if err := json.Unmarshal([]byte(input), &params); err != nil && strings.TrimSpace(input) != "" {
		params.Root = strings.TrimSpace(input)
	}
	root := firstKnowledgeGraphRoot(params.Root, params.CWD)
	params = applyKnowledgeGraphEmbeddingSettings(root, params)
	result, err := knowledgegraph.BuildEmbeddingsWithOptions(root, params.Provider, params.Model, firstKnowledgeGraphRoot(params.BaseURL, params.BaseURLAlt, params.BaseURLCamel), params.Dimensions)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphSemanticSearchBuiltin implements the handle knowledge graph semantic
// search builtin operation.
func handleKnowledgeGraphSemanticSearchBuiltin(input string) (string, error) {
	var params knowledgeGraphEmbeddingInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("knowledge_graph_semantic_search requires JSON input: %w", err)
	}
	root := firstKnowledgeGraphRoot(params.Root, params.CWD)
	params = applyKnowledgeGraphEmbeddingSettings(root, params)
	result, err := knowledgegraph.SearchEmbeddingsWithOptions(root, params.Query, params.Provider, params.Model, firstKnowledgeGraphRoot(params.BaseURL, params.BaseURLAlt, params.BaseURLCamel), params.MaxResults)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphExportBuiltin implements the handle knowledge graph export builtin operation.
func handleKnowledgeGraphExportBuiltin(input string) (string, error) {
	var params knowledgeGraphExportInput
	if err := json.Unmarshal([]byte(input), &params); err != nil && strings.TrimSpace(input) != "" {
		params.Root = strings.TrimSpace(input)
	}
	result, err := knowledgegraph.ExportGraph(firstKnowledgeGraphRoot(params.Root, params.CWD), params.IncludeNodes, params.IncludeEdges, params.MaxNodes, params.MaxEdges)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphMultiSearchBuiltin implements the handle knowledge graph multi search
// builtin operation.
func handleKnowledgeGraphMultiSearchBuiltin(input string) (string, error) {
	var params knowledgeGraphMultiSearchInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("knowledge_graph_multi_search requires JSON input: %w", err)
	}
	roots := append([]string(nil), params.Roots...)
	if len(roots) == 0 {
		if root := firstKnowledgeGraphRoot(params.CWD); root != "" {
			roots = append(roots, root)
		}
	}
	result, err := knowledgegraph.SearchMulti(roots, params.Query, params.MaxResults)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// handleKnowledgeGraphMCPManifestBuiltin implements the handle knowledge graph mcp manifest
// builtin operation.
func handleKnowledgeGraphMCPManifestBuiltin(input string) (string, error) {
	var params knowledgeGraphRootInput
	if err := json.Unmarshal([]byte(input), &params); err != nil && strings.TrimSpace(input) != "" {
		params.Root = strings.TrimSpace(input)
	}
	return toJSON(knowledgegraph.MCPManifest(firstKnowledgeGraphRoot(params.Root, params.CWD)))
}

// firstKnowledgeGraphRoot implements the first knowledge graph root operation.
func firstKnowledgeGraphRoot(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// applyKnowledgeGraphEmbeddingSettings implements the apply knowledge graph embedding settings
// operation.
func applyKnowledgeGraphEmbeddingSettings(root string, params knowledgeGraphEmbeddingInput) knowledgeGraphEmbeddingInput {
	settings := knowledgegraph.ConfigForRoot(root).Embeddings
	if !settings.Enabled {
		return params
	}
	if strings.TrimSpace(params.Provider) == "" {
		params.Provider = settings.Provider
	}
	if strings.TrimSpace(params.Model) == "" {
		params.Model = settings.Model
	}
	if strings.TrimSpace(params.BaseURL) == "" && strings.TrimSpace(params.BaseURLAlt) == "" && strings.TrimSpace(params.BaseURLCamel) == "" {
		params.BaseURL = settings.BaseURL
	}
	if params.Dimensions <= 0 {
		params.Dimensions = settings.Dimensions
	}
	return params
}

// knowledgeGraphRelatedContextOptions implements the knowledge graph related context options
// operation.
func knowledgeGraphRelatedContextOptions(root string, params knowledgeGraphContextInput) knowledgegraph.RelatedContextOptions {
	cfg := knowledgegraph.ConfigForRoot(root)
	useSemantic := cfg.Embeddings.Enabled
	if params.UseSemantic != nil {
		useSemantic = *params.UseSemantic
	}
	provider := params.Provider
	model := params.Model
	baseURL := firstKnowledgeGraphRoot(params.BaseURL, params.BaseURLAlt, params.BaseURLCamel)
	if strings.TrimSpace(provider) == "" {
		provider = cfg.Embeddings.Provider
	}
	if strings.TrimSpace(model) == "" {
		model = cfg.Embeddings.Model
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = cfg.Embeddings.BaseURL
	}
	return knowledgegraph.RelatedContextOptions{
		UseEmbeddings: useSemantic,
		Provider:      provider,
		Model:         model,
		BaseURL:       baseURL,
	}
}
