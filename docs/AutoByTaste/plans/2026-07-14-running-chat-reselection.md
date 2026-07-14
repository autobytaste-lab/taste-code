# Running Chat Reselection Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix sidebar reselection of a running background chat so the conversation always shows the correct, complete local transcript while safely merging backend refreshes.

**Architecture:** Keep one canonical `ChatConversation` object per canonical chat ID and mutate it in place across sidebar selection, hydration, display-state refresh, and stream events. Strengthen pure reconciliation helpers first, then update selection/hydration code only where it currently rejects or replaces the live canonical object. Regression coverage stays mostly in fast Flutter/Dart model tests, with a focused widget/state test only if pure helpers cannot cover the behavior.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui/main.dart` public exports, Go webui only if backend metadata proves necessary.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Adds pure regression tests for fuller transcript preservation, sequence-ordered merge, duplicate prompt cleanup, and non-destructive failed/partial refresh behavior.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
  - Owns merge/dedupe helpers for `ChatConversation` and is the right place to enforce transcript invariants independent of UI state.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Owns sidebar selection, cached chat lookup, hydration, display-state refresh, and active chat/store replacement decisions.
- Optional modify only if tests show it is required: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Owns hydration event buffering/replay and canonical active-chat checks.
- Do not modify UI layout files for this fix.
- Do not modify Go backend files unless a Flutter test proves the client cannot distinguish a partial backend response from a full one with existing fields (`hasMoreBefore`, `loadedThroughSeq`, `totalBackendMessages`, `running`).

### Task 1: Add Pure Reconciliation Regression Tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`

- [ ] **Step 1: Add failing tests for the running-chat reselection merge invariants**

Append these tests inside the existing `group('chat conversation restore ordering', () { ... })` in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, near the other `reconcileRefreshedChatInPlace` tests:

```dart
    test(
        'reconcile keeps fuller running transcript when display state is truncated',
        () {
      final existing = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
        totalBackendMessages: 4,
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'original prompt',
          id: 'msg-1',
          seq: 1,
          startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          'original answer',
          id: 'msg-2',
          seq: 2,
          startedAt: DateTime.parse('2026-01-01T00:00:02Z'),
        ))
        ..messages.add(ChatMessage.user(
          'follow up',
          id: 'msg-3',
          seq: 3,
          startedAt: DateTime.parse('2026-01-01T00:00:03Z'),
        ));
      final activeAssistant = ChatMessage.assistant(
        'streaming tail',
        id: 'msg-4',
        seq: 4,
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
      );
      existing
        ..messages.add(activeAssistant)
        ..activeAssistant = activeAssistant;

      final refreshedAssistant = ChatMessage.assistant(
        'streaming tail plus backend update',
        id: 'msg-4',
        seq: 4,
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
      );
      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
        hasMoreBefore: true,
        totalBackendMessages: 4,
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'follow up',
          id: 'msg-3',
          seq: 3,
          startedAt: DateTime.parse('2026-01-01T00:00:03Z'),
        ))
        ..messages.add(refreshedAssistant)
        ..activeAssistant = refreshedAssistant;

      final reconciled = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(reconciled, same(existing));
      expect(
        reconciled.messages.map((message) => message.text).toList(),
        [
          'original prompt',
          'original answer',
          'follow up',
          'streaming tail plus backend update',
        ],
      );
      expect(reconciled.activeAssistant, same(reconciled.messages.last));
      expect(reconciled.hasMoreBefore, isTrue);
      expect(reconciled.totalBackendMessages, 4);
    });

    test('reconcile inserts newer display-state messages by backend sequence', () {
      final existing = ChatConversation(id: 'chat-running', title: 'Running')
        ..messages.add(ChatMessage.user(
          'first prompt',
          id: 'msg-1',
          seq: 1,
          startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          'first answer',
          id: 'msg-2',
          seq: 2,
          startedAt: DateTime.parse('2026-01-01T00:00:02Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          'fourth message already present',
          id: 'msg-4',
          seq: 4,
          startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
        ));

      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running',
        hasMoreBefore: true,
      )
        ..messages.add(ChatMessage.user(
          'third message arrives late',
          id: 'msg-3',
          seq: 3,
          startedAt: DateTime.parse('2026-01-01T00:00:03Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          'fourth message updated',
          id: 'msg-4',
          seq: 4,
          startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
        ));

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      expect(
        existing.messages.map((message) => message.text).toList(),
        [
          'first prompt',
          'first answer',
          'third message arrives late',
          'fourth message updated',
        ],
      );
      expect(existing.messages.map((message) => message.seq).toList(), [1, 2, 3, 4]);
    });
```

- [ ] **Step 2: Run the new tests and verify at least one fails before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "reconcile keeps fuller running transcript when display state is truncated" --plain-name "reconcile inserts newer display-state messages by backend sequence"
```

Expected before implementation: at least one test fails, most likely because the active assistant pointer is not rebound to the replaced message or because the fuller-window merge condition does not cover equal/shorter edge cases correctly.

- [ ] **Step 3: Strengthen the merge helper in `runtime_chat_conversation.dart`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`, replace the current `preserveFullerExistingWindow` block in `reconcileRefreshedChatInPlace` with this stricter condition and active-assistant rebinding:

```dart
  final refreshedIsPartialWindow = refreshed.hasMoreBefore ||
      (refreshed.totalBackendMessages > 0 &&
          refreshed.messages.length < refreshed.totalBackendMessages);
  final preserveFullerExistingWindow = refreshedIsPartialWindow &&
      existing.messages.isNotEmpty &&
      existing.messages.length >= refreshed.messages.length;
  if (preserveFullerExistingWindow) {
    _mergeRefreshedMessagesIntoExistingWindow(existing, refreshed.messages);
    existing.toolFeed
      ..clear()
      ..addAll(refreshed.toolFeed);
    final preservedModelRoute = existing.modelRoute.isNotEmpty
        ? existing.modelRoute
        : refreshed.modelRoute;
    existing
      ..activeSkills = List<ActiveSkillRef>.from(refreshed.activeSkills)
      ..queuedInputs = List<QueuedChatInput>.from(refreshed.queuedInputs)
      ..activeTurnSubscription = refreshed.activeTurnSubscription
      ..activeTurnDone = refreshed.activeTurnDone
      ..context = refreshed.context
      ..modelRoute = preservedModelRoute
      ..busy = refreshed.busy
      ..stopRequested = refreshed.stopRequested
      ..inactiveStreamTextCompacted = refreshed.inactiveStreamTextCompacted
      ..AutoByTasteBootstrapped = refreshed.AutoByTasteBootstrapped
      ..contextOverLimitNoticeShown = refreshed.contextOverLimitNoticeShown
      ..activeInput = refreshed.activeInput
      ..status = refreshed.status
      ..hasMoreBefore = existing.hasMoreBefore || refreshed.hasMoreBefore
      ..totalBackendMessages = math.max(
        existing.totalBackendMessages,
        refreshed.totalBackendMessages,
      );
    existing.compactionNoticeKeys
      ..clear()
      ..addAll(refreshed.compactionNoticeKeys);
    final activeAssistant = refreshed.activeAssistant;
    if (activeAssistant != null) {
      replaceRefreshedActiveAssistantMessage(existing, activeAssistant);
      existing.activeAssistant = existing.messages.cast<ChatMessage?>().firstWhere(
            (message) => message != null &&
                _chatMessagesRepresentSameBackendMessage(message, activeAssistant),
            orElse: () => activeAssistant,
          );
    }
    if (!backendRunning) {
      markConversationRuntimeIdle(existing);
    }
    return existing;
  }
```

If Dart complains about the `cast<ChatMessage?>().firstWhere` expression, use this explicit loop instead:

```dart
      ChatMessage? reboundAssistant;
      for (final message in existing.messages) {
        if (_chatMessagesRepresentSameBackendMessage(message, activeAssistant)) {
          reboundAssistant = message;
          break;
        }
      }
      existing.activeAssistant = reboundAssistant ?? activeAssistant;
```

- [ ] **Step 4: Run the focused tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "reconcile keeps fuller running transcript when display state is truncated" --plain-name "reconcile inserts newer display-state messages by backend sequence"
```

Expected after implementation: both tests pass.

- [ ] **Step 5: Run all runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: all tests in `runtime_models_test.dart` pass.

- [ ] **Step 6: Commit Task 1**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: preserve running chat transcript on refresh"
```

Expected: a commit is created containing only the Task 1 test and helper changes, unless the branch already has unrelated modifications; if unrelated modifications exist, use `git diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart` to verify the staged hunk content before committing.

### Task 2: Prefer Live Canonical Chats When Reselecting Running History Rows

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`

- [ ] **Step 1: Add a pure test for allowing live cached chats even when sidebar counts are ahead**

Add this test next to the existing `cached history conversation must satisfy saved message count` tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
    test('running cached chat can be selected even when summary count is ahead', () {
      final running = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..messages.add(ChatMessage.user('hello'))
        ..messages.add(ChatMessage.assistant(
          'streaming partial answer',
          turnDone: false,
        ));
      running.activeAssistant = running.messages.last;

      final historyRow = ProjectChatHistoryItem(
        chatId: 'chat-1',
        title: 'Chat',
        preview: 'backend has one more event projected',
        turnCount: 2,
        userCount: 1,
        assistantCount: 2,
        messageCount: 3,
        active: false,
        running: true,
        status: 'running',
      );

      expect(
        chatConversationCanOpenFromHistorySummary(running, historyRow),
        isTrue,
      );
      expect(
        chatConversationSatisfiesHistorySummary(running, historyRow),
        isFalse,
      );
    });
```

- [ ] **Step 2: Run the test and verify it fails because the helper does not exist**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "running cached chat can be selected even when summary count is ahead"
```

Expected: FAIL with an undefined function error for `chatConversationCanOpenFromHistorySummary`.

- [ ] **Step 3: Add `chatConversationCanOpenFromHistorySummary` to `runtime_chat_conversation.dart`**

Add this function immediately after `chatConversationSatisfiesHistorySummary` in `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`:

```dart
bool chatConversationCanOpenFromHistorySummary(
  ChatConversation chat,
  ProjectChatHistoryItem summary,
) {
  if (chatConversationSatisfiesHistorySummary(chat, summary)) {
    return true;
  }
  // A running/live chat is the authoritative local object for stream callbacks.
  // It may temporarily lag the sidebar summary because the backend has counted
  // a message or tool projection before the local display-state refresh catches
  // up. Reopening must still select this object immediately and then merge the
  // backend projection in place.
  if ((summary.running || chat.hasLiveWork) && chat.messages.isNotEmpty) {
    return true;
  }
  return false;
}
```

- [ ] **Step 4: Update `_cachedHistoryChat` to use the new helper**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, replace both calls to `chatConversationSatisfiesHistorySummary(..., item)` inside `_cachedHistoryChat` with `chatConversationCanOpenFromHistorySummary(..., item)`.

The two checks should become:

```dart
      if (chatConversationCanOpenFromHistorySummary(existing, item)) {
```

and:

```dart
    if (!chatConversationCanOpenFromHistorySummary(chat, item)) {
```

Do not change the existing debug messages except if a message explicitly says “incomplete”; that wording can remain because it is still useful for non-running rows.

- [ ] **Step 5: Run the focused test and a lightweight analyzer pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "running cached chat can be selected even when summary count is ahead"
flutter analyze lib/src/data/runtime_chat_conversation.dart lib/src/app/taste_code_home_chat_history.dart
```

Expected: the focused test passes and analyzer reports no new errors for these files.

- [ ] **Step 6: Run all runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: all tests pass.

- [ ] **Step 7: Commit Task 2**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: reopen live cached chat from sidebar"
```

Expected: a commit is created for live cached chat reselection behavior.

### Task 3: Make Hydration Failures Non-Destructive for Existing Running Chats

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`

- [ ] **Step 1: Add a pure test for hydration failure mutation policy**

Add this test inside `group('chat conversation restore ordering', () { ... })` in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
    test('hydrate failure keeps existing running transcript intact', () {
      final running = ChatConversation(
        id: 'chat-fail',
        title: 'Chat',
        status: 'running',
      )
        ..busy = true
        ..messages.add(ChatMessage.user('keep this prompt'));
      final assistant = ChatMessage.assistant(
        'keep this partial answer',
        turnDone: false,
      );
      running
        ..messages.add(assistant)
        ..activeAssistant = assistant;

      applyChatHydrationFailureState(running, 'network failed');

      expect(running.busy, isTrue);
      expect(running.status, 'running');
      expect(running.activeAssistant, same(assistant));
      expect(
        running.messages.map((message) => message.text).toList(),
        ['keep this prompt', 'keep this partial answer'],
      );
    });

    test('hydrate failure shows failure notice when no transcript exists', () {
      final empty = ChatConversation(id: 'chat-fail', title: 'Chat');

      applyChatHydrationFailureState(empty, 'network failed');

      expect(empty.busy, isFalse);
      expect(empty.status, 'chat load failed');
      expect(empty.messages.single.role, MessageRole.assistant);
      expect(empty.messages.single.text, contains('chat load failed: network failed'));
    });
```

- [ ] **Step 2: Run the tests and verify they fail because the helper does not exist**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "hydrate failure keeps existing running transcript intact" --plain-name "hydrate failure shows failure notice when no transcript exists"
```

Expected: FAIL with an undefined function error for `applyChatHydrationFailureState`.

- [ ] **Step 3: Add the helper to `runtime_chat_conversation.dart`**

Add this function near `markConversationRuntimeIdle` in `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`:

```dart
void applyChatHydrationFailureState(ChatConversation chat, String error) {
  if (chat.hasLiveWork && chat.messages.isNotEmpty) {
    if (chat.status.trim().isEmpty || chat.status == 'loading chat') {
      chat.status = 'running';
    }
    return;
  }
  chat.status = 'chat load failed';
  chat.busy = false;
  chat.activeAssistant = null;
  if (chat.messages.isEmpty) {
    chat.messages.add(ChatMessage.assistant('chat load failed: $error'));
  }
}
```

- [ ] **Step 4: Use the helper in `_hydrateProjectChat` catch block**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, find the catch block in `_hydrateProjectChat` that currently does:

```dart
        if (failed != null) {
          failed.status = 'chat load failed';
          failed.busy = false;
          failed.activeAssistant = null;
          if (failed.messages.isEmpty) {
            failed.messages.add(
              ChatMessage.assistant('chat load failed: $error'),
            );
          }
          _conversationStore.upsertSummary(
```

Replace only the mutation block with:

```dart
        if (failed != null) {
          applyChatHydrationFailureState(failed, error.toString());
          _conversationStore.upsertSummary(
```

Keep the existing `_conversationStore.upsertSummary(...)` call and status handling after it.

- [ ] **Step 5: Run focused tests and analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "hydrate failure keeps existing running transcript intact" --plain-name "hydrate failure shows failure notice when no transcript exists"
flutter analyze lib/src/data/runtime_chat_conversation.dart lib/src/app/taste_code_home_chat_history.dart
```

Expected: focused tests pass and analyzer reports no new errors.

- [ ] **Step 6: Run all runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: all tests pass.

- [ ] **Step 7: Commit Task 3**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: keep running transcript on hydration failure"
```

Expected: a commit is created for non-destructive hydration failure handling.

### Task 4: Add Selection/Hydration State Regression Coverage If Needed

**Files:**
- Prefer modifying: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- If helper extraction is required, modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Avoid direct `_TasteCodeHomeState` widget tests unless existing public test harnesses already expose the needed state.

- [ ] **Step 1: Decide whether pure coverage fully protects active-chat async completion**

Inspect `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart` around `_refreshChatDisplayState` and `_hydrateProjectChat`. Verify these existing guards remain present:

```dart
final wasActive = canonicalChatHistoryId(_activeChatId) == id;
```

and:

```dart
if (wasActive) {
  _conversationStore.hydrate(detail);
  _activeChatId = chatId;
  _workspaceTodos = const [];
  _status = detail.chat.busy ? detail.chat.status : 'ready';
} else {
  _conversationStore.cacheHydratedDetail(detail);
}
```

If these guards are present and unchanged, no code change is needed in this task.

- [ ] **Step 2: Add a pure helper only if the active/async guard logic becomes duplicated or unclear**

If implementation in previous tasks duplicates active-ID checks in multiple places, add this helper to `runtime_chat_conversation.dart`:

```dart
bool chatIdsMatchCanonically(String left, String right) {
  return canonicalChatHistoryId(left) == canonicalChatHistoryId(right);
}
```

Then replace duplicate comparisons in `taste_code_home_turn_events.dart` and `taste_code_home_chat_history.dart` only where it improves readability without changing behavior.

- [ ] **Step 3: Run targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: all runtime model tests pass.

- [ ] **Step 4: Commit Task 4 only if files changed**

If no files changed, record “Task 4 no-op; existing active-ID guards are sufficient” in the implementation notes and do not commit.

If files changed, run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor: centralize canonical chat id checks"
```

Expected: either no commit because this task was a no-op, or one small refactor commit with no behavior change.

### Task 5: Run Final Verification and Capture Results

**Files:**
- No source files should be modified in this task unless verification exposes a bug.

- [ ] **Step 1: Run Flutter model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run focused conversation/widget tests already touched by this branch**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run analyzer for modified Flutter files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze lib/src/data/runtime_chat_conversation.dart lib/src/app/taste_code_home_chat_history.dart lib/src/app/taste_code_home_turn_events.dart test/runtime_models_test.dart
```

Expected: no new errors. Existing project-wide warnings outside these files are not part of this task.

- [ ] **Step 4: Review final diff**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart
```

Expected: diff shows only targeted tests and logic for running chat reselection, refresh merge, and non-destructive hydration failure.

- [ ] **Step 5: Commit final verification notes only if a file changed during verification**

If verification required a fix, commit it with:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: verify running chat reselection regressions"
```

Expected: commit only if verification produced source/test changes.

## Self-Review

- Spec coverage:
  - Correct chat immediately on sidebar reselection: Task 2 keeps live cached chats selectable even if summary counts are ahead.
  - Older messages do not disappear: Task 1 protects fuller transcripts from truncated display-state replacement.
  - Background streamed content appears once and in order: Task 1 sequence-ordered merge and active-assistant rebinding cover this.
  - Background finish remains correct: Task 1 keeps backend-running/idle distinction; existing `markConversationRuntimeIdle` remains authoritative when backend reports idle.
  - Hydration failure non-destructive: Task 3 adds explicit failure-state helper and uses it in `_hydrateProjectChat`.
  - Wrong conversation/async completion: Task 4 verifies existing active-ID guards and centralizes only if needed.
- Placeholder scan: no unfinished markers, deferred-work language, or unspecified test steps remain.
- Type consistency: all functions referenced in plan are either existing (`reconcileRefreshedChatInPlace`, `chatConversationSatisfiesHistorySummary`, `markConversationRuntimeIdle`) or introduced before first use (`chatConversationCanOpenFromHistorySummary`, `applyChatHydrationFailureState`).
