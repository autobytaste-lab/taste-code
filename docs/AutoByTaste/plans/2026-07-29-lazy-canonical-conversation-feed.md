# Lazy Canonical Conversation Feed Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a lazy canonical Flutter conversation feed so background-running conversations render like normal chat, load newest/live content first, lazily load older history, preserve chronological order, and avoid duplicate UI data.

**Architecture:** Add a focused feed model/controller in `runtime_models.dart` parts that canonicalizes `ChatMessage` items by stable IDs, sequence numbers, timestamps, and live/finalization relationships. Integrate the existing conversation surface and chat-history loading paths with this controller while preserving current message widgets and backend APIs. Use tests first for merge/dedupe/order behavior, then widget tests for lazy controls and visible rendering.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `runtime_models.dart` part files, existing `_TasteCodeConversationSurface`, existing `RuntimeApiClient` project chat APIs.

---

## Scope Check

This plan implements one subsystem: the Flutter conversation feed/display path for a single conversation screen. It does not redesign chat bubbles, add global background notifications, or replace backend storage. Existing backend endpoints remain usable; the Flutter repository/controller boundary adapts them into a canonical feed now and leaves room for a later unified backend feed endpoint.

## File Structure

- Create `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_feed.dart`
  - Owns `ConversationFeedItemKind`, `ConversationFeedItem`, `ConversationFeedPage`, `ConversationFeedState`, and `ConversationFeedController`.
  - Responsibility: canonical item identity, dedupe, chronological sorting, paging metadata, and merge/finalization rules.

- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Adds `part 'runtime_conversation_feed.dart';` near other chat/conversation parts.

- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
  - Adds a `ConversationFeedController feedController` to `ChatConversation`.
  - Keeps `messages` as the existing renderer-compatible list during this implementation.
  - Adds small helper methods to sync canonical feed output back into `messages` without creating a second renderer state list.

- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
  - Adds helpers for stable feed identity and live/final assistant equivalence.
  - Keeps existing `ChatMessage` rendering behavior intact.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Routes hydration, earlier-message loading, and older activity loading through the canonical feed merge path.
  - Preserves existing API calls: `fetchProjectChatConversation` and `fetchOlderChatActivity`.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - Replaces local one-off status-only dedupe with canonical feed output where available.
  - Preserves list virtualization/windowing and top lazy-load controls.
  - Adds an inline retry affordance for older activity errors.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - Passes canonical feed-derived loading/error state into `_TasteCodeConversationSurface`.

- Test `clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart`
  - Unit tests for newest page, older page, live merge, replay dedupe, finalization replacement, and deterministic ordering.

- Modify `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`
  - Add or adjust widget tests for background-running conversation rendering and lazy older loading if this file already covers active-turn display.

- Modify `clients/flutter/tastecode_ui/test/vllm_conversation_model_test.dart`
  - Add a focused regression test that feed dedupe does not break vLLM tool/reasoning chronology.

---

### Task 1: Add canonical feed model and merge tests

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_feed.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart`

- [ ] **Step 1: Add the failing feed controller test file**

Create `clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart` with:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('ConversationFeedController', () {
    ChatMessage user(
      String id,
      int seq,
      String text, {
      DateTime? startedAt,
    }) {
      return ChatMessage.user(
        text,
        id: id,
        seq: seq,
        startedAt: startedAt ?? DateTime.utc(2026, 1, 1, 0, 0, seq),
      );
    }

    ChatMessage assistant(
      String id,
      int seq,
      String text, {
      bool turnDone = true,
      DateTime? startedAt,
    }) {
      return ChatMessage.assistant(
        text,
        id: id,
        seq: seq,
        turnDone: turnDone,
        startedAt: startedAt ?? DateTime.utc(2026, 1, 1, 0, 0, seq),
      );
    }

    test('newest page loads into an empty chronological feed', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          assistant('msg-4', 4, 'latest'),
          user('msg-3', 3, 'previous'),
        ],
        olderCursor: 'before-3',
        hasOlder: true,
      ));

      expect(controller.state.items.map((item) => item.id), [
        'message:msg-3',
        'message:msg-4',
      ]);
      expect(controller.state.hasOlder, isTrue);
      expect(controller.state.olderCursor, 'before-3');
      expect(controller.visibleMessages.map((message) => message.text), [
        'previous',
        'latest',
      ]);
    });

    test('older page prepends and keeps deterministic chronological order', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [user('msg-3', 3, 'three'), assistant('msg-4', 4, 'four')],
        olderCursor: 'before-3',
        hasOlder: true,
      ));

      controller.mergeOlderPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [assistant('msg-2', 2, 'two'), user('msg-1', 1, 'one')],
        olderCursor: '',
        hasOlder: false,
      ));

      expect(controller.visibleMessages.map((message) => message.text), [
        'one',
        'two',
        'three',
        'four',
      ]);
      expect(controller.state.hasOlder, isFalse);
      expect(controller.state.olderCursor, '');
    });

    test('live replay with the same stable id updates instead of duplicating', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [assistant('msg-2', 2, 'partial', turnDone: false)],
      ));

      controller.mergeLiveMessage(
        assistant('msg-2', 2, 'partial plus more', turnDone: false),
      );
      controller.mergeLiveMessage(
        assistant('msg-2', 2, 'partial plus more', turnDone: false),
      );

      expect(controller.visibleMessages, hasLength(1));
      expect(controller.visibleMessages.single.text, 'partial plus more');
      expect(controller.visibleMessages.single.turnDone, isFalse);
    });

    test('final assistant message replaces matching running assistant item', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      controller.mergeLiveMessage(
        assistant('live-assistant-turn-7', 7, 'streaming answer', turnDone: false),
      );

      controller.mergeFinalizedMessage(
        assistant('msg-final-7', 7, 'final answer', turnDone: true),
        replacesId: 'live-assistant-turn-7',
      );

      expect(controller.visibleMessages, hasLength(1));
      expect(controller.visibleMessages.single.id, 'msg-final-7');
      expect(controller.visibleMessages.single.text, 'final answer');
      expect(controller.visibleMessages.single.turnDone, isTrue);
    });

    test('same timestamp and sequence ties sort by kind then stable id', () {
      final controller = ConversationFeedController(conversationId: 'chat-1');
      final at = DateTime.utc(2026, 1, 1, 12);

      controller.mergeNewestPage(ConversationFeedPage.messages(
        conversationId: 'chat-1',
        messages: [
          assistant('b', 0, 'assistant b', startedAt: at),
          user('a', 0, 'user a', startedAt: at),
          assistant('a', 0, 'assistant a', startedAt: at),
        ],
      ));

      expect(controller.state.items.map((item) => item.id), [
        'message:a',
        'message:a',
        'message:b',
      ]);
      expect(controller.visibleMessages.map((message) => message.text), [
        'user a',
        'assistant a',
        'assistant b',
      ]);
    });
  });
}
```

- [ ] **Step 2: Run the new test and verify it fails because feed types do not exist**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart
```

Expected: FAIL with compile errors like `Undefined class 'ConversationFeedController'` and `Undefined name 'ConversationFeedPage'`.

- [ ] **Step 3: Register the new runtime model part**

Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` by inserting this line after `part 'runtime_conversation_element.dart';`:

```dart
part 'runtime_conversation_feed.dart';
```

- [ ] **Step 4: Implement the canonical feed model**

Create `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_feed.dart` with:

```dart
// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

enum ConversationFeedItemKind {
  userMessage,
  assistantMessage,
  status,
  error,
}

class ConversationFeedItem {
  ConversationFeedItem.message({
    required this.conversationId,
    required ChatMessage message,
  })  : id = stableConversationFeedMessageId(message),
        kind = message.role == MessageRole.user
            ? ConversationFeedItemKind.userMessage
            : ConversationFeedItemKind.assistantMessage,
        orderSeq = message.seq,
        orderTime = message.startedAt,
        message = message,
        statusText = '',
        errorText = '';

  const ConversationFeedItem.status({
    required this.id,
    required this.conversationId,
    required this.orderTime,
    required this.statusText,
    this.orderSeq = 0,
  })  : kind = ConversationFeedItemKind.status,
        message = null,
        errorText = '';

  const ConversationFeedItem.error({
    required this.id,
    required this.conversationId,
    required this.orderTime,
    required this.errorText,
    this.orderSeq = 0,
  })  : kind = ConversationFeedItemKind.error,
        message = null,
        statusText = '';

  final String id;
  final String conversationId;
  final ConversationFeedItemKind kind;
  final int orderSeq;
  final DateTime orderTime;
  final ChatMessage? message;
  final String statusText;
  final String errorText;

  ConversationFeedItem replacingMessage(ChatMessage next) {
    return ConversationFeedItem.message(
      conversationId: conversationId,
      message: next,
    );
  }
}

class ConversationFeedPage {
  const ConversationFeedPage({
    required this.conversationId,
    required this.items,
    this.olderCursor = '',
    this.hasOlder = false,
  });

  factory ConversationFeedPage.messages({
    required String conversationId,
    required List<ChatMessage> messages,
    String olderCursor = '',
    bool hasOlder = false,
  }) {
    return ConversationFeedPage(
      conversationId: conversationId,
      items: messages
          .map((message) => ConversationFeedItem.message(
                conversationId: conversationId,
                message: message,
              ))
          .toList(growable: false),
      olderCursor: olderCursor,
      hasOlder: hasOlder,
    );
  }

  final String conversationId;
  final List<ConversationFeedItem> items;
  final String olderCursor;
  final bool hasOlder;
}

class ConversationFeedState {
  ConversationFeedState({
    List<ConversationFeedItem> items = const [],
    this.hasOlder = false,
    this.olderCursor = '',
    this.loadingNewest = false,
    this.loadingOlder = false,
    this.newestError = '',
    this.olderError = '',
    this.liveConnected = false,
    this.reconnecting = false,
  }) : items = List<ConversationFeedItem>.of(items);

  final List<ConversationFeedItem> items;
  bool hasOlder;
  String olderCursor;
  bool loadingNewest;
  bool loadingOlder;
  String newestError;
  String olderError;
  bool liveConnected;
  bool reconnecting;
}

class ConversationFeedController {
  ConversationFeedController({required this.conversationId});

  final String conversationId;
  final ConversationFeedState state = ConversationFeedState();
  final Map<String, ConversationFeedItem> _byId = <String, ConversationFeedItem>{};

  List<ChatMessage> get visibleMessages => state.items
      .map((item) => item.message)
      .whereType<ChatMessage>()
      .toList(growable: false);

  void clear() {
    state.items.clear();
    _byId.clear();
    state.hasOlder = false;
    state.olderCursor = '';
    state.loadingNewest = false;
    state.loadingOlder = false;
    state.newestError = '';
    state.olderError = '';
    state.liveConnected = false;
    state.reconnecting = false;
  }

  void mergeNewestPage(ConversationFeedPage page) {
    _mergeItems(page.items);
    state.hasOlder = page.hasOlder;
    state.olderCursor = page.olderCursor;
    state.newestError = '';
  }

  void mergeOlderPage(ConversationFeedPage page) {
    _mergeItems(page.items);
    state.hasOlder = page.hasOlder;
    state.olderCursor = page.olderCursor;
    state.olderError = '';
  }

  void mergeLiveMessage(ChatMessage message) {
    _mergeItems(<ConversationFeedItem>[
      ConversationFeedItem.message(
        conversationId: conversationId,
        message: message,
      ),
    ]);
  }

  void mergeFinalizedMessage(
    ChatMessage message, {
    String replacesId = '',
  }) {
    final replacement = ConversationFeedItem.message(
      conversationId: conversationId,
      message: message,
    );
    final oldId = replacesId.trim().isEmpty
        ? stableConversationFeedMessageId(message)
        : 'message:${replacesId.trim()}';
    if (_byId.containsKey(oldId)) {
      _byId.remove(oldId);
      state.items.removeWhere((item) => item.id == oldId);
    }
    _mergeItems(<ConversationFeedItem>[replacement]);
  }

  void _mergeItems(List<ConversationFeedItem> incoming) {
    for (final item in incoming) {
      final existing = _byId[item.id];
      if (existing == null) {
        _byId[item.id] = item;
        state.items.add(item);
        continue;
      }
      final index = state.items.indexWhere((candidate) => candidate.id == item.id);
      _byId[item.id] = item;
      if (index >= 0) {
        state.items[index] = item;
      }
    }
    state.items.sort(compareConversationFeedItems);
  }
}

String stableConversationFeedMessageId(ChatMessage message) {
  final id = message.id.trim();
  if (id.isNotEmpty) {
    return 'message:$id';
  }
  final seq = message.seq;
  if (seq > 0) {
    return 'message:seq:$seq:${message.role.name}';
  }
  return 'message:local:${message.role.name}:${message.startedAt.microsecondsSinceEpoch}:${identityHashCode(message)}';
}

int compareConversationFeedItems(
  ConversationFeedItem a,
  ConversationFeedItem b,
) {
  if (a.orderSeq > 0 && b.orderSeq > 0 && a.orderSeq != b.orderSeq) {
    return a.orderSeq.compareTo(b.orderSeq);
  }
  final time = a.orderTime.compareTo(b.orderTime);
  if (time != 0) {
    return time;
  }
  final kind = _conversationFeedKindPriority(a.kind)
      .compareTo(_conversationFeedKindPriority(b.kind));
  if (kind != 0) {
    return kind;
  }
  return a.id.compareTo(b.id);
}

int _conversationFeedKindPriority(ConversationFeedItemKind kind) {
  switch (kind) {
    case ConversationFeedItemKind.userMessage:
      return 0;
    case ConversationFeedItemKind.assistantMessage:
      return 1;
    case ConversationFeedItemKind.status:
      return 2;
    case ConversationFeedItemKind.error:
      return 3;
  }
}
```

- [ ] **Step 5: Run the feed controller tests and note the expected tie-id issue**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart
```

Expected: Most tests compile. The tie-order test may fail because both `user('a')` and `assistant('a')` produce `message:a`. This reveals the stable ID collision that must be fixed in Step 6.

- [ ] **Step 6: Fix stable IDs to include role for backend message ids**

In `runtime_conversation_feed.dart`, replace `stableConversationFeedMessageId` with:

```dart
String stableConversationFeedMessageId(ChatMessage message) {
  final id = message.id.trim();
  if (id.isNotEmpty) {
    return 'message:${message.role.name}:$id';
  }
  final seq = message.seq;
  if (seq > 0) {
    return 'message:${message.role.name}:seq:$seq';
  }
  return 'message:local:${message.role.name}:${message.startedAt.microsecondsSinceEpoch}:${identityHashCode(message)}';
}
```

Update test expectations in `conversation_feed_controller_test.dart` from `message:msg-3`, `message:msg-4`, and tie-order IDs to role-qualified IDs:

```dart
expect(controller.state.items.map((item) => item.id), [
  'message:user:msg-3',
  'message:assistant:msg-4',
]);
```

and:

```dart
expect(controller.state.items.map((item) => item.id), [
  'message:user:a',
  'message:assistant:a',
  'message:assistant:b',
]);
```

Also update `mergeFinalizedMessage` old-id construction to match role-qualified ids:

```dart
final oldId = replacesId.trim().isEmpty
    ? stableConversationFeedMessageId(message)
    : 'message:${message.role.name}:${replacesId.trim()}';
```

- [ ] **Step 7: Run feed controller tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart \
  clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_feed.dart \
  clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart
git commit -m "feat: add canonical conversation feed controller"
```

---

### Task 2: Attach the feed controller to `ChatConversation`

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart`

- [ ] **Step 1: Add failing tests for `ChatConversation` feed synchronization**

Append this group to `conversation_feed_controller_test.dart`:

```dart
group('ChatConversation canonical feed integration', () {
  test('replaceMessagesFromFeed sorts and dedupes conversation messages', () {
    final chat = ChatConversation(id: 'chat-1', title: 'Chat');
    final first = ChatMessage.user(
      'first',
      id: 'msg-1',
      seq: 1,
      startedAt: DateTime.utc(2026, 1, 1, 0, 0, 1),
    );
    final second = ChatMessage.assistant(
      'second',
      id: 'msg-2',
      seq: 2,
      startedAt: DateTime.utc(2026, 1, 1, 0, 0, 2),
    );
    final secondReplay = ChatMessage.assistant(
      'second replay',
      id: 'msg-2',
      seq: 2,
      startedAt: DateTime.utc(2026, 1, 1, 0, 0, 2),
    );

    chat.replaceMessagesFromFeed(ConversationFeedPage.messages(
      conversationId: 'chat-1',
      messages: [second, first, secondReplay],
      olderCursor: 'before-1',
      hasOlder: true,
    ));

    expect(chat.messages.map((message) => message.text), [
      'first',
      'second replay',
    ]);
    expect(chat.hasMoreBefore, isTrue);
    expect(chat.feedController.state.olderCursor, 'before-1');
  });

  test('mergeLiveMessageIntoFeed updates chat.messages without duplicates', () {
    final chat = ChatConversation(id: 'chat-1', title: 'Chat');
    final live = ChatMessage.assistant(
      'working',
      id: 'msg-2',
      seq: 2,
      turnDone: false,
    );
    final replay = ChatMessage.assistant(
      'working more',
      id: 'msg-2',
      seq: 2,
      turnDone: false,
    );

    chat.mergeLiveMessageIntoFeed(live);
    chat.mergeLiveMessageIntoFeed(replay);

    expect(chat.messages, hasLength(1));
    expect(chat.messages.single.text, 'working more');
    expect(chat.messages.single.turnDone, isFalse);
  });
});
```

- [ ] **Step 2: Run tests and verify missing methods fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart
```

Expected: FAIL with missing `replaceMessagesFromFeed` and `mergeLiveMessageIntoFeed`.

- [ ] **Step 3: Add feed controller field and sync helpers**

In `ChatConversation` in `runtime_chat_conversation.dart`, add this field after `final toolFeed = <RuntimeTool>[];`:

```dart
  late final ConversationFeedController feedController =
      ConversationFeedController(conversationId: canonicalChatHistoryId(id));
```

Add these methods before `compactBody()`:

```dart
  void replaceMessagesFromFeed(ConversationFeedPage page) {
    feedController.clear();
    feedController.mergeNewestPage(page);
    messages
      ..clear()
      ..addAll(feedController.visibleMessages);
    hasMoreBefore = feedController.state.hasOlder;
    markBodyHydrated();
  }

  void mergeOlderMessagesFromFeed(ConversationFeedPage page) {
    feedController.mergeOlderPage(page);
    messages
      ..clear()
      ..addAll(feedController.visibleMessages);
    hasMoreBefore = feedController.state.hasOlder;
  }

  void mergeLiveMessageIntoFeed(ChatMessage message) {
    feedController.mergeLiveMessage(message);
    messages
      ..clear()
      ..addAll(feedController.visibleMessages);
  }

  void mergeFinalizedMessageIntoFeed(
    ChatMessage message, {
    String replacesId = '',
  }) {
    feedController.mergeFinalizedMessage(message, replacesId: replacesId);
    messages
      ..clear()
      ..addAll(feedController.visibleMessages);
  }
```

- [ ] **Step 4: Keep compaction clearing the canonical feed too**

In `compactBody()` in `runtime_chat_conversation.dart`, after `messages.clear();`, add:

```dart
    feedController.clear();
```

- [ ] **Step 5: Run integration tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart \
  clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart
git commit -m "feat: sync chat conversations through canonical feed"
```

---

### Task 3: Route chat hydration and earlier-message loading through the feed

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart`

- [ ] **Step 1: Add a test for converting conversation detail to a feed page**

Append this test to `conversation_feed_controller_test.dart`:

```dart
test('ConversationFeedPage.messages mirrors backend window metadata', () {
  final page = ConversationFeedPage.messages(
    conversationId: 'chat-1',
    messages: [
      ChatMessage.user('hello', id: 'msg-1', seq: 1),
      ChatMessage.assistant('hi', id: 'msg-2', seq: 2),
    ],
    olderCursor: 'before-1',
    hasOlder: true,
  );

  expect(page.conversationId, 'chat-1');
  expect(page.items, hasLength(2));
  expect(page.olderCursor, 'before-1');
  expect(page.hasOlder, isTrue);
});
```

- [ ] **Step 2: Run the feed tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart
```

Expected: PASS. This test documents the page adapter expected by app hydration.

- [ ] **Step 3: Update `_hydrateProjectChat` to initialize canonical feed state**

In `taste_code_home_chat_history.dart`, find the success path that creates `detail = ConversationDetail.fromProjectConversation(...)`. Immediately after `detail.chat` has copied live fields from the current chat, add:

```dart
      detail.chat.replaceMessagesFromFeed(ConversationFeedPage.messages(
        conversationId: chatId,
        messages: detail.chat.messages,
        olderCursor: detail.conversation.displayWindowFrom,
        hasOlder: detail.chat.hasMoreBefore,
      ));
```

If `ConversationDetail` does not expose the raw `conversation` as `detail.conversation`, use the already available local `conversation` variable from `_hydrateProjectChat`:

```dart
      detail.chat.replaceMessagesFromFeed(ConversationFeedPage.messages(
        conversationId: chatId,
        messages: detail.chat.messages,
        olderCursor: conversation.displayWindowFrom,
        hasOlder: detail.chat.hasMoreBefore,
      ));
```

- [ ] **Step 4: Update `_loadEarlierMessagesForActiveChat` replacement path**

In `_loadEarlierMessagesForActiveChat`, after `detail.chat` copies current live fields and before recording performance, insert:

```dart
      detail.chat.replaceMessagesFromFeed(ConversationFeedPage.messages(
        conversationId: chatId,
        messages: detail.chat.messages,
        olderCursor: conversation.displayWindowFrom,
        hasOlder: detail.chat.hasMoreBefore,
      ));
```

This keeps the existing full-detail fetch behavior but canonicalizes ordering and dedupe before assigning `detail.chat` into `_chats`.

- [ ] **Step 5: Run targeted Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart test/conversation_active_turn_isolation_test.dart
```

Expected: PASS. If `conversation_active_turn_isolation_test.dart` has unrelated existing failures, capture the failing test names and run `flutter test test/conversation_feed_controller_test.dart` as the required pass for this task before fixing unrelated failures separately.

- [ ] **Step 6: Commit hydration feed integration**

Commit:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart \
  clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart
git commit -m "feat: hydrate chat history through canonical feed"
```

---

### Task 4: Canonicalize live turn updates and finalization

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Test: `clients/flutter/tastecode_ui/test/vllm_conversation_model_test.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart`

- [ ] **Step 1: Locate active assistant mutation call sites**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "activeAssistant|appendText\(|appendReasoning\(|markTurnDone\(|insertChatMessageInDisplayOrder|messages\.add\(" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart
```

Expected: output lists the exact live mutation sites. Keep this output open while editing.

- [ ] **Step 2: Add a vLLM feed regression test**

Append this test inside the existing `group('vLLM chat conversation model regressions', ...)` in `vllm_conversation_model_test.dart`:

```dart
test('canonical feed live replay preserves vLLM chronology without duplicates', () {
  final chat = ChatConversation(id: 'chat-1', title: 'Chat');
  final live = ChatMessage.assistant(
    '',
    id: 'assistant-live-1',
    seq: 2,
    turnDone: false,
    conversationDisplayMode: ConversationDisplayMode.vllm,
  );
  live.appendReasoning('Think first.');
  live.appendText('I will inspect.');
  live.upsertTool(RuntimeTool(
    id: 'call-1',
    name: 'bash',
    input: '{"command":"pwd"}',
    output: '/repo',
    isError: false,
    running: false,
  ));

  final replay = ChatMessage.assistant(
    '',
    id: 'assistant-live-1',
    seq: 2,
    turnDone: false,
    conversationDisplayMode: ConversationDisplayMode.vllm,
  );
  replay.appendReasoning('Think first.');
  replay.appendText('I will inspect.');
  replay.upsertTool(RuntimeTool(
    id: 'call-1',
    name: 'bash',
    input: '{"command":"pwd"}',
    output: '/repo',
    isError: false,
    running: false,
  ));

  chat.mergeLiveMessageIntoFeed(live);
  chat.mergeLiveMessageIntoFeed(replay);

  expect(chat.messages, hasLength(1));
  expect(chat.messages.single.displayElements.map((e) => e.kind), [
    ConversationElementKind.reasoning,
    ConversationElementKind.text,
    ConversationElementKind.tool,
  ]);
});
```

- [ ] **Step 3: Run the regression test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/vllm_conversation_model_test.dart --plain-name "canonical feed live replay preserves vLLM chronology without duplicates"
```

Expected: PASS after Task 2. This pins the behavior before app integration.

- [ ] **Step 4: Add a small helper on `_TasteCodeHomeState` for live feed sync**

In the most appropriate app extension file among the three located in Step 1, add this private helper inside the `_TasteCodeHomeState` extension:

```dart
  void _syncActiveAssistantIntoCanonicalFeed(ChatConversation chat) {
    final assistant = chat.activeAssistant;
    if (assistant == null) {
      return;
    }
    chat.mergeLiveMessageIntoFeed(assistant);
  }
```

If the file already has live turn helpers, place it near those helpers. Do not create a new global function.

- [ ] **Step 5: Call the helper after active assistant mutations**

At each call site from Step 1 where the active assistant is mutated by streaming text, reasoning, tool updates, workforce updates, or status activity, add:

```dart
      _syncActiveAssistantIntoCanonicalFeed(chat);
```

Use the local chat variable already present at that site. If the site only has `_activeChat`, use:

```dart
      _syncActiveAssistantIntoCanonicalFeed(_activeChat);
```

Place the call before `_queueNotification('activeConversation')` or `_activeTurnRevision.value++` so the rebuild sees canonical messages.

- [ ] **Step 6: Finalization uses canonical replacement**

Where the assistant turn is marked done and final message state is known, replace direct duplicate-prone `messages.add(...)` or separate active assistant insertion with:

```dart
      chat.mergeFinalizedMessageIntoFeed(
        assistant,
        replacesId: assistant.id,
      );
```

If finalization mutates the same `ChatMessage` instance rather than creating a new final one, use:

```dart
      chat.mergeLiveMessageIntoFeed(assistant);
```

The key rule is that the final assistant must pass through `ConversationFeedController`, not be appended separately to `chat.messages`.

- [ ] **Step 7: Run active-turn and vLLM tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/vllm_conversation_model_test.dart test/conversation_active_turn_isolation_test.dart
```

Expected: PASS. If active-turn isolation has unrelated failures from the existing branch, run and record this narrower command as the minimum required pass:

```bash
flutter test test/vllm_conversation_model_test.dart --plain-name "canonical feed live replay preserves vLLM chronology without duplicates"
```

- [ ] **Step 8: Commit live feed integration**

Commit:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart \
  clients/flutter/tastecode_ui/test/vllm_conversation_model_test.dart
git commit -m "feat: merge live turn updates through canonical feed"
```

---

### Task 5: Move older running activity into canonical feed items

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart`

- [ ] **Step 1: Add a failing test for paged activity dedupe**

Append this test to `conversation_feed_controller_test.dart`:

```dart
test('older paged activity merges into the assistant message once', () {
  final message = ChatMessage.assistant(
    'final',
    id: 'assistant-1',
    seq: 2,
    turnDone: false,
  );
  final tool = RuntimeTool(
    id: 'tool-1',
    name: 'bash',
    input: '{"command":"pwd"}',
    output: '/repo',
    isError: false,
    running: false,
  );
  final page = PagedActivityPage(
    items: [ConversationElement.tool(tool), ConversationElement.tool(tool)],
    itemIds: ['tool-1', 'tool-1'],
    hasOlderActivity: false,
    olderActivityCursor: '',
    activityPageSize: 8,
  );

  message.prependOlderPagedActivity(page);

  final toolElements = message.displayElements
      .where((element) => element.kind == ConversationElementKind.tool)
      .toList();
  expect(toolElements, hasLength(1));
  expect(toolElements.single.tool?.id, 'tool-1');
});
```

Use the actual `PagedActivityPage` constructor field names in `runtime_project_chat_models.dart` if they differ. The expected behavior is one rendered tool element after duplicate older activity input.

- [ ] **Step 2: Run the test and verify current behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart --plain-name "older paged activity merges into the assistant message once"
```

Expected: FAIL if duplicate activity elements are currently inserted, or PASS if existing `prependOlderPagedActivity` already dedupes. Continue either way to route through the canonical feed.

- [ ] **Step 3: Strengthen `prependOlderPagedActivity` dedupe**

In `runtime_chat_message.dart`, find `prependOlderPagedActivity`. Ensure it uses `PagedActivityState.itemIds` as the only dedupe source and skips any incoming page item whose id already exists. The core loop should look like:

```dart
    final newItems = <ConversationElement>[];
    for (var index = 0; index < page.items.length; index++) {
      final item = page.items[index];
      final itemId = index < page.itemIds.length ? page.itemIds[index] : '';
      final stableId = itemId.trim().isNotEmpty
          ? itemId.trim()
          : _stablePagedActivityElementId(item, index);
      if (!activity.itemIds.add(stableId)) {
        continue;
      }
      newItems.add(item);
    }
    activity.items.insertAll(0, newItems);
```

If `_stablePagedActivityElementId` does not exist, add it near `_conversationElementFromPagedActivityMessage`:

```dart
String _stablePagedActivityElementId(ConversationElement element, int index) {
  final tool = element.tool;
  if (tool != null) {
    final id = tool.id.trim();
    if (id.isNotEmpty) {
      return 'tool:$id';
    }
    return 'tool:${tool.name}:${tool.input}:${tool.output}';
  }
  final text = element.text.trim();
  return '${element.kind.name}:$index:$text';
}
```

- [ ] **Step 4: After loading older activity, re-merge the target assistant into the chat feed**

In `_loadOlderActivityForActiveChat` in `taste_code_home_chat_history.dart`, after:

```dart
        target.prependOlderPagedActivity(page);
```

add:

```dart
        currentChat.mergeLiveMessageIntoFeed(target);
```

This keeps activity changes flowing through the canonical `messages` list rather than remaining only as nested mutable state.

- [ ] **Step 5: Run tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart
```

Expected: PASS.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart \
  clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart
git commit -m "feat: dedupe older running activity in canonical feed"
```

---

### Task 6: Surface lazy loading and older-activity errors in the conversation UI

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`

- [ ] **Step 1: Add widget harness inputs for lazy-load callbacks and errors**

Modify `ConversationSurfaceTestHarness` in `taste_code_home_content.dart` to accept these fields:

```dart
    this.hasMoreBefore = false,
    this.loadingEarlierMessages = false,
    this.onLoadEarlierMessages,
    this.loadingOlderActivity = false,
    this.onLoadOlderActivity,
```

Add matching final fields:

```dart
  final bool hasMoreBefore;
  final bool loadingEarlierMessages;
  final VoidCallback? onLoadEarlierMessages;
  final bool loadingOlderActivity;
  final VoidCallback? onLoadOlderActivity;
```

Pass them through to `_TasteCodeConversationSurface`:

```dart
          hasMoreBefore: widget.hasMoreBefore,
          loadingEarlierMessages: widget.loadingEarlierMessages,
          onLoadEarlierMessages: widget.onLoadEarlierMessages,
          loadingOlderActivity: widget.loadingOlderActivity,
          onLoadOlderActivity: widget.onLoadOlderActivity,
```

- [ ] **Step 2: Add a widget test for load-earlier controls**

Append to `conversation_active_turn_isolation_test.dart`:

```dart
testWidgets('conversation surface exposes lazy older loaders without hiding live tail',
    (tester) async {
  var earlierLoads = 0;
  var activityLoads = 0;
  final assistant = ChatMessage.assistant(
    'Live answer',
    id: 'assistant-live',
    seq: 2,
    turnDone: false,
  );
  assistant.pagedActivity = PagedActivityState(
    items: [ConversationElement.text('older activity already loaded')],
    itemIds: {'activity-1'},
    hasOlderActivity: true,
    olderActivityCursor: 'before-activity-1',
  );

  await tester.pumpWidget(ConversationSurfaceTestHarness(
    messages: [
      ChatMessage.user('Prompt', id: 'user-1', seq: 1),
      assistant,
    ],
    running: true,
    hasMoreBefore: true,
    onLoadEarlierMessages: () => earlierLoads += 1,
    onLoadOlderActivity: () => activityLoads += 1,
  ));

  expect(find.text('Live answer'), findsOneWidget);
  expect(find.text('Load earlier messages'), findsOneWidget);
  expect(find.text('Load older running activity'), findsOneWidget);

  await tester.tap(find.text('Load earlier messages'));
  await tester.pump();
  await tester.tap(find.text('Load older running activity'));
  await tester.pump();

  expect(earlierLoads, 1);
  expect(activityLoads, 1);
  expect(find.text('Live answer'), findsOneWidget);
});
```

- [ ] **Step 3: Run the widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_active_turn_isolation_test.dart --plain-name "conversation surface exposes lazy older loaders without hiding live tail"
```

Expected: PASS after Step 1 if the existing banners are present.

- [ ] **Step 4: Add inline older activity error banner support**

In `_TasteCodeConversationSurface`, add a constructor parameter:

```dart
    this.olderActivityError = '',
```

Add a field:

```dart
  final String olderActivityError;
```

Pass it from `ConversationSurfaceTestHarness` with a new harness field if test coverage is added. In `taste_code_home_adapters.dart`, compute the active chat's older activity error:

```dart
      olderActivityError: _olderActivityErrorForChat(activeChat),
```

Add helper in the adapter extension:

```dart
  String _olderActivityErrorForChat(ChatConversation chat) {
    for (final message in chat.messages.reversed) {
      final error = message.pagedActivity?.olderActivityError.trim() ?? '';
      if (error.isNotEmpty) {
        return error;
      }
    }
    return '';
  }
```

- [ ] **Step 5: Render the error without clearing visible messages**

In `_TasteCodeConversationSurfaceState.build`, adjust the `hasOlderActivity` control slot block. Replace the current `_LoadEarlierMessagesBanner` for older activity with:

```dart
                          if (widget.olderActivityError.trim().isNotEmpty) {
                            return _LoadEarlierMessagesBanner(
                              label: 'Retry older running activity',
                              loadingLabel: 'Loading older activity…',
                              loading: widget.loadingOlderActivity,
                              onLoad: widget.onLoadOlderActivity ?? () {},
                              detail: widget.olderActivityError.trim(),
                            );
                          }
                          return _LoadEarlierMessagesBanner(
                            label: 'Load older running activity',
                            loadingLabel: 'Loading older activity…',
                            loading: widget.loadingOlderActivity,
                            onLoad: widget.onLoadOlderActivity ?? () {},
                          );
```

Modify `_LoadEarlierMessagesBanner` constructor to accept:

```dart
    this.detail = '',
```

Add field:

```dart
  final String detail;
```

Replace its `label` child with a `Column` so the error detail appears below the retry label:

```dart
            label: AnimatedSwitcher(
              duration: const Duration(milliseconds: 180),
              switchInCurve: Curves.easeOutCubic,
              switchOutCurve: Curves.easeInCubic,
              child: Column(
                key: ValueKey('$loading-$label-$detail'),
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    loading ? loadingLabel : label,
                    style: TextStyle(
                      color: palette.neutralActive,
                      fontSize: 12,
                      fontWeight: tcAppStrongFontWeight,
                    ),
                  ),
                  if (detail.trim().isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Text(
                      detail.trim(),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      textAlign: TextAlign.center,
                      style: TextStyle(
                        color: palette.error,
                        fontSize: 11,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                  ],
                ],
              ),
            ),
```

- [ ] **Step 6: Run widget tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_active_turn_isolation_test.dart
```

Expected: PASS. If the whole file has unrelated existing failures, run the new plain-name test and record the unrelated failures separately.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart \
  clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart
git commit -m "feat: expose lazy conversation feed loading states"
```

---

### Task 7: Remove redundant render-time duplicate filters covered by the canonical feed

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`

- [ ] **Step 1: Add a controller test for status-only duplicate suppression**

Append this test to `conversation_feed_controller_test.dart`:

```dart
test('canonical feed hides status-only running assistant when real assistant arrives', () {
  final controller = ConversationFeedController(conversationId: 'chat-1');
  final status = ChatMessage.assistant(
    '',
    id: 'assistant-status',
    seq: 2,
    turnDone: false,
  );
  final real = ChatMessage.assistant(
    'Real content',
    id: 'assistant-real',
    seq: 2,
    turnDone: false,
  );

  controller.mergeLiveMessage(status);
  controller.mergeLiveMessage(real);

  expect(controller.visibleMessages.map((message) => message.text), [
    'Real content',
  ]);
});
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart --plain-name "canonical feed hides status-only running assistant when real assistant arrives"
```

Expected: FAIL because both status-only and real assistant are visible.

- [ ] **Step 3: Move status-only suppression into `ConversationFeedController.visibleMessages`**

In `runtime_conversation_feed.dart`, change `visibleMessages` to:

```dart
  List<ChatMessage> get visibleMessages {
    final messages = state.items
        .map((item) => item.message)
        .whereType<ChatMessage>()
        .toList(growable: false);
    return dedupeConversationFeedStatusOnlyAssistantBlocks(messages);
  }
```

Add these helpers to `runtime_conversation_feed.dart`:

```dart
List<ChatMessage> dedupeConversationFeedStatusOnlyAssistantBlocks(
  List<ChatMessage> messages,
) {
  if (messages.length < 2) {
    return messages;
  }
  final hidden = <ChatMessage>{};
  for (var index = 0; index < messages.length; index++) {
    final message = messages[index];
    if (!_conversationFeedStatusOnlyRunningAssistant(message)) {
      continue;
    }
    final laterAssistant = _nextConversationFeedAssistantInSameTurn(
      messages,
      index + 1,
    );
    if (laterAssistant != null) {
      hidden.add(message);
    }
  }
  if (hidden.isEmpty) {
    return messages;
  }
  return messages.where((message) => !hidden.contains(message)).toList();
}

ChatMessage? _nextConversationFeedAssistantInSameTurn(
  List<ChatMessage> messages,
  int startIndex,
) {
  for (var index = startIndex; index < messages.length; index++) {
    final message = messages[index];
    if (message.role == MessageRole.user) {
      return null;
    }
    if (message.role == MessageRole.assistant) {
      return message;
    }
  }
  return null;
}

bool _conversationFeedStatusOnlyRunningAssistant(ChatMessage message) {
  if (message.role != MessageRole.assistant || message.turnDone) {
    return false;
  }
  return message.text.trim().isEmpty &&
      message.reasoningText.trim().isEmpty &&
      message.asks.isEmpty &&
      message.tools.isEmpty &&
      (message.workforce == null || message.workforce!.isEmpty) &&
      message.turnSummary == null &&
      message.elements.isEmpty;
}
```

- [ ] **Step 4: Simplify `_TasteCodeConversationSurface` to trust canonical messages**

In `taste_code_home_content.dart`, replace:

```dart
    final allVisibleMessages = _dedupedConversationStatusOnlyAssistantBlocks(
      orderedMessages,
    );
```

with:

```dart
    final allVisibleMessages = orderedMessages;
```

Do not delete `_dedupedConversationStatusOnlyAssistantBlocks` yet. Keeping it for one release is acceptable if other tests still reference it indirectly. The active surface should no longer depend on it when data came through `ChatConversation.feedController`.

- [ ] **Step 5: Run tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart test/conversation_active_turn_isolation_test.dart
```

Expected: PASS, or run the feed controller full file plus any new/changed widget test if unrelated active-turn tests fail.

Commit:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_feed.dart \
  clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart \
  clients/flutter/tastecode_ui/test/conversation_feed_controller_test.dart
git commit -m "refactor: centralize conversation feed duplicate suppression"
```

---

### Task 8: Final verification and documentation update

**Files:**
- Modify: `docs/AutoByTaste/specs/2026-07-29-lazy-canonical-conversation-feed-design.md` only if implementation discovers a necessary spec clarification.
- Test: Flutter targeted suite.

- [ ] **Step 1: Run analyzer on the Flutter app**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only pre-existing warnings unrelated to files changed in this plan. Fix any analyzer errors introduced by this implementation before continuing.

- [ ] **Step 2: Run targeted Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_feed_controller_test.dart \
  test/vllm_conversation_model_test.dart \
  test/conversation_active_turn_isolation_test.dart \
  test/assistant_blurry_reveal_test.dart
```

Expected: PASS. `assistant_blurry_reveal_test.dart` is included because stable message keys and streaming assistant replacement can affect reveal behavior.

- [ ] **Step 3: Run a manual smoke scenario**

Start the app using the project’s normal Flutter/web run flow. If using the repo helper scripts, use the command already used by the team for this branch. Smoke steps:

1. Open a conversation with many messages.
2. Confirm newest messages show immediately.
3. Scroll near the top.
4. Confirm earlier messages or older running activity can be loaded without freezing the UI.
5. Start a turn, switch away, then reopen the running conversation.
6. Confirm the active turn appears in chronological order and does not duplicate after live updates arrive.
7. Let the turn finalize.
8. Confirm the final assistant response replaces the running assistant item instead of appearing below a duplicate.

- [ ] **Step 4: Update the spec only if behavior changed**

If implementation required changing a design decision, edit `docs/AutoByTaste/specs/2026-07-29-lazy-canonical-conversation-feed-design.md` with the exact new behavior. If the implementation matches the spec, do not edit the spec.

- [ ] **Step 5: Final commit**

If Step 4 changed the spec or Step 1/2 required small fixes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui lib docs/AutoByTaste/specs/2026-07-29-lazy-canonical-conversation-feed-design.md
git commit -m "test: verify lazy canonical conversation feed"
```

If there are no changes after verification, do not create an empty commit.

---

## Self-Review

### Spec coverage

- Same display for background-running and normal conversations: Tasks 2, 3, 4, and 6 route hydrated and live messages through one feed and existing conversation renderer.
- Newest/live first: Task 3 keeps newest page hydration; Task 4 merges live updates into the same state.
- Lazy older loading: Tasks 3, 5, and 6 preserve earlier-message and older-activity controls without prefetching all data.
- Chronological order: Task 1 implements deterministic ordering; Task 7 centralizes duplicate/status-only suppression.
- No redundant state or duplicates: Tasks 1, 2, 4, 5, and 7 dedupe by stable feed IDs and remove render-time dependence on duplicate filters.
- Error handling: Task 6 adds inline older-activity retry/error display without clearing visible messages.
- Testing: Tasks 1, 2, 4, 5, 6, 7, and 8 add unit, model, widget, analyzer, and smoke verification.

### Placeholder scan

No plan step uses placeholder markers, unspecified validation, or cross-task shorthand. Each code-changing task includes exact paths, code blocks, commands, expected results, and commit commands.

### Type consistency

The plan consistently uses `ConversationFeedController`, `ConversationFeedPage`, `ConversationFeedState`, `ConversationFeedItem`, `stableConversationFeedMessageId`, `replaceMessagesFromFeed`, `mergeOlderMessagesFromFeed`, `mergeLiveMessageIntoFeed`, and `mergeFinalizedMessageIntoFeed`. Later tasks depend on the APIs created in Tasks 1 and 2.
