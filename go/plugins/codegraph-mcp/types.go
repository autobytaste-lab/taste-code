// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import "time"

const (
	ServerName    = "codegraph-mcp"
	SchemaVersion = 1
)

type Config struct {
	Version          string
	DataDir          string
	ReposDir         string
	AllowedRoots     []string
	MaxFileBytes     int64
	IndexConcurrency int
	QueryTimeout     time.Duration
	LogLevel         string
}

type RepoRecord struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	RootPath      string `json:"root_path"`
	Category      string `json:"category,omitempty"`
	Managed       bool   `json:"managed,omitempty"`
	RemoteURL     string `json:"remote_url,omitempty"`
	DefaultBranch string `json:"default_branch,omitempty"`
	ShardPath     string `json:"shard_path"`
	Status        string `json:"status"`
	LastIndexedAt string `json:"last_indexed_at,omitempty"`
	LastCommit    string `json:"last_commit,omitempty"`
	LastError     string `json:"last_error,omitempty"`
	FileCount     int    `json:"file_count"`
	NodeCount     int    `json:"node_count"`
	EdgeCount     int    `json:"edge_count"`
	DocumentCount int    `json:"document_count"`
	SectionCount  int    `json:"section_count"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

type Node struct {
	ID              int64   `json:"id"`
	Kind            string  `json:"kind"`
	Name            string  `json:"name"`
	QualifiedName   string  `json:"qualified_name"`
	Path            string  `json:"path"`
	Language        string  `json:"language,omitempty"`
	LineStart       int     `json:"line_start,omitempty"`
	LineEnd         int     `json:"line_end,omitempty"`
	Signature       string  `json:"signature,omitempty"`
	ParentQualified string  `json:"parent_qualified_name,omitempty"`
	Hash            string  `json:"hash,omitempty"`
	IsTest          bool    `json:"is_test,omitempty"`
	Confidence      float64 `json:"confidence,omitempty"`
}

type Edge struct {
	ID              int64   `json:"id"`
	Kind            string  `json:"kind"`
	SourceQualified string  `json:"source_qualified_name"`
	TargetQualified string  `json:"target_qualified_name"`
	Path            string  `json:"path,omitempty"`
	Line            int     `json:"line,omitempty"`
	Confidence      float64 `json:"confidence"`
	SourceParser    string  `json:"source_parser,omitempty"`
	Evidence        string  `json:"evidence,omitempty"`
}

type Document struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	QualifiedName string `json:"qualified_name"`
	Path          string `json:"path"`
	LineStart     int    `json:"line_start,omitempty"`
	LineEnd       int    `json:"line_end,omitempty"`
	Anchor        string `json:"anchor,omitempty"`
	TextExcerpt   string `json:"text_excerpt,omitempty"`
	DocType       string `json:"doc_type,omitempty"`
}

type Diagnostic struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
}

type ParsedFile struct {
	Path        string
	Language    string
	Hash        string
	Nodes       []Node
	Edges       []Edge
	Documents   []Document
	Diagnostics []Diagnostic
}

type AddRepoInput struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	Category      string `json:"category,omitempty"`
	Managed       bool   `json:"managed,omitempty"`
	RemoteURL     string `json:"remote_url,omitempty"`
	DefaultBranch string `json:"default_branch,omitempty"`
	Index         bool   `json:"index,omitempty"`
}

type StatusCounts struct {
	RepoCount       int `json:"repo_count"`
	StaleRepoCount  int `json:"stale_repo_count"`
	FailedRepoCount int `json:"failed_repo_count"`
	TotalFiles      int `json:"total_files"`
}

type FileRecord struct {
	Path     string `json:"path"`
	Language string `json:"language"`
	Hash     string `json:"hash"`
	Size     int64  `json:"size"`
	IsTest   bool   `json:"is_test,omitempty"`
}

type GraphData struct {
	Files       []FileRecord `json:"files"`
	Nodes       []Node       `json:"nodes"`
	Edges       []Edge       `json:"edges"`
	Documents   []Document   `json:"documents"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

type ShardStats struct {
	FileCount     int `json:"file_count"`
	NodeCount     int `json:"node_count"`
	EdgeCount     int `json:"edge_count"`
	DocumentCount int `json:"document_count"`
	SectionCount  int `json:"section_count"`
}

type SearchOptions struct {
	Repos      []string `json:"repos,omitempty"`
	Kinds      []string `json:"kinds,omitempty"`
	Languages  []string `json:"languages,omitempty"`
	MaxResults int      `json:"max_results,omitempty"`
}

type SearchHit struct {
	RepoID        string  `json:"repo_id,omitempty"`
	RepoName      string  `json:"repo_name,omitempty"`
	Kind          string  `json:"kind"`
	Name          string  `json:"name"`
	QualifiedName string  `json:"qualified_name"`
	Path          string  `json:"path"`
	Language      string  `json:"language,omitempty"`
	LineStart     int     `json:"line_start,omitempty"`
	LineEnd       int     `json:"line_end,omitempty"`
	Excerpt       string  `json:"excerpt,omitempty"`
	Code          string  `json:"code,omitempty"`
	Score         float64 `json:"score"`
}

type SearchOutput struct {
	Query    string      `json:"query"`
	Results  []SearchHit `json:"results"`
	Count    int         `json:"count"`
	Warnings []string    `json:"warnings,omitempty"`
}

type ArchitectureOutput struct {
	Repos []RepoArchitecture `json:"repos"`
}

type RepoArchitecture struct {
	RepoID        string         `json:"repo_id"`
	RepoName      string         `json:"repo_name"`
	Languages     map[string]int `json:"languages"`
	FileCount     int            `json:"file_count"`
	NodeCount     int            `json:"node_count"`
	DocumentCount int            `json:"document_count"`
}
