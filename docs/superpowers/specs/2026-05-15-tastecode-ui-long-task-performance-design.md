# TasteCode UI Long-Task Performance Design

Date: 2026-05-15

## Goal and scope

This design targets TasteCode UI responsiveness during long-running work, especially when:

- one chat streams for a long time;
- two or more sessions or chats run concurrently;
- large chat histories are opened or switched;
- assistant or tool output arrives rapidly.

The primary success criteria are:

1. Long-running turns can stream for 30 to 60+ minutes without the Flutter UI becoming sluggish.
2. Two concurrent sessions can run without causing broad UI lag.
3. Opening or switching large chat histories remains responsive.
4. UI behavior stays visually conservative: the first pass should not intentionally hide old messages, collapse tool output, or change the interaction model.

Out of scope for the first implementation plan:

- replacing the whole chat UI;
- changing runtime or model behavior;
- aggressive UX changes such as "load more", message collapsing, or pausing visible updates;
- optimizing every CPU source in Go runtime internals before proving UI-side pressure.

The work is phased: diagnostics first, low-risk internal mitigations second, and state-boundary cleanup third if diagnostics confirm broad rebuilds or cross-session coupling.

## Performance model

The lag is likely caused by several pressures compounding.

### Streaming text pressure

Assistant text is buffered and flushed into the active assistant message on a timer. Each flush increments the active conversation revision and may request scroll-to-bottom. For long text, this can repeatedly rebuild the visible conversation and reprocess large markdown strings.

### Whole-home state pressure

`_TasteCodeHomeState` owns many independent concerns: chats, sidebar, right panel, terminal, logs, plugins, server status, AutoByTaste state, workforce events, and history. Any broad `setState` can rebuild more UI than the event actually needs.

### Concurrent session pressure

Running two chats means two runtime event streams. Active chat text flushes need visible updates, but inactive chat updates should mostly update summaries and caches without forcing the active conversation surface or unrelated panels to rebuild.

### Large conversation/history pressure

Long conversations contain many message widgets, markdown blocks, tool summaries, and artifact previews. `ListView.builder` helps, but visible and recent widgets can still be expensive if message keys change, markdown is re-parsed frequently, or revision changes rebuild the list too broadly.

### Sidebar/right-panel pressure

Project history, standalone chats, tab descriptors, diff/review panels, and plugin/browser/artifact tabs are rebuilt from parent state. This may become noticeable when history lists are large or runtime events update summaries often.

This design assumes there is no single fix. We should measure event rate, rebuild rate, retained text size, and active/inactive chat update paths, then apply conservative optimizations to the highest-pressure paths.

## Approach

Use a phased diagnostic and conservative optimization approach.

1. **Prove the hotspots.** Extend the existing performance probe so it captures per-chat/session update rates, active vs inactive stream flushes, markdown render pressure, scroll requests, sidebar/history rebuild counts, and large-conversation sizes. Add repeatable repro paths for long streaming, two concurrent sessions, and large chat history.
2. **Apply conservative quick wins.** Keep the UI visually the same, but reduce unnecessary work by isolating active conversation rebuilds from sidebar/right-panel rebuilds, throttling stream text and scroll updates intelligently, avoiding active-surface updates for inactive sessions, and caching expensive markdown-derived structures where safe.
3. **Clean up state boundaries.** Move toward per-chat/session notifiers or controllers so two sessions can run without forcing broad home-level rebuilds.

## Components and boundaries

### Performance diagnostics layer

Extend `ChatPerformanceProbe` and `ChatPerformanceSnapshot` to record:

- per-chat stream flush counts;
- active vs inactive chat event counts;
- active conversation revision count;
- home, conversation, message, sidebar, and right-panel build counts;
- pending assistant text size;
- retained text size;
- visible message count estimate;
- scroll-to-bottom requested, skipped, and throttled counts;
- history hydration duration and message count;
- markdown/render pressure indicators, such as assistant text length and markdown block count.

Diagnostics should remain cheap and mostly disabled unless explicitly enabled.

### Chat update coordinator

Add or formalize a small coordinator around chat mutations so stream events are classified as:

- **active visible updates**: allowed to refresh the conversation surface;
- **inactive chat updates**: update chat state and summaries, but avoid active conversation rebuilds;
- **global summary updates**: update sidebar/history only when summary-relevant fields actually change;
- **terminal updates**: completion/error updates that may need final flush and summary refresh.

This coordinator can initially be an internal helper or extension around the existing `_TasteCodeHomeState`, not a new architecture.

### Render isolation boundaries

Split rebuild notifications more deliberately:

- active conversation surface listens only to `_activeConversationRevision`;
- sidebar/history listens only to `_conversationSummariesRevision`;
- right panel listens only to right-panel-specific state;
- elapsed timer updates only status/timer labels rather than rebuilding unrelated surfaces where feasible.

This preserves current visual behavior while reducing incidental rebuilds.

### Conservative rendering cache

Cache safe derived values for large assistant messages, especially markdown classification, markdown block splitting, and rendered element metadata where safe. The cache invalidates when message text changes.

This avoids changing what the user sees while reducing repeated parsing for long assistant responses.

## Data flow

### Long-running active chat

Runtime events arrive from `_streamTurnWithConnectionRetry`, then `_applyEventToChat` updates the active chat. Assistant text deltas continue to go through `_queueAssistantText`, but diagnostics record the delta rate and pending size. Flush timing remains visually conservative, but the flush path should:

1. append text to the active assistant;
2. update only the active conversation revision;
3. update summary state only when the title, preview, or status actually changes;
4. request scroll only if the active chat is still near the bottom or existing behavior requires it;
5. avoid unrelated `setState` unless global layout state changed.

### Inactive or second running chat

Runtime events for inactive chats update that chat's model and summary metadata without causing the active conversation surface to rebuild. Text deltas for inactive chats are accumulated or applied to inactive chat state, but only summary-relevant changes notify the sidebar.

When the user switches to that chat, the conversation surface hydrates and renders from the already-updated chat state.

### Large history open/switch

Opening a project or standalone history measures hydration duration, message count, retained text chars, and first render pressure. If the conversation is already cached, switching activates the cached chat without recomputing unrelated sidebar/right-panel data.

### Sidebar and right panel

Sidebar responds to project, history, and summary revisions, not every active assistant text flush. Right panel responds to explicit right-panel commands and its own refresh timers, not generic stream text events.

Each event updates the smallest UI surface that needs to change.

## Error handling and safety

The performance work must not make long-running sessions less reliable.

### Runtime stream failures

Existing behavior remains: stream errors are reported through UI error reporting, pending assistant text is flushed, the assistant message gets an error notice, and chat status becomes `error`. Diagnostics add context showing whether the error happened during an active or inactive chat and how much text was pending.

### Timer and subscription cleanup

Every new or adjusted timer/subscription path preserves cleanup in `dispose` and on turn completion. This prevents long-running tasks and two sessions from leaking timers, stream subscriptions, or reconnect loops.

### Diagnostics safety

Performance diagnostics are:

- disabled or low-noise by default;
- cheap when disabled;
- bounded when enabled, so they do not become the new CPU problem;
- safe for long sessions, avoiding unbounded in-memory diagnostic logs.

### Conservative rendering cache safety

Any markdown/text cache invalidates when the source text changes. If caching fails or sees an unsupported case, it falls back to current rendering behavior and never displays stale content.

### UX safety

The first pass does not visibly drop tokens, hide output, collapse history, or change chat switching behavior. If diagnostics show visible UX changes are necessary, those changes require a separate approved design.

## Testing and validation

Testing covers correctness and performance signals.

### Unit/model tests

Add or extend tests for:

- diagnostics counters and snapshots;
- active vs inactive chat update classification;
- stream flush throttling behavior;
- summary revision behavior, ensuring sidebar summary updates do not fire on every non-summary text delta;
- markdown/cache invalidation helpers, if introduced.

### Widget tests

Add widget tests that simulate:

- rapid assistant text streaming into the active chat;
- inactive chat updates while another chat is active;
- switching between two running chats;
- opening a large cached history;
- ensuring visible UI remains the same after optimization.

Existing tests such as `assistant_blurry_reveal_test.dart` and `widget_test.dart` should remain green, especially around assistant text rendering and AutoByTaste mode.

### Manual/profiling validation

Create repeatable manual scenarios:

1. Run one long task for 30 to 60 minutes and watch diagnostics counters.
2. Run two sessions concurrently and verify active UI responsiveness.
3. Open or switch large chat history and measure hydration/render counters.
4. Compare before/after home builds, conversation builds, message builds, stream flushes, and scroll requests.

### Acceptance criteria

The plan is successful when:

- active chat output remains live and visually unchanged;
- inactive session updates do not rebuild the active conversation surface unnecessarily;
- long histories open/switch without obvious UI freezes;
- diagnostics identify whether remaining CPU is from Flutter rendering, markdown parsing, sidebar/history, or Go runtime/session work.
