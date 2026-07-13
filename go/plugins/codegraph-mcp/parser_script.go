// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"bufio"
	"context"
	"regexp"
	"strings"
)

type scriptParser struct{}

func NewScriptParser() Parser { return scriptParser{} }

func (scriptParser) Language() string { return "javascript/typescript" }

func (scriptParser) CanParse(file FileCandidate) bool {
	return file.Language == "typescript" || file.Language == "javascript"
}

var (
	scriptImportFromRE = regexp.MustCompile(`(?i)^\s*import\s+.+\s+from\s+['"]([^'"]+)['"]`)
	scriptImportBareRE = regexp.MustCompile(`(?i)^\s*import\s+['"]([^'"]+)['"]`)
	scriptRequireRE    = regexp.MustCompile(`(?i)require\(\s*['"]([^'"]+)['"]\s*\)`)
	scriptClassRE      = regexp.MustCompile(`(?i)^\s*(?:export\s+)?class\s+([A-Za-z_$][\w$]*)`)
	scriptFuncRE       = regexp.MustCompile(`(?i)^\s*(?:export\s+)?function\s+([A-Za-z_$][\w$]*)`)
	scriptArrowRE      = regexp.MustCompile(`(?i)^\s*(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*=\s*(?:\([^)]*\)|[A-Za-z_$][\w$]*)\s*=>`)
	scriptMethodRE     = regexp.MustCompile(`^\s*(?:async\s+)?([A-Za-z_$][\w$]*)\s*\(`)
)

func (scriptParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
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
	classDepth := 0
	for i, line := range lines {
		lineNo := i + 1
		for _, re := range []*regexp.Regexp{scriptImportFromRE, scriptImportBareRE, scriptRequireRE} {
			if m := re.FindStringSubmatch(line); len(m) == 2 {
				result.Edges = append(result.Edges, Edge{Kind: "IMPORTS", SourceQualified: fileQ, TargetQualified: m[1], Path: file.RelPath, Line: lineNo, Confidence: 0.8, SourceParser: "script", Evidence: strings.TrimSpace(line)})
				break
			}
		}
		if m := scriptClassRE.FindStringSubmatch(line); len(m) == 2 {
			name := m[1]
			qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), name)
			result.Nodes = append(result.Nodes, Node{Kind: "class", Name: name, QualifiedName: qualified, Path: file.RelPath, Language: file.Language, LineStart: lineNo, LineEnd: lineNo, ParentQualified: fileQ, Confidence: 0.8})
			result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: fileQ, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.8, SourceParser: "script"})
			currentClass = name
			classDepth = strings.Count(line, "{") - strings.Count(line, "}")
			continue
		}
		if currentClass != "" {
			if m := scriptMethodRE.FindStringSubmatch(line); len(m) == 2 && m[1] != "if" && m[1] != "for" && m[1] != "while" {
				name := m[1]
				qualified := qname(repo.Name, currentClass, name)
				result.Nodes = append(result.Nodes, Node{Kind: "method", Name: name, QualifiedName: qualified, Path: file.RelPath, Language: file.Language, LineStart: lineNo, LineEnd: lineNo, ParentQualified: qname(repo.Name, currentClass), Confidence: 0.6})
			}
			classDepth += strings.Count(line, "{") - strings.Count(line, "}")
			if classDepth <= 0 {
				currentClass = ""
			}
		}
		for _, re := range []*regexp.Regexp{scriptFuncRE, scriptArrowRE} {
			if m := re.FindStringSubmatch(line); len(m) == 2 {
				name := m[1]
				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), name)
				result.Nodes = append(result.Nodes, Node{Kind: "function", Name: name, QualifiedName: qualified, Path: file.RelPath, Language: file.Language, LineStart: lineNo, LineEnd: lineNo, ParentQualified: fileQ, Confidence: 0.7})
				result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: fileQ, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.7, SourceParser: "script"})
				break
			}
		}
	}
	return result, nil
}

func splitLines(content string) []string {
	scanner := bufio.NewScanner(strings.NewReader(content))
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines
}
