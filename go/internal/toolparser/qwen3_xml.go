// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolparser provides tool call extraction parsers.
package toolparser

import (
	"regexp"
	"strings"
)

func init() {
	Global.Register("qwen3-xml", &Qwen3XMLParser{})
}

// ---------------------------------------------------------------------------
// Qwen3 XML tool call parser
//
// Handles Qwen 3.5's XML parameter format:
//
//	<tool_call>
//	<function=func_name>
//	<parameter=param1>value1</parameter>
//	</function>
//	</tool_call>
//
// Reference: vLLM PR #25028 (Qwen3XMLToolParser)
//   vllm/tool_parsers/qwen3_engine_tool_parser.py (wrapper)
//   vllm/entrypoints/openai/tool_parsers/qwen3xml_tool_parser.py (main impl)
//
// Also handles the simpler Hermes-style fallback for Qwen3 base format.
// ---------------------------------------------------------------------------

// Qwen3XMLParser extracts tool calls from Qwen 3.5 XML format.
type Qwen3XMLParser struct {
	tools []ToolDefinition
}

func (p *Qwen3XMLParser) Name() string { return "qwen3-xml" }

func (p *Qwen3XMLParser) WithTools(tools []ToolDefinition) Parser {
	return &Qwen3XMLParser{tools: tools}
}

var (
	// Qwen3 <function=name> format
	qwenFuncCallRe = regexp.MustCompile(`(?s)<function=([^>]+)>(.*?)</function>`)
	// Qwen3 <parameter=name>value</parameter> inside a function
	qwenParamRe = regexp.MustCompile(`(?s)<parameter=([^>]+)>(.*?)</parameter>`)
	// Qwen3 <tool_call>...</tool_call> wrapper
	qwenToolCallRe = regexp.MustCompile(`(?s)<tool_call>(.*?)</tool_call>`)
)

// ExtractToolCalls implements Parser.
func (p *Qwen3XMLParser) ExtractToolCalls(modelOutput string) ExtractedToolCalls {
	text := StripThinkTags(modelOutput)

	// Try Qwen3 XML format first (<tool_call><function=name>...)
	if matches := qwenToolCallRe.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		var toolCalls []ToolCall
		for _, m := range matches {
			inner := m[1]
			tc := p.parseQwenFunctionBlock(inner, len(toolCalls))
			if tc != nil {
				tc.ID = MakeToolCallID()
				toolCalls = append(toolCalls, *tc)
			}
		}
		content := ""
		if idx := strings.Index(text, "<tool_call>"); idx >= 0 {
			content = strings.TrimSpace(text[:idx])
		}
		return ExtractedToolCalls{
			ToolsCalled: len(toolCalls) > 0,
			ToolCalls:   toolCalls,
			Content:     content,
		}
	}

	// Fallback: try direct <function=name> blocks without <tool_call> wrapper
	if matches := qwenFuncCallRe.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		var toolCalls []ToolCall
		for _, m := range matches {
			tc := p.parseQwenFunctionBlockRaw(m[1], m[2], len(toolCalls))
			if tc != nil {
				tc.ID = MakeToolCallID()
				toolCalls = append(toolCalls, *tc)
			}
		}
		content := ""
		if idx := strings.Index(text, "<function="); idx >= 0 {
			content = strings.TrimSpace(text[:idx])
		}
		return ExtractedToolCalls{
			ToolsCalled: len(toolCalls) > 0,
			ToolCalls:   toolCalls,
			Content:     content,
		}
	}

	// No tool calls detected
	return ExtractedToolCalls{
		ToolsCalled: false,
		ToolCalls:   nil,
		Content:     text,
	}
}

// parseQwenFunctionBlock parses a <tool_call> inner block for <function=name>...</function>
func (p *Qwen3XMLParser) parseQwenFunctionBlock(inner string, index int) *ToolCall {
	matches := qwenFuncCallRe.FindStringSubmatch(inner)
	if len(matches) < 3 {
		return nil
	}
	return p.parseQwenFunctionBlockRaw(matches[1], matches[2], index)
}

// parseQwenFunctionBlockRaw parses a function block with known name and body
func (p *Qwen3XMLParser) parseQwenFunctionBlockRaw(name, body string, index int) *ToolCall {
	name = strings.TrimSpace(name)
	body = strings.TrimSpace(body)

	// Extract parameters
	params := qwenParamRe.FindAllStringSubmatch(body, -1)
	args := make(map[string]string)
	for _, m := range params {
		paramName := strings.TrimSpace(m[1])
		paramValue := strings.TrimSpace(m[2])
		args[paramName] = paramValue
	}

	// If there are structured parameters, use them
	if len(args) > 0 {
		arguments := buildQwenArgs(args)
		return &ToolCall{
			Name:      name,
			Arguments: arguments,
			Index:     index,
		}
	}

	// If no structured params but body exists, it might be raw JSON arguments
	if body != "" && !strings.HasPrefix(body, "<parameter=") {
		return &ToolCall{
			Name:      name,
			Arguments: body,
			Index:     index,
		}
	}

	// Empty arguments
	return &ToolCall{
		Name:      name,
		Arguments: "{}",
		Index:     index,
	}
}

// buildQwenArgs converts parameter map to JSON string
func buildQwenArgs(params map[string]string) string {
	var b strings.Builder
	b.WriteString("{")
	first := true
	for k, v := range params {
		if !first {
			b.WriteString(", ")
		}
		b.WriteString(`"`)
		b.WriteString(escapeJSONString(k))
		b.WriteString(`": `)
		b.WriteString(coerceQwenValue(v))
		first = false
	}
	b.WriteString("}")
	return b.String()
}

// escapeJSONString escapes a string for JSON
// coerceQwenValue coerces a parameter value string to JSON representation
func coerceQwenValue(v string) string {
	v = strings.TrimSpace(v)
	// Try to parse as JSON literal
	if v == "true" || v == "false" {
		return v
	}
	if v == "null" {
		return v
	}
	// Check if it's a number
	if isNumeric(v) {
		return v
	}
	// Default: string
	return `"` + escapeJSONString(v) + `"`
}

// ExtractStreaming implements Parser.
func (p *Qwen3XMLParser) ExtractStreaming(previousText, currentText, deltaText string) *Delta {
	if deltaText == "" {
		return nil
	}

	// Check if we're entering or inside a <tool_call> block
	if strings.Contains(currentText, "<tool_call>") {
		// Look for completed function blocks
		if matches := qwenFuncCallRe.FindAllStringSubmatch(currentText, -1); len(matches) > 0 {
			last := matches[len(matches)-1]
			name := strings.TrimSpace(last[1])
			body := strings.TrimSpace(last[2])

			// Check if this function block has been fully closed
			if strings.HasSuffix(strings.TrimSpace(currentText), "</function>") ||
				strings.HasSuffix(strings.TrimSpace(deltaText), "</function>") {
				tc := p.parseQwenFunctionBlockRaw(name, body, 0)
				if tc != nil {
					return &Delta{
						ToolCall: &DeltaToolCall{
							ID:        MakeToolCallID(),
							Index:     0,
							Name:      tc.Name,
							Arguments: tc.Arguments,
						},
					}
				}
			}

			// Partial arguments streaming
			if strings.Contains(deltaText, "<parameter=") {
				paramMatch := qwenParamRe.FindStringSubmatch(deltaText)
				if len(paramMatch) > 2 {
					paramName := strings.TrimSpace(paramMatch[1])
					paramValue := strings.TrimSpace(paramMatch[2])
					return &Delta{
						ToolCall: &DeltaToolCall{
							Index:     0,
							Name:      name,
							Arguments: `"` + escapeJSONString(paramName) + `": ` + coerceQwenValue(paramValue),
						},
					}
				}
			}
		}
	}

	// Not in tool call - stream content
	if deltaText != "" {
		return &Delta{Content: deltaText}
	}

	return nil
}
