// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// TruncateTextBlock with AggressiveCompactionConfig truncates single oversized text blocks by keeping start/end portions with ellipsis in middle, using rune counting (not bytes) to match Rust behavior.
package session

import (
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TruncateTextBlock truncates a single oversized text block to fit within token budget.
// Preserves context by keeping start and end portions with ellipsis in middle.
// Matches Rust: uses chars() not bytes for character counting.
func TruncateTextBlock(text string, config AggressiveCompactionConfig) string {
	estimatedTokens := len(text)/4 + 1

	if estimatedTokens <= config.MaxTokensToPreserve {
		return text
	}

	// Calculate character budget from token budget (~4 chars per token)
	maxChars := config.MaxTokensToPreserve * 4

	// Use runes (chars) not bytes — matches Rust's text.chars().count()
	if len([]rune(text)) <= maxChars {
		return text
	}

	// Split into start and end portions, preserving context at both ends
	startBudget := config.MinCharsAtStart
	if startBudget > maxChars/2 {
		startBudget = maxChars / 2
	}
	endBudget := config.MinCharsAtEnd
	if endBudget > maxChars-startBudget {
		endBudget = maxChars - startBudget
	}

	// Use runes (chars) not bytes — matches Rust's text.chars()
	chars := []rune(text)
	totalLen := len(chars)

	var result strings.Builder

	// Add start portion (chars)
	result.WriteString(string(chars[:startBudget]))

	// Add ellipsis and end portion
	result.WriteString(" ...[content truncated to fit context window]... ")

	endStart := totalLen - endBudget
	if endStart < 0 {
		endStart = 0
	}
	result.WriteString(string(chars[endStart:]))

	return result.String()
}

// handleOversizedFirstInput creates a compacted session when the first user input is too large.
// Returns a new session with the oversized message truncated and a system note added.
func handleOversizedFirstInput(session *Session, config AggressiveCompactionConfig) bool {
	// Find the first oversized user message
	for i := range session.Messages {
		msg := &session.Messages[i]
		if msg.Role != types.MessageRoleUser {
			continue
		}

		msgTokens := estimateMessageTokens(*msg)
		if msgTokens <= config.MaxTokensToPreserve {
			continue
		}

		// Found an oversized user message - truncate the text blocks in this message
		for j := range msg.Blocks {
			if msg.Blocks[j].Type == "text" {
				msg.Blocks[j].Text = TruncateTextBlock(msg.Blocks[j].Text, config)
			}
		}

		// Add a system note explaining the truncation before this message
		truncationNote := "NOTE: Your initial input was very large and has been truncated to fit within context limits. The beginning and end of your message have been preserved. If you need to discuss specific portions that were removed, please provide them separately or break your request into smaller parts."

		session.Messages = append(session.Messages[:i],
			append([]types.ConversationMessage{
				{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: truncationNote}}},
			}, session.Messages[i:]...)...)

		return true
	}

	return false // No oversized input found
}
