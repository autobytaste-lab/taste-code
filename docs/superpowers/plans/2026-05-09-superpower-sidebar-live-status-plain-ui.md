# AutoByTaste Sidebar Live Status Plain UI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix the false AutoByTaste live-disconnected warning and simplify the right-sidebar AutoByTaste tab into a plain, compact workflow list with expandable milestones.

**Architecture:** Keep the existing Flutter right-panel architecture. `main.dart` owns the AutoByTaste stream lifecycle and connection flag; `_ReviewPanel` passes state through; `AutoByTastePanel` owns only local UI state such as checklist expansion. Treat any incoming AutoByTaste stream event as live, and render warnings only from confirmed disconnected state.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode UI component patterns, existing `ProjectAutoByTastetate` and `ProjectAutoByTastetreamEvent` models.

---

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Update AutoByTaste stream connection semantics so any stream event marks live updates connected.
  - Keep failure paths setting `_AutoByTasteConnected = false`.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`
  - Replace card-style layout with plain list-style rows.
  - Add local `_showAllMilestones` state.
  - Show current/next milestone by default and full checklist only when expanded.
  - Render connection and validation warnings inline.
- Modify: `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart`
  - Update widget tests for compact/default milestone display, expansion behavior, connection warning visibility, and existing actions.
- Modify: `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart`
  - Add a small helper-level test for AutoByTaste stream connection semantics if implemented as a helper; otherwise keep this file unchanged.
- Optional modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Only if a tiny helper function is introduced near existing AutoByTaste helpers, such as `isAutoByTastetreamEventLive(event)`.

---

### Task 1: Add failing tests for compact AutoByTaste panel behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart`

- [ ] **Step 1: Add test helpers to `AutoByTaste_panel_test.dart`**

Add these helpers near the top of the file after imports:

```dart
ProjectAutoByTastetate activeAutoByTastetate({
  String nextRequired = 'context_explored',
  Map<String, bool>? milestones,
  AutoByTasteValidationError? error,
}) {
  var state = ProjectAutoByTastetate.fromJson({
    'project_id': 'proj-1',
    'active': true,
    'skill': 'brainstorming',
    'status': 'active',
    'blocked': true,
    'next_required': nextRequired,
    'milestones': milestones ??
        {
          'context_explored': false,
          'visual_companion_decided': false,
          'clarifying_questions_complete': false,
        },
  });
  if (error != null) {
    state = state.withError(error);
  }
  return state;
}

Future<void> pumpAutoByTastePanel(
  WidgetTester tester, {
  required ProjectAutoByTastetate state,
  bool connected = true,
  bool busy = false,
  Future<void> Function()? onStart,
  Future<void> Function(String requirement)? onStartTransformer,
  Future<void> Function(String milestone)? onRequestMilestone,
  Future<void> Function()? onApprove,
  Future<void> Function()? onRefresh,
}) async {
  await tester.pumpWidget(MaterialApp(
    home: Scaffold(
      body: AutoByTastePanel(
        state: state,
        connected: connected,
        busy: busy,
        onStart: onStart ?? () async {},
        onStartTransformer: onStartTransformer ?? (_) async {},
        onRequestMilestone: onRequestMilestone ?? (_) async {},
        onApprove: onApprove ?? () async {},
        onRefresh: onRefresh ?? () async {},
      ),
    ),
  ));
}
```

- [ ] **Step 2: Add failing test for compact milestone default and expansion**

Append this test in `main()`:

```dart
testWidgets('AutoByTaste panel shows current milestone before full checklist',
    (tester) async {
  final state = activeAutoByTastetate(
    nextRequired: 'visual_companion_decided',
    milestones: {
      'context_explored': true,
      'visual_companion_decided': false,
      'clarifying_questions_complete': false,
    },
  );

  await pumpAutoByTastePanel(tester, state: state);

  expect(find.text('Current milestone'), findsOneWidget);
  expect(find.text('Visual companion decided'), findsOneWidget);
  expect(find.text('Show all milestones'), findsOneWidget);
  expect(find.text('Context explored'), findsNothing);
  expect(find.text('Clarifying questions complete'), findsNothing);

  await tester.tap(find.text('Show all milestones'));
  await tester.pump();

  expect(find.text('Hide milestones'), findsOneWidget);
  expect(find.text('Context explored'), findsOneWidget);
  expect(find.text('Clarifying questions complete'), findsOneWidget);
});
```

- [ ] **Step 3: Add failing tests for connection warning visibility**

Append these tests in `main()`:

```dart
testWidgets('AutoByTaste panel hides disconnected warning when connected',
    (tester) async {
  await pumpAutoByTastePanel(
    tester,
    state: activeAutoByTastetate(),
    connected: true,
  );

  expect(
    find.text('Live updates disconnected. Use refresh to reload state.'),
    findsNothing,
  );
});

testWidgets('AutoByTaste panel shows disconnected warning when disconnected',
    (tester) async {
  await pumpAutoByTastePanel(
    tester,
    state: activeAutoByTastetate(),
    connected: false,
  );

  expect(
    find.text('Live updates disconnected. Use refresh to reload state.'),
    findsOneWidget,
  );
});
```

- [ ] **Step 4: Add failing test for inline errors**

Append this test in `main()`:

```dart
testWidgets('AutoByTaste panel renders validation errors inline',
    (tester) async {
  await pumpAutoByTastePanel(
    tester,
    state: activeAutoByTastetate(
      error: const AutoByTasteValidationError(
        code: 'AutoByTaste_refresh_failed',
        message: 'AutoByTaste refresh failed',
      ),
    ),
  );

  expect(find.byIcon(Icons.warning_amber_rounded), findsOneWidget);
  expect(find.text('AutoByTaste refresh failed'), findsOneWidget);
});
```

- [ ] **Step 5: Run the focused tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_panel_test.dart
```

Expected: at least the compact milestone/default expansion test fails because the current panel renders all milestones and has no `Current milestone` or `Show all milestones` labels. The inline warning icon test may also fail because the existing warning uses a red bordered card without `Icons.warning_amber_rounded`.

---

### Task 2: Implement plain compact AutoByTaste panel UI

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart`

- [ ] **Step 1: Add expansion state to `_AutoByTastePanelState`**

In `_AutoByTastePanelState`, add this field above `_transformerRequirementController`:

```dart
bool _showAllMilestones = false;
```

- [ ] **Step 2: Replace `build()` with a plain list layout**

Replace the entire `build()` method in `_AutoByTastePanelState` with:

```dart
@override
Widget build(BuildContext context) {
  final milestones = _visibleMilestones();
  return ListView(
    padding: const EdgeInsets.fromLTRB(16, 14, 16, 18),
    children: [
      _headerRow(),
      const SizedBox(height: 14),
      _statusSummary(),
      const SizedBox(height: 14),
      if (!widget.state.active) _startActions() else _activeActions(),
      const SizedBox(height: 14),
      _currentMilestoneSection(),
      if (milestones.isNotEmpty) ...[
        const SizedBox(height: 6),
        TextButton.icon(
          style: TextButton.styleFrom(
            alignment: Alignment.centerLeft,
            padding: EdgeInsets.zero,
            foregroundColor: _muted,
          ),
          onPressed: () => setState(() {
            _showAllMilestones = !_showAllMilestones;
          }),
          icon: Icon(
            _showAllMilestones
                ? Icons.expand_less_rounded
                : Icons.expand_more_rounded,
            size: 18,
          ),
          label: Text(_showAllMilestones ? 'Hide milestones' : 'Show all milestones'),
        ),
        if (_showAllMilestones) ...[
          const SizedBox(height: 4),
          for (final milestone in milestones) _milestoneRow(milestone),
        ],
      ],
      if (widget.state.specPath.trim().isNotEmpty ||
          widget.state.specCommit.trim().isNotEmpty) ...[
        const SizedBox(height: 14),
        _evidenceRows(),
      ],
      if (widget.state.lastError != null) ...[
        const SizedBox(height: 14),
        _inlineWarning(
          widget.state.lastError!.message,
          color: _red,
          icon: Icons.warning_amber_rounded,
        ),
      ],
      if (!widget.connected) ...[
        const SizedBox(height: 14),
        _inlineWarning(
          'Live updates disconnected. Use refresh to reload state.',
          color: _yellow,
          icon: Icons.wifi_off_rounded,
        ),
      ],
    ],
  );
}
```

- [ ] **Step 3: Add helper methods used by the new build method**

Add these methods inside `_AutoByTastePanelState`, below `dispose()` and before `build()`:

```dart
List<String> _visibleMilestones() {
  if (widget.state.milestones.keys.isEmpty) {
    return AutoByTastePanel.milestoneLabels.keys.toList();
  }
  return AutoByTastePanel.milestoneLabels.keys
      .where((key) => widget.state.milestones.containsKey(key))
      .toList();
}

String _milestoneLabel(String milestone) {
  return AutoByTastePanel.milestoneLabels[milestone] ?? milestone;
}

Widget _headerRow() {
  return Row(
    children: [
      const Icon(Icons.bolt, color: _blue, size: 18),
      const SizedBox(width: 8),
      const Expanded(
        child: Text(
          'AutoByTaste',
          style: TextStyle(
            color: _text,
            fontSize: 16,
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
      IconButton(
        tooltip: 'Refresh',
        onPressed: widget.busy ? null : () => unawaited(widget.onRefresh()),
        icon: const Icon(Icons.refresh, color: _muted, size: 18),
      ),
    ],
  );
}

Widget _statusSummary() {
  final state = widget.state;
  final details = <String>[
    AutoByTastetatusLabel(state.status),
    if (state.workflowStage.isNotEmpty) 'Stage: ${state.workflowStage}',
    if (state.isTransformer) 'Mode: transformer',
    if (state.requirement.isNotEmpty) 'Requirement: ${state.requirement}',
    if (state.isTransformer && state.autoClearSpecGate)
      'Transformer auto-clears final spec review',
  ];
  return Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Text(
        state.skill.isEmpty ? 'No active workflow' : state.skill,
        style: const TextStyle(color: _text, fontSize: 14),
      ),
      const SizedBox(height: 6),
      for (final detail in details) ...[
        Text(
          detail,
          style: TextStyle(
            color: detail == 'Cleared' ||
                    detail == 'Transformer auto-clears final spec review'
                ? _green
                : detail == 'Active'
                    ? _blue
                    : _muted,
            fontSize: 12,
            height: 1.35,
          ),
        ),
        const SizedBox(height: 3),
      ],
    ],
  );
}

Widget _currentMilestoneSection() {
  final nextRequired = widget.state.nextRequired.trim();
  if (nextRequired.isEmpty) {
    return const Text(
      'No pending milestone',
      style: TextStyle(color: _muted, fontSize: 12),
    );
  }
  return Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      const Text(
        'Current milestone',
        style: TextStyle(color: _muted, fontSize: 12),
      ),
      const SizedBox(height: 6),
      _milestoneRow(nextRequired, prominent: true),
    ],
  );
}
```

- [ ] **Step 4: Rename and simplify action/evidence/warning methods**

In `AutoByTaste_panel.dart`:

1. Rename `_startCard()` to `_startActions()` and remove any card semantics. Keep the existing `ElevatedButton`, `TextField`, and `OutlinedButton` behavior intact.
2. Rename `_milestoneTile(String milestone)` to `_milestoneRow(String milestone, {bool prominent = false})` and replace its body with:

```dart
Widget _milestoneRow(String milestone, {bool prominent = false}) {
  final state = widget.state;
  final done = state.milestones[milestone] == true;
  final enabled = canRequestAutoByTasteMilestone(state, milestone) && !widget.busy;
  return Padding(
    padding: EdgeInsets.symmetric(vertical: prominent ? 3 : 5),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Icon(
          done ? Icons.check_circle : Icons.radio_button_unchecked,
          color: done ? _green : _muted,
          size: 17,
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            _milestoneLabel(milestone),
            style: TextStyle(
              color: prominent ? _text : _muted,
              fontSize: prominent ? 13 : 12,
              height: 1.3,
            ),
          ),
        ),
        if (!done)
          TextButton(
            style: TextButton.styleFrom(
              padding: const EdgeInsets.symmetric(horizontal: 6),
              minimumSize: const Size(0, 32),
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
            ),
            onPressed: enabled
                ? () => unawaited(widget.onRequestMilestone(milestone))
                : null,
            child: const Text('Mark complete'),
          ),
      ],
    ),
  );
}
```

3. Rename `_evidenceCard()` to `_evidenceRows()` and replace its body with:

```dart
Widget _evidenceRows() {
  final state = widget.state;
  return Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      if (state.specPath.isNotEmpty)
        Text(
          'Spec: ${state.specPath}',
          style: const TextStyle(color: _muted, fontSize: 12, height: 1.35),
        ),
      if (state.specCommit.isNotEmpty)
        Text(
          'Commit: ${state.specCommit}',
          style: const TextStyle(color: _muted, fontSize: 12, height: 1.35),
        ),
    ],
  );
}
```

4. Replace `_warningCard(AutoByTasteValidationError error)` with:

```dart
Widget _inlineWarning(
  String message, {
  required Color color,
  required IconData icon,
}) {
  return Row(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Icon(icon, color: color, size: 16),
      const SizedBox(width: 8),
      Expanded(
        child: Text(
          message,
          style: TextStyle(color: color, fontSize: 12, height: 1.35),
        ),
      ),
    ],
  );
}
```

5. Delete the old `_statusCard()` method because `_statusSummary()` replaces it.

- [ ] **Step 5: Run formatter**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/AutoByTaste_panel.dart test/AutoByTaste_panel_test.dart
```

Expected: formatter completes without errors.

- [ ] **Step 6: Run focused panel tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_panel_test.dart
```

Expected: all `AutoByTaste_panel_test.dart` tests pass. If a test cannot tap `Mark complete` because the milestone is hidden behind expansion, update that existing test to tap `Show all milestones` before tapping `Mark complete`, or rely on the prominent current milestone if it is still visible.

- [ ] **Step 7: Commit Task 2**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart
git commit -m "feat: simplify AutoByTaste sidebar panel"
```

Expected: commit succeeds and includes only the AutoByTaste panel and test updates.

---

### Task 3: Fix AutoByTaste stream connection false negative

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Optional modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Optional modify: `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart`

- [ ] **Step 1: Add a helper if keeping connection semantics testable outside widget internals**

If a helper is desired, add this near the existing AutoByTaste helper functions in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, after `preserveAutoByTastetateOnFailure`:

```dart
bool shouldMarkAutoByTastetreamConnected(ProjectAutoByTastetreamEvent event) {
  return event.connected || event.state != null || event.type.trim().isNotEmpty;
}
```

If avoiding a new helper, skip this step and use `event.connected || event.state != null || event.type.trim().isNotEmpty` directly in `main.dart`.

- [ ] **Step 2: Add helper tests if the helper was added**

If Step 1 added the helper, append these tests to `clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart`:

```dart
test('stream event with state marks AutoByTaste connected', () {
  final event = ProjectAutoByTastetreamEvent(
    type: 'AutoByTaste_state_changed',
    projectId: 'proj-1',
    connected: false,
    state: activeBrainstormingState(),
  );

  expect(shouldMarkAutoByTastetreamConnected(event), isTrue);
});

test('empty stream event does not mark AutoByTaste connected', () {
  const event = ProjectAutoByTastetreamEvent(
    type: '',
    projectId: '',
    connected: false,
  );

  expect(shouldMarkAutoByTastetreamConnected(event), isFalse);
});
```

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_state_lifecycle_test.dart
```

Expected before implementation in `main.dart`: helper tests pass if helper was added. These tests document semantics but do not yet verify UI integration.

- [ ] **Step 3: Update `_subscribeProjectAutoByTaste` in `main.dart`**

In `clients/flutter/tastecode_ui/lib/main.dart`, find this listener body:

```dart
setState(() {
  if (event.connected) {
    _AutoByTasteConnected = true;
  }
  final state = event.state;
  if (state != null) {
    _applyProjectAutoByTastetate(state);
  }
});
```

Replace it with one of these versions.

If the helper from Step 1 exists:

```dart
setState(() {
  if (shouldMarkAutoByTastetreamConnected(event)) {
    _AutoByTasteConnected = true;
  }
  final state = event.state;
  if (state != null) {
    _applyProjectAutoByTastetate(state);
  }
});
```

If no helper was added:

```dart
setState(() {
  if (event.connected || event.state != null || event.type.trim().isNotEmpty) {
    _AutoByTasteConnected = true;
  }
  final state = event.state;
  if (state != null) {
    _applyProjectAutoByTastetate(state);
  }
});
```

Keep the existing `onError` and `onDone` handlers setting `_AutoByTasteConnected = false`.

- [ ] **Step 4: Keep REST refresh failure behavior unchanged**

Confirm `_loadProjectAutoByTaste()` still sets `_AutoByTasteConnected = false` only in the catch block. Do not set `_AutoByTasteConnected = false` after successful REST refresh. The successful REST refresh should apply state and subscribe to the stream without showing a warning unless the stream actually fails.

- [ ] **Step 5: Run formatter**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/main.dart lib/src/data/runtime_models.dart test/AutoByTaste_state_lifecycle_test.dart
```

Expected: formatter completes without errors. If `runtime_models.dart` or `AutoByTaste_state_lifecycle_test.dart` was not modified, it is still safe to include it in the format command.

- [ ] **Step 6: Run lifecycle and runtime model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_state_lifecycle_test.dart test/runtime_models_test.dart
```

Expected: all tests pass.

- [ ] **Step 7: Commit Task 3**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart
git commit -m "fix: keep AutoByTaste live status connected on stream events"
```

Expected: commit succeeds. If `runtime_models.dart` and `AutoByTaste_state_lifecycle_test.dart` were not modified, omit them from `git add`.

---

### Task 4: Run right-panel regression tests and polish labels

**Files:**
- Modify if needed: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify if needed: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Test: `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] **Step 1: Run right-panel tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart test/AutoByTaste_panel_test.dart
```

Expected: all tests pass. The `effectiveReviewPanelMode` behavior should not need changes.

- [ ] **Step 2: If `_ReviewPanel` header feels redundant, keep it minimal but do not redesign tabs**

Inspect the AutoByTaste header in `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`. Leave this existing block unchanged unless the simplified `AutoByTastePanel` creates duplicate noisy status text:

```dart
else if (effectiveMode == ReviewPanelMode.AutoByTaste)
  Row(
    children: [
      const Icon(Icons.bolt, size: 16, color: _blue),
      const SizedBox(width: 8),
      const Text(
        'AutoByTaste workflow',
        style: TextStyle(
          color: _text,
          fontWeight: FontWeight.w400,
          fontSize: 14,
        ),
      ),
      const Spacer(),
      Text(
        AutoByTastetate.active ? AutoByTastetate.status : 'inactive',
        style: const TextStyle(color: _muted, fontSize: 12),
      ),
    ],
  )
```

If it needs polish, change only the label to `AutoByTaste` and keep the status on the right:

```dart
else if (effectiveMode == ReviewPanelMode.AutoByTaste)
  Row(
    children: [
      const Icon(Icons.bolt, size: 16, color: _blue),
      const SizedBox(width: 8),
      const Text(
        'AutoByTaste',
        style: TextStyle(
          color: _text,
          fontWeight: FontWeight.w400,
          fontSize: 14,
        ),
      ),
      const Spacer(),
      Text(
        AutoByTastetate.active ? AutoByTastetate.status : 'inactive',
        style: const TextStyle(color: _muted, fontSize: 12),
      ),
    ],
  )
```

- [ ] **Step 3: Format if `review_panel.dart` changed**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/review_panel.dart
```

Expected: formatter completes without errors.

- [ ] **Step 4: Re-run right-panel tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart test/AutoByTaste_panel_test.dart
```

Expected: all tests pass.

- [ ] **Step 5: Commit Task 4 if any files changed**

If `review_panel.dart` or related tests changed, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart
git commit -m "polish: simplify AutoByTaste right panel header"
```

Expected: commit succeeds. If no files changed in this task, do not create an empty commit.

---

### Task 5: Final validation

**Files:**
- No planned source modifications.

- [ ] **Step 1: Run all focused Flutter tests touched by this work**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_panel_test.dart test/AutoByTaste_state_lifecycle_test.dart test/runtime_models_test.dart test/right_panel_tabs_test.dart
```

Expected: all tests pass.

- [ ] **Step 2: Run static analysis for Flutter UI package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new analyzer errors. Existing warnings unrelated to this work should be noted in the final report if present.

- [ ] **Step 3: Inspect git diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git diff -- clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart
```

Expected: either no uncommitted changes remain, or only intentional final polish changes are shown.

- [ ] **Step 4: Commit any final polish changes**

If Step 3 shows intentional uncommitted changes, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart clients/flutter/tastecode_ui/test/AutoByTaste_state_lifecycle_test.dart clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart
git commit -m "test: validate AutoByTaste sidebar live status"
```

Expected: commit succeeds. If there are no uncommitted changes, skip this step.

- [ ] **Step 5: Final implementation report**

Report these items:

```text
Implemented:
- Fixed AutoByTaste live status so stream events keep the panel connected.
- Simplified AutoByTaste panel into a plain compact list UI.
- Added expandable full milestone checklist.
- Kept disconnected warning only for disconnected state.

Validation:
- flutter test test/AutoByTaste_panel_test.dart test/AutoByTaste_state_lifecycle_test.dart test/runtime_models_test.dart test/right_panel_tabs_test.dart
- flutter analyze

Notes:
- Mention any pre-existing analyzer warnings or skipped optional polish.
```

---

## Self-Review

Spec coverage:

- False disconnected warning: Task 3 updates stream connection semantics and Task 1/2 cover visible warning behavior.
- Plain UI without cards/borders: Task 2 replaces `Container` card sections with plain rows/text.
- Current/next milestone by default: Task 1 and Task 2 implement default current milestone plus expandable checklist.
- Preserve actions: Task 2 keeps start, Transformer start, approve, refresh, and milestone callbacks.
- Testing: Tasks 1, 3, 4, and 5 include focused widget/helper tests plus final validation.

Placeholder scan:

- No `TBD`, `TODO`, or unspecified implementation steps remain.
- Optional steps are explicitly scoped and include skip conditions.

Type consistency:

- Uses existing types: `ProjectAutoByTastetate`, `AutoByTasteValidationError`, `ProjectAutoByTastetreamEvent`, `AutoByTastePanel`, `ReviewPanelMode`.
- New optional helper name is consistent: `shouldMarkAutoByTastetreamConnected`.
