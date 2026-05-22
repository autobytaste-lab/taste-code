# Project Chat History Archive Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make single project chat history archive remove the archived row without rotating to another chat, and switch to a blank project chat only when the archived chat was active.

**Architecture:** Keep the policy in client chat-history state layers. Desktop already has archive completion hooks; tighten its post-archive guard and add focused tests. Mobile needs a parallel archive completion flow plus per-workspace archived-ID filtering so refreshes cannot reinsert archived rows during the session.

**Tech Stack:** Flutter/Dart widget tests, `flutter_test`, `http.BaseClient` fakes, existing TasteCode Flutter app APIs.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Keep `_finishProjectChatHistoryArchive` as the single desktop post-archive decision point.
  - Guard any fallback active-chat selection so explicit archive completion does not auto-open another saved history item.

- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add pure model/helper regression tests for `filterArchivedChatHistory` and `mergeProjectChatHistory` to prove archived IDs stay hidden from saved and local summaries.

- Modify: `clients/flutter/tastecode_ios/lib/src/app/tastecode_ios_home.dart`
  - Add mobile archived-ID state.
  - Filter fetched project history against archived IDs.
  - Add `_archiveMobileProjectHistory` and `_finishMobileProjectHistoryArchive`.
  - Ensure active archived chat becomes a blank project chat and inactive archived chat preserves messages.

- Modify: `clients/flutter/tastecode_ios/lib/src/features/left_sidebar/mobile_left_sidebar.dart`
  - Thread `onArchiveHistory` from `_TasteCodeIosHomeState` into `_IosProjectHistorySection`.

- Modify: `clients/flutter/tastecode_ios/test/widget_test.dart`
  - Extend `_IosRuntimeClient` fake to support `POST /api/chat-history/<id>`.
  - Add widget tests for inactive archive, active archive, and running-item guard.

No backend files should change.

---

### Task 1: Desktop helper regression coverage

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing tests for archived history filtering**

Append these tests inside `main()` in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, near the existing chat-history merge/filter tests:

```dart
  test('filterArchivedChatHistory hides archived saved history ids', () {
    final visible = filterArchivedChatHistory(
      [
        historyItem('chat-a', title: 'Keep me'),
        historyItem('chat-b', title: 'Archive me'),
      ],
      {'chat-b'},
    );

    expect(visible.map((item) => item.chatId), ['chat-a']);
    expect(visible.map((item) => item.title), ['Keep me']);
  });

  test('mergeProjectChatHistory keeps archived ids hidden from local summaries', () {
    final merged = mergeProjectChatHistory(
      local: [
        historyItem('chat-a', title: 'Active local'),
        historyItem('chat-b', title: 'Archived local'),
      ],
      saved: [
        historyItem('chat-b', title: 'Archived saved'),
        historyItem('chat-c', title: 'Saved visible'),
      ],
      archivedIds: {'chat-b'},
    );

    expect(merged.map((item) => item.chatId), ['chat-a', 'chat-c']);
    expect(merged.map((item) => item.title), ['Active local', 'Saved visible']);
  });
```

- [ ] **Step 2: Run the focused desktop model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected before implementation if helpers already work: PASS. If either test fails, expected failure will show an archived `chat-b` item still present.

- [ ] **Step 3: Fix helper filtering only if the tests fail**

If Step 2 fails, update the helper definitions in `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart` so both saved and local histories check trimmed IDs against `archivedIds`. The relevant logic should be equivalent to:

```dart
final archived = archivedIds
    .map((id) => id.trim())
    .where((id) => id.isNotEmpty)
    .toSet();

bool visible(ProjectChatHistoryItem item) =>
    !archived.contains(item.chatId.trim());
```

Use that predicate in both `filterArchivedChatHistory` and `mergeProjectChatHistory`.

- [ ] **Step 4: Run the focused desktop model tests again**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit Task 1**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart
git commit -m "test(ui): cover archived project history filtering"
```

If `runtime_models_chat.dart` was not changed, omit it from `git add`.

---

### Task 2: Desktop archive completion guard

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add a pure regression test for the active-chat rule helper**

If there is no extractable helper yet, create one in Step 3. First add this test in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
  test('projectArchiveNextActiveChatId preserves inactive archive selection', () {
    expect(
      projectArchiveNextActiveChatId(
        archivedChatId: 'chat-b',
        activeChatBeforeArchive: 'chat-a',
        activeChatStillExists: true,
      ),
      'chat-a',
    );
  });

  test('projectArchiveNextActiveChatId requests fresh chat for active archive', () {
    expect(
      projectArchiveNextActiveChatId(
        archivedChatId: 'chat-b',
        activeChatBeforeArchive: 'chat-b',
        activeChatStillExists: false,
      ),
      isNull,
    );
  });
```

- [ ] **Step 2: Run the focused test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name projectArchiveNextActiveChatId
```

Expected: FAIL with `Method not found: 'projectArchiveNextActiveChatId'`.

- [ ] **Step 3: Add the helper and use it in desktop archive completion**

Add this top-level helper to `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart` or, if public exports require it for tests, to `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart`:

```dart
String? projectArchiveNextActiveChatId({
  required String archivedChatId,
  required String activeChatBeforeArchive,
  required bool activeChatStillExists,
}) {
  final archived = archivedChatId.trim();
  final previous = activeChatBeforeArchive.trim();
  if (archived.isEmpty || previous.isEmpty || archived == previous) {
    return null;
  }
  return activeChatStillExists ? previous : null;
}
```

Then update `_finishProjectChatHistoryArchive` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart` to use the helper and avoid fallback rotation:

```dart
      final nextActiveChatId = projectArchiveNextActiveChatId(
        archivedChatId: chatId,
        activeChatBeforeArchive: activeChatBeforeArchive,
        activeChatStillExists: _chatById(activeChatBeforeArchive) != null,
      );
      if (nextActiveChatId == null) {
        _activateFreshChatAfterArchive();
      } else {
        _activeChatId = nextActiveChatId;
        _conversationStore.activeChatId = nextActiveChatId;
      }
```

Remove or guard any immediately following `_ensureActiveChatForWorkspace()` call in this single-item archive path. The single-item path must not select another saved chat after the branch above.

- [ ] **Step 4: Run the focused desktop tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name projectArchiveNextActiveChatId
```

Expected: PASS.

- [ ] **Step 5: Run the broader desktop chat model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit Task 2**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "fix(ui): preserve active chat after project history archive"
```

If the helper was added to only one source file, omit the unchanged source file from `git add`.

---

### Task 3: Mobile archived-ID state and archive flow

**Files:**
- Modify: `clients/flutter/tastecode_ios/lib/src/app/tastecode_ios_home.dart`
- Modify: `clients/flutter/tastecode_ios/lib/src/features/left_sidebar/mobile_left_sidebar.dart`

- [ ] **Step 1: Add mobile archived-ID state**

In `_TasteCodeIosHomeState` in `clients/flutter/tastecode_ios/lib/src/app/tastecode_ios_home.dart`, add this field near `_chatHistoryByWorkspace`:

```dart
  final _archivedChatHistoryIds = <String, Set<String>>{};
```

Clear it anywhere chat history is reset, including unpair/disconnect and successful pair reset:

```dart
      _archivedChatHistoryIds.clear();
```

- [ ] **Step 2: Add mobile filtering helpers**

Add these methods near `_loadMobileProjectHistory`:

```dart
  Set<String> _archivedMobileChatHistoryIdsForWorkspace(String workspacePath) {
    return _archivedChatHistoryIds[normalizeWorkspacePath(workspacePath)] ??
        const <String>{};
  }

  void _markMobileChatHistoryArchived(
    String workspacePath,
    Iterable<String> ids,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty) {
      return;
    }
    final archived = _archivedChatHistoryIds.putIfAbsent(
      workspace,
      () => <String>{},
    );
    for (final id in ids) {
      final trimmed = id.trim();
      if (trimmed.isNotEmpty) {
        archived.add(trimmed);
      }
    }
  }

  List<ProjectChatHistoryItem> _visibleMobileProjectHistory(
    String workspacePath,
    Iterable<ProjectChatHistoryItem> history,
  ) {
    return filterArchivedChatHistory(
      history,
      _archivedMobileChatHistoryIdsForWorkspace(workspacePath),
    );
  }
```

- [ ] **Step 3: Apply filtering after mobile history fetch**

In `_loadMobileProjectHistory`, replace:

```dart
        _chatHistoryByWorkspace[path] = history;
```

with:

```dart
        _chatHistoryByWorkspace[path] =
            _visibleMobileProjectHistory(path, history);
```

- [ ] **Step 4: Add mobile archive methods**

Add these methods near `_openMobileProjectHistory`:

```dart
  Future<void> _archiveMobileProjectHistory(
    RuntimeWorkspaceEntry workspace,
    ProjectChatHistoryItem item,
  ) async {
    final path = normalizeWorkspacePath(workspace.path);
    final chatId = item.chatId.trim();
    if (path.isEmpty || chatId.isEmpty) {
      return;
    }
    if (item.running) {
      setState(() {
        _status = 'Chat is running';
      });
      return;
    }
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: _panel,
        title: const Text('Archive chat?', style: TextStyle(color: _text)),
        content: Text(
          'Hide "${item.title}" from this project chat history and keep it in archive storage.',
          style: const TextStyle(color: _muted),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: const Text('Archive'),
          ),
        ],
      ),
    );
    if (confirmed != true) {
      return;
    }
    final archivedActiveChat = !_standaloneChatActive &&
        sameWorkspacePath(_activeMobileChatWorkspacePath, path) &&
        _projectMessagesByWorkspace[path] == null &&
        _messages.isNotEmpty;
    setState(() {
      _status = 'Archiving chat';
      _errorText = '';
    });
    try {
      await _api.archiveProjectChatHistory(chatId, cwd: path);
      if (!mounted) {
        return;
      }
      _finishMobileProjectHistoryArchive(
        workspacePath: path,
        chatId: chatId,
        archivedActiveChat: archivedActiveChat,
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'Archive chat failed';
        _errorText = _friendlyError(error);
      });
    }
  }

  void _finishMobileProjectHistoryArchive({
    required String workspacePath,
    required String chatId,
    required bool archivedActiveChat,
  }) {
    final path = normalizeWorkspacePath(workspacePath);
    if (path.isEmpty || chatId.trim().isEmpty) {
      return;
    }
    setState(() {
      _markMobileChatHistoryArchived(path, [chatId]);
      final current = _chatHistoryByWorkspace[path] ?? const [];
      _chatHistoryByWorkspace[path] = current
          .where((item) => item.chatId.trim() != chatId.trim())
          .toList();
      if (archivedActiveChat) {
        _standaloneChatActive = false;
        _activeWorkspacePathOverride = path;
        _projectMessagesByWorkspace.remove(path);
        _messages.clear();
        _composerController.clear();
      }
      _status = 'Chat archived';
      _errorText = '';
    });
    _scheduleChatScrollToBottom();
  }
```

During implementation, refine the `archivedActiveChat` calculation if a more precise active history `chatId` field exists. If it does not exist, add a private `_activeProjectHistoryChatIdByWorkspace` map and set it in `_openMobileProjectHistory`; then compare that map to `chatId` here.

- [ ] **Step 5: Wire archive callback into the mobile sidebar**

In `_openMobileLeftSidebar`, pass the new handler to `_IosLeftSidebarSheet`:

```dart
              onArchiveHistory: (workspace, item) {
                _archiveMobileProjectHistory(workspace, item);
              },
```

Add the field to `_IosLeftSidebarSheet`:

```dart
  final void Function(
    RuntimeWorkspaceEntry workspace,
    ProjectChatHistoryItem item,
  ) onArchiveHistory;
```

Pass it into `_IosProjectHistorySection`:

```dart
                              onArchiveHistory: (item) =>
                                  onArchiveHistory(workspace, item),
```

- [ ] **Step 6: Run analyzer for mobile app**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter analyze
```

Expected: no new analyzer errors from the changed files.

- [ ] **Step 7: Commit Task 3**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ios/lib/src/app/tastecode_ios_home.dart clients/flutter/tastecode_ios/lib/src/features/left_sidebar/mobile_left_sidebar.dart
git commit -m "feat(ios): archive project chat history items"
```

---

### Task 4: Mobile archive widget tests

**Files:**
- Modify: `clients/flutter/tastecode_ios/test/widget_test.dart`

- [ ] **Step 1: Extend the fake iOS runtime client**

Modify `_IosRuntimeClient` to keep archived IDs and expose a second history item. Replace the class header and chat-history handling with this shape:

```dart
class _IosRuntimeClient extends http.BaseClient {
  final archivedIds = <String>{};
  final archiveRequests = <String>[];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final path = request.url.path;
    if (request.method == 'POST' && path.startsWith('/api/chat-history/')) {
      final chatId = Uri.decodeComponent(path.split('/').last);
      archiveRequests.add(chatId);
      archivedIds.add(chatId);
      return _jsonResponse({'archived': 1, 'removed': 1});
    }
```

Then change the existing `if (path == '/api/chat-history')` response so it filters archived IDs and returns two items:

```dart
    if (path == '/api/chat-history') {
      final history = [
        {
          'chatId': 'chat-1',
          'title': 'Build iOS shell',
          'preview': 'Use simple Apple-style lists.',
          'turnCount': 1,
          'userCount': 1,
          'assistantCount': 1,
          'messageCount': 2,
          'active': false,
          'running': false,
          'status': 'ready',
        },
        {
          'chatId': 'chat-2',
          'title': 'Inactive research chat',
          'preview': 'Keep current chat visible.',
          'turnCount': 1,
          'userCount': 1,
          'assistantCount': 1,
          'messageCount': 2,
          'active': false,
          'running': false,
          'status': 'ready',
        },
      ].where((item) => !archivedIds.contains(item['chatId'])).toList();
      return _jsonResponse({'history': history});
    }
```

Add a conversation response for `/api/chat-history/chat-2`:

```dart
    if (path == '/api/chat-history/chat-2') {
      return _jsonResponse({
        'chatId': 'chat-2',
        'title': 'Inactive research chat',
        'messages': [
          {'role': 'user', 'text': 'Current visible prompt'},
          {'role': 'assistant', 'text': 'Current visible answer'},
        ],
      });
    }
```

- [ ] **Step 2: Add a helper to pump with an inspectable client**

Add this helper near `_pairedApi()`:

```dart
TasteCodeApi _pairedApiWithClient(_IosRuntimeClient client) {
  return TasteCodeApi(
    baseUrl: 'http://runtime.test',
    pairingToken: 'paired-token',
    client: client,
    streamClientFactory: () => client,
  );
}
```

- [ ] **Step 3: Add inactive archive widget test**

Add this test inside `main()`:

```dart
  testWidgets('mobile archive removes inactive project history without changing conversation',
      (tester) async {
    final client = _IosRuntimeClient();
    await pumpIosApp(
      tester,
      api: _pairedApiWithClient(client),
      initiallyPaired: true,
    );

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Build iOS shell'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(find.text('Restore the iOS sidebar'), findsOneWidget);

    await tester.tap(find.byTooltip('Archive chat').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Archive').last);
    await tester.pumpAndSettle();

    expect(client.archiveRequests, contains('chat-2'));
    expect(find.text('Inactive research chat'), findsNothing);
    expect(find.text('Restore the iOS sidebar'), findsOneWidget);
    expect(find.text('Use simple Apple-style lists.'), findsOneWidget);
  });
```

If `.last` targets the wrong row because of ordering, use `find.ancestor` around the `Inactive research chat` text to locate that row's archive button.

- [ ] **Step 4: Add active archive widget test**

Add this test inside `main()`:

```dart
  testWidgets('mobile archive active project history switches to blank project chat',
      (tester) async {
    final client = _IosRuntimeClient();
    await pumpIosApp(
      tester,
      api: _pairedApiWithClient(client),
      initiallyPaired: true,
    );

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Build iOS shell'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(find.text('Restore the iOS sidebar'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Archive chat').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Archive').last);
    await tester.pumpAndSettle();

    expect(client.archiveRequests, contains('chat-1'));
    expect(find.text('Build iOS shell'), findsNothing);
    expect(find.text('Restore the iOS sidebar'), findsNothing);
    expect(find.text('Where should we start?'), findsOneWidget);
  });
```

- [ ] **Step 5: Add running item guard test**

Make `_IosRuntimeClient` optionally mark `chat-2` running:

```dart
  _IosRuntimeClient({this.chat2Running = false});
  final bool chat2Running;
```

Use `chat2Running` in the `chat-2` map:

```dart
          'running': chat2Running,
          'status': chat2Running ? 'running' : 'ready',
```

Add the test:

```dart
  testWidgets('mobile archive running project history item is guarded',
      (tester) async {
    final client = _IosRuntimeClient(chat2Running: true);
    await pumpIosApp(
      tester,
      api: _pairedApiWithClient(client),
      initiallyPaired: true,
    );

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();

    final archiveButtons = find.byTooltip('Chat is running');
    expect(archiveButtons, findsWidgets);
    await tester.tap(archiveButtons.last);
    await tester.pumpAndSettle();

    expect(client.archiveRequests, isEmpty);
    expect(find.text('Inactive research chat'), findsOneWidget);
  });
```

- [ ] **Step 6: Run mobile widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit Task 4**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ios/test/widget_test.dart
git commit -m "test(ios): cover project history archive behavior"
```

---

### Task 5: Final verification

**Files:**
- No source changes expected.

- [ ] **Step 1: Run desktop focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run mobile focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run analyzer on changed Flutter clients**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter analyze
```

Expected: no new analyzer errors from changed files.

- [ ] **Step 4: Check git status**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
```

Expected: only pre-existing unrelated working tree changes remain, or a clean tree if those were handled elsewhere. No uncommitted changes from this plan.

---

## Self-Review

- Spec coverage: The plan covers single project history archive, desktop and mobile clients, active vs inactive archive behavior, history row removal, refresh-race filtering, running guard, failure preservation, and no backend changes.
- Placeholder scan: No TBD/TODO placeholders remain. Each task includes exact files, code snippets, commands, and expected outcomes.
- Type consistency: The plan uses existing types `ProjectChatHistoryItem`, `RuntimeWorkspaceEntry`, `ChatHistoryMutationResult`, `TasteCodeApi`, and existing methods `archiveProjectChatHistory`, `filterArchivedChatHistory`, and `sameWorkspacePath`. The only new helper named in tests is defined before use.
