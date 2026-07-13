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

// TestMarketplaceCatalogScansClaudePluginManifestAndSkills verifies the behavior covered by
// marketplace catalog scans claude plugin manifest and skills.
func TestMarketplaceCatalogScansClaudePluginManifestAndSkills(t *testing.T) {
	workspace := t.TempDir()
	repo := makeMarketplaceFixtureRepo(t)
	svc := NewMarketplaceService(workspace)

	catalog, err := svc.Catalog(MarketplaceCatalogRequest{Repository: repo, Ref: "fixture"})
	if err != nil {
		t.Fatalf("Catalog: %v", err)
	}
	if catalog.Source != "local" || catalog.Ref != "fixture" {
		t.Fatalf("catalog source/ref = %q/%q", catalog.Source, catalog.Ref)
	}
	if len(catalog.Bundles) != 1 || catalog.Bundles[0].Name != "example-skills" {
		t.Fatalf("bundles = %#v", catalog.Bundles)
	}
	if len(catalog.Skills) != 2 {
		t.Fatalf("skills = %#v", catalog.Skills)
	}
	found := map[string]MarketplaceSkillEntry{}
	for _, skill := range catalog.Skills {
		found[skill.Path] = skill
	}
	mcp := found["skills/mcp-builder"]
	if mcp.Name != "mcp-builder" || mcp.Bundle != "example-skills" || !mcp.HasScripts || !mcp.HasAssets {
		t.Fatalf("mcp skill = %#v", mcp)
	}
	if !strings.Contains(strings.Join(mcp.Warnings, "\n"), "executable") {
		t.Fatalf("mcp warnings = %#v", mcp.Warnings)
	}
	simple := found["skills/simple"]
	if simple.Name != "simple" || simple.Description != "A simple skill" || simple.Bundle != "" {
		t.Fatalf("simple skill = %#v", simple)
	}
}

// TestMarketplaceInstallCopiesWholeSkillDirectoryToTasteCodeSkills verifies the behavior
// covered by marketplace install copies whole skill directory to taste code skills.
func TestMarketplaceInstallCopiesWholeSkillDirectoryToTasteCodeSkills(t *testing.T) {
	workspace := t.TempDir()
	repo := makeMarketplaceFixtureRepo(t)
	svc := NewMarketplaceService(workspace)

	result, err := svc.Install(MarketplaceInstallRequest{
		Repository: repo,
		Ref:        "fixture",
		Skills:     []string{"skills/mcp-builder"},
	})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(result.Installed) != 1 {
		t.Fatalf("installed = %#v", result.Installed)
	}
	entry := result.Installed[0]
	if entry.ID != "project:mcp-builder" || entry.Source != "project" || !entry.Editable || entry.ReadOnly {
		t.Fatalf("entry = %#v", entry)
	}
	installedDir := filepath.Join(workspace, ".tastecode", "skills", "mcp-builder")
	for _, rel := range []string{"SKILL.md", "scripts/build.py", "reference/guide.md", "LICENSE.txt", ".tastecode-origin.json"} {
		if _, err := os.Stat(filepath.Join(installedDir, rel)); err != nil {
			t.Fatalf("installed file %s missing: %v", rel, err)
		}
	}
	origin, err := os.ReadFile(filepath.Join(installedDir, ".tastecode-origin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(origin), "skills/mcp-builder") || !strings.Contains(string(origin), "example-skills") {
		t.Fatalf("origin = %s", origin)
	}

	entries, err := NewService(workspace).List()
	if err != nil {
		t.Fatal(err)
	}
	for _, listed := range entries {
		if listed.ID == "project:mcp-builder" {
			return
		}
	}
	t.Fatalf("installed skill not listed: %#v", entries)
}

// TestMarketplaceInstallRejectsExistingWithoutForce verifies the behavior covered by
// marketplace install rejects existing without force.
func TestMarketplaceInstallRejectsExistingWithoutForce(t *testing.T) {
	workspace := t.TempDir()
	repo := makeMarketplaceFixtureRepo(t)
	svc := NewMarketplaceService(workspace)
	request := MarketplaceInstallRequest{Repository: repo, Skills: []string{"mcp-builder"}}
	if _, err := svc.Install(request); err != nil {
		t.Fatalf("first install: %v", err)
	}
	if _, err := svc.Install(request); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second install error = %v, want already exists", err)
	}
	request.Force = true
	if _, err := svc.Install(request); err != nil {
		t.Fatalf("force install: %v", err)
	}
}

// makeMarketplaceFixtureRepo implements the make marketplace fixture repo operation.
func makeMarketplaceFixtureRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	manifest := `{
  "name": "fixture-agent-skills",
  "plugins": [
    {
      "name": "example-skills",
      "description": "Example bundle",
      "source": "./",
      "strict": false,
      "skills": ["./skills/mcp-builder"]
    }
  ]
}`
	writeFixtureFile(t, filepath.Join(root, ".claude-plugin", "marketplace.json"), manifest)
	writeFixtureFile(t, filepath.Join(root, "skills", "mcp-builder", "SKILL.md"), `---
name: mcp-builder
description: Build MCP servers
license: Complete terms in LICENSE.txt
---

# MCP Builder
`)
	writeFixtureFile(t, filepath.Join(root, "skills", "mcp-builder", "LICENSE.txt"), "Apache-2.0 fixture license")
	writeFixtureFile(t, filepath.Join(root, "skills", "mcp-builder", "scripts", "build.py"), "print('build')\n")
	writeFixtureFile(t, filepath.Join(root, "skills", "mcp-builder", "reference", "guide.md"), "# Guide\n")
	writeFixtureFile(t, filepath.Join(root, "skills", "simple", "SKILL.md"), `---
name: simple
description: A simple skill
---

# Simple
`)
	return root
}

// writeFixtureFile implements the write fixture file operation.
func writeFixtureFile(t *testing.T, path string, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}
