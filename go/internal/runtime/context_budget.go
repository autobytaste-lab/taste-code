package runtime

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	defaultToolResultContextBudgetTokens = 8_000
	searchToolResultContextBudgetTokens  = 6_000
	fileToolResultContextBudgetTokens    = 12_000
	defaultTextContextBudgetTokens       = 16_000
	minToolResultHeadChars               = 2_000
	minToolResultTailChars               = 1_000
)

func compactToolResultMessageForContext(msg types.ConversationMessage) (types.ConversationMessage, bool) {
	if msg.Role != types.MessageRoleTool {
		return msg, false
	}
	compacted := msg
	compacted.Blocks = append([]types.ContentBlock(nil), msg.Blocks...)
	changed := false
	for i := range compacted.Blocks {
		block := &compacted.Blocks[i]
		if block.Type != "tool_result" || block.Output == "" {
			continue
		}
		budget := toolResultContextBudgetTokens(block.ToolName)
		output, ok := compactToolOutput(block.ToolName, block.Output, budget)
		if !ok {
			continue
		}
		block.Output = output
		changed = true
	}
	return compacted, changed
}

func toolResultContextBudgetTokens(toolName string) int {
	switch canonicalExecutorToolName(toolName) {
	case "read_file":
		return fileToolResultContextBudgetTokens
	case "grep_search", "glob_search", "web_search", "tool_search", "codebase_explore", "knowledge_graph_search", "knowledge_graph_semantic_search", "knowledge_graph_multi_search", "lsp":
		return searchToolResultContextBudgetTokens
	default:
		return defaultToolResultContextBudgetTokens
	}
}

func compactToolOutput(toolName, output string, maxTokens int) (string, bool) {
	if maxTokens <= 0 {
		maxTokens = defaultToolResultContextBudgetTokens
	}
	maxChars := maxTokens * 4
	if utf8.RuneCountInString(output) <= maxChars {
		return output, false
	}

	originalChars := utf8.RuneCountInString(output)
	originalLines := strings.Count(output, "\n") + 1
	header := fmt.Sprintf("[tool output compacted for provider context]\nTool: %s\nOriginal: %d chars, %d lines. The TUI already received the full output; this transcript keeps only bounded excerpts to reduce repeated provider context.\nIf omitted content is needed, rerun the tool with a narrower path, query, range, or limit.\n\n", strings.TrimSpace(toolName), originalChars, originalLines)
	separator := "\n\n--- omitted middle content ---\n\n"
	footer := "\n\n[compact tool output end]\n"
	available := maxChars - utf8.RuneCountInString(header) - utf8.RuneCountInString(separator) - utf8.RuneCountInString(footer)
	if available < minToolResultHeadChars+minToolResultTailChars {
		available = minToolResultHeadChars + minToolResultTailChars
	}
	headChars := (available * 2) / 3
	tailChars := available - headChars
	if headChars < minToolResultHeadChars {
		headChars = minToolResultHeadChars
		tailChars = available - headChars
	}
	if tailChars < minToolResultTailChars {
		tailChars = minToolResultTailChars
		headChars = available - tailChars
	}

	if headChars+tailChars >= originalChars {
		return output, false
	}
	head, tail := splitHeadTailByRunes(output, originalChars, headChars, tailChars)
	return header + "--- preserved head ---\n" + head + separator + "--- preserved tail ---\n" + tail + footer, true
}

func messagesForProviderContext(messages []types.ConversationMessage) ([]types.ConversationMessage, bool) {
	if len(messages) == 0 {
		return nil, false
	}
	for i, msg := range messages {
		providerMsg, ok := compactMessageForProviderContext(msg)
		if ok {
			projected := make([]types.ConversationMessage, len(messages))
			copy(projected, messages[:i])
			projected[i] = providerMsg
			for j := i + 1; j < len(messages); j++ {
				nextMsg, _ := compactMessageForProviderContext(messages[j])
				projected[j] = nextMsg
			}
			return projected, true
		}
	}
	return messages, false
}

func compactMessageForProviderContext(msg types.ConversationMessage) (types.ConversationMessage, bool) {
	if len(msg.Blocks) == 0 {
		return msg, false
	}
	var compactedBlocks []types.ContentBlock
	for i := range msg.Blocks {
		block := msg.Blocks[i]
		switch block.Type {
		case "tool_result":
			if block.Output == "" {
				continue
			}
			output, ok := compactToolOutput(block.ToolName, block.Output, toolResultContextBudgetTokens(block.ToolName))
			if ok {
				if compactedBlocks == nil {
					compactedBlocks = append([]types.ContentBlock(nil), msg.Blocks...)
				}
				compactedBlocks[i].Output = output
			}
		case "text":
			if block.Text == "" {
				continue
			}
			text, ok := compactTextBlockForProviderContext(msg.Role, block.Text, defaultTextContextBudgetTokens)
			if ok {
				if compactedBlocks == nil {
					compactedBlocks = append([]types.ContentBlock(nil), msg.Blocks...)
				}
				compactedBlocks[i].Text = text
			}
		}
	}
	if compactedBlocks == nil {
		return msg, false
	}
	compacted := msg
	compacted.Blocks = compactedBlocks
	return compacted, true
}

func compactTextBlockForProviderContext(role types.MessageRole, text string, maxTokens int) (string, bool) {
	if maxTokens <= 0 {
		maxTokens = defaultTextContextBudgetTokens
	}
	maxChars := maxTokens * 4
	if utf8.RuneCountInString(text) <= maxChars {
		return text, false
	}

	originalChars := utf8.RuneCountInString(text)
	originalLines := strings.Count(text, "\n") + 1
	header := fmt.Sprintf("[message text compacted for provider context]\nRole: %s\nOriginal: %d chars, %d lines. The full transcript remains stored locally; this request keeps bounded excerpts to reduce repeated provider context.\nIf omitted content is needed, ask for a narrower lookup or rerun the relevant command.\n\n", strings.TrimSpace(string(role)), originalChars, originalLines)
	separator := "\n\n--- omitted middle text ---\n\n"
	footer := "\n\n[compact message text end]\n"
	available := maxChars - utf8.RuneCountInString(header) - utf8.RuneCountInString(separator) - utf8.RuneCountInString(footer)
	if available < minToolResultHeadChars+minToolResultTailChars {
		available = minToolResultHeadChars + minToolResultTailChars
	}
	headChars := (available * 2) / 3
	tailChars := available - headChars
	if headChars < minToolResultHeadChars {
		headChars = minToolResultHeadChars
		tailChars = available - headChars
	}
	if tailChars < minToolResultTailChars {
		tailChars = minToolResultTailChars
		headChars = available - tailChars
	}

	if headChars+tailChars >= originalChars {
		return text, false
	}
	head, tail := splitHeadTailByRunes(text, originalChars, headChars, tailChars)
	return header + "--- preserved head ---\n" + head + separator + "--- preserved tail ---\n" + tail + footer, true
}

func splitHeadTailByRunes(text string, totalRunes, headRunes, tailRunes int) (string, string) {
	if totalRunes == len(text) {
		return text[:headRunes], text[len(text)-tailRunes:]
	}
	headEnd := byteIndexAfterRunes(text, headRunes)
	tailStart := byteIndexAfterRunes(text, totalRunes-tailRunes)
	return text[:headEnd], text[tailStart:]
}

func byteIndexAfterRunes(text string, runeCount int) int {
	if runeCount <= 0 {
		return 0
	}
	count := 0
	for idx := range text {
		if count == runeCount {
			return idx
		}
		count++
	}
	return len(text)
}
