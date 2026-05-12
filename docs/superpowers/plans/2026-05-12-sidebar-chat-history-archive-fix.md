# Sidebar Chat History Archive Fix Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix project sidebar chat history archive behavior so archived chats stay hidden, active archived chats switch to a fresh chat, and remaining history order stays deterministic without duplicates.

**Architecture:** Keep list correctness in `runtime_models.dart` pure helpers and keep archive state transitions in `taste_code_home_chat_history.dart`. The sidebar continues to render the clean list it receives from `_projectChatHistoryForWorkspace()`.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode UI state extensions.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Responsibility: canonical project chat history filtering, deduplication, merge, and deterministic sort.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Responsibility: archive completion state transitions for active/non-active chats.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Responsibility: pure regression tests for archived-ID filtering, duplicate removal, live mirror handling, and stable order.
- Use existing Flutter analysis/test tooling from `clients/flutter/tastecode_ui`.

---

### Task 1: Add project history merge regression tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add a local test helper near the top of `main()` before existing groups**

Add this helper inside `void main() {`, before the first `group(...)` call:

```dart
  ProjectChatHistoryItem historyItem(
    String id, {
    String title = 'Chat history',
    String preview = 'preview',
    DateTime? createdAt,
    bool active = false,
    bool running = false,
    int userCount = 1,
    int assistantCount = 1,
  }) {
    return ProjectChatHistoryItem(
      chatId: id,
      title: title,
      preview: preview,
      turnCount: userCount,
      userCount: userCount,
      assistantCount: assistantCount,
      messageCount: userCount + assistantCount,
      active: active,
      running: running,
      status: running ? 'running' : 'ready',
      createdAt: createdAt ?? DateTime.utc(2026, 5, 12),
    );
  }
```

- [ ] **Step 2: Add the failing archived-ID filtering test after the existing `chat history hides saved fork snapshot of running local chat` test**

```dart
  test('project chat history filters archived ids from local and saved lists', () {
    final visibleLocal = historyItem(
      'local-visible',
      title: 'visible local',
      createdAt: DateTime.utc(2026, 5, 12, 12, 3),
    );
    final archivedLocal = historyItem(
      'local-archived',
      title: 'archived local',
      createdAt: DateTime.utc(2026, 5, 12, 12, 2),
    );
    final visibleSaved = historyItem(
      'saved-visible',
      title: 'visible saved',
      createdAt: DateTime.utc(2026, 5, 12, 12, 1),
    );
    final archivedSaved = historyItem(
      'saved-archived',
      title: 'archived saved',
      createdAt: DateTime.utc(2026, 5, 12, 12),
    );

    final merged = mergeProjectChatHistory(
      local: [visibleLocal, archivedLocal],
      saved: [visibleSaved, archivedSaved],
      archivedIds: {'local-archived', 'saved-archived'},
    );

    expect(
      merged.map((item) => item.chatId),
      ['local-visible', 'saved-visible'],
    );
  });
```

- [ ] **Step 3: Add the failing duplicate/stable-order test after the archived-ID test**

```dart
  test('project chat history dedupes duplicate ids before stable newest-first sort', () {
    final olderDuplicate = historyItem(
      'chat-duplicate',
      title: 'older duplicate',
      createdAt: DateTime.utc(2026, 5, 12, 12),
    );
    final newerDuplicate = historyItem(
      'chat-duplicate',
      title: 'newer duplicate',
      createdAt: DateTime.utc(2026, 5, 12, 12, 5),
    );
    final newest = historyItem(
      'chat-newest',
      title: 'newest',
      createdAt: DateTime.utc(2026, 5, 12, 12, 6),
    );
    final oldest = historyItem(
      'chat-oldest',
      title: 'oldest',
      createdAt: DateTime.utc(2026, 5, 12, 11, 59),
    );

    final merged = mergeProjectChatHistory(
      local: const [],
      saved: [olderDuplicate, oldest, newerDuplicate, newest],
    );

    expect(
      merged.map((item) => item.chatId),
      ['chat-newest', 'chat-duplicate', 'chat-oldest'],
    );
    expect(merged[1].title, 'newer duplicate');
  });
```

- [ ] **Step 4: Add the failing archive-removal no-rotation test after the duplicate/stable-order test**

```dart
  test('project chat history archive removal does not rotate remaining items', () {
    final first = historyItem(
      'chat-first',
      createdAt: DateTime.utc(2026, 5, 12, 12, 3),
    );
    final archived = historyItem(
      'chat-archived',
      createdAt: DateTime.utc(2026, 5, 12, 12, 2),
    );
    final second = historyItem(
      'chat-second',
      createdAt: DateTime.utc(2026, 5, 12, 12, 1),
    );
    final third = historyItem(
      'chat-third',
      createdAt: DateTime.utc(2026, 5, 12, 12),
    );

    final beforeArchive = mergeProjectChatHistory(
      local: const [],
      saved: [third, archived, first, second],
    );
    final afterArchive = mergeProjectChatHistory(
      local: const [],
      saved: [third, archived, first, second],
      archivedIds: {'chat-archived'},
    );

    expect(
      beforeArchive.map((item) => item.chatId),
      ['chat-first', 'chat-archived', 'chat-second', 'chat-third'],
    );
    expect(
      afterArchive.map((item) => item.chatId),
      ['chat-first', 'chat-second', 'chat-third'],
    );
  });
```

- [ ] **Step 5: Run the focused tests and verify the duplicate/stable-order test fails before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "project chat history"
```

Expected: at least `project chat history dedupes duplicate ids before stable newest-first sort` fails because the current dedupe keeps the first duplicate instead of the newest duplicate.

- [ ] **Step 6: Commit the failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover sidebar chat history archive merge regressions"
```

---

### Task 2: Make project history dedupe deterministic

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Replace `dedupeProjectChatHistory` with deterministic best-item selection**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, replace the current `dedupeProjectChatHistory` function with:

```dart
List<ProjectChatHistoryItem> dedupeProjectChatHistory(
  Iterable<ProjectChatHistoryItem> history,
) {
  final byId = <String, ProjectChatHistoryItem>{};
  final firstIndexById = <String, int>{};
  var index = 0;
  for (final item in history) {
    final id = item.chatId.trim();
    if (id.isEmpty) {
      index++;
      continue;
    }
    final existing = byId[id];
    firstIndexById.putIfAbsent(id, () => index);
    if (existing == null || _projectHistoryItemIsBetter(item, existing)) {
      byId[id] = item;
    }
    index++;
  }
  final items = byId.entries.toList();
  items.sort((a, b) {
    final byOriginalIndex =
        (firstIndexById[a.key] ?? 0).compareTo(firstIndexById[b.key] ?? 0);
    if (byOriginalIndex != 0) {
      return byOriginalIndex;
    }
    return a.key.compareTo(b.key);
  });
  return [for (final entry in items) entry.value];
}

bool _projectHistoryItemIsBetter(
  ProjectChatHistoryItem candidate,
  ProjectChatHistoryItem existing,
) {
  final byCreated = candidate.createdAt.compareTo(existing.createdAt);
  if (byCreated != 0) {
    return byCreated > 0;
  }
  if (candidate.running != existing.running) {
    return candidate.running;
  }
  if (candidate.active != existing.active) {
    return candidate.active;
  }
  if (candidate.messageCount != existing.messageCount) {
    return candidate.messageCount > existing.messageCount;
  }
  return candidate.preview.length > existing.preview.length;
}
```

- [ ] **Step 2: Run the focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "project chat history"
```

Expected: PASS for all focused project chat history tests.

- [ ] **Step 3: Run all runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 4: Commit deterministic dedupe implementation**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: stabilize project chat history merge"
```

---

### Task 3: Switch active archived chats to a fresh chat

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart` from Task 1 remains the regression safety net for sidebar input lists.

- [ ] **Step 1: Add a focused helper for selecting a fresh chat after archive**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, add this helper near `_ensureActiveChatForWorkspace()`:

```dart
  void _activateFreshChatAfterArchive() {
    final reusable = findReusableEmptyChatForWorkspace(_chats, _workspacePath);
    if (reusable != null) {
      _removeDuplicateEmptyChats(reusable);
      reusable.context = freshChatRuntimeContext(_session);
      _activeChatId = reusable.id;
      _conversationStore.activateHydrated(reusable);
      return;
    }
    _createFreshLocalChat(activate: true);
  }
```

- [ ] **Step 2: Update single-chat archive completion to use a fresh chat when the archived chat was active**

In `_finishProjectChatHistoryArchive`, replace this block:

```dart
      if (!archivedActiveChat && _chatById(activeChatBeforeArchive) != null) {
        _activeChatId = activeChatBeforeArchive;
        _conversationStore.activeChatId = activeChatBeforeArchive;
      }
```

with:

```dart
      if (archivedActiveChat) {
        _activateFreshChatAfterArchive();
      } else if (_chatById(activeChatBeforeArchive) != null) {
        _activeChatId = activeChatBeforeArchive;
        _conversationStore.activeChatId = activeChatBeforeArchive;
      }
```

Keep the later `_ensureActiveChatForWorkspace()` fallback in place for safety.

- [ ] **Step 3: Update archive-all completion to prefer a fresh chat when the previous active chat was removed**

In `_finishProjectChatHistoryArchiveAll`, replace this block:

```dart
      if (_chatById(activeChatBeforeArchive) == null) {
        _ensureActiveChatForWorkspace();
      }
```

with:

```dart
      if (_chatById(activeChatBeforeArchive) == null) {
        _activateFreshChatAfterArchive();
      }
```

- [ ] **Step 4: Run Dart analysis for changed app/model/test files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze lib/src/app/taste_code_home_chat_history.dart lib/src/data/runtime_models.dart test/runtime_models_test.dart
```

Expected: No issues found for the analyzed files.

- [ ] **Step 5: Run focused regression tests again**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "project chat history"
```

Expected: PASS.

- [ ] **Step 6: Commit active archive state fix**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: open fresh chat after archiving active history"
```

---

### Task 4: Final verification

**Files:**
- Verify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Verify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Run focused tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "project chat history"
```

Expected: PASS.

- [ ] **Step 2: Run full runtime model tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run targeted analysis**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze lib/src/app/taste_code_home_chat_history.dart lib/src/data/runtime_models.dart test/runtime_models_test.dart
```

Expected: No issues found for the analyzed files.

- [ ] **Step 4: Inspect final diff**

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected: Only the planned helper/test/archive-state changes appear for this feature.

- [ ] **Step 5: Commit any final verification-only fixes if needed**

If Step 3 or Step 4 required small cleanup changes, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "chore: verify sidebar chat history archive fix"
```

If there are no cleanup changes, do not create an empty commit.
