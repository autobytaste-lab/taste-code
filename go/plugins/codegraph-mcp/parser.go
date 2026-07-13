// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Parser interface {
	Language() string
	CanParse(file FileCandidate) bool
	Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error)
}

func DefaultParsers() []Parser {
	return []Parser{NewGoParser(), NewDartParser(), NewScriptParser(), NewPythonParser(), NewCFamilyParser(), NewTerminalScriptParser(), NewMarkdownParser(), NewHTMLParser(), NewCSSParser(), NewSVGParser(), NewJSONParser(), NewYAMLParser()}
}

func readFileForParse(file FileCandidate) ([]byte, string, error) {
	body, err := os.ReadFile(file.AbsPath)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(body)
	return body, fmt.Sprintf("%x", sum[:]), nil
}

func qname(parts ...string) string {
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.Trim(strings.TrimSpace(part), ".")
		if part != "" {
			cleaned = append(cleaned, part)
		}
	}
	return strings.Join(cleaned, ".")
}

func pathQualified(kind, rel string) string {
	return kind + ":" + filepath.ToSlash(rel)
}

func lineExcerpt(lines []string, idx int) string {
	if idx < 0 || idx >= len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[idx])
}
