// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestServiceCreateWritesTasteCodeSkill verifies the behavior covered by service create writes
// taste code skill.
func TestServiceCreateWritesTasteCodeSkill(t *testing.T) {
	root := t.TempDir()
	svc := NewService(root)

	entry, err := svc.Create(CreateRequest{
		Name:        "API Reviewer",
		Description: "Review API changes",
		Markdown:    "# API Reviewer\n\nCheck endpoints.",
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	wantPath := filepath.Join(root, ".tastecode", "skills", "api-reviewer", "SKILL.md")
	if entry.Path != wantPath {
		t.Fatalf("entry path = %q, want %q", entry.Path, wantPath)
	}
	if !entry.Editable || entry.Source != "project" || entry.ReadOnly {
		t.Fatalf("entry mutability/source = editable %v readonly %v source %q", entry.Editable, entry.ReadOnly, entry.Source)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("read created file: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "name: API Reviewer") || !strings.Contains(content, "# API Reviewer") {
		t.Fatalf("created content missing frontmatter/body:\n%s", content)
	}
}

// TestServiceCreateRejectsTraversalSlug verifies the behavior covered by service create
// rejects traversal slug.
func TestServiceCreateRejectsTraversalSlug(t *testing.T) {
	svc := NewService(t.TempDir())
	_, err := svc.Create(CreateRequest{Name: "../escape", Markdown: "# Escape"})
	if err == nil {
		t.Fatal("Create succeeded for traversal name")
	}
	if !strings.Contains(err.Error(), "safe skill name") {
		t.Fatalf("error = %v, want safe skill name", err)
	}
}

// TestServiceListAndGetDetail verifies the behavior covered by service list and get detail.
func TestServiceListAndGetDetail(t *testing.T) {
	root := t.TempDir()
	svc := NewService(root)
	created, err := svc.Create(CreateRequest{Name: "API Reviewer", Description: "Review APIs", Markdown: "# API Reviewer"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	entries, err := svc.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var found CatalogEntry
	for _, entry := range entries {
		if entry.ID == created.ID {
			found = entry
			break
		}
	}
	if found.ID == "" {
		t.Fatalf("created entry %q not found in %#v", created.ID, entries)
	}
	if !found.Editable || found.ReadOnly {
		t.Fatalf("entry = %#v, created = %#v", found, created)
	}

	detail, err := svc.Get(created.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if detail.Markdown == "" || !strings.Contains(detail.Markdown, "# API Reviewer") {
		t.Fatalf("detail markdown = %q", detail.Markdown)
	}
}

// TestServiceUpdateAndDeleteOnlyTasteCodeProjectSkill verifies the behavior covered by service
// update and delete only taste code project skill.
func TestServiceUpdateAndDeleteOnlyTasteCodeProjectSkill(t *testing.T) {
	root := t.TempDir()
	svc := NewService(root)
	created, err := svc.Create(CreateRequest{Name: "Local Skill", Markdown: "# Local Skill"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	updated, err := svc.Update(created.ID, UpdateRequest{Markdown: "---\nname: Local Skill\n---\n\n# Changed\n"})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !strings.Contains(updated.Markdown, "# Changed") {
		t.Fatalf("updated markdown = %q", updated.Markdown)
	}

	legacyDir := filepath.Join(root, ".claude", "skills", "legacy")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "SKILL.md"), []byte("---\nname: Legacy\n---\n\n# Legacy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacyEntries, err := svc.List()
	if err != nil {
		t.Fatalf("List legacy: %v", err)
	}
	var legacyID string
	for _, entry := range legacyEntries {
		if entry.Name == "Legacy" {
			legacyID = entry.ID
			if entry.Editable || !entry.ReadOnly {
				t.Fatalf("legacy entry should be read-only: %#v", entry)
			}
		}
	}
	if legacyID == "" {
		t.Fatalf("legacy skill not listed: %#v", legacyEntries)
	}
	if _, err := svc.Update(legacyID, UpdateRequest{Markdown: "# Nope"}); err == nil {
		t.Fatal("Update succeeded for read-only legacy skill")
	}
	if err := svc.Delete(legacyID); err == nil {
		t.Fatal("Delete succeeded for read-only legacy skill")
	}

	if err := svc.Delete(created.ID); err != nil {
		t.Fatalf("Delete project skill: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".tastecode", "skills", "local-skill")); !os.IsNotExist(err) {
		t.Fatalf("project skill dir still exists or stat failed: %v", err)
	}
}

// TestServiceCopyReadOnlySkillToProject verifies the behavior covered by service copy read
// only skill to project.
func TestServiceCopyReadOnlySkillToProject(t *testing.T) {
	root := t.TempDir()
	legacyDir := filepath.Join(root, ".claude", "skills", "legacy")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "SKILL.md"), []byte("---\nname: Legacy\ndescription: Old skill\n---\n\n# Legacy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService(root)
	entries, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	var legacyID string
	for _, entry := range entries {
		if entry.Name == "Legacy" {
			legacyID = entry.ID
		}
	}
	if legacyID == "" {
		t.Fatal("missing legacy skill")
	}

	copied, err := svc.Copy(legacyID, CopyRequest{Name: "Legacy Copy"})
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if copied.ID != "project:legacy-copy" || !copied.Editable {
		t.Fatalf("copied = %#v", copied)
	}
	if _, err := os.Stat(filepath.Join(root, ".tastecode", "skills", "legacy-copy", "SKILL.md")); err != nil {
		t.Fatalf("copied file missing: %v", err)
	}
}

// TestServiceListIncludesBundledAutoByTasteWhenAssetsPresent verifies the behavior covered by
// service list includes bundled AutoByTaste when assets present.
func TestServiceListIncludesBundledAutoByTasteWhenAssetsPresent(t *testing.T) {
	root := t.TempDir()
	assets := filepath.Join(root, "assets", "skills", "writing-plans")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "SKILL.md"), []byte("---\nname: writing-plans\ndescription: Write plans\n---\n\n# Writing Plans\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService(root)
	entries, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name == "writing-plans" {
			if entry.ID != "bundled:AutoByTaste:writing-plans" || entry.Source != "bundled" || !entry.ReadOnly || entry.Editable {
				t.Fatalf("bundled entry = %#v", entry)
			}
			detail, err := svc.Get(entry.ID)
			if err != nil {
				t.Fatalf("Get bundled skill: %v", err)
			}
			if !strings.Contains(detail.Markdown, "# Writing Plans") || detail.ID != entry.ID {
				t.Fatalf("bundled detail = %#v", detail)
			}
			return
		}
	}
	t.Fatalf("writing-plans not found in entries: %#v", entries)
}

// TestServiceListIncludesBundledPluginSkills verifies the behavior covered by service list
// includes bundled plugin skills.
func TestServiceListIncludesBundledPluginSkills(t *testing.T) {
	root := t.TempDir()
	skills := map[string]string{
		filepath.Join(root, "plugins", "officeskills", "assets", "skills", "documents", "SKILL.md"):    "---\nname: documents\ndescription: Work with DOCX files\n---\n\n# Documents\n",
		filepath.Join(root, "plugins", "officeskills", "assets", "skills", "spreadsheets", "SKILL.md"): "---\nname: spreadsheets\ndescription: Work with spreadsheets\n---\n\n# Spreadsheets\n",
	}
	for path, contents := range skills {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	svc := NewService(root)
	entries, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]CatalogEntry{}
	for _, entry := range entries {
		found[entry.ID] = entry
	}
	for _, id := range []string{"bundled:officeskills:documents", "bundled:officeskills:spreadsheets"} {
		entry, ok := found[id]
		if !ok {
			t.Fatalf("%s not found in entries: %#v", id, entries)
		}
		if entry.Source != "bundled" || entry.Origin != "bundled officeskills" || !entry.ReadOnly || entry.Editable {
			t.Fatalf("entry %s = %#v", id, entry)
		}
		detail, err := svc.Get(id)
		if err != nil {
			t.Fatalf("Get(%s): %v", id, err)
		}
		if detail.ID != id || !strings.Contains(detail.Markdown, "# ") {
			t.Fatalf("detail %s = %#v", id, detail)
		}
	}
}

// TestServiceListIncludesCheckoutBundledSkillsFromAnyWorkspace verifies the behavior covered
// by service list includes checkout bundled skills from any workspace.
func TestServiceListIncludesCheckoutBundledSkillsFromAnyWorkspace(t *testing.T) {
	svc := NewService(t.TempDir())
	entries, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]CatalogEntry{}
	for _, entry := range entries {
		found[entry.ID] = entry
	}
	for _, id := range []string{
		"bundled:officeskills:documents",
		"bundled:officeskills:spreadsheets",
		"bundled:officeskills:presentations",
		"bundled:officeskills:gmail",
		"bundled:AutoByTaste:writing-plans",
	} {
		entry, ok := found[id]
		if !ok {
			t.Fatalf("%s not found in bundled entries", id)
		}
		if entry.Source != "bundled" || !entry.ReadOnly || entry.Editable {
			t.Fatalf("entry %s = %#v", id, entry)
		}
	}
}
