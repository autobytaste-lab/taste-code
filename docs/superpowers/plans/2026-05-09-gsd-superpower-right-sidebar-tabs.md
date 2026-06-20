# GSD and AutoByTaste Right Sidebar Tabs Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move GSD and AutoByTaste workflow controls into mode-aware right-sidebar tabs while keeping the center chat area focused on conversation.

**Architecture:** Extend the existing `_ReviewPanel` / `ReviewPanelMode` tab system with a new GSD tab. Reuse `AutoByTastePanel` as-is, move `_GSDProductBuilderLanding` into the right panel, and replace mode-specific center landings with small informational hints.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing `tastecode_ui` app architecture.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Add `ReviewPanelMode.gsd`.
  - Thread GSD tab availability/open state into `_ReviewPanel`.
  - Render a GSD tab, GSD header, GSD content, close/restore controls, and fallback behavior.

- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - Make `_GSDProductBuilderLanding` usable in the narrower right panel through an optional density/variant argument.
  - Keep current full GSD feature set: Home, New, Improve, Copy, Progress, Advanced.

- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Add `_gsdTabOpen` state and `_gsdTabAvailable` getter.
  - Update mode switching to open/select GSD or AutoByTaste tabs.
  - Pass GSD content/callbacks into `_ReviewPanel`.
  - Replace center GSD/AutoByTaste landings with informational hints.
  - Update right-panel fallback state logic.

- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
  - Cover GSD in `effectiveReviewPanelMode(...)`.

- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Cover GSD right-sidebar tab behavior and center hint behavior.

---

### Task 1: Add GSD to right-panel mode fallback tests first

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add failing tests for GSD tab fallback behavior**

Edit `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart` and replace its contents with:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('effectiveReviewPanelMode', () {
    test('keeps selected GSD mode when the tab is available and open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.gsd,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: true,
          gsdTabOpen: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.gsd,
      );
    });

    test('falls back to Todos when selected GSD is closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.gsd,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: true,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.todos,
      );
    });

    test('falls back to Review when selected GSD is unavailable and Todos is closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.gsd,
          todosTabOpen: false,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.review,
      );
    });

    test('falls back to GSD before AutoByTaste when defaults are closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.todos,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: true,
          gsdTabOpen: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: true,
        ),
        ReviewPanelMode.gsd,
      );
    });

    test('keeps selected AutoByTaste mode when the tab is available and open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.AutoByTaste,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: true,
        ),
        ReviewPanelMode.AutoByTaste,
      );
    });

    test('falls back to Todos before AutoByTaste when selected AutoByTaste is closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.AutoByTaste,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.todos,
      );
    });

    test('falls back to AutoByTaste when Todos, Review, and GSD are closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.todos,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: true,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: true,
        ),
        ReviewPanelMode.AutoByTaste,
      );
    });

    test('falls back to Markdown when no default or workflow tabs are open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.AutoByTaste,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: true,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: true,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.markdown,
      );
    });
  });
}
```

- [ ] **Step 2: Run the targeted test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart
```

Expected: FAIL with errors similar to `No named parameter with the name 'gsdTabAvailable'` and `Member not found: 'gsd'`.

---

### Task 2: Implement GSD mode fallback in the pure tab selector

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add GSD to `ReviewPanelMode` and `effectiveReviewPanelMode`**

In `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`, replace:

```dart
enum ReviewPanelMode { todos, review, markdown, browser, AutoByTaste }
```

with:

```dart
enum ReviewPanelMode { todos, review, gsd, markdown, browser, AutoByTaste }
```

Then replace the whole `effectiveReviewPanelMode(...)` function with:

```dart
ReviewPanelMode effectiveReviewPanelMode({
  required ReviewPanelMode mode,
  required bool todosTabOpen,
  required bool reviewTabOpen,
  required bool gsdTabAvailable,
  required bool gsdTabOpen,
  required bool hasMarkdownTabs,
  required bool hasBrowserTabs,
  required bool AutoByTasteTabAvailable,
  required bool AutoByTasteTabOpen,
}) {
  final gsdVisible = gsdTabAvailable && gsdTabOpen;
  final AutoByTasteVisible = AutoByTasteTabAvailable && AutoByTasteTabOpen;
  if (mode == ReviewPanelMode.todos && todosTabOpen) {
    return mode;
  }
  if (mode == ReviewPanelMode.review && reviewTabOpen) {
    return mode;
  }
  if (mode == ReviewPanelMode.gsd && gsdVisible) {
    return mode;
  }
  if (mode == ReviewPanelMode.AutoByTaste && AutoByTasteVisible) {
    return mode;
  }
  if (mode == ReviewPanelMode.markdown && hasMarkdownTabs) {
    return mode;
  }
  if (mode == ReviewPanelMode.browser && hasBrowserTabs) {
    return mode;
  }
  if (todosTabOpen) {
    return ReviewPanelMode.todos;
  }
  if (reviewTabOpen) {
    return ReviewPanelMode.review;
  }
  if (gsdVisible) {
    return ReviewPanelMode.gsd;
  }
  if (AutoByTasteVisible) {
    return ReviewPanelMode.AutoByTaste;
  }
  if (hasMarkdownTabs) {
    return ReviewPanelMode.markdown;
  }
  return ReviewPanelMode.browser;
}
```

- [ ] **Step 2: Update all existing `effectiveReviewPanelMode(...)` call sites**

In `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`, update the call inside `_ReviewPanel.build` to include the two new named arguments:

```dart
      gsdTabAvailable: gsdTabAvailable,
      gsdTabOpen: gsdTabOpen,
```

In `clients/flutter/tastecode_ui/lib/main.dart`, update the call inside `_selectFirstOpenRightPanelTab()` to include:

```dart
      gsdTabAvailable: _gsdTabAvailable,
      gsdTabOpen: _gsdTabOpen,
```

- [ ] **Step 3: Run the targeted fallback tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart
```

Expected: the test may still FAIL because `_ReviewPanel` constructor fields for `gsdTabAvailable` and `gsdTabOpen` do not exist yet. That is acceptable at this step.

---

### Task 3: Thread GSD tab state through `_ReviewPanel`

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add GSD constructor fields to `_ReviewPanel`**

In `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`, add these required constructor parameters immediately after `reviewTabOpen`:

```dart
    required this.gsdTabAvailable,
    required this.gsdTabOpen,
    required this.gsdPanel,
```

Add these fields immediately after `final bool reviewTabOpen;`:

```dart
  final bool gsdTabAvailable;
  final bool gsdTabOpen;
  final Widget gsdPanel;
```

- [ ] **Step 2: Compute GSD visibility and open-tab state**

Inside `_ReviewPanel.build`, after the existing `final todoProgress = buildTodoProgress(todos);`, replace the current workflow visibility/open-tab declarations:

```dart
    final AutoByTasteVisible = AutoByTasteTabAvailable && AutoByTasteTabOpen;
    final hasOpenTabs = todosTabOpen ||
        reviewTabOpen ||
        AutoByTasteVisible ||
        markdownTabs.isNotEmpty ||
        browserTabs.isNotEmpty;
```

with:

```dart
    final gsdVisible = gsdTabAvailable && gsdTabOpen;
    final AutoByTasteVisible = AutoByTasteTabAvailable && AutoByTasteTabOpen;
    final hasOpenTabs = todosTabOpen ||
        reviewTabOpen ||
        gsdVisible ||
        AutoByTasteVisible ||
        markdownTabs.isNotEmpty ||
        browserTabs.isNotEmpty;
```

- [ ] **Step 3: Add `_gsdTabOpen` and `_gsdTabAvailable` in app state**

In `clients/flutter/tastecode_ui/lib/main.dart`, after:

```dart
  bool _reviewTabOpen = true;
```

add:

```dart
  bool _gsdTabOpen = false;
```

In `_resetRightPanelTabsForWorkspace()`, after `_reviewTabOpen = true;`, add:

```dart
    _gsdTabOpen = false;
```

After `_resetRightPanelTabsForWorkspace()`, add this getter before `_AutoByTasteTabAvailable`:

```dart
  bool get _gsdTabAvailable => _uiMode == TasteCodeUIMode.gsd;
```

- [ ] **Step 4: Pass GSD state into `_ReviewPanel`**

In `_buildReviewPanel()` in `clients/flutter/tastecode_ui/lib/main.dart`, after `reviewTabOpen: _reviewTabOpen,`, add:

```dart
      gsdTabAvailable: _gsdTabAvailable,
      gsdTabOpen: _gsdTabOpen,
      gsdPanel: _GSDProductBuilderLanding(
        projectName: _projectName,
        workspacePath: _workspacePath,
        projectRoot: _projectRoot,
        sidebar: true,
        onInsertPrompt: _insertPrompt,
        onRunPrompt: _submitPrompt,
      ),
```

The `sidebar` parameter does not exist yet; Task 5 adds it. Until then, compilation will fail as expected.

- [ ] **Step 5: Run the targeted tests and capture the next expected failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart
```

Expected: FAIL with `No named parameter with the name 'sidebar'` or GSD tab render handling still missing.

---

### Task 4: Render the GSD tab, header, close, and restore controls

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Add GSD tab to the tab row**

In `_ReviewPanel.build`, find the tab row block where Review and AutoByTaste tabs are rendered. Insert this block after the Review tab block and before the AutoByTaste block:

```dart
                            if (gsdVisible) ...[
                              if (todosTabOpen || reviewTabOpen)
                                const SizedBox(width: 8),
                              _ReviewModeTab(
                                label: 'GSD',
                                icon: Icons.auto_awesome_motion_outlined,
                                selected: effectiveMode == ReviewPanelMode.gsd,
                                onTap: () => onModeChanged(ReviewPanelMode.gsd),
                                onClose: () => onCloseMode(ReviewPanelMode.gsd),
                              ),
                            ],
```

Then in the AutoByTaste block, replace:

```dart
                              if (todosTabOpen || reviewTabOpen)
```

with:

```dart
                              if (todosTabOpen || reviewTabOpen || gsdVisible)
```

- [ ] **Step 2: Add GSD header row**

In the header switch area, after the Review header branch and before the AutoByTaste header branch, add:

```dart
                else if (effectiveMode == ReviewPanelMode.gsd)
                  Row(
                    children: const [
                      Icon(Icons.auto_awesome_motion_outlined,
                          size: 16, color: _blue),
                      SizedBox(width: 8),
                      Text(
                        'GSD Product Builder',
                        style: TextStyle(
                          color: _text,
                          fontWeight: FontWeight.w400,
                          fontSize: 14,
                        ),
                      ),
                    ],
                  )
```

- [ ] **Step 3: Render GSD panel content**

In the `Expanded(child: ...)` content chain, replace this section:

```dart
                    : effectiveMode == ReviewPanelMode.review
                        ? _ReviewDiffView(
```

with:

```dart
                    : effectiveMode == ReviewPanelMode.review
                        ? _ReviewDiffView(
```

Then immediately after the `_ReviewDiffView(...)` branch and before the AutoByTaste branch, insert:

```dart
                        : effectiveMode == ReviewPanelMode.gsd
                            ? gsdPanel
```

The resulting branch order should be: Todos, Review, GSD, AutoByTaste, Browser, Markdown.

- [ ] **Step 4: Add GSD restore-menu support**

In `_ReviewRestoreTabsButton`, add constructor parameters after `reviewTabOpen`:

```dart
    required this.gsdTabAvailable,
    required this.gsdTabOpen,
```

Add fields after `final bool reviewTabOpen;`:

```dart
  final bool gsdTabAvailable;
  final bool gsdTabOpen;
```

Update `hasClosedTabs` to:

```dart
    final hasClosedTabs = !todosTabOpen ||
        !reviewTabOpen ||
        (gsdTabAvailable && !gsdTabOpen) ||
        (AutoByTasteTabAvailable && !AutoByTasteTabOpen);
```

Add this popup item before the AutoByTaste item:

```dart
        if (gsdTabAvailable && !gsdTabOpen)
          const PopupMenuItem(
            value: ReviewPanelMode.gsd,
            child: _ArtifactMenuRow(
              icon: Icons.auto_awesome_motion_outlined,
              label: 'Open GSD',
            ),
          ),
```

Update the `_ReviewRestoreTabsButton(...)` call inside `_ReviewPanel.build` to pass:

```dart
                      gsdTabAvailable: gsdTabAvailable,
                      gsdTabOpen: gsdTabOpen,
```

- [ ] **Step 5: Update mode open/close/restore logic in main**

In `_buildReviewPanel()` in `clients/flutter/tastecode_ui/lib/main.dart`, update `onModeChanged` to include GSD:

```dart
          } else if (mode == ReviewPanelMode.gsd) {
            _gsdTabOpen = true;
```

Update `onCloseMode` to include GSD:

```dart
          } else if (mode == ReviewPanelMode.gsd) {
            _gsdTabOpen = false;
```

Update `onRestoreMode` to include GSD:

```dart
          } else if (mode == ReviewPanelMode.gsd) {
            _gsdTabOpen = true;
```

Place each snippet in the existing if/else chains next to Todos, Review, and AutoByTaste.

- [ ] **Step 6: Run fallback tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart
```

Expected: still may FAIL until `_GSDProductBuilderLanding.sidebar` is added in Task 5. If Task 5 has already been completed, expected PASS.

---

### Task 5: Adapt GSD Product Builder for sidebar use

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a sidebar flag to `_GSDProductBuilderLanding`**

In `clients/flutter/tastecode_ui/lib/src/components/composer.dart`, update the `_GSDProductBuilderLanding` constructor to include `this.sidebar = false`:

```dart
  const _GSDProductBuilderLanding({
    required this.projectName,
    required this.workspacePath,
    required this.projectRoot,
    required this.onInsertPrompt,
    required this.onRunPrompt,
    this.sidebar = false,
  });
```

Add the field after `final FileEntry? projectRoot;`:

```dart
  final bool sidebar;
```

- [ ] **Step 2: Make the GSD container scrollable and narrower in sidebar mode**

Inside `_GSDProductBuilderLandingState.build`, replace the first `return Container(` through its matching current top-level `child: Column(...)` wrapper with the following structure. Keep the existing `children: [...]` list exactly as it is inside the `Column`:

```dart
    final content = Container(
      width: double.infinity,
      padding: EdgeInsets.all(widget.sidebar ? 14 : 24),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(widget.sidebar ? 16 : 24),
        gradient: const LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [Color(0x222f3548), Color(0x16151923)],
        ),
        border: Border.all(color: const Color(0x333b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _GSDProductBuilderHeader(projectName: widget.projectName),
          const SizedBox(height: 22),
          const _GSDWorkflowRail(),
          const SizedBox(height: 18),
          _GSDPlanningStatusStrip(
            files: planningFiles,
            onReviewRoadmap: () => _run(gsdProductBuilderPrompt('roadmap')),
            onCheckProgress: () => _run(gsdProductBuilderPrompt('progress')),
          ),
          const SizedBox(height: 22),
          _GSDModeTabs(
            mode: _mode,
            onChanged: _setMode,
          ),
          const SizedBox(height: 18),
          AnimatedSwitcher(
            duration: const Duration(milliseconds: 180),
            child: KeyedSubtree(
              key: ValueKey(_mode),
              child: _buildModeBody(),
            ),
          ),
        ],
      ),
    );
    if (!widget.sidebar) {
      return content;
    }
    return ListView(
      padding: const EdgeInsets.fromLTRB(14, 14, 14, 18),
      children: [content],
    );
```

This step intentionally keeps the existing GSD feature set and only changes padding/scroll behavior for sidebar use.

- [ ] **Step 3: Run analyzer for syntax issues**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or existing unrelated warnings only. If syntax errors appear in `composer.dart`, fix the build wrapper so there is exactly one top-level return path from `build`.

---

### Task 6: Update mode switching and center landing behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Update header mode switch behavior**

In `clients/flutter/tastecode_ui/lib/main.dart`, find the `onToggleMode` callback in `_Header`. Replace the existing mode-specific branch:

```dart
                  if (_uiMode == TasteCodeUIMode.AutoByTaste) {
                    _rightPanelVisible = true;
                    _AutoByTasteTabOpen = true;
                    _reviewMode = ReviewPanelMode.AutoByTaste;
                  }
```

with:

```dart
                  if (_uiMode == TasteCodeUIMode.gsd) {
                    _rightPanelVisible = true;
                    _gsdTabOpen = true;
                    _reviewMode = ReviewPanelMode.gsd;
                  } else if (_uiMode == TasteCodeUIMode.AutoByTaste) {
                    _rightPanelVisible = true;
                    _AutoByTasteTabOpen = true;
                    _reviewMode = ReviewPanelMode.AutoByTaste;
                  }
```

Keep the existing `if (_uiMode == TasteCodeUIMode.AutoByTaste) { unawaited(_loadProjectAutoByTaste()); }` after `setState`.

- [ ] **Step 2: Add reusable center mode hint widget**

In `clients/flutter/tastecode_ui/lib/main.dart`, add this private widget near `_buildNewChatLanding()` or near other small landing widgets:

```dart
class _ModeRightSidebarHint extends StatelessWidget {
  const _ModeRightSidebarHint({
    required this.icon,
    required this.title,
    required this.message,
  });

  final IconData icon;
  final String title;
  final String message;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(18, 16, 18, 16),
      decoration: BoxDecoration(
        color: const Color(0x14151923),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: const Color(0x333b4352)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, color: _blue, size: 20),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  title,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 15,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  message,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 13,
                    height: 1.35,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
```

- [ ] **Step 3: Replace center GSD/AutoByTaste landing controls with hints**

In `_buildNewChatLanding()`, replace this switch:

```dart
                      switch (_uiMode) {
                        TasteCodeUIMode.gsd => _GSDProductBuilderLanding(
                            projectName: _projectName,
                            workspacePath: _workspacePath,
                            projectRoot: _projectRoot,
                            onInsertPrompt: _insertPrompt,
                            onRunPrompt: _submitPrompt,
                          ),
                        TasteCodeUIMode.AutoByTaste =>
                          _AutoByTasteWorkflowLanding(
                            projectName: _projectName,
                            bootstrapped: _activeChat.AutoByTasteBootstrapped,
                            onRunPrompt: _submitPrompt,
                          ),
                        TasteCodeUIMode.defaultMode =>
                          _NewChatWelcomeBanner(projectName: _projectName),
                      },
```

with:

```dart
                      switch (_uiMode) {
                        TasteCodeUIMode.gsd => const _ModeRightSidebarHint(
                            icon: Icons.auto_awesome_motion_outlined,
                            title: 'GSD mode is active',
                            message:
                                'GSD tools are available in the right sidebar.',
                          ),
                        TasteCodeUIMode.AutoByTaste => const _ModeRightSidebarHint(
                            icon: Icons.bolt,
                            title: 'AutoByTaste mode is active',
                            message:
                                'AutoByTaste workflow controls are available in the right sidebar.',
                          ),
                        TasteCodeUIMode.defaultMode =>
                          _NewChatWelcomeBanner(projectName: _projectName),
                      },
```

- [ ] **Step 4: Run widget tests and capture failures for Task 7**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: existing tests may need expectations updated to include GSD tab behavior. Task 7 handles that.

---

### Task 7: Add widget coverage for GSD tab and center hints

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add desktop GSD tab widget test**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, after the `AutoByTaste mode keeps Todos and Review tabs visible on desktop` test, add:

```dart
  testWidgets('gsd mode opens GSD tab in the right sidebar on desktop',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    await tester
        .tap(find.byTooltip('Switch to GSD Product Builder mode').first);
    await tester.pumpAndSettle();

    expect(find.text('GSD'), findsWidgets);
    expect(find.text('GSD Product Builder'), findsOneWidget);
    expect(find.text('GSD tools are available in the right sidebar.'),
        findsOneWidget);
    expect(find.text('Build a new product from an idea'), findsNothing);
  });
```

- [ ] **Step 2: Add center AutoByTaste hint widget test**

In the same file, add:

```dart
  testWidgets('AutoByTaste mode shows center hint and sidebar tab',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await tester.pumpAndSettle();

    await tester
        .tap(find.byTooltip('Switch to GSD Product Builder mode').first);
    await tester.pumpAndSettle();
    await tester
        .tap(find.byTooltip('Switch to AutoByTaste workflow mode').first);
    await tester.pumpAndSettle();

    expect(find.text('AutoByTaste'), findsWidgets);
    expect(
      find.text('AutoByTaste workflow controls are available in the right sidebar.'),
      findsOneWidget,
    );
    expect(find.text('Choose what happens next. TasteCode will send the right AutoByTaste workflow for you.'),
        findsNothing);
  });
```

- [ ] **Step 3: Run widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS. If there are multiple `GSD Product Builder` texts because the tab label and header both match, change the expectation to `findsWidgets` for that exact label.

---

### Task 8: Run focused and full Flutter verification

**Files:**
- No source modifications unless tests reveal a defect.

- [ ] **Step 1: Run focused right-panel tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart test/widget_test.dart test/AutoByTaste_panel_test.dart
```

Expected: PASS.

- [ ] **Step 2: Run full Flutter test suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS.

- [ ] **Step 3: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or existing unrelated warnings only. Any new warnings/errors in modified files must be fixed.

---

### Task 9: Commit implementation

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Review final diff**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
```

Expected: diff only contains the GSD/AutoByTaste right-sidebar tab implementation and tests.

- [ ] **Step 2: Stage only implementation files**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
```

Expected: only these files are staged. Existing unrelated Go working-tree changes remain unstaged unless they were already staged by someone else.

- [ ] **Step 3: Commit**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code commit -m "feat: move gsd AutoByTaste controls to right tabs"
```

Expected: commit succeeds.

- [ ] **Step 4: Confirm working tree state**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: implementation files are clean. Pre-existing unrelated Go file modifications may still appear.
