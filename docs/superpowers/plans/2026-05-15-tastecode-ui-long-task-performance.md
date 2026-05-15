# TasteCode UI Long-Task Performance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Improve `tastecode_ui` responsiveness for long-running streaming tasks, concurrent sessions, and large chat histories without changing visible UX.

**Architecture:** Extend the existing diagnostics first, then introduce small testable helpers for event classification, summary-change decisions, scroll/stream timing, and markdown-derived cache keys. Wire those helpers into the current `_TasteCodeHomeState` extensions so active chat updates refresh only the active conversation and inactive chat updates avoid broad rebuilds.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `TasteCodeApp`/`ChatConversation`/`ChatPerformanceProbe` models, existing Go runtime stream API only as an event source.

---

## File structure

- Modify `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
  - Add richer snapshot fields and counters for active/inactive events, summary revisions, sidebar/right-panel builds, markdown pressure, history hydration, and throttled scrolls.
- Create `clients/flutter/tastecode_ui/lib/src/domain/chat_update_classification.dart`
  - Pure helpers that classify chat updates as active-visible, inactive, global-summary, or terminal, plus summary notification decisions.
- Modify `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
  - Add the new domain helper as a `part` or import/export according to the existing library style.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
  - Record summary revision diagnostics and active revision diagnostics separately.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
  - Record active vs inactive text flushes and throttled scroll decisions; avoid unnecessary active conversation revisions for inactive text.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Use the classification helper to keep inactive events on the summary path and skip summary revision notifications when summary fields do not change.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Record history hydration duration, message count, and retained text count.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Keep the conversation surface subscribed only to active conversation revisions and record visible message/render counters.
- Modify `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - Record sidebar build counts through an optional diagnostics probe parameter.
- Modify `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
  - Record right-panel/tab strip build counts through an optional diagnostics probe parameter where it can be passed from the home state.
- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  - Add safe markdown pressure/cache-key helpers and use them in tests as cache invalidation primitives; do not add widget caching in this plan.
- Modify `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - Unit tests for diagnostics additions.
- Create `clients/flutter/tastecode_ui/test/chat_update_classification_test.dart`
  - Unit tests for active/inactive/terminal classification and summary-change decisions.
- Modify `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Widget tests for active streaming and long-message rendering using existing harnesses; keep multi-session behavior covered by pure classification and diagnostics tests in this plan.
- Modify `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
  - Tests for markdown helper/cache invalidation in the existing assistant markdown harness file.

## Task 1: Extend diagnostics data model

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing snapshot-field tests**

Append this test to the `ChatPerformanceSnapshot` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
    test('fromChat records render pressure fields without content', () {
      final chat = ChatConversation(id: 'chat-pressure', title: 'Pressure')
        ..busy = true;
      chat.messages.add(ChatMessage.user('secret prompt'));
      final assistant = ChatMessage.assistant('## Heading\n\n- secret item');
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        pendingStreamTextChars: 11,
        hydratedConversationCount: 4,
        cachedSummaryCount: 9,
        visibleMessageCountEstimate: 2,
        markdownBlockCountEstimate: 3,
      );

      expect(snapshot.visibleMessageCountEstimate, 2);
      expect(snapshot.markdownBlockCountEstimate, 3);
      expect(snapshot.toLogFields()['visibleMessageCountEstimate'], 2);
      expect(snapshot.toLogFields()['markdownBlockCountEstimate'], 3);
      expect(snapshot.toLogFields().toString(), isNot(contains('secret')));
    });
```

- [ ] **Step 2: Write failing counter tests**

Append this test to the `ChatPerformanceProbe` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
    test('enabled probe records active inactive and panel pressure counters', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );
      const snapshot = ChatPerformanceSnapshot.empty(activeChatId: 'chat-1');

      probe.recordChatEvent(chatId: 'chat-1', active: true, eventType: 'text');
      probe.recordChatEvent(chatId: 'chat-2', active: false, eventType: 'tool');
      probe.recordSummaryRevision(reason: 'status');
      probe.recordSidebarBuild(projectCount: 2, historyCount: 10);
      probe.recordRightPanelBuild(tabCount: 4, selectedMode: 'review');
      probe.recordMarkdownPressure(
        chatId: 'chat-1',
        textLength: 5000,
        blockCount: 12,
        cacheHit: false,
      );
      probe.recordHistoryHydration(
        chatId: 'chat-1',
        messageCount: 25,
        retainedTextChars: 12000,
        duration: const Duration(milliseconds: 240),
      );
      probe.recordScrollToBottom(
        immediate: true,
        scheduledAlready: true,
        throttled: true,
      );
      probe.recordStreamTextFlush(snapshot, active: false, chatId: 'chat-2');

      expect(probe.counters.activeChatEvents, 1);
      expect(probe.counters.inactiveChatEvents, 1);
      expect(probe.counters.summaryRevisions, 1);
      expect(probe.counters.sidebarBuilds, 1);
      expect(probe.counters.rightPanelBuilds, 1);
      expect(probe.counters.markdownPressureSamples, 1);
      expect(probe.counters.historyHydrations, 1);
      expect(probe.counters.throttledScrollToBottomRequests, 1);
      expect(probe.counters.inactiveStreamTextFlushes, 1);
      expect(logs.join('\n'), contains('chatEvent active=true type=text'));
      expect(logs.join('\n'), contains('historyHydration'));
      expect(logs.join('\n'), isNot(contains('secret')));
    });
```

- [ ] **Step 3: Run diagnostics tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: FAIL with missing named parameters/properties/methods such as `visibleMessageCountEstimate`, `recordChatEvent`, or `throttled`.

- [ ] **Step 4: Implement snapshot fields and counters**

In `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, update `ChatPerformanceSnapshot` to include:

```dart
    required this.visibleMessageCountEstimate,
    required this.markdownBlockCountEstimate,
```

Add fields:

```dart
  final int visibleMessageCountEstimate;
  final int markdownBlockCountEstimate;
```

Update `empty` defaults:

```dart
    this.visibleMessageCountEstimate = 0,
    this.markdownBlockCountEstimate = 0,
```

Update `fromChat` parameters:

```dart
    int visibleMessageCountEstimate = 0,
    int markdownBlockCountEstimate = 0,
```

Pass them into the constructor and add them to `toLogFields()`:

```dart
      'visibleMessageCountEstimate': visibleMessageCountEstimate,
      'markdownBlockCountEstimate': markdownBlockCountEstimate,
```

Extend `ChatPerformanceCounters` with:

```dart
    this.activeChatEvents = 0,
    this.inactiveChatEvents = 0,
    this.activeStreamTextFlushes = 0,
    this.inactiveStreamTextFlushes = 0,
    this.summaryRevisions = 0,
    this.sidebarBuilds = 0,
    this.rightPanelBuilds = 0,
    this.markdownPressureSamples = 0,
    this.historyHydrations = 0,
    this.throttledScrollToBottomRequests = 0,
```

Add matching final fields, `copyWith` parameters, and `toLogFields()` entries.

Update `recordScrollToBottom` signature to:

```dart
  void recordScrollToBottom({
    required bool immediate,
    required bool scheduledAlready,
    bool throttled = false,
  })
```

Increment `throttledScrollToBottomRequests` when `throttled` is true.

Add methods:

```dart
  void recordChatEvent({
    required String chatId,
    required bool active,
    required String eventType,
  }) { /* increment activeChatEvents or inactiveChatEvents and log no content */ }

  void recordSummaryRevision({required String reason}) { /* increment summaryRevisions */ }

  void recordSidebarBuild({required int projectCount, required int historyCount}) { /* increment sidebarBuilds */ }

  void recordRightPanelBuild({required int tabCount, required String selectedMode}) { /* increment rightPanelBuilds */ }

  void recordMarkdownPressure({
    required String chatId,
    required int textLength,
    required int blockCount,
    required bool cacheHit,
  }) { /* increment markdownPressureSamples */ }

  void recordHistoryHydration({
    required String chatId,
    required int messageCount,
    required int retainedTextChars,
    required Duration duration,
  }) { /* increment historyHydrations */ }
```

Use `_logCounterIfDue` with labels that include IDs, counts, and booleans only, never text content.

- [ ] **Step 5: Run diagnostics tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit diagnostics model**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: expand chat performance diagnostics"
```

## Task 2: Add pure chat update classification helpers

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/domain/chat_update_classification.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_update_classification_test.dart`

- [ ] **Step 1: Write failing classification tests**

Create `clients/flutter/tastecode_ui/test/chat_update_classification_test.dart`:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('classifyChatUpdate', () {
    test('classifies active text as active visible', () {
      expect(
        classifyChatUpdate(
          active: true,
          eventType: 'text',
          summaryChanged: true,
        ),
        ChatUpdateClass.activeVisible,
      );
    });

    test('classifies inactive text as inactive chat update', () {
      expect(
        classifyChatUpdate(
          active: false,
          eventType: 'text',
          summaryChanged: false,
        ),
        ChatUpdateClass.inactiveChat,
      );
    });

    test('classifies done and error as terminal updates', () {
      for (final type in ['done', 'error']) {
        expect(
          classifyChatUpdate(
            active: false,
            eventType: type,
            summaryChanged: true,
          ),
          ChatUpdateClass.terminal,
        );
      }
    });

    test('classifies inactive summary status changes as global summary', () {
      expect(
        classifyChatUpdate(
          active: false,
          eventType: 'tool',
          summaryChanged: true,
        ),
        ChatUpdateClass.globalSummary,
      );
    });
  });

  group('summary fields', () {
    test('detects meaningful summary changes only', () {
      const before = ChatSummarySignal(
        preview: 'same',
        status: 'running',
        running: true,
        waiting: false,
        toolCount: 2,
      );
      const afterSame = ChatSummarySignal(
        preview: 'same',
        status: 'running',
        running: true,
        waiting: false,
        toolCount: 2,
      );
      const afterDifferent = ChatSummarySignal(
        preview: 'new',
        status: 'running',
        running: true,
        waiting: false,
        toolCount: 2,
      );

      expect(chatSummaryChanged(before, afterSame), isFalse);
      expect(chatSummaryChanged(before, afterDifferent), isTrue);
    });
  });
}
```

- [ ] **Step 2: Run classification test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_update_classification_test.dart
```

Expected: FAIL because the helper file/types do not exist.

- [ ] **Step 3: Implement helper file**

Create `clients/flutter/tastecode_ui/lib/src/domain/chat_update_classification.dart` with:

```dart
part of '../tastecode_ui.dart';

enum ChatUpdateClass {
  activeVisible,
  inactiveChat,
  globalSummary,
  terminal,
}

@immutable
class ChatSummarySignal {
  const ChatSummarySignal({
    required this.preview,
    required this.status,
    required this.running,
    required this.waiting,
    required this.toolCount,
  });

  final String preview;
  final String status;
  final bool running;
  final bool waiting;
  final int toolCount;
}

ChatUpdateClass classifyChatUpdate({
  required bool active,
  required String eventType,
  required bool summaryChanged,
}) {
  final normalizedType = eventType.trim().toLowerCase();
  if (normalizedType == 'done' || normalizedType == 'error') {
    return ChatUpdateClass.terminal;
  }
  if (active) {
    return ChatUpdateClass.activeVisible;
  }
  if (summaryChanged) {
    return ChatUpdateClass.globalSummary;
  }
  return ChatUpdateClass.inactiveChat;
}

bool chatSummaryChanged(ChatSummarySignal before, ChatSummarySignal after) {
  return before.preview != after.preview ||
      before.status != after.status ||
      before.running != after.running ||
      before.waiting != after.waiting ||
      before.toolCount != after.toolCount;
}
```

Add this part directive to `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` next to other domain parts:

```dart
part 'domain/chat_update_classification.dart';
```

- [ ] **Step 4: Run classification test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_update_classification_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit classification helpers**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/src/domain/chat_update_classification.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart clients/flutter/tastecode_ui/test/chat_update_classification_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: classify chat update pressure"
```

## Task 3: Wire diagnostics into active/inactive stream paths

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_update_classification_test.dart`

- [ ] **Step 1: Write failing probe behavior tests for stream flush overload**

Append this test to the `ChatPerformanceProbe` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
    test('stream flush records active and inactive separately', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );
      const snapshot = ChatPerformanceSnapshot.empty(activeChatId: 'chat-active');

      probe.recordStreamTextFlush(snapshot, active: true, chatId: 'chat-active');
      probe.recordStreamTextFlush(snapshot, active: false, chatId: 'chat-inactive');

      expect(probe.counters.streamTextFlushes, 2);
      expect(probe.counters.activeStreamTextFlushes, 1);
      expect(probe.counters.inactiveStreamTextFlushes, 1);
      expect(logs.join('\n'), contains('active=true'));
      expect(logs.join('\n'), contains('active=false'));
    });
```

- [ ] **Step 2: Run diagnostics tests and verify failure if Task 1 did not add overload yet**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS if Task 1 already implemented the `recordStreamTextFlush` optional parameters; otherwise FAIL and add those optional parameters before continuing.

- [ ] **Step 3: Record summary and active revisions**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`, update `_notifyConversationSummariesChanged`:

```dart
    _chatPerformanceProbe.recordSummaryRevision(reason: 'conversationSummary');
    _conversationSummariesRevision.value += 1;
```

Keep `_notifyActiveConversationChanged` as the active-conversation revision source; it already calls `recordActiveConversationRevision()`.

- [ ] **Step 4: Record active/inactive text flushes and chat events**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, in `_queueAssistantText`, before branching on `_chatIsActive(chat)`, add:

```dart
    _chatPerformanceProbe.recordChatEvent(
      chatId: chat.id,
      active: _chatIsActive(chat),
      eventType: 'text',
    );
```

In `_flushPendingAssistantText`, replace the existing `recordStreamTextFlush` call with:

```dart
        final target = activeEntries.last.key;
        _chatPerformanceProbe.recordStreamTextFlush(
          _chatPerformanceSnapshotFor(target),
          active: true,
          chatId: target.id,
        );
```

In `_appendInactiveAssistantText` call sites, do not notify active conversation. The current code already avoids `_notifyActiveConversationChanged()` for inactive entries; preserve that behavior.

- [ ] **Step 5: Record non-text event classification**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, at the top of `_applyEventToChat` after the text special case is handled or before it returns for non-text, record:

```dart
    _chatPerformanceProbe.recordChatEvent(
      chatId: chat.id,
      active: _chatIsActive(chat),
      eventType: event.type,
    );
```

For the text branch, keep the recording in `_queueAssistantText` to avoid double-counting text.

- [ ] **Step 6: Run focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/chat_update_classification_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit stream diagnostics wiring**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: record chat stream performance paths"
```

## Task 4: Reduce unnecessary summary notifications for inactive events

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_update_classification_test.dart`

- [ ] **Step 1: Add a focused summary-change test**

Append to `clients/flutter/tastecode_ui/test/chat_update_classification_test.dart`:

```dart
  group('summary notification decisions', () {
    test('heartbeat with unchanged summary does not require global summary update', () {
      const before = ChatSummarySignal(
        preview: 'Working',
        status: 'running',
        running: true,
        waiting: false,
        toolCount: 0,
      );
      const after = ChatSummarySignal(
        preview: 'Working',
        status: 'running',
        running: true,
        waiting: false,
        toolCount: 0,
      );

      final changed = chatSummaryChanged(before, after);
      expect(changed, isFalse);
      expect(
        classifyChatUpdate(
          active: false,
          eventType: 'heartbeat',
          summaryChanged: changed,
        ),
        ChatUpdateClass.inactiveChat,
      );
    });
  });
```

- [ ] **Step 2: Run classification tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_update_classification_test.dart
```

Expected: PASS after Task 2.

- [ ] **Step 3: Add summary signal helper in event extension**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, add this private helper near `_summaryForChat`:

```dart
  ChatSummarySignal _summarySignal(ConversationSummary summary) {
    return ChatSummarySignal(
      preview: summary.preview,
      status: summary.status,
      running: summary.running,
      waiting: summary.waiting,
      toolCount: summary.toolCount,
    );
  }
```

- [ ] **Step 4: Gate inactive summary notifications**

In `_applyInactiveEventToSummary`, capture the starting signal after `summary` is initialized:

```dart
    final beforeSignal = _summarySignal(summary);
```

Before the final `_conversationStore.upsertSummary(summary); _notifyConversationSummariesChanged();`, compute:

```dart
    final afterSignal = _summarySignal(summary);
    final updateClass = classifyChatUpdate(
      active: false,
      eventType: event.type,
      summaryChanged: chatSummaryChanged(beforeSignal, afterSignal),
    );
    _conversationStore.upsertSummary(summary);
    if (updateClass == ChatUpdateClass.globalSummary ||
        updateClass == ChatUpdateClass.terminal) {
      _notifyConversationSummariesChanged();
    }
```

Remove the unconditional `_notifyConversationSummariesChanged();` that immediately followed `upsertSummary`.

- [ ] **Step 5: Preserve terminal diff refresh behavior**

Keep the existing block:

```dart
    if ((event.type == 'done' || event.type == 'error') &&
        _eventShouldRefreshDiff(event)) {
      _scheduleAutoDiffRefresh();
    }
```

Do not move it inside the summary notification condition.

- [ ] **Step 6: Run focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_update_classification_test.dart test/widget_test.dart
```

Expected: PASS. If a widget test fails because heartbeat summary rebuilds disappeared, update `_applyInactiveEventToSummary` so `done`, `error`, `queued`, `start`, `ask`, `tool`, and status text changes still notify while unchanged `heartbeat` events do not.

- [ ] **Step 7: Commit summary notification gating**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/test/chat_update_classification_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "perf: gate inactive chat summary notifications"
```

## Task 5: Instrument history hydration and large-history switching

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Add retained text helper test**

Append to `ChatPerformanceSnapshot` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
    test('fromChat retained text scales with hydrated history messages', () {
      final chat = ChatConversation(id: 'history-chat', title: 'History');
      for (var i = 0; i < 5; i += 1) {
        chat.messages.add(ChatMessage.user('user-$i'));
        chat.messages.add(ChatMessage.assistant('assistant-$i'));
      }

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        visibleMessageCountEstimate: chat.messages.length,
      );

      expect(snapshot.messageCount, 10);
      expect(snapshot.visibleMessageCountEstimate, 10);
      expect(snapshot.totalRetainedTextChars, greaterThan(0));
    });
```

- [ ] **Step 2: Run diagnostics test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS after Task 1.

- [ ] **Step 3: Instrument `_hydrateProjectChat`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, inside `_hydrateProjectChat`, add before the `try`:

```dart
    final hydrationStartedAt = DateTime.now();
```

After `detail` is created and before or after applying it to state, compute:

```dart
      final hydratedChat = detail.chat;
      final retainedTextChars = hydratedChat.messages.fold<int>(
        0,
        (total, message) => total + message.text.length,
      );
      _chatPerformanceProbe.recordHistoryHydration(
        chatId: chatId,
        messageCount: hydratedChat.messages.length,
        retainedTextChars: retainedTextChars,
        duration: DateTime.now().difference(hydrationStartedAt),
      );
```

Use the existing `detail.chat` variable from `final detail = ConversationDetail.fromProjectConversation(...)`; do not introduce a second hydrated chat variable.

- [ ] **Step 4: Instrument cached history open**

In `_openProjectHistory`, when `cached != null`, before returning from the cached path, add:

```dart
        final retainedTextChars = cached.messages.fold<int>(
          0,
          (total, message) => total + message.text.length,
        );
        _chatPerformanceProbe.recordHistoryHydration(
          chatId: chatId,
          messageCount: cached.messages.length,
          retainedTextChars: retainedTextChars,
          duration: Duration.zero,
        );
```

This records switch pressure without claiming network hydration time.

- [ ] **Step 5: Run widget and diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit hydration instrumentation**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: measure chat history hydration pressure"
```

## Task 6: Instrument sidebar and right-panel build pressure

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart` or the home file where `_ProjectSidebar` and `_RightSidebarTabStrip` are constructed
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Confirm diagnostics counter tests from Task 1 cover panel builds**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --name "panel pressure"
```

Expected: PASS for the Task 1 counter test. If the exact test name was changed during implementation, run `flutter test test/chat_performance_diagnostics_test.dart` and confirm the `recordSidebarBuild` and `recordRightPanelBuild` assertions pass.

- [ ] **Step 2: Add optional probe to `_ProjectSidebar`**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`, add constructor parameter:

```dart
    this.performanceProbe,
```

Add field:

```dart
  final ChatPerformanceProbe? performanceProbe;
```

At the top of `build`, after `query` is computed or before filtering, add:

```dart
    final historyCount = historyByWorkspace.values.fold<int>(
      standaloneChats.length,
      (total, items) => total + items.length,
    );
    performanceProbe?.recordSidebarBuild(
      projectCount: projects.length,
      historyCount: historyCount,
    );
```

- [ ] **Step 3: Pass the probe from home**

Find `_ProjectSidebar(` construction in the home shell/content files and pass:

```dart
        performanceProbe: _chatPerformanceProbe,
```

Search with `rg -n "_ProjectSidebar\(" clients/flutter/tastecode_ui/lib/src` and pass the probe at every result.

- [ ] **Step 4: Add optional probe to right sidebar tab strip**

In `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`, add to `_RightSidebarTabStrip<T>` constructor:

```dart
    this.performanceProbe,
    this.selectedModeLabel = '',
```

Add fields:

```dart
  final ChatPerformanceProbe? performanceProbe;
  final String selectedModeLabel;
```

At the top of `build`, after `visibleTabs` is computed, add:

```dart
    performanceProbe?.recordRightPanelBuild(
      tabCount: visibleTabs.length,
      selectedMode: selectedModeLabel,
    );
```

- [ ] **Step 5: Pass the right-panel probe from callers**

Find `_RightSidebarTabStrip(` construction and pass:

```dart
        performanceProbe: _chatPerformanceProbe,
        selectedModeLabel: _rightPanelMode.name,
```

Search with `rg -n "_RightSidebarTabStrip" clients/flutter/tastecode_ui/lib/src`; pass `selectedModeLabel: _rightPanelMode.toString()` at the call site that owns the current right-panel mode value.

- [ ] **Step 6: Run widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit panel instrumentation**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: measure sidebar and right panel rebuilds"
```

Before committing, run `git -C /Users/dev/autobytaste/taste-code status --short clients/flutter/tastecode_ui/lib/src/components/sidebar.dart clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart clients/flutter/tastecode_ui/lib/src/app` and add only the files shown as modified.

## Task 7: Add conservative markdown pressure helpers and cache keys

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
- Test: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Write failing helper tests**

Append to `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`:

```dart
  test('markdown pressure helpers count blocks and cache keys change with text', () {
    const first = 'Intro\n\n```mermaid\ngraph TD; A-->B;\n```\n\nTail';
    const second = 'Intro changed\n\n```mermaid\ngraph TD; A-->B;\n```\n\nTail';

    expect(assistantMarkdownBlockCountEstimate(first), 3);
    expect(assistantMarkdownPressureCacheKey(first), isNotEmpty);
    expect(
      assistantMarkdownPressureCacheKey(first),
      isNot(assistantMarkdownPressureCacheKey(second)),
    );
  });
```

- [ ] **Step 2: Run reveal tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --name "markdown pressure helpers"
```

Expected: FAIL because helper functions do not exist.

- [ ] **Step 3: Implement helper functions**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`, add top-level helpers near the markdown block helpers:

```dart
int assistantMarkdownBlockCountEstimate(String text) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return 0;
  }
  if (!_markdownContainsMermaidFence(trimmed)) {
    return 1;
  }
  final blocks = _splitMarkdownArtifactBlocks(trimmed);
  return blocks.isEmpty ? 1 : blocks.length;
}

String assistantMarkdownPressureCacheKey(String text) {
  return '${text.length}:${text.hashCode}';
}
```

Do not store rendered widgets in this task. The key gives a safe invalidation primitive for later caching without risking stale UI.

- [ ] **Step 4: Record markdown pressure in `_AssistantMarkdownContent.build`**

Do not thread `ChatPerformanceProbe` through markdown widgets in this task. Replace local block-count calculations in tests and future callers with `assistantMarkdownBlockCountEstimate(text)` only. Preserve visible rendering.

- [ ] **Step 5: Run reveal tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit markdown helpers**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add assistant markdown pressure helpers"
```

## Task 8: Preserve active conversation rendering coverage

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a long markdown rendering harness test**

Append to `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`:

```dart
  testWidgets('long assistant markdown renders without changing visible text',
      (tester) async {
    final longMarkdown = StringBuffer()
      ..writeln('## Long response')
      ..writeln()
      ..writeln('- item 0');
    for (var i = 1; i <= 120; i += 1) {
      longMarkdown.writeln('- item $i');
    }

    await tester.pumpWidget(
      MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: longMarkdown.toString(),
            selectable: true,
          ),
        ),
      ),
    );
    await tester.pump();

    expect(find.text('Long response'), findsOneWidget);
    expect(find.text('item 0'), findsOneWidget);
    expect(find.text('item 120'), findsOneWidget);
  });
```

- [ ] **Step 2: Add a pure two-chat model test to widget_test.dart**

Append near existing `ChatConversation` tests in `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
  test('inactive chat text updates do not mutate active chat text', () {
    final active = ChatConversation(id: 'active', title: 'Active');
    final inactive = ChatConversation(id: 'inactive', title: 'Inactive');
    final activeAssistant = ChatMessage.assistant('active chat output');
    final inactiveAssistant = ChatMessage.assistant('');
    active.messages.add(activeAssistant);
    active.activeAssistant = activeAssistant;
    inactive.messages.add(inactiveAssistant);
    inactive.activeAssistant = inactiveAssistant;

    inactive.activeAssistant!.appendText('inactive chat output');

    expect(active.activeAssistant!.text, 'active chat output');
    expect(inactive.activeAssistant!.text, 'inactive chat output');
    expect(
      classifyChatUpdate(
        active: false,
        eventType: 'text',
        summaryChanged: false,
      ),
      ChatUpdateClass.inactiveChat,
    );
  });
```

- [ ] **Step 3: Run the new tests by name**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --name "long assistant markdown"
```

Expected: PASS.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "inactive chat text updates"
```

Expected: PASS.

- [ ] **Step 4: Run the full affected widget files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit rendering coverage**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover long assistant rendering paths"
```

## Task 9: Run full Flutter verification and document manual profiling

**Files:**
- Create: `docs/superpowers/manual-tests/2026-05-15-tastecode-ui-long-task-performance.md`

- [ ] **Step 1: Run focused Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/chat_update_classification_test.dart test/assistant_blurry_reveal_test.dart test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 2: Create manual profiling checklist**

Create `docs/superpowers/manual-tests/2026-05-15-tastecode-ui-long-task-performance.md` with:

```markdown
# TasteCode UI Long-Task Performance Manual Profiling

Date: 2026-05-15

## Preconditions

- Run the Flutter UI in desktop mode.
- Enable chat performance diagnostics using the existing diagnostics flag or environment toggle used by `chatPerformanceDiagnosticsEnabled`.
- Start from a clean app launch.

## Scenario 1: One long-running task

1. Start one workspace chat.
2. Submit a prompt that streams for at least 30 minutes.
3. Every 5 minutes, record:
   - home builds;
   - conversation surface builds;
   - message builds;
   - stream text flushes;
   - scroll requests and throttled scroll requests;
   - retained text chars.
4. Pass condition: the composer, sidebar, and scroll interaction remain responsive while output continues to appear.

## Scenario 2: Two concurrent sessions

1. Start one long-running workspace chat.
2. Start a second chat in another workspace or standalone scope.
3. Keep the first chat visible while the second streams.
4. Record active and inactive chat event counts.
5. Pass condition: inactive chat events do not cause visible freezes in the active conversation.

## Scenario 3: Large chat history

1. Open a project with a large chat history.
2. Switch between cached and uncached histories.
3. Record hydration duration, message count, retained text chars, and first visible render behavior.
4. Pass condition: switching does not produce obvious multi-second freezes.

## Scenario 4: Remaining CPU source

Use the diagnostics output to classify remaining pressure as one of:

- Flutter rendering/message rebuilds;
- markdown parsing/rendering;
- sidebar/history rebuilds;
- right-panel/diff refreshes;
- Go runtime/session work outside Flutter.
```

- [ ] **Step 3: Run static analysis**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only pre-existing warnings unrelated to files changed in this plan. If new warnings appear in changed files, fix them before continuing.

- [ ] **Step 4: Commit manual profiling doc**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add docs/superpowers/manual-tests/2026-05-15-tastecode-ui-long-task-performance.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: add tastecode ui performance profiling checklist"
```

## Task 10: Final review and integration check

**Files:**
- No planned source changes unless review finds an issue.

- [ ] **Step 1: Review changed files**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat origin/codex/go..HEAD
```

Expected: includes diagnostics, classification helper, Flutter app wiring, tests, and manual profiling docs.

- [ ] **Step 2: Run final focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/chat_update_classification_test.dart test/assistant_blurry_reveal_test.dart test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 3: Check for placeholders in plan-created docs**

Run:

```bash
rg -n "TBD|TODO|FIXME|PLACEHOLDER|implement later" /Users/dev/autobytaste/taste-code/docs/superpowers/plans/2026-05-15-tastecode-ui-long-task-performance.md /Users/dev/autobytaste/taste-code/docs/superpowers/manual-tests/2026-05-15-tastecode-ui-long-task-performance.md
```

Expected: no output.

- [ ] **Step 4: Final commit if review fixes were needed**

If Step 1 or Step 2 required fixes, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui /Users/dev/autobytaste/taste-code/docs/superpowers
git -C /Users/dev/autobytaste/taste-code commit -m "fix: polish tastecode ui performance instrumentation"
```

If no fixes were needed, do not create an empty commit.
