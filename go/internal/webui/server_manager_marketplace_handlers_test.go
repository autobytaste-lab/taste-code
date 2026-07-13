// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	configpkg "github.com/autobytaste-lab/tastecode-go/internal/config"
	skillspkg "github.com/autobytaste-lab/tastecode-go/internal/skills"
)

// TestServerManagerMarketplacesEndpoint verifies that server manager clients can
// discover the skill, MCP, and plugin marketplaces from one endpoint.
func TestServerManagerMarketplacesEndpoint(t *testing.T) {
	workspace := t.TempDir()
	writeWebUIMarketplaceFixtureFile(t, filepath.Join(workspace, ".tastecode", "skills", "project-skill", "SKILL.md"), `---
name: project-skill
description: Project skill
---

# Project Skill
`)
	settingsPath := filepath.Join(workspace, ".tastecode", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, []byte(`{
  "mcpServers": {
    "example": {"type": "http", "url": "https://example.test/mcp"}
  },
  "runtime": {
    "mcpProviders": {
      "installed": {
        "mcp:example": {
          "origin": "marketplace",
          "displayName": "Example MCP",
          "serverKey": "example"
        }
      },
      "state": {"mcp:example": true}
    }
  }
}`), 0o644); err != nil {
		t.Fatal(err)
	}

	runtimeConfig, err := configpkg.LoadFromDir(workspace)
	if err != nil {
		t.Fatalf("load runtime config: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, RuntimeConfig: *runtimeConfig})
	req := httptest.NewRequest(http.MethodGet, "/api/server-manager/marketplaces", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp serverManagerMarketplacesResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Marketplaces) != 3 {
		t.Fatalf("marketplaces = %+v", resp.Marketplaces)
	}
	byID := map[string]serverManagerMarketplace{}
	for _, marketplace := range resp.Marketplaces {
		byID[marketplace.ID] = marketplace
	}
	for _, id := range []string{"skills", "mcp", "plugins"} {
		if _, ok := byID[id]; !ok {
			t.Fatalf("missing marketplace %q in %+v", id, resp.Marketplaces)
		}
	}
	if byID["skills"].Routes["catalog"] != "/api/skills/marketplace/catalog" || byID["skills"].InstalledCount < 1 || !serverManagerTestHasSkill(resp.Skills, "project:project-skill") {
		t.Fatalf("unexpected skill marketplace: %+v skills=%+v", byID["skills"], resp.Skills)
	}
	if byID["mcp"].Routes["installTemplate"] != "/api/mcp/providers/install-template" || byID["mcp"].InstalledCount < 1 || len(resp.MCPProviders.Providers) < 1 {
		t.Fatalf("unexpected mcp marketplace: %+v providers=%+v", byID["mcp"], resp.MCPProviders.Providers)
	}
	if byID["plugins"].Routes["mcpGuide"] != "/api/plugins/mcp-guide" {
		t.Fatalf("unexpected plugin marketplace: %+v", byID["plugins"])
	}
}

// TestServerManagerMarketplacesEndpointRejectsPost verifies method handling.
func TestServerManagerMarketplacesEndpointRejectsPost(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir()})
	req := httptest.NewRequest(http.MethodPost, "/api/server-manager/marketplaces", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("Allow = %q", rec.Header().Get("Allow"))
	}
}

// serverManagerTestHasSkill reports whether a skill id is present in a response.
func serverManagerTestHasSkill(skills []skillspkg.CatalogEntry, id string) bool {
	for _, skill := range skills {
		if skill.ID == id {
			return true
		}
	}
	return false
}
