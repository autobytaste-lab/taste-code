package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKnowledgeGraphBuiltinsBuildStatusAndSearch(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(`package sample

type Service struct{}

func (s *Service) Run() {
	helper()
}

func helper() {}
`), 0o644); err != nil {
		t.Fatalf("write fixture failed: %v", err)
	}

	buildJSON, err := handleKnowledgeGraphBuildBuiltin(`{"cwd":"` + root + `"}`)
	if err != nil {
		t.Fatalf("knowledge_graph_build failed: %v", err)
	}
	var build struct {
		IndexPath string `json:"index_path"`
		FileCount int    `json:"file_count"`
		NodeCount int    `json:"node_count"`
	}
	if err := json.Unmarshal([]byte(buildJSON), &build); err != nil {
		t.Fatalf("build output should decode: %v; %s", err, buildJSON)
	}
	if build.FileCount != 1 || build.NodeCount == 0 {
		t.Fatalf("unexpected build output: %s", buildJSON)
	}
	if _, err := os.Stat(build.IndexPath); err != nil {
		t.Fatalf("expected index file: %v", err)
	}

	updateJSON, err := handleKnowledgeGraphUpdateBuiltin(`{"cwd":"` + root + `"}`)
	if err != nil {
		t.Fatalf("knowledge_graph_update failed: %v", err)
	}
	if !strings.Contains(updateJSON, `"updated":false`) || !strings.Contains(updateJSON, `"reason":"fresh"`) {
		t.Fatalf("unexpected update no-op output: %s", updateJSON)
	}

	statusJSON, err := handleKnowledgeGraphStatusBuiltin(`{"cwd":"` + root + `"}`)
	if err != nil {
		t.Fatalf("knowledge_graph_status failed: %v", err)
	}
	if !strings.Contains(statusJSON, `"exists":true`) || !strings.Contains(statusJSON, `"stale":false`) {
		t.Fatalf("unexpected status output: %s", statusJSON)
	}

	searchJSON, err := handleKnowledgeGraphSearchBuiltin(`{"cwd":"` + root + `","query":"Run","max_results":2}`)
	if err != nil {
		t.Fatalf("knowledge_graph_search failed: %v", err)
	}
	if !strings.Contains(searchJSON, `"count":1`) || !strings.Contains(searchJSON, `"name":"Service.Run"`) {
		t.Fatalf("unexpected search output: %s", searchJSON)
	}

	queryJSON, err := handleKnowledgeGraphQueryBuiltin(`{"cwd":"` + root + `","query":"Service.Run"}`)
	if err != nil {
		t.Fatalf("knowledge_graph_query failed: %v", err)
	}
	if !strings.Contains(queryJSON, `"resolved"`) || !strings.Contains(queryJSON, `"callees"`) {
		t.Fatalf("unexpected query output: %s", queryJSON)
	}

	impactJSON, err := handleKnowledgeGraphImpactBuiltin(`{"cwd":"` + root + `","files":["main.go"],"depth":2}`)
	if err != nil {
		t.Fatalf("knowledge_graph_impact failed: %v", err)
	}
	if !strings.Contains(impactJSON, `"files"`) || !strings.Contains(impactJSON, `"seeds"`) {
		t.Fatalf("unexpected impact output: %s", impactJSON)
	}

	reviewJSON, err := handleKnowledgeGraphReviewContextBuiltin(`{"cwd":"` + root + `","files":["main.go"],"max_files":2}`)
	if err != nil {
		t.Fatalf("knowledge_graph_review_context failed: %v", err)
	}
	if !strings.Contains(reviewJSON, `"suggested_reads"`) {
		t.Fatalf("unexpected review context output: %s", reviewJSON)
	}

	relatedJSON, err := handleKnowledgeGraphRelatedContextBuiltin(`{"cwd":"` + root + `","query":"Run","max_results":3,"max_files":2}`)
	if err != nil {
		t.Fatalf("knowledge_graph_related_context failed: %v", err)
	}
	if !strings.Contains(relatedJSON, `"suggested_reads"`) || !strings.Contains(relatedJSON, `"matches"`) {
		t.Fatalf("unexpected related context output: %s", relatedJSON)
	}

	architectureJSON, err := handleKnowledgeGraphArchitectureBuiltin(`{"cwd":"` + root + `","max_communities":3,"max_hubs":3}`)
	if err != nil {
		t.Fatalf("knowledge_graph_architecture failed: %v", err)
	}
	if !strings.Contains(architectureJSON, `"communities"`) || !strings.Contains(architectureJSON, `"stats"`) {
		t.Fatalf("unexpected architecture output: %s", architectureJSON)
	}

	embedJSON, err := handleKnowledgeGraphEmbedBuiltin(`{"cwd":"` + root + `","dimensions":64}`)
	if err != nil {
		t.Fatalf("knowledge_graph_embed failed: %v", err)
	}
	if !strings.Contains(embedJSON, `"provider":"local-hash"`) || !strings.Contains(embedJSON, `"dimensions":64`) {
		t.Fatalf("unexpected embed output: %s", embedJSON)
	}

	semanticJSON, err := handleKnowledgeGraphSemanticSearchBuiltin(`{"cwd":"` + root + `","query":"Run service","max_results":3}`)
	if err != nil {
		t.Fatalf("knowledge_graph_semantic_search failed: %v", err)
	}
	if !strings.Contains(semanticJSON, `"results"`) || !strings.Contains(semanticJSON, `"provider":"local-hash"`) {
		t.Fatalf("unexpected semantic search output: %s", semanticJSON)
	}

	exportJSON, err := handleKnowledgeGraphExportBuiltin(`{"cwd":"` + root + `","include_nodes":true,"max_nodes":2}`)
	if err != nil {
		t.Fatalf("knowledge_graph_export failed: %v", err)
	}
	if !strings.Contains(exportJSON, `"format":"tastecode.knowledge_graph.export.v1"`) || !strings.Contains(exportJSON, `"nodes"`) {
		t.Fatalf("unexpected export output: %s", exportJSON)
	}

	multiJSON, err := handleKnowledgeGraphMultiSearchBuiltin(`{"roots":["` + root + `"],"query":"Run","max_results":2}`)
	if err != nil {
		t.Fatalf("knowledge_graph_multi_search failed: %v", err)
	}
	if !strings.Contains(multiJSON, `"roots"`) || !strings.Contains(multiJSON, `"count":1`) {
		t.Fatalf("unexpected multi search output: %s", multiJSON)
	}

	manifestJSON, err := handleKnowledgeGraphMCPManifestBuiltin(`{"cwd":"` + root + `"}`)
	if err != nil {
		t.Fatalf("knowledge_graph_mcp_manifest failed: %v", err)
	}
	if !strings.Contains(manifestJSON, `"knowledge_graph_multi_search"`) || !strings.Contains(manifestJSON, `"resources"`) {
		t.Fatalf("unexpected MCP manifest output: %s", manifestJSON)
	}
}

func TestKnowledgeGraphEmbeddingToolsUseProjectSettings(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(`package sample

func RunSemanticSearch() {}
`), 0o644); err != nil {
		t.Fatalf("write fixture failed: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if request.Model != "text-embedding-test" || len(request.Input) == 0 {
			t.Fatalf("unexpected request: %+v", request)
		}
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
			}{Index: i, Embedding: []float64{float64(i + 1), 0.25, 0.75}})
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	}))
	defer server.Close()
	settingsDir := filepath.Join(root, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatalf("create settings dir: %v", err)
	}
	settings := `{"knowledgeGraph":{"embeddings":{"enabled":true,"provider":"openai-compatible","baseUrl":"` + server.URL + `/v1","model":"text-embedding-test"}}}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	if _, err := handleKnowledgeGraphBuildBuiltin(`{"cwd":"` + root + `"}`); err != nil {
		t.Fatalf("knowledge_graph_build failed: %v", err)
	}
	embedJSON, err := handleKnowledgeGraphEmbedBuiltin(`{"cwd":"` + root + `"}`)
	if err != nil {
		t.Fatalf("knowledge_graph_embed failed: %v", err)
	}
	if !strings.Contains(embedJSON, `"provider":"openai-compatible"`) || !strings.Contains(embedJSON, `"model":"text-embedding-test"`) || !strings.Contains(embedJSON, `"dimensions":3`) {
		t.Fatalf("unexpected embed output: %s", embedJSON)
	}
	searchJSON, err := handleKnowledgeGraphSemanticSearchBuiltin(`{"cwd":"` + root + `","query":"semantic search"}`)
	if err != nil {
		t.Fatalf("knowledge_graph_semantic_search failed: %v", err)
	}
	if !strings.Contains(searchJSON, `"provider":"openai-compatible"`) || !strings.Contains(searchJSON, `"results"`) {
		t.Fatalf("unexpected semantic search output: %s", searchJSON)
	}
}
