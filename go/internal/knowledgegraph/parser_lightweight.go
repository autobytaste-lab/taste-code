// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	tsClassRE      = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?class\s+([A-Za-z_$][\w$]*)`)
	tsFunctionRE   = regexp.MustCompile(`^\s*(?:export\s+)?(?:async\s+)?function\s+([A-Za-z_$][\w$]*)\s*\(`)
	tsConstFuncRE  = regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*=\s*(?:async\s*)?(?:\([^)]*\)|[A-Za-z_$][\w$]*)\s*=>`)
	tsImportFromRE = regexp.MustCompile(`^\s*import\s+.*?\s+from\s+['"]([^'"]+)['"]`)
	tsSideImportRE = regexp.MustCompile(`^\s*import\s+['"]([^'"]+)['"]`)
	tsRequireRE    = regexp.MustCompile(`require\s*\(\s*['"]([^'"]+)['"]\s*\)`)
	pyClassRE      = regexp.MustCompile(`^\s*class\s+([A-Za-z_][\w]*)\s*(?:\([^)]*\))?:`)
	pyFunctionRE   = regexp.MustCompile(`^\s*(?:async\s+)?def\s+([A-Za-z_][\w]*)\s*\(`)
	pyImportRE     = regexp.MustCompile(`^\s*import\s+([A-Za-z_][\w.]*)(?:\s+as\s+\w+)?`)
	pyFromImportRE = regexp.MustCompile(`^\s*from\s+([A-Za-z_][\w.]*)\s+import\s+`)
	simpleCallRE   = regexp.MustCompile(`\b([A-Za-z_][$\w]*)\s*\(`)
)

// graphBuilder.parseLightweightFile implements the parse lightweight file operation for the
// graphBuilder receiver.
func (b *graphBuilder) parseLightweightFile(path string, language string) error {
	lines, err := readLines(path)
	if err != nil {
		return err
	}
	hash, _ := fileHash(path)
	b.fileHashes[path] = hash
	b.languages[language]++

	fileNode := b.addNode(Node{
		Kind:          "File",
		Name:          displayPath(b.root, path),
		QualifiedName: path,
		FilePath:      path,
		LineStart:     1,
		LineEnd:       len(lines),
		Language:      language,
		FileHash:      hash,
	})
	moduleQN := filepath.Dir(path) + "::module " + strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	moduleNode := b.addNode(Node{
		Kind:          "Package",
		Name:          displayPath(b.root, filepath.Dir(path)),
		QualifiedName: moduleQN,
		FilePath:      path,
		LineStart:     1,
		LineEnd:       len(lines),
		Language:      language,
		FileHash:      hash,
	})
	b.addEdge("CONTAINS", fileNode.QualifiedName, moduleNode.QualifiedName, path, 1, 1, "extracted")

	for idx, line := range lines {
		lineNo := idx + 1
		switch language {
		case "typescript", "javascript":
			b.parseJSLine(path, hash, moduleNode, line, lineNo, language)
		case "python":
			b.parsePythonLine(path, hash, moduleNode, line, lineNo)
		}
	}
	return nil
}

// graphBuilder.parseJSLine implements the parse js line operation for the graphBuilder receiver.
func (b *graphBuilder) parseJSLine(path, hash string, moduleNode Node, line string, lineNo int, language string) {
	if match := tsClassRE.FindStringSubmatch(line); len(match) == 2 {
		b.addSymbolNode(path, hash, moduleNode.QualifiedName, "Class", match[1], lineNo, language, "class "+match[1])
	}
	if match := tsFunctionRE.FindStringSubmatch(line); len(match) == 2 {
		node := b.addSymbolNode(path, hash, moduleNode.QualifiedName, "Function", match[1], lineNo, language, "function "+match[1])
		b.addLightweightCalls(path, node.QualifiedName, line, lineNo)
	}
	if match := tsConstFuncRE.FindStringSubmatch(line); len(match) == 2 {
		node := b.addSymbolNode(path, hash, moduleNode.QualifiedName, "Function", match[1], lineNo, language, "const "+match[1]+" = (...) =>")
		b.addLightweightCalls(path, node.QualifiedName, line, lineNo)
	}
	for _, re := range []*regexp.Regexp{tsImportFromRE, tsSideImportRE, tsRequireRE} {
		if match := re.FindStringSubmatch(line); len(match) == 2 {
			b.addEdge("IMPORTS_FROM", path, match[1], path, lineNo, 1, "extracted")
		}
	}
}

// graphBuilder.parsePythonLine implements the parse python line operation for the graphBuilder
// receiver.
func (b *graphBuilder) parsePythonLine(path, hash string, moduleNode Node, line string, lineNo int) {
	if match := pyClassRE.FindStringSubmatch(line); len(match) == 2 {
		b.addSymbolNode(path, hash, moduleNode.QualifiedName, "Class", match[1], lineNo, "python", "class "+match[1])
	}
	if match := pyFunctionRE.FindStringSubmatch(line); len(match) == 2 {
		kind := "Function"
		if strings.HasPrefix(match[1], "test_") || strings.HasPrefix(filepath.Base(path), "test_") {
			kind = "Test"
		}
		node := b.addSymbolNode(path, hash, moduleNode.QualifiedName, kind, match[1], lineNo, "python", "def "+match[1])
		b.addLightweightCalls(path, node.QualifiedName, line, lineNo)
	}
	for _, re := range []*regexp.Regexp{pyImportRE, pyFromImportRE} {
		if match := re.FindStringSubmatch(line); len(match) == 2 {
			b.addEdge("IMPORTS_FROM", path, match[1], path, lineNo, 1, "extracted")
		}
	}
}

// graphBuilder.addSymbolNode implements the add symbol node operation for the graphBuilder receiver.
func (b *graphBuilder) addSymbolNode(path, hash, parent, kind, name string, lineNo int, language, signature string) Node {
	node := b.addNode(Node{
		Kind:          kind,
		Name:          name,
		QualifiedName: path + "::" + name,
		FilePath:      path,
		LineStart:     lineNo,
		LineEnd:       lineNo,
		Language:      language,
		ParentName:    parent,
		Signature:     signature,
		IsTest:        kind == "Test",
		FileHash:      hash,
	})
	b.addEdge("CONTAINS", parent, node.QualifiedName, path, lineNo, 1, "extracted")
	return node
}

// graphBuilder.addLightweightCalls implements the add lightweight calls operation for the
// graphBuilder receiver.
func (b *graphBuilder) addLightweightCalls(path, source, line string, lineNo int) {
	for _, match := range simpleCallRE.FindAllStringSubmatch(line, -1) {
		if len(match) != 2 || isCommonKeywordCall(match[1]) {
			continue
		}
		b.addEdge("CALLS", source, match[1], path, lineNo, 0.25, "ambiguous")
	}
}

// readLines implements the read lines operation.
func readLines(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024), 1024*1024)
	lines := []string{}
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines, scanner.Err()
}

// isCommonKeywordCall implements the is common keyword call operation.
func isCommonKeywordCall(name string) bool {
	switch name {
	case "if", "for", "while", "switch", "catch", "function", "return", "class", "def", "print":
		return true
	default:
		return false
	}
}

// lightweightSignature implements the lightweight signature operation.
func lightweightSignature(kind, name string) string {
	return fmt.Sprintf("%s %s", strings.ToLower(kind), name)
}
