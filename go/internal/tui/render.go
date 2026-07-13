// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// RenderTurn / RenderStream assembles the full TUI frame from session state, theme colors, and streaming events — composes header + context bar + conversation history + input line into the final view output.
package tui

import (
	"fmt"
	"strings"
)

// Message represents a single message in the conversation UI.
type Message struct {
	Role     string // "user", "assistant", "system"
	Content  string
	IsStream bool // true if this is a partial/streaming message
	Tokens   int  // token count for this message
}

// RenderMessage renders a single message with appropriate formatting.
func RenderMessage(msg Message) string {
	var prefix string
	switch msg.Role {
	case "user":
		prefix = "You"
	case "assistant":
		prefix = "Assistant"
	case "system":
		prefix = "System"
	default:
		prefix = strings.ToUpper(msg.Role[:1]) + msg.Role[1:]
	}

	content := msg.Content
	if content == "" {
		content = "(empty)"
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("### %s\n", prefix))
	sb.WriteString(content)
	if !msg.IsStream && msg.Tokens > 0 {
		sb.WriteString(fmt.Sprintf("\n\n[%d tokens]", msg.Tokens))
	}
	return sb.String()
}

// RenderConversation renders the full conversation history for display.
func RenderConversation(messages []Message, maxMessages int) string {
	if len(messages) == 0 {
		return "No messages yet."
	}

	start := 0
	if len(messages) > maxMessages {
		start = len(messages) - maxMessages
	}

	var sb strings.Builder
	for _, msg := range messages[start:] {
		sb.WriteString(RenderMessage(msg))
		sb.WriteString("\n\n---\n\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// RenderStatus renders the current session status bar.
func RenderStatus(sessionName string, tokenCount int, isStreaming bool) string {
	var parts []string
	if sessionName != "" {
		parts = append(parts, fmt.Sprintf("Session: %s", sessionName))
	}
	parts = append(parts, fmt.Sprintf("Tokens: %d", tokenCount))
	if isStreaming {
		parts = append(parts, "⠋ Streaming...")
	}
	return strings.Join(parts, " | ")
}

// RenderPrompt renders the input prompt.
func RenderPrompt() string {
	return "> "
}
