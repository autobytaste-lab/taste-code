package prompt

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
	for _, want := range []string{"Root directory:", "Languages:", "- go:", "Config files:", "go.mod"} {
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
