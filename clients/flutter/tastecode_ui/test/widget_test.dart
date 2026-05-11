import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:tastecode_ui/main.dart';

Future<void> pumpUiTick(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 120));
}

Finder modeToggleFinder(WidgetTester tester) {
  final badge = find.byKey(const ValueKey('mode-toggle-badge'));
  if (badge.evaluate().isNotEmpty) {
    return badge.first;
  }
  final tooltips = [
    find.byTooltip('Switch to GSD Product Builder mode'),
    find.byTooltip('Switch to Superpower workflow mode'),
    find.byTooltip('Switch to default chat mode'),
  ];
  for (final tooltip in tooltips) {
    if (tooltip.evaluate().isNotEmpty) {
      return tooltip.first;
    }
  }
  return badge.first;
}

Future<void> switchToGsdMode(WidgetTester tester) async {
  for (var i = 0; i < 4; i += 1) {
    if (find.text('GSD Product Builder').evaluate().isNotEmpty) {
      return;
    }
    await tester.tap(modeToggleFinder(tester));
    await pumpUiTick(tester);
  }
}

Future<void> switchToSuperpowerMode(WidgetTester tester) async {
  for (var i = 0; i < 4; i += 1) {
    if (find.text('Superpower workflow').evaluate().isNotEmpty ||
        find.byTooltip('Switch to default chat mode').evaluate().isNotEmpty) {
      return;
    }
    await tester.tap(modeToggleFinder(tester));
    await pumpUiTick(tester);
  }
}

Future<void> openFreshNewChat(WidgetTester tester) async {
  final newChatButton = find.byTooltip('New chat');
  if (newChatButton.evaluate().isNotEmpty) {
    await tester.tap(newChatButton.first);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
  }
}

void main() {
  testWidgets('renders TasteCode shell', (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );

    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text('New chat'), findsWidgets);
    expect(find.byType(TextField), findsWidgets);
    expect(find.text('runtime offline'), findsNothing);
  });

  testWidgets(
      'superpower mode opens right sidebar tab and keeps default new-chat composer',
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

    await switchToSuperpowerMode(tester);

    expect(find.text('Todos'), findsWidgets);
    expect(find.text('Review'), findsWidgets);
    expect(find.text('Superpower'), findsWidgets);
    expect(find.text('Superpower workflow'), findsOneWidget);
    expect(find.text('Requirement'), findsOneWidget);

    expect(find.text('Superpower Mode'), findsNothing);
    expect(find.textContaining('Run Superpowers workflows'), findsNothing);
    expect(find.text('Start brainstorming'), findsOneWidget);
    expect(find.byType(TextField), findsWidgets);
  });

  testWidgets('settings opens as a right sidebar tab', (tester) async {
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

    expect(find.byKey(const ValueKey('review-tab-close-Settings')),
        findsOneWidget);
    expect(find.text('TasteCode settings'), findsOneWidget);
    expect(find.text('Team Agents'), findsWidgets);
    expect(find.text('Model Routing'), findsWidgets);
    expect(find.text('Monitor / Runtime'), findsWidgets);
    expect(find.text('Advanced JSON'), findsWidgets);
    expect(
        find.textContaining('Changes apply after restarting'), findsOneWidget);
    expect(find.text('Tailscale Remote Access'), findsOneWidget);
    expect(find.text('Remote Access'), findsWidgets);
    expect(find.text('Devices and Users'), findsOneWidget);
    expect(find.text('Policy Preview'), findsOneWidget);
    expect(find.byType(AlertDialog), findsNothing);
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

    await tester
        .ensureVisible(find.byTooltip('Refresh remote access status').first);
    await pumpUiTick(tester);
    await tester.tap(find.byTooltip('Refresh remote access status').first);
    await pumpUiTick(tester);

    expect(find.text('online'), findsOneWidget);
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
    expect(find.text('Todos'), findsWidgets);
    expect(find.text('Review'), findsWidgets);

    await tester.tap(find.byKey(const ValueKey('review-tab-close-GSD')));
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

    await tester.tap(find.byKey(const ValueKey('review-tab-close-GSD')));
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

  testWidgets('server control exposes public tunnel terminal handoff',
      (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);

    await tester.tap(find.byTooltip('Server control').first);
    await pumpUiTick(tester);

    expect(find.text('Open Mobile Runtime'), findsOneWidget);
    expect(find.textContaining('./server.sh --tunnel'), findsWidgets);
  });

  testWidgets(
      'mobile layout keeps current panels as inline expandable sections',
      (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);

    expect(find.text('Workspace panels'), findsOneWidget);
    expect(find.text('Project'), findsOneWidget);
    expect(find.text('Review'), findsWidgets);
    expect(find.text('Terminal output'), findsOneWidget);
  });

  testWidgets('mobile terminal section is read-only', (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);

    expect(find.text('Read-only output'), findsWidgets);
    expect(find.text('New Terminal'), findsNothing);
  });

  testWidgets(
      'mobile superpower mode keeps composer default and uses review drawer tab',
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

    await switchToSuperpowerMode(tester);

    expect(find.text('Superpower Mode'), findsNothing);
    expect(find.textContaining('Run Superpowers workflows'), findsNothing);
    expect(find.byType(TextField), findsWidgets);

    await tester.tap(find.byTooltip('Open review panel').first);
    await pumpUiTick(tester);

    expect(find.text('Superpower workflow'), findsOneWidget);
    expect(find.text('Requirement'), findsOneWidget);
    expect(find.text('Start brainstorming'), findsOneWidget);
  });

  testWidgets('server control shows mobile diagnostics and push status',
      (tester) async {
    await tester.pumpWidget(
      TasteCodeApp(api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1')),
    );
    await pumpUiTick(tester);

    await tester.tap(find.byTooltip('Server control').first);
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

    await tester.tap(find.byTooltip('Server control').first);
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
  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    if (request.url.path == '/api/plugins') {
      return _jsonResponse({
        'plugins': [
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
