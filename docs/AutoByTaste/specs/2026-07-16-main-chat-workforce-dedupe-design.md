# Main Chat Workforce Summary Dedupe Design

Date: 2026-07-16

## Problem

The main chat conversation can show multiple duplicate `worked for {time}` workforce cards while a background or running assistant turn is active. This happens in the active chat UI, not in the completed-history worked tab.

The current main-chat workforce projection is built by `turnWorkSummariesForChat(ChatConversation chat)` in `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_workforce_scope.dart`:

1. add `chat.activeAssistant` when it has workforce data;
2. scan `chat.messages` for assistant messages with workforce data;
3. skip the scanned message only when it is identical to the active assistant or matches `_chatMessagesRepresentSameBackendMessage`.

Recent refresh/reselection work intentionally preserves live `activeAssistant` state. During refresh, a backend projection of the same running assistant turn can also remain in `chat.messages`. That projection may not match the live active assistant by object identity, backend id, sequence number, exact text, reasoning, or `startedAt`, so `turnWorkSummariesForChat` emits more than one summary for the same logical running turn.

## Goals

- Show only one `worked for {time}` card for the active running assistant turn in the main chat conversation/workforce panel.
- Preserve distinct historical/completed workforce summaries in the main chat when they represent separate turns.
- Avoid changing completed-history worked-tab behavior.
- Avoid risky changes to refresh/reconcile logic unless the source-level projection fix proves insufficient.
- Add focused regression tests for active-turn duplicate workforce summaries.

## Non-goals

- Redesign workforce card UI.
- Change completed-history worked-card rendering.
- Change general chat message transcript rendering.
- Rework chat hydration or reconciliation beyond what is necessary for this bug.

## Selected approach

Dedupe the main-chat workforce summaries at the source, inside `turnWorkSummariesForChat`.

The function should continue to prefer `chat.activeAssistant` for the running turn, then scan `chat.messages` for additional assistant workforce summaries. While scanning, it should skip message-backed workforce summaries that are likely duplicate projections of the active assistant's running work, even when strict backend identity does not match.

This is lower risk than modifying reconciliation because it targets the exact projection used by the affected UI. It also keeps completed-history code paths unchanged.

## Alternatives considered

### State-level reconciliation cleanup

Update `reconcileRefreshedChatInPlace`, `_rebindRefreshedActiveAssistant`, or nearby helpers so duplicate active-assistant projections never remain in `chat.messages`.

This would clean the underlying state, but it is riskier because reconciliation already handles partial windows, local-only user prompt preservation, live stream preservation, and stale refresh avoidance. A mistake here could drop transcript messages or regress recent chat reselection fixes.

### Widget-level collapse

Leave `turnWorkSummariesForChat` unchanged and collapse duplicate cards in the workforce panel widget.

This would hide the visual symptom, but it leaves duplicate data in the projection and risks duplicate behavior in any other consumer of `turnWorkSummariesForChat`. It is also less direct to unit test than the data helper.

## Design

Add a focused helper in `runtime_chat_workforce_scope.dart`, for example:

```dart
bool _messageDuplicatesActiveWorkSummary(
  ChatMessage message,
  ChatMessage activeAssistant,
)
```

`turnWorkSummariesForChat` will skip a scanned assistant message when any existing strict condition is true:

- `identical(message, activeAssistant)`;
- `_chatMessagesRepresentSameBackendMessage(message, activeAssistant)`;

or when the new active-workforce duplicate helper returns true.

The new helper is display-projection-specific. It must not replace `_chatMessagesRepresentSameBackendMessage`, because strict message identity is used by reconciliation and ordering code that should remain conservative.

## Duplicate detection rules

The helper should only dedupe when the evidence points to the same active running turn:

1. both messages are assistant messages;
2. the active assistant has non-empty workforce data;
3. the scanned message has non-empty workforce data;
4. the active assistant is still running, or the chat is busy/running when the helper is called through `turnWorkSummariesForChat`;
5. there is no strong backend identity conflict:
   - if both messages have non-empty different ids, keep both;
   - if both messages have non-zero different sequence numbers, keep both;
6. the workforce data overlaps strongly enough to be considered the same work:
   - same direct workforce source, or
   - overlapping tracked agent/team identifiers, or
   - overlapping active agent labels when stable ids are unavailable.

If the helper cannot confidently determine duplication, it should keep the scanned message. The safe fallback is to show an extra real historical summary rather than hide a separate turn.

## Data flow after the change

1. The active assistant receives live workforce updates.
2. A refresh/reselection may leave a refreshed projection of the same turn in `chat.messages`.
3. `turnWorkSummariesForChat` emits the active assistant summary first.
4. While scanning `chat.messages`, it skips strict duplicates and active-workforce projection duplicates.
5. The main chat UI receives one active workforce summary for the running turn.
6. Separate completed/historical assistant messages with different workforce identity remain visible.

## Testing plan

Add unit tests around `turnWorkSummariesForChat` in the Flutter test suite.

Required scenarios:

1. **Active assistant only**
   - `chat.activeAssistant` has non-empty workforce.
   - `chat.messages` does not include that object.
   - The result contains one active summary.

2. **Identical active assistant in messages**
   - `chat.activeAssistant` is also present in `chat.messages`.
   - The result contains one summary.

3. **Duplicate refreshed projection without matching id/seq**
   - Active assistant is running and has workforce.
   - `chat.messages` contains another assistant message with empty id/seq, different `startedAt`, and overlapping workforce.
   - The result contains one summary.

4. **Different completed historical workforce turn**
   - Active assistant is running with workforce A.
   - `chat.messages` contains a completed assistant with workforce B.
   - The result contains two summaries.

5. **Different backend identities are preserved**
   - Active assistant and scanned message both have non-empty different ids, or non-zero different seq values.
   - The result contains two summaries.

6. **Completed/non-running active assistant does not suppress history incorrectly**
   - When the active assistant is done or the chat is no longer busy, real historical summaries are preserved unless strict identity already says they are the same message.

## Acceptance criteria

- The main chat conversation/workforce panel shows a single `worked for {time}` counter for one active running assistant turn.
- Completed-history worked tab behavior is unchanged.
- Separate historical workforce turns still appear when they are genuinely different turns.
- Regression tests cover duplicate active assistant projections with missing strict backend identity.
- The change is limited to the workforce summary projection and tests unless implementation discovers a narrower necessary supporting helper.

## Implementation notes

- Prefer adding the duplicate predicate near `turnWorkSummariesForChat` to keep the behavior discoverable.
- Keep strict backend message identity unchanged.
- Prefer workforce-level overlap using existing `RuntimeWorkforce` / agent fields before introducing new model state.
- If the existing workforce model lacks a clean way to compare agents, implement a private helper that extracts stable comparable tokens from available fields.
