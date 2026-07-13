// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTasteCodeSkillsCollectionCatalogAndInstall verifies the behavior covered by taste code
// skills collection catalog and install.
func TestTasteCodeSkillsCollectionCatalogAndInstall(t *testing.T) {
	workspace := t.TempDir()
	base := filepath.Join(workspace, "go")
	writeFixtureFile(t, filepath.Join(base, "plugins", "tastecode", "assets", "skills", "review", "SKILL.md"), `---
name: review
description: Review code changes
---

# Review
`)

	svc := NewMarketplaceService(workspace)
	catalog, err := svc.Catalog(MarketplaceCatalogRequest{Repository: "tastecode/skills"})
	if err != nil {
		t.Fatalf("Catalog: %v", err)
	}
	if catalog.Repository != "tastecode/skills" || catalog.Source != "tastecode" {
		t.Fatalf("catalog identity = %#v", catalog)
	}
	if len(catalog.Bundles) != 1 || catalog.Bundles[0].Name != "TasteCode Skills" {
		t.Fatalf("bundles = %#v", catalog.Bundles)
	}
	if len(catalog.Skills) != 1 || catalog.Skills[0].Path != "review" {
		t.Fatalf("skills = %#v", catalog.Skills)
	}

	result, err := svc.Install(MarketplaceInstallRequest{Repository: "tastecode/skills", Skills: []string{"review"}})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(result.Installed) != 1 || result.Installed[0].ID != "project:review" {
		t.Fatalf("installed = %#v", result.Installed)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".tastecode", "skills", "review", "SKILL.md")); err != nil {
		t.Fatalf("installed skill missing: %v", err)
	}
}
