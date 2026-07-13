# Chat Input Background Removal Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Remove the background color from the chat input text field to create a borderless, minimal input experience.

**Architecture:** The change is a single-line modification in `composer_input.dart`. The `inputDecoration()` method inside the `_ComposerTextInput` widget returns a `BoxDecoration` with a background color. Removing the `color` property makes the input transparent while preserving the rounded corners. The input remains inside the existing glass-morphism container which provides visual separation from the chat history.

**Tech Stack:** Flutter (Dart), tastecode_ui package

---

### Task 1: Modify inputDecoration() to remove background color

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer/composer_input.dart:47-52`

**Before:**
```dart
BoxDecoration inputDecoration() {
  return BoxDecoration(
    borderRadius: BorderRadius.circular(20),
    color: _tcComposerPromptFillColor(palette),
  );
}
```

**After:**
```dart
BoxDecoration inputDecoration() {
  return BoxDecoration(
    borderRadius: BorderRadius.circular(20),
    // color removed - transparent/no background
  );
}
```

- [ ] **Step 1: Edit the inputDecoration() method**

Open `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer/composer_input.dart` and find the `inputDecoration()` method (around line 47-52). Replace the current implementation with:

```dart
BoxDecoration inputDecoration() {
  return BoxDecoration(
    borderRadius: BorderRadius.circular(20),
    // color removed - transparent/no background
  );
}
```

This removes the `color` property that calls `_tcComposerPromptFillColor(palette)`.

- [ ] **Step 2: Verify the change compiles**

Run:
```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze lib/src/components/composer/composer_input.dart
```

Expected: No errors or warnings.

- [ ] **Step 3: Commit the change**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/composer/composer_input.dart
git commit -m "style: remove background color from chat input text field \
\
- Remove color property from inputDecoration() in _ComposerTextInput \
- Input field is now transparent, matching the minimalist aesthetic \
- Border already set to InputBorder.none, no border changes needed \
- Works in both light and dark mode via parent glass container"
```

---

### Self-Review Checklist

**Spec coverage:**
- [x] Input field has no background color → Task 1 removes color
- [x] Input field has no border → Already `InputBorder.none`, no change needed
- [x] Input matches chat composer style → Transparent inside glass container
- [x] Attach button on the left (mobile) → No layout changes, already correct
- [x] Send button on the right (mobile) → No layout changes, already correct
- [x] Full width input → No layout changes, already uses `Expanded`
- [x] Works in both light and dark mode → Glass container provides background

**Placeholder scan:**
- No "TBD", "TODO", or "implement later" found
- Code is complete and exact
- Commands are specific with expected output

**Type consistency:**
- Single file, single method — no type mismatches possible

---

**Plan complete and saved to `docs/AutoByTaste/plans/2026-07-13-chat-input-background-removal.md`. Two execution options:**

**1. Subagent-Driven (recommended)** - I dispatch a fresh subagent per task, review between tasks, fast iteration

**2. Inline Execution** - Execute tasks in this session using executing-plans, batch execution with checkpoints

**Which approach?**