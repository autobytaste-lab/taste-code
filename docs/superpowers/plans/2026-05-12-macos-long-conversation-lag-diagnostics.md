# macOS Long Conversation Lag Diagnostics Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add diagnostic-only instrumentation that helps explain macOS Flutter app slowdown after 50–100 mostly plain-text chat messages without changing chat behavior or logging message content.

**Architecture:** Add a small pure-Dart chat performance diagnostics unit under `lib/src/data`, export it through the existing `tastecode_ui.dart` barrel, then wire a single `_chatPerformanceProbe` into the existing chat state and build call sites. The probe records cheap aggregate snapshots and throttled counters only when diagnostics are enabled.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode Flutter UI parts-based library, `debugPrint`, `kDebugMode`, `kProfileMode`.

---

## File structure

- Create `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
  - Owns `ChatPerformanceSnapshot`, `ChatPerformanceProbe`, and helper functions for safe aggregate counting.
  - Imports `package:flutter/foundation.dart` and `runtime_models.dart` only.
  - Contains no UI widgets and no message-content logging.
- Modify `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
  - Import/export the new diagnostics file so tests can import it via `package:tastecode_ui/main.dart` and app parts can use the symbols.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Add `_chatPerformanceProbe` to `_TasteCodeHomeState`.
  - Record home builds and pass the probe to the conversation surface.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
  - Record active conversation revision notifications.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
  - Record stream flushes, snapshots, and scroll-to-bottom requests.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Accept an optional `ChatPerformanceProbe` and record conversation surface/list events.
- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
  - Accept an optional `ChatPerformanceProbe` and record message row builds.
- Create `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - Pure unit tests for snapshot aggregation, privacy-safe logs, counters, disabled behavior, and throttling.

Keep existing unrelated modified files untouched unless the plan explicitly names them.

---

### Task 1: Add pure diagnostic snapshot and probe types

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing tests for snapshot aggregation and privacy-safe formatting**

Create `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart` with this content:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('ChatPerformanceSnapshot', () {
    test('fromChat counts messages and retained text without content', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Private title')
        ..busy = true
        ..queuedInputs = [
          QueuedChatInput(
            id: 1,
            input: 'secret queued input',
            displayText: 'secret queued display',
            attachments: const [],
          ),
        ];
      chat.messages.add(ChatMessage.user('secret user prompt'));
      final assistant = ChatMessage.assistant('secret assistant response');
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        pendingStreamTextChars: 7,
        hydratedConversationCount: 2,
        cachedSummaryCount: 5,
      );

      expect(snapshot.activeChatId, 'chat-1');
      expect(snapshot.messageCount, 2);
      expect(snapshot.userMessageCount, 1);
      expect(snapshot.assistantMessageCount, 1);
      expect(
        snapshot.totalRetainedTextChars,
        'secret user prompt'.length + 'secret assistant response'.length,
      );
      expect(snapshot.activeAssistantTextChars, 'secret assistant response'.length);
      expect(snapshot.queuedInputCount, 1);
      expect(snapshot.busy, isTrue);
      expect(snapshot.pendingStreamTextChars, 7);
      expect(snapshot.hydratedConversationCount, 2);
      expect(snapshot.cachedSummaryCount, 5);

      final logLine = snapshot.toLogFields().toString();
      expect(logLine, isNot(contains('secret')));
      expect(logLine, contains('totalRetainedTextChars'));
    });

    test('empty creates a zero-count snapshot', () {
      const snapshot = ChatPerformanceSnapshot.empty(
        activeChatId: 'empty-chat',
        hydratedConversationCount: 0,
        cachedSummaryCount: 1,
      );

      expect(snapshot.activeChatId, 'empty-chat');
      expect(snapshot.messageCount, 0);
      expect(snapshot.userMessageCount, 0);
      expect(snapshot.assistantMessageCount, 0);
      expect(snapshot.totalRetainedTextChars, 0);
      expect(snapshot.activeAssistantTextChars, 0);
      expect(snapshot.queuedInputCount, 0);
      expect(snapshot.busy, isFalse);
      expect(snapshot.pendingStreamTextChars, 0);
      expect(snapshot.cachedSummaryCount, 1);
    });
  });

  group('ChatPerformanceProbe', () {
    test('disabled probe ignores counters and snapshots', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: false,
        logSink: logs.add,
      );

      probe.recordHomeBuild();
      probe.recordConversationSurfaceBuild(messageCount: 3);
      probe.recordMessageBuild(role: MessageRole.user, index: 0, visible: true);
      probe.recordActiveConversationRevision();
      probe.recordStreamTextFlush(
        ChatPerformanceSnapshot.empty(activeChatId: 'chat-1'),
      );
      probe.recordScrollToBottom(immediate: true, scheduledAlready: false);
      probe.emitCheckpoint(
        'manual',
        ChatPerformanceSnapshot.empty(activeChatId: 'chat-1'),
      );

      expect(probe.counters.homeBuilds, 0);
      expect(probe.counters.conversationSurfaceBuilds, 0);
      expect(probe.counters.messageBuilds, 0);
      expect(probe.lastSnapshot, isNull);
      expect(logs, isEmpty);
    });

    test('enabled probe counts events and emits throttled logs', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 2,
      );
      final snapshot = ChatPerformanceSnapshot.empty(activeChatId: 'chat-1');

      probe.recordHomeBuild();
      probe.recordConversationSurfaceBuild(messageCount: 4);
      probe.recordMessageBuild(role: MessageRole.assistant, index: 1, visible: true);
      probe.recordActiveConversationRevision();
      probe.recordStreamTextFlush(snapshot);
      probe.recordScrollToBottom(immediate: false, scheduledAlready: false);
      probe.recordScrollToBottom(immediate: true, scheduledAlready: true);
      probe.emitCheckpoint('manual', snapshot);

      expect(probe.counters.homeBuilds, 1);
      expect(probe.counters.conversationSurfaceBuilds, 1);
      expect(probe.counters.messageBuilds, 1);
      expect(probe.counters.activeConversationRevisions, 1);
      expect(probe.counters.streamTextFlushes, 1);
      expect(probe.counters.scrollToBottomRequests, 2);
      expect(probe.counters.skippedScrollToBottomRequests, 1);
      expect(probe.lastSnapshot, snapshot);
      expect(logs.length, 2);
      expect(logs.join('\n'), contains('scrollToBottom'));
      expect(logs.join('\n'), contains('checkpoint:manual'));
    });
  });
}
```

- [ ] **Step 2: Run the new test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: FAIL with errors like `Undefined name 'ChatPerformanceSnapshot'` and `The function 'ChatPerformanceProbe' isn't defined`.

- [ ] **Step 3: Implement the diagnostics types**

Create `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart` with this content:

```dart
import 'package:flutter/foundation.dart';

import 'runtime_models.dart';

@immutable
class ChatPerformanceSnapshot {
  const ChatPerformanceSnapshot({
    required this.activeChatId,
    required this.messageCount,
    required this.userMessageCount,
    required this.assistantMessageCount,
    required this.totalRetainedTextChars,
    required this.activeAssistantTextChars,
    required this.queuedInputCount,
    required this.busy,
    required this.pendingStreamTextChars,
    required this.hydratedConversationCount,
    required this.cachedSummaryCount,
  });

  const ChatPerformanceSnapshot.empty({
    required this.activeChatId,
    this.hydratedConversationCount = 0,
    this.cachedSummaryCount = 0,
  })  : messageCount = 0,
        userMessageCount = 0,
        assistantMessageCount = 0,
        totalRetainedTextChars = 0,
        activeAssistantTextChars = 0,
        queuedInputCount = 0,
        busy = false,
        pendingStreamTextChars = 0;

  factory ChatPerformanceSnapshot.fromChat(
    ChatConversation chat, {
    int pendingStreamTextChars = 0,
    int hydratedConversationCount = 0,
    int cachedSummaryCount = 0,
  }) {
    var userMessages = 0;
    var assistantMessages = 0;
    var totalTextChars = 0;
    for (final message in chat.messages) {
      totalTextChars += message.text.length;
      switch (message.role) {
        case MessageRole.user:
          userMessages += 1;
          break;
        case MessageRole.assistant:
          assistantMessages += 1;
          break;
      }
    }
    return ChatPerformanceSnapshot(
      activeChatId: chat.id,
      messageCount: chat.messages.length,
      userMessageCount: userMessages,
      assistantMessageCount: assistantMessages,
      totalRetainedTextChars: totalTextChars,
      activeAssistantTextChars: chat.activeAssistant?.text.length ?? 0,
      queuedInputCount: chat.queuedInputs.length,
      busy: chat.busy,
      pendingStreamTextChars: pendingStreamTextChars,
      hydratedConversationCount: hydratedConversationCount,
      cachedSummaryCount: cachedSummaryCount,
    );
  }

  final String activeChatId;
  final int messageCount;
  final int userMessageCount;
  final int assistantMessageCount;
  final int totalRetainedTextChars;
  final int activeAssistantTextChars;
  final int queuedInputCount;
  final bool busy;
  final int pendingStreamTextChars;
  final int hydratedConversationCount;
  final int cachedSummaryCount;

  Map<String, Object> toLogFields() {
    return {
      'activeChatId': activeChatId,
      'messageCount': messageCount,
      'userMessageCount': userMessageCount,
      'assistantMessageCount': assistantMessageCount,
      'totalRetainedTextChars': totalRetainedTextChars,
      'activeAssistantTextChars': activeAssistantTextChars,
      'queuedInputCount': queuedInputCount,
      'busy': busy,
      'pendingStreamTextChars': pendingStreamTextChars,
      'hydratedConversationCount': hydratedConversationCount,
      'cachedSummaryCount': cachedSummaryCount,
    };
  }

  @override
  String toString() => toLogFields().toString();
}

@immutable
class ChatPerformanceCounters {
  const ChatPerformanceCounters({
    this.homeBuilds = 0,
    this.conversationSurfaceBuilds = 0,
    this.messageBuilds = 0,
    this.activeConversationRevisions = 0,
    this.streamTextFlushes = 0,
    this.scrollToBottomRequests = 0,
    this.skippedScrollToBottomRequests = 0,
  });

  final int homeBuilds;
  final int conversationSurfaceBuilds;
  final int messageBuilds;
  final int activeConversationRevisions;
  final int streamTextFlushes;
  final int scrollToBottomRequests;
  final int skippedScrollToBottomRequests;

  ChatPerformanceCounters copyWith({
    int? homeBuilds,
    int? conversationSurfaceBuilds,
    int? messageBuilds,
    int? activeConversationRevisions,
    int? streamTextFlushes,
    int? scrollToBottomRequests,
    int? skippedScrollToBottomRequests,
  }) {
    return ChatPerformanceCounters(
      homeBuilds: homeBuilds ?? this.homeBuilds,
      conversationSurfaceBuilds:
          conversationSurfaceBuilds ?? this.conversationSurfaceBuilds,
      messageBuilds: messageBuilds ?? this.messageBuilds,
      activeConversationRevisions:
          activeConversationRevisions ?? this.activeConversationRevisions,
      streamTextFlushes: streamTextFlushes ?? this.streamTextFlushes,
      scrollToBottomRequests:
          scrollToBottomRequests ?? this.scrollToBottomRequests,
      skippedScrollToBottomRequests:
          skippedScrollToBottomRequests ?? this.skippedScrollToBottomRequests,
    );
  }

  Map<String, int> toLogFields() {
    return {
      'homeBuilds': homeBuilds,
      'conversationSurfaceBuilds': conversationSurfaceBuilds,
      'messageBuilds': messageBuilds,
      'activeConversationRevisions': activeConversationRevisions,
      'streamTextFlushes': streamTextFlushes,
      'scrollToBottomRequests': scrollToBottomRequests,
      'skippedScrollToBottomRequests': skippedScrollToBottomRequests,
    };
  }
}

typedef ChatPerformanceLogSink = void Function(String message);

class ChatPerformanceProbe {
  ChatPerformanceProbe({
    bool? enabled,
    ChatPerformanceLogSink? logSink,
    this.logEvery = 50,
  })  : enabled = enabled ?? chatPerformanceDiagnosticsEnabled,
        _logSink = logSink ?? debugPrint;

  final bool enabled;
  final ChatPerformanceLogSink _logSink;
  final int logEvery;

  ChatPerformanceCounters counters = const ChatPerformanceCounters();
  ChatPerformanceSnapshot? lastSnapshot;

  void recordHomeBuild() {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(homeBuilds: counters.homeBuilds + 1);
    _logCounterIfDue('homeBuild', counters.homeBuilds);
  }

  void recordConversationSurfaceBuild({required int messageCount}) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      conversationSurfaceBuilds: counters.conversationSurfaceBuilds + 1,
    );
    _logCounterIfDue(
      'conversationSurfaceBuild messages=$messageCount',
      counters.conversationSurfaceBuilds,
    );
  }

  void recordMessageBuild({
    required MessageRole role,
    required int index,
    required bool visible,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(messageBuilds: counters.messageBuilds + 1);
    _logCounterIfDue(
      'messageBuild role=${role.name} index=$index visible=$visible',
      counters.messageBuilds,
    );
  }

  void recordActiveConversationRevision() {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      activeConversationRevisions: counters.activeConversationRevisions + 1,
    );
    _logCounterIfDue(
      'activeConversationRevision',
      counters.activeConversationRevisions,
    );
  }

  void recordStreamTextFlush(ChatPerformanceSnapshot snapshot) {
    if (!enabled) {
      return;
    }
    lastSnapshot = snapshot;
    counters = counters.copyWith(streamTextFlushes: counters.streamTextFlushes + 1);
    _logCounterIfDue('streamTextFlush snapshot=${snapshot.toLogFields()}',
        counters.streamTextFlushes);
  }

  void recordScrollToBottom({
    required bool immediate,
    required bool scheduledAlready,
  }) {
    if (!enabled) {
      return;
    }
    counters = counters.copyWith(
      scrollToBottomRequests: counters.scrollToBottomRequests + 1,
      skippedScrollToBottomRequests: scheduledAlready
          ? counters.skippedScrollToBottomRequests + 1
          : counters.skippedScrollToBottomRequests,
    );
    _logCounterIfDue(
      'scrollToBottom immediate=$immediate scheduledAlready=$scheduledAlready',
      counters.scrollToBottomRequests,
    );
  }

  void emitCheckpoint(String label, ChatPerformanceSnapshot snapshot) {
    if (!enabled) {
      return;
    }
    lastSnapshot = snapshot;
    _log('checkpoint:$label snapshot=${snapshot.toLogFields()} '
        'counters=${counters.toLogFields()}');
  }

  void _logCounterIfDue(String event, int count) {
    final interval = logEvery <= 0 ? 1 : logEvery;
    if (count == 1 || count % interval == 0) {
      _log('$event count=$count counters=${counters.toLogFields()}');
    }
  }

  void _log(String message) {
    _logSink('[chat_perf] $message');
  }
}

bool get chatPerformanceDiagnosticsEnabled => kDebugMode || kProfileMode;
```

- [ ] **Step 4: Export diagnostics from the app barrel**

Modify `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` by adding this import with the other data imports:

```dart
import 'data/chat_performance_diagnostics.dart';
```

Add this export with the other data exports:

```dart
export 'data/chat_performance_diagnostics.dart';
```

- [ ] **Step 5: Run the new tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit Task 1**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: add chat performance diagnostics probe"
```

Expected: commit succeeds and includes only these three files.

---

### Task 2: Add store-level aggregate counts for snapshots

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing tests for `ConversationStore` aggregate counts**

Append this group inside `main()` in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
  group('ConversationStore diagnostics', () {
    test('reports cached summary and hydrated detail counts', () {
      final store = ConversationStore();
      final active = ChatConversation(id: 'active', title: 'Active');
      final inactive = ChatConversation(id: 'inactive', title: 'Inactive');

      store.activateHydrated(active);
      store.cacheHydratedDetail(ConversationDetail(chat: inactive));

      expect(store.cachedSummaryCount, 2);
      expect(store.hydratedDetailCount, 2);

      store.compact('inactive');

      expect(store.cachedSummaryCount, 2);
      expect(store.hydratedDetailCount, 1);
    });
  });
```

- [ ] **Step 2: Run the test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: FAIL with missing getters `cachedSummaryCount` and `hydratedDetailCount`.

- [ ] **Step 3: Add diagnostic getters to `ConversationStore`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, inside `class ConversationStore` after `String activeChatId = '';`, add:

```dart
  int get cachedSummaryCount => summaries.length;

  int get hydratedDetailCount => _details.length;
```

The block should look like:

```dart
  final summaries = <String, ConversationSummary>{};
  final _details = <String, ConversationDetail>{};
  String activeChatId = '';

  int get cachedSummaryCount => summaries.length;

  int get hydratedDetailCount => _details.length;

  ConversationDetail? detailFor(String chatId) => _details[chatId];
```

- [ ] **Step 4: Run the diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit Task 2**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: expose conversation store diagnostic counts"
```

Expected: commit succeeds and includes only `runtime_models.dart` and the diagnostics test file.

---

### Task 3: Wire the probe into home state, stream flushes, and scroll requests

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write a focused test for snapshot creation with store counts**

Append this test inside the `ChatPerformanceSnapshot` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
    test('fromChat carries store-level aggregate counts', () {
      final chat = ChatConversation(id: 'chat-store', title: 'Store');
      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        hydratedConversationCount: 3,
        cachedSummaryCount: 8,
      );

      expect(snapshot.hydratedConversationCount, 3);
      expect(snapshot.cachedSummaryCount, 8);
      expect(snapshot.toLogFields()['hydratedConversationCount'], 3);
      expect(snapshot.toLogFields()['cachedSummaryCount'], 8);
    });
```

- [ ] **Step 2: Run the focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS. This guards the snapshot behavior before wiring UI call sites.

- [ ] **Step 3: Add the probe field and snapshot helper to `_TasteCodeHomeState`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, inside `_TasteCodeHomeState` near the existing revision notifiers:

```dart
  final _conversationSummariesRevision = ValueNotifier<int>(0);
  final _activeConversationRevision = ValueNotifier<int>(0);
  late final ChatPerformanceProbe _chatPerformanceProbe;
```

In `initState()`, after `_conversationStore = ConversationStore(...);`, add:

```dart
    _chatPerformanceProbe = ChatPerformanceProbe();
```

At the top of `Widget build(BuildContext context)`, add:

```dart
    _chatPerformanceProbe.recordHomeBuild();
```

Add this helper method inside `_TasteCodeHomeState` before `build`:

```dart
  ChatPerformanceSnapshot _chatPerformanceSnapshotFor(ChatConversation chat) {
    final pendingText = _pendingAssistantText[chat.id]?.length ?? 0;
    return ChatPerformanceSnapshot.fromChat(
      chat,
      pendingStreamTextChars: pendingText,
      hydratedConversationCount: _conversationStore.hydratedDetailCount,
      cachedSummaryCount: _conversationStore.cachedSummaryCount,
    );
  }
```

- [ ] **Step 4: Record active conversation revisions**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`, update `_notifyActiveConversationChanged()` from:

```dart
    _activeConversationRevision.value += 1;
```

to:

```dart
    _chatPerformanceProbe.recordActiveConversationRevision();
    _activeConversationRevision.value += 1;
```

- [ ] **Step 5: Record stream flush snapshots**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, in `_flushPendingAssistantText`, after the loop that appends active text and before `_notifyActiveConversationChanged();`, change:

```dart
      for (final entry in activeEntries) {
        _applyActiveAssistantTextToSummary(entry.key, entry.value);
      }
      _notifyActiveConversationChanged();
```

to:

```dart
      for (final entry in activeEntries) {
        _applyActiveAssistantTextToSummary(entry.key, entry.value);
      }
      if (activeEntries.isNotEmpty) {
        _chatPerformanceProbe.recordStreamTextFlush(
          _chatPerformanceSnapshotFor(activeEntries.last.key),
        );
      }
      _notifyActiveConversationChanged();
```

This records aggregate sizes after the text has been appended and before the revision notifies the UI.

- [ ] **Step 6: Record scroll-to-bottom requests**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, update `_scrollToBottom` from:

```dart
  void _scrollToBottom({bool immediate = false}) {
    if (_scrollToBottomScheduled) {
      return;
    }
    _scrollToBottomScheduled = true;
```

to:

```dart
  void _scrollToBottom({bool immediate = false}) {
    final scheduledAlready = _scrollToBottomScheduled;
    _chatPerformanceProbe.recordScrollToBottom(
      immediate: immediate,
      scheduledAlready: scheduledAlready,
    );
    if (scheduledAlready) {
      return;
    }
    _scrollToBottomScheduled = true;
```

- [ ] **Step 7: Run targeted tests and analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
flutter analyze
```

Expected: diagnostics tests PASS and analyzer reports no new errors from the changed files.

- [ ] **Step 8: Commit Task 3**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: record chat stream diagnostic counters"
```

Expected: commit succeeds. Do not include unrelated right panel, sidebar, or review panel files.

---

### Task 4: Wire build counters into conversation surface and message rows

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write a regression test for message build counter privacy**

Append this test inside the `ChatPerformanceProbe` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
    test('message build logs include role and index but not message text', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );

      probe.recordMessageBuild(
        role: MessageRole.user,
        index: 42,
        visible: true,
      );

      expect(probe.counters.messageBuilds, 1);
      expect(logs.single, contains('role=user'));
      expect(logs.single, contains('index=42'));
      expect(logs.single, isNot(contains('secret')));
    });
```

- [ ] **Step 2: Run the diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS. The test protects the intended privacy-safe shape before UI wiring.

- [ ] **Step 3: Pass the probe into `_TasteCodeConversationSurface`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`, add a nullable field to `_TasteCodeConversationSurface`:

```dart
    required this.turnChangeControlsForMessage,
    this.performanceProbe,
  });
```

Add the field declaration after `turnChangeControlsForMessage`:

```dart
  final ChatPerformanceProbe? performanceProbe;
```

At the beginning of `build`, before `final error = hydrationError;`, add:

```dart
    performanceProbe?.recordConversationSurfaceBuild(
      messageCount: messages.length,
    );
```

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, wherever `_TasteCodeConversationSurface` is constructed by `_buildConversation()` or its helper, pass:

```dart
      performanceProbe: _chatPerformanceProbe,
```

If `_buildConversation()` is in another part file, modify that construction site only. Do not pass the probe to unrelated widgets.

- [ ] **Step 4: Pass the probe into `_MessageView` and record row builds**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`, update `_MessageView` constructor to accept:

```dart
    this.performanceProbe,
```

Add this field:

```dart
  final ChatPerformanceProbe? performanceProbe;
```

At the top of `_MessageView.build`, after `final isUser = message.role == MessageRole.user;`, add:

```dart
    performanceProbe?.recordMessageBuild(
      role: message.role,
      index: 0,
      visible: true,
    );
```

Then improve the index by updating `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart` at the `_MessageView(` call site to pass the actual list index if the `recordMessageBuild` signature has been extended, or keep `index: 0` if avoiding a larger widget API change. Preferred exact change: extend `_MessageView` with `required this.messageIndex`, add `final int messageIndex;`, pass `messageIndex: index`, and record `index: messageIndex`.

Use this final `_MessageView` construction shape:

```dart
                        _MessageView(
                          message: message,
                          messageIndex: index,
                          performanceProbe: performanceProbe,
                          onAnswerAsk: onAnswerAsk,
                          onStopTurn: onStopTurn,
                          workspacePath: workspacePath,
                          runtimeBaseUrl: runtimeBaseUrl,
```

Use this final field block in `_MessageView`:

```dart
  final ChatMessage message;
  final int messageIndex;
  final ChatPerformanceProbe? performanceProbe;
```

Use this final build instrumentation:

```dart
    performanceProbe?.recordMessageBuild(
      role: message.role,
      index: messageIndex,
      visible: true,
    );
```

- [ ] **Step 5: Run targeted tests and analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
flutter analyze
```

Expected: diagnostics tests PASS and analyzer reports no new errors from the changed files.

- [ ] **Step 6: Commit Task 4**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: record chat rebuild diagnostic counters"
```

Expected: commit succeeds and includes only the listed files.

---

### Task 5: Add a diagnostic runbook and final verification

**Files:**
- Create: `docs/superpowers/reports/2026-05-12-macos-long-conversation-lag-diagnostic-runbook.md`
- Test: no new automated test file; run existing targeted tests and analyzer.

- [ ] **Step 1: Create the diagnostic runbook**

Create `docs/superpowers/reports/2026-05-12-macos-long-conversation-lag-diagnostic-runbook.md` with this content:

```markdown
# macOS Long Conversation Lag Diagnostic Runbook

Date: 2026-05-12
Related design: `docs/superpowers/specs/2026-05-12-macos-long-conversation-lag-diagnostics-design.md`

## Purpose

Use this runbook to collect evidence for macOS Flutter app slowdown after 50–100 mostly plain-text chat messages. The diagnostic probe logs aggregate counts and sizes only. It does not log prompt or assistant text.

## Setup

1. Start the Flutter macOS app in debug or profile mode:

   ```bash
   cd clients/flutter/tastecode_ui
   flutter run -d macos --profile
   ```

   If profile mode is not convenient, use:

   ```bash
   cd clients/flutter/tastecode_ui
   flutter run -d macos
   ```

2. Open Flutter DevTools from the URL printed by Flutter.
3. Open the Memory and Performance views.
4. Keep the terminal visible to capture `[chat_perf]` log lines.

## Checkpoints

Capture data at these message counts:

- 0 messages
- 25 messages
- 50 messages
- 75 messages
- 100 messages

At each checkpoint record:

- DevTools memory usage
- idle frame behavior
- scroll frame behavior
- one short streaming response frame behavior
- recent `[chat_perf]` counters

## Tests

### Idle

Leave the long conversation visible with no turn running for 30 seconds. Record whether memory or frame time continues to drift.

### Scroll

Scroll from newest messages toward older messages and back. Record frame spikes and whether `[chat_perf]` message build counters rise quickly.

### Streaming

Send one short plain-text prompt. Record stream flush count, active conversation revisions, scroll requests, and frame spikes.

### Navigation

Switch away from the chat and back if history hydration is involved. Record whether memory drops, stays flat, or grows.

## Result template

```markdown
## Environment

- macOS:
- Flutter mode:
- Hardware:

## Conversation shape

| Messages | Retained text chars | Cached summaries | Hydrated details |
| --- | ---: | ---: | ---: |
| 0 | | | |
| 25 | | | |
| 50 | | | |
| 75 | | | |
| 100 | | | |

## Frame observations

| Test | Observation |
| --- | --- |
| Idle | |
| Scroll | |
| Streaming | |
| Navigation | |

## Probe counters

| Counter | Value / trend |
| --- | --- |
| homeBuilds | |
| conversationSurfaceBuilds | |
| messageBuilds | |
| activeConversationRevisions | |
| streamTextFlushes | |
| scrollToBottomRequests | |
| skippedScrollToBottomRequests | |

## Classification

- Most likely cause:
- Confidence:
- Evidence:
- Recommended next design target:
```
```

- [ ] **Step 2: Run final targeted verification**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
flutter analyze
```

Expected: tests PASS and analyzer reports no new errors from diagnostics changes.

- [ ] **Step 3: Inspect git diff for privacy and scope**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff -- \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart \
  /Users/dev/autobytaste/taste-code/docs/superpowers/reports/2026-05-12-macos-long-conversation-lag-diagnostic-runbook.md
```

Expected: diagnostics code logs counts, lengths, booleans, roles, and indexes only. It does not log message text, queued input text, prompt content, response content, transcript content, tool output, or artifact paths.

- [ ] **Step 4: Commit Task 5**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/docs/superpowers/reports/2026-05-12-macos-long-conversation-lag-diagnostic-runbook.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: add macos chat lag diagnostic runbook"
```

Expected: commit succeeds and includes only the runbook.

---

## Final verification before handoff

- [ ] Run diagnostics tests:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] Run analyzer:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new diagnostics errors from changed files.

- [ ] Check status:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: clean for files touched by this plan, except any unrelated pre-existing worktree modifications that were present before implementation.

- [ ] Summarize:

Report the commits created, test/analyzer results, and how to run the diagnostic session using the runbook.

---

## Self-review notes

Spec coverage:

- Aggregate snapshot fields are covered by Task 1 and Task 2.
- Debug/profile gated probe and privacy-safe logs are covered by Task 1 tests and implementation.
- Active revision, stream flush, scroll request, home build, conversation surface build, and message row build call sites are covered by Task 3 and Task 4.
- Measurement protocol and report format are covered by Task 5 runbook.
- No performance fixes, compaction, storage changes, or UX changes are included.

Placeholder scan: no `TBD`, `TODO`, `FIXME`, or unspecified implementation steps are intentionally left in this plan.

Type consistency:

- `ChatPerformanceSnapshot`, `ChatPerformanceCounters`, and `ChatPerformanceProbe` names are consistent across tests and tasks.
- `ConversationStore.cachedSummaryCount` and `ConversationStore.hydratedDetailCount` names are consistent across tests and snapshot wiring.
- Probe method signatures are consistent across tests and UI call sites.
