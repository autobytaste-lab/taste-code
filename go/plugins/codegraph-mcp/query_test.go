// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQueryCoordinatorSearchesAcrossRepos(t *testing.T) {
	registry, err := OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	addIndexedFixtureRepo(t, registry, "one", "package main\nfunc ServeOne() {}\n")
	addIndexedFixtureRepo(t, registry, "two", "package main\nfunc ServeTwo() {}\n")

	coordinator := NewQueryCoordinator(registry)
	result, err := coordinator.Search("Serve", SearchOptions{MaxResults: 10})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(result.Results) < 2 {
		t.Fatalf("results = %+v, want hits from both repos", result.Results)
	}
	seen := map[string]bool{}
	for _, hit := range result.Results {
		seen[hit.RepoName] = true
	}
	if !seen["one"] || !seen["two"] {
		t.Fatalf("missing repo hits: %+v", seen)
	}
}

func addIndexedFixtureRepo(t *testing.T, registry *Registry, name, goSource string) RepoRecord {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(goSource), 0o644); err != nil {
		t.Fatal(err)
	}
	repo, err := registry.AddRepo(AddRepoInput{Name: name, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	indexer := NewIndexer(registry, IndexerOptions{MaxFileBytes: 1_000_000, Parsers: DefaultParsers()})
	if _, err := indexer.IndexRepo(name, false); err != nil {
		t.Fatal(err)
	}
	return repo
}
