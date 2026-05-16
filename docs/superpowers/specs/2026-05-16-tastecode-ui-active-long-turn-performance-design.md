# TasteCode UI Active Long-Turn Performance Design

## Goal

Improve TasteCode UI responsiveness during active long-running conversations without changing the visible chat experience. The target problem is whole-app sluggishness while a long conversation is actively streaming assistant text or running tools, especially when typing in the composer or manually scrolling.

The design targets both Flutter macOS desktop and Flutter web. It avoids platform-specific scheduling fixes unless they are guarded and necessary. Live chat output may update in slightly larger batches, but user input and scrolling should stay responsive.

## Scope

In scope:

- Active long-turn performance in `clients/flutter/tastecode_ui`.
- Streaming assistant text buffering and flush cadence.
- Rebuild isolation between active conversation, inactive chats, sidebar, and right panel.
- Scroll-to-bottom coalescing that respects user scroll position.
- Privacy-safe diagnostics and acceptance counters.
- Conservative render containment for older or completed rows where it does not change UI behavior.

Out of scope:

- Backend context compaction or prompt-size reduction.
- Changing completed conversation history semantics.
- Adding a user-facing performance mode toggle.
- Hiding or simplifying live markdown/tool details as the primary strategy.
- Major visual redesign of chat, sidebars, or right panel.

## Current context

The Flutter UI already contains performance-related primitives:

- `ChatPerformanceSnapshot` aggregates active chat pressure without logging message content.
- `ChatPerformancePolicy` classifies normal, long-conversation, streaming-high-pressure, and multi-chat pressure states.
- `_queueAssistantText` and `_flushPendingAssistantText` already buffer assistant text before mutating visible chat state.
- `_scrollToBottomForStreamingOutput` already considers whether the user is near the bottom before auto-following output.
- `_TasteCodeConversationSurface` is driven by a conversation revision listenable and uses `ListView.builder` for message rows.
- Existing docs and plans cover long-conversation diagnostics, long-task performance, and long-chat policy work.

This design builds on those pieces instead of replacing the chat UI.

## Recommended approach

Use an invisible **Chat Performance Governor** that separates rapid runtime event ingestion from visible Flutter state commits. Runtime events can arrive at high frequency, but visible state should commit on a cadence chosen from the active chat pressure snapshot.

The governor keeps the visible UX the same. It does not hide live assistant text, markdown, or tool details as the primary strategy. Instead it reduces update frequency, avoids broad rebuilds, coalesces scrolling, and prevents inactive chat events from touching active UI surfaces.

## Architecture

The performance flow should be:

```text
RuntimeEvent stream
  -> event classifier
  -> ChatPerformanceGovernor decision
  -> buffered per-chat state update
  -> targeted notifier
  -> specific widget surface rebuild
```

It should not be:

```text
RuntimeEvent stream
  -> broad setState
  -> whole app rebuild
```

The main architectural principle is to isolate event ingestion from visible-state commits. Incoming text/tool events update small buffers or model fields first. The governor decides when those updates should notify the active conversation, sidebar/history summaries, or right panel.

## Components

### 1. Chat Performance Governor

Add a small pure-Dart helper around the existing policy and diagnostics concepts, likely near `chat_performance_diagnostics.dart`. It should keep threshold logic out of `_TasteCodeHomeState`.

The governor answers:

- What delay should the next assistant text flush use?
- Should pending output flush immediately because a terminal event arrived?
- Should scroll-to-bottom be immediate, coalesced, or skipped because the user is not near the bottom?
- Should an event notify the active conversation surface?
- Should an event notify sidebar/history summaries?
- Should inactive hydrated chat details be evicted under pressure?

It should be deterministic and easy to unit test. It should fail open to normal existing behavior if the snapshot is unavailable or invalid.

### 2. Active turn text buffer

The existing `_pendingAssistantText` flow remains the central batching point. During normal chats it should stay responsive. During high-pressure active turns it should flush less frequently, but it must never starve the visible UI.

The design requires a bounded maximum flush interval. Even under pressure, the user should see output progress continuously, just with fewer UI commits.

Explicit flush triggers:

- Turn done, error, or stopped.
- Ask prompt that needs user input.
- User submits or queues another prompt.
- Active chat changes.
- Chat hydration or manual refresh requires a consistent view.
- Widget disposal or app lifecycle cleanup.

### 3. Rebuild isolation boundaries

Active chat message text changes should notify only the active conversation revision or equivalent active conversation listener. They should not cause broad home-level `setState` calls or unrelated sidebar/right-panel rebuilds.

Inactive chat events should follow the summary path. They can update summary/history data when visible summary fields change, but they must not rebuild the active conversation surface.

Sidebar and right-panel components should rebuild only when their own visible inputs change. Plain assistant text streaming should not rebuild sidebars or right-panel tab strips unless it changes visible sidebar/right-panel state.

Older message rows should keep stable keys and avoid unnecessary entrance animation/reveal work during every streaming tick. Completed rows can use render containment, such as `RepaintBoundary`, where safe. This is a containment optimization, not a visual change.

### 4. Diagnostics and acceptance counters

Diagnostics must remain privacy-safe. They may record counts, sizes, pressure class, timings, chat IDs, and rebuild counters. They must not record message content, prompts, assistant text, file contents, or tool arguments that might include private data.

Useful counters:

- Stream flush count and flush cadence.
- Pending stream text size at flush time.
- Active vs inactive event count.
- Active conversation revision count.
- Conversation surface build count.
- Message row build count.
- Sidebar build count.
- Right-panel build count.
- Scroll-to-bottom request count.
- Coalesced or skipped scroll request count.
- Retained text and message count pressure.

These counters are acceptance evidence and regression tools, not user-facing product features.

## Data flow

### Active assistant text

1. Runtime text event arrives for a chat.
2. Event classifier determines whether the chat is active.
3. If inactive, append to inactive chat state and update summaries only when visible summary fields change.
4. If active, append to `_pendingAssistantText` for that chat.
5. Governor evaluates the active chat snapshot and pending text size.
6. Flush timer is scheduled with the governor-selected delay.
7. Flush commits pending text to the active assistant message.
8. Only the active conversation notifier is triggered.
9. Scroll request is coalesced and only follows output if the user is near the bottom.

### Tool and terminal events

Tool progress events should update the minimum visible state required for the active chat and right panel. Repeated tool events that do not change visible display fields should not trigger unrelated rebuilds.

Terminal events have priority over batching. `done`, `error`, `stopped`, ask prompts, and compaction notices must flush pending text and reach the visible UI promptly.

### Chat switching and hydration

When the active chat changes, pending text for the previous active chat should be flushed or safely retained with its chat-specific buffer before the view switches. Hydration should produce a consistent snapshot and must not replay stale pending text into the wrong chat.

## Error handling and safety

The governor should be conservative and fail open. If it cannot compute a valid decision, the UI should use current normal behavior rather than risking dropped updates.

Safety requirements:

- No runtime event is discarded.
- Pending assistant text is flushed on all terminal and lifecycle boundaries.
- Terminal state is never delayed behind long batching windows.
- Diagnostics never include message content.
- Auto-scroll does not fight user scrolling.
- Inactive chat events do not rebuild active conversation surfaces.
- macOS and web behavior remain aligned through Flutter state/timer abstractions.

## Testing strategy

### Unit tests

Add or extend pure tests for:

- Pressure classification: normal, active long-turn pressure, multi-chat pressure.
- Flush cadence decisions, including bounded maximum delay.
- Immediate flush decisions for terminal events.
- Scroll-follow decisions when near bottom vs user-scrolled-up.
- Active/inactive event classification.
- Summary-change detection for inactive events.
- Privacy-safe diagnostic fields.

### Widget tests

Add or extend Flutter widget tests for:

- Active streaming updates still appear in order after batching.
- Terminal events flush pending text immediately.
- Composer remains mounted and usable while many stream events are processed.
- Inactive chat stream events do not rebuild the active conversation surface.
- Sidebar and right-panel counters do not increase on plain assistant text flushes unless their visible inputs change.
- Completed rich markdown/tool display remains unchanged after the turn completes.

### Manual acceptance

Run a long active turn with many assistant text chunks and tool events on both macOS desktop and Flutter web.

Acceptance criteria:

- Typing in the composer remains responsive during streaming.
- Manual chat scrolling remains responsive during streaming.
- Live output may update slightly less often, but still progresses continuously.
- No assistant text is missing after completion.
- No tool terminal state is missing after completion.
- No private message content appears in performance logs.

The target is responsive input and scrolling, not a strict 60fps guarantee.

## Implementation notes

Prefer small, testable units:

- Keep policy and governor logic pure where possible.
- Keep Flutter widget changes narrow and localized.
- Avoid unrelated refactors.
- Preserve existing public UI behavior and completed chat rendering.
- Use existing diagnostics and tests as the baseline before adding new counters.

