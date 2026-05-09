# Superpower Right Sidebar Tab Design

## Summary

The Flutter right sidebar currently replaces the existing Review/Todos panel with `SuperpowerPanel` whenever Superpower mode is active or the project has an active Superpower workflow. This makes the Superpower workflow visible, but it hides the `Todos` and `Review` tabs and prevents users from switching between normal review context and Superpower workflow context.

Change the right sidebar so Superpower is a peer tab in the existing right-panel tab row, alongside `Todos`, `Review`, and markdown artifact tabs. Users should be able to open, select, close, and restore the Superpower tab without losing access to Todos or Review.

## Problem

The current right panel helper contains replacement behavior equivalent to:

```dart
if (_uiMode == TasteCodeUIMode.superpower || _projectSuperpower.active) {
  return SuperpowerPanel(...);
}
return _ReviewPanel(...);
```

That means Superpower mode bypasses `_ReviewPanel`, including its tab header, close buttons, restore menu, Todos content, Review content, and markdown artifact tabs.

The visible symptom is that starting or entering Superpower workflow mode makes the right sidebar show Superpower but hides Review and Todo tabs.

## Goals

- Display Superpower as a tab in the same tab row as `Todos` and `Review`.
- Preserve existing `Todos`, `Review`, and markdown artifact tab behavior.
- Let users close and reopen the Superpower tab.
- Keep the right sidebar open/close control as the control for the entire panel, not for a specific tab.
- Auto-open/select Superpower when the user explicitly switches to Superpower mode.
- Avoid stealing focus from Review/Todos when Superpower state changes in the background unless the UI is already in Superpower mode.
- Avoid backend/API changes.

## Non-goals

- Redesigning the entire right sidebar visual system.
- Changing Superpower runtime, gateway, or SSE behavior.
- Persisting right-sidebar tab preferences across app restarts.
- Replacing the existing Review/Todos restore menu with a new global tab manager.
- Adding multiple simultaneous Superpower tabs.

## Existing context

The Flutter client defines right-sidebar state in `main.dart`, including:

- `_rightPanelVisible`
- `_rightPanelWidth`
- `_reviewMode`
- `_todosTabOpen`
- `_reviewTabOpen`
- `_projectSuperpower`
- `_superpowerConnected`
- `_superpowerBusy`

The existing `_ReviewPanel` component renders the right-sidebar chrome, the tab row, close controls, restore menu, contextual header, and body. It supports `ReviewPanelMode.todos`, `ReviewPanelMode.review`, and `ReviewPanelMode.markdown`.

The existing `SuperpowerPanel` component renders the workflow content: status, start/action buttons, milestone list, evidence, warnings, connection state, busy state, and refresh action.

## Proposed design

Use the existing `_ReviewPanel` as the right-sidebar tab container and add Superpower as another selectable mode.

### Review panel mode

Extend the mode enum:

```dart
enum ReviewPanelMode { todos, review, markdown, superpower }
```

Add state in the app widget:

```dart
bool _superpowerTabOpen = false;
```

Superpower tab availability is derived from runtime/UI state:

```dart
final superpowerTabAvailable =
    _uiMode == TasteCodeUIMode.superpower || _projectSuperpower.active;
```

The tab is visible only when both available and open:

```dart
final superpowerTabVisible = superpowerTabAvailable && _superpowerTabOpen;
```

### Activation behavior

When the user toggles into Superpower mode:

- Open the right panel.
- Open the Superpower tab.
- Select the Superpower tab.
- Load project Superpower state as today.

Suggested state updates:

```dart
if (_uiMode == TasteCodeUIMode.superpower) {
  _rightPanelVisible = true;
  _superpowerTabOpen = true;
  _reviewMode = ReviewPanelMode.superpower;
}
```

When project Superpower state becomes active from fetch or SSE:

- Ensure the Superpower tab is open.
- Select it only if the UI mode is currently `TasteCodeUIMode.superpower`.
- Otherwise preserve the user's current tab selection.

Suggested state updates:

```dart
if (state.active) {
  _superpowerTabOpen = true;
  if (_uiMode == TasteCodeUIMode.superpower) {
    _reviewMode = ReviewPanelMode.superpower;
  }
}
```

### Right panel rendering

Remove the branch that replaces `_ReviewPanel` with `SuperpowerPanel`. `_buildReviewPanel()` should always return `_ReviewPanel`, passing Superpower state and callbacks into it.

The `_ReviewPanel` constructor should receive:

- `superpowerState`
- `superpowerConnected`
- `superpowerBusy`
- `superpowerTabAvailable`
- `superpowerTabOpen`
- `onStartSuperpower`
- `onRequestSuperpowerMilestone`
- `onApproveSuperpower`
- `onRefreshSuperpower`

Inside the existing tab row, render the Superpower tab after Review and before markdown artifact tabs when available/open:

```dart
if (superpowerTabAvailable && superpowerTabOpen)
  _ReviewModeTab(
    label: 'Superpower',
    icon: Icons.bolt,
    selected: effectiveMode == ReviewPanelMode.superpower,
    onTap: () => onModeChanged(ReviewPanelMode.superpower),
    onClose: () => onCloseMode(ReviewPanelMode.superpower),
  );
```

The body selection should include:

```dart
if (effectiveMode == ReviewPanelMode.superpower) {
  return SuperpowerPanel(...);
}
```

### Effective tab selection

Update `_effectiveReviewPanelMode` to account for Superpower availability/open state.

Rules:

1. Keep `todos` if selected and open.
2. Keep `review` if selected and open.
3. Keep `superpower` if selected, available, and open.
4. Keep `markdown` if selected and markdown tabs exist.
5. Fall back to `todos` if open.
6. Fall back to `review` if open.
7. Fall back to `superpower` if available/open.
8. Fall back to `markdown` if markdown tabs exist.
9. Otherwise render the empty right-panel tabs view.

This preserves the existing preference for Todos/Review while allowing Superpower to behave as a first-class tab.

### Closing tabs

Extend `onCloseMode` handling:

```dart
if (mode == ReviewPanelMode.superpower) {
  _superpowerTabOpen = false;
}
```

If the closed tab was selected, select the first open/available right-panel tab using the updated fallback rules.

Closing the Superpower tab must not deactivate the workflow. It only hides the tab. Workflow state remains active and can still update from SSE.

### Restoring tabs

Update `_ReviewRestoreTabsButton` so the `+` menu includes Superpower when it is available but closed.

Add parameters:

- `superpowerTabAvailable`
- `superpowerTabOpen`

Add menu item:

```dart
if (superpowerTabAvailable && !superpowerTabOpen)
  const PopupMenuItem(
    value: ReviewPanelMode.superpower,
    child: _ArtifactMenuRow(
      icon: Icons.bolt,
      label: 'Open Superpower',
    ),
  );
```

The restore button should be enabled if any default tab is closed, including Superpower when available.

### Superpower panel styling

`SuperpowerPanel` should be treated as tab content, not a whole-sidebar replacement. Minimal adjustments are acceptable:

- Keep its existing content layout and refresh button.
- Avoid adding a second sidebar border or container chrome that conflicts with `_ReviewPanel`.
- Keep its internal title/status card for context.

No visual redesign is required in the first implementation.

## User experience

### Entering Superpower mode

1. User toggles UI mode to Superpower.
2. Right sidebar opens if closed.
3. Tabs show `Todos`, `Review`, and `Superpower`.
4. `Superpower` is selected.
5. User can switch back to `Todos` or `Review` without leaving Superpower mode.

### Active workflow outside Superpower mode

1. Superpower workflow state becomes active from runtime/project state.
2. Superpower tab becomes available/open.
3. Current selected tab remains unchanged unless the UI is already in Superpower mode.
4. User can manually select Superpower from the tab row.

### Closing and reopening

1. User closes the Superpower tab with the tab close button.
2. The tab disappears but workflow state remains active.
3. The right panel falls back to the first available tab.
4. User clicks the `+` restore menu and selects `Open Superpower`.
5. The Superpower tab reappears and becomes selected.

## Acceptance criteria

- In Superpower mode, the right sidebar shows Superpower as a tab next to `Todos` and `Review`.
- Superpower no longer replaces the entire `_ReviewPanel`.
- Selecting `Todos` still shows todo progress/list while Superpower mode is active.
- Selecting `Review` still shows latest turn review/diff while Superpower mode is active.
- Selecting `Superpower` shows the existing workflow panel.
- Closing Superpower hides only the Superpower tab and does not deactivate the workflow.
- Closed Superpower can be restored from the `+` menu when Superpower mode/state is available.
- Closing/restoring Todos and Review still works as before.
- Markdown artifact tabs still work as before.
- The right-panel header toggle still opens/closes the entire right sidebar.
- No Go runtime, gateway, or API changes are required.

## Implementation notes

Likely files:

- `clients/flutter/tastecode_ui/lib/main.dart`
- `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- `clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart`

Suggested implementation order:

1. Extend `ReviewPanelMode` with `superpower`.
2. Add `_superpowerTabOpen` state and derived availability.
3. Update Superpower mode toggle and Superpower state subscription/fetch handlers.
4. Remove replacement branch from `_buildReviewPanel()` and pass Superpower props into `_ReviewPanel`.
5. Add Superpower tab rendering to `_ReviewPanel`.
6. Update `_effectiveReviewPanelMode` fallback logic.
7. Update close/restore handlers and restore menu.
8. Run Flutter analyzer/tests if available.

## Risks and mitigations

### Risk: Superpower tab steals focus unexpectedly

Mitigation: only auto-select Superpower when the user explicitly toggles into Superpower mode. Background Superpower state updates should open the tab but preserve the current selected tab.

### Risk: right-panel empty state regression

Mitigation: update effective mode fallback rules and keep `_EmptyRightPanelTabsView` for the no-open-tabs case.

### Risk: restore menu becomes confusing

Mitigation: include Superpower in the existing `+` menu only when it is available and closed. Keep labels explicit: `Open Todos`, `Open Review`, `Open Superpower`.

### Risk: duplicated visual chrome

Mitigation: keep `_ReviewPanel` as the only sidebar chrome owner. Treat `SuperpowerPanel` as body content inside the selected tab.
