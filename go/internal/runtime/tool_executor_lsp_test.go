// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/lsp"
)

// TestHandleLSPRequiresAction verifies the behavior covered by handle lsp requires action.
func TestHandleLSPRequiresAction(t *testing.T) {
	// given
	input, _ := json.Marshal(map[string]interface{}{"path": "src/main.rs"})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error when action is missing")
	}
}

// TestHandleLSPRejectsUnknownAction verifies the behavior covered by handle lsp rejects
// unknown action.
func TestHandleLSPRejectsUnknownAction(t *testing.T) {
	// given
	input, _ := json.Marshal(map[string]interface{}{"action": "unknown_action"})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error for unknown action")
	}
}

// TestHandleLSPDispatchesDiagnostics verifies the behavior covered by handle lsp dispatches
// diagnostics.
func TestHandleLSPDispatchesDiagnostics(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)
	reg.AddDiagnostics("rust", []lsp.LspDiagnostic{
		{
			Path:      "src/lib.rs",
			Line:      1,
			Character: 0,
			Severity:  "warning",
			Message:   "unused import",
		},
	})

	input, _ := json.Marshal(map[string]interface{}{
		"action": "diagnostics",
		"path":   "src/lib.rs",
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "diagnostics" {
		t.Errorf("expected action diagnostics, got %v", result["action"])
	}
	if result["count"] != float64(1) {
		t.Errorf("expected count 1, got %v", result["count"])
	}
}

// TestHandleLSPDispatchesHover verifies the behavior covered by handle lsp dispatches hover.
func TestHandleLSPDispatchesHover(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      10,
		"character": 5,
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "hover" {
		t.Errorf("expected action hover, got %v", result["action"])
	}
	if result["language"] != "rust" {
		t.Errorf("expected language rust, got %v", result["language"])
	}
}

// TestHandleLSPRejectsDisconnectedServer verifies the behavior covered by handle lsp rejects
// disconnected server.
func TestHandleLSPRejectsDisconnectedServer(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("typescript", lsp.LspServerStatusDisconnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/index.ts",
		"line":      1,
		"character": 0,
	})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error for disconnected server")
	}
}

// TestHandleLSPRejectsMissingPath verifies the behavior covered by handle lsp rejects missing path.
func TestHandleLSPRejectsMissingPath(t *testing.T) {
	// given
	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"line":      1,
		"character": 0,
	})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error when path is missing")
	}
}

// TestHandleLSPRejectsInvalidJSON verifies the behavior covered by handle lsp rejects invalid json.
func TestHandleLSPRejectsInvalidJSON(t *testing.T) {
	// given
	input := "not valid json"

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// TestHandleLSPDispatchesCompletion verifies the behavior covered by handle lsp dispatches completion.
func TestHandleLSPDispatchesCompletion(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("python", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "completion",
		"path":      "script.py",
		"line":      5,
		"character": 10,
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "completion" {
		t.Errorf("expected action completion, got %v", result["action"])
	}
	if result["language"] != "python" {
		t.Errorf("expected language python, got %v", result["language"])
	}
}

// TestHandleLSPDispatchesDefinition verifies the behavior covered by handle lsp dispatches definition.
func TestHandleLSPDispatchesDefinition(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("go", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "definition",
		"path":      "main.go",
		"line":      3,
		"character": 8,
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "definition" {
		t.Errorf("expected action definition, got %v", result["action"])
	}
	if result["language"] != "go" {
		t.Errorf("expected language go, got %v", result["language"])
	}
}

// TestHandleLSPDispatchesReferences verifies the behavior covered by handle lsp dispatches references.
func TestHandleLSPDispatchesReferences(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("javascript", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "references",
		"path":      "app.js",
		"line":      15,
		"character": 3,
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "references" {
		t.Errorf("expected action references, got %v", result["action"])
	}
}

// TestHandleLSPDispatchesSymbols verifies the behavior covered by handle lsp dispatches symbols.
func TestHandleLSPDispatchesSymbols(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("java", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action": "symbols",
		"path":   "Main.java",
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "symbols" {
		t.Errorf("expected action symbols, got %v", result["action"])
	}
}

// TestHandleLSPDispatchesFormat verifies the behavior covered by handle lsp dispatches format.
func TestHandleLSPDispatchesFormat(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action": "format",
		"path":   "src/main.rs",
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "format" {
		t.Errorf("expected action format, got %v", result["action"])
	}
}

// TestHandleLSPDispatchesDiagnosticsWithoutPath verifies the behavior covered by handle lsp
// dispatches diagnostics without path.
func TestHandleLSPDispatchesDiagnosticsWithoutPath(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)
	reg.Register("python", lsp.LspServerStatusConnected, nil, nil)
	reg.AddDiagnostics("rust", []lsp.LspDiagnostic{
		{Path: "src/lib.rs", Line: 1, Character: 0, Severity: "warning", Message: "unused import"},
	})
	reg.AddDiagnostics("python", []lsp.LspDiagnostic{
		{Path: "script.py", Line: 2, Character: 4, Severity: "error", Message: "undefined name"},
	})

	input, _ := json.Marshal(map[string]interface{}{
		"action": "diagnostics",
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "diagnostics" {
		t.Errorf("expected action diagnostics, got %v", result["action"])
	}
	if result["count"] != float64(2) {
		t.Errorf("expected count 2, got %v", result["count"])
	}
}

// TestHandleLSPNoServerForPath verifies the behavior covered by handle lsp no server for path.
func TestHandleLSPNoServerForPath(t *testing.T) {
	// given
	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "notes.md",
		"line":      1,
		"character": 0,
	})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error for unsupported file type")
	}
}

// TestHandleLSPAliasActions verifies the behavior covered by handle lsp alias actions.
func TestHandleLSPAliasActions(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	aliases := []struct {
		action   string
		expected string
	}{
		{"goto_definition", "definition"},
		{"find_references", "references"},
		{"completions", "completion"},
		{"document_symbols", "symbols"},
		{"formatting", "format"},
	}

	for _, tc := range aliases {
		t.Run(tc.action, func(t *testing.T) {
			input, _ := json.Marshal(map[string]interface{}{
				"action":    tc.action,
				"path":      "src/main.rs",
				"line":      1,
				"character": 0,
			})

			output, err := handleLSP(string(input))
			if err != nil {
				t.Fatalf("unexpected error for alias %s: %v", tc.action, err)
			}

			var result map[string]interface{}
			if err := json.Unmarshal([]byte(output), &result); err != nil {
				t.Fatalf("invalid JSON output: %v", err)
			}

			if result["action"] != tc.expected {
				t.Errorf("expected action %s, got %v", tc.expected, result["action"])
			}
		})
	}
}

// TestHandleLSPWithQuery verifies the behavior covered by handle lsp with query.
func TestHandleLSPWithQuery(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": 0,
		"query":     "some query",
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "hover" {
		t.Errorf("expected action hover, got %v", result["action"])
	}
}

// TestHandleLSPViaToolExecutor verifies the behavior covered by handle lsp via tool executor.
func TestHandleLSPViaToolExecutor(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": 0,
	})

	executor := NewToolExecutor(t.TempDir())

	// when
	output, err := executor.Execute(context.Background(), "lsp", string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["action"] != "hover" {
		t.Errorf("expected action hover, got %v", result["action"])
	}
}

// TestHandleLSPRequiresNonEmptyAction verifies the behavior covered by handle lsp requires non
// empty action.
func TestHandleLSPRequiresNonEmptyAction(t *testing.T) {
	// given
	input, _ := json.Marshal(map[string]interface{}{"action": ""})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error when action is empty")
	}
}

// TestHandleLSPDispatchesDiagnosticsWithSource verifies the behavior covered by handle lsp
// dispatches diagnostics with source.
func TestHandleLSPDispatchesDiagnosticsWithSource(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	source := "rust-analyzer"
	reg.AddDiagnostics("rust", []lsp.LspDiagnostic{
		{
			Path:      "src/main.rs",
			Line:      10,
			Character: 5,
			Severity:  "error",
			Message:   "mismatched types",
			Source:    &source,
		},
	})

	input, _ := json.Marshal(map[string]interface{}{
		"action": "diagnostics",
		"path":   "src/main.rs",
	})

	// when
	output, err := handleLSP(string(input))

	// then
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if result["count"] != float64(1) {
		t.Errorf("expected count 1, got %v", result["count"])
	}
}
