# Sidebar Chat History Archive Design

## Purpose

Fix the sidebar project chat history archive behavior so archived chats disappear immediately, stay hidden after workspace panel refreshes during the same app session, and do not cause the history list to rotate, reshuffle unexpectedly, or show duplicate-looking older chats.

## User-Visible Behavior

When a user archives a chat from the project history sidebar:

1. The app asks for confirmation.
2. After a successful API archive or local fallback archive, the chat is hidden from the project history list immediately.
3. If the archived chat is currently active, the app closes/removes that chat from the visible chat session and switches to a fresh empty chat for the same workspace.
4. Manual refreshes or automatic workspace panel reloads in the same app session must not reintroduce the archived chat.
5. The remaining history list must keep deterministic newest-first ordering and must not show duplicate chat IDs.

For “archive all,” the app archives all non-running saved/history chats for the active workspace. Running chats remain visible and are not archived.

## Architecture

The fix should keep history list correctness in the data/state layer instead of patching sidebar rendering.

### Canonical history list helpers

`clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` remains the canonical location for project history list hygiene:

- `filterArchivedChatHistory` removes items whose trimmed `chatId` is archived.
- `dedupeProjectChatHistory` guarantees a single item per non-empty trimmed `chatId`.
- `mergeProjectChatHistory` combines local conversation summaries with saved project history, filters archived IDs from both sources, removes saved mirrors of live local chats, deduplicates, and sorts deterministically.
- `sortProjectChatHistoryByCreatedDesc` preserves newest-first order with stable tie-breakers for equal timestamps.

The sidebar should receive clean history lists from `_projectChatHistoryForWorkspace()` and should not implement its own duplicate-removal workaround.

### Archive state orchestration

`clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart` owns archive completion state updates:

- Record archived IDs in `_archivedChatHistoryIds` keyed by normalized workspace path.
- Remove archived non-running chats from `_chats` and `_conversationStore`.
- Recompute cached saved history for the workspace through the archived-ID filter.
- If the archived chat was active, activate a fresh empty workspace chat instead of falling through to another old history item.
- Refresh workspace panels after local state is already correct, relying on the session-level archived-ID set to filter any archived IDs that appear in reloaded saved history.

`_projectChatHistoryForWorkspace()` continues to merge local conversation summaries and saved project history through `mergeProjectChatHistory`, passing the workspace archived-ID set every time.

## Data Flow

### Archive one chat

1. User selects archive on a `ProjectChatHistoryItem`.
2. If the item is running or the local chat has live work, abort and set status to `chat is running`.
3. Confirm with the user.
4. Save the active chat ID before archive.
5. Attempt API archive for non-local chat IDs; use local fallback for fallback-compatible failures.
6. On success:
   - mark the chat ID archived for the workspace,
   - remove matching non-running local chat/conversation-store state,
   - update saved history cache with archived IDs filtered out,
   - if the archived chat was active, switch to a fresh empty chat,
   - otherwise preserve the previous active chat when it still exists,
   - set status to `chat archived` or `chat not found` based on removed/archive count.
7. Refresh workspace panels and todos asynchronously.

### Archive all

1. Build the active workspace project history.
2. If empty, set status to `chat history empty`.
3. Confirm with the user, noting that running chats will stay visible.
4. Collect non-running chat IDs.
5. Attempt API archive-all; use local fallback for fallback-compatible failures.
6. On success:
   - mark collected IDs archived for the workspace,
   - remove non-running local chats for the active workspace,
   - update saved history cache with archived IDs filtered out,
   - create or activate a fresh empty chat if needed,
   - set status to `chat history archived` or `chat history empty`.
7. Refresh workspace panels and todos asynchronously.

## Error Handling and Edge Cases

- Empty chat IDs are ignored.
- Running chats or chats with queued/live work are not archived.
- Archive-all skips running chats and leaves them in the sidebar.
- If API archive fails with a known fallback-compatible error, local archive fallback is attempted.
- If both API and fallback fail, local chat/history state remains unchanged and the app shows `archive chat failed` or `archive history failed`.
- If a refresh returns an already archived chat ID, `_archivedChatHistoryIds` hides it for the rest of the app session.
- If the archived active chat was the only visible chat, the app creates or activates a fresh empty chat for the workspace.
- Successful archive must not leave the archived active chat selected.

## Invariants

After a successful archive operation in the current app session:

- No sidebar project history item has a `chatId` in the workspace archived-ID set.
- No sidebar project history list contains duplicate non-empty trimmed `chatId` values.
- History ordering remains deterministic and newest-first.
- The active chat is never an archived chat.
- Running chats remain visible and unarchived.

## Testing Plan

### Pure model tests

Add or update tests for `runtime_models.dart` helpers:

- `mergeProjectChatHistory` filters archived IDs from both local and saved history.
- Merging local and saved entries with the same chat ID yields one item.
- Saved mirrors of live local chats do not produce duplicates.
- Sorting is deterministic for equal timestamps.
- Removing one archived item from a list does not rotate or duplicate the remaining items.

### State/archive tests

Add focused coverage where the current test harness allows it:

- Archiving the active chat removes it from local conversation state and activates a fresh chat.
- Reloaded saved history containing an archived ID remains hidden because `_archivedChatHistoryIds` persists for the app session.
- Archive-all hides completed chats and keeps running chats visible.

### Regression acceptance

The sidebar receives a clean `historyByWorkspace` list: unique chat IDs, no archived IDs, and stable newest-first ordering before search filtering is applied.
