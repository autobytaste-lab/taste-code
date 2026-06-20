# Completed Tool Turn Summary-Only Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Completed assistant turns with tool calls render as compact summary-only turns, and copy response matches the visible summary.

**Architecture:** Keep raw message data unchanged and add an explicit summary-only render/copy path in the Flutter conversation presentation layer. `_MessageView` decides when a completed assistant tool turn should bypass the normal mixed element renderer, while `_TurnActivitySummary` gains an option to disable expanded raw tool details for that path.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode conversation UI components and presentation helpers.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
  - Add summary-only eligibility and compact copy/preview helpers.
  - Keep existing `formatChatMessageCopyText` behavior for non-tool turns.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`
  - Add an `allowExpandedDetails` flag to `_TurnActivitySummary` and `TurnActivitySummaryTestHarness`.
  - Disable tap expansion and raw tool rows when false.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
  - Route completed assistant tool turns through `_TurnActivitySummary` only.
  - Use compact summary copy text for the copy button.
- Create: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
  - Widget/helper tests for summary-only rendering, hidden details, streaming behavior, non-tool behavior, and compact copy text.

---

### Task 1: Add failing coverage for completed tool turns

**Files:**
- Create: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Create the failing test file**

Create `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart` with this content:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeTool _tool({
  String id = 'tool-1',
  String name = 'bash',
  bool running = false,
  bool isError = false,
  String output = 'SECRET_RAW_TOOL_RESULT should stay hidden',
}) {
  return RuntimeTool(
    id: id,
    name: name,
    input: '{"command":"echo hidden"}',
    output: output,
    isError: isError,
    running: running,
  );
}

ChatMessage _completedToolMessage() {
  final message = ChatMessage.assistant(
    'FULL ASSISTANT MESSAGE should stay hidden',
    turnDone: true,
  );
  message.appendText('FULL ASSISTANT MESSAGE should stay hidden');
  message.upsertTool(_tool());
  message.appendText('FINAL ASSISTANT MESSAGE should stay hidden');
  message.markTurnDone();
  return message;
}

void main() {
  testWidgets(
      'completed assistant tool turn renders compact summary only and hides raw details',
      (tester) async {
    final message = _completedToolMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining('FULL ASSISTANT MESSAGE'), findsNothing);
    expect(find.textContaining('FINAL ASSISTANT MESSAGE'), findsNothing);
    expect(find.textContaining('SECRET_RAW_TOOL_RESULT'), findsNothing);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(find.textContaining('SECRET_RAW_TOOL_RESULT'), findsNothing);
  });

  testWidgets('running assistant tool turn keeps live mixed rendering',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('Live assistant preface remains visible while running.');
    message.upsertTool(_tool(running: true, output: ''));

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining('Live assistant preface remains visible'),
        findsOneWidget);
  });

  testWidgets('assistant turn without tools keeps normal assistant text',
      (tester) async {
    final message = ChatMessage.assistant(
      'Plain assistant response remains visible.',
      turnDone: true,
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsNothing);
    expect(find.textContaining('Plain assistant response remains visible'),
        findsOneWidget);
  });

  test('summary-only copy text matches compact visible summary', () {
    final message = _completedToolMessage();
    final copyText = formatChatMessageCopyText(message);

    expect(copyText, contains('Ran'));
    expect(copyText, contains('bash'));
    expect(copyText, isNot(contains('FULL ASSISTANT MESSAGE')));
    expect(copyText, isNot(contains('FINAL ASSISTANT MESSAGE')));
    expect(copyText, isNot(contains('SECRET_RAW_TOOL_RESULT')));
  });
}
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: FAIL. At least the first test should fail because completed tool turns still render assistant text and/or allow expanded tool rows. The copy test should fail because `formatChatMessageCopyText(message)` still uses `message.copyText`.

- [ ] **Step 3: Commit the failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover completed tool turn summary display"
```

---

### Task 2: Add summary-only presentation helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
- Test: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Add helper functions near `formatChatMessageCopyText`**

In `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`, insert these helpers immediately before `String formatChatMessageCopyText(ChatMessage message)`:

```dart
bool shouldRenderCompletedToolTurnSummaryOnly(
  ChatMessage message,
  List<ConversationElement> displayElements,
) {
  if (message.role != MessageRole.assistant || !message.turnDone) {
    return false;
  }
  return displayElements.any(
    (element) => element.kind == ConversationElementKind.tool && element.tool != null,
  );
}

TurnActivitySummaryDisplay buildCompletedToolTurnSummaryDisplay(
  ChatMessage message, {
  String workspacePath = '',
}) {
  final tools = message.tools.values.toList(growable: false);
  final summary = message.turnSummary ??
      (tools.isEmpty
          ? null
          : buildTurnToolSummary(tools, workspacePath: workspacePath));
  return buildTurnActivitySummaryDisplay(
    tools: tools,
    summary: summary,
    workspacePath: workspacePath,
  );
}

String completedToolTurnSummaryAssistantPreview(ChatMessage message) {
  final text = message.copyText.trim();
  if (text.isEmpty) {
    return '';
  }
  return previewText(text, max: 220);
}

String completedToolTurnSummaryCopyText(
  ChatMessage message, {
  String workspacePath = '',
}) {
  final display = buildCompletedToolTurnSummaryDisplay(
    message,
    workspacePath: workspacePath,
  );
  final lines = <String>[];
  final label = display.collapsedLabel.trim();
  if (label.isNotEmpty) {
    lines.add(label);
  } else if (display.hasActivity) {
    lines.add('Completed tool activity');
  }
  final assistantPreview = completedToolTurnSummaryAssistantPreview(message);
  if (assistantPreview.isNotEmpty) {
    lines.add(assistantPreview);
  }
  return lines.join('\n').trimRight();
}
```

- [ ] **Step 2: Route assistant copy through the helper**

Replace the existing assistant branch in `formatChatMessageCopyText`:

```dart
  return message.copyText.trimRight();
```

with:

```dart
  if (shouldRenderCompletedToolTurnSummaryOnly(
    message,
    message.displayElements,
  )) {
    return completedToolTurnSummaryCopyText(message).trimRight();
  }
  return message.copyText.trimRight();
```

- [ ] **Step 3: Run the focused test and verify copy coverage improves**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart --plain-name "summary-only copy text matches compact visible summary"
```

Expected: PASS for the copy test after this task. Rendering tests may still fail.

- [ ] **Step 4: Run formatter**

```bash
dart format /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
```

Expected: files formatted without errors.

- [ ] **Step 5: Commit helper changes**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add completed tool turn summary helpers"
```

---

### Task 3: Prevent summary expansion from showing raw tool rows

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`
- Test: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Add `allowExpandedDetails` to the test harness**

In `TurnActivitySummaryTestHarness`, add a constructor parameter and field:

```dart
    this.allowExpandedDetails = true,
```

and:

```dart
  final bool allowExpandedDetails;
```

Pass it into `_TurnActivitySummary`:

```dart
      allowExpandedDetails: allowExpandedDetails,
```

- [ ] **Step 2: Add `allowExpandedDetails` to `_TurnActivitySummary`**

In `_TurnActivitySummary`, add a constructor parameter with a default:

```dart
    this.allowExpandedDetails = true,
```

and add the field:

```dart
  final bool allowExpandedDetails;
```

- [ ] **Step 3: Gate expansion behavior**

In `_TurnActivitySummaryState.build`, replace:

```dart
    final hasExpandedDetails =
        display.tools.isNotEmpty || display.changedFiles.isNotEmpty;
```

with:

```dart
    final hasExpandedDetails = widget.allowExpandedDetails &&
        (display.tools.isNotEmpty || display.changedFiles.isNotEmpty);
```

This keeps existing behavior by default, but lets the summary-only message path suppress expanded details.

- [ ] **Step 4: Run existing summary tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/lm_studio_conversation_display_test.dart --plain-name "local provider tool details stay on one line"
```

Expected: PASS. This proves default expansion still works for existing harness usage.

- [ ] **Step 5: Run formatter and commit**

```bash
dart format /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: allow compact turn summaries without expansion"
```

---

### Task 4: Render completed tool turns through summary-only path

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
- Test: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Compute summary-only state before copy text**

In `_MessageView.build`, after `hasToolActivity`, `toolLoopCount`, and `turnSummary` have been computed, replace:

```dart
    final copyText = formatChatMessageCopyText(message);
```

with:

```dart
    final summaryOnlyToolTurn = shouldRenderCompletedToolTurnSummaryOnly(
      message,
      displayElements,
    );
    final summaryOnlyDisplay = summaryOnlyToolTurn
        ? buildCompletedToolTurnSummaryDisplay(
            message,
            workspacePath: workspacePath,
          )
        : null;
    final summaryOnlyAssistantPreview = summaryOnlyToolTurn
        ? completedToolTurnSummaryAssistantPreview(message)
        : '';
    final copyText = summaryOnlyToolTurn
        ? completedToolTurnSummaryCopyText(
            message,
            workspacePath: workspacePath,
          )
        : formatChatMessageCopyText(message);
```

- [ ] **Step 2: Skip normal element rendering for summary-only turns**

Replace the `renderedElementWidgets` assignment:

```dart
    final renderedElementWidgets = displayElements.isEmpty
        ? const <Widget>[]
        : _buildConversationElementWidgets(
```

with:

```dart
    final renderedElementWidgets = summaryOnlyToolTurn || displayElements.isEmpty
        ? const <Widget>[]
        : _buildConversationElementWidgets(
```

Keep the existing arguments to `_buildConversationElementWidgets` unchanged.

- [ ] **Step 3: Render the compact summary-only body before normal rendered elements**

In the assistant message `Column`, immediately after the status/copy `Row` block and before:

```dart
              if (renderedElementWidgets.isNotEmpty) ...[
```

insert:

```dart
              if (summaryOnlyDisplay != null && summaryOnlyDisplay.hasActivity) ...[
                const SizedBox(height: 10),
                _TurnActivitySummary(
                  display: summaryOnlyDisplay,
                  onStopRunningTool: onStopTurn,
                  turnChangeControls: turnChangeControls,
                  assistantText: message.text,
                  assistantPreviewText: summaryOnlyAssistantPreview,
                  allowExpandedDetails: false,
                  workspacePath: workspacePath,
                  runtimeBaseUrl: runtimeBaseUrl,
                  onShowArtifactInReview: onShowArtifactInReview,
                  onOpenBrowserTarget: onOpenBrowserTarget,
                  onOpenArtifact: onOpenArtifact,
                ),
              ] else if (summaryOnlyToolTurn) ...[
                const SizedBox(height: 10),
                const Text(
                  'Completed tool activity',
                  style: TextStyle(
                    color: tcMuted,
                    fontSize: tcToolCallFontSize,
                    fontWeight: tcAppFontWeight,
                    height: 1.25,
                  ),
                ),
              ],
```

Then change the following normal-render condition from:

```dart
              if (renderedElementWidgets.isNotEmpty) ...[
```

to:

```dart
              if (!summaryOnlyToolTurn && renderedElementWidgets.isNotEmpty) ...[
```

- [ ] **Step 4: Ensure copy button uses the computed text**

In the assistant copy button block, replace:

```dart
                      onPressed: () => copyChatMessageText(context, message),
```

with:

```dart
                      onPressed: () => copyChatMessageText(context, message),
```

No code change is required if Task 2 updated `formatChatMessageCopyText`, because `copyChatMessageText` already calls that helper. Keep this step as a verification point: do not introduce a second copy path.

- [ ] **Step 5: Run the focused rendering tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 6: Run formatter and commit**

```bash
dart format /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: render completed tool turns as summaries"
```

---

### Task 5: Regression test existing conversation behavior

**Files:**
- Test only; no planned source edits unless a regression is found.

- [ ] **Step 1: Run focused existing conversation tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/lm_studio_conversation_display_test.dart test/assistant_blurry_reveal_test.dart
```

Expected: PASS. If a test expects completed tool turns to show full assistant text, update that test only if the new summary-only behavior intentionally supersedes it. Do not update tests for running turns or non-tool assistant text to accept regressions.

- [ ] **Step 2: Run the new test again**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run static analysis for the Flutter client**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new analyzer errors from the touched files.

- [ ] **Step 4: Commit any intentional test expectation updates**

If Step 1 required updates to existing tests because they asserted obsolete completed-tool-turn behavior, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: update conversation summary expectations"
```

If there were no test updates, skip this commit.

---

### Task 6: Final verification and cleanup

**Files:**
- Review: all touched files.

- [ ] **Step 1: Inspect git diff**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
```

Expected: changes are limited to summary-only helpers, summary expansion gating, `_MessageView` render routing, and tests.

- [ ] **Step 2: Run final focused test set**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart test/lm_studio_conversation_display_test.dart test/assistant_blurry_reveal_test.dart
```

Expected: PASS.

- [ ] **Step 3: Commit final cleanup if needed**

If Step 1 or Step 2 required cleanup edits, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "chore: verify completed tool turn summaries"
```

If there were no cleanup edits, skip this commit.

---

## Self-Review

Spec coverage:

- Summary-only body for completed assistant tool turns: Tasks 1 and 4.
- Hidden full assistant text and raw tool results in normal UI: Tasks 1, 3, and 4.
- Running turns unchanged: Tasks 1 and 5.
- Copy response matches visible summary: Tasks 1 and 2.
- No runtime ingestion/raw data changes: Task 2 keeps helpers in presentation layer; Task 4 only changes rendering.
- Non-tool/user/artifact regressions: Tasks 1, 5, and 6.

Placeholder scan:

- No `TBD`, `TODO`, `FIXME`, or unresolved implementation placeholders are intentionally present.
- Each code-changing step includes concrete code or an exact replacement.

Type consistency:

- `shouldRenderCompletedToolTurnSummaryOnly`, `buildCompletedToolTurnSummaryDisplay`, `completedToolTurnSummaryAssistantPreview`, and `completedToolTurnSummaryCopyText` are introduced in Task 2 and used in Task 4.
- `_TurnActivitySummary.allowExpandedDetails` is introduced in Task 3 and used in Task 4.
- Test constructors use existing `RuntimeTool`, `ChatMessage`, and `ConversationMessageTestHarness` APIs observed in the codebase.
