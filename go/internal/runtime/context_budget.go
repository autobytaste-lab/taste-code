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
	defaultProviderContextTailMessages   = 8
	minToolResultHeadChars               = 2_000
	minToolResultTailChars               = 1_000
)

// projectMessagesForProviderContext implements the project messages for provider context operation.
func projectMessagesForProviderContext(messages []types.ConversationMessage, maxTokens int, estimate func([]types.ConversationMessage) int) ([]types.ConversationMessage, bool) {
	projected, changed := messagesForProviderContext(messages)
	if len(projected) == 0 || maxTokens <= 0 || estimate == nil || estimate(projected) <= maxTokens {
		return projected, changed
	}

	reduced, reducedChanged := reduceProviderContextToSummaryTail(projected, maxTokens, estimate)
	return reduced, changed || reducedChanged
}

// compactToolResultMessageForContext implements the compact tool result message for context operation.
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

// toolResultContextBudgetTokens implements the tool result context budget tokens operation.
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

// compactToolOutput implements the compact tool output operation.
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

// messagesForProviderContext implements the messages for provider context operation.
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

// reduceProviderContextToSummaryTail implements the reduce provider context to summary tail operation.
func reduceProviderContextToSummaryTail(messages []types.ConversationMessage, maxTokens int, estimate func([]types.ConversationMessage) int) ([]types.ConversationMessage, bool) {
	if len(messages) <= 1 || maxTokens <= 0 || estimate == nil || estimate(messages) <= maxTokens {
		return messages, false
	}

	tailStart := providerContextTailStart(messages, defaultProviderContextTailMessages)
	if tailStart <= 0 || tailStart >= len(messages) {
		return messages, false
	}

	older := messages[:tailStart]
	tail := append([]types.ConversationMessage(nil), messages[tailStart:]...)
	reduced := providerContextSummaryPlusTail(older, tail)
	if estimate(reduced) <= maxTokens {
		return reduced, true
	}

	for len(tail) > 1 && estimate(reduced) > maxTokens {
		tail = dropProviderContextTailHead(tail)
		reduced = providerContextSummaryPlusTail(older, tail)
	}
	return reduced, true
}

// providerContextTailStart implements the provider context tail start operation.
func providerContextTailStart(messages []types.ConversationMessage, tailMessages int) int {
	if tailMessages <= 0 {
		tailMessages = defaultProviderContextTailMessages
	}
	start := len(messages) - tailMessages
	if start < 0 {
		start = 0
	}
	for start > 0 && startsWithToolResult(messages[start]) {
		start--
		if messageHasToolUse(messages[start]) {
			break
		}
	}
	return start
}

// providerContextSummaryPlusTail implements the provider context summary plus tail operation.
func providerContextSummaryPlusTail(older, tail []types.ConversationMessage) []types.ConversationMessage {
	summary := CompressSummaryText(FormatCompactSummary(summarizeMessages(older)))
	text := strings.TrimSpace("This provider request is using a bounded summary for older conversation messages. The full local transcript remains stored outside this request.\n\nSummary:\n" + summary)
	if len(tail) > 0 {
		text += "\n\nRecent messages are preserved verbatim below."
	}
	reduced := make([]types.ConversationMessage, 0, 1+len(tail))
	reduced = append(reduced, types.NewSystem([]types.ContentBlock{types.NewTextBlock(text)}))
	reduced = append(reduced, tail...)
	return reduced
}

// dropProviderContextTailHead implements the drop provider context tail head operation.
func dropProviderContextTailHead(tail []types.ConversationMessage) []types.ConversationMessage {
	if len(tail) <= 1 {
		return tail
	}
	drop := 1
	if messageHasToolUse(tail[0]) && len(tail) > 2 && startsWithToolResult(tail[1]) {
		drop = 2
	}
	next := append([]types.ConversationMessage(nil), tail[drop:]...)
	for len(next) > 1 && startsWithToolResult(next[0]) {
		next = next[1:]
	}
	if len(next) == 0 {
		return tail[len(tail)-1:]
	}
	return next
}

// startsWithToolResult implements the starts with tool result operation.
func startsWithToolResult(msg types.ConversationMessage) bool {
	return len(msg.Blocks) > 0 && msg.Blocks[0].Type == "tool_result"
}

// compactMessageForProviderContext implements the compact message for provider context operation.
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

// compactTextBlockForProviderContext implements the compact text block for provider context operation.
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

// splitHeadTailByRunes implements the split head tail by runes operation.
func splitHeadTailByRunes(text string, totalRunes, headRunes, tailRunes int) (string, string) {
	if totalRunes == len(text) {
		return text[:headRunes], text[len(text)-tailRunes:]
	}
	headEnd := byteIndexAfterRunes(text, headRunes)
	tailStart := byteIndexAfterRunes(text, totalRunes-tailRunes)
	return text[:headEnd], text[tailStart:]
}

// byteIndexAfterRunes implements the byte index after runes operation.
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
