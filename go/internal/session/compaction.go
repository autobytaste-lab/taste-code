// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// CompactionConfig and CompactSession: LLM-driven summarization preserving recent messages (default 8) while compressing older turns to a summary within max_estimated_tokens budget. Generates continuation preamble for seamless resumption.
package session

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const compactContinuationPreamble = "This session is being continued from a previous conversation that ran out of context. The summary below covers the earlier portion of the conversation.\n\n"
const compactRecentMessagesNote = "Recent messages are preserved verbatim."
const compactDirectResumeInstruction = "Continue the conversation from where it left off without asking the user any further questions. Resume directly — do not acknowledge the summary, do not recap what was happening, and do not preface with continuation text."
const maxCompactSummaryChars = 6000
const maxCompactSummaryLines = 24
const maxCompactSummaryLineChars = 160
const maxCompactSummaryHighlights = 8
const maxCompactSummaryTimeline = 6
const maxContextLedgerItemsPerSection = 8

// CompactionConfig controls automatic session compaction behavior.
// Matches Rust's CompactionConfig: preserve_recent_messages + max_estimated_tokens.
type CompactionConfig struct {
	PreserveRecentMessages int    `json:"preserve_recent_messages"`
	MaxEstimatedTokens     int    `json:"max_estimated_tokens"`
	Reason                 string `json:"reason,omitempty"`
	TaskKind               string `json:"task_kind,omitempty"`
	CurrentTask            string `json:"current_task,omitempty"`
	ContextLedger          string `json:"context_ledger,omitempty"`
	BackupPath             string `json:"backup_path,omitempty"`
}

// DefaultCompactionConfig returns defaults matching Rust.
func DefaultCompactionConfig() CompactionConfig {
	return CompactionConfig{
		PreserveRecentMessages: 8,
		MaxEstimatedTokens:     6_000,
	}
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

// CompactResult holds the output of a compaction operation.
type CompactResult struct {
	Summary             string `json:"summary"`
	FormattedSummary    string `json:"formatted_summary"`
	RemovedMessageCount int    `json:"removed_message_count"`
}

// MessageRange identifies an inclusive-exclusive message range.
type MessageRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// CompactionPlan controls planned compaction where selected older ranges are
// preserved while lower-value ranges are summarized.
type CompactionPlan struct {
	Reason                 string         `json:"reason,omitempty"`
	TaskKind               string         `json:"task_kind,omitempty"`
	CurrentTask            string         `json:"current_task,omitempty"`
	ContextLedger          string         `json:"context_ledger,omitempty"`
	SummaryOverride        string         `json:"summary_override,omitempty"`
	BackupPath             string         `json:"backup_path,omitempty"`
	PreserveRecentMessages int            `json:"preserve_recent_messages,omitempty"`
	MaxEstimatedTokens     int            `json:"max_estimated_tokens,omitempty"`
	TargetTokens           int            `json:"target_tokens,omitempty"`
	PreserveRanges         []MessageRange `json:"preserve_ranges,omitempty"`
	CompactRanges          []MessageRange `json:"compact_ranges,omitempty"`
}

// ShouldCompact determines whether the session should be compacted based on token count.
// Matches Rust: skips compacted summary prefix, checks if compactable messages exceed budget.
func ShouldCompact(session *Session, config CompactionConfig) bool {
	if session == nil {
		return false
	}

	start := compactedSummaryPrefixLen(session)
	if start >= len(session.Messages) {
		return false
	}
	compactable := session.Messages[start:]

	return len(compactable) > config.PreserveRecentMessages &&
		EstimateTokens(compactable) >= config.MaxEstimatedTokens
}

// compactedSummaryPrefixLen returns 1 if the first message is an existing compacted summary, 0 otherwise.
func compactedSummaryPrefixLen(session *Session) int {
	if len(session.Messages) == 0 {
		return 0
	}
	if session.Messages[0].Role != types.MessageRoleSystem {
		return 0
	}
	for _, block := range session.Messages[0].Blocks {
		if block.Type == "text" && strings.HasPrefix(block.Text, compactContinuationPreamble) {
			return 1
		}
	}
	return 0
}

// CompactSession summarizes older messages and replaces them with a single summary message.
// Matches Rust: preserves last N messages, handles tool-use/tool-result boundary, merges summaries.
func CompactSession(session *Session, config CompactionConfig) (*CompactResult, error) {
	if session == nil {
		return nil, fmt.Errorf("session is nil")
	}

	if !ShouldCompact(session, config) {
		return &CompactResult{
			Summary:             "",
			FormattedSummary:    "",
			RemovedMessageCount: 0,
		}, nil
	}

	messages := session.Messages
	compactedPrefixLen := compactedSummaryPrefixLen(session)

	// Calculate where to start preserving messages from.
	rawKeepFrom := len(messages) - config.PreserveRecentMessages
	if rawKeepFrom < 0 {
		rawKeepFrom = 0
	}

	// Walk back the boundary to avoid splitting tool-use / tool-result pairs.
	keepFrom := rawKeepFrom
	for {
		if keepFrom == 0 || keepFrom <= compactedPrefixLen {
			break
		}
		firstPreserved := messages[keepFrom]
		if !firstPreserved.HasToolResult() {
			break
		}
		// Check the message just before the current boundary.
		preceding := messages[keepFrom-1]
		precedingHasToolUse := false
		for _, block := range preceding.Blocks {
			if block.Type == "tool_use" {
				precedingHasToolUse = true
				break
			}
		}
		if precedingHasToolUse {
			// Pair is intact — walk back one more to include the assistant turn.
			keepFrom--
			break
		}
		// Preceding message has no ToolUse but we have a ToolResult — orphaned pair; walk back.
		keepFrom--
	}

	removed := messages[compactedPrefixLen:keepFrom]
	if len(removed) == 0 {
		return &CompactResult{
			Summary:             "",
			FormattedSummary:    "",
			RemovedMessageCount: 0,
		}, nil
	}

	preserved := make([]types.ConversationMessage, len(messages[keepFrom:]))
	copy(preserved, messages[keepFrom:])

	// Generate summary from removed messages.
	rawSummary := generateRichSummary(removed)
	rawSummary = annotateCompactSummary(rawSummary, config)

	// Merge with existing compacted summary if present.
	existingSummary := extractExistingCompactedSummary(session)
	summary := mergeCompactSummaries(existingSummary, rawSummary)
	formattedSummary := formatCompactSummary(summary)

	// Build continuation message.
	continuation := getCompactContinuationMessage(summary, true, len(preserved) > 0)

	// Build compacted message list: [summary system message, preserved messages].
	compactedMessages := []types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{{Type: "text", Text: continuation}}),
	}
	compactedMessages = append(compactedMessages, preserved...)

	// Update session.
	session.Messages = compactedMessages
	session.RecordCompaction(summary, len(removed))

	return &CompactResult{
		Summary:             summary,
		FormattedSummary:    formattedSummary,
		RemovedMessageCount: len(removed),
	}, nil
}

// CompactSessionWithPlan summarizes planned compact ranges and preserves the
// recent tail plus explicit high-relevance ranges. It keeps CompactSession's
// summary format and tool-use/tool-result boundary protections.
func CompactSessionWithPlan(session *Session, plan CompactionPlan) (*CompactResult, error) {
	if session == nil {
		return nil, fmt.Errorf("session is nil")
	}
	if len(session.Messages) == 0 {
		return &CompactResult{}, nil
	}

	config := CompactionConfig{
		PreserveRecentMessages: plan.PreserveRecentMessages,
		MaxEstimatedTokens:     plan.MaxEstimatedTokens,
		Reason:                 plan.Reason,
		TaskKind:               plan.TaskKind,
		CurrentTask:            plan.CurrentTask,
		ContextLedger:          plan.ContextLedger,
		BackupPath:             plan.BackupPath,
	}
	if config.PreserveRecentMessages <= 0 {
		config.PreserveRecentMessages = DefaultCompactionConfig().PreserveRecentMessages
	}

	messages := session.Messages
	compactedPrefixLen := compactedSummaryPrefixLen(session)
	tailStart := compactTailStart(messages, compactedPrefixLen, config.PreserveRecentMessages)

	compactMask := make([]bool, len(messages))
	if len(plan.CompactRanges) == 0 {
		for i := compactedPrefixLen; i < tailStart; i++ {
			compactMask[i] = true
		}
	} else {
		for _, r := range normalizeMessageRanges(plan.CompactRanges, compactedPrefixLen, len(messages)) {
			r = expandRangeForToolPairs(messages, r)
			for i := r.Start; i < r.End; i++ {
				compactMask[i] = true
			}
		}
	}

	for i := 0; i < compactedPrefixLen; i++ {
		compactMask[i] = false
	}
	for i := tailStart; i < len(messages); i++ {
		compactMask[i] = false
	}
	for _, r := range normalizeMessageRanges(plan.PreserveRanges, compactedPrefixLen, len(messages)) {
		r = expandRangeForToolPairs(messages, r)
		for i := r.Start; i < r.End; i++ {
			compactMask[i] = false
		}
	}

	var removed []types.ConversationMessage
	var preserved []types.ConversationMessage
	for i := compactedPrefixLen; i < len(messages); i++ {
		if compactMask[i] {
			removed = append(removed, messages[i])
			continue
		}
		preserved = append(preserved, messages[i])
	}
	if len(removed) == 0 {
		return &CompactResult{}, nil
	}

	rawSummary := strings.TrimSpace(plan.SummaryOverride)
	if rawSummary == "" {
		rawSummary = generateRichSummary(removed)
	}
	rawSummary = annotateCompactSummary(rawSummary, config)
	existingSummary := extractExistingCompactedSummary(session)
	summary := mergeCompactSummaries(existingSummary, rawSummary)
	formattedSummary := formatCompactSummary(summary)
	continuation := getCompactContinuationMessage(summary, true, len(preserved) > 0)

	compactedMessages := []types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{{Type: "text", Text: continuation}}),
	}
	compactedMessages = append(compactedMessages, preserved...)
	session.Messages = compactedMessages
	session.RecordCompaction(summary, len(removed))

	return &CompactResult{
		Summary:             summary,
		FormattedSummary:    formattedSummary,
		RemovedMessageCount: len(removed),
	}, nil
}

// compactTailStart implements the compact tail start operation.
func compactTailStart(messages []types.ConversationMessage, compactedPrefixLen int, preserveRecentMessages int) int {
	rawKeepFrom := len(messages) - preserveRecentMessages
	if rawKeepFrom < 0 {
		rawKeepFrom = 0
	}
	keepFrom := rawKeepFrom
	for {
		if keepFrom == 0 || keepFrom <= compactedPrefixLen {
			break
		}
		firstPreserved := messages[keepFrom]
		if !firstPreserved.HasToolResult() {
			break
		}
		preceding := messages[keepFrom-1]
		precedingHasToolUse := false
		for _, block := range preceding.Blocks {
			if block.Type == "tool_use" {
				precedingHasToolUse = true
				break
			}
		}
		if precedingHasToolUse {
			keepFrom--
			break
		}
		keepFrom--
	}
	return keepFrom
}

// normalizeMessageRanges implements the normalize message ranges operation.
func normalizeMessageRanges(ranges []MessageRange, minStart int, maxEnd int) []MessageRange {
	if len(ranges) == 0 || maxEnd <= minStart {
		return nil
	}
	normalized := make([]MessageRange, 0, len(ranges))
	for _, r := range ranges {
		if r.Start < minStart {
			r.Start = minStart
		}
		if r.End > maxEnd {
			r.End = maxEnd
		}
		if r.End <= r.Start {
			continue
		}
		normalized = append(normalized, r)
	}
	if len(normalized) == 0 {
		return nil
	}
	sortMessageRanges(normalized)
	merged := normalized[:0]
	for _, r := range normalized {
		if len(merged) == 0 || r.Start > merged[len(merged)-1].End {
			merged = append(merged, r)
			continue
		}
		if r.End > merged[len(merged)-1].End {
			merged[len(merged)-1].End = r.End
		}
	}
	return merged
}

// sortMessageRanges implements the sort message ranges operation.
func sortMessageRanges(ranges []MessageRange) {
	for i := 0; i < len(ranges); i++ {
		for j := i + 1; j < len(ranges); j++ {
			if ranges[j].Start < ranges[i].Start || (ranges[j].Start == ranges[i].Start && ranges[j].End < ranges[i].End) {
				ranges[i], ranges[j] = ranges[j], ranges[i]
			}
		}
	}
}

// expandRangeForToolPairs implements the expand range for tool pairs operation.
func expandRangeForToolPairs(messages []types.ConversationMessage, r MessageRange) MessageRange {
	for r.Start > 0 && r.Start < len(messages) && messages[r.Start].HasToolResult() {
		preceding := messages[r.Start-1]
		hasToolUse := false
		for _, block := range preceding.Blocks {
			if block.Type == "tool_use" {
				hasToolUse = true
				break
			}
		}
		if !hasToolUse {
			break
		}
		r.Start--
	}
	for r.End > r.Start && r.End < len(messages) {
		last := messages[r.End-1]
		hasToolUse := false
		for _, block := range last.Blocks {
			if block.Type == "tool_use" {
				hasToolUse = true
				break
			}
		}
		if !hasToolUse || !messages[r.End].HasToolResult() {
			break
		}
		r.End++
	}
	return r
}

// annotateCompactSummary implements the annotate compact summary operation.
func annotateCompactSummary(summary string, config CompactionConfig) string {
	reason := strings.TrimSpace(config.Reason)
	taskKind := strings.TrimSpace(config.TaskKind)
	currentTask := strings.TrimSpace(config.CurrentTask)
	contextLedger := strings.TrimSpace(config.ContextLedger)
	backupPath := strings.TrimSpace(config.BackupPath)
	if reason == "" && taskKind == "" && currentTask == "" && contextLedger == "" && backupPath == "" {
		return summary
	}

	var lines []string
	lines = append(lines, "Context capsule:")
	if taskKind != "" {
		lines = append(lines, fmt.Sprintf("- Task kind: %s.", taskKind))
	}
	if currentTask != "" {
		lines = append(lines, fmt.Sprintf("- Active task: %s", truncateSummary(currentTask, 240)))
	}
	if reason != "" {
		lines = append(lines, fmt.Sprintf("- Compaction reason: %s.", reason))
	}
	if contextLedger != "" {
		lines = append(lines, fmt.Sprintf("- Context ledger: %s", truncateSummary(contextLedger, 240)))
	}
	if backupPath != "" {
		lines = append(lines, fmt.Sprintf("- Full pre-compaction checkpoint: %s", backupPath))
	}
	lines = append(lines, "- Use this capsule to resume the active task without asking the user to restate prior context.")

	capsule := strings.Join(lines, "\n")
	if strings.HasPrefix(summary, "<summary>") {
		return "<summary>\n" + capsule + "\n\n" + strings.TrimPrefix(summary, "<summary>")
	}
	return "<summary>\n" + capsule + "\n\n" + strings.TrimSpace(summary) + "\n</summary>"
}

// EstimateTokens estimates the total token count for a set of messages.
// Matches Rust: per-block heuristic (len/4 + 1 per block).
func EstimateTokens(messages []types.ConversationMessage) int {
	total := 0
	for _, msg := range messages {
		total += estimateMessageTokens(msg)
	}
	return total
}

// estimateMessageTokens estimates tokens for a single message using per-block heuristic.
// Matches Rust: text.len()/4 + 1 per block.
func estimateMessageTokens(msg types.ConversationMessage) int {
	total := 0
	for _, block := range msg.Blocks {
		switch block.Type {
		case "text":
			total += len(block.Text)/4 + 1
		case "tool_use":
			total += (len(block.ToolName)+len(block.ToolInput))/4 + 1
		case "tool_result":
			total += (len(block.ToolName)+len(block.Output))/4 + 1
		}
	}
	return total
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

	// Context ledger captures durable facts that should survive compaction.
	ledger := extractContextLedger(messages)
	ledgerLines := formatContextLedgerLines(ledger)
	if len(ledgerLines) > 0 {
		lines = append(lines, "- Context ledger:")
		lines = append(lines, ledgerLines...)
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
// Matches Rust: strips <analysis> blocks, replaces <summary> with "Summary:\n<content>", collapses blank lines.
func formatCompactSummary(summary string) string {
	// Strip <analysis> blocks
	stripped := stripTagBlock(summary, "analysis")

	// Replace <summary>...</summary> with formatted version
	if idx := strings.Index(stripped, "<summary>"); idx >= 0 {
		closeIdx := strings.Index(stripped[idx:], "</summary>")
		if closeIdx > 0 {
			content := stripped[idx+len("<summary>") : idx+closeIdx]
			stripped = stripped[:idx] + "Summary:\n" + strings.TrimSpace(content) + stripped[idx+closeIdx+len("</summary>"):]
		}
	}

	return collapseBlankLines(strings.TrimSpace(stripped))
}

// getCompactContinuationMessage builds the synthetic system message used after session compaction.
// Matches Rust: preamble + formatted summary + optional recent messages note + optional resume instruction.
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
// Matches Rust: extracts highlights from previous + new, preserves timeline from new.
func mergeCompactSummaries(existingSummary, newSummary string) string {
	if existingSummary == "" {
		return boundedCompactSummary(newSummary)
	}

	previousHighlights := limitSummaryHighlights(extractSummaryHighlights(existingSummary), maxCompactSummaryHighlights)
	newFormatted := formatCompactSummary(newSummary)
	newHighlights := limitSummaryHighlights(extractSummaryHighlights(newFormatted), maxCompactSummaryHighlights)
	newTimeline := limitSummaryHighlights(extractSummaryTimeline(newFormatted), maxCompactSummaryTimeline)
	ledgerLines := mergeContextLedgerLines(extractContextLedgerLines(existingSummary), extractContextLedgerLines(newFormatted))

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

	if len(ledgerLines) > 0 {
		lines = append(lines, "- Context ledger:")
		lines = append(lines, ledgerLines...)
	}

	if len(newTimeline) > 0 {
		lines = append(lines, "- Key timeline:")
		for _, line := range newTimeline {
			lines = append(lines, fmt.Sprintf("  %s", line))
		}
	}

	lines = append(lines, "</summary>")
	return boundedCompactSummary(strings.Join(lines, "\n"))
}

func boundedCompactSummary(summary string) string {
	formatted := strings.TrimSpace(formatCompactSummary(summary))
	formatted = strings.TrimPrefix(formatted, "Summary:\n")
	formatted = strings.TrimSpace(formatted)
	if formatted == "" {
		return "<summary>No context to summarize.</summary>"
	}
	return "<summary>\n" + compressCompactSummaryText(formatted) + "\n</summary>"
}

// extractExistingCompactedSummary extracts the summary from an existing compacted session.
// Matches Rust: checks for preamble, strips recent messages note and resume instruction.
func extractExistingCompactedSummary(session *Session) string {
	if len(session.Messages) == 0 {
		return ""
	}
	msg := session.Messages[0]
	if msg.Role != types.MessageRoleSystem {
		return ""
	}
	for _, block := range msg.Blocks {
		if block.Type != "text" {
			continue
		}
		text := block.Text
		if !strings.HasPrefix(text, compactContinuationPreamble) {
			continue
		}
		summary := strings.TrimPrefix(text, compactContinuationPreamble)
		// Strip recent messages note suffix
		if idx := strings.Index(summary, "\n\n"+compactRecentMessagesNote); idx >= 0 {
			summary = summary[:idx]
		}
		// Strip resume instruction suffix
		if idx := strings.Index(summary, "\n"+compactDirectResumeInstruction); idx >= 0 {
			summary = summary[:idx]
		}
		return strings.TrimSpace(summary)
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

// summarizeBlock implements the summarize block operation.
func summarizeBlock(block types.ContentBlock) string {
	switch block.Type {
	case "text":
		return truncateSummary(block.Text, 160)
	case "tool_use":
		return fmt.Sprintf("tool_use %s(%s)", block.ToolName, block.ToolInput)
	case "tool_result":
		prefix := ""
		if block.IsError {
			prefix = "error "
		}
		return fmt.Sprintf("tool_result %s:%s%s", block.ToolName, prefix, block.Output)
	default:
		return block.Type
	}
}

// collectRecentRoleSummaries implements the collect recent role summaries operation.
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

// inferPendingWork implements the infer pending work operation.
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

// collectKeyFiles implements the collect key files operation.
func collectKeyFiles(messages []types.ConversationMessage) []string {
	var files []string
	interestingExts := map[string]bool{
		"go": true, "rs": true, "ts": true, "tsx": true, "js": true, "json": true, "md": true, "yaml": true, "yml": true,
	}

	for _, msg := range messages {
		for _, block := range msg.Blocks {
			var content string
			switch block.Type {
			case "text":
				content = block.Text
			case "tool_use":
				content = block.ToolInput
			case "tool_result":
				content = block.Output
			}

			for _, token := range strings.Fields(content) {
				candidate := trimPunctuation(token)
				if hasInterestingExtension(candidate, interestingExts) && strings.ContainsRune(candidate, '/') {
					files = append(files, candidate)
				}
			}
		}
	}

	sortStringsUnique(files)
	return files[:min(len(files), 8)]
}

type contextLedger struct {
	Constraints []string
	Todos       []string
	Files       []string
	Errors      []string
	Commands    []string
}

func extractContextLedger(messages []types.ConversationMessage) contextLedger {
	ledger := contextLedger{Files: collectKeyFiles(messages)}
	for _, msg := range messages {
		for _, block := range msg.Blocks {
			text := ledgerBlockText(block)
			if strings.TrimSpace(text) == "" {
				continue
			}
			lowered := strings.ToLower(text)
			if msg.Role == types.MessageRoleUser && containsAny(lowered, "important", "must", "must not", "do not", "never", "always", "requirement", "constraint", "non-goal", "non goal", "remember") {
				ledger.Constraints = append(ledger.Constraints, compactLedgerItem(text))
			}
			if containsAny(lowered, "todo", "next:", "next ", "pending", "follow up", "remaining") {
				ledger.Todos = append(ledger.Todos, compactLedgerItem(text))
			}
			if block.Type == "tool_use" {
				ledger.Commands = append(ledger.Commands, compactLedgerItem(fmt.Sprintf("%s %s", block.ToolName, block.ToolInput)))
			}
			if block.Type == "tool_result" && (block.IsError || containsAny(lowered, "--- fail", " fail:", "error:", "panic:", "exception", "exit status", "exit code 1")) {
				ledger.Errors = append(ledger.Errors, compactLedgerItem(text))
			}
		}
	}
	ledger.Constraints = uniqueLimitedLedgerItems(ledger.Constraints)
	ledger.Todos = uniqueLimitedLedgerItems(ledger.Todos)
	ledger.Files = uniqueLimitedLedgerItems(ledger.Files)
	ledger.Errors = uniqueLimitedLedgerItems(ledger.Errors)
	ledger.Commands = uniqueLimitedLedgerItems(ledger.Commands)
	return ledger
}

func ledgerBlockText(block types.ContentBlock) string {
	switch block.Type {
	case "text":
		return block.Text
	case "tool_use":
		return block.ToolInput
	case "tool_result":
		return block.Output
	default:
		return ""
	}
}

func compactLedgerItem(text string) string {
	return truncateSummary(strings.Join(strings.Fields(text), " "), maxCompactSummaryLineChars)
}

func uniqueLimitedLedgerItems(items []string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0, min(len(items), maxContextLedgerItemsPerSection))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, trimmed)
		if len(result) >= maxContextLedgerItemsPerSection {
			break
		}
	}
	return result
}

func formatContextLedgerLines(ledger contextLedger) []string {
	var lines []string
	appendSection := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		lines = append(lines, fmt.Sprintf("  - %s:", title))
		for _, item := range items {
			lines = append(lines, fmt.Sprintf("    - %s", item))
		}
	}
	appendSection("Constraints", ledger.Constraints)
	appendSection("Todos", ledger.Todos)
	appendSection("Files", ledger.Files)
	appendSection("Errors", ledger.Errors)
	appendSection("Commands", ledger.Commands)
	return lines
}

func extractContextLedgerLines(summary string) []string {
	var lines []string
	inLedger := false
	for _, line := range strings.Split(formatCompactSummary(summary), "\n") {
		trimmed := strings.TrimRight(line, " \t")
		if strings.TrimSpace(trimmed) == "- Context ledger:" {
			inLedger = true
			continue
		}
		if !inLedger {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(trimmed), "-") && !strings.HasPrefix(trimmed, "  ") {
			break
		}
		if strings.TrimSpace(trimmed) != "" {
			lines = append(lines, trimmed)
		}
	}
	return lines
}

func mergeContextLedgerLines(existing, newer []string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0, len(existing)+len(newer))
	for _, item := range append(existing, newer...) {
		trimmed := strings.TrimRight(item, " \t")
		if strings.TrimSpace(trimmed) == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(trimmed))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, trimmed)
	}
	return result
}

// inferCurrentWork implements the infer current work operation.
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

// firstTextBlock implements the first text block operation.
func firstTextBlock(msg *types.ConversationMessage) string {
	for _, block := range msg.Blocks {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			return block.Text
		}
	}
	return ""
}

// hasInterestingExtension implements the has interesting extension operation.
func hasInterestingExtension(candidate string, exts map[string]bool) bool {
	ext := filepath.Ext(candidate)
	if ext == "" {
		return false
	}
	ext = strings.ToLower(ext[1:]) // remove leading dot
	return exts[ext]
}

// trimPunctuation implements the trim punctuation operation.
func trimPunctuation(s string) string {
	runes := []rune(s)
	start := 0
	for start < len(runes) && isPunct(runes[start]) {
		start++
	}
	end := len(runes)
	for end > start && isPunct(runes[end-1]) {
		end--
	}
	return string(runes[start:end])
}

// isPunct implements the is punct operation.
func isPunct(c rune) bool {
	return strings.ContainsRune(",.:(;)'\"`)", c)
}

// extractAssistantConclusions implements the extract assistant conclusions operation.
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
				runes := []rune(text)
				if len(runes) > 300 {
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

// extractSummaryHighlights implements the extract summary highlights operation.
func extractSummaryHighlights(summary string) []string {
	var lines []string
	inTimeline := false

	for _, line := range strings.Split(formatCompactSummary(summary), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isSummaryScaffoldLine(trimmed) {
			continue
		}
		if trimmed == "- Key timeline:" {
			inTimeline = true
			continue
		}
		if inTimeline {
			continue
		}
		lines = append(lines, trimmed)
	}

	return lines
}

// extractSummaryTimeline implements the extract summary timeline operation.
func extractSummaryTimeline(summary string) []string {
	var lines []string
	inTimeline := false

	for _, line := range strings.Split(formatCompactSummary(summary), "\n") {
		trimmed := strings.TrimRight(line, " \t")
		if trimmed == "- Key timeline:" {
			inTimeline = true
			continue
		}
		if !inTimeline {
			continue
		}
		if trimmed == "" {
			break
		}
		lines = append(lines, trimmed)
	}

	return lines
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
	capacity := len(lines)
	if capacity > limit+1 {
		capacity = limit + 1
	}
	result := make([]string, 0, capacity)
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

func compressCompactSummaryText(summary string) string {
	compressedLines, protected := compactSummaryLines(summary)
	if len(compressedLines) == 0 && len(protected) == 0 {
		return truncateRunes(summary, maxCompactSummaryChars)
	}

	seen := make(map[string]struct{})
	result := make([]string, 0, maxCompactSummaryLines)
	tryAppend := func(line string, preserveIndent bool) bool {
		if preserveIndent {
			line = strings.TrimRight(line, " \t")
		} else {
			line = strings.Join(strings.Fields(line), " ")
		}
		if strings.TrimSpace(line) == "" {
			return true
		}
		line = truncateRunes(line, maxCompactSummaryLineChars)
		key := strings.ToLower(strings.TrimSpace(line))
		if _, ok := seen[key]; ok {
			return true
		}
		candidate := append(append([]string(nil), result...), line)
		if len(candidate) > maxCompactSummaryLines || len([]rune(strings.Join(candidate, "\n"))) > maxCompactSummaryChars {
			return false
		}
		seen[key] = struct{}{}
		result = append(result, line)
		return true
	}

	// Durable context ledger lines carry constraints, todos, key files, commands,
	// and errors. Preserve them before generic timeline/highlight lines so the
	// 24-line cap does not silently drop the very facts compaction must retain.
	for _, line := range protected {
		if !tryAppend(line, true) {
			break
		}
	}
	for _, line := range compressedLines {
		if !tryAppend(line, false) {
			break
		}
	}
	if len(result) == 0 {
		return truncateRunes(summary, maxCompactSummaryChars)
	}
	return strings.Join(result, "\n")
}

func compactSummaryLines(summary string) (ordinary []string, protected []string) {
	inLedger := false
	for _, raw := range strings.Split(summary, "\n") {
		trimmedRight := strings.TrimRight(raw, " \t")
		line := strings.Join(strings.Fields(trimmedRight), " ")
		if line == "" {
			continue
		}
		if strings.TrimSpace(trimmedRight) == "- Context ledger:" {
			inLedger = true
			protected = append(protected, trimmedRight)
			continue
		}
		if inLedger && strings.HasPrefix(strings.TrimSpace(trimmedRight), "-") && !strings.HasPrefix(trimmedRight, " ") && !strings.HasPrefix(trimmedRight, "\t") {
			inLedger = false
		}
		if inLedger {
			protected = append(protected, trimmedRight)
			continue
		}
		ordinary = append(ordinary, line)
	}
	return ordinary, protected
}

func truncateRunes(text string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= maxChars {
		return text
	}
	if maxChars == 1 {
		return "…"
	}
	return string(runes[:maxChars-1]) + "…"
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

// containsAny implements the contains any operation.
func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// roleString implements the role string operation.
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

// truncateSummary implements the truncate summary operation.
func truncateSummary(content string, maxChars int) string {
	runes := []rune(content)
	if len(runes) <= maxChars {
		return content
	}
	return string(runes[:maxChars]) + "…"
}

// stripTagBlock implements the strip tag block operation.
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

// extractTagBlock implements the extract tag block operation.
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

// collapseBlankLines implements the collapse blank lines operation.
func collapseBlankLines(s string) string {
	var result []string
	lastEmpty := false
	for _, line := range strings.Split(s, "\n") {
		isBlank := strings.TrimSpace(line) == ""
		if isBlank && lastEmpty {
			continue
		}
		result = append(result, line)
		lastEmpty = isBlank
	}
	return strings.Join(result, "\n")
}

// sortStrings implements the sort strings operation.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// sortStringsUnique implements the sort strings unique operation.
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

// min implements the min operation.
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// CheckForOversizedFirstInput checks if the first user input is oversized.
// Matches Rust: skips compacted summary prefix, checks all user/assistant messages.
func CheckForOversizedFirstInput(session *Session, maxSingleMessageTokens int) (int, bool) {
	if len(session.Messages) == 0 {
		return 0, false
	}

	compactedPrefixLen := compactedSummaryPrefixLen(session)

	for _, msg := range session.Messages[compactedPrefixLen:] {
		if msg.Role != types.MessageRoleUser && msg.Role != types.MessageRoleAssistant {
			continue
		}
		tokens := estimateMessageTokens(msg)
		if tokens > maxSingleMessageTokens {
			return tokens, true
		}
	}

	return 0, false
}

// HandleOversizedFirstInput truncates an oversized session to fit within limits.
// Matches Rust: skips compacted prefix, truncates text blocks, adds system note before truncated message.
func HandleOversizedFirstInput(session *Session, config AggressiveCompactionConfig) {
	if len(session.Messages) == 0 {
		return
	}

	compactedPrefixLen := compactedSummaryPrefixLen(session)

	for i := compactedPrefixLen; i < len(session.Messages); i++ {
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
		truncationNote := "NOTE: Your initial input was very large and has been truncated to fit within context limits. \n\nThe beginning and end of your message have been preserved. If you need to discuss specific portions that were removed, please provide them separately or break your request into smaller parts."

		session.Messages = append(session.Messages[:i],
			append([]types.ConversationMessage{
				{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: truncationNote}}},
			}, session.Messages[i:]...)...)

		return
	}
}
