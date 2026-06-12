# Plugin Right-Panel Compact Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a reusable compact dashboard layout for existing plugin right-panel tabs so mixed plugin content is easy to use in limited desktop space.

**Architecture:** Extract plugin-specific right-panel body widgets out of the large `review_panel.dart` into a focused `plugin_sidebar_panel.dart` part. Implement compact header, primary actions, and collapsible `Inputs`, `Status`, and `Advanced` sections without changing the plugin manifest API. Add widget tests that verify compact layout structure, button behavior, collapsed advanced details, busy state, and long-label truncation affordances.

**Tech Stack:** Flutter, Dart, `flutter_test`, existing TasteCode UI part-library structure in `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`.

---

## Scope Check

This plan implements the approved design spec at `docs/AutoByTaste/specs/2026-05-12-plugin-right-panel-compact-layout-design.md`. The spec is a single subsystem: the visual layout of existing plugin right-panel tabs. It explicitly excludes a new plugin API/schema, mobile-first behavior, new runtime command types, and a full right-panel tab strip redesign.

## File Structure

- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
  - Add a `part 'components/plugin_sidebar_panel.dart';` line so the new focused widget file can access existing private UI helpers and constants.
- Create: `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`
  - Own all plugin right-panel dashboard widgets: header, primary action row, compact sections, empty/status text, input field, advanced details, and action button styling.
  - Keep the public behavior behind existing private widget names used by `_ReviewPanel`: `PluginSidebarHeader`, `PluginWorkflowPanel`, `PluginActionSubTabs`, and `PluginActionButton`.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Remove the plugin widget block after moving it to `plugin_sidebar_panel.dart`.
  - Keep plugin binding/helpers in this file: `PluginRightSidebarTabBinding`, `pluginRightSidebarTabs`, `pluginTabUseCase`, `pluginTabGuide`, `pluginSidebarIcon`, and mode selection helpers.
- Create: `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`
  - Widget tests for compact dashboard behavior using exported `main.dart` types and helper builders.
- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
  - No functional changes planned. Run it as a regression suite because plugin tab mode selection and AutoByTaste filtering are adjacent behavior.

## Verification Commands

Run Flutter commands from the Flutter package directory:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/plugin_sidebar_panel_test.dart
flutter test test/right_panel_tabs_test.dart
flutter test test/plugin_sidebar_panel_test.dart test/right_panel_tabs_test.dart
```

Expected final result: all listed tests pass.

Implementation verification completed:
- `flutter test test/plugin_sidebar_panel_test.dart` passed.
- `flutter test test/right_panel_tabs_test.dart` passed.
- `flutter test --concurrency=1 test/runtime_models_test.dart test/plugin_sidebar_panel_test.dart` passed.
- `flutter analyze` passed.

---

### Task 1: Add Widget Tests for Compact Plugin Dashboard

**Files:**
- Create: `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`

- [x] **Step 1: Create the failing widget test file**

Write this complete file to `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

PluginSummaryItem _pluginFixture({
  String id = 'video',
  String name = 'Video',
  String state = 'ready',
  String lastError = '',
  List<Map<String, Object?>> actions = const [
    {
      'id': 'render',
      'label': 'Render',
      'description': 'Render a short vertical clip.',
      'action': 'render',
      'primary': true,
    },
    {
      'id': 'copy',
      'label': 'Copy',
      'description': 'Copy the render prompt.',
      'action': 'copy',
      'primary': false,
    },
  ],
}) {
  return PluginSummaryItem.fromJson({
    'id': id,
    'name': name,
    'version': '1.0.0',
    'description': 'Create compact media workflows.',
    'kind': 'builtin',
    'enabled': true,
    'state': state,
    'lastError': lastError,
    'toolCount': 2,
    'root': '/tmp/plugin',
    'ui': {
      'rightSidebarTabs': [
        {
          'id': 'studio',
          'title': 'Studio',
          'icon': 'video',
          'description': 'Create clips, inspect status, and review outputs.',
          'renderer': 'workflowPanel',
          'tool': 'video',
          'inputLabel': 'Request',
          'inputHint': 'Describe the clip',
          'defaultOpen': true,
          'actions': actions,
        },
      ],
    },
  });
}

Widget _panelHost(
  Widget child, {
  Size size = const Size(420, 720),
}) {
  return MaterialApp(
    home: MediaQuery(
      data: MediaQueryData(size: size),
      child: Scaffold(
        backgroundColor: Colors.black,
        body: SizedBox(
          width: size.width,
          height: size.height,
          child: child,
        ),
      ),
    ),
  );
}

void main() {
  group('plugin right-sidebar compact dashboard', () {
    testWidgets('renders compact sections and primary actions', (tester) async {
      final plugin = _pluginFixture();
      final item = pluginRightSidebarTabs([plugin]).single;
      final calls = <String>[];

      await tester.pumpWidget(
        _panelHost(
          PluginWorkflowPanel(
            item: item,
            onRunAction: (plugin, tab, action, input) async {
              calls.add('${plugin.id}:${tab.id}:${action.id}:$input');
            },
          ),
        ),
      );

      expect(find.byKey(ValueKey('plugin-sidebar-body-${item.key}')), findsOneWidget);
      expect(find.byKey(ValueKey('plugin-dashboard-status-${item.key}')), findsOneWidget);
      expect(find.byKey(ValueKey('plugin-dashboard-primary-actions-${item.key}')), findsOneWidget);
      expect(find.byKey(ValueKey('plugin-section-inputs-${item.key}')), findsOneWidget);
      expect(find.byKey(ValueKey('plugin-section-advanced-${item.key}')), findsOneWidget);
      expect(find.text('Status'), findsOneWidget);
      expect(find.text('Inputs'), findsOneWidget);
      expect(find.text('Advanced'), findsOneWidget);
      expect(find.widgetWithText(ElevatedButton, 'Render'), findsOneWidget);
      expect(find.widgetWithText(OutlinedButton, 'Copy'), findsOneWidget);

      await tester.enterText(
        find.byKey(ValueKey('plugin-sidebar-input-${item.key}')),
        'make it compact',
      );
      await tester.tap(find.widgetWithText(ElevatedButton, 'Render'));
      await tester.pump();
      await tester.pump();

      expect(calls, ['video:studio:render:make it compact']);
    });

    testWidgets('keeps advanced details collapsed until opened', (tester) async {
      final plugin = _pluginFixture();
      final item = pluginRightSidebarTabs([plugin]).single;

      await tester.pumpWidget(
        _panelHost(
          PluginWorkflowPanel(
            item: item,
            onRunAction: (plugin, tab, action, input) async {},
          ),
        ),
      );

      expect(find.textContaining('Runs through'), findsNothing);
      await tester.tap(find.text('Advanced'));
      await tester.pumpAndSettle();
      expect(find.textContaining('Runs through Video plugin tool `video`.'), findsOneWidget);
    });

    testWidgets('shows compact failed status and retryable action', (tester) async {
      final plugin = _pluginFixture(
        state: 'failed',
        lastError: 'permission denied while writing output',
      );
      final item = pluginRightSidebarTabs([plugin]).single;

      await tester.pumpWidget(
        _panelHost(
          PluginWorkflowPanel(
            item: item,
            onRunAction: (plugin, tab, action, input) async {},
          ),
        ),
      );

      expect(find.textContaining('Failed'), findsOneWidget);
      expect(find.textContaining('permission denied'), findsOneWidget);
      expect(find.widgetWithText(ElevatedButton, 'Render'), findsOneWidget);
    });

    testWidgets('disables actions while one action is running', (tester) async {
      final plugin = _pluginFixture();
      final item = pluginRightSidebarTabs([plugin]).single;
      final completer = Completer<void>();

      await tester.pumpWidget(
        _panelHost(
          PluginWorkflowPanel(
            item: item,
            onRunAction: (plugin, tab, action, input) => completer.future,
          ),
        ),
      );

      await tester.tap(find.widgetWithText(ElevatedButton, 'Render'));
      await tester.pump();

      final copyButton = tester.widget<OutlinedButton>(
        find.widgetWithText(OutlinedButton, 'Copy'),
      );
      expect(copyButton.onPressed, isNull);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      completer.complete();
      await tester.pumpAndSettle();
      final enabledCopyButton = tester.widget<OutlinedButton>(
        find.widgetWithText(OutlinedButton, 'Copy'),
      );
      expect(enabledCopyButton.onPressed, isNotNull);
    });

    testWidgets('header truncates long plugin and tab labels', (tester) async {
      final plugin = _pluginFixture(
        id: 'very-long-plugin-id',
        name: 'Very Long Plugin Name That Should Not Wrap In The Header',
      );
      final tab = plugin.ui.rightSidebarTabs.single;
      final item = PluginRightSidebarTabBinding(
        plugin: plugin,
        tab: PluginRightSidebarTabItem(
          id: tab.id,
          title: 'Very Long Studio Tab Title That Should Truncate',
          icon: tab.icon,
          description: tab.description,
          renderer: tab.renderer,
          tool: tab.tool,
          inputLabel: tab.inputLabel,
          inputHint: tab.inputHint,
          defaultOpen: tab.defaultOpen,
          actions: tab.actions,
        ),
        key: pluginRightSidebarTabKey(plugin, tab),
      );

      await tester.pumpWidget(_panelHost(PluginSidebarHeader(item: item)));

      final title = tester.widget<Text>(
        find.text('Very Long Studio Tab Title That Should Truncate'),
      );
      final subtitle = tester.widget<Text>(
        find.text('Very Long Plugin Name That Should Not Wrap In The Header'),
      );
      expect(title.maxLines, 1);
      expect(title.overflow, TextOverflow.ellipsis);
      expect(subtitle.maxLines, 1);
      expect(subtitle.overflow, TextOverflow.ellipsis);
    });
  });
}
```

- [x] **Step 2: Add the missing async import to the test**

The previous step intentionally uses `Completer`. Add this import as the first import in `plugin_sidebar_panel_test.dart`:

```dart
import 'dart:async';
```

The import block should become:

```dart
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';
```

- [x] **Step 3: Run the new test and verify it fails before implementation**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/plugin_sidebar_panel_test.dart
```

Expected: FAIL because `_PluginWorkflowPanel` still uses the old layout and does not expose keys such as `plugin-dashboard-status-...`, `plugin-dashboard-primary-actions-...`, `plugin-section-inputs-...`, and `plugin-section-advanced-...`.

- [x] **Step 4: Commit the failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover compact plugin right panel layout"
```

---

### Task 2: Extract Plugin Sidebar Widgets to a Focused Part File

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [x] **Step 1: Add the new part file to the library**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`, insert this line immediately after `part 'components/right_sidebar.dart';`:

```dart
part 'components/plugin_sidebar_panel.dart';
```

The surrounding section should be:

```dart
part 'components/sidebar.dart';
part 'components/right_sidebar.dart';
part 'components/plugin_sidebar_panel.dart';
part 'components/review_panel.dart';
part 'components/terminal_panel.dart';
```

- [x] **Step 2: Create the focused plugin sidebar part with the current widget implementations**

Create `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart` with this content copied from the current plugin widget block:

```dart
part of '../tastecode_ui.dart';

class PluginSidebarHeader extends StatelessWidget {
  const PluginSidebarHeader({required this.item});

  final PluginRightSidebarTabBinding item;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(pluginSidebarIcon(item.tab.icon), size: 16, color: tcBlue),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            item.tab.title,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: tcText,
              fontWeight: tcAppFontWeight,
              fontSize: 14,
            ),
          ),
        ),
        const SizedBox(width: 8),
        Flexible(
          child: Text(
            item.plugin.name,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.end,
            style: const TextStyle(color: tcMuted, fontSize: 12),
          ),
        ),
      ],
    );
  }
}

class PluginWorkflowPanel extends StatefulWidget {
  const PluginWorkflowPanel({
    required this.item,
    required this.onRunAction,
  });

  final PluginRightSidebarTabBinding item;
  final Future<void> Function(
    PluginSummaryItem plugin,
    PluginRightSidebarTabItem tab,
    PluginRightSidebarActionItem action,
    String input,
  ) onRunAction;

  @override
  State<PluginWorkflowPanel> createState() => PluginWorkflowPanelState();
}

class PluginWorkflowPanelState extends State<PluginWorkflowPanel> {
  final _inputController = TextEditingController();
  var _busyActionId = '';
  var _selectedActionId = '';

  @override
  void dispose() {
    _inputController.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant PluginWorkflowPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.item.key != widget.item.key) {
      _busyActionId = '';
      _selectedActionId = '';
      _inputController.clear();
    }
  }

  Future<void> _run(PluginRightSidebarActionItem action) async {
    setState(() => _busyActionId = action.id);
    try {
      await widget.onRunAction(
        widget.item.plugin,
        widget.item.tab,
        action,
        _inputController.text,
      );
    } finally {
      if (mounted) {
        setState(() => _busyActionId = '');
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final tab = widget.item.tab;
    final actions = tab.actions.isEmpty
        ? [
            const PluginRightSidebarActionItem(
              id: 'status',
              label: 'Status',
              description: '',
              tool: '',
              action: 'status',
              promptTemplate: '',
              primary: true,
            ),
          ]
        : tab.actions;
    final selectedAction = actions.firstWhere(
      (action) => action.id == _selectedActionId,
      orElse: () => actions.first,
    );
    return ListView(
      key: ValueKey('plugin-sidebar-body-${widget.item.key}'),
      padding: const EdgeInsets.all(16),
      children: [
        if (tab.description.trim().isNotEmpty) ...[
          Text(
            tab.description,
            style: const TextStyle(color: tcMuted, fontSize: 13, height: 1.35),
          ),
          const SizedBox(height: 14),
        ],
        if (actions.length > 1) ...[
          PluginActionSubTabs(
            actions: actions,
            selectedActionId: selectedAction.id,
            onSelected: (id) => setState(() => _selectedActionId = id),
          ),
          const SizedBox(height: 14),
        ],
        Text(
          tab.inputLabel,
          style: const TextStyle(color: tcMuted, fontSize: 12),
        ),
        const SizedBox(height: 6),
        TextField(
          key: ValueKey('plugin-sidebar-input-${widget.item.key}'),
          controller: _inputController,
          minLines: 1,
          maxLines: 4,
          style: const TextStyle(color: tcText, fontSize: 13),
          decoration: InputDecoration(
            hintText: tab.inputHint.trim().isEmpty ? null : tab.inputHint,
            border: const UnderlineInputBorder(),
          ),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 14),
        PluginActionButton(
          action: selectedAction,
          busy: _busyActionId == selectedAction.id,
          disabled: _busyActionId.isNotEmpty,
          onRun: () => unawaited(_run(selectedAction)),
        ),
        if (selectedAction.description.trim().isNotEmpty) ...[
          const SizedBox(height: 8),
          Text(
            selectedAction.description,
            style: const TextStyle(color: tcMuted, fontSize: 12, height: 1.3),
          ),
        ],
        const SizedBox(height: 14),
        Text(
          'Runs through ${widget.item.plugin.name} plugin tool `${tab.tool.isEmpty ? widget.item.plugin.name : tab.tool}`.',
          style: const TextStyle(color: tcMuted, fontSize: 11, height: 1.3),
        ),
      ],
    );
  }
}

class PluginActionSubTabs extends StatelessWidget {
  const PluginActionSubTabs({
    required this.actions,
    required this.selectedActionId,
    required this.onSelected,
  });

  final List<PluginRightSidebarActionItem> actions;
  final String selectedActionId;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (var i = 0; i < actions.length; i += 1) ...[
            if (i > 0) const SizedBox(width: 8),
            ChoiceChip(
              key: ValueKey('plugin-action-subtab-${actions[i].id}'),
              selected: actions[i].id == selectedActionId,
              showCheckmark: false,
              onSelected: (_) => onSelected(actions[i].id),
              label: Text(actions[i].label),
              labelStyle: TextStyle(
                color: actions[i].id == selectedActionId ? tcText : tcMuted,
                fontWeight: tcAppFontWeight,
              ),
              selectedColor: const Color(0xff242426),
              backgroundColor: Colors.transparent,
              side: BorderSide.none,
              shape: const StadiumBorder(),
            ),
          ],
        ],
      ),
    );
  }
}

class PluginActionButton extends StatelessWidget {
  const PluginActionButton({
    required this.action,
    required this.busy,
    required this.disabled,
    required this.onRun,
  });

  final PluginRightSidebarActionItem action;
  final bool busy;
  final bool disabled;
  final VoidCallback onRun;

  @override
  Widget build(BuildContext context) {
    final icon = busy
        ? const SizedBox(
            width: 16,
            height: 16,
            child: CircularProgressIndicator(strokeWidth: 2),
          )
        : Icon(action.primary ? Icons.play_arrow : Icons.playlist_play);
    if (action.primary) {
      return ElevatedButton.icon(
        onPressed: disabled ? null : onRun,
        icon: icon,
        label: Text(action.label),
      );
    }
    return OutlinedButton.icon(
      onPressed: disabled ? null : onRun,
      icon: icon,
      label: Text(action.label),
    );
  }
}
```

- [x] **Step 3: Remove the moved widget block from review_panel.dart**

In `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`, delete the duplicate block beginning with:

```dart
class PluginSidebarHeader extends StatelessWidget {
```

and ending immediately before:

```dart
class _BrowserPanelHeader extends StatelessWidget {
```

Do not remove `pluginTabUseCase`, `pluginTabGuide`, `PluginRightSidebarTabBinding`, `pluginRightSidebarTabs`, or `pluginSidebarIcon`.

- [x] **Step 4: Format extracted files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/tastecode_ui.dart lib/src/components/review_panel.dart lib/src/components/plugin_sidebar_panel.dart
```

Expected: formatter completes and reports the formatted files.

- [x] **Step 5: Run adjacent regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart
```

Expected: PASS. The new compact layout tests may still fail because the layout has not been implemented yet.

- [x] **Step 6: Commit the extraction**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart
git -C /Users/dev/autobytaste/taste-code commit -m "refactor: isolate plugin sidebar panel widgets"
```

---

### Task 3: Implement Compact Dashboard Sections and Primary Action Row

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`

- [x] **Step 1: Replace plugin_sidebar_panel.dart with the compact dashboard implementation**

Replace the full contents of `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart` with:

```dart
part of '../tastecode_ui.dart';

class PluginSidebarHeader extends StatelessWidget {
  const PluginSidebarHeader({required this.item});

  final PluginRightSidebarTabBinding item;

  @override
  Widget build(BuildContext context) {
    final status = _pluginStatusText(item.plugin);
    final statusColor = _pluginStatusColor(item.plugin);
    return SizedBox(
      height: 36,
      child: Row(
        children: [
          Icon(pluginSidebarIcon(item.tab.icon), size: 16, color: tcBlue),
          const SizedBox(width: 8),
          Expanded(
            flex: 3,
            child: Text(
              item.tab.title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: tcText,
                fontWeight: tcAppFontWeight,
                fontSize: 14,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Flexible(
            flex: 2,
            child: Tooltip(
              message: '${item.plugin.name} · $status',
              child: Text(
                '${item.plugin.name} · $status',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.end,
                style: TextStyle(color: statusColor, fontSize: 12),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class PluginWorkflowPanel extends StatefulWidget {
  const PluginWorkflowPanel({
    required this.item,
    required this.onRunAction,
  });

  final PluginRightSidebarTabBinding item;
  final Future<void> Function(
    PluginSummaryItem plugin,
    PluginRightSidebarTabItem tab,
    PluginRightSidebarActionItem action,
    String input,
  ) onRunAction;

  @override
  State<PluginWorkflowPanel> createState() => PluginWorkflowPanelState();
}

class PluginWorkflowPanelState extends State<PluginWorkflowPanel> {
  final _inputController = TextEditingController();
  var _busyActionId = '';
  var _selectedActionId = '';
  var _inputsOpen = true;
  var _statusOpen = true;
  var _advancedOpen = false;

  @override
  void dispose() {
    _inputController.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant PluginWorkflowPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.item.key != widget.item.key) {
      _busyActionId = '';
      _selectedActionId = '';
      _inputController.clear();
      _inputsOpen = true;
      _statusOpen = true;
      _advancedOpen = false;
    }
  }

  Future<void> _run(PluginRightSidebarActionItem action) async {
    setState(() => _busyActionId = action.id);
    try {
      await widget.onRunAction(
        widget.item.plugin,
        widget.item.tab,
        action,
        _inputController.text,
      );
    } finally {
      if (mounted) {
        setState(() => _busyActionId = '');
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final tab = widget.item.tab;
    final actions = _pluginPanelActions(tab);
    final selectedAction = actions.firstWhere(
      (action) => action.id == _selectedActionId,
      orElse: () => actions.first,
    );
    final toolName = tab.tool.isEmpty ? widget.item.plugin.name : tab.tool;
    return ListView(
      key: ValueKey('plugin-sidebar-body-${widget.item.key}'),
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 14),
      children: [
        _PluginCompactStatusCard(
          key: ValueKey('plugin-dashboard-status-${widget.item.key}'),
          item: widget.item,
          busyActionId: _busyActionId,
        ),
        const SizedBox(height: 10),
        _PluginPrimaryActionsRow(
          key: ValueKey('plugin-dashboard-primary-actions-${widget.item.key}'),
          actions: actions,
          busyActionId: _busyActionId,
          onRun: (action) => unawaited(_run(action)),
        ),
        const SizedBox(height: 10),
        if (actions.length > 1) ...[
          PluginActionSubTabs(
            actions: actions,
            selectedActionId: selectedAction.id,
            onSelected: (id) => setState(() => _selectedActionId = id),
          ),
          const SizedBox(height: 10),
        ],
        _PluginCompactSection(
          key: ValueKey('plugin-section-inputs-${widget.item.key}'),
          title: 'Inputs',
          summary: _inputController.text.trim().isEmpty
              ? tab.inputLabel
              : '${_inputController.text.trim().length} chars',
          open: _inputsOpen,
          onToggle: () => setState(() => _inputsOpen = !_inputsOpen),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                tab.inputLabel,
                style: const TextStyle(color: tcMuted, fontSize: 12),
              ),
              const SizedBox(height: 6),
              TextField(
                key: ValueKey('plugin-sidebar-input-${widget.item.key}'),
                controller: _inputController,
                minLines: 1,
                maxLines: 4,
                style: const TextStyle(color: tcText, fontSize: 13),
                decoration: InputDecoration(
                  isDense: true,
                  hintText: tab.inputHint.trim().isEmpty ? null : tab.inputHint,
                  hintStyle: const TextStyle(color: tcMuted),
                  filled: true,
                  fillColor: tcSidebarBackground,
                  contentPadding:
                      const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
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
                    borderSide: const BorderSide(color: tcBlue),
                  ),
                ),
                onChanged: (_) => setState(() {}),
              ),
              if (selectedAction.description.trim().isNotEmpty) ...[
                const SizedBox(height: 8),
                Text(
                  selectedAction.description,
                  style: const TextStyle(
                    color: tcMuted,
                    fontSize: 12,
                    height: 1.3,
                  ),
                ),
              ],
            ],
          ),
        ),
        const SizedBox(height: 8),
        _PluginCompactSection(
          key: ValueKey('plugin-section-status-${widget.item.key}'),
          title: 'Status',
          summary: _pluginStatusText(widget.item.plugin),
          open: _statusOpen,
          onToggle: () => setState(() => _statusOpen = !_statusOpen),
          child: _PluginStatusDetails(item: widget.item),
        ),
        const SizedBox(height: 8),
        _PluginCompactSection(
          key: ValueKey('plugin-section-advanced-${widget.item.key}'),
          title: 'Advanced',
          summary: toolName,
          open: _advancedOpen,
          onToggle: () => setState(() => _advancedOpen = !_advancedOpen),
          child: Text(
            'Runs through ${widget.item.plugin.name} plugin tool `$toolName`.',
            style: const TextStyle(color: tcMuted, fontSize: 11, height: 1.3),
          ),
        ),
      ],
    );
  }
}

class _PluginCompactStatusCard extends StatelessWidget {
  const _PluginCompactStatusCard({
    super.key,
    required this.item,
    required this.busyActionId,
  });

  final PluginRightSidebarTabBinding item;
  final String busyActionId;

  @override
  Widget build(BuildContext context) {
    final busy = busyActionId.isNotEmpty;
    final status = busy ? 'Running…' : _pluginStatusText(item.plugin);
    final color = busy ? tcYellow : _pluginStatusColor(item.plugin);
    final error = item.plugin.lastError.trim();
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: tcSurface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: tcLine),
      ),
      child: Row(
        children: [
          Icon(
            busy ? Icons.hourglass_top : _pluginStatusIcon(item.plugin),
            size: 15,
            color: color,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              error.isEmpty ? status : '$status · $error',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: color,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Text(
            '${item.tab.actions.length} actions',
            style: const TextStyle(color: tcMuted, fontSize: 11),
          ),
        ],
      ),
    );
  }
}

class _PluginPrimaryActionsRow extends StatelessWidget {
  const _PluginPrimaryActionsRow({
    super.key,
    required this.actions,
    required this.busyActionId,
    required this.onRun,
  });

  final List<PluginRightSidebarActionItem> actions;
  final String busyActionId;
  final ValueChanged<PluginRightSidebarActionItem> onRun;

  @override
  Widget build(BuildContext context) {
    final visibleActions = actions.take(4).toList(growable: false);
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        for (final action in visibleActions)
          PluginActionButton(
            action: action,
            busy: busyActionId == action.id,
            disabled: busyActionId.isNotEmpty,
            onRun: () => onRun(action),
          ),
      ],
    );
  }
}

class _PluginCompactSection extends StatelessWidget {
  const _PluginCompactSection({
    super.key,
    required this.title,
    required this.summary,
    required this.open,
    required this.onToggle,
    required this.child,
  });

  final String title;
  final String summary;
  final bool open;
  final VoidCallback onToggle;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Container(
      decoration: BoxDecoration(
        color: tcSurface.withValues(alpha: 0.58),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: tcLine),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InkWell(
            borderRadius: BorderRadius.circular(10),
            onTap: onToggle,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
              child: Row(
                children: [
                  Icon(
                    open ? Icons.keyboard_arrow_down : Icons.keyboard_arrow_right,
                    size: 16,
                    color: tcMuted,
                  ),
                  const SizedBox(width: 6),
                  Text(
                    title,
                    style: const TextStyle(
                      color: tcText,
                      fontSize: 12,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      summary,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      textAlign: TextAlign.end,
                      style: const TextStyle(color: tcMuted, fontSize: 11),
                    ),
                  ),
                ],
              ),
            ),
          ),
          if (open)
            Padding(
              padding: const EdgeInsets.fromLTRB(10, 0, 10, 10),
              child: child,
            ),
        ],
      ),
    );
  }
}

class _PluginStatusDetails extends StatelessWidget {
  const _PluginStatusDetails({required this.item});

  final PluginRightSidebarTabBinding item;

  @override
  Widget build(BuildContext context) {
    final description = item.tab.description.trim();
    final error = item.plugin.lastError.trim();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (description.isNotEmpty)
          Text(
            description,
            style: const TextStyle(color: tcMuted, fontSize: 12, height: 1.3),
          ),
        if (error.isNotEmpty) ...[
          if (description.isNotEmpty) const SizedBox(height: 8),
          Text(
            error,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: tcRed,
              fontSize: 12,
              fontWeight: tcAppFontWeight,
              height: 1.3,
            ),
          ),
        ],
      ],
    );
  }
}

class PluginActionSubTabs extends StatelessWidget {
  const PluginActionSubTabs({
    required this.actions,
    required this.selectedActionId,
    required this.onSelected,
  });

  final List<PluginRightSidebarActionItem> actions;
  final String selectedActionId;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (var i = 0; i < actions.length; i += 1) ...[
            if (i > 0) const SizedBox(width: 8),
            ChoiceChip(
              key: ValueKey('plugin-action-subtab-${actions[i].id}'),
              selected: actions[i].id == selectedActionId,
              showCheckmark: false,
              onSelected: (_) => onSelected(actions[i].id),
              label: Text(actions[i].label),
              labelStyle: TextStyle(
                color: actions[i].id == selectedActionId ? tcText : tcMuted,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
              visualDensity: VisualDensity.compact,
              selectedColor: const Color(0xff242426),
              backgroundColor: Colors.transparent,
              side: BorderSide.none,
              shape: const StadiumBorder(),
            ),
          ],
        ],
      ),
    );
  }
}

class PluginActionButton extends StatelessWidget {
  const PluginActionButton({
    required this.action,
    required this.busy,
    required this.disabled,
    required this.onRun,
  });

  final PluginRightSidebarActionItem action;
  final bool busy;
  final bool disabled;
  final VoidCallback onRun;

  @override
  Widget build(BuildContext context) {
    final icon = busy
        ? const SizedBox(
            width: 14,
            height: 14,
            child: CircularProgressIndicator(strokeWidth: 2),
          )
        : Icon(action.primary ? Icons.play_arrow : Icons.playlist_play, size: 15);
    final label = Text(
      action.label,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
    );
    if (action.primary) {
      return ElevatedButton.icon(
        onPressed: disabled ? null : onRun,
        icon: icon,
        label: label,
        style: ElevatedButton.styleFrom(
          visualDensity: VisualDensity.compact,
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
          textStyle: const TextStyle(fontSize: 12, fontWeight: tcAppFontWeight),
        ),
      );
    }
    return OutlinedButton.icon(
      onPressed: disabled ? null : onRun,
      icon: icon,
      label: label,
      style: OutlinedButton.styleFrom(
        visualDensity: VisualDensity.compact,
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
        textStyle: const TextStyle(fontSize: 12, fontWeight: tcAppFontWeight),
      ),
    );
  }
}

List<PluginRightSidebarActionItem> _pluginPanelActions(
  PluginRightSidebarTabItem tab,
) {
  if (tab.actions.isNotEmpty) {
    return tab.actions;
  }
  return const [
    PluginRightSidebarActionItem(
      id: 'status',
      label: 'Status',
      description: '',
      tool: '',
      action: 'status',
      promptTemplate: '',
      primary: true,
    ),
  ];
}

String _pluginStatusText(PluginSummaryItem plugin) {
  if (plugin.lastError.trim().isNotEmpty) {
    return 'Failed';
  }
  final state = plugin.state.trim();
  if (state.isEmpty) {
    return 'Ready';
  }
  return state[0].toUpperCase() + state.substring(1);
}

Color _pluginStatusColor(PluginSummaryItem plugin) {
  if (plugin.lastError.trim().isNotEmpty) {
    return tcRed;
  }
  final state = plugin.state.trim().toLowerCase();
  if (state.contains('running') || state.contains('busy')) {
    return tcYellow;
  }
  if (state.contains('failed') || state.contains('error')) {
    return tcRed;
  }
  return tcMuted;
}

IconData _pluginStatusIcon(PluginSummaryItem plugin) {
  if (plugin.lastError.trim().isNotEmpty) {
    return Icons.error_outline;
  }
  final state = plugin.state.trim().toLowerCase();
  if (state.contains('running') || state.contains('busy')) {
    return Icons.hourglass_top;
  }
  if (state.contains('failed') || state.contains('error')) {
    return Icons.error_outline;
  }
  return Icons.check_circle_outline;
}
```

- [x] **Step 2: Format the compact dashboard file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/plugin_sidebar_panel.dart test/plugin_sidebar_panel_test.dart
```

Expected: formatter completes successfully.

- [x] **Step 3: Run the compact layout tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/plugin_sidebar_panel_test.dart
```

Expected: PASS.

- [x] **Step 4: Run adjacent right-panel regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/right_panel_tabs_test.dart
```

Expected: PASS.

- [x] **Step 5: Commit the compact dashboard implementation**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add compact plugin right panel dashboard"
```

---

### Task 4: Add Documentation Checklist for Plugin Layout Authors

**Files:**
- Create: `clients/flutter/tastecode_ui/docs/plugin-right-panel-compact-layout.md`
- Test: `docs/AutoByTaste/specs/2026-05-12-plugin-right-panel-compact-layout-design.md`

- [x] **Step 1: Create concise plugin author documentation**

Create `/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/docs/plugin-right-panel-compact-layout.md` with:

```markdown
# Plugin Right-Panel Compact Layout

Plugin right-panel tabs use a compact dashboard layout for desktop right-panel space. The goal is to keep mixed plugin content easy to scan and quick to operate.

## Standard Layout

Use this order unless the plugin has a clear reason to adjust it:

1. Tiny header row: icon, title, one-line state, utility actions.
2. Primary actions row: 1-4 small buttons.
3. Inputs section: compact field(s), open only when user input is useful.
4. Status section: short state and brief description/error.
5. Results section: open after output exists.
6. Logs section: collapsed by default.
7. Advanced section: collapsed by default.

## Button Rules

- Use icon-only buttons only for obvious utilities and always provide tooltips/semantic labels.
- Use icon plus short label for important actions such as `Run`, `Add`, `Open`, or `Copy`.
- Use short text labels for ambiguous actions.
- Keep destructive actions visually distinct and require confirmation when risky.

## Compact State Rules

- Empty: one sentence plus one primary action.
- Loading: one-line progress or disabled/running button state.
- Success: short confirmation plus next action.
- Error: short message plus retry/details actions.

## Review Checklist

A plugin tab follows the compact layout when:

- It fits in the desktop right panel without horizontal scrolling.
- The primary action is visible without scrolling.
- Header status fits on one line.
- Icon-only actions have tooltips and semantic labels.
- Logs and advanced options start collapsed.
- Error state shows a short message plus retry/details actions.
- Keyboard focus reaches header actions, primary actions, sections, and inputs.
- Long plugin names, long result titles, and many actions truncate or collapse gracefully.
```

- [x] **Step 2: Verify documentation references the approved checklist language**

Run:

```bash
rg -n "fits in the desktop right panel|Logs and advanced options start collapsed|Header status fits on one line" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/docs/plugin-right-panel-compact-layout.md /Users/dev/autobytaste/taste-code/docs/AutoByTaste/specs/2026-05-12-plugin-right-panel-compact-layout-design.md
```

Expected: output contains matching checklist lines from both files.

- [x] **Step 3: Commit documentation**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/docs/plugin-right-panel-compact-layout.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: document compact plugin panel layout"
```

---

### Task 5: Final Verification and Cleanup

**Files:**
- Verify: `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Verify: `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`
- Verify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Verify: `clients/flutter/tastecode_ui/docs/plugin-right-panel-compact-layout.md`

- [x] **Step 1: Run formatting on touched Dart files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/tastecode_ui.dart lib/src/components/review_panel.dart lib/src/components/plugin_sidebar_panel.dart test/plugin_sidebar_panel_test.dart test/right_panel_tabs_test.dart
```

Expected: formatter completes without syntax errors.

- [x] **Step 2: Run focused Flutter tests together**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/plugin_sidebar_panel_test.dart test/right_panel_tabs_test.dart
```

Expected: PASS for both focused suites.

- [x] **Step 3: Run static analysis for the Flutter package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no new errors. If existing unrelated warnings appear, record them in the implementation summary and do not expand scope unless they are caused by this change.

- [x] **Step 4: Inspect git diff for scope control**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/docs/plugin-right-panel-compact-layout.md
```

Expected: changes are limited to plugin panel layout extraction/implementation, tests, docs, and the part list.

- [x] **Step 5: Commit final cleanup if needed**

Only run this if Steps 1-4 changed files after previous commits:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/docs/plugin-right-panel-compact-layout.md
git -C /Users/dev/autobytaste/taste-code commit -m "chore: verify compact plugin panel layout"
```

Expected: commit created only if final verification produced cleanup changes.

---

## Plan Self-Review

- Spec coverage: The plan covers the tiny header row, primary action row, collapsible compact sections, compact status/error handling, accessibility-adjacent tooltip/truncation affordances, tests, and docs. It intentionally does not add plugin schema/API, mobile-first behavior, runtime command types, or tab-strip redesign.
- Placeholder scan: No `TBD`, `TODO`, incomplete steps, or unspecified test commands remain.
- Type consistency: Widget names, model names, keys, and test helpers match the current `tastecode_ui.dart` part-library structure and existing `PluginSummaryItem`, `PluginRightSidebarTabItem`, and `PluginRightSidebarActionItem` types.
