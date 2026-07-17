# Running Background Chat Stable Display Design

Date: 2026-07-17

## Summary

Running chat work may continue after the user selects another conversation. The UI must keep the selected conversation stable while background work updates its own conversation state. Background stream events should be visible only as minimal status in the sidebar until the user explicitly reopens that running chat.

The chosen approach is **active conversation as a stable live projection with guarded hydration merging into it**. Runtime state can update for any chat id, but the main transcript pane may render only the currently active chat id. When the user reopens a running background chat, the selected chat id becomes authoritative immediately, a visible placeholder or preserved live projection appears right away, and backend hydration fills in history without replacing richer live state.

## Goals

- Preserve the currently selected conversation while another chat runs in the background.
- Prevent background stream events from replacing or appending to the visible transcript for a different chat.
- Show only a minimal running indicator in chat history for background chats.
- When the user reopens a running background chat, immediately show that selected chat in the main pane, hydrate the transcript, merge buffered live events, and continue live display.
- Keep the clicked sidebar row visible and selected while hydration is in flight.
- Show an explicit retryable error if hydration fails for the active chat.
- Avoid duplicate output when hydrated transcript data overlaps with buffered or replayed live events.
- Keep standalone and project chats scoped correctly so their canonical ids do not collide across workspace boundaries.

## Non-goals

- Do not auto-navigate to a background chat when it produces output or finishes.
- Do not show a completion banner or toast for finished background chats.
- Do not continuously update sidebar preview text with live background output.
- Do not redesign the full chat history visual style beyond minimal running and loading/error behavior.
- Do not introduce a new chat persistence format unless existing sequence/count metadata is insufficient.
- Do not replace the existing conversation store.

## Chosen approach

The selected chat id is the UI's authority. Clicking a row must never leave the main pane keyed to a previous chat while the requested chat loads. If detailed content is unavailable, the UI still renders a selected projection for the requested id.

Three approaches were considered:

1. **Placeholder-then-hydrate only**
   - On click, create/select a placeholder with the clicked `chatId`; hydrate full history in the background.
   - This is simple and fixes the most visible wrong-chat behavior.
   - It is not sufficient by itself because running conversations may look empty until full hydration returns, and stream events can race with hydration.

2. **Display-state first, full history later**
   - Fetch bounded display state for a running chat before or alongside full hydration.
   - This improves perceived load time and limits memory pressure.
   - It is risky if a truncated display-state snapshot replaces fuller hydrated detail.

3. **Stable live projection plus guarded hydration merge**
   - Immediately select the canonical chat id.
   - Reuse existing live/cached detail when safe.
   - Otherwise create a lightweight selected placeholder from the sidebar row.
   - Hydrate full history and reconcile it into the existing projection.
   - Buffer or sequence-gate stream events during hydration.

The third approach is the design. It handles switching, live work, compacted bodies, slow history loads, and display-state truncation without turning the feature into a rewrite.

## State model and ownership

`_activeChatId` is the single source of truth for what the main surface should show. `_activeChat` must not silently fall back to another workspace chat when `_activeChatId` points at a not-yet-loaded conversation. It should return the selected chat projection for that id or allow the opener to create one before notifying listeners.

`ChatConversation.hasLiveWork` protects chats from body compaction and from replacement by weaker hydration or display-state responses. Live work includes busy state, queued inputs, active stream subscription/done completer, an active assistant that has not completed, and active workforce/agent activity.

`ConversationStore` remains the cache boundary:

- summaries feed sidebars;
- hydrated details feed reopened conversations;
- active hydrated detail is replaced only by a response that is at least as complete or has been reconciled with live state;
- inactive hydrated results are cached without stealing focus.

The main invariant is: if the user selected chat `X`, the surface renders chat `X` or chat `X`'s loading/error projection, never unrelated chat `Y`.

## Open and hydration flow

When the user clicks a project-history row:

1. Canonicalize the row's `chatId`.
2. Clear unread/completed sidebar state for that chat.
3. Immediately select that `chatId` and hide non-chat pages.
4. Ensure a visible selected conversation exists:
   - reuse an existing active/live chat if present;
   - otherwise reuse cached hydrated detail if it belongs to the current workspace and has live/running content;
   - otherwise create a lightweight placeholder from the history row title, preview, counts, running flag, and status.
5. Activate the store entry without discarding live hydrated detail.
6. Notify summary and active-conversation listeners right away so the main surface changes immediately.
7. Start full backend hydration unless that chat is already hydrating.
8. While hydration is in flight:
   - keep the selected chat visible;
   - keep running status/busy indicator from the history row or live state;
   - buffer or reconcile stream events arriving for the same chat.
9. When hydration returns:
   - convert the backend conversation to `ConversationDetail`;
   - reconcile it into the existing selected/live chat instead of blindly replacing it;
   - update the active UI only if the same chat is still active;
   - otherwise cache the hydrated detail for later.
10. Replay buffered events after the hydrated-through sequence, preserving display order and avoiding duplicate assistant/user messages.

If hydration fails, the selected chat remains selected with a "chat load failed" status instead of snapping back to a previous conversation. Existing live messages are preserved. The sidebar summary remains present and marked unhydrated so retry or reopen can work.

## Component responsibilities

### `taste_code_home_chat_history.dart`

Own user intent: opening a history row, selecting a chat, starting hydration, and handling hydration failure. It should contain orchestration only: select placeholder, fetch detail, reconcile, notify. It should avoid embedding low-level message merge/order rules directly in click handlers.

### `runtime_chat_conversation.dart`

Own chat-level invariants and pure helpers:

- whether a hydrated chat satisfies the sidebar summary;
- whether a refreshed snapshot would downgrade an existing hydrated chat;
- display-order diagnostics and message-order summaries;
- compacted title/preview behavior;
- reusable reconciliation helpers that are not UI-specific.

These helpers should be independently testable without widget state.

### Conversation store

Own active versus cached hydrated detail. It must support the distinction between activating a row by id, preserving existing hydrated/live detail, hydrating the active detail, and caching hydrated detail for inactive chats.

### Backend/API boundary

Full project conversation fetch remains the source of historical truth. Display-state fetch is an opportunistic bounded projection, not a source that may replace fuller existing state. Backend responses should include stable ids, sequence numbers, loaded-through sequence, total/omitted counts, running flag, and status so Flutter can make safe merge decisions.

### Rendering

Rendering consumes the selected `ChatConversation` projection only. It should not need to know whether the body came from live stream, placeholder, display-state refresh, or full hydration.

## Message ordering and race handling

The most important race is history hydration returning while live stream events are still arriving. Sequence numbers are the preferred ordering source; timestamps are a fallback.

Rules:

- Every backend/live message with `seq > 0` is ordered by sequence.
- Messages without sequence keep relative timestamp order after sequenced messages are reconciled.
- Hydration has a `hydratedThroughSeq`; buffered stream events at or below that sequence are ignored if already represented.
- Buffered/live events above `hydratedThroughSeq` are replayed into the hydrated chat.
- Reconciliation preserves richer local state:
  - active assistant currently streaming;
  - workforce/agent activity;
  - queued inputs;
  - active skills;
  - runtime context;
  - stop/busy state when local live work is known.
- Hydration can fill missing historical messages, metadata, and counts, but it must not clear live state simply because the backend response is older or truncated.

For display-state refreshes:

- A display-state response may update busy/status for a running chat.
- It may replace the displayed body only if it is not a downgrade:
  - it does not have fewer messages than existing hydrated detail unless existing detail is known partial;
  - it does not truncate a fully loaded conversation;
  - it does not lose substantial text/content;
  - it does not override active live work.

## User-visible behavior

If the user starts a chat and then selects another conversation, the main chat area remains on the selected conversation. Background stream events for the running chat do not alter the visible transcript.

The sidebar item for the background chat shows only a minimal running indicator, such as the existing spinner, dot, or equivalent status affordance. It does not churn its preview text with live output. When the background chat completes, the user remains where they are and the sidebar item returns to its normal completed state.

If the user clicks the running chat again, the main pane immediately shows the selected chat. If the full body is not loaded yet, it shows a stable loading/running projection with the clicked row's title/status. Hydration then loads the saved transcript. Any live events arriving during hydration are buffered and merged after the hydrated transcript. Once hydration completes, the transcript replaces the placeholder and live output continues at the bottom.

If hydration fails while that chat is still active, the main pane shows an explicit error state with a retry action. Retrying re-enters the loading placeholder state and attempts hydration again.

## Edge cases

### Background output while another chat is selected

Accept the events into runtime state for their own chat id. Do not append those events to the visible transcript.

### User reopens a running chat while events arrive

Set that chat as active and show the selected projection. Buffer incoming live events for that chat during hydration. After hydration succeeds, merge the hydrated transcript with buffered events in order and remove duplicates by stable id or equivalent dedupe key.

### Hydration succeeds after the user switches away again

Update the store for the hydrated chat, but do not swap the main pane unless that chat id is still active.

### Hydration fails

If the failed chat is still active, show the retryable error state. If the user has already switched away, record the failure for that chat without disrupting the current main pane.

### Chat completes in the background

Update runtime state and remove the running indicator. Do not auto-open the chat and do not show a banner or toast.

### Duplicate or replayed events

Hydration and live event merging must use stable identifiers, sequence numbers, or existing dedupe keys to prevent duplicate messages when persisted transcript data overlaps with buffered or replayed stream data.

### Standalone and project scope

Standalone and project chats can have similar ids or share backend mechanisms, but UI lookup must respect workspace scope. A standalone chat's workspace path may be empty on web or a standalone marker/path on desktop. Project-chat hydration must belong to the active workspace; standalone reselection must match standalone scope rather than assuming an empty path.

## Acceptance criteria

- Starting a chat and switching to another conversation leaves the selected conversation visible while the first chat continues running.
- Background stream events for the running chat do not append to the visible transcript of the selected conversation.
- The sidebar shows only a minimal running indicator for the background chat, not continuously changing live preview text.
- When the background chat completes, there is no auto-navigation and no banner or toast; the user remains on the selected conversation.
- Clicking back into a running chat immediately switches the main pane to that chat id.
- If the body is not loaded yet, the pane shows a loading/running projection for the clicked row.
- Hydration replaces the placeholder with the persisted transcript plus any buffered live events.
- Live events that arrive during hydration appear once, in order, after hydration completes.
- If hydration fails while the chat is active, the main pane shows an explicit retryable error state.
- If hydration completes or fails after the user has switched away again, it does not take over the visible main pane.
- Active chat selection is stable by canonical chat id.
- Standalone and project chats do not collide across workspace scopes.
- Existing live chats are not compacted or replaced during hydration.
- Hydrated history, display-state snapshots, and stream events reconcile without duplicate messages.
- Provider/model route state remains scoped to the selected conversation and does not leak from a previous provider.
- Existing provider selection, runtime conversation modeling, dedupe, and chat-history rendering tests continue to pass.

## Testing plan

Add or update model tests for:

- event routing by chat id;
- hydration state transitions;
- buffered live events;
- dedupe across hydrated and live messages;
- completion state;
- failure state;
- chat summary satisfaction checks;
- display-state downgrade protection;
- provider/model route leakage between providers.

Add UI-facing or widget-level coverage where practical for:

- selecting a running history row immediately shows that row;
- hydration returning after the user switches chats only caches and does not steal focus;
- live stream events during hydration appear once and in order;
- display-state truncation does not erase richer hydrated messages;
- hydration failure leaves a retryable selected chat instead of showing an old active chat;
- visible placeholder, retryable error state, and minimal sidebar running indicator.

Keep tests focused on observable behavior and pure helper invariants rather than incidental implementation details.

## Implementation posture

This is a targeted stabilization/refactor, not a rewrite. The current work already points in the right direction: placeholder selection, live-state preservation, guarded display-state downgrade checks, message-order diagnostics, standalone scope handling, and provider-route cleanup. The implementation plan should harden these paths, reduce duplicated lookup logic, and add tests around the tricky races.
