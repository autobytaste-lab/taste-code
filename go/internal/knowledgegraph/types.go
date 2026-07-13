// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

type Node struct {
	ID            int    `json:"id"`
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	QualifiedName string `json:"qualified_name"`
	FilePath      string `json:"file_path"`
	LineStart     int    `json:"line_start,omitempty"`
	LineEnd       int    `json:"line_end,omitempty"`
	Language      string `json:"language,omitempty"`
	ParentName    string `json:"parent_name,omitempty"`
	Signature     string `json:"signature,omitempty"`
	IsTest        bool   `json:"is_test,omitempty"`
	FileHash      string `json:"file_hash,omitempty"`
}

type Edge struct {
	ID              int     `json:"id"`
	Kind            string  `json:"kind"`
	SourceQualified string  `json:"source_qualified"`
	TargetQualified string  `json:"target_qualified"`
	FilePath        string  `json:"file_path"`
	Line            int     `json:"line,omitempty"`
	Confidence      float64 `json:"confidence"`
	ConfidenceTier  string  `json:"confidence_tier"`
}

type Graph struct {
	SchemaVersion int               `json:"schema_version"`
	Root          string            `json:"root"`
	BuiltAt       string            `json:"built_at"`
	Nodes         []Node            `json:"nodes"`
	Edges         []Edge            `json:"edges"`
	Languages     map[string]int    `json:"languages"`
	FileHashes    map[string]string `json:"file_hashes"`
}

type Stats struct {
	Exists         bool            `json:"exists"`
	Root           string          `json:"root,omitempty"`
	IndexPath      string          `json:"index_path,omitempty"`
	DBPath         string          `json:"db_path,omitempty"`
	BuiltAt        string          `json:"built_at,omitempty"`
	FileCount      int             `json:"file_count"`
	NodeCount      int             `json:"node_count"`
	EdgeCount      int             `json:"edge_count"`
	Languages      map[string]int  `json:"languages,omitempty"`
	Stale          bool            `json:"stale"`
	Disabled       bool            `json:"disabled,omitempty"`
	MissingFiles   int             `json:"missing_files,omitempty"`
	ChangedFiles   int             `json:"changed_files,omitempty"`
	UntrackedFiles int             `json:"untracked_files,omitempty"`
	Embeddings     *EmbeddingStats `json:"embeddings,omitempty"`
}

type SearchResult struct {
	Node  Node    `json:"node"`
	Score float64 `json:"score"`
	Match string  `json:"match"`
}

type BuildResult struct {
	Root      string `json:"root"`
	IndexPath string `json:"index_path"`
	DBPath    string `json:"db_path"`
	FileCount int    `json:"file_count"`
	NodeCount int    `json:"node_count"`
	EdgeCount int    `json:"edge_count"`
	BuiltAt   string `json:"built_at"`
}

type UpdateResult struct {
	Root           string                `json:"root"`
	IndexPath      string                `json:"index_path"`
	DBPath         string                `json:"db_path"`
	Updated        bool                  `json:"updated"`
	Reason         string                `json:"reason"`
	StatusBefore   Stats                 `json:"status_before"`
	StatusAfter    Stats                 `json:"status_after"`
	Build          *BuildResult          `json:"build,omitempty"`
	EmbeddingBuild *EmbeddingBuildResult `json:"embedding_build,omitempty"`
	EmbeddingError string                `json:"embedding_error,omitempty"`
}

type QueryResult struct {
	Query     string `json:"query"`
	Resolved  []Node `json:"resolved"`
	Callers   []Edge `json:"callers,omitempty"`
	Callees   []Edge `json:"callees,omitempty"`
	Imports   []Edge `json:"imports,omitempty"`
	Importers []Edge `json:"importers,omitempty"`
	Tests     []Node `json:"tests,omitempty"`
	Contains  []Node `json:"contains,omitempty"`
	Files     []Node `json:"files,omitempty"`
}

type ImpactSeed struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type ImpactFile struct {
	FilePath    string   `json:"file_path"`
	Score       float64  `json:"score"`
	Reasons     []string `json:"reasons,omitempty"`
	MinDistance int      `json:"min_distance"`
}

type ImpactResult struct {
	Seeds        []ImpactSeed `json:"seeds"`
	Depth        int          `json:"depth"`
	Nodes        []Node       `json:"nodes"`
	Edges        []Edge       `json:"edges"`
	Files        []ImpactFile `json:"files"`
	Tests        []Node       `json:"tests,omitempty"`
	MissingSeeds []ImpactSeed `json:"missing_seeds,omitempty"`
}

type ReviewContext struct {
	Impact         ImpactResult `json:"impact"`
	SuggestedReads []string     `json:"suggested_reads"`
	RiskSignals    []string     `json:"risk_signals,omitempty"`
}

type RelatedContext struct {
	Query          string         `json:"query"`
	Matches        []SearchResult `json:"matches"`
	ExpandedNodes  []Node         `json:"expanded_nodes,omitempty"`
	SuggestedReads []string       `json:"suggested_reads"`
	SearchModes    []string       `json:"search_modes,omitempty"`
	Warnings       []string       `json:"warnings,omitempty"`
}

type ArchitectureOverview struct {
	Root        string           `json:"root"`
	BuiltAt     string           `json:"built_at,omitempty"`
	Languages   map[string]int   `json:"languages,omitempty"`
	Communities []GraphCommunity `json:"communities"`
	Hubs        []GraphHub       `json:"hubs,omitempty"`
	EntryPoints []Node           `json:"entry_points,omitempty"`
	Stats       map[string]int   `json:"stats"`
}

type GraphCommunity struct {
	Name        string   `json:"name"`
	FileCount   int      `json:"file_count"`
	NodeCount   int      `json:"node_count"`
	EdgeCount   int      `json:"edge_count"`
	Languages   []string `json:"languages,omitempty"`
	SampleFiles []string `json:"sample_files,omitempty"`
}

type GraphHub struct {
	Node        Node `json:"node"`
	InDegree    int  `json:"in_degree"`
	OutDegree   int  `json:"out_degree"`
	TotalDegree int  `json:"total_degree"`
}

type EmbeddingBuildResult struct {
	Root       string `json:"root"`
	DBPath     string `json:"db_path"`
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	Dimensions int    `json:"dimensions"`
	NodeCount  int    `json:"node_count"`
	BuiltAt    string `json:"built_at"`
}

type EmbeddingStats struct {
	Enabled    bool   `json:"enabled"`
	Exists     bool   `json:"exists"`
	Provider   string `json:"provider,omitempty"`
	Model      string `json:"model,omitempty"`
	BaseURL    string `json:"base_url,omitempty"`
	Dimensions int    `json:"dimensions,omitempty"`
	NodeCount  int    `json:"node_count,omitempty"`
	BuiltAt    string `json:"built_at,omitempty"`
	Stale      bool   `json:"stale"`
	Reason     string `json:"reason,omitempty"`
}

type EmbeddingSearchResult struct {
	Query      string         `json:"query"`
	Provider   string         `json:"provider"`
	Model      string         `json:"model"`
	Dimensions int            `json:"dimensions"`
	Results    []SearchResult `json:"results"`
	Count      int            `json:"count"`
}

type RelatedContextOptions struct {
	UseEmbeddings bool
	Provider      string
	Model         string
	BaseURL       string
}

type GraphExport struct {
	Format        string         `json:"format"`
	SchemaVersion int            `json:"schema_version"`
	Root          string         `json:"root"`
	BuiltAt       string         `json:"built_at,omitempty"`
	Languages     map[string]int `json:"languages,omitempty"`
	Stats         map[string]int `json:"stats"`
	Nodes         []Node         `json:"nodes,omitempty"`
	Edges         []Edge         `json:"edges,omitempty"`
	Truncated     bool           `json:"truncated,omitempty"`
}

type MultiRepoSearchResult struct {
	Root    string         `json:"root"`
	Results []SearchResult `json:"results,omitempty"`
	Count   int            `json:"count"`
	Error   string         `json:"error,omitempty"`
}

type MultiRepoSearchOutput struct {
	Query   string                  `json:"query"`
	Roots   []string                `json:"roots"`
	Results []MultiRepoSearchResult `json:"results"`
	Count   int                     `json:"count"`
}

type GraphToolDescriptor struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Permission  string `json:"permission"`
}

type GraphMCPManifest struct {
	Name      string                `json:"name"`
	Version   int                   `json:"version"`
	Root      string                `json:"root,omitempty"`
	Tools     []GraphToolDescriptor `json:"tools"`
	Resources []string              `json:"resources,omitempty"`
}
