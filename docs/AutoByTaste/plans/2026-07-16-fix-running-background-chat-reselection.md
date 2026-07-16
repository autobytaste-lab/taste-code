# Plan: Fix Running Background Chat Reselection

## Goal

Selecting a chat from the left sidebar must always open the same conversation that the sidebar row represents, even when that chat continued in the background and the selected local conversation is stale or incomplete.

Specifically, if a user:

1. starts chat A,
2. switches to chat B while chat A keeps running,
3. waits until chat A progresses or completes in the background,
4. clicks chat A in the left sidebar,

then the transcript pane must show chat A’s full current transcript instead of staying on chat B or showing a partial/stale copy of chat A.

## Current understanding

Relevant implementation points:

- Sidebar selection entry point: `RuntimeWorkbenchPage._selectChatHistoryItem` in `clients/flutter/tastecode_ui/lib/src/runtime_workbench.dart`.
- Conversation lookup state: `_conversationById`, `_conversationOrder`, `_selectedConversationId`.
- Backend refresh path: `_loadDisplayState`, `_applyDisplayState`, `_replaceConversationsFromDisplayState`, `_mergeConversations`, `_mergeConversationMessages`.
- Full transcript parsing: `ChatConversation.fromJson` in `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`.
- History summaries: `ProjectChatHistoryItem` in `clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_history.dart`.
- Existing completeness/openability helpers:
  - `chatConversationSatisfiesHistorySummary(chat, summary)`
  - `chatConversationCanOpenFromHistorySummary(chat, summary)`
- Existing tests already cover related parsing/merge behavior in:
  - `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - `clients/flutter/tastecode_ui/test/runtime_workbench_state_test.dart`

The likely failure mode is that sidebar row metadata is fresher than the locally selected conversation object. Selection currently can reuse a stale local conversation, and the refresh/merge path does not guarantee that the clicked conversation becomes selected after backend display state catches up.

## Desired behavior

When a sidebar history item is clicked:

1. Canonicalize the clicked row id.
2. Select the row’s conversation id immediately when a usable local conversation exists.
3. If the local conversation does not satisfy the sidebar summary, still allow opening it when it is running/live and has messages, but mark that a backend hydration is required.
4. Trigger a display-state refresh for the clicked conversation.
5. After refresh, reconcile the backend conversation into the same canonical conversation slot.
6. Ensure `_selectedConversationId` is still the clicked canonical id, not the previously visible chat.
7. If the backend returns a fuller transcript, merged messages must include all backend messages and local live-work placeholders without duplicates.

## Implementation steps

### 1. Add a focused regression test for history summary openability

File: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

Add or extend tests around `chatConversationCanOpenFromHistorySummary`:

- A stale but running local chat with at least one message can open even if the summary reports more messages.
- A stale non-running local chat that does not satisfy the summary cannot open.
- A complete local chat satisfying the summary can open.

The important assertion is that running/live conversations are not rejected just because the backend summary has already counted more turns/messages.

Example shape:

```dart
test('running history summary can reopen stale local live chat', () {
  final chat = ChatConversation(
    id: 'chat-a',
    projectPath: '/tmp/project',
    title: 'Chat A',
    messages: [
      ChatMessage(
        id: 'm1',
        role: 'user',
        content: 'start',
        startedAt: DateTime.utc(2026),
      ),
    ],
    pendingUserMessages: const [],
    liveWork: const [
      ChatWorkItem(id: 'w1', title: 'Working', status: 'running'),
    ],
    archivedWork: const [],
    status: 'running',
    error: '',
    createdAt: DateTime.utc(2026),
    updatedAt: DateTime.utc(2026),
  );
  final summary = ProjectChatHistoryItem(
    chatId: 'chat-a',
    title: 'Chat A',
    preview: 'later',
    turnCount: 2,
    userCount: 2,
    assistantCount: 1,
    messageCount: 3,
    active: false,
    running: true,
    status: 'running',
    createdAt: DateTime.utc(2026),
    updatedAt: DateTime.utc(2026),
  );

  expect(chatConversationSatisfiesHistorySummary(chat, summary), isFalse);
  expect(chatConversationCanOpenFromHistorySummary(chat, summary), isTrue);
});
```

Adjust constructors/imports to match the current test file style.

### 2. Add a workbench-state regression test for sidebar reselection

File: `clients/flutter/tastecode_ui/test/runtime_workbench_state_test.dart`

Add a test that exercises the state-level behavior rather than widget rendering. The test should simulate:

- local state has chat A stale/running,
- local state has chat B selected,
- project chat history contains a fresher row for chat A,
- selecting chat A calls the same state helper/path as the sidebar,
- a display-state response returns fuller chat A transcript,
- final selected id is chat A,
- chat A transcript is full/current.

If `_selectChatHistoryItem` is private and difficult to call directly, extract minimal pure/state helper(s) first and test those:

- A helper that determines whether selection should open local chat and whether refresh is required.
- A helper that reconciles selected conversation id after display-state merge.

Keep the test independent of timers/network if possible. Use fake runtime API/state harness already present in `runtime_workbench_state_test.dart`.

Regression name suggestion:

```dart
testWidgets('reselecting background chat hydrates clicked conversation instead of staying on current chat', ...)
```

or, for pure state tests:

```dart
test('history reselection keeps clicked id selected after display state hydration', ...)
```

### 3. Update sidebar selection to request hydration when local data is stale

File: `clients/flutter/tastecode_ui/lib/src/runtime_workbench.dart`

In `_selectChatHistoryItem(ProjectChatHistoryItem item)`:

- Canonicalize `item.chatId` once.
- Look up local chat by canonical id.
- Use `chatConversationCanOpenFromHistorySummary(localChat, item)` to decide whether local selection can happen immediately.
- Use `chatConversationSatisfiesHistorySummary(localChat, item)` to decide whether hydration is still needed.
- If local chat can open:
  - set `_selectedConversationId` to canonical clicked id immediately,
  - reorder/ensure that conversation is available in `_conversationById`,
  - then trigger refresh if stale or running.
- If no usable local chat exists:
  - still set a pending/target selected id for the clicked row,
  - trigger display-state refresh,
  - select the hydrated chat once the backend response includes it.

Avoid relying on the currently selected conversation as fallback when the user clicked a different history row.

### 4. Preserve selection target through async refresh

The race to guard against: user clicks chat A while chat B is selected, refresh starts, state updates from chat B or other polling occur, and final selected id remains chat B.

Add a small explicit selection target if needed, for example:

```dart
String? _pendingHistorySelectionId;
```

Selection flow:

- Set `_pendingHistorySelectionId = canonicalClickedId` before triggering refresh.
- When `_applyDisplayState` / `_replaceConversationsFromDisplayState` finishes merging conversations, if `_pendingHistorySelectionId` exists in `_conversationById`, set `_selectedConversationId` to it and clear the pending id.
- If the response does not include that id, keep pending only if a retry is expected; otherwise clear with safe fallback.

Prefer the smallest change that fixes the bug. If existing code already has a target id or active chat mechanism, reuse it rather than adding a new field.

### 5. Ensure merge keeps backend fullness and local live projections

Review `_mergeConversations` and `_mergeConversationMessages`.

Expected behavior:

- Backend messages that are absent locally are appended/inserted in display order.
- Local pending/live messages are retained only when not duplicated by backend canonical messages.
- Conversation metadata counts/status/title update from backend when newer.
- Completed background chats stop showing as running after backend status says complete.

If the merge currently prefers local stale messages too strongly, adjust it so backend full transcript wins for canonical persisted messages while preserving local-only pending/live artifacts.

### 6. Add diagnostic breadcrumbs only if useful

If existing debug logging exists around selection/display state, add concise logs for:

- clicked history id,
- current selected id before click,
- local summary satisfaction result,
- refresh requested,
- selected id after merge.

Do not add noisy logs unless there is an existing gated diagnostics convention.

### 7. Run targeted verification

From `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui`:

```bash
flutter test test/runtime_models_test.dart test/runtime_workbench_state_test.dart
```

Then, if those pass:

```bash
flutter test
```

Manual verification:

1. Start a chat that produces multi-step output.
2. Switch to another chat while the first is still running.
3. Wait for the first chat sidebar row to update.
4. Click the first chat row.
5. Confirm the transcript pane switches to that chat immediately or after a short loading refresh.
6. Confirm all turns/messages produced while it was in the background are visible.
7. Confirm clicking between chats does not show another chat’s transcript.

## Acceptance criteria

- Clicking a background-running or completed sidebar chat never leaves the previous chat selected.
- A stale local running chat can be selected immediately.
- The selected background chat hydrates to the backend’s full transcript after refresh.
- Message merge does not duplicate user/assistant/tool messages.
- Existing completed-history worked-card behavior remains intact.
- Targeted Flutter tests pass.

## Notes

This should be implemented as a state/reconciliation fix, not a UI restyling change. The sidebar row is already a strong enough user intent signal; the app must treat that clicked canonical chat id as authoritative across the async display-state refresh.
