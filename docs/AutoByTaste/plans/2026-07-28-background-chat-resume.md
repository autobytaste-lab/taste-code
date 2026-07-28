# Background Chat Resume Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Resume a selected running background chat into the main conversation by showing partial local content immediately, hydrating missed persisted history, replaying buffered live events, and preserving partial content on hydration failure.

**Architecture:** Keep inactive chats on the compact summary path and keep full transcript work on explicit selection. Add focused model helpers for resume/error state and idempotent merge behavior, then wire existing `_openProjectHistory`, `_hydrateProjectChat`, `_refreshChatDisplayState`, and buffered event replay around those helpers. UI changes stay limited to the conversation surface banners and existing chat-history selection path.

**Tech Stack:** Flutter/Dart (`tastecode_ui` package), existing runtime chat models, existing chat history/display-state APIs, Flutter widget tests, Go web history tests only if metadata gaps are found.

---

## Scope check

The spec is one subsystem: background chat resume behavior for the existing chat UI/runtime history path. It does not require separate specs for storage, provider settings, workforce views, or new backend infrastructure.

## File structure

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`
  - Add pure helpers for resume state labels and hydration failure display behavior.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
  - Store a retryable hydration error on `ChatConversation` if not already stored there by existing `applyChatHydrationFailureState`.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
  - Add no new broad behavior; only use existing `id`, `seq`, `role`, `text`, and timestamps for merge tests.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart`
  - Add an idempotent helper that merges a hydrated `ConversationDetail` with an existing live/partial chat without duplicate rows.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Ensure explicit selection primes active state, preserves partial messages, tracks retryable hydration errors, hydrates latest history, and replays buffered events after `loadedThroughSeq`.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Keep buffering live events for hydrating active chats and summary-only updates for inactive chats; add tests around `seq` skipping.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Add a retry/error banner entry point if the active chat has a hydration error.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add pure model tests for inactive summary, resume merge, failure state, and retry clearing.
- Modify: `clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart`
  - Add focused Badger/display-state resume ordering tests.
- Modify: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
  - Add widget-level banner tests using `ConversationSurfaceTestHarness`.
- Optional modify after discovery: `go/internal/webui/chat_history_latest_test.go`, `go/internal/webui/chat_history_store.go`, `go/internal/webui/grpc_services.go`
  - Only if Flutter tests prove latest history lacks stable `loadedThroughSeq`, message IDs, or active turn metadata.

---

### Task 1: Add pure resume state and failure helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing tests for hydration status and failure preservation**

Append these tests to `clients/flutter/tastecode_ui/test/runtime_models_test.dart` inside a new `group('background chat resume state', () { ... })` block containing the full code below:

```dart
group('background chat resume state', () {
  test('loading status does not hide partial transcript', () {
    final chat = ChatConversation(id: 'chat-1', title: 'Chat')
      ..messages.add(ChatMessage.user('keep this prompt'))
      ..status = 'running'
      ..busy = true;

    markChatHydrationLoading(chat);

    expect(chat.messages.map((m) => m.text), ['keep this prompt']);
    expect(chat.status, 'loading recent activity');
    expect(chat.busy, isTrue);
  });

  test('failure state is retryable and preserves partial transcript', () {
    final chat = ChatConversation(id: 'chat-1', title: 'Chat')
      ..messages.add(ChatMessage.assistant('partial answer'))
      ..busy = true
      ..status = 'reasoning';

    applyChatHydrationFailureState(chat, 'network down');

    expect(chat.messages.map((m) => m.text), ['partial answer']);
    expect(chat.status, 'chat load failed');
    expect(chat.hydrationError, 'network down');
    expect(chat.hasRetryableHydrationError, isTrue);
    expect(chat.busy, isTrue);
  });

  test('clearing failure leaves transcript and running state intact', () {
    final chat = ChatConversation(id: 'chat-1', title: 'Chat')
      ..messages.add(ChatMessage.assistant('partial answer'))
      ..busy = true;
    applyChatHydrationFailureState(chat, 'timeout');

    clearChatHydrationFailureState(chat, resumedStatus: 'running');

    expect(chat.messages.map((m) => m.text), ['partial answer']);
    expect(chat.hydrationError, isEmpty);
    expect(chat.hasRetryableHydrationError, isFalse);
    expect(chat.status, 'running');
    expect(chat.busy, isTrue);
  });
});
```

- [ ] **Step 2: Run the failing tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'background chat resume state'
```

Expected: FAIL because `markChatHydrationLoading`, `clearChatHydrationFailureState`, `hydrationError`, or `hasRetryableHydrationError` is missing or incomplete.

- [ ] **Step 3: Implement the minimal model helpers**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`, add fields to `ChatConversation` near other runtime status fields if absent:

```dart
String hydrationError = '';

bool get hasRetryableHydrationError => hydrationError.trim().isNotEmpty;
```

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`, add pure helpers near `isTerminalConversationStatus`:

```dart
const String chatHydrationLoadingStatus = 'loading recent activity';
const String chatHydrationFailedStatus = 'chat load failed';

void markChatHydrationLoading(ChatConversation chat) {
  chat.hydrationError = '';
  chat.status = chatHydrationLoadingStatus;
}

void applyChatHydrationFailureState(ChatConversation chat, String error) {
  final message = error.trim();
  chat.hydrationError = message.isEmpty ? 'Unable to load chat history.' : message;
  chat.status = chatHydrationFailedStatus;
}

void clearChatHydrationFailureState(
  ChatConversation chat, {
  String resumedStatus = 'ready',
}) {
  chat.hydrationError = '';
  final status = resumedStatus.trim();
  chat.status = status.isEmpty ? 'ready' : status;
}
```

If `applyChatHydrationFailureState` already exists, replace its body with the behavior above rather than adding a duplicate function.

- [ ] **Step 4: Run the tests to verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'background chat resume state'
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add chat resume hydration state"
```

---

### Task 2: Add idempotent hydrated-detail merge behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart`

- [ ] **Step 1: Write failing pure merge tests**

Add this group to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
group('background chat resume merge', () {
  ChatMessage user(String text, int seq, {String id = ''}) =>
      ChatMessage.user(text, seq: seq, id: id.isEmpty ? 'u-$seq' : id);

  ChatMessage assistant(String text, int seq, {String id = ''}) =>
      ChatMessage.assistant(text, seq: seq, id: id.isEmpty ? 'a-$seq' : id);

  test('hydrated detail merges with partial live transcript without duplicates', () {
    final partial = ChatConversation(id: 'chat-1', title: 'Chat')
      ..messages.addAll([
        user('build it', 1, id: 'prompt'),
        assistant('partial live', 2, id: 'assistant'),
      ])
      ..busy = true
      ..status = 'running';

    final hydrated = ChatConversation(id: 'chat-1', title: 'Chat')
      ..messages.addAll([
        user('build it', 1, id: 'prompt'),
        assistant('partial live from disk', 2, id: 'assistant'),
      ])
      ..busy = true
      ..status = 'running';

    final merged = mergeHydratedResumeDetail(
      existing: partial,
      hydrated: ConversationDetail(chat: hydrated, hydratedThroughSeq: 2),
    );

    expect(merged.chat.messages.map((m) => m.id), ['prompt', 'assistant']);
    expect(merged.chat.messages.last.text, 'partial live');
    expect(merged.hydratedThroughSeq, 2);
    expect(merged.chat.busy, isTrue);
  });

  test('hydrated detail appends missing persisted messages in seq order', () {
    final partial = ChatConversation(id: 'chat-1', title: 'Chat')
      ..messages.add(user('first prompt', 1, id: 'u1'));
    final hydrated = ChatConversation(id: 'chat-1', title: 'Chat')
      ..messages.addAll([
        user('first prompt', 1, id: 'u1'),
        assistant('first answer', 2, id: 'a2'),
        user('second prompt', 3, id: 'u3'),
      ]);

    final merged = mergeHydratedResumeDetail(
      existing: partial,
      hydrated: ConversationDetail(chat: hydrated, hydratedThroughSeq: 3),
    );

    expect(merged.chat.messages.map((m) => m.text), [
      'first prompt',
      'first answer',
      'second prompt',
    ]);
    expect(merged.chat.messages.map((m) => m.seq), [1, 2, 3]);
  });
});
```

- [ ] **Step 2: Run the failing merge tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'background chat resume merge'
```

Expected: FAIL because `mergeHydratedResumeDetail` is missing.

- [ ] **Step 3: Implement the merge helper**

Add this helper to `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart` below `RuntimeConversationStore` or near existing reconciliation helpers:

```dart
ConversationDetail mergeHydratedResumeDetail({
  required ChatConversation existing,
  required ConversationDetail hydrated,
}) {
  final merged = hydrated.chat;
  final byKey = <String, ChatMessage>{};

  String keyFor(ChatMessage message) {
    final id = message.id.trim();
    if (id.isNotEmpty) return 'id:$id';
    if (message.seq > 0) return 'seq:${message.seq}:${message.role.name}';
    final created = message.createdAt?.toIso8601String() ?? '';
    return 'hash:${message.role.name}:$created:${message.text.hashCode}';
  }

  for (final message in merged.messages) {
    byKey[keyFor(message)] = message;
  }
  for (final message in existing.messages) {
    final key = keyFor(message);
    final hydratedMessage = byKey[key];
    if (hydratedMessage == null) {
      byKey[key] = message;
      continue;
    }
    if (message.text.length >= hydratedMessage.text.length ||
        message.tools.isNotEmpty ||
        !message.turnDone) {
      byKey[key] = message;
    }
  }

  final messages = byKey.values.toList();
  messages.sort((left, right) {
    if (left.seq > 0 && right.seq > 0) return left.seq.compareTo(right.seq);
    final leftTime = left.createdAt;
    final rightTime = right.createdAt;
    if (leftTime != null && rightTime != null) {
      return leftTime.compareTo(rightTime);
    }
    return 0;
  });

  merged
    ..messages
      ..clear()
      ..addAll(messages)
    ..activeSkills = existing.activeSkills
    ..queuedInputs = existing.queuedInputs
    ..activeTurnSubscription = existing.activeTurnSubscription
    ..stopRequested = existing.stopRequested
    ..activeInput = existing.activeInput
    ..AutoByTasteBootstrapped =
        existing.AutoByTasteBootstrapped || merged.AutoByTasteBootstrapped;

  if (existing.hasLiveWork || existing.busy) {
    merged
      ..busy = true
      ..status = existing.status.trim().isEmpty ? merged.status : existing.status
      ..activeAssistant = existing.activeAssistant ?? merged.activeAssistant;
  }

  clearChatHydrationFailureState(
    merged,
    resumedStatus: merged.busy ? merged.status : 'ready',
  );

  return ConversationDetail(
    chat: merged,
    hydratedThrough: hydrated.hydratedThrough,
    hydratedThroughSeq: hydrated.hydratedThroughSeq,
    originalMessageCount: hydrated.originalMessageCount,
    isFullyLoaded: hydrated.isFullyLoaded,
    lastAccessedAt: hydrated.lastAccessedAt,
  );
}
```

Adjust field names only if the local `ChatMessage` or `ConversationDetail` constructor names differ; keep the same behavior.

- [ ] **Step 4: Run merge and ordering tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'background chat resume merge'
flutter test test/chat_message_ordering_test.dart --plain-name 'Badger KV history hydration into main chat conversation'
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: merge hydrated background chat state"
```

---

### Task 3: Wire explicit selection to preserve partial content and retryable errors

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart`

- [ ] **Step 1: Add a failing selection/resume ordering test**

In `clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart`, add this test to the existing Badger hydration group:

```dart
test('12 resume merge keeps partial live assistant when persisted history is older', () {
  final existing = ChatConversation(id: 'chat-badger', title: 'Badger chat')
    ..messages.addAll([
      ChatMessage.user('build it', seq: 1, id: 'prompt'),
      ChatMessage.assistant('partial live text plus buffered',
          seq: 2, id: 'assistant-id'),
    ])
    ..busy = true
    ..status = 'running';

  final hydrated = hydrateMainChatFromBadgerJson(badgerDisplayState(
    running: true,
    status: 'running',
    loadedThroughSeq: 2,
    messages: [
      badgerMessage(role: 'user', text: 'build it', seq: 1, id: 'prompt'),
      badgerMessage(
        role: 'assistant',
        text: 'partial live text',
        seq: 2,
        id: 'assistant-id',
      ),
    ],
  ));

  final detail = mergeHydratedResumeDetail(
    existing: existing,
    hydrated: ConversationDetail(chat: hydrated, hydratedThroughSeq: 2),
  );

  expect(detail.chat.messages.map((m) => m.id), ['prompt', 'assistant-id']);
  expect(detail.chat.messages.last.text, 'partial live text plus buffered');
  expect(detail.chat.busy, isTrue);
  expect(detail.chat.status, 'running');
});
```

- [ ] **Step 2: Run the failing/resume ordering test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_message_ordering_test.dart --plain-name '12 resume merge keeps partial live assistant when persisted history is older'
```

Expected: PASS if Task 2 already handles it; otherwise FAIL and fix Task 2 before continuing.

- [ ] **Step 3: Use the merge helper inside `_hydrateProjectChat`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, replace the current manual `reconcileRefreshedChatInPlace` block inside `_hydrateProjectChat` after `ConversationDetail.fromProjectConversation(...)` with:

```dart
final existingLiveChat = _chatByIdAnyScope(chatId);
if (existingLiveChat != null) {
  detail = mergeHydratedResumeDetail(
    existing: existingLiveChat,
    hydrated: detail,
  );
}
```

In the `_setHomeState` block that starts hydration, replace:

```dart
if (showLoading && selected.messages.isEmpty) {
  selected.status = currentHydrationStatus;
}
```

with:

```dart
if (showLoading) {
  if (selected.messages.isEmpty) {
    selected.status = currentHydrationStatus;
  } else {
    markChatHydrationLoading(selected);
  }
}
```

This keeps partial messages visible while exposing loading state.

- [ ] **Step 4: Ensure failure preserves partial content**

In the `_hydrateProjectChat` catch block, keep the existing `applyChatHydrationFailureState(failed, error.toString())` call. Verify it no longer clears messages or `busy` state. If the helper is called for 404/no-message empty-chat failures, do not mark those as retryable errors; keep the existing no-messages special case.

- [ ] **Step 5: Run targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'background chat resume'
flutter test test/chat_message_ordering_test.dart --plain-name 'Badger KV history hydration into main chat conversation'
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: resume background chat hydration on selection"
```

---

### Task 4: Keep live events buffered during hydration and replay after persisted baseline

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart`

- [ ] **Step 1: Add a pure replay decision test**

Add to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
group('hydration buffered event replay', () {
  test('skips events at or below loadedThroughSeq and replays newer events', () {
    final events = [
      RuntimeEvent(type: 'text', seq: 2, text: 'old'),
      RuntimeEvent(type: 'text', seq: 3, text: 'new'),
      RuntimeEvent(type: 'done', seq: 4),
    ];

    final replayable = replayableHydrationEvents(
      events,
      loadedThroughSeq: 2,
    );

    expect(replayable.map((event) => event.seq), [3, 4]);
  });
});
```

- [ ] **Step 2: Run the failing replay decision test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'hydration buffered event replay'
```

Expected: FAIL because `replayableHydrationEvents` is missing.

- [ ] **Step 3: Add the pure replay helper**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`, add:

```dart
List<RuntimeEvent> replayableHydrationEvents(
  Iterable<RuntimeEvent> events, {
  required int loadedThroughSeq,
}) {
  final sorted = events.toList()
    ..sort((left, right) => left.seq.compareTo(right.seq));
  return [
    for (final event in sorted)
      if (event.seq <= 0 || event.seq > loadedThroughSeq) event,
  ];
}
```

Then update `_replayBufferedHydrationEvents` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart` to use it:

```dart
final replayable = replayableHydrationEvents(
  events,
  loadedThroughSeq: loadedThroughSeq,
);
final skipped = events.length - replayable.length;
for (final event in replayable) {
  replayed += 1;
  _applyEventToChat(chat, event);
}
```

Keep the existing performance probe call and pass the computed `skipped` count.

- [ ] **Step 4: Verify active hydrating events still update summaries**

Inspect `_shouldBufferHydrationEvent`, `_bufferHydrationEvent`, and `_applyHydratingEventToSummary` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`. Ensure the event path still:

```dart
if (_shouldBufferHydrationEvent(chat, event)) {
  _bufferHydrationEvent(chat, event);
  _applyHydratingEventToSummary(chat, event);
  return;
}
```

If that exact sequence is not present, add it at the start of the per-event application method before full active transcript mutation.

- [ ] **Step 5: Run targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'hydration buffered event replay'
flutter test test/chat_message_ordering_test.dart --plain-name 'Badger KV history hydration into main chat conversation'
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: replay buffered hydration events safely"
```

---

### Task 5: Add loading and retry/error banners to the main conversation surface

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart` if the surface constructor needs a retry callback
- Test: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`

- [ ] **Step 1: Write failing widget tests for loading and failure banners**

Add to `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`:

```dart
testWidgets('resume hydration loading banner preserves partial message', (tester) async {
  await tester.pumpWidget(
    MaterialApp(
      home: ConversationSurfaceTestHarness(
        messages: [ChatMessage.assistant('partial answer')],
        status: chatHydrationLoadingStatus,
        busy: true,
      ),
    ),
  );

  expect(find.text('partial answer'), findsOneWidget);
  expect(find.text('Loading recent activity…'), findsOneWidget);
});

testWidgets('resume hydration error banner preserves partial message and offers retry', (tester) async {
  final chat = ChatConversation(id: 'chat-1', title: 'Chat')
    ..messages.add(ChatMessage.assistant('partial answer'));
  applyChatHydrationFailureState(chat, 'network down');

  var retried = false;
  await tester.pumpWidget(
    MaterialApp(
      home: ConversationSurfaceTestHarness(
        messages: chat.messages,
        status: chat.status,
        hydrationError: chat.hydrationError,
        onRetryHydration: () {
          retried = true;
        },
      ),
    ),
  );

  expect(find.text('partial answer'), findsOneWidget);
  expect(find.textContaining('Could not load recent activity'), findsOneWidget);
  await tester.tap(find.text('Retry'));
  expect(retried, isTrue);
});
```

If `ConversationSurfaceTestHarness` currently lacks `hydrationError` or `onRetryHydration`, extend only the harness and corresponding surface constructor parameters needed by these tests.

- [ ] **Step 2: Run the failing widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --plain-name 'resume hydration'
```

Expected: FAIL because the banners or harness parameters are missing.

- [ ] **Step 3: Implement the banners**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`, add a small widget near other conversation status widgets:

```dart
class _ChatResumeBanner extends StatelessWidget {
  const _ChatResumeBanner({
    required this.status,
    required this.hydrationError,
    required this.onRetry,
  });

  final String status;
  final String hydrationError;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final error = hydrationError.trim();
    final loading = status == chatHydrationLoadingStatus;
    if (!loading && error.isEmpty) return const SizedBox.shrink();
    return Container(
      key: const ValueKey('chat-resume-banner'),
      margin: const EdgeInsets.fromLTRB(12, 8, 12, 4),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: palette.elevatedPanel,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: palette.line.withValues(alpha: 0.72)),
      ),
      child: Row(
        children: [
          Icon(
            loading ? Icons.sync_rounded : Icons.warning_amber_rounded,
            size: 16,
            color: loading ? palette.blue : palette.orange,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              loading
                  ? 'Loading recent activity…'
                  : 'Could not load recent activity. ${error.isEmpty ? '' : error}',
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: palette.text,
                    fontWeight: FontWeight.w600,
                  ),
            ),
          ),
          if (!loading && onRetry != null)
            TextButton(
              onPressed: onRetry,
              child: const Text('Retry'),
            ),
        ],
      ),
    );
  }
}
```

Render `_ChatResumeBanner` above the message list for the active conversation, passing:

```dart
status: activeChat.status,
hydrationError: activeChat.hydrationError,
onRetry: activeChat.hasRetryableHydrationError
    ? () => unawaited(_hydrateProjectChat(ProjectChatHistoryItem.fromChat(activeChat, active: true)))
    : null,
```

If `ProjectChatHistoryItem.fromChat` is not available at this call site, add a private `_retryHydrateActiveChat()` method in `taste_code_home_chat_history.dart` that builds the item from `_activeChat` and calls `_hydrateProjectChat`.

- [ ] **Step 4: Run widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart --plain-name 'resume hydration'
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: show background chat resume banners"
```

---

### Task 6: Verify backend history metadata and add tests only if needed

**Files:**
- Optional modify: `go/internal/webui/chat_history_latest_test.go`
- Optional modify: `go/internal/webui/chat_history_store.go`
- Optional modify: `go/internal/webui/grpc_services.go`
- Test: `go/internal/webui/chat_history_latest_test.go`

- [ ] **Step 1: Run existing backend history tests first**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'Test.*ChatHistory|Test.*Latest' -count=1
```

Expected: PASS. If this fails before Flutter integration changes, fix the existing failing assertion only if it blocks the resume metadata requirements.

- [ ] **Step 2: Inspect the latest-history JSON emitted by tests**

Check whether latest history/display-state responses already include:

```json
{
  "chatId": "stable-chat-id",
  "running": true,
  "status": "running",
  "loadedThroughSeq": 42,
  "messages": [
    {"id": "message-id", "seq": 41, "role": "user", "text": "prompt"}
  ],
  "activeTurn": {"id": "assistant-id", "seq": 42, "text": "partial"}
}
```

If these fields are already present and stable, make no backend changes.

- [ ] **Step 3: Add backend coverage only for a missing field**

If `loadedThroughSeq`, message IDs, or active turn sequence is missing, add a test to `go/internal/webui/chat_history_latest_test.go`:

```go
func TestChatHistoryLatestIncludesResumeMetadata(t *testing.T) {
	store := newTestChatHistoryStore(t)
	chatID := "resume-chat"
	writeTestChatMessage(t, store, chatID, map[string]any{
		"id": "prompt-id",
		"seq": 1,
		"role": "user",
		"text": "build it",
	})
	writeTestChatMessage(t, store, chatID, map[string]any{
		"id": "assistant-id",
		"seq": 2,
		"role": "assistant",
		"text": "partial",
	})

	state := fetchLatestDisplayStateForTest(t, store, chatID)
	if state.LoadedThroughSeq != 2 {
		t.Fatalf("LoadedThroughSeq = %d, want 2", state.LoadedThroughSeq)
	}
	if len(state.Messages) != 2 || state.Messages[1].ID != "assistant-id" {
		t.Fatalf("messages missing stable ids: %#v", state.Messages)
	}
}
```

Use existing test helper names in that file; do not invent a second test store harness if one already exists.

- [ ] **Step 4: Implement the minimal backend metadata fix if the test fails**

In the response builder used by latest history/display state, set:

```go
response.LoadedThroughSeq = maxMessageSeq(messages)
for i := range response.Messages {
	if response.Messages[i].ID == "" {
		response.Messages[i].ID = stableMessageID(response.ChatID, response.Messages[i].Seq, response.Messages[i].Role)
	}
}
if response.ActiveTurn != nil && response.ActiveTurn.Seq == 0 {
	response.ActiveTurn.Seq = response.LoadedThroughSeq
}
```

Reuse existing max-seq or stable-id helpers if present in `chat_history_store.go`; add private helpers only if absent.

- [ ] **Step 5: Run backend tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'Test.*ChatHistory|Test.*Latest' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit only if backend changed**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/go/internal/webui/chat_history_latest_test.go \
  /Users/dev/autobytaste/taste-code/go/internal/webui/chat_history_store.go \
  /Users/dev/autobytaste/taste-code/go/internal/webui/grpc_services.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: expose chat resume metadata"
```

If no backend files changed, skip this commit.

---

### Task 7: Run integration/performance regression checks

**Files:**
- Modify only if tests reveal a defect in files from Tasks 1-6.
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart`
- Test: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Test: `clients/flutter/tastecode_ui/test/vllm_stream_integration_test.dart`

- [ ] **Step 1: Run the focused Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/chat_message_ordering_test.dart test/assistant_blurry_reveal_test.dart test/vllm_stream_integration_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only pre-existing warnings unrelated to files touched by this plan. If a touched file has an analyzer error, fix it before continuing.

- [ ] **Step 3: Verify inactive-event performance counters manually with existing diagnostics**

Run a local app session and reproduce:

1. Start chat A with a long-running response.
2. Switch to chat B before chat A completes.
3. Confirm chat A sidebar preview/status updates.
4. Confirm the main conversation remains chat B.
5. Switch back to chat A.
6. Confirm partial content appears immediately, loading banner appears briefly, then full content resumes.

Check logs for the existing diagnostics fields:

```text
inactiveChatEvents > 0
activeChatEvents does not increase for chat A while chat B is active
hydratingChats returns to 0 after resume
hydrationBufferedEvents increments only while selected chat is hydrating
```

- [ ] **Step 4: Run backend tests if backend files changed**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit final fixes if any**

If Step 1-4 required fixes, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: stabilize background chat resume"
```

If no files changed during verification, skip this commit.

---

## Self-review notes

- Spec coverage: Tasks 1-5 cover loading, retryable failure, immediate partial transcript, hydration merge, buffered event replay, compact inactive summaries, and UI banners. Task 6 covers backend metadata only if a real gap appears. Task 7 covers performance and regression checks.
- Red-flag scan: The plan contains concrete tasks, code snippets, commands, expected outcomes, and an explicit optional-backend skip path with exact metadata criteria.
- Type consistency: The plan consistently uses `ChatConversation`, `ChatMessage`, `ConversationDetail`, `RuntimeEvent`, `ProjectChatHistoryItem`, `_hydrateProjectChat`, `_refreshChatDisplayState`, `_hydrationBufferedEvents`, and `loadedThroughSeq` as currently used in the codebase.
