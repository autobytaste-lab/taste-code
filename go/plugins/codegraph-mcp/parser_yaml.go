// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

type yamlParser struct{}

func NewYAMLParser() Parser { return yamlParser{} }

func (yamlParser) Language() string { return "yaml" }

func (yamlParser) CanParse(file FileCandidate) bool {
	return file.Language == "yaml" || file.Language == "yml"
}

var (
	yamlKeyValueRE = regexp.MustCompile(`^(\s*)([\w][\w.-]*)\s*:\s*(.+)$`)
	yamlListRE     = regexp.MustCompile(`^(\s*)-\s+(.+)$`)
)

func (yamlParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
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

	type stackEntry struct {
		qName     string
		indent    int
		lineStart int
		name      string
	}

	var stack []stackEntry

	for i, line := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		indent := len(line) - len(strings.TrimLeft(line, " \t"))

		// Check for list item
		if m := yamlListRE.FindStringSubmatch(line); len(m) == 3 {
			listValue := strings.TrimSpace(m[2])

			for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
				stack = stack[:len(stack)-1]
			}

			parentQName := fileQ
			if len(stack) > 0 {
				parentQName = stack[len(stack)-1].qName
			}

			nodeQName := qname(parentQName, fmt.Sprintf("item_%d", lineNo))
			result.Nodes = append(result.Nodes, Node{
				Kind:            "list_item",
				Name:            listValue,
				QualifiedName:   nodeQName,
				Path:            file.RelPath,
				Language:        file.Language,
				LineStart:       lineNo,
				LineEnd:         lineNo,
				ParentQualified: parentQName,
				Confidence:      0.6,
			})

			if kv := yamlKeyValueRE.FindStringSubmatch("  " + m[2]); len(kv) == 4 {
				key := kv[2]
				val := strings.TrimSpace(kv[3])
				itemQName := qname(parentQName, key)
				result.Nodes = append(result.Nodes, Node{
					Kind:            "property",
					Name:            key,
					QualifiedName:   itemQName,
					Path:            file.RelPath,
					Language:        file.Language,
					LineStart:       lineNo,
					LineEnd:         lineNo,
					ParentQualified: parentQName,
					Confidence:      0.6,
				})

				if isComplexValue(val) {
					stack = append(stack, stackEntry{qName: itemQName, indent: indent + 2, lineStart: lineNo, name: key})
				}
			} else if isComplexValue(listValue) {
				stack = append(stack, stackEntry{qName: nodeQName, indent: indent + 2, lineStart: lineNo, name: listValue})
			}
			continue
		}

		// Check for key-value pair
		if m := yamlKeyValueRE.FindStringSubmatch(line); len(m) == 4 {
			key := m[2]
			val := strings.TrimSpace(m[3])

			for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
				stack = stack[:len(stack)-1]
			}

			parentQName := fileQ
			if len(stack) > 0 {
				parentQName = stack[len(stack)-1].qName
			}

			currentQName := qname(parentQName, key)
			result.Nodes = append(result.Nodes, Node{
				Kind:            "property",
				Name:            key,
				QualifiedName:   currentQName,
				Path:            file.RelPath,
				Language:        file.Language,
				LineStart:       lineNo,
				LineEnd:         lineNo,
				ParentQualified: parentQName,
				Confidence:      0.7,
			})

			if isComplexValue(val) {
				stack = append(stack, stackEntry{qName: currentQName, indent: indent + 2, lineStart: lineNo, name: key})
			}
		}
	}

	return result, nil
}

func isComplexValue(val string) bool {
	lower := strings.ToLower(val)
	return strings.HasPrefix(lower, "{") || strings.HasPrefix(lower, "[") || val == "" || strings.HasSuffix(val, ":")
}
