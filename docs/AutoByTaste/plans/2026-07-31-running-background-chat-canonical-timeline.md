# Running Background Chat Canonical Timeline Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement a boundary-owned hybrid timeline so running background chats hydrate and reconnect without duplicate rows while preserving Badger-KV chronological order.

**Architecture:** Backend/materialized history is canonical before `activeTurnStartSeq`; Flutter live state owns only the active running suffix until Badger catches up through `activeTurnLastSeq`. Runtime model helpers perform boundary-aware merge and dedupe before widgets render, while app-level hydration routes buffered stream events by canonical chat id and sequence.

**Tech Stack:** Flutter/Dart model and widget tests, existing TasteCode runtime API models, `ConversationFeedController`, `ConversationStore`, Go/webui contract tests if backend boundary fields are missing.

---

## Scope check

This plan is one coherent feature: make reopened running background chat display stable and canonical. It touches the backend/API contract only for active-turn boundary metadata, then implements Flutter model reconciliation, hydration replay, and tests. It does not redesign Badger persistence or replace the conversation store.

## File structure and responsibilities

- `clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_models.dart`
  - Parse and carry `running`, `activeTurnStartSeq`, and `activeTurnLastSeq` on `ProjectChatConversation`.
  - Convert boundary metadata into `ChatConversation`.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
  - Store active-turn boundary metadata on `ChatConversation`.
  - Add pure boundary/dedupe helpers used by hydration and display-state refresh.
  - Keep reconciliation logic out of widgets.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_feed.dart`
  - Ensure merged feed items keep Badger sequence order and stable ids.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Apply boundary-aware reconciliation during full hydration and display-state refresh.
  - Reattach running streams from the right sequence.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Buffer/replay hydration events chronologically and skip already-hydrated sequences.
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Unit tests for model parsing, boundary helpers, merge, dedupe, and feed ordering.
- `clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart`
  - Focused tests for hydration replay, completion handoff, and selected chat stability helpers.
- `go/internal/webui/api_types.go`, `go/internal/webui/chat_history_handlers.go`, `go/internal/webui/grpc_services.go`, `proto/tastecode/ui/v1/chat.proto`
  - Only modify if current backend contract does not expose active boundary fields.

---

### Task 1: Add active-turn boundary fields to Flutter project conversation models

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing model parsing tests**

Append these tests inside the existing `runtime_models_test.dart` model group near the other `ProjectChatConversation.fromJson` tests:

```dart
test('parses running active turn boundary metadata from project conversation', () {
  final conversation = ProjectChatConversation.fromJson({
    'chatId': 'chat-1.jsonl',
    'title': 'Chat history',
    'running': true,
    'loadedThroughSeq': 14,
    'activeTurnStartSeq': 10,
    'activeTurnLastSeq': 18,
    'messages': [
      {
        'id': 'msg-1',
        'seq': 1,
        'role': 'user',
        'content': 'Earlier prompt',
        'createdAt': '2026-07-31T10:00:00Z',
      },
    ],
  });

  expect(conversation.chatId, 'chat-1');
  expect(conversation.running, isTrue);
  expect(conversation.loadedThroughSeq, 14);
  expect(conversation.activeTurnStartSeq, 10);
  expect(conversation.activeTurnLastSeq, 18);
  expect(conversation.hasActiveTurnBoundary, isTrue);
  expect(conversation.isSeqInsideActiveTurn(9), isFalse);
  expect(conversation.isSeqInsideActiveTurn(10), isTrue);
  expect(conversation.isSeqInsideActiveTurn(18), isTrue);
  expect(conversation.isHydratedThroughActiveTurn, isFalse);
});

test('copies active turn boundary metadata into ChatConversation', () {
  final chat = ProjectChatConversation.fromJson({
    'chatId': 'chat-1',
    'title': 'Chat history',
    'running': true,
    'loadedThroughSeq': 21,
    'activeTurnStartSeq': 20,
    'activeTurnLastSeq': 21,
    'messages': [
      {
        'id': 'msg-20',
        'seq': 20,
        'role': 'assistant',
        'content': 'final text',
        'createdAt': '2026-07-31T10:00:00Z',
      },
    ],
  }).toChatConversation();

  expect(chat.runningFromBackend, isTrue);
  expect(chat.loadedThroughSeq, 21);
  expect(chat.activeTurnStartSeq, 20);
  expect(chat.activeTurnLastSeq, 21);
  expect(chat.hasActiveTurnBoundary, isTrue);
  expect(chat.isHydratedThroughActiveTurn, isTrue);
});
```

- [ ] **Step 2: Run the focused tests and confirm failure**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "parses running active turn boundary metadata from project conversation"
```

Expected: the test fails because `ProjectChatConversation.running`, `activeTurnStartSeq`, `activeTurnLastSeq`, and helper getters do not exist or are not populated.

- [ ] **Step 3: Add fields and helper getters to `ProjectChatConversation`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_models.dart`, update the constructor, `fromJson`, fields, and helper methods in `ProjectChatConversation`:

```dart
class ProjectChatConversation {
  ProjectChatConversation({
    required String chatId,
    String? sessionGroupId,
    required this.title,
    required List<ProjectChatMessage> messages,
    this.activeSkills = const [],
    this.modelRoute = ChatModelRoute.empty,
    this.loadedThrough = '',
    this.loadedThroughSeq = 0,
    this.running = false,
    this.activeTurnStartSeq = 0,
    this.activeTurnLastSeq = 0,
    this.displayWindowFrom = 0,
    this.displayWindowTo = 0,
    this.totalMessages = 0,
    this.hasMoreBefore = false,
  })  : chatId = canonicalChatHistoryId(chatId),
        sessionGroupId = canonicalChatHistoryId(
          sessionGroupId?.trim().isNotEmpty == true ? sessionGroupId! : chatId,
        ),
        messages = orderProjectChatMessagesForDisplay(messages);
```

Inside `fromJson`, add these arguments immediately after `loadedThroughSeq`:

```dart
      running: _bool(json['running']),
      activeTurnStartSeq: _int(
        json['activeTurnStartSeq'] ?? json['active_turn_start_seq'],
      ),
      activeTurnLastSeq: _int(
        json['activeTurnLastSeq'] ?? json['active_turn_last_seq'],
      ),
```

Add fields and helpers after `loadedThroughSeq`:

```dart
  final bool running;
  final int activeTurnStartSeq;
  final int activeTurnLastSeq;

  bool get hasActiveTurnBoundary => activeTurnStartSeq > 0;

  bool isSeqInsideActiveTurn(int seq) {
    if (seq <= 0 || activeTurnStartSeq <= 0) {
      return false;
    }
    final last = activeTurnLastSeq;
    if (last <= 0) {
      return seq >= activeTurnStartSeq;
    }
    return seq >= activeTurnStartSeq && seq <= last;
  }

  bool get isHydratedThroughActiveTurn {
    if (!hasActiveTurnBoundary || activeTurnLastSeq <= 0) {
      return false;
    }
    return loadedThroughSeq >= activeTurnLastSeq;
  }
```

- [ ] **Step 4: Add boundary fields to `ChatConversation`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`, add these mutable fields after `totalBackendMessages`:

```dart
  /// Highest backend sequence included in the current hydrated/materialized view.
  int loadedThroughSeq = 0;

  /// True when the backend says this conversation still has a running turn.
  bool runningFromBackend = false;

  /// First backend sequence owned by the current active turn. Zero means unknown.
  int activeTurnStartSeq = 0;

  /// Last backend sequence for the active turn. Zero while the turn is still open
  /// or when the backend has not reported a terminal boundary.
  int activeTurnLastSeq = 0;

  bool get hasActiveTurnBoundary => activeTurnStartSeq > 0;

  bool isSeqInsideActiveTurn(int seq) {
    if (seq <= 0 || activeTurnStartSeq <= 0) {
      return false;
    }
    final last = activeTurnLastSeq;
    if (last <= 0) {
      return seq >= activeTurnStartSeq;
    }
    return seq >= activeTurnStartSeq && seq <= last;
  }

  bool get isHydratedThroughActiveTurn {
    if (!hasActiveTurnBoundary || activeTurnLastSeq <= 0) {
      return false;
    }
    return loadedThroughSeq >= activeTurnLastSeq;
  }
```

Then in `ProjectChatConversation.toChatConversation`, after `chat.totalBackendMessages = totalMessages;`, set:

```dart
    chat.loadedThroughSeq = loadedThroughSeq;
    chat.runningFromBackend = running;
    chat.activeTurnStartSeq = activeTurnStartSeq;
    chat.activeTurnLastSeq = activeTurnLastSeq;
```

- [ ] **Step 5: Run the tests again**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "active turn boundary"
```

Expected: both tests pass.

- [ ] **Step 6: Commit model boundary metadata**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_models.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: carry running chat active turn boundary in Flutter models"
```

---

### Task 2: Implement pure boundary-aware message merge and dedupe helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing merge tests**

Add these tests near existing `reconcileRefreshedChatInPlace` or hydration tests in `runtime_models_test.dart`:

```dart
test('boundary merge preserves live active assistant while running', () {
  final existing = ChatConversation(id: 'chat-1', title: 'Chat history')
    ..runningFromBackend = true
    ..loadedThroughSeq = 11
    ..activeTurnStartSeq = 10
    ..activeTurnLastSeq = 0
    ..busy = true;
  final user = ChatMessage.user('Run task', id: 'user-10', seq: 10);
  final liveAssistant = ChatMessage.assistant(
    'live partial that is richer',
    id: 'assistant-10',
    seq: 11,
    turnDone: false,
  );
  existing.messages.addAll([user, liveAssistant]);
  existing.activeAssistant = liveAssistant;

  final hydrated = ChatConversation(id: 'chat-1', title: 'Chat history')
    ..runningFromBackend = true
    ..loadedThroughSeq = 11
    ..activeTurnStartSeq = 10
    ..activeTurnLastSeq = 0;
  hydrated.messages.addAll([
    ChatMessage.user('Earlier prompt', id: 'user-1', seq: 1),
    ChatMessage.assistant('Earlier answer', id: 'assistant-2', seq: 2),
    ChatMessage.user('Run task', id: 'user-10', seq: 10),
    ChatMessage.assistant('old partial', id: 'assistant-10', seq: 11),
  ]);

  mergeHydratedHistoryWithLiveSuffix(existing, hydrated);

  expect(existing.messages.map((message) => message.text).toList(), [
    'Earlier prompt',
    'Earlier answer',
    'Run task',
    'live partial that is richer',
  ]);
  expect(existing.activeAssistant, same(liveAssistant));
  expect(existing.messages.where((message) => message.id == 'assistant-10'), hasLength(1));
});

test('boundary merge hands completed turn back to hydrated Badger view', () {
  final existing = ChatConversation(id: 'chat-1', title: 'Chat history')
    ..runningFromBackend = false
    ..loadedThroughSeq = 12
    ..activeTurnStartSeq = 10
    ..activeTurnLastSeq = 12;
  final liveAssistant = ChatMessage.assistant(
    'live partial',
    id: 'assistant-10',
    seq: 11,
    turnDone: false,
  );
  existing.messages.add(liveAssistant);
  existing.activeAssistant = liveAssistant;
  existing.busy = true;

  final hydrated = ChatConversation(id: 'chat-1', title: 'Chat history')
    ..runningFromBackend = false
    ..loadedThroughSeq = 12
    ..activeTurnStartSeq = 10
    ..activeTurnLastSeq = 12;
  hydrated.messages.addAll([
    ChatMessage.user('Run task', id: 'user-10', seq: 10),
    ChatMessage.assistant('final Badger text', id: 'assistant-10', seq: 11),
  ]);

  mergeHydratedHistoryWithLiveSuffix(existing, hydrated);

  expect(existing.busy, isFalse);
  expect(existing.activeAssistant, isNull);
  expect(existing.messages.map((message) => message.text).toList(), [
    'Run task',
    'final Badger text',
  ]);
});
```

- [ ] **Step 2: Run the focused merge tests and confirm failure**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "boundary merge"
```

Expected: tests fail because `mergeHydratedHistoryWithLiveSuffix` does not exist.

- [ ] **Step 3: Add stable message matching helpers**

In `runtime_chat_conversation.dart`, add these top-level helpers near existing reconciliation helpers:

```dart
bool chatMessagesRepresentSameTimelineItem(ChatMessage a, ChatMessage b) {
  final aId = a.id.trim();
  final bId = b.id.trim();
  if (aId.isNotEmpty && bId.isNotEmpty) {
    return a.role == b.role && aId == bId;
  }
  if (a.seq > 0 && b.seq > 0) {
    return a.role == b.role && a.seq == b.seq;
  }
  return a.role == b.role &&
      a.text.trim().isNotEmpty &&
      a.text.trim() == b.text.trim() &&
      a.startedAt.difference(b.startedAt).abs() < const Duration(seconds: 2);
}

bool hydratedMessageWouldDowngradeLiveMessage(
  ChatMessage live,
  ChatMessage hydrated,
) {
  if (live.turnDone) {
    return false;
  }
  if (hydrated.textLength < live.textLength) {
    return true;
  }
  if (hydrated.reasoningTextLength < live.reasoningTextLength) {
    return true;
  }
  if (hydrated.tools.length < live.tools.length) {
    return true;
  }
  return false;
}
```

If existing private helpers already cover this behavior, keep them private and add a public wrapper only when tests need a top-level function.

- [ ] **Step 4: Implement `mergeHydratedHistoryWithLiveSuffix`**

Add this function in `runtime_chat_conversation.dart` near `reconcileRefreshedChatInPlace`:

```dart
ChatConversation mergeHydratedHistoryWithLiveSuffix(
  ChatConversation existing,
  ChatConversation hydrated,
) {
  final preserveLiveSuffix = existing.hasLiveWork &&
      (hydrated.runningFromBackend || existing.runningFromBackend) &&
      existing.hasActiveTurnBoundary;
  final hydratedCoversCompletedTurn = hydrated.hasActiveTurnBoundary &&
      hydrated.activeTurnLastSeq > 0 &&
      hydrated.loadedThroughSeq >= hydrated.activeTurnLastSeq &&
      !hydrated.runningFromBackend;

  existing.loadedThroughSeq = math.max(
    existing.loadedThroughSeq,
    hydrated.loadedThroughSeq,
  );
  existing.runningFromBackend = hydrated.runningFromBackend;
  existing.activeTurnStartSeq = hydrated.activeTurnStartSeq > 0
      ? hydrated.activeTurnStartSeq
      : existing.activeTurnStartSeq;
  existing.activeTurnLastSeq = hydrated.activeTurnLastSeq > 0
      ? hydrated.activeTurnLastSeq
      : existing.activeTurnLastSeq;
  existing.hasMoreBefore = hydrated.hasMoreBefore;
  existing.totalBackendMessages = math.max(
    existing.totalBackendMessages,
    hydrated.totalBackendMessages,
  );

  if (!preserveLiveSuffix || hydratedCoversCompletedTurn) {
    existing.messages
      ..clear()
      ..addAll(hydrated.messages);
    existing.toolFeed
      ..clear()
      ..addAll(hydrated.toolFeed);
    existing.activeAssistant = null;
    if (hydratedCoversCompletedTurn || !hydrated.runningFromBackend) {
      markConversationRuntimeIdle(existing);
    }
    normalizeChatMessagesForStableDisplay(existing.messages);
    return existing;
  }

  final activeStart = existing.activeTurnStartSeq;
  final liveSuffix = existing.messages
      .where((message) => message.seq <= 0 || message.seq >= activeStart)
      .toList(growable: false);
  final merged = <ChatMessage>[];

  for (final message in hydrated.messages) {
    if (message.seq > 0 && message.seq >= activeStart) {
      final matchingLive = liveSuffix.firstWhereOrNull(
        (live) => chatMessagesRepresentSameTimelineItem(live, message),
      );
      if (matchingLive != null &&
          hydratedMessageWouldDowngradeLiveMessage(matchingLive, message)) {
        if (!merged.any((item) => chatMessagesRepresentSameTimelineItem(item, matchingLive))) {
          merged.add(matchingLive);
        }
        continue;
      }
    }
    if (!merged.any((item) => chatMessagesRepresentSameTimelineItem(item, message))) {
      merged.add(message);
    }
  }

  for (final live in liveSuffix) {
    if (!merged.any((item) => chatMessagesRepresentSameTimelineItem(item, live))) {
      merged.add(live);
    }
  }

  existing.messages
    ..clear()
    ..addAll(merged);
  final previousActive = existing.activeAssistant;
  if (previousActive != null &&
      existing.messages.any((message) => identical(message, previousActive))) {
    existing.activeAssistant = previousActive;
  } else {
    existing.activeAssistant = existing.messages.firstWhereOrNull(
      (message) => message.role == MessageRole.assistant && !message.turnDone,
    );
  }
  normalizeChatMessagesForStableDisplay(existing.messages);
  return existing;
}
```

- [ ] **Step 5: Run the merge tests again**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "boundary merge"
```

Expected: both merge tests pass.

- [ ] **Step 6: Commit boundary merge helpers**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: merge running chat hydration by active turn boundary"
```

---

### Task 3: Use boundary merge during full project chat hydration

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart`

- [ ] **Step 1: Create focused hydration helper test file if absent**

Create `clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart` with this content:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('running chat hydration boundary helpers', () {
    test('hydrated detail merge keeps one active assistant row', () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..busy = true
        ..runningFromBackend = true
        ..loadedThroughSeq = 11
        ..activeTurnStartSeq = 10;
      final liveAssistant = ChatMessage.assistant(
        'live text',
        id: 'assistant-10',
        seq: 11,
        turnDone: false,
      );
      existing.messages.addAll([
        ChatMessage.user('Prompt', id: 'user-10', seq: 10),
        liveAssistant,
      ]);
      existing.activeAssistant = liveAssistant;

      final hydrated = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..runningFromBackend = true
        ..loadedThroughSeq = 11
        ..activeTurnStartSeq = 10;
      hydrated.messages.addAll([
        ChatMessage.user('Prompt', id: 'user-10', seq: 10),
        ChatMessage.assistant('persisted partial', id: 'assistant-10', seq: 11),
      ]);

      final merged = mergeHydratedHistoryWithLiveSuffix(existing, hydrated);

      expect(merged.messages.where((message) => message.id == 'assistant-10'), hasLength(1));
      expect(merged.activeAssistant, same(liveAssistant));
      expect(merged.messages.last.text, 'live text');
    });
  });
}
```

- [ ] **Step 2: Run the new test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_running_chat_hydration_test.dart
```

Expected: PASS after Task 2. If it fails, fix the pure helper before changing app orchestration.

- [ ] **Step 3: Replace ad hoc hydration reconciliation in `_hydrateProjectChat`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, find the block after `ConversationDetail.fromProjectConversation(...)` that calls `reconcileRefreshedChatInPlace(existingLiveChat, detail.chat, ...)`. Replace that block with:

```dart
      final existingLiveChat = _chatByIdAnyScope(chatId);
      if (existingLiveChat != null) {
        final backendRunning = conversation.running || item.running;
        final resolved = backendRunning || existingLiveChat.hasActiveTurnBoundary
            ? mergeHydratedHistoryWithLiveSuffix(existingLiveChat, detail.chat)
            : reconcileRefreshedChatInPlace(
                existingLiveChat,
                detail.chat,
                backendRunning: backendRunning || existingLiveChat.hasLiveWork,
              );
        detail = ConversationDetail(
          chat: resolved,
          hydratedThrough: detail.hydratedThrough,
          hydratedThroughSeq: math.max(
            detail.hydratedThroughSeq,
            resolved.loadedThroughSeq,
          ),
          originalMessageCount: detail.originalMessageCount,
          isFullyLoaded: detail.isFullyLoaded,
          lastAccessedAt: detail.lastAccessedAt,
        );
      }
```

- [ ] **Step 4: Keep feed replacement from duplicating the live suffix**

Immediately below the replacement block, keep `replaceMessagesFromFeed(...)` only for non-running handoff cases. Change that section to:

```dart
      if (!detail.chat.hasLiveWork || detail.chat.isHydratedThroughActiveTurn) {
        detail.chat.replaceMessagesFromFeed(ConversationFeedPage.messages(
          conversationId: chatId,
          messages: detail.chat.messages,
          olderCursor: conversation.displayWindowFrom.toString(),
          hasOlder: detail.chat.hasMoreBefore,
        ));
      } else {
        detail.chat.feedController.mergeNewestPage(ConversationFeedPage.messages(
          conversationId: chatId,
          messages: detail.chat.messages,
          olderCursor: conversation.displayWindowFrom.toString(),
          hasOlder: detail.chat.hasMoreBefore,
        ));
        detail.chat.messages
          ..clear()
          ..addAll(detail.chat.feedController.visibleMessages);
      }
```

- [ ] **Step 5: Run the focused hydration test and runtime model tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_running_chat_hydration_test.dart test/runtime_models_test.dart --plain-name "boundary"
```

Expected: tests pass and no duplicate assistant row appears in the helper tests.

- [ ] **Step 6: Commit hydration merge integration**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart
git commit -m "feat: reconcile running chat hydration at active turn boundary"
```

---

### Task 4: Make buffered hydration event replay deterministic and deduped

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart`

- [ ] **Step 1: Add pure replay filter tests**

Append these tests to `runtime_running_chat_hydration_test.dart`:

```dart
test('hydration replay plan skips loaded events and orders newer events', () {
  final events = [
    RuntimeEvent.fromJson({'type': 'text', 'seq': 8, 'text': 'old'}),
    RuntimeEvent.fromJson({'type': 'tool', 'seq': 12, 'tool': {'name': 'bash'}}),
    RuntimeEvent.fromJson({'type': 'text', 'seq': 11, 'text': 'newer'}),
    RuntimeEvent.fromJson({'type': 'text', 'seq': 11, 'text': 'duplicate'}),
  ];

  final plan = hydrationReplayPlan(events, loadedThroughSeq: 10);

  expect(plan.skippedCount, 1);
  expect(plan.events.map((event) => event.seq).toList(), [11, 12]);
  expect(plan.events.map((event) => event.text).toList(), ['newer', '']);
});
```

- [ ] **Step 2: Run the replay test and confirm failure**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_running_chat_hydration_test.dart --plain-name "hydration replay plan"
```

Expected: test fails because `hydrationReplayPlan` does not exist.

- [ ] **Step 3: Add replay plan helper to turn events file**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, add these top-level definitions above the extension:

```dart
class HydrationReplayPlan {
  const HydrationReplayPlan({
    required this.events,
    required this.skippedCount,
  });

  final List<RuntimeEvent> events;
  final int skippedCount;
}

HydrationReplayPlan hydrationReplayPlan(
  List<RuntimeEvent> events, {
  required int loadedThroughSeq,
}) {
  final sorted = List<RuntimeEvent>.from(events);
  sorted.sort((left, right) {
    if (left.seq > 0 && right.seq > 0 && left.seq != right.seq) {
      return left.seq.compareTo(right.seq);
    }
    return left.receivedAt.compareTo(right.receivedAt);
  });

  final replay = <RuntimeEvent>[];
  final seenKeys = <String>{};
  var skipped = 0;
  for (final event in sorted) {
    final seq = event.seq;
    if (seq > 0 && seq <= loadedThroughSeq) {
      skipped += 1;
      continue;
    }
    final key = hydrationRuntimeEventDedupeKey(event);
    if (key.isNotEmpty && !seenKeys.add(key)) {
      continue;
    }
    replay.add(event);
  }
  return HydrationReplayPlan(events: replay, skippedCount: skipped);
}

String hydrationRuntimeEventDedupeKey(RuntimeEvent event) {
  final eventId = event.eventId.trim();
  if (eventId.isNotEmpty) {
    return 'event:$eventId';
  }
  final turnId = event.turnId.trim();
  if (turnId.isNotEmpty && event.seq > 0) {
    return 'turn:$turnId:seq:${event.seq}';
  }
  if (event.seq > 0) {
    return 'seq:${event.seq}:${event.type}';
  }
  return '';
}
```

- [ ] **Step 4: Update `_replayBufferedHydrationEvents` to use the helper**

Replace the body after event removal with:

```dart
    final plan = hydrationReplayPlan(
      events,
      loadedThroughSeq: loadedThroughSeq,
    );
    for (final event in plan.events) {
      _applyEventToChat(chat, event);
    }
    _chatPerformanceProbe.recordHydrationReplay(
      chatId: chatId.isEmpty ? chat.id : chatId,
      loadedThroughSeq: loadedThroughSeq,
      bufferedCount: events.length,
      replayedCount: plan.events.length,
      skippedCount: plan.skippedCount,
    );
```

- [ ] **Step 5: Run replay and existing turn tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_running_chat_hydration_test.dart --plain-name "hydration replay plan"
flutter test test/runtime_models_test.dart --plain-name "runtime event"
```

Expected: replay test passes. The runtime event command may report no matching tests; that is acceptable if the package exits successfully.

- [ ] **Step 6: Commit deterministic replay filtering**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart
git commit -m "feat: replay buffered hydration events in canonical order"
```

---

### Task 5: Preserve Badger order in feed sorting for equal sequence activity

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_feed.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add feed ordering test**

Append this test in `runtime_models_test.dart` near conversation feed tests:

```dart
test('conversation feed preserves backend order for equal sequence activity rows', () {
  final controller = ConversationFeedController(conversationId: 'chat-1');
  final toolActivity = ChatMessage.assistant('', id: 'tool-row', seq: 7)
    ..upsertTool(RuntimeTool(name: 'bash', input: 'echo hi', output: 'hi'));
  final finalText = ChatMessage.assistant('final text', id: 'final-row', seq: 7);

  controller.mergeNewestPage(ConversationFeedPage.messages(
    conversationId: 'chat-1',
    messages: [toolActivity, finalText],
  ));

  expect(controller.visibleMessages.map((message) => message.id).toList(), [
    'tool-row',
    'final-row',
  ]);
});
```

- [ ] **Step 2: Run feed ordering test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "conversation feed preserves backend order"
```

Expected: PASS if the existing equal-sequence preservation already works. If it fails, continue to Step 3.

- [ ] **Step 3: Ensure equal sequence items keep incoming transcript order**

In `runtime_conversation_feed.dart`, verify `_sortStateItemsForDisplayPreservingEqualSeqTranscriptOrder` has this branch:

```dart
      if (left.orderSeq > 0 &&
          right.orderSeq > 0 &&
          left.orderSeq == right.orderSeq) {
        return leftEntry.index.compareTo(rightEntry.index);
      }
```

If absent or unreachable, add it before timestamp comparison.

- [ ] **Step 4: Run feed ordering test again**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "conversation feed preserves backend order"
```

Expected: PASS.

- [ ] **Step 5: Commit feed order coverage**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_feed.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "test: cover equal sequence conversation feed order"
```

---

### Task 6: Apply active boundary contract on backend if missing

**Files:**
- Inspect: `go/internal/webui/api_types.go`
- Inspect: `go/internal/webui/chat_history_handlers.go`
- Inspect: `go/internal/webui/grpc_services.go`
- Inspect: `proto/tastecode/ui/v1/chat.proto`
- Test: `go/internal/webui/turn_ndjson_test.go`

- [ ] **Step 1: Check whether backend fields already exist**

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "ActiveTurnStartSeq|activeTurnStartSeq|active_turn_start_seq|Running" go/internal/webui proto/tastecode/ui/v1/chat.proto
```

Expected: if fields exist in DTO, handler population, gRPC mapping, and proto, skip to Step 6. If any layer is missing, complete Steps 2-5.

- [ ] **Step 2: Add backend DTO fields if missing**

In `go/internal/webui/api_types.go`, extend `chatConversationResponse` with:

```go
Running            bool  `json:"running,omitempty"`
ActiveTurnStartSeq int64 `json:"activeTurnStartSeq,omitempty"`
ActiveTurnLastSeq  int64 `json:"activeTurnLastSeq,omitempty"`
```

Place these after `LoadedThroughSeq` so JSON readers see boundary metadata next to hydration metadata.

- [ ] **Step 3: Add protobuf fields if missing**

In `proto/tastecode/ui/v1/chat.proto`, add fields after existing conversation pagination fields without renumbering existing fields:

```proto
  bool running = 13;
  int64 active_turn_start_seq = 14;
  int64 active_turn_last_seq = 15;
```

Run generation:

```bash
cd /Users/dev/autobytaste/taste-code
buf generate
```

Expected: generated Dart protobuf files update and expose `running`, `activeTurnStartSeq`, and `activeTurnLastSeq`.

- [ ] **Step 4: Populate boundary metadata in chat history handlers**

In `go/internal/webui/chat_history_handlers.go`, find the code that builds `chatConversationResponse` for `/api/chat-state/{chatId}` or the project conversation endpoint. Populate fields from the running turn/session state:

```go
response.Running = running
response.ActiveTurnStartSeq = activeTurnStartSeq
response.ActiveTurnLastSeq = activeTurnLastSeq
```

Use the existing local variable names if the handler already computes loaded-through and running status. If it does not compute a terminal last sequence for an active turn, leave `ActiveTurnLastSeq` as zero while running and set it after completion.

- [ ] **Step 5: Map gRPC fields if missing**

In `go/internal/webui/grpc_services.go`, where `chatConversationResponse` converts to the generated `ChatConversation`, add:

```go
Running:            conversation.Running,
ActiveTurnStartSeq: conversation.ActiveTurnStartSeq,
ActiveTurnLastSeq:  conversation.ActiveTurnLastSeq,
```

If the converter uses assignment statements instead of a literal, add:

```go
protoConversation.Running = conversation.Running
protoConversation.ActiveTurnStartSeq = conversation.ActiveTurnStartSeq
protoConversation.ActiveTurnLastSeq = conversation.ActiveTurnLastSeq
```

- [ ] **Step 6: Add or run backend contract test**

If `go/internal/webui/turn_ndjson_test.go` already contains `TestChatStateForRunningChatIncludesActiveTurnBoundary`, run it. If absent, add a test that starts a long-running turn, polls chat state, and asserts:

```go
if !body.Running {
    t.Fatalf("running = false, want true; body = %+v", body)
}
if body.LoadedThroughSeq <= 0 {
    t.Fatalf("LoadedThroughSeq = %d, want > 0", body.LoadedThroughSeq)
}
if body.ActiveTurnStartSeq <= 0 {
    t.Fatalf("ActiveTurnStartSeq = %d, want > 0", body.ActiveTurnStartSeq)
}
if body.ActiveTurnLastSeq != 0 && body.ActiveTurnLastSeq < body.ActiveTurnStartSeq {
    t.Fatalf("ActiveTurnLastSeq = %d before ActiveTurnStartSeq = %d", body.ActiveTurnLastSeq, body.ActiveTurnStartSeq)
}
```

Run:

```bash
cd /Users/dev/autobytaste/taste-code
go test ./go/internal/webui -run TestChatStateForRunningChatIncludesActiveTurnBoundary -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit backend contract changes if any files changed**

```bash
cd /Users/dev/autobytaste/taste-code
git status --short go/internal/webui proto clients/flutter/tastecode_ui/lib/src/generated/proto
```

If there are backend/proto changes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui proto/tastecode/ui/v1/chat.proto clients/flutter/tastecode_ui/lib/src/generated/proto
git commit -m "feat: expose running chat active turn boundary"
```

If no files changed because the contract already existed, do not create an empty commit.

---

### Task 7: Verify display-state refresh does not downgrade richer live or hydrated state

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add downgrade protection test**

Add this test near `refreshedConversationWouldDowngradeHydratedDetail` coverage:

```dart
test('partial running display state does not downgrade richer active boundary chat', () {
  final existing = ChatConversation(id: 'chat-1', title: 'Chat history')
    ..runningFromBackend = true
    ..activeTurnStartSeq = 10
    ..loadedThroughSeq = 12
    ..totalBackendMessages = 20;
  existing.messages.addAll([
    ChatMessage.user('old prompt', id: 'user-1', seq: 1),
    ChatMessage.assistant('old answer', id: 'assistant-2', seq: 2),
    ChatMessage.user('active prompt', id: 'user-10', seq: 10),
    ChatMessage.assistant('rich live active answer', id: 'assistant-11', seq: 11, turnDone: false),
  ]);
  existing.activeAssistant = existing.messages.last;
  existing.busy = true;

  final refreshed = ChatConversation(id: 'chat-1', title: 'Chat history')
    ..runningFromBackend = true
    ..activeTurnStartSeq = 10
    ..loadedThroughSeq = 12
    ..hasMoreBefore = true
    ..totalBackendMessages = 20;
  refreshed.messages.addAll([
    ChatMessage.user('active prompt', id: 'user-10', seq: 10),
    ChatMessage.assistant('short', id: 'assistant-11', seq: 11),
  ]);

  final detail = ConversationDetail(
    chat: existing,
    hydratedThroughSeq: existing.loadedThroughSeq,
    originalMessageCount: existing.totalBackendMessages,
    isFullyLoaded: true,
  );

  expect(
    refreshedConversationWouldDowngradeHydratedDetail(
      detail,
      refreshed: refreshed,
      refreshedTruncated: true,
      refreshedOmittedMessages: 18,
      backendRunning: true,
    ),
    isFalse,
  );

  mergeHydratedHistoryWithLiveSuffix(existing, refreshed);
  expect(existing.messages.first.text, 'old prompt');
  expect(existing.messages.last.text, 'rich live active answer');
});
```

- [ ] **Step 2: Run downgrade test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "partial running display state"
```

Expected: PASS after Tasks 1-3. If it fails because display-state refresh wipes existing messages, update `_refreshChatDisplayState` to call `mergeHydratedHistoryWithLiveSuffix(existingDetail.chat, displayState.toChatConversation(...))` for running boundary-aware chats.

- [ ] **Step 3: Update display-state refresh when required**

In `taste_code_home_chat_history.dart`, inside `_refreshChatDisplayState`, find where `resolved` is assigned from `reconcileRefreshedChatInPlace`. For running boundary-aware state, use:

```dart
      final resolved = displayState.running || existingDetail.chat.hasActiveTurnBoundary
          ? mergeHydratedHistoryWithLiveSuffix(existingDetail.chat, refreshed)
          : reconcileRefreshedChatInPlace(
              existingDetail.chat,
              refreshed,
              backendRunning: displayState.running,
            );
```

Keep the existing downgrade guard before applying this merge.

- [ ] **Step 4: Run focused display-state tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "display state"
flutter test test/runtime_models_test.dart --plain-name "partial running display state"
```

Expected: PASS or no matching tests for the broad display-state command with zero failures.

- [ ] **Step 5: Commit display-state boundary protection**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: protect running chat display refresh from downgrades"
```

---

### Task 8: Run final verification and update docs if behavior differs

**Files:**
- Verify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Verify: `clients/flutter/tastecode_ui/test/runtime_running_chat_hydration_test.dart`
- Verify: `clients/flutter/tastecode_ui/test/conversation_thinking_line_test.dart`
- Verify: `go/internal/webui` if backend changed
- Modify: `docs/AutoByTaste/specs/2026-07-31-running-background-chat-canonical-timeline-design.md` only if implementation reveals a necessary design correction

- [ ] **Step 1: Run Flutter focused tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_running_chat_hydration_test.dart test/runtime_models_test.dart test/conversation_thinking_line_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run Flutter analyzer on changed app/data files**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze lib/src/data/runtime_project_chat_models.dart lib/src/data/runtime_chat_conversation.dart lib/src/data/runtime_conversation_feed.dart lib/src/app/taste_code_home_chat_history.dart lib/src/app/taste_code_home_turn_events.dart test/runtime_running_chat_hydration_test.dart test/runtime_models_test.dart
```

Expected: no errors. Warnings already present outside these files are not part of this task.

- [ ] **Step 3: Run backend tests if backend files changed**

```bash
cd /Users/dev/autobytaste/taste-code
git diff --name-only HEAD~8..HEAD | rg '^go/internal/webui|^proto/' && go test ./go/internal/webui -run 'TestChatStateForRunningChatIncludesActiveTurnBoundary|Test.*Chat' -count=1
```

Expected: if backend/proto files changed, Go tests pass. If the `rg` command finds no backend/proto files, skip this step.

- [ ] **Step 4: Inspect final git status**

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
```

Expected: only intentional files are modified or the working tree is clean after commits.

- [ ] **Step 5: Commit final verification doc correction only if needed**

If the implementation required changing the approved design, edit `docs/AutoByTaste/specs/2026-07-31-running-background-chat-canonical-timeline-design.md` and commit:

```bash
cd /Users/dev/autobytaste/taste-code
git add docs/AutoByTaste/specs/2026-07-31-running-background-chat-canonical-timeline-design.md
git commit -m "docs: clarify running chat canonical timeline implementation"
```

If the design still matches the implementation, do not create a docs commit.

---

## Self-review

- Spec coverage: Tasks 1 and 6 cover boundary metadata; Tasks 2, 3, and 7 cover hybrid ownership and duplicate prevention; Task 4 covers hydration buffering/replay; Task 5 covers chronological Badger-compatible ordering; Task 8 covers final verification.
- Placeholder scan: this plan uses concrete file paths, test names, code snippets, commands, and expected results.
- Type consistency: boundary fields are consistently named `running`, `activeTurnStartSeq`, `activeTurnLastSeq`, `loadedThroughSeq`, `runningFromBackend`, and `mergeHydratedHistoryWithLiveSuffix` across tasks.
