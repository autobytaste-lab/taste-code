// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"regexp"
	"strings"
)

type htmlParser struct{}

func NewHTMLParser() Parser { return htmlParser{} }

func (htmlParser) Language() string { return "html" }

func (htmlParser) CanParse(file FileCandidate) bool {
	return file.Language == "html" || file.Language == "vue" || file.Language == "svelte"
}

var (
	htmlTagRE       = regexp.MustCompile(`(?i)<([a-zA-Z][a-zA-Z0-9]*)[^>]*\/?>`)
	htmlIdAttrRE    = regexp.MustCompile(`(?i)\b(id|data-testid|name)\s*=\s*"([^"]*)"`)
	htmlClassAttrRE = regexp.MustCompile(`(?i)\bclass\s*=\s*"([^"]*)"`)
	htmlScriptSrcRE = regexp.MustCompile(`(?i)<script[^>]*\bsrc\s*=\s*"([^"]+)"`)
	htmlLinkHrefRE  = regexp.MustCompile(`(?i)<link[^>]*\bhref\s*=\s*"([^"]+)"`)
)

func (htmlParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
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
	result.Nodes = append(result.Nodes, Node{Kind: "file", Name: baseName(file.RelPath), QualifiedName: fileQ, Path: file.RelPath, Language: file.Language, LineStart: 1, LineEnd: len(lines), Confidence: 1})
	currentClass := ""
	classDepth := 0

	for i, line := range lines {
		lineNo := i + 1

		// Extract script src references
		if m := htmlScriptSrcRE.FindStringSubmatch(line); len(m) == 2 {
			result.Edges = append(result.Edges, Edge{
				Kind:            "IMPORTS",
				SourceQualified: fileQ,
				TargetQualified: m[1],
				Path:            file.RelPath,
				Line:            lineNo,
				Confidence:      0.9,
				SourceParser:    "html",
				Evidence:        strings.TrimSpace(line),
			})
		}

		// Extract link href references (CSS, favicons, etc.)
		if m := htmlLinkHrefRE.FindStringSubmatch(line); len(m) == 2 {
			result.Edges = append(result.Edges, Edge{
				Kind:            "IMPORTS",
				SourceQualified: fileQ,
				TargetQualified: m[1],
				Path:            file.RelPath,
				Line:            lineNo,
				Confidence:      0.9,
				SourceParser:    "html",
				Evidence:        strings.TrimSpace(line),
			})
		}

		// Extract IDs and classes from HTML elements
		if m := htmlIdAttrRE.FindStringSubmatch(line); len(m) == 3 {
			attrName := m[1]
			value := m[2]
			if attrName == "id" || attrName == "data-testid" {
				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), value)
				result.Nodes = append(result.Nodes, Node{
					Kind:            "component",
					Name:            value,
					QualifiedName:   qualified,
					Path:            file.RelPath,
					Language:        file.Language,
					LineStart:       lineNo,
					LineEnd:         lineNo,
					ParentQualified: fileQ,
					Confidence:      0.7,
				})
				result.Edges = append(result.Edges, Edge{
					Kind:            "CONTAINS",
					SourceQualified: fileQ,
					TargetQualified: qualified,
					Path:            file.RelPath,
					Line:            lineNo,
					Confidence:      0.7,
					SourceParser:    "html",
				})
			} else if attrName == "name" {
				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), value)
				result.Nodes = append(result.Nodes, Node{
					Kind:            "element",
					Name:            value,
					QualifiedName:   qualified,
					Path:            file.RelPath,
					Language:        file.Language,
					LineStart:       lineNo,
					LineEnd:         lineNo,
					ParentQualified: fileQ,
					Confidence:      0.6,
				})
			}
		}

		if m := htmlClassAttrRE.FindStringSubmatch(line); len(m) == 2 {
			classes := strings.Fields(m[1])
			for _, class := range classes {
				class = strings.TrimSpace(class)
				if class != "" && !strings.HasPrefix(class, ".") {
					qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), class)
					result.Nodes = append(result.Nodes, Node{
						Kind:            "class",
						Name:            class,
						QualifiedName:   qualified,
						Path:            file.RelPath,
						Language:        file.Language,
						LineStart:       lineNo,
						LineEnd:         lineNo,
						ParentQualified: fileQ,
						Confidence:      0.5,
					})
				}
			}
		}

		// Extract HTML tags as structural elements (for Vue/Svelte components)
		if m := htmlTagRE.FindStringSubmatch(line); len(m) == 2 {
			tagName := strings.ToLower(m[1])
			// Skip common non-component tags
			skipTags := map[string]bool{
				"html": true, "head": true, "body": true, "div": true, "span": true,
				"a": true, "p": true, "h1": true, "h2": true, "h3": true, "h4": true,
				"h5": true, "h6": true, "ul": true, "ol": true, "li": true,
				"table": true, "tr": true, "td": true, "th": true,
				"form": true, "input": true, "button": true, "label": true,
				"img": true, "br": true, "hr": true, "meta": true, "link": true,
				"title": true, "style": true, "script": true, "template": true,
			}

			if !skipTags[tagName] {
				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), tagName)
				result.Nodes = append(result.Nodes, Node{
					Kind:            "component",
					Name:            tagName,
					QualifiedName:   qualified,
					Path:            file.RelPath,
					Language:        file.Language,
					LineStart:       lineNo,
					LineEnd:         lineNo,
					ParentQualified: fileQ,
					Confidence:      0.6,
				})
				result.Edges = append(result.Edges, Edge{
					Kind:            "CONTAINS",
					SourceQualified: fileQ,
					TargetQualified: qualified,
					Path:            file.RelPath,
					Line:            lineNo,
					Confidence:      0.6,
					SourceParser:    "html",
				})
			}

			// Track component depth for Vue/Svelte single-file components
			if strings.HasSuffix(line, "{") || strings.Contains(line, "<template>") {
				classDepth++
			} else if strings.HasSuffix(line, "}") || strings.Contains(line, "</template>") {
				classDepth--
			}

			if classDepth <= 0 && currentClass != "" {
				currentClass = ""
			}
		}
	}

	return result, nil
}
