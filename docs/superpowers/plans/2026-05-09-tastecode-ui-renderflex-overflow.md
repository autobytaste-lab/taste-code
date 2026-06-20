# TasteCode UI RenderFlex Overflow Fix Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Eliminate the captured TasteCode UI `RenderFlex overflowed by 2.8 pixels on the right` error and harden the composer metadata/footer layout against narrow-width and long-label overflow regressions.

**Architecture:** The likely overflow source is the composer metadata surface below the chat input, where a horizontal `Row` renders Branch / Provider / Model pills. The fix should keep the requested transparent styling, but change the layout to wrap or otherwise constrain pill content so small widths, long branch names, long provider labels, and long model names cannot overflow.

**Tech Stack:** Flutter/Dart widget layout, `flutter_test`, TasteCode `TasteCodeApp`, private part-file widgets in `lib/main.dart` and `lib/src/components/composer.dart`.

---

## Investigation Evidence

Captured telemetry:

- File: `.tastecode/diagnostics/session-1778315365160-0/issues.json`
- Source: `tastecode_ui.app_error`
- Context: `during layout`
- Library: `rendering library`
- Error: `A RenderFlex overflowed by 2.8 pixels on the right.`
- Event id: `ui-error-17`

Recent related UI edits:

- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - `_ComposerMetaPill` background changed to `Colors.transparent`.
- `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
  - `_TurnSummaryCard`, `_ToolActivityBlockState`, and `_ToolRowState` backgrounds changed to transparent.

Most likely affected surface:

- The line below the chat input that displays `Branch`, `Provider`, and `Model` pills.
- Relevant widgets:
  - `_ComposerMetaLine` in `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - `_ComposerMetaPill` in `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - `_ComposerGitBranch`, `_ComposerProviderMenu`, `_ComposerModelMenu` in the same file.

Likely root cause:

- `_ComposerMetaLine` uses `SingleChildScrollView(scrollDirection: Axis.horizontal)` containing a `Row` with three intrinsic-width pill/menu widgets.
- `_ComposerMetaPill` uses a fixed `height: 24`, horizontal padding, icon, fixed spacers, label text, flexible value text, and optional chevron.
- Under tight widths or text scale / platform rounding, a descendant `Row` inside a pill can exceed its constraints by a small amount. A 2.8px overflow is consistent with Flutter intrinsic layout rounding plus fixed spacers/padding in a near-fitting `Row`.
- The transparent-background change did not directly add width, but it removed visual fill while leaving the same border/padding/row structure. The user specifically referenced the metadata line, so this area should be tested and hardened.

Alternative surfaces to verify if the first hypothesis fails:

- `_TurnSummaryFileRow` in `conversation.dart`: row with `Expanded(file link)`, `+added`, `-removed`.
- `_ToolRowState` header rows in `conversation.dart`: rows with title/status/action chips.
- `_ToolActivityBlockState` summary/header rows in `conversation.dart`.

## File Structure

Modify:

- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - Replace `_ComposerMetaLine` horizontal scroll row with wrapping/responsive layout.
  - Make `_ComposerMetaPill` resilient under tight constraints.
  - Preserve transparent backgrounds from the current user-requested style change.

Test:

- `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add regression widget tests that pump narrow desktop/mobile sizes and fail on `FlutterError` messages containing `RenderFlex overflowed`.
  - Use `TasteCodeApp` where practical to test the real shell.

Optional if direct private-widget testing becomes necessary:

- Create `clients/flutter/tastecode_ui/test/composer_layout_regression_test.dart`
  - Import `package:tastecode_ui/main.dart` and pump `TasteCodeApp`; do not attempt to import private part-file classes directly from another library.

---

### Task 1: Add a Flutter overflow error trap helper

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add helper imports if missing**

At the top of `widget_test.dart`, keep the existing imports and add no new imports unless the test compiler requests them. The current imports are sufficient:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';
```

- [ ] **Step 2: Add an overflow matcher helper inside `main()` before the tests**

Insert this helper as the first statement inside `void main() {`:

```dart
  bool isRenderFlexOverflow(Object exception) {
    final message = exception.toString();
    return message.contains('RenderFlex overflowed') ||
        message.contains('A RenderFlex overflowed');
  }
```

- [ ] **Step 3: Run the current widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS. This helper alone should not change behavior.

- [ ] **Step 4: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: add ui overflow test helper"
```

---

### Task 2: Add a failing regression test for narrow composer metadata layout

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a narrow-layout regression test**

Append this test inside `main()` after the existing tests:

```dart
  testWidgets('composer metadata line does not RenderFlex overflow on narrow widths',
      (tester) async {
    tester.view.physicalSize = const Size(360, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final previousOnError = FlutterError.onError;
    final overflowErrors = <FlutterErrorDetails>[];
    FlutterError.onError = (details) {
      final exception = details.exception;
      if (isRenderFlexOverflow(exception)) {
        overflowErrors.add(details);
      }
      previousOnError?.call(details);
    };
    addTearDown(() => FlutterError.onError = previousOnError);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    expect(
      overflowErrors,
      isEmpty,
      reason: 'Composer metadata should wrap or constrain itself instead of '
          'overflowing when Branch/Provider/Model controls are shown.',
    );
  });
```

- [ ] **Step 2: Run the test and confirm current behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "composer metadata line does not RenderFlex overflow on narrow widths"
```

Expected before implementation: If the local reproduction matches telemetry, FAIL with collected `RenderFlex overflowed` details. If it passes, keep the test because it covers the captured surface, then add Task 3’s more targeted constraint hardening anyway.

- [ ] **Step 3: Commit the regression test**

If the test compiles:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: cover narrow composer metadata overflow"
```

---

### Task 3: Replace metadata horizontal Row with wrapping layout

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`

- [ ] **Step 1: Update `_ComposerMetaLine` to wrap instead of forcing one row**

Replace the `SingleChildScrollView` + `Row` inside `_ComposerMetaLine.build` with this `LayoutBuilder` + `Wrap`:

```dart
        child: LayoutBuilder(
          builder: (context, constraints) {
            final maxPillWidth = constraints.maxWidth.isFinite
                ? math.max(120.0, math.min(210.0, constraints.maxWidth))
                : 210.0;
            return Wrap(
              spacing: 6,
              runSpacing: 4,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                ConstrainedBox(
                  constraints: BoxConstraints(maxWidth: maxPillWidth),
                  child: _ComposerGitBranch(
                    status: gitStatus,
                    onSelected: onCheckoutBranch,
                  ),
                ),
                ConstrainedBox(
                  constraints: BoxConstraints(maxWidth: maxPillWidth),
                  child: _ComposerProviderMenu(
                    session: session,
                    choices: providerChoices,
                    loading: providerLoading,
                    error: providerError,
                    fallback: status,
                    onSelected: onSelectProvider,
                  ),
                ),
                ConstrainedBox(
                  constraints: BoxConstraints(maxWidth: maxPillWidth),
                  child: _ComposerModelMenu(
                    session: session,
                    choices: providerChoices,
                    modelChoices: modelChoices,
                    loading: providerLoading || modelLoading,
                    error: modelError,
                    onSelected: onSelectModel,
                  ),
                ),
              ],
            );
          },
        ),
```

The complete `_ComposerMetaLine.build` should still start with:

```dart
  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: Padding(
        padding: const EdgeInsets.only(left: 2),
```

and end with the matching closing parentheses.

- [ ] **Step 2: Run formatter**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/composer.dart test/widget_test.dart
```

Expected: formatter completes successfully.

- [ ] **Step 3: Run the targeted regression test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "composer metadata line does not RenderFlex overflow on narrow widths"
```

Expected: PASS.

- [ ] **Step 4: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "fix: wrap composer metadata controls"
```

---

### Task 4: Harden `_ComposerMetaPill` against tight child constraints

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`

- [ ] **Step 1: Replace fixed width constraints with LayoutBuilder-aware constraints**

In `_ComposerMetaPill.build`, replace the `return Container(...)` block with this structure, preserving `borderColor` and `backgroundColor` as currently computed:

```dart
    return LayoutBuilder(
      builder: (context, constraints) {
        final maxWidth = constraints.maxWidth.isFinite
            ? math.max(96.0, math.min(210.0, constraints.maxWidth))
            : 210.0;
        return ConstrainedBox(
          constraints: BoxConstraints(maxWidth: maxWidth),
          child: Container(
            height: 24,
            padding: const EdgeInsets.symmetric(horizontal: 7),
            decoration: BoxDecoration(
              color: backgroundColor,
              borderRadius: BorderRadius.circular(7),
              border: Border.all(color: borderColor),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  loading ? Icons.sync : icon,
                  size: 12,
                  color: error
                      ? _red
                      : loading
                          ? _yellow
                          : color,
                ),
                const SizedBox(width: 5),
                Flexible(
                  flex: 0,
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 9,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                ),
                const SizedBox(width: 5),
                Flexible(
                  child: Text(
                    value,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: error ? _red : valueColor,
                      fontSize: 11,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                ),
                if (chevron) ...[
                  const SizedBox(width: 2),
                  Icon(
                    Icons.expand_more,
                    color: error ? _red : _muted,
                    size: 13,
                  ),
                ],
              ],
            ),
          ),
        );
      },
    );
```

This keeps the transparent background while making both label and value eligible for ellipsis under constrained widths.

- [ ] **Step 2: Format**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/composer.dart
```

- [ ] **Step 3: Run targeted test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "composer metadata line does not RenderFlex overflow on narrow widths"
```

Expected: PASS.

- [ ] **Step 4: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart
git commit -m "fix: constrain composer metadata pills"
```

---

### Task 5: Add a focused regression test for long metadata labels

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add test covering long visible metadata text**

Append this test inside `main()`:

```dart
  testWidgets('long composer-adjacent metadata text is ellipsized without overflow',
      (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final previousOnError = FlutterError.onError;
    final overflowErrors = <FlutterErrorDetails>[];
    FlutterError.onError = (details) {
      final exception = details.exception;
      if (isRenderFlexOverflow(exception)) {
        overflowErrors.add(details);
      }
      previousOnError?.call(details);
    };
    addTearDown(() => FlutterError.onError = previousOnError);

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: Align(
            alignment: Alignment.bottomCenter,
            child: SizedBox(
              width: 190,
              child: Row(
                children: const [
                  Icon(Icons.hub_outlined, size: 12),
                  SizedBox(width: 5),
                  Flexible(
                    flex: 0,
                    child: Text(
                      'Provider',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  SizedBox(width: 5),
                  Flexible(
                    child: Text(
                      'very-long-provider-and-model-label-that-must-not-overflow',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  SizedBox(width: 2),
                  Icon(Icons.expand_more, size: 13),
                ],
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(overflowErrors, isEmpty);
  });
```

This test intentionally mirrors `_ComposerMetaPill`’s row structure because the widget is private to `main.dart` part files.

- [ ] **Step 2: Run the new test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --name "long composer-adjacent metadata text is ellipsized without overflow"
```

Expected: PASS.

- [ ] **Step 3: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: cover long metadata text overflow"
```

---

### Task 6: Verify adjacent conversation surfaces remain visually transparent and overflow-safe

**Files:**
- Inspect: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Modify only if a new overflow is reproduced.

- [ ] **Step 1: Inspect likely adjacent rows**

Read these sections:

```bash
sed -n '2440,2515p' /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart
sed -n '2780,2865p' /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart
sed -n '3150,3230p' /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart
```

Confirm these widgets use `Expanded`, `Flexible`, `Wrap`, or `TextOverflow.ellipsis` for long dynamic strings:

- `_TurnSummaryFileRow`
- `_ToolActivityBlockState`
- `_ToolRowState`

- [ ] **Step 2: If a row has unbounded fixed children, update only that row**

Pattern to use for text-bearing rows:

```dart
Row(
  children: [
    Expanded(
      child: Text(
        dynamicText,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
    ),
    const SizedBox(width: 8),
    trailingFixedWidget,
  ],
)
```

Do not reintroduce background fills; keep the user-requested transparent styling.

- [ ] **Step 3: Run widget tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 4: Commit only if code changed**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "fix: harden conversation inline rows"
```

---

### Task 7: Full verification before completion

**Files:**
- Verify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Verify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Format all touched Dart files**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/composer.dart lib/src/components/conversation.dart test/widget_test.dart
```

Expected: no formatting errors.

- [ ] **Step 2: Analyze Flutter project**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new analyzer errors.

- [ ] **Step 3: Run focused widget tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 4: Run the broader Flutter tests if time permits**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS or only pre-existing unrelated failures documented with exact failure names.

- [ ] **Step 5: Inspect final diff**

```bash
cd /Users/dev/autobytaste/taste-code
git diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
```

Confirm:

- No background color was reintroduced for the requested transparent UI elements.
- Metadata controls wrap or constrain under narrow widths.
- Tests catch `RenderFlex overflowed` errors.

- [ ] **Step 6: Final commit**

If Task 7 produced additional changes:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: verify tastecode ui overflow fix"
```

---

## Self-Review

Spec coverage:

- Captured telemetry investigated: yes, documented from `.tastecode/diagnostics/session-1778315365160-0`.
- Likely root cause included: yes, composer metadata `Row` / pill layout under tight constraints.
- Affected UI surface included: yes, Branch / Provider / Model line below chat input; adjacent conversation surfaces listed.
- Files to inspect included: yes, exact Flutter files and line-area widgets named.
- Tests to add included: yes, two widget tests with concrete code.
- Implementation steps included: yes, TDD-style tasks with commands and commits.

Placeholder scan:

- No `TBD`, `TODO`, or unspecified implementation steps remain.

Type consistency:

- Uses existing project classes: `TasteCodeApp`, `TasteCodeApi`, `FlutterErrorDetails`.
- Uses existing Flutter APIs: `tester.view.physicalSize`, `tester.view.devicePixelRatio`, `FlutterError.onError`, `Wrap`, `LayoutBuilder`, `ConstrainedBox`.
