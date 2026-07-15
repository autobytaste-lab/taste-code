# Completed History Worked Tab Design

## Problem

When a user opens a completed chat from history, the main conversation should replay the completed assistant turns in a readable structure. Today, completed history can expose assistant output, workforce summaries, tool activity, and status details in ways that feel scattered or inconsistent with the final chat transcript.

Users need each completed assistant turn to show one clear, collapsed `Worked` tab between the user prompt and the assistant's final answer. The tab should summarize visible activity by counts and expand to show the full available chronological activity timeline for that turn.

## Scope

This design covers Flutter-side completed chat history rendering only.

In scope:

- Completed chat history selected/opened from the sidebar or history list.
- Normalizing loaded completed-history records into assistant turns.
- Rendering one `Worked` card/tab for every completed assistant turn.
- Keeping the assistant final response outside the `Worked` card.
- Computing count-focused collapsed labels from visible grouped timeline items.
- Displaying available historical work/activity in chronological order when expanded.
- Quiet fallback behavior for older history with partial or missing activity details.
- Tests for normalization, rendering order, collapse behavior, counts, and live-chat regression boundaries.

Out of scope:

- Changing live/active conversation activity UI.
- Changing active streaming behavior.
- Backend storage migrations.
- Requiring historical backfill for old chats that did not persist detailed activity.
- Persisting per-card expand/collapse state across navigation.
- Redesigning assistant message bubbles beyond their placement relative to `Worked`.

## User-Approved Requirements

The approved behavior is:

- Applies to completed chat history only.
- Every assistant turn has one grouped `Worked` tab/card.
- A turn is determined by user-message boundaries: one user message starts a turn, and everything until the next user message belongs to that turn.
- Multiple assistant messages after one user message remain in the same turn.
- The `Worked` card appears between the user message and assistant response.
- The assistant final response remains outside the `Worked` card as normal main chat content.
- All `Worked` cards are collapsed by default when completed history loads.
- The collapsed `Worked` label prioritizes activity counts.
- Counts reflect visible grouped timeline items, not raw low-level event count.
- The expanded timeline is chronological.
- The expanded timeline shows all available historical work/activity for that turn.
- Missing historical details are omitted quietly without warning text.

Target transcript shape:

```text
User message

Worked card / tab  (collapsed by default)
  collapsed label: activity counts
  expanded body: chronological available activity timeline

Assistant response bubble(s)
```

## Recommended Approach

Use a Flutter-side normalized completed-turn view model.

When a completed chat is loaded, convert raw chat/session records into explicit `CompletedHistoryTurn` objects before rendering. This keeps existing persistence intact while providing a stable model for the completed-history UI.

This approach avoids backend migration risk, keeps the implementation testable, and allows future backend turn persistence without changing the target UI contract.

## Data Model

Add a normalized completed-history turn model, conceptually:

```dart
class CompletedHistoryTurn {
  final ChatMessage? userMessage;
  final List<WorkedTimelineItem> workedTimelineItems;
  final List<ChatMessage> assistantMessages;
  final WorkedCompactCounts compactCounts;
}
```

Supporting model concepts:

```dart
class WorkedTimelineItem {
  final DateTime? timestamp;
  final WorkedTimelineItemKind kind;
  final String title;
  final String? summary;
  final Object? source;
}

class WorkedCompactCounts {
  final int toolCount;
  final int agentCount;
  final int testRunCount;
  final int statusCount;
  final int otherCount;
}
```

Exact field names should follow existing Flutter model conventions, but the separation of responsibilities should remain:

- `CompletedHistoryTurn` owns the user message, worked timeline, assistant response messages, and computed compact counts.
- `WorkedTimelineItem` represents one visible expanded timeline row.
- `WorkedCompactCounts` is computed from visible timeline rows after any grouping/deduplication.

## Turn Boundary Rules

For completed history replay:

```text
One user message starts a turn.
Everything after it until the next user message belongs to that turn.
```

That includes:

- assistant messages
- tool call records
- tool result records
- workforce or agent events
- turn summaries
- status updates
- test or verification events, if available
- file/change activity, if already captured

When a new user message is encountered, the current turn closes and a new turn begins.

If historical records begin with assistant/work activity before any user message, the normalizer may create a turn with `userMessage == null` rather than dropping renderable content. This should be rare and should be handled quietly.

## Assistant Response Rules

The assistant response area is rendered after the `Worked` card.

Rules:

- If there is one assistant final/display message, render it normally.
- If there are multiple assistant final/display messages in the same turn, render them in chronological order after the single `Worked` card.
- Work/status/tool messages must not be duplicated as assistant response bubbles; they belong inside `Worked`.
- The `Worked` card answers, "What happened while preparing this answer?"
- The assistant response bubble answers, "What did the assistant say?"

## Worked Timeline Rules

`workedTimelineItems` should contain the available work/activity for the turn.

The expanded timeline must be chronological using the best available ordering field:

1. Explicit event timestamp.
2. Persisted transcript order or event index.
3. Source-list order as fallback.

Timeline items may include:

- tool calls
- tool results
- workforce/agent activity
- turn summaries
- status changes
- tests or verification events
- file/change summaries when already captured
- other renderable turn-scoped activity

Unknown or unsupported metadata can be ignored quietly if it cannot be safely represented.

## Compact Counts

The collapsed `Worked` label should prioritize counts.

Examples:

```text
Worked • 3 tools • 2 agents • 1 test run
Worked • 1 tool • 4 status updates
Worked • completed
```

Counts must be based on visible grouped timeline items, not raw recorded events. If several low-level events are grouped into one visible timeline row, they count as one visible item in the relevant category.

If no visible timeline items exist, use a minimal fallback such as:

```text
Worked • completed
```

This keeps every assistant turn consistently represented without claiming unavailable activity.

## Normalization Algorithm

When completed history loads, transform raw history records into `CompletedHistoryTurn` values.

Pseudo-code:

```dart
List<CompletedHistoryTurn> normalizeCompletedHistory(List<HistoryRecord> records) {
  final turns = <CompletedHistoryTurn>[];
  CompletedHistoryTurnBuilder? current;

  for (final record in recordsInChronologicalOrder(records)) {
    if (record.isUserMessage) {
      if (current != null) {
        turns.add(current.build());
      }

      current = CompletedHistoryTurnBuilder(userMessage: record.asChatMessage());
      continue;
    }

    current ??= CompletedHistoryTurnBuilder(userMessage: null);

    if (record.isAssistantFinalMessage) {
      current.addAssistantMessage(record.asChatMessage());
    } else if (record.isWorkActivity) {
      current.addWorkedTimelineItem(record.asWorkedTimelineItem());
    } else if (record.isStatusOrSummary) {
      current.addWorkedTimelineItem(record.asWorkedTimelineItem());
    }
  }

  if (current != null) {
    turns.add(current.build());
  }

  return turns;
}
```

Records should be classified into one of these groups:

1. User message.
2. Assistant final/display message.
3. Worked timeline item.
4. Ignored or unsupported metadata.

The normalizer should tolerate partial data and avoid hard failures for older histories with incomplete activity details.

## Rendering Design

The completed history renderer should consume normalized `CompletedHistoryTurn` values instead of directly interleaving raw history records.

For each turn, render:

```text
User message bubble, if present
CompletedHistoryWorkedCard
Assistant response bubble(s)
```

The `CompletedHistoryWorkedCard` should be completed-history-specific, conceptually:

```dart
CompletedHistoryWorkedCard(
  counts: turn.compactCounts,
  timelineItems: turn.workedTimelineItems,
  initiallyExpanded: false,
)
```

Responsibilities:

- Show a collapsed label such as `Worked • 3 tools • 2 agents`.
- Start collapsed.
- Expand/collapse locally.
- Render chronological timeline items when expanded.
- Render an empty/minimal expanded state if no timeline items exist.
- Never include the final assistant answer.

The card should look like part of the conversation but remain secondary to the assistant answer:

- compact height when collapsed
- visually quieter than a main message bubble
- clear expand/collapse affordance
- consistent spacing between user prompt and assistant response
- count-focused label

## Missing Detail Behavior

Older histories may not have detailed activity records.

Behavior:

- Do not show missing-data warnings.
- Do not show placeholder text like "Detailed activity was not saved."
- Render whatever timeline items are available.
- Still render one `Worked` card for the assistant turn.
- Use `Worked • completed` when counts are empty.

If the card is expanded and there are no timeline items, the body may be empty or show a very subtle neutral empty state such as `No recorded activity`. It must not look like an error or warning.

## Live Conversation Boundary

This feature must not change live/active conversation behavior.

Specifically:

- Do not move live work panels into the new completed-history card.
- Do not change active streaming transcript ordering.
- Do not alter current live work/activity UI state.
- Avoid shared state changes that affect active sessions.

Shared rendering primitives may be reused only when they do not change live behavior.

## Testing Plan

Add fast unit tests for the completed-history normalizer.

Coverage:

1. Single simple turn:

```text
user → assistant
```

Expected:

- one normalized turn
- one `Worked` card at render time
- assistant response outside `Worked`
- fallback label `Worked • completed` when no activity exists

2. One user with multiple assistant messages:

```text
user → assistant → assistant
```

Expected:

- one normalized turn
- one `Worked` card
- two assistant messages rendered after `Worked`

3. Work activity between user and assistant:

```text
user → tool → status → workforce → assistant
```

Expected:

- one normalized turn
- timeline contains tool/status/workforce items
- timeline order is chronological
- assistant response outside `Worked`

4. Multiple turns:

```text
user → activity → assistant → user → activity → assistant
```

Expected:

- two normalized turns
- one `Worked` card per assistant turn
- no cross-turn activity leakage

5. Missing detail:

```text
user → assistant
```

Expected:

- `Worked` card still exists
- no missing-data warning
- fallback label is `Worked • completed`

6. Visible grouped counts:

If raw events are grouped into visible timeline rows, counts should reflect visible rows, not raw events.

Add widget tests where feasible:

- `Worked` card appears between user message and assistant response.
- `Worked` card is collapsed by default.
- Tapping expands the card.
- Expanded timeline order is chronological.
- Assistant response remains visible outside the `Worked` card.

Add regression tests or targeted assertions ensuring live conversation behavior is unchanged:

- active/live chat continues to use existing work UI
- streaming assistant behavior is not affected
- completed-history rendering path is gated separately

## Acceptance Criteria

The feature is complete when:

- Opening completed chat history displays each assistant turn as user message, `Worked` card, assistant response.
- Every assistant turn has exactly one `Worked` card.
- `Worked` cards are collapsed by default.
- Collapsed labels prioritize visible activity counts.
- Expanded `Worked` cards show chronological available activity.
- Multiple assistant messages after one user message stay in one turn.
- Missing historical activity details are omitted quietly.
- Live conversation UI behavior is unchanged.

## Implementation Notes

Likely implementation areas in the Flutter client include completed-history loading, chat conversation models, and conversation rendering components under `clients/flutter/tastecode_ui/lib/src/components/conversation` and related runtime model files.

Before implementation, inspect current model names and reuse existing message/activity/workforce widgets where possible. Keep the normalized turn model and tests close to existing runtime chat model helpers so the grouping rules are testable without heavy widget setup.
