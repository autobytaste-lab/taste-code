package session

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const compactContinuationPreamble = "This session is being continued from a previous conversation that ran out of context. The summary below covers the earlier portion of the conversation.\n\n"
const compactRecentMessagesNote = "Recent messages are preserved verbatim."
const compactDirectResumeInstruction = "Continue the conversation from where it left off without asking the user any further questions. Resume directly — do not acknowledge the summary, do not recap what was happening, and do not preface with continuation text."

// CompactionConfig controls automatic session compaction behavior.
type CompactionConfig struct {
	InputTokenThreshold uint32 `json:"input_token_threshold"`
	MaxTokens           uint32 `json:"max_tokens,omitempty"`
	MinTokens           uint32 `json:"min_tokens,omitempty"`
}

// AggressiveCompactionConfig controls aggressive compaction of oversized single messages.
type AggressiveCompactionConfig struct {
	MaxTokensToPreserve int `json:"max_tokens_to_preserve"`
	MinCharsAtStart     int `json:"min_chars_at_start"`
	MinCharsAtEnd       int `json:"min_chars_at_end"`
}

// DefaultAggressiveCompactionConfig returns defaults for aggressive compaction.
func DefaultAggressiveCompactionConfig() AggressiveCompactionConfig {
	return AggressiveCompactionConfig{
		MaxTokensToPreserve: 2000, // ~8KB of text
		MinCharsAtStart:     500,
		MinCharsAtEnd:       300,
	}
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
	Summary             string `json:"summary"`
	FormattedSummary    string `json:"formatted_summary"`
	RemovedMessageCount int    `json:"removed_message_count"`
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

	// Fix compaction boundary for tool pairs: ensure we don't split a tool-use / tool-result pair.
	toSummarize = fixToolPairBoundary(toSummarize, kept)

	// Generate rich summary from summarized messages
	rawSummary := generateRichSummary(toSummarize)

	// Merge with existing compacted summary if present
	existingSummary := extractExistingCompactedSummary(session)
	summary := mergeCompactSummaries(existingSummary, rawSummary)
	formattedSummary := formatCompactSummary(summary)

	// Build compacted message list: [system_prompt_if_any, summary, kept_messages]
	var result []types.ConversationMessage

	// Preserve system prompt if present at the start
	if len(toSummarize) > 0 && toSummarize[0].Role == types.MessageRoleSystem {
		result = append(result, toSummarize[0])
		toSummarize = toSummarize[1:]
	}

	// Add compacted summary as a system message with continuation preamble
	continuation := getCompactContinuationMessage(summary, true, len(kept) > 0)
	result = append(result, types.NewSystem([]types.ContentBlock{{Type: "text", Text: continuation}}))

	// Append kept messages
	result = append(result, kept...)

	// Update session
	session.Messages = result
	session.RecordCompaction(summary, len(toSummarize))

	return &CompactResult{
		Summary:             summary,
		FormattedSummary:    formattedSummary,
		RemovedMessageCount: len(toSummarize),
	}, nil
}

// fixToolPairBoundary walks back the compaction boundary to avoid splitting tool-use / tool-result pairs.
func fixToolPairBoundary(toSummarize []types.ConversationMessage, kept []types.ConversationMessage) []types.ConversationMessage {
	if len(kept) == 0 || len(toSummarize) == 0 {
		return toSummarize
	}

	firstKept := kept[0]
	// If the first preserved message is a tool-result, check if its paired assistant tool-use was removed.
	if !firstKept.HasToolResult() {
		return toSummarize
	}

	// Check the last summarized message for ToolUse blocks.
	lastSummary := toSummarize[len(toSummarize)-1]
	hasToolUse := false
	for _, block := range lastSummary.Blocks {
		if block.Type == "tool_use" {
			hasToolUse = true
			break
		}
	}

	if hasToolUse {
		// Pair is intact — move the assistant turn with ToolUse into kept.
		return append(toSummarize[:len(toSummarize)-1], lastSummary)
	}

	// Preceding message has no ToolUse but we have a ToolResult — orphaned pair, walk back further.
	if len(toSummarize) < 2 {
		return toSummarize
	}
	_ = append([]types.ConversationMessage{toSummarize[len(toSummarize)-2], toSummarize[len(toSummarize)-1]}, kept...) // keep for debugging if needed
	return toSummarize[:len(toSummarize)-2]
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

// generateRichSummary creates a detailed summary from a set of messages, including
// message counts, tools mentioned, recent requests, pending work, key files, current work, conclusions, and timeline.
func generateRichSummary(messages []types.ConversationMessage) string {
	if len(messages) == 0 {
		return "<summary>No context to summarize.</summary>"
	}

	userCount := 0
	assistantCount := 0
	toolCount := 0
	var toolNames []string

	for _, msg := range messages {
		switch msg.Role {
		case types.MessageRoleUser:
			userCount++
		case types.MessageRoleAssistant:
			assistantCount++
		case types.MessageRoleTool:
			toolCount++
		}

		for _, block := range msg.Blocks {
			switch block.Type {
			case "tool_use":
				if !contains(toolNames, block.ToolName) {
					toolNames = append(toolNames, block.ToolName)
				}
			case "tool_result":
				if !contains(toolNames, block.ToolName) {
					toolNames = append(toolNames, block.ToolName)
				}
			}
		}
	}

	sortStrings(toolNames)

	var lines []string
	lines = append(lines, "<summary>")
	lines = append(lines, "Conversation summary:")
	lines = append(lines, fmt.Sprintf("- Scope: %d earlier messages compacted (user=%d, assistant=%d, tool=%d).", len(messages), userCount, assistantCount, toolCount))

	if len(toolNames) > 0 {
		lines = append(lines, fmt.Sprintf("- Tools mentioned: %s.", strings.Join(toolNames, ", ")))
	}

	// Recent user requests (last 3)
	recentUserRequests := collectRecentRoleSummaries(messages, types.MessageRoleUser, 3)
	if len(recentUserRequests) > 0 {
		lines = append(lines, "- Recent user requests:")
		for _, req := range recentUserRequests {
			lines = append(lines, fmt.Sprintf("  - %s", req))
		}
	}

	// Pending work detection
	pendingWork := inferPendingWork(messages)
	if len(pendingWork) > 0 {
		lines = append(lines, "- Pending work:")
		for _, item := range pendingWork {
			lines = append(lines, fmt.Sprintf("  - %s", item))
		}
	}

	// Key files referenced
	keyFiles := collectKeyFiles(messages)
	if len(keyFiles) > 0 {
		lines = append(lines, fmt.Sprintf("- Key files referenced: %s.", strings.Join(keyFiles, ", ")))
	}

	// Current work inference
	currentWork := inferCurrentWork(messages)
	if currentWork != "" {
		lines = append(lines, fmt.Sprintf("- Current work: %s", currentWork))
	}

	// Assistant conclusions
	conclusions := extractAssistantConclusions(messages)
	if len(conclusions) > 0 {
		lines = append(lines, "- Key assistant conclusions:")
		for _, c := range conclusions {
			lines = append(lines, fmt.Sprintf("  - %s", c))
		}
	}

	// Timeline
	lines = append(lines, "- Key timeline:")
	for _, msg := range messages {
		role := roleString(msg.Role)
		content := summarizeBlocks(msg.Blocks)
		lines = append(lines, fmt.Sprintf("  - %s: %s", role, content))
	}

	lines = append(lines, "</summary>")
	return strings.Join(lines, "\n")
}

// formatCompactSummary normalizes a compaction summary into user-facing continuation text.
func formatCompactSummary(summary string) string {
	// Strip <analysis> blocks
	stripped := stripTagBlock(summary, "analysis")

	// Replace <summary>...</summary> with formatted version
	if idx := strings.Index(stripped, "<summary>"); idx >= 0 {
		closeIdx := strings.Index(stripped[idx:], "</summary>")
		if closeIdx > 0 {
			content := stripped[idx+len("<summary>") : idx+closeIdx]
			stripped = stripped[:idx] + "Summary:\n" + content + stripped[idx+closeIdx+len("</summary>"):]
		}
	}

	return collapseBlankLines(strings.TrimSpace(stripped))
}

// getCompactContinuationMessage builds the synthetic system message used after session compaction.
func getCompactContinuationMessage(summary string, suppressFollowUpQuestions bool, recentMessagesPreserved bool) string {
	var sb strings.Builder
	sb.WriteString(compactContinuationPreamble)
	sb.WriteString(formatCompactSummary(summary))

	if recentMessagesPreserved {
		sb.WriteString("\n\n")
		sb.WriteString(compactRecentMessagesNote)
	}

	if suppressFollowUpQuestions {
		sb.WriteByte('\n')
		sb.WriteString(compactDirectResumeInstruction)
	}

	return sb.String()
}

// mergeCompactSummaries merges an existing summary with a new one for chained compactions.
func mergeCompactSummaries(existingSummary, newSummary string) string {
	if existingSummary == "" {
		return newSummary
	}

	previousHighlights := extractSummaryHighlights(existingSummary)
	newFormatted := formatCompactSummary(newSummary)
	newHighlights := extractSummaryHighlights(newFormatted)
	newTimeline := extractSummaryTimeline(newFormatted)

	var lines []string
	lines = append(lines, "<summary>")
	lines = append(lines, "Conversation summary:")

	if len(previousHighlights) > 0 {
		lines = append(lines, "- Previously compacted context:")
		for _, line := range previousHighlights {
			lines = append(lines, fmt.Sprintf("  %s", line))
		}
	}

	if len(newHighlights) > 0 {
		lines = append(lines, "- Newly compacted context:")
		for _, line := range newHighlights {
			lines = append(lines, fmt.Sprintf("  %s", line))
		}
	}

	if len(newTimeline) > 0 {
		lines = append(lines, "- Key timeline:")
		for _, line := range newTimeline {
			lines = append(lines, fmt.Sprintf("  %s", line))
		}
	}

	lines = append(lines, "</summary>")
	return strings.Join(lines, "\n")
}

// extractExistingCompactedSummary extracts the summary from an existing compacted session.
func extractExistingCompactedSummary(session *Session) string {
	if len(session.Messages) == 0 {
		return ""
	}
	msg := session.Messages[0]
	for _, block := range msg.Blocks {
		if block.Type == "text" && strings.Contains(block.Text, "<summary>") {
			return extractTagBlock(block.Text, "summary")
		}
	}
	return ""
}

// Helper functions for rich summary generation.

func summarizeBlocks(blocks []types.ContentBlock) string {
	var parts []string
	for _, block := range blocks {
		parts = append(parts, summarizeBlock(block))
	}
	return strings.Join(parts, " | ")
}

func summarizeBlock(block types.ContentBlock) string {
	switch block.Type {
	case "text":
		return truncateSummary(block.Text, 160)
	case "tool_use":
		input := block.ToolInput
		if len(input) > 80 {
			input = input[:80] + "…"
		}
		return fmt.Sprintf("tool_use %s(%s)", block.ToolName, input)
	case "tool_result":
		output := block.Output
		if len(output) > 160 {
			output = output[:160] + "…"
		}
		prefix := ""
		if block.IsError {
			prefix = "error "
		}
		return fmt.Sprintf("tool_result %s:%s%s", block.ToolName, prefix, output)
	default:
		return block.Type
	}
}

func collectRecentRoleSummaries(messages []types.ConversationMessage, role types.MessageRole, limit int) []string {
	var result []string
	filtered := make([]types.ConversationMessage, 0)
	for _, msg := range messages {
		if msg.Role == role {
			filtered = append(filtered, msg)
		}
	}

	// Take last N
	start := len(filtered) - limit
	if start < 0 {
		start = 0
	}
	for i := start; i < len(filtered); i++ {
		text := firstTextBlock(&filtered[i])
		if text != "" {
			result = append(result, truncateSummary(text, 160))
		}
	}
	return result
}

func inferPendingWork(messages []types.ConversationMessage) []string {
	var result []string
	for i := len(messages) - 1; i >= 0 && len(result) < 3; i-- {
		text := firstTextBlock(&messages[i])
		if text == "" {
			continue
		}
		lowered := strings.ToLower(text)
		if containsAny(lowered, "todo", "next", "pending", "follow up", "remaining") {
			result = append(result, truncateSummary(text, 160))
		}
	}

	// Reverse to maintain chronological order
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

func collectKeyFiles(messages []types.ConversationMessage) []string {
	var files []string
	interestingExts := map[string]bool{
		"rs": true, "ts": true, "tsx": true, "js": true, "json": true, "md": true,
	}

	for _, msg := range messages {
		content := ""
		switch msg.Role {
		case types.MessageRoleUser:
			content = msg.TextContent()
		case types.MessageRoleAssistant:
			for _, block := range msg.Blocks {
				if block.Type == "text" {
					content += block.Text + " "
				} else if block.Type == "tool_use" {
					content += block.ToolInput + " "
				} else if block.Type == "tool_result" {
					content += block.Output + " "
				}
			}
		case types.MessageRoleTool:
			for _, block := range msg.Blocks {
				if block.Type == "text" {
					content += block.Text + " "
				}
			}
		}

		for _, token := range strings.Fields(content) {
			candidate := trimPunctuation(token)
			if hasInterestingExtension(candidate, interestingExts) && strings.ContainsRune(candidate, '/') {
				files = append(files, candidate)
			}
		}
	}

	sortStringsUnique(files)
	return files[:min(len(files), 8)]
}

func inferCurrentWork(messages []types.ConversationMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		msg := &messages[i]
		if msg.Role != types.MessageRoleAssistant {
			continue
		}
		text := firstTextBlock(msg)
		if strings.TrimSpace(text) != "" {
			return truncateSummary(text, 200)
		}
	}
	return ""
}

func firstTextBlock(msg *types.ConversationMessage) string {
	for _, block := range msg.Blocks {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			return block.Text
		}
	}
	return ""
}

func hasInterestingExtension(candidate string, exts map[string]bool) bool {
	ext := filepath.Ext(candidate)
	if ext == "" {
		return false
	}
	ext = strings.ToLower(ext[1:]) // remove leading dot
	return exts[strings.TrimLeftFunc(ext, func(r rune) bool { return r == '.' })]
}

func trimPunctuation(s string) string {
	runes := []rune(s)
	start := 0
	for start < len(runes) && unicode.IsOneOf(nil, runes[start]) || isPunct(runes[start]) {
		start++
	}
	end := len(runes)
	for end > start && isPunct(runes[end-1]) {
		end--
	}
	return string(runes[start:end])
}

func isPunct(c rune) bool {
	return strings.ContainsRune(",.:(;)'\"`)", c)
}

func extractAssistantConclusions(messages []types.ConversationMessage) []string {
	var conclusions []string
	for i := len(messages) - 1; i >= 0 && len(conclusions) < 5; i-- {
		msg := &messages[i]
		if msg.Role != types.MessageRoleAssistant {
			continue
		}
		for _, block := range msg.Blocks {
			if block.Type == "text" && len(block.Text) > 60 {
				text := block.Text
				if len(text) > 300 {
					runes := []rune(text)
					text = string(runes[:300]) + "…"
				}
				conclusions = append(conclusions, text)
			}
		}
	}

	// Reverse to maintain chronological order
	for i, j := 0, len(conclusions)-1; i < j; i, j = i+1, j-1 {
		conclusions[i], conclusions[j] = conclusions[j], conclusions[i]
	}
	return conclusions
}

func extractSummaryHighlights(summary string) []string {
	var highlights []string
	inSection := false
	currentSection := ""

	for _, line := range strings.Split(summary, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "- ") {
			content := strings.TrimPrefix(line, "- ")
			if !inSection {
				currentSection = content
				inSection = true
			} else {
				highlights = append(highlights, currentSection+":"+content)
			}
		} else if inSection && (strings.HasPrefix(line, "  -") || strings.HasPrefix(line, "    ")) {
			content := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "  "), "-"))
			highlights = append(highlights, currentSection+":"+content)
		} else if line == "" || strings.HasPrefix(line, "<summary>") || strings.HasPrefix(line, "</summary>") || line == "Conversation summary:" {
			inSection = false
		}
	}

	return highlights
}

func extractSummaryTimeline(summary string) []string {
	var timeline []string
	inTimeline := false

	for _, line := range strings.Split(summary, "\n") {
		line = strings.TrimSpace(line)
		if line == "- Key timeline:" {
			inTimeline = true
			continue
		}
		if inTimeline {
			if strings.HasPrefix(line, "  - ") {
				timeline = append(timeline, strings.TrimPrefix(line, "  - "))
			} else if line != "" && !strings.HasPrefix(line, "<summary>") {
				inTimeline = false
			}
		}
	}

	return timeline
}

// Utility functions.

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func roleString(role types.MessageRole) string {
	switch role {
	case types.MessageRoleSystem:
		return "system"
	case types.MessageRoleUser:
		return "user"
	case types.MessageRoleAssistant:
		return "assistant"
	case types.MessageRoleTool:
		return "tool"
	default:
		return string(role)
	}
}

func truncateSummary(content string, maxChars int) string {
	runes := []rune(content)
	if len(runes) <= maxChars {
		return content
	}
	return string(runes[:maxChars]) + "…"
}

func stripTagBlock(text, tag string) string {
	for {
		startIdx := strings.Index(text, "<"+tag+">")
		if startIdx < 0 {
			break
		}
		endIdx := strings.Index(text[startIdx:], "</"+tag+">")
		if endIdx < 0 {
			break
		}
		text = text[:startIdx] + text[startIdx+len("<"+tag+">")+endIdx+len("</"+tag+">"):]
	}
	return text
}

func extractTagBlock(text, tag string) string {
	startIdx := strings.Index(text, "<"+tag+">")
	if startIdx < 0 {
		return ""
	}
	endIdx := strings.Index(text[startIdx:], "</"+tag+">")
	if endIdx < 0 {
		return ""
	}
	return text[startIdx+len("<"+tag+">") : startIdx+endIdx]
}

func collapseBlankLines(s string) string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		lines = append(lines, line)
	}

	var result []string
	lastEmpty := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			if !lastEmpty {
				result = append(result, "")
			}
			lastEmpty = true
		} else {
			result = append(result, line)
			lastEmpty = false
		}
	}

	return strings.Join(result, "\n")
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func sortStringsUnique(s []string) {
	sortStrings(s)
	dedup := make([]string, 0, len(s))
	for _, item := range s {
		if len(dedup) == 0 || dedup[len(dedup)-1] != item {
			dedup = append(dedup, item)
		}
	}
	copy(s, dedup)
	for i := len(dedup); i < len(s); i++ {
		s[i] = ""
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// CheckForOversizedFirstInput checks if the first user input is oversized.
func CheckForOversizedFirstInput(session *Session, maxSingleMessageTokens int) (int, bool) {
	if len(session.Messages) == 0 {
		return 0, false
	}

	for _, msg := range session.Messages {
		if msg.Role != types.MessageRoleUser {
			continue
		}
		tokens := estimateMessageTokens(msg)
		if tokens > maxSingleMessageTokens {
			return tokens, true
		}
		break // Only check the first user message
	}

	return 0, false
}

// HandleOversizedFirstInput truncates an oversized session to fit within limits.
func HandleOversizedFirstInput(session *Session, config AggressiveCompactionConfig) {
	if len(session.Messages) == 0 {
		return
	}

	for i := range session.Messages {
		msg := &session.Messages[i]
		if msg.Role != types.MessageRoleUser || !msg.HasText() {
			continue
		}

		totalChars := 0
		for _, block := range msg.Blocks {
			if block.Type == "text" {
				totalChars += len(block.Text)
			}
		}

		tokensPerChar := 4 // rough estimate
		maxChars := config.MaxTokensToPreserve * tokensPerChar

		if totalChars <= maxChars {
			return
		}

		minStart := config.MinCharsAtStart
		minEnd := config.MinCharsAtEnd

		if minStart+minEnd >= totalChars {
			continue // Can't meaningfully truncate
		}

		endStart := min(totalChars-minEnd, maxChars-minEnd)
		if endStart < minStart {
			endStart = minStart
		}

		startPart := msg.Blocks[0].Text[:minStart]
		endPart := msg.Blocks[0].Text[endStart:]
		msg.Blocks[0].Text = startPart + "\n\n... [truncated for brevity] ...\n\n" + endPart
		break
	}
}
