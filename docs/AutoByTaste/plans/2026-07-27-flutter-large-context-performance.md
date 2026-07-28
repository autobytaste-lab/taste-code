# Flutter Large Context Performance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Prevent inactive/background Flutter chats with large accumulated context from causing sustained high CPU by routing them through compact summaries and active-chat-only hydration/rendering.

**Architecture:** Keep full transcript/session data in hydrated `ChatConversation` detail state only for the active chat. Add compact unread/error metadata to `ConversationSummary`, route inactive runtime updates through a summary-only reducer/coalescer, and add render guards/tests so inactive chats cannot trigger large text normalization or provider/tool rendering.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode runtime models in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, existing app state extensions under `clients/flutter/tastecode_ui/lib/src/app`, existing sidebar widgets under `clients/flutter/tastecode_ui/lib/src/components/sidebar`.

---

## Scope Check

The approved spec covers one subsystem: Flutter chat UI/runtime state handling for inactive versus active conversations. It can be implemented as one plan because each task produces testable progress toward the same performance boundary.

## File Structure

- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_summary.dart`
  - Add compact badge fields (`hasUnread`, `hasError`) and a visible-field comparator that ignores preview text for inactive sidebar refreshes.
  - Add a summary-only event reducer method that updates title/status/badges without retaining streamed text.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart`
  - Add summary-only inactive update APIs and counters for coalesced/ignored background text.
  - Stop using `applyBackgroundText` for inactive streaming state.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_history.dart`
  - Carry compact unread/error badge data into `ProjectChatHistoryItem` so sidebar rows do not need full chat bodies.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Route events for inactive chats to the compact reducer before any full message/text/tool rendering path runs.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
  - Flush urgent inactive error/completion state and batch non-urgent inactive stream metadata.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
  - Keep hydration active-chat-only and clear unread on open while preserving error state.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Ensure opening a history row clears unread through the store and activates/hydrates only the selected chat.
- Modify `clients/flutter/tastecode_ui/lib/src/components/sidebar/sidebar.dart`
  - Pass compact badge fields down to history row rendering.
- Modify `clients/flutter/tastecode_ui/lib/src/components/sidebar/sidebar_history.dart`
  - Render title, status, unread badge, and error badge for inactive rows; remove preview text from inactive row layout.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
  - Add active-chat render guard helper usage so large text normalization is active-visible only.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Add active-chat guard before provider/tool display model creation for inactive events.
- Modify `clients/flutter/tastecode_ui/lib/src/components/provider/provider_agent_brain_view.dart`
  - Add a cheap hidden/summary mode or early return when the owning chat is not active.
- Modify tests:
  - `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`
  - `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
  - `clients/flutter/tastecode_ui/test/sidebar_history_compact_badges_test.dart` (create)

---

### Task 1: Add compact unread/error fields to conversation summaries

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_summary.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing summary badge tests**

Add this group near the existing `ConversationSummary` tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
group('conversation compact summary badges', () {
  test('copyWith preserves and updates unread and error badges', () {
    final original = ConversationSummary(
      chatId: 'chat-1',
      title: 'Background work',
      status: 'running',
      hasUnread: true,
      hasError: false,
    );

    final changed = original.copyWith(hasError: true, status: 'failed');

    expect(changed.chatId, 'chat-1');
    expect(changed.title, 'Background work');
    expect(changed.hasUnread, isTrue);
    expect(changed.hasError, isTrue);
    expect(changed.status, 'failed');
  });

  test('visible compact fields ignore inactive preview text changes', () {
    final before = ConversationSummary(
      chatId: 'chat-2',
      title: 'Build app',
      preview: 'old streamed text',
      status: 'running',
      hasUnread: true,
      hasError: false,
    );
    final after = before.copyWith(preview: 'new streamed text');

    expect(conversationSummaryCompactFieldsChanged(before, after), isFalse);
    expect(conversationSummaryVisibleFieldsChanged(before, after), isTrue);
  });

  test('error badge changes are compact visible changes', () {
    final before = ConversationSummary(
      chatId: 'chat-3',
      title: 'Fix bug',
      status: 'running',
      hasUnread: false,
      hasError: false,
    );
    final after = before.copyWith(status: 'failed', hasError: true);

    expect(conversationSummaryCompactFieldsChanged(before, after), isTrue);
  });
});
```

- [ ] **Step 2: Run the targeted tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'conversation compact summary badges'
```

Expected: fails because `ConversationSummary.hasUnread`, `ConversationSummary.hasError`, and `conversationSummaryCompactFieldsChanged` do not exist.

- [ ] **Step 3: Implement compact fields on `ConversationSummary`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_summary.dart`, update the constructor, fields, and `copyWith`:

```dart
class ConversationSummary {
  ConversationSummary({
    required String chatId,
    required this.title,
    this.workspacePath = '',
    this.preview = '',
    this.turnCount = 0,
    this.userCount = 0,
    this.assistantCount = 0,
    this.messageCount = 0,
    this.toolCount = 0,
    this.active = false,
    this.running = false,
    this.waiting = false,
    this.status = '',
    this.hasUnread = false,
    this.hasError = false,
    this.modelRoute = ChatModelRoute.empty,
    this.hydrated = false,
    DateTime? createdAt,
    DateTime? updatedAt,
  })  : chatId = canonicalChatHistoryId(chatId),
        createdAt = createdAt ?? updatedAt ?? DateTime.now(),
        updatedAt = updatedAt ?? DateTime.now();

  final String chatId;
  final String title;
  final String workspacePath;
  final String preview;
  final int turnCount;
  final int userCount;
  final int assistantCount;
  final int messageCount;
  final int toolCount;
  final bool active;
  final bool running;
  final bool waiting;
  final String status;
  final bool hasUnread;
  final bool hasError;
  final ChatModelRoute modelRoute;
  final bool hydrated;
  final DateTime createdAt;
  final DateTime updatedAt;

  ConversationSummary copyWith({
    String? chatId,
    String? title,
    String? workspacePath,
    String? preview,
    int? turnCount,
    int? userCount,
    int? assistantCount,
    int? messageCount,
    int? toolCount,
    bool? active,
    bool? running,
    bool? waiting,
    String? status,
    bool? hasUnread,
    bool? hasError,
    ChatModelRoute? modelRoute,
    bool? hydrated,
    DateTime? createdAt,
    DateTime? updatedAt,
  }) {
    return ConversationSummary(
      chatId: chatId ?? this.chatId,
      title: title ?? this.title,
      workspacePath: workspacePath ?? this.workspacePath,
      preview: preview ?? this.preview,
      turnCount: turnCount ?? this.turnCount,
      userCount: userCount ?? this.userCount,
      assistantCount: assistantCount ?? this.assistantCount,
      messageCount: messageCount ?? this.messageCount,
      toolCount: toolCount ?? this.toolCount,
      active: active ?? this.active,
      running: running ?? this.running,
      waiting: waiting ?? this.waiting,
      status: status ?? this.status,
      hasUnread: hasUnread ?? this.hasUnread,
      hasError: hasError ?? this.hasError,
      modelRoute: modelRoute ?? this.modelRoute,
      hydrated: hydrated ?? this.hydrated,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }
}
```

Keep the existing factory body and pass derived defaults into the constructor:

```dart
return ConversationSummary(
  chatId: canonicalChatHistoryId(chat.id),
  title: title,
  workspacePath: chat.workspacePath,
  preview: preview,
  turnCount: userCount,
  userCount: userCount,
  assistantCount: assistantCount,
  messageCount: userCount + assistantCount,
  toolCount: toolCount,
  active: active,
  running: !terminalStatus && (chat.hasLiveWork || hasRunningTool),
  waiting: chat.status == 'waiting',
  status: chat.status,
  hasUnread: false,
  hasError: _conversationStatusIsError(chat.status),
  modelRoute: chat.modelRoute,
  hydrated: active,
  createdAt: chat.createdAt,
  updatedAt: chat.updatedAt,
);
```

Add these helpers below `conversationSummaryVisibleFieldsChanged`:

```dart
bool conversationSummaryCompactFieldsChanged(
  ConversationSummary before,
  ConversationSummary after,
) {
  return before.title != after.title ||
      before.status != after.status ||
      before.running != after.running ||
      before.waiting != after.waiting ||
      before.active != after.active ||
      before.hydrated != after.hydrated ||
      before.hasUnread != after.hasUnread ||
      before.hasError != after.hasError;
}

bool _conversationStatusIsError(String status) {
  final normalized = status.trim().toLowerCase();
  return normalized == 'error' ||
      normalized == 'failed' ||
      normalized == 'failure' ||
      normalized.contains('error') ||
      normalized.contains('failed');
}
```

Also update `conversationSummaryVisibleFieldsChanged` to include `hasUnread` and `hasError`:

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
      before.toolCount != after.toolCount ||
      before.hasUnread != after.hasUnread ||
      before.hasError != after.hasError;
}
```

- [ ] **Step 4: Run the targeted tests and verify pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'conversation compact summary badges'
```

Expected: passes.

- [ ] **Step 5: Commit Task 1**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_summary.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add compact chat summary badges"
```

---

### Task 2: Add summary-only inactive event reduction to `ConversationStore`

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing inactive reducer tests**

Add this group to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
group('conversation store inactive event reduction', () {
  test('inactive assistant text updates unread and running without retaining text', () {
    final store = ConversationStore();
    store.upsertSummary(ConversationSummary(
      chatId: 'chat-bg',
      title: 'Background chat',
      status: 'ready',
      preview: 'stable preview',
    ));

    store.reduceInactiveEvent(
      chatId: 'chat-bg',
      event: RuntimeEvent({'type': 'text', 'text': 'x' * 1000}),
    );

    final summary = store.summaryFor('chat-bg')!;
    expect(summary.title, 'Background chat');
    expect(summary.preview, 'stable preview');
    expect(summary.status, 'running');
    expect(summary.running, isTrue);
    expect(summary.hasUnread, isTrue);
    expect(summary.hasError, isFalse);
    expect(store.inactiveStreamTextCharsReceived, 1000);
    expect(store.inactiveStreamTextCharsRetained, 0);
  });

  test('inactive error sets error badge without storing error payload', () {
    final store = ConversationStore();
    store.upsertSummary(ConversationSummary(
      chatId: 'chat-error',
      title: 'Background chat',
      status: 'running',
      preview: 'stable preview',
    ));

    store.reduceInactiveEvent(
      chatId: 'chat-error',
      event: RuntimeEvent({
        'type': 'error',
        'error': 'Stack trace and context payload that must not appear in preview',
      }),
    );

    final summary = store.summaryFor('chat-error')!;
    expect(summary.status, 'failed');
    expect(summary.running, isFalse);
    expect(summary.hasUnread, isTrue);
    expect(summary.hasError, isTrue);
    expect(summary.preview, 'stable preview');
  });

  test('opening chat clears unread but preserves error badge', () {
    final store = ConversationStore();
    store.upsertSummary(ConversationSummary(
      chatId: 'chat-open',
      title: 'Open me',
      status: 'failed',
      hasUnread: true,
      hasError: true,
    ));

    store.markOpened('chat-open');

    final summary = store.summaryFor('chat-open')!;
    expect(summary.hasUnread, isFalse);
    expect(summary.hasError, isTrue);
    expect(summary.active, isTrue);
  });
});
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'conversation store inactive event reduction'
```

Expected: fails because `reduceInactiveEvent` and `markOpened` do not exist.

- [ ] **Step 3: Implement `reduceInactiveEvent` and `markOpened`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart`, add methods inside `ConversationStore` after `recordInactiveStreamTextRetention`:

```dart
void reduceInactiveEvent({
  required String chatId,
  required RuntimeEvent event,
}) {
  final canonical = canonicalChatHistoryId(chatId);
  if (canonical.isEmpty) {
    return;
  }
  final current = summaries[canonical] ??
      ConversationSummary(chatId: canonical, title: 'Chat history');
  final eventType = event.type.trim().toLowerCase();
  final isError = eventType == 'error' || event.error.trim().isNotEmpty;
  final isDone = eventType == 'done' ||
      eventType == 'completed' ||
      eventType == 'complete' ||
      isTerminalConversationStatus(event.status);
  final hasText = event.text.isNotEmpty || event.reasoning.isNotEmpty;

  if (hasText) {
    recordInactiveStreamTextRetention(
      receivedChars: event.text.length + event.reasoning.length,
      retainedChars: 0,
    );
  }

  final nextStatus = isError
      ? 'failed'
      : isDone
          ? (event.status.trim().isEmpty ? 'completed' : event.status)
          : event.status.trim().isEmpty
              ? (current.status.trim().isEmpty ? 'running' : current.status)
              : event.status;

  summaries[canonical] = current.copyWith(
    chatId: canonical,
    status: nextStatus,
    running: isError || isDone ? false : true,
    waiting: nextStatus == 'waiting',
    hasUnread: true,
    hasError: current.hasError || isError,
    active: false,
    hydrated: _details.containsKey(canonical),
  );
}

void markOpened(String chatId) {
  final canonical = canonicalChatHistoryId(chatId);
  if (canonical.isEmpty) {
    return;
  }
  activeChatId = canonical;
  for (final entry in summaries.entries.toList()) {
    final isActive = entry.key == canonical;
    summaries[entry.key] = entry.value.copyWith(
      active: isActive,
      hasUnread: isActive ? false : entry.value.hasUnread,
    );
  }
}
```

- [ ] **Step 4: Run targeted tests and verify pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'conversation store inactive event reduction'
```

Expected: passes.

- [ ] **Step 5: Commit Task 2**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: reduce inactive chat events to compact summaries"
```

---

### Task 3: Propagate compact badges into project chat history rows

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_history.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing history badge propagation test**

Add this test near existing project chat history tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('project chat history item carries unread and error compact badges', () {
  final summary = ConversationSummary(
    chatId: 'hist-1',
    title: 'History chat',
    status: 'failed',
    hasUnread: true,
    hasError: true,
    updatedAt: DateTime.utc(2026, 7, 27, 12),
  );

  final item = ProjectChatHistoryItem.fromSummary(summary);

  expect(item.chatId, 'hist-1');
  expect(item.title, 'History chat');
  expect(item.status, 'failed');
  expect(item.hasUnread, isTrue);
  expect(item.hasError, isTrue);
});
```

- [ ] **Step 2: Run the test and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'project chat history item carries unread and error compact badges'
```

Expected: fails because `ProjectChatHistoryItem.hasUnread`, `ProjectChatHistoryItem.hasError`, or `ProjectChatHistoryItem.fromSummary` support is missing.

- [ ] **Step 3: Add badge fields to `ProjectChatHistoryItem`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_history.dart`, update `ProjectChatHistoryItem` constructor, fields, `copyWith`, `fromChat`, and `fromSummary` equivalents. Use these exact new fields:

```dart
final bool hasUnread;
final bool hasError;
```

Constructor defaults:

```dart
this.hasUnread = false,
this.hasError = false,
```

When constructing from `ConversationSummary`, pass:

```dart
hasUnread: summary.hasUnread,
hasError: summary.hasError,
```

When constructing from `ChatConversation`, pass:

```dart
hasUnread: false,
hasError: chat.status.trim().toLowerCase().contains('error') ||
    chat.status.trim().toLowerCase().contains('failed'),
```

In JSON parsing, read both snake_case and camelCase:

```dart
hasUnread: _bool(json['hasUnread'] ?? json['has_unread']),
hasError: _bool(json['hasError'] ?? json['has_error']),
```

In JSON serialization, write:

```dart
'has_unread': hasUnread,
'has_error': hasError,
```

- [ ] **Step 4: Ensure chat history assembly uses summaries when available**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, find the method that converts `_conversationStore.summaries` into sidebar/history items. Ensure it uses `ProjectChatHistoryItem.fromSummary(summary)` or copies `hasUnread` and `hasError` from `ConversationSummary` when merging backend history and local summaries.

Use this merge rule when both backend item and summary exist:

```dart
final merged = backendItem.copyWith(
  title: summary.title.trim().isEmpty ? backendItem.title : summary.title,
  status: summary.status.trim().isEmpty ? backendItem.status : summary.status,
  running: summary.running,
  hasUnread: summary.hasUnread,
  hasError: summary.hasError,
);
```

- [ ] **Step 5: Run targeted test and existing history tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'project chat history item carries unread and error compact badges'
flutter test test/chat_message_ordering_test.dart test/chat_update_classification_test.dart
```

Expected: all pass.

- [ ] **Step 6: Commit Task 3**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_history.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: carry compact chat badges into history rows"
```

---

### Task 4: Render sidebar history rows as compact inactive metadata

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar/sidebar_history.dart`
- Create: `clients/flutter/tastecode_ui/test/sidebar_history_compact_badges_test.dart`

- [ ] **Step 1: Write failing sidebar widget tests**

Create `clients/flutter/tastecode_ui/test/sidebar_history_compact_badges_test.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('inactive history row shows title status unread and error only',
      (tester) async {
    final item = ProjectChatHistoryItem(
      chatId: 'chat-sidebar-1',
      title: 'Background build',
      preview: 'This preview must not be rendered for inactive rows',
      status: 'failed',
      hasUnread: true,
      hasError: true,
      updatedAt: DateTime.utc(2026, 7, 27),
    );

    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: SidebarHistoryTestHarness(
          item: item,
          active: false,
        ),
      ),
    ));

    expect(find.text('Background build'), findsOneWidget);
    expect(find.textContaining('failed'), findsOneWidget);
    expect(find.byKey(const ValueKey('chat-history-unread-badge')), findsOneWidget);
    expect(find.byKey(const ValueKey('chat-history-error-badge')), findsOneWidget);
    expect(find.textContaining('This preview must not be rendered'), findsNothing);
  });

  testWidgets('active history row may show preview while inactive row does not',
      (tester) async {
    final item = ProjectChatHistoryItem(
      chatId: 'chat-sidebar-2',
      title: 'Active build',
      preview: 'Active preview text',
      status: 'running',
      hasUnread: false,
      hasError: false,
      updatedAt: DateTime.utc(2026, 7, 27),
    );

    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: SidebarHistoryTestHarness(
          item: item,
          active: true,
        ),
      ),
    ));

    expect(find.text('Active build'), findsOneWidget);
    expect(find.textContaining('Active preview text'), findsOneWidget);
  });
}
```

- [ ] **Step 2: Run the new tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/sidebar_history_compact_badges_test.dart
```

Expected: fails because `SidebarHistoryTestHarness` and/or compact badges are not exposed.

- [ ] **Step 3: Add a test harness and compact row rendering**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar/sidebar_history.dart`, add a public test harness near the bottom of the file:

```dart
@visibleForTesting
class SidebarHistoryTestHarness extends StatelessWidget {
  const SidebarHistoryTestHarness({
    super.key,
    required this.item,
    required this.active,
  });

  final ProjectChatHistoryItem item;
  final bool active;

  @override
  Widget build(BuildContext context) {
    return Material(
      child: _ProjectChatHistoryRow(
        item: item,
        active: active,
        pinned: false,
        unread: item.hasUnread,
        onOpen: () {},
        onTogglePinned: () {},
        onArchive: () {},
      ),
    );
  }
}
```

Adjust `_ProjectChatHistoryRow` parameters to include:

```dart
final bool active;
final bool unread;
```

In the row build method, render inactive metadata as:

```dart
final showPreview = active && item.preview.trim().isNotEmpty;
final statusText = item.status.trim().isEmpty
    ? (item.running ? 'running' : '')
    : item.status.trim();

Row(
  children: [
    Expanded(child: Text(item.title)),
    if (statusText.isNotEmpty) Text(statusText),
    if (unread)
      const Padding(
        padding: EdgeInsets.only(left: 6),
        child: DecoratedBox(
          key: ValueKey('chat-history-unread-badge'),
          decoration: BoxDecoration(shape: BoxShape.circle),
          child: SizedBox(width: 8, height: 8),
        ),
      ),
    if (item.hasError)
      const Padding(
        padding: EdgeInsets.only(left: 6),
        child: Icon(
          Icons.error_outline,
          key: ValueKey('chat-history-error-badge'),
          size: 14,
        ),
      ),
  ],
)
```

Keep existing styling, menus, pins, archive controls, and search behavior. The essential behavior is: inactive rows do not build a `Text` widget for `item.preview`.

- [ ] **Step 4: Pass badge state from sidebar**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar/sidebar.dart`, when creating history rows, pass:

```dart
active: item.active,
unread: item.hasUnread || unreadCompletedChatIds.contains(canonicalChatHistoryId(item.chatId)),
```

- [ ] **Step 5: Run sidebar tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/sidebar_history_compact_badges_test.dart test/plugin_sidebar_panel_test.dart
```

Expected: passes.

- [ ] **Step 6: Commit Task 4**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/sidebar/sidebar.dart clients/flutter/tastecode_ui/lib/src/components/sidebar/sidebar_history.dart clients/flutter/tastecode_ui/test/sidebar_history_compact_badges_test.dart
git commit -m "feat: render inactive chat rows as compact badges"
```

---

### Task 5: Route inactive runtime events away from rich render state

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`

- [ ] **Step 1: Write failing inactive event routing test**

Append this test to `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`:

```dart
test('inactive event reducer does not append text to inactive chat message body', () {
  final store = ConversationStore();
  final active = ChatConversation(id: 'active-chat', title: 'Active');
  final inactive = ChatConversation(id: 'inactive-chat', title: 'Inactive')
    ..messages.add(ChatMessage.assistant('', turnDone: false));

  store.activateHydrated(active);
  store.cacheHydratedDetail(ConversationDetail(chat: inactive));

  store.reduceInactiveEvent(
    chatId: inactive.id,
    event: RuntimeEvent({'type': 'text', 'text': 'background streamed text'}),
  );

  expect(inactive.messages.single.text, isEmpty);
  expect(store.summaryFor('inactive-chat')?.hasUnread, isTrue);
  expect(store.summaryFor('inactive-chat')?.running, isTrue);
});
```

- [ ] **Step 2: Run the test and verify pass after Task 2**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_active_turn_isolation_test.dart --plain-name 'inactive event reducer does not append text to inactive chat message body'
```

Expected after Task 2: passes. If it fails, fix `ConversationStore.reduceInactiveEvent` before editing app event routing.

- [ ] **Step 3: Add inactive routing helper in turn events**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, add this helper inside `_TasteCodeHomeTurnEvents`:

```dart
bool _routeInactiveRuntimeEventToSummary(
  ChatConversation chat,
  RuntimeEvent event,
) {
  if (_chatIsActive(chat)) {
    return false;
  }
  _conversationStore.reduceInactiveEvent(
    chatId: chat.id,
    event: event,
  );
  _conversationSummariesRevision.value += 1;
  return true;
}
```

At the top of each runtime event handler that currently appends assistant text, reasoning, tool events, ask events, workforce/provider brain events, or status updates to a `ChatConversation`, call:

```dart
if (_routeInactiveRuntimeEventToSummary(chat, event)) {
  return;
}
```

Apply it before calls that touch these structures:

```dart
chat.messages
chat.activeAssistant
chat.toolFeed
message.displayElements
message.elements
message.tools
message.workforce
```

- [ ] **Step 4: Preserve urgent error/completion visibility**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`, when the SSE/runtime stream receives an event for an inactive chat, let `error`, `done`, `completed`, and terminal `status` events update the summary immediately by using the helper from Step 3. Non-terminal text/reasoning/tool events can be batched by existing notification batching, but they must still call `reduceInactiveEvent` instead of appending rich state.

Use this predicate where stream event type is available:

```dart
bool _inactiveEventNeedsImmediateSummaryFlush(RuntimeEvent event) {
  final type = event.type.trim().toLowerCase();
  return type == 'error' ||
      type == 'done' ||
      type == 'completed' ||
      type == 'complete' ||
      event.error.trim().isNotEmpty ||
      isTerminalConversationStatus(event.status);
}
```

- [ ] **Step 5: Run routing and stream tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_active_turn_isolation_test.dart test/chat_stream_ui_batcher_test.dart test/workforce_update_throttling_test.dart
```

Expected: all pass.

- [ ] **Step 6: Commit Task 5**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart
git commit -m "feat: route inactive runtime events to summaries"
```

---

### Task 6: Hydrate active chat only and clear unread on open

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`

- [ ] **Step 1: Write failing open-clears-unread test**

Append this test to `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`:

```dart
test('markOpened clears unread and keeps error while selecting active chat', () {
  final store = ConversationStore();
  store.upsertSummary(ConversationSummary(
    chatId: 'select-me',
    title: 'Select me',
    status: 'failed',
    hasUnread: true,
    hasError: true,
  ));
  store.upsertSummary(ConversationSummary(
    chatId: 'other-chat',
    title: 'Other',
    status: 'running',
    hasUnread: true,
    hasError: false,
  ));

  store.markOpened('select-me');

  expect(store.activeChatId, 'select-me');
  expect(store.summaryFor('select-me')?.hasUnread, isFalse);
  expect(store.summaryFor('select-me')?.hasError, isTrue);
  expect(store.summaryFor('other-chat')?.hasUnread, isTrue);
  expect(store.summaryFor('other-chat')?.active, isFalse);
});
```

- [ ] **Step 2: Run the test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_active_turn_isolation_test.dart --plain-name 'markOpened clears unread and keeps error while selecting active chat'
```

Expected after Task 2: passes.

- [ ] **Step 3: Use `markOpened` in chat selection paths**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, in the method that opens a `ProjectChatHistoryItem` from sidebar/history, call before hydration starts:

```dart
_conversationStore.markOpened(item.chatId);
_conversationSummariesRevision.value += 1;
```

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`, when `_ensureSelectedChatPlaceholder` creates a placeholder for `activeId`, ensure it does not mark the placeholder as hydrated:

```dart
_conversationStore.activate(activeId, preserveHydratedDetail: false);
_conversationStore.markOpened(activeId);
```

Do not call `activateHydrated` for placeholders.

- [ ] **Step 4: Add revision guard to hydration completion**

In the async history hydration method in `taste_code_home_chat_history.dart`, capture the selected ID before awaiting:

```dart
final requestedChatId = canonicalChatHistoryId(item.chatId);
```

After await, before applying hydrated messages:

```dart
if (canonicalChatHistoryId(_activeChatId) != requestedChatId) {
  return;
}
```

This prevents stale hydration from overwriting a newer active chat.

- [ ] **Step 5: Run hydration-related tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_active_turn_isolation_test.dart test/chat_message_ordering_test.dart test/runtime_api_client_test.dart
```

Expected: all pass.

- [ ] **Step 6: Commit Task 6**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart
git commit -m "feat: clear unread during active chat hydration"
```

---

### Task 7: Add render guards for heavy active-chat-only widgets

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider/provider_agent_brain_view.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart`

- [ ] **Step 1: Write failing render guard tests**

Add this test to `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`:

```dart
testWidgets('inactive guarded assistant text renders no heavy text widget',
    (tester) async {
  const largeText = 'Large inactive assistant text ';
  final text = largeText * 2000;

  await tester.pumpWidget(MaterialApp(
    home: Scaffold(
      body: ActiveChatRenderGuardTestHarness(
        active: false,
        text: text,
      ),
    ),
  ));

  expect(find.byKey(const ValueKey('inactive-chat-render-guard')), findsOneWidget);
  expect(find.textContaining('Large inactive assistant text'), findsNothing);
});
```

- [ ] **Step 2: Run test and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart --plain-name 'inactive guarded assistant text renders no heavy text widget'
```

Expected: fails because `ActiveChatRenderGuardTestHarness` does not exist.

- [ ] **Step 3: Add render guard helper and harness**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, add:

```dart
bool shouldRenderRichChatContent({
  required String chatId,
  required String activeChatId,
}) {
  return chatIdsReferToSameActiveConversation(
    chatId: chatId,
    activeChatId: activeChatId,
  );
}

@visibleForTesting
class ActiveChatRenderGuardTestHarness extends StatelessWidget {
  const ActiveChatRenderGuardTestHarness({
    super.key,
    required this.active,
    required this.text,
  });

  final bool active;
  final String text;

  @override
  Widget build(BuildContext context) {
    if (!active) {
      return const SizedBox(
        key: ValueKey('inactive-chat-render-guard'),
      );
    }
    return Text(text);
  }
}
```

- [ ] **Step 4: Apply guard to heavy turn text rendering**

In turn text builders in `taste_code_home_turn_text.dart`, before calling methods that read `message.displayElements`, normalize assistant text, or build Markdown for a chat/turn, add:

```dart
if (!shouldRenderRichChatContent(
  chatId: chat.id,
  activeChatId: _activeChatId,
)) {
  return const SizedBox(key: ValueKey('inactive-chat-render-guard'));
}
```

Use the local variable names present in each builder. If a builder only receives a `ChatMessage` and not a `ChatConversation`, add a `chatId` parameter from the caller rather than reading global state inside the widget.

- [ ] **Step 5: Guard provider brain view**

In `clients/flutter/tastecode_ui/lib/src/components/provider/provider_agent_brain_view.dart`, add a `visible` or `active` boolean parameter with default `true` to the top-level provider brain view widget. At the start of `build`:

```dart
if (!visible) {
  return const SizedBox(key: ValueKey('inactive-provider-brain-guard'));
}
```

Update callers in `taste_code_home_turn_events.dart` or surrounding widgets to pass `visible: _chatIsActive(chat)`.

- [ ] **Step 6: Run render tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/conversation_cheap_streaming_test.dart test/conversation_active_turn_isolation_test.dart test/completed_tool_turn_summary_display_test.dart
```

Expected: all pass.

- [ ] **Step 7: Commit Task 7**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/lib/src/components/provider/provider_agent_brain_view.dart clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart clients/flutter/tastecode_ui/test/conversation_active_turn_isolation_test.dart
git commit -m "feat: guard rich chat rendering by active conversation"
```

---

### Task 8: Add performance diagnostics coverage for inactive large-context streams

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart`

- [ ] **Step 1: Write failing diagnostic test**

Add this test to `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`:

```dart
test('inactive high-frequency stream retains zero text chars in summaries', () {
  final store = ConversationStore();
  store.upsertSummary(ConversationSummary(
    chatId: 'perf-bg',
    title: 'Perf background',
    status: 'ready',
  ));

  for (var i = 0; i < 250; i++) {
    store.reduceInactiveEvent(
      chatId: 'perf-bg',
      event: RuntimeEvent({'type': 'text', 'text': 'chunk-$i-' * 20}),
    );
  }

  final summary = store.summaryFor('perf-bg')!;
  expect(summary.hasUnread, isTrue);
  expect(summary.running, isTrue);
  expect(summary.preview, isEmpty);
  expect(store.inactiveStreamTextCharsReceived, greaterThan(0));
  expect(store.inactiveStreamTextCharsRetained, 0);
});
```

- [ ] **Step 2: Run diagnostic test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart --plain-name 'inactive high-frequency stream retains zero text chars in summaries'
```

Expected after Task 2: passes. If it fails because a default preview is non-empty, change the assertion to the explicit pre-existing preview value and verify the stream text is absent:

```dart
expect(summary.preview.contains('chunk-'), isFalse);
```

- [ ] **Step 3: Add a coalesced update counter if current diagnostics need it**

If `ChatPerformanceProbe` currently records sidebar builds and text retention, wire `ConversationStore.reduceInactiveEvent` to increment an existing inactive event counter. If no compatible counter exists, add this getter to `ConversationStore`:

```dart
int _inactiveEventsReduced = 0;
int get inactiveEventsReduced => _inactiveEventsReduced;
```

Increment inside `reduceInactiveEvent` after the canonical ID check:

```dart
_inactiveEventsReduced += 1;
```

Reset in `clear()`:

```dart
_inactiveEventsReduced = 0;
```

- [ ] **Step 4: Run performance diagnostics tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/chat_performance_diagnostics_test.dart test/workforce_update_throttling_test.dart
```

Expected: all pass.

- [ ] **Step 5: Commit Task 8**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart
git commit -m "test: cover inactive large context stream reduction"
```

---

### Task 9: Final verification and acceptance run

**Files:**
- No source files changed unless verification exposes failures.

- [ ] **Step 1: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/runtime_models_test.dart \
  test/conversation_active_turn_isolation_test.dart \
  test/conversation_cheap_streaming_test.dart \
  test/sidebar_history_compact_badges_test.dart \
  test/chat_performance_diagnostics_test.dart \
  test/chat_stream_ui_batcher_test.dart \
  test/workforce_update_throttling_test.dart \
  test/completed_tool_turn_summary_display_test.dart
```

Expected: all pass.

- [ ] **Step 2: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: exits 0 with no new issues.

- [ ] **Step 3: Manual performance smoke check**

Run the Flutter app in the mode normally used to reproduce the bug. Start several background chats and one active streaming chat. Verify:

```text
- inactive rows show title, status, unread badge, and error badge only
- inactive rows do not show preview text from streamed assistant/tool output
- background streams continue updating status/badges
- opening a background chat hydrates full detail
- opening a chat clears unread
- opening a failed chat preserves error badge until the session recovers or retries successfully
- CPU does not sustain 100%
- CPU target is roughly below 50% during heavy multi-chat streaming
- switching chats completes in under 1 second
```

- [ ] **Step 4: Commit verification notes if source changed**

If Step 1 or Step 2 required fixes, commit those fixes:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui
git commit -m "fix: stabilize compact inactive chat performance"
```

If no source changed, do not create an empty commit.

---

## Self-Review

- Spec coverage: compact summaries, active hydration, inactive coalescing, unread/error behavior, render guards, and performance verification are covered by Tasks 1-9.
- Placeholder scan: the plan contains concrete file paths, commands, and code snippets for every code-changing step.
- Type consistency: `hasUnread`, `hasError`, `reduceInactiveEvent`, `markOpened`, and `conversationSummaryCompactFieldsChanged` are introduced before later tasks depend on them.
- Scope: one implementation plan is sufficient because all tasks target the Flutter chat large-context performance boundary.
