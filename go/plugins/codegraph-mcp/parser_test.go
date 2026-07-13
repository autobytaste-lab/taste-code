// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestGoParserEmitsPackageFunctionAndImport(t *testing.T) {
	candidate := writeCandidate(t, "main.go", "go", "package main\n\nimport \"fmt\"\n\nfunc Serve() { fmt.Println(\"ok\") }\n")
	parsed, err := NewGoParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "function", "Serve")
	assertEdge(t, parsed.Edges, "IMPORTS")
}

func TestScriptParserEmitsImportsClassesAndFunctions(t *testing.T) {
	candidate := writeCandidate(t, "src/app.ts", "typescript", "import {x} from './x';\nexport class App {}\nexport function start() { return x; }\n")
	parsed, err := NewScriptParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "class", "App")
	assertNode(t, parsed.Nodes, "function", "start")
	assertEdge(t, parsed.Edges, "IMPORTS")
}

func TestPythonParserEmitsImportsClassesAndFunctions(t *testing.T) {
	candidate := writeCandidate(t, "pkg/app.py", "python", "import os\nclass App:\n    def run(self):\n        return os.getcwd()\n")
	parsed, err := NewPythonParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "class", "App")
	assertNode(t, parsed.Nodes, "method", "run")
	assertEdge(t, parsed.Edges, "IMPORTS")
}

func TestCFamilyParserEmitsIncludesStructsClassesAndFunctions(t *testing.T) {
	candidate := writeCandidate(t, "src/native.cpp", "cpp", `#include <vector>
#include "native.hpp"
namespace app {
struct Point {
    int x;
    void move(int dx) { x += dx; }
};
class Engine {
public:
    void start() { helper(); }
};
int helper() { return 1; }
int main() { return helper(); }
}
`)
	parsed, err := NewCFamilyParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "namespace", "app")
	assertNode(t, parsed.Nodes, "struct", "Point")
	assertNode(t, parsed.Nodes, "class", "Engine")
	assertNode(t, parsed.Nodes, "method", "move")
	assertNode(t, parsed.Nodes, "function", "helper")
	assertNode(t, parsed.Nodes, "function", "main")
	assertEdge(t, parsed.Edges, "IMPORTS")
	assertEdge(t, parsed.Edges, "CALLS")
}

func TestTerminalScriptParserEmitsShellFunctionsVariablesImportsAndCalls(t *testing.T) {
	candidate := writeCandidate(t, "scripts/deploy.sh", "shell", `#!/usr/bin/env bash
source ./lib.sh
APP_NAME=demo
deploy() {
    echo "$APP_NAME"
}
deploy
`)
	parsed, err := NewTerminalScriptParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "function", "deploy")
	assertNode(t, parsed.Nodes, "variable", "APP_NAME")
	assertEdge(t, parsed.Edges, "IMPORTS")
	assertEdge(t, parsed.Edges, "CALLS")
}

func TestTerminalScriptParserEmitsPowerShellFunctionsVariablesAndImports(t *testing.T) {
	candidate := writeCandidate(t, "scripts/setup.ps1", "powershell", `Import-Module ./tools.psm1
$PackageName = "demo"
function Install-App {
    Write-Host $PackageName
}
Install-App
`)
	parsed, err := NewTerminalScriptParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "function", "Install-App")
	assertNode(t, parsed.Nodes, "variable", "PackageName")
	assertEdge(t, parsed.Edges, "IMPORTS")
	assertEdge(t, parsed.Edges, "CALLS")
}

func TestTerminalScriptParserEmitsCmdLabelsVariablesAndCalls(t *testing.T) {
	candidate := writeCandidate(t, "scripts/build.cmd", "cmd", `@echo off
set TARGET=app
call setup.cmd
:build
echo %TARGET%
goto build
`)
	parsed, err := NewTerminalScriptParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "label", "build")
	assertNode(t, parsed.Nodes, "variable", "TARGET")
	assertEdge(t, parsed.Edges, "IMPORTS")
	assertEdge(t, parsed.Edges, "CALLS")
}

func TestMarkdownParserEmitsDocumentSectionsAndMentions(t *testing.T) {
	candidate := writeCandidate(t, "README.md", "markdown", "# Project\n\nSee `pkg/app.py` and Serve for details.\n\n## Usage\nRun it.\n")
	parsed, err := NewMarkdownParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(parsed.Documents) < 2 {
		t.Fatalf("documents = %+v, want document plus section", parsed.Documents)
	}
	assertEdge(t, parsed.Edges, "HAS_SECTION")
	assertEdge(t, parsed.Edges, "MENTIONS_PATH")
}

func TestDartParserEmitsImportsClassesMethodsAndFields(t *testing.T) {
	candidate := writeCandidate(t, "lib/app.dart", "dart", `import 'package:flutter/material.dart';
import 'package:my_app/utils.dart' show helper;

class MyApp extends StatelessWidget {
  final String name;
  
  void start() {
    print(name);
  }
}

enum Status { active, inactive }

mixin Loggable {
  void log(String msg) {}
}

extension StringHelper on String {
  int get length2 => this.length;
}

void main() {
  var app = MyApp();
  app.start();
}
`)
	parsed, err := NewDartParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	// Verify nodes are emitted for each Dart construct
	assertNode(t, parsed.Nodes, "class", "MyApp")
	assertNode(t, parsed.Nodes, "method", "start")
	assertNode(t, parsed.Nodes, "field", "name")
	assertNode(t, parsed.Nodes, "enum", "Status")
	assertNode(t, parsed.Nodes, "mixin", "Loggable")
	assertNode(t, parsed.Nodes, "extension", "StringHelper")
	assertNode(t, parsed.Nodes, "function", "main")

	// Verify edges are emitted for imports and relationships
	assertEdge(t, parsed.Edges, "IMPORTS")
	assertEdge(t, parsed.Edges, "CONTAINS")
}

func writeCandidate(t *testing.T, rel, language, content string) FileCandidate {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return FileCandidate{Root: root, RelPath: rel, AbsPath: path, Language: language, Size: int64(len(content))}
}

func assertNode(t *testing.T, nodes []Node, kind, name string) {
	t.Helper()
	for _, node := range nodes {
		if node.Kind == kind && node.Name == name {
			return
		}
	}
	t.Fatalf("missing node kind=%s name=%s in %+v", kind, name, nodes)
}

func assertEdge(t *testing.T, edges []Edge, kind string) {
	t.Helper()
	for _, edge := range edges {
		if edge.Kind == kind {
			return
		}
	}
	t.Fatalf("missing edge kind=%s in %+v", kind, edges)
}
