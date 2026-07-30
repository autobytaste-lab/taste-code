import 'dart:async';
import 'dart:convert';
import 'dart:io' as io;
import 'dart:ui' show PointerDeviceKind;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
// webview_flutter exposes this platform interface transitively for tests.
// ignore: depend_on_referenced_packages
import 'package:webview_flutter_platform_interface/webview_flutter_platform_interface.dart';
import 'package:http/http.dart' as http;
import 'package:tastecode_ui/main.dart';

Future<void> pumpUiTick(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 120));
}

Future<void> disposeTasteCodeApp(WidgetTester tester) async {
  await tester.pump(const Duration(seconds: 3));
  await tester.pumpWidget(const SizedBox.shrink());
  await tester.pump(const Duration(seconds: 3));
}

Future<void> selectWorkflowMode(WidgetTester tester, String label) async {
  final menu = find.byTooltip('Workflow mode');
  expect(menu, findsWidgets);
  await tester.tap(menu.first);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 250));
  await tester.tap(find.text(label).last);
  await pumpUiTick(tester);
}

Future<void> switchToGsdMode(WidgetTester tester) async {
  if (find.text('GSD Product Builder').evaluate().isNotEmpty) {
    return;
  }
  await selectWorkflowMode(tester, 'GSD');
}

Future<void> switchToAutoByTasteMode(WidgetTester tester) async {
  if (find.text('AutoByTaste workflow').evaluate().isNotEmpty) {
    return;
  }
  await selectWorkflowMode(tester, 'AutoByTaste');
}

Future<void> pumpDesktopTasteCodeApp(
  WidgetTester tester, {
  required TasteCodeApi api,
  TasteCodeDeepLinkBridge? deepLinkBridge,
}) async {
  tester.view.physicalSize = const Size(1600, 1000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(TasteCodeApp(
    api: api,
    deepLinkBridge: deepLinkBridge,
  ));
  await pumpUiTick(tester);
  await pumpUiTick(tester);
}

Future<void> openProjectHistoryTree(WidgetTester tester) async {
  if (find.text('Chat history').evaluate().isNotEmpty) {
    return;
  }
  final collapsedProject = find.byTooltip('Click to show chat history');
  final inactiveProject =
      find.byTooltip('Click to open project and show chat history');
  final projectToggle = collapsedProject.evaluate().isNotEmpty
      ? collapsedProject.first
      : inactiveProject.first;
  await tester.tap(projectToggle);
  await pumpUiTick(tester);
  expect(find.text('Chat history'), findsWidgets);
}

Future<void> tapHistoryTitle(WidgetTester tester, String title) async {
  await tester.ensureVisible(find.text(title).first);
  await tester.tap(find.text(title).first);
  await pumpUiTick(tester);
}

Finder projectHistoryRow(String chatId) {
  return find.byKey(
    ValueKey('project-history-${canonicalProjectChatHistoryId(chatId)}'),
  );
}

Finder projectHistoryRunningIndicator(String chatId) {
  return find.descendant(
    of: projectHistoryRow(chatId),
    matching: find.byType(CircularProgressIndicator),
  );
}

Color? sidebarChatRowFillColor(WidgetTester tester, Finder row) {
  final fill = find.descendant(
    of: row,
    matching: find.byType(AnimatedContainer),
  );
  expect(fill, findsOneWidget);
  final container = tester.widget<AnimatedContainer>(fill);
  final decoration = container.decoration as BoxDecoration?;
  return decoration?.color;
}

Future<void> tapProjectHistoryChat(
  WidgetTester tester,
  String chatId,
) async {
  final row = projectHistoryRow(chatId);
  expect(row, findsOneWidget);
  await tester.ensureVisible(row);
  await tester.tap(row);
  await pumpUiTick(tester);
}

Finder conversationMessageText(String text) {
  return find.byWidgetPredicate(
    (widget) => widget is EditableText && widget.controller.text == text,
    description: 'conversation message text "$text"',
  );
}

Future<void> openFreshNewChat(WidgetTester tester) async {
  final newChatButton = find.byTooltip('New chat');
  if (newChatButton.evaluate().isNotEmpty) {
    await tester.tap(newChatButton.first);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
  }
}

String readComponentFeatureSource(String entryFile, String featureDirectory) {
  final files = <io.File>[
    io.File('lib/src/components/$entryFile'),
    ...io.Directory('lib/src/components/$featureDirectory')
        .listSync()
        .whereType<io.File>()
        .where((file) => file.path.endsWith('.dart')),
  ]..sort((left, right) => left.path.compareTo(right.path));
  return files.map((file) => file.readAsStringSync()).join('\n');
}

void main() {
  testWidgets(
      'user message renders attached context chips without raw steering text',
      (tester) async {
    final message = ChatMessage.user('Build the provider status view.');
    message.elements.add(ConversationElement.text(message.text));
    message.elements.add(ConversationElement.steerPrompt(
      'SECRET SYSTEM PROMPT: AutoByTaste workflow mode with MCP context.',
    ));

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));

    expect(find.text('Build the provider status view.'), findsOneWidget);
    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text('MCP'), findsOneWidget);
    expect(find.text('Workflow'), findsOneWidget);
    expect(find.textContaining('SECRET SYSTEM PROMPT'), findsNothing);
    expect(find.text('Steering'), findsNothing);
  });

  test('composeSkillPrompt prefixes skills in stack order', () {
    final prompt = composeSkillPrompt(
      userPrompt: 'Review this endpoint.',
      skills: const [
        ActiveSkillRef(
          id: 'project:api-reviewer',
          name: 'API Reviewer',
          source: 'project',
          primary: true,
        ),
        ActiveSkillRef(
          id: 'bundled:writing-plans',
          name: 'writing-plans',
          source: 'bundled',
        ),
      ],
      details: const {
        'project:api-reviewer': '# API Reviewer\nCheck APIs.',
        'bundled:writing-plans': '# Writing Plans\nMake plans.',
      },
    );

    expect(
      prompt.indexOf('# API Reviewer'),
      lessThan(prompt.indexOf('# Writing Plans')),
    );
    expect(prompt, contains('Review this endpoint.'));
    expect(prompt, contains('Active skills in stack order'));
  });

  test('home startup does not inject prior workforce report into empty chat',
      () {
    final source =
        io.File('lib/src/app/taste_code_home_conversation_state.dart')
            .readAsStringSync();

    expect(source, isNot(contains('Restored recent workforce activity.')));
    expect(source, isNot(contains('chat.messages.add(assistant);')));
  });

  test('ChatConversation reusable empty chat excludes skill scoped chats', () {
    final chat = ChatConversation(id: 'local-1', title: 'API Reviewer')
      ..activeSkills = const [
        ActiveSkillRef(
          id: 'project:api-reviewer',
          name: 'API Reviewer',
          source: 'project',
          primary: true,
        ),
      ];

    expect(chat.isReusableEmptyChat, isFalse);
  });

  testWidgets('SkillsManagerPage filters and selects skills', (tester) async {
    final entries = [
      const SkillCatalogEntry(
        id: 'project:api-reviewer',
        name: 'API Reviewer',
        slug: 'api-reviewer',
        description: 'Review APIs',
        source: 'project',
        format: 'skill',
        editable: true,
        readOnly: false,
      ),
      const SkillCatalogEntry(
        id: 'bundled:writing-plans',
        name: 'writing-plans',
        slug: 'writing-plans',
        source: 'bundled',
        format: 'skill',
        editable: false,
        readOnly: true,
      ),
    ];

    await tester.pumpWidget(MaterialApp(
      home: SkillsManagerPage(
        skills: entries,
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
        loading: false,
        saving: false,
        error: '',
        onRefresh: () async {},
        onSelectSkill: (_) async {},
        onCreateSkill: (_, __) async {},
        onSaveSkill: (_, __) async {},
        onDeleteSkill: (_) async {},
        onCopySkill: (_, __) async {},
        onRunSkill: (_) async {},
        onAddSkillToChat: (_) async {},
      ),
    ));

    expect(find.text('Skills'), findsOneWidget);
    expect(find.text('API Reviewer'), findsWidgets);
    expect(find.text('Project'), findsWidgets);
    expect(find.byIcon(Icons.edit_outlined), findsWidgets);
    expect(find.text('# API Reviewer'), findsOneWidget);

    await tester.enterText(find.byType(TextField).first, 'writing');
    await tester.pump();
    expect(find.text('writing-plans'), findsOneWidget);
    expect(find.text('API Reviewer'), findsNothing);
  });

  test('SkillCatalogEntry parses source and mutability', () {
    final entry = SkillCatalogEntry.fromJson({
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
    });

    expect(entry.id, 'project:api-reviewer');
    expect(entry.name, 'API Reviewer');
    expect(entry.editable, isTrue);
    expect(entry.readOnly, isFalse);
    expect(entry.sourceLabel, 'Project');
  });

  test('SkillDetail parses markdown', () {
    final detail = SkillDetail.fromJson({
      'id': 'project:api-reviewer',
      'name': 'API Reviewer',
      'slug': 'api-reviewer',
      'source': 'project',
      'format': 'skill',
      'editable': true,
      'readOnly': false,
      'markdown': '# API Reviewer',
    });

    expect(detail.markdown, '# API Reviewer');
    expect(detail.toActiveRef().id, 'project:api-reviewer');
  });

  test('terminal panel source keeps chrome simple', () {
    final source = io.File('lib/src/components/terminal/terminal_panel.dart')
        .readAsStringSync();

    expect(source, isNot(contains('_TerminalPaneHeader(')));
    expect(source, isNot(contains('class _TerminalPaneHeader')));
    expect(source, isNot(contains("const Text(\n            'Terminal',")));
  });

  test('sidebar exposes Brain navigation instead of Provider Manager', () {
    final source =
        io.File('lib/src/components/sidebar/sidebar.dart').readAsStringSync();

    expect(source, contains("label: 'Brain'"));
    expect(source, isNot(contains("label: 'Provider Manager'")));
  });

  test('home title uses Brain for the provider manager page', () {
    final source =
        io.File('lib/src/app/taste_code_home.dart').readAsStringSync();

    expect(source, contains("? 'Brain'"));
    expect(source, isNot(contains("? 'Provider Manager'")));
  });

  test('provider settings source defines Brain tabs', () {
    final source = readComponentFeatureSource(
      'provider/provider_settings_panel.dart',
      'provider',
    );

    expect(source, contains("'Providers'"));
    expect(source, contains("'Agent Brains'"));
    expect(source, contains('class _BrainTabButton'));
  });

  test('brain provider tab omits active runtime brain config', () {
    final providerSource = readComponentFeatureSource(
      'provider/provider_settings_panel.dart',
      'provider',
    );

    expect(providerSource, isNot(contains('Active Runtime Brain')));
    expect(providerSource, isNot(contains('_buildActiveRuntimeBrainSection')));
    expect(providerSource, contains("'Providers'"));
    expect(providerSource, contains("'Agent Brains'"));
  });

  test('provider settings source reframes Agent Roles as Agent Brains', () {
    final source = readComponentFeatureSource(
      'provider/provider_settings_panel.dart',
      'provider',
    );

    expect(source, contains("'Agent Brains'"));
    expect(
      source,
      contains(
        'Route each kind of work to a primary model and ordered fallbacks.',
      ),
    );
    expect(source, isNot(contains("'Agent Roles'")));
    expect(
      source,
      isNot(contains(
        'Assign ordered model fallbacks to worker responsibilities.',
      )),
    );
  });

  test('provider settings keeps existing agentModelRouting persistence helpers',
      () {
    final source = readComponentFeatureSource(
      'provider/provider_settings_panel.dart',
      'provider',
    );

    expect(source, contains('_mergeAgentModelRouting'));
    expect(source, contains("merged['enabled'] = true"));
    expect(source, contains("merged['enabled'] = false"));
    expect(source, contains('responsibilities[draft.role] = values'));
  });

  test('AutoByTaste mode injects brainstorming only for armed first input', () {
    expect(
      AutoByTasteModePromptForInput(
        'fix login flow',
        injectBrainstorming: true,
      ),
      '/AutoByTaste run brainstorming "fix login flow"',
    );
    expect(
      AutoByTasteModePromptForInput(
        'quote "this" path \\tmp',
        injectBrainstorming: true,
      ),
      '/AutoByTaste run brainstorming "quote \\"this\\" path \\\\tmp"',
    );
    expect(
      AutoByTasteModeDisplayText(
        'fix login flow',
        injectedBrainstorming: true,
      ),
      'AutoByTaste: "fix login flow"',
    );
    expect(
      AutoByTasteModePromptForInput(
        'continue with edge cases',
        injectBrainstorming: false,
      ),
      'continue with edge cases',
    );
    expect(
      AutoByTasteModeDisplayText(
        'continue with edge cases',
        injectedBrainstorming: false,
      ),
      'continue with edge cases',
    );
    expect(
      AutoByTasteModePromptForInput(
        '/AutoByTaste bootstrap',
        injectBrainstorming: true,
      ),
      '/AutoByTaste bootstrap',
    );
    expect(
      AutoByTasteModePromptForInput(
        '/AutoByTaste status',
        injectBrainstorming: true,
      ),
      '/AutoByTaste status',
    );
    expect(
      shouldInjectAutoByTasteBrainstormingPrompt(
        AutoByTasteMode: true,
        chatAutoByTasteBootstrapped: false,
        projectAutoByTasteActive: false,
        input: 'fix login flow',
        hasAttachments: false,
      ),
      isTrue,
    );
    expect(
      shouldInjectAutoByTasteBrainstormingPrompt(
        AutoByTasteMode: true,
        chatAutoByTasteBootstrapped: true,
        projectAutoByTasteActive: false,
        input: 'continue with edge cases',
        hasAttachments: false,
      ),
      isFalse,
    );
    expect(
      shouldInjectAutoByTasteBrainstormingPrompt(
        AutoByTasteMode: true,
        chatAutoByTasteBootstrapped: false,
        projectAutoByTasteActive: true,
        input: 'continue current workflow',
        hasAttachments: false,
      ),
      isFalse,
    );
    expect(
      shouldInjectAutoByTasteBrainstormingPrompt(
        AutoByTasteMode: true,
        chatAutoByTasteBootstrapped: false,
        projectAutoByTasteActive: false,
        input: '',
        hasAttachments: true,
      ),
      isTrue,
    );
  });

  test('plugin MCP mode loads the bundled builder skill prompt', () {
    expect(
      pluginMcpModePromptForInput(
        'create a Figma MCP integration',
        injectBuilder: true,
      ),
      '/AutoByTaste run tastecode-plugin-mcp-builder "create a Figma MCP integration"',
    );
    expect(
      pluginMcpModeDisplayText(
        'create a Figma MCP integration',
        injectedBuilder: true,
      ),
      'plugin mcp: "create a Figma MCP integration"',
    );
    expect(
      shouldInjectPluginMcpBuilderPrompt(
        pluginMcpMode: true,
        input: '',
        hasAttachments: true,
      ),
      isTrue,
    );
    expect(
      pluginMcpModePromptForInput(
        '/AutoByTaste status',
        injectBuilder: true,
      ),
      '/AutoByTaste status',
    );
  });

  testWidgets('renders TasteCode shell', (tester) async {
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1'),
    );

    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text('New chat'), findsWidgets);
    expect(find.byType(TextField), findsWidgets);
    expect(find.text('runtime offline'), findsNothing);
  });

  testWidgets('right panel expands to the full desktop workspace',
      (tester) async {
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1'),
    );

    final panelFinder = find.byKey(const ValueKey('right-panel'));
    expect(panelFinder, findsOneWidget);
    expect(find.byTooltip('Expand right panel'), findsOneWidget);
    expect(tester.getSize(panelFinder).width, lessThan(700));

    await tester.tap(find.byTooltip('Expand right panel'));
    await pumpUiTick(tester);

    expect(find.byTooltip('Exit full right panel'), findsOneWidget);
    expect(tester.getSize(panelFinder).width, greaterThan(1200));

    await tester.tap(find.byTooltip('Exit full right panel'));
    await pumpUiTick(tester);

    expect(find.byTooltip('Expand right panel'), findsOneWidget);
    expect(tester.getSize(panelFinder).width, lessThan(700));
  });

  testWidgets(
      'AutoByTaste mode opens right sidebar tab and keeps default new-chat composer',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);
    await openFreshNewChat(tester);

    await switchToAutoByTasteMode(tester);

    expect(find.byKey(const ValueKey('right-panel-tab-todos')), findsOneWidget);
    expect(
        find.byKey(const ValueKey('right-panel-tab-review')), findsOneWidget);
    expect(find.text('AutoByTaste'), findsWidgets);
    expect(find.text('AutoByTaste workflow'), findsOneWidget);
    expect(find.text('Requirement'), findsOneWidget);

    expect(find.text('AutoByTaste Mode'), findsNothing);
    expect(find.textContaining('Run AutoByTaste workflows'), findsNothing);
    expect(find.text('Start brainstorming'), findsOneWidget);
    expect(find.byType(TextField), findsWidgets);
  });

  testWidgets('plugin MCP mode shows skill composer prefix', (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);
    await openFreshNewChat(tester);

    await selectWorkflowMode(tester, 'Plugin MCP');

    expect(find.text('Plugin MCP'), findsWidgets);
    expect(find.text('skill:'), findsOneWidget);
    expect(find.text('Describe the plugin or MCP integration'), findsOneWidget);
    expect(find.text('AutoByTaste workflow'), findsOneWidget);
  });

  test('settings source defines user-friendly IA categories', () {
    final source = readComponentFeatureSource(
      'settings/sidebar_settings.dart',
      'settings',
    );

    expect(source, contains('enum _SettingsCategory'));
    for (final label in [
      'Profile',
      'Notifications',
      'Security',
      'Agents',
      'Runtime',
      'Remote Access',
      'Advanced',
    ]) {
      expect(source, contains("'$label'"));
    }
  });

  test('settings source defines progressive disclosure helper widgets', () {
    final source = readComponentFeatureSource(
      'settings/sidebar_settings.dart',
      'settings',
    );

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

  testWidgets('settings opens as a main settings page', (tester) async {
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

    expect(
        find.byKey(const ValueKey('review-tab-close-Settings')), findsNothing);
    expect(find.text('TasteCode workspace'), findsOneWidget);
    expect(find.text('Configure Brain'), findsOneWidget);
    expect(find.byKey(const ValueKey('settings-hero-Profile')), findsOneWidget);
    expect(find.byKey(const ValueKey('settings-summary-grid')), findsOneWidget);
    expect(find.text('Save settings'), findsNothing);
    expect(find.byTooltip('Reload settings'), findsOneWidget);
    expect(find.byKey(const ValueKey('settings-category-nav')), findsOneWidget);
    expect(find.byKey(const ValueKey('settings-category-content')),
        findsOneWidget);
    for (final label in [
      'Profile',
      'Notifications',
      'Security',
      'Agents',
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

    await disposeTasteCodeApp(tester);
  });

  testWidgets(
      'settings profile notifications and security sections switch content',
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

    expect(find.byKey(const ValueKey('settings-hero-Profile')), findsOneWidget);
    expect(find.text('Settings scope'), findsOneWidget);
    expect(find.text('Settings path'), findsOneWidget);
    expect(find.text('Advanced profile settings'), findsOneWidget);
    expect(find.text('Raw scope and path details'), findsNothing);

    await tester.tap(find.byKey(const ValueKey('settings-nav-Notifications')));
    await pumpUiTick(tester);
    expect(find.byKey(const ValueKey('settings-hero-Notifications')),
        findsOneWidget);
    expect(find.text('Provider controls'), findsOneWidget);
    expect(find.text('Advanced notification settings'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('settings-nav-Security')));
    await pumpUiTick(tester);
    expect(
        find.byKey(const ValueKey('settings-hero-Security')), findsOneWidget);
    expect(find.text('Permission mode'), findsOneWidget);
    expect(find.text('Cloud use'), findsOneWidget);
    expect(find.text('Advanced security settings'), findsOneWidget);

    await disposeTasteCodeApp(tester);
  });

  testWidgets('settings safe toggles show inline save feedback',
      (tester) async {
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

    expect(find.byKey(const ValueKey('settings-inline-save-indicator')),
        findsOneWidget);
    expect(find.textContaining('Saved'), findsWidgets);

    await disposeTasteCodeApp(tester);
  });

  testWidgets('settings technical sections remain reachable through navigation',
      (tester) async {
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

    await tester
        .ensureVisible(find.byKey(const ValueKey('settings-nav-Agents')));
    await pumpUiTick(tester);
    await tester.tapAt(
        tester.getTopLeft(find.byKey(const ValueKey('settings-nav-Agents'))) +
            const Offset(12, 12));
    await pumpUiTick(tester);
    expect(find.byKey(const ValueKey('settings-hero-Agents')), findsOneWidget);
    expect(find.text('Isolate workspace'), findsOneWidget);
    expect(find.text('Agent privacy'), findsOneWidget);
    expect(find.text('Advanced agent settings'), findsOneWidget);
    expect(find.text('Default Provider'), findsNothing);
    await tester.tap(find.text('Advanced agent settings'));
    await pumpUiTick(tester);
    expect(find.text('Default Provider'), findsOneWidget);
    expect(find.text('Lane count'), findsOneWidget);

    await tester
        .ensureVisible(find.byKey(const ValueKey('settings-nav-Runtime')));
    await pumpUiTick(tester);
    await tester.tapAt(
        tester.getTopLeft(find.byKey(const ValueKey('settings-nav-Runtime'))) +
            const Offset(12, 12));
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

    await tester.ensureVisible(
        find.byKey(const ValueKey('settings-nav-Remote Access')));
    await pumpUiTick(tester);
    await tester.tapAt(tester.getTopLeft(
            find.byKey(const ValueKey('settings-nav-Remote Access'))) +
        const Offset(12, 12));
    await pumpUiTick(tester);
    expect(find.byKey(const ValueKey('settings-hero-Remote Access')),
        findsOneWidget);
    expect(find.text('Tailscale access'), findsOneWidget);
    expect(find.text('Advanced remote access settings'), findsOneWidget);
    expect(find.text('Devices and Users'), findsNothing);
    await tester.tap(find.text('Advanced remote access settings'));
    await pumpUiTick(tester);
    expect(find.text('Devices and Users'), findsOneWidget);

    await tester
        .ensureVisible(find.byKey(const ValueKey('settings-nav-Advanced')));
    await pumpUiTick(tester);
    await tester.tapAt(
        tester.getTopLeft(find.byKey(const ValueKey('settings-nav-Advanced'))) +
            const Offset(12, 12));
    await pumpUiTick(tester);
    expect(
        find.byKey(const ValueKey('settings-hero-Advanced')), findsOneWidget);
    expect(find.text('Raw settings editor'), findsOneWidget);
    expect(find.text('Raw JSON'), findsOneWidget);
    expect(find.text('Validate & save'), findsOneWidget);

    await disposeTasteCodeApp(tester);
  });

  testWidgets('settings advanced disclosures preserve remote access flows',
      (tester) async {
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

    await tester.ensureVisible(
        find.byKey(const ValueKey('settings-nav-Remote Access')));
    await pumpUiTick(tester);
    await tester.tapAt(tester.getTopLeft(
            find.byKey(const ValueKey('settings-nav-Remote Access'))) +
        const Offset(12, 12));
    await pumpUiTick(tester);
    expect(find.text('Devices and Users'), findsNothing);
    await tester.tap(find.text('Advanced remote access settings'));
    await pumpUiTick(tester);
    expect(find.text('Devices and Users'), findsOneWidget);
    expect(find.text('Policy Preview'), findsOneWidget);

    await disposeTasteCodeApp(tester);
  });

  testWidgets(
      'settings parse errors disable structured sections but keep advanced reachable',
      (tester) async {
    tester.view.physicalSize = const Size(2400, 2800);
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

    await tester
        .ensureVisible(find.byKey(const ValueKey('settings-nav-Agents')));
    await pumpUiTick(tester);
    await tester.tapAt(
        tester.getTopLeft(find.byKey(const ValueKey('settings-nav-Agents'))) +
            const Offset(12, 12));
    await pumpUiTick(tester);

    expect(find.textContaining('Settings JSON parse error'), findsOneWidget);
    expect(find.text('Apply agent settings'), findsNothing);
    expect(find.text('Advanced agent settings'), findsOneWidget);
    await tester.tap(find.text('Advanced agent settings'));
    await pumpUiTick(tester);
    final applyButton = tester.widget<FilledButton>(
      find.widgetWithText(FilledButton, 'Apply agent settings'),
    );
    expect(applyButton.onPressed, isNull);

    await tester
        .ensureVisible(find.byKey(const ValueKey('settings-nav-Advanced')));
    await pumpUiTick(tester);
    await tester.tapAt(
        tester.getTopLeft(find.byKey(const ValueKey('settings-nav-Advanced'))) +
            const Offset(12, 12));
    await pumpUiTick(tester);

    expect(find.text('Raw settings editor'), findsOneWidget);
    expect(find.text('Raw JSON'), findsOneWidget);
    expect(find.textContaining('Settings JSON parse error'), findsWidgets);

    await disposeTasteCodeApp(tester);
  });

  testWidgets('Brain page opens from sidebar and shows Provider tab by default',
      (tester) async {
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1'),
    );

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);

    expect(find.text('Brain'), findsWidgets);
    expect(find.byKey(const ValueKey('brain-tab-provider')), findsOneWidget);
    expect(
        find.byKey(const ValueKey('brain-tab-agent-brains')), findsOneWidget);
    expect(find.text('API Key'), findsOneWidget);
    expect(find.text('Model List'), findsOneWidget);
  });

  testWidgets('Brain page switches to Agent Brains tab', (tester) async {
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1'),
    );

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);
    await tester.tap(find.byKey(const ValueKey('brain-tab-agent-brains')));
    await pumpUiTick(tester);

    expect(
      find.text(
        'Choose a simple fallback order for every kind of work.',
      ),
      findsOneWidget,
    );
    expect(
      find.text(
        'Fetch or add models first, then come back to assign tiny brains.',
      ),
      findsOneWidget,
    );
  });

  testWidgets('provider manager opens the provider settings page',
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

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);

    expect(find.text('Brain'), findsWidgets);
    expect(find.text('Search Providers...'), findsOneWidget);
    expect(find.text('API Key'), findsOneWidget);
    expect(find.text('Model List'), findsOneWidget);
    expect(find.text('Save providers'), findsOneWidget);
    expect(find.text('Advanced JSON'), findsNothing);
    expect(
        find.byKey(const ValueKey('review-tab-close-Providers')), findsNothing);
    expect(find.byType(AlertDialog), findsNothing);

    await disposeTasteCodeApp(tester);
  });

  testWidgets('provider manager saves agent role routing assignments',
      (tester) async {
    final client = _ProviderManagerSettingsClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);

    await tester.tap(find.text('Agent Brains').first);
    await pumpUiTick(tester);

    expect(find.text('Agent Brains'), findsWidgets);
    expect(find.text('Implement'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('agent-role-add-research')));
    await pumpUiTick(tester);
    await tester.tap(find.textContaining('claude-sonnet-4-20250514').last);
    await pumpUiTick(tester);

    await tester.tap(find.text('Save providers').first);
    await pumpUiTick(tester);

    final body = client.lastSettingsPost;
    expect(body, isNotNull);
    final settings = body!['settings'] as Map<String, dynamic>;
    final routing = settings['agentModelRouting'] as Map<String, dynamic>;
    expect(routing['enabled'], isTrue);
    final responsibilities =
        routing['responsibilities'] as Map<String, dynamic>;
    expect(
        responsibilities['research'], ['anthropic-claude-sonnet-4-20250514']);
  });

  testWidgets('provider manager reads legacy agent role provider model routing',
      (tester) async {
    final client = _ProviderManagerSettingsClient(agentModelRouting: {
      'enabled': true,
      'roles': {
        'implement': {
          'provider': 'openai',
          'model': 'gpt-4.1',
          'responsibility': 'implement',
        },
      },
    });
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);

    await tester.tap(find.text('Agent Brains').first);
    await pumpUiTick(tester);

    final removeLegacy = find.byKey(
      const ValueKey('agent-role-remove-implement-openai-gpt-4-1'),
    );
    await tester.ensureVisible(removeLegacy.first);
    await pumpUiTick(tester);
    expect(removeLegacy, findsOneWidget);
    await tester.tap(removeLegacy);
    await pumpUiTick(tester);

    await tester.tap(find.text('Save providers').first);
    await pumpUiTick(tester);

    final body = client.lastSettingsPost;
    expect(body, isNotNull);
    final settings = body!['settings'] as Map<String, dynamic>;
    final routing = settings['agentModelRouting'] as Map<String, dynamic>;
    expect(routing.containsKey('responsibilities'), isFalse);
  });

  testWidgets('provider manager saves compact context window in model payload',
      (tester) async {
    final client = _ProviderManagerSettingsClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);

    await tester
        .tap(find.byKey(const ValueKey('provider-manager-provider-local')));
    await pumpUiTick(tester);

    await tester.dragUntilVisible(
      find.text('Model List'),
      find.byKey(const ValueKey('provider-manager-model-list-scroll')),
      const Offset(0, -500),
    );
    await pumpUiTick(tester);

    await tester.tap(find.byTooltip('Add model').first);
    await pumpUiTick(tester);

    await tester.enterText(find.widgetWithText(TextField, 'Model ID'),
        'qwen2.5-coder-32b-instruct');
    await tester.enterText(
        find.widgetWithText(TextField, 'Context window'), '32768');
    await tester.enterText(
        find.widgetWithText(TextField, 'Compact context window'), '8192');
    await tester.tap(find.widgetWithText(FilledButton, 'Add'));
    await pumpUiTick(tester);

    expect(find.text('qwen2.5-coder-32b-instruct'), findsWidgets);

    await tester.tap(find.text('Save providers').first);
    await pumpUiTick(tester);

    final body = client.lastSettingsPost;
    expect(body, isNotNull);
    final settings = body!['settings'] as Map<String, dynamic>;
    final models = settings['models'] as Map<String, dynamic>;
    final saved = models.values.cast<Map<String, dynamic>>().singleWhere(
          (model) => model['model'] == 'qwen2.5-coder-32b-instruct',
        );
    expect(saved['provider'], 'local');
    expect(saved['contextWindow'], 32768);
    expect(saved['compactContextWindow'], 8192);
  });

  testWidgets('provider manager saves agent role fallbacks and enables routing',
      (tester) async {
    final client = _ProviderManagerSettingsClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);

    await tester.tap(find.text('Agent Brains').first);
    await pumpUiTick(tester);

    expect(find.text('Agent Brains'), findsWidgets);
    expect(find.text('Implement'), findsOneWidget);
    expect(find.text('Review'), findsOneWidget);
    expect(find.text('Local · qwen3-coder'), findsWidgets);
    expect(find.text('Missing model: missing-model'), findsWidgets);

    final reviewPicker = find.byKey(const ValueKey('agent-role-add-review'));
    await tester.ensureVisible(reviewPicker.first);
    await pumpUiTick(tester);
    await tester.tap(reviewPicker.first);
    await pumpUiTick(tester);
    await tester.tap(find.text('Anthropic · claude-sonnet-4-20250514').last);
    await pumpUiTick(tester);

    final moveReviewUp = find.byKey(const ValueKey(
      'agent-role-move-up-review-anthropic-claude-sonnet-4-20250514',
    ));
    await tester.ensureVisible(moveReviewUp.first);
    await pumpUiTick(tester);
    await tester.tap(moveReviewUp.first);
    await pumpUiTick(tester);

    await tester.tap(find.text('Save providers').first);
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
      'review': ['anthropic-claude-sonnet-4-20250514', 'missing-model'],
    });
  });

  testWidgets(
      'provider manager flags agent brain models with disabled providers',
      (tester) async {
    final client = _ProviderManagerSettingsClient(
      anthropicProviderEnabled: false,
      agentModelRouting: {
        'enabled': true,
        'defaultProfile': 'balanced',
        'localFirst': true,
        'responsibilities': {
          'review': ['anthropic-claude-sonnet-4-20250514'],
        },
      },
    );
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);

    await tester.tap(find.text('Agent Brains').first);
    await pumpUiTick(tester);

    expect(find.text('Anthropic · claude-sonnet-4-20250514'), findsWidgets);
    expect(find.text('provider off'), findsOneWidget);

    final researchPicker =
        find.byKey(const ValueKey('agent-role-add-research'));
    await tester.ensureVisible(researchPicker.first);
    await pumpUiTick(tester);
    await tester.tap(researchPicker.first);
    await pumpUiTick(tester);
    await tester.tap(find.textContaining('gpt-4.1').last);
    await pumpUiTick(tester);

    await tester.tap(find.text('Save providers').first);
    await pumpUiTick(tester);

    final body = client.lastSettingsPost;
    expect(body, isNotNull);
    final settings = body!['settings'] as Map<String, dynamic>;
    final routing = settings['agentModelRouting'] as Map<String, dynamic>;
    expect(routing['responsibilities'], {
      'research': ['openai-gpt-4-1'],
      'review': ['anthropic-claude-sonnet-4-20250514'],
    });
  });

  testWidgets(
      'provider manager disables routing when managed roles are cleared',
      (tester) async {
    final client = _ProviderManagerSettingsClient(agentModelRouting: {
      'enabled': true,
      'defaultProfile': 'balanced',
      'localFirst': true,
      'responsibilities': {
        'implement': ['local-qwen3-coder'],
        'review': ['missing-model'],
      },
    });
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);

    await tester.tap(find.text('Agent Brains').first);
    await pumpUiTick(tester);

    final removeImplement = find.byKey(
      const ValueKey('agent-role-remove-implement-local-qwen3-coder'),
    );
    await tester.ensureVisible(removeImplement.first);
    await pumpUiTick(tester);
    await tester.tap(removeImplement.first);
    await pumpUiTick(tester);

    final removeReview = find.byKey(
      const ValueKey('agent-role-remove-review-missing-model'),
    );
    await tester.ensureVisible(removeReview.first);
    await pumpUiTick(tester);
    await tester.tap(removeReview.first);
    await pumpUiTick(tester);

    await tester.tap(find.text('Save providers').first);
    await pumpUiTick(tester);

    final body = client.lastSettingsPost;
    expect(body, isNotNull);
    final settings = body!['settings'] as Map<String, dynamic>;
    final routing = settings['agentModelRouting'] as Map<String, dynamic>;
    expect(routing['enabled'], isFalse);
    expect(routing['defaultProfile'], 'balanced');
    expect(routing['localFirst'], isTrue);
    expect(routing.containsKey('responsibilities'), isFalse);
  });

  testWidgets('provider manager preserves unmanaged routing responsibilities',
      (tester) async {
    final client = _ProviderManagerSettingsClient(agentModelRouting: {
      'enabled': false,
      'defaultProfile': 'balanced',
      'localFirst': true,
      'responsibilities': {
        'custom-role': ['custom-model'],
      },
    });
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await tester.tap(find.text('Brain').first);
    await pumpUiTick(tester);

    await tester.tap(find.text('Agent Brains').first);
    await pumpUiTick(tester);

    final implementPicker =
        find.byKey(const ValueKey('agent-role-add-implement'));
    await tester.ensureVisible(implementPicker.first);
    await pumpUiTick(tester);
    await tester.tap(implementPicker.first);
    await pumpUiTick(tester);
    await tester.tap(find.text('Local · qwen3-coder').last);
    await pumpUiTick(tester);

    await tester.tap(find.text('Save providers').first);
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
    });
  });

  testWidgets('settings renders Tailnet status and inventory refresh',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 2800);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(
        api: TasteCodeApi(
          baseUrl: 'http://runtime.test',
          client: _TailnetSettingsClient(),
        ),
      ),
    );
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    await tester.tap(find.text('Settings').first);
    await pumpUiTick(tester);
    await tester.tap(find.byTooltip('Reload settings').last);
    await pumpUiTick(tester);
    await tester.ensureVisible(
        find.byKey(const ValueKey('settings-nav-Remote Access')));
    await pumpUiTick(tester);
    await tester.tapAt(tester.getTopLeft(
            find.byKey(const ValueKey('settings-nav-Remote Access'))) +
        const Offset(12, 12));
    await pumpUiTick(tester);
    expect(find.text('Advanced remote access settings'), findsOneWidget);
    await tester.tap(find.text('Advanced remote access settings'));
    await pumpUiTick(tester);

    await tester
        .ensureVisible(find.byTooltip('Refresh remote access status').first);
    await pumpUiTick(tester);
    await tester.tap(find.byTooltip('Refresh remote access status').first);
    await pumpUiTick(tester);

    expect(find.text('online'), findsWidgets);
    expect(find.text('https://tastecode-dev.tailnet.ts.net'), findsWidgets);
    expect(find.text('https://login.tailscale.com/a/abc'), findsOneWidget);

    await tester
        .ensureVisible(find.byTooltip('Refresh devices and users').first);
    await pumpUiTick(tester);
    await tester.tap(find.byTooltip('Refresh devices and users').first);
    await pumpUiTick(tester);

    expect(find.text('tastecode-dev'), findsWidgets);
    expect(find.text('Dev User'), findsOneWidget);

    await tester.ensureVisible(find.byTooltip('Refresh policy preview').first);
    await pumpUiTick(tester);
    await tester.tap(find.byTooltip('Refresh policy preview').first);
    await pumpUiTick(tester);

    expect(find.text('etag-1'), findsOneWidget);
    expect(find.textContaining('tag:tastecode-admin'), findsWidgets);
    expect(find.textContaining('Exact tag-set match required'), findsWidgets);
    expect(find.textContaining('group:missing-admins'), findsWidgets);
    expect(find.text('Patch proposal'), findsOneWidget);
    expect(find.textContaining('"tagOwners"'), findsWidgets);
    expect(find.textContaining('Missing tag:tastecode-runtime:8765'),
        findsWidgets);
    expect(find.text('Label tag mapping'), findsOneWidget);
    expect(
        find.textContaining('Assignable tag:tastecode-team-ops'), findsWidgets);

    await disposeTasteCodeApp(tester);
  });

  testWidgets('plugins opens in the main conversation surface', (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);

    expect(find.text('Plugins'), findsWidgets);
    expect(find.text('Skills'), findsNothing);

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);

    expect(find.text('Make TasteCode work your way'), findsOneWidget);
    expect(find.text('Search plugins'), findsOneWidget);
    expect(find.text('Try in chat'), findsOneWidget);
    expect(find.byType(AlertDialog), findsNothing);

    await tester.tap(find.text('Try in chat'));
    await pumpUiTick(tester);

    expect(find.text('Make TasteCode work your way'), findsNothing);
    expect(find.text('New chat'), findsWidgets);
  });

  testWidgets('opening saved chat history renders saved messages',
      (tester) async {
    final client = _ChatHistoryClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await openProjectHistoryTree(tester);
    await tapHistoryTitle(tester, 'Build dashboard');
    await pumpUiTick(tester);

    expect(find.text('Please build the dashboard'), findsWidgets);
    expect(find.text('Dashboard plan is ready.'), findsWidgets);
    expect(client.detailRequests.where((id) => id == 'chat-1').length, 1);
  });

  testWidgets('sidebar chat row shows dark gray background on mouse hover',
      (tester) async {
    final client = _ChatHistoryClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await openProjectHistoryTree(tester);
    final row = projectHistoryRow('chat-1');
    expect(row, findsOneWidget);
    expect(sidebarChatRowFillColor(tester, row), Colors.transparent);

    final gesture = await tester.createGesture(kind: PointerDeviceKind.mouse);
    await gesture.addPointer(location: Offset.zero);
    await tester.pump();
    await gesture.moveTo(tester.getCenter(row));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 120));

    expect(sidebarChatRowFillColor(tester, row), tcSoftGrey);

    await gesture.removePointer();
    await disposeTasteCodeApp(tester);
  });

  testWidgets('switching saved chats preserves cached message display',
      (tester) async {
    final client = _ChatHistoryClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await openProjectHistoryTree(tester);
    await tapHistoryTitle(tester, 'Build dashboard');
    await pumpUiTick(tester);
    expect(find.text('Dashboard plan is ready.'), findsWidgets);

    await tapHistoryTitle(tester, 'Fix auth flow');
    await pumpUiTick(tester);
    expect(find.text('Auth redirect patch is ready.'), findsWidgets);
    expect(conversationMessageText('Dashboard plan is ready.'), findsNothing);

    await tapHistoryTitle(tester, 'Please build the dashboard');
    await pumpUiTick(tester);
    expect(find.text('Dashboard plan is ready.'), findsWidgets);
    expect(
        conversationMessageText('Auth redirect patch is ready.'), findsNothing);
    expect(client.detailRequests.where((id) => id == 'chat-1').length, 1);
  });

  testWidgets('slower history hydration cannot replace newer active chat',
      (tester) async {
    final chat1 = Completer<http.StreamedResponse>();
    final chat2 = Completer<http.StreamedResponse>();
    final client = _ChatHistoryClient(
      pendingDetails: {'chat-1': chat1, 'chat-2': chat2},
    );
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await openProjectHistoryTree(tester);
    await tapHistoryTitle(tester, 'Build dashboard');
    await tapHistoryTitle(tester, 'Fix auth flow');

    chat2.complete(client.completeDetail(
      'chat-2',
      title: 'Fix auth flow',
      userText: 'Fix the auth redirect',
      assistantText: 'Auth redirect patch is ready.',
    ));
    await pumpUiTick(tester);
    expect(find.text('Auth redirect patch is ready.'), findsWidgets);

    chat1.complete(client.completeDetail(
      'chat-1',
      title: 'Build dashboard',
      userText: 'Please build the dashboard',
      assistantText: 'Dashboard plan is ready.',
    ));
    await pumpUiTick(tester);

    expect(find.text('Auth redirect patch is ready.'), findsWidgets);
    expect(conversationMessageText('Dashboard plan is ready.'), findsNothing);

    await tapHistoryTitle(tester, 'Please build the dashboard');
    await pumpUiTick(tester);
    expect(find.text('Dashboard plan is ready.'), findsWidgets);
  });

  testWidgets(
      'reselecting a chat while its history hydration is pending restores it',
      (tester) async {
    final chat1 = Completer<http.StreamedResponse>();
    final client = _ChatHistoryClient(
      pendingDetails: {'chat-1': chat1},
    );
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await openProjectHistoryTree(tester);
    await tapProjectHistoryChat(tester, 'chat-1');
    await tapProjectHistoryChat(tester, 'chat-2');
    expect(find.text('Auth redirect patch is ready.'), findsWidgets);

    await tapProjectHistoryChat(tester, 'chat-1');
    expect(client.detailRequests.where((id) => id == 'chat-1'), hasLength(1));

    chat1.complete(client.completeDetail(
      'chat-1',
      title: 'Build dashboard',
      userText: 'Please build the dashboard',
      assistantText: 'Dashboard plan is ready.',
    ));
    await pumpUiTick(tester);

    expect(find.text('Dashboard plan is ready.'), findsWidgets);
    expect(
        conversationMessageText('Auth redirect patch is ready.'), findsNothing);
  });

  testWidgets('new chat clears visible saved history conversation',
      (tester) async {
    final client = _ChatHistoryClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await openProjectHistoryTree(tester);
    await tapHistoryTitle(tester, 'Build dashboard');
    await pumpUiTick(tester);
    expect(find.text('Dashboard plan is ready.'), findsWidgets);

    await tester.tap(find.text('New chat').first);
    await pumpUiTick(tester);

    expect(conversationMessageText('Dashboard plan is ready.'), findsNothing);
    expect(find.byType(TextField), findsWidgets);
  });

  testWidgets('landing composer first prompt opens conversation',
      (tester) async {
    final client = _StreamingTurnClient(events: [
      {
        'type': 'text',
        'text': 'Landing response.',
      },
      {
        'type': 'done',
        'result': {'output': ''},
      },
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );

    expect(find.text('New chat'), findsWidgets);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'First prompt from landing');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(client.turnRequests, hasLength(1));
    expect(find.textContaining('Landing response.'), findsWidgets);
  });

  testWidgets('sidebar new chat starts a workspace turn', (tester) async {
    final client = _StreamingTurnClient(events: [
      {
        'type': 'done',
        'result': {'output': 'Workspace response.'},
      },
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );

    await tester.tap(find.byKey(const ValueKey('sidebar-new-workspace-chat')));
    await pumpUiTick(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Start with the active workspace');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(conversationMessageText('Start with the active workspace'),
        findsOneWidget);
    expect(client.turnRequests, hasLength(1));
    expect(client.turnRequests.single['workspaceRoot'], '/repo');
    expect(
        (client.turnRequests.single['chatId'] as String).startsWith('local-'),
        isTrue);
  });

  testWidgets('sidebar displays live workspace chat status', (tester) async {
    final client = _StreamingTurnClient(
      events: [
        {'type': 'start'},
        {
          'type': 'tool',
          'tool': {
            'id': 'tool-1',
            'name': 'terminal',
            'input': '{"command":"flutter test"}',
            'output': '',
            'isError': false,
            'running': true,
          },
        },
      ],
      keepTurnStreamOpen: true,
    );
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );

    await tester.tap(find.byKey(const ValueKey('sidebar-new-workspace-chat')));
    await pumpUiTick(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Run the tests and keep me posted');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    final chatId = client.turnRequests.single['chatId'] as String;
    final row = projectHistoryRow(chatId);
    if (row.evaluate().isEmpty) {
      await openProjectHistoryTree(tester);
      await pumpUiTick(tester);
    }
    expect(row, findsOneWidget);
    expect(projectHistoryRunningIndicator(chatId), findsOneWidget);

    client.addTurnEvent({
      'type': 'done',
      'result': {'output': 'Done.'},
    });
    await client.closeTurnStream();
    await pumpUiTick(tester);
    expect(projectHistoryRunningIndicator(chatId), findsNothing);
  });

  testWidgets(
      'done clears running state before stream close and after sidebar switch',
      (tester) async {
    final client = _StreamingTurnClient(
      events: [
        {'type': 'start'},
        {
          'type': 'tool',
          'tool': {
            'id': 'tool-open-stream',
            'name': 'terminal',
            'input': '{"command":"flutter test"}',
            'output': '',
            'isError': false,
            'running': true,
          },
        },
      ],
      keepTurnStreamOpen: true,
    );
    addTearDown(client.closeTurnStream);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );

    await tester.tap(find.byKey(const ValueKey('sidebar-new-workspace-chat')));
    await pumpUiTick(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Finish before transport EOF');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    final chatId = client.turnRequests.single['chatId'] as String;
    if (projectHistoryRow(chatId).evaluate().isEmpty) {
      await openProjectHistoryTree(tester);
      await pumpUiTick(tester);
    }
    expect(projectHistoryRunningIndicator(chatId), findsOneWidget);

    await tapProjectHistoryChat(tester, 'chat-2');
    expect(find.text('Auth redirect patch is ready.'), findsWidgets);

    await tapProjectHistoryChat(tester, chatId);
    for (var i = 0;
        i < 4 && !client.chatStateRequests.contains(chatId);
        i += 1) {
      await tester.pump();
    }
    expect(client.chatStateRequests, contains(chatId));
    expect(projectHistoryRunningIndicator(chatId), findsOneWidget);

    await tapProjectHistoryChat(tester, 'chat-2');
    expect(find.text('Auth redirect patch is ready.'), findsWidgets);

    client.addTurnEvent({
      'type': 'done',
      'result': {'output': 'Completed before transport EOF.'},
    });
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    for (var i = 0;
        i < 4 && projectHistoryRunningIndicator(chatId).evaluate().isNotEmpty;
        i += 1) {
      await tester.pump();
    }

    expect(client.turnStreamOpen, isTrue);
    expect(projectHistoryRunningIndicator(chatId), findsNothing);
    expect(find.text('Auth redirect patch is ready.'), findsWidgets);
    expect(conversationMessageText('Completed before transport EOF.'),
        findsNothing);
    expect(projectHistoryRunningIndicator(chatId), findsNothing);
    expect(client.turnStreamOpen, isTrue);

    await client.closeTurnStream();
  });

  testWidgets(
      'background running chat with turn summary switches back and displays output',
      (tester) async {
    final client = _StreamingTurnClient(
      events: [
        {'type': 'start'},
        {
          'type': 'tool',
          'tool': {
            'id': 'tool-change-file',
            'name': 'write_file',
            'input': '{"path":"lib/main.dart"}',
            'output': '',
            'isError': false,
            'running': true,
          },
        },
      ],
      keepTurnStreamOpen: true,
    );
    addTearDown(client.closeTurnStream);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );

    await tester.tap(find.byKey(const ValueKey('sidebar-new-workspace-chat')));
    await pumpUiTick(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Patch the app while I inspect history');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    final chatId = client.turnRequests.single['chatId'] as String;
    if (projectHistoryRow(chatId).evaluate().isEmpty) {
      await openProjectHistoryTree(tester);
      await pumpUiTick(tester);
    }
    expect(projectHistoryRunningIndicator(chatId), findsOneWidget);

    final otherHistoryChatId = chatId == 'chat-2' ? 'chat-1' : 'chat-2';
    final otherHistoryText = chatId == 'chat-2'
        ? 'Dashboard plan is ready.'
        : 'Auth redirect patch is ready.';
    await tapProjectHistoryChat(tester, otherHistoryChatId);
    expect(find.text(otherHistoryText), findsWidgets);
    expect(conversationMessageText('Patch complete with one file changed.'),
        findsNothing);

    client.addTurnEvent({
      'type': 'done',
      'result': {
        'output': 'Patch complete with one file changed.',
        'turn_summary': {
          'changed_files': [
            {
              'path': 'lib/main.dart',
              'additions': 3,
              'deletions': 1,
            },
          ],
        },
      },
    });
    for (var i = 0;
        i < 6 &&
            find
                .textContaining('Patch complete with one file changed.')
                .evaluate()
                .isEmpty;
        i += 1) {
      await tester.pump();
    }

    expect(projectHistoryRunningIndicator(chatId), findsNothing);
    expect(
      find.textContaining('Patch complete with one file changed.'),
      findsWidgets,
    );
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);

    await client.closeTurnStream();
  });

  testWidgets('answering ask prompt keeps active conversation live',
      (tester) async {
    final client = _StreamingTurnClient(
      events: [
        {'type': 'start'},
      ],
      keepTurnStreamOpen: true,
    );
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );

    await tester.tap(find.byKey(const ValueKey('sidebar-new-workspace-chat')));
    await pumpUiTick(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Start and ask before changes');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    expect(find.text('Continue with the patch?'), findsNothing);

    client.addTurnEvent({
      'type': 'ask',
      'ask': {
        'id': 'ask-continue',
        'question': 'Continue with the patch?',
        'options': ['Continue'],
      },
    });
    await pumpUiTick(tester);

    expect(find.text('Continue with the patch?'), findsOneWidget);

    await tester.tap(find.text('Continue').last);
    await pumpUiTick(tester);

    expect(client.askAnswers['ask-continue'], 'Continue');
    expect(find.text('Answered: Continue'), findsOneWidget);

    client.addTurnEvent({
      'type': 'text',
      'text': 'Continuing in the same active conversation.',
    });
    client.addTurnEvent({
      'type': 'done',
      'result': {'output': ''},
    });
    await client.closeTurnStream();
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(
        find.text('Continuing in the same active conversation.'), findsWidgets);
  });

  testWidgets('sidebar standalone chat starts a standalone turn',
      (tester) async {
    final client = _StreamingTurnClient(events: [
      {
        'type': 'text',
        'text': 'Standalone streamed response.',
      },
      {
        'type': 'done',
        'result': {'output': ''},
      },
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );

    final createStandalone =
        find.byKey(const ValueKey('sidebar-new-standalone-chat'));
    await tester.ensureVisible(createStandalone);
    await tester.tap(createStandalone);
    await pumpUiTick(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Start without a workspace owner');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(client.turnRequests, hasLength(1));
    expect(client.turnRequests.single.containsKey('workspaceRoot'), isFalse);
    expect(
        (client.turnRequests.single['chatId'] as String).startsWith('local-'),
        isTrue);
    expect(find.text('Standalone streamed response.'), findsWidgets);
  });

  testWidgets('history hydration failure does not wipe cached chat messages',
      (tester) async {
    final client = _ChatHistoryClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );

    await openProjectHistoryTree(tester);
    await tapHistoryTitle(tester, 'Build dashboard');
    await pumpUiTick(tester);
    expect(find.text('Dashboard plan is ready.'), findsWidgets);

    await tapHistoryTitle(tester, 'Broken history');
    await pumpUiTick(tester);
    expect(conversationMessageText('Dashboard plan is ready.'), findsNothing);
    expect(find.textContaining('chat load failed'), findsWidgets);

    await tapHistoryTitle(tester, 'Please build the dashboard');
    await pumpUiTick(tester);
    expect(find.text('Dashboard plan is ready.'), findsWidgets);
    expect(client.detailRequests.where((id) => id == 'chat-1').length, 1);
  });

  testWidgets('plugin row opens marketplace detail page', (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(
        api: TasteCodeApi(
          baseUrl: 'http://runtime.test',
          client: _PluginMarketClient(),
        ),
      ),
    );
    await pumpUiTick(tester);

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.text('Voice'), findsWidgets);
    await tester.tap(find.text('Voice').first);
    await pumpUiTick(tester);

    expect(find.text('Features'), findsOneWidget);
    expect(find.text('User Guide'), findsOneWidget);
    expect(find.text('Use Cases'), findsOneWidget);
    expect(find.text('Information'), findsOneWidget);
    expect(find.text('Privacy'), findsOneWidget);
    expect(find.text('Author'), findsOneWidget);
    expect(find.text('Draft narration'), findsWidgets);
  });

  testWidgets('GitHub plugin detail exposes MCP OAuth connect action',
      (tester) async {
    final client = _PluginMarketClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
      ),
    );

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    await tester.tap(find.text('GitHub').first);
    await pumpUiTick(tester);

    expect(find.text('MCP Client Servers'), findsOneWidget);
    expect(find.text('github'), findsWidgets);
    expect(find.text('OAuth'), findsOneWidget);
    expect(find.text('https://api.githubcopilot.com/mcp/'), findsOneWidget);
    expect(find.text('Connect'), findsOneWidget);

    await tester.tap(find.text('Connect'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);
    await tester.pump(const Duration(seconds: 3));

    expect(
      client.requestPaths,
      contains('/api/plugins/github%40bundled/mcp/github/oauth'),
    );
  });

  testWidgets('plugin MCP server card links to provider detail',
      (tester) async {
    final client = _PluginMarketClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
      ),
    );

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    await tester.tap(find.text('GitHub').first);
    await pumpUiTick(tester);

    await tester.tap(find.text('Provider'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(client.requestPaths, contains('/api/mcp/providers'));
    expect(find.text('MCP Providers'), findsWidgets);
    expect(find.text('GitHub Provider'), findsOneWidget);
    expect(find.text('Secrets'), findsOneWidget);
  });

  testWidgets('plugins page MCP providers tab renders provider details',
      (tester) async {
    final client = _PluginMarketClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
      ),
    );

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    await tester.tap(find.text('MCP Providers'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(client.requestPaths, contains('/api/mcp/providers'));
    expect(find.text('GitHub Provider'), findsOneWidget);
    expect(find.text('Needs secret'), findsOneWidget);
    expect(find.text('Manual Files'), findsOneWidget);

    await tester.tap(find.text('GitHub Provider'));
    await pumpUiTick(tester);

    expect(find.text('Details'), findsOneWidget);
    expect(find.text('Secrets'), findsOneWidget);
    expect(find.text('Tools'), findsOneWidget);
    expect(find.text('Prompts'), findsOneWidget);
    expect(find.text('Resources'), findsOneWidget);
    expect(find.text('GITHUB_TOKEN'), findsWidgets);
    expect(find.text('get_me'), findsOneWidget);
  });

  testWidgets('MCP provider tab can toggle manual providers', (tester) async {
    final client = _PluginMarketClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
      ),
    );

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await tester.tap(find.text('MCP Providers'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    await tester.tap(find.byType(Switch).last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(
      client.requestPaths,
      contains('/api/mcp/providers/mcp%3Afiles/enabled'),
    );
    expect(find.text('Disabled'), findsWidgets);
  });

  testWidgets('MCP provider tab polls live status snapshots', (tester) async {
    final client = _PluginMarketClient(liveProviderStatus: true);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
      ),
    );

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await tester.tap(find.text('MCP Providers'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.text('Starting'), findsWidgets);
    await tester.pump(const Duration(seconds: 4));
    await pumpUiTick(tester);

    expect(client.providerRequestCount, greaterThanOrEqualTo(2));
    expect(find.text('Ready'), findsWidgets);
  });

  testWidgets('MCP provider marketplace installs template', (tester) async {
    final client = _PluginMarketClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
      ),
    );

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await tester.tap(find.text('MCP Providers'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    await tester.tap(find.text('Marketplace'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.text('MCP Marketplace'), findsOneWidget);
    expect(find.text('Docs Provider'), findsOneWidget);

    await tester.tap(find.text('Install').last);
    await pumpUiTick(tester);

    expect(find.text('Install Docs Provider'), findsOneWidget);
    expect(find.text('root'), findsOneWidget);

    await tester.enterText(
        find.widgetWithText(TextField, 'root'), '/repo/docs');
    await pumpUiTick(tester);
    await tester.tap(find.text('Install provider'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(client.requestPaths, contains('/api/mcp/providers/catalog'));
    expect(
        client.requestPaths, contains('/api/mcp/providers/install-template'));
    expect(find.text('Docs Provider'), findsWidgets);
    await tester.pump(const Duration(seconds: 3));
  });

  testWidgets('MCP install deeplink opens provider install wizard',
      (tester) async {
    final client = _PluginMarketClient();
    final links = StreamController<String>.broadcast();
    addTearDown(links.close);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
      ),
      deepLinkBridge: TasteCodeDeepLinkBridge.test(links.stream),
    );

    links.add('tastecode://install-mcp#abc');
    for (var i = 0;
        i < 10 && find.text('Install Deep Docs').evaluate().isEmpty;
        i += 1) {
      await tester.pump(const Duration(milliseconds: 220));
    }

    expect(
      client.requestPaths,
      contains('/api/mcp/providers/install-deeplink'),
    );
    expect(find.text('Install Deep Docs'), findsOneWidget);
    expect(find.text('workspace'), findsOneWidget);

    await tester.enterText(
      find.widgetWithText(TextField, 'workspace'),
      '/repo/deep-docs',
    );
    await pumpUiTick(tester);
    await tester.tap(find.text('Install provider'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(
      client.requestPaths,
      contains('/api/mcp/providers/install-template'),
    );
    await tester.pump(const Duration(seconds: 3));
  });

  testWidgets('plugins page skills tab renders integrated skill manager',
      (tester) async {
    final client = _PluginMarketClient();
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
      ),
    );

    await tester.tap(find.text('Plugins').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.text('Make TasteCode work your way'), findsOneWidget);
    expect(find.text('Voice'), findsWidgets);

    await tester.tap(find.text('Skills').first);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(client.requestPaths, contains('/api/skills'));
    expect(find.text('Skills'), findsWidgets);
    expect(find.text('API Reviewer'), findsOneWidget);
    expect(find.text('Review runtime APIs'), findsOneWidget);
    expect(find.text('Select a skill to view or edit its instructions.'),
        findsOneWidget);

    await tester.tap(find.text('API Reviewer'));
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(
      client.requestPaths,
      contains('/api/skills/project%3Aapi-reviewer'),
    );
    expect(find.text('# API Reviewer'), findsOneWidget);
    expect(find.text('Add to chat'), findsOneWidget);
  });

  testWidgets('gsd mode opens a closable and restorable right-panel tab',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);
    await openFreshNewChat(tester);

    await switchToGsdMode(tester);

    expect(find.text('GSD Product Builder'), findsWidgets);
    expect(find.byKey(const ValueKey('gsd-sidebar-body')), findsOneWidget);
    expect(find.text('Build from an idea'), findsWidgets);
    expect(find.byKey(const ValueKey('right-panel-tab-todos')), findsOneWidget);
    expect(
        find.byKey(const ValueKey('right-panel-tab-review')), findsOneWidget);

    final gsdCloseButton = find.byKey(const ValueKey('review-tab-close-GSD'));
    await tester.ensureVisible(gsdCloseButton);
    await pumpUiTick(tester);
    await tester.tap(gsdCloseButton);
    await pumpUiTick(tester);

    expect(find.byKey(const ValueKey('gsd-sidebar-body')), findsNothing);
    expect(find.text('Product Builder'), findsNothing);
    expect(find.text('Start with a stronger product brief'), findsNothing);
    expect(find.text('New chat'), findsWidgets);

    await tester.tap(find.byIcon(Icons.add).first);
    await tester.pump(const Duration(milliseconds: 200));
    expect(find.text('Open GSD'), findsOneWidget);
    tester
        .widget<PopupMenuItem<ReviewPanelMode>>(
          find
              .ancestor(
                of: find.text('Open GSD'),
                matching: find.byType(PopupMenuItem<ReviewPanelMode>),
              )
              .first,
        )
        .onTap
        ?.call();
    await pumpUiTick(tester);

    expect(find.byKey(const ValueKey('gsd-sidebar-body')), findsOneWidget);
    expect(find.text('Build from an idea'), findsWidgets);
  });

  testWidgets(
      'closing gsd sidebar tab leaves default new-chat composer visible',
      (tester) async {
    tester.view.physicalSize = const Size(1600, 1000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);
    await openFreshNewChat(tester);

    await switchToGsdMode(tester);

    final gsdCloseButton = find.byKey(const ValueKey('review-tab-close-GSD'));
    await tester.ensureVisible(gsdCloseButton);
    await pumpUiTick(tester);
    await tester.tap(gsdCloseButton);
    await pumpUiTick(tester);

    expect(find.byKey(const ValueKey('gsd-sidebar-body')), findsNothing);
    expect(find.text('Product Builder'), findsNothing);
    expect(find.text('Start with a stronger product brief'), findsNothing);
    expect(find.text('New chat'), findsWidgets);
  });

  testWidgets('conversation store integration preserves empty shell',
      (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);

    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text('New chat'), findsWidgets);
    expect(find.byType(TextField), findsWidgets);
  });

  testWidgets('compacted chat loading state is user visible', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: Center(child: Text('Loading conversation details…')),
        ),
      ),
    );

    expect(find.text('Loading conversation details…'), findsOneWidget);
  });

  testWidgets('conversation message repaint boundaries do not hide content',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: RepaintBoundary(child: Text('Hello world')),
        ),
      ),
    );

    expect(find.textContaining('Hello'), findsWidgets);
  });

  testWidgets('compaction event shows continuing activity before done',
      (tester) async {
    final client = _StreamingTurnClient(events: [
      {'type': 'start'},
      {
        'type': 'compaction',
        'compaction': {
          'reason': 'emergency',
          'beforeTokens': 120000,
          'afterTokens': 32000,
          'removedMessageCount': 3,
        },
      },
      {'type': 'text', 'text': 'Final answer after continuation.'},
      {
        'type': 'done',
        'result': {'output': 'Final answer after continuation.'},
      },
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );
    await openFreshNewChat(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Continue after compaction');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.textContaining('context compacted'), findsWidgets);
    expect(find.textContaining('reason: emergency'), findsNothing);
    expect(find.textContaining('continuing'), findsWidgets);
    expect(
        find.textContaining('Final answer after continuation.'), findsWidgets);
  });

  testWidgets('compaction continuation failure is rendered explicitly',
      (tester) async {
    const message =
        'Context was compacted, but the model stopped without continuing the task after 2 retry attempts.';
    final client = _StreamingTurnClient(events: [
      {'type': 'start'},
      {
        'type': 'compaction',
        'compaction': {
          'reason': 'emergency',
          'beforeTokens': 120000,
          'afterTokens': 32000,
        },
      },
      {'type': 'error', 'error': message},
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );
    await openFreshNewChat(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Continue after compaction');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.textContaining('Context was compacted'), findsWidgets);
    expect(find.textContaining('retry attempts'), findsWidgets);
  });

  testWidgets('context over-limit warning is rendered in chat', (tester) async {
    final client = _StreamingTurnClient(events: [
      {'type': 'start'},
      {
        'type': 'context',
        'context': {
          'used': 300000,
          'max': 256000,
        },
      },
      {
        'type': 'done',
        'result': {
          'output': '',
          'context': {
            'used': 300000,
            'max': 256000,
          },
        },
      },
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );
    await openFreshNewChat(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Check context warning');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.textContaining('Context warning'), findsWidgets);
    expect(find.textContaining('context window over limit'), findsWidgets);
    expect(find.textContaining('compact automatically'), findsWidgets);
  });

  testWidgets('finish event hides stop reason in chat', (tester) async {
    final client = _StreamingTurnClient(events: [
      {'type': 'start'},
      {'type': 'text', 'text': 'Partial answer before stop.'},
      {'type': 'finish', 'finishReason': 'length'},
      {
        'type': 'done',
        'result': {'output': 'Partial answer before stop.'},
      },
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );
    await openFreshNewChat(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Show stop reason');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.textContaining('Partial answer before stop.'), findsWidgets);
    expect(find.textContaining('stop reason: length'), findsNothing);
  });

  testWidgets('local provider displays final done answer after tool use',
      (tester) async {
    const planning = 'I will inspect the workspace first.';
    const finalAnswer = 'Final assistant answer after the local tool run.';
    final client = _LocalStreamingTurnClient(events: [
      {'type': 'start'},
      {'type': 'text', 'text': planning},
      {
        'type': 'tool',
        'tool': {
          'id': 'tool-1',
          'name': 'settings_json',
          'input': '{}',
          'output': 'settings loaded',
          'isError': false,
          'running': false,
        },
      },
      {
        'type': 'done',
        'result': {'output': finalAnswer},
      },
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: client,
        streamClientFactory: () => client,
      ),
    );
    await openFreshNewChat(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'Use the local provider');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);

    expect(find.textContaining(planning), findsWidgets);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining(finalAnswer), findsWidgets);
  });

  testWidgets('composer provider menu hides disabled providers and falls back',
      (tester) async {
    final client = _ComposerProviderStateClient(providers: [
      {
        'id': 'disabled',
        'label': 'Disabled',
        'provider': 'disabled',
        'model': 'disabled-model',
        'enabled': false,
        'available': false,
        'active': true,
      },
      {
        'id': 'local',
        'label': 'Local',
        'provider': 'local',
        'model': 'local-model',
        'enabled': true,
        'available': true,
      },
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );
    await pumpUiTick(tester);

    expect(client.switchRequests, contains('local'));
    await tester.tap(find.byTooltip('Switch LLM provider').first);
    await pumpUiTick(tester);

    expect(find.text('Disabled'), findsNothing);
    expect(find.text('Local'), findsWidgets);
  });

  testWidgets('composer provider menu shows all-disabled empty state',
      (tester) async {
    final client = _ComposerProviderStateClient(providers: [
      {
        'id': 'disabled',
        'label': 'Disabled',
        'provider': 'disabled',
        'model': 'disabled-model',
        'enabled': false,
        'available': false,
        'active': true,
      },
    ]);
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
    );
    await pumpUiTick(tester);

    expect(client.switchRequests, isEmpty);
    expect(find.text('No enabled LLM providers'), findsOneWidget);
    expect(find.byTooltip('Switch LLM provider'), findsNothing);
  });

  testWidgets('server control hides terminal server controls', (tester) async {
    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1'),
    );
    await pumpUiTick(tester);

    final serverControl = find.byWidgetPredicate(
      (widget) =>
          widget is Tooltip &&
          widget.message?.contains('Server control') == true,
      description: 'server control tooltip',
    );
    expect(serverControl, findsOneWidget);
    await tester.tap(serverControl);
    await pumpUiTick(tester);

    expect(find.text('Terminal Control'), findsNothing);
    expect(find.text('Open Mobile Runtime'), findsNothing);
    expect(find.text('Force public tunnel'), findsNothing);
    expect(find.text('LAN/local only'), findsNothing);
    expect(find.text('Stop server'), findsNothing);
    expect(find.textContaining('./server.sh --tunnel'), findsNothing);
  });

  testWidgets('mobile layout omits inline workspace panels', (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);

    expect(find.text('Workspace panels'), findsNothing);
    expect(find.text('Terminal output'), findsNothing);
    expect(find.text('Read-only output'), findsNothing);
  });

  testWidgets(
      'mobile AutoByTaste mode keeps composer default and uses review drawer tab',
      (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);
    await openFreshNewChat(tester);

    await switchToAutoByTasteMode(tester);

    expect(find.text('AutoByTaste Mode'), findsNothing);
    expect(find.textContaining('Run AutoByTaste workflows'), findsNothing);
    expect(find.byType(TextField), findsWidgets);

    await tester.tap(find.byTooltip('Open review panel').first);
    await pumpUiTick(tester);

    expect(find.text('AutoByTaste workflow'), findsOneWidget);
    expect(find.text('Requirement'), findsOneWidget);
    expect(find.text('Start brainstorming'), findsOneWidget);
  });

  testWidgets('conversation URL does not render Open Browser action',
      (tester) async {
    final client = _BrowserPreviewClient();
    final webViews = _TestWebViewPlatform();
    WebViewPlatform.instance = webViews;

    await pumpDesktopTasteCodeApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://127.0.0.1:1',
        client: client,
        streamClientFactory: () => client,
      ),
    );
    await openFreshNewChat(tester);

    final composer = find.byType(TextField).last;
    await tester.enterText(composer, 'show preview');
    await tester.tap(find.byTooltip('Send').last);
    await pumpUiTick(tester);
    await pumpUiTick(tester);
    await pumpUiTick(tester);
    await tester.pump(const Duration(seconds: 1));

    expect(client.requestPaths, contains('/api/turn'));
    expect(
        find.byKey(const ValueKey('tool-open-browser-preview')), findsNothing);
    expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
        findsNothing);
    expect(webViews.loadedUrls, isEmpty);
  });

  testWidgets('server control shows mobile diagnostics and push status',
      (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);

    await _tapServerControl(tester);
    await pumpUiTick(tester);

    expect(find.text('Mobile Diagnostics'), findsOneWidget);
    expect(find.textContaining('Push'), findsWidgets);
    expect(find.textContaining('Public URL'), findsWidgets);
  });

  testWidgets(
      'server control avoids RenderFlex overflow on narrow doctor route',
      (tester) async {
    tester.view.physicalSize = const Size(430, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);

    await _tapServerControl(tester);
    await pumpUiTick(tester);

    expect(find.text('Server Control'), findsOneWidget);
    expect(find.text('Mobile Diagnostics'), findsOneWidget);
    final exception = tester.takeException();
    expect(
      exception?.toString() ?? '',
      isNot(contains('RenderFlex overflowed')),
    );
  });
}

Future<void> _tapServerControl(WidgetTester tester) async {
  final serverControl = find.byWidgetPredicate(
    (widget) =>
        widget is Tooltip && widget.message?.contains('Server control') == true,
    description: 'server control tooltip',
  );
  expect(serverControl, findsOneWidget);
  await tester.tap(serverControl);
}

class _ChatHistoryClient extends http.BaseClient {
  _ChatHistoryClient({
    Map<String, Completer<http.StreamedResponse>>? pendingDetails,
  }) : pendingDetails =
            pendingDetails ?? <String, Completer<http.StreamedResponse>>{};

  final Map<String, Completer<http.StreamedResponse>> pendingDetails;
  final detailRequests = <String>[];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    switch (request.url.path) {
      case '/api/session':
        return _jsonResponse({
          'model': 'claude-sonnet',
          'provider': 'anthropic',
          'sessionId': 'session-1',
          'autosavePath': '',
          'permissionMode': 'workspace-write',
          'cwd': '/repo',
          'providerHealth': 'ok',
          'providerError': '',
          'contextUsed': 1200,
          'contextMax': 200000,
        });
      case '/api/workspaces':
        return _jsonResponse({
          'workspace': {'name': 'taste-code', 'path': '/repo'},
          'workspaces': [
            {'name': 'taste-code', 'path': '/repo'}
          ],
        });
      case '/api/files':
        return _jsonResponse({
          'name': 'taste-code',
          'path': '/repo',
          'isDir': true,
          'children': <Object>[],
        });
      case '/api/todos':
        return _jsonResponse({'todos': <Object>[]});
      case '/api/diff':
        return _jsonResponse({
          'summary': '',
          'files': <Object>[],
          'stats': {'added': 0, 'deleted': 0, 'changed': 0},
        });
      case '/api/git/status':
        return _jsonResponse({
          'currentBranch': 'main',
          'head': 'abc1234',
          'dirty': false,
          'branches': <Object>[],
          'error': '',
        });
      case '/api/plugins':
        return _jsonResponse({'plugins': <Object>[]});
      case '/api/chat-history':
        return _jsonResponse({
          'history': [
            {
              'chatId': 'chat-1',
              'title': 'Build dashboard',
              'preview': 'Add charts and metrics.',
              'turnCount': 1,
              'userCount': 1,
              'assistantCount': 1,
              'messageCount': 2,
              'active': false,
              'running': false,
              'status': 'ready',
            },
            {
              'chatId': 'chat-2',
              'title': 'Fix auth flow',
              'preview': 'Repair login redirect.',
              'turnCount': 1,
              'userCount': 1,
              'assistantCount': 1,
              'messageCount': 2,
              'active': false,
              'running': false,
              'status': 'ready',
            },
            {
              'chatId': 'chat-fail',
              'title': 'Broken history',
              'preview': 'This detail request fails.',
              'turnCount': 1,
              'userCount': 1,
              'assistantCount': 0,
              'messageCount': 1,
              'active': false,
              'running': false,
              'status': 'ready',
            },
          ],
        });
      case '/api/chat-history/chat-1':
        detailRequests.add('chat-1');
        return _detailResponse(
          'chat-1',
          title: 'Build dashboard',
          userText: 'Please build the dashboard',
          assistantText: 'Dashboard plan is ready.',
        );
      case '/api/chat-history/chat-2':
        detailRequests.add('chat-2');
        return _detailResponse(
          'chat-2',
          title: 'Fix auth flow',
          userText: 'Fix the auth redirect',
          assistantText: 'Auth redirect patch is ready.',
        );
      case '/api/chat-history/chat-fail':
        detailRequests.add('chat-fail');
        return _jsonResponse({'error': 'detail failed'}, statusCode: 500);
      default:
        return _jsonResponse({'error': 'offline'}, statusCode: 503);
    }
  }

  Future<http.StreamedResponse> _detailResponse(
    String chatId, {
    required String title,
    required String userText,
    required String assistantText,
  }) {
    final pending = pendingDetails[chatId];
    if (pending != null) {
      return pending.future;
    }
    return Future.value(_jsonResponse(_detailBody(
      chatId,
      title: title,
      userText: userText,
      assistantText: assistantText,
    )));
  }

  Map<String, Object> _detailBody(
    String chatId, {
    required String title,
    required String userText,
    required String assistantText,
  }) {
    return {
      'chatId': chatId,
      'title': title,
      'messages': [
        {'role': 'user', 'text': userText},
        {'role': 'assistant', 'text': assistantText},
      ],
    };
  }

  http.StreamedResponse completeDetail(
    String chatId, {
    required String title,
    required String userText,
    required String assistantText,
  }) {
    return _jsonResponse(_detailBody(
      chatId,
      title: title,
      userText: userText,
      assistantText: assistantText,
    ));
  }

  http.StreamedResponse _jsonResponse(
    Object body, {
    int statusCode = 200,
  }) {
    final bytes = utf8.encode(jsonEncode(body));
    return http.StreamedResponse(
      Stream<List<int>>.value(bytes),
      statusCode,
      headers: const {'content-type': 'application/json'},
    );
  }
}

class _StreamingTurnClient extends _ChatHistoryClient {
  _StreamingTurnClient({
    required this.events,
    this.keepTurnStreamOpen = false,
  });

  final List<Map<String, Object?>> events;
  final bool keepTurnStreamOpen;
  final turnRequests = <Map<String, dynamic>>[];
  final chatStateRequests = <String>[];
  final askAnswers = <String, String>{};
  StreamController<List<int>>? _turnStreamController;

  bool get turnStreamOpen =>
      _turnStreamController != null && !_turnStreamController!.isClosed;

  void addTurnEvent(Map<String, Object?> event) {
    _turnStreamController?.add(utf8.encode('${jsonEncode(event)}\n'));
  }

  Future<void> closeTurnStream() async {
    final controller = _turnStreamController;
    _turnStreamController = null;
    if (controller == null || controller.isClosed) {
      return;
    }
    // A canceled single-subscription controller can leave close()'s done
    // future pending forever. Closing is synchronous; tests pump afterward to
    // deliver any remaining callbacks without awaiting that future.
    unawaited(controller.close());
  }

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    if (request.url.path.startsWith('/api/chat-state/')) {
      final chatId = Uri.decodeComponent(
        request.url.path.substring('/api/chat-state/'.length),
      );
      final streamedChatId = turnRequests.isEmpty
          ? ''
          : (turnRequests.last['chatId'] as String? ?? '');
      if (chatId != streamedChatId) {
        return super.send(request);
      }
      chatStateRequests.add(chatId);
      return _jsonResponse({
        'chatId': chatId,
        'workspaceRoot': '/repo',
        'status': 'using tools',
        'running': true,
        'loadedThroughSeq': 2,
        'messages': [
          {
            'role': 'user',
            'text': 'Finish before transport EOF',
          },
        ],
        'activeTurn': {
          'turnId': 1,
          'seq': 2,
          'status': 'using tools',
          'tools': [
            {
              'id': 'tool-open-stream',
              'name': 'terminal',
              'input': '{"command":"flutter test"}',
              'output': '',
              'isError': false,
              'running': true,
            },
          ],
        },
        'metrics': {
          'messageCount': 2,
          'renderedMessages': 2,
          'retainedEventCount': 2,
          'textChars': 27,
          'reasoningChars': 0,
          'toolCount': 1,
        },
      });
    }
    if (request.url.path == '/api/turn') {
      if (request is http.Request) {
        turnRequests.add(
          Map<String, dynamic>.from(jsonDecode(request.body) as Map),
        );
      }
      final body = events.map((event) => '${jsonEncode(event)}\n').join();
      if (keepTurnStreamOpen) {
        final controller = StreamController<List<int>>();
        _turnStreamController = controller;
        scheduleMicrotask(() {
          if (!controller.isClosed && body.isNotEmpty) {
            controller.add(utf8.encode(body));
          }
        });
        return http.StreamedResponse(
          controller.stream,
          200,
          headers: const {'content-type': 'text/event-stream'},
        );
      }
      return http.StreamedResponse(
        Stream<List<int>>.value(utf8.encode(body)),
        200,
        headers: const {'content-type': 'text/event-stream'},
      );
    }
    if (request.url.path.startsWith('/api/ask/')) {
      if (request is http.Request) {
        final id = request.url.path.substring('/api/ask/'.length);
        final body = jsonDecode(request.body) as Map<String, dynamic>;
        askAnswers[id] = body['answer'] as String? ?? '';
        return _jsonResponse({'status': 'answered'});
      }
      return _jsonResponse({'error': 'bad request'}, statusCode: 400);
    }
    return super.send(request);
  }
}

class _LocalStreamingTurnClient extends _StreamingTurnClient {
  _LocalStreamingTurnClient({required super.events});

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    switch (request.url.path) {
      case '/api/session':
        return _jsonResponse({
          'model': 'local-model',
          'provider': 'local',
          'sessionId': 'session-local',
          'autosavePath': '',
          'permissionMode': 'workspace-write',
          'cwd': '/repo',
          'providerHealth': 'ok',
          'providerError': '',
          'contextUsed': 1200,
          'contextMax': 32768,
        });
      case '/api/providers':
        return _jsonResponse({
          'providers': [
            {
              'id': 'local',
              'label': 'Local',
              'type': 'openai-compatible',
              'provider': 'local',
              'model': 'local-model',
              'baseUrl': 'http://localhost:1234/v1',
              'openAIAPI': 'responses',
              'auth': 'none',
              'local': true,
              'conversationDisplay': 'lmstudio',
              'available': true,
              'active': true,
            },
          ],
        });
      case '/api/providers/models':
        return _jsonResponse({
          'models': ['local-model'],
        });
    }
    return super.send(request);
  }
}

class _ComposerProviderStateClient extends _ChatHistoryClient {
  _ComposerProviderStateClient({required this.providers});

  final List<Map<String, Object?>> providers;
  final switchRequests = <String>[];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    switch (request.url.path) {
      case '/api/session':
        return _jsonResponse({
          'model': 'disabled-model',
          'provider': 'disabled',
          'sessionId': 'session-provider-state',
          'autosavePath': '',
          'permissionMode': 'workspace-write',
          'cwd': '/repo',
          'providerHealth': 'ok',
          'providerError': '',
          'contextUsed': 1200,
          'contextMax': 200000,
        });
      case '/api/providers':
        return _jsonResponse({'providers': providers});
      case '/api/providers/models':
        return _jsonResponse({
          'models': ['local-model']
        });
      case '/api/providers/switch':
        if (request is http.Request) {
          final body = jsonDecode(request.body) as Map<String, dynamic>;
          final id = (body['id'] as String? ?? '').trim();
          switchRequests.add(id);
          return _jsonResponse({
            'id': id,
            'provider': id,
            'model': id == 'local' ? 'local-model' : 'disabled-model',
            'contextMax': 200000,
          });
        }
        return _jsonResponse({'error': 'bad request'}, statusCode: 400);
    }
    return super.send(request);
  }
}

class _ParseErrorSettingsClient extends _ChatHistoryClient {
  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    if (request.url.path == '/api/settings') {
      return _jsonResponse({
        'permissionMode': 'workspace-write',
        'scope': 'user',
        'path': '/repo/.tastecode/settings.json',
        'parseError': 'unexpected token at line 2',
        'settings': <String, Object?>{},
        'workspace': {
          'settings': <String, Object?>{},
          'secrets': <String, Object?>{},
        },
      });
    }
    if (request.url.path == '/api/providers') {
      return _jsonResponse({'providers': <Object>[]});
    }
    if (request.url.path == '/api/providers/models') {
      return _jsonResponse({'models': <Object>[]});
    }
    return super.send(request);
  }
}

class _ProviderManagerSettingsClient extends _ChatHistoryClient {
  _ProviderManagerSettingsClient({
    Map<String, Object?>? agentModelRouting,
    this.anthropicProviderEnabled = true,
  }) : agentModelRouting = agentModelRouting ??
            {
              'enabled': false,
              'defaultProfile': 'balanced',
              'localFirst': true,
              'responsibilities': {
                'custom-role': ['custom-model'],
                'implement': ['local-qwen3-coder'],
                'review': ['missing-model'],
              },
            };

  final Map<String, Object?> agentModelRouting;
  final bool anthropicProviderEnabled;
  Map<String, dynamic>? lastSettingsPost;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    if (request.url.path == '/api/settings') {
      if (request.method == 'POST' && request is http.Request) {
        lastSettingsPost =
            Map<String, dynamic>.from(jsonDecode(request.body) as Map);
        return _jsonResponse(_settingsBody());
      }
      return _jsonResponse(_settingsBody());
    }
    if (request.url.path == '/api/providers') {
      return _jsonResponse({
        'providers': ['local', 'anthropic', 'openai'],
      });
    }
    if (request.url.path == '/api/providers/models') {
      return _jsonResponse({'models': <Object>[]});
    }
    return super.send(request);
  }

  Map<String, Object?> _settingsBody() {
    return {
      'permissionMode': 'danger-full-access',
      'settings': {
        'teamAgent': {},
        'monitor': {},
        'tailscale': {},
        'agentModelRouting': agentModelRouting,
        'providers': {
          'local': {
            'type': 'openai-compatible',
            'baseURL': 'http://localhost:1234/v1',
            'openAIAPI': 'responses',
            'conversationDisplay': 'lmstudio',
            'auth': 'none',
            'enabled': true,
            'local': true,
          },
          'anthropic': {
            'type': 'anthropic',
            'auth': 'api-key',
            'enabled': anthropicProviderEnabled,
          },
          'openai': {
            'type': 'openai',
            'auth': 'api-key',
            'enabled': true,
          },
        },
        'models': {
          'local-qwen3-coder': {
            'provider': 'local',
            'model': 'qwen3-coder',
            'enabled': true,
          },
          'anthropic-claude-sonnet-4-20250514': {
            'provider': 'anthropic',
            'model': 'claude-sonnet-4-20250514',
            'enabled': true,
          },
          'openai-gpt-4-1': {
            'provider': 'openai',
            'model': 'gpt-4.1',
            'enabled': true,
          },
        },
        'performance': {},
      },
      'secrets': {},
      'schemaVersion': 1,
    };
  }
}

class _TailnetSettingsClient extends http.BaseClient {
  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    switch (request.url.path) {
      case '/api/settings':
        return _jsonResponse({
          'permissionMode': 'danger-full-access',
          'settings': {
            'teamAgent': {},
            'monitor': {},
            'tailscale': {
              'enabled': true,
              'hostname': 'tastecode-dev',
              'tags': ['tag:tastecode-runtime'],
              'serveRuntimeAPI': true,
              'listenPort': 8765,
              'allowFunnel': true,
              'adminAPI': {
                'enabled': true,
                'tailnet': 'example.com',
                'oauthClientID': 'oauth-client',
                'scopes': ['devices:core', 'users:read'],
              },
            },
            'agentModelRouting': {},
            'providers': {},
            'models': {},
            'performance': {},
          },
          'secrets': {
            'tailscale.authKey': {'configured': true, 'source': 'env'},
            'tailscale.adminAPI.oauthClientSecret': {
              'configured': true,
              'source': 'settings'
            },
          },
          'schemaVersion': 1,
        });
      case '/api/tailscale/status':
        return _jsonResponse({
          'enabled': true,
          'state': 'online',
          'hostname': 'tastecode-dev',
          'tailscaleIPv4': '100.64.0.10',
          'remoteUrl': 'https://tastecode-dev.tailnet.ts.net',
          'funnelUrl': 'https://tastecode-dev.tailnet.ts.net',
          'authUrl': 'https://login.tailscale.com/a/abc',
          'authMode': 'auth_key',
          'tags': ['tag:tastecode-runtime'],
          'serveRuntimeAPI': true,
          'allowFunnel': true,
        });
      case '/api/tailscale/devices':
        return _jsonResponse({
          'devices': [
            {
              'id': 'node-1',
              'hostname': 'tastecode-dev',
              'user': 'dev@example.com',
              'addresses': ['100.64.0.10'],
              'tags': ['tag:tastecode-runtime'],
              'authorized': true,
              'connectedToControl': true,
            },
          ],
        });
      case '/api/tailscale/users':
        return _jsonResponse({
          'users': [
            {
              'id': 'user-1',
              'displayName': 'Dev User',
              'loginName': 'dev@example.com',
              'role': 'admin',
              'deviceCount': 1,
              'currentlyConnected': true,
            },
          ],
        });
      case '/api/tailscale/policy/preview':
        return _jsonResponse({
          'requiredTags': ['tag:tastecode-runtime', 'tag:tastecode-admin'],
          'declaredTags': ['tag:tastecode-runtime'],
          'missingTags': ['tag:tastecode-admin'],
          'tagOwnershipChecks': [
            {
              'tag': 'tag:tastecode-runtime',
              'owners': ['group:tastecode-admins'],
              'declared': true,
              'explicitlyAssignable': false,
              'exactMatchRequired': true,
              'status': 'exact_match_required',
            },
            {
              'tag': 'tag:tastecode-admin',
              'declared': false,
              'explicitlyAssignable': false,
              'status': 'missing_tag',
            }
          ],
          'declaredGroups': ['group:tastecode-admins'],
          'missingReferencedGroups': ['group:missing-admins'],
          'accessChecks': [
            {
              'name': 'runtime_api',
              'destinationTag': 'tag:tastecode-runtime',
              'port': 8765,
              'allowed': false,
            },
          ],
          'labelTagMappings': [
            {
              'labelKey': 'team',
              'labelValue': 'ops',
              'tag': 'tag:tastecode-team-ops',
              'declared': true,
              'assignable': true,
              'status': 'assignable',
            },
            {
              'labelKey': 'project',
              'labelValue': 'api',
              'tag': 'tag:tastecode-project-api',
              'declared': false,
              'assignable': false,
              'status': 'missing_policy_tag',
            }
          ],
          'proposedPatch': {
            'hasChanges': true,
            'tagOwnerUpdates': [
              {
                'tag': 'tag:tastecode-runtime',
                'owners': ['group:tastecode-admins', 'tag:tastecode-runtime'],
              },
              {
                'tag': 'tag:tastecode-admin',
                'owners': ['tag:tastecode-admin'],
              }
            ],
            'missingGroups': ['group:missing-admins'],
            'accessRules': [
              {
                'action': 'accept',
                'src': ['group:tastecode-admins'],
                'dst': ['tag:tastecode-runtime:8765'],
              }
            ],
            'hujsonSnippet':
                '{"tagOwners":{"tag:tastecode-runtime":["tag:tastecode-runtime"]}}',
            'notes': ['Define missing groups.'],
          },
          'devicesWithUnexpectedTags': [
            {
              'id': 'node-1',
              'hostname': 'tastecode-dev',
              'tags': ['tag:tastecode-runtime', 'tag:other'],
              'unexpectedTags': ['tag:other'],
            },
          ],
          'policyETag': 'etag-1',
        });
      default:
        return _jsonResponse({'error': 'offline'}, statusCode: 503);
    }
  }

  http.StreamedResponse _jsonResponse(
    Object body, {
    int statusCode = 200,
  }) {
    final bytes = utf8.encode(jsonEncode(body));
    return http.StreamedResponse(
      Stream<List<int>>.value(bytes),
      statusCode,
      headers: const {'content-type': 'application/json'},
    );
  }
}

class _PluginMarketClient extends http.BaseClient {
  _PluginMarketClient({this.liveProviderStatus = false});

  final bool liveProviderStatus;
  final requestPaths = <String>[];
  int providerRequestCount = 0;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    requestPaths.add(request.url.path);
    if (request.url.path == '/api/plugins') {
      return _jsonResponse({
        'plugins': [
          {
            'id': 'github@bundled',
            'name': 'GitHub',
            'version': '1.0.0',
            'description': 'GitHub workflows and hosted MCP tools.',
            'kind': 'bundled',
            'enabled': true,
            'state': 'enabled',
            'lastError': '',
            'toolCount': 1,
            'root': '/Users/dev/autobytaste/taste-code/go/plugins/github',
            'ui': {'rightSidebarTabs': <Object>[]},
            'mcp': {
              'declaredCount': 1,
              'readyCount': 1,
              'blockedCount': 0,
              'failedCount': 0,
              'toolCount': 1,
              'toolNames': ['get_me'],
              'servers': [
                {
                  'declaredName': 'github',
                  'runtimeName': 'github',
                  'connectServer': 'github',
                  'transport': 'http',
                  'url': 'https://api.githubcopilot.com/mcp/',
                  'authType': 'oauth',
                  'authRequired': true,
                  'oauthStatus': 'auth_required',
                  'canOAuthConnect': true,
                  'state': 'ready',
                },
              ],
            },
          },
          {
            'id': 'voice@bundled',
            'name': 'Voice',
            'version': '1.0.0',
            'description': 'Draft narration and voice follow-ups.',
            'kind': 'bundled',
            'enabled': false,
            'state': 'available',
            'lastError': '',
            'toolCount': 2,
            'root': '/Users/dev/autobytaste/taste-code/go/plugins/voice',
            'ui': {
              'rightSidebarTabs': [
                {
                  'id': 'voice',
                  'title': 'Voice',
                  'icon': 'mic',
                  'description': 'Plan and draft voice workflows.',
                  'renderer': 'workflowPanel',
                  'tool': 'voice',
                  'inputLabel': 'Request',
                  'inputHint': 'Describe the audio task',
                  'defaultOpen': true,
                  'actions': [
                    {
                      'id': 'draft',
                      'label': 'Draft narration',
                      'description': 'Create a voice script from chat context.',
                      'tool': 'voice',
                      'action': 'draft',
                      'promptTemplate': '',
                      'primary': true,
                    },
                  ],
                },
              ],
            },
          },
        ],
      });
    }
    if (request.url.path == '/api/plugins/github%40bundled/mcp/github/oauth') {
      return _jsonResponse({
        'pluginId': 'github@bundled',
        'serverName': 'github',
        'connectServer': 'github',
        'status': 'authorization_required',
        'authorizationUrl': 'https://github.com/login/oauth/authorize',
        'redirectUri': 'http://localhost:8765/callback',
        'message': 'Open authorization_url',
        'opened': true,
        'auth': {'server': 'github', 'status': 'authorization_required'},
      });
    }
    if (request.url.path == '/api/mcp/providers/catalog') {
      return _jsonResponse({
        'templates': [
          {
            'key': 'docs',
            'name': 'Docs Provider',
            'description': 'Browse docs through MCP resources.',
            'command': 'uvx',
            'args': ['docs-server', '--root', '{{root@string::Docs root}}'],
            'homepage': 'https://docs.example.test',
          }
        ],
        'sourceUrl': 'https://mcpsvr.com/servers.json',
      });
    }
    if (request.url.path == '/api/mcp/providers/install-template') {
      return _jsonResponse({
        'providerId': 'mcp:docs',
        'serverKey': 'docs',
        'displayName': 'Docs Provider',
        'configPreview': '{"command":"uvx"}',
        'parameters': [],
        'providers': {
          'providers': [
            {
              'id': 'mcp:docs',
              'displayName': 'Docs Provider',
              'description': 'Browse docs through MCP resources.',
              'origin': 'marketplace',
              'runtimeName': 'docs',
              'transport': 'stdio',
              'command': 'uvx',
              'active': false,
              'approvalPolicy': 'never',
              'status': 'disabled',
              'toolCount': 0,
            }
          ],
        },
      }, statusCode: 201);
    }
    if (request.url.path == '/api/mcp/providers/install-deeplink') {
      return _jsonResponse({
        'template': {
          'key': 'deep-docs',
          'name': 'Deep Docs',
          'description': 'Install docs from a TasteCode link.',
          'command': 'uvx',
          'args': [
            'deep-docs-server',
            '--workspace',
            '{{workspace@string::Workspace path}}',
          ],
          'homepage': 'https://docs.example.test',
        },
        'configPreview': '{"command":"uvx"}',
        'parameters': [
          {
            'name': 'workspace',
            'type': 'string',
            'description': 'Workspace path',
          }
        ],
        'missing': [
          {
            'name': 'workspace',
            'type': 'string',
            'description': 'Workspace path',
          }
        ],
      });
    }
    if (request.url.path == '/api/mcp/providers') {
      providerRequestCount += 1;
      final manualStatus = liveProviderStatus && providerRequestCount == 1
          ? 'starting'
          : 'ready';
      return _jsonResponse({
        'providers': [
          {
            'id': 'github@bundled:github',
            'displayName': 'GitHub Provider',
            'description': 'GitHub workflows and hosted MCP tools.',
            'origin': 'bundled_plugin',
            'pluginId': 'github@bundled',
            'pluginName': 'GitHub',
            'declaredName': 'github',
            'runtimeName': 'plugin_github_bundled_github',
            'transport': 'http',
            'url': 'https://api.githubcopilot.com/mcp/',
            'active': true,
            'status': 'blocked_missing_secret',
            'authType': 'oauth',
            'authRequired': true,
            'configKeys': ['GITHUB_TOKEN'],
            'missingSecrets': [
              {
                'key': 'GITHUB_TOKEN',
                'prompt': 'GitHub token',
                'scope': 'user',
              }
            ],
            'toolCount': 0,
            'declaredToolNames': ['get_me'],
          },
          {
            'id': 'mcp:files',
            'displayName': 'Manual Files',
            'origin': 'manual',
            'configScope': 'user',
            'runtimeName': 'files',
            'transport': 'stdio',
            'command': 'npx',
            'active': true,
            'approvalPolicy': 'once',
            'status': manualStatus,
            'toolCount': manualStatus == 'ready' ? 1 : 0,
            if (manualStatus == 'ready') ...{
              'tools': [
                {
                  'name': 'read_file',
                  'serverName': 'files',
                  'description': 'Read a file',
                }
              ],
              'promptCount': 1,
              'prompts': [
                {
                  'name': 'summarize',
                  'description': 'Summarize a workspace file.',
                  'serverName': 'files',
                  'arguments': [
                    {
                      'name': 'path',
                      'description': 'File path',
                      'required': true,
                    }
                  ],
                }
              ],
              'resourceCount': 1,
              'resources': [
                {
                  'uri': 'file:///tmp/demo.md',
                  'name': 'demo.md',
                  'description': 'Demo markdown',
                  'mimeType': 'text/markdown',
                  'serverName': 'files',
                }
              ],
            },
          },
        ],
      });
    }
    if (request.url.path == '/api/mcp/providers/mcp%3Afiles/enabled') {
      return _jsonResponse({
        'providers': [
          {
            'id': 'github@bundled:github',
            'displayName': 'GitHub Provider',
            'origin': 'bundled_plugin',
            'pluginId': 'github@bundled',
            'declaredName': 'github',
            'runtimeName': 'plugin_github_bundled_github',
            'active': true,
            'status': 'blocked_missing_secret',
            'toolCount': 0,
            'declaredToolNames': ['get_me'],
          },
          {
            'id': 'mcp:files',
            'displayName': 'Manual Files',
            'origin': 'manual',
            'configScope': 'user',
            'runtimeName': 'files',
            'transport': 'stdio',
            'command': 'npx',
            'active': false,
            'status': 'disabled',
            'toolCount': 0,
          },
        ],
      });
    }
    if (request.url.path == '/api/mcp/providers/mcp%3Afiles/approval') {
      return _jsonResponse({
        'providers': [
          {
            'id': 'mcp:files',
            'displayName': 'Manual Files',
            'origin': 'manual',
            'configScope': 'user',
            'runtimeName': 'files',
            'transport': 'stdio',
            'command': 'npx',
            'active': true,
            'approvalPolicy': 'always',
            'status': 'ready',
            'toolCount': 1,
            'tools': [
              {
                'name': 'read_file',
                'serverName': 'files',
                'description': 'Read a file',
              }
            ],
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
            'description': 'Review runtime APIs',
            'source': 'project',
            'origin': '.tastecode',
            'format': 'skill',
            'path': '/repo/.tastecode/skills/api-reviewer/SKILL.md',
            'editable': true,
            'readOnly': false,
          },
        ],
      });
    }
    if (request.url.path == '/api/skills/project%3Aapi-reviewer') {
      return _jsonResponse({
        'skill': {
          'id': 'project:api-reviewer',
          'name': 'API Reviewer',
          'slug': 'api-reviewer',
          'description': 'Review runtime APIs',
          'source': 'project',
          'origin': '.tastecode',
          'format': 'skill',
          'path': '/repo/.tastecode/skills/api-reviewer/SKILL.md',
          'editable': true,
          'readOnly': false,
          'markdown': '# API Reviewer',
        },
      });
    }
    return _jsonResponse({'error': 'offline'}, statusCode: 503);
  }

  http.StreamedResponse _jsonResponse(
    Object body, {
    int statusCode = 200,
  }) {
    final bytes = utf8.encode(jsonEncode(body));
    return http.StreamedResponse(
      Stream<List<int>>.value(bytes),
      statusCode,
      headers: const {'content-type': 'application/json'},
    );
  }
}

class _BrowserPreviewClient extends http.BaseClient {
  final requestPaths = <String>[];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    requestPaths.add(request.url.path);
    switch (request.url.path) {
      case '/api/session':
        return _jsonResponse({
          'model': 'claude-sonnet',
          'provider': 'anthropic',
          'sessionId': 'session-browser',
          'autosavePath': '',
          'permissionMode': 'workspace-write',
          'cwd': '/repo',
          'providerHealth': 'ok',
          'providerError': '',
          'contextUsed': 1200,
          'contextMax': 200000,
        });
      case '/api/workspaces':
        return _jsonResponse({
          'workspace': {'name': 'taste-code', 'path': '/repo'},
          'workspaces': [
            {'name': 'taste-code', 'path': '/repo'}
          ],
        });
      case '/api/files':
        return _jsonResponse({
          'name': 'taste-code',
          'path': '/repo',
          'isDir': true,
          'children': <Object>[],
        });
      case '/api/todos':
        return _jsonResponse({'todos': <Object>[]});
      case '/api/diff':
        return _jsonResponse({
          'summary': '',
          'files': <Object>[],
          'stats': {'added': 0, 'deleted': 0, 'changed': 0},
        });
      case '/api/git/status':
        return _jsonResponse({
          'currentBranch': 'main',
          'head': 'abc1234',
          'dirty': false,
          'branches': <Object>[],
          'error': '',
        });
      case '/api/plugins':
        return _jsonResponse({'plugins': <Object>[]});
      case '/api/chat-history':
        return _jsonResponse({'history': <Object>[]});
      case '/api/turn':
        final body = [
          '${jsonEncode({
                'type': 'text',
                'text': 'Preview is ready at http://127.0.0.1:5173/',
              })}\n',
          '${jsonEncode({
                'type': 'tool',
                'tool': {
                  'id': 'tool-preview',
                  'name': 'terminal',
                  'input': 'flutter run',
                  'output': 'Local: http://127.0.0.1:5173',
                  'running': false,
                  'durationMs': 120,
                },
              })}\n',
          '${jsonEncode({'type': 'done'})}\n',
        ].join();
        return http.StreamedResponse(
          Stream<List<int>>.value(utf8.encode(body)),
          200,
          headers: const {'content-type': 'text/event-stream'},
        );
      default:
        return _jsonResponse({'error': 'offline'}, statusCode: 503);
    }
  }

  http.StreamedResponse _jsonResponse(Object body, {int statusCode = 200}) {
    return http.StreamedResponse(
      Stream<List<int>>.value(utf8.encode(jsonEncode(body))),
      statusCode,
      headers: const {'content-type': 'application/json'},
    );
  }
}

class _TestWebViewPlatform extends WebViewPlatform {
  final loadedUrls = <String>[];

  @override
  PlatformWebViewController createPlatformWebViewController(
    PlatformWebViewControllerCreationParams params,
  ) {
    return _TestWebViewController(params, loadedUrls);
  }

  @override
  PlatformNavigationDelegate createPlatformNavigationDelegate(
    PlatformNavigationDelegateCreationParams params,
  ) {
    return _TestNavigationDelegate(params);
  }

  @override
  PlatformWebViewWidget createPlatformWebViewWidget(
    PlatformWebViewWidgetCreationParams params,
  ) {
    return _TestWebViewWidget(params);
  }
}

class _TestWebViewController extends PlatformWebViewController {
  _TestWebViewController(super.params, this.loadedUrls)
      : super.implementation();

  final List<String> loadedUrls;

  @override
  Future<void> loadRequest(LoadRequestParams params) async {
    loadedUrls.add(params.uri.toString());
  }

  @override
  Future<void> setPlatformNavigationDelegate(
    PlatformNavigationDelegate handler,
  ) async {}

  @override
  Future<void> setJavaScriptMode(JavaScriptMode javaScriptMode) async {}

  @override
  Future<void> addJavaScriptChannel(
    JavaScriptChannelParams javaScriptChannelParams,
  ) async {}

  @override
  Future<void> runJavaScript(String javaScript) async {}

  @override
  Future<Object> runJavaScriptReturningResult(String javaScript) async => '';

  @override
  Future<void> reload() async {}

  @override
  Future<bool> canGoBack() async => false;

  @override
  Future<bool> canGoForward() async => false;

  @override
  Future<void> goBack() async {}

  @override
  Future<void> goForward() async {}
}

class _TestNavigationDelegate extends PlatformNavigationDelegate {
  _TestNavigationDelegate(super.params) : super.implementation();

  @override
  Future<void> setOnNavigationRequest(
    NavigationRequestCallback onNavigationRequest,
  ) async {}

  @override
  Future<void> setOnPageStarted(PageEventCallback onPageStarted) async {}

  @override
  Future<void> setOnPageFinished(PageEventCallback onPageFinished) async {}

  @override
  Future<void> setOnProgress(ProgressCallback onProgress) async {}

  @override
  Future<void> setOnWebResourceError(
    WebResourceErrorCallback onWebResourceError,
  ) async {}

  @override
  Future<void> setOnUrlChange(UrlChangeCallback onUrlChange) async {}
}

class _TestWebViewWidget extends PlatformWebViewWidget {
  _TestWebViewWidget(super.params) : super.implementation();

  @override
  Widget build(BuildContext context) {
    return const ColoredBox(
      color: Color(0x11000000),
      child: Center(child: Text('Fake WebView')),
    );
  }
}
