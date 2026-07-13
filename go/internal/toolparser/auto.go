// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolparser provides tool call extraction parsers.
package toolparser

import "strings"

func init() {
	Global.Register("auto", &AutoParser{})
}

// ---------------------------------------------------------------------------
// Auto-detection parser
//
// Attempts to detect the tool call format from the model output text and
// delegates to the appropriate parser. Analogous to vLLM's auto-detection
// logic and the taste-code extractAutoToolCalls function.
// ---------------------------------------------------------------------------

// AutoParser detects the tool call format automatically.
type AutoParser struct {
	tools []ToolDefinition
}

func (p *AutoParser) Name() string { return "auto" }

func (p *AutoParser) WithTools(tools []ToolDefinition) Parser {
	return &AutoParser{tools: tools}
}

// ExtractToolCalls implements Parser by trying multiple parsers.
func (p *AutoParser) ExtractToolCalls(modelOutput string) ExtractedToolCalls {
	text := StripThinkTags(modelOutput)

	// Try pi-qwen-tool-parser delimiter-wrapped XML format.
	if strings.Contains(text, QwenToolCallStartDelimiter) {
		qwenTool := &QwenToolParser{tools: p.tools}
		result := qwenTool.ExtractToolCalls(text)
		if len(result.ToolCalls) > 0 {
			return result
		}
	}

	// Try Hermes-style <tool_call> JSON format
	if strings.Contains(text, "<tool_call>") {
		hermes := &HermesParser{tools: p.tools}
		result := hermes.ExtractToolCalls(text)
		if len(result.ToolCalls) > 0 {
			return result
		}
	}

	// Try Qwen3 XML format
	if strings.Contains(text, "<tool_call>") && strings.Contains(text, "<function=") {
		qwen := &Qwen3XMLParser{tools: p.tools}
		result := qwen.ExtractToolCalls(text)
		if len(result.ToolCalls) > 0 {
			return result
		}
	}

	// Try DeepSeek V3/V3.1 format
	if strings.Contains(text, "<｜tool▁call▁begin｜>") || strings.Contains(text, "<⼯具调⽤开始>") {
		ds := &DeepSeekV3Parser{tools: p.tools}
		result := ds.ExtractToolCalls(text)
		if len(result.ToolCalls) > 0 {
			return result
		}
	}

	// Try Mistral [TOOL_CALLS] format
	if strings.Contains(text, "[TOOL_CALLS]") {
		mistral := &MistralParser{tools: p.tools}
		result := mistral.ExtractToolCalls(text)
		if len(result.ToolCalls) > 0 {
			return result
		}
	}

	// Try Pythonic format (function_name(arg1=val1, arg2=val2))
	if containsPythonicCall(text) {
		py := &PythonicParser{tools: p.tools}
		result := py.ExtractToolCalls(text)
		if len(result.ToolCalls) > 0 {
			return result
		}
	}

	// Fallback: try JSON array of tool calls
	if extracted := extractJSONArrayToolCalls(text); len(extracted) > 0 {
		return ExtractedToolCalls{
			ToolsCalled: true,
			ToolCalls:   extracted,
			Content:     extractContentBeforeFirstJSON(text),
		}
	}

	// Try JSON function call objects
	if extracted := parseJSONFunctionObjects(text); len(extracted) > 0 {
		return ExtractedToolCalls{
			ToolsCalled: true,
			ToolCalls:   extracted,
			Content:     extractContentBeforeFirstJSON(text),
		}
	}

	return ExtractedToolCalls{
		ToolsCalled: false,
		ToolCalls:   nil,
		Content:     text,
	}
}

// ExtractStreaming implements Parser.
func (p *AutoParser) ExtractStreaming(previousText, currentText, deltaText string) *Delta {
	return nil // Auto-detection for streaming is deferred to specific parsers
}
