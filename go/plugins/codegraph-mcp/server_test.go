// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestStatusHandlerEmptyRegistry(t *testing.T) {
	registry, err := OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	runtime := NewRuntimeWithServices(Config{Version: "test", DataDir: t.TempDir(), MaxFileBytes: 1_000_000, IndexConcurrency: 1}, registry)
	result, err := runtime.statusHandler(context.Background(), mcp.CallToolRequest{})
	if err != nil {
		t.Fatalf("statusHandler: %v", err)
	}
	if result.IsError {
		t.Fatalf("statusHandler returned error: %+v", result)
	}
	var body map[string]any
	mustDecodeToolResult(t, result, &body)
	if body["repo_count"].(float64) != 0 {
		t.Fatalf("body = %+v, want repo_count 0", body)
	}
}

func TestReferenceStyleRuntimeTools(t *testing.T) {
	repoRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(repoRoot, "main.go"), []byte("package main\n\nfunc Serve() {\n\tHandle()\n}\n\nfunc Handle() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	runtime := NewRuntimeWithServices(Config{Version: "test", DataDir: t.TempDir(), AllowedRoots: []string{repoRoot}, MaxFileBytes: 1_000_000, IndexConcurrency: 1}, registry)
	addReq := mcp.CallToolRequest{}
	addReq.Params.Arguments = map[string]any{"name": "sample", "path": repoRoot, "index": true}
	if result, err := runtime.addRepoHandler(context.Background(), addReq); err != nil || result.IsError {
		t.Fatalf("addRepoHandler result=%v err=%v text=%s", result, err, toolResultText(t, result))
	}

	nodeReq := mcp.CallToolRequest{}
	nodeReq.Params.Arguments = map[string]any{"symbol": "Serve", "includeCode": true, "format": "json"}
	nodeResult, err := runtime.nodeHandler(context.Background(), nodeReq)
	if err != nil || nodeResult.IsError {
		t.Fatalf("nodeHandler result=%v err=%v text=%s", nodeResult, err, toolResultText(t, nodeResult))
	}
	var node NodeLookupOutput
	mustDecodeToolResult(t, nodeResult, &node)
	if node.Node == nil || node.Node.Name != "Serve" || !strings.Contains(node.Code, "func Serve") {
		t.Fatalf("unexpected node output: %+v", node)
	}

	searchReq := mcp.CallToolRequest{}
	searchReq.Params.Arguments = map[string]any{"query": "Serve", "kind": "function", "limit": float64(5), "format": "markdown"}
	searchResult, err := runtime.searchHandler(context.Background(), searchReq)
	if err != nil || searchResult.IsError {
		t.Fatalf("searchHandler result=%v err=%v text=%s", searchResult, err, toolResultText(t, searchResult))
	}
	if text := toolResultText(t, searchResult); !strings.Contains(text, "Search results") || !strings.Contains(text, "Serve") {
		t.Fatalf("unexpected markdown search output: %s", text)
	}

	calleesReq := mcp.CallToolRequest{}
	calleesReq.Params.Arguments = map[string]any{"symbol": "Serve", "format": "json"}
	calleesResult, err := runtime.calleesHandler(context.Background(), calleesReq)
	if err != nil || calleesResult.IsError {
		t.Fatalf("calleesHandler result=%v err=%v text=%s", calleesResult, err, toolResultText(t, calleesResult))
	}
	var callees RelationshipOutput
	mustDecodeToolResult(t, calleesResult, &callees)
	if callees.Count == 0 {
		t.Fatalf("expected callees for Serve, got %+v", callees)
	}

	contextReq := mcp.CallToolRequest{}
	contextReq.Params.Arguments = map[string]any{"task": "Serve", "format": "markdown", "includeCode": true}
	contextResult, err := runtime.contextHandler(context.Background(), contextReq)
	if err != nil || contextResult.IsError {
		t.Fatalf("contextHandler result=%v err=%v text=%s", contextResult, err, toolResultText(t, contextResult))
	}
	if text := toolResultText(t, contextResult); !strings.Contains(text, "CodeGraph context") || !strings.Contains(text, "Serve") {
		t.Fatalf("unexpected context output: %s", text)
	}

	filesResult, err := runtime.filesHandler(context.Background(), mcp.CallToolRequest{})
	if err != nil || filesResult.IsError {
		t.Fatalf("filesHandler result=%v err=%v text=%s", filesResult, err, toolResultText(t, filesResult))
	}
	var files FilesOutput
	mustDecodeToolResult(t, filesResult, &files)
	if files.Count != 1 || files.Repos[0].Files[0].Path != "main.go" {
		t.Fatalf("unexpected files output: %+v", files)
	}
}

func TestManagedRepoFolderSync(t *testing.T) {
	dataDir := t.TempDir()
	reposDir := filepath.Join(dataDir, "repositories")
	repoRoot := filepath.Join(reposDir, "work", "sample")
	if err := os.MkdirAll(repoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "go.mod"), []byte("module example.test/sample\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, "main.go"), []byte("package sample\n\nfunc Hello() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	runtime := NewRuntimeWithServices(Config{Version: "test", DataDir: dataDir, ReposDir: reposDir, MaxFileBytes: 1_000_000, IndexConcurrency: 1}, registry)

	managedResult, err := runtime.managedReposHandler(context.Background(), mcp.CallToolRequest{})
	if err != nil || managedResult.IsError {
		t.Fatalf("managedReposHandler result=%v err=%v text=%s", managedResult, err, toolResultText(t, managedResult))
	}
	var managed ManagedRepoSyncResult
	mustDecodeToolResult(t, managedResult, &managed)
	if managed.Count != 1 || len(managed.Added) != 1 || managed.Added[0].Name != "work/sample" || managed.Added[0].Category != "work" || !managed.Added[0].Managed {
		t.Fatalf("unexpected managed sync: %+v", managed)
	}

	listResult, err := runtime.listReposHandler(context.Background(), mcp.CallToolRequest{})
	if err != nil || listResult.IsError {
		t.Fatalf("listReposHandler result=%v err=%v text=%s", listResult, err, toolResultText(t, listResult))
	}
	var listed struct {
		Repos []RepoRecord `json:"repos"`
		Count int          `json:"count"`
	}
	mustDecodeToolResult(t, listResult, &listed)
	if listed.Count != 1 || listed.Repos[0].Name != "work/sample" {
		t.Fatalf("unexpected listed managed repos: %+v", listed)
	}

	syncReq := mcp.CallToolRequest{}
	syncReq.Params.Arguments = map[string]any{"index": true}
	syncResult, err := runtime.syncReposHandler(context.Background(), syncReq)
	if err != nil || syncResult.IsError {
		t.Fatalf("syncReposHandler result=%v err=%v text=%s", syncResult, err, toolResultText(t, syncResult))
	}
	var synced ManagedRepoSyncResult
	mustDecodeToolResult(t, syncResult, &synced)
	if len(synced.Indexed) != 1 || synced.Indexed[0].FileCount == 0 {
		t.Fatalf("expected indexed managed repo, got %+v", synced)
	}
}

func TestReferencesHandlerReturnsCodingAgentReferences(t *testing.T) {
	registry, err := OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	addIndexedFixtureRepo(t, registry, "reference", "package main\n\ntype APIClient struct{}\n\nfunc NewAPIClient() *APIClient { return &APIClient{} }\n\nfunc BuildServer() { _ = NewAPIClient() }\n")
	runtime := NewRuntimeWithServices(Config{Version: "test", DataDir: t.TempDir(), MaxFileBytes: 1_000_000, IndexConcurrency: 1}, registry)

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{"task": "build API client server", "workspace_path": "/tmp/workspace", "format": "json", "includeCode": true}
	result, err := runtime.referencesHandler(context.Background(), req)
	if err != nil || result.IsError {
		t.Fatalf("referencesHandler result=%v err=%v text=%s", result, err, toolResultText(t, result))
	}
	var out ReferenceOutput
	mustDecodeToolResult(t, result, &out)
	if out.Task != "build API client server" || out.WorkspacePath != "/tmp/workspace" {
		t.Fatalf("unexpected metadata: %+v", out)
	}
	if len(out.Patterns) == 0 {
		t.Fatalf("expected reference patterns: %+v", out)
	}
	if len(out.Guidance) == 0 || len(out.Snippets) == 0 {
		t.Fatalf("expected guidance and snippets: %+v", out)
	}
}

func TestReferencesHandlerAddsAutomaticProjectCreationPlan(t *testing.T) {
	registry, err := OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	addIndexedFixtureRepo(t, registry, "reference", "package main\n\nfunc main() { RunServer() }\n\nfunc RunServer() { Configure(); HealthCheck() }\nfunc Configure() {}\nfunc HealthCheck() {}\n")
	runtime := NewRuntimeWithServices(Config{Version: "test", DataDir: t.TempDir(), MaxFileBytes: 1_000_000, IndexConcurrency: 1}, registry)

	req := mcp.CallToolRequest{}
	args := map[string]any{"task": "create a new project based on reference repo server", "workspace_path": "/tmp/new-product", "format": "json", "includeCode": true}
	req.Params.Arguments = args
	result, err := runtime.referencesHandler(context.Background(), req)
	if err != nil || result.IsError {
		t.Fatalf("referencesHandler result=%v err=%v text=%s", result, err, toolResultText(t, result))
	}
	var out ReferenceOutput
	mustDecodeToolResult(t, result, &out)
	if out.ProjectCreationPlan == nil {
		t.Fatalf("expected project creation plan: %+v", out)
	}
	if out.ProjectCreationPlan.Mode != "automatic_reference_repo_project_creation" {
		t.Fatalf("unexpected project creation mode: %+v", out.ProjectCreationPlan)
	}
	combined := strings.Join(append(out.Guidance, out.ProjectCreationPlan.DefinitionOfDone...), "\n")
	if !strings.Contains(combined, "do not ask") && !strings.Contains(combined, "without user clarification") {
		t.Fatalf("expected no-clarification guidance, got: %s", combined)
	}
	if !strings.Contains(strings.Join(out.ProjectCreationPlan.ProductionChecklist, "\n"), "README") {
		t.Fatalf("expected production checklist, got: %+v", out.ProjectCreationPlan)
	}

	args["format"] = "markdown"
	markdownResult, err := runtime.referencesHandler(context.Background(), req)
	if err != nil || markdownResult.IsError {
		t.Fatalf("referencesHandler markdown result=%v err=%v text=%s", markdownResult, err, toolResultText(t, markdownResult))
	}
	text := toolResultText(t, markdownResult)
	if !strings.Contains(text, "Automatic production project creation plan") || !strings.Contains(text, "no-clarification policy") {
		t.Fatalf("expected project creation markdown plan, got: %s", text)
	}
}

func TestReferencesHandlerDoesNotAddProjectCreationPlanForImproveTask(t *testing.T) {
	registry, err := OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	addIndexedFixtureRepo(t, registry, "reference", "package main\n\nfunc ImproveServer() {}\n")
	runtime := NewRuntimeWithServices(Config{Version: "test", DataDir: t.TempDir(), MaxFileBytes: 1_000_000, IndexConcurrency: 1}, registry)

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{"task": "improve current server using reference repo", "format": "json"}
	result, err := runtime.referencesHandler(context.Background(), req)
	if err != nil || result.IsError {
		t.Fatalf("referencesHandler result=%v err=%v text=%s", result, err, toolResultText(t, result))
	}
	var out ReferenceOutput
	mustDecodeToolResult(t, result, &out)
	if out.ProjectCreationPlan != nil {
		t.Fatalf("did not expect project creation plan for improve task: %+v", out.ProjectCreationPlan)
	}
}

func TestRegisterRepoHandlerImportsManagedRepoAndIndexes(t *testing.T) {
	dataDir := t.TempDir()
	reposDir := filepath.Join(dataDir, "repositories")
	sourceRoot := filepath.Join(t.TempDir(), "source-repo")
	if err := os.MkdirAll(sourceRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceRoot, "go.mod"), []byte("module example.test/source\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceRoot, "main.go"), []byte("package source\n\nfunc Imported() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	runtime := NewRuntimeWithServices(Config{Version: "test", DataDir: dataDir, ReposDir: reposDir, AllowedRoots: []string{reposDir}, MaxFileBytes: 1_000_000, IndexConcurrency: 1}, registry)

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{"path": sourceRoot, "name": "source-repo", "category": "agent", "copy": true, "index": true}
	result, err := runtime.registerRepoHandler(context.Background(), req)
	if err != nil || result.IsError {
		t.Fatalf("registerRepoHandler result=%v err=%v text=%s", result, err, toolResultText(t, result))
	}
	var out RegisterRepoResult
	mustDecodeToolResult(t, result, &out)
	if !out.Imported || !out.Repo.Managed || out.Repo.Category != "agent" || out.Repo.Name != "agent/source-repo" {
		t.Fatalf("unexpected register output: %+v", out)
	}
	if out.Indexed == nil || out.Indexed.FileCount == 0 {
		t.Fatalf("expected indexed result: %+v", out)
	}
	if _, err := os.Stat(filepath.Join(reposDir, "agent", "source-repo", "main.go")); err != nil {
		t.Fatalf("expected repo copied into managed folder: %v", err)
	}
}

func TestRuntimeHandlersIndexClonedZaloRepo(t *testing.T) {
	repoPath := os.Getenv("CODEGRAPH_TEST_REPO")
	if repoPath == "" {
		t.Skip("set CODEGRAPH_TEST_REPO to run real-repository integration test")
	}
	if stat, err := os.Stat(repoPath); err != nil || !stat.IsDir() {
		t.Fatalf("CODEGRAPH_TEST_REPO=%q is not a directory: %v", repoPath, err)
	}

	registry, err := OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()

	runtime := NewRuntimeWithServices(Config{
		Version:          "test",
		DataDir:          t.TempDir(),
		AllowedRoots:     []string{repoPath},
		MaxFileBytes:     1_000_000,
		IndexConcurrency: 1,
	}, registry)

	addReq := mcp.CallToolRequest{}
	addReq.Params.Arguments = map[string]any{
		"name":           "zalo-group-manager",
		"path":           repoPath,
		"remote_url":     "git@github.com:autobytaste-lab/zalo-group-manager.git",
		"default_branch": "main",
		"index":          true,
	}
	addResult, err := runtime.addRepoHandler(context.Background(), addReq)
	if err != nil {
		t.Fatalf("addRepoHandler: %v", err)
	}
	if addResult.IsError {
		t.Fatalf("addRepoHandler returned error: %s", toolResultText(t, addResult))
	}
	var indexed IndexResult
	mustDecodeToolResult(t, addResult, &indexed)
	if indexed.FileCount == 0 {
		t.Fatalf("indexed.FileCount = 0, want files indexed; result=%+v", indexed)
	}
	if indexed.NodeCount == 0 {
		t.Fatalf("indexed.NodeCount = 0, want symbols indexed; result=%+v", indexed)
	}

	statusResult, err := runtime.statusHandler(context.Background(), mcp.CallToolRequest{})
	if err != nil {
		t.Fatalf("statusHandler: %v", err)
	}
	var status StatusCounts
	mustDecodeToolResult(t, statusResult, &status)
	if status.RepoCount != 1 || status.TotalFiles == 0 {
		t.Fatalf("status = %+v, want one indexed repo with files", status)
	}

	archResult, err := runtime.architectureHandler(context.Background(), mcp.CallToolRequest{})
	if err != nil {
		t.Fatalf("architectureHandler: %v", err)
	}
	if archResult.IsError {
		t.Fatalf("architectureHandler returned error: %s", toolResultText(t, archResult))
	}
	var arch ArchitectureOutput
	mustDecodeToolResult(t, archResult, &arch)
	if len(arch.Repos) != 1 {
		t.Fatalf("architecture repos = %d, want 1: %+v", len(arch.Repos), arch)
	}
	if arch.Repos[0].Languages["javascript"] == 0 {
		t.Fatalf("architecture languages = %+v, want javascript files", arch.Repos[0].Languages)
	}

	searchReq := mcp.CallToolRequest{}
	searchReq.Params.Arguments = map[string]any{
		"query":       "register",
		"max_results": float64(10),
	}
	searchResult, err := runtime.searchHandler(context.Background(), searchReq)
	if err != nil {
		t.Fatalf("searchHandler: %v", err)
	}
	if searchResult.IsError {
		t.Fatalf("searchHandler returned error: %s", toolResultText(t, searchResult))
	}
	var search SearchOutput
	mustDecodeToolResult(t, searchResult, &search)
	if search.Count == 0 {
		t.Fatalf("search.Count = 0, want hits for register; output=%+v", search)
	}
}

func mustDecodeToolResult(t *testing.T, result *mcp.CallToolResult, target any) {
	t.Helper()
	text := toolResultText(t, result)
	var envelope struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		t.Fatalf("decode tool result envelope: %v\n%s", err, text)
	}
	if !envelope.OK {
		t.Fatalf("tool result envelope ok=false: %s", text)
	}
	if len(envelope.Result) == 0 {
		t.Fatalf("tool result envelope missing result: %s", text)
	}
	if err := json.Unmarshal(envelope.Result, target); err != nil {
		t.Fatalf("decode tool result payload: %v\n%s", err, text)
	}
}

func toolResultText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if result == nil || len(result.Content) == 0 {
		t.Fatalf("empty tool result")
	}
	text, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("unexpected tool result content type %T", result.Content[0])
	}
	return text.Text
}
