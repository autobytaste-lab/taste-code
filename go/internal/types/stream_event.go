// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// StreamEvent: raw SSE events before type coercion into AssistantEvent, carrying provider-specific fields (delta text, tool input JSON, stop reason) parsed from LLM API responses.
package types

// StreamEvent represents a single event from an LLM streaming response.
// It is the Go equivalent of Rust's StreamEvent enum, supporting all
// Anthropic stream event types plus generic fallback for unknown events.
type StreamEvent struct {
	Type              EventType               `json:"type"`
	MessageStart      *MessageStartEvent      `json:"message_start,omitempty"`
	ContentBlockStart *ContentBlockStartEvent `json:"content_block_start,omitempty"`
	ContentBlockDelta *ContentBlockDeltaEvent `json:"content_block_delta,omitempty"`
	ContentBlockStop  *ContentBlockStopEvent  `json:"content_block_stop,omitempty"`
	MessageDelta      *MessageDeltaEvent      `json:"message_delta,omitempty"`
	MessageStop       *MessageStopEvent       `json:"message_stop,omitempty"`
	PromptProcessing  *PromptProcessingEvent  `json:"prompt_processing,omitempty"`
	Raw               string                  `json:"raw,omitempty"` // for unknown event types
}

// MessageStartEvent represents the start of a new assistant message in a stream.
type MessageStartEvent struct {
	Type         string   `json:"type"`
	ID           string   `json:"id"`
	Role         string   `json:"role"`
	Content      []string `json:"content"` // text content blocks as strings
	Model        string   `json:"model"`
	StopReason   *string  `json:"stop_reason,omitempty"`
	StopSequence *string  `json:"stop_sequence,omitempty"`
	Usage        Usage    `json:"usage"`
}

// ContentBlockStartEvent represents the start of a content block within an assistant message.
type ContentBlockStartEvent struct {
	Type         string             `json:"type"`
	Index        int                `json:"index"`
	ContentBlock OutputContentBlock `json:"content_block"`
}

// OutputContentBlock represents a single content block from the LLM response.
type OutputContentBlock struct {
	Type      string  `json:"type"`
	Text      string  `json:"text,omitempty"`
	Thinking  string  `json:"thinking,omitempty"`
	Signature *string `json:"signature,omitempty"`
	Name      string  `json:"name,omitempty"`
	Input     any     `json:"input,omitempty"`
	ID        string  `json:"id,omitempty"`
}

// ContentBlockDeltaEvent represents a delta update to an existing content block.
type ContentBlockDeltaEvent struct {
	Type  string            `json:"type"`
	Index int               `json:"index"`
	Delta ContentBlockDelta `json:"delta"`
}

// ContentBlockDelta holds the delta portion of a content_block_delta event.
type ContentBlockDelta struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	PartialJSON string `json:"partial_json,omitempty"`
	Thinking    string `json:"thinking,omitempty"`
	Signature   string `json:"signature,omitempty"`
}

// ContentBlockStopEvent represents the end of a content block.
type ContentBlockStopEvent struct {
	Type  string `json:"type"`
	Index int    `json:"index"`
}

// MessageDeltaEvent represents changes to message-level metadata (stop reason, usage).
type MessageDeltaEvent struct {
	Type  string       `json:"type"`
	Delta MessageDelta `json:"delta"`
	Usage Usage        `json:"usage"`
}

// MessageDelta holds the delta portion of a message_delta event.
type MessageDelta struct {
	StopReason   *string `json:"stop_reason,omitempty"`
	StopSequence *string `json:"stop_sequence,omitempty"`
}

// MessageStopEvent represents the end of an assistant message in a stream.
type MessageStopEvent struct {
	Type string `json:"type"`
}

// PromptProcessingEvent represents LM Studio prompt-processing lifecycle
// events emitted before response content begins.
type PromptProcessingEvent struct {
	Phase    PromptProcessingPhase `json:"phase"`
	Progress *float32              `json:"progress,omitempty"`
}

// PromptProcessingPhase identifies the lifecycle phase for a prompt-processing event.
type PromptProcessingPhase string

const (
	PromptProcessingStart    PromptProcessingPhase = "Start"
	PromptProcessingProgress PromptProcessingPhase = "Progress"
	PromptProcessingEnd      PromptProcessingPhase = "End"
)

// Usage holds token usage information from LLM API responses.
type Usage struct {
	InputTokens              uint32 `json:"input_tokens"`
	OutputTokens             uint32 `json:"output_tokens"`
	CacheCreationInputTokens uint32 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     uint32 `json:"cache_read_input_tokens"`
}

// Default returns a zero-value Usage (all fields are 0).
func (u Usage) Default() bool {
	return u.InputTokens == 0 && u.OutputTokens == 0 &&
		u.CacheCreationInputTokens == 0 && u.CacheReadInputTokens == 0
}

// GenericEvent is used as a fallback for unknown event types.
type GenericEvent struct {
	Type string                 `json:"type"`
	Raw  map[string]interface{} `json:"-"`
}
