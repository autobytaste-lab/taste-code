// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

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
			forecast := ForecastContextBudget(signal, r.provider.EstimateTokens(r.session.Messages), modelContextWindowForClient(r.provider, r.autoCompactionThreshold), r.maxTokens)
			if forecast.Pressure < 1.0 {
				return false
			}
		}
	}

	oldSimilarity := jaccardSimilarity(currentTerms, oldTerms)
	recentSimilarity := jaccardSimilarity(currentTerms, recentTerms)
	taskShift := relevanceTaskShiftSignal(userInput)
	currentTokens := r.provider.EstimateTokens(r.session.Messages)
	forecast := ForecastContextBudget(signal, currentTokens, modelContextWindowForClient(r.provider, r.autoCompactionThreshold), r.maxTokens)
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

	beforeTokens := r.provider.EstimateTokens(r.session.Messages)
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
	afterTokens := r.provider.EstimateTokens(r.session.Messages)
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
