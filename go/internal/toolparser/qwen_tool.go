// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolparser provides tool call extraction parsers.
package toolparser

import (
	"encoding/json"
	"regexp"
	"strings"
)

const (
	QwenToolCallStartDelimiter = "🔧TOOL_CALL_START_9f8e7d6c5b4a3210"
	QwenToolCallEndDelimiter   = "🔚TOOL_CALL_END_0123456789abcdef"
)

func init() {
	Global.Register("qwen-tool-parser", &QwenToolParser{})
}

// QwenToolParser extracts the delimiter-wrapped XML format used by
// github.com/cmcconomy/pi-qwen-tool-parser. The format is:
//
//	🔧TOOL_CALL_START_9f8e7d6c5b4a3210<function_name>name</function_name><parameters>{...}</parameters>🔚TOOL_CALL_END_0123456789abcdef
//
// The <parameters> tag is optional and contains a JSON object when present.
type QwenToolParser struct {
	tools []ToolDefinition
}

func (p *QwenToolParser) Name() string { return "qwen-tool-parser" }

func (p *QwenToolParser) WithTools(tools []ToolDefinition) Parser {
	return &QwenToolParser{tools: tools}
}

var (
	qwenToolDelimitedBlockRe = regexp.MustCompile(regexp.QuoteMeta(QwenToolCallStartDelimiter) + `(?s:(.*?))` + regexp.QuoteMeta(QwenToolCallEndDelimiter))
	qwenToolFunctionNameRe   = regexp.MustCompile(`(?is)<function_name>\s*([^<]+?)\s*</function_name>`)
	qwenToolParametersRe     = regexp.MustCompile(`(?is)<parameters>\s*(.*?)\s*</parameters>`)
)

func (p *QwenToolParser) ExtractToolCalls(modelOutput string) ExtractedToolCalls {
	text := StripThinkTags(modelOutput)
	matches := qwenToolDelimitedBlockRe.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return ExtractedToolCalls{ToolsCalled: false, Content: text}
	}

	toolCalls := make([]ToolCall, 0, len(matches))
	var content strings.Builder
	lastEnd := 0
	for _, loc := range matches {
		if loc[0] > lastEnd {
			content.WriteString(text[lastEnd:loc[0]])
		}
		block := text[loc[2]:loc[3]]
		if tc := p.parseBlock(block, len(toolCalls)); tc != nil {
			toolCalls = append(toolCalls, *tc)
		}
		lastEnd = loc[1]
	}
	if lastEnd < len(text) {
		content.WriteString(text[lastEnd:])
	}

	return ExtractedToolCalls{
		ToolsCalled: len(toolCalls) > 0,
		ToolCalls:   toolCalls,
		Content:     strings.TrimSpace(content.String()),
	}
}

func (p *QwenToolParser) parseBlock(block string, index int) *ToolCall {
	nameMatch := qwenToolFunctionNameRe.FindStringSubmatch(block)
	if len(nameMatch) < 2 {
		return nil
	}
	name := strings.TrimSpace(nameMatch[1])
	if name == "" {
		return nil
	}

	args := "{}"
	if paramsMatch := qwenToolParametersRe.FindStringSubmatch(block); len(paramsMatch) >= 2 {
		params := strings.TrimSpace(paramsMatch[1])
		if params != "" {
			if json.Valid([]byte(params)) {
				args = params
			} else {
				// Match the referenced implementation's forgiving behavior:
				// malformed parameters should not prevent detecting the tool call.
				args = "{}"
			}
		}
	}

	return &ToolCall{
		ID:        MakeToolCallID(),
		Name:      name,
		Arguments: args,
		Index:     index,
	}
}

func (p *QwenToolParser) ExtractStreaming(previousText, currentText, deltaText string) *Delta {
	if deltaText == "" {
		return nil
	}
	// Suppress partial delimiter-wrapped XML while streaming; final extraction
	// happens from the accumulated text at stream end.
	if strings.Contains(currentText, QwenToolCallStartDelimiter) {
		if strings.Contains(currentText, QwenToolCallEndDelimiter) {
			result := p.ExtractToolCalls(currentText)
			if len(result.ToolCalls) > 0 {
				last := result.ToolCalls[len(result.ToolCalls)-1]
				return &Delta{ToolCall: &DeltaToolCall{ID: last.ID, Index: last.Index, Name: last.Name, Arguments: last.Arguments}}
			}
		}
		return nil
	}
	return &Delta{Content: deltaText}
}
