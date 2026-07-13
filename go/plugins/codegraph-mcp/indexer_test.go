// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

func TestIndexerIndexesOpenWebUISvelteChatComposerForFilesAndSearch(t *testing.T) {
	dataDir := t.TempDir()
	repoRoot := filepath.Join(t.TempDir(), "open-webui")
	chatPath := filepath.Join(repoRoot, "src", "lib", "components", "chat", "Chat.svelte")
	if err := os.MkdirAll(filepath.Dir(chatPath), 0o755); err != nil {
		t.Fatal(err)
	}
	content := `<script lang="ts">
	import MessageInput from './MessageInput.svelte';
	export let chatId: string;
</script>

<div data-testid="chat-composer">
	<MessageInput />
	<textarea id="chat-input" name="prompt"></textarea>
</div>
`
	if err := os.WriteFile(chatPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	registry, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	if _, err := registry.AddRepo(AddRepoInput{Name: "reference/open-webui", Path: repoRoot}); err != nil {
		t.Fatal(err)
	}
	indexer := NewIndexer(registry, IndexerOptions{MaxFileBytes: 1_000_000, Parsers: DefaultParsers()})
	result, err := indexer.IndexRepo("reference/open-webui", false)
	if err != nil {
		t.Fatalf("IndexRepo: %v", err)
	}
	if result.FileCount != 1 {
		t.Fatalf("FileCount = %d, want 1; warnings=%+v", result.FileCount, result.Warnings)
	}
	for _, warning := range result.Warnings {
		if warning.Code == "parse_error" {
			t.Fatalf("unexpected parse error for Svelte file: %+v", warning)
		}
	}

	coordinator := NewQueryCoordinator(registry)
	filesByPath, err := coordinator.Files([]string{"reference/open-webui"}, "chat", 10)
	if err != nil {
		t.Fatalf("Files path filter: %v", err)
	}
	assertFileListed(t, filesByPath, "src/lib/components/chat/Chat.svelte")

	filesByLanguage, err := coordinator.Files([]string{"reference/open-webui"}, "svelte", 10)
	if err != nil {
		t.Fatalf("Files language filter: %v", err)
	}
	assertFileListed(t, filesByLanguage, "src/lib/components/chat/Chat.svelte")

	search, err := coordinator.Search("Chat", SearchOptions{Repos: []string{"reference/open-webui"}, Languages: []string{"svelte"}, MaxResults: 10})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	foundFileNode := false
	for _, hit := range search.Results {
		if hit.Kind == "file" && hit.Path == "src/lib/components/chat/Chat.svelte" && hit.Language == "svelte" {
			foundFileNode = true
			break
		}
	}
	if !foundFileNode {
		t.Fatalf("missing searchable Svelte file node in results: %+v", search.Results)
	}
}

func assertFileListed(t *testing.T, out FilesOutput, wantPath string) {
	t.Helper()
	for _, repo := range out.Repos {
		for _, file := range repo.Files {
			if file.Path == wantPath {
				return
			}
		}
	}
	t.Fatalf("missing indexed file %q in %+v", wantPath, out)
}
