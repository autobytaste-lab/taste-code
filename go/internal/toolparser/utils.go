// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolparser provides shared utility functions for tool call parsing.
package toolparser

import (
	"encoding/json"
	"regexp"
	"strings"
)

// ---------------------------------------------------------------------------
// JSON fallback parsers (used by auto-detection)
// ---------------------------------------------------------------------------

// extractJSONArrayToolCalls parses a JSON array of tool call objects.
// Format: [{"name": "func1", "arguments": {}}, {"name": "func2", ...}]
func extractJSONArrayToolCalls(text string) []ToolCall {
	start := strings.Index(text, "[")
	if start < 0 {
		return nil
	}
	end := findMatchingBracket(text, start, '[', ']')
	if end < 0 {
		return nil
	}
	candidate := text[start : end+1]
	if !IsCompleteJSON(candidate) {
		return nil
	}
	var calls []struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal([]byte(candidate), &calls); err != nil {
		return nil
	}
	var out []ToolCall
	for _, c := range calls {
		argsStr := string(c.Arguments)
		if argsStr == "" || argsStr == "null" {
			argsStr = "{}"
		}
		out = append(out, ToolCall{
			ID:        MakeToolCallID(),
			Name:      c.Name,
			Arguments: argsStr,
			Index:     len(out),
		})
	}
	return out
}

// parseJSONFunctionObjects parses standalone JSON objects with tool call info.
func parseJSONFunctionObjects(text string) []ToolCall {
	// Try OpenAI-style {"name": "...", "arguments": {...}}
	type funcCall struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	type functionWrapper struct {
		Function *struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"function"`
	}

	var out []ToolCall
	// Find all JSON objects in text
	re := regexp.MustCompile(`\{[^{}]*\}`)
	matches := re.FindAllString(text, -1)
	for _, m := range matches {
		if !IsCompleteJSON(m) {
			continue
		}
		// Try direct format
		var tc funcCall
		if err := json.Unmarshal([]byte(m), &tc); err == nil && tc.Name != "" {
			argsStr := string(tc.Arguments)
			if argsStr == "" || argsStr == "null" {
				argsStr = "{}"
			}
			out = append(out, ToolCall{
				ID:        MakeToolCallID(),
				Name:      tc.Name,
				Arguments: argsStr,
				Index:     len(out),
			})
			continue
		}
		// Try wrapper format
		var fw functionWrapper
		if err := json.Unmarshal([]byte(m), &fw); err == nil && fw.Function != nil && fw.Function.Name != "" {
			argsStr := string(fw.Function.Arguments)
			if argsStr == "" || argsStr == "null" {
				argsStr = "{}"
			}
			out = append(out, ToolCall{
				ID:        MakeToolCallID(),
				Name:      fw.Function.Name,
				Arguments: argsStr,
				Index:     len(out),
			})
		}
	}
	return out
}

// extractContentBeforeFirstJSON returns text before the first JSON structure.
func extractContentBeforeFirstJSON(text string) string {
	// Find first { or [
	for i := 0; i < len(text); i++ {
		if text[i] == '{' || text[i] == '[' {
			before := strings.TrimSpace(text[:i])
			return before
		}
	}
	return text
}

func findMatchingBracket(s string, start int, open, close byte) int {
	depth := 1
	for i := start + 1; i < len(s); i++ {
		if s[i] == open {
			depth++
		} else if s[i] == close {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// ---------------------------------------------------------------------------
// Pythonic format helpers
// ---------------------------------------------------------------------------

// containsPythonicCall checks if text looks like a Pythonic function call.
func containsPythonicCall(text string) bool {
	re := regexp.MustCompile(`[a-zA-Z_][a-zA-Z0-9_]*\([^)]*\)`)
	return re.MatchString(text)
}

// ---------------------------------------------------------------------------
// Misc helpers
// ---------------------------------------------------------------------------

// escapeJSONString escapes a Go string for use inside JSON.
func escapeJSONString(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
