// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ensureSystemPromptDynamicBoundary implements the ensure system prompt dynamic boundary operation.
func ensureSystemPromptDynamicBoundary(systemPrompt string) string {
	if strings.Contains(systemPrompt, SYSTEM_PROMPT_DYNAMIC_BOUNDARY) {
		return systemPrompt
	}
	systemPrompt = strings.TrimRight(systemPrompt, "\n")
	if strings.TrimSpace(systemPrompt) == "" {
		return SYSTEM_PROMPT_DYNAMIC_BOUNDARY
	}
	return systemPrompt + "\n\n" + SYSTEM_PROMPT_DYNAMIC_BOUNDARY
}

// latestUserText implements the latest user text operation.
func latestUserText(messages []types.ConversationMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == types.MessageRoleUser {
			return messages[i].TextContent()
		}
	}
	return ""
}

// recordTurnFailed records a turn failure event for telemetry.
func (r *ConversationRuntime) recordTurnFailed(stage string, iteration int, errMsg string) {
	if r.sessionTracer != nil {
		r.sessionTracer.RecordTurnFailedWithStage(iteration, stage, errMsg)
	}
	r.logError("turn.failed", fmt.Errorf("%s", errMsg),
		"session_id", r.session.SessionID,
		"iteration", iteration,
		"stage", stage,
	)
}

// recordTurnLoopTrace records the assistant/tool loop milestones that explain
// why a turn continued, stopped, or retried after tool execution.
func (r *ConversationRuntime) recordTurnLoopTrace(action string, attrs map[string]interface{}) {
	if r == nil {
		return
	}
	if attrs == nil {
		attrs = map[string]interface{}{}
	}
	sessionID := ""
	if r.session != nil {
		sessionID = r.session.SessionID
	}
	attrs["session_id"] = sessionID
	r.logInfo("turn.loop."+action,
		"session_id", sessionID,
		"action", action,
		"attrs", attrs,
	)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordFeatureEvent("turn_loop", action, attrs)
	}
}

// recordProviderStreamTrace records provider-stream lifecycle milestones that are
// otherwise hard to infer from HTTP status alone.
func (r *ConversationRuntime) recordProviderStreamTrace(action string, iteration int, attempt int, attrs map[string]interface{}) {
	if r == nil {
		return
	}
	if attrs == nil {
		attrs = map[string]interface{}{}
	}
	sessionID := ""
	if r.session != nil {
		sessionID = r.session.SessionID
	}
	attrs["iteration"] = iteration
	attrs["attempt"] = attempt
	attrs["session_id"] = sessionID
	r.logInfo("provider.stream."+action,
		"session_id", sessionID,
		"iteration", iteration,
		"attempt", attempt,
		"attrs", attrs,
	)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordFeatureEvent("provider_stream", action, attrs)
	}
}

func (r *ConversationRuntime) recordRuntimeToolTrace(phase string, attrs map[string]interface{}) {
	if r == nil || !runtimeToolTraceEnabled() {
		return
	}
	if attrs == nil {
		attrs = map[string]interface{}{}
	}
	sessionID := ""
	if r.session != nil {
		sessionID = r.session.SessionID
	}
	attrs["session_id"] = sessionID
	attrs["iteration"] = r.currentIteration
	attrs["phase"] = phase
	r.logInfo("tool.trace",
		"session_id", sessionID,
		"iteration", r.currentIteration,
		"phase", phase,
		"attrs", attrs,
	)
	if r.sessionTracer != nil {
		r.sessionTracer.RecordFeatureEvent("tool_trace", phase, attrs)
	}
}

func lastSessionMessageRole(sess *session.Session) string {
	if sess == nil {
		return ""
	}
	last := sess.LastMessage()
	if last == nil {
		return ""
	}
	return string(last.Role)
}

func assistantEventToolNames(events []types.AssistantEvent) []string {
	names := make([]string, 0, len(events))
	for _, event := range events {
		if strings.TrimSpace(event.ToolName) == "" {
			continue
		}
		names = append(names, event.ToolName)
	}
	return names
}

func toolResultTraceSummary(results []types.ConversationMessage) ([]string, int, int) {
	names := make([]string, 0, len(results))
	outputBytes := 0
	errorResults := 0
	for _, result := range results {
		for _, block := range result.ToolResults() {
			if strings.TrimSpace(block.ToolName) != "" {
				names = append(names, block.ToolName)
			}
			outputBytes += len(block.Output)
			if block.IsError {
				errorResults++
			}
		}
	}
	return names, outputBytes, errorResults
}

type toolResultContextAggregateSummary struct {
	RawOutputBytes       int
	ProviderOutputBytes  int
	RawOutputTokens      int
	ProviderOutputTokens int
	SavedOutputTokens    int
	CompactedResults     int
	RawTokensByTool      map[string]int
	SavedTokensByTool    map[string]int
	PressureTool         string
	PressureToolSaved    int
}

func toolResultContextAggregate(rawResults []types.ConversationMessage, providerResults []types.ConversationMessage) toolResultContextAggregateSummary {
	summary := toolResultContextAggregateSummary{
		RawTokensByTool:   map[string]int{},
		SavedTokensByTool: map[string]int{},
	}
	for i, rawResult := range rawResults {
		providerResult := rawResult
		if i < len(providerResults) {
			providerResult = providerResults[i]
		}
		providerBlocks := providerResult.ToolResults()
		for j, rawBlock := range rawResult.ToolResults() {
			toolName := strings.TrimSpace(rawBlock.ToolName)
			if toolName == "" {
				toolName = "unknown"
			}
			providerOutput := rawBlock.Output
			if j < len(providerBlocks) {
				providerOutput = providerBlocks[j].Output
			}
			rawTokens := estimateRuntimeSerializedTokens(rawBlock.Output)
			providerTokens := estimateRuntimeSerializedTokens(providerOutput)
			savedTokens := max(0, rawTokens-providerTokens)
			summary.RawOutputBytes += len(rawBlock.Output)
			summary.ProviderOutputBytes += len(providerOutput)
			summary.RawOutputTokens += rawTokens
			summary.ProviderOutputTokens += providerTokens
			summary.SavedOutputTokens += savedTokens
			summary.RawTokensByTool[toolName] += rawTokens
			summary.SavedTokensByTool[toolName] += savedTokens
			if savedTokens > 0 || rawBlock.Output != providerOutput {
				summary.CompactedResults++
			}
			if savedTokens > summary.PressureToolSaved {
				summary.PressureTool = toolName
				summary.PressureToolSaved = savedTokens
			}
		}
	}
	return summary
}

func mergeToolResultContextAggregateTraceAttrs(attrs map[string]interface{}, summary toolResultContextAggregateSummary) {
	if attrs == nil {
		return
	}
	attrs["tool_context_raw_output_bytes"] = summary.RawOutputBytes
	attrs["tool_context_provider_output_bytes"] = summary.ProviderOutputBytes
	attrs["tool_context_raw_output_tokens"] = summary.RawOutputTokens
	attrs["tool_context_provider_output_tokens"] = summary.ProviderOutputTokens
	attrs["tool_context_saved_output_tokens"] = summary.SavedOutputTokens
	attrs["tool_context_compacted_results"] = summary.CompactedResults
	if summary.RawOutputTokens > 0 {
		attrs["tool_context_compaction_ratio"] = float64(summary.ProviderOutputTokens) / float64(summary.RawOutputTokens)
	}
	if len(summary.RawTokensByTool) > 0 {
		attrs["tool_context_raw_output_tokens_by_tool"] = summary.RawTokensByTool
	}
	if len(summary.SavedTokensByTool) > 0 {
		attrs["tool_context_saved_output_tokens_by_tool"] = summary.SavedTokensByTool
	}
	if summary.PressureTool != "" {
		attrs["tool_context_pressure_tool"] = summary.PressureTool
		attrs["tool_context_pressure_tool_saved_tokens"] = summary.PressureToolSaved
	}
}

func (r *ConversationRuntime) recordToolResultContextTelemetry(rawResult types.ConversationMessage, providerResult types.ConversationMessage, compacted bool) {
	if r == nil || r.sessionTracer == nil {
		return
	}
	rawBlocks := rawResult.ToolResults()
	providerBlocks := providerResult.ToolResults()
	for i, rawBlock := range rawBlocks {
		providerOutput := rawBlock.Output
		if i < len(providerBlocks) {
			providerOutput = providerBlocks[i].Output
		}
		r.sessionTracer.RecordToolResultContext(r.currentIteration, rawBlock.ToolName, rawBlock.Output, providerOutput, compacted || rawBlock.Output != providerOutput)
	}
}

func traceTextPreview(text string, maxRunes int) string {
	trimmed := strings.TrimSpace(strings.Join(strings.Fields(text), " "))
	if trimmed == "" || maxRunes <= 0 {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes]) + "..."
}

func runtimeToolTraceEnabled() bool {
	value := strings.TrimSpace(os.Getenv("TASTECODE_TOOL_TRACE"))
	if value == "" {
		value = strings.TrimSpace(os.Getenv("TASTECODE_VLLM_TOOL_TRACE"))
	}
	switch strings.ToLower(value) {
	case "1", "true", "yes", "on", "debug":
		return true
	default:
		return false
	}
}

func runtimeToolInputFingerprint(name, input string) string {
	normalized := strings.TrimSpace(input)
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(name)) + "\x00" + normalized))
	return fmt.Sprintf("%x", sum[:6])
}

func contextCancelCause(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	cause := context.Cause(ctx)
	if cause == nil {
		if err := ctx.Err(); err != nil {
			return err.Error()
		}
		return ""
	}
	return cause.Error()
}

// recordToolErrorDiagnostics records failed tool execution details on a best-effort basis.
func (r *ConversationRuntime) recordToolErrorDiagnostics(event ToolErrorDiagnosticEvent) {
	if r == nil || r.toolErrorDiagnostics == nil {
		return
	}
	if r.session != nil {
		if event.SessionID == "" {
			event.SessionID = r.session.SessionID
		}
		if event.WorkspaceRoot == "" {
			event.WorkspaceRoot = r.session.WorkspaceRoot()
		}
	}
	if err := r.toolErrorDiagnostics.RecordToolFailure(event); err != nil {
		r.logError("tool.diagnostics_record_failed", err,
			"session_id", event.SessionID,
			"tool_name", event.ToolName,
		)
	}
}

// ConversationRuntime.logInfo implements the log info operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) logInfo(msg string, args ...any) {
	if r == nil || r.logger == nil {
		return
	}
	r.logger.Info(msg, args...)
}

// ConversationRuntime.logDebug implements the log debug operation for the ConversationRuntime
// receiver.
func (r *ConversationRuntime) logDebug(msg string, args ...any) {
	if r == nil || r.logger == nil {
		return
	}
	r.logger.Debug(msg, args...)
}

// ConversationRuntime.logError implements the log error operation for the ConversationRuntime
// receiver.
func (r *ConversationRuntime) logError(msg string, err error, args ...any) {
	if r == nil || r.logger == nil {
		return
	}
	r.logger.Error(msg, err, args...)
}

// autoCompactionThresholdFromEnv reads the auto-compaction threshold from the environment.
func autoCompactionThresholdFromEnv() uint32 {
	val := os.Getenv(autoCompactionThresholdEnvVar)
	if val == "" {
		return defaultAutoCompactionInputTokensThreshold
	}
	n, err := strconv.ParseUint(val, 10, 32)
	if err != nil || n == 0 {
		return defaultAutoCompactionInputTokensThreshold
	}
	return uint32(n)
}

// providerNoContentTimeoutFromEnv reads the provider no-content timeout from the
// environment. The value is seconds. By default the runtime waits for a
// successfully opened provider stream to produce content or close; setting this
// env var to a positive value restores a bounded no-content watchdog.
func providerNoContentTimeoutFromEnv() time.Duration {
	val := strings.TrimSpace(os.Getenv(providerNoContentTimeoutEnvVar))
	if val == "" {
		return defaultProviderNoContentTimeout
	}
	n, err := strconv.ParseInt(val, 10, 64)
	if err != nil || n <= 0 {
		return defaultProviderNoContentTimeout
	}
	return time.Duration(n) * time.Second
}

// reconstructUsageTracker builds a UsageTracker from an existing session's messages.
// This is used when restoring a session from disk to preserve usage history.
func reconstructUsageTracker(sess *session.Session) *UsageTracker {
	tracker := &UsageTracker{}
	if sess == nil {
		return tracker
	}
	for _, msg := range sess.Messages {
		if msg.Usage != nil {
			tracker.Record(*msg.Usage)
		}
	}
	return tracker
}

func toolResultHasOutput(msg types.ConversationMessage) bool {
	for _, block := range msg.Blocks {
		if block.Type == "tool_result" && strings.TrimSpace(block.Output) != "" {
			return true
		}
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			return true
		}
	}
	return false
}

func toolResultHasUsefulOutput(toolName string, msg types.ConversationMessage) bool {
	if !toolResultHasOutput(msg) {
		return false
	}
	switch canonicalExecutorToolName(toolName) {
	case "grep_search", "rg", "glob_search":
		for _, block := range msg.Blocks {
			if block.Type != "tool_result" {
				continue
			}
			if searchToolResultIsZeroMatch(block.Output) {
				return false
			}
		}
	}
	return true
}

func searchToolResultIsZeroMatch(output string) bool {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &payload); err != nil {
		return false
	}
	if content, ok := payload["content"].(string); ok && strings.TrimSpace(content) != "" {
		return false
	}
	if filenames, ok := payload["filenames"].([]interface{}); ok && len(filenames) > 0 {
		return false
	}
	numFiles, hasNumFiles := numericJSONValue(payload["numFiles"])
	numMatches, hasNumMatches := numericJSONValue(payload["numMatches"])
	numLines, hasNumLines := numericJSONValue(payload["numLines"])
	if hasNumFiles && numFiles > 0 {
		return false
	}
	if hasNumMatches && numMatches > 0 {
		return false
	}
	if hasNumLines && numLines > 0 {
		return false
	}
	return hasNumFiles || hasNumMatches || hasNumLines
}

func numericJSONValue(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint64:
		return float64(v), true
	default:
		return 0, false
	}
}

func appendTurnEconomyPrompt(base, guidance string) string {
	guidance = strings.TrimSpace(guidance)
	if guidance == "" {
		return base
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return guidance
	}
	return base + "\n\n" + guidance
}
