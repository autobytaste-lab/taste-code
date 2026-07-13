// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"regexp"
	"strings"
)

type cssParser struct{}

func NewCSSParser() Parser { return cssParser{} }

func (cssParser) Language() string { return "css" }

func (cssParser) CanParse(file FileCandidate) bool {
	return file.Language == "css" || file.Language == "scss" || file.Language == "sass" || file.Language == "less" || file.Language == "styl"
}

var (
	cssImportRE     = regexp.MustCompile(`(?i)^\\s*@import\\s+['"]([^'"]+)['"]`)
	cssMediaQueryRE = regexp.MustCompile(`(?i)^\\s*@media\\s*([^{]+)`)
	cssKeyframesRE  = regexp.MustCompile(`(?i)^\\s*@keyframes\\s+([A-Za-z_$][\\w$]*)`)
	cssSelectorRE   = regexp.MustCompile(`^([^{}@/][^{]*?)\\s*{`)
	cssCustomPropRE = regexp.MustCompile(`(?i)^\\s*(--[A-Za-z_$][\\w$-]*)\\s*:`)
)

func (cssParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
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
	selectorDepth := 0
	inBlock := false

	for i, line := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}

		// Extract @import statements
		if m := cssImportRE.FindStringSubmatch(line); len(m) == 2 {
			result.Edges = append(result.Edges, Edge{
				Kind:            "IMPORTS",
				SourceQualified: fileQ,
				TargetQualified: m[1],
				Path:            file.RelPath,
				Line:            lineNo,
				Confidence:      0.95,
				SourceParser:    "css",
				Evidence:        trimmed,
			})
			continue
		}

		// Extract @media queries as structural elements
		if m := cssMediaQueryRE.FindStringSubmatch(line); len(m) == 2 {
			queryName := strings.TrimSpace(m[1])
			qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), "media", queryName)
			result.Nodes = append(result.Nodes, Node{
				Kind:          "media-query",
				Name:          queryName,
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
				SourceParser:    "css",
			})
			continue
		}

		// Extract @keyframes animations
		if m := cssKeyframesRE.FindStringSubmatch(line); len(m) == 2 {
			name := m[1]
			qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), "animation", name)
			result.Nodes = append(result.Nodes, Node{
				Kind:          "keyframes",
				Name:          name,
				QualifiedName: qualified,
				Path:          file.RelPath,
				Language:      file.Language,
				LineStart:     lineNo,
				LineEnd:       lineNo,
				ParentQualified: fileQ,
				Confidence:    0.8,
			})
			result.Edges = append(result.Edges, Edge{
				Kind:            "CONTAINS",
				SourceQualified: fileQ,
				TargetQualified: qualified,
				Path:            file.RelPath,
				Line:            lineNo,
				Confidence:      0.8,
				SourceParser:    "css",
			})
			continue
		}

		// Extract selectors (classes, IDs, elements) when not inside a block
		if !inBlock {
			if m := cssSelectorRE.FindStringSubmatch(line); len(m) == 2 {
				selector := strings.TrimSpace(m[1])
				// Skip pseudo-classes and pseudo-elements for cleaner extraction
				selector = strings.Split(selector, ":")[0]
				selector = strings.TrimSpace(selector)

				if selector != "" && !strings.HasPrefix(selector, "/") {
					// Extract class names from selectors like .classname or .classname.classname2
					classMatches := regexp.MustCompile(`\\.([A-Za-z_$][\\w$-]*)`).FindAllStringSubmatch(selector, -1)
					for _, cm := range classMatches {
						if len(cm) == 2 && cm[1] != "" {
							qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), "class", cm[1])
							result.Nodes = append(result.Nodes, Node{
								Kind:          "class",
								Name:          cm[1],
								QualifiedName: qualified,
								Path:          file.RelPath,
								Language:      file.Language,
								LineStart:     lineNo,
								LineEnd:       lineNo,
								ParentQualified: fileQ,
								Confidence:    0.85,
							})
							result.Edges = append(result.Edges, Edge{
								Kind:            "CONTAINS",
								SourceQualified: fileQ,
								TargetQualified: qualified,
								Path:            file.RelPath,
								Line:            lineNo,
								Confidence:      0.85,
								SourceParser:    "css",
							})
						}
					}

					// Extract ID selectors like #idname
					idMatches := regexp.MustCompile(`#([A-Za-z_$][\\w$-]*)`).FindAllStringSubmatch(selector, -1)
					for _, im := range idMatches {
						if len(im) == 2 && im[1] != "" {
							qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), "id", im[1])
							result.Nodes = append(result.Nodes, Node{
								Kind:          "element",
								Name:          im[1],
								QualifiedName: qualified,
								Path:          file.RelPath,
								Language:      file.Language,
								LineStart:     lineNo,
								LineEnd:       lineNo,
								ParentQualified: fileQ,
								Confidence:    0.85,
							})
							result.Edges = append(result.Edges, Edge{
								Kind:            "CONTAINS",
								SourceQualified: fileQ,
								TargetQualified: qualified,
								Path:            file.RelPath,
								Line:            lineNo,
								Confidence:      0.85,
								SourceParser:    "css",
							})
						}
					}

					inBlock = true
					selectorDepth++
				}
			}
			continue
		}

		// Track block depth for nested selectors (SCSS/Sass)
		if inBlock {
			openBraces := strings.Count(line, "{")
			closeBraces := strings.Count(line, "}")
			selectorDepth += openBraces - closeBraces

			// Extract custom CSS properties (--variable-name: value)
			if m := cssCustomPropRE.FindStringSubmatch(trimmed); len(m) == 2 {
				propName := m[1]
				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), "custom-property", propName)
				result.Nodes = append(result.Nodes, Node{
					Kind:          "property",
					Name:          propName,
					QualifiedName: qualified,
					Path:          file.RelPath,
					Language:      file.Language,
					LineStart:     lineNo,
					LineEnd:       lineNo,
					ParentQualified: qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), "styles"),
					Confidence:    0.75,
				})
			}

			if closeBraces > 0 && selectorDepth <= 0 {
				inBlock = false
				selectorDepth = 0
			}
		}
	}

	return result, nil
}
