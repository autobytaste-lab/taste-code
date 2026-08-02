// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// RunOption holds options for a single run turn.
type RunOption func(*RunConfig)

// ProviderNoContentRecoveryRequest describes a provider stream that stayed open
// without producing assistant-visible content.
type ProviderNoContentRecoveryRequest struct {
	Timeout time.Duration
	Attempt int
	Err     error
}

// ProviderNoContentRecoveryHandler lets interactive callers decide whether a
// stalled provider stream should keep waiting after an explicitly configured
// no-content timeout.
type ProviderNoContentRecoveryHandler func(context.Context, ProviderNoContentRecoveryRequest) (bool, error)

// RunConfig holds the configuration for a single run turn.
type RunConfig struct {
	SystemPrompt                     string
	TurnScopeInstructions            string
	StreamCallback                   func(types.AssistantEvent)
	ProviderNoContentRecoveryHandler ProviderNoContentRecoveryHandler
	UserContentBlocks                []types.ContentBlock
}

// applyRunOptions implements the apply run options operation.
func applyRunOptions(opts ...RunOption) *RunConfig {
	cfg := &RunConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	return cfg
}

// WithSystemPrompt sets the system prompt for this turn.
func WithSystemPrompt(prompt string) RunOption {
	return func(c *RunConfig) { c.SystemPrompt = prompt }
}

// WithTurnScopeInstructions adds per-turn instructions to the system prompt for this turn only.
func WithTurnScopeInstructions(instructions string) RunOption {
	return func(c *RunConfig) { c.TurnScopeInstructions = instructions }
}

// WithStreamCallback observes assistant stream events as they arrive.
func WithStreamCallback(callback func(types.AssistantEvent)) RunOption {
	return func(c *RunConfig) { c.StreamCallback = callback }
}

// WithUserContentBlocks provides already-structured blocks for the user turn.
// The userInput string is still used for telemetry, compaction heuristics, and
// text-only fallbacks; when blocks are present they become the persisted/provider
// user message content.
func WithUserContentBlocks(blocks []types.ContentBlock) RunOption {
	return func(c *RunConfig) {
		c.UserContentBlocks = append([]types.ContentBlock(nil), blocks...)
	}
}

// WithProviderNoContentRecoveryHandler lets a caller prompt the user before
// ending a turn whose provider stream produced no assistant content.
func WithProviderNoContentRecoveryHandler(handler ProviderNoContentRecoveryHandler) RunOption {
	return func(c *RunConfig) { c.ProviderNoContentRecoveryHandler = handler }
}

// InjectTurnMessage queues a transient user message for the currently running
// turn loop. It returns false when message is empty. The next provider request
// drains the queue and sees the message as an additional user instruction in
// the active turn, without creating a new persisted conversation turn.
func (r *ConversationRuntime) InjectTurnMessage(message string) bool {
	if r == nil {
		return false
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pendingTurnInjections = append(r.pendingTurnInjections, types.NewUserText(message))
	return true
}

func (r *ConversationRuntime) drainTurnInjections() []types.ConversationMessage {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.pendingTurnInjections) == 0 {
		return nil
	}
	messages := append([]types.ConversationMessage(nil), r.pendingTurnInjections...)
	r.pendingTurnInjections = nil
	return messages
}

// RunTurn executes a single conversation turn: sends user input to the LLM,
// streams the response, executes any tool calls, and handles compaction.
func (r *ConversationRuntime) RunTurn(ctx context.Context, userInput string, opts ...RunOption) (*types.TurnSummary, error) {
	recordRuntimeTurnStarted()
	defer recordRuntimeTurnFinished()

	runOpts := applyRunOptions(opts...)
	workflowPromptMetadata := internalWorkflowPromptMetadata(userInput)
	workflowPromptWasUserInput := workflowPromptMetadata.Detected
	if workflowPromptWasUserInput {
		r.session.RecordWorkflowPrompt(workflowPromptMetadata)
		if err := r.saveSessionSnapshot(ctx); err != nil {
			return nil, err
		}
		runOpts.TurnScopeInstructions = appendInternalWorkflowPromptToTurnInstructions(
			runOpts.TurnScopeInstructions,
			userInput,
		)
	}
	runOpts.SystemPrompt = appendTurnScopeInstructions(runOpts.SystemPrompt, runOpts.TurnScopeInstructions)
	lastRoleBeforeRepair := types.MessageRole("")
	if lastMsg := r.session.LastMessage(); lastMsg != nil {
		lastRoleBeforeRepair = lastMsg.Role
	}
	sessionHistoryBackfilled := r.repairSessionMessagesForProviderReplay()
	if sessionHistoryBackfilled {
		if err := r.saveSessionSnapshot(ctx); err != nil {
			return nil, err
		}
	}

	// Record turn started telemetry
	if r.sessionTracer != nil {
		r.sessionTracer.RecordTurnStarted(userInput)
	}
	r.logInfo("turn.started",
		"session_id", r.session.SessionID,
		"input_chars", len(userInput),
		"estimated_tokens", r.EstimatedTokens(),
		"message_count", len(r.session.Messages),
	)
	r.mu.Lock()
	r.preflightAutoCompaction = nil
	r.mu.Unlock()

	// Session-health canary: probe if context was compacted
	turnHadAutoCompaction := r.session.Compaction != nil
	if r.session.Compaction != nil {
		if err := r.runSessionHealthProbe(); err != nil {
			r.logError("turn.session_health_probe_failed", err,
				"session_id", r.session.SessionID,
				"message_count", len(r.session.Messages),
			)
		}
	}

	// Skip pushing a new user message only when replaying genuinely pending
	// provider work from a prior failed turn. A fresh non-empty prompt must
	// always be appended, even if a prior compaction preserved an older user
	// message at the tail; otherwise local chat-template providers can receive
	// only a continuation summary/old tail and fail with "No user query found in
	// messages" for the user's next prompt.
	sessionHasPendingWork := false
	if strings.TrimSpace(userInput) == "" {
		if lastMsg := r.session.LastMessage(); lastMsg != nil {
			sessionHasPendingWork = lastMsg.Role == types.MessageRoleTool ||
				(lastMsg.Role == types.MessageRoleUser && lastRoleBeforeRepair == types.MessageRoleUser)
		}
	}

	if !sessionHasPendingWork && !workflowPromptWasUserInput {
		r.InferAutoByTasteFromUserText(userInput)
		userMessage := types.NewUserText(userInput)
		if len(runOpts.UserContentBlocks) > 0 {
			userMessage = types.NewUserBlocks(runOpts.UserContentBlocks)
		}
		if err := r.pushSessionMessage(ctx, userMessage); err != nil {
			return nil, fmt.Errorf("push user text: %w", err)
		}
	} else if workflowPromptWasUserInput {
		r.logInfo("turn.internal_workflow_prompt_not_persisted",
			"session_id", r.session.SessionID,
			"input_chars", len(userInput),
		)
	}

	// Pre-flight checks:
	// 1. Handle oversized single user input (e.g., pasting entire files)
	// 2. Compact if session exceeds token threshold

	// Check for oversized first user input that could exceed model limits
	oversizedSingleMessageThreshold := r.effectiveAutoCompactionThreshold()
	if oversizedSingleMessageThreshold <= 0 {
		oversizedSingleMessageThreshold = defaultAutoCompactionInputTokensThreshold
	}
	if oversizedTokens, ok := session.CheckForOversizedFirstInput(
		r.session, oversizedSingleMessageThreshold/4, // Lower threshold for single messages
	); ok {
		fmt.Printf("⚠️  Detected oversized user input (~%d tokens). Truncating to fit context window...\n", oversizedTokens)

		config := session.AggressiveCompactionConfig{
			MaxTokensToPreserve: oversizedSingleMessageThreshold / 4,
			MinCharsAtStart:     500,
			MinCharsAtEnd:       300,
		}
		session.HandleOversizedFirstInput(r.session, config)
	}

	// Proactive pre-flight: forecast the next task's context demand and compact
	// unrelated or reserve-heavy history before waiting for the fixed threshold.
	// The hard threshold below remains the provider safety net.
	if r.maybeProactiveContextCompaction(ctx, userInput) {
		turnHadAutoCompaction = true
		r.logInfo("turn.proactive_context_compacted",
			"session_id", r.session.SessionID,
			"estimated_tokens", r.EstimatedTokens(),
			"message_count", len(r.session.Messages),
		)
	} else {
		beforeTokens := r.EstimatedTokens()
		if r.maybeRelevanceCompaction(userInput) {
			turnHadAutoCompaction = true
			afterTokens := r.EstimatedTokens()
			removed := 0
			if r.session.Compaction != nil {
				removed = r.session.Compaction.RemovedMessageCount
			}
			r.recordPreflightCompactionEvent(&types.AutoCompactionEvent{
				RemovedMessageCount: removed,
				Reason:              string(ContextCompactionRelevance),
				BeforeTokens:        beforeTokens,
				AfterTokens:         afterTokens,
			})
			r.logInfo("turn.relevance_compacted",
				"session_id", r.session.SessionID,
				"estimated_tokens", r.EstimatedTokens(),
				"message_count", len(r.session.Messages),
			)
		}
	}

	// Pre-flight: compact if the estimated session token count already
	// exceeds the autocompact threshold, before the request is built.
	// This prevents oversized contexts from being sent when the session
	// grows during tool-use iterations within a single turn.
	if threshold := r.effectiveAutoCompactionThreshold(); threshold > 0 && r.provider.EstimateTokens(r.session.Messages) >= threshold {
		beforeTokens := r.provider.EstimateTokens(r.session.Messages)
		r.logDebug("turn.initial_compaction_needed",
			"session_id", r.session.SessionID,
			"estimated_tokens", beforeTokens,
			"threshold", threshold,
			"message_count", r.session.MessageCount(),
		)
		result, err := session.CompactSession(r.session, session.CompactionConfig{
			PreserveRecentMessages: 4,
			MaxEstimatedTokens:     0, // aggressive — compact as much as possible (matching Rust)
		})
		if err == nil && result.RemovedMessageCount > 0 {
			r.recordPreflightCompactionEvent(&types.AutoCompactionEvent{
				RemovedMessageCount: result.RemovedMessageCount,
				Reason:              string(ContextCompactionEmergency),
				BeforeTokens:        beforeTokens,
				AfterTokens:         r.provider.EstimateTokens(r.session.Messages),
			})
			turnHadAutoCompaction = true
			// CompactSession mutates the active session and records compaction
			// metadata; the request will be built from the reduced transcript.
		} else if err != nil {
			r.logError("turn.initial_compaction_failed", err,
				"session_id", r.session.SessionID,
				"estimated_tokens", beforeTokens,
				"threshold", threshold,
			)
		} else {
			r.logDebug("turn.initial_compaction_noop",
				"session_id", r.session.SessionID,
				"estimated_tokens", beforeTokens,
				"threshold", threshold,
				"message_count", r.session.MessageCount(),
			)
		}
	}

	r.mu.Lock()
	r.currentIteration = 0
	r.mu.Unlock()

	var summary types.TurnSummary
	turnEconomyState := NewTurnEconomyTurnState()
	initialUserInput := userInput
	turnEconomyPolicy := r.currentTurnEconomyPolicy()
	r.logInfo("turn.economy_mode_selected",
		"session_id", r.session.SessionID,
		"mode", string(turnEconomyPolicy.Mode()),
		"enabled", turnEconomyPolicy.Enabled(),
	)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordFeatureEvent("turn_economy", "mode_selected", map[string]interface{}{
			"mode":    string(turnEconomyPolicy.Mode()),
			"enabled": turnEconomyPolicy.Enabled(),
		})
	}
	baseRunSystemPrompt := runOpts.SystemPrompt
	runOpts.SystemPrompt = appendTurnEconomyPrompt(baseRunSystemPrompt, turnEconomyPolicy.InitialGuidance())
	if r.loopBreaker != nil {
		r.loopBreaker.Reset()
	}
	attachCurrentAutoCompaction := func() {
		r.mu.Lock()
		preflight := cloneAutoCompactionEvent(r.preflightAutoCompaction)
		r.mu.Unlock()
		if preflight != nil {
			summary.AutoCompaction = mergeAutoCompactionEvents(summary.AutoCompaction, preflight)
		}
	}
	streamedAutoCompactions := make(map[string]struct{})
	streamAutoCompaction := func(event *types.AutoCompactionEvent) {
		if runOpts.StreamCallback == nil || event == nil {
			return
		}
		if event.RemovedMessageCount == 0 && strings.TrimSpace(event.BackupPath) == "" {
			return
		}
		key := autoCompactionStreamKey(event)
		if _, ok := streamedAutoCompactions[key]; ok {
			return
		}
		streamedAutoCompactions[key] = struct{}{}
		runOpts.StreamCallback(types.NewAutoCompactionEvent(*event))
	}
	streamCurrentPreflightAutoCompaction := func() {
		r.mu.Lock()
		preflight := cloneAutoCompactionEvent(r.preflightAutoCompaction)
		r.mu.Unlock()
		streamAutoCompaction(preflight)
	}
	streamCurrentPreflightAutoCompaction()
	pendingToolUses := make([]types.AssistantEvent, 0)
	var transientProviderMessages []types.ConversationMessage
	forceRequiredToolChoice := false
	progressOnlyContinuations := 0
	reasoningOnlyContinuations := 0

	// Create an abort signal for this turn's hook execution
	abortSignal := NewHookAbortSignal()

	for r.currentIteration < r.maxIterations {
		select {
		case <-ctx.Done():
			turnEconomyState.TerminalOutcome = "cancel"
			return nil, ctx.Err()
		default:
		}

		r.mu.Lock()
		r.currentIteration++
		r.mu.Unlock()
		r.recordTurnLoopTrace("model_request_start", map[string]interface{}{
			"iteration":                   r.currentIteration,
			"message_count":               r.session.MessageCount(),
			"last_message_role":           lastSessionMessageRole(r.session),
			"transient_message_count":     len(transientProviderMessages),
			"force_required_tool_choice":  forceRequiredToolChoice,
			"turn_had_auto_compaction":    turnHadAutoCompaction,
			"progress_only_continuations": progressOnlyContinuations,
		})

		// Pre-flight: compact before sending the request when possible.
		// If no more messages can be removed, continue with the remaining
		// transcript instead of ending the turn before the provider request.
		if r.maybePreflightCompaction(ctx) {
			r.recordTurnLoopTrace("preflight_compaction_blocked_request", map[string]interface{}{
				"iteration":        r.currentIteration,
				"message_count":    r.session.MessageCount(),
				"estimated_tokens": r.EstimatedTokens(),
			})
			break
		}
		r.mu.Lock()
		turnHadAutoCompaction = turnHadAutoCompaction || r.preflightAutoCompaction != nil
		r.mu.Unlock()
		streamCurrentPreflightAutoCompaction()

		if injected := r.drainTurnInjections(); len(injected) > 0 {
			transientProviderMessages = append(transientProviderMessages, injected...)
			r.logInfo("turn.injected_user_messages",
				"session_id", r.session.SessionID,
				"iteration", r.currentIteration,
				"count", len(injected),
			)
		}

		// Send message and stream response
		turnEconomyState.RecordModelRequest()
		eventsChan, err := r.sendStreamMessage(ctx, runOpts.SystemPrompt, runOpts.StreamCallback, transientProviderMessages, forceRequiredToolChoice, runOpts.ProviderNoContentRecoveryHandler)
		transientProviderMessages = nil
		forceRequiredToolChoice = false
		// Sampling overrides (set by the loop breaker) apply to a single
		// provider request — clear them so the next iteration uses the
		// configured defaults unless the breaker intervenes again.
		r.clearSamplingOverrides()
		if err != nil {
			errMsg := fmt.Sprintf("send stream message: %s", err)
			r.recordTurnFailed("send_stream", r.currentIteration, errMsg)
			r.logError("turn.send_stream_failed", err,
				"session_id", r.session.SessionID,
				"iteration", r.currentIteration,
			)
			turnEconomyState.TerminalOutcome = "error"
			attachCurrentAutoCompaction()
			return &summary, fmt.Errorf("send stream message: %w", err)
		}

		// Process streamed events
		assistantMsg, usage, promptCacheEvents, err := r.buildAssistantMessage(eventsChan, runOpts.StreamCallback)
		if err != nil {
			errMsg := fmt.Sprintf("build assistant message: %s", err)
			r.recordTurnFailed("build_assistant", r.currentIteration, errMsg)
			r.logError("turn.build_assistant_failed", err,
				"session_id", r.session.SessionID,
				"iteration", r.currentIteration,
			)
			turnEconomyState.TerminalOutcome = "error"
			attachCurrentAutoCompaction()
			return &summary, fmt.Errorf("build assistant message: %w", err)
		}

		if usage != nil {
			r.cumulativeUsage.Add(*usage)
			r.usageTracker.Record(*usage)
			summary.Usage = *usage
			if r.sessionTracer != nil {
				r.sessionTracer.RecordLLMUsage(r.currentIteration, r.provider.Provider().String(), r.provider.Model(), *usage)
			}
		}
		summary.PromptCacheEvents = append(summary.PromptCacheEvents, promptCacheEvents...)

		if len(assistantMsg.Blocks) > 0 {
			assistantMsg.Role = types.MessageRoleAssistant
			pendingToolUses = collectToolUses(assistantMsg)
			for _, pending := range pendingToolUses {
				r.recordRuntimeToolTrace("assistant_pending_tool", map[string]interface{}{
					"tool_use_id":       pending.ToolUseID,
					"tool_name":         pending.ToolName,
					"input_bytes":       len(pending.ToolInput),
					"input_fingerprint": runtimeToolInputFingerprint(pending.ToolName, pending.ToolInput),
				})
			}
			summary.AssistantMessages = append(summary.AssistantMessages, assistantMsg)
			sessionAssistantMsg, sessionToolInputsCompacted := compactAssistantToolUseInputsForSession(assistantMsg)
			r.recordTurnLoopTrace("assistant_message_built", map[string]interface{}{
				"iteration":                     r.currentIteration,
				"block_count":                   len(assistantMsg.Blocks),
				"text_chars":                    len(assistantMsg.TextContent()),
				"text_preview":                  traceTextPreview(assistantMsg.TextContent(), 240),
				"pending_tool_uses":             len(pendingToolUses),
				"pending_tool_names":            assistantEventToolNames(pendingToolUses),
				"session_tool_inputs_compacted": sessionToolInputsCompacted,
				"message_count_before_push":     r.session.MessageCount(),
			})

			// Push assistant message to session after each iteration (Rust does this)
			if err := r.pushSessionMessage(ctx, sessionAssistantMsg); err != nil {
				attachCurrentAutoCompaction()
				return &summary, fmt.Errorf("push assistant message: %w", err)
			}

			// Record assistant iteration telemetry
			if r.sessionTracer != nil {
				r.sessionTracer.RecordAssistantIteration(r.currentIteration, len(assistantMsg.Blocks), len(pendingToolUses))
			}
		}

		// Execute pending tool uses
		if len(pendingToolUses) == 0 {
			progressOnly := assistantTextLooksProgressOnly(assistantMsg.TextContent())
			reasoningOnly := assistantMessageHasReasoning(assistantMsg) && strings.TrimSpace(assistantMsg.TextContent()) == ""
			shouldAutoContinue := r.shouldAutoContinueProgressOnlyAssistant(assistantMsg, turnHadAutoCompaction)
			r.recordTurnLoopTrace("no_pending_tools", map[string]interface{}{
				"iteration":                    r.currentIteration,
				"text_chars":                   len(assistantMsg.TextContent()),
				"text_preview":                 traceTextPreview(assistantMsg.TextContent(), 240),
				"progress_only":                progressOnly,
				"reasoning_only":               reasoningOnly,
				"auto_continue":                shouldAutoContinue,
				"turn_had_auto_compaction":     turnHadAutoCompaction,
				"uses_local_openai_compat":     r.provider != nil && r.provider.UsesLocalOpenAICompatibleAPI(),
				"progress_only_continuations":  progressOnlyContinuations,
				"reasoning_only_continuations": reasoningOnlyContinuations,
			})
			if shouldAutoContinue {
				if progressOnlyContinuations > maxProgressOnlyAutoContinuations {
					err := fmt.Errorf("Context was compacted, but the model stopped without continuing the task after %d retry attempts. The last response only described intended work and did not call a tool or provide a final answer.", progressOnlyContinuations-1)
					r.recordTurnFailed("progress_only_no_tool", r.currentIteration, err.Error())
					r.logError("turn.progress_only_without_tool", err,
						"session_id", r.session.SessionID,
						"iteration", r.currentIteration,
						"continuation_attempts", progressOnlyContinuations-1,
					)
					turnEconomyState.TerminalOutcome = "error"
					attachCurrentAutoCompaction()
					appendTurnStopDiagnostic(&summary, "progress-only auto-continuation limit", r.currentIteration, err)
					return &summary, err
				}
				progressOnlyContinuations++
				if progressOnlyContinuations <= maxProgressOnlyAutoContinuations {
					transientProviderMessages = []types.ConversationMessage{types.NewUserText(progressOnlyContinuationPrompt)}
					forceRequiredToolChoice = true
				} else {
					transientProviderMessages = []types.ConversationMessage{types.NewUserText(progressOnlyFinalAnswerPrompt)}
					forceRequiredToolChoice = false
				}
				r.logInfo("turn.progress_only_auto_continue",
					"session_id", r.session.SessionID,
					"iteration", r.currentIteration,
					"attempt", progressOnlyContinuations,
					"final_answer_fallback", progressOnlyContinuations > maxProgressOnlyAutoContinuations,
				)
				continue
			}
			if reasoningOnly && r.provider != nil && r.provider.UsesLocalOpenAICompatibleAPI() && reasoningOnlyContinuations == 0 {
				reasoningOnlyContinuations++
				transientProviderMessages = []types.ConversationMessage{types.NewUserText("Your previous response ended after an internal thinking/reasoning block but did not include any visible answer or tool call. Continue now with the actual answer or the next required tool call. Do not repeat the hidden reasoning.")}
				forceRequiredToolChoice = false
				r.logInfo("turn.reasoning_only_auto_continue",
					"session_id", r.session.SessionID,
					"iteration", r.currentIteration,
					"attempt", reasoningOnlyContinuations,
				)
				continue
			}
			break // No more tools to execute — turn is complete
		}
		progressOnlyContinuations = 0
		reasoningOnlyContinuations = 0
		pendingToolUses = r.dedupeAssistantToolUseEvents(pendingToolUses)

		// Circuit breaker: detect repeated assistant thoughts or repeated
		// tool actions across iterations and intervene before executing the
		// tools again. Thoughts are observed first so an agent stuck restating
		// the same reasoning is caught even when its tool calls vary. Local
		// OpenAI-compatible/vLLM models often emit the same visible thinking
		// preamble before each *different* tool call; for those providers we
		// rely on repeated tool-action detection instead of treating that
		// preamble as a stuck-loop signal.
		intervention := r.observeLoopBreakerThought(assistantMsg, len(pendingToolUses) > 0)
		if intervention == nil {
			intervention = r.observeLoopBreaker(pendingToolUses)
		}
		if intervention != nil {
			r.recordTurnLoopTrace("loop_breaker_intervention", map[string]interface{}{
				"iteration":          r.currentIteration,
				"repeat_kind":        intervention.RepeatKind,
				"repeat_tool_name":   intervention.RepeatToolName,
				"repeat_snippet":     intervention.RepeatSnippet,
				"repeat_count":       intervention.RepeatCount,
				"hard_stop":          intervention.HardStop,
				"intervention_index": r.loopBreaker.Interventions(),
			})
			if intervention.HardStop {
				var err error
				switch intervention.RepeatKind {
				case RepeatKindThought:
					err = fmt.Errorf(
						"agent loop breaker: assistant reasoning repeated %d times across iterations after %d interventions; aborting turn to avoid a stuck loop",
						intervention.RepeatCount, r.loopBreaker.Interventions(),
					)
				default:
					err = fmt.Errorf(
						"agent loop breaker: action %q repeated %d times across iterations after %d interventions; aborting turn to avoid a stuck loop",
						intervention.RepeatToolName, intervention.RepeatCount, r.loopBreaker.Interventions(),
					)
				}
				r.recordTurnFailed("loop_breaker_hard_stop", r.currentIteration, err.Error())
				r.logError("turn.loop_breaker_hard_stop", err,
					"session_id", r.session.SessionID,
					"iteration", r.currentIteration,
					"repeat_kind", intervention.RepeatKind,
					"repeat_tool_name", intervention.RepeatToolName,
					"repeat_count", intervention.RepeatCount,
				)
				turnEconomyState.TerminalOutcome = "loop_breaker"
				attachCurrentAutoCompaction()
				appendTurnStopDiagnostic(&summary, "loop breaker hard stop", r.currentIteration, err)
				return &summary, err
			}
			// Soft intervention. When the agent emitted tool_use blocks, they are
			// already in the session, so synthesize "skipped" tool_result messages
			// to keep the transcript well-formed (a tool_use without a matching
			// tool_result is rejected by provider APIs). For thought-repetition
			// interventions there may be no pending tool uses, so the loop is a
			// no-op. Then inject the steering prompt as a transient SYSTEM message
			// (a "system prompt can thiệp") and bump sampling for the next request.
			skipNote := fmt.Sprintf("Loop breaker: this %s was repeated %d times. It was skipped — do not repeat it. %s", intervention.RepeatKind, intervention.RepeatCount, intervention.InjectMessage)
			for _, tu := range pendingToolUses {
				skipped := types.NewToolResult(tu.ToolUseID, tu.ToolName, skipNote, true)
				if err := r.pushSessionMessage(ctx, skipped); err != nil {
					turnEconomyState.TerminalOutcome = "error"
					attachCurrentAutoCompaction()
					return &summary, fmt.Errorf("push loop-breaker skipped result: %w", err)
				}
			}
			r.setSamplingOverrides(intervention.NewTemp, intervention.NewTopP)
			transientProviderMessages = []types.ConversationMessage{types.NewSystem([]types.ContentBlock{types.NewTextBlock(intervention.InjectMessage)})}
			r.logInfo("turn.loop_breaker_intervention",
				"session_id", r.session.SessionID,
				"iteration", r.currentIteration,
				"repeat_kind", intervention.RepeatKind,
				"repeat_tool_name", intervention.RepeatToolName,
				"repeat_count", intervention.RepeatCount,
			)
			continue
		}

		r.recordTurnLoopTrace("tool_round_start", map[string]interface{}{
			"iteration":          r.currentIteration,
			"pending_tool_uses":  len(pendingToolUses),
			"pending_tool_names": assistantEventToolNames(pendingToolUses),
		})
		toolResults, err := r.executeToolUses(ctx, pendingToolUses, abortSignal, runOpts.StreamCallback)
		if err != nil {
			errMsg := fmt.Sprintf("execute tools: %s", err)
			r.recordTurnFailed("execute_tools", r.currentIteration, errMsg)
			turnEconomyState.TerminalOutcome = "error"
			attachCurrentAutoCompaction()
			return &summary, err
		}
		observations := make([]TurnEconomyToolObservation, 0, len(pendingToolUses))
		for i, toolUse := range pendingToolUses {
			hasUsefulOutput := false
			obs := TurnEconomyToolObservation{
				ToolName: toolUse.ToolName,
				Kind:     classifyTurnEconomyTool(toolUse.ToolName),
				Success:  true,
			}
			if i < len(toolResults) {
				hasUsefulOutput = toolResultHasUsefulOutput(toolUse.ToolName, toolResults[i])
				obs.Empty = !hasUsefulOutput
			}
			observations = append(observations, obs)
		}
		turnEconomyState.RecordToolRound(observations)
		providerToolResults := make([]types.ConversationMessage, 0, len(toolResults))
		for _, result := range toolResults {
			sessionResult, compacted := compactToolResultMessageForContext(result)
			providerToolResults = append(providerToolResults, sessionResult)
			r.recordToolResultContextTelemetry(result, sessionResult, compacted)
			if compacted {
				r.logInfo("tool.result_context_compacted",
					"session_id", r.session.SessionID,
					"iteration", r.currentIteration,
				)
			}
			if err := r.pushSessionMessage(ctx, sessionResult); err != nil {
				turnEconomyState.TerminalOutcome = "error"
				attachCurrentAutoCompaction()
				return &summary, fmt.Errorf("push tool result: %w", err)
			}
		}
		summary.ToolResults = append(summary.ToolResults, toolResults...)
		resultNames, resultBytes, resultErrors := toolResultTraceSummary(toolResults)
		traceAttrs := map[string]interface{}{
			"iteration":          r.currentIteration,
			"tool_results":       len(toolResults),
			"tool_names":         resultNames,
			"tool_output_bytes":  resultBytes,
			"tool_error_results": resultErrors,
			"message_count":      r.session.MessageCount(),
			"estimated_tokens":   r.EstimatedTokens(),
		}
		mergeToolResultContextAggregateTraceAttrs(traceAttrs, toolResultContextAggregate(toolResults, providerToolResults))
		r.recordTurnLoopTrace("tool_results_appended", traceAttrs)

		// Update userInput for next iteration (concatenate tool results context)
		var toolContext strings.Builder
		for _, tr := range toolResults {
			toolContext.WriteString(tr.TextContent())
			toolContext.WriteString("\n")
		}
		userInput = toolContext.String()
		if nudge := turnEconomyPolicy.FinalAnswerNudgeForPrompt(turnEconomyState, initialUserInput); nudge != "" {
			transientProviderMessages = []types.ConversationMessage{types.NewUserText(nudge)}
			r.recordTurnLoopTrace("final_answer_nudge_scheduled", map[string]interface{}{
				"iteration":      r.currentIteration,
				"nudge_chars":    len(nudge),
				"next_iteration": r.currentIteration + 1,
			})
		} else {
			transientProviderMessages = nil
		}
		r.recordTurnLoopTrace("continue_after_tool_results", map[string]interface{}{
			"iteration":               r.currentIteration,
			"next_iteration":          r.currentIteration + 1,
			"transient_message_count": len(transientProviderMessages),
			"message_count":           r.session.MessageCount(),
			"estimated_tokens":        r.EstimatedTokens(),
		})
		runOpts.SystemPrompt = appendTurnEconomyPrompt(baseRunSystemPrompt, turnEconomyPolicy.InitialGuidance())
	}

	if len(pendingToolUses) > 0 || len(transientProviderMessages) > 0 {
		err := fmt.Errorf("maximum assistant/tool iterations (%d) reached before a final assistant response", r.maxIterations)
		r.recordTurnFailed("max_iterations", r.currentIteration, err.Error())
		r.logError("turn.max_iterations_exhausted", err,
			"session_id", r.session.SessionID,
			"iteration", r.currentIteration,
			"pending_tool_uses", len(pendingToolUses),
			"pending_progress_continuation", len(transientProviderMessages) > 0,
		)
		turnEconomyState.TerminalOutcome = "error"
		attachCurrentAutoCompaction()
		appendTurnStopDiagnostic(&summary, "maximum iteration limit", r.currentIteration, err)
		return &summary, err
	}

	summary.Iterations = r.currentIteration

	// Post-turn: check if we need to compact based on cumulative input tokens
	r.mu.Lock()
	preflightAutoCompaction := cloneAutoCompactionEvent(r.preflightAutoCompaction)
	r.mu.Unlock()
	postTurnAutoCompaction := r.maybePostTurnCompaction()
	if postTurnAutoCompaction != nil {
		r.traceContextCompaction("post_turn", postTurnAutoCompaction)
		streamAutoCompaction(postTurnAutoCompaction)
	}
	autoCompaction := mergeAutoCompactionEvents(preflightAutoCompaction, postTurnAutoCompaction)
	summary.AutoCompaction = autoCompaction

	if err := r.saveSessionSnapshot(ctx); err != nil {
		return &summary, err
	}

	if turnEconomyState.TerminalOutcome == "" {
		turnEconomyState.TerminalOutcome = "answer"
	}
	diag := turnEconomyState.Diagnostics(turnEconomyPolicy.Mode())
	r.logInfo("turn.economy",
		"session_id", r.session.SessionID,
		"mode", diag.Mode,
		"model_requests", diag.ModelRequests,
		"tool_rounds", diag.ToolRounds,
		"tool_calls", diag.ToolCalls,
		"read_tool_calls", diag.ReadToolCalls,
		"write_tool_calls", diag.WriteToolCalls,
		"external_tool_calls", diag.ExternalToolCalls,
		"unknown_tool_calls", diag.UnknownToolCalls,
		"useful_evidence", diag.UsefulEvidenceObserved,
		"final_answer_nudge", diag.FinalAnswerNudgeSent,
		"terminal_outcome", diag.TerminalOutcome,
	)

	// Record turn completed telemetry
	if r.sessionTracer != nil {
		r.sessionTracer.RecordTurnCompleted(
			summary.Iterations,
			len(summary.AssistantMessages),
			len(summary.ToolResults),
			len(summary.PromptCacheEvents),
		)
	}
	r.logInfo("turn.completed",
		"session_id", r.session.SessionID,
		"iterations", summary.Iterations,
		"assistant_messages", len(summary.AssistantMessages),
		"tool_results", len(summary.ToolResults),
		"estimated_tokens", r.EstimatedTokens(),
		"usage_total_tokens", summary.Usage.TotalTokens,
	)

	return &summary, nil
}

// observeLoopBreaker feeds pending tool uses into the circuit breaker and
// returns the first intervention emitted, if any. Within a single assistant
// message, identical tool calls are already collapsed by the in-batch dedupe,
// so each remaining tool use is distinct and observed in turn.
func (r *ConversationRuntime) observeLoopBreaker(pendingToolUses []types.AssistantEvent) *Intervention {
	if r.loopBreaker == nil || len(pendingToolUses) == 0 {
		return nil
	}
	for _, tu := range pendingToolUses {
		if intervention := r.loopBreaker.Observe(tu.ToolName, tu.ToolInput); intervention != nil {
			return intervention
		}
	}
	return nil
}

// observeLoopBreakerThought feeds the assistant's visible text/reasoning into the
// circuit breaker and returns an intervention if the same content has recurred
// past the threshold. This catches agents that loop on restating the same
// reasoning without (necessarily) repeating an identical tool call. For local
// OpenAI-compatible/vLLM-style providers, skip this visible-text heuristic on
// iterations that produced tool calls: those models commonly render the same
// thinking preamble before each different tool call, and the repeated-action
// breaker below still catches true identical tool loops. A nil assistant message
// or empty text yields no intervention.
func (r *ConversationRuntime) observeLoopBreakerThought(assistantMsg types.ConversationMessage, hasPendingToolUses bool) *Intervention {
	if r.loopBreaker == nil {
		return nil
	}
	if hasPendingToolUses && r.provider != nil && r.provider.UsesLocalOpenAICompatibleAPI() {
		return nil
	}
	text := assistantMsg.TextContent()
	if text == "" {
		return nil
	}
	return r.loopBreaker.ObserveThought(text)
}

func appendTurnStopDiagnostic(summary *types.TurnSummary, reason string, iteration int, err error) {
	if summary == nil || err == nil {
		return
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "turn loop stopped"
	}
	text := fmt.Sprintf("Turn loop stopped before a final assistant response (%s) at iteration %d: %s", reason, iteration, err.Error())
	if len(summary.AssistantMessages) > 0 {
		last := summary.AssistantMessages[len(summary.AssistantMessages)-1]
		if strings.TrimSpace(last.TextContent()) == text {
			return
		}
	}
	summary.AssistantMessages = append(summary.AssistantMessages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock(text)}))
}
