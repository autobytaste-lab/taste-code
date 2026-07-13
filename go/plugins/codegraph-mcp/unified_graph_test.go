// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"path/filepath"
	"testing"
)

func TestGenerateNodeEmbeddingsCoversAllShardNodes(t *testing.T) {
	shard, err := OpenShard(filepath.Join(t.TempDir(), "graph.db"))
	if err != nil {
		t.Fatalf("OpenShard: %v", err)
	}
	defer shard.Close()

	graph := GraphData{
		Files: []FileRecord{{Path: "main.go", Language: "go", Hash: "abc", Size: 12}},
		Nodes: []Node{
			{Kind: "package", Name: "main", QualifiedName: "sample.main", Path: "main.go", Language: "go"},
			{Kind: "function", Name: "Serve", QualifiedName: "sample.main.Serve", Path: "main.go", Language: "go"},
		},
	}
	if err := shard.Replace(graph); err != nil {
		t.Fatalf("Replace: %v", err)
	}

	if err := GenerateNodeEmbeddings(shard, "repo-a", EmbeddingConfig{Model: "local", Dimension: 16, BatchSize: 1}); err != nil {
		t.Fatalf("GenerateNodeEmbeddings: %v", err)
	}

	if got := countEmbeddingsForRepo(shard, "repo-a"); got != len(graph.Nodes) {
		t.Fatalf("embedding coverage = %d, want %d", got, len(graph.Nodes))
	}
}

func TestGenerateCrossRepoEdgesMatchesModuleImports(t *testing.T) {
	repos := []RepoIndex{
		{
			RepoID:  "service-a",
			Name:    "service-a",
			Modules: []string{"example.com/service-a"},
			Nodes: []Node{
				{Kind: "package", Name: "main", QualifiedName: "service-a.main", Path: "main.go"},
				{Kind: "function", Name: "Start", QualifiedName: "service-a.main.Start", Path: "main.go"},
			},
			Edges: []Edge{
				{Kind: "IMPORTS", SourceQualified: "service-a.main", TargetQualified: "example.com/service-b/pkg/orders", Path: "main.go", Confidence: 1},
			},
		},
		{
			RepoID:  "service-b",
			Name:    "service-b",
			Modules: []string{"example.com/service-b"},
			Nodes: []Node{
				{Kind: "package", Name: "orders", QualifiedName: "service-b.orders", Path: "pkg/orders/orders.go", LineStart: 1},
				{Kind: "function", Name: "Create", QualifiedName: "service-b.orders.Create", Path: "pkg/orders/orders.go"},
			},
		},
	}

	edges, err := GenerateCrossRepoEdges(repos)
	if err != nil {
		t.Fatalf("GenerateCrossRepoEdges: %v", err)
	}

	for _, edge := range edges {
		if edge.Kind == "IMPORTS_CROSS_REPO" &&
			edge.SourceRepoID == "service-a" &&
			edge.TargetRepoID == "service-b" &&
			edge.TargetQualifiedName == "service-b.orders" {
			return
		}
	}
	t.Fatalf("missing service-a -> service-b import edge: %+v", edges)
}
