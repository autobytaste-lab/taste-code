// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"regexp"
	"strings"
)

type markdownParser struct{}

func NewMarkdownParser() Parser { return markdownParser{} }

func (markdownParser) Language() string { return "markdown" }

func (markdownParser) CanParse(file FileCandidate) bool { return file.Language == "markdown" }

var (
	mdHeadingRE = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*$`)
	mdCodeRE    = regexp.MustCompile("`([^`]+)`")
	mdLinkRE    = regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)
	mdPathRE    = regexp.MustCompile(`(?:[A-Za-z0-9_./-]+\.(?:go|ts|tsx|js|jsx|py|md|mdx))`)
)

func (markdownParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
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
	lines := splitLines(string(body))
	docQ := pathQualified("doc", file.RelPath)
	result.Documents = append(result.Documents, Document{Kind: "document", Title: file.RelPath, QualifiedName: docQ, Path: file.RelPath, LineStart: 1, LineEnd: len(lines), TextExcerpt: excerpt(string(body), 240), DocType: "markdown"})
	for i, line := range lines {
		lineNo := i + 1
		if m := mdHeadingRE.FindStringSubmatch(line); len(m) == 3 {
			title := strings.TrimSpace(m[2])
			sectionQ := qname(docQ, anchorize(title))
			result.Documents = append(result.Documents, Document{Kind: "section", Title: title, QualifiedName: sectionQ, Path: file.RelPath, LineStart: lineNo, LineEnd: lineNo, Anchor: anchorize(title), TextExcerpt: title, DocType: "markdown"})
			result.Edges = append(result.Edges, Edge{Kind: "HAS_SECTION", SourceQualified: docQ, TargetQualified: sectionQ, Path: file.RelPath, Line: lineNo, Confidence: 1, SourceParser: "markdown", Evidence: line})
		}
		for _, m := range mdCodeRE.FindAllStringSubmatch(line, -1) {
			value := strings.TrimSpace(m[1])
			if value == "" {
				continue
			}
			if mdPathRE.MatchString(value) {
				result.Edges = append(result.Edges, Edge{Kind: "MENTIONS_PATH", SourceQualified: docQ, TargetQualified: filepathTarget(value), Path: file.RelPath, Line: lineNo, Confidence: 0.8, SourceParser: "markdown", Evidence: value})
			} else if isIdentifierLike(value) {
				result.Edges = append(result.Edges, Edge{Kind: "MENTIONS_SYMBOL", SourceQualified: docQ, TargetQualified: value, Path: file.RelPath, Line: lineNo, Confidence: 0.5, SourceParser: "markdown", Evidence: value})
			}
		}
		for _, m := range mdLinkRE.FindAllStringSubmatch(line, -1) {
			value := strings.TrimSpace(m[1])
			lower := strings.ToLower(value)
			if strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".mdx") {
				result.Edges = append(result.Edges, Edge{Kind: "REFERENCES_DOC", SourceQualified: docQ, TargetQualified: filepathTarget(value), Path: file.RelPath, Line: lineNo, Confidence: 0.8, SourceParser: "markdown", Evidence: value})
			}
		}
		for _, value := range mdPathRE.FindAllString(line, -1) {
			result.Edges = append(result.Edges, Edge{Kind: "MENTIONS_PATH", SourceQualified: docQ, TargetQualified: filepathTarget(value), Path: file.RelPath, Line: lineNo, Confidence: 0.6, SourceParser: "markdown", Evidence: value})
		}
	}
	return result, nil
}

func anchorize(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(value, "-")
	return strings.Trim(value, "-")
}

func excerpt(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func filepathTarget(value string) string { return "file:" + strings.TrimSpace(value) }

func isIdentifierLike(value string) bool {
	return regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`).MatchString(value)
}
