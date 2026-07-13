// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"path/filepath"
	"testing"
)

func TestShardReplaceAndSearch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "graph.db")
	shard, err := OpenShard(path)
	if err != nil {
		t.Fatalf("OpenShard: %v", err)
	}
	defer shard.Close()
	graph := GraphData{
		Files:     []FileRecord{{Path: "main.go", Language: "go", Hash: "abc", Size: 12}},
		Nodes:     []Node{{Kind: "function", Name: "Serve", QualifiedName: "main.Serve", Path: "main.go", Language: "go", LineStart: 3, LineEnd: 9, Signature: "func Serve()"}},
		Edges:     []Edge{{Kind: "CONTAINS", SourceQualified: "file:main.go", TargetQualified: "main.Serve", Path: "main.go", Confidence: 1, SourceParser: "go"}},
		Documents: []Document{{Kind: "document", Title: "README", QualifiedName: "doc:README.md", Path: "README.md", TextExcerpt: "Serve starts the system", DocType: "markdown"}},
	}
	if err := shard.Replace(graph); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	stats, err := shard.Stats()
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if stats.NodeCount != 1 || stats.EdgeCount != 1 || stats.DocumentCount != 1 || stats.FileCount != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	results, err := shard.Search("Serve", SearchOptions{MaxResults: 10})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatalf("Search returned no results")
	}
	if results[0].RepoID != "" {
		t.Fatalf("shard search should not attach repo id before coordinator: %+v", results[0])
	}
}
