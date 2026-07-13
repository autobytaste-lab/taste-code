// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegistryAddListShowRemove(t *testing.T) {
	dataDir := t.TempDir()
	repoRoot := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatalf("OpenRegistry: %v", err)
	}
	defer registry.Close()

	added, err := registry.AddRepo(AddRepoInput{Name: "sample", Path: repoRoot, RemoteURL: "https://example.test/repo.git", DefaultBranch: "main"})
	if err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	if added.ID == "" || added.Name != "sample" || added.RootPath != repoRoot || added.Status != "new" {
		t.Fatalf("unexpected added repo: %+v", added)
	}
	if added.ShardPath == "" {
		t.Fatalf("ShardPath is empty")
	}

	listed, err := registry.ListRepos()
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != added.ID {
		t.Fatalf("listed = %+v, want added repo", listed)
	}

	shown, err := registry.FindRepo(added.ID)
	if err != nil {
		t.Fatalf("FindRepo by id: %v", err)
	}
	if shown.Name != "sample" {
		t.Fatalf("shown.Name = %q", shown.Name)
	}
	shownByName, err := registry.FindRepo("sample")
	if err != nil {
		t.Fatalf("FindRepo by name: %v", err)
	}
	if shownByName.ID != added.ID {
		t.Fatalf("shownByName.ID = %q, want %q", shownByName.ID, added.ID)
	}

	removed, err := registry.RemoveRepo("sample", false)
	if err != nil {
		t.Fatalf("RemoveRepo: %v", err)
	}
	if removed.ID != added.ID {
		t.Fatalf("removed.ID = %q, want %q", removed.ID, added.ID)
	}
	listed, err = registry.ListRepos()
	if err != nil {
		t.Fatalf("ListRepos after remove: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("repo was not removed: %+v", listed)
	}
}

func TestRegistryRejectsDuplicateName(t *testing.T) {
	dataDir := t.TempDir()
	repoRoot := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatalf("OpenRegistry: %v", err)
	}
	defer registry.Close()
	if _, err := registry.AddRepo(AddRepoInput{Name: "dup", Path: repoRoot}); err != nil {
		t.Fatalf("first AddRepo: %v", err)
	}
	if _, err := registry.AddRepo(AddRepoInput{Name: "dup", Path: repoRoot}); err == nil {
		t.Fatalf("second AddRepo succeeded, want duplicate error")
	}
}
