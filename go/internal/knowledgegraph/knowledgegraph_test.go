// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBuildStatusAndSearchGoGraph verifies the behavior covered by build status and search go graph.
func TestBuildStatusAndSearchGoGraph(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "main.go"), `package sample

import "fmt"

type Service struct{}

// Service.Run runs run for the Service receiver.
func (s *Service) Run() {
	helper()
	fmt.Println("ok")
}

// helper implements the helper operation.
func helper() {}
`)
	writeTestFile(t, filepath.Join(root, "main_test.go"), `package sample

import "testing"

// TestRun verifies the behavior covered by run.
func TestRun(t *testing.T) {}
`)

	graph, result, err := Build(root)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if result.FileCount != 2 {
		t.Fatalf("FileCount = %d, want 2", result.FileCount)
	}
	if result.NodeCount == 0 || len(graph.Nodes) == 0 {
		t.Fatal("expected graph nodes")
	}
	if _, err := os.Stat(DefaultIndexPath(root)); err != nil {
		t.Fatalf("expected compatibility JSON index: %v", err)
	}
	if _, err := os.Stat(DefaultDBPath(root)); err != nil {
		t.Fatalf("expected SQLite graph index: %v", err)
	}
	if loaded, err := LoadGraphDB(root); err != nil {
		t.Fatalf("LoadGraphDB failed: %v", err)
	} else if len(loaded.Nodes) != len(graph.Nodes) || len(loaded.Edges) != len(graph.Edges) {
		t.Fatalf("LoadGraphDB nodes/edges = %d/%d, want %d/%d", len(loaded.Nodes), len(loaded.Edges), len(graph.Nodes), len(graph.Edges))
	}

	stats, err := Status(root)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if !stats.Exists || stats.Stale {
		t.Fatalf("status Exists=%v Stale=%v, want existing and fresh", stats.Exists, stats.Stale)
	}
	if stats.DBPath != DefaultDBPath(root) {
		t.Fatalf("DBPath = %q, want %q", stats.DBPath, DefaultDBPath(root))
	}
	if stats.Languages["go"] != 2 {
		t.Fatalf("go file language count = %d, want 2", stats.Languages["go"])
	}

	results, err := Search(root, "Run", 10)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected search result for Run")
	}

	query, err := Query(root, "Service.Run")
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if len(query.Resolved) == 0 || len(query.Callees) == 0 || len(query.Tests) == 0 {
		t.Fatalf("query should resolve method with callees and related tests: %+v", query)
	}

	impact, err := Impact(root, []string{"main.go"}, nil, 2)
	if err != nil {
		t.Fatalf("Impact failed: %v", err)
	}
	if len(impact.Nodes) == 0 || len(impact.Files) == 0 {
		t.Fatalf("impact should include nodes and files: %+v", impact)
	}

	review, err := ReviewContextFor(root, []string{"main.go"}, nil, 2, 3)
	if err != nil {
		t.Fatalf("ReviewContextFor failed: %v", err)
	}
	if len(review.SuggestedReads) == 0 {
		t.Fatalf("review context should suggest files: %+v", review)
	}

	related, err := RelatedContextFor(root, "Run", 5, 3)
	if err != nil {
		t.Fatalf("RelatedContextFor failed: %v", err)
	}
	if len(related.Matches) == 0 || len(related.SuggestedReads) == 0 {
		t.Fatalf("related context should include matches and reads: %+v", related)
	}

	writeTestFile(t, filepath.Join(root, "extra.go"), `package sample

// Extra implements the extra operation.
func Extra() {}
`)
	stats, err = Status(root)
	if err != nil {
		t.Fatalf("Status after change failed: %v", err)
	}
	if !stats.Stale || stats.UntrackedFiles != 1 {
		t.Fatalf("status Stale=%v UntrackedFiles=%d, want one untracked file", stats.Stale, stats.UntrackedFiles)
	}

	update, err := Update(root, false)
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if !update.Updated || update.Reason != "stale" || update.Build == nil {
		t.Fatalf("expected stale update with build result: %+v", update)
	}
	if update.Build.FileCount != 1 {
		t.Fatalf("incremental update should parse one changed file, got build=%+v", update.Build)
	}
	if update.StatusAfter.Stale {
		t.Fatalf("status after update should be fresh: %+v", update.StatusAfter)
	}

	noOp, err := Update(root, false)
	if err != nil {
		t.Fatalf("fresh Update failed: %v", err)
	}
	if noOp.Updated || noOp.Reason != "fresh" {
		t.Fatalf("fresh update should no-op: %+v", noOp)
	}

	embeddings, err := BuildEmbeddings(root, "", "", 64)
	if err != nil {
		t.Fatalf("BuildEmbeddings failed: %v", err)
	}
	if embeddings.Provider != "local-hash" || embeddings.NodeCount != noOp.StatusAfter.NodeCount || embeddings.Dimensions != 64 {
		t.Fatalf("unexpected embedding build result: %+v", embeddings)
	}
	semantic, err := SearchEmbeddings(root, "run service", "", "", 5)
	if err != nil {
		t.Fatalf("SearchEmbeddings failed: %v", err)
	}
	if semantic.Count == 0 || len(semantic.Results) == 0 {
		t.Fatalf("expected semantic search results: %+v", semantic)
	}

	export, err := ExportGraph(root, true, true, 2, 2)
	if err != nil {
		t.Fatalf("ExportGraph failed: %v", err)
	}
	if export.Format == "" || export.Stats["nodes"] == 0 || len(export.Nodes) != 2 || len(export.Edges) != 2 || !export.Truncated {
		t.Fatalf("unexpected export result: %+v", export)
	}

	manifest := MCPManifest(root)
	if len(manifest.Tools) == 0 || len(manifest.Resources) == 0 {
		t.Fatalf("expected MCP manifest tools and resources: %+v", manifest)
	}
}

// TestBuildMultiLanguageGraphAndArchitectureOverview verifies the behavior covered by build
// multi language graph and architecture overview.
func TestBuildMultiLanguageGraphAndArchitectureOverview(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "web", "app.ts"), `import { helper } from "./helper";

export class App {}

export function render() {
  helper();
}
`)
	writeTestFile(t, filepath.Join(root, "web", "helper.js"), `const helper = () => {
  console.log("ok");
}
module.exports = { helper };
`)
	writeTestFile(t, filepath.Join(root, "scripts", "tool.py"), `import os

class Runner:
    pass

def main():
    print(os.getcwd())

def test_main():
    main()
`)

	graph, result, err := Build(root)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if result.FileCount != 3 {
		t.Fatalf("FileCount = %d, want 3", result.FileCount)
	}
	for language, want := range map[string]int{"typescript": 1, "javascript": 1, "python": 1} {
		if graph.Languages[language] != want {
			t.Fatalf("language %s count = %d, want %d", language, graph.Languages[language], want)
		}
	}
	for _, query := range []string{"render", "Runner", "helper"} {
		results, err := Search(root, query, 5)
		if err != nil {
			t.Fatalf("Search %q failed: %v", query, err)
		}
		if len(results) == 0 {
			t.Fatalf("expected search result for %q", query)
		}
	}
	overview, err := ArchitectureOverviewFor(root, 10, 10)
	if err != nil {
		t.Fatalf("ArchitectureOverviewFor failed: %v", err)
	}
	if len(overview.Communities) < 2 {
		t.Fatalf("expected communities for web and scripts: %+v", overview)
	}
	if overview.Stats["files"] != 3 || overview.Languages["typescript"] != 1 {
		t.Fatalf("unexpected overview stats/languages: %+v", overview)
	}
}

// TestProjectKnowledgeGraphConfigControlsStorageLanguagesAndDisabledState verifies the
// behavior covered by project knowledge graph config controls storage languages and disabled
// state.
func TestProjectKnowledgeGraphConfigControlsStorageLanguagesAndDisabledState(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".tastecode", "settings.json"), `{
		"knowledgeGraph": {
			"enabled": true,
			"storageDir": ".tastecode/custom-graph",
			"languages": ["go"]
		}
	}`)
	writeTestFile(t, filepath.Join(root, "main.go"), `package sample

// GoOnly implements the go only operation.
func GoOnly() {}
`)
	writeTestFile(t, filepath.Join(root, "web", "app.ts"), `export function TypeScriptShouldNotIndex() {}`)
	graph, result, err := Build(root)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if result.FileCount != 1 || graph.Languages["go"] != 1 || graph.Languages["typescript"] != 0 {
		t.Fatalf("expected language filter to index only Go: result=%+v languages=%+v", result, graph.Languages)
	}
	if _, err := os.Stat(filepath.Join(root, ".tastecode", "custom-graph", "graph.db")); err != nil {
		t.Fatalf("expected custom graph storage: %v", err)
	}
	writeTestFile(t, filepath.Join(root, ".tastecode", "settings.json"), `{"knowledgeGraph":{"enabled":false}}`)
	stats, err := Status(root)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if !stats.Disabled || stats.Exists {
		t.Fatalf("expected disabled status: %+v", stats)
	}
	if _, _, err := Build(root); err == nil {
		t.Fatalf("expected Build to fail when knowledge graph is disabled")
	}
}

// TestKnowledgeGraphConfigMergesUserProjectAndLocalSettings verifies the behavior covered by
// knowledge graph config merges user project and local settings.
func TestKnowledgeGraphConfigMergesUserProjectAndLocalSettings(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	root := t.TempDir()
	writeTestFile(t, filepath.Join(configHome, "settings.json"), `{
		"knowledgeGraph": {
			"enabled": true,
			"storageDir": ".tastecode/user-graph",
			"languages": ["go", "typescript"],
			"embeddings": {
				"enabled": true,
				"provider": "openai-compatible",
				"baseUrl": "http://127.0.0.1:1234/v1",
				"model": "text-embedding-embeddinggemma-300m",
				"dimensions": 768
			}
		}
	}`)
	writeTestFile(t, filepath.Join(root, ".tastecode", "settings.json"), `{
		"knowledgeGraph": {
			"languages": ["go"],
			"embeddings": {
				"model": "project-embedding-model"
			}
		}
	}`)
	writeTestFile(t, filepath.Join(root, ".tastecode", "settings.local.json"), `{
		"knowledgeGraph": {
			"embeddings": {
				"base_url": "http://localhost:9999/v1"
			}
		}
	}`)

	cfg := ConfigForRoot(root)
	if !cfg.Enabled || cfg.StorageDir != ".tastecode/user-graph" || len(cfg.Languages) != 1 || cfg.Languages[0] != "go" {
		t.Fatalf("unexpected merged knowledge graph config: %+v", cfg)
	}
	if !cfg.Embeddings.Enabled ||
		cfg.Embeddings.Provider != "openai-compatible" ||
		cfg.Embeddings.Model != "project-embedding-model" ||
		cfg.Embeddings.BaseURL != "http://localhost:9999/v1" ||
		cfg.Embeddings.Dimensions != 768 {
		t.Fatalf("unexpected merged embedding config: %+v", cfg.Embeddings)
	}
}

// TestKnowledgeGraphConfigReadsGoConfigJSON verifies the standalone knowledge graph config
// reader follows the runtime go/config.json location.
func TestKnowledgeGraphConfigReadsGoConfigJSON(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "go", "config.json"), `{
		"knowledgeGraph": {
			"enabled": true,
			"storageDir": ".tastecode/go-config-graph",
			"maxContextFiles": 7,
			"languages": ["go"]
		}
	}`)
	cfg := ConfigForRoot(root)
	if !cfg.Enabled || cfg.StorageDir != ".tastecode/go-config-graph" || cfg.MaxContextFiles != 7 {
		t.Fatalf("unexpected go/config.json knowledge graph config: %+v", cfg)
	}
	if len(cfg.Languages) != 1 || cfg.Languages[0] != "go" {
		t.Fatalf("languages = %+v", cfg.Languages)
	}
}

// TestMultiRepoSearch verifies the behavior covered by multi repo search.
func TestMultiRepoSearch(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	writeTestFile(t, filepath.Join(rootA, "alpha.go"), `package alpha

// SharedFeature implements the shared feature operation.
func SharedFeature() {}
`)
	writeTestFile(t, filepath.Join(rootB, "beta.ts"), `export function SharedFeatureClient() {
  return true;
}
`)
	if _, _, err := Build(rootA); err != nil {
		t.Fatalf("Build rootA failed: %v", err)
	}
	if _, _, err := Build(rootB); err != nil {
		t.Fatalf("Build rootB failed: %v", err)
	}
	results, err := SearchMulti([]string{rootA, rootB}, "SharedFeature", 5)
	if err != nil {
		t.Fatalf("SearchMulti failed: %v", err)
	}
	if len(results.Roots) != 2 || len(results.Results) != 2 || results.Count < 2 {
		t.Fatalf("unexpected multi repo search results: %+v", results)
	}
	for _, repo := range results.Results {
		if repo.Error != "" || repo.Count == 0 {
			t.Fatalf("expected each repo to return matches: %+v", results)
		}
	}
}

// TestOpenAICompatibleEmbeddings verifies the behavior covered by open ai compatible embeddings.
func TestOpenAICompatibleEmbeddings(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "main.go"), `package sample

type Service struct{}

// Service.Run runs run for the Service receiver.
func (s *Service) Run() {}
`)
	if _, _, err := Build(root); err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Fatalf("unexpected embedding path: %s", r.URL.Path)
		}
		var request struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode embedding request: %v", err)
		}
		if request.Model != "text-embedding-test" || len(request.Input) == 0 {
			t.Fatalf("unexpected embedding request: %+v", request)
		}
		requests++
		type embeddingData struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		}
		response := struct {
			Data []embeddingData `json:"data"`
		}{}
		for i, input := range request.Input {
			if input == "" {
				t.Fatalf("embedding input should not be empty")
			}
			response.Data = append(response.Data, embeddingData{Index: i, Embedding: []float64{float64(i + 1), 0.5, 0.25}})
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	}))
	defer server.Close()

	build, err := BuildEmbeddingsWithOptions(root, "openai-compatible", "text-embedding-test", server.URL+"/v1", 0)
	if err != nil {
		t.Fatalf("BuildEmbeddingsWithOptions failed: %v", err)
	}
	if build.Provider != "openai-compatible" || build.Model != "text-embedding-test" || build.Dimensions != 3 || build.NodeCount == 0 {
		t.Fatalf("unexpected embedding build result: %+v", build)
	}
	search, err := SearchEmbeddingsWithOptions(root, "run service", "openai-compatible", "text-embedding-test", server.URL+"/v1", 3)
	if err != nil {
		t.Fatalf("SearchEmbeddingsWithOptions failed: %v", err)
	}
	if search.Count == 0 || search.Dimensions != 3 || requests < 2 {
		t.Fatalf("unexpected semantic search result=%+v requests=%d", search, requests)
	}
}

// TestRelatedContextUsesProviderEmbeddingsWithSourceSnippets verifies the behavior covered by
// related context uses provider embeddings with source snippets.
func TestRelatedContextUsesProviderEmbeddingsWithSourceSnippets(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "routes.go"), `package sample

import "net/http"

// Handler handles r.
func Handler(w http.ResponseWriter, r *http.Request) {
	// landing route returns missing page when the home page is not registered
	http.NotFound(w, r)
}

// OtherHandler implements the other handler operation.
func OtherHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
`)
	if _, _, err := Build(root); err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	sawSourceContext := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode embedding request: %v", err)
		}
		if request.Model != "text-embedding-test" {
			t.Fatalf("unexpected model: %s", request.Model)
		}
		response := struct {
			Data []struct {
				Index     int       `json:"index"`
				Embedding []float64 `json:"embedding"`
			} `json:"data"`
		}{}
		for i, input := range request.Input {
			lower := strings.ToLower(input)
			vector := []float64{0, 1, 0}
			if strings.Contains(lower, "landing route returns missing page") || strings.Contains(lower, "missing landing registered home") {
				vector = []float64{1, 0, 0}
			}
			if strings.Contains(lower, "source:") && strings.Contains(lower, "landing route returns missing page") {
				sawSourceContext = true
			}
			response.Data = append(response.Data, struct {
				Index     int       `json:"index"`
				Embedding []float64 `json:"embedding"`
			}{Index: i, Embedding: vector})
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	if _, err := BuildEmbeddingsWithOptions(root, "openai-compatible", "text-embedding-test", server.URL+"/v1", 0); err != nil {
		t.Fatalf("BuildEmbeddingsWithOptions failed: %v", err)
	}
	if !sawSourceContext {
		t.Fatalf("provider embedding request never received source snippet context")
	}
	lexical, err := RelatedContextFor(root, "missing landing registered home", 5, 3)
	if err != nil {
		t.Fatalf("RelatedContextFor lexical failed: %v", err)
	}
	if len(lexical.Matches) != 0 {
		t.Fatalf("lexical related context unexpectedly matched natural-language source-only query: %+v", lexical.Matches)
	}
	related, err := RelatedContextForWithOptions(root, "missing landing registered home", 5, 3, RelatedContextOptions{
		UseEmbeddings: true,
		Provider:      "openai-compatible",
		Model:         "text-embedding-test",
		BaseURL:       server.URL + "/v1",
	})
	if err != nil {
		t.Fatalf("RelatedContextForWithOptions failed: %v", err)
	}
	if len(related.Matches) == 0 || len(related.SuggestedReads) == 0 {
		t.Fatalf("semantic related context should include matches and reads: %+v", related)
	}
	if !containsString(related.SearchModes, "semantic") {
		t.Fatalf("semantic related context should record semantic mode: %+v", related.SearchModes)
	}
	foundRoutes := false
	for _, file := range related.SuggestedReads {
		if strings.HasSuffix(file, "routes.go") {
			foundRoutes = true
		}
	}
	if !foundRoutes {
		t.Fatalf("semantic related context should suggest routes.go: %+v", related.SuggestedReads)
	}
}

// TestUpdateAutoBuildsConfiguredProviderEmbeddingsWhenMissing verifies the behavior covered by
// update auto builds configured provider embeddings when missing.
func TestUpdateAutoBuildsConfiguredProviderEmbeddingsWhenMissing(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "main.go"), `package sample

// RunSemanticSearch runs semantic search.
func RunSemanticSearch() {}
`)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode embedding request: %v", err)
		}
		if request.Model != "text-embedding-auto" || len(request.Input) == 0 {
			t.Fatalf("unexpected embedding request: %+v", request)
		}
		requests++
		response := struct {
			Data []struct {
				Index     int       `json:"index"`
				Embedding []float64 `json:"embedding"`
			} `json:"data"`
		}{}
		for i := range request.Input {
			response.Data = append(response.Data, struct {
				Index     int       `json:"index"`
				Embedding []float64 `json:"embedding"`
			}{Index: i, Embedding: []float64{1, 0, 0}})
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()
	writeTestFile(t, filepath.Join(root, ".tastecode", "settings.json"), `{
		"knowledgeGraph": {
			"enabled": true,
			"autoUpdate": true,
			"embeddings": {
				"enabled": true,
				"provider": "openai-compatible",
				"baseUrl": "`+server.URL+`/v1",
				"model": "text-embedding-auto"
			}
		}
	}`)
	if _, _, err := Build(root); err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	before, err := Status(root)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if before.Embeddings == nil || !before.Embeddings.Stale || before.Embeddings.Reason != "missing" {
		t.Fatalf("expected missing embedding status before update: %+v", before.Embeddings)
	}
	update, err := Update(root, false)
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if !update.Updated || update.Reason != "embeddings_missing" || update.EmbeddingBuild == nil || update.EmbeddingError != "" {
		t.Fatalf("expected embedding-only update: %+v", update)
	}
	if update.StatusAfter.Embeddings == nil || !update.StatusAfter.Embeddings.Exists || update.StatusAfter.Embeddings.Stale {
		t.Fatalf("expected fresh embedding status after update: %+v", update.StatusAfter.Embeddings)
	}
	if requests == 0 {
		t.Fatalf("expected embedding provider requests")
	}
}

// TestEmbeddingProvidersCoexist verifies the behavior covered by embedding providers coexist.
func TestEmbeddingProvidersCoexist(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "main.go"), `package sample

// SearchService searches for service.
func SearchService() {}
`)
	if _, _, err := Build(root); err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if _, err := BuildEmbeddings(root, "local-hash", "lexical-a", 32); err != nil {
		t.Fatalf("BuildEmbeddings local failed: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode embedding request: %v", err)
		}
		type embeddingData struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		}
		response := struct {
			Data []embeddingData `json:"data"`
		}{}
		for i := range request.Input {
			response.Data = append(response.Data, embeddingData{Index: i, Embedding: []float64{float64(i + 1), 0.5, 0.25}})
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()
	if _, err := BuildEmbeddingsWithOptions(root, "openai-compatible", "remote-b", server.URL+"/v1", 0); err != nil {
		t.Fatalf("BuildEmbeddings remote failed: %v", err)
	}
	local, err := SearchEmbeddings(root, "SearchService", "local-hash", "lexical-a", 3)
	if err != nil {
		t.Fatalf("local SearchEmbeddings failed: %v", err)
	}
	remote, err := SearchEmbeddingsWithOptions(root, "SearchService", "openai-compatible", "remote-b", server.URL+"/v1", 3)
	if err != nil {
		t.Fatalf("remote SearchEmbeddings failed: %v", err)
	}
	if local.Count == 0 || remote.Count == 0 || local.Model == remote.Model {
		t.Fatalf("expected both embedding indexes to coexist: local=%+v remote=%+v", local, remote)
	}
}

// TestMigratesLegacySingleProviderEmbeddingSchema verifies the behavior covered by migrates
// legacy single provider embedding schema.
func TestMigratesLegacySingleProviderEmbeddingSchema(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(DefaultGraphDir(root), 0o755); err != nil {
		t.Fatalf("create graph dir: %v", err)
	}
	db, err := sql.Open("sqlite", DefaultDBPath(root))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE node_embeddings (
		node_id INTEGER PRIMARY KEY,
		provider TEXT NOT NULL,
		model TEXT NOT NULL,
		dimensions INTEGER NOT NULL,
		vector TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	)`); err != nil {
		t.Fatalf("create legacy embeddings table: %v", err)
	}
	if err := applySchema(db); err != nil {
		t.Fatalf("applySchema migration failed: %v", err)
	}
	rows, err := db.Query(`PRAGMA table_info(node_embeddings)`)
	if err != nil {
		t.Fatalf("table_info: %v", err)
	}
	defer rows.Close()
	pkColumns := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var defaultValue interface{}
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
			t.Fatalf("scan table_info: %v", err)
		}
		if pk > 0 {
			pkColumns[name] = true
		}
	}
	for _, column := range []string{"node_id", "provider", "model"} {
		if !pkColumns[column] {
			t.Fatalf("expected composite primary key column %q in %#v", column, pkColumns)
		}
	}
}

// TestOpenAICompatibleEmbeddingsLive verifies the behavior covered by open ai compatible
// embeddings live.
func TestOpenAICompatibleEmbeddingsLive(t *testing.T) {
	if os.Getenv("TASTECODE_LIVE_EMBEDDINGS_TEST") != "1" {
		t.Skip("set TASTECODE_LIVE_EMBEDDINGS_TEST=1 to run against a live OpenAI-compatible embedding endpoint")
	}
	baseURL := os.Getenv("TASTECODE_EMBEDDINGS_BASE_URL")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:1234/v1"
	}
	model := os.Getenv("TASTECODE_EMBEDDINGS_MODEL")
	if model == "" {
		model = "text-embedding-embeddinggemma-300m"
	}
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "main.go"), `package sample

type SearchService struct{}

// SearchService.RunSemanticSearch runs semantic search for the SearchService receiver.
func (s *SearchService) RunSemanticSearch() {}
`)
	if _, _, err := Build(root); err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	build, err := BuildEmbeddingsWithOptions(root, "openai-compatible", model, baseURL, 0)
	if err != nil {
		t.Fatalf("live BuildEmbeddingsWithOptions failed: %v", err)
	}
	if build.Provider != "openai-compatible" || build.Model != model || build.Dimensions == 0 || build.NodeCount == 0 {
		t.Fatalf("unexpected live embedding build result: %+v", build)
	}
	search, err := SearchEmbeddingsWithOptions(root, "semantic search service", "openai-compatible", model, baseURL, 5)
	if err != nil {
		t.Fatalf("live SearchEmbeddingsWithOptions failed: %v", err)
	}
	if search.Count == 0 || search.Dimensions != build.Dimensions {
		t.Fatalf("unexpected live semantic search result: %+v build=%+v", search, build)
	}
}

// writeTestFile implements the write test file operation.
func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file failed: %v", err)
	}
}
