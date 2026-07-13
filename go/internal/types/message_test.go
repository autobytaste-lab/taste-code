// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package types

import (
	"encoding/json"
	"testing"
)

// TestMessageRole_MarshalUnmarshal verifies the behavior covered by message role marshal unmarshal.
func TestMessageRole_MarshalUnmarshal(t *testing.T) {
	roles := []MessageRole{
		MessageRoleSystem, MessageRoleUser,
		MessageRoleAssistant, MessageRoleTool,
	}
	for _, role := range roles {
		data, err := json.Marshal(role)
		if err != nil {
			t.Fatalf("marshal %q: %v", role, err)
		}
		var decoded MessageRole
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal %q: %v", string(data), err)
		}
		if decoded != role {
			t.Errorf("round-trip failed: %q -> %q", role, decoded)
		}
	}
}

// TestMessageRole_InvalidUnmarshal verifies the behavior covered by message role invalid unmarshal.
func TestMessageRole_InvalidUnmarshal(t *testing.T) {
	var r MessageRole
	err := json.Unmarshal([]byte(`"invalid_role"`), &r)
	if err == nil {
		t.Error("expected error for invalid role")
	}
}

// TestNewTextBlock verifies the behavior covered by new text block.
func TestNewTextBlock(t *testing.T) {
	b := NewTextBlock("hello")
	if b.Type != "text" || b.Text != "hello" {
		t.Errorf("unexpected block: %+v", b)
	}
}

// TestNewToolUseBlock verifies the behavior covered by new tool use block.
func TestNewToolUseBlock(t *testing.T) {
	b := NewToolUseBlock("t-1", "bash", "ls -la")
	if b.Type != "tool_use" || b.ToolName != "bash" || b.ToolInput != "ls -la" {
		t.Errorf("unexpected block: %+v", b)
	}
}

// TestNewToolResultBlock verifies the behavior covered by new tool result block.
func TestNewToolResultBlock(t *testing.T) {
	b := NewToolResultBlock("t-1", "bash", "output", false)
	if b.Type != "tool_result" || b.Output != "output" || b.IsError {
		t.Errorf("unexpected block: %+v", b)
	}

	bErr := NewToolResultBlock("t-2", "bash", "error", true)
	if !bErr.IsError {
		t.Error("expected IsError=true")
	}
}

// TestNewUserText verifies the behavior covered by new user text.
func TestNewUserText(t *testing.T) {
	msg := NewUserText("hello world")
	if msg.Role != MessageRoleUser || len(msg.Blocks) != 1 {
		t.Errorf("unexpected message: %+v", msg)
	}
	if !msg.IsUser() {
		t.Error("IsUser should be true")
	}
}

// TestNewUserTextParsesAttachments verifies the behavior covered by new user text parses attachments.
func TestNewUserTextParsesAttachments(t *testing.T) {
	msg := NewUserText("describe this\n\nAttached image: /tmp/screen.png\nAttached file: notes.pdf")
	if msg.Role != MessageRoleUser || len(msg.Blocks) != 3 {
		t.Fatalf("unexpected message: %+v", msg)
	}
	if msg.Blocks[0].Type != "text" || msg.Blocks[0].Text != "describe this" {
		t.Fatalf("text block = %+v", msg.Blocks[0])
	}
	if msg.Blocks[1].Type != "image" || msg.Blocks[1].Path != "/tmp/screen.png" || msg.Blocks[1].FileName != "screen.png" {
		t.Fatalf("image block = %+v", msg.Blocks[1])
	}
	if msg.Blocks[2].Type != "file" || msg.Blocks[2].Path != "notes.pdf" || msg.Blocks[2].FileName != "notes.pdf" {
		t.Fatalf("file block = %+v", msg.Blocks[2])
	}
	if !msg.HasAttachment() {
		t.Fatal("expected attachment")
	}
}

// TestNewAssistant verifies the behavior covered by new assistant.
func TestNewAssistant(t *testing.T) {
	blocks := []ContentBlock{{Type: "text", Text: "hi"}}
	msg := NewAssistant(blocks)
	if msg.Role != MessageRoleAssistant || !msg.IsAssistant() {
		t.Errorf("unexpected message: %+v", msg)
	}
}

// TestNewAssistantWithUsage verifies the behavior covered by new assistant with usage.
func TestNewAssistantWithUsage(t *testing.T) {
	usage := &TokenUsage{InputTokens: 10, OutputTokens: 5}
	msg := NewAssistantWithUsage(nil, usage)
	if msg.Usage == nil || msg.Usage.InputTokens != 10 {
		t.Errorf("unexpected message: %+v", msg)
	}
}

// TestNewToolResult verifies the behavior covered by new tool result.
func TestNewToolResult(t *testing.T) {
	msg := NewToolResult("t-1", "bash", "output", false)
	if !msg.IsTool() || len(msg.Blocks) != 1 {
		t.Errorf("unexpected message: %+v", msg)
	}
}

// TestConversationMessage_HasText verifies the behavior covered by conversation message has text.
func TestConversationMessage_HasText(t *testing.T) {
	msg := NewUserText("hello")
	if !msg.HasText() {
		t.Error("HasText should be true for text block")
	}

	noTextMsg := ConversationMessage{Role: MessageRoleTool, Blocks: []ContentBlock{{Type: "tool_result"}}}
	if noTextMsg.HasText() {
		t.Error("HasText should be false when no text blocks")
	}
}

// TestConversationMessage_TextContent verifies the behavior covered by conversation message
// text content.
func TestConversationMessage_TextContent(t *testing.T) {
	msg := ConversationMessage{
		Role: MessageRoleAssistant,
		Blocks: []ContentBlock{
			{Type: "text", Text: "hello "},
			{Type: "tool_use"},
			{Type: "text", Text: "world"},
		},
	}
	if msg.TextContent() != "hello world" {
		t.Errorf("expected 'hello world', got %q", msg.TextContent())
	}
}

// TestConversationMessage_ToolUses verifies the behavior covered by conversation message tool uses.
func TestConversationMessage_ToolUses(t *testing.T) {
	msg := ConversationMessage{
		Blocks: []ContentBlock{
			{Type: "text", Text: "hi"},
			{Type: "tool_use", ToolName: "bash"},
			{Type: "tool_use", ToolName: "read_file"},
		},
	}
	uses := msg.ToolUses()
	if len(uses) != 2 {
		t.Errorf("expected 2 tool uses, got %d", len(uses))
	}
	if uses[0].ToolName != "bash" || uses[1].ToolName != "read_file" {
		t.Errorf("unexpected tool names: %+v", uses)
	}
}

// TestConversationMessage_ToolResults verifies the behavior covered by conversation message
// tool results.
func TestConversationMessage_ToolResults(t *testing.T) {
	msg := ConversationMessage{
		Blocks: []ContentBlock{
			{Type: "tool_result", Output: "ok"},
			{Type: "text", Text: "hi"},
			{Type: "tool_result", Output: "error", IsError: true},
		},
	}
	results := msg.ToolResults()
	if len(results) != 2 {
		t.Errorf("expected 2 tool results, got %d", len(results))
	}
	if !results[1].IsError {
		t.Error("second result should be error")
	}
}

// TestConversationMessage_RoleChecks verifies the behavior covered by conversation message
// role checks.
func TestConversationMessage_RoleChecks(t *testing.T) {
	userMsg := NewUserText("hi")
	if !userMsg.IsUser() || userMsg.IsAssistant() || userMsg.IsTool() {
		t.Error("role checks failed for user message")
	}

	assistantMsg := NewAssistant(nil)
	if assistantMsg.IsUser() || !assistantMsg.IsAssistant() || assistantMsg.IsTool() {
		t.Error("role checks failed for assistant message")
	}

	toolMsg := NewToolResult("t-1", "bash", "out", false)
	if toolMsg.IsUser() || toolMsg.IsAssistant() || !toolMsg.IsTool() {
		t.Error("role checks failed for tool message")
	}
}

// TestConversationMessage_JSONRoundTrip verifies the behavior covered by conversation message
// json round trip.
func TestConversationMessage_JSONRoundTrip(t *testing.T) {
	msg := NewUserText("hello world")
	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded ConversationMessage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Role != MessageRoleUser || len(decoded.Blocks) != 1 {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}

// TestConversationMessage_JSONRoundTrip_WithUsage verifies the behavior covered by
// conversation message json round trip with usage.
func TestConversationMessage_JSONRoundTrip_WithUsage(t *testing.T) {
	usage := &TokenUsage{InputTokens: 100, OutputTokens: 50, TotalTokens: 150}
	msg := NewAssistantWithUsage([]ContentBlock{{Type: "text", Text: "response"}}, usage)
	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded ConversationMessage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Usage == nil || decoded.Usage.InputTokens != 100 {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}

// TestConversationMessage_EmptyBlocks verifies the behavior covered by conversation message
// empty blocks.
func TestConversationMessage_EmptyBlocks(t *testing.T) {
	msg := ConversationMessage{Role: MessageRoleUser, Blocks: []ContentBlock{}}
	if msg.HasText() || len(msg.TextContent()) > 0 || len(msg.ToolUses()) != 0 || len(msg.ToolResults()) != 0 {
		t.Error("empty blocks should return empty results")
	}
}

// TestConversationMessage_MixedBlocks verifies the behavior covered by conversation message
// mixed blocks.
func TestConversationMessage_MixedBlocks(t *testing.T) {
	msg := ConversationMessage{
		Role: MessageRoleAssistant,
		Blocks: []ContentBlock{
			{Type: "text", Text: "Let me check"},
			{Type: "tool_use", ToolUseID: "t1", ToolName: "bash", ToolInput: `{"cmd":"ls"}`},
			{Type: "text", Text: "Done"},
		},
	}

	if !msg.HasText() {
		t.Error("should have text")
	}
	if msg.TextContent() != "Let me checkDone" {
		t.Errorf("unexpected text content: %q", msg.TextContent())
	}
	if len(msg.ToolUses()) != 1 || msg.ToolUses()[0].ToolName != "bash" {
		t.Error("should have 1 tool use")
	}
}

// TestNewToolResultWithImagesAddsImageBlocks verifies the behavior covered by new tool result
// with images adds image blocks.
func TestNewToolResultWithImagesAddsImageBlocks(t *testing.T) {
	msg := NewToolResultWithImages("toolu_1", "macos_vm_service_screenshot", `{"success":true}`, false, []string{"/tmp/shot.png", " "})
	if msg.Role != MessageRoleTool {
		t.Fatalf("role = %q, want tool", msg.Role)
	}
	if len(msg.Blocks) != 2 {
		t.Fatalf("blocks = %d, want 2", len(msg.Blocks))
	}
	if msg.Blocks[0].Type != "tool_result" {
		t.Fatalf("first block type = %q, want tool_result", msg.Blocks[0].Type)
	}
	if msg.Blocks[1].Type != "image" || msg.Blocks[1].Path != "/tmp/shot.png" {
		t.Fatalf("image block = %#v, want /tmp/shot.png image", msg.Blocks[1])
	}
}
