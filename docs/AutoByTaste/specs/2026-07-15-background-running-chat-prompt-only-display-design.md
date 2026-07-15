# Background Running Chat Prompt-Only Display Fix Design

Date: 2026-07-15

## Problem

When a chat is running in the background and the user clicks its sidebar entry, the conversation display can show only the original user prompt. The sidebar can already know the turn is running or has updated summary state, but the main conversation pane does not show the backend/display-state assistant turn content that should be available for that chat.

Expected behavior: selecting a background-running chat should show the user prompt plus the latest available assistant/turn transcript from the backend display-state refresh. It must not remain as a prompt-only conversation when refreshed state includes assistant, tool, or active-turn messages.

This is a narrower follow-up to the broader running-chat reselection design in `docs/AutoByTaste/specs/2026-07-14-running-chat-reselection-design.md`.

## Root-Cause Hypothesis

The relevant Flutter paths are:

- `_refreshChatDisplayState` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- `reconcileRefreshedChatInPlace` in `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- helper merge/dedupe functions in `runtime_chat_conversation.dart`
- `ConversationStore` detail/cache behavior in `clients/flutter/tastecode_ui/lib/src/data/runtime_conversation_store.dart`

The likely failure mode is:

1. The inactive/background chat keeps or restores a local `ChatConversation` whose `messages` list contains only the optimistic/local user prompt.
2. Sidebar/display-state refresh knows the backend has a running turn and can return a latest projection containing assistant or turn messages.
3. Reconciliation prioritizes preserving the existing prompt-only object, or avoids replacing a cached/hydrated object, but does not merge the refreshed assistant/turn messages into that object.
4. The active conversation pane remains bound to the existing object, so the user sees only the prompt even though refreshed backend state has more displayable content.

The fix should preserve the valid invariant from the broader reselection work — do not replace a live canonical object with a detached copy — while ensuring refreshed backend messages are merged into prompt-only or incomplete existing conversations.

## Design

Use `reconcileRefreshedChatInPlace` as the central fix point.

When existing chat state is prompt-only or otherwise missing assistant/tool/turn messages and refreshed display-state contains additional messages, reconciliation should:

1. keep the existing `ChatConversation` object identity;
2. merge refreshed messages into `existing.messages`;
3. update matching messages by backend identity (`seq`, then `id`);
4. insert genuinely new refreshed messages in deterministic order;
5. rebind `existing.activeAssistant` to the message object inside `existing.messages`;
6. update running/status/tool-feed metadata from refreshed state;
7. avoid duplicating the local user prompt if refreshed state contains the same prompt with backend identity.

### Prompt-Only Existing Chat Detection

A chat should be considered incomplete/prompt-only for this bug when all of these are true:

- `existing.messages` is not empty;
- every existing message is a user message, or every non-user message is empty/non-displayable;
- at least one existing user message has non-empty text;
- `refreshed.messages` contains at least one displayable non-user message, active assistant message, or tool/turn-related content.

The implementation does not need a separate public API if the same behavior naturally falls out of the merge helper. The key requirement is that this case must take the merge path, not the preserve-only path.

### Merge Rules

Message identity and ordering should follow existing conventions:

1. If both messages have positive `seq`, they represent the same backend message when `seq` matches.
2. Else, if both messages have non-empty `id`, they represent the same backend message when `id` matches.
3. Else, local-only user prompts may match refreshed user prompts by normalized text, but only for duplicate cleanup. Do not collapse two backend-identified user messages solely because their text is the same.
4. Refreshed messages with matching identity replace or update the existing message in place/list position.
5. Refreshed messages with no match are inserted by positive `seq` when possible, otherwise appended by timestamp/list order.
6. After merging, local-only duplicate prompts are removed when a refreshed/backend-identified copy exists.

### Display-State Partial Window Guard

Display-state refresh can be a bounded/latest window. The fix must not regress the broader reselection behavior:

- If existing has a fuller transcript and refreshed is partial/truncated, preserve older existing messages.
- Still merge refreshed messages that are new or newer versions of existing messages.
- Do not replace `existing.messages` wholesale with `refreshed.messages` when refreshed has `hasMoreBefore == true` or fewer messages than `totalBackendMessages`.

This means the prompt-only bug is not solved by blindly trusting display-state over existing state. It is solved by merging display-state into the existing canonical object.

### Active Assistant Rebinding

After merging refreshed messages:

- If `refreshed.activeAssistant` is non-null, find the corresponding message in `existing.messages` by `seq`, `id`, or fallback message identity.
- Set `existing.activeAssistant` to that in-list object.
- If no corresponding in-list object exists, insert the refreshed active assistant into `existing.messages` and bind to the inserted object.

This prevents the UI from observing an active assistant object that is detached from the displayed transcript.

### Status and Runtime Metadata

When backend/display-state reports the chat is running:

- `existing.busy` should be true.
- `existing.status` should reflect the refreshed status when non-empty.
- `activeTurnDone`, `activeInput`, queued inputs, active skills, and tool feed should be updated from refreshed state where existing local state is not more authoritative.

When backend/display-state reports not running:

- use existing idle finalization behavior (`markConversationRuntimeIdle`) after merging final refreshed messages;
- do not clear transcript content.

## Testing Strategy

Add fast Flutter/Dart tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart` near the existing chat conversation restore/reconciliation tests.

Required regression tests:

1. **Prompt-only running chat merges refreshed assistant content**
   - Existing chat has only a local user prompt and running status.
   - Refreshed display-state has the same prompt plus an assistant message or active assistant.
   - After `reconcileRefreshedChatInPlace`, the same existing object contains both prompt and assistant content.
   - The duplicate local prompt is not rendered twice.

2. **Prompt-only chat binds active assistant into displayed messages**
   - Refreshed state has `activeAssistant`.
   - After reconcile, `existing.activeAssistant` is `same(existing.messages.last)` or otherwise same as the corresponding in-list message.

3. **Partial display-state does not downgrade a fuller transcript**
   - Existing has older messages plus active turn.
   - Refreshed has `hasMoreBefore == true` and only latest messages.
   - After reconcile, older existing messages remain while refreshed latest content is merged.

4. **Backend-identified prompt replaces local-only duplicate**
   - Existing prompt has no `id` and `seq == 0`.
   - Refreshed prompt has same text with backend `id` or positive `seq`.
   - After reconcile, only one prompt is present, preferably the backend-identified prompt.

5. **Running metadata remains running after merge**
   - Backend reports `running == true`.
   - After reconcile, `busy` and status still communicate running state; the chat is not marked idle accidentally.

If these pure tests pass but the UI still reproduces the bug, add a state-level test around `_refreshChatDisplayState` or extract a small helper for choosing/cache-updating `ConversationDetail` so the active selected chat receives the reconciled object.

## Implementation Plan

1. Add failing model tests for prompt-only existing conversation plus refreshed assistant/active-turn content.
2. Strengthen `_mergeRefreshedMessagesIntoExistingWindow` or the surrounding `reconcileRefreshedChatInPlace` path so it inserts missing refreshed assistant/turn messages even when preserving an existing canonical object.
3. Ensure local-only prompt dedupe runs after both full replacement-style reconciliation and partial-window merge reconciliation.
4. Rebind `activeAssistant` after merge.
5. Verify `_refreshChatDisplayState` stores the reconciled object in `ConversationStore` and notifies active conversation listeners when the selected chat is active.
6. Run targeted Flutter tests, then a broader `runtime_models_test.dart` run.

## Scope

In scope:

- Flutter client reconciliation logic;
- display-state refresh merge behavior;
- active assistant rebinding;
- local-only prompt dedupe;
- model tests for prompt-only background-running chat selection.

Out of scope:

- visual redesign of the chat UI or sidebar;
- changing provider streaming protocols;
- changing backend persistence format;
- implementing full chat hydration as the default selection behavior unless reconciliation cannot access required data.

## Success Criteria

- Selecting a background-running chat no longer shows only the user prompt when refreshed state includes assistant/turn content.
- The selected conversation pane displays the latest available assistant/turn messages from display-state refresh.
- No duplicate user prompt appears when backend catches up.
- A fuller existing transcript is not replaced by a truncated display-state window.
- Active assistant state points to the displayed message object.
- Existing running-chat reselection tests continue to pass.
