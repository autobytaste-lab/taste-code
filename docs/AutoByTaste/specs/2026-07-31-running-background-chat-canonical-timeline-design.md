# Running Background Chat Canonical Timeline Design

Date: 2026-07-31

## Summary

Running chat work can continue after the user switches to another conversation. The main chat pane must remain stable, must not show duplicate state, and must render turn activity in the same chronological order as the Badger-KV durable event stream.

The chosen design is a **boundary-owned hybrid timeline**. Badger-backed materialized history is canonical before the active turn boundary. Flutter live state is canonical only for the active live suffix while the turn is still running. Once Badger materialization catches up through the active turn, Badger becomes canonical for the whole completed conversation again.

## Goals

- Keep the selected main conversation stable while other chats run in the background.
- Prevent background stream events from mutating the visible transcript for another chat.
- Avoid duplicate user, assistant, tool, and activity rows when hydration overlaps with live events.
- Render turn activity chronologically using the same ordering semantics as Badger-KV replay.
- Keep Flutter live streaming responsive for the selected running chat.
- Use explicit active-turn boundary metadata instead of guessing which state is newer.
- Preserve existing chat-history hydration, feed-controller, and conversation-store patterns where possible.

## Non-goals

- Do not make Flutter reconstruct normal chat history directly from raw Badger events.
- Do not replace the existing `ConversationStore` or Flutter conversation rendering stack.
- Do not show full live background output in the sidebar.
- Do not auto-navigate to a background chat when it produces output or completes.
- Do not introduce unrelated UI redesigns.

## Chosen approach

Use a hybrid ownership model by active-turn boundary:

- Badger/materialized history owns persisted conversation history before `activeTurnStartSeq`.
- Flutter owns the live active-turn suffix from `activeTurnStartSeq` while the turn is running.
- Hydration uses `loadedThroughSeq` to skip buffered live events already represented by backend history.
- Buffered live events newer than `loadedThroughSeq` replay in sequence order.
- When the backend marks the turn complete and materialized history reaches `activeTurnLastSeq`, Badger becomes canonical for the whole turn.

This approach keeps live streaming smooth while avoiding a long-lived second source of truth in Flutter.

## Alternatives considered

### Badger-only visible timeline

Flutter would treat Badger materialized views as the only display source. Live stream events would only trigger invalidation/refetch.

This gives the strongest single source of truth and simplest replay ordering, but it risks delayed token-by-token display and higher backend/materializer pressure.

### Flutter live-state-first timeline

Flutter would keep active in-memory conversation state as the primary display source, with Badger hydration filling missing history.

This gives the smoothest live UI but is most likely to produce duplicate rows, race bugs, and ordering mismatches with Badger after background execution and rehydration.

### Boundary-owned hybrid timeline

This is the chosen approach. Badger owns completed and pre-boundary history. Flutter owns only the temporary live suffix for the active turn. The boundary between them is explicit and sequence-based.

## Architecture and ownership model

The main chat pane renders exactly one canonical projection for the selected chat id. That projection is built from Badger-backed persisted history plus, only when necessary, a live active-turn suffix.

### Badger-KV and backend ownership

The backend owns:

- durable turn event log;
- chronological replay order;
- completed user, assistant, tool, and activity records;
- materialized conversation snapshots;
- `loadedThroughSeq`;
- active-turn boundary metadata;
- stable message, tool, activity, event, and turn identifiers.

Badger remains the durable source of truth. Backend materializers derive conversation snapshots and ordered activity views from raw events. Flutter does not rebuild full normal history from raw events during regular app use.

### Flutter ownership

Flutter owns:

- currently selected chat id;
- temporary live stream suffix for a running active turn;
- selected placeholder state while hydration is in flight;
- retryable hydration error state;
- event buffering while selected chat hydration is in flight;
- UI-only flags such as selected, loading, waiting, and busy rendering.

Flutter live state is temporary display state, not permanent history.

### ConversationStore ownership

`ConversationStore` owns:

- sidebar summaries;
- hydrated detail cache by canonical chat id;
- active detail pointer;
- safe replacement rules so weak snapshots do not overwrite richer hydrated or live state;
- the distinction between partial, full, and running-boundary-aware details.

## Core invariant

If `_activeChatId == X`, the main pane renders only chat `X`:

- not a previous active chat while hydration loads;
- not a background chat that emits events;
- not a stale workspace chat with a similar id;
- not both hydrated and live duplicate rows for the same active turn.

If chat `X` is running and hydration is incomplete, Flutter may show a selected placeholder or existing live projection. Once backend state arrives, Flutter reconciles it using sequence boundaries rather than replacing blindly.

## Data flow

### Starting or continuing a turn

When a user submits input, the UI creates or reuses one `ChatConversation` and one active assistant row for that turn. The active turn has stable identity metadata:

- `chatId`;
- `turnId`;
- `assistantMessageId`;
- `activeTurnStartSeq`;
- eventually `activeTurnLastSeq`.

The backend writes turn activity to Badger-KV in chronological event order. Flutter may receive live stream events immediately, but those events are only the live suffix for display.

### User switches away while chat keeps running

If chat `A` is running and the user selects chat `B`:

1. `_activeChatId` changes to `B`.
2. The main pane renders only `B`.
3. Stream events for `A` continue to update chat `A` runtime state and minimal sidebar summary.
4. Chat `A` events must not append to chat `B`.
5. Sidebar for `A` shows running, waiting, or error status only, not full live streaming churn.

### User reopens the running background chat

When the user clicks chat `A` again:

1. `_activeChatId` immediately becomes `A`.
2. Flutter creates or reuses a selected projection for `A`.
3. If the full body is missing, the UI shows a loading/running placeholder keyed to `A`.
4. Hydration starts from the backend Badger materialized view.
5. While hydration is running, incoming live events for `A` buffer by sequence.
6. When hydration returns, Flutter accepts Badger history before `activeTurnStartSeq`, preserves local live state from `activeTurnStartSeq` onward while the turn is running, skips buffered events at or below `loadedThroughSeq`, and replays newer buffered events chronologically.

### Turn completion and handoff

When the turn completes:

1. Flutter keeps rendering the live suffix until Badger materialized state catches up through `activeTurnLastSeq`.
2. Once caught up, Flutter replaces the live suffix with the canonical Badger-derived completed turn.
3. Dedupe uses stable ids first and sequence ranges as fallback.
4. After handoff, the conversation has one canonical completed timeline.

## Chronological turn activity

Turn activity renders in the same order Badger would replay it:

1. `turn.lifecycle.started`;
2. `user.input.submitted`;
3. assistant, message, tool, reasoning, metric, and diagnostic events ordered by Badger sequence/order key;
4. lifecycle, error, cancel, or completed events at their recorded sequence;
5. final assistant/materialized result.

Flutter must not sort activity by widget insertion order when sequence metadata exists. UI insertion order is only a fallback for local events that do not yet have a sequence.

Each display item should carry a `displaySeq` or equivalent ordering key when possible. Sorting priority is:

1. `turnEpoch`;
2. `seq` or Badger event ordering key;
3. producer priority or event type ordering when needed for same-sequence events;
4. local received order only as fallback.

## Component responsibilities

### Backend and Badger event stream

Backend responses should expose enough metadata for Flutter to reconcile without guessing:

- `chatId`;
- `turnId`;
- `loadedThroughSeq`;
- `activeTurnStartSeq`;
- `activeTurnLastSeq`;
- `running`;
- `displayWindowFrom`;
- `displayWindowTo`;
- `totalMessages`;
- stable message, tool, and activity ids where available.

The backend materializer derives ordered conversation snapshots and activity views from Badger. It should make completion catch-up explicit so Flutter knows when the live suffix can be handed back to Badger.

### Runtime API models

Runtime API models such as `ProjectChatConversation` carry active-turn boundary data through JSON, protobuf, and Flutter parsing without losing meaningful zero/empty distinctions.

The model layer should expose pure helpers such as:

- `hasActiveTurnBoundary`;
- `isSeqInsideActiveTurn(seq)`;
- `isHydratedThroughActiveTurn`;
- `shouldReplaceWithHydratedSnapshot`;
- `mergeHydratedHistoryWithLiveSuffix`.

These helpers should be testable without widgets.

### ChatConversation

`ChatConversation` represents the current display projection, not permanent history. It may hold:

- materialized/hydrated messages;
- active assistant row;
- active tools and workforce state;
- hydration error;
- busy/running status;
- feed-controller state.

It should not keep duplicate forms of the same active turn. If hydrated messages and live active assistant state cover the same sequence range, the boundary merge decides which version renders.

### ConversationStore

`ConversationStore` is the cache and activation boundary. It stores summaries, hydrated details, and the active detail pointer. It must prevent weaker display-state snapshots from replacing richer hydrated or live conversations.

### Flutter turn-event handlers

Turn-event handlers route every event by canonical `chatId`.

If an event belongs to the active chat:

- apply it to the active projection unless hydration buffering is active;
- notify the main conversation.

If an event belongs to an inactive chat:

- update minimal runtime state and sidebar summary only;
- avoid retaining unbounded token text unless explicitly allowed;
- never mutate the visible active chat.

### Conversation rendering widgets

Widgets render the already-reconciled `ChatMessage` and activity list. They do not contain dedupe, hydration, or ownership rules. Rendering uses stable keys from message and activity ids to avoid visual duplication during rebuilds.

## Error handling

Hydration failure must not destabilize selection.

If the user selected chat `A` and hydration fails:

- `_activeChatId` remains `A`;
- the pane shows chat `A` with a retryable load error;
- existing live suffix, if any, is preserved;
- background stream events for `A` can continue updating live suffix/status;
- retry restarts hydration using the same canonical chat id.

If hydration finishes after the user switched to another chat, the result updates the cache only and does not steal focus.

Stream reconnect failure is distinct from history hydration failure:

- history loaded but live reconnect failed: show transcript plus reconnect status;
- history failed but live still running: show live projection plus retry history;
- both failed: show retryable error state.

## Dedupe rules

Dedupe uses the strongest available key in this order:

1. stable message or activity id;
2. `(turnId, eventId)`;
3. `(turnId, seq)`;
4. `(assistantMessageId, content hash/range)` for assistant deltas;
5. conservative fallback: same role, same normalized text, and close timestamp.

Additional rules:

- Never render two assistant rows for the same active `assistantMessageId`.
- Never render both hydrated and live tool rows for the same tool call id.
- Skip buffered live events with `seq <= loadedThroughSeq`.
- Prefer richer live state inside the active boundary while running.
- Prefer Badger/materialized state outside the active boundary and after catch-up.

## Acceptance criteria

- Starting a chat and selecting another conversation leaves the selected conversation visible.
- Background stream events do not append to the visible transcript of another chat.
- The sidebar shows only minimal running/waiting/error state for background chats.
- Clicking a running background chat immediately switches the main pane to that chat id.
- A placeholder or existing live projection appears while hydration is in flight.
- Hydration and live events reconcile without duplicate assistant, tool, user, or activity rows.
- Buffered events with `seq <= loadedThroughSeq` are skipped.
- Buffered events with `seq > loadedThroughSeq` replay in chronological order.
- Turn activity order matches Badger replay order when sequence metadata exists.
- Hydration failure keeps the selected chat stable and retryable.
- Hydration completion after switching away updates cache only and does not steal focus.
- Turn completion hands display ownership back to Badger after materialized catch-up through `activeTurnLastSeq`.
- Rendering widgets do not own dedupe or hydration policy.

## Testing plan

Add or update tests for:

- selecting another chat while a turn continues in the background;
- reopening a running chat with hydration in flight;
- hydration response overlapping with live active assistant state;
- buffered events skipped when `seq <= loadedThroughSeq`;
- buffered events replayed when `seq > loadedThroughSeq`;
- no duplicate assistant, tool, user, or activity rows after hydration;
- chronological activity order matching Badger sequence order;
- hydration failure keeping selected chat stable;
- stream reconnect failure distinct from hydration failure;
- completion handoff from Flutter live suffix to Badger materialized turn;
- inactive background events updating only sidebar/minimal state;
- weak display-state snapshots not replacing richer live/hydrated conversations.

## Implementation notes

The existing code already has several useful building blocks:

- `_activeChatId` as visible conversation authority;
- selected chat placeholders while hydration is in flight;
- `_hydrationBufferedEvents` with sequence-based replay;
- `ChatConversation.hasLiveWork` to protect live chats from compaction/replacement;
- feed-controller merge helpers for visible messages;
- existing background summary update paths.

Implementation should tighten these around the explicit active-turn boundary rather than rewrite the chat stack.
