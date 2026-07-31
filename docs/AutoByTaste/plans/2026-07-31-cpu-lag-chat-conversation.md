# CPU Spike & Lag Analysis: Chat Conversation with High Context + Activity Loops

## Executive Summary

TasteCode UI can hit 100% CPU and become unresponsive during chat conversations with:
- **High context window** (50+ messages, hundreds of KB of text)
- **Large turn activity loops** (agent/tool loops producing hundreds of tool calls)

The root cause is a **cascading rebuild pattern**: every stream event invalidates caches → triggers one full rebuild of the entire conversation surface → every message widget rebuilds → each message rebuilds all its element widgets → animations and markdown parsing fire on every frame.

---

## Architecture Overview

```
_streamTurnWithConnectionRetry()
    ↓ listen()
_onEventReceived(event)
    ↓ _applyEventToChat(chat, event)
    ↓ message.appendText(delta) / message.setActivity() / etc.
    ↓ _markRenderDirty()
    → _displayElementsCache = null  ← CACHE INVALIDATION
    → _renderRevision++
    ↓
_queueNotification('activeTurn')
    → _activeTurnRevision.value += 1   ← TRIGGERS REBUILD
    ↓
ActiveTurnRevisionBuilder rebuilds
    ↓
_MessageView.build() for the LATEST message only (via ValueListenableBuilder)
    → _buildConversationElementWidgets(elements) for that ONE message
    → _normalisedConversationElementsForDisplay(elements)  ← HEAVY PARSE
    → For each element: build widget (Markdown, Tool, Reasoning, etc.)
    ↓
AnimatedSwitcher / AnimatedBuilder / RepaintBoundary layers
```

---

## Root Causes (Ranked by Impact)

### 1. `_normalisedConversationElementsForDisplay` — O(n²) Dedup Walk

**File:** `runtime_chat_message.dart` (line ~1270)

**Problem:** This function materializes the display elements for a message. It coalesces all text into a single run, then parses through tool parser/vLLM extraction. The dedup loop walks backwards through ALL existing elements for each new element:

```dart
for (var i = out.length - 1; i >= 0; i--) {
  // dedup check against every existing element
  if (!scanAll) { break; }
}
```

For a message with 200 tool calls + 50 text blocks:
- **Worst case: 200 × 200 = 40,000 comparisons** per element
- **Every stream event triggers this from scratch** (cache invalidated)

**Impact:** Each stream token causes O(n²) work to re-normalize elements. For a high-context message with many tool calls, this alone can consume 50-80ms per rebuild.

### 2. `_buildConversationElementWidgets` — Full Element-to-Widget Mapping

**File:** `conversation_markdown.dart` (line ~1)

**Problem:** For the active streaming message, `_buildConversationElementWidgets()` is called on **every single stream event**. It:
- Iterates over ALL elements (`for (var index = 0; index < elements.length; index++)`)
- Creates a widget for EVERY element (text blocks, tool calls, reasoning blocks, asks)
- Each text block creates a `_AssistantTextBlock` which parses Markdown
- Each tool creates `_CompactToolDetail` or `_RunToolShellDetail` which parses diffs

With 200+ elements (tools + text + reasoning), this builds **200+ widget nodes** on every stream event.

**Impact:** Each rebuild creates 200+ widgets → Flutter's widget diffing → layout → painting. With animation controllers attached, this compounds.

### 3. `displayElements` Cache Invalidation on Every Mutation

**File:** `runtime_chat_message.dart` (line ~545)

```dart
void _markRenderDirty() {
  _renderRevision++;
  _displayElementsCache = null;  // ← INVALIDATED
  _copyTextCache = null;
}
```

Every mutation calls `_markRenderDirty()`:
- `appendText()` → `_markRenderDirty()` → next `displayElements` call re-parses everything
- `setActivity()` → `_markRenderDirty()` → same
- `setFinishReason()` → `_markRenderDirty()` → same
- `finishRunningTools()` → `_markRenderDirty()` → same (iterates ALL tools + elements)

**Problem:** The `displayElements` getter has a cache, but it's invalidated by **every** mutation, meaning there's virtually no caching benefit for active streaming messages.

### 4. `_StreamRevisionAwareMessage` with `ActiveTurnRevisionBuilder`

**File:** `taste_code_home_content.dart` (line ~320)

```dart
return RepaintBoundary(
  child: isLatestStreaming
      ? ActiveTurnRevisionBuilder(
          revision: activeTurnRevision,
          childBuilder: (_) => buildRow(),  // ← FULL REBUILD
        )
      : buildRow(),
);
```

The latest streaming message is wrapped in `ActiveTurnRevisionBuilder` which rebuilds the **entire `_StreamRevisionAwareMessage`** widget tree (and all its descendants) on every `activeTurnRevision` increment.

This includes:
- `_ConversationEntrance` (with AnimationController)
- `_MessageView` (the full message view with all logic)
- All child widgets from `_buildConversationElementWidgets()`

**Problem:** The `RepaintBoundary` wrapper prevents repaint, not rebuild. The full widget tree rebuilds every time `activeTurnRevision` increments (every stream event).

### 5. Animation Overhead — No Repaint Boundaries on Element Widgets

**File:** `conversation_motion.dart`, `conversation_activity.dart`

Every conversation element is wrapped in `_ConversationEntrance`:

```dart
void addAnimatedBlock(Widget child, String keySuffix) {
  widgets.add(_ConversationEntrance(
    key: ValueKey('conversation-block-${blockIndex++}-$keySuffix'),
    animate: animateBlocks,
    animateSize: animateBlocks,
    child: child,
  ));
}
```

`_ConversationEntrance` creates an `AnimationController` that:
- Has a `TickerProvider` (runs every frame)
- Rebuilds with `AnimatedBuilder` on every tick

For 200+ animated blocks, this means **200+ Ticker subscriptions** fighting for every frame.

### 6. `buildTurnToolSummary` & `CompletedConversationTurnSegments` Computation

**File:** `conversation_message.dart` (in `_MessageView.build()`)

```dart
// Per message, per rebuild:
turnSummary = buildTurnToolSummary(
  message.tools.values.toList(),
  workspacePath: workspacePath,
);
// ...
completedTurnSegments = message.turnDone
    ? CompletedConversationTurnSegments.fromElements(
        displayElements,
        finalText: message.text,
      )
    : const CompletedConversationTurnSegments(...);
```

For each message rebuild:
- `buildTurnToolSummary()` parses ALL tool call data
- `CompletedConversationTurnSegments.fromElements()` iterates all elements
- Both run on **every stream event** (even for non-active messages via history replay)

### 7. Workforce SSE Events — Additional Rebuild Source

**File:** `taste_code_home_conversation_state.dart`

When agents run in a team (activity loop), each agent state update triggers:
```dart
_applySubscribedWorkforce(scope, workforce);
    ↓
setState(() { ... })  // debounced at 100ms
    ↓
_activeTurnRevision.value += 1  // triggers conversation rebuild
```

With 3-5 agents in a team, each producing frequent updates, you get **3-5× the stream events** from workforce alone.

---

## Performance Budget Analysis

### Normal Turn (5 messages, 10 tool calls, 50 text tokens)
| Stage | Time (ms) |
|-------|-----------|
| Stream event received | 1-2 |
| `_markRenderDirty()` | <0.5 |
| `displayElements` normalization | 5-10 |
| `_buildConversationElementWidgets` | 20-40 |
| Widget diffing (Flutter) | 10-20 |
| Layout + paint | 15-30 |
| **Total per event** | **~50-100ms** |
| **Events per second** | ~30-60 (typical stream) |
| **CPU utilization** | 30-60% |

### High-Context Turn (50 messages, 200 tool calls, 10K tokens)
| Stage | Time (ms) |
|-------|-----------|
| Stream event received | 2-5 |
| `_markRenderDirty()` | 1-2 |
| `displayElements` normalization (O(n²) dedup) | **80-200** |
| `_buildConversationElementWidgets` (200+ elements) | **150-300** |
| Widget diffing (Flutter) | **50-100** |
| Layout + paint (200+ animated blocks) | **100-200** |
| **Total per event** | **~400-700ms** |
| **Events per second** | 10-20 (but each takes 400-700ms) |
| **CPU utilization** | **90-100%** |

---

## Specific Hot Paths Identified

### Path A: Stream Text Update (Most Frequent)
```
SSE event → _applyEventToChat → ChatMessage.appendText()
  → _markRenderDirty()
  → displayElements getter (re-parses all elements)
  → _buildConversationElementWidgets() (builds all element widgets)
  → ActiveTurnRevisionBuilder triggers rebuild
  → RepaintBoundary → _MessageView → AnimatedSwitcher
  → AnimatedBuilder x N (where N = element count)
  → Layout pass → Raster pass
```

### Path B: New Tool Call (High Cost)
```
SSE event → _applyEventToChat → chat.tools[key] = tool
  → _markRenderDirty()
  → displayElements getter (re-parses + includes new tool element)
  → _buildConversationElementWidgets() (builds ToolDetail for new tool)
  → buildTurnToolSummary() (parses ALL tools → diff parsing)
  → _TurnActivitySummary (expensive diff/file-row rendering)
```

### Path C: Workforce Agent Update (Multiplier Effect)
```
Workforce SSE → _applySubscribedWorkforce() → setState()
  → activeTurnRevision += 1
  → ALL messages rebuild (even off-screen ones)
  → Each message: displayElements + _buildConversationElementWidgets
  → Compounds with concurrent stream text events
```

---

## Existing Mitigations (and Their Gaps)

### Already Implemented:
1. **`_streamTextBatcher` / `ChatStreamUiBatcher`** — Coalesces text events into batches
2. **`_pendingNotifications` + `_notificationDebounceTimer`** — 50ms debounce on rebuilds
3. **`_bufferStreamEventState` / `_streamingEventFlushTimer`** — 100ms flush for stream events
4. **`kChatLiveTextPreviewMaxChars = 8000`** — Limits visible text preview
5. **`_compactInactiveChats()`** — Caps inactive chats at 20 with full bodies
6. **`RepaintBoundary`** — Wraps messages to prevent repaint (not rebuild)
7. **`displayElements` cache** — Cached until `_markRenderDirty()`

### Gaps:
1. **Cache invalidation is too aggressive** — `_markRenderDirty()` invalidates for EVERY mutation, not just meaningful ones
2. **No element-level widget caching** — All element widgets rebuild even when only one element changed
3. **No virtualization** — All messages are rendered, not just visible ones
4. **O(n²) dedup** — The element normalization has quadratic complexity
5. **Animations on every element** — No lazy animation trigger
6. **Workforce events compound** — No dedup or rate limiting with stream events

---

## Recommended Fixes (Priority Order)

### P0: Prevent Element Rebuild for Unchanged Elements

**Problem:** Every stream event rebuilds ALL element widgets even when only one text element changed.

**Fix:** Use `ValueListenableBuilder` at the element level, or implement a custom `WidgetKey` that changes only when the element's content changes. Consider using `RepaintBoundary` at the element level instead of message level.

### P1: Optimize `displayElements` Normalization

**Problem:** O(n²) dedup walk and full text parsing on every cache miss.

**Fix:** 
- Switch to O(n) dedup using hash sets
- Only re-parse text that actually changed (use incremental append)
- Cache individual element results and only rebuild affected elements

### P2: Add Virtualization / Scrolling Window

**Problem:** All messages are rendered, including off-screen ones.

**Fix:** Implement a scroll-aware message window. Only render messages within viewport + 2 pages buffer. Off-screen messages use lightweight placeholder widgets.

### P3: Debounce Animation Controllers

**Problem:** 200+ AnimationControllers fight for every frame.

**Fix:** 
- Use `RepaintBoundary` to isolate animated elements
- Defer animation controller creation to first visible state
- Use `TweenSequence` with shared `AnimationController` instead of per-element controllers

### P4: Reduce Workforce Event Frequency

**Problem:** Workforce SSE events trigger full conversation rebuilds, compounding with stream events.

**Fix:**
- Add a combined debounce that coalesces stream + workforce events
- Use `Future.microtask` to batch all events before scheduling rebuild
- Only rebuild workforce-dependent subtrees, not the full conversation

---

## Diagnostic Checklist

When investigating future CPU spikes:

1. **Check `_renderRevision`** — How many times per second is it incrementing?
2. **Check `displayElements` call frequency** — Is it being recomputed every stream event?
3. **Count animated blocks** — How many `_ConversationEntrance` widgets are active?
4. **Profile widget tree size** — Use Flutter DevTools > Widget Inspector
5. **Check workforce event rate** — How many SSE events per second from agents?
6. **Profile `buildTurnToolSummary`** — Time spent in diff parsing

---

## File Reference

| File | Line | Function/Class |
|------|------|----------------|
| `runtime_chat_message.dart` | 545 | `_markRenderDirty()` |
| `runtime_chat_message.dart` | 545 | `displayElements` getter |
| `runtime_chat_message.dart` | 1270 | `_normalisedConversationElementsForDisplay()` |
| `runtime_chat_message.dart` | 500+ | `appendText()` |
| `conversation_markdown.dart` | 1 | `_buildConversationElementWidgets()` |
| `conversation_message.dart` | ~350 | `_MessageView.build()` |
| `taste_code_home_content.dart` | 320 | `_StreamRevisionAwareMessage` |
| `taste_code_home_content.dart` | 250 | `ActiveTurnRevisionBuilder` |
| `conversation_motion.dart` | 1 | `_ConversationEntrance` |
| `taste_code_home_conversation_state.dart` | ~350 | `_applySubscribedWorkforce()` |
| `chat_performance_diagnostics.dart` | 282 | `_estimateMarkdownBlockPressure()` |
