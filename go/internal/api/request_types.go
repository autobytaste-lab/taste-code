package api

import "encoding/json"

// MessageRequest represents an LLM API request — equivalent to Rust's MessageRequest.
type MessageRequest struct {
	Model           string          `json:"model"`
	MaxTokens       uint32          `json:"max_tokens"`
	Messages        []InputMessage  `json:"messages"`
	System          *string         `json:"system,omitempty"`
	Tools           *[]ToolDef      `json:"tools,omitempty"`
	ToolChoice      *ToolChoice     `json:"tool_choice,omitempty"`
	Stream          bool            `json:"stream,omitempty"`
	Temperature     *float64        `json:"temperature,omitempty"`
	TopP            *float64        `json:"top_p,omitempty"`
	FrequencyPenalty *float64       `json:"frequency_penalty,omitempty"`
	PresencePenalty *float64        `json:"presence_penalty,omitempty"`
	Stop            *[]string       `json:"stop,omitempty"`
	ReasoningEffort *string         `json:"reasoning_effort,omitempty"`
}

// WithStreaming sets the stream flag to true.
func (r *MessageRequest) WithStreaming() *MessageRequest {
	r.Stream = true
	return r
}

// InputMessage represents a single message in the conversation — equivalent to Rust's InputMessage.
type InputMessage struct {
	Role    string              `json:"role"`
	Content []InputContentBlock `json:"content"`
}

// UserText creates a user message with a text content block.
func UserText(text string) InputMessage {
	return InputMessage{
		Role: "user",
		Content: []InputContentBlock{
			{Type: "text", Text: &text},
		},
	}
}

// UserToolResult creates a user message with a tool result content block.
func UserToolResult(toolUseID, content string, isError bool) InputMessage {
	return InputMessage{
		Role: "user",
		Content: []InputContentBlock{
			{
				Type:      "tool_result",
				ToolUseID: &toolUseID,
				ToolResult: &[]ToolResultContent{{Type: "text", Text: content}},
				IsError:   &isError,
			},
		},
	}
}

// InputContentBlock represents a content block in an input message.
// Discriminated by the "type" field, matching Rust's InputContentBlock enum.
type InputContentBlock struct {
	Type       string               `json:"type"`
	Text       *string              `json:"text,omitempty"`
	ID         *string              `json:"id,omitempty"`
	Name       *string              `json:"name,omitempty"`
	Input      *json.RawMessage     `json:"input,omitempty"`
	ToolUseID  *string              `json:"tool_use_id,omitempty"`
	ToolResult *[]ToolResultContent `json:"content,omitempty"`
	IsError    *bool                `json:"is_error,omitempty"`
}

// ToolResultContent represents content within a tool result block.
type ToolResultContent struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	Value *json.RawMessage `json:"value,omitempty"`
}

// ToolDef represents a tool definition — equivalent to Rust's ToolDefinition.
type ToolDef struct {
	Name         string          `json:"name"`
	Description  *string         `json:"description,omitempty"`
	InputSchema  json.RawMessage `json:"input_schema"`
}

// ToolChoice represents the tool choice strategy — equivalent to Rust's ToolChoice enum.
type ToolChoice struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
}

// MessageResponse represents an LLM API response — equivalent to Rust's MessageResponse.
type MessageResponse struct {
	ID           string               `json:"id"`
	Kind         string               `json:"type"`
	Role         string               `json:"role"`
	Content      []OutputContentBlock `json:"content"`
	Model        string               `json:"model"`
	StopReason   *string              `json:"stop_reason,omitempty"`
	StopSequence *string              `json:"stop_sequence,omitempty"`
	Usage        Usage                `json:"usage"`
	RequestID    *string              `json:"request_id,omitempty"`
}

// TotalTokens returns the total token count across all usage categories.
func (r *MessageResponse) TotalTokens() uint32 {
	return r.Usage.InputTokens + r.Usage.OutputTokens +
		r.Usage.CacheCreationInputTokens + r.Usage.CacheReadInputTokens
}

// Usage holds token usage information from LLM API responses.
// Equivalent to Rust's Usage struct.
type Usage struct {
	InputTokens            uint32 `json:"input_tokens"`
	CacheCreationInputTokens uint32 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens   uint32 `json:"cache_read_input_tokens"`
	OutputTokens           uint32 `json:"output_tokens"`
}

// TotalTokens returns the total token count across all usage categories.
func (u Usage) TotalTokens() uint32 {
	return u.InputTokens + u.OutputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
}

// OutputContentBlock represents a content block from the LLM response.
// Discriminated by the "type" field, matching Rust's OutputContentBlock enum.
type OutputContentBlock struct {
	Type     string          `json:"type"`
	Text     *string         `json:"text,omitempty"`
	ID       *string         `json:"id,omitempty"`
	Name     *string         `json:"name,omitempty"`
	Input    *json.RawMessage `json:"input,omitempty"`
	Thinking *string         `json:"thinking,omitempty"`
	Signature *string        `json:"signature,omitempty"`
	Data     *json.RawMessage `json:"data,omitempty"`
}
