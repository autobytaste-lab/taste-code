# Chat Stream Performance Stabilization Design

Date: 2026-05-21

## Context

`tastecode_ui` can become slow or visually jumpy during long-running loop conversations, especially when a chat has roughly 30-50 assistant turns and a new assistant response, status, tool activity, or workforce update is streaming.

The current Flutter chat path already contains performance-oriented pieces:

- Streaming assistant text is buffered in `_pendingAssistantText` and flushed from `taste_code_home_turn_text.dart`.
- Active text flushes notify `_activeConversationRevision`, which rebuilds the conversation surface.
- `_TasteCodeConversationSurface` renders messages with `ListView.builder` and wraps stable rows in `RepaintBoundary`.
- The latest assistant can use deferred rich rendering through `deferLatestAssistantRichContent`.
- `ChatPerformanceSnapshot`, `ChatPerformancePolicy`, and `ChatPerformanceGovernor` already classify some pressure states.

The remaining problem is that long-loop pressure is under-detected and frequent updates still cause too much render/layout work while the latest assistant row changes height.

## Goals

- Keep streaming text responsive in long loop conversations.
- Reduce visual jumps while status, tool, workforce, or text updates arrive.
- Avoid unnecessary full home/sidebar/conversation rebuilds for stream-only changes.
- Use cheap latest-assistant rendering during high-pressure streaming.
- Restore rich markdown rendering after the turn completes.
- Preserve chat content, ordering, and terminal-state correctness.
- Keep diagnostics privacy-safe by logging only counts and sizes, not chat content.

## Non-goals

- Replacing the chat timeline with a new virtualized architecture.
- Changing the runtime stream protocol.
- Removing rich markdown from completed assistant messages by default.
- Hiding older messages as a normal UX behavior.
- Large unrelated refactors outside the chat performance path.

## Recommended approach

Use a targeted chat render governor upgrade. This builds on the existing performance policy and rendering controls instead of rewriting the conversation timeline.

Two rejected alternatives were considered:

1. **Full virtualized timeline refactor**: best long-term performance, but too large and risky for this stabilization pass.
2. **Aggressive transcript compaction**: strong performance benefit, but changes the chat reading experience by hiding older content. It may be useful later as an optional pressure mode.

## Architecture

The design centers on four units.

### 1. Chat performance snapshot

The snapshot should measure active chat pressure accurately enough to detect dense long-loop conversations before the UI stutters.

It should include:

- total message count
- user and assistant message counts
- total retained text chars
- active assistant text chars
- pending stream text chars
- hydrated conversation count
- cached summary count
- estimated visible message pressure
- estimated markdown/rich block pressure

The snapshot must remain privacy-safe and never include message text.

### 2. Chat performance governor

The governor should decide when to:

- defer rich latest-assistant rendering
- relax stream flush cadence
- coalesce frequent non-terminal progress updates
- skip unnecessary summary/sidebar notifications for active stream-only text
- avoid scroll-follow behavior unless the user is near the bottom
- keep terminal or interactive events immediate

The governor should prefer correctness over optimization if pressure data is missing or inconsistent.

### 3. Conversation surface

The conversation surface should keep `ListView.builder` and the current row structure, but avoid unnecessary work:

- completed rows remain stable and wrapped in repaint boundaries
- the latest streaming assistant uses cheap plain-text rendering under pressure
- completed turns upgrade back to rich markdown
- older completed rows should not rebuild just because the active assistant receives text

This keeps the UI behavior familiar while reducing layout pressure.

### 4. Streaming/status update path

The update path should distinguish event urgency:

- **Immediate events**: `done`, `error`, `ask`, and stopped states flush pending text and update visible state promptly.
- **Text events**: continue through `_pendingAssistantText`, but use a relaxed cadence under pressure.
- **Progress events**: tool running, workforce active, heartbeat, token speed, and similar status changes may be coalesced when frequent.
- **Inactive chat events**: remain summary-oriented unless the user opens or hydrates that chat.

## Data flow

1. A runtime event arrives.
2. Text events append to the pending text buffer. Non-text events are classified by urgency.
3. The active chat performance snapshot is evaluated.
4. The governor chooses normal, long-conversation, or high-pressure streaming behavior.
5. The UI applies the narrowest safe notification:
   - active conversation revision for visible text changes
   - summary revision only when visible summary fields changed or terminal/progress state needs it
   - full state update only when broader shell state actually changes
6. Scroll behavior respects the user's position. If the user is not near the bottom, updates do not pull the viewport.
7. Terminal events flush pending text and commit final assistant state immediately.

## Scroll stability

Scroll behavior should prefer stability over chasing the bottom.

Rules:

- Do not force-scroll when the user is reading older content.
- Only follow streaming output when the user is already near the bottom.
- Coalesce follow requests under high-pressure streaming.
- Terminal events may request a final follow only if the user is near the bottom.
- Row height changes from the latest streaming assistant should not cause older visible content to jump unexpectedly.

## Error handling and safety

- Buffered text is never dropped and is appended in order.
- Terminal events are never delayed indefinitely.
- Cheap streaming render is temporary; completed turns restore rich rendering.
- Inactive detail eviction, when used, must preserve summaries and allow detail hydration later.
- Diagnostics must not log prompt or response content.
- If pressure classification fails, the UI should fall back to correct existing rendering behavior.

## Testing and acceptance

Add focused tests around policy and rendering behavior.

Acceptance criteria:

- A chat with 30-50 assistant turns plus a large active assistant response enters high-pressure streaming mode.
- High-pressure streaming chooses deferred rich latest-assistant rendering.
- High-pressure streaming uses relaxed stream flush cadence.
- High-pressure streaming avoids aggressive scroll-follow behavior.
- Completed assistant text upgrades back to rich markdown.
- Buffered stream text flushes in order and is not dropped.
- Active stream-only text updates avoid unnecessary summary/sidebar revisions.
- Terminal events flush immediately.
- Scroll-follow only occurs when the user is near the bottom.
- Performance diagnostics expose only counts and sizes.

Likely test coverage:

- `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - pressure thresholds
  - governor decisions
  - stream flush delay
  - scroll action decisions
  - privacy-safe diagnostic fields
- `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`
  - cheap latest-assistant rendering under pressure
  - completed rich markdown restoration
- Additional widget or unit tests if needed for long conversation update notifications.

Manual verification:

- Run a loop conversation long enough to reach 30-50 assistant messages.
- Observe streaming responsiveness.
- Confirm status/tool/workforce updates no longer stutter the full UI.
- Scroll away from the bottom and confirm incoming updates do not pull the viewport.
- Confirm completed turns remain readable with rich markdown.

## Implementation boundaries

Implementation should stay focused on:

- `chat_performance_diagnostics.dart`
- `taste_code_home_turn_text.dart`
- `taste_code_home_turn_events.dart`
- `taste_code_home.dart` snapshot construction
- `taste_code_home_content.dart` conversation rendering decisions
- narrowly related tests

Avoid unrelated UI styling changes, backend changes, or broad refactors.
