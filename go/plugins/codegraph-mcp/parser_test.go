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
