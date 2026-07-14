# Running Chat Reselection Conversation State Design

Date: 2026-07-14

## Problem

When a chat keeps running in the background after the user selects another chat from the sidebar, reopening the running chat can show incorrect conversation state. Reported failures include:

- older messages from before switching away are missing;
- messages are duplicated or displayed out of order;
- the wrong conversation can appear;
- the incorrect state can remain even after the background chat finishes;
- the issue affects both Flutter web and Flutter desktop.

Expected behavior: when the user clicks back into the running chat, the app should show the full locally available conversation immediately, then merge fresh backend data without losing messages, duplicating messages, changing order incorrectly, or displaying another chat.

## Architecture

The fix centers on one invariant:

> For each canonical chat ID, the Flutter app keeps one canonical `ChatConversation` object for display and live stream mutation. Sidebar selection, hydration, display-state refresh, and background stream events update that object in place.

Relevant code paths:

- `_openProjectHistory` and `_openStandaloneChat` select sidebar chats.
- `_hydrateProjectChat` loads full saved conversation detail.
- `_refreshChatDisplayState` loads bounded/latest backend projection.
- `reconcileRefreshedChatInPlace` and `preserveLiveRuntimeStateForRefreshedChat` merge fetched state into live state.
- `_replayBufferedHydrationEvents` and `_applyEventToChat` handle live events that arrive during hydration.

The design tightens those boundaries:

1. **Selection layer** chooses the canonical chat object immediately, sets `_activeChatId`, and notifies the conversation surface.
2. **Hydration layer** fetches backend state but does not replace an existing live object; it merges by identity.
3. **Merge layer** owns transcript reconciliation rules:
   - use backend `seq` first;
   - use backend `id` second;
   - preserve local-only prompt and active assistant state while the backend is still catching up;
   - never let a truncated display-state response wipe a fuller transcript.
4. **Event layer** applies background events once, in sequence, to the same canonical object.

## Data Flow

Target scenario:

1. User starts Chat A.
2. Chat A is running.
3. User clicks Chat B in the sidebar.
4. Chat A continues in the background.
5. User clicks Chat A again before or after Chat A finishes.
6. Chat A shows the same conversation object, with complete prior messages, newly streamed text, and no duplicates or out-of-order messages.

### When Chat A Becomes Inactive

- Keep its canonical `ChatConversation` in `_chats` and in `ConversationStore`.
- Do not compact its body while it has live work.
- Background text, tool, and workforce events update either the full inactive chat or, when retention is intentionally reduced, update sidebar summary state without corrupting the canonical transcript.

### When the User Reselects Chat A

- Resolve `canonicalChatHistoryId(item.chatId)`.
- Prefer the existing live object from `_chats` even if its message counts no longer match the sidebar summary.
- Use cached store detail only if it points to the same canonical object or can safely merge into it.
- Set `_activeChatId` before async refreshes complete so the visible surface is keyed to Chat A immediately.
- Force-flush pending assistant text for Chat A.

### After Selection

- Run display-state refresh as an opportunistic latest-state merge, not as replacement.
- If display-state is truncated or shorter than the current local transcript, merge new messages and status into the existing transcript.
- If the backend indicates the chat is no longer running and full or persisted state is available, mark runtime idle and reconcile final assistant/tool state.
- Replay buffered hydration events only when their `seq` is greater than the loaded backend sequence.

### Final State

- Chat A remains selected.
- Old messages remain visible.
- New messages appear once.
- Message order is deterministic by backend sequence when available.
- If a backend projection catches a duplicate local optimistic prompt or assistant turn, the local duplicate is removed or merged.

## Error Handling and Edge Cases

### Hydration Returns After Another Chat Is Selected

Fetched data should cache or merge into the correct canonical chat object. It must not change `_activeChatId` unless that fetched chat is still active. It must not notify the active conversation surface for the wrong chat.

### Display-State Response Is Partial or Truncated

Treat display-state as a latest-window update. It may update status, running/idle state, tool summaries, latest assistant text, and newer messages. It must not replace a fuller existing transcript.

### Running Chat Finishes in Background

A `done`, `error`, or `stopped` event transitions the canonical object to idle. If the final backend conversation has more complete text or tool data than the local stream, merge it in. If the chat is not active when it finishes, keep existing unread/completed sidebar behavior.

### Duplicate Messages

Deduplicate messages by `seq` when present, then backend `id` when present. For local-only user prompts, deduplicate by normalized prompt text only when one copy is still local-only. Do not delete two real user messages with the same text if both have backend identity or sequence.

### Wrong Conversation Displayed

Every selection and notification path compares canonical IDs. Async completions check the currently active canonical ID before updating active-only state such as `_status`, scroll behavior, and active conversation notifications. The conversation surface is never driven by a stale object detached from the active canonical ID.

### Hydration Failure

Keep the last known local transcript visible. Show a non-destructive `chat load failed` status or assistant notice only if no transcript is available. Do not clear or replace a running chat's local content.

## Testing Strategy

Add focused regression coverage at the Flutter model/state-helper level, plus widget/state tests if the existing harness supports them without excessive setup.

Core tests:

1. **Reselecting a running chat preserves the full transcript**
   - Start with a chat object containing older user/assistant messages and live work.
   - Merge a truncated display-state response with fewer messages.
   - Assert older messages remain and newer display-state messages merge in order.

2. **Hydrated conversation merges into live object in place**
   - Existing chat has active subscription/runtime state.
   - Backend fetch returns a refreshed `ChatConversation`.
   - Assert the returned/resolved object is identical to the existing object.
   - Assert active assistant/runtime state is preserved while backend reports running.

3. **No duplicate local prompt after backend catches up**
   - Existing chat has local-only user prompt with no `id` or `seq`.
   - Refreshed backend state contains the same prompt with `seq` or backend identity.
   - Assert only the backend-identified prompt remains.

4. **Out-of-order messages are normalized by sequence**
   - Merge refreshed messages that arrive in mixed order.
   - Assert final `messages` list is ordered by `seq` where available.

5. **Hydration completion cannot switch active chat**
   - Simulate selecting Chat A, starting hydration, then selecting Chat B before Chat A hydration returns.
   - Assert Chat A detail is cached or merged but `_activeChatId` remains Chat B.

6. **Hydration failure is non-destructive**
   - Existing running chat has messages.
   - Hydration fails.
   - Assert messages are not cleared and the visible transcript remains available.

If full `_TasteCodeHomeState` testing is too heavy, extract or strengthen pure helpers around canonical selection and merge decisions so most regressions run as fast Dart unit tests.

## Scope

In scope:

- canonical chat identity and selection behavior;
- in-place merge rules for hydrated and display-state conversations;
- background event buffering and replay rules;
- protection against truncated responses replacing fuller local transcripts;
- non-destructive hydration failure behavior;
- regression tests for missing older messages, duplicate or out-of-order messages, wrong active chat, and background-finished chats.

Out of scope:

- visual redesign of the sidebar or conversation UI;
- changing chat history persistence format unless a small backend metadata fix is proven necessary;
- reworking provider streaming APIs;
- large-scale refactors unrelated to chat selection and hydration.

## Success Criteria

- Switching away from a running chat and back shows the correct chat immediately.
- Previously visible messages do not disappear.
- Background-streamed content appears once and in order.
- After the running chat finishes in the background, reopening it still shows the final correct conversation.
- Behavior is consistent on Flutter web and desktop.
