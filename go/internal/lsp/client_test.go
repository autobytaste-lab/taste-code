package lsp

import (
	"context"
	"strings"
	"testing"
)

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

func TestRejectsUnknownAction(t *testing.T) {
	registry := New()
	path := "file.rs"
	_, err := registry.Dispatch("unknown_action", &path, nil, nil, nil)
	if err == nil {
		t.Error("should error on unknown action")
	}
}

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

func TestFindServerForPathNoExtension(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusConnected, nil, nil)

	if registry.FindServerForPath("Makefile") != nil {
		t.Error("FindServerForPath(Makefile) should be nil")
	}
}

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

func TestGetMissingServerReturnsNone(t *testing.T) {
	registry := New()
	if registry.Get("missing") != nil {
		t.Error("Get(missing) should be nil")
	}
}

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

func TestEvictStaleDefaultUses30minTTL(t *testing.T) {
	registry := New()
	registry.Register("rust", LspServerStatusDisconnected, nil, nil)

	// Freshly registered servers should NOT be evicted with default 1800s TTL
	evicted := registry.EvictStaleDefault()
	if evicted != 0 {
		t.Errorf("evicted = %d, want 0", evicted)
	}
}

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

func strPtr(s string) *string {
	return &s
}
