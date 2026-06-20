# AutoByTaste Right Sidebar Tab Design

## Summary

The Flutter right sidebar currently replaces the existing Review/Todos panel with `AutoByTastePanel` whenever AutoByTaste mode is active or the project has an active AutoByTaste workflow. This makes the AutoByTaste workflow visible, but it hides the `Todos` and `Review` tabs and prevents users from switching between normal review context and AutoByTaste workflow context.

Change the right sidebar so AutoByTaste is a peer tab in the existing right-panel tab row, alongside `Todos`, `Review`, and markdown artifact tabs. Users should be able to open, select, close, and restore the AutoByTaste tab without losing access to Todos or Review.

## Problem

The current right panel helper contains replacement behavior equivalent to:

```dart
if (_uiMode == TasteCodeUIMode.AutoByTaste || _projectAutoByTaste.active) {
  return AutoByTastePanel(...);
}
return _ReviewPanel(...);
```

That means AutoByTaste mode bypasses `_ReviewPanel`, including its tab header, close buttons, restore menu, Todos content, Review content, and markdown artifact tabs.

The visible symptom is that starting or entering AutoByTaste workflow mode makes the right sidebar show AutoByTaste but hides Review and Todo tabs.

## Goals

- Display AutoByTaste as a tab in the same tab row as `Todos` and `Review`.
- Preserve existing `Todos`, `Review`, and markdown artifact tab behavior.
- Let users close and reopen the AutoByTaste tab.
- Keep the right sidebar open/close control as the control for the entire panel, not for a specific tab.
- Auto-open/select AutoByTaste when the user explicitly switches to AutoByTaste mode.
- Avoid stealing focus from Review/Todos when AutoByTaste state changes in the background unless the UI is already in AutoByTaste mode.
- Avoid backend/API changes.

## Non-goals

- Redesigning the entire right sidebar visual system.
- Changing AutoByTaste runtime, gateway, or SSE behavior.
- Persisting right-sidebar tab preferences across app restarts.
- Replacing the existing Review/Todos restore menu with a new global tab manager.
- Adding multiple simultaneous AutoByTaste tabs.

## Existing context

The Flutter client defines right-sidebar state in `main.dart`, including:

- `_rightPanelVisible`
- `_rightPanelWidth`
- `_reviewMode`
- `_todosTabOpen`
- `_reviewTabOpen`
- `_projectAutoByTaste`
- `_AutoByTasteConnected`
- `_AutoByTasteBusy`

The existing `_ReviewPanel` component renders the right-sidebar chrome, the tab row, close controls, restore menu, contextual header, and body. It supports `ReviewPanelMode.todos`, `ReviewPanelMode.review`, and `ReviewPanelMode.markdown`.

The existing `AutoByTastePanel` component renders the workflow content: status, start/action buttons, milestone list, evidence, warnings, connection state, busy state, and refresh action.

## Proposed design

Use the existing `_ReviewPanel` as the right-sidebar tab container and add AutoByTaste as another selectable mode.

### Review panel mode

Extend the mode enum:

```dart
enum ReviewPanelMode { todos, review, markdown, AutoByTaste }
```

Add state in the app widget:

```dart
bool _AutoByTasteTabOpen = false;
```

AutoByTaste tab availability is derived from runtime/UI state:

```dart
final AutoByTasteTabAvailable =
    _uiMode == TasteCodeUIMode.AutoByTaste || _projectAutoByTaste.active;
```

The tab is visible only when both available and open:

```dart
final AutoByTasteTabVisible = AutoByTasteTabAvailable && _AutoByTasteTabOpen;
```

### Activation behavior

When the user toggles into AutoByTaste mode:

- Open the right panel.
- Open the AutoByTaste tab.
- Select the AutoByTaste tab.
- Load project AutoByTaste state as today.

Suggested state updates:

```dart
if (_uiMode == TasteCodeUIMode.AutoByTaste) {
  _rightPanelVisible = true;
  _AutoByTasteTabOpen = true;
  _reviewMode = ReviewPanelMode.AutoByTaste;
}
```

When project AutoByTaste state becomes active from fetch or SSE:

- Ensure the AutoByTaste tab is open.
- Select it only if the UI mode is currently `TasteCodeUIMode.AutoByTaste`.
- Otherwise preserve the user's current tab selection.

Suggested state updates:

```dart
if (state.active) {
  _AutoByTasteTabOpen = true;
  if (_uiMode == TasteCodeUIMode.AutoByTaste) {
    _reviewMode = ReviewPanelMode.AutoByTaste;
  }
}
```

### Right panel rendering

Remove the branch that replaces `_ReviewPanel` with `AutoByTastePanel`. `_buildReviewPanel()` should always return `_ReviewPanel`, passing AutoByTaste state and callbacks into it.

The `_ReviewPanel` constructor should receive:

- `AutoByTastetate`
- `AutoByTasteConnected`
- `AutoByTasteBusy`
- `AutoByTasteTabAvailable`
- `AutoByTasteTabOpen`
- `onStartAutoByTaste`
- `onRequestAutoByTasteMilestone`
- `onApproveAutoByTaste`
- `onRefreshAutoByTaste`

Inside the existing tab row, render the AutoByTaste tab after Review and before markdown artifact tabs when available/open:

```dart
if (AutoByTasteTabAvailable && AutoByTasteTabOpen)
  _ReviewModeTab(
    label: 'AutoByTaste',
    icon: Icons.bolt,
    selected: effectiveMode == ReviewPanelMode.AutoByTaste,
    onTap: () => onModeChanged(ReviewPanelMode.AutoByTaste),
    onClose: () => onCloseMode(ReviewPanelMode.AutoByTaste),
  );
```

The body selection should include:

```dart
if (effectiveMode == ReviewPanelMode.AutoByTaste) {
  return AutoByTastePanel(...);
}
```

### Effective tab selection

Update `_effectiveReviewPanelMode` to account for AutoByTaste availability/open state.

Rules:

1. Keep `todos` if selected and open.
2. Keep `review` if selected and open.
3. Keep `AutoByTaste` if selected, available, and open.
4. Keep `markdown` if selected and markdown tabs exist.
5. Fall back to `todos` if open.
6. Fall back to `review` if open.
7. Fall back to `AutoByTaste` if available/open.
8. Fall back to `markdown` if markdown tabs exist.
9. Otherwise render the empty right-panel tabs view.

This preserves the existing preference for Todos/Review while allowing AutoByTaste to behave as a first-class tab.

### Closing tabs

Extend `onCloseMode` handling:

```dart
if (mode == ReviewPanelMode.AutoByTaste) {
  _AutoByTasteTabOpen = false;
}
```

If the closed tab was selected, select the first open/available right-panel tab using the updated fallback rules.

Closing the AutoByTaste tab must not deactivate the workflow. It only hides the tab. Workflow state remains active and can still update from SSE.

### Restoring tabs

Update `_ReviewRestoreTabsButton` so the `+` menu includes AutoByTaste when it is available but closed.

Add parameters:

- `AutoByTasteTabAvailable`
- `AutoByTasteTabOpen`

Add menu item:

```dart
if (AutoByTasteTabAvailable && !AutoByTasteTabOpen)
  const PopupMenuItem(
    value: ReviewPanelMode.AutoByTaste,
    child: _ArtifactMenuRow(
      icon: Icons.bolt,
      label: 'Open AutoByTaste',
    ),
  );
```

The restore button should be enabled if any default tab is closed, including AutoByTaste when available.

### AutoByTaste panel styling

`AutoByTastePanel` should be treated as tab content, not a whole-sidebar replacement. Minimal adjustments are acceptable:

- Keep its existing content layout and refresh button.
- Avoid adding a second sidebar border or container chrome that conflicts with `_ReviewPanel`.
- Keep its internal title/status card for context.

No visual redesign is required in the first implementation.

## User experience

### Entering AutoByTaste mode

1. User toggles UI mode to AutoByTaste.
2. Right sidebar opens if closed.
3. Tabs show `Todos`, `Review`, and `AutoByTaste`.
4. `AutoByTaste` is selected.
5. User can switch back to `Todos` or `Review` without leaving AutoByTaste mode.

### Active workflow outside AutoByTaste mode

1. AutoByTaste workflow state becomes active from runtime/project state.
2. AutoByTaste tab becomes available/open.
3. Current selected tab remains unchanged unless the UI is already in AutoByTaste mode.
4. User can manually select AutoByTaste from the tab row.

### Closing and reopening

1. User closes the AutoByTaste tab with the tab close button.
2. The tab disappears but workflow state remains active.
3. The right panel falls back to the first available tab.
4. User clicks the `+` restore menu and selects `Open AutoByTaste`.
5. The AutoByTaste tab reappears and becomes selected.

## Acceptance criteria

- In AutoByTaste mode, the right sidebar shows AutoByTaste as a tab next to `Todos` and `Review`.
- AutoByTaste no longer replaces the entire `_ReviewPanel`.
- Selecting `Todos` still shows todo progress/list while AutoByTaste mode is active.
- Selecting `Review` still shows latest turn review/diff while AutoByTaste mode is active.
- Selecting `AutoByTaste` shows the existing workflow panel.
- Closing AutoByTaste hides only the AutoByTaste tab and does not deactivate the workflow.
- Closed AutoByTaste can be restored from the `+` menu when AutoByTaste mode/state is available.
- Closing/restoring Todos and Review still works as before.
- Markdown artifact tabs still work as before.
- The right-panel header toggle still opens/closes the entire right sidebar.
- No Go runtime, gateway, or API changes are required.

## Implementation notes

Likely files:

- `clients/flutter/tastecode_ui/lib/main.dart`
- `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`

Suggested implementation order:

1. Extend `ReviewPanelMode` with `AutoByTaste`.
2. Add `_AutoByTasteTabOpen` state and derived availability.
3. Update AutoByTaste mode toggle and AutoByTaste state subscription/fetch handlers.
4. Remove replacement branch from `_buildReviewPanel()` and pass AutoByTaste props into `_ReviewPanel`.
5. Add AutoByTaste tab rendering to `_ReviewPanel`.
6. Update `_effectiveReviewPanelMode` fallback logic.
7. Update close/restore handlers and restore menu.
8. Run Flutter analyzer/tests if available.

## Risks and mitigations

### Risk: AutoByTaste tab steals focus unexpectedly

Mitigation: only auto-select AutoByTaste when the user explicitly toggles into AutoByTaste mode. Background AutoByTaste state updates should open the tab but preserve the current selected tab.

### Risk: right-panel empty state regression

Mitigation: update effective mode fallback rules and keep `_EmptyRightPanelTabsView` for the no-open-tabs case.

### Risk: restore menu becomes confusing

Mitigation: include AutoByTaste in the existing `+` menu only when it is available and closed. Keep labels explicit: `Open Todos`, `Open Review`, `Open AutoByTaste`.

### Risk: duplicated visual chrome

Mitigation: keep `_ReviewPanel` as the only sidebar chrome owner. Treat `AutoByTastePanel` as body content inside the selected tab.
