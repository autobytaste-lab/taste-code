// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverFilesSkipsSecretsBuildOutputsAndOversizedFiles(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"main.go":                                "package main
func main() {}
",
		"README.md":                              "# Project
",
		"/Users/dev/autobytaste/taste-code/.env": "TOKEN=secret
",
		"dist/app.js":                            "console.log('built')
",
		"node_modules/pkg/index.js":              "module.exports = {}
",
		"src/app.ts":                             "export function app() {}
",
		"src/native.c":                           "#include <stdio.h>
int native(void) { return 0; }
",
		"include/native.hpp":                     "class Native {};
",
		"scripts/deploy.sh":                      "#!/usr/bin/env bash
deploy() { echo ok; }
",
		"scripts/setup.ps1":                      "function Install-App { Write-Host ok }
",
		"scripts/build.cmd":                      ":build
echo ok
",
		"scripts/run.command":                    "echo run
",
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
	if err := os.WriteFile(largePath, []byte(strings.Repeat("x", 128)), 0o644); err != nil {
		t.Fatal(err)
	}
	candidates, diagnostics, err := DiscoverFiles(root, DiscoverOptions{MaxFileBytes: 100})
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
	if !got["src/native.c"] || !got["include/native.hpp"] {
		t.Fatalf("C/C++ files not discovered: %+v", got)
	}
	if !got["scripts/deploy.sh"] || !got["scripts/setup.ps1"] || !got["scripts/build.cmd"] || !got["scripts/run.command"] {
		t.Fatalf("terminal scripts not discovered: %+v", got)
	}
	if got["/Users/dev/autobytaste/taste-code/.env"] || got["dist/app.js"] || got["node_modules/pkg/index.js"] || got["large.py"] {
		t.Fatalf("unsafe files were discovered: %+v", got)
	}
}
