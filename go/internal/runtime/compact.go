// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// CompactionConfig controls when/how a session is compacted via LLM summarization with message pruning and continuation preamble to resume seamlessly after compaction.
package runtime

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	compactContinuationPreamble    = "This session is being continued from a previous conversation that ran out of context. The summary below covers the earlier portion of the conversation.\n\n"
	compactRecentMessagesNote      = "Recent messages are preserved verbatim."
	compactDirectResumeInstruction = "Continue the conversation from where it left off without asking the user any further questions. Resume directly — do not acknowledge the summary, do not recap what was happening, and do not preface with continuation text."
	maxCompactSummaryHighlights    = 8
	maxCompactSummaryTimeline      = 6
)

// CompactionConfig controls when and how a session is compacted.
type CompactionConfig struct {
	PreserveRecentMessages int `json:"preserve_recent_messages"`
	MaxEstimatedTokens     int `json:"max_estimated_tokens"`
}

// DefaultCompactionConfig implements the default compaction config operation.
func DefaultCompactionConfig() CompactionConfig {
	return CompactionConfig{
		PreserveRecentMessages: 8,
		MaxEstimatedTokens:     6_000,
	}
}

// AggressiveCompactionConfig controls compaction of oversized single messages.
type AggressiveCompactionConfig struct {
	MaxTokensToPreserve int `json:"max_tokens_to_preserve"`
	MinCharsAtStart     int `json:"min_chars_at_start"`
	MinCharsAtEnd       int `json:"min_chars_at_end"`
}

// DefaultAggressiveCompactionConfig implements the default aggressive compaction config operation.
func DefaultAggressiveCompactionConfig() AggressiveCompactionConfig {
	return AggressiveCompactionConfig{
		MaxTokensToPreserve: 2_000,
		MinCharsAtStart:     500,
		MinCharsAtEnd:       300,
	}
}

// CompactionResult is the outcome of compacting a session.
type CompactionResult struct {
	Summary             string           `json:"summary"`
	FormattedSummary    string           `json:"formatted_summary"`
	CompactedSession    *session.Session `json:"compacted_session"`
	RemovedMessageCount int              `json:"removed_message_count"`
}

// EstimateSessionTokens roughly estimates the token footprint of a session transcript.
func EstimateSessionTokens(s *session.Session) int {
	total := 0
	for _, msg := range s.Messages {
		total += estimateMessageTokens(msg)
	}
	return total
}

// ShouldCompact returns true when the session exceeds the configured compaction budget.
func ShouldCompact(s *session.Session, cfg CompactionConfig) bool {
	prefixLen := compactedSummaryPrefixLen(s)
	compactable := s.Messages[prefixLen:]

	if len(compactable) <= cfg.PreserveRecentMessages {
		return false
	}
	tokenSum := 0
	for _, msg := range compactable {
		tokenSum += estimateMessageTokens(msg)
	}
	return tokenSum >= cfg.MaxEstimatedTokens
}

// FormatCompactSummary normalizes a compaction summary into user-facing continuation text.
func FormatCompactSummary(summary string) string {
	withoutAnalysis := stripTagBlock(summary, "analysis")
	formatted := withoutAnalysis
	if content := extractTagBlock(withoutAnalysis, "summary"); content != "" {
		formatted = strings.Replace(withoutAnalysis,
			fmt.Sprintf("<summary>%s</summary>", content),
			fmt.Sprintf("Summary:\n%s", strings.TrimSpace(content)), 1)
	}
	return strings.TrimRight(collapseBlankLines(formatted), "\n")
}

// GetCompactContinuationMessage builds the synthetic system message after compaction.
func GetCompactContinuationMessage(summary string, suppressFollowUpQuestions bool, recentMessagesPreserved bool) string {
	base := fmt.Sprintf("%s%s", compactContinuationPreamble, FormatCompactSummary(summary))
	if recentMessagesPreserved {
		base += "\n\n" + compactRecentMessagesNote
	}
	if suppressFollowUpQuestions {
		base += "\n" + compactDirectResumeInstruction
	}
	return base
}

// CompactSession compacts a session by summarizing older messages and preserving the recent tail.
func CompactSession(s *session.Session, cfg CompactionConfig) CompactionResult {
	if !ShouldCompact(s, cfg) {
		cloned := cloneSession(s)
		return CompactionResult{
			CompactedSession: cloned,
		}
	}

	prefixLen := compactedSummaryPrefixLen(s)
	existingSummary := extractExistingCompactedSummary(s.Messages[0])

	rawKeepFrom := len(s.Messages) - cfg.PreserveRecentMessages
	if rawKeepFrom < 0 {
		rawKeepFrom = 0
	}

	// Walk back to avoid splitting a ToolUse/ToolResult pair at the boundary.
	keepFrom := rawKeepFrom
	for keepFrom > 0 && keepFrom > prefixLen {
		firstPreserved := &s.Messages[keepFrom]
		startsWithToolResult := len(firstPreserved.Blocks) > 0 && firstPreserved.Blocks[0].Type == "tool_result"
		if !startsWithToolResult {
			break
		}
		// Walk back one more to include the assistant turn with ToolUse.
		keepFrom--
	}

	removed := s.Messages[prefixLen:keepFrom]
	preserved := make([]types.ConversationMessage, len(s.Messages)-keepFrom)
	copy(preserved, s.Messages[keepFrom:])

	newSummaryText := summarizeMessages(removed)
	summary := mergeCompactSummaries(existingSummary, newSummaryText)
	formattedSummary := FormatCompactSummary(summary)
	continuation := GetCompactContinuationMessage(summary, true, len(preserved) > 0)

	compactedMessages := make([]types.ConversationMessage, 1+len(preserved))
	compactedMessages[0] = types.NewSystem([]types.ContentBlock{types.NewTextBlock(continuation)})
	copy(compactedMessages[1:], preserved)

	cloned := cloneSession(s)
	cloned.Messages = compactedMessages
	cloned.RecordCompaction(summary, len(removed))

	return CompactionResult{
		Summary:             summary,
		FormattedSummary:    formattedSummary,
		CompactedSession:    cloned,
		RemovedMessageCount: len(removed),
	}
}

// CheckForOversizedFirstInput checks if a session has an oversized first user input.
func CheckForOversizedFirstInput(s *session.Session, maxSingleMessageTokens int) int {
	prefixLen := compactedSummaryPrefixLen(s)
	for _, msg := range s.Messages[prefixLen:] {
		if msg.Role == types.MessageRoleUser || msg.Role == types.MessageRoleAssistant {
			tokens := estimateMessageTokens(msg)
			if tokens > maxSingleMessageTokens {
				return tokens
			}
		}
	}
	return 0
}

// TruncateTextBlock truncates an oversized text block to fit within token budget.
func TruncateTextBlock(text string, cfg AggressiveCompactionConfig) string {
	estimatedTokens := len(text)/4 + 1
	if estimatedTokens <= cfg.MaxTokensToPreserve {
		return text
	}

	maxChars := cfg.MaxTokensToPreserve * 4
	if len([]rune(text)) <= maxChars {
		return text
	}

	startBudget := cfg.MinCharsAtStart
	if startBudget > maxChars/2 {
		startBudget = maxChars / 2
	}
	endBudget := cfg.MinCharsAtEnd
	remaining := maxChars - startBudget
	if endBudget > remaining {
		endBudget = remaining
	}

	runes := []rune(text)
	totalLen := len(runes)

	var sb strings.Builder
	sb.WriteString(string(runes[:startBudget]))
	sb.WriteString(" ...[content truncated to fit context window]... ")
	endStart := totalLen - endBudget
	if endStart < 0 {
		endStart = 0
	}
	sb.WriteString(string(runes[endStart:]))
	return sb.String()
}

// HandleOversizedFirstInput creates a compacted session when the first user input is too large.
func HandleOversizedFirstInput(s *session.Session, cfg AggressiveCompactionConfig) *session.Session {
	prefixLen := compactedSummaryPrefixLen(s)
	for idx, msg := range s.Messages[prefixLen:] {
		if msg.Role != types.MessageRoleUser {
			continue
		}
		msgTokens := estimateMessageTokens(msg)
		if msgTokens <= cfg.MaxTokensToPreserve {
			continue
		}

		cloned := cloneSession(s)
		realIdx := idx + prefixLen
		for j := range cloned.Messages[realIdx].Blocks {
			if cloned.Messages[realIdx].Blocks[j].Type == "text" {
				cloned.Messages[realIdx].Blocks[j].Text = TruncateTextBlock(cloned.Messages[realIdx].Blocks[j].Text, cfg)
			}
		}

		truncationNote := "NOTE: Your initial input was very large and has been truncated to fit within context limits. \n\nThe beginning and end of your message have been preserved. If you need to discuss specific portions that were removed, please provide them separately or break your request into smaller parts."
		systemMsg := types.NewSystem([]types.ContentBlock{types.NewTextBlock(truncationNote)})

		newMessages := make([]types.ConversationMessage, 0, len(cloned.Messages)+1)
		newMessages = append(newMessages, cloned.Messages[:realIdx]...)
		newMessages = append(newMessages, systemMsg)
		newMessages = append(newMessages, cloned.Messages[realIdx:]...)
		cloned.Messages = newMessages

		return cloned
	}
	return nil
}

// --- helpers ---

func cloneSession(s *session.Session) *session.Session {
	result := &session.Session{
		Version:     s.Version,
		SessionID:   s.SessionID,
		CreatedAtMS: s.CreatedAtMS,
		UpdatedAtMS: s.UpdatedAtMS,
		Model:       s.Model,
		Messages:    make([]types.ConversationMessage, len(s.Messages)),
	}
	copy(result.Messages, s.Messages)
	if s.Compaction != nil {
		result.Compaction = &session.SessionCompaction{
			Count:               s.Compaction.Count,
			RemovedMessageCount: s.Compaction.RemovedMessageCount,
			Summary:             s.Compaction.Summary,
		}
	}
	if s.ForkInfo != nil {
		fn := *s.ForkInfo.BranchName
		result.ForkInfo = &session.SessionFork{
			ParentSessionID: s.ForkInfo.ParentSessionID,
			BranchName:      &fn,
		}
	}
	return result
}

// compactedSummaryPrefixLen implements the compacted summary prefix len operation.
func compactedSummaryPrefixLen(s *session.Session) int {
	if len(s.Messages) == 0 {
		return 0
	}
	if extractExistingCompactedSummary(s.Messages[0]) != "" {
		return 1
	}
	return 0
}

// estimateMessageTokens implements the estimate message tokens operation.
func estimateMessageTokens(msg types.ConversationMessage) int {
	total := 0
	for _, b := range msg.Blocks {
		switch b.Type {
		case "text":
			total += len(b.Text)/4 + 1
		case "tool_use":
			total += (len(b.ToolName)+len(b.ToolInput))/4 + 1
		case "tool_result":
			total += (len(b.ToolName)+len(b.Output))/4 + 1
		}
	}
	return total
}

// extractTagBlock implements the extract tag block operation.
func extractTagBlock(content, tag string) string {
	start := fmt.Sprintf("<%s>", tag)
	end := fmt.Sprintf("</%s>", tag)
	i := strings.Index(content, start)
	if i < 0 {
		return ""
	}
	i += len(start)
	j := strings.Index(content[i:], end)
	if j < 0 {
		return ""
	}
	return content[i : i+j]
}

// stripTagBlock implements the strip tag block operation.
func stripTagBlock(content, tag string) string {
	start := fmt.Sprintf("<%s>", tag)
	end := fmt.Sprintf("</%s>", tag)
	si := strings.Index(content, start)
	if si < 0 {
		return content
	}
	ei := strings.Index(content[si:], end)
	if ei < 0 {
		return content
	}
	ei += si + len(end)
	var sb strings.Builder
	sb.WriteString(content[:si])
	sb.WriteString(content[ei:])
	return sb.String()
}

// extractExistingCompactedSummary implements the extract existing compacted summary operation.
func extractExistingCompactedSummary(msg types.ConversationMessage) string {
	if msg.Role != types.MessageRoleSystem {
		return ""
	}
	text := firstTextBlock(&msg)
	if text == "" {
		return ""
	}
	suffix := strings.TrimPrefix(text, compactContinuationPreamble)
	if suffix == text {
		return ""
	}
	parts := strings.SplitN(suffix, fmt.Sprintf("\n\n%s", compactRecentMessagesNote), 2)
	suffix = parts[0]
	parts = strings.SplitN(suffix, fmt.Sprintf("\n%s", compactDirectResumeInstruction), 2)
	suffix = parts[0]
	return strings.TrimSpace(suffix)
}

// summarizeBlock implements the summarize block operation.
func summarizeBlock(block types.ContentBlock) string {
	var raw string
	switch block.Type {
	case "text":
		raw = block.Text
	case "tool_use":
		raw = fmt.Sprintf("tool_use %s(%s)", block.ToolName, block.ToolInput)
	case "tool_result":
		errPrefix := ""
		if block.IsError {
			errPrefix = "error "
		}
		raw = fmt.Sprintf("tool_result %s: %s%s", block.ToolName, errPrefix, block.Output)
	default:
		raw = ""
	}
	return truncateSummary(raw, 160)
}

// summarizeMessages implements the summarize messages operation.
func summarizeMessages(messages []types.ConversationMessage) string {
	userCount := 0
	assistantCount := 0
	toolCount := 0
	for _, m := range messages {
		switch m.Role {
		case types.MessageRoleUser:
			userCount++
		case types.MessageRoleAssistant:
			assistantCount++
		case types.MessageRoleTool:
			toolCount++
		}
	}

	var toolNames []string
	for _, m := range messages {
		for _, b := range m.Blocks {
			switch b.Type {
			case "tool_use":
				toolNames = append(toolNames, b.ToolName)
			case "tool_result":
				toolNames = append(toolNames, b.ToolName)
			}
		}
	}
	sort.Strings(toolNames)
	var deduped []string
	for i, n := range toolNames {
		if i == 0 || n != toolNames[i-1] {
			deduped = append(deduped, n)
		}
	}
	toolNames = deduped

	lines := []string{
		"<summary>",
		"Conversation summary:",
		fmt.Sprintf("- Scope: %d earlier messages compacted (user=%d, assistant=%d, tool=%d).",
			len(messages), userCount, assistantCount, toolCount),
	}

	if len(toolNames) > 0 {
		lines = append(lines, fmt.Sprintf("- Tools mentioned: %s.", strings.Join(toolNames, ", ")))
	}

	recentUserRequests := collectRecentRoleSummaries(messages, types.MessageRoleUser, 3)
	if len(recentUserRequests) > 0 {
		lines = append(lines, "- Recent user requests:")
		for _, r := range recentUserRequests {
			lines = append(lines, fmt.Sprintf("  - %s", r))
		}
	}

	pendingWork := inferPendingWork(messages)
	if len(pendingWork) > 0 {
		lines = append(lines, "- Pending work:")
		for _, p := range pendingWork {
			lines = append(lines, fmt.Sprintf("  - %s", p))
		}
	}

	keyFiles := collectKeyFiles(messages)
	if len(keyFiles) > 0 {
		lines = append(lines, fmt.Sprintf("- Key files referenced: %s.", strings.Join(keyFiles, ", ")))
	}

	currentWork := inferCurrentWork(messages)
	if currentWork != "" {
		lines = append(lines, fmt.Sprintf("- Current work: %s", currentWork))
	}

	conclusions := extractAssistantConclusions(messages)
	if len(conclusions) > 0 {
		lines = append(lines, "- Key assistant conclusions:")
		for _, c := range conclusions {
			lines = append(lines, fmt.Sprintf("  - %s", c))
		}
	}

	lines = append(lines, "- Key timeline:")
	for _, m := range messages {
		roleStr := ""
		switch m.Role {
		case types.MessageRoleSystem:
			roleStr = "system"
		case types.MessageRoleUser:
			roleStr = "user"
		case types.MessageRoleAssistant:
			roleStr = "assistant"
		case types.MessageRoleTool:
			roleStr = "tool"
		}
		content := summarizeBlocks(m.Blocks)
		lines = append(lines, fmt.Sprintf("  - %s: %s", roleStr, content))
	}

	lines = append(lines, "</summary>")
	return strings.Join(lines, "\n")
}

// mergeCompactSummaries implements the merge compact summaries operation.
func mergeCompactSummaries(existingSummary string, newSummary string) string {
	if existingSummary == "" {
		return boundedCompactSummary(newSummary)
	}

	previousHighlights := limitSummaryHighlights(extractSummaryHighlights(existingSummary), maxCompactSummaryHighlights)
	newFormatted := FormatCompactSummary(newSummary)
	newHighlights := limitSummaryHighlights(extractSummaryHighlights(newFormatted), maxCompactSummaryHighlights)
	newTimeline := limitSummaryHighlights(extractSummaryTimeline(newFormatted), maxCompactSummaryTimeline)

	lines := []string{"<summary>", "Conversation summary:"}
	if len(previousHighlights) > 0 {
		lines = append(lines, "- Previously compacted context:")
		for _, h := range previousHighlights {
			lines = append(lines, fmt.Sprintf("  %s", h))
		}
	}
	if len(newHighlights) > 0 {
		lines = append(lines, "- Newly compacted context:")
		for _, h := range newHighlights {
			lines = append(lines, fmt.Sprintf("  %s", h))
		}
	}
	if len(newTimeline) > 0 {
		lines = append(lines, "- Key timeline:")
		for _, t := range newTimeline {
			lines = append(lines, fmt.Sprintf("  %s", t))
		}
	}
	lines = append(lines, "</summary>")
	return boundedCompactSummary(strings.Join(lines, "\n"))
}

func boundedCompactSummary(summary string) string {
	formatted := strings.TrimSpace(FormatCompactSummary(summary))
	formatted = strings.TrimPrefix(formatted, "Summary:\n")
	formatted = strings.TrimSpace(formatted)
	if formatted == "" {
		return "<summary>No context to summarize.</summary>"
	}
	return "<summary>\n" + strings.TrimSpace(CompressSummaryText(formatted)) + "\n</summary>"
}

// firstTextBlock implements the first text block operation.
func firstTextBlock(msg *types.ConversationMessage) string {
	for _, b := range msg.Blocks {
		if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
			return b.Text
		}
	}
	return ""
}

// collectRecentRoleSummaries implements the collect recent role summaries operation.
func collectRecentRoleSummaries(messages []types.ConversationMessage, role types.MessageRole, limit int) []string {
	var result []string
	for i := len(messages) - 1; i >= 0 && len(result) < limit; i-- {
		if messages[i].Role == role {
			text := firstTextBlock(&messages[i])
			if text != "" {
				result = append(result, truncateSummary(text, 160))
			}
		}
	}
	// Reverse to maintain chronological order
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

// inferPendingWork implements the infer pending work operation.
func inferPendingWork(messages []types.ConversationMessage) []string {
	var result []string
	for i := len(messages) - 1; i >= 0 && len(result) < 3; i-- {
		text := firstTextBlock(&messages[i])
		if text == "" {
			continue
		}
		lowered := strings.ToLower(text)
		if strings.Contains(lowered, "todo") || strings.Contains(lowered, "next") ||
			strings.Contains(lowered, "pending") || strings.Contains(lowered, "follow up") ||
			strings.Contains(lowered, "remaining") {
			result = append(result, truncateSummary(text, 160))
		}
	}
	// Reverse
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

// collectKeyFiles implements the collect key files operation.
func collectKeyFiles(messages []types.ConversationMessage) []string {
	extensions := map[string]bool{"rs": true, "ts": true, "tsx": true, "js": true, "json": true, "md": true}
	var files []string

	for _, m := range messages {
		for _, b := range m.Blocks {
			var content string
			switch b.Type {
			case "text":
				content = b.Text
			case "tool_use":
				content = b.ToolInput
			case "tool_result":
				content = b.Output
			}
			for _, token := range strings.Fields(content) {
				candidate := strings.Trim(token, ",.:';()\"'`")
				if !strings.Contains(candidate, "/") {
					continue
				}
				ext := filepath.Ext(candidate)
				ext = strings.TrimPrefix(ext, ".")
				if extensions[strings.ToLower(ext)] {
					files = append(files, candidate)
				}
			}
		}
	}

	sort.Strings(files)
	var deduped []string
	for i, f := range files {
		if i == 0 || f != files[i-1] {
			deduped = append(deduped, f)
		}
	}
	files = deduped
	if len(files) > 8 {
		files = files[:8]
	}
	return files
}

// inferCurrentWork implements the infer current work operation.
func inferCurrentWork(messages []types.ConversationMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		text := firstTextBlock(&messages[i])
		if text != "" {
			return truncateSummary(text, 200)
		}
	}
	return ""
}

// extractAssistantConclusions implements the extract assistant conclusions operation.
func extractAssistantConclusions(messages []types.ConversationMessage) []string {
	var conclusions []string
	for i := len(messages) - 1; i >= 0 && len(conclusions) < 5; i-- {
		if messages[i].Role != types.MessageRoleAssistant {
			continue
		}
		for _, b := range messages[i].Blocks {
			if b.Type == "text" && len([]rune(strings.TrimSpace(b.Text))) > 60 {
				conclusions = append(conclusions, truncateConclusions(b.Text))
			}
		}
	}
	// Reverse
	for i, j := 0, len(conclusions)-1; i < j; i, j = i+1, j-1 {
		conclusions[i], conclusions[j] = conclusions[j], conclusions[i]
	}
	return conclusions
}

// truncateConclusions implements the truncate conclusions operation.
func truncateConclusions(text string) string {
	runes := []rune(text)
	if len(runes) <= 300 {
		return text
	}
	return string(runes[:300]) + "\u2026"
}

// extractSummaryHighlights implements the extract summary highlights operation.
func extractSummaryHighlights(summary string) []string {
	formatted := FormatCompactSummary(summary)
	var highlights []string
	ingTimeline := false
	for _, line := range strings.Split(formatted, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isSummaryScaffoldLine(trimmed) {
			continue
		}
		if trimmed == "- Key timeline:" {
			ingTimeline = true
			continue
		}
		if ingTimeline {
			continue
		}
		highlights = append(highlights, trimmed)
	}
	return highlights
}

// extractSummaryTimeline implements the extract summary timeline operation.
func extractSummaryTimeline(summary string) []string {
	formatted := FormatCompactSummary(summary)
	var timeline []string
	ingTimeline := false
	for _, line := range strings.Split(formatted, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "- Key timeline:" {
			ingTimeline = true
			continue
		}
		if !ingTimeline {
			continue
		}
		if trimmed == "" {
			break
		}
		timeline = append(timeline, trimmed)
	}
	return timeline
}

func isSummaryScaffoldLine(line string) bool {
	switch line {
	case "<summary>", "</summary>", "Summary:", "Conversation summary:", "- Previously compacted context:", "- Newly compacted context:":
		return true
	default:
		return false
	}
}

func limitSummaryHighlights(lines []string, limit int) []string {
	if limit <= 0 || len(lines) == 0 {
		return nil
	}
	result := make([]string, 0, minInt(len(lines), limit+1))
	seen := make(map[string]struct{})
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isSummaryScaffoldLine(trimmed) {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, trimmed)
		if len(result) >= limit {
			break
		}
	}
	if remaining := len(lines) - len(result); remaining > 0 && len(result) < limit+1 {
		result = append(result, fmt.Sprintf("- … %d additional summary line(s) omitted.", remaining))
	}
	return result
}

// truncateSummary implements the truncate summary operation.
func truncateSummary(content string, maxChars int) string {
	runes := []rune(content)
	if len(runes) <= maxChars {
		return content
	}
	return string(runes[:maxChars]) + "\u2026"
}

// summarizeBlocks implements the summarize blocks operation.
func summarizeBlocks(blocks []types.ContentBlock) string {
	var parts []string
	for _, b := range blocks {
		parts = append(parts, summarizeBlock(b))
	}
	return strings.Join(parts, " | ")
}
