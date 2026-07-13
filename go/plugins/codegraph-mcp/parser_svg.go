// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"regexp"
	"strings"
)

type svgParser struct{}

func NewSVGParser() Parser { return svgParser{} }

func (svgParser) Language() string { return "svg" }

func (svgParser) CanParse(file FileCandidate) bool {
	return file.Language == "svg"
}

var (
	svgTagRE       = regexp.MustCompile(`(?i)<([a-zA-Z][a-zA-Z0-9]*)[^\s>]*\b(id|data-testid)\s*=\s*"([^"]*)"` )
	svgUseHrefRE   = regexp.MustCompile(`(?i)href\s*=\s*["']?#?([a-zA-Z_$][\w$]*)`)
	svgViewBoxRE   = regexp.MustCompile(`(?i)viewBox\s*=\s*"([^"]*)"`)
)

func (svgParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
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

	for i, line := range lines {
		lineNo := i + 1

		// Extract SVG elements with id or data-testid as components/elements
		if m := svgTagRE.FindStringSubmatch(line); len(m) == 4 {
			tagName := strings.ToLower(m[1])
			value := m[3]

			// Skip common structural tags
			skipTags := map[string]bool{
				"svg": true, "g": true, "defs": true, "symbol": true, "style": true,
				"title": true, "desc": true, "metadata": true, "clipPath": true,
				"mask": true, "linearGradient": true, "radialGradient": true,
			}

			if !skipTags[tagName] {
				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), value)
				result.Nodes = append(result.Nodes, Node{
					Kind:          "component",
					Name:          value,
					QualifiedName: qualified,
					Path:          file.RelPath,
					Language:      file.Language,
					LineStart:     lineNo,
					LineEnd:       lineNo,
					ParentQualified: fileQ,
					Confidence:    0.7,
				})
				result.Edges = append(result.Edges, Edge{
					Kind:            "CONTAINS",
					SourceQualified: fileQ,
					TargetQualified: qualified,
					Path:            file.RelPath,
					Line:            lineNo,
					Confidence:      0.7,
					SourceParser:    "svg",
				})
			}
		}

		// Extract href references (for <use> tags referencing other SVGs)
		if m := svgUseHrefRE.FindStringSubmatch(line); len(m) == 2 {
			targetName := m[1]
			result.Edges = append(result.Edges, Edge{
				Kind:            "REFERENCES",
				SourceQualified: fileQ,
				TargetQualified: targetName,
				Path:            file.RelPath,
				Line:            lineNo,
				Confidence:      0.8,
				SourceParser:    "svg",
			})
		}

		// Extract viewBox for dimension info
		if m := svgViewBoxRE.FindStringSubmatch(line); len(m) == 2 {
			result.Nodes = append(result.Nodes, Node{
				Kind:          "element",
				Name:          "viewBox:" + m[1],
				QualifiedName: qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), "viewBox"),
				Path:          file.RelPath,
				Language:      file.Language,
				LineStart:     lineNo,
				LineEnd:       lineNo,
				ParentQualified: fileQ,
				Confidence:    0.5,
			})
		}
	}

	return result, nil
}
