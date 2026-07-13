// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SSE event and delta structs parsed from LLM streaming responses: SSEEvent, ContentBlock, SSEDelta, SSEUsage with JSON field mappings matching Anthropic wire format.
package api

// SSEEvent represents a single event from an Anthropic SSE stream.
type SSEEvent struct {
	Type         string        `json:"type"`
	ID           string        `json:"id,omitempty"`
	ContentBlock *ContentBlock `json:"content_block,omitempty"`
	Delta        *SSEDelta     `json:"delta,omitempty"`
	Usage        *SSEUsage     `json:"usage,omitempty"`
}

// ContentBlock represents a content block from an Anthropic SSE event.
type ContentBlock struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Name  string `json:"name,omitempty"`
	Input any    `json:"input,omitempty"`
	Index int    `json:"index,omitempty"`
}

// SSEDelta represents a delta from an Anthropic SSE event.
type SSEDelta struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	PartialJSON string `json:"partial_json,omitempty"`
}

// SSEUsage represents token usage from an Anthropic SSE event.
type SSEUsage struct {
	InputTokens    uint32 `json:"input_tokens"`
	OutputTokens   uint32 `json:"output_tokens"`
	CacheReadInput uint32 `json:"cache_read_input_tokens"`
	CacheCreation  uint32 `json:"cache_creation_input_tokens"`
}
