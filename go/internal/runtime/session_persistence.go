// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"fmt"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ConversationRuntime.repairSessionMessagesForProviderReplay implements the repair session
// messages for provider replay operation for the ConversationRuntime receiver.
func (r *ConversationRuntime) repairSessionMessagesForProviderReplay() bool {
	if r == nil || r.session == nil || len(r.session.Messages) == 0 {
		return false
	}
	beforeMessages := len(r.session.Messages)
	beforeBlocks := countMessageBlocks(r.session.Messages)
	repaired := session.RepairMalformedMessages(r.session.Messages)
	afterMessages := len(repaired)
	afterBlocks := countMessageBlocks(repaired)
	repairedChanged := beforeMessages != afterMessages || beforeBlocks != afterBlocks
	if beforeMessages != afterMessages || beforeBlocks != afterBlocks {
		r.logInfo("turn.repaired_provider_replay_messages",
			"session_id", r.session.SessionID,
			"before_messages", beforeMessages,
			"after_messages", afterMessages,
			"before_blocks", beforeBlocks,
			"after_blocks", afterBlocks,
		)
	}
	backfilled, backfillChanged := compactPersistedSessionHistoryMessages(repaired)
	if backfillChanged {
		r.logInfo("turn.backfilled_session_history_compaction",
			"session_id", r.session.SessionID,
			"message_count", len(backfilled),
		)
	}
	r.session.Messages = backfilled
	return repairedChanged || backfillChanged
}

func (r *ConversationRuntime) saveSessionSnapshot(ctx context.Context) error {
	if r == nil || r.session == nil {
		return fmt.Errorf("session is nil")
	}
	if r.sessionRepo != nil {
		handle := r.repositorySessionHandle()
		saveURI := handle.URI
		if saveURI == "" {
			saveURI = r.session.PersistencePath()
		}
		start := time.Now()
		if err := r.sessionRepo.SaveSnapshot(ctx, handle, r.session); err != nil {
			if r.sessionTracer != nil {
				r.sessionTracer.RecordSessionSave(saveURI, durationSinceMillis(start), err.Error())
			}
			return fmt.Errorf("save session: %w", err)
		}
		if r.sessionTracer != nil {
			r.sessionTracer.RecordSessionSave(saveURI, durationSinceMillis(start), "")
		}
		return nil
	}
	if r.session.PersistencePath() == "" {
		return nil
	}
	path := r.session.PersistencePath()
	start := time.Now()
	if err := r.session.SaveToPath(path); err != nil {
		if r.sessionTracer != nil {
			r.sessionTracer.RecordSessionSave(path, durationSinceMillis(start), err.Error())
		}
		return fmt.Errorf("save session: %w", err)
	}
	if r.sessionTracer != nil {
		r.sessionTracer.RecordSessionSave(path, durationSinceMillis(start), "")
	}
	return nil
}

func compactPersistedSessionHistoryMessages(messages []types.ConversationMessage) ([]types.ConversationMessage, bool) {
	if len(messages) == 0 {
		return messages, false
	}
	var compacted []types.ConversationMessage
	changed := false
	for i, msg := range messages {
		next := msg
		var ok bool
		switch msg.Role {
		case types.MessageRoleAssistant:
			next, ok = compactAssistantToolUseInputsForSession(msg)
		case types.MessageRoleTool:
			next, ok = compactToolResultMessageForContext(msg)
		}
		if !ok {
			continue
		}
		if compacted == nil {
			compacted = append([]types.ConversationMessage(nil), messages...)
		}
		compacted[i] = next
		changed = true
	}
	if !changed {
		return messages, false
	}
	return compacted, true
}

// countMessageBlocks implements the count message blocks operation.
func countMessageBlocks(messages []types.ConversationMessage) int {
	total := 0
	for _, msg := range messages {
		total += len(msg.Blocks)
	}
	return total
}
