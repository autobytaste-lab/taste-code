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

      await tester.tap(find.byTooltip('Workflow mode'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 150));
      await tester.tap(find.text('Plan').last);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 150));

      final composerInput = find.byWidgetPredicate(
        (widget) =>
            widget is TextField &&
            widget.decoration?.hintText ==
                'Describe what to research and plan before coding',
      );
      expect(composerInput, findsOneWidget);

      await tester.tap(composerInput);
      await tester.enterText(composerInput, 'build with a team');
      await tester.pump();
      await tester.tap(find.byTooltip('Send'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(runtime.turnInputs, contains('build with a team'));
      expect(runtime.turnRequests.last['turnMode'], 'plan');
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
      expect(find.text('Starting'), findsWidgets);
      expect(find.text('Answering'), findsNothing);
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
        builderAssistantMessage: 'I am planning the implementation.',
        reviewerStatus: 'pending',
      ));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(find.text('Team is working'), findsWidgets);
      expect(find.textContaining('1 working'), findsWidgets);
      expect(find.textContaining('1 waiting'), findsWidgets);
      expect(find.text('Planning'), findsWidgets);
      expect(find.textContaining('Builder: Creating the implementation plan'),
          findsNothing);
      expect(find.textContaining('I am planning the implementation.'),
          findsNothing);
      expect(find.textContaining('RAW_TOOL_CALL_SHOULD_STAY_HIDDEN'),
          findsNothing);

      runtime.emitWorkforce(_workforceSnapshot(
        builderStatus: 'completed',
        builderActivity: 'Implementation patch is ready',
        builderAssistantMessage: 'The implementation patch is ready.',
        reviewerStatus: 'running',
        reviewerActivity: 'Reviewing the patch',
        reviewerAssistantMessage: 'I am reviewing the patch.',
      ));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(find.text('Team is working'), findsWidgets);
      expect(find.textContaining('1 working'), findsWidgets);
      expect(find.textContaining('1 done'), findsWidgets);
      expect(
          find.textContaining('Implementation patch is ready'), findsNothing);
      expect(find.textContaining('Reviewing the patch'), findsOneWidget);
      expect(find.textContaining('The implementation patch is ready.'),
          findsNothing);
      expect(find.textContaining('I am reviewing the patch.'), findsNothing);

      await tester.tap(find.byKey(const ValueKey('right-panel-tab-workforce')));
      await tester.pump();

      expect(find.byKey(const ValueKey('right-panel-workforce-monitor')),
          findsOneWidget);
      final workforcePanel =
          find.byKey(const ValueKey('right-panel-workforce-monitor'));
      expect(find.text('Workforce monitor'), findsOneWidget);
      expect(
        find.descendant(
          of: workforcePanel,
          matching: find.text('Builder'),
        ),
        findsOneWidget,
      );
      expect(
        find.descendant(
          of: workforcePanel,
          matching: find.text('Reviewer'),
        ),
        findsOneWidget,
      );
      expect(find.text('Done'), findsWidgets);
      expect(find.text('Reviewing'), findsWidgets);
      expect(find.text('Input 12k · Output 847'), findsOneWidget);
      expect(find.text('Input 8k · Output 312'), findsOneWidget);
      expect(find.byKey(const ValueKey('workforce-agent-running-shimmer')),
          findsOneWidget);
      expect(find.byKey(const ValueKey('workforce-agent-running-robot')),
          findsOneWidget);
      expect(
        find.descendant(
          of: workforcePanel,
          matching: find.textContaining('I am reviewing the patch.'),
        ),
        findsNothing,
      );
      expect(find.textContaining('I am reviewing the patch.'), findsNothing);
      expect(find.textContaining('Reviewing the patch'), findsOneWidget);
      expect(find.textContaining('RAW_TOOL_CALL_SHOULD_STAY_HIDDEN'),
          findsNothing);

      await tester.tap(find
          .descendant(
            of: workforcePanel,
            matching: find.text('Reviewer'),
          )
          .last);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 250));
      expect(find.text('Assistant messages'), findsOneWidget);
      expect(find.text('I am reviewing the patch.'), findsWidgets);
      expect(find.textContaining('RAW_TOOL_CALL_SHOULD_STAY_HIDDEN'),
          findsNothing);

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
      expect(find.text('Planning'), findsWidgets);

      await tester.tap(find.text('View team details').first);
      await tester.pump();
      expect(find.text('Team details'), findsOneWidget);
      expect(find.text('Builder · Planning'), findsWidgets);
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
        builderAssistantMessage: 'I am planning with DeepSeek.',
        provider: 'deepseek',
        model: 'deepseek-chat',
      ));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      await tester.tap(find.byKey(const ValueKey('right-panel-tab-workforce')));
      await tester.pump();
      expect(find.byKey(const ValueKey('right-panel-workforce-monitor')),
          findsOneWidget);
      final workforcePanel =
          find.byKey(const ValueKey('right-panel-workforce-monitor'));
      final monitorTechnicalDetails = find.descendant(
        of: workforcePanel,
        matching: find.text('Technical details'),
      );
      expect(monitorTechnicalDetails, findsNothing);
      expect(
        find.descendant(
          of: workforcePanel,
          matching: find.textContaining('I am planning with DeepSeek.'),
        ),
        findsNothing,
      );
      expect(find.text('Planning'), findsWidgets);

      api.dispose();
      runtime.dispose();
    },
  );

  testWidgets(
    'desktop home appends team agent report from terminal turn workforce event',
    (tester) async {
      final runtime = _FakeDesktopRuntime(completeInTurnStream: true);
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
      await tester.tap(composerInput);
      await tester.enterText(composerInput, 'build and report');
      await tester.pump();
      await tester.tap(find.byTooltip('Send'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(find.textContaining('Team agent report'), findsOneWidget);
      expect(
          find.textContaining('All 2 team agents completed.'), findsOneWidget);
      expect(find.textContaining('Builder: completed'), findsOneWidget);
      expect(find.textContaining('The implementation patch is ready'),
          findsOneWidget);
      expect(find.textContaining('Reviewer: completed'), findsOneWidget);
      expect(find.textContaining('Review passed'), findsOneWidget);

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
  final turnRequests = <Map<String, dynamic>>[];
  final turnModelRoutes = <Map<String, dynamic>>[];
  final workforceStreamQueries = <Map<String, String>>[];
  final stoppedTurns = <Map<String, dynamic>>[];
  final _activeTurnByChatId = <String, Map<String, Object?>>{};
  var _nextTurnId = 1;
  final bool useAgentBrainDeepSeek;
  final bool completeInTurnStream;

  _FakeDesktopRuntime({
    this.useAgentBrainDeepSeek = false,
    this.completeInTurnStream = false,
  }) {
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
        'AutoByTaste': {'status': 'inactive'},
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
    if (method == 'GET' && path == '/api/chat-history') {
      return _jsonResponse({'items': <Object>[]});
    }
    if (method == 'GET' && path.startsWith('/api/chat-state/')) {
      final chatId = Uri.decodeComponent(path.split('/').last);
      final activeTurn = _activeTurnByChatId[chatId];
      return _jsonResponse({
        'chatId': chatId,
        'workspaceRoot': '/workspace/app',
        'status': activeTurn == null ? 'ready' : 'running',
        'running': activeTurn != null,
        'messages': <Object>[],
        if (activeTurn != null) 'activeTurn': activeTurn,
        'metrics': {'messageCount': 0, 'assistantCount': 0},
      });
    }
    if (method == 'POST' && path == '/api/chat-history') {
      return _jsonResponse({'ok': true, 'chatId': 'history-chat-1'});
    }
    if (method == 'POST' && path == '/api/turn/stop') {
      stoppedTurns.add(jsonDecode(body) as Map<String, dynamic>);
      return _jsonResponse({'ok': true});
    }
    if (method == 'POST' && path == '/api/turn') {
      final decoded = jsonDecode(body) as Map<String, dynamic>;
      turnRequests.add(decoded);
      turnInputs.add(decoded['input'] as String? ?? '');
      final route = decoded['modelRoute'];
      if (route is Map<String, dynamic>) {
        turnModelRoutes.add(route);
      }
      final streamedWorkforce = completeInTurnStream
          ? _workforceSnapshot(
              teamStatus: 'completed',
              orchestrationStatus: 'completed',
              builderStatus: 'completed',
              builderActivity: 'Implementation patch is ready',
              builderAssistantMessage: 'The implementation patch is ready.',
              reviewerStatus: 'completed',
              reviewerActivity: 'Review complete',
              reviewerAssistantMessage: 'Review passed.',
            )
          : _workforceSnapshot(
              builderStatus: useAgentBrainDeepSeek ? 'running' : 'queued',
              builderActivity: useAgentBrainDeepSeek
                  ? 'Creating the implementation plan'
                  : '',
              provider: useAgentBrainDeepSeek ? 'deepseek' : 'openai',
              model: useAgentBrainDeepSeek ? 'deepseek-chat' : 'gpt-test',
            );
      final chatId = decoded['chatId'] as String? ?? 'history-chat-1';
      _activeTurnByChatId[chatId] = {
        'turnId': _nextTurnId++,
        'messageId': 'assistant-${_nextTurnId - 1}',
        'seq': _nextTurnId,
        'status': completeInTurnStream ? 'completed' : 'running',
        'closed': completeInTurnStream,
        'text': 'I am coordinating the team.',
        'workforce': streamedWorkforce,
      };
      final frames = [
        jsonEncode({'type': 'text', 'text': 'I am coordinating the team.'}),
        jsonEncode({
          'type': 'workforce',
          'workforce': streamedWorkforce,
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
  String teamStatus = 'running',
  String orchestrationStatus = 'waiting',
  String builderStatus = 'running',
  String builderActivity = 'Creating the implementation plan',
  String builderAssistantMessage = '',
  String reviewerStatus = 'pending',
  String reviewerActivity = '',
  String reviewerAssistantMessage = '',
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
      'usage': {
        'input_tokens': 12000,
        'output_tokens': 847,
      },
      'conversation': _agentConversation(builderAssistantMessage),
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
      'usage': {
        'input_tokens': 8400,
        'output_tokens': 312,
      },
      'conversation': _agentConversation(reviewerAssistantMessage),
    },
  ];
  return {
    'source': 'go-runtime',
    'teams': [
      {
        'teamId': 'team-1',
        'name': 'Feature Team',
        'status': teamStatus,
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
          'status': orchestrationStatus,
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

List<Map<String, String>> _agentConversation(String assistantMessage) {
  if (assistantMessage.trim().isEmpty) {
    return const <Map<String, String>>[];
  }
  return [
    const {
      'role': 'tool',
      'text': 'RAW_TOOL_CALL_SHOULD_STAY_HIDDEN',
    },
    {
      'role': 'assistant',
      'text': assistantMessage,
    },
  ];
}
