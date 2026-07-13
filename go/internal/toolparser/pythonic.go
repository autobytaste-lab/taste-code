// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolparser provides tool call extraction parsers.
package toolparser

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

func init() {
	Global.Register("pythonic", &PythonicParser{})
}

// ---------------------------------------------------------------------------
// Pythonic tool call parser
//
// Handles Python-style function call format:
//
//	func_name(arg1=value1, arg2=value2)
//	func_name(arg1={"nested": "obj"}, arg2=[1, 2, 3])
//
// Reference: vLLM pythonic_tool_parser.py / llama4_pythonic_tool_parser.py
//   vllm/tool_parsers/pythonic_tool_parser.py
// ---------------------------------------------------------------------------

// PythonicParser extracts tool calls from Python-style function call format.
type PythonicParser struct {
	tools []ToolDefinition
}

func (p *PythonicParser) Name() string { return "pythonic" }

func (p *PythonicParser) WithTools(tools []ToolDefinition) Parser {
	return &PythonicParser{tools: tools}
}

var pythonicCallRe = regexp.MustCompile(`(?s)([a-zA-Z_][a-zA-Z0-9_]*)\(([^)]*)\)`)

// ExtractToolCalls implements Parser.
func (p *PythonicParser) ExtractToolCalls(modelOutput string) ExtractedToolCalls {
	text := StripThinkTags(modelOutput)

	// Check for [PYTHONIC_TOOL_CALLS] marker
	marker := "[PYTHONIC_TOOL_CALLS]"
	content := text
	if idx := strings.Index(text, marker); idx >= 0 {
		content = strings.TrimSpace(text[:idx])
		text = text[idx+len(marker):]
	}

	matches := pythonicCallRe.FindAllStringSubmatch(text, -1)
	var toolCalls []ToolCall

	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		name := strings.TrimSpace(m[1])
		argsText := strings.TrimSpace(m[2])

		args := parsePythonicArgs(argsText)
		toolCalls = append(toolCalls, ToolCall{
			ID:        MakeToolCallID(),
			Name:      name,
			Arguments: args,
			Index:     len(toolCalls),
		})
	}

	if len(toolCalls) == 0 {
		return ExtractedToolCalls{
			ToolsCalled: false,
			ToolCalls:   nil,
			Content:     text,
		}
	}

	return ExtractedToolCalls{
		ToolsCalled: true,
		ToolCalls:   toolCalls,
		Content:     content,
	}
}

// ExtractStreaming implements Parser.
func (p *PythonicParser) ExtractStreaming(previousText, currentText, deltaText string) *Delta {
	if deltaText == "" {
		return nil
	}

	// Check for newly completed pythonic calls in current vs previous
	currMatches := pythonicCallRe.FindAllStringSubmatch(currentText, -1)
	prevMatches := pythonicCallRe.FindAllStringSubmatch(previousText, -1)

	if len(currMatches) > len(prevMatches) {
		newMatch := currMatches[len(currMatches)-1]
		if len(newMatch) >= 3 {
			name := strings.TrimSpace(newMatch[1])
			args := parsePythonicArgs(strings.TrimSpace(newMatch[2]))
			return &Delta{
				ToolCall: &DeltaToolCall{
					ID:        MakeToolCallID(),
					Index:     len(prevMatches),
					Name:      name,
					Arguments: args,
				},
			}
		}
	}

	if deltaText != "" {
		return &Delta{Content: deltaText}
	}

	return nil
}

// parsePythonicArgs converts pythonic key=value arguments to JSON.
func parsePythonicArgs(text string) string {
	if strings.TrimSpace(text) == "" {
		return "{}"
	}

	// Simple approach: split by top-level commas
	args := splitTopLevelCommas(text)
	if len(args) == 0 {
		// Might be a dict literal as single arg
		text = strings.TrimSpace(text)
		if strings.HasPrefix(text, "{") {
			tryJSON := text
			if IsCompleteJSON(tryJSON) {
				return tryJSON
			}
			// Try converting Python literal syntax
			tryJSON = strings.ReplaceAll(tryJSON, "'", `"`)
			tryJSON = strings.ReplaceAll(tryJSON, "None", "null")
			tryJSON = strings.ReplaceAll(tryJSON, "True", "true")
			tryJSON = strings.ReplaceAll(tryJSON, "False", "false")
			if IsCompleteJSON(tryJSON) {
				return tryJSON
			}
		}
		// Single positional argument
		return fmt.Sprintf(`["%s"]`, escapeJSONString(strings.TrimSpace(text)))
	}

	var pairs []string
	for _, arg := range args {
		arg = strings.TrimSpace(arg)
		eq := strings.Index(arg, "=")
		if eq > 0 {
			key := strings.TrimSpace(arg[:eq])
			val := parsePythonicValue(strings.TrimSpace(arg[eq+1:]))
			pairs = append(pairs, fmt.Sprintf(`"%s": %s`, escapeJSONString(key), val))
		} else {
			// Positional argument
			pairs = append(pairs, parsePythonicValue(arg))
		}
	}

	return "{" + strings.Join(pairs, ", ") + "}"
}

// parsePythonicValue converts a Python literal value to JSON.
func parsePythonicValue(val string) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return `""`
	}

	switch val {
	case "None":
		return "null"
	case "True", "true":
		return "true"
	case "False", "false":
		return "false"
	}

	if isNumeric(val) {
		return val
	}

	// Handle string literals
	if (strings.HasPrefix(val, `"`) && strings.HasSuffix(val, `"`)) ||
		(strings.HasPrefix(val, `'`) && strings.HasSuffix(val, `'`)) {
		inner := val[1 : len(val)-1]
		return `"` + escapeJSONString(inner) + `"`
	}

	// Handle dict literal
	if strings.HasPrefix(val, "{") {
		tryConvert := val
		tryConvert = strings.ReplaceAll(tryConvert, "'", `"`)
		tryConvert = strings.ReplaceAll(tryConvert, "None", "null")
		tryConvert = strings.ReplaceAll(tryConvert, "True", "true")
		tryConvert = strings.ReplaceAll(tryConvert, "False", "false")
		if IsCompleteJSON(tryConvert) {
			return tryConvert
		}
		// Try nested parsing
		return tryConvert
	}

	// Handle list literal
	if strings.HasPrefix(val, "[") {
		tryConvert := val
		tryConvert = strings.ReplaceAll(tryConvert, "'", `"`)
		if IsCompleteJSON(tryConvert) {
			return tryConvert
		}
		return tryConvert
	}

	// Default: string
	return `"` + escapeJSONString(val) + `"`
}

// splitTopLevelCommas splits by commas, respecting nested brackets and strings.
func splitTopLevelCommas(text string) []string {
	var parts []string
	depth := 0
	start := 0
	inString := false
	stringChar := byte(0)

	for i := 0; i < len(text); i++ {
		ch := text[i]
		if inString {
			if ch == '\\' {
				i++
				continue
			}
			if ch == stringChar {
				inString = false
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inString = true
			stringChar = ch
			continue
		}
		switch ch {
		case '(', '{', '[':
			depth++
		case ')', '}', ']':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, text[start:i])
				start = i + 1
			}
		}
	}
	if start <= len(text) {
		parts = append(parts, text[start:])
	}
	return parts
}

// Ensure IsCompleteJSON is used
var _ = json.Valid
