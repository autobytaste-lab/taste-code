# TasteCode UI Long Conversation Streaming Performance Design

Date: 2026-05-21

## Problem

`tastecode_ui` becomes slow on macOS desktop during active assistant turns in long conversations, starting around 20 assistant message turns. The lag affects composer typing, streaming output, scrolling, sidebar/right panel navigation, and overall CPU responsiveness. The slowdown is mainly noticeable while a turn is actively streaming text, reasoning, or tool-call updates; it is less about completed transcript rendering after the turn finishes.

The first fix must be user-visible performance work only. It should not add temporary or developer-only diagnostics UI/logs.

## Goals

- Keep composer typing responsive during long active turns.
- Keep active assistant output near-real-time with minimal visible delay.
- Keep scrolling, chat switching, sidebar, and right panel interactions usable while streaming.
- Reduce broad rebuild and CPU pressure during high-frequency stream/tool updates.
- Preserve completed-message rich rendering, selection, copy behavior, tool summaries, and final transcript correctness.

## Non-goals

- Do not add developer-only diagnostics or profiling UI.
- Do not redesign the conversation UX.
- Do not implement full transcript virtualization in the first pass.
- Do not change runtime event semantics or drop any stream/tool events.

## Recommended approach

Use active streaming render isolation with limited performance policy tuning.

The active assistant turn should update through a narrow UI notification path so high-frequency text/tool/progress events rebuild only the active row or active-row subtree. The stable transcript, home shell, sidebar summaries, and right panel should not rebuild for every progress event. Terminal events such as `done`, `error`, `stopped`, and `ask` still trigger full state refreshes so final UI state remains correct.

This approach is preferred over threshold-only tuning because the reported lag affects the entire app while streaming. Tuning alone may reduce event frequency but does not remove the core cost of broad rebuild work. Full transcript virtualization remains a later option if active-turn isolation is insufficient.

## Architecture

Split conversation rendering into two update zones:

1. Stable transcript zone
   - Contains user messages and completed assistant turns.
   - Should remain mostly immutable during a running assistant turn.
   - Should not rebuild only because the latest assistant receives text/tool updates.
   - Keeps rich markdown, selectable text, completed tool summaries, and existing copy behavior.

2. Active assistant turn zone
   - Contains the latest running assistant turn.
   - Receives a dedicated lightweight notification path for streaming updates.
   - Uses cheaper incremental rendering while the turn is active.
   - Upgrades to the full rich completed renderer when the turn reaches a terminal state.

Existing `ChatPerformancePolicy`, `ChatPerformanceGovernor`, and `ChatPerformanceProbe` concepts should remain. Policy decisions should guide render complexity and cadence, but should not affect conversation correctness.

## Component responsibilities

### Conversation state and event application

- Keep runtime event application as the source of truth for mutating `ChatConversation` and `ChatMessage`.
- Progress events (`text`, `reasoning`, `tool`, `compaction`, heartbeat-like updates) should be able to notify the active row without always incrementing the full active conversation revision.
- Terminal events must flush pending text, mark the turn done, update summaries, refresh full conversation state, and keep existing error/stop behavior.

### Conversation surface

- Continue using the existing transcript surface and `ListView.builder` structure.
- Rebuild the list for structural changes: message additions, turn completion, chat switch, hydration, history load, queued input changes, and terminal state transitions.
- Avoid rebuilding completed rows for every active streaming/progress event.

### Message row

- Keep `_MessageView` as the primary row renderer.
- During active streaming, avoid repeated expensive work where possible:
  - full markdown parsing of partial text,
  - full display-element recomputation across completed content,
  - repeated turn summary construction,
  - expanded tool detail rendering,
  - expensive copy-text preparation when only streaming text changed.
- Completed rows should continue to render richly.

### Active assistant row

- The latest running assistant row should use a lightweight streaming presentation:
  - near-real-time text display,
  - compact tool/progress status,
  - no large expandable tool details on every progress update,
  - no unnecessary sidebar/right-panel refresh for progress-only updates.
- On terminal event, replace or rebuild it as a full rich completed row.

### Performance policy

- Tune existing thresholds so pressure mode starts closer to the observed problem size: about 20 assistant turns, instead of waiting for 30 assistant turns or 60 total messages.
- Use policy to determine render complexity and update scope.
- Do not use policy to skip events or alter final transcript content.

## Data flow

1. Runtime stream event arrives.
   - The event updates the active chat/message model.
   - Pending text buffering and stream flush cadence still apply.

2. Governor classifies pressure.
   - Low-pressure active chats can update the active row near-real-time.
   - Long or high-volume conversations update near-real-time but remain scoped to the active row.
   - Auto-scroll is coalesced and only runs when the user is near the bottom.

3. Active row notification.
   - Progress events notify the active-turn row/subtree.
   - Prior completed turns, user turns, sidebar, right panel, and shell do not rebuild for every progress event.

4. Terminal event.
   - Pending text flushes immediately.
   - Assistant turn is marked done.
   - Tool summary/final rich display is computed once.
   - Conversation summary, sidebar, right panel, and full conversation revision may refresh.
   - Active row switches from lightweight streaming rendering to full completed rendering.

5. Chat switch, hydration, or history load.
   - Full conversation revision remains the correct update path.
   - The active-turn notification path must detach from stale chats and attach to the currently active chat/turn.

## Error handling and correctness

- `ChatConversation` and `ChatMessage` remain the source of truth.
- No runtime event may be dropped: text, reasoning, tool, ask, error, stopped, done, and compaction events must all be retained correctly.
- Pending text must flush immediately on terminal events.
- Inactive chat events should not force active UI rebuilds, but must still be retained for their target chat.
- If the user switches chats during a running turn, active-turn updates must not leak into the wrong visible conversation.
- Existing stream error behavior remains: report the stream error, append error text, mark the turn done, set error status, and refresh final UI state.
- Stop/cancel remains terminal: flush pending text, mark stopped, update status, and trigger a full refresh.
- If lightweight active rendering cannot safely handle an event, it should fall back to the existing full active conversation refresh path.

## Testing and validation

### Unit tests

- Add or adjust performance policy/governor tests to show that around 20 assistant turns enters active streaming pressure mode.
- Verify progress events can choose active-row scoped updates instead of full conversation/sidebar notifications.
- Verify terminal events still flush immediately and request full conversation state updates.

### Widget tests

- Build a long conversation fixture with about 20 assistant turns and tool-call-like display elements.
- Verify streaming updates to the latest assistant do not rebuild all completed rows.
- Verify completed assistant markdown/tool summaries still render richly after `turnDone`.
- Verify the active assistant renders in lightweight mode while streaming and upgrades after completion.

### Regression tests

- Copy text remains correct for completed assistant content.
- Ask, error, stopped, and done events trigger correct UI state.
- Chat switching does not leak active-turn updates into the wrong conversation.
- Scroll-follow only happens when near bottom and is coalesced under pressure.

### Manual acceptance

On macOS desktop, a conversation with 20+ assistant turns should remain responsive while a new turn streams:

- composer typing does not noticeably lag,
- streaming remains near-real-time,
- scrolling and switching panels/chats remain usable,
- CPU usage is lower than the current behavior under the same scenario.

## Scope boundary

This spec is focused enough for a single implementation plan: isolate active streaming row updates, reduce full conversation refreshes during progress events, tune existing pressure thresholds, and validate with automated tests. If that does not meet acceptance, a later spec can address full transcript virtualization or deeper render caching.
