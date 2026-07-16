# Completed History Final Response Dedupe Design

## Goal

Fix the completed chat history rendering bug where a completed assistant turn can show redundant assistant activity between the **Worked** card and the canonical final assistant response. The completed history view should show work details in the Worked card and the final assistant response once, below that card.

## Context

Recent completed-history work added a `Worked` card for completed turns. The current rendering path is:

1. `_CompletedHistoryTurnView` renders the user prompt.
2. `_CompletedHistoryTurnView` renders `_CompletedHistoryWorkedCard` when the turn has worked items.
3. `_CompletedHistoryTurnView` renders assistant messages with `completedHistoryFinalResponseOnly: true`.

`CompletedConversationTurnSegments` already owns the split between work transcript elements and final response elements. The bug indicates that canonical final response text can still be treated as work/activity text, so it can be displayed around the Worked card while the assistant row also displays the canonical final response.

## Recommended Approach

Strengthen completed-turn segmentation in the domain helper rather than patching individual widgets.

`CompletedConversationTurnSegments.fromElements(..., finalText: message.text)` should enforce this invariant:

> For completed assistant turns, `finalText` is the canonical final response. Text elements equivalent to that canonical response are final-output content, not work transcript content.

This keeps the responsibility centralized in the existing segmentation layer. The Worked card can continue consuming `segments.workTranscriptElements`, and assistant rows can continue consuming `segments.visibleFinalResponseElements(finalText: message.text)`.

## Alternatives Considered

### Patch only the Worked card transcript builder

`_completedHistoryWorkedTranscriptElements` could skip text elements whose trimmed text equals `message.text`.

This is small and direct, but it duplicates segmentation rules in a widget helper and leaves other completed-history consumers vulnerable to the same semantic leak.

### Patch completed-history rendering order or widget visibility

`_CompletedHistoryTurnView` could detect and suppress duplicate assistant text widgets between Worked and final answer.

This is brittle because the UI layer would need to know which text is activity and which text is final response. It also makes future rendering changes harder to reason about.

## Architecture

### Domain segmentation

Update `clients/flutter/tastecode_ui/lib/src/domain/completed_conversation_turn_segments.dart` so `completedWorkTranscriptElementsBeforeFinalOutput(...)` can exclude canonical final response text from work transcript extraction.

The implementation should use a small helper that compares normalized text:

- trim leading and trailing whitespace;
- require exact normalized equality with the canonical final response;
- avoid fuzzy or substring matching.

Exact matching avoids hiding legitimate work notes that happen to share phrases with the final answer.

### UI rendering

Keep the completed-history rendering structure unchanged:

- `_CompletedHistoryWorkedCard` renders work transcript and tool/ask/reasoning activity from `workTranscriptElements`.
- assistant message rows render only `visibleFinalResponseElements(...)` when `completedHistoryFinalResponseOnly` is true.

No visual redesign or layout change is required.

## Data Flow

1. A completed history chat hydrates a `ChatMessage`.
2. `ChatMessage.text` contains the backend's canonical final assistant response.
3. `ChatMessage.displayElements` can include streamed text, reasoning, tool calls, asks, and stale or duplicate final text.
4. `CompletedConversationTurnSegments.fromElements(...)` computes:
   - `finalOutputElements`, for final-response fallback behavior;
   - `workTranscriptElements`, excluding canonical final response text;
   - `hasWorkTranscript`, based on meaningful reasoning, tool, or ask activity.
5. The Worked card receives only activity elements.
6. The assistant row receives one final response, preferring `ChatMessage.text`.

## Edge Cases

- If a text element exactly equals the canonical final response after trimming, it is excluded from the work transcript.
- Empty text remains excluded from the work transcript.
- Duplicate text cleanup behavior should remain intact.
- If `finalText` is empty, existing fallback behavior should continue; text after the last tool can still provide final-output fallback.
- Reasoning, tool, and ask elements remain eligible for the Worked card.
- The fix should not remove useful pre-final activity text unless that text exactly equals the canonical final response.

## Testing Plan

Add or adjust tests in `clients/flutter/tastecode_ui/test/completed_history_worked_card_test.dart`:

1. Pure segmentation regression:
   - Build elements with work text, a tool, and a text element equal to `finalText`.
   - Assert `workTranscriptElements` excludes the canonical final response.
   - Assert `visibleFinalResponseElements(finalText: ...)` returns one final response element.

2. Completed-history collapsed replay regression:
   - Build a completed assistant message whose `text` is the canonical final response and whose `elements` also contain that same final response text.
   - Render `ConversationSurfaceTestHarness(completedHistoryReplay: true, ...)`.
   - Assert the final response appears exactly once and below the Worked card.

3. Completed-history expanded Worked regression:
   - Expand the Worked card.
   - Assert genuine activity/tool details are visible.
   - Assert the canonical final response still appears only once, in the assistant answer row.

If the single-message completed tool summary path shows similar duplication, add focused coverage in `completed_tool_turn_summary_display_test.dart`. Otherwise, keep the change scoped to completed-history replay tests.

## Validation

Run focused Flutter tests:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_history_worked_card_test.dart test/completed_tool_turn_summary_display_test.dart
```

If model-level regressions appear, include:

```bash
flutter test test/runtime_models_test.dart
```

## Out of Scope

- Backend JSONL or history API changes.
- Visual redesign of the Worked card.
- Changing how tools, asks, or reasoning blocks render.
- New auto-expand or collapse behavior.
- Broad fuzzy matching between activity text and final answer text.

## Spec Self-Review

- Placeholder scan: no placeholder requirements remain.
- Internal consistency: the architecture, data flow, and tests all route through the existing segmentation domain.
- Scope check: this is one focused frontend rendering fix with bounded tests.
- Ambiguity check: canonical-final matching is defined as exact equality after trimming, not substring or fuzzy matching.
