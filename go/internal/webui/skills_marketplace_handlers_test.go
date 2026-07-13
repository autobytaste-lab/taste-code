// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestSkillsMarketplaceCatalogEndpoint verifies the behavior covered by skills marketplace
// catalog endpoint.
func TestSkillsMarketplaceCatalogEndpoint(t *testing.T) {
	workspace := t.TempDir()
	repo := makeWebUIMarketplaceFixtureRepo(t)
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})

	body := map[string]any{"repository": repo, "ref": "fixture"}
	rec := postJSON(t, handler, "/api/skills/marketplace/catalog", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp skillsMarketplaceCatalogResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Catalog.Source != "local" || resp.Catalog.Ref != "fixture" || len(resp.Catalog.Skills) != 2 {
		t.Fatalf("catalog = %+v", resp.Catalog)
	}
	if len(resp.Catalog.Bundles) != 1 || resp.Catalog.Bundles[0].Name != "example-skills" {
		t.Fatalf("bundles = %+v", resp.Catalog.Bundles)
	}
}

// TestSkillsMarketplaceInstallEndpoint verifies the behavior covered by skills marketplace
// install endpoint.
func TestSkillsMarketplaceInstallEndpoint(t *testing.T) {
	workspace := t.TempDir()
	repo := makeWebUIMarketplaceFixtureRepo(t)
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})

	body := map[string]any{"repository": repo, "skills": []string{"skills/mcp-builder"}}
	rec := postJSON(t, handler, "/api/skills/marketplace/install", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp skillsMarketplaceInstallResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Result.Installed) != 1 || resp.Result.Installed[0].ID != "project:mcp-builder" {
		t.Fatalf("installed = %+v", resp.Result.Installed)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".tastecode", "skills", "mcp-builder", "scripts", "build.py")); err != nil {
		t.Fatalf("installed script missing: %v", err)
	}
}

// postJSON implements the post json operation.
func postJSON(t *testing.T, handler http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// makeWebUIMarketplaceFixtureRepo implements the make web ui marketplace fixture repo operation.
func makeWebUIMarketplaceFixtureRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeWebUIMarketplaceFixtureFile(t, filepath.Join(root, ".claude-plugin", "marketplace.json"), `{
  "plugins": [
    {
      "name": "example-skills",
      "description": "Example bundle",
      "source": "./",
      "skills": ["./skills/mcp-builder"]
    }
  ]
}`)
	writeWebUIMarketplaceFixtureFile(t, filepath.Join(root, "skills", "mcp-builder", "SKILL.md"), `---
name: mcp-builder
description: Build MCP servers
---

# MCP Builder
`)
	writeWebUIMarketplaceFixtureFile(t, filepath.Join(root, "skills", "mcp-builder", "scripts", "build.py"), "print('build')\n")
	writeWebUIMarketplaceFixtureFile(t, filepath.Join(root, "skills", "simple", "SKILL.md"), `---
name: simple
description: A simple skill
---

# Simple
`)
	return root
}

// writeWebUIMarketplaceFixtureFile implements the write web ui marketplace fixture file operation.
func writeWebUIMarketplaceFixtureFile(t *testing.T, path string, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}
