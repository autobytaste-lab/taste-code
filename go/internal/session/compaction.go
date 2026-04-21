package session

import (
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// CompactionConfig controls automatic session compaction behavior.
type CompactionConfig struct {
	InputTokenThreshold uint32 `json:"input_token_threshold"`
	MaxTokens           uint32 `json:"max_tokens,omitempty"`
	MinTokens           uint32 `json:"min_tokens,omitempty"`
}

// DefaultCompactionConfig returns a compaction config with sensible defaults.
func DefaultCompactionConfig() CompactionConfig {
	return CompactionConfig{
		InputTokenThreshold: 120_000,
		MaxTokens:           8000,
		MinTokens:           500,
	}
}

// ShouldCompact determines whether the session should be compacted based on token count.
func ShouldCompact(session *Session, config CompactionConfig) bool {
	if session == nil || len(session.Messages) < 3 {
		return false
	}

	tokenCount := EstimateTokens(session.Messages)
	return tokenCount >= int(config.InputTokenThreshold)
}

// CompactResult holds the output of a compaction operation.
type CompactResult struct {
	Summary           string            `json:"summary"`
	RemovedMessageCount int             `json:"removed_message_count"`
	RemainingMessages []types.ConversationMessage `json:"-"`
}

// CompactSession summarizes older messages and replaces them with a single summary message.
// It preserves the most recent N messages that fit within MaxTokens, prepending a compacted
// summary to maintain context continuity.
func CompactSession(session *Session, config CompactionConfig) (*CompactResult, error) {
	if session == nil || len(session.Messages) < 3 {
		return nil, fmt.Errorf("session has too few messages to compact")
	}

	tokenCount := EstimateTokens(session.Messages)
	if tokenCount < int(config.InputTokenThreshold) {
		return nil, fmt.Errorf("token count %d below threshold %d", tokenCount, config.InputTokenThreshold)
	}

	messages := session.Messages
	totalMessages := len(messages)

	// Determine how many messages to keep (at least 2: one user + one assistant)
	minKeep := 2
	maxTokens := int(config.MaxTokens)
	if maxTokens == 0 {
		maxTokens = 8000
	}

	// Walk from the end, keeping messages until we hit MaxTokens or minKeep
	var kept []types.ConversationMessage
	keptTokens := 0

	for i := totalMessages - 1; i >= minKeep-1; i-- {
		msgTokens := estimateMessageTokens(messages[i])
		if keptTokens+msgTokens > maxTokens && len(kept) > 0 {
			break
		}
		kept = append([]types.ConversationMessage{messages[i]}, kept...)
		keptTokens += msgTokens
	}

	// Messages to summarize (everything before the kept set)
	toSummarize := messages[:totalMessages-len(kept)]
	if len(toSummarize) == 0 {
		return nil, fmt.Errorf("no messages to summarize after keeping recent context")
	}

	// Generate summary from summarized messages
	summary := generateSummary(toSummarize)

	// Build compacted message list: [system_prompt_if_any, summary, kept_messages]
	var result []types.ConversationMessage

	// Preserve system prompt if present at the start
	if len(toSummarize) > 0 && toSummarize[0].Role == types.MessageRoleSystem {
		result = append(result, toSummarize[0])
		toSummarize = toSummarize[1:]
	}

	// Add compacted summary as an assistant message
	if len(toSummarize) > 0 {
		result = append(result, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: summary}}))
	}

	// Append kept messages
	result = append(result, kept...)

	// Update session
	session.Messages = result
	session.RecordCompaction(summary, len(toSummarize))

	return &CompactResult{
		Summary:             summary,
		RemovedMessageCount: len(toSummarize),
		RemainingMessages:   result,
	}, nil
}

// EstimateTokens estimates the total token count for a set of messages.
func EstimateTokens(messages []types.ConversationMessage) int {
	total := 0
	for _, msg := range messages {
		total += estimateMessageTokens(msg)
	}
	return total
}

// estimateMessageTokens estimates tokens for a single message using character-based heuristic.
func estimateMessageTokens(msg types.ConversationMessage) int {
	contentLen := len(msg.TextContent())
	tokens := contentLen / 4 // ~4 chars per token for English

	switch msg.Role {
	case types.MessageRoleUser:
		tokens += 3
	case types.MessageRoleAssistant:
		tokens += 3
	case types.MessageRoleTool:
		tokens += 5
	case types.MessageRoleSystem:
		tokens += 2
	}

	return tokens
}

// generateSummary creates a concise summary from a set of messages.
func generateSummary(messages []types.ConversationMessage) string {
	if len(messages) == 0 {
		return "No context to summarize."
	}

	var userMessages, assistantMessages []string

	for _, msg := range messages {
		switch msg.Role {
		case types.MessageRoleUser:
			userMessages = append(userMessages, truncate(msg.TextContent(), 200))
		case types.MessageRoleAssistant:
			assistantMessages = append(assistantMessages, truncate(msg.TextContent(), 200))
		}
	}

	var parts []string
	if len(userMessages) > 0 {
		parts = append(parts, fmt.Sprintf("User asked %d question(s):", len(userMessages)))
		for _, um := range userMessages {
			parts = append(parts, "- "+um)
		}
	}

	if len(assistantMessages) > 0 {
		parts = append(parts, fmt.Sprintf("\nAssistant responded %d time(s):", len(assistantMessages)))
		for _, am := range assistantMessages {
			parts = append(parts, "- "+am)
		}
	}

	return strings.Join(parts, "\n")
}

// truncate shortens a string to maxLen characters, adding ellipsis if truncated.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
