// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Assistant stream assembly and basic tool-execution tests.
package runtime

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestBuildAssistantMessagePersistsReasoningBlock(t *testing.T) {
	events := make(chan types.AssistantEvent, 5)
	events <- types.NewMessageStartEvent()
	events <- types.NewReasoningDeltaEvent("think ")
	events <- types.NewReasoningDeltaEvent("carefully")
	events <- types.NewTextDeltaEvent("final")
	events <- types.NewMessageStopEvent()
	close(events)

	runtime := &ConversationRuntime{}
	message, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err != nil {
		t.Fatalf("build assistant message: %v", err)
	}
	if len(message.Blocks) != 2 {
		t.Fatalf("blocks = %#v, want reasoning and text", message.Blocks)
	}
	if message.Blocks[0].Type != "reasoning" || message.Blocks[0].Text != "think carefully" {
		t.Fatalf("reasoning block = %#v", message.Blocks[0])
	}
	if message.Blocks[1].Type != "text" || message.Blocks[1].Text != "final" {
		t.Fatalf("text block = %#v", message.Blocks[1])
	}
}

func TestBuildAssistantMessageStreamsToolPlaceholderInOrder(t *testing.T) {
	events := make(chan types.AssistantEvent, 8)
	events <- types.NewMessageStartEvent()
	events <- types.NewReasoningDeltaEvent("thinking")
	events <- types.NewTextDeltaEvent("I will inspect.")
	events <- types.NewToolUseEvent("toolu_1", "read_file", `{"path":"README.md"}`)
	events <- types.NewTextDeltaEvent("Then I will summarize.")
	events <- types.NewMessageStopEvent()
	close(events)

	runtime := &ConversationRuntime{}
	var streamed []types.AssistantEvent
	message, _, _, err := runtime.buildAssistantMessage(events, func(event types.AssistantEvent) {
		switch event.Type {
		case types.EventReasoningDelta, types.EventTextDelta, types.EventToolUse:
			streamed = append(streamed, event)
		}
	})
	if err != nil {
		t.Fatalf("build assistant message: %v", err)
	}
	var gotOrder []types.EventType
	for _, event := range streamed {
		gotOrder = append(gotOrder, event.Type)
	}
	wantOrder := []types.EventType{
		types.EventReasoningDelta,
		types.EventTextDelta,
		types.EventToolUse,
		types.EventTextDelta,
	}
	if !reflect.DeepEqual(gotOrder, wantOrder) {
		t.Fatalf("stream order = %#v, want %#v", gotOrder, wantOrder)
	}
	if len(message.Blocks) != 4 {
		t.Fatalf("blocks = %#v, want reasoning/text/tool/text", message.Blocks)
	}
	if message.Blocks[0].Type != "reasoning" ||
		message.Blocks[1].Type != "text" ||
		message.Blocks[2].Type != "tool_use" ||
		message.Blocks[3].Type != "text" {
		t.Fatalf("block order = %#v, want reasoning/text/tool/text", message.Blocks)
	}
}

func TestBuildAssistantMessageDeduplicatesSameToolInputAcrossIDs(t *testing.T) {
	events := make(chan types.AssistantEvent, 5)
	events <- types.NewMessageStartEvent()
	events <- types.NewTextDeltaEvent("Checking status.")
	events <- types.NewToolUseEvent("call_status_a", "bash", `{"command":"git status --short"}`)
	events <- types.NewToolUseEvent("call_status_b", "bash", `{"command":"git status --short"}`)
	events <- types.NewMessageStopEvent()
	close(events)

	runtime := &ConversationRuntime{}
	message, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err != nil {
		t.Fatalf("build assistant message: %v", err)
	}
	toolUses := message.ToolUses()
	if len(toolUses) != 1 {
		t.Fatalf("tool uses = %#v; want one deduplicated tool call", toolUses)
	}
	if toolUses[0].ToolUseID != "call_status_a" || toolUses[0].ToolName != "bash" || toolUses[0].ToolInput != `{"command":"git status --short"}` {
		t.Fatalf("tool use = %+v; want first status call retained", toolUses[0])
	}
}

func TestBuildAssistantMessageTreatsTerminalUnexpectedEOFErrorAsCleanEndAfterContent(t *testing.T) {
	events := make(chan types.AssistantEvent, 4)
	events <- types.NewMessageStartEvent()
	events <- types.NewTextDeltaEvent("hello from vllm")
	events <- types.AssistantEvent{Type: "error", TextDelta: "stream error: unexpected EOF"}
	close(events)

	runtime := &ConversationRuntime{}
	message, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err != nil {
		t.Fatalf("build assistant message: %v", err)
	}
	if got := message.TextContent(); got != "hello from vllm" {
		t.Fatalf("text = %q, want streamed content", got)
	}
}

func TestBuildAssistantMessageTreatsTerminalEOFVariantsAsCleanEndAfterContent(t *testing.T) {
	for _, eofText := range []string{
		"stream error: EOF",
		"stream error: unexpected EOF while reading response body",
	} {
		t.Run(eofText, func(t *testing.T) {
			events := make(chan types.AssistantEvent, 4)
			events <- types.NewMessageStartEvent()
			events <- types.NewTextDeltaEvent("partial vllm content")
			events <- types.AssistantEvent{Type: "error", TextDelta: eofText}
			close(events)

			runtime := &ConversationRuntime{}
			message, _, _, err := runtime.buildAssistantMessage(events, nil)
			if err != nil {
				t.Fatalf("build assistant message: %v", err)
			}
			if got := message.TextContent(); got != "partial vllm content" {
				t.Fatalf("text = %q, want streamed content", got)
			}
		})
	}
}

func TestBuildAssistantMessageKeepsUnexpectedEOFFatalWithoutContent(t *testing.T) {
	events := make(chan types.AssistantEvent, 2)
	events <- types.NewMessageStartEvent()
	events <- types.AssistantEvent{Type: "error", TextDelta: "stream error: unexpected EOF"}
	close(events)

	runtime := &ConversationRuntime{}
	_, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err == nil {
		t.Fatal("buildAssistantMessage returned nil error, want EOF fatal without content")
	}
	if !strings.Contains(err.Error(), "unexpected EOF") {
		t.Fatalf("error = %v, want unexpected EOF", err)
	}
}

func TestBuildAssistantMessageKeepsNonEOFStreamErrorFatalAfterContent(t *testing.T) {
	events := make(chan types.AssistantEvent, 4)
	events <- types.NewMessageStartEvent()
	events <- types.NewTextDeltaEvent("partial")
	events <- types.AssistantEvent{Type: "error", TextDelta: "provider stream error: rate limited"}
	close(events)

	runtime := &ConversationRuntime{}
	_, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err == nil {
		t.Fatal("buildAssistantMessage returned nil error, want non-EOF stream error")
	}
	if !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("error = %v, want rate limited", err)
	}
}

func TestExecuteToolUsesEmitsToolUseBeforeToolResult(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "example.txt"), []byte("evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	rt := &ConversationRuntime{
		session:      session.New(),
		toolExecutor: NewToolExecutor(tmp),
	}

	var events []types.AssistantEvent
	results, err := rt.executeToolUses(context.Background(), []types.AssistantEvent{
		types.NewToolUseEvent("toolu_1", "read_file", `{"path":"example.txt"}`),
	}, NewHookAbortSignal(), func(event types.AssistantEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatalf("executeToolUses error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	if len(events) != 2 {
		t.Fatalf("events = %#v, want tool use then tool result", events)
	}
	if events[0].Type != types.EventToolUse || events[0].ToolUseID != "toolu_1" || events[0].ToolName != "read_file" {
		t.Fatalf("first event = %#v, want tool_use start", events[0])
	}
	if events[1].Type != types.EventToolResult || events[1].ToolUseID != "toolu_1" || events[1].ToolName != "read_file" {
		t.Fatalf("second event = %#v, want tool_result", events[1])
	}
}
