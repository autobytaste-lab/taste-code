# Running Chat Hydration Without Duplicate Active Rows

## Purpose

Selecting a running background chat should hydrate its persisted history and reconnect to its live stream without showing duplicate assistant or tool activity. Today, a partially persisted active turn can appear as normal history while the live active turn also renders, creating duplicate visible rows. This design defines a narrow backend/client contract and Flutter reconciliation behavior to make the active turn canonical while preserving completed history.

## Goals

- Hydrate completed persisted history for a selected running chat.
- Render only one visible representation of the currently running assistant/tool activity.
- Avoid content-based duplicate matching.
- Fail safe when active-turn boundary metadata is absent or inconsistent.
- Keep suppression logic in runtime-history/data seams, not conversation widgets.
- Add tests that lock down the intended behavior.

## Non-goals

- Full turn-ID migration across storage and streaming.
- Broad chat UI redesign.
- Unrelated conversation storage refactors.
- Changing completed-chat hydration behavior except where needed for compatibility.

## Architecture and ownership

The backend owns event-order truth. The Flutter client owns display reconciliation.

On the Go side, `/api/chat-state/{chatId}` continues to provide the selected chat's persisted history and active-turn projection. The important contract is that chat-state exposes a reliable boundary for the currently running turn: the history sequence loaded through, plus the sequence where the active turn begins or resumes. This lets the client distinguish completed history before the active turn from persisted partial records that are also represented by the live active turn.

On the Flutter side, `RuntimeChatHistory` hydrates persisted history, then reconciles it with active chat state before rendering. If a running active turn exists, persisted assistant/tool messages that fall inside the active-turn sequence range are not rendered as separate visible rows. Instead, the active turn model becomes the canonical UI representation for current assistant/tool activity.

Conversation widgets render the reconciled model. They should not contain matching, suppression, or active-turn boundary logic.

## Data flow and UI behavior

When the user selects a running background chat, Flutter should:

1. Request `/api/chat-state/{chatId}`.
2. Hydrate persisted messages before the active-turn boundary.
3. Suppress persisted assistant/tool messages that overlap the running active-turn range.
4. Render one canonical active-turn row from the active-state/live-stream model.
5. Merge subsequent live events into that active row.
6. When the turn finishes, replace the active representation with the finalized persisted or stream-completed result in normal history order.

If live stream reattachment is delayed or temporarily fails, the UI should still show hydrated pre-boundary history and one reconnecting/thinking active row. That row communicates that the selected chat is still running and prevents a duplicate partial persisted row from appearing during the reconnect gap.

Suppression must be boundary-based, not content-based. The client should only suppress messages when chat-state indicates a running active turn and the message sequence clearly falls within the active range.

## Error handling and compatibility

The reconciliation fails safe. If chat-state loads but does not include usable active-turn boundary information, Flutter renders persisted history normally and avoids aggressive duplicate suppression. This may preserve the current duplication in malformed or legacy cases, but it avoids losing legitimate history.

If chat-state says the chat is running but live stream reattachment is slow, Flutter shows a reconnecting active row rather than an error. If reattachment definitively fails, the active row remains visibly distinct from persisted history and indicates that the client is reconnecting or could not reconnect, while preserving already hydrated messages.

Backend compatibility is additive. Any new or clarified fields in `/api/chat-state/{chatId}` are optional from the client perspective until confirmed present. Existing consumers should continue to work with the existing response shape.

## Components

### Backend

- `go/internal/webui/turn_handlers.go`
  - Define or clarify chat-state active-turn boundary fields.
  - Preserve existing chat-state consumers.
  - Keep changes additive where possible.

- `go/internal/webui/turn_ndjson_test.go`
  - Cover selected running chat state.
  - Assert the response includes enough ordering data to distinguish completed history from the active turn.

### Flutter

- `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`
  - Own reconciliation rules that decide which hydrated messages become visible.
  - Suppress overlapping persisted assistant/tool rows only when a running active turn and valid boundary are present.
  - Expose a display model that includes prior history plus at most one active row for the current running turn.

- `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
  - Render the reconciled model only.
  - Avoid duplicate-suppression logic in widgets.

- `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - Adjust diagnostics expectations only as needed to reflect canonical active-row behavior.

## Testing plan

Test coverage should include:

1. Hydrating a running chat suppresses overlapping persisted assistant/tool rows.
2. Completed messages before the active boundary remain visible.
3. A delayed live stream still shows hydrated prior history plus one reconnecting/thinking active row.
4. Missing boundary data falls back to normal persisted history.
5. Stream events after reattach merge into the canonical active row instead of creating duplicates.
6. Backend chat-state tests lock down the boundary semantics: no loss of completed messages before the active boundary and enough metadata for the client to suppress active-turn overlap.

## Acceptance criteria

- Selecting a running background chat no longer shows duplicate partial assistant/tool rows.
- Completed messages before the active turn remain visible and ordered.
- Active stream updates merge into a single canonical active row.
- Legacy or malformed chat-state responses do not cause the client to hide arbitrary persisted history.
- Backend and Flutter tests document the boundary contract and reconciliation behavior.
