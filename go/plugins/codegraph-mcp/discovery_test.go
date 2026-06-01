package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverFilesSkipsSecretsBuildOutputsAndOversizedFiles(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"main.go":                                "package main\nfunc main() {}\n",
		"README.md":                              "# Project\n",
		"/Users/dev/autobytaste/taste-code/.env": "TOKEN=secret\n",
		"dist/app.js":                            "console.log('built')\n",
		"node_modules/pkg/index.js":              "module.exports = {}\n",
		"src/app.ts":                             "export function app() {}\n",
	}
	for rel, content := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	largePath := filepath.Join(root, "large.py")
	if err := os.WriteFile(largePath, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	candidates, diagnostics, err := DiscoverFiles(root, DiscoverOptions{MaxFileBytes: 5})
	if err != nil {
		t.Fatalf("DiscoverFiles: %v", err)
	}
	if len(diagnostics) == 0 {
		t.Fatalf("expected diagnostics for skipped oversized file")
	}
	got := map[string]bool{}
	for _, candidate := range candidates {
		got[candidate.RelPath] = true
	}
	if !got["README.md"] {
		t.Fatalf("README.md not discovered: %+v", got)
	}
	if got["/Users/dev/autobytaste/taste-code/.env"] || got["dist/app.js"] || got["node_modules/pkg/index.js"] || got["large.py"] {
		t.Fatalf("unsafe files were discovered: %+v", got)
	}
}
