import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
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

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('first run shows iPhone pairing flow', (tester) async {
    await pumpIosApp(
      tester,
      api: TasteCodeApi(baseUrl: 'http://127.0.0.1:1'),
    );

    expect(find.text('TasteCode'), findsOneWidget);
    expect(find.text('Pair Mac Runtime'), findsOneWidget);
    expect(find.byKey(const ValueKey('ios-pair-url')), findsOneWidget);
    expect(find.byKey(const ValueKey('ios-pair-code')), findsOneWidget);
    expect(find.byType(NavigationBar), findsNothing);
  });

  testWidgets('paired app shows reference-style chat home', (tester) async {
    await pumpIosApp(
      tester,
      api: _pairedApi(),
      initiallyPaired: true,
    );

    expect(find.byType(NavigationBar), findsNothing);
    expect(find.byType(AppBar), findsNothing);
    expect(find.text('TasteCode'), findsOneWidget);
    expect(find.text('Hi Cuong'), findsOneWidget);
    expect(find.text('Where should we start?'), findsOneWidget);
    expect(find.text('Review changes'), findsOneWidget);
    expect(find.byKey(const ValueKey('ios-chat-composer')), findsOneWidget);
  });

  testWidgets('right panel opens as mobile bottom sheet', (tester) async {
    await pumpIosApp(
      tester,
      api: _pairedApi(),
      initiallyPaired: true,
    );

    await tester.tap(find.byKey(const ValueKey('ios-right-panel-button')));
    await tester.pumpAndSettle();

    expect(find.text('Right panel'), findsOneWidget);
    expect(find.text('Approvals'), findsOneWidget);
    expect(find.text('Review'), findsOneWidget);
    expect(find.text('Runtime'), findsOneWidget);
    expect(find.text('Settings'), findsOneWidget);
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

TasteCodeApi _pairedApi() {
  return TasteCodeApi(
    baseUrl: 'http://runtime.test',
    pairingToken: 'paired-token',
    client: _IosRuntimeClient(),
    streamClientFactory: () => _IosRuntimeClient(),
  );
}

class _IosRuntimeClient extends http.BaseClient {
  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final path = request.url.path;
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
