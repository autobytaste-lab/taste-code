import 'dart:async';
import 'dart:convert';
import 'dart:io' as io;

import 'package:cross_file/cross_file.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';
import 'package:tastecode_ui/main.dart';

void _boundaryMergeTests() {
  group('boundary merge', () {
    test('boundary merge preserves live active assistant while running', () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..runningFromBackend = true
        ..loadedThroughSeq = 11
        ..activeTurnStartSeq = 10
        ..activeTurnLastSeq = 0
        ..busy = true;
      final user = ChatMessage.user('Run task', id: 'user-10', seq: 10);
      final liveAssistant = ChatMessage.assistant(
        'live partial that is richer',
        id: 'assistant-10',
        seq: 11,
        turnDone: false,
      );
      existing.messages.addAll([user, liveAssistant]);
      existing.activeAssistant = liveAssistant;

      final hydrated = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..runningFromBackend = true
        ..loadedThroughSeq = 11
        ..activeTurnStartSeq = 10
        ..activeTurnLastSeq = 0;
      hydrated.messages.addAll([
        ChatMessage.user('Earlier prompt', id: 'user-1', seq: 1),
        ChatMessage.assistant('Earlier answer', id: 'assistant-2', seq: 2),
        ChatMessage.user('Run task', id: 'user-10', seq: 10),
        ChatMessage.assistant('old partial', id: 'assistant-10', seq: 11),
      ]);

      mergeHydratedHistoryWithLiveSuffix(existing, hydrated);

      expect(existing.messages.map((message) => message.text).toList(), [
        'Earlier prompt',
        'Earlier answer',
        'Run task',
        'live partial that is richer',
      ]);
      expect(existing.activeAssistant, same(liveAssistant));
      expect(
        existing.messages.where((message) => message.id == 'assistant-10'),
        hasLength(1),
      );
    });

    test('boundary merge hands completed turn back to hydrated Badger view',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..runningFromBackend = false
        ..loadedThroughSeq = 12
        ..activeTurnStartSeq = 10
        ..activeTurnLastSeq = 12;
      final liveAssistant = ChatMessage.assistant(
        'live partial',
        id: 'assistant-10',
        seq: 11,
        turnDone: false,
      );
      existing.messages.add(liveAssistant);
      existing.activeAssistant = liveAssistant;
      existing.busy = true;

      final hydrated = ChatConversation(id: 'chat-1', title: 'Chat history')
        ..runningFromBackend = false
        ..loadedThroughSeq = 12
        ..activeTurnStartSeq = 10
        ..activeTurnLastSeq = 12;
      hydrated.messages.addAll([
        ChatMessage.user('Run task', id: 'user-10', seq: 10),
        ChatMessage.assistant('final Badger text', id: 'assistant-10', seq: 11),
      ]);

      mergeHydratedHistoryWithLiveSuffix(existing, hydrated);

      expect(existing.busy, isFalse);
      expect(existing.activeAssistant, isNull);
      expect(existing.messages.map((message) => message.text).toList(), [
        'Run task',
        'final Badger text',
      ]);
    });
  });
}

void _activeTurnBoundaryModelTests() {
  group('active turn boundary metadata', () {
    test(
        'parses running active turn boundary metadata from project conversation',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1.jsonl',
        'title': 'Chat history',
        'running': true,
        'loadedThroughSeq': 14,
        'activeTurnStartSeq': 10,
        'activeTurnLastSeq': 18,
        'messages': [
          {
            'id': 'msg-1',
            'seq': 1,
            'role': 'user',
            'content': 'Earlier prompt',
            'createdAt': '2026-07-31T10:00:00Z',
          },
        ],
      });

      expect(conversation.chatId, 'chat-1');
      expect(conversation.running, isTrue);
      expect(conversation.loadedThroughSeq, 14);
      expect(conversation.activeTurnStartSeq, 10);
      expect(conversation.activeTurnLastSeq, 18);
      expect(conversation.hasActiveTurnBoundary, isTrue);
      expect(conversation.isSeqInsideActiveTurn(9), isFalse);
      expect(conversation.isSeqInsideActiveTurn(10), isTrue);
      expect(conversation.isSeqInsideActiveTurn(18), isTrue);
      expect(conversation.isHydratedThroughActiveTurn, isFalse);
    });

    test('copies active turn boundary metadata into ChatConversation', () {
      final chat = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'title': 'Chat history',
        'running': true,
        'loadedThroughSeq': 21,
        'activeTurnStartSeq': 20,
        'activeTurnLastSeq': 21,
        'messages': [
          {
            'id': 'msg-20',
            'seq': 20,
            'role': 'assistant',
            'content': 'final text',
            'createdAt': '2026-07-31T10:00:00Z',
          },
        ],
      }).toChatConversation();

      expect(chat.runningFromBackend, isTrue);
      expect(chat.loadedThroughSeq, 21);
      expect(chat.activeTurnStartSeq, 20);
      expect(chat.activeTurnLastSeq, 21);
      expect(chat.hasActiveTurnBoundary, isTrue);
      expect(chat.isHydratedThroughActiveTurn, isTrue);
    });
  });
}

void _chatTurnTimestampTests() {
  group('chat turn timestamps', () {
    test('offsets optimistic assistant timestamp from user timestamp', () {
      final now = DateTime.parse('2026-07-18T12:34:56.789Z');

      final timestamps = timestampsForOutgoingTurn(now: now);

      expect(timestamps.userStartedAt, now);
      expect(
        timestamps.assistantStartedAt,
        now.add(const Duration(seconds: 1)),
      );
    });

    test(
        'empty outgoing shell survives busy reservation before messages append',
        () {
      final chat = ChatConversation(id: 'local-1', title: 'New chat')
        ..busy = true
        ..status = 'starting';

      expect(chat.isReusableEmptyChat, isFalse);
      expect(chat.isEmptyOutgoingTurnShell, isTrue);
      expect(
        shouldShowNewChatLandingForChat(
          chat: chat,
          summary: null,
          showStandalonePage: false,
          hydrating: false,
        ),
        isTrue,
      );
    });

    test('empty outgoing shell allows slash and skill first-turn setup', () {
      final chat = ChatConversation(id: 'local-2', title: 'New chat')
        ..busy = true
        ..status = 'starting'
        ..AutoByTasteBootstrapped = true
        ..activeSkills = const [
          ActiveSkillRef(
            id: 'skill-1',
            name: 'Skill',
            source: 'bundled',
          ),
        ];

      expect(chat.isReusableEmptyChat, isFalse);
      expect(chat.isEmptyOutgoingTurnShell, isTrue);

      chat.messages.add(ChatMessage.user('Hello'));
      expect(chat.isEmptyOutgoingTurnShell, isFalse);
    });

    test('hides leaked system prompt text from user display', () {
      const leaked = '''Knowledge cutoff: 2024-06
Current date: 2026-07-27

You are an AI assistant accessed via an API.

__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__''';

      expect(chatTextLooksLikeSystemPromptLeak(leaked), isTrue);
      expect(chatEndUserDisplayText(leaked), isEmpty);
      expect(formatChatMessageCopyText(ChatMessage.user(leaked)), isEmpty);
    });

    test('hydrates leaked system prompt user history as hidden text', () {
      const leaked = '''__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__
Knowledge cutoff: 2024-06
Current date: 2026-07-27

You are an AI assistant accessed via an API.''';

      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'title': leaked,
        'messages': [
          {
            'role': 'user',
            'text': leaked,
            'createdAt': '2026-07-27T12:00:00Z',
          },
          {
            'role': 'assistant',
            'text': 'visible answer',
            'createdAt': '2026-07-27T12:00:01Z',
          },
        ],
      }).toChatConversation();

      expect(conversation.title, 'Chat history');
      expect(conversation.messages.first.role, MessageRole.user);
      expect(conversation.messages.first.text, isEmpty);
      expect(conversation.preview, 'visible answer');
    });

    test('does not restore leaked system prompt from user history elements',
        () {
      const leaked = '''__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__
Knowledge cutoff: 2024-06
Current date: 2026-07-27

You are an AI assistant accessed via an API.''';

      final message = ProjectChatMessage(
        role: 'user',
        text: leaked,
        elements: [ConversationElement.text(leaked)],
      ).toChatMessage();

      expect(message.text, isEmpty);
    });

    test('compacts attached AutoByTaste workflow history element text', () {
      const raw = '''/AutoByTaste run brainstorming "Build a recipe app"

Attached files:
- uploaded image "mock.png": /tmp/mock.png

Use only these temporary uploaded file paths for this request. Do not access or infer the original source file paths. Inspect uploaded image paths when visual context is needed.''';

      final message = ProjectChatMessage(
        role: 'user',
        text: raw,
        elements: [ConversationElement.text(raw)],
      ).toChatMessage();

      expect(message.text, autoByTasteWorkflowDisplayLabel);
      expect(message.text, isNot(contains('Attached files:')));
      expect(message.text, isNot(contains('/tmp/mock.png')));
    });

    test('hides internal workflow prompt attached context chips', () {
      const internalAutoByTastePrompt =
          'Load and run AutoByTaste software-development skills vendored from github.com/obra/AutoByTaste.';
      final message = ProjectChatMessage(
        role: 'user',
        text: 'Build the feature',
        elements: [ConversationElement.steerPrompt(internalAutoByTastePrompt)],
      ).toChatMessage();

      expect(message.text, 'Build the feature');
      expect(
        message.displayElements.any(
          (element) => element.kind == ConversationElementKind.steerPrompt,
        ),
        isFalse,
      );
      expect(
        message.displayElements.map((element) => element.text).join('\n'),
        isNot(contains('AutoByTaste software-development skills')),
      );
      expect(attachedContextChipsForMessage(message), isEmpty);
      expect(formatChatMessageCopyText(message), 'Build the feature');
    });

    test('hides GSD runtime workflow prompt attached context chips', () {
      const internalGsdPrompt =
          'Load GSD workflow assets and drive autonomous project planning, phase state, and roadmap execution in the active workspace.';
      final message = ProjectChatMessage(
        role: 'user',
        text: 'Plan phase 1',
        elements: [ConversationElement.steerPrompt(internalGsdPrompt)],
      ).toChatMessage();

      expect(message.text, 'Plan phase 1');
      expect(
        message.displayElements.any(
          (element) => element.kind == ConversationElementKind.steerPrompt,
        ),
        isFalse,
      );
      expect(
        message.displayElements.map((element) => element.text).join('\n'),
        isNot(contains('GSD workflow assets')),
      );
      expect(attachedContextChipsForMessage(message), isEmpty);
      expect(formatChatMessageCopyText(message), 'Plan phase 1');
    });

    test('hydrates user history text from content and prompt aliases', () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'title': 'Chat history',
        'messages': [
          {
            'id': 'msg-1',
            'seq': 1,
            'role': 'user',
            'content': 'First user request from content',
            'createdAt': '2026-07-27T12:00:00Z',
          },
          {
            'id': 'msg-2',
            'seq': 2,
            'role': 'assistant',
            'content': 'Assistant answer from content',
            'createdAt': '2026-07-27T12:00:01Z',
          },
          {
            'id': 'msg-3',
            'seq': 3,
            'role': 'user',
            'prompt': 'Second user request from prompt',
            'createdAt': '2026-07-27T12:00:02Z',
          },
        ],
      }).toChatConversation();

      expect(
        conversation.messages.map((message) => message.text).toList(),
        [
          'First user request from content',
          'Assistant answer from content',
          'Second user request from prompt',
        ],
      );
      expect(conversation.userCount, 2);
      expect(conversation.assistantCount, 1);
      expect(conversation.resolvedTitle, 'First user request from content');
    });

    test(
        'preserves backend transcript order for duplicate sequenced assistant turns',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'title': 'Chat history',
        'messages': [
          {
            'id': 'msg-1',
            'seq': 1,
            'role': 'user',
            'content': 'First user request',
            'createdAt': '2026-07-27T12:00:10Z',
          },
          {
            'id': 'msg-2-tool',
            'seq': 2,
            'role': 'assistant',
            'elements': [
              {
                'kind': 'tool',
                'createdAt': '2026-07-27T12:00:01Z',
                'tool': {
                  'id': 'tool-1',
                  'name': 'bash',
                  'input': '{"command":"echo first"}',
                  'output': 'first',
                  'running': false,
                },
              },
            ],
            'createdAt': '2026-07-27T12:00:01Z',
          },
          {
            'id': 'msg-2-final',
            'seq': 2,
            'role': 'assistant',
            'content': 'First final response',
            'createdAt': '2026-07-27T12:00:02Z',
          },
          {
            'id': 'msg-3',
            'seq': 3,
            'role': 'user',
            'content': 'Second user request',
            'createdAt': '2026-07-27T12:00:03Z',
          },
          {
            'id': 'msg-4',
            'seq': 4,
            'role': 'assistant',
            'content': 'Second final response',
            'createdAt': '2026-07-27T12:00:04Z',
          },
        ],
      }).toChatConversation();

      expect(
        conversation.messages.map((message) => message.text).toList(),
        [
          'First user request',
          'First final response',
          'Second user request',
          'Second final response',
        ],
      );
      expect(
        conversation.messages.map((message) => message.role).toList(),
        [
          MessageRole.user,
          MessageRole.assistant,
          MessageRole.user,
          MessageRole.assistant,
        ],
      );
    });

    test(
        'preserves backend order when a later user prompt shares the previous assistant seq',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-duplicate-boundary',
        'title': 'Chat history',
        'messages': [
          {
            'id': 'msg-user-1',
            'seq': 1,
            'role': 'user',
            'content': 'First task',
            'createdAt': '2026-07-27T12:00:00Z',
          },
          {
            'id': 'msg-assistant-work-1',
            'seq': 2,
            'role': 'assistant',
            'elements': [
              {
                'kind': 'tool',
                'createdAt': '2026-07-27T12:00:01Z',
                'tool': {
                  'id': 'tool-1',
                  'name': 'bash',
                  'input': '{"command":"echo first"}',
                  'output': 'first',
                  'running': false,
                },
              },
            ],
            'createdAt': '2026-07-27T12:00:01Z',
          },
          {
            'id': 'msg-assistant-final-1',
            'seq': 2,
            'role': 'assistant',
            'content': 'First task final response',
            'createdAt': '2026-07-27T12:00:02Z',
          },
          {
            'id': 'msg-user-2',
            'seq': 2,
            'role': 'user',
            'content': 'Second task',
            'createdAt': '2026-07-27T12:00:10Z',
          },
          {
            'id': 'msg-assistant-work-2',
            'seq': 3,
            'role': 'assistant',
            'elements': [
              {
                'kind': 'tool',
                'createdAt': '2026-07-27T12:00:11Z',
                'tool': {
                  'id': 'tool-2',
                  'name': 'bash',
                  'input': '{"command":"echo second"}',
                  'output': 'second',
                  'running': false,
                },
              },
            ],
            'createdAt': '2026-07-27T12:00:11Z',
          },
          {
            'id': 'msg-assistant-final-2',
            'seq': 3,
            'role': 'assistant',
            'content': 'Second task final response',
            'createdAt': '2026-07-27T12:00:12Z',
          },
        ],
      }).toChatConversation();

      expect(
        conversation.messages.map((message) => message.text).toList(),
        [
          'First task',
          'First task final response',
          'Second task',
          'Second task final response',
        ],
      );
      expect(conversation.messages[1].tools.keys, contains('tool-1'));
      expect(conversation.messages[3].tools.keys, contains('tool-2'));
    });

    test(
        'terminal final output appends only file-change footer after streamed final text',
        () {
      final message = ChatMessage.assistant('', turnDone: false)
        ..appendText('I inspected the repo and updated the Flutter chat view.');

      final delta = finalAssistantOutputToInsert(
        message,
        '''I inspected the repo and updated the Flutter chat view.

1 file changed
- clients/flutter/tastecode_ui/lib/src/data/runtime_assistant_text_dedupe.dart''',
      );

      expect(delta, contains('1 file changed'));
      expect(delta, isNot(contains('I inspected the repo')));
    });

    test(
        'terminal final output does not repeat old assistant message before footer',
        () {
      final message = ChatMessage.assistant('', turnDone: false)
        ..appendText('Old streamed assistant context that is already visible.')
        ..upsertTool(RuntimeTool(
          id: 'tool-1',
          name: 'edit_file',
          input: jsonEncode({'path': 'lib/file.dart'}),
          output: 'ok',
          isError: false,
          running: false,
        ))
        ..appendText('Final assistant response after editing files.');

      final delta = finalAssistantOutputToInsert(
        message,
        '''Final assistant response after editing files.

1 file changed
- lib/file.dart''',
      );

      expect(delta.trimLeft(), startsWith('1 file changed'));
      expect(delta, isNot(contains('Final assistant response')));
      expect(delta, isNot(contains('Old streamed assistant context')));
    });

    test('markTurnDone clears vLLM parsed tool elements with synthetic keys',
        () {
      final backendTool = RuntimeTool(
        id: 'call-backend',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: true,
      );
      final parsedDisplayTool = RuntimeTool(
        id: 'display_vllm_tool_0',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: '',
        isError: false,
        running: true,
      );
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      )
        ..tools[backendTool.key] = backendTool
        ..elements.add(ConversationElement.tool(parsedDisplayTool));

      message.markTurnDone(DateTime.parse('2026-07-18T12:00:05Z'));

      expect(message.tools.values.single.running, isFalse);
      expect(message.elements.single.tool?.running, isFalse);
    });

    test('vLLM display overlay completes duplicate same-input inline tool rows',
        () {
      final input = jsonEncode({'command': 'pwd'});
      final firstBackendTool = RuntimeTool(
        id: 'call-1',
        name: 'bash',
        input: input,
        output: '/tmp/one',
        isError: false,
        running: false,
      );
      final secondBackendTool = RuntimeTool(
        id: 'call-2',
        name: 'bash',
        input: input,
        output: '/tmp/two',
        isError: false,
        running: false,
      );
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      )
        ..tools[firstBackendTool.key] = firstBackendTool
        ..tools[secondBackendTool.key] = secondBackendTool
        ..elements.add(ConversationElement.text('''
<tool_call>
{"name":"bash","arguments":{"command":"pwd"}}
</tool_call>
<tool_call>
{"name":"bash","arguments":{"command":"pwd"}}
</tool_call>
'''));

      final displayTools = message.displayElements
          .where((element) => element.kind == ConversationElementKind.tool)
          .map((element) => element.tool)
          .toList();

      expect(displayTools, hasLength(2));
      expect(displayTools.map((tool) => tool?.running), [isFalse, isFalse]);
      expect(
          displayTools.map((tool) => tool?.output), ['/tmp/one', '/tmp/two']);
    });

    test('vLLM inline function tool call preserves nested arguments input', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      )..appendText('''
<tool_call>
{"id":"call-search-vllm","type":"function","function":{"name":"search","arguments":{"query":"vllm search empty input bug"}}}
</tool_call>
''');

      final displayTools = message.displayElements
          .where((element) => element.kind == ConversationElementKind.tool)
          .map((element) => element.tool)
          .toList();

      expect(displayTools, hasLength(1));
      expect(displayTools.single?.name, 'search');
      expect(
        displayTools.single?.input,
        jsonEncode({'query': 'vllm search empty input bug'}),
      );
      expect(
        summarizeToolInput(displayTools.single?.input ?? ''),
        contains('vllm search'),
      );
    });

    test('hydrates message and tool activity createdAt aliases', () {
      final userAt = DateTime.parse('2026-07-18T12:00:00Z');
      final assistantAt = DateTime.parse('2026-07-18T12:00:01Z');
      final toolAt = DateTime.parse('2026-07-18T12:00:02Z');
      final doneAt = DateTime.parse('2026-07-18T12:00:03Z');

      final message = ProjectChatMessage.fromJson({
        'role': 'assistant',
        'text': '',
        'timestamp': assistantAt.toIso8601String(),
        'elements': [
          {
            'kind': 'tool',
            'timestamp': toolAt.toIso8601String(),
            'completed_at': doneAt.toIso8601String(),
            'tool': {
              'name': 'Bash',
              'input': 'pwd',
              'output': '/tmp',
              'started_at': toolAt.toIso8601String(),
            },
          },
        ],
      }).toChatMessage();
      final user = ProjectChatMessage.fromJson({
        'role': 'user',
        'text': 'hello',
        'created_at_ms': userAt.millisecondsSinceEpoch,
      }).toChatMessage();

      expect(user.startedAt, userAt);
      expect(message.startedAt, assistantAt);
      expect(message.elements.single.startedAt, toolAt);
      expect(message.elements.single.completedAt, doneAt);
      expect(message.elements.single.tool?.createdAt, toolAt);
    });

    test('hydrates persisted turn summary for loaded chat history', () {
      final message = ProjectChatMessage.fromJson({
        'role': 'assistant',
        'createdAt': '2026-07-18T12:00:01Z',
        'turnSummary': {
          'changedFiles': [
            {
              'path': 'lib/main.dart',
              'addedLines': 12,
              'removedLines': 3,
            },
          ],
        },
      });

      expect(message.hasDisplayContent, isTrue);
      expect(message.turnSummary?.hasChanges, isTrue);
      expect(message.turnSummary?.changedFiles.single.path, 'lib/main.dart');

      final chatMessage = message.toChatMessage();

      expect(chatMessage.turnSummary?.hasChanges, isTrue);
      expect(
          chatMessage.turnSummary?.changedFiles.single.path, 'lib/main.dart');
      expect(chatMessage.turnSummary?.totalAdded, 12);
      expect(chatMessage.turnSummary?.totalRemoved, 3);
    });

    test(
        'hydrates loaded assistant tool elements with rich top-level tool data',
        () {
      final message = ProjectChatMessage.fromJson({
        'role': 'assistant',
        'text': 'final answer',
        'createdAt': '2026-07-18T12:00:01Z',
        'elements': [
          {
            'kind': 'text',
            'createdAt': '2026-07-18T12:00:01.100Z',
            'text': 'I will inspect the workspace.',
          },
          {
            'kind': 'tool',
            'createdAt': '2026-07-18T12:00:02Z',
            'tool': {
              'id': 'tool-1',
              'name': 'Bash',
              'input': '{"command":"pwd"}',
            },
          },
          {
            'kind': 'text',
            'createdAt': '2026-07-18T12:00:03Z',
            'text': 'The workspace is ready.',
          },
        ],
        'tools': [
          {
            'id': 'tool-1',
            'name': 'Bash',
            'input': '{"command":"pwd"}',
            'output': '/Users/dev/project',
            'running': false,
          },
        ],
      }).toChatMessage();

      expect(message.text, 'final answer');
      expect(message.tools, hasLength(1));
      expect(message.tools['tool-1']?.output, '/Users/dev/project');
      expect(
        message.elements.map((element) => element.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ],
      );
      expect(message.elements[1].tool?.output, '/Users/dev/project');
      expect(message.elements[1].startedAt,
          DateTime.parse('2026-07-18T12:00:02Z'));
    });

    test('turnElapsed counts background work after reasoning completes', () {
      final startedAt = DateTime.parse('2026-07-18T12:00:00Z');
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: startedAt,
        reasoningText: 'Plan.',
      )..appendReasoning('Plan.');

      message.appendText(
        'Starting work.',
        receivedAt: startedAt.add(const Duration(seconds: 1)),
      );
      message.markTurnDone(startedAt.add(const Duration(seconds: 5)));

      expect(message.elapsed(), const Duration(seconds: 5));
      expect(message.turnElapsed(), const Duration(seconds: 5));
    });

    test('runtime tool preserves arguments field as input', () {
      final tool = RuntimeTool.fromJson({
        'id': 'call-search-1',
        'name': 'search',
        'arguments': {'query': 'flutter empty search input'},
        'running': true,
      });

      expect(tool.name, 'search');
      expect(tool.input, jsonEncode({'query': 'flutter empty search input'}));
      expect(summarizeToolInput(tool.input), contains('flutter empty'));
    });

    test('runtime tool preserves OpenAI function arguments as input', () {
      const arguments = '{"query":"tastecode search tool empty input"}';
      final tool = RuntimeTool.fromJson({
        'id': 'call-search-2',
        'type': 'function',
        'function': {
          'name': 'search',
          'arguments': arguments,
        },
      });

      expect(tool.name, 'search');
      expect(tool.input, arguments);
      expect(summarizeToolInput(tool.input), contains('tastecode'));
    });

    test('stale timeout completion keeps prior output but clears running', () {
      final previous = RuntimeTool(
        id: 'tool-1',
        name: 'Bash',
        input: '{"command":"pwd"}',
        output: '/Users/dev/project',
        isError: false,
        running: true,
      );
      final incomingDone = RuntimeTool(
        id: 'tool-1',
        name: 'Bash',
        input: '{"command":"pwd"}',
        output: 'command interrupted: timeout',
        isError: true,
        running: false,
      );

      final merged = mergeRuntimeTool(previous, incomingDone);

      expect(merged.output, '/Users/dev/project');
      expect(merged.isError, isFalse);
      expect(merged.running, isFalse);
    });

    test('vLLM id-bearing completion retires anonymous running tool row', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.upsertTool(RuntimeTool(
        id: '',
        name: 'Bash',
        input: '{"cmd":"pwd"}',
        output: '',
        isError: false,
        running: true,
      ));
      message.upsertTool(RuntimeTool(
        id: 'call-vllm-1',
        name: 'Bash',
        input: '',
        output: '/Users/dev/project',
        isError: false,
        running: false,
      ));

      expect(message.tools, hasLength(1));
      expect(message.tools.containsKey('Bash'), isFalse);
      expect(message.tools['call-vllm-1']?.running, isFalse);
      expect(message.tools['call-vllm-1']?.output, '/Users/dev/project');

      final toolElements = message.displayElements
          .where((element) => element.kind == ConversationElementKind.tool)
          .toList();
      expect(toolElements, hasLength(1));
      expect(toolElements.single.tool?.running, isFalse);
      expect(toolElements.single.toolKey, 'call-vllm-1');
    });

    test('vLLM id-bearing completion does not guess among same-name tools', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.upsertTool(RuntimeTool(
        id: '',
        name: 'Bash',
        input: '{"cmd":"pwd"}',
        output: '',
        isError: false,
        running: true,
      ));
      message.upsertTool(RuntimeTool(
        id: '',
        name: 'Bash',
        input: '{"cmd":"ls"}',
        output: '',
        isError: false,
        running: true,
      ));
      message.upsertTool(RuntimeTool(
        id: 'call-vllm-ambiguous',
        name: 'Bash',
        input: '',
        output: 'done',
        isError: false,
        running: false,
      ));

      expect(
        message.tools.values
            .where((tool) => tool.running && tool.name == 'Bash'),
        hasLength(2),
      );
      expect(message.tools['call-vllm-ambiguous']?.running, isFalse);
    });

    test('vLLM same-name second completion retires synthetic running row', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.upsertTool(RuntimeTool(
        id: '',
        name: 'Bash',
        input: '{"cmd":"pwd"}',
        output: '',
        isError: false,
        running: true,
      ));
      message.upsertTool(RuntimeTool(
        id: '',
        name: 'Bash',
        input: '{"cmd":"ls"}',
        output: '',
        isError: false,
        running: true,
      ));
      message.upsertTool(RuntimeTool(
        id: '',
        name: 'Bash',
        input: '{"cmd":"pwd"}',
        output: '/Users/dev/project',
        isError: false,
        running: false,
      ));
      message.upsertTool(RuntimeTool(
        id: '',
        name: 'Bash',
        input: '{"cmd":"ls"}',
        output: 'README.md',
        isError: false,
        running: false,
      ));

      final rawTools = message.tools.values.toList();
      expect(rawTools, hasLength(2));
      expect(rawTools.where((tool) => tool.running), isEmpty);

      final rawElementTools = message.elements
          .where((element) => element.kind == ConversationElementKind.tool)
          .map((element) => element.tool)
          .whereType<RuntimeTool>()
          .toList();
      expect(rawElementTools, hasLength(2));
      expect(rawElementTools.where((tool) => tool.running), isEmpty);

      final tools = message.displayElements
          .where((element) => element.kind == ConversationElementKind.tool)
          .map((element) => element.tool)
          .whereType<RuntimeTool>()
          .toList();

      expect(tools, hasLength(2));
      expect(tools.where((tool) => tool.running), isEmpty);
      expect(tools.map((tool) => tool.output).toList(), [
        '/Users/dev/project',
        'README.md',
      ]);
    });

    test('vLLM display overlay completes all matching inline tool rows', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      for (var i = 0; i < 10; i += 1) {
        final input = jsonEncode({'cmd': 'command $i'});
        final completed = RuntimeTool(
          id: i < 3 ? 'display_vllm_tool_$i' : 'call-backend-$i',
          name: 'Bash',
          input: input,
          output: 'output $i',
          isError: false,
          running: false,
        );
        message.tools[completed.key] = completed;
        message.elements.add(ConversationElement.tool(RuntimeTool(
          id: 'display_vllm_tool_$i',
          name: 'Bash',
          input: input,
          output: '',
          isError: false,
          running: true,
        )));
      }

      final tools = message.displayElements
          .where((element) => element.kind == ConversationElementKind.tool)
          .map((element) => element.tool)
          .whereType<RuntimeTool>()
          .toList();

      expect(tools, hasLength(10));
      expect(tools.where((tool) => tool.running), isEmpty);
      expect(tools.map((tool) => tool.output).toList(), [
        for (var i = 0; i < 10; i += 1) 'output $i',
      ]);
    });

    test('normalizes vLLM chat-completion chunk content to text event', () {
      final event = RuntimeEvent.fromSseFrame(
        'data: ${jsonEncode({
              'id': 'chatcmpl-1',
              'object': 'chat.completion.chunk',
              'choices': [
                {
                  'index': 0,
                  'delta': {
                    'role': 'assistant',
                    'content': '## Heading\n\n- one\n- two',
                  },
                  'finish_reason': null,
                },
              ],
            })}',
      );

      expect(event.type, 'text');
      expect(event.text, '## Heading\n\n- one\n- two');
    });

    test('normalizes vLLM chat-completion finish chunk to done event', () {
      final event = RuntimeEvent.fromSseFrame(
        'data: ${jsonEncode({
              'id': 'chatcmpl-1',
              'object': 'chat.completion.chunk',
              'choices': [
                {
                  'index': 0,
                  'delta': {},
                  'finish_reason': 'stop',
                },
              ],
            })}',
      );

      expect(event.type, 'done');
      expect(event.finishReason, 'stop');
    });

    test('detects vLLM provider routes for refresh guards', () {
      expect(
        const ChatModelRoute(providerId: 'vllm').isVllmProviderRoute,
        isTrue,
      );
      expect(
        const ChatModelRoute(providerLabel: 'Local vLLM').isVllmProviderRoute,
        isTrue,
      );
      expect(
        const ChatModelRoute(providerId: 'openai').isVllmProviderRoute,
        isFalse,
      );
    });

    test('timestamps runtime tool events from event created time', () {
      final eventAt = DateTime.parse('2026-07-18T12:00:04Z');

      final event = RuntimeEvent.fromJson({
        'type': 'tool',
        'created_at': eventAt.toIso8601String(),
        'tool': {
          'name': 'Bash',
          'input': 'pwd',
          'running': true,
        },
      });

      expect(event.createdAt, eventAt);
      expect(event.tool?.createdAt, eventAt);
    });

    test('hydrates assistant activity createdAt from earliest child activity',
        () {
      final userAt = DateTime.parse('2026-07-18T12:00:01Z');
      final activityAt = DateTime.parse('2026-07-18T12:00:02Z');
      final finalAt = DateTime.parse('2026-07-18T12:00:03Z');

      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'messages': [
          {
            'role': 'assistant',
            'text': 'final answer',
            'createdAt': finalAt.toIso8601String(),
          },
          {
            'role': 'user',
            'text': 'question',
            'created_at': userAt.toIso8601String(),
          },
          {
            'role': 'assistant',
            'text': '',
            'elements': [
              {
                'kind': 'tool',
                'tool': {
                  'name': 'Bash',
                  'input': 'pwd',
                  'running': false,
                  'created_at': activityAt.toIso8601String(),
                },
              },
            ],
          },
        ],
      }).toChatConversation();

      expect(conversation.messages.map((message) => message.text).toList(), [
        'question',
        'final answer',
      ]);
      final assistant = conversation.messages[1];
      expect(assistant.startedAt, activityAt);
      expect(assistant.elements.single.startedAt, activityAt);
      expect(assistant.tools.values.single.name, 'Bash');
    });

    test('orders messages chronologically when seq is unavailable', () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'messages': [
          {
            'role': 'assistant',
            'text': 'answer',
            'createdAt': '2026-07-18T12:00:03Z',
          },
          {
            'role': 'assistant',
            'text': '',
            'timestamp': '2026-07-18T12:00:02Z',
            'elements': [
              {
                'kind': 'tool',
                'timestamp': '2026-07-18T12:00:02Z',
                'tool': {'name': 'Bash', 'input': 'pwd', 'running': true},
              },
            ],
          },
          {
            'role': 'user',
            'text': 'question',
            'created_at': '2026-07-18T12:00:01Z',
          },
        ],
      }).toChatConversation();

      expect(conversation.messages.map((message) => message.text).toList(), [
        'question',
        'answer',
      ]);
      expect(conversation.messages[1].tools.values.single.name, 'Bash');
    });

    test('deduplicates reconnected assistant text mirrored in elements', () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'messages': [
          {
            'role': 'user',
            'text': 'question',
            'seq': 1,
            'created_at': '2026-07-18T12:00:01Z',
          },
          {
            'role': 'assistant',
            'text': 'answer line 1\nanswer line 2',
            'seq': 2,
            'created_at': '2026-07-18T12:00:02Z',
            'elements': [
              {
                'kind': 'text',
                'text': 'answer line 1',
                'created_at': '2026-07-18T12:00:02Z',
              },
              {
                'kind': 'text',
                'text': 'answer line 2',
                'created_at': '2026-07-18T12:00:02.001Z',
              },
            ],
          },
        ],
      }).toChatConversation();

      final assistant = conversation.messages.last;
      expect(assistant.text, 'answer line 1\nanswer line 2');
      expect(
        assistant.displayElements
            .where((element) => element.kind == ConversationElementKind.text)
            .map((element) => element.text)
            .toList(),
        ['answer line 1answer line 2'],
      );
    });

    test('does not coalesce separate assistant answers after reconnect', () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'messages': [
          {
            'role': 'user',
            'text': 'question',
            'seq': 1,
            'created_at': '2026-07-18T12:00:01Z',
          },
          {
            'role': 'assistant',
            'text': '',
            'seq': 2,
            'created_at': '2026-07-18T12:00:02Z',
            'elements': [
              {
                'kind': 'tool',
                'tool': {'name': 'Bash', 'input': 'pwd', 'running': false},
              },
            ],
          },
          {
            'role': 'assistant',
            'text': 'first answer',
            'seq': 3,
            'created_at': '2026-07-18T12:00:03Z',
          },
          {
            'role': 'assistant',
            'text': 'second answer',
            'seq': 4,
            'created_at': '2026-07-18T12:00:04Z',
          },
        ],
      }).toChatConversation();

      expect(conversation.messages.map((message) => message.text).toList(), [
        'question',
        'first answer',
        'second answer',
      ]);
      expect(conversation.messages[1].tools.values.single.name, 'Bash');
    });

    test(
        'running display state merges active turn into persisted assistant row',
        () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-display-merge-active',
        'status': 'running',
        'running': true,
        'messages': [
          {
            'id': 'msg-user-1',
            'role': 'user',
            'text': 'Explain duplicate display bugs',
            'seq': 1,
            'createdAt': '2026-07-28T01:00:00Z',
          },
          {
            'id': 'msg-assistant-1',
            'role': 'assistant',
            'text': 'The issue starts when history and live state overlap.',
            'seq': 2,
            'createdAt': '2026-07-28T01:00:01Z',
          },
        ],
        'activeTurn': {
          'id': 'msg-assistant-1',
          'role': 'assistant',
          'text':
              'The issue starts when history and live state overlap. Use one row.',
          'seq': 2,
          'closed': false,
          'createdAt': '2026-07-28T01:00:01Z',
        },
      });

      final conversation = state.toChatConversation(title: 'Chat history');

      expect(conversation.messages.map((message) => message.text).toList(), [
        'Explain duplicate display bugs',
        'The issue starts when history and live state overlap. Use one row.',
      ]);
      expect(
          conversation.messages.where(
            (message) => message.role == MessageRole.assistant,
          ),
          hasLength(1));
      expect(conversation.activeAssistant, same(conversation.messages.last));
      expect(conversation.activeAssistant!.turnDone, isFalse);
    });

    test(
        'running display state keeps id-less event-seq active turn after latest user prompt',
        () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-display-event-seq',
        'status': 'running',
        'running': true,
        'messages': [
          {
            'id': 'msg-user-1',
            'role': 'user',
            'text': 'old prompt',
            'seq': 1,
            'createdAt': '2026-07-28T01:00:00Z',
          },
          {
            'id': 'msg-assistant-old',
            'role': 'assistant',
            'text': 'old answer with same seq as event',
            'seq': 2,
            'createdAt': '2026-07-28T01:00:01Z',
            'tools': [
              {
                'id': 'old-tool',
                'name': 'Bash',
                'input': 'pwd',
                'output': '/tmp/project',
                'running': false,
              }
            ],
          },
          {
            'id': 'msg-user-2',
            'role': 'user',
            'text': 'new prompt',
            'seq': 3,
            'createdAt': '2026-07-28T01:00:02Z',
          },
        ],
        'activeTurn': {
          // Backends can report an event seq here instead of a persisted
          // assistant message seq. It collides with the old assistant row but
          // belongs after the latest user prompt.
          'text': 'new answer streaming now',
          'seq': 2,
          'closed': false,
          'createdAt': '2026-07-28T01:00:03Z',
        },
      });

      final conversation = state.toChatConversation(title: 'Chat history');

      expect(conversation.messages.map((message) => message.text).toList(), [
        'old prompt',
        'old answer with same seq as event',
        'new prompt',
        'new answer streaming now',
      ]);
      expect(conversation.messages[1].id, 'msg-assistant-old');
      expect(conversation.messages[1].turnDone, isTrue);
      expect(conversation.activeAssistant, same(conversation.messages.last));
      expect(conversation.activeAssistant!.seq, 0);
      expect(conversation.activeAssistant!.turnDone, isFalse);
    });

    test(
        'closed display active turn does not create duplicate completed assistant row',
        () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-display-closed-active',
        'status': 'ready',
        'running': false,
        'messages': [
          {
            'id': 'msg-user-1',
            'role': 'user',
            'text': 'Summarize display state',
            'seq': 1,
            'createdAt': '2026-07-28T01:00:00Z',
          },
          {
            'id': 'msg-assistant-1',
            'role': 'assistant',
            'text': 'Display state should hydrate one assistant message.',
            'seq': 2,
            'createdAt': '2026-07-28T01:00:01Z',
          },
        ],
        'activeTurn': {
          'id': 'msg-assistant-1',
          'text': 'Display state should hydrate one assistant message.',
          'seq': 2,
          'closed': true,
          'createdAt': '2026-07-28T01:00:01Z',
        },
      });

      final conversation = state.toChatConversation(title: 'Chat history');

      expect(conversation.busy, isFalse);
      expect(conversation.activeAssistant, isNull);
      expect(conversation.messages.map((message) => message.text).toList(), [
        'Summarize display state',
        'Display state should hydrate one assistant message.',
      ]);
      expect(
          conversation.messages.where(
            (message) => message.role == MessageRole.assistant,
          ),
          hasLength(1));
    });

    test('completed display state clears stale running vLLM tool effects', () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-vllm-done',
        'status': 'ready',
        'running': false,
        'modelRoute': {'providerId': 'vllm'},
        'messages': [
          {
            'role': 'user',
            'text': 'run pwd',
            'created_at': '2026-07-18T12:00:01Z',
          },
          {
            'role': 'assistant',
            'text': 'Done.',
            'created_at': '2026-07-18T12:00:02Z',
            'conversation_display_mode': 'vllm',
            'elements': [
              {
                'kind': 'tool',
                'created_at': '2026-07-18T12:00:02Z',
                'tool': {
                  'name': 'Bash',
                  'input': jsonEncode({'command': 'pwd'}),
                  'running': true,
                },
              },
            ],
          },
        ],
        'activeTurn': {
          'closed': true,
          'status': 'ready',
          'text': 'Done.',
          'tools': [
            {
              'name': 'Bash',
              'input': jsonEncode({'command': 'pwd'}),
              'output': '/workspace',
              'running': true,
            },
          ],
        },
      });

      final conversation = state.toChatConversation(title: 'vLLM done');
      final assistant = conversation.messages.last;

      expect(conversation.busy, isFalse);
      expect(conversation.activeAssistant, isNull);
      expect(assistant.turnDone, isTrue);
      expect(assistant.activity, isEmpty);
      expect(assistant.tools.values, isNotEmpty);
      expect(assistant.tools.values.any((tool) => tool.running), isFalse);
      expect(
        assistant.elements
            .where((element) => element.kind == ConversationElementKind.tool)
            .map((element) => element.tool?.running),
        everyElement(isFalse),
      );
    });

    test(
        'reopening background running chat reuses latest assistant for status-only active turn',
        () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-1',
        'status': 'running',
        'running': true,
        'messages': [
          {
            'role': 'user',
            'text': 'Write code',
            'seq': 1,
            'created_at': '2026-07-18T12:00:01Z',
          },
          {
            'role': 'assistant',
            'text': 'I am working on it.',
            'seq': 2,
            'created_at': '2026-07-18T12:00:02Z',
          },
        ],
        'activeTurn': {
          // Some vLLM/materialized-view payloads expose only an event seq and
          // activity while the persisted assistant row has the message seq.
          'seq': 99,
          'status': 'streaming',
          'closed': false,
        },
      });

      final conversation = state.toChatConversation();

      expect(conversation.messages, hasLength(2));
      final assistant = conversation.messages.last;
      expect(assistant.role, MessageRole.assistant);
      expect(assistant.text, 'I am working on it.');
      expect(assistant.activity, 'streaming');
      expect(assistant.turnDone, isFalse);
      expect(conversation.activeAssistant, same(assistant));
    });

    test(
        'refresh merge does not duplicate active aggregate transcript already in elements',
        () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-refresh-dup',
        'status': 'running',
        'running': true,
        'messages': [
          {
            'role': 'user',
            'text': 'Implement the change',
            'seq': 1,
            'created_at': '2026-07-18T12:00:01Z',
          },
          {
            'role': 'assistant',
            'seq': 2,
            'created_at': '2026-07-18T12:00:02Z',
            'elements': [
              {
                'kind': 'text',
                'text': 'Working for 2m 10s...',
                'created_at': '2026-07-18T12:00:02Z',
              },
              {
                'kind': 'tool',
                'created_at': '2026-07-18T12:00:03Z',
                'tool': {
                  'id': 'call-1',
                  'name': 'Bash',
                  'input': jsonEncode({'command': 'dart test'}),
                  'output': 'All tests passed',
                  'running': false,
                },
              },
              {
                'kind': 'text',
                'text': 'I updated the runtime chat display.',
                'created_at': '2026-07-18T12:00:04Z',
              },
            ],
          },
        ],
        'activeTurn': {
          // The refreshed backend active-turn projection can contain an
          // aggregate text bucket for the same ordered transcript that is
          // already persisted above as elements. It should reopen/enrich the
          // existing row, not append the aggregate text again.
          'seq': 2,
          'closed': false,
          'status': 'streaming',
          'text': 'Working for 2m 10s...\nI updated the runtime chat display.',
          'tools': [
            {
              'id': 'call-1',
              'name': 'Bash',
              'input': jsonEncode({'command': 'dart test'}),
              'output': 'All tests passed',
              'running': false,
            },
          ],
        },
      });

      final conversation = state.toChatConversation();
      final assistant = conversation.messages.last;
      final textElements = assistant.displayElements
          .where((element) => element.kind == ConversationElementKind.text)
          .map((element) => element.text)
          .toList();
      final toolElements = assistant.displayElements
          .where((element) => element.kind == ConversationElementKind.tool)
          .toList();

      expect(conversation.messages, hasLength(2));
      expect(textElements, [
        'Working for 2m 10s...',
        'I updated the runtime chat display.',
      ]);
      expect(toolElements, hasLength(1));
      expect(assistant.activity, 'streaming');
      expect(assistant.turnDone, isFalse);
      expect(conversation.activeAssistant, same(assistant));
    });

    test(
        'status-only active turn does not bind to older assistant below newer user prompt',
        () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-1',
        'status': 'running',
        'running': true,
        'messages': [
          {
            'role': 'user',
            'text': 'first prompt',
            'seq': 1,
            'created_at': '2026-07-18T12:00:01Z',
          },
          {
            'role': 'assistant',
            'text': 'first answer',
            'seq': 2,
            'created_at': '2026-07-18T12:00:02Z',
          },
          {
            'role': 'user',
            'text': 'second prompt',
            'seq': 3,
            'created_at': '2026-07-18T12:00:03Z',
          },
        ],
        'activeTurn': {
          'seq': 2,
          'status': 'streaming',
          'closed': false,
          'created_at': '2026-07-18T12:00:04Z',
        },
      });

      final conversation = state.toChatConversation();

      expect(conversation.messages, hasLength(4));
      expect(conversation.messages[1].text, 'first answer');
      expect(conversation.messages[1].turnDone, isTrue);
      expect(conversation.messages[3].activity, 'streaming');
      expect(conversation.activeAssistant, same(conversation.messages[3]));
    });

    test('bounded live preview stays compacted after final restore for display',
        () {
      final message = ChatMessage.assistant('', turnDone: false);
      final longText =
          List.generate(60000, (index) => 'line-$index').join('\n');

      message.appendLiveTextPreviewBounded(longText);

      expect(message.text, longText);
      expect(message.liveTextPreviewCompacted, isTrue);
      expect(message.displayElements.single.text.length,
          lessThan(kChatLiveTextPreviewMaxChars + 240));
      expect(
          message.displayElements.single.text, contains('Large live output'));

      message.restoreFullTextAfterLivePreviewCompaction(
        boundedForDisplay: true,
      );

      expect(message.text, longText);
      expect(message.liveTextPreviewCompacted, isTrue);
      expect(message.displayElements.single.text.length,
          lessThan(kChatCompletedTextPreviewMaxChars + 240));
      expect(
        message.displayElements.single.text,
        contains('Large final response'),
      );
      expect(message.copyText, longText);
    });

    test('compacted live preview appends raw chunks without render churn', () {
      final message = ChatMessage.assistant('', turnDone: false);
      final longText =
          List.generate(60000, (index) => 'line-$index').join('\n');

      message.appendLiveTextPreviewBounded(longText);
      final compactedRevision = message.renderRevision;
      final compactedDisplay = message.displayElements.single.text;

      message.appendLiveTextPreviewBounded('small streamed chunk');

      expect(
          message.textLength, longText.length + 'small streamed chunk'.length);
      expect(message.text, '${longText}small streamed chunk');
      expect(message.renderRevision, compactedRevision);
      expect(message.displayElements.single.text, compactedDisplay);
    });

    test('full live preview restore is still available for history paths', () {
      final message = ChatMessage.assistant('', turnDone: false);
      final longText =
          List.generate(30000, (index) => 'line-$index').join('\n');

      message.appendLiveTextPreviewBounded(longText);
      expect(message.liveTextPreviewCompacted, isTrue);

      message.restoreFullTextAfterLivePreviewCompaction();

      expect(message.liveTextPreviewCompacted, isFalse);
      expect(message.displayElements.single.text, longText);
    });

    test('large final response compact helper preserves tail and copy guidance',
        () {
      final text = List.generate(50000, (index) => 'row-$index').join('\n');

      final compacted = compactChatTextForDisplay(
        text,
        maxChars: 12000,
        label: 'final response',
      );

      expect(compacted.length, lessThan(12240));
      expect(compacted, startsWith('[Large final response compacted:'));
      expect(compacted, contains('Use Copy response for the full text.'));
      expect(compacted, contains('row-49999'));
      expect(compacted, isNot(contains('row-0\n')));
    });

    test(
        'vLLM high-context 100-turn loop keeps display bounded and governor adaptive',
        () {
      const maxContextWindow = 262000;
      final chat = ChatConversation(
        id: 'vllm-heavy-context-loop',
        title: 'vLLM heavy context loop',
        modelRoute: const ChatModelRoute(
          providerId: 'vllm',
          providerLabel: 'vLLM',
          model: 'qwen2.5-coder-262k',
        ),
        context: RuntimeContext(used: 0, max: maxContextWindow),
      )..busy = true;
      const turnCount = 100;
      const promptCharsPerTurn = 1600;
      const outputCharsPerTurn = 3000;
      final promptChunk = 'P' * promptCharsPerTurn;
      final outputChunk = 'O' * outputCharsPerTurn;

      for (var turn = 0; turn < turnCount; turn += 1) {
        chat.messages.add(ChatMessage.user(
          'turn-$turn high-context prompt $promptChunk',
          startedAt: DateTime.utc(2026, 1, 1, 0, 0, turn),
        ));
        final assistant = ChatMessage.assistant(
          '',
          turnDone: false,
          startedAt: DateTime.utc(2026, 1, 1, 0, 0, turn + 1),
          conversationDisplayMode: ConversationDisplayMode.vllm,
        );
        chat.messages.add(assistant);
        chat.activeAssistant = assistant;

        for (var chunk = 0; chunk < 2; chunk += 1) {
          assistant.appendLiveTextPreviewBounded(
            'turn-$turn chunk-$chunk $outputChunk\n',
          );
        }
        assistant.restoreFullTextAfterLivePreviewCompaction(
          boundedForDisplay: true,
        );
        assistant.markTurnDone(DateTime.utc(2026, 1, 1, 0, 1, turn));
      }

      final latest = chat.activeAssistant!;
      final latestDisplayText = latest.displayElements
          .where((element) => element.kind == ConversationElementKind.text)
          .map((element) => element.text)
          .join('\n');
      expect(chat.messages, hasLength(turnCount * 2));
      expect(latest.text.length, greaterThan(outputCharsPerTurn * 2));
      expect(latest.copyText, latest.text.trim());
      expect(latest.liveTextPreviewCompacted, isFalse);
      expect(latestDisplayText, latest.text.trim());

      final hugeStreamingAssistant = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      chat.messages.add(ChatMessage.user('final huge vLLM request'));
      chat.messages.add(hugeStreamingAssistant);
      chat.activeAssistant = hugeStreamingAssistant;
      final hugeOutput = List.generate(
        262000,
        (index) => 'vllm-token-$index',
      ).join(' ');
      for (var offset = 0; offset < hugeOutput.length; offset += 4000) {
        final end = (offset + 4000).clamp(0, hugeOutput.length);
        hugeStreamingAssistant.appendLiveTextPreviewBounded(
          hugeOutput.substring(offset, end),
        );
      }
      expect(hugeStreamingAssistant.text, hugeOutput);
      expect(hugeStreamingAssistant.liveTextPreviewCompacted, isTrue);
      expect(
        hugeStreamingAssistant.displayElements.single.text.length,
        lessThan(kChatLiveTextPreviewMaxChars + 260),
      );

      hugeStreamingAssistant.restoreFullTextAfterLivePreviewCompaction(
        boundedForDisplay: true,
      );
      hugeStreamingAssistant.markTurnDone();
      expect(hugeStreamingAssistant.copyText, hugeOutput);
      expect(
        hugeStreamingAssistant.displayElements.single.text.length,
        lessThan(kChatCompletedTextPreviewMaxChars + 260),
      );
      expect(
        hugeStreamingAssistant.displayElements.single.text,
        contains('Large final response compacted'),
      );
      expect(
        hugeStreamingAssistant.displayElements.single.text,
        contains('vllm-token-261999'),
      );

      final snapshot = ChatPerformanceSnapshot.fromChat(
        chat,
        pendingStreamTextChars: kChatLiveTextPreviewMaxChars,
        hydratedConversationCount: 1,
        cachedSummaryCount: 1,
        visibleMessageCountEstimate: chat.messages.length,
        markdownBlockCountEstimate: chat.messages.length ~/ 2,
      );
      final decision = const ChatPerformanceGovernor().evaluate(
        snapshot,
        eventKind: ChatPerformanceEventKind.text,
        chatActive: true,
        userNearBottom: true,
      );

      expect(snapshot.messageCount, greaterThanOrEqualTo(202));
      expect(snapshot.totalRetainedTextChars, greaterThan(150000));
      expect(decision.conversationUpdateScope,
          ChatPerformanceConversationUpdateScope.activeTurn);
      expect(decision.notifyActiveTurn, isTrue);
      expect(decision.notifyActiveConversation, isFalse);
      expect(decision.streamFlushDelay.inMilliseconds, greaterThan(80));
      expect(decision.scrollAction, ChatPerformanceScrollAction.coalesce);
      expect(decision.policy.deferLatestAssistantRichContent, isTrue);
    });
  });
}

void _chatLivePreviewPerformanceTests() {
  group('chat live preview performance', () {
    test('compacted live preview keeps raw text but skips small render updates',
        () {
      final message = ChatMessage.assistant('', turnDone: false);
      message.appendLiveTextPreviewBounded(
        'a' * (kChatLiveTextPreviewMaxChars + 1),
      );

      expect(message.liveTextPreviewCompacted, isTrue);
      expect(message.text.length, kChatLiveTextPreviewMaxChars + 1);
      final revisionAfterCompaction = message.renderRevision;
      final visibleAfterCompaction = message.displayElements.single.text;

      message.appendLiveTextPreviewBounded('small streamed chunk');

      expect(message.text.endsWith('small streamed chunk'), isTrue);
      expect(message.renderRevision, revisionAfterCompaction);
      expect(message.displayElements.single.text, visibleAfterCompaction);
    });

    test('compacted live preview refreshes after enough new text or force', () {
      final message = ChatMessage.assistant('', turnDone: false);
      message.appendLiveTextPreviewBounded(
        'a' * (kChatLiveTextPreviewMaxChars + 1),
      );
      final revisionAfterCompaction = message.renderRevision;

      message.appendLiveTextPreviewBounded(
        'b' * kChatLiveTextPreviewRefreshChars,
      );

      expect(message.renderRevision, greaterThan(revisionAfterCompaction));
      expect(message.displayElements.single.text, contains('bbbb'));

      final revisionAfterRefresh = message.renderRevision;
      message.appendLiveTextPreviewBounded('tail', forcePreviewRefresh: true);

      expect(message.renderRevision, greaterThan(revisionAfterRefresh));
      expect(message.displayElements.single.text, contains('tail'));
    });
  });
}

void _queuedInputDisplayTests() {
  group('queued input display text', () {
    test('shows typed request for attached AutoByTaste workflow turn', () {
      final queued = QueuedChatInput(
        id: 1,
        input:
            '/AutoByTaste run brainstorming "Build a recipe app"\n\nAttached files:\n- uploaded image "mock.png": /tmp/mock.png',
        displayText: 'AutoByTaste: "Build a recipe app"',
        attachments: [
          ChatAttachment(
            path: '/tmp/mock.png',
            name: 'mock.png',
            isImage: true,
          ),
        ],
      );

      expect(visibleQueuedInputText(queued), 'Build a recipe app');
    });

    test('keeps raw slash AutoByTaste workflow prompt compact', () {
      final queued = QueuedChatInput(
        id: 1,
        input: '/AutoByTaste run brainstorming "Build a recipe app"',
        displayText: '',
        attachments: const [],
      );

      expect(visibleQueuedInputText(queued), autoByTasteWorkflowDisplayLabel);
    });

    test('compacts loaded background workflow slash prompts', () {
      expect(
        ProjectChatMessage(
          role: 'user',
          text: '/AutoByTaste run brainstorming "Build a recipe app"',
        ).toChatMessage().text,
        autoByTasteWorkflowDisplayLabel,
      );
      expect(
        ProjectChatMessage(
          role: 'user',
          text: '/gsd new auto=true "Build a product"',
        ).toChatMessage().text,
        gsdWorkflowDisplayLabel,
      );
      expect(
        ProjectChatMessage(
          role: 'user',
          text: '/automation continue',
        ).toChatMessage().text,
        automationWorkflowDisplayLabel,
      );
    });

    test('hydrates project conversations without leaking workflow prompts', () {
      final conversation = ProjectChatConversation(
        chatId: 'chat-1',
        title: 'chat-1',
        messages: [
          ProjectChatMessage(
            role: 'user',
            text: '/gsd new auto=true "Build a product"',
            seq: 1,
          ),
          ProjectChatMessage(role: 'assistant', text: 'Started GSD', seq: 2),
        ],
      ).toChatConversation();

      expect(conversation.messages.first.text, gsdWorkflowDisplayLabel);
      expect(conversation.resolvedTitle, gsdWorkflowDisplayLabel);
      expect(conversation.preview, 'Started GSD');
    });
  });
}

void _turnWorkSummaryTests() {
  group('turn work summaries', () {
    test('returns one summary for each loaded assistant workforce turn', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat');
      chat.messages.addAll([
        ChatMessage.user('first prompt'),
        ChatMessage.assistant(
          'first answer',
          startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
        )
          ..completedAt = DateTime.parse('2026-07-15T00:00:08Z')
          ..workforce = _testWorkforce('team-a', 'agent-a', 'completed'),
        ChatMessage.user('second prompt'),
        ChatMessage.assistant(
          'second answer',
          startedAt: DateTime.parse('2026-07-15T00:01:00Z'),
        )
          ..completedAt = DateTime.parse('2026-07-15T00:01:12Z')
          ..workforce = _testWorkforce('team-b', 'agent-b', 'completed'),
      ]);

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(2));
      expect(summaries.map((summary) => summary.message.text).toList(), [
        'first answer',
        'second answer',
      ]);
      expect(summaries.map((summary) => summary.workforce.teamIds).toList(), [
        ['team-a'],
        ['team-b'],
      ]);
      expect(summaries.map((summary) => summary.completed).toList(), [
        isTrue,
        isTrue,
      ]);
    });

    test('includes active assistant work without dropping completed turns', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat');
      final active = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:02:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('first prompt'),
        ChatMessage.assistant(
          'first answer',
          startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
        )
          ..completedAt = DateTime.parse('2026-07-15T00:00:08Z')
          ..workforce = _testWorkforce('team-a', 'agent-a', 'completed'),
        ChatMessage.user('second prompt'),
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(2));
      expect(summaries.first.workforce.teamIds, ['team-active']);
      expect(summaries.first.completed, isFalse);
      expect(summaries.last.workforce.teamIds, ['team-a']);
      expect(summaries.last.completed, isTrue);
    });

    test(
        'dedupes duplicate completed assistant messages when vLLM finalizes a tool turn',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final streamed = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )
        ..workforce = _testWorkforce('team-a', 'agent-a', 'running')
        ..upsertTool(RuntimeTool(
          id: 'tool-1',
          name: 'bash',
          input: jsonEncode({'command': 'echo ok'}),
          output: 'ok',
          isError: false,
          running: false,
        ));
      streamed.appendText('final answer');
      final finalizedProjection = ChatMessage.assistant(
        'final answer',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )
        ..completedAt = DateTime.parse('2026-07-15T00:00:08Z')
        ..workforce = _testWorkforce('team-a', 'agent-a', 'completed');
      chat.messages.addAll([
        ChatMessage.user('prompt'),
        streamed,
        finalizedProjection,
      ]);
      chat.activeAssistant = streamed;

      markConversationRuntimeIdle(
        chat,
        status: 'ready',
      );

      final assistants = chat.messages
          .where((message) => message.role == MessageRole.assistant)
          .toList();
      expect(assistants, hasLength(1));
      expect(assistants.single.text, 'final answer');
      expect(assistants.single.turnDone, isTrue);
      expect(assistants.single.tools, hasLength(1));
      expect(turnWorkSummariesForChat(chat), hasLength(1));
      expect(chat.activeAssistant, isNull);
    });

    test('drops loaded worked status assistant rows from hydrated chat body',
        () {
      final conversation = ProjectChatConversation(
        chatId: 'chat-1',
        title: 'Chat',
        messages: [
          ProjectChatMessage(role: 'user', text: 'tab compact'),
          ProjectChatMessage(
            role: 'assistant',
            text: 'worked for tab compact and one assistant message',
          ),
          ProjectChatMessage(
            role: 'assistant',
            text: 'Final answer still streaming or persisted.',
          ),
        ],
      ).toChatConversation();

      expect(conversation.messages.map((message) => message.text).toList(), [
        'tab compact',
        'Final answer still streaming or persisted.',
      ]);
    });

    test('does not replay worked status as a redundant assistant answer', () {
      final user = ChatMessage.user('tab compact');
      final workedOnly = ChatMessage.assistant(
        '',
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )..setActivity('worked for tab compact and one assistant message');

      final turns = completedHistoryTurnsForMessages([user, workedOnly]);

      expect(turns, hasLength(1));
      expect(turns.single.workedItems, hasLength(1));
      expect(turns.single.assistantMessages, isEmpty);
    });

    test('treats worked-for text before final answer as compact work', () {
      final user = ChatMessage.user('tab compact');
      final workedText = ChatMessage.assistant(
        'Worked for 12s on tab compact and one assistant message',
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      );
      final finalAnswer = ChatMessage.assistant(
        'Done — compacted the tab to one assistant message.',
        startedAt: DateTime.parse('2026-07-15T00:00:03Z'),
      );

      final turns = completedHistoryTurnsForMessages([
        user,
        workedText,
        finalAnswer,
      ]);

      expect(chatMessageHasCompletedHistoryWork(workedText), isTrue);
      expect(turns, hasLength(1));
      expect(turns.single.workedMessages, [same(workedText)]);
      expect(turns.single.assistantMessages, [same(finalAnswer)]);
    });

    test('keeps final answer when assistant row also has worked activity', () {
      final user = ChatMessage.user('tab compact');
      final finalWithWork = ChatMessage.assistant(
        'Done — compacted the tab to one assistant message.',
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )..setActivity('worked for tab compact and one assistant message');

      final turns = completedHistoryTurnsForMessages([user, finalWithWork]);

      expect(turns, hasLength(1));
      expect(turns.single.workedItems, hasLength(1));
      expect(turns.single.assistantMessages, [same(finalWithWork)]);
    });

    test('dedupes active assistant work against same persisted backend turn',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat');
      final persisted = ChatMessage.assistant(
        'working',
        id: 'msg-assistant-1',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )..workforce = _testWorkforce('team-a', 'agent-a', 'running');
      final active = ChatMessage.assistant(
        'working with more detail',
        id: 'msg-assistant-1',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )..workforce = _testWorkforce('team-a', 'agent-a', 'running');
      chat.messages.addAll([
        ChatMessage.user('background prompt'),
        persisted,
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(1));
      expect(summaries.single.active, isTrue);
      expect(summaries.single.message, same(active));
      expect(summaries.single.workforce.teamIds, ['team-a']);
    });

    test(
        'reconcile removes duplicate running assistant from refreshed background projection',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final liveActive = ChatMessage.assistant(
        'streaming answer with more detail',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..workforce = _testWorkforce('team-a', 'agent-a', 'running');
      existing.messages.addAll([
        ChatMessage.user('background prompt'),
        liveActive,
      ]);
      existing.activeAssistant = liveActive;

      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final projectedActive = ChatMessage.assistant(
        'streaming answer',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )
        ..seq = 2
        ..workforce = _testWorkforce('team-a', 'agent-a', 'running');
      refreshed.messages.addAll([
        ChatMessage.user('background prompt')..seq = 1,
        projectedActive,
      ]);
      refreshed.activeAssistant = projectedActive;

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      final assistants = existing.messages
          .where((message) => message.role == MessageRole.assistant)
          .toList();
      expect(assistants, hasLength(1));
      expect(assistants.single, same(existing.activeAssistant));
      expect(assistants.single, same(liveActive));
      expect(assistants.single.text, 'streaming answer with more detail');
      expect(assistants.single.seq, 2);
      expect(turnWorkSummariesForChat(existing), hasLength(1));
    });

    test(
        'reconcile removes duplicate empty running assistant status block after reconnect',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final liveActive = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      );
      existing.messages.addAll([
        ChatMessage.user('background prompt'),
        liveActive,
      ]);
      existing.activeAssistant = liveActive;

      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final projectedActive = ChatMessage.assistant(
        '',
        id: 'msg-assistant-1',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      );
      refreshed.messages.addAll([
        ChatMessage.user('background prompt')..seq = 1,
        projectedActive,
      ]);
      refreshed.activeAssistant = projectedActive;

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      final assistants = existing.messages
          .where((message) => message.role == MessageRole.assistant)
          .toList();
      expect(assistants, hasLength(1));
      expect(assistants.single, same(existing.activeAssistant));
      expect(assistants.single, same(liveActive));
      expect(assistants.single.id, 'msg-assistant-1');
      expect(assistants.single.seq, 2);
      expect(assistants.single.turnDone, isFalse);
    });

    test(
        'reconcile removes duplicate running assistant when refreshed projection has only status activity',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final liveActive = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      );
      existing.messages.addAll([
        ChatMessage.user('background prompt'),
        liveActive,
      ]);
      existing.activeAssistant = liveActive;

      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final projectedActive = ChatMessage.assistant(
        '',
        id: 'msg-assistant-1',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )..setActivity('running');
      refreshed.messages.addAll([
        ChatMessage.user('background prompt')..seq = 1,
        projectedActive,
      ]);
      refreshed.activeAssistant = projectedActive;

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      final assistants = existing.messages
          .where((message) => message.role == MessageRole.assistant)
          .toList();
      expect(assistants, hasLength(1));
      expect(assistants.single, same(existing.activeAssistant));
      expect(assistants.single, same(liveActive));
      expect(assistants.single.activity, isEmpty);
      expect(assistants.single.id, anyOf('', 'msg-assistant-1'));
      expect(assistants.single.seq, anyOf(0, 2));
    });

    test(
        'reconcile dedupes status-only running assistants with event seq mismatch',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final liveActive = ChatMessage.assistant(
        '',
        seq: 42,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..setActivity('streaming');
      existing.messages.addAll([
        ChatMessage.user('background prompt')..seq = 1,
        liveActive,
      ]);
      existing.activeAssistant = liveActive;

      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final projectedActive = ChatMessage.assistant(
        '',
        seq: 99,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )..setActivity('running');
      refreshed.messages.addAll([
        ChatMessage.user('background prompt')..seq = 1,
        projectedActive,
      ]);
      refreshed.activeAssistant = projectedActive;

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      final assistants = existing.messages
          .where((message) => message.role == MessageRole.assistant)
          .toList();
      expect(assistants, hasLength(1));
      expect(assistants.single, same(existing.activeAssistant));
      expect(assistants.single, same(liveActive));
      expect(assistants.single.seq, anyOf(42, 99));
      expect(assistants.single.turnDone, isFalse);
      expect(
        turnWorkSummariesForChat(existing)
            .where((summary) => summary.active)
            .toList(),
        isEmpty,
      );
    });

    test(
        'reconcile dedupes tool-only running assistants for same background turn',
        () {
      final tool = RuntimeTool(
        id: 'tool-running',
        name: 'bash',
        input: jsonEncode({'command': 'sleep 30'}),
        output: '',
        isError: false,
        running: true,
      );
      final existing = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final liveActive = ChatMessage.assistant(
        '',
        seq: 42,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..upsertTool(tool);
      existing.messages.addAll([
        ChatMessage.user('background prompt')..seq = 1,
        liveActive,
      ]);
      existing.activeAssistant = liveActive;

      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..status = 'running';
      final projectedActive = ChatMessage.assistant(
        '',
        seq: 99,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )..upsertTool(tool);
      refreshed.messages.addAll([
        ChatMessage.user('background prompt')..seq = 1,
        projectedActive,
      ]);
      refreshed.activeAssistant = projectedActive;

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      final assistants = existing.messages
          .where((message) => message.role == MessageRole.assistant)
          .toList();
      expect(assistants, hasLength(1));
      expect(assistants.single, same(existing.activeAssistant));
      expect(assistants.single, same(liveActive));
      expect(assistants.single.tools.values, hasLength(1));
      expect(assistants.single.text, isEmpty);
      expect(assistants.single.reasoningText, isEmpty);
    });

    test(
        'keeps refreshed user prompt when it shares sequence with active assistant',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..hasMoreBefore = true
        ..totalBackendMessages = 4;
      final active = ChatMessage.assistant(
        'streaming response',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )..workforce = _testWorkforce('team-a', 'agent-a', 'running');
      existing.messages.addAll([
        ChatMessage.user('older prompt')..seq = 1,
        active,
      ]);
      existing.activeAssistant = active;

      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..hasMoreBefore = true
        ..totalBackendMessages = 5;
      refreshed.messages.addAll([
        ChatMessage.user('latest prompt')..seq = 2,
      ]);

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      expect(existing.messages.map((message) => message.text).toList(), [
        'older prompt',
        'latest prompt',
        'streaming response',
      ]);
      expect(existing.activeAssistant, same(active));
    });

    test(
        'dedupes active assistant work against refreshed projection without backend identity',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      final active = ChatMessage.assistant(
        'live streamed answer with more detail',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      final refreshedProjection = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('background prompt'),
        refreshedProjection,
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(1));
      expect(summaries.single.active, isTrue);
      expect(summaries.single.message, same(active));
      expect(summaries.single.workforce.teamIds, ['team-active']);
    });

    test(
        'keeps separate active and historical workforce turns with different workforce identity',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      final historical = ChatMessage.assistant(
        'previous answer',
        startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
      )
        ..completedAt = DateTime.parse('2026-07-15T00:00:08Z')
        ..workforce =
            _testWorkforce('team-history', 'agent-history', 'completed');
      final active = ChatMessage.assistant(
        'live answer',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:01:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('previous prompt'),
        historical,
        ChatMessage.user('active prompt'),
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(2));
      expect(summaries.first.message, same(active));
      expect(summaries.first.active, isTrue);
      expect(summaries.first.workforce.teamIds, ['team-active']);
      expect(summaries.last.message, same(historical));
      expect(summaries.last.active, isFalse);
      expect(summaries.last.workforce.teamIds, ['team-history']);
    });

    test(
        'dedupes active and message workforce summaries with conflicting backend ids when workforce identity matches',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      final messageBacked = ChatMessage.assistant(
        'projected backend answer',
        id: 'msg-other',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      final active = ChatMessage.assistant(
        'active backend answer',
        id: 'msg-active',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('prompt'),
        messageBacked,
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(1));
      expect(summaries.single.active, isTrue);
      expect(summaries.single.message, same(active));
    });

    test(
        'dedupes active and message workforce summaries with conflicting backend seq values when workforce identity matches',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      final messageBacked = ChatMessage.assistant(
        'projected sequenced answer',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      final active = ChatMessage.assistant(
        'active sequenced answer',
        seq: 4,
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('prompt'),
        messageBacked,
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(1));
      expect(summaries.single.active, isTrue);
      expect(summaries.single.message, same(active));
    });

    test(
        'review panel summaries omit the currently tracked workforce detail card',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      final active = ChatMessage.assistant(
        'live answer',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:00:05Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('active prompt'),
      ]);
      chat.activeAssistant = active;

      expect(turnWorkSummariesForChat(chat), hasLength(1));
      expect(turnWorkSummariesForReviewPanel(chat), isEmpty);
    });

    test(
        'review panel summaries keep previous turns while omitting current tracked workforce',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')..busy = true;
      final historical = ChatMessage.assistant(
        'previous answer',
        startedAt: DateTime.parse('2026-07-15T00:00:00Z'),
      )
        ..completedAt = DateTime.parse('2026-07-15T00:00:08Z')
        ..workforce =
            _testWorkforce('team-history', 'agent-history', 'completed');
      final active = ChatMessage.assistant(
        'live answer',
        turnDone: false,
        startedAt: DateTime.parse('2026-07-15T00:01:00Z'),
      )..workforce = _testWorkforce('team-active', 'agent-active', 'running');
      chat.messages.addAll([
        ChatMessage.user('previous prompt'),
        historical,
        ChatMessage.user('active prompt'),
      ]);
      chat.activeAssistant = active;

      final summaries = turnWorkSummariesForReviewPanel(chat);

      expect(summaries, hasLength(1));
      expect(summaries.single.message, same(historical));
      expect(summaries.single.workforce.teamIds, ['team-history']);
    });

    test('skips plain text-only assistant turns', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat');
      chat.messages.addAll([
        ChatMessage.user('first prompt'),
        ChatMessage.assistant('plain answer'),
        ChatMessage.user('second prompt'),
        ChatMessage.assistant('worked answer')
          ..workforce = _testWorkforce('team-b', 'agent-b', 'completed'),
      ]);

      final summaries = turnWorkSummariesForChat(chat);

      expect(summaries, hasLength(1));
      expect(summaries.single.message.text, 'worked answer');
      expect(summaries.single.workforce.teamIds, ['team-b']);
    });
  });
}

void _completedHistoryTurnTests() {
  group('completed history turns', () {
    test('groups a simple user assistant exchange into one turn', () {
      final messages = [
        ChatMessage.user('first prompt'),
        ChatMessage.assistant('first answer'),
      ];

      final turns = completedHistoryTurnsForMessages(messages);

      expect(turns, hasLength(1));
      expect(turns.single.userMessage?.text, 'first prompt');
      expect(
          turns.single.assistantMessages.map((m) => m.text), ['first answer']);
      expect(turns.single.workedItems, isEmpty);
      expect(turns.single.counts.label, 'Worked • completed');
    });

    test('keeps multiple assistant messages in one user-bounded turn', () {
      final messages = [
        ChatMessage.user('prompt'),
        ChatMessage.assistant('first answer'),
        ChatMessage.assistant('second answer'),
      ];

      final turns = completedHistoryTurnsForMessages(messages);

      expect(turns, hasLength(1));
      expect(turns.single.assistantMessages.map((m) => m.text), [
        'first answer',
        'second answer',
      ]);
    });

    test('creates one turn per user-message boundary', () {
      final messages = [
        ChatMessage.user('first prompt'),
        ChatMessage.assistant('first answer'),
        ChatMessage.user('second prompt'),
        ChatMessage.assistant('second answer'),
      ];

      final turns = completedHistoryTurnsForMessages(messages);

      expect(turns, hasLength(2));
      expect(turns[0].userMessage?.text, 'first prompt');
      expect(turns[0].assistantMessages.single.text, 'first answer');
      expect(turns[1].userMessage?.text, 'second prompt');
      expect(turns[1].assistantMessages.single.text, 'second answer');
    });

    test('loads project chat history JSON into canonical completed turns', () {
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
      final turns = completedHistoryTurnsForMessages(chat.messages);

      expect(chat.id, 'history-chat');
      expect(chat.messages.map((message) => message.text), [
        'first prompt',
        'first final answer',
        'second prompt',
        'second final answer',
      ]);
      expect(turns, hasLength(2));
      expect(turns[0].userMessage?.text, 'first prompt');
      expect(turns[0].assistantMessages.single.text, 'first final answer');
      expect(turns[0].workedItems.map((item) => item.title).join('\n'),
          contains('bash'));
      expect(turns[0].counts.label, 'Worked • 1 tool');
      expect(turns[1].userMessage?.text, 'second prompt');
      expect(turns[1].assistantMessages.single.text, 'second final answer');
      expect(turns[1].workedItems, isEmpty);
    });

    test('derives visible tool and agent worked items from assistant message',
        () {
      final tool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'echo ok'}),
        output: 'ok',
        isError: false,
        running: false,
      );
      final assistant = ChatMessage.assistant(
        'answer',
        startedAt: DateTime.parse('2026-07-15T00:00:02Z'),
      )
        ..tools['tool-1'] = tool
        ..workforce = _testWorkforce('team-a', 'agent-a', 'completed');
      final messages = [ChatMessage.user('prompt'), assistant];

      final turn = completedHistoryTurnsForMessages(messages).single;

      expect(turn.workedItems.map((item) => item.kind), [
        CompletedHistoryWorkedItemKind.tool,
        CompletedHistoryWorkedItemKind.agent,
      ]);
      expect(turn.workedItems.first.title, contains('bash'));
      expect(turn.workedItems.last.title, contains('agent-a'));
      expect(turn.counts.label, 'Worked • 1 tool • 1 agent');
    });
  });
}

void _inactiveAssistantDetailRetentionTests() {
  group('inactive assistant detail retention', () {
    test('retains full streamed text for background chat with active turn done',
        () {
      final chat = ChatConversation(id: 'chat-running', title: 'Running')
        ..status = 'running'
        ..activeTurnDone = Completer<void>();

      expect(chat.busy, isFalse);
      expect(chat.hasLiveWork, isTrue);
      expect(shouldRetainInactiveAssistantDetail(chat, active: false), isTrue);
    });

    test('still compacts inactive finished chats without live work', () {
      final chat = ChatConversation(id: 'chat-finished', title: 'Finished')
        ..status = 'ready';
      chat.messages.add(ChatMessage.assistant('previous answer'));

      expect(chat.hasLiveWork, isFalse);
      expect(shouldRetainInactiveAssistantDetail(chat, active: false), isFalse);
    });
  });
}

RuntimeWorkforce _testWorkforce(
  String teamId,
  String agentId,
  String status,
) {
  return RuntimeWorkforce.fromJson({
    'source': 'test',
    'teams': [
      {
        'id': teamId,
        'name': teamId,
        'agents': [
          {
            'id': agentId,
            'name': agentId,
            'status': status,
            'role': 'implement',
            'summary': '$agentId summary',
          },
        ],
      },
    ],
  });
}

void _terminalConversationStatusTests() {
  group('terminal conversation status', () {
    test('completed history item is not parsed as running', () {
      final item = ProjectChatHistoryItem.fromJson({
        'chatId': 'chat-completed-background',
        'title': 'Background task',
        'preview': 'All done',
        'running': true,
        'status': 'completed',
        'messageCount': 2,
        'userCount': 1,
        'assistantCount': 1,
      });

      expect(item.running, isFalse);
      expect(item.status, 'completed');
    });

    test('terminal chat status overrides stale live flags in summaries', () {
      final chat = ChatConversation(id: 'chat-complete', title: 'Complete')
        ..busy = true
        ..status = 'completed';
      final assistant = ChatMessage.assistant(
        'Finished background work',
        turnDone: false,
      )..upsertTool(
          RuntimeTool(
            id: 'tool-completed',
            name: 'Bash',
            input: 'echo done',
            output: '',
            isError: false,
            running: true,
          ),
        );
      chat
        ..messages.add(ChatMessage.user('run background work'))
        ..messages.add(assistant)
        ..activeAssistant = assistant;

      final summary = ConversationSummary.fromChat(chat, active: false);
      final historyItem = ProjectChatHistoryItem.fromChat(chat, active: false);

      expect(isTerminalConversationStatus('completed'), isTrue);
      expect(summary.running, isFalse);
      expect(historyItem.running, isFalse);
    });

    test('incremental store update clears running for completed status', () {
      final store = ConversationStore();
      final chat = ChatConversation(id: 'chat-store-complete', title: 'Store')
        ..busy = true
        ..status = 'completed';
      chat.messages.add(ChatMessage.user('work'));

      store.upsertIncrementalChatSummary(
        chat,
        active: false,
        hydrated: true,
      );

      expect(store.summaryFor('chat-store-complete')?.running, isFalse);
      expect(store.summaryFor('chat-store-complete')?.status, 'completed');
    });

    test('copyWith terminal status clears stale running state', () {
      final runningSummary = ConversationSummary(
        chatId: 'chat-copy-complete',
        title: 'Copy complete',
        running: true,
        status: 'running',
      );
      final completedSummary = runningSummary.copyWith(status: 'completed');

      final runningItem = ProjectChatHistoryItem(
        chatId: 'chat-copy-complete',
        title: 'Copy complete',
        preview: 'Still running',
        turnCount: 1,
        userCount: 1,
        assistantCount: 0,
        messageCount: 1,
        active: false,
        running: true,
        status: 'running',
      );
      final completedItem = runningItem.copyWith(status: 'completed');

      expect(completedSummary.running, isFalse);
      expect(completedItem.running, isFalse);
    });

    test('dedupe prefers terminal completion over stale running mirror', () {
      final startedAt = DateTime.utc(2025, 1, 1, 12);
      final staleRunning = ProjectChatHistoryItem(
        chatId: 'chat-terminal-mirror.r1',
        sessionGroupId: 'chat-terminal-mirror',
        title: 'Background task',
        preview: 'Still running',
        turnCount: 1,
        userCount: 1,
        assistantCount: 0,
        messageCount: 1,
        active: false,
        running: true,
        status: 'running',
        createdAt: startedAt,
        updatedAt: startedAt.add(const Duration(minutes: 1)),
      );
      final completed = ProjectChatHistoryItem(
        chatId: 'chat-terminal-mirror.jsonl',
        sessionGroupId: 'chat-terminal-mirror',
        title: 'Background task',
        preview: 'All done',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'completed',
        createdAt: startedAt,
        updatedAt: startedAt,
      );

      final deduped = dedupeProjectChatHistory([staleRunning, completed]);

      expect(deduped, hasLength(1));
      expect(deduped.single.chatId, 'chat-terminal-mirror');
      expect(deduped.single.running, isFalse);
      expect(deduped.single.status, 'completed');
      expect(deduped.single.preview, 'All done');
    });

    group('conversation compact summary badges', () {
      test('copyWith preserves and updates unread and error badges', () {
        final original = ConversationSummary(
          chatId: 'chat-1',
          title: 'Background work',
          status: 'running',
          hasUnread: true,
          hasError: false,
        );

        final changed = original.copyWith(hasError: true, status: 'failed');

        expect(changed.chatId, 'chat-1');
        expect(changed.title, 'Background work');
        expect(changed.hasUnread, isTrue);
        expect(changed.hasError, isTrue);
        expect(changed.status, 'failed');
      });

      test('visible compact fields ignore inactive preview text changes', () {
        final before = ConversationSummary(
          chatId: 'chat-2',
          title: 'Build app',
          preview: 'old streamed text',
          status: 'running',
          hasUnread: true,
          hasError: false,
        );
        final after = before.copyWith(preview: 'new streamed text');

        expect(conversationSummaryCompactFieldsChanged(before, after), isFalse);
        expect(conversationSummaryVisibleFieldsChanged(before, after), isTrue);
      });

      test('error badge changes are compact visible changes', () {
        final before = ConversationSummary(
          chatId: 'chat-3',
          title: 'Fix bug',
          status: 'running',
          hasUnread: false,
          hasError: false,
        );
        final after = before.copyWith(status: 'failed', hasError: true);

        expect(conversationSummaryCompactFieldsChanged(before, after), isTrue);
      });
    });

    group('conversation store inactive event reduction', () {
      test(
          'inactive assistant text updates unread and running without retaining text',
          () {
        final store = ConversationStore();
        store.upsertSummary(ConversationSummary(
          chatId: 'chat-bg',
          title: 'Background chat',
          status: 'ready',
          preview: 'stable preview',
        ));

        store.reduceInactiveEvent(
          chatId: 'chat-bg',
          event: RuntimeEvent(
              {'type': 'text', 'text': List.filled(1000, 'x').join()}),
        );

        final summary = store.summaryFor('chat-bg')!;
        expect(summary.title, 'Background chat');
        expect(summary.preview, 'stable preview');
        expect(summary.status, 'running');
        expect(summary.running, isTrue);
        expect(summary.hasUnread, isTrue);
        expect(summary.hasError, isFalse);
        expect(store.inactiveStreamTextCharsReceived, 1000);
        expect(store.inactiveStreamTextCharsRetained, 0);
      });

      test('inactive error sets error badge without storing error payload', () {
        final store = ConversationStore();
        store.upsertSummary(ConversationSummary(
          chatId: 'chat-error',
          title: 'Background chat',
          status: 'running',
          preview: 'stable preview',
        ));

        store.reduceInactiveEvent(
          chatId: 'chat-error',
          event: RuntimeEvent({
            'type': 'error',
            'error':
                'Stack trace and context payload that must not appear in preview',
          }),
        );

        final summary = store.summaryFor('chat-error')!;
        expect(summary.status, 'failed');
        expect(summary.running, isFalse);
        expect(summary.hasUnread, isTrue);
        expect(summary.hasError, isTrue);
        expect(summary.preview, 'stable preview');
      });

      test('opening chat clears unread but preserves error badge', () {
        final store = ConversationStore();
        store.upsertSummary(ConversationSummary(
          chatId: 'chat-open',
          title: 'Open me',
          status: 'failed',
          hasUnread: true,
          hasError: true,
        ));

        store.markOpened('chat-open');

        final summary = store.summaryFor('chat-open')!;
        expect(summary.hasUnread, isFalse);
        expect(summary.hasError, isTrue);
        expect(summary.active, isTrue);
      });
    });

    test('project chat history item carries unread and error compact badges',
        () {
      final summary = ConversationSummary(
        chatId: 'hist-1',
        title: 'History chat',
        status: 'failed',
        hasUnread: true,
        hasError: true,
        updatedAt: DateTime.utc(2026, 7, 27, 12),
      );

      final item = ProjectChatHistoryItem.fromSummary(summary);

      expect(item.chatId, 'hist-1');
      expect(item.title, 'History chat');
      expect(item.status, 'failed');
      expect(item.hasUnread, isTrue);
      expect(item.hasError, isTrue);
    });

    test('background preview updates preserve history row order timestamp', () {
      final olderUpdatedAt = DateTime.utc(2025, 1, 1, 12);
      final newerUpdatedAt = DateTime.utc(2025, 1, 2, 12);
      final store = ConversationStore();
      store.upsertSummary(ConversationSummary(
        chatId: 'older-running-chat',
        title: 'Older running chat',
        preview: 'working',
        workspacePath: '/workspace',
        messageCount: 2,
        running: true,
        updatedAt: olderUpdatedAt,
      ));
      store.upsertSummary(ConversationSummary(
        chatId: 'newer-chat',
        title: 'Newer chat',
        preview: 'already newer',
        workspacePath: '/workspace',
        messageCount: 2,
        updatedAt: newerUpdatedAt,
      ));

      store.applyBackgroundText(
        'older-running-chat',
        ' streamed chunk',
        running: true,
      );

      final older = store.summaryFor('older-running-chat')!;
      expect(older.preview, contains('streamed chunk'));
      expect(older.updatedAt, olderUpdatedAt);

      final sorted = sortProjectChatHistoryByTimestampDesc(
        store.summaries.values.map(ProjectChatHistoryItem.fromSummary),
      );
      expect(sorted.map((item) => item.chatId), [
        'newer-chat',
        'older-running-chat',
      ]);
    });
  });
}

void _backgroundChatResumeStateTests() {
  group('background chat resume state', () {
    test('loading status does not hide partial transcript', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.user('keep this prompt'))
        ..status = 'running'
        ..busy = true;

      markChatHydrationLoading(chat);

      expect(chat.messages.map((m) => m.text), ['keep this prompt']);
      expect(chat.status, 'loading recent activity');
      expect(chat.busy, isTrue);
    });

    test('failure state is retryable and preserves partial transcript', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.assistant('partial answer'))
        ..busy = true
        ..status = 'reasoning';

      applyChatHydrationFailureState(chat, 'network down');

      expect(chat.messages.map((m) => m.text), ['partial answer']);
      expect(chat.status, 'chat load failed');
      expect(chat.hydrationError, 'network down');
      expect(chat.hasRetryableHydrationError, isTrue);
      expect(chat.busy, isTrue);
    });

    test('clearing failure leaves transcript and running state intact', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.assistant('partial answer'))
        ..busy = true;
      applyChatHydrationFailureState(chat, 'timeout');

      clearChatHydrationFailureState(chat, resumedStatus: 'running');

      expect(chat.messages.map((m) => m.text), ['partial answer']);
      expect(chat.hydrationError, isEmpty);
      expect(chat.hasRetryableHydrationError, isFalse);
      expect(chat.status, 'running');
      expect(chat.busy, isTrue);
    });
  });
}

void _backgroundChatResumeMergeTests() {
  group('background chat resume merge', () {
    ChatMessage user(String text, int seq, {String id = ''}) =>
        ChatMessage.user(text, seq: seq, id: id.isEmpty ? 'u-$seq' : id);

    ChatMessage assistant(String text, int seq, {String id = ''}) =>
        ChatMessage.assistant(text, seq: seq, id: id.isEmpty ? 'a-$seq' : id);

    test(
        'hydrated detail merges with partial live transcript without duplicates',
        () {
      final partial = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.addAll([
          user('build it', 1, id: 'prompt'),
          assistant('partial live', 2, id: 'assistant'),
        ])
        ..busy = true
        ..status = 'running';

      final hydrated = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.addAll([
          user('build it', 1, id: 'prompt'),
          assistant('partial live from disk', 2, id: 'assistant'),
        ])
        ..busy = true
        ..status = 'running';

      final merged = mergeHydratedResumeDetail(
        existing: partial,
        hydrated: ConversationDetail(chat: hydrated, hydratedThroughSeq: 2),
      );

      expect(merged.chat.messages.map((m) => m.id), ['prompt', 'assistant']);
      expect(merged.chat.messages.last.text, 'partial live');
      expect(merged.hydratedThroughSeq, 2);
      expect(merged.chat.busy, isTrue);
    });

    test('hydrated detail appends missing persisted messages in seq order', () {
      final partial = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(user('first prompt', 1, id: 'u1'));
      final hydrated = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.addAll([
          user('first prompt', 1, id: 'u1'),
          assistant('first answer', 2, id: 'a2'),
          user('second prompt', 3, id: 'u3'),
        ]);

      final merged = mergeHydratedResumeDetail(
        existing: partial,
        hydrated: ConversationDetail(chat: hydrated, hydratedThroughSeq: 3),
      );

      expect(merged.chat.messages.map((m) => m.text), [
        'first prompt',
        'first answer',
        'second prompt',
      ]);
      expect(merged.chat.messages.map((m) => m.seq), [1, 2, 3]);
    });
  });
}

void _pagedRunningActivityTests() {
  group('paged running activity', () {
    test('hydrates active turn activity window and paging metadata', () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-paged-activity',
        'running': true,
        'messages': [
          {
            'id': 'msg-user-1',
            'seq': 1,
            'role': 'user',
            'text': 'Do a long task',
            'createdAt': '2026-07-28T12:00:00Z',
          },
        ],
        'activeTurn': {
          'seq': 2,
          'status': 'working',
          'activity': [
            {
              'id': 'activity-10',
              'seq': 10,
              'role': 'assistant',
              'text': 'Checked repository status',
              'createdAt': '2026-07-28T12:00:01Z',
            },
            {
              'id': 'activity-11',
              'seq': 11,
              'role': 'assistant',
              'text': 'Edited runtime models',
              'createdAt': '2026-07-28T12:00:02Z',
            },
          ],
          'activity_paging': {
            'has_older_activity': true,
            'older_activity_cursor': 'cursor-before-10',
            'activity_page_size': 8,
          },
        },
      });

      final conversation = state.toChatConversation(title: 'Paged chat');
      final active = conversation.activeAssistant;

      expect(active, isNotNull);
      expect(active!.activity, 'working');
      expect(active.pagedActivity, isNotNull);
      expect(active.pagedActivity!.hasOlderActivity, isTrue);
      expect(active.pagedActivity!.olderActivityCursor, 'cursor-before-10');
      expect(active.pagedActivity!.activityPageSize, 8);
      expect(active.pagedActivity!.itemIds,
          containsAll(['activity-10', 'activity-11']));
      expect(
        active.pagedActivity!.items.map((element) => element.text).toList(),
        ['Checked repository status', 'Edited runtime models'],
      );
    });

    test('orders active turn activity by seq when reopening running chat', () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-paged-activity-reversed',
        'running': true,
        'messages': [
          {
            'id': 'msg-user-1',
            'seq': 1,
            'role': 'user',
            'text': 'Do a long task',
            'createdAt': '2026-07-28T12:00:00Z',
          },
        ],
        'activeTurn': {
          'seq': 2,
          'status': 'working',
          // Some background-chat refresh endpoints return the retained activity
          // page newest-first. The main conversation must still render the
          // assistant/tool transcript from oldest to newest.
          'activity': [
            {
              'id': 'activity-12',
              'seq': 12,
              'role': 'assistant',
              'text': 'Finished tool call',
              'createdAt': '2026-07-28T12:00:03Z',
            },
            {
              'id': 'activity-11',
              'seq': 11,
              'role': 'assistant',
              'text': 'Started tool call',
              'createdAt': '2026-07-28T12:00:02Z',
            },
            {
              'id': 'activity-10',
              'seq': 10,
              'role': 'assistant',
              'text': 'Thinking about plan',
              'createdAt': '2026-07-28T12:00:01Z',
            },
          ],
          'activity_paging': {
            'has_older_activity': true,
            'older_activity_cursor': 'cursor-before-10',
            'activity_page_size': 8,
          },
        },
      });

      final conversation = state.toChatConversation(title: 'Paged chat');
      final active = conversation.activeAssistant;

      expect(active, isNotNull);
      expect(
        active!.pagedActivity!.items.map((element) => element.text).toList(),
        ['Thinking about plan', 'Started tool call', 'Finished tool call'],
      );
    });

    test('parses older activity pages with camelCase aliases', () {
      final page = PagedActivityPage.fromJson({
        'items': [
          {
            'id': 'activity-1',
            'seq': 1,
            'role': 'assistant',
            'text': 'Started worker lane',
          },
        ],
        'hasOlderActivity': false,
        'olderActivityCursor': 'oldest',
        'activityPageSize': 16,
      });

      expect(page.items, hasLength(1));
      expect(page.items.single.id, 'activity-1');
      expect(page.items.single.text, 'Started worker lane');
      expect(page.hasOlderActivity, isFalse);
      expect(page.olderActivityCursor, 'oldest');
      expect(page.activityPageSize, 16);
    });

    test('prepends older activity without duplicating retained items', () {
      final message = ChatMessage.assistant('', turnDone: false)
        ..setPagedActivity(PagedActivityState(
          items: [ConversationElement.text('Newest activity')],
          itemIds: {'activity-2'},
          hasOlderActivity: true,
          olderActivityCursor: 'cursor-before-2',
          activityPageSize: 8,
        ));

      message.prependPagedActivity(
        ids: ['activity-1', 'activity-2', ''],
        elements: [
          ConversationElement.text('Oldest activity'),
          ConversationElement.text('Newest activity duplicate'),
          ConversationElement.text('Unidentified activity'),
        ],
        hasOlderActivity: false,
        olderActivityCursor: 'start',
        activityPageSize: 4,
      );

      expect(
        message.pagedActivity!.items.map((element) => element.text).toList(),
        ['Oldest activity', 'Unidentified activity', 'Newest activity'],
      );
      expect(message.pagedActivity!.itemIds,
          containsAll(['activity-1', 'activity-2']));
      expect(message.pagedActivity!.hasOlderActivity, isFalse);
      expect(message.pagedActivity!.olderActivityCursor, 'start');
      expect(message.pagedActivity!.activityPageSize, 4);
      expect(message.pagedActivity!.loadingOlderActivity, isFalse);
      expect(message.pagedActivity!.olderActivityError, isEmpty);
    });

    test('prepends older activity page in chronological order', () {
      final message = ChatMessage.assistant('', turnDone: false)
        ..setPagedActivity(PagedActivityState(
          items: [ConversationElement.text('Newest retained activity')],
          itemIds: {'activity-13'},
          hasOlderActivity: true,
          olderActivityCursor: 'cursor-before-13',
          activityPageSize: 8,
        ));

      message.prependOlderPagedActivity(PagedActivityPage.fromJson({
        'items': [
          {
            'id': 'activity-12',
            'seq': 12,
            'role': 'assistant',
            'text': 'Older finished tool call',
            'createdAt': '2026-07-28T12:00:03Z',
          },
          {
            'id': 'activity-10',
            'seq': 10,
            'role': 'assistant',
            'text': 'Oldest paged activity',
            'createdAt': '2026-07-28T12:00:01Z',
          },
          {
            'id': 'activity-11',
            'seq': 11,
            'role': 'assistant',
            'text': 'Older started tool call',
            'createdAt': '2026-07-28T12:00:02Z',
          },
        ],
        'hasOlderActivity': false,
        'olderActivityCursor': 'start',
        'activityPageSize': 8,
      }));

      expect(
        message.pagedActivity!.items.map((element) => element.text).toList(),
        [
          'Oldest paged activity',
          'Older started tool call',
          'Older finished tool call',
          'Newest retained activity',
        ],
      );
      expect(message.pagedActivity!.hasOlderActivity, isFalse);
      expect(message.pagedActivity!.olderActivityCursor, 'start');
    });
  });
}

void _runningChatConversationCacheTests() {
  group('running chat conversation cache', () {
    setUp(() {
      SharedPreferences.setMockInitialValues({});
    });

    test('round-trips running conversation snapshots', () async {
      final startedAt = DateTime.parse('2026-07-18T12:00:00Z');
      final chat = ChatConversation(
        id: 'chat-123',
        title: 'Implement cache',
        workspacePath: '/workspace/project',
        createdAt: startedAt,
        modelRoute: const ChatModelRoute(
          providerId: 'vllm',
          providerLabel: 'vLLM',
          model: 'qwen',
          toolCallParser: 'hermes',
        ),
        status: 'running',
      )
        ..busy = true
        ..activeInput = 'build cache mechanism';
      chat.messages.add(
        ChatMessage.user(
          'build cache mechanism',
          startedAt: startedAt,
          attachments: [ChatAttachment.fromPath('/tmp/spec.md')],
          thinkingMode: ChatThinkingMode.coding,
          hasExplicitThinkingMode: true,
          id: 'msg-user',
          seq: 1,
        ),
      );
      final assistant = ChatMessage.assistant(
        'Working on it',
        turnDone: false,
        startedAt: startedAt.add(const Duration(seconds: 1)),
        conversationDisplayMode: ConversationDisplayMode.vllm,
        toolCallParser: 'hermes',
        reasoningText: 'Need a persistent snapshot.',
        id: 'msg-assistant',
        seq: 2,
      )..activity = 'coding';
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;
      chat.queuedInputs = [
        QueuedChatInput(
          id: 7,
          input: 'then add tests',
          displayText: 'then add tests',
          attachments: const [],
          turnMode: 'defaultMode',
          modelRoute: chat.modelRoute,
          thinkingMode: ChatThinkingMode.general,
          inferenceParameters: const {'temperature': 0.2},
        ),
      ];

      final cache = RunningChatConversationCache();
      await cache.upsert(chat);

      final loaded = await cache.load();
      expect(loaded, hasLength(1));
      final restored = loaded.single.toConversation();
      expect(restored.id, 'chat-123');
      expect(restored.title, 'Implement cache');
      expect(restored.workspacePath, '/workspace/project');
      expect(restored.busy, isTrue);
      expect(restored.hasLiveWork, isTrue);
      expect(restored.activeInput, 'build cache mechanism');
      expect(restored.modelRoute.providerId, 'vllm');
      expect(restored.messages, hasLength(2));
      expect(restored.messages.first.attachments.single.path, '/tmp/spec.md');
      expect(restored.messages.first.thinkingMode, ChatThinkingMode.coding);
      expect(restored.activeAssistant?.text, 'Working on it');
      expect(restored.activeAssistant?.reasoningText,
          'Need a persistent snapshot.');
      expect(restored.activeAssistant?.conversationDisplayMode,
          ConversationDisplayMode.vllm);
      expect(restored.queuedInputs.single.input, 'then add tests');
      expect(
          restored.queuedInputs.single.inferenceParameters['temperature'], 0.2);
    });

    test('removes completed conversations from cache', () async {
      final chat = ChatConversation(id: 'chat-done', title: 'Done')
        ..busy = true
        ..status = 'running';
      final assistant = ChatMessage.assistant('', turnDone: false);
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;

      final cache = RunningChatConversationCache();
      await cache.upsert(chat);
      expect(await cache.load(), hasLength(1));

      assistant.markTurnDone(DateTime.now());
      chat
        ..activeAssistant = assistant
        ..busy = false
        ..status = 'ready';
      await cache.upsert(chat);

      expect(await cache.load(), isEmpty);
    });
  });
}

void _internalWorkflowPromptLeakDisplayTests() {
  group('internal workflow prompt display redaction', () {
    const autoByTasteWorkflowPrompt =
        'Load and run AutoByTaste software-development skills vendored from '
        'github.com/obra/AutoByTaste. Skill operation or guided workflow action. '
        'Use transformer/transform/auto to start the full AutoByTaste '
        'Transformer workflow.';

    test('hides current AutoByTaste workflow prompt wording', () {
      expect(
        chatTextIsInternalWorkflowPromptLeak(autoByTasteWorkflowPrompt),
        isTrue,
      );
      expect(chatEndUserDisplayText(autoByTasteWorkflowPrompt), isEmpty);
      expect(
        chatTextIsHiddenAttachedContextPrompt(autoByTasteWorkflowPrompt),
        isTrue,
      );
    });

    test('hides quoted AutoByTaste workflow prompt payload from hydrated chat',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-autobytaste-background',
        'title': 'Chat history',
        'messages': [
          {
            'role': 'user',
            'text': 'AutoByTaste: "$autoByTasteWorkflowPrompt"',
            'seq': 1,
            'promptCreatedAt': '2026-01-01T00:00:01Z',
          },
          {
            'role': 'assistant',
            'text': 'Working in the background.',
            'seq': 2,
            'createdAt': '2026-01-01T00:00:02Z',
          },
        ],
      });

      final chat = conversation.toChatConversation();

      expect(chat.messages.first.role, MessageRole.user);
      expect(chat.messages.first.text, isEmpty);
      expect(chat.resolvedTitle, 'Chat history');
      expect(chat.messages.last.text, 'Working in the background.');
    });
  });
}

void main() {
  _backgroundChatResumeMergeTests();
  _backgroundChatResumeStateTests();
  _chatTurnTimestampTests();
  _activeTurnBoundaryModelTests();
  _boundaryMergeTests();
  _pagedRunningActivityTests();
  _chatLivePreviewPerformanceTests();
  _queuedInputDisplayTests();
  _toolParserDisplayAdapterTests();
  _runningChatReselectionReconciliationTests();
  _backgroundChatCompletionActivationTests();
  _terminalConversationStatusTests();
  _attachedContextChipTests();
  _turnWorkSummaryTests();
  _completedHistoryTurnTests();
  _inactiveAssistantDetailRetentionTests();
  _runningChatConversationCacheTests();
  _internalWorkflowPromptLeakDisplayTests();

  group('provider token usage', () {
    test('parses Codex/OpenAI and vLLM input output usage aliases', () {
      final codex = RuntimeProviderChoice.fromJson({
        'id': 'codex',
        'label': 'Codex',
        'type': 'codex',
        'provider': 'openai',
        'usage': {
          'prompt_tokens': 1234,
          'completion_tokens': 56,
          'total_tokens': 1290,
          'request_count': 3,
          'last_updated': '2026-07-27T12:00:00Z',
        },
      });
      final vllm = RuntimeProviderChoice.fromJson({
        'id': 'local-vllm',
        'label': 'vLLM',
        'type': 'vllm',
        'provider': 'vllm',
        'usage': {
          'inputTokenCount': 4000,
          'outputTokenCount': 250,
          'totalTokenCount': 4250,
          'calls': 2,
        },
      });

      expect(codex.usage.inputTokens, 1234);
      expect(codex.usage.outputTokens, 56);
      expect(codex.usage.displayTotalTokens, 1290);
      expect(codex.usage.requests, 3);
      expect(codex.usage.updatedAt, '2026-07-27T12:00:00Z');
      expect(codex.usage.hasReportedUsage, isTrue);

      expect(vllm.usage.inputTokens, 4000);
      expect(vllm.usage.outputTokens, 250);
      expect(vllm.usage.displayTotalTokens, 4250);
      expect(vllm.usage.requests, 2);
      expect(vllm.usage.hasReportedUsage, isTrue);
    });

    test('parses provider-specific input output token metrics', () {
      final anthropic = RuntimeProviderUsage.fromJson({
        'usage': {
          'input_tokens': 100,
          'cache_creation_input_tokens': 20,
          'cache_read_input_tokens': 30,
          'output_tokens': 40,
        },
      });
      final gemini = RuntimeProviderUsage.fromJson({
        'usageMetadata': {
          'promptTokenCount': 300,
          'candidatesTokenCount': 25,
          'totalTokenCount': 325,
        },
      });
      final ollama = RuntimeProviderUsage.fromJson({
        'metrics': {
          'prompt_eval_count': 55,
          'eval_count': 12,
        },
      });
      final commaSeparated = RuntimeProviderUsage.fromJson({
        'token_usage': {
          'input_token_usage': '1,234',
          'generated_tokens': '56.0',
        },
      });

      expect(anthropic.inputTokens, 150);
      expect(anthropic.outputTokens, 40);
      expect(anthropic.displayTotalTokens, 190);

      expect(gemini.inputTokens, 300);
      expect(gemini.outputTokens, 25);
      expect(gemini.displayTotalTokens, 325);

      expect(ollama.inputTokens, 55);
      expect(ollama.outputTokens, 12);
      expect(ollama.displayTotalTokens, 67);

      expect(commaSeparated.inputTokens, 1234);
      expect(commaSeparated.outputTokens, 56);
      expect(commaSeparated.displayTotalTokens, 1290);
    });

    test('parses string numeric provider usage values', () {
      final usage = RuntimeProviderUsage.fromJson({
        'usage': {
          'input_tokens': '123',
          'output_tokens': '45',
          'total_tokens': '168',
          'request_count': '2',
        },
      });

      expect(usage.inputTokens, 123);
      expect(usage.outputTokens, 45);
      expect(usage.totalTokens, 168);
      expect(usage.displayTotalTokens, 168);
      expect(usage.requests, 2);
      expect(usage.hasReportedUsage, isTrue);
    });

    test(
        'derives total provider usage from input and output when total is absent',
        () {
      final usage = RuntimeProviderUsage.fromJson({
        'usage': {
          'input_tokens': 100,
          'output_tokens': 25,
        },
      });

      expect(usage.totalTokens, 0);
      expect(usage.displayTotalTokens, 125);
      expect(usage.hasReportedUsage, isTrue);
    });

    test('stores all-time provider token usage deltas locally', () async {
      SharedPreferences.setMockInitialValues({});
      final probe = ProviderUsageProbe();

      await probe.recordSnapshotForTesting(
        'codex',
        const RuntimeProviderUsage(
          inputTokens: 100,
          outputTokens: 25,
          totalTokens: 125,
          requests: 1,
        ),
      );
      await probe.recordSnapshotForTesting(
        'codex',
        const RuntimeProviderUsage(
          inputTokens: 160,
          outputTokens: 40,
          totalTokens: 200,
          requests: 2,
        ),
      );
      await probe.recordSnapshotForTesting(
        'codex',
        const RuntimeProviderUsage(
          inputTokens: 160,
          outputTokens: 40,
          totalTokens: 200,
          requests: 2,
        ),
      );

      final lifetime = probe.lifetimeUsageFor('codex');
      expect(lifetime, isNotNull);
      expect(lifetime!.inputTokens, 160);
      expect(lifetime.outputTokens, 40);
      expect(lifetime.displayTotalTokens, 200);
      expect(lifetime.requests, 2);
      probe.dispose();
    });

    test('aliases vLLM usage to local-compatible provider cards', () async {
      SharedPreferences.setMockInitialValues({});
      final probe = ProviderUsageProbe();
      await probe.recordProviderChoiceSnapshotForTesting(
        RuntimeProviderChoice.fromJson({
          'id': 'local-vllm',
          'label': 'vLLM',
          'type': 'vllm',
          'provider': 'openai-compatible',
          'usage': {
            'prompt_tokens': 800,
            'completion_tokens': 120,
            'total_tokens': 920,
            'request_count': 4,
          },
        }),
      );

      expect(probe.usageFor('local-vllm')?.displayTotalTokens, 920);
      expect(
          probe.usageFor('local', type: 'openai-compatible')?.inputTokens, 800);
      expect(probe.usageFor('vmlx', type: 'vmlx')?.outputTokens, 120);
      expect(
          probe.lifetimeUsageFor('local', type: 'openai-compatible')?.requests,
          4);
      expect(probe.latestTotalUsage.displayTotalTokens, 920);
      expect(probe.lifetimeTotalUsage.displayTotalTokens, 920);
      probe.dispose();
    });

    test('loads persisted all-time provider token usage', () async {
      SharedPreferences.setMockInitialValues({
        'tastecode.providerUsageHistory.v1': jsonEncode({
          'version': 1,
          'providers': {
            'codex': {
              'inputTokens': 321,
              'outputTokens': 45,
              'totalTokens': 366,
              'requests': 3,
            },
          },
        }),
      });

      final probe = ProviderUsageProbe();
      await probe.recordSnapshotForTesting(
        'other',
        const RuntimeProviderUsage(inputTokens: 1, outputTokens: 1),
      );

      final lifetime = probe.lifetimeUsageFor('codex');
      expect(lifetime, isNotNull);
      expect(lifetime!.inputTokens, 321);
      expect(lifetime.outputTokens, 45);
      expect(lifetime.displayTotalTokens, 366);
      expect(lifetime.requests, 3);
      probe.dispose();
    });
  });

  group('turn view DTOs', () {
    test('RuntimeViewInvalidation parses view invalidated event', () {
      final event = RuntimeEvent.fromJson({
        'type': 'view.invalidated',
        'chatId': 'chat-a',
        'turnId': 'turn-1',
        'view': 'assistant',
        'viewVersion': 2,
        'assistantMessageId': 'assistant',
        'derivedThroughEventId': 'event-2',
      });
      expect(event.type, 'view.invalidated');
      expect(event.view, 'assistant');
      expect(event.viewVersion, 2);
      expect(event.assistantMessageId, 'assistant');
    });

    test('RuntimeAssistantView parses materialized assistant snapshot', () {
      final view = RuntimeAssistantView.fromJson({
        'viewVersion': 2,
        'derivedThroughEventID': 'event-2',
        'updatedAt': '2026-07-21T00:00:00Z',
        'assistantMessageID': 'assistant',
        'text': 'Hello world',
        'typedParts': [
          {'type': 'markdown', 'text': 'Hello world'},
        ],
        'finishReason': 'stop',
      });
      expect(view.viewVersion, 2);
      expect(view.derivedThroughEventId, 'event-2');
      expect(view.updatedAt, '2026-07-21T00:00:00Z');
      expect(view.assistantMessageId, 'assistant');
      expect(view.text, 'Hello world');
      expect(view.typedParts.single.type, 'markdown');
      expect(view.finishReason, 'stop');
    });

    test('RuntimeAssistantView accepts snake case fallback fields', () {
      final view = RuntimeAssistantView.fromJson({
        'view_version': 3,
        'derived_through_event_id': 'event-3',
        'updated_at': '2026-07-21T00:00:01Z',
        'assistant_message_id': 'assistant-alt',
        'text': 'Fallback world',
        'typed_parts': [
          {'type': 'markdown', 'text': 'Fallback world'},
        ],
        'finish_reason': 'length',
      });
      expect(view.viewVersion, 3);
      expect(view.derivedThroughEventId, 'event-3');
      expect(view.updatedAt, '2026-07-21T00:00:01Z');
      expect(view.assistantMessageId, 'assistant-alt');
      expect(view.text, 'Fallback world');
      expect(view.typedParts.single.text, 'Fallback world');
      expect(view.finishReason, 'length');
    });
  });

  group('tool call display formatting', () {
    test('prettyPrintCompactToolCallText expands compact JSON', () {
      final pretty = prettyPrintCompactToolCallText(
        '{"cmd":"echo ok","args":{"cwd":"/tmp","timeout":5}}',
      );

      expect(pretty, contains('\n'));
      expect(pretty, contains('  "cmd": "echo ok"'));
      expect(pretty, contains('  "args": {'));
      expect(pretty, contains('    "cwd": "/tmp"'));
    });

    test('prettyPrintCompactToolCallText expands compact XML tool call', () {
      final pretty = prettyPrintCompactToolCallText(
        '<tool_call><name>bash</name><arguments>{"cmd":"echo ok"}</arguments></tool_call>',
      );

      expect(pretty, contains('\n'));
      expect(pretty, contains('<tool_call>\n'));
      expect(pretty, contains('  <name>bash</name>'));
      expect(pretty, contains('  <arguments>\n'));
      expect(pretty, contains('    {"cmd":"echo ok"}'));
      expect(pretty, contains('  </arguments>'));
    });

    test('previewText preserves formatting inserted for compact tool calls',
        () {
      final preview = previewText(
        '{"cmd":"echo ok","args":{"cwd":"/tmp","timeout":5}}',
        max: 500,
      );

      expect(preview, contains('\n'));
      expect(preview, contains('    "timeout": 5'));
    });

    test('bash compact summary uses wider command preview with ellipsis', () {
      final command = [
        'rg -n "compact|tool|bash|command|truncate|ellipsis|summary|worked"',
        '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src',
        '--glob "*.dart" --context 4 --hidden',
      ].join(' ');
      final tool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': command}),
        output: '{}',
        isError: false,
        running: false,
      );

      final summary = buildToolLineSummary(tool);

      expect(summary.title, startsWith('run rg -n'));
      expect(summary.title, endsWith('...'));
      expect(summary.title.length, greaterThan(80));
      expect(
          summary.title.length,
          lessThanOrEqualTo(
            'run '.length + toolCommandCompactPreviewMax + '...'.length,
          ));
    });
  });

  group('loaded assistant tool payload suppression', () {
    RuntimeTool tool([String id = 'tool-1']) => RuntimeTool(
          id: id,
          name: 'bash',
          input: '{"command":"echo ok"}',
          output: 'ok',
          isError: false,
          running: false,
        );

    test('suppresses standalone XML payload when structured tool exists', () {
      final message = ProjectChatMessage(
        role: 'assistant',
        text:
            '<tool_call><name>bash</name><arguments>{"command":"echo ok"}</arguments></tool_call>',
        tools: [tool()],
      ).toChatMessage();

      expect(message.text.trim(), isEmpty);
      expect(message.tools, hasLength(1));
      expect(message.tools.values.single.name, 'bash');
    });

    test('suppresses standalone JSON payload when structured tool exists', () {
      final message = ProjectChatMessage(
        role: 'assistant',
        text: '{"name":"bash","arguments":{"command":"echo ok"}}',
        tools: [tool()],
      ).toChatMessage();

      expect(message.text.trim(), isEmpty);
      expect(message.tools, hasLength(1));
    });

    test('preserves final assistant prose even when structured tool exists',
        () {
      final message = ProjectChatMessage(
        role: 'assistant',
        text: 'I ran the command and updated the file.',
        tools: [tool()],
      ).toChatMessage();

      expect(message.text, 'I ran the command and updated the file.');
      expect(message.tools, hasLength(1));
    });

    test('preserves mixed prose and payload text as ambiguous', () {
      const text =
          'I will run this: <tool_call><name>bash</name><arguments>{"command":"echo ok"}</arguments></tool_call>';
      final message = ProjectChatMessage(
        role: 'assistant',
        text: text,
        tools: [tool()],
      ).toChatMessage();

      expect(message.text, text);
      expect(message.tools, hasLength(1));
    });

    test('preserves payload-looking text without structured activity', () {
      const text =
          '<tool_call><name>bash</name><arguments>{"command":"echo ok"}</arguments></tool_call>';
      final message = ProjectChatMessage(
        role: 'assistant',
        text: text,
      ).toChatMessage();

      expect(message.text, text);
      expect(message.tools, isEmpty);
    });

    test(
        'suppresses standalone payload when structured activity is a tool element',
        () {
      final runtimeTool = tool();
      final message = ProjectChatMessage(
        role: 'assistant',
        text:
            '<tool_call><name>bash</name><arguments>{"command":"echo ok"}</arguments></tool_call>',
        elements: [ConversationElement.tool(runtimeTool)],
      ).toChatMessage();

      expect(message.text.trim(), isEmpty);
      expect(message.tools, hasLength(1));
      expect(
        message.displayElements
            .where((element) => element.kind == ConversationElementKind.tool),
        hasLength(1),
      );
    });
  });

  group('chat conversation restore ordering', () {
    test('ProjectChatConversation preserves backend/live message order', () {
      final userTime = DateTime.parse('2026-01-01T00:00:03Z');
      final assistantTime = DateTime.parse('2026-01-01T00:00:01Z');
      final followUpTime = DateTime.parse('2026-01-01T00:00:02Z');

      final conversation = ProjectChatConversation(
        chatId: 'chat-1',
        title: 'Chat history',
        messages: [
          ProjectChatMessage(
            role: 'user',
            text: 'user prompt first in backend order',
            createdAt: userTime,
          ),
          ProjectChatMessage(
            role: 'assistant',
            text: 'assistant response second in backend order',
            createdAt: assistantTime,
          ),
          ProjectChatMessage(
            role: 'user',
            text: 'follow-up third in backend order',
            createdAt: followUpTime,
          ),
        ],
      ).toChatConversation();

      final summary = chatMessageOrderSummary(conversation.messages);
      expect(summary.inDisplayOrder, isTrue);
      expect(summary.seqInversions, 0);
      expect(summary.timeInversions, 0);
      expect(
        conversation.messages.map((message) => message.text).toList(),
        [
          'assistant response second in backend order',
          'follow-up third in backend order',
          'user prompt first in backend order',
        ],
      );
    });

    test('ProjectChatConversation sorts fully-sequenced history by seq', () {
      final conversation = ProjectChatConversation(
        chatId: 'chat-1',
        title: 'Chat history',
        messages: [
          ProjectChatMessage(role: 'assistant', text: 'second', seq: 2),
          ProjectChatMessage(role: 'user', text: 'first', seq: 1),
          ProjectChatMessage(role: 'assistant', text: 'third', seq: 3),
        ],
      ).toChatConversation();

      final summary = chatMessageOrderSummary(conversation.messages);
      expect(summary.inDisplayOrder, isTrue);
      expect(summary.allSequenced, isTrue);
      expect(summary.seqInversions, 0);
      expect(
        conversation.messages.map((message) => message.text).toList(),
        ['first', 'second', 'third'],
      );
    });

    test(
        'ProjectChatConversation keeps assistant tool/text elements in live order',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'title': 'Inspect project',
        'messages': [
          {'role': 'user', 'text': 'Inspect project'},
          {
            'role': 'assistant',
            'text': 'I will inspect then summarize.',
            'elements': [
              {'kind': 'text', 'text': 'I will inspect.'},
              {
                'kind': 'tool',
                'tool': {'id': 'tool-1', 'name': 'read_file'}
              },
              {'kind': 'text', 'text': 'Summary after tool.'},
            ],
          },
        ],
      }).toChatConversation();

      expect(
        conversation.messages.map((message) => message.text).toList(),
        ['Inspect project', 'I will inspect then summarize.'],
      );
      expect(
        conversation.messages.last.displayElements
            .where((element) => element.kind == ConversationElementKind.text)
            .map((element) => element.text)
            .toList(),
        ['I will inspect.', 'Summary after tool.'],
      );
      expect(
        conversation.messages.last.displayElements
            .map((element) => element.kind)
            .toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ],
      );
    });

    test('ProjectChatConversation does not replay element tools twice', () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-1',
        'title': 'Inspect project',
        'messages': [
          {
            'role': 'assistant',
            'text': 'I will inspect.\nSummary after tool.',
            'elements': [
              {'kind': 'text', 'text': 'I will inspect.'},
              {
                'kind': 'tool',
                'tool': {
                  'id': 'tool-1',
                  'name': 'read_file',
                  'input': '{"path":"lib/main.dart"}',
                  'output': 'file contents',
                  'running': false,
                }
              },
              {'kind': 'text', 'text': 'Summary after tool.'},
            ],
            'tools': [
              {
                'id': 'tool-1',
                'name': 'read_file',
                'input': '{"path":"lib/main.dart"}',
                'output': 'file contents',
                'running': false,
              }
            ],
          },
        ],
      }).toChatConversation();

      final elements = conversation.messages.single.displayElements;

      expect(
        elements.map((element) => element.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ],
      );
      expect(
        elements
            .where((element) => element.kind == ConversationElementKind.tool),
        hasLength(1),
      );
      expect(conversation.messages.single.tools, hasLength(1));
    });

    test('ChatDisplayState inserts active background turn chronologically', () {
      final first = DateTime.parse('2026-01-01T00:00:01Z');
      final active = DateTime.parse('2026-01-01T00:00:02Z');
      final later = DateTime.parse('2026-01-01T00:00:03Z');

      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'running',
        running: true,
        messages: [
          ProjectChatMessage(
            role: 'user',
            text: 'first prompt',
            createdAt: first,
          ),
          ProjectChatMessage(
            role: 'assistant',
            text: 'later persisted message',
            createdAt: later,
          ),
        ],
        activeTurn: ChatDisplayTurnState(
          startedAt: active,
          text: 'active background response',
          status: 'running',
        ),
      ).toChatConversation();

      expect(
        conversation.messages.map((message) => message.text).toList(),
        [
          'first prompt',
          'active background response',
          'later persisted message'
        ],
      );
      expect(conversation.activeAssistant?.text, 'active background response');
    });

    test('ChatDisplayState does not duplicate persisted active assistant', () {
      final startedAt = DateTime.parse('2026-01-01T00:00:02Z');

      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'running',
        running: true,
        messages: [
          ProjectChatMessage(
            role: 'user',
            text: 'build it',
            createdAt: DateTime.parse('2026-01-01T00:00:01Z'),
          ),
          ProjectChatMessage(
            role: 'assistant',
            text: 'I built it.',
            createdAt: startedAt,
            seq: 12,
          ),
        ],
        activeTurn: ChatDisplayTurnState(
          startedAt: startedAt,
          seq: 12,
          text: 'I built it.',
          status: 'running',
        ),
      ).toChatConversation();

      expect(
        conversation.messages.map((message) => message.text).toList(),
        ['build it', 'I built it.'],
      );
      expect(conversation.assistantCount, 1);
      expect(conversation.activeAssistant, same(conversation.messages.last));
    });

    test('ChatDisplayState does not duplicate status-only running active turn',
        () {
      final startedAt = DateTime.parse('2026-01-01T00:00:02Z');

      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'running',
        running: true,
        messages: [
          ProjectChatMessage(
            role: 'user',
            text: 'keep working in background',
            createdAt: DateTime.parse('2026-01-01T00:00:01Z'),
            seq: 11,
          ),
          ProjectChatMessage(
            role: 'assistant',
            text: '',
            createdAt: startedAt,
            seq: 12,
          ),
        ],
        activeTurn: ChatDisplayTurnState(
          startedAt: startedAt,
          seq: 12,
          status: 'running',
        ),
      ).toChatConversation();

      expect(conversation.messages.map((message) => message.role).toList(), [
        MessageRole.user,
        MessageRole.assistant,
      ]);
      expect(conversation.assistantCount, 1);
      expect(conversation.activeAssistant, same(conversation.messages.last));
      expect(conversation.activeAssistant?.turnDone, isFalse);
      expect(conversation.activeAssistant?.activity, 'running');
    });

    test(
        'ChatDisplayState prefers fresher active turn over stale persisted active row',
        () {
      final startedAt = DateTime.parse('2026-01-01T00:00:02Z');

      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'running',
        running: true,
        messages: [
          ProjectChatMessage(
            role: 'user',
            text: 'keep building in background',
            createdAt: DateTime.parse('2026-01-01T00:00:01Z'),
            seq: 11,
          ),
          ProjectChatMessage(
            role: 'assistant',
            text: 'I am still',
            createdAt: startedAt,
            seq: 12,
          ),
        ],
        activeTurn: ChatDisplayTurnState(
          startedAt: startedAt,
          seq: 12,
          text: 'I am still working after tab resume',
          reasoning: 'Checking the project state',
          status: 'running',
          tools: [
            RuntimeTool(
              id: 'tool-1',
              name: 'bash',
              input: jsonEncode({'command': 'git status'}),
              output: 'On branch feature',
              isError: false,
              running: false,
            ),
          ],
        ),
      ).toChatConversation();

      expect(
        conversation.messages.map((message) => message.text).toList(),
        ['keep building in background', 'I am still working after tab resume'],
      );
      expect(conversation.assistantCount, 1);
      expect(conversation.activeAssistant, same(conversation.messages.last));
      expect(conversation.activeAssistant?.reasoningText,
          'Checking the project state');
      expect(conversation.activeAssistant?.tools, hasLength(1));
      expect(
        conversation.activeAssistant?.displayElements
            .map((element) => element.kind)
            .toList(),
        containsAllInOrder([
          ConversationElementKind.reasoning,
          ConversationElementKind.text,
          ConversationElementKind.tool,
        ]),
      );
    });

    test(
        'ChatDisplayState preserves persisted stream/tool order for background active turn',
        () {
      final startedAt = DateTime.parse('2026-01-01T00:00:02Z');
      final tool = RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: jsonEncode({'command': 'echo before-summary'}),
        output: 'ok',
        isError: false,
        running: false,
      );

      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'running',
        running: true,
        messages: [
          ProjectChatMessage(
            role: 'user',
            text: 'run this in the background',
            createdAt: DateTime.parse('2026-01-01T00:00:01Z'),
            seq: 11,
          ),
          ProjectChatMessage(
            role: 'assistant',
            text: 'I checked the repo and found the issue.',
            createdAt: startedAt,
            seq: 12,
            elements: [
              ConversationElement.text('I will inspect the repo.'),
              ConversationElement.tool(tool),
              ConversationElement.text('I checked the repo and found'),
            ],
            tools: [tool],
          ),
        ],
        activeTurn: ChatDisplayTurnState(
          startedAt: startedAt,
          seq: 12,
          text: 'I checked the repo and found the issue.',
          reasoning: 'Thinking before tool',
          status: 'running',
          tools: [tool],
        ),
      ).toChatConversation();

      expect(
        conversation.messages.map((message) => message.text).toList(),
        [
          'run this in the background',
          'I checked the repo and found the issue.'
        ],
      );
      expect(conversation.assistantCount, 1);
      expect(conversation.activeAssistant, same(conversation.messages.last));
      expect(
        conversation.activeAssistant?.displayElements
            .map((element) => element.kind)
            .toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
          ConversationElementKind.reasoning,
        ],
      );
      expect(
        conversation.activeAssistant?.displayElements
            .where((element) => element.kind == ConversationElementKind.tool),
        hasLength(1),
      );
    });

    test('ChatDisplayState ignores stale active turn when backend is idle', () {
      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'ready',
        running: false,
        messages: [
          ProjectChatMessage(role: 'user', text: 'hello'),
          ProjectChatMessage(role: 'assistant', text: 'done'),
        ],
        activeTurn: ChatDisplayTurnState(
          text: 'stale running projection',
          status: 'running',
        ),
      ).toChatConversation();

      expect(conversation.busy, isFalse);
      expect(conversation.status, 'ready');
      expect(conversation.activeAssistant, isNull);
      expect(conversation.hasLiveWork, isFalse);
      expect(
        conversation.messages.map((message) => message.text).toList(),
        ['hello', 'done'],
      );
    });

    test(
        'ChatDisplayState preserves final assistant response from closed active turn',
        () {
      final startedAt = DateTime.parse('2026-01-01T00:00:02Z');
      final tool = RuntimeTool(
        id: 'tool-closed',
        name: 'bash',
        input: jsonEncode({'command': 'flutter test'}),
        output: 'passed',
        isError: false,
        running: false,
      );

      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'ready',
        running: false,
        messages: [
          ProjectChatMessage(
            role: 'user',
            text: 'finish in background',
            createdAt: DateTime.parse('2026-01-01T00:00:01Z'),
            seq: 11,
          ),
          ProjectChatMessage(
            role: 'assistant',
            text: '',
            createdAt: startedAt,
            seq: 12,
            elements: [
              ConversationElement.text('I will run tests.'),
              ConversationElement.tool(tool),
            ],
            tools: [tool],
          ),
        ],
        activeTurn: ChatDisplayTurnState(
          startedAt: startedAt,
          closed: true,
          seq: 12,
          text: 'Final answer: tests passed.',
          status: 'worked for 3m',
          finishReason: 'stop',
          tools: [tool],
        ),
      ).toChatConversation();

      expect(conversation.busy, isFalse);
      expect(conversation.activeAssistant, isNull);
      expect(conversation.hasLiveWork, isFalse);
      expect(conversation.assistantCount, 1);
      expect(
        conversation.messages.map((message) => message.text).toList(),
        ['finish in background', 'Final answer: tests passed.'],
      );
      expect(conversation.messages.last.turnDone, isTrue);
      expect(
        conversation.messages.last.displayElements
            .map((element) => element.kind),
        [ConversationElementKind.text, ConversationElementKind.tool],
      );
    });

    test(
        'ChatDisplayState suppresses worked-status-only active turn projection',
        () {
      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'ready',
        running: true,
        messages: [
          ProjectChatMessage(role: 'user', text: 'hello', seq: 1),
          ProjectChatMessage(role: 'assistant', text: 'done', seq: 2),
        ],
        activeTurn: ChatDisplayTurnState(
          seq: 3,
          status: 'Worked for 2m 10s',
        ),
      ).toChatConversation();

      expect(conversation.activeAssistant, isNull);
      expect(conversation.assistantCount, 1);
      expect(
        conversation.messages.map((message) => message.text).toList(),
        ['hello', 'done'],
      );
    });

    test(
        'ChatDisplayState suppresses closed worked-status-only active turn projection',
        () {
      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'ready',
        running: false,
        messages: [
          ProjectChatMessage(role: 'user', text: 'hello', seq: 1),
          ProjectChatMessage(role: 'assistant', text: 'done', seq: 2),
        ],
        activeTurn: ChatDisplayTurnState(
          closed: true,
          seq: 3,
          status: 'Worked for 2m 10s',
        ),
      ).toChatConversation();

      expect(conversation.activeAssistant, isNull);
      expect(conversation.assistantCount, 1);
      expect(
        conversation.messages.map((message) => message.text).toList(),
        ['hello', 'done'],
      );
    });

    test(
        'ChatDisplayState does not duplicate identity-less status-only running active turn',
        () {
      final startedAt = DateTime.parse('2026-01-01T00:00:02Z');

      final conversation = ChatDisplayState(
        chatId: 'chat-1',
        status: 'running',
        running: true,
        messages: [
          ProjectChatMessage(role: 'user', text: 'hello', seq: 1),
          ProjectChatMessage(
            role: 'assistant',
            text: '',
            createdAt: startedAt,
            seq: 2,
          ),
        ],
        activeTurn: ChatDisplayTurnState(
          startedAt: startedAt,
          status: 'running',
        ),
      ).toChatConversation();

      expect(conversation.activeAssistant, same(conversation.messages.last));
      expect(conversation.assistantCount, 1);
      expect(
        conversation.messages
            .where((message) => message.role == MessageRole.assistant),
        hasLength(1),
      );
    });

    test(
        'reconcileRefreshedChatInPlace keeps unacked prompt if absent from refresh',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.user(
          'still local prompt',
          startedAt: DateTime.parse('2026-01-01T00:00:05Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          '',
          turnDone: false,
          startedAt: DateTime.parse('2026-01-01T00:00:06Z'),
        ))
        ..busy = true;
      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.assistant(
          'streaming answer',
          turnDone: false,
          startedAt: DateTime.parse('2026-01-01T00:00:06Z'),
        ))
        ..busy = true
        ..status = 'running';

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      expect(
        existing.messages.map((message) => message.text).toList(),
        ['still local prompt', 'streaming answer'],
      );
      expect(existing.userCount, 1);
    });

    test(
        'reconcileRefreshedChatInPlace does not duplicate active prompt from running refresh',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.user(
          'fix the sidebar chat',
          startedAt: DateTime.parse('2026-01-01T00:00:10Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          '',
          turnDone: false,
          startedAt: DateTime.parse('2026-01-01T00:00:11Z'),
        ))
        ..busy = true;
      final refreshedAssistant = ChatMessage.assistant(
        'working on it',
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:02Z'),
      );
      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.user(
          'fix the sidebar chat',
          startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
        ))
        ..messages.add(refreshedAssistant)
        ..activeAssistant = refreshedAssistant
        ..busy = true
        ..status = 'running';

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      expect(existing.userCount, 1);
      expect(
        existing.messages.map((message) => message.text).toList(),
        ['fix the sidebar chat', 'working on it'],
      );
      expect(existing.messages.last.role, MessageRole.assistant);
    });

    test(
        'reconcileRefreshedChatInPlace prefers persisted prompt over local duplicate',
        () {
      final existing = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.user(
          'persist this prompt',
          startedAt: DateTime.parse('2026-01-01T00:00:10Z'),
        ))
        ..busy = true;
      final refreshed = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.user(
          'persist this prompt',
          id: 'msg-user-1',
          seq: 1,
          startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          'persisted answer',
          id: 'msg-assistant-1',
          seq: 2,
          startedAt: DateTime.parse('2026-01-01T00:00:02Z'),
        ));

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: false);

      expect(existing.userCount, 1);
      expect(existing.messages.first.id, 'msg-user-1');
      expect(
        existing.messages.map((message) => message.text).toList(),
        ['persist this prompt', 'persisted answer'],
      );
    });

    test(
        'reconcile merges display-state assistant into prompt-only running chat',
        () {
      final existing = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'why does the conversation only show my prompt?',
          startedAt: DateTime.parse('2026-01-01T00:00:10Z'),
        ));

      final refreshedAssistant = ChatMessage.assistant(
        'I am checking the background run and found the latest turn state.',
        id: 'msg-assistant-2',
        seq: 2,
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:12Z'),
      );
      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
        hasMoreBefore: true,
        totalBackendMessages: 2,
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'why does the conversation only show my prompt?',
          id: 'msg-user-1',
          seq: 1,
          startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
        ))
        ..messages.add(refreshedAssistant)
        ..activeAssistant = refreshedAssistant;

      final reconciled = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(reconciled, same(existing));
      expect(existing.busy, isTrue);
      expect(existing.status, 'running');
      expect(existing.userCount, 1);
      expect(existing.assistantCount, 1);
      expect(
        existing.messages.map((message) => message.text).toList(),
        [
          'why does the conversation only show my prompt?',
          'I am checking the background run and found the latest turn state.',
        ],
      );
      expect(existing.messages.first.id, 'msg-user-1');
      expect(existing.messages.first.seq, 1);
      expect(existing.activeAssistant, same(existing.messages.last));
    });

    test(
        'reconcile inserts refreshed active assistant when prompt-only chat has no assistant',
        () {
      final existing = ChatConversation(
        id: 'chat-active-turn',
        title: 'Running chat',
        status: 'running',
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'continue running in the background',
          startedAt: DateTime.parse('2026-01-01T00:00:10Z'),
        ));

      final refreshedAssistant = ChatMessage.assistant(
        'Still working from the background turn.',
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:11Z'),
      );
      final refreshed = ChatConversation(
        id: 'chat-active-turn',
        title: 'Running chat',
        status: 'running',
        hasMoreBefore: true,
        totalBackendMessages: 2,
      )
        ..busy = true
        ..messages.add(refreshedAssistant)
        ..activeAssistant = refreshedAssistant;

      reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(existing.userCount, 1);
      expect(existing.assistantCount, 1);
      expect(
        existing.messages.map((message) => message.text).toList(),
        [
          'continue running in the background',
          'Still working from the background turn.'
        ],
      );
      expect(existing.activeAssistant, same(existing.messages.last));
      expect(existing.hasMoreBefore, isTrue);
      expect(existing.totalBackendMessages, 2);
    });

    test(
        'reconcile keeps fuller running transcript when display state is truncated',
        () {
      final existing = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
        totalBackendMessages: 4,
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'original prompt',
          id: 'msg-1',
          seq: 1,
          startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          'original answer',
          id: 'msg-2',
          seq: 2,
          startedAt: DateTime.parse('2026-01-01T00:00:02Z'),
        ))
        ..messages.add(ChatMessage.user(
          'follow up',
          id: 'msg-3',
          seq: 3,
          startedAt: DateTime.parse('2026-01-01T00:00:03Z'),
        ));
      final activeAssistant = ChatMessage.assistant(
        'streaming tail',
        id: 'msg-4',
        seq: 4,
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
      );
      existing
        ..messages.add(activeAssistant)
        ..activeAssistant = activeAssistant;

      final refreshedAssistant = ChatMessage.assistant(
        'streaming tail plus backend update',
        id: 'msg-4',
        seq: 4,
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
      );
      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
        hasMoreBefore: true,
        totalBackendMessages: 4,
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'follow up',
          id: 'msg-3',
          seq: 3,
          startedAt: DateTime.parse('2026-01-01T00:00:03Z'),
        ))
        ..messages.add(refreshedAssistant)
        ..activeAssistant = refreshedAssistant;

      final reconciled = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(reconciled, same(existing));
      expect(
        reconciled.messages.map((message) => message.text).toList(),
        [
          'original prompt',
          'original answer',
          'follow up',
          'streaming tail plus backend update',
        ],
      );
      expect(reconciled.activeAssistant, same(reconciled.messages.last));
      expect(reconciled.hasMoreBefore, isTrue);
      expect(reconciled.totalBackendMessages, 4);
    });

    test(
        'reconcile keeps fuller active assistant when truncated display state has preview',
        () {
      final existing = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
        totalBackendMessages: 4,
      )..busy = true;
      existing.messages.addAll([
        ChatMessage.user(
          'original prompt',
          id: 'msg-1',
          seq: 1,
          startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
        ),
        ChatMessage.assistant(
          'original answer',
          id: 'msg-2',
          seq: 2,
          startedAt: DateTime.parse('2026-01-01T00:00:02Z'),
        ),
        ChatMessage.user(
          'follow up',
          id: 'msg-3',
          seq: 3,
          startedAt: DateTime.parse('2026-01-01T00:00:03Z'),
        ),
      ]);
      final fullActive = ChatMessage.assistant(
        'full streamed assistant response with important details that must not '
        'be replaced by a short web display-state preview',
        id: 'msg-4',
        seq: 4,
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
      );
      existing
        ..messages.add(fullActive)
        ..activeAssistant = fullActive;

      final truncatedActive = ChatMessage.assistant(
        'short preview',
        id: 'msg-4',
        seq: 4,
        turnDone: false,
        startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
      );
      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
        hasMoreBefore: true,
        totalBackendMessages: 4,
      )
        ..busy = true
        ..messages.add(ChatMessage.user(
          'follow up',
          id: 'msg-3',
          seq: 3,
          startedAt: DateTime.parse('2026-01-01T00:00:03Z'),
        ))
        ..messages.add(truncatedActive)
        ..activeAssistant = truncatedActive;

      reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(existing.messages, hasLength(4));
      expect(existing.activeAssistant, same(fullActive));
      expect(existing.messages.last, same(fullActive));
      expect(existing.messages.last.text, contains('important details'));
      expect(existing.messages.last.text, isNot('short preview'));
      expect(existing.hasMoreBefore, isTrue);
      expect(existing.totalBackendMessages, 4);
    });

    test('reconcile inserts newer display-state messages by backend sequence',
        () {
      final existing = ChatConversation(id: 'chat-running', title: 'Running')
        ..messages.add(ChatMessage.user(
          'first prompt',
          id: 'msg-1',
          seq: 1,
          startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          'first answer',
          id: 'msg-2',
          seq: 2,
          startedAt: DateTime.parse('2026-01-01T00:00:02Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          'fourth message already present',
          id: 'msg-4',
          seq: 4,
          startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
        ));

      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running',
        hasMoreBefore: true,
      )
        ..messages.add(ChatMessage.user(
          'third message arrives late',
          id: 'msg-3',
          seq: 3,
          startedAt: DateTime.parse('2026-01-01T00:00:03Z'),
        ))
        ..messages.add(ChatMessage.assistant(
          'fourth message updated',
          id: 'msg-4',
          seq: 4,
          startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
        ));

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      expect(
        existing.messages.map((message) => message.text).toList(),
        [
          'first prompt',
          'first answer',
          'third message arrives late',
          'fourth message updated',
        ],
      );
      expect(existing.messages.map((message) => message.seq).toList(),
          [1, 2, 3, 4]);
    });

    test('running cached chat can be selected even when summary count is ahead',
        () {
      final running = ChatConversation(id: 'chat-1', title: 'Chat')
        ..busy = true
        ..messages.add(ChatMessage.user('hello'))
        ..messages.add(ChatMessage.assistant(
          'streaming partial answer',
          turnDone: false,
        ));
      running.activeAssistant = running.messages.last;

      final historyRow = ProjectChatHistoryItem(
        chatId: 'chat-1',
        title: 'Chat',
        preview: 'backend has one more event projected',
        turnCount: 2,
        userCount: 1,
        assistantCount: 2,
        messageCount: 3,
        active: false,
        running: true,
        status: 'running',
      );

      // Opening project history no longer trusts cached/local transcripts; the
      // backend fetch path should be used because this local chat is behind the
      // sidebar summary.
      expect(
        chatConversationSatisfiesHistorySummary(running, historyRow),
        isFalse,
      );
    });

    test('completed live summary replaces stale saved running history row', () {
      final createdAt = DateTime.utc(2026, 7, 20, 12);
      final savedRunning = ProjectChatHistoryItem(
        chatId: 'chat-complete-cycle-running',
        sessionGroupId: 'chat-complete',
        title: 'Build the feature',
        preview: 'still streaming',
        turnCount: 1,
        userCount: 1,
        assistantCount: 0,
        messageCount: 1,
        active: false,
        running: true,
        status: 'running',
        createdAt: createdAt,
        updatedAt: createdAt.add(const Duration(seconds: 1)),
      );
      final completedSummary = ProjectChatHistoryItem(
        chatId: 'chat-complete',
        title: 'Build the feature',
        preview: 'done',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'ready',
        createdAt: createdAt,
        updatedAt: createdAt.add(const Duration(seconds: 2)),
      );

      final merged = mergeProjectChatHistory(
        local: [completedSummary],
        saved: [savedRunning],
      );

      expect(merged, hasLength(1));
      expect(merged.single.chatId, 'chat-complete');
      expect(merged.single.running, isFalse);
      expect(merged.single.status, 'ready');
      expect(merged.single.preview, 'done');
    });

    test('hydrate failure keeps existing running transcript intact', () {
      final running = ChatConversation(
        id: 'chat-fail',
        title: 'Chat',
        status: 'running',
      )
        ..busy = true
        ..messages.add(ChatMessage.user('keep this prompt'));
      final assistant = ChatMessage.assistant(
        'keep this partial answer',
        turnDone: false,
      );
      running
        ..messages.add(assistant)
        ..activeAssistant = assistant;

      applyChatHydrationFailureState(running, 'network failed');

      expect(running.busy, isTrue);
      expect(running.status, 'running');
      expect(running.activeAssistant, same(assistant));
      expect(
        running.messages.map((message) => message.text).toList(),
        ['keep this prompt', 'keep this partial answer'],
      );
    });

    test('history rows sort by saved updated time before creation time', () {
      final olderCreatedNewerSaved = ProjectChatHistoryItem(
        chatId: 'older-created-newer-saved',
        title: 'Older created',
        preview: 'saved later',
        turnCount: 1,
        userCount: 1,
        assistantCount: 0,
        messageCount: 1,
        active: false,
        running: false,
        status: 'ready',
        createdAt: DateTime.utc(2026, 5, 1),
        updatedAt: DateTime.utc(2026, 5, 18),
      );
      final newerCreatedOlderSaved = ProjectChatHistoryItem(
        chatId: 'newer-created-older-saved',
        title: 'Newer created',
        preview: 'saved earlier',
        turnCount: 1,
        userCount: 1,
        assistantCount: 0,
        messageCount: 1,
        active: false,
        running: false,
        status: 'ready',
        createdAt: DateTime.utc(2026, 5, 17),
        updatedAt: DateTime.utc(2026, 5, 17),
      );

      final sorted = sortProjectChatHistoryByCreatedDesc([
        newerCreatedOlderSaved,
        olderCreatedNewerSaved,
      ]);

      expect(sorted.map((item) => item.chatId), [
        'older-created-newer-saved',
        'newer-created-older-saved',
      ]);
    });

    test('hydrate failure shows failure notice when no transcript exists', () {
      final empty = ChatConversation(id: 'chat-fail', title: 'Chat');

      applyChatHydrationFailureState(empty, 'network failed');

      expect(empty.busy, isFalse);
      expect(empty.status, 'chat load failed');
      expect(empty.messages.single.role, MessageRole.assistant);
      expect(
        empty.messages.single.text,
        contains('chat load failed: network failed'),
      );
    });

    test('cached history conversation must satisfy saved assistant count', () {
      final cached = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.user('hello'));
      final historyRow = ProjectChatHistoryItem(
        chatId: 'chat-1',
        title: 'Chat',
        preview: 'done',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'ready',
      );

      expect(
        chatConversationSatisfiesHistorySummary(cached, historyRow),
        isFalse,
      );

      cached.messages.add(ChatMessage.assistant('done'));

      expect(
        chatConversationSatisfiesHistorySummary(cached, historyRow),
        isTrue,
      );
    });

    test('cached history conversation must satisfy saved message count', () {
      final cached = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.user('hello'))
        ..messages.add(ChatMessage.assistant('partial'));
      final historyRow = ProjectChatHistoryItem(
        chatId: 'chat-1',
        title: 'Chat',
        preview: 'third message exists in saved history',
        turnCount: 2,
        userCount: 0,
        assistantCount: 0,
        messageCount: 3,
        active: false,
        running: false,
        status: 'ready',
      );

      expect(
        chatConversationSatisfiesHistorySummary(cached, historyRow),
        isFalse,
      );
    });

    test('refresh does not preserve stale live state when backend is idle', () {
      final stale = ChatConversation(
        id: 'chat-1',
        title: 'Chat',
        status: 'running',
      )..busy = true;
      final staleAssistant = ChatMessage.assistant(
        'stale text',
        turnDone: false,
      );
      stale.messages.add(staleAssistant);
      stale.activeAssistant = staleAssistant;
      stale.activeTurnDone = Completer<void>();

      final refreshed = ChatConversation(
        id: 'chat-1',
        title: 'Chat',
        status: 'ready',
      );
      final refreshedAssistant = ChatMessage.assistant(
        'completed text',
        turnDone: false,
      );
      refreshed.messages.add(refreshedAssistant);
      refreshed.activeAssistant = refreshedAssistant;

      preserveLiveRuntimeStateForRefreshedChat(
        stale,
        refreshed,
        backendRunning: false,
      );

      expect(refreshed.busy, isFalse);
      expect(refreshed.status, 'ready');
      expect(refreshed.activeAssistant, isNull);
      expect(refreshed.activeTurnDone, isNull);
      expect(refreshed.hasLiveWork, isFalse);
      expect(refreshed.messages.single.turnDone, isTrue);
      expect(refreshed.messages.single.text, 'completed text');
    });

    test('reconcile keeps just-sent prompt when display state is briefly empty',
        () {
      final live = ChatConversation(
        id: 'chat-new-turn',
        title: 'New turn',
        status: 'running',
      )..busy = true;
      final user = ChatMessage.user('new prompt from composer');
      final assistant = ChatMessage.assistant('', turnDone: false);
      live.messages
        ..add(user)
        ..add(assistant);
      live.activeAssistant = assistant;
      live.activeTurnDone = Completer<void>();
      live.activeInput = 'new prompt from composer';

      // This mirrors the race after sending a prompt: the optimistic local turn
      // is visible immediately, but an opportunistic display-state refresh can
      // arrive before the backend has persisted/projected any messages yet and
      // may report idle/empty. The refresh must not blank the active chat or its
      // sidebar summary while the prompt is still unpersisted.
      final staleProjection = ChatConversation(
        id: 'chat-new-turn',
        title: 'New turn',
        status: 'ready',
      );

      final reconciled = reconcileRefreshedChatInPlace(
        live,
        staleProjection,
        backendRunning: false,
      );

      expect(reconciled, same(live));
      expect(reconciled.busy, isTrue);
      expect(reconciled.status, 'running');
      expect(reconciled.activeInput, 'new prompt from composer');
      expect(reconciled.activeAssistant, same(assistant));
      expect(
        reconciled.messages.map((message) => message.text).toList(),
        ['new prompt from composer', ''],
      );
      final summary = ConversationSummary.fromChat(reconciled, active: true);
      expect(summary.title, 'new prompt from composer');
      expect(summary.preview, 'new prompt from composer');
      expect(summary.running, isTrue);
    });

    test('refresh preserves live assistant state for running chats', () {
      final activeStartedAt = DateTime.parse('2026-01-01T00:00:04Z');
      final live = ChatConversation(
        id: 'chat-1',
        title: 'Build dashboard',
        status: 'using tools',
      )
        ..busy = true
        ..activeInput = 'Continue live dashboard work'
        ..activeTurnDone = Completer<void>();
      live.messages.add(ChatMessage.user('Please build the dashboard'));
      live.messages.add(ChatMessage.assistant('Dashboard plan is ready.'));
      final liveAssistant = ChatMessage.assistant(
        '',
        turnDone: false,
        startedAt: activeStartedAt,
      )..appendText('Live response still streaming.');
      live.messages.add(liveAssistant);
      live.activeAssistant = liveAssistant;
      live.toolFeed.add(RuntimeTool(
        id: 'tool-live',
        name: 'bash',
        input: '{"command":"date"}',
        output: '',
        isError: false,
        running: true,
      ));

      final refreshed = ChatDisplayState(
        chatId: 'chat-1',
        status: 'running',
        running: true,
        messages: [
          ProjectChatMessage(
            role: 'user',
            text: 'Please build the dashboard',
          ),
          ProjectChatMessage(
            role: 'assistant',
            text: 'Dashboard plan is ready.',
          ),
        ],
        activeTurn: ChatDisplayTurnState(
          startedAt: activeStartedAt,
          status: 'running',
        ),
      ).toChatConversation(title: 'Build dashboard');
      final refreshedPlaceholder = refreshed.activeAssistant;

      preserveLiveRuntimeStateForRefreshedChat(live, refreshed);

      expect(refreshed.busy, isTrue);
      expect(refreshed.status, 'using tools');
      expect(refreshed.activeInput, 'Continue live dashboard work');
      expect(refreshed.activeAssistant, same(liveAssistant));
      expect(refreshed.messages, contains(same(liveAssistant)));
      expect(refreshed.messages, isNot(contains(same(refreshedPlaceholder))));
      expect(refreshed.activeAssistant?.text, 'Live response still streaming.');
      expect(refreshed.toolFeed.single.id, 'tool-live');
    });

    test('refresh reconciles a live chat without replacing stream owner', () {
      final turnDone = Completer<void>();
      final live = ChatConversation(
        id: 'chat-identity',
        title: 'Live chat',
        status: 'running',
      )
        ..busy = true
        ..activeTurnDone = turnDone;
      final assistant = ChatMessage.assistant('Streaming', turnDone: false);
      final runningTool = RuntimeTool(
        id: 'tool-live',
        name: 'terminal',
        input: '{"command":"test"}',
        output: '',
        isError: false,
        running: true,
      );
      assistant.upsertTool(runningTool);
      live.messages.add(assistant);
      live.toolFeed.add(runningTool);
      live.activeAssistant = assistant;

      final fetched = ChatConversation(
        id: 'chat-identity',
        title: 'Live chat',
        status: 'running',
      )..messages.add(ChatMessage.user('Persisted prompt'));

      final reconciled = reconcileRefreshedChatInPlace(live, fetched);

      expect(reconciled, same(live));
      expect(reconciled.busy, isTrue);
      expect(reconciled.activeTurnDone, same(turnDone));
      expect(reconciled.activeAssistant, same(assistant));
      expect(reconciled.messages, contains(same(assistant)));

      markConversationRuntimeIdle(live);
      expect(reconciled.hasLiveWork, isFalse);
      expect(reconciled.status, 'ready');
      expect(reconciled.activeAssistant, isNull);
      expect(assistant.turnDone, isTrue);
      expect(assistant.tools.values.every((tool) => !tool.running), isTrue);
      expect(reconciled.toolFeed.every((tool) => !tool.running), isTrue);
    });

    test(
        'reconcile preserves a local-only user prompt that the backend '
        'projection has not persisted yet', () {
      // Reproduces the "switching chats loses the user prompt" race: a user
      // prompt is added to chat.messages the instant a turn starts streaming,
      // before the backend assigns it a seq/id. A display-state refresh fired
      // by switching away and back (or by a turn ending) must not wipe it while
      // the backend projection still lacks it.
      final live = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
      )..busy = true;
      final userPrompt = ChatMessage.user('refactor the parser');
      final assistant = ChatMessage.assistant('Working on it', turnDone: false);
      live.messages
        ..add(userPrompt)
        ..add(assistant);
      live.activeAssistant = assistant;

      // Backend projection that has NOT yet persisted the user prompt — it only
      // knows about an earlier assistant message.
      final fetched =
          ChatConversation(id: 'chat-running', title: 'Running chat')
            ..messages.add(ChatMessage.assistant('earlier reply', seq: 1));

      final reconciled = reconcileRefreshedChatInPlace(
        live,
        fetched,
        backendRunning: true,
      );

      expect(reconciled, same(live));
      // The un-acked user prompt must survive the wipe-and-replace.
      expect(
        reconciled.messages.any((m) =>
            m.role == MessageRole.user && m.text == 'refactor the parser'),
        isTrue,
      );
      // The live assistant message must still be present too.
      expect(reconciled.messages, contains(same(assistant)));
    });

    test(
        'reconcile keeps fuller running transcript when display-state refresh '
        'is truncated', () {
      final existing = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'running',
        totalBackendMessages: 5,
      )
        ..busy = true
        ..hasMoreBefore = false;
      final activeAssistant = ChatMessage.assistant(
        'live response still streaming',
        turnDone: false,
        seq: 5,
      );
      existing.messages
        ..add(ChatMessage.user('first prompt', seq: 1))
        ..add(ChatMessage.assistant('first answer', seq: 2))
        ..add(ChatMessage.user('second prompt', seq: 3))
        ..add(ChatMessage.assistant('second answer', seq: 4))
        ..add(activeAssistant);
      existing.activeAssistant = activeAssistant;

      // A bounded display-state refresh may only contain the tail window while
      // the chat is running. It should update the active assistant/status, not
      // make older visible messages disappear from the main chat.
      final refreshedActive = ChatMessage.assistant(
        'live response still streaming plus more text',
        turnDone: false,
        seq: 5,
      );
      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        status: 'reasoning',
        hasMoreBefore: true,
        totalBackendMessages: 5,
      )
        ..busy = true
        ..messages.addAll([
          ChatMessage.user('second prompt', seq: 3),
          ChatMessage.assistant('second answer', seq: 4),
          refreshedActive,
        ])
        ..activeAssistant = refreshedActive;

      final reconciled = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(reconciled, same(existing));
      expect(
        reconciled.messages.map((message) => message.text).toList(),
        [
          'first prompt',
          'first answer',
          'second prompt',
          'second answer',
          'live response still streaming plus more text',
        ],
      );
      expect(reconciled.activeAssistant, same(refreshedActive));
      expect(reconciled.status, 'reasoning');
      expect(reconciled.busy, isTrue);
      expect(reconciled.hasMoreBefore, isTrue);
    });

    test(
        'reconcile does not duplicate a user prompt once the backend has '
        'persisted it', () {
      final live = ChatConversation(id: 'chat-running', title: 'Running chat')
        ..busy = true;
      // Local-only prompt still un-acked in the live chat.
      final localPrompt = ChatMessage.user('ship the feature');
      live.messages.add(localPrompt);
      live.activeAssistant =
          ChatMessage.assistant('streaming', turnDone: false);

      // Backend now returns the same prompt with a seq assigned.
      final persistedPrompt = ChatMessage.user('ship the feature', seq: 2);
      final fetched =
          ChatConversation(id: 'chat-running', title: 'Running chat')
            ..messages.add(persistedPrompt);

      final reconciled = reconcileRefreshedChatInPlace(
        live,
        fetched,
        backendRunning: true,
      );

      final userMessages = reconciled.messages
          .where(
              (m) => m.role == MessageRole.user && m.text == 'ship the feature')
          .toList();
      expect(userMessages.length, 1);
      // The persisted (seq-bearing) copy wins; the local-only one is dropped.
      expect(userMessages.single.seq, 2);
    });
  });

  group('chat thinking metadata', () {
    test('ChatMessage.user stores optional thinking mode metadata', () {
      final general = ChatMessage.user('hello');
      expect(general.thinkingMode, ChatThinkingMode.general);
      expect(general.hasExplicitThinkingMode, isFalse);

      final coding = ChatMessage.user(
        'build it',
        thinkingMode: ChatThinkingMode.coding,
        hasExplicitThinkingMode: true,
      );
      expect(coding.thinkingMode, ChatThinkingMode.coding);
      expect(coding.hasExplicitThinkingMode, isTrue);
    });

    test('QueuedChatInput carries thinking mode for pending turns', () {
      final queued = QueuedChatInput(
        id: 1,
        input: 'code',
        displayText: 'code',
        attachments: const [],
        turnEconomyMode: 'balanced',
        turnMode: 'chat',
        modelRoute: ChatModelRoute.empty,
        thinkingMode: ChatThinkingMode.precise,
      );

      expect(queued.thinkingMode, ChatThinkingMode.precise);
    });
  });

  group('plugin rich media models', () {
    test('parses tool display metadata for supported media kinds', () {
      final audio = ToolDisplayMetadata.fromJson({
        'kind': 'audio',
        'source': '/tmp/result.wav',
        'mimeType': 'audio/wav',
        'title': 'Generated speech',
        'rendererId': 'voice.playback',
        'description': 'Audio generated by an MCP plugin',
        'thumbnail': '/tmp/thumb.png',
        'metadata': {'durationMs': 1200},
      });

      expect(audio, isNotNull);
      expect(audio!.kind, PluginRichMediaKind.audio);
      expect(audio.source, '/tmp/result.wav');
      expect(audio.mimeType, 'audio/wav');
      expect(audio.title, 'Generated speech');
      expect(audio.rendererId, 'voice.playback');
      expect(audio.description, contains('MCP plugin'));
      expect(audio.thumbnail, '/tmp/thumb.png');
      expect(audio.metadata['durationMs'], 1200);

      expect(
        ToolDisplayMetadata.fromJson({'kind': 'video', 'source': '/tmp/v.mp4'})!
            .kind,
        PluginRichMediaKind.video,
      );
      expect(
        ToolDisplayMetadata.fromJson({'kind': 'image', 'source': '/tmp/i.png'})!
            .kind,
        PluginRichMediaKind.image,
      );
    });

    test('rejects unsupported display kinds and blank sources', () {
      expect(
        ToolDisplayMetadata.fromJson(
            {'kind': 'scorecard', 'source': '/tmp/a.json'}),
        isNull,
      );
      expect(
        ToolDisplayMetadata.fromJson({'kind': 'audio', 'source': '   '}),
        isNull,
      );
    });

    test('classifies accepted and rejected media sources', () {
      expect(classifyPluginRichMediaSource('/tmp/result.wav'),
          PluginRichMediaSourceType.localPath);
      expect(classifyPluginRichMediaSource('relative/result.wav'),
          PluginRichMediaSourceType.localPath);
      expect(classifyPluginRichMediaSource('http://example.test/result.png'),
          PluginRichMediaSourceType.remoteUrl);
      expect(classifyPluginRichMediaSource('https://example.test/result.mp4'),
          PluginRichMediaSourceType.remoteUrl);
      expect(classifyPluginRichMediaSource('javascript:alert(1)'),
          PluginRichMediaSourceType.unsupported);
      expect(classifyPluginRichMediaSource('data:image/png;base64,abc'),
          PluginRichMediaSourceType.unsupported);
      expect(classifyPluginRichMediaSource('file:///tmp/result.wav'),
          PluginRichMediaSourceType.unsupported);
    });

    test('resolves approved rich result with provenance and capability', () {
      final display = ToolDisplayMetadata.fromJson({
        'kind': 'audio',
        'source': '/tmp/result.wav',
        'mimeType': 'audio/wav',
        'title': 'Voice result',
        'rendererId': 'voice.playback',
      })!;
      const provenance = PluginToolProvenance(
        pluginId: 'voice-mcp',
        serverName: 'voice-mcp',
        toolName: 'voice_generate',
      );
      const capability = PluginDisplayCapability(
        pluginId: 'voice-mcp',
        serverName: 'voice-mcp',
        toolName: 'voice_generate',
        kinds: {PluginRichMediaKind.audio},
        rendererIds: {'voice.playback'},
        allowLocalFiles: true,
        allowRemoteUrls: false,
      );

      final result = resolvePluginRichResult(
        display: display,
        provenance: provenance,
        capabilities: const [capability],
        rawOutput: '{"display":{"kind":"audio"}}',
      );

      expect(result.status, PluginRichMediaStatus.ready);
      expect(result.display.kind, PluginRichMediaKind.audio);
      expect(result.provenance.pluginId, 'voice-mcp');
      expect(result.sourceType, PluginRichMediaSourceType.localPath);
      expect(result.rawOutput, contains('display'));
    });

    test('blocks rich result without trusted provenance', () {
      final display = ToolDisplayMetadata.fromJson({
        'kind': 'image',
        'source': '/tmp/result.png',
      })!;

      final result = resolvePluginRichResult(
        display: display,
        provenance: PluginToolProvenance.empty,
        capabilities: const [
          PluginDisplayCapability(
            pluginId: 'image-mcp',
            serverName: 'image-mcp',
            toolName: 'render_image',
            kinds: {PluginRichMediaKind.image},
            allowLocalFiles: true,
            allowRemoteUrls: true,
          ),
        ],
        rawOutput: '{}',
      );

      expect(result.status, PluginRichMediaStatus.blocked);
      expect(result.blockReason, contains('provenance'));
    });

    test('enforces kind, renderer id, and source policy', () {
      const provenance = PluginToolProvenance(
        pluginId: 'voice-mcp',
        serverName: 'voice-mcp',
        toolName: 'voice_generate',
      );
      const capability = PluginDisplayCapability(
        pluginId: 'voice-mcp',
        serverName: 'voice-mcp',
        toolName: 'voice_generate',
        kinds: {PluginRichMediaKind.audio},
        rendererIds: {'voice.playback'},
        allowLocalFiles: true,
        allowRemoteUrls: false,
      );

      final wrongKind = resolvePluginRichResult(
        display: ToolDisplayMetadata.fromJson({
          'kind': 'video',
          'source': '/tmp/result.mp4',
        })!,
        provenance: provenance,
        capabilities: const [capability],
        rawOutput: '{}',
      );
      expect(wrongKind.status, PluginRichMediaStatus.unsupported);

      final wrongRenderer = resolvePluginRichResult(
        display: ToolDisplayMetadata.fromJson({
          'kind': 'audio',
          'source': '/tmp/result.wav',
          'rendererId': 'other.renderer',
        })!,
        provenance: provenance,
        capabilities: const [capability],
        rawOutput: '{}',
      );
      expect(wrongRenderer.status, PluginRichMediaStatus.blocked);

      final remoteDisallowed = resolvePluginRichResult(
        display: ToolDisplayMetadata.fromJson({
          'kind': 'audio',
          'source': 'https://example.test/result.wav',
          'rendererId': 'voice.playback',
        })!,
        provenance: provenance,
        capabilities: const [capability],
        rawOutput: '{}',
      );
      expect(remoteDisallowed.status, PluginRichMediaStatus.blocked);
    });

    test('runtime tool parses display metadata and plugin provenance', () {
      final tool = RuntimeTool.fromJson({
        'id': 'tool-1',
        'name': 'voice_generate',
        'input': '{}',
        'output': jsonEncode({
          'status': 'ok',
          'display': {
            'kind': 'audio',
            'source': '/tmp/result.wav',
            'mimeType': 'audio/wav',
            'title': 'Generated voice',
          },
        }),
        'pluginId': 'voice-mcp',
        'serverName': 'voice-mcp',
        'toolName': 'voice_generate',
        'running': false,
      });

      expect(tool.displayMetadata, isNotNull);
      expect(tool.displayMetadata!.kind, PluginRichMediaKind.audio);
      expect(tool.provenance.pluginId, 'voice-mcp');
      expect(tool.provenance.serverName, 'voice-mcp');
      expect(tool.provenance.toolName, 'voice_generate');
    });

    test('runtime tool accepts display and provenance from nested aliases', () {
      final tool = RuntimeTool.fromJson({
        'id': 'tool-2',
        'name': 'render_image',
        'output': '{}',
        'display': {
          'kind': 'image',
          'source': '/tmp/result.png',
        },
        'plugin': {'id': 'image-mcp'},
        'mcp': {'server': 'image-mcp'},
        'tool': {'name': 'render_image'},
      });

      expect(tool.displayMetadata!.kind, PluginRichMediaKind.image);
      expect(tool.provenance.pluginId, 'image-mcp');
      expect(tool.provenance.serverName, 'image-mcp');
      expect(tool.provenance.toolName, 'render_image');
    });

    test('merge and summary preserve display metadata and provenance', () {
      final previous = RuntimeTool.fromJson({
        'id': 'tool-3',
        'name': 'voice_generate',
        'output': jsonEncode({
          'display': {'kind': 'audio', 'source': '/tmp/result.wav'}
        }),
        'pluginId': 'voice-mcp',
        'serverName': 'voice-mcp',
        'toolName': 'voice_generate',
      });
      final incoming = RuntimeTool.fromJson({
        'id': 'tool-3',
        'name': 'voice_generate',
        'running': false,
      });

      final merged = mergeRuntimeTool(previous, incoming);
      expect(merged.displayMetadata, isNotNull);
      expect(merged.provenance.pluginId, 'voice-mcp');

      final summary = merged.summaryOnly();
      expect(summary.displayMetadata, isNotNull);
      expect(summary.provenance.toolName, 'voice_generate');
    });

    test('parses plugin display capability from tool metadata', () {
      final capability = PluginDisplayCapability.fromJson({
        'pluginId': 'voice-mcp',
        'serverName': 'voice-mcp',
        'name': 'voice_generate',
        'display': {
          'kinds': ['audio'],
          'rendererIds': ['voice.playback'],
          'allowLocalFiles': true,
          'allowRemoteUrls': false,
        },
      });

      expect(capability, isNotNull);
      expect(capability!.pluginId, 'voice-mcp');
      expect(capability.serverName, 'voice-mcp');
      expect(capability.toolName, 'voice_generate');
      expect(capability.kinds, {PluginRichMediaKind.audio});
      expect(capability.rendererIds, {'voice.playback'});
      expect(capability.allowLocalFiles, isTrue);
      expect(capability.allowRemoteUrls, isFalse);
    });
  });

  group('pronunciation MCP chat hook', () {
    test('detects pronunciation-mcp mentions only before audio is attached',
        () {
      expect(
        shouldRequestPronunciationMcpRecording(
          'please use pronunciation-mcp to check my pronunciation',
          const [],
        ),
        isTrue,
      );
      expect(
        shouldRequestPronunciationMcpRecording(
          'please use pronunciation-mcp to check my pronunciation',
          [ChatAttachment.fromPath('/tmp/voice.wav')],
        ),
        isFalse,
      );
      expect(
        shouldRequestPronunciationMcpRecording('regular chat', const []),
        isFalse,
      );
    });

    test('builds a pronunciation_check-directed prompt with expected text', () {
      final prompt = pronunciationMcpPromptForRecording(
        'pronunciation-mcp check phrase: hello taste code',
        audioPath: '/tmp/tastecode_voice.wav',
      );

      expect(prompt, contains('Use the pronunciation-mcp MCP server now.'));
      expect(prompt, contains('Call pronunciation_check with:'));
      expect(prompt, contains('- audio_path: /tmp/tastecode_voice.wav'));
      expect(prompt, contains('- content_type: audio/wav'));
      expect(prompt, contains('- expected_text: hello taste code'));
      expect(prompt, contains('score'));
    });
  });

  group('project chat history sidebar merge', () {
    ProjectChatHistoryItem historyItem({
      required String chatId,
      String? sessionGroupId,
      required String title,
      bool active = false,
      bool running = false,
      String? preview,
      int turnCount = 1,
      int userCount = 1,
      int assistantCount = 1,
      int messageCount = 2,
      DateTime? createdAt,
      DateTime? updatedAt,
    }) {
      return ProjectChatHistoryItem(
        chatId: chatId,
        sessionGroupId: sessionGroupId,
        title: title,
        preview: preview ?? title,
        turnCount: turnCount,
        userCount: userCount,
        assistantCount: assistantCount,
        messageCount: messageCount,
        active: active,
        running: running,
        status: running ? 'running' : 'ready',
        createdAt: createdAt ?? DateTime(2026, 1, 1),
        updatedAt: updatedAt ?? createdAt ?? DateTime(2026, 1, 1),
      );
    }

    test('dedupes duplicated local aliases before merging saved history', () {
      final canonicalLocal = historyItem(
        chatId: 'chat-local-family',
        title: 'Canonical local row',
        active: true,
        updatedAt: DateTime(2026, 1, 3),
      );
      final rotatedLocal = historyItem(
        chatId: 'chat-local-family.r0001.jsonl',
        sessionGroupId: 'chat-local-family.r0001',
        title: 'Rotated duplicate local row',
        updatedAt: DateTime(2026, 1, 2),
      );

      final merged = mergeProjectChatHistory(
        local: [canonicalLocal, rotatedLocal],
        saved: const [],
      );

      expect(merged, hasLength(1));
      expect(merged.single.chatId, 'chat-local-family');
      expect(merged.single.title, 'Canonical local row');
      expect(merged.single.active, isTrue);
    });

    test('orders rapid local new chats by numeric id when timestamps tie', () {
      final first = historyItem(
        chatId: 'local-1770000000000000-9',
        title: 'First rapid chat',
        createdAt: DateTime(2026, 1, 1),
      );
      final second = historyItem(
        chatId: 'local-1770000000000000-10',
        title: 'Second rapid chat',
        createdAt: DateTime(2026, 1, 1),
      );

      final merged = mergeProjectChatHistory(
        local: [first, second],
        saved: const [],
      );

      expect(merged.map((item) => item.chatId), [
        'local-1770000000000000-10',
        'local-1770000000000000-9',
      ]);
    });

    test('keeps sidebar order by saved update time instead of chat creation',
        () {
      final olderCreatedButRecentlyUpdated = historyItem(
        chatId: 'older-running-chat',
        title: 'Older running chat',
        running: true,
        createdAt: DateTime(2026, 1, 1),
        updatedAt: DateTime(2026, 1, 10),
      );
      final newerCreatedButOlderActivity = historyItem(
        chatId: 'newer-created-chat',
        title: 'Newer created chat',
        createdAt: DateTime(2026, 1, 9),
        updatedAt: DateTime(2026, 1, 9),
      );

      final merged = mergeProjectChatHistory(
        local: [newerCreatedButOlderActivity],
        saved: [olderCreatedButRecentlyUpdated],
      );

      expect(merged.map((item) => item.chatId), [
        'older-running-chat',
        'newer-created-chat',
      ]);
      expect(merged.first.running, isTrue);
    });

    test('moves rows to the top when chat activity updates', () {
      final first = historyItem(
        chatId: 'newest-chat',
        title: 'Newest chat',
        createdAt: DateTime(2026, 1, 3),
        updatedAt: DateTime(2026, 1, 3),
      );
      final second = historyItem(
        chatId: 'middle-chat',
        title: 'Middle chat',
        createdAt: DateTime(2026, 1, 2),
        updatedAt: DateTime(2026, 1, 2),
      );
      final third = historyItem(
        chatId: 'oldest-chat',
        title: 'Oldest chat',
        createdAt: DateTime(2026, 1, 1),
        updatedAt: DateTime(2026, 1, 1),
      );

      final after = mergeProjectChatHistory(
        local: [
          first,
          second,
          third.copyWith(
            active: true,
            running: true,
            status: 'running',
            updatedAt: DateTime(2026, 1, 10),
          ),
        ],
        saved: const [],
      ).map((item) => item.chatId).toList();

      expect(after, [
        'oldest-chat',
        'newest-chat',
        'middle-chat',
      ]);
    });

    test('dedupes saved history aliases of local chats', () {
      final local = historyItem(
        chatId: 'chat-123',
        title: 'Fix sidebar duplicate chat history',
        active: true,
        updatedAt: DateTime(2026, 1, 2),
      );
      final savedAlias = historyItem(
        chatId: 'chat-123.jsonl',
        sessionGroupId: 'session-group-123',
        title: 'Fix sidebar duplicate chat history',
        updatedAt: DateTime(2026, 1, 3),
      );

      final merged = mergeProjectChatHistory(
        local: [local],
        saved: [savedAlias],
      );

      expect(merged, hasLength(1));
      expect(merged.single.chatId, 'chat-123');
      expect(merged.single.active, isTrue);
    });

    test('suppresses saved snapshot of active running local chat', () {
      final createdAt = DateTime(2026, 1, 1, 12);
      final local = historyItem(
        chatId: 'local-1770000000000000-1',
        title: 'Build the sidebar release flow',
        preview: 'Build the sidebar release flow',
        active: true,
        running: true,
        turnCount: 1,
        userCount: 1,
        assistantCount: 0,
        messageCount: 1,
        createdAt: createdAt,
        updatedAt: createdAt.add(const Duration(seconds: 20)),
      );
      final savedSnapshot = historyItem(
        chatId: 'chat-server-abc',
        title: 'Build the sidebar release flow and polish onboarding',
        preview: 'Build the sidebar release flow and polish onboarding',
        running: true,
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        createdAt: createdAt.add(const Duration(seconds: 3)),
        updatedAt: createdAt.add(const Duration(seconds: 25)),
      );

      final merged = mergeProjectChatHistory(
        local: [local],
        saved: [savedSnapshot],
      );

      expect(merged, hasLength(1));
      expect(merged.single.chatId, 'local-1770000000000000-1');
      expect(merged.single.active, isTrue);
      expect(merged.single.running, isTrue);
    });

    test('dedupes local and durable mirrors from the same local summary list',
        () {
      final createdAt = DateTime(2026, 1, 1, 12);
      final local = historyItem(
        chatId: 'local-1770000000000000-1',
        title: 'Implement duplicate sidebar chat history fix',
        preview: 'Implement duplicate sidebar chat history fix',
        active: true,
        running: true,
        turnCount: 1,
        userCount: 1,
        assistantCount: 0,
        messageCount: 1,
        createdAt: createdAt,
        updatedAt: createdAt.add(const Duration(seconds: 20)),
      );
      final durableMirror = historyItem(
        chatId: 'chat-server-abc',
        title: 'Implement duplicate sidebar chat history fix',
        preview: 'Implement duplicate sidebar chat history fix and add tests',
        running: true,
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        createdAt: createdAt.add(const Duration(seconds: 2)),
        updatedAt: createdAt.add(const Duration(seconds: 25)),
      );

      final merged = mergeProjectChatHistory(
        local: [local, durableMirror],
        saved: const [],
      );

      expect(merged, hasLength(1));
      expect(merged.single.chatId, local.chatId);
      expect(merged.single.active, isTrue);
      expect(merged.single.running, isTrue);
    });

    test('keeps unrelated running saved chat with different timing', () {
      final local = historyItem(
        chatId: 'local-1770000000000000-1',
        title: 'Build the sidebar release flow',
        active: true,
        running: true,
        createdAt: DateTime(2026, 1, 1, 12),
      );
      final saved = historyItem(
        chatId: 'chat-server-other',
        title: 'Build the sidebar release flow',
        running: true,
        createdAt: DateTime(2026, 1, 1, 13),
      );

      final merged = mergeProjectChatHistory(
        local: [local],
        saved: [saved],
      );

      expect(merged, hasLength(2));
    });
  });

  test('done event exposes nested result turn summary', () {
    final event = RuntimeEvent.fromJson({
      'type': 'done',
      'result': {
        'output': 'Done',
        'context': {'used': 1, 'max': 10},
        'turnSummary': {
          'changedFiles': [
            {'path': 'lib/generated.dart', 'added': 12, 'removed': 3},
          ],
          'gitDiff': 'diff --git a/lib/generated.dart b/lib/generated.dart\n'
              '--- a/lib/generated.dart\n'
              '+++ b/lib/generated.dart\n'
              '@@ -1 +1 @@\n'
              '-old\n'
              '+new\n',
        },
      },
    });

    final summary = event.turnSummary;
    expect(summary, isNotNull);
    expect(summary!.changedFiles.single.path, 'lib/generated.dart');
    expect(summary.changedFiles.single.added, 12);
    expect(summary.changedFiles.single.removed, 3);
    expect(event.result?.turnSummary?.changedFiles.single.path,
        'lib/generated.dart');
  });

  group('RuntimeEvent.fromSseFrame [DONE] marker handling', () {
    test('parses [DONE] as a done event, not as spurious text', () {
      // vLLM / OpenAI-compatible SSE streams send data: [DONE] as the
      // terminal frame. It is NOT valid JSON — the parser must skip it
      // gracefully rather than creating a spurious text event.
      final event = RuntimeEvent.fromSseFrame('data: [DONE]\n');

      expect(event.type, 'done');
      // Ensure no 'text' field was set — the catch fallback with text
      // would have produced type '' and text '[DONE]'
      expect(event.text, isEmpty);
    });

    test('parses [DONE] with surrounding whitespace', () {
      final event = RuntimeEvent.fromSseFrame('data:  [DONE]  \n');

      expect(event.type, 'done');
      expect(event.text, isEmpty);
    });

    test('parses [DONE] as the only data line in multi-line frame', () {
      final event = RuntimeEvent.fromSseFrame(
        'event: done\n'
        'data: [DONE]\n',
      );

      expect(event.type, 'done');
      expect(event.text, isEmpty);
    });

    test(
        'normalizes OpenAI-compatible reasoning_content chunks to reasoning events',
        () {
      final event = RuntimeEvent.fromSseFrame(
        'data: ${jsonEncode({
              'id': 'chatcmpl-reasoning',
              'object': 'chat.completion.chunk',
              'choices': [
                {
                  'index': 0,
                  'delta': {
                    'role': 'assistant',
                    'reasoning_content': 'I should inspect the code first.',
                  },
                  'finish_reason': null,
                },
              ],
            })}',
      );

      expect(event.type, 'reasoning');
      expect(event.reasoning, 'I should inspect the code first.');
      expect(event.text, 'I should inspect the code first.');
    });

    test('normalizes OpenAI-compatible thinking chunks to reasoning events',
        () {
      final event = RuntimeEvent.fromSseFrame(
        'data: ${jsonEncode({
              'id': 'chatcmpl-thinking',
              'object': 'chat.completion.chunk',
              'choices': [
                {
                  'index': 0,
                  'delta': {
                    'thinking': 'Working through the plan.',
                  },
                  'finish_reason': null,
                },
              ],
            })}',
      );

      expect(event.type, 'reasoning');
      expect(event.reasoning, 'Working through the plan.');
      expect(event.text, 'Working through the plan.');
    });

    test('normalizes reasoning-only finish chunks before done chunks', () {
      final event = RuntimeEvent.fromSseFrame(
        'data: ${jsonEncode({
              'id': 'chatcmpl-reasoning-finish',
              'object': 'chat.completion.chunk',
              'choices': [
                {
                  'index': 0,
                  'delta': {
                    'reasoning_content': 'Final hidden note.',
                  },
                  'finish_reason': 'stop',
                },
              ],
            })}',
      );

      expect(event.type, 'reasoning');
      expect(event.reasoning, 'Final hidden note.');
      expect(event.finishReason, 'stop');
    });

    test('does not interfere with normal JSON data frames', () {
      final event = RuntimeEvent.fromSseFrame(
        'data: {"type":"text","text":"Hello world"}\n',
      );

      expect(event.type, 'text');
      expect(event.text, 'Hello world');
    });

    test('does not interfere with data frames that happen to contain [DONE]',
        () {
      // Valid JSON that includes the literal string [DONE] must still parse.
      final event = RuntimeEvent.fromSseFrame(
        'data: {"type":"text","text":"Marked as [DONE]"}\n',
      );

      expect(event.type, 'text');
      expect(event.text, 'Marked as [DONE]');
    });
  });

  group('team monitor workforce events', () {
    test('parses raw monitor SSE agent events as workforce deltas', () {
      final event = RuntimeEvent.fromSseFrame(
        'event: agent.activity_changed\n'
        'data: {"type":"agent.activity_changed","team_id":"team-1","agent_id":"agent-1","timestamp":"2026-05-26T12:00:00Z","payload":{"activity":"editing runtime_models.dart","responsibility":"ui","model":"gpt-5.1"}}\n',
      );

      expect(event.type, 'agent.activity_changed');
      final workforce = event.workforce;
      expect(workforce, isNotNull);
      expect(workforce!.source, 'team-monitor');
      expect(workforce.agents, hasLength(1));
      expect(workforce.agents.single.agentId, 'agent-1');
      expect(workforce.agents.single.teamId, 'team-1');
      expect(workforce.agents.single.status, 'running');
      expect(workforce.agents.single.displayActivity,
          'editing runtime_models.dart');
      expect(workforce.agents.single.laneEvents.single.name,
          'agent.activity_changed');
    });

    test('child agent status delta keeps sibling child cards visible', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..busy = true
        ..activeAssistant = (ChatMessage.assistant('')
          ..workforce = RuntimeWorkforce.fromJson({
            'source': 'team_create',
            'teams': [
              {
                'teamId': 'team-1',
                'name': 'Team 1',
                'status': 'running',
                'agents': [
                  {
                    'agentId': 'agent-1',
                    'teamId': 'team-1',
                    'name': 'Builder',
                    'status': 'queued',
                  },
                  {
                    'agentId': 'agent-2',
                    'teamId': 'team-1',
                    'name': 'Reviewer',
                    'status': 'queued',
                  },
                ],
              },
            ],
          }));

      final delta = RuntimeWorkforce.fromJson({
        'source': 'team-monitor',
        'agents': [
          {
            'agentId': 'agent-1',
            'teamId': 'team-1',
            'name': 'Builder',
            'status': 'running',
            'activity': 'editing files',
          },
        ],
      });

      final scoped = scopedWorkforceForChatUpdate(
        chat: chat,
        workforce: delta,
      );

      expect(scoped.teams, hasLength(1));
      expect(scoped.agents, isEmpty);
      expect(scoped.teams.single.agents.map((agent) => agent.agentId),
          ['agent-1', 'agent-2']);
      expect(scoped.teams.single.agents.first.status, 'running');
      expect(scoped.teams.single.agents.last.status, 'queued');
    });

    test('parses raw monitor SSE team events as workforce deltas', () {
      final event = RuntimeEvent.fromSseFrame(
        'event: team.completed\n'
        'data: {"type":"team.completed","team_id":"team-1","timestamp":"2026-05-26T12:00:00Z","payload":{"summary":"merged 2 branches"}}\n',
      );

      final workforce = event.workforce;
      expect(workforce, isNotNull);
      expect(workforce!.teams, hasLength(1));
      expect(workforce.teams.single.teamId, 'team-1');
      expect(workforce.teams.single.status, 'completed');
      expect(workforce.teams.single.orchestration.displayText,
          'merged 2 branches');

      final report = workforceCompletionReport(workforce);
      expect(report, contains('## Team agent report'));
      expect(report, contains('All 1 team completed.'));
      expect(report, contains('merged 2 branches'));
    });

    test('team completed monitor summary becomes coordinator result report',
        () {
      final event = RuntimeEvent.fromSseFrame(
        'event: team.completed\n'
        'data: {"type":"team.completed","team_id":"team-1","timestamp":"2026-05-26T12:00:00Z","payload":{"summary":"## Summary\\nMerged all implementation branches."}}\n',
      );

      final workforce = event.workforce;
      expect(workforce, isNotNull);
      expect(workforce!.teams.single.status, 'completed');
      expect(workforce.teams.single.orchestration.resultSummary,
          '## Summary\nMerged all implementation branches.');

      final report = workforceCompletionReport(workforce);
      expect(report, contains('All 1 team completed.'));
      expect(report, contains('Merged all implementation branches.'));
    });

    test(
        'coordinator final report is emitted despite stale running child cards',
        () {
      final workforce = RuntimeWorkforce.fromJson({
        'source': 'team-monitor',
        'teams': [
          {
            'teamId': 'team-1',
            'name': 'Team 1',
            'status': 'completed',
            'orchestration': {
              'status': 'completed',
              'summary': 'Coordinator merged 2 branches and verified tests.',
            },
            'agents': [
              {
                'agentId': 'agent-1',
                'teamId': 'team-1',
                'name': 'Builder',
                'status': 'running',
                'activity': 'old activity',
              },
            ],
          },
        ],
      });

      expect(workforce.hasActiveAgents, isTrue);
      final report = workforceCompletionReport(workforce);
      expect(report, contains('All 1 team completed.'));
      expect(report, contains('Coordinator merged 2 branches'));
      expect(report, isNot(contains('Builder: running')));
    });
  });

  group('workspace settings active runtime', () {
    test('serializes provider model fetch endpoint options', () {
      final request = RuntimeProviderModelFetchRequest(
        id: 'codex',
        type: 'openai',
        baseUrl: 'https://chatgpt.com/backend-api/codex',
        openAIAPI: 'responses',
        auth: 'oauth',
        oauthProvider: 'codex',
        oauthTokenEnv: 'CODEX_OAUTH_TOKEN',
        oauthTokenPath: '~/.codex/auth.json',
        model: 'gpt-5.5',
      );

      expect(request.toJson(), {
        'id': 'codex',
        'type': 'openai',
        'baseUrl': 'https://chatgpt.com/backend-api/codex',
        'openAIAPI': 'responses',
        'auth': 'oauth',
        'oauthProvider': 'codex',
        'oauthTokenEnv': 'CODEX_OAUTH_TOKEN',
        'oauthTokenPath': '~/.codex/auth.json',
        'model': 'gpt-5.5',
      });
    });

    test('resolves default API key env for Z.AI provider aliases', () {
      expect(
        defaultProviderApiKeyEnv(
          id: 'zai',
          label: 'Z.ai',
          type: 'zai',
          provider: 'zai',
          baseUrl: 'https://api.z.ai/api/paas/v4',
        ),
        'ZAI_API_KEY',
      );
      expect(
        defaultProviderApiKeyEnv(
          id: 'custom-glm',
          label: 'GLM',
          type: 'openai-compatible',
          provider: '',
          baseUrl: 'https://open.bigmodel.cn/api/paas/v4',
        ),
        'ZAI_API_KEY',
      );
    });

    test('parses active runtime defaults from settings response', () {
      final settings = RuntimeSettings.fromJson({
        'permissionMode': 'danger-full-access',
        'warnings': ['restart may be required'],
        'settings': {
          'activeRuntime': {
            'defaultProvider': 'deepseek',
            'model': 'deepseek-chat',
            'baseURL': 'https://api.deepseek.com/v1',
            'openAIAPI': 'chat_completions',
            'auth': 'api_key',
            'warnings': ['manual model'],
          },
        },
      });

      final active = settings.workspace.settings.activeRuntime;
      expect(active.defaultProvider, 'deepseek');
      expect(active.model, 'deepseek-chat');
      expect(active.baseURL, 'https://api.deepseek.com/v1');
      expect(active.openAIAPI, 'chat_completions');
      expect(active.auth, 'api_key');
      expect(active.warnings, ['manual model']);
      expect(settings.warnings, ['restart may be required']);
    });

    test('serializes active runtime defaults in workspace patch', () {
      final patch = WorkspaceSettingsPatch(
        settings: WorkspaceSettingsBody(
          teamAgent: TeamAgentSettings.defaults(),
          monitor: MonitorSettingsView.defaults(),
          activeRuntime: const ActiveRuntimeSettings(
            defaultProvider: 'deepseek',
            model: 'deepseek-chat',
            baseURL: 'https://api.deepseek.com/v1',
            openAIAPI: 'chat_completions',
            auth: 'api_key',
          ),
          agentModelRouting: const {'enabled': false},
          providers: const {},
          models: const {},
          performance: const {},
        ),
      );

      final json = patch.toJson();
      final active = (json['settings'] as Map<String, dynamic>)['activeRuntime']
          as Map<String, dynamic>;
      expect(active['defaultProvider'], 'deepseek');
      expect(active['model'], 'deepseek-chat');
      expect(active['baseURL'], 'https://api.deepseek.com/v1');
      expect(active['openAIAPI'], 'chat_completions');
      expect(active['auth'], 'api_key');
      expect(jsonEncode(json), contains('"activeRuntime"'));
    });
  });

  ProjectChatHistoryItem historyItem(
    String id, {
    String title = 'Chat history',
    String preview = 'preview',
    DateTime? createdAt,
    DateTime? updatedAt,
    bool active = false,
    bool running = false,
    int userCount = 1,
    int assistantCount = 1,
  }) {
    return ProjectChatHistoryItem(
      chatId: id,
      title: title,
      preview: preview,
      turnCount: userCount,
      userCount: userCount,
      assistantCount: assistantCount,
      messageCount: userCount + assistantCount,
      active: active,
      running: running,
      status: running ? 'running' : 'ready',
      createdAt: createdAt ?? DateTime.utc(2026, 5, 12),
      updatedAt: updatedAt,
    );
  }

  group('workforce active agent counts', () {
    test('failed historical teams are not counted as active/live agents', () {
      final workforce = RuntimeWorkforce.fromJson({
        'source': 'team_list',
        'teams': [
          {
            'team_id': 'stale-team',
            'status': 'failed',
            'agent_count': 178,
            'summary': {'failed': 178},
            'orchestration': {'status': 'waiting'},
            'agents': [
              {
                'agent_id': 'missing-agent-1',
                'status': 'failed',
                'current_activity': 'failed: missing_manifest',
                'error': 'manifest unavailable',
              },
              {
                'agent_id': 'missing-agent-2',
                'status': 'failed',
                'current_blocker': {
                  'class': 'missing_manifest',
                  'message': 'manifest unavailable',
                },
              },
            ],
          },
        ],
      });

      expect(workforce.totalAgents, 178);
      expect(workforce.activeAgentCount, 0);
      expect(workforce.hasActiveAgents, isFalse);
      expect(workforce.teams.single.status, 'failed');
    });

    test('active count uses running children instead of historical team total', () {
      final workforce = RuntimeWorkforce.fromJson({
        'source': 'team_list',
        'teams': [
          {
            'team_id': 'team-live',
            'status': 'running',
            'agent_count': 178,
            'summary': {'running': 1, 'failed': 177},
            'agents': [
              {'agent_id': 'agent-live', 'status': 'running'},
              {'agent_id': 'agent-failed', 'status': 'failed'},
            ],
          },
        ],
      });

      expect(workforce.totalAgents, 178);
      expect(workforce.activeAgentCount, 1);
      expect(workforce.hasActiveAgents, isTrue);
    });
  });

  group('workforce chat update gating', () {
    RuntimeWorkforce workforce() => RuntimeWorkforce.fromJson({
          'source': 'workforce',
          'teams': [
            {'teamId': 'team-1', 'name': 'Team 1', 'status': 'running'},
          ],
        });

    test('busy chat accepts first subscribed workforce update', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..busy = true
        ..activeAssistant = ChatMessage.assistant('');

      expect(chatHasWorkforceTracking(chat), isFalse);
      expect(
        shouldApplyWorkforceUpdateToChat(
          chat: chat,
          workforce: workforce(),
        ),
        isTrue,
      );
      expect(
        shouldApplyStreamedWorkforceToChat(
          chat: chat,
          workforce: workforce(),
        ),
        isTrue,
      );
    });

    test('idle chat without workforce ignores ambient subscribed updates', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..activeAssistant = ChatMessage.assistant('');

      expect(
        shouldApplyWorkforceUpdateToChat(
          chat: chat,
          workforce: workforce(),
        ),
        isFalse,
      );
    });

    test('active workforce keeps chat live after parent turn finishes', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..activeAssistant = ChatMessage.assistant('')
        ..status = 'ready';
      chat.activeAssistant!.workforce = workforce();

      expect(chat.busy, isFalse);
      expect(chat.hasLiveWork, isTrue);
      expect(chatHasWorkforceTracking(chat), isTrue);
      expect(
        shouldApplyWorkforceUpdateToChat(
          chat: chat,
          workforce: workforce(),
        ),
        isTrue,
      );
    });

    test('terminal workforce allows chat live state to clear', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..activeAssistant = ChatMessage.assistant('');
      chat.activeAssistant!.workforce = RuntimeWorkforce.fromJson({
        'source': 'workforce',
        'teams': [
          {'teamId': 'team-1', 'name': 'Team 1', 'status': 'completed'},
        ],
      });

      expect(chat.hasLiveWork, isFalse);
      expect(chatHasWorkforceTracking(chat), isTrue);
    });

    test('snapshot updates are scoped to tracked team ids', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..activeAssistant = ChatMessage.assistant('');
      chat.activeAssistant!.workforce = RuntimeWorkforce.fromJson({
        'source': 'team_create',
        'teams': [
          {
            'teamId': 'team-1',
            'name': 'Tracked Team',
            'status': 'running',
            'agents': [
              {'agentId': 'agent-1', 'status': 'running'},
            ],
          },
        ],
      });

      final scoped = scopedWorkforceForChatUpdate(
        chat: chat,
        workforce: RuntimeWorkforce.fromJson({
          'source': 'snapshot',
          'teams': [
            {
              'teamId': 'team-1',
              'name': 'Tracked Team',
              'status': 'running',
              'agents': [
                {'agentId': 'agent-1', 'status': 'running'},
              ],
            },
            {
              'teamId': 'team-2',
              'name': 'Other Team',
              'status': 'running',
              'agents': [
                {'agentId': 'agent-2', 'status': 'running'},
              ],
            },
          ],
        }),
      );

      expect(scoped.teams.map((team) => team.teamId), ['team-1']);
      expect(scoped.totalAgents, 1);
      expect(
        shouldApplyWorkforceUpdateToChat(chat: chat, workforce: scoped),
        isTrue,
      );
    });

    test(
        'snapshot updates keep previously tracked child agents omitted by sparse poll',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..activeAssistant = ChatMessage.assistant('');
      chat.activeAssistant!.workforce = RuntimeWorkforce.fromJson({
        'source': 'team_create',
        'teams': [
          {
            'teamId': 'team-1',
            'name': 'Tracked Team',
            'status': 'running',
            'agents': [
              {'agentId': 'agent-1', 'status': 'running'},
              {'agentId': 'agent-2', 'status': 'running'},
            ],
          },
        ],
      });

      final scoped = scopedWorkforceForChatUpdate(
        chat: chat,
        workforce: RuntimeWorkforce.fromJson({
          'source': 'snapshot',
          'teams': [
            {
              'teamId': 'team-1',
              'name': 'Tracked Team',
              'status': 'running',
              'agents': [
                {
                  'agentId': 'agent-1',
                  'status': 'running',
                  'activity': 'writing tests',
                },
              ],
            },
          ],
        }),
      );

      final team = scoped.teams.single;
      expect(team.agents.map((agent) => agent.agentId), ['agent-1', 'agent-2']);
      expect(team.agents.first.displayActivity, 'writing tests');
      expect(team.agentCount, 2);
      expect(scoped.totalAgents, 2);
      expect(scoped.hasActiveAgents, isTrue);
    });

    test('failed tracked team reselects active recreated team from snapshot',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..activeAssistant = ChatMessage.assistant('');
      chat.activeAssistant!.workforce = RuntimeWorkforce.fromJson({
        'source': 'team_list',
        'teams': [
          {
            'teamId': 'team-old',
            'name': 'Feature Team',
            'status': 'failed',
            'agents': [
              {
                'agentId': 'agent-old',
                'status': 'failed',
                'blocker': {'class': 'missing_manifest'},
              },
            ],
          },
        ],
      });

      final scoped = scopedWorkforceForChatUpdate(
        chat: chat,
        workforce: RuntimeWorkforce.fromJson({
          'source': 'snapshot',
          'teams': [
            {
              'teamId': 'team-old',
              'name': 'Feature Team',
              'status': 'failed',
              'agents': [
                {
                  'agentId': 'agent-old',
                  'status': 'failed',
                  'blocker': {'class': 'missing_manifest'},
                },
              ],
            },
            {
              'teamId': 'team-new',
              'name': 'Feature Team',
              'status': 'running',
              'agents': [
                {'agentId': 'agent-new', 'status': 'running'},
              ],
            },
          ],
        }),
      );

      expect(scoped.teams.map((team) => team.teamId), ['team-new']);
      expect(scoped.totalAgents, 1);
      expect(scoped.hasActiveAgents, isTrue);
    });

    test('completed tracked team does not reselect unrelated active team', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..activeAssistant = ChatMessage.assistant('');
      chat.activeAssistant!.workforce = RuntimeWorkforce.fromJson({
        'source': 'team_list',
        'teams': [
          {'teamId': 'team-done', 'name': 'Done Team', 'status': 'completed'},
        ],
      });

      final scoped = scopedWorkforceForChatUpdate(
        chat: chat,
        workforce: RuntimeWorkforce.fromJson({
          'source': 'snapshot',
          'teams': [
            {'teamId': 'team-done', 'name': 'Done Team', 'status': 'completed'},
            {'teamId': 'team-other', 'name': 'Other Team', 'status': 'running'},
          ],
        }),
      );

      expect(scoped.teams.map((team) => team.teamId), ['team-done']);
      expect(scoped.hasActiveAgents, isFalse);
    });

    test('failed named team does not reselect unrelated active team', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..activeAssistant = ChatMessage.assistant('');
      chat.activeAssistant!.workforce = RuntimeWorkforce.fromJson({
        'source': 'team_list',
        'teams': [
          {
            'teamId': 'team-old',
            'name': 'Feature Team',
            'status': 'failed',
            'agents': [
              {'agentId': 'agent-old', 'status': 'failed'},
            ],
          },
        ],
      });

      final scoped = scopedWorkforceForChatUpdate(
        chat: chat,
        workforce: RuntimeWorkforce.fromJson({
          'source': 'snapshot',
          'teams': [
            {
              'teamId': 'team-old',
              'name': 'Feature Team',
              'status': 'failed',
              'agents': [
                {'agentId': 'agent-old', 'status': 'failed'},
              ],
            },
            {
              'teamId': 'team-other',
              'name': 'Other Team',
              'status': 'running',
              'agents': [
                {'agentId': 'agent-other', 'status': 'running'},
              ],
            },
          ],
        }),
      );

      expect(scoped.teams.map((team) => team.teamId), ['team-old']);
      expect(scoped.hasActiveAgents, isFalse);
    });

    test('direct workforce events can seed an idle chat', () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat 1')
        ..activeAssistant = ChatMessage.assistant('');
      final direct = RuntimeWorkforce.fromJson({
        'source': 'team_get',
        'teams': [
          {'teamId': 'team-1', 'name': 'Team 1', 'status': 'running'},
        ],
      });

      expect(chat.busy, isFalse);
      expect(chatHasWorkforceTracking(chat), isFalse);
      expect(
        shouldApplyStreamedWorkforceToChat(chat: chat, workforce: direct),
        isTrue,
      );
    });
  });

  group('workforce status normalization', () {
    test('success variants are terminal completed statuses', () {
      for (final status in ['success', 'succeeded', 'successful']) {
        final agent = RuntimeWorkforceAgent.fromJson({
          'agentId': 'agent-$status',
          'status': status,
        });
        expect(agent.status, 'success');
        expect(agent.isTerminal, isTrue);
        expect(isCompletedWorkforceStatus(agent.status), isTrue);
      }
    });

    test('summary counts canonical completed and failed statuses', () {
      final summary = RuntimeWorkforceSummary.fromAgents([
        RuntimeWorkforceAgent.fromJson({
          'agentId': 'agent-success',
          'status': 'succeeded',
        }),
        RuntimeWorkforceAgent.fromJson({
          'agentId': 'agent-done',
          'status': 'done',
        }),
        RuntimeWorkforceAgent.fromJson({
          'agentId': 'agent-error',
          'status': 'error',
        }),
        RuntimeWorkforceAgent.fromJson({
          'agentId': 'agent-running',
          'status': 'in-progress',
        }),
      ]);

      expect(summary.completed, 2);
      expect(summary.failed, 1);
      expect(summary.running, 1);
      expect(summary.unknown, 0);
    });
    test('parses conversation lines from structured maps and JSON strings', () {
      final agent = RuntimeWorkforceAgent.fromJson({
        'agentId': 'agent-conversation',
        'status': 'failed',
        'conversation': [
          {'role': 'user', 'text': 'delegated prompt'},
          jsonEncode({
            'role': 'error',
            'text': 'Agent failed: send stream message: stream error',
          }),
        ],
        'full_conversation': [
          jsonEncode({'Role': 'assistant', 'Text': 'clean assistant text'}),
        ],
      });

      expect(agent.conversation, hasLength(2));
      expect(agent.conversation.last.role, 'error');
      expect(
        agent.conversation.last.text,
        'Agent failed: send stream message: stream error',
      );
      expect(agent.conversation.last.text, isNot(contains('{"role"')));
      expect(agent.detailConversation.single.role, 'assistant');
      expect(agent.detailConversation.single.text, 'clean assistant text');
    });
  });

  group('project chat history latest activity', () {
    test('local chat summary preview and updatedAt use latest message', () {
      final created = DateTime.utc(2026, 5, 1);
      final latest = DateTime.utc(2026, 5, 18);
      final chat = ChatConversation(
        id: 'local-latest',
        title: 'Local latest',
        createdAt: created,
      )
        ..messages.add(ChatMessage.user('first prompt', startedAt: created))
        ..messages.add(ChatMessage.assistant(
          'latest response',
          startedAt: latest,
        ));

      final item = ProjectChatHistoryItem.fromChat(chat, active: true);
      final summary = ConversationSummary.fromChat(chat, active: true);

      expect(item.preview, 'latest response');
      expect(item.promptSummary, 'first prompt');
      expect(item.updatedAt, latest);
      expect(summary.preview, 'latest response');
      expect(summary.updatedAt, latest);
    });

    test(
        'standalone chat with on-disk marker workspace keeps prompt and scope '
        'when projected to sidebar item', () {
      // Regression: desktop standalone chats get a real on-disk workspace path
      // containing the standalone marker (not an empty path). Switching to such
      // a chat previously lost the user prompt display and dropped the row from
      // the sidebar because the scope check required an empty workspace path.
      final created = DateTime.utc(2026, 7, 12);
      const standaloneWorkspace =
          '/home/dev/.tastecode/standalone-chat/chat-12345-1';
      final chat = ChatConversation(
        id: 'local-standalone-1',
        title: 'Standalone chat',
        workspacePath: standaloneWorkspace,
        createdAt: created,
      )..messages
          .add(ChatMessage.user('refactor the parser', startedAt: created));

      final summary = ConversationSummary.fromChat(chat, active: true);
      final item = ProjectChatHistoryItem.fromSummary(summary);

      // The summary must carry the standalone workspace so the scope check
      // (empty OR marker) can re-find the chat when it is reselected.
      expect(summary.workspacePath, standaloneWorkspace);
      // The user prompt must survive the projection so the sidebar row keeps
      // showing it instead of falling back to 'Chat history'.
      expect(item.promptSummary, 'refactor the parser');
      expect(item.active, isTrue);
    });

    test('history sorting keeps newest-updated chats first', () {
      final olderCreatedNewerActivity = historyItem(
        'older-created-newer-activity',
        createdAt: DateTime.utc(2026, 5, 1),
        updatedAt: DateTime.utc(2026, 5, 18),
      );
      final newerCreatedOlderActivity = historyItem(
        'newer-created-older-activity',
        createdAt: DateTime.utc(2026, 5, 17),
        updatedAt: DateTime.utc(2026, 5, 17),
      );

      final sorted = sortProjectChatHistoryByCreatedDesc([
        newerCreatedOlderActivity,
        olderCreatedNewerActivity,
      ]);

      expect(sorted.map((item) => item.chatId), [
        'older-created-newer-activity',
        'newer-created-older-activity',
      ]);
    });

    test('merged history promotes selected chat by saved updated time', () {
      final newerSaved = historyItem(
        'newer-saved',
        createdAt: DateTime.utc(2026, 5, 17),
        updatedAt: DateTime.utc(2026, 5, 17),
      );
      final selectedOlderChat = historyItem(
        'selected-older-chat',
        active: true,
        createdAt: DateTime.utc(2026, 5, 1),
        updatedAt: DateTime.utc(2026, 5, 20),
      );

      final merged = mergeProjectChatHistory(
        local: [selectedOlderChat],
        saved: [newerSaved],
      );

      expect(merged.map((item) => item.chatId), [
        'selected-older-chat',
        'newer-saved',
      ]);
    });

    test('history sorting promotes running chats as they update', () {
      final activeRunning = historyItem(
        'active-running',
        active: true,
        running: true,
        createdAt: DateTime.utc(2026, 5, 10),
        updatedAt: DateTime.utc(2026, 5, 20),
      );
      final newerSaved = historyItem(
        'newer-saved',
        createdAt: DateTime.utc(2026, 5, 11),
        updatedAt: DateTime.utc(2026, 5, 11),
      );
      final newestSaved = historyItem(
        'newest-saved',
        createdAt: DateTime.utc(2026, 5, 18),
        updatedAt: DateTime.utc(2026, 5, 18),
      );

      final sorted = sortProjectChatHistoryByCreatedDesc([
        activeRunning,
        newestSaved,
        newerSaved,
      ]);

      expect(sorted.map((item) => item.chatId), [
        'active-running',
        'newest-saved',
        'newer-saved',
      ]);
    });

    test('dedupe treats explicit sessionGroupId as one logical chat', () {
      final base = historyItem(
        'chat-base',
        title: 'Base row',
        updatedAt: DateTime.utc(2026, 5, 10),
      );
      final rotated = ProjectChatHistoryItem.fromJson({
        'chatId': 'chat-rotated',
        'sessionGroupId': 'chat-base',
        'title': 'Rotated row',
        'preview': 'latest grouped prompt',
        'turnCount': 2,
        'userCount': 2,
        'assistantCount': 1,
        'messageCount': 3,
        'status': 'ready',
        'updated': '2026-05-18T00:00:00Z',
        'createdAt': '2026-05-10T00:00:00Z',
      });

      expect(rotated.sessionGroupId, 'chat-base');

      final deduped = dedupeProjectChatHistory([base, rotated]);

      expect(deduped.map((item) => item.chatId), ['chat-base']);
      expect(deduped.single.preview, 'latest grouped prompt');
    });

    test('dedupe treats rotated session files as one logical chat', () {
      final base = historyItem(
        'chat-123',
        preview: 'older base snapshot',
        updatedAt: DateTime.utc(2026, 5, 10),
      );
      final rotated = historyItem(
        'chat-123.rot-1',
        preview: 'newer rotated snapshot',
        updatedAt: DateTime.utc(2026, 5, 18),
        userCount: 2,
        assistantCount: 2,
      );
      final other = historyItem(
        'chat-456',
        updatedAt: DateTime.utc(2026, 5, 17),
      );

      expect(canonicalChatHistoryId('chat-123.rot-1.jsonl'), 'chat-123');

      final deduped = dedupeProjectChatHistory([base, rotated, other]);

      expect(deduped.map((item) => item.chatId), [
        'chat-123',
        'chat-456',
      ]);
      expect(deduped.first.preview, 'newer rotated snapshot');
    });

    test('archived logical id hides rotated session files', () {
      final visible = filterArchivedChatHistory(
        [
          historyItem('chat-123.rot-2'),
          historyItem('chat-456'),
        ],
        {'chat-123'},
      );

      expect(visible.map((item) => item.chatId), ['chat-456']);
    });

    test('chatEndUserDisplayText hides raw AutoByTaste workflow prompts', () {
      expect(chatTextIsAutoByTasteWorkflowPrompt('/AutoByTaste'), isTrue);
      expect(
        chatTextIsAutoByTasteWorkflowPrompt(
          'AutoByTaste: "Build a focused roadmap"',
        ),
        isTrue,
      );
      expect(
        chatEndUserDisplayText('/AutoByTaste Build a focused roadmap'),
        autoByTasteWorkflowDisplayLabel,
      );
      expect(
        chatEndUserDisplayText('AutoByTaste: "Build a focused roadmap"'),
        autoByTasteWorkflowDisplayLabel,
      );
      expect(
        chatEndUserDisplayText('Start AutoByTaste workflow: Build roadmap'),
        'Build roadmap',
      );
    });

    test('canonicalChatHistoryId strips terminal rotation suffixes', () {
      final cases = <String, String>{
        'chat-a.jsonl': 'chat-a',
        'chat-a.json': 'chat-a',
        'chat-a.rot-1778559248735.jsonl': 'chat-a',
        'chat-a.rot-1778559248735': 'chat-a',
        'chat-a.r0001.jsonl': 'chat-a',
        'chat-a.r0001': 'chat-a',
        'chat-a.r12.jsonl': 'chat-a',
        ' chat-a.r12.jsonl ': 'chat-a',
        'chat.r0001.notes.jsonl': 'chat.r0001.notes',
        'chat.rot-1778559248735.notes.jsonl': 'chat.rot-1778559248735.notes',
        'chat-a.rnotdigits.jsonl': 'chat-a.rnotdigits',
        'chat-a.rot-notdigits.jsonl': 'chat-a.rot-notdigits',
      };
      for (final entry in cases.entries) {
        expect(canonicalChatHistoryId(entry.key), entry.value,
            reason: entry.key);
      }
    });

    test('mergeProjectChatHistory dedupes rotated ids by canonical id', () {
      final merged = mergeProjectChatHistory(
        local: const [],
        saved: [
          historyItem(
            'chat-a',
            title: 'Base',
            updatedAt: DateTime.fromMillisecondsSinceEpoch(1000),
          ),
          historyItem(
            'chat-a.r0001',
            title: 'Rotated one',
            updatedAt: DateTime.fromMillisecondsSinceEpoch(2000),
          ),
          historyItem(
            'chat-a.rot-1778559248735',
            title: 'Rotated old',
            updatedAt: DateTime.fromMillisecondsSinceEpoch(1500),
          ),
        ],
      );
      expect(merged.map((item) => item.chatId), ['chat-a']);
      expect(merged.single.title, 'Rotated one');
    });

    test('filterArchivedChatHistory matches rotated ids by canonical id', () {
      final visible = filterArchivedChatHistory(
        [
          historyItem('chat-a.r0001', title: 'Rotated'),
          historyItem('chat-b', title: 'Other'),
        ],
        {'chat-a'},
      );
      expect(visible.map((item) => item.chatId), ['chat-b']);
    });

    test('projectArchiveNextActiveChatId compares canonical rotated ids', () {
      final next = projectArchiveNextActiveChatId(
        archivedChatId: 'chat-a.r0001',
        activeChatBeforeArchive: 'chat-a',
        activeChatStillExists: false,
      );
      expect(next, isNull);
    });

    test('ConversationStore detail lookup works with canonical rotated id', () {
      final store = ConversationStore();
      final chat = ChatConversation(
        id: 'chat-a',
        title: 'Canonical chat',
        workspacePath: '/tmp/project',
      )..messages.add(ChatMessage.user('hello'));
      final detail = ConversationDetail(chat: chat, hydratedThroughSeq: 0);
      store.cacheHydratedDetail(detail);
      expect(store.detailFor('chat-a.r0001')?.chat.id, 'chat-a');
      expect(store.summaryFor('chat-a.r0001')?.chatId, 'chat-a');
    });

    test('ConversationStore activate drops stale hydrated detail while loading',
        () {
      final store = ConversationStore();
      final chat = ChatConversation(
        id: 'chat-stale',
        title: 'Stale chat',
        workspacePath: '/tmp/project',
      )..messages.add(ChatMessage.user('old cached prompt'));
      store.cacheHydratedDetail(ConversationDetail(chat: chat));
      expect(store.detailFor('chat-stale'), isNotNull);
      expect(store.summaryFor('chat-stale')?.hydrated, isTrue);

      store.activate('chat-stale.r0001');

      expect(store.activeChatId, 'chat-stale');
      expect(store.detailFor('chat-stale'), isNull);
      expect(store.summaryFor('chat-stale')?.active, isTrue);
      expect(store.summaryFor('chat-stale')?.hydrated, isFalse);
    });

    test(
        'refreshedConversationWouldDowngradeHydratedDetail rejects truncated shorter refresh',
        () {
      final hydrated = ChatConversation(
        id: 'chat-hydrated',
        title: 'Hydrated chat',
        workspacePath: '/tmp/project',
      )
        ..messages.add(ChatMessage.user('first prompt'))
        ..messages.add(ChatMessage.assistant('first answer'))
        ..messages.add(ChatMessage.user('second prompt'));
      final refreshed = ChatConversation(
        id: 'chat-hydrated',
        title: 'Hydrated chat',
        workspacePath: '/tmp/project',
      )..messages.add(ChatMessage.user('second prompt'));
      final detail = ConversationDetail(
        chat: hydrated,
        originalMessageCount: 3,
        isFullyLoaded: true,
      );

      expect(
        refreshedConversationWouldDowngradeHydratedDetail(
          detail,
          refreshed: refreshed,
          refreshedTruncated: true,
          refreshedOmittedMessages: 2,
          backendRunning: false,
        ),
        isTrue,
      );
    });

    test(
        'refreshedConversationWouldDowngradeHydratedDetail allows live running refresh',
        () {
      final hydrated = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        workspacePath: '/tmp/project',
      )
        ..messages.add(ChatMessage.user('first prompt'))
        ..messages.add(ChatMessage.assistant('first answer'));
      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        workspacePath: '/tmp/project',
      )..messages.add(ChatMessage.user('latest prompt'));
      final detail = ConversationDetail(chat: hydrated);

      expect(
        refreshedConversationWouldDowngradeHydratedDetail(
          detail,
          refreshed: refreshed,
          refreshedTruncated: true,
          refreshedOmittedMessages: 1,
          backendRunning: true,
        ),
        isFalse,
      );
    });

    test('filterArchivedChatHistory hides archived saved history ids', () {
      final visible = filterArchivedChatHistory(
        [
          historyItem('chat-a', title: 'Keep me'),
          historyItem('chat-b', title: 'Archive me'),
        ],
        {'chat-b'},
      );

      expect(visible.map((item) => item.chatId), ['chat-a']);
      expect(visible.map((item) => item.title), ['Keep me']);
    });

    test(
        'mergeProjectChatHistory keeps archived ids hidden from local summaries',
        () {
      final merged = mergeProjectChatHistory(
        local: [
          historyItem('chat-a', title: 'Active local'),
          historyItem('chat-b', title: 'Archived local'),
        ],
        saved: [
          historyItem('chat-b', title: 'Archived saved'),
          historyItem('chat-c', title: 'Saved visible'),
        ],
        archivedIds: {'chat-b'},
      );

      expect(merged.map((item) => item.chatId), ['chat-c', 'chat-a']);
      expect(merged.map((item) => item.title), [
        'Saved visible',
        'Active local',
      ]);
    });

    test('projectArchiveNextActiveChatId preserves inactive archive selection',
        () {
      expect(
        projectArchiveNextActiveChatId(
          archivedChatId: 'chat-b',
          activeChatBeforeArchive: 'chat-a',
          activeChatStillExists: true,
        ),
        'chat-a',
      );
    });

    test(
        'projectArchiveNextActiveChatId requests fresh chat for active archive',
        () {
      expect(
        projectArchiveNextActiveChatId(
          archivedChatId: 'chat-b',
          activeChatBeforeArchive: 'chat-b',
          activeChatStillExists: false,
        ),
        isNull,
      );
    });

    test('merged history still removes saved mirror of live local chat', () {
      final liveLocal = historyItem(
        'local-1',
        title: 'Build the release',
        active: true,
        running: true,
        createdAt: DateTime.utc(2026, 5, 12),
        updatedAt: DateTime.utc(2026, 5, 10),
        userCount: 1,
        assistantCount: 0,
      );
      final persistedMirror = historyItem(
        'server-1',
        title: 'Build the release',
        createdAt: DateTime.utc(2026, 5, 12),
        updatedAt: DateTime.utc(2026, 5, 18),
        userCount: 1,
        assistantCount: 1,
      );
      final newestSaved = historyItem(
        'newest-saved',
        createdAt: DateTime.utc(2026, 5, 13),
        updatedAt: DateTime.utc(2026, 5, 19),
      );

      final merged = mergeProjectChatHistory(
        local: [liveLocal],
        saved: [newestSaved, persistedMirror],
      );

      expect(merged.map((item) => item.chatId), [
        'newest-saved',
        'local-1',
      ]);
    });
  });

  group('chat attachments', () {
    test('parses legacy file attachment JSON', () {
      final attachment = ChatAttachment.fromJson({
        'path': '/tmp/example.txt',
        'name': 'example.txt',
        'isImage': false,
        'temporary': true,
      });

      expect(attachment.kind, 'file');
      expect(attachment.isPlugin, isFalse);
      expect(attachment.path, '/tmp/example.txt');
      expect(attachment.displayName, 'example.txt');
      expect(attachment.temporary, isTrue);
    });

    test('parses plugin attachment JSON and round-trips compact metadata', () {
      final attachment = ChatAttachment.fromJson({
        'type': 'plugin',
        'id': 'plugin-firecrawl',
        'name': 'Firecrawl',
        'version': '1.2.3',
        'kind': 'mcp',
        'description': 'Web data tools',
        'icon': 'extension',
        'enabled': false,
      });

      expect(attachment.kind, 'plugin');
      expect(attachment.isPlugin, isTrue);
      expect(attachment.pluginId, 'plugin-firecrawl');
      expect(attachment.displayName, 'Firecrawl');
      expect(attachment.pluginKind, 'mcp');
      expect(attachment.enabled, isFalse);
      expect(attachment.toJson(), {
        'type': 'plugin',
        'id': 'plugin-firecrawl',
        'name': 'Firecrawl',
        'version': '1.2.3',
        'kind': 'mcp',
        'description': 'Web data tools',
        'icon': 'extension',
        'enabled': false,
      });
    });

    test('plugin attachment factory trims values and falls back to ID', () {
      final plugin = PluginSummaryItem.fromJson({
        'id': ' plugin-github ',
        'name': ' ',
        'version': ' mcp-connect ',
        'kind': ' mcp ',
        'description': ' GitHub tools ',
        'enabled': true,
        'ui': {'icon': ' hub '},
      });

      final attachment = ChatAttachment.plugin(plugin);

      expect(attachment.pluginId, 'plugin-github');
      expect(attachment.displayName, 'plugin-github');
      expect(attachment.version, 'mcp-connect');
      expect(attachment.pluginKind, 'mcp');
      expect(attachment.description, 'GitHub tools');
      expect(attachment.icon, isEmpty);
      expect(attachment.stableKey, 'plugin:plugin-github');
    });

    test('project chat hydration preserves user plugin attachments', () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-plugin',
        'title': 'Plugin chat',
        'messages': [
          {
            'role': 'user',
            'text': 'Use this plugin',
            'attachments': [
              {
                'type': 'plugin',
                'id': 'plugin-firecrawl',
                'name': 'Firecrawl',
                'kind': 'mcp',
              }
            ],
          },
          {'role': 'assistant', 'text': 'Done'}
        ],
      });

      final chat = conversation.toChatConversation();

      expect(chat.messages, hasLength(2));
      expect(chat.messages.first.attachments, hasLength(1));
      final attachment = chat.messages.first.attachments.single;
      expect(attachment.isPlugin, isTrue);
      expect(attachment.pluginId, 'plugin-firecrawl');
      expect(attachment.displayName, 'Firecrawl');
      expect(chat.messages.last.attachments, isEmpty);
    });

    test('project chat hydration remains compatible without attachments', () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-old',
        'title': 'Old chat',
        'messages': [
          {'role': 'user', 'text': 'hello'}
        ],
      });

      final chat = conversation.toChatConversation();

      expect(chat.messages.single.text, 'hello');
      expect(chat.messages.single.attachments, isEmpty);
    });
  });

  group('queued input visible text', () {
    test('prefers compact display text while preserving full input', () {
      const fullInspectPrompt = '''
Update the selected browser preview element:

User request:
Make this primary.

Selected browser element context:
- Selector: #save-button
- Text: Save changes
''';
      final queued = QueuedChatInput(
        id: 42,
        input: fullInspectPrompt,
        displayText: 'Inspect Save project',
        attachments: const [],
      );

      expect(queued.input, contains('Selected browser element context'));
      expect(visibleQueuedInputText(queued), 'Inspect Save project');
      expect(
        visibleQueuedInputText(queued),
        isNot(contains('Selected browser element context')),
      );
    });

    test('falls back to full input when display text is empty', () {
      final queued = QueuedChatInput(
        id: 43,
        input: 'Plain user request',
        displayText: '   ',
        attachments: const [],
      );

      expect(visibleQueuedInputText(queued), 'Plain user request');
    });

    test('uses steer prompt for steer-only queued input display', () {
      final queued = QueuedChatInput(
        id: 44,
        input: '',
        displayText: '',
        attachments: const [],
        steerPrompt: 'Adjust the running plan.',
      );

      expect(queued.preview, 'Adjust the running plan.');
      expect(visibleQueuedInputText(queued), 'Adjust the running plan.');
    });
  });

  group('assistant turn text separation', () {
    test('background running chats retain assistant text detail', () {
      final chat = ChatConversation(id: 'chat-running', title: 'Running');
      final assistant = ChatMessage.assistant('', turnDone: false);
      chat.messages.add(ChatMessage.user('Run this in the background'));
      chat.messages.add(assistant);
      chat.activeAssistant = assistant;
      chat.busy = true;
      chat.status = 'running';

      expect(shouldRetainInactiveAssistantDetail(chat, active: false), isTrue);
    });

    test('appendText inserts a newline between separated assistant text blocks',
        () {
      final assistant = ChatMessage.assistant('');
      assistant.appendText('First answer');
      assistant.upsertTool(RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: '',
        output: '',
        isError: false,
        running: false,
      ));

      assistant.appendText('Second answer');

      expect(assistant.text, 'First answer\nSecond answer');
      expect(
          assistant.displayElements
              .where((element) => element.kind == ConversationElementKind.text)
              .map((element) => element.text),
          ['First answer', 'Second answer']);
      expect(assistant.copyText, 'First answer\n\nSecond answer');
    });

    test('appendText keeps token streaming chunks in the same text block', () {
      final assistant = ChatMessage.assistant('');

      assistant.appendText('Hello');
      assistant.appendText(', world');

      expect(assistant.text, 'Hello, world');
      expect(
          assistant.displayElements
              .where((element) => element.kind == ConversationElementKind.text),
          hasLength(1));
    });
  });

  group('qwen tool parser display adapter', () {
    const start = '🔧TOOL_CALL_START_9f8e7d6c5b4a3210';
    const end = '🔚TOOL_CALL_END_0123456789abcdef';

    test('parses delimiter-wrapped XML tool calls into display tools', () {
      final assistant = ChatMessage.assistant(
        'before $start<function_name>execute_command</function_name>'
        '<parameters>{"command":"ls -la"}</parameters>$end after',
        toolCallParser: 'qwen-tool-parser',
      );

      final elements = assistant.displayElements;

      expect(elements.map((element) => element.kind).toList(), [
        ConversationElementKind.text,
        ConversationElementKind.tool,
        ConversationElementKind.text,
      ]);
      expect(elements[0].text, 'before ');
      expect(elements[1].tool?.name, 'execute_command');
      expect(jsonDecode(elements[1].tool?.input ?? ''), {'command': 'ls -la'});
      expect(elements[2].text, 'after');
      expect(assistant.copyText, 'before\n\nafter');
    });

    test('handles multiple calls and malformed parameters forgivingly', () {
      final assistant = ChatMessage.assistant(
        '$start<function_name>get_weather</function_name>'
        '<parameters>{"city":"NYC"}</parameters>$end'
        '$start<function_name>get_time</function_name>'
        '<parameters>{bad json</parameters>$end',
        toolCallParser: 'pi-qwen-tool-parser',
      );

      final tools = assistant.displayElements
          .where((element) => element.kind == ConversationElementKind.tool)
          .map((element) => element.tool!)
          .toList();

      expect(tools, hasLength(2));
      expect(tools[0].name, 'get_weather');
      expect(jsonDecode(tools[0].input), {'city': 'NYC'});
      expect(tools[1].name, 'get_time');
      expect(tools[1].input, '{}');
    });

    test('hides partial delimiter-wrapped XML while streaming', () {
      final assistant = ChatMessage.assistant(
        'visible text $start<function_name>execute_command</function_name>',
        turnDone: false,
        toolCallParser: 'qwen-tool-parser',
      );

      expect(assistant.displayElements, hasLength(1));
      expect(
          assistant.displayElements.single.kind, ConversationElementKind.text);
      expect(assistant.displayElements.single.text, 'visible text ');
    });
  });

  group('chat model routes', () {
    test('parses nested route metadata and round-trips non-empty fields', () {
      final route = ChatModelRoute.fromJson({
        'modelRoute': {
          'providerId': 'anthropic',
          'providerLabel': 'Claude',
          'model': 'claude-3-5-sonnet',
          'baseUrl': 'https://api.anthropic.com',
          'modelProfileId': 'profile-sonnet',
        },
      });

      expect(route.providerId, 'anthropic');
      expect(route.providerLabel, 'Claude');
      expect(route.model, 'claude-3-5-sonnet');
      expect(route.displayLabel, 'Claude • claude-3-5-sonnet');
      expect(route.toJson(), {
        'providerId': 'anthropic',
        'providerLabel': 'Claude',
        'model': 'claude-3-5-sonnet',
        'baseUrl': 'https://api.anthropic.com',
        'modelProfileId': 'profile-sonnet',
      });
    });

    test('missing route metadata parses as empty for old chat payloads', () {
      final history = ProjectChatHistoryItem.fromJson({
        'chatId': 'chat-old',
        'title': 'Old chat',
        'preview': 'hello',
        'turnCount': 1,
        'status': 'ready',
      });
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-old',
        'title': 'Old chat',
        'messages': [
          {'role': 'user', 'text': 'hello'}
        ],
      });

      expect(history.modelRoute.isEmpty, isTrue);
      expect(conversation.modelRoute.isEmpty, isTrue);
      expect(conversation.toChatConversation().modelRoute.isEmpty, isTrue);
    });

    test('summaries and project models preserve route metadata', () {
      const route = ChatModelRoute(
        providerId: 'openai',
        providerLabel: 'OpenAI',
        model: 'gpt-4.1',
      );
      final chat = ChatConversation(
        id: 'chat-route',
        title: 'Route chat',
        modelRoute: route,
      );
      chat.messages.add(ChatMessage.user('Use the locked route'));

      final summary = ConversationSummary.fromChat(chat, active: true);
      final history = ProjectChatHistoryItem.fromSummary(summary);
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-route',
        'title': 'Route chat',
        'provider': 'openai',
        'providerLabel': 'OpenAI',
        'model': 'gpt-4.1',
        'messages': [
          {'role': 'user', 'text': 'Use the locked route'}
        ],
      });

      expect(summary.modelRoute, route);
      expect(history.modelRoute, route);
      expect(conversation.modelRoute, route);
      expect(conversation.toChatConversation().modelRoute, route);
    });
  });

  group('runtime tool models', () {
    test('parses snake_case persisted tool error flag', () {
      final tool = RuntimeTool.fromJson({
        'id': 'toolu_edit_1',
        'name': 'edit_file',
        'input': jsonEncode({
          'path': '/workspace/lib/app.dart',
          'old_string': 'old',
          'new_string': 'new',
        }),
        'output': jsonEncode({
          'filePath': '/workspace/lib/app.dart',
          'oldString': 'old',
          'newString': 'new',
          'structuredPatch': [
            {
              'oldStart': 1,
              'oldLines': 1,
              'newStart': 1,
              'newLines': 1,
              'lines': ['-old', '+new'],
            }
          ],
        }),
        'is_error': false,
      });

      expect(tool.name, 'edit_file');
      expect(tool.isError, isFalse);
      expect(tool.running, isFalse);
    });

    test('parses camelCase live stream tool error flag', () {
      final tool = RuntimeTool.fromJson({
        'id': 'toolu_bash_1',
        'name': 'bash',
        'output': 'Tool execution failed',
        'isError': true,
      });

      expect(tool.isError, isTrue);
    });
  });

  group('runtime auth models', () {
    test('RuntimeAuthProvider parses Clerk metadata', () {
      final provider = RuntimeAuthProvider.fromJson({
        'id': 'clerk',
        'label': 'Clerk',
        'type': 'managed_auth',
        'enabled': true,
        'required': true,
        'nativeProviders': ['google', 'apple', 'microsoft', 'github'],
      });

      expect(provider.id, 'clerk');
      expect(provider.label, 'Clerk');
      expect(provider.type, 'managed_auth');
      expect(provider.enabled, isTrue);
      expect(provider.required, isTrue);
      expect(
          provider.nativeProviders, ['google', 'apple', 'microsoft', 'github']);
    });

    test('RuntimeAuthExchangeResult parses runtime session payload', () {
      final now = DateTime.utc(2026, 5, 12, 12).toIso8601String();
      final result = RuntimeAuthExchangeResult.fromJson({
        'token': 'tcsess_test',
        'session': {
          'id': 'sess_1',
          'user_id': 'user_1',
          'identity_id': 'ident_1',
          'provider': 'clerk',
          'expires_at': now,
        },
        'user': {
          'id': 'user_1',
          'primary_email': 'person@example.com',
          'display_name': 'Person',
        },
        'identity': {
          'id': 'ident_1',
          'user_id': 'user_1',
          'provider': 'clerk',
          'provider_subject': 'user_123',
          'email': 'person@example.com',
          'email_verified': true,
          'display_name': 'Person',
        },
      });

      expect(result.token, 'tcsess_test');
      expect(result.session.provider, 'clerk');
      expect(result.user.primaryEmail, 'person@example.com');
      expect(result.identity.provider, 'clerk');
    });
  });

  group('runtime workforce live activity parsing', () {
    test('parses snake_case team snapshots and lane activity fallbacks', () {
      final workforce = RuntimeWorkforce.fromJson({
        'source': 'team_get',
        'teams': [
          {
            'team_id': 'team_live',
            'name': 'Live Team',
            'status': 'running',
            'summary': {
              'running': 1,
              'completed': 1,
              'failed': 0,
              'unknown': 0,
            },
            'orchestration': {'status': 'waiting'},
            'agents': [
              {
                'agent_id': 'agent_live',
                'name': 'Builder',
                'responsibility': 'implement',
                'status': 'running',
                'current_activity': 'editing conversation_workforce.dart',
                'derived_state': 'working',
                'OutputFile': '/tmp/tastecode/builder.md',
                'ManifestFile': '/tmp/tastecode/builder.json',
                'lane_events': [
                  {
                    'name': 'tool_call',
                    'at': '2026-05-26T12:00:00Z',
                    'data': {
                      'tool_name': 'edit_file',
                      'input_summary': 'patching card rows',
                    },
                  },
                ],
                'conversation': [
                  {'role': 'assistant', 'text': 'I am patching the UI'},
                ],
              },
              {
                'agent_id': 'agent_fallback',
                'responsibility': 'qa',
                'status': 'pending',
                'derived_state': 'waiting for tests',
                'lane_events': [
                  {
                    'name': 'test_plan',
                    'detail': 'preparing focused widget coverage',
                  },
                ],
              },
            ],
          },
        ],
        'agents': [],
      });

      final team = workforce.teams.single;
      expect(team.teamId, 'team_live');
      expect(team.isTerminal, isFalse);
      expect(team.summary.running, 1);

      final live = team.agents.first;
      expect(live.activity, 'editing conversation_workforce.dart');
      expect(live.displayActivity, 'editing conversation_workforce.dart');
      expect(live.outputFile, '/tmp/tastecode/builder.md');
      expect(live.manifestFile, '/tmp/tastecode/builder.json');
      expect(live.laneEvents.single.isToolCall, isTrue);
      expect(live.laneEvents.single.displayTitle, 'tool: edit_file');
      expect(live.laneEvents.single.displayDetail, 'patching card rows');
      expect(live.conversation.single.text, 'I am patching the UI');

      final fallback = team.agents.last;
      expect(fallback.displayActivity, 'preparing focused widget coverage');
      expect(workforce.activeAgents.map((agent) => agent.agentId),
          ['agent_live', 'agent_fallback']);
    });

    test('tracked team keeps top-level child agents from ledger snapshots', () {
      final tracked = RuntimeWorkforce.fromJson({
        'source': 'team_create',
        'teams': [
          {'team_id': 'team_live', 'name': 'Live Team', 'status': 'running'},
        ],
      });
      final snapshot = RuntimeWorkforce.fromJson({
        'source': 'work-ledger',
        'teams': [
          {'team_id': 'team_live', 'name': 'Live Team', 'status': 'running'},
        ],
        'agents': [
          {
            'agent_id': 'late_agent',
            'team_id': 'team_live',
            'status': 'running',
            'current_activity': 'reading files',
          },
        ],
      });

      final filtered = snapshot.filterToTracked(tracked);

      expect(filtered.teams.single.teamId, 'team_live');
      expect(filtered.agents.single.agentId, 'late_agent');
      expect(filtered.agents.single.teamId, 'team_live');
      expect(filtered.agents.single.displayActivity, 'reading files');
      expect(
          filtered.activeAgents.map((agent) => agent.agentId), ['late_agent']);
    });

    test('blocker objects produce friendly failed agent state', () {
      final agent = RuntimeWorkforceAgent.fromJson({
        'agent_id': 'agent_blocked',
        'responsibility': 'review',
        'status': 'running',
        'current_blocker': {
          'class': 'merge_conflict',
          'message': 'conversation_workforce.dart changed underneath',
        },
        'result_summary': 'Could not merge lane output',
      });

      expect(agent.status, 'failed');
      expect(agent.isTerminal, isTrue);
      expect(agent.blocker,
          'merge_conflict: conversation_workforce.dart changed underneath');
      expect(agent.displayActivity, 'Could not merge lane output');
    });
  });

  group('project chat history API', () {
    test('fetchProjectChatConversation requests full history when asked',
        () async {
      final client = _CaptureJsonClient(
        statusCode: 200,
        responseBody: jsonEncode({
          'chatId': 'chat-full',
          'title': 'Full chat',
          'messages': [
            {'role': 'user', 'text': 'Tell me everything', 'seq': 1},
            {'role': 'assistant', 'text': 'Everything', 'seq': 2},
          ],
          'loadedThrough': 'full',
          'totalMessages': 2,
        }),
      );
      final api =
          TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: client);

      final conversation = await api.fetchProjectChatConversation(
        ' chat-full ',
        cwd: ' /workspace/app ',
        full: true,
      );

      expect(client.method, 'GET');
      expect(
        client.path,
        '/api/chat-history/chat-full?full=true&workspaceRoot=%2Fworkspace%2Fapp',
      );
      expect(conversation.chatId, 'chat-full');
      expect(conversation.loadedThrough, 'full');
      expect(conversation.messages.map((message) => message.text).toList(), [
        'Tell me everything',
        'Everything',
      ]);
    });
  });

  group('workforce ledger prune API', () {
    test('pruneWorkforceLedger posts dry-run request and parses snapshot',
        () async {
      final client = _CaptureJsonClient(
        statusCode: 200,
        responseBody: jsonEncode({
          'source': 'work-ledger',
          'workspace_root': '/workspace/app',
          'path': '/home/user/.tastecode/work-ledger/events.jsonl',
          'result': {
            'path': '/home/user/.tastecode/work-ledger/events.jsonl',
            'total_events': 12,
            'pruned_events': 7,
            'kept_events': 5,
            'dry_run': true,
          },
          'snapshot': {
            'teams': [
              {
                'team_id': 'team_1',
                'name': 'Build Team',
                'status': 'running',
                'agent_count': 1,
                'agents': [
                  {
                    'agent_id': 'agent_1',
                    'team_id': 'team_1',
                    'name': 'Builder',
                    'status': 'completed',
                  }
                ],
              }
            ],
            'agents': [],
          },
          'count': 5,
        }),
      );
      final api =
          TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: client);
      final before = DateTime.utc(2026, 5, 20, 10, 30);

      final response = await api.pruneWorkforceLedger(
        WorkforceLedgerPruneRequest(
          workspaceRoot: ' /workspace/app ',
          teamId: ' team_1 ',
          agentId: ' agent_1 ',
          type: ' agent.completed ',
          before: before,
          keepLast: 5,
        ),
        snapshotLimit: 42,
      );

      expect(client.method, 'POST');
      expect(client.path, '/api/workforce/ledger/prune?limit=42');
      expect(
        client.headers['content-type'] ?? client.headers['Content-Type'],
        'application/json',
      );
      expect(client.body, {
        'workspace_root': '/workspace/app',
        'team_id': 'team_1',
        'agent_id': 'agent_1',
        'type': 'agent.completed',
        'before': before.toIso8601String(),
        'keep_last': 5,
        'dry_run': true,
      });
      expect(response.source, 'work-ledger');
      expect(response.workspaceRoot, '/workspace/app');
      expect(response.result.prunedEvents, 7);
      expect(response.result.dryRun, isTrue);
      expect(response.count, 5);
      expect(response.workforce.source, 'work-ledger');
      expect(response.workforce.teams.single.agents.single.agentId, 'agent_1');
    });

    test('pruneWorkforceLedger supports apply request', () async {
      final client = _CaptureJsonClient(
        statusCode: 200,
        responseBody: jsonEncode({
          'source': 'work-ledger',
          'workspace_root': '/workspace/app',
          'path': '/ledger/events.jsonl',
          'result': {
            'path': '/ledger/events.jsonl',
            'totalEvents': 3,
            'prunedEvents': 1,
            'keptEvents': 2,
            'dryRun': false,
          },
          'snapshot': {'teams': [], 'agents': []},
          'count': 2,
        }),
      );
      final api =
          TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: client);

      final response = await api.pruneWorkforceLedger(
        const WorkforceLedgerPruneRequest(
          workspaceRoot: '/workspace/app',
          dryRun: false,
        ),
        snapshotLimit: 0,
      );

      expect(client.path, '/api/workforce/ledger/prune');
      expect(client.body, {
        'workspace_root': '/workspace/app',
        'dry_run': false,
      });
      expect(response.result.totalEvents, 3);
      expect(response.result.prunedEvents, 1);
      expect(response.result.keptEvents, 2);
      expect(response.result.dryRun, isFalse);
    });
  });

  group('runtime auth API', () {
    test('exchangeClerkToken posts token and returns runtime session result',
        () async {
      final now = DateTime.utc(2026, 5, 12, 12).toIso8601String();
      final client = _CaptureJsonClient(
        statusCode: 200,
        responseBody: jsonEncode({
          'token': 'tcsess_test',
          'session': {
            'id': 'sess_1',
            'user_id': 'user_1',
            'identity_id': 'ident_1',
            'provider': 'clerk',
            'expires_at': now,
          },
          'user': {
            'id': 'user_1',
            'primary_email': 'person@example.com',
            'display_name': 'Person',
          },
          'identity': {
            'id': 'ident_1',
            'user_id': 'user_1',
            'provider': 'clerk',
            'provider_subject': 'user_123',
            'email': 'person@example.com',
            'email_verified': true,
            'display_name': 'Person',
          },
        }),
      );
      final api =
          TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: client);

      final result = await api.exchangeClerkToken('clerk.jwt.value');

      expect(client.path, '/api/auth/clerk/exchange');
      expect(client.method, 'POST');
      expect(client.body, {'token': 'clerk.jwt.value'});
      expect(result.token, 'tcsess_test');
      expect(result.identity.provider, 'clerk');
    });

    test('logoutRuntimeAuth clears server session with bearer token', () async {
      final client = _CaptureJsonClient(
        statusCode: 200,
        responseBody: jsonEncode({'ok': true}),
      );
      final api = TasteCodeApi(
        baseUrl: 'http://127.0.0.1:8080',
        runtimeAuthToken: 'tcsess_secret',
        client: client,
      );

      await api.logoutRuntimeAuth();

      expect(client.path, '/api/auth/logout');
      expect(client.method, 'POST');
      expect(
        client.headers['authorization'] ?? client.headers['Authorization'],
        'Bearer tcsess_secret',
      );
    });
  });

  group('assistantRevealProfileForTextLength', () {
    test('uses cinematic settings for short assistant text', () {
      final profile = assistantRevealProfileForTextLength(120);

      expect(profile.maxBlur, 2.4);
      expect(profile.duration, const Duration(milliseconds: 680));
      expect(profile.translateY, 5.0);
      expect(profile.initialOpacity, 0.58);
    });

    test('reduces blur and duration as assistant text grows', () {
      final short = assistantRevealProfileForTextLength(120);
      final medium = assistantRevealProfileForTextLength(2500);
      final long = assistantRevealProfileForTextLength(12000);
      final huge = assistantRevealProfileForTextLength(65000);

      expect(medium.maxBlur, lessThan(short.maxBlur));
      expect(long.maxBlur, lessThan(medium.maxBlur));
      expect(huge.maxBlur, lessThanOrEqualTo(0.8));
      expect(huge.duration, const Duration(milliseconds: 240));
      expect(huge.translateY, 0);
    });

    test('treats negative text lengths as empty text', () {
      final negative = assistantRevealProfileForTextLength(-1);
      final empty = assistantRevealProfileForTextLength(0);

      expect(negative.maxBlur, empty.maxBlur);
      expect(negative.duration, empty.duration);
      expect(negative.translateY, empty.translateY);
    });
  });

  group('assistantVisibleStreamingText', () {
    test('hides in-progress prose until a complete sentence is available', () {
      expect(assistantVisibleStreamingText('Partial paragraph'), '');
      expect(
        assistantVisibleStreamingText('Partial paragraph\nnext line'),
        '',
      );
      expect(assistantVisibleStreamingText('Complete sentence.'),
          'Complete sentence.');
      expect(assistantVisibleStreamingText('   '), '');
    });

    test('returns completed sentences and hides incomplete tail', () {
      const text =
          'First paragraph.\n\nSecond sentence is done. Tail streaming';

      expect(assistantVisibleStreamingText(text),
          'First paragraph.\n\nSecond sentence is done. ');
    });

    test('returns multiple completed paragraphs up to last safe boundary', () {
      const text = 'First.\n\nSecond.\n\nThird still streaming';

      expect(assistantVisibleStreamingText(text), 'First.\n\nSecond.\n\n');
    });

    test('treats whitespace-only lines as paragraph boundaries', () {
      const text = 'First paragraph.\n   \nSecond still streaming';

      expect(assistantVisibleStreamingText(text), 'First paragraph.\n   \n');
    });

    test('does not reveal content inside an unclosed fenced code block', () {
      const text = '```dart\nvoid main() {}\n\nstill inside fence';

      expect(assistantVisibleStreamingText(text), '');
    });

    test('reveals closed fenced block after following blank line', () {
      const text = '```dart\nvoid main() {}\n```\n\nNext paragraph streaming';

      expect(
        assistantVisibleStreamingText(text),
        '```dart\nvoid main() {}\n```\n\n',
      );
    });

    test('supports tilde fenced code blocks', () {
      const text = '~~~\nexample\n~~~\n\nNext paragraph streaming';

      expect(assistantVisibleStreamingText(text), '~~~\nexample\n~~~\n\n');
    });

    test(
        'reveals heading after newline and hides following incomplete paragraph',
        () {
      const text = '# Heading\nPartial paragraph';

      expect(assistantVisibleStreamingText(text), '# Heading\n');
    });

    test('reveals thematic break after newline', () {
      const text = '---\nPartial paragraph';

      expect(assistantVisibleStreamingText(text), '---\n');
    });

    test('reveals bullet list only after blank line ends the group', () {
      const incomplete = '- one\n- two';
      const complete = '- one\n- two\n\nNext paragraph streaming';

      expect(assistantVisibleStreamingText(incomplete), '');
      expect(assistantVisibleStreamingText(complete), '- one\n- two\n\n');
    });

    test('reveals numbered list only after blank line ends the group', () {
      const incomplete = '1. one\n2. two';
      const complete = '1. one\n2. two\n\nNext paragraph streaming';

      expect(assistantVisibleStreamingText(incomplete), '');
      expect(assistantVisibleStreamingText(complete), '1. one\n2. two\n\n');
    });

    test('reveals blockquote only after blank line ends the group', () {
      const incomplete = '> one\n> two';
      const complete = '> one\n> two\n\nNext paragraph streaming';

      expect(assistantVisibleStreamingText(incomplete), '');
      expect(assistantVisibleStreamingText(complete), '> one\n> two\n\n');
    });

    test('reveals markdown table only after separator and blank line', () {
      const incomplete = '| A | B |\n| - | - |\n| 1 | 2 |';
      const complete =
          '| A | B |\n| - | - |\n| 1 | 2 |\n\nNext paragraph streaming';

      expect(assistantVisibleStreamingText(incomplete), '');
      expect(
        assistantVisibleStreamingText(complete),
        '| A | B |\n| - | - |\n| 1 | 2 |\n\n',
      );
    });

    test(
        'does not treat table-looking text without separator as complete table',
        () {
      const text = '| A | B |\npartial row';

      expect(assistantVisibleStreamingText(text), '');
    });

    test('reveals closed fenced block at end of text', () {
      const text = '```dart\nvoid main() {}\n```';

      expect(
          assistantVisibleStreamingText(text), '```dart\nvoid main() {}\n```');
    });

    test('handles CRLF and CR paragraph boundaries', () {
      expect(
        assistantVisibleStreamingText(
            'First paragraph.\r\n\r\nSecond streaming'),
        'First paragraph.\r\n\r\n',
      );
      expect(
        assistantVisibleStreamingText('First paragraph.\r\rSecond streaming'),
        'First paragraph.\r\r',
      );
    });
  });

  group('assistantStreamingTextBufferSplit', () {
    test('holds incomplete prose until a complete sentence is available', () {
      final incomplete =
          assistantStreamingTextBufferSplit('Partial streaming fragment');

      expect(incomplete.releasableText, '');
      expect(incomplete.heldText, 'Partial streaming fragment');
    });

    test('releases complete sentences and keeps unfinished tail buffered', () {
      const text = 'First sentence is complete. Tail is still streaming';
      final split = assistantStreamingTextBufferSplit(text);

      expect(split.releasableText, 'First sentence is complete. ');
      expect(split.heldText, 'Tail is still streaming');
    });

    test('force releases the full buffer for terminal stream events', () {
      final split = assistantStreamingTextBufferSplit(
        'Partial terminal fragment',
        force: true,
      );

      expect(split.releasableText, 'Partial terminal fragment');
      expect(split.heldText, '');
    });
  });

  group('assistantRevealKey', () {
    test('stays stable for the same assistant message while text changes', () {
      final initial = assistantRevealKey(messageRevealKey: 'message-1');
      final afterStreamingGrowth =
          assistantRevealKey(messageRevealKey: 'message-1');

      expect(afterStreamingGrowth, initial);
    });

    test('changes for a different assistant message or text block', () {
      final firstMessage = assistantRevealKey(messageRevealKey: 'message-1');
      final secondMessage = assistantRevealKey(messageRevealKey: 'message-2');
      final secondBlock = assistantRevealKey(
        messageRevealKey: 'message-1',
        blockIndex: 1,
      );

      expect(secondMessage, isNot(firstMessage));
      expect(secondBlock, isNot(firstMessage));
    });

    test(
        'does not change when hidden or newly completed streaming text changes',
        () {
      const raw1 = 'Complete paragraph.\n\nHidden chunk';
      const raw2 = 'Complete paragraph.\n\nHidden chunk is complete.\n\n';
      final visible1 = assistantVisibleStreamingText(raw1);
      final visible2 = assistantVisibleStreamingText(raw2);

      expect(visible1, 'Complete paragraph.\n\n');
      expect(visible2, 'Complete paragraph.\n\nHidden chunk is complete.\n\n');
      expect(
        assistantRevealKey(messageRevealKey: 'message-1'),
        assistantRevealKey(messageRevealKey: 'message-1'),
      );
    });
  });

  test(
      'linkifyBareHttpUrlsForMarkdown turns plain http urls into clickable links',
      () {
    expect(
      linkifyBareHttpUrlsForMarkdown('Open https://example.com/demo.'),
      'Open [https://example.com/demo](https://example.com/demo).',
    );
    expect(
      linkifyBareHttpUrlsForMarkdown(
          'Already [site](https://example.com/demo)'),
      'Already [site](https://example.com/demo)',
    );
    expect(
      linkifyBareHttpUrlsForMarkdown('Code `https://example.com/demo`'),
      'Code `https://example.com/demo`',
    );
  });

  test('chat history title shows AutoByTaste user prompt only', () {
    expect(
      chatHistoryDisplayTitle('Start brainstorming: build a login flow'),
      'build a login flow',
    );
    expect(
      chatHistoryDisplayTitle(
          'Start live AutoByTaste mode: optimize scrolling'),
      'optimize scrolling',
    );

    final item = ProjectChatHistoryItem.fromJson({
      'chatId': 'chat-1',
      'title': 'Start brainstorming: diagnose sidebar lag',
      'preview': 'Start brainstorming: diagnose sidebar lag',
    });
    expect(item.title, 'diagnose sidebar lag');

    final identifierTitleItem = ProjectChatHistoryItem.fromJson({
      'chatId': 'sqlite-chat',
      'title': 'sqlite-chat',
      'preview': 'Build a useful chat title',
    });
    expect(identifierTitleItem.title, 'Build a useful chat title');

    final identifierSummaryItem = ProjectChatHistoryItem.fromSummary(
      ConversationSummary(
        chatId: 'session-1778593658340-1',
        title: 'session-1778593658340-1',
        preview: 'Use summary preview title',
      ),
    );
    expect(identifierSummaryItem.title, 'Use summary preview title');
  });

  test('chat history hides saved fork snapshot of running local chat', () {
    final local = ProjectChatHistoryItem(
      chatId: 'local-1',
      title: 'fix sidebar duplicate history',
      preview: 'running',
      turnCount: 1,
      userCount: 1,
      assistantCount: 0,
      messageCount: 1,
      active: true,
      running: true,
      status: 'running',
    );
    final savedFork = ProjectChatHistoryItem(
      chatId: 'chat-server-1',
      title: 'fix sidebar duplicate history',
      preview: 'assistant has already started',
      turnCount: 1,
      userCount: 1,
      assistantCount: 1,
      messageCount: 2,
      active: false,
      running: true,
      status: 'running',
    );

    final merged = mergeProjectChatHistory(
      local: [local],
      saved: [savedFork],
    );

    expect(merged.map((item) => item.chatId), ['local-1']);
  });

  test('chat history keeps running restored chat over older saved summary', () {
    final saved = historyItem(
      'chat-restored',
      title: 'continue after restart',
      preview: 'previous answer',
      createdAt: DateTime.utc(2026, 5, 12, 12, 5),
      running: false,
      assistantCount: 4,
    );
    final localRunning = historyItem(
      'chat-restored',
      title: 'continue after restart',
      preview: 'running',
      createdAt: DateTime.utc(2026, 5, 12, 12),
      running: true,
      assistantCount: 1,
    );

    final merged = mergeProjectChatHistory(
      local: [localRunning],
      saved: [saved],
    );

    expect(merged, hasLength(1));
    expect(merged.single.chatId, 'chat-restored');
    expect(merged.single.running, isTrue);
    expect(merged.single.status, 'running');
  });

  test('chat history keeps completed local state over stale running snapshot',
      () {
    final localComplete = historyItem(
      'chat-complete',
      title: 'finished work',
      preview: 'done',
      createdAt: DateTime.utc(2026, 5, 12, 12),
      running: false,
      assistantCount: 2,
    );
    final staleSaved = historyItem(
      'chat-complete.r0001',
      title: 'finished work',
      preview: 'still running',
      createdAt: DateTime.utc(2026, 5, 12, 12),
      running: true,
      assistantCount: 1,
    );

    final merged = mergeProjectChatHistory(
      local: [localComplete],
      saved: [staleSaved],
    );

    expect(merged, hasLength(1));
    expect(merged.single.chatId, 'chat-complete');
    expect(merged.single.running, isFalse);
    expect(merged.single.status, 'ready');
    expect(merged.single.preview, 'done');
  });

  test('project chat history filters archived ids from local and saved lists',
      () {
    final visibleLocal = historyItem(
      'local-visible',
      title: 'visible local',
      createdAt: DateTime.utc(2026, 5, 12, 12, 3),
    );
    final archivedLocal = historyItem(
      'local-archived',
      title: 'archived local',
      createdAt: DateTime.utc(2026, 5, 12, 12, 2),
    );
    final visibleSaved = historyItem(
      'saved-visible',
      title: 'visible saved',
      createdAt: DateTime.utc(2026, 5, 12, 12, 1),
    );
    final archivedSaved = historyItem(
      'saved-archived',
      title: 'archived saved',
      createdAt: DateTime.utc(2026, 5, 12, 12),
    );

    final merged = mergeProjectChatHistory(
      local: [visibleLocal, archivedLocal],
      saved: [visibleSaved, archivedSaved],
      archivedIds: {'local-archived', 'saved-archived'},
    );

    expect(
      merged.map((item) => item.chatId),
      ['local-visible', 'saved-visible'],
    );
  });

  test(
      'project chat history dedupes duplicate ids before stable newest-first sort',
      () {
    final olderDuplicate = historyItem(
      'chat-duplicate',
      title: 'older duplicate',
      createdAt: DateTime.utc(2026, 5, 12, 12),
    );
    final newerDuplicate = historyItem(
      'chat-duplicate',
      title: 'newer duplicate',
      createdAt: DateTime.utc(2026, 5, 12, 12, 5),
    );
    final newest = historyItem(
      'chat-newest',
      title: 'newest',
      createdAt: DateTime.utc(2026, 5, 12, 12, 6),
    );
    final oldest = historyItem(
      'chat-oldest',
      title: 'oldest',
      createdAt: DateTime.utc(2026, 5, 12, 11, 59),
    );

    final merged = mergeProjectChatHistory(
      local: const [],
      saved: [olderDuplicate, oldest, newerDuplicate, newest],
    );

    expect(
      merged.map((item) => item.chatId),
      ['chat-newest', 'chat-duplicate', 'chat-oldest'],
    );
    expect(merged[1].title, 'newer duplicate');
  });

  test('project chat history sorts latest activity before newest-created', () {
    final olderCreatedRecentlyUpdated = historyItem(
      'chat-recent-activity',
      title: 'recent activity',
      createdAt: DateTime.utc(2026, 5, 10, 12),
      updatedAt: DateTime.utc(2026, 5, 12, 12, 10),
    );
    final newerCreatedOlderActivity = historyItem(
      'chat-newer-created',
      title: 'newer created',
      createdAt: DateTime.utc(2026, 5, 12, 12, 9),
      updatedAt: DateTime.utc(2026, 5, 12, 12, 9),
    );
    final middleCreated = historyItem(
      'chat-middle-created',
      title: 'middle created',
      createdAt: DateTime.utc(2026, 5, 11, 12),
      updatedAt: DateTime.utc(2026, 5, 11, 12),
    );

    final merged = mergeProjectChatHistory(
      local: const [],
      saved: [
        newerCreatedOlderActivity,
        middleCreated,
        olderCreatedRecentlyUpdated
      ],
    );

    expect(
      merged.map((item) => item.chatId),
      ['chat-recent-activity', 'chat-newer-created', 'chat-middle-created'],
    );
  });

  test('activating a hydrated chat does not change its history order datetime',
      () {
    final store = ConversationStore();
    final oldActivity = DateTime.utc(2026, 5, 12, 12);
    final newerActivity = DateTime.utc(2026, 5, 12, 13);
    store.upsertSummary(ConversationSummary(
      chatId: 'chat-old',
      title: 'older chat',
      createdAt: DateTime.utc(2026, 5, 10),
      updatedAt: oldActivity,
      messageCount: 1,
    ));
    store.upsertSummary(ConversationSummary(
      chatId: 'chat-new',
      title: 'newer chat',
      createdAt: DateTime.utc(2026, 5, 11),
      updatedAt: newerActivity,
      messageCount: 1,
    ));

    store.activateHydrated(ChatConversation(
      id: 'chat-old',
      title: 'older chat',
      createdAt: DateTime.utc(2026, 5, 10),
    )..messages.add(ChatMessage.user('older chat')));

    final history = sortProjectChatHistoryByCreatedDesc(
      store.summaries.values.map(ProjectChatHistoryItem.fromSummary),
    );

    expect(history.map((item) => item.chatId), ['chat-new', 'chat-old']);
    expect(store.summaryFor('chat-old')?.updatedAt, oldActivity);
  });

  test('project chat history archive removal does not rotate remaining items',
      () {
    final first = historyItem(
      'chat-first',
      createdAt: DateTime.utc(2026, 5, 12, 12, 3),
    );
    final archived = historyItem(
      'chat-archived',
      createdAt: DateTime.utc(2026, 5, 12, 12, 2),
    );
    final second = historyItem(
      'chat-second',
      createdAt: DateTime.utc(2026, 5, 12, 12, 1),
    );
    final third = historyItem(
      'chat-third',
      createdAt: DateTime.utc(2026, 5, 12, 12),
    );

    final beforeArchive = mergeProjectChatHistory(
      local: const [],
      saved: [third, archived, first, second],
    );
    final afterArchive = mergeProjectChatHistory(
      local: const [],
      saved: [third, archived, first, second],
      archivedIds: {'chat-archived'},
    );

    expect(
      beforeArchive.map((item) => item.chatId),
      ['chat-first', 'chat-archived', 'chat-second', 'chat-third'],
    );
    expect(
      afterArchive.map((item) => item.chatId),
      ['chat-first', 'chat-second', 'chat-third'],
    );
  });

  test('marking a turn done clears running assistant tools', () {
    final assistant = ChatMessage.assistant('', turnDone: false);
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: 'sleep 10',
      output: '',
      isError: false,
      running: true,
    ));

    expect(assistant.tools['tool-1']?.running, isTrue);
    expect(assistant.displayElements.single.tool?.running, isTrue);

    assistant.markTurnDone(DateTime.utc(2026, 5, 13, 12));

    expect(assistant.turnDone, isTrue);
    expect(assistant.tools['tool-1']?.running, isFalse);
    expect(assistant.displayElements.single.tool?.running, isFalse);
  });

  test('vLLM anonymous completed tool updates sole running same-name tool', () {
    final assistant = ChatMessage.assistant(
      '',
      turnDone: false,
      conversationDisplayMode: ConversationDisplayMode.vllm,
    );
    assistant.upsertTool(RuntimeTool(
      id: '',
      name: 'Bash',
      input: '{"command":"pwd"}',
      output: '',
      isError: false,
      running: true,
    ));

    assistant.upsertTool(RuntimeTool(
      id: '',
      name: 'Bash',
      input: '',
      output: '/Users/dev/project',
      isError: false,
      running: false,
    ));

    final tools = assistant.displayElements
        .where((element) => element.kind == ConversationElementKind.tool)
        .map((element) => element.tool!)
        .toList();
    expect(tools, hasLength(1));
    expect(tools.single.running, isFalse);
    expect(tools.single.input, '{"command":"pwd"}');
    expect(tools.single.output, '/Users/dev/project');
    expect(assistant.tools, hasLength(1));
  });

  test(
      'vLLM anonymous completed tool does not guess with multiple running tools',
      () {
    final assistant = ChatMessage.assistant(
      '',
      turnDone: false,
      conversationDisplayMode: ConversationDisplayMode.vllm,
    );
    assistant.upsertTool(RuntimeTool(
      id: '',
      name: 'Bash',
      input: '{"command":"pwd"}',
      output: '',
      isError: false,
      running: true,
    ));
    assistant.upsertTool(RuntimeTool(
      id: '',
      name: 'Bash',
      input: '{"command":"ls"}',
      output: '',
      isError: false,
      running: true,
    ));

    assistant.upsertTool(RuntimeTool(
      id: '',
      name: 'Bash',
      input: '',
      output: 'ambiguous result',
      isError: false,
      running: false,
    ));

    final tools = assistant.displayElements
        .where((element) => element.kind == ConversationElementKind.tool)
        .map((element) => element.tool!)
        .toList();
    expect(tools, hasLength(3));
    expect(tools.where((tool) => tool.running), hasLength(2));
    expect(
        tools.where((tool) => tool.output == 'ambiguous result'), hasLength(1));
  });

  test('final assistant output appends missing streamed suffix', () {
    final assistant = ChatMessage.assistant('', turnDone: false);
    assistant.appendText('Here is the first part');

    final suffix = finalAssistantOutputToInsert(
      assistant,
      'Here is the first part and the missing tail.',
    );

    expect(suffix, ' and the missing tail.');
    assistant.insertTextBeforeToolsWhenEmpty(suffix);
    expect(assistant.text, 'Here is the first part and the missing tail.');
    expect(assistant.displayElements.single.text,
        'Here is the first part and the missing tail.');
  });

  test('final assistant output does not duplicate completed stream', () {
    final assistant = ChatMessage.assistant('', turnDone: false);
    assistant.appendText('Already fully streamed.');

    expect(
      finalAssistantOutputToInsert(assistant, 'Already fully streamed.'),
      isEmpty,
    );
  });

  test('final assistant output still ignores divergent non-local result', () {
    final assistant = ChatMessage.assistant('', turnDone: false);
    assistant.appendText('Streamed answer.');

    expect(
      finalAssistantOutputToInsert(assistant, 'Completely different answer.'),
      isEmpty,
    );
  });

  test('chat conversation hides AutoByTaste launch prefixes', () {
    final brainstorming = QueuedChatInput(
      id: 1,
      input:
          '/AutoByTaste run brainstorming --requirement "build a login flow"',
      displayText: 'Start brainstorming: build a login flow',
      attachments: const [],
    );
    final liveMode = QueuedChatInput(
      id: 2,
      input:
          '/AutoByTaste run brainstorming --requirement "optimize scrolling"',
      displayText: 'Start live AutoByTaste mode: optimize scrolling',
      attachments: const [],
    );

    expect(visibleQueuedInputText(brainstorming), 'build a login flow');
    expect(visibleQueuedInputText(liveMode), 'optimize scrolling');
    expect(
      formatChatMessageCopyText(
          ChatMessage.user(visibleQueuedInputText(brainstorming))),
      'build a login flow',
    );
    expect(
      formatChatMessageTranscript(
          ChatMessage.user('Start brainstorming: diagnose sidebar lag')),
      'diagnose sidebar lag',
    );
  });

  test('browser target helpers accept http urls for right-panel tabs', () {
    expect(isBrowserPreviewableTarget('https://example.com/page'), isTrue);
    expect(browserUriForTarget('https://example.com/page', '/repo').toString(),
        'https://example.com/page');
  });

  test('RightPanelCommand parses valid open_url payloads', () {
    final command = RightPanelCommand.fromJson({
      'id': 'cmd-1',
      'type': 'open_url',
      'source': 'agent',
      'payload': {'url': 'https://example.com/demo'},
    });

    expect(command.id, 'cmd-1');
    expect(command.type, RightPanelCommandType.openUrl);
    expect(command.source, RightPanelCommandSource.agent);
    expect(command.payloadString('url'), 'https://example.com/demo');
    expect(validateRightPanelCommand(command), isEmpty);
  });

  test('RightPanelCommand rejects unsupported URL schemes', () {
    final command = RightPanelCommand.openUrl(
      id: 'cmd-2',
      source: RightPanelCommandSource.agent,
      url: 'javascript:alert(1)',
    );

    expect(validateRightPanelCommand(command), 'unsupported URL scheme');
  });

  test('RightPanelCommand serializes show review file payloads', () {
    final command = RightPanelCommand.showReviewFile(
      id: 'cmd-review',
      path: 'lib/generated.dart',
    );

    expect(command.type, RightPanelCommandType.showReviewFile);
    expect(command.payloadString('path'), 'lib/generated.dart');
    expect(validateRightPanelCommand(command), isEmpty);
    expect(command.toJson()['type'], 'show_review_file');
  });

  test('RightPanelCommand parses and validates close_tab payloads', () {
    final command = RightPanelCommand.fromJson({
      'id': 'cmd-close',
      'type': 'close_tab',
      'source': 'agent',
      'payload': {
        'capabilityId': 'browser',
        'tabId': 'http://localhost:3000/',
      },
    });

    expect(command.type, RightPanelCommandType.closeTab);
    expect(command.payloadString('capabilityId'), 'browser');
    expect(command.payloadString('tabId'), 'http://localhost:3000/');
    expect(validateRightPanelCommand(command), isEmpty);
    expect(command.toJson()['type'], 'close_tab');
  });

  test('RightPanelCommand rejects close_tab without a known capability', () {
    expect(
      validateRightPanelCommand(
        RightPanelCommand.closeTab(capabilityId: ''),
      ),
      'missing capability id',
    );
    expect(
      validateRightPanelCommand(
        RightPanelCommand.closeTab(capabilityId: 'missing'),
      ),
      'unknown right-panel capability: missing',
    );
  });

  test('RightPanelCommandResult serializes command outcome', () {
    final result = RightPanelCommandResult.ok(
      commandId: 'cmd-3',
      message: 'Opened browser tab: example.com',
      selectedCapabilityId: 'browser',
      openedTabId: 'https://example.com',
    );

    expect(result.toJson(), {
      'commandId': 'cmd-3',
      'ok': true,
      'message': 'Opened browser tab: example.com',
      'selectedCapabilityId': 'browser',
      'openedTabId': 'https://example.com',
    });
  });

  test('RuntimeEvent parses ui_command payloads', () {
    final event = RuntimeEvent.fromJson({
      'type': 'ui_command',
      'uiCommand': {
        'id': 'cmd-4',
        'type': 'open_url',
        'source': 'agent',
        'payload': {'url': 'https://example.com/runtime'},
      },
    });

    expect(event.type, 'ui_command');
    expect(event.uiCommand?.id, 'cmd-4');
    expect(event.uiCommand?.type, RightPanelCommandType.openUrl);
    expect(event.uiCommand?.source, RightPanelCommandSource.agent);
    expect(
        event.uiCommand?.payloadString('url'), 'https://example.com/runtime');
  });

  test('formatRightPanelSnapshotForPrompt summarizes safe capabilities', () {
    const snapshot = RightPanelSnapshot(
      selectedCapabilityId: 'browser',
      capabilities: [
        RightPanelCapability(
          id: 'browser',
          title: 'Browser',
          kind: RightPanelCapabilityKind.browser,
          available: true,
          open: true,
          selected: true,
          commands: [
            RightPanelCommandSpec(
              type: RightPanelCommandType.openUrl,
              label: 'Open URL',
            ),
            RightPanelCommandSpec(
              type: RightPanelCommandType.focusTab,
              label: 'Focus tab',
            ),
          ],
          summary: RightPanelCapabilitySummary(
            status: 'ready',
            detail: 'Open tabs: example.com',
          ),
        ),
        RightPanelCapability(
          id: 'settings',
          title: 'Settings',
          kind: RightPanelCapabilityKind.settings,
          available: false,
          open: false,
          selected: false,
          commands: [
            RightPanelCommandSpec(
              type: RightPanelCommandType.showSettingsSection,
              label: 'Show section',
            ),
          ],
          summary: RightPanelCapabilitySummary(),
        ),
      ],
    );

    final summary = formatRightPanelSnapshotForPrompt(snapshot);

    expect(summary, contains('browser: open_url, focus_tab'));
    expect(summary, contains('ready'));
    expect(summary, isNot(contains('settings')));
  });

  test('summarizeToolInput extracts file paths from JSON input', () {
    expect(summarizeToolInput('{"path":"lib/main.dart"}'), 'lib/main.dart');
    expect(summarizeToolInput('{"filePath":"lib/app.dart"}'), 'lib/app.dart');
  });

  group('buildToolLineSummary compact file-changing titles', () {
    RuntimeTool tool({
      required String name,
      required Map<String, Object?> input,
      Map<String, Object?> output = const {},
      bool running = false,
      bool isError = false,
    }) {
      return RuntimeTool(
        id: 'tool-$name',
        name: name,
        input: jsonEncode(input),
        output: output.isEmpty ? '' : jsonEncode(output),
        isError: isError,
        running: running,
      );
    }

    test('todo_write title shows plan update label', () {
      final summary = buildToolLineSummary(tool(
        name: 'todo_write',
        input: {
          'todos': [
            {
              'content':
                  'Explore project context — check files, docs, recent commits',
              'activeForm': 'Exploring project context',
              'status': 'in_progress',
            },
          ],
        },
      ));

      expect(simplifyToolName('todo_write'), 'todo');
      expect(summary.title, 'updated plan');
      expect(summary.filePath, isEmpty);
    });

    test('running todo_write title shows progressive plan update label', () {
      final summary = buildToolLineSummary(tool(
        name: 'todo_write',
        input: {
          'todos': [
            {
              'content':
                  'Explore project context — check files, docs, recent commits',
              'activeForm': 'Exploring project context',
              'status': 'in_progress',
            },
          ],
        },
        running: true,
      ));

      expect(summary.title, 'updating plan');
      expect(summary.filePath, isEmpty);
    });

    test('write_file title includes basename and preserves full path', () {
      final summary = buildToolLineSummary(tool(
        name: 'write_file',
        input: {
          'path': '/repo/lib/example.dart',
          'content': 'void main() {}\n',
        },
      ));

      expect(summary.title, 'wrote example.dart');
      expect(summary.filePath, '/repo/lib/example.dart');
    });

    test('running write_file title uses progressive verb and basename', () {
      final summary = buildToolLineSummary(tool(
        name: 'write_file',
        input: {
          'path': '/repo/lib/example.dart',
          'content': 'void main() {}\n',
        },
        running: true,
      ));

      expect(summary.title, 'writing example.dart');
      expect(summary.filePath, '/repo/lib/example.dart');
    });

    test('edit_file title includes basename', () {
      final summary = buildToolLineSummary(tool(
        name: 'edit_file',
        input: {
          'path': '/repo/lib/example.dart',
          'old_string': 'old',
          'new_string': 'new',
        },
      ));

      expect(summary.title, 'edited example.dart');
      expect(summary.filePath, '/repo/lib/example.dart');
    });

    test('create_file title includes basename', () {
      final summary = buildToolLineSummary(tool(
        name: 'create_file',
        input: {
          'path': '/repo/config/example.json',
          'content': '{}\n',
        },
      ));

      expect(summary.title, 'created example.json');
      expect(summary.filePath, '/repo/config/example.json');
    });

    test('output result path overrides input path for compact title', () {
      final summary = buildToolLineSummary(tool(
        name: 'write_file',
        input: {
          'path': '/repo/input/original.dart',
          'content': 'void main() {}\n',
        },
        output: {
          'resultPath': '/repo/output/generated.dart',
        },
      ));

      expect(summary.title, 'wrote generated.dart');
      expect(summary.filePath, '/repo/output/generated.dart');
    });

    test('file-changing tool without path keeps fallback title', () {
      final summary = buildToolLineSummary(tool(
        name: 'write_file',
        input: {
          'content': 'void main() {}\n',
        },
      ));

      expect(summary.title, 'wrote');
      expect(summary.filePath, isEmpty);
    });
  });

  test('terminalToolDisplayOutput cleans wrapped bash failure JSON', () {
    final bashResult = jsonEncode({
      'stdout': 'first line\n',
      'stderr': 'go: cannot find main module, but found .git/config in /repo\n'
          '\tto create a module there, run:\n'
          '\tgo mod init\n',
      'interrupted': false,
      'returnCodeInterpretation': 'exit_code:1',
      'noOutputExpected': false,
    });
    final tool = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: jsonEncode({'command': 'go test ./...'}),
      output:
          'Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\n'
          'Output:\n'
          '$bashResult\n'
          'Error: bash command failed with exit_code:1',
      isError: true,
      running: false,
    );

    final display = terminalToolDisplayOutput(tool);

    expect(
        display,
        'first line\n'
        'go: cannot find main module, but found .git/config in /repo\n'
        '\tto create a module there, run:\n'
        '\tgo mod init');
    expect(display, isNot(contains('Tool execution failed')));
    expect(display, isNot(contains('Diagnose the failure')));
    expect(display, isNot(contains('{"stdout"')));
    expect(display, isNot(contains('Error: bash command failed')));
    expect(toolLineStatusText(tool), 'exit 1');
    expect(toolLineFailed(tool), isTrue);
  });

  test('terminalToolDisplayOutput joins plain bash stdout and stderr', () {
    final tool = RuntimeTool(
      id: 'call-2',
      name: 'bash',
      input: jsonEncode({'command': 'printf out; printf err >&2'}),
      output: jsonEncode({
        'stdout': 'out\n',
        'stderr': 'err\n',
        'interrupted': false,
        'returnCodeInterpretation': 'exit_code:2',
      }),
      isError: true,
      running: false,
    );

    expect(terminalToolDisplayOutput(tool), 'out\nerr');
    expect(toolLineStatusText(tool), 'exit 2');
  });

  test('terminalToolDisplayOutput hides no-output bash result JSON', () {
    final tool = RuntimeTool(
      id: 'call-no-output',
      name: 'bash',
      input: jsonEncode({'command': 'touch generated.txt'}),
      output: jsonEncode({
        'stdout': '',
        'stderr': '',
        'interrupted': false,
        'dangerouslyDisableSandbox': true,
        'noOutputExpected': true,
      }),
      isError: false,
      running: false,
    );

    final display = terminalToolDisplayOutput(tool);

    expect(display, isEmpty);
    expect(display, isNot(contains('{"stdout"')));
  });

  test('terminalToolDisplayOutput hides raw input JSON when output is empty',
      () {
    final tool = RuntimeTool(
      id: 'call-empty-output',
      name: 'bash',
      input: jsonEncode({
        'allowedMounts': [],
        'autoInstallMissingTools': true,
        'command': 'python3 tools/smoke_test.py',
        'dangerouslyDisableSandbox': false,
      }),
      output: '',
      isError: false,
      running: false,
    );

    final display = terminalToolDisplayOutput(tool);

    expect(display, isEmpty);
    expect(display, isNot(contains('allowedMounts')));
    expect(display, isNot(contains('autoInstallMissingTools')));
    expect(display, isNot(contains('{')));
  });

  test('terminalToolDisplayOutput strips wrapper when embedded JSON is absent',
      () {
    final tool = RuntimeTool(
      id: 'call-3',
      name: 'bash',
      input: jsonEncode({'command': 'broken'}),
      output:
          'Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\n'
          'Output:\n'
          'shell reported an unusual failure\n'
          'Error: bash command failed with exit_code:1',
      isError: true,
      running: false,
    );

    final display = terminalToolDisplayOutput(tool);

    expect(display, 'shell reported an unusual failure');
    expect(display, isNot(contains('Tool execution failed')));
    expect(display, isNot(contains('Diagnose the failure')));
    expect(display, isNot(contains('Error: bash command failed')));
  });

  test('terminalToolDisplayOutput leaves successful bash output clean', () {
    final tool = RuntimeTool(
      id: 'call-4',
      name: 'bash',
      input: jsonEncode({'command': 'printf ok'}),
      output: jsonEncode({
        'stdout': 'ok\n',
        'stderr': '',
        'interrupted': false,
        'returnCodeInterpretation': 'exit_code:0',
      }),
      isError: false,
      running: false,
    );

    expect(terminalToolDisplayOutput(tool), 'ok');
    expect(toolLineStatusText(tool), '');
  });

  test('terminalToolDisplayOutput preserves non-terminal output', () {
    final tool = RuntimeTool(
      id: 'call-5',
      name: 'read_file',
      input: jsonEncode({'path': 'README.md'}),
      output:
          'Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.\n'
          'Output:\n'
          'read failed\n'
          'Error: read failed',
      isError: true,
      running: false,
    );

    expect(terminalToolDisplayOutput(tool), tool.output);
  });

  test('RuntimeTool parses camelCase and snake_case image asset fields', () {
    final camel = RuntimeTool.fromJson({
      'id': 'tool-1',
      'name': 'browser_screenshot',
      'imagePaths': ['/tmp/camel.png'],
      'imageUrls': ['/api/image?path=%2Ftmp%2Fcamel.png'],
    });
    final snake = RuntimeTool.fromJson({
      'id': 'tool-2',
      'name': 'browser_screenshot',
      'image_paths': ['/tmp/snake.png'],
      'image_urls': ['/api/image?path=%2Ftmp%2Fsnake.png'],
    });

    expect(camel.imagePaths, ['/tmp/camel.png']);
    expect(camel.imageUrls, ['/api/image?path=%2Ftmp%2Fcamel.png']);
    expect(camel.hasImageAssets, isTrue);
    expect(snake.imagePaths, ['/tmp/snake.png']);
    expect(snake.imageUrls, ['/api/image?path=%2Ftmp%2Fsnake.png']);
  });

  test('PluginSummaryItem parses right sidebar UI metadata', () {
    final plugin = PluginSummaryItem.fromJson({
      'id': 'video@bundled',
      'name': 'video',
      'enabled': true,
      'ui': {
        'rightSidebarTabs': [
          {
            'id': 'video',
            'title': 'Video',
            'icon': 'movie',
            'tool': 'video',
            'inputLabel': 'Video objective',
            'defaultOpen': true,
            'actions': [
              {'id': 'new', 'label': 'New Plan', 'action': 'new'}
            ],
          }
        ],
      },
    });

    expect(plugin.hasRightSidebarTabs, isTrue);
    expect(plugin.ui.rightSidebarTabs.single.title, 'Video');
    expect(plugin.ui.rightSidebarTabs.single.actions.single.action, 'new');
    expect(
      pluginRightSidebarTabKey(plugin, plugin.ui.rightSidebarTabs.single),
      'video@bundled:video',
    );
  });

  test('PluginSummaryItem keeps bundled TikTok visible and named', () {
    final plugin = PluginSummaryItem.fromJson({
      'id': 'tiktok@bundled',
      'name': 'TikTok',
      'kind': 'bundled',
      'enabled': true,
      'state': 'validated',
      'toolCount': 1,
      'root': '/Users/dev/autobytaste/taste-code/go/plugins/tiktok',
      'description': 'TikTok MCP workflow guidance.',
      'ui': {
        'rightSidebarTabs': [
          {
            'id': 'tiktok',
            'title': 'TikTok',
            'icon': 'music_note',
            'tool': 'tiktok',
            'inputLabel': 'TikTok task or campaign brief',
            'defaultOpen': false,
            'actions': [
              {'id': 'research', 'label': 'Research Plan', 'action': 'research'}
            ],
          }
        ],
      },
    });

    expect(plugin.id, 'tiktok@bundled');
    expect(plugin.name, 'TikTok');
    expect(plugin.enabled, isTrue);
    expect(plugin.hasRightSidebarTabs, isTrue);
    expect(plugin.ui.rightSidebarTabs.single.title, 'TikTok');
    expect(
      pluginRightSidebarTabKey(plugin, plugin.ui.rightSidebarTabs.single),
      'tiktok@bundled:tiktok',
    );
  });

  test('PluginSummaryItem parses MCP summary', () {
    final plugin = PluginSummaryItem.fromJson({
      'id': 'github@external',
      'name': 'github',
      'enabled': true,
      'mcp': {
        'declaredCount': 2,
        'readyCount': 1,
        'blockedCount': 1,
        'failedCount': 0,
        'toolCount': 2,
        'toolNames': ['get_me', 'search_repositories'],
        'servers': [
          {
            'declaredName': 'github',
            'runtimeName': 'github',
            'transport': 'http',
            'url': 'https://api.githubcopilot.com/mcp/',
            'authType': 'oauth',
            'authRequired': true,
            'oauthStatus': 'auth_required',
            'canOAuthConnect': true,
            'state': 'ready',
          }
        ],
      },
    });

    expect(plugin.mcp.declaredCount, 2);
    expect(plugin.mcp.readyCount, 1);
    expect(plugin.mcp.needsSecrets, isTrue);
    expect(plugin.mcp.toolCount, 2);
    expect(plugin.mcp.toolNames, ['get_me', 'search_repositories']);
    expect(plugin.mcp.servers.single.usesOAuth, isTrue);
    expect(plugin.mcp.servers.single.canOAuthConnect, isTrue);
    expect(plugin.mcp.servers.single.url, 'https://api.githubcopilot.com/mcp/');
  });

  test('PluginMcpStatus parses server details without secret values', () {
    final status = PluginMcpStatus.fromJson({
      'pluginId': 'github@external',
      'summary': {
        'declaredCount': 1,
        'readyCount': 0,
        'blockedCount': 1,
        'failedCount': 0,
        'toolCount': 1,
        'toolNames': ['get_me'],
      },
      'servers': [
        {
          'declaredName': 'github',
          'runtimeName': 'plugin_github_external_github',
          'connectServer': 'github',
          'transport': 'http',
          'url': 'https://api.githubcopilot.com/mcp/',
          'authType': 'oauth',
          'authRequired': true,
          'oauthStatus': 'auth_required',
          'canOAuthConnect': true,
          'state': 'blocked_missing_secret',
          'missingSecrets': [
            {'key': 'GITHUB_TOKEN', 'prompt': 'GitHub token', 'scope': 'user'}
          ],
          'smokeTests': [
            {'name': 'me', 'tool': 'get_me', 'state': 'ready'}
          ],
        }
      ],
    });

    expect(status.pluginId, 'github@external');
    expect(status.summary.blockedCount, 1);
    expect(status.servers.single.isBlocked, isTrue);
    expect(status.servers.single.missingSecrets.single.key, 'GITHUB_TOKEN');
    expect(status.servers.single.smokeTests.single.tool, 'get_me');
    expect(status.servers.single.connectServer, 'github');
    expect(status.servers.single.transport, 'http');
    expect(status.servers.single.authType, 'oauth');
    expect(status.servers.single.usesOAuth, isTrue);
    expect(status.servers.single.canOAuthConnect, isTrue);
  });

  test('PluginMcpOAuthBeginResult parses authorization URL payload', () {
    final result = PluginMcpOAuthBeginResult.fromJson({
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

    expect(result.pluginId, 'github@bundled');
    expect(result.serverName, 'github');
    expect(result.connectServer, 'github');
    expect(result.opened, isTrue);
    expect(result.authorizationUrl, contains('github.com/login/oauth'));
    expect(result.auth['server'], 'github');
  });

  test('PluginMcpGuideResult parses created plugin response without secrets',
      () {
    final result = PluginMcpGuideResult.fromJson({
      'pluginId': 'user-mcp@external',
      'manifestPath': '/tmp/.tastecode/plugins/installed/user-mcp/plugin.json',
      'sourceKind': 'install_command',
      'serverName': 'github',
      'plugins': {
        'plugins': [
          {
            'id': 'user-mcp@external',
            'name': 'user-mcp',
            'enabled': true,
            'mcp': {
              'declaredCount': 1,
              'readyCount': 0,
              'blockedCount': 1,
              'failedCount': 0,
            },
          }
        ],
      },
    });

    expect(result.pluginId, 'user-mcp@external');
    expect(result.sourceKind, 'install_command');
    expect(result.serverName, 'github');
    expect(result.plugins.single.mcp.needsSecrets, isTrue);
  });

  test('PluginMcpGuideRequest serializes secret references and smoke tests',
      () {
    const request = PluginMcpGuideRequest(
      source: 'npx -y @modelcontextprotocol/server-github',
      serverName: 'github',
      bundleName: 'user-mcp',
      requiredSecrets: {'GITHUB_TOKEN': 'GitHub token'},
      smokeTests: [
        PluginMcpSmokeTestSpec(name: 'search', tool: 'search_repositories')
      ],
    );

    final json = request.toJson();
    expect(json['source'], 'npx -y @modelcontextprotocol/server-github');
    expect(json['requiredSecrets'], {'GITHUB_TOKEN': 'GitHub token'});
    expect(json.toString(), isNot(contains('secret-token')));
    expect((json['smokeTests'] as List).single,
        containsPair('tool', 'search_repositories'));
  });

  test('TasteCodeApi beginPluginMcpOAuth posts plugin server route', () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'pluginId': 'github@bundled',
        'serverName': 'github',
        'connectServer': 'github',
        'status': 'authorization_required',
        'authorizationUrl': 'https://github.com/login/oauth/authorize',
        'redirectUri': 'http://localhost:8765/callback',
        'message': 'Open authorization_url',
        'opened': true,
        'auth': {'server': 'github', 'status': 'authorization_required'},
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: client);

    final result = await api.beginPluginMcpOAuth(
      pluginId: 'github@bundled',
      serverName: 'github',
    );

    expect(client.method, 'POST');
    expect(client.path, '/api/plugins/github%40bundled/mcp/github/oauth');
    expect(result.status, 'authorization_required');
    expect(result.opened, isTrue);
  });

  test('McpProvidersResponse parses provider view without secret values', () {
    final response = McpProvidersResponse.fromJson({
      'providers': [
        {
          'id': 'github@external:github',
          'displayName': 'GitHub: github',
          'description': 'GitHub workflows',
          'origin': 'external_plugin',
          'pluginId': 'github@external',
          'pluginName': 'GitHub',
          'declaredName': 'github',
          'runtimeName': 'plugin_github_external_github',
          'transport': 'http',
          'url': 'https://api.githubcopilot.com/mcp/',
          'active': true,
          'status': 'blocked_missing_secret',
          'authType': 'oauth',
          'authRequired': true,
          'configKeys': ['GITHUB_TOKEN'],
          'missingSecrets': [
            {'key': 'GITHUB_TOKEN', 'prompt': 'GitHub token', 'scope': 'user'}
          ],
          'toolCount': 0,
          'declaredToolNames': ['get_me'],
        },
        {
          'id': 'mcp:filesystem',
          'displayName': 'filesystem',
          'origin': 'manual',
          'configScope': 'user',
          'runtimeName': 'filesystem',
          'transport': 'stdio',
          'command': 'npx',
          'args': ['-y', '@modelcontextprotocol/server-filesystem'],
          'active': true,
          'approvalPolicy': 'always',
          'status': 'ready',
          'configKeys': ['FILESYSTEM_ROOT'],
          'toolCount': 1,
          'tools': [
            {
              'name': 'read_file',
              'serverName': 'filesystem',
              'description': 'Read a file',
            }
          ],
          'promptCount': 1,
          'prompts': [
            {
              'name': 'summarize',
              'serverName': 'filesystem',
              'description': 'Summarize selected files',
              'arguments': [
                {
                  'name': 'topic',
                  'description': 'Summary topic',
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
              'serverName': 'filesystem',
            }
          ],
        },
      ],
      'failures': [
        {
          'pluginRoot': '/tmp/bad-plugin',
          'kind': 'manifest',
          'source': '/tmp/bad-plugin/plugin.json',
          'error': 'invalid manifest',
        }
      ],
    });

    final pluginProvider = response.providers.first;
    final manualProvider = response.providers.last;
    expect(pluginProvider.isPluginBacked, isTrue);
    expect(pluginProvider.needsSecrets, isTrue);
    expect(pluginProvider.usesOAuth, isTrue);
    expect(pluginProvider.availableToolNames, ['get_me']);
    expect(manualProvider.origin, 'manual');
    expect(manualProvider.approvalPolicy, 'always');
    expect(manualProvider.isReady, isTrue);
    expect(manualProvider.availableToolNames, ['read_file']);
    expect(manualProvider.promptCount, 1);
    expect(manualProvider.prompts.single.name, 'summarize');
    expect(manualProvider.prompts.single.arguments.single.required, isTrue);
    expect(manualProvider.resourceCount, 1);
    expect(manualProvider.resources.single.uri, 'file:///tmp/demo.md');
    expect(manualProvider.resources.single.mimeType, 'text/markdown');
    expect(response.failures.single.kind, 'manifest');
    expect(response.toString(), isNot(contains('secret-token')));
  });

  test('TasteCodeApi fetchMcpProviders calls provider collection route',
      () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'providers': [
          {
            'id': 'mcp:filesystem',
            'displayName': 'filesystem',
            'origin': 'manual',
            'runtimeName': 'filesystem',
            'active': true,
            'approvalPolicy': 'once',
            'status': 'ready',
            'toolCount': 0,
          }
        ],
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: client);

    final response = await api.fetchMcpProviders();

    expect(client.method, 'GET');
    expect(client.path, '/api/mcp/providers');
    expect(response.providers.single.id, 'mcp:filesystem');
    expect(response.providers.single.approvalPolicy, 'once');
  });

  test('TasteCodeApi MCP provider routes encode provider ids and bodies',
      () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({'providers': []}),
    );
    final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: client);

    await api.setMcpProviderSecret(
      id: 'github@external:github',
      key: 'GITHUB_TOKEN',
      value: 'secret-token',
    );

    expect(client.method, 'POST');
    expect(
      client.path,
      '/api/mcp/providers/github%40external%3Agithub/secret',
    );
    expect(client.body['key'], 'GITHUB_TOKEN');
    expect(client.body['value'], 'secret-token');
  });

  test('TasteCodeApi MCP provider detail, enable, retry, and OAuth routes',
      () async {
    final providerJson = {
      'id': 'github@external:github',
      'displayName': 'GitHub',
      'origin': 'external_plugin',
      'pluginId': 'github@external',
      'declaredName': 'github',
      'runtimeName': 'plugin_github_external_github',
      'active': true,
      'status': 'ready',
      'toolCount': 0,
    };

    final detailClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({'provider': providerJson}),
    );
    final detailApi =
        TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: detailClient);
    final detail = await detailApi.fetchMcpProvider('github@external:github');
    expect(detailClient.path, '/api/mcp/providers/github%40external%3Agithub');
    expect(detail.provider.isPluginBacked, isTrue);

    final enabledClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'providers': [providerJson]
      }),
    );
    final enabledApi =
        TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: enabledClient);
    await enabledApi.setMcpProviderEnabled('github@external:github', false);
    expect(
      enabledClient.path,
      '/api/mcp/providers/github%40external%3Agithub/enabled',
    );
    expect(enabledClient.body['enabled'], isFalse);

    final approvalClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'providers': [providerJson]
      }),
    );
    final approvalApi =
        TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: approvalClient);
    await approvalApi.setMcpProviderApprovalPolicy(
      'github@external:github',
      'always',
    );
    expect(
      approvalClient.path,
      '/api/mcp/providers/github%40external%3Agithub/approval',
    );
    expect(approvalClient.body['approvalPolicy'], 'always');

    final retryClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'providers': [providerJson]
      }),
    );
    final retryApi =
        TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: retryClient);
    await retryApi.retryMcpProvider('github@external:github');
    expect(
      retryClient.path,
      '/api/mcp/providers/github%40external%3Agithub/retry',
    );

    final oauthClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'pluginId': 'github@external',
        'serverName': 'github',
        'connectServer': 'github',
        'status': 'authorization_required',
      }),
    );
    final oauthApi =
        TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: oauthClient);
    final oauth =
        await oauthApi.beginMcpProviderOAuth('github@external:github');
    expect(
      oauthClient.path,
      '/api/mcp/providers/github%40external%3Agithub/oauth',
    );
    expect(oauth.status, 'authorization_required');
  });

  test('MCP marketplace install models parse parameters and providers', () {
    final response = McpProviderInstallTemplateResponse.fromJson({
      'providerId': 'mcp:github',
      'serverKey': 'github',
      'displayName': 'GitHub',
      'configPreview': '{"env":{"TOKEN":"[env:GITHUB_TOKEN]"}}',
      'parameters': [
        {
          'name': 'githubToken',
          'type': 'secret',
          'description': 'GitHub token',
          'secret': true,
          'defaultEnv': 'GITHUB_TOKEN',
        }
      ],
      'providers': {
        'providers': [
          {
            'id': 'mcp:github',
            'displayName': 'GitHub',
            'origin': 'marketplace',
            'runtimeName': 'github',
            'active': false,
            'status': 'disabled',
            'toolCount': 0,
          }
        ],
      },
    });

    expect(response.providerId, 'mcp:github');
    expect(response.parameters.single.secret, isTrue);
    expect(response.providers.providers.single.origin, 'marketplace');

    const request = McpProviderInstallTemplateRequest(
      template: McpMarketplaceTemplate(
        key: 'github',
        name: 'GitHub',
        description: 'GitHub MCP',
        transport: '',
        command: 'npx',
        args: ['-y', '@modelcontextprotocol/server-github'],
        env: {'GITHUB_TOKEN': '{{githubToken@secret::GitHub token}}'},
        url: '',
        homepage: 'https://github.com/modelcontextprotocol/servers',
        sourceUrl: '',
      ),
      secretEnv: {'githubToken': 'GITHUB_TOKEN'},
      enabled: false,
    );
    final json = request.toJson();
    expect(json['template'], isA<Map<String, Object?>>());
    expect(json['secretEnv'], {'githubToken': 'GITHUB_TOKEN'});
    expect(json.toString(), isNot(contains('ghp_secret')));
  });

  test('TasteCodeApi MCP marketplace install and deeplink routes', () async {
    final installClient = _CaptureJsonClient(
      statusCode: 201,
      responseBody: jsonEncode({
        'providerId': 'mcp:docs',
        'serverKey': 'docs',
        'displayName': 'Docs',
        'configPreview': '{"url":"https://docs.example.test/mcp"}',
        'parameters': [],
        'providers': {'providers': []},
      }),
    );
    final installApi =
        TasteCodeApi(baseUrl: 'http://runtime.test', client: installClient);

    final install = await installApi.installMcpProviderTemplate(
      const McpProviderInstallTemplateRequest(
        template: McpMarketplaceTemplate(
          key: 'docs',
          name: 'Docs',
          description: '',
          transport: '',
          command: '',
          url: 'https://docs.example.test/mcp',
          homepage: '',
          sourceUrl: '',
        ),
      ),
    );

    expect(install.providerId, 'mcp:docs');
    expect(installClient.method, 'POST');
    expect(installClient.path, '/api/mcp/providers/install-template');

    final deepLinkClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'template': {
          'key': 'docs',
          'name': 'Docs',
          'url': 'https://docs.example.test/mcp',
        },
        'configPreview': '{"url":"https://docs.example.test/mcp"}',
        'parameters': [],
        'missing': [],
      }),
    );
    final deepLinkApi =
        TasteCodeApi(baseUrl: 'http://runtime.test', client: deepLinkClient);

    final preview = await deepLinkApi.previewMcpProviderDeepLink(
      'tastecode://install-mcp#abc',
    );

    expect(preview.template.key, 'docs');
    expect(deepLinkClient.method, 'POST');
    expect(deepLinkClient.path, '/api/mcp/providers/install-deeplink');
  });

  test('TasteCodeApi MCP custom provider install route serializes settings',
      () async {
    final client = _CaptureJsonClient(
      statusCode: 201,
      responseBody: jsonEncode({
        'providerId': 'mcp:manual:internal-tools',
        'serverKey': 'internal-tools',
        'displayName': 'Internal Tools',
        'providers': {'providers': []},
        'installed': true,
        'activationStatus': 'disabled',
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://runtime.test', client: client);

    final response = await api.installMcpProviderCustom(
      const McpProviderInstallCustomRequest(
        serverKey: ' internal-tools ',
        displayName: ' Internal Tools ',
        description: ' Team MCP ',
        url: ' https://example.com/mcp ',
        transport: 'sse',
        headers: {'X-Team': 'platform'},
        headersHelper: 'node ./headers.js',
        bearerToken: 'secret-token',
        enabled: false,
        approvalPolicy: 'on-request',
      ),
    );

    expect(response.providerId, 'mcp:manual:internal-tools');
    expect(response.installed, isTrue);
    expect(response.activationStatus, 'disabled');
    expect(client.method, 'POST');
    expect(client.path, '/api/mcp/providers/install-custom');
    expect(client.body, {
      'serverKey': 'internal-tools',
      'url': 'https://example.com/mcp',
      'displayName': 'Internal Tools',
      'description': 'Team MCP',
      'transport': 'sse',
      'headers': {'X-Team': 'platform'},
      'headersHelper': 'node ./headers.js',
      'bearerToken': 'secret-token',
      'enabled': false,
      'approvalPolicy': 'on-request',
    });
  });

  test('TasteCodeApi MCP marketplace catalog route parses templates', () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'templates': [
          {
            'key': 'docs',
            'name': 'Docs',
            'url': 'https://docs.example.test/mcp',
          }
        ],
        'sourceUrl': 'https://catalog.example.test/servers.json',
        'cached': true,
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://runtime.test', client: client);

    final catalog = await api.fetchMcpProviderCatalog(
      url: 'https://catalog.example.test/servers.json',
    );

    expect(catalog.templates.single.key, 'docs');
    expect(catalog.cached, isTrue);
    expect(client.method, 'GET');
    expect(
      client.path,
      '/api/mcp/providers/catalog?url=https%3A%2F%2Fcatalog.example.test%2Fservers.json',
    );
  });

  test('pluginSidebarActionPrompt builds generic plugin run slash command', () {
    final plugin = PluginSummaryItem.fromJson({
      'id': 'voice@bundled',
      'name': 'voice',
      'enabled': true,
      'ui': {
        'rightSidebarTabs': [
          {
            'id': 'voice',
            'title': 'Voice',
            'tool': 'voice',
            'actions': [
              {'id': 'new', 'label': 'New Plan', 'action': 'new'}
            ],
          }
        ],
      },
    });
    final tab = plugin.ui.rightSidebarTabs.single;
    final action = tab.actions.single;

    expect(
      pluginSidebarActionPrompt(
        plugin: plugin,
        tab: tab,
        action: action,
        input: 'dub this clip',
      ),
      '/plugin run voice {"action":"new","args":"dub this clip","objective":"dub this clip"}',
    );
  });

  test(
      'RuntimeTool merge preserves screenshot image assets during result update',
      () {
    final running = RuntimeTool(
      id: 'tool-1',
      name: 'browser_screenshot',
      input: '{}',
      output: '',
      imagePaths: const ['/tmp/shot.png'],
      imageUrls: const ['/api/image?path=%2Ftmp%2Fshot.png'],
      isError: false,
      running: true,
    );
    final done = RuntimeTool(
      id: 'tool-1',
      name: 'browser_screenshot',
      input: '{}',
      output: '{"screenshot_path":"/tmp/shot.png"}',
      isError: false,
      running: false,
    );

    final merged = mergeRuntimeTool(running, done);

    expect(merged.imagePaths, ['/tmp/shot.png']);
    expect(merged.imageUrls, ['/api/image?path=%2Ftmp%2Fshot.png']);
    expect(merged.running, isFalse);
  });

  test('RuntimeTool summaryOnly drops payload fields for compacted chats', () {
    final compact = RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"cat huge.log"}',
      output: 'large output',
      imagePaths: const ['/tmp/shot.png'],
      imageUrls: const ['/api/image?path=%2Ftmp%2Fshot.png'],
      isError: true,
      running: true,
    ).summaryOnly();

    expect(compact.id, 'tool-1');
    expect(compact.name, 'bash');
    expect(compact.input, isEmpty);
    expect(compact.output, isEmpty);
    expect(compact.imagePaths, isEmpty);
    expect(compact.imageUrls, isEmpty);
    expect(compact.isError, isTrue);
    expect(compact.running, isTrue);
  });

  test('inactive assistant retention protects interactive background chats',
      () {
    final background = ChatConversation(
      id: 'background',
      title: 'Background',
      status: 'running',
    );
    expect(
      shouldRetainInactiveAssistantDetail(background, active: false),
      isFalse,
    );
    expect(
      shouldRetainInactiveAssistantDetail(background, active: true),
      isTrue,
    );

    final queued = ChatConversation(id: 'queued', title: 'Queued')
      ..queuedInputs = [
        QueuedChatInput(
          id: 1,
          input: 'next prompt',
          displayText: 'next prompt',
          attachments: const [],
        ),
      ];
    expect(
      shouldRetainInactiveAssistantDetail(queued, active: false),
      isTrue,
    );

    final waiting = ChatConversation(
      id: 'waiting',
      title: 'Waiting',
      status: 'waiting for approval',
    );
    expect(
      shouldRetainInactiveAssistantDetail(waiting, active: false),
      isTrue,
    );

    final asking = ChatConversation(id: 'asking', title: 'Asking')
      ..activeAssistant = ChatMessage.assistant('', turnDone: false);
    asking.activeAssistant!.appendAsk(RuntimeAsk(
      id: 'ask-1',
      question: 'Continue?',
      options: const ['Yes', 'No'],
      multiple: false,
    ));
    expect(
      shouldRetainInactiveAssistantDetail(asking, active: false),
      isTrue,
    );
  });

  test('inactive summary tool compacts payloads unless detail is protected',
      () {
    final tool = RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"cat huge.log"}',
      output: 'large output',
      imagePaths: const ['/tmp/shot.png'],
      imageUrls: const ['/api/image?path=%2Ftmp%2Fshot.png'],
      isError: false,
      running: true,
    );

    final background = ChatConversation(
      id: 'background',
      title: 'Background',
      status: 'running',
    );
    final compact = runtimeToolForInactiveSummary(
      background,
      tool,
      active: false,
    );
    expect(compact.input, isEmpty);
    expect(compact.output, isEmpty);
    expect(compact.imagePaths, isEmpty);
    expect(compact.imageUrls, isEmpty);
    expect(compact.running, isTrue);

    final waiting = ChatConversation(
      id: 'waiting',
      title: 'Waiting',
      status: 'waiting for approval',
    );
    final retained = runtimeToolForInactiveSummary(
      waiting,
      tool,
      active: false,
    );
    expect(retained.input, tool.input);
    expect(retained.output, tool.output);
    expect(retained.imagePaths, tool.imagePaths);
    expect(retained.imageUrls, tool.imageUrls);
  });

  test('ConversationSummary updates from chat without retaining detail', () {
    final chat = ChatConversation(
      id: 'chat-1',
      title: 'Background chat',
      workspacePath: '/repo',
      status: 'running',
    );
    chat.messages.add(ChatMessage.user('Build the dashboard'));
    final assistant = ChatMessage.assistant('Very long markdown body');
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"echo hello"}',
      output: '',
      isError: false,
      running: true,
    ));
    chat.messages.add(assistant);

    final summary = ConversationSummary.fromChat(chat, active: false);

    expect(summary.chatId, 'chat-1');
    expect(summary.workspacePath, '/repo');
    expect(summary.title, 'Build the dashboard');
    expect(summary.preview, 'Very long markdown body');
    expect(summary.running, isTrue);
    expect(summary.status, 'running');
    expect(summary.messageCount, 2);
    expect(summary.toolCount, 1);
    expect(summary.hydrated, isFalse);
  });

  test('ConversationSummary does not mark completed tool history running', () {
    final chat = ChatConversation(
      id: 'chat-complete',
      title: 'Completed chat',
      workspacePath: '/repo',
      status: 'ready',
    );
    chat.messages.add(ChatMessage.user('Run tests'));
    final assistant = ChatMessage.assistant('Done.');
    assistant.upsertTool(RuntimeTool(
      id: 'tool-done',
      name: 'bash',
      input: '{"command":"flutter test"}',
      output: 'All tests passed',
      isError: false,
      running: false,
    ));
    chat.messages.add(assistant);

    final summary = ConversationSummary.fromChat(chat, active: false);

    expect(summary.toolCount, 1);
    expect(summary.running, isFalse);
    expect(ProjectChatHistoryItem.fromSummary(summary).running, isFalse);
  });

  test('ConversationSummary ignores stale running tools on terminal chats', () {
    final chat = ChatConversation(
      id: 'chat-stale-tool',
      title: 'Completed with stale tool',
      workspacePath: '/repo',
      status: 'ready',
    );
    chat.messages.add(ChatMessage.user('Run tests'));
    final assistant = ChatMessage.assistant('Done.');
    assistant.upsertTool(RuntimeTool(
      id: 'tool-stale',
      name: 'bash',
      input: '{"command":"flutter test"}',
      output: '',
      isError: false,
      running: true,
    ));
    chat.messages.add(assistant);

    final summary = ConversationSummary.fromChat(chat, active: false);

    expect(summary.toolCount, 1);
    expect(summary.running, isFalse);
  });

  test('ConversationSummary applies background text as preview only', () {
    final summary = ConversationSummary(
      chatId: 'chat-1',
      title: 'Background chat',
      workspacePath: '/repo',
    );

    final updated =
        summary.applyBackgroundText('first chunk ').applyBackgroundText(
              'second chunk',
            );

    expect(updated.preview, 'first chunk second chunk');
    expect(updated.messageCount, 0);
    expect(updated.toolCount, 0);
    expect(updated.hydrated, isFalse);
  });

  test('ConversationDetail hydrates from project chat conversation', () {
    final project = ProjectChatConversation(
      chatId: 'chat-2',
      title: 'Hydrated chat',
      messages: [
        ProjectChatMessage(role: 'user', text: 'Hello'),
        ProjectChatMessage(role: 'assistant', text: 'Hi there'),
      ],
    );

    final detail = ConversationDetail.fromProjectConversation(
      project,
      workspacePath: '/repo',
    );

    expect(detail.chat.id, 'chat-2');
    expect(detail.chat.workspacePath, '/repo');
    expect(detail.chat.messages, hasLength(2));
    expect(detail.hydratedThrough, isNotEmpty);
  });

  test('Project chat hydration preserves vLLM reasoning and tool elements', () {
    final project = ProjectChatConversation.fromJson({
      'chatId': 'chat-vllm',
      'title': 'vLLM chat',
      'modelRoute': {
        'providerId': 'vllm',
        'providerLabel': 'vLLM',
        'model': 'qwen3',
      },
      'messages': [
        {
          'role': 'assistant',
          'text': 'I will read README.README is clear.',
          'reasoning': 'I will inspect the file first.',
          'conversationDisplayMode': 'vllm',
          'elements': [
            {
              'kind': 'reasoning',
              'text': 'I will inspect the file first.',
            },
            {
              'kind': 'text',
              'text': 'I will read README.',
            },
            {
              'kind': 'tool',
              'tool': {
                'id': 'tool-1',
                'name': 'read_file',
                'input': '{"path":"README.md"}',
              },
            },
            {
              'kind': 'text',
              'text': 'README is clear.',
            },
          ],
        },
      ],
    });

    final chat = project.toChatConversation(workspacePath: '/repo');
    final assistant = chat.messages.single;

    expect(assistant.usesVLLMConversationDisplay, isFalse);
    expect(assistant.conversationDisplayMode, ConversationDisplayMode.codex);
    expect(assistant.renderReasoningTextAsRaw, isTrue);
    expect(
      assistant.displayElements.map((element) => element.kind).toList(),
      [
        ConversationElementKind.reasoning,
        ConversationElementKind.text,
        ConversationElementKind.tool,
        ConversationElementKind.text,
      ],
    );
    expect(
        assistant.displayElements.first.text, 'I will inspect the file first.');
    expect(assistant.displayElements[2].tool?.name, 'read_file');
    expect(formatChatMessageCopyText(assistant),
        'I will read README.\n\nREADME is clear.');
  });

  test('Project chat hydration auto-fixes persisted vLLM display to Codex', () {
    final vllmProject = ProjectChatConversation.fromJson({
      'chatId': 'chat-vllm-auto-fix',
      'title': 'vLLM chat',
      'modelRoute': {
        'providerId': 'vllm',
        'providerLabel': 'vLLM',
        'model': 'qwen3',
      },
      'messages': [
        {
          'role': 'assistant',
          'conversationDisplayMode': 'vllm',
          'elements': [
            {'kind': 'reasoning', 'text': 'Plan.'},
            {'kind': 'text', 'text': 'I will inspect.'},
            {
              'kind': 'tool',
              'tool': {
                'id': 'tool-1',
                'name': 'read_file',
                'input': '{"path":"README.md"}',
              },
            },
            {'kind': 'text', 'text': 'Done.'},
          ],
        },
      ],
    }).toChatConversation();
    final codexProject = ProjectChatConversation.fromJson({
      'chatId': 'chat-codex-reference',
      'title': 'Codex chat',
      'modelRoute': {
        'providerId': 'codex',
        'providerLabel': 'Codex',
        'model': 'gpt-5.5',
      },
      'messages': [
        {
          'role': 'assistant',
          'conversationDisplayMode': 'codex',
          'elements': [
            {'kind': 'reasoning', 'text': 'Plan.'},
            {'kind': 'text', 'text': 'I will inspect.'},
            {
              'kind': 'tool',
              'tool': {
                'id': 'tool-1',
                'name': 'read_file',
                'input': '{"path":"README.md"}',
              },
            },
            {'kind': 'text', 'text': 'Done.'},
          ],
        },
      ],
    }).toChatConversation();

    final vllmAssistant = vllmProject.messages.single;
    final codexAssistant = codexProject.messages.single;

    expect(
        vllmAssistant.conversationDisplayMode, ConversationDisplayMode.codex);
    expect(vllmAssistant.usesVLLMConversationDisplay, isFalse);
    expect(
      vllmAssistant.displayElements.map((element) => element.kind).toList(),
      codexAssistant.displayElements.map((element) => element.kind).toList(),
    );
    expect(formatChatMessageCopyText(vllmAssistant),
        formatChatMessageCopyText(codexAssistant));
  });

  test('Project chat hydration parses legacy text payloads for vLLM routes',
      () {
    final project = ProjectChatConversation.fromJson({
      'chatId': 'chat-vllm-legacy',
      'title': 'vLLM chat',
      'modelRoute': {
        'providerId': 'vllm',
        'providerLabel': 'vLLM',
        'model': 'qwen3',
      },
      'messages': [
        {
          'role': 'assistant',
          'text': '<think>plan</think>Final answer.',
        },
      ],
    });

    final assistant = project.toChatConversation().messages.single;

    expect(assistant.usesVLLMConversationDisplay, isTrue);
    expect(assistant.conversationDisplayMode, ConversationDisplayMode.vllm);
    expect(
      assistant.displayElements.map((element) => element.kind).toList(),
      [ConversationElementKind.reasoning, ConversationElementKind.text],
    );
    expect(assistant.displayElements[0].text, 'plan');
    expect(assistant.displayElements[1].text, 'Final answer.');
  });

  test('ConversationStore caches hydrated detail without changing active chat',
      () {
    final store = ConversationStore(
      cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 3),
    );
    final active = ChatConversation(
      id: 'chat-active',
      title: 'Active chat',
      workspacePath: '/repo',
    );
    final inactive = ChatConversation(
      id: 'chat-inactive',
      title: 'Inactive chat',
      workspacePath: '/repo',
    );
    inactive.messages.add(ChatMessage.user('Saved question'));
    inactive.messages.add(ChatMessage.assistant('Saved answer'));

    store.activateHydrated(active);
    store.cacheHydratedDetail(ConversationDetail(chat: inactive));

    expect(store.activeChatId, 'chat-active');
    expect(store.detailFor('chat-inactive')?.chat.messages.length, 2);
    expect(store.summaryFor('chat-inactive')?.hydrated, isTrue);
    expect(store.summaryFor('chat-inactive')?.active, isFalse);
    expect(store.summaryFor('chat-active')?.active, isTrue);
  });

  test('ConversationStore activates loading summary without hydrating it', () {
    final store = ConversationStore();
    store.upsertSummary(ConversationSummary(
      chatId: 'chat-a',
      title: 'A',
      active: true,
    ));
    store.upsertSummary(ConversationSummary(
      chatId: 'chat-b',
      title: 'B',
    ));

    store.activate('chat-b.r0001');

    expect(store.activeChatId, 'chat-b');
    expect(store.summaryFor('chat-a')?.active, isFalse);
    expect(store.summaryFor('chat-b')?.active, isTrue);
    expect(store.summaryFor('chat-b')?.hydrated, isFalse);
    expect(store.detailFor('chat-b'), isNull);
  });

  test('ConversationStore compacts least recently used inactive detail', () {
    final store = ConversationStore(
      cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 1),
    );
    final first = ChatConversation(id: 'chat-1', title: 'One');
    final second = ChatConversation(id: 'chat-2', title: 'Two');
    final third = ChatConversation(id: 'chat-3', title: 'Three');

    store.activateHydrated(first);
    store.activateHydrated(second);
    store.activateHydrated(third);

    expect(store.detailFor('chat-3'), isNotNull);
    expect(store.detailFor('chat-2'), isNotNull);
    expect(store.detailFor('chat-1'), isNull);
    expect(store.activeChatId, 'chat-3');
  });

  test('ConversationStore keeps background text out of hydrated detail', () {
    final store = ConversationStore(
      cachePolicy: const ConversationDetailCachePolicy(maxHydratedInactive: 1),
    );
    final active = ChatConversation(id: 'active', title: 'Active');
    store.activateHydrated(active);
    store.upsertSummary(ConversationSummary(chatId: 'background', title: 'Bg'));

    store.applyBackgroundText('background', 'large streamed chunk');

    expect(store.detailFor('background'), isNull);
    expect(store.summaryFor('background')!.preview, 'large streamed chunk');
    expect(store.summaryFor('background')!.running, isTrue);
    expect(store.detailFor('active'), isNotNull);
  });

  test('ConversationStore can append late text without restarting summary', () {
    final store = ConversationStore();
    store.upsertSummary(ConversationSummary(
      chatId: 'complete',
      title: 'Complete',
      preview: 'Done.',
      running: false,
      waiting: false,
      status: 'ready',
    ));

    store.applyBackgroundText(
      'complete',
      'late chunk',
      running: false,
      waiting: false,
      status: 'ready',
    );

    final summary = store.summaryFor('complete')!;
    expect(summary.preview, 'Done. late chunk');
    expect(summary.running, isFalse);
    expect(summary.waiting, isFalse);
    expect(summary.status, 'ready');
  });

  test('ConversationStore handles ten background streams compactly', () {
    final store = ConversationStore(
      cachePolicy: ConversationDetailCachePolicy.forMobile(),
    );
    final active = ChatConversation(id: 'active', title: 'Active');
    store.activateHydrated(active);

    for (var chatIndex = 0; chatIndex < 10; chatIndex += 1) {
      final chatId = 'background-$chatIndex';
      store.upsertSummary(ConversationSummary(chatId: chatId, title: chatId));
      for (var chunk = 0; chunk < 50; chunk += 1) {
        store.applyBackgroundText(chatId, 'chunk-$chunk ');
      }
    }

    expect(store.detailFor('active'), isNotNull);
    for (var chatIndex = 0; chatIndex < 10; chatIndex += 1) {
      final chatId = 'background-$chatIndex';
      expect(store.detailFor(chatId), isNull);
      expect(store.summaryFor(chatId)!.preview, isNotEmpty);
    }
  });

  test('ProjectChatHistoryItem parses live summary fields', () {
    final item = ProjectChatHistoryItem.fromJson({
      'chatId': 'chat-1',
      'title': 'Live chat',
      'preview': 'still running',
      'turnCount': 2,
      'userCount': 2,
      'assistantCount': 1,
      'messageCount': 3,
      'active': false,
      'running': true,
      'status': 'running',
    });

    expect(item.running, isTrue);
    expect(item.status, 'running');
    expect(item.messageCount, 3);
  });

  test('ProjectChatConversation parses loadedThrough metadata', () {
    final conversation = ProjectChatConversation.fromJson({
      'chatId': 'chat-1',
      'title': 'Hydrated',
      'loadedThrough': '2026-05-09T00:00:00Z',
      'loadedThroughSeq': 42,
      'messages': [
        {'role': 'user', 'text': 'hello'},
      ],
    });

    expect(conversation.loadedThrough, '2026-05-09T00:00:00Z');
    expect(conversation.loadedThroughSeq, 42);
    final detail = ConversationDetail.fromProjectConversation(conversation);
    expect(detail.hydratedThrough, '2026-05-09T00:00:00Z');
    expect(detail.hydratedThroughSeq, 42);
  });

  test('projectNameFromPath derives readable project names', () {
    expect(
        projectNameFromPath('/Users/dev/workspace/taste-code'), 'taste-code');
    expect(
        projectNameFromPath('/Users/dev/workspace/taste-code/'), 'taste-code');
    expect(projectNameFromPath(''), 'Project');
    expect(normalizeWorkspacePath('/Users/dev/project/'), '/Users/dev/project');
    expect(
        sameWorkspacePath('/Users/dev/project/', '/Users/dev/project'), isTrue);
  });

  test('local chat history archive moves jsonl files into archive storage',
      () async {
    final workspace =
        await io.Directory.systemTemp.createTemp('tc-ui-archive-');
    addTearDown(() async {
      if (await workspace.exists()) {
        await workspace.delete(recursive: true);
      }
    });
    final session = io.File(joinWorkspacePath(
      workspace.path,
      const ['.tastecode', 'sessions', 'session-1.jsonl'],
    ));
    await session.parent.create(recursive: true);
    await session.writeAsString('{"role":"user"}\n');

    final archived = await archiveLocalProjectChatHistoryFiles(
      workspacePath: workspace.path,
      chatId: 'session-1',
    );

    final archivedFile = io.File(joinWorkspacePath(
      workspace.path,
      const ['.tastecode', 'archive', 'sessions', 'session-1.jsonl'],
    ));
    expect(archived, 1);
    expect(await session.exists(), isFalse);
    expect(await archivedFile.exists(), isTrue);
  });

  test('local chat history archive ignores inaccessible session listings',
      () async {
    final workspace =
        await io.Directory.systemTemp.createTemp('tc-ui-archive-');
    addTearDown(() async {
      final sessions = io.Directory(joinWorkspacePath(
        workspace.path,
        const ['.tastecode', 'sessions'],
      ));
      if (!io.Platform.isWindows && await sessions.exists()) {
        await io.Process.run('chmod', ['700', sessions.path]);
      }
      if (await workspace.exists()) {
        await workspace.delete(recursive: true);
      }
    });
    final sessions = io.Directory(joinWorkspacePath(
      workspace.path,
      const ['.tastecode', 'sessions'],
    ));
    await sessions.create(recursive: true);
    if (!io.Platform.isWindows) {
      await io.Process.run('chmod', ['000', sessions.path]);
    }

    final archived = await archiveLocalProjectChatHistoryFiles(
      workspacePath: workspace.path,
      chatId: 'session-1',
    );

    expect(archived, 0);
  });

  test('assistant artifact links resolve relative to the workspace', () {
    final links = extractArtifactFileLinks(
      'Updated lib/main.dart, reports/downloads-smoke.xlsx, and '
          '/repo/.planning/ROADMAP.md. Also wrote sheets/budget.xlsm. '
          'Saved a legacy spreadsheet as budget.xls. '
          'External https://example.com/image.png is ignored.',
      '/repo',
    );

    expect(links.map((link) => link.reviewPath), [
      'lib/main.dart',
      'reports/downloads-smoke.xlsx',
      '.planning/ROADMAP.md',
      'sheets/budget.xlsm',
      'budget.xls',
    ]);
    expect(links.first.absolutePath, '/repo/lib/main.dart');
    expect(links[1].absolutePath, '/repo/reports/downloads-smoke.xlsx');
    expect(markdownArtifactPath('lib/main.dart', '/repo'), 'lib/main.dart');
    expect(markdownArtifactPath('reports/downloads-smoke.xlsx', '/repo'),
        'reports/downloads-smoke.xlsx');
    expect(markdownArtifactPath('https://example.com/a.md', '/repo'), isEmpty);
  });

  test(
      'selected artifact path matches diff paths from relative or absolute input',
      () {
    expect(
      artifactReviewPath(
          '/repo/clients/flutter/tastecode_ui/lib/main.dart', '/repo'),
      'clients/flutter/tastecode_ui/lib/main.dart',
    );
    expect(
      artifactPathMatchesDiff(
        'clients/flutter/tastecode_ui/lib/main.dart',
        'clients/flutter/tastecode_ui/lib/main.dart',
      ),
      isTrue,
    );
    expect(
      artifactPathMatchesDiff(
        '/repo/clients/flutter/tastecode_ui/lib/main.dart',
        'clients/flutter/tastecode_ui/lib/main.dart',
      ),
      isTrue,
    );
  });

  test('new chat welcome question can include current project', () {
    expect(
      newChatWelcomeQuestion(projectName: 'taste-code', index: 2),
      'What should I build with taste-code?',
    );
    expect(
      newChatWelcomeQuestion(projectName: '', index: 2),
      'What should I build with this project?',
    );
    expect(newChatWelcomeFontSize(width: 620, text: 'Short question?'), 26);
    expect(
      newChatWelcomeFontSize(
        width: 320,
        text: 'What should I build with a very long project namespace?',
      ),
      20,
    );
  });

  test('GSD mode helpers label, toggle, and insert build-plan prompts', () {
    expect(tasteCodeUIModeLabel(TasteCodeUIMode.defaultMode), 'Default');
    expect(tasteCodeUIModeLabel(TasteCodeUIMode.gsd), 'GSD');
    expect(tasteCodeUIModeLabel(TasteCodeUIMode.AutoByTaste), 'AutoByTaste');
    expect(tasteCodeUIModeLabel(TasteCodeUIMode.featureManager),
        'Feature Manager');
    expect(tasteCodeUIModeLabel(TasteCodeUIMode.pluginMcp), 'Plugin MCP');
    expect(tasteCodeUIModeLabel(TasteCodeUIMode.plan), 'Plan');
    expect(tasteCodeUIModeLabel(TasteCodeUIMode.design), 'Design');
    expect(
      tasteCodeUIModeTooltip(TasteCodeUIMode.defaultMode),
      'Current mode: Default. Change workflow mode.',
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.defaultMode),
      TasteCodeUIMode.gsd,
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.gsd),
      TasteCodeUIMode.AutoByTaste,
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.AutoByTaste),
      TasteCodeUIMode.featureManager,
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.featureManager),
      TasteCodeUIMode.pluginMcp,
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.pluginMcp),
      TasteCodeUIMode.plan,
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.plan),
      TasteCodeUIMode.design,
    );
    expect(
      toggledTasteCodeUIMode(TasteCodeUIMode.design),
      TasteCodeUIMode.defaultMode,
    );

    expect(
      gsdProductBuilderPrompt('new'),
      '/gsd new auto=true "Build a macOS app for"',
    );
    expect(
      gsdNewProductPrompt(r'Build a "quote" \ test'),
      r'/gsd new auto=true "Build a \"quote\" \\ test"',
    );
    expect(gsdProductBuilderPresetBriefs(), hasLength(3));
    expect(
      gsdProductBuilderPresetBriefs().first,
      contains('autonomous coding phases'),
    );
    expect(gsdProductBuilderPrompt('improve'), '/gsd explore');
    expect(
      gsdProductBuilderPrompt('website'),
      '/gsd copy https://example.com "pricing page" fidelity="as similar as possible"',
    );
    expect(gsdProductBuilderPrompt('progress'), '/gsd status');
    expect(gsdProductBuilderPrompt('roadmap'), '/gsd roadmap_analyze');
    expect(gsdProductBuilderPrompt('phase'), '/gsd begin 1');
    expect(gsdProductBuilderPrompt('build'), '/automation');
    expect(gsdProductBuilderPrompt('continue'), '/automation continue');
    expect(gsdProductBuilderPrompt('complete'), '/gsd complete 1');
    expect(gsdProductBuilderPrompt('advanced'), '/gsd ');
    expect(pluginMcpBuilderPrompt(),
        '/AutoByTaste run tastecode-plugin-mcp-builder');
    expect(
      pluginMcpBuilderPrompt('Build a GitHub MCP workflow'),
      '/AutoByTaste run tastecode-plugin-mcp-builder "Build a GitHub MCP workflow"',
    );
    expect(
      pluginMcpModePromptForInput(
        'build a plugin manager tab',
        injectBuilder: true,
      ),
      '/AutoByTaste run tastecode-plugin-mcp-builder "build a plugin manager tab"',
    );
    expect(
      pluginMcpModePromptForInput(
        '/AutoByTaste status',
        injectBuilder: true,
      ),
      '/AutoByTaste status',
    );
    expect(
      pluginMcpModeDisplayText(
        'build a plugin manager tab',
        injectedBuilder: true,
      ),
      'plugin mcp: "build a plugin manager tab"',
    );
    expect(
      shouldInjectPluginMcpBuilderPrompt(
        pluginMcpMode: true,
        input: 'review MCP config',
        hasAttachments: false,
      ),
      isTrue,
    );
    expect(
      shouldInjectPluginMcpBuilderPrompt(
        pluginMcpMode: false,
        input: 'review MCP config',
        hasAttachments: false,
      ),
      isFalse,
    );
  });

  test(
      'ProjectAutoByTasteState parses status, milestones, actions, and validation',
      () {
    final state = ProjectAutoByTasteState.fromJson({
      'project_id': 'proj-1',
      'active': true,
      'skill': 'brainstorming',
      'status': 'active',
      'blocked': true,
      'next_required': 'context_explored',
      'milestones': {'context_explored': false},
      'available_actions': [
        {
          'id': 'start_brainstorming',
          'label': 'Start brainstorming',
          'skill': 'brainstorming'
        }
      ],
      'last_error': {
        'code': 'AutoByTaste_milestone_blocked',
        'message': 'blocked',
        'missing_prerequisites': ['context_explored']
      }
    });

    expect(state.projectId, 'proj-1');
    expect(state.active, isTrue);
    expect(state.skill, 'brainstorming');
    expect(state.milestones['context_explored'], isFalse);
    expect(state.availableActions.single.id, 'start_brainstorming');
    expect(state.lastError!.missingPrerequisites, ['context_explored']);
  });

  test('ProjectAutoByTasteState.withError preserves active workflow fields',
      () {
    final active = ProjectAutoByTasteState.fromJson({
      'project_id': 'proj-1',
      'active': true,
      'skill': 'brainstorming',
      'status': 'active',
      'blocked': true,
      'next_required': 'context_explored',
      'milestones': {'context_explored': false},
      'available_actions': [
        {
          'id': 'start_brainstorming',
          'label': 'Start brainstorming',
          'skill': 'brainstorming'
        }
      ],
    });

    final failed = active.withError(
      const AutoByTasteValidationError(
        code: 'AutoByTaste_refresh_failed',
        message: 'AutoByTaste refresh failed',
      ),
    );

    expect(failed.active, isTrue);
    expect(failed.skill, 'brainstorming');
    expect(failed.status, 'active');
    expect(failed.nextRequired, 'context_explored');
    expect(failed.milestones['context_explored'], isFalse);
    expect(failed.availableActions, hasLength(1));
    expect(failed.lastError?.code, 'AutoByTaste_refresh_failed');
    expect(failed.lastError?.message, 'AutoByTaste refresh failed');
  });

  test('ProjectAutoByTasteState.withoutError clears stale errors', () {
    const errored = ProjectAutoByTasteState(
      projectId: 'proj-1',
      active: true,
      skill: 'brainstorming',
      status: 'active',
      blocked: true,
      nextRequired: 'context_explored',
      milestones: {'context_explored': false},
      availableActions: [],
      lastError: AutoByTasteValidationError(
        code: 'AutoByTaste_start_failed',
        message: 'AutoByTaste start failed',
      ),
    );

    final cleared = errored.withoutError();

    expect(cleared.active, isTrue);
    expect(cleared.skill, 'brainstorming');
    expect(cleared.lastError, isNull);
  });

  test('ProjectAutoByTasteState helpers expose badges and enabled milestones',
      () {
    final state = ProjectAutoByTasteState.fromJson({
      'project_id': 'proj-1',
      'active': true,
      'skill': 'brainstorming',
      'status': 'awaiting_user_review',
      'blocked': true,
      'next_required': 'user_review_approved',
      'milestones': {
        'spec_written': true,
        'spec_committed': true,
        'spec_self_reviewed': true
      }
    });

    expect(autoByTasteStatusLabel(state.status), 'Awaiting review');
    expect(
        canRequestAutoByTasteMilestone(state, 'user_review_approved'), isTrue);
    expect(canRequestAutoByTasteMilestone(state, 'design_approved'), isFalse);
  });

  test('ProjectAutoByTasteStreamEvent parses ready frames without state', () {
    final event = ProjectAutoByTasteStreamEvent.fromSseFrame(
      'event: ready\n'
      'data: {"project_id":"proj-1"}',
    );

    expect(event.type, 'ready');
    expect(event.projectId, 'proj-1');
    expect(event.state, isNull);
    expect(event.connected, isTrue);
  });

  test('ProjectAutoByTasteStreamEvent parses state frames', () {
    final event = ProjectAutoByTasteStreamEvent.fromSseFrame(
      'event: AutoByTaste_state_changed\n'
      'data: {"type":"AutoByTaste_state_changed","project_id":"proj-1","state":{"project_id":"proj-1","active":true,"skill":"brainstorming","status":"active","blocked":true,"next_required":"context_explored","milestones":{"context_explored":false}}}',
    );

    expect(event.type, 'AutoByTaste_state_changed');
    expect(event.projectId, 'proj-1');
    expect(event.connected, isTrue);
    expect(event.state?.active, isTrue);
    expect(event.state?.skill, 'brainstorming');
  });

  test('AutoByTaste stream connection helper treats state events as connected',
      () {
    final stateEvent = ProjectAutoByTasteStreamEvent.fromSseFrame(
      'event: AutoByTaste_state_changed\n'
      'data: {"state":{"project_id":"proj-1","active":true,"status":"active"}}',
    );
    const namedEvent = ProjectAutoByTasteStreamEvent(
      type: 'heartbeat',
      projectId: 'proj-1',
      connected: false,
    );
    const emptyEvent = ProjectAutoByTasteStreamEvent(
      type: '',
      projectId: '',
      connected: false,
    );

    expect(shouldMarkAutoByTasteStreamConnected(stateEvent), isTrue);
    expect(shouldMarkAutoByTasteStreamConnected(namedEvent), isTrue);
    expect(shouldMarkAutoByTasteStreamConnected(emptyEvent), isFalse);
  });

  test('TasteCodeApi sends AutoByTaste milestone requests to project endpoint',
      () async {
    final client = _CaptureJsonClient(
        statusCode: 200,
        responseBody: jsonEncode({
          'project_id': 'proj 1',
          'active': true,
          'skill': 'brainstorming',
          'status': 'active',
          'next_required': 'spec_written',
          'milestones': {'context_explored': true},
        }));
    final api = TasteCodeApi(baseUrl: 'http://runtime.test', client: client);

    final state = await api.requestProjectAutoByTasteMilestone(
      'proj 1',
      'spec_written',
      note: 'done',
      specPath: 'docs/spec.md',
      specCommit: 'abc123',
    );

    expect(state.projectId, 'proj 1');
    expect(client.method, 'POST');
    expect(
        client.path, '/api/gateway/projects/proj%201/AutoByTaste/milestones');
    expect(client.body['milestone'], 'spec_written');
    expect(client.body['note'], 'done');
    expect(client.body['spec_path'], 'docs/spec.md');
    expect(client.body['spec_commit'], 'abc123');
  });

  test('TasteCodeApi.startProjectAutoByTaste sends brainstorming requirement',
      () async {
    final client = _CaptureJsonClient(
      statusCode: 201,
      responseBody: jsonEncode({
        'project_id': 'proj-1',
        'active': true,
        'skill': 'brainstorming',
        'requirement': 'make sign-in easier',
        'status': 'active',
        'blocked': true,
        'next_required': 'context_explored',
        'milestones': {'context_explored': false},
        'available_actions': [],
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://localhost:8765', client: client);

    final state = await api.startProjectAutoByTaste(
      'proj-1',
      args: 'make sign-in easier',
    );

    expect(state.requirement, 'make sign-in easier');
    expect(client.method, 'POST');
    expect(client.path, '/api/gateway/projects/proj-1/AutoByTaste/start');
    expect(client.body, {
      'skill': 'brainstorming',
      'args': 'make sign-in easier',
    });
  });

  test('TasteCodeApi.startProjectAutoByTaste can request transformer mode',
      () async {
    final client = _CaptureJsonClient(
      statusCode: 201,
      responseBody: jsonEncode({
        'project_id': 'proj-1',
        'active': true,
        'skill': 'brainstorming',
        'mode': 'transformer',
        'requirement': 'build pairing recovery',
        'auto_clear_spec_gate': true,
        'workflow_stage': 'spec',
        'status': 'active',
        'blocked': true,
        'next_required': 'context_explored',
        'milestones': {'context_explored': false},
        'available_actions': [],
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://localhost:8765', client: client);

    final state = await api.startProjectAutoByTaste(
      'proj-1',
      skill: 'brainstorming',
      args: 'build pairing recovery',
      mode: 'transformer',
    );

    expect(state.isTransformer, isTrue);
    expect(state.requirement, 'build pairing recovery');
    expect(client.method, 'POST');
    expect(client.path, '/api/gateway/projects/proj-1/AutoByTaste/start');
    expect(client.body, {
      'skill': 'brainstorming',
      'args': 'build pairing recovery',
      'mode': 'transformer',
    });
  });

  test('TasteCodeApi parses project AutoByTaste SSE state frames', () async {
    final streamClient = _CaptureStreamClient(
      statusCode: 200,
      responseBody: 'event: AutoByTaste_state\n'
          'data: {"state":{"project_id":"proj-1","active":true,"skill":"brainstorming","status":"active"}}\n\n',
    );
    final api = TasteCodeApi(
      baseUrl: 'http://runtime.test',
      streamClientFactory: () => streamClient,
    );

    final states = await api.streamProjectAutoByTaste('proj 1').toList();

    expect(states.single.projectId, 'proj-1');
    expect(states.single.skill, 'brainstorming');
    expect(streamClient.method, 'GET');
    expect(
        streamClient.path, '/api/gateway/projects/proj%201/AutoByTaste/events');
    expect(streamClient.closed, isTrue);
  });

  test('GSD builder helpers create guided command payloads', () {
    final command = gsdNewProductCommand(
      idea: 'A tool for planning invoices',
      productType: GsdProductType.dashboardAdmin,
      depth: GsdBuildDepth.businessReady,
      workspacePath: '/Users/dev/autobytaste/taste-code',
    );

    expect(command, startsWith('/gsd new auto=true "'));
    expect(command, contains('A tool for planning invoices'));
    expect(command, contains('Product type: Dashboard or admin panel.'));
    expect(command, contains('Build depth: Business Ready.'));
    expect(command, contains('auth, analytics, deployment'));
    expect(
      command,
      contains('Workspace root: /Users/dev/autobytaste/taste-code.'),
    );
    expect(command, contains('Use absolute paths under this workspace root'));

    expect(gsdProductTypeLabel(GsdProductType.aiAssistant), 'AI assistant');
    expect(gsdBuildDepthLabel(GsdBuildDepth.mvp), 'Polished MVP');
    expect(
      gsdBuildDepthDescription(GsdBuildDepth.prototype),
      contains('Smallest useful version'),
    );
    expect(
      gsdCopyWebsitePrompt(
        url: '',
        feature: '',
        fidelity: GsdCopyFidelity.adaptToProject,
      ),
      '/gsd copy https://example.com "homepage flow" fidelity="adapt to current project"',
    );
    expect(
      defaultGsdRoadmapPreviewSteps().map((step) => step.title),
      contains('Start build session'),
    );
    expect(gsdStepStatusLabel(GsdStepStatus.blocked), 'Needs attention');
  });

  test('GSD planning file status detects .planning files in workspace tree',
      () {
    final root = FileEntry(
      name: 'repo',
      path: '/repo',
      isDir: true,
      children: [
        FileEntry(
          name: '.planning',
          path: '/repo/.planning',
          isDir: true,
          children: [
            FileEntry(
              name: 'PROJECT.md',
              path: '/repo/.planning/PROJECT.md',
              isDir: false,
              children: const [],
            ),
            FileEntry(
              name: 'ROADMAP.md',
              path: '/repo/.planning/ROADMAP.md',
              isDir: false,
              children: const [],
            ),
          ],
        ),
      ],
    );

    final statuses = gsdPlanningFileStatuses(root);

    expect(fileEntryContainsPath(root, '.planning/ROADMAP.md'), isTrue);
    expect(fileEntryContainsPath(root, '.planning/STATE.md'), isFalse);
    expect(statuses.where((file) => file.exists).map((file) => file.name), [
      'PROJECT.md',
      'ROADMAP.md',
    ]);
    expect(statuses.singleWhere((file) => file.name == 'STATE.md').exists,
        isFalse);
  });

  test('context progress clamps and formats token counts', () {
    expect(contextProgressPercent(used: 300000, max: 256000), 1.0);
    expect(contextProgressPercent(used: 128000, max: 256000), 0.5);
    expect(displayContextUsed(used: 300000, max: 256000), 256000);
    expect(formatContextUsage(used: 300000, max: 256000), '256k+');
    expect(formatContextTokens(256000), '256k');
    expect(formatContextTokens(1250000), '1.3m');
  });

  test(
      'runtime context records over-limit estimates without overfilling display',
      () {
    final context = RuntimeContext.fromJson({
      'used': 300000,
      'max': 256000,
    });

    expect(context.used, 256000);
    expect(context.rawUsed, 300000);
    expect(context.max, 256000);
    expect(context.overLimit, isTrue);
    expect(context.displayUsed, 256000);

    final cappedContext = RuntimeContext.fromJson({
      'used': 256000,
      'rawUsed': 300000,
      'max': 256000,
      'overLimit': true,
    });
    expect(cappedContext.used, 256000);
    expect(cappedContext.rawUsed, 300000);
    expect(cappedContext.overLimit, isTrue);
    expect(
      runtimeContextDisplayChanged(context, cappedContext),
      isFalse,
    );

    final lowerContext = RuntimeContext.fromJson({
      'used': 128000,
      'max': 256000,
    });
    expect(
      runtimeContextDisplayChanged(lowerContext, context),
      isTrue,
    );
  });

  test('runtime context over-limit notice is chat-ready', () {
    final context = RuntimeContext.fromJson({
      'used': 300000,
      'max': 256000,
    });

    final notice = formatRuntimeContextOverLimitNotice(context);

    expect(notice, contains('Context warning'));
    expect(notice, contains('300k used'));
    expect(notice, contains('limit 256k'));
    expect(notice, contains('compact automatically'));
  });

  test('runtime compaction parses and formats diagnostic details', () {
    final compaction = RuntimeCompaction.fromJson({
      'reason': 'emergency_threshold_compact',
      'taskKind': 'debug',
      'backupId': 'backup-1',
      'removedMessageCount': 3,
      'beforeTokens': 120000,
      'afterTokens': 32000,
    });

    expect(compaction.reason, 'emergency_threshold_compact');
    expect(compaction.taskKind, 'debug');
    expect(compaction.backupId, 'backup-1');
    expect(compaction.removedMessageCount, 3);
    expect(compaction.beforeTokens, 120000);
    expect(compaction.afterTokens, 32000);

    final notice = formatRuntimeCompactionNotice(compaction);
    expect(notice, contains('context compacted'));
    expect(notice, isNot(contains('reason:')));
    expect(notice, isNot(contains('emergency threshold compact')));
    expect(notice, isNot(contains('task:')));
    expect(notice, isNot(contains('backup:')));
    expect(notice, contains('120k -> 32k'));
    expect(notice, contains('removed 3 messages'));
    expect(notice, contains('continuing'));
  });

  test('RuntimeAutoByTasteStatus parses active gate status', () {
    final status = RuntimeAutoByTasteStatus.fromJson({
      'active': true,
      'skill': 'brainstorming',
      'gate': 'brainstorming_hard_gate',
      'status': 'active',
      'next_required': 'context_explored',
      'blocked': true,
      'spec_path': '',
    });

    expect(status.active, isTrue);
    expect(status.skill, 'brainstorming');
    expect(status.blocked, isTrue);
    expect(status.label, 'brainstorming · gate active');
  });

  test('RuntimeAutoByTasteStatus handles missing object as inactive', () {
    final status = RuntimeAutoByTasteStatus.fromJson(null);
    expect(status.active, isFalse);
    expect(status.label, 'AutoByTaste inactive');
  });

  test('RuntimeSession parses AutoByTaste status from session payload', () {
    final session = RuntimeSession.fromJson({
      'model': 'gpt-5',
      'provider': 'codex',
      'sessionId': 'session-1',
      'autosavePath': '',
      'sessionBackend': 'jsonl',
      'sessionUri': 'file:///repo/.tastecode/sessions/session-1.jsonl',
      'permissionMode': 'danger-full-access',
      'cwd': '/repo',
      'providerHealth': 'connected',
      'providerError': '',
      'contextUsed': 0,
      'contextMax': 262000,
      'AutoByTaste': {
        'active': true,
        'skill': 'brainstorming',
        'gate': 'brainstorming_hard_gate',
        'status': 'active',
        'next_required': 'context_explored',
        'blocked': true,
      },
    });

    expect(session.AutoByTaste.active, isTrue);
    expect(session.AutoByTaste.label, 'brainstorming · gate active');
    expect(session.sessionBackend, 'jsonl');
    expect(
        session.sessionUri, 'file:///repo/.tastecode/sessions/session-1.jsonl');
  });

  test('RuntimeEvent parses streamed AutoByTaste status', () {
    final event = RuntimeEvent.fromJson({
      'type': 'AutoByTaste_state_changed',
      'AutoByTaste': {
        'active': true,
        'skill': 'brainstorming',
        'status': 'awaiting_user_review',
      },
    });

    expect(event.autoByTaste?.active, isTrue);
    expect(event.autoByTaste?.label, 'brainstorming · awaiting user review');
  });

  test('fresh chat context resets usage but keeps model max window', () {
    final session = RuntimeSession(
      model: 'gpt-5.5',
      provider: 'codex',
      sessionId: 'session-old',
      autosavePath: '/repo/.tastecode/sessions/session-old.jsonl',
      permissionMode: 'danger-full-access',
      cwd: '/repo',
      providerHealth: 'connected',
      providerError: '',
      contextUsed: 182000,
      contextMax: 262000,
    );

    final context = freshChatRuntimeContext(session);

    expect(context, isNotNull);
    expect(context!.used, 0);
    expect(context.max, 262000);
  });

  test('newLocalChatId includes timestamp to avoid backend session collisions',
      () {
    final first = newLocalChatId(
      1,
      now: DateTime.fromMicrosecondsSinceEpoch(1778000000000000),
    );
    final second = newLocalChatId(
      1,
      now: DateTime.fromMicrosecondsSinceEpoch(1778000000000001),
    );

    expect(first, 'local-1778000000000000-1');
    expect(second, 'local-1778000000000001-1');
    expect(first, isNot(second));
  });

  test('tool timeout output is classified as failed not success', () {
    final timeout = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '{"command":"sleep 1"}',
      output:
          '{"interrupted":true,"returnCodeInterpretation":"timeout","stderr":"Command interrupted: timeout"}',
      isError: true,
      running: false,
    );
    final ok = RuntimeTool(
      id: 'call-2',
      name: 'bash',
      input: '{"command":"printf ok"}',
      output: '{"stdout":"ok","interrupted":false}',
      isError: false,
      running: false,
    );

    expect(toolLineStatusText(timeout), 'timeout');
    expect(toolLineFailed(timeout), isTrue);
    expect(toolLineSucceeded(timeout), isFalse);
    expect(toolLineFailed(ok), isFalse);
    expect(toolLineSucceeded(ok), isTrue);
  });

  test('legacy timeout marker with stdout displays as completed run result',
      () {
    final tool = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input:
          '{"command":"rg -n \\"settingsDTO\\" go/internal/webui/server.go | sed -n \\"1,220p\\""}',
      output: jsonEncode({
        'stdout':
            'go/internal/webui/server.go:265:type settingsResponse struct\n'
                'go/internal/webui/server.go:655:func handleSettings()\n',
        'stderr': 'Command interrupted: timeout',
        'interrupted': true,
        'returnCodeInterpretation': 'timeout',
      }),
      isError: false,
      running: false,
    );

    final preview = toolOutputPreview(tool);
    final details = formatToolFriendlyDetails(tool);

    expect(toolLineStatusText(tool), '');
    expect(toolLineFailed(tool), isFalse);
    expect(toolLineSucceeded(tool), isTrue);
    expect(preview, contains('stdout 2 lines'));
    expect(preview, isNot(contains('timeout')));
    expect(preview, isNot(contains('stderr')));
    expect(details, contains('result: stdout 2 lines'));
    expect(details, isNot(contains('Command interrupted: timeout')));
  });

  test('write file tool details include content data in expanded view', () {
    final tool = RuntimeTool(
      id: 'call-write',
      name: 'write_file',
      input: jsonEncode({
        'path': '/repo/lib/generated.dart',
        'content': 'class Generated {\n  const Generated();\n}\n',
      }),
      output: jsonEncode({
        'file': {
          'filePath': '/repo/lib/generated.dart',
        },
      }),
      isError: false,
      running: false,
    );

    final labels = buildToolFriendlyDetails(tool)
        .map((detail) => '${detail.label}: ${detail.value}')
        .toList();
    final details = labels.join('\n');

    expect(details, contains('file: /repo/lib/generated.dart'));
    expect(details, contains('content: class Generated'));
    expect(details, contains('const Generated();'));
    expect(details, contains('result: /repo/lib/generated.dart · written'));
  });

  test('write file compact title survives compacted tool output', () {
    final tool = RuntimeTool(
      id: 'call-write-compacted',
      name: 'write_file',
      input:
          '[tool input compacted]\n--- preserved head ---\n{"content":"# hello\\n","path":"/repo/docs/generated.md"',
      output: '[tool output compacted for provider context]\n'
          'Tool: write_file\n'
          '--- preserved head ---\n'
          '{"type":"create","filePath":"/repo/docs/generated.md","content":"# hello\\n"',
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    final activity = buildTurnActivitySummaryDisplay(
      tools: [tool],
      summary: null,
      workspacePath: '/repo',
    );

    expect(summary.filePath, '/repo/docs/generated.md');
    expect(summary.title, 'wrote generated.md');
    expect(toolHumanLabel(tool), 'wrote generated.md');
    expect(activity.collapsedLabel, contains('wrote generated.md'));
  });

  test('write file tool synthesizes review diff when output omits git diff',
      () {
    final tool = RuntimeTool(
      id: 'call-write-diff',
      name: 'write_file',
      input: jsonEncode({
        'path': '/repo/lib/generated.dart',
        'content': 'class Generated {\n  const Generated();\n}\n',
      }),
      output: jsonEncode({
        'file': {'filePath': '/repo/lib/generated.dart'},
      }),
      isError: false,
      running: false,
    );

    final rawDiff = extractToolRawDiff(tool, workspacePath: '/repo');
    final files = parseReviewDiffFiles(rawDiff);

    expect(rawDiff,
        contains('diff --git a/lib/generated.dart b/lib/generated.dart'));
    expect(rawDiff, contains('+++ b/lib/generated.dart'));
    expect(rawDiff, contains('+class Generated {'));
    expect(files, hasLength(1));
    expect(files.single.path, 'lib/generated.dart');
    expect(files.single.added, 3);
    expect(files.single.removed, 0);
  });

  test('edit file tool synthesizes review diff from old and new strings', () {
    final tool = RuntimeTool(
      id: 'call-edit-diff',
      name: 'edit_file',
      input: jsonEncode({
        'path': '/repo/lib/generated.dart',
        'old_string': 'class Generated {}\n',
        'new_string': 'class Generated {\n  const Generated();\n}\n',
      }),
      output: jsonEncode({
        'file': {'filePath': '/repo/lib/generated.dart'},
      }),
      isError: false,
      running: false,
    );

    final rawDiff = extractToolRawDiff(tool, workspacePath: '/repo');
    final files = parseReviewDiffFiles(rawDiff);

    expect(rawDiff, contains('-class Generated {}'));
    expect(rawDiff, contains('+class Generated {'));
    expect(files, hasLength(1));
    expect(files.single.path, 'lib/generated.dart');
    expect(files.single.added, 3);
    expect(files.single.removed, 1);
  });

  test('legacy timeout marker with python file error is not shown as timeout',
      () {
    final tool = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: jsonEncode({
        'command':
            "python3 - <<'PY'\nfrom pathlib import Path\nPath('missing.txt').read_text()\nPY",
      }),
      output: jsonEncode({
        'stdout':
            'Traceback (most recent call last):\n  File "<stdin>", line 3, in <module>\nFileNotFoundError: [Errno 2] No such file or directory: missing.txt\n',
        'stderr': 'Command interrupted: timeout',
        'interrupted': true,
        'returnCodeInterpretation': 'timeout',
      }),
      isError: false,
      running: false,
    );

    final preview = toolOutputPreview(tool);

    expect(toolLineStatusText(tool), 'error');
    expect(toolLineFailed(tool), isTrue);
    expect(toolLineSucceeded(tool), isFalse);
    expect(preview, contains('error'));
    expect(preview, contains('stdout'));
    expect(preview, isNot(contains('timeout')));
    expect(isStaleToolTimeoutOutput(tool.output), isFalse);
  });

  test('legacy timeout marker with python import error shows module failure',
      () {
    final tool = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: jsonEncode({
        'command':
            "python3 - <<'PY'\nfrom PIL import Image\nImage.open('/tmp/upload.jpg')\nPY",
      }),
      output: jsonEncode({
        'stdout': 'Traceback (most recent call last):\n',
        'stderr':
            '  File "<stdin>", line 1, in <module>\nModuleNotFoundError: No module named \'PIL\'\nCommand interrupted: timeout',
        'interrupted': true,
        'returnCodeInterpretation': 'timeout',
      }),
      isError: true,
      running: false,
    );

    final preview = toolOutputPreview(tool);

    expect(toolLineStatusText(tool), 'error');
    expect(toolLineFailed(tool), isTrue);
    expect(toolLineSucceeded(tool), isFalse);
    expect(preview, contains('ModuleNotFoundError'));
    expect(preview, contains('PIL'));
    expect(preview, isNot(contains('timeout')));
    expect(preview, isNot(contains('Traceback')));
  });

  test('legacy timeout marker with find no such file shows stdout error', () {
    final tool = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: jsonEncode({
        'command':
            "find clients/flutter/tastecode_ui/lib -maxdepth 3 -type f -name '*.dart' -print",
      }),
      output: jsonEncode({
        'stdout':
            'find: clients/flutter/tastecode_ui/lib: No such file or directory\n',
        'stderr': 'Command interrupted: timeout',
        'interrupted': true,
        'returnCodeInterpretation': 'timeout',
      }),
      isError: true,
      running: false,
    );

    final preview = toolOutputPreview(tool);

    expect(toolLineStatusText(tool), 'error');
    expect(toolLineFailed(tool), isTrue);
    expect(toolLineSucceeded(tool), isFalse);
    expect(preview, contains('find: clients/flutter'));
    expect(preview, contains('No such file or directory'));
    expect(preview, isNot(contains('timeout')));
    expect(isStaleToolTimeoutOutput(tool.output), isFalse);
  });

  test('raw terminal timeout text with find error previews real stdout', () {
    final tool = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: 'find clients/flutter/tastecode_ui/lib -maxdepth 3',
      output:
          'result: timeout\nstdout: find: clients/flutter/tastecode_ui/lib: No such file or directory\nstderr: Command interrupted: timeout',
      isError: true,
      running: false,
    );

    final preview = toolOutputPreview(tool);

    expect(toolLineStatusText(tool), 'error');
    expect(preview, contains('find: clients/flutter'));
    expect(preview, contains('No such file or directory'));
    expect(preview, isNot(contains('Command interrupted: timeout')));
    expect(isStaleToolTimeoutOutput(tool.output), isFalse);
  });

  test('final successful tool result replaces stale timeout state', () {
    final previousTimeout = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '{"command":"git diff --check && go test ./internal/webui"}',
      output:
          '{"interrupted":true,"returnCodeInterpretation":"timeout","stderr":"Command interrupted: timeout"}',
      isError: true,
      running: false,
    );
    final finalSuccess = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '',
      output:
          '{"stdout":"ok  github.com/autobytaste-lab/tastecode-go/internal/webui  1.104s","interrupted":false}',
      isError: false,
      running: false,
    );

    final merged = mergeRuntimeTool(previousTimeout, finalSuccess);

    expect(merged.input, previousTimeout.input);
    expect(merged.output, contains('internal/webui'));
    expect(merged.isError, isFalse);
    expect(toolLineStatusText(merged), '');
    expect(toolLineFailed(merged), isFalse);
    expect(toolLineSucceeded(merged), isTrue);
  });

  test('empty final success clears stale timeout output', () {
    final previousTimeout = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '{"command":"true"}',
      output: 'stderr: Command interrupted: timeout',
      isError: true,
      running: false,
    );
    final finalSuccess = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '',
      output: '',
      isError: false,
      running: false,
    );

    final merged = mergeRuntimeTool(previousTimeout, finalSuccess);

    expect(merged.output, isEmpty);
    expect(merged.isError, isFalse);
    expect(toolLineFailed(merged), isFalse);
    expect(toolLineSucceeded(merged), isTrue);
  });

  test('late stale timeout does not replace real command failure output', () {
    final finalFailure = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '{"command":"python3 missing.py"}',
      output: jsonEncode({
        'stdout': 'Traceback\nFileNotFoundError: missing.py\n',
        'interrupted': false,
        'returnCodeInterpretation': 'exit_code:1',
      }),
      isError: false,
      running: false,
    );
    final staleTimeout = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '',
      output:
          '{"interrupted":true,"returnCodeInterpretation":"timeout","stderr":"Command interrupted: timeout"}',
      isError: true,
      running: false,
    );

    final merged = mergeRuntimeTool(finalFailure, staleTimeout);

    expect(merged.output, contains('FileNotFoundError'));
    expect(merged.output, isNot(contains('Command interrupted: timeout')));
    expect(toolLineStatusText(merged), 'exit 1');
    expect(toolLineFailed(merged), isTrue);
  });

  test('python file error replaces previous stale timeout placeholder', () {
    final previousTimeout = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '{"command":"python3 edit.py"}',
      output:
          '{"interrupted":true,"returnCodeInterpretation":"timeout","stderr":"Command interrupted: timeout"}',
      isError: true,
      running: false,
    );
    final finalFailure = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '',
      output: jsonEncode({
        'stdout': 'SystemExit: target block not found\n',
        'stderr': 'Command interrupted: timeout',
        'interrupted': true,
        'returnCodeInterpretation': 'timeout',
      }),
      isError: false,
      running: false,
    );

    final merged = mergeRuntimeTool(previousTimeout, finalFailure);

    expect(merged.output, contains('target block not found'));
    expect(toolLineStatusText(merged), 'error');
    expect(toolLineFailed(merged), isTrue);
    expect(toolOutputPreview(merged), isNot(contains('timeout')));
  });

  test('running tool update clears stale timeout output', () {
    final previousTimeout = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '{"command":"sleep 2; printf done"}',
      output:
          '{"interrupted":true,"returnCodeInterpretation":"timeout","stderr":"Command interrupted: timeout"}',
      isError: true,
      running: false,
    );
    final stillRunning = RuntimeTool(
      id: 'call-1',
      name: 'bash',
      input: '',
      output: '',
      isError: false,
      running: true,
    );

    final merged = mergeRuntimeTool(previousTimeout, stillRunning);

    expect(merged.output, isEmpty);
    expect(merged.isError, isFalse);
    expect(merged.running, isTrue);
    expect(toolLineStatusText(merged), 'running');
    expect(toolLineFailed(merged), isFalse);
  });

  test('RuntimeGitStatus parses branch and review comment payload', () {
    final status = RuntimeGitStatus.fromJson({
      'root': '/repo',
      'currentBranch': 'feature/ui',
      'head': 'abc123',
      'upstream': 'origin/feature/ui',
      'ahead': 2,
      'behind': 1,
      'dirty': true,
      'changedFiles': 3,
      'added': 10,
      'removed': 4,
      'branches': [
        {
          'name': 'feature/ui',
          'current': true,
          'remote': false,
          'upstream': 'origin/feature/ui',
          'subject': 'Update ui'
        },
        {'name': 'origin/main', 'remote': true}
      ],
      'reviewComments': [
        {
          'id': 'comment-1',
          'file': 'lib/main.dart',
          'line': 12,
          'body': 'Check branch selector',
          'state': 'open'
        }
      ],
    });

    expect(status.currentBranch, 'feature/ui');
    expect(status.ahead, 2);
    expect(status.behind, 1);
    expect(status.dirty, isTrue);
    expect(status.branches, hasLength(2));
    expect(status.branches.first.current, isTrue);
    expect(status.branches.last.remote, isTrue);
    expect(status.reviewComments.single.file, 'lib/main.dart');

    expect(composerGitBranchLabel(status), 'feature/ui*');
    expect(composerBranchChoices(status).map((branch) => branch.name), [
      'feature/ui',
      'origin/main',
    ]);

    final draft = GitReviewCommentDraft(
      file: 'lib/main.dart',
      line: 12,
      body: 'Check branch selector',
    );
    expect(draft.toJson()['body'], 'Check branch selector');
  });

  test('loadLocalGitStatus reads a desktop git workspace', () async {
    final version = await io.Process.run('git', ['--version']);
    if (version.exitCode != 0) {
      return;
    }
    final dir = await io.Directory.systemTemp.createTemp('tastecode_git_ui_');
    try {
      await _runTestGit(dir.path, ['init', '-b', 'main']);
      await _runTestGit(
          dir.path, ['config', 'user.email', 'tastecode@example.com']);
      await _runTestGit(dir.path, ['config', 'user.name', 'TasteCode']);
      final file = io.File('${dir.path}/main.txt');
      await file.writeAsString('hello\n');
      await _runTestGit(dir.path, ['add', 'main.txt']);
      await _runTestGit(dir.path, ['commit', '-m', 'initial']);
      await file.writeAsString('hello\nworld\n');

      final status = await loadLocalGitStatus(dir.path);

      expect(status.currentBranch, 'main');
      expect(status.dirty, isTrue);
      expect(status.changedFiles, 1);
      expect(status.added, 1);
      expect(status.branches.single.name, 'main');
    } finally {
      await dir.delete(recursive: true);
    }
  });

  test('checkoutGitBranchWithRunner can track remote GitHub branches',
      () async {
    final calls = <List<String>>[];
    final refs = {'refs/remotes/origin/github'};

    await checkoutGitBranchWithRunner(
      '/repo',
      'origin/github',
      runGit: (cwd, args) async {
        calls.add(args);
        if (args.length >= 4 &&
            args[0] == 'show-ref' &&
            refs.contains(args.last)) {
          return '';
        }
        if (args.isNotEmpty && args[0] == 'show-ref') {
          throw Exception('missing ref');
        }
        if (args.isNotEmpty && args[0] == 'switch') {
          return '';
        }
        throw Exception('unexpected git call: $args');
      },
    );

    expect(
      calls.any((call) =>
          call.length == 3 &&
          call[0] == 'switch' &&
          call[1] == '--track' &&
          call[2] == 'origin/github'),
      isTrue,
    );
    expect(remoteTrackingLocalName('origin/feature/github'), 'feature/github');
  });

  test('assistant turn status keeps working duration independent of text', () {
    final startedAt = DateTime.utc(2026, 5, 6, 10);
    final message = ChatMessage.assistant('First streamed token',
        turnDone: false, startedAt: startedAt);

    expect(
      assistantTurnStatusLabel(
        message,
        startedAt.add(const Duration(milliseconds: 1500)),
      ),
      'Working for 1.5s',
    );

    message.markTurnDone(startedAt.add(const Duration(seconds: 62)));

    expect(
      assistantTurnStatusLabel(
        message,
        startedAt.add(const Duration(minutes: 5)),
      ),
      'Worked for 1m 2s',
    );
  });

  test('assistant turn status omits stop reason when available', () {
    final startedAt = DateTime.utc(2026, 5, 6, 10);
    final message = ChatMessage.assistant(
      'Partial response',
      turnDone: false,
      startedAt: startedAt,
      finishReason: 'length',
    );
    message.markTurnDone(startedAt.add(const Duration(milliseconds: 1500)));

    expect(
      assistantTurnStatusLabel(
        message,
        startedAt.add(const Duration(seconds: 5)),
      ),
      'Worked for 1.5s',
    );
  });

  test('assistant turn status suppresses unavailable completed duration', () {
    final startedAt = DateTime.utc(2026, 5, 6, 10);
    final message = ChatMessage.assistant(
      'Hydrated historical response',
      startedAt: startedAt,
    );

    expect(
      assistantTurnStatusLabel(message, startedAt),
      'Worked',
    );
  });

  test('RuntimeEvent parses streamed text events', () {
    final event = RuntimeEvent.fromJson({
      'seq': 7,
      'type': 'text',
      'text': 'hello',
    });
    expect(event.seq, 7);
    expect(event.type, 'text');
    expect(event.text, 'hello');
  });

  test('RuntimeEvent parses streamed finish reason events', () {
    final event = RuntimeEvent.fromJson({
      'type': 'finish',
      'finishReason': 'length',
    });
    expect(event.type, 'finish');
    expect(event.finishReason, 'length');
  });

  test('RuntimeEvent parses streamed reasoning events', () {
    final event = RuntimeEvent.fromJson({
      'type': 'reasoning',
      'reasoning': 'compare options',
    });
    expect(event.type, 'reasoning');
    expect(event.reasoning, 'compare options');
  });

  test('RuntimeEvent parses workforce SSE frames', () {
    final event = RuntimeEvent.fromSseFrame(
      'event: workforce\n'
      'data: {"type":"workforce","workforce":{"source":"team_list","teams":[{"team_id":"team-a","agents":[{"agent_id":"agent-a","status":"running"}]}]}}\n',
    );

    expect(event.type, 'workforce');
    expect(event.workforce?.source, 'team_list');
    expect(event.workforce?.teams.single.teamId, 'team-a');
    expect(event.workforce?.teams.single.agents.single.agentId, 'agent-a');
  });

  test('RuntimeEvent parses UI error summary events', () {
    final event = RuntimeEvent.fromJson({
      'type': 'ui_error_summary',
      'uiErrors': {
        'count': 1,
        'summary': '1 TasteCode UI error captured after this turn.',
        'suggestedPrompt':
            'Investigate the captured TasteCode UI error telemetry.',
        'errors': [
          {
            'id': 'ui-error-1',
            'kind': 'flutter',
            'message': 'RenderFlex overflowed',
            'context': 'conversation',
            'timestamp': '2026-05-08T00:00:00Z',
          }
        ],
      },
    });

    expect(event.type, 'ui_error_summary');
    expect(event.uiErrors?.count, 1);
    expect(event.uiErrors?.errors.single.message, 'RenderFlex overflowed');
    expect(
      formatRuntimeUIErrorSummary(event.uiErrors!),
      contains('Improvement prompt'),
    );
  });

  test('RuntimeAsk parses options and choices for selectable answers', () {
    final direct = RuntimeAsk.fromJson({
      'id': 'ask-1',
      'question': 'Pick target',
      'options': ['web', 'desktop'],
    });
    expect(direct.options, ['web', 'desktop']);

    final choices = RuntimeAsk.fromJson({
      'id': 'ask-2',
      'question': 'Pick plan',
      'choices': [
        {'label': 'Fast', 'description': 'Small patch'},
        {'title': 'Full', 'summary': 'Production implementation'},
        'Custom',
        {'label': 'Fast', 'description': 'Small patch'},
      ],
      'multiple': true,
    });
    expect(choices.options, [
      'Fast - Small patch',
      'Full - Production implementation',
      'Custom',
    ]);
    expect(choices.multiple, isTrue);
  });

  test('askQuickAnswerSuggestions offers context-aware default answers', () {
    final approval = RuntimeAsk(
      id: 'ask-approve',
      question:
          'Approve this AutoByTaste design and continue to implementation?',
      options: const [],
      multiple: false,
    );
    expect(askQuickAnswerSuggestions(approval),
        containsAll(['Approved', "Let's implement", 'Yes']));

    final options = RuntimeAsk(
      id: 'ask-options',
      question: 'Pick one',
      options: const ['web', 'desktop', 'mobile', 'api', 'docs'],
      multiple: false,
    );
    expect(askQuickAnswerSuggestions(options),
        ['web', 'desktop', 'mobile', 'api']);
  });

  test('RuntimeSettings parses and normalizes permission mode', () {
    final settings = RuntimeSettings.fromJson({
      'permissionMode': 'workspace_write',
      'settingsPath': '/repo/.tastecode/settings.json',
      'rawJson': '{"permissionMode":"workspace-write"}',
      'projectSettingsPath': '/repo/.tastecode/settings.json',
      'projectRawJson': '{"project":true}',
      'userSettingsPath': '/Users/dev/.tastecode/settings.json',
      'userRawJson': '{"defaultProvider":"openai"}',
    });

    expect(settings.permissionMode, 'workspace-write');
    expect(settings.settingsPath, '/repo/.tastecode/settings.json');
    expect(settings.rawJson, contains('permissionMode'));
    expect(settings.projectSettingsPath, '/repo/.tastecode/settings.json');
    expect(settings.projectRawJson, contains('project'));
    expect(settings.userSettingsPath, '/Users/dev/.tastecode/settings.json');
    expect(settings.userRawJson, contains('defaultProvider'));
    expect(settings.toJson()['permissionMode'], 'workspace-write');
    expect(normalizePermissionMode('danger_full_access'), 'danger-full-access');
    expect(permissionModeLabel('readonly'), 'Read only');
    expect(permissionModeOptions, contains('danger-full-access'));
  });

  test('SessionPersistenceStatus parses migration status payloads', () {
    final status = SessionPersistenceStatus.fromJson({
      'backend': 'sqlite',
      'workspaceRoot': '/repo',
      'sqlitePath': '/repo/.tastecode/sessions.sqlite',
      'postgresDsnEnv': 'TASTECODE_SESSION_DATABASE_URL',
      'postgresConfigured': true,
      'activeSessions': 3,
      'jsonlSessions': 2,
      'sqliteSessions': 3,
    });

    expect(status.backend, 'sqlite');
    expect(status.workspaceRoot, '/repo');
    expect(status.sqlitePath, endsWith('sessions.sqlite'));
    expect(status.postgresConfigured, isTrue);
    expect(status.activeSessions, 3);
    expect(status.jsonlSessions, 2);
    expect(status.sqliteSessions, 3);
    expect(status.hasError, isFalse);
  });

  test('TasteCodeApi session persistence calls include workspace and action',
      () async {
    final requests = <http.Request>[];
    final api = TasteCodeApi(
      baseUrl: 'http://tastecode.test',
      client: _FakeHttpClient((request) async {
        requests.add(request);
        expect(request.url.path, '/api/session-persistence');
        expect(request.url.queryParameters['workspaceRoot'], '/repo');
        if (request.method == 'GET') {
          return http.Response(
            jsonEncode({
              'backend': 'jsonl',
              'workspaceRoot': '/repo',
              'sqlitePath': '/repo/.tastecode/sessions.sqlite',
              'postgresDsnEnv': 'TASTECODE_SESSION_DATABASE_URL',
              'jsonlSessions': 1,
            }),
            200,
          );
        }
        expect(request.method, 'POST');
        final body = jsonDecode(request.body) as Map<String, dynamic>;
        expect(body['action'], sessionPersistenceActionMigrateJSONLToSQLite);
        return http.Response(
          jsonEncode({
            'kind': 'session_migration',
            'action': sessionPersistenceActionMigrateJSONLToSQLite,
            'workspaceRoot': '/repo',
            'from': 'jsonl',
            'to': 'sqlite',
            'sqlitePath': '/repo/.tastecode/sessions.sqlite',
            'imported': 1,
            'skipped': 0,
            'sources': 1,
            'status': {
              'backend': 'jsonl',
              'workspaceRoot': '/repo',
              'sqlitePath': '/repo/.tastecode/sessions.sqlite',
              'jsonlSessions': 1,
              'sqliteSessions': 1,
            },
          }),
          200,
        );
      }),
    );

    final status = await api.fetchSessionPersistence(cwd: '/repo');
    final result = await api.runSessionPersistenceAction(
      sessionPersistenceActionMigrateJSONLToSQLite,
      cwd: '/repo',
    );

    expect(requests, hasLength(2));
    expect(status.backend, 'jsonl');
    expect(status.jsonlSessions, 1);
    expect(result.kind, 'session_migration');
    expect(result.imported, 1);
    expect(result.status.sqliteSessions, 1);
    api.dispose();
  });

  test('ProjectChatHistoryItem keeps user and assistant totals', () {
    final item = ProjectChatHistoryItem.fromJson({
      'chatId': 'session-1',
      'title': 'Build dashboard',
      'preview': 'Done',
      'turnCount': 2,
      'userCount': 2,
      'assistantCount': 3,
      'messageCount': 5,
      'active': true,
    });

    expect(item.chatId, 'session-1');
    expect(item.userCount, 2);
    expect(item.assistantCount, 3);
    expect(item.messageCount, 5);
    expect(item.active, isTrue);

    final chat = ChatConversation(id: 'local-1', title: 'New chat');
    chat.messages.add(ChatMessage.user('Create a landing page'));
    chat.messages.add(ChatMessage.assistant('Working', turnDone: false));
    chat.busy = true;
    chat.status = 'running';

    final local = ProjectChatHistoryItem.fromChat(chat, active: true);
    expect(local.chatId, 'local-1');
    expect(local.title, 'Create a landing page');
    expect(local.userCount, 1);
    expect(local.assistantCount, 1);
    expect(local.running, isTrue);
  });

  test(
      'local chat history fallback archives sessions and preserves scoped todos',
      () async {
    final dir = await io.Directory.systemTemp.createTemp('tastecode_ui_chat_');
    try {
      final sessionRoot =
          io.Directory(joinWorkspacePath(dir.path, ['.tastecode', 'sessions']));
      await io.Directory(joinWorkspacePath(sessionRoot.path, ['workspace-a']))
          .create(recursive: true);
      final first = io.File(
          joinWorkspacePath(sessionRoot.path, ['workspace-a', 'chat-1.jsonl']));
      final second = io.File(
          joinWorkspacePath(sessionRoot.path, ['workspace-a', 'chat-2.jsonl']));
      await first.writeAsString('first\n');
      await second.writeAsString('second\n');
      final todo = io.File(joinWorkspacePath(dir.path, [
        '.tastecode',
        'todos',
        'chat-1',
        'tastecode-todos.json',
      ]));
      await todo.parent.create(recursive: true);
      await todo.writeAsString('[]');

      final archivedOne = await archiveLocalProjectChatHistoryFiles(
        workspacePath: dir.path,
        chatId: 'chat-1',
      );
      expect(archivedOne, 1);
      expect(await first.exists(), isFalse);
      expect(await second.exists(), isTrue);
      expect(await todo.exists(), isTrue);
      final archivedFirst = io.File(joinWorkspacePath(dir.path, [
        '.tastecode',
        'archive',
        'sessions',
        'workspace-a',
        'chat-1.jsonl',
      ]));
      expect(await archivedFirst.exists(), isTrue);

      final archivedRest =
          await archiveLocalProjectChatHistoryFiles(workspacePath: dir.path);
      expect(archivedRest, 1);
      expect(await second.exists(), isFalse);
      final archivedSecond = io.File(joinWorkspacePath(dir.path, [
        '.tastecode',
        'archive',
        'sessions',
        'workspace-a',
        'chat-2.jsonl',
      ]));
      expect(await archivedSecond.exists(), isTrue);
    } finally {
      await dir.delete(recursive: true);
    }
  });

  test('TasteCodeApi transcribeVoiceFile surfaces structured service errors',
      () async {
    final client = _MultipartCaptureClient((request, bodyBytes) async {
      expect(request.method, 'POST');
      expect(request.url.path, '/api/voice/transcribe');
      expect(request.headers['content-type'], contains('multipart/form-data'));
      expect(utf8.decode(bodyBytes), contains('language'));
      return http.Response(
        jsonEncode({
          'error': {
            'code': 'voice_service_unavailable',
            'message': 'MLX Whisper service is unavailable.',
            'detail': 'dial tcp 127.0.0.1:8766: connect: connection refused',
            'retryable': true,
            'suggestion':
                'Start a compatible Whisper transcription service and set TASTECODE_WHISPER_MLX_URL.',
          },
        }),
        502,
        headers: const {'content-type': 'application/json'},
      );
    });
    final api = TasteCodeApi(baseUrl: 'http://tastecode.test', client: client);

    await expectLater(
      () => api.transcribeVoiceFile(
        XFile.fromData(
          utf8.encode('fake audio'),
          name: 'speech.webm',
          mimeType: 'audio/webm',
        ),
      ),
      throwsA(
        isA<TasteCodeApiException>()
            .having((error) => error.statusCode, 'statusCode', 502)
            .having((error) => error.userMessage, 'userMessage',
                'MLX Whisper service is unavailable.')
            .having((error) => error.suggestion, 'suggestion',
                'Start a compatible Whisper transcription service and set TASTECODE_WHISPER_MLX_URL.')
            .having((error) => error.retryable, 'retryable', isTrue),
      ),
    );

    api.dispose();
  });

  test('TasteCodeApi fetchProjectChatConversation sends workspace query',
      () async {
    final requests = <http.Request>[];
    final api = TasteCodeApi(
      baseUrl: 'http://tastecode.test',
      client: _FakeHttpClient((request) async {
        requests.add(request);
        expect(request.method, 'GET');
        expect(request.url.path, '/api/chat-history/chat-1');
        expect(request.url.queryParameters['workspaceRoot'], '/repo');
        return http.Response(
          jsonEncode({
            'chatId': 'chat-1',
            'title': 'Hydrated',
            'loadedThrough': 'seq-1',
            'loadedThroughSeq': 7,
            'messages': [
              {'role': 'user', 'text': 'hello'},
            ],
          }),
          200,
        );
      }),
    );

    final conversation = await api.fetchProjectChatConversation(
      'chat-1',
      cwd: '/repo',
    );

    expect(requests, hasLength(1));
    expect(conversation.chatId, 'chat-1');
    expect(conversation.loadedThrough, 'seq-1');
    expect(conversation.loadedThroughSeq, 7);
    api.dispose();
  });

  test('TasteCodeApi rejects empty project chat ids before fetching', () async {
    final client = _FakeHttpClient((request) async {
      fail('empty chat ids should not issue HTTP requests');
    });
    final api = TasteCodeApi(baseUrl: 'http://tastecode.test', client: client);

    expect(
      () => api.fetchProjectChatConversation('  ', cwd: '/repo'),
      throwsA(isA<TasteCodeApiException>()),
    );

    api.dispose();
  });

  test('archive chat history API falls back to local archive on 405', () async {
    final dir = await io.Directory.systemTemp.createTemp('tastecode_ui_405_');
    final client = _MethodNotAllowedClient();
    try {
      final sessionDir = io.Directory(
          joinWorkspacePath(dir.path, ['.tastecode', 'sessions', 'workspace']));
      await sessionDir.create(recursive: true);
      final saved =
          io.File(joinWorkspacePath(sessionDir.path, ['chat-405.jsonl']));
      await saved.writeAsString('saved\n');

      final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:1', client: client);
      final result = await api.archiveAllProjectChatHistory(cwd: dir.path);

      expect(result.archived, 1);
      expect(await saved.exists(), isFalse);
      final archived = io.File(joinWorkspacePath(dir.path, [
        '.tastecode',
        'archive',
        'sessions',
        'workspace',
        'chat-405.jsonl',
      ]));
      expect(await archived.exists(), isTrue);
      expect(client.methods, ['POST']);
    } finally {
      client.close();
      await dir.delete(recursive: true);
    }
  });

  test('streamTurn requests disable sandbox for TasteCode UI runs', () async {
    final client = _CaptureTurnStreamClient();
    final api = TasteCodeApi(
      baseUrl: 'http://127.0.0.1:1',
      streamClientFactory: () => client,
    );

    final events = await api
        .streamTurn(
          'run tests',
          chatId: 'chat-a',
          workspaceRoot: '/repo',
          turnEconomyMode: tcTurnEconomyModeAggressive,
        )
        .toList();

    expect(events.map((event) => event.type), ['done']);
    expect(client.requestBody['input'], 'run tests');
    expect(client.requestBody['chatId'], 'chat-a');
    expect(client.requestBody['workspaceRoot'], '/repo');
    expect(client.requestBody['turnEconomyMode'], 'aggressive');
    expect(client.requestBody['dangerouslyDisableSandbox'], isTrue);
    expect(client.requestBody.containsKey('resume'), isFalse);
    expect(client.requestBody.containsKey('afterSeq'), isFalse);
  });

  test('streamTurn defaults turn economy mode to off', () async {
    final client = _CaptureTurnStreamClient();
    final api = TasteCodeApi(
      baseUrl: 'http://127.0.0.1:1',
      streamClientFactory: () => client,
    );

    await api.streamTurn('hello').toList();

    expect(client.requestBody['turnEconomyMode'], tcTurnEconomyModeOff);
  });

  test('streamTurn can resume a live chat stream after the last sequence',
      () async {
    final client = _CaptureTurnStreamClient();
    final api = TasteCodeApi(
      baseUrl: 'http://127.0.0.1:1',
      streamClientFactory: () => client,
    );

    final events = await api
        .streamTurn(
          'run tests',
          chatId: 'chat-a',
          resume: true,
          afterSeq: 12,
        )
        .toList();

    expect(events.map((event) => event.type), ['done']);
    expect(client.requestBody['resume'], isTrue);
    expect(client.requestBody['afterSeq'], 12);
  });

  test('archive fallback errors are detected for chat history fallback', () {
    expect(
      isArchiveFallbackError(
        TasteCodeApiException(405, '{"error":"method not allowed"}'),
      ),
      isTrue,
    );
    expect(
      isArchiveFallbackError(
        Exception('Archive history failed: HTTP 400: action must be archive'),
      ),
      isTrue,
    );
    expect(
      isArchiveFallbackError(TasteCodeApiException(500, 'server error')),
      isFalse,
    );
  });

  test('ProjectChatConversation converts saved messages to chat', () {
    final conversation = ProjectChatConversation.fromJson({
      'chatId': 'session-1',
      'title': 'Build dashboard',
      'messages': [
        {'role': 'user', 'text': 'Build dashboard'},
        {'role': 'assistant', 'text': 'Done'},
      ],
    });

    final chat =
        conversation.toChatConversation(workspacePath: '/Users/dev/project-a');

    expect(chat.id, 'session-1');
    expect(chat.workspacePath, '/Users/dev/project-a');
    expect(chat.resolvedTitle, 'Build dashboard');
    expect(chat.messages, hasLength(2));
    expect(chat.messages.first.role, MessageRole.user);
    expect(chat.messages.last.role, MessageRole.assistant);
    expect(chat.preview, 'Done');
    expect(chat.AutoByTasteBootstrapped, isFalse);

    final identifierTitleConversation = ProjectChatConversation.fromJson({
      'chatId': 'session-2',
      'title': 'session-2',
      'messages': [
        {'role': 'user', 'text': 'Use message title'},
        {'role': 'assistant', 'text': 'Assistant preview'},
      ],
    });
    expect(identifierTitleConversation.title, 'Use message title');
  });

  test('ProjectChatConversation infers saved AutoByTaste bootstrap', () {
    final slashConversation = ProjectChatConversation.fromJson({
      'chatId': 'session-1',
      'title': 'AutoByTaste',
      'messages': [
        {'role': 'user', 'text': '/AutoByTaste run brainstorming "Build UI"'},
      ],
    });
    final displayConversation = ProjectChatConversation.fromJson({
      'chatId': 'session-2',
      'title': 'AutoByTaste display',
      'messages': [
        {'role': 'user', 'text': 'AutoByTaste: "Build UI"'},
      ],
    });

    expect(
        slashConversation.toChatConversation().AutoByTasteBootstrapped, isTrue);
    expect(displayConversation.toChatConversation().AutoByTasteBootstrapped,
        isTrue);
  });

  test('formatChatConversationTranscript copies readable chat content', () {
    final chat = ChatConversation(
      id: 'chat-1',
      title: 'New chat',
      workspacePath: '/repo',
    );
    chat.messages.add(ChatMessage.user('Build docs'));
    final assistant = ChatMessage.assistant('');
    assistant.appendText('Done.\n\n```dart\nprint(1);\n```');
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'read_file',
      input: '{"path":"lib/main.dart"}',
      output: '{"status":"ok"}',
      isError: false,
      running: false,
    ));
    final ask = RuntimeAsk(
      id: 'ask-1',
      question: 'Choose target?',
      options: ['web', 'desktop'],
      multiple: false,
    )
      ..answered = true
      ..answer = 'desktop';
    assistant.appendAsk(ask);
    chat.messages.add(assistant);

    final transcript = formatChatConversationTranscript(chat);

    expect(transcript, contains('# Build docs'));
    expect(transcript, contains('Workspace: /repo'));
    expect(transcript, contains('Messages: 1 user / 1 assistant'));
    expect(transcript, contains('## User\nBuild docs'));
    expect(transcript, contains('## Assistant\nDone.'));
    expect(transcript, contains('```dart\nprint(1);\n```'));
    expect(transcript, contains('- Tool: read main.dart'));
    expect(transcript, contains('Question: Choose target?'));
    expect(transcript, contains('Answer: desktop'));
  });

  test('formatChatMessageCopyText copies prompt and assistant response only',
      () {
    final user = ChatMessage.user('Build docs\nwith examples');
    final assistant = ChatMessage.assistant('');
    assistant.appendText('Done.\n\n```dart\nprint(1);\n```');
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"rg docs"}',
      output: '{"stdout":"docs.md"}',
      isError: false,
      running: false,
    ));
    assistant.appendReasoning('internal comparison');
    assistant.appendText('Next step ready.');

    expect(formatChatMessageCopyText(user), 'Build docs\nwith examples');
    expect(
      formatChatMessageCopyText(assistant),
      'Done.\n\n```dart\nprint(1);\n```\n\nNext step ready.',
    );
    expect(formatChatMessageCopyText(assistant), isNot(contains('Tool:')));
    expect(formatChatMessageCopyText(assistant), isNot(contains('rg docs')));
    expect(formatChatMessageCopyText(assistant),
        isNot(contains('internal comparison')));
  });

  test('LM Studio assistant copy keeps first pre-tool text', () {
    final assistant = ChatMessage.assistant(
      '',
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );
    const repeated =
        "I'll explore the workspace, then build an impressive website for it.";
    assistant.appendText(repeated);
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'settings_json',
      input: '{}',
      output: 'success',
      isError: false,
      running: false,
    ));
    assistant.appendText(repeated);
    assistant.upsertTool(RuntimeTool(
      id: 'tool-2',
      name: 'search_browser',
      input: '{}',
      output: 'success',
      isError: false,
      running: false,
    ));
    assistant.appendText(repeated);
    assistant.appendText('\nFinal site is ready.');

    expect(visibleLMStudioAssistantTextBlocks(assistant.displayElements),
        [repeated, 'Final site is ready.']);
    expect(formatChatMessageCopyText(assistant),
        '$repeated\n\nFinal site is ready.');
  });

  test('LM Studio reasoning streams into separate conversation blocks', () {
    final assistant = ChatMessage.assistant(
      '',
      turnDone: false,
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );

    assistant.appendReasoning('First phase');
    assistant.appendReasoning(' continues.');
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"rg duplicate"}',
      output: 'match found',
      isError: false,
      running: false,
    ));
    assistant.appendReasoning('Second phase.');
    assistant.appendText('Final answer.');

    expect(
      assistant.displayElements.map((element) => element.kind).toList(),
      [
        ConversationElementKind.reasoning,
        ConversationElementKind.tool,
        ConversationElementKind.reasoning,
        ConversationElementKind.text,
      ],
    );
    expect(assistant.displayElements.first.text, 'First phase continues.');
    expect(assistant.displayElements[2].text, 'Second phase.');
    expect(formatChatMessageCopyText(assistant), 'Final answer.');
  });

  test('LM Studio assistant copy keeps streamed text before tools', () {
    final assistant = ChatMessage.assistant(
      '',
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );
    const intro = 'I will inspect the workspace before making changes.';
    const finalText = 'The issue is caused by repeated final output.';

    assistant.appendText(intro);
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"rg duplicate"}',
      output: 'match found',
      isError: false,
      running: false,
    ));
    assistant.appendText(finalText);

    expect(
      formatChatMessageCopyText(assistant),
      '$intro\n\n$finalText',
    );
  });

  test('LM Studio assistant copy strips repeated text after tools', () {
    final assistant = ChatMessage.assistant(
      '',
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );
    const repeated = 'I will inspect the workspace before making changes.';
    const finalText = 'The issue is caused by repeated final output.';

    assistant.appendText(repeated);
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"rg duplicate"}',
      output: 'match found',
      isError: false,
      running: false,
    ));
    assistant.appendText(repeated);
    assistant.appendText('\n$finalText');

    expect(
      formatChatMessageCopyText(assistant),
      '$repeated\n\n$finalText',
    );
  });

  test('LM Studio assistant copy strips repeated paragraphs after tools', () {
    final assistant = ChatMessage.assistant(
      '',
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );
    const repeated = 'I will inspect the workspace before making changes.';
    const finalText = 'The issue is caused by repeated final output.';

    assistant.appendText('$repeated\n\n$repeated\n\n$repeated');
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"rg duplicate"}',
      output: 'match found',
      isError: false,
      running: false,
    ));
    assistant.appendText('$repeated\n\n$repeated\n\n$finalText');

    expect(
      visibleLMStudioAssistantTextBlocks(assistant.displayElements),
      [repeated, finalText],
    );
    expect(formatChatMessageCopyText(assistant), '$repeated\n\n$finalText');
  });

  test('Codex assistant copy keeps text blocks around tools unchanged', () {
    final assistant = ChatMessage.assistant('');
    const repeated = 'I will inspect the workspace before making changes.';

    assistant.appendText(repeated);
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"rg duplicate"}',
      output: 'match found',
      isError: false,
      running: false,
    ));
    assistant.appendText(repeated);

    expect(
      formatChatMessageCopyText(assistant),
      '$repeated\n\n$repeated',
    );
  });

  test('LM Studio final output is skipped when it repeats streamed text', () {
    final assistant = ChatMessage.assistant(
      '',
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );
    const streamed = 'The answer is ready.';
    assistant.appendText(streamed);

    expect(shouldInsertFinalAssistantOutput(assistant, streamed), isFalse);
    expect(
        shouldInsertFinalAssistantOutput(assistant, ' $streamed\n'), isFalse);
  });

  test('LM Studio final output is inserted when no streamed text exists', () {
    final assistant = ChatMessage.assistant(
      '',
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );

    expect(shouldInsertFinalAssistantOutput(assistant, 'The answer is ready.'),
        isTrue);
  });

  test('LM Studio final output is inserted after visible pre-tool text', () {
    final assistant = ChatMessage.assistant(
      '',
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );
    const planning = 'I will inspect the workspace before making changes.';
    const finalText = 'The answer is ready after the tool run.';

    assistant.appendText(planning);
    assistant.upsertTool(RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"rg duplicate"}',
      output: 'match found',
      isError: false,
      running: false,
    ));

    expect(shouldInsertFinalAssistantOutput(assistant, planning), isFalse);
    expect(finalAssistantOutputToInsert(assistant, planning), '');
    expect(shouldInsertFinalAssistantOutput(assistant, finalText), isTrue);
    expect(finalAssistantOutputToInsert(assistant, finalText), finalText);
    expect(
      shouldInsertFinalAssistantOutput(
        assistant,
        '$planning\n\n$finalText',
      ),
      isTrue,
    );
    expect(
      finalAssistantOutputToInsert(
        assistant,
        '$planning\n\n$finalText',
      ),
      finalText,
    );
  });

  test('Codex final output insertion keeps existing empty-text behavior', () {
    final assistant = ChatMessage.assistant('');
    assistant.appendText('Already streamed.');

    expect(shouldInsertFinalAssistantOutput(assistant, 'Already streamed.'),
        isFalse);
  });

  test('ChatConversation tracks active turn cancellation state', () async {
    final chat = ChatConversation(id: 'local-1', title: 'New chat');
    final subscription = const Stream<RuntimeEvent>.empty().listen((_) {});

    chat.busy = true;
    chat.activeTurnSubscription = subscription;

    expect(chat.canStop, isTrue);

    await subscription.cancel();
  });

  test('ChatConversation treats unfinished assistant as live background work',
      () {
    final chat = ChatConversation(id: 'local-1', title: 'New chat')
      ..activeAssistant = ChatMessage.assistant(
        'Still running',
        turnDone: false,
      );

    expect(chat.hasLiveWork, isTrue);
  });

  test('findReusableEmptyChat only reuses untouched chats', () {
    final used = ChatConversation(id: 'local-1', title: 'New chat')
      ..messages.add(ChatMessage.user('hello'));
    final empty = ChatConversation(id: 'local-2', title: 'New chat');

    expect(findReusableEmptyChat([used, empty]), same(empty));
    expect(empty.isReusableEmptyChat, isTrue);

    empty.queuedInputs = [
      QueuedChatInput(
        id: 1,
        input: 'queued follow up',
        displayText: 'queued follow up',
        attachments: const [],
      ),
    ];

    expect(empty.isReusableEmptyChat, isFalse);
    expect(findReusableEmptyChat([used, empty]), isNull);
  });

  test('createFreshLocalChat always creates a new empty chat', () {
    var next = 1;
    final existing = ChatConversation(
      id: 'existing',
      title: 'New chat',
      workspacePath: '/repo',
    );
    final chats = [existing];

    final fresh = createFreshLocalChat(
      chats: chats,
      workspacePath: '/repo/',
      nextId: () => 'local-${next++}',
      context: RuntimeContext(used: 0, max: 10),
    );

    expect(fresh.id, 'local-1');
    expect(fresh.workspacePath, '/repo');
    expect(chats, hasLength(2));
    expect(chats.first, same(fresh));
    expect(chats.last, same(existing));
  });

  test('findReusableEmptyChatForWorkspace only reuses active project chats',
      () {
    final projectA = ChatConversation(
      id: 'local-a',
      title: 'New chat',
      workspacePath: '/repo/a',
    );
    final projectB = ChatConversation(
      id: 'local-b',
      title: 'New chat',
      workspacePath: '/repo/b',
    );

    expect(
      findReusableEmptyChatForWorkspace([projectA, projectB], '/repo/a/'),
      same(projectA),
    );
    expect(
      findReusableEmptyChatForWorkspace([projectA, projectB], '/repo/b'),
      same(projectB),
    );

    projectA.messages.add(ChatMessage.user('hello'));

    expect(
      findReusableEmptyChatForWorkspace([projectA, projectB], '/repo/a'),
      isNull,
    );
  });

  test('project chat history hides untouched new chat placeholders', () {
    final empty = ChatConversation(id: 'local-empty', title: 'New chat');
    final used = ChatConversation(id: 'local-used', title: 'New chat')
      ..messages.add(ChatMessage.user('hello'));
    final running = ChatConversation(id: 'local-running', title: 'New chat')
      ..busy = true;

    expect(chatVisibleInProjectHistory(empty), isFalse);
    expect(chatVisibleInProjectHistory(used), isTrue);
    expect(chatVisibleInProjectHistory(running), isTrue);
  });

  test('new chat landing is suppressed for loading history placeholders', () {
    final fresh = ChatConversation(id: 'local-empty', title: 'New chat');
    expect(
      shouldShowNewChatLandingForChat(
        chat: fresh,
        summary: ConversationSummary.fromChat(fresh, active: true),
        showStandalonePage: false,
        hydrating: false,
      ),
      isTrue,
    );

    final loadingHistory = ChatConversation(
      id: 'chat-history-1',
      title: 'Build dashboard',
      status: 'loading chat',
    );
    expect(
      shouldShowNewChatLandingForChat(
        chat: loadingHistory,
        summary: ConversationSummary(
          chatId: 'chat-history-1',
          title: 'Build dashboard',
          preview: 'Add charts and metrics.',
          userCount: 1,
          assistantCount: 1,
          messageCount: 2,
          active: true,
          hydrated: false,
        ),
        showStandalonePage: false,
        hydrating: false,
      ),
      isFalse,
    );

    final titledPlaceholder = ChatConversation(
      id: 'chat-history-2',
      title: 'Fix auth flow',
    );
    expect(
      shouldShowNewChatLandingForChat(
        chat: titledPlaceholder,
        summary: null,
        showStandalonePage: false,
        hydrating: false,
      ),
      isFalse,
    );

    final optimistic = ChatConversation(id: 'local-starting', title: 'New chat')
      ..busy = true
      ..status = 'starting';
    expect(
      shouldShowNewChatLandingForChat(
        chat: optimistic,
        summary: ConversationSummary.fromChat(optimistic, active: true),
        showStandalonePage: false,
        hydrating: false,
      ),
      isTrue,
    );
  });

  test('archived project chat ids are filtered from stale history reloads', () {
    final history = [
      ProjectChatHistoryItem.fromJson({
        'chatId': 'chat-a',
        'title': 'A',
        'preview': '',
      }),
      ProjectChatHistoryItem.fromJson({
        'chatId': 'chat-b',
        'title': 'B',
        'preview': '',
      }),
    ];

    final visible = filterArchivedChatHistory(history, {'chat-a'});

    expect(visible.map((item) => item.chatId), ['chat-b']);
  });

  test('project chat history helpers keep first non-archived item per chat id',
      () {
    final history = [
      ProjectChatHistoryItem.fromJson({
        'chatId': 'chat-a',
        'title': 'First A',
        'preview': '',
      }),
      ProjectChatHistoryItem.fromJson({
        'chatId': ' chat-a ',
        'title': 'Duplicate A',
        'preview': '',
      }),
      ProjectChatHistoryItem.fromJson({
        'chatId': '',
        'title': 'Missing id',
        'preview': '',
      }),
      ProjectChatHistoryItem.fromJson({
        'chatId': 'chat-b',
        'title': 'B',
        'preview': '',
      }),
    ];

    expect(
      dedupeProjectChatHistory(history).map((item) => item.title),
      ['First A', 'B'],
    );
    expect(
      filterArchivedChatHistory(history, {'chat-b'}).map((item) => item.title),
      ['First A'],
    );
  });

  test('project chat history merge hides saved backing row for live local chat',
      () {
    final local = ProjectChatHistoryItem.fromJson({
      'chatId': 'local-20260511120000-1',
      'title': 'Build dashboard',
      'preview': 'Using tools',
      'turnCount': 1,
      'userCount': 1,
      'assistantCount': 1,
      'messageCount': 2,
      'active': true,
      'running': true,
      'status': 'running',
    });
    final savedBackingSession = ProjectChatHistoryItem.fromJson({
      'chatId': 'session-generated',
      'title': 'Build dashboard',
      'preview': 'Build dashboard',
      'turnCount': 1,
      'userCount': 1,
      'assistantCount': 0,
      'messageCount': 1,
      'active': false,
      'running': false,
      'status': 'saved',
    });
    final savedUnrelated = ProjectChatHistoryItem.fromJson({
      'chatId': 'chat-b',
      'title': 'Fix auth flow',
      'preview': '',
      'turnCount': 1,
      'userCount': 1,
      'assistantCount': 1,
      'messageCount': 2,
    });

    final merged = mergeProjectChatHistory(
      local: [local],
      saved: [savedBackingSession, savedUnrelated],
    );

    expect(merged.map((item) => item.chatId), [
      'local-20260511120000-1',
      'chat-b',
    ]);
  });

  test(
      'project chat history merge hides active saved backing row for live local chat',
      () {
    final local = ProjectChatHistoryItem.fromJson({
      'chatId': 'local-20260511120000-1',
      'title': 'Build dashboard',
      'preview': 'Using tools',
      'turnCount': 1,
      'userCount': 1,
      'assistantCount': 1,
      'messageCount': 2,
      'active': true,
      'running': true,
      'status': 'running',
    });
    final activeSavedBackingSession = ProjectChatHistoryItem.fromJson({
      'chatId': 'autosave-session',
      'title': 'Build dashboard',
      'preview': 'Build dashboard',
      'turnCount': 1,
      'userCount': 1,
      'assistantCount': 0,
      'messageCount': 1,
      'active': true,
      'running': true,
      'status': 'active',
    });

    final merged = mergeProjectChatHistory(
      local: [local],
      saved: [activeSavedBackingSession],
    );

    expect(merged.map((item) => item.chatId), [
      'local-20260511120000-1',
    ]);
  });

  test('project chat history merge keeps completed saved chats with same title',
      () {
    final localCreated = DateTime.utc(2026, 5, 11, 12);
    final local = ProjectChatHistoryItem.fromJson({
      'chatId': 'local-20260511120000-1',
      'title': 'Build dashboard',
      'preview': 'Done',
      'turnCount': 1,
      'userCount': 1,
      'assistantCount': 1,
      'messageCount': 2,
      'active': false,
      'running': false,
      'status': 'ready',
      'createdAt': localCreated.toIso8601String(),
    });
    final saved = ProjectChatHistoryItem.fromJson({
      'chatId': 'session-generated',
      'title': 'Build dashboard',
      'preview': 'Done',
      'turnCount': 1,
      'userCount': 1,
      'assistantCount': 1,
      'messageCount': 2,
      'active': false,
      'running': false,
      'status': 'saved',
      'createdAt': localCreated.add(const Duration(hours: 2)).toIso8601String(),
    });

    final merged = mergeProjectChatHistory(
      local: [local],
      saved: [saved],
    );

    expect(merged.map((item) => item.chatId), [
      'session-generated',
      'local-20260511120000-1',
    ]);
  });

  test(
      'project chat history merge hides completed saved backing row near local',
      () {
    final created = DateTime.utc(2026, 5, 11, 12);
    final local = ProjectChatHistoryItem(
      chatId: 'local-20260511120000-1',
      title: 'Build dashboard',
      preview: 'Done',
      turnCount: 1,
      userCount: 1,
      assistantCount: 1,
      messageCount: 2,
      active: false,
      running: false,
      status: 'ready',
      createdAt: created,
      updatedAt: created.add(const Duration(minutes: 1)),
    );
    final savedBackingSession = ProjectChatHistoryItem(
      chatId: 'session-generated',
      title: 'Build dashboard',
      preview: 'Done',
      turnCount: 1,
      userCount: 1,
      assistantCount: 1,
      messageCount: 2,
      active: false,
      running: false,
      status: 'saved',
      createdAt: created.add(const Duration(seconds: 20)),
      updatedAt: created.add(const Duration(minutes: 2)),
    );

    final merged = mergeProjectChatHistory(
      local: [local],
      saved: [savedBackingSession],
    );

    expect(merged.map((item) => item.chatId), [
      'local-20260511120000-1',
    ]);
  });

  test('workforce snapshot parses team agents and conversation lines', () {
    final workforce = RuntimeWorkforce.fromJson({
      'source': 'team_status',
      'teams': [
        {
          'TeamID': 'team-1',
          'Name': 'Implementation team',
          'Status': 'in-progress',
          'TaskCount': 2,
          'Summary': {
            'Running': 1,
            'Completed': 1,
          },
          'Agents': [
            {
              'AgentID': 'agent-1',
              'Name': 'Builder',
              'Status': 'Running',
              'Activity': 'Editing files',
              'Responsibility': 'implement',
              'Model': 'gpt-5.5',
              'Provider': 'codex',
              'WorkspaceMode': 'isolated',
              'DerivedState': 'blocked_background_job',
              'Usage': {
                'input_tokens': 12000,
                'output_tokens': 847,
              },
              'Conversation': [
                {'Role': 'assistant', 'Text': 'I am implementing the fix.'},
                {'Role': 'assistant', 'Text': ''},
              ],
            },
          ],
        },
      ],
      'agents': [
        {
          'agent_id': 'agent-2',
          'status': 'completed',
          'responsibility': 'review',
          'error': 'model route failed',
          'current_blocker': {'class': 'provider', 'message': 'quota hit'},
          'conversation': [
            {'role': 'assistant', 'text': 'Review complete.'},
          ],
        },
      ],
    });

    expect(workforce.source, 'team_status');
    expect(workforce.totalAgents, 2);
    expect(workforce.failedAgents, 1);
    expect(workforce.hasActiveAgents, isTrue);
    expect(workforce.teams.single.displayName, 'Implementation team');
    expect(workforce.teams.single.status, 'in_progress');
    expect(workforce.teams.single.summary.running, 1);
    expect(workforce.teams.single.agents.single.displayName, 'Builder');
    expect(workforce.teams.single.agents.single.usage.inputTokens, 12000);
    expect(workforce.teams.single.agents.single.usage.outputTokens, 847);
    expect(workforce.teams.single.agents.single.derivedState,
        'blocked_background_job');
    expect(workforce.teams.single.agents.single.conversation.single.text,
        'I am implementing the fix.');
    expect(workforce.agents.single.displayName, 'review');
    expect(workforce.agents.single.status, 'failed');
    expect(workforce.agents.single.error, 'model route failed');
    expect(workforce.agents.single.blocker, 'provider: quota hit');
    expect(workforce.agents.single.conversation.single.role, 'assistant');
    expect(workforceBehaviorSnapshot(workforce), 'Builder: Editing files');
    expect(isActiveWorkforceStatus('waiting'), isTrue);
    expect(
        RuntimeWorkforceOrchestration.fromJson({'status': 'recovering'})
            .isActive,
        isTrue);
    expect(isActiveWorkforceStatus('completed'), isFalse);
  });

  test('fetchWorkforceSnapshot requests durable snapshot and nests team agents',
      () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'source': 'work_ledger',
        'snapshot': {
          'workspace_root': '/repo/app',
          'teams': [
            {
              'team_id': 'team-1',
              'name': 'Ledger team',
              'status': 'running',
              'agent_ids': ['agent-2'],
            },
          ],
          'agents': [
            {
              'agent_id': 'agent-1',
              'team_id': 'team-1',
              'name': 'Builder',
              'status': 'running',
              'activity': 'Editing files',
            },
            {
              'agent_id': 'agent-2',
              'name': 'Reviewer',
              'status': 'completed',
            },
            {
              'agent_id': 'agent-standalone',
              'name': 'Standalone',
              'status': 'running',
            },
          ],
        },
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: client);

    final workforce = await api.fetchWorkforceSnapshot(
      cwd: '/repo/app',
      teamId: 'team-1',
      agentId: 'agent-1',
      limit: 25,
    );

    expect(client.method, 'GET');
    expect(client.path,
        '/api/workforce/snapshot?workspaceRoot=%2Frepo%2Fapp&team_id=team-1&agent_id=agent-1&limit=25');
    expect(workforce.source, 'work_ledger');
    expect(workforce.teams.single.agents.map((agent) => agent.agentId),
        ['agent-1', 'agent-2']);
    expect(workforce.teams.single.totalAgents, 2);
    expect(workforce.agents.single.agentId, 'agent-standalone');
    expect(workforce.totalAgents, 3);
    expect(workforceBehaviorSnapshot(workforce), 'Builder: Editing files');
  });

  test('fetchWorkforceSnapshot accepts legacy workforce response shape',
      () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'source': 'team_list',
        'teams': [
          {
            'team_id': 'team-legacy',
            'status': 'completed',
            'agents': [
              {'agent_id': 'agent-legacy', 'status': 'completed'},
            ],
          },
        ],
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8080', client: client);

    final workforce = await api.fetchWorkforceSnapshot(limit: 0);

    expect(client.path, '/api/workforce/snapshot');
    expect(workforce.source, 'team_list');
    expect(workforce.teams.single.teamId, 'team-legacy');
    expect(workforce.totalAgents, 1);
  });

  test('workforce behavior snapshot falls back to latest agent conversation',
      () {
    final workforce = RuntimeWorkforce.fromJson({
      'teams': [
        {
          'team_id': 'team-1',
          'status': 'running',
          'agents': [
            {
              'agent_id': 'agent-1',
              'name': 'Builder',
              'status': 'running',
              'conversation': [
                {'role': 'assistant', 'text': 'Reading files'},
                {'role': 'assistant', 'text': 'Applying the UI patch now'},
              ],
            },
          ],
        },
      ],
    });

    expect(
      workforceBehaviorSnapshot(workforce),
      'Builder: Applying the UI patch now',
    );
  });

  test('workforce snapshot parses team orchestration state', () {
    final workforce = RuntimeWorkforce.fromJson({
      'source': 'team_get',
      'teams': [
        {
          'team_id': 'team-1',
          'name': 'Implementation team',
          'status': 'completed',
          'summary': {'completed': 2},
          'orchestration': {
            'status': 'verifying',
            'current_activity': 'running post-merge verification',
            'merged_branches': ['tastecode/agent-a'],
            'verification': {'status': 'passed'},
          },
          'agents': [
            {'agent_id': 'agent-1', 'status': 'completed'},
            {'agent_id': 'agent-2', 'status': 'completed'},
          ],
        },
      ],
    });

    final team = workforce.teams.single;
    expect(team.status, 'running');
    expect(team.orchestration.status, 'verifying');
    expect(team.orchestration.activity, 'running post-merge verification');
    expect(team.orchestration.mergedCount, 1);
    expect(team.orchestration.verificationStatus, 'passed');
    expect(workforce.hasActiveAgents, isTrue);
    expect(workforceBehaviorSnapshot(workforce),
        'Implementation team: running post-merge verification');
  });

  test('workforce keeps completed team status when coordination failed', () {
    final workforce = RuntimeWorkforce.fromJson({
      'source': 'team_get',
      'teams': [
        {
          'team_id': 'team-1',
          'name': 'Implementation team',
          'status': 'completed',
          'summary': {'completed': 2},
          'orchestration': {
            'status': 'failed',
            'current_activity': 'coordination failed',
            'error': 'post-merge verification failed',
          },
          'agents': [
            {'agent_id': 'agent-1', 'status': 'completed'},
            {'agent_id': 'agent-2', 'status': 'completed'},
          ],
        },
      ],
    });

    final team = workforce.teams.single;
    expect(team.status, 'completed');
    expect(team.orchestration.isFailed, isTrue);
    expect(workforceBehaviorSnapshot(workforce),
        'Implementation team: coordination failed');
  });

  test('completed coordination ignores stale orchestration error', () {
    final orchestration = RuntimeWorkforceOrchestration.fromJson({
      'status': 'completed',
      'current_activity': 'coordination complete',
      'result_summary': 'coordinated',
      'error': 'previous verification failed',
    });

    expect(orchestration.isTerminalSuccess, isTrue);
    expect(orchestration.isFailed, isFalse);
    expect(orchestration.displayText, 'coordination complete');
  });

  test('workspace workforce updates only apply to tracked chats', () {
    final staleWorkspaceWorkforce = RuntimeWorkforce.fromJson({
      'source': 'team_list',
      'teams': [
        {
          'team_id': 'team-old',
          'status': 'running',
          'agents': [
            {
              'agent_id': 'agent-old',
              'name': 'Old worker',
              'status': 'running',
            },
          ],
        },
      ],
    });
    final freshChat = ChatConversation(id: 'local-new', title: 'New chat');

    expect(chatHasWorkforceTracking(freshChat), isFalse);
    expect(
      shouldApplyWorkforceUpdateToChat(
        chat: freshChat,
        workforce: staleWorkspaceWorkforce,
      ),
      isFalse,
    );
    expect(
      shouldApplyStreamedWorkforceToChat(
        chat: freshChat,
        workforce: staleWorkspaceWorkforce,
      ),
      isFalse,
    );

    final trackedChat = ChatConversation(id: 'local-active', title: 'Active');
    trackedChat.activeAssistant = ChatMessage.assistant('')
      ..workforce = staleWorkspaceWorkforce;

    expect(chatHasWorkforceTracking(trackedChat), isTrue);
    expect(
      shouldApplyWorkforceUpdateToChat(
        chat: trackedChat,
        workforce: staleWorkspaceWorkforce,
      ),
      isTrue,
    );
    expect(
      shouldApplyStreamedWorkforceToChat(
        chat: trackedChat,
        workforce: staleWorkspaceWorkforce,
      ),
      isTrue,
    );
    expect(
      shouldApplyWorkforceUpdateToChat(
        chat: trackedChat,
        workforce: RuntimeWorkforce.fromJson({}),
      ),
      isFalse,
    );
  });

  test('workspace workforce updates are scoped to tracked team ids', () {
    final trackedChat = ChatConversation(id: 'local-active', title: 'Active');
    trackedChat.activeAssistant = ChatMessage.assistant('')
      ..workforce = RuntimeWorkforce.fromJson({
        'source': 'team_create',
        'teams': [
          {
            'team_id': 'team-current',
            'status': 'running',
            'agents': [
              {
                'agent_id': 'agent-current',
                'name': 'Current worker',
                'status': 'running',
              },
            ],
          },
        ],
      });
    final workspaceSnapshot = RuntimeWorkforce.fromJson({
      'source': 'team_list',
      'teams': [
        {
          'team_id': 'team-current',
          'status': 'completed',
          'agents': [
            {
              'agent_id': 'agent-current',
              'name': 'Current worker',
              'status': 'completed',
            },
          ],
        },
        {
          'team_id': 'team-other-session',
          'status': 'running',
          'agents': [
            {
              'agent_id': 'agent-other-session',
              'name': 'Other worker',
              'status': 'running',
            },
          ],
        },
      ],
    });

    final scoped = scopedWorkforceForChatUpdate(
      chat: trackedChat,
      workforce: workspaceSnapshot,
    );

    expect(scoped.teams, hasLength(1));
    expect(scoped.teams.single.teamId, 'team-current');
    expect(scoped.teams.single.status, 'completed');
    expect(scoped.teams.single.agents.single.agentId, 'agent-current');
    expect(scoped.totalAgents, 1);
    expect(
      shouldApplyWorkforceUpdateToChat(chat: trackedChat, workforce: scoped),
      isTrue,
    );
  });

  test('workspace workforce updates ignore untracked session agents', () {
    final trackedChat = ChatConversation(id: 'local-active', title: 'Active');
    trackedChat.activeAssistant = ChatMessage.assistant('')
      ..workforce = RuntimeWorkforce.fromJson({
        'source': 'team_create',
        'teams': [
          {
            'team_id': 'team-current',
            'status': 'running',
            'agents': [
              {'agent_id': 'agent-current', 'status': 'running'},
            ],
          },
        ],
      });
    final otherSessionSnapshot = RuntimeWorkforce.fromJson({
      'source': 'team_list',
      'teams': [
        {
          'team_id': 'team-other-session',
          'status': 'running',
          'agents': [
            {'agent_id': 'agent-other-session', 'status': 'running'},
          ],
        },
      ],
    });

    final scoped = scopedWorkforceForChatUpdate(
      chat: trackedChat,
      workforce: otherSessionSnapshot,
    );

    expect(scoped.isEmpty, isTrue);
    expect(
      shouldApplyWorkforceUpdateToChat(chat: trackedChat, workforce: scoped),
      isFalse,
    );
  });

  test('direct workforce events can start team tracking for the active chat',
      () {
    final freshChat = ChatConversation(id: 'local-new', title: 'New chat');
    final directWorkforce = RuntimeWorkforce.fromJson({
      'source': 'team_create',
      'teams': [
        {
          'team_id': 'team-new',
          'status': 'running',
          'agents': [
            {
              'agent_id': 'agent-new',
              'name': 'Builder',
              'status': 'running',
            },
          ],
        },
      ],
    });

    expect(isDirectWorkforceEvent(directWorkforce), isTrue);
    expect(
      shouldApplyStreamedWorkforceToChat(
        chat: freshChat,
        workforce: directWorkforce,
      ),
      isTrue,
    );
  });

  test('RuntimeLogSnapshot parses developer log payload', () {
    final snapshot = RuntimeLogSnapshot.fromJson({
      'sources': [
        {
          'kind': 'process',
          'path': '/tmp/tastecode.jsonl',
          'exists': true,
          'size': 42,
          'modified': '2026-05-05T10:00:01Z'
        }
      ],
      'lines': [
        {
          'kind': 'process',
          'source': '/tmp/tastecode.jsonl',
          'timestamp': '2026-05-05T10:00:00Z',
          'level': 'ERROR',
          'message': 'tool.failed',
          'line': '{"msg":"tool.failed"}'
        }
      ],
    });

    expect(snapshot.sources.single.exists, isTrue);
    expect(snapshot.sources.single.size, 42);
    expect(snapshot.lines.single.level, 'ERROR');
    expect(logLevelColor('ERROR'), isNot(logLevelColor('INFO')));
    expect(compactLogTimestamp('2026-05-05T10:00:00Z'), isNotEmpty);
    expect(formatDeveloperLogSource(snapshot.sources.single),
        contains('/tmp/tastecode.jsonl'));
    expect(formatDeveloperLogEntry(snapshot.lines.single),
        contains('raw: {"msg":"tool.failed"}'));
    expect(formatDeveloperLogs(snapshot.lines), contains('tool.failed'));
  });

  test('RuntimeLogSnapshot sorts developer logs newest first', () {
    final snapshot = RuntimeLogSnapshot.fromJson({
      'lines': [
        {
          'timestamp': '2026-05-05T10:00:00Z',
          'level': 'INFO',
          'message': 'old',
        },
        {
          'timestamp': '2026-05-05T10:02:00Z',
          'level': 'ERROR',
          'message': 'new',
        },
        {
          'timestamp': '',
          'level': 'WARNING',
          'message': 'untimed',
        },
      ],
    });

    expect(snapshot.lines.map((line) => line.message), [
      'new',
      'old',
      'untimed',
    ]);
  });

  test('developer log level filters normalize error info and warning', () {
    final logs = [
      RuntimeLogEntry(
        kind: 'process',
        source: '',
        timestamp: '',
        level: 'ERROR',
        message: 'failed',
        line: '',
      ),
      RuntimeLogEntry(
        kind: 'process',
        source: '',
        timestamp: '',
        level: 'INFOR',
        message: 'detail',
        line: '',
      ),
      RuntimeLogEntry(
        kind: 'process',
        source: '',
        timestamp: '',
        level: 'WARNING',
        message: 'risky',
        line: '',
      ),
    ];

    expect(
      logs
          .where((entry) => developerLogMatchesLevelFilter(entry, {'info'}))
          .map((entry) => entry.message),
      ['detail'],
    );
    expect(
      logs
          .where((entry) => developerLogMatchesLevelFilter(entry, {
                'error',
                'warning',
              }))
          .map((entry) => entry.message),
      ['failed', 'risky'],
    );
  });

  test('RuntimeLogSnapshot handles unavailable developer log endpoint', () {
    final snapshot = RuntimeLogSnapshot.endpointUnavailable();

    expect(snapshot.sources, isEmpty);
    expect(snapshot.lines, isEmpty);
    expect(isDeveloperLogsEndpointUnavailable(snapshot.error), isTrue);
    expect(isDeveloperLogsEndpointUnavailable('HTTP 404: 404 page not found'),
        isTrue);
  });

  test('ChatMessage preserves conversation element order', () {
    final message = ChatMessage.assistant('', turnDone: false);
    final tool = RuntimeTool(
      id: 'read-1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '',
      isError: false,
      running: true,
    );

    message.appendText('First answer.\n');
    message.upsertTool(tool);
    message.appendText('Second answer.');
    message.appendAsk(RuntimeAsk(
      id: 'ask-1',
      question: 'Pick one',
      options: const ['A', 'B'],
      multiple: false,
    ));
    message.upsertTool(RuntimeTool(
      id: 'read-1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '{"content":"done"}',
      isError: false,
      running: false,
    ));

    expect(
      message.displayElements.map((element) => element.kind).toList(),
      [
        ConversationElementKind.text,
        ConversationElementKind.tool,
        ConversationElementKind.text,
        ConversationElementKind.ask,
      ],
    );
    expect(message.displayElements[1].tool?.running, isFalse);
    expect(message.text, 'First answer.\nSecond answer.');
  });

  test('ChatMessage migrates tool element from name key to id key once', () {
    final message = ChatMessage.assistant('', turnDone: false);

    message.upsertTool(RuntimeTool(
      id: '',
      name: 'read_file',
      input: '',
      output: '',
      isError: false,
      running: true,
    ));
    message.upsertTool(RuntimeTool(
      id: 'call_1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '',
      isError: false,
      running: true,
    ));
    message.upsertTool(RuntimeTool(
      id: 'call_1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: 'done',
      isError: false,
      running: false,
    ));

    final tools = message.displayElements
        .where((element) => element.kind == ConversationElementKind.tool)
        .toList();
    expect(tools, hasLength(1));
    expect(tools.single.tool?.id, 'call_1');
    expect(tools.single.tool?.input, '{"path":"README.md"}');
    expect(tools.single.tool?.output, 'done');
    expect(tools.single.tool?.running, isFalse);
  });

  test('ChatMessage inserts late assistant output before existing tools', () {
    final message = ChatMessage.assistant('', turnDone: false);
    message.upsertTool(RuntimeTool(
      id: 'read-1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '',
      isError: false,
      running: true,
    ));

    message.insertTextBeforeToolsWhenEmpty('I will inspect README first.');

    expect(
      message.displayElements.map((element) => element.kind).toList(),
      [
        ConversationElementKind.text,
        ConversationElementKind.tool,
      ],
    );
    expect(message.displayElements.first.text, 'I will inspect README first.');
  });

  test('ChatMessage inserts late assistant output after leading reasoning', () {
    final message = ChatMessage.assistant(
      '',
      turnDone: false,
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );
    message.appendReasoning('I will inspect README first.');
    message.upsertTool(RuntimeTool(
      id: 'read-1',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '',
      isError: false,
      running: true,
    ));

    message.insertTextBeforeToolsWhenEmpty('README is ready.');

    expect(
      message.displayElements.map((element) => element.kind).toList(),
      [
        ConversationElementKind.reasoning,
        ConversationElementKind.text,
        ConversationElementKind.tool,
      ],
    );
    expect(message.displayElements[1].text, 'README is ready.');
  });

  test('parseDiffFileSummaries groups additions and removals by file', () {
    final files = parseDiffFileSummaries('''
diff --git a/lib/main.dart b/lib/main.dart
--- a/lib/main.dart
+++ b/lib/main.dart
@@ -1 +1,2 @@
-old
+new
+more
diff --git a/test/app_test.dart b/test/app_test.dart
--- a/test/app_test.dart
+++ b/test/app_test.dart
@@ -3 +3 @@
+added
''');

    expect(files, hasLength(2));
    expect(files.first.path, 'lib/main.dart');
    expect(files.first.added, 2);
    expect(files.first.removed, 1);
    expect(files.last.path, 'test/app_test.dart');
    expect(files.last.added, 1);
    expect(files.last.removed, 0);
  });

  test('parsePatchFileSummaries groups apply patch changes by file', () {
    final files = parsePatchFileSummaries('''
*** Begin Patch
*** Update File: lib/main.dart
@@
-old
+new
*** Add File: lib/new.dart
+void main() {}
+// done
*** End Patch
''');

    expect(files, hasLength(2));
    expect(files.first.path, 'lib/main.dart');
    expect(files.first.added, 1);
    expect(files.first.removed, 1);
    expect(files.last.path, 'lib/new.dart');
    expect(files.last.added, 2);
    expect(files.last.removed, 0);
  });

  test('parseReviewDiffFiles preserves code rows and diff line numbers', () {
    final files = parseReviewDiffFiles('''
diff --git a/lib/main.dart b/lib/main.dart
--- a/lib/main.dart
+++ b/lib/main.dart
@@ -10,3 +10,4 @@
 context
-old
+new
+more
 tail
''');

    expect(files, hasLength(1));
    expect(files.single.path, 'lib/main.dart');
    expect(files.single.added, 2);
    expect(files.single.removed, 1);
    expect(files.single.lines.first.kind, ReviewDiffLineKind.collapsed);
    expect(files.single.lines.first.text, '9 unmodified lines');
    expect(files.single.lines[1].newNumber, 10);
    expect(files.single.lines[2].kind, ReviewDiffLineKind.removed);
    expect(files.single.lines[2].oldNumber, 11);
    expect(files.single.lines[3].kind, ReviewDiffLineKind.added);
    expect(files.single.lines[3].newNumber, 11);
  });

  test('selecting latest-turn file switches review scope from default branch',
      () {
    const rawDiff = '''
diff --git a/lib/main.dart b/lib/main.dart
--- a/lib/main.dart
+++ b/lib/main.dart
@@ -1 +1 @@
-old
+new
''';
    const summary = TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/main.dart', added: 1, removed: 1),
      ],
      rawDiff: rawDiff,
    );

    expect(
      reviewScopeForSelectedArtifact(
        currentScope: ReviewDiffScope.defaultBranch,
        selectedPath: '/repo/lib/main.dart',
        latestTurnSummary: summary,
      ),
      ReviewDiffScope.latestTurn,
    );
    expect(
      reviewScopeForSelectedArtifact(
        currentScope: ReviewDiffScope.defaultBranch,
        selectedPath: 'lib/other.dart',
        latestTurnSummary: summary,
      ),
      ReviewDiffScope.defaultBranch,
    );
  });

  test('buildTurnToolSummary reports changed files and raw diffs', () {
    const rawDiff = '''
diff --git a/lib/main.dart b/lib/main.dart
--- a/lib/main.dart
+++ b/lib/main.dart
@@ -1 +1 @@
-old
+new
''';
    final summary = buildTurnToolSummary([
      RuntimeTool(
        id: 'read-1',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: '{"content":"hello"}',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'write-1',
        name: 'write_file',
        input: '{"path":"lib/main.dart"}',
        output:
            '{"changedFiles":[{"path":"lib/main.dart","addedLines":5,"removedLines":1}]}',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'bash-1',
        name: 'bash',
        input: '{"command":"go test ./..."}',
        output: rawDiff,
        isError: false,
        running: false,
      ),
    ]);

    expect(summary.hasChanges, isTrue);
    expect(summary.changedFiles, hasLength(1));
    expect(summary.changedFiles.single.path, 'lib/main.dart');
    expect(summary.added, 6);
    expect(summary.removed, 2);
    expect(summary.rawDiff, rawDiff);
  });

  test('buildTurnToolSummary reports markdown file writes', () {
    final summary = buildTurnToolSummary([
      RuntimeTool(
        id: 'write-md-1',
        name: 'write_file',
        input: '{"path":"docs/notes.md","content":"# Notes\\nUpdated\\n"}',
        output: '{"success":true}',
        isError: false,
        running: false,
      ),
    ]);

    expect(summary.hasChanges, isTrue);
    expect(summary.changedFiles, hasLength(1));
    expect(summary.changedFiles.single.path, 'docs/notes.md');
    expect(summary.changedFiles.single.added, 2);
  });

  test('latestTurnChangeSummary includes markdown-only assistant turns', () {
    final message = ChatMessage.assistant('Updated docs')
      ..upsertTool(RuntimeTool(
        id: 'edit-md-1',
        name: 'edit_file',
        input: '{"path":"README.md","content":"# TasteCode\\n"}',
        output: '{"success":true}',
        isError: false,
        running: false,
      ));

    final summary = latestTurnChangeSummary([
      ChatMessage.user('update README'),
      message,
    ]);

    expect(summary, isNotNull);
    expect(summary!.changedFiles.single.path, 'README.md');
  });

  test('buildTurnPatchForApply converts structured file patches', () {
    final tool = RuntimeTool(
      id: 'edit-1',
      name: 'edit_file',
      input: '{"path":"lib/main.dart"}',
      output: jsonEncode({
        'filePath': '/repo/lib/main.dart',
        'type': 'update',
        'structuredPatch': [
          {
            'oldStart': 1,
            'oldLines': 2,
            'newStart': 1,
            'newLines': 2,
            'lines': [' keep', '-old', '+new'],
          },
        ],
      }),
      isError: false,
      running: false,
    );

    final patch = buildTurnPatchForApply(
      summary: null,
      tools: [tool],
      workspacePath: '/repo',
    );

    expect(patch, contains('diff --git a/lib/main.dart b/lib/main.dart'));
    expect(patch, contains('--- a/lib/main.dart'));
    expect(patch, contains('+++ b/lib/main.dart'));
    expect(patch, contains('@@ -1,2 +1,2 @@'));
    expect(patch, contains('-old'));
    expect(patch, contains('+new'));
  });

  test('buildTurnToolSummary preserves structured patch diff lines', () {
    final summary = buildTurnToolSummary(
      [
        RuntimeTool(
          id: 'edit-1',
          name: 'edit_file',
          input: '{"path":"/repo/lib/main.dart"}',
          output: jsonEncode({
            'filePath': '/repo/lib/main.dart',
            'type': 'update',
            'structuredPatch': [
              {
                'oldStart': 10,
                'oldLines': 2,
                'newStart': 10,
                'newLines': 3,
                'lines': [' keep', '-old', '+new', '+more'],
              },
            ],
          }),
          isError: false,
          running: false,
        ),
      ],
      workspacePath: '/repo',
    );

    expect(summary.rawDiff,
        contains('diff --git a/lib/main.dart b/lib/main.dart'));
    final files = parseReviewDiffFiles(summary.rawDiff);
    expect(files, hasLength(1));
    expect(files.single.path, 'lib/main.dart');
    expect(files.single.added, 2);
    expect(files.single.removed, 1);
    expect(files.single.lines.any((line) => line.text == 'new'), isTrue);
  });

  test('gitPatchForApply strips non-patch preamble', () {
    final patch = gitPatchForApply('''
tool output
diff --git a/README.md b/README.md
--- a/README.md
+++ b/README.md
@@ -1 +1 @@
-old
+new
''');

    expect(patch.startsWith('diff --git'), isTrue);
    expect(patch, isNot(contains('tool output')));
  });

  test('latestTurnChangeSummary uses the newest assistant turn with changes',
      () {
    final older = ChatMessage.assistant('Older turn')
      ..upsertTool(RuntimeTool(
        id: 'write-old',
        name: 'write_file',
        input: '{"path":"lib/old.dart"}',
        output:
            '{"changedFiles":[{"path":"lib/old.dart","addedLines":2,"removedLines":0}]}',
        isError: false,
        running: false,
      ));
    final latest = ChatMessage.assistant('Latest turn')
      ..upsertTool(RuntimeTool(
        id: 'write-new',
        name: 'write_file',
        input: '{"path":"lib/new.dart"}',
        output:
            '{"changedFiles":[{"path":"lib/new.dart","addedLines":7,"removedLines":3}]}',
        isError: false,
        running: false,
      ));

    final summary = latestTurnChangeSummary([
      ChatMessage.user('first'),
      older,
      ChatMessage.user('second'),
      latest,
    ]);

    expect(summary, isNotNull);
    expect(summary!.changedFiles, hasLength(1));
    expect(summary.changedFiles.single.path, 'lib/new.dart');
    expect(summary.added, 7);
    expect(summary.removed, 3);

    final noChange = ChatMessage.assistant('No changes')
      ..upsertTool(RuntimeTool(
        id: 'read-latest',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: '{"content":"hello"}',
        isError: false,
        running: false,
      ));

    final noChangeSummary = latestTurnChangeSummary([older, latest, noChange]);

    expect(noChangeSummary, isNotNull);
    expect(noChangeSummary!.changedFiles.single.path, 'lib/new.dart');
    expect(noChangeSummary.added, 7);
    expect(noChangeSummary.removed, 3);
  });

  test('extractTodoListItems reads plan tool input', () {
    final todos = extractTodoListItems([
      RuntimeTool(
        id: '1',
        name: 'update_plan',
        input:
            '{"plan":[{"step":"Wire tool rows","status":"completed"},{"step":"Show todo popup","status":"in_progress"}]}',
        output: '',
        isError: false,
        running: false,
      ),
    ]);

    expect(todos, hasLength(2));
    expect(todos.first.content, 'Wire tool rows');
    expect(todos.first.status, TodoStatus.completed);
    expect(todos.last.status, TodoStatus.inProgress);
  });

  test('extractTodoListItems prefers latest todo_write newTodos', () {
    final todos = extractTodoListItems([
      RuntimeTool(
        id: 'latest',
        name: 'todo_write',
        input:
            '{"todos":[{"content":"Wire popup","activeForm":"Wiring popup","status":"pending"}]}',
        output:
            '{"oldTodos":[{"content":"Old task","status":"in_progress"}],"newTodos":[{"content":"Wire popup","activeForm":"Wiring popup","status":"in_progress"},{"content":"Run tests","status":"pending"}]}',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'older',
        name: 'update_plan',
        input: '{"plan":[{"step":"Old task","status":"in_progress"}]}',
        output: '',
        isError: false,
        running: false,
      ),
    ]);

    expect(todos, hasLength(2));
    expect(todos.first.content, 'Wire popup');
    expect(todos.first.status, TodoStatus.inProgress);
    expect(todos.last.content, 'Run tests');
  });

  test('buildTodoProgress computes sidebar progress', () {
    final progress = buildTodoProgress([
      const TodoListItem(content: 'Done', status: TodoStatus.completed),
      const TodoListItem(content: 'Active', status: TodoStatus.inProgress),
      const TodoListItem(content: 'Pending', status: TodoStatus.pending),
    ]);

    expect(progress.total, 3);
    expect(progress.completed, 1);
    expect(progress.inProgress, 1);
    expect(progress.pending, 1);
    expect(progress.percent, closeTo(1 / 3, 0.001));
  });

  test('activeTodoPopupTodos only shows active incomplete turn todos', () {
    final liveTodos = activeTodoPopupTodos(
      const [
        TodoListItem(content: 'Done', status: TodoStatus.completed),
        TodoListItem(content: 'Active', status: TodoStatus.inProgress),
      ],
      turnActive: true,
    );

    expect(liveTodos, hasLength(2));
    expect(
      activeTodoPopupTodos(liveTodos, turnActive: false),
      isEmpty,
    );
    expect(
      activeTodoPopupTodos(
        const [TodoListItem(content: 'Done', status: TodoStatus.completed)],
        turnActive: true,
      ),
      hasLength(1),
    );
  });

  test('TodoListItem parses persisted tastecode todo JSON', () {
    final todo = TodoListItem.fromJson({
      'content': 'Wire right sidebar',
      'activeForm': 'Wiring right sidebar',
      'status': 'in-progress',
    });

    expect(todo.content, 'Wire right sidebar');
    expect(todo.activeForm, 'Wiring right sidebar');
    expect(todo.status, TodoStatus.inProgress);
  });

  test('PluginSummaryItem parses plugin manager payload', () {
    final plugin = PluginSummaryItem.fromJson({
      'id': 'gsd@bundled',
      'name': 'gsd',
      'version': '1.0.0',
      'description': 'planning plugin',
      'kind': 'bundled',
      'enabled': true,
      'state': 'validated',
      'toolCount': 2,
      'root': '/plugins/gsd',
    });

    expect(plugin.id, 'gsd@bundled');
    expect(plugin.name, 'gsd');
    expect(plugin.enabled, isTrue);
    expect(plugin.toolCount, 2);
  });

  test('mergeTodoLists overlays transient updates on persisted todos', () {
    final merged = mergeTodoLists(
      const [
        TodoListItem(content: 'Wire sidebar', status: TodoStatus.pending),
        TodoListItem(content: 'Run tests', status: TodoStatus.pending),
      ],
      const [
        TodoListItem(content: 'Wire sidebar', status: TodoStatus.completed),
      ],
    );

    expect(merged, hasLength(2));
    expect(merged.first.content, 'Wire sidebar');
    expect(merged.first.status, TodoStatus.completed);
  });

  test('toolTitle simplifies file tools', () {
    final tool = RuntimeTool(
      id: '2',
      name: 'edit_file',
      input: '{"filePath":"clients/flutter/tastecode_ui/lib/main.dart"}',
      output: '',
      isError: false,
      running: false,
    );

    expect(toolTitle(tool), 'edit main.dart');
  });

  test('buildToolLineSummary displays read file target', () {
    final tool = RuntimeTool(
      id: 'read-1',
      name: 'read_file',
      input: '{"filePath":"docs/README.md"}',
      output: '',
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    expect(summary.title, 'read README.md');
    expect(summary.meta, isEmpty);
    expect(summary.filePath, 'docs/README.md');
  });

  test('raw detail actions are hidden for search tools', () {
    final searchTool = RuntimeTool(
      id: 'grep-1',
      name: 'grep_search',
      input: '{"pattern":"TurnActivitySummary"}',
      output: '{"numMatches":2,"numFiles":1}',
      isError: false,
      running: false,
    );
    final readTool = RuntimeTool(
      id: 'read-1',
      name: 'read_file',
      input: '{"filePath":"docs/README.md"}',
      output: '{"content":"hello"}',
      isError: false,
      running: false,
    );

    expect(showToolRawDetailActions(searchTool), isFalse);
    expect(showToolRawDetailActions(readTool), isTrue);
  });

  test('search preview does not report zero matches when files were returned',
      () {
    final filesOnly = RuntimeTool(
      id: 'grep-1',
      name: 'grep_search',
      input: '{"pattern":"TurnActivitySummary"}',
      output: '{"mode":"files_with_matches","numMatches":0,"numFiles":3}',
      isError: false,
      running: false,
    );
    final content = RuntimeTool(
      id: 'grep-2',
      name: 'grep_search',
      input: '{"pattern":"TurnActivitySummary","output_mode":"content"}',
      output: '{"mode":"content","numFiles":1,"numLines":4}',
      isError: false,
      running: false,
    );

    expect(toolOutputPreview(filesOnly), '3 files with matches');
    expect(toolOutputPreview(content), '4 lines in 1 file');
  });

  test('buildTurnActivitySummaryDisplay uses latest tool as loop label', () {
    final display = buildTurnActivitySummaryDisplay(
      tools: [
        RuntimeTool(
          id: 'read-1',
          name: 'read_file',
          input:
              '{"path":"clients/flutter/tastecode_ui/lib/src/components/conversation.dart"}',
          output: '',
          isError: false,
          running: false,
        ),
        RuntimeTool(
          id: 'grep-1',
          name: 'grep_search',
          input: '{"pattern":"TurnActivitySummary"}',
          output: '',
          isError: false,
          running: false,
        ),
        RuntimeTool(
          id: 'edit-1',
          name: 'edit_file',
          input:
              '{"path":"clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart"}',
          output:
              '{"changedFiles":[{"path":"clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart","addedLines":5,"removedLines":1}],"status":"ok"}',
          isError: false,
          running: false,
        ),
      ],
      summary: null,
    );

    expect(display.toolCount, 3);
    expect(display.changedFileCount, 1);
    expect(display.status, TurnActivityStatus.success);
    expect(
      display.collapsedLabel,
      'edited presentation_helpers.dart · 3 tools · 1 file changed · +5 -1 · success',
    );
    expect(display.collapsedLabel, isNot(contains('Tool call:')));
    expect(display.collapsedLabel, isNot(contains('Tool result:')));
    expect(display.tools.map((tool) => tool.title), [
      'read conversation.dart',
      'search TurnActivitySummary',
      'edited presentation_helpers.dart',
    ]);
  });

  test('buildTurnActivitySummaryDisplay keeps one display for running loop',
      () {
    final display = buildTurnActivitySummaryDisplay(
      tools: [
        RuntimeTool(
          id: 'read-1',
          name: 'read_file',
          input: '{"path":"README.md"}',
          output: '',
          isError: false,
          running: false,
        ),
        RuntimeTool(
          id: 'bash-1',
          name: 'bash',
          input: '{"command":"flutter test"}',
          output: '',
          isError: false,
          running: true,
        ),
      ],
      summary: null,
    );

    expect(display.hasActivity, isTrue);
    expect(display.toolCount, 2);
    expect(display.status, TurnActivityStatus.running);
    expect(display.collapsedLabel, 'running flutter test · 2 tools · running');
    expect(display.activeToolLoop, isFalse);
  });

  test('buildTurnActivitySummaryDisplay marks completed loop as active', () {
    final display = buildTurnActivitySummaryDisplay(
      tools: [
        RuntimeTool(
          id: 'read-1',
          name: 'read_file',
          input: '{"path":"README.md"}',
          output: '{"content":"hello"}',
          isError: false,
          running: false,
        ),
        RuntimeTool(
          id: 'grep-1',
          name: 'grep_search',
          input: '{"pattern":"TurnActivitySummary"}',
          output: '{"numMatches":1,"numFiles":1}',
          isError: false,
          running: false,
        ),
      ],
      summary: null,
      activeToolLoop: true,
    );

    expect(display.status, TurnActivityStatus.success);
    expect(display.activeToolLoop, isTrue);
    expect(display.collapsedLabel,
        'search TurnActivitySummary · 2 tools · success');
  });

  test('buildTurnActivitySummaryDisplay reports failed loop status', () {
    final display = buildTurnActivitySummaryDisplay(
      tools: [
        RuntimeTool(
          id: 'read-1',
          name: 'read_file',
          input: '{"path":"README.md"}',
          output: '',
          isError: false,
          running: false,
        ),
        RuntimeTool(
          id: 'bash-1',
          name: 'bash',
          input: '{"command":"false"}',
          output: '{"exitCode":1}',
          isError: true,
          running: false,
        ),
      ],
      summary: null,
    );

    expect(display.toolCount, 2);
    expect(display.status, TurnActivityStatus.failed);
    expect(display.collapsedLabel, 'run false · 2 tools · failed');
  });

  test('buildTurnActivitySummaryDisplay safely labels malformed loop tools',
      () {
    final display = buildTurnActivitySummaryDisplay(
      tools: [
        RuntimeTool(
          id: 'bad-1',
          name: 'custom_tool',
          input: '{not-json',
          output: '',
          isError: false,
          running: false,
        ),
      ],
      summary: null,
    );

    expect(display.hasActivity, isTrue);
    expect(display.toolCount, 1);
    expect(display.collapsedLabel, isNotEmpty);
    expect(display.collapsedLabel, isNot(contains('{not-json')));
  });

  test('buildTurnActivitySummaryDisplay handles file-only activity', () {
    final display = buildTurnActivitySummaryDisplay(
      tools: const [],
      summary: const TurnToolSummary(
        changedFiles: [
          DiffFileSummary(path: 'lib/a.dart', added: 3, removed: 0),
          DiffFileSummary(path: 'lib/b.dart', added: 0, removed: 2),
        ],
      ),
    );

    expect(display.hasActivity, isTrue);
    expect(display.toolCount, 0);
    expect(display.changedFileCount, 2);
    expect(display.status, TurnActivityStatus.none);
    expect(display.collapsedLabel, '2 files changed · +3 -2');
  });

  test('groupToolDisplayItems keeps execution and file changes independent',
      () {
    final groups = groupToolDisplayItems([
      RuntimeTool(
        id: 'read-1',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: '',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'grep-1',
        name: 'grep_search',
        input: '{"pattern":"TODO"}',
        output: '',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'bash-1',
        name: 'bash',
        input: '{"command":"go test ./..."}',
        output: '',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'run-1',
        name: 'run_command',
        input: '{"command":"npm test"}',
        output: '',
        isError: false,
        running: false,
      ),
      RuntimeTool(
        id: 'edit-1',
        name: 'edit_file',
        input: '{"path":"lib/main.dart"}',
        output: '',
        isError: false,
        running: false,
      ),
    ]);

    expect(groups, hasLength(4));
    expect(groups.first.exploring, isTrue);
    expect(groups.first.tools, hasLength(2));
    expect(explorationToolLabel(groups.first.tools.first), 'read README.md');
    expect(explorationToolLabel(groups.first.tools[1]), 'search TODO');
    expect(groups[1].independent, isTrue);
    expect(groups[1].tools.single.name, 'bash');
    expect(groups[2].independent, isTrue);
    expect(groups[2].tools.single.name, 'run_command');
    expect(groups.last.independent, isTrue);
    expect(groups.last.tools.single.name, 'edit_file');
  });

  test('create file tools render as independent changes', () {
    final tool = RuntimeTool(
      id: 'create-1',
      name: 'create_file',
      input: '{"path":"lib/app.dart","content":"void main() {}\\n"}',
      output: '{}',
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    expect(isFileChangeTool(tool), isTrue);
    expect(summary.title, 'created app.dart');
    expect(summary.added, 1);
  });

  test('patch tools render as independent file changes', () {
    final tool = RuntimeTool(
      id: 'patch-1',
      name: 'apply_patch',
      input:
          '*** Begin Patch\n*** Update File: lib/main.dart\n@@\n-old\n+new\n*** End Patch',
      output: '',
      isError: false,
      running: true,
    );

    final groups = groupToolDisplayItems([tool]);
    final summary = buildToolLineSummary(tool);
    expect(groups.single.independent, isTrue);
    expect(summary.title, 'edited main.dart');
  });

  test('buildToolLineSummary counts structured file changes', () {
    final tool = RuntimeTool(
      id: '3',
      name: 'edit_file',
      input: '{"path":"lib/main.dart"}',
      output:
          '{"filePath":"lib/main.dart","structuredPatch":[{"lines":[" keep","-old","+new","+more"]}]}',
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    expect(summary.title, 'edited main.dart');
    expect(summary.filePath, 'lib/main.dart');
    expect(summary.added, 2);
    expect(summary.removed, 1);
  });

  test('tool result update preserves original command input', () {
    final message = ChatMessage.assistant('');
    message.upsertTool(RuntimeTool(
      id: 'bash-1',
      name: 'bash',
      input: '{"command":"go test ./..."}',
      output: '',
      isError: false,
      running: true,
    ));
    message.upsertTool(RuntimeTool(
      id: 'bash-1',
      name: 'bash',
      input: '',
      output: '{"exitCode":0,"durationMs":1250}',
      isError: false,
      running: false,
    ));

    final tool = message.displayElements.single.tool!;
    final summary = buildToolLineSummary(tool);
    expect(tool.input, contains('go test ./...'));
    expect(summary.title, 'run go test ./...');
    expect(summary.meta, contains('1.3s'));
  });

  test('write tools use nested output file path and execution metadata', () {
    final tool = RuntimeTool(
      id: 'write-1',
      name: 'write_file',
      input: '',
      output:
          '{"changedFiles":[{"path":"lib/main.dart","addedLines":5,"removedLines":1}],"durationMs":80,"status":"ok"}',
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    expect(summary.title, 'wrote main.dart');
    expect(summary.filePath, 'lib/main.dart');
    expect(summary.added, 5);
    expect(summary.removed, 1);
    expect(summary.meta, contains('80ms'));
  });

  test('write file output displays review-friendly result instead of JSON', () {
    final tool = RuntimeTool(
      id: 'write-review-1',
      name: 'write_file',
      input: jsonEncode({'path': 'lib/review.dart'}),
      output: jsonEncode({
        'type': 'text',
        'filePath': 'lib/review.dart',
        'content': 'class Review {}\n',
        'structuredPatch': [
          {
            'oldStart': 1,
            'oldLines': 0,
            'newStart': 1,
            'newLines': 1,
            'lines': ['+class Review {}'],
          }
        ],
      }),
      isError: false,
      running: false,
    );

    final preview = toolOutputPreview(tool);
    final details = formatToolFriendlyDetails(tool);

    expect(preview, 'lib/review.dart · written · +1 -0 · review changes');
    expect(details, contains('wrote review.dart'));
    expect(details, contains('result: lib/review.dart · written'));
    expect(details, contains('review changes'));
    expect(details, isNot(contains('structuredPatch')));
    expect(details, isNot(contains('"filePath"')));
    expect(details, isNot(contains('{')));
  });

  test('edit result file payloads resolve to reviewable file changes', () {
    final tool = RuntimeTool(
      id: 'edit-result-1',
      name: 'edit_file',
      input: '{}',
      output: jsonEncode({
        'resultFile': 'lib/result.dart',
        'fileChanges': [
          {
            'resultPath': 'lib/result.dart',
            'additions': 3,
            'deletions': 1,
          }
        ],
        'status': 'success',
      }),
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    final changedFiles = extractChangedFileSummaries(tool);

    expect(isFileChangeTool(tool), isTrue);
    expect(summary.title, 'edited result.dart');
    expect(summary.filePath, 'lib/result.dart');
    expect(summary.added, 3);
    expect(summary.removed, 1);
    expect(changedFiles.single.path, 'lib/result.dart');
  });

  test('terminal tools read nested command arguments', () {
    final tool = RuntimeTool(
      id: 'bash-2',
      name: 'bash',
      input: '{"arguments":{"cmd":"npm test"}}',
      output: '{"returnCode":1,"durationMs":900}',
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    expect(summary.title, 'run npm test');
    expect(summary.meta, contains('exit 1'));
    expect(summary.meta, contains('900ms'));
  });

  test('terminal output previews automatic missing tool install retry', () {
    final tool = RuntimeTool(
      id: 'bash-install',
      name: 'bash',
      input: '{"command":"rg TODO"}',
      output: jsonEncode({
        'stdout': 'src/main.go:1:TODO\n',
        'interrupted': false,
        'retriedAfterAutoInstall': true,
        'autoInstall': {
          'missingCommand': 'rg',
          'package': 'ripgrep',
          'manager': 'brew',
          'attempted': true,
          'succeeded': true,
        },
      }),
      isError: false,
      running: false,
    );

    final preview = toolOutputPreview(tool);
    final details = formatToolFriendlyDetails(tool);

    expect(preview, contains('installed rg with brew'));
    expect(details, contains('install: installed rg with brew'));
  });

  test('bash traceback with exit_code is displayed as command failure', () {
    final tool = RuntimeTool(
      id: 'bash-python-error',
      name: 'bash',
      input: jsonEncode({
        'command':
            'python3 - <<\'PY\'\nfrom pathlib import Path\nPath(\'missing.txt\').read_text()\nPY',
      }),
      output: jsonEncode({
        'stdout':
            'Traceback (most recent call last):\n  File "<stdin>", line 3, in <module>\nFileNotFoundError: [Errno 2] No such file or directory: missing.txt\n',
        'stderr': '',
        'interrupted': false,
        'returnCodeInterpretation': 'exit_code:1',
      }),
      isError: false,
      running: false,
    );

    expect(toolLineStatusText(tool), 'exit 1');
    expect(toolLineFailed(tool), isTrue);
    expect(toolLineSucceeded(tool), isFalse);
    expect(toolOutputPreview(tool), contains('exit 1'));
    expect(toolOutputPreview(tool), isNot(contains('timeout')));
  });

  test('toolOutputPreview avoids raw JSON in compact detail', () {
    final tool = RuntimeTool(
      id: 'generic-1',
      name: 'unknown_tool',
      input: '{}',
      output:
          '{"status":"ok","items":[{"id":1},{"id":2}],"metadata":{"source":"test"}}',
      isError: false,
      running: false,
    );

    final preview = toolOutputPreview(tool);
    expect(preview, contains('status ok'));
    expect(preview, contains('items 2 items'));
    expect(preview, isNot(contains('{')));
    expect(preview, isNot(contains('"status"')));
  });

  test('tool friendly details avoid implementation JSON', () {
    final tool = RuntimeTool(
      id: 'bash-1',
      name: 'bash',
      input: '{"command":"go test ./...","allowedMounts":["/tmp"]}',
      output: '{"exitCode":0,"stdout":"ok\\n","stderr":"","durationMs":42}',
      isError: false,
      running: false,
    );

    final details = formatToolFriendlyDetails(tool);

    expect(details, contains('result: stdout 1 lines'));
    expect(details, contains('42ms'));
    expect(details, isNot(contains('"command"')));
    expect(details, isNot(contains('{')));
  });

  test('team_create tool preview uses compact user report', () {
    final tool = RuntimeTool(
      id: 'team-1',
      name: 'team_create',
      input: '{}',
      output: jsonEncode({
        'team_id': 'team_1',
        'name': 'Review team',
        'agent_count': 3,
        'user_report':
            'Review team started with 3 agents. You can monitor progress in the sidebar.',
        'agents': [
          {
            'agent_id': 'agent_1',
            'name': 'go-backend-reviewer',
            'merge_policy': 'none',
            'workspace_mode': 'managed_worktree',
          },
        ],
      }),
      isError: false,
      running: false,
    );

    final summary = buildToolLineSummary(tool);
    final preview = toolOutputPreview(tool);
    final details = formatToolFriendlyDetails(tool);

    expect(summary.title, 'Team started');
    expect(preview, contains('monitor progress in the sidebar'));
    expect(details, contains('Review team started with 3 agents'));
    expect(details, isNot(contains('merge_policy')));
    expect(details, isNot(contains('managed_worktree')));
    expect(details, isNot(contains('go-backend-reviewer')));
  });

  test('composePromptWithAttachments appends local file references', () {
    final prompt = composePromptWithAttachments('Review this', [
      ChatAttachment.fromPath('/tmp/screenshot.png'),
      ChatAttachment.fromPath('/tmp/notes.md'),
    ]);

    expect(prompt, contains('Review this'));
    expect(
      prompt,
      contains('- uploaded image "screenshot.png": /tmp/screenshot.png'),
    );
    expect(prompt, contains('- uploaded file "notes.md": /tmp/notes.md'));
    expect(prompt, contains('temporary uploaded file paths'));
    expect(prompt, contains('Do not access or infer the original'));
    expect(isImageAttachmentPath('/tmp/screenshot.png'), isTrue);
    expect(isImageAttachmentPath('/tmp/notes.md'), isFalse);
  });

  test('temporary chat attachments copy uploads and cleanup temp files',
      () async {
    final dir = await io.Directory.systemTemp.createTemp('tc-ui-upload-test-');
    try {
      final source = io.File(joinWorkspacePath(dir.path, ['notes.md']));
      await source.writeAsString('private notes\n');
      final uploadRoot = io.Directory(joinWorkspacePath(dir.path, ['uploads']));

      final attachment = await createTemporaryChatAttachmentFromPath(
        source.path,
        uploadRoot: uploadRoot.path,
      );

      expect(attachment.temporary, isTrue);
      expect(attachment.name, 'notes.md');
      expect(attachment.path, isNot(source.path));
      expect(attachment.path, startsWith(uploadRoot.path));
      expect(await io.File(attachment.path).readAsString(), 'private notes\n');

      await deleteTemporaryChatAttachments([attachment]);

      expect(await source.exists(), isTrue);
      expect(await io.File(attachment.path).exists(), isFalse);
    } finally {
      await dir.delete(recursive: true);
    }
  });

  test('upload file names are sanitized and unique', () async {
    final dir = await io.Directory.systemTemp.createTemp('tc-ui-upload-name-');
    try {
      expect(sanitizeUploadFileName('bad:name?.txt'), 'bad_name_.txt');
      expect(sanitizeUploadFileName('../secret.txt'), 'secret.txt');

      final first = await uniqueUploadFilePath(dir.path, 'notes.md');
      await io.File(first).writeAsString('one');
      final second = await uniqueUploadFilePath(dir.path, 'notes.md');

      expect(first.endsWith('/notes.md'), isTrue);
      expect(second.endsWith('/notes-1.md'), isTrue);
    } finally {
      await dir.delete(recursive: true);
    }
  });

  test('QueuedChatInput preview prefers display text', () {
    final queued = QueuedChatInput(
      id: 1,
      input: 'Attached files:\n- file "notes.md": /tmp/notes.md',
      displayText: 'Review attached notes',
      attachments: [ChatAttachment.fromPath('/tmp/notes.md')],
    );

    expect(queued.preview, 'Review attached notes');
    expect(visibleQueuedInputText(queued), 'Review attached notes');
    expect(queued.attachments, hasLength(1));
  });

  test('RuntimeWorkspaceList parses registry response', () {
    final list = RuntimeWorkspaceList.fromJson({
      'workspace': {'name': 'Demo', 'path': '/repo/demo/'},
      'workspaces': [
        {'name': 'Demo', 'path': '/repo/demo/'},
        {'name': '', 'path': '/repo/other'},
      ],
    });

    expect(list.workspace?.name, 'Demo');
    expect(list.workspace?.path, '/repo/demo');
    expect(list.workspaces, hasLength(2));
    expect(list.workspaces.last.name, 'other');
  });

  test('TasteCodeApi fetchWorkspaces reads registry endpoint', () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'workspaces': [
          {'name': 'Demo', 'path': '/repo/demo'},
        ],
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://runtime', client: client);

    final list = await api.fetchWorkspaces();

    expect(client.method, 'GET');
    expect(client.path, '/api/workspaces');
    expect(list.workspaces.single.name, 'Demo');
  });

  test('TasteCodeApi addWorkspace posts registry payload', () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'workspace': {'name': 'Demo', 'path': '/repo/demo'},
        'workspaces': [
          {'name': 'Demo', 'path': '/repo/demo'},
        ],
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://runtime', client: client);

    final list = await api.addWorkspace(name: 'Demo', path: '/repo/demo');

    expect(client.method, 'POST');
    expect(client.path, '/api/workspaces');
    expect(client.body, {'name': 'Demo', 'path': '/repo/demo'});
    expect(list.workspace?.path, '/repo/demo');
  });

  test('TasteCodeApi removeWorkspace deletes registry payload', () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'workspace': {'name': 'Demo', 'path': '/repo/demo'},
        'workspaces': const [],
      }),
    );
    final api = TasteCodeApi(baseUrl: 'http://runtime', client: client);

    final list = await api.removeWorkspace(path: '/repo/demo');

    expect(client.method, 'DELETE');
    expect(client.path, '/api/workspaces');
    expect(client.body, {'path': '/repo/demo'});
    expect(list.workspace?.path, '/repo/demo');
    expect(list.workspaces, isEmpty);
  });

  test('workspace registry unavailable errors are detected for local fallback',
      () {
    expect(
      isWorkspaceRegistryUnavailable(
        TasteCodeApiException(404, '404 page not found'),
      ),
      isTrue,
    );
    expect(
      isWorkspaceRegistryUnavailable(
        TasteCodeApiException(405, r'{"error":"method not allowed"}'),
      ),
      isTrue,
    );
    expect(
      isWorkspaceRegistryUnavailable(
        TasteCodeApiException(
            400, r'{"error":"Project folder does not exist"}'),
      ),
      isFalse,
    );
  });

  test('mergeSidebarProjects keeps runtime first and deduplicates saved paths',
      () {
    final projects = mergeSidebarProjects(
      runtimeWorkspacePath: '/repo/runtime',
      activeWorkspacePath: '/repo/other',
      savedProjects: const [
        SidebarProject(name: 'Runtime duplicate', path: '/repo/runtime/'),
        SidebarProject(name: 'Runtime case duplicate', path: '/REPO/RUNTIME'),
        SidebarProject(name: 'Other', path: '/repo/other/'),
        SidebarProject(name: 'Other duplicate', path: '/repo/other'),
        SidebarProject(name: 'Other case duplicate', path: '/REPO/OTHER'),
      ],
    );

    expect(projects.map((project) => project.path), [
      '/repo/runtime',
      '/repo/other',
    ]);
    expect(projects.first.runtime, isTrue);
    expect(projects.last.active, isTrue);
  });
  test('terminal helpers format prompt and strip ANSI codes', () {
    expect(terminalPrompt('/Users/dev/workspace/taste-code'), 'taste-code');
    expect(stripAnsiCodes('\u001b[31merror\u001b[0m'), 'error');
  });

  test('RuntimeProviderChoice parses provider menu payload', () {
    final choice = RuntimeProviderChoice.fromJson({
      'id': 'codex',
      'label': 'codex',
      'type': 'codex',
      'provider': 'openai',
      'model': 'gpt-5.5',
      'baseUrl': 'https://chatgpt.com/backend-api/codex/responses',
      'openAIAPI': 'responses',
      'auth': 'oauth',
      'conversationDisplay': 'codex',
      'enabled': true,
      'available': true,
      'active': true,
      'detail': 'OAuth ready',
    });

    expect(choice.displayName, 'codex');
    expect(choice.summary, 'openai · gpt-5.5 · oauth');
    expect(choice.type, 'codex');
    expect(choice.openAIAPI, 'responses');
    expect(choice.conversationDisplay, 'codex');
    expect(choice.enabled, isTrue);
    expect(choice.available, isTrue);
    expect(choice.active, isTrue);

    final session = RuntimeSession(
      model: 'gpt-5.5',
      provider: 'codex',
      sessionId: 'session-1',
      autosavePath: '',
      permissionMode: 'danger-full-access',
      cwd: '/repo',
      providerHealth: '',
      providerError: '',
      contextUsed: 1,
      contextMax: 256000,
    );
    expect(composerProviderLabel(session, 'ready'), 'codex');
    expect(composerModelLabel(session), 'gpt-5.5');
    expect(activeProviderChoice([choice], session)?.id, 'codex');
    expect(composerModelChoices(session, [choice], ['gpt-5.5', 'o4-mini']),
        ['gpt-5.5', 'o4-mini']);
    expect(markActiveProviderChoice([choice], 'local').single.active, isFalse);
    expect(resolveConversationDisplayMode(choice, session: session),
        ConversationDisplayMode.codex);

    final expiredCodex = RuntimeProviderChoice.fromJson({
      'id': 'chatgpt',
      'label': 'ChatGPT',
      'provider': 'openai',
      'model': 'gpt-5.5',
      'auth': 'oauth',
      'available': false,
      'detail': 'OAuth token expired',
    });
    expect(expiredCodex.canReauthorizeOAuth, isTrue);

    final deepSeek = RuntimeProviderChoice.fromJson({
      'id': 'deepseek',
      'label': 'DeepSeek',
      'type': 'deepseek',
      'provider': 'deepseek',
      'baseUrl': 'https://api.deepseek.com/v1',
      'auth': 'api_key',
      'available': true,
    });
    expect(
      RuntimeProviderModelFetchRequest(
        id: deepSeek.id,
        type: deepSeek.type,
        baseUrl: deepSeek.baseUrl,
        openAIAPI: deepSeek.openAIAPI,
        auth: deepSeek.auth,
        apiKey: 'deepseek-secret',
        model: deepSeek.model,
      ).toJson()['apiKey'],
      'deepseek-secret',
    );

    final local = RuntimeProviderChoice.fromJson({
      'id': 'local',
      'label': 'Local',
      'type': 'openai-compatible',
      'provider': 'openai-compatible',
      'model': 'qwopus3.6-35b-a3b-v1',
      'baseUrl': 'http://localhost:1234/v1',
      'openAIAPI': 'responses',
      'local': true,
      'conversationDisplay': 'auto',
    });
    expect(
        resolveConversationDisplayMode(local), ConversationDisplayMode.codex);
    final vllm = RuntimeProviderChoice.fromJson({
      'id': 'local-vllm',
      'label': 'vLLM',
      'type': 'vllm',
      'provider': 'openai-compatible',
      'model': 'nvidia/Qwen3.6-35B-A3B-NVFP4',
      'baseUrl': 'http://localhost:8000/v1',
      'openAIAPI': 'chat_completions',
      'local': true,
      'conversationDisplay': 'auto',
    });
    expect(resolveConversationDisplayMode(vllm), ConversationDisplayMode.codex);
    expect(
        normalizeConversationDisplayMode('vllm'), ConversationDisplayMode.vllm);
    expect(conversationDisplayModeValue(ConversationDisplayMode.vllm), 'vllm');
    final explicitVllmDisplay = RuntimeProviderChoice.fromJson({
      'id': 'vllm',
      'label': 'vLLM',
      'type': 'vllm',
      'provider': 'openai-compatible',
      'model': 'qwen',
      'baseUrl': 'http://localhost:8000/v1',
      'openAIAPI': 'chat_completions',
      'local': true,
      'conversationDisplay': 'vllm',
    });
    expect(explicitVllmDisplay.conversationDisplay, 'codex');
    expect(resolveConversationDisplayMode(explicitVllmDisplay),
        ConversationDisplayMode.codex);
    final localRoute = chatModelRouteForProviderSelection(
      session: session,
      choice: local.copyWith(active: true),
    );
    expect(localRoute.providerId, 'local');
    expect(localRoute.baseUrl, 'http://localhost:1234/v1');

    final codexRoute = chatModelRouteForProviderSelection(
      session: session.copyWith(provider: 'codex', model: ''),
      choice: RuntimeProviderChoice.fromJson({
        'id': 'codex',
        'label': 'codex',
        'type': 'codex',
        'provider': 'openai',
        'auth': 'oauth',
        'available': true,
      }),
    );
    expect(codexRoute.providerId, 'codex');
    expect(codexRoute.model, 'gpt-5.5');

    final disabled = RuntimeProviderChoice.fromJson({
      'id': 'disabled',
      'label': 'Disabled',
      'provider': 'openai',
      'enabled': false,
      'available': true,
      'active': true,
    });
    final legacy = RuntimeProviderChoice.fromJson({
      'id': 'legacy',
      'label': 'Legacy',
      'provider': 'openai',
    });
    expect(disabled.enabled, isFalse);
    expect(legacy.enabled, isTrue);
    expect(activeProviderChoice([disabled], session), isNull);
    expect(enabledProviderChoices([disabled, legacy]), [legacy]);
    expect(
      preferredEnabledProviderChoice(
        [disabled, legacy],
        session.copyWith(provider: 'legacy'),
      )?.id,
      'legacy',
    );
  });
  test('RuntimeDiff parses branch baseline metadata and warning', () {
    final diff = RuntimeDiff.fromJson({
      'diff': 'diff --git a/a b/a',
      'hasChanges': true,
      'truncated': false,
      'baseRef': 'abcdef1234567890',
      'headRef': 'fedcba9876543210',
      'defaultBranch': 'origin/main',
      'warning':
          'Review baseline unavailable; showing working tree changes only.',
    });

    expect(diff.hasChanges, isTrue);
    expect(diff.baseRef, 'abcdef1234567890');
    expect(diff.headRef, 'fedcba9876543210');
    expect(diff.defaultBranch, 'origin/main');
    expect(diff.warning, contains('baseline unavailable'));
  });

  test('parseTurnSummaryPayload reads git-derived changed files', () {
    final summary = parseTurnSummaryPayload({
      'turnDiff': {
        'files': [
          {'path': 'lib/main.dart', 'added': 3, 'removed': 1},
          {'path': 'lib/feature.dart', 'additions': 5, 'deletions': 0},
        ],
      },
    });

    expect(summary, isNotNull);
    expect(summary!.changedFiles, hasLength(2));
    expect(summary.changedFiles.first.path, 'lib/main.dart');
    expect(summary.added, 8);
    expect(summary.removed, 1);
  });

  test('RuntimeSubmitResult exposes turn summary payload', () {
    final result = RuntimeSubmitResult.fromJson({
      'output': '',
      'tools': [],
      'context': {'used': 1, 'max': 2},
      'turnSummary': {
        'changedFiles': [
          {'path': 'README.md', 'addedLines': 2, 'removedLines': 0},
        ],
      },
    });

    expect(result.turnSummary, isNotNull);
    expect(result.turnSummary!.changedFiles.single.path, 'README.md');
  });

  test('TasteCodeApiException userMessage maps pairing failures', () {
    expect(
      TasteCodeApiException(401, '{"error":"pairing code expired"}')
          .userMessage,
      contains('Pairing code expired'),
    );
    expect(
      TasteCodeApiException(401, '{"error":"runtime pairing token required"}')
          .userMessage,
      contains('pair again'),
    );
  });

  test('ProjectAutoByTasteState parses transformer metadata', () {
    final state = ProjectAutoByTasteState.fromJson({
      'project_id': 'proj-1',
      'active': true,
      'skill': 'brainstorming',
      'mode': 'transformer',
      'requirement': 'build pairing recovery',
      'auto_clear_spec_gate': true,
      'workflow_stage': 'planning',
      'selected_skills': ['brainstorming', 'writing-plans'],
      'status': 'cleared',
      'blocked': false,
      'next_required': 'writing_plans_ready',
      'milestones': {'writing_plans_ready': true},
    });

    expect(state.mode, 'transformer');
    expect(state.requirement, 'build pairing recovery');
    expect(state.autoClearSpecGate, isTrue);
    expect(state.workflowStage, 'planning');
    expect(state.selectedSkills, ['brainstorming', 'writing-plans']);
    expect(state.isTransformer, isTrue);
  });

  test('Runtime AutoByTaste status converts to active project panel state', () {
    final status = RuntimeAutoByTasteStatus.fromJson({
      'active': true,
      'skill': 'systematic-debugging',
      'mode': 'guided',
      'requirement': 'fix sidebar inactive status',
      'auto_clear_spec_gate': true,
      'workflow_stage': 'debugging',
      'gate': 'debug_gate',
      'status': 'active',
      'next_required': 'hypothesis_tested',
      'blocked': true,
      'spec_path': 'docs/spec.md',
      'spec_commit': 'abc123',
      'message': 'Running systematic debugging',
      'milestones': {'context_explored': true, 'hypothesis_tested': false},
      'selected_skills': ['systematic-debugging'],
    });

    final state = projectAutoByTasteStateFromRuntimeStatus(
      status,
      projectId: 'proj-1',
    );

    expect(state.active, isTrue);
    expect(state.projectId, 'proj-1');
    expect(state.skill, 'systematic-debugging');
    expect(state.status, 'active');
    expect(state.nextRequired, 'hypothesis_tested');
    expect(state.blocked, isTrue);
    expect(state.specPath, 'docs/spec.md');
    expect(state.specCommit, 'abc123');
    expect(state.message, 'Running systematic debugging');
    expect(state.milestones['context_explored'], isTrue);
    expect(state.milestones['hypothesis_tested'], isFalse);
    expect(state.selectedSkills, ['systematic-debugging']);
  });

  test('RuntimeAutoByTasteStatus parses transformer metadata', () {
    final status = RuntimeAutoByTasteStatus.fromJson({
      'active': true,
      'skill': 'brainstorming',
      'mode': 'transformer',
      'requirement': 'build pairing recovery',
      'auto_clear_spec_gate': true,
      'workflow_stage': 'planning',
      'gate': 'brainstorming_hard_gate',
      'status': 'cleared',
      'next_required': 'writing_plans_ready',
      'blocked': false,
      'message':
          'Transformer mode auto-cleared the spec gate; writing-plans is allowed.',
    });

    expect(status.mode, 'transformer');
    expect(status.requirement, 'build pairing recovery');
    expect(status.autoClearSpecGate, isTrue);
    expect(status.workflowStage, 'planning');
    expect(status.label, 'brainstorming · transformer · cleared');
  });
  test('parseTurnSummaryPayload reads line-count aliases for Review Latest',
      () {
    final summary = parseTurnSummaryPayload({
      'turnSummary': {
        'changedFiles': [
          {
            'path': 'lib/main.dart',
            'linesAdded': 12,
            'linesRemoved': 5,
          },
          {
            'filePath': 'lib/other.dart',
            'insertions': 3,
            'deleted': 1,
          },
        ],
      },
    });

    expect(summary, isNotNull);
    expect(summary!.changedFiles.map((file) => file.path), [
      'lib/main.dart',
      'lib/other.dart',
    ]);
    expect(summary.added, 15);
    expect(summary.removed, 6);
    expect(summary.totalAdded, 15);
    expect(summary.totalRemoved, 6);
  });

  test('latestTurnChangeSummary skips trailing assistant turns without files',
      () {
    final changed = ChatMessage.assistant('I updated the file')
      ..turnSummary = const TurnToolSummary(
        changedFiles: [
          DiffFileSummary(path: 'lib/main.dart', added: 4, removed: 2),
        ],
      );
    final trailing = ChatMessage.assistant('Done');

    final summary = latestTurnChangeSummary([changed, trailing]);

    expect(summary, isNotNull);
    expect(summary!.changedFiles.single.path, 'lib/main.dart');
    expect(summary.totalAdded, 4);
    expect(summary.totalRemoved, 2);
  });

  test('RuntimeTool parses and merges image asset paths', () {
    final tool = RuntimeTool.fromJson({
      'id': 'shot-1',
      'name': 'macos_vm_service_screenshot',
      'input': '{"vm_service_uri":"http://127.0.0.1:1234"}',
      'output': '{"success":true}',
      'imagePaths': [' /tmp/tastecode-shot.png ', ''],
      'running': false,
    });
    expect(tool.imagePaths, ['/tmp/tastecode-shot.png']);

    final merged = mergeRuntimeTool(
      tool,
      RuntimeTool.fromJson({
        'id': 'shot-1',
        'name': 'macos_vm_service_screenshot',
        'output': '{"success":true,"bytes":10}',
        'running': false,
      }),
    );
    expect(merged.imagePaths, ['/tmp/tastecode-shot.png']);
  });

  test('RuntimeSettings parses structured workspace settings and secrets', () {
    final settings = RuntimeSettings.fromJson({
      'permissionMode': 'danger-full-access',
      'settings': {
        'teamAgent': {
          'laneCount': 4,
          'isolateWorkspace': true,
          'privacy': 'local_only',
          'timeoutSeconds': 900,
          'defaultProvider': 'openai',
          'defaultModel': 'gpt-5',
          'defaultBaseURL': 'https://api.example.com/v1',
          'defaultResponsibility': 'implement',
          'defaultComplexity': 'high',
        },
        'monitor': {
          'enabled': true,
          'coordinatorURL': 'https://monitor.example.com',
          'runtimeID': 'runtime-1',
          'name': 'Runtime One',
          'labels': {'team': 'dev'},
          'snapshotIntervalMs': 4000,
          'queueSize': 64,
        },
        'tailscale': {
          'enabled': true,
          'hostname': 'tastecode-dev',
          'stateDir': '.tastecode/tailscale/tastecode-dev',
          'clientID': 'ts-oauth-client',
          'ephemeral': true,
          'tags': ['tag:tastecode-runtime'],
          'serveRuntimeAPI': true,
          'serveMonitor': true,
          'listenPort': 8765,
          'allowFunnel': false,
          'adminAPI': {
            'enabled': true,
            'tailnet': 'example.com',
            'oauthClientID': 'admin-oauth-client',
            'scopes': ['devices:core', 'users:read'],
          },
        },
        'agentModelRouting': {'enabled': true},
        'providers': {
          'openai': {'model': 'gpt-5'}
        },
        'models': {
          'gpt-5': {
            'model': 'gpt-5',
            'contextWindow': 200000,
            'compactContextWindow': 64000,
          },
        },
        'performance': {'agentLaneParallelism': 2},
      },
      'secrets': {
        'monitor.token': {'configured': true, 'source': 'settings'},
        'tailscale.authKey': {'configured': true, 'source': 'env'},
        'tailscale.adminAPI.oauthClientSecret': {
          'configured': true,
          'source': 'settings'
        },
      },
      'restartRequired': true,
      'schemaVersion': 1,
    });

    expect(settings.workspace.settings.teamAgent.laneCount, 4);
    expect(settings.workspace.settings.teamAgent.privacy, 'local_only');
    expect(settings.workspace.settings.monitor.name, 'Runtime One');
    expect(settings.workspace.settings.tailscale.enabled, isTrue);
    expect(settings.workspace.settings.tailscale.hostname, 'tastecode-dev');
    expect(settings.workspace.settings.tailscale.serveMonitor, isTrue);
    expect(
        settings.workspace.settings.tailscale.adminAPI.tailnet, 'example.com');
    expect(settings.workspace.settings.tailscale.adminAPI.scopes,
        ['devices:core', 'users:read']);
    expect(
        settings.workspace.settings.models['gpt-5']?['contextWindow'], 200000);
    expect(settings.workspace.settings.models['gpt-5']?['compactContextWindow'],
        64000);
    expect(settings.workspace.secrets['monitor.token']?.configured, isTrue);
    expect(settings.workspace.secrets['tailscale.authKey']?.source, 'env');
    expect(settings.restartRequired, isTrue);
  });

  test(
      'WorkspaceSettingsBody preserves ordered agent model routing responsibilities',
      () {
    final body = WorkspaceSettingsBody.fromJson({
      'teamAgent': {},
      'monitor': {},
      'tailscale': {},
      'agentModelRouting': {
        'enabled': true,
        'defaultProfile': 'balanced',
        'responsibilities': {
          'implement': ['anthropic-sonnet', 'openai-gpt-4-1'],
          'review': ['openai-gpt-4-1', 'local-qwen'],
        },
      },
      'providers': {},
      'models': {},
      'performance': {},
    });

    final routing = body.agentModelRouting;
    expect(routing['enabled'], isTrue);
    expect(routing['defaultProfile'], 'balanced');
    expect(
      (routing['responsibilities'] as Map)['implement'],
      ['anthropic-sonnet', 'openai-gpt-4-1'],
    );
    expect(
      (body.toJson()['agentModelRouting'] as Map)['responsibilities'],
      {
        'implement': ['anthropic-sonnet', 'openai-gpt-4-1'],
        'review': ['openai-gpt-4-1', 'local-qwen'],
      },
    );
  });

  test('WorkspaceSettingsPatch serializes structured settings only', () {
    final patch = WorkspaceSettingsPatch(
      settings: WorkspaceSettingsBody(
        teamAgent: TeamAgentSettings.defaults().copyWith(laneCount: 5),
        monitor: MonitorSettingsView.defaults().copyWith(name: 'runtime'),
        tailscale: TailscaleSettingsView.defaults().copyWith(
          enabled: true,
          hostname: 'tastecode-dev',
          adminAPI: TailscaleAdminSettingsView.defaults().copyWith(
            enabled: true,
            tailnet: 'example.com',
          ),
        ),
        agentModelRouting: const {'enabled': true},
        providers: const {},
        models: const {
          'gpt-5': {
            'model': 'gpt-5',
            'contextWindow': 200000,
            'compactContextWindow': 64000,
          },
        },
        performance: const {},
      ),
    );

    expect(patch.toJson()['settings']['teamAgent']['laneCount'], 5);
    expect(patch.toJson()['settings']['monitor']['name'], 'runtime');
    expect(patch.toJson()['settings']['tailscale']['enabled'], isTrue);
    expect(
        patch.toJson()['settings']['tailscale']['hostname'], 'tastecode-dev');
    expect(patch.toJson()['settings']['tailscale']['adminAPI']['tailnet'],
        'example.com');
    expect(
        patch.toJson()['settings']['models']['gpt-5']['compactContextWindow'],
        64000);
  });

  test(
      'WorkspaceSettingsPatch serializes agent routing fields without pruning unrelated keys',
      () {
    final patch = WorkspaceSettingsPatch(
      settings: WorkspaceSettingsBody(
        teamAgent: TeamAgentSettings.defaults(),
        monitor: MonitorSettingsView.defaults(),
        tailscale: TailscaleSettingsView.defaults(),
        agentModelRouting: const {
          'enabled': true,
          'defaultProfile': 'balanced',
          'localFirst': true,
          'fallbackPolicy': 'ordered',
          'maxFallbacks': 3,
          'healthCacheTTLSeconds': 30,
          'responsibilities': {
            'implement': ['anthropic-sonnet', 'openai-gpt-4-1'],
            'custom-role': ['local-qwen'],
          },
        },
        providers: const {},
        models: const {},
        performance: const {},
      ),
    );

    final settings = patch.toJson()['settings'] as Map<String, dynamic>;
    final routing = settings['agentModelRouting'] as Map<String, dynamic>;
    expect(routing['enabled'], isTrue);
    expect(routing['defaultProfile'], 'balanced');
    expect(routing['localFirst'], isTrue);
    expect(routing['fallbackPolicy'], 'ordered');
    expect(routing['maxFallbacks'], 3);
    expect(routing['healthCacheTTLSeconds'], 30);
    expect(routing['responsibilities'], {
      'implement': ['anthropic-sonnet', 'openai-gpt-4-1'],
      'custom-role': ['local-qwen'],
    });
  });

  test('Tailnet runtime and admin read models parse JSON', () {
    final status = TailnetRuntimeStatus.fromJson({
      'enabled': true,
      'state': 'online',
      'hostname': 'tastecode-dev',
      'tailscaleIPv4': '100.64.0.10',
      'tailscaleIPv6': 'fd7a:115c:a1e0::1',
      'remoteUrl': 'https://tastecode-dev.tailnet.ts.net',
      'funnelUrl': 'https://tastecode-dev.tailnet.ts.net',
      'authUrl': 'https://login.tailscale.com/a/abc',
      'authMode': 'oauth',
      'tags': ['tag:tastecode-runtime'],
      'serveRuntimeAPI': true,
      'serveMonitor': false,
      'allowFunnel': true,
    });
    final device = TailnetDevice.fromJson({
      'id': 'node-1',
      'nodeId': 'n1',
      'name': 'tastecode-dev.example.ts.net',
      'hostname': 'tastecode-dev',
      'user': 'dev@example.com',
      'addresses': ['100.64.0.10'],
      'os': 'macOS',
      'clientVersion': '1.98.1',
      'tags': ['tag:tastecode-runtime'],
      'authorized': true,
      'keyExpiryDisabled': true,
      'lastSeen': '2026-05-11T00:00:00Z',
      'connectedToControl': true,
      'isEphemeral': true,
      'advertisedRoutes': ['10.0.0.0/24'],
      'enabledRoutes': ['10.0.0.0/24'],
    });
    final user = TailnetUser.fromJson({
      'id': 'user-1',
      'displayName': 'Dev User',
      'loginName': 'dev@example.com',
      'tailnetId': 'tailnet-1',
      'created': '2026-05-10T00:00:00Z',
      'type': 'member',
      'role': 'admin',
      'status': 'active',
      'deviceCount': 2,
      'currentlyConnected': true,
    });
    final key = TailnetKey.fromJson({
      'id': 'key-1',
      'keyType': 'auth',
      'description': 'Runtime key',
      'created': '2026-05-10T00:00:00Z',
      'expires': '2026-06-10T00:00:00Z',
      'invalid': false,
      'scopes': ['devices:core'],
      'tags': ['tag:tastecode-runtime'],
      'userId': 'user-1',
    });
    final preview = TailnetPolicyPreview.fromJson({
      'requiredTags': ['tag:tastecode-runtime', 'tag:tastecode-admin'],
      'declaredTags': ['tag:tastecode-runtime'],
      'missingTags': ['tag:tastecode-admin'],
      'tagOwnershipChecks': [
        {
          'tag': 'tag:tastecode-runtime',
          'owners': ['tag:tastecode-runtime'],
          'declared': true,
          'explicitlyAssignable': true,
          'selfOwned': true,
          'status': 'self_owned',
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
          'allowed': true,
          'matchedBy': 'acl',
          'matchedSources': ['group:tastecode-admins'],
        }
      ],
      'labelTagMappings': [
        {
          'labelKey': 'team',
          'labelValue': 'ops',
          'tag': 'tag:tastecode-team-ops',
          'declared': true,
          'assignable': true,
          'status': 'assignable',
          'description': 'Policy permits this label tag.',
        }
      ],
      'proposedPatch': {
        'hasChanges': true,
        'tagOwnerUpdates': [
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
        'hujsonSnippet': '{"tagOwners":{}}',
        'notes': ['Define missing groups.'],
      },
      'devicesWithUnexpectedTags': [
        {
          'id': 'node-1',
          'hostname': 'tastecode-dev',
          'unexpectedTags': ['tag:other'],
        }
      ],
      'policyETag': 'etag-1',
    });

    expect(status.remoteUrl, contains('tastecode-dev'));
    expect(status.funnelUrl, startsWith('https://'));
    expect(status.allowFunnel, isTrue);
    expect(status.authUrl, contains('login.tailscale.com'));
    expect(status.tags, ['tag:tastecode-runtime']);
    expect(device.addresses, ['100.64.0.10']);
    expect(device.connectedToControl, isTrue);
    expect(user.loginName, 'dev@example.com');
    expect(user.currentlyConnected, isTrue);
    expect(key.description, 'Runtime key');
    expect(key.scopes, ['devices:core']);
    expect(preview.missingTags, ['tag:tastecode-admin']);
    expect(preview.tagOwnershipChecks.first.selfOwned, isTrue);
    expect(preview.tagOwnershipChecks.last.status, 'missing_tag');
    expect(preview.missingReferencedGroups, ['group:missing-admins']);
    expect(preview.accessChecks.single.matchedBy, 'acl');
    expect(preview.labelTagMappings.single.tag, 'tag:tastecode-team-ops');
    expect(preview.labelTagMappings.single.assignable, isTrue);
    expect(preview.proposedPatch?.tagOwnerUpdates.single.tag,
        'tag:tastecode-admin');
    expect(preview.proposedPatch?.accessRules.single.destination,
        ['tag:tastecode-runtime:8765']);
    expect(preview.devicesWithUnexpectedTags.single.hostname, 'tastecode-dev');
  });

  test('TasteCodeApi fetches Tailnet read endpoints', () async {
    final statusClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'enabled': true,
        'state': 'online',
        'hostname': 'tastecode-dev',
        'remoteUrl': 'https://tastecode-dev.tailnet.ts.net',
        'funnelUrl': 'https://tastecode-dev.tailnet.ts.net',
        'authUrl': 'https://login.tailscale.com/a/abc',
        'serveRuntimeAPI': true,
        'allowFunnel': true,
      }),
    );
    final statusApi =
        TasteCodeApi(baseUrl: 'http://runtime.test', client: statusClient);

    final status = await statusApi.fetchTailnetStatus();

    expect(status.state, 'online');
    expect(status.funnelUrl, startsWith('https://'));
    expect(status.authUrl, contains('login.tailscale.com'));
    expect(statusClient.path, '/api/tailscale/status');

    final deviceClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'devices': [
          {'id': 'node-1', 'hostname': 'tastecode-dev'}
        ],
      }),
    );
    final deviceApi =
        TasteCodeApi(baseUrl: 'http://runtime.test', client: deviceClient);

    final devices = await deviceApi.fetchTailnetDevices();

    expect(devices.single.id, 'node-1');
    expect(deviceClient.path, '/api/tailscale/devices');

    final userClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'users': [
          {'id': 'user-1', 'loginName': 'dev@example.com'}
        ],
      }),
    );
    final userApi =
        TasteCodeApi(baseUrl: 'http://runtime.test', client: userClient);

    final users = await userApi.fetchTailnetUsers();

    expect(users.single.loginName, 'dev@example.com');
    expect(userClient.path, '/api/tailscale/users');

    final keyClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'keys': [
          {'id': 'key-1', 'description': 'Runtime key'}
        ],
      }),
    );
    final keyApi =
        TasteCodeApi(baseUrl: 'http://runtime.test', client: keyClient);

    final keys = await keyApi.fetchTailnetKeys(all: true);

    expect(keys.single.id, 'key-1');
    expect(keyClient.path, '/api/tailscale/keys?all=true');

    final policyClient = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'requiredTags': ['tag:tastecode-runtime'],
        'declaredTags': [],
        'missingTags': ['tag:tastecode-runtime'],
        'tagOwnershipChecks': [
          {
            'tag': 'tag:tastecode-runtime',
            'declared': true,
            'explicitlyAssignable': false,
            'exactMatchRequired': true,
            'status': 'exact_match_required',
          }
        ],
        'accessChecks': [
          {
            'name': 'runtime_api',
            'destinationTag': 'tag:tastecode-runtime',
            'port': 8765,
            'allowed': false,
          }
        ],
        'labelTagMappings': [
          {
            'labelKey': 'team',
            'labelValue': 'ops',
            'tag': 'tag:tastecode-team-ops',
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
              'owners': ['tag:tastecode-runtime'],
            }
          ],
          'hujsonSnippet': '{"tagOwners":{}}',
        },
        'policyETag': 'etag-1',
      }),
    );
    final policyApi =
        TasteCodeApi(baseUrl: 'http://runtime.test', client: policyClient);

    final preview = await policyApi.fetchTailnetPolicyPreview();

    expect(preview.missingTags, ['tag:tastecode-runtime']);
    expect(preview.tagOwnershipChecks.single.exactMatchRequired, isTrue);
    expect(preview.accessChecks.single.allowed, isFalse);
    expect(preview.labelTagMappings.single.status, 'missing_policy_tag');
    expect(preview.proposedPatch?.hujsonSnippet, '{"tagOwners":{}}');
    expect(policyClient.path, '/api/tailscale/policy/preview');
  });

  group('plugin right-sidebar action execution', () {
    PluginSummaryItem pluginFixture(Map<String, Object?> actionJson) {
      return PluginSummaryItem.fromJson({
        'id': 'github',
        'name': 'GitHub',
        'version': '0.1.0',
        'description': 'GitHub workflows',
        'kind': 'builtin',
        'enabled': true,
        'state': 'ready',
        'lastError': '',
        'toolCount': 1,
        'root': '/tmp/github',
        'ui': {
          'rightSidebarTabs': [
            {
              'id': 'github',
              'title': 'GitHub',
              'icon': 'web',
              'renderer': 'workflowPanel',
              'tool': 'github',
              'inputLabel': 'Repository or task',
              'actions': [actionJson],
            },
          ],
        },
      });
    }

    test('parses explicit assistant workflow execution', () {
      final plugin = pluginFixture({
        'id': 'issue-plan',
        'label': 'Issue Plan',
        'action': 'issue_plan',
        'execution': 'assistant_workflow',
        'primary': true,
      });

      final action = plugin.ui.rightSidebarTabs.single.actions.single;

      expect(action.execution, pluginActionExecutionAssistantWorkflow);
      expect(action.isAssistantWorkflow, isTrue);
      expect(action.isDirectExecution, isFalse);
    });

    test('unknown workflow panel execution falls back to assistant workflow',
        () {
      final plugin = pluginFixture({
        'id': 'custom-workflow',
        'label': 'Custom Workflow',
        'action': 'custom_workflow',
        'execution': 'custom_future_value',
      });
      final tab = plugin.ui.rightSidebarTabs.single;
      final action = tab.actions.single;

      expect(pluginRightSidebarActionExecution(tab, action),
          pluginActionExecutionAssistantWorkflow);
    });

    test('direct action keeps direct plugin command prompt', () {
      final plugin = pluginFixture({
        'id': 'status',
        'label': 'Status',
        'action': 'status',
        'execution': 'direct',
      });
      final tab = plugin.ui.rightSidebarTabs.single;
      final action = tab.actions.single;

      final prompt = pluginSidebarDirectActionPrompt(
        plugin: plugin,
        tab: tab,
        action: action,
        input: 'owner/repo',
      );

      expect(prompt,
          '/plugin run github {"action":"status","args":"owner/repo","objective":"owner/repo"}');
    });

    test(
        'assistant workflow prompt is user-facing and hides plugin run command',
        () {
      final plugin = pluginFixture({
        'id': 'issue-plan',
        'label': 'Issue Plan',
        'action': 'issue_plan',
        'execution': 'assistant_workflow',
      });
      final tab = plugin.ui.rightSidebarTabs.single;
      final action = tab.actions.single;

      final prompt = pluginSidebarAssistantWorkflowPrompt(
        plugin: plugin,
        tab: tab,
        action: action,
        input: 'autobytaste/taste-code issue 123',
      );

      expect(prompt,
          contains('Run the GitHub right-panel workflow "Issue Plan".'));
      expect(prompt, contains('autobytaste/taste-code issue 123'));
      expect(prompt, contains('Use the configured MCP server'));
      expect(
          prompt,
          contains(
              'Do not post comments, apply labels, merge, close, create releases'));
      expect(prompt, isNot(contains('/plugin run')));
      expect(prompt, isNot(contains('Plugin tool: github')));
    });

    test(
        'github issue plan assistant workflow prompt avoids raw plugin transcript markers',
        () {
      final plugin = PluginSummaryItem.fromJson({
        'id': 'github',
        'name': 'GitHub',
        'version': '0.1.0',
        'description': 'GitHub workflows',
        'kind': 'builtin',
        'enabled': true,
        'state': 'ready',
        'lastError': '',
        'toolCount': 1,
        'root': '/tmp/github',
        'ui': {
          'rightSidebarTabs': [
            {
              'id': 'github',
              'title': 'GitHub',
              'renderer': 'workflowPanel',
              'tool': 'github',
              'actions': [
                {
                  'id': 'issue-plan',
                  'label': 'Issue Plan',
                  'action': 'issue_plan',
                  'execution': 'assistant_workflow',
                  'primary': true,
                },
              ],
            },
          ],
        },
      });
      final tab = plugin.ui.rightSidebarTabs.single;
      final action = tab.actions.single;

      final display =
          pluginSidebarActionDisplayText(plugin: plugin, action: action);
      final prompt = pluginSidebarAssistantWorkflowPrompt(
        plugin: plugin,
        tab: tab,
        action: action,
        input: 'owner/repo issue 456',
      );

      expect(display, 'GitHub: Issue Plan');
      expect(prompt,
          contains('Run the GitHub right-panel workflow "Issue Plan".'));
      expect(prompt, contains('owner/repo issue 456'));
      expect(prompt, isNot(contains('/plugin run github')));
      expect(prompt, isNot(contains('Plugin tool: github')));
      expect(prompt, isNot(contains('"action":"issue_plan"')));
    });
  });

  test('RuntimeWorkforce parses result summaries and formats completion report',
      () {
    final workforce = RuntimeWorkforce.fromJson({
      'source': 'team_get',
      'teams': [
        {
          'team_id': 'team-1',
          'name': 'Implementation team',
          'status': 'completed',
          'agent_count': 1,
          'summary': {'completed': 1},
          'agents': [
            {
              'agent_id': 'agent-1',
              'name': 'implement',
              'status': 'completed',
              'result_summary': 'Patched team completion reporting.',
            }
          ],
        }
      ],
    });

    expect(workforce.hasActiveAgents, isFalse);
    expect(workforce.teams.single.agents.single.resultSummary,
        'Patched team completion reporting.');
    final report = workforceCompletionReport(workforce);
    expect(report, contains('## Team agent report'));
    expect(report, contains('All 1 team agent completed.'));
    expect(report, contains('implement: completed'));
    expect(report, contains('Patched team completion reporting.'));
  });

  test('RuntimeWorkforce completion report prefers coordination synthesis', () {
    final longFinding =
        'Full preserved finding: ${List.filled(80, 'auth propagation evidence').join(' ')}';
    const synthesis =
        'Completed coordination for Review team: all 2 lane(s) finished.\n\n'
        'Subagent results:\n'
        '- API review: Found missing auth propagation.\n'
        '- UI review: Found truncated coordination report.';
    final fullSynthesis = '$synthesis\n$longFinding';
    final workforce = RuntimeWorkforce.fromJson({
      'source': 'team_get',
      'teams': [
        {
          'team_id': 'team-1',
          'name': 'Review team',
          'status': 'completed',
          'agent_count': 2,
          'summary': {'completed': 2},
          'orchestration': {
            'status': 'completed',
            'result_summary': fullSynthesis,
          },
          'agents': [
            {
              'agent_id': 'agent-1',
              'name': 'api-review',
              'status': 'completed',
              'result_summary': 'agent one summary',
            },
            {
              'agent_id': 'agent-2',
              'name': 'ui-review',
              'status': 'completed',
              'result_summary': 'agent two summary',
            },
          ],
        }
      ],
    });

    final report = workforceCompletionReport(workforce);
    expect(report, contains('## Team agent report'));
    expect(report, contains('- Coordination: completed'));
    expect(report, contains('Subagent results:'));
    expect(report, contains('Found missing auth propagation.'));
    expect(report, contains('Found truncated coordination report.'));
    expect(report, contains(longFinding));
    expect(report, isNot(contains('api-review: completed')));
  });

  test('RuntimeWorkforce completion report does not preview fallback details',
      () {
    final longAgentSummary =
        'Full agent result: ${List.filled(80, 'review finding').join(' ')}';
    final workforce = RuntimeWorkforce.fromJson({
      'source': 'team_get',
      'teams': [
        {
          'team_id': 'team-1',
          'name': 'Review team',
          'status': 'completed',
          'agent_count': 1,
          'summary': {'completed': 1},
          'agents': [
            {
              'agent_id': 'agent-1',
              'name': 'api-review',
              'status': 'completed',
              'result_summary': longAgentSummary,
            },
          ],
        }
      ],
    });

    final report = workforceCompletionReport(workforce);
    expect(report, contains(longAgentSummary));
    expect(report, isNot(contains('...')));
  });

  group('tool call detail presentation', () {
    test('only bash tool calls use terminal-style expanded details', () {
      final bashTool = RuntimeTool(
        id: 'bash-1',
        name: 'bash',
        input: 'echo hello',
        output: '{"stdout":"hello\n","exitCode":0}',
        isError: false,
        running: false,
      );
      final genericRunTool = RuntimeTool(
        id: 'run-1',
        name: 'run',
        input: '{"command":"echo hello"}',
        output: '{"stdout":"hello\n","exitCode":0}',
        isError: false,
        running: false,
      );

      expect(isBashToolCall(bashTool), isTrue);
      expect(isExecutionTool(bashTool), isTrue);
      expect(isBashToolCall(genericRunTool), isFalse);
      expect(isExecutionTool(genericRunTool), isTrue);
    });

    test('expanded non-bash details use plain labels and values', () {
      final tool = RuntimeTool(
        id: 'search-1',
        name: 'grep_search',
        input: '{"query":"needle","path":"/tmp/example"}',
        output: '{"stdout":"found match\n","exitCode":0}',
        isError: false,
        running: false,
      );

      final details = humanReadableToolDetails(tool);

      expect(details.map((detail) => detail.label), contains('Searched for'));
      expect(details.map((detail) => detail.label), contains('Result'));
      expect(details.any((detail) => detail.value.contains('stdout')), isFalse);
      expect(details.any((detail) => detail.value.contains('output')), isTrue);
    });
  });

  test('TasteCodeApi fetchOnboardingStatus reads onboarding endpoint',
      () async {
    final client = _CaptureJsonClient(
      statusCode: 200,
      responseBody: jsonEncode({
        'ready': true,
        'runtime': {'ready': true, 'status': 'connected'},
        'provider': {'ready': true, 'status': 'configured'},
        'plugins': {'ready': true, 'status': 'ready'},
        'mcp': {'ready': true, 'status': 'ready'},
        'workspace': {'ready': true, 'status': 'ready'},
        'diagnostics': [],
        'recommendedStep': {'id': 'start_chat'},
      }),
    );
    final api = TasteCodeApi(
      baseUrl: 'http://localhost:8765',
      client: client,
    );

    final status = await api.fetchOnboardingStatus();

    expect(client.method, 'GET');
    expect(client.path, '/api/onboarding/status');
    expect(status.ready, isTrue);
    expect(status.recommendedStep.id, 'start_chat');
  });

  group('onboarding status models', () {
    test('parses ready onboarding status response', () {
      final status = RuntimeOnboardingStatus.fromJson({
        'ready': true,
        'runtime': {
          'ready': true,
          'status': 'connected',
          'sessionId': 'session-123',
          'cwd': '/tmp/project',
          'permissionMode': 'workspace-write',
          'sessionBackend': 'jsonl',
          'contextUsed': 12,
          'contextMax': 256
        },
        'provider': {
          'ready': true,
          'status': 'configured',
          'provider': 'deepseek',
          'providerId': 'deepseek',
          'providerLabel': 'DeepSeek',
          'model': 'deepseek-chat',
          'baseUrl': 'https://api.deepseek.com/v1',
          'auth': 'api_key',
          'health': 'ok'
        },
        'plugins': {
          'ready': true,
          'status': 'ready',
          'total': 1,
          'readyCount': 1,
          'needsAction': 0,
          'failed': 0,
          'disabled': 0
        },
        'mcp': {
          'ready': false,
          'status': 'not_configured',
          'total': 0,
          'readyCount': 0,
          'needsAction': 0,
          'failed': 0,
          'disabled': 0
        },
        'workspace': {
          'ready': true,
          'status': 'ready',
          'cwd': '/tmp/project',
          'sessionId': 'session-123',
          'sessionBackend': 'jsonl',
          'sessionUri': '/tmp/project/.tastecode/sessions/session-123.jsonl'
        },
        'diagnostics': [],
        'recommendedStep': {
          'id': 'start_chat',
          'title': 'Start first chat',
          'message': 'TasteCode is ready for your first workflow.',
          'action': 'focus_composer'
        },
      });
      expect(status.ready, isTrue);
      expect(status.runtime.status, 'connected');
      expect(status.provider.provider, 'deepseek');
      expect(status.provider.model, 'deepseek-chat');
      expect(status.plugins.readyCount, 1);
      expect(status.workspace.cwd, '/tmp/project');
      expect(status.recommendedStep.id, 'start_chat');
    });

    test('parses diagnostics and defaults missing sections safely', () {
      final status = RuntimeOnboardingStatus.fromJson({
        'diagnostics': [
          {
            'category': 'provider',
            'code': 'missing_configuration',
            'severity': 'warning',
            'summary': 'Provider/model setup is not complete.',
            'action': 'Open Settings.',
            'details': 'No provider selected'
          }
        ],
        'recommendedStep': {
          'id': 'configure_provider',
          'title': 'Configure provider',
          'message': 'Choose a provider and model.',
          'action': 'open_settings'
        },
      });
      expect(status.ready, isFalse);
      expect(status.runtime.status, 'unknown');
      expect(status.provider.status, 'missing_configuration');
      expect(status.diagnostics.single.category, 'provider');
      expect(status.diagnostics.single.code, 'missing_configuration');
      expect(status.recommendedStep.action, 'open_settings');
    });
  });

  group('conversation display adapter', () {
    RuntimeProviderChoice provider({
      required String id,
      String label = '',
      String type = '',
      String providerName = '',
      String baseUrl = '',
      String openAIAPI = '',
      bool local = false,
      String conversationDisplay = 'auto',
    }) {
      return RuntimeProviderChoice(
        id: id,
        label: label,
        type: type,
        provider: providerName,
        model: 'model',
        baseUrl: baseUrl,
        openAIAPI: openAIAPI,
        auth: 'none',
        local: local,
        conversationDisplay: conversationDisplay,
        enabled: true,
        available: true,
        active: true,
        detail: '',
      );
    }

    test('uses Codex display as the shared interface for every provider', () {
      final choices = [
        provider(id: 'codex', conversationDisplay: 'codex'),
        provider(id: 'openai', type: 'openai'),
        provider(id: 'local', type: 'openai-compatible', local: true),
        provider(id: 'lmstudio', conversationDisplay: 'lmstudio', local: true),
        provider(id: 'vllm', type: 'vllm', conversationDisplay: 'vllm'),
        provider(id: 'deepseek', type: 'deepseek'),
        provider(id: 'anthropic', type: 'anthropic'),
      ];

      for (final choice in choices) {
        expect(
          resolveConversationDisplayMode(choice),
          ConversationDisplayMode.codex,
          reason: '${choice.id} should render through the standard adapter',
        );
      }
    });
  });
}

Future<void> _runTestGit(String cwd, List<String> args) async {
  final result = await io.Process.run('git', args, workingDirectory: cwd);
  if (result.exitCode != 0) {
    fail('git ${args.join(' ')} failed: ${result.stderr}${result.stdout}');
  }
}

class _CaptureStreamClient extends http.BaseClient {
  _CaptureStreamClient({required this.statusCode, required this.responseBody});

  final int statusCode;
  final String responseBody;
  String method = '';
  String path = '';
  bool closed = false;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    method = request.method;
    path = request.url.path;
    if (request.url.hasQuery) {
      path = '$path?${request.url.query}';
    }
    return http.StreamedResponse(
      Stream.value(utf8.encode(responseBody)),
      statusCode,
      headers: const {'content-type': 'text/event-stream'},
    );
  }

  @override
  void close() {
    closed = true;
    super.close();
  }
}

class _CaptureJsonClient extends http.BaseClient {
  _CaptureJsonClient({required this.statusCode, required this.responseBody});

  final int statusCode;
  final String responseBody;
  String method = '';
  String path = '';
  Map<String, String> headers = const {};
  Map<String, dynamic> body = const {};

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    method = request.method;
    headers = Map<String, String>.from(request.headers);
    path = request.url.path;
    if (request.url.hasQuery) {
      path = '$path?${request.url.query}';
    }
    if (request is http.Request && request.body.isNotEmpty) {
      body = jsonDecode(request.body) as Map<String, dynamic>;
    } else {
      final finalizedBody = await request.finalize().bytesToString();
      if (finalizedBody.isNotEmpty) {
        body = jsonDecode(finalizedBody) as Map<String, dynamic>;
      }
    }
    return http.StreamedResponse(
      Stream.value(utf8.encode(responseBody)),
      statusCode,
      headers: const {'content-type': 'application/json'},
    );
  }
}

class _FakeHttpClient extends http.BaseClient {
  _FakeHttpClient(this.handler);

  final Future<http.Response> Function(http.Request request) handler;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final normalRequest = http.Request(request.method, request.url);
    normalRequest.headers.addAll(request.headers);
    if (request is http.Request) {
      normalRequest.bodyBytes = request.bodyBytes;
    }
    final response = await handler(normalRequest);
    return http.StreamedResponse(
      Stream<List<int>>.value(response.bodyBytes),
      response.statusCode,
      headers: response.headers,
      reasonPhrase: response.reasonPhrase,
    );
  }
}

class _MultipartCaptureClient extends http.BaseClient {
  _MultipartCaptureClient(this.handler);

  final Future<http.Response> Function(
    http.BaseRequest request,
    List<int> bodyBytes,
  ) handler;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final bodyBytes = await request.finalize().toBytes();
    final response = await handler(request, bodyBytes);
    return http.StreamedResponse(
      Stream<List<int>>.value(response.bodyBytes),
      response.statusCode,
      headers: response.headers,
      reasonPhrase: response.reasonPhrase,
    );
  }
}

class _MethodNotAllowedClient extends http.BaseClient {
  final methods = <String>[];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    methods.add(request.method);
    return http.StreamedResponse(
      Stream.value(utf8.encode('{"error":"method not allowed"}')),
      405,
      headers: const {'content-type': 'application/json'},
    );
  }
}

class _CaptureTurnStreamClient extends http.BaseClient {
  Map<String, dynamic> requestBody = const {};

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    requestBody = jsonDecode(await request.finalize().bytesToString())
        as Map<String, dynamic>;
    return http.StreamedResponse(
      Stream.value(utf8.encode('{"type":"done"}\n')),
      200,
      headers: const {'content-type': 'application/x-ndjson'},
    );
  }
}

void _backgroundChatCompletionActivationTests() {
  group('background chat completion activation policy', () {
    test('canonical active chat comparison handles history file suffixes', () {
      expect(
        chatIdsReferToSameActiveConversation(
          chatId: 'sess_123.jsonl',
          activeChatId: 'sess_123',
        ),
        isTrue,
      );
      expect(
        chatIdsReferToSameActiveConversation(
          chatId: 'sess_123.rot-1',
          activeChatId: 'sess_123.json',
        ),
        isTrue,
      );
      expect(
        chatIdsReferToSameActiveConversation(
          chatId: 'sess_background',
          activeChatId: 'sess_visible',
        ),
        isFalse,
      );
    });

    test('inactive display refresh should stay passive at apply time', () {
      expect(
        refreshedChatMayUpdateActiveConversation(
          refreshedChatId: 'chat-b.jsonl',
          activeChatIdAtApplyTime: 'chat-a',
        ),
        isFalse,
      );
      expect(
        refreshedChatMayUpdateActiveConversation(
          refreshedChatId: 'chat-b.rot-2',
          activeChatIdAtApplyTime: 'chat-b',
        ),
        isTrue,
      );
    });

    test('activate can preserve hydrated running background detail', () {
      final store = ConversationStore(
        cachePolicy:
            const ConversationDetailCachePolicy(maxHydratedInactive: 2),
      );
      final visible = ChatConversation(id: 'chat-a', title: 'Visible')
        ..messages.add(ChatMessage.user('visible prompt'));
      final running = ChatConversation(
        id: 'chat-b',
        title: 'Background running',
        status: 'using tools',
      )
        ..busy = true
        ..messages.add(ChatMessage.user('background prompt'));
      final assistant = ChatMessage.assistant(
        'still working',
        turnDone: false,
      );
      running
        ..messages.add(assistant)
        ..activeAssistant = assistant;

      store.activateHydrated(visible);
      store.cacheHydratedDetail(
        ConversationDetail(
          chat: running,
          originalMessageCount: running.messages.length,
        ),
      );

      store.activate('chat-b', preserveHydratedDetail: true);

      expect(store.activeChatId, 'chat-b');
      expect(store.detailFor('chat-b')?.chat, same(running));
      expect(store.summaryFor('chat-b')?.active, isTrue);
      expect(store.summaryFor('chat-b')?.hydrated, isTrue);
      expect(store.summaryFor('chat-b')?.running, isTrue);
      expect(store.summaryFor('chat-a')?.active, isFalse);
    });

    test('activate drops hydrated detail by default while refresh is loading',
        () {
      final store = ConversationStore(
        cachePolicy:
            const ConversationDetailCachePolicy(maxHydratedInactive: 2),
      );
      final visible = ChatConversation(id: 'chat-a', title: 'Visible')
        ..messages.add(ChatMessage.user('visible prompt'));
      final stale = ChatConversation(id: 'chat-b', title: 'Stale')
        ..messages.add(ChatMessage.user('old prompt'));

      store.activateHydrated(visible);
      store.cacheHydratedDetail(
        ConversationDetail(
          chat: stale,
          originalMessageCount: stale.messages.length,
        ),
      );

      store.activate('chat-b');

      expect(store.activeChatId, 'chat-b');
      expect(store.detailFor('chat-b'), isNull);
      expect(store.summaryFor('chat-b')?.active, isTrue);
      expect(store.summaryFor('chat-b')?.hydrated, isFalse);
    });

    test(
        'cacheHydratedDetail updates inactive summary without changing active chat',
        () {
      final store = ConversationStore(
        cachePolicy:
            const ConversationDetailCachePolicy(maxHydratedInactive: 2),
      );
      final visible = ChatConversation(
        id: 'chat-a',
        title: 'Visible chat',
        status: 'ready',
      )..messages.add(ChatMessage.user('visible prompt'));
      final background = ChatConversation(
        id: 'chat-b',
        title: 'Background chat',
        status: 'ready',
      )
        ..messages.add(ChatMessage.user('background prompt'))
        ..messages.add(ChatMessage.assistant('background answer'));

      store.activateHydrated(visible);
      store.cacheHydratedDetail(
        ConversationDetail(
          chat: background,
          originalMessageCount: background.messages.length,
        ),
      );

      expect(store.activeChatId, 'chat-a');
      expect(store.summaryFor('chat-a')?.active, isTrue);
      expect(store.summaryFor('chat-b')?.active, isFalse);
      expect(store.summaryFor('chat-b')?.running, isFalse);
      expect(store.summaryFor('chat-b')?.status, 'ready');
      expect(store.detailFor('chat-b')?.chat, same(background));
    });
  });
}

void _attachedContextChipTests() {
  group('attached context chips', () {
    ChatMessage userWithSteering(String steeringText,
        {String text = 'Build it'}) {
      final message = ChatMessage.user(text);
      message.elements.add(ConversationElement.text(text));
      message.elements.add(ConversationElement.steerPrompt(steeringText));
      return message;
    }

    List<String> labelsFor(ChatMessage message) =>
        attachedContextChipsForMessage(message)
            .map((chip) => chip.label)
            .toList();

    test('derive AutoByTaste chip from attached steering context', () {
      final message = userWithSteering(
        'Use the AutoByTaste brainstorming workflow before implementation.',
      );

      expect(labelsFor(message), ['AutoByTaste', 'Workflow']);
    });

    test('derive MCP chip from attached steering context', () {
      final message = userWithSteering(
        'Attach the MCP provider mode and available MCP tools.',
      );

      expect(labelsFor(message), ['MCP']);
    });

    test('derive Workflow chip from attached steering context', () {
      final message = userWithSteering(
        'Run this request in workflow mode with planning gates.',
      );

      expect(labelsFor(message), ['Workflow']);
    });

    test('dedupe multiple known signals in stable order', () {
      final message = userWithSteering(
        'MCP mode is enabled. AutoByTaste workflow mode is attached. MCP remains enabled.',
      );

      expect(labelsFor(message), ['AutoByTaste', 'MCP', 'Workflow']);
    });

    test('show generic chip for unknown attached context', () {
      final message = userWithSteering(
        'Use private repository-specific steering instructions.',
      );

      expect(labelsFor(message), ['Context attached']);
    });

    test('show no chips when there is no attached context', () {
      final message =
          ChatMessage.user('Please configure MCP in the visible prompt only.');

      expect(labelsFor(message), isEmpty);
    });

    test('do not infer chips from visible prompt text', () {
      final message =
          ChatMessage.user('Please configure MCP and AutoByTaste settings.');
      message.elements.add(ConversationElement.text(message.text));

      expect(labelsFor(message), isEmpty);
    });

    test('assistant messages never derive attached context chips', () {
      final message = ChatMessage.assistant('Done');
      message.elements
          .add(ConversationElement.steerPrompt('AutoByTaste MCP workflow'));

      expect(labelsFor(message), isEmpty);
    });

    test('copy text includes attached mode labels for user prompts', () {
      final message = userWithSteering(
        'AutoByTaste workflow mode with MCP context is attached.',
        text: 'Build the provider status view.',
      );

      expect(
        formatChatMessageCopyText(message),
        'Build the provider status view.\n\nAttached modes: AutoByTaste, MCP, Workflow',
      );
    });

    test('copy text does not include raw attached steering text', () {
      final message = userWithSteering(
        'SECRET SYSTEM PROMPT: AutoByTaste workflow mode with MCP context.',
        text: 'Build the provider status view.',
      );

      final copyText = formatChatMessageCopyText(message);

      expect(copyText, contains('Attached modes: AutoByTaste, MCP, Workflow'));
      expect(copyText, isNot(contains('SECRET SYSTEM PROMPT')));
    });

    test('copy text is unchanged when no attached context chips exist', () {
      final message = ChatMessage.user('Plain visible prompt.');

      expect(formatChatMessageCopyText(message), 'Plain visible prompt.');
    });
  });
}

void _toolParserDisplayAdapterTests() {
  group('tool parser display adapters', () {
    test('qwen tool parser markup becomes display tool elements', () {
      final message = ChatMessage.assistant(
        'Before\n🔧TOOL_CALL_START_9f8e7d6c5b4a3210\n'
        '<function_name>bash</function_name>\n'
        '<parameters>{"cmd":"pwd"}</parameters>\n'
        '🔚TOOL_CALL_END_0123456789abcdef\nAfter',
        conversationDisplayMode: ConversationDisplayMode.vllm,
        toolCallParser: 'qwen-tool-parser',
      );

      final elements = message.displayElements;
      expect(elements.map((element) => element.kind).toList(), [
        ConversationElementKind.text,
        ConversationElementKind.tool,
        ConversationElementKind.text,
      ]);
      expect(elements[0].text, 'Before');
      expect(elements[1].tool?.name, 'bash');
      expect(elements[1].tool?.input, '{"cmd":"pwd"}');
      expect(elements[2].text, 'After');
      expect(message.copyText, 'Before\n\nAfter');
    });

    test('qwen tool parser supports aliases and malformed parameters', () {
      final message = ChatMessage.assistant(
        '🔧TOOL_CALL_START_9f8e7d6c5b4a3210\n'
        '<function_name>read_file</function_name>\n'
        '<parameters>{bad json</parameters>\n'
        '🔚TOOL_CALL_END_0123456789abcdef',
        toolCallParser: 'pi_qwen_tool',
      );

      final elements = message.displayElements;
      expect(elements.single.kind, ConversationElementKind.tool);
      expect(elements.single.tool?.name, 'read_file');
      expect(elements.single.tool?.input, '{}');
    });
  });
}

void _runningChatReselectionReconciliationTests() {
  group('running chat reselection reconciliation', () {
    test('chatConversationSatisfiesHistorySummary requires expected counts',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Chat')
        ..messages.add(ChatMessage.user('first prompt'));
      final summary = ProjectChatHistoryItem(
        chatId: 'chat-1',
        title: 'Chat',
        preview: 'done',
        messageCount: 2,
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        active: false,
        running: false,
        status: 'ready',
        createdAt: DateTime.parse('2026-01-01T00:00:00Z'),
        updatedAt: DateTime.parse('2026-01-01T00:00:10Z'),
      );

      expect(chatConversationSatisfiesHistorySummary(chat, summary), isFalse);

      chat.messages.add(ChatMessage.assistant('done'));

      expect(chatConversationSatisfiesHistorySummary(chat, summary), isTrue);
    });

    test('compactBody preserves stable sidebar title and preview snapshots',
        () {
      final chat = ChatConversation(id: 'chat-1', title: 'Fallback title')
        ..messages.add(ChatMessage.user('Explain why background chat vanished'))
        ..messages
            .add(ChatMessage.assistant('The hydrated body was compacted'));

      final titleBeforeCompaction = chat.resolvedTitle;
      final previewBeforeCompaction = chat.preview;

      chat.compactBody();

      expect(chat.messages, isEmpty);
      expect(chat.isBodyCompacted, isTrue);
      expect(chat.resolvedTitle, titleBeforeCompaction);
      expect(chat.preview, previewBeforeCompaction);

      chat.markBodyHydrated();

      expect(chat.isBodyCompacted, isFalse);
    });

    test('reconcile keeps fuller existing transcript when refresh is partial',
        () {
      final existing = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        workspacePath: '/workspace',
      )
        ..messages.add(ChatMessage.user('first prompt', seq: 1))
        ..messages.add(ChatMessage.assistant('first answer', seq: 2))
        ..messages.add(ChatMessage.user('second prompt', seq: 3))
        ..busy = true
        ..status = 'running';

      final refreshedAssistant = ChatMessage.assistant(
        'second answer is streaming',
        seq: 4,
        turnDone: false,
      );
      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        workspacePath: '/workspace',
        hasMoreBefore: true,
        totalBackendMessages: 4,
      )
        ..messages.add(ChatMessage.user('second prompt', seq: 3))
        ..messages.add(refreshedAssistant)
        ..activeAssistant = refreshedAssistant
        ..busy = true
        ..status = 'running';

      final result = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(result, same(existing));
      expect(existing.messages.map((m) => m.text).toList(), [
        'first prompt',
        'first answer',
        'second prompt',
        'second answer is streaming',
      ]);
      expect(existing.activeAssistant, same(existing.messages.last));
      expect(existing.hasMoreBefore, isTrue);
      expect(existing.totalBackendMessages, 4);
    });

    test('reconcile preserves active turn handles while backend is running',
        () {
      final liveDone = Completer<void>();
      final existingActive = ChatMessage.assistant(
        'live details from stream',
        seq: 2,
        turnDone: false,
      );
      final existing = ChatConversation(
        id: 'chat-live',
        title: 'Live chat',
        workspacePath: '/workspace',
      )
        ..messages.add(ChatMessage.user('run this', seq: 1))
        ..messages.add(existingActive)
        ..activeAssistant = existingActive
        ..activeTurnDone = liveDone
        ..activeInput = 'run this'
        ..queuedInputs = [
          QueuedChatInput(
              id: 7,
              input: 'queued followup',
              displayText: '',
              attachments: const []),
        ]
        ..busy = true
        ..status = 'streaming';

      final refreshedActive = ChatMessage.assistant(
        'backend projection',
        seq: 2,
        turnDone: false,
      );
      final refreshed = ChatConversation(
        id: 'chat-live',
        title: 'Live chat',
        workspacePath: '/workspace',
      )
        ..messages.add(ChatMessage.user('run this', seq: 1))
        ..messages.add(refreshedActive)
        ..activeAssistant = refreshedActive
        ..busy = true
        ..status = 'running';

      reconcileRefreshedChatInPlace(existing, refreshed, backendRunning: true);

      expect(existing.activeTurnDone, same(liveDone));
      expect(existing.activeInput, 'run this');
      expect(existing.queuedInputs.map((input) => input.id), [7]);
      expect(existing.busy, isTrue);
      expect(existing.hasLiveWork, isTrue);
    });

    test(
        'partial running refresh keeps local stream assistant text when backend lags',
        () {
      final existing = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        workspacePath: '/workspace',
      )
        ..busy = true
        ..status = 'running';
      existing.messages.addAll([
        ChatMessage.user('Please build the feature', seq: 1),
        ChatMessage.assistant('I will start now.', seq: 2),
      ]);
      final active = ChatMessage.assistant(
        'I am halfway through the implementation',
        seq: 3,
        turnDone: false,
      );
      existing.messages.add(active);
      existing.activeAssistant = active;

      final refreshed = ChatConversation(
        id: 'chat-running',
        title: 'Running chat',
        workspacePath: '/workspace',
        hasMoreBefore: true,
        totalBackendMessages: 3,
      )
        ..busy = true
        ..status = 'running';
      refreshed.messages.addAll([
        ChatMessage.user('Please build the feature', seq: 1),
        ChatMessage.assistant('', seq: 3, turnDone: false),
      ]);

      final resolved = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(identical(resolved, existing), isTrue);
      expect(existing.busy, isTrue);
      expect(existing.activeAssistant, same(active));
      expect(existing.messages.map((message) => message.text),
          contains(active.text));
      expect(
        existing.messages
            .where((message) => message.role == MessageRole.assistant),
        hasLength(2),
      );
    });

    test(
        'partial running refresh preserves richer live assistant text and tools',
        () {
      final existing = ChatConversation(
        id: 'chat-running-tools',
        title: 'Running chat',
        workspacePath: '/workspace',
      )
        ..busy = true
        ..status = 'using tools';
      existing.messages.add(ChatMessage.user('Inspect project', seq: 1));
      final active = ChatMessage.assistant(
        'I inspected the project and found the issue.',
        seq: 2,
        turnDone: false,
      );
      active.upsertTool(RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: 'rg unstable',
        output: 'match A\nmatch B',
        isError: false,
        running: false,
      ));
      existing.messages.add(active);
      existing.activeAssistant = active;

      final refreshed = ChatConversation(
        id: 'chat-running-tools',
        title: 'Running chat',
        workspacePath: '/workspace',
        hasMoreBefore: true,
        totalBackendMessages: 4,
      )
        ..busy = true
        ..status = 'running';
      refreshed.messages.addAll([
        ChatMessage.user('Inspect project', seq: 1),
        ChatMessage.assistant(
          'I inspected',
          seq: 2,
          turnDone: false,
        ),
      ]);

      final resolved = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(identical(resolved, existing), isTrue);
      expect(existing.activeAssistant, same(active));
      expect(existing.messages.last, same(active));
      expect(existing.messages.last.text,
          'I inspected the project and found the issue.');
      expect(existing.messages.last.tools, hasLength(1));
      expect(
          existing.messages.last.displayElements
              .where((element) => element.kind == ConversationElementKind.tool),
          hasLength(1));
    });

    test(
        'full running refresh keeps richer live assistant text when backend lags',
        () {
      final existing = ChatConversation(
        id: 'chat-running-full-refresh',
        title: 'Running chat',
        workspacePath: '/workspace',
      )
        ..busy = true
        ..status = 'running';
      existing.messages.add(ChatMessage.user('Build the UI', seq: 1));
      final active = ChatMessage.assistant(
        'I updated the chat history display and am verifying the final state.',
        seq: 2,
        turnDone: false,
      );
      existing.messages.add(active);
      existing.activeAssistant = active;

      final staleActive = ChatMessage.assistant(
        'I updated the chat history display',
        seq: 2,
        turnDone: false,
      );
      final refreshed = ChatConversation(
        id: 'chat-running-full-refresh',
        title: 'Running chat',
        workspacePath: '/workspace',
        totalBackendMessages: 2,
      )
        ..busy = true
        ..status = 'running';
      refreshed.messages.addAll([
        ChatMessage.user('Build the UI', seq: 1),
        staleActive,
      ]);
      refreshed.activeAssistant = staleActive;

      final resolved = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(resolved, same(existing));
      expect(existing.activeAssistant, same(active));
      expect(existing.messages.last, same(active));
      expect(
        existing.messages.last.text,
        'I updated the chat history display and am verifying the final state.',
      );
    });

    test(
        'partial running refresh preserves live turn state when chat is reselected',
        () {
      final liveTurnDone = Completer<void>();
      final existing = ChatConversation(
        id: 'chat-background-running',
        title: 'Running chat',
        workspacePath: '/workspace',
      )
        ..busy = true
        ..status = 'using tools'
        ..activeInput = 'Please keep running in background'
        ..activeTurnDone = liveTurnDone;
      existing.messages.addAll([
        ChatMessage.user('Please keep running in background', seq: 1),
      ]);
      final active = ChatMessage.assistant(
        'I am still working in the live stream',
        seq: 2,
        turnDone: false,
      );
      active.upsertTool(RuntimeTool(
        id: 'tool-live',
        name: 'bash',
        input: 'echo working',
        output: 'working',
        isError: false,
        running: true,
      ));
      existing
        ..messages.add(active)
        ..activeAssistant = active;

      final refreshedActive = ChatMessage.assistant(
        'I am still working in the live stream and backend caught up',
        seq: 2,
        turnDone: false,
      );
      refreshedActive.upsertTool(RuntimeTool(
        id: 'tool-live',
        name: 'bash',
        input: 'echo working',
        output: 'working',
        isError: false,
        running: true,
      ));
      final refreshed = ChatConversation(
        id: 'chat-background-running',
        title: 'Running chat',
        workspacePath: '/workspace',
        hasMoreBefore: true,
        totalBackendMessages: 3,
      )
        ..busy = true
        ..status = 'running';
      refreshed.messages.addAll([
        ChatMessage.user('Please keep running in background', seq: 1),
        refreshedActive,
      ]);
      refreshed.activeAssistant = refreshedActive;

      final resolved = reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(resolved, same(existing));
      expect(existing.busy, isTrue);
      expect(existing.activeTurnDone, same(liveTurnDone));
      expect(existing.activeInput, 'Please keep running in background');
      expect(existing.activeAssistant, same(existing.messages.last));
      expect(existing.messages.last.text, contains('backend caught up'));
      expect(existing.hasLiveWork, isTrue);
    });

    test(
        'partial refresh merges backend-completed assistant into optimistic local completion',
        () {
      final existing = ChatConversation(
        id: 'chat-completed-refresh',
        title: 'Completed chat',
        workspacePath: '/workspace',
      );
      existing.messages.addAll([
        ChatMessage.user('Please update the history view', seq: 1),
        ChatMessage.assistant(
          'I updated the history view and verified the file summary.',
          seq: 2,
        )..upsertTool(RuntimeTool(
            id: 'tool-local',
            name: 'Bash',
            input: 'flutter test',
            output: 'passing',
            isError: false,
            running: false,
          )),
      ]);

      final refreshedAssistant = ChatMessage.assistant(
        'I updated the history view and verified the file summary.',
        id: 'msg-backend-2',
        seq: 2,
      );
      final refreshed = ChatConversation(
        id: 'chat-completed-refresh',
        title: 'Completed chat',
        workspacePath: '/workspace',
        hasMoreBefore: true,
        totalBackendMessages: 2,
      );
      refreshed.messages.addAll([
        ChatMessage.user('Please update the history view',
            id: 'msg-backend-1', seq: 1),
        refreshedAssistant,
      ]);

      reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: false,
      );

      final assistants = existing.messages
          .where((message) => message.role == MessageRole.assistant)
          .toList();
      expect(existing.messages, hasLength(2));
      expect(assistants, hasLength(1));
      expect(assistants.single.id, 'msg-backend-2');
      expect(assistants.single.text,
          'I updated the history view and verified the file summary.');
      expect(assistants.single.tools.values.single.output, 'passing');
      expect(assistants.single.turnDone, isTrue);
    });

    test(
        'background refresh removes stale duplicate assistant projection for same running workforce',
        () {
      final existing = ChatConversation(
        id: 'chat-background-duplicate',
        title: 'Running chat',
        workspacePath: '/workspace',
      )
        ..busy = true
        ..status = 'running';
      existing.messages.add(ChatMessage.user('Run the agents', seq: 1));
      final active = ChatMessage.assistant(
        'Live stream has newer details from the running agents.',
        startedAt: DateTime.parse('2026-01-01T00:00:04Z'),
        turnDone: false,
      )..workforce = _testWorkforce('team-live', 'agent-live', 'running');
      existing
        ..messages.add(active)
        ..activeAssistant = active;

      final staleProjection = ChatMessage.assistant(
        '',
        startedAt: DateTime.parse('2026-01-01T00:00:02Z'),
        turnDone: false,
      )..workforce = _testWorkforce('team-live', 'agent-live', 'running');
      final refreshed = ChatConversation(
        id: 'chat-background-duplicate',
        title: 'Running chat',
        workspacePath: '/workspace',
        hasMoreBefore: true,
        totalBackendMessages: 3,
      )
        ..busy = true
        ..status = 'running';
      refreshed.messages.addAll([
        ChatMessage.user('Run the agents', seq: 1),
        staleProjection,
      ]);
      refreshed.activeAssistant = staleProjection;

      reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: true,
      );

      expect(existing.activeAssistant, same(active));
      expect(
        existing.messages
            .where((message) => message.role == MessageRole.assistant),
        [same(active)],
      );
      expect(existing.messages.last.text, contains('newer details'));
      expect(turnWorkSummariesForChat(existing), hasLength(1));
    });

    test('completed display refresh deduplicates optimistic final turn', () {
      final optimisticUser = ChatMessage.user(
        'Fix the duplicate chat display',
        startedAt: DateTime.parse('2026-01-01T00:00:00Z'),
      );
      final optimisticAssistant = ChatMessage.assistant(
        'The duplicate display is fixed.',
        startedAt: DateTime.parse('2026-01-01T00:00:01Z'),
      );
      final existing = ChatConversation(id: 'chat-final-refresh', title: 'Chat')
        ..messages.addAll([optimisticUser, optimisticAssistant])
        ..status = 'ready';

      final refreshed =
          ChatConversation(id: 'chat-final-refresh', title: 'Chat')
            ..messages.addAll([
              ChatMessage.user(
                'Fix the duplicate chat display',
                id: 'msg-user-1',
                seq: 1,
                startedAt: DateTime.parse('2026-01-01T00:00:02Z'),
              ),
              ChatMessage.assistant(
                'The duplicate display is fixed.',
                id: 'msg-assistant-1',
                seq: 2,
                startedAt: DateTime.parse('2026-01-01T00:00:03Z'),
              ),
            ]);

      reconcileRefreshedChatInPlace(
        existing,
        refreshed,
        backendRunning: false,
      );

      expect(existing.messages, hasLength(2));
      expect(
        existing.messages.map((message) => message.role).toList(),
        [MessageRole.user, MessageRole.assistant],
      );
      expect(
        existing.messages.map((message) => message.text).toList(),
        ['Fix the duplicate chat display', 'The duplicate display is fixed.'],
      );
      expect(existing.messages.first.id, 'msg-user-1');
      expect(existing.messages.last.id, 'msg-assistant-1');
    });

    test('display state does not reopen an old repeated answer as active turn',
        () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-background-running',
        'status': 'running',
        'running': true,
        'messages': [
          {
            'role': 'user',
            'text': 'first prompt',
            'seq': 1,
            'createdAt': '2026-01-01T00:00:01Z',
          },
          {
            'role': 'assistant',
            'text': 'same answer',
            'seq': 2,
            'createdAt': '2026-01-01T00:00:02Z',
          },
          {
            'role': 'user',
            'text': 'second prompt',
            'seq': 3,
            'createdAt': '2026-01-01T00:00:03Z',
          },
        ],
        'activeTurn': {
          // Legacy/lagging display-state payload has no stable seq/id yet and
          // happens to repeat the earlier assistant text. It must be inserted
          // as the active latest turn instead of reopening seq 2.
          'text': 'same answer',
          'status': 'running',
          'startedAt': '2026-01-01T00:00:04Z',
        },
      });

      final chat = state.toChatConversation(title: 'Running chat');

      expect(chat.busy, isTrue);
      expect(chat.messages, hasLength(4));
      expect(chat.messages[1].turnDone, isTrue);
      expect(chat.messages[1].seq, 2);
      expect(chat.messages.last.text, 'same answer');
      expect(chat.messages.last.turnDone, isFalse);
      expect(chat.activeAssistant, same(chat.messages.last));
    });

    test('chat summary satisfaction detects complete backend projection', () {
      final chat =
          ChatConversation(id: 'chat-complete', title: 'Complete chat');
      chat.messages.addAll([
        ChatMessage.user('Start long task'),
        ChatMessage.assistant('Done'),
      ]);

      final summary = ProjectChatHistoryItem(
        chatId: 'chat-complete',
        title: 'Complete chat',
        preview: 'Done',
        turnCount: 1,
        userCount: 1,
        assistantCount: 1,
        messageCount: 2,
        active: false,
        running: false,
        status: 'ready',
      );

      expect(chatConversationSatisfiesHistorySummary(chat, summary), isTrue);
    });
  });
}
