# Simple Terminal Panel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Remove the redundant per-pane terminal header and make the embedded terminal body visually flat and minimal while preserving terminal controls and split behavior.

**Architecture:** Keep `_TerminalTopBar` as the only terminal identity/control header. Add a small `@visibleForTesting` terminal panel harness so focused widget tests can instantiate the private panel without driving runtime WebSocket creation. Then simplify `_TerminalPane` by removing `_TerminalPaneHeader` and replacing active/inactive card borders with a flat dark surface plus existing split dividers.

**Tech Stack:** Flutter, Dart, `flutter_test`, `xterm`/`TerminalView`.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`
  - Adds `buildTerminalPanelForTesting(...)` as a `@visibleForTesting` top-level helper.
  - Removes `_TerminalPaneHeader` from pane rendering.
  - Flattens `_TerminalPane` decoration while preserving `TerminalView` behavior.
- Create: `clients/flutter/tastecode_ui/test/terminal_panel_test.dart`
  - Focused widget tests for top-bar visibility, redundant header removal, split dividers, and selection callbacks.
- Read-only reference: `docs/superpowers/specs/2026-05-15-simple-terminal-panel-design.md`
  - Approved design and acceptance criteria.

---

### Task 1: Add focused terminal panel widget tests

**Files:**
- Create: `clients/flutter/tastecode_ui/test/terminal_panel_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`

- [ ] **Step 1: Add the test-only terminal panel builder**

In `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`, add this top-level helper immediately after `_TerminalPanel` and before `_TerminalResizeHandle`:

```dart
@visibleForTesting
Widget buildTerminalPanelForTesting({
  required List<EmbeddedTerminalSession> terminals,
  String? activeTerminalId,
  required ValueChanged<String> onSelectTerminal,
  VoidCallback? onCreateTerminal,
  ValueChanged<String>? onCloseTerminal,
  VoidCallback? onClear,
  ValueChanged<double>? onResizeHeight,
  bool readOnly = false,
}) {
  return _TerminalPanel(
    terminals: terminals,
    activeTerminalId: activeTerminalId,
    onSelectTerminal: onSelectTerminal,
    onCreateTerminal: onCreateTerminal ?? () {},
    onCloseTerminal: onCloseTerminal ?? (_) {},
    onClear: onClear ?? () {},
    onResizeHeight: onResizeHeight ?? (_) {},
    readOnly: readOnly,
  );
}
```

This helper is intentionally `@visibleForTesting`; production code should continue to use `_TerminalPanel` directly.

- [ ] **Step 2: Create the failing widget tests**

Create `clients/flutter/tastecode_ui/test/terminal_panel_test.dart` with this content:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

Widget _wrapTerminalPanel({
  required List<EmbeddedTerminalSession> terminals,
  String? activeTerminalId,
  required ValueChanged<String> onSelectTerminal,
  bool readOnly = false,
}) {
  return MaterialApp(
    home: Scaffold(
      body: SizedBox(
        width: 900,
        height: 420,
        child: buildTerminalPanelForTesting(
          terminals: terminals,
          activeTerminalId: activeTerminalId,
          onSelectTerminal: onSelectTerminal,
          readOnly: readOnly,
        ),
      ),
    ),
  );
}

EmbeddedTerminalSession _terminal({
  required String id,
  required String name,
  String cwd = '/Users/dev/workspace/taste-code',
  String title = '',
}) {
  final session = EmbeddedTerminalSession(id: id, name: name, cwd: cwd);
  session.title = title;
  return session;
}

void main() {
  testWidgets('terminal top bar remains the only visible terminal header',
      (tester) async {
    final terminal = _terminal(
      id: 'terminal-1',
      name: 'Terminal 1',
      title: 'shell title from runtime',
    );
    addTearDown(terminal.dispose);

    await tester.pumpWidget(
      _wrapTerminalPanel(
        terminals: [terminal],
        activeTerminalId: terminal.id,
        onSelectTerminal: (_) {},
      ),
    );
    await tester.pump();

    expect(find.text('Terminal'), findsOneWidget);
    expect(find.text('Terminal 1'), findsOneWidget);
    expect(find.text('shell title from runtime'), findsNothing);
    expect(find.byIcon(Icons.call_split), findsOneWidget);
    expect(find.byIcon(Icons.delete_sweep_outlined), findsOneWidget);
  });

  testWidgets('split terminals keep dividers and pane selection callbacks',
      (tester) async {
    final first = _terminal(id: 'terminal-1', name: 'Terminal 1');
    final second = _terminal(id: 'terminal-2', name: 'Terminal 2');
    addTearDown(first.dispose);
    addTearDown(second.dispose);
    final selected = <String>[];

    await tester.pumpWidget(
      _wrapTerminalPanel(
        terminals: [first, second],
        activeTerminalId: first.id,
        onSelectTerminal: selected.add,
      ),
    );
    await tester.pump();

    expect(find.byType(VerticalDivider), findsOneWidget);
    expect(find.byType(Divider), findsOneWidget);
    expect(find.text('Terminal 1'), findsOneWidget);
    expect(find.text('Terminal 2'), findsOneWidget);

    await tester.tap(find.text('Terminal 2'));
    await tester.pump();

    expect(selected, contains('terminal-2'));
  });

  testWidgets('read-only terminal keeps top label without action buttons',
      (tester) async {
    final terminal = _terminal(id: 'terminal-1', name: 'Terminal 1');
    addTearDown(terminal.dispose);

    await tester.pumpWidget(
      _wrapTerminalPanel(
        terminals: [terminal],
        activeTerminalId: terminal.id,
        onSelectTerminal: (_) {},
        readOnly: true,
      ),
    );
    await tester.pump();

    expect(find.text('Terminal'), findsOneWidget);
    expect(find.text('Read-only output'), findsOneWidget);
    expect(find.byIcon(Icons.call_split), findsNothing);
    expect(find.byIcon(Icons.delete_sweep_outlined), findsNothing);
  });
}
```

- [ ] **Step 3: Run the focused tests to verify the current UI fails the new expectation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/terminal_panel_test.dart
```

Expected before the UI change: FAIL in `terminal top bar remains the only visible terminal header` because `_TerminalPaneHeader` still renders the runtime title text `shell title from runtime`.

- [ ] **Step 4: Commit the failing tests and test helper**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/terminal_panel_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): cover simple terminal panel chrome"
```

---

### Task 2: Remove the redundant pane header and flatten pane chrome

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/terminal_panel_test.dart`

- [ ] **Step 1: Replace `_TerminalPane.build` with flat pane rendering**

In `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`, replace the entire `_TerminalPane.build` method with this implementation:

```dart
  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.translucent,
      onTap: onTap,
      child: ColoredBox(
        color: tcTerminalPaneBackground,
        child: ClipRect(
          child: TerminalView(
            terminal.terminal,
            controller: terminal.controller,
            autofocus: active,
            backgroundOpacity: 0.9,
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
      ),
    );
  }
```

This removes the internal `Column`, removes `_TerminalPaneHeader`, and removes active/inactive border decoration from each pane.

- [ ] **Step 2: Delete the unused `_TerminalPaneHeader` class**

In `clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart`, delete the entire class from:

```dart
class _TerminalPaneHeader extends StatelessWidget {
```

through its closing brace immediately before:

```dart
class _TerminalTopBar extends StatelessWidget {
```

No replacement header should be added.

- [ ] **Step 3: Run Dart format**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/terminal_panel.dart test/terminal_panel_test.dart
```

Expected: both files are formatted successfully.

- [ ] **Step 4: Run the focused terminal panel tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/terminal_panel_test.dart
```

Expected: PASS. The first test should now confirm that only the top terminal bar exposes terminal identity and the runtime title text is absent.

- [ ] **Step 5: Commit the implementation**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/terminal_panel_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "fix(ui): simplify terminal panel chrome"
```

---

### Task 3: Verify broader Flutter UI behavior

**Files:**
- Test: `clients/flutter/tastecode_ui/test/terminal_panel_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Run the focused terminal tests again**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/terminal_panel_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run the broader widget test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS. This guards against regressions in the shell, mobile/read-only terminal handoff assertions, and unrelated browser preview widgets that share the same exported library.

- [ ] **Step 3: Inspect the final diff for scope control**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat HEAD~2..HEAD -- \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/terminal_panel_test.dart

git -C /Users/dev/autobytaste/taste-code diff HEAD~2..HEAD -- \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/terminal_panel_test.dart
```

Expected: only the terminal panel helper/tests and terminal pane chrome changed. There should be no changes to browser preview code.

- [ ] **Step 4: Commit verification note if test-only adjustments were required**

If Step 1 and Step 2 passed without any additional file changes, do not create a commit. If you had to adjust tests or terminal panel code during verification, commit only those final adjustments:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/terminal_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/terminal_panel_test.dart

git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): verify simple terminal panel"
```
