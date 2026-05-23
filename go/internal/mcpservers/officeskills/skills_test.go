package officeskills

import (
	"path/filepath"
	"testing"
)

const testRoot = "/Users/dev/autobytaste/taste-code/go/plugins/officeskills"

func TestStoreDiscoversBundledSkills(t *testing.T) {
	store := NewStore(testRoot)
	entries, err := store.Discover()
	if err != nil {
		t.Fatalf("discover failed: %v", err)
	}
	if len(entries) < 5 {
		t.Fatalf("expected bundled skills, got %d", len(entries))
	}
	foundDocuments := false
	for _, entry := range entries {
		if entry.Name == "documents" {
			foundDocuments = true
			if filepath.Base(entry.Path) != "SKILL.md" {
				t.Fatalf("unexpected path: %s", entry.Path)
			}
		}
	}
	if !foundDocuments {
		t.Fatalf("expected documents skill in %#v", entries)
	}
}

func TestLoadRunAndSearch(t *testing.T) {
	store := NewStore(testRoot)
	skill, err := store.Load("documents")
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if skill.Name != "documents" || skill.Content == "" || skill.SourceType != "vendored" {
		t.Fatalf("unexpected skill: %#v", skill)
	}

	run, err := store.Run("documents", "smoke test")
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if run.Prompt == "" || !contains(run.Prompt, "smoke test") || !contains(run.Prompt, "documents") {
		t.Fatalf("unexpected prompt: %s", run.Prompt)
	}

	matches, err := store.Search("document", 2)
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(matches) == 0 {
		t.Fatalf("expected search matches")
	}
}

func TestCleanNameRejectsPaths(t *testing.T) {
	if _, err := CleanName("../documents"); err == nil {
		t.Fatalf("expected path name to be rejected")
	}
	if got, err := CleanName("documents.md"); err != nil || got != "documents" {
		t.Fatalf("unexpected clean name: %q %v", got, err)
	}
}

func TestStatusShape(t *testing.T) {
	store := NewStore(testRoot)
	status, err := store.Status()
	if err != nil {
		t.Fatalf("status failed: %v", err)
	}
	if status["source_type"] != "vendored" {
		t.Fatalf("unexpected status: %#v", status)
	}
	if status["mcp_command"] != ServerCommand {
		t.Fatalf("expected mcp command %q, got %#v", ServerCommand, status["mcp_command"])
	}
}

func contains(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && index(haystack, needle) >= 0)
}

func index(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
