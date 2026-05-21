# Chat Stream Performance Stabilization Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stabilize long-running Flutter chat streams by detecting long-loop pressure earlier, using cheap latest-assistant rendering while streaming, coalescing non-critical UI work, and preserving immediate terminal correctness.

**Architecture:** Extend the existing `ChatPerformanceSnapshot`, `ChatPerformancePolicy`, and `ChatPerformanceGovernor` rather than replacing the timeline. Wire richer pressure estimates into `_TasteCodeHomeState`, use governor decisions in text flush and scroll paths, and verify that active stream-only changes stay localized to the conversation revision while terminal/progress events still update summaries.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui` part-file architecture, `ValueNotifier` conversation revisions, `Timer`-based stream text flushing.

---

## File Structure

- Modify `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
  - Owns pressure snapshot fields, pressure thresholds, governor event decisions, scroll action decisions, diagnostics counters, and privacy-safe log fields.
  - Add helpers for estimating visible message pressure and rich markdown pressure from a `ChatConversation`.
  - Add explicit progress coalescing behavior to governor decisions without content logging.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Owns `_chatPerformanceSnapshotFor` and policy evaluation wiring.
  - Pass actual visible/rich pressure estimates into `ChatPerformanceSnapshot.fromChat`.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
  - Owns active/inactive streaming text buffering, flush cadence, active revision notification, and stream scroll requests.
  - Use `ChatPerformanceGovernorDecision` for flush delay, terminal flush behavior, active-only notifications, and scroll action.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Owns non-text runtime event application.
  - Use event-kind classification for terminal and progress events so summary notifications occur only when the governor says they are needed.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Owns conversation surface rendering and `deferLatestAssistantRichContent` propagation.
  - Confirm cheap rendering applies only to latest unfinished assistant rows and completed rows stay rich.

- Modify `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - Unit tests for snapshot estimates, 30-50 assistant long-loop thresholds, governor summary notification decisions, terminal immediate flush, and scroll action.

- Modify `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`
  - Widget tests for cheap latest-assistant rendering during streaming and rich markdown restoration after completion.

- Modify or create `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`
  - Widget/unit tests for stream-only active update localization if existing harness supports it; otherwise keep this as focused unit tests against governor decisions and probe counters.

---

### Task 1: Add snapshot pressure estimates for long-loop conversations

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Modify: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing tests for automatic pressure estimates**

Add these tests inside the existing `group('ChatPerformanceSnapshot', () { ... })` in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
    test('fromChat estimates visible messages and rich markdown pressure', () {
      final chat = ChatConversation(id: 'chat-estimates', title: 'Private')
        ..busy = true;
      for (var i = 0; i < 36; i += 1) {
        chat.messages.add(ChatMessage.user('prompt $i'));
        final assistant = ChatMessage.assistant('''
## Heading $i

- item one
- item two

~~~dart
void main() {}
~~~
''');
        assistant.markTurnDone();
        chat.messages.add(assistant);
      }
      final active = ChatMessage.assistant('''
## Streaming

- live item
- another item

| A | B |
| - | - |
| 1 | 2 |
''', turnDone: false);
      chat.messages.add(active);
      chat.activeAssistant = active;

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        pendingStreamTextChars: 512,
        hydratedConversationCount: 2,
        cachedSummaryCount: 4,
      );

      expect(snapshot.messageCount, 73);
      expect(snapshot.visibleMessageCountEstimate, 40);
      expect(snapshot.markdownBlockCountEstimate, greaterThanOrEqualTo(37));
      expect(snapshot.toLogFields().toString(), isNot(contains('Streaming')));
      expect(snapshot.toLogFields().toString(), isNot(contains('item one')));
    });

    test('fromChat accepts explicit pressure estimates for widget callers', () {
      final chat = ChatConversation(id: 'chat-explicit', title: 'Private');
      chat.messages.add(ChatMessage.user('secret'));

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        visibleMessageCountEstimate: 12,
        markdownBlockCountEstimate: 9,
      );

      expect(snapshot.visibleMessageCountEstimate, 12);
      expect(snapshot.markdownBlockCountEstimate, 9);
      expect(snapshot.toLogFields().toString(), isNot(contains('secret')));
    });
```

- [ ] **Step 2: Run the new snapshot tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name 'fromChat estimates visible messages and rich markdown pressure'
```

Expected: FAIL because `ChatPerformanceSnapshot.fromChat` currently leaves estimates at `0` unless passed explicitly.

- [ ] **Step 3: Implement automatic pressure estimates**

In `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, update `ChatPerformanceSnapshot.fromChat` so explicit estimates still win, and automatic estimates are used when callers pass `0`.

Add these private helpers near `ChatPerformanceSnapshot`:

```dart
const int _chatPerformanceVisibleMessageEstimateLimit = 40;

int _estimateVisibleMessagePressure(ChatConversation chat) {
  if (chat.messages.isEmpty) {
    return 0;
  }
  return chat.messages.length < _chatPerformanceVisibleMessageEstimateLimit
      ? chat.messages.length
      : _chatPerformanceVisibleMessageEstimateLimit;
}

int _estimateMarkdownBlockPressure(ChatConversation chat) {
  var blocks = 0;
  for (final message in chat.messages) {
    if (message.role != MessageRole.assistant) {
      continue;
    }
    blocks += _estimateMarkdownBlocksForText(message.text);
    for (final element in message.displayElements) {
      if (element.kind == ConversationElementKind.text ||
          element.kind == ConversationElementKind.reasoning) {
        blocks += _estimateMarkdownBlocksForText(element.text);
      } else if (element.kind == ConversationElementKind.tool) {
        blocks += 1;
      }
    }
  }
  return blocks;
}

int _estimateMarkdownBlocksForText(String text) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return 0;
  }
  var blocks = 1;
  final lines = trimmed.split('\n');
  var inFence = false;
  for (final rawLine in lines) {
    final line = rawLine.trimLeft();
    if (line.startsWith('```')) {
      blocks += 1;
      inFence = !inFence;
      continue;
    }
    if (inFence) {
      continue;
    }
    if (line.startsWith('#') ||
        line.startsWith('- ') ||
        line.startsWith('* ') ||
        line.startsWith('>') ||
        line.startsWith('|') ||
        RegExp(r'^\d+[.)]\s').hasMatch(line)) {
      blocks += 1;
    }
  }
  return blocks;
}
```

Then change the return construction inside `fromChat`:

```dart
    final estimatedVisibleMessages = visibleMessageCountEstimate > 0
        ? visibleMessageCountEstimate
        : _estimateVisibleMessagePressure(chat);
    final estimatedMarkdownBlocks = markdownBlockCountEstimate > 0
        ? markdownBlockCountEstimate
        : _estimateMarkdownBlockPressure(chat);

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
      visibleMessageCountEstimate: estimatedVisibleMessages,
      markdownBlockCountEstimate: estimatedMarkdownBlocks,
    );
```

- [ ] **Step 4: Run snapshot tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name 'ChatPerformanceSnapshot'
```

Expected: PASS for all `ChatPerformanceSnapshot` tests.

- [ ] **Step 5: Commit Task 1**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "test: estimate chat render pressure"
```

---

### Task 2: Tune policy thresholds for 30-50 assistant streaming loops

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Modify: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing policy tests for 30-50 assistant turns**

Add these tests inside `group('ChatPerformancePolicy', () { ... })`:

```dart
    test('classifies 30-50 assistant streaming loops as high pressure', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-loop',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 18000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.streamingHighPressure);
      expect(decision.deferLatestAssistantRichContent, isTrue);
      expect(decision.relaxStreamFlushCadence, isTrue);
      expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
    });

    test('classifies 30-50 assistant completed loops as long conversation', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-loop-complete',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 0,
        queuedInputCount: 0,
        busy: false,
        pendingStreamTextChars: 0,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final decision = policy.evaluate(snapshot);

      expect(decision.pressure, ChatPerformancePressure.longConversation);
      expect(decision.deferLatestAssistantRichContent, isFalse);
      expect(decision.relaxStreamFlushCadence, isFalse);
    });
```

- [ ] **Step 2: Run policy tests and verify they fail before threshold tuning**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name 'classifies 30-50 assistant streaming loops as high pressure'
```

Expected: FAIL if current thresholds do not classify this scenario as `streamingHighPressure`.

- [ ] **Step 3: Tune `ChatPerformancePolicy` thresholds**

In `ChatPerformancePolicy` constructor defaults in `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, change the thresholds to detect long loop pressure earlier while preserving existing behavior:

```dart
  const ChatPerformancePolicy({
    this.longConversationMessageThreshold = 60,
    this.longConversationAssistantThreshold = 30,
    this.longConversationVisibleMessageThreshold = 36,
    this.longConversationTextThreshold = 180000,
    this.streamingAssistantTextThreshold = 16000,
    this.streamingPendingTextThreshold = 1024,
    this.markdownBlockThreshold = 32,
    this.hydratedConversationThreshold = 4,
    this.normalStreamFlushDelay = const Duration(milliseconds: 16),
    this.relaxedStreamFlushDelay = const Duration(milliseconds: 96),
  });

  final int longConversationMessageThreshold;
  final int longConversationAssistantThreshold;
  final int longConversationVisibleMessageThreshold;
  final int longConversationTextThreshold;
  final int streamingAssistantTextThreshold;
  final int streamingPendingTextThreshold;
  final int markdownBlockThreshold;
  final int hydratedConversationThreshold;
  final Duration normalStreamFlushDelay;
  final Duration relaxedStreamFlushDelay;
```

Then update the `longConversation` calculation:

```dart
    final longConversation =
        snapshot.messageCount >= longConversationMessageThreshold ||
            snapshot.assistantMessageCount >= longConversationAssistantThreshold ||
            snapshot.visibleMessageCountEstimate >=
                longConversationVisibleMessageThreshold ||
            snapshot.totalRetainedTextChars >= longConversationTextThreshold;
```

Keep `richStreamingPressure` requiring `snapshot.busy` exactly as it does now:

```dart
    final richStreamingPressure = snapshot.busy &&
        (longConversation ||
            snapshot.activeAssistantTextChars >=
                streamingAssistantTextThreshold ||
            snapshot.pendingStreamTextChars >= streamingPendingTextThreshold ||
            snapshot.markdownBlockCountEstimate >= markdownBlockThreshold);
```

- [ ] **Step 4: Run policy tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name 'ChatPerformancePolicy'
```

Expected: PASS for all `ChatPerformancePolicy` tests.

- [ ] **Step 5: Commit Task 2**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "feat: detect long chat streaming pressure"
```

---

### Task 3: Make governor decisions explicit for active stream-only, progress, and terminal events

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Modify: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing governor tests for progress coalescing and active stream-only notifications**

Add these tests inside `group('ChatPerformanceGovernor', () { ... })`:

```dart
    test('active stream-only text avoids summary notifications under pressure', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-active-stream-only',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 18000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: false,
      );

      expect(decision.notifyActiveConversation, isTrue);
      expect(decision.notifySummaries, isFalse);
      expect(decision.scrollAction, ChatPerformanceScrollAction.none);
      expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
    });

    test('high-pressure progress events coalesce summary work', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-progress',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 18000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      final toolDecision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.tool,
        chatActive: true,
        userNearBottom: true,
      );
      final heartbeatDecision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.heartbeat,
        chatActive: true,
        userNearBottom: true,
      );

      expect(toolDecision.notifyActiveConversation, isTrue);
      expect(toolDecision.notifySummaries, isFalse);
      expect(toolDecision.scrollAction, ChatPerformanceScrollAction.coalesce);
      expect(heartbeatDecision.notifyActiveConversation, isTrue);
      expect(heartbeatDecision.notifySummaries, isFalse);
    });

    test('ask and terminal events remain immediate under high pressure', () {
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-immediate',
        messageCount: 72,
        userMessageCount: 36,
        assistantMessageCount: 36,
        totalRetainedTextChars: 90000,
        activeAssistantTextChars: 18000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 40,
        markdownBlockCountEstimate: 36,
      );

      for (final eventKind in [
        ChatPerformanceEventKind.ask,
        ChatPerformanceEventKind.done,
        ChatPerformanceEventKind.error,
        ChatPerformanceEventKind.stopped,
      ]) {
        final decision = governor.evaluate(
          snapshot,
          eventKind: eventKind,
          chatActive: true,
          userNearBottom: true,
        );
        expect(decision.flushPendingTextNow, isTrue, reason: eventKind.name);
        expect(decision.streamFlushDelay, Duration.zero, reason: eventKind.name);
        expect(decision.notifyActiveConversation, isTrue, reason: eventKind.name);
        expect(decision.notifySummaries, isTrue, reason: eventKind.name);
        expect(decision.scrollAction, ChatPerformanceScrollAction.followNow,
            reason: eventKind.name);
      }
    });
```

- [ ] **Step 2: Run governor tests and verify progress test fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name 'ChatPerformanceGovernor'
```

Expected: FAIL for `high-pressure progress events coalesce summary work` because active tool events currently notify summaries immediately.

- [ ] **Step 3: Add explicit progress coalescing rules to `ChatPerformanceGovernor`**

In `ChatPerformanceGovernor.evaluate`, replace the current `notifySummaries` calculation with helpers:

```dart
    final terminal = _eventFlushesImmediately(eventKind);
    final progress = _eventIsProgress(eventKind);
    final highPressureProgress =
        chatActive && progress && policyDecision.relaxStreamFlushCadence;
    final notifyActive = chatActive;
    final notifySummaries = !chatActive ||
        terminal ||
        eventKind == ChatPerformanceEventKind.ask ||
        (progress && !highPressureProgress);
```

Add this helper beside `_eventFlushesImmediately`:

```dart
  bool _eventIsProgress(ChatPerformanceEventKind eventKind) {
    switch (eventKind) {
      case ChatPerformanceEventKind.tool:
      case ChatPerformanceEventKind.reasoning:
      case ChatPerformanceEventKind.compaction:
      case ChatPerformanceEventKind.heartbeat:
      case ChatPerformanceEventKind.other:
        return true;
      case ChatPerformanceEventKind.text:
      case ChatPerformanceEventKind.ask:
      case ChatPerformanceEventKind.done:
      case ChatPerformanceEventKind.error:
      case ChatPerformanceEventKind.stopped:
        return false;
    }
  }
```

Then adjust scroll action so high-pressure progress coalesces just like high-pressure text:

```dart
    final scrollAction = !chatActive || !userNearBottom
        ? ChatPerformanceScrollAction.none
        : terminal
            ? ChatPerformanceScrollAction.followNow
            : policyDecision.relaxStreamFlushCadence
                ? ChatPerformanceScrollAction.coalesce
                : ChatPerformanceScrollAction.followNow;
```

The scroll calculation may already match this; keep it unchanged if identical.

- [ ] **Step 4: Run governor tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name 'ChatPerformanceGovernor'
```

Expected: PASS for all governor tests.

- [ ] **Step 5: Commit Task 3**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "feat: coalesce high pressure chat progress updates"
```

---

### Task 4: Wire pressure estimates and governor decisions into active streaming flush behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Modify: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write a focused test for the app-level snapshot decision inputs**

Add this test inside `group('ChatPerformanceGovernor', () { ... })` or a new `group('app streaming policy inputs', () { ... })` in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
  group('app streaming policy inputs', () {
    test('estimated snapshot for active long loop drives relaxed cadence', () {
      final chat = ChatConversation(id: 'chat-app-loop', title: 'Loop')
        ..busy = true;
      for (var i = 0; i < 36; i += 1) {
        chat.messages.add(ChatMessage.user('prompt $i'));
        final done = ChatMessage.assistant('## Done $i\n\n- result');
        done.markTurnDone();
        chat.messages.add(done);
      }
      final active = ChatMessage.assistant('## Active\n\n- streaming', turnDone: false);
      chat.messages.add(active);
      chat.activeAssistant = active;

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        pendingStreamTextChars: 1536,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
      );
      const governor = ChatPerformanceGovernor(
        policy: ChatPerformancePolicy(
          normalStreamFlushDelay: Duration(milliseconds: 16),
          relaxedStreamFlushDelay: Duration(milliseconds: 96),
        ),
      );

      final decision = governor.evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: true,
      );

      expect(snapshot.visibleMessageCountEstimate, 40);
      expect(snapshot.markdownBlockCountEstimate, greaterThanOrEqualTo(36));
      expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
      expect(decision.policy.deferLatestAssistantRichContent, isTrue);
      expect(decision.scrollAction, ChatPerformanceScrollAction.coalesce);
    });
  });
```

- [ ] **Step 2: Run the app streaming policy input test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name 'estimated snapshot for active long loop drives relaxed cadence'
```

Expected: PASS after Tasks 1-3. If it fails, finish Task 1 or Task 2 before changing app wiring.

- [ ] **Step 3: Keep `_chatPerformanceSnapshotFor` simple and pass no manual estimates**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, keep `_chatPerformanceSnapshotFor` using `fromChat` so automatic estimates are centralized:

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

If the file already matches this snippet, make no code change in `taste_code_home.dart` for this step.

- [ ] **Step 4: Apply governor decisions directly in `_flushPendingAssistantText`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, change the active-entry flush branch so it evaluates the governor once after appending text and uses that decision for notification and scroll:

```dart
    if (activeEntries.isNotEmpty) {
      ChatPerformanceGovernorDecision? lastDecision;
      for (final entry in activeEntries) {
        _ensureAssistantForChat(entry.key).appendText(entry.value);
        lastDecision = _chatPerformanceGovernor.evaluate(
          _chatPerformanceSnapshotFor(entry.key),
          eventKind: ChatPerformanceEventKind.text,
          chatActive: true,
          userNearBottom: _isScrollNearBottom(),
        );
        shouldScrollActive = lastDecision.scrollAction !=
            ChatPerformanceScrollAction.none;
      }
      if (activeEntries.isNotEmpty) {
        _chatPerformanceProbe.recordStreamTextFlush(
          _chatPerformanceSnapshotFor(activeEntries.last.key),
          active: true,
          chatId: activeEntries.last.key.id,
        );
      }
      if (lastDecision?.notifyActiveConversation ?? true) {
        _notifyActiveConversationChanged();
      }
    }
    if (shouldScrollActive) {
      _scrollToBottomForStreamingOutput();
    }
```

This keeps active text visible, avoids summary revisions for active stream-only text, and lets `_scrollToBottomForStreamingOutput` apply the same governor action.

- [ ] **Step 5: Ensure terminal flush still bypasses cadence**

Keep `_flushPendingAssistantTextForTerminal` as:

```dart
  void _flushPendingAssistantTextForTerminal(ChatConversation chat) {
    if (!_pendingAssistantText.containsKey(chat.id)) {
      return;
    }
    _flushPendingAssistantText(chat: chat);
  }
```

Do not add timers or delays in this method. Terminal event handlers call this method before marking turns done.

- [ ] **Step 6: Run focused diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit Task 4**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "feat: apply chat streaming governor decisions"
```

---

### Task 5: Keep latest streaming assistant cheap and restore rich completed markdown

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Modify: `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`

- [ ] **Step 1: Write widget tests for cheap streaming and rich completion**

In `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`, add these tests if equivalent tests do not already exist:

```dart
  testWidgets('latest unfinished assistant uses cheap text when deferred',
      (tester) async {
    const text = '## Streaming Heading\n\n- first item\n- second item';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: false,
        deferRichContent: true,
      ),
    );
    await tester.pump();

    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsOneWidget);
    expect(find.text(text), findsOneWidget);
    expect(find.text('Streaming Heading'), findsNothing);
  });

  testWidgets('completed assistant restores rich markdown when deferred flag remains',
      (tester) async {
    const text = '## Completed Heading\n\n- first item\n- second item';
    final message = ChatMessage.assistant(text, turnDone: true);

    await tester.pumpWidget(
      ConversationMessageTestHarness(
        message: message,
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsNothing);
    expect(find.text('Completed Heading'), findsOneWidget);
    expect(find.textContaining('first item'), findsOneWidget);
  });
```

- [ ] **Step 2: Run cheap streaming tests and verify current behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart
```

Expected: PASS if existing rendering already matches the spec. If the completion test fails, continue to Step 3.

- [ ] **Step 3: Ensure defer flag only applies to latest unfinished assistant content**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`, ensure `_MessageView` receives `deferLatestAssistantRichContent` only when the row is latest assistant and unfinished:

```dart
                                deferLatestAssistantRichContent:
                                    deferLatestAssistantRichContent &&
                                        isLatestAssistant &&
                                        !message.turnDone,
```

In `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`, keep the `_buildConversationElementWidgets` call using the same safety guard:

```dart
            deferRichContent: isLatestAssistant &&
                !message.turnDone &&
                deferLatestAssistantRichContent,
```

If `conversation_message.dart` already matches this snippet, do not change it.

- [ ] **Step 4: Run cheap streaming tests again**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit Task 5**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart
git commit -m "test: keep completed assistant markdown rich"
```

---

### Task 6: Route non-text runtime events through governor event kinds

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Modify: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write event-kind classification tests**

Add this group to `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
  group('chatPerformanceEventKindForRuntimeType', () {
    test('classifies runtime event types by urgency', () {
      expect(chatPerformanceEventKindForRuntimeType('text'),
          ChatPerformanceEventKind.text);
      expect(chatPerformanceEventKindForRuntimeType('reasoning'),
          ChatPerformanceEventKind.reasoning);
      expect(chatPerformanceEventKindForRuntimeType('tool'),
          ChatPerformanceEventKind.tool);
      expect(chatPerformanceEventKindForRuntimeType('ask'),
          ChatPerformanceEventKind.ask);
      expect(chatPerformanceEventKindForRuntimeType('done'),
          ChatPerformanceEventKind.done);
      expect(chatPerformanceEventKindForRuntimeType('error'),
          ChatPerformanceEventKind.error);
      expect(chatPerformanceEventKindForRuntimeType('stopped'),
          ChatPerformanceEventKind.stopped);
      expect(chatPerformanceEventKindForRuntimeType('compaction'),
          ChatPerformanceEventKind.compaction);
      expect(chatPerformanceEventKindForRuntimeType('heartbeat'),
          ChatPerformanceEventKind.heartbeat);
      expect(chatPerformanceEventKindForRuntimeType('token_speed'),
          ChatPerformanceEventKind.heartbeat);
      expect(chatPerformanceEventKindForRuntimeType('unknown'),
          ChatPerformanceEventKind.other);
    });
  });
```

- [ ] **Step 2: Run classification test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name 'classifies runtime event types by urgency'
```

Expected: FAIL because `chatPerformanceEventKindForRuntimeType` does not exist yet.

- [ ] **Step 3: Add event-kind classifier**

In `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, add this top-level function after `enum ChatPerformanceEventKind`:

```dart
ChatPerformanceEventKind chatPerformanceEventKindForRuntimeType(String type) {
  switch (type) {
    case 'text':
      return ChatPerformanceEventKind.text;
    case 'reasoning':
      return ChatPerformanceEventKind.reasoning;
    case 'tool':
      return ChatPerformanceEventKind.tool;
    case 'ask':
      return ChatPerformanceEventKind.ask;
    case 'done':
      return ChatPerformanceEventKind.done;
    case 'error':
      return ChatPerformanceEventKind.error;
    case 'stopped':
      return ChatPerformanceEventKind.stopped;
    case 'compaction':
      return ChatPerformanceEventKind.compaction;
    case 'heartbeat':
    case 'token_speed':
    case 'tokenSpeed':
      return ChatPerformanceEventKind.heartbeat;
    default:
      return ChatPerformanceEventKind.other;
  }
}
```

- [ ] **Step 4: Use classifier in runtime event handling**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, find the central event application path that currently branches on `event.type`. At the top of the active-chat handling branch, add:

```dart
    final performanceEventKind =
        chatPerformanceEventKindForRuntimeType(event.type);
    final governorDecision = _chatPerformanceGovernor.evaluate(
      _chatPerformanceSnapshotFor(chat),
      eventKind: performanceEventKind,
      chatActive: _chatIsActive(chat),
      userNearBottom: _isScrollNearBottom(),
    );
```

Then use `governorDecision.notifySummaries` as the guard for summary notifications that are only about progress/status. Keep unconditional summary updates for terminal state, chat creation, active chat switch, and hydration completion.

Concrete pattern for progress-only summary notification blocks:

```dart
    if (governorDecision.notifySummaries) {
      _notifyConversationSummariesChanged();
    }
```

Concrete terminal pattern:

```dart
    if (governorDecision.flushPendingTextNow) {
      _flushPendingAssistantTextForTerminal(chat);
    }
    _notifyActiveConversationChanged();
    _notifyConversationSummariesChanged();
```

Do not delay `ask`, `done`, `error`, or `stopped` events.

- [ ] **Step 5: Run event and diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit Task 6**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "feat: classify chat runtime update urgency"
```

---

### Task 7: Full verification and cleanup

**Files:**
- Verify: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
- Verify: `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`
- Verify: `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart` if present
- Verify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`

- [ ] **Step 1: Run focused Flutter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/conversation_cheap_streaming_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run related broader tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/browser_preview_test.dart test/assistant_blurry_reveal_test.dart
```

Expected: PASS. These cover model serialization, tool/browser preview behavior, and assistant rendering regressions.

- [ ] **Step 3: Analyze Flutter code**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS with no new errors. Existing repository warnings must be reviewed; do not ignore new diagnostics introduced by these changes.

- [ ] **Step 4: Privacy scan diagnostics output**

Run this repository scan:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "snapshot=.*text|secret prompt|secret assistant|message\.text.*log|debugPrint\(.*text" clients/flutter/tastecode_ui/lib/src/data clients/flutter/tastecode_ui/lib/src/app
```

Expected: No new matches that log chat prompt/response content. Matches inside tests are acceptable only when asserting privacy behavior.

- [ ] **Step 5: Manual long-loop verification**

Start the local UI with the project’s normal development command. If using the checked-in script:

```bash
cd /Users/dev/autobytaste/taste-code
./web.sh
```

Manual checks:

1. Start or hydrate a chat with roughly 30-50 assistant turns.
2. Send a new prompt that streams a large assistant response.
3. Confirm the latest unfinished assistant uses cheap plain text while streaming.
4. Confirm completed assistant text returns to rich markdown.
5. Scroll away from the bottom and confirm streaming updates do not pull the viewport.
6. Confirm `done`, `error`, `ask`, and stop behavior update immediately.
7. Confirm diagnostics logs contain counts, sizes, and pressure names only.

- [ ] **Step 6: Final git review**

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git diff --stat HEAD~6..HEAD -- clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart
```

Expected: only intended chat performance files changed by these task commits.

- [ ] **Step 7: Commit final verification notes if any code changed during cleanup**

If Step 3 or Step 4 required cleanup changes:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart
git commit -m "chore: verify chat stream stabilization"
```

If no cleanup changes were required, do not create an empty commit.

---

## Self-Review

**Spec coverage:**

- Long-loop detection at 30-50 assistant turns: Task 2.
- Deferred rich latest-assistant rendering: Tasks 2 and 5.
- Relaxed stream flush cadence: Tasks 2, 3, and 4.
- Avoid aggressive scroll-follow: Tasks 3 and 4.
- Completed assistant rich markdown restoration: Task 5.
- Buffered stream text order and terminal flush: Tasks 4 and 6.
- Active stream-only updates avoid summary/sidebar revisions: Tasks 3, 4, and 6.
- Terminal events flush immediately: Tasks 3, 4, and 6.
- Privacy-safe diagnostics: Tasks 1 and 7.

**Placeholder scan:** This plan contains no `TBD`, `TODO`, `FIXME`, or unspecified implementation steps. Each code-changing step includes exact paths, concrete snippets, and commands.

**Type consistency:** The plan consistently uses existing types `ChatPerformanceSnapshot`, `ChatPerformancePolicy`, `ChatPerformanceGovernor`, `ChatPerformanceGovernorDecision`, `ChatPerformanceEventKind`, `ChatPerformanceScrollAction`, `ChatConversation`, `ChatMessage`, `ConversationElement`, and `ConversationElementKind`. New API is limited to `chatPerformanceEventKindForRuntimeType`, `_estimateVisibleMessagePressure`, `_estimateMarkdownBlockPressure`, and `_estimateMarkdownBlocksForText`.
