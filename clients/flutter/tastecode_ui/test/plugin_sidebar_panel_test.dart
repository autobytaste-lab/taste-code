import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

PluginSummaryItem _pluginFixture({
  String id = 'video',
  String name = 'Video',
  String state = 'ready',
  String lastError = '',
  Map<String, Object?> mcp = const {},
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
    'mcp': mcp,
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

Widget _panelHost(Widget child, {Size size = const Size(420, 720)}) {
  return MaterialApp(
    home: MediaQuery(
      data: MediaQueryData(size: size),
      child: Scaffold(
        backgroundColor: Colors.black,
        body: SizedBox(width: size.width, height: size.height, child: child),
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

      await tester.pumpWidget(_panelHost(PluginWorkflowPanel(
        item: item,
        onRunAction: (plugin, tab, action, input) async {
          calls.add('${plugin.id}:${tab.id}:${action.id}:$input');
        },
      )));

      expect(find.byKey(ValueKey('plugin-sidebar-body-${item.key}')),
          findsOneWidget);
      expect(find.byKey(ValueKey('plugin-dashboard-status-${item.key}')),
          findsOneWidget);
      expect(
          find.byKey(ValueKey('plugin-dashboard-primary-actions-${item.key}')),
          findsOneWidget);
      expect(find.byKey(ValueKey('plugin-section-inputs-${item.key}')),
          findsOneWidget);
      expect(find.byKey(ValueKey('plugin-section-advanced-${item.key}')),
          findsOneWidget);
      expect(find.text('Status'), findsOneWidget);
      expect(find.text('Inputs'), findsOneWidget);
      expect(find.text('Advanced'), findsOneWidget);
      expect(find.widgetWithText(ElevatedButton, 'Render'), findsOneWidget);
      expect(find.widgetWithText(OutlinedButton, 'Copy'), findsOneWidget);

      await tester.enterText(
          find.byKey(ValueKey('plugin-sidebar-input-${item.key}')),
          'make it compact');
      await tester.tap(find.widgetWithText(ElevatedButton, 'Render'));
      await tester.pump();
      await tester.pump();

      expect(calls, ['video:studio:render:make it compact']);
    });

    testWidgets(
        'passes assistant workflow execution metadata when action is tapped',
        (tester) async {
      final plugin = _pluginFixture(actions: const [
        {
          'id': 'issue-plan',
          'label': 'Issue Plan',
          'action': 'issue_plan',
          'execution': 'assistant_workflow',
          'primary': true,
        },
      ]);
      final item = pluginRightSidebarTabs([plugin]).single;
      final executions = <String>[];

      await tester.pumpWidget(_panelHost(PluginWorkflowPanel(
        item: item,
        onRunAction: (plugin, tab, action, input) async {
          executions.add(pluginRightSidebarActionExecution(tab, action));
        },
      )));

      await tester.enterText(
          find.byKey(ValueKey('plugin-sidebar-input-${item.key}')),
          'autobytaste/taste-code issue 123');
      await tester.tap(find.widgetWithText(ElevatedButton, 'Issue Plan'));
      await tester.pump();
      await tester.pump();

      expect(executions, [pluginActionExecutionAssistantWorkflow]);
    });

    testWidgets('keeps advanced details collapsed until opened',
        (tester) async {
      final plugin = _pluginFixture();
      final item = pluginRightSidebarTabs([plugin]).single;

      await tester.pumpWidget(_panelHost(PluginWorkflowPanel(
        item: item,
        onRunAction: (plugin, tab, action, input) async {},
      )));

      expect(find.textContaining('Runs through'), findsNothing);
      await tester.tap(find.text('Advanced'));
      await tester.pumpAndSettle();
      expect(find.textContaining('Runs through Video plugin tool `video`.'),
          findsOneWidget);
    });

    testWidgets('shows compact failed status and retryable action',
        (tester) async {
      final plugin = _pluginFixture(
          state: 'failed', lastError: 'permission denied while writing output');
      final item = pluginRightSidebarTabs([plugin]).single;

      await tester.pumpWidget(_panelHost(PluginWorkflowPanel(
        item: item,
        onRunAction: (plugin, tab, action, input) async {},
      )));

      expect(find.textContaining('Failed'), findsOneWidget);
      expect(find.textContaining('permission denied'), findsOneWidget);
      expect(find.widgetWithText(ElevatedButton, 'Render'), findsOneWidget);
    });

    testWidgets('disables actions while one action is running', (tester) async {
      final plugin = _pluginFixture();
      final item = pluginRightSidebarTabs([plugin]).single;
      final completer = Completer<void>();

      await tester.pumpWidget(_panelHost(PluginWorkflowPanel(
        item: item,
        onRunAction: (plugin, tab, action, input) => completer.future,
      )));

      await tester.tap(find.widgetWithText(ElevatedButton, 'Render'));
      await tester.pump();

      final copyButton = tester
          .widget<OutlinedButton>(find.widgetWithText(OutlinedButton, 'Copy'));
      expect(copyButton.onPressed, isNull);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      completer.complete();
      await tester.pumpAndSettle();
      final enabledCopyButton = tester
          .widget<OutlinedButton>(find.widgetWithText(OutlinedButton, 'Copy'));
      expect(enabledCopyButton.onPressed, isNotNull);
    });

    testWidgets('summarizes plugin MCP servers that need secrets',
        (tester) async {
      final plugin = _pluginFixture(mcp: {
        'declaredCount': 2,
        'readyCount': 1,
        'blockedCount': 1,
        'failedCount': 0,
      });
      final item = pluginRightSidebarTabs([plugin]).single;

      await tester.pumpWidget(_panelHost(PluginWorkflowPanel(
        item: item,
        onRunAction: (plugin, tab, action, input) async {},
      )));

      expect(find.byKey(ValueKey('plugin-mcp-summary-${item.key}')),
          findsOneWidget);
      expect(find.text('MCP servers'), findsOneWidget);
      expect(find.text('1 need secrets'), findsOneWidget);
    });

    testWidgets('summarizes ready plugin MCP servers', (tester) async {
      final plugin = _pluginFixture(mcp: {
        'declaredCount': 2,
        'readyCount': 2,
        'blockedCount': 0,
        'failedCount': 0,
      });
      final item = pluginRightSidebarTabs([plugin]).single;

      await tester.pumpWidget(_panelHost(PluginWorkflowPanel(
        item: item,
        onRunAction: (plugin, tab, action, input) async {},
      )));

      expect(find.text('MCP servers'), findsOneWidget);
      expect(find.text('2/2 ready'), findsOneWidget);
    });

    test('parses AutoByTaste plugin tab and actions as a workflow panel', () {
      final plugin = PluginSummaryItem.fromJson({
        'id': 'AutoByTaste@bundled',
        'name': 'AutoByTaste',
        'version': '5.1.0',
        'description': 'AutoByTaste software-development skills.',
        'kind': 'bundled',
        'enabled': true,
        'state': 'ready',
        'lastError': '',
        'toolCount': 1,
        'root': '/tmp/AutoByTaste',
        'ui': {
          'rightSidebarTabs': [
            {
              'id': 'AutoByTaste',
              'title': 'AutoByTaste',
              'icon': 'bolt',
              'description': 'Load AutoByTaste skills and workflows.',
              'renderer': 'workflowPanel',
              'tool': 'AutoByTaste',
              'inputLabel': 'Requirement',
              'inputHint': 'Example: make sign-in easier for customers',
              'defaultOpen': true,
              'actions': [
                {
                  'id': 'transformer',
                  'label': 'Transformer',
                  'action': 'transformer',
                  'primary': true,
                },
                {
                  'id': 'bootstrap',
                  'label': 'Bootstrap',
                  'action': 'bootstrap',
                },
                {
                  'id': 'guide',
                  'label': 'Guide',
                  'action': 'guide',
                },
                {
                  'id': 'status',
                  'label': 'Status',
                  'action': 'status',
                },
              ],
            },
          ],
        },
      });

      expect(plugin.hasRightSidebarTabs, isTrue);
      final tab = plugin.ui.rightSidebarTabs.single;

      expect(tab.id, 'AutoByTaste');
      expect(tab.title, 'AutoByTaste');
      expect(tab.tool, 'AutoByTaste');
      expect(tab.inputLabel, 'Requirement');
      expect(tab.defaultOpen, isTrue);
      expect(tab.actions.map((action) => action.id), [
        'transformer',
        'bootstrap',
        'guide',
        'status',
      ]);
      expect(tab.actions.first.primary, isTrue);
      expect(isDedicatedAutoByTastePluginTab(plugin, tab), isTrue);
      expect(pluginRightSidebarTabs([plugin]), isEmpty);
      expect(
        pluginRightSidebarActionExecution(
          tab,
          tab.actions.first,
        ),
        pluginActionExecutionAssistantWorkflow,
      );
    });

    test('AutoByTaste workflow prompt uses plugin tool rather than MCP guidance',
        () {
      final plugin = PluginSummaryItem.fromJson({
        'id': 'AutoByTaste@bundled',
        'name': 'AutoByTaste',
        'version': '5.1.0',
        'description': 'AutoByTaste software-development skills.',
        'kind': 'bundled',
        'enabled': true,
        'state': 'ready',
        'lastError': '',
        'toolCount': 1,
        'root': '/tmp/AutoByTaste',
        'ui': {
          'rightSidebarTabs': [
            {
              'id': 'AutoByTaste',
              'title': 'AutoByTaste',
              'renderer': 'workflowPanel',
              'tool': 'AutoByTaste',
              'actions': [
                {
                  'id': 'transformer',
                  'label': 'Transformer',
                  'action': 'transformer',
                  'primary': true,
                },
              ],
            },
          ],
        },
      });
      final tab = plugin.ui.rightSidebarTabs.single;
      final action = tab.actions.single;

      final prompt = pluginSidebarAssistantWorkflowPrompt(
        plugin: plugin,
        tab: tab,
        action: action,
        input: 'verify plugin tabs',
      );

      expect(prompt, contains('- Tool: AutoByTaste'));
      expect(prompt, contains('- Action: transformer'));
      expect(prompt, contains('Use the AutoByTaste plugin tool'));
      expect(prompt, contains('verify plugin tabs'));
      expect(prompt, isNot(contains('Discover available MCP tools')));
      expect(prompt, isNot(contains('repository data')));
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
          find.text('Very Long Studio Tab Title That Should Truncate'));
      final subtitleFinder = find.textContaining(
          'Very Long Plugin Name That Should Not Wrap In The Header');
      final subtitle = tester.widget<Text>(subtitleFinder);
      expect(title.maxLines, 1);
      expect(title.overflow, TextOverflow.ellipsis);
      expect(subtitle.maxLines, 1);
      expect(subtitle.overflow, TextOverflow.ellipsis);
    });
  });
}
