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
	text := strings.TrimSpace(msg.TextContent())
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
	return strings.TrimSpace(msg.TextContent()) != ""
}
