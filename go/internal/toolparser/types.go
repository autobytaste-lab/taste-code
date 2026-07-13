// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolparser provides a pluggable framework for extracting tool calls
// from LLM output text, inspired by vLLM's tool_parsers architecture.
//
// Reference: https://github.com/vllm-project/vllm/tree/main/vllm/tool_parsers
//
// vLLM design adapted here:
//   - ToolParser   → Parser interface (extract_tool_calls / extract_tool_calls_streaming)
//   - ToolParserManager → Registry for lazy registration
//   - ExtractedToolCallInformation → ExtractedToolCalls result type
//   - DeltaMessage → Delta for streaming intermediate results
package toolparser

import "encoding/json"

// ---------------------------------------------------------------------------
// Core data types
// ---------------------------------------------------------------------------

// ToolCall represents a single extracted tool/function call.
type ToolCall struct {
	// ID is a unique identifier for this tool call (e.g. "call_abc123").
	ID string `json:"id"`
	// Name is the function/tool name.
	Name string `json:"name"`
	// Arguments is the raw JSON string of arguments.
	Arguments string `json:"arguments"`
	// Index is the position of this tool call in the response (for streaming).
	Index int `json:"index"`
}

// ExtractedToolCalls is the result of parsing model output for tool calls.
// Analogous to vLLM's ExtractedToolCallInformation.
type ExtractedToolCalls struct {
	// ToolsCalled indicates whether any tool calls were detected.
	ToolsCalled bool `json:"tools_called"`
	// ToolCalls is the list of extracted tool calls.
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	// Content is any non-tool-call text content from the response.
	Content string `json:"content,omitempty"`
}

// Delta represents a streaming delta message.
// Analogous to vLLM's DeltaMessage/DeltaToolCall.
type Delta struct {
	// Content is plain-text delta, if any.
	Content string `json:"content,omitempty"`
	// ToolCall is a partial tool call delta, if any.
	ToolCall *DeltaToolCall `json:"tool_call,omitempty"`
}

// DeltaToolCall holds a partially streamed tool call fragment.
// Analogous to vLLM's DeltaToolCall.
type DeltaToolCall struct {
	// ID is the tool call identifier (sent once on first delta).
	ID string `json:"id,omitempty"`
	// Index is the tool call position index.
	Index int `json:"index"`
	// Name is the function name (sent once on first delta).
	Name string `json:"name,omitempty"`
	// Arguments is the arguments delta string.
	Arguments string `json:"arguments,omitempty"`
}

// ---------------------------------------------------------------------------
// Parser interface (analogous to vLLM's ToolParser abstract class)
// ---------------------------------------------------------------------------

// Parser defines the interface for extracting tool calls from model output.
//
// Non-streaming usage:
//
//	result := parser.ExtractToolCalls(modelOutput)
//	for _, tc := range result.ToolCalls { ... }
//
// Streaming usage:
//
//	parser := someParser.WithTools(tools)
//	for each delta in stream:
//	    d := parser.ExtractStreaming(prevText, currText, deltaText)
//	    if d != nil { /* emit d to client */ }
type Parser interface {
	// ExtractToolCalls parses a complete model response string and returns
	// all detected tool calls along with any non-tool-call text content.
	// Analogous to vLLM's ToolParser.extract_tool_calls().
	ExtractToolCalls(modelOutput string) ExtractedToolCalls

	// ExtractStreaming processes an incremental text delta and returns a
	// Delta message if any tool call fragment can be emitted.
	// Returns nil when no output should be emitted yet.
	// Analogous to vLLM's ToolParser.extract_tool_calls_streaming().
	ExtractStreaming(previousText, currentText, deltaText string) *Delta

	// WithTools returns a new Parser configured with the given tool definitions.
	// Some parsers need tool schemas for type-aware parsing.
	WithTools(tools []ToolDefinition) Parser

	// Name returns the canonical name for this parser (e.g. "hermes", "qwen3-xml").
	Name() string
}

// ToolDefinition describes a tool available to the model.
// Analogous to vLLM's ChatCompletionToolsParam.
type ToolDefinition struct {
	// Type is the tool type (typically "function").
	Type string `json:"type"`
	// Function describes the callable function.
	Function FunctionDefinition `json:"function"`
}

// FunctionDefinition describes a callable function.
type FunctionDefinition struct {
	// Name is the function name.
	Name string `json:"name"`
	// Description is an optional human-readable description.
	Description string `json:"description,omitempty"`
	// Parameters is the JSON Schema for the function parameters.
	Parameters json.RawMessage `json:"parameters,omitempty"`
	// Strict indicates whether the model should generate strict JSON.
	Strict bool `json:"strict,omitempty"`
}

// ---------------------------------------------------------------------------
// Common utilities (analogous to vLLM's tool_parsers/utils.py)
// ---------------------------------------------------------------------------

// IsCompleteJSON checks whether s is a complete, valid JSON value.
func IsCompleteJSON(s string) bool {
	return json.Valid([]byte(s))
}

// FindCommonPrefix returns the common prefix shared by two strings.
// Used in streaming to avoid emitting partial JSON fragments prematurely.
// Analogous to vLLM's find_common_prefix().
func FindCommonPrefix(s1, s2 string) string {
	minLen := len(s1)
	if len(s2) < minLen {
		minLen = len(s2)
	}
	i := 0
	for i < minLen && s1[i] == s2[i] {
		i++
	}
	return s1[:i]
}

// FindCommonSuffix returns the common non-alphanumeric suffix shared by
// two strings. Used in streaming diff calculation.
// Analogous to vLLM's find_common_suffix().
func FindCommonSuffix(s1, s2 string) string {
	i, j := len(s1)-1, len(s2)-1
	for i >= 0 && j >= 0 && s1[i] == s2[j] && !isAlphanum(s1[i]) {
		i--
		j--
	}
	return s1[i+1:]
}

func isAlphanum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// ExtractIntermediateDiff extracts the new characters in curr that are not
// in old, accounting for shared prefix and suffix.
// Analogous to vLLM's extract_intermediate_diff().
func ExtractIntermediateDiff(curr, old string) string {
	suffix := FindCommonSuffix(curr, old)
	// Remove suffix from old
	oldTrimmed := reverse(reverse(old)[len(suffix):])
	prefix := FindCommonPrefix(curr, oldTrimmed)
	diff := curr
	if len(suffix) > 0 {
		diff = reverse(reverse(diff)[len(suffix):])
	}
	if len(prefix) > 0 {
		diff = diff[len(prefix):]
	}
	return diff
}

func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// PartialTagOverlap returns the length of the longest prefix of tag that
// matches a suffix of text. Used to avoid cutting partial XML/JSON tags.
// Analogous to vLLM's partial_tag_overlap().
func PartialTagOverlap(text, tag string) int {
	maxCheck := len(tag) - 1
	if maxCheck > len(text) {
		maxCheck = len(text)
	}
	for k := maxCheck; k > 0; k-- {
		if len(text) >= k && text[len(text)-k:] == tag[:k] {
			return k
		}
	}
	return 0
}

// StripThinkTags strips <think>...</think> blocks from model output.
// Many models include reasoning in think tags that should be removed
// before tool call extraction.
func StripThinkTags(text string) string {
	result := make([]byte, 0, len(text))
	depth := 0
	i := 0
	for i < len(text) {
		if i+6 < len(text) && text[i:i+7] == "<think>" {
			depth++
			i += 7
			continue
		}
		if depth > 0 && i+7 < len(text) && text[i:i+8] == "</think>" {
			depth--
			i += 8
			continue
		}
		if depth == 0 {
			result = append(result, text[i])
		}
		i++
	}
	return string(result)
}
