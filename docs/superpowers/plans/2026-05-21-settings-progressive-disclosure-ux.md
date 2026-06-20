# Settings Progressive Disclosure UX Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rework the TasteCode settings tab so every category has a bold scannable summary, common controls first, category-level Advanced disclosures, and inline saving for safe toggles/dropdowns.

**Architecture:** Keep `_SettingsDialog`, `_SettingsCategory`, and existing persistence callbacks in `sidebar_settings.dart`. Add small reusable presentation helpers, route safe common controls through a structured inline-save helper, and move technical/risky controls into collapsed Advanced disclosures while preserving raw JSON, provider, Tailscale, and parse-error recovery paths.

**Tech Stack:** Flutter/Dart, `flutter_test`, existing TasteCode UI `part of '../tastecode_ui.dart'` component structure.

---

## File structure

- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
  - Add reusable settings presentation helpers: `_SettingsCategoryHero`, `_SettingsSummaryGrid`, `_SettingsSummaryTile`, `_SettingsControlCard`, `_SettingsAdvancedDisclosure`, `_SettingsInlineSaveIndicator`.
  - Add inline-save state and helper methods in `_SettingsDialogState`.
  - Remove the embedded header `_SettingsCompactSaveButton` from the right-sidebar settings tab.
  - Refactor category builders so each follows: hero, parse-error/inline error, summary, common controls, Advanced disclosure.
  - Keep existing provider panel, raw JSON editor, Tailscale forms, and session persistence actions reachable.
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Update current settings tests for new hero/summary/Advanced structure.
  - Add tests for collapsed Advanced disclosures and inline-save feedback.
  - Preserve parse-error reachability coverage.
- No backend files are required.
- No settings API contract changes are required.

---

### Task 1: Add reusable settings presentation helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add a failing source-level test for the new helper boundaries**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, add this test after `settings source defines user-friendly IA categories`:

```dart
test('settings source defines progressive disclosure helper widgets', () {
  final source =
      io.File('lib/src/components/sidebar_settings.dart').readAsStringSync();

  for (final symbol in [
    'class _SettingsCategoryHero',
    'class _SettingsSummaryGrid',
    'class _SettingsSummaryTile',
    'class _SettingsControlCard',
    'class _SettingsAdvancedDisclosure',
    'class _SettingsInlineSaveIndicator',
  ]) {
    expect(source, contains(symbol));
  }
});
```

- [ ] **Step 2: Run the helper-boundary test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings source defines progressive disclosure helper widgets"
```

Expected: FAIL because the helper widget classes do not exist yet.

- [ ] **Step 3: Add helper widgets near the existing settings helper widgets**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`, place the following code after `_SettingsCategoryHeader`. Leave `_SettingsCategoryHeader` in place for now; it will become unused after later tasks.

```dart
enum _SettingsInlineSaveState { idle, saving, saved, error }

class _SettingsCategoryHero extends StatelessWidget {
  const _SettingsCategoryHero({
    required this.category,
    this.statusText,
    this.statusState = _SettingsInlineSaveState.idle,
  });

  final _SettingsCategory category;
  final String? statusText;
  final _SettingsInlineSaveState statusState;

  @override
  Widget build(BuildContext context) {
    return Container(
      key: ValueKey('settings-hero-${category.label}'),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.elevatedPanel,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: context.tcPalette.line.withValues(alpha: 0.7)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 34,
            height: 34,
            decoration: BoxDecoration(
              color: context.tcPalette.softBlue,
              borderRadius: BorderRadius.circular(12),
            ),
            child: Icon(category.icon, color: context.tcPalette.blue, size: 18),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  category.label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 17,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const SizedBox(height: 3),
                Text(
                  category.description,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    height: 1.25,
                  ),
                ),
              ],
            ),
          ),
          if ((statusText ?? '').trim().isNotEmpty) ...[
            const SizedBox(width: 8),
            _SettingsInlineSaveIndicator(
              state: statusState,
              label: statusText!,
            ),
          ],
        ],
      ),
    );
  }
}

class _SettingsSummaryGrid extends StatelessWidget {
  const _SettingsSummaryGrid({required this.children});

  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      key: const ValueKey('settings-summary-grid'),
      spacing: 8,
      runSpacing: 8,
      children: children,
    );
  }
}

class _SettingsSummaryTile extends StatelessWidget {
  const _SettingsSummaryTile({
    required this.icon,
    required this.label,
    required this.value,
  });

  final IconData icon;
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Container(
      constraints: const BoxConstraints(minWidth: 128, maxWidth: 210),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
      decoration: BoxDecoration(
        color: context.tcPalette.subtleFill,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: context.tcPalette.line.withValues(alpha: 0.58)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 15, color: context.tcPalette.blue),
          const SizedBox(width: 7),
          Flexible(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
                ),
                const SizedBox(height: 2),
                Text(
                  value,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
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

class _SettingsControlCard extends StatelessWidget {
  const _SettingsControlCard({
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.trailing,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final Widget trailing;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.elevatedPanel,
        borderRadius: BorderRadius.circular(13),
        border: Border.all(color: context.tcPalette.line.withValues(alpha: 0.62)),
      ),
      child: Row(
        children: [
          Icon(icon, size: 18, color: context.tcPalette.blue),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  subtitle,
                  style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
                ),
              ],
            ),
          ),
          const SizedBox(width: 10),
          trailing,
        ],
      ),
    );
  }
}

class _SettingsAdvancedDisclosure extends StatelessWidget {
  const _SettingsAdvancedDisclosure({
    required this.title,
    required this.subtitle,
    required this.children,
    this.hasError = false,
  });

  final String title;
  final String subtitle;
  final List<Widget> children;
  final bool hasError;

  @override
  Widget build(BuildContext context) {
    return Theme(
      data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
      child: Container(
        key: ValueKey('settings-advanced-$title'),
        decoration: BoxDecoration(
          color: context.tcPalette.elevatedPanel,
          borderRadius: BorderRadius.circular(13),
          border: Border.all(
            color: (hasError ? context.tcPalette.red : context.tcPalette.line)
                .withValues(alpha: hasError ? 0.74 : 0.62),
          ),
        ),
        child: ExpansionTile(
          initiallyExpanded: false,
          tilePadding: const EdgeInsets.symmetric(horizontal: 12),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          iconColor: context.tcPalette.muted,
          collapsedIconColor: context.tcPalette.muted,
          leading: Icon(
            hasError ? Icons.error_outline : Icons.tune_outlined,
            color: hasError ? context.tcPalette.red : context.tcPalette.blue,
            size: 18,
          ),
          title: Text(
            title,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 13,
              fontWeight: FontWeight.w700,
            ),
          ),
          subtitle: Text(
            subtitle,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
          ),
          children: children,
        ),
      ),
    );
  }
}

class _SettingsInlineSaveIndicator extends StatelessWidget {
  const _SettingsInlineSaveIndicator({
    required this.state,
    required this.label,
  });

  final _SettingsInlineSaveState state;
  final String label;

  @override
  Widget build(BuildContext context) {
    final color = switch (state) {
      _SettingsInlineSaveState.saving => context.tcPalette.blue,
      _SettingsInlineSaveState.saved => context.tcPalette.green,
      _SettingsInlineSaveState.error => context.tcPalette.red,
      _SettingsInlineSaveState.idle => context.tcPalette.muted,
    };
    return Container(
      key: const ValueKey('settings-inline-save-indicator'),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (state == _SettingsInlineSaveState.saving) ...[
            SizedBox(
              width: 10,
              height: 10,
              child: CircularProgressIndicator(strokeWidth: 1.7, color: color),
            ),
            const SizedBox(width: 5),
          ],
          Text(label, style: TextStyle(color: color, fontSize: 10)),
        ],
      ),
    );
  }
}
```

- [ ] **Step 4: Run the helper-boundary test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings source defines progressive disclosure helper widgets"
```

Expected: PASS.

- [ ] **Step 5: Commit Task 1**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add settings disclosure UI helpers"
```

---

### Task 2: Add category shell with hero, summary, and no embedded global save button

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Update the settings-open test for the new shell**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, extend `testWidgets('settings opens as a right sidebar tab', ...)` after `expect(find.text('TasteCode settings'), findsOneWidget);` with:

```dart
expect(find.byKey(const ValueKey('settings-hero-Profile')), findsOneWidget);
expect(find.byKey(const ValueKey('settings-summary-grid')), findsOneWidget);
expect(find.text('Save settings'), findsNothing);
expect(find.byTooltip('Reload settings'), findsOneWidget);
```

- [x] **Step 2: Run the updated settings-open test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings opens as a right sidebar tab"
```

Expected: FAIL because the hero/summary keys are missing and the embedded compact save button still exists.

- [x] **Step 3: Add inline-save fields to `_SettingsDialogState`**

In `_SettingsDialogState`, after `String? _error;`, add:

```dart
  _SettingsInlineSaveState _inlineSaveState = _SettingsInlineSaveState.idle;
  String _inlineSaveLabel = 'Saved';
```

- [x] **Step 4: Replace the embedded header save button with inline status text**

In the embedded header `Row` in `_SettingsDialogState.build`, remove this block:

```dart
                  const SizedBox(width: 4),
                  _SettingsCompactSaveButton(
                    saving: _saving,
                    onPressed: _saving ? null : _saveSettingsForm,
                  ),
```

Keep the reload mini button. Do not remove the non-embedded `AlertDialog` save button.

- [x] **Step 5: Add summary builders and use the hero in `_buildSelectedSettingsCategory`**

In `sidebar_settings.dart`, add this method before `_buildSelectedSettingsCategory()`:

```dart
  List<Widget> _summaryTilesForCategory(_SettingsCategory category) {
    final workspace =
        widget.settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final parseError = widget.settings?.parseError.trim() ?? '';
    switch (category) {
      case _SettingsCategory.profile:
        return [
          _SettingsSummaryTile(
            icon: Icons.folder_open_outlined,
            label: 'Scope',
            value: _settingsScope == _settingsScopeProject ? 'Project' : 'User',
          ),
          _SettingsSummaryTile(
            icon: Icons.rule_folder_outlined,
            label: 'Path',
            value: _settingsPath.trim().isEmpty ? 'Default' : 'Configured',
          ),
        ];
      case _SettingsCategory.notifications:
        return [
          _SettingsSummaryTile(
            icon: Icons.visibility_outlined,
            label: 'Provider UI',
            value: _showProviderAndModel ? 'Visible' : 'Hidden',
          ),
        ];
      case _SettingsCategory.security:
        return [
          _SettingsSummaryTile(
            icon: Icons.verified_user_outlined,
            label: 'Permission',
            value: permissionModeLabel(widget.permissionMode),
          ),
          _SettingsSummaryTile(
            icon: Icons.cloud_outlined,
            label: 'Cloud use',
            value: workspace.teamAgent.privacy,
          ),
        ];
      case _SettingsCategory.agents:
        return [
          _SettingsSummaryTile(
            icon: Icons.groups_2_outlined,
            label: 'Lanes',
            value: _teamLaneCountController.text.trim(),
          ),
          _SettingsSummaryTile(
            icon: Icons.lock_outline,
            label: 'Isolation',
            value: _teamIsolateWorkspace ? 'On' : 'Off',
          ),
        ];
      case _SettingsCategory.providers:
        final providers = workspace.providers;
        final enabled = providers.values
            .whereType<Map>()
            .where((provider) => provider['enabled'] == true)
            .length;
        return [
          _SettingsSummaryTile(
            icon: Icons.hub_outlined,
            label: 'Providers',
            value: '${providers.length}',
          ),
          _SettingsSummaryTile(
            icon: Icons.check_circle_outline,
            label: 'Enabled',
            value: '$enabled',
          ),
        ];
      case _SettingsCategory.runtime:
        return [
          _SettingsSummaryTile(
            icon: Icons.monitor_heart_outlined,
            label: 'Monitor',
            value: _monitorEnabled ? 'On' : 'Off',
          ),
          _SettingsSummaryTile(
            icon: Icons.storage_outlined,
            label: 'Sessions',
            value: _sessionPersistenceStatus?.backend ?? 'Not loaded',
          ),
        ];
      case _SettingsCategory.remoteAccess:
        return [
          _SettingsSummaryTile(
            icon: Icons.vpn_lock_outlined,
            label: 'Tailscale',
            value: _tailscaleEnabled ? 'On' : 'Off',
          ),
          _SettingsSummaryTile(
            icon: Icons.api_outlined,
            label: 'Runtime API',
            value: _tailscaleServeRuntimeAPI ? 'Served' : 'Off',
          ),
        ];
      case _SettingsCategory.advanced:
        return [
          _SettingsSummaryTile(
            icon: Icons.data_object_outlined,
            label: 'Raw JSON',
            value: parseError.isEmpty ? 'Available' : 'Needs repair',
          ),
        ];
    }
  }
```

Then replace the top of `_buildSelectedSettingsCategory()` from:

```dart
        _SettingsCategoryHeader(category: _selectedCategory),
        const SizedBox(height: 12),
```

with:

```dart
        _SettingsCategoryHero(
          category: _selectedCategory,
          statusText: _inlineSaveLabel,
          statusState: _inlineSaveState,
        ),
        const SizedBox(height: 10),
        _SettingsSummaryGrid(
          children: _summaryTilesForCategory(_selectedCategory),
        ),
        const SizedBox(height: 12),
```

- [x] **Step 6: Run the settings-open test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings opens as a right sidebar tab"
```

Expected: PASS.

- [x] **Step 7: Commit Task 2**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add settings category hero shell"
```

---

### Task 3: Make structured saves usable for inline controls

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Add a widget test for inline save feedback on a safe toggle**

Add this test after `settings profile notifications and security sections switch content`:

```dart
testWidgets('settings safe toggles show inline save feedback', (tester) async {
  tester.view.physicalSize = const Size(1800, 2800);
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
  await tester.tap(find.byKey(const ValueKey('settings-nav-Notifications')));
  await pumpUiTick(tester);

  final providerToggle = find.byKey(
    const ValueKey('settings-inline-toggle-show-provider-model'),
  );
  expect(providerToggle, findsOneWidget);
  await tester.tap(providerToggle);
  await pumpUiTick(tester);

  expect(find.byKey(const ValueKey('settings-inline-save-indicator')), findsOneWidget);
  expect(find.textContaining('Saved'), findsWidgets);
});
```

- [x] **Step 2: Run the inline-save test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings safe toggles show inline save feedback"
```

Expected: FAIL because the keyed inline toggle and inline-save helper do not exist yet.

- [x] **Step 3: Change `_saveStructuredSettings` to report success**

Change the signature from:

```dart
  Future<void> _saveStructuredSettings() async {
```

to:

```dart
  Future<bool> _saveStructuredSettings() async {
```

For each validation return in `_saveStructuredSettings`, change `return;` to `return false;`.

After `await widget.onSaveWorkspaceSettings(...)`, add:

```dart
      return true;
```

In the catch block, after setting `_error`, add:

```dart
      return false;
```

The `finally` block remains unchanged. This is safe because callers that do not use the returned `Future<bool>` can still call the method.

- [x] **Step 4: Add an inline structured save helper**

In `_SettingsDialogState`, after `_saveStructuredSettings`, add:

```dart
  Future<void> _saveInlineStructuredSetting(
    VoidCallback apply, {
    VoidCallback? revert,
  }) async {
    if (_saving || _structuredSettingsDisabled) {
      return;
    }
    setState(() {
      apply();
      _inlineSaveState = _SettingsInlineSaveState.saving;
      _inlineSaveLabel = 'Saving…';
      _error = null;
    });
    final saved = await _saveStructuredSettings();
    if (!mounted) return;
    setState(() {
      if (saved) {
        _inlineSaveState = _SettingsInlineSaveState.saved;
        _inlineSaveLabel = 'Saved';
      } else {
        revert?.call();
        _inlineSaveState = _SettingsInlineSaveState.error;
        _inlineSaveLabel = 'Save failed';
      }
    });
  }
```

- [x] **Step 5: Convert the Notifications provider display toggle to inline save**

In `_buildNotificationSettings()`, replace the existing `SwitchListTile` or control for `_showProviderAndModel` with a `_SettingsControlCard` like this:

```dart
        _SettingsControlCard(
          icon: Icons.visibility_outlined,
          title: 'Provider controls',
          subtitle: 'Show provider and model controls in the composer.',
          trailing: Switch(
            key: const ValueKey('settings-inline-toggle-show-provider-model'),
            value: _showProviderAndModel,
            activeThumbColor: tcYellow,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _showProviderAndModel;
                    widget.onShowProviderAndModelChanged(value);
                    unawaited(_saveInlineStructuredSetting(
                      () => _showProviderAndModel = value,
                      revert: () {
                        _showProviderAndModel = previous;
                        widget.onShowProviderAndModelChanged(previous);
                      },
                    ));
                  },
          ),
        ),
```

If `_buildNotificationSettings()` currently wraps this control in `_SettingsSection`, keep the outer structure until Task 4 refactors category body layout.

- [x] **Step 6: Run the inline-save test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings safe toggles show inline save feedback"
```

Expected: PASS.

- [x] **Step 7: Run parse-error settings test to verify disabled inline behavior still holds**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings parse errors disable structured sections but keep advanced reachable"
```

Expected: PASS or fail only because the test still looks for the old `Save changes` button. If it fails for that reason, update the test in Task 6, not here.

- [x] **Step 8: Commit Task 3**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: auto save safe settings toggles"
```

---

### Task 4: Refactor Profile, Notifications, Security, and Agents category bodies

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Update category-switching tests for common controls and Advanced disclosure**

In `settings profile notifications and security sections switch content`, replace the body expectations with these assertions:

```dart
expect(find.byKey(const ValueKey('settings-hero-Profile')), findsOneWidget);
expect(find.text('Settings scope'), findsOneWidget);
expect(find.text('Settings path'), findsOneWidget);
expect(find.text('Advanced profile settings'), findsOneWidget);
expect(find.text('Raw scope and path details'), findsNothing);

await tester.tap(find.byKey(const ValueKey('settings-nav-Notifications')));
await pumpUiTick(tester);
expect(find.byKey(const ValueKey('settings-hero-Notifications')), findsOneWidget);
expect(find.text('Provider controls'), findsOneWidget);
expect(find.text('Advanced notification settings'), findsOneWidget);

await tester.tap(find.byKey(const ValueKey('settings-nav-Security')));
await pumpUiTick(tester);
expect(find.byKey(const ValueKey('settings-hero-Security')), findsOneWidget);
expect(find.text('Permission mode'), findsOneWidget);
expect(find.text('Cloud use'), findsOneWidget);
expect(find.text('Advanced security settings'), findsOneWidget);
```

In `settings technical sections remain reachable through navigation`, update the Agents expectations to:

```dart
expect(find.byKey(const ValueKey('settings-hero-Agents')), findsOneWidget);
expect(find.text('Isolate workspace'), findsOneWidget);
expect(find.text('Agent privacy'), findsOneWidget);
expect(find.text('Advanced agent settings'), findsOneWidget);
expect(find.text('Default Provider'), findsNothing);
await tester.tap(find.text('Advanced agent settings'));
await pumpUiTick(tester);
expect(find.text('Default Provider'), findsOneWidget);
expect(find.text('Lane count'), findsOneWidget);
```

- [x] **Step 2: Run the affected settings tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings profile notifications and security sections switch content"
flutter test test/widget_test.dart --plain-name "settings technical sections remain reachable through navigation"
```

Expected: FAIL because the category bodies still expose the old section structure.

- [x] **Step 3: Refactor `_buildProfileSettings()`**

Change `_buildProfileSettings()` so the returned body is a scrollable column with common controls first and an advanced disclosure. Use this structure and adapt existing scope/path controls into the indicated places:

```dart
  Widget _buildProfileSettings() {
    return ListView(
      controller: _settingsScrollController,
      children: [
        _SettingsControlCard(
          icon: Icons.folder_open_outlined,
          title: 'Settings scope',
          subtitle: 'Choose whether edits target user or project settings.',
          trailing: DropdownButton<String>(
            value: _settingsScope,
            dropdownColor: context.tcPalette.elevatedPanel,
            items: const [
              DropdownMenuItem(value: _settingsScopeUser, child: Text('User')),
              DropdownMenuItem(value: _settingsScopeProject, child: Text('Project')),
            ],
            onChanged: _saving
                ? null
                : (value) {
                    if (value == null) return;
                    setState(() => _settingsScope = value);
                  },
          ),
        ),
        _SettingsControlCard(
          icon: Icons.rule_folder_outlined,
          title: 'Settings path',
          subtitle: _settingsPath.trim().isEmpty ? 'Using default settings path.' : _settingsPath,
          trailing: const Icon(Icons.info_outline, size: 18),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced profile settings',
          subtitle: 'Raw scope and path details',
          children: [
            Text(
              'Raw scope and path details',
              style: TextStyle(color: context.tcPalette.text, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 8),
            _settingsInfoRow('Scope', _settingsScope),
            const SizedBox(height: 6),
            _settingsInfoRow('Path', _settingsPath.trim().isEmpty ? 'Default' : _settingsPath),
          ],
        ),
      ],
    );
  }
```

If the existing profile builder contains additional current controls, move common read-only summaries before the Advanced disclosure and raw/tree controls inside the disclosure.

- [x] **Step 4: Refactor `_buildNotificationSettings()` and `_buildSecuritySettings()`**

For `_buildNotificationSettings()`, ensure it has this shape:

```dart
  Widget _buildNotificationSettings() {
    return ListView(
      children: [
        _SettingsControlCard(
          icon: Icons.visibility_outlined,
          title: 'Provider controls',
          subtitle: 'Show provider and model controls in the composer.',
          trailing: Switch(
            key: const ValueKey('settings-inline-toggle-show-provider-model'),
            value: _showProviderAndModel,
            activeThumbColor: tcYellow,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _showProviderAndModel;
                    widget.onShowProviderAndModelChanged(value);
                    unawaited(_saveInlineStructuredSetting(
                      () => _showProviderAndModel = value,
                      revert: () {
                        _showProviderAndModel = previous;
                        widget.onShowProviderAndModelChanged(previous);
                      },
                    ));
                  },
          ),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced notification settings',
          subtitle: 'Lower-level display preferences',
          children: [
            Text(
              'No additional notification settings are currently exposed.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ],
        ),
      ],
    );
  }
```

For `_buildSecuritySettings()`, preserve the current permission/cloud/secrets content but wrap it in common cards and Advanced:

```dart
  Widget _buildSecuritySettings() {
    return ListView(
      children: [
        _SettingsControlCard(
          icon: Icons.verified_user_outlined,
          title: 'Permission mode',
          subtitle: permissionModeLabel(widget.permissionMode),
          trailing: const Icon(Icons.lock_outline, size: 18),
        ),
        _SettingsControlCard(
          icon: Icons.cloud_outlined,
          title: 'Cloud use',
          subtitle: 'Team agents default to $_teamPrivacy.',
          trailing: const Icon(Icons.policy_outlined, size: 18),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced security settings',
          subtitle: 'Secrets and raw permission fields',
          children: [
            Text(
              'Secrets are never displayed directly. Use provider and remote-access advanced sections to edit secret-backed configuration.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ],
        ),
      ],
    );
  }
```

- [x] **Step 5: Refactor `_buildAgentsSettings()`**

Make isolate-workspace and privacy common controls. Move lane count, timeout, provider/model/base URL/responsibility/complexity fields into Advanced with the local Save button.

Use this structure and reuse the existing text-field controllers:

```dart
  Widget _buildAgentsSettings() {
    return ListView(
      children: [
        _SettingsControlCard(
          icon: Icons.workspaces_outline,
          title: 'Isolate workspace',
          subtitle: 'Run team agents in isolated worktrees when available.',
          trailing: Switch(
            value: _teamIsolateWorkspace,
            activeThumbColor: tcYellow,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _teamIsolateWorkspace;
                    unawaited(_saveInlineStructuredSetting(
                      () => _teamIsolateWorkspace = value,
                      revert: () => _teamIsolateWorkspace = previous,
                    ));
                  },
          ),
        ),
        _SettingsControlCard(
          icon: Icons.privacy_tip_outlined,
          title: 'Agent privacy',
          subtitle: 'Default privacy routing for team agents.',
          trailing: DropdownButton<String>(
            value: _teamPrivacy,
            dropdownColor: context.tcPalette.elevatedPanel,
            items: const [
              DropdownMenuItem(value: 'local_only', child: Text('Local only')),
              DropdownMenuItem(value: 'allow_cloud', child: Text('Allow cloud')),
              DropdownMenuItem(value: 'cloud_preferred', child: Text('Cloud preferred')),
            ],
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    if (value == null) return;
                    final previous = _teamPrivacy;
                    unawaited(_saveInlineStructuredSetting(
                      () => _teamPrivacy = value,
                      revert: () => _teamPrivacy = previous,
                    ));
                  },
          ),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced agent settings',
          subtitle: 'Lane count, timeout, provider, model, and routing defaults',
          hasError: (_error ?? '').contains('Team agent'),
          children: [
            _settingsTextField('Lane count', _teamLaneCountController, keyboardType: TextInputType.number),
            _settingsTextField('Timeout seconds', _teamTimeoutController, keyboardType: TextInputType.number),
            _settingsTextField('Default Provider', _teamProviderController),
            _settingsTextField('Default Model', _teamModelController),
            _settingsTextField('Default Base URL', _teamBaseUrlController),
            _settingsTextField('Default Responsibility', _teamResponsibilityController),
            _settingsTextField('Default Complexity', _teamComplexityController),
            Align(
              alignment: Alignment.centerLeft,
              child: FilledButton.icon(
                onPressed: _saving || _structuredSettingsDisabled ? null : _saveStructuredSettings,
                icon: const Icon(Icons.save_outlined, size: 16),
                label: Text(_saving ? 'Saving…' : 'Apply agent settings'),
              ),
            ),
          ],
        ),
      ],
    );
  }
```

- [x] **Step 6: Run the affected tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings profile notifications and security sections switch content"
flutter test test/widget_test.dart --plain-name "settings technical sections remain reachable through navigation"
flutter test test/widget_test.dart --plain-name "settings safe toggles show inline save feedback"
```

Expected: PASS.

- [x] **Step 7: Commit Task 4**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: simplify primary settings categories"
```

---

### Task 5: Refactor Providers, Runtime, Remote Access, and Advanced category bodies

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Update technical-section expectations for Advanced disclosures**

In `settings technical sections remain reachable through navigation`, update the Providers, Runtime, Remote Access, and Advanced expectations to:

```dart
await tester.ensureVisible(find.byKey(const ValueKey('settings-nav-Providers')));
await pumpUiTick(tester);
await tester.tapAt(tester.getTopLeft(find.byKey(const ValueKey('settings-nav-Providers'))) + const Offset(12, 12));
await pumpUiTick(tester);
expect(find.byKey(const ValueKey('settings-hero-Providers')), findsOneWidget);
expect(find.text('Provider summary'), findsOneWidget);
expect(find.text('Advanced provider settings'), findsOneWidget);
expect(find.byKey(const ValueKey('settings-providers-panel')), findsNothing);
await tester.tap(find.text('Advanced provider settings'));
await pumpUiTick(tester);
expect(find.byKey(const ValueKey('settings-providers-panel')), findsOneWidget);

await tester.ensureVisible(find.byKey(const ValueKey('settings-nav-Runtime')));
await pumpUiTick(tester);
await tester.tapAt(tester.getTopLeft(find.byKey(const ValueKey('settings-nav-Runtime'))) + const Offset(12, 12));
await pumpUiTick(tester);
expect(find.byKey(const ValueKey('settings-hero-Runtime')), findsOneWidget);
expect(find.text('Monitor'), findsOneWidget);
expect(find.text('Session status'), findsOneWidget);
expect(find.text('Advanced runtime settings'), findsOneWidget);
expect(find.text('Coordinator URL'), findsNothing);
await tester.tap(find.text('Advanced runtime settings'));
await pumpUiTick(tester);
expect(find.text('Coordinator URL'), findsOneWidget);
expect(find.text('Session persistence'), findsOneWidget);

await tester.ensureVisible(find.byKey(const ValueKey('settings-nav-Remote Access')));
await pumpUiTick(tester);
await tester.tapAt(tester.getTopLeft(find.byKey(const ValueKey('settings-nav-Remote Access'))) + const Offset(12, 12));
await pumpUiTick(tester);
expect(find.byKey(const ValueKey('settings-hero-Remote Access')), findsOneWidget);
expect(find.text('Tailscale access'), findsOneWidget);
expect(find.text('Advanced remote access settings'), findsOneWidget);
expect(find.text('Devices and Users'), findsNothing);
await tester.tap(find.text('Advanced remote access settings'));
await pumpUiTick(tester);
expect(find.text('Devices and Users'), findsOneWidget);

await tester.ensureVisible(find.byKey(const ValueKey('settings-nav-Advanced')));
await pumpUiTick(tester);
await tester.tapAt(tester.getTopLeft(find.byKey(const ValueKey('settings-nav-Advanced'))) + const Offset(12, 12));
await pumpUiTick(tester);
expect(find.byKey(const ValueKey('settings-hero-Advanced')), findsOneWidget);
expect(find.text('Raw settings editor'), findsOneWidget);
expect(find.text('Advanced JSON'), findsOneWidget);
expect(find.text('Add setting'), findsOneWidget);
```

- [x] **Step 2: Run the technical-section test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings technical sections remain reachable through navigation"
```

Expected: FAIL because the technical category bodies have not been refactored.

- [x] **Step 3: Refactor `_buildProvidersSettings()`**

Wrap the existing `_ProviderSettingsPanel` in `_SettingsAdvancedDisclosure`. Add a visible provider summary card first.

```dart
  Widget _buildProvidersSettings() {
    final workspace =
        widget.settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final providers = workspace.providers;
    final enabled = providers.values
        .whereType<Map>()
        .where((provider) => provider['enabled'] == true)
        .length;
    return ListView(
      children: [
        _SettingsControlCard(
          icon: Icons.hub_outlined,
          title: 'Provider summary',
          subtitle: '$enabled of ${providers.length} providers enabled.',
          trailing: const Icon(Icons.info_outline, size: 18),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced provider settings',
          subtitle: 'Provider, model, API-key, and priority configuration',
          children: [
            SizedBox(
              height: 560,
              child: KeyedSubtree(
                key: const ValueKey('settings-providers-panel'),
                child: _ProviderSettingsPanel(
                  settings: workspace,
                  secrets: widget.settings?.workspace.secrets ?? const {},
                  saving: _saving,
                  disabled: _structuredSettingsDisabled,
                  expand: true,
                  providerListWidth: 260,
                  onSave: _saveProviderSettings,
                ),
              ),
            ),
          ],
        ),
      ],
    );
  }
```

If the exact existing provider builder uses different secret/model fetch names, preserve those existing arguments and only move the panel into the Advanced disclosure.

- [x] **Step 4: Refactor `_buildRuntimeSettings()`**

Make monitor enabled and session status common controls. Move text fields and session migration/restore into Advanced.

```dart
  Widget _buildRuntimeSettings() {
    return ListView(
      children: [
        _SettingsControlCard(
          icon: Icons.monitor_heart_outlined,
          title: 'Monitor',
          subtitle: 'Send runtime monitor snapshots when enabled.',
          trailing: Switch(
            value: _monitorEnabled,
            activeThumbColor: tcYellow,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _monitorEnabled;
                    unawaited(_saveInlineStructuredSetting(
                      () => _monitorEnabled = value,
                      revert: () => _monitorEnabled = previous,
                    ));
                  },
          ),
        ),
        _SettingsControlCard(
          icon: Icons.storage_outlined,
          title: 'Session status',
          subtitle: _sessionPersistenceStatus == null
              ? 'Not loaded'
              : 'Backend: ${_sessionPersistenceStatus!.backend}',
          trailing: IconButton(
            tooltip: 'Refresh session status',
            onPressed: _sessionPersistenceLoading ? null : _refreshSessionPersistenceStatus,
            icon: const Icon(Icons.refresh, size: 18),
          ),
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced runtime settings',
          subtitle: 'Monitor internals and session migration tools',
          hasError: (_error ?? '').contains('Monitor') || (_sessionPersistenceError ?? '').isNotEmpty,
          children: [
            _settingsTextField('Coordinator URL', _monitorCoordinatorController),
            _settingsTextField('Runtime ID', _monitorRuntimeIdController),
            _settingsTextField('Name', _monitorNameController),
            _settingsTextField('Snapshot interval', _monitorSnapshotIntervalController, keyboardType: TextInputType.number),
            _settingsTextField('Queue size', _monitorQueueSizeController, keyboardType: TextInputType.number),
            Align(
              alignment: Alignment.centerLeft,
              child: FilledButton.icon(
                onPressed: _saving || _structuredSettingsDisabled ? null : _saveStructuredSettings,
                icon: const Icon(Icons.save_outlined, size: 16),
                label: Text(_saving ? 'Saving…' : 'Apply runtime settings'),
              ),
            ),
            const SizedBox(height: 12),
            _buildSessionPersistenceSettingsSection(),
          ],
        ),
      ],
    );
  }
```

- [x] **Step 5: Refactor `_buildRemoteAccessSettings()`**

Keep Tailscale enabled/status common. Move the detailed Tailscale settings form, devices/users, policy preview, and admin fields into Advanced.

```dart
  Widget _buildRemoteAccessSettings() {
    final workspace =
        widget.settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final secrets = (widget.settings?.workspace.secrets ?? const <String, SettingsSecretState>{})
        .entries
        .where((entry) => entry.key.toLowerCase().contains('tailscale'))
        .toList();
    return ListView(
      children: [
        _SettingsControlCard(
          icon: Icons.vpn_lock_outlined,
          title: 'Tailscale access',
          subtitle: _tailscaleEnabled
              ? 'Runtime can be exposed on the configured tailnet.'
              : 'Private tailnet access is disabled.',
          trailing: Switch(
            value: _tailscaleEnabled,
            activeThumbColor: tcYellow,
            onChanged: _saving || _structuredSettingsDisabled
                ? null
                : (value) {
                    final previous = _tailscaleEnabled;
                    unawaited(_saveInlineStructuredSetting(
                      () => _tailscaleEnabled = value,
                      revert: () => _tailscaleEnabled = previous,
                    ));
                  },
          ),
        ),
        _buildTailscaleOverviewCard(
          structuredDisabled: _structuredSettingsDisabled,
          secrets: secrets,
        ),
        _SettingsAdvancedDisclosure(
          title: 'Advanced remote access settings',
          subtitle: 'Hostname, tags, admin API, inventory, and policy preview',
          hasError: (_tailnetError ?? '').isNotEmpty || (_error ?? '').contains('Tailscale'),
          children: [
            _buildTailscaleSettingsForm(
              secrets: secrets,
              includeRuntimePanels: true,
              structuredDisabled: _structuredSettingsDisabled,
            ),
            Align(
              alignment: Alignment.centerLeft,
              child: FilledButton.icon(
                onPressed: _saving || _structuredSettingsDisabled ? null : _saveStructuredSettings,
                icon: const Icon(Icons.save_outlined, size: 16),
                label: Text(_saving ? 'Saving…' : 'Apply remote access settings'),
              ),
            ),
          ],
        ),
      ],
    );
  }
```

If the existing remote-access builder already computes `secrets` differently, keep the existing computation and only move detailed content into the disclosure. Remove or stop using `_buildTailscaleAdvancedSettingsSection()` if it becomes redundant.

- [x] **Step 6: Refactor `_buildAdvancedSettings()`**

Keep raw settings reachable without a collapsed wrapper, because the entire category is already Advanced. Add a common warning card above the existing raw JSON/tree editor.

```dart
  Widget _buildAdvancedSettings() {
    return ListView(
      primary: false,
      children: [
        _SettingsControlCard(
          icon: Icons.warning_amber_outlined,
          title: 'Raw settings editor',
          subtitle: 'Expert controls and parse-error recovery. Changes require explicit save.',
          trailing: const Icon(Icons.data_object_outlined, size: 18),
        ),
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
```

Preserve any raw editor details that have changed locally; the key requirement is to insert the `Raw settings editor` card before the existing `Advanced JSON` tree editor.

- [x] **Step 7: Run the technical-section test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings technical sections remain reachable through navigation"
```

Expected: PASS.

- [x] **Step 8: Commit Task 5**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: hide technical settings behind advanced disclosures"
```

---

### Task 6: Preserve parse-error recovery and specialized flows

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Modify if needed: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`

- [x] **Step 1: Update parse-error test for the no-global-save embedded UX**

In `settings parse errors disable structured sections but keep advanced reachable`, replace the old `Save changes` button assertion:

```dart
    final saveButton = tester.widget<FilledButton>(
      find.widgetWithText(FilledButton, 'Save changes'),
    );
    expect(saveButton.onPressed, isNull);
```

with:

```dart
    expect(find.textContaining('Settings JSON parse error'), findsOneWidget);
    expect(find.text('Apply agent settings'), findsNothing);
    await tester.tap(find.text('Advanced agent settings'));
    await pumpUiTick(tester);
    final applyButton = tester.widget<FilledButton>(
      find.widgetWithText(FilledButton, 'Apply agent settings'),
    );
    expect(applyButton.onPressed, isNull);
```

- [x] **Step 2: Add provider and Tailscale reachability checks after disclosure expansion**

Add this test after `settings technical sections remain reachable through navigation`:

```dart
testWidgets('settings advanced disclosures preserve provider and remote access flows', (tester) async {
  tester.view.physicalSize = const Size(2400, 2800);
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

  await tester.tap(find.byKey(const ValueKey('settings-nav-Providers')));
  await pumpUiTick(tester);
  expect(find.byKey(const ValueKey('settings-providers-panel')), findsNothing);
  await tester.tap(find.text('Advanced provider settings'));
  await pumpUiTick(tester);
  expect(find.byKey(const ValueKey('settings-providers-panel')), findsOneWidget);
  expect(find.text('API Key'), findsOneWidget);

  await tester.tap(find.byKey(const ValueKey('settings-nav-Remote Access')));
  await pumpUiTick(tester);
  expect(find.text('Devices and Users'), findsNothing);
  await tester.tap(find.text('Advanced remote access settings'));
  await pumpUiTick(tester);
  expect(find.text('Devices and Users'), findsOneWidget);
  expect(find.text('Policy Preview'), findsOneWidget);
});
```

- [x] **Step 3: Run parse-error and specialized-flow tests and verify failures**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings parse errors disable structured sections but keep advanced reachable"
flutter test test/widget_test.dart --plain-name "settings advanced disclosures preserve provider and remote access flows"
```

Expected: The parse-error test may pass if Task 5 already disabled apply buttons correctly. The specialized-flow test should pass after Task 5; if it fails, inspect the missing label/key and fix the corresponding Advanced disclosure content.

- [x] **Step 4: Ensure Advanced category remains reachable during parse errors**

If the parse-error test fails because the category body is blocked, update `_buildSelectedSettingsCategory()` so parse errors are displayed above `body` but do not replace it:

```dart
        if (parseError.isNotEmpty) ...[
          _SettingsInlineMessage(
            icon: Icons.error_outline,
            text: 'Settings JSON parse error: $parseError',
            color: tcRed,
          ),
          const SizedBox(height: 12),
        ],
        Expanded(child: body),
```

This is the intended structure. Do not conditionally hide `_buildAdvancedSettings()` when `parseError` is non-empty.

- [x] **Step 5: Run the two tests again and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings parse errors disable structured sections but keep advanced reachable"
flutter test test/widget_test.dart --plain-name "settings advanced disclosures preserve provider and remote access flows"
```

Expected: PASS.

- [x] **Step 6: Commit Task 6**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: cover settings advanced disclosure recovery"
```

---

### Task 7: Final formatting, full widget test, and cleanup

**Files:**
- Modify if needed: `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
- Modify if needed: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Format touched Dart files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/sidebar_settings.dart test/widget_test.dart
```

Expected: formatter completes without errors.

- [x] **Step 2: Run the focused settings widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "settings"
```

Expected: PASS for all settings-related tests.

- [ ] **Step 3: Run broader existing tests likely impacted by settings/provider UI**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart test/runtime_models_test.dart test/AutoByTaste_panel_test.dart
```

Expected: PASS.

Note: Attempted and captured output in `.tastecode-tastecode-ui-task7-broad-test.log`; the run fails in existing non-settings expectations in `runtime_models_test.dart`/`AutoByTaste_panel_test.dart` (GSD mode mapping, activity summary status strings, tool metadata labels, and plugin workflow prompt wording), while the focused settings suite passes.

- [x] **Step 4: Inspect the final diff for accidental unrelated changes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
```

Expected: Diff only contains settings progressive disclosure UX and related tests.

- [ ] **Step 5: Commit final formatting or cleanup**

If Step 1 or cleanup changed files after the prior commits, run:

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "chore: finalize settings disclosure ux"
```

Expected: Commit succeeds, or `git status --short` shows no changes to the two touched files if there was nothing to commit.

---

## Self-review notes

- Spec coverage: Tasks 1-2 cover reusable components, hero/header, summary grid, and removal of embedded global save. Task 3 covers inline auto-save for safe controls. Tasks 4-5 cover all eight categories and Advanced disclosures. Task 6 covers parse-error recovery and provider/Tailscale reachability. Task 7 covers formatting and regression tests.
- Scope: This plan only touches the Flutter settings UI and widget tests. It does not change settings backend APIs or unrelated UI areas.
- Type consistency: The plan uses existing `_SettingsDialogState`, `_SettingsCategory`, `WorkspaceSettingsBody`, `_ProviderSettingsPanel`, `_settingsTextField`, `_SettingsInlineMessage`, and settings test helpers. New helper names are consistent across tasks.
