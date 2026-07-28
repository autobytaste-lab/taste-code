// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

type replAssistantTurnOptions struct {
	SystemPrompt          func() string
	TurnScopeInstructions string
	UserContentBlocks     []types.ContentBlock
	Model                 func() string
	ActivateEmit          func(tui.BubbleREPLEmit) func()
	AgentDefaultRoute     func() runtimepkg.AgentDefaultRoute
}

// runAssistantTurnFor implements the run assistant turn for operation.
func runAssistantTurnFor(ctx context.Context, input string, emit tui.BubbleREPLEmit, turnRT *runtimepkg.ConversationRuntime, turnMonitor *logger.Logger, turnSession *session.Session, options replAssistantTurnOptions) (tui.BubbleREPLSubmitResult, error) {
	sysPrompt := ""
	if options.SystemPrompt != nil {
		sysPrompt = options.SystemPrompt()
	}
	model := ""
	if options.Model != nil {
		model = options.Model()
	}
	if options.AgentDefaultRoute != nil {
		ctx = runtimepkg.ContextWithAgentDefaultRoute(ctx, options.AgentDefaultRoute())
	}
	if options.ActivateEmit != nil {
		cleanup := options.ActivateEmit(emit)
		if cleanup != nil {
			defer cleanup()
		}
	}
	streamedToolResults := false
	streamedAssistantTexts := make([]string, 0, 2)
	var streamedAssistantText strings.Builder
	flushStreamedAssistantText := func() {
		text := strings.TrimRight(streamedAssistantText.String(), "\n")
		streamedAssistantText.Reset()
		if strings.TrimSpace(text) != "" {
			streamedAssistantTexts = append(streamedAssistantTexts, text)
		}
	}
	liveGeneratedChars := 0
	liveContext := newLiveContextWindowEstimator(uint32FromNonNegativeInt(turnRT.ProviderContextEstimatedTokensForInput(input)))
	addLiveGeneratedChars := func(chars int) {
		if chars <= 0 {
			return
		}
		liveGeneratedChars += chars
		liveContext.AddGeneratedChars(chars)
	}
	var llmRequestStarted time.Time
	var promptProcessingSeen bool
	var promptProcessingStartedAt time.Time
	var promptProcessingDoneAt time.Time
	var firstTokenAt time.Time
	var decodeDoneAt time.Time
	llmTaskOutputTokens := uint32(0)
	const liveStatusEmitInterval = 200 * time.Millisecond
	var lastContextWindowEmit time.Time
	var lastLLMMetricsEmit time.Time
	shouldEmitLiveStatus := func(last time.Time, now time.Time, force bool) bool {
		return force || last.IsZero() || now.Sub(last) >= liveStatusEmitInterval
	}
	emitContextWindow := func(used uint32, force bool) {
		now := time.Now()
		if !shouldEmitLiveStatus(lastContextWindowEmit, now, force) {
			return
		}
		lastContextWindowEmit = now
		emit(tui.BubbleREPLStreamEvent{ContextWindow: &tui.BubbleREPLContextWindow{
			Used: used,
			Max:  contextWindowMaxForRuntime(turnRT, model),
		}})
	}
	nonNegativeDuration := func(d time.Duration) time.Duration {
		if d < 0 {
			return 0
		}
		return d
	}
	emitLLMMetrics := func(force bool) {
		if llmRequestStarted.IsZero() {
			return
		}
		now := time.Now()
		if !shouldEmitLiveStatus(lastLLMMetricsEmit, now, force) {
			return
		}
		lastLLMMetricsEmit = now

		var promptProcessingTime time.Duration
		if promptProcessingSeen {
			promptProcessingStart := promptProcessingStartedAt
			if promptProcessingStart.IsZero() {
				promptProcessingStart = llmRequestStarted
			}
			switch {
			case !promptProcessingDoneAt.IsZero():
				promptProcessingTime = nonNegativeDuration(promptProcessingDoneAt.Sub(promptProcessingStart))
			case !firstTokenAt.IsZero():
				promptProcessingTime = nonNegativeDuration(firstTokenAt.Sub(promptProcessingStart))
			default:
				promptProcessingTime = nonNegativeDuration(time.Since(promptProcessingStart))
			}
		}

		var timeToFirstToken time.Duration
		if !firstTokenAt.IsZero() {
			timeToFirstToken = nonNegativeDuration(firstTokenAt.Sub(llmRequestStarted))
		}

		var decodeTime time.Duration
		if !firstTokenAt.IsZero() && !decodeDoneAt.IsZero() {
			decodeTime = nonNegativeDuration(decodeDoneAt.Sub(firstTokenAt))
		}

		tokensPerSecond := 0.0
		if llmTaskOutputTokens > 0 && decodeTime > 0 {
			tokensPerSecond = float64(llmTaskOutputTokens) / decodeTime.Seconds()
		}

		emit(tui.BubbleREPLStreamEvent{TokenSpeed: &tui.BubbleREPLTokenSpeed{
			OutputTokens:         llmTaskOutputTokens,
			TokensPerSecond:      tokensPerSecond,
			PromptProcessingTime: promptProcessingTime,
			TimeToFirstToken:     timeToFirstToken,
			DecodeTime:           decodeTime,
		}})
	}
	resetLLMMetrics := func(now time.Time) {
		llmRequestStarted = now
		promptProcessingSeen = false
		promptProcessingStartedAt = time.Time{}
		promptProcessingDoneAt = time.Time{}
		firstTokenAt = time.Time{}
		decodeDoneAt = time.Time{}
		lastLLMMetricsEmit = now
		llmTaskOutputTokens = 0
		emit(tui.BubbleREPLStreamEvent{TokenSpeed: &tui.BubbleREPLTokenSpeed{}})
	}
	ensureLLMMetricsStarted := func(now time.Time) {
		if llmRequestStarted.IsZero() {
			resetLLMMetrics(now)
		}
	}
	markPromptProcessing := func(now time.Time) {
		ensureLLMMetricsStarted(now)
		promptProcessingSeen = true
		if promptProcessingStartedAt.IsZero() {
			promptProcessingStartedAt = now
		}
		emitLLMMetrics(false)
	}
	markPromptProcessingDone := func(now time.Time) {
		ensureLLMMetricsStarted(now)
		promptProcessingSeen = true
		if promptProcessingStartedAt.IsZero() {
			promptProcessingStartedAt = llmRequestStarted
		}
		promptProcessingDoneAt = now
		emitLLMMetrics(true)
	}
	markDecodeProgress := func(chars int) {
		now := time.Now()
		ensureLLMMetricsStarted(now)
		if firstTokenAt.IsZero() {
			firstTokenAt = now
			if promptProcessingSeen && promptProcessingDoneAt.IsZero() {
				promptProcessingDoneAt = now
			}
		}
		decodeDoneAt = now
		if chars <= 0 {
			emitLLMMetrics(false)
			return
		}
		llmTaskOutputTokens = saturatingAddUint32(llmTaskOutputTokens, uint32FromNonNegativeInt(estimateTextTokens(chars)))
		emitLLMMetrics(false)
	}
	finalizeDecode := func(now time.Time) {
		if firstTokenAt.IsZero() {
			emitLLMMetrics(true)
			return
		}
		decodeDoneAt = now
		emitLLMMetrics(true)
	}
	liveContextUsed := func() uint32 {
		return liveContext.Current()
	}
	streamedAutoCompaction := false
	emitAutoCompactionEvent := func(event *types.AutoCompactionEvent) {
		if event == nil {
			return
		}
		if event.RemovedMessageCount == 0 && event.BackupPath == "" {
			return
		}
		streamedAutoCompaction = true
		if liveContext.ResetAfterCompaction(event.AfterTokens) {
			liveGeneratedChars = 0
			emitContextWindow(liveContext.Current(), true)
		}
		emit(tui.BubbleREPLStreamEvent{Compaction: &tui.BubbleREPLCompactionEvent{
			Reason:              event.Reason,
			TaskKind:            event.TaskKind,
			BackupID:            backupIDFromPath(event.BackupPath),
			RemovedMessageCount: event.RemovedMessageCount,
			BeforeTokens:        event.BeforeTokens,
			AfterTokens:         event.AfterTokens,
		}})
	}
	emitAutoCompaction := func(summary *types.TurnSummary) {
		if streamedAutoCompaction || summary == nil {
			return
		}
		emitAutoCompactionEvent(summary.AutoCompaction)
	}
	emitContextWindow(liveContext.Current(), true)
	promptProviderNoContentRecovery := func(ctx context.Context, req runtimepkg.ProviderNoContentRecoveryRequest) (bool, error) {
		reply := make(chan string, 1)
		emit(tui.BubbleREPLStreamEvent{Status: "provider stream stalled"})
		emit(tui.BubbleREPLStreamEvent{Ask: &tui.BubbleREPLAskPrompt{
			Question: "The provider stream has not produced assistant content for " + req.Timeout.String() + " on attempt " + strconv.Itoa(req.Attempt) + ". Keep waiting or stop this conversation?",
			Options:  []string{"Keep waiting", "Stop conversation"},
			Reply:    reply,
		}})
		var answer string
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case answer = <-reply:
		}
		resolved := strings.ToLower(strings.TrimSpace(resolveAskUserQuestionAnswer(answer, []string{"Keep waiting", "Stop conversation"})))
		return strings.HasPrefix(resolved, "continue") ||
			strings.HasPrefix(resolved, "keep") ||
			strings.HasPrefix(resolved, "retry") ||
			resolved == "yes" ||
			resolved == "y", nil
	}
	runOptions := []runtimepkg.RunOption{
		runtimepkg.WithSystemPrompt(sysPrompt),
		runtimepkg.WithTurnScopeInstructions(options.TurnScopeInstructions),
		runtimepkg.WithProviderNoContentRecoveryHandler(promptProviderNoContentRecovery),
	}
	if len(options.UserContentBlocks) > 0 {
		runOptions = append(runOptions, runtimepkg.WithUserContentBlocks(options.UserContentBlocks))
	}
	runOptions = append(runOptions, runtimepkg.WithStreamCallback(func(event types.AssistantEvent) {
		now := time.Now()
		if event.Type == types.EventMessageStart {
			flushStreamedAssistantText()
			resetLLMMetrics(now)
			emit(tui.BubbleREPLStreamEvent{Status: "waiting for model"})
		}
		if event.Type == types.EventPromptProcessing {
			emit(tui.BubbleREPLStreamEvent{Status: "provider processing prompt"})
			markPromptProcessing(now)
		}
		if event.Type == types.EventPromptProcessingDone {
			emit(tui.BubbleREPLStreamEvent{Status: "reading provider response"})
			markPromptProcessingDone(now)
		}
		if event.IsText() && event.TextDelta != "" {
			streamedAssistantText.WriteString(event.TextDelta)
			addLiveGeneratedChars(len(event.TextDelta))
			markDecodeProgress(len(event.TextDelta))
			emit(tui.BubbleREPLStreamEvent{Text: event.TextDelta})
			emitContextWindow(liveContextUsed(), false)
		}
		if event.Type == types.EventReasoningDelta && event.TextDelta != "" {
			addLiveGeneratedChars(len(event.TextDelta))
			markDecodeProgress(len(event.TextDelta))
			emit(tui.BubbleREPLStreamEvent{Reasoning: event.TextDelta})
			emitContextWindow(liveContextUsed(), false)
		}
		if event.Type == types.EventToolUse {
			addLiveGeneratedChars(len(event.ToolInput))
			markDecodeProgress(len(event.ToolName) + len(event.ToolInput))
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID: event.ToolUseID,
				Name:      event.ToolName,
				Input:     event.ToolInput,
				Running:   true,
			}})
			emitContextWindow(liveContextUsed(), true)
		}
		if event.Type == types.EventToolResult {
			streamedToolResults = true
			addLiveGeneratedChars(len(event.ToolOutput))
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID:  event.ToolUseID,
				Name:       event.ToolName,
				Output:     event.ToolOutput,
				ImagePaths: append([]string(nil), event.ImagePaths...),
				IsError:    event.IsError,
			}})
			if workforce, ok := tui.WorkforceEventFromToolResult(event.ToolName, event.ToolOutput); ok {
				emit(tui.BubbleREPLStreamEvent{Workforce: workforce})
			}
			emitContextWindow(liveContextUsed(), true)
		}
		if event.Type == types.EventUsage && event.Usage != nil {
			if event.Usage.OutputTokens > 0 {
				llmTaskOutputTokens = event.Usage.OutputTokens
				emitLLMMetrics(true)
			}
			usageUsed := event.Usage.TotalTokens
			if usageUsed == 0 {
				usageUsed = event.Usage.InputTokens + event.Usage.OutputTokens + event.Usage.CacheCreation + event.Usage.CacheReadInput
			}
			emitContextWindow(maxUint32(liveContextUsed(), usageUsed), true)
		}
		if event.Type == types.EventMessageStop {
			flushStreamedAssistantText()
			finalizeDecode(now)
		}
		if event.Type == types.EventMessageDelta && event.StopReason != "" {
			emit(tui.BubbleREPLStreamEvent{FinishReason: event.StopReason})
		}
		if event.Type == types.EventAutoCompaction && event.AutoCompaction != nil {
			emitAutoCompactionEvent(event.AutoCompaction)
		}
	}))
	summary, err := turnRT.RunTurn(ctx, input, runOptions...)
	if err != nil {
		emitAutoCompaction(summary)
		turnMonitor.Error("repl.turn_failed", err, "session_id", turnSession.SessionID)
		return tui.BubbleREPLSubmitResult{ContextWindow: tuiContextWindow(turnRT, model)}, err
	}
	emitAutoCompaction(summary)
	result := tui.BubbleREPLSubmitResult{
		ContextWindow: tuiContextWindow(turnRT, model),
	}
	if !streamedToolResults {
		result.Tools = tuiToolBlocks(summary.ToolResults)
		emitWorkforceEventsFromToolBlocks(result.Tools, emit)
	}
	flushStreamedAssistantText()
	result.Output = unstreamedAssistantOutput(assistantSummaryTexts(summary), streamedAssistantTexts)
	return result, nil
}

type liveContextWindowEstimator struct {
	baseUsed       uint32
	generatedChars int
}

func newLiveContextWindowEstimator(baseUsed uint32) *liveContextWindowEstimator {
	return &liveContextWindowEstimator{baseUsed: baseUsed}
}

func (e *liveContextWindowEstimator) AddGeneratedChars(chars int) {
	if e == nil || chars <= 0 {
		return
	}
	e.generatedChars += chars
}

func (e *liveContextWindowEstimator) Current() uint32 {
	if e == nil {
		return 0
	}
	generated := uint32FromNonNegativeInt(estimateTextTokens(e.generatedChars))
	return saturatingAddUint32(e.baseUsed, generated)
}

func (e *liveContextWindowEstimator) ResetAfterCompaction(afterTokens int) bool {
	if e == nil || afterTokens <= 0 {
		return false
	}
	e.baseUsed = uint32FromNonNegativeInt(afterTokens)
	e.generatedChars = 0
	return true
}
