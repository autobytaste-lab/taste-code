# Background Chat Completion Must Not Activate Main Conversation Design

## Context

Users can run one chat while viewing another chat in the Flutter TasteCode UI. The current behavior can incorrectly switch the main conversation pane to a background chat when that background chat finishes. The desired behavior is simpler: if Chat A is visible and Chat B finishes in the background, Chat A must remain visible. Chat B may update its sidebar summary/status/preview, but it must not become the active main conversation unless the user explicitly selects it.

Relevant existing areas:

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart` applies runtime turn events and already distinguishes active chats from inactive chats with canonical chat IDs.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart` owns sidebar selection, hydration, and display-state refresh.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart` owns pure chat reconciliation helpers used when refreshed backend projections are merged into in-memory conversations.
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart` already contains related regression coverage for running chat reselection and reconciliation behavior.

## Goal

Prevent background chat completion from switching the visible main conversation. Only user-initiated selection should change the active chat in the main pane.

## Non-goals

- Do not change backend history files or API responses.
- Do not change chat layout or visual rendering.
- Do not add a toast or notification for completed background chats.
- Do not change the chosen behavior to unread indicators; sidebar summary/status updates are sufficient for this fix.
- Do not refactor unrelated chat state or model code.

## Recommended approach

Use an explicit activation boundary:

> Background work may update summaries and cached details, but only explicit user selection may change the main conversation.

This is more robust than patching only one completion branch because background completion can interact with turn events, display-state refreshes, hydration, and async races. The implementation should make each of those paths respect the same rule.

## Architecture and state ownership

`_activeChatId` remains the source of truth for what appears in the main conversation pane. A chat is active only when its canonical ID matches `_activeChatId`.

User-initiated flows may change `_activeChatId`:

- starting a new chat,
- starting a standalone chat,
- clicking/opening a sidebar history item,
- explicitly hydrating the selected history item,
- submitting input in the currently active chat.

Background/runtime flows must not change `_activeChatId`:

- streamed text from inactive chats,
- tool/reasoning/status events from inactive chats,
- terminal events such as `done`, `error`, or `stopped` from inactive chats,
- opportunistic display-state refreshes for inactive chats,
- cached detail updates for inactive chats.

Inactive/background flows may update:

- `ConversationSummary`,
- sidebar preview/status/running state,
- cached `ConversationDetail`,
- chat object runtime status,
- existing unread/completed bookkeeping if the current code path already uses it.

Inactive/background flows must not update:

- `_activeChatId`,
- `_status` for the visible chat,
- active-conversation notifications for the inactive chat,
- main conversation scroll position,
- visible active chat replacement.

## Data flow

### Current visible chat

When the user is viewing Chat A, `_activeChatId` points to Chat A. Chat A owns the main message list, active status display, scroll behavior, and active-conversation notifications.

### Background chat output

When Chat B is running in the background, its runtime events may continue to arrive. These events should route through inactive/background handling. Streamed text may update retained background detail according to existing retention rules and should update Chat B's sidebar summary/preview. Tool, reasoning, and status events may update Chat B's summary and cached data. None of these events should affect Chat A's main pane.

### Background chat completion

When Chat B receives `done`, `error`, or `stopped` while Chat A is active:

1. Mark Chat B as no longer running or update it to the appropriate terminal status.
2. Flush or apply any final output to Chat B only.
3. Update Chat B's summary/preview/status.
4. Optionally cache refreshed detail for Chat B so it opens correctly later.
5. Leave `_activeChatId` pointing at Chat A.
6. Leave Chat A visible.
7. Do not scroll the main conversation for Chat B.
8. Do not notify active-conversation listeners for Chat B.

### Later user selection

If the user later clicks Chat B, that explicit action may activate Chat B, hydrate or reuse cached detail, and render the completed transcript in the main conversation pane.

## Component boundaries

### `taste_code_home_turn_events.dart`

This file should enforce inactive event behavior. `_applyEventToChat(...)` should continue to send non-active chats into inactive handling before active UI mutation. Inactive completion handling should update summaries and cache/detail data only. If a background terminal event starts a display-state refresh, the refresh must remain passive unless the chat is active when the async response is applied.

### `taste_code_home_chat_history.dart`

This file should keep selection and passive refresh separate.

Selection/hydration methods such as `_openProjectHistory(...)` and `_hydrateProjectChat(...)` may activate chats because they are called from explicit user-selection flows.

`_refreshChatDisplayState(...)` should be passive for inactive chats:

- It may fetch display state.
- It may reconcile the fetched projection into the matching `ChatConversation`.
- It may update/cache `ConversationDetail`.
- It may update summaries.
- It must not set `_activeChatId` for a chat that is inactive at apply time.
- It must not call `_conversationStore.activate(...)` for an inactive chat.
- It must not call `_notifyActiveConversationChanged()` unless the refreshed chat is still active after the awaited fetch returns.
- It must not scroll the main conversation unless the refreshed chat is still active after the awaited fetch returns.

### `runtime_chat_conversation.dart`

This file should remain pure with respect to UI activation. Reconciliation may merge messages, preserve live runtime state, mark a chat idle, and rebind active assistant pointers inside a `ChatConversation`. It must not imply UI activation. If helper tests are added here, they should focus on data preservation and terminal status behavior rather than Flutter state.

### Tests

Use `runtime_models_test.dart` for pure reconciliation/helper coverage when possible. If the activation issue cannot be covered with pure helpers, add a focused Flutter state/widget test that simulates:

1. Chat A is active.
2. Chat B is running in the background.
3. Chat B completes or receives a terminal display-state refresh.
4. Chat A remains the active/visible conversation.
5. Chat B summary updates and is no longer running.

## Error handling and race cases

### Async display-state race

The active chat check must happen after awaited fetches. A chat might be inactive when `_refreshChatDisplayState(chatId)` starts and active by the time the response returns, or active when the request starts and inactive by the time the response returns.

Only the state at apply time should decide active UI updates:

```text
isActiveNow = canonicalChatHistoryId(_activeChatId) == canonicalChatHistoryId(chatId)
```

If `isActiveNow` is true, active notifications/status/scroll may apply. If false, the refresh should update summaries/cache only.

### Background finish race

If Chat B finishes while Chat A is active, Chat B's status and summary update but `_status` should continue to represent Chat A.

### User selection during completion

If the user clicks Chat B exactly as it finishes, the user action wins. Once `_activeChatId` is Chat B, completion refreshes may update the main pane because the chat is active at apply time.

### Failed passive refresh

If a passive background refresh fails, it must not disturb the active chat. Existing live stream state and summaries should remain intact. An error should only be shown in the main conversation if the failed chat is currently active.

### Canonical IDs

All active/inactive comparisons should continue to use `canonicalChatHistoryId(...)` so `.json`, `.jsonl`, and rotated history suffixes do not cause false matches or misses.

## Acceptance criteria

- A background chat can finish without changing the main conversation pane.
- The currently visible chat remains visible and unchanged unless the user explicitly selects another chat.
- The sidebar summary/preview/status for the finished background chat updates.
- If the user later clicks the finished background chat, it opens normally with the completed transcript.
- Active-chat behavior is unchanged for the chat the user is viewing.
- Existing running-chat reselection, loaded-history, and runtime model behavior remain intact.

## Verification plan

Minimum verification:

```sh
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Additional verification if touched paths or available test coverage warrant it:

```sh
flutter test test/completed_tool_turn_summary_display_test.dart test/chat_message_ordering_test.dart
```

If a focused app-state/widget regression test is added for background completion activation, run that test directly as part of the fix verification.
