# Plugins Skills Tab Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move skills management into the existing Plugins page Skills tab and remove the separate left-sidebar Skills entry.

**Architecture:** `_TasteCodeHomeState` keeps owning skill data and handlers. `_buildPluginsPage()` passes skill state/actions into `_PluginMarketplacePage`, which renders plugin content on the Plugins tab and a plugin-styled skill list/detail workflow on the Skills tab. Standalone skills-page navigation is removed after the combined manager is wired.

**Tech Stack:** Flutter/Dart, existing `tastecode_ui` widgets in `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`, existing runtime models in `runtime_models.dart`, Flutter widget tests in `clients/flutter/tastecode_ui/test/widget_test.dart`.

---

## File Structure

- Modify `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - Remove `onOpenSkills` from `_ProjectSidebar` and remove the sidebar Skills action.
  - Expand `_PluginMarketplacePage` constructor to accept skill state and callbacks.
  - Replace `_buildSkillsContent()` placeholder with plugin-styled skill list/detail content.
  - Add small private helpers/widgets near existing plugin marketplace helpers: source filter enum, skill card, skill detail/editor section, confirmation dialog.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Remove `_skillsPageVisible` if no references remain.
  - Remove standalone skills title/page routing from `build()`.
  - Make `_openPluginsPage()` also kick off `_loadSkills()` so Skills tab has data.
  - Remove `_openSkillsPage()` if no references remain.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - Stop passing `onOpenSkills` into `_ProjectSidebar`.
  - Remove `_buildSkillsPage()` if no references remain.
  - Pass skill state/actions to `_PluginMarketplacePage` from `_buildPluginsPage()`.
- Modify `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Update navigation tests so the left sidebar exposes Plugins but not standalone Skills.
  - Add a widget test that opens Plugins → Skills and sees actual skills from the runtime client.
  - Add a direct `_PluginMarketplacePage` or app-level widget test for skill selection and actions when practical.

---

### Task 1: Remove standalone sidebar Skills entry and route plumbing

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Write the failing sidebar navigation assertion**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, update the existing `plugins opens in the main conversation surface` test so it also proves there is no standalone sidebar Skills entry before opening Plugins. Add this assertion immediately after the second `await pumpUiTick(tester);` and before tapping `Plugins`:

```dart
    expect(find.text('Plugins'), findsWidgets);
    expect(find.text('Skills'), findsNothing);
```

Keep the existing plugin-page expectations unchanged:

```dart
    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.text('Make TasteCode work your way'), findsOneWidget);
    expect(find.text('Search plugins'), findsOneWidget);
    expect(find.text('Try in chat'), findsOneWidget);
    expect(find.byType(AlertDialog), findsNothing);
```

- [ ] **Step 2: Run the test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'plugins opens in the main conversation surface'
```

Expected: FAIL because the current left sidebar still renders a `Skills` action.

- [ ] **Step 3: Remove Skills action from `_ProjectSidebar`**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`, remove the `onOpenSkills` constructor parameter and field from `_ProjectSidebar`. The constructor should keep `onOpenPlugins` but no longer mention `onOpenSkills`:

```dart
  const _ProjectSidebar({
    required this.projects,
    required this.historyByWorkspace,
    required this.expandedProjectPaths,
    required this.historyLoadingWorkspaces,
    required this.searchController,
    required this.searchFocusNode,
    required this.searchQuery,
    required this.onSearchChanged,
    required this.onNewChat,
    required this.onAddProject,
    required this.onOpenProject,
    required this.onRevealProject,
    required this.onCloseProject,
    required this.onToggleProjectHistory,
    required this.onOpenHistory,
    required this.onArchiveHistory,
    required this.onArchiveAllHistory,
    required this.onOpenSettings,
    required this.onOpenProviderManager,
    required this.onOpenPlugins,
    required this.onRefresh,
    required this.settings,
  });
```

Remove this field:

```dart
  final VoidCallback onOpenSkills;
```

Then find the app-management action list where `Plugins`, `Skills`, `Settings`, and `Provider Manager` are rendered. Delete only the `Skills` `_SidebarActionButton` block. Preserve the `Plugins` block and all other actions. The remaining plugin action should look like this:

```dart
          _SidebarActionButton(
            icon: Icons.extension_outlined,
            label: 'Plugins',
            onTap: onOpenPlugins,
          ),
```

- [ ] **Step 4: Remove sidebar adapter callback**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`, remove this argument from `_buildProjectSidebarContent()`:

```dart
      onOpenSkills: _openSkillsPage,
```

Keep:

```dart
      onOpenPlugins: _openPluginsPage,
```

- [ ] **Step 5: Remove standalone skills page visibility from shell routing**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, delete the field:

```dart
  bool _skillsPageVisible = false;
```

In `build()`, remove `showSkillsPage` and make standalone-page routing depend only on Plugins and Provider Manager:

```dart
    final showPluginsPage = _pluginsPageVisible;
    final showProviderManagerPage = _providerManagerPageVisible;
    final showStandalonePage = showPluginsPage || showProviderManagerPage;
```

Update the shell title expression to remove the Skills title branch:

```dart
        title: showProviderManagerPage
            ? 'Provider Manager'
            : showPluginsPage
                ? 'Plugins'
                : _activeChatTitle,
```

Find the central body/page selection expression and remove the Skills branch so it selects provider manager, then plugins, then normal chat. The desired shape is:

```dart
        body: showProviderManagerPage
            ? _buildProviderManagerPage()
            : showPluginsPage
                ? _buildPluginsPage()
                : _buildConversationPage(
                    showNewChatLanding: showNewChatLanding,
                    mobileLayout: mobileLayout,
                  ),
```

If the existing body expression uses different formatting, preserve behavior while deleting only the `showSkillsPage ? _buildSkillsPage()` route.

- [ ] **Step 6: Remove `_openSkillsPage()` or make analyzer prove no reference remains**

Search:

```bash
cd /Users/dev/autobytaste/taste-code
rg "_openSkillsPage|_skillsPageVisible|_buildSkillsPage|onOpenSkills" clients/flutter/tastecode_ui/lib
```

Delete `_openSkillsPage()` from the file where it is defined if the only remaining hit is its definition. If `_openSkillsPage()` currently looks like this, remove the whole method:

```dart
  void _openSkillsPage() {
    _setHomeState(() {
      _skillsPageVisible = true;
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _status = 'ready';
    });
    unawaited(_loadSkills());
  }
```

- [ ] **Step 7: Run the focused test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'plugins opens in the main conversation surface'
```

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/sidebar.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "refactor: route skills through plugins page"
```

---

### Task 2: Wire skill state/actions into `_PluginMarketplacePage`

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a failing app-level Skills tab test**

Add this test near the existing plugin page tests in `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
  testWidgets('plugins page Skills tab renders real skills', (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(
        api: TasteCodeApi(
          baseUrl: 'http://runtime.test',
          client: _PluginSkillsClient(),
        ),
      ),
    );
    await pumpUiTick(tester);

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    await tester.tap(find.text('Skills').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.text('Search skills'), findsOneWidget);
    expect(find.text('API Reviewer'), findsWidgets);
    expect(find.text('writing-plans'), findsWidgets);
    expect(find.text('No skills found.'), findsNothing);
  });
```

Add a minimal fake client class at the bottom of the test file next to the existing fake clients:

```dart
class _PluginSkillsClient extends http.BaseClient {
  final List<String> requestedPaths = [];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    requestedPaths.add(request.url.path);
    if (request.url.path == '/api/plugins') {
      return _jsonResponse({
        'plugins': [
          {
            'id': 'voice',
            'name': 'Voice',
            'version': '1.0.0',
            'description': 'Create narration workflows.',
            'kind': 'builtin',
            'enabled': true,
            'state': 'ready',
            'lastError': '',
            'toolCount': 2,
            'root': '/tmp/plugins/voice',
            'mcp': {},
            'ui': {},
          },
        ],
      });
    }
    if (request.url.path == '/api/skills') {
      return _jsonResponse({
        'skills': [
          {
            'id': 'project:api-reviewer',
            'name': 'API Reviewer',
            'slug': 'api-reviewer',
            'description': 'Review APIs',
            'source': 'project',
            'origin': '.tastecode',
            'format': 'skill',
            'path': '/tmp/.tastecode/skills/api-reviewer/SKILL.md',
            'editable': true,
            'readOnly': false,
          },
          {
            'id': 'bundled:writing-plans',
            'name': 'writing-plans',
            'slug': 'writing-plans',
            'description': 'Create implementation plans',
            'source': 'bundled',
            'origin': 'assets',
            'format': 'skill',
            'path': '/tmp/assets/skills/writing-plans/SKILL.md',
            'editable': false,
            'readOnly': true,
          },
        ],
      });
    }
    if (request.url.path == '/api/skills/project%3Aapi-reviewer' ||
        request.url.path == '/api/skills/project:api-reviewer') {
      return _jsonResponse({
        'skill': {
          'id': 'project:api-reviewer',
          'name': 'API Reviewer',
          'slug': 'api-reviewer',
          'description': 'Review APIs',
          'source': 'project',
          'origin': '.tastecode',
          'format': 'skill',
          'path': '/tmp/.tastecode/skills/api-reviewer/SKILL.md',
          'editable': true,
          'readOnly': false,
          'markdown': '# API Reviewer\nCheck APIs.',
        },
      });
    }
    return _jsonResponse({});
  }
}
```

If `widget_test.dart` uses a helper with a different name than `_jsonResponse`, use the existing helper already used by `_PluginMarketClient` and keep the response bodies identical.

- [ ] **Step 2: Run the new test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'plugins page Skills tab renders real skills'
```

Expected: FAIL because the Skills tab still shows the hardcoded empty state.

- [ ] **Step 3: Expand `_PluginMarketplacePage` constructor**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`, update `_PluginMarketplacePage` to accept the same skill state and callbacks currently passed into `SkillsManagerPage`:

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
    required this.onRefreshSkills,
    required this.onSelectSkill,
    required this.onCreateSkill,
    required this.onSaveSkill,
    required this.onDeleteSkill,
    required this.onCopySkill,
    required this.onRunSkill,
    required this.onAddSkillToChat,
    required this.onReturnToChat,
  });

  final List<PluginSummaryItem> plugins;
  final List<SkillCatalogEntry> skills;
  final SkillDetail? selectedSkill;
  final bool skillsLoading;
  final bool skillsSaving;
  final String skillsError;
  final Future<List<PluginSummaryItem>> Function() onRefresh;
  final Future<List<PluginSummaryItem>> Function(String id, bool enabled)
      onSetEnabled;
  final Future<PluginMcpGuideResult> Function(PluginMcpGuideRequest request)
      onCreateMcpGuide;
  final Future<void> Function() onRefreshSkills;
  final Future<void> Function(String id) onSelectSkill;
  final Future<void> Function(String name, String description) onCreateSkill;
  final Future<void> Function(String id, String markdown) onSaveSkill;
  final Future<void> Function(String id) onDeleteSkill;
  final Future<void> Function(String id, String target) onCopySkill;
  final Future<void> Function(SkillCatalogEntry skill) onRunSkill;
  final Future<void> Function(SkillCatalogEntry skill) onAddSkillToChat;
  final VoidCallback onReturnToChat;
```

- [ ] **Step 4: Pass skill props from `_buildPluginsPage()`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`, update `_buildPluginsPage()`:

```dart
  Widget _buildPluginsPage() {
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
      onReturnToChat: () {
        _setHomeState(() {
          _pluginsPageVisible = false;
          _providerManagerPageVisible = false;
          _status = _busy ? 'running' : 'ready';
        });
        _focusNode.requestFocus();
      },
    );
  }
```

- [ ] **Step 5: Trigger skill load when opening Plugins**

Find `_openPluginsPage()` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart` or its part file. Update it to load both plugins and skills while keeping plugin page selected:

```dart
  void _openPluginsPage() {
    _setHomeState(() {
      _pluginsPageVisible = true;
      _providerManagerPageVisible = false;
      _status = 'ready';
    });
    unawaited(_loadPlugins());
    unawaited(_loadSkills());
  }
```

If `_openPluginsPage()` already calls `_loadPlugins()` conditionally, preserve the existing plugin behavior and add `unawaited(_loadSkills());` next to it.

- [ ] **Step 6: Replace placeholder Skills tab with a simple real list**

In `_buildSkillsContent({required bool compact})`, replace the hardcoded `No skills found.` content with an initial real list implementation:

```dart
  Widget _buildSkillsContent({required bool compact}) {
    final query = _searchController.text.trim().toLowerCase();
    final skills = widget.skills.where((skill) {
      if (query.isEmpty) {
        return true;
      }
      final haystack = [
        skill.name,
        skill.slug,
        skill.description,
        skill.sourceLabel,
        skill.path,
      ].join(' ').toLowerCase();
      return haystack.contains(query);
    }).toList()
      ..sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase()));

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(
          child: Text(
            'Make TasteCode work your way',
            textAlign: TextAlign.center,
            style: TextStyle(
              color: tcText,
              fontSize: compact ? 16 : 18,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
              height: 1.08,
            ),
          ),
        ),
        SizedBox(height: compact ? 16 : 22),
        _buildSkillsSearch(compact: compact),
        if (widget.skillsError.trim().isNotEmpty) ...[
          const SizedBox(height: 14),
          _PluginErrorBanner(message: widget.skillsError),
        ],
        if (widget.skillsLoading && widget.skills.isEmpty) ...[
          const SizedBox(height: 28),
          const Center(
            child: SizedBox(
              width: 26,
              height: 26,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          ),
        ] else if (skills.isEmpty) ...[
          const SizedBox(height: 22),
          const _PluginEmptyState(label: 'No skills found.'),
        ] else ...[
          const SizedBox(height: 18),
          Wrap(
            spacing: 12,
            runSpacing: 12,
            children: [
              for (final skill in skills)
                _SkillMarketplaceCard(
                  skill: skill,
                  compact: compact,
                  saving: widget.skillsSaving,
                  onOpen: () => unawaited(widget.onSelectSkill(skill.id)),
                  onRun: () => unawaited(widget.onRunSkill(skill)),
                  onAddToChat: () => unawaited(widget.onAddSkillToChat(skill)),
                ),
            ],
          ),
        ],
      ],
    );
  }
```

Add `_buildSkillsSearch()` next to `_buildSearchAndFilters()`:

```dart
  Widget _buildSkillsSearch({required bool compact}) {
    return SizedBox(
      height: 34,
      child: TextField(
        controller: _searchController,
        style: const TextStyle(color: tcText, fontSize: 13),
        cursorColor: tcText,
        decoration: InputDecoration(
          hintText: 'Search skills',
          hintStyle: const TextStyle(color: Color(0xff8f8f8f)),
          prefixIcon: const Icon(
            Icons.search,
            color: Color(0xff9a9a9a),
            size: 17,
          ),
          filled: true,
          fillColor: tcSurface,
          contentPadding: const EdgeInsets.symmetric(vertical: 0),
          border: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: tcLine),
          ),
          enabledBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: tcLine),
          ),
          focusedBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: tcMuted),
          ),
        ),
      ),
    );
  }
```

Add `_SkillMarketplaceCard` near the plugin marketplace private widgets:

```dart
class _SkillMarketplaceCard extends StatelessWidget {
  const _SkillMarketplaceCard({
    required this.skill,
    required this.compact,
    required this.saving,
    required this.onOpen,
    required this.onRun,
    required this.onAddToChat,
  });

  final SkillCatalogEntry skill;
  final bool compact;
  final bool saving;
  final VoidCallback onOpen;
  final VoidCallback onRun;
  final VoidCallback onAddToChat;

  @override
  Widget build(BuildContext context) {
    final width = compact ? double.infinity : 292.0;
    final mutability = skill.editable && !skill.readOnly ? 'Editable' : 'Read-only';
    return SizedBox(
      width: width,
      child: InkWell(
        onTap: onOpen,
        borderRadius: BorderRadius.circular(16),
        child: Container(
          padding: const EdgeInsets.all(16),
          decoration: BoxDecoration(
            color: tcSurface,
            borderRadius: BorderRadius.circular(16),
            border: Border.all(color: tcLine),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Row(
                children: [
                  const Icon(Icons.psychology_alt_outlined,
                      size: 18, color: tcMuted),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      skill.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: tcText,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Text(
                skill.description.trim().isEmpty
                    ? 'Reusable workflow instructions for TasteCode chats.'
                    : skill.description,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: tcMuted, fontSize: 12, height: 1.3),
              ),
              const SizedBox(height: 12),
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: [
                  _PluginInfoChip(label: skill.sourceLabel),
                  _PluginInfoChip(label: mutability),
                ],
              ),
              const SizedBox(height: 14),
              Row(
                children: [
                  Expanded(
                    child: OutlinedButton(
                      onPressed: saving ? null : onRun,
                      child: const Text('Run'),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: OutlinedButton(
                      onPressed: saving ? null : onAddToChat,
                      child: const Text('Add'),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
```

- [ ] **Step 7: Run the new Skills tab test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'plugins page Skills tab renders real skills'
```

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/sidebar.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: show skills in plugins page tab"
```

---

### Task 3: Add plugin-styled skill detail, editor, save/copy/delete/create actions

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a failing detail/action test**

Extend `_PluginSkillsClient` so it records skill action calls and responds to skill detail/save/copy/delete/create endpoints using the existing API paths already used by `TasteCodeApi`. Inspect existing `TasteCodeApi` method paths if needed with:

```bash
cd /Users/dev/autobytaste/taste-code
rg "fetchSkills|fetchSkill|saveSkill|deleteSkill|copySkill|createSkill" clients/flutter/tastecode_ui/lib/src -n
```

Then add this widget test near `plugins page Skills tab renders real skills`:

```dart
  testWidgets('plugins page Skills tab opens skill detail and saves markdown',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1200);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final client = _PluginSkillsClient();
    await tester.pumpWidget(
      TasteCodeApp(
        api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
      ),
    );
    await pumpUiTick(tester);

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await tester.tap(find.text('Skills').first);
    await pumpUiTick(tester);
    await tester.tap(find.text('API Reviewer').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.text('Back to Skills'), findsOneWidget);
    expect(find.text('Markdown'), findsOneWidget);
    expect(find.text('# API Reviewer\nCheck APIs.'), findsOneWidget);

    await tester.enterText(
      find.byKey(const ValueKey('skill-marketplace-editor')),
      '# API Reviewer\nCheck REST endpoints.',
    );
    await tester.tap(find.widgetWithText(ElevatedButton, 'Save'));
    await pumpUiTick(tester);

    expect(client.savedMarkdown, contains('Check REST endpoints.'));
  });
```

- [ ] **Step 2: Run the detail test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'plugins page Skills tab opens skill detail and saves markdown'
```

Expected: FAIL because selecting a card currently only loads detail but the tab still renders the list.

- [ ] **Step 3: Add local selected-skill UI state and editor controller**

In `_PluginMarketplacePageState`, add these fields:

```dart
  final _skillEditorController = TextEditingController();
  String _selectedSkillId = '';
  String _editorSkillId = '';
```

Update `dispose()`:

```dart
    _skillEditorController.dispose();
```

Add helper methods:

```dart
  SkillCatalogEntry? _selectedSkillEntry() {
    final id = _selectedSkillId.trim();
    if (id.isEmpty) {
      return null;
    }
    for (final skill in widget.skills) {
      if (skill.id == id) {
        return skill;
      }
    }
    return null;
  }

  void _syncSkillEditor() {
    final detail = widget.selectedSkill;
    if (detail == null) {
      return;
    }
    if (detail.id == _editorSkillId) {
      return;
    }
    _editorSkillId = detail.id;
    _skillEditorController.text = detail.markdown;
  }
```

At the start of `build()`, after existing plugin variables, call:

```dart
    _syncSkillEditor();
    final selectedSkillEntry = _selectedSkillEntry();
```

Update the content selection so Skills tab renders detail when a skill is selected:

```dart
                final content = _tab == _PluginMarketplaceTab.plugins &&
                        selectedPlugin != null
                    ? _buildPluginDetailContent(
                        plugin: selectedPlugin,
                        compact: compact,
                      )
                    : _tab == _PluginMarketplaceTab.plugins
                        ? _buildPluginsContent(
                            context: context,
                            compact: compact,
                            visiblePlugins: visiblePlugins,
                            loading: loading,
                          )
                        : selectedSkillEntry != null
                            ? _buildSkillDetailContent(
                                skill: selectedSkillEntry,
                                compact: compact,
                              )
                            : _buildSkillsContent(compact: compact);
```

- [ ] **Step 4: Open cards into selected skill detail**

In `_buildSkillsContent()`, replace card `onOpen` with:

```dart
                  onOpen: () {
                    setState(() => _selectedSkillId = skill.id);
                    unawaited(widget.onSelectSkill(skill.id));
                  },
```

Update Skills tab button tap in `_buildTopBar()` to clear plugin selection but not force-clear a selected skill unless switching away from Skills:

```dart
            onTap: () => setState(() {
              _tab = _PluginMarketplaceTab.skills;
              _selectedPluginId = '';
            }),
```

Update Plugins tab button tap to clear selected skill:

```dart
            onTap: () => setState(() {
              _tab = _PluginMarketplaceTab.plugins;
              _selectedSkillId = '';
            }),
```

- [ ] **Step 5: Add skill detail content**

Add this method inside `_PluginMarketplacePageState`:

```dart
  Widget _buildSkillDetailContent({
    required SkillCatalogEntry skill,
    required bool compact,
  }) {
    final detail = widget.selectedSkill?.id == skill.id ? widget.selectedSkill : null;
    final editable = skill.editable && !skill.readOnly;
    final saving = widget.skillsSaving;
    final markdownReady = detail != null;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Align(
          alignment: Alignment.centerLeft,
          child: TextButton.icon(
            onPressed: () => setState(() => _selectedSkillId = ''),
            icon: const Icon(Icons.arrow_back, size: 16),
            label: const Text('Back to Skills'),
          ),
        ),
        const SizedBox(height: 10),
        Container(
          padding: EdgeInsets.all(compact ? 16 : 22),
          decoration: BoxDecoration(
            color: tcSurface,
            borderRadius: BorderRadius.circular(18),
            border: Border.all(color: tcLine),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const Icon(Icons.psychology_alt_outlined,
                      color: tcMuted, size: 24),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          skill.name,
                          style: TextStyle(
                            color: tcText,
                            fontSize: compact ? 18 : 22,
                            fontWeight: FontWeight.w800,
                          ),
                        ),
                        if (skill.description.trim().isNotEmpty) ...[
                          const SizedBox(height: 6),
                          Text(
                            skill.description,
                            style: const TextStyle(
                              color: tcMuted,
                              fontSize: 13,
                              height: 1.35,
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 14),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  _PluginInfoChip(label: skill.sourceLabel),
                  _PluginInfoChip(label: editable ? 'Editable' : 'Read-only'),
                  if (skill.path.trim().isNotEmpty)
                    _PluginInfoChip(label: skill.path),
                ],
              ),
              const SizedBox(height: 18),
              Wrap(
                spacing: 10,
                runSpacing: 10,
                children: [
                  ElevatedButton.icon(
                    onPressed: saving ? null : () => unawaited(widget.onRunSkill(skill)),
                    icon: const Icon(Icons.play_arrow, size: 16),
                    label: const Text('Run'),
                  ),
                  OutlinedButton.icon(
                    onPressed: saving
                        ? null
                        : () => unawaited(widget.onAddSkillToChat(skill)),
                    icon: const Icon(Icons.add_comment_outlined, size: 16),
                    label: const Text('Add to chat'),
                  ),
                  OutlinedButton.icon(
                    onPressed: saving
                        ? null
                        : () => unawaited(widget.onCopySkill(skill.id, 'project')),
                    icon: const Icon(Icons.copy_outlined, size: 16),
                    label: Text(editable ? 'Copy' : 'Copy to project'),
                  ),
                  if (editable)
                    OutlinedButton.icon(
                      onPressed: saving
                          ? null
                          : () => unawaited(_confirmDeleteSkill(skill)),
                      icon: const Icon(Icons.delete_outline, size: 16),
                      label: const Text('Delete'),
                    ),
                ],
              ),
            ],
          ),
        ),
        if (widget.skillsError.trim().isNotEmpty) ...[
          const SizedBox(height: 14),
          _PluginErrorBanner(message: widget.skillsError),
        ],
        const SizedBox(height: 16),
        Container(
          padding: EdgeInsets.all(compact ? 14 : 18),
          decoration: BoxDecoration(
            color: tcSurface,
            borderRadius: BorderRadius.circular(16),
            border: Border.all(color: tcLine),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  const Expanded(
                    child: Text(
                      'Markdown',
                      style: TextStyle(
                        color: tcText,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  if (editable)
                    ElevatedButton(
                      onPressed: saving || !markdownReady
                          ? null
                          : () => unawaited(widget.onSaveSkill(
                                skill.id,
                                _skillEditorController.text,
                              )),
                      child: Text(saving ? 'Saving' : 'Save'),
                    ),
                ],
              ),
              const SizedBox(height: 12),
              TextField(
                key: const ValueKey('skill-marketplace-editor'),
                controller: _skillEditorController,
                enabled: editable && markdownReady,
                minLines: compact ? 12 : 18,
                maxLines: 32,
                style: const TextStyle(
                  color: tcText,
                  fontFamily: 'monospace',
                  fontSize: 13,
                  height: 1.35,
                ),
                decoration: InputDecoration(
                  hintText: markdownReady ? 'Skill markdown' : 'Loading skill...',
                  filled: true,
                  fillColor: tcConversationBackground,
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(12),
                    borderSide: const BorderSide(color: tcLine),
                  ),
                  enabledBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(12),
                    borderSide: const BorderSide(color: tcLine),
                  ),
                  disabledBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(12),
                    borderSide: const BorderSide(color: tcLine),
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
```

- [ ] **Step 6: Add delete confirmation helper**

Add this method inside `_PluginMarketplacePageState`:

```dart
  Future<void> _confirmDeleteSkill(SkillCatalogEntry skill) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: tcSurface,
        title: Text('Delete ${skill.name}?'),
        content: const Text('This removes the editable project skill.'),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('Cancel'),
          ),
          ElevatedButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: const Text('Delete'),
          ),
        ],
      ),
    );
    if (confirmed == true) {
      await widget.onDeleteSkill(skill.id);
      if (mounted) {
        setState(() => _selectedSkillId = '');
      }
    }
  }
```

- [ ] **Step 7: Add create button to Skills list**

At the top of `_buildSkillsContent()`, below `_buildSkillsSearch`, add a row with refresh and create actions:

```dart
        const SizedBox(height: 12),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          alignment: WrapAlignment.end,
          children: [
            OutlinedButton.icon(
              onPressed: widget.skillsLoading
                  ? null
                  : () => unawaited(widget.onRefreshSkills()),
              icon: const Icon(Icons.refresh, size: 16),
              label: const Text('Refresh'),
            ),
            ElevatedButton.icon(
              onPressed: widget.skillsSaving ? null : () => unawaited(_createSkillDialog()),
              icon: const Icon(Icons.add, size: 16),
              label: const Text('Create skill'),
            ),
          ],
        ),
```

Add `_createSkillDialog()`:

```dart
  Future<void> _createSkillDialog() async {
    final nameController = TextEditingController();
    final descriptionController = TextEditingController();
    try {
      final result = await showDialog<({String name, String description})>(
        context: context,
        builder: (context) => AlertDialog(
          backgroundColor: tcSurface,
          title: const Text('Create skill'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(
                controller: nameController,
                decoration: const InputDecoration(labelText: 'Name'),
              ),
              TextField(
                controller: descriptionController,
                decoration: const InputDecoration(labelText: 'Description'),
              ),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(context).pop(),
              child: const Text('Cancel'),
            ),
            ElevatedButton(
              onPressed: () {
                final name = nameController.text.trim();
                if (name.isEmpty) {
                  return;
                }
                Navigator.of(context).pop((
                  name: name,
                  description: descriptionController.text.trim(),
                ));
              },
              child: const Text('Create'),
            ),
          ],
        ),
      );
      if (result != null) {
        await widget.onCreateSkill(result.name, result.description);
      }
    } finally {
      nameController.dispose();
      descriptionController.dispose();
    }
  }
```

- [ ] **Step 8: Run the detail test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'plugins page Skills tab opens skill detail and saves markdown'
```

Expected: PASS.

- [ ] **Step 9: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/sidebar.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add skill detail editor to plugins tab"
```

---

### Task 4: Add source/read-only filters and clean up old standalone skills builder

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add failing filter test**

Add this test near the Skills tab tests:

```dart
  testWidgets('plugins page Skills tab filters by source and search',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(
        api: TasteCodeApi(
          baseUrl: 'http://runtime.test',
          client: _PluginSkillsClient(),
        ),
      ),
    );
    await pumpUiTick(tester);

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await tester.tap(find.text('Skills').first);
    await pumpUiTick(tester);

    await tester.tap(find.text('All sources').first);
    await pumpUiTick(tester);
    await tester.tap(find.text('Bundled').last);
    await pumpUiTick(tester);

    expect(find.text('writing-plans'), findsWidgets);
    expect(find.text('API Reviewer'), findsNothing);

    await tester.enterText(find.byType(TextField).first, 'api');
    await pumpUiTick(tester);

    expect(find.text('No skills found.'), findsOneWidget);
  });
```

- [ ] **Step 2: Run filter test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'plugins page Skills tab filters by source and search'
```

Expected: FAIL because no source filter exists yet.

- [ ] **Step 3: Add skill source filter enum/state**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`, add near plugin filter enums:

```dart
enum _SkillSourceFilter {
  all,
  project,
  user,
  bundled,
  plugin,
}
```

In `_PluginMarketplacePageState`, add:

```dart
  _SkillSourceFilter _skillSource = _SkillSourceFilter.all;
```

Add label/matching helpers inside `_PluginMarketplacePageState`:

```dart
  String _skillSourceLabel(_SkillSourceFilter source) {
    return switch (source) {
      _SkillSourceFilter.all => 'All sources',
      _SkillSourceFilter.project => 'Project',
      _SkillSourceFilter.user => 'User',
      _SkillSourceFilter.bundled => 'Bundled',
      _SkillSourceFilter.plugin => 'Plugin',
    };
  }

  bool _matchesSkillSource(SkillCatalogEntry skill) {
    final source = skill.source.trim().toLowerCase();
    return switch (_skillSource) {
      _SkillSourceFilter.all => true,
      _SkillSourceFilter.project => source == 'project',
      _SkillSourceFilter.user => source == 'user',
      _SkillSourceFilter.bundled => source == 'bundled',
      _SkillSourceFilter.plugin => source == 'plugin',
    };
  }
```

- [ ] **Step 4: Apply filter in `_buildSkillsContent()`**

Update the `widget.skills.where` predicate:

```dart
    final skills = widget.skills.where((skill) {
      if (!_matchesSkillSource(skill)) {
        return false;
      }
      if (query.isEmpty) {
        return true;
      }
      final haystack = [
        skill.name,
        skill.slug,
        skill.description,
        skill.sourceLabel,
        skill.path,
      ].join(' ').toLowerCase();
      return haystack.contains(query);
    }).toList()
      ..sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase()));
```

- [ ] **Step 5: Render source filter pill**

Update `_buildSkillsSearch()` to return a row like plugin search and filters. Replace the simple `SizedBox` body with:

```dart
  Widget _buildSkillsSearch({required bool compact}) {
    final searchField = SizedBox(
      height: 34,
      child: TextField(
        controller: _searchController,
        style: const TextStyle(color: tcText, fontSize: 13),
        cursorColor: tcText,
        decoration: InputDecoration(
          hintText: 'Search skills',
          hintStyle: const TextStyle(color: Color(0xff8f8f8f)),
          prefixIcon: const Icon(
            Icons.search,
            color: Color(0xff9a9a9a),
            size: 17,
          ),
          filled: true,
          fillColor: tcSurface,
          contentPadding: const EdgeInsets.symmetric(vertical: 0),
          border: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: tcLine),
          ),
          enabledBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: tcLine),
          ),
          focusedBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: tcMuted),
          ),
        ),
      ),
    );
    final filters = PopupMenuButton<_SkillSourceFilter>(
      tooltip: 'Filter skills',
      color: const Color(0xff242424),
      initialValue: _skillSource,
      onSelected: (value) => setState(() => _skillSource = value),
      itemBuilder: (context) => const [
        PopupMenuItem(value: _SkillSourceFilter.all, child: Text('All sources')),
        PopupMenuItem(value: _SkillSourceFilter.project, child: Text('Project')),
        PopupMenuItem(value: _SkillSourceFilter.user, child: Text('User')),
        PopupMenuItem(value: _SkillSourceFilter.bundled, child: Text('Bundled')),
        PopupMenuItem(value: _SkillSourceFilter.plugin, child: Text('Plugin')),
      ],
      child: _PluginFilterPill(label: _skillSourceLabel(_skillSource)),
    );
    if (compact) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          searchField,
          const SizedBox(height: 10),
          Align(alignment: Alignment.centerLeft, child: filters),
        ],
      );
    }
    return Row(
      children: [
        Expanded(child: searchField),
        const SizedBox(width: 12),
        filters,
      ],
    );
  }
```

- [ ] **Step 6: Delete unused `_buildSkillsPage()`**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`, remove the `_buildSkillsPage()` method entirely if `rg "_buildSkillsPage" clients/flutter/tastecode_ui/lib` shows only its definition. The removed method currently starts with:

```dart
  Widget _buildSkillsPage() {
    return SkillsManagerPage(
```

Remove the whole method through its closing brace.

Leave `SkillsManagerPage` itself in `components/skills_manager_page.dart` until a separate cleanup proves no external test/import still uses it.

- [ ] **Step 7: Run filter test and old SkillsManagerPage test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'plugins page Skills tab filters by source and search'
flutter test test/widget_test.dart --plain-name 'SkillsManagerPage filters and selects skills'
```

Expected: both PASS. Keeping the old `SkillsManagerPage` test passing confirms the reusable widget was not broken by cleanup.

- [ ] **Step 8: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/sidebar.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: filter skills in plugins manager"
```

---

### Task 5: Full validation and polish

**Files:**
- Modify as needed from analyzer/test failures:
  - `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Run static analysis**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS with no analyzer errors. If analyzer reports unused code from the removed standalone Skills route, delete the unused method/field/import and rerun the command.

- [ ] **Step 2: Run focused widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'plugins opens in the main conversation surface'
flutter test test/widget_test.dart --plain-name 'plugins page Skills tab renders real skills'
flutter test test/widget_test.dart --plain-name 'plugins page Skills tab opens skill detail and saves markdown'
flutter test test/widget_test.dart --plain-name 'plugins page Skills tab filters by source and search'
flutter test test/widget_test.dart --plain-name 'plugin row opens marketplace detail page'
flutter test test/widget_test.dart --plain-name 'SkillsManagerPage filters and selects skills'
```

Expected: all PASS.

- [ ] **Step 3: Run broader widget suite if focused tests pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart
```

Expected: PASS. If unrelated long-running runtime-offline tests are flaky, record the exact failure and rerun the focused tests plus `flutter analyze` before committing.

- [ ] **Step 4: Manual verification checklist**

Launch the app in the normal dev flow and verify:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter run -d macos
```

Check:

- Left sidebar shows `Plugins` and does not show a standalone `Skills` item.
- Clicking `Plugins` opens the Plugins page with the Plugins tab selected.
- Clicking top-tab `Skills` shows actual skills when the API returns skills.
- Skills search uses placeholder `Search skills` and filters visible cards.
- Source filter `Bundled` hides project skills.
- Selecting `API Reviewer` opens a detail page with `Back to Skills`, `Markdown`, `Run`, `Add to chat`, `Copy`, `Delete`, and `Save` for editable skills.
- Selecting `writing-plans` shows read-only status and does not enable save/delete.
- Plugin tab still shows `Search plugins`, featured plugins, detail page sections, and `Try in chat` return behavior.

- [ ] **Step 5: Final cleanup search**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
rg "_skillsPageVisible|_openSkillsPage|_buildSkillsPage|onOpenSkills|No skills found\." clients/flutter/tastecode_ui/lib clients/flutter/tastecode_ui/test
```

Expected:

- No hits for `_skillsPageVisible`, `_openSkillsPage`, `_buildSkillsPage`, or `onOpenSkills`.
- `No skills found.` may remain only as the actual empty/filter-empty label in `sidebar.dart` and test assertions for empty-filter behavior.

- [ ] **Step 6: Final commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/sidebar.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: validate plugins skills tab integration"
```

---

## Self-Review

**Spec coverage:**
- Remove standalone sidebar Skills item: Task 1.
- Plugins as single entry point: Task 1 and Task 2.
- Replace empty Skills tab with real skill manager: Task 2.
- Preserve refresh/create/select/edit/save/delete/copy/run/add-to-chat: Task 2 wires callbacks; Task 3 renders actions and editor; Task 4 keeps filtering independent.
- Plugin-manager visual language: Task 2 card list/search; Task 3 detail cards/editor; Task 4 filter pill.
- Keep plugin and skill operations independent: Task 2 passes separate busy/loading state; Task 3 disables skill controls only from `skillsSaving`.
- Error/loading/empty states: Task 2 and Task 3.
- Cleanup standalone route: Task 1 and Task 4.
- Testing/manual validation: Task 5.

**Placeholder scan:** No `TBD`, unspecified “add tests”, or “implement later” placeholders remain. Every code-changing step names a file and includes the intended code shape or exact deletion target.

**Type consistency:** The plan consistently uses existing model types `PluginSummaryItem`, `PluginMcpGuideResult`, `PluginMcpGuideRequest`, `SkillCatalogEntry`, and `SkillDetail`, and existing callback names from `_buildSkillsPage()`.
