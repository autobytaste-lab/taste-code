# Running Background Chat Stable Display Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stabilize reopening running background chats so the main pane immediately shows the selected chat, preserves live state, and safely merges hydration/display-state updates.

**Architecture:** Keep orchestration in `taste_code_home_chat_history.dart`, keep pure chat invariants in `runtime_chat_conversation.dart`, and verify behavior through model tests in `runtime_models_test.dart`. The active chat id remains authoritative; hydration and display-state refreshes reconcile into existing live projections instead of replacing richer state.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode runtime models and chat home mixins.

---

## File structure

- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Owns history-row selection, selected projection creation, hydration lifecycle, active-chat notifications, and hydration failure UI state.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
  - Owns pure reconciliation/order/completeness helpers for `ChatConversation` and `ConversationDetail`.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_provider_selection.dart`
  - Owns provider/model route filtering so stale provider models do not leak into a reselected conversation.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Adds focused tests for reconciliation, summary completeness, display-state downgrade protection, and provider route leakage.
- Reference only: `docs/AutoByTaste/specs/2026-07-17-running-background-chat-stable-display-design.md`
  - Source of requirements for this implementation.

## Task 1: Lock down chat summary and compaction invariants

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing tests for summary satisfaction and compacted previews**

Insert these tests inside the existing runtime conversation/model test group that already contains `reconcileRefreshedChatInPlace` tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('chatConversationSatisfiesHistorySummary requires expected counts', () {
  final chat = ChatConversation(id: 'chat-1', title: 'Chat')
    ..messages.add(ChatMessage.user('first prompt'));
  final summary = ProjectChatHistoryItem(
    chatId: 'chat-1',
    title: 'Chat',
    preview: 'done',
    messageCount: 2,
    userCount: 1,
    assistantCount: 1,
    createdAt: DateTime.parse('2026-01-01T00:00:00Z'),
    updatedAt: DateTime.parse('2026-01-01T00:00:10Z'),
  );

  expect(chatConversationSatisfiesHistorySummary(chat, summary), isFalse);

  chat.messages.add(ChatMessage.assistant('done'));

  expect(chatConversationSatisfiesHistorySummary(chat, summary), isTrue);
});

test('compactBody preserves stable sidebar title and preview snapshots', () {
  final chat = ChatConversation(id: 'chat-1', title: 'Fallback title')
    ..messages.add(ChatMessage.user('Explain why background chat vanished'))
    ..messages.add(ChatMessage.assistant('The hydrated body was compacted'));

  final titleBeforeCompaction = chat.resolvedTitle;
  final previewBeforeCompaction = chat.preview;

  chat.compactBody();

  expect(chat.messages, isEmpty);
  expect(chat.isBodyCompacted, isTrue);
  expect(chat.resolvedTitle, titleBeforeCompaction);
  expect(chat.preview, previewBeforeCompaction);

  chat.markBodyHydrated();

  expect(chat.isBodyCompacted, isFalse);
});
```

- [ ] **Step 2: Run the focused tests and confirm failure if constructors or helper behavior are missing**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "chatConversationSatisfiesHistorySummary requires expected counts"
flutter test test/runtime_models_test.dart --plain-name "compactBody preserves stable sidebar title and preview snapshots"
```

Expected before implementation: at least one test fails if `ProjectChatHistoryItem` constructor arguments need adjustment or compaction does not preserve stable title/preview snapshots.

- [ ] **Step 3: Implement or adjust the minimal model behavior**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`, ensure `chatConversationSatisfiesHistorySummary` has this exact behavior:

```dart
bool chatConversationSatisfiesHistorySummary(
  ChatConversation chat,
  ProjectChatHistoryItem summary,
) {
  final expectedMessages = summary.messageCount;
  final expectedUsers = summary.userCount;
  final expectedAssistants = summary.assistantCount;
  if (expectedMessages > 0 && chat.messageCount < expectedMessages) {
    return false;
  }
  if (expectedUsers > 0 && chat.userCount < expectedUsers) {
    return false;
  }
  if (expectedAssistants > 0 && chat.assistantCount < expectedAssistants) {
    return false;
  }
  return chat.messages.isNotEmpty ||
      expectedMessages == 0 && expectedUsers == 0 && expectedAssistants == 0;
}
```

Ensure `ChatConversation.compactBody()` captures `resolvedTitle` and `preview` before clearing bodies:

```dart
void compactBody() {
  if (_bodyCompacted) {
    return;
  }
  if (hasLiveWork) {
    return;
  }
  compactedTitle = resolvedTitle;
  compactedPreview = preview;
  messages.clear();
  toolFeed.clear();
  activeAssistant = null;
  _bodyCompacted = true;
}
```

- [ ] **Step 4: Run the focused tests and confirm pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "chatConversationSatisfiesHistorySummary requires expected counts"
flutter test test/runtime_models_test.dart --plain-name "compactBody preserves stable sidebar title and preview snapshots"
```

Expected: both tests pass.

- [ ] **Step 5: Commit Task 1**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "test: lock chat summary compaction invariants"
```

## Task 2: Preserve richer live chat state during reconciliation

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing tests for partial display-state refresh and live-state preservation**

Insert these tests near the existing `reconcileRefreshedChatInPlace` tests:

```dart
test('reconcile keeps fuller existing transcript when refresh is partial', () {
  final existing = ChatConversation(
    id: 'chat-running',
    title: 'Running chat',
    workspacePath: '/workspace',
  )
    ..messages.add(ChatMessage.user('first prompt', seq: 1))
    ..messages.add(ChatMessage.assistant('first answer', seq: 2))
    ..messages.add(ChatMessage.user('second prompt', seq: 3))
    ..busy = true
    ..status = 'running';

  final refreshedAssistant = ChatMessage.assistant(
    'second answer is streaming',
    seq: 4,
    turnDone: false,
  );
  final refreshed = ChatConversation(
    id: 'chat-running',
    title: 'Running chat',
    workspacePath: '/workspace',
    hasMoreBefore: true,
    totalBackendMessages: 4,
  )
    ..messages.add(ChatMessage.user('second prompt', seq: 3))
    ..messages.add(refreshedAssistant)
    ..activeAssistant = refreshedAssistant
    ..busy = true
    ..status = 'running';

  final result = reconcileRefreshedChatInPlace(
    existing,
    refreshed,
    backendRunning: true,
  );

  expect(result, same(existing));
  expect(existing.messages.map((m) => m.text).toList(), [
    'first prompt',
    'first answer',
    'second prompt',
    'second answer is streaming',
  ]);
  expect(existing.activeAssistant, same(existing.messages.last));
  expect(existing.hasMoreBefore, isTrue);
  expect(existing.totalBackendMessages, 4);
});

test('reconcile preserves active turn handles while backend is running', () {
  final liveDone = Completer<void>();
  final existingActive = ChatMessage.assistant(
    'live details from stream',
    seq: 2,
    turnDone: false,
  );
  final existing = ChatConversation(
    id: 'chat-live',
    title: 'Live chat',
    workspacePath: '/workspace',
  )
    ..messages.add(ChatMessage.user('run this', seq: 1))
    ..messages.add(existingActive)
    ..activeAssistant = existingActive
    ..activeTurnDone = liveDone
    ..activeInput = 'run this'
    ..queuedInputs = [
      QueuedChatInput(id: 7, input: 'queued followup', displayText: '', attachments: const []),
    ]
    ..busy = true
    ..status = 'streaming';

  final refreshedActive = ChatMessage.assistant(
    'backend projection',
    seq: 2,
    turnDone: false,
  );
  final refreshed = ChatConversation(
    id: 'chat-live',
    title: 'Live chat',
    workspacePath: '/workspace',
  )
    ..messages.add(ChatMessage.user('run this', seq: 1))
    ..messages.add(refreshedActive)
    ..activeAssistant = refreshedActive
    ..busy = true
    ..status = 'running';

  reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

  expect(existing.activeTurnDone, same(liveDone));
  expect(existing.activeInput, 'run this');
  expect(existing.queuedInputs.map((input) => input.id), [7]);
  expect(existing.busy, isTrue);
  expect(existing.hasLiveWork, isTrue);
});
```

- [ ] **Step 2: Run the focused reconciliation tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "reconcile keeps fuller existing transcript when refresh is partial"
flutter test test/runtime_models_test.dart --plain-name "reconcile preserves active turn handles while backend is running"
```

Expected before implementation: tests fail if partial refresh replaces older messages or live handles are lost.

- [ ] **Step 3: Implement the reconciliation rules**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`, make `reconcileRefreshedChatInPlace` follow these rules:

```dart
final refreshedIsPartialWindow = refreshed.hasMoreBefore ||
    (refreshed.totalBackendMessages > 0 &&
        refreshed.messages.length < refreshed.totalBackendMessages);
final preserveFullerExistingWindow = refreshedIsPartialWindow &&
    existing.messages.isNotEmpty &&
    existing.messages.length >= refreshed.messages.length;
```

When `preserveFullerExistingWindow` is true, do not clear `existing.messages`. Merge refreshed messages into the existing window, preserve live handles when `existing.hasLiveWork && backendRunning`, and keep the object identity of `existing`. The branch must:

```dart
_mergeRefreshedMessagesIntoExistingWindow(existing, refreshed.messages);
_dedupeLocalOnlyUserPromptMessages(existing.messages);
_dedupeDuplicateRunningAssistantMessages(
  existing.messages,
  activeAssistant: existing.activeAssistant,
);
_rebindRefreshedActiveAssistant(existing, refreshed.activeAssistant);
```

Then restore live handles captured before the merge:

```dart
if (sourceHadLiveWork && backendRunning) {
  existing
    ..activeTurnSubscription = sourceActiveTurnSubscription
    ..activeTurnDone = sourceActiveTurnDone
    ..activeInput = sourceActiveInput
    ..stopRequested = sourceStopRequested
    ..queuedInputs = sourceQueuedInputs
    ..inactiveStreamTextCompacted = sourceInactiveStreamTextCompacted
    ..contextOverLimitNoticeShown = sourceContextOverLimitNoticeShown;
}
```

- [ ] **Step 4: Run the focused tests and existing reconciliation group**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "reconcile keeps fuller existing transcript when refresh is partial"
flutter test test/runtime_models_test.dart --plain-name "reconcile preserves active turn handles while backend is running"
flutter test test/runtime_models_test.dart --plain-name "reconcileRefreshedChatInPlace"
```

Expected: all selected tests pass.

- [ ] **Step 5: Commit Task 2**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "fix: preserve live chat state during refresh reconciliation"
```

## Task 3: Make history selection immediately key the main pane to the clicked chat

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`

- [ ] **Step 1: Inspect the existing history opener and placeholder helpers**

Run:

```bash
sed -n '180,620p' /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
```

Expected: output includes `_openProjectHistory`, `_openStandaloneChat`, `_ensureHistoryPlaceholder`, `_refreshChatDisplayState`, and `_hydrateProjectChat`.

- [ ] **Step 2: Ensure `_openProjectHistory` selects by canonical id and starts hydration**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`, `_openProjectHistory` should keep this shape:

```dart
void _openProjectHistory(ProjectChatHistoryItem item) {
  final chatId = canonicalChatHistoryId(item.chatId);
  if (chatId.isNotEmpty) {
    _clearSidebarUnreadCompletedChat(chatId);
    unawaited(_hydrateProjectChat(item));
    _focusNode.requestFocus();
    return;
  }
  _insertPrompt(
    'Continue from project chat "${item.title}" and use the current project context.',
  );
}
```

Do not return early after only clearing sidebar state. The call to `_hydrateProjectChat(item)` is what immediately activates or creates the selected projection.

- [ ] **Step 3: Ensure `_ensureHistoryPlaceholder` reuses live/cached detail before creating a new chat**

Inside `_ensureHistoryPlaceholder`, keep the reusable-chat decision equivalent to:

```dart
final reusable = existing?.hasLiveWork == true
    ? existing
    : cached != null &&
            _chatBelongsToActiveWorkspace(cached) &&
            (cached.hasLiveWork || (item.running && cached.messages.isNotEmpty))
        ? cached
        : null;
```

When `reusable != null`, update `busy`, `status`, `_chats`, and `_conversationStore.upsertSummary(...)` without replacing the live object.

- [ ] **Step 4: Ensure `_hydrateProjectChat` activates the selected id before awaiting backend fetch**

At the start of `_hydrateProjectChat`, the `_setHomeState` block must do this before the API call:

```dart
final selected = _ensureHistoryPlaceholder(item);
_activeChatId = chatId;
_conversationStore.activate(
  chatId,
  preserveHydratedDetail: selected.hasLiveWork ||
      (item.running && selected.messages.isNotEmpty),
);
_chatHydrationErrors.remove(chatId);
if (!alreadyHydrating) {
  _hydratingChatIds.add(chatId);
  _hydrationBufferedEvents.remove(chatId);
}
if (showLoading && selected.messages.isEmpty) {
  selected.status = currentHydrationStatus;
}
_workspaceTodos = const [];
```

After that block, call both notifications before awaiting the backend:

```dart
_notifyConversationSummariesChanged();
_notifyActiveConversationChanged();
_resetConversationScrollForSelectedChat(scrollToBottom: item.running);
```

- [ ] **Step 5: Run analyzer for the touched app file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze lib/src/app/taste_code_home_chat_history.dart
```

Expected: no new analyzer errors in `taste_code_home_chat_history.dart`.

- [ ] **Step 6: Commit Task 3**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
git commit -m "fix: select running history chats before hydration"
```

## Task 4: Guard hydration and display-state updates from stealing focus or downgrading detail

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add a pure downgrade helper if needed**

If `_displayStateWouldDowngradeHydratedChat` remains private in `taste_code_home_chat_history.dart`, keep it there. If tests need pure coverage, extract the non-UI part to `runtime_chat_conversation.dart` as:

```dart
bool refreshedConversationWouldDowngradeHydratedDetail({
  required ConversationDetail existingDetail,
  required ChatConversation refreshed,
  required bool refreshedTruncated,
  required int refreshedOmittedMessages,
}) {
  final existing = existingDetail.chat;
  if (existing.messages.isEmpty || refreshed.messages.isEmpty) {
    return false;
  }
  if (existingDetail.isFullyLoaded &&
      (refreshedTruncated || refreshedOmittedMessages > 0) &&
      existing.messages.length >= refreshed.messages.length) {
    return true;
  }
  if (existing.hasLiveWork) {
    return false;
  }
  if (refreshedTruncated || refreshedOmittedMessages > 0) {
    return existing.messages.length >= refreshed.messages.length;
  }
  if (existing.messages.length > refreshed.messages.length) {
    return true;
  }
  return false;
}
```

If this helper is extracted, make `_displayStateWouldDowngradeHydratedChat` call it and keep the existing text-character safety check as an additional UI-layer guard.

- [ ] **Step 2: Add failing test for truncated display-state downgrade protection**

Insert in `runtime_models_test.dart` if the helper is extracted:

```dart
test('refreshedConversationWouldDowngradeHydratedDetail rejects truncated shorter refresh', () {
  final existing = ChatConversation(id: 'chat-1', title: 'Chat')
    ..messages.add(ChatMessage.user('first prompt', seq: 1))
    ..messages.add(ChatMessage.assistant('first answer', seq: 2))
    ..messages.add(ChatMessage.user('second prompt', seq: 3));
  final detail = ConversationDetail(
    chat: existing,
    hydratedThroughSeq: 3,
    originalMessageCount: 3,
    isFullyLoaded: true,
  );
  final refreshed = ChatConversation(
    id: 'chat-1',
    title: 'Chat',
    hasMoreBefore: true,
    totalBackendMessages: 3,
  )..messages.add(ChatMessage.user('second prompt', seq: 3));

  expect(
    refreshedConversationWouldDowngradeHydratedDetail(
      existingDetail: detail,
      refreshed: refreshed,
      refreshedTruncated: true,
      refreshedOmittedMessages: 2,
    ),
    isTrue,
  );
});
```

- [ ] **Step 3: Ensure hydration only updates active UI if the same chat is still active**

In `_hydrateProjectChat`, after the backend returns and `detail` is built, keep this state update pattern:

```dart
final wasActive = chatIdsReferToSameActiveConversation(
  chatId: chatId,
  activeChatId: _activeChatId,
);
if (wasActive) {
  _conversationStore.hydrate(detail);
  _activeChatId = chatId;
  _workspaceTodos = const [];
  _status = detail.chat.busy ? detail.chat.status : 'ready';
} else {
  _conversationStore.cacheHydratedDetail(detail);
}
_hydratingChatIds.remove(chatId);
```

Only call `_notifyActiveConversationChanged()`, `_syncTurnElapsedTimer()`, `_refreshTodos()`, `_scrollToBottom()`, and `_focusNode.requestFocus()` when `chatIdsReferToSameActiveConversation(chatId: chatId, activeChatId: _activeChatId)` is true after the state update.

- [ ] **Step 4: Ensure display-state refresh does not replace fuller hydrated detail**

In `_refreshChatDisplayState`, keep the guard:

```dart
if (existingDetail != null &&
    _displayStateWouldDowngradeHydratedChat(
      existingDetail,
      displayState,
      refreshed,
    )) {
  // Update running/idle status only; do not replace the message body.
  return;
}
```

Inside the guarded branch, update `busy/status` from `displayState`, clear hydration error, notify summaries, and notify active conversation only if the refreshed chat is still active.

- [ ] **Step 5: Run focused tests and analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "refreshedConversationWouldDowngradeHydratedDetail rejects truncated shorter refresh"
dart analyze lib/src/app/taste_code_home_chat_history.dart lib/src/data/runtime_chat_conversation.dart
```

Expected: test passes if the helper was extracted; analyzer reports no new errors in touched files.

- [ ] **Step 6: Commit Task 4**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "fix: guard hydrated chats from stale display refreshes"
```

## Task 5: Keep standalone and project chat selection scoped correctly

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`

- [ ] **Step 1: Inspect standalone scope helpers**

Run:

```bash
rg -n "_chatIsStandaloneScope|_chatBelongsToActiveWorkspace|_openStandaloneChat|_ensureSelectedChatPlaceholder" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
```

Expected: output shows the standalone scope helper and standalone opener.

- [ ] **Step 2: Ensure `_openStandaloneChat` matches standalone scope, not only empty workspace path**

In `_openStandaloneChat`, lookup must use:

```dart
for (final candidate in _chats) {
  if (canonicalChatHistoryId(candidate.id) == chatId &&
      _chatIsStandaloneScope(candidate.workspacePath)) {
    chat = candidate;
    break;
  }
}
```

Cached detail reuse must also require standalone scope:

```dart
final cached = _conversationStore.detailFor(chatId)?.chat;
if (chat == null &&
    cached != null &&
    _chatIsStandaloneScope(cached.workspacePath)) {
  chat = cached;
}
```

- [ ] **Step 3: Ensure missing standalone detail creates a selected projection instead of doing nothing**

Keep this behavior in `_openStandaloneChat`:

```dart
final selectedChat = chat ?? _ensureSelectedChatPlaceholder(chatId);
```

Then update `_chats`, `_activeChatId`, `_conversationStore.activateHydrated(selectedChat)`, `_status`, summaries, active conversation listeners, scroll reset, focus, and compaction exactly as existing project selection does.

- [ ] **Step 4: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze lib/src/app/taste_code_home_chat_history.dart
```

Expected: no new analyzer errors in the touched file.

- [ ] **Step 5: Commit Task 5**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
git commit -m "fix: scope standalone chat reselection"
```

## Task 6: Prevent stale provider/model route leakage on reselected chats

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_provider_selection.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing provider route tests**

Insert near existing provider/model tests in `runtime_models_test.dart`:

```dart
test('composerModelLabel ignores session model from a different active route provider', () {
  final session = RuntimeSession(
    cwd: '/workspace',
    provider: 'anthropic',
    model: 'claude-sonnet-4',
  );
  final route = ChatModelRoute(
    providerId: 'codex',
    providerLabel: 'Codex',
    model: '',
  );

  expect(composerModelLabel(session, activeRoute: route), 'model');
});

test('composerModelChoices excludes route model from different provider', () {
  final session = RuntimeSession(
    cwd: '/workspace',
    provider: 'anthropic',
    model: 'claude-sonnet-4',
  );
  final choices = [
    RuntimeProviderChoice(
      id: 'anthropic',
      label: 'Anthropic',
      provider: 'anthropic',
      enabled: true,
      available: true,
      model: 'claude-sonnet-4',
    ),
  ];
  final route = ChatModelRoute(
    providerId: 'codex',
    providerLabel: 'Codex',
    model: 'gpt-5.5',
  );

  expect(
    composerModelChoices(
      session,
      choices,
      const ['claude-sonnet-4'],
      activeRoute: route,
    ),
    ['claude-sonnet-4'],
  );
});
```

If constructor names differ, adjust only the constructor argument names to match current model definitions; keep the asserted behavior identical.

- [ ] **Step 2: Run focused provider tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "composerModelLabel ignores session model from a different active route provider"
flutter test test/runtime_models_test.dart --plain-name "composerModelChoices excludes route model from different provider"
```

Expected before implementation: tests fail if stale model leakage still exists.

- [ ] **Step 3: Implement provider-route ownership checks**

In `runtime_chat_provider_selection.dart`, `composerModelLabel` must only fall back to `session.model` when session provider matches active route provider keys:

```dart
final sessionProvider = session?.provider.trim().toLowerCase() ?? '';
final routeProviderKeys = <String>[
  activeRoute?.providerId ?? '',
  activeRoute?.providerLabel ?? '',
]
    .map((value) => value.trim().toLowerCase())
    .where((value) => value.isNotEmpty);
final sessionModelBelongsToRoute = sessionProvider.isEmpty ||
    routeProviderKeys.isEmpty ||
    routeProviderKeys.contains(sessionProvider);
```

`composerModelChoices` must include `activeRoute.model` only when `_routeModelBelongsToProviderChoice(activeRoute, active)` is true.

- [ ] **Step 4: Run focused provider tests and analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "composerModelLabel ignores session model from a different active route provider"
flutter test test/runtime_models_test.dart --plain-name "composerModelChoices excludes route model from different provider"
dart analyze lib/src/data/runtime_chat_provider_selection.dart
```

Expected: tests pass and analyzer reports no new errors.

- [ ] **Step 5: Commit Task 6**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_chat_provider_selection.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "fix: prevent stale provider model leakage"
```

## Task 7: Run full verification and clean up diagnostics

**Files:**
- Modify only if verification reveals a failure:
  - `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
  - `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_provider_selection.dart`
  - `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Run the full runtime model test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: all tests pass.

- [ ] **Step 2: Run analyzer on touched Flutter files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze \
  lib/src/app/taste_code_home_chat_history.dart \
  lib/src/data/runtime_chat_conversation.dart \
  lib/src/data/runtime_chat_provider_selection.dart \
  test/runtime_models_test.dart
```

Expected: no new analyzer errors in touched files.

- [ ] **Step 3: Review the final diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff --stat
git diff -- clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_provider_selection.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected: diff is limited to running background chat stabilization, provider route safety, and related tests.

- [ ] **Step 4: Commit final cleanup if there are uncommitted verification fixes**

If Step 1 or Step 2 required additional fixes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_provider_selection.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "test: verify running background chat stabilization"
```

If there are no uncommitted fixes, do not create an empty commit.

## Self-review

Spec coverage:

- Stable active id and immediate selected projection: Task 3.
- Preserving live state during hydration/display-state refresh: Tasks 2 and 4.
- Display-state downgrade protection: Task 4.
- Message ordering and dedupe during reconciliation: Task 2 plus existing `reconcileRefreshedChatInPlace` tests.
- Standalone/project scope separation: Task 5.
- Provider/model route leakage prevention: Task 6.
- Observable verification and analyzer coverage: Task 7.

Placeholder scan:

- This plan uses the word “placeholder” only for the product concept of a selected loading projection.
- No task contains unfinished planning placeholders or deferred-work instructions.

Type consistency:

- The plan uses existing public names from the codebase: `ChatConversation`, `ChatMessage`, `ProjectChatHistoryItem`, `ConversationDetail`, `ChatModelRoute`, `RuntimeSession`, `RuntimeProviderChoice`, `reconcileRefreshedChatInPlace`, `chatConversationSatisfiesHistorySummary`, `composerModelLabel`, and `composerModelChoices`.
- If a constructor has drifted, the task instructs changing constructor argument names only while preserving asserted behavior.
