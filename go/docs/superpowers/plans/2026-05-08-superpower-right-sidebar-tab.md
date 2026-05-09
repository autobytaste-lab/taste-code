# Superpower Right Sidebar Tab Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the Flutter right sidebar show Superpower as a closable/restorable tab beside Todos and Review instead of replacing those tabs.

**Architecture:** Keep the existing `_ReviewPanel` as the single right-sidebar chrome and tab container. Extend `ReviewPanelMode` and right-panel state to include a Superpower tab, then render the existing `SuperpowerPanel` as tab body content when selected. Add a public pure helper for effective tab selection so behavior can be tested without depending on private widgets.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode Flutter app under `clients/flutter/tastecode_ui`.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Add `_superpowerTabOpen` state.
  - Add small helper methods for applying Superpower state and computing availability.
  - Update mode toggle, project Superpower fetch/SSE/action handlers, project switching resets, and `_buildReviewPanel()`.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Extend `ReviewPanelMode` with `superpower`.
  - Add public `effectiveReviewPanelMode(...)` helper and update internal callers.
  - Add Superpower constructor parameters, tab rendering, restore menu support, and body rendering.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart`
  - Keep current content but make the outer background match tab-body usage if needed.
- Create: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
  - Unit/widget tests for effective right-panel mode fallback, Superpower tab selection, and Superpower panel rendering inside a Review-panel-like tab body where possible.

---

### Task 1: Add failing tests for right-panel effective tab selection

**Files:**
- Create: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Modify later: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`

- [ ] **Step 1: Create the failing test file**

Create `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart` with:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('effectiveReviewPanelMode', () {
    test('keeps selected Superpower mode when the tab is available and open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.superpower,
          todosTabOpen: true,
          reviewTabOpen: true,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: true,
        ),
        ReviewPanelMode.superpower,
      );
    });

    test('falls back to Todos before Superpower when selected Superpower is closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.superpower,
          todosTabOpen: true,
          reviewTabOpen: true,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.todos,
      );
    });

    test('falls back to Superpower when Todos and Review are closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.todos,
          todosTabOpen: false,
          reviewTabOpen: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: true,
        ),
        ReviewPanelMode.superpower,
      );
    });

    test('falls back to Markdown when no default or Superpower tabs are open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.superpower,
          todosTabOpen: false,
          reviewTabOpen: false,
          hasMarkdownTabs: true,
          superpowerTabAvailable: true,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.markdown,
      );
    });
  });
}
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart
```

Expected: FAIL because `ReviewPanelMode.superpower` and `effectiveReviewPanelMode` do not exist yet, or because `effectiveReviewPanelMode` does not accept Superpower arguments.

- [ ] **Step 3: Commit the failing test**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover right panel superpower tab selection"
```

---

### Task 2: Extend ReviewPanelMode and expose effective tab selection helper

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Update the enum**

In `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`, replace:

```dart
enum ReviewPanelMode { todos, review, markdown }
```

with:

```dart
enum ReviewPanelMode { todos, review, markdown, superpower }
```

- [ ] **Step 2: Replace the private effective mode helper with a public helper**

In `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`, replace the existing `_effectiveReviewPanelMode` function with:

```dart
ReviewPanelMode effectiveReviewPanelMode({
  required ReviewPanelMode mode,
  required bool todosTabOpen,
  required bool reviewTabOpen,
  required bool hasMarkdownTabs,
  required bool superpowerTabAvailable,
  required bool superpowerTabOpen,
}) {
  final superpowerVisible = superpowerTabAvailable && superpowerTabOpen;
  if (mode == ReviewPanelMode.todos && todosTabOpen) {
    return mode;
  }
  if (mode == ReviewPanelMode.review && reviewTabOpen) {
    return mode;
  }
  if (mode == ReviewPanelMode.superpower && superpowerVisible) {
    return mode;
  }
  if (mode == ReviewPanelMode.markdown && hasMarkdownTabs) {
    return mode;
  }
  if (todosTabOpen) {
    return ReviewPanelMode.todos;
  }
  if (reviewTabOpen) {
    return ReviewPanelMode.review;
  }
  if (superpowerVisible) {
    return ReviewPanelMode.superpower;
  }
  return ReviewPanelMode.markdown;
}
```

- [ ] **Step 3: Update the `_ReviewPanel.build` helper call**

In `_ReviewPanel.build`, replace:

```dart
final effectiveMode = _effectiveReviewPanelMode(
  mode: mode,
  todosTabOpen: todosTabOpen,
  reviewTabOpen: reviewTabOpen,
  hasMarkdownTabs: markdownTabs.isNotEmpty,
);
```

with:

```dart
final effectiveMode = effectiveReviewPanelMode(
  mode: mode,
  todosTabOpen: todosTabOpen,
  reviewTabOpen: reviewTabOpen,
  hasMarkdownTabs: markdownTabs.isNotEmpty,
  superpowerTabAvailable: superpowerTabAvailable,
  superpowerTabOpen: superpowerTabOpen,
);
```

This step will not compile until Task 3 adds `superpowerTabAvailable` and `superpowerTabOpen` fields to `_ReviewPanel`.

- [ ] **Step 4: Run the focused test and verify current failure is narrowed**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart
```

Expected: the pure helper tests should pass, but the package may still fail to compile because `_ReviewPanel` constructor fields have not been added. Continue to Task 3 before committing if the compile failure blocks the test run.

---

### Task 3: Thread Superpower tab inputs through `_ReviewPanel`

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add constructor parameters**

In `_ReviewPanel` constructor parameter list, after `required this.reviewTabOpen,`, add:

```dart
    required this.superpowerState,
    required this.superpowerConnected,
    required this.superpowerBusy,
    required this.superpowerTabAvailable,
    required this.superpowerTabOpen,
```

After `required this.onRestoreMode,`, add:

```dart
    required this.onStartSuperpower,
    required this.onRequestSuperpowerMilestone,
    required this.onApproveSuperpower,
    required this.onRefreshSuperpower,
```

- [ ] **Step 2: Add matching fields**

In `_ReviewPanel`, after:

```dart
final bool reviewTabOpen;
```

add:

```dart
final ProjectSuperpowerState superpowerState;
final bool superpowerConnected;
final bool superpowerBusy;
final bool superpowerTabAvailable;
final bool superpowerTabOpen;
```

After:

```dart
final ValueChanged<ReviewPanelMode> onRestoreMode;
```

add:

```dart
final Future<void> Function() onStartSuperpower;
final Future<void> Function(String milestone) onRequestSuperpowerMilestone;
final Future<void> Function() onApproveSuperpower;
final Future<void> Function() onRefreshSuperpower;
```

- [ ] **Step 3: Update `hasOpenTabs`**

Replace:

```dart
final hasOpenTabs =
    todosTabOpen || reviewTabOpen || markdownTabs.isNotEmpty;
```

with:

```dart
final superpowerVisible = superpowerTabAvailable && superpowerTabOpen;
final hasOpenTabs = todosTabOpen ||
    reviewTabOpen ||
    superpowerVisible ||
    markdownTabs.isNotEmpty;
```

- [ ] **Step 4: Run analyzer to see remaining call-site errors**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: FAIL with `_ReviewPanel` call sites missing the new required arguments. Those call sites are fixed in Task 4.

---

### Task 4: Replace whole-panel Superpower rendering with right-panel tab state

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add `_superpowerTabOpen` state**

In `clients/flutter/tastecode_ui/lib/main.dart`, near:

```dart
ReviewPanelMode _reviewMode = ReviewPanelMode.todos;
bool _todosTabOpen = true;
bool _reviewTabOpen = true;
```

change to:

```dart
ReviewPanelMode _reviewMode = ReviewPanelMode.todos;
bool _todosTabOpen = true;
bool _reviewTabOpen = true;
bool _superpowerTabOpen = false;
```

- [ ] **Step 2: Add helper methods to app state**

In `main.dart`, near `_selectFirstOpenRightPanelTab()`, add:

```dart
bool get _superpowerTabAvailable =>
    _uiMode == TasteCodeUIMode.superpower || _projectSuperpower.active;

void _applyProjectSuperpowerState(ProjectSuperpowerState state) {
  _projectSuperpower = state;
  if (state.active) {
    _superpowerTabOpen = true;
    if (_uiMode == TasteCodeUIMode.superpower) {
      _reviewMode = ReviewPanelMode.superpower;
    }
  }
}
```

If `_selectFirstOpenRightPanelTab()` exists before a convenient helper region, place these methods immediately before it so tab-selection helpers stay together.

- [ ] **Step 3: Update `_selectFirstOpenRightPanelTab()`**

Replace the current body of `_selectFirstOpenRightPanelTab()` with:

```dart
void _selectFirstOpenRightPanelTab() {
  _reviewMode = effectiveReviewPanelMode(
    mode: _reviewMode,
    todosTabOpen: _todosTabOpen,
    reviewTabOpen: _reviewTabOpen,
    hasMarkdownTabs: _markdownArtifactTabs.isNotEmpty,
    superpowerTabAvailable: _superpowerTabAvailable,
    superpowerTabOpen: _superpowerTabOpen,
  );
}
```

- [ ] **Step 4: Update mode toggle behavior**

In the `_Header` `onToggleMode` callback in `main.dart`, replace:

```dart
if (_uiMode == TasteCodeUIMode.superpower) {
  _rightPanelVisible = true;
}
```

with:

```dart
if (_uiMode == TasteCodeUIMode.superpower) {
  _rightPanelVisible = true;
  _superpowerTabOpen = true;
  _reviewMode = ReviewPanelMode.superpower;
}
```

- [ ] **Step 5: Update Superpower fetch handler**

In `_loadProjectSuperpower()`, replace:

```dart
setState(() => _projectSuperpower = state);
```

with:

```dart
setState(() => _applyProjectSuperpowerState(state));
```

- [ ] **Step 6: Update Superpower SSE handler**

In `_subscribeProjectSuperpower`, replace the setState body that assigns state:

```dart
_projectSuperpower = state;
_superpowerConnected = true;
```

with:

```dart
_applyProjectSuperpowerState(state);
_superpowerConnected = true;
```

- [ ] **Step 7: Update Superpower action handlers**

In `_startProjectSuperpower()`, `_requestProjectSuperpowerMilestone()`, and `_approveProjectSuperpower()`, replace each successful:

```dart
setState(() => _projectSuperpower = state);
```

with:

```dart
setState(() => _applyProjectSuperpowerState(state));
```

- [ ] **Step 8: Reset the tab when projects are cleared**

Where project switching currently resets:

```dart
_projectSuperpower = const ProjectSuperpowerState.inactive();
```

add on the next line:

```dart
_superpowerTabOpen = false;
if (_reviewMode == ReviewPanelMode.superpower) {
  _selectFirstOpenRightPanelTab();
}
```

Apply this to both occurrences reported by:

```bash
rg -n "ProjectSuperpowerState.inactive" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart
```

- [ ] **Step 9: Replace `_buildReviewPanel()` Superpower branch**

In `_buildReviewPanel()`, delete the whole branch:

```dart
if (_uiMode == TasteCodeUIMode.superpower || _projectSuperpower.active) {
  return SuperpowerPanel(
    state: _projectSuperpower,
    connected: _superpowerConnected,
    busy: _superpowerBusy,
    onStart: _startProjectSuperpower,
    onRequestMilestone: _requestProjectSuperpowerMilestone,
    onApprove: _approveProjectSuperpower,
    onRefresh: _loadProjectSuperpower,
  );
}
```

Then add the new required `_ReviewPanel` arguments after `reviewTabOpen: _reviewTabOpen,`:

```dart
      superpowerState: _projectSuperpower,
      superpowerConnected: _superpowerConnected,
      superpowerBusy: _superpowerBusy,
      superpowerTabAvailable: _superpowerTabAvailable,
      superpowerTabOpen: _superpowerTabOpen,
```

Add the new callback arguments after `onRestoreMode: (mode) { ... },`:

```dart
      onStartSuperpower: _startProjectSuperpower,
      onRequestSuperpowerMilestone: _requestProjectSuperpowerMilestone,
      onApproveSuperpower: _approveProjectSuperpower,
      onRefreshSuperpower: _loadProjectSuperpower,
```

- [ ] **Step 10: Run analyzer and focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
flutter test test/right_panel_tabs_test.dart
```

Expected: analyzer may still fail because `_ReviewPanel` does not render the new tab yet. Continue to Task 5 before committing if so.

---

### Task 5: Render Superpower as a closable/restorable right-panel tab

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add Superpower tab to the tab row**

In `_ReviewPanel.build`, after the Review tab block and before markdown artifact tabs, insert:

```dart
                            if (superpowerVisible) ...[
                              if (todosTabOpen || reviewTabOpen)
                                const SizedBox(width: 8),
                              _ReviewModeTab(
                                label: 'Superpower',
                                icon: Icons.bolt,
                                selected:
                                    effectiveMode == ReviewPanelMode.superpower,
                                onTap: () =>
                                    onModeChanged(ReviewPanelMode.superpower),
                                onClose: () =>
                                    onCloseMode(ReviewPanelMode.superpower),
                              ),
                            ],
```

- [ ] **Step 2: Add Superpower contextual header**

In the contextual header section after the `ReviewPanelMode.review` branch and before the markdown branch, insert:

```dart
                else if (effectiveMode == ReviewPanelMode.superpower)
                  Row(
                    children: [
                      const Icon(Icons.bolt, size: 16, color: _blue),
                      const SizedBox(width: 8),
                      const Text(
                        'Superpower workflow',
                        style: TextStyle(
                          color: _text,
                          fontWeight: FontWeight.w400,
                          fontSize: 14,
                        ),
                      ),
                      const Spacer(),
                      Text(
                        superpowerState.active ? superpowerState.status : 'inactive',
                        style: const TextStyle(color: _muted, fontSize: 12),
                      ),
                    ],
                  )
```

- [ ] **Step 3: Add Superpower body content**

In the `Expanded` body chain, replace:

```dart
                    : effectiveMode == ReviewPanelMode.review
                        ? _LatestTurnReviewView(
                            summary: reviewSummary,
                            diff: diff,
                            selectedArtifactPath: selectedArtifactPath,
                            onRefresh: onRefresh,
                          )
                        : selectedMarkdownTab == null
                            ? const _EmptyRightPanelTabsView()
                            : _MarkdownArtifactView(
                                tab: selectedMarkdownTab,
                                onRead: onReadMarkdownArtifact,
                              ),
```

with:

```dart
                    : effectiveMode == ReviewPanelMode.review
                        ? _LatestTurnReviewView(
                            summary: reviewSummary,
                            diff: diff,
                            selectedArtifactPath: selectedArtifactPath,
                            onRefresh: onRefresh,
                          )
                        : effectiveMode == ReviewPanelMode.superpower
                            ? SuperpowerPanel(
                                state: superpowerState,
                                connected: superpowerConnected,
                                busy: superpowerBusy,
                                onStart: onStartSuperpower,
                                onRequestMilestone:
                                    onRequestSuperpowerMilestone,
                                onApprove: onApproveSuperpower,
                                onRefresh: onRefreshSuperpower,
                              )
                            : selectedMarkdownTab == null
                                ? const _EmptyRightPanelTabsView()
                                : _MarkdownArtifactView(
                                    tab: selectedMarkdownTab,
                                    onRead: onReadMarkdownArtifact,
                                  ),
```

- [ ] **Step 4: Update `_ReviewRestoreTabsButton` constructor and fields**

In `_ReviewRestoreTabsButton`, add constructor params:

```dart
    required this.superpowerTabAvailable,
    required this.superpowerTabOpen,
```

Add fields:

```dart
final bool superpowerTabAvailable;
final bool superpowerTabOpen;
```

Replace:

```dart
final hasClosedTabs = !todosTabOpen || !reviewTabOpen;
```

with:

```dart
final hasClosedTabs = !todosTabOpen ||
    !reviewTabOpen ||
    (superpowerTabAvailable && !superpowerTabOpen);
```

Add this item to `itemBuilder` after the Review item:

```dart
        if (superpowerTabAvailable && !superpowerTabOpen)
          const PopupMenuItem(
            value: ReviewPanelMode.superpower,
            child: _ArtifactMenuRow(
              icon: Icons.bolt,
              label: 'Open Superpower',
            ),
          ),
```

- [ ] **Step 5: Pass restore button parameters**

In the `_ReviewRestoreTabsButton` call, replace:

```dart
_ReviewRestoreTabsButton(
  todosTabOpen: todosTabOpen,
  reviewTabOpen: reviewTabOpen,
  onRestoreMode: onRestoreMode,
),
```

with:

```dart
_ReviewRestoreTabsButton(
  todosTabOpen: todosTabOpen,
  reviewTabOpen: reviewTabOpen,
  superpowerTabAvailable: superpowerTabAvailable,
  superpowerTabOpen: superpowerTabOpen,
  onRestoreMode: onRestoreMode,
),
```

- [ ] **Step 6: Update close/restore handlers in `main.dart`**

In `_buildReviewPanel()` `onModeChanged`, add:

```dart
          } else if (mode == ReviewPanelMode.superpower) {
            _superpowerTabOpen = true;
```

In `onCloseMode`, add:

```dart
          } else if (mode == ReviewPanelMode.superpower) {
            _superpowerTabOpen = false;
```

In `onRestoreMode`, add:

```dart
          } else if (mode == ReviewPanelMode.superpower) {
            _superpowerTabOpen = true;
```

Keep the existing `_reviewMode = mode;` and `_rightPanelVisible = true;` behavior for restore.

- [ ] **Step 7: Run focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart test/superpower_panel_test.dart
```

Expected: PASS.

- [ ] **Step 8: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS.

- [ ] **Step 9: Commit the tab implementation**

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix: show superpower as right sidebar tab"
```

---

### Task 6: Add full app regression coverage for Superpower mode visibility

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a regression widget test**

Append this test to `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
testWidgets('superpower mode keeps Todos and Review tabs visible on desktop',
    (tester) async {
  tester.view.physicalSize = const Size(1600, 1000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
  );
  await tester.pumpAndSettle();

  await tester.tap(find.text('Update'));
  await tester.pumpAndSettle();

  expect(find.text('Todos'), findsWidgets);
  expect(find.text('Review'), findsWidgets);
  expect(find.text('Superpower'), findsWidgets);
});
```

If the `Update` text is not tappable because the mode control renders as an icon/badge on the test surface, replace the tap with:

```dart
await tester.tap(find.byTooltip('Switch to Superpower workflow mode'));
```

- [ ] **Step 2: Run the regression test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS and the test finds all three tab labels after switching to Superpower mode.

- [ ] **Step 3: Commit the regression test**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: keep review tabs visible in superpower mode"
```

---

### Task 7: Final verification and cleanup

**Files:**
- Verify: `clients/flutter/tastecode_ui/lib/main.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart`
- Verify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Verify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Run all Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS for all tests, including `runtime_models_test.dart`, `superpower_panel_test.dart`, `widget_test.dart`, and `right_panel_tabs_test.dart`.

- [ ] **Step 2: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: `No issues found!`

- [ ] **Step 3: Inspect Git diff for accidental backend changes**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat HEAD~3..HEAD
git -C /Users/dev/autobytaste/taste-code diff --name-only HEAD~3..HEAD
```

Expected changed files are limited to Flutter right-sidebar implementation/tests plus the existing committed spec and plan. No Go runtime/gateway files should be changed for this feature.

- [ ] **Step 4: Manual smoke test on macOS or Chrome**

Run one of:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

or:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter run -d chrome --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

Manual expected behavior:

- Start on a wide desktop viewport.
- Toggle from Update/default mode to Superpower mode.
- Right sidebar opens.
- `Todos`, `Review`, and `Superpower` tabs are visible.
- Selecting `Todos` shows todo content.
- Selecting `Review` shows latest turn/diff content.
- Selecting `Superpower` shows workflow content.
- Closing `Superpower` hides only that tab.
- Clicking `+` and `Open Superpower` restores it.
- Closing the whole right panel still hides the whole right sidebar.

- [ ] **Step 5: Commit final cleanup only if needed**

If manual testing or analyzer forced small cleanup edits, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "chore: finalize superpower sidebar tab"
```

If there are no cleanup edits, do not create an empty commit.

---

## Self-Review

### Spec coverage

- Superpower as peer tab: covered by Tasks 2, 4, and 5.
- Preserve Todos/Review/Markdown behavior: covered by effective fallback rules in Task 2 and body rendering in Task 5.
- Close/reopen Superpower: covered by Task 5 close/restore handler and restore menu updates.
- Right sidebar global open/close remains unchanged: covered by Task 4, which removes only the replacement branch and keeps right-panel visibility state.
- Auto-open/select on explicit Superpower mode: covered by Task 4 mode toggle changes.
- Avoid background focus stealing: covered by `_applyProjectSuperpowerState` in Task 4.
- No backend/API changes: covered by file structure and Task 7 diff verification.

### Placeholder scan

This plan contains no TBD/TODO placeholders. Every code-changing step includes exact snippets, exact file paths, and exact commands.

### Type consistency

- `ReviewPanelMode.superpower` is introduced before use.
- `effectiveReviewPanelMode(...)` is public and used by tests and `_ReviewPanel`.
- Superpower panel callback names stay aligned: `onStartSuperpower`, `onRequestSuperpowerMilestone`, `onApproveSuperpower`, `onRefreshSuperpower`.
- Existing `SuperpowerPanel` constructor is reused unchanged.
