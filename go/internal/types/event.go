// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// AssistantEvent: typed stream events (text delta, tool use, tool result, usage, stop reason, compaction) with IsText/IsToolUse helpers for runtime event dispatching during conversation turns.
package types

// AssistantEvent represents a streamed event emitted while processing a single assistant turn.
type AssistantEvent struct {
	Type EventType `json:"-"`
	// For TextDelta events
	TextDelta string `json:"text_delta,omitempty"`
	// For ToolUse events
	ToolUseID string `json:"tool_use_id,omitempty"`
	ToolName  string `json:"tool_name,omitempty"`
	ToolInput string `json:"tool_input,omitempty"`
	// For ToolResult events
	ToolOutput string   `json:"tool_output,omitempty"`
	IsError    bool     `json:"is_error,omitempty"`
	ImagePaths []string `json:"image_paths,omitempty"`
	// For Usage events
	Usage *TokenUsage `json:"usage,omitempty"`
	// For PromptCache events
	PromptCacheEvent *PromptCacheEvent `json:"prompt_cache_event,omitempty"`
	// For automatic compaction events
	AutoCompaction *AutoCompactionEvent `json:"auto_compaction,omitempty"`
	// Additional fields used by OpenAI-compatible provider
	RequestID  *string    `json:"request_id,omitempty"`
	StopReason string     `json:"stop_reason,omitempty"`
	TokenUsage TokenUsage `json:"token_usage,omitempty"`
}

// EventType identifies the kind of assistant event.
type EventType string

const (
	EventTextDelta            EventType = "text_delta"
	EventReasoningDelta       EventType = "reasoning_delta"
	EventToolUse              EventType = "tool_use"
	EventToolResult           EventType = "tool_result"
	EventUsage                EventType = "usage"
	EventPromptCache          EventType = "prompt_cache"
	EventMessageStop          EventType = "message_stop"
	EventPromptProcessingDone EventType = "prompt_processing_done"
	EventMessageStart         EventType = "message_start"
	EventMessageDelta         EventType = "message_delta"
	EventContentBlockStart    EventType = "content_block_start"
	EventContentBlockDelta    EventType = "content_block_delta"
	EventContentBlockStop     EventType = "content_block_stop"
	EventPromptProcessing     EventType = "prompt_processing"
	EventToolUseStop          EventType = "tool_use_stop"
	EventAutoCompaction       EventType = "auto_compaction"
)

// NewTextDeltaEvent creates a text delta event.
func NewTextDeltaEvent(text string) AssistantEvent {
	return AssistantEvent{Type: EventTextDelta, TextDelta: text}
}

// NewReasoningDeltaEvent creates a reasoning delta event.
func NewReasoningDeltaEvent(text string) AssistantEvent {
	return AssistantEvent{Type: EventReasoningDelta, TextDelta: text}
}

// NewToolUseEvent creates a tool use event.
func NewToolUseEvent(id, name, input string) AssistantEvent {
	return AssistantEvent{Type: EventToolUse, ToolUseID: id, ToolName: name, ToolInput: input}
}

// NewToolResultEvent creates a tool result event.
func NewToolResultEvent(id, name, output string, isError bool) AssistantEvent {
	return NewToolResultEventWithImages(id, name, output, isError, nil)
}

// NewToolResultEventWithImages creates a tool result event with image assets that can be displayed by clients.
func NewToolResultEventWithImages(id, name, output string, isError bool, imagePaths []string) AssistantEvent {
	return AssistantEvent{Type: EventToolResult, ToolUseID: id, ToolName: name, ToolOutput: output, IsError: isError, ImagePaths: imagePaths}
}

// NewUsageEvent creates a usage event.
func NewUsageEvent(u TokenUsage) AssistantEvent {
	return AssistantEvent{Type: EventUsage, Usage: &u}
}

// NewPromptCacheEvent creates a prompt cache telemetry event.
func NewPromptCacheEvent(event PromptCacheEvent) AssistantEvent {
	return AssistantEvent{Type: EventPromptCache, PromptCacheEvent: &event}
}

// NewAutoCompactionEvent creates an automatic compaction stream event.
func NewAutoCompactionEvent(event AutoCompactionEvent) AssistantEvent {
	return AssistantEvent{Type: EventAutoCompaction, AutoCompaction: &event}
}

// NewMessageStopEvent creates a message stop event.
func NewMessageStopEvent() AssistantEvent {
	return AssistantEvent{Type: EventMessageStop}
}

// NewMessageStartEvent creates a message start event.
func NewMessageStartEvent() AssistantEvent {
	return AssistantEvent{Type: EventMessageStart}
}

// NewMessageDeltaEvent creates a message delta event with stop reason and usage.
func NewMessageDeltaEvent(stopReason string, usage TokenUsage) AssistantEvent {
	return AssistantEvent{Type: EventMessageDelta, StopReason: stopReason, TokenUsage: usage}
}

// NewContentBlockStopEvent creates a content block stop event.
func NewContentBlockStopEvent(index uint32) AssistantEvent {
	_ = index // index is reserved for future use
	return AssistantEvent{Type: EventContentBlockStop}
}

// IsText returns true if this is a text delta event.
func (e AssistantEvent) IsText() bool { return e.Type == EventTextDelta }

// IsToolUse returns true if this is a tool use event.
func (e AssistantEvent) IsToolUse() bool { return e.Type == EventToolUse }

// IsStop returns true if this is a message stop event.
func (e AssistantEvent) IsStop() bool { return e.Type == EventMessageStop }

// PromptCacheEvent holds prompt-cache telemetry captured from the provider response stream.
type PromptCacheEvent struct {
	Unexpected              bool   `json:"unexpected"`
	Reason                  string `json:"reason"`
	PreviousCacheReadTokens uint32 `json:"previous_cache_read_input_tokens"`
	CurrentCacheReadTokens  uint32 `json:"current_cache_read_input_tokens"`
	TokenDrop               uint32 `json:"token_drop"`
}

// AutoCompactionEvent holds details about automatic session compaction applied during a turn.
type AutoCompactionEvent struct {
	RemovedMessageCount int     `json:"removed_message_count"`
	Reason              string  `json:"reason,omitempty"`
	TaskKind            string  `json:"task_kind,omitempty"`
	BackupPath          string  `json:"backup_path,omitempty"`
	BeforeTokens        int     `json:"before_tokens,omitempty"`
	AfterTokens         int     `json:"after_tokens,omitempty"`
	RequiredFreeTokens  int     `json:"required_free_tokens,omitempty"`
	AvailableFreeTokens int     `json:"available_free_tokens,omitempty"`
	Pressure            float64 `json:"pressure,omitempty"`
}

// TurnSummary summarizes one completed runtime turn.
type TurnSummary struct {
	AssistantMessages []ConversationMessage `json:"assistant_messages"`
	ToolResults       []ConversationMessage `json:"tool_results"`
	PromptCacheEvents []PromptCacheEvent    `json:"prompt_cache_events,omitempty"`
	Iterations        int                   `json:"iterations"`
	Usage             TokenUsage            `json:"usage"`
	AutoCompaction    *AutoCompactionEvent  `json:"auto_compaction,omitempty"`
}
