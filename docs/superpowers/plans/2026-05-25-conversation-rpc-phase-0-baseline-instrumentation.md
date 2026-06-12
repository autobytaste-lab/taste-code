# Conversation RPC Phase 0 Baseline Instrumentation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add privacy-safe baseline diagnostics for the current Flutter legacy chat flow so later conversation RPC migration phases can be compared without changing behavior.

**Architecture:** Extend the existing `ChatPerformanceSnapshot`, `ChatPerformanceProbe`, and diagnostics tests in `clients/flutter/tastecode_ui`. Add small trace helpers for per-turn and hydration timing, then wire them into existing turn stream/event/history paths as observational logging only. All log fields must be counts, durations, booleans, IDs, and enum/status strings; never raw prompt, assistant, reasoning, tool, path, or event JSON content.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui` app mixin files, existing debug logging via `debugPrint` and `TASTECODE_CHAT_PERF` gating.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
  - Add `displayElementCountEstimate` to `ChatPerformanceSnapshot`.
  - Add `ChatTurnPerformanceTrace` for per-live-turn metrics.
  - Add `ChatHydrationPerformanceTrace` for history load/replay metrics.
  - Add focused `ChatPerformanceProbe` methods for turn/hydration/reconnect baseline logs.
- Modify: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - Add unit tests for snapshot display element count, turn trace metrics, hydration trace metrics, and privacy-safe log fields.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
  - Create/finalize per-turn traces in `_runQueuedInputForChat`.
  - Record reconnect attempts/resume state in `_streamTurnWithConnectionRetry` without changing retry behavior.
  - Log queue depth when queueing/running queued turns.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Record every runtime event and terminal event into the active turn trace.
  - Count hydration-buffered events where existing buffering happens.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
  - Record text chunk count/chars and first-token timing from `_queueAssistantText` before existing buffering behavior.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Replace ad hoc hydration timing fields with `ChatHydrationPerformanceTrace` and include display element/replay counts.

Do not modify Go code, server endpoints, stream payloads, queue semantics, flush cadence, or rendering behavior for this Phase 0 implementation.

---

### Task 1: Extend Snapshot Diagnostics With Display Element Count

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Add failing tests for display element count and privacy**

Append this test to the `ChatPerformanceSnapshot` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
    test('fromChat estimates display elements without content', () {
      final chat = ChatConversation(id: 'chat-elements', title: 'Private')
        ..busy = true;
      chat.messages.add(ChatMessage.user('secret prompt'));
      final assistant = ChatMessage.assistant('secret assistant body');
      assistant.displayElements.add(
        const ConversationDisplayElement.text('secret display text'),
      );
      assistant.displayElements.add(
        ConversationDisplayElement.tool(
          RuntimeTool(
            id: 'tool-secret',
            name: 'bash',
            status: 'done',
            input: 'cat secret.txt',
            output: 'secret output',
          ),
        ),
      );
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;

      final snapshot = ChatPerformanceSnapshot.fromChat(chat);

      expect(snapshot.displayElementCountEstimate, 2);
      expect(snapshot.toLogFields()['displayElementCountEstimate'], 2);
      final logLine = snapshot.toLogFields().toString();
      expect(logLine, isNot(contains('secret prompt')));
      expect(logLine, isNot(contains('secret assistant body')));
      expect(logLine, isNot(contains('secret display text')));
      expect(logLine, isNot(contains('cat secret.txt')));
      expect(logLine, isNot(contains('secret output')));
    });
```

If the exact constructor names differ, inspect `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart` and adjust only the constructors in the test; keep the assertions and privacy intent unchanged.

- [ ] **Step 2: Run the targeted test and verify it fails**

Run from the Flutter project directory:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart --plain-name 'fromChat estimates display elements without content'
```

Expected: FAIL because `displayElementCountEstimate` is not defined yet or is not present in `toLogFields()`.

- [ ] **Step 3: Add `displayElementCountEstimate` to `ChatPerformanceSnapshot`**

In `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, update the `ChatPerformanceSnapshot` constructor, `empty` constructor, `fromChat` factory, fields, and `toLogFields()`.

Add the constructor parameter:

```dart
    required this.displayElementCountEstimate,
```

Add the `empty` default:

```dart
    this.displayElementCountEstimate = 0,
```

Add the optional `fromChat` parameter:

```dart
    int displayElementCountEstimate = 0,
```

Inside `fromChat`, compute the value before returning:

```dart
    final estimatedDisplayElements = displayElementCountEstimate > 0
        ? displayElementCountEstimate
        : _estimateDisplayElementPressure(chat);
```

Pass it to the returned snapshot:

```dart
      displayElementCountEstimate: estimatedDisplayElements,
```

Add the field:

```dart
  final int displayElementCountEstimate;
```

Add it to `toLogFields()`:

```dart
      'displayElementCountEstimate': displayElementCountEstimate,
```

Add this helper near the existing estimate helpers:

```dart
int _estimateDisplayElementPressure(ChatConversation chat) {
  var elements = 0;
  for (final message in chat.messages) {
    elements += message.displayElements.length;
  }
  return elements;
}
```

Update any `const ChatPerformanceSnapshot(...)` calls in tests by adding:

```dart
        displayElementCountEstimate: 0,
```

- [ ] **Step 4: Run the snapshot diagnostics tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatPerformanceSnapshot
```

Expected: PASS.

- [ ] **Step 5: Commit Task 1**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): add chat display element baseline metric"
```

---

### Task 2: Add Per-Turn Performance Trace

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Add failing tests for turn trace counters, timings, and privacy**

Append this new group after the `ChatPerformanceSnapshot` group in `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
  group('ChatTurnPerformanceTrace', () {
    test('records event counts text chunks first token and terminal timing', () {
      final trace = ChatTurnPerformanceTrace(
        chatId: 'chat-turn',
        queuedInputId: 7,
        startedAt: DateTime.utc(2026, 5, 25, 12),
      );

      trace.recordRuntimeEvent(
        'start',
        at: DateTime.utc(2026, 5, 25, 12, 0, 0, 10),
      );
      trace.recordRuntimeEvent(
        'text',
        at: DateTime.utc(2026, 5, 25, 12, 0, 0, 20),
      );
      trace.recordTextChunk(
        'secret first chunk',
        at: DateTime.utc(2026, 5, 25, 12, 0, 0, 20),
      );
      trace.recordRuntimeEvent(
        'text',
        at: DateTime.utc(2026, 5, 25, 12, 0, 0, 40),
      );
      trace.recordTextChunk(
        'second secret chunk',
        at: DateTime.utc(2026, 5, 25, 12, 0, 0, 40),
      );
      trace.recordTerminal(
        'done',
        at: DateTime.utc(2026, 5, 25, 12, 0, 1),
      );

      final fields = trace.toLogFields(
        queueDepth: 2,
        snapshot: const ChatPerformanceSnapshot.empty(
          activeChatId: 'chat-turn',
          displayElementCountEstimate: 3,
        ),
      );

      expect(fields['chatId'], 'chat-turn');
      expect(fields['queuedInputId'], 7);
      expect(fields['runtimeEventCount'], 3);
      expect(fields['textChunkCount'], 2);
      expect(fields['totalTextChunkChars'],
          'secret first chunk'.length + 'second secret chunk'.length);
      expect(fields['averageTextChunkChars'], 17);
      expect(fields['timeToFirstTokenMs'], 20);
      expect(fields['timeToFinalResponseMs'], 1000);
      expect(fields['terminalEventType'], 'done');
      expect(fields['completed'], isTrue);
      expect(fields['errored'], isFalse);
      expect(fields['stopped'], isFalse);
      expect(fields['queueDepth'], 2);
      expect(fields['displayElementCountEstimate'], 3);
      expect(fields.toString(), isNot(contains('secret')));
    });

    test('records first token only once and classifies error and stopped', () {
      final errorTrace = ChatTurnPerformanceTrace(
        chatId: 'chat-error',
        queuedInputId: 1,
        startedAt: DateTime.utc(2026, 5, 25, 12),
      );
      errorTrace.recordTextChunk(
        'secret one',
        at: DateTime.utc(2026, 5, 25, 12, 0, 0, 30),
      );
      errorTrace.recordTextChunk(
        'secret two',
        at: DateTime.utc(2026, 5, 25, 12, 0, 0, 60),
      );
      errorTrace.recordTerminal(
        'error',
        at: DateTime.utc(2026, 5, 25, 12, 0, 2),
      );

      final errorFields = errorTrace.toLogFields();
      expect(errorFields['timeToFirstTokenMs'], 30);
      expect(errorFields['timeToFinalResponseMs'], 2000);
      expect(errorFields['completed'], isFalse);
      expect(errorFields['errored'], isTrue);
      expect(errorFields['stopped'], isFalse);
      expect(errorFields.toString(), isNot(contains('secret')));

      final stoppedTrace = ChatTurnPerformanceTrace(
        chatId: 'chat-stopped',
        queuedInputId: 2,
        startedAt: DateTime.utc(2026, 5, 25, 12),
      );
      stoppedTrace.recordTerminal(
        'stopped',
        at: DateTime.utc(2026, 5, 25, 12, 0, 3),
      );
      final stoppedFields = stoppedTrace.toLogFields();
      expect(stoppedFields['completed'], isFalse);
      expect(stoppedFields['errored'], isFalse);
      expect(stoppedFields['stopped'], isTrue);
    });
  });
```

- [ ] **Step 2: Run the targeted trace tests and verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatTurnPerformanceTrace
```

Expected: FAIL because `ChatTurnPerformanceTrace` does not exist yet.

- [ ] **Step 3: Implement `ChatTurnPerformanceTrace`**

Add this class in `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, after `ChatPerformanceSnapshot` helpers and before policy classes:

```dart
class ChatTurnPerformanceTrace {
  ChatTurnPerformanceTrace({
    required this.chatId,
    required this.queuedInputId,
    DateTime? startedAt,
  }) : startedAt = startedAt ?? DateTime.now();

  final String chatId;
  final int queuedInputId;
  final DateTime startedAt;

  DateTime? _firstTokenAt;
  DateTime? _terminalAt;
  String _terminalEventType = '';
  int _runtimeEventCount = 0;
  int _textChunkCount = 0;
  int _totalTextChunkChars = 0;
  int _reconnectAttemptCount = 0;
  int _resumeAttemptCount = 0;

  void recordRuntimeEvent(String eventType, {DateTime? at}) {
    _runtimeEventCount += 1;
    if (_isTerminalEvent(eventType)) {
      recordTerminal(eventType, at: at);
    }
  }

  void recordTextChunk(String text, {DateTime? at}) {
    if (text.isEmpty) {
      return;
    }
    _textChunkCount += 1;
    _totalTextChunkChars += text.length;
    _firstTokenAt ??= at ?? DateTime.now();
  }

  void recordReconnectAttempt({required bool resume}) {
    _reconnectAttemptCount += 1;
    if (resume) {
      _resumeAttemptCount += 1;
    }
  }

  void recordTerminal(String eventType, {DateTime? at}) {
    if (_terminalAt != null) {
      return;
    }
    _terminalEventType = eventType;
    _terminalAt = at ?? DateTime.now();
  }

  bool get hasTerminal => _terminalAt != null;

  Map<String, Object> toLogFields({
    int queueDepth = 0,
    ChatPerformanceSnapshot? snapshot,
  }) {
    final firstTokenAt = _firstTokenAt;
    final terminalAt = _terminalAt;
    final fields = <String, Object>{
      'chatId': chatId,
      'queuedInputId': queuedInputId,
      'runtimeEventCount': _runtimeEventCount,
      'textChunkCount': _textChunkCount,
      'totalTextChunkChars': _totalTextChunkChars,
      'averageTextChunkChars': _textChunkCount == 0
          ? 0
          : (_totalTextChunkChars / _textChunkCount).round(),
      'timeToFirstTokenMs': firstTokenAt == null
          ? -1
          : firstTokenAt.difference(startedAt).inMilliseconds,
      'timeToFinalResponseMs': terminalAt == null
          ? -1
          : terminalAt.difference(startedAt).inMilliseconds,
      'terminalEventType': _terminalEventType,
      'completed': _terminalEventType == 'done',
      'errored': _terminalEventType == 'error',
      'stopped': _terminalEventType == 'stopped',
      'queueDepth': queueDepth,
      'reconnectAttemptCount': _reconnectAttemptCount,
      'resumeAttemptCount': _resumeAttemptCount,
    };
    final snapshotFields = snapshot?.toLogFields();
    if (snapshotFields != null) {
      for (final entry in snapshotFields.entries) {
        if (entry.key == 'activeChatId') {
          continue;
        }
        fields[entry.key] = entry.value;
      }
    }
    return fields;
  }
}

bool _isTerminalEvent(String eventType) {
  return eventType == 'done' || eventType == 'error' || eventType == 'stopped';
}
```

- [ ] **Step 4: Run the turn trace tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatTurnPerformanceTrace
```

Expected: PASS.

- [ ] **Step 5: Commit Task 2**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): add chat turn baseline trace"
```

---

### Task 3: Add Hydration Performance Trace

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Add failing tests for hydration trace and privacy**

Append this group after `ChatTurnPerformanceTrace` tests:

```dart
  group('ChatHydrationPerformanceTrace', () {
    test('records duration replay counts final counts and safe snapshot fields', () {
      final trace = ChatHydrationPerformanceTrace(
        chatId: 'chat-hydrate',
        startedAt: DateTime.utc(2026, 5, 25, 12),
      );
      trace.recordBufferedEvent();
      trace.recordBufferedEvent();
      trace.recordReplayedEvent();
      trace.finish(
        messageCount: 5,
        displayElementCount: 4,
        snapshot: const ChatPerformanceSnapshot.empty(
          activeChatId: 'chat-hydrate',
          cachedSummaryCount: 2,
          displayElementCountEstimate: 4,
        ),
        at: DateTime.utc(2026, 5, 25, 12, 0, 1, 500),
      );

      final fields = trace.toLogFields();

      expect(fields['chatId'], 'chat-hydrate');
      expect(fields['hydrationDurationMs'], 1500);
      expect(fields['bufferedEventCount'], 2);
      expect(fields['replayedEventCount'], 1);
      expect(fields['messageCount'], 5);
      expect(fields['displayElementCount'], 4);
      expect(fields['displayElementCountEstimate'], 4);
      expect(fields['cachedSummaryCount'], 2);
    });

    test('does not expose chat content in log fields', () {
      final chat = ChatConversation(id: 'chat-private', title: 'Private');
      chat.messages.add(ChatMessage.user('secret prompt'));
      chat.messages.add(ChatMessage.assistant('secret assistant'));
      final trace = ChatHydrationPerformanceTrace(
        chatId: chat.id,
        startedAt: DateTime.utc(2026, 5, 25, 12),
      );
      trace.finish(
        messageCount: chat.messages.length,
        displayElementCount: 0,
        snapshot: ChatPerformanceSnapshot.fromChat(chat),
        at: DateTime.utc(2026, 5, 25, 12, 0, 1),
      );

      final logLine = trace.toLogFields().toString();
      expect(logLine, isNot(contains('secret prompt')));
      expect(logLine, isNot(contains('secret assistant')));
    });
  });
```

- [ ] **Step 2: Run the targeted hydration trace tests and verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatHydrationPerformanceTrace
```

Expected: FAIL because `ChatHydrationPerformanceTrace` does not exist yet.

- [ ] **Step 3: Implement `ChatHydrationPerformanceTrace`**

Add this class in `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, near `ChatTurnPerformanceTrace`:

```dart
class ChatHydrationPerformanceTrace {
  ChatHydrationPerformanceTrace({
    required this.chatId,
    DateTime? startedAt,
  }) : startedAt = startedAt ?? DateTime.now();

  final String chatId;
  final DateTime startedAt;

  DateTime? _finishedAt;
  int _bufferedEventCount = 0;
  int _replayedEventCount = 0;
  int _messageCount = 0;
  int _displayElementCount = 0;
  ChatPerformanceSnapshot? _snapshot;

  void recordBufferedEvent() {
    _bufferedEventCount += 1;
  }

  void recordReplayedEvent() {
    _replayedEventCount += 1;
  }

  void finish({
    required int messageCount,
    required int displayElementCount,
    ChatPerformanceSnapshot? snapshot,
    DateTime? at,
  }) {
    _finishedAt ??= at ?? DateTime.now();
    _messageCount = messageCount;
    _displayElementCount = displayElementCount;
    _snapshot = snapshot;
  }

  Map<String, Object> toLogFields() {
    final finishedAt = _finishedAt;
    final fields = <String, Object>{
      'chatId': chatId,
      'hydrationDurationMs': finishedAt == null
          ? -1
          : finishedAt.difference(startedAt).inMilliseconds,
      'bufferedEventCount': _bufferedEventCount,
      'replayedEventCount': _replayedEventCount,
      'messageCount': _messageCount,
      'displayElementCount': _displayElementCount,
    };
    final snapshotFields = _snapshot?.toLogFields();
    if (snapshotFields != null) {
      for (final entry in snapshotFields.entries) {
        if (entry.key == 'activeChatId' || entry.key == 'messageCount') {
          continue;
        }
        fields[entry.key] = entry.value;
      }
    }
    return fields;
  }
}
```

- [ ] **Step 4: Run the hydration trace tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart --plain-name ChatHydrationPerformanceTrace
```

Expected: PASS.

- [ ] **Step 5: Commit Task 3**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): add chat hydration baseline trace"
```

---

### Task 4: Add Probe Logging Methods for Baseline Records

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`

- [ ] **Step 1: Add failing tests for probe baseline logging**

Append this group near existing `ChatPerformanceProbe` tests:

```dart
  group('ChatPerformanceProbe baseline records', () {
    test('logs turn baseline when enabled without content', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );
      final trace = ChatTurnPerformanceTrace(
        chatId: 'chat-log',
        queuedInputId: 9,
        startedAt: DateTime.utc(2026, 5, 25, 12),
      );
      trace.recordRuntimeEvent('text');
      trace.recordTextChunk('secret chunk');
      trace.recordTerminal(
        'done',
        at: DateTime.utc(2026, 5, 25, 12, 0, 1),
      );

      probe.recordTurnBaseline(
        trace,
        queueDepth: 1,
        snapshot: const ChatPerformanceSnapshot.empty(activeChatId: 'chat-log'),
      );

      expect(logs, hasLength(1));
      expect(logs.single, contains('chat_perf.turn_baseline'));
      expect(logs.single, contains('runtimeEventCount'));
      expect(logs.single, contains('timeToFinalResponseMs'));
      expect(logs.single, isNot(contains('secret')));
    });

    test('does not log baseline records when disabled', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(enabled: false, logSink: logs.add);
      final turnTrace = ChatTurnPerformanceTrace(
        chatId: 'chat-disabled',
        queuedInputId: 1,
      );
      final hydrationTrace = ChatHydrationPerformanceTrace(
        chatId: 'chat-disabled',
      );

      probe.recordTurnBaseline(turnTrace);
      probe.recordHydrationBaseline(hydrationTrace);
      probe.recordReconnectBaseline(
        chatId: 'chat-disabled',
        attempt: 1,
        maxAttempts: 5,
        resume: true,
      );
      probe.recordQueueDepth(chatId: 'chat-disabled', queueDepth: 2);

      expect(logs, isEmpty);
    });

    test('logs hydration reconnect and queue baseline records', () {
      final logs = <String>[];
      final probe = ChatPerformanceProbe(
        enabled: true,
        logSink: logs.add,
        logEvery: 1,
      );
      final hydrationTrace = ChatHydrationPerformanceTrace(
        chatId: 'chat-hydration-log',
        startedAt: DateTime.utc(2026, 5, 25, 12),
      );
      hydrationTrace.recordBufferedEvent();
      hydrationTrace.finish(
        messageCount: 3,
        displayElementCount: 2,
        at: DateTime.utc(2026, 5, 25, 12, 0, 1),
      );

      probe.recordHydrationBaseline(hydrationTrace);
      probe.recordReconnectBaseline(
        chatId: 'chat-hydration-log',
        attempt: 2,
        maxAttempts: 5,
        resume: true,
      );
      probe.recordQueueDepth(
        chatId: 'chat-hydration-log',
        queueDepth: 4,
      );

      expect(logs[0], contains('chat_perf.hydration_baseline'));
      expect(logs[1], contains('chat_perf.reconnect_baseline'));
      expect(logs[1], contains('resume: true'));
      expect(logs[2], contains('chat_perf.queue_depth'));
      expect(logs[2], contains('queueDepth: 4'));
    });
  });
```

- [ ] **Step 2: Run the probe logging tests and verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart --plain-name 'ChatPerformanceProbe baseline records'
```

Expected: FAIL because the new probe methods do not exist yet.

- [ ] **Step 3: Implement focused probe methods**

In `ChatPerformanceProbe` in `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`, add these public methods:

```dart
  void recordTurnBaseline(
    ChatTurnPerformanceTrace trace, {
    int queueDepth = 0,
    ChatPerformanceSnapshot? snapshot,
  }) {
    if (!enabled) {
      return;
    }
    _logSink(
      'chat_perf.turn_baseline ${trace.toLogFields(
        queueDepth: queueDepth,
        snapshot: snapshot,
      )}',
    );
  }

  void recordHydrationBaseline(ChatHydrationPerformanceTrace trace) {
    if (!enabled) {
      return;
    }
    _logSink('chat_perf.hydration_baseline ${trace.toLogFields()}');
  }

  void recordReconnectBaseline({
    required String chatId,
    required int attempt,
    required int maxAttempts,
    required bool resume,
  }) {
    if (!enabled) {
      return;
    }
    _logSink('chat_perf.reconnect_baseline ${<String, Object>{
      'chatId': chatId,
      'attempt': attempt,
      'maxAttempts': maxAttempts,
      'resume': resume,
    }}');
  }

  void recordQueueDepth({
    required String chatId,
    required int queueDepth,
  }) {
    if (!enabled) {
      return;
    }
    _logSink('chat_perf.queue_depth ${<String, Object>{
      'chatId': chatId,
      'queueDepth': queueDepth,
    }}');
  }
```

Keep the existing `recordHistoryHydration` method for compatibility during this task; integration cleanup happens later.

- [ ] **Step 4: Run the probe logging tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart --plain-name 'ChatPerformanceProbe baseline records'
```

Expected: PASS.

- [ ] **Step 5: Commit Task 4**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): log chat baseline diagnostics"
```

---

### Task 5: Wire Per-Turn Baseline Trace Into Existing Turn Flow

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`

- [ ] **Step 1: Locate state field area and add active trace storage**

Open `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart` or the file containing `_TasteCodeHomeState` fields. Find nearby performance fields such as `_chatPerformanceProbe`, `_chatPerformanceGovernor`, `_pendingAssistantText`, or `_streamTextFlushTimer`.

Add this field to `_TasteCodeHomeState`:

```dart
  final Map<String, ChatTurnPerformanceTrace> _activeTurnPerformanceTraces =
      <String, ChatTurnPerformanceTrace>{};
```

If `_TasteCodeHomeState` fields are split into another part file, add it next to `_pendingAssistantText` so turn text/event code can access it.

- [ ] **Step 2: Start a trace when a queued input begins running**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`, inside `_runQueuedInputForChat`, immediately after `_mutateChatAndSummary(...)` that marks `chat.busy = true` and before `_syncTurnElapsedTimer();`, add:

```dart
    final turnTrace = ChatTurnPerformanceTrace(
      chatId: chat.id,
      queuedInputId: queued.id,
    );
    _activeTurnPerformanceTraces[chat.id] = turnTrace;
    _chatPerformanceProbe.recordQueueDepth(
      chatId: chat.id,
      queueDepth: chat.queuedInputs.length,
    );
```

This creates diagnostics after existing state mutation. It does not alter the mutation.

- [ ] **Step 3: Record event counts in `_applyEventToChat`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, at the start of `_applyEventToChat(ChatConversation chat, RuntimeEvent event)`, before the hydration-buffering check, add:

```dart
    _activeTurnPerformanceTraces[chat.id]?.recordRuntimeEvent(event.type);
```

Do not move existing buffering or event handling logic.

- [ ] **Step 4: Record text chunk metrics in `_queueAssistantText`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, at the start of `_queueAssistantText(ChatConversation chat, String text)`, immediately after the existing empty-text return, add:

```dart
    _activeTurnPerformanceTraces[chat.id]?.recordTextChunk(text);
```

Keep this before active/inactive branching so inactive active-turn text is counted too.

- [ ] **Step 5: Record terminal fallback and log final baseline in `finally`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`, inside `_runQueuedInputForChat` `finally`, after `_mutateChatAndSummary(...)` completes and before `_syncTurnElapsedTimer();`, add:

```dart
        final finishedTrace = _activeTurnPerformanceTraces.remove(chat.id);
        if (finishedTrace != null) {
          if (!finishedTrace.hasTerminal) {
            finishedTrace.recordTerminal(
              chat.stopRequested || chat.status == 'stopped'
                  ? 'stopped'
                  : chat.status == 'error'
                      ? 'error'
                      : 'done',
            );
          }
          _chatPerformanceProbe.recordTurnBaseline(
            finishedTrace,
            queueDepth: chat.queuedInputs.length,
            snapshot: _chatPerformanceSnapshotFor(chat),
          );
        }
```

If `chat.stopRequested` has already been reset before this point, rely on `chat.status == 'stopped'` as shown.

- [ ] **Step 6: Log queue depth when enqueueing behind a busy turn**

In `_queueInputForActiveChat`, after the existing `_setHomeState(...)` block and before `if (chat.busy)`, add:

```dart
    _chatPerformanceProbe.recordQueueDepth(
      chatId: chat.id,
      queueDepth: chat.queuedInputs.length,
    );
```

- [ ] **Step 7: Record reconnect attempts in `_streamTurnWithConnectionRetry`**

In `_streamTurnWithConnectionRetry`, after each `attempt += 1;` and after `resume = ...;` is assigned, add both trace and probe records:

```dart
        _activeTurnPerformanceTraces[chat.id]
            ?.recordReconnectAttempt(resume: resume);
        _chatPerformanceProbe.recordReconnectBaseline(
          chatId: chat.id,
          attempt: attempt,
          maxAttempts: maxAttempts,
          resume: resume,
        );
```

Apply this in both retry branches: the branch after a non-terminal stream close and the `catch` branch for connection errors.

- [ ] **Step 8: Run analyzer for touched Flutter code**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: no new analyzer errors from the instrumentation changes.

- [ ] **Step 9: Run diagnostics tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 10: Commit Task 5**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): instrument legacy chat turn baseline"
```

---

### Task 6: Wire Hydration Baseline Trace Into Chat History Flow

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart` or state field part file
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`

- [ ] **Step 1: Add active hydration trace storage**

Near `_activeTurnPerformanceTraces`, add:

```dart
  final Map<String, ChatHydrationPerformanceTrace> _hydrationPerformanceTraces =
      <String, ChatHydrationPerformanceTrace>{};
```

- [ ] **Step 2: Start hydration trace in `_hydrateProjectChat`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, replace:

```dart
    final hydrationStartedAt = DateTime.now();
```

with:

```dart
    final hydrationTrace = ChatHydrationPerformanceTrace(chatId: chatId);
    _hydrationPerformanceTraces[chatId] = hydrationTrace;
```

- [ ] **Step 3: Finish and log hydration trace on successful hydration**

In `_hydrateProjectChat`, replace the existing `retainedTextChars` and `recordHistoryHydration(...)` block with:

```dart
      final hydrationSnapshot = ChatPerformanceSnapshot.fromChat(
        detail.chat,
        hydratedConversationCount: _conversationStore.hydratedCount,
        cachedSummaryCount: _conversationStore.summaryCount,
      );
      hydrationTrace.finish(
        messageCount: detail.chat.messages.length,
        displayElementCount: hydrationSnapshot.displayElementCountEstimate,
        snapshot: hydrationSnapshot,
      );
      _chatPerformanceProbe.recordHydrationBaseline(hydrationTrace);
```

If `_conversationStore.hydratedCount` or `_conversationStore.summaryCount` do not exist, use the existing values from `_chatPerformanceSnapshotFor(detail.chat)` instead:

```dart
      final hydrationSnapshot = _chatPerformanceSnapshotFor(detail.chat);
```

The fallback is acceptable because it uses existing app aggregation and does not change behavior.

- [ ] **Step 4: Count buffered hydration events**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, find `_bufferHydrationEvent(chat, event)` or the function that appends to `_hydrationBufferedEvents`.

After the existing buffer append, add:

```dart
    _hydrationPerformanceTraces[chat.id]?.recordBufferedEvent();
```

Do not change the buffering condition or replay order.

- [ ] **Step 5: Count replayed hydration events**

In `taste_code_home_turn_events.dart` or `taste_code_home_chat_history.dart`, find `_replayBufferedHydrationEvents(...)`.

Inside the loop that applies each buffered event, immediately before or after the existing event application call, add:

```dart
      _hydrationPerformanceTraces[chat.id]?.recordReplayedEvent();
```

Do not change filtering by sequence number.

- [ ] **Step 6: Clean up hydration trace on success and failure**

After `_replayBufferedHydrationEvents(...)` in the success path, add:

```dart
      _hydrationPerformanceTraces.remove(chatId);
```

In the catch path, before exiting after replay/removal handling, add:

```dart
      _hydrationPerformanceTraces.remove(chatId);
```

- [ ] **Step 7: Run analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: no new analyzer errors.

- [ ] **Step 8: Run diagnostics tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/chat_performance_diagnostics_test.dart
```

Expected: PASS.

- [ ] **Step 9: Commit Task 6**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): instrument chat hydration baseline"
```

---

### Task 7: Final Verification and Scope Guard

**Files:**
- Verify only; modify only if a test/analyzer failure identifies a direct issue in touched files.

- [ ] **Step 1: Run the full Flutter test suite for `tastecode_ui`**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test
```

Expected: PASS. If unrelated pre-existing failures appear, record the failing test names and rerun the diagnostics test file to confirm this change set is healthy.

- [ ] **Step 2: Run analyzer again**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: no new analyzer errors from the instrumentation changes.

- [ ] **Step 3: Verify no forbidden behavior changes were introduced**

Run this search:

```bash
git -C /Users/dev/autobytaste/taste-code diff --name-only HEAD~6..HEAD
```

Expected touched files are limited to:

```text
clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart
clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart
clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart
clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart
clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart
clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
```

If any Go files, API endpoint files, persistence files, or generated/build files appear, inspect them and revert unrelated changes before finalizing.

- [ ] **Step 4: Verify privacy constraints by searching new diagnostics code**

Run:

```bash
rg -n "rawInput|displayText|prompt|assistant\.text|tool\.output|event\.toJson|jsonEncode\(event|workspacePath" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
```

Expected: no new diagnostic log line includes prompt text, assistant text, tool output, raw event JSON, or workspace paths. Existing non-diagnostic uses may appear; inspect matches and confirm they are not inside `toLogFields()` or `record*Baseline()` logging.

- [ ] **Step 5: Commit any final direct fixes**

If Step 1-4 required direct fixes, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix(ui): finalize chat baseline instrumentation"
```

If no fixes were needed, do not create an empty commit.

---

## Self-Review

- Spec coverage: Tasks 1-4 define privacy-safe metrics and debug logging; Tasks 5-6 wire per-turn, text chunk, terminal, queue, reconnect, hydration, replay, and display element metrics into existing legacy flow; Task 7 verifies no backend/RPC/behavior scope creep.
- Placeholder scan: no TODO/TBD placeholders remain. Each code-changing step includes exact file paths, concrete code, and verification commands.
- Type consistency: `ChatTurnPerformanceTrace`, `ChatHydrationPerformanceTrace`, `displayElementCountEstimate`, `recordTurnBaseline`, `recordHydrationBaseline`, `recordReconnectBaseline`, and `recordQueueDepth` are defined before integration tasks use them.
