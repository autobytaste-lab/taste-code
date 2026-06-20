# Simple Terminal Panel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Remove the redundant embedded terminal pane header and simplify the remaining terminal top bar while preserving all terminal controls.

**Architecture:** This is a focused Flutter UI refactor in the existing terminal panel component. The terminal session model, shell layout, PTY/WebSocket lifecycle, and xterm theme remain unchanged; only presentation widgets in `terminal_panel.dart` change, with a small regression test to prevent reintroducing duplicate header chrome.

**Tech Stack:** Flutter, Dart, `flutter_test`, xterm Flutter terminal widget.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`
  - Remove `_TerminalPaneHeader` from `_TerminalPane`.
  - Delete the now-unused `_TerminalPaneHeader` widget class.
  - Simplify `_TerminalTopBar` layout and `_TerminalTab` style.
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add `dart:io` import for a focused source regression test.
  - Add a test that fails while `_TerminalPaneHeader` and the prominent standalone `Terminal` top-bar label still exist.

## Task 1: Add Failing Regression Test

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add the file-system import**

At the top of `clients/flutter/tastecode_ui/test/widget_test.dart`, change the imports from:

```dart
import 'dart:async';
import 'dart:convert';
```

to:

```dart
import 'dart:async';
import 'dart:convert';
import 'dart:io' as io;
```

- [ ] **Step 2: Add the failing regression test**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, inside `void main() {`, place this test after the existing `test('SkillDetail parses markdown', () { ... });` block or near the other lightweight non-widget tests:

```dart
test('terminal panel source keeps chrome simple', () {
  final source = io.File('lib/src/components/terminal_panel.dart').readAsStringSync();

  expect(source, isNot(contains('_TerminalPaneHeader(')));
  expect(source, isNot(contains('class _TerminalPaneHeader')));
  expect(source, isNot(contains("const Text(\n            'Terminal',")));
});
```

This test intentionally checks the local component source because `_TerminalPanel` and its subwidgets are private part-file widgets and cannot be instantiated directly from package tests without creating a public test harness or changing production API surface.

- [ ] **Step 3: Run the focused test and verify it fails**

Run from the Flutter package directory:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "terminal panel source keeps chrome simple"
```

Expected: FAIL. The failure should mention one or more unexpected matches for `_TerminalPaneHeader(`, `class _TerminalPaneHeader`, or the standalone top-bar `Terminal` text.

- [ ] **Step 4: Commit the failing test**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): cover simple terminal chrome"
```

## Task 2: Remove Redundant Pane Header

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`

- [ ] **Step 1: Remove `_TerminalPaneHeader` from `_TerminalPane`**

In `_TerminalPane.build`, replace this `ClipRect` child:

```dart
        child: ClipRect(
          child: Column(
            children: [
              _TerminalPaneHeader(terminal: terminal, active: active),
              Expanded(
                child: TerminalView(
                  terminal.terminal,
                  controller: terminal.controller,
                  autofocus: active,
                  backgroundOpacity: active ? 0.9 : 0.82,
                  theme: tasteCodeTerminalTheme,
                  textStyle: TerminalStyle(
                    fontSize: compact ? 12 : 13,
                    height: 1.22,
                    fontFamily: 'Menlo',
                    fontFamilyFallback: const [
                      'Monaco',
                      'SF Mono',
                      'Courier New',
                      'monospace',
                    ],
                  ),
                  padding: EdgeInsets.symmetric(
                    horizontal: compact ? 9 : 12,
                    vertical: compact ? 7 : 10,
                  ),
                  deleteDetection: isMobileLayout(context),
                  onSecondaryTapDown: (details, offset) async {
                    final selection = terminal.controller.selection;
                    if (selection != null) {
                      final text = terminal.terminal.buffer.getText(selection);
                      terminal.controller.clearSelection();
                      await Clipboard.setData(ClipboardData(text: text));
                      return;
                    }
                    final data = await Clipboard.getData('text/plain');
                    final text = data?.text;
                    if (text != null && text.isNotEmpty) {
                      terminal.terminal.paste(text);
                    }
                  },
                ),
              ),
            ],
          ),
        ),
```

with this simpler `ClipRect` child:

```dart
        child: ClipRect(
          child: TerminalView(
            terminal.terminal,
            controller: terminal.controller,
            autofocus: active,
            backgroundOpacity: active ? 0.9 : 0.82,
            theme: tasteCodeTerminalTheme,
            textStyle: TerminalStyle(
              fontSize: compact ? 12 : 13,
              height: 1.22,
              fontFamily: 'Menlo',
              fontFamilyFallback: const [
                'Monaco',
                'SF Mono',
                'Courier New',
                'monospace',
              ],
            ),
            padding: EdgeInsets.symmetric(
              horizontal: compact ? 9 : 12,
              vertical: compact ? 7 : 10,
            ),
            deleteDetection: isMobileLayout(context),
            onSecondaryTapDown: (details, offset) async {
              final selection = terminal.controller.selection;
              if (selection != null) {
                final text = terminal.terminal.buffer.getText(selection);
                terminal.controller.clearSelection();
                await Clipboard.setData(ClipboardData(text: text));
                return;
              }
              final data = await Clipboard.getData('text/plain');
              final text = data?.text;
              if (text != null && text.isNotEmpty) {
                terminal.terminal.paste(text);
              }
            },
          ),
        ),
```

- [ ] **Step 2: Delete the `_TerminalPaneHeader` class**

Remove this entire class from `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`:

```dart
class _TerminalPaneHeader extends StatelessWidget {
  const _TerminalPaneHeader({
    required this.terminal,
    required this.active,
  });

  final EmbeddedTerminalSession terminal;
  final bool active;

  @override
  Widget build(BuildContext context) {
    final title = terminal.title.trim().isNotEmpty
        ? terminal.title.trim()
        : terminal.name;
    return Container(
      height: 28,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      color: const Color(0x361f2430),
      child: Row(
        children: [
          Icon(
            terminal.running ? Icons.circle : Icons.circle_outlined,
            size: 9,
            color: active ? tcTerminalAccent : tcMuted,
          ),
          const SizedBox(width: 7),
          Expanded(
            child: Text(
              title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: active ? tcTerminalText : tcMuted,
                fontSize: 11,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
```

- [ ] **Step 3: Run the focused test and verify only top-bar style still fails**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "terminal panel source keeps chrome simple"
```

Expected: FAIL only because the top bar still contains the prominent standalone `Terminal` label. If the test still reports `_TerminalPaneHeader`, remove all remaining references before proceeding.

- [ ] **Step 4: Commit the pane-header removal**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor(ui): remove terminal pane header"
```

## Task 3: Simplify Top Bar and Tab Styling

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`

- [ ] **Step 1: Replace `_TerminalTopBar.build` with a quieter layout**

In `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`, replace the entire `_TerminalTopBar.build` method with:

```dart
  @override
  Widget build(BuildContext context) {
    final hasTerminals = terminals.isNotEmpty;
    return SizedBox(
      height: 28,
      child: Row(
        children: [
          const SizedBox(width: 8),
          if (!hasTerminals)
            const Text(
              'Terminal',
              style: TextStyle(color: tcMuted, fontSize: 11),
            )
          else
            Expanded(
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: [
                    for (final item in terminals)
                      _TerminalTab(
                        terminal: item,
                        selected: item.id == activeTerminalId,
                        onTap: () => onSelectTerminal(item.id),
                        onClose: readOnly ? null : () => onCloseTerminal(item.id),
                      ),
                  ],
                ),
              ),
            ),
          if (!hasTerminals) const Spacer(),
          if (cwd.trim().isNotEmpty) ...[
            const SizedBox(width: 8),
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 220),
              child: Text(
                cwd,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: tcMuted, fontSize: 10.5),
              ),
            ),
          ],
          const SizedBox(width: 4),
          if (readOnly)
            const Padding(
              padding: EdgeInsets.symmetric(horizontal: 8),
              child: Text(
                'Read-only output',
                style: TextStyle(color: tcMuted, fontSize: 10.5),
              ),
            )
          else ...[
            _TerminalToolbarButton(
              tooltip: 'Split terminal',
              icon: Icons.call_split,
              onPressed: onCreateTerminal,
            ),
            _TerminalToolbarButton(
              tooltip: 'Clear scrollback',
              icon: Icons.delete_sweep_outlined,
              onPressed: onClear,
            ),
          ],
          const SizedBox(width: 6),
        ],
      ),
    );
  }
```

This removes the prominent standalone label when terminal tabs exist, while retaining minimal empty-state context.

- [ ] **Step 2: Replace `_TerminalTab.build` styling**

In the `_TerminalTab` class, replace the current `build` method with:

```dart
  @override
  Widget build(BuildContext context) {
    final foreground = selected ? tcTerminalText : tcMuted;
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(6),
      child: Container(
        height: 22,
        margin: const EdgeInsets.only(right: 4),
        padding: const EdgeInsets.symmetric(horizontal: 7),
        decoration: BoxDecoration(
          color: selected ? const Color(0x18ffffff) : Colors.transparent,
          borderRadius: BorderRadius.circular(6),
          border: Border.all(
            color: selected ? const Color(0x33ffffff) : Colors.transparent,
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.circle,
              size: 7,
              color: terminal.running
                  ? (selected ? tcTerminalAccent : tcMuted)
                  : tcMuted.withValues(alpha: 0.45),
            ),
            const SizedBox(width: 6),
            Text(
              terminal.name,
              style: TextStyle(
                color: foreground,
                fontSize: 11,
                fontWeight: tcAppFontWeight,
              ),
            ),
            if (onClose != null) ...[
              const SizedBox(width: 4),
              Tooltip(
                message: 'Close terminal',
                child: InkResponse(
                  onTap: onClose,
                  radius: 9,
                  child: Icon(
                    Icons.close,
                    size: 12,
                    color: foreground.withValues(alpha: 0.65),
                  ),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
```

- [ ] **Step 3: Run the focused test and verify it passes**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "terminal panel source keeps chrome simple"
```

Expected: PASS.

- [ ] **Step 4: Run Dart formatter**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/terminal_panel.dart test/widget_test.dart
```

Expected: Formatter reports the two files as formatted or unchanged.

- [ ] **Step 5: Run focused widget test file**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS for all tests in `test/widget_test.dart`.

- [ ] **Step 6: Commit top-bar simplification**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "style(ui): simplify terminal top bar"
```

## Task 4: Full Verification

**Files:**
- Verify: `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`
- Verify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Run terminal source checks manually**

```bash
grep -n "_TerminalPaneHeader\|class _TerminalPaneHeader\|const Text(.*'Terminal'" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart || true
```

Expected: no `_TerminalPaneHeader` matches. A `Terminal` text match is acceptable only if it belongs to the no-terminal empty top-bar state, not the normal tabs-present layout.

- [ ] **Step 2: Run Flutter analysis**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS with no new analyzer errors.

- [ ] **Step 3: Run targeted Flutter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 4: Inspect git diff**

```bash
git -C /Users/dev/autobytaste/taste-code diff -- clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart clients/flutter/tastecode_ui/test/widget_test.dart
```

Expected: diff only contains terminal chrome simplification and the focused regression test.

- [ ] **Step 5: Commit verification notes if any final formatting changes occurred**

If Task 4 changed files, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "chore(ui): verify simple terminal panel"
```

If Task 4 changed no files, do not create an empty commit.

## Self-Review

- Spec coverage: the plan removes `_TerminalPaneHeader`, simplifies `_TerminalTopBar`, keeps terminal actions, preserves read-only text, and avoids browser/runtime changes.
- Placeholder scan: no `TBD`, `TODO`, or unspecified implementation steps remain.
- Type consistency: all referenced widget/class names match existing code: `_TerminalPane`, `_TerminalTopBar`, `_TerminalTab`, `_TerminalToolbarButton`, `EmbeddedTerminalSession`, `TerminalView`, `TerminalStyle`.
