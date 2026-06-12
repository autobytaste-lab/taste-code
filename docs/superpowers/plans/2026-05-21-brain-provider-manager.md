# Brain Provider Manager Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rename the Provider Manager user-facing area to Brain and split its page into Provider and Agent Brains tabs while preserving existing `agentModelRouting.responsibilities` save behavior.

**Architecture:** Keep the existing Provider Manager state and save contract intact. Add a local tab state inside the current provider settings page so Provider and Agent Brains are separate views over the same provider/model/routing draft data. Update only user-facing labels and tests; internal `providerManager` identifiers may remain unchanged to minimize churn.

**Tech Stack:** Flutter/Dart UI, Flutter widget tests, existing TasteCode workspace settings models, existing Go runtime settings schema with no runtime changes.

---

## File Structure

- Modify `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - Owns the left sidebar action label for opening the Provider Manager page. Change visible text to Brain.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Owns the standalone page title. Change user-facing page title from Provider Manager to Brain.
- Modify `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
  - Owns `_ProviderManagerPage`, `_ProviderSettingsPanel`, provider/model drafts, and agent role routing drafts.
  - Add Brain tabs and move the visible Agent Roles section into the Agent Brains tab.
  - Rename user-facing Agent Roles copy to Agent Brains while preserving existing routing data structures.
- Modify `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add/adjust widget tests for sidebar Brain label and Brain page tabs.
  - Add source-level assertions for the tab labels and absence of the old embedded Agent Roles heading.
- Optionally modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Only if an existing test expects Provider Manager text in a serialized or display value. No change is expected from current exploration.

No Go files should change for this feature because the spec keeps the existing settings schema and runtime behavior.

---

### Task 1: Rename Provider Manager navigation to Brain

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a failing source test for the sidebar label**

Add this test near the existing source-level tests in `clients/flutter/tastecode_ui/test/widget_test.dart`, after `terminal panel source keeps chrome simple`:

```dart
test('sidebar exposes Brain navigation instead of Provider Manager', () {
  final source = io.File('lib/src/components/sidebar.dart').readAsStringSync();

  expect(source, contains("label: 'Brain'"));
  expect(source, isNot(contains("label: 'Provider Manager'")));
});
```

- [ ] **Step 2: Run the targeted test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "sidebar exposes Brain navigation instead of Provider Manager"
```

Expected: FAIL because `sidebar.dart` still contains `label: 'Provider Manager'` and does not contain `label: 'Brain'`.

- [ ] **Step 3: Change the sidebar action label**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`, change only the visible label in the `_SidebarAction` that uses `Icons.hub_outlined` and `onOpenProviderManager`:

```dart
_SidebarAction(
  icon: Icons.hub_outlined,
  label: 'Brain',
  onTap: onOpenProviderManager,
),
```

Do not rename `onOpenProviderManager` in this task.

- [ ] **Step 4: Add a failing source test for the page title**

Add this test next to the sidebar label source test in `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
test('home title uses Brain for the provider manager page', () {
  final source = io.File('lib/src/app/taste_code_home.dart').readAsStringSync();

  expect(source, contains("? 'Brain'"));
  expect(source, isNot(contains("? 'Provider Manager'")));
});
```

- [ ] **Step 5: Run the page title test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "home title uses Brain for the provider manager page"
```

Expected: FAIL because `_TasteCodeHomeShellState.title` still uses `? 'Provider Manager'`.

- [ ] **Step 6: Change the standalone page title**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, change the `showProviderManagerPage` title branch from Provider Manager to Brain:

```dart
title: showProviderManagerPage
    ? 'Brain'
    : showPluginsPage
        ? 'Plugins'
        : _activeChatTitle,
```

Do not rename `_providerManagerPageVisible` in this task.

- [ ] **Step 7: Run the targeted tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "sidebar exposes Brain navigation instead of Provider Manager"
flutter test test/widget_test.dart --plain-name "home title uses Brain for the provider manager page"
```

Expected: both tests PASS.

- [ ] **Step 8: Commit Task 1**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat(ui): rename provider manager navigation to brain"
```

Expected: commit succeeds with only the two UI files and test file staged.

---

### Task 2: Add Brain page tabs and keep Provider as the default tab

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a failing source test for the Brain tabs**

Add this test near the other source tests in `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
test('provider settings source defines Brain tabs', () {
  final source = io
      .File('lib/src/components/provider_settings_panel.dart')
      .readAsStringSync();

  expect(source, contains("'Provider'"));
  expect(source, contains("'Agent Brains'"));
  expect(source, contains('class _BrainTabButton'));
});
```

- [ ] **Step 2: Run the Brain tabs source test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "provider settings source defines Brain tabs"
```

Expected: FAIL because `_BrainTabButton` and the Agent Brains tab label do not exist yet.

- [ ] **Step 3: Add tab state to `_ProviderSettingsPanelState`**

In `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`, add a field near the other state fields in `_ProviderSettingsPanelState`:

```dart
String _selectedBrainTab = 'provider';
```

- [ ] **Step 4: Add a compact tab selector helper**

In `_ProviderSettingsPanelState`, add this method before `_buildProviderForm` or another nearby build helper:

```dart
Widget _buildBrainTabs() {
  return Padding(
    padding: const EdgeInsets.fromLTRB(22, 18, 22, 0),
    child: Row(
      children: [
        _BrainTabButton(
          label: 'Provider',
          selected: _selectedBrainTab == 'provider',
          onTap: () {
            setState(() {
              _selectedBrainTab = 'provider';
            });
          },
        ),
        const SizedBox(width: 8),
        _BrainTabButton(
          label: 'Agent Brains',
          selected: _selectedBrainTab == 'agent_brains',
          onTap: () {
            setState(() {
              _selectedBrainTab = 'agent_brains';
            });
          },
        ),
      ],
    ),
  );
}
```

- [ ] **Step 5: Add the `_BrainTabButton` widget**

Add this private widget class near other small private UI widgets in `provider_settings_panel.dart`:

```dart
class _BrainTabButton extends StatelessWidget {
  const _BrainTabButton({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final background =
        selected ? context.tcPalette.selectedFill : Colors.transparent;
    final borderColor =
        selected ? context.tcPalette.selectedBorder : tcLine.withValues(alpha: 0.5);
    final textColor = selected ? context.tcPalette.text : context.tcPalette.muted;
    return Material(
      color: background,
      borderRadius: BorderRadius.circular(999),
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: selected ? null : onTap,
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(999),
            border: Border.all(color: borderColor),
          ),
          child: Text(
            label,
            style: TextStyle(
              color: textColor,
              fontSize: 12,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ),
      ),
    );
  }
}
```

If `tcLine.withValues` formatting differs after `dart format`, keep the formatted output.

- [ ] **Step 6: Render the tab selector above the existing panel content**

Find the main expanded content in `_ProviderSettingsPanelState.build`. Insert `_buildBrainTabs()` before the scrollable/provider content so the page shows the tabs. The high-level structure should include:

```dart
Column(
  crossAxisAlignment: CrossAxisAlignment.stretch,
  children: [
    _buildBrainTabs(),
    Expanded(
      child: /* existing provider manager body */,
    ),
  ],
)
```

Preserve parse-error disabling, save button behavior, provider list, and provider detail layout.

- [ ] **Step 7: Run the source test and format**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/provider_settings_panel.dart test/widget_test.dart
flutter test test/widget_test.dart --plain-name "provider settings source defines Brain tabs"
```

Expected: format succeeds and the test PASSes.

- [ ] **Step 8: Commit Task 2**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat(ui): add brain page tabs"
```

Expected: commit succeeds.

---

### Task 3: Move Agent Brains into its own tab

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a failing source test for Agent Brains copy**

Add this test in `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
test('provider settings source reframes Agent Roles as Agent Brains', () {
  final source = io
      .File('lib/src/components/provider_settings_panel.dart')
      .readAsStringSync();

  expect(source, contains("'Agent Brains'"));
  expect(
    source,
    contains('Choose the default provider/model Brain for each team agent responsibility.'),
  );
  expect(source, isNot(contains("'Agent Roles'")));
  expect(source, isNot(contains('Assign ordered model fallbacks to worker responsibilities.')));
});
```

- [ ] **Step 2: Run the Agent Brains copy test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "provider settings source reframes Agent Roles as Agent Brains"
```

Expected: FAIL because the source still contains the old Agent Roles heading and description.

- [ ] **Step 3: Rename the section method for clarity**

In `provider_settings_panel.dart`, rename:

```dart
Widget _buildAgentRolesSection() {
```

to:

```dart
Widget _buildAgentBrainsSection() {
```

Then update every call site from `_buildAgentRolesSection()` to `_buildAgentBrainsSection()`.

- [ ] **Step 4: Update the section heading and description**

Inside the renamed `_buildAgentBrainsSection`, replace the heading and description with:

```dart
Text(
  'Agent Brains',
  style: TextStyle(
    color: context.tcPalette.text,
    fontSize: 13,
    fontWeight: tcAppFontWeight,
  ),
),
```

and:

```dart
Text(
  'Choose the default provider/model Brain for each team agent responsibility.',
  style: TextStyle(
    color: context.tcPalette.muted,
    fontSize: 11,
    height: 1.3,
  ),
),
```

Keep the same container, icon, row rendering, dropdown behavior, chips, and save behavior.

- [ ] **Step 5: Split tab content without changing draft/save logic**

In the main detail content where `_buildProviderForm(provider, providerSecret, models)`, `_buildAgentRolesSection()`, `_buildModelHeader`, `_buildModelTabs`, and `_buildModelList` currently render together, branch on `_selectedBrainTab`.

For the Provider tab, render the existing provider form and model controls without the agent brains section:

```dart
if (_selectedBrainTab == 'provider') ...[
  _buildProviderForm(provider, providerSecret, models),
  const SizedBox(height: 26),
  _buildModelHeader(models.length),
  const SizedBox(height: 10),
  _buildModelTabs(models.length),
  const SizedBox(height: 12),
  _buildModelList(models),
] else ...[
  _buildAgentBrainsSection(),
]
```

Use the actual local variable names already present in the build method. Do not duplicate provider/model state or create new save methods.

- [ ] **Step 6: Add an empty-model hint in Agent Brains**

At the top of `_buildAgentBrainsSection`, after the description and before the role rows, add this conditional text when `_models.isEmpty`:

```dart
if (_models.isEmpty) ...[
  const SizedBox(height: 12),
  Text(
    'Add or fetch models in the Provider tab before assigning Agent Brains.',
    style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
  ),
] else ...[
  const SizedBox(height: 12),
  for (final draft in _roleDrafts) ...[
    _buildAgentRoleRow(draft, disabled: disabled),
    if (draft != _roleDrafts.last) const SizedBox(height: 10),
  ],
],
```

Remove the unconditional role-row loop that this replaces.

- [ ] **Step 7: Run the Agent Brains source test and format**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/provider_settings_panel.dart test/widget_test.dart
flutter test test/widget_test.dart --plain-name "provider settings source reframes Agent Roles as Agent Brains"
```

Expected: format succeeds and the test PASSes.

- [ ] **Step 8: Commit Task 3**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat(ui): move agent brains into brain tab"
```

Expected: commit succeeds.

---

### Task 4: Add widget coverage for opening Brain and switching tabs

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Modify only if test failures reveal missing semantics: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`

- [ ] **Step 1: Add a failing widget test for opening Brain**

Add this test in `clients/flutter/tastecode_ui/test/widget_test.dart` near other `TasteCodeApp` widget tests:

```dart
testWidgets('Brain page opens from sidebar and shows Provider tab by default',
    (tester) async {
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1'),
  );

  await tester.tap(find.text('Brain').first);
  await pumpUiTick(tester);

  expect(find.text('Brain'), findsWidgets);
  expect(find.text('Provider'), findsWidgets);
  expect(find.text('Agent Brains'), findsWidgets);
  expect(find.text('Provider type'), findsOneWidget);
});
```

- [ ] **Step 2: Run the widget test and verify the current behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "Brain page opens from sidebar and shows Provider tab by default"
```

Expected before Tasks 1-3 are complete: FAIL because Brain navigation and tabs are missing. Expected after Tasks 1-3: PASS. If the test fails because `Provider type` text differs, inspect the provider form label and replace that assertion with a stable visible Provider-tab label from the current form.

- [ ] **Step 3: Add a widget test for switching to Agent Brains**

Add this test below the previous test:

```dart
testWidgets('Brain page switches to Agent Brains tab', (tester) async {
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1'),
  );

  await tester.tap(find.text('Brain').first);
  await pumpUiTick(tester);
  await tester.tap(find.text('Agent Brains').last);
  await pumpUiTick(tester);

  expect(
    find.text('Choose the default provider/model Brain for each team agent responsibility.'),
    findsOneWidget,
  );
  expect(
    find.text('Add or fetch models in the Provider tab before assigning Agent Brains.'),
    findsOneWidget,
  );
});
```

- [ ] **Step 4: Run the tab-switch widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "Brain page switches to Agent Brains tab"
```

Expected: PASS after Tasks 1-3. If it fails because multiple `Agent Brains` widgets are found and tapping `.last` is unstable, add a key to the tab button in `_BrainTabButton` call sites:

```dart
_BrainTabButton(
  key: const ValueKey('brain-tab-agent-brains'),
  label: 'Agent Brains',
  selected: _selectedBrainTab == 'agent_brains',
  onTap: () {
    setState(() {
      _selectedBrainTab = 'agent_brains';
    });
  },
),
```

and update the class constructor to accept `super.key`:

```dart
const _BrainTabButton({
  super.key,
  required this.label,
  required this.selected,
  required this.onTap,
});
```

Then tap `find.byKey(const ValueKey('brain-tab-agent-brains'))` in the test.

- [ ] **Step 5: Run both Brain widget tests together**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "Brain page"
```

Expected: both Brain page widget tests PASS.

- [ ] **Step 6: Commit Task 4**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test(ui): cover brain page tabs"
```

Expected: commit succeeds. If `provider_settings_panel.dart` did not need key changes, it should not be staged.

---

### Task 5: Verify save compatibility and final regressions

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Modify only if assertions reveal a behavior gap: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`

- [ ] **Step 1: Add a source test for existing routing persistence helpers**

Add this test in `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
test('provider settings keeps existing agentModelRouting persistence helpers', () {
  final source = io
      .File('lib/src/components/provider_settings_panel.dart')
      .readAsStringSync();

  expect(source, contains('_mergeAgentModelRouting'));
  expect(source, contains("merged['enabled'] = true"));
  expect(source, contains("merged['enabled'] = false"));
  expect(source, contains('responsibilities[draft.role] = values'));
});
```

This test protects the v1 design choice to keep saving through `agentModelRouting.responsibilities` rather than introducing a new `brain` schema.

- [ ] **Step 2: Run the routing persistence source test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "provider settings keeps existing agentModelRouting persistence helpers"
```

Expected: PASS because the implementation should continue using the existing helper.

- [ ] **Step 3: Search for stale user-facing Provider Manager and Agent Roles labels**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
rg -n "Provider Manager|Agent Roles|Assign ordered model fallbacks" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test
```

Expected: no matches for user-facing labels. Matches in internal method names such as `_buildProviderManagerPage`, callbacks such as `onOpenProviderManager`, or tests explaining old labels are acceptable only if they do not render user-facing text. If the search returns visible `Text('Provider Manager')`, `label: 'Provider Manager'`, `Text('Agent Roles')`, or the old description, replace them with Brain or Agent Brains copy.

- [ ] **Step 4: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: `widget_test.dart` PASSes.

- [ ] **Step 5: Run formatting and analyzer checks for the Flutter package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format --set-exit-if-changed lib/src/components/provider_settings_panel.dart lib/src/components/sidebar.dart lib/src/app/taste_code_home.dart test/widget_test.dart
flutter analyze
```

Expected: `dart format --set-exit-if-changed` exits 0 and `flutter analyze` exits 0. If format exits nonzero, run `dart format` on the listed files, inspect the diff, then rerun the check.

- [ ] **Step 6: Commit final verification test or fixes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test(ui): verify brain routing compatibility"
```

Expected: commit succeeds if Task 5 introduced a new test or fixes. If there are no changes after verification, skip this commit and record in the task notes that Task 5 produced no diff.

---

## Final Verification

- [ ] **Step 1: Confirm design doc still matches implementation scope**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
cat /Users/dev/autobytaste/taste-code/docs/AutoByTaste/specs/2026-05-21-brain-provider-manager-design.md
```

Expected: the implementation matches the spec: Brain sidebar label, Provider and Agent Brains tabs, existing `agentModelRouting` save behavior, and no new top-level `brain` schema.

- [ ] **Step 2: Run a final git diff review**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff --stat HEAD~5..HEAD -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
```

Expected: changes are limited to Brain UI labels, Brain tabs, Agent Brains tab placement/copy, and tests.

- [ ] **Step 3: Run final focused test command**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS.
