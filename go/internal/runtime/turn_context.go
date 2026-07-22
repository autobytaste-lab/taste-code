// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	promptpkg "github.com/autobytaste-lab/tastecode-go/internal/prompt"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// maybePreflightCompaction checks if we need to compact before sending the API request.
// It returns true only when the caller should stop the turn. A compacted session
// can still be over budget when only the summary and protected recent work remain;
// in that case the correct behavior is to proceed with the provider request.
func (r *ConversationRuntime) maybePreflightCompaction(ctx context.Context) bool {
	if r.session.MessageCount() == 0 {
		return false
	}

	estimatedTokens := r.provider.EstimateTokens(r.session.Messages)
	threshold := r.effectiveAutoCompactionThreshold()
	if threshold <= 0 || estimatedTokens < threshold {
		return false
	}
	r.logDebug("turn.preflight_compaction_needed",
		"session_id", r.session.SessionID,
		"estimated_tokens", estimatedTokens,
		"threshold", threshold,
		"message_count", r.session.MessageCount(),
	)

	result, err := session.CompactSession(r.session, session.CompactionConfig{
		PreserveRecentMessages: 4,
		MaxEstimatedTokens:     0, // aggressive — compact as much as possible
	})
	if err != nil {
		r.logError("turn.preflight_compaction_failed", err,
			"session_id", r.session.SessionID,
			"estimated_tokens", estimatedTokens,
			"threshold", threshold,
		)
		return false
	}

	if result.RemovedMessageCount > 0 {
		r.recordPreflightCompactionEvent(&types.AutoCompactionEvent{
			RemovedMessageCount: result.RemovedMessageCount,
			Reason:              string(ContextCompactionEmergency),
			BeforeTokens:        estimatedTokens,
			AfterTokens:         r.provider.EstimateTokens(r.session.Messages),
		})
		// CompactSession mutates the active session and records compaction
		// metadata; continue with a reduced transcript.
		return false
	}

	// Nothing to compact — we're at the boundary where
	// compactable messages <= preserve_recent_messages. Keep going so
	// relevance/proactive compaction never silently stops the active task.
	r.logDebug("turn.preflight_compaction_noop",
		"session_id", r.session.SessionID,
		"estimated_tokens", estimatedTokens,
		"threshold", threshold,
		"message_count", r.session.MessageCount(),
	)
	return false
}

const (
	relevanceCompactionPreserveRecentMessages = 8
	relevanceCompactionMinMessages            = 14
	relevanceCompactionMinCompactableTokens   = 1200
	relevanceCompactionMaxSimilarity          = 0.08
	relevanceCompactionMinOldTokenShare       = 0.45
)

// ConversationRuntime.maybeRelevanceCompaction implements the maybe relevance compaction
// operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) maybeRelevanceCompaction(userInput string) bool {
	if r == nil || r.session == nil || r.autoCompactionThreshold == UnlimitedAutoCompactionThreshold {
		return false
	}
	if len(r.session.Messages) < relevanceCompactionMinMessages {
		return false
	}
	currentTerms := relevanceTerms(userInput)
	if len(currentTerms) < 2 {
		return false
	}
	preserve := relevanceCompactionPreserveRecentMessages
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
	if compactableTokens < relevanceCompactionMinCompactableTokens || totalTokens == 0 {
		return false
	}
	if float64(compactableTokens)/float64(totalTokens) < relevanceCompactionMinOldTokenShare {
		return false
	}
	oldTerms := relevanceTerms(messagesRelevanceText(compactable))
	recentTerms := relevanceTerms(messagesRelevanceText(recent))
	graphTerms := r.taskGraphRelevanceTerms(userInput)
	if len(graphTerms) >= 2 {
		oldGraphOverlap := termIntersectionCount(oldTerms, graphTerms)
		recentGraphOverlap := termIntersectionCount(recentTerms, graphTerms)
		if oldGraphOverlap >= 2 && oldGraphOverlap >= recentGraphOverlap {
			return false
		}
	}
	oldSimilarity := jaccardSimilarity(currentTerms, oldTerms)
	recentSimilarity := jaccardSimilarity(currentTerms, recentTerms)
	taskShift := relevanceTaskShiftSignal(userInput)
	if oldSimilarity > relevanceCompactionMaxSimilarity && !taskShift {
		return false
	}
	if recentSimilarity > 0 && oldSimilarity >= recentSimilarity && !taskShift {
		return false
	}
	result, err := session.CompactSession(r.session, session.CompactionConfig{
		PreserveRecentMessages: preserve,
		MaxEstimatedTokens:     0,
	})
	return err == nil && result.RemovedMessageCount > 0
}

// ConversationRuntime.taskGraphRelevanceTerms implements the task graph relevance terms
// operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) taskGraphRelevanceTerms(userInput string) map[string]struct{} {
	if r == nil || r.promptContextProvider == nil || strings.TrimSpace(userInput) == "" {
		return nil
	}
	provider, ok := r.promptContextProvider.(promptTaskContextProvider)
	if !ok {
		return nil
	}
	taskContext, err := provider.GetTaskContext(userInput)
	if err != nil || strings.TrimSpace(taskContext) == "" {
		return nil
	}
	return relevanceTerms(taskContext)
}

// termIntersectionCount implements the term intersection count operation.
func termIntersectionCount(a, b map[string]struct{}) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	count := 0
	for term := range a {
		if _, ok := b[term]; ok {
			count++
		}
	}
	return count
}

// relevanceCompactionStart implements the relevance compaction start operation.
func relevanceCompactionStart(messages []types.ConversationMessage) int {
	if len(messages) == 0 || messages[0].Role != types.MessageRoleSystem {
		return 0
	}
	if strings.Contains(messages[0].TextContent(), "This session is being continued from a previous conversation that ran out of context.") {
		return 1
	}
	return 0
}

// messagesRelevanceText implements the messages relevance text operation.
func messagesRelevanceText(messages []types.ConversationMessage) string {
	var b strings.Builder
	for _, msg := range messages {
		for _, block := range msg.Blocks {
			switch block.Type {
			case "text":
				b.WriteString(block.Text)
				b.WriteByte('\n')
			case "tool_use":
				b.WriteString(block.ToolName)
				b.WriteByte(' ')
				b.WriteString(block.ToolInput)
				b.WriteByte('\n')
			case "tool_result":
				b.WriteString(block.ToolName)
				b.WriteByte(' ')
				if len(block.Output) > 1200 {
					b.WriteString(block.Output[:1200])
				} else {
					b.WriteString(block.Output)
				}
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}

// relevanceTerms implements the relevance terms operation.
func relevanceTerms(text string) map[string]struct{} {
	terms := map[string]struct{}{}
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		token := b.String()
		b.Reset()
		if len(token) < 3 || relevanceStopWords[token] {
			return
		}
		terms[token] = struct{}{}
	}
	for _, r := range strings.ToLower(text) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return terms
}

// jaccardSimilarity implements the jaccard similarity operation.
func jaccardSimilarity(left, right map[string]struct{}) float64 {
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	intersection := 0
	for term := range left {
		if _, ok := right[term]; ok {
			intersection++
		}
	}
	union := len(left) + len(right) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

// relevanceTaskShiftSignal implements the relevance task shift signal operation.
func relevanceTaskShiftSignal(input string) bool {
	lower := strings.ToLower(input)
	for _, phrase := range []string{
		"new task", "different task", "another task", "unrelated", "switch to",
		"now work on", "let's work on", "start new", "next task",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

var relevanceStopWords = map[string]bool{
	"the": true, "and": true, "for": true, "you": true, "that": true, "this": true,
	"with": true, "from": true, "have": true, "has": true, "are": true, "was": true,
	"were": true, "will": true, "would": true, "could": true, "should": true,
	"not": true, "but": true, "can": true, "all": true, "any": true, "into": true,
	"when": true, "then": true, "than": true, "there": true, "their": true,
	"about": true, "current": true, "context": true, "task": true, "work": true,
	"feature": true, "issue": true, "fix": true, "build": true, "make": true,
	"update": true, "change": true, "code": true, "file": true, "files": true,
}

// maybePostTurnCompaction checks if we need to compact after completing a turn.
func (r *ConversationRuntime) maybePostTurnCompaction() *types.AutoCompactionEvent {
	cumulativeInput := r.cumulativeUsage.InputTokens
	activeTokens := r.provider.EstimateTokens(r.session.Messages)
	providerThreshold := r.providerWindowCompactionThreshold()
	providerThresholdExceeded := providerThreshold > 0 && activeTokens >= providerThreshold
	configuredThresholdExceeded := r.autoCompactionThreshold != UnlimitedAutoCompactionThreshold &&
		cumulativeInput >= uint64(r.autoCompactionThreshold)
	if !providerThresholdExceeded && !configuredThresholdExceeded {
		return nil
	}
	r.logDebug("turn.post_turn_compaction_needed",
		"session_id", r.session.SessionID,
		"active_tokens", activeTokens,
		"cumulative_input_tokens", cumulativeInput,
		"provider_threshold", providerThreshold,
		"configured_threshold", r.autoCompactionThreshold,
		"provider_threshold_exceeded", providerThresholdExceeded,
		"configured_threshold_exceeded", configuredThresholdExceeded,
	)

	beforeTokens := activeTokens
	maxEstimatedTokens := providerThreshold
	if configuredThresholdExceeded && r.autoCompactionThreshold != 0 && r.autoCompactionThreshold != UnlimitedAutoCompactionThreshold {
		maxEstimatedTokens = int(r.autoCompactionThreshold)
	}
	result, err := session.CompactSession(r.session, session.CompactionConfig{
		PreserveRecentMessages: 4,
		MaxEstimatedTokens:     maxEstimatedTokens,
	})
	if err != nil {
		r.logError("turn.post_turn_compaction_failed", err,
			"session_id", r.session.SessionID,
			"active_tokens", activeTokens,
			"max_estimated_tokens", maxEstimatedTokens,
		)
		return nil
	}

	if result.RemovedMessageCount == 0 {
		r.logDebug("turn.post_turn_compaction_noop",
			"session_id", r.session.SessionID,
			"active_tokens", activeTokens,
			"max_estimated_tokens", maxEstimatedTokens,
			"message_count", r.session.MessageCount(),
		)
		return nil
	}

	return &types.AutoCompactionEvent{
		RemovedMessageCount: result.RemovedMessageCount,
		Reason:              postTurnCompactionReason(providerThresholdExceeded, configuredThresholdExceeded),
		BeforeTokens:        beforeTokens,
		AfterTokens:         r.provider.EstimateTokens(r.session.Messages),
	}
}

// postTurnCompactionReason implements the post turn compaction reason operation.
func postTurnCompactionReason(providerWindowExceeded, configuredThresholdExceeded bool) string {
	if providerWindowExceeded && !configuredThresholdExceeded {
		return "post_turn_provider_window_compact"
	}
	return "post_turn_threshold_compact"
}

// Session returns the current session.
func (r *ConversationRuntime) Session() *session.Session { return r.session }

// AutoByTastetate returns the current runtime AutoByTaste gate state.
func (r *ConversationRuntime) AutoByTastetate() AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return AutoByTastetateFromSession(r.session.AutoByTaste)
}

// SetAutoByTastetate persists the runtime AutoByTaste gate state on the session.
func (r *ConversationRuntime) SetAutoByTastetate(state AutoByTastetate) {
	if r == nil || r.session == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.session.AutoByTaste = state.ToSessionState()
}

// MarkAutoByTasteMilestone records a AutoByTaste milestone and persists the updated state.
func (r *ConversationRuntime) MarkAutoByTasteMilestone(milestone AutoByTasteMilestone) AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := AutoByTastetateFromSession(r.session.AutoByTaste)
	state.MarkMilestone(milestone)
	r.session.AutoByTaste = state.ToSessionState()
	return state
}

// InferAutoByTasteFromToolResult updates active AutoByTaste gate state from a completed tool call.
func (r *ConversationRuntime) InferAutoByTasteFromToolResult(toolName, input, output string) AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := AutoByTastetateFromSession(r.session.AutoByTaste)
	if state.InferFromToolResult(toolName, input, output) {
		r.session.AutoByTaste = state.ToSessionState()
	}
	return state
}

// InferAutoByTasteFromUserText updates active AutoByTaste gate state from explicit user approval text.
func (r *ConversationRuntime) InferAutoByTasteFromUserText(text string) AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := AutoByTastetateFromSession(r.session.AutoByTaste)
	if state.InferFromUserText(text) {
		r.session.AutoByTaste = state.ToSessionState()
	}
	return state
}

// CumulativeUsage returns the cumulative token usage for this runtime.
func (r *ConversationRuntime) CumulativeUsage() types.CumulativeUsage {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cumulativeUsage
}

// UsageTracker returns the usage tracker for this runtime.
func (r *ConversationRuntime) UsageTracker() *UsageTracker {
	return &r.usageTracker
}

// EstimatedTokens returns the estimated token count for the current session.
func (r *ConversationRuntime) EstimatedTokens() int {
	if r == nil || r.session == nil || r.provider == nil {
		return 0
	}
	return r.provider.EstimateTokens(r.session.Messages)
}

// ProviderContextEstimatedTokens returns the token estimate for the transcript
// after applying provider-facing projection compaction. This is the value that
// should drive live context-window UI because the provider never receives the
// full local transcript when large tool outputs or text blocks are projected.
func (r *ConversationRuntime) ProviderContextEstimatedTokens() int {
	if r == nil || r.session == nil || r.provider == nil {
		return 0
	}
	messages, _ := projectMessagesForProviderContext(r.session.Messages, r.providerWindowCompactionThreshold(), r.provider.EstimateTokens)
	return r.provider.EstimateTokens(messages)
}

// ProviderContextEstimatedTokensForInput returns the provider-facing token
// estimate after adding a pending user input and applying the same bounded
// provider-context projection used before real model requests.
func (r *ConversationRuntime) ProviderContextEstimatedTokensForInput(input string) int {
	if r == nil || r.session == nil || r.provider == nil {
		return 0
	}
	messages := append([]types.ConversationMessage(nil), r.session.Messages...)
	if strings.TrimSpace(input) != "" {
		messages = append(messages, types.NewUserText(input))
	}
	projected, _ := projectMessagesForProviderContext(messages, r.providerWindowCompactionThreshold(), r.provider.EstimateTokens)
	return r.provider.EstimateTokens(projected)
}

// EffectiveContextWindow returns the configured provider-facing context window.
func (r *ConversationRuntime) EffectiveContextWindow() uint32 {
	if r == nil || r.provider == nil {
		return 0
	}
	return r.provider.EffectiveContextWindow()
}

// ConversationRuntime.effectiveAutoCompactionThreshold implements the effective auto
// compaction threshold operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) effectiveAutoCompactionThreshold() int {
	if r == nil {
		return defaultAutoCompactionInputTokensThreshold
	}
	providerThreshold := r.providerWindowCompactionThreshold()
	if r.autoCompactionThreshold != 0 && r.autoCompactionThreshold != UnlimitedAutoCompactionThreshold {
		configured := int(r.autoCompactionThreshold)
		if providerThreshold > 0 && providerThreshold < configured {
			return providerThreshold
		}
		return configured
	}
	if providerThreshold > 0 {
		return providerThreshold
	}
	return defaultAutoCompactionInputTokensThreshold
}

// ConversationRuntime.providerWindowCompactionThreshold implements the provider window
// compaction threshold operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) providerWindowCompactionThreshold() int {
	if r == nil {
		return 0
	}
	modelWindow := modelContextWindowForClient(r.provider, 0)
	if modelWindow <= 0 {
		return 0
	}
	outputReserve := r.maxTokens
	if outputReserve <= 0 {
		outputReserve = defaultMaxOutputTokens
	}
	if outputReserve > modelWindow/2 {
		outputReserve = modelWindow / 2
	}
	safetyReserve := providerContextSafetyReserve(modelWindow)
	threshold := modelWindow - outputReserve - safetyReserve
	minThreshold := modelWindow / 2
	if threshold < minThreshold {
		threshold = minThreshold
	}
	if threshold < 1 {
		return 1
	}
	return threshold
}

func providerContextSafetyReserve(modelWindow int) int {
	if modelWindow <= 0 {
		return 0
	}
	safetyReserve := int(float64(modelWindow) * 0.05)
	if safetyReserve < 2_000 {
		safetyReserve = 2_000
	}
	return safetyReserve
}

func providerRequestOverheadTokens(opts api.SendOptions) int {
	total := estimateRuntimeSerializedTokens(opts.SystemPrompt)
	if len(opts.Tools) > 0 {
		total += estimateRuntimeSerializedTokens(opts.Tools)
	}
	if opts.ToolChoice != nil {
		total += estimateRuntimeSerializedTokens(opts.ToolChoice)
	}
	if len(opts.StopSequences) > 0 {
		total += estimateRuntimeSerializedTokens(opts.StopSequences)
	}
	if strings.TrimSpace(opts.ReasoningEffort) != "" {
		total += estimateRuntimeSerializedTokens(opts.ReasoningEffort)
	}
	if total < 0 {
		return 0
	}
	return total
}

func estimateRuntimeSerializedTokens(value interface{}) int {
	switch v := value.(type) {
	case nil:
		return 0
	case string:
		if strings.TrimSpace(v) == "" {
			return 0
		}
	case []api.ToolDef:
		if len(v) == 0 {
			return 0
		}
	case []string:
		if len(v) == 0 {
			return 0
		}
	}
	data, err := json.Marshal(value)
	if err != nil || len(data) == 0 {
		return 0
	}
	return len(data)/4 + 1
}

// ForkSession creates a copy of the current session with new provenance metadata.
func (r *ConversationRuntime) ForkSession(branchName string) *session.Session {
	return r.session.Fork(branchName)
}

// IntoSession returns ownership of the session.
func (r *ConversationRuntime) IntoSession() *session.Session {
	return r.session
}

// ConversationRuntime.enrichedSystemPrompt implements the enriched system prompt operation for
// the ConversationRuntime receiver.
func (r *ConversationRuntime) enrichedSystemPrompt(systemPrompt string, taskQuery string) string {
	systemPrompt = ensureSystemPromptDynamicBoundary(systemPrompt)
	if r == nil || r.promptContextProvider == nil {
		return appendHostEnvironmentContext(systemPrompt)
	}
	req, err := promptpkg.NewPromptBuilder(systemPrompt, r.promptContextProvider).Build(nil, nil)
	if err != nil {
		sessionID := ""
		if r.session != nil {
			sessionID = r.session.SessionID
		}
		r.logError("prompt.context_build_failed", err, "session_id", sessionID)
		return appendHostEnvironmentContext(systemPrompt)
	}
	enriched := req.System
	if provider, ok := r.promptContextProvider.(promptTaskContextProvider); ok && strings.TrimSpace(taskQuery) != "" {
		taskContext, err := provider.GetTaskContext(taskQuery)
		if err != nil {
			sessionID := ""
			if r.session != nil {
				sessionID = r.session.SessionID
			}
			r.logError("prompt.task_context_build_failed", err, "session_id", sessionID)
		} else if strings.TrimSpace(taskContext) != "" {
			enriched += "\n\n## Task Context\n" + strings.TrimSpace(taskContext)
		}
	}
	return appendHostEnvironmentContext(enriched)
}
