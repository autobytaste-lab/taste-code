// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"fmt"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ScoreContextRanges implements the score context ranges operation.
func ScoreContextRanges(messages []types.ConversationMessage, start, end int, signal ContextTaskSignal, taskTerms map[string]struct{}) []ContextRangeScore {
	if start < 0 {
		start = 0
	}
	if end > len(messages) {
		end = len(messages)
	}
	if end <= start {
		return nil
	}
	var scores []ContextRangeScore
	for i := start; i < end; {
		j := contextRangeEnd(messages, i, end)
		if j <= i {
			j = i + 1
		}
		rangeMessages := messages[i:j]
		text := messagesRelevanceText(rangeMessages)
		terms := relevanceTerms(text)
		score := ContextRangeScore{
			Start:             i,
			End:               j,
			Tokens:            session.EstimateTokens(rangeMessages),
			LexicalScore:      jaccardSimilarity(taskTerms, terms),
			GraphScore:        graphRangeScore(terms, signal.GraphTerms),
			FileMentionScore:  fileMentionRangeScore(strings.ToLower(text), signal),
			RecencyScore:      recencyRangeScore(i, start, end),
			ToolEvidenceScore: toolEvidenceRangeScore(rangeMessages, signal.TaskKind),
		}
		score.TotalScore = score.LexicalScore + score.GraphScore*2 + score.FileMentionScore*2 + score.RecencyScore + score.ToolEvidenceScore
		score.Preserve = score.FileMentionScore > 0 ||
			score.GraphScore >= 0.08 ||
			score.LexicalScore >= 0.12 ||
			(score.ToolEvidenceScore >= 0.2 && contextTaskNeedsLargeReserve(signal.TaskKind)) ||
			score.TotalScore >= 0.35
		scores = append(scores, score)
		i = j
	}
	return scores
}

// contextRangeEnd implements the context range end operation.
func contextRangeEnd(messages []types.ConversationMessage, start, end int) int {
	if start >= end {
		return end
	}
	if messages[start].Role == types.MessageRoleUser {
		j := start + 1
		for j < end && messages[j].Role != types.MessageRoleUser {
			j++
		}
		return j
	}
	j := start + 1
	if messageHasToolUse(messages[start]) && j < end && messages[j].HasToolResult() {
		j++
	}
	return j
}

// graphRangeScore implements the graph range score operation.
func graphRangeScore(terms map[string]struct{}, graphTerms map[string]struct{}) float64 {
	if len(terms) == 0 || len(graphTerms) == 0 {
		return 0
	}
	overlap := termIntersectionCount(terms, graphTerms)
	if overlap == 0 {
		return 0
	}
	return float64(overlap) / float64(len(graphTerms))
}

// fileMentionRangeScore implements the file mention range score operation.
func fileMentionRangeScore(lowerText string, signal ContextTaskSignal) float64 {
	var needles []string
	needles = append(needles, signal.Files...)
	needles = append(needles, signal.Symbols...)
	needles = append(needles, signal.Mentions...)
	if len(needles) == 0 {
		return 0
	}
	matched := 0
	seen := map[string]struct{}{}
	for _, needle := range needles {
		needle = strings.ToLower(strings.TrimSpace(needle))
		if len(needle) < 3 {
			continue
		}
		if _, ok := seen[needle]; ok {
			continue
		}
		seen[needle] = struct{}{}
		if strings.Contains(lowerText, needle) {
			matched++
		}
	}
	if matched == 0 || len(seen) == 0 {
		return 0
	}
	return float64(matched) / float64(len(seen))
}

// recencyRangeScore implements the recency range score operation.
func recencyRangeScore(index, start, end int) float64 {
	width := end - start
	if width <= 1 {
		return 0.1
	}
	position := index - start
	if position < 0 {
		position = 0
	}
	return (float64(position) / float64(width-1)) * 0.1
}

// toolEvidenceRangeScore implements the tool evidence range score operation.
func toolEvidenceRangeScore(messages []types.ConversationMessage, kind ContextTaskKind) float64 {
	score := 0.0
	for _, msg := range messages {
		for _, block := range msg.Blocks {
			switch block.Type {
			case "tool_use", "tool_result":
				score += 0.08
				text := strings.ToLower(block.ToolName + " " + block.ToolInput + " " + block.Output)
				if strings.Contains(text, "error") || strings.Contains(text, "failed") || strings.Contains(text, "panic") || strings.Contains(text, "traceback") {
					score += 0.16
				}
			}
		}
	}
	if kind == ContextTaskDebug || kind == ContextTaskReview {
		score *= 1.4
	}
	if score > 0.4 {
		return 0.4
	}
	return score
}

// selectContextPreserveRanges implements the select context preserve ranges operation.
func selectContextPreserveRanges(scores []ContextRangeScore, compactableTokens int) []session.MessageRange {
	var candidates []ContextRangeScore
	for _, score := range scores {
		if score.Preserve {
			candidates = append(candidates, score)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].TotalScore == candidates[j].TotalScore {
			return candidates[i].Start < candidates[j].Start
		}
		return candidates[i].TotalScore > candidates[j].TotalScore
	})
	maxPreservedTokens := minInt(32_000, maxInt(4_000, compactableTokens/2))
	usedTokens := 0
	selected := make([]session.MessageRange, 0, len(candidates))
	for _, candidate := range candidates {
		if usedTokens > 0 && usedTokens+candidate.Tokens > maxPreservedTokens {
			continue
		}
		selected = append(selected, session.MessageRange{Start: candidate.Start, End: candidate.End})
		usedTokens += candidate.Tokens
	}
	sort.SliceStable(selected, func(i, j int) bool {
		if selected[i].Start == selected[j].Start {
			return selected[i].End < selected[j].End
		}
		return selected[i].Start < selected[j].Start
	})
	return selected
}

// BuildContextLedger builds the data needed by context ledger.
func BuildContextLedger(messages []types.ConversationMessage, scores []ContextRangeScore, signal ContextTaskSignal, compactableTokens int, forecast ContextBudgetForecast) ContextLedger {
	ledger := ContextLedger{
		Entries:        make([]ContextLedgerEntry, 0, len(scores)),
		PreserveBudget: contextLedgerPreserveBudget(compactableTokens, forecast, signal),
	}
	for _, score := range scores {
		if score.Start < 0 || score.End > len(messages) || score.End <= score.Start {
			continue
		}
		rangeMessages := messages[score.Start:score.End]
		text := strings.ToLower(messagesRelevanceText(rangeMessages))
		zone := classifyContextLedgerZone(score, text, signal)
		preserveCandidate := score.Preserve || zone == ContextLedgerActiveCode || zone == ContextLedgerRecentEvidence || zone == ContextLedgerDecisionMemory
		ledger.Entries = append(ledger.Entries, ContextLedgerEntry{
			Start:             score.Start,
			End:               score.End,
			Zone:              zone,
			Tokens:            score.Tokens,
			Score:             score.TotalScore,
			PreserveCandidate: preserveCandidate,
		})
		ledger.TotalTokens += score.Tokens
	}
	return ledger
}

// SelectContextLedgerPreserveRanges implements the select context ledger preserve ranges operation.
func SelectContextLedgerPreserveRanges(ledger ContextLedger) ([]session.MessageRange, ContextLedger) {
	if len(ledger.Entries) == 0 || ledger.PreserveBudget <= 0 {
		return nil, ledger
	}
	entries := append([]ContextLedgerEntry(nil), ledger.Entries...)
	sort.SliceStable(entries, func(i, j int) bool {
		leftPriority := contextLedgerZonePriority(entries[i].Zone)
		rightPriority := contextLedgerZonePriority(entries[j].Zone)
		if leftPriority != rightPriority {
			return leftPriority < rightPriority
		}
		if entries[i].Score == entries[j].Score {
			return entries[i].Start < entries[j].Start
		}
		return entries[i].Score > entries[j].Score
	})

	zoneUsed := map[ContextLedgerZone]int{}
	selectedByStart := map[int]bool{}
	var selected []session.MessageRange
	used := 0

	for _, entry := range entries {
		if !entry.PreserveCandidate || entry.Tokens <= 0 {
			continue
		}
		zoneBudget := contextLedgerZoneBudget(entry.Zone, ledger.PreserveBudget)
		if zoneUsed[entry.Zone] > 0 && zoneUsed[entry.Zone]+entry.Tokens > zoneBudget {
			continue
		}
		if used > 0 && used+entry.Tokens > ledger.PreserveBudget {
			continue
		}
		selected = append(selected, session.MessageRange{Start: entry.Start, End: entry.End})
		selectedByStart[entry.Start] = true
		zoneUsed[entry.Zone] += entry.Tokens
		used += entry.Tokens
	}

	if !contextLedgerHasSelectedPriorityZone(entries, selectedByStart) {
		for _, entry := range entries {
			if !entry.PreserveCandidate || !contextLedgerPriorityZone(entry.Zone) || selectedByStart[entry.Start] {
				continue
			}
			if used > 0 && used+entry.Tokens > ledger.PreserveBudget {
				continue
			}
			selected = append(selected, session.MessageRange{Start: entry.Start, End: entry.End})
			selectedByStart[entry.Start] = true
			used += entry.Tokens
			break
		}
	}

	sort.SliceStable(selected, func(i, j int) bool {
		if selected[i].Start == selected[j].Start {
			return selected[i].End < selected[j].End
		}
		return selected[i].Start < selected[j].Start
	})

	for i := range ledger.Entries {
		if selectedByStart[ledger.Entries[i].Start] {
			ledger.Entries[i].Selected = true
			ledger.PreservedTokens += ledger.Entries[i].Tokens
		}
	}
	return selected, ledger
}

// ContextLedger.Summary implements the summary operation for the ContextLedger receiver.
func (l ContextLedger) Summary() string {
	if len(l.Entries) == 0 {
		return ""
	}
	selectedCounts := map[ContextLedgerZone]int{}
	selectedTokens := map[ContextLedgerZone]int{}
	for _, entry := range l.Entries {
		if !entry.Selected {
			continue
		}
		selectedCounts[entry.Zone]++
		selectedTokens[entry.Zone] += entry.Tokens
	}
	parts := []string{
		fmt.Sprintf("budget=%d", l.PreserveBudget),
		fmt.Sprintf("preserved=%d", l.PreservedTokens),
	}
	for _, zone := range contextLedgerZoneOrder() {
		count := selectedCounts[zone]
		tokens := selectedTokens[zone]
		if count == 0 && tokens == 0 {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%d/%d", zone, count, tokens))
	}
	return strings.Join(parts, ", ")
}

// contextLedgerPreserveBudget implements the context ledger preserve budget operation.
func contextLedgerPreserveBudget(compactableTokens int, forecast ContextBudgetForecast, signal ContextTaskSignal) int {
	if compactableTokens <= 0 {
		return 0
	}
	budget := minInt(32_000, maxInt(4_000, compactableTokens/2))
	if contextTaskNeedsLargeReserve(signal.TaskKind) {
		budget = minInt(40_000, maxInt(budget, compactableTokens/3))
	}
	if forecast.Pressure >= 1.4 {
		budget = minInt(budget, maxInt(2_000, compactableTokens/4))
	} else if forecast.Pressure >= 1.0 {
		budget = minInt(budget, maxInt(3_000, compactableTokens/3))
	} else if forecast.Pressure >= 0.65 {
		budget = minInt(budget, maxInt(4_000, (compactableTokens*2)/5))
	}
	return minInt(compactableTokens, budget)
}

// classifyContextLedgerZone implements the classify context ledger zone operation.
func classifyContextLedgerZone(score ContextRangeScore, lowerText string, signal ContextTaskSignal) ContextLedgerZone {
	if score.FileMentionScore > 0 || score.GraphScore >= 0.08 || contextTextMentionsSignal(lowerText, signal) {
		return ContextLedgerActiveCode
	}
	if score.ToolEvidenceScore >= 0.16 || contextContainsAny(lowerText, "error", "failed", "failure", "panic", "traceback", "stack trace", "test output", "diff") {
		return ContextLedgerRecentEvidence
	}
	if contextContainsAny(lowerText, "decision", "decided", "constraint", "requirement", "must", "pending", "todo", "next step", "open question") {
		return ContextLedgerDecisionMemory
	}
	if score.LexicalScore >= 0.12 || score.TotalScore >= 0.25 {
		return ContextLedgerTaskState
	}
	return ContextLedgerBackgroundHistory
}

// contextTextMentionsSignal implements the context text mentions signal operation.
func contextTextMentionsSignal(lowerText string, signal ContextTaskSignal) bool {
	for _, values := range [][]string{signal.Files, signal.Symbols, signal.Mentions} {
		for _, value := range values {
			value = strings.ToLower(strings.TrimSpace(value))
			if len(value) >= 3 && strings.Contains(lowerText, value) {
				return true
			}
		}
	}
	return false
}

// contextLedgerZoneBudget implements the context ledger zone budget operation.
func contextLedgerZoneBudget(zone ContextLedgerZone, totalBudget int) int {
	if totalBudget <= 0 {
		return 0
	}
	switch zone {
	case ContextLedgerActiveCode:
		return maxInt(1, (totalBudget*45)/100)
	case ContextLedgerRecentEvidence:
		return maxInt(1, (totalBudget*30)/100)
	case ContextLedgerDecisionMemory:
		return maxInt(1, (totalBudget*20)/100)
	case ContextLedgerTaskState:
		return maxInt(1, (totalBudget*20)/100)
	default:
		return maxInt(1, (totalBudget*5)/100)
	}
}

// contextLedgerZonePriority implements the context ledger zone priority operation.
func contextLedgerZonePriority(zone ContextLedgerZone) int {
	switch zone {
	case ContextLedgerActiveCode:
		return 0
	case ContextLedgerRecentEvidence:
		return 1
	case ContextLedgerDecisionMemory:
		return 2
	case ContextLedgerTaskState:
		return 3
	default:
		return 4
	}
}

// contextLedgerPriorityZone implements the context ledger priority zone operation.
func contextLedgerPriorityZone(zone ContextLedgerZone) bool {
	return zone == ContextLedgerActiveCode || zone == ContextLedgerRecentEvidence || zone == ContextLedgerDecisionMemory
}

// contextLedgerHasSelectedPriorityZone implements the context ledger has selected priority
// zone operation.
func contextLedgerHasSelectedPriorityZone(entries []ContextLedgerEntry, selectedByStart map[int]bool) bool {
	for _, entry := range entries {
		if selectedByStart[entry.Start] && contextLedgerPriorityZone(entry.Zone) {
			return true
		}
	}
	return false
}

// contextLedgerZoneOrder implements the context ledger zone order operation.
func contextLedgerZoneOrder() []ContextLedgerZone {
	return []ContextLedgerZone{
		ContextLedgerActiveCode,
		ContextLedgerRecentEvidence,
		ContextLedgerDecisionMemory,
		ContextLedgerTaskState,
		ContextLedgerBackgroundHistory,
	}
}

// messageHasToolUse implements the message has tool use operation.
func messageHasToolUse(msg types.ConversationMessage) bool {
	for _, block := range msg.Blocks {
		if block.Type == "tool_use" {
			return true
		}
	}
	return false
}
