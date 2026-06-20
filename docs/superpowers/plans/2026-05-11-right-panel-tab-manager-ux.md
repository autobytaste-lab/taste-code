# Right Panel Tab Manager UX Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Improve the right-panel tab UX so users can easily manage many tabs at once: quickly open, close, restore, find, and switch tabs without losing context or fighting horizontal overflow.

**Problem:** The current right panel already supports multiple tab types (`Todos`, `Review`, `Settings`, `GSD`, `AutoByTaste`, plugin tabs, markdown artifacts, browser previews), but the header is a simple horizontal strip plus a small restore menu. When many tabs are open, close buttons become crowded, selected tabs can be hard to find, and opening/closing multiple tabs requires repeated precise clicks.

**Architecture:** Keep the existing `RightSidebarTabDescriptor<T>` model as the source of truth, but add a reusable tab manager popover/drawer to the shared right-sidebar primitives. The tab strip stays compact for everyday switching, while the manager provides bulk actions, grouped tab lists, search/filter, clear close affordances, restore closed restorable tabs, and shortcuts for panel open/collapse. Desktop uses a popover anchored in the right-panel header; mobile/iOS uses a bottom-sheet tab manager pattern that reuses the same descriptor data.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui` and `tastecode_ios` right-sidebar components.

---

## UX Requirements

1. **Easy to switch when many tabs are open**
   - Current selected tab remains visible in the compact strip where possible.
   - A new "Manage tabs" button opens a full tab list with search and grouping.
   - Tabs show icon, title, type/group, selected state, and close/open action.

2. **Easy to close multiple tabs**
   - Manager supports closing a single tab with a large target.
   - Manager supports bulk close actions:
     - Close all preview tabs (`browser` + `markdown`).
     - Close all plugin tabs.
     - Close all restorable workflow/default tabs except the selected tab.
     - Close all non-pinned tabs, preserving `Todos`/`Review` unless user explicitly closes them.
   - Never leave `_reviewMode` pointing at a closed/unavailable tab.

3. **Easy to reopen tabs**
   - Closed restorable tabs appear in a "Closed / Available" section.
   - Restoring a tab selects it and opens the right panel.
   - Existing `+` restore menu can remain, but the tab manager becomes the primary UX.

4. **Easy to open/collapse the whole panel**
   - Add clear panel-level controls: collapse right panel, reopen right panel from toolbar/end drawer, and keyboard shortcut hints.
   - Opening any tab through manager or command sets `_rightPanelVisible = true`.
   - Collapsing panel preserves open tabs and selected tab.

5. **Responsive behavior**
   - Desktop: tab manager opens as a popup menu or constrained overlay from the header.
   - Narrow/mobile layout: tab manager opens as a bottom sheet inside the right-panel sheet/end drawer.
   - iOS right panel should get the same "Manage tabs" affordance for `Approvals`, `Review`, `Runtime`, and `Settings`, even if those tabs are not closable initially.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
  - Extend shared right-sidebar primitives with tab metadata helpers and a reusable manager widget.
  - Replace or supplement the tiny restore button with a clear "Manage tabs" button.
  - Add search, grouped open/closed tab rows, and bulk action callbacks.

- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Pass enough callbacks and tab descriptors into the manager.
  - Group descriptors by `default`, `workflow`, `plugin`, `artifact`, and `browser`.
  - Render a better empty state when every tab is closed.

- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Add central right-panel tab-management helpers for open/close/restore/bulk-close behavior.
  - Implement command support for `RightPanelCommandType.closeTab` if feasible.
  - Ensure every open/restore path opens the panel and every close path reselects a valid tab.

- Modify: `clients/flutter/tastecode_ui/lib/src/domain/workflow_modes.dart`
  - Add pure helper functions only if needed for grouping labels, default pinned tabs, or bulk-close decisions.

- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
  - Add unit tests for tab descriptor grouping, bulk close fallback, and selected-tab recovery.

- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add widget tests for the manager UI with many tabs, close/restore flows, search, and panel collapse/reopen.

- Modify: `clients/flutter/tastecode_ios/lib/src/features/right_panel/mobile_right_panel.dart`
  - Add mobile tab manager bottom-sheet entry point or adapt shared manager primitives where possible.

- Modify: `clients/flutter/tastecode_ios/test/widget_test.dart` or `clients/flutter/tastecode_ios/test/right_panel_tabs_test.dart`
  - Add iOS/mobile tests for tab-manager access and tab switching.

---

## Implementation Tasks

### Task 1: Add pure tab-management model helpers first

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] Add a `RightSidebarTabGroup` enum or equivalent labels:
  - `defaultTabs`
  - `workflow`
  - `plugin`
  - `artifact`
  - `browser`
  - `other`
- [ ] Extend `RightSidebarTabDescriptor<T>` with optional metadata:
  - `group`
  - `pinned` or `bulkClosable`
  - `subtitle` / `kindLabel`
  - optional `tabId` separate from `id` if command integration needs it.
- [ ] Keep all new fields optional with safe defaults so current descriptor creation compiles gradually.
- [ ] Add helper functions:
  - `visibleRightSidebarTabs(tabs)`
  - `restorableRightSidebarTabs(tabs)`
  - `rightSidebarTabsByGroup(tabs)`
  - `rightSidebarCanBulkClose(tab)`
  - `nextRightSidebarModeAfterClose(...)` if current `effectiveRightSidebarMode` is not enough.
- [ ] Add unit tests for:
  - selected visible tab stays selected.
  - closed selected tab falls back by descriptor order.
  - restorable closed tabs appear in manager data.
  - pinned/default tabs are excluded from broad "close all non-pinned" decisions.

### Task 2: Replace the crowded header controls with a clearer tab manager entry

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`

- [ ] Update `_RightSidebarTabStrip<T>` to include a first-class manager button with tooltip `Manage right panel tabs`.
- [ ] Keep horizontal tab switching, but make it resilient with many tabs:
  - selected tab should have stable visual emphasis.
  - close icon should have a larger tap target and tooltip `Close <tab label>`.
  - tab labels should cap width to avoid one long browser/artifact title consuming the strip.
- [ ] Keep or move the existing restore `+` behavior into the manager. If both remain, make their roles distinct:
  - `+` = quick reopen closed default/workflow/plugin tabs.
  - manager = search, switch, close, restore, bulk actions.
- [ ] Add keys for testing:
  - `right-panel-tab-manager-button`
  - `right-panel-tab-manager-search`
  - `right-panel-tab-row-<id>`
  - `right-panel-tab-close-<id>`
  - `right-panel-tab-restore-<id>`

### Task 3: Build the desktop tab manager popover

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`

- [ ] Create a reusable widget such as `_RightSidebarTabManager<T>` or `_RightSidebarTabManagerButton<T>`.
- [ ] The manager content should include:
  - Header: `Right panel tabs`, tab counts, optional close/collapse control.
  - Search field filtering by tab label, id, group, and subtitle.
  - Open tabs section grouped by type.
  - Closed/available section for restorable tabs.
  - Empty state when no matches.
  - Footer or overflow menu for bulk actions.
- [ ] Each open tab row should support:
  - click row to select tab.
  - close button when `closable && onClose != null`.
  - selected chip/checkmark for active tab.
- [ ] Each closed/restorable row should support:
  - click row or restore button to reopen and select.
- [ ] Bulk actions should be visible only when applicable:
  - `Close preview tabs` when browser/markdown tabs are open.
  - `Close plugin tabs` when plugin tabs are open.
  - `Close other tabs` when multiple closeable tabs are open.
  - `Restore default tabs` when default restorable tabs are closed.
- [ ] Ensure the popover is keyboard- and screen-reader-friendly enough for Flutter tests:
  - tooltips / semantics labels.
  - Escape/back closes popup through Flutter default behavior if using `showMenu`/dialog.

### Task 4: Centralize open, close, restore, and bulk-close state transitions

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`

- [ ] Add central methods in `_TasteCodeHomeState`:
  - `_setRightPanelMode(ReviewPanelMode mode)` or harden existing selection paths.
  - `_closeRightPanelMode(ReviewPanelMode mode)` for `Todos`, `Review`, `Settings`, `GSD`, `AutoByTaste`.
  - `_restoreRightPanelMode(ReviewPanelMode mode)`.
  - `_closeMarkdownTab(String reviewPath)`.
  - `_closeBrowserTab(String id)`.
  - `_closeRightPanelTabsWhere(bool Function(...))` or explicit bulk helpers.
- [ ] Ensure close methods call `_selectFirstOpenRightPanelTab()` after mutation.
- [ ] If all tabs are closed, keep `_rightPanelVisible` true only if showing an intentional empty manager state; otherwise allow collapse but preserve restorable tabs.
- [ ] Ensure restore/open methods set `_rightPanelVisible = true` and select the restored tab.
- [ ] Wire the manager callbacks through `_ReviewPanel`:
  - close single tab.
  - restore single tab.
  - bulk close previews/plugins/other tabs.
  - collapse right panel.
- [ ] Avoid mutating state from `build`; all fallback selection should happen inside explicit event handlers or guarded state helpers.

### Task 5: Implement right-panel command close behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/right_panel_protocol.dart`
- Modify: relevant protocol tests if present.

- [ ] Replace current `RightPanelCommandType.closeTab` failure with real behavior.
- [ ] Support payload forms:
  - `capabilityId: todos|review|settings|gsd|AutoByTaste|plugin|markdown|browser`
  - `tabId` for plugin/markdown/browser tabs.
- [ ] Return `RightPanelCommandResult.ok(...)` when the tab was closed and include selected fallback capability.
- [ ] Return a clear failed result for unknown ids or non-open dynamic tabs.
- [ ] Add tests for command close fallback:
  - close selected browser tab falls back to previous/default tab.
  - close selected plugin tab falls back safely.
  - close default tab can be restored.

### Task 6: Improve panel-level open/collapse UX

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify: any toolbar/sidebar component that owns right-panel toggle controls.

- [ ] Add a clear `Collapse right panel` button in the right-panel header or manager.
- [ ] Add a visible `Open right panel` affordance when `_rightPanelVisible == false`:
  - toolbar icon, end side handle, or existing right-panel toggle if present.
- [ ] Preserve open tabs and selected mode while collapsed.
- [ ] When a runtime/tool command opens a tab, automatically reopen the right panel.
- [ ] Consider keyboard shortcuts:
  - `Cmd/Ctrl+Shift+R` or existing shortcut conventions for toggling the right panel.
  - Document the shortcut in tooltip only if implemented.

### Task 7: Add mobile/iOS manager behavior

**Files:**
- Modify: `clients/flutter/tastecode_ios/lib/src/features/right_panel/mobile_right_panel.dart`
- Modify: `clients/flutter/tastecode_ios/lib/src/app/tastecode_ios_home.dart`
- Optional Modify: shared primitives if `tastecode_ios` can reuse them directly.

- [ ] Add a `Manage` button to `_IosRightPanelSheet` header near the tab strip.
- [ ] Open a nested bottom sheet or in-sheet manager view listing:
  - `Approvals`
  - `Review`
  - `Runtime`
  - `Settings`
- [ ] For the first pass, mobile tabs can remain non-closable; prioritize easy switching and a clear close-sheet affordance.
- [ ] If closable mobile tabs are added, preserve at least one default tab open or show a clear restore state.
- [ ] Ensure selecting a tab in the manager updates `_mobileRightPanelMode` and returns to the content body.

### Task 8: Widget tests for high-tab-count UX

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Modify: `clients/flutter/tastecode_ios/test/widget_test.dart` or `clients/flutter/tastecode_ios/test/right_panel_tabs_test.dart`

- [ ] Add a desktop widget test with many tab descriptors open:
  - default tabs + settings + plugin tab + markdown tabs + browser tabs.
  - open manager and assert all tabs are discoverable.
- [ ] Test search filters tabs by label and group.
- [ ] Test close selected tab falls back to another open tab.
- [ ] Test closing all preview tabs removes browser/markdown tabs and keeps `Todos` or `Review` selected.
- [ ] Test restoring a closed restorable tab selects it and opens the right panel.
- [ ] Test collapse/reopen preserves tabs.
- [ ] Add iOS/mobile test for opening the tab manager and switching from `Approvals` to `Runtime`/`Settings`.

---

## Acceptance Criteria

- [ ] Users can open a tab manager from the right-panel header.
- [ ] Users can search and switch tabs when many tabs are open.
- [ ] Users can close any closable tab from either the compact strip or manager.
- [ ] Users can close groups of tabs, especially preview/browser/markdown tabs, without breaking selected state.
- [ ] Users can restore closed restorable tabs from the manager.
- [ ] The right panel can be collapsed and reopened without losing open tabs.
- [ ] Opening any right-panel tab through UI or runtime command makes the panel visible.
- [ ] Closing the selected tab always selects a valid fallback or shows an intentional empty state.
- [ ] Mobile/iOS has an easy tab manager/switcher affordance.
- [ ] New tests cover descriptor helpers, manager interactions, bulk close, restore, and fallback behavior.

---

## Notes and Risks

- Avoid overloading the compact tab strip. The manager should solve high-tab-count management; the strip should remain fast for 2-5 common tabs.
- Keep `RightSidebarTabDescriptor<T>` generic and backwards-compatible because it is used by both desktop and mobile code.
- Be careful with `PopupMenuItem.onTap` timing. If manager rows need stateful search and bulk actions, a custom `showDialog`, `showModalBottomSheet`, or `OverlayEntry` may be more reliable than `PopupMenuButton`.
- Dynamic browser/markdown tabs are not restorable today; only add restore if there is enough state to recreate them safely.
- Plugin tabs are restorable when available/enabled, but plugin availability can change after refresh. Manager rows must respect `available`.
- Existing uncommitted right-panel work is present in this branch; implement incrementally and run focused tests after each task.

---

## Suggested Validation Commands

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart
flutter test test/widget_test.dart --plain-name "right panel"

cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ios
flutter test test/right_panel_tabs_test.dart
flutter test test/widget_test.dart --plain-name "right panel"
```
