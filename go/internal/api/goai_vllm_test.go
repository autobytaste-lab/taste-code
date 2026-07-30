// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"github.com/zendev-sh/goai/provider"
)

func TestGoAIVLLMMessagesAppendsUserQueryAfterToolResult(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("Read README.md"),
		{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{{
				Type:      "tool_use",
				ToolUseID: "call_1",
				ToolName:  "read_file",
				ToolInput: `{"path":"README.md"}`,
			}},
		},
		{
			Role: types.MessageRoleTool,
			Blocks: []types.ContentBlock{{
				Type:      "tool_result",
				ToolUseID: "call_1",
				ToolName:  "read_file",
				Output:    "README contents",
			}},
		},
	}

	msgs, _ := goaiVLLMBuildMessagesAndSystem(messages, SendOptions{})
	got := msgs
	if len(got) != 4 {
		t.Fatalf("messages = %#v; want user, assistant, tool, continue user", got)
	}
	if got[3].Role != provider.RoleUser || len(got[3].Content) != 1 || got[3].Content[0].Text != "Continue." {
		t.Fatalf("last message = %#v; want synthetic Continue user query", got[3])
	}
}

func TestGoAIVLLMMessagesDoesNotAppendAfterUserOrAssistant(t *testing.T) {
	for _, tt := range []struct {
		name     string
		messages []types.ConversationMessage
	}{
		{
			name:     "user",
			messages: []types.ConversationMessage{types.NewUserText("hello")},
		},
		{
			name: "assistant",
			messages: []types.ConversationMessage{{
				Role:   types.MessageRoleAssistant,
				Blocks: []types.ContentBlock{{Type: "text", Text: "hello"}},
			}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			msgs, _ := goaiVLLMBuildMessagesAndSystem(tt.messages, SendOptions{})
			got := msgs
			if len(got) != 1 {
				t.Fatalf("messages = %#v; want no synthetic continuation", got)
			}
		})
	}
}

func TestGoAIVLLMGenerateParamsKeepsSystemOnlyAsLeadingMessage(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("before compaction"),
		{
			Role: types.MessageRoleSystem,
			Blocks: []types.ContentBlock{{
				Type: "text",
				Text: "compacted context summary",
			}},
		},
		types.NewUserText("active prompt"),
	}

	var client Client
	params, err := client.goaiVLLMGenerateParams(messages, SendOptions{
		SystemPrompt: "runtime instructions",
		MaxTokens:    32,
	})
	if err != nil {
		t.Fatalf("goaiVLLMGenerateParams returned error: %v", err)
	}
	if params.System != "" {
		t.Fatalf("params.System = %q, want empty to avoid duplicate late system message in goai/vLLM serialization", params.System)
	}
	if len(params.Messages) != 3 {
		t.Fatalf("params.Messages length = %d (%#v), want leading system plus two user messages", len(params.Messages), params.Messages)
	}
	if params.Messages[0].Role != provider.RoleSystem {
		t.Fatalf("first role = %q, want system", params.Messages[0].Role)
	}
	if got := params.Messages[0].Content[0].Text; got != "runtime instructions\n\ncompacted context summary" {
		t.Fatalf("leading system content = %q", got)
	}
	for i, msg := range params.Messages[1:] {
		if msg.Role == provider.RoleSystem {
			t.Fatalf("message %d is a non-leading system message: %#v", i+1, msg)
		}
	}
}

func TestForwardGoAIVLLMStreamConvertsCumulativeTextToDeltas(t *testing.T) {
	chunks := make(chan provider.StreamChunk, 5)
	out := make(chan types.AssistantEvent, 8)
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "Hello"}
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "Hello world"}
	chunks <- provider.StreamChunk{Type: provider.ChunkReasoning, Text: "Plan"}
	chunks <- provider.StreamChunk{Type: provider.ChunkReasoning, Text: "Plan carefully"}
	chunks <- provider.StreamChunk{Type: provider.ChunkFinish}
	close(chunks)

	var client Client
	client.forwardGoAIVLLMStream(context.Background(), chunks, out)

	var text, reasoning string
	var stopped bool
	for event := range out {
		switch event.Type {
		case types.EventTextDelta:
			text += event.TextDelta
		case types.EventReasoningDelta:
			reasoning += event.TextDelta
		case types.EventMessageStop:
			stopped = true
		}
	}
	if text != "Hello world" {
		t.Fatalf("forwarded text = %q, want %q", text, "Hello world")
	}
	if reasoning != "Plan carefully" {
		t.Fatalf("forwarded reasoning = %q, want %q", reasoning, "Plan carefully")
	}
	if !stopped {
		t.Fatalf("expected message stop event")
	}
}

func TestForwardGoAIVLLMStreamPreservesPlainTextDeltas(t *testing.T) {
	chunks := make(chan provider.StreamChunk, 3)
	out := make(chan types.AssistantEvent, 8)
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "go"}
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "go"}
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "pher"}
	close(chunks)

	var client Client
	client.forwardGoAIVLLMStream(context.Background(), chunks, out)

	var text string
	for event := range out {
		if event.Type == types.EventTextDelta {
			text += event.TextDelta
		}
	}
	if text != "gogopher" {
		t.Fatalf("forwarded text = %q, want %q", text, "gogopher")
	}
}

// TestForwardGoAIVLLMStreamDoesNotDuplicateMixedStream guards against the
// regression where the old mode-based heuristic locked into "delta" mode after
// the first two chunks and then forwarded a later cumulative snapshot verbatim,
// duplicating assistant text. True deltas followed by a cumulative snapshot
// must yield the assistant text exactly once, with no duplication.
func TestForwardGoAIVLLMStreamDoesNotDuplicateMixedStream(t *testing.T) {
	chunks := make(chan provider.StreamChunk, 3)
	out := make(chan types.AssistantEvent, 8)
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "Hello"}
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: " world"}
	chunks <- provider.StreamChunk{Type: provider.ChunkText, Text: "Hello world!"}
	close(chunks)

	var client Client
	client.forwardGoAIVLLMStream(context.Background(), chunks, out)

	var text string
	var deltas []string
	for event := range out {
		if event.Type == types.EventTextDelta {
			text += event.TextDelta
			deltas = append(deltas, event.TextDelta)
		}
	}
	if text != "Hello world!" {
		t.Fatalf("forwarded text = %q (deltas=%q), want %q", text, deltas, "Hello world!")
	}
}

func TestForwardGoAIVLLMStreamEmitsToolCallOnceForStartDeltaFinal(t *testing.T) {
	chunks := make(chan provider.StreamChunk, 5)
	out := make(chan types.AssistantEvent, 8)
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCallStreamStart, ToolCallID: "call_1", ToolName: "read_file"}
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCallDelta, ToolCallID: "call_1", ToolName: "read_file", ToolInput: `{"path":`}
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCallDelta, ToolCallID: "call_1", ToolName: "read_file", ToolInput: `"README.md"}`}
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCall, ToolCallID: "call_1", ToolName: "read_file", ToolInput: `{"path":"README.md"}`}
	chunks <- provider.StreamChunk{Type: provider.ChunkFinish}
	close(chunks)

	var client Client
	client.forwardGoAIVLLMStream(context.Background(), chunks, out)

	var toolUses []types.AssistantEvent
	var stopped bool
	for event := range out {
		switch event.Type {
		case types.EventToolUse:
			toolUses = append(toolUses, event)
		case types.EventMessageStop:
			stopped = true
		}
	}
	if len(toolUses) != 1 {
		t.Fatalf("got %d tool_use events, want 1: %#v", len(toolUses), toolUses)
	}
	toolUse := toolUses[0]
	if toolUse.ToolUseID != "call_1" || toolUse.ToolName != "read_file" || toolUse.ToolInput != `{"path":"README.md"}` {
		t.Fatalf("tool_use = %#v, want complete read_file call", toolUse)
	}
	if !stopped {
		t.Fatalf("expected message stop event")
	}
}

func TestForwardGoAIVLLMStreamFlushesBufferedToolDeltasWithoutFinal(t *testing.T) {
	chunks := make(chan provider.StreamChunk, 4)
	out := make(chan types.AssistantEvent, 8)
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCallStreamStart, ToolCallID: "call_1", ToolName: "bash"}
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCallDelta, ToolCallID: "call_1", ToolName: "bash", ToolInput: `{"command":`}
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCallDelta, ToolCallID: "call_1", ToolName: "bash", ToolInput: `"pwd"}`}
	chunks <- provider.StreamChunk{Type: provider.ChunkStepFinish, FinishReason: provider.FinishToolCalls}
	close(chunks)

	var client Client
	client.forwardGoAIVLLMStream(context.Background(), chunks, out)

	var toolUses []types.AssistantEvent
	var stopped bool
	for event := range out {
		switch event.Type {
		case types.EventToolUse:
			toolUses = append(toolUses, event)
		case types.EventMessageStop:
			stopped = true
		}
	}
	if len(toolUses) != 1 {
		t.Fatalf("got %d tool_use events, want 1: %#v", len(toolUses), toolUses)
	}
	toolUse := toolUses[0]
	if toolUse.ToolUseID != "call_1" || toolUse.ToolName != "bash" || toolUse.ToolInput != `{"command":"pwd"}` {
		t.Fatalf("tool_use = %#v, want complete bash call", toolUse)
	}
	if !stopped {
		t.Fatalf("expected message stop event after tool_calls step finish")
	}
}

func TestForwardGoAIVLLMStreamMergesNameBeforeIDToolCall(t *testing.T) {
	chunks := make(chan provider.StreamChunk, 4)
	out := make(chan types.AssistantEvent, 8)
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCallStreamStart, ToolName: "read_file"}
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCallDelta, ToolName: "read_file", ToolInput: `{"path":`}
	chunks <- provider.StreamChunk{Type: provider.ChunkToolCall, ToolCallID: "call_late", ToolName: "read_file", ToolInput: `{"path":"README.md"}`}
	chunks <- provider.StreamChunk{Type: provider.ChunkFinish}
	close(chunks)

	var client Client
	client.forwardGoAIVLLMStream(context.Background(), chunks, out)

	var toolUses []types.AssistantEvent
	for event := range out {
		if event.Type == types.EventToolUse {
			toolUses = append(toolUses, event)
		}
	}
	if len(toolUses) != 1 {
		t.Fatalf("got %d tool_use events, want 1: %#v", len(toolUses), toolUses)
	}
	toolUse := toolUses[0]
	if toolUse.ToolUseID != "call_late" || toolUse.ToolName != "read_file" || toolUse.ToolInput != `{"path":"README.md"}` {
		t.Fatalf("tool_use = %#v, want late-id read_file call", toolUse)
	}
}
