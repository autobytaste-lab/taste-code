// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

func mvpKnowledgeGraphToolSpecs() []ToolSpec {
	return []ToolSpec{
		{
			Name:               "knowledge_graph_build",
			Description:        "Build the local code knowledge graph index for the workspace.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":  map[string]interface{}{"type": "string"},
					"root": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_update",
			Description:        "Refresh the local code knowledge graph only when it is missing, stale, or explicitly forced.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":   map[string]interface{}{"type": "string"},
					"root":  map[string]interface{}{"type": "string"},
					"force": map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_status",
			Description:        "Inspect whether the local code knowledge graph exists and whether it is stale.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":  map[string]interface{}{"type": "string"},
					"root": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_search",
			Description:        "Search the local code knowledge graph for files, packages, types, functions, methods, and tests.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"cwd":         map[string]interface{}{"type": "string"},
					"root":        map[string]interface{}{"type": "string"},
					"query":       map[string]interface{}{"type": "string"},
					"max_results": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_query",
			Description:        "Query graph relationships for a file or symbol, including callers, callees, imports, tests, and contained nodes.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"cwd":   map[string]interface{}{"type": "string"},
					"root":  map[string]interface{}{"type": "string"},
					"query": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_impact",
			Description:        "Compute impacted symbols, files, and tests from changed files or symbols.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":     map[string]interface{}{"type": "string"},
					"root":    map[string]interface{}{"type": "string"},
					"files":   map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"symbols": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"depth":   map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 5},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_review_context",
			Description:        "Build compact review context from changed files or symbols using graph impact analysis.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":       map[string]interface{}{"type": "string"},
					"root":      map[string]interface{}{"type": "string"},
					"files":     map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"symbols":   map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"depth":     map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 5},
					"max_files": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_related_context",
			Description:        "Find graph-ranked files and symbols related to a natural language task or code query.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"cwd":          map[string]interface{}{"type": "string"},
					"root":         map[string]interface{}{"type": "string"},
					"query":        map[string]interface{}{"type": "string"},
					"max_results":  map[string]interface{}{"type": "integer", "minimum": 1},
					"max_files":    map[string]interface{}{"type": "integer", "minimum": 1},
					"use_semantic": map[string]interface{}{"type": "boolean", "description": "When true, blend configured graph embeddings into related context if an embedding index exists."},
					"provider":     map[string]interface{}{"type": "string", "description": "Optional embedding provider override for semantic context."},
					"model":        map[string]interface{}{"type": "string", "description": "Optional embedding model override for semantic context."},
					"base_url":     map[string]interface{}{"type": "string"},
					"baseUrl":      map[string]interface{}{"type": "string"},
					"baseURL":      map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_architecture",
			Description:        "Summarize graph communities, language coverage, hub symbols, and likely entry points.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":             map[string]interface{}{"type": "string"},
					"root":            map[string]interface{}{"type": "string"},
					"max_communities": map[string]interface{}{"type": "integer", "minimum": 1},
					"max_hubs":        map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_embed",
			Description:        "Build optional node embeddings for semantic graph search. Supports local-hash and OpenAI-compatible embedding endpoints.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":        map[string]interface{}{"type": "string"},
					"root":       map[string]interface{}{"type": "string"},
					"provider":   map[string]interface{}{"type": "string", "description": "Supports local-hash and openai-compatible."},
					"model":      map[string]interface{}{"type": "string"},
					"base_url":   map[string]interface{}{"type": "string"},
					"baseUrl":    map[string]interface{}{"type": "string"},
					"baseURL":    map[string]interface{}{"type": "string"},
					"dimensions": map[string]interface{}{"type": "integer", "minimum": 16, "maximum": 1024},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_semantic_search",
			Description:        "Search optional local node embeddings. Use normal knowledge_graph_search when embeddings are not built.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"cwd":         map[string]interface{}{"type": "string"},
					"root":        map[string]interface{}{"type": "string"},
					"query":       map[string]interface{}{"type": "string"},
					"provider":    map[string]interface{}{"type": "string"},
					"model":       map[string]interface{}{"type": "string"},
					"base_url":    map[string]interface{}{"type": "string"},
					"baseUrl":     map[string]interface{}{"type": "string"},
					"baseURL":     map[string]interface{}{"type": "string"},
					"max_results": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_export",
			Description:        "Export bounded graph data for MCP/resource adapters or offline inspection.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":           map[string]interface{}{"type": "string"},
					"root":          map[string]interface{}{"type": "string"},
					"include_nodes": map[string]interface{}{"type": "boolean"},
					"include_edges": map[string]interface{}{"type": "boolean"},
					"max_nodes":     map[string]interface{}{"type": "integer", "minimum": 1},
					"max_edges":     map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_multi_search",
			Description:        "Search symbols and files across explicitly provided graph roots.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"roots", "query"},
				"properties": map[string]interface{}{
					"cwd":         map[string]interface{}{"type": "string"},
					"roots":       map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"query":       map[string]interface{}{"type": "string"},
					"max_results": map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "knowledge_graph_mcp_manifest",
			Description:        "Describe TasteCode knowledge graph tools and resources for thin MCP adapters.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"cwd":  map[string]interface{}{"type": "string"},
					"root": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
	}
}
