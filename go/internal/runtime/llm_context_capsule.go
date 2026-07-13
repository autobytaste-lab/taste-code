// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	llmContextCapsulesEnvVar        = "TASTECODE_LLM_COMPACTION_CAPSULES"
	llmContextCapsuleTimeoutEnvVar  = "TASTECODE_LLM_COMPACTION_TIMEOUT_SECONDS"
	llmContextCapsuleDefaultTimeout = 15 * time.Second
	llmContextCapsuleMaxInputChars  = 48_000
	llmContextCapsuleMaxOutputChars = 12_000
	llmContextCapsuleMaxTokens      = 1_600
)

// ConversationRuntime.generateLLMContextCapsule implements the generate llm context capsule
// operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) generateLLMContextCapsule(ctx context.Context, signal ContextTaskSignal, decision ContextCompactionDecision, ledgerSummary string, compactedMessages []types.ConversationMessage) string {
	if r == nil || r.provider == nil || !llmContextCapsulesEnabled() || len(compactedMessages) == 0 {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	capsuleCtx, cancel := context.WithTimeout(ctx, llmContextCapsuleTimeout())
	defer cancel()

	temperature := 0.0
	opts := api.SendOptions{
		SystemPrompt: llmContextCapsuleSystemPrompt(),
		Temperature:  &temperature,
		MaxTokens:    llmContextCapsuleMaxTokens,
	}
	text, err := r.provider.GenerateText(capsuleCtx, []types.ConversationMessage{
		types.NewUserText(buildLLMContextCapsulePrompt(signal, decision, ledgerSummary, compactedMessages)),
	}, opts)
	if err != nil {
		r.logDebug("turn.llm_context_capsule_failed",
			"session_id", r.sessionIDForLog(),
			"error", err.Error(),
		)
		return ""
	}
	capsule := sanitizeLLMContextCapsule(text)
	if !validLLMContextCapsule(capsule) {
		r.logDebug("turn.llm_context_capsule_rejected",
			"session_id", r.sessionIDForLog(),
			"chars", len(capsule),
		)
		return ""
	}
	return capsule
}

// llmContextCapsulesEnabled implements the llm context capsules enabled operation.
func llmContextCapsulesEnabled() bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(llmContextCapsulesEnvVar)))
	switch value {
	case "1", "true", "yes", "on", "enabled":
		return true
	default:
		return false
	}
}

// llmContextCapsuleTimeout implements the llm context capsule timeout operation.
func llmContextCapsuleTimeout() time.Duration {
	value := strings.TrimSpace(os.Getenv(llmContextCapsuleTimeoutEnvVar))
	if value == "" {
		return llmContextCapsuleDefaultTimeout
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds <= 0 {
		return llmContextCapsuleDefaultTimeout
	}
	if seconds > 60 {
		seconds = 60
	}
	return time.Duration(seconds) * time.Second
}

// llmContextCapsuleSystemPrompt implements the llm context capsule system prompt operation.
func llmContextCapsuleSystemPrompt() string {
	return strings.Join([]string{
		"You write compact continuation capsules for coding-agent conversations.",
		"Summarize only facts present in the supplied transcript excerpt.",
		"Do not invent files, decisions, tests, commands, or user intent.",
		"Do not ask questions and do not include preamble.",
		"Keep the capsule concise but specific enough for another model to resume the task.",
	}, "\n")
}

// buildLLMContextCapsulePrompt implements the build llm context capsule prompt operation.
func buildLLMContextCapsulePrompt(signal ContextTaskSignal, decision ContextCompactionDecision, ledgerSummary string, messages []types.ConversationMessage) string {
	var sb strings.Builder
	sb.WriteString("Create a context capsule for the transcript ranges that are about to be compacted.\n")
	sb.WriteString("The runtime will preserve high-priority recent and ledger-selected ranges separately, so focus on durable facts from the compacted excerpt.\n\n")
	sb.WriteString("Active task: ")
	sb.WriteString(signal.Query)
	sb.WriteString("\nTask kind: ")
	sb.WriteString(string(signal.TaskKind))
	sb.WriteString("\nTask complexity: ")
	sb.WriteString(string(signal.Complexity))
	sb.WriteString("\nCompaction reason: ")
	sb.WriteString(decision.Reason)
	if strings.TrimSpace(ledgerSummary) != "" {
		sb.WriteString("\nContext ledger: ")
		sb.WriteString(ledgerSummary)
	}
	sb.WriteString("\n\nReturn exactly these sections:\n")
	sb.WriteString("Context capsule:\n")
	sb.WriteString("- Active task:\n")
	sb.WriteString("- User constraints:\n")
	sb.WriteString("- Decisions made:\n")
	sb.WriteString("- Current implementation state:\n")
	sb.WriteString("- Files and symbols:\n")
	sb.WriteString("- Tool evidence:\n")
	sb.WriteString("- Failed attempts:\n")
	sb.WriteString("- Pending work:\n")
	sb.WriteString("- Risks:\n\n")
	sb.WriteString("Transcript excerpt:\n")
	sb.WriteString(renderMessagesForLLMContextCapsule(messages, llmContextCapsuleMaxInputChars))
	return sb.String()
}

// renderMessagesForLLMContextCapsule implements the render messages for llm context capsule operation.
func renderMessagesForLLMContextCapsule(messages []types.ConversationMessage, maxChars int) string {
	if maxChars <= 0 {
		maxChars = llmContextCapsuleMaxInputChars
	}
	var sb strings.Builder
	for i, msg := range messages {
		if sb.Len() >= maxChars {
			break
		}
		line := fmt.Sprintf("\n<message index=%d role=%s>\n%s\n</message>\n", i, msg.Role, summarizeBlocksForCapsule(msg.Blocks))
		remaining := maxChars - sb.Len()
		if len(line) > remaining {
			sb.WriteString(headTailForCapsule(line, remaining))
			break
		}
		sb.WriteString(line)
	}
	return sb.String()
}

// summarizeBlocksForCapsule implements the summarize blocks for capsule operation.
func summarizeBlocksForCapsule(blocks []types.ContentBlock) string {
	var parts []string
	for _, block := range blocks {
		switch block.Type {
		case "text":
			if strings.TrimSpace(block.Text) != "" {
				parts = append(parts, block.Text)
			}
		case "tool_use":
			parts = append(parts, fmt.Sprintf("[tool_use name=%s input=%s]", block.ToolName, block.ToolInput))
		case "tool_result":
			output := block.Output
			if len(output) > 4_000 {
				output = headTailForCapsule(output, 4_000)
			}
			parts = append(parts, fmt.Sprintf("[tool_result name=%s is_error=%t]\n%s", block.ToolName, block.IsError, output))
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

// headTailForCapsule implements the head tail for capsule operation.
func headTailForCapsule(text string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= maxChars {
		return text
	}
	if maxChars < 200 {
		return string(runes[:maxChars])
	}
	head := (maxChars * 2) / 3
	tail := maxChars - head
	return string(runes[:head]) + "\n...[omitted for capsule prompt]...\n" + string(runes[len(runes)-tail:])
}

// sanitizeLLMContextCapsule implements the sanitize llm context capsule operation.
func sanitizeLLMContextCapsule(text string) string {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "```text")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)
	if len([]rune(text)) > llmContextCapsuleMaxOutputChars {
		text = headTailForCapsule(text, llmContextCapsuleMaxOutputChars)
	}
	return text
}

// validLLMContextCapsule implements the valid llm context capsule operation.
func validLLMContextCapsule(text string) bool {
	if text == "" || len([]rune(text)) > llmContextCapsuleMaxOutputChars {
		return false
	}
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "context capsule:") {
		return false
	}
	required := []string{
		"- active task:",
		"- decisions made:",
		"- current implementation state:",
		"- pending work:",
	}
	matched := 0
	for _, needle := range required {
		if strings.Contains(lower, needle) {
			matched++
		}
	}
	return matched >= 3
}

// compactedMessagesForCapsule implements the compacted messages for capsule operation.
func compactedMessagesForCapsule(messages []types.ConversationMessage, start, end int, preserveRanges []session.MessageRange) []types.ConversationMessage {
	if start < 0 {
		start = 0
	}
	if end > len(messages) {
		end = len(messages)
	}
	if end <= start {
		return nil
	}
	preserve := make([]bool, len(messages))
	for _, r := range preserveRanges {
		if r.Start < start {
			r.Start = start
		}
		if r.End > end {
			r.End = end
		}
		for i := r.Start; i < r.End; i++ {
			preserve[i] = true
		}
	}
	out := make([]types.ConversationMessage, 0, end-start)
	for i := start; i < end; i++ {
		if !preserve[i] {
			out = append(out, messages[i])
		}
	}
	return out
}

// ConversationRuntime.sessionIDForLog implements the session id for log operation for the
// ConversationRuntime receiver.
func (r *ConversationRuntime) sessionIDForLog() string {
	if r == nil || r.session == nil {
		return ""
	}
	return r.session.SessionID
}
