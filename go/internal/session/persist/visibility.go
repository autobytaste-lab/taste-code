// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package persist

import (
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const compactContinuationNoticePrefix = "This session is being continued from a previous conversation"

// IsCompactionContinuationMessage reports whether msg is internal compacted
// session context that is intended only for the model/provider and must not be
// presented as user-visible chat history title/preview content.
func IsCompactionContinuationMessage(msg types.ConversationMessage) bool {
	return IsCompactionContinuationText(msg.TextContent())
}

// IsCompactionContinuationText reports whether text is internal compacted
// session context persisted for provider continuity rather than user-visible
// chat history.
func IsCompactionContinuationText(text string) bool {
	text = strings.TrimSpace(text)
	return strings.HasPrefix(text, compactContinuationNoticePrefix)
}

// IsUserVisibleSummaryMessage reports whether msg should contribute to
// user-facing session summaries such as chat-history titles, previews, and role
// counts. Compaction continuation context is persisted as a user-role message so
// providers can resume accurately, but it is not an actual user turn.
func IsUserVisibleSummaryMessage(msg types.ConversationMessage) bool {
	if IsCompactionContinuationMessage(msg) {
		return false
	}
	// For user messages, consider any block type as valid content — text,
	// steer_prompt, tool_use, etc. A turn that contains only non-text blocks
	// (e.g. a steer-prompt or attachment-only message) is still a genuine user
	// turn and must appear in history.
	if msg.Role == types.MessageRoleUser {
		return len(msg.Blocks) > 0
	}
	return strings.TrimSpace(msg.TextContent()) != ""
}
