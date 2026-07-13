// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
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
func modelContextWindowForClient(client Provider, threshold uint32) int {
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
