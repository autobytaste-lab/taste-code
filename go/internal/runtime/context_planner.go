package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	proactiveCompactionMinMessages          = 14
	proactiveCompactionMinCompactableTokens = 1200
	proactiveContextBackupRetention         = 5
	defaultUnknownContextWindowTokens       = 256_000
)

type ContextTaskKind string

const (
	ContextTaskSummary      ContextTaskKind = "summary"
	ContextTaskImplement    ContextTaskKind = "implement"
	ContextTaskDebug        ContextTaskKind = "debug"
	ContextTaskReview       ContextTaskKind = "review"
	ContextTaskResearch     ContextTaskKind = "research"
	ContextTaskArchitecture ContextTaskKind = "architecture"
	ContextTaskAutomation   ContextTaskKind = "automation"
	ContextTaskGeneral      ContextTaskKind = "general"
)

type ContextTaskComplexity string

const (
	ContextTaskComplexityLow    ContextTaskComplexity = "low"
	ContextTaskComplexityMedium ContextTaskComplexity = "medium"
	ContextTaskComplexityHigh   ContextTaskComplexity = "high"
)

type ContextTaskSignal struct {
	Query      string
	TaskKind   ContextTaskKind
	Complexity ContextTaskComplexity
	Mentions   []string
	Files      []string
	Symbols    []string
	ToolLikely bool
	GraphTerms map[string]struct{}
}

type ContextBudgetForecast struct {
	ModelContextWindow   int
	CurrentInputTokens   int
	MaxOutputTokens      int
	ReservedOutputTokens int
	ReservedToolTokens   int
	ReservedSafetyTokens int
	RequiredFreeTokens   int
	AvailableFreeTokens  int
	Pressure             float64
}

type ContextCompactionDecisionKind string

const (
	ContextCompactionNoOp      ContextCompactionDecisionKind = "no_op"
	ContextCompactionBackup    ContextCompactionDecisionKind = "backup_only"
	ContextCompactionRelevance ContextCompactionDecisionKind = "relevance_compact"
	ContextCompactionReserve   ContextCompactionDecisionKind = "reserve_compact"
	ContextCompactionTaskShift ContextCompactionDecisionKind = "task_shift_compact"
	ContextCompactionEmergency ContextCompactionDecisionKind = "emergency_threshold_compact"
)

type ContextCompactionDecision struct {
	Kind                   ContextCompactionDecisionKind
	Reason                 string
	TaskKind               ContextTaskKind
	Forecast               ContextBudgetForecast
	ShouldBackup           bool
	PreserveRecentMessages int
}

type ContextRangeScore struct {
	Start             int
	End               int
	Tokens            int
	LexicalScore      float64
	GraphScore        float64
	FileMentionScore  float64
	RecencyScore      float64
	ToolEvidenceScore float64
	TotalScore        float64
	Preserve          bool
}

type ContextLedgerZone string

const (
	ContextLedgerTaskState         ContextLedgerZone = "task_state"
	ContextLedgerActiveCode        ContextLedgerZone = "active_code"
	ContextLedgerRecentEvidence    ContextLedgerZone = "recent_evidence"
	ContextLedgerDecisionMemory    ContextLedgerZone = "decision_memory"
	ContextLedgerBackgroundHistory ContextLedgerZone = "background_history"
)

type ContextLedgerEntry struct {
	Start             int
	End               int
	Zone              ContextLedgerZone
	Tokens            int
	Score             float64
	PreserveCandidate bool
	Selected          bool
}

type ContextLedger struct {
	Entries         []ContextLedgerEntry
	TotalTokens     int
	PreserveBudget  int
	PreservedTokens int
}

// BuildContextTaskSignal builds the data needed by context task signal.
func BuildContextTaskSignal(query string) ContextTaskSignal {
	trimmed := strings.TrimSpace(query)
	lower := strings.ToLower(trimmed)
	taskKind := inferContextTaskKind(lower)
	signal := ContextTaskSignal{
		Query:      trimmed,
		TaskKind:   taskKind,
		Complexity: inferContextTaskComplexity(lower, taskKind),
		Mentions:   extractContextMentions(trimmed),
		Files:      extractContextFiles(trimmed),
		Symbols:    extractContextSymbols(trimmed),
	}
	signal.ToolLikely = inferContextToolLikely(lower, taskKind)
	return signal
}

// ForecastContextBudget implements the forecast context budget operation.
func ForecastContextBudget(signal ContextTaskSignal, currentTokens, modelContextWindow, maxOutputTokens int) ContextBudgetForecast {
	if modelContextWindow <= 0 {
		modelContextWindow = defaultUnknownContextWindowTokens
	}
	if maxOutputTokens <= 0 {
		maxOutputTokens = defaultMaxOutputTokens
	}

	toolReserve, outputReserve, safetyRatio := contextReservePolicy(signal.TaskKind)
	if signal.Complexity == ContextTaskComplexityHigh {
		toolReserve += 8_000
		outputReserve += 4_000
	} else if signal.Complexity == ContextTaskComplexityLow {
		toolReserve = maxInt(toolReserve/2, 2_000)
		outputReserve = maxInt(outputReserve/2, 2_000)
	}
	if signal.ToolLikely && toolReserve < 8_000 {
		toolReserve = 8_000
	}

	outputReserve = minInt(outputReserve, maxOutputTokens)
	safetyReserve := int(float64(modelContextWindow) * safetyRatio)
	safetyReserve = maxInt(safetyReserve, 2_000)

	requiredFree := outputReserve + toolReserve + safetyReserve
	availableFree := modelContextWindow - currentTokens
	pressureDenominator := availableFree
	if pressureDenominator < 1 {
		pressureDenominator = 1
	}

	return ContextBudgetForecast{
		ModelContextWindow:   modelContextWindow,
		CurrentInputTokens:   currentTokens,
		MaxOutputTokens:      maxOutputTokens,
		ReservedOutputTokens: outputReserve,
		ReservedToolTokens:   toolReserve,
		ReservedSafetyTokens: safetyReserve,
		RequiredFreeTokens:   requiredFree,
		AvailableFreeTokens:  availableFree,
		Pressure:             float64(requiredFree) / float64(pressureDenominator),
	}
}

// DecideProactiveCompaction implements the decide proactive compaction operation.
func DecideProactiveCompaction(signal ContextTaskSignal, forecast ContextBudgetForecast, compactableTokens, totalTokens int, oldSimilarity, recentSimilarity float64, taskShift bool) ContextCompactionDecision {
	decision := ContextCompactionDecision{
		Kind:                   ContextCompactionNoOp,
		Reason:                 "context has enough free budget for the next task",
		TaskKind:               signal.TaskKind,
		Forecast:               forecast,
		PreserveRecentMessages: proactivePreserveRecentMessages(signal),
	}
	if totalTokens <= 0 || compactableTokens < proactiveCompactionMinCompactableTokens {
		decision.Reason = "not enough compactable history"
		return decision
	}

	oldShare := float64(compactableTokens) / float64(totalTokens)
	weakOldContext := oldSimilarity <= relevanceCompactionMaxSimilarity
	if recentSimilarity > 0 && oldSimilarity < recentSimilarity {
		weakOldContext = true
	}
	highContextTask := contextTaskNeedsLargeReserve(signal.TaskKind)

	if forecast.CurrentInputTokens >= forecast.ModelContextWindow {
		decision.Kind = ContextCompactionEmergency
		decision.Reason = "estimated prompt already exceeds the model context window"
		decision.ShouldBackup = true
		return decision
	}
	if forecast.Pressure >= 1.0 {
		decision.Kind = ContextCompactionReserve
		decision.Reason = "next task needs more free context than is currently available"
		decision.ShouldBackup = true
		return decision
	}
	if forecast.Pressure >= 0.65 && weakOldContext && oldShare >= 0.25 {
		decision.Kind = ContextCompactionReserve
		decision.Reason = "next task has high context pressure and older history is weakly related"
		decision.ShouldBackup = true
		return decision
	}
	if taskShift && weakOldContext && oldShare >= 0.25 {
		decision.Kind = ContextCompactionTaskShift
		decision.Reason = "user signaled a task shift and older history is weakly related"
		decision.ShouldBackup = true
		return decision
	}
	if highContextTask && oldShare >= 0.35 && weakOldContext {
		decision.Kind = ContextCompactionRelevance
		decision.Reason = "large-context task can drop unrelated earlier history before provider request"
		decision.ShouldBackup = true
		return decision
	}
	if forecast.Pressure >= 0.5 && oldShare >= 0.45 {
		decision.Kind = ContextCompactionBackup
		decision.Reason = "context pressure is rising; checkpoint current transcript for recovery"
		decision.ShouldBackup = true
	}
	return decision
}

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

// ConversationRuntime.maybeProactiveContextCompaction implements the maybe proactive context
// compaction operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) maybeProactiveContextCompaction(ctx context.Context, userInput string) bool {
	if r == nil || r.session == nil {
		return false
	}
	if len(r.session.Messages) < proactiveCompactionMinMessages {
		return false
	}

	signal := BuildContextTaskSignal(userInput)
	signal.GraphTerms = r.taskGraphRelevanceTerms(userInput)
	preserve := proactivePreserveRecentMessages(signal)
	if len(r.session.Messages) <= preserve {
		return false
	}

	compactableEnd := len(r.session.Messages) - preserve
	start := relevanceCompactionStart(r.session.Messages)
	if compactableEnd <= start {
		return false
	}
	compactable := r.session.Messages[start:compactableEnd]
	recent := r.session.Messages[compactableEnd:]
	compactableTokens := session.EstimateTokens(compactable)
	totalTokens := session.EstimateTokens(r.session.Messages)
	if compactableTokens < proactiveCompactionMinCompactableTokens || totalTokens == 0 {
		return false
	}

	currentTerms := relevanceTerms(userInput)
	oldTerms := relevanceTerms(messagesRelevanceText(compactable))
	recentTerms := relevanceTerms(messagesRelevanceText(recent))
	if len(signal.GraphTerms) >= 2 {
		oldGraphOverlap := termIntersectionCount(oldTerms, signal.GraphTerms)
		recentGraphOverlap := termIntersectionCount(recentTerms, signal.GraphTerms)
		if oldGraphOverlap >= 2 && oldGraphOverlap >= recentGraphOverlap {
			forecast := ForecastContextBudget(signal, r.apiClient.EstimateTokens(r.session.Messages), modelContextWindowForClient(r.apiClient, r.autoCompactionThreshold), r.maxTokens)
			if forecast.Pressure < 1.0 {
				return false
			}
		}
	}

	oldSimilarity := jaccardSimilarity(currentTerms, oldTerms)
	recentSimilarity := jaccardSimilarity(currentTerms, recentTerms)
	taskShift := relevanceTaskShiftSignal(userInput)
	currentTokens := r.apiClient.EstimateTokens(r.session.Messages)
	forecast := ForecastContextBudget(signal, currentTokens, modelContextWindowForClient(r.apiClient, r.autoCompactionThreshold), r.maxTokens)
	decision := DecideProactiveCompaction(signal, forecast, compactableTokens, totalTokens, oldSimilarity, recentSimilarity, taskShift)

	if decision.Kind == ContextCompactionNoOp {
		r.logDebug("turn.proactive_compaction_noop",
			"session_id", r.session.SessionID,
			"reason", decision.Reason,
			"task_kind", string(signal.TaskKind),
			"pressure", forecast.Pressure,
			"available_free_tokens", forecast.AvailableFreeTokens,
			"required_free_tokens", forecast.RequiredFreeTokens,
		)
		return false
	}
	rangeScores := ScoreContextRanges(r.session.Messages, start, compactableEnd, signal, currentTerms)
	contextLedger := BuildContextLedger(r.session.Messages, rangeScores, signal, compactableTokens, forecast)
	preserveRanges, contextLedger := SelectContextLedgerPreserveRanges(contextLedger)
	contextLedgerSummary := contextLedger.Summary()
	if contextLedgerSummary != "" {
		r.logDebug("turn.context_ledger",
			"session_id", r.session.SessionID,
			"summary", contextLedgerSummary,
			"preserve_budget", contextLedger.PreserveBudget,
			"preserved_tokens", contextLedger.PreservedTokens,
			"entry_count", len(contextLedger.Entries),
		)
	}
	compactMessages := compactedMessagesForCapsule(r.session.Messages, start, compactableEnd, preserveRanges)

	backupPath := ""
	if decision.ShouldBackup {
		path, err := writeContextBackup(r.session, decision)
		if err != nil {
			r.logError("turn.context_backup_failed", err,
				"session_id", r.session.SessionID,
				"reason", string(decision.Kind),
			)
		} else {
			backupPath = path
			r.logInfo("turn.context_backup_written",
				"session_id", r.session.SessionID,
				"path", backupPath,
				"reason", string(decision.Kind),
			)
		}
	}

	if decision.Kind == ContextCompactionBackup {
		r.recordPreflightCompactionEvent(&types.AutoCompactionEvent{
			Reason:              string(decision.Kind),
			TaskKind:            string(signal.TaskKind),
			BackupPath:          backupPath,
			BeforeTokens:        currentTokens,
			AfterTokens:         currentTokens,
			RequiredFreeTokens:  forecast.RequiredFreeTokens,
			AvailableFreeTokens: forecast.AvailableFreeTokens,
			Pressure:            forecast.Pressure,
		})
		return false
	}

	beforeTokens := r.apiClient.EstimateTokens(r.session.Messages)
	summaryOverride := r.generateLLMContextCapsule(ctx, signal, decision, contextLedgerSummary, compactMessages)
	if summaryOverride != "" {
		r.logInfo("turn.llm_context_capsule_generated",
			"session_id", r.session.SessionID,
			"task_kind", string(signal.TaskKind),
			"chars", len(summaryOverride),
		)
	}
	result, err := session.CompactSessionWithPlan(r.session, session.CompactionPlan{
		PreserveRecentMessages: preserve,
		MaxEstimatedTokens:     0,
		Reason:                 decision.Reason,
		TaskKind:               string(signal.TaskKind),
		CurrentTask:            signal.Query,
		ContextLedger:          contextLedgerSummary,
		SummaryOverride:        summaryOverride,
		BackupPath:             backupPath,
		CompactRanges:          []session.MessageRange{{Start: start, End: compactableEnd}},
		PreserveRanges:         preserveRanges,
	})
	if err != nil || result.RemovedMessageCount == 0 {
		if err != nil {
			r.logError("turn.proactive_compaction_failed", err,
				"session_id", r.session.SessionID,
				"reason", decision.Reason,
				"task_kind", string(signal.TaskKind),
				"before_tokens", beforeTokens,
			)
		} else {
			r.logDebug("turn.proactive_compaction_noop",
				"session_id", r.session.SessionID,
				"reason", "no_messages_removed",
				"task_kind", string(signal.TaskKind),
				"before_tokens", beforeTokens,
			)
		}
		return false
	}
	afterTokens := r.apiClient.EstimateTokens(r.session.Messages)
	r.recordPreflightCompactionEvent(&types.AutoCompactionEvent{
		RemovedMessageCount: result.RemovedMessageCount,
		Reason:              string(decision.Kind),
		TaskKind:            string(signal.TaskKind),
		BackupPath:          backupPath,
		BeforeTokens:        beforeTokens,
		AfterTokens:         afterTokens,
		RequiredFreeTokens:  forecast.RequiredFreeTokens,
		AvailableFreeTokens: forecast.AvailableFreeTokens,
		Pressure:            forecast.Pressure,
	})
	return true
}

// ConversationRuntime.recordPreflightCompactionEvent implements the record preflight
// compaction event operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) recordPreflightCompactionEvent(event *types.AutoCompactionEvent) {
	if r == nil || event == nil {
		return
	}
	r.traceContextCompaction("preflight", event)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.preflightAutoCompaction = mergeAutoCompactionEvents(r.preflightAutoCompaction, event)
}

// ConversationRuntime.traceContextCompaction implements the trace context compaction operation
// for the ConversationRuntime receiver.
func (r *ConversationRuntime) traceContextCompaction(stage string, event *types.AutoCompactionEvent) {
	if r == nil || event == nil {
		return
	}
	if r.sessionTracer != nil {
		r.sessionTracer.RecordContextCompaction(stage, event)
	}
	sessionID := ""
	messageCount := 0
	if r.session != nil {
		sessionID = r.session.SessionID
		messageCount = r.session.MessageCount()
	}
	r.logDebug("turn.context_compaction_event",
		"session_id", sessionID,
		"stage", stage,
		"reason", event.Reason,
		"task_kind", event.TaskKind,
		"removed_message_count", event.RemovedMessageCount,
		"before_tokens", event.BeforeTokens,
		"after_tokens", event.AfterTokens,
		"saved_tokens", max(0, event.BeforeTokens-event.AfterTokens),
		"required_free_tokens", event.RequiredFreeTokens,
		"available_free_tokens", event.AvailableFreeTokens,
		"pressure", event.Pressure,
		"backup_path", event.BackupPath,
		"message_count", messageCount,
	)
}

// mergeAutoCompactionEvents implements the merge auto compaction events operation.
func mergeAutoCompactionEvents(left, right *types.AutoCompactionEvent) *types.AutoCompactionEvent {
	if left == nil {
		return cloneAutoCompactionEvent(right)
	}
	if right == nil {
		return cloneAutoCompactionEvent(left)
	}
	merged := *left
	merged.RemovedMessageCount += right.RemovedMessageCount
	merged.AfterTokens = right.AfterTokens
	if merged.BeforeTokens == 0 {
		merged.BeforeTokens = right.BeforeTokens
	}
	if merged.RequiredFreeTokens == 0 {
		merged.RequiredFreeTokens = right.RequiredFreeTokens
	}
	if merged.AvailableFreeTokens == 0 {
		merged.AvailableFreeTokens = right.AvailableFreeTokens
	}
	if right.Pressure > merged.Pressure {
		merged.Pressure = right.Pressure
	}
	merged.Reason = joinEventField(merged.Reason, right.Reason)
	merged.TaskKind = joinEventField(merged.TaskKind, right.TaskKind)
	merged.BackupPath = joinEventField(merged.BackupPath, right.BackupPath)
	return &merged
}

// cloneAutoCompactionEvent implements the clone auto compaction event operation.
func cloneAutoCompactionEvent(event *types.AutoCompactionEvent) *types.AutoCompactionEvent {
	if event == nil {
		return nil
	}
	cloned := *event
	return &cloned
}

// joinEventField implements the join event field operation.
func joinEventField(left, right string) string {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" {
		return right
	}
	if right == "" || right == left || strings.Contains(left, right) {
		return left
	}
	return left + "+" + right
}

// inferContextTaskKind implements the infer context task kind operation.
func inferContextTaskKind(lower string) ContextTaskKind {
	switch {
	case contextContainsAny(lower, "/gsd", "autonomous", "team_create", "team create", "roadmap phase", "automation", "cron", "worker", "agent"):
		return ContextTaskAutomation
	case contextContainsAny(lower, "debug", "root cause", "stack trace", "panic:", "exception", "traceback", "404", "500", "error", "failed", "failing"):
		return ContextTaskDebug
	case contextContainsAny(lower, "review", "qa", "verify", "regression", "test output", "diff", "quality", "audit"):
		return ContextTaskReview
	case contextContainsAny(lower, "architecture", "architect", "system design", "tech stack", "design system"):
		return ContextTaskArchitecture
	case contextContainsAny(lower, "research", "compare", "analysis", "investigate", "study", "plan"):
		return ContextTaskResearch
	case contextContainsAny(lower, "summary", "summarize", "handoff", "compact", "document"):
		return ContextTaskSummary
	case contextContainsAny(lower, "implement", "build", "fix", "add", "update", "edit", "create", "refactor",
		"let's do it", "lets do it", "let do it", "go ahead", "proceed", "ship it", "make the change", "apply the change", "patch it", "code it", "start coding", "start implementation"):
		return ContextTaskImplement
	default:
		return ContextTaskGeneral
	}
}

// inferContextTaskComplexity implements the infer context task complexity operation.
func inferContextTaskComplexity(lower string, kind ContextTaskKind) ContextTaskComplexity {
	if contextContainsAny(lower, "fully", "complete", "production", "all recommended", "deep research", "architecture", "autonomous", "large", "multi-provider", "knowledge graph") {
		return ContextTaskComplexityHigh
	}
	if contextContainsAny(lower, "small", "minor", "typo", "quick", "one line") {
		return ContextTaskComplexityLow
	}
	switch kind {
	case ContextTaskAutomation, ContextTaskArchitecture, ContextTaskResearch:
		return ContextTaskComplexityHigh
	case ContextTaskDebug, ContextTaskReview, ContextTaskImplement:
		return ContextTaskComplexityMedium
	default:
		return ContextTaskComplexityMedium
	}
}

// inferContextToolLikely implements the infer context tool likely operation.
func inferContextToolLikely(lower string, kind ContextTaskKind) bool {
	switch kind {
	case ContextTaskAutomation, ContextTaskImplement, ContextTaskDebug, ContextTaskReview, ContextTaskResearch, ContextTaskArchitecture:
		return true
	}
	return contextContainsAny(lower, "run", "test", "search", "read", "open", "write", "edit", "grep", "rg", "tool", "lsp")
}

// contextReservePolicy implements the context reserve policy operation.
func contextReservePolicy(kind ContextTaskKind) (toolReserve int, outputReserve int, safetyRatio float64) {
	switch kind {
	case ContextTaskSummary:
		return 4_000, 6_000, 0.05
	case ContextTaskImplement:
		return 24_000, 12_000, 0.10
	case ContextTaskDebug:
		return 32_000, 12_000, 0.12
	case ContextTaskReview:
		return 36_000, 12_000, 0.12
	case ContextTaskResearch, ContextTaskArchitecture:
		return 40_000, 16_000, 0.15
	case ContextTaskAutomation:
		return 48_000, 16_000, 0.15
	default:
		return 12_000, 8_000, 0.08
	}
}

// proactivePreserveRecentMessages implements the proactive preserve recent messages operation.
func proactivePreserveRecentMessages(signal ContextTaskSignal) int {
	switch signal.TaskKind {
	case ContextTaskAutomation, ContextTaskDebug, ContextTaskReview, ContextTaskResearch, ContextTaskArchitecture:
		return 10
	case ContextTaskSummary:
		return 6
	default:
		return relevanceCompactionPreserveRecentMessages
	}
}

// contextTaskNeedsLargeReserve implements the context task needs large reserve operation.
func contextTaskNeedsLargeReserve(kind ContextTaskKind) bool {
	switch kind {
	case ContextTaskAutomation, ContextTaskDebug, ContextTaskReview, ContextTaskResearch, ContextTaskArchitecture:
		return true
	default:
		return false
	}
}

// modelContextWindowForClient implements the model context window for client operation.
func modelContextWindowForClient(client *api.Client, threshold uint32) int {
	if client != nil {
		if effective := client.EffectiveContextWindow(); effective > 0 {
			return int(effective)
		}
		if limit := api.GetModelTokenLimit(client.Model()); limit != nil && limit.ContextWindowTokens > 0 {
			return int(limit.ContextWindowTokens)
		}
	}
	if threshold != 0 && threshold != UnlimitedAutoCompactionThreshold {
		return maxInt(int(threshold)*2, int(threshold)+defaultMaxOutputTokens)
	}
	return defaultUnknownContextWindowTokens
}

// writeContextBackup implements the write context backup operation.
func writeContextBackup(sess *session.Session, decision ContextCompactionDecision) (string, error) {
	if sess == nil {
		return "", fmt.Errorf("session is nil")
	}
	root := sess.WorkspaceRoot()
	if root == "" && sess.PersistencePath() != "" {
		root = filepath.Dir(sess.PersistencePath())
	}
	if root == "" {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}

	dir := filepath.Join(root, ".tastecode", "context-backups", "session-"+sanitizeBackupPathComponent(sess.SessionID))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	createdAt := time.Now().UTC()
	reason := string(decision.Kind)
	name := fmt.Sprintf("%s-%s.json", createdAt.Format("20060102T150405.000000000Z"), sanitizeBackupPathComponent(reason))
	path := filepath.Join(dir, name)

	messages := make([]types.ConversationMessage, len(sess.Messages))
	copy(messages, sess.Messages)
	snapshot := session.ContextBackupSnapshot{
		SessionID:          sess.SessionID,
		CreatedAt:          createdAt.Format(time.RFC3339Nano),
		Reason:             reason,
		TaskKind:           string(decision.TaskKind),
		CurrentTokens:      decision.Forecast.CurrentInputTokens,
		RequiredFreeTokens: decision.Forecast.RequiredFreeTokens,
		MessageCount:       len(messages),
		Messages:           messages,
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	cleanupContextBackups(dir, proactiveContextBackupRetention)
	return path, nil
}

// cleanupContextBackups implements the cleanup context backups operation.
func cleanupContextBackups(dir string, keep int) {
	if keep <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var files []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Strings(files)
	for len(files) > keep {
		_ = os.Remove(files[0])
		files = files[1:]
	}
}

// sanitizeBackupPathComponent implements the sanitize backup path component operation.
func sanitizeBackupPathComponent(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// extractContextMentions implements the extract context mentions operation.
func extractContextMentions(text string) []string {
	seen := map[string]struct{}{}
	var mentions []string
	for _, raw := range strings.Fields(text) {
		token := strings.Trim(raw, "`'\"()[]{}<>,;:")
		if token == "" {
			continue
		}
		if strings.HasPrefix(token, "@") || strings.HasPrefix(token, "#") || strings.HasPrefix(token, "/") || strings.Contains(token, ".") {
			if _, ok := seen[token]; !ok {
				seen[token] = struct{}{}
				mentions = append(mentions, token)
			}
		}
	}
	sort.Strings(mentions)
	return mentions
}

// extractContextFiles implements the extract context files operation.
func extractContextFiles(text string) []string {
	seen := map[string]struct{}{}
	var files []string
	for _, raw := range strings.Fields(text) {
		token := strings.Trim(raw, "`'\"()[]{}<>,;:")
		if !looksLikeFileMention(token) {
			continue
		}
		if _, ok := seen[token]; !ok {
			seen[token] = struct{}{}
			files = append(files, token)
		}
	}
	sort.Strings(files)
	return files
}

// extractContextSymbols implements the extract context symbols operation.
func extractContextSymbols(text string) []string {
	seen := map[string]struct{}{}
	var symbols []string
	for _, raw := range strings.Fields(text) {
		token := strings.Trim(raw, "`'\"()[]{}<>,;:")
		if len(token) < 3 || looksLikeFileMention(token) {
			continue
		}
		if strings.Contains(token, "::") || strings.Contains(token, ".") || hasMixedCase(token) {
			if _, ok := seen[token]; !ok {
				seen[token] = struct{}{}
				symbols = append(symbols, token)
			}
		}
	}
	sort.Strings(symbols)
	return symbols
}

// looksLikeFileMention implements the looks like file mention operation.
func looksLikeFileMention(token string) bool {
	if token == "" {
		return false
	}
	lower := strings.ToLower(token)
	if strings.Contains(token, "/") {
		return true
	}
	for _, suffix := range []string{".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs", ".md", ".json", ".yaml", ".yml", ".toml", ".sql", ".css", ".html"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// hasMixedCase implements the has mixed case operation.
func hasMixedCase(token string) bool {
	hasLower := false
	hasUpper := false
	for _, r := range token {
		if r >= 'a' && r <= 'z' {
			hasLower = true
		}
		if r >= 'A' && r <= 'Z' {
			hasUpper = true
		}
	}
	return hasLower && hasUpper
}

// contextContainsAny implements the context contains any operation.
func contextContainsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

// minInt implements the min int operation.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
