# TasteCode UI Multi-Conversation Performance Design

## Context

`tastecode_ui` can run multiple conversations at the same time. The current Flutter UI keeps rich conversation state in memory for each `ChatConversation`: messages, tool feed, queued inputs, active turn state, runtime context, and renderable message/tool structures. Streaming text is buffered, but flushes still update app-level state frequently. With 6–10 simultaneous conversations, especially with long markdown and tool output, this can make the active chat less responsive and increase memory pressure on mobile.

The goal is to keep the active chat smooth while background conversations continue running and remain visible. Mobile memory limits are the stricter target. The active conversation should preserve the current visual experience. Background conversations may show compact live summaries and hydrate full details when opened.

## Goals

- Keep scrolling and typing responsive in the active chat while 6–10 conversations stream concurrently.
- Keep background conversations live without retaining all full text/tool detail in Flutter memory.
- Preserve the current conversation visuals after a chat is hydrated.
- Support mobile-friendly defaults with a small hydrated-detail cache.
- Avoid pausing or queueing background runtime turns as the primary solution.

## Non-goals

- Redesigning the chat UI.
- Replacing the runtime session store.
- Changing model/provider behavior.
- Making background chats visually identical while they are compacted; a short loading state on activation is acceptable.

## Recommended approach

Use a live-but-lightweight background conversation architecture. The Go runtime remains the source of truth for full conversation detail. Flutter keeps rich renderable state only for the active chat and a tiny recent-detail cache. Inactive chats are represented by compact summaries that update live in the sidebar/history but do not retain full markdown text, tool payloads, or rendered widget state.

This combines full-stack detail hydration with targeted Flutter rebuild isolation. It gives better mobile memory behavior than Flutter-only rendering optimization, while avoiding the noticeable behavior change of limiting concurrency.

## Architecture

The system is split into two layers.

### Runtime-owned conversation detail

The Go runtime owns full conversation events, message text, tool details, asks, context updates, and persisted session history. It should expose:

- lightweight conversation summary updates for all chats
- a detail hydration path for a selected chat
- ordering metadata sufficient to reconcile hydrated detail with live events

Background turns continue running normally in the runtime even when Flutter has compacted their details.

### Flutter-owned active UI state

Flutter keeps full renderable conversation detail only for:

- the active conversation
- optionally one recently viewed conversation on mobile
- optionally a slightly larger recent-detail cache on desktop

Inactive conversations are represented by summaries containing:

- conversation id
- title
- workspace path/project label
- status
- busy/queued/waiting flags
- last preview text
- last activity timestamp
- message count
- tool count
- whether full detail is hydrated

The main boundary is: background chats update summaries; the active chat owns full renderable detail.

## Components

### ConversationSummary

A lightweight Dart model used by sidebar/history rows and background live status. It intentionally excludes full markdown text, tool payload bodies, and ask detail bodies except enough metadata to indicate waiting state.

### ConversationDetail

Renderable detail for the active chat. It contains messages, asks, tool details, active assistant stream, queued inputs, and runtime context. This largely maps to today’s `ChatConversation`, but it becomes an active-detail object rather than the always-loaded representation for every chat.

### ConversationStore / controller

A focused state owner that replaces broad `TasteCodeHome` responsibility for multi-conversation state. It owns:

- the summary map
- the currently active detail
- the small detail cache
- hydration and compaction
- active-vs-background event application

Event handling rules:

- Active chat events update `ConversationDetail` and notify only the active conversation UI where practical.
- Background chat events update only `ConversationSummary` fields and do not retain full payloads in Flutter.
- Switching chats hydrates detail asynchronously from the runtime.
- Cache eviction never compacts the currently visible chat.

### Runtime API additions

The runtime should provide a summary-oriented path and a detail-oriented path. Exact endpoint names can be finalized during implementation, but the contract should include:

- conversation summary list or stream
- compact live summary updates for background chats
- full conversation detail fetch by conversation id
- detail response metadata such as loaded-through event sequence or timestamp

If the existing turn stream is reused for background chats, the Flutter boundary must compact full events before they enter retained UI state. For mobile, a compact server-side event shape is preferred so large unused payloads are not downloaded.

### Active conversation renderer

The active renderer keeps the current look but isolates expensive rebuilds:

- streaming text updates should notify the active conversation/detail listener instead of broad page-level `setState()` where possible
- finished markdown/tool blocks should have stable keys and cache boundaries
- only the live assistant block should be expensive during streaming
- sidebar/right panel updates should not rebuild because an active text chunk arrived unless their own state changed

## Data flow

### Starting or updating a turn

When a turn starts, the runtime creates or updates the conversation summary. Flutter updates the summary immediately so all conversations appear live.

### Active chat events

For the active chat, Flutter receives full events: text chunks, tool updates, asks, context, provider/AutoByTaste state, and completion. These update `ConversationDetail`. Streaming text remains buffered, but flushing should update only the active detail/listener rather than the whole app shell.

### Background chat events

For inactive chats, Flutter receives compact events or compacts full events at the store boundary. It updates status, preview, counts, timestamps, and waiting flags. It does not append every text chunk into full `ChatMessage` objects or construct markdown/tool widgets.

Full background text/tool payloads remain in the runtime/session store until the user opens that chat.

### Switching to a background chat

When the user activates a compacted chat:

1. The summary becomes active immediately.
2. The conversation pane shows a lightweight loading state.
3. Flutter fetches/hydrates full detail from the runtime.
4. The normal conversation UI renders once detail is available.
5. The previously active detail remains cached briefly, then compacts if cache limits or memory pressure require it.

Mobile defaults should keep active detail plus one recent detail. Desktop can keep a slightly larger cache.

## Error handling and edge cases

### Hydration failure

Hydration failures are non-destructive. The summary remains visible. The conversation pane shows an inline retry state such as “Couldn’t load conversation details — Retry.” Runtime work continues.

### Runtime reconnecting

Summaries remain visible with last known status. Active turns can use the existing reconnect behavior. Background chats should update their summary status to reconnecting or stale without causing noisy full-shell state changes.

### Background asks and approvals

If a background chat receives an ask or approval request, its summary status becomes waiting. The sidebar should surface that state clearly. Activating the chat hydrates the ask and lets the user answer with the normal UI.

### Hydration plus live events

Hydrated detail and live events are reconciled by conversation id and sequence/timestamp. The active detail must not duplicate messages, tools, or asks. The runtime should include a loaded-through marker in detail responses, or the client should track event order per stream and discard duplicates.

### Memory pressure and cache eviction

Only inactive hydrated details are compacted. The active visible chat is never compacted. Cache defaults are stricter on mobile than desktop.

## Testing plan

### Unit/model tests

- Background summary events do not append full message/tool payloads into `ConversationDetail`.
- Active events update full detail as today.
- Hydration replaces or reconciles detail without duplicating messages/tools.
- LRU compaction keeps the active chat and evicts only inactive detail.
- Waiting/ask status is reflected in background summaries.

### Widget tests

- Sidebar shows 6–10 busy background conversations from compact summaries.
- Switching to a compacted conversation shows an immediate loading state, then normal conversation UI after hydration.
- Existing conversation visuals remain unchanged once detail is loaded.
- Active streaming updates rebuild only the conversation/detail area where practical, not the whole shell/sidebar/right panel.

### Integration/performance smoke test

Simulate 6–10 conversations receiving background events while one active chat streams long markdown and tool output. Verify:

- typing and scrolling remain responsive in the active chat
- memory does not grow linearly with every background text/tool event retained in Flutter
- mobile keeps only active plus one recent hydrated detail by default
- desktop can use a small larger cache without changing behavior

## Acceptance criteria

- Active chat remains responsive during 6–10 concurrent conversation streams.
- Background conversations remain live in the sidebar with status, preview, count, and waiting-state updates.
- Opening a background chat shows preview immediately and hydrates full details with a short loading state.
- Full visual fidelity is preserved after hydration, except for unavoidable loading/retry states.
- No implementation requires pausing or queueing background runtime turns.
- The active visible conversation is never compacted while displayed.

## Implementation notes

The implementation should be incremental:

1. Add summary/detail models and tests.
2. Introduce a store/controller while preserving current UI behavior.
3. Add runtime summary/detail contracts.
4. Route inactive events into summaries only.
5. Add hydration and cache eviction.
6. Isolate active renderer rebuilds and add performance smoke tests.

This sequence reduces risk and keeps the existing UI functional throughout the migration.
