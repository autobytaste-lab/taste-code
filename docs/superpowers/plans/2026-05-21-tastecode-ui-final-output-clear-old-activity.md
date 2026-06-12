# TasteCode UI Final Output Clears Old Activity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When a completed assistant turn has final assistant output, TasteCode UI should show that final output clearly and remove stale activity/tool UI from the visible message body. Running turns still show live activity; completed turns with no final text can still show a compact activity summary.

**Architecture:** Keep runtime message data unchanged. Add a presentation-only decision in `_MessageView` that detects completed assistant turns with final answer text after tool activity. For that state, render the final assistant text path and suppress old turn activity summaries, expandable tool rows, streaming cursors, and duplicate file-only activity. Reuse existing `displayElements`, `message.turnDone`, `message.tools`, and `TurnToolSummary` data so the change stays local to the Flutter conversation presentation layer.

**Tech Stack:** Flutter/Dart widget code, existing TasteCode conversation UI helpers, `flutter_test`.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
  - Owns regression coverage for completed tool turns that have final assistant text.
  - Verifies old activity is cleared from the visible final answer state.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
  - Owns `_MessageView`, the assistant message rendering boundary.
  - Adds the completed-final-output display decision and suppresses stale activity blocks.
- Optional modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
  - Add a helper only if the `_MessageView` condition becomes hard to read or needs reuse in tests.

Do not modify runtime models, backend payloads, or stored conversation history.

## UX Rules

- While an assistant turn is running, keep the existing live mixed rendering: assistant preface, current activity summary, and streaming cursor.
- After the turn completes and final assistant text exists, show the final assistant answer clearly.
- In that completed-final state, do not show stale activity summaries, expandable tool rows, raw tool output, or old running status UI.
- If a completed tool turn has no final assistant text, keep the compact activity summary as the fallback visible result.
- Plain completed assistant turns without tools continue to render normally.
- Copy response should continue to copy the assistant answer, not raw tool output.

## Task 1: Add failing widget coverage for final output clearing old activity

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Update the completed tool turn fixture to model pre-tool text, tool activity, and final text**

Keep `_completedToolMessage` as the shared helper, but make sure it creates this sequence:

```dart
final message = ChatMessage.assistant('', turnDone: false);
message.appendText('OLD ASSISTANT ACTIVITY CONTEXT should be hidden');
message.upsertTool(_tool(output: 'RAW_TOOL_RESULT should stay hidden'));
message.appendText(finalText);
message.markTurnDone();
```

Use a default `finalText` such as:

```dart
'FINAL ASSISTANT OUTPUT should be clear'
```

- [ ] **Step 2: Replace the current completed-turn visibility expectation**

Replace the test that expects the completed assistant tool turn to keep the full conversation visible with a test named:

```dart
completed assistant tool turn clears old activity when final output is visible
```

Expected assertions:

```dart
expect(find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
    findsOneWidget);
expect(find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'), findsNothing);
expect(find.byKey(const ValueKey('turn-activity-summary')), findsNothing);
expect(find.byKey(const ValueKey('turn-activity-assistant-summary')),
    findsNothing);
expect(find.byKey(const ValueKey('tool-row')), findsNothing);
expect(find.textContaining('RAW_TOOL_RESULT', findRichText: true),
    findsNothing);
```

- [ ] **Step 3: Add a long final answer regression**

Keep or rewrite the long-answer test so it proves the final answer is still fully visible after old activity is removed:

```dart
expect(find.textContaining('Detailed final answer'), findsOneWidget);
expect(find.textContaining(tail), findsOneWidget);
expect(find.byKey(const ValueKey('turn-activity-summary')), findsNothing);
```

- [ ] **Step 4: Preserve running and fallback behavior tests**

Keep the existing running-turn test:

```dart
expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
expect(find.textContaining('Live assistant preface remains visible'),
    findsOneWidget);
```

Add or keep a completed-tool-without-final-text test:

```dart
final message = ChatMessage.assistant('', turnDone: false);
message.upsertTool(_tool());
message.markTurnDone();

expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
expect(find.byKey(const ValueKey('tool-row')), findsNothing);
```

- [ ] **Step 5: Run the focused test and confirm failure before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: FAIL because completed final-output turns still render the activity summary and/or old assistant context.

## Task 2: Add the completed-final-output display decision

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
- Optional modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`

- [ ] **Step 1: Identify final text after tool activity**

Inside `_MessageView.build`, after `displayElements`, `hasToolActivity`, and `turnSummary` are available, derive a local boolean for completed final output:

```dart
final hasFinalAssistantTextAfterActivity = displayElements.any(
  (element) =>
      element.kind == ConversationElementKind.text &&
      element.text.trim().isNotEmpty,
);
final clearOldActivityForFinalOutput =
    !isUser &&
    message.turnDone &&
    hasToolActivity &&
    hasFinalAssistantTextAfterActivity;
```

If this condition is too broad because it includes pre-tool text, replace it with a small helper that walks `displayElements` in order and returns true only when a non-empty text element appears after the first tool element.

- [ ] **Step 2: Suppress stale activity summary rendering**

Update the `fileOnlyActivity` condition so completed final-output turns do not render a duplicate summary:

```dart
final fileOnlyActivity = !clearOldActivityForFinalOutput &&
        shouldRenderStandaloneTurnSummary(
          summary: turnSummary,
          hasToolActivity: hasToolActivity,
          toolLoopCount: toolLoopCount,
        )
    ? buildTurnActivitySummaryDisplay(
        tools: const [],
        summary: turnSummary,
      )
    : null;
```

- [ ] **Step 3: Render only text elements for completed final-output turns**

Before calling `_buildConversationElementWidgets`, create the list passed into the renderer:

```dart
final visibleDisplayElements = clearOldActivityForFinalOutput
    ? displayElements
        .where((element) => element.kind == ConversationElementKind.text)
        .toList(growable: false)
    : displayElements;
```

Use `visibleDisplayElements` instead of `displayElements` in `_buildConversationElementWidgets`.

- [ ] **Step 4: Prevent turn summary injection in the final-output path**

When calling `_buildConversationElementWidgets`, pass no tool summary for the cleared final-output state:

```dart
turnSummary:
    clearOldActivityForFinalOutput ? null : hasToolActivity ? turnSummary : null,
showAssistantTextInTurnSummary: false,
allowExpandedToolDetails: !clearOldActivityForFinalOutput,
```

Keep `selectableText: message.turnDone` unchanged.

- [ ] **Step 5: If pre-tool assistant context still appears, narrow to the final text segment**

If Task 1 still sees old assistant context, replace the Step 3 filtering with a helper that keeps only text elements after the last tool element:

```dart
List<ConversationElement> finalTextElementsAfterLastTool(
  List<ConversationElement> elements,
) {
  var lastToolIndex = -1;
  for (var i = 0; i < elements.length; i++) {
    if (elements[i].kind == ConversationElementKind.tool) {
      lastToolIndex = i;
    }
  }
  if (lastToolIndex < 0) {
    return elements;
  }
  return elements
      .skip(lastToolIndex + 1)
      .where((element) =>
          element.kind == ConversationElementKind.text &&
          element.text.trim().isNotEmpty)
      .toList(growable: false);
}
```

Place the helper in `presentation_helpers.dart` only if tests need direct coverage; otherwise keep it private near `_MessageView`.

## Task 3: Verify focused behavior and nearby regressions

**Files:**
- Test: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
- Test: `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart`
- Test: `clients/flutter/tastecode_ui/test/conversation_cheap_streaming_test.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [ ] **Step 1: Run the focused completed-turn test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run nearby renderer tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/lm_studio_conversation_display_test.dart \
  test/conversation_cheap_streaming_test.dart \
  test/browser_preview_test.dart
```

Expected: PASS. If a failure expects completed activity rows to remain visible next to a final answer, update only that assertion to match the new clear-final-output rule. Do not weaken running-turn expectations.

- [ ] **Step 3: Run analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only known unrelated warnings. Record any unrelated failures in the implementation summary.

## Task 4: Final validation checklist

- [ ] Completed assistant turn with final output shows the final answer and hides old activity.
- [ ] Completed assistant turn with no final output still shows a compact activity summary.
- [ ] Running assistant turn still shows live activity and the streaming cursor.
- [ ] Raw tool output and expandable tool rows remain hidden from the final-output display.
- [ ] Plain assistant messages without tools are unchanged.
- [ ] Copy response contains assistant text only and does not include raw tool output.

## Risks

- Some tests currently encode the older behavior that completed tool turns keep activity visible. Update those tests only where they conflict with the new UX rule.
- Filtering all text elements may keep old pre-tool assistant context. If that happens, use the after-last-tool helper so only final assistant output remains.
- LM Studio display uses `dedupeRepeatedText` and reasoning block behavior. Verify it separately so final answer rendering does not regress.

