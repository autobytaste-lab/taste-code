# Default Superpower Composer Brainstorming Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Change plain Superpower-mode composer input so it injects the `brainstorming` skill by default instead of `using-superpowers`.

**Architecture:** The behavior is centralized in `superpowerModePromptForInput(...)` in each Flutter client. The implementation updates that helper and adds matching helper-level tests in the desktop and iOS Flutter test suites. Explicit Superpower slash commands and display text stay unchanged.

**Tech Stack:** Dart, Flutter, `flutter_test`, existing TasteCode Flutter client helper functions.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
  - Desktop Flutter helper definitions for workflow and Superpower mode prompt generation.
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Desktop Flutter helper-level regression test for Superpower composer injection.
- Modify: `clients/flutter/tastecode_ios/lib/main.dart`
  - iOS Flutter helper definitions for workflow and Superpower mode prompt generation.
- Modify: `clients/flutter/tastecode_ios/test/widget_test.dart`
  - iOS Flutter helper-level regression test for Superpower composer injection.

No new production files are required. The duplicated helper exists in both Flutter clients today, so this plan keeps the change localized and mirrors behavior between clients.

---

### Task 1: Update desktop Flutter helper and tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart:145-151`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart:44-60`

- [ ] **Step 1: Write the failing desktop test**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, replace the first test with this code:

```dart
  test(
      'superpower mode injects brainstorming plugin command and display tag',
      () {
    expect(
      superpowerModePromptForInput('fix login flow'),
      '/superpower run brainstorming "fix login flow"',
    );
    expect(
      superpowerModePromptForInput('quote "this" path \\tmp'),
      '/superpower run brainstorming "quote \\"this\\" path \\\\tmp"',
    );
    expect(
      superpowerModeDisplayText('fix login flow'),
      'superpower: "fix login flow"',
    );
    expect(
      superpowerModePromptForInput('/superpower bootstrap'),
      '/superpower bootstrap',
    );
    expect(
      superpowerModePromptForInput('/superpowers status'),
      '/superpowers status',
    );
  });
```

This test locks in the required `brainstorming` default, existing display text, slash pass-through, and quote/backslash escaping.

- [ ] **Step 2: Run the desktop test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "superpower mode injects brainstorming plugin command and display tag"
```

Expected: FAIL because `superpowerModePromptForInput('fix login flow')` still returns `/superpower run using-superpowers "fix login flow"`.

- [ ] **Step 3: Implement the minimal desktop helper change**

In `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`, change `superpowerModePromptForInput` to:

```dart
String superpowerModePromptForInput(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty || isSuperpowerSlashPrompt(trimmed)) {
    return trimmed;
  }
  return superpowerRunPrompt('brainstorming', trimmed);
}
```

Do not change `superpowerRunPrompt(...)`; its empty-skill fallback remains `using-superpowers`.

- [ ] **Step 4: Run the desktop focused test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "superpower mode injects brainstorming plugin command and display tag"
```

Expected: PASS.

- [ ] **Step 5: Run the desktop widget test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS for the file, or only pre-existing unrelated failures. Investigate any failure mentioning `superpowerModePromptForInput`, `Superpower`, or the changed test.

- [ ] **Step 6: Commit desktop change**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "fix: default desktop superpower input to brainstorming"
```

Expected: Commit succeeds with only the desktop helper and desktop test staged.

---

### Task 2: Update iOS Flutter helper and tests

**Files:**
- Modify: `clients/flutter/tastecode_ios/lib/main.dart:269-275`
- Modify: `clients/flutter/tastecode_ios/test/widget_test.dart:17-33`

- [ ] **Step 1: Write the failing iOS test**

In `clients/flutter/tastecode_ios/test/widget_test.dart`, replace the first test with this code:

```dart
  test(
      'superpower mode injects brainstorming plugin command and display tag',
      () {
    expect(
      superpowerModePromptForInput('fix login flow'),
      '/superpower run brainstorming "fix login flow"',
    );
    expect(
      superpowerModePromptForInput('quote "this" path \\tmp'),
      '/superpower run brainstorming "quote \\"this\\" path \\\\tmp"',
    );
    expect(
      superpowerModeDisplayText('fix login flow'),
      'superpower: "fix login flow"',
    );
    expect(
      superpowerModePromptForInput('/superpower bootstrap'),
      '/superpower bootstrap',
    );
    expect(
      superpowerModePromptForInput('/superpowers status'),
      '/superpowers status',
    );
  });
```

This mirrors the desktop contract so both Flutter clients behave the same way.

- [ ] **Step 2: Run the iOS test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart --plain-name "superpower mode injects brainstorming plugin command and display tag"
```

Expected: FAIL because `superpowerModePromptForInput('fix login flow')` still returns `/superpower run using-superpowers "fix login flow"`.

- [ ] **Step 3: Implement the minimal iOS helper change**

In `clients/flutter/tastecode_ios/lib/main.dart`, change `superpowerModePromptForInput` to:

```dart
String superpowerModePromptForInput(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty || isSuperpowerSlashPrompt(trimmed)) {
    return trimmed;
  }
  return superpowerRunPrompt('brainstorming', trimmed);
}
```

Do not change `superpowerRunPrompt(...)`; its empty-skill fallback remains `using-superpowers`.

- [ ] **Step 4: Run the iOS focused test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart --plain-name "superpower mode injects brainstorming plugin command and display tag"
```

Expected: PASS.

- [ ] **Step 5: Run the iOS widget test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart
```

Expected: PASS for the file, or only pre-existing unrelated failures. Investigate any failure mentioning `superpowerModePromptForInput`, `Superpower`, or the changed test.

- [ ] **Step 6: Commit iOS change**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ios/lib/main.dart clients/flutter/tastecode_ios/test/widget_test.dart
git commit -m "fix: default ios superpower input to brainstorming"
```

Expected: Commit succeeds with only the iOS helper and iOS test staged.

---

### Task 3: Final verification and review

**Files:**
- Review: `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
- Review: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Review: `clients/flutter/tastecode_ios/lib/main.dart`
- Review: `clients/flutter/tastecode_ios/test/widget_test.dart`

- [ ] **Step 1: Run focused tests for both clients**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "superpower mode injects brainstorming plugin command and display tag"
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart --plain-name "superpower mode injects brainstorming plugin command and display tag"
```

Expected: Both commands PASS.

- [ ] **Step 2: Confirm no `using-superpowers` default remains in Superpower-mode composer helpers**

Run:

```bash
rg -n "superpowerModePromptForInput|using-superpowers|brainstorming" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios/lib/main.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios/test/widget_test.dart
```

Expected:
- `superpowerModePromptForInput(...)` returns `superpowerRunPrompt('brainstorming', trimmed)` in both production files.
- `using-superpowers` still appears only where `superpowerRunPrompt(...)` normalizes an empty skill, or in unrelated text outside the changed default.
- The first helper test in each test file expects `/superpower run brainstorming ...`.

- [ ] **Step 3: Inspect git diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff --stat HEAD~2..HEAD
git diff HEAD~2..HEAD -- clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ios/lib/main.dart clients/flutter/tastecode_ios/test/widget_test.dart
```

Expected: The diff only changes the default skill string from `using-superpowers` to `brainstorming` and updates the matching tests.

- [ ] **Step 4: Final commit if Task 1 or Task 2 was not committed separately**

If any implementation changes remain uncommitted, run:

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git add clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ios/lib/main.dart clients/flutter/tastecode_ios/test/widget_test.dart
git commit -m "fix: default superpower input to brainstorming"
```

Expected: Commit succeeds, or `git status --short` shows no implementation changes because Tasks 1 and 2 already committed them.

---

## Self-Review

- Spec coverage: The plan implements the plain Superpower-mode default change in both Flutter clients, preserves explicit slash command pass-through, preserves display text, and verifies quote/backslash escaping.
- Placeholder scan: The plan contains no placeholder markers or unspecified implementation steps.
- Type consistency: All referenced helper names match existing Dart functions: `superpowerModePromptForInput`, `superpowerModeDisplayText`, `superpowerRunPrompt`, and `isSuperpowerSlashPrompt`.
