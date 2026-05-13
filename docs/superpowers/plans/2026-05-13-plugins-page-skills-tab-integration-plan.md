# Plugins page Skills tab integration plan

## Goal

When the user opens the existing Plugins page from the left sidebar and clicks the top-bar `Skills` tab, show the same fully functional skills manager that is currently available from the standalone Skills page. Keep the existing plugin marketplace `Plugins` tab behavior intact, and avoid duplicating the skills editor UI.

## Context and current architecture

- `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - Defines `_PluginMarketplacePage`, `_PluginMarketplaceTab`, plugin marketplace filters/search/detail UI, and a placeholder `_buildSkillsContent()` that currently renders `No skills found.`.
  - Also defines `SkillsManagerPage`, which already contains the complete skills list/editor/actions UI.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - `_buildSkillsPage()` wires `SkillsManagerPage` to `_skills`, `_selectedSkill`, `_skillsLoading`, `_skillsSaving`, `_skillsError`, and skill callbacks.
  - `_buildPluginsPage()` wires `_PluginMarketplacePage` only to plugin callbacks today.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Tracks standalone page visibility with `_pluginsPageVisible` and `_skillsPageVisible`.
  - Computes `showStandalonePage` and titles. The desired behavior should not require opening `_skillsPageVisible` when using the Plugins page tab.
- `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Has existing `SkillsManagerPage` unit/widget coverage and app-level helpers.
- `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`
  - Has plugin sidebar/panel-focused tests; can host a focused test for `_PluginMarketplacePage` because tests import `package:tastecode_ui/main.dart` and access exported/private-to-library symbols if the app uses part/library exports.

## Implementation steps

### 1. Extend `_PluginMarketplacePage` inputs for skills manager state/actions

Edit `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`.

Update `_PluginMarketplacePage` constructor to require the same state and callbacks used by `SkillsManagerPage`:

```dart
const _PluginMarketplacePage({
  required this.plugins,
  required this.skills,
  required this.selectedSkill,
  required this.skillsLoading,
  required this.skillsSaving,
  required this.skillsError,
  required this.onRefresh,
  required this.onSetEnabled,
  required this.onCreateMcpGuide,
  required this.onReturnToChat,
  required this.onRefreshSkills,
  required this.onSelectSkill,
  required this.onCreateSkill,
  required this.onSaveSkill,
  required this.onDeleteSkill,
  required this.onCopySkill,
  required this.onRunSkill,
  required this.onAddSkillToChat,
});
```

Add fields:

```dart
final List<SkillCatalogEntry> skills;
final SkillDetail? selectedSkill;
final bool skillsLoading;
final bool skillsSaving;
final String skillsError;
final Future<void> Function() onRefreshSkills;
final Future<void> Function(String id) onSelectSkill;
final Future<void> Function(String name, String source) onCreateSkill;
final Future<void> Function(String id, String markdown) onSaveSkill;
final Future<void> Function(String id) onDeleteSkill;
final Future<void> Function(String id, String source) onCopySkill;
final Future<void> Function(String id) onRunSkill;
final Future<void> Function(String id) onAddSkillToChat;
```

Use exact callback type signatures from `SkillsManagerPage` if they differ when editing. Do not change `SkillsManagerPage` callback contracts unless the compiler requires it.

### 2. Replace the placeholder `_buildSkillsContent()` with the real skills manager

In `_PluginMarketplacePageState`, replace:

```dart
Widget _buildSkillsContent({required bool compact}) { ... No skills found ... }
```

with a wrapper that embeds `SkillsManagerPage`:

```dart
Widget _buildSkillsContent({required bool compact}) {
  return SkillsManagerPage(
    skills: List.unmodifiable(widget.skills),
    selectedSkill: widget.selectedSkill,
    loading: widget.skillsLoading,
    saving: widget.skillsSaving,
    error: widget.skillsError,
    onRefresh: widget.onRefreshSkills,
    onSelectSkill: widget.onSelectSkill,
    onCreateSkill: widget.onCreateSkill,
    onSaveSkill: widget.onSaveSkill,
    onDeleteSkill: widget.onDeleteSkill,
    onCopySkill: widget.onCopySkill,
    onRunSkill: widget.onRunSkill,
    onAddSkillToChat: widget.onAddSkillToChat,
  );
}
```

If `SkillsManagerPage` already includes its own top padding/header that looks cramped inside `_PluginMarketplacePage`'s `SingleChildScrollView`, prefer making `_buildSkillsContent` return a lightweight `KeyedSubtree`/container around `SkillsManagerPage` and keep existing scroll behavior first. Only adjust padding after running widget tests or seeing layout overflow.

### 3. Ensure selecting the Skills tab loads skills

Still in `sidebar.dart`, update the Skills tab button in `_buildTopBar()`:

Current behavior:

```dart
onTap: () => setState(() {
  _tab = _PluginMarketplaceTab.skills;
  _selectedPluginId = '';
}),
```

Change to set the tab and trigger a skill refresh if needed:

```dart
onTap: () {
  setState(() {
    _tab = _PluginMarketplaceTab.skills;
    _selectedPluginId = '';
  });
  if (!widget.skillsLoading && widget.skills.isEmpty) {
    unawaited(widget.onRefreshSkills());
  }
},
```

Rationale: opening the Plugins page may not have loaded skills yet because the standalone Skills page normally owns that path. The Skills tab should hydrate itself without requiring the user to visit the standalone Skills page first.

### 4. Wire `_buildPluginsPage()` to existing skill state/actions

Edit `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`.

Update `_buildPluginsPage()` to pass the same values `_buildSkillsPage()` already passes:

```dart
return _PluginMarketplacePage(
  plugins: List.unmodifiable(_plugins),
  skills: List.unmodifiable(_skills),
  selectedSkill: _selectedSkill,
  skillsLoading: _skillsLoading,
  skillsSaving: _skillsSaving,
  skillsError: _skillsError,
  onRefresh: _loadPlugins,
  onSetEnabled: _setPluginEnabled,
  onCreateMcpGuide: _createPluginMcpGuide,
  onRefreshSkills: _loadSkills,
  onSelectSkill: _selectSkill,
  onCreateSkill: _createSkill,
  onSaveSkill: _saveSkill,
  onDeleteSkill: _deleteSkill,
  onCopySkill: _copySkill,
  onRunSkill: _runSkillInNewChat,
  onAddSkillToChat: _addSkillToCurrentChat,
  onReturnToChat: () { ... existing body ... },
);
```

Keep `_buildSkillsPage()` unchanged so the standalone Skills page continues working.

### 5. Review standalone-page title/shell behavior, but avoid unnecessary state changes

Inspect `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart` after wiring. The Plugins page Skills tab should still be part of `_pluginsPageVisible`, so the window title may remain `Plugins` rather than `Skills`; that is acceptable because the page's internal top tab indicates Skills. Do not add `_skillsPageVisible = true` for this path, because that would switch to the standalone Skills page and bypass the plugin marketplace top tabs.

No change expected in `taste_code_home_shell.dart`; it already treats all standalone pages as `showPluginsPage` for composer/right-panel hiding.

### 6. Add focused widget coverage

Prefer adding tests in `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart` because the behavior lives inside the plugin marketplace page.

Add a test like:

```dart
testWidgets('plugin marketplace Skills tab renders skills manager and actions', (tester) async {
  final plugin = _pluginFixture();
  var refreshed = false;
  var selected = '';

  await tester.pumpWidget(_panelHost(_PluginMarketplacePage(
    plugins: [plugin],
    skills: const [
      SkillCatalogEntry(
        id: 'project:api-reviewer',
        name: 'API Reviewer',
        slug: 'api-reviewer',
        description: 'Review APIs',
        source: 'project',
        format: 'skill',
        editable: true,
        readOnly: false,
      ),
    ],
    selectedSkill: const SkillDetail(
      id: 'project:api-reviewer',
      name: 'API Reviewer',
      slug: 'api-reviewer',
      description: 'Review APIs',
      source: 'project',
      format: 'skill',
      editable: true,
      readOnly: false,
      markdown: '# API Reviewer',
    ),
    skillsLoading: false,
    skillsSaving: false,
    skillsError: '',
    onRefresh: () async => [plugin],
    onSetEnabled: (_, __) async => [plugin],
    onCreateMcpGuide: (_) async => throw UnimplementedError(),
    onRefreshSkills: () async { refreshed = true; },
    onSelectSkill: (id) async { selected = id; },
    onCreateSkill: (_, __) async {},
    onSaveSkill: (_, __) async {},
    onDeleteSkill: (_) async {},
    onCopySkill: (_, __) async {},
    onRunSkill: (_) async {},
    onAddSkillToChat: (_) async {},
    onReturnToChat: () {},
  )));

  await tester.tap(find.text('Skills'));
  await tester.pumpAndSettle();

  expect(find.text('API Reviewer'), findsWidgets);
  expect(find.text('Project'), findsWidgets);
  expect(find.text('# API Reviewer'), findsOneWidget);
  expect(find.text('No skills found.'), findsNothing);
  expect(refreshed, isFalse);

  await tester.tap(find.text('API Reviewer').first);
  await tester.pump();
  expect(selected, 'project:api-reviewer');
});
```

Also add a loading/empty refresh test if quick:

```dart
testWidgets('plugin marketplace Skills tab refreshes skills when empty', (tester) async {
  var refreshCount = 0;
  await tester.pumpWidget(_panelHost(_PluginMarketplacePage(... skills: const [], selectedSkill: null, skillsLoading: false, onRefreshSkills: () async { refreshCount++; }, ...)));
  await tester.tap(find.text('Skills'));
  await tester.pump();
  expect(refreshCount, 1);
});
```

If `_PluginMarketplacePage` is not accessible from this test because of library privacy, either:

1. Move the test to an existing same-library test pattern if one exists, or
2. Exercise through `TasteCodeApp` in `widget_test.dart` with a fake `TasteCodeApi`, using existing helpers, or
3. Make a minimal public wrapper only if the project already exposes similar test seams. Do not expose private production widgets solely for tests unless that is already the style.

### 7. Run formatting and tests

From repository root:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/sidebar.dart lib/src/app/taste_code_home_adapters.dart test/plugin_sidebar_panel_test.dart
flutter test test/plugin_sidebar_panel_test.dart
flutter test test/widget_test.dart
```

If `widget_test.dart` is too broad/slow, run the specific test file first, then run the full `flutter test` only after the focused test passes.

### 8. Manual acceptance check

Launch the Flutter app if practical and verify:

1. Open the left sidebar.
2. Click the TasteCode UI Plugins entry.
3. Confirm the Plugins tab still shows the plugin marketplace.
4. Click the top `Skills` tab.
5. Confirm the skills manager appears with existing skills, selected skill detail, markdown editor/preview/actions.
6. Confirm Refresh/Create/Save/Copy/Run/Add-to-chat controls behave the same as the standalone Skills page.
7. Switch back to Plugins and confirm plugin search/filter/detail/toggle still work.

## Acceptance criteria

- Clicking `Skills` inside the Plugins page renders real skills from `_skills`, not the placeholder `No skills found.`.
- The Skills tab loads skills on first open if no skills are currently loaded.
- Existing skill manager actions are wired to the same callbacks as the standalone Skills page.
- Standalone Skills page behavior is unchanged.
- Existing Plugins tab behavior is unchanged.
- Focused Flutter widget tests pass.

## Risks and mitigations

- **Nested scroll/layout overflow**: `_PluginMarketplacePage` wraps content in `SingleChildScrollView`; `SkillsManagerPage` may have its own scroll assumptions. Start with direct embedding and use test failures/overflow logs to decide whether to wrap in a fixed-height `SizedBox` or refactor a reusable skills content widget.
- **Private widget test access**: `_PluginMarketplacePage` is private. If direct test access fails, switch to app-level testing through `TasteCodeApp` rather than making public API changes.
- **Callback signature drift**: Copy callback types from `SkillsManagerPage` exactly during implementation.
