// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Todo persistence and managed MCP executor tests.
package runtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
)

// TestToolExecutorTodoWritePersistsAndReturnsPreviousState verifies the behavior covered by
// tool executor todo write persists and returns previous state.
func TestToolExecutorTodoWritePersistsAndReturnsPreviousState(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	exec := NewToolExecutor(baseDir)

	first, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Add tool","activeForm":"Adding tool","status":"in_progress"},{"content":"Run tests","activeForm":"Running tests","status":"pending"}]}`)
	if err != nil {
		t.Fatalf("first todo_write failed: %v", err)
	}

	var firstOutput map[string]interface{}
	if err := json.Unmarshal([]byte(first), &firstOutput); err != nil {
		t.Fatalf("first output is not JSON: %v; output=%s", err, first)
	}
	if oldTodos, _ := firstOutput["oldTodos"].([]interface{}); len(oldTodos) != 0 {
		t.Fatalf("oldTodos len = %d, want 0; output=%s", len(oldTodos), first)
	}
	if _, ok := firstOutput["old_todos"]; ok {
		t.Fatalf("todo_write should use Rust-compatible oldTodos key, got output=%s", first)
	}

	storePath := filepath.Join(baseDir, ".tastecode-todos.json")
	if _, err := os.Stat(storePath); !os.IsNotExist(err) {
		t.Fatalf("legacy todo store should not be written when Badger is available; stat err=%v", err)
	}

	second, err := exec.Execute(context.Background(), "TodoWrite", `{"todos":[{"content":"Add tool","activeForm":"Adding tool","status":"completed"},{"content":"Run tests","activeForm":"Running tests","status":"completed"},{"content":"Verify","activeForm":"Verifying","status":"completed"}]}`)
	if err != nil {
		t.Fatalf("second todo_write failed: %v", err)
	}

	var secondOutput map[string]interface{}
	if err := json.Unmarshal([]byte(second), &secondOutput); err != nil {
		t.Fatalf("second output is not JSON: %v; output=%s", err, second)
	}
	if oldTodos, _ := secondOutput["oldTodos"].([]interface{}); len(oldTodos) != 2 {
		t.Fatalf("oldTodos len = %d, want 2; output=%s", len(oldTodos), second)
	}
	if newTodos, _ := secondOutput["newTodos"].([]interface{}); len(newTodos) != 3 {
		t.Fatalf("newTodos len = %d, want 3; output=%s", len(newTodos), second)
	}
	if _, ok := secondOutput["verificationNudgeNeeded"]; ok {
		t.Fatalf("verificationNudgeNeeded should be omitted when Verify is present; output=%s", second)
	}

	var persisted []todoItem
	store, err := kvstore.Open(os.Getenv(runtimeBadgerPathEnv))
	if err != nil {
		t.Fatalf("open test kvstore: %v", err)
	}
	defer store.Close()
	data, found, err := store.Get(kvstore.SessionTodosNamespace(baseDir), kvstore.SessionTodoKey(""))
	if err != nil || !found {
		t.Fatalf("read persisted todos from badger found=%v err=%v", found, err)
	}
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("persisted todo store is not JSON: %v; data=%s", err, data)
	}
	if len(persisted) != 3 {
		t.Fatalf("persisted todos len = %d, want 3; todos=%+v", len(persisted), persisted)
	}
}

// TestToolExecutorTodoWriteCanBeScopedToSession verifies the behavior covered by tool executor
// todo write can be scoped to session.
func TestToolExecutorTodoWriteCanBeScopedToSession(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	first := NewToolExecutor(baseDir).(*toolExecutor)
	second := NewToolExecutor(baseDir).(*toolExecutor)
	first.BindTodoSession(baseDir, "session-a", "")
	second.BindTodoSession(baseDir, "session-b", "")

	if _, err := first.Execute(context.Background(), "todo_write", `{"todos":[{"content":"First session task","activeForm":"Doing first","status":"in_progress"}]}`); err != nil {
		t.Fatalf("first todo_write failed: %v", err)
	}
	if _, err := second.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Second session task","activeForm":"Doing second","status":"in_progress"}]}`); err != nil {
		t.Fatalf("second todo_write failed: %v", err)
	}

	store, err := kvstore.Open(os.Getenv(runtimeBadgerPathEnv))
	if err != nil {
		t.Fatalf("open test kvstore: %v", err)
	}
	defer store.Close()
	firstData, found, err := store.Get(kvstore.SessionTodosNamespace(baseDir), kvstore.SessionTodoKey("session-a"))
	if err != nil || !found {
		t.Fatalf("read first session todos from badger found=%v err=%v", found, err)
	}
	secondData, found, err := store.Get(kvstore.SessionTodosNamespace(baseDir), kvstore.SessionTodoKey("session-b"))
	if err != nil || !found {
		t.Fatalf("read second session todos from badger found=%v err=%v", found, err)
	}
	if strings.Contains(string(firstData), "Second session task") {
		t.Fatalf("first session store contains second session todo: %s", firstData)
	}
	if strings.Contains(string(secondData), "First session task") {
		t.Fatalf("second session store contains first session todo: %s", secondData)
	}
}

// TestToolExecutorTodoBindingPrefersSessionIDOverPath verifies the behavior covered by tool
// executor todo binding prefers session id over path.
func TestToolExecutorTodoBindingPrefersSessionIDOverPath(t *testing.T) {
	baseDir := t.TempDir()
	exec := NewToolExecutor(baseDir).(*toolExecutor)
	exec.BindTodoSession(baseDir, "session-id", filepath.Join(baseDir, ".tastecode", "sessions", "path-id.jsonl"))

	if exec.todoSessionPath != "" {
		t.Fatalf("todo session path = %q, want empty when logical session id exists", exec.todoSessionPath)
	}
	got, err := exec.todoStorePath()
	if err != nil {
		t.Fatalf("todoStorePath: %v", err)
	}
	want, err := sessionpkg.TodoStorePath(baseDir, "session-id", "")
	if err != nil {
		t.Fatalf("want path: %v", err)
	}
	if got != want {
		t.Fatalf("todo path = %q, want %q", got, want)
	}
}

// TestToolExecutorTodoWritePreservesOldIncompleteTodos verifies the behavior covered by tool
// executor todo write preserves old incomplete todos.
func TestToolExecutorTodoWritePreservesOldIncompleteTodos(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	exec := NewToolExecutor(baseDir)

	if _, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Keep old","activeForm":"Keeping old","status":"in_progress"}]}`); err != nil {
		t.Fatalf("initial todo_write failed: %v", err)
	}
	output, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Add new","activeForm":"Adding new","status":"pending"}]}`)
	if err != nil {
		t.Fatalf("second todo_write failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("output is not JSON: %v; output=%s", err, output)
	}
	if oldTodos, _ := parsed["oldTodos"].([]interface{}); len(oldTodos) != 1 {
		t.Fatalf("oldTodos len = %d, want 1; output=%s", len(oldTodos), output)
	}
	if newTodos, _ := parsed["newTodos"].([]interface{}); len(newTodos) != 1 {
		t.Fatalf("newTodos len = %d, want 1; output=%s", len(newTodos), output)
	}

	persisted := readTestBadgerTodos(t, baseDir, "")
	if len(persisted) != 2 {
		t.Fatalf("persisted todos len = %d, want 2; todos=%+v", len(persisted), persisted)
	}
	if persisted[0].Content != "Add new" || persisted[1].Content != "Keep old" {
		t.Fatalf("persisted merge order = %+v, want new todos followed by preserved old todos", persisted)
	}
}

// TestToolExecutorTodoWriteReplacesExistingTodoStatus verifies the behavior covered by tool
// executor todo write replaces existing todo status.
func TestToolExecutorTodoWriteReplacesExistingTodoStatus(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	exec := NewToolExecutor(baseDir)

	if _, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Update status","activeForm":"Updating status","status":"pending"}]}`); err != nil {
		t.Fatalf("initial todo_write failed: %v", err)
	}
	if _, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Update status","activeForm":"Updating status","status":"in_progress"}]}`); err != nil {
		t.Fatalf("in_progress todo_write failed: %v", err)
	}
	if _, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Update status","activeForm":"Updating status","status":"completed"}]}`); err != nil {
		t.Fatalf("completed todo_write failed: %v", err)
	}

	persisted := readTestBadgerTodos(t, baseDir, "")
	if len(persisted) != 1 {
		t.Fatalf("persisted todos len = %d, want 1; todos=%+v", len(persisted), persisted)
	}
	if persisted[0].Status != "completed" {
		t.Fatalf("persisted status = %q, want completed; todos=%+v", persisted[0].Status, persisted)
	}
}

// TestToolExecutorTodoWriteAcceptsSnakeCaseActiveForm verifies the behavior covered by tool
// executor todo write accepts snake case active form.
func TestToolExecutorTodoWriteAcceptsSnakeCaseActiveForm(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	exec := NewToolExecutor(baseDir)

	output, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Port todos","active_form":"Porting todos","status":"in-progress"}]}`)
	if err != nil {
		t.Fatalf("todo_write with active_form failed: %v", err)
	}
	if !strings.Contains(output, `"activeForm":"Porting todos"`) || !strings.Contains(output, `"status":"in_progress"`) {
		t.Fatalf("output should normalize active_form and in-progress status: %s", output)
	}
	if persisted := readTestBadgerTodos(t, baseDir, ""); len(persisted) != 1 || persisted[0].ActiveForm != "Porting todos" || persisted[0].Status != "in_progress" {
		t.Fatalf("persisted todos = %+v, want normalized activeForm/status", persisted)
	}
	if _, err := os.Stat(filepath.Join(baseDir, ".tastecode-todos.json")); !os.IsNotExist(err) {
		t.Fatalf("legacy todo store should not be written when Badger is available; stat err=%v", err)
	}
}

func readTestBadgerTodos(t *testing.T, workspaceRoot, sessionID string) []todoItem {
	t.Helper()
	store, err := kvstore.Open(os.Getenv(runtimeBadgerPathEnv))
	if err != nil {
		t.Fatalf("open test kvstore: %v", err)
	}
	defer store.Close()
	data, found, err := store.Get(kvstore.SessionTodosNamespace(workspaceRoot), kvstore.SessionTodoKey(sessionID))
	if err != nil || !found {
		t.Fatalf("read persisted todos from badger found=%v err=%v", found, err)
	}
	var persisted []todoItem
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("persisted todo store is not JSON: %v; data=%s", err, data)
	}
	return persisted
}

// TestToolExecutorMcpUsesConfiguredManager verifies the behavior covered by tool executor mcp
// uses configured manager.
func TestToolExecutorMcpUsesConfiguredManager(t *testing.T) {
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "github-mcp-server",
		Args:    []string{"stdio"},
	}}, 1, 1)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	listed, err := exec.Execute(context.Background(), "list_mcp_resources", `{}`)
	if err != nil {
		t.Fatalf("list_mcp_resources failed: %v", err)
	}
	if !strings.Contains(listed, `"github"`) || !strings.Contains(listed, `__list_tools`) {
		t.Fatalf("list_mcp_resources should expose configured server and discovery hint: %s", listed)
	}

	auth, err := exec.Execute(context.Background(), "mcp_auth", `{"server":"github"}`)
	if err != nil {
		t.Fatalf("mcp_auth failed: %v", err)
	}
	if !strings.Contains(auth, `"status":"configured"`) {
		t.Fatalf("mcp_auth should report configured stdio auth: %s", auth)
	}

	authAlias, err := exec.Execute(context.Background(), "mcp_auth", `{"server":"git"}`)
	if err != nil {
		t.Fatalf("mcp_auth git alias should resolve to github: %v", err)
	}
	if !strings.Contains(authAlias, `"server":"github"`) {
		t.Fatalf("mcp_auth git alias should report resolved github server: %s", authAlias)
	}
}

// TestToolExecutorMcpAuthReportsUnsupportedTransport verifies the behavior covered by tool
// executor mcp auth reports unsupported transport.
func TestToolExecutorMcpAuthReportsUnsupportedTransport(t *testing.T) {
	clientID := "client-123"
	callbackPort := uint16(8765)
	metadataURL := "https://auth.example.test/.well-known/oauth-authorization-server"
	manager := mcppkg.NewMcpServerManagerWithUnsupported(
		nil,
		[]mcppkg.UnsupportedMcpServer{{
			ServerName:   "remote",
			Transport:    "http",
			Reason:       "OAuth required before startup",
			AuthRequired: true,
			OAuth: &config.McpOAuthConfig{
				ClientID:              &clientID,
				CallbackPort:          &callbackPort,
				AuthServerMetadataURL: &metadataURL,
			},
		}},
		1,
		1,
	)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	auth, err := exec.Execute(context.Background(), "mcp_auth", `{"server":"remote"}`)
	if err != nil {
		t.Fatalf("mcp_auth unsupported transport failed: %v", err)
	}
	for _, want := range []string{`"server":"remote"`, `"status":"auth_required"`, `"transport":"http"`, `"auth_required":true`, "OAuth required", `"oauth"`, `"client_id":"client-123"`, `"redirect_uri":"http://localhost:8765/callback"`, `"auth_server_metadata_url":"https://auth.example.test/.well-known/oauth-authorization-server"`} {
		if !strings.Contains(auth, want) {
			t.Fatalf("mcp_auth unsupported output missing %q: %s", want, auth)
		}
	}
}

// TestToolExecutorMcpAuthReportsSupportedRemoteTransport verifies the behavior covered by tool
// executor mcp auth reports supported remote transport.
func TestToolExecutorMcpAuthReportsSupportedRemoteTransport(t *testing.T) {
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:      "remote",
		Transport: "http",
		URL:       "https://example.test/mcp",
	}}, 1, 1)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	auth, err := exec.Execute(context.Background(), "mcp_auth", `{"server":"remote"}`)
	if err != nil {
		t.Fatalf("mcp_auth supported remote transport failed: %v", err)
	}
	for _, want := range []string{`"server":"remote"`, `"status":"configured"`, `"transport":"http"`} {
		if !strings.Contains(auth, want) {
			t.Fatalf("mcp_auth supported remote output missing %q: %s", want, auth)
		}
	}
}

// TestToolExecutorMcpFallbackResolvesGitAlias verifies the behavior covered by tool executor
// mcp fallback resolves git alias.
func TestToolExecutorMcpFallbackResolvesGitAlias(t *testing.T) {
	defaultMcpRegistry = NewMcpToolRegistry()
	defaultMcpRegistry.RegisterServer(
		"github",
		McpConnected,
		[]McpToolInfo{{Name: "search_repositories"}},
		[]McpResourceInfo{{URI: "github://repo/example", Name: "Repo"}},
		nil,
	)
	exec := NewToolExecutor(t.TempDir())

	listed, err := exec.Execute(context.Background(), "list_mcp_resources", `{"server":"git"}`)
	if err != nil {
		t.Fatalf("list_mcp_resources should resolve git alias in fallback registry: %v", err)
	}
	if !strings.Contains(listed, `"server":"github"`) || !strings.Contains(listed, `"github://repo/example"`) {
		t.Fatalf("list_mcp_resources should report resolved github server: %s", listed)
	}
}

// TestToolExecutorMcpListToolsFailureUsesEmptyToolsAndStableFailedShape verifies the behavior
// covered by tool executor mcp list tools failure uses empty tools and stable failed shape.
func TestToolExecutorMcpListToolsFailureUsesEmptyToolsAndStableFailedShape(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "bad-mcp.py")
	if err := os.WriteFile(script, []byte(`#!/usr/bin/env python3
import sys
sys.stderr.write("github token missing
")
sys.stderr.flush()
sys.exit(1)
`), 0755); err != nil {
		t.Fatalf("write bad mcp script: %v", err)
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "python3",
		Args:    []string{script},
	}}, 1000, 1000)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	out, err := exec.Execute(context.Background(), "mcp", `{"server":"git","tool":"__list_tools"}`)
	if err != nil {
		t.Fatalf("mcp __list_tools should return degraded report, not error: %v", err)
	}
	if !strings.Contains(out, `"tools":[]`) {
		t.Fatalf("mcp __list_tools should render empty tools array, got: %s", out)
	}
	if !strings.Contains(out, `"server":"github"`) || !strings.Contains(out, `"phase":"initialize_handshake"`) || !strings.Contains(out, `"method":"initialize"`) {
		t.Fatalf("mcp __list_tools should render stable failed shape, got: %s", out)
	}
	if strings.Contains(out, `"tools":null`) || strings.Contains(out, `"ServerName"`) || strings.Contains(out, `"Error"`) || strings.Contains(out, `"Context"`) {
		t.Fatalf("mcp __list_tools should not expose null tools or Go field names, got: %s", out)
	}
}

// TestToolExecutorMcpApprovalPolicyAlwaysSkipsPrompt verifies the behavior covered by tool
// executor mcp approval policy always skips prompt.
func TestToolExecutorMcpApprovalPolicyAlwaysSkipsPrompt(t *testing.T) {
	server, callCount := newRuntimeMCPApprovalTestServer(t)
	defer server.Close()
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:           "docs",
		Transport:      "http",
		URL:            server.URL,
		ProviderID:     "mcp:docs",
		DisplayName:    "Docs",
		ApprovalPolicy: config.MCPProviderApprovalAlways,
	}}, 1000, 1000)
	prompter := &countingMCPApprovalPrompter{allow: false}
	exec := NewToolExecutorWithMCPApproval(t.TempDir(), manager, prompter)

	out, err := exec.Execute(context.Background(), "mcp", `{"server":"docs","tool":"echo","arguments":{"text":"hi"}}`)
	if err != nil {
		t.Fatalf("mcp call with always approval should not prompt or fail: %v", err)
	}
	if !strings.Contains(out, "echo:hi") {
		t.Fatalf("unexpected mcp output: %s", out)
	}
	if prompter.calls != 0 {
		t.Fatalf("approval prompt calls = %d, want 0", prompter.calls)
	}
	if *callCount != 1 {
		t.Fatalf("tools/call count = %d, want 1", *callCount)
	}
}

// TestToolExecutorMcpToolCallDoesNotDiscoverUnrelatedServers verifies specific tool calls do
// not refresh every configured MCP server before dispatching to the requested server.
func TestToolExecutorMcpToolCallDoesNotDiscoverUnrelatedServers(t *testing.T) {
	docs, callCount := newRuntimeMCPApprovalTestServer(t)
	defer docs.Close()
	unrelatedCalls := 0
	unrelated := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mcppkg.JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode unrelated MCP request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if req.Method == "initialize" || req.Method == "tools/list" {
			unrelatedCalls++
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(mcppkg.JsonRpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
				"tools":           []map[string]interface{}{},
			},
		}); err != nil {
			t.Fatalf("encode unrelated MCP response: %v", err)
		}
	}))
	defer unrelated.Close()
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{
		{Name: "docs", Transport: "http", URL: docs.URL},
		{Name: "slow-unrelated", Transport: "http", URL: unrelated.URL},
	}, 1000, 1000)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	out, err := exec.Execute(context.Background(), "mcp", `{"server":"docs","tool":"echo","arguments":{"text":"hi"}}`)
	if err != nil {
		t.Fatalf("mcp call failed: %v", err)
	}
	if !strings.Contains(out, "echo:hi") {
		t.Fatalf("unexpected mcp output: %s", out)
	}
	if *callCount != 1 {
		t.Fatalf("tools/call count = %d, want 1", *callCount)
	}
	if unrelatedCalls != 0 {
		t.Fatalf("specific MCP call discovered unrelated server %d times", unrelatedCalls)
	}
}

// TestToolExecutorMcpApprovalPolicyOnceRequiresPrompt verifies the behavior covered by tool
// executor mcp approval policy once requires prompt.
func TestToolExecutorMcpApprovalPolicyOnceRequiresPrompt(t *testing.T) {
	server, callCount := newRuntimeMCPApprovalTestServer(t)
	defer server.Close()
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:           "docs",
		Transport:      "http",
		URL:            server.URL,
		ProviderID:     "mcp:docs",
		DisplayName:    "Docs",
		ApprovalPolicy: config.MCPProviderApprovalOnce,
	}}, 1000, 1000)
	exec := NewToolExecutorWithMCPApproval(t.TempDir(), manager, nil)

	_, err := exec.Execute(context.Background(), "mcp", `{"server":"docs","tool":"echo","arguments":{"text":"hi"}}`)
	if err == nil || !strings.Contains(err.Error(), "requires approval") {
		t.Fatalf("expected approval error, got %v", err)
	}
	if *callCount != 0 {
		t.Fatalf("tools/call should not run before approval, got %d calls", *callCount)
	}
}

// TestToolExecutorMcpApprovalPolicyOnceCachesGrant verifies the behavior covered by tool
// executor mcp approval policy once caches grant.
func TestToolExecutorMcpApprovalPolicyOnceCachesGrant(t *testing.T) {
	server, callCount := newRuntimeMCPApprovalTestServer(t)
	defer server.Close()
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:           "docs",
		Transport:      "http",
		URL:            server.URL,
		ProviderID:     "mcp:docs",
		DisplayName:    "Docs",
		ApprovalPolicy: config.MCPProviderApprovalOnce,
	}}, 1000, 1000)
	prompter := &countingMCPApprovalPrompter{allow: true}
	exec := NewToolExecutorWithMCPApproval(t.TempDir(), manager, prompter)

	for i := 0; i < 2; i++ {
		out, err := exec.Execute(context.Background(), "mcp", `{"server":"docs","tool":"echo","arguments":{"text":"hi"}}`)
		if err != nil {
			t.Fatalf("mcp call %d failed: %v", i, err)
		}
		if !strings.Contains(out, "echo:hi") {
			t.Fatalf("unexpected mcp output %d: %s", i, out)
		}
	}
	if prompter.calls != 1 {
		t.Fatalf("approval prompt calls = %d, want 1", prompter.calls)
	}
	if *callCount != 2 {
		t.Fatalf("tools/call count = %d, want 2", *callCount)
	}
}

// newRuntimeMCPApprovalTestServer implements the new runtime mcp approval test server operation.
func newRuntimeMCPApprovalTestServer(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mcppkg.JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode MCP request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		response := func(result interface{}) {
			if err := json.NewEncoder(w).Encode(mcppkg.JsonRpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}); err != nil {
				t.Fatalf("encode MCP response: %v", err)
			}
		}
		switch req.Method {
		case "initialize":
			response(map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
				"serverInfo":      map[string]interface{}{"name": "docs", "version": "1.0.0"},
			})
		case "tools/list":
			response(map[string]interface{}{
				"tools": []map[string]interface{}{
					{"name": "echo", "description": "Echo text"},
				},
			})
		case "tools/call":
			callCount++
			response(map[string]interface{}{
				"content": []map[string]interface{}{{"type": "text", "text": "echo:hi"}},
				"isError": false,
			})
		default:
			t.Fatalf("unexpected MCP method: %s", req.Method)
		}
	}))
	return server, &callCount
}

type countingMCPApprovalPrompter struct {
	allow bool
	calls int
}

// countingMCPApprovalPrompter.Decide implements the decide operation for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) Decide(req *PermissionRequest) PermissionPromptDecision {
	p.calls++
	if p.allow {
		return PromptAllow
	}
	return PromptDeny
}

// countingMCPApprovalPrompter.GetDeniedReason returns denied reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) GetDeniedReason() string { return "denied" }

// countingMCPApprovalPrompter.FormatDenyReason formats deny reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatDenyReason(toolName, ruleRaw string) string {
	return "denied"
}

// countingMCPApprovalPrompter.FormatHookDenied formats hook denied for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatHookDenied(toolName string) string {
	return "denied"
}

// countingMCPApprovalPrompter.FormatHookAskReason formats hook ask reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatHookAskReason(toolName string) string {
	return "ask"
}

// countingMCPApprovalPrompter.FormatAskReason formats ask reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatAskReason(toolName, ruleRaw string) string {
	return "ask"
}

// countingMCPApprovalPrompter.FormatEscalationReason formats escalation reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatEscalationReason(toolName, currentMode, requiredMode string) string {
	return "approval required"
}

// countingMCPApprovalPrompter.FormatDefaultDenied formats default denied for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatDefaultDenied(toolName, requiredMode, currentMode string) string {
	return "denied"
}

// TestQualifyMcpToolNamePreservesQualifiedNames verifies the behavior covered by qualify mcp
// tool name preserves qualified names.
func TestQualifyMcpToolNamePreservesQualifiedNames(t *testing.T) {
	if got := qualifyMcpToolName("github", "search"); got != "github::search" {
		t.Fatalf("raw tool qualification = %q", got)
	}
	if got := qualifyMcpToolName("github", "github::search"); got != "github::search" {
		t.Fatalf("double-colon qualified tool should be preserved, got %q", got)
	}
	if got := qualifyMcpToolName("github", "github/search"); got != "github/search" {
		t.Fatalf("slash qualified tool should be preserved, got %q", got)
	}
}
