// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

func TestSearchPolicyDefaultsToCodeIntent(t *testing.T) {
	if got := normalizeSearchIntent(""); got != SearchIntentCode {
		t.Fatalf("empty intent = %q, want %q", got, SearchIntentCode)
	}
	if got := normalizeSearchIntent("bad-value"); got != SearchIntentCode {
		t.Fatalf("unknown intent = %q, want %q", got, SearchIntentCode)
	}
	if got := normalizeSearchIntent("CODE"); got != SearchIntentCode {
		t.Fatalf("uppercase code intent = %q, want %q", got, SearchIntentCode)
	}
	if got := normalizeSearchIntent("sessions"); got != SearchIntentSessions {
		t.Fatalf("sessions intent = %q, want %q", got, SearchIntentSessions)
	}
}

func TestSearchPolicyExcludesTastecodeSessionsByDefault(t *testing.T) {
	baseDir := newSearchPolicyFixture(t)
	out := runSearchPolicyGrep(t, baseDir, `{"pattern":"needle"}`)

	assertSearchContains(t, out, "go/internal/source.go")
	assertSearchNotContains(t, out, ".tastecode/sessions/session.jsonl")
}

func TestSearchPolicyExcludesFlutterDartToolByDefault(t *testing.T) {
	baseDir := newSearchPolicyFixture(t)
	out := runSearchPolicyGrep(t, baseDir, `{"pattern":"needle"}`)

	assertSearchContains(t, out, "clients/flutter/tastecode_ui/lib/main.dart")
	assertSearchNotContains(t, out, "clients/flutter/tastecode_ui/.dart_tool/generated.js")
}

func TestSearchPolicyAllowsSessionsWhenIntentSessions(t *testing.T) {
	baseDir := newSearchPolicyFixture(t)
	out := runSearchPolicyGrep(t, baseDir, `{"pattern":"needle","intent":"sessions"}`)

	assertSearchContains(t, out, ".tastecode/sessions/session.jsonl")
	assertSearchContains(t, out, ".tastecode/archive/sessions/old.jsonl")
	assertSearchNotContains(t, out, "go/internal/source.go")
}

func TestSearchPolicyAllowsEverythingWhenIntentAll(t *testing.T) {
	baseDir := newSearchPolicyFixture(t)
	out := runSearchPolicyGrep(t, baseDir, `{"pattern":"needle","intent":"all"}`)

	assertSearchContains(t, out, "go/internal/source.go")
	assertSearchContains(t, out, ".tastecode/sessions/session.jsonl")
	assertSearchContains(t, out, "clients/flutter/tastecode_ui/.dart_tool/generated.js")
	assertSearchContains(t, out, "build/output.txt")
	assertSearchNotContains(t, out, ".git/config")
}

func TestSearchPolicyUsesFileListFirstForBroadRepoRootSearch(t *testing.T) {
	baseDir := t.TempDir()
	policy := BuildSearchPolicy(baseDir, baseDir, "search", "")
	if !policy.FileListFirst {
		t.Fatalf("FileListFirst = false, want true for broad repo-root search")
	}
}

func TestSearchPolicyDoesNotForceImplementationModeToFileList(t *testing.T) {
	baseDir := t.TempDir()
	input := tools.GrepSearchInput{
		Pattern:    "search",
		Path:       stringPtr(baseDir),
		OutputMode: stringPtr("implementation"),
	}
	policy := applySearchPolicyToGrepInput(baseDir, &input)
	if policy.FileListFirst {
		t.Fatalf("FileListFirst = true, want false for explicit implementation mode")
	}
	if input.OutputMode == nil || *input.OutputMode != "implementation" {
		t.Fatalf("output mode = %v, want implementation", input.OutputMode)
	}
	if policy.DefaultHeadLimit == nil || *policy.DefaultHeadLimit != broadImplementationSearchHeadLimit {
		t.Fatalf("DefaultHeadLimit = %v, want %d", policy.DefaultHeadLimit, broadImplementationSearchHeadLimit)
	}
	if input.HeadLimit == nil || *input.HeadLimit != broadImplementationSearchHeadLimit {
		t.Fatalf("head_limit = %v, want %d", input.HeadLimit, broadImplementationSearchHeadLimit)
	}
}

func TestSearchPolicyPreservesExplicitImplementationHeadLimit(t *testing.T) {
	baseDir := t.TempDir()
	explicitLimit := uint(7)
	input := tools.GrepSearchInput{
		Pattern:    "search",
		Path:       stringPtr(baseDir),
		OutputMode: stringPtr("implementation"),
		HeadLimit:  &explicitLimit,
	}
	policy := applySearchPolicyToGrepInput(baseDir, &input)
	if policy.FileListFirst {
		t.Fatalf("FileListFirst = true, want false for explicit implementation mode")
	}
	if input.HeadLimit == nil || *input.HeadLimit != explicitLimit {
		t.Fatalf("head_limit = %v, want explicit %d", input.HeadLimit, explicitLimit)
	}
}

func TestPromptSearchDefaultsInferImplementationModeFromActionPrompt(t *testing.T) {
	for _, prompt := range []string{
		"start build",
		"let do it",
		"let's do it",
		"let fix it",
		"go ahead and patch it",
	} {
		input := tools.GrepSearchInput{Pattern: "targetWorker"}
		applyPromptSearchDefaults(prompt, &input)
		if input.OutputMode == nil || *input.OutputMode != "implementation" {
			t.Fatalf("prompt %q output mode = %v, want implementation", prompt, input.OutputMode)
		}
		if input.Symbol == nil || *input.Symbol != "targetWorker" {
			t.Fatalf("prompt %q symbol = %v, want targetWorker", prompt, input.Symbol)
		}
	}
}

func TestPromptSearchDefaultsKeepNonActionSearchInFileMode(t *testing.T) {
	input := tools.GrepSearchInput{Pattern: "targetWorker"}
	applyPromptSearchDefaults("where is targetWorker mentioned?", &input)
	if input.OutputMode != nil {
		t.Fatalf("output mode = %v, want nil for non-action prompt", input.OutputMode)
	}
	if input.Symbol != nil {
		t.Fatalf("symbol = %v, want nil for non-action prompt", input.Symbol)
	}
}

func TestGrepSearchUsesLatestActionPromptForImplementationMode(t *testing.T) {
	baseDir := t.TempDir()
	source := filepath.Join(baseDir, "worker.go")
	if err := os.WriteFile(source, []byte(`package main

func callTargetWorker() {
	targetWorker()
}

func targetWorker() string {
	value := "implementation body"
	return value
}
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	exec := NewToolExecutor(baseDir)
	raw, err := exec.Execute(contextWithSearchPrompt(context.Background(), "let's do it"), "rg", `{"pattern":"targetWorker","glob":"**/*.go"}`)
	if err != nil {
		t.Fatalf("rg failed: %v; output=%s", err, raw)
	}
	var out GrepSearchOutput
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("unmarshal rg output: %v; output=%s", err, raw)
	}
	if out.Mode == nil || *out.Mode != "implementation" {
		t.Fatalf("mode = %v, want implementation", out.Mode)
	}
	if out.Content == nil || !strings.Contains(*out.Content, "func targetWorker() string") || !strings.Contains(*out.Content, "implementation body") {
		t.Fatalf("implementation content missing target body: %#v", out)
	}
	if strings.Contains(*out.Content, "func callTargetWorker()") {
		t.Fatalf("implementation content included call site:\n%s", *out.Content)
	}
}

func TestSearchPolicyDoesNotNarrowExplicitSubdirectorySearch(t *testing.T) {
	baseDir := t.TempDir()
	policy := BuildSearchPolicy(baseDir, filepath.Join(baseDir, "go/internal/runtime"), "handleGrepSearch", "")
	if policy.FileListFirst {
		t.Fatalf("FileListFirst = true, want false for explicit subdirectory search")
	}
}

func TestSearchIntentSchemaAvailableForGrepAndRg(t *testing.T) {
	specs := mvpToolSpecsByName()
	for _, name := range []string{"grep_search", "rg"} {
		spec, ok := specs[name]
		if !ok {
			t.Fatalf("missing tool spec %q", name)
		}
		properties, ok := spec.InputSchema["properties"].(map[string]interface{})
		if !ok {
			t.Fatalf("%s properties missing or wrong type", name)
		}
		if _, ok := properties["intent"]; !ok {
			t.Fatalf("%s schema missing intent property", name)
		}
		if _, ok := properties["symbol"]; !ok {
			t.Fatalf("%s schema missing symbol property", name)
		}
	}
}

func newSearchPolicyFixture(t *testing.T) string {
	t.Helper()
	baseDir := t.TempDir()
	files := []string{
		"go/internal/source.go",
		"docs/AutoByTaste/plan.md",
		"clients/flutter/tastecode_ui/lib/main.dart",
		"clients/flutter/tastecode_ui/.dart_tool/generated.js",
		".tastecode/sessions/session.jsonl",
		".tastecode/archive/sessions/old.jsonl",
		"build/output.txt",
		"node_modules/package/index.js",
		"app.log",
		".git/config",
	}
	for _, name := range files {
		path := filepath.Join(baseDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(path, []byte("needle\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return baseDir
}

func runSearchPolicyGrep(t *testing.T, baseDir string, input string) GrepSearchOutput {
	t.Helper()
	exec := NewToolExecutor(baseDir)
	raw, err := exec.Execute(context.Background(), "grep_search", input)
	if err != nil {
		t.Fatalf("grep_search failed: %v; output=%s", err, raw)
	}
	var out GrepSearchOutput
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("unmarshal grep output: %v; output=%s", err, raw)
	}
	return out
}

func assertSearchContains(t *testing.T, out GrepSearchOutput, want string) {
	t.Helper()
	for _, filename := range out.Filenames {
		if strings.Contains(filepath.ToSlash(filename), want) {
			return
		}
	}
	t.Fatalf("filenames = %v, want path containing %q", out.Filenames, want)
}

func assertSearchNotContains(t *testing.T, out GrepSearchOutput, unwanted string) {
	t.Helper()
	for _, filename := range out.Filenames {
		if strings.Contains(filepath.ToSlash(filename), unwanted) {
			t.Fatalf("filenames = %v, should not contain %q", out.Filenames, unwanted)
		}
	}
}
