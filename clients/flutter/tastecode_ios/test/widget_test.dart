import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:tastecode_ios/main.dart';

Future<void> pumpIosApp(
  WidgetTester tester, {
  required TasteCodeApi api,
  bool initiallyPaired = false,
}) async {
  await tester.pumpWidget(
    TasteCodeIosApp(api: api, initiallyPaired: initiallyPaired),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 120));
}

void useTallIosTestSurface(WidgetTester tester) {
  tester.view.physicalSize = const Size(900, 1000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

void main() {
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
        injectBrainstorming: false,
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

  TestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('first run shows iPhone pairing flow', (tester) async {
    await pumpIosApp(
      tester,
      api: TasteCodeApi(baseUrl: ''),
    );

    expect(find.text('TasteCode'), findsOneWidget);
    expect(find.text('Pair Mac Runtime'), findsOneWidget);
    expect(find.byKey(const ValueKey('ios-pair-url')), findsOneWidget);
    expect(find.byKey(const ValueKey('ios-pair-code')), findsOneWidget);
    expect(find.text('https://your-runtime.example.com'), findsWidgets);
    expect(find.text('http://192.168.100.214:8765'), findsNothing);
    expect(find.byType(NavigationBar), findsNothing);
  });

  testWidgets('pairing refuses placeholder runtime URL', (tester) async {
    await pumpIosApp(
      tester,
      api: TasteCodeApi(baseUrl: ''),
    );

    await tester.enterText(
        find.byKey(const ValueKey('ios-pair-code')), '123456');
    await tester.tap(find.byKey(const ValueKey('ios-pair-button')));
    await tester.pump();

    expect(find.text('Enter a valid runtime URL and pairing code.'),
        findsOneWidget);
  });

  testWidgets('paired app shows reference-style chat home', (tester) async {
    await pumpIosApp(
      tester,
      api: _pairedApi(),
      initiallyPaired: true,
    );

    expect(find.byType(NavigationBar), findsNothing);
    expect(find.byType(AppBar), findsNothing);
    expect(find.text('Gemini Flash'), findsOneWidget);
    expect(find.text('Hi Cuong'), findsOneWidget);
    expect(find.text('Where should we start?'), findsOneWidget);
    expect(find.text('Review changes'), findsOneWidget);
    expect(find.byKey(const ValueKey('ios-chat-composer')), findsOneWidget);
  });

  testWidgets('right panel opens as full-height mobile side panel',
      (tester) async {
    await pumpIosApp(
      tester,
      api: _pairedApi(),
      initiallyPaired: true,
    );

    await tester.tap(find.byTooltip('More'));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('ios-right-panel')), findsOneWidget);
    expect(find.text('Right panel'), findsOneWidget);
    expect(find.text('Approvals'), findsOneWidget);
    expect(find.text('Review'), findsOneWidget);
    expect(find.text('Runtime'), findsOneWidget);
    expect(find.text('Settings'), findsOneWidget);
  });

  testWidgets('left sidebar opens simple project history drawer',
      (tester) async {
    await pumpIosApp(
      tester,
      api: _pairedApi(),
      initiallyPaired: true,
    );

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('ios-left-sidebar')), findsOneWidget);
    expect(find.text('PROJECTS'), findsOneWidget);
    expect(find.text('Runtime online'), findsWidgets);
    expect(find.text('taste-code'), findsWidgets);
    expect(find.byKey(const ValueKey('ios-left-sidebar-new-chat')),
        findsOneWidget);
    expect(find.text('New Chat'), findsOneWidget);
    expect(find.text('Plugins Manager'), findsOneWidget);
    expect(find.text('Project Manager'), findsOneWidget);
    expect(find.text('Build iOS shell'), findsOneWidget);
    expect(find.text('Runtime'), findsOneWidget);
  });

  testWidgets('left sidebar opens project chat history', (tester) async {
    await pumpIosApp(
      tester,
      api: _pairedApi(),
      initiallyPaired: true,
    );

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Build iOS shell'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    expect(find.text('Restore the iOS sidebar'), findsWidgets);
    expect(find.text('Use simple Apple-style lists.'), findsOneWidget);
  });

  testWidgets(
      'mobile archive removes inactive project history without changing conversation',
      (tester) async {
    useTallIosTestSurface(tester);
    final client = _IosRuntimeClient();
    await pumpIosApp(
      tester,
      api: _pairedApiWithClient(client),
      initiallyPaired: true,
    );

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Build iOS shell'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(find.text('Restore the iOS sidebar'), findsWidgets);

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();
    expect(find.text('Inactive research chat'), findsOneWidget);
    await tester.tap(find.byIcon(Icons.archive_outlined).last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Archive').last);
    await tester.pumpAndSettle();

    expect(client.archiveRequests, contains('chat-2'));
    expect(find.text('Inactive research chat'), findsNothing);
    expect(find.text('Restore the iOS sidebar'), findsWidgets);
    expect(find.text('Use simple Apple-style lists.'), findsWidgets);
  });

  testWidgets(
      'mobile archive active project history switches to blank project chat',
      (tester) async {
    useTallIosTestSurface(tester);
    final client = _IosRuntimeClient();
    await pumpIosApp(
      tester,
      api: _pairedApiWithClient(client),
      initiallyPaired: true,
    );

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Build iOS shell'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(find.text('Restore the iOS sidebar'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.archive_outlined).first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Archive').last);
    await tester.pumpAndSettle();

    expect(client.archiveRequests, contains('chat-1'));
    expect(find.text('Build iOS shell'), findsNothing);
    expect(find.text('Restore the iOS sidebar'), findsNothing);
    expect(find.text('Where should we start?'), findsOneWidget);
  });

  testWidgets('mobile archive running project history item is guarded',
      (tester) async {
    useTallIosTestSurface(tester);
    final client = _IosRuntimeClient(chat2Running: true);
    await pumpIosApp(
      tester,
      api: _pairedApiWithClient(client),
      initiallyPaired: true,
    );

    await tester.pump(const Duration(milliseconds: 500));
    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();

    final archiveButtons = find.byIcon(Icons.archive_outlined);
    expect(archiveButtons, findsWidgets);
    await tester.tap(archiveButtons.last, warnIfMissed: false);
    await tester.pumpAndSettle();

    expect(client.archiveRequests, isEmpty);
  });

  testWidgets('left sidebar new chat clears current conversation',
      (tester) async {
    await pumpIosApp(
      tester,
      api: _pairedApi(),
      initiallyPaired: true,
    );

    await tester.enterText(
      find.byKey(const ValueKey('ios-chat-composer')),
      'Summarize this project',
    );
    await tester.tap(find.byKey(const ValueKey('ios-send-button')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    expect(find.text('Summarize this project'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('ios-menu-button')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('ios-left-sidebar-new-chat')));
    await tester.pumpAndSettle();

    expect(find.text('Where should we start?'), findsOneWidget);
    expect(find.text('Summarize this project'), findsNothing);
  });

  testWidgets('offline paired runtime shows reconnect action', (tester) async {
    await pumpIosApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        pairingToken: 'paired-token',
        client: _OfflineRuntimeClient(),
      ),
      initiallyPaired: true,
    );

    await tester.pump(const Duration(milliseconds: 300));

    expect(find.textContaining('Service Unavailable'), findsOneWidget);
    expect(find.text('Reconnect'), findsOneWidget);
  });

  testWidgets('pairing code can be pasted from copied text', (tester) async {
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.getData') {
          return <String, Object?>{
            'text': 'TasteCode pairing code: 123-456',
          };
        }
        return null;
      },
    );
    addTearDown(() {
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform,
        null,
      );
    });
    await pumpIosApp(
      tester,
      api: TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: _IosRuntimeClient(),
      ),
    );

    expect(find.text('Paste pairing code'), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('ios-paste-pair-code-button')));
    await tester.pump();

    final codeField = tester.widget<TextField>(
      find.byKey(const ValueKey('ios-pair-code')),
    );
    expect(codeField.controller?.text, '123456');
  });

  testWidgets('chat composer streams assistant response', (tester) async {
    await pumpIosApp(
      tester,
      api: _pairedApi(),
      initiallyPaired: true,
    );

    await tester.enterText(
      find.byKey(const ValueKey('ios-chat-composer')),
      'Summarize this project',
    );
    await tester.tap(find.byKey(const ValueKey('ios-send-button')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    expect(find.text('Summarize this project'), findsOneWidget);
    expect(find.text('Hello from the paired Mac runtime.'), findsOneWidget);
  });
}

class _OfflineRuntimeClient extends http.BaseClient {
  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    return http.StreamedResponse(
      Stream.value(utf8.encode('Service Unavailable')),
      503,
      headers: {'content-type': 'text/plain'},
    );
  }
}

TasteCodeApi _pairedApi() {
  final client = _IosRuntimeClient();
  return _pairedApiWithClient(client);
}

TasteCodeApi _pairedApiWithClient(_IosRuntimeClient client) {
  return TasteCodeApi(
    baseUrl: 'http://runtime.test',
    pairingToken: 'paired-token',
    client: client,
    streamClientFactory: () => client,
  );
}

class _IosRuntimeClient extends http.BaseClient {
  _IosRuntimeClient({this.chat2Running = false});

  final bool chat2Running;
  final archivedIds = <String>{};
  final archiveRequests = <String>[];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final path = request.url.path;
    if (request.method == 'POST' && path.startsWith('/api/chat-history/')) {
      final chatId = Uri.decodeComponent(path.split('/').last);
      archiveRequests.add(chatId);
      archivedIds.add(chatId);
      return _jsonResponse({'archived': 1, 'removed': 1});
    }
    if (path == '/api/session') {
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
    }
    if (path == '/api/workspaces') {
      return _jsonResponse({
        'workspace': {'name': 'taste-code', 'path': '/repo'},
        'workspaces': [
          {'name': 'taste-code', 'path': '/repo'}
        ],
      });
    }
    if (path == '/api/mobile/push/status') {
      return _jsonResponse({
        'enabled': true,
        'registered': true,
        'relayUrl': 'https://push.example.com',
        'lastError': '',
        'lastEvent': 'approval_needed',
        'registeredAt': '2026-05-11T00:00:00Z',
      });
    }
    if (path == '/api/chat-history') {
      final history = [
        {
          'chatId': 'chat-1',
          'title': 'Build iOS shell',
          'preview': 'Use simple Apple-style lists.',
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
          'title': 'Inactive research chat',
          'preview': 'Keep current chat visible.',
          'turnCount': 1,
          'userCount': 1,
          'assistantCount': 1,
          'messageCount': 2,
          'active': false,
          'running': chat2Running,
          'status': chat2Running ? 'running' : 'ready',
        },
      ].where((item) => !archivedIds.contains(item['chatId'])).toList();
      return _jsonResponse({'history': history});
    }
    if (path == '/api/chat-history/chat-1') {
      return _jsonResponse({
        'chatId': 'chat-1',
        'title': 'Build iOS shell',
        'messages': [
          {'role': 'user', 'text': 'Restore the iOS sidebar'},
          {'role': 'assistant', 'text': 'Use simple Apple-style lists.'},
        ],
      });
    }
    if (path == '/api/chat-history/chat-2') {
      return _jsonResponse({
        'chatId': 'chat-2',
        'title': 'Inactive research chat',
        'messages': [
          {'role': 'user', 'text': 'Current visible prompt'},
          {'role': 'assistant', 'text': 'Current visible answer'},
        ],
      });
    }
    if (path == '/api/turn') {
      final events = [
        jsonEncode({
          'type': 'text',
          'text': 'Hello from the paired Mac runtime.',
        }),
        jsonEncode({
          'type': 'done',
          'result': {
            'output': 'Hello from the paired Mac runtime.',
            'tools': [],
            'context': {'used': 1200, 'max': 200000},
          },
        }),
      ].join('\n');
      return http.StreamedResponse(Stream.value(utf8.encode('$events\n')), 200);
    }
    return _jsonResponse({'error': 'not found'}, statusCode: 404);
  }

  http.StreamedResponse _jsonResponse(
    Map<String, Object?> body, {
    int statusCode = 200,
  }) {
    return http.StreamedResponse(
      Stream.value(utf8.encode(jsonEncode(body))),
      statusCode,
      headers: {'content-type': 'application/json'},
    );
  }
}
