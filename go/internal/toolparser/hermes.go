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

func init() {
	Global.Register("hermes", &HermesParser{})
}

// ---------------------------------------------------------------------------
// Hermes-style XML tool call parser
//
// Handles the <tool_call>{...}</tool_call> JSON-in-XML format used by:
//   - Hermes 2 Pro
//   - Granite (IBM)
//   - GLM-4-5 / GLM-4-7 (Zhipu)
//   - Hunyuan-A13B (Tencent)
//   - Cohere Command R3
//
// Reference: vLLM Hermes2ProToolParser
//   vllm/tool_parsers/hermes_tool_parser.py
//
// Format:
//   <tool_call>{"name": "func_name", "arguments": {...}}</tool_call>
//   <tool_call>{"name": "func_name", "arguments": {...}}
//   (unclosed tag for streaming)
// ---------------------------------------------------------------------------

// HermesParser extracts tool calls from Hermes-style <tool_call> XML tags.
type HermesParser struct {
	tools []ToolDefinition
}

func (p *HermesParser) Name() string { return "hermes" }

func (p *HermesParser) WithTools(tools []ToolDefinition) Parser {
	return &HermesParser{tools: tools}
}

var (
	hermesToolCallRe  = regexp.MustCompile(`(?s)<tool_call>(.*?)</tool_call>`)
	hermesToolCallRe2 = regexp.MustCompile(`(?s)<tool_call>(.*)`)
)

// ExtractToolCalls implements Parser.
func (p *HermesParser) ExtractToolCalls(modelOutput string) ExtractedToolCalls {
	text := StripThinkTags(modelOutput)

	if !strings.Contains(text, "<tool_call>") {
		return ExtractedToolCalls{
			ToolsCalled: false,
			ToolCalls:   nil,
			Content:     text,
		}
	}

	// Find all complete <tool_call>...</tool_call> blocks
	matches := hermesToolCallRe.FindAllStringSubmatch(text, -1)
	// Also find any unclosed trailing <tool_call>... (streaming edge case)
	trailingMatches := hermesToolCallRe2.FindAllStringSubmatch(text, -1)

	var toolCalls []ToolCall
	seen := make(map[string]bool)

	for _, m := range matches {
		raw := strings.TrimSpace(m[1])
		tc := parseHermesJSONToolCall(raw, len(toolCalls))
		if tc != nil {
			key := tc.Name + ":" + tc.Arguments
			if !seen[key] {
				seen[key] = true
				tc.Index = len(toolCalls)
				tc.ID = MakeToolCallID()
				toolCalls = append(toolCalls, *tc)
			}
		}
	}

	// Process trailing (unclosed) match only if it's different from closed matches
	if len(trailingMatches) > len(matches) {
		for _, m := range trailingMatches[len(matches):] {
			raw := strings.TrimSpace(m[1])
			if raw == "" {
				continue
			}
			tc := parseHermesJSONToolCall(raw, len(toolCalls))
			if tc != nil {
				key := tc.Name + ":" + tc.Arguments
				if !seen[key] {
					seen[key] = true
					tc.Index = len(toolCalls)
					tc.ID = MakeToolCallID()
					toolCalls = append(toolCalls, *tc)
				}
			}
		}
	}

	// Determine content (text before first tool call)
	content := ""
	if idx := strings.Index(text, "<tool_call>"); idx >= 0 {
		content = strings.TrimSpace(text[:idx])
	} else {
		content = strings.TrimSpace(text)
	}

	return ExtractedToolCalls{
		ToolsCalled: len(toolCalls) > 0,
		ToolCalls:   toolCalls,
		Content:     content,
	}
}

// ExtractStreaming implements Parser.
func (p *HermesParser) ExtractStreaming(previousText, currentText, deltaText string) *Delta {
	if deltaText == "" {
		return nil
	}

	// Check if we're inside a tool call region
	if strings.Contains(currentText, "<tool_call>") {
		// Extract the JSON part after <tool_call>
		parts := strings.Split(currentText, "<tool_call>")
		lastPart := parts[len(parts)-1]

		// If there's a closing tag, we have a complete tool call
		if idx := strings.Index(lastPart, "</tool_call>"); idx >= 0 {
			jsonStr := strings.TrimSpace(lastPart[:idx])
			tc := parseHermesJSONToolCall(jsonStr, 0)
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

		// Streaming partial JSON arguments
		jsonStr := strings.TrimSpace(lastPart)
		// Remove closing tag if partially present
		jsonStr = strings.TrimSuffix(jsonStr, "</")
		jsonStr = strings.TrimSuffix(jsonStr, "</tool_call>")

		// Try to extract arguments delta
		return extractPartialHermesJSON(jsonStr, previousText)
	}

	// Not in a tool call - stream content
	if deltaText != "" {
		return &Delta{Content: deltaText}
	}

	return nil
}

// parseHermesJSONToolCall parses a JSON tool call object
// {"name": "...", "arguments": {...}}
func parseHermesJSONToolCall(raw string, index int) *ToolCall {
	raw = strings.TrimSpace(raw)

	// Try direct JSON parse
	var obj struct {
		Name        string          `json:"name"`
		Arguments   json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal([]byte(raw), &obj); err == nil && obj.Name != "" {
		argsStr := string(obj.Arguments)
		if argsStr == "" {
			argsStr = "{}"
		}
		return &ToolCall{
			Name:      obj.Name,
			Arguments: argsStr,
		}
	}

	// Try OpenAI-style function call format
	// {"function": {"name": "...", "arguments": "..."}}
	var wrapper struct {
		Function *struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	}
	if err := json.Unmarshal([]byte(raw), &wrapper); err == nil && wrapper.Function != nil {
		return &ToolCall{
			Name:      wrapper.Function.Name,
			Arguments: wrapper.Function.Arguments,
		}
	}

	return nil
}

// extractPartialHermesJSON handles streaming partial JSON extraction
func extractPartialHermesJSON(jsonStr, previousText string) *Delta {
	if jsonStr == "" {
		return nil
	}

	// Try partial name extraction
	if strings.Contains(jsonStr, `"name"`) {
		// Try to extract the name
		nameRe := regexp.MustCompile(`"name"\s*:\s*"([^"]*)"`)
		if m := nameRe.FindStringSubmatch(jsonStr); len(m) > 1 {
			name := m[1]

			// Check if arguments are starting
			argsIdx := strings.Index(jsonStr, `"arguments"`)
			if argsIdx < 0 {
				return &Delta{
					ToolCall: &DeltaToolCall{
						Index: 0,
						Name:  name,
					},
				}
			}

			// Extract arguments portion
			argsStart := argsIdx + len(`"arguments"`)
			argsPart := strings.TrimSpace(jsonStr[argsStart:])
			if strings.HasPrefix(argsPart, ":") {
				argsPart = strings.TrimSpace(argsPart[1:])
			}
			if strings.HasPrefix(argsPart, "{") {
				argsPart = argsPart[1:] // skip opening brace
				// Trim trailing junk
				if idx := strings.LastIndex(argsPart, "}"); idx >= 0 {
					argsPart = argsPart[:idx]
				}
				argsPart = strings.TrimSpace(argsPart)
				if argsPart != "" {
					return &Delta{
						ToolCall: &DeltaToolCall{
							Index:     0,
							Name:      name,
							Arguments: argsPart,
						},
					}
				}
			}
		}
	}

	return nil
}
