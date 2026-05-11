# Fix tastecode_ui Chat History Message Switching

Date: 2026-05-11

## Goal

Fix the `tastecode_ui` chat history behavior so opening saved chat history displays that chat's saved messages, and switching between history items does not lose previously loaded messages. The fix is limited to `clients/flutter/tastecode_ui` and does not require backend or API changes.

## Current Problem

The chat pane can lose or fail to display conversation messages when the user switches between chat history items. The likely cause is a single current message list being cleared or overwritten during history selection/hydration instead of keeping message detail per conversation.

## Scope

In scope:

- Update `tastecode_ui` chat state to keep messages per chat id.
- Load saved chat detail from the existing `/api/chat-history/:chatId` endpoint on first open.
- Reuse cached messages when switching back to an already opened chat.
- Preserve a non-empty unsaved/new chat as a local draft while viewing saved history.
- Keep existing "New Chat" behavior that clears the active view and starts fresh.
- Add widget tests for history loading, switching, race safety, new chat clearing, and failure isolation.

Out of scope:

- Backend/runtime API changes.
- Persistent local storage across app restarts.
- Applying the fix to `tastecode_ios` in this implementation cycle.
- Refactoring unrelated chat, composer, or right-panel behavior.

## Recommended Approach

Use a lightweight per-chat cache inside the existing `tastecode_ui` chat/home state.

Alternative approaches considered:

1. Always reload from runtime on every history click. This is simpler but slower, worse offline, and does not provide instant restoration when switching back.
2. Promote a broader `ConversationStore` model across clients. This is cleaner long term but is a larger refactor with more risk for this targeted bug fix.
3. Keep a narrow per-chat cache in `tastecode_ui`. This is the recommended approach because it fixes the user-facing issue with minimal API/backend risk and focused tests.

## Architecture

The chat UI will treat each conversation as a separate state entry keyed by chat id. The active chat pane renders the entry identified by the active chat id.

State additions or equivalent model fields:

- `_activeChatId`: the currently visible conversation id.
- `_messagesByChatId`: maps chat ids to hydrated message lists.
- `_hydratingChatIds`: tracks chat ids currently loading.
- `_chatHydrationErrors`: maps chat ids to load errors.
- A local draft id constant such as `__draft__` for unsaved/new chat messages.

Saved chats use their runtime `chatId`. The unsaved/new chat uses the local draft id only when it has at least one user message.

The existing single `_messages` list should no longer be the durable source of truth across history switches. It can either be replaced by active-map lookup or kept as a derived/current view, but the per-chat map must own retained message detail.

## Data Flow

### Selecting a saved history item

1. Before switching, preserve the current unsaved/new chat if it has at least one user message by copying its messages into the draft entry.
2. Set `_activeChatId` to the selected history item's `chatId`.
3. If `_messagesByChatId[chatId]` exists, render it immediately.
4. If it does not exist, mark that `chatId` as hydrating and fetch `/api/chat-history/:chatId` through the existing API client.
5. Convert returned detail messages to `ChatMessage`, store them in `_messagesByChatId[chatId]`, clear that chat's loading/error state, and render them if the chat is still active.
6. Never clear cached messages for other chats because the active chat changed.

### Sending a message

Outgoing user messages and streaming assistant responses append to the active chat's message list. For a new chat, the active id remains the draft key unless the existing runtime behavior establishes a real chat id. This design does not add new chat-id creation semantics.

### New Chat action

The New Chat action resets the active view to a clean draft and preserves the existing expectation that the visible conversation is cleared. Empty placeholder state does not create a draft entry.

## Error Handling and Edge Cases

### Hydration errors

If loading a saved chat fails, keep the selected chat active and show an inline error or empty state for that chat. Do not clear previously cached messages for any other chat. Tapping the same history item again may retry hydration if no cached messages are available.

### Rapid switching and async races

Each fetch result is associated with the requested `chatId`. When a result returns, it writes only to `_messagesByChatId[chatId]`. The visible pane updates only if that `chatId` still equals `_activeChatId`. This prevents a slower previous request from overwriting a newer active conversation.

### History refresh

Refreshing chat history summaries can update titles/previews/statuses without dropping cached detail messages. Cached detail is in-memory only and may be lost when the app state is recreated.

## Testing Plan

Add or update Flutter widget tests in `clients/flutter/tastecode_ui/test/widget_test.dart` or a focused chat-history widget test using the existing fake runtime client pattern.

Required test cases:

1. Opening a saved history item renders its saved user and assistant messages.
2. Switching chat 1 → chat 2 → chat 1 preserves chat 1's cached messages and does not lose display state.
3. Rapid switching is race-safe: if chat 1 returns after chat 2, chat 2 remains visible while chat 1 is only cached.
4. New Chat still clears the active view and shows the clean start/empty prompt behavior.
5. A hydration failure for one chat does not wipe cached messages for another chat.

## Acceptance Criteria

- In `tastecode_ui`, selecting a history item displays that saved chat's messages.
- Switching away from and back to a previously opened history item restores its messages from local cache without loss.
- Rapid async history switches cannot cause stale responses to overwrite the active chat pane.
- A failed history detail load is isolated to that chat and does not clear other cached chats.
- New Chat behavior remains compatible with existing tests and expectations.
- The implementation passes the relevant Flutter tests for `tastecode_ui`.
