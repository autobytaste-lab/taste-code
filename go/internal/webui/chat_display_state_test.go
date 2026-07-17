// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"testing"
	"time"
)

func TestBoundedChatDisplayMessagesKeepsPromptBeforeLongAssistantTail(t *testing.T) {
	messages := make([]chatMessageDTO, 0, backendChatDisplayTailMessageCount+2)
	messages = append(messages, chatMessageDTO{Role: "user", Text: "please build it", Seq: 1})
	for i := 0; i < backendChatDisplayTailMessageCount; i++ {
		messages = append(messages, chatMessageDTO{Role: "assistant", Text: "work", Seq: int64(i + 2)})
	}

	bounded := boundedChatDisplayMessages(messages)
	if len(bounded) != backendChatDisplayTailMessageCount+1 {
		t.Fatalf("bounded len = %d, want %d", len(bounded), backendChatDisplayTailMessageCount+1)
	}
	if bounded[0].Role != "user" || bounded[0].Text != "please build it" {
		t.Fatalf("first bounded message = %+v, want original user prompt", bounded[0])
	}
	for i, message := range bounded[1:] {
		if message.Role != "assistant" {
			t.Fatalf("bounded[%d].Role = %q, want assistant", i+1, message.Role)
		}
	}
}

func TestBoundedChatDisplayMessagesKeepsNormalTailWhenPromptAlreadyVisible(t *testing.T) {
	messages := make([]chatMessageDTO, 0, backendChatDisplayTailMessageCount+1)
	messages = append(messages, chatMessageDTO{Role: "assistant", Text: "old answer", Seq: 1})
	messages = append(messages, chatMessageDTO{Role: "user", Text: "visible prompt", Seq: 2})
	for i := 0; i < backendChatDisplayTailMessageCount-1; i++ {
		messages = append(messages, chatMessageDTO{Role: "assistant", Text: "work", Seq: int64(i + 3)})
	}

	bounded := boundedChatDisplayMessages(messages)
	if len(bounded) != backendChatDisplayTailMessageCount {
		t.Fatalf("bounded len = %d, want %d", len(bounded), backendChatDisplayTailMessageCount)
	}
	if bounded[0].Role != "user" || bounded[0].Text != "visible prompt" {
		t.Fatalf("first bounded message = %+v, want already-visible prompt", bounded[0])
	}
}

func TestChatDisplayTurnStateSkipsEmptyExtractedXMLTools(t *testing.T) {
	turn := activeTurn{ID: 1, StartedAt: time.Unix(0, 0)}
	events := []streamEvent{
		{
			Type: "tool",
			Tool: &toolDTO{
				ID:      "extracted_xml_0",
				Name:    "read_file",
				Running: true,
			},
		},
		{
			Type: "tool",
			Tool: &toolDTO{
				ID:      "call_read",
				Name:    "read_file",
				Input:   `{"path":"README.md"}`,
				Running: true,
			},
		},
		{
			Type: "done",
			Result: &submitResultDTO{
				Tools: []toolDTO{
					{
						ID:     "extracted_xml_1",
						Name:   "read_file",
						Output: "legacy extracted output",
					},
					{
						ID:     "call_read",
						Name:   "read_file",
						Input:  `{"path":"README.md"}`,
						Output: "real output",
					},
				},
			},
		},
	}

	state := chatDisplayTurnStateFromEvents(turn, events)
	if len(state.Tools) != 1 {
		t.Fatalf("tools = %#v; want only the real tool", state.Tools)
	}
	if got := state.Tools[0]; got.ID != "call_read" || got.Output != "real output" {
		t.Fatalf("tool = %#v; want completed real tool", got)
	}
}

func TestChatDisplayTurnStateTreatsTerminalEventAsClosedBeforeTeardown(t *testing.T) {
	tests := []struct {
		name       string
		terminal   streamEvent
		wantStatus string
	}{
		{name: "done", terminal: streamEvent{Type: "done"}, wantStatus: "ready"},
		{name: "error", terminal: streamEvent{Type: "error", Error: "failed"}, wantStatus: "error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, cancel := context.WithCancelCause(context.Background())
			defer cancel(nil)
			hub := newTurnEventHub()
			turn := activeTurn{
				ID:        1,
				Cancel:    cancel,
				Hub:       hub,
				StartedAt: time.Unix(0, 0),
			}
			hub.Publish(streamEvent{Type: "start"})
			hub.Publish(tt.terminal)

			state := chatDisplayTurnStateFromEvents(turn, hub.Snapshot())
			if !state.Closed {
				t.Fatalf("state.Closed = false after %s event while teardown is pending", tt.terminal.Type)
			}
			if state.Status != tt.wantStatus {
				t.Fatalf("state.Status = %q, want %q", state.Status, tt.wantStatus)
			}
			if hub.Closed() {
				t.Fatal("test precondition failed: hub should still be open before teardown")
			}
		})
	}
}

func TestChatHistoryTurnStateSeparatesActiveFromRunning(t *testing.T) {
	server := &Server{activeTurns: make(map[string]activeTurn)}
	workspace := "/repo"
	item := chatHistoryDTO{
		ChatID:  "chat-1",
		Active:  true,
		Running: true,
		Status:  "active",
	}

	idle := server.chatHistoryDTOWithTurnState(workspace, item)
	if !idle.Active || idle.Running || idle.Status != "ready" {
		t.Fatalf("idle selected history item = %+v, want active/idle/ready", idle)
	}

	_, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	hub := newTurnEventHub()
	hub.Publish(streamEvent{Type: "start"})
	hub.Publish(streamEvent{Type: "status", Status: "reasoning"})
	server.activeTurns[turnContextKey(item.ChatID, workspace)] = activeTurn{
		ID:        1,
		Cancel:    cancel,
		Hub:       hub,
		ChatID:    item.ChatID,
		CWD:       workspace,
		StartedAt: time.Unix(0, 0),
	}

	running := server.chatHistoryDTOWithTurnState(workspace, item)
	if !running.Running || running.Status != "reasoning" {
		t.Fatalf("open turn history item = %+v, want running/reasoning", running)
	}

	hub.Publish(streamEvent{Type: "done"})
	terminal := server.chatHistoryDTOWithTurnState(workspace, item)
	if terminal.Running || terminal.Status != "ready" {
		t.Fatalf("terminal history item = %+v, want idle/ready before hub teardown", terminal)
	}
	if hub.Closed() {
		t.Fatal("test precondition failed: terminal hub should still be retained and open")
	}
}
