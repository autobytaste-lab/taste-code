# Why `tastecode_ui` Can Exceed 80% CPU on macOS

Date: 2026-05-12
Scope: code-reading analysis of the Flutter `tastecode_ui` client. This document explains plausible CPU drivers and how to verify them. It does not implement fixes.

Related docs:

- `docs/superpowers/specs/2026-05-12-macos-long-conversation-lag-diagnostics-design.md`
- `docs/superpowers/reports/2026-05-12-macos-long-conversation-lag-diagnostic-runbook.md`
- `docs/superpowers/specs/2026-05-09-tastecode-ui-multi-conversation-performance-design.md`

## Executive summary

`tastecode_ui` can legitimately show CPU usage above 80% when the Flutter UI is repeatedly rebuilding, laying out, painting, parsing text, animating, or polling while a conversation is visible. The highest-risk path is active chat streaming: incoming assistant text is buffered for only 64 ms, flushed into the active message, notifies the active conversation revision, rebuilds the conversation list, and immediately scrolls to the bottom. On macOS, that can mean many expensive text/layout/paint frames per second while the response grows.

The likely CPU sources, in descending confidence from code inspection, are:

1. **Streaming text flush loop**: `_queueAssistantText()` schedules a 64 ms timer, `_flushPendingAssistantText()` appends text, records diagnostics, notifies `_activeConversationRevision`, and requests a scroll.
2. **Conversation list rebuilds**: `_TasteCodeConversationSurface` listens to `_activeConversationRevision` and rebuilds a `ListView.builder` subtree for the conversation.
3. **Message rendering cost**: `_MessageView` recalculates display elements, tool summaries, copy text, timestamp state, markdown/link extraction, and text widgets during builds.
4. **Streaming reveal animations**: streaming text is split into sections; each section creates `_StreamingRevealSection` with an `AnimationController`, opacity, transform, and blur filter.
5. **Markdown and URL processing**: completed assistant text goes through `MarkdownBody`, `linkifyBareHttpUrlsForMarkdown()`, syntax highlighting, image handling, and selectable text support.
6. **Global app `setState()` from timers/polling**: server status polling every 4 seconds, turn elapsed timer every second, developer logs/diff refresh when enabled, and broad home-state updates can rebuild more of the shell than the immediate data change requires.
7. **Terminals, right panels, plugin/sidebar content**: xterm terminal views, browser/markdown/review panels, plugin tabs, developer logs, and sidebar history can add work when visible or updating.

An 80% CPU reading does not automatically mean a leak. In Activity Monitor, Flutter debug/profile builds can use substantial CPU for layout, Dart VM service/debug overhead, Skia rendering, animation, text shaping, and DevTools instrumentation. The key question is whether high CPU persists while idle or only during streaming/scrolling.

## Evidence from the current code

### 1. Streaming flushes can happen about every 64 ms

File: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`

- `_queueAssistantText()` writes active chat deltas into `_pendingAssistantText` and calls `_scheduleAssistantTextFlush()`.
- `_scheduleAssistantTextFlush()` creates `_streamTextFlushTimer` with `Duration(milliseconds: 64)`.
- `_flushPendingAssistantText()` appends buffered text to the active assistant, updates the summary, records a `ChatPerformanceProbe` stream flush, calls `_notifyActiveConversationChanged()`, then calls `_scrollToBottom(immediate: true)`.

Why this can drive CPU:

- 64 ms is roughly 15.6 possible UI invalidations per second during streaming.
- Each flush grows the assistant message, so the text layout/parsing cost usually increases over the turn.
- Immediate bottom scrolling after each flush can force scroll metrics and layout work.
- If the model streams quickly, the timer intentionally coalesces chunks, but still keeps the UI busy for the whole response.

### 2. Active conversation updates invalidate the conversation surface

File: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`

- `_notifyActiveConversationChanged()` increments `_activeConversationRevision`.
- It also records `activeConversationRevisions` in `ChatPerformanceProbe`.

File: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`

- `_TasteCodeConversationSurface` wraps the message list in `ValueListenableBuilder<int>(valueListenable: revision, ...)`.
- The builder returns a `ListView.builder` over `messages.length`.
- Every active conversation revision rebuilds that builder closure and visible list rows.

Why this can drive CPU:

- Streaming flushes are tied directly to active conversation revisions.
- Visible `_MessageView` widgets rebuild; long messages can be expensive even if only the latest assistant is changing.
- Flutter lazily builds list rows, but visible rows still pay widget build/layout costs, and scroll-to-bottom keeps the latest heavy row active.

### 3. Message rows do non-trivial work during build

File: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`

`_MessageView.build()` does work beyond simple rendering:

- reads `DateTime.now()` for status display,
- computes `displayElements`,
- checks whether tool activity exists,
- counts tool loops,
- may build turn tool summaries,
- formats copy text,
- extracts artifact links for user text,
- builds selectable user text,
- wraps assistant content in `AnimatedSize`, timestamp hover state, and multiple nested layout widgets.

Why this can drive CPU:

- This work happens on each visible message rebuild.
- In long conversations, more rows may be visible during scroll, and more retained text must be considered by diagnostics and summary/copy helpers.
- `SelectableText` and rich text selection support are CPU-heavy compared with plain `Text`, especially for long strings.

### 4. Streaming reveal sections animate and blur text

File: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`

- `_StreamingAssistantText` and `_StreamingAssistantMarkdownBlock` split text with `_streamingTextSections()`.
- For each section, they create `_StreamingRevealSection`.
- `_StreamingRevealSection` owns an `AnimationController`, optional delay `Timer`, and builds `Transform.translate`, `Opacity`, and `ImageFiltered` blur via `ui.ImageFilter.blur()`.

Why this can drive CPU:

- More sections means more animation controllers and animated widgets.
- Blur filters are relatively expensive, especially when applied to text during repeated streaming updates.
- Streaming text updates can cause section widgets to be rebuilt while existing reveal animations are still active.

This is a strong suspect if CPU spikes while assistant text is visibly streaming, even for mostly plain text.

### 5. Markdown parsing, linkification, and syntax highlighting add CPU

File: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`

- Completed assistant blocks use `MarkdownBody(data: linkifyBareHttpUrlsForMarkdown(text), selectable: selectable, ...)`.
- Streaming markdown blocks also create `MarkdownBody` per section with linkification.
- `linkifyBareHttpUrlsForMarkdown()` splits text into lines and scans for URLs while avoiding code fences and existing links.
- `_TasteCodeMarkdownSyntaxHighlighter.format()` builds spans for code blocks.

Why this can drive CPU:

- Markdown processing is repeated during builds and scales with text size.
- Even mostly plain text may be treated as markdown if it contains bullets, numbered lists, inline code, links, pipes, headings, or blockquotes.
- Selectable markdown is more expensive than non-selectable plain text.

### 6. Global `setState()` and polling broaden rebuild scope

File: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`

- `_setHomeState(VoidCallback update) => setState(update)` is the common mutation path.
- `build()` records a home build and constructs the full `_TasteCodeHomeShell` configuration.
- State includes chat, sidebars, panels, terminal visibility, developer logs, plugins, runtime status, provider/model loading, and many tab selections.

File: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart`

- `_startServerStatusPolling()` runs `Timer.periodic(const Duration(seconds: 4), ...)` and calls `_refreshServerStatus()`.
- `_markServerOnline()` and `_markServerOffline()` call `_setHomeState()`.

File: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`

- `_syncTurnElapsedTimer()` runs `Timer.periodic(const Duration(seconds: 1), ...)` while a visible turn is busy and calls `_setHomeState(() {})` to refresh elapsed UI.

Why this can drive CPU:

- Rebuilding the home shell for status-only changes can touch unrelated UI branches.
- A one-second elapsed timer is expected while running, but it compounds with streaming flushes and scroll work.
- Server status polling is low frequency, but it can still cause visible periodic spikes if the shell is heavy.

### 7. Diagnostics themselves add small overhead in debug/profile

File: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`

- Diagnostics are enabled in `kDebugMode || kProfileMode`.
- The probe records home builds, conversation surface builds, message builds, active revisions, stream flushes, and scroll requests.
- Logging is throttled by `logEvery`, but counters still increment on hot paths.

Why this matters:

- The diagnostic probe is intentionally lightweight and should not be the primary cause of 80% CPU.
- In debug/profile sessions, however, every measurement has some overhead, and console logging can distort profiling if log frequency is too high.
- Use a release build to verify whether the user-facing app still exhibits high CPU.

## CPU pattern classification

Use this table to classify observed high CPU.

| Observation | Most likely cause | Why |
| --- | --- | --- |
| CPU spikes only while assistant response streams | Streaming flush + rebuild + auto-scroll + reveal animation | The code flushes every ~64 ms and animates/relayouts growing text. |
| CPU remains high while the long chat is idle and visible | Idle animation, polling, timers, terminal/webview, or expensive steady repaint | Streaming path should be quiet when no text is pending. Persistent CPU needs timer/animation inspection. |
| CPU spikes mainly during manual scroll | Visible row build/layout/paint, selectable text, markdown, images, hover/timestamp widgets | Scrolling forces many message rows through build/layout/paint. |
| CPU grows with each additional message | Retained text and row complexity increasing per build; more visible/nearby rows; more summaries/cache | Long conversations increase work even if content is plain. |
| CPU drops when right panel/terminal/browser is hidden | Secondary panel rendering or embedded view overhead | xterm, browser previews, markdown panels, plugin panels can add work. |
| CPU is high in debug/profile but acceptable in release | Flutter debug/profile/DevTools overhead | Debug/profile modes include instrumentation and less optimized runtime behavior. |

## Recommended verification steps

1. **Compare build modes**

   ```bash
   cd clients/flutter/tastecode_ui
   flutter run -d macos --profile
   flutter run -d macos --release
   ```

   If release mode is substantially lower, separate developer-tool overhead from real user impact.

2. **Use the existing runbook**

   Follow `docs/superpowers/reports/2026-05-12-macos-long-conversation-lag-diagnostic-runbook.md` and capture checkpoints at 0, 25, 50, 75, and 100 messages.

3. **Inspect `[chat_perf]` counters**

   Important counters:

   - `homeBuilds`
   - `conversationSurfaceBuilds`
   - `messageBuilds`
   - `activeConversationRevisions`
   - `streamTextFlushes`
   - `scrollToBottomRequests`
   - `skippedScrollToBottomRequests`

   Interpretation:

   - `streamTextFlushes` rising rapidly with CPU means the streaming path is hot.
   - `messageBuilds` rising much faster than visible messages means rebuild boundaries are too broad.
   - `homeBuilds` rising during streaming means global `setState()` paths are participating.
   - `scrollToBottomRequests` matching stream flushes means scroll automation is part of every streamed update.

4. **Run A/B visibility checks**

   While reproducing high CPU:

   - hide the right panel,
   - hide the terminal,
   - hide developer logs,
   - switch away from browser preview tabs,
   - test with a plain-text response that has no bullets, code fences, links, or tables.

   If CPU falls significantly, the hidden subsystem is a contributor.

5. **Use Flutter DevTools Performance view**

   Look for frame time in:

   - build phase: widget rebuilds are the issue,
   - layout phase: text/list layout is the issue,
   - paint/raster phase: blur, opacity, image filters, repaint, or embedded views are the issue,
   - async/CPU samples: markdown/link parsing, syntax highlighting, or JSON/event handling.

## What is probably not the primary cause

These may contribute but are less likely to explain sustained >80% CPU by themselves without matching symptoms:

- **Server status polling alone**: it runs every 4 seconds, too low frequency for continuous high CPU unless each shell rebuild is very expensive.
- **Chat diagnostics alone**: counters are cheap and logs are throttled; they can skew debug/profile measurements but should not dominate release behavior.
- **Network streaming alone**: receiving bytes is usually cheap; the expensive part is turning frequent text deltas into Flutter rebuild/layout/paint work.
- **Memory retention alone**: memory growth can increase GC and layout cost, but high CPU usually needs active rebuild, scroll, animation, parsing, or polling work.

## Mitigation ideas for a separate fix design

Do not implement these from this analysis alone; use profiling evidence first.

Potential fix targets:

1. Increase or adapt the streaming flush interval when text is large or the app is not near bottom.
2. Rebuild only the latest assistant message during streaming instead of the conversation surface/list.
3. Disable or simplify streaming reveal blur/animations for long responses or when CPU is high.
4. Avoid reparsing finished markdown blocks on unrelated revisions by introducing stable cached render boundaries.
5. Keep plain streaming text as `Text` without markdown/linkification until turn completion unless the chunk clearly needs markdown.
6. Throttle auto-scroll, avoid `jumpTo()` on every flush, or only scroll when the user is already pinned near bottom.
7. Move one-second elapsed-turn updates into a narrower listenable/widget instead of `_setHomeState(() {})`.
8. Split server status/runtime status updates from full home-shell rebuilds.
9. Keep terminal/browser/right-panel embedded views out of rebuild paths when hidden.
10. Add a performance smoke test that streams a long plain-text response and asserts bounded rebuild counters.

## Bottom line

The code most strongly supports this explanation: **`tastecode_ui` can exceed 80% CPU because active streaming converts frequent text chunks into repeated Flutter list rebuilds, growing text layout/markdown work, reveal animations with blur, and immediate scroll operations.** Long conversations amplify the cost because more text and more message widgets are retained and available for rebuild/layout/paint. If CPU remains high while idle, the next suspects are global timers/polling, visible terminal/browser/right-panel content, or an animation/repaint that continues after streaming stops.
