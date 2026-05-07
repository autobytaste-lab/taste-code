package prompt

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/knowledgegraph"
)

func TestExplorerContextProviderBuildsWorkspaceInfo(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runGitMaybe(t, root, "init", "--quiet")
	runGitMaybe(t, root, "add", "go.mod", "main.go")
	runGitMaybe(t, root, "commit", "-m", "initial", "--quiet")

	provider := NewExplorerContextProvider(root)
	info, err := provider.GetWorkspaceInfo()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Root directory:", root, "Absolute workspace root:", "Path guidance:", "Every tool-call argument", "read_file.path", filepath.Join(root, "clients/flutter/tastecode_ui/lib/main.dart"), "Languages:", "- go:", "Config files:", "go.mod"} {
		if !strings.Contains(info, want) {
			t.Fatalf("workspace info missing %q:\n%s", want, info)
		}
	}
	tree, err := provider.GetFileTree("")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tree, "main.go") || strings.Contains(tree, ".git/") {
		t.Fatalf("unexpected file tree:\n%s", tree)
	}
}

func TestExplorerContextProviderIncludesKnowledgeGraphTaskContext(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(`package main

type Service struct{}

func (s *Service) Run() {}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := knowledgegraph.Build(root); err != nil {
		t.Fatalf("build graph: %v", err)
	}

	provider := NewExplorerContextProvider(root)
	info, err := provider.GetWorkspaceInfo()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(info, "Knowledge graph:") || !strings.Contains(info, "- Nodes:") {
		t.Fatalf("workspace info should include graph status:\n%s", info)
	}

	taskContext, err := provider.GetTaskContext("Service.Run")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Knowledge graph task context", "Graph status: fresh.", "Matched symbols:", "Graph suggested reads:", "main.go"} {
		if !strings.Contains(taskContext, want) {
			t.Fatalf("task context missing %q:\n%s", want, taskContext)
		}
	}
}

func runGitMaybe(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Skipf("git unavailable or command failed: git %v: %v\n%s", args, err, output)
	}
}
