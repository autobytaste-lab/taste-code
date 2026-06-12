# tastecode_ui Chat History Switching Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix `tastecode_ui` so saved chat history messages render when selected, cached messages survive history switching, stale async loads cannot replace the active conversation, failures stay isolated, and New Chat still clears the active view.

**Architecture:** Keep the existing `ChatConversation` + `ConversationStore` model, but make history hydration explicitly per-chat and race-safe. Selecting a history item creates or activates a lightweight placeholder conversation keyed by that `chatId`; hydration results update only that chat’s cached detail, and only the still-active chat updates visible active state/status.

**Tech Stack:** Flutter/Dart, `flutter_test`, `http.BaseClient` fake runtime clients, existing `TasteCodeApi`, `ChatConversation`, `ConversationDetail`, and `ConversationStore` types.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add a `ConversationStore.cacheHydratedDetail` method that can cache hydrated detail without making it active.
  - Add or use focused `ChatConversation` helpers only if needed by `main.dart`.
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Make `_openProjectHistory` reuse cached/non-live conversations predictably.
  - Make `_hydrateProjectChat` create an empty placeholder for first-open history chats.
  - Make `_hydrateProjectChat` write fetch results to that chat id only and preserve the current active chat if the user switched meanwhile.
  - Make hydration failure attach only to the requested chat and avoid clearing other chat messages.
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add a focused fake chat-history runtime client.
  - Add widget tests for first open, switching cache, race safety, New Chat clearing, and isolated failure.
- Reference: `docs/AutoByTaste/specs/2026-05-11-tastecode-ui-chat-history-switching-design.md`
  - Source design and acceptance criteria.

---

### Task 1: Add widget test harness for chat history selection

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add shared test helpers before `main()`**

Insert these helpers after `switchToAutoByTasteMode` and before `openFreshNewChat`:

```dart
Future<void> pumpDesktopTasteCodeApp(
  WidgetTester tester, {
  required TasteCodeApi api,
}) async {
  tester.view.physicalSize = const Size(1600, 1000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(TasteCodeApp(api: api));
  await pumpUiTick(tester);
  await pumpUiTick(tester);
}

Future<void> openProjectHistoryTree(WidgetTester tester) async {
  final projectRow = find.text('taste-code').first;
  await tester.tap(projectRow);
  await pumpUiTick(tester);
}

Future<void> tapHistoryTitle(WidgetTester tester, String title) async {
  await tester.ensureVisible(find.text(title).first);
  await tester.tap(find.text(title).first);
  await pumpUiTick(tester);
}
```

- [ ] **Step 2: Add a fake runtime client after the existing tests and before `_TailnetSettingsClient`**

Insert this class after the closing `}` of `main()` and before `class _TailnetSettingsClient extends http.BaseClient`:

```dart
class _ChatHistoryClient extends http.BaseClient {
  _ChatHistoryClient({
    this.failChatIds = const <String>{},
    Map<String, Completer<http.StreamedResponse>>? pendingDetails,
  }) : pendingDetails = pendingDetails ?? <String, Completer<http.StreamedResponse>>{};

  final Set<String> failChatIds;
  final Map<String, Completer<http.StreamedResponse>> pendingDetails;
  final detailRequests = <String>[];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    switch (request.url.path) {
      case '/api/session':
        return _jsonResponse({
          'model': 'claude-sonnet',
          'provider': 'anthropic',
          'sessionId': 'session-1',
          'autosavePath': '',
          'permissionMode': 'workspace-write',
          'cwd': '/repo',
          'providerHealth': 'ok',
          'providerError': '',
          'contextUsed': 1200,
          'contextMax': 200000,
        });
      case '/api/workspaces':
        return _jsonResponse({
          'workspace': {'name': 'taste-code', 'path': '/repo'},
          'workspaces': [
            {'name': 'taste-code', 'path': '/repo'}
          ],
        });
      case '/api/files':
        return _jsonResponse({
          'name': 'taste-code',
          'path': '/repo',
          'isDir': true,
          'children': <Object>[],
        });
      case '/api/todos':
        return _jsonResponse({'todos': <Object>[]});
      case '/api/diff':
        return _jsonResponse({
          'summary': '',
          'files': <Object>[],
          'stats': {'added': 0, 'deleted': 0, 'changed': 0},
        });
      case '/api/git/status':
        return _jsonResponse({
          'currentBranch': 'main',
          'head': 'abc1234',
          'dirty': false,
          'branches': <Object>[],
          'error': '',
        });
      case '/api/plugins':
        return _jsonResponse({'plugins': <Object>[]});
      case '/api/chat-history':
        return _jsonResponse({
          'history': [
            {
              'chatId': 'chat-1',
              'title': 'Build dashboard',
              'preview': 'Add charts and metrics.',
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
              'title': 'Fix auth flow',
              'preview': 'Repair login redirect.',
              'turnCount': 1,
              'userCount': 1,
              'assistantCount': 1,
              'messageCount': 2,
              'active': false,
              'running': false,
              'status': 'ready',
            },
            {
              'chatId': 'chat-fail',
              'title': 'Broken history',
              'preview': 'This detail request fails.',
              'turnCount': 1,
              'userCount': 1,
              'assistantCount': 0,
              'messageCount': 1,
              'active': false,
              'running': false,
              'status': 'ready',
            },
          ],
        });
      case '/api/chat-history/chat-1':
        detailRequests.add('chat-1');
        return _detailResponse(
          'chat-1',
          title: 'Build dashboard',
          userText: 'Please build the dashboard',
          assistantText: 'Dashboard plan is ready.',
        );
      case '/api/chat-history/chat-2':
        detailRequests.add('chat-2');
        return _detailResponse(
          'chat-2',
          title: 'Fix auth flow',
          userText: 'Fix the auth redirect',
          assistantText: 'Auth redirect patch is ready.',
        );
      case '/api/chat-history/chat-fail':
        detailRequests.add('chat-fail');
        return _jsonResponse({'error': 'detail failed'}, statusCode: 500);
      default:
        return _jsonResponse({'error': 'offline'}, statusCode: 503);
    }
  }

  Future<http.StreamedResponse> _detailResponse(
    String chatId, {
    required String title,
    required String userText,
    required String assistantText,
  }) {
    final pending = pendingDetails[chatId];
    if (pending != null) {
      return pending.future;
    }
    return Future.value(_jsonResponse(_detailBody(
      chatId,
      title: title,
      userText: userText,
      assistantText: assistantText,
    )));
  }

  Map<String, Object> _detailBody(
    String chatId, {
    required String title,
    required String userText,
    required String assistantText,
  }) {
    return {
      'chatId': chatId,
      'title': title,
      'messages': [
        {'role': 'user', 'text': userText},
        {'role': 'assistant', 'text': assistantText},
      ],
    };
  }

  http.StreamedResponse completeDetail(
    String chatId, {
    required String title,
    required String userText,
    required String assistantText,
  }) {
    return _jsonResponse(_detailBody(
      chatId,
      title: title,
      userText: userText,
      assistantText: assistantText,
    ));
  }

  http.StreamedResponse _jsonResponse(
    Object body, {
    int statusCode = 200,
  }) {
    final bytes = utf8.encode(jsonEncode(body));
    return http.StreamedResponse(
      Stream<List<int>>.value(bytes),
      statusCode,
      headers: const {'content-type': 'application/json'},
    );
  }
}
```

- [ ] **Step 3: Run analyzer to verify helper code compiles**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/widget_test.dart --plain-name 'renders TasteCode shell'
```

Expected: PASS for `renders TasteCode shell`. If the command fails because packages are missing, run `flutter pub get` in `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui`, then rerun the same test command.

- [ ] **Step 4: Commit the test harness**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/test/widget_test.dart && git commit -m "test: add tastecode ui chat history harness"
```

Expected: commit succeeds.

---

### Task 2: Write failing widget tests for chat history behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add the first-open test inside `main()`**

Insert after the existing `testWidgets('plugins opens in the main conversation surface', ...)` block:

```dart
testWidgets('opening saved chat history renders saved messages', (tester) async {
  final client = _ChatHistoryClient();
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await openProjectHistoryTree(tester);
  await tapHistoryTitle(tester, 'Build dashboard');
  await pumpUiTick(tester);

  expect(find.text('Please build the dashboard'), findsOneWidget);
  expect(find.text('Dashboard plan is ready.'), findsOneWidget);
  expect(client.detailRequests.where((id) => id == 'chat-1').length, 1);
});
```

- [ ] **Step 2: Add the switching cache test inside `main()`**

Insert after the first-open test:

```dart
testWidgets('switching saved chats preserves cached message display',
    (tester) async {
  final client = _ChatHistoryClient();
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await openProjectHistoryTree(tester);
  await tapHistoryTitle(tester, 'Build dashboard');
  await pumpUiTick(tester);
  expect(find.text('Dashboard plan is ready.'), findsOneWidget);

  await tapHistoryTitle(tester, 'Fix auth flow');
  await pumpUiTick(tester);
  expect(find.text('Auth redirect patch is ready.'), findsOneWidget);
  expect(find.text('Dashboard plan is ready.'), findsNothing);

  await tapHistoryTitle(tester, 'Build dashboard');
  await pumpUiTick(tester);
  expect(find.text('Dashboard plan is ready.'), findsOneWidget);
  expect(find.text('Auth redirect patch is ready.'), findsNothing);
  expect(client.detailRequests.where((id) => id == 'chat-1').length, 1);
});
```

- [ ] **Step 3: Add the race-safety test inside `main()`**

Insert after the switching cache test:

```dart
testWidgets('slower history hydration cannot replace newer active chat',
    (tester) async {
  final chat1 = Completer<http.StreamedResponse>();
  final chat2 = Completer<http.StreamedResponse>();
  final client = _ChatHistoryClient(
    pendingDetails: {'chat-1': chat1, 'chat-2': chat2},
  );
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await openProjectHistoryTree(tester);
  await tapHistoryTitle(tester, 'Build dashboard');
  await tapHistoryTitle(tester, 'Fix auth flow');

  chat2.complete(client.completeDetail(
    'chat-2',
    title: 'Fix auth flow',
    userText: 'Fix the auth redirect',
    assistantText: 'Auth redirect patch is ready.',
  ));
  await pumpUiTick(tester);
  expect(find.text('Auth redirect patch is ready.'), findsOneWidget);

  chat1.complete(client.completeDetail(
    'chat-1',
    title: 'Build dashboard',
    userText: 'Please build the dashboard',
    assistantText: 'Dashboard plan is ready.',
  ));
  await pumpUiTick(tester);

  expect(find.text('Auth redirect patch is ready.'), findsOneWidget);
  expect(find.text('Dashboard plan is ready.'), findsNothing);

  await tapHistoryTitle(tester, 'Build dashboard');
  await pumpUiTick(tester);
  expect(find.text('Dashboard plan is ready.'), findsOneWidget);
});
```

- [ ] **Step 4: Add the New Chat clearing test inside `main()`**

Insert after the race-safety test:

```dart
testWidgets('new chat clears visible saved history conversation',
    (tester) async {
  final client = _ChatHistoryClient();
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await openProjectHistoryTree(tester);
  await tapHistoryTitle(tester, 'Build dashboard');
  await pumpUiTick(tester);
  expect(find.text('Dashboard plan is ready.'), findsOneWidget);

  await tester.tap(find.text('New chat').first);
  await pumpUiTick(tester);

  expect(find.text('Dashboard plan is ready.'), findsNothing);
  expect(find.text('Where should we start?'), findsOneWidget);
});
```

- [ ] **Step 5: Add the hydration failure isolation test inside `main()`**

Insert after the New Chat test:

```dart
testWidgets('history hydration failure does not wipe cached chat messages',
    (tester) async {
  final client = _ChatHistoryClient();
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await openProjectHistoryTree(tester);
  await tapHistoryTitle(tester, 'Build dashboard');
  await pumpUiTick(tester);
  expect(find.text('Dashboard plan is ready.'), findsOneWidget);

  await tapHistoryTitle(tester, 'Broken history');
  await pumpUiTick(tester);
  expect(find.text('Dashboard plan is ready.'), findsNothing);
  expect(find.textContaining('chat load failed'), findsWidgets);

  await tapHistoryTitle(tester, 'Build dashboard');
  await pumpUiTick(tester);
  expect(find.text('Dashboard plan is ready.'), findsOneWidget);
  expect(client.detailRequests.where((id) => id == 'chat-1').length, 1);
});
```

- [ ] **Step 6: Run the new tests and confirm at least one fails before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/widget_test.dart --plain-name 'opening saved chat history renders saved messages'
```

Expected before implementation: FAIL if saved history does not render reliably, or PASS if the existing first-open path already works. Continue to the race test either way.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/widget_test.dart --plain-name 'slower history hydration cannot replace newer active chat'
```

Expected before implementation: FAIL because the slower `chat-1` hydration currently sets `_activeChatId = chatId` when it completes.

- [ ] **Step 7: Commit the failing tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/test/widget_test.dart && git commit -m "test: cover tastecode ui chat history switching"
```

Expected: commit succeeds even though the new race-safety test fails when run.

---

### Task 3: Add non-activating detail caching to `ConversationStore`

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add a model test for inactive cached detail**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, add this test near the existing `ConversationStore` / `ConversationDetail` tests:

```dart
test('ConversationStore caches hydrated detail without changing active chat', () {
  final store = ConversationStore(
    cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 3),
  );
  final active = ChatConversation(
    id: 'chat-active',
    title: 'Active chat',
    workspacePath: '/repo',
  );
  final inactive = ChatConversation(
    id: 'chat-inactive',
    title: 'Inactive chat',
    workspacePath: '/repo',
  );
  inactive.messages.add(ChatMessage.user('Saved question'));
  inactive.messages.add(ChatMessage.assistant('Saved answer'));

  store.activateHydrated(active);
  store.cacheHydratedDetail(ConversationDetail(chat: inactive));

  expect(store.activeChatId, 'chat-active');
  expect(store.detailFor('chat-inactive')?.chat.messages.length, 2);
  expect(store.summaryFor('chat-inactive')?.hydrated, isTrue);
  expect(store.summaryFor('chat-inactive')?.active, isFalse);
  expect(store.summaryFor('chat-active')?.active, isTrue);
});
```

- [ ] **Step 2: Run the model test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/runtime_models_test.dart --plain-name 'ConversationStore caches hydrated detail without changing active chat'
```

Expected: FAIL with an error that `cacheHydratedDetail` is not defined.

- [ ] **Step 3: Implement `cacheHydratedDetail` in `ConversationStore`**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, inside `class ConversationStore`, insert this method after `hydrate(ConversationDetail detail)`:

```dart
  void cacheHydratedDetail(ConversationDetail detail) {
    final chatId = detail.chat.id;
    _details[chatId] = detail.markAccessed();
    summaries[chatId] = ConversationSummary.fromChat(
      detail.chat,
      active: chatId == activeChatId,
    ).copyWith(hydrated: true);
    _markInactiveSummaries();
    _compactInactiveDetailsIfNeeded();
  }
```

- [ ] **Step 4: Run the model test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/runtime_models_test.dart --plain-name 'ConversationStore caches hydrated detail without changing active chat'
```

Expected: PASS.

- [ ] **Step 5: Commit the store change**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart && git commit -m "feat: cache inactive hydrated conversations"
```

Expected: commit succeeds.

---

### Task 4: Make history hydration create placeholders and guard async races

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`

- [ ] **Step 1: Add a helper to create or activate a history placeholder**

In `clients/flutter/tastecode_ui/lib/main.dart`, inside `_TasteCodeHomeState`, insert this method before `_hydrateProjectChat`:

```dart
  ChatConversation _ensureHistoryPlaceholder(ProjectChatHistoryItem item) {
    final chatId = item.chatId.trim();
    final existing = _chatById(chatId);
    if (existing != null) {
      return existing;
    }
    final title = item.title.trim().isEmpty ? 'Chat history' : item.title.trim();
    final chat = ChatConversation(
      id: chatId,
      title: title,
      workspacePath: _workspacePath,
      status: 'loading chat',
      context: freshChatRuntimeContext(_session),
    );
    _chats.insert(0, chat);
    _conversationStore.upsertSummary(
      ConversationSummary.fromChat(chat, active: chatId == _activeChatId)
          .copyWith(
        preview: item.preview,
        messageCount: item.messageCount,
        userCount: item.userCount,
        assistantCount: item.assistantCount,
        running: item.running,
        status: item.status,
        hydrated: false,
      ),
    );
    return chat;
  }
```

- [ ] **Step 2: Update `_hydrateProjectChat` selection state**

Replace the initial `setState` body in `_hydrateProjectChat` with this code:

```dart
    setState(() {
      _pluginsPageVisible = false;
      _ensureHistoryPlaceholder(item);
      _hydratingChatIds.add(chatId);
      _chatHydrationErrors.remove(chatId);
      _activeChatId = chatId;
      _conversationStore.activeChatId = chatId;
      if (showLoading) {
        _status = 'loading chat';
      }
      _workspaceTodos = const [];
    });
```

The top of `_hydrateProjectChat` should still keep this guard:

```dart
    final chatId = item.chatId.trim();
    if (chatId.isEmpty || _hydratingChatIds.contains(chatId)) {
      return;
    }
```

- [ ] **Step 3: Update `_hydrateProjectChat` success handling**

Replace the success `setState` body after `final detail = ConversationDetail.fromProjectConversation(...)` with this code:

```dart
      setState(() {
        final wasActive = _activeChatId == chatId;
        _chats.removeWhere((chat) => chat.id == chatId);
        _chats.insert(0, detail.chat);
        if (wasActive) {
          _conversationStore.hydrate(detail);
          _activeChatId = chatId;
          _workspaceTodos = const [];
          _status = 'ready';
        } else {
          _conversationStore.cacheHydratedDetail(detail);
        }
        _hydratingChatIds.remove(chatId);
      });
      if (_activeChatId == chatId) {
        unawaited(_refreshTodos());
        _scrollToBottom();
        _focusNode.requestFocus();
      }
```

Delete the old unconditional lines:

```dart
        _conversationStore.hydrate(detail);
        _activeChatId = chatId;
        _workspaceTodos = const [];
        _status = 'ready';
      });
      unawaited(_refreshTodos());
      _scrollToBottom();
      _focusNode.requestFocus();
```

- [ ] **Step 4: Update `_hydrateProjectChat` error handling**

Replace the `catch` `setState` body with this code:

```dart
      setState(() {
        final wasActive = _activeChatId == chatId;
        _hydratingChatIds.remove(chatId);
        _chatHydrationErrors[chatId] = error.toString();
        final failed = _chatById(chatId);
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
            ConversationSummary.fromChat(failed, active: wasActive)
                .copyWith(hydrated: false, status: 'chat load failed'),
          );
        }
        if (wasActive && showLoading) {
          _status = 'chat load failed';
        }
      });
```

- [ ] **Step 5: Run the race-safety widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/widget_test.dart --plain-name 'slower history hydration cannot replace newer active chat'
```

Expected: PASS.

- [ ] **Step 6: Run the first-open and failure-isolation widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/widget_test.dart --plain-name 'opening saved chat history renders saved messages'
```

Expected: PASS.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/widget_test.dart --plain-name 'history hydration failure does not wipe cached chat messages'
```

Expected: PASS.

- [ ] **Step 7: Commit the hydration race fix**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/main.dart && git commit -m "fix: isolate tastecode ui chat history hydration"
```

Expected: commit succeeds.

---

### Task 5: Make history re-open prefer cached hydrated conversations

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`

- [ ] **Step 1: Add a helper for cached history detail lookup**

In `clients/flutter/tastecode_ui/lib/main.dart`, inside `_TasteCodeHomeState`, insert this method before `_openProjectHistory`:

```dart
  ChatConversation? _cachedHistoryChat(String chatId) {
    final id = chatId.trim();
    if (id.isEmpty) {
      return null;
    }
    final existing = _chatById(id);
    if (existing != null && existing.messages.isNotEmpty) {
      return existing;
    }
    final detail = _conversationStore.detailFor(id);
    final chat = detail?.chat;
    if (chat == null || !sameWorkspacePath(chat.workspacePath, _workspacePath)) {
      return null;
    }
    return chat;
  }
```

- [ ] **Step 2: Update the existing-chat branch in `_openProjectHistory`**

In `_openProjectHistory`, replace:

```dart
      final existing = _chatById(chatId);
      if (existing != null) {
        setState(() {
          _pluginsPageVisible = false;
          _activeChatId = chatId;
          _conversationStore.activateHydrated(existing);
          _workspaceTodos = const [];
          _chatHydrationErrors.remove(chatId);
        });
        unawaited(_refreshTodos());
        _scrollToBottom(immediate: true);
        _focusNode.requestFocus();
        if (!item.running &&
            !existing.hasLiveWork &&
            !chatId.startsWith('local-')) {
          unawaited(_hydrateProjectChat(item, showLoading: false));
        }
        return;
      }
```

with:

```dart
      final cached = _cachedHistoryChat(chatId);
      if (cached != null) {
        setState(() {
          _pluginsPageVisible = false;
          _chats.removeWhere((chat) => chat.id == chatId);
          _chats.insert(0, cached);
          _activeChatId = chatId;
          _conversationStore.activateHydrated(cached);
          _workspaceTodos = const [];
          _chatHydrationErrors.remove(chatId);
        });
        unawaited(_refreshTodos());
        _scrollToBottom(immediate: true);
        _focusNode.requestFocus();
        return;
      }
```

Keep the existing fallback below it:

```dart
      unawaited(_hydrateProjectChat(item));
      _focusNode.requestFocus();
      return;
```

- [ ] **Step 3: Run the switching cache test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/widget_test.dart --plain-name 'switching saved chats preserves cached message display'
```

Expected: PASS and `client.detailRequests.where((id) => id == 'chat-1').length` remains `1`.

- [ ] **Step 4: Run the New Chat clearing test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/widget_test.dart --plain-name 'new chat clears visible saved history conversation'
```

Expected: PASS.

- [ ] **Step 5: Commit cached re-open behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/main.dart && git commit -m "fix: reuse cached tastecode ui chat history"
```

Expected: commit succeeds.

---

### Task 6: Run targeted and full validation

**Files:**
- No code changes expected unless a validation failure identifies a concrete regression.

- [ ] **Step 1: Run all chat history widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/widget_test.dart --plain-name 'opening saved chat history renders saved messages' && flutter test --no-pub test/widget_test.dart --plain-name 'switching saved chats preserves cached message display' && flutter test --no-pub test/widget_test.dart --plain-name 'slower history hydration cannot replace newer active chat' && flutter test --no-pub test/widget_test.dart --plain-name 'new chat clears visible saved history conversation' && flutter test --no-pub test/widget_test.dart --plain-name 'history hydration failure does not wipe cached chat messages'
```

Expected: all five commands PASS.

- [ ] **Step 2: Run runtime model tests touched by the store change**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub test/runtime_models_test.dart --plain-name 'ConversationStore caches hydrated detail without changing active chat'
```

Expected: PASS.

- [ ] **Step 3: Run the full `tastecode_ui` Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test --no-pub
```

Expected: PASS.

- [ ] **Step 4: Review diffs for scope control**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git diff -- clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected: diff only touches the planned files and contains no changes to `clients/flutter/tastecode_ios`.

- [ ] **Step 5: Commit validation fixes if any were required**

If Step 3 required changes, run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart && git commit -m "fix: stabilize tastecode ui chat history tests"
```

Expected: commit succeeds if files changed. If Step 3 passed without changes, skip this commit.

---

## Self-Review

**Spec coverage:**
- Opening a saved history item renders saved messages: Task 2 Step 1 and Task 4 Steps 1-6.
- Switching chat 1 → chat 2 → chat 1 preserves cached messages: Task 2 Step 2 and Task 5.
- Rapid switching is race-safe: Task 2 Step 3 and Task 4 Step 3.
- New Chat clears active view: Task 2 Step 4 and Task 5 Step 4.
- Hydration failure isolation: Task 2 Step 5 and Task 4 Step 4.
- Limited to `tastecode_ui`: file structure and Task 6 Step 4 enforce this.

**Placeholder scan:**
- No `TBD`, `TODO`, unspecified validation, or unspecified test-writing steps remain.
- Every code-edit step includes concrete code or exact replacement snippets.

**Type consistency:**
- `ConversationStore.cacheHydratedDetail` is introduced in Task 3 and used in Task 4.
- `_ensureHistoryPlaceholder` returns `ChatConversation` and is used only inside `_hydrateProjectChat`.
- `_cachedHistoryChat` returns `ChatConversation?` and is used only inside `_openProjectHistory`.
- Test helpers use existing imports: `dart:convert`, `flutter_test`, `http`, and `tastecode_ui/main.dart`.
