// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolparser provides tool call extraction parsers.
package toolparser

import (
	"fmt"
	"strings"
)

func init() {
	Global.Register("mistral", &MistralParser{})
}

// ---------------------------------------------------------------------------
// Mistral tool call parser
//
// Handles Mistral's [TOOL_CALLS] format:
//
//	[TOOL_CALLS]
//	func_name1(arg1=val1, arg2=val2)
//	func_name2(arg3=val3)
//
// Or the array format:
//
//	[TOOL_CALLS][{"name": "func_name", "arguments": {"arg1": "val1"}}, ...]
//
// Reference: vLLM MistralToolParser
//   vllm/tool_parsers/mistral_tool_parser.py
// ---------------------------------------------------------------------------

// MistralParser extracts tool calls from Mistral's [TOOL_CALLS] format.
type MistralParser struct {
	tools []ToolDefinition
}

func (p *MistralParser) Name() string { return "mistral" }

func (p *MistralParser) WithTools(tools []ToolDefinition) Parser {
	return &MistralParser{tools: tools}
}

const mistralToken = "[TOOL_CALLS]"

// ExtractToolCalls implements Parser.
func (p *MistralParser) ExtractToolCalls(modelOutput string) ExtractedToolCalls {
	text := StripThinkTags(modelOutput)

	if !strings.Contains(text, mistralToken) {
		return ExtractedToolCalls{
			ToolsCalled: false,
			ToolCalls:   nil,
			Content:     text,
		}
	}

	parts := strings.Split(text, mistralToken)

	// Content is everything before the first [TOOL_CALLS]
	content := strings.TrimSpace(parts[0])

	// Parse tool calls from the remaining parts
	var toolCalls []ToolCall

	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)

		// Try JSON array format
		if strings.HasPrefix(part, "[") {
			if calls := extractJSONArrayToolCalls(part); len(calls) > 0 {
				toolCalls = append(toolCalls, calls...)
				continue
			}
		}

		// Try [ARGS] format: func_name[ARGS]{...}
		if strings.Contains(part, "[ARGS]") {
			brace := strings.Index(part, "{")
			if brace > 0 {
				name := strings.TrimSpace(strings.ReplaceAll(part[:brace], "[ARGS]", ""))
				args := extractJSONObjectAt(part, brace)
				if name != "" && args != "" {
					toolCalls = append(toolCalls, ToolCall{
						ID:        MakeToolCallID(),
						Name:      name,
						Arguments: args,
						Index:     len(toolCalls),
					})
				}
			}
			continue
		}

		// Try Python-style: func_name(arg1=val1, arg2=val2)
		if strings.Contains(part, "(") && strings.Contains(part, ")") {
			paren := strings.Index(part, "(")
			name := strings.TrimSpace(part[:paren])
			if name != "" {
				// Try to extract arguments as JSON-like
				argText := part[paren+1:]
				if idx := strings.LastIndex(argText, ")"); idx >= 0 {
					argText = argText[:idx]
				}
				// Build JSON arguments from key=value pairs
				args := parseMistralKeyValueArgs(argText)
				toolCalls = append(toolCalls, ToolCall{
					ID:        MakeToolCallID(),
					Name:      name,
					Arguments: args,
					Index:     len(toolCalls),
				})
			}
		}
	}

	return ExtractedToolCalls{
		ToolsCalled: len(toolCalls) > 0,
		ToolCalls:   toolCalls,
		Content:     content,
	}
}

// ExtractStreaming implements Parser.
func (p *MistralParser) ExtractStreaming(previousText, currentText, deltaText string) *Delta {
	if deltaText == "" {
		return nil
	}

	// Check for new [TOOL_CALLS] being completed
	if strings.Contains(deltaText, "[TOOL_CALLS]") && !strings.Contains(previousText, "[TOOL_CALLS]") {
		return &Delta{Content: ""} // Signal that tool calls are starting
	}

	// After [TOOL_CALLS], look for completed function calls
	if strings.Contains(currentText, mistralToken) {
		// Check if a complete tool call was just finished
		prevParts := strings.Split(previousText, mistralToken)
		currParts := strings.Split(currentText, mistralToken)
		if len(currParts) > len(prevParts) {
			// New tool call section just appeared
			newPart := currParts[len(currParts)-1]
			if strings.Contains(newPart, "[") {
				if calls := extractJSONArrayToolCalls(newPart); len(calls) > 0 {
					lastCall := calls[len(calls)-1]
					return &Delta{
						ToolCall: &DeltaToolCall{
							ID:        lastCall.ID,
							Index:     lastCall.Index,
							Name:      lastCall.Name,
							Arguments: lastCall.Arguments,
						},
					}
				}
			}
		}
	}

	// Not in tool call region, stream content
	cleanDelta := strings.ReplaceAll(deltaText, mistralToken, "")
	if cleanDelta != "" {
		return &Delta{Content: cleanDelta}
	}

	return nil
}

// parseMistralKeyValueArgs converts key=value pairs to JSON.
func parseMistralKeyValueArgs(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "{}"
	}

	// Build a JSON object manually
	var b strings.Builder
	b.WriteString("{")

	// Split by comma at top level
	depth := 0
	start := 0
	first := true

	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case ',':
			if depth == 0 {
				if !first {
					b.WriteString(", ")
				}
				first = false
				b.WriteString(parseMistralKVPair(text[start:i]))
				start = i + 1
			}
		}
	}

	// Last pair
	if start < len(text) {
		if !first {
			b.WriteString(", ")
		}
		b.WriteString(parseMistralKVPair(text[start:]))
	}

	b.WriteString("}")
	result := b.String()
	if IsCompleteJSON(result) {
		return result
	}
	// Fallback: try to wrap as JSON
	return fmt.Sprintf(`{"raw": %s}`, escapeJSONString(text))
}

// parseMistralKVPair parses "key=value" into JSON "key": value.
func parseMistralKVPair(pair string) string {
	pair = strings.TrimSpace(pair)
	eq := strings.Index(pair, "=")
	if eq < 0 {
		return escapeJSONString(pair)
	}
	key := strings.TrimSpace(pair[:eq])
	val := strings.TrimSpace(pair[eq+1:])

	// Try to coerce the value
	if val == "True" || val == "true" {
		return fmt.Sprintf(`"%s": true`, escapeJSONString(key))
	}
	if val == "False" || val == "false" {
		return fmt.Sprintf(`"%s": false`, escapeJSONString(key))
	}
	if val == "None" || val == "null" {
		return fmt.Sprintf(`"%s": null`, escapeJSONString(key))
	}
	if isNumeric(val) {
		return fmt.Sprintf(`"%s": %s`, escapeJSONString(key), val)
	}
	if strings.HasPrefix(val, "{") || strings.HasPrefix(val, "[") {
		return fmt.Sprintf(`"%s": %s`, escapeJSONString(key), val)
	}

	return fmt.Sprintf(`"%s": "%s"`, escapeJSONString(key), escapeJSONString(val))
}

// extractJSONObjectAt extracts a JSON object starting at start.
func extractJSONObjectAt(text string, start int) string {
	if start < 0 || start >= len(text) || text[start] != '{' {
		return ""
	}
	depth := 1
	for i := start + 1; i < len(text); i++ {
		if text[i] == '{' {
			depth++
		} else if text[i] == '}' {
			depth--
			if depth == 0 {
				return text[start : i+1]
			}
		}
	}
	return ""
}

// isNumeric checks if a string represents a number.
func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	start := 0
	if s[0] == '-' {
		start = 1
	}
	if start >= len(s) {
		return false
	}
	hasDot := false
	for i := start; i < len(s); i++ {
		if s[i] == '.' {
			if hasDot {
				return false
			}
			hasDot = true
			continue
		}
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s[start:]) > 0
}
