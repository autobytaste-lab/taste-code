import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:tastecode_ui/main.dart';

void main() {
  setUp(() {
    final binding = TestWidgetsFlutterBinding.ensureInitialized();
    binding.window.physicalSizeTestValue = const Size(1440, 900);
    binding.window.devicePixelRatioTestValue = 1.0;
  });

  tearDown(() {
    final binding = TestWidgetsFlutterBinding.ensureInitialized();
    binding.window.clearPhysicalSizeTestValue();
    binding.window.clearDevicePixelRatioTestValue();
  });

  testWidgets(
    'desktop home updates team and child-agent activity from Go runtime workforce SSE',
    (tester) async {
      final runtime = _FakeDesktopRuntime();
      final api = TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: runtime.client,
        streamClientFactory: runtime.createStreamClient,
      );

      await tester.pumpWidget(
        MaterialApp(
          home: TasteCodeHome(
            api: api,
            deepLinkBridge: _NoopDeepLinkBridge(),
            darkPanelsMode: false,
            onTogglePaletteMode: () {},
          ),
        ),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      final composerInput = find.byWidgetPredicate(
        (widget) =>
            widget is TextField &&
            widget.decoration?.hintText ==
                'Ask for follow-up changes or drop files',
      );
      expect(composerInput, findsOneWidget);

      await tester.tap(composerInput);
      await tester.enterText(composerInput, 'build with a team');
      await tester.pump();
      await tester.tap(find.byTooltip('Send'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(runtime.turnInputs, contains('build with a team'));
      expect(find.text('Team is working'), findsWidgets);
      expect(find.text('Stop team'), findsOneWidget);
      await tester.tap(find.text('Stop team'));
      await tester.pump();
      expect(runtime.stoppedTurns, hasLength(1));
      expect(runtime.stoppedTurns.single['chatId'], isNotEmpty);
      expect(runtime.stoppedTurns.single['workspaceRoot'], '/workspace/app');
      expect(find.textContaining('2 agents'), findsWidgets);
      expect(find.textContaining('2 waiting'), findsWidgets);
      expect(find.text('Builder'), findsWidgets);
      expect(find.text('Reviewer'), findsWidgets);
      expect(find.text('Waiting'), findsWidgets);
      expect(find.text('Working'), findsNothing);
      expect(find.textContaining('Creating the implementation plan'),
          findsNothing);
      expect(
          find.textContaining('Implementation patch is ready'), findsNothing);
      expect(find.textContaining('Reviewing the patch'), findsNothing);

      await runtime.waitForWorkforceSubscriber();
      expect(
        runtime.workforceStreamQueries.any((query) =>
            query['team_id'] == 'team-1' && !query.containsKey('chatId')),
        isTrue,
      );
      runtime.emitWorkforce(_workforceSnapshot(
        builderStatus: 'running',
        builderActivity: 'Creating the implementation plan',
        reviewerStatus: 'pending',
      ));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(find.text('Team is working'), findsWidgets);
      expect(find.textContaining('1 working'), findsWidgets);
      expect(find.textContaining('1 waiting'), findsWidgets);
      expect(find.text('Working'), findsWidgets);
      expect(find.textContaining('Builder: Creating the implementation plan'),
          findsWidgets);

      runtime.emitWorkforce(_workforceSnapshot(
        builderStatus: 'completed',
        builderActivity: 'Implementation patch is ready',
        reviewerStatus: 'running',
        reviewerActivity: 'Reviewing the patch',
      ));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(find.text('Team is working'), findsWidgets);
      expect(find.textContaining('1 working'), findsWidgets);
      expect(find.textContaining('1 done'), findsWidgets);
      expect(
          find.textContaining('Implementation patch is ready'), findsWidgets);
      expect(find.textContaining('Reviewing the patch'), findsWidgets);

      await tester.tap(find.byKey(const ValueKey('right-panel-tab-workforce')));
      await tester.pump();

      expect(find.byKey(const ValueKey('right-panel-workforce-monitor')),
          findsOneWidget);
      expect(find.text('Workforce monitor'), findsOneWidget);
      expect(find.text('Builder · Done'), findsOneWidget);
      expect(find.text('Reviewer · Working'), findsOneWidget);
      expect(find.text('Reviewing the patch'), findsOneWidget);

      await tester.tap(find
          .descendant(
            of: find.byKey(const ValueKey('right-panel-workforce-monitor')),
            matching: find.byTooltip('Open activity log'),
          )
          .last);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 250));
      expect(find.text('Status trace'), findsOneWidget);
      expect(find.text('/tmp/tastecode/reviewer-1.md'), findsOneWidget);

      api.dispose();
      runtime.dispose();
    },
  );
  testWidgets(
    'desktop home sends Agent Brain model route and shows child agents using it',
    (tester) async {
      final runtime = _FakeDesktopRuntime.agentBrainDeepSeek();
      final api = TasteCodeApi(
        baseUrl: 'http://runtime.test',
        client: runtime.client,
        streamClientFactory: runtime.createStreamClient,
      );

      await tester.pumpWidget(
        MaterialApp(
          home: TasteCodeHome(
            api: api,
            deepLinkBridge: _NoopDeepLinkBridge(),
            darkPanelsMode: false,
            onTogglePaletteMode: () {},
          ),
        ),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      final composerInput = find.byWidgetPredicate(
        (widget) =>
            widget is TextField &&
            widget.decoration?.hintText ==
                'Ask for follow-up changes or drop files',
      );
      expect(composerInput, findsOneWidget);

      await tester.tap(composerInput);
      await tester.enterText(composerInput, 'build with a configured team');
      await tester.pump();
      await tester.tap(find.byTooltip('Send'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(runtime.turnInputs, contains('build with a configured team'));
      expect(runtime.turnModelRoutes, hasLength(1));
      expect(runtime.turnModelRoutes.single,
          containsPair('providerId', 'deepseek'));
      expect(runtime.turnModelRoutes.single,
          containsPair('model', 'deepseek-chat'));

      expect(find.text('Team is working'), findsWidgets);
      expect(find.text('Builder'), findsWidgets);
      expect(find.text('Working'), findsWidgets);

      await tester.tap(find.text('View team details').first);
      await tester.pump();
      expect(find.text('Team details'), findsOneWidget);
      expect(find.text('Builder · Working'), findsWidgets);
      expect(find.text('Technical details'), findsWidgets);

      final technicalDetailsLabel = find.descendant(
        of: find.byType(Dialog),
        matching: find.text('Technical details'),
      );
      await tester.tap(
        find
            .ancestor(
              of: technicalDetailsLabel.first,
              matching: find.byType(InkWell),
            )
            .first,
      );
      await tester.pump();
      expect(find.textContaining('deepseek · deepseek-chat'), findsWidgets);

      await tester.tap(find.byTooltip('Close'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 250));

      await runtime.waitForWorkforceSubscriber();
      runtime.emitWorkforce(_workforceSnapshot(
        builderStatus: 'running',
        builderActivity: 'Creating the implementation plan',
        provider: 'deepseek',
        model: 'deepseek-chat',
      ));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      await tester.tap(find.byKey(const ValueKey('right-panel-tab-workforce')));
      await tester.pump();
      expect(find.byKey(const ValueKey('right-panel-workforce-monitor')),
          findsOneWidget);
      final monitorTechnicalDetails = find.descendant(
        of: find.byKey(const ValueKey('right-panel-workforce-monitor')),
        matching: find.text('Technical details'),
      );
      expect(monitorTechnicalDetails, findsWidgets);
      await tester.tap(
        find
            .ancestor(
              of: monitorTechnicalDetails.first,
              matching: find.byType(InkWell),
            )
            .first,
      );
      await tester.pump();
      expect(find.textContaining('deepseek · deepseek-chat'), findsWidgets);

      api.dispose();
      runtime.dispose();
    },
  );
}

class _NoopDeepLinkBridge extends TasteCodeDeepLinkBridge {
  _NoopDeepLinkBridge() : super.test(const Stream<String>.empty());
}

class _FakeDesktopRuntime {
  final _workforceController = StreamController<List<int>>.broadcast();
  final _workforceSubscriberReady = Completer<void>();
  final turnInputs = <String>[];
  final turnModelRoutes = <Map<String, dynamic>>[];
  final workforceStreamQueries = <Map<String, String>>[];
  final stoppedTurns = <Map<String, dynamic>>[];
  final bool useAgentBrainDeepSeek;

  _FakeDesktopRuntime({this.useAgentBrainDeepSeek = false}) {
    _workforceController.onListen = () {
      if (!_workforceSubscriberReady.isCompleted) {
        _workforceSubscriberReady.complete();
      }
    };
  }

  factory _FakeDesktopRuntime.agentBrainDeepSeek() {
    return _FakeDesktopRuntime(useAgentBrainDeepSeek: true);
  }

  late final http.Client client = _FakeHttpClient(_handleRequest);
  http.Client createStreamClient() => _FakeHttpClient(_handleStreamRequest);

  Future<http.StreamedResponse> _handleRequest(http.BaseRequest request) async {
    final path = request.url.path;
    final method = request.method;
    final body = request is http.Request ? request.body : '';

    if (method == 'GET' && path == '/api/session') {
      return _jsonResponse({
        'model': useAgentBrainDeepSeek ? 'deepseek-chat' : 'gpt-test',
        'provider': useAgentBrainDeepSeek ? 'deepseek' : 'openai',
        'sessionId': 'session-1',
        'cwd': '/workspace/app',
        'contextUsed': 0,
        'contextMax': 200000,
        'superpower': {'status': 'inactive'},
      });
    }
    if (method == 'GET' && path == '/api/health') {
      return _jsonResponse({'ok': true, 'status': 'ok'});
    }
    if (method == 'GET' && path == '/api/workspaces') {
      return _jsonResponse({
        'workspace': {'name': 'app', 'path': '/workspace/app'},
        'workspaces': [
          {'name': 'app', 'path': '/workspace/app'},
        ],
      });
    }
    if (method == 'GET' && path == '/api/files') {
      return _jsonResponse({
        'root': '/workspace/app',
        'entries': <Object>[],
      });
    }
    if (method == 'GET' && path == '/api/diff') {
      return _jsonResponse({'files': <Object>[], 'summary': ''});
    }
    if (method == 'GET' && path == '/api/git/status') {
      return _jsonResponse({
        'root': '/workspace/app',
        'currentBranch': 'main',
        'head': 'abc123',
        'branches': <Object>[],
        'reviewComments': <Object>[],
      });
    }
    if (method == 'GET' && path == '/api/settings') {
      return _jsonResponse({
        'permissionMode': tcPermissionModeDangerFullAccess,
        'settingsPath': '/workspace/app/.tastecode/settings.json',
        'rawJson': '{}',
        'warnings': <Object>[],
      });
    }
    if (method == 'GET' && path == '/api/providers') {
      return _jsonResponse({
        'providers': useAgentBrainDeepSeek
            ? <Object>[
                {
                  'id': 'deepseek',
                  'label': 'deepseek',
                  'type': 'openai_compatible',
                  'provider': 'deepseek',
                  'model': 'deepseek-chat',
                  'baseUrl': 'https://api.deepseek.com',
                  'openAIAPI': 'chat_completions',
                  'apiKeyEnv': 'DEEPSEEK_API_KEY',
                  'auth': 'api_key',
                  'enabled': true,
                  'available': true,
                  'active': true,
                }
              ]
            : <Object>[],
      });
    }
    if (method == 'GET' && path == '/api/providers/models') {
      return _jsonResponse({'models': <Object>[]});
    }
    if (method == 'GET' && path == '/api/plugins') {
      return _jsonResponse({'plugins': <Object>[]});
    }
    if (method == 'GET' && path == '/api/skills') {
      return _jsonResponse({'skills': <Object>[]});
    }
    if (method == 'GET' && path == '/api/todos') {
      return _jsonResponse({'items': <Object>[]});
    }
    if (method == 'GET' && path == '/api/logs') {
      return _jsonResponse({'entries': <Object>[], 'sources': <Object>[]});
    }
    if (method == 'GET' && path == '/api/workforce') {
      return _jsonResponse(
          {'source': 'test', 'teams': <Object>[], 'agents': <Object>[]});
    }
    if (method == 'POST' && path == '/api/turn/stop') {
      stoppedTurns.add(jsonDecode(body) as Map<String, dynamic>);
      return _jsonResponse({'ok': true});
    }
    if (method == 'POST' && path == '/api/turn') {
      final decoded = jsonDecode(body) as Map<String, dynamic>;
      turnInputs.add(decoded['input'] as String? ?? '');
      final route = decoded['modelRoute'];
      if (route is Map<String, dynamic>) {
        turnModelRoutes.add(route);
      }
      final frames = [
        jsonEncode({'type': 'text', 'text': 'I am coordinating the team.'}),
        jsonEncode({
          'type': 'workforce',
          'workforce': _workforceSnapshot(
            builderStatus: useAgentBrainDeepSeek ? 'running' : 'queued',
            builderActivity:
                useAgentBrainDeepSeek ? 'Creating the implementation plan' : '',
            provider: useAgentBrainDeepSeek ? 'deepseek' : 'openai',
            model: useAgentBrainDeepSeek ? 'deepseek-chat' : 'gpt-test',
          ),
        }),
        jsonEncode({'type': 'done'}),
      ].join('\n');
      return http.StreamedResponse(
        Stream<List<int>>.fromIterable([utf8.encode('$frames\n')]),
        200,
        headers: {'content-type': 'text/event-stream'},
      );
    }

    return _jsonResponse({'error': 'unhandled $method $path'}, statusCode: 404);
  }

  Future<http.StreamedResponse> _handleStreamRequest(
    http.BaseRequest request,
  ) async {
    if (request.method == 'GET' &&
        request.url.path == '/api/workforce/events') {
      workforceStreamQueries.add(Map<String, String>.from(
        request.url.queryParameters,
      ));
      return http.StreamedResponse(
        _workforceController.stream,
        200,
        headers: {'content-type': 'text/event-stream'},
      );
    }
    if (request.method == 'POST' && request.url.path == '/api/turn') {
      return _handleRequest(request);
    }
    return _jsonResponse({'error': 'unhandled stream ${request.url.path}'},
        statusCode: 404);
  }

  Future<void> waitForWorkforceSubscriber() => _workforceSubscriberReady.future;

  void emitWorkforce(Map<String, Object?> workforce) {
    _workforceController.add(
      utf8.encode(_sseFrame(
          'workforce', {'type': 'workforce', 'workforce': workforce})),
    );
  }

  void dispose() {
    _workforceController.close();
    client.close();
  }
}

class _FakeHttpClient extends http.BaseClient {
  _FakeHttpClient(this._handler);

  final Future<http.StreamedResponse> Function(http.BaseRequest request)
      _handler;
  var _closed = false;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) {
    if (_closed) {
      throw StateError('client is closed');
    }
    return _handler(request);
  }

  @override
  void close() {
    _closed = true;
  }
}

http.StreamedResponse _jsonResponse(
  Map<String, Object?> json, {
  int statusCode = 200,
}) {
  return http.StreamedResponse(
    Stream<List<int>>.fromIterable([utf8.encode(jsonEncode(json))]),
    statusCode,
    headers: {'content-type': 'application/json'},
  );
}

String _sseFrame(String event, Map<String, Object?> data) {
  return 'event: $event\n'
      'data: ${jsonEncode(data)}\n\n';
}

Map<String, Object?> _workforceSnapshot({
  String builderStatus = 'running',
  String builderActivity = 'Creating the implementation plan',
  String reviewerStatus = 'pending',
  String reviewerActivity = '',
  String provider = 'openai',
  String model = 'gpt-test',
}) {
  final agents = [
    {
      'agentId': 'builder-1',
      'teamId': 'team-1',
      'name': 'Builder',
      'status': builderStatus,
      'activity': builderActivity,
      'responsibility': 'implement',
      'provider': provider,
      'model': model,
      'workspaceMode': 'managed',
      'outputFile': '/tmp/tastecode/builder-1.md',
      'manifestFile': '/tmp/tastecode/builder-1.json',
    },
    {
      'agentId': 'reviewer-1',
      'teamId': 'team-1',
      'name': 'Reviewer',
      'status': reviewerStatus,
      'activity': reviewerActivity,
      'responsibility': 'review',
      'provider': provider,
      'model': model,
      'workspaceMode': 'managed',
      'outputFile': '/tmp/tastecode/reviewer-1.md',
      'manifestFile': '/tmp/tastecode/reviewer-1.json',
    },
  ];
  return {
    'source': 'go-runtime',
    'teams': [
      {
        'teamId': 'team-1',
        'name': 'Feature Team',
        'status': 'running',
        'taskCount': 1,
        'agentCount': 2,
        'summary': {
          'running':
              agents.where((agent) => agent['status'] == 'running').length,
          'completed':
              agents.where((agent) => agent['status'] == 'completed').length,
          'failed': 0,
          'unknown':
              agents.where((agent) => agent['status'] == 'pending').length,
        },
        'orchestration': {
          'status': 'waiting',
          'activity': '',
          'resultSummary': '',
          'resultFile': '',
          'error': '',
          'verificationStatus': '',
          'mergedCount': 0,
          'skippedCount': 0,
        },
        'agents': agents,
      }
    ],
    'agents': <Object>[],
  };
}
