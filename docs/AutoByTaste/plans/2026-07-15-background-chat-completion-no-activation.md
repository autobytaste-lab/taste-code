# Background Chat Completion No Activation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Prevent a background chat from automatically becoming the visible main conversation when it completes.

**Architecture:** Add a small pure activation-policy helper and use it to make passive refresh/cache paths explicit. Keep turn-event data updates separate from main-conversation activation: inactive `done`/`error` events may update summaries and cached detail, but only active-at-apply-time chats may notify active conversation listeners, update active status, or scroll.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui/main.dart` exports.

---

## Scope Check

The approved spec covers one focused UI state bug: background chat completion must not activate the main conversation. It does not require backend changes, visual redesign, new notifications, or broad chat refactoring. Keep all implementation in Flutter chat state/model code plus tests.

## File Structure

- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`
  - Add pure activation-policy helpers for canonical active-chat comparisons and passive refresh decisions.
  - This file already owns chat history ID canonicalization and terminal status helpers, so the helper belongs here rather than inside UI state.

- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Replace direct `_chatIsActive(...)` comparison body with the pure helper.
  - Guard inactive terminal-event side effects so diff refresh and completion-related work only touches active UI when the chat is active at apply time.

- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Make `_refreshChatDisplayState(...)` compute active state after the awaited fetch and use a passive cache/update path for inactive chats.
  - Ensure inactive refreshes never call active-conversation notifications or scrolling.

- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add fast pure tests for the activation helper and passive `ConversationStore.cacheHydratedDetail(...)` behavior.
  - Keep tests close to the existing runtime model/reconciliation groups.

## Task 1: Add Pure Activation Policy Tests

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart`

- [ ] **Step 1: Add failing tests for canonical active-chat and passive-refresh policy**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart` and add `_backgroundChatCompletionActivationTests();` inside `main()` after `_runningChatReselectionReconciliationTests();`:

```dart
void main() {
  _toolParserDisplayAdapterTests();
  _runningChatReselectionReconciliationTests();
  _backgroundChatCompletionActivationTests();
  _attachedContextChipTests();

  group('tool call display formatting', () {
```

Then add this helper function near the other top-level private test helper functions:

```dart
void _backgroundChatCompletionActivationTests() {
  group('background chat completion activation policy', () {
    test('canonical active chat comparison handles history file suffixes', () {
      expect(
        chatIdsReferToSameActiveConversation(
          chatId: 'sess_123.jsonl',
          activeChatId: 'sess_123',
        ),
        isTrue,
      );
      expect(
        chatIdsReferToSameActiveConversation(
          chatId: 'sess_123.rot-1',
          activeChatId: 'sess_123.json',
        ),
        isTrue,
      );
      expect(
        chatIdsReferToSameActiveConversation(
          chatId: 'sess_background',
          activeChatId: 'sess_visible',
        ),
        isFalse,
      );
    });

    test('inactive display refresh should stay passive at apply time', () {
      expect(
        refreshedChatMayUpdateActiveConversation(
          refreshedChatId: 'chat-b.jsonl',
          activeChatIdAtApplyTime: 'chat-a',
        ),
        isFalse,
      );
      expect(
        refreshedChatMayUpdateActiveConversation(
          refreshedChatId: 'chat-b.rot-2',
          activeChatIdAtApplyTime: 'chat-b',
        ),
        isTrue,
      );
    });

    test('cacheHydratedDetail updates inactive summary without changing active chat',
        () {
      final store = ConversationStore(
        cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 2),
      );
      final visible = ChatConversation(
        id: 'chat-a',
        title: 'Visible chat',
        status: 'ready',
      )..messages.add(ChatMessage.user('visible prompt'));
      final background = ChatConversation(
        id: 'chat-b',
        title: 'Background chat',
        status: 'ready',
      )
        ..messages.add(ChatMessage.user('background prompt'))
        ..messages.add(ChatMessage.assistant('background answer'));

      store.activateHydrated(visible);
      store.cacheHydratedDetail(
        ConversationDetail(
          chat: background,
          originalMessageCount: background.messages.length,
        ),
      );

      expect(store.activeChatId, 'chat-a');
      expect(store.summaryFor('chat-a')?.active, isTrue);
      expect(store.summaryFor('chat-b')?.active, isFalse);
      expect(store.summaryFor('chat-b')?.running, isFalse);
      expect(store.summaryFor('chat-b')?.status, 'ready');
      expect(store.detailFor('chat-b')?.chat, same(background));
    });
  });
}
```

- [ ] **Step 2: Run the new tests and verify the helper is missing**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "canonical active chat comparison handles history file suffixes" --plain-name "inactive display refresh should stay passive at apply time" --plain-name "cacheHydratedDetail updates inactive summary without changing active chat"
```

Expected: the test command fails to compile because `chatIdsReferToSameActiveConversation` and `refreshedChatMayUpdateActiveConversation` are not defined. The `cacheHydratedDetail` test should compile once the missing helpers exist and should pass with existing store behavior.

- [ ] **Step 3: Add the pure activation helpers**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart` and add these helpers after `canonicalChatHistoryId(...)`:

```dart
bool chatIdsReferToSameActiveConversation({
  required String chatId,
  required String activeChatId,
}) {
  final chatCanonical = canonicalChatHistoryId(chatId);
  final activeCanonical = canonicalChatHistoryId(activeChatId);
  return chatCanonical.isNotEmpty && chatCanonical == activeCanonical;
}

bool refreshedChatMayUpdateActiveConversation({
  required String refreshedChatId,
  required String activeChatIdAtApplyTime,
}) {
  return chatIdsReferToSameActiveConversation(
    chatId: refreshedChatId,
    activeChatId: activeChatIdAtApplyTime,
  );
}
```

- [ ] **Step 4: Run the targeted tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "canonical active chat comparison handles history file suffixes" --plain-name "inactive display refresh should stay passive at apply time" --plain-name "cacheHydratedDetail updates inactive summary without changing active chat"
```

Expected: all three tests pass.

- [ ] **Step 5: Commit the activation policy helpers and tests**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover background chat activation policy"
```

Expected: commit succeeds with only the helper/test files staged for this task. If unrelated local modifications are already present in `runtime_models_test.dart`, inspect `git diff --cached` before committing and stage only the hunks from this task.

## Task 2: Use the Activation Policy in Turn Event Routing

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- Test: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Update `_chatIsActive` to use the pure helper**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart` and replace the `_chatIsActive` body near the top of the extension:

```dart
  bool _chatIsActive(ChatConversation chat) =>
      canonicalChatHistoryId(chat.id) == canonicalChatHistoryId(_activeChatId);
```

with:

```dart
  bool _chatIsActive(ChatConversation chat) =>
      chatIdsReferToSameActiveConversation(
        chatId: chat.id,
        activeChatId: _activeChatId,
      );
```

This keeps all active/inactive decisions on the same canonical comparison helper used by tests.

- [ ] **Step 2: Make inactive diff refresh active-only at apply time**

In `_applyInactiveEventToSummary(...)`, find this block near the end of the method:

```dart
    if ((event.type == 'done' || event.type == 'error') &&
        _eventShouldRefreshDiff(event)) {
      _scheduleAutoDiffRefresh();
    }
```

Replace it with:

```dart
    if ((event.type == 'done' || event.type == 'error') &&
        _chatIsActive(chat) &&
        _eventShouldRefreshDiff(event)) {
      _scheduleAutoDiffRefresh();
    }
```

This prevents an inactive completion from opening/changing active review UI side effects while preserving active-chat completion behavior.

- [ ] **Step 3: Run targeted model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "background chat completion activation policy"
```

Expected: the activation-policy group passes.

- [ ] **Step 4: Commit the turn event routing guard**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: keep inactive completion side effects passive"
```

Expected: commit succeeds. If this file contains unrelated uncommitted work, use `git add -p /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart` and stage only this task's hunks.

## Task 3: Make Display-State Refresh Passive for Inactive Chats

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Replace direct active checks in `_refreshChatDisplayState` with apply-time policy checks**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart` and edit `_refreshChatDisplayState(String chatId)`.

After the `displayState` fetch and existing mounted/chat-id guard:

```dart
      if (!mounted || canonicalChatHistoryId(displayState.chatId) != id) {
        return;
      }
```

insert:

```dart
      bool mayUpdateActiveConversation() {
        return refreshedChatMayUpdateActiveConversation(
          refreshedChatId: id,
          activeChatIdAtApplyTime: _activeChatId,
        );
      }
```

Then replace every post-fetch active check inside this method:

```dart
final wasActive = canonicalChatHistoryId(_activeChatId) == id;
```

with:

```dart
final wasActive = mayUpdateActiveConversation();
```

Replace this final notification check:

```dart
      if (canonicalChatHistoryId(_activeChatId) == id) {
        _notifyActiveConversationChanged();
        if (resolved.hasLiveWork) {
          _scrollToBottom();
        }
      }
```

with:

```dart
      if (mayUpdateActiveConversation()) {
        _notifyActiveConversationChanged();
        if (resolved.hasLiveWork) {
          _scrollToBottom();
        }
      }
```

The method should still call `_conversationStore.hydrate(detail)` only inside the active branch and `_conversationStore.cacheHydratedDetail(detail)` inside the inactive branch.

- [ ] **Step 2: Re-check the changed method for passive inactive behavior**

Run this search:

```bash
rg -n "canonicalChatHistoryId\(_activeChatId\) == id|_notifyActiveConversationChanged\(\)|_scrollToBottom\(\)|_conversationStore\.hydrate\(" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
```

Expected: inside `_refreshChatDisplayState`, active UI calls are guarded by `mayUpdateActiveConversation()` and inactive detail updates use `cacheHydratedDetail(detail)`. It is okay for user-selection methods such as `_hydrateProjectChat(...)` and `_openProjectHistory(...)` to activate chats.

- [ ] **Step 3: Run targeted activation-policy tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "background chat completion activation policy"
```

Expected: tests pass.

- [ ] **Step 4: Commit the passive display-state refresh change**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: keep inactive display refresh passive"
```

Expected: commit succeeds. If the file has unrelated local edits, use patch staging and commit only the passive-refresh hunks.

## Task 4: Full Regression Verification

**Files:**
- Verify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Verify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
- Verify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart`

- [ ] **Step 1: Run the full runtime model test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: all tests in `runtime_models_test.dart` pass.

- [ ] **Step 2: Run related chat display regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart test/chat_message_ordering_test.dart
```

Expected: both test files pass. If `test/chat_message_ordering_test.dart` does not exist in the checkout, run only the existing file and record the missing file in the final implementation notes.

- [ ] **Step 3: Inspect final diff for scope**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat HEAD~3..HEAD -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: the committed changes are limited to the planned Flutter files. Existing unrelated local modifications may still appear in `status --short`; do not include log files or unrelated work in this feature's final commit.

- [ ] **Step 4: Final implementation note**

Write a short final note for the user with:

```text
Implemented background chat completion activation guard.
Verified:
- flutter test test/runtime_models_test.dart
- flutter test test/completed_tool_turn_summary_display_test.dart test/chat_message_ordering_test.dart

Behavior:
- Inactive completion updates summaries/cache only.
- Active conversation updates only when the refreshed/completing chat is active at apply time.
```

If any verification command could not run or a test file was absent, include the exact command and result in the note.

## Self-Review

Spec coverage:

- Explicit activation boundary: Task 1 adds pure policy helpers; Tasks 2 and 3 apply them.
- Background completion passive behavior: Task 2 guards inactive completion side effects.
- Display-state async apply-time race: Task 3 checks active state after awaited fetch via `mayUpdateActiveConversation()`.
- Sidebar/cache update without active switch: Task 1 covers `ConversationStore.cacheHydratedDetail(...)`; Task 3 preserves inactive `cacheHydratedDetail(detail)` branch.
- No backend/layout/notification changes: all tasks are limited to Flutter model/state/test files.

Placeholder scan:

- No `TBD`, `TODO`, `FIXME`, `implement later`, or unspecified test/code steps are intentionally present.

Type consistency:

- Helper names are consistent across tests and implementation: `chatIdsReferToSameActiveConversation(...)` and `refreshedChatMayUpdateActiveConversation(...)`.
- Existing types referenced by the plan are exported through `package:tastecode_ui/main.dart`: `ChatConversation`, `ChatMessage`, `ConversationStore`, `ConversationDetail`, and `ConversationDetailCachePolicy`.
