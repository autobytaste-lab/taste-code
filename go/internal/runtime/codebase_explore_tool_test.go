// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCodebaseExploreRecommendsTaskRelevantFiles verifies the behavior covered by codebase
// explore recommends task relevant files.
func TestCodebaseExploreRecommendsTaskRelevantFiles(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	writeExploreTestFile(t, root, "go.mod", "module example.com/app\n\ngo 1.22\n")
	writeExploreTestFile(t, root, "cmd/app/main.go", "package main\n\nfunc main() {}\n")
	writeExploreTestFile(t, root, "internal/runtime/service.go", "package runtime\n\n// TODO: tighten tool failure handling.\nfunc RunService() {}\n")
	writeExploreTestFile(t, root, "internal/runtime/service_test.go", "package runtime\n\nimport \"testing\"\n\nfunc TestRunService(t *testing.T) {}\n")

	output := runCodebaseExploreTestTool(t, root, `{"objective":"debug runtime service tool failure","focus":"risks","max_files":5}`)
	if output.Type != "codebase_explore" {
		t.Fatalf("type = %q, want codebase_explore", output.Type)
	}
	if got := output.Coverage.Languages["go"]; got < 3 {
		t.Fatalf("go language coverage = %d, want at least 3; output=%+v", got, output.Coverage)
	}
	if !exploreStringSliceContains(output.Commands, "go test ./...") {
		t.Fatalf("commands missing go test ./...: %#v", output.Commands)
	}
	if !exploreReadsContain(output.RecommendedReads, "internal/runtime/service.go") {
		t.Fatalf("recommended reads missing runtime service: %#v", output.RecommendedReads)
	}
	if !exploreRisksContain(output.Risks, "internal/runtime/service.go", "TODO") {
		t.Fatalf("risks missing TODO signal: %#v", output.Risks)
	}
}

// TestCodebaseExplorePathScope verifies the behavior covered by codebase explore path scope.
func TestCodebaseExplorePathScope(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	writeExploreTestFile(t, root, "go.mod", "module example.com/app\n\ngo 1.22\n")
	writeExploreTestFile(t, root, "cmd/app/main.go", "package main\n\nfunc main() {}\n")
	writeExploreTestFile(t, root, "internal/runtime/service.go", "package runtime\n\nfunc RunService() {}\n")
	writeExploreTestFile(t, root, "internal/runtime/service_test.go", "package runtime\n\nimport \"testing\"\n\nfunc TestRunService(t *testing.T) {}\n")

	output := runCodebaseExploreTestTool(t, root, `{"paths":["internal/runtime"],"max_files":10}`)
	if output.Coverage.FileCount != 2 {
		t.Fatalf("scoped file count = %d, want 2; output=%+v", output.Coverage.FileCount, output.Coverage)
	}
	if exploreReadsContain(output.RecommendedReads, "cmd/app/main.go") {
		t.Fatalf("recommended reads should respect path scope: %#v", output.RecommendedReads)
	}
	if !exploreReadsContain(output.RecommendedReads, "internal/runtime/service.go") {
		t.Fatalf("recommended reads missing scoped service: %#v", output.RecommendedReads)
	}
}

// TestCodebaseExplorePathScopeBypassesWorkspaceInventoryLimit verifies explicit scopes are
// inventoried even when the workspace-wide file walk reaches its cap before that scope.
func TestCodebaseExplorePathScopeBypassesWorkspaceInventoryLimit(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	for i := 0; i < 2005; i++ {
		writeExploreTestFile(t, root, filepath.ToSlash(filepath.Join("aaa", fmt.Sprintf("file%04d.go", i))), "package aaa\n")
	}
	writeExploreTestFile(t, root, "zzz/scoped/service.go", "package scoped\n\nfunc RunService() {}\n")
	writeExploreTestFile(t, root, "zzz/scoped/service_test.go", "package scoped\n\nimport \"testing\"\n\nfunc TestRunService(t *testing.T) {}\n")

	output := runCodebaseExploreTestTool(t, root, `{"paths":["zzz/scoped"],"objective":"scoped service","max_files":10}`)
	if output.Coverage.FileCount != 2 {
		t.Fatalf("scoped file count = %d, want 2; output=%+v", output.Coverage.FileCount, output.Coverage)
	}
	if output.Coverage.ScannedFileCount < 2002 {
		t.Fatalf("scanned file count = %d, want capped inventory plus scoped files", output.Coverage.ScannedFileCount)
	}
	if !exploreReadsContain(output.RecommendedReads, "zzz/scoped/service.go") {
		t.Fatalf("recommended reads missing scoped service beyond inventory cap: %#v", output.RecommendedReads)
	}
	if len(output.Warnings) > 0 && exploreStringSliceContains(output.Warnings, "Path scope matched no inventoried files.") {
		t.Fatalf("unexpected no-match warning for scoped path beyond inventory cap: %#v", output.Warnings)
	}
}

func TestToolExecutorCodebaseExploreUsesWorkspaceRootAndAlias(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	writeExploreTestFile(t, root, "go.mod", "module example.com/app\n\ngo 1.22\n")
	writeExploreTestFile(t, root, "internal/runtime/service.go", "package runtime\n\nfunc RunService() {}\n")

	exec := NewToolExecutor(root)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	raw, err := exec.Execute(ctx, "CodebaseExplore", `{"objective":"runtime service","max_files":3}`)
	if err != nil {
		t.Fatalf("CodebaseExplore execution failed: %v; output=%s", err, raw)
	}
	var output codebaseExploreOutput
	if err := json.Unmarshal([]byte(raw), &output); err != nil {
		t.Fatalf("output is not JSON: %v; output=%s", err, raw)
	}
	canonicalRoot := root
	if evaluated, err := filepath.EvalSymlinks(root); err == nil {
		canonicalRoot = evaluated
	}
	if output.Root == "" || !strings.HasPrefix(output.Root, canonicalRoot) {
		t.Fatalf("root = %q, want under %q", output.Root, canonicalRoot)
	}
	if !exploreReadsContain(output.RecommendedReads, "internal/runtime/service.go") {
		t.Fatalf("recommended reads missing workspace file: %#v", output.RecommendedReads)
	}
}

// TestCodebaseExploreRejectsRootOutsideWorkspace verifies the behavior covered by codebase
// explore rejects root outside workspace.
func TestCodebaseExploreRejectsRootOutsideWorkspace(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	workspace := t.TempDir()
	outside := t.TempDir()
	exec := NewToolExecutor(workspace)
	_, err := exec.Execute(context.Background(), "codebase_explore", `{"root":"`+outside+`"}`)
	if err == nil {
		t.Fatal("expected root outside workspace to be rejected")
	}
}

// runCodebaseExploreTestTool implements the run codebase explore test tool operation.
func runCodebaseExploreTestTool(t *testing.T, root string, input string) codebaseExploreOutput {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	raw, err := handleCodebaseExploreWithRoot(ctx, input, root)
	if err != nil {
		t.Fatalf("codebase_explore failed: %v", err)
	}
	var output codebaseExploreOutput
	if err := json.Unmarshal([]byte(raw), &output); err != nil {
		t.Fatalf("output is not JSON: %v; output=%s", err, raw)
	}
	return output
}

// writeExploreTestFile implements the write explore test file operation.
func writeExploreTestFile(t *testing.T, root string, rel string, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// exploreReadsContain implements the explore reads contain operation.
func exploreReadsContain(reads []codebaseExploreRead, path string) bool {
	for _, read := range reads {
		if read.Path == path {
			return true
		}
	}
	return false
}

// exploreRisksContain implements the explore risks contain operation.
func exploreRisksContain(risks []codebaseExploreRisk, path string, kind string) bool {
	for _, risk := range risks {
		if risk.Path == path && risk.Kind == kind {
			return true
		}
	}
	return false
}

// exploreStringSliceContains implements the explore string slice contains operation.
func exploreStringSliceContains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}
