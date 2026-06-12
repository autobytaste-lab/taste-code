# Final Turn Summary Reveal Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a lightweight blurry reveal for completed compact turn summaries without changing running tool behavior or assistant text reveal behavior.

**Architecture:** Add an isolated compact reveal widget in the Flutter conversation motion layer, then wrap only the completed/non-running `_TurnActivitySummary` compact content with it. Keep the existing `TurnActivitySummaryDisplay` data flow unchanged and verify behavior with focused widget tests.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode UI part files under `clients/flutter/tastecode_ui/lib/src/components`.

---

## File structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_motion.dart`
  - Add `CompactSummaryBlurryReveal`, its profile constants, and a test-visible settle-duration helper.
  - Responsibility: reusable compact reveal animation only.

- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`
  - Wrap completed summary compact content with `CompactSummaryBlurryReveal`.
  - Add a stable reveal key helper derived from visible summary identity.
  - Responsibility: decide whether the summary is completed/non-running and apply the reveal wrapper.

- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`
  - Add widget tests for completed reveal, running exclusion, and expansion stability.
  - Responsibility: verify the new behavior and protect existing completed-turn summary behavior.

No runtime models, parsing, backend code, or assistant text reveal code should change.

---

### Task 1: Add failing tests for completed summary reveal behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Add `dart:ui` import for blur type assertions**

At the top of `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`, add `dart:ui` before Flutter imports:

```dart
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';
```

- [ ] **Step 2: Add a helper for completed file-only summary messages**

Place this helper after `_completedToolMessage`:

```dart
ChatMessage _completedFileSummaryMessage() {
  return ChatMessage.assistant('', turnDone: true)
    ..turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/generated.dart', added: 12, removed: 0),
      ],
    );
}
```

- [ ] **Step 3: Add a helper for completed tool summary messages with expandable details**

Place this helper after `_completedFileSummaryMessage`:

```dart
ChatMessage _completedExpandableToolMessage() {
  final message = ChatMessage.assistant('', turnDone: false);
  message.upsertTool(_tool(
    id: 'tool-expandable',
    running: false,
    output: 'RAW_TOOL_RESULT can be viewed after expanding details',
  ));
  message.markTurnDone();
  return message;
}
```

- [ ] **Step 4: Add the failing test for completed file-only summary reveal**

Place this test before `completed file-only turn summary renders final change controls`:

```dart
testWidgets('completed file-only turn summary starts blurred and settles sharp',
    (tester) async {
  final message = _completedFileSummaryMessage();

  await tester.pumpWidget(ConversationMessageTestHarness(message: message));
  await tester.pump();

  expect(find.byType(CompactSummaryBlurryReveal), findsOneWidget);
  expect(find.byType(ImageFiltered), findsOneWidget);
  expect(
    tester.widget<ImageFiltered>(find.byType(ImageFiltered)).imageFilter,
    isA<ui.ImageFilter>(),
  );
  expect(tester.widget<Opacity>(find.byType(Opacity).first).opacity,
      lessThan(1));

  await tester.pump(compactSummaryRevealSettleDuration);

  expect(find.byType(CompactSummaryBlurryReveal), findsOneWidget);
  expect(find.textContaining('1 file changed'), findsOneWidget);
  expect(tester.widget<Opacity>(find.byType(Opacity).first).opacity, 1);
});
```

- [ ] **Step 5: Add the failing test that running summaries do not use the completed reveal**

Place this test near the existing `running assistant tool turn keeps live mixed rendering` test:

```dart
testWidgets('running assistant tool turn does not use completed summary reveal',
    (tester) async {
  final message = ChatMessage.assistant('', turnDone: false);
  message.upsertTool(_tool(running: true, output: ''));

  await tester.pumpWidget(ConversationMessageTestHarness(message: message));
  await tester.pump();

  expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
  expect(find.byType(CompactSummaryBlurryReveal), findsNothing);
});
```

- [ ] **Step 6: Add the failing test that expansion does not restart the reveal**

Place this test after `light mode keeps status words hidden but allows tool details expansion`:

```dart
testWidgets('expanding completed summary does not restart compact reveal',
    (tester) async {
  final message = _completedExpandableToolMessage();

  await tester.pumpWidget(ConversationMessageTestHarness(message: message));
  await tester.pump();
  await tester.pump(compactSummaryRevealSettleDuration);

  expect(find.byType(CompactSummaryBlurryReveal), findsOneWidget);
  expect(tester.widget<Opacity>(find.byType(Opacity).first).opacity, 1);
  expect(find.byKey(const ValueKey('tool-row')), findsNothing);

  await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
  await tester.pump();

  expect(find.byKey(const ValueKey('tool-row')), findsOneWidget);
  expect(find.byType(CompactSummaryBlurryReveal), findsOneWidget);
  expect(tester.widget<Opacity>(find.byType(Opacity).first).opacity, 1);
});
```

- [ ] **Step 7: Run the focused tests and verify they fail because the new widget does not exist yet**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: FAIL with compile errors like `Type 'CompactSummaryBlurryReveal' not found` and `Undefined name 'compactSummaryRevealSettleDuration`.

- [ ] **Step 8: Commit the failing tests**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git commit -m "test(ui): cover compact turn summary reveal"
```

---

### Task 2: Implement the compact summary reveal widget

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_motion.dart`

- [ ] **Step 1: Add compact reveal profile constants and settle duration**

Append this code after `_WorkingPulseState` in `conversation_motion.dart`:

```dart
const Duration compactSummaryRevealDuration = Duration(milliseconds: 240);
const Duration compactSummaryRevealSettleDuration = Duration(milliseconds: 241);
const double _compactSummaryRevealMaxBlur = 0.8;
const double _compactSummaryRevealTranslateY = 1.5;
const double _compactSummaryRevealInitialOpacity = 0.86;
```

- [ ] **Step 2: Add `CompactSummaryBlurryReveal` widget**

Append this widget after the constants from Step 1:

```dart
class CompactSummaryBlurryReveal extends StatefulWidget {
  const CompactSummaryBlurryReveal({
    super.key,
    required this.child,
    required this.revealKey,
    this.enabled = true,
  });

  final Widget child;
  final Object revealKey;
  final bool enabled;

  @override
  State<CompactSummaryBlurryReveal> createState() =>
      _CompactSummaryBlurryRevealState();
}

class _CompactSummaryBlurryRevealState extends State<CompactSummaryBlurryReveal>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: compactSummaryRevealDuration,
    );
    if (widget.enabled) {
      _controller.forward();
    } else {
      _controller.value = 1;
    }
  }

  @override
  void didUpdateWidget(covariant CompactSummaryBlurryReveal oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!widget.enabled) {
      _controller.value = 1;
      return;
    }
    if (!oldWidget.enabled || widget.revealKey != oldWidget.revealKey) {
      _controller
        ..reset()
        ..forward();
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (!widget.enabled) {
      return widget.child;
    }
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        final rawValue = _controller.value.clamp(0.0, 1.0);
        final blurValue = Curves.easeOutQuart.transform(rawValue);
        final motionValue = Curves.easeOutCubic.transform(rawValue);
        final opacityValue = Curves.easeOutCubic.transform(rawValue);
        final blur = (1 - blurValue) * _compactSummaryRevealMaxBlur;
        final translateY =
            (1 - motionValue) * _compactSummaryRevealTranslateY;
        final opacity = ui.lerpDouble(
              _compactSummaryRevealInitialOpacity,
              1,
              opacityValue,
            ) ??
            1;
        final revealedChild = blur <= 0.01
            ? child
            : ImageFiltered(
                imageFilter: ui.ImageFilter.blur(sigmaX: blur, sigmaY: blur),
                child: child,
              );
        return Transform.translate(
          offset: Offset(0, translateY),
          child: Opacity(
            opacity: opacity.clamp(0.0, 1.0),
            child: revealedChild,
          ),
        );
      },
      child: widget.child,
    );
  }
}
```

- [ ] **Step 3: Run the focused test and verify behavior still fails because the widget is not wired into `_TurnActivitySummary`**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: FAIL because `CompactSummaryBlurryReveal` now exists, but completed summaries are not wrapped yet. The first reveal test should report `found 0 widgets with type "CompactSummaryBlurryReveal"`.

- [ ] **Step 4: Commit the reveal primitive**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation_motion.dart
git commit -m "feat(ui): add compact summary reveal primitive"
```

---

### Task 3: Wire the reveal into completed turn summaries only

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`

- [ ] **Step 1: Add a stable reveal key helper**

Add this helper near `_neutralTurnActivityLabel`, before `_SummaryPill`:

```dart
Object _turnActivitySummaryRevealKey(TurnActivitySummaryDisplay display) {
  return Object.hash(
    display.collapsedLabel,
    display.toolCount,
    display.changedFileCount,
    display.added,
    display.removed,
    display.status,
  );
}
```

- [ ] **Step 2: Compute whether the compact reveal should be enabled**

Inside `_TurnActivitySummaryState.build`, after `final assistantPreview = widget.assistantPreviewText.trim();`, add:

```dart
    final revealCompletedSummary =
        display.hasActivity && !running && !toolLoopActive;
```

- [ ] **Step 3: Extract the compact summary content into a local widget**

In `_TurnActivitySummaryState.build`, replace the existing `return InkWell(...);` with this structure. Keep the existing row, error text, assistant preview, image preview, and expanded details exactly as they are inside the `Column`; the only new structure is `summaryContent` and the reveal wrapper.

```dart
    final summaryContent = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          key: const ValueKey('turn-activity-summary-row'),
          children: [
            if (hasExpandedDetails) ...[
              Icon(
                _expanded
                    ? Icons.keyboard_arrow_down
                    : Icons.keyboard_arrow_right,
                size: 12,
                color: context.tcPalette.muted,
              ),
              const SizedBox(width: 4),
            ],
            Icon(
              latestTool == null
                  ? Icons.difference_outlined
                  : toolIcon(latestTool.name, latestTool.input),
              size: 12,
              color: titleColor,
            ),
            const SizedBox(width: 6),
            Expanded(
              child: toolLoopActive
                  ? _RunningToolRevealText(
                      collapsedLabel,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: responsiveToolCallFontSize(context),
                        fontWeight: tcAppFontWeight,
                        letterSpacing: 0,
                      ),
                    )
                  : Text(
                      collapsedLabel,
                      maxLines: 1,
                      softWrap: false,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: titleColor,
                        fontSize: responsiveToolCallFontSize(context),
                        fontWeight: tcAppFontWeight,
                        letterSpacing: 0,
                      ),
                    ),
            ),
            if (running && widget.onStopRunningTool != null) ...[
              const SizedBox(width: 6),
              _ToolStopButton(onStop: widget.onStopRunningTool!),
            ] else if (controls != null) ...[
              const SizedBox(width: 6),
              _TurnChangeSummaryButton(controls: controls),
            ] else if (!running && latestTool == null) ...[
              const SizedBox(width: 8),
              Icon(
                success ? Icons.check_rounded : Icons.circle,
                size: success ? 11 : 5,
                color: statusColor,
              ),
            ],
          ],
        ),
        if ((controls?.error.trim().isNotEmpty ?? false)) ...[
          const SizedBox(height: 6),
          Text(
            controls!.error,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: tcRed,
              fontSize: 12,
              height: 1.25,
            ),
          ),
        ],
        if (assistantPreview.isNotEmpty) ...[
          const SizedBox(height: 6),
          Text(
            assistantPreview,
            key: const ValueKey('turn-activity-assistant-summary'),
            softWrap: true,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: responsiveToolCallFontSize(context),
              height: 1.35,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ],
        if (!_expanded && imageRefs.isNotEmpty) ...[
          const SizedBox(height: 8),
          _ToolImageAssetsPreview(
            imageRefs: imageRefs.take(6).toList(growable: false),
            runtimeBaseUrl: widget.runtimeBaseUrl,
            compact: true,
            onOpenArtifact: widget.onOpenArtifact,
          ),
        ],
      ],
    );
```

- [ ] **Step 4: Render summary content through the compact reveal when appropriate**

Immediately after `summaryContent`, add:

```dart
    final visibleSummaryContent = revealCompletedSummary
        ? CompactSummaryBlurryReveal(
            revealKey: _turnActivitySummaryRevealKey(display),
            child: summaryContent,
          )
        : summaryContent;
```

- [ ] **Step 5: Keep expanded details outside the reveal wrapper**

Finish the `return InkWell(...)` body using `visibleSummaryContent` followed by the expanded-details block as a sibling. Replace only the `fontSize` line shown below if your local file differs; it should match the current file and use `responsiveToolCallFontSize(context)` for the `+$extraFiles more files` text.

```dart
    return InkWell(
      key: const ValueKey('turn-activity-summary'),
      onTap: !hasExpandedDetails
          ? null
          : () {
              setState(() {
                _expanded = !_expanded;
              });
            },
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOutCubic,
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
        decoration: BoxDecoration(
          color: Colors.transparent,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            visibleSummaryContent,
            if (_expanded) ...[
              const SizedBox(height: 8),
              for (final toolDisplay in display.tools) ...[
                KeyedSubtree(
                  key: ValueKey('tool-row-${toolDisplay.tool.id}'),
                  child: KeyedSubtree(
                    key: const ValueKey('tool-row'),
                    child: _ToolRow(
                      tool: toolDisplay.tool,
                      onStopRunningTool: widget.onStopRunningTool,
                      workspacePath: widget.workspacePath,
                      runtimeBaseUrl: widget.runtimeBaseUrl,
                      onShowArtifactInReview: widget.onShowArtifactInReview,
                      onOpenBrowserTarget: widget.onOpenBrowserTarget,
                      onOpenArtifact: widget.onOpenArtifact,
                    ),
                  ),
                ),
                const SizedBox(height: 4),
              ],
              if (changedFiles.isNotEmpty) ...[
                const SizedBox(height: 2),
                for (var index = 0; index < changedFiles.length; index++) ...[
                  _TurnSummaryFileRow(
                    file: changedFiles[index],
                    workspacePath: widget.workspacePath,
                    onShowArtifactInReview: widget.onShowArtifactInReview,
                    onOpenBrowserTarget: widget.onOpenBrowserTarget,
                    onOpenArtifact: widget.onOpenArtifact,
                  ),
                  if (index != changedFiles.length - 1)
                    const SizedBox(height: 6),
                ],
                if (extraFiles > 0) ...[
                  const SizedBox(height: 6),
                  Text(
                    '+$extraFiles more files',
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: responsiveToolCallFontSize(context),
                    ),
                  ),
                ],
              ],
            ],
          ],
        ),
      ),
    );
```

This structure keeps the expanded details outside `CompactSummaryBlurryReveal`, so tapping the summary does not re-blur the tool rows or changed-file list.

- [ ] **Step 6: Format the modified Dart files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/conversation_activity.dart lib/src/components/conversation_motion.dart test/completed_tool_turn_summary_display_test.dart
```

Expected: formatter completes and prints the formatted file paths.

- [ ] **Step 7: Run the focused summary tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 8: Commit the wiring change**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart clients/flutter/tastecode_ui/lib/src/components/conversation_motion.dart clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git commit -m "feat(ui): reveal completed turn summaries smoothly"
```

---

### Task 4: Run regression tests for adjacent reveal and conversation behavior

**Files:**
- No source changes expected.
- Test: `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart`
- Test: `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart`

- [ ] **Step 1: Run assistant reveal regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/assistant_blurry_reveal_test.dart
```

Expected: PASS. This confirms the existing assistant reveal behavior was not changed by the compact summary reveal.

- [ ] **Step 2: Run completed summary regression tests again**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/completed_tool_turn_summary_display_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run Flutter analyzer for the UI package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only pre-existing warnings unrelated to the changed files. If analyzer reports an issue in `conversation_motion.dart`, `conversation_activity.dart`, or `completed_tool_turn_summary_display_test.dart`, fix it before continuing.

- [ ] **Step 4: Commit any analyzer or test cleanup**

If Step 3 required fixes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart clients/flutter/tastecode_ui/lib/src/components/conversation_motion.dart clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart
git commit -m "test(ui): stabilize compact summary reveal"
```

If no files changed, skip this commit.

---

### Task 5: Final verification and handoff

**Files:**
- No source changes expected.

- [ ] **Step 1: Inspect changed files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
```

Expected: no uncommitted changes, or only intentionally untracked local logs unrelated to this feature.

- [ ] **Step 2: Review recent commits**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git log --oneline -5
```

Expected: includes commits for the test coverage, compact reveal primitive, completed summary wiring, and any cleanup commit if one was needed.

- [ ] **Step 3: Prepare the implementation summary**

Report these items to the user:

```text
Implemented compact blurry reveal for completed final turn summaries.

Changed files:
- clients/flutter/tastecode_ui/lib/src/components/conversation_motion.dart
- clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart
- clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart

Verification:
- flutter test test/completed_tool_turn_summary_display_test.dart
- flutter test test/assistant_blurry_reveal_test.dart
- flutter analyze

Behavior:
- Completed compact summaries reveal with a lighter/faster blur than assistant text.
- Running summaries do not use the completed reveal.
- Expanding details does not restart the reveal.
- Existing completed-turn raw-output hiding behavior remains intact.
```
