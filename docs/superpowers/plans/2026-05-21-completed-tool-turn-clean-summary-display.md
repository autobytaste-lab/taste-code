# Completed Tool Turn Clean Summary Display Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make completed assistant tool turns render as clean compact summaries only, with no visible assistant-detail text or tool-call rows, while preserving running-turn and non-tool assistant behavior.

**Architecture:** Add a completed-tool-turn summary-only branch in `_MessageView` before the normal mixed conversation element renderer runs. The branch builds the existing `TurnActivitySummaryDisplay`, renders `_TurnActivitySummary` with expansion disabled, and skips `_buildConversationElementWidgets` only when a usable completed summary exists.

**Tech Stack:** Flutter/Dart widget code, `flutter_test`, existing TasteCode conversation UI helpers.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
  - Owns regression tests for completed tool-turn display, running tool-turn display, plain assistant messages, and copy behavior.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
  - Owns `_MessageView`, the assistant message rendering boundary where the summary-only branch should live.
- No new files are required.

## Task 1: Update completed-turn widget tests to require summary-only display

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Rename and rewrite the first completed-turn widget test to fail under current behavior**

Replace the first `testWidgets` block named `completed assistant tool turn keeps full conversation chat visible` with this block:

```dart
  testWidgets(
    'completed assistant tool turn shows only compact summary',
    (tester) async {
      final message = _completedToolMessage();

      await tester.pumpWidget(ConversationMessageTestHarness(message: message));
      await tester.pumpAndSettle();

      expect(
          find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
      expect(
        find.textContaining('FULL ASSISTANT MESSAGE remains visible'),
        findsNothing,
      );
      expect(
        find.textContaining('FINAL ASSISTANT MESSAGE remains visible'),
        findsNothing,
      );
      expect(find.byKey(const ValueKey('turn-activity-assistant-summary')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-row')), findsNothing);

      await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
      await tester.pumpAndSettle();

      expect(find.byKey(const ValueKey('tool-row')), findsNothing);
      expect(find.textContaining('RAW_TOOL_RESULT', findRichText: true),
          findsNothing);
    },
  );
```

- [ ] **Step 2: Rewrite the long-final-answer test to assert the long text is hidden**

Replace the `testWidgets('completed assistant tool turn shows long final answer fully', ...)` block with this block:

```dart
  testWidgets('completed assistant tool turn hides long final answer details',
      (tester) async {
    await tester.binding.setSurfaceSize(const Size(800, 1600));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    const tail = 'LAST SENTENCE MUST BE HIDDEN IN SUMMARY ONLY MODE.';
    final longFinalText =
        '${List.filled(80, 'Detailed final answer').join(' ')} $tail';
    final message = _completedToolMessage(finalText: longFinalText);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.text(longFinalText), findsNothing);
    expect(find.textContaining(tail), findsNothing);
  });
```

- [ ] **Step 3: Run the focused test file to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: FAIL. The first rewritten test should fail because completed assistant text is still visible under current implementation.

- [ ] **Step 4: Commit the failing tests**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): require completed tool turns to show summary only" -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
```

Expected: commit succeeds with only the test file staged.

## Task 2: Add the completed tool-turn summary-only render branch

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
- Test: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Add local summary-only calculation before normal element widgets are built**

In `_MessageView.build`, immediately after the existing `fileOnlyActivity` calculation and before `final renderedElementWidgets = ...`, insert this code:

```dart
    final completedToolTurnSummaryOnly = !isUser &&
        message.turnDone &&
        (hasToolActivity || message.tools.isNotEmpty);
    final completedToolTurnActivity = completedToolTurnSummaryOnly
        ? buildTurnActivitySummaryDisplay(
            tools: message.tools.values.toList(growable: false),
            summary: turnSummary,
            workspacePath: workspacePath,
          )
        : null;
    final renderCompletedToolTurnSummaryOnly =
        completedToolTurnActivity != null && completedToolTurnActivity.hasActivity;
```

- [ ] **Step 2: Skip mixed element rendering when the summary-only branch applies**

Replace the start of the existing `renderedElementWidgets` assignment:

```dart
    final renderedElementWidgets = displayElements.isEmpty
        ? <Widget>[]
        : _buildConversationElementWidgets(
```

with this code:

```dart
    final renderedElementWidgets = renderCompletedToolTurnSummaryOnly ||
            displayElements.isEmpty
        ? <Widget>[]
        : _buildConversationElementWidgets(
```

Leave the rest of the `_buildConversationElementWidgets` call unchanged.

- [ ] **Step 3: Render only `_TurnActivitySummary` for completed summary-only turns**

In the assistant message `Column`, locate this block:

```dart
              if (renderedElementWidgets.isNotEmpty) ...[
                const SizedBox(height: 10),
                ...renderedElementWidgets,
              ] else if (!message.turnDone && displayElements.isEmpty) ...[
                const SizedBox(height: 12),
                const _AssistantThinkingLine(),
              ],
```

Replace it with:

```dart
              if (renderCompletedToolTurnSummaryOnly) ...[
                const SizedBox(height: 10),
                _TurnActivitySummary(
                  display: completedToolTurnActivity!,
                  onStopRunningTool: onStopTurn,
                  turnChangeControls: turnChangeControls,
                  assistantText: message.text,
                  assistantPreviewText: '',
                  allowExpandedDetails: false,
                  workspacePath: workspacePath,
                  runtimeBaseUrl: runtimeBaseUrl,
                  onShowArtifactInReview: onShowArtifactInReview,
                  onOpenBrowserTarget: onOpenBrowserTarget,
                  onOpenArtifact: onOpenArtifact,
                ),
              ] else if (renderedElementWidgets.isNotEmpty) ...[
                const SizedBox(height: 10),
                ...renderedElementWidgets,
              ] else if (!message.turnDone && displayElements.isEmpty) ...[
                const SizedBox(height: 12),
                const _AssistantThinkingLine(),
              ],
```

- [ ] **Step 4: Prevent duplicate file-only summaries for summary-only tool turns**

Locate the later file-only block condition:

```dart
              if (fileOnlyActivity != null && fileOnlyActivity.hasActivity) ...[
```

Replace it with:

```dart
              if (!renderCompletedToolTurnSummaryOnly &&
                  fileOnlyActivity != null &&
                  fileOnlyActivity.hasActivity) ...[
```

This ensures a completed tool turn does not render both the new summary-only block and the existing file-only summary block.

- [ ] **Step 5: Run the focused test file and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS. The completed-turn tests should now hide assistant detail text, while running and plain assistant tests still pass.

- [ ] **Step 6: Commit the implementation**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): show completed tool turns as clean summaries" -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart
```

Expected: commit succeeds with only the implementation file staged.

## Task 3: Run nearby regression tests for summary previews and artifacts

**Files:**
- Test: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- Test: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Test: `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart`

- [ ] **Step 1: Run the nearby Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/completed_tool_turn_summary_display_test.dart \
  test/browser_preview_test.dart \
  test/assistant_blurry_reveal_test.dart \
  test/lm_studio_conversation_display_test.dart
```

Expected: PASS. These tests cover completed summary behavior, artifact/image preview behavior, assistant reveal behavior, and LM Studio-specific conversation rendering.

- [ ] **Step 2: If a browser preview test fails because completed summaries no longer expand tool rows, update only the assertion that expects expandable rows for completed tool turns**

Use this replacement pattern only for failing completed-turn expansion assertions. Replace expectations that require `tool-row` or tool-row detail content after tapping a completed summary with assertions that the compact summary remains visible and raw details remain hidden:

```dart
      await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
      await tester.pumpAndSettle();

      expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
      expect(find.byKey(const ValueKey('tool-row')), findsNothing);
      expect(find.textContaining('RAW_TOOL_RESULT', findRichText: true),
          findsNothing);
```

Do not change tests that cover running turns or compact artifact previews unless their expected completed-turn expansion conflicts with the approved summary-only behavior.

- [ ] **Step 3: Re-run the nearby Flutter tests after any necessary assertion updates**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/completed_tool_turn_summary_display_test.dart \
  test/browser_preview_test.dart \
  test/assistant_blurry_reveal_test.dart \
  test/lm_studio_conversation_display_test.dart
```

Expected: PASS.

- [ ] **Step 4: Commit any regression test updates**

If Task 3 changed test files, run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): align summary regressions with clean completed turns" -- \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart
```

Expected when files changed: commit succeeds. Expected when no files changed: skip this step.

## Task 4: Final verification and review

**Files:**
- Verify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
- Verify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Run Dart formatting on touched Dart files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format \
  lib/src/components/conversation_message.dart \
  test/completed_tool_turn_summary_display_test.dart \
  test/browser_preview_test.dart \
  test/assistant_blurry_reveal_test.dart \
  test/lm_studio_conversation_display_test.dart
```

Expected: formatter completes. It may report unchanged files for tests that were not modified.

- [ ] **Step 2: Run the focused test file one final time**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 3: Inspect the diff for accidental scope creep**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff -- \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart
```

Expected: diff only changes completed tool-turn display behavior and related tests. It should not alter runtime event ingestion, stored message data, copy helper behavior, or non-tool assistant rendering.

- [ ] **Step 4: Commit final formatting changes if formatting changed files after previous commits**

Run this only if `git status --short` shows formatting-only changes in touched files:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "chore(ui): format completed tool summary changes" -- \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart
```

Expected when formatting changed files: commit succeeds. Expected when no files changed: skip this step.

## Self-Review

- Spec coverage: Task 1 updates tests for completed summary-only display, hidden assistant details, hidden tool rows, running turns, plain assistant turns, and copy behavior. Task 2 implements the `_MessageView` summary-only branch, disables expansion, and preserves fallback rendering when no usable summary exists. Task 3 checks nearby artifact/reveal/LM Studio regressions. Task 4 verifies formatting, tests, and scope.
- Placeholder scan: The plan avoids placeholder markers, vague future-work instructions, unspecified functions, and undefined helper names. Every code change references existing classes and functions already present in the codebase.
- Type consistency: `completedToolTurnActivity` is a nullable `TurnActivitySummaryDisplay`, and it is only passed to `_TurnActivitySummary` when `renderCompletedToolTurnSummaryOnly` proves it is non-null and active. Existing Dart flow analysis should promote it inside the guarded branch.
