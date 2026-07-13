// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	defaultToolResultContextBudgetTokens  = 8_000
	searchToolResultContextBudgetTokens   = 6_000
	fileToolResultContextBudgetTokens     = 12_000
	writeToolInputContextBudgetTokens     = 1_000
	defaultToolInputContextBudgetTokens   = 2_000
	defaultTextContextBudgetTokens        = 16_000
	defaultProviderContextTailMessages    = 8
	minToolResultHeadChars                = 2_000
	minToolResultTailChars                = 1_000
	maxAdaptiveToolResultCompactionPasses = 5
	defaultToolResultSerializedMaxBytes   = 64 * 1024
)

// projectMessagesForProviderContext implements the project messages for provider context operation.
func projectMessagesForProviderContext(messages []types.ConversationMessage, maxTokens int, estimate func([]types.ConversationMessage) int) ([]types.ConversationMessage, bool) {
	projected, changed := messagesForProviderContext(messages)
	if len(projected) == 0 || maxTokens <= 0 || estimate == nil || estimate(projected) <= maxTokens {
		return projected, changed
	}

	adaptive, adaptiveChanged := adaptivelyCompactToolResultsForProviderContext(projected, maxTokens, estimate)
	if adaptiveChanged {
		projected = adaptive
		changed = true
		if estimate(projected) <= maxTokens {
			return projected, changed
		}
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
	bounded, boundedChanged := enforceToolResultSerializedByteBudget(compacted, defaultToolResultSerializedMaxBytes)
	return bounded, changed || boundedChanged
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

// adaptivelyCompactToolResultsForProviderContext shrinks bulky recent tool
// outputs beyond their normal fixed caps when the active provider budget is
// still over limit. This keeps tool evidence elastic instead of letting one
// read/search result consume the whole request.
func adaptivelyCompactToolResultsForProviderContext(messages []types.ConversationMessage, maxTokens int, estimate func([]types.ConversationMessage) int) ([]types.ConversationMessage, bool) {
	if len(messages) == 0 || maxTokens <= 0 || estimate == nil || estimate(messages) <= maxTokens {
		return messages, false
	}
	projected := messages
	changed := false
	for pass := 0; pass < maxAdaptiveToolResultCompactionPasses && estimate(projected) > maxTokens; pass++ {
		next, passChanged := compactProviderToolResultsToAdaptivePass(projected, pass)
		if !passChanged {
			continue
		}
		projected = next
		changed = true
	}
	return projected, changed
}

func compactProviderToolResultsToAdaptivePass(messages []types.ConversationMessage, pass int) ([]types.ConversationMessage, bool) {
	var projected []types.ConversationMessage
	changed := false
	for i, msg := range messages {
		var compactedBlocks []types.ContentBlock
		for j := range msg.Blocks {
			block := msg.Blocks[j]
			if block.Type != "tool_result" || block.Output == "" {
				continue
			}
			budget := adaptiveToolResultContextBudgetTokens(block.ToolName, pass)
			output, ok := compactToolOutput(block.ToolName, block.Output, budget)
			if !ok {
				continue
			}
			if projected == nil {
				projected = append([]types.ConversationMessage(nil), messages...)
			}
			if compactedBlocks == nil {
				compactedBlocks = append([]types.ContentBlock(nil), msg.Blocks...)
			}
			compactedBlocks[j].Output = output
			changed = true
		}
		if compactedBlocks != nil {
			compacted := msg
			compacted.Blocks = compactedBlocks
			projected[i] = compacted
		}
	}
	if !changed {
		return messages, false
	}
	return projected, true
}

func adaptiveToolResultContextBudgetTokens(toolName string, pass int) int {
	if pass < 0 {
		pass = 0
	}
	var tiers []int
	switch canonicalExecutorToolName(toolName) {
	case "read_file":
		tiers = []int{6_000, 3_000, 1_500, 800, 400}
	case "grep_search", "rg", "glob_search", "web_search", "tool_search", "codebase_explore", "knowledge_graph_search", "knowledge_graph_semantic_search", "knowledge_graph_multi_search", "lsp":
		tiers = []int{3_000, 1_500, 800, 400, 250}
	default:
		tiers = []int{4_000, 2_000, 1_000, 500, 250}
	}
	if pass >= len(tiers) {
		return tiers[len(tiers)-1]
	}
	return tiers[pass]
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

func enforceToolResultSerializedByteBudget(msg types.ConversationMessage, maxBytes int) (types.ConversationMessage, bool) {
	if maxBytes <= 0 || msg.Role != types.MessageRoleTool {
		return msg, false
	}
	data, err := json.Marshal(msg)
	if err != nil || len(data) <= maxBytes {
		return msg, false
	}
	var toolResultIndexes []int
	for i, block := range msg.Blocks {
		if block.Type == "tool_result" && block.Output != "" {
			toolResultIndexes = append(toolResultIndexes, i)
		}
	}
	if len(toolResultIndexes) == 0 {
		return msg, false
	}

	bounded := msg
	bounded.Blocks = append([]types.ContentBlock(nil), msg.Blocks...)
	changed := false
	targetPerOutput := maxBytes / len(toolResultIndexes)
	if targetPerOutput < 512 {
		targetPerOutput = 512
	}
	for pass := 0; pass < 8; pass++ {
		for _, idx := range toolResultIndexes {
			block := &bounded.Blocks[idx]
			if block.Output == "" {
				continue
			}
			budget := targetPerOutput
			for i := 0; i < pass; i++ {
				budget = (budget * 2) / 3
				if budget < 512 {
					budget = 512
				}
			}
			output, ok := compactToolOutputForSerializedByteBudget(block.ToolName, block.Output, budget)
			if ok {
				block.Output = output
				changed = true
			}
		}
		data, err = json.Marshal(bounded)
		if err != nil || len(data) <= maxBytes {
			return bounded, changed
		}
	}

	for _, idx := range toolResultIndexes {
		block := &bounded.Blocks[idx]
		block.Output = serializedToolOutputOmissionNote(block.ToolName, block.Output)
		changed = true
	}
	return bounded, changed
}

func compactToolOutputForSerializedByteBudget(toolName, output string, maxBytes int) (string, bool) {
	if maxBytes <= 0 || len(output) <= maxBytes {
		return output, false
	}
	header := fmt.Sprintf("[tool output compacted for serialized context budget]\nTool: %s\nOriginal: %d bytes, %d chars, %d lines. The TUI already received the full output; this transcript keeps only bounded excerpts so one tool result cannot overflow the next provider request.\nIf omitted content is needed, rerun the tool with a narrower path, query, range, or limit.\n\n", strings.TrimSpace(toolName), len(output), utf8.RuneCountInString(output), strings.Count(output, "\n")+1)
	separator := "\n\n--- omitted middle content ---\n\n"
	footer := "\n\n[compact serialized tool output end]"
	overhead := len(header) + len(separator) + len(footer)
	if maxBytes <= overhead+128 {
		return serializedToolOutputOmissionNote(toolName, output), true
	}
	available := maxBytes - overhead
	headBytes := (available * 2) / 3
	tailBytes := available - headBytes
	if headBytes+tailBytes >= len(output) {
		return output, false
	}
	head, tail := splitHeadTailByBytes(output, headBytes, tailBytes)
	return header + "--- preserved head ---\n" + head + separator + "--- preserved tail ---\n" + tail + footer, true
}

func serializedToolOutputOmissionNote(toolName, output string) string {
	return fmt.Sprintf("[tool output omitted for serialized context budget]\nTool: %s\nOriginal: %d bytes, %d chars, %d lines. The full output was returned to the TUI, but this transcript stores only this note to keep the next provider request within the global tool-result byte budget. Rerun the tool with a narrower request if the omitted content is needed.", strings.TrimSpace(toolName), len(output), utf8.RuneCountInString(output), strings.Count(output, "\n")+1)
}

func splitHeadTailByBytes(text string, headBytes, tailBytes int) (string, string) {
	if headBytes < 0 {
		headBytes = 0
	}
	if tailBytes < 0 {
		tailBytes = 0
	}
	if headBytes+tailBytes >= len(text) {
		return text, ""
	}
	headEnd := clampUTF8Boundary(text, headBytes)
	tailStart := clampUTF8Boundary(text, len(text)-tailBytes)
	if tailStart < headEnd {
		tailStart = headEnd
	}
	return text[:headEnd], text[tailStart:]
}

func clampUTF8Boundary(text string, idx int) int {
	if idx <= 0 {
		return 0
	}
	if idx >= len(text) {
		return len(text)
	}
	for idx > 0 && !utf8.RuneStart(text[idx]) {
		idx--
	}
	return idx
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
	latestUserIdx := latestProviderContextUserIndex(messages)
	if latestUserIdx >= 0 && tailStart > latestUserIdx {
		tailStart = latestUserIdx
	}
	if tailStart <= 0 || tailStart >= len(messages) {
		return messages, false
	}

	older := messages[:tailStart]
	tail := append([]types.ConversationMessage(nil), messages[tailStart:]...)
	protectedUserOffset := -1
	if latestUserIdx >= tailStart {
		protectedUserOffset = latestUserIdx - tailStart
	}
	reduced := providerContextSummaryPlusTail(older, tail)
	if estimate(reduced) <= maxTokens {
		return reduced, true
	}

	for len(tail) > 1 && estimate(reduced) > maxTokens {
		next, nextProtectedUserOffset, ok := dropProviderContextTailHeadProtectingUser(tail, protectedUserOffset)
		if !ok {
			break
		}
		tail = next
		protectedUserOffset = nextProtectedUserOffset
		reduced = providerContextSummaryPlusTail(older, tail)
	}
	return reduced, true
}

func latestProviderContextUserIndex(messages []types.ConversationMessage) int {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == types.MessageRoleUser {
			return i
		}
	}
	return -1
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
	next, _, ok := dropProviderContextTailHeadProtectingUser(tail, -1)
	if !ok {
		return tail
	}
	return next
}

func dropProviderContextTailHeadProtectingUser(tail []types.ConversationMessage, protectedUserOffset int) ([]types.ConversationMessage, int, bool) {
	if len(tail) <= 1 {
		return tail, protectedUserOffset, false
	}
	drop := providerContextTailHeadDropCount(tail)
	if protectedUserOffset >= 0 && protectedUserOffset < drop {
		return tail, protectedUserOffset, false
	}
	next := append([]types.ConversationMessage(nil), tail[drop:]...)
	if protectedUserOffset >= drop {
		protectedUserOffset -= drop
	}
	for len(next) > 1 && startsWithToolResult(next[0]) {
		if protectedUserOffset == 0 {
			break
		}
		next = next[1:]
		if protectedUserOffset > 0 {
			protectedUserOffset--
		}
	}
	if len(next) == 0 {
		next = tail[len(tail)-1:]
		if protectedUserOffset >= 0 {
			protectedUserOffset = 0
		}
	}
	return next, protectedUserOffset, true
}

func providerContextTailHeadDropCount(tail []types.ConversationMessage) int {
	if len(tail) <= 1 {
		return 0
	}
	if messageHasToolUse(tail[0]) && len(tail) > 2 && startsWithToolResult(tail[1]) {
		return 2
	}
	return 1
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
		case "tool_use":
			if block.ToolInput == "" {
				continue
			}
			input, ok := compactToolInputForProviderContext(block.ToolName, block.ToolInput, toolInputContextBudgetTokens(block.ToolName))
			if ok {
				if compactedBlocks == nil {
					compactedBlocks = append([]types.ContentBlock(nil), msg.Blocks...)
				}
				compactedBlocks[i].ToolInput = input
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

func toolInputContextBudgetTokens(toolName string) int {
	switch canonicalExecutorToolName(toolName) {
	case "write_file", "edit_file", "bash", "powershell", "cmd":
		return writeToolInputContextBudgetTokens
	default:
		return defaultToolInputContextBudgetTokens
	}
}

func compactToolInputForProviderContext(toolName, input string, maxTokens int) (string, bool) {
	return compactToolInput(toolName, input, maxTokens, "_compacted_for_provider_context", "provider context", "Historical tool input was compacted after execution to reduce repeated provider context. The local transcript keeps the executed turn, and the paired tool result contains the outcome.")
}

func compactToolInputForSessionHistory(toolName, input string, maxTokens int) (string, bool) {
	return compactToolInput(toolName, input, maxTokens, "_compacted_for_session_history", "session history", "Historical tool input was compacted after execution to reduce persisted session size. The live turn executed with the full original input.")
}

func compactToolInput(toolName, input string, maxTokens int, markerKey string, markerLabel string, noteText string) (string, bool) {
	if toolInputAlreadyCompacted(input) {
		return input, false
	}
	if maxTokens <= 0 {
		maxTokens = defaultToolInputContextBudgetTokens
	}
	maxChars := maxTokens * 4
	if utf8.RuneCountInString(input) <= maxChars {
		return input, false
	}

	var decoded interface{}
	if err := json.Unmarshal([]byte(input), &decoded); err == nil {
		compacted := compactToolInputJSONValue(toolName, decoded, maxChars, markerKey, markerLabel)
		if data, err := json.Marshal(compacted); err == nil && len(data) < len(input) {
			return string(data), true
		}
	}

	note := map[string]interface{}{
		markerKey:        true,
		"tool":           strings.TrimSpace(toolName),
		"original_chars": utf8.RuneCountInString(input),
		"note":           noteText,
	}
	data, err := json.Marshal(note)
	if err != nil {
		return input, false
	}
	return string(data), true
}

func toolInputAlreadyCompacted(input string) bool {
	return strings.Contains(input, "_compacted_for_provider_context") ||
		strings.Contains(input, "_compacted_for_session_history") ||
		strings.Contains(input, "tool input compacted for ")
}

func compactToolInputJSONValue(toolName string, value interface{}, maxChars int, markerKey string, markerLabel string) interface{} {
	switch v := value.(type) {
	case map[string]interface{}:
		result := make(map[string]interface{}, len(v)+3)
		for key, item := range v {
			switch typed := item.(type) {
			case string:
				result[key] = compactToolInputJSONString(toolName, key, typed, maxChars, markerLabel)
			default:
				result[key] = compactToolInputJSONValue(toolName, typed, maxChars, markerKey, markerLabel)
			}
		}
		result[markerKey] = true
		return result
	case []interface{}:
		result := make([]interface{}, len(v))
		for i, item := range v {
			result[i] = compactToolInputJSONValue(toolName, item, maxChars, markerKey, markerLabel)
		}
		return result
	case string:
		return compactToolInputJSONString(toolName, "", v, maxChars, markerLabel)
	default:
		return value
	}
}

func compactToolInputJSONString(toolName, key, value string, maxChars int, markerLabel string) string {
	if value == "" {
		return value
	}
	key = strings.ToLower(strings.TrimSpace(key))
	shouldCompact := false
	switch key {
	case "content", "old_string", "new_string", "oldstring", "newstring", "command", "stdin":
		shouldCompact = true
	default:
		switch canonicalExecutorToolName(toolName) {
		case "write_file", "edit_file", "bash", "powershell", "cmd":
			shouldCompact = utf8.RuneCountInString(value) > maxChars/2
		}
	}
	if !shouldCompact || utf8.RuneCountInString(value) <= maxChars/2 {
		return value
	}
	limit := maxChars / 2
	if limit < minToolResultHeadChars+minToolResultTailChars {
		limit = minToolResultHeadChars + minToolResultTailChars
	}
	originalChars := utf8.RuneCountInString(value)
	headChars := (limit * 2) / 3
	tailChars := limit - headChars
	if headChars+tailChars >= originalChars {
		return value
	}
	head, tail := splitHeadTailByRunes(value, originalChars, headChars, tailChars)
	return fmt.Sprintf("[tool input compacted for %s: original %d chars]\n--- preserved head ---\n%s\n\n--- omitted middle input ---\n\n--- preserved tail ---\n%s", markerLabel, originalChars, head, tail)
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
