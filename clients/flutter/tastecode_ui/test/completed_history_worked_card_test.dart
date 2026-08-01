import 'dart:convert';

import 'package:flutter/foundation.dart';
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
      const finalAnswer = 'Final answer: the vLLM worked tab is compact.';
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
    'completed history replay shows final text without redundant worked card',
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
      expect(find.textContaining('Worked •'), findsNothing);
      expect(find.text('canonical final response'), findsOneWidget);
      expect(find.text('draft before tool'), findsNothing);
      expect(find.text('stale post-tool transcript'), findsNothing);
    },
  );

  testWidgets(
    'active completed background tool turn shows a single worked-for activity label',
    (tester) async {
      final startedAt = DateTime.parse('2026-07-18T12:00:00Z');
      final completedAt = DateTime.parse('2026-07-18T12:00:05Z');
      final tool = RuntimeTool(
        id: 'tool-background',
        name: 'bash',
        input: jsonEncode({'command': 'sleep 5 && echo done'}),
        output: 'done',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant(
        'background task complete',
        startedAt: startedAt,
      )
        ..completedAt = completedAt
        ..turnSummary = const TurnToolSummary(
          changedFiles: [
            DiffFileSummary(path: 'lib/main.dart', added: 1, removed: 0),
          ],
        )
        ..tools['tool-background'] = tool
        ..elements.add(ConversationElement.text('Starting background work.'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text('background task complete'));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          messages: [
            ChatMessage.user('run background job'),
            assistant,
          ],
        ),
      );
      await tester.pump();

      expect(find.textContaining('Worked for'), findsOneWidget);
      expect(find.text('Worked'), findsNothing);
      expect(find.text('background task complete'), findsOneWidget);
    },
  );

  testWidgets(
    'completed history split work and final rows show no duplicate worked label',
    (tester) async {
      final startedAt = DateTime.parse('2026-07-18T12:00:00Z');
      final completedAt = DateTime.parse('2026-07-18T12:00:05Z');
      final tool = RuntimeTool(
        id: 'tool-split-work-final',
        name: 'bash',
        input: jsonEncode({'command': 'echo done'}),
        output: 'done',
        isError: false,
        running: false,
      );
      final workAssistant = ChatMessage.assistant(
        'Starting background work.\nbackground task complete',
        startedAt: startedAt,
      )
        ..completedAt = completedAt
        ..tools['tool-split-work-final'] = tool
        ..elements.add(ConversationElement.text('Starting background work.'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text('background task complete'));
      final finalAssistant = ChatMessage.assistant(
        'background task complete',
        startedAt: completedAt.add(const Duration(milliseconds: 1)),
      )..completedAt = completedAt.add(const Duration(milliseconds: 1));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: [
            ChatMessage.user('run background job', startedAt: startedAt),
            workAssistant,
            finalAssistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('run background job'), findsOneWidget);
      expect(find.textContaining('Worked for'), findsOneWidget);
      expect(find.text('background task complete'), findsOneWidget);
      expect(find.text('Starting background work.'), findsNothing);
    },
  );

  testWidgets(
    'completed history split work row compacts persisted element-only tools',
    (tester) async {
      final startedAt = DateTime.parse('2026-07-18T12:00:00Z');
      final completedAt = DateTime.parse('2026-07-18T12:00:05Z');
      final tool = RuntimeTool(
        id: 'tool-element-only-work-final',
        name: 'bash',
        input: jsonEncode({'command': 'echo done'}),
        output: 'done',
        isError: false,
        running: false,
      );
      final workAssistant = ChatMessage.assistant(
        'Starting background work.\nbackground task complete',
        startedAt: startedAt,
      )
        ..completedAt = completedAt
        // Hydrated history can preserve tool activity only in ordered display
        // elements while the live message.tools map is empty. This still must
        // compact to the same Worked-for row when a separate final response is
        // rendered below it.
        ..elements.add(ConversationElement.text('Starting background work.'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text('background task complete'));
      final finalAssistant = ChatMessage.assistant(
        'background task complete',
        startedAt: completedAt.add(const Duration(milliseconds: 1)),
      )..completedAt = completedAt.add(const Duration(milliseconds: 1));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          completedHistoryReplay: true,
          messages: [
            ChatMessage.user('run background job', startedAt: startedAt),
            workAssistant,
            finalAssistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('run background job'), findsOneWidget);
      expect(find.textContaining('Worked for'), findsOneWidget);
      expect(find.text('background task complete'), findsOneWidget);
      expect(find.text('Starting background work.'), findsNothing);
      expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    },
  );

  testWidgets(
    'refreshed completed tool message shows final answer without duplicated activity blocks',
    (tester) async {
      final startedAt = DateTime.parse('2026-07-18T12:00:00Z');
      final completedAt = DateTime.parse('2026-07-18T12:00:05Z');
      final tool = RuntimeTool(
        id: 'tool-refresh-duplicate',
        name: 'bash',
        input: jsonEncode({'command': 'echo done'}),
        output: 'done',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant(
        'Final answer after refresh',
        startedAt: startedAt,
      )
        ..completedAt = completedAt
        ..tools['tool-refresh-duplicate'] = tool
        ..elements.add(ConversationElement.text('I will run the command.'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text('Final answer after refresh'));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          messages: [
            ChatMessage.user('refresh duplicate repro', startedAt: startedAt),
            assistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('refresh duplicate repro'), findsOneWidget);
      expect(
        find.textContaining('Final answer after refresh', findRichText: true),
        findsOneWidget,
      );
      expect(find.textContaining('Worked for'), findsOneWidget);
      expect(find.text('I will run the command.'), findsNothing);
      expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    },
  );

  testWidgets(
    'completed tool work without file changes shows one worked-for label',
    (tester) async {
      final startedAt = DateTime.parse('2026-07-18T12:00:00Z');
      final completedAt = DateTime.parse('2026-07-18T12:00:05Z');
      final tool = RuntimeTool(
        id: 'tool-background-no-changes',
        name: 'bash',
        input: jsonEncode({'command': 'echo done'}),
        output: 'done',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant(
        'background task complete',
        startedAt: startedAt,
      )
        ..completedAt = completedAt
        ..tools['tool-background-no-changes'] = tool
        ..elements.add(ConversationElement.text('Starting background work.'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text('background task complete'));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          messages: [
            ChatMessage.user('run background job'),
            assistant,
          ],
        ),
      );
      await tester.pump();

      expect(find.textContaining('Worked for'), findsOneWidget);
      expect(find.text('Worked'), findsNothing);
      expect(find.text('background task complete'), findsOneWidget);
    },
  );

  testWidgets(
    'stale non-latest assistant rows are not shown as still working',
    (tester) async {
      final startedAt = DateTime.now().subtract(const Duration(seconds: 30));
      final firstAssistant = ChatMessage.assistant(
        'I will inspect the rendering path.',
        startedAt: startedAt,
        turnDone: false,
      );
      final secondAssistant = ChatMessage.assistant(
        'I will inspect the status line implementation.',
        startedAt: startedAt.add(const Duration(seconds: 1)),
        turnDone: false,
      );

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          messages: [
            ChatMessage.user('still duplicate'),
            firstAssistant,
            secondAssistant,
          ],
        ),
      );
      await tester.pump();

      expect(find.textContaining('Working for'), findsOneWidget);
      expect(find.textContaining('Worked for'), findsOneWidget);
      expect(find.text('I will inspect the rendering path.'), findsOneWidget);
      expect(
        find.text('I will inspect the status line implementation.'),
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'overlapping active assistant projection replaces older streamed row',
    (tester) async {
      final startedAt = DateTime.now().subtract(const Duration(seconds: 95));
      final tool = RuntimeTool(
        id: 'tool-overlap-old',
        name: 'bash',
        input: jsonEncode({'command': 'rg Thinking lib'}),
        output: '',
        isError: false,
        running: true,
      );
      final olderProjection = ChatMessage.assistant(
        'I will inspect the message renderer.',
        startedAt: startedAt,
        turnDone: false,
      )
        ..elements.add(
          ConversationElement.text('I will inspect the message renderer.'),
        )
        ..tools['tool-overlap-old'] = tool
        ..elements.add(ConversationElement.tool(tool));
      final activeProjection = ChatMessage.assistant(
        'I will inspect the message renderer.',
        startedAt: startedAt.add(const Duration(milliseconds: 200)),
        turnDone: false,
      )
        ..elements.add(
          ConversationElement.text('I will inspect the message renderer.'),
        )
        ..tools['tool-overlap-active'] = tool.copyWith(
          id: 'tool-overlap-active',
        )
        ..elements.add(
          ConversationElement.tool(
            tool.copyWith(id: 'tool-overlap-active'),
          ),
        );

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          messages: [
            ChatMessage.user('fix duplicate display'),
            olderProjection,
            activeProjection,
          ],
        ),
      );
      await tester.pump();

      expect(find.textContaining('Working for'), findsOneWidget);
      expect(find.text('I will inspect the message renderer.'), findsOneWidget);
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
      expect(find.textContaining('Worked for', findRichText: true),
          findsNWidgets(2));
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
        find.textContaining('Worked for', findRichText: true).first,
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
    'running hydrated history with previous work keeps live assistant visible',
    (tester) async {
      final completedTool = RuntimeTool(
        id: 'tool-completed-before-live',
        name: 'read_file',
        input: jsonEncode({'path': 'lib/main.dart'}),
        output: 'contents',
        isError: false,
        running: false,
      );
      final completedAssistant = ChatMessage.assistant(
        'Previous final answer.',
        turnDone: true,
      )
        ..tools['tool-completed-before-live'] = completedTool
        ..elements.add(ConversationElement.tool(completedTool))
        ..elements.add(ConversationElement.text('Previous final answer.'));
      final liveAssistant = ChatMessage.assistant(
        'Streaming live response.',
        turnDone: false,
      )..elements.add(ConversationElement.text('Streaming live response.'));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          compactAssistantHistory: true,
          running: true,
          messages: [
            ChatMessage.user('previous task'),
            completedAssistant,
            ChatMessage.user('new task'),
            liveAssistant,
          ],
        ),
      );
      await tester.pump();

      expect(find.text('previous task'), findsOneWidget);
      expect(find.text('Previous final answer.'), findsOneWidget);
      expect(find.text('new task'), findsOneWidget);
      expect(find.text('Streaming live response.'), findsOneWidget);
    },
  );

  testWidgets(
    'main chat return from background worked tab shows clear compact final answer',
    (tester) async {
      final startedAt = DateTime.parse('2026-07-18T12:00:00Z');
      final completedAt = DateTime.parse('2026-07-18T12:00:05Z');
      final tool = RuntimeTool(
        id: 'tool-return-background',
        name: 'bash',
        input: jsonEncode({'command': 'echo done'}),
        output: 'done',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant(
        'Final answer: background work is complete.',
        startedAt: startedAt,
      )
        ..completedAt = completedAt
        ..tools['tool-return-background'] = tool
        ..elements
            .add(ConversationElement.reasoning('Planning background work.'))
        ..elements.add(ConversationElement.text('Starting background work.'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(
          ConversationElement.text(
              'Final answer: background work is complete.'),
        );

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          // This matches the active/main chat path when a completed background
          // turn is displayed again after returning from the Worked tab.
          completedHistoryReplay: false,
          messages: [
            ChatMessage.user('run it in the background', startedAt: startedAt),
            assistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('run it in the background'), findsOneWidget);
      expect(
        find.textContaining('Final answer: background work is complete.',
            findRichText: true),
        findsOneWidget,
      );
      expect(find.text('Starting background work.'), findsNothing);
      expect(find.text('Planning background work.'), findsNothing);
      expect(find.byKey(const ValueKey('tool-row')), findsNothing);
      expect(find.textContaining('Worked for'), findsOneWidget);
    },
  );

  testWidgets(
    'active split completed work row remains compact when followed by final response',
    (tester) async {
      final startedAt = DateTime.parse('2026-07-18T12:00:00Z');
      final completedAt = DateTime.parse('2026-07-18T12:00:05Z');
      final tool = RuntimeTool(
        id: 'tool-active-split-work-final',
        name: 'bash',
        input: jsonEncode({'command': 'echo done'}),
        output: 'done',
        isError: false,
        running: false,
      );
      final workAssistant = ChatMessage.assistant(
        'Starting background work.\nbackground task complete',
        startedAt: startedAt,
      )
        ..completedAt = completedAt
        ..tools['tool-active-split-work-final'] = tool
        ..elements.add(ConversationElement.text('Starting background work.'))
        ..elements.add(ConversationElement.tool(tool))
        ..elements.add(ConversationElement.text('background task complete'));
      final finalAssistant = ChatMessage.assistant(
        'Final answer: background task complete.',
        startedAt: completedAt.add(const Duration(milliseconds: 1)),
      )..completedAt = completedAt.add(const Duration(milliseconds: 1));

      await tester.pumpWidget(
        ConversationSurfaceTestHarness(
          // Active/main-chat path: the work transcript row is no longer the
          // latest assistant once the final response row arrives. It should
          // still collapse to the compact "Worked for …" summary rather than
          // rendering the old assistant transcript as a full assistant message.
          completedHistoryReplay: false,
          messages: [
            ChatMessage.user('run background job', startedAt: startedAt),
            workAssistant,
            finalAssistant,
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('run background job'), findsOneWidget);
      expect(find.textContaining('Worked for'), findsOneWidget);
      expect(
          find.text('Final answer: background task complete.'), findsOneWidget);
      expect(find.text('Starting background work.'), findsNothing);
      expect(find.byKey(const ValueKey('tool-row')), findsNothing);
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
