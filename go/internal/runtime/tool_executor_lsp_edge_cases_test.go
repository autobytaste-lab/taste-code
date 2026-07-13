// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/lsp"
)

// TestHandleLSPDispatchesAllExtensions verifies the behavior covered by handle lsp dispatches
// all extensions.
func TestHandleLSPDispatchesAllExtensions(t *testing.T) {
	// given
	reg := GetLspRegistry()
	extensions := []struct {
		path     string
		language string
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

	for _, tc := range extensions {
		reg.Register(tc.language, lsp.LspServerStatusConnected, nil, nil)
	}

	for _, tc := range extensions {
		t.Run(tc.path, func(t *testing.T) {
			input, _ := json.Marshal(map[string]interface{}{
				"action":    "hover",
				"path":      tc.path,
				"line":      1,
				"character": 0,
			})

			output, err := handleLSP(string(input))
			if err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.path, err)
			}

			var result map[string]interface{}
			if err := json.Unmarshal([]byte(output), &result); err != nil {
				t.Fatalf("invalid JSON output: %v", err)
			}

			if result["language"] != tc.language {
				t.Errorf("expected language %s for %s, got %v", tc.language, tc.path, result["language"])
			}
		})
	}
}

// TestHandleLSPDispatchesWithLineAndCharacter verifies the behavior covered by handle lsp
// dispatches with line and character.
func TestHandleLSPDispatchesWithLineAndCharacter(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      42,
		"character": 15,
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

	if result["line"] != float64(42) {
		t.Errorf("expected line 42, got %v", result["line"])
	}
	if result["character"] != float64(15) {
		t.Errorf("expected character 15, got %v", result["character"])
	}
}

// TestHandleLSPDispatchesNoLineOrCharacter verifies the behavior covered by handle lsp
// dispatches no line or character.
func TestHandleLSPDispatchesNoLineOrCharacter(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action": "symbols",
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

	if result["action"] != "symbols" {
		t.Errorf("expected action symbols, got %v", result["action"])
	}
}

// TestHandleLSPDispatchesStartingServerRejected verifies the behavior covered by handle lsp
// dispatches starting server rejected.
func TestHandleLSPDispatchesStartingServerRejected(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusStarting, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": 0,
	})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error for starting server")
	}
}

// TestHandleLSPDispatchesErrorServerRejected verifies the behavior covered by handle lsp
// dispatches error server rejected.
func TestHandleLSPDispatchesErrorServerRejected(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusError, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": 0,
	})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error for error server")
	}
}

// TestHandleLSPDispatchesDiagnosticsAggregatesAcrossServers verifies the behavior covered by
// handle lsp dispatches diagnostics aggregates across servers.
func TestHandleLSPDispatchesDiagnosticsAggregatesAcrossServers(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)
	reg.Register("python", lsp.LspServerStatusConnected, nil, nil)
	reg.AddDiagnostics("rust", []lsp.LspDiagnostic{
		{Path: "shared/file.txt", Line: 4, Character: 1, Severity: "warning", Message: "warn"},
	})
	reg.AddDiagnostics("python", []lsp.LspDiagnostic{
		{Path: "shared/file.txt", Line: 8, Character: 3, Severity: "error", Message: "err"},
	})

	input, _ := json.Marshal(map[string]interface{}{
		"action": "diagnostics",
		"path":   "shared/file.txt",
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

	if result["count"] != float64(2) {
		t.Errorf("expected count 2, got %v", result["count"])
	}
}

// TestHandleLSPDispatchesWithRootPath verifies the behavior covered by handle lsp dispatches
// with root path.
func TestHandleLSPDispatchesWithRootPath(t *testing.T) {
	// given
	reg := GetLspRegistry()
	rootPath := "/workspace"
	reg.Register("rust", lsp.LspServerStatusConnected, &rootPath, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": 0,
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

// TestHandleLSPDispatchesWithCapabilities verifies the behavior covered by handle lsp
// dispatches with capabilities.
func TestHandleLSPDispatchesWithCapabilities(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, []string{"hover", "completion"})

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": 0,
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

// TestHandleLSPDispatchesWithLineZero verifies the behavior covered by handle lsp dispatches
// with line zero.
func TestHandleLSPDispatchesWithLineZero(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      0,
		"character": 0,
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

	if result["line"] != float64(0) {
		t.Errorf("expected line 0, got %v", result["line"])
	}
}

// TestHandleLSPDispatchesWithCharacterZero verifies the behavior covered by handle lsp
// dispatches with character zero.
func TestHandleLSPDispatchesWithCharacterZero(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": 0,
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

	if result["character"] != float64(0) {
		t.Errorf("expected character 0, got %v", result["character"])
	}
}

// TestHandleLSPDispatchesWithEmptyQuery verifies the behavior covered by handle lsp dispatches
// with empty query.
func TestHandleLSPDispatchesWithEmptyQuery(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": 0,
		"query":     "",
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

// TestHandleLSPDispatchesWithEmptyPath verifies the behavior covered by handle lsp dispatches
// with empty path.
func TestHandleLSPDispatchesWithEmptyPath(t *testing.T) {
	// given
	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "",
		"line":      1,
		"character": 0,
	})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error when path is empty")
	}
}

// TestHandleLSPDispatchesWithNonStringAction verifies the behavior covered by handle lsp
// dispatches with non string action.
func TestHandleLSPDispatchesWithNonStringAction(t *testing.T) {
	// given
	input, _ := json.Marshal(map[string]interface{}{"action": 123})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error when action is not a string")
	}
}

// TestHandleLSPDispatchesWithNonStringPath verifies the behavior covered by handle lsp
// dispatches with non string path.
func TestHandleLSPDispatchesWithNonStringPath(t *testing.T) {
	// given
	input, _ := json.Marshal(map[string]interface{}{
		"action": "hover",
		"path":   123,
	})

	// when
	_, err := handleLSP(string(input))

	// then
	if err == nil {
		t.Fatal("expected error when path is not a string")
	}
}

// TestHandleLSPDispatchesWithNonNumericLine verifies the behavior covered by handle lsp
// dispatches with non numeric line.
func TestHandleLSPDispatchesWithNonNumericLine(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      "ten",
		"character": 0,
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

	// line should be omitted since it's not a valid float64
	if _, ok := result["line"]; ok {
		t.Errorf("expected line to be omitted, got %v", result["line"])
	}
}

// TestHandleLSPDispatchesWithNonNumericCharacter verifies the behavior covered by handle lsp
// dispatches with non numeric character.
func TestHandleLSPDispatchesWithNonNumericCharacter(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": "five",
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

	// character should be omitted since it's not a valid float64
	if _, ok := result["character"]; ok {
		t.Errorf("expected character to be omitted, got %v", result["character"])
	}
}

// TestHandleLSPDispatchesWithNonStringQuery verifies the behavior covered by handle lsp
// dispatches with non string query.
func TestHandleLSPDispatchesWithNonStringQuery(t *testing.T) {
	// given
	reg := GetLspRegistry()
	reg.Register("rust", lsp.LspServerStatusConnected, nil, nil)

	input, _ := json.Marshal(map[string]interface{}{
		"action":    "hover",
		"path":      "src/main.rs",
		"line":      1,
		"character": 0,
		"query":     123,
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

	// query should be omitted since it's not a valid string
	if _, ok := result["query"]; ok {
		t.Errorf("expected query to be omitted, got %v", result["query"])
	}
}
