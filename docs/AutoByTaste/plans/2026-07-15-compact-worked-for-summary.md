# Compact Worked-For Turn Summary Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement the approved compact completed-turn UI so qualifying completed tool/change turns show the final assistant answer plus a duration-only `Worked for ...` disclosure that expands to chronological thinking and tool details.

**Architecture:** Keep `_MessageView` as the policy layer that decides when completed tool activity is compacted, and extend `_TurnActivitySummary` as the display layer for the completed-work disclosure. Reuse `ConversationElement` data and `_buildConversationElementWidgets` for chronological expanded details so tool rows, reasoning blocks, asks, artifact links, copy, and speak behavior remain aligned with the existing conversation renderer.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode conversation widgets and runtime models.

---

## Scope Check

The approved spec covers one cohesive Flutter UI change: completed qualifying tool/change turns should replace old noisy activity with a compact duration-first disclosure while preserving final assistant text. This plan intentionally stays within the existing conversation renderer and tests. It does not change backend schemas, global chat state, persistent expansion state, or the broader tool parser system.

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart`
  - Add optional completed-work summary inputs to `_TurnActivitySummary`.
  - Render `Worked for {duration}` when completed-work mode is enabled.
  - Render preserved chronological transcript widgets when expanded.
  - Keep existing grouped tool/file details for normal/non-work-summary uses.

- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
  - Preserve original chronological activity elements before final-output compaction.
  - Pass work transcript elements and elapsed duration into `_TurnActivitySummary` only when `shouldShowFinalChangeSummary` is true.
  - Keep final assistant text rendering, copy, and speak behavior unchanged.

- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
  - Update existing completed-turn summary expectations.
  - Add tests for `Worked for ...`, collapsed hiding, expanded chronological reasoning/tool display, non-qualifying turns, copy text, and undo/redo control reachability.

No new production files are needed. The existing files are already the correct boundaries for this behavior.

## Current Behavior To Preserve

Before changing code, note the existing behavior from the current tests:

- `completed assistant tool turn clears old activity when final output is visible` already asserts that final assistant text remains visible and old activity/tool output is hidden in the collapsed completed state.
- `completed assistant tool turn without file changes keeps inline activity summary` already asserts that turns without file changes do not use the final summary replacement path.
- `assistant turn without tools keeps normal assistant text` already asserts plain text-only responses do not show a turn summary.
- Running turns continue to render live mixed activity and must not use completed summary reveal behavior.

The implementation should keep these behaviors while changing the collapsed final summary label and adding expansion to chronological work transcript details.

---

### Task 1: Add failing tests for the completed worked-for disclosure

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Add helper support for deterministic durations and chronological work transcript fixtures**

Edit `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`. Replace the existing `_completedToolMessage` helper with this version so tests can set stable start/end times while preserving current defaults:

```dart
ChatMessage _completedToolMessage({
  String finalText = 'FINAL ASSISTANT OUTPUT should be clear',
  bool withFileChanges = true,
  DateTime? startedAt,
  DateTime? completedAt,
}) {
  final message = ChatMessage.assistant(
    '',
    turnDone: false,
    startedAt: startedAt,
  );
  message.appendText('OLD ASSISTANT ACTIVITY CONTEXT should be hidden');
  message.upsertTool(_tool(output: 'RAW_TOOL_RESULT should stay hidden'));
  message.appendText(finalText);
  if (withFileChanges) {
    message.turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/generated.dart', added: 12, removed: 0),
      ],
    );
  }
  message.markTurnDone(completedAt);
  return message;
}
```

Then add this new helper below `_completedToolMessage`:

```dart
ChatMessage _completedWorkedForTranscriptMessage() {
  final startedAt = DateTime(2026, 7, 15, 12, 0, 0);
  final completedAt = startedAt.add(const Duration(minutes: 1, seconds: 24));
  final message = ChatMessage.assistant(
    '',
    turnDone: false,
    startedAt: startedAt,
  );
  message.appendText('OLD ASSISTANT ACTIVITY CONTEXT should be hidden');
  message.appendReasoning('THINKING DETAIL should appear after expansion');
  message.upsertTool(_tool(
    id: 'tool-worked-for',
    output: 'RAW_TOOL_RESULT should stay hidden until expansion',
  ));
  message.appendText('FINAL ASSISTANT OUTPUT should be clear');
  message.turnSummary = const TurnToolSummary(
    changedFiles: [
      DiffFileSummary(path: 'lib/generated.dart', added: 12, removed: 0),
    ],
  );
  message.markTurnDone(completedAt);
  return message;
}
```

This helper creates the qualifying completed-turn shape from the spec: old assistant activity, reasoning, a tool call, final assistant output, and a file-change summary.

- [ ] **Step 2: Add a failing collapsed-state test**

In the same file, add this test after `completed assistant tool turn clears old activity when final output is visible`:

```dart
testWidgets(
    'completed qualifying tool turn shows worked-for duration while collapsed',
    (tester) async {
  final message = _completedWorkedForTranscriptMessage();

  await tester.pumpWidget(ConversationMessageTestHarness(message: message));
  await tester.pumpAndSettle();

  expect(
    find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
    findsOneWidget,
  );
  expect(find.text('Worked for 1m 24s'), findsOneWidget);
  expect(find.textContaining('1 file changed'), findsNothing);
  expect(find.textContaining('+12'), findsNothing);
  expect(find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'), findsNothing);
  expect(find.textContaining('THINKING DETAIL'), findsNothing);
  expect(find.byKey(const ValueKey('tool-row')), findsNothing);
  expect(
    find.textContaining('RAW_TOOL_RESULT', findRichText: true),
    findsNothing,
  );
});
```

This captures the approved collapsed state: final answer visible, duration-only label visible, old details hidden, no file/tool stats crowding the label.

- [ ] **Step 3: Add a failing expanded-transcript test**

Add this test after the collapsed-state test:

```dart
testWidgets(
    'tapping worked-for row reveals chronological reasoning and tool details',
    (tester) async {
  final message = _completedWorkedForTranscriptMessage();

  await tester.pumpWidget(ConversationMessageTestHarness(message: message));
  await tester.pumpAndSettle();

  await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
  await tester.pumpAndSettle();

  expect(find.text('Worked for 1m 24s'), findsOneWidget);
  expect(find.byKey(const ValueKey('reasoning-block')), findsOneWidget);
  expect(find.textContaining('THINKING DETAIL'), findsOneWidget);
  expect(find.byKey(const ValueKey('tool-row')), findsOneWidget);
  expect(find.textContaining('echo visible'), findsOneWidget);

  final reasoningTop = tester.getTopLeft(find.byKey(const ValueKey('reasoning-block'))).dy;
  final toolTop = tester.getTopLeft(find.byKey(const ValueKey('tool-row'))).dy;
  expect(reasoningTop, lessThan(toolTop));
});
```

This verifies click-to-expand and chronological order: reasoning was appended before the tool and must appear above the tool row.

- [ ] **Step 4: Add a failing non-qualifying label test**

Add this test after `assistant turn without tools keeps normal assistant text`:

```dart
testWidgets('plain completed assistant response does not show worked-for row',
    (tester) async {
  final message = ChatMessage.assistant(
    'Plain assistant response remains visible.',
    turnDone: true,
  );

  await tester.pumpWidget(ConversationMessageTestHarness(message: message));
  await tester.pumpAndSettle();

  expect(find.byKey(const ValueKey('turn-activity-summary')), findsNothing);
  expect(find.textContaining('Worked for'), findsNothing);
  expect(
    find.textContaining('Plain assistant response remains visible'),
    findsOneWidget,
  );
});
```

This protects the spec requirement that plain text-only assistant responses do not gain the new summary UI.

- [ ] **Step 5: Add a failing copy-text regression test**

Add this test near the other completed-turn tests:

```dart
testWidgets('worked-for summary does not change assistant copy text',
    (tester) async {
  final message = _completedWorkedForTranscriptMessage();

  await tester.pumpWidget(ConversationMessageTestHarness(message: message));
  await tester.pumpAndSettle();

  expect(message.copyText, 'FINAL ASSISTANT OUTPUT should be clear');
  expect(message.copyText.contains('Worked for'), isFalse);
  expect(message.copyText.contains('THINKING DETAIL'), isFalse);
  expect(message.copyText.contains('RAW_TOOL_RESULT'), isFalse);
});
```

This verifies the existing model-level copy behavior remains final-answer focused.

- [ ] **Step 6: Add a failing undo/redo reachability test**

Add this test near other summary-control tests if a summary-control test group exists; otherwise add it after the copy-text regression test:

```dart
testWidgets('worked-for summary keeps undo control reachable', (tester) async {
  var pressed = false;
  final message = _completedWorkedForTranscriptMessage();

  await tester.pumpWidget(ConversationMessageTestHarness(
    message: message,
    turnChangeControls: TurnChangeSummaryControls(
      reverted: false,
      busy: false,
      error: '',
      onPressed: () {
        pressed = true;
      },
    ),
  ));
  await tester.pumpAndSettle();

  expect(find.text('Worked for 1m 24s'), findsOneWidget);
  expect(find.byIcon(Icons.undo), findsOneWidget);

  await tester.tap(find.byIcon(Icons.undo));
  await tester.pump();

  expect(pressed, isTrue);
});
```

This verifies the duration label remains primary while controls stay usable.

- [ ] **Step 7: Run the focused test file and verify the new tests fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: FAIL. The most important failures should include missing `Worked for 1m 24s` and missing expanded chronological details from the final summary widget. Existing tests may also fail because they still observe the old collapsed label behavior.

- [ ] **Step 8: Commit the failing tests**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover compact worked-for summary"
```

Expected: a commit containing only the test changes.

---

### Task 2: Pass work transcript data and elapsed duration from `_MessageView`

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`

- [ ] **Step 1: Capture chronological work transcript elements before compaction**

In `_MessageView.build`, find the section that computes:

```dart
final completedFinalOutputElements =
    _completedFinalOutputElementsAfterLastTool(
  displayElements,
  finalText: message.text,
);
```

Immediately after that block, add:

```dart
final completedWorkTranscriptElements =
    _completedWorkTranscriptElementsBeforeFinalOutput(
  displayElements,
  finalOutputElements: completedFinalOutputElements,
);
```

This preserves the original chronological activity stream before `visibleDisplayElements` is reduced to final output.

- [ ] **Step 2: Pass duration and transcript into the final summary widget**

In the `finalChangeSummaryWidget` construction in `_MessageView.build`, change the `_TurnActivitySummary` call from:

```dart
_TurnActivitySummary(
  display: buildTurnActivitySummaryDisplay(
    tools: const <RuntimeTool>[],
    summary: turnSummary,
    workspacePath: workspacePath,
  ),
  turnChangeControls: turnChangeControls,
  allowExpandedDetails: true,
  workspacePath: workspacePath,
  runtimeBaseUrl: runtimeBaseUrl,
  onShowArtifactInReview: onShowArtifactInReview,
  onOpenBrowserTarget: onOpenBrowserTarget,
  onOpenArtifact: onOpenArtifact,
)
```

to:

```dart
_TurnActivitySummary(
  display: buildTurnActivitySummaryDisplay(
    tools: const <RuntimeTool>[],
    summary: turnSummary,
    workspacePath: workspacePath,
  ),
  turnChangeControls: turnChangeControls,
  allowExpandedDetails: true,
  completedWorkDuration: message.elapsed(now),
  completedWorkTranscriptElements: completedWorkTranscriptElements,
  workspacePath: workspacePath,
  runtimeBaseUrl: runtimeBaseUrl,
  onShowArtifactInReview: onShowArtifactInReview,
  onOpenBrowserTarget: onOpenBrowserTarget,
  onOpenArtifact: onOpenArtifact,
)
```

Do not pass these new arguments to live/inlined `_TurnActivitySummary` usages. This keeps `Worked for ...` limited to the final change-summary path.

- [ ] **Step 3: Add the transcript extraction helper**

Near `_completedFinalOutputElementsAfterLastTool` in `conversation_message.dart`, add this helper:

```dart
List<ConversationElement> _completedWorkTranscriptElementsBeforeFinalOutput(
  List<ConversationElement> elements, {
  required List<ConversationElement> finalOutputElements,
}) {
  if (elements.isEmpty) {
    return const <ConversationElement>[];
  }
  final finalOutputIdentities = finalOutputElements.toSet();
  final transcript = <ConversationElement>[];
  for (final element in elements) {
    if (finalOutputIdentities.contains(element)) {
      continue;
    }
    switch (element.kind) {
      case ConversationElementKind.steerPrompt:
        continue;
      case ConversationElementKind.text:
        if (element.text.trim().isEmpty) {
          continue;
        }
        transcript.add(element);
        break;
      case ConversationElementKind.reasoning:
        if (element.text.trim().isEmpty) {
          continue;
        }
        transcript.add(element);
        break;
      case ConversationElementKind.tool:
        if (element.tool == null) {
          continue;
        }
        transcript.add(element);
        break;
      case ConversationElementKind.ask:
        if (element.ask == null) {
          continue;
        }
        transcript.add(element);
        break;
    }
  }
  return transcript;
}
```

This intentionally keeps pre-tool assistant deltas in the expandable transcript, matching the spec’s “prior assistant deltas before tool calls” requirement, while excluding final answer elements that remain visible in the main message body.

- [ ] **Step 4: Run analyzer for the modified file set**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze lib/src/components/conversation/conversation_message.dart lib/src/components/conversation/conversation_activity.dart
```

Expected: analyzer still fails at this point because `_TurnActivitySummary` does not yet define `completedWorkDuration` or `completedWorkTranscriptElements`. The failure confirms the new call site is wired to missing display-layer API.

- [ ] **Step 5: Do not commit yet**

Leave this task uncommitted until Task 3 defines the display-layer API and tests pass. This avoids committing a knowingly broken intermediate implementation.

---

### Task 3: Render duration-only collapsed labels and chronological expanded work transcript

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart`

- [ ] **Step 1: Extend `_TurnActivitySummary` constructor and fields**

In `_TurnActivitySummary`, update the constructor parameter list from:

```dart
const _TurnActivitySummary({
  required this.display,
  this.turnChangeControls,
  this.assistantText = '',
  this.assistantPreviewText = '',
  this.allowExpandedDetails = true,
  required this.workspacePath,
  required this.runtimeBaseUrl,
  required this.onShowArtifactInReview,
  required this.onOpenBrowserTarget,
  required this.onOpenArtifact,
});
```

to:

```dart
const _TurnActivitySummary({
  required this.display,
  this.turnChangeControls,
  this.assistantText = '',
  this.assistantPreviewText = '',
  this.allowExpandedDetails = true,
  this.completedWorkDuration,
  this.completedWorkTranscriptElements = const <ConversationElement>[],
  required this.workspacePath,
  required this.runtimeBaseUrl,
  required this.onShowArtifactInReview,
  required this.onOpenBrowserTarget,
  required this.onOpenArtifact,
});
```

Add fields below `allowExpandedDetails`:

```dart
final Duration? completedWorkDuration;
final List<ConversationElement> completedWorkTranscriptElements;
```

- [ ] **Step 2: Add duration formatting and transcript renderability helpers**

Below `_TurnActivitySummaryState` or near the other activity-summary helper functions, add:

```dart
String _formatWorkedForDuration(Duration duration) {
  final safe = duration.isNegative ? Duration.zero : duration;
  final totalSeconds = safe.inSeconds;
  final hours = totalSeconds ~/ 3600;
  final minutes = (totalSeconds % 3600) ~/ 60;
  final seconds = totalSeconds % 60;
  if (hours > 0) {
    return '${hours}h ${minutes}m ${seconds}s';
  }
  if (minutes > 0) {
    return '${minutes}m ${seconds}s';
  }
  return '${seconds}s';
}

bool _hasRenderableWorkTranscript(List<ConversationElement> elements) {
  for (final element in elements) {
    switch (element.kind) {
      case ConversationElementKind.steerPrompt:
        break;
      case ConversationElementKind.text:
      case ConversationElementKind.reasoning:
        if (element.text.trim().isNotEmpty) {
          return true;
        }
        break;
      case ConversationElementKind.tool:
        if (element.tool != null) {
          return true;
        }
        break;
      case ConversationElementKind.ask:
        if (element.ask != null) {
          return true;
        }
        break;
    }
  }
  return false;
}
```

This implements the spec’s duration formatting and “do not show misleading expandable affordance” rule.

- [ ] **Step 3: Compute completed-work mode inside `_TurnActivitySummaryState.build`**

In `_TurnActivitySummaryState.build`, after `final controls = widget.turnChangeControls;`, add:

```dart
final completedWorkDuration = widget.completedWorkDuration;
final completedWorkMode = completedWorkDuration != null;
final completedWorkTranscriptElements = widget.completedWorkTranscriptElements;
final hasWorkTranscriptDetails =
    _hasRenderableWorkTranscript(completedWorkTranscriptElements);
final effectiveHasExpandedDetails = completedWorkMode
    ? hasWorkTranscriptDetails
    : hasExpandedDetails;
final effectiveCollapsedLabel = completedWorkMode
    ? 'Worked for ${_formatWorkedForDuration(completedWorkDuration)}'
    : collapsedLabel;
```

Then update all uses of `hasExpandedDetails` in the summary row and `InkWell.onTap` to `effectiveHasExpandedDetails`. Update the collapsed label rendering to use `effectiveCollapsedLabel` instead of `collapsedLabel`.

Specifically, change:

```dart
if (hasExpandedDetails && _expanded) ...[
```

to:

```dart
if (effectiveHasExpandedDetails && _expanded) ...[
```

Change:

```dart
_RunningToolRevealText(
  collapsedLabel,
```

to:

```dart
_RunningToolRevealText(
  effectiveCollapsedLabel,
```

Change:

```dart
_TurnActivityCollapsedLabelText(
  label: collapsedLabel,
  added: display.added,
  removed: display.removed,
  color: titleColor,
),
```

to:

```dart
_TurnActivityCollapsedLabelText(
  label: effectiveCollapsedLabel,
  added: completedWorkMode ? 0 : display.added,
  removed: completedWorkMode ? 0 : display.removed,
  color: titleColor,
),
```

Change:

```dart
onTap: !hasExpandedDetails
```

to:

```dart
onTap: !effectiveHasExpandedDetails
```

This makes completed-work collapsed labels duration-only and suppresses `+/-` stats in the collapsed label.

- [ ] **Step 4: Keep assistant preview hidden in completed-work mode**

Find:

```dart
final assistantPreview = widget.assistantPreviewText.trim();
```

Change it to:

```dart
final assistantPreview = completedWorkMode ? '' : widget.assistantPreviewText.trim();
```

Because `completedWorkMode` is declared later in Step 3, place the `completedWorkDuration`, `completedWorkMode`, and transcript declarations before `assistantPreview`, then assign `assistantPreview` after them. The resulting local-variable order should be:

```dart
final controls = widget.turnChangeControls;
final completedWorkDuration = widget.completedWorkDuration;
final completedWorkMode = completedWorkDuration != null;
final completedWorkTranscriptElements = widget.completedWorkTranscriptElements;
final hasWorkTranscriptDetails =
    _hasRenderableWorkTranscript(completedWorkTranscriptElements);
final effectiveHasExpandedDetails = completedWorkMode
    ? hasWorkTranscriptDetails
    : hasExpandedDetails;
final effectiveCollapsedLabel = completedWorkMode
    ? 'Worked for ${_formatWorkedForDuration(completedWorkDuration)}'
    : collapsedLabel;
final assistantPreview = completedWorkMode ? '' : widget.assistantPreviewText.trim();
```

This enforces the spec rule that the completed compact row shows no assistant preview text.

- [ ] **Step 5: Render chronological transcript widgets when expanded in completed-work mode**

Inside the existing `if (_expanded) ...[` block, before the loop that renders `display.tools`, insert:

```dart
if (completedWorkMode) ...[
  ..._buildConversationElementWidgets(
    completedWorkTranscriptElements,
    messageRevealKey: Object.hash(
      'completed-work-transcript',
      completedWorkTranscriptElements.length,
      effectiveCollapsedLabel,
    ),
    onAnswerAsk: (_, __) async {},
    onStopTurn: () {},
    selectableText: true,
    workspacePath: widget.workspacePath,
    runtimeBaseUrl: widget.runtimeBaseUrl,
    onShowArtifactInReview: widget.onShowArtifactInReview,
    onOpenBrowserTarget: widget.onOpenBrowserTarget,
    onOpenArtifact: widget.onOpenArtifact,
    isLatestAssistant: false,
    assistantText: widget.assistantText,
    assistantSummaryText: widget.assistantText,
    turnSummary: null,
    turnChangeControls: null,
    dedupeRepeatedText: false,
    suppressAssistantText: false,
    renderReasoningBlocks: true,
    reasoningDuration: completedWorkDuration,
    showAssistantTextInTurnSummary: false,
    allowExpandedToolDetails: true,
    deferRichContent: false,
    hideStreamingAssistantText: false,
  ),
] else ...[
```

Then close the `else` after the existing tool-row and changed-file rendering. The final structure should be:

```dart
if (_expanded) ...[
  const SizedBox(height: 8),
  if (completedWorkMode) ...[
    ..._buildConversationElementWidgets(...),
  ] else ...[
    for (final toolDisplay in display.tools) ...[
      // existing _ToolRow rendering
    ],
    if (changedFiles.isNotEmpty) ...[
      // existing changed file rendering
    ],
  ],
],
```

This reuses the existing chronological renderer for reasoning, text, tools, and asks.

- [ ] **Step 6: Avoid collapsed image previews in completed-work mode**

Find:

```dart
if (!_expanded && imageRefs.isNotEmpty) ...[
```

Change it to:

```dart
if (!completedWorkMode && !_expanded && imageRefs.isNotEmpty) ...[
```

This keeps the completed collapsed row compact and duration-only.

- [ ] **Step 7: Run focused analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze lib/src/components/conversation/conversation_message.dart lib/src/components/conversation/conversation_activity.dart
```

Expected: PASS, or only pre-existing analyzer warnings unrelated to these two files. If new errors mention local variable ordering around `completedWorkMode` and `assistantPreview`, reorder the local declarations exactly as shown in Step 4.

- [ ] **Step 8: Run the focused completed-turn test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS. If the chronological expansion test finds more than one `tool-row`, narrow the assertion to `find.byKey(const ValueKey('tool-row')).first` only if the rendered UI legitimately includes one grouped tool row plus nested detail rows. Do not weaken the reasoning/tool order assertions.

- [ ] **Step 9: Commit the passing implementation**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add compact worked-for summary"
```

Expected: a commit containing the production changes and the now-passing tests from Task 1 if they were not already committed as failing tests.

---

### Task 4: Update existing summary/chip tests for duration-only completed summary behavior

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
- Modify if needed: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/turn_activity_chips_test.dart`
- Modify if needed: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [ ] **Step 1: Run related conversation summary tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/completed_tool_turn_summary_display_test.dart \
  test/turn_activity_chips_test.dart \
  test/browser_preview_test.dart \
  test/turn_summary_artifact_dedupe_test.dart
```

Expected: PASS. If failures appear, they should be expectation mismatches caused by the new completed-work mode. The normal chip tests should continue expecting `3 tools`, `2 tools`, and file chip labels because they exercise `_buildConversationElementWidgets`, not `_MessageView` final completed-work mode.

- [ ] **Step 2: Fix only expectations that apply to completed-work mode**

If `completed_tool_turn_summary_display_test.dart` still has assertions expecting file-change stats in the collapsed final summary, replace those assertions with duration-only expectations. For example, change:

```dart
expect(find.textContaining('1 file changed'), findsOneWidget);
```

to:

```dart
expect(find.textContaining('1 file changed'), findsNothing);
expect(find.textContaining('Worked for'), findsOneWidget);
```

Do not change `turn_activity_chips_test.dart` expectations such as:

```dart
expect(find.textContaining('3 tools'), findsOneWidget);
```

unless that test is explicitly pumping `_MessageView` in final completed-work mode. Tool-chip grouping should remain unchanged outside the new completed-work summary path.

- [ ] **Step 3: Preserve browser/artifact preview tests**

If `browser_preview_test.dart` fails because a completed-work summary no longer shows collapsed image previews, first check whether the test uses `TurnActivitySummaryTestHarness` directly or `ConversationMessageTestHarness` with final completed-work mode.

For direct `TurnActivitySummaryTestHarness` tests without `completedWorkDuration`, keep existing expectations. The old summary behavior should remain available for direct/non-work-summary uses.

For final completed-work mode tests, update expectations to require image/artifact links after expansion instead of in the collapsed row:

```dart
await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
await tester.pumpAndSettle();
expect(find.textContaining('generated-preview.png'), findsWidgets);
```

- [ ] **Step 4: Re-run related tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/completed_tool_turn_summary_display_test.dart \
  test/turn_activity_chips_test.dart \
  test/browser_preview_test.dart \
  test/turn_summary_artifact_dedupe_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit any expectation-only updates**

If Task 4 changed tests, run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/turn_activity_chips_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/browser_preview_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: update turn summary expectations"
```

If Task 4 changed no files, do not create an empty commit.

---

### Task 5: Final verification and cleanup

**Files:**
- Verify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart`
- Verify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`
- Verify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Run focused analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze lib/src/components/conversation/conversation_message.dart lib/src/components/conversation/conversation_activity.dart
```

Expected: PASS, or only unrelated pre-existing warnings. Do not leave new analyzer errors.

- [ ] **Step 2: Run focused conversation test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/completed_tool_turn_summary_display_test.dart \
  test/turn_activity_chips_test.dart \
  test/conversation_thinking_line_test.dart \
  test/conversation_cheap_streaming_test.dart \
  test/lm_studio_conversation_display_test.dart \
  test/vllm_conversation_model_test.dart
```

Expected: PASS. This checks completed summaries, chip grouping, thinking lines, streaming behavior, and provider-specific display paths.

- [ ] **Step 3: Run formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/conversation/conversation_message.dart lib/src/components/conversation/conversation_activity.dart test/completed_tool_turn_summary_display_test.dart
```

Expected: formatter completes and either reports files changed or unchanged.

- [ ] **Step 4: Check final git diff**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
```

Expected: diff only contains compact worked-for summary implementation and tests. Existing modified log files under `/Users/dev/autobytaste/taste-code/logs` are unrelated and should not be staged or committed.

- [ ] **Step 5: Commit final formatting or cleanup if needed**

If Step 3 or cleanup changed files after the previous commits, run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_activity.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "chore: polish worked-for summary implementation"
```

If no tracked implementation/test files changed, do not create an empty commit.

- [ ] **Step 6: Report verification results**

Summarize:

- The spec path implemented: `/Users/dev/autobytaste/taste-code/docs/AutoByTaste/specs/2026-07-15-compact-worked-for-summary-design.md`.
- The commits created during execution.
- Analyzer command result.
- Flutter test command result.
- Any unrelated working-tree changes left untouched, especially existing log-file modifications.

## Self-Review

### Spec coverage

- Final answer remains visible: covered by Task 1 collapsed-state test and existing completed-turn tests.
- Old assistant deltas, reasoning, and tool rows compact after qualifying completion: covered by Task 1 collapsed-state test and Task 2/Task 3 implementation.
- Collapsed label is duration-only `Worked for {duration}`: covered by Task 1 tests and Task 3 label changes.
- Click expands chronological reasoning and tool calls: covered by Task 1 expanded-transcript test and Task 3 reuse of `_buildConversationElementWidgets`.
- Expansion state is temporary only: implementation uses existing local `_expanded` state; no persistence tasks are included.
- Only current final-change-summary qualifying turns get row: Task 2 passes completed-work args only to `finalChangeSummaryWidget`; Task 1 non-qualifying test covers plain responses.
- Copy/speak final answer behavior unchanged: Task 1 copy regression test and no changes to copy/speak code paths.
- Undo/redo reachable: Task 1 undo control test and Task 3 keeps controls in the summary row.
- Artifact links/tool details remain available: Task 3 reuses `_buildConversationElementWidgets` and existing `_ToolRow`; Task 4 preserves related browser/artifact tests.

### Placeholder scan

This plan contains no placeholder markers, no deferred implementation notes, no incomplete code steps, and no shortcut references that require reading another task.

### Type consistency

The plan consistently uses:

- `Duration? completedWorkDuration`
- `List<ConversationElement> completedWorkTranscriptElements`
- `_formatWorkedForDuration(Duration duration)`
- `_hasRenderableWorkTranscript(List<ConversationElement> elements)`
- `_completedWorkTranscriptElementsBeforeFinalOutput(...)`

All new call sites and fields use the same names.
