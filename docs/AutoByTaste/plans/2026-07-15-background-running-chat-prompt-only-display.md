# Background Running Chat Prompt-Only Display Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix background-running chat selection so the conversation pane does not stay prompt-only when display-state refresh contains assistant or active-turn content.

**Architecture:** Keep `ChatConversation` object identity stable and fix the central merge path in `reconcileRefreshedChatInPlace`. Add focused Dart model tests first, then make the partial-window merge path dedupe local prompts, insert refreshed assistant/turn messages, and rebind `activeAssistant` to the displayed message object. Verify `_refreshChatDisplayState` continues to store and notify with the reconciled object.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui/main.dart` exports.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add regression tests in the existing `group('chat conversation restore ordering', () { ... })` near the other `reconcileRefreshedChatInPlace` tests.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
  - Strengthen in-place reconciliation helpers for partial display-state windows, prompt-only existing conversations, local prompt dedupe, and active assistant rebinding.
- Optional modify only if pure tests pass but manual/UI reproduction remains: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Ensure the display-state refresh path stores the reconciled object in `ConversationStore` and notifies the active conversation surface.
- Do not modify layout/widget styling files.
- Do not modify backend files for this fix.

## Task 1: Add Prompt-Only Reconciliation Regression Tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add the prompt-only running-chat test**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, inside `group('chat conversation restore ordering', () { ... })`, insert this test after the existing test named `reconcileRefreshedChatInPlace prefers persisted prompt over local duplicate`:

```dart
    test(
        'reconcile merges display-state assistant into prompt-only running chat',
        () {
      final existing = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'why does the conversation only show my prompt?',
          startedAt: DateTime.parse('2026-01-01T00:00:10Z'),
        ));

      final refreshedAssistant = ChatMessage.assistant(
        'I am checking the background run and found the latest turn state.',
        id: 'msg-assistant-2',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:12Z'),
      );
      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
        hasMoreBefore: true,
        totalBackendMessages: 2,
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'why does the conversation only show my prompt?',
          id: 'msg-user-1',
          seq: 1,
          startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
        ))
        ..messages.add(refreshedAssistant)
        ..activeAssistant = refreshedAssistant;

      final reconciled = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(reconciled, same(existing));
      expect(existing.busy, isTrue);
      expect(existing.status, 'running');
      expect(existing.userCount, 1);
      expect(existing.assistantCount, 1);
      expect(
        existing.messages.map((message) => message.text).toList(),
        [
          'why does the conversation only show my prompt?',
          'I am checking the background run and found the latest turn state.',
        ],
      );
      expect(existing.messages.first.id, 'msg-user-1');
      expect(existing.messages.first.seq, 1);
      expect(existing.activeAssistant, same(existing.messages.last));
    });
```

- [ ] **Step 2: Add the active-turn-only display-state test**

Still inside the same group, insert this test immediately after the test from Step 1:

```dart
    test(
        'reconcile inserts refreshed active assistant when prompt-only chat has no assistant',
        () {
      final existing = ChatConversation(
        id: 'chat-active-turn',
        title: 'Running chat',
        status: 'running',
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'continue running in the background',
          startedAt: DateTime.parse('2026-01-01T00:00:10Z'),
        ));

      final refreshedAssistant = ChatMessage.assistant(
        'Still working from the background turn.',
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:11Z'),
      );
      final refreshed = ChatConversation(
        id: 'chat-active-turn',
        title: 'Running chat',
        status: 'running',
        hasMoreBefore: true,
        totalBackendMessages: 2,
      )
        ..busy = true
        ..messages.add(refreshedAssistant)
        ..activeAssistant = refreshedAssistant;

      reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(existing.userCount, 1);
      expect(existing.assistantCount, 1);
      expect(
        existing.messages.map((message) => message.text).toList(),
        ['continue running in the background', 'Still working from the background turn.'],
      );
      expect(existing.activeAssistant, same(existing.messages.last));
      expect(existing.hasMoreBefore, isTrue);
      expect(existing.totalBackendMessages, 2);
    });
```

- [ ] **Step 3: Run the new tests and verify the current failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart \
  --plain-name "reconcile merges display-state assistant into prompt-only running chat" \
  --plain-name "reconcile inserts refreshed active assistant when prompt-only chat has no assistant"
```

Expected before implementation: at least one test fails if the partial-window branch preserves prompt-only state without merging/rebinding correctly. If both tests already pass because earlier local changes fixed this behavior, continue to Task 2 and keep the tests as regression coverage.

- [ ] **Step 4: Commit the failing tests**

Only commit the test file if the new tests were added and no implementation code changed in this task:

```bash
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "test: cover prompt-only running chat display refresh"
```

## Task 2: Strengthen Partial-Window Reconciliation

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`

- [ ] **Step 1: Add helper functions below `_mergeRefreshedMessagesIntoExistingWindow`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`, immediately after `_mergeRefreshedMessagesIntoExistingWindow`, add these private helpers:

```dart
ChatMessage? _findMatchingChatMessageInList(
  List<ChatMessage> messages,
  ChatMessage target,
) {
  for (final message in messages) {
    if (_chatMessagesRepresentSameBackendMessage(message, target)) {
      return message;
    }
  }
  return null;
}

void _rebindRefreshedActiveAssistant(
  ChatConversation existing,
  ChatMessage? refreshedActiveAssistant,
) {
  if (refreshedActiveAssistant == null) {
    return;
  }
  replaceRefreshedActiveAssistantMessage(existing, refreshedActiveAssistant);
  var reboundAssistant = _findMatchingChatMessageInList(
    existing.messages,
    refreshedActiveAssistant,
  );
  if (reboundAssistant == null) {
    insertChatMessageInDisplayOrder(
      existing.messages,
      refreshedActiveAssistant,
    );
    reboundAssistant = _findMatchingChatMessageInList(
      existing.messages,
      refreshedActiveAssistant,
    );
  }
  existing.activeAssistant = reboundAssistant ?? refreshedActiveAssistant;
}
```

- [ ] **Step 2: Run Dart format to catch syntax errors**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/data/runtime_chat_conversation.dart
```

Expected: formatter completes and reports the file as changed or unchanged.

- [ ] **Step 3: Replace the inline active-assistant rebinding in the partial-window branch**

In `reconcileRefreshedChatInPlace`, inside the `if (preserveFullerExistingWindow) { ... }` branch, replace this block:

```dart
    final activeAssistant = refreshed.activeAssistant;
    if (activeAssistant != null) {
      replaceRefreshedActiveAssistantMessage(existing, activeAssistant);
      ChatMessage? reboundAssistant;
      for (final message in existing.messages) {
        if (_chatMessagesRepresentSameBackendMessage(
            message, activeAssistant)) {
          reboundAssistant = message;
          break;
        }
      }
      existing.activeAssistant = reboundAssistant ?? activeAssistant;
    }
```

with:

```dart
    _dedupeLocalOnlyUserPromptMessages(existing.messages);
    _rebindRefreshedActiveAssistant(existing, refreshed.activeAssistant);
```

This keeps local-only prompt cleanup consistent with the non-partial branch and ensures `activeAssistant` points to a displayed message.

- [ ] **Step 4: Run the targeted reconciliation tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart \
  --plain-name "reconcile merges display-state assistant into prompt-only running chat" \
  --plain-name "reconcile inserts refreshed active assistant when prompt-only chat has no assistant" \
  --plain-name "reconcile keeps fuller running transcript when display state is truncated" \
  --plain-name "reconcile inserts newer display-state messages by backend sequence"
```

Expected: all selected tests pass.

- [ ] **Step 5: Commit the reconciliation fix**

```bash
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart
git commit -m "fix: merge prompt-only running chat display refresh"
```

## Task 3: Verify Display Refresh Stores the Reconciled Object

**Files:**
- Inspect: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Modify only if required: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`

- [ ] **Step 1: Inspect `_refreshChatDisplayState` after the reconciliation fix**

Confirm this path remains true in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`:

```dart
      final resolved = existing == null
          ? refreshed
          : reconcileRefreshedChatInPlace(
              existing,
              refreshed,
              backendRunning: displayState.running,
            );
```

Confirm the active-chat branch stores `resolved`:

```dart
        if (wasActive) {
          _conversationStore.hydrate(detail);
          _activeChatId = id;
          _status = resolved.busy ? resolved.status : 'ready';
        } else {
          _conversationStore.cacheHydratedDetail(detail);
        }
```

If both snippets are present, do not edit this file.

- [ ] **Step 2: If UI reproduction still fails, remove the pre-merge `preserveLiveRuntimeStateForRefreshedChat` call**

Only perform this step if the pure tests pass but manual reproduction still shows prompt-only content. In `_refreshChatDisplayState`, remove this pre-merge block because `reconcileRefreshedChatInPlace` already preserves live runtime state and then merges messages:

```dart
      if (existing != null) {
        preserveLiveRuntimeStateForRefreshedChat(
          existing,
          refreshed,
          backendRunning: displayState.running,
        );
      }
```

After removal, `_refreshChatDisplayState` should construct `refreshed`, log `refreshedOrder`, then call `reconcileRefreshedChatInPlace` once when `existing != null`.

- [ ] **Step 3: If Step 2 edited the file, run the targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "reconcile merges display-state assistant into prompt-only running chat"
```

Expected: PASS.

- [ ] **Step 4: If Step 2 edited the file, commit it**

```bash
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
git commit -m "fix: store reconciled running chat display state"
```

If Step 2 was not needed, skip this commit.

## Task 4: Full Regression Run and Manual Check

**Files:**
- No planned source edits.

- [ ] **Step 1: Run the runtime model test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: all tests pass.

- [ ] **Step 2: Run Dart analyzer for the Flutter app**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new analyzer errors from the changed files.

- [ ] **Step 3: Manually verify the original behavior**

Use the running app and reproduce the original scenario:

1. Start a chat turn that takes long enough to continue in the background.
2. Click another chat in the sidebar.
3. Wait until the original chat sidebar row shows running/updated state.
4. Click the original running chat.
5. Confirm the conversation pane shows the user prompt plus assistant/turn content, not only the user prompt.
6. Confirm the prompt appears once.
7. Confirm the assistant content continues updating or finalizes normally.

- [ ] **Step 4: Commit final verification notes if a tracked doc was updated**

No commit is needed if this task only ran tests and manual checks. If you intentionally update the implementation plan checklist, commit only the plan file:

```bash
git add /Users/dev/autobytaste/taste-code/docs/AutoByTaste/plans/2026-07-15-background-running-chat-prompt-only-display.md
git commit -m "docs: update prompt-only running chat verification"
```

## Self-Review Notes

- Spec coverage: Task 1 covers prompt-only regression behavior, duplicate prompt cleanup, active assistant binding, and running metadata. Task 2 implements the central reconciliation fix. Task 3 covers the display-state storage/notification path. Task 4 covers regression and manual verification.
- Red-flag scan: no unfinished markers or unspecified implementation steps are intentionally left in this plan.
- Type consistency: all code examples use existing exported types and functions from `tastecode_ui/main.dart`: `ChatConversation`, `ChatMessage`, `MessageRole`, `reconcileRefreshedChatInPlace`, `insertChatMessageInDisplayOrder`, and `replaceRefreshedActiveAssistantMessage`.
