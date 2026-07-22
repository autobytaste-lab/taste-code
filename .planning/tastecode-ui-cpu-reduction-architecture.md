# tastecode-ui CPU Reduction Architecture Plan

## Goal

`tastecode-ui` should handle long-running turns, workforce/team activity, and large transcripts without CPU usage growing linearly or exponentially with task duration.

The core architectural shift is:

> Move from "every event mutates chat state and triggers broad UI rebuilds" to a layered, rate-limited, visibility-aware data pipeline where only the visible, changed, lightweight part of the UI updates.

---

## Current Problem Shape

The current long-task architecture is approximately:

```text
Runtime turn stream
      |
      v
_applyEventToChat(...)
      |
      +--> mutate ChatConversation
      +--> update summaries
      +--> notify active conversation
      +--> maybe setState
      +--> maybe scroll
      +--> maybe diff refresh

Workforce SSE streams
      |
      v
_applySubscribedWorkforce(...)
      |
      +--> compute workforce fingerprint
      +--> mutate assistant.workforce
      +--> setState
      +--> update summaries
      +--> sync subscriptions
      +--> scroll

Snapshot polling every 2s
      |
      v
fetch workforce/snapshot
      |
      v
same workforce update path
```

During long tasks, CPU can become saturated because event rate, transcript size, workforce size, markdown size, and rebuild cost all grow over time.

---

## Target Architecture

```text
                 ┌──────────────────────────┐
                 │ Runtime / Workforce APIs │
                 └─────────────┬────────────┘
                               │
                               v
                    ┌──────────────────┐
                    │ Event Ingestion  │
                    │ raw streams only │
                    └────────┬─────────┘
                             │
                             v
                 ┌──────────────────────┐
                 │ Event Coalescing Bus │
                 │ throttle / merge /   │
                 │ dedupe / priority    │
                 └────────┬─────────────┘
                          │
      ┌───────────────────┼────────────────────┐
      v                   v                    v
┌──────────────┐   ┌────────────────┐   ┌────────────────┐
│ Chat Store   │   │ Workforce Store│   │ Diagnostics    │
│ append-only  │   │ normalized     │   │ counters       │
└──────┬───────┘   └───────┬────────┘   └────────────────┘
       │                   │
       v                   v
┌──────────────┐   ┌────────────────┐
│ View Models  │   │ View Models    │
│ visible only │   │ visible only   │
└──────┬───────┘   └───────┬────────┘
       │                   │
       v                   v
┌─────────────────────────────────────┐
│ UI Components                       │
│ small ValueListenables / selectors  │
│ no broad setState for hot paths     │
└─────────────────────────────────────┘
```

Important parts:

1. Central event coalescing.
2. Normalized stores.
3. Selector-based UI updates.
4. Visibility-aware rendering.
5. Bounded transcript/workforce rendering.
6. Explicit diagnostics and backpressure.

---

## 1. Event Coalescing Bus

### Problem

Runtime events and workforce events can cause immediate mutations and notifications.

### Design

Create a hot-path controller that ingests raw events and emits coalesced updates at controlled rates.

Conceptual API:

```dart
class RuntimeEventBus {
  void addTurnEvent(String chatId, RuntimeEvent event);
  void addWorkforceEvent(WorkforceScope scope, RuntimeEvent event);
  void addSnapshot(WorkforceScope scope, RuntimeWorkforce workforce);

  ValueListenable<ChatDeltaBatch> chatDeltas(String chatId);
  ValueListenable<WorkforceDeltaBatch> workforceDeltas(WorkforceScope scope);
}
```

### Event priority

```text
Immediate:
- terminal turn complete/error/cancelled
- user input request/ask
- critical error
- stop/interrupt result

High priority, short throttle:
- visible assistant text
- active tool status
- active agent status

Low priority, long throttle:
- token speed
- elapsed timers
- intermediate workforce lane event counts
- repeated status text
- non-visible team/agent updates

Background:
- diagnostics
- summary recomputation
- inactive chat updates
```

Recommended flush rates:

```text
Assistant text visible active chat: 100–200ms
Workforce visible panel open:        500–1000ms
Workforce hidden/collapsed:          2000–5000ms
Inactive chats:                      1000–5000ms
Diagnostics:                         1000ms
Terminal events:                     immediate
```

---

## 2. Separate Canonical State From Rendered State

### Problem

`ChatConversation` is used as both the canonical data model and the UI-facing render model. Long-running updates mutate it repeatedly, causing broad rebuilds.

### Design

Use two layers:

```text
Canonical store:
- append-only event/message data
- complete transcript
- complete workforce state
- not directly watched by large widgets

View model store:
- compact visible state
- only currently visible message range
- only fields needed by current UI
- heavily memoized
```

Example:

```dart
class ChatStore {
  ChatConversation conversation(String chatId);
  void appendEvent(String chatId, RuntimeEvent event);
}

class ChatViewModelStore {
  ValueListenable<ActiveChatViewModel> activeChat;
  ValueListenable<ActiveTurnViewModel> activeTurn;
  ValueListenable<List<ConversationSummaryViewModel>> summaries;
}
```

The UI should subscribe to view models, not raw mutable conversations.

---

## 3. Replace Broad setState With Scoped Notifiers/Selectors

### Problem

Hot paths call broad updates such as:

```dart
_setHomeState(() { ... });
_notifyActiveConversationChanged();
_notifyConversationSummariesChanged();
_scrollToBottomIfActive(...);
```

This can rebuild too much.

### Design

Create dedicated notifiers for each region:

```dart
final activeMessageListNotifier = ValueNotifier<MessageListViewModel>(...);
final activeTurnNotifier = ValueNotifier<ActiveTurnViewModel>(...);
final workforcePanelNotifier = ValueNotifier<WorkforcePanelViewModel>(...);
final sidebarSummariesNotifier = ValueNotifier<SidebarSummaryListViewModel>(...);
final rightPanelNotifier = ValueNotifier<RightPanelViewModel>(...);
final elapsedTurnNotifier = ValueNotifier<Duration>(...);
```

Avoid this in hot paths:

```dart
setState(() {});
```

Prefer scoped updates:

```dart
activeTurnNotifier.value = newActiveTurnViewModel;
```

---

## 4. Redesign Workforce Updates as Normalized Deltas

### Problem

The workforce path can compute a large fingerprint and apply full workforce objects frequently.

Expensive pattern:

```dart
runtimeWorkforceVisibleFingerprint(current) ==
    runtimeWorkforceVisibleFingerprint(workforce)
```

This can sort teams/agents and build large strings repeatedly.

### Target model

Normalize workforce state by IDs:

```dart
class WorkforceStore {
  final Map<String, TeamState> teamsById;
  final Map<String, AgentState> agentsById;
  final Map<String, List<String>> agentIdsByTeamId;
}
```

Events update only changed entities:

```dart
class WorkforceDelta {
  final String scopeId;
  final Set<String> changedTeamIds;
  final Set<String> changedAgentIds;
  final bool terminalChanged;
  final bool visibleSummaryChanged;
}
```

Use cheap revision fields instead of full string fingerprints:

```dart
class AgentState {
  final String id;
  final int statusRevision;
  final int activityRevision;
  final int summaryRevision;
  final int detailRevision;
  final int laneEventRevision;
}
```

The UI should watch only visible agents/teams.

---

## 5. Make Workforce Detail Lazy and Visibility-Aware

### Problem

Long tasks can accumulate huge agent details:

- `resultDetail`
- `detailConversation`
- `laneEvents`
- full conversation data
- latest event detail

If every update includes these in comparison/rendering, CPU grows.

### Design

Split workforce data into summary and detail.

Summary payload used for active panel list/cards:

```dart
class AgentSummaryViewModel {
  final String id;
  final String name;
  final String status;
  final String activity;
  final bool running;
  final bool completed;
  final int eventCount;
  final String shortResultSummary;
}
```

Detail payload rendered only when expanded:

```dart
class AgentDetailViewModel {
  final String id;
  final List<LaneEventViewModel> visibleRecentEvents;
  final String? resultDetailPreview;
  final bool hasMoreEvents;
}
```

Only compute/render `AgentDetailViewModel` when:

```text
right panel is open
AND workforce tab is selected
AND team/agent row is expanded
AND row is visible in viewport
```

---

## 6. Virtualize Long Lists and Transcripts

### Problem

Long-running tasks produce long conversations, tool logs, lane events, and agent outputs. Rendering all of it every update is expensive.

### Design

Use virtualization everywhere:

```text
Conversation messages:      visible range only
Tool invocations:           collapsed by default, virtualized
Workforce agents:           virtualized
Lane events:                recent N by default
Agent conversation detail:  lazy and paginated
```

For Flutter, prefer:

```dart
ListView.builder(...)
SliverList(...)
itemExtent / prototypeItem where possible
RepaintBoundary around heavy message cards
```

Avoid mapping a large list to widgets eagerly:

```dart
children: messages.map(...).toList()
```

Prefer:

```dart
ListView.builder(
  itemCount: visibleMessages.length,
  itemBuilder: ...,
)
```

---

## 7. Cache Markdown Rendering

### Problem

Markdown parsing/layout can dominate CPU when the assistant message grows and rebuilds frequently.

### Design

Split streaming text rendering from finalized text rendering.

During streaming, render plain or lightly formatted text:

```text
active streaming assistant message:
- plain selectable text
- minimal inline formatting
- no full markdown reparse every chunk
```

After completion, render full markdown once:

```text
assistant message complete:
- parse markdown
- cache parsed result by message id + content revision
```

Example:

```dart
class MarkdownRenderCache {
  MarkdownDocument getOrParse(String messageId, int contentRevision, String text);
}
```

For active streaming messages, append text chunks without reparsing the entire accumulated markdown.

---

## 8. Change Auto-Scroll Behavior

### Problem

`_scrollToBottomIfActive(chat)` can be called on many events. Scroll/layout work can be expensive.

### Design

Make scrolling coalesced and conditional.

```dart
class ScrollCoordinator {
  bool _pending = false;

  void requestScrollToBottom({required bool userNearBottom}) {
    if (!userNearBottom || _pending) return;
    _pending = true;
    SchedulerBinding.instance.addPostFrameCallback((_) {
      _pending = false;
      // perform one scroll for all updates in this frame/window
    });
  }
}
```

Rules:

```text
Only auto-scroll if user is near bottom.
At most once per frame.
Prefer at most once per text flush.
Do not scroll for hidden/inactive chat updates.
Do not scroll for workforce-only updates unless workforce panel requires it.
```

---

## 9. Make Snapshot Polling Fallback-Only

### Problem

Workforce SSE and 2-second snapshot polling can run together, producing redundant work.

### Design

Snapshot polling should be a health fallback, not always on.

```text
If SSE healthy:
  no snapshot polling

If no SSE event for 10–20s:
  poll snapshot once

If SSE reconnecting:
  poll with exponential backoff

If workforce terminal:
  poll once final snapshot, then stop
```

Example policy:

```dart
class WorkforceSyncPolicy {
  Duration healthySseSnapshotInterval = Duration.zero;
  Duration staleSseSnapshotInterval = Duration(seconds: 15);
  Duration hiddenPanelSnapshotInterval = Duration(seconds: 30);
}
```

---

## 10. Centralize Backpressure

### Problem

When CPU is already high, the UI still treats all updates as equally important.

### Design

Add adaptive backpressure using diagnostics.

Inputs:

```text
frame build time
event queue length
visible message count
markdown parse time
workforce update duration
CPU-ish browser frame pressure if available
```

Then degrade gracefully:

```text
Normal:
  text flush 100–160ms
  workforce flush 500ms

Under pressure:
  text flush 250–500ms
  workforce flush 1000–2000ms
  hide intermediate lane event details
  plain-text active markdown
  pause inactive summaries
  reduce diagnostics frequency

Severe pressure:
  terminal/immediate events only
  batch everything else to 2–5s
  show "updates throttled for performance"
```

---

## 11. CPU-Safe Update Contract

Every hot-path update should answer:

```text
1. Is the affected chat active?
2. Is the affected panel visible?
3. Is the affected row/message visible?
4. Is this update terminal or user-blocking?
5. Can this update be merged with a pending update?
6. Can this update be summarized instead of rendered?
7. Does this update require layout/scroll?
8. Does this update require sidebar summary changes?
```

If the answer is mostly "no", the update should be stored but not rendered immediately.

---

## 12. Proposed Component Boundaries

### RuntimeIngestionController

Responsible for raw streams only.

```dart
class RuntimeIngestionController {
  StreamSubscription? turnSubscription;
  final Map<WorkforceScope, StreamSubscription> workforceSubscriptions;

  void startTurn(...);
  void stopTurn(...);
  void subscribeWorkforceScope(...);
  void unsubscribeWorkforceScope(...);
}
```

No UI mutation here.

### EventCoalescer

Responsible for merging events and scheduling flushes.

```dart
class EventCoalescer {
  void addTurnEvent(String chatId, RuntimeEvent event);
  void addWorkforceEvent(WorkforceScope scope, RuntimeEvent event);
  void flushNowForTerminalEvent(...);
}
```

### ChatStateStore

Canonical conversation state.

```dart
class ChatStateStore {
  ChatConversation getConversation(String chatId);
  ChatDelta applyEvents(String chatId, List<RuntimeEvent> events);
}
```

### WorkforceStateStore

Canonical workforce state.

```dart
class WorkforceStateStore {
  WorkforceDelta applySnapshot(WorkforceScope scope, RuntimeWorkforce snapshot);
  WorkforceDelta applyEvent(WorkforceScope scope, RuntimeEvent event);
}
```

### ViewModelProjector

Turns canonical deltas into small UI view models.

```dart
class ViewModelProjector {
  ActiveTurnViewModel projectActiveTurn(String chatId);
  WorkforcePanelViewModel projectWorkforcePanel(WorkforceScope scope);
  SidebarSummaryViewModel projectSummary(String chatId);
}
```

### UiNotificationHub

Owns scoped notifiers.

```dart
class UiNotificationHub {
  final ValueNotifier<ActiveTurnViewModel> activeTurn;
  final ValueNotifier<MessageListViewModel> messageList;
  final ValueNotifier<WorkforcePanelViewModel> workforcePanel;
  final ValueNotifier<SidebarSummaryListViewModel> summaries;
}
```

---

## 13. Implementation Phases

### Phase 1: Quick CPU Relief

High-value, low-risk changes.

1. Increase workforce active flush delay from 250ms to 750–1000ms.
2. Do not call `_syncWorkforceSubscriptions()` from every workforce flush unless scopes actually changed.
3. Do not call `_scrollToBottomIfActive()` for workforce-only updates.
4. Stop snapshot polling while SSE is healthy.
5. Simplify `runtimeWorkforceVisibleFingerprint`.
6. Move elapsed timer from full `_setHomeState(() {})` to a tiny notifier/widget.
7. Avoid opening/showing workforce right panel repeatedly during updates.

Expected result: significant CPU reduction during workforce-heavy tasks.

### Phase 2: Scoped Notifiers

1. Replace hot-path full home `setState` with:
   - active turn notifier,
   - workforce panel notifier,
   - summaries notifier,
   - right panel notifier.
2. Ensure inactive chats do not trigger active UI rebuilds.
3. Ensure sidebar summaries update at lower rate than active chat.

Expected result: fewer large rebuilds.

### Phase 3: Workforce Store Redesign

1. Normalize workforce teams/agents.
2. Apply workforce deltas instead of full object replacement.
3. Use cheap revision counters instead of string fingerprints.
4. Lazy-load or lazily-project agent details.

Expected result: workforce updates become bounded by changed visible agents, not full workforce size.

### Phase 4: Rendering Scalability

1. Virtualize conversation/tool/workforce lists.
2. Cache markdown.
3. Render active streaming assistant message in lightweight mode.
4. Add `RepaintBoundary` around expensive cards.
5. Collapse large tool/agent details by default.

Expected result: transcript length no longer causes runaway CPU.

### Phase 5: Adaptive Backpressure

1. Add UI pressure monitor.
2. Dynamically adjust flush rates.
3. Drop/summarize low-priority intermediate updates.
4. Expose diagnostics in panel.

Expected result: UI remains responsive even under pathological long-running tasks.

---

## 14. Anti-Patterns to Avoid

Avoid these in hot paths:

```dart
setState(() {});
```

```dart
children: hugeList.map(...).toList();
```

```dart
fullMarkdownParse(largeGrowingText);
```

```dart
runtimeWorkforceVisibleFingerprint(hugeWorkforce);
```

```dart
scrollToBottom() on every event;
```

```dart
fetchSnapshot every 2s while SSE is healthy;
```

```dart
notifyConversationSummariesChanged() on every token/workforce event;
```

---

## 15. Recommended End-State Behavior

During a long task:

```text
Assistant text:
  updates smoothly every 100–250ms,
  active streaming text uses lightweight renderer,
  full markdown appears after completion.

Workforce:
  visible summaries update every 0.5–2s,
  hidden details do not render,
  expanded agent details update lazily,
  snapshots only happen on SSE stale/reconnect.

Sidebar:
  summary updates are batched,
  inactive chats do not cause active view rebuilds.

Scrolling:
  coalesced once per frame or flush,
  disabled if user scrolls away from bottom.

CPU pressure:
  automatically slows noncritical updates,
  terminal/user-blocking events still appear immediately.
```

---

## Recommended Architectural Principle

> Runtime events should not directly rebuild UI. They should update stores, stores should emit compact deltas, and visible widgets should subscribe only to the deltas they need.

Adopting that rule across chat, workforce, summaries, right panel, and diagnostics should prevent `tastecode-ui` from hitting sustained 100% CPU during long-running tasks.
