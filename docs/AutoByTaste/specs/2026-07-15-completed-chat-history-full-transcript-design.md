# Completed Chat History Full Transcript Design

## Problem

When a user clicks a completed chat in the sidebar, the sidebar item can show a completed task with preview/status/counts that imply assistant, task, tool, or workforce output exists. The main conversation can still open with only the user prompt. This is misleading because the selected completed conversation appears final but omits the completed work output.

## Scope

Fix the Flutter chat-history selection and hydration behavior so a completed sidebar chat does not settle into a prompt-only main transcript when the sidebar summary says assistant/task/tool output exists.

In scope:

- Completed, non-running project chat history items selected from the sidebar.
- Cached conversation details in `_chats` and `ConversationStore`.
- Backend detail/display-state hydration into `ChatConversation`.
- Parsing of assistant/tool/task/workforce history payloads into renderable conversation content.
- Fast regression tests for model completeness and parsing behavior.

Out of scope:

- Visual layout redesign.
- Backend storage format changes unless Flutter-side tests prove the required content is not present in existing backend responses.
- Broad chat-history refactors unrelated to selecting completed history.
- Changes to running-chat immediate reselection semantics.
- Changes to background-chat completion activation policy.

## Success Criteria

When a completed sidebar chat says assistant/task/tool output exists, selecting it must do one of the following:

1. Render the full completed transcript in the main conversation, including assistant text and task/tool/workforce-derived display content.
2. Briefly show or remain in the existing loading/refreshing/error path until complete detail can be hydrated.

It must not permanently show only the user prompt as though that were the complete completed conversation.

Running chats may still open immediately with a local live object even when sidebar counts differ, because stream state can legitimately be ahead of or behind a bounded backend projection.

## Recommended Approach

Use the sidebar history summary as the completeness contract for completed, non-running chats, and add a parser guard for tool/task-only assistant output.

This combines two focused changes:

- Strengthen the cached/detail acceptance rules so prompt-only cached conversations are rejected when the summary says assistant or tool output exists.
- Ensure backend history messages that contain assistant/task/tool/workforce display content are not filtered out only because their plain text is empty.

## Architecture

The fix stays in the Flutter runtime/chat-history layer.

Key units:

- `ProjectChatHistoryItem`: summary source for expected message, user, assistant, tool, status, and running/completed signals.
- `ChatConversation`: renderable main-conversation detail model.
- `taste_code_home_chat_history.dart`: selection, cached-detail lookup, hydration, display-state refresh, activation, and error handling.
- `runtime_chat_conversation.dart`: pure completeness and reconciliation helpers that can be tested without widget-heavy app tests.
- `runtime_project_chat_models.dart`: backend history/detail JSON parsing into project chat messages and renderable conversation elements.
- `runtime_models_test.dart`: regression coverage for completeness and parsing invariants.

## Data Flow

When the user selects a completed sidebar chat:

1. Canonicalize the selected chat ID.
2. Check `_chats` for an existing `ChatConversation` in the active workspace.
3. Check `ConversationStore` for a cached hydrated detail.
4. Accept cached detail only if it satisfies the sidebar summary for completed/non-running chats.
5. If cached detail is incomplete, ignore it for activation and hydrate from the backend.
6. Parse the hydrated backend detail into `ChatConversation` messages, display elements, tool feed, and workforce metadata using existing model types.
7. Activate/cache the hydrated detail only when it satisfies the summary, or use the existing load/error path if hydration fails or remains incomplete.
8. Notify active-conversation and summary listeners only for the selected active chat, preserving existing background activation protections.

For running chats, the existing immediate-open exception remains: a live local object with messages can open while a refresh reconciles backend projection in place.

## Completeness Rules

For completed/non-running chats, a conversation detail satisfies the sidebar summary when all applicable expected counts are met:

- If the summary has `messageCount > 0`, `chat.messageCount` must be at least that count.
- If the summary has `userCount > 0`, `chat.userCount` must be at least that count.
- If the summary has `assistantCount > 0`, `chat.assistantCount` must be at least that count.
- If the summary has `toolCount > 0`, the rendered chat must expose tool/task content through `toolFeed`, assistant display elements, workforce metadata, or another existing renderable representation counted by the model.
- A chat with only one user prompt does not satisfy a completed summary that reports assistant or tool output.

For running/live chats, preserve the current exception that allows local live conversations with messages to open even when counts do not yet match the sidebar summary.

## Parser Requirements

History parsing must keep assistant/task/tool/workforce output renderable even when the assistant message has little or no plain text.

A project chat message should be considered displayable when it has any of these forms:

- Non-empty user or assistant text.
- Renderable `displayElements` such as tool, reasoning, or text elements.
- Structured tool-call/tool-result content that existing adapters can display.
- Workforce/team metadata attached to an assistant turn.

Tool-only assistant messages must not be dropped solely because `text` is empty or resembles a standalone tool payload.

## Error Handling

If backend detail fetch fails, keep the existing chat load-failed/error behavior.

If backend detail fetch succeeds but the result is incomplete compared with the completed sidebar summary:

- Do not cache it as a complete hydrated active detail.
- Do not replace a fuller cached conversation with the incomplete result.
- Do not leave the selected main conversation permanently showing only the prompt.
- Emit diagnostic debug logs with expected versus actual message/user/assistant/tool counts.

If parser conversion sees unknown structured payloads, it should preserve safe renderable content rather than silently dropping the whole assistant turn.

## Testing Plan

Add fast tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart` for these invariants:

1. A completed sidebar summary with assistant or tool count rejects a prompt-only `ChatConversation`.
2. A completed sidebar summary accepts a full `ChatConversation` containing the user prompt plus assistant/tool/workforce output.
3. A running sidebar summary still permits a local live chat to open even when summary counts exceed local counts.
4. Project chat parsing keeps tool-only or task-style assistant payloads displayable.
5. Reconciliation and cache paths do not replace a fuller completed conversation with a prompt-only detail.

Add an app-state or widget-level test only if the pure model tests cannot cover the selected-chat activation behavior.

## Risks and Mitigations

- Risk: stricter completeness gating could delay opening legitimate short completed chats.
  - Mitigation: apply strict assistant/tool checks only when the sidebar summary explicitly reports assistant or tool output.

- Risk: running chats could regress if summary counts are treated as authoritative during live streaming.
  - Mitigation: preserve the existing running/live exception.

- Risk: tool payload parsing could expose raw payload text instead of a clean display element.
  - Mitigation: prefer existing `ConversationElement` and tool parser display adapters; preserve raw text only as a safe fallback when dropping it would hide completed work.

- Risk: a backend response might truly omit completed output even though the summary reports it.
  - Mitigation: keep the existing load/error path and diagnostics, then investigate backend only if tests or logs prove the content is missing before it reaches Flutter.
