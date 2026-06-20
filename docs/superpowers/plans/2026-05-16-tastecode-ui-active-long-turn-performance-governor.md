# TasteCode UI Active Long-Turn Performance Governor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Keep the Flutter macOS and web UI responsive during active long-running chat turns without changing the visible conversation experience.

**Architecture:** Add a pure `ChatPerformanceGovernor` around the existing snapshot/policy types, then wire it into active assistant text flushing, terminal-event flushing, scroll coalescing, and inactive detail eviction. Keep event ingestion separate from visible UI commits, and verify the behavior with privacy-safe diagnostics and focused widget/unit tests.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode UI parts under `clients/flutter/tastecode_ui`, existing `ChatPerformanceSnapshot`, `ChatPerformancePolicy`, `ConversationStore`, and `_TasteCodeHomeState` extensions.

---

## File Structure

- Modify `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
  - Add `ChatPerformanceGovernor`, `ChatPerformanceGovernorDecision`, `ChatPerformanceEventKind`, and bounded flush/terminal/scroll decisions.
  - Extend `ChatPerformanceProbe` only with counters needed by governor acceptance if they are not already present.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add a public `enforceCachePressure({required String activeChatId, required bool highPressure})` method to `ConversationStore`, if existing cache enforcement is private or only runs on insertion.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Replace direct `_chatPerformancePolicy` ownership with a `_chatPerformanceGovernor` field.
  - Keep `_chatPerformanceSnapshotFor` and `_evaluateChatPerformance` as narrow integration helpers.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
  - Use governor-selected stream flush delays instead of hard-coded text-length thresholds.
  - Flush pending active text on terminal/lifecycle boundaries without starving visible output.
  - Use governor scroll decisions for immediate/coalesced/skipped scroll requests.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Flush pending assistant text before terminal state transitions and ask prompts.
  - Avoid summary notifications for inactive events whose summary fields do not change.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Add render containment for stable older/completed message rows where safe.
- Modify `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - Add pure tests for governor cadence, terminal flushing, scroll decisions, fail-open behavior, and privacy-safe diagnostics.
- Create `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`
  - Widget tests for active streaming order, terminal flush behavior, composer availability, and inactive-update rebuild isolation.
- Run existing regression tests:
  - `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`
  - `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
  - `clients/flutter/tastecode_ui/test/chat_update_classification_test.dart`

---

### Task 1: Add the Pure Chat Performance Governor

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing governor unit tests**

Append this group after the existing `ChatPerformancePolicy` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
group('ChatPerformanceGovernor', () {
  const governor = ChatPerformanceGovernor(
    policy: ChatPerformancePolicy(
      normalStreamFlushDelay: Duration(milliseconds: 16),
      relaxedStreamFlushDelay: Duration(milliseconds: 96),
    ),
    maxStreamFlushDelay: Duration(milliseconds: 160),
  );

  test('uses normal cadence for short active turns', () {
    const snapshot = ChatPerformanceSnapshot.empty(activeChatId: 'chat-short');

    final decision = governor.evaluate(
      snapshot,
      eventKind: ChatPerformanceEventKind.text,
      chatActive: true,
      userNearBottom: true,
    );

    expect(decision.policy.pressure, ChatPerformancePressure.normal);
    expect(decision.streamFlushDelay, const Duration(milliseconds: 16));
    expect(decision.flushPendingTextNow, isFalse);
    expect(decision.notifyActiveConversation, isTrue);
    expect(decision.notifySummaries, isFalse);
    expect(decision.scrollAction, ChatPerformanceScrollAction.followNow);
    expect(decision.toLogFields().toString(), isNot(contains('secret')));
  });

  test('bounds high pressure streaming cadence', () {
    const snapshot = ChatPerformanceSnapshot(
      activeChatId: 'chat-long',
      messageCount: 90,
      userMessageCount: 45,
      assistantMessageCount: 45,
      totalRetainedTextChars: 260000,
      activeAssistantTextChars: 70000,
      queuedInputCount: 0,
      busy: true,
      pendingStreamTextChars: 12000,
      hydratedConversationCount: 2,
      cachedSummaryCount: 6,
      visibleMessageCountEstimate: 28,
      markdownBlockCountEstimate: 40,
    );

    final decision = governor.evaluate(
      snapshot,
      eventKind: ChatPerformanceEventKind.text,
      chatActive: true,
      userNearBottom: true,
    );

    expect(decision.policy.pressure,
        ChatPerformancePressure.streamingHighPressure);
    expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
    expect(decision.streamFlushDelay <= const Duration(milliseconds: 160),
        isTrue);
    expect(decision.flushPendingTextNow, isFalse);
    expect(decision.notifyActiveConversation, isTrue);
  });

  test('terminal events flush pending text immediately', () {
    const snapshot = ChatPerformanceSnapshot(
      activeChatId: 'chat-terminal',
      messageCount: 80,
      userMessageCount: 40,
      assistantMessageCount: 40,
      totalRetainedTextChars: 220000,
      activeAssistantTextChars: 50000,
      queuedInputCount: 0,
      busy: true,
      pendingStreamTextChars: 8192,
      hydratedConversationCount: 1,
      cachedSummaryCount: 2,
      visibleMessageCountEstimate: 30,
      markdownBlockCountEstimate: 34,
    );

    final decision = governor.evaluate(
      snapshot,
      eventKind: ChatPerformanceEventKind.done,
      chatActive: true,
      userNearBottom: true,
    );

    expect(decision.flushPendingTextNow, isTrue);
    expect(decision.streamFlushDelay, Duration.zero);
    expect(decision.notifyActiveConversation, isTrue);
    expect(decision.notifySummaries, isTrue);
  });

  test('inactive text updates summaries but not active conversation', () {
    const snapshot = ChatPerformanceSnapshot.empty(activeChatId: 'chat-inactive');

    final decision = governor.evaluate(
      snapshot,
      eventKind: ChatPerformanceEventKind.text,
      chatActive: false,
      userNearBottom: true,
    );

    expect(decision.notifyActiveConversation, isFalse);
    expect(decision.notifySummaries, isTrue);
    expect(decision.scrollAction, ChatPerformanceScrollAction.none);
  });

  test('does not follow output when user is away from bottom', () {
    const snapshot = ChatPerformanceSnapshot(
      activeChatId: 'chat-scroll',
      messageCount: 80,
      userMessageCount: 40,
      assistantMessageCount: 40,
      totalRetainedTextChars: 220000,
      activeAssistantTextChars: 50000,
      queuedInputCount: 0,
      busy: true,
      pendingStreamTextChars: 4096,
      hydratedConversationCount: 1,
      cachedSummaryCount: 1,
      visibleMessageCountEstimate: 24,
      markdownBlockCountEstimate: 20,
    );

    final decision = governor.evaluate(
      snapshot,
      eventKind: ChatPerformanceEventKind.text,
      chatActive: true,
      userNearBottom: false,
    );

    expect(decision.scrollAction, ChatPerformanceScrollAction.none);
    expect(decision.notifyActiveConversation, isTrue);
  });

  test('invalid snapshots fail open to normal visible updates', () {
    const snapshot = ChatPerformanceSnapshot(
      activeChatId: 'chat-invalid',
      messageCount: -1,
      userMessageCount: 0,
      assistantMessageCount: 0,
      totalRetainedTextChars: -1,
      activeAssistantTextChars: -1,
      queuedInputCount: 0,
      busy: true,
      pendingStreamTextChars: -1,
      hydratedConversationCount: -1,
      cachedSummaryCount: -1,
      visibleMessageCountEstimate: -1,
      markdownBlockCountEstimate: -1,
    );

    final decision = governor.evaluate(
      snapshot,
      eventKind: ChatPerformanceEventKind.text,
      chatActive: true,
      userNearBottom: true,
    );

    expect(decision.policy.pressure, ChatPerformancePressure.normal);
    expect(decision.streamFlushDelay, const Duration(milliseconds: 16));
    expect(decision.notifyActiveConversation, isTrue);
    expect(decision.notifySummaries, isFalse);
  });
});
```

- [ ] **Step 2: Run the governor tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatPerformanceGovernor
```

Expected: FAIL with missing symbols such as `ChatPerformanceGovernor`, `ChatPerformanceEventKind`, and `ChatPerformanceScrollAction`.

- [ ] **Step 3: Add governor types**

In `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, add these types after `ChatPerformancePolicy`:

```dart
enum ChatPerformanceEventKind {
  text,
  reasoning,
  tool,
  ask,
  done,
  error,
  stopped,
  compaction,
  heartbeat,
  other,
}

enum ChatPerformanceScrollAction {
  none,
  followNow,
  coalesce,
}

@immutable
class ChatPerformanceGovernorDecision {
  const ChatPerformanceGovernorDecision({
    required this.policy,
    required this.streamFlushDelay,
    required this.flushPendingTextNow,
    required this.notifyActiveConversation,
    required this.notifySummaries,
    required this.scrollAction,
    required this.evictInactiveDetails,
  });

  final ChatPerformanceDecision policy;
  final Duration streamFlushDelay;
  final bool flushPendingTextNow;
  final bool notifyActiveConversation;
  final bool notifySummaries;
  final ChatPerformanceScrollAction scrollAction;
  final bool evictInactiveDetails;

  Map<String, Object> toLogFields() => {
        ...policy.toLogFields(),
        'streamFlushDelayMs': streamFlushDelay.inMilliseconds,
        'flushPendingTextNow': flushPendingTextNow,
        'notifyActiveConversation': notifyActiveConversation,
        'notifySummaries': notifySummaries,
        'scrollAction': scrollAction.name,
        'evictInactiveDetails': evictInactiveDetails,
      };
}

class ChatPerformanceGovernor {
  const ChatPerformanceGovernor({
    this.policy = const ChatPerformancePolicy(),
    this.maxStreamFlushDelay = const Duration(milliseconds: 160),
  });

  final ChatPerformancePolicy policy;
  final Duration maxStreamFlushDelay;

  ChatPerformanceGovernorDecision evaluate(
    ChatPerformanceSnapshot snapshot, {
    required ChatPerformanceEventKind eventKind,
    required bool chatActive,
    required bool userNearBottom,
  }) {
    final safeSnapshot = _snapshotIsValid(snapshot)
        ? snapshot
        : ChatPerformanceSnapshot.empty(activeChatId: snapshot.activeChatId);
    final policyDecision = policy.evaluate(safeSnapshot);
    final terminal = _eventFlushesImmediately(eventKind);
    final notifyActive = chatActive;
    final notifySummaries = !chatActive || terminal ||
        eventKind == ChatPerformanceEventKind.tool ||
        eventKind == ChatPerformanceEventKind.ask ||
        eventKind == ChatPerformanceEventKind.compaction;
    final delay = terminal
        ? Duration.zero
        : _boundedDelay(policyDecision.streamFlushDelay);
    final scrollAction = !chatActive || !userNearBottom
        ? ChatPerformanceScrollAction.none
        : terminal
            ? ChatPerformanceScrollAction.followNow
            : policyDecision.relaxStreamFlushCadence
                ? ChatPerformanceScrollAction.coalesce
                : ChatPerformanceScrollAction.followNow;

    return ChatPerformanceGovernorDecision(
      policy: policyDecision,
      streamFlushDelay: delay,
      flushPendingTextNow: terminal,
      notifyActiveConversation: notifyActive,
      notifySummaries: notifySummaries,
      scrollAction: scrollAction,
      evictInactiveDetails: policyDecision.evictInactiveDetails,
    );
  }

  Duration _boundedDelay(Duration delay) {
    if (delay > maxStreamFlushDelay) {
      return maxStreamFlushDelay;
    }
    if (delay.isNegative) {
      return policy.normalStreamFlushDelay;
    }
    return delay;
  }

  bool _eventFlushesImmediately(ChatPerformanceEventKind eventKind) {
    switch (eventKind) {
      case ChatPerformanceEventKind.ask:
      case ChatPerformanceEventKind.done:
      case ChatPerformanceEventKind.error:
      case ChatPerformanceEventKind.stopped:
        return true;
      case ChatPerformanceEventKind.text:
      case ChatPerformanceEventKind.reasoning:
      case ChatPerformanceEventKind.tool:
      case ChatPerformanceEventKind.compaction:
      case ChatPerformanceEventKind.heartbeat:
      case ChatPerformanceEventKind.other:
        return false;
    }
  }

  bool _snapshotIsValid(ChatPerformanceSnapshot snapshot) {
    return snapshot.messageCount >= 0 &&
        snapshot.userMessageCount >= 0 &&
        snapshot.assistantMessageCount >= 0 &&
        snapshot.totalRetainedTextChars >= 0 &&
        snapshot.activeAssistantTextChars >= 0 &&
        snapshot.queuedInputCount >= 0 &&
        snapshot.pendingStreamTextChars >= 0 &&
        snapshot.hydratedConversationCount >= 0 &&
        snapshot.cachedSummaryCount >= 0 &&
        snapshot.visibleMessageCountEstimate >= 0 &&
        snapshot.markdownBlockCountEstimate >= 0;
  }
}
```

- [ ] **Step 4: Run the governor tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatPerformanceGovernor
```

Expected: PASS.

- [ ] **Step 5: Run all diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit governor types**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add chat performance governor"
```

---

### Task 2: Wire Governor Cadence Into Active Text Streaming

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Add a focused delay-selection test**

Add this test inside the `ChatPerformanceGovernor` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
test('uses max bounded delay when policy delay is too large', () {
  const governor = ChatPerformanceGovernor(
    policy: ChatPerformancePolicy(
      relaxedStreamFlushDelay: Duration(milliseconds: 500),
    ),
    maxStreamFlushDelay: Duration(milliseconds: 160),
  );
  const snapshot = ChatPerformanceSnapshot(
    activeChatId: 'chat-bound',
    messageCount: 80,
    userMessageCount: 40,
    assistantMessageCount: 40,
    totalRetainedTextChars: 240000,
    activeAssistantTextChars: 64000,
    queuedInputCount: 0,
    busy: true,
    pendingStreamTextChars: 12000,
    hydratedConversationCount: 1,
    cachedSummaryCount: 1,
    visibleMessageCountEstimate: 30,
    markdownBlockCountEstimate: 40,
  );

  final decision = governor.evaluate(
    snapshot,
    eventKind: ChatPerformanceEventKind.text,
    chatActive: true,
    userNearBottom: true,
  );

  expect(decision.streamFlushDelay, const Duration(milliseconds: 160));
});
```

- [ ] **Step 2: Run the focused test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name "uses max bounded delay when policy delay is too large"
```

Expected: PASS if Task 1 implemented the bounded delay correctly.

- [ ] **Step 3: Replace the policy field with a governor field**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, replace:

```dart
  final ChatPerformancePolicy _chatPerformancePolicy =
      const ChatPerformancePolicy();
```

with:

```dart
  final ChatPerformanceGovernor _chatPerformanceGovernor =
      const ChatPerformanceGovernor();
```

- [ ] **Step 4: Update `_evaluateChatPerformance` to use the governor policy**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, replace the body of `_evaluateChatPerformance` with:

```dart
  ChatPerformanceDecision _evaluateChatPerformance(ChatConversation chat) {
    final snapshot = _chatPerformanceSnapshotFor(chat);
    final decision = _chatPerformanceGovernor.policy.evaluate(snapshot);
    _chatPerformanceProbe.recordPolicyDecision(
      decision,
      snapshot: snapshot,
      cheapStreamingRenderActive: decision.deferLatestAssistantRichContent,
    );
    _chatPerformanceProbe.recordDetailEvictions(
      _conversationStore.detailEvictionCount,
    );
    return decision;
  }
```

This preserves the current return type used by content rendering while centralizing future decisions on the governor field.

- [ ] **Step 5: Add a helper for text flush governor decisions**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, replace `_assistantTextFlushDelay()` with:

```dart
  ChatConversation? get _activeStreamingChatForPerformance {
    final id = _activeChatId;
    if (id == null) {
      return null;
    }
    return _chatByIdAnyScope(id);
  }

  Duration _assistantTextFlushDelay() {
    final activeChat = _activeStreamingChatForPerformance;
    if (activeChat == null) {
      return const Duration(milliseconds: 80);
    }
    final decision = _chatPerformanceGovernor.evaluate(
      _chatPerformanceSnapshotFor(activeChat),
      eventKind: ChatPerformanceEventKind.text,
      chatActive: true,
      userNearBottom: _isScrollNearBottom(),
    );
    return decision.streamFlushDelay;
  }
```

Keep `_scheduleAssistantTextFlush()` unchanged so existing timer behavior uses the new delay.

- [ ] **Step 6: Run analyzer for compile feedback**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only pre-existing unrelated warnings. The code in Step 5 defines `_activeStreamingChatForPerformance`, so new errors here should be normal import/type errors rather than a missing active-chat getter.

- [ ] **Step 7: Run diagnostics and existing streaming tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/conversation_cheap_streaming_test.dart
```

Expected: PASS.

- [ ] **Step 8: Commit cadence wiring**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: govern active chat stream cadence"
```

---

### Task 3: Flush Pending Text on Terminal Boundaries

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Create: `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart`

- [x] **Step 1: Create a widget test file for terminal flush behavior**

Create `clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart` with this starter content:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('ChatPerformanceGovernor integration contracts', () {
    test('terminal governor decision requires immediate flush', () {
      const governor = ChatPerformanceGovernor();
      const snapshot = ChatPerformanceSnapshot(
        activeChatId: 'chat-terminal',
        messageCount: 80,
        userMessageCount: 40,
        assistantMessageCount: 40,
        totalRetainedTextChars: 220000,
        activeAssistantTextChars: 48000,
        queuedInputCount: 0,
        busy: true,
        pendingStreamTextChars: 4096,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: 24,
        markdownBlockCountEstimate: 32,
      );

      for (final kind in [
        ChatPerformanceEventKind.ask,
        ChatPerformanceEventKind.done,
        ChatPerformanceEventKind.error,
        ChatPerformanceEventKind.stopped,
      ]) {
        final decision = governor.evaluate(
          snapshot,
          eventKind: kind,
          chatActive: true,
          userNearBottom: true,
        );
        expect(decision.flushPendingTextNow, isTrue, reason: kind.name);
        expect(decision.streamFlushDelay, Duration.zero, reason: kind.name);
      }
    });
  });
}
```

- [x] **Step 2: Run the new test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_governor_streaming_test.dart
```

Expected: PASS after Task 1.

- [x] **Step 3: Add an explicit pending-text flush helper**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, add this helper near `_flushPendingAssistantText`:

```dart
  void _flushPendingAssistantTextForTerminal(ChatConversation chat) {
    if (!_pendingAssistantText.containsKey(chat.id)) {
      return;
    }
    _flushPendingAssistantText(chat: chat);
  }
```

This intentionally delegates to the existing flush implementation so text ordering stays unchanged.

- [x] **Step 4: Flush before active terminal event handling**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, locate the active event handling switch for `done`, `error`, `stopped`, and `ask` events. Before mutating terminal or ask state for the active chat, insert:

```dart
    if (_chatIsActive(chat)) {
      final decision = _chatPerformanceGovernor.evaluate(
        _chatPerformanceSnapshotFor(chat),
        eventKind: _chatPerformanceEventKindFor(event.type),
        chatActive: true,
        userNearBottom: _isScrollNearBottom(),
      );
      if (decision.flushPendingTextNow) {
        _flushPendingAssistantTextForTerminal(chat);
      }
    }
```

Add this private helper in `taste_code_home_turn_events.dart` inside the `_TasteCodeHomeTurnEvents` extension:

```dart
  ChatPerformanceEventKind _chatPerformanceEventKindFor(String type) {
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
        return ChatPerformanceEventKind.heartbeat;
      default:
        return ChatPerformanceEventKind.other;
    }
  }
```

- [x] **Step 5: Flush pending text during dispose**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, at the start of `dispose()` before cancelling `_streamTextFlushTimer`, add:

```dart
    for (final chatId in _pendingAssistantText.keys.toList()) {
      final chat = _chatByIdAnyScope(chatId);
      if (chat != null) {
        _flushPendingAssistantText(chat: chat);
      }
    }
```

- [x] **Step 6: Run tests and analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_governor_streaming_test.dart test/chat_performance_diagnostics_test.dart
flutter analyze
```

Expected: PASS or only pre-existing unrelated analyzer warnings. Fix new missing-method errors by placing helpers in the same extension files where `_flushPendingAssistantText`, `_isScrollNearBottom`, and `_chatByIdAnyScope` are visible.

- [x] **Step 7: Commit terminal flush integration**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/conversation_governor_streaming_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: flush active chat text on terminal events"
```

---

### Task 4: Govern Scroll Coalescing Without Fighting User Scroll

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [x] **Step 1: Add scroll action unit tests**

Inside the `ChatPerformanceGovernor` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`, add:

```dart
test('high pressure near bottom coalesces scroll instead of forcing every tick', () {
  const governor = ChatPerformanceGovernor();
  const snapshot = ChatPerformanceSnapshot(
    activeChatId: 'chat-scroll-coalesce',
    messageCount: 90,
    userMessageCount: 45,
    assistantMessageCount: 45,
    totalRetainedTextChars: 250000,
    activeAssistantTextChars: 64000,
    queuedInputCount: 0,
    busy: true,
    pendingStreamTextChars: 6000,
    hydratedConversationCount: 1,
    cachedSummaryCount: 1,
    visibleMessageCountEstimate: 30,
    markdownBlockCountEstimate: 36,
  );

  final decision = governor.evaluate(
    snapshot,
    eventKind: ChatPerformanceEventKind.text,
    chatActive: true,
    userNearBottom: true,
  );

  expect(decision.scrollAction, ChatPerformanceScrollAction.coalesce);
});
```

- [x] **Step 2: Run the scroll action test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name "high pressure near bottom coalesces scroll"
```

Expected: PASS after Task 1.

- [x] **Step 3: Update `_scrollToBottomForStreamingOutput` to use the governor**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, replace `_scrollToBottomForStreamingOutput()` with:

```dart
  void _scrollToBottomForStreamingOutput() {
    final activeChat = _activeStreamingChatForPerformance;
    if (activeChat == null) {
      return;
    }
    final nearBottom = _isScrollNearBottom();
    final decision = _chatPerformanceGovernor.evaluate(
      _chatPerformanceSnapshotFor(activeChat),
      eventKind: ChatPerformanceEventKind.text,
      chatActive: true,
      userNearBottom: nearBottom,
    );
    switch (decision.scrollAction) {
      case ChatPerformanceScrollAction.followNow:
        _scrollToBottom(immediate: true);
        return;
      case ChatPerformanceScrollAction.coalesce:
        _scrollToBottom(immediate: false);
        return;
      case ChatPerformanceScrollAction.none:
        _chatPerformanceProbe.recordScrollToBottom(
          immediate: false,
          scheduledAlready: true,
          throttled: true,
        );
        return;
    }
  }
```

Task 2 already added `_activeStreamingChatForPerformance`; reuse that getter here.

- [x] **Step 4: Run streaming and diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/conversation_cheap_streaming_test.dart
```

Expected: PASS.

- [x] **Step 5: Commit governed scrolling**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: coalesce active chat streaming scrolls"
```

---

### Task 5: Enforce Inactive Detail Eviction Under Pressure

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [x] **Step 1: Add a store pressure-enforcement test**

Inside `group('ConversationStore diagnostics', ...)` in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`, add:

```dart
test('enforceCachePressure evicts inactive details only under pressure', () {
  final store = ConversationStore(
    cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 1),
  );
  final active = ChatConversation(id: 'active', title: 'Active');
  final old = ChatConversation(id: 'old', title: 'Old')
    ..messages.add(ChatMessage.user('old text'));
  final recent = ChatConversation(id: 'recent', title: 'Recent')
    ..messages.add(ChatMessage.user('recent text'));

  store.activateHydrated(active);
  store.cacheHydratedDetail(ConversationDetail(
    chat: old,
    lastAccessedAt: DateTime(2026, 1, 1),
  ));
  store.cacheHydratedDetail(ConversationDetail(
    chat: recent,
    lastAccessedAt: DateTime(2026, 1, 2),
  ));

  final before = store.detailEvictionCount;
  store.enforceCachePressure(activeChatId: 'active', highPressure: false);

  expect(store.detailEvictionCount, before);
  expect(store.detailFor('recent'), isNotNull);

  store.enforceCachePressure(activeChatId: 'active', highPressure: true);

  expect(store.detailEvictionCount, greaterThan(before));
  expect(store.detailFor('active'), isNotNull);
  expect(store.summaryFor('old'), isNotNull);
});
```

- [x] **Step 2: Run the store test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name "enforceCachePressure evicts inactive details only under pressure"
```

Expected: FAIL with missing `enforceCachePressure`.

- [x] **Step 3: Add `ConversationStore.enforceCachePressure`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, inside `class ConversationStore`, add:

```dart
  void enforceCachePressure({
    required String activeChatId,
    required bool highPressure,
  }) {
    if (!highPressure) {
      return;
    }
    _enforceDetailLimit(activeChatId: activeChatId);
  }
```

Use the existing private `_compactInactiveDetailsIfNeeded()` method; do not duplicate eviction logic.

- [x] **Step 4: Wire detail eviction into `_evaluateChatPerformance`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, inside `_evaluateChatPerformance`, after computing `decision`, add:

```dart
    _conversationStore.enforceCachePressure(
      activeChatId: chat.id,
      highPressure: decision.evictInactiveDetails,
    );
```

Keep the existing `_chatPerformanceProbe.recordDetailEvictions(...)` call after this enforcement so diagnostics reflect the latest count.

- [x] **Step 5: Run diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [x] **Step 6: Commit cache-pressure enforcement**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: evict inactive chat details under pressure"
```

---

### Task 6: Skip Unchanged Inactive Summary Notifications

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [x] **Step 1: Add a pure summary equality helper test**

Add this test to `chat_performance_diagnostics_test.dart` near the store tests:

```dart
test('conversationSummaryVisibleFieldsChanged detects visible changes', () {
  final chat = ChatConversation(id: 'chat-summary', title: 'Summary')
    ..status = 'running';
  final summary = ConversationSummary.fromChat(chat, active: false);

  expect(conversationSummaryVisibleFieldsChanged(summary, summary.copyWith()),
      isFalse);
  expect(
    conversationSummaryVisibleFieldsChanged(
      summary,
      summary.copyWith(status: 'using tools'),
    ),
    isTrue,
  );
});
```

- [x] **Step 2: Run the summary test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name "summary"
```

Expected: PASS if equality exists, or FAIL with missing `conversationSummaryVisibleFieldsChanged` if the helper is needed.

- [x] **Step 3: Add the visible-fields helper**

Add this top-level helper in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` immediately after `class ConversationSummary`:

```dart
bool conversationSummaryVisibleFieldsChanged(
  ConversationSummary before,
  ConversationSummary after,
) {
  return before.title != after.title ||
      before.preview != after.preview ||
      before.status != after.status ||
      before.running != after.running ||
      before.waiting != after.waiting ||
      before.active != after.active ||
      before.hydrated != after.hydrated ||
      before.toolCount != after.toolCount;
}
```

These fields exist on `ConversationSummary`; keep the helper focused on these visible sidebar fields.

- [x] **Step 4: Guard inactive summary notifications**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, update `_applyInactiveEventToSummary` so it captures the previous summary before mutation and notifies only if visible fields changed:

```dart
    final previousSummary = _conversationStore.summaryFor(chat.id);
```

Immediately before the final summary upsert/notify in `_applyInactiveEventToSummary`, replace unconditional notification with:

```dart
    _conversationStore.upsertSummary(summary);
    final changed = previousSummary == null ||
        conversationSummaryVisibleFieldsChanged(previousSummary, summary);
    if (changed) {
      _notifyConversationSummariesChanged();
    }
```

Use `conversationSummaryVisibleFieldsChanged(previousSummary, summary)`; `ConversationSummary` does not currently implement visible-field value equality.

- [x] **Step 5: Run diagnostics and update classification tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/chat_update_classification_test.dart
```

Expected: PASS.

- [x] **Step 6: Commit inactive summary notification guard**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: skip unchanged inactive chat summary notifications"
```

---

### Task 7: Add Safe Render Containment for Stable Message Rows

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`

- [x] **Step 1: Add a widget regression test for completed rich display**

Append this test to `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`:

```dart
testWidgets('completed rich display survives row containment', (tester) async {
  const text = '## Stable Heading\n\n- stable item';

  await tester.pumpWidget(
    ConversationElementWidgetsTestHarness(
      elements: [ConversationElement.text(text)],
      assistantText: text,
      selectableText: true,
      deferRichContent: false,
    ),
  );
  await tester.pump();

  expect(find.text('Stable Heading'), findsOneWidget);
  expect(find.text('stable item'), findsOneWidget);
  expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
      findsNothing);
});
```

- [x] **Step 2: Run the regression test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart --plain-name "completed rich display survives row containment"
```

Expected: PASS before code changes.

- [x] **Step 3: Wrap stable rows in `RepaintBoundary`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`, inside the `ListView.builder` item builder, compute:

```dart
              final stableRow = message.turnDone ||
                  index < messages.length - 1 ||
                  message.role == MessageRole.user;
```

Then wrap the existing `_ConversationEntrance(...)` return value so stable rows use a boundary:

```dart
              final row = _ConversationEntrance(
                key: ValueKey(
                  '${message.role.name}-${message.startedAt.microsecondsSinceEpoch}-$index',
                ),
                child: Center(
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 850),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        _MessageView(
                          message: message,
                          messageIndex: index,
                          performanceProbe: performanceProbe,
                          onAnswerAsk: onAnswerAsk,
                          onStopTurn: onStopTurn,
                          workspacePath: workspacePath,
                          runtimeBaseUrl: runtimeBaseUrl,
                          onShowArtifactInReview: (path) => onRightPanelCommand(
                            RightPanelCommand.openArtifact(path: path),
                          ),
                          onOpenBrowserTarget: (target) => onRightPanelCommand(
                            isHttpUrl(target)
                                ? RightPanelCommand.openUrl(url: target)
                                : RightPanelCommand.openArtifact(
                                    path: target,
                                    preferredSurface: 'browser',
                                  ),
                          ),
                          onOpenArtifact: onOpenArtifact,
                          turnChangeControls:
                              turnChangeControlsForMessage(message),
                          isLatestAssistant:
                              message.role == MessageRole.assistant &&
                                  index == messages.length - 1,
                          deferLatestAssistantRichContent:
                              deferLatestAssistantRichContent,
                        ),
                      ],
                    ),
                  ),
                ),
              );
              if (!stableRow) {
                return row;
              }
              return RepaintBoundary(child: row);
```

Keep all existing callback bodies identical; only introduce `stableRow`, `row`, and `RepaintBoundary`.

- [x] **Step 4: Run conversation rendering regressions**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart test/conversation_mermaid_display_test.dart test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [x] **Step 5: Commit row containment**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "perf: contain stable conversation rows"
```

---

### Task 8: Final Regression and Manual Acceptance Checklist

**Files:**
- Modify: `docs/AutoByTaste/plans/2026-05-16-tastecode-ui-active-long-turn-performance-governor.md` if test command outcomes or manual notes need recording.

- [x] **Step 1: Run targeted Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/chat_performance_diagnostics_test.dart \
  test/chat_update_classification_test.dart \
  test/conversation_cheap_streaming_test.dart \
  test/conversation_governor_streaming_test.dart \
  test/conversation_mermaid_display_test.dart \
  test/completed_tool_turn_summary_display_test.dart \
  test/browser_preview_test.dart
```

Expected: PASS.

Result: PASS on 2026-05-16.

- [x] **Step 2: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only documented pre-existing unrelated warnings. Fix all new errors introduced by this plan.

Result: PASS (`No issues found!`).

- [ ] **Step 3: Manual macOS acceptance**

Run the Flutter macOS app and start a long active turn that streams many text chunks and tool events. Verify:

- Composer typing remains responsive while output streams.
- Manual chat scrolling remains responsive while output streams.
- Output continues to progress, even if updates are batched.
- Completion flushes all remaining assistant text.
- Tool terminal states are visible after completion.
- Performance logs contain counts/timings only and no prompt or assistant text.

- [ ] **Step 4: Manual web acceptance**

Run the Flutter web target and repeat the same long active turn scenario. Verify the same six checks from Step 3.

- [ ] **Step 5: Commit final verification notes if added**

If this plan file was updated with actual manual verification notes, commit it:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/docs/AutoByTaste/plans/2026-05-16-tastecode-ui-active-long-turn-performance-governor.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: record active long-turn performance verification"
```

If no notes were added, skip this commit.
