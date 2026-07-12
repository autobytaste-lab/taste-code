# Design: Clear Assistant Answer Message in Turn Loop on Final Chat Summary

## Overview
This design specifies how to hide streamed assistant text when a chat turn completes and the final summary/activity widget appears, while preserving the raw text in memory for backend sync and history.

## Problem Statement
Currently, when a chat turn completes, both the streamed assistant text and the final summary (file diffs, tool outputs, activity status) are visible simultaneously. This creates visual clutter and duplicates information. The streamed text should be hidden from the inline view once the turn is complete, with only the compact summary remaining visible.

## Solution Design

### 1. Data Model Changes (`runtime_chat_message.dart`)

#### New Field
```dart
/// When true, the inline streamed text should be hidden from the UI.
/// The raw text is preserved in memory for backend sync and history.
bool _hideInlineText = false;

bool get hideInlineText => _hideInlineText;
```

#### New Method
```dart
/// Hides the streamed text from inline display while preserving it in memory.
/// Called when a turn completes and the final summary widget takes over.
void collapseInlineText() {
  _hideInlineText = true;
  _markRenderDirty();
}
```

#### Safety Reset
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

### 2. Turn Flow Integration (`taste_code_home_turn_stream.dart`)

#### Integration Point
When the turn stream completes successfully (not an error, not stopped by user), trigger the collapse:

```dart
// In _runQueuedInputForChat, after successful turn completion:
if (chat.busy && !chat.stopRequested && !receivedTerminalEvent) {
  // Turn completed successfully
  final assistant = chat.activeAssistant;
  if (assistant != null && assistant.text.trim().isNotEmpty) {
    assistant.collapseInlineText();
  }
}
```

#### Condition Check
- Only collapse if the assistant has non-empty text
- Do not collapse on errors or user stops (the streamed text should remain visible for debugging)
- Do not collapse if the assistant has no streamed text (no-op)

### 3. UI Rendering Logic (`conversation_message.dart`)

#### Assistant Message Widget
Update the assistant message rendering to check the `hideInlineText` flag:

```dart
class _ChatMessageWidget extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final message = widget.message;
    
    // Check if inline text should be hidden
    if (message.role == MessageRole.assistant && message.hideInlineText) {
      // Only show the summary/activity widget, skip streamed text
      return _TurnActivitySummary(
        display: _buildTurnActivityDisplay(message),
        // ... other summary parameters
      );
    }
    
    // Normal rendering: show streamed text + activity
    return Column(
      children: [
        // Streamed text elements
        ...message.elements.map((element) => _buildElementWidget(element)),
        // Activity summary widget
        _TurnActivitySummary(
          display: _buildTurnActivityDisplay(message),
          // ... other parameters
        ),
      ],
    );
  }
}
```

#### Activity Widget Enhancement
The `_TurnActivitySummary` widget should be enhanced to:
- Take precedence in the layout when `hideInlineText` is true
- Maintain consistent height and visual structure
- Provide clear indication that a turn has completed

### 4. Data Flow

```
User sends message
    ↓
Turn starts → Assistant message created (empty text)
    ↓
Stream events arrive → Text elements appended
    ↓
Turn completes → markTurnDone() called
    ↓
collapseInlineText() → hideInlineText = true
    ↓
UI rebuilds → _ChatMessageWidget checks hideInlineText
    ↓
If true: Only render _TurnActivitySummary (skip text elements)
If false: Render text elements + _TurnActivitySummary (current behavior)
```

## Implementation Plan

### Phase 1: Data Model Changes
1. Add `_hideInlineText` field and `hideInlineText` getter to `ChatMessage`
2. Add `collapseInlineText()` method
3. Add `resetHideInlineText()` safety method
4. Update `markTurnDone()` to call `collapseInlineText()` for assistant messages

### Phase 2: Turn Flow Integration
1. Update `_runQueuedInputForChat` in `taste_code_home_turn_stream.dart`
2. Add condition to call `collapseInlineText()` after successful turn completion
3. Preserve current behavior on errors/user stops

### Phase 3: UI Rendering
1. Update `_ChatMessageWidget` in `conversation_message.dart`
2. Add conditional rendering based on `hideInlineText`
3. Enhance `_TurnActivitySummary` to work standalone

### Phase 4: Testing
1. Unit tests for `collapseInlineText()` method
2. Widget tests for conditional rendering
3. Integration tests for turn completion flow

## Testing Strategy

### Unit Tests
- Test `collapseInlineText()` sets flag and triggers rebuild
- Test `resetHideInlineText()` resets flag and triggers rebuild
- Test `markTurnDone()` calls `collapseInlineText()` for assistant messages

### Widget Tests
- Test assistant message widget with `hideInlineText = false` (shows text + summary)
- Test assistant message widget with `hideInlineText = true` (shows only summary)
- Test that streamed text elements are not rendered when hidden

### Integration Tests
- Test full turn flow: message → stream → complete → collapse
- Test that errors/user stops preserve streamed text
- Test that summary widget renders correctly standalone

## Risks and Mitigations

### Risk 1: Stale UI State
**Mitigation:** `resetHideInlineText()` safety method prevents stale state if message is updated after collapse.

### Risk 2: Backend Sync Issues
**Mitigation:** Raw text is preserved in memory (only UI visibility changes). Backend sync continues normally.

### Risk 3: Visual Inconsistency
**Mitigation:** Enhanced `_TurnActivitySummary` maintains consistent height and structure whether text is visible or hidden.

### Risk 4: Performance Impact
**Mitigation:** No additional performance overhead. Flag check is O(1), and we skip rendering text elements (actually improves performance).

## Success Criteria
- When a turn completes, streamed assistant text is hidden from inline view
- Final summary widget is clearly visible and takes precedence
- Raw text is preserved in memory for backend sync
- Errors and user stops preserve streamed text (current behavior)
- No performance regression or visual inconsistency