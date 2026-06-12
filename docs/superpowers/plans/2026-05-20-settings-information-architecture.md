# Settings Information Architecture Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rework TasteCode UI settings into a compact two-column information architecture with left navigation and focused category content.

**Architecture:** Keep the existing `_SettingsDialog` state, callbacks, controllers, and save paths intact. Add local category-selection state plus focused rendering helpers in `sidebar_settings.dart`; update widget tests in `widget_test.dart` to verify navigation, category switching, Advanced JSON reachability, provider controls, and parse-error behavior.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode UI `part of '../tastecode_ui.dart'` component structure.

---

## File structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
  - Add `_SettingsCategory` enum and extension metadata.
  - Add selected-category state to `_SettingsDialogState`.
  - Replace the current all-in-one `_buildSettingsContent()` main section with scope controls plus responsive two-column category navigation/content.
  - Add focused category builders for Profile, Notifications, Security, Agents, Providers, Runtime, Remote Access, and Advanced.
  - Reuse existing provider, Tailscale, session persistence, advanced JSON, and save helpers.
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Update the existing settings test for the new IA.
  - Add category switching assertions.
  - Add parse-error coverage that verifies Advanced remains available.
- No new backend files are required.
- No settings API contract changes are required.

---

### Task 1: Add settings category model and local selected-category state

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Write the failing source-level test for category labels**

Add this test near the existing settings tests in `clients/flutter/tastecode_ui/test/widget_test.dart`:

```dart
test('settings source defines user-friendly IA categories', () {
  final source = io.File('lib/src/components/sidebar_settings.dart').readAsStringSync();

  expect(source, contains('enum _SettingsCategory'));
  for (final label in [
    'Profile',
    'Notifications',
    'Security',
    'Agents',
    'Providers',
    'Runtime',
    'Remote Access',
    'Advanced',
  ]) {
    expect(source, contains("'$label'"));
  }
});
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings source defines user-friendly IA categories"
```

Expected: FAIL because `enum _SettingsCategory` does not exist yet.

- [ ] **Step 3: Add `_SettingsCategory` and metadata**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`, place this code after `enum _SettingsDialogSection { all, tailscale }`:

```dart
enum _SettingsCategory {
  profile,
  notifications,
  security,
  agents,
  providers,
  runtime,
  remoteAccess,
  advanced,
}

extension _SettingsCategoryMetadata on _SettingsCategory {
  String get label {
    switch (this) {
      case _SettingsCategory.profile:
        return 'Profile';
      case _SettingsCategory.notifications:
        return 'Notifications';
      case _SettingsCategory.security:
        return 'Security';
      case _SettingsCategory.agents:
        return 'Agents';
      case _SettingsCategory.providers:
        return 'Providers';
      case _SettingsCategory.runtime:
        return 'Runtime';
      case _SettingsCategory.remoteAccess:
        return 'Remote Access';
      case _SettingsCategory.advanced:
        return 'Advanced';
    }
  }

  String get description {
    switch (this) {
      case _SettingsCategory.profile:
        return 'Workspace identity and scope.';
      case _SettingsCategory.notifications:
        return 'Small interface signals.';
      case _SettingsCategory.security:
        return 'Trust, privacy, and secrets.';
      case _SettingsCategory.agents:
        return 'Team agent defaults.';
      case _SettingsCategory.providers:
        return 'Model providers and keys.';
      case _SettingsCategory.runtime:
        return 'Monitor and sessions.';
      case _SettingsCategory.remoteAccess:
        return 'Tailnet access.';
      case _SettingsCategory.advanced:
        return 'Raw settings JSON.';
    }
  }

  IconData get icon {
    switch (this) {
      case _SettingsCategory.profile:
        return Icons.person_outline;
      case _SettingsCategory.notifications:
        return Icons.notifications_none_outlined;
      case _SettingsCategory.security:
        return Icons.verified_user_outlined;
      case _SettingsCategory.agents:
        return Icons.groups_2_outlined;
      case _SettingsCategory.providers:
        return Icons.hub_outlined;
      case _SettingsCategory.runtime:
        return Icons.monitor_heart_outlined;
      case _SettingsCategory.remoteAccess:
        return Icons.vpn_lock_outlined;
      case _SettingsCategory.advanced:
        return Icons.data_object_outlined;
    }
  }
}
```

- [ ] **Step 4: Add selected-category state**

In `_SettingsDialogState`, after `_settingsPaths`, add:

```dart
  _SettingsCategory _selectedCategory = _SettingsCategory.profile;
```

In `initState()`, after `_replaceSettingsForm(widget.settings);`, add:

```dart
    if (widget.initialSection == _SettingsDialogSection.tailscale) {
      _selectedCategory = _SettingsCategory.remoteAccess;
    }
```

- [ ] **Step 5: Run the category source test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings source defines user-friendly IA categories"
```

Expected: PASS.

- [ ] **Step 6: Commit Task 1**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add settings category model"
```

---

### Task 2: Build left navigation and two-column settings workspace

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Replace the existing settings-open test expectations**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, replace the body of `testWidgets('settings opens as a right sidebar tab', ...)` after opening Settings with these expectations:

```dart
    expect(find.byKey(const ValueKey('review-tab-close-Settings')),
        findsOneWidget);
    expect(find.text('TasteCode settings'), findsOneWidget);
    expect(find.byKey(const ValueKey('settings-category-nav')), findsOneWidget);
    expect(find.byKey(const ValueKey('settings-category-content')), findsOneWidget);
    for (final label in [
      'Profile',
      'Notifications',
      'Security',
      'Agents',
      'Providers',
      'Runtime',
      'Remote Access',
      'Advanced',
    ]) {
      expect(find.byKey(ValueKey('settings-nav-$label')), findsOneWidget);
    }
    expect(find.text('Profile'), findsWidgets);
    expect(find.text('Workspace identity and scope.'), findsOneWidget);
    expect(find.text('Team Agents'), findsNothing);
    expect(find.byType(AlertDialog), findsNothing);
```

- [ ] **Step 2: Run the settings-open test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings opens as a right sidebar tab"
```

Expected: FAIL because `settings-category-nav` and per-category keys do not exist yet.

- [ ] **Step 3: Add `_buildSettingsWorkspace()` and navigation helpers**

In `sidebar_settings.dart`, add these methods inside `_SettingsDialogState` before `_buildSettingsContent()`:

```dart
  Widget _buildSettingsWorkspace() {
    final categories = _settingsCategoriesForCurrentDialog();
    if (!categories.contains(_selectedCategory)) {
      _selectedCategory = categories.first;
    }
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 620;
        final nav = _buildSettingsNavigation(categories, compact: compact);
        final content = KeyedSubtree(
          key: const ValueKey('settings-category-content'),
          child: _buildSelectedSettingsCategory(),
        );
        if (compact) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              nav,
              const SizedBox(height: 12),
              Expanded(child: content),
            ],
          );
        }
        return Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SizedBox(width: 178, child: nav),
            const SizedBox(width: 14),
            Expanded(child: content),
          ],
        );
      },
    );
  }

  List<_SettingsCategory> _settingsCategoriesForCurrentDialog() {
    if (widget.initialSection == _SettingsDialogSection.tailscale) {
      return const [_SettingsCategory.remoteAccess];
    }
    return const [
      _SettingsCategory.profile,
      _SettingsCategory.notifications,
      _SettingsCategory.security,
      _SettingsCategory.agents,
      _SettingsCategory.providers,
      _SettingsCategory.runtime,
      _SettingsCategory.remoteAccess,
      _SettingsCategory.advanced,
    ];
  }

  Widget _buildSettingsNavigation(
    List<_SettingsCategory> categories, {
    required bool compact,
  }) {
    if (compact) {
      return SingleChildScrollView(
        key: const ValueKey('settings-category-nav'),
        scrollDirection: Axis.horizontal,
        child: Row(
          children: [
            for (final category in categories) ...[
              _SettingsCategoryButton(
                category: category,
                selected: category == _selectedCategory,
                compact: true,
                onTap: () => setState(() => _selectedCategory = category),
              ),
              const SizedBox(width: 6),
            ],
          ],
        ),
      );
    }
    return Container(
      key: const ValueKey('settings-category-nav'),
      padding: const EdgeInsets.all(8),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.25),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: tcLine.withValues(alpha: 0.55)),
      ),
      child: ListView(
        primary: false,
        children: [
          for (final category in categories) ...[
            _SettingsCategoryButton(
              category: category,
              selected: category == _selectedCategory,
              compact: false,
              onTap: () => setState(() => _selectedCategory = category),
            ),
            const SizedBox(height: 4),
          ],
        ],
      ),
    );
  }
```

- [ ] **Step 4: Add `_SettingsCategoryButton` widget**

In `sidebar_settings.dart`, after `_SettingsSection`, add:

```dart
class _SettingsCategoryButton extends StatelessWidget {
  const _SettingsCategoryButton({
    required this.category,
    required this.selected,
    required this.compact,
    required this.onTap,
  });

  final _SettingsCategory category;
  final bool selected;
  final bool compact;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final background = selected
        ? tcYellow.withValues(alpha: 0.14)
        : Colors.transparent;
    final borderColor = selected
        ? tcYellow.withValues(alpha: 0.45)
        : Colors.transparent;
    final foreground = selected ? context.tcPalette.text : context.tcPalette.muted;
    return Material(
      color: background,
      borderRadius: BorderRadius.circular(11),
      child: InkWell(
        key: ValueKey('settings-nav-${category.label}'),
        borderRadius: BorderRadius.circular(11),
        onTap: onTap,
        child: Container(
          padding: EdgeInsets.symmetric(
            horizontal: compact ? 10 : 9,
            vertical: compact ? 8 : 9,
          ),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(11),
            border: Border.all(color: borderColor),
          ),
          child: Row(
            mainAxisSize: compact ? MainAxisSize.min : MainAxisSize.max,
            children: [
              Icon(category.icon, size: 16, color: foreground),
              const SizedBox(width: 8),
              Text(
                category.label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: foreground,
                  fontSize: 12,
                  fontWeight: selected ? FontWeight.w700 : tcAppFontWeight,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
```

- [ ] **Step 5: Route `_buildSettingsContent()` through the workspace**

Replace the full body of `_buildSettingsContent()` with:

```dart
  Widget _buildSettingsContent() {
    return _buildSettingsWorkspace();
  }
```

Keep `_buildTailscaleOnlySettingsContent()` in the file for reuse during later tasks.

- [ ] **Step 6: Add temporary selected-category content builder**

Add this method inside `_SettingsDialogState`:

```dart
  Widget _buildSelectedSettingsCategory() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _SettingsCategoryHeader(category: _selectedCategory),
        const SizedBox(height: 12),
        Expanded(
          child: Center(
            child: Text(
              _selectedCategory.description,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ),
        ),
      ],
    );
  }
```

Add this widget after `_SettingsCategoryButton`:

```dart
class _SettingsCategoryHeader extends StatelessWidget {
  const _SettingsCategoryHeader({required this.category});

  final _SettingsCategory category;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          category.label,
          style: TextStyle(
            color: context.tcPalette.text,
            fontSize: 16,
            fontWeight: FontWeight.w700,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          category.description,
          style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
        ),
      ],
    );
  }
}
```

- [ ] **Step 7: Run the settings-open test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings opens as a right sidebar tab"
```

Expected: PASS.

- [ ] **Step 8: Commit Task 2**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add settings two column navigation"
```

---

### Task 3: Add Profile, Notifications, and Security category content

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a category-switching widget test**

Add this test after `settings opens as a right sidebar tab`:

```dart
testWidgets('settings profile notifications and security sections switch content',
    (tester) async {
  tester.view.physicalSize = const Size(1600, 2800);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
  );
  await pumpUiTick(tester);
  await pumpUiTick(tester);

  await tester.tap(find.text('Settings').first);
  await pumpUiTick(tester);

  expect(find.text('Settings scope'), findsOneWidget);
  expect(find.text('Settings path'), findsOneWidget);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Notifications')));
  await pumpUiTick(tester);
  expect(find.text('Status updates'), findsOneWidget);
  expect(find.text('Provider controls'), findsOneWidget);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Security')));
  await pumpUiTick(tester);
  expect(find.text('Permission mode'), findsOneWidget);
  expect(find.text('Cloud use'), findsOneWidget);
  expect(find.text('Secrets'), findsOneWidget);
});
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings profile notifications and security sections switch content"
```

Expected: FAIL because the category-specific content does not exist yet.

- [ ] **Step 3: Add compact display helpers**

In `sidebar_settings.dart`, add these methods inside `_SettingsDialogState`:

```dart
  Widget _settingsDisplayRow(String label, String value, {IconData? icon}) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
      decoration: BoxDecoration(
        color: const Color(0xff181818),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0xff2a2a2d)),
      ),
      child: Row(
        children: [
          if (icon != null) ...[
            Icon(icon, size: 16, color: context.tcPalette.muted),
            const SizedBox(width: 8),
          ],
          Expanded(
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: context.tcPalette.text, fontSize: 12),
            ),
          ),
          const SizedBox(width: 10),
          Flexible(
            child: Text(
              value.trim().isEmpty ? 'Not set' : value.trim(),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              textAlign: TextAlign.right,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ),
        ],
      ),
    );
  }

  Widget _settingsSwitchRow({
    required String label,
    required String description,
    required bool value,
    required ValueChanged<bool>? onChanged,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(10, 6, 6, 6),
      decoration: BoxDecoration(
        color: const Color(0xff181818),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0xff2a2a2d)),
      ),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(label,
                    style: TextStyle(
                        color: context.tcPalette.text, fontSize: 12)),
                const SizedBox(height: 2),
                Text(description,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                        color: context.tcPalette.muted, fontSize: 11)),
              ],
            ),
          ),
          Switch(
            value: value,
            activeThumbColor: tcYellow,
            onChanged: onChanged,
          ),
        ],
      ),
    );
  }
```

- [ ] **Step 4: Add Profile, Notifications, and Security builders**

Add these methods inside `_SettingsDialogState`:

```dart
  Widget _buildProfileSettings() {
    final path = _settingsPath;
    return ListView(
      primary: false,
      children: [
        _settingsDisplayRow('Settings scope',
            _settingsScope == _settingsScopeUser ? 'User' : 'Project',
            icon: Icons.account_tree_outlined),
        _settingsDisplayRow('Settings path', path, icon: Icons.folder_outlined),
        _settingsDisplayRow('Permission', widget.permissionMode,
            icon: Icons.lock_outline),
      ],
    );
  }

  Widget _buildNotificationSettings() {
    return ListView(
      primary: false,
      children: [
        _settingsSwitchRow(
          label: 'Status updates',
          description: 'Show compact runtime status.',
          value: true,
          onChanged: null,
        ),
        _settingsSwitchRow(
          label: 'Provider controls',
          description: 'Show provider and model below chat.',
          value: _showProviderAndModel,
          onChanged: _saving
              ? null
              : (value) {
                  setState(() => _showProviderAndModel = value);
                  widget.onShowProviderAndModelChanged(value);
                },
        ),
      ],
    );
  }

  Widget _buildSecuritySettings() {
    final secretMap =
        widget.settings?.workspace.secrets ?? const <String, SettingsSecretState>{};
    final configuredSecrets =
        secretMap.values.where((secret) => secret.configured).length;
    return ListView(
      primary: false,
      children: [
        _settingsDisplayRow('Permission mode', widget.permissionMode,
            icon: Icons.verified_user_outlined),
        _settingsDisplayRow('Cloud use', _teamPrivacy,
            icon: Icons.cloud_outlined),
        _settingsDisplayRow('Secrets', '$configuredSecrets configured',
            icon: Icons.key_outlined),
      ],
    );
  }
```

- [ ] **Step 5: Route selected categories to the new builders**

Replace `_buildSelectedSettingsCategory()` with:

```dart
  Widget _buildSelectedSettingsCategory() {
    Widget body;
    switch (_selectedCategory) {
      case _SettingsCategory.profile:
        body = _buildProfileSettings();
        break;
      case _SettingsCategory.notifications:
        body = _buildNotificationSettings();
        break;
      case _SettingsCategory.security:
        body = _buildSecuritySettings();
        break;
      case _SettingsCategory.agents:
      case _SettingsCategory.providers:
      case _SettingsCategory.runtime:
      case _SettingsCategory.remoteAccess:
      case _SettingsCategory.advanced:
        body = Center(
          child: Text(
            _selectedCategory.description,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
          ),
        );
        break;
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _SettingsCategoryHeader(category: _selectedCategory),
        const SizedBox(height: 12),
        Expanded(child: body),
      ],
    );
  }
```

- [ ] **Step 6: Run the new category content test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings profile notifications and security sections switch content"
```

Expected: PASS.

- [ ] **Step 7: Commit Task 3**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add beginner settings sections"
```

---

### Task 4: Split existing structured settings into Agents, Providers, Runtime, Remote Access, and Advanced

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add widget test for Agents, Providers, Runtime, Remote Access, and Advanced switching**

Add this test after the beginner-section test:

```dart
testWidgets('settings technical sections remain reachable through navigation',
    (tester) async {
  tester.view.physicalSize = const Size(1600, 2800);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
  );
  await pumpUiTick(tester);
  await pumpUiTick(tester);

  await tester.tap(find.text('Settings').first);
  await pumpUiTick(tester);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Agents')));
  await pumpUiTick(tester);
  expect(find.text('Lane count'), findsOneWidget);
  expect(find.text('Isolate workspace'), findsOneWidget);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Providers')));
  await pumpUiTick(tester);
  expect(find.text('API Key'), findsOneWidget);
  expect(find.text('Model List'), findsOneWidget);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Runtime')));
  await pumpUiTick(tester);
  expect(find.text('Monitor'), findsOneWidget);
  expect(find.text('Session persistence'), findsOneWidget);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Remote Access')));
  await pumpUiTick(tester);
  expect(find.text('Tailscale'), findsWidgets);
  expect(find.text('Devices and Users'), findsOneWidget);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Advanced')));
  await pumpUiTick(tester);
  expect(find.text('Advanced JSON'), findsOneWidget);
  expect(find.text('Add setting'), findsOneWidget);
});
```

- [ ] **Step 2: Run the new technical-section test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings technical sections remain reachable through navigation"
```

Expected: FAIL because technical section content is still placeholder text.

- [ ] **Step 3: Replace `_buildStructuredSettingsSections()` with category-specific helpers**

Keep `_buildStructuredSettingsSections()` only if other code still calls it. Add these helpers inside `_SettingsDialogState`:

```dart
  bool get _structuredSettingsDisabled =>
      (widget.settings?.parseError.trim() ?? '').isNotEmpty;

  Widget _buildAgentsSettings() {
    return ListView(
      primary: false,
      children: [
        _settingsTextField('Lane count', _teamLaneCountController,
            keyboardType: TextInputType.number),
        _settingsSwitchRow(
          label: 'Isolate workspace',
          description: 'Give each lane its own workspace.',
          value: _teamIsolateWorkspace,
          onChanged: _saving || _structuredSettingsDisabled
              ? null
              : (value) => setState(() {
                    _teamIsolateWorkspace = value;
                    _structuredDirty = true;
                  }),
        ),
        DropdownButtonFormField<String>(
          dropdownColor: context.tcPalette.surface,
          initialValue: _teamPrivacy,
          decoration: InputDecoration(
            labelText: 'Privacy',
            labelStyle: TextStyle(color: context.tcPalette.muted),
          ),
          items: const [
            DropdownMenuItem(value: 'local_only', child: Text('local_only')),
            DropdownMenuItem(value: 'allow_cloud', child: Text('allow_cloud')),
            DropdownMenuItem(
                value: 'cloud_preferred', child: Text('cloud_preferred')),
          ],
          onChanged: _saving || _structuredSettingsDisabled
              ? null
              : (value) {
                  if (value == null) return;
                  setState(() {
                    _teamPrivacy = value;
                    _structuredDirty = true;
                  });
                },
        ),
        const SizedBox(height: 8),
        _settingsTextField('Timeout seconds', _teamTimeoutController,
            keyboardType: TextInputType.number),
        _settingsTextField('Default provider', _teamProviderController),
        _settingsTextField('Default model', _teamModelController),
        _settingsTextField('Default base URL', _teamBaseUrlController),
        _settingsTextField('Default responsibility', _teamResponsibilityController),
        _settingsTextField('Default complexity', _teamComplexityController),
        const SizedBox(height: 8),
        _buildStructuredSaveButton(),
      ],
    );
  }

  Widget _buildProvidersSettings() {
    final settings = widget.settings;
    final secretMap =
        settings?.workspace.secrets ?? const <String, SettingsSecretState>{};
    return ListView(
      primary: false,
      children: [
        _ProviderSettingsPanel(
          settings:
              settings?.workspace.settings ?? WorkspaceSettingsBody.defaults(),
          secrets: secretMap,
          saving: _saving,
          disabled: _structuredSettingsDisabled,
          onSave: _saveProviderSettings,
        ),
      ],
    );
  }

  Widget _buildRuntimeSettings() {
    final secretMap =
        widget.settings?.workspace.secrets ?? const <String, SettingsSecretState>{};
    final monitorSecrets = secretMap.entries
        .where((entry) => entry.key.startsWith('monitor.'))
        .toList();
    return ListView(
      primary: false,
      children: [
        _SettingsSection(
          title: 'Monitor',
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _settingsSwitchRow(
                label: 'Enabled',
                description: 'Send runtime snapshots.',
                value: _monitorEnabled,
                onChanged: _saving || _structuredSettingsDisabled
                    ? null
                    : (value) => setState(() {
                          _monitorEnabled = value;
                          _structuredDirty = true;
                        }),
              ),
              _settingsTextField('Coordinator URL', _monitorCoordinatorController),
              _settingsTextField('Runtime ID', _monitorRuntimeIdController),
              _settingsTextField('Runtime name', _monitorNameController),
              _settingsTextField('Snapshot interval ms',
                  _monitorSnapshotIntervalController,
                  keyboardType: TextInputType.number),
              _settingsTextField('Queue size', _monitorQueueSizeController,
                  keyboardType: TextInputType.number),
              if (monitorSecrets.isNotEmpty) ...[
                const SizedBox(height: 8),
                for (final entry in monitorSecrets) _settingsSecretRow(entry),
              ],
              const SizedBox(height: 8),
              _buildStructuredSaveButton(),
            ],
          ),
        ),
        _buildSessionPersistenceSettingsSection(),
      ],
    );
  }

  Widget _buildRemoteAccessSettings() {
    final secretMap =
        widget.settings?.workspace.secrets ?? const <String, SettingsSecretState>{};
    final tailscaleSecrets = secretMap.entries
        .where((entry) => entry.key.startsWith('tailscale.'))
        .toList();
    return ListView(
      primary: false,
      children: [
        _buildTailscaleOverviewCard(
          structuredDisabled: _structuredSettingsDisabled,
          secrets: tailscaleSecrets,
        ),
        const SizedBox(height: 10),
        _buildTailnetStatusPanel(
            structuredDisabled: _structuredSettingsDisabled),
        const SizedBox(height: 12),
        _buildTailnetInventoryPanel(
            structuredDisabled: _structuredSettingsDisabled),
        const SizedBox(height: 12),
        _buildTailnetPolicyPanel(
            structuredDisabled: _structuredSettingsDisabled),
        const SizedBox(height: 12),
        _buildTailscaleAdvancedSettingsSection(
          secrets: tailscaleSecrets,
          structuredDisabled: _structuredSettingsDisabled,
        ),
      ],
    );
  }

  Widget _buildAdvancedSettings() {
    return ListView(
      primary: false,
      children: [
        Text(
          'Advanced JSON',
          style: TextStyle(
            color: context.tcPalette.text,
            fontSize: 13,
            fontWeight: tcAppFontWeight,
          ),
        ),
        const SizedBox(height: 8),
        for (final entry in _settingsForm.entries)
          _buildSettingsValue(
            entry.key,
            entry.value,
            [entry.key],
            depth: 0,
            removable: false,
          ),
        const SizedBox(height: 4),
        Align(
          alignment: Alignment.centerLeft,
          child: TextButton.icon(
            onPressed:
                _saving ? null : () => _showAddObjectFieldDialog(const []),
            icon: const Icon(Icons.add, size: 15),
            label: const Text('Add setting'),
            style: TextButton.styleFrom(foregroundColor: tcBlue),
          ),
        ),
      ],
    );
  }

  Widget _buildStructuredSaveButton() {
    return Align(
      alignment: Alignment.centerLeft,
      child: FilledButton.icon(
        onPressed: _saving || _structuredSettingsDisabled
            ? null
            : _saveStructuredSettings,
        icon: const Icon(Icons.save_outlined, size: 16),
        label: Text(_saving ? 'Saving…' : 'Save changes'),
      ),
    );
  }
```

- [ ] **Step 4: Update `_buildSelectedSettingsCategory()` routing for technical sections**

In `_buildSelectedSettingsCategory()`, replace the placeholder grouped cases with these cases:

```dart
      case _SettingsCategory.agents:
        body = _buildAgentsSettings();
        break;
      case _SettingsCategory.providers:
        body = _buildProvidersSettings();
        break;
      case _SettingsCategory.runtime:
        body = _buildRuntimeSettings();
        break;
      case _SettingsCategory.remoteAccess:
        body = _buildRemoteAccessSettings();
        break;
      case _SettingsCategory.advanced:
        body = _buildAdvancedSettings();
        break;
```

- [ ] **Step 5: Remove stale all-in-one section rendering from the active path**

If `_buildStructuredSettingsSections()` is now unused, delete that method. If deleting it creates compile errors because a helper was nested in the deleted range, restore only the helpers that are still called by the new category builders.

- [ ] **Step 6: Run the technical-section test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings technical sections remain reachable through navigation"
```

Expected: PASS.

- [ ] **Step 7: Run the Tailnet status test and adjust navigation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings renders Tailnet status and inventory refresh"
```

Expected after implementation: PASS. If it fails because the test assumes remote-access content is visible immediately, update the test after opening settings to tap Remote Access before refreshing:

```dart
    await tester.tap(find.byKey(const ValueKey('settings-nav-Remote Access')));
    await pumpUiTick(tester);
```

- [ ] **Step 8: Commit Task 4**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: split settings into navigable sections"
```

---

### Task 5: Preserve parse-error behavior and Advanced JSON access

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a parse-error client fixture**

Near the existing test HTTP client fixtures in `widget_test.dart`, add:

```dart
class _ParseErrorSettingsClient extends http.BaseClient {
  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final path = request.url.path;
    if (path == '/api/settings' && request.method == 'GET') {
      return _jsonResponse({
        'settingsPath': '/tmp/tastecode/settings.json',
        'userSettingsPath': '/tmp/tastecode/user-settings.json',
        'projectSettingsPath': '/tmp/tastecode/project-settings.json',
        'permissionMode': 'workspace-write',
        'parseError': 'unexpected token',
        'settings': {
          'teamAgent': {
            'laneCount': 2,
            'isolateWorkspace': true,
            'privacy': 'allow_cloud',
            'timeoutSeconds': 900,
          },
        },
        'secrets': {},
      });
    }
    return _jsonResponse({});
  }
}
```

If `_jsonResponse` is not in scope or has a different signature, use the existing helper used by `_TailnetSettingsClient` and `_ProviderManagerSettingsClient` in this file.

- [ ] **Step 2: Add the parse-error widget test**

Add this test after the technical-section test:

```dart
testWidgets('settings parse errors disable structured sections but keep advanced reachable',
    (tester) async {
  tester.view.physicalSize = const Size(1600, 2800);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    TasteCodeApp(
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: _ParseErrorSettingsClient(),
      ),
    ),
  );
  await pumpUiTick(tester);
  await pumpUiTick(tester);

  await tester.tap(find.text('Settings').first);
  await pumpUiTick(tester);
  await tester.tap(find.byTooltip('Reload settings').last);
  await pumpUiTick(tester);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Agents')));
  await pumpUiTick(tester);
  expect(find.textContaining('Settings JSON parse error'), findsOneWidget);
  final saveButton = tester.widget<FilledButton>(
    find.widgetWithText(FilledButton, 'Save changes'),
  );
  expect(saveButton.onPressed, isNull);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Advanced')));
  await pumpUiTick(tester);
  expect(find.text('Advanced JSON'), findsOneWidget);
  expect(find.text('Add setting'), findsOneWidget);
});
```

- [ ] **Step 3: Run the parse-error test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings parse errors disable structured sections but keep advanced reachable"
```

Expected: FAIL until parse-error message is surfaced inside selected structured sections.

- [ ] **Step 4: Add a concise parse-error banner helper**

In `sidebar_settings.dart`, add this helper inside `_SettingsDialogState`:

```dart
  Widget _buildStructuredParseErrorBanner() {
    final parseError = widget.settings?.parseError.trim() ?? '';
    if (parseError.isEmpty) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: _SettingsInlineMessage(
        icon: Icons.error_outline,
        text: 'Settings JSON parse error: $parseError',
        color: tcRed,
      ),
    );
  }
```

- [ ] **Step 5: Add the parse-error banner to structured category builders**

At the start of the `children` list in `_buildAgentsSettings()`, `_buildProvidersSettings()`, `_buildRuntimeSettings()`, and `_buildRemoteAccessSettings()`, add:

```dart
        _buildStructuredParseErrorBanner(),
```

Do not add this banner to `_buildAdvancedSettings()` because Advanced remains the place to fix raw JSON.

- [ ] **Step 6: Run the parse-error test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings parse errors disable structured sections but keep advanced reachable"
```

Expected: PASS.

- [ ] **Step 7: Commit Task 5**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "fix: keep advanced settings available on parse errors"
```

---

### Task 6: Final verification, cleanup, and focused polish

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Run Dart format**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/sidebar_settings.dart test/widget_test.dart
```

Expected: formatter updates files or reports formatted files.

- [ ] **Step 2: Run focused widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings"
```

Expected: all settings-related tests pass.

- [ ] **Step 3: Run provider regression test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "provider manager saves compact context window in model payload"
```

Expected: PASS, confirming provider save behavior remains intact.

- [ ] **Step 4: Run Tailnet regression test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings renders Tailnet status and inventory refresh"
```

Expected: PASS, confirming remote-access behavior remains intact.

- [ ] **Step 5: Run static analysis for the package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new analyzer errors from `sidebar_settings.dart` or `widget_test.dart`.

- [ ] **Step 6: Inspect for long stale labels from the old all-in-one layout**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
grep -n "Changes apply after restarting\|Team Agents.*LLM Providers\|Monitor / Runtime" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart || true
```

Expected: no active old all-in-one meta-pill block remains. Existing labels inside tests or documentation are acceptable only if they refer to legacy expectations being removed.

- [ ] **Step 7: Commit final cleanup**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: verify settings information architecture"
```

- [ ] **Step 8: Summarize implementation results**

Prepare a final note with:

```markdown
Implemented settings IA redesign.

Verification:
- flutter test test/widget_test.dart --plain-name "settings"
- flutter test test/widget_test.dart --plain-name "provider manager saves compact context window in model payload"
- flutter test test/widget_test.dart --plain-name "settings renders Tailnet status and inventory refresh"
- flutter analyze
```

---

## Self-review

**Spec coverage:**
- Two-column layout: Task 2.
- Left navigation categories: Tasks 1 and 2.
- Profile, Notifications, Security as real sections: Task 3.
- Agents, Providers, Runtime, Remote Access, Advanced: Task 4.
- Existing save paths preserved: Tasks 4 and 6 regression tests.
- Advanced reachable during parse errors: Task 5.
- Compact labels, switches, inline rows, status rows: Tasks 3 and 4.

**Placeholder scan:** This plan contains no placeholder markers or unspecified implementation steps.

**Type consistency:** `_SettingsCategory`, `_selectedCategory`, `_buildSettingsNavigation`, `_buildSelectedSettingsCategory`, and category builders are named consistently across tasks.
