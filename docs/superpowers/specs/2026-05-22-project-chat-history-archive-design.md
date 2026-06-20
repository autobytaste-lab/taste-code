# Project Chat History Archive Behavior Design

Date: 2026-05-22

## Summary

Fix single project chat history item archive behavior in both Flutter clients so archiving a project history item removes it from the sidebar without rotating to another saved chat. If the archived item is the active chat, the client switches to a blank project chat for the same workspace. If the archived item is not active, the visible conversation remains unchanged.

This design applies to:

- Desktop/web Flutter: `clients/flutter/tastecode_ui`
- iOS/mobile Flutter: `clients/flutter/tastecode_ios`

It does not change standalone chat history or archive-all behavior.

## Goals

- Remove a successfully archived single project history item from the sidebar immediately.
- Preserve the current visible conversation when archiving an inactive history item.
- Switch to a blank project chat only when the archived item was active.
- Prevent automatic rotation to the latest, next, or otherwise remaining history item after archive.
- Avoid duplicate blank project chats.
- Keep backend archive API behavior unchanged.

## Non-goals

- Standalone chat history archive behavior.
- Archive-all or clear-all project history behavior.
- Backend API contract changes.
- Persistent archived-ID storage across app restarts beyond existing backend archive persistence.
- Broad sidebar redesign or unrelated chat-history refactors.

## Recommended Approach

Use client-side archive state reconciliation with an explicit active-chat guard.

After a single project history item archive succeeds, the client updates local state first:

1. Hide or remove the archived `chatId` from that workspace's visible history list.
2. Check whether that `chatId` was active before the archive action started.
3. If it was active, activate one blank project chat for the same workspace.
4. If it was not active, keep the pre-archive active conversation selected.
5. Run any panel/history refresh in the background only after local state is stable, and guard refresh code so it cannot auto-open another history item.

This keeps the behavior deterministic and avoids depending on a full history refetch, which can reorder history and trigger unwanted latest-chat activation.

## Desktop/Web Design

Desktop already centralizes the relevant behavior in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`.

The archive path should remain:

- `_archiveProjectChatHistory(ProjectChatHistoryItem item)` handles confirmation, running-chat guard, and the archive API call.
- `_finishProjectChatHistoryArchive(String chatId, int archived, {required String activeChatBeforeArchive})` performs local cleanup and active-chat reconciliation.

`_finishProjectChatHistoryArchive` should be the only desktop method that decides post-archive navigation for a single project history item. Its explicit rule is:

- If `activeChatBeforeArchive == chatId`, call the fresh-chat-after-archive path for the current workspace.
- Otherwise, keep or restore `activeChatBeforeArchive` if it still exists, and do not hydrate or open any other history item.

The method should continue to mark archived IDs with `_markChatHistoryArchived`, remove local chat copies through `_removeLocalChatHistoryById`, and update visible saved history through `_visibleSavedChatHistoryForWorkspace` / `_setSavedChatHistoryForWorkspace`.

Any automatic latest-history activation, including `_activateLatestProjectChatFromHistory`, must not run as a result of explicit archive completion. Background refreshes may update lists, but must preserve the active-chat decision made by `_finishProjectChatHistoryArchive`.

## iOS/Mobile Design

Mobile owns project history state in `clients/flutter/tastecode_ios/lib/src/app/tastecode_ios_home.dart` and renders history rows through the mobile left sidebar and shared sidebar history widgets.

Add a mobile single-item archive flow parallel to desktop:

1. User taps archive on a project history row.
2. Mobile blocks the action when the item is running.
3. Mobile confirms the archive action.
4. Mobile records the normalized workspace path, `chatId`, and whether the archived item is the active project chat.
5. Mobile calls `archiveProjectChatHistory(chatId, cwd: workspacePath)`.
6. On success, mobile removes the item from `_chatHistoryByWorkspace[workspacePath]` or hides it through an in-memory archived-ID set for that workspace.
7. If the archived item was active, mobile clears the active project messages and leaves the user in a blank project chat for that workspace.
8. If the archived item was not active, mobile preserves `_messages`, `_projectMessagesByWorkspace`, `_standaloneChatActive`, and `_activeWorkspacePathOverride`.

Mobile should also guard history refresh races. If a background refresh happens after an archive, the archived `chatId` must not reappear during the same app session. This can be done by mirroring desktop's in-memory archived-ID filtering or by consistently removing the ID after each refresh.

## Data Flow

For a single project history item archive:

1. User taps archive on a project history row.
2. Client blocks the action if the item is running or has live work.
3. Client asks for confirmation with an "Archive chat?" dialog.
4. On confirm, client records:
   - `chatId`
   - normalized `workspacePath`
   - active chat identity before archive
   - whether the active chat is the archived item
5. Client calls `archiveProjectChatHistory(chatId, cwd: workspacePath)`.
6. On success, client removes or hides that `chatId` from the project history list.
7. Client applies the active-chat rule:
   - Archived active chat: show a blank project chat for the same workspace.
   - Archived inactive chat: leave the current conversation unchanged.
8. Client may refresh secondary panels/history in the background after local state is stable. That refresh must not auto-open another chat.

## Edge Cases

### Running or Live Chat

Archive is disabled or rejected. The client shows a running-chat status and makes no history, active-chat, or message changes.

### Archive Failure

The client keeps the sidebar/history and active conversation unchanged. It shows an error status or message such as "archive chat failed".

### Missing Chat

If the backend reports no archive and the chat was only a local/cached item, the client may remove the local item. Otherwise, the client shows a non-fatal "chat not found" status and avoids active-chat rotation.

### History Refresh Races

A background history refresh must not reinsert the just-archived item during the same app session. Desktop should continue using archived-ID filtering. Mobile should add equivalent filtering or remove the archived ID after each refresh.

### Active Chat Archived

The client should reuse one existing blank project chat for the workspace when available. If none exists, it creates a new blank project chat. It must not select the latest remaining history item.

### Inactive Chat Archived

The client should not change the active conversation, scroll position, or focus beyond normal status/toast feedback.

## Testing Plan

### Desktop/Web Tests

Add or update Flutter tests for the project sidebar archive flow:

1. **Inactive project history archive**
   - Given active chat A and sidebar history item B.
   - Archive B.
   - Expect B removed or hidden from the sidebar.
   - Expect active chat A still visible and active.
   - Expect no latest-history auto-activation.

2. **Active project history archive**
   - Given active project chat B.
   - Archive B.
   - Expect B removed or hidden from the sidebar.
   - Expect a blank project chat for the same workspace.
   - Expect no remaining history item is auto-opened.

3. **Archive failure**
   - Simulate API failure.
   - Expect the history row remains.
   - Expect the active chat remains unchanged.

### iOS/Mobile Tests

Add or update Flutter tests for the mobile left sidebar:

1. **Inactive mobile project history archive**
   - Archive a non-active project history item.
   - Expect the row disappears.
   - Expect the current conversation messages remain unchanged.

2. **Active mobile project history archive**
   - Open a project history item, then archive it.
   - Expect the sidebar removes it.
   - Expect the conversation area becomes a blank project chat for the same workspace.

3. **Running item**
   - Running history item archive is disabled or guarded.
   - Expect no archive API call and no state changes.

## Acceptance Criteria

- Single project history item archive works consistently on desktop/web and iOS/mobile.
- A successfully archived project history item disappears immediately from the sidebar.
- Archiving an inactive item leaves the active conversation unchanged.
- Archiving the active item switches to a blank project chat for the same workspace.
- Archive never rotates to the latest, next, or remaining history item.
- Archive never creates duplicate blank chats.
- Standalone history and archive-all behavior are unchanged.
- Existing chat-history and sidebar tests continue to pass.
