# Clear Assistant Answer Message on Turn Completion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Hide streamed assistant text when a chat turn completes and the final summary/activity widget appears, while preserving raw text in memory for backend sync.

**Architecture:** Add a `_hideInlineText` flag to `ChatMessage` that is set to `true` when a turn completes successfully. Update the turn stream to call `collapseInlineText()` after successful completion. The conversation UI already supports hiding text via the existing `hideStreamingAssistantText` mechanism — we'll simply flip this logic to hide text when `turnDone` is true and a summary is present.

**Tech Stack:** Flutter (Dart), existing Tastecode UI codebase

---

## File Map

### Files to Modify

1. **`/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`**
   - Add `_hideInlineText` private field (default `false`)
   - Add `hideInlineText` getter
   - Add `collapseInlineText()` method
   - Add `resetHideInlineText()` safety method

2. **`/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`**
   - In `_runQueuedInputForChat`, after successful turn completion (not error, not stopped), call `collapseInlineText()` on the assistant message

3. **`/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`**
   - Pass `hideStreamingAssistantText: message.hideInlineText` to the assistant markdown widget

### Files to Read (for understanding, no changes)

- `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_markdown.dart` - Contains the `hideStreamingAssistantText` parameter and its usage logic
- `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart` - Contains `ChatConversation` model and turn lifecycle methods

---

## Task 1: Add hideInlineText field and methods to ChatMessage

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`

**Steps:**

- [ ] **Step 1: Add `_hideInlineText` field and `hideInlineText` getter**

Read the file at `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart` to find the right place in the `ChatMessage` class to add the field. Look for the area with other private fields like `_textBuffer`, `_reasoningBuffer`, `_renderRevision`.

Add after the existing fields (around line 80-90, after `bool turnDone;` and before the `String get text` getter):

```dart
/// When true, the inline streamed text should be hidden from the UI.
/// The raw text is preserved in memory for backend sync and history.
bool _hideInlineText = false;

/// Whether inline streaming text should be hidden from the UI.
/// Returns true when the turn has completed and the final summary
/// widget should take precedence.
bool get hideInlineText => _hideInlineText;
```

- [ ] **Step 2: Add `collapseInlineText()` method**

Add this method to the `ChatMessage` class, after the `setFinishReason` method:

```dart
/// Hides the streamed text from inline display while preserving it in memory.
/// Called when a turn completes and the final summary widget takes over.
void collapseInlineText() {
  if (_hideInlineText) {
    return; // Already collapsed
  }
  _hideInlineText = true;
  _markRenderDirty();
}
```

- [ ] **Step 3: Add `resetHideInlineText()` safety method**

Add this method after `collapseInlineText()`:

```dart
/// Resets the hide flag if the message content is updated after collapse.
/// This prevents stale UI state if the message is modified later.
void resetHideInlineText() {
  if (_hideInlineText) {
    _hideInlineText = false;
    _markRenderDirty();
  }
}
```

- [ ] **Step 4: Verify field is integrated correctly**

Run the following command to check for syntax errors:

```bash
cd /Users/dev/autobytaste/taste-code && dart analyze clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart
```

Expected: No errors or warnings specific to our changes.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart && git commit -m "feat: add collapseInlineText to ChatMessage for hiding streaming text on turn completion"
```

---

## Task 2: Call collapseInlineText() in turn stream on successful completion

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`

**Steps:**

- [ ] **Step 1: Add collapse call after successful turn completion**

Read the file at `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart` to find the exact location. Look for the `finally` block in `_runQueuedInputForChat` where the turn ends. Specifically, find this pattern:

```dart
} else if (chat.status != 'error') {
  _markTurnDoneForChat(chat);
}
```

Insert the following code BEFORE `_markTurnDoneForChat(chat)`:

```dart
// Collapse inline text when turn completes successfully (not error/stopped).
// The final summary/activity widget will be shown instead of streamed text.
if (!chat.stopRequested && chat.status != 'error' && chat.activeAssistant != null) {
  chat.activeAssistant!.collapseInlineText();
}
_markTurnDoneForChat(chat);
```

The full block should look like:

```dart
} else if (chat.status != 'error') {
  // Collapse inline text when turn completes successfully (not error/stopped).
  // The final summary/activity widget will be shown instead of streamed text.
  if (!chat.stopRequested && chat.status != 'error' && chat.activeAssistant != null) {
    chat.activeAssistant!.collapseInlineText();
  }
  _markTurnDoneForChat(chat);
}
```

This ensures:
- Only collapses on successful completion (not errors)
- Does not collapse if user stopped the turn (text is preserved for debugging)
- Does not collapse if there's no active assistant (edge case safety)

- [ ] **Step 2: Verify no syntax errors**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && dart analyze clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart
```

Expected: No errors.

- [ ] **Step 3: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart && git commit -m "feat: collapse inline text on successful turn completion"
```

---

## Task 3: Wire hideInlineText into conversation message rendering

**Files:**
- Modify: `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`

**Steps:**

- [ ] **Step 1: Find the hideStreamingAssistantText usage location**

Read the file at `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart` around line 293. The current code is:

```dart
hideStreamingAssistantText:
    isLatestAssistant && !message.turnDone && !hasToolActivity,
```

- [ ] **Step 2: Update to also hide text when turn is done and inline text should be hidden**

Replace the existing line with:

```dart
hideStreamingAssistantText:
    isLatestAssistant && !message.turnDone && !hasToolActivity
        ? true
        : message.hideInlineText,
```

This creates a compound condition:
- If it's the latest assistant, not done, and no tool activity → hide streaming text (existing behavior)
- OR if `hideInlineText` is true (our new flag) → hide inline text

- [ ] **Step 3: Verify no syntax errors**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && dart analyze clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart
```

Expected: No errors.

- [ ] **Step 4: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart && git commit -m "feat: wire hideInlineText into conversation message rendering"
```

---

## Task 4: Run full project analysis

**Steps:**

- [ ] **Step 1: Run dart analyze on the entire UI package**

```bash
cd /Users/dev/autobytaste/taste-code && dart analyze clients/flutter/tastecode_ui/lib/src/
```

Expected: No errors or warnings.

- [ ] **Step 2: If errors, fix them and re-run**

If there are errors, review them and fix any issues. Then re-run the analyze command.

- [ ] **Step 3: Commit any fixes**

```bash
cd /Users/dev/autobytaste/taste-code && git add -A && git commit -m "fix: resolve dart analysis warnings"
```

---

## Self-Review

### 1. Spec Coverage

| Spec Requirement | Task | Status |
|-----------------|------|--------|
| Add `_hideInlineText` field to `ChatMessage` | Task 1, Step 1 | ✅ Covered |
| Add `collapseInlineText()` method | Task 1, Step 2 | ✅ Covered |
| Add `resetHideInlineText()` safety method | Task 1, Step 3 | ✅ Covered |
| Call `collapseInlineText()` after successful turn completion | Task 2 | ✅ Covered |
| Wire `hideInlineText` into UI rendering | Task 3 | ✅ Covered |
| Errors and user stops preserve streamed text | Task 2 | ✅ Covered (condition checks) |
| Raw text preserved in memory | Task 1 | ✅ Covered (no text modification) |

### 2. Placeholder Scan

No placeholders found. All steps contain actual code.

### 3. Type Consistency

- `ChatMessage.hideInlineText` is `bool` (getter)
- `ChatMessage._hideInlineText` is `bool` (private field)
- `ChatMessage.collapseInlineText()` is `void`
- `ChatMessage.resetHideInlineText()` is `void`
- `_markRenderDirty()` is called in both methods (consistent with existing patterns)

All types are consistent with the existing codebase patterns.

---

## Testing Notes (manual)

After implementing, verify the following manually:

1. **Start a new chat** and send a message to the assistant
2. **Watch streaming text appear** — should render normally during the turn
3. **Wait for turn completion** — assistant text should disappear, summary widget should appear instead
4. **Stop a turn mid-stream** — text should remain visible (not collapsed)
5. **Trigger an error turn** — text should remain visible (not collapsed)
6. **Switch between chats** — verify text visibility state doesn't leak between conversations