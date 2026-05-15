# TasteCode UI Long Chat Performance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a conservative chat performance layer that keeps very long TasteCode UI conversations responsive while preserving existing rich rendering after turns complete.

**Architecture:** Implement a pure `ChatPerformancePolicy` first, then thread policy decisions into conversation caching, streaming flush cadence, scroll throttling, and latest-assistant rendering. Keep normal-pressure behavior unchanged; under high streaming pressure, only the active latest assistant message uses a cheap plain text display until completion.

**Tech Stack:** Flutter/Dart (`tastecode_ui`), existing `ConversationStore`, `ChatPerformanceSnapshot`, `ChatPerformanceProbe`, widget tests via `flutter test`.

---

## File Structure

- `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
  - Add pressure classification types, `ChatPerformancePolicy`, policy decisions, extra probe counters, and privacy-safe diagnostics.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Extend `ChatConversation`, `ChatMessage`, and `ConversationStore` with low-risk metadata needed by the policy: cheap streaming flag, waiting/queued protection checks, detail eviction counts, and protected cache eviction.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Compute policy snapshots, pass render mode into content, and emit diagnostics.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
  - Apply adaptive stream text flush delay and cheap streaming mode toggles.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Clear cheap streaming mode on turn completion and error/terminal events.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Pass cheap streaming render state to `_MessageView` for the latest assistant message only.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
  - Render the latest assistant message as plain selectable text when `deferRichContent` is true; use existing rich rendering otherwise.
- `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - Add unit tests for policy decisions, diagnostics, and cache pressure behavior.
- `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`
  - New widget tests verifying cheap streaming rendering and rich upgrade after completion.
- `clients/flutter/tastecode_ui/test/browser_preview_test.dart` and existing conversation tests
  - Run as regression tests because rich artifacts/browser links must still render after completion.

---

### Task 1: Add Pure Chat Performance Policy

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing policy tests**

Append these tests inside `group('ChatPerformanceSnapshot', ...)` or immediately after it in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
group('ChatPerformancePolicy', () {
  const policy = ChatPerformancePolicy();

  test('classifies short idle chats as normal', () {
    const snapshot = ChatPerformanceSnapshot.empty(activeChatId: 'chat-1');

    final decision = policy.evaluate(snapshot);

    expect(decision.pressure, ChatPerformancePressure.normal);
    expect(decision.deferLatestAssistantRichContent, isFalse);
    expect(decision.relaxStreamFlushCadence, isFalse);
    expect(decision.evictInactiveDetails, isFalse);
    expect(decision.streamFlushDelay, const Duration(milliseconds: 16));
  });

  test('classifies retained text pressure as long conversation', () {
    const snapshot = ChatPerformanceSnapshot(
      activeChatId: 'chat-long',
      messageCount: 80,
      userMessageCount: 40,
      assistantMessageCount: 40,
      totalRetainedTextChars: 220000,
      activeAssistantTextChars: 0,
      queuedInputCount: 0,
      busy: false,
      pendingStreamTextChars: 0,
      hydratedConversationCount: 1,
      cachedSummaryCount: 1,
      visibleMessageCountEstimate: 24,
      markdownBlockCountEstimate: 0,
    );

    final decision = policy.evaluate(snapshot);

    expect(decision.pressure, ChatPerformancePressure.longConversation);
    expect(decision.deferLatestAssistantRichContent, isFalse);
    expect(decision.evictInactiveDetails, isFalse);
  });

  test('defers rich latest assistant rendering during high-pressure streaming', () {
    const snapshot = ChatPerformanceSnapshot(
      activeChatId: 'chat-stream',
      messageCount: 90,
      userMessageCount: 45,
      assistantMessageCount: 45,
      totalRetainedTextChars: 260000,
      activeAssistantTextChars: 65000,
      queuedInputCount: 0,
      busy: true,
      pendingStreamTextChars: 4096,
      hydratedConversationCount: 1,
      cachedSummaryCount: 1,
      visibleMessageCountEstimate: 28,
      markdownBlockCountEstimate: 45,
    );

    final decision = policy.evaluate(snapshot);

    expect(decision.pressure, ChatPerformancePressure.streamingHighPressure);
    expect(decision.deferLatestAssistantRichContent, isTrue);
    expect(decision.relaxStreamFlushCadence, isTrue);
    expect(decision.streamFlushDelay, const Duration(milliseconds: 96));
    expect(decision.evictInactiveDetails, isFalse);
  });

  test('classifies too many hydrated details as multi-chat pressure', () {
    const snapshot = ChatPerformanceSnapshot(
      activeChatId: 'chat-many',
      messageCount: 8,
      userMessageCount: 4,
      assistantMessageCount: 4,
      totalRetainedTextChars: 1200,
      activeAssistantTextChars: 0,
      queuedInputCount: 0,
      busy: false,
      pendingStreamTextChars: 0,
      hydratedConversationCount: 5,
      cachedSummaryCount: 12,
      visibleMessageCountEstimate: 8,
      markdownBlockCountEstimate: 0,
    );

    final decision = policy.evaluate(snapshot);

    expect(decision.pressure, ChatPerformancePressure.multiChatPressure);
    expect(decision.deferLatestAssistantRichContent, isFalse);
    expect(decision.evictInactiveDetails, isTrue);
  });

  test('toLogFields contains policy state without message content', () {
    const snapshot = ChatPerformanceSnapshot(
      activeChatId: 'chat-secret',
      messageCount: 100,
      userMessageCount: 50,
      assistantMessageCount: 50,
      totalRetainedTextChars: 300000,
      activeAssistantTextChars: 80000,
      queuedInputCount: 0,
      busy: true,
      pendingStreamTextChars: 8192,
      hydratedConversationCount: 4,
      cachedSummaryCount: 9,
      visibleMessageCountEstimate: 25,
      markdownBlockCountEstimate: 50,
    );

    final fields = policy.evaluate(snapshot).toLogFields();

    expect(fields['pressure'], 'streamingHighPressure');
    expect(fields['deferLatestAssistantRichContent'], true);
    expect(fields['streamFlushDelayMs'], 96);
    expect(fields.toString(), isNot(contains('secret prompt')));
  });
});
```

- [ ] **Step 2: Run the tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatPerformancePolicy
```

Expected: FAIL with missing `ChatPerformancePolicy`, `ChatPerformancePressure`, or `ChatPerformanceDecision` symbols.

- [ ] **Step 3: Implement policy types and thresholds**

In `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, after `ChatPerformanceSnapshot`, add:

```dart
enum ChatPerformancePressure {
  normal,
  longConversation,
  streamingHighPressure,
  multiChatPressure,
}

class ChatPerformanceDecision {
  const ChatPerformanceDecision({
    required this.pressure,
    required this.deferLatestAssistantRichContent,
    required this.relaxStreamFlushCadence,
    required this.evictInactiveDetails,
    required this.streamFlushDelay,
  });

  final ChatPerformancePressure pressure;
  final bool deferLatestAssistantRichContent;
  final bool relaxStreamFlushCadence;
  final bool evictInactiveDetails;
  final Duration streamFlushDelay;

  bool get highPressure => pressure != ChatPerformancePressure.normal;

  Map<String, Object> toLogFields() => {
        'pressure': pressure.name,
        'deferLatestAssistantRichContent': deferLatestAssistantRichContent,
        'relaxStreamFlushCadence': relaxStreamFlushCadence,
        'evictInactiveDetails': evictInactiveDetails,
        'streamFlushDelayMs': streamFlushDelay.inMilliseconds,
      };
}

class ChatPerformancePolicy {
  const ChatPerformancePolicy({
    this.longConversationMessageThreshold = 60,
    this.longConversationTextThreshold = 180000,
    this.streamingAssistantTextThreshold = 48000,
    this.streamingPendingTextThreshold = 2048,
    this.markdownBlockThreshold = 32,
    this.hydratedConversationThreshold = 4,
    this.normalStreamFlushDelay = const Duration(milliseconds: 16),
    this.relaxedStreamFlushDelay = const Duration(milliseconds: 96),
  });

  final int longConversationMessageThreshold;
  final int longConversationTextThreshold;
  final int streamingAssistantTextThreshold;
  final int streamingPendingTextThreshold;
  final int markdownBlockThreshold;
  final int hydratedConversationThreshold;
  final Duration normalStreamFlushDelay;
  final Duration relaxedStreamFlushDelay;

  ChatPerformanceDecision evaluate(ChatPerformanceSnapshot snapshot) {
    final longConversation =
        snapshot.messageCount >= longConversationMessageThreshold ||
            snapshot.totalRetainedTextChars >= longConversationTextThreshold;
    final multiChatPressure =
        snapshot.hydratedConversationCount > hydratedConversationThreshold;
    final richStreamingPressure = snapshot.busy &&
        (longConversation ||
            snapshot.activeAssistantTextChars >= streamingAssistantTextThreshold ||
            snapshot.pendingStreamTextChars >= streamingPendingTextThreshold ||
            snapshot.markdownBlockCountEstimate >= markdownBlockThreshold);

    if (richStreamingPressure) {
      return ChatPerformanceDecision(
        pressure: ChatPerformancePressure.streamingHighPressure,
        deferLatestAssistantRichContent: true,
        relaxStreamFlushCadence: true,
        evictInactiveDetails: multiChatPressure,
        streamFlushDelay: relaxedStreamFlushDelay,
      );
    }

    if (multiChatPressure) {
      return ChatPerformanceDecision(
        pressure: ChatPerformancePressure.multiChatPressure,
        deferLatestAssistantRichContent: false,
        relaxStreamFlushCadence: false,
        evictInactiveDetails: true,
        streamFlushDelay: normalStreamFlushDelay,
      );
    }

    if (longConversation) {
      return ChatPerformanceDecision(
        pressure: ChatPerformancePressure.longConversation,
        deferLatestAssistantRichContent: false,
        relaxStreamFlushCadence: false,
        evictInactiveDetails: false,
        streamFlushDelay: normalStreamFlushDelay,
      );
    }

    return ChatPerformanceDecision(
      pressure: ChatPerformancePressure.normal,
      deferLatestAssistantRichContent: false,
      relaxStreamFlushCadence: false,
      evictInactiveDetails: false,
      streamFlushDelay: normalStreamFlushDelay,
    );
  }
}
```

If `ChatPerformanceSnapshot` currently has no public const constructor, add one with the exact fields already used by tests and by `empty`/`fromChat`.

- [ ] **Step 4: Run the policy tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatPerformancePolicy
```

Expected: PASS.

- [ ] **Step 5: Commit policy foundation**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart \
  clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "feat(ui): add chat performance policy"
```

---

### Task 2: Add Protected Detail Cache Eviction

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing cache eviction tests**

Append to `group('ConversationStore diagnostics', ...)` in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
test('evicts inactive completed large details first while preserving summaries', () {
  final store = ConversationStore(
    cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 1),
  );
  final active = ChatConversation(id: 'active', title: 'Active');
  final oldLarge = ChatConversation(id: 'old-large', title: 'Old Large')
    ..messages.add(ChatMessage.user('x' * 200000));
  final recentSmall = ChatConversation(id: 'recent-small', title: 'Recent Small')
    ..messages.add(ChatMessage.user('small'));

  store.activateHydrated(active);
  store.cacheHydratedDetail(ConversationDetail(
    chat: oldLarge,
    lastAccessedAt: DateTime(2026, 1, 1),
  ));
  store.cacheHydratedDetail(ConversationDetail(
    chat: recentSmall,
    lastAccessedAt: DateTime(2026, 1, 2),
  ));

  expect(store.detailFor('active'), isNotNull);
  expect(store.detailFor('old-large'), isNull);
  expect(store.detailFor('recent-small'), isNotNull);
  expect(store.summaryFor('old-large'), isNotNull);
  expect(store.summaryFor('old-large')!.hydrated, isFalse);
  expect(store.detailEvictionCount, 1);
});

test('does not evict running queued or waiting inactive chats', () {
  final store = ConversationStore(
    cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 0),
  );
  final active = ChatConversation(id: 'active', title: 'Active');
  final running = ChatConversation(id: 'running', title: 'Running')..busy = true;
  final queued = ChatConversation(id: 'queued', title: 'Queued')
    ..queuedInputs = [
      QueuedChatInput(
        id: 1,
        input: 'queued secret',
        displayText: 'queued display',
        attachments: const [],
      ),
    ];
  final waiting = ChatConversation(id: 'waiting', title: 'Waiting')
    ..status = 'waiting';

  store.activateHydrated(active);
  store.cacheHydratedDetail(ConversationDetail(chat: running));
  store.cacheHydratedDetail(ConversationDetail(chat: queued));
  store.cacheHydratedDetail(ConversationDetail(chat: waiting));

  expect(store.detailFor('running'), isNotNull);
  expect(store.detailFor('queued'), isNotNull);
  expect(store.detailFor('waiting'), isNotNull);
  expect(store.detailEvictionCount, 0);
});
```

- [ ] **Step 2: Run the cache tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name "ConversationStore diagnostics"
```

Expected: FAIL with missing `detailEvictionCount` and/or incorrect eviction of protected chats.

- [ ] **Step 3: Implement protected eviction metadata**

In `ConversationStore` in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, add a counter field and getter:

```dart
  int _detailEvictionCount = 0;

  int get detailEvictionCount => _detailEvictionCount;
```

Update `clear()` to reset it:

```dart
  void clear() {
    _details.clear();
    summaries.clear();
    activeChatId = '';
    _detailEvictionCount = 0;
  }
```

Add helper methods inside `ConversationStore`:

```dart
  bool _isProtectedFromCompaction(ConversationDetail detail) {
    final chat = detail.chat;
    return chat.id == activeChatId ||
        chat.busy ||
        chat.hasLiveWork ||
        chat.queuedInputs.isNotEmpty ||
        chat.status == 'waiting' ||
        chat.messages.any((message) => message.ask != null);
  }

  int _retainedTextChars(ConversationDetail detail) {
    var total = 0;
    for (final message in detail.chat.messages) {
      total += message.text.length;
      for (final tool in message.tools.values) {
        total += tool.summary.length;
        total += tool.resultPreview.length;
      }
    }
    return total;
  }
```

Replace `_compactInactiveDetailsIfNeeded()` with:

```dart
  void _compactInactiveDetailsIfNeeded() {
    final inactive = _details.values
        .where((detail) => detail.chat.id != activeChatId)
        .where((detail) => !_isProtectedFromCompaction(detail))
        .toList()
      ..sort((a, b) {
        final sizeCompare = _retainedTextChars(b).compareTo(_retainedTextChars(a));
        if (sizeCompare != 0) {
          return sizeCompare;
        }
        return a.lastAccessedAt.compareTo(b.lastAccessedAt);
      });
    final inactiveCount = _details.values
        .where((detail) => detail.chat.id != activeChatId)
        .where((detail) => !_isProtectedFromCompaction(detail))
        .length;
    final excess = inactiveCount - cachePolicy.maxHydratedInactive;
    if (excess <= 0) {
      return;
    }
    for (final detail in inactive.take(excess)) {
      compact(detail.chat.id);
    }
  }
```

Update `compact(String chatId)` to increment only when a detail was removed:

```dart
  void compact(String chatId) {
    if (chatId == activeChatId) {
      return;
    }
    final removed = _details.remove(chatId) != null;
    if (removed) {
      _detailEvictionCount += 1;
    }
    final summary = summaries[chatId];
    if (summary != null) {
      summaries[chatId] = summary.copyWith(hydrated: false, active: false);
    }
  }
```

- [ ] **Step 4: Run cache tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name "ConversationStore diagnostics"
```

Expected: PASS.

- [ ] **Step 5: Commit protected cache eviction**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "feat(ui): protect active chat detail cache"
```

---

### Task 3: Extend Diagnostics for Policy Decisions

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing probe tests**

Append to `group('ChatPerformanceProbe', ...)`:

```dart
test('records policy decisions without content', () {
  final logs = <String>[];
  final probe = ChatPerformanceProbe(
    enabled: true,
    logSink: logs.add,
    logEvery: 1,
  );
  const decision = ChatPerformanceDecision(
    pressure: ChatPerformancePressure.streamingHighPressure,
    deferLatestAssistantRichContent: true,
    relaxStreamFlushCadence: true,
    evictInactiveDetails: false,
    streamFlushDelay: Duration(milliseconds: 96),
  );

  probe.recordPolicyDecision(decision);

  expect(probe.counters.policyDecisions, 1);
  expect(probe.counters.cheapStreamingRenderActivations, 1);
  expect(logs.single, contains('policyDecision'));
  expect(logs.single, contains('pressure=streamingHighPressure'));
  expect(logs.single, isNot(contains('secret')));
});
```

- [ ] **Step 2: Run the probe test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name "records policy decisions without content"
```

Expected: FAIL because `recordPolicyDecision`, `policyDecisions`, and `cheapStreamingRenderActivations` do not exist.

- [ ] **Step 3: Add counters and probe method**

In `ChatPerformanceCounters` in `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, add fields:

```dart
  int policyDecisions = 0;
  int cheapStreamingRenderActivations = 0;
  int detailEvictions = 0;
```

In `ChatPerformanceProbe`, add:

```dart
  void recordPolicyDecision(ChatPerformanceDecision decision) {
    if (!enabled) {
      return;
    }
    counters.policyDecisions += 1;
    if (decision.deferLatestAssistantRichContent) {
      counters.cheapStreamingRenderActivations += 1;
    }
    _logThrottled(
      'policyDecision ${_formatFields(decision.toLogFields())}',
      counters.policyDecisions,
    );
  }

  void recordDetailEvictions(int totalEvictions) {
    if (!enabled) {
      return;
    }
    counters.detailEvictions = totalEvictions;
    _log('detailEvictions total=$totalEvictions');
  }
```

Use the existing private logging helpers already present in the file. If helper names differ, call the same helper used by `recordStreamTextFlush` so logs follow current format.

- [ ] **Step 4: Record policy decisions from home snapshots**

In `_TasteCodeHomeState` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, add a field near `_chatPerformanceProbe`:

```dart
  final ChatPerformancePolicy _chatPerformancePolicy = const ChatPerformancePolicy();
  ChatPerformanceDecision _lastChatPerformanceDecision = const ChatPerformancePolicy().evaluate(
    ChatPerformanceSnapshot.empty(activeChatId: ''),
  );
```

If const evaluation of `evaluate` is not allowed, initialize in `initState` instead:

```dart
  final ChatPerformancePolicy _chatPerformancePolicy = const ChatPerformancePolicy();
  late ChatPerformanceDecision _lastChatPerformanceDecision;
```

and in `initState()` after `_chatPerformanceProbe = ChatPerformanceProbe();`:

```dart
    _lastChatPerformanceDecision = _chatPerformancePolicy.evaluate(
      const ChatPerformanceSnapshot.empty(activeChatId: ''),
    );
```

Add helper:

```dart
  ChatPerformanceDecision _evaluateChatPerformance(ChatConversation chat) {
    final snapshot = _chatPerformanceSnapshotFor(chat);
    final decision = _chatPerformancePolicy.evaluate(snapshot);
    _lastChatPerformanceDecision = decision;
    _chatPerformanceProbe.recordPolicyDecision(decision);
    _chatPerformanceProbe.recordDetailEvictions(
      _conversationStore.detailEvictionCount,
    );
    return decision;
  }
```

- [ ] **Step 5: Run diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit diagnostics integration**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart \
  clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "feat(ui): record chat performance decisions"
```

---

### Task 4: Adaptive Stream Flush Cadence and Cheap Streaming State

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Write failing model test for cheap streaming flag**

Append to the diagnostics test file:

```dart
group('ChatMessage cheap streaming state', () {
  test('assistant messages can toggle deferred rich rendering', () {
    final message = ChatMessage.assistant('hello');

    expect(message.deferRichContent, isFalse);

    message.deferRichContent = true;
    expect(message.deferRichContent, isTrue);

    message.deferRichContent = false;
    expect(message.deferRichContent, isFalse);
  });
});
```

- [ ] **Step 2: Run the model test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name "assistant messages can toggle deferred rich rendering"
```

Expected: FAIL because `deferRichContent` does not exist.

- [ ] **Step 3: Add message state**

In `ChatMessage` in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, add a mutable display-only field near other message fields:

```dart
  bool deferRichContent = false;
```

Do not serialize this field. It is only a transient display hint.

- [ ] **Step 4: Apply policy in stream text flush scheduling**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, find the existing `_scheduleStreamTextFlush` or equivalent method that starts `_streamTextFlushTimer`. Replace its fixed duration with policy evaluation:

```dart
  void _scheduleStreamTextFlush(ChatConversation chat) {
    final decision = _evaluateChatPerformance(chat);
    if (_streamTextFlushTimer != null) {
      return;
    }
    _streamTextFlushTimer = Timer(decision.streamFlushDelay, () {
      _streamTextFlushTimer = null;
      _flushPendingAssistantText(chat.id);
    });
  }
```

If the existing method takes only `chatId`, resolve the chat first:

```dart
    final chat = _chatById(chatId);
    final decision = chat == null
        ? _chatPerformancePolicy.evaluate(
            ChatPerformanceSnapshot.empty(activeChatId: chatId),
          )
        : _evaluateChatPerformance(chat);
```

In `_flushPendingAssistantText`, after appending buffered text to `chat.activeAssistant`, add:

```dart
    final decision = _evaluateChatPerformance(chat);
    final assistant = chat.activeAssistant;
    if (assistant != null) {
      assistant.deferRichContent =
          decision.deferLatestAssistantRichContent && chat.busy;
    }
```

- [ ] **Step 5: Clear cheap streaming mode on terminal events**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, in the code paths that handle `turnDone`, `error`, `cancelled`, or any terminal turn event, add after final text flush:

```dart
    final assistant = chat.activeAssistant;
    if (assistant != null) {
      assistant.deferRichContent = false;
    }
```

Also add the same reset in any helper that marks `chat.busy = false` after a stream ends.

- [ ] **Step 6: Run diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit adaptive streaming state**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart \
  clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "feat(ui): adapt chat streaming under pressure"
```

---

### Task 5: Cheap Plain Rendering for Latest Assistant Stream

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`

- [x] **Step 1: Create failing widget tests**

Create `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('latest assistant can render cheap streaming plain text',
      (tester) async {
    final message = ChatMessage.assistant('# Heading\n\n```mermaid\ngraph TD; A-->B;\n```')
      ..deferRichContent = true;

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ConversationMessage(
            message: message,
            messageIndex: 0,
            isLatestAssistant: true,
            workspacePath: '/tmp/project',
            runtimeBaseUrl: 'http://127.0.0.1:8080',
            onAnswerAsk: (_, __) async {},
            onStopTurn: () {},
            onShowArtifactInReview: (_) {},
            onOpenBrowserTarget: (_) {},
            onOpenArtifact: (_, __) async {},
          ),
        ),
      ),
    );

    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')), findsOneWidget);
    expect(find.textContaining('graph TD'), findsOneWidget);
    expect(find.byType(ConversationMarkdown), findsNothing);
  });

  testWidgets('completed assistant uses rich rendering after cheap mode clears',
      (tester) async {
    final message = ChatMessage.assistant('# Completed heading')
      ..deferRichContent = false;

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ConversationMessage(
            message: message,
            messageIndex: 0,
            isLatestAssistant: true,
            workspacePath: '/tmp/project',
            runtimeBaseUrl: 'http://127.0.0.1:8080',
            onAnswerAsk: (_, __) async {},
            onStopTurn: () {},
            onShowArtifactInReview: (_) {},
            onOpenBrowserTarget: (_) {},
            onOpenArtifact: (_, __) async {},
          ),
        ),
      ),
    );

    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')), findsNothing);
    expect(find.byType(ConversationMarkdown), findsOneWidget);
  });
}
```

If `ConversationMessage` is not public but `_MessageView` wraps it, use the existing exported test harness from `conversation_message.dart` instead. Keep the key assertions identical.

- [x] **Step 2: Run widget tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart
```

Expected: FAIL because cheap render key/path is missing or constructor parameters need minor alignment.

- [x] **Step 3: Add cheap text branch**

In `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`, inside the assistant message body rendering path before `ConversationMarkdown` is built, add:

```dart
    if (message.role == MessageRole.assistant &&
        isLatestAssistant &&
        message.deferRichContent) {
      return SelectableText(
        key: const ValueKey('cheap-streaming-assistant-text'),
        message.text,
        style: const TextStyle(
          color: tcText,
          fontSize: 14,
          height: 1.45,
          fontFamily: 'SF Pro Text',
        ),
      );
    }
```

Place this in the smallest helper that chooses between markdown/rich message body and plain text so tool rows, asks, stop button, and message chrome still render around it.

- [x] **Step 4: Preserve latest-assistant-only behavior through content**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`, keep the existing `isLatestAssistant` expression:

```dart
                          isLatestAssistant:
                              message.role == MessageRole.assistant &&
                                  index == messages.length - 1,
```

Do not broaden cheap rendering to historical assistant messages. Historical messages may carry `deferRichContent = true` only during a race; the `isLatestAssistant` guard prevents rich content from staying hidden after the active message moves.

- [x] **Step 5: Run cheap streaming widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit cheap renderer**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart
git commit -m "feat(ui): render high-pressure streams cheaply"
```

---

### Task 6: Pressure-Aware Scroll Throttling

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [x] **Step 1: Add pure helper test for scroll following**

Append to `ChatPerformancePolicy` tests:

```dart
test('shouldFollowStreamingOutput only follows near bottom', () {
  const policy = ChatPerformancePolicy();

  expect(
    policy.shouldFollowStreamingOutput(
      pixels: 900,
      maxScrollExtent: 1000,
      viewportDimension: 600,
    ),
    isTrue,
  );
  expect(
    policy.shouldFollowStreamingOutput(
      pixels: 250,
      maxScrollExtent: 1000,
      viewportDimension: 600,
    ),
    isFalse,
  );
});
```

- [x] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name "shouldFollowStreamingOutput only follows near bottom"
```

Expected: FAIL because `shouldFollowStreamingOutput` does not exist.

- [x] **Step 3: Implement scroll-follow helper**

Add to `ChatPerformancePolicy`:

```dart
  bool shouldFollowStreamingOutput({
    required double pixels,
    required double maxScrollExtent,
    required double viewportDimension,
  }) {
    final distanceFromBottom = maxScrollExtent - pixels;
    final threshold = viewportDimension * 0.35;
    return distanceFromBottom <= threshold;
  }
```

- [x] **Step 4: Use helper before autoscroll during streaming**

Find the existing `_scrollToBottom` or `_scheduleScrollToBottom` call after stream text flush in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`. Gate automatic streaming scrolls with:

```dart
    var shouldScroll = true;
    if (_scrollController.hasClients) {
      final position = _scrollController.position;
      shouldScroll = _chatPerformancePolicy.shouldFollowStreamingOutput(
        pixels: position.pixels,
        maxScrollExtent: position.maxScrollExtent,
        viewportDimension: position.viewportDimension,
      );
    }
    if (shouldScroll) {
      _scrollToBottom();
    } else {
      _chatPerformanceProbe.recordScrollToBottom(
        immediate: false,
        scheduledAlready: true,
      );
    }
```

Keep explicit user-triggered navigation scrolls unchanged.

- [x] **Step 5: Run diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatPerformancePolicy
```

Expected: PASS.

- [ ] **Step 6: Commit scroll throttling**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart \
  clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "feat(ui): avoid forced chat autoscroll under pressure"
```

---

### Task 7: Regression Tests for Rich Content After Completion

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/conversation_mermaid_display_test.dart`
- Modify: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- Test: same files

- [ ] **Step 1: Add regression assertion for Mermaid not hidden after completion**

In `clients/flutter/tastecode_ui/test/conversation_mermaid_display_test.dart`, add a test that creates an assistant message with Mermaid text and `deferRichContent = false`, then asserts the existing Mermaid/rich widget path appears. Use existing test helpers in that file. Include this assertion:

```dart
expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')), findsNothing);
```

- [ ] **Step 2: Add regression assertion for browser artifacts after completion**

In `clients/flutter/tastecode_ui/test/browser_preview_test.dart`, add or update an assistant artifact/browser-link test so the message has:

```dart
message.deferRichContent = false;
```

and assert:

```dart
expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')), findsNothing);
```

- [ ] **Step 3: Run rich content regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_mermaid_display_test.dart test/browser_preview_test.dart
```

Expected: PASS.

- [ ] **Step 4: Commit regression coverage**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/conversation_mermaid_display_test.dart \
  clients/flutter/tastecode_ui/test/browser_preview_test.dart
git commit -m "test(ui): preserve rich chat rendering after streaming"
```

---

### Task 8: Full Validation and Cleanup

**Files:**
- Potentially modify any file touched above only to fix analyzer/test failures.
- Test: Flutter test suite subset plus analyzer.

- [ ] **Step 1: Format Dart files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/data/chat_performance_diagnostics.dart \
  lib/src/data/runtime_models.dart \
  lib/src/app/taste_code_home.dart \
  lib/src/app/taste_code_home_turn_text.dart \
  lib/src/app/taste_code_home_turn_events.dart \
  lib/src/app/taste_code_home_content.dart \
  lib/src/components/conversation_message.dart \
  test/chat_performance_diagnostics_test.dart \
  test/conversation_cheap_streaming_test.dart \
  test/conversation_mermaid_display_test.dart \
  test/browser_preview_test.dart
```

Expected: formatter completes without errors.

- [ ] **Step 2: Run targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart \
  test/conversation_cheap_streaming_test.dart \
  test/conversation_mermaid_display_test.dart \
  test/browser_preview_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only pre-existing warnings unrelated to touched files. If analyzer reports touched-file errors, fix them before continuing.

- [ ] **Step 4: Inspect final diff for privacy and scope**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff -- clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart \
  clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart \
  clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart \
  clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart \
  clients/flutter/tastecode_ui/test/conversation_mermaid_display_test.dart \
  clients/flutter/tastecode_ui/test/browser_preview_test.dart
```

Verify:
- No diagnostics log message text, prompt text, tool result bodies, or artifact contents.
- Normal-pressure behavior still routes through existing rich rendering.
- `deferRichContent` is cleared on terminal turn paths.
- Active/running/queued/waiting chats are protected from detail eviction.

- [ ] **Step 5: Commit final validation fixes**

If Step 3 or Step 4 required fixes:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui
git commit -m "fix(ui): validate long chat performance layer"
```

If no fixes were required, do not create an empty commit.

---

## Self-Review

**Spec coverage:**
- Pure policy: Task 1.
- Adaptive detail cache with active/running/queued/waiting protection: Task 2.
- Diagnostics for pressure, cheap streaming activations, and evictions: Task 3.
- Active streaming flush cadence and display-only cheap mode: Task 4.
- Cheap latest-assistant renderer and rich upgrade after completion: Task 5.
- Scroll follow behavior that avoids forcing viewport down: Task 6.
- Rich content preservation for Mermaid/browser artifacts: Task 7.
- Validation and privacy review: Task 8.

**Placeholder scan:** No task uses placeholder implementation language. Each code step names concrete files, code, commands, and expected results.

**Type consistency:** `ChatPerformancePolicy`, `ChatPerformanceDecision`, `ChatPerformancePressure`, `ChatMessage.deferRichContent`, `ConversationStore.detailEvictionCount`, and `ChatPerformanceProbe.recordPolicyDecision` are introduced before later tasks use them.
