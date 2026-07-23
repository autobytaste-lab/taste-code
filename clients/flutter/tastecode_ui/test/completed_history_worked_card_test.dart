import 'dart:convert';

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:tastecode_ui/main.dart';

void main() {
  test(
    'completed turn domain segments separate work transcript from final response',
    () {
      final tool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );
      final segments = CompletedConversationTurnSegments.fromElements(
        [
          ConversationElement.text('draft before tool'),
          ConversationElement.tool(tool),
          ConversationElement.reasoning('stale reasoning'),
          ConversationElement.text('stale post-tool transcript'),
        ],
        finalText: 'canonical final response',
      );

      expect(segments.hasWorkTranscript, isTrue);
      expect(
        segments.workTranscriptElements.map((element) => element.kind),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.reasoning,
        ],
      );
      expect(
        segments
            .visibleFinalResponseElements(finalText: 'canonical final response')
            .single
            .text,
        'canonical final response',
      );
    },
  );

  test(
    'completed turn domain segments exclude canonical final response from work transcript',
    () {
      final tool = RuntimeTool(
        id: 'tool-final-dedupe',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );
      final segments = CompletedConversationTurnSegments.fromElements(
        [
          ConversationElement.text('I will inspect the project.'),
          ConversationElement.tool(tool),
          ConversationElement.text(
            'Final answer: completed history now replays correctly.',
          ),
        ],
        finalText: 'Final answer: completed history now replays correctly.',
      );

      expect(segments.hasWorkTranscript, isTrue);
      expect(
        segments.workTranscriptElements
            .where((element) => element.kind == ConversationElementKind.text)
            .map((element) => element.text)
            .toList(),
        ['I will inspect the project.'],
      );
      expect(
        segments.workTranscriptElements.map((element) => element.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
        ],
      );
      expect(
        segments
            .visibleFinalResponseElements(
              finalText:
                  'Final answer: completed history now replays correctly.',
            )
            .single
            .text,
        'Final answer: completed history now replays correctly.',
      );
    },
  );

  test(
    'vLLM raw transcript uses parsed post-tool assistant text as final response',
    () {
      final firstTool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'cat pubspec.yaml'}),
        output: 'pubspec contents',
        isError: false,
        running: false,
      );
      final duplicateParsedTool = RuntimeTool(
        id: 'display_vllm_tool_0',
        name: 'bash',
        input: jsonEncode({'command': 'cat pubspec.yaml'}),
        output: '',
        isError: false,
        running: false,
      );
      final finalAnswer = 'Final answer: the vLLM worked tab is compact.';
      final rawVllmText = [
        '<think>I should inspect the project.</think>',
        'I will inspect the project.',
        '<tool_call>{"name":"bash","arguments":{"command":"cat pubspec.yaml"}}</tool_call>',
        finalAnswer,
      ].join('\n');
      final segments = CompletedConversationTurnSegments.fromElements(
        [
          ConversationElement.reasoning('I should inspect the project.'),
          ConversationElement.text('I will inspect the project.'),
          ConversationElement.tool(firstTool),
          // vLLM-compatible display parsing can also expose the raw tool call
          // embedded in assistant text as a parsed tool element. The final
          // answer after that duplicate parsed tool should still be treated as
          // the assistant response, not left in the Worked transcript.
          ConversationElement.tool(duplicateParsedTool),
          ConversationElement.text(finalAnswer),
        ],
        finalText: rawVllmText,
      );

      expect(
        segments
            .visibleFinalResponseElements(finalText: rawVllmText)
            .single
            .text,
        finalAnswer,
      );
      expect(
        segments.workTranscriptElements
            .where((element) => element.kind == ConversationElementKind.text)
            .map((element) => element.text)
            .toList(),
        ['I will inspect the project.'],
      );
      expect(
        segments.workTranscriptElements.any((element) =>
            element.kind == ConversationElementKind.text &&
            element.text == finalAnswer),
        isFalse,
      );
    },
  );

  testWidgets(
    'completed history replay inserts collapsed Worked card before assistant answer',
    (tester) async {
      final tool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant('final answer')
        ..tools['tool-1'] = tool;

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: [
            ChatMessage.user('make it work'),
            assistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('make it work'), findsOneWidget);
      expect(find.text('Worked • 1 tool'), findsOneWidget);
      expect(find.text('final answer'), findsOneWidget);
      expect(
        tester.getTopLeft(find.text('Worked • 1 tool')).dy,
        lessThan(tester.getTopLeft(find.text('final answer')).dy),
      );
      expect(find.textContaining('bash'), findsOneWidget);

      await tester.tap(find.text('Worked • 1 tool'));
      await tester.pumpAndSettle();

      expect(find.text('Worked • 1 tool'), findsOneWidget);
      expect(find.text('ok'), findsNothing);
      expect(find.text('draft before tool'), findsNothing);
      expect(find.text('stale post-tool transcript'), findsNothing);
    },
  );

  testWidgets(
    'expanded completed history worked card shows assistant text and tools chronologically',
    (tester) async {
      final firstTool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'cat pubspec.yaml'}),
        output: 'pubspec contents',
        isError: false,
        running: false,
      );
      final secondTool = RuntimeTool(
        id: 'tool-2',
        name: 'bash',
        input: jsonEncode({'command': 'flutter test'}),
        output: 'all tests passed',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant('final answer')
        ..tools['tool-1'] = firstTool
        ..tools['tool-2'] = secondTool
        ..elements.add(ConversationElement.text('I will inspect the project.'))
        ..elements.add(ConversationElement.tool(firstTool))
        ..elements.add(ConversationElement.text('Now I will run the tests.'))
        ..elements.add(ConversationElement.tool(secondTool))
        ..elements.add(ConversationElement.text('stale final draft'));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: [
            ChatMessage.user('make it work'),
            assistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('I will inspect the project.'), findsNothing);
      expect(find.text('Now I will run the tests.'), findsNothing);
      expect(find.text('Worked • 1 tool • 1 test run'), findsOneWidget);
      expect(find.text('final answer'), findsOneWidget);

      await tester.tap(find.text('Worked • 1 tool • 1 test run'));
      await tester.pumpAndSettle();

      expect(find.text('I will inspect the project.'), findsOneWidget);
      expect(find.text('Now I will run the tests.'), findsOneWidget);
      expect(find.text('stale final draft'), findsNothing);

      final firstTextTop =
          tester.getTopLeft(find.text('I will inspect the project.')).dy;
      final firstToolTop =
          tester.getTopLeft(find.textContaining('cat pubspec')).dy;
      final secondTextTop =
          tester.getTopLeft(find.text('Now I will run the tests.')).dy;
      final secondToolTop =
          tester.getTopLeft(find.textContaining('flutter test')).dy;
      final finalAnswerTop = tester.getTopLeft(find.text('final answer')).dy;

      expect(firstTextTop, lessThan(firstToolTop));
      expect(firstToolTop, lessThan(secondTextTop));
      expect(secondTextTop, lessThan(secondToolTop));
      expect(secondToolTop, lessThan(finalAnswerTop));
    },
  );

  testWidgets(
    'completed history replay prefers canonical final text over stale post-tool transcript',
    (tester) async {
      final tool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant('canonical final response')
        ..tools['tool-1'] = tool
        ..elements.add(ConversationElement.text('draft before tool'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text('stale post-tool transcript'));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: [
            ChatMessage.user('make it work'),
            assistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('make it work'), findsOneWidget);
      expect(find.text('Worked • 1 tool'), findsOneWidget);
      expect(find.text('canonical final response'), findsOneWidget);
      expect(find.text('draft before tool'), findsNothing);
      expect(find.text('stale post-tool transcript'), findsNothing);
    },
  );

  testWidgets(
    'active chat compacts completed background turn into Worked card and final answer',
    (tester) async {
      final tool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant('final answer')
        ..elements.add(ConversationElement.text('draft before tool'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text('stale post-tool transcript'))
        ..tools['tool-1'] = tool;

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          // This matches the main active conversation path after a background
          // turn completes and is brought back into the foreground. It should
          // compact completed work even though this is not a history replay.
          compactAssistantHistory: true,
          completedHistoryReplay: false,
          messages: [
            ChatMessage.user('make it work'),
            assistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('make it work'), findsOneWidget);
      expect(find.text('Worked • 1 tool'), findsOneWidget);
      expect(find.text('final answer'), findsOneWidget);
      expect(find.text('draft before tool'), findsNothing);
      expect(find.text('stale post-tool transcript'), findsNothing);
      expect(
        tester.getTopLeft(find.text('Worked • 1 tool')).dy,
        lessThan(tester.getTopLeft(find.text('final answer')).dy),
      );
    },
  );

  testWidgets(
    'running vLLM tool turn does not show completed Worked-for status',
    (tester) async {
      final runningTool = RuntimeTool(
        id: 'tool-running',
        name: 'bash',
        input: jsonEncode({'command': 'sleep 10'}),
        output: '',
        isError: false,
        running: true,
      );
      final assistant = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      )
        ..elements.add(ConversationElement.reasoning('Planning the next step.'))
        ..elements.add(ConversationElement.tool(runningTool))
        ..tools['tool-running'] = runningTool;

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          messages: [
            ChatMessage.user('run it with vLLM'),
            assistant,
          ],
        ),
      );
      await tester.pump();

      expect(find.textContaining('Worked for'), findsNothing);
      expect(find.textContaining('Worked •'), findsNothing);
      expect(find.textContaining('sleep 10'), findsOneWidget);
    },
  );

  testWidgets(
    'loaded project chat turn loop coalesces assistant activities into one worked status',
    (tester) async {
      final history = ProjectChatConversation.fromJson({
        'chatId': 'turn-loop-chat.jsonl',
        'title': 'Turn loop',
        'messages': [
          {
            'role': 'user',
            'text': 'implement the feature',
            'seq': 1,
          },
          {
            'role': 'assistant',
            'text': '',
            'seq': 2,
            'elements': [
              {'kind': 'text', 'text': 'I will inspect the code.'},
              {
                'kind': 'tool',
                'tool': {
                  'id': 'tool-inspect',
                  'name': 'bash',
                  'input': jsonEncode({'command': 'rg feature'}),
                  'output': 'matches',
                  'running': false,
                },
              },
            ],
            'tools': [
              {
                'id': 'tool-inspect',
                'name': 'bash',
                'input': jsonEncode({'command': 'rg feature'}),
                'output': 'matches',
                'running': false,
              },
            ],
          },
          {
            'role': 'assistant',
            'text': '',
            'seq': 3,
            'elements': [
              {'kind': 'text', 'text': 'I will run the tests.'},
              {
                'kind': 'tool',
                'tool': {
                  'id': 'tool-test',
                  'name': 'bash',
                  'input': jsonEncode({'command': 'flutter test'}),
                  'output': 'passed',
                  'running': false,
                },
              },
            ],
            'tools': [
              {
                'id': 'tool-test',
                'name': 'bash',
                'input': jsonEncode({'command': 'flutter test'}),
                'output': 'passed',
                'running': false,
              },
            ],
          },
          {
            'role': 'assistant',
            'text': 'final answer',
            'seq': 4,
          },
        ],
      });
      final chat = history.toChatConversation(workspacePath: '/workspace');

      expect(chat.messages.where((m) => m.role == MessageRole.assistant),
          hasLength(1));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: chat.messages,
          workspacePath: chat.workspacePath,
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('implement the feature'), findsOneWidget);
      expect(find.text('Worked • 1 tool • 1 test run'), findsOneWidget);
      expect(find.text('Worked • 1 tool'), findsNothing);
      expect(find.text('final answer'), findsOneWidget);
      expect(find.text('I will inspect the code.'), findsNothing);
      expect(find.text('I will run the tests.'), findsNothing);

      await tester.tap(find.text('Worked • 1 tool • 1 test run'));
      await tester.pumpAndSettle();

      expect(find.text('I will inspect the code.'), findsOneWidget);
      expect(find.text('I will run the tests.'), findsOneWidget);
      _expectVerticalOrder(tester, [
        find.text('implement the feature'),
        find.text('Worked • 1 tool • 1 test run'),
        find.text('I will inspect the code.'),
        find.textContaining('rg feature'),
        find.text('I will run the tests.'),
        find.textContaining('flutter test'),
        find.text('final answer'),
      ]);
    },
  );

  testWidgets(
    'loaded project chat history displays prompts worked card and canonical answers in order',
    (tester) async {
      final history = ProjectChatConversation.fromJson({
        'chatId': 'history-chat.jsonl',
        'title': 'Loaded history',
        'messages': [
          {
            'role': 'assistant',
            'text': 'second final answer',
            'seq': 4,
          },
          {
            'role': 'user',
            'text': 'first prompt',
            'seq': 1,
          },
          {
            'role': 'assistant',
            'text': 'first final answer',
            'seq': 2,
            'elements': [
              {'kind': 'text', 'text': 'draft before tool'},
              {
                'kind': 'tool',
                'tool': {
                  'id': 'tool-1',
                  'name': 'bash',
                  'input': jsonEncode({'command': 'echo ok'}),
                  'output': 'ok',
                  'running': false,
                },
              },
              {'kind': 'text', 'text': 'stale post-tool transcript'},
            ],
            'tools': [
              {
                'id': 'tool-1',
                'name': 'bash',
                'input': jsonEncode({'command': 'echo ok'}),
                'output': 'ok',
                'running': false,
              },
            ],
          },
          {
            'role': 'user',
            'text': 'second prompt',
            'seq': 3,
          },
        ],
      });
      final chat = history.toChatConversation(workspacePath: '/workspace');

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: chat.messages,
          workspacePath: chat.workspacePath,
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('first prompt'), findsOneWidget);
      expect(find.text('first final answer'), findsOneWidget);
      expect(find.text('second prompt'), findsOneWidget);
      expect(find.text('second final answer'), findsOneWidget);
      expect(find.text('Worked • 1 tool'), findsOneWidget);
      expect(find.text('draft before tool'), findsNothing);
      expect(find.text('stale post-tool transcript'), findsNothing);
      expect(
        tester.getTopLeft(find.text('first prompt')).dy,
        lessThan(tester.getTopLeft(find.text('Worked • 1 tool')).dy),
      );
      expect(
        tester.getTopLeft(find.text('Worked • 1 tool')).dy,
        lessThan(tester.getTopLeft(find.text('first final answer')).dy),
      );
      expect(
        tester.getTopLeft(find.text('first final answer')).dy,
        lessThan(tester.getTopLeft(find.text('second prompt')).dy),
      );
      expect(
        tester.getTopLeft(find.text('second prompt')).dy,
        lessThan(tester.getTopLeft(find.text('second final answer')).dy),
      );
    },
  );

  testWidgets(
    'badger-kv chat history API load displays worked card and final answer',
    (tester) async {
      final requests = <http.BaseRequest>[];
      final api = _badgerHistoryApi(requests);
      addTearDown(api.dispose);

      final history = await api.fetchProjectChatConversation(
        'badger-chat',
        cwd: '/repo',
      );
      final chat = history.toChatConversation(workspacePath: '/repo');

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: chat.messages,
          workspacePath: chat.workspacePath,
        ),
      );
      await tester.pumpAndSettle();

      expect(requests, hasLength(1));
      expect(find.text('implement the fix'), findsOneWidget);
      expect(find.text('Worked • 1 tool'), findsOneWidget);
      expect(
          find.textContaining(
              'Final answer: completed history now replays correctly.',
              findRichText: true),
          findsOneWidget);
      expect(find.text('run the follow-up check'), findsOneWidget);
      expect(find.text('Worked • 1 tool • 1 test run'), findsOneWidget);
      expect(
          find.textContaining('Second final answer: follow-up check passed.',
              findRichText: true),
          findsOneWidget);
      expect(find.text('I will inspect the file'), findsNothing);
      expect(find.text('I found the issue'), findsNothing);
      _expectVerticalOrder(tester, [
        find.text('implement the fix'),
        find.text('Worked • 1 tool'),
        find.textContaining(
            'Final answer: completed history now replays correctly.',
            findRichText: true),
        find.text('run the follow-up check'),
        find.text('Worked • 1 tool • 1 test run'),
        find.textContaining('Second final answer: follow-up check passed.',
            findRichText: true),
      ]);
    },
  );

  testWidgets(
    'badger-kv chat history API load displays as active running chat conversation',
    (tester) async {
      final requests = <http.BaseRequest>[];
      final api = _badgerHistoryApi(requests);
      addTearDown(api.dispose);

      final history = await api.fetchProjectChatConversation(
        'badger-chat',
        cwd: '/repo',
      );
      final chat = history.toChatConversation(workspacePath: '/repo');

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          // This is intentionally the active-chat path used when a persisted
          // session is hydrated back into the currently running conversation,
          // not the completed-history replay path.
          completedHistoryReplay: false,
          messages: chat.messages,
          workspacePath: chat.workspacePath,
        ),
      );
      await tester.pumpAndSettle();

      expect(requests, hasLength(1));
      expect(find.text('implement the fix'), findsOneWidget);
      expect(find.textContaining('read', findRichText: true), findsWidgets);
      expect(
          find.textContaining(
              'Final answer: completed history now replays correctly.',
              findRichText: true),
          findsOneWidget);
      expect(find.text('run the follow-up check'), findsOneWidget);
      expect(
          find.textContaining('2 tools', findRichText: true), findsOneWidget);
      expect(
          find.textContaining('Second final answer: follow-up check passed.',
              findRichText: true),
          findsOneWidget);

      // The active conversation should show compact assistant tool-call
      // activity, not a completed-history-only Worked card, and should not
      // expose stale pre/final transcript text as standalone final answers.
      expect(find.text('Worked • 1 tool'), findsNothing);
      expect(find.text('Worked • 2 tools'), findsNothing);
      expect(find.text('I will inspect the file'), findsNothing);
      expect(find.text('I found the issue'), findsNothing);
      expect(find.text('I will run tests'), findsNothing);
      expect(find.text('Tests passed'), findsNothing);

      _expectVerticalOrder(tester, [
        find.text('implement the fix'),
        find.textContaining('read', findRichText: true),
        find.textContaining(
            'Final answer: completed history now replays correctly.',
            findRichText: true),
        find.text('run the follow-up check'),
        find.textContaining('2 tools', findRichText: true),
        find.textContaining('Second final answer: follow-up check passed.',
            findRichText: true),
      ]);
    },
  );

  testWidgets(
    'expanded completed history Worked card dedupes tool activity and assistant deltas',
    (tester) async {
      final tool = RuntimeTool(
        id: 'tool-duplicate',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'unique deduped tool output',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant('final answer')
        ..tools['tool-duplicate'] = tool
        ..elements.add(ConversationElement.text('I will inspect the file'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text('I will inspect the file'))
        ..elements.add(ConversationElement.tool(tool));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: [
            ChatMessage.user('make it work'),
            assistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.text('Worked • 1 tool'));
      await tester.pumpAndSettle();

      expect(
        find.textContaining('I will inspect the file', findRichText: true),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('turn-activity-summary')),
        findsOneWidget,
      );
      expect(find.text('unique deduped tool output'), findsNothing);
    },
  );

  testWidgets(
      'live conversation surface does not insert completed-history card',
      (tester) async {
    final assistant = ChatMessage.assistant('live answer')
      ..tools['tool-1'] = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );

    await tester.pumpWidget(
      ConversationSurfaceTestHarness(
        messages: [
          ChatMessage.user('live prompt'),
          assistant,
        ],
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('live prompt'), findsOneWidget);
    expect(find.text('live answer'), findsOneWidget);
    expect(find.text('Worked • 1 tool'), findsNothing);
  });
}

TasteCodeApi _badgerHistoryApi(List<http.BaseRequest> requests) {
  return TasteCodeApi(
    baseUrl: 'http://runtime.test',
    client: _FakeHttpClient((request) async {
      requests.add(request);
      expect(request.method, 'GET');
      expect(request.url.path, '/api/chat-history/badger-chat');
      expect(request.url.queryParameters['workspaceRoot'], '/repo');
      return http.Response(jsonEncode(_badgerKvChatHistoryFixture()), 200);
    }),
  );
}

Map<String, dynamic> _badgerKvChatHistoryFixture() {
  return {
    'chatId': 'badger-chat',
    'sessionGroupId': 'badger-chat',
    'title': 'Badger chat',
    'loadedThrough': '2026-07-15T13:00:00Z',
    'loadedThroughSeq': 6,
    'displayWindowFrom': 0,
    'displayWindowTo': 6,
    'totalMessages': 6,
    'hasMoreBefore': false,
    'messages': [
      {
        'id': 'msg-user-1',
        'seq': 1,
        'role': 'user',
        'text': 'implement the fix',
        'createdAt': '2026-07-15T13:00:00Z',
      },
      {
        'id': 'msg-assistant-tool-1',
        'seq': 2,
        'role': 'assistant',
        'text': 'I will inspect the file\nI found the issue',
        'conversationDisplayMode': 'codex',
        'createdAt': '2026-07-15T13:00:01Z',
        'elements': [
          {'kind': 'text', 'text': 'I will inspect the file'},
          {
            'kind': 'tool',
            'tool': {
              'id': 'call-read',
              'name': 'read',
              'input': jsonEncode({'path': 'lib/src/app.dart'}),
              'output': 'match in conversation_message.dart',
              'isError': false,
              'running': false,
            },
          },
          {'kind': 'text', 'text': 'I found the issue'},
        ],
        'tools': [
          {
            'id': 'call-read',
            'name': 'read',
            'input': jsonEncode({'path': 'lib/src/app.dart'}),
            'output': 'match in conversation_message.dart',
            'isError': false,
            'running': false,
          },
        ],
      },
      {
        'id': 'msg-assistant-final-1',
        'seq': 3,
        'role': 'assistant',
        'text': 'Final answer: completed history now replays correctly.',
        'conversationDisplayMode': 'codex',
        'createdAt': '2026-07-15T13:00:02Z',
      },
      {
        'id': 'msg-user-2',
        'seq': 4,
        'role': 'user',
        'text': 'run the follow-up check',
        'createdAt': '2026-07-15T13:00:03Z',
      },
      {
        'id': 'msg-assistant-tool-2',
        'seq': 5,
        'role': 'assistant',
        'text': 'I will run tests\nTests passed',
        'conversationDisplayMode': 'codex',
        'createdAt': '2026-07-15T13:00:04Z',
        'elements': [
          {'kind': 'text', 'text': 'I will run tests'},
          {
            'kind': 'tool',
            'tool': {
              'id': 'call-bash-1',
              'name': 'bash',
              'input': jsonEncode({'command': 'flutter test'}),
              'output': 'all tests passed',
              'isError': false,
              'running': false,
            },
          },
          {
            'kind': 'tool',
            'tool': {
              'id': 'call-bash-2',
              'name': 'bash',
              'input': jsonEncode({'command': 'git diff --check'}),
              'output': 'no whitespace errors',
              'isError': false,
              'running': false,
            },
          },
          {'kind': 'text', 'text': 'Tests passed'},
        ],
        'tools': [
          {
            'id': 'call-bash-1',
            'name': 'bash',
            'input': jsonEncode({'command': 'flutter test'}),
            'output': 'all tests passed',
            'isError': false,
            'running': false,
          },
          {
            'id': 'call-bash-2',
            'name': 'bash',
            'input': jsonEncode({'command': 'git diff --check'}),
            'output': 'no whitespace errors',
            'isError': false,
            'running': false,
          },
        ],
      },
      {
        'id': 'msg-assistant-final-2',
        'seq': 6,
        'role': 'assistant',
        'text': 'Second final answer: follow-up check passed.',
        'conversationDisplayMode': 'codex',
        'createdAt': '2026-07-15T13:00:05Z',
      },
    ],
  };
}

void _expectVerticalOrder(WidgetTester tester, List<Finder> finders) {
  for (var index = 0; index < finders.length - 1; index++) {
    expect(
      tester.getTopLeft(finders[index]).dy,
      lessThan(tester.getTopLeft(finders[index + 1]).dy),
    );
  }
}

class _FakeHttpClient extends http.BaseClient {
  _FakeHttpClient(this.handler);

  final Future<http.Response> Function(http.Request request) handler;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    if (request is! http.Request) {
      throw StateError('expected http.Request');
    }
    final response = await handler(request);
    return http.StreamedResponse(
      Stream<List<int>>.fromIterable([response.bodyBytes]),
      response.statusCode,
      headers: response.headers,
      reasonPhrase: response.reasonPhrase,
      request: request,
    );
  }
}
