// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"regexp"
	"strings"
)

type cFamilyParser struct{}

func NewCFamilyParser() Parser { return cFamilyParser{} }

func (cFamilyParser) Language() string { return "c/c++" }

func (cFamilyParser) CanParse(file FileCandidate) bool {
	return file.Language == "c" || file.Language == "cpp"
}

var (
	cIncludeRE      = regexp.MustCompile(`^\s*#\s*include\s*[<"]([^>"]+)[>"]`)
	cNamespaceRE    = regexp.MustCompile(`^\s*namespace\s+([A-Za-z_][A-Za-z0-9_:]*)\s*\{?`)
	cClassRE        = regexp.MustCompile(`^\s*(?:template\s*<[^>]+>\s*)?(?:(?:class|struct)\s+(?:__attribute__\s*\(\([^)]*\)\)\s*)?)([A-Za-z_][A-Za-z0-9_]*)\b`)
	cFunctionRE     = regexp.MustCompile(`^\s*(?:template\s*<[^>]+>\s*)?(?:(?:static|inline|extern|constexpr|virtual|friend|explicit|typename|const|volatile|unsigned|signed|long|short|auto|register|__attribute__\s*\(\([^)]*\)\)|[A-Za-z_][A-Za-z0-9_:<>~*&\[\],\s]+)\s+)+([~A-Za-z_][A-Za-z0-9_:~]*)\s*\([^;{}]*\)\s*(?:const\s*)?(?:noexcept\s*)?(?:override\s*)?(?:final\s*)?(?:->\s*[A-Za-z_][A-Za-z0-9_:<>*&\s]*)?\s*(?:\{|$)`)
	cMethodInlineRE = regexp.MustCompile(`^\s*(?:static\s+|virtual\s+|inline\s+|constexpr\s+|explicit\s+)*(?:[A-Za-z_][A-Za-z0-9_:<>~*&\[\],\s]+\s+)?([~A-Za-z_][A-Za-z0-9_:~]*)\s*\([^;{}]*\)\s*(?:const\s*)?(?:noexcept\s*)?(?:override\s*)?(?:final\s*)?(?:\{|$)`)
)

var cControlNames = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true,
	"return": true, "sizeof": true, "alignof": true, "decltype": true,
}

func (cFamilyParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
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
	result.Nodes = append(result.Nodes, Node{Kind: "file", Name: baseName(file.RelPath), QualifiedName: fileQ, Path: file.RelPath, Language: file.Language, LineStart: 1, LineEnd: len(splitLines(string(body))), Confidence: 1})

	lines := splitLines(string(body))
	namespaceStack := []scopeFrame{}
	classStack := []scopeFrame{}
	braceDepth := 0
	localNames := map[string]string{}
	pendingNamespace := ""
	pendingClass := ""

	for i, raw := range lines {
		lineNo := i + 1
		line := stripCComments(raw)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			braceDepth += braceDelta(line)
			continue
		}

		for len(namespaceStack) > 0 && braceDepth < namespaceStack[len(namespaceStack)-1].endDepth {
			namespaceStack = namespaceStack[:len(namespaceStack)-1]
		}
		for len(classStack) > 0 && braceDepth < classStack[len(classStack)-1].endDepth {
			classStack = classStack[:len(classStack)-1]
		}

		if m := cIncludeRE.FindStringSubmatch(line); len(m) == 2 {
			result.Edges = append(result.Edges, Edge{Kind: "IMPORTS", SourceQualified: fileQ, TargetQualified: m[1], Path: file.RelPath, Line: lineNo, Confidence: 0.9, SourceParser: "c-family", Evidence: strings.TrimSpace(raw)})
		}

		if m := cNamespaceRE.FindStringSubmatch(line); len(m) == 2 && !strings.Contains(trimmed, "=") {
			name := strings.TrimSpace(m[1])
			qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+fileLanguageExtension(file)), strings.ReplaceAll(name, "::", "."))
			result.Nodes = append(result.Nodes, Node{Kind: "namespace", Name: name, QualifiedName: qualified, Path: file.RelPath, Language: file.Language, LineStart: lineNo, LineEnd: lineNo, ParentQualified: fileQ, Confidence: 0.8})
			result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: fileQ, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.8, SourceParser: "c-family"})
			localNames[name] = qualified
			pendingNamespace = qualified
		}

		if m := cClassRE.FindStringSubmatch(line); len(m) == 2 {
			name := strings.TrimSpace(m[1])
			parent := currentCParent(repo, file, fileQ, namespaceStack, classStack)
			qualified := qname(parent, name)
			result.Nodes = append(result.Nodes, Node{Kind: cClassKind(trimmed), Name: name, QualifiedName: qualified, Path: file.RelPath, Language: file.Language, LineStart: lineNo, LineEnd: lineNo, ParentQualified: parent, Confidence: 0.8})
			result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: parent, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.8, SourceParser: "c-family"})
			localNames[name] = qualified
			pendingClass = qualified
		} else if len(classStack) > 0 {
			if m := cMethodInlineRE.FindStringSubmatch(line); len(m) == 2 {
				name := cShortName(m[1])
				if !cControlNames[name] && !looksLikeDeclarationOnly(trimmed) {
					parent := classStack[len(classStack)-1].qualified
					qualified := qname(parent, name)
					result.Nodes = append(result.Nodes, Node{Kind: "method", Name: name, QualifiedName: qualified, Path: file.RelPath, Language: file.Language, LineStart: lineNo, LineEnd: lineNo, Signature: strings.TrimSpace(raw), ParentQualified: parent, IsTest: file.IsTest, Confidence: 0.6})
					result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: parent, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.6, SourceParser: "c-family"})
					localNames[name] = qualified
				}
			}
		} else if m := cFunctionRE.FindStringSubmatch(line); len(m) == 2 {
			name := cShortName(m[1])
			if !cControlNames[name] && !looksLikeDeclarationOnly(trimmed) {
				parent := currentCParent(repo, file, fileQ, namespaceStack, classStack)
				kind := "function"
				if strings.Contains(m[1], "::") {
					kind = "method"
				}
				qualified := qname(parent, strings.ReplaceAll(strings.TrimSpace(m[1]), "::", "."))
				result.Nodes = append(result.Nodes, Node{Kind: kind, Name: name, QualifiedName: qualified, Path: file.RelPath, Language: file.Language, LineStart: lineNo, LineEnd: lineNo, Signature: strings.TrimSpace(raw), ParentQualified: parent, IsTest: file.IsTest, Confidence: 0.7})
				result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: parent, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.7, SourceParser: "c-family"})
				localNames[name] = qualified
			}
		}

		for local, qualified := range localNames {
			if strings.Contains(trimmed, local+"(") && !strings.HasPrefix(trimmed, "#") {
				source := currentCParent(repo, file, fileQ, namespaceStack, classStack)
				if source != qualified {
					result.Edges = append(result.Edges, Edge{Kind: "CALLS", SourceQualified: source, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.4, SourceParser: "c-family", Evidence: local})
				}
			}
		}

		open := strings.Count(line, "{")
		braceDepth += braceDelta(line)
		if pendingNamespace != "" && open > 0 {
			namespaceStack = append(namespaceStack, scopeFrame{qualified: pendingNamespace, endDepth: braceDepth})
			pendingNamespace = ""
		}
		if pendingClass != "" && open > 0 {
			classStack = append(classStack, scopeFrame{qualified: pendingClass, endDepth: braceDepth})
			pendingClass = ""
		}
	}
	return result, nil
}

type scopeFrame struct {
	qualified string
	endDepth  int
}

func currentCParent(repo RepoRecord, file FileCandidate, fileQ string, namespaces, classes []scopeFrame) string {
	if len(classes) > 0 {
		return classes[len(classes)-1].qualified
	}
	if len(namespaces) > 0 {
		return namespaces[len(namespaces)-1].qualified
	}
	return qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+fileLanguageExtension(file)))
}

func cClassKind(line string) string {
	if strings.Contains(line, "struct ") {
		return "struct"
	}
	return "class"
}

func cShortName(name string) string {
	name = strings.TrimSpace(name)
	if parts := strings.Split(name, "::"); len(parts) > 0 {
		name = parts[len(parts)-1]
	}
	return strings.TrimPrefix(name, "~")
}

func looksLikeDeclarationOnly(line string) bool {
	return strings.HasSuffix(line, ";") && !strings.Contains(line, "{")
}

func stripCComments(line string) string {
	if idx := strings.Index(line, "//"); idx >= 0 {
		line = line[:idx]
	}
	for {
		start := strings.Index(line, "/*")
		end := strings.Index(line, "*/")
		if start < 0 || end < start {
			break
		}
		line = line[:start] + line[end+2:]
	}
	return line
}

func braceDelta(line string) int {
	return strings.Count(line, "{") - strings.Count(line, "}")
}

func baseName(path string) string {
	parts := strings.Split(filepathSlash(path), "/")
	return parts[len(parts)-1]
}

func filepathSlash(path string) string { return strings.ReplaceAll(path, "\\", "/") }

func fileLanguageExtension(file FileCandidate) string {
	lower := strings.ToLower(file.RelPath)
	for _, ext := range []string{".cpp", ".cxx", ".cc", ".hpp", ".hxx", ".hh", ".c", ".h"} {
		if strings.HasSuffix(lower, ext) {
			return strings.TrimPrefix(ext, ".")
		}
	}
	return file.Language
}
