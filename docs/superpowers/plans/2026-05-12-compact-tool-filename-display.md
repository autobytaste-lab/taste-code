# Compact Tool Filename Display Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ensure the main Flutter chat compact tool row shows the basename for any file-changing tool when a path is available.

**Architecture:** Keep the fix in Flutter presentation helpers, where compact tool labels are already built. Add focused helper tests first, then adjust `toolHumanLabel()` / target extraction so file-changing tools reliably render action plus basename while preserving existing non-file tool behavior.

**Tech Stack:** Dart, Flutter, `flutter_test`, existing TasteCode UI helper functions in `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add pure helper tests for `buildToolLineSummary()` file-changing compact titles.
  - Keep tests near the existing `summarizeToolInput extracts file paths from JSON input` and tool-display helper tests.

- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
  - Keep display logic in the presentation helper layer.
  - Add one small private helper for file-change action labels if needed.
  - Ensure `toolHumanLabel()` and `_toolTargetLabel()` produce basename targets for file-changing tools with paths.

No Go files should change for this implementation.

---

### Task 1: Add failing compact filename tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Insert the helper test group**

In `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, immediately after the existing test named `summarizeToolInput extracts file paths from JSON input`, add this test group:

```dart
  group('buildToolLineSummary compact file-changing titles', () {
    RuntimeTool tool({
      required String name,
      required Map<String, Object?> input,
      Map<String, Object?> output = const {},
      bool running = false,
      bool isError = false,
    }) {
      return RuntimeTool(
        id: 'tool-$name',
        name: name,
        input: jsonEncode(input),
        output: output.isEmpty ? '' : jsonEncode(output),
        isError: isError,
        running: running,
      );
    }

    test('write_file title includes basename and preserves full path', () {
      final summary = buildToolLineSummary(tool(
        name: 'write_file',
        input: {
          'path': '/repo/lib/example.dart',
          'content': 'void main() {}\n',
        },
      ));

      expect(summary.title, 'wrote example.dart');
      expect(summary.filePath, '/repo/lib/example.dart');
    });

    test('running write_file title uses progressive verb and basename', () {
      final summary = buildToolLineSummary(tool(
        name: 'write_file',
        input: {
          'path': '/repo/lib/example.dart',
          'content': 'void main() {}\n',
        },
        running: true,
      ));

      expect(summary.title, 'writing example.dart');
      expect(summary.filePath, '/repo/lib/example.dart');
    });

    test('edit_file title includes basename', () {
      final summary = buildToolLineSummary(tool(
        name: 'edit_file',
        input: {
          'path': '/repo/lib/example.dart',
          'old_string': 'old',
          'new_string': 'new',
        },
      ));

      expect(summary.title, 'edited example.dart');
      expect(summary.filePath, '/repo/lib/example.dart');
    });

    test('create_file title includes basename', () {
      final summary = buildToolLineSummary(tool(
        name: 'create_file',
        input: {
          'path': '/repo/config/example.json',
          'content': '{}\n',
        },
      ));

      expect(summary.title, 'created example.json');
      expect(summary.filePath, '/repo/config/example.json');
    });

    test('output result path overrides input path for compact title', () {
      final summary = buildToolLineSummary(tool(
        name: 'write_file',
        input: {
          'path': '/repo/input/original.dart',
          'content': 'void main() {}\n',
        },
        output: {
          'resultPath': '/repo/output/generated.dart',
        },
      ));

      expect(summary.title, 'wrote generated.dart');
      expect(summary.filePath, '/repo/output/generated.dart');
    });

    test('file-changing tool without path keeps fallback title', () {
      final summary = buildToolLineSummary(tool(
        name: 'write_file',
        input: {
          'content': 'void main() {}\n',
        },
      ));

      expect(summary.title, 'wrote');
      expect(summary.filePath, isEmpty);
    });
  });
```

- [ ] **Step 2: Run the focused tests and verify at least one failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'buildToolLineSummary compact file-changing titles'
```

Expected before implementation: at least one test fails because the current compact title path does not satisfy every specified file-changing title case. If all tests unexpectedly pass, keep the tests and continue to Task 2 only to simplify/lock in behavior if the implementation is already effectively present.

- [ ] **Step 3: Commit the failing tests**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover compact file tool filenames"
```

Expected: commit succeeds with only `runtime_models_test.dart` staged.

---

### Task 2: Implement compact file-change title helper behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`

- [ ] **Step 1: Add a private action-label helper**

In `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`, add this helper immediately above `String toolHumanLabel(RuntimeTool tool)`:

```dart
String _fileChangeActionLabel(String simple, {required bool running}) {
  return switch (simple) {
    'edit' => running ? 'editing' : 'edited',
    'write' => running ? 'writing' : 'wrote',
    'create' => running ? 'creating' : 'created',
    'update' => running ? 'updating' : 'updated',
    _ => running ? 'changing' : 'changed',
  };
}
```

- [ ] **Step 2: Update `toolHumanLabel()` to prefer file-change action labels with path targets**

Replace the full body of `toolHumanLabel(RuntimeTool tool)` with:

```dart
String toolHumanLabel(RuntimeTool tool) {
  final simple = simplifyToolName(tool.name);
  final inputMap = _decodeToolMap(tool.input);
  final outputMap = _decodeToolMap(tool.output);
  final target = _toolTargetLabel(tool, inputMap, outputMap);
  final running = tool.running;
  final patchVerb = _patchToolVerb(tool.input);
  final patchPath = _patchToolFilePath(tool.input).trim().isNotEmpty ||
      _patchToolFilePath(tool.output).trim().isNotEmpty;
  final patchChange =
      patchVerb.isNotEmpty || patchPath || _hasPatchChangeInput(tool.input);
  final normalizedFileChange = simple == 'edit' ||
      simple == 'write' ||
      simple == 'create' ||
      simple == 'update';
  final action = patchChange
      ? (patchVerb.isNotEmpty ? patchVerb : 'edited')
      : normalizedFileChange
          ? _fileChangeActionLabel(simple, running: running)
          : switch (simple) {
              'read' => running ? 'reading' : 'read',
              'terminal' => running ? 'running' : 'run',
              'search' => running ? 'searching' : 'search',
              'todo' => running ? 'updating plan' : 'updated plan',
              _ => running ? 'working' : 'used tool',
            };
  if (target.isEmpty || action == 'updated plan' || action == 'updating plan') {
    return action;
  }
  return '$action $target';
}
```

This preserves existing non-file labels and makes the file-change verb choice explicit.

- [ ] **Step 3: Ensure `_toolTargetLabel()` still returns basenames for paths**

Verify `_toolTargetLabel()` contains this path fallback sequence and basename return:

```dart
  var path = _toolFilePath(inputMap, outputMap);
  if (path.isEmpty) {
    path = _patchToolFilePath(tool.input);
  }
  if (path.isEmpty) {
    path = _patchToolFilePath(tool.output);
  }
  if (path.isEmpty) {
    path = _embeddedToolFilePath(tool.input);
  }
  if (path.isEmpty) {
    path = _embeddedToolFilePath(tool.output);
  }
  if (path.isNotEmpty) {
    return basenamePath(path);
  }
```

If the sequence differs, update it to match this code. Do not add widget-level special cases in `_ToolRow`.

- [ ] **Step 4: Run the focused compact filename tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'buildToolLineSummary compact file-changing titles'
```

Expected: PASS. The output should report all tests in the named group passing.

- [ ] **Step 5: Commit the implementation**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: show compact file tool filenames"
```

Expected: commit succeeds with only `presentation_helpers.dart` staged for this task.

---

### Task 3: Regression pass for adjacent tool display behavior

**Files:**
- Verify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`

- [ ] **Step 1: Run the broader runtime model test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS. This checks existing terminal, summarize, plugin, conversation store, and runtime model behaviors.

- [ ] **Step 2: Run static analysis for the Flutter package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS with no new analyzer errors. Existing warnings unrelated to touched files should be recorded in the final summary if present.

- [ ] **Step 3: Inspect the git diff for scope control**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected: the diff only includes the compact file-title helper changes and tests. No Go server files should be changed by this implementation.

- [ ] **Step 4: Commit any analyzer/test cleanup if needed**

If Step 1 or Step 2 required small cleanup edits, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: verify compact file tool display"
```

Expected: commit is only needed if cleanup edits were made. If there are no cleanup edits, do not create an empty commit.

---

### Task 4: Final verification and handoff summary

**Files:**
- Verify: repository state

- [ ] **Step 1: Confirm recent commits**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code log --oneline -3
```

Expected: the recent log includes commits for the compact filename tests and implementation.

- [ ] **Step 2: Confirm working tree status**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: no unexpected changes from this implementation. Pre-existing unrelated modified files may still appear; identify them as pre-existing in the final summary.

- [ ] **Step 3: Prepare final summary**

Report these points:

```text
Implemented compact file-changing tool titles in Flutter presentation helpers.
Added tests for write_file, running write_file, edit_file, create_file, output path priority, and no-path fallback.
Verified with:
- flutter test test/runtime_models_test.dart --plain-name 'buildToolLineSummary compact file-changing titles'
- flutter test test/runtime_models_test.dart
- flutter analyze
Notes: No Go server/API changes were required.
```

Expected: final summary clearly states changed files, tests run, and any pre-existing dirty working tree entries.
