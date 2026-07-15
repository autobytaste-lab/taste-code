# Hide Old Activity Behind Worked-For Summary Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Qualifying completed assistant turns render `Worked for …` before the final answer, with old assistant/tool activity hidden until the worked-for row is expanded.

**Architecture:** Keep `ChatMessage` as the transcript source and implement the display split in the conversation UI. `_MessageView` identifies the final answer and work transcript, `_TurnActivitySummary` renders the worked-for disclosure, and `_buildConversationElementWidgets` remains the reusable renderer for expanded transcript details. Normal running and non-qualifying completed turns continue through the existing mixed rendering path.

**Tech Stack:** Flutter/Dart, `flutter_test`, TasteCode conversation UI components under `clients/flutter/tastecode_ui/lib/src/components/conversation`.

---

## File structure

- Modify `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
  - Add/adjust focused widget tests for collapsed ordering, hidden old tool chips, and expansion behavior.
- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
  - Ensure completed worked-for mode renders the standalone summary before final output widgets.
  - Ensure final output widgets are the only collapsed transcript widgets.
  - Keep existing live/non-qualifying branches unchanged.
- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart`
  - Keep the worked-for summary row as the disclosure owner for expanded transcript content.
  - Ensure the collapsed row is not duplicated when expanded transcript details render tool rows.
- Modify `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart`
  - Only if needed, preserve the `showCollapsedRowWhenExpanded` path used by expanded transcript rendering.

## Current implementation notes

At plan time, `_MessageView.build` already computes:

```dart
final completedFinalOutputElements =
    _completedFinalOutputElementsAfterLastTool(
  displayElements,
  finalText: message.text,
);
final completedWorkTranscriptElements =
    _completedWorkTranscriptElementsBeforeFinalOutput(
  displayElements,
  finalOutputElements: completedFinalOutputElements,
);
final hasCompletedWorkTranscript =
    _hasCompletedWorkTranscript(completedWorkTranscriptElements);
```

It also computes `finalChangeSummaryWidget` and renders `renderedElementWidgets` before that widget. The desired collapsed order requires the worked-for summary widget to render before `renderedElementWidgets` when `hasCompletedWorkTranscript` is true.

---

### Task 1: Add failing tests for collapsed worked-for ordering and hidden old tool activity

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Add a widget-position helper near the existing test helpers**

Add this helper after `_completedExpandableEditToolMessage()` and before `void main()`:

```dart
double _topOf(WidgetTester tester, Finder finder) {
  expect(finder, findsOneWidget);
  return tester.getTopLeft(finder).dy;
}
```

- [ ] **Step 2: Strengthen the collapsed worked-for test**

In the test named `completed qualifying tool turn shows worked-for duration while collapsed`, keep the existing expectations and add these assertions after `expect(find.text('Worked for 1m 24s'), findsOneWidget);`:

```dart
    expect(find.textContaining('echo visible'), findsNothing);

    final summaryTop = _topOf(tester, find.text('Worked for 1m 24s'));
    final finalAnswerTop = _topOf(
      tester,
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
    );
    expect(summaryTop, lessThan(finalAnswerTop));
```

This proves the collapsed state is exactly summary-first, final-answer-second, with old tool-call chip text hidden.

- [ ] **Step 3: Add a regression test for the old bad layout**

Add this test after `completed qualifying tool turn shows worked-for duration while collapsed`:

```dart
  testWidgets(
      'collapsed worked-for summary owns old assistant and tool activity',
      (tester) async {
    final message = _completedWorkedForTranscriptMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.text('Worked for 1m 24s'), findsOneWidget);
    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
      findsOneWidget,
    );
    expect(find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'), findsNothing);
    expect(find.textContaining('THINKING DETAIL'), findsNothing);
    expect(find.textContaining('echo visible'), findsNothing);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);

    final summaryTop = _topOf(tester, find.text('Worked for 1m 24s'));
    final finalAnswerTop = _topOf(
      tester,
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
    );
    expect(summaryTop, lessThan(finalAnswerTop));
  });
```

- [ ] **Step 4: Run the focused tests and verify the new ordering assertion fails before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart --plain-name 'completed qualifying tool turn shows worked-for duration while collapsed'
```

Expected before implementation: FAIL because the final answer currently renders above the worked-for row, so `summaryTop` is not less than `finalAnswerTop`.

- [ ] **Step 5: Commit the failing tests**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git commit -m "test: cover worked-for summary collapsed ordering"
```

---

### Task 2: Render completed worked-for summary before final answer

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
- Test: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Introduce a local worked-for mode flag in `_MessageView.build`**

In `conversation_message.dart`, after `final finalChangeSummaryWidget = ...;`, add:

```dart
    final workedForSummaryActive =
        finalChangeSummaryWidget != null && hasCompletedWorkTranscript;
```

- [ ] **Step 2: Use the flag in `_AssistantTurnStatusLine`**

Replace the inline expression:

```dart
                        compactWorkSummaryActive:
                            finalChangeSummaryWidget != null &&
                                hasCompletedWorkTranscript,
```

with:

```dart
                        compactWorkSummaryActive: workedForSummaryActive,
```

- [ ] **Step 3: Reorder children so worked-for summary renders before final answer only in worked-for mode**

In the assistant message `Column`, replace this block:

```dart
                if (renderedElementWidgets.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  ...renderedElementWidgets,
                ] else if (!message.turnDone &&
                    _turnIsAwaitingFirstContent(visibleDisplayElements)) ...[
                  const SizedBox(height: 12),
                  const _AssistantThinkingLine(),
                ],
                if (finalChangeSummaryWidget != null) ...[
                  SizedBox(height: renderedElementWidgets.isNotEmpty ? 10 : 12),
                  finalChangeSummaryWidget,
                ],
```

with:

```dart
                if (workedForSummaryActive) ...[
                  const SizedBox(height: 12),
                  finalChangeSummaryWidget!,
                  if (renderedElementWidgets.isNotEmpty) ...[
                    const SizedBox(height: 10),
                    ...renderedElementWidgets,
                  ],
                ] else ...[
                  if (renderedElementWidgets.isNotEmpty) ...[
                    const SizedBox(height: 10),
                    ...renderedElementWidgets,
                  ] else if (!message.turnDone &&
                      _turnIsAwaitingFirstContent(visibleDisplayElements)) ...[
                    const SizedBox(height: 12),
                    const _AssistantThinkingLine(),
                  ],
                  if (finalChangeSummaryWidget != null) ...[
                    SizedBox(
                      height: renderedElementWidgets.isNotEmpty ? 10 : 12,
                    ),
                    finalChangeSummaryWidget,
                  ],
                ],
```

This changes only qualifying completed worked-for turns. Existing non-worked-for final change summaries remain below rendered elements.

- [ ] **Step 4: Run the two focused worked-for tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart --plain-name 'completed qualifying tool turn shows worked-for duration while collapsed'
flutter test test/completed_tool_turn_summary_display_test.dart --plain-name 'collapsed worked-for summary owns old assistant and tool activity'
```

Expected: both PASS.

- [ ] **Step 5: Run Dart analyzer on the changed file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze lib/src/components/conversation/conversation_message.dart
```

Expected: `No issues found!`

- [ ] **Step 6: Commit the ordering implementation**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart
git commit -m "fix: show worked-for summary before final answer"
```

---

### Task 3: Verify expansion still reveals old activity without duplicate collapsed tool chips

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
- Modify if failing: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart`
- Modify if failing: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart`

- [ ] **Step 1: Strengthen the existing expansion test**

In the test named `tapping worked-for row reveals chronological reasoning and tool details`, keep the existing expectations and add these assertions after `expect(find.textContaining('echo visible'), findsOneWidget);`:

```dart
    expect(find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'), findsOneWidget);

    final summaryTop = _topOf(tester, find.text('Worked for 1m 24s'));
    final finalAnswerTop = _topOf(
      tester,
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
    );
    expect(summaryTop, lessThan(finalAnswerTop));
```

This proves expansion reveals the hidden old assistant activity while preserving summary-before-answer order.

- [ ] **Step 2: Run the expansion test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart --plain-name 'tapping worked-for row reveals chronological reasoning and tool details'
```

Expected: PASS. If it fails with two `echo visible` widgets, continue to Step 3. If it passes, skip to Step 5.

- [ ] **Step 3: Ensure expanded transcript rendering suppresses duplicate collapsed chip rows**

In `conversation_activity.dart`, inside `_TurnActivitySummaryState` where completed work transcript calls `_buildConversationElementWidgets`, confirm the call includes:

```dart
                  allowExpandedToolDetails: true,
                  expandToolActivityDetails: true,
                  showCollapsedRowWhenExpanded: false,
```

In `conversation_markdown.dart`, confirm `_buildConversationElementWidgets` accepts:

```dart
  bool showCollapsedRowWhenExpanded = true,
```

and passes it into `_TurnActivityChips`:

```dart
        showCollapsedRowWhenExpanded: showCollapsedRowWhenExpanded,
```

If any line is missing, add exactly those lines in the existing argument lists.

- [ ] **Step 4: Re-run analyzer on the transcript rendering files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze lib/src/components/conversation/conversation_activity.dart lib/src/components/conversation/conversation_markdown.dart
```

Expected: `No issues found!`

- [ ] **Step 5: Commit the expansion regression coverage and any needed rendering fix**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart
git commit -m "test: cover worked-for expanded transcript disclosure"
```

If no production files changed in this task, the commit should include only the test file.

---

### Task 4: Preserve non-worked-for and running behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
- Test: existing focused suite

- [ ] **Step 1: Add a non-qualifying ordering guard**

Add this test near the existing `completed assistant tool turn without file changes keeps inline activity summary` test:

```dart
  testWidgets('non-worked-for completed tool turn keeps inline activity before final text',
      (tester) async {
    final message = _completedToolMessage(withFileChanges: false);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.text('Worked for 1m 24s'), findsNothing);
    expect(find.textContaining('echo visible'), findsOneWidget);
    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
      findsOneWidget,
    );
  });
```

This protects the non-qualifying path from being accidentally converted to worked-for mode.

- [ ] **Step 2: Run the non-qualifying guard**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart --plain-name 'non-worked-for completed tool turn keeps inline activity before final text'
```

Expected: PASS.

- [ ] **Step 3: Run the existing running-turn tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart --plain-name 'running assistant tool turn keeps live mixed rendering'
flutter test test/completed_tool_turn_summary_display_test.dart --plain-name 'running assistant tool turn does not use completed summary reveal'
```

Expected: both PASS.

- [ ] **Step 4: Commit the guard test**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git commit -m "test: preserve non-worked-for tool turn rendering"
```

---

### Task 5: Final verification and cleanup

**Files:**
- Verify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart`
- Verify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Run analyzer on changed conversation files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze lib/src/components/conversation/conversation_message.dart lib/src/components/conversation/conversation_activity.dart lib/src/components/conversation/conversation_markdown.dart
```

Expected: `No issues found!`

- [ ] **Step 2: Run the full focused widget suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: all tests in the file PASS.

- [ ] **Step 3: Inspect the final diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff -- clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
```

Expected: the diff only changes worked-for summary ordering/disclosure behavior and focused tests. It should not include unrelated log files or generated Flutter build output.

- [ ] **Step 4: Commit final cleanup if Step 3 reveals uncommitted changes**

If `git diff --stat` shows remaining intended source/test changes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git commit -m "fix: hide old activity behind worked-for summary"
```

If there are no remaining intended source/test changes, do not create an empty commit.

- [ ] **Step 5: Report completion**

Report:

```text
Implemented worked-for collapsed disclosure cleanup.
Verified with:
- dart analyze lib/src/components/conversation/conversation_message.dart lib/src/components/conversation/conversation_activity.dart lib/src/components/conversation/conversation_markdown.dart
- flutter test test/completed_tool_turn_summary_display_test.dart
```

Also mention any unrelated modified files left in the working tree, especially `logs/*`, without adding them to commits.

---

## Self-review

- Spec coverage: Tasks 1-2 cover collapsed summary-first rendering and hiding old assistant/tool activity. Task 3 covers expansion and duplicate tool-label prevention. Task 4 covers running and non-qualifying behavior. Task 5 covers verification and cleanup.
- Placeholder scan: no incomplete-marker text or vague implementation placeholders are present.
- Type consistency: all referenced helpers and widgets match current names observed in the codebase: `_MessageView`, `_TurnActivitySummary`, `_buildConversationElementWidgets`, `completedFinalOutputElements`, `completedWorkTranscriptElements`, `hasCompletedWorkTranscript`, `finalChangeSummaryWidget`, and `showCollapsedRowWhenExpanded`.
