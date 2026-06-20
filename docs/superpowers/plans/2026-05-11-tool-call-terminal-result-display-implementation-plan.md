# Tool Call Terminal Result Display Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Failed shell tool calls display as clean terminal transcripts for users while preserving raw model-facing retry guidance for runtime/debug details.

**Architecture:** Implement a Flutter-side display formatter for terminal tools that derives stdout/stderr from structured bash JSON, including JSON embedded inside the known repairable failure wrapper. Keep `RuntimeTool.output` unchanged for compatibility and full-detail/copy-debug affordances; only the primary terminal transcript and status metadata use the cleaned display representation.

**Tech Stack:** Flutter/Dart (`clients/flutter/tastecode_ui`), existing `main.dart` part files, Flutter unit/widget tests via `flutter test`.

---

## File Structure

- `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
  - Add public helper `terminalToolDisplayOutput(RuntimeTool tool)` for testable terminal display extraction.
  - Add private parsing helpers for the exact repairable runtime wrapper and embedded bash JSON.
  - Update `toolStatusMeta` to read status from embedded bash JSON for terminal tools when `RuntimeTool.output` is wrapped.
- `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
  - Replace `_runToolDisplayOutput(tool)` with `terminalToolDisplayOutput(tool)` inside `_RunToolShellDetail`.
  - Delete the now-duplicated private `_runToolDisplayOutput` helper from the component file.
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add focused helper tests for wrapped bash failure cleanup, plain bash JSON, non-JSON wrapper fallback, successful bash output, and non-terminal raw output preservation.

---

### Task 1: Add failing terminal display formatter tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Insert tests after the existing `summarizeToolInput extracts file paths from JSON input` test**

Add this block immediately after that test:

```dart
  test('terminalToolDisplayOutput cleans wrapped bash failure JSON', () {
    final bashResult = jsonEncode({
      'stdout': 'first line\n',
      'stderr':
          'go: cannot find main module, but found .git/config in /repo\n'
              '\tto create a module there, run:\n'
              '\tgo mod init\n',
      'interrupted': false,
      'returnCodeInterpretation': 'exit_code:1',
      'noOutputExpected': false,
    });
    final tool = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: jsonEncode({'command': 'go test ./...'}),
      output:
          'Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\n'
          'Output:\n'
          '$bashResult\n'
          'Error: bash command failed with exit_code:1',
      isError: true,
      running: false,
    );

    final display = terminalToolDisplayOutput(tool);

    expect(display, 'first line\n'
        'go: cannot find main module, but found .git/config in /repo\n'
        '\tto create a module there, run:\n'
        '\tgo mod init');
    expect(display, isNot(contains('Tool execution failed')));
    expect(display, isNot(contains('Diagnose the failure')));
    expect(display, isNot(contains('{"stdout"')));
    expect(display, isNot(contains('Error: bash command failed')));
    expect(toolLineStatusText(tool), 'exit 1');
    expect(toolLineFailed(tool), isTrue);
  });

  test('terminalToolDisplayOutput joins plain bash stdout and stderr', () {
    final tool = RuntimeTool(
      id: 'call-2',
      name: 'bash',
      input: jsonEncode({'command': 'printf out; printf err >&2'}),
      output: jsonEncode({
        'stdout': 'out\n',
        'stderr': 'err\n',
        'interrupted': false,
        'returnCodeInterpretation': 'exit_code:2',
      }),
      isError: true,
      running: false,
    );

    expect(terminalToolDisplayOutput(tool), 'out\nerr');
    expect(toolLineStatusText(tool), 'exit 2');
  });

  test('terminalToolDisplayOutput strips wrapper when embedded JSON is absent', () {
    final tool = RuntimeTool(
      id: 'call-3',
      name: 'bash',
      input: jsonEncode({'command': 'broken'}),
      output:
          'Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\n'
          'Output:\n'
          'shell reported an unusual failure\n'
          'Error: bash command failed with exit_code:1',
      isError: true,
      running: false,
    );

    final display = terminalToolDisplayOutput(tool);

    expect(display, 'shell reported an unusual failure');
    expect(display, isNot(contains('Tool execution failed')));
    expect(display, isNot(contains('Diagnose the failure')));
    expect(display, isNot(contains('Error: bash command failed')));
  });

  test('terminalToolDisplayOutput leaves successful bash output clean', () {
    final tool = RuntimeTool(
      id: 'call-4',
      name: 'bash',
      input: jsonEncode({'command': 'printf ok'}),
      output: jsonEncode({
        'stdout': 'ok\n',
        'stderr': '',
        'interrupted': false,
        'returnCodeInterpretation': 'exit_code:0',
      }),
      isError: false,
      running: false,
    );

    expect(terminalToolDisplayOutput(tool), 'ok');
    expect(toolLineStatusText(tool), 'success');
  });

  test('terminalToolDisplayOutput preserves non-terminal output', () {
    final tool = RuntimeTool(
      id: 'call-5',
      name: 'read_file',
      input: jsonEncode({'path': 'README.md'}),
      output:
          'Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\n'
          'Output:\n'
          'read failed\n'
          'Error: read failed',
      isError: true,
      running: false,
    );

    expect(terminalToolDisplayOutput(tool), tool.output);
  });
```

- [x] **Step 2: Run the new tests to verify they fail**

Run from the repo root:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name terminalToolDisplayOutput
```

Expected: FAIL with errors like `Method not found: 'terminalToolDisplayOutput'`.

- [x] **Step 3: Commit the failing tests**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "test: cover terminal tool display cleanup"
```

---

### Task 2: Implement terminal output cleanup helper

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Add the public formatter and private wrapper helpers**

In `presentation_helpers.dart`, insert this code immediately before `String toolStatusMeta(RuntimeTool tool) {`:

```dart
const String _repairableToolFailurePrefix =
    'Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.';
const String _repairableToolFailureOutputMarker = 'Output:';

String terminalToolDisplayOutput(RuntimeTool tool) {
  if (!isExecutionTool(tool)) {
    return tool.output.trim().isNotEmpty ? tool.output : tool.input;
  }
  final outputMap = _terminalToolDisplayOutputMap(tool);
  if (outputMap.isNotEmpty) {
    final stdout = _firstKnownToolString(outputMap, const ['stdout']);
    final stderr = _nonLegacyTimeoutStderrLines(
      _firstKnownToolString(outputMap, const ['stderr']),
    ).join('\n');
    final error = _firstKnownToolString(outputMap, const [
      'error',
      'message',
      'detail',
    ]);
    final parts = <String>[
      if (stdout.trim().isNotEmpty) stdout.trimRight(),
      if (stderr.trim().isNotEmpty) stderr.trimRight(),
      if (error.trim().isNotEmpty) error.trimRight(),
    ];
    if (parts.isNotEmpty) {
      return parts.join('\n');
    }
  }

  final stripped = _stripRepairableToolFailureWrapper(tool.output);
  if (stripped.trim().isNotEmpty) {
    return stripped.trimRight();
  }
  return tool.output.trim().isNotEmpty ? tool.output : tool.input;
}

Map<String, dynamic> _terminalToolDisplayOutputMap(RuntimeTool tool) {
  if (!isExecutionTool(tool)) {
    return const <String, dynamic>{};
  }
  final direct = _decodeToolMap(tool.output);
  if (direct.isNotEmpty) {
    return direct;
  }
  final stripped = _stripRepairableToolFailureWrapper(tool.output);
  if (stripped.trim().isEmpty) {
    return const <String, dynamic>{};
  }
  final embedded = _decodeToolMap(stripped);
  if (embedded.isNotEmpty) {
    return embedded;
  }
  final jsonObject = _leadingJsonObjectText(stripped);
  if (jsonObject.isEmpty) {
    return const <String, dynamic>{};
  }
  return _decodeToolMap(jsonObject);
}

String _stripRepairableToolFailureWrapper(String raw) {
  final normalized = raw.replaceAll('\r\n', '\n').replaceAll('\r', '\n').trim();
  if (!normalized.startsWith(_repairableToolFailurePrefix)) {
    return '';
  }
  var body = normalized.substring(_repairableToolFailurePrefix.length).trimLeft();
  if (body.startsWith(_repairableToolFailureOutputMarker)) {
    body = body.substring(_repairableToolFailureOutputMarker.length).trimLeft();
  }
  final lines = body.split('\n');
  while (lines.isNotEmpty && _isRepairableToolFailureErrorLine(lines.last)) {
    lines.removeLast();
  }
  return lines.join('\n').trimRight();
}

bool _isRepairableToolFailureErrorLine(String line) {
  final trimmed = line.trim();
  if (trimmed.isEmpty) {
    return true;
  }
  final lower = trimmed.toLowerCase();
  return lower.startsWith('error: bash command failed') ||
      lower.startsWith('error: command failed') ||
      lower.startsWith('error: tool execution failed');
}

String _leadingJsonObjectText(String text) {
  final trimmed = text.trimLeft();
  if (!trimmed.startsWith('{')) {
    return '';
  }
  var depth = 0;
  var inString = false;
  var escaping = false;
  for (var index = 0; index < trimmed.length; index += 1) {
    final codeUnit = trimmed.codeUnitAt(index);
    if (inString) {
      if (escaping) {
        escaping = false;
      } else if (codeUnit == 0x5c) {
        escaping = true;
      } else if (codeUnit == 0x22) {
        inString = false;
      }
      continue;
    }
    if (codeUnit == 0x22) {
      inString = true;
    } else if (codeUnit == 0x7b) {
      depth += 1;
    } else if (codeUnit == 0x7d) {
      depth -= 1;
      if (depth == 0) {
        return trimmed.substring(0, index + 1);
      }
    }
  }
  return '';
}
```

- [x] **Step 2: Run the formatter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name terminalToolDisplayOutput
```

Expected: the `terminalToolDisplayOutput` display assertions pass, but the wrapped failure status assertion may still fail with `Expected: 'exit 1' Actual: 'error'`.

- [x] **Step 3: Do not commit yet**

This task is incomplete until status metadata also uses embedded bash JSON in Task 3.

---

### Task 3: Preserve exit status for wrapped bash failures

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Update `toolStatusMeta` to use terminal display metadata**

Replace the current `toolStatusMeta` function:

```dart
String toolStatusMeta(RuntimeTool tool) {
  final outputMap = _decodeToolMap(tool.output);
  final status = _toolStatusLabel(tool, outputMap);
  final duration = _toolDurationLabel(outputMap);
  return [
    if (status.isNotEmpty) status,
    if (duration.isNotEmpty) duration,
  ].join(' · ');
}
```

with:

```dart
String toolStatusMeta(RuntimeTool tool) {
  final outputMap = isExecutionTool(tool)
      ? _terminalToolDisplayOutputMap(tool)
      : _decodeToolMap(tool.output);
  final status = _toolStatusLabel(tool, outputMap);
  final duration = _toolDurationLabel(outputMap);
  return [
    if (status.isNotEmpty) status,
    if (duration.isNotEmpty) duration,
  ].join(' · ');
}
```

- [x] **Step 2: Run the focused formatter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name terminalToolDisplayOutput
```

Expected: PASS. The wrapped failure test should now report `toolLineStatusText(tool) == 'exit 1'`.

- [x] **Step 3: Run nearby status regression tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name "tool timeout output is classified as failed not success"
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name "legacy timeout marker with stdout displays as completed run result"
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name "late stale timeout does not replace real command failure output"
```

Expected: all PASS.

- [x] **Step 4: Commit the formatter implementation**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "fix: clean terminal tool display output"
```

---

### Task 4: Wire the conversation terminal pane to the new helper

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Replace the private helper call**

In `_RunToolShellDetail.build`, replace:

```dart
    final output = _runToolDisplayOutput(tool).trimRight();
```

with:

```dart
    final output = terminalToolDisplayOutput(tool).trimRight();
```

- [x] **Step 2: Delete the duplicated private `_runToolDisplayOutput` function**

Remove this entire function from `conversation.dart`:

```dart
String _runToolDisplayOutput(RuntimeTool tool) {
  final outputMap = _decodeToolMap(tool.output);
  if (outputMap.isEmpty) {
    return tool.output.trim().isNotEmpty ? tool.output : tool.input;
  }
  final stdout = _firstKnownToolString(outputMap, const ['stdout']);
  final stderr = _nonLegacyTimeoutStderrLines(
    _firstKnownToolString(outputMap, const ['stderr']),
  ).join('\n');
  final error = _firstKnownToolString(outputMap, const [
    'error',
    'message',
    'detail',
  ]);
  final parts = <String>[
    if (stdout.trim().isNotEmpty) stdout.trimRight(),
    if (stderr.trim().isNotEmpty) stderr.trimRight(),
    if (error.trim().isNotEmpty) error.trimRight(),
  ];
  if (parts.isNotEmpty) {
    return parts.join('\n');
  }
  return previewText(tool.output, max: 1200);
}
```

- [x] **Step 3: Run analyzer for the Flutter app**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: PASS with no `undefined_identifier` errors for `terminalToolDisplayOutput` and no unused private helper warnings for `_runToolDisplayOutput`.

- [x] **Step 4: Run the shell display tests again**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name terminalToolDisplayOutput
```

Expected: PASS.

- [x] **Step 5: Run the existing smoke widget test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name "renders TasteCode shell"
```

Expected: PASS.

- [x] **Step 6: Commit the UI wiring**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/conversation.dart
git commit -m "fix: use cleaned output in terminal tool pane"
```

---

### Task 5: Full validation and cleanup

**Files:**
- Validate: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
- Validate: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Validate: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Run all Flutter model tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [x] **Step 2: Run all Flutter widget tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart
```

Expected: PASS.

- [x] **Step 3: Run analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: PASS.

- [x] **Step 4: Verify no primary UI code references the old helper**

```bash
cd /Users/dev/autobytaste/taste-code && rg "_runToolDisplayOutput|Tool execution failed\. Diagnose" clients/flutter/tastecode_ui/lib clients/flutter/tastecode_ui/test
```

Expected:
- No `_runToolDisplayOutput` matches.
- `Tool execution failed. Diagnose` appears only in tests or wrapper-detection constants, not in conversation rendering code.

- [x] **Step 5: Inspect git diff**

```bash
cd /Users/dev/autobytaste/taste-code && git diff --stat && git diff -- clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart clients/flutter/tastecode_ui/lib/src/components/conversation.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected:
- Only the three planned Flutter files changed by this implementation.
- `RuntimeTool.output` remains unchanged as raw data.
- The full-detail/copy-detail code paths are not removed.

- [x] **Step 6: Commit validation fixes if any were needed**

If Step 1-5 required any corrections, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart clients/flutter/tastecode_ui/lib/src/components/conversation.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "chore: validate terminal display cleanup"
```

If no corrections were needed, do not create an empty commit.

---

## Self-Review

**Spec coverage:**
- Hide internal retry guidance: Task 1 tests assert the known wrapper text is excluded; Task 2 implements exact wrapper stripping.
- Terminal transcript output: Task 4 wires `_RunToolShellDetail` to `terminalToolDisplayOutput`; `_runToolShellText` continues to add the `$ <command>` prompt once.
- stdout/stderr preservation and order: Task 1 tests stdout before stderr; Task 2 joins stdout then stderr while preserving line breaks via `trimRight()` only.
- Exit status visibility: Task 1 tests `toolLineStatusText(tool) == 'exit 1'`; Task 3 makes status metadata read embedded bash JSON.
- Model-facing detail preservation: no task mutates `RuntimeTool.output`; raw output remains available to full-detail/copy-detail paths.
- Non-terminal behavior: Task 1 includes `read_file` preservation; Task 2 returns raw output for non-execution tools.
- No Go runtime behavior change: plan is UI-only per the approved fallback approach, so Go tests are not required.

**Placeholder scan:** No `TBD`, no unfilled TODOs, no unspecified edge handling. Every code change has concrete code and commands.

**Type consistency:** New public helper is consistently named `terminalToolDisplayOutput(RuntimeTool tool)`. Private helpers use existing `RuntimeTool`, `Map<String, dynamic>`, `isExecutionTool`, `_decodeToolMap`, `_firstKnownToolString`, `_nonLegacyTimeoutStderrLines`, and `_toolStatusLabel` APIs already present in `presentation_helpers.dart`.
