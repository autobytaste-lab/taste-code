// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type IndexerOptions struct {
	MaxFileBytes int64
	Parsers      []Parser
}

type IndexResult struct {
	Repo          RepoRecord   `json:"repo"`
	FileCount     int          `json:"file_count"`
	NodeCount     int          `json:"node_count"`
	EdgeCount     int          `json:"edge_count"`
	DocumentCount int          `json:"document_count"`
	SectionCount  int          `json:"section_count"`
	DurationMS    int64        `json:"duration_ms"`
	Warnings      []Diagnostic `json:"warnings,omitempty"`
}

type Indexer struct {
	registry *Registry
	opts     IndexerOptions
}

func NewIndexer(registry *Registry, opts IndexerOptions) *Indexer {
	if opts.MaxFileBytes <= 0 {
		opts.MaxFileBytes = 1_000_000
	}
	if len(opts.Parsers) == 0 {
		opts.Parsers = DefaultParsers()
	}
	return &Indexer{registry: registry, opts: opts}
}

func (i *Indexer) IndexRepo(idOrName string, force bool) (IndexResult, error) {
	started := time.Now()
	repo, err := i.registry.FindRepo(idOrName)
	if err != nil {
		return IndexResult{}, err
	}
	candidates, diagnostics, err := DiscoverFiles(repo.RootPath, DiscoverOptions{MaxFileBytes: i.opts.MaxFileBytes})
	if err != nil {
		repo.Status = "failed"
		repo.LastError = err.Error()
		_ = i.registry.UpdateRepoStatus(repo)
		return IndexResult{}, err
	}
	graph := GraphData{Diagnostics: diagnostics}
	for _, candidate := range candidates {
		parsed, err := i.parseCandidate(context.Background(), repo, candidate)
		if err != nil {
			graph.Diagnostics = append(graph.Diagnostics, Diagnostic{Path: candidate.RelPath, Code: "parse_error", Message: err.Error()})
			continue
		}
		graph.Files = append(graph.Files, FileRecord{Path: candidate.RelPath, Language: candidate.Language, Hash: parsed.Hash, Size: candidate.Size, IsTest: candidate.IsTest})
		graph.Nodes = append(graph.Nodes, ensureFileNode(candidate, parsed)...)
		graph.Edges = append(graph.Edges, parsed.Edges...)
		graph.Documents = append(graph.Documents, parsed.Documents...)
		graph.Diagnostics = append(graph.Diagnostics, parsed.Diagnostics...)
	}
	if err := os.MkdirAll(filepath.Dir(repo.ShardPath), 0o755); err != nil {
		return IndexResult{}, err
	}
	shard, err := OpenShard(repo.ShardPath)
	if err != nil {
		return IndexResult{}, err
	}
	defer shard.Close()
	if err := shard.Replace(graph); err != nil {
		repo.Status = "failed"
		repo.LastError = err.Error()
		_ = i.registry.UpdateRepoStatus(repo)
		return IndexResult{}, err
	}
	stats, err := shard.Stats()
	if err != nil {
		return IndexResult{}, err
	}
	repo.Status = "indexed"
	repo.LastError = ""
	repo.LastIndexedAt = time.Now().UTC().Format(time.RFC3339)
	repo.FileCount = stats.FileCount
	repo.NodeCount = stats.NodeCount
	repo.EdgeCount = stats.EdgeCount
	repo.DocumentCount = stats.DocumentCount
	repo.SectionCount = stats.SectionCount
	if err := i.registry.UpdateRepoStatus(repo); err != nil {
		return IndexResult{}, err
	}
	return IndexResult{Repo: repo, FileCount: stats.FileCount, NodeCount: stats.NodeCount, EdgeCount: stats.EdgeCount, DocumentCount: stats.DocumentCount, SectionCount: stats.SectionCount, DurationMS: time.Since(started).Milliseconds(), Warnings: graph.Diagnostics}, nil
}

func (i *Indexer) parseCandidate(ctx context.Context, repo RepoRecord, candidate FileCandidate) (ParsedFile, error) {
	for _, parser := range i.opts.Parsers {
		if parser.CanParse(candidate) {
			return parser.Parse(ctx, repo, candidate)
		}
	}
	return ParsedFile{}, fmt.Errorf("unsupported_file: %s", candidate.RelPath)
}

func ensureFileNode(candidate FileCandidate, parsed ParsedFile) []Node {
	fileQ := pathQualified("file", candidate.RelPath)
	for _, node := range parsed.Nodes {
		if node.Kind == "file" && node.QualifiedName == fileQ {
			return parsed.Nodes
		}
	}
	nodes := make([]Node, 0, len(parsed.Nodes)+1)
	nodes = append(nodes, Node{
		Kind:          "file",
		Name:          baseName(candidate.RelPath),
		QualifiedName: fileQ,
		Path:          candidate.RelPath,
		Language:      candidate.Language,
		LineStart:     1,
		LineEnd:       1,
		Hash:          parsed.Hash,
		IsTest:        candidate.IsTest,
		Confidence:    1,
	})
	nodes = append(nodes, parsed.Nodes...)
	return nodes
}
