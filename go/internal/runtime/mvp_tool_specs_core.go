// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"sort"
	"strings"
)

func mvpCoreIOSearchToolSpecs() []ToolSpec {
	return []ToolSpec{
		{
			Name:               "read_file",
			Description:        "Read a text file from the workspace. The path argument should be an absolute path under the workspace/git root.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"path"},
				"properties": map[string]interface{}{
					"path":   map[string]interface{}{"type": "string", "description": "Absolute path to the file. Convert repo-relative paths such as clients/flutter/tastecode_ui/lib/main.dart to /absolute/workspace/root/clients/flutter/tastecode_ui/lib/main.dart before calling this tool."},
					"offset": map[string]interface{}{"type": "integer", "minimum": 0},
					"limit":  map[string]interface{}{"type": "integer", "minimum": 1},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "write_file",
			Description:        "Write a text file in the workspace. The path argument should be an absolute path under the workspace/git root.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"path", "content"},
				"properties": map[string]interface{}{
					"path":    map[string]interface{}{"type": "string", "description": "Absolute path to the file. Convert repo-relative paths to absolute paths before calling this tool."},
					"content": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "edit_file",
			Description:        "Replace text in a workspace file. The path argument should be an absolute path under the workspace/git root.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"path", "old_string", "new_string"},
				"properties": map[string]interface{}{
					"path":        map[string]interface{}{"type": "string", "description": "Absolute path to the file. Convert repo-relative paths to absolute paths before calling this tool."},
					"old_string":  map[string]interface{}{"type": "string"},
					"new_string":  map[string]interface{}{"type": "string"},
					"replace_all": map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "glob_search",
			Description:        "Find files by glob pattern. If path is provided, it should be an absolute directory path under the workspace/git root.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"pattern"},
				"properties": map[string]interface{}{
					"pattern": map[string]interface{}{"type": "string"},
					"path":    map[string]interface{}{"type": "string", "description": "Absolute directory path to search. Convert repo-relative paths to absolute paths before calling this tool."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "grep_search",
			Description:        "Search file contents with a regex pattern. If path is provided, it should be an absolute directory or file path under the workspace/git root. Use output_mode=implementation with symbol when the user asks to inspect, build, fix, continue, or edit an implementation, or asks for a function, class, method, or implementation body.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"pattern"},
				"properties": map[string]interface{}{
					"pattern":     map[string]interface{}{"type": "string"},
					"path":        map[string]interface{}{"type": "string", "description": "Absolute directory or file path to search. Convert repo-relative paths to absolute paths before calling this tool."},
					"glob":        map[string]interface{}{"type": "string"},
					"output_mode": map[string]interface{}{"type": "string", "enum": []string{"files_with_matches", "content", "count", "implementation"}, "description": "Use implementation to return enclosing implementation bodies for likely definition matches; implementation mode is allowed to return full broad results unless head_limit is provided."},
					"intent":      searchIntentSchema(),
					"symbol":      map[string]interface{}{"type": "string", "description": "Optional exact symbol name used with output_mode=implementation to prioritize definitions over call sites."},
					"-B":          map[string]interface{}{"type": "integer", "minimum": 0},
					"-A":          map[string]interface{}{"type": "integer", "minimum": 0},
					"-C":          map[string]interface{}{"type": "integer", "minimum": 0},
					"context":     map[string]interface{}{"type": "integer", "minimum": 0},
					"-n":          map[string]interface{}{"type": "boolean"},
					"-i":          map[string]interface{}{"type": "boolean"},
					"type":        map[string]interface{}{"type": "string"},
					"head_limit":  map[string]interface{}{"type": "integer", "minimum": 1},
					"offset":      map[string]interface{}{"type": "integer", "minimum": 0},
					"multiline":   map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "rg",
			Description:        "Search file contents with ripgrep-style regex semantics using the workspace-bounded built-in search. Alias-friendly alternative to grep_search; if path is provided, it should be an absolute directory or file path under the workspace/git root. Use output_mode=implementation with symbol when the user asks to inspect, build, fix, continue, or edit an implementation, or asks for a function, class, method, or implementation body.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"pattern"},
				"properties": map[string]interface{}{
					"pattern":     map[string]interface{}{"type": "string"},
					"path":        map[string]interface{}{"type": "string", "description": "Absolute directory or file path to search. Convert repo-relative paths to absolute paths before calling this tool."},
					"glob":        map[string]interface{}{"type": "string"},
					"output_mode": map[string]interface{}{"type": "string", "enum": []string{"files_with_matches", "content", "count", "implementation"}, "description": "Use implementation to return enclosing implementation bodies for likely definition matches; implementation mode is allowed to return full broad results unless head_limit is provided."},
					"intent":      searchIntentSchema(),
					"symbol":      map[string]interface{}{"type": "string", "description": "Optional exact symbol name used with output_mode=implementation to prioritize definitions over call sites."},
					"-B":          map[string]interface{}{"type": "integer", "minimum": 0},
					"-A":          map[string]interface{}{"type": "integer", "minimum": 0},
					"-C":          map[string]interface{}{"type": "integer", "minimum": 0},
					"context":     map[string]interface{}{"type": "integer", "minimum": 0},
					"-n":          map[string]interface{}{"type": "boolean"},
					"-i":          map[string]interface{}{"type": "boolean"},
					"type":        map[string]interface{}{"type": "string"},
					"head_limit":  map[string]interface{}{"type": "integer", "minimum": 1},
					"offset":      map[string]interface{}{"type": "integer", "minimum": 0},
					"multiline":   map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "web_fetch",
			Description:        "Fetch a URL, convert it into readable text, and answer a prompt about it.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"url", "prompt"},
				"properties": map[string]interface{}{
					"url":    map[string]interface{}{"type": "string", "format": "uri"},
					"prompt": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "web_search",
			Description:        "Search the web for current information and return cited results.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]interface{}{
					"query":           map[string]interface{}{"type": "string", "minLength": 2},
					"allowed_domains": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"blocked_domains": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "todo_write",
			Description:        "Update the structured task list for the current session.",
			RequiredPermission: PermissionWorkspaceWrite,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"todos"},
				"properties": map[string]interface{}{
					"todos": map[string]interface{}{
						"type": "array",
						"items": map[string]interface{}{
							"type":     "object",
							"required": []string{"content", "activeForm", "status"},
							"properties": map[string]interface{}{
								"content":    map[string]interface{}{"type": "string"},
								"activeForm": map[string]interface{}{"type": "string"},
								"status":     map[string]interface{}{"type": "string", "enum": []string{"pending", "in_progress", "completed"}},
							},
						},
					},
				},
				"additionalProperties": false,
			},
		},
	}
}

func searchIntentSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "string",
		"enum": []string{
			string(SearchIntentCode),
			string(SearchIntentDocs),
			string(SearchIntentTests),
			string(SearchIntentSessions),
			string(SearchIntentLogs),
			string(SearchIntentGenerated),
			string(SearchIntentAll),
		},
		"description": "Search intent. Defaults to code, which excludes sessions, logs, generated files, build outputs, and dependency folders.",
	}
}

// --- Tool search output types ---

// ToolSearchMatch represents a single match from tool search.
type ToolSearchMatch struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Score       float64 `json:"score"`
}

// ToolSearchOutput is the result of a tool search query.
type ToolSearchOutput struct {
	Matches            []ToolSearchMatch `json:"matches"`
	Query              string            `json:"query"`
	NormalizedQuery    string            `json:"normalized_query"`
	TotalDeferredTools int               `json:"total_deferred_tools"`
}

// NormalizeToolSearchQuery normalizes a search query for keyword matching.
func NormalizeToolSearchQuery(query string) string {
	normalized := strings.ToLower(strings.TrimSpace(query))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	return normalized
}

// canonicalToolToken normalizes a tool name or search term by stripping non-alphanumeric
// characters and removing trailing "tool" suffix — matching Rust's canonical_tool_token().
func canonicalToolToken(value string) string {
	var buf []rune
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			buf = append(buf, toLowerRune(ch))
		}
	}
	canonical := string(buf)
	// Remove trailing "tool" suffix
	if len(canonical) > 4 {
		stripped := canonical[:len(canonical)-4]
		if strings.HasSuffix(canonical, "tool") {
			canonical = stripped
		}
	}
	return canonical
}

// toLowerRune implements the to lower rune operation.
func toLowerRune(ch rune) rune {
	if ch >= 'A' && ch <= 'Z' {
		return ch + ('a' - 'A')
	}
	return ch
}

// normalizeDescriptionForSearch normalizes a description for search by splitting on
// common token separators and converting each term to canonical form.
func normalizeDescriptionForSearch(desc string) string {
	var canonical []string
	for _, term := range toolSearchTokens(desc) {
		if c := canonicalToolToken(term); c != "" {
			canonical = append(canonical, c)
		}
	}
	return strings.Join(canonical, " ")
}

// toolSearchTokens implements the tool search tokens operation.
func toolSearchTokens(value string) []string {
	return strings.FieldsFunc(strings.TrimSpace(value), func(ch rune) bool {
		switch ch {
		case ' ', '\t', '\n', '\r', ',', '.', ':', ';', '(', ')', '[', ']', '{', '}', '"', '\'', '`', '/', '\\', '|':
			return true
		default:
			return false
		}
	})
}

// canonicalToolSearchTokens implements the canonical tool search tokens operation.
func canonicalToolSearchTokens(value string) []string {
	rawTokens := toolSearchTokens(value)
	tokens := make([]string, 0, len(rawTokens))
	for _, token := range rawTokens {
		if canonical := canonicalToolToken(token); canonical != "" {
			tokens = append(tokens, canonical)
		}
	}
	return tokens
}

// toolSearchTokenMatches implements the tool search token matches operation.
func toolSearchTokenMatches(tokens []string, canonicalTerm string) bool {
	if canonicalTerm == "" {
		return false
	}
	for _, token := range tokens {
		if token == canonicalTerm || strings.HasPrefix(token, canonicalTerm) {
			return true
		}
	}
	return false
}

// toolSearchTermScore implements the tool search term score operation.
func toolSearchTermScore(term string, spec SearchableToolSpec) int {
	canonicalTerm := canonicalToolToken(term)
	if canonicalTerm == "" {
		return 0
	}

	name := strings.ToLower(spec.Name)
	canonicalName := canonicalToolToken(spec.Name)
	nameTokens := canonicalToolSearchTokens(strings.ReplaceAll(spec.Name, "_", " "))
	descTokens := canonicalToolSearchTokens(spec.Description)

	score := 0
	if name == term {
		score += 8
	}
	if canonicalName == canonicalTerm {
		score += 12
	}
	if toolSearchTokenMatches(nameTokens, canonicalTerm) {
		score += 4
	}
	if toolSearchTokenMatches(descTokens, canonicalTerm) {
		score += 5
	}
	return score
}

// searchToolSpecs searches tool specs using keyword scoring from the Rust implementation.
func searchToolSpecs(query string, maxResults int, specs []SearchableToolSpec) []ToolSearchMatch {
	lowered := strings.ToLower(strings.TrimSpace(query))

	// Handle "select:" prefix — direct tool selection by comma-separated names
	if sel, ok := strings.CutPrefix(lowered, "select:"); ok {
		var matches []ToolSearchMatch
		count := 0
		for _, part := range strings.Split(sel, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			wanted := canonicalToolToken(part)
			for _, spec := range specs {
				if canonicalToolToken(spec.Name) == wanted {
					matches = append(matches, ToolSearchMatch{
						Name:        spec.Name,
						Description: spec.Description,
						Score:       100.0, // Highest possible — exact selection
					})
					count++
					if count >= maxResults {
						return matches
					}
					break
				}
			}
		}
		return matches
	}

	// Parse required (+term) and optional terms
	var required, optional []string
	for _, term := range strings.Fields(lowered) {
		if rest, ok := strings.CutPrefix(term, "+"); ok && len(rest) > 0 {
			required = append(required, rest)
		}
		if !strings.HasPrefix(term, "+") {
			optional = append(optional, term)
		}
	}
	terms := optional
	if len(required) > 0 {
		terms = make([]string, 0, len(required)+len(optional))
		terms = append(terms, required...)
		terms = append(terms, optional...)
	}
	if len(required) == 0 && len(terms) > 1 {
		required = append(required, terms...)
	}

	type scored struct {
		spec  SearchableToolSpec
		score int
	}

	var candidates []scored
	for _, spec := range specs {
		// Required terms must all match the tool name or description tokens.
		if len(required) > 0 {
			skip := false
			for _, term := range required {
				if toolSearchTermScore(term, spec) == 0 {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
		}

		score := 0
		for _, term := range terms {
			score += toolSearchTermScore(term, spec)
		}

		if score == 0 && len(lowered) > 0 {
			continue
		}
		candidates = append(candidates, scored{spec, score})
	}

	// Sort by score descending, then by name ascending for stable ordering
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score == candidates[j].score {
			return candidates[i].spec.Name < candidates[j].spec.Name
		}
		return candidates[i].score > candidates[j].score
	})

	if len(candidates) > maxResults {
		candidates = candidates[:maxResults]
	}

	matches := make([]ToolSearchMatch, 0, len(candidates))
	for _, c := range candidates {
		matches = append(matches, ToolSearchMatch{
			Name:        c.spec.Name,
			Description: c.spec.Description,
			Score:       float64(c.score),
		})
	}

	return matches
}
