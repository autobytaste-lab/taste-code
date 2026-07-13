// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package lsp

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// TestRegistersAndRetrievesServer verifies the behavior covered by registers and retrieves server.
func TestRegistersAndRetrievesServer(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, strPtr("/workspace"), []string{"hover", "completion"})

	server := registry.Get("rust")
	if server == nil {
		t.Fatal("should exist")
	}
	if server.Language != "rust" {
		t.Errorf("language = %q, want rust", server.Language)
	}
	if server.Status != LspServerStatusConnected {
		t.Errorf("status = %q, want connected", server.Status)
	}
	if len(server.Capabilities) != 2 {
		t.Errorf("capabilities len = %d, want 2", len(server.Capabilities))
	}
}

// TestFindsServerByFileExtension verifies the behavior covered by finds server by file extension.
func TestFindsServerByFileExtension(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)
	registry.Register("typescript", LspServerStatusConnected, nil, nil)

	rsServer := registry.FindServerForPath("src/main.rs")
	if rsServer == nil || rsServer.Language != "rust" {
		t.Errorf("find_server_for_path(main.rs) = %v, want rust", rsServer)
	}

	tsServer := registry.FindServerForPath("src/index.ts")
	if tsServer == nil || tsServer.Language != "typescript" {
		t.Errorf("find_server_for_path(index.ts) = %v, want typescript", tsServer)
	}

	if registry.FindServerForPath("data.csv") != nil {
		t.Error("find_server_for_path(data.csv) should be nil")
	}
}

// TestManagesDiagnostics verifies the behavior covered by manages diagnostics.
func TestManagesDiagnostics(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)

	source := "rust-analyzer"
	registry.AddDiagnostics("rust", []LspDiagnostic{{
		Path:      "src/main.rs",
		Line:      10,
		Character: 5,
		Severity:  "error",
		Message:   "mismatched types",
		Source:    &source,
	}})

	diags := registry.GetDiagnostics("src/main.rs")
	if len(diags) != 1 {
		t.Fatalf("diagnostics len = %d, want 1", len(diags))
	}
	if diags[0].Message != "mismatched types" {
		t.Errorf("message = %q, want mismatched types", diags[0].Message)
	}

	registry.ClearDiagnostics("rust")
	if len(registry.GetDiagnostics("src/main.rs")) != 0 {
		t.Error("diagnostics should be empty after clear")
	}
}

// TestReplaceDiagnosticsForPath verifies the behavior covered by replace diagnostics for path.
func TestReplaceDiagnosticsForPath(t *testing.T) {
	registry := New()
	registry.Register("go", LspServerStatusConnected, nil, nil)

	registry.AddDiagnostics("go", []LspDiagnostic{
		{Path: "main.go", Line: 1, Message: "old"},
		{Path: "other.go", Line: 2, Message: "keep"},
	})

	err := registry.ReplaceDiagnostics("go", "main.go", []LspDiagnostic{{Path: "main.go", Line: 3, Message: "new"}})
	if err != nil {
		t.Fatalf("ReplaceDiagnostics error: %v", err)
	}

	mainDiags := registry.GetDiagnostics("main.go")
	if len(mainDiags) != 1 || mainDiags[0].Message != "new" {
		t.Fatalf("main diagnostics = %#v, want replacement", mainDiags)
	}
	otherDiags := registry.GetDiagnostics("other.go")
	if len(otherDiags) != 1 || otherDiags[0].Message != "keep" {
		t.Fatalf("other diagnostics = %#v, want preserved", otherDiags)
	}
}

// TestDiagnosticsFromPublishParams verifies the behavior covered by diagnostics from publish params.
func TestDiagnosticsFromPublishParams(t *testing.T) {
	path, diagnostics, err := DiagnosticsFromPublishParams(map[string]interface{}{
		"uri": "file:///tmp/work/main.go",
		"diagnostics": []interface{}{
			map[string]interface{}{
				"range": map[string]interface{}{
					"start": map[string]interface{}{"line": float64(4), "character": float64(2)},
				},
				"severity": float64(1),
				"message":  "undefined: value",
				"source":   "gopls",
			},
		},
	})
	if err != nil {
		t.Fatalf("DiagnosticsFromPublishParams error: %v", err)
	}
	if path != "/tmp/work/main.go" {
		t.Fatalf("path = %q, want /tmp/work/main.go", path)
	}
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics len = %d, want 1", len(diagnostics))
	}
	if diagnostics[0].Line != 5 || diagnostics[0].Character != 2 {
		t.Fatalf("position = %d:%d, want 5:2", diagnostics[0].Line, diagnostics[0].Character)
	}
	if diagnostics[0].Severity != "error" || diagnostics[0].Message != "undefined: value" {
		t.Fatalf("diagnostic = %#v, want error message", diagnostics[0])
	}
	if diagnostics[0].Source == nil || *diagnostics[0].Source != "gopls" {
		t.Fatalf("source = %#v, want gopls", diagnostics[0].Source)
	}
}

// TestDispatchesDiagnosticsAction verifies the behavior covered by dispatches diagnostics action.
func TestDispatchesDiagnosticsAction(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)
	registry.AddDiagnostics("rust", []LspDiagnostic{{
		Path:      "src/lib.rs",
		Line:      1,
		Character: 0,
		Severity:  "warning",
		Message:   "unused import",
	}})

	path := "src/lib.rs"
	result, err := registry.Dispatch("diagnostics", &path, nil, nil, nil)
	if err != nil {
		t.Fatalf("dispatch error: %v", err)
	}
	if result["count"].(int) != 1 {
		t.Errorf("count = %v, want 1", result["count"])
	}
}

// TestDispatchesHoverAction verifies the behavior covered by dispatches hover action.
func TestDispatchesHoverAction(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)

	path := "src/main.rs"
	line := 10
	character := 5
	result, err := registry.Dispatch("hover", &path, &line, &character, nil)
	if err != nil {
		t.Fatalf("dispatch error: %v", err)
	}
	if result["action"] != "hover" {
		t.Errorf("action = %v, want hover", result["action"])
	}
	if result["language"] != "rust" {
		t.Errorf("language = %v, want rust", result["language"])
	}
}

// TestDispatchUsesLiveInvokerWhenCommandConfigured verifies the behavior covered by dispatch
// uses live invoker when command configured.
func TestDispatchUsesLiveInvokerWhenCommandConfigured(t *testing.T) {
	registry := New()
	registry.RegisterWithCommandArgs("go", LspServerStatusConnected, nil, []string{"hover"}, "fake-lsp", []string{"serve"})
	registry.SetInvoker(func(ctx context.Context, server LspServerState, action LspAction, path string, line *int, character *int, query *string) (map[string]interface{}, error) {
		if server.CommandPath != "fake-lsp" {
			t.Fatalf("CommandPath = %q, want fake-lsp", server.CommandPath)
		}
		if len(server.CommandArgs) != 1 || server.CommandArgs[0] != "serve" {
			t.Fatalf("CommandArgs = %v, want [serve]", server.CommandArgs)
		}
		if action != LspActionHover {
			t.Fatalf("action = %q, want hover", action)
		}
		if path != "main.go" {
			t.Fatalf("path = %q, want main.go", path)
		}
		if line == nil || *line != 3 {
			t.Fatalf("line = %v, want 3", line)
		}
		return map[string]interface{}{
			"action":   string(action),
			"language": server.Language,
			"status":   "ok",
			"result":   map[string]interface{}{"contents": "live hover"},
		}, nil
	})

	path := "main.go"
	line := 3
	character := 2
	result, err := registry.Dispatch("hover", &path, &line, &character, nil)
	if err != nil {
		t.Fatalf("dispatch error: %v", err)
	}
	if result["status"] != "ok" {
		t.Errorf("status = %v, want ok", result["status"])
	}
	if result["language"] != "go" {
		t.Errorf("language = %v, want go", result["language"])
	}
}

// TestServerHealthAndRestartMetadata verifies the behavior covered by server health and
// restart metadata.
func TestServerHealthAndRestartMetadata(t *testing.T) {
	registry := New()
	registry.RegisterWithCommandArgs("go", LspServerStatusConnected, nil, []string{"hover"}, "gopls", []string{"serve"})

	server := registry.Get("go")
	if server == nil {
		t.Fatal("go server should exist")
	}
	if server.LastHealthCheck <= 0 {
		t.Fatalf("LastHealthCheck = %d, want > 0", server.LastHealthCheck)
	}

	if err := registry.MarkError("go", fmt.Errorf("server failed")); err != nil {
		t.Fatalf("MarkError: %v", err)
	}
	server = registry.Get("go")
	if server.Status != LspServerStatusError {
		t.Fatalf("status = %s, want error", server.Status)
	}
	if server.LastError != "server failed" {
		t.Fatalf("LastError = %q, want server failed", server.LastError)
	}

	if err := registry.MarkRestarted("go"); err != nil {
		t.Fatalf("MarkRestarted: %v", err)
	}
	server = registry.Get("go")
	if server.Status != LspServerStatusConnected {
		t.Fatalf("status after restart = %s, want connected", server.Status)
	}
	if server.LastError != "" {
		t.Fatalf("LastError after restart = %q, want empty", server.LastError)
	}
	if server.RestartCount != 1 {
		t.Fatalf("RestartCount = %d, want 1", server.RestartCount)
	}
}

// TestRejectsActionOnDisconnectedServer verifies the behavior covered by rejects action on
// disconnected server.
func TestRejectsActionOnDisconnectedServer(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusDisconnected, nil, nil)

	path := "src/main.rs"
	line := 1
	character := 0
	_, err := registry.Dispatch("hover", &path, &line, &character, nil)
	if err == nil {
		t.Error("should error on disconnected server")
	}
}

// TestRejectsUnknownAction verifies the behavior covered by rejects unknown action.
func TestRejectsUnknownAction(t *testing.T) {
	registry := New()
	path := "file.rs"
	_, err := registry.Dispatch("unknown_action", &path, nil, nil, nil)
	if err == nil {
		t.Error("should error on unknown action")
	}
}

// TestDisconnectsServer verifies the behavior covered by disconnects server.
func TestDisconnectsServer(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)
	if registry.Len() != 1 {
		t.Errorf("len = %d, want 1", registry.Len())
	}

	removed := registry.Disconnect("rust")
	if removed == nil {
		t.Error("removed should not be nil")
	}
	if !registry.IsEmpty() {
		t.Error("registry should be empty after disconnect")
	}
}

// TestLspActionFromStrAllAliases verifies the behavior covered by lsp action from str all aliases.
func TestLspActionFromStrAllAliases(t *testing.T) {
	cases := []struct {
		input    string
		expected LspAction
		ok       bool
	}{
		{"diagnostics", LspActionDiagnostics, true},
		{"hover", LspActionHover, true},
		{"definition", LspActionDefinition, true},
		{"goto_definition", LspActionDefinition, true},
		{"references", LspActionReferences, true},
		{"find_references", LspActionReferences, true},
		{"completion", LspActionCompletion, true},
		{"completions", LspActionCompletion, true},
		{"symbols", LspActionSymbols, true},
		{"document_symbols", LspActionSymbols, true},
		{"format", LspActionFormat, true},
		{"formatting", LspActionFormat, true},
		{"unknown", "", false},
	}

	for _, tc := range cases {
		action, ok := LspActionFromString(tc.input)
		if ok != tc.ok {
			t.Errorf("LspActionFromString(%q) ok = %v, want %v", tc.input, ok, tc.ok)
		}
		if action != tc.expected {
			t.Errorf("LspActionFromString(%q) = %v, want %v", tc.input, action, tc.expected)
		}
	}
}

// TestLspServerStatusDisplayAllVariants verifies the behavior covered by lsp server status
// display all variants.
func TestLspServerStatusDisplayAllVariants(t *testing.T) {
	cases := []struct {
		status   LspServerStatus
		expected string
	}{
		{LspServerStatusConnected, "connected"},
		{LspServerStatusDisconnected, "disconnected"},
		{LspServerStatusStarting, "starting"},
		{LspServerStatusError, "error"},
	}

	for _, tc := range cases {
		if tc.status.String() != tc.expected {
			t.Errorf("LspServerStatus(%q).String() = %q, want %q", tc.status, tc.status.String(), tc.expected)
		}
	}
}

// TestDispatchDiagnosticsWithoutPathAggregates verifies the behavior covered by dispatch
// diagnostics without path aggregates.
func TestDispatchDiagnosticsWithoutPathAggregates(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)
	registry.Register("python", LspServerStatusConnected, nil, nil)

	rustSource := "rust-analyzer"
	registry.AddDiagnostics("rust", []LspDiagnostic{{
		Path:      "src/lib.rs",
		Line:      1,
		Character: 0,
		Severity:  "warning",
		Message:   "unused import",
		Source:    &rustSource,
	}})

	pySource := "pyright"
	registry.AddDiagnostics("python", []LspDiagnostic{{
		Path:      "script.py",
		Line:      2,
		Character: 4,
		Severity:  "error",
		Message:   "undefined name",
		Source:    &pySource,
	}})

	result, err := registry.Dispatch("diagnostics", nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("aggregate diagnostics error: %v", err)
	}
	if result["action"] != "diagnostics" {
		t.Errorf("action = %v, want diagnostics", result["action"])
	}
	if result["count"].(int) != 2 {
		t.Errorf("count = %v, want 2", result["count"])
	}
	diags := result["diagnostics"].([]LspDiagnostic)
	if len(diags) != 2 {
		t.Errorf("diagnostics len = %d, want 2", len(diags))
	}
}

// TestDispatchNonDiagnosticsRequiresPath verifies the behavior covered by dispatch non
// diagnostics requires path.
func TestDispatchNonDiagnosticsRequiresPath(t *testing.T) {
	registry := New()
	line := 1
	character := 0
	_, err := registry.Dispatch("hover", nil, &line, &character, nil)
	if err == nil {
		t.Fatal("path should be required")
	}
	if err.Error() != "path is required for this LSP action" {
		t.Errorf("error = %q, want 'path is required for this LSP action'", err.Error())
	}
}

// TestDispatchNoServerForPathErrors verifies the behavior covered by dispatch no server for
// path errors.
func TestDispatchNoServerForPathErrors(t *testing.T) {
	registry := New()
	path := "notes.md"
	line := 1
	character := 0
	_, err := registry.Dispatch("hover", &path, &line, &character, nil)
	if err == nil {
		t.Fatal("missing server should fail")
	}
	if !strings.Contains(err.Error(), "no LSP server available for path: notes.md") {
		t.Errorf("error = %q, should contain 'no LSP server available for path: notes.md'", err.Error())
	}
}

// TestDispatchDisconnectedServerErrorPayload verifies the behavior covered by dispatch
// disconnected server error payload.
func TestDispatchDisconnectedServerErrorPayload(t *testing.T) {
	registry := New()
	registry.Register("typescript", LspServerStatusDisconnected, nil, nil)

	path := "src/index.ts"
	line := 3
	character := 2
	_, err := registry.Dispatch("hover", &path, &line, &character, nil)
	if err == nil {
		t.Fatal("disconnected server should fail")
	}
	if !strings.Contains(err.Error(), "typescript") {
		t.Errorf("error = %q, should contain 'typescript'", err.Error())
	}
	if !strings.Contains(err.Error(), "disconnected") {
		t.Errorf("error = %q, should contain 'disconnected'", err.Error())
	}
}

// TestFindServerForAllExtensions verifies the behavior covered by find server for all extensions.
func TestFindServerForAllExtensions(t *testing.T) {
	registry := New()
	for _, language := range []string{
		"rust", "typescript", "javascript", "python", "go",
		"java", "c", "cpp", "ruby", "lua",
	} {
		registry.Register(language, LspServerStatusConnected, nil, nil)
	}

	cases := []struct {
		path     string
		expected string
	}{
		{"src/main.rs", "rust"},
		{"src/index.ts", "typescript"},
		{"src/view.tsx", "typescript"},
		{"src/app.js", "javascript"},
		{"src/app.jsx", "javascript"},
		{"script.py", "python"},
		{"main.go", "go"},
		{"Main.java", "java"},
		{"native.c", "c"},
		{"native.h", "c"},
		{"native.cpp", "cpp"},
		{"native.hpp", "cpp"},
		{"native.cc", "cpp"},
		{"script.rb", "ruby"},
		{"script.lua", "lua"},
	}

	for _, tc := range cases {
		server := registry.FindServerForPath(tc.path)
		if server == nil || server.Language != tc.expected {
			t.Errorf("FindServerForPath(%q) = %v, want %q", tc.path, server, tc.expected)
		}
	}
}

// TestFindServerForPathNoExtension verifies the behavior covered by find server for path no extension.
func TestFindServerForPathNoExtension(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)

	if registry.FindServerForPath("Makefile") != nil {
		t.Error("FindServerForPath(Makefile) should be nil")
	}
}

// TestListServersWithMultiple verifies the behavior covered by list servers with multiple.
func TestListServersWithMultiple(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)
	registry.Register("typescript", LspServerStatusStarting, nil, nil)
	registry.Register("python", LspServerStatusError, nil, nil)

	servers := registry.ListServers()
	if len(servers) != 3 {
		t.Fatalf("servers len = %d, want 3", len(servers))
	}

	found := make(map[string]bool)
	for _, s := range servers {
		found[s.Language] = true
	}
	for _, lang := range []string{"rust", "typescript", "python"} {
		if !found[lang] {
			t.Errorf("missing language %q in list", lang)
		}
	}
}

// TestGetMissingServerReturnsNone verifies the behavior covered by get missing server returns none.
func TestGetMissingServerReturnsNone(t *testing.T) {
	registry := New()
	if registry.Get("missing") != nil {
		t.Error("Get(missing) should be nil")
	}
}

// TestAddDiagnosticsMissingLanguageErrors verifies the behavior covered by add diagnostics
// missing language errors.
func TestAddDiagnosticsMissingLanguageErrors(t *testing.T) {
	registry := New()
	err := registry.AddDiagnostics("missing", nil)
	if err == nil {
		t.Fatal("missing language should fail")
	}
	if !strings.Contains(err.Error(), "LSP server not found for language: missing") {
		t.Errorf("error = %q, should contain 'LSP server not found for language: missing'", err.Error())
	}
}

// TestGetDiagnosticsAcrossServers verifies the behavior covered by get diagnostics across servers.
func TestGetDiagnosticsAcrossServers(t *testing.T) {
	registry := New()
	sharedPath := "shared/file.txt"
	registry.Register("rust", LspServerStatusConnected, nil, nil)
	registry.Register("python", LspServerStatusConnected, nil, nil)

	registry.AddDiagnostics("rust", []LspDiagnostic{{
		Path:      sharedPath,
		Line:      4,
		Character: 1,
		Severity:  "warning",
		Message:   "warn",
	}})
	registry.AddDiagnostics("python", []LspDiagnostic{{
		Path:      sharedPath,
		Line:      8,
		Character: 3,
		Severity:  "error",
		Message:   "err",
	}})

	diagnostics := registry.GetDiagnostics(sharedPath)
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostics len = %d, want 2", len(diagnostics))
	}

	found := make(map[string]bool)
	for _, d := range diagnostics {
		found[d.Message] = true
	}
	if !found["warn"] || !found["err"] {
		t.Errorf("missing messages: found = %v", found)
	}
}

// TestClearDiagnosticsMissingLanguageErrors verifies the behavior covered by clear diagnostics
// missing language errors.
func TestClearDiagnosticsMissingLanguageErrors(t *testing.T) {
	registry := New()
	err := registry.ClearDiagnostics("missing")
	if err == nil {
		t.Fatal("missing language should fail")
	}
	if !strings.Contains(err.Error(), "LSP server not found for language: missing") {
		t.Errorf("error = %q, should contain 'LSP server not found for language: missing'", err.Error())
	}
}

// TestEvictStaleRemovesDisconnectedServersBeyondTTL verifies the behavior covered by evict
// stale removes disconnected servers beyond ttl.
func TestEvictStaleRemovesDisconnectedServersBeyondTTL(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusDisconnected, nil, nil)
	registry.Register("typescript", LspServerStatusConnected, nil, nil)

	// 0-second TTL to evict immediately
	evicted := registry.EvictStale(0)
	if evicted != 1 {
		t.Errorf("evicted = %d, want 1", evicted)
	}
	if registry.Len() != 1 {
		t.Errorf("len = %d, want 1", registry.Len())
	}
	if registry.Get("rust") != nil {
		t.Error("rust server should be evicted")
	}
	if registry.Get("typescript") == nil {
		t.Error("typescript server should remain")
	}
}

// TestEvictStalePreservesConnectedAndStarting verifies the behavior covered by evict stale
// preserves connected and starting.
func TestEvictStalePreservesConnectedAndStarting(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)
	registry.Register("go", LspServerStatusStarting, nil, nil)

	// 0-second TTL should NOT evict connected or starting servers
	evicted := registry.EvictStale(0)
	if evicted != 0 {
		t.Errorf("evicted = %d, want 0", evicted)
	}
	if registry.Len() != 2 {
		t.Errorf("len = %d, want 2", registry.Len())
	}
}

// TestEvictStaleDefaultUses30minTTL verifies the behavior covered by evict stale default uses
// 30 min ttl.
func TestEvictStaleDefaultUses30minTTL(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusDisconnected, nil, nil)

	// Freshly registered servers should NOT be evicted with default 1800s TTL
	evicted := registry.EvictStaleDefault()
	if evicted != 0 {
		t.Errorf("evicted = %d, want 0", evicted)
	}
}

// TestServerStateHasRegisteredAt verifies the behavior covered by server state has registered at.
func TestServerStateHasRegisteredAt(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)
	server := registry.Get("rust")
	if server == nil {
		t.Fatal("should exist")
	}
	if server.RegisteredAt <= 0 {
		t.Errorf("registered_at = %d, should be > 0", server.RegisteredAt)
	}
}

// strPtr implements the str ptr operation.
func strPtr(s string) *string {
	return &s
}
