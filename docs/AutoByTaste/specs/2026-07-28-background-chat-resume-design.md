# Background Chat Resume Design

Date: 2026-07-28

## Summary

TasteCode should let background chats continue running without forcing their full transcripts into the active main conversation. While a chat is inactive, incoming stream activity updates a compact sidebar summary. When the user explicitly selects that running chat again, the app immediately shows any partial transcript it already has, hydrates missed activity from persisted history, applies buffered live events, and then resumes normal live streaming in the main conversation.

If hydration fails, the app keeps the partial transcript visible and shows a retryable error banner. The feature should preserve the recent performance work that reduces large inactive chat state while still making resumed chats feel continuous and recoverable.

## Goals

- Keep inactive running chats visible through compact sidebar progress.
- Avoid rebuilding the main conversation for inactive stream events.
- Resume a selected running background chat with full transcript continuity.
- Preserve partial transcript content if hydration fails.
- Make hydration retryable and idempotent.
- Keep backend changes limited to resume metadata only if existing history/stream models are insufficient.

## Non-goals

- Automatically switching the main conversation to a background chat.
- Keeping full inactive transcripts live in the Flutter widget tree.
- Adding a separate background-chat subsystem unrelated to existing conversation state and history APIs.
- Reworking unrelated chat UI layout or provider configuration.

## Chosen approach

Use summary-only background handling with explicit resume hydration on selection.

For inactive chats, the app stores lightweight status and preview state instead of full live transcript state. On selection, it displays the best partial transcript immediately, fetches persisted history, merges it with local state, applies any buffered events that arrived during hydration, and reattaches the live stream to the main conversation.

This approach balances user experience and performance. It gives the sidebar useful running/progress context without reintroducing large inactive transcript rebuilds, and it makes the cost of full reconstruction explicit: the app pays it only when the user selects the chat.

## Architecture

The feature keeps a hard boundary between inactive chat progress and the active main conversation transcript.

Inactive running chats update only lightweight state:

- conversation summary title, preview, running, waiting, error, completed, and unread indicators;
- compact tool/progress counts;
- minimal ordering metadata needed to avoid losing or duplicating later updates;
- retained partial transcript state only when it already exists or is needed for safe recovery.

The selected conversation keeps the existing active streaming behavior. Message text, tool calls, reasoning, status changes, and completion events render in real time for that active conversation.

When the user selects a running background chat, that chat enters a resume path:

1. Selection state changes immediately.
2. The app displays any already-retained partial transcript.
3. The app marks the conversation as loading recent activity.
4. The app hydrates latest persisted conversation history.
5. Hydrated turns/messages merge into the in-memory transcript.
6. Buffered events received during hydration apply after the hydrated baseline.
7. The conversation returns to normal active streaming.

Selection remains user-driven. Background chat activity must not automatically take over the main conversation.

## Components

### Flutter conversation state

Conversation state tracks the active conversation, per-conversation compact summaries, and per-conversation resume status. Resume status includes idle, loading, failed, and recovered states. Failed state carries an error message suitable for a retry banner.

The state layer should avoid applying full inactive stream events directly to the visible main transcript. It should instead route inactive events through compact summary update logic.

### Turn and event processing

Turn/event processing keeps active-chat behavior unchanged for the selected conversation. For inactive chats, it converts stream activity into compact summary updates and preserves enough identity/order metadata to support later merging.

The merge logic should be idempotent. Rehydrating the same history or retrying after a failed fetch must not duplicate messages, tool events, or completed turns.

### History hydration layer

Hydration should reuse the existing runtime chat history APIs and models. On selection, it requests the latest persisted state for that conversation and merges the response into the local transcript.

If existing models lack stable IDs or ordering fields needed for safe merge behavior, backend changes should be limited to adding that metadata to persisted history or stream events.

### Conversation UI

The sidebar continues showing compact background-chat state: running, progress, unread, completed, and error indicators.

The main conversation shows partial content immediately on selection. While hydration is in progress, it shows a lightweight loading banner or inline status. If hydration fails, it shows a retry/error banner while preserving the visible partial transcript.

### Backend/runtime

The backend should not need a large new subsystem. Existing server-side chat history and streaming paths should remain the source of truth. Backend work should be limited to ensuring that latest chat history contains enough stable metadata to reconstruct and merge completed and running turns.

## Data flow

### Active streaming

When the selected conversation receives stream events, the app applies them normally to the visible main transcript. This is the current real-time chat behavior and should remain the simplest path.

### Inactive summarizing

When a non-selected conversation receives stream events, the app does not rebuild its full transcript. Instead, it updates compact per-conversation state:

- running, completed, waiting, or error status;
- latest useful preview text;
- unread indicator;
- compact tool/progress badges;
- ordering metadata for what has already been summarized.

This keeps background chats visible without carrying all heavy event detail in the active UI tree.

### Resume hydration

When the user selects a running background conversation, the app switches the selected conversation immediately and starts hydration. The UI renders available local transcript state first. Then persisted history is fetched and merged. Any stream events that arrive while hydration is in flight are buffered and applied after the hydrated baseline.

After hydration completes, new events are applied through the normal active-streaming path. The same resume path can be retried safely after failure.

## Error handling

The main rule is: never hide useful partial conversation content because resume hydration failed.

If fetching persisted history fails, times out, or returns malformed data, the UI should:

- keep the partial transcript visible;
- show a clear retry/error banner;
- keep the sidebar status consistent with the latest known running, error, or completed state;
- allow retry without clearing local state;
- continue accepting live stream events if the live stream is still connected.

If retry succeeds, the app merges hydrated history into the current transcript and clears the banner.

If the live stream ends while hydration is still in progress, final status should still be reflected in the sidebar and then reconciled into the transcript once hydration succeeds. If hydration never succeeds, the user still sees the best partial transcript plus the retryable error.

Duplicate or out-of-order events should be handled defensively. Prefer stable turn, message, and event identifiers. If stable event-level IDs are missing, use conservative deduplication from turn IDs, message roles, timestamps, and content hashes rather than showing duplicate transcript blocks.

## Testing

### Model and unit tests

- Inactive stream events update compact conversation summaries without expanding full inactive transcript state.
- Selecting a running background conversation triggers hydration.
- Hydrated history merges with partial transcript without duplicate messages.
- Buffered live events apply after hydration in order.
- Failed hydration preserves partial transcript and sets a retryable error state.
- Retry success clears the error and reconciles history.

### Flutter widget tests

- Sidebar shows running, progress, and unread state for inactive chats.
- Selecting an inactive running chat displays partial content immediately.
- A loading banner appears during hydration.
- An error banner appears if hydration fails.
- Retry action preserves visible transcript and reattempts hydration.
- Live updates continue after the conversation becomes active again.

### Backend and web history tests

- Latest chat history endpoint returns enough information to reconstruct completed and running turns.
- Persisted history remains compatible with compact summaries.
- Any new resume metadata is stable across saved history and stream events.

### Performance checks

- Background activity does not trigger full main-conversation rebuilds.
- Large inactive tool output and reasoning stay compact.
- Hydration cost is paid only when the user selects the conversation.

## Implementation notes

Implementation should prefer the existing refactor direction: keep domain responsibilities separated across conversation state, turn/event processing, runtime history models, and UI components. Avoid unrelated refactoring. If a touched file is doing too much, extract only the boundary needed for this feature and keep the extraction directly tied to background resume behavior.

