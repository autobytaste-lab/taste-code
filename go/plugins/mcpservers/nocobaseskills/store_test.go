// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package nocobaseskills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreListLoadSearchRun(t *testing.T) {
	root := makeNocoBaseSkillRoot(t)
	store := NewStore(root)

	skills, err := store.List(10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(skills) != 2 {
		t.Fatalf("len(skills) = %d", len(skills))
	}

	loaded, err := store.Load("build-nocobase-project")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Description != "Plan and build a complete NocoBase project from product requirements." {
		t.Fatalf("description = %q", loaded.Description)
	}
	if !strings.Contains(loaded.Content, "collections") {
		t.Fatalf("expected full content, got %q", loaded.Content)
	}

	matches, err := store.Search("plugin actions", 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(matches) != 1 || matches[0].Name != "nocobase-plugin-development" {
		t.Fatalf("unexpected matches: %#v", matches)
	}

	run, err := store.Run("build-nocobase-project", "CRM with approvals")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	prompt := run["prompt"].(string)
	if !strings.Contains(prompt, "Use the bundled NocoBase skill `build-nocobase-project`") || !strings.Contains(prompt, "CRM with approvals") {
		t.Fatalf("unexpected prompt: %s", prompt)
	}
}

func TestStoreRejectsPathEscapingSkillName(t *testing.T) {
	store := NewStore(makeNocoBaseSkillRoot(t))
	if _, err := store.Load("../secret"); err == nil {
		t.Fatalf("expected invalid skill name error")
	}
}

func TestStatusReportsUpstreamsAndTools(t *testing.T) {
	store := NewStore(makeNocoBaseSkillRoot(t))
	status, err := store.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status["state"] != "ready" || status["server"] != ServerName {
		t.Fatalf("unexpected status: %#v", status)
	}
	tools := status["tools"].([]string)
	if len(tools) != len(MCPToolNames) {
		t.Fatalf("tools = %#v", tools)
	}
}

func makeNocoBaseSkillRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeNocoBaseSkill(t, root, "build-nocobase-project", "Plan and build a complete NocoBase project from product requirements.", "Design collections, relations, roles, workflows, and pages.")
	writeNocoBaseSkill(t, root, "nocobase-plugin-development", "Build custom NocoBase plugins with server and client packages.", "Implement plugin actions, providers, custom blocks, and integration hooks.")
	return root
}

func writeNocoBaseSkill(t *testing.T, root, name, description, body string) {
	t.Helper()
	dir := filepath.Join(root, "assets", "skills", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: " + name + "\ndescription: " + description + "\n---\n# " + name + "\n\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
