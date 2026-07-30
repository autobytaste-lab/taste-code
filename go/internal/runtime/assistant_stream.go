// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// buildAssistantMessage assembles a ConversationMessage from streamed events.
// It handles text block flushing, usage tracking, and prompt cache events.
func (r *ConversationRuntime) buildAssistantMessage(eventsChan <-chan types.AssistantEvent, streamCallback func(types.AssistantEvent)) (types.ConversationMessage, *types.TokenUsage, []types.PromptCacheEvent, error) {
	var textBuilder strings.Builder
	var reasoningBuilder strings.Builder
	var blocks []types.ContentBlock
	var promptCacheEvents []types.PromptCacheEvent
	var usage *types.TokenUsage
	var hasStop bool
	r.streamedToolUseIDs = make(map[string]struct{})
	r.streamedToolUseKeys = make(map[string]struct{})

	// Accumulate tool call arguments by ToolUseID so that multiple streaming
	// deltas from the same tool call are merged into a single block. Without
	// this deduplication each delta produces a separate ContentBlock that
	// translateMessage turns into a distinct tool call entry with the same id,
	// and vLLM's Python json.loads rejects the duplicated arguments as
	// "Extra data".
	type toolCallAccum struct {
		toolUseID string
		toolName  string
		args      strings.Builder
	}
	toolCallsByID := make(map[string]*toolCallAccum)

	for event := range eventsChan {
		if streamCallback != nil && event.Type != types.EventToolUse {
			streamCallback(event)
		}
		switch event.Type {
		case types.EventReasoningDelta:
			reasoningBuilder.WriteString(event.TextDelta)
		case types.EventTextDelta:
			textBuilder.WriteString(event.TextDelta)
		case types.EventToolUse:
			// Accumulate argument deltas for this tool call.
			acc, ok := toolCallsByID[event.ToolUseID]
			if !ok {
				acc = &toolCallAccum{toolUseID: event.ToolUseID, toolName: event.ToolName}
				toolCallsByID[event.ToolUseID] = acc
			}
			acc.args.WriteString(event.ToolInput)
			r.recordRuntimeToolTrace("stream_tool_use", map[string]interface{}{
				"tool_use_id":         event.ToolUseID,
				"tool_name":           event.ToolName,
				"input_bytes":         len(event.ToolInput),
				"input_fingerprint":   runtimeToolInputFingerprint(event.ToolName, event.ToolInput),
				"accumulated_bytes":   acc.args.Len(),
				"first_delta_for_id":  acc.args.Len() == len(event.ToolInput),
				"forwarded_to_client": false,
			})

			// If this is the very first delta for this tool call, flush any
			// pending text and reserve a placeholder block. The real arguments
			// will be filled in after the loop finishes.
			if acc.args.Len() == len(event.ToolInput) {
				// First delta for this tool call.
				if textBuilder.Len() > 0 {
					blocks = append(blocks, types.ContentBlock{Type: "text", Text: textBuilder.String()})
					textBuilder.Reset()
				}
				r.emitProviderToolUsePlaceholder(streamCallback, event)
				blocks = append(blocks, types.ContentBlock{
					Type:      "tool_use",
					ToolUseID: event.ToolUseID,
					ToolName:  event.ToolName,
					ToolInput: "", // filled below
				})
			}
		case types.EventUsage:
			if event.Usage != nil {
				usage = event.Usage
			}
		case types.EventPromptCache:
			if event.PromptCacheEvent != nil {
				promptCacheEvents = append(promptCacheEvents, *event.PromptCacheEvent)
			}
		case types.EventMessageStop:
			hasStop = true
		case "error":
			if isCleanTerminalStreamEOFErrorText(event.TextDelta) && (textBuilder.Len() > 0 || reasoningBuilder.Len() > 0 || len(blocks) > 0) {
				hasStop = true
				continue
			}
			return types.ConversationMessage{}, nil, nil, fmt.Errorf("stream error: %s", event.TextDelta)
		}
	}

	// Flush any remaining text
	if textBuilder.Len() > 0 {
		blocks = append(blocks, types.ContentBlock{Type: "text", Text: textBuilder.String()})
	}

	// Keep provider reasoning ahead of visible assistant text so providers such
	// as DeepSeek can replay thinking-mode transcripts exactly on the next turn.
	if reasoningBuilder.Len() > 0 {
		blocks = append([]types.ContentBlock{types.NewReasoningBlock(reasoningBuilder.String())}, blocks...)
	}

	// Fill in accumulated tool call arguments so each unique ToolUseID has a
	// single ContentBlock with all deltas merged. This prevents vLLM's
	// json.loads from seeing duplicate tool_call entries with the same id and
	// rejecting concatenated arguments as "Extra data".
	for i, block := range blocks {
		if block.Type != "tool_use" || block.ToolInput != "" {
			continue
		}
		if acc, ok := toolCallsByID[block.ToolUseID]; ok {
			args := api.OpenAICompatibleToolArguments(acc.args.String())
			blocks[i].ToolInput = args
			_ = acc.toolName // suppress unused variable warning
		}
	}
	blocks = r.dedupeAssistantToolUseBlocks(blocks)

	if !hasStop {
		return types.ConversationMessage{}, nil, nil, fmt.Errorf("assistant stream ended without a message stop event")
	}
	if len(blocks) == 0 {
		return types.ConversationMessage{}, nil, nil, fmt.Errorf("assistant stream produced no content")
	}

	return types.ConversationMessage{Blocks: blocks, Usage: usage}, usage, promptCacheEvents, nil
}

func (r *ConversationRuntime) dedupeAssistantToolUseBlocks(blocks []types.ContentBlock) []types.ContentBlock {
	if len(blocks) < 2 {
		return blocks
	}
	seen := make(map[string]types.ContentBlock)
	deduped := make([]types.ContentBlock, 0, len(blocks))
	for _, block := range blocks {
		if block.Type != "tool_use" {
			deduped = append(deduped, block)
			continue
		}
		key := assistantToolUseDedupeKey(block.ToolName, block.ToolInput)
		if key == "" {
			deduped = append(deduped, block)
			continue
		}
		if first, ok := seen[key]; ok {
			r.recordRuntimeToolTrace("assistant_tool_deduped", map[string]interface{}{
				"kept_tool_use_id":    first.ToolUseID,
				"dropped_tool_use_id": block.ToolUseID,
				"tool_name":           block.ToolName,
				"input_bytes":         len(block.ToolInput),
				"input_fingerprint":   runtimeToolInputFingerprint(block.ToolName, block.ToolInput),
			})
			continue
		}
		seen[key] = block
		deduped = append(deduped, block)
	}
	return deduped
}

func assistantToolUseDedupeKey(name, input string) string {
	normalizedName := strings.ToLower(strings.TrimSpace(name))
	if normalizedName == "" {
		return ""
	}
	normalizedInput := canonicalToolInputForDedupe(input)
	if normalizedInput == "" {
		return ""
	}
	return normalizedName + "\x00" + normalizedInput
}

func canonicalToolInputForDedupe(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}
	arguments := api.OpenAICompatibleToolArguments(trimmed)
	var value interface{}
	if err := json.Unmarshal([]byte(arguments), &value); err != nil {
		return strings.Join(strings.Fields(trimmed), " ")
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return strings.Join(strings.Fields(trimmed), " ")
	}
	return string(canonical)
}

func isCleanTerminalStreamEOFErrorText(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	lower := strings.ToLower(text)
	return lower == "eof" ||
		lower == "unexpected eof" ||
		strings.HasSuffix(lower, ": eof") ||
		strings.HasSuffix(lower, ": unexpected eof") ||
		strings.Contains(lower, "unexpected eof while")
}

// collectToolUses extracts tool use events from an assistant message.
func collectToolUses(msg types.ConversationMessage) []types.AssistantEvent {
	var toolUses []types.AssistantEvent
	for _, block := range msg.Blocks {
		if block.Type == "tool_use" {
			toolUses = append(toolUses, types.AssistantEvent{
				Type:      types.EventToolUse,
				ToolUseID: block.ToolUseID,
				ToolName:  block.ToolName,
				ToolInput: block.ToolInput,
			})
		}
	}
	return toolUses
}

func compactAssistantToolUseInputsForSession(msg types.ConversationMessage) (types.ConversationMessage, bool) {
	if msg.Role != types.MessageRoleAssistant || len(msg.Blocks) == 0 {
		return msg, false
	}
	var compactedBlocks []types.ContentBlock
	for i := range msg.Blocks {
		block := msg.Blocks[i]
		if block.Type != "tool_use" || block.ToolInput == "" {
			continue
		}
		input, ok := compactToolInputForSessionHistory(block.ToolName, block.ToolInput, toolInputContextBudgetTokens(block.ToolName))
		if !ok {
			continue
		}
		if compactedBlocks == nil {
			compactedBlocks = append([]types.ContentBlock(nil), msg.Blocks...)
		}
		compactedBlocks[i].ToolInput = input
	}
	if compactedBlocks == nil {
		return msg, false
	}
	compacted := msg
	compacted.Blocks = compactedBlocks
	return compacted, true
}

func assistantMessageHasReasoning(msg types.ConversationMessage) bool {
	for _, block := range msg.Blocks {
		if block.Type == "reasoning" && strings.TrimSpace(block.Text) != "" {
			return true
		}
	}
	return false
}

// ConversationRuntime.shouldAutoContinueProgressOnlyAssistant implements the should auto
// continue progress only assistant operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) shouldAutoContinueProgressOnlyAssistant(msg types.ConversationMessage, turnHadAutoCompaction bool) bool {
	if r == nil || r.provider == nil {
		return false
	}
	if !turnHadAutoCompaction && !r.provider.UsesLocalOpenAICompatibleAPI() {
		return false
	}
	if len(msg.ToolUses()) > 0 {
		return false
	}
	return assistantTextLooksProgressOnly(msg.TextContent())
}

// assistantTextLooksProgressOnly implements the assistant text looks progress only operation.
func assistantTextLooksProgressOnly(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(strings.Join(strings.Fields(trimmed), " "))
	if len([]rune(lower)) > 700 && (strings.Contains(trimmed, "\n#") || strings.Contains(lower, "what changed") || strings.Contains(lower, "summary")) {
		return false
	}
	for _, phrase := range []string{
		"implemented", "fixed", "completed", "done.", "all tests passed", "verified", "what changed", "summary",
	} {
		if strings.Contains(lower, phrase) {
			return false
		}
	}
	intent := false
	for _, phrase := range []string{
		"i'll ", "i’ll ", "i will ", "i'm going to ", "i’m going to ", "i am going to ",
		"let me ", "now let me ", "i need to ", "we need to ", "i should ",
		"next i'll ", "next, i'll ", "next i’ll ", "next, i’ll ",
	} {
		if strings.Contains(lower, phrase) {
			intent = true
			break
		}
	}
	if !intent {
		return false
	}
	for _, action := range []string{
		"inspect", "explore", "check", "look", "read", "search", "run", "rerun", "open", "edit", "update", "modify", "verify", "test", "review", "compare", "investigate", "examine", "fix", "apply", "patch", "format",
	} {
		if strings.Contains(lower, action) {
			return true
		}
	}
	return false
}

// autoCompactionStreamKey implements the auto compaction stream key operation.
func autoCompactionStreamKey(event *types.AutoCompactionEvent) string {
	if event == nil {
		return ""
	}
	return fmt.Sprintf("%s|%s|%s|%d|%d|%d|%d|%d|%.6f",
		event.Reason,
		event.TaskKind,
		event.BackupPath,
		event.RemovedMessageCount,
		event.BeforeTokens,
		event.AfterTokens,
		event.RequiredFreeTokens,
		event.AvailableFreeTokens,
		event.Pressure,
	)
}
