// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type jsonParser struct{}

func NewJSONParser() Parser { return jsonParser{} }

func (jsonParser) Language() string { return "json" }

func (jsonParser) CanParse(file FileCandidate) bool {
	return file.Language == "json"
}

var jsonKeyRE = regexp.MustCompile(`"(?:[^"\\]|\\.)*"` )

func (jsonParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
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

	var data interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		for i, line := range lines {
			lineNo := i + 1
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") {
				continue
			}
			keys := jsonKeyRE.FindAllString(trimmed, -1)
			for _, keyStr := range keys {
				key := strings.Trim(keyStr, "\"")
				if key == "" || isJSONBuiltin(key) {
					continue
				}
				if !isIdentifierLike(key) && !strings.Contains(key, "_") {
					continue
				}
				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, "."+file.Language), key)
				result.Nodes = append(result.Nodes, Node{
					Kind:            "property",
					Name:            key,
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
		return result, nil
	}

	repoName := repo.Name
	path := file.RelPath
	lang := file.Language
	parentPrefix := strings.TrimSuffix(file.RelPath, "."+file.Language)
	parentQName := qname(repoName, parentPrefix)

	extractJSONKeys(data, repoName, path, lang, parentPrefix, parentQName, &result)

	return result, nil
}

func extractJSONKeys(v interface{}, repoName, path, lang, parentPrefix, parentQName string, result *ParsedFile) {
	switch data := v.(type) {
	case map[string]interface{}:
		for key, val := range data {
			currentQName := qname(parentQName, key)

			switch item := val.(type) {
			case map[string]interface{}:
				result.Nodes = append(result.Nodes, Node{
					Kind:            "object",
					Name:            key,
					QualifiedName:   currentQName,
					Path:            path,
					Language:        lang,
					ParentQualified: parentQName,
					Confidence:      0.7,
				})
				extractJSONKeys(item, repoName, path, lang, key, currentQName, result)
			case []interface{}:
				result.Nodes = append(result.Nodes, Node{
					Kind:            "array",
					Name:            key,
					QualifiedName:   currentQName,
					Path:            path,
					Language:        lang,
					ParentQualified: parentQName,
					Confidence:      0.7,
				})
				for i, elem := range item {
					if objItem, ok := elem.(map[string]interface{}); ok {
						itemPrefix := fmt.Sprintf("%s[%d]", key, i)
						itemQName := qname(currentQName, fmt.Sprintf("item_%d", i))
						extractJSONKeys(objItem, repoName, path, lang, itemPrefix, itemQName, result)
					} else if strVal, ok := elem.(string); ok {
						result.Nodes = append(result.Nodes, Node{
							Kind:            "value",
							Name:            fmt.Sprintf("%s[%d]: %s", key, i, truncate(strVal, 50)),
							QualifiedName:   qname(currentQName, fmt.Sprintf("item_%d", i)),
							Path:            path,
							Language:        lang,
							ParentQualified: currentQName,
							Confidence:      0.5,
						})
					}
				}
			case string:
				result.Nodes = append(result.Nodes, Node{
					Kind:            "value",
					Name:            key,
					QualifiedName:   currentQName,
					Path:            path,
					Language:        lang,
					ParentQualified: parentQName,
					Confidence:      0.5,
				})
			case float64:
				result.Nodes = append(result.Nodes, Node{
					Kind:            "value",
					Name:            key,
					QualifiedName:   currentQName,
					Path:            path,
					Language:        lang,
					ParentQualified: parentQName,
					Confidence:      0.5,
				})
			case bool:
				result.Nodes = append(result.Nodes, Node{
					Kind:            "value",
					Name:            key,
					QualifiedName:   currentQName,
					Path:            path,
					Language:        lang,
					ParentQualified: parentQName,
					Confidence:      0.5,
				})
			case nil:
				result.Nodes = append(result.Nodes, Node{
					Kind:            "value",
					Name:            key,
					QualifiedName:   currentQName,
					Path:            path,
					Language:        lang,
					ParentQualified: parentQName,
					Confidence:      0.5,
				})
			default:
				result.Nodes = append(result.Nodes, Node{
					Kind:            "value",
					Name:            key,
					QualifiedName:   currentQName,
					Path:            path,
					Language:        lang,
					ParentQualified: parentQName,
					Confidence:      0.5,
				})
			}
		}
	case []interface{}:
		for i, item := range data {
			itemPrefix := fmt.Sprintf("item_%d", i)
			if obj, ok := item.(map[string]interface{}); ok {
				itemQName := qname(parentQName, itemPrefix)
				extractJSONKeys(obj, repoName, path, lang, itemPrefix, itemQName, result)
			} else if strVal, ok := item.(string); ok {
				result.Nodes = append(result.Nodes, Node{
					Kind:            "value",
					Name:            fmt.Sprintf("item_%d: %s", i, truncateStr(strVal, 50)),
					QualifiedName:   qname(parentQName, itemPrefix),
					Path:            path,
					Language:        lang,
					ParentQualified: parentQName,
					Confidence:      0.5,
				})
			}
		}
	}
}

func isJSONBuiltin(key string) bool {
	builtins := map[string]bool{
		"version": true, "name": true, "description": true, "author": true,
		"license": true, "main": true, "scripts": true, "dependencies": true,
		"devDependencies": true, "type": true, "module": true, "exports": true,
	}
	return builtins[key]
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
