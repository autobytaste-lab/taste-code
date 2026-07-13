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
	Global.Register("deepseek-v3", &DeepSeekV3Parser{})
	Global.Register("deepseek-v31", &DeepSeekV3Parser{}) // v3.1 same format
}

// ---------------------------------------------------------------------------
// DeepSeek V3 / V3.1 tool call parser
//
// Handles DeepSeek's special-bracket tool call format.
//
// Reference: vLLM DeepSeekV31ToolParser
//   vllm/tool_parsers/deepseekv31_tool_parser.py
// ---------------------------------------------------------------------------

// DeepSeekV3Parser extracts tool calls from DeepSeek's special-bracket format.
type DeepSeekV3Parser struct {
	tools []ToolDefinition
}

func (p *DeepSeekV3Parser) Name() string { return "deepseek-v3" }

func (p *DeepSeekV3Parser) WithTools(tools []ToolDefinition) Parser {
	return &DeepSeekV3Parser{tools: tools}
}

// DeepSeek uses Unicode box-drawing bracket characters for V3.1:
//   <|tool_calls|begin|> ... <|tool_calls|end|>
// And Chinese fullwidth characters for V3.
// We use the ASCII-encoded equivalents: <|tool_call_begin|> etc.
// stored as string constants so the regex build is reliable.

var (
	deepSeekV31CallRe = regexp.MustCompile(`(?s)<\|tool_call_begin\|>(.*?)<\|tool_sep\|>\s*\x60\x60\x60(?:json)?\s*
(.*?)
\x60\x60\x60\s*<\|tool_call_end\|>`)
	deepSeekV3CallRe  = regexp.MustCompile(`(?s)<\|tool_v3_begin\|>(.*?)<\|param_sep\|>\s*\x60\x60\x60(?:json)?\s*
(.*?)
\x60\x60\x60\s*<\|tool_v3_end\|>`)
	deepSeekWrapperRe = regexp.MustCompile(`(?s)<\|tool_calls_begin\|>(.*?)<\|tool_calls_end\|>`)
)

// ExtractToolCalls implements Parser.
func (p *DeepSeekV3Parser) ExtractToolCalls(modelOutput string) ExtractedToolCalls {
	text := StripThinkTags(modelOutput)

	// Normalize Unicode bracket tokens to ASCII equivalents before matching
	normalized := normalizeDeepSeekText(text)

	var toolCalls []ToolCall
	matches := deepSeekV31CallRe.FindAllStringSubmatch(normalized, -1)
	if len(matches) == 0 {
		matches = deepSeekV3CallRe.FindAllStringSubmatch(normalized, -1)
	}
	if len(matches) == 0 {
		if wrapMatch := deepSeekWrapperRe.FindStringSubmatch(normalized); len(wrapMatch) > 0 {
			matches = deepSeekV31CallRe.FindAllStringSubmatch(wrapMatch[1], -1)
		}
	}

	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		name := strings.TrimSpace(m[1])
		args := strings.TrimSpace(m[2])
		if name != "" {
			toolCalls = append(toolCalls, ToolCall{
				ID:        MakeToolCallID(),
				Name:      name,
				Arguments: args,
				Index:     len(toolCalls),
			})
		}
	}

	// Determine content (text before first tool call marker)
	content := text
	markers := []string{"<|tool_calls_begin|>", "<|tool_v3_begin|>", "<|tool_call_begin|>"}
	for _, marker := range markers {
		if idx := strings.Index(normalized, marker); idx >= 0 {
			// Map back to original text position
			prefixLen := len([]rune(normalized[:idx]))
			if prefixLen < len(text) {
				content = strings.TrimSpace(text[:prefixLen])
			}
			break
		}
	}

	return ExtractedToolCalls{
		ToolsCalled: len(toolCalls) > 0,
		ToolCalls:   toolCalls,
		Content:     content,
	}
}

// ExtractStreaming implements Parser.
func (p *DeepSeekV3Parser) ExtractStreaming(previousText, currentText, deltaText string) *Delta {
	if deltaText == "" {
		return nil
	}

	normCurrent := normalizeDeepSeekText(currentText)
	normPrev := normalizeDeepSeekText(previousText)

	// Check for complete tool calls in current text
	matches := deepSeekV31CallRe.FindAllStringSubmatch(normCurrent, -1)
	if len(matches) == 0 {
		matches = deepSeekV3CallRe.FindAllStringSubmatch(normCurrent, -1)
	}

	if len(matches) > 0 {
		prevMatches := deepSeekV31CallRe.FindAllStringSubmatch(normPrev, -1)
		if len(prevMatches) == 0 {
			prevMatches = deepSeekV3CallRe.FindAllStringSubmatch(normPrev, -1)
		}

		if len(matches) > len(prevMatches) {
			newMatch := matches[len(matches)-1]
			if len(newMatch) >= 3 {
				name := strings.TrimSpace(newMatch[1])
				args := strings.TrimSpace(newMatch[2])
				if name != "" {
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
		}

		if strings.Contains(deltaText, "<|tool_sep|>") {
			parts := strings.SplitN(deltaText, "<|tool_sep|>", 2)
			name := strings.TrimSpace(parts[0])
			if name != "" {
				return &Delta{
					ToolCall: &DeltaToolCall{
						Index: len(matches) - 1,
						Name:  name,
					},
				}
			}
		}
	}

	// Clean control tokens from content
	cleanDelta := deltaText
	for _, tok := range []string{"<|tool_calls_begin|>", "<|tool_calls_end|>", "<|tool_call_begin|>", "<|tool_call_end|>", "<|tool_sep|>"} {
		cleanDelta = strings.ReplaceAll(cleanDelta, tok, "")
	}
	cleanDelta = strings.TrimSpace(cleanDelta)

	if cleanDelta != "" {
		return &Delta{Content: cleanDelta}
	}

	return nil
}

// normalizeDeepSeekText maps the various Unicode brackets to simple ASCII tokens.
func normalizeDeepSeekText(text string) string {
	// V3.1 Unicode box-drawing brackets
	replacer := strings.NewReplacer(
		"\u2502tool\u258Ccalls\u258Cbegin\u2502", "<|tool_calls_begin|>",
		"\u2502tool\u258Ccalls\u258Cend\u2502", "<|tool_calls_end|>",
		"\u2502tool\u258Ccall\u258Cbegin\u2502", "<|tool_call_begin|>",
		"\u2502tool\u258Ccall\u258Cend\u2502", "<|tool_call_end|>",
		"\u2502tool\u258Csep\u2502", "<|tool_sep|>",
	)
	text = replacer.Replace(text)

	// V3 Chinese fullwidth brackets
	text = strings.ReplaceAll(text, "\u5de5\u5177\u8c03\u7528\u5f00\u59cb", "<|tool_v3_begin|>")
	text = strings.ReplaceAll(text, "\u5de5\u5177\u8c03\u7528\u7ed3\u675f", "<|tool_v3_end|>")
	text = strings.ReplaceAll(text, "|parameter_sep|", "<|param_sep|>")

	return text
}
