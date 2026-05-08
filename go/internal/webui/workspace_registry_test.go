package webui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceRegistryStartsEmptyWhenMissing(t *testing.T) {
	registry := newWorkspaceRegistry(t.TempDir())

	entries, err := registry.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %+v, want empty", entries)
	}
}

func TestWorkspaceRegistryAddPersistsAndReloads(t *testing.T) {
	configHome := t.TempDir()
	workspace := t.TempDir()
	registry := newWorkspaceRegistry(configHome)

	entry, entries, err := registry.Upsert("", workspace)
	if err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}
	if entry.Name != filepath.Base(workspace) || entry.Path != filepath.Clean(workspace) {
		t.Fatalf("entry = %+v, want name %q path %q", entry, filepath.Base(workspace), filepath.Clean(workspace))
	}
	if len(entries) != 1 || entries[0] != entry {
		t.Fatalf("entries = %+v, want saved entry", entries)
	}

	reopened := newWorkspaceRegistry(configHome)
	reloaded, err := reopened.List()
	if err != nil {
		t.Fatalf("reopened List() error = %v", err)
	}
	if len(reloaded) != 1 || reloaded[0] != entry {
		t.Fatalf("reloaded = %+v, want %+v", reloaded, entry)
	}
}

func TestWorkspaceRegistryUpsertDeduplicatesNormalizedPath(t *testing.T) {
	workspace := t.TempDir()
	registry := newWorkspaceRegistry(t.TempDir())

	first, _, err := registry.Upsert("First", workspace)
	if err != nil {
		t.Fatalf("first Upsert() error = %v", err)
	}
	second, entries, err := registry.Upsert("Second", workspace+string(os.PathSeparator))
	if err != nil {
		t.Fatalf("second Upsert() error = %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %+v, want one deduplicated entry", entries)
	}
	if second.Path != first.Path || entries[0].Path != first.Path {
		t.Fatalf("paths first=%q second=%q entries=%+v", first.Path, second.Path, entries)
	}
	if second.Name != "Second" || entries[0].Name != "Second" {
		t.Fatalf("name was not updated on duplicate add: second=%+v entries=%+v", second, entries)
	}
}

func TestWorkspaceRegistryRejectsMissingDirectory(t *testing.T) {
	registry := newWorkspaceRegistry(t.TempDir())
	missing := filepath.Join(t.TempDir(), "missing")

	_, _, err := registry.Upsert("Missing", missing)
	if err == nil {
		t.Fatal("Upsert() error = nil, want validation error")
	}
	entries, listErr := registry.List()
	if listErr != nil {
		t.Fatalf("List() error = %v", listErr)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %+v, want unchanged empty registry", entries)
	}
}

func TestWorkspaceRegistryRejectsRelativePath(t *testing.T) {
	registry := newWorkspaceRegistry(t.TempDir())

	_, _, err := registry.Upsert("Relative", "relative/path")
	if err == nil {
		t.Fatal("Upsert() error = nil, want absolute path validation error")
	}
}

func TestWorkspaceRegistryMalformedFileDegradesToEmpty(t *testing.T) {
	configHome := t.TempDir()
	path := workspaceRegistryPath(configHome)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir registry dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"workspaces": [`), 0644); err != nil {
		t.Fatalf("write malformed registry: %v", err)
	}

	entries, err := newWorkspaceRegistry(configHome).List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %+v, want empty list for malformed registry", entries)
	}
}

func TestWorkspaceRegistryWritesMinimalSchema(t *testing.T) {
	configHome := t.TempDir()
	workspace := t.TempDir()
	registry := newWorkspaceRegistry(configHome)

	if _, _, err := registry.Upsert("Project", workspace); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}
	data, err := os.ReadFile(workspaceRegistryPath(configHome))
	if err != nil {
		t.Fatalf("read registry: %v", err)
	}
	var body struct {
		Workspaces []WorkspaceEntry `json:"workspaces"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("unmarshal registry: %v", err)
	}
	if len(body.Workspaces) != 1 || body.Workspaces[0].Name != "Project" {
		t.Fatalf("registry body = %+v", body)
	}
}
