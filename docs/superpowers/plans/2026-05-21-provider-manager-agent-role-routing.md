# Provider Manager Agent Role Routing Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a dedicated Agent Roles section to Provider Manager that edits ordered model-entry fallbacks in `agentModelRouting.responsibilities` and automatically maintains `agentModelRouting.enabled`.

**Architecture:** Keep runtime routing authority in the existing Go model router and implement this as a Flutter settings-editor feature. Add focused Provider Manager draft/merge helpers for curated role routing, wire them into the existing single save lifecycle, then render a compact role editor that can add, remove, and reorder model-entry IDs without losing unmanaged routing settings.

**Tech Stack:** Flutter/Dart (`provider_settings_panel.dart`, widget tests), existing workspace settings JSON model (`runtime_models.dart`), Go runtime/webui settings tests where preservation is verified.

---

## File Structure

- Modify `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
  - Extend `_ProviderManagerPage.onSave` and `_ProviderSettingsPanel.onSave` to accept an `agentModelRouting` map.
  - Add `_AgentRoleDraft`, `_AgentRoleModelOption`, curated role constants, parse/merge helpers, and label helpers near the existing provider draft helpers.
  - Add `_roleDrafts` state to `_ProviderSettingsPanelState`, load it from `WorkspaceSettingsBody.agentModelRouting`, serialize it on save, and reset it on revert.
  - Add `_AgentRoleRoutingSection` and small private widgets in the same file to avoid a broad refactor of the already-private Provider Manager implementation.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
  - Update the Provider Manager save callback signature and pass the new `agentModelRouting` map into the existing settings patch.
- Modify any direct Provider Manager adapter call sites surfaced by analyzer, likely `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart` if it references the save callback type.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add model-level tests that document preservation of `agentModelRouting.enabled`, ordered `responsibilities`, and unrelated routing fields.
- Modify `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Extend `_ProviderManagerSettingsClient` fixture settings with models and preconfigured role mappings.
  - Add focused Provider Manager widget tests for rendering, save enablement, ordered lists, missing models, and clearing managed roles.
- Modify Go tests only if current save/load preservation is not already covered by existing settings tests.

---

### Task 1: Document Settings Model Expectations with Failing Dart Tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- No production code change in this task.

- [x] **Step 1: Add a parsing test for ordered agent role fallbacks**

Append this test near the existing `WorkspaceSettingsBody` tests around `agentModelRouting`:

```dart
test('WorkspaceSettingsBody preserves ordered agent model routing responsibilities', () {
  final body = WorkspaceSettingsBody.fromJson({
    'teamAgent': {},
    'monitor': {},
    'tailscale': {},
    'agentModelRouting': {
      'enabled': true,
      'defaultProfile': 'balanced',
      'responsibilities': {
        'implement': ['anthropic-sonnet', 'openai-gpt-4-1'],
        'review': ['openai-gpt-4-1', 'local-qwen'],
      },
    },
    'providers': {},
    'models': {},
    'performance': {},
  });

  final routing = body.agentModelRouting;
  expect(routing['enabled'], isTrue);
  expect(routing['defaultProfile'], 'balanced');
  expect(
    (routing['responsibilities'] as Map)['implement'],
    ['anthropic-sonnet', 'openai-gpt-4-1'],
  );
  expect(
    (body.toJson()['agentModelRouting'] as Map)['responsibilities'],
    {
      'implement': ['anthropic-sonnet', 'openai-gpt-4-1'],
      'review': ['openai-gpt-4-1', 'local-qwen'],
    },
  );
});
```

- [ ] **Step 2: Run the focused model test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'WorkspaceSettingsBody preserves ordered agent model routing responsibilities'
```

Expected: PASS. This confirms the current generic map model already preserves ordered routing data and does not need a new public settings model class.

- [ ] **Step 3: Add a serialization patch test that includes unrelated routing fields**

Add this test near `WorkspaceSettingsPatch serializes structured settings only`:

```dart
test('WorkspaceSettingsPatch serializes agent routing fields without pruning unrelated keys', () {
  final patch = WorkspaceSettingsPatch(
    settings: WorkspaceSettingsBody(
      teamAgent: TeamAgentSettings.defaults(),
      monitor: MonitorSettingsView.defaults(),
      tailscale: TailscaleSettingsView.defaults(),
      agentModelRouting: const {
        'enabled': true,
        'defaultProfile': 'balanced',
        'localFirst': true,
        'fallbackPolicy': 'ordered',
        'maxFallbacks': 3,
        'healthCacheTTLSeconds': 30,
        'responsibilities': {
          'implement': ['anthropic-sonnet', 'openai-gpt-4-1'],
          'custom-role': ['local-qwen'],
        },
      },
      providers: const {},
      models: const {},
      performance: const {},
    ),
  );

  final settings = patch.toJson()['settings'] as Map<String, dynamic>;
  final routing = settings['agentModelRouting'] as Map<String, dynamic>;
  expect(routing['enabled'], isTrue);
  expect(routing['defaultProfile'], 'balanced');
  expect(routing['localFirst'], isTrue);
  expect(routing['fallbackPolicy'], 'ordered');
  expect(routing['maxFallbacks'], 3);
  expect(routing['healthCacheTTLSeconds'], 30);
  expect(routing['responsibilities'], {
    'implement': ['anthropic-sonnet', 'openai-gpt-4-1'],
    'custom-role': ['local-qwen'],
  });
});
```

- [ ] **Step 4: Run the new serialization test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'WorkspaceSettingsPatch serializes agent routing fields without pruning unrelated keys'
```

Expected: PASS. If it fails because JSON map typing differs, fix only the test casts to match the current `WorkspaceSettingsPatch.toJson()` shape before continuing.

- [ ] **Step 5: Commit the model expectation tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/test/runtime_models_test.dart && git commit -m "test: document agent role routing settings shape"
```

Expected: commit succeeds with only `runtime_models_test.dart` staged.

---

### Task 2: Add Agent Role Draft Parsing and Merge Helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add failing widget tests for merge behavior through Provider Manager save**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, add this test after `provider manager saves compact context window in model payload`:

```dart
testWidgets('provider manager saves agent role fallbacks and enables routing',
    (tester) async {
  final client = _ProviderManagerSettingsClient();
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await tester.tap(find.text('Provider Manager').first);
  await pumpUiTick(tester);

  expect(find.text('Agent Roles'), findsOneWidget);
  expect(find.text('Implement'), findsOneWidget);
  expect(find.text('Review'), findsOneWidget);
  expect(find.text('Local · qwen3-coder'), findsOneWidget);
  expect(find.text('Missing model: missing-model'), findsOneWidget);

  await tester.tap(find.byKey(const ValueKey('agent-role-add-review')).first);
  await pumpUiTick(tester);
  await tester.tap(find.text('Anthropic · claude-sonnet-4-20250514').last);
  await pumpUiTick(tester);

  await tester.tap(find.text('Save providers'));
  await pumpUiTick(tester);

  final body = client.lastSettingsPost;
  expect(body, isNotNull);
  final settings = body!['settings'] as Map<String, dynamic>;
  final routing = settings['agentModelRouting'] as Map<String, dynamic>;
  expect(routing['enabled'], isTrue);
  expect(routing['defaultProfile'], 'balanced');
  expect(routing['localFirst'], isTrue);
  expect(routing['responsibilities'], {
    'custom-role': ['custom-model'],
    'implement': ['local-qwen3-coder'],
    'review': ['missing-model', 'anthropic-claude-sonnet-4-20250514'],
  });
});
```

- [ ] **Step 2: Run the failing widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'provider manager saves agent role fallbacks and enables routing'
```

Expected: FAIL because `Agent Roles` and the `agent-role-add-review` key do not exist yet.

- [ ] **Step 3: Update Provider Manager save callback signatures**

In `provider_settings_panel.dart`, change both callback type declarations from two maps to three maps.

Replace the `_ProviderManagerPage.onSave` type with:

```dart
  final Future<void> Function(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
    Map<String, dynamic> agentModelRouting,
  ) onSave;
```

Replace the `_ProviderSettingsPanel.onSave` type with:

```dart
  final Future<void> Function(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
    Map<String, dynamic> agentModelRouting,
  ) onSave;
```

- [ ] **Step 4: Add role draft classes and constants**

In `provider_settings_panel.dart`, immediately before `class _ProviderSettingsDrafts`, add:

```dart
const _curatedAgentRoles = <String>[
  'research',
  'plan',
  'architecture',
  'implement',
  'qa',
  'review',
  'debug',
  'summary',
  'docs',
  'multimodal',
];

const _curatedAgentRoleLabels = <String, String>{
  'research': 'Research',
  'plan': 'Plan',
  'architecture': 'Architecture',
  'implement': 'Implement',
  'qa': 'QA',
  'review': 'Review',
  'debug': 'Debug',
  'summary': 'Summary',
  'docs': 'Docs',
  'multimodal': 'Multimodal',
};

class _AgentRoleDraft {
  _AgentRoleDraft({required this.role, required List<String> modelEntryIds})
      : modelEntryIds = List<String>.from(modelEntryIds);

  final String role;
  final List<String> modelEntryIds;

  String get label => _curatedAgentRoleLabels[role] ?? _titleFromProviderId(role);
}

class _AgentRoleModelOption {
  const _AgentRoleModelOption({
    required this.id,
    required this.label,
    required this.enabled,
    required this.missing,
  });

  final String id;
  final String label;
  final bool enabled;
  final bool missing;
}
```

- [ ] **Step 5: Add parse, merge, and option helpers**

In `provider_settings_panel.dart`, immediately after `_providerStringList`, add:

```dart
List<_AgentRoleDraft> _agentRoleDraftsFromRouting(Map<String, dynamic> routing) {
  final responsibilities = _providerJsonMap(routing['responsibilities']);
  return _curatedAgentRoles
      .map(
        (role) => _AgentRoleDraft(
          role: role,
          modelEntryIds: _providerStringList(responsibilities[role]),
        ),
      )
      .toList();
}

Map<String, dynamic> _mergeAgentModelRouting({
  required Map<String, dynamic> existing,
  required List<_AgentRoleDraft> drafts,
}) {
  final merged = Map<String, dynamic>.from(existing);
  final existingResponsibilities = _providerJsonMap(existing['responsibilities']);
  final responsibilities = <String, dynamic>{};

  for (final entry in existingResponsibilities.entries) {
    if (!_curatedAgentRoles.contains(entry.key)) {
      final values = _providerStringList(entry.value);
      if (values.isNotEmpty) {
        responsibilities[entry.key] = values;
      }
    }
  }

  var hasManaged = false;
  for (final draft in drafts) {
    final seen = <String>{};
    final values = <String>[];
    for (final id in draft.modelEntryIds) {
      final trimmed = id.trim();
      if (trimmed.isEmpty || !seen.add(trimmed)) {
        continue;
      }
      values.add(trimmed);
    }
    if (values.isNotEmpty) {
      responsibilities[draft.role] = values;
      hasManaged = true;
    }
  }

  if (responsibilities.isEmpty) {
    merged.remove('responsibilities');
  } else {
    merged['responsibilities'] = responsibilities;
  }

  final hasUnmanaged = responsibilities.keys
      .any((role) => !_curatedAgentRoles.contains(role));
  if (hasManaged) {
    merged['enabled'] = true;
  } else if (!hasUnmanaged) {
    merged['enabled'] = false;
  }
  return merged;
}

List<_AgentRoleModelOption> _agentRoleModelOptions(
  List<_ProviderDraft> providers,
  List<_ProviderModelDraft> models,
  Iterable<String> selectedIds,
) {
  final providerById = {for (final provider in providers) provider.id: provider};
  final options = <_AgentRoleModelOption>[
    for (final model in models)
      _AgentRoleModelOption(
        id: model.id,
        label: _agentRoleModelLabel(providerById[model.providerId], model),
        enabled: model.enabled,
        missing: false,
      ),
  ];
  final known = options.map((option) => option.id).toSet();
  for (final id in selectedIds) {
    if (!known.contains(id)) {
      options.add(_AgentRoleModelOption(
        id: id,
        label: 'Missing model: $id',
        enabled: false,
        missing: true,
      ));
    }
  }
  options.sort((a, b) {
    if (a.missing != b.missing) {
      return a.missing ? 1 : -1;
    }
    if (a.enabled != b.enabled) {
      return a.enabled ? -1 : 1;
    }
    return a.label.compareTo(b.label);
  });
  return options;
}

String _agentRoleModelLabel(_ProviderDraft? provider, _ProviderModelDraft model) {
  final providerLabel = provider == null
      ? _titleFromProviderId(model.providerId)
      : provider.label.trim().isEmpty
          ? _titleFromProviderId(provider.id)
          : provider.label.trim();
  return '$providerLabel · ${model.model}';
}
```

- [ ] **Step 6: Wire role drafts into Provider Manager state and save**

In `_ProviderSettingsPanelState`, add a field after `_models`:

```dart
  late List<_AgentRoleDraft> _roleDrafts;
```

In `_reloadDrafts`, after `_models = parsed.models;`, add:

```dart
    _roleDrafts = _agentRoleDraftsFromRouting(widget.settings.agentModelRouting);
```

In `_save`, before `await widget.onSave(...)`, add:

```dart
    final agentModelRouting = _mergeAgentModelRouting(
      existing: widget.settings.agentModelRouting,
      drafts: _roleDrafts,
    );
```

Then replace:

```dart
    await widget.onSave(providers, models);
```

with:

```dart
    await widget.onSave(providers, models, agentModelRouting);
```

- [ ] **Step 7: Update app-level save callback implementation**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`, find the callback passed into `_ProviderManagerPage` or `ProviderSettingsPanel` that currently accepts `(providers, models)`. Change it to `(providers, models, agentModelRouting)` and build the patch using the existing settings plus the three edited maps:

```dart
settings: WorkspaceSettingsBody(
  teamAgent: _settings.teamAgent,
  monitor: _settings.monitor,
  tailscale: _settings.tailscale,
  agentModelRouting: agentModelRouting,
  providers: providers,
  models: models,
  performance: _settings.performance,
),
```

Use the local settings variable name already present in that method if it is not `_settings`. Preserve every existing non-provider field in the same way the current code preserves `teamAgent`, `monitor`, `tailscale`, and `performance`.

- [ ] **Step 8: Run analyzer to catch signature call sites**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: analyzer reports no invalid `onSave` arity errors after updating all call sites. If analyzer reports a callback with two parameters, update that callback to accept and forward `agentModelRouting` exactly as in Step 7.

- [ ] **Step 9: Commit draft and merge helpers**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart clients/flutter/tastecode_ui/test/widget_test.dart && git commit -m "feat: prepare provider manager role routing drafts"
```

Expected: commit succeeds. If `taste_code_home_adapters.dart` was not changed, omit it from `git add`.

---

### Task 3: Render the Agent Roles Section and Basic Add/Remove Controls

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add role section state mutators**

Inside `_ProviderSettingsPanelState`, before `_buildProviderForm`, add:

```dart
  void _addModelToRole(String role, String modelEntryId) {
    setState(() {
      final draft = _roleDrafts.firstWhere((draft) => draft.role == role);
      if (!draft.modelEntryIds.contains(modelEntryId)) {
        draft.modelEntryIds.add(modelEntryId);
        _dirty = true;
      }
    });
  }

  void _removeModelFromRole(String role, String modelEntryId) {
    setState(() {
      final draft = _roleDrafts.firstWhere((draft) => draft.role == role);
      draft.modelEntryIds.remove(modelEntryId);
      _dirty = true;
    });
  }

  void _moveRoleModel(String role, int fromIndex, int toIndex) {
    setState(() {
      final draft = _roleDrafts.firstWhere((draft) => draft.role == role);
      final item = draft.modelEntryIds.removeAt(fromIndex);
      draft.modelEntryIds.insert(toIndex, item);
      _dirty = true;
    });
  }
```

- [ ] **Step 2: Insert the Agent Roles section into the Provider Manager layout**

In the `ListView` inside the selected provider detail pane, insert the section between `_buildProviderForm(...)` and `_buildModelHeader(...)`:

```dart
                _buildProviderForm(provider, providerSecret, models),
                const SizedBox(height: 26),
                _AgentRoleRoutingSection(
                  drafts: _roleDrafts,
                  options: _agentRoleModelOptions(
                    _providers,
                    _models,
                    _roleDrafts.expand((draft) => draft.modelEntryIds),
                  ),
                  disabled: widget.disabled || widget.saving,
                  onAdd: _addModelToRole,
                  onRemove: _removeModelFromRole,
                  onMove: _moveRoleModel,
                ),
                const SizedBox(height: 26),
                _buildModelHeader(models.length),
```

- [ ] **Step 3: Add the Agent Roles section widget**

In `provider_settings_panel.dart`, after `_ProviderIconButton`, add:

```dart
class _AgentRoleRoutingSection extends StatelessWidget {
  const _AgentRoleRoutingSection({
    required this.drafts,
    required this.options,
    required this.disabled,
    required this.onAdd,
    required this.onRemove,
    required this.onMove,
  });

  final List<_AgentRoleDraft> drafts;
  final List<_AgentRoleModelOption> options;
  final bool disabled;
  final void Function(String role, String modelEntryId) onAdd;
  final void Function(String role, String modelEntryId) onRemove;
  final void Function(String role, int fromIndex, int toIndex) onMove;

  @override
  Widget build(BuildContext context) {
    final optionById = {for (final option in options) option.id: option};
    return Container(
      key: const ValueKey('agent-roles-section'),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: const Color(0xff151516),
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.account_tree_outlined,
                  size: 17, color: context.tcPalette.muted),
              const SizedBox(width: 8),
              Text(
                'Agent Roles',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 14,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            'Choose ordered model fallbacks for common agent responsibilities. The first usable model is preferred; later entries are fallbacks.',
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: 11,
              height: 1.25,
            ),
          ),
          const SizedBox(height: 12),
          for (final draft in drafts) ...[
            _AgentRoleRow(
              draft: draft,
              options: options,
              optionById: optionById,
              disabled: disabled,
              onAdd: onAdd,
              onRemove: onRemove,
              onMove: onMove,
            ),
            if (draft != drafts.last) const SizedBox(height: 10),
          ],
        ],
      ),
    );
  }
}
```

- [ ] **Step 4: Add the role row widget**

In the same file, after `_AgentRoleRoutingSection`, add:

```dart
class _AgentRoleRow extends StatelessWidget {
  const _AgentRoleRow({
    required this.draft,
    required this.options,
    required this.optionById,
    required this.disabled,
    required this.onAdd,
    required this.onRemove,
    required this.onMove,
  });

  final _AgentRoleDraft draft;
  final List<_AgentRoleModelOption> options;
  final Map<String, _AgentRoleModelOption> optionById;
  final bool disabled;
  final void Function(String role, String modelEntryId) onAdd;
  final void Function(String role, String modelEntryId) onRemove;
  final void Function(String role, int fromIndex, int toIndex) onMove;

  @override
  Widget build(BuildContext context) {
    final selected = draft.modelEntryIds
        .map((id) => optionById[id] ??
            _AgentRoleModelOption(
              id: id,
              label: 'Missing model: $id',
              enabled: false,
              missing: true,
            ))
        .toList();
    final available = options
        .where((option) => !draft.modelEntryIds.contains(option.id))
        .toList();
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: const Color(0xff101011),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: context.tcPalette.line.withValues(alpha: 0.7)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              SizedBox(
                width: 112,
                child: Text(
                  draft.label,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  selected.isEmpty
                      ? 'No fallback models configured'
                      : '${selected.length} fallback ${selected.length == 1 ? 'model' : 'models'}',
                  style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
                ),
              ),
              _AgentRoleAddButton(
                role: draft.role,
                available: available,
                disabled: disabled || available.isEmpty,
                onAdd: onAdd,
              ),
            ],
          ),
          if (selected.isNotEmpty) ...[
            const SizedBox(height: 8),
            for (var i = 0; i < selected.length; i++)
              _AgentRoleSelectedModel(
                role: draft.role,
                option: selected[i],
                index: i,
                count: selected.length,
                disabled: disabled,
                onRemove: onRemove,
                onMove: onMove,
              ),
          ],
        ],
      ),
    );
  }
}
```

- [ ] **Step 5: Add selected-model and add-menu widgets**

After `_AgentRoleRow`, add:

```dart
class _AgentRoleAddButton extends StatelessWidget {
  const _AgentRoleAddButton({
    required this.role,
    required this.available,
    required this.disabled,
    required this.onAdd,
  });

  final String role;
  final List<_AgentRoleModelOption> available;
  final bool disabled;
  final void Function(String role, String modelEntryId) onAdd;

  @override
  Widget build(BuildContext context) {
    return PopupMenuButton<String>(
      key: ValueKey('agent-role-add-$role'),
      tooltip: 'Add model fallback',
      enabled: !disabled,
      color: context.tcPalette.surface,
      onSelected: (id) => onAdd(role, id),
      itemBuilder: (context) => [
        for (final option in available)
          PopupMenuItem(
            value: option.id,
            child: Text(
              option.enabled ? option.label : '${option.label} (disabled)',
              overflow: TextOverflow.ellipsis,
            ),
          ),
      ],
      child: Icon(Icons.add_circle_outline,
          size: 18, color: disabled ? context.tcPalette.muted : tcBlue),
    );
  }
}

class _AgentRoleSelectedModel extends StatelessWidget {
  const _AgentRoleSelectedModel({
    required this.role,
    required this.option,
    required this.index,
    required this.count,
    required this.disabled,
    required this.onRemove,
    required this.onMove,
  });

  final String role;
  final _AgentRoleModelOption option;
  final int index;
  final int count;
  final bool disabled;
  final void Function(String role, String modelEntryId) onRemove;
  final void Function(String role, int fromIndex, int toIndex) onMove;

  @override
  Widget build(BuildContext context) {
    final color = option.missing
        ? tcRed
        : option.enabled
            ? context.tcPalette.text
            : context.tcPalette.muted;
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      child: Row(
        children: [
          Text('${index + 1}.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 11)),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              option.enabled || option.missing ? option.label : '${option.label} (disabled)',
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: color, fontSize: 12),
            ),
          ),
          IconButton(
            tooltip: 'Move fallback up',
            visualDensity: VisualDensity.compact,
            onPressed: disabled || index == 0
                ? null
                : () => onMove(role, index, index - 1),
            icon: const Icon(Icons.arrow_upward, size: 14),
          ),
          IconButton(
            tooltip: 'Move fallback down',
            visualDensity: VisualDensity.compact,
            onPressed: disabled || index == count - 1
                ? null
                : () => onMove(role, index, index + 1),
            icon: const Icon(Icons.arrow_downward, size: 14),
          ),
          IconButton(
            tooltip: 'Remove fallback',
            visualDensity: VisualDensity.compact,
            onPressed: disabled ? null : () => onRemove(role, option.id),
            icon: const Icon(Icons.close, size: 14),
          ),
        ],
      ),
    );
  }
}
```

- [ ] **Step 6: Update the widget fixture with role-ready models**

In `_ProviderManagerSettingsClient._settingsBody()`, replace the empty `agentModelRouting` and `models` maps with:

```dart
        'agentModelRouting': {
          'enabled': false,
          'defaultProfile': 'balanced',
          'localFirst': true,
          'responsibilities': {
            'implement': ['local-qwen3-coder'],
            'review': ['missing-model'],
            'custom-role': ['custom-model'],
          },
        },
```

and:

```dart
        'models': {
          'local-qwen3-coder': {
            'provider': 'local',
            'model': 'qwen3-coder',
            'enabled': true,
            'capabilities': ['tool_call'],
          },
          'anthropic-claude-sonnet-4-20250514': {
            'provider': 'anthropic',
            'model': 'claude-sonnet-4-20250514',
            'enabled': true,
            'capabilities': ['tool_call'],
          },
        },
```

- [ ] **Step 7: Run the Provider Manager role save test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'provider manager saves agent role fallbacks and enables routing'
```

Expected: PASS. If the popup item is offscreen, add `await tester.ensureVisible(find.byKey(const ValueKey('agent-role-add-review')).first);` immediately before tapping the add button.

- [ ] **Step 8: Commit the rendered role editor**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart clients/flutter/tastecode_ui/test/widget_test.dart && git commit -m "feat: add provider manager agent roles section"
```

Expected: commit succeeds with the Provider Manager UI and widget fixture changes.

---

### Task 4: Cover Reorder, Remove, and Disable Semantics

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart` only if tests reveal behavior gaps.

- [x] **Step 1: Add a reorder widget test**

Add this test after the role save test:

```dart
testWidgets('provider manager saves reordered agent role fallbacks',
    (tester) async {
  final client = _ProviderManagerSettingsClient();
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await tester.tap(find.text('Provider Manager').first);
  await pumpUiTick(tester);

  await tester.tap(find.byKey(const ValueKey('agent-role-add-implement')).first);
  await pumpUiTick(tester);
  await tester.tap(find.text('Anthropic · claude-sonnet-4-20250514').last);
  await pumpUiTick(tester);

  await tester.tap(find.byTooltip('Move fallback up').last);
  await pumpUiTick(tester);
  await tester.tap(find.text('Save providers'));
  await pumpUiTick(tester);

  final settings = client.lastSettingsPost!['settings'] as Map<String, dynamic>;
  final routing = settings['agentModelRouting'] as Map<String, dynamic>;
  final responsibilities = routing['responsibilities'] as Map<String, dynamic>;
  expect(responsibilities['implement'], [
    'anthropic-claude-sonnet-4-20250514',
    'local-qwen3-coder',
  ]);
});
```

- [x] **Step 2: Run the reorder test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'provider manager saves reordered agent role fallbacks'
```

Expected: PASS. If it fails because the wrong up-arrow is tapped, add keys to `_AgentRoleSelectedModel` icon buttons:

```dart
key: ValueKey('agent-role-move-up-$role-${option.id}'),
```

and tap `find.byKey(const ValueKey('agent-role-move-up-implement-anthropic-claude-sonnet-4-20250514'))`.

- [x] **Step 3: Add a clear-managed-roles widget test**

Add this test after the reorder test:

```dart
testWidgets('provider manager disables routing when all managed and unmanaged roles are cleared',
    (tester) async {
  final client = _ProviderManagerSettingsClient(includeUnmanagedRole: false);
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await tester.tap(find.text('Provider Manager').first);
  await pumpUiTick(tester);

  await tester.tap(find.byTooltip('Remove fallback').first);
  await pumpUiTick(tester);
  await tester.tap(find.byTooltip('Remove fallback').first);
  await pumpUiTick(tester);
  await tester.tap(find.text('Save providers'));
  await pumpUiTick(tester);

  final settings = client.lastSettingsPost!['settings'] as Map<String, dynamic>;
  final routing = settings['agentModelRouting'] as Map<String, dynamic>;
  expect(routing['enabled'], isFalse);
  expect(routing.containsKey('responsibilities'), isFalse);
  expect(routing['defaultProfile'], 'balanced');
});
```

- [x] **Step 4: Update the fixture constructor for unmanaged-role scenarios**

Change `_ProviderManagerSettingsClient` to accept an option:

```dart
class _ProviderManagerSettingsClient extends _ChatHistoryClient {
  _ProviderManagerSettingsClient({this.includeUnmanagedRole = true});

  final bool includeUnmanagedRole;
  Map<String, dynamic>? lastSettingsPost;
```

Inside `_settingsBody()`, create responsibilities before returning the map:

```dart
    final responsibilities = <String, Object?>{
      'implement': ['local-qwen3-coder'],
      'review': ['missing-model'],
      if (includeUnmanagedRole) 'custom-role': ['custom-model'],
    };
```

Then set:

```dart
          'responsibilities': responsibilities,
```

- [x] **Step 5: Run the clear-managed-roles test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'provider manager disables routing when all managed and unmanaged roles are cleared'
```

Expected: PASS. If the first remove tap removes the same role but the second button is not settled, add `await pumpUiTick(tester);` one more time between removal taps.

- [x] **Step 6: Add a preservation test for unmanaged mappings**

Add this test after the clear-managed-roles test:

```dart
testWidgets('provider manager preserves unmanaged roles when managed roles are cleared',
    (tester) async {
  final client = _ProviderManagerSettingsClient();
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await tester.tap(find.text('Provider Manager').first);
  await pumpUiTick(tester);

  await tester.tap(find.byTooltip('Remove fallback').first);
  await pumpUiTick(tester);
  await tester.tap(find.byTooltip('Remove fallback').first);
  await pumpUiTick(tester);
  await tester.tap(find.text('Save providers'));
  await pumpUiTick(tester);

  final settings = client.lastSettingsPost!['settings'] as Map<String, dynamic>;
  final routing = settings['agentModelRouting'] as Map<String, dynamic>;
  expect(routing['enabled'], isFalse);
  expect(routing['responsibilities'], {
    'custom-role': ['custom-model'],
  });
});
```

- [x] **Step 7: Run the unmanaged preservation test and adjust expectation if needed**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'provider manager preserves unmanaged roles when managed roles are cleared'
```

Expected: PASS with `enabled` preserving the fixture's existing false value because unmanaged mappings remain. If a future fixture sets existing `enabled` true, the assertion should expect true; the product rule is to preserve existing enabled state when only unmanaged mappings remain.

- [x] **Step 8: Run all Provider Manager widget tests touched in this plan**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'provider manager'
```

Expected: PASS for Provider Manager tests. Existing unrelated widget tests are not part of this task.

- [x] **Step 9: Commit behavior coverage**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/test/widget_test.dart clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart && git commit -m "test: cover provider manager role fallback editing"
```

Expected: commit succeeds. If `provider_settings_panel.dart` did not change in this task, omit it from `git add`.

---

### Task 5: Run Broad Validation and Add Go Preservation Coverage Only if Needed

**Files:**
- Inspect: `go/internal/webui/server_test.go`
- Inspect: `go/internal/runtime/modelrouting` tests
- Modify Go tests only if no existing test preserves `agentModelRouting.responsibilities` through settings save/load.

- [x] **Step 1: Search existing Go tests for agent model routing preservation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && rg -n "agentModelRouting|responsibilities|model_route_preview|modelRoutePreview" go/internal
```

Expected: existing route-preview and/or settings tests are listed. If there is already a settings POST test that proves arbitrary `agentModelRouting` maps are saved and returned, no Go test change is needed.

- [x] **Step 2: Add a Go settings preservation test if search shows no coverage**

If no Go test covers settings preservation, add this test to the nearest existing settings test file, likely `go/internal/webui/server_test.go`, adapting only helper names to the local test harness:

```go
func TestSettingsSavePreservesAgentModelRoutingResponsibilities(t *testing.T) {
	t.Parallel()

	// Use the existing webui test server/setup helper in this file.
	server, cleanup := newTestServer(t)
	defer cleanup()

	body := map[string]any{
		"settings": map[string]any{
			"teamAgent": map[string]any{},
			"monitor": map[string]any{},
			"tailscale": map[string]any{},
			"providers": map[string]any{},
			"models": map[string]any{},
			"performance": map[string]any{},
			"agentModelRouting": map[string]any{
				"enabled": true,
				"defaultProfile": "balanced",
				"responsibilities": map[string]any{
					"implement": []any{"anthropic-sonnet", "openai-gpt-4-1"},
					"custom-role": []any{"local-qwen"},
				},
			},
		},
	}

	posted := postJSON(t, server.URL+"/api/settings", body)
	settings := posted["settings"].(map[string]any)
	routing := settings["agentModelRouting"].(map[string]any)
	if routing["enabled"] != true {
		t.Fatalf("enabled = %v, want true", routing["enabled"])
	}
	if routing["defaultProfile"] != "balanced" {
		t.Fatalf("defaultProfile = %v, want balanced", routing["defaultProfile"])
	}
	responsibilities := routing["responsibilities"].(map[string]any)
	implement := responsibilities["implement"].([]any)
	if diff := cmp.Diff([]any{"anthropic-sonnet", "openai-gpt-4-1"}, implement); diff != "" {
		t.Fatalf("implement responsibilities mismatch (-want +got):\n%s", diff)
	}
}
```

Use existing helper names in `server_test.go`; do not introduce a second test server framework if the file already has one.

- [x] **Step 3: Run Go tests if a Go test was added**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui ./internal/runtime/modelrouting
```

Expected: PASS. If no Go test was added, skip this command in this task and rely on the final broad Go command in Step 5.

- [x] **Step 4: Run Flutter focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'agent' && flutter test test/widget_test.dart --plain-name 'provider manager'
```

Expected: PASS.

- [x] **Step 5: Run analyzer and broad Go package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui ./internal/runtime ./internal/tools ./internal/plugin
```

Expected: PASS. If unrelated pre-existing failures appear, record the exact failing test names and continue only after confirming they are unrelated to Provider Manager role routing.

- [x] **Step 6: Commit final validation or Go test changes**

If Go tests were added, run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/server_test.go go/internal/runtime/modelrouting && git commit -m "test: preserve agent role routing settings"
```

If no Go files changed and all validation passed, run:

```bash
cd /Users/dev/autobytaste/taste-code && git status --short
```

Expected: no uncommitted files from this plan, or only unrelated pre-existing workspace changes.

---

## Self-Review

**Spec coverage:**
- Dedicated Provider Manager Agent Roles section: Task 3.
- Curated v1 role list only: Task 2 constants and Task 3 rendering.
- Ordered fallback lists: Task 3 UI plus Task 4 reorder test.
- Persist to `agentModelRouting.responsibilities`: Task 2 merge/save and Task 2 widget test.
- Auto-enable when managed role is non-empty: Task 2 merge helper and widget assertion.
- Disable only when managed and unmanaged mappings are empty: Task 4 clear test.
- Preserve unrelated routing fields: Task 1 serialization test and Task 2 merge helper.
- Preserve unmanaged responsibility keys: Task 2 merge helper and Task 4 preservation test.
- Missing/disabled model visibility: Task 3 option helpers and Task 2 widget assertion for `Missing model: missing-model`.
- Runtime router remains source of truth: Task 5 limits Go work to preservation coverage and does not alter routing behavior.

**Placeholder scan:** This plan contains exact file paths, concrete test code, concrete helper code, and exact commands. It avoids broad instructions without snippets for code-changing steps.

**Type consistency:** Role drafts use `List<_AgentRoleDraft>`, model choices use `_AgentRoleModelOption`, save callbacks pass `(providers, models, agentModelRouting)`, and merge helpers accept `Map<String, dynamic>` matching `WorkspaceSettingsBody.agentModelRouting`.
