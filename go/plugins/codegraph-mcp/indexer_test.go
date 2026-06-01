package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIndexerIndexesRepoIntoShardAndUpdatesRegistry(t *testing.T) {
	dataDir := t.TempDir()
	repoRoot := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "main.go"), []byte("package main\nfunc Serve() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "README.md"), []byte("# Repo\nSee `main.go`.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	registry, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	repo, err := registry.AddRepo(AddRepoInput{Name: "repo", Path: repoRoot})
	if err != nil {
		t.Fatal(err)
	}

	indexer := NewIndexer(registry, IndexerOptions{MaxFileBytes: 1_000_000, Parsers: DefaultParsers()})
	result, err := indexer.IndexRepo("repo", false)
	if err != nil {
		t.Fatalf("IndexRepo: %v", err)
	}
	if result.Repo.ID != repo.ID || result.FileCount != 2 || result.NodeCount == 0 || result.DocumentCount == 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	updated, err := registry.FindRepo("repo")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != "indexed" || updated.LastIndexedAt == "" {
		t.Fatalf("registry not updated: %+v", updated)
	}
	shard, err := OpenShard(updated.ShardPath)
	if err != nil {
		t.Fatal(err)
	}
	defer shard.Close()
	hits, err := shard.Search("Serve", SearchOptions{MaxResults: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 {
		t.Fatalf("indexed shard has no Serve hit")
	}
}
