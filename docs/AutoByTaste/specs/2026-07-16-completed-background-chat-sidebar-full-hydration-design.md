# Completed Background Chat Sidebar Full Hydration Design

## Problem

A background chat can finish while it is not the visible conversation. Later, when the user clicks that completed chat in the sidebar, the main conversation sometimes displays only the original user message. The sidebar item indicates a completed task, but the restored conversation omits the assistant final answer and any tool or worked output.

The confirmed failing case is: the background task is already fully completed before the sidebar item is clicked. The expected result is the normal full chat transcript: user prompt, assistant final answer, and available tool/work cards.

## Scope

Fix the Flutter chat-history selection and hydration behavior for completed, non-running sidebar chats.

In scope:

- Completed background chats selected from the sidebar after completion.
- Cached `ConversationDetail` entries and `_chats` entries that may contain only a prompt.
- The user-driven sidebar selection/hydration path in `taste_code_home_chat_history.dart`.
- Pure model helpers that decide whether a cached completed detail is sufficient for display.
- Reconciliation safeguards that prevent one-message projections from replacing fuller completed transcripts.
- Regression tests for cached-detail sufficiency and completed-chat selection behavior.

Out of scope:

- Visual redesign of the conversation view, sidebar, or completed history tabs.
- Changes to the completed history “Worked” card layout.
- New sidebar notifications or badges.
- Backend changes unless client-side tests prove full hydration cannot retrieve the assistant output.
- Broad chat-state refactoring unrelated to completed sidebar selection.

## Success Criteria

When the user clicks a completed background chat in the sidebar, the main conversation must not settle into a final prompt-only transcript if summary or backend metadata indicates assistant, tool, or additional message content exists.

A selected completed chat should either:

1. render the full normal transcript, including user prompt, assistant final answer, and available tool/work content; or
2. remain in the existing loading/error path until a full detail can be hydrated.

It must not silently treat an incomplete one-message cached detail as the complete completed conversation.

## Recommended Approach

Use explicit sidebar selection as a stronger signal than passive background refresh. Passive refresh may cache bounded display-state details for status and summaries. A user click on a completed chat must verify that the cached detail is display-sufficient before activation. If the cached detail is incomplete, the selection path should force or await full hydration from history before notifying the active conversation as restored.

This should be implemented as a small focused fix:

- Add or reuse a pure helper that answers whether a completed cached detail is sufficient for explicit activation.
- Apply that helper in the sidebar selection path before activating a cached chat.
- Preserve existing passive background refresh behavior, but do not let passive prompt-only details masquerade as complete selected conversations.
- Keep reconciliation non-destructive so fuller completed transcripts are never downgraded to prompt-only projections.

## Architecture

The fix stays in the Flutter runtime/chat state layer.

Primary units:

- `taste_code_home_chat_history.dart`: owns sidebar selection, history hydration, cached-detail lookup, display-state refresh, and active chat updates.
- `runtime_conversation_store.dart`: stores active and inactive hydrated `ConversationDetail` entries.
- `runtime_chat_conversation.dart`: owns pure chat completeness and reconciliation helpers.
- `runtime_conversation_summary.dart` and related history models: provide summary counts and completed/running signals used to judge expected content.
- `runtime_models_test.dart`: hosts fast regression coverage for the pure model behavior.

The key architectural rule is:

> A passive cached detail may support summaries and background status, but explicit completed-chat selection requires a complete-enough hydrated detail.

## Data Flow

When the user selects a completed sidebar chat:

1. Canonicalize the selected chat ID.
2. Read the sidebar/history summary and any cached detail from `_chats` or `ConversationStore`.
3. If the chat is still running, preserve the existing live-chat behavior.
4. If the chat is completed/non-running, evaluate cached detail sufficiency before activation.
5. If cached detail is sufficient, activate it immediately.
6. If cached detail is insufficient, do not render it as the final conversation. Start or await the full hydration path.
7. Convert the hydrated backend/history detail into a `ChatConversation` with assistant text, tool feed, display elements, and workforce/work summaries preserved.
8. Activate the hydrated detail only after it satisfies completed-chat expectations, or use the existing load/error behavior if hydration fails.
9. Notify active conversation listeners only for the selected active chat.

## Cached Detail Sufficiency Rules

For a completed/non-running selected chat, a cached detail is insufficient when it only contains a user prompt while available metadata says more content exists.

The helper should consider these signals:

- `running` is false or terminal status indicates completion.
- The cached detail has one message and that message is from the user.
- The sidebar summary, history item, or display-state metrics report `messageCount > 1`.
- The summary reports `assistantCount > 0`.
- The summary reports `toolCount > 0`.
- The summary or parsed detail indicates workforce, task, or worked output exists.

A genuinely one-message completed chat remains valid if summary metadata also says there is only one user message and no assistant/tool/work output. The client should not invent assistant output; it should only refuse to trust a one-message cache when metadata indicates missing content.

If practical, `ConversationDetail` can carry provenance or completeness metadata, such as whether it came from full history hydration versus bounded display-state refresh. This is optional if existing counts and summaries are enough to make the decision reliably.

## Reconciliation Safety

`reconcileRefreshedChatInPlace(...)` should continue to preserve fuller transcripts. For completed chats, it must not replace a fuller conversation with a one-message display-state projection. If a bounded projection has only the user prompt and the existing chat has assistant/tool output, keep the fuller existing chat and update only safe metadata such as status, title, counts, or model route.

This is a safety net; the main guarantee should come from explicit selection refusing incomplete cached details.

## Error Handling and Fallbacks

If full hydration succeeds, the completed chat renders as a normal restored conversation.

If full hydration fails, use the existing hydration error path. Do not silently present the one-message cached detail as if it were the complete completed conversation.

If full hydration succeeds but still returns only one user message while the sidebar summary says assistant/tool/additional output exists, treat it as incomplete for activation and log expected versus actual counts for diagnosis. Backend changes should only be considered after this client-side path proves the persisted detail is unavailable.

Passive background refreshes should remain opportunistic. They may update status, counts, or cache details without surfacing new user-facing errors.

## Testing Plan

Add focused tests that capture the regression:

1. A completed summary with `messageCount > 1`, `assistantCount > 0`, or `toolCount > 0` rejects a cached prompt-only detail for explicit activation.
2. A genuinely one-message completed summary accepts a one-message user-only detail.
3. A full completed transcript with user prompt plus assistant output is accepted.
4. Reconciliation does not downgrade a fuller completed transcript to a prompt-only projection.
5. The selection/hydration path, either through a lightweight state test or extracted pure decision helper, ensures that clicking a completed background chat with incomplete cache triggers full hydration before active conversation restoration.

If private Flutter state boundaries make a widget/state test expensive, extract the decision logic into a small pure helper and cover it directly in `runtime_models_test.dart`.

## Risks and Mitigations

- Risk: legitimate one-message completed chats could be delayed unnecessarily.
  - Mitigation: reject one-message cached details only when metadata indicates assistant, tool, work, or additional messages exist.

- Risk: running chat reselection behavior regresses.
  - Mitigation: keep the current running/live exception and apply strict sufficiency checks only to completed/non-running selection.

- Risk: passive background refresh stops updating sidebar state.
  - Mitigation: keep passive refresh behavior intact; only explicit activation is stricter.

- Risk: backend history truly lacks the assistant output.
  - Mitigation: preserve existing error behavior and add diagnostics before considering backend changes.

## Spec Self-Review

- Completion scan: no unfinished markers or vague implementation notes remain.
- Internal consistency: the architecture, data flow, sufficiency rules, and tests all focus on completed sidebar selection after background completion.
- Scope check: this is a single focused Flutter chat-state fix with tests; backend and visual changes are out of scope unless client evidence requires them.
- Ambiguity check: prompt-only caches are rejected only when metadata indicates missing assistant/tool/work/additional message content.
