// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"regexp"
	"strings"
)

type pythonParser struct{}

func NewPythonParser() Parser { return pythonParser{} }

func (pythonParser) Language() string { return "python" }

func (pythonParser) CanParse(file FileCandidate) bool { return file.Language == "python" }

var (
	pyImportRE = regexp.MustCompile(`^\s*(?:import\s+([A-Za-z_][\w.]*)|from\s+([A-Za-z_][\w.]*)\s+import\s+.+)`)
	pyClassRE  = regexp.MustCompile(`^\s*class\s+([A-Za-z_][\w]*)`)
	pyDefRE    = regexp.MustCompile(`^(\s*)def\s+([A-Za-z_][\w]*)\s*\(`)
)

func (pythonParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
	select {
	case <-ctx.Done():
		return ParsedFile{}, ctx.Err()
	default:
	}
	body, hash, err := readFileForParse(file)
	if err != nil {
		return ParsedFile{}, err
	}
	result := ParsedFile{Path: file.RelPath, Language: file.Language, Hash: hash}
	fileQ := pathQualified("file", file.RelPath)
	lines := splitLines(string(body))
	currentClass := ""
	for i, line := range lines {
		lineNo := i + 1
		if m := pyImportRE.FindStringSubmatch(line); len(m) == 3 {
			target := m[1]
			if target == "" {
				target = m[2]
			}
			result.Edges = append(result.Edges, Edge{Kind: "IMPORTS", SourceQualified: fileQ, TargetQualified: target, Path: file.RelPath, Line: lineNo, Confidence: 0.9, SourceParser: "python", Evidence: strings.TrimSpace(line)})
		}
		if m := pyClassRE.FindStringSubmatch(line); len(m) == 2 {
			currentClass = m[1]
			qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".py"), currentClass)
			result.Nodes = append(result.Nodes, Node{Kind: "class", Name: currentClass, QualifiedName: qualified, Path: file.RelPath, Language: "python", LineStart: lineNo, LineEnd: lineNo, ParentQualified: fileQ, Confidence: 0.8})
			result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: fileQ, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.8, SourceParser: "python"})
			continue
		}
		if m := pyDefRE.FindStringSubmatch(line); len(m) == 3 {
			indent := len(m[1])
			name := m[2]
			kind := "function"
			parent := fileQ
			qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".py"), name)
			if currentClass != "" && indent > 0 {
				kind = "method"
				parent = qname(repo.Name, strings.TrimSuffix(file.RelPath, ".py"), currentClass)
				qualified = qname(parent, name)
			}
			result.Nodes = append(result.Nodes, Node{Kind: kind, Name: name, QualifiedName: qualified, Path: file.RelPath, Language: "python", LineStart: lineNo, LineEnd: lineNo, ParentQualified: parent, Confidence: 0.8})
			result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: parent, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.8, SourceParser: "python"})
		}
	}
	return result, nil
}
