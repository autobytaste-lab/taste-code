// ConversationMessage / MessageBlock: the canonical message format stored in sessions and sent to LLMs, supporting text blocks, tool_use blocks (with name/input), and tool_result blocks (with output/isError).
package types

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// MessageRole represents the speaker role in a conversation message.
type MessageRole string

const (
	MessageRoleSystem    MessageRole = "system"
	MessageRoleUser      MessageRole = "user"
	MessageRoleAssistant MessageRole = "assistant"
	MessageRoleTool      MessageRole = "tool"
)

// UnmarshalJSON implements custom JSON unmarshaling for MessageRole.
func (r *MessageRole) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	switch s {
	case "system", "user", "assistant", "tool":
		*r = MessageRole(s)
	default:
		return &json.UnmarshalTypeError{Value: s, Type: nil}
	}
	return nil
}

// MarshalJSON implements custom JSON marshaling for MessageRole.
func (r MessageRole) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(r))
}

// ContentBlock represents structured message content stored inside a Session.
type ContentBlock struct {
	Type string `json:"type"` // "text", "reasoning", "tool_use", "tool_result", "image", "file", "steer_prompt"
	// Text/reasoning/display-only block fields
	Text string `json:"text,omitempty"`
	// Attachment block fields
	Path      string `json:"path,omitempty"`
	MediaType string `json:"media_type,omitempty"`
	FileName  string `json:"file_name,omitempty"`
	// Web UI plugin attachment fields
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Version     string `json:"version,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Enabled     bool   `json:"enabled,omitempty"`
	// ToolUse block fields
	ToolUseID string `json:"tool_use_id,omitempty"`
	ToolName  string `json:"tool_name,omitempty"`
	ToolInput string `json:"input,omitempty"`
	// ToolResult block fields
	Output  string `json:"output,omitempty"`
	IsError bool   `json:"is_error,omitempty"`
}

// NewTextBlock creates a new text content block.
func NewTextBlock(text string) ContentBlock {
	return ContentBlock{Type: "text", Text: text}
}

// NewReasoningBlock creates a provider reasoning/thinking content block.
func NewReasoningBlock(text string) ContentBlock {
	return ContentBlock{Type: "reasoning", Text: text}
}

// NewSteerPromptBlock creates a display-only turn-scoped instruction block for Web UI history.
// API request builders intentionally ignore this block type so it is not replayed as user
// conversation content on future turns.
func NewSteerPromptBlock(text string) ContentBlock {
	return ContentBlock{Type: "steer_prompt", Text: strings.TrimSpace(text)}
}

// NewImageBlock creates a new image attachment block.
func NewImageBlock(path string) ContentBlock {
	path = strings.TrimSpace(path)
	return ContentBlock{Type: "image", Path: path, FileName: filepath.Base(path)}
}

// NewFileBlock creates a new file attachment block.
func NewFileBlock(path string) ContentBlock {
	path = strings.TrimSpace(path)
	return ContentBlock{Type: "file", Path: path, FileName: filepath.Base(path)}
}

// NewToolUseBlock creates a new tool use content block.
func NewToolUseBlock(id, name, input string) ContentBlock {
	return ContentBlock{Type: "tool_use", ToolUseID: id, ToolName: name, ToolInput: input}
}

// NewToolResultBlock creates a new tool result content block.
func NewToolResultBlock(toolUseID, toolName, output string, isError bool) ContentBlock {
	return ContentBlock{Type: "tool_result", ToolUseID: toolUseID, ToolName: toolName, Output: output, IsError: isError}
}

// ConversationMessage represents one conversation message with optional token-usage metadata.
type ConversationMessage struct {
	Role   MessageRole    `json:"role"`
	Blocks []ContentBlock `json:"blocks"`
	Usage  *TokenUsage    `json:"usage,omitempty"`
}

// NewUserText creates a new user text message.
func NewUserText(text string) ConversationMessage {
	blocks := parseUserTextBlocks(text)
	if len(blocks) == 0 {
		blocks = []ContentBlock{{Type: "text", Text: text}}
	}
	return ConversationMessage{
		Role:   MessageRoleUser,
		Blocks: blocks,
	}
}

// NewAssistant creates a new assistant message with the given blocks.
func NewAssistant(blocks []ContentBlock) ConversationMessage {
	return ConversationMessage{
		Role:   MessageRoleAssistant,
		Blocks: blocks,
	}
}

// NewAssistantWithUsage creates a new assistant message with usage metadata.
func NewAssistantWithUsage(blocks []ContentBlock, usage *TokenUsage) ConversationMessage {
	return ConversationMessage{
		Role:   MessageRoleAssistant,
		Blocks: blocks,
		Usage:  usage,
	}
}

// NewToolResult creates a new tool result message.
func NewToolResult(toolUseID, toolName, output string, isError bool) ConversationMessage {
	return NewToolResultWithImages(toolUseID, toolName, output, isError, nil)
}

// NewToolResultWithImages creates a tool result message followed by image asset blocks.
func NewToolResultWithImages(toolUseID, toolName, output string, isError bool, imagePaths []string) ConversationMessage {
	blocks := []ContentBlock{{
		Type: "tool_result", ToolUseID: toolUseID,
		ToolName: toolName, Output: output, IsError: isError,
	}}
	for _, path := range imagePaths {
		path = strings.TrimSpace(path)
		if path != "" {
			blocks = append(blocks, NewImageBlock(path))
		}
	}
	return ConversationMessage{
		Role:   MessageRoleTool,
		Blocks: blocks,
	}
}

// HasText returns true if any block is a text block.
func (m ConversationMessage) HasText() bool {
	for _, b := range m.Blocks {
		if b.Type == "text" {
			return true
		}
	}
	return false
}

// HasToolResult returns true if any block is a tool result block.
func (m ConversationMessage) HasToolResult() bool {
	for _, b := range m.Blocks {
		if b.Type == "tool_result" {
			return true
		}
	}
	return false
}

// NewSystem creates a new system message with the given blocks.
func NewSystem(blocks []ContentBlock) ConversationMessage {
	return ConversationMessage{
		Role:   MessageRoleSystem,
		Blocks: blocks,
	}
}

// TextContent returns the concatenated text from all text blocks.
func (m ConversationMessage) TextContent() string {
	var parts []string
	for _, b := range m.Blocks {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "")
}

// HasAttachment returns true when the message carries an image or file block.
func (m ConversationMessage) HasAttachment() bool {
	for _, b := range m.Blocks {
		if b.Type == "image" || b.Type == "file" {
			return true
		}
	}
	return false
}

// ToolUses returns all tool use blocks from this message.
func (m ConversationMessage) ToolUses() []ContentBlock {
	var uses []ContentBlock
	for _, b := range m.Blocks {
		if b.Type == "tool_use" {
			uses = append(uses, b)
		}
	}
	return uses
}

// ToolResults returns all tool result blocks from this message.
func (m ConversationMessage) ToolResults() []ContentBlock {
	var results []ContentBlock
	for _, b := range m.Blocks {
		if b.Type == "tool_result" {
			results = append(results, b)
		}
	}
	return results
}

// IsUser returns true if this message has the user role.
func (m ConversationMessage) IsUser() bool { return m.Role == MessageRoleUser }

// IsAssistant returns true if this message has the assistant role.
func (m ConversationMessage) IsAssistant() bool { return m.Role == MessageRoleAssistant }

// IsTool returns true if this message has the tool role.
func (m ConversationMessage) IsTool() bool { return m.Role == MessageRoleTool }

// parseUserTextBlocks implements the parse user text blocks operation.
func parseUserTextBlocks(text string) []ContentBlock {
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	attachments := make([]ContentBlock, 0)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(lower, "attached image:"):
			if path := strings.TrimSpace(trimmed[len("attached image:"):]); path != "" {
				attachments = append(attachments, NewImageBlock(path))
				continue
			}
		case strings.HasPrefix(lower, "attached file:"):
			if path := strings.TrimSpace(trimmed[len("attached file:"):]); path != "" {
				attachments = append(attachments, NewFileBlock(path))
				continue
			}
		}
		kept = append(kept, line)
	}
	body := strings.TrimSpace(strings.Join(kept, "\n"))
	blocks := make([]ContentBlock, 0, 1+len(attachments))
	if body != "" || len(attachments) == 0 {
		blocks = append(blocks, NewTextBlock(body))
	}
	blocks = append(blocks, attachments...)
	return blocks
}
