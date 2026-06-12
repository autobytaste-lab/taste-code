# Default AutoByTaste Composer Brainstorming Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Change plain AutoByTaste-mode composer input so it injects the `brainstorming` skill by default instead of `using-AutoByTaste`.

**Architecture:** The behavior is centralized in `AutoByTasteModePromptForInput(...)` in each Flutter client. The implementation updates that helper and adds matching helper-level tests in the desktop and iOS Flutter test suites. Explicit AutoByTaste slash commands and display text stay unchanged.

**Tech Stack:** Dart, Flutter, `flutter_test`, existing TasteCode Flutter client helper functions.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
  - Desktop Flutter helper definitions for workflow and AutoByTaste mode prompt generation.
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Desktop Flutter helper-level regression test for AutoByTaste composer injection.
- Modify: `clients/flutter/tastecode_ios/lib/main.dart`
  - iOS Flutter helper definitions for workflow and AutoByTaste mode prompt generation.
- Modify: `clients/flutter/tastecode_ios/test/widget_test.dart`
  - iOS Flutter helper-level regression test for AutoByTaste composer injection.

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
      'AutoByTaste mode injects brainstorming plugin command and display tag',
      () {
    expect(
      AutoByTasteModePromptForInput('fix login flow'),
      '/AutoByTaste run brainstorming "fix login flow"',
    );
    expect(
      AutoByTasteModePromptForInput('quote "this" path \\tmp'),
      '/AutoByTaste run brainstorming "quote \\"this\\" path \\\\tmp"',
    );
    expect(
      AutoByTasteModeDisplayText('fix login flow'),
      'AutoByTaste: "fix login flow"',
    );
    expect(
      AutoByTasteModePromptForInput('/AutoByTaste bootstrap'),
      '/AutoByTaste bootstrap',
    );
    expect(
      AutoByTasteModePromptForInput('/AutoByTaste status'),
      '/AutoByTaste status',
    );
  });
```

This test locks in the required `brainstorming` default, existing display text, slash pass-through, and quote/backslash escaping.

- [ ] **Step 2: Run the desktop test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "AutoByTaste mode injects brainstorming plugin command and display tag"
```

Expected: FAIL because `AutoByTasteModePromptForInput('fix login flow')` still returns `/AutoByTaste run using-AutoByTaste "fix login flow"`.

- [ ] **Step 3: Implement the minimal desktop helper change**

In `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`, change `AutoByTasteModePromptForInput` to:

```dart
String AutoByTasteModePromptForInput(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty || isAutoByTastelashPrompt(trimmed)) {
    return trimmed;
  }
  return AutoByTasteRunPrompt('brainstorming', trimmed);
}
```

Do not change `AutoByTasteRunPrompt(...)`; its empty-skill fallback remains `using-AutoByTaste`.

- [ ] **Step 4: Run the desktop focused test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "AutoByTaste mode injects brainstorming plugin command and display tag"
```

Expected: PASS.

- [ ] **Step 5: Run the desktop widget test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS for the file, or only pre-existing unrelated failures. Investigate any failure mentioning `AutoByTasteModePromptForInput`, `AutoByTaste`, or the changed test.

- [ ] **Step 6: Commit desktop change**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "fix: default desktop AutoByTaste input to brainstorming"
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
      'AutoByTaste mode injects brainstorming plugin command and display tag',
      () {
    expect(
      AutoByTasteModePromptForInput('fix login flow'),
      '/AutoByTaste run brainstorming "fix login flow"',
    );
    expect(
      AutoByTasteModePromptForInput('quote "this" path \\tmp'),
      '/AutoByTaste run brainstorming "quote \\"this\\" path \\\\tmp"',
    );
    expect(
      AutoByTasteModeDisplayText('fix login flow'),
      'AutoByTaste: "fix login flow"',
    );
    expect(
      AutoByTasteModePromptForInput('/AutoByTaste bootstrap'),
      '/AutoByTaste bootstrap',
    );
    expect(
      AutoByTasteModePromptForInput('/AutoByTaste status'),
      '/AutoByTaste status',
    );
  });
```

This mirrors the desktop contract so both Flutter clients behave the same way.

- [ ] **Step 2: Run the iOS test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart --plain-name "AutoByTaste mode injects brainstorming plugin command and display tag"
```

Expected: FAIL because `AutoByTasteModePromptForInput('fix login flow')` still returns `/AutoByTaste run using-AutoByTaste "fix login flow"`.

- [ ] **Step 3: Implement the minimal iOS helper change**

In `clients/flutter/tastecode_ios/lib/main.dart`, change `AutoByTasteModePromptForInput` to:

```dart
String AutoByTasteModePromptForInput(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty || isAutoByTastelashPrompt(trimmed)) {
    return trimmed;
  }
  return AutoByTasteRunPrompt('brainstorming', trimmed);
}
```

Do not change `AutoByTasteRunPrompt(...)`; its empty-skill fallback remains `using-AutoByTaste`.

- [ ] **Step 4: Run the iOS focused test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart --plain-name "AutoByTaste mode injects brainstorming plugin command and display tag"
```

Expected: PASS.

- [ ] **Step 5: Run the iOS widget test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart
```

Expected: PASS for the file, or only pre-existing unrelated failures. Investigate any failure mentioning `AutoByTasteModePromptForInput`, `AutoByTaste`, or the changed test.

- [ ] **Step 6: Commit iOS change**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ios/lib/main.dart clients/flutter/tastecode_ios/test/widget_test.dart
git commit -m "fix: default ios AutoByTaste input to brainstorming"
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
flutter test test/widget_test.dart --plain-name "AutoByTaste mode injects brainstorming plugin command and display tag"
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/widget_test.dart --plain-name "AutoByTaste mode injects brainstorming plugin command and display tag"
```

Expected: Both commands PASS.

- [ ] **Step 2: Confirm no `using-AutoByTaste` default remains in AutoByTaste-mode composer helpers**

Run:

```bash
rg -n "AutoByTasteModePromptForInput|using-AutoByTaste|brainstorming" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios/lib/main.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios/test/widget_test.dart
```

Expected:
- `AutoByTasteModePromptForInput(...)` returns `AutoByTasteRunPrompt('brainstorming', trimmed)` in both production files.
- `using-AutoByTaste` still appears only where `AutoByTasteRunPrompt(...)` normalizes an empty skill, or in unrelated text outside the changed default.
- The first helper test in each test file expects `/AutoByTaste run brainstorming ...`.

- [ ] **Step 3: Inspect git diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff --stat HEAD~2..HEAD
git diff HEAD~2..HEAD -- clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ios/lib/main.dart clients/flutter/tastecode_ios/test/widget_test.dart
```

Expected: The diff only changes the default skill string from `using-AutoByTaste` to `brainstorming` and updates the matching tests.

- [ ] **Step 4: Final commit if Task 1 or Task 2 was not committed separately**

If any implementation changes remain uncommitted, run:

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git add clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ios/lib/main.dart clients/flutter/tastecode_ios/test/widget_test.dart
git commit -m "fix: default AutoByTaste input to brainstorming"
```

Expected: Commit succeeds, or `git status --short` shows no implementation changes because Tasks 1 and 2 already committed them.

---

## Self-Review

- Spec coverage: The plan implements the plain AutoByTaste-mode default change in both Flutter clients, preserves explicit slash command pass-through, preserves display text, and verifies quote/backslash escaping.
- Placeholder scan: The plan contains no placeholder markers or unspecified implementation steps.
- Type consistency: All referenced helper names match existing Dart functions: `AutoByTasteModePromptForInput`, `AutoByTasteModeDisplayText`, `AutoByTasteRunPrompt`, and `isAutoByTastelashPrompt`.
