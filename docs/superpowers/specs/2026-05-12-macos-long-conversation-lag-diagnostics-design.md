# TasteCode macOS Long Conversation Lag Diagnostic Design

Date: 2026-05-12
Status: Approved for diagnostic planning
Scope: Diagnostic-only; no performance fixes are designed here.

## Context

The TasteCode Flutter UI can become generally slower or memory-heavy on macOS after a long chat reaches roughly 50–100 messages. The reported slow case is mostly plain-text conversation content, not image-heavy, tool-heavy, or markdown/code-heavy output.

A context pass found the relevant chat surface and state flow in these files:

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
- `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`

The current UI keeps active chat data in `ChatConversation`, renders messages through `_TasteCodeConversationSurface`, rebuilds from `_activeConversationRevision`, flushes streamed assistant text on a timer, and scrolls the active conversation as new text arrives. Those areas are likely diagnostic targets, but this document does not assume any one root cause.

## Goal

Create a focused diagnostic plan that can explain why the macOS Flutter app becomes slower or memory-heavy after 50–100 mostly plain-text chat messages.

The diagnostic work should answer:

1. Is memory growth mainly caused by retained conversation data?
2. Is lag mainly caused by widget rebuild, layout, paint, or text selection work?
3. Are timers, polling, stream flushes, or scroll automation accumulating work?
4. Is the issue isolated to the active conversation surface, or do global app state, sidebar/history, or hydrated conversation caches contribute?

The output should be an evidence-backed diagnostic report. It should not implement performance fixes, compaction, summarization, storage changes, or UX changes.

## Non-goals

This diagnostic design does not cover:

- backend or model latency
- runtime conversation storage redesign
- automatic conversation compaction
- archive/history UX changes
- markdown-heavy, tool-heavy, terminal-heavy, image-heavy, or browser-preview-heavy optimization unless evidence shows they affect the plain-text case
- speculative refactors before measurement

## Recommended approach

Use lightweight in-app instrumentation plus Flutter DevTools profiling.

External profiling alone can show memory and frame symptoms, but app-specific counters are needed to connect those symptoms to TasteCode concepts such as active conversation revisions, message counts, text size, stream flushes, and scroll requests. Manual code inspection alone is useful but insufficient because it cannot prove which cost dominates the macOS slowdown.

## Diagnostic architecture

Add a small, isolated chat performance probe layer. The probe should observe behavior without changing rendering, state ownership, conversation storage, or streaming behavior.

### `ChatPerformanceSnapshot`

An immutable data object that captures cheap aggregate state for the active chat and surrounding app state.

Fields should include:

- active chat id
- message count
- user message count
- assistant message count
- total retained text characters across active chat messages
- active assistant text length
- queued input count
- whether a turn is busy
- pending streamed text buffer size
- hydrated/cached conversation count, if available cheaply

The snapshot must not include user prompt or assistant response content.

### `ChatPerformanceProbe`

A small collector for snapshots and counters.

It should track rolling counters for:

- active conversation revision notifications
- streamed text flushes
- scroll-to-bottom requests
- `_TasteCodeHomeState.build()` calls
- `_TasteCodeConversationSurface.build()` calls
- `_MessageView.build()` calls

The probe should emit structured debug/profile-friendly logs at checkpoints or throttled intervals. It should not log every row build indefinitely in a way that distorts measurements.

### Probe call sites

Recommended call sites:

- `_notifyActiveConversationChanged()`
- `_flushPendingAssistantText()`
- `_scrollToBottom()`
- `_TasteCodeHomeState.build()`
- `_TasteCodeConversationSurface.build()`
- `_MessageView.build()`

These points cover state invalidation, streaming, auto-scroll, app-level rebuilds, list-level rebuilds, and row-level rebuilds.

## Measurement protocol

Run one repeatable macOS profiling session.

### 1. Baseline

Launch the macOS Flutter app in debug or profile mode and open Flutter DevTools. Capture:

- memory baseline with a new empty chat
- frame time while idle
- probe snapshot and counters
- whether any timers or stream subscriptions are active for an empty chat

### 2. Controlled long plain-text conversation

Create or replay a mostly plain-text conversation. Capture measurements at these checkpoints:

- 25 messages
- 50 messages
- 75 messages
- 100 messages

At each checkpoint record:

- DevTools memory usage
- heap snapshot if practical
- frame time while idle
- frame time while scrolling through the conversation
- frame time while one more short assistant response streams
- probe snapshot and counters

### 3. Compare operating modes

Run four comparisons:

- **Idle:** long conversation visible, no turn running.
- **Scroll:** manually scroll through the long conversation.
- **Streaming:** send one short plain-text prompt and observe flush/rebuild/scroll counts.
- **Navigation:** switch away from the chat and back, if conversation history hydration is involved.

### 4. Classify likely root cause

Use evidence to classify the slowdown:

- If memory grows roughly with total retained text and does not fall after navigation, inspect active chat retention, hydrated conversation details, and cache policy.
- If frame time spikes mostly during scrolling, inspect row build, layout, `SelectableText`, and message item lifecycle.
- If frame time spikes mostly during streaming, inspect `_activeConversationRevision`, streamed text flush cadence, latest assistant rebuild cost, and auto-scroll behavior.
- If app remains slow while idle, inspect timers, polling, subscriptions, and broad home-shell rebuilds.
- If counters show many full app rebuilds for small text updates, inspect rebuild boundaries and listenable scope.

## Safety and privacy

The diagnostic layer must not make the app significantly slower or change behavior.

Rules:

- Keep diagnostics gated for debug/profile use or behind an explicit local flag.
- Collect only cheap aggregate values: counts, lengths, booleans, and counters.
- Do not format full transcripts for diagnostics.
- Do not inspect the widget tree deeply.
- Do not serialize large objects every frame.
- Throttle logs or emit at checkpoints.
- If snapshot collection fails, skip the sample and never affect chat behavior.
- Do not write user message content to disk by default.
- Diagnostic reports may include aggregate values such as `100 messages` or `84k retained chars`, but not prompt or response text.

## Testing strategy

Automated tests should cover the pure diagnostic units where practical:

- snapshot counts for a synthetic `ChatConversation`
- total text length accounting for user and assistant messages
- empty chat snapshots
- active streaming chat snapshots
- pending text buffer size accounting
- probe counter increments without requiring Flutter rendering
- diagnostics disabled state

Manual verification should confirm:

- no visible UI changes
- sending messages still works
- streaming still works
- stopping a turn still works
- scrolling behavior is unchanged
- loading or switching chats is unchanged
- logs are readable enough to classify the root cause

## Diagnostic report format

After profiling, produce a short report with:

1. Test environment: macOS version, Flutter mode, app build mode, approximate hardware.
2. Conversation shape: message count checkpoints and total retained text sizes.
3. Memory trend: baseline through 100 messages.
4. Frame trend: idle, scroll, streaming, and navigation comparisons.
5. Probe counters: revisions, flushes, scroll requests, app/list/message builds.
6. Root-cause classification with confidence level.
7. Recommended next design target, if any, for a separate performance-fix spec.

## Acceptance criteria

This diagnostic work is successful when:

- It can reproduce or fail to reproduce the macOS slowdown at 50–100 mostly plain-text messages.
- It records enough aggregate evidence to classify memory, rebuild/layout, streaming, scroll, or global-state causes.
- It avoids logging private message content.
- It does not alter user-visible behavior.
- It produces a diagnostic report that can guide a later fix design.

## Open decisions for implementation planning

The implementation plan should decide:

- exact file location for the diagnostic probe classes
- whether diagnostics are enabled by `kDebugMode`, `kProfileMode`, a local setting, or a compile-time flag
- exact log format
- whether a small debug UI command is needed to print a checkpoint snapshot, or whether console logs are sufficient

These are implementation details and do not change the diagnostic design.
