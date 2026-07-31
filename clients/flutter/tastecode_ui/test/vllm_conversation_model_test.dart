import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('vLLM chat conversation model regressions', () {
    test('uses materialized tool cleanup path for vLLM display', () {
      final vllm = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      final lmStudio = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.lmstudio,
      );
      final codex = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.codex,
      );

      expect(vllm.usesMaterializedToolConversationDisplay, isTrue);
      expect(lmStudio.usesMaterializedToolConversationDisplay, isTrue);
      expect(codex.usesMaterializedToolConversationDisplay, isFalse);
    });

    test('splits current vLLM <thinking> tags into reasoning and answer', () {
      final message = ChatMessage.assistant(
        '<thinking>Need to inspect first.</thinking>Final answer.',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      final elements = message.displayElements;
      expect(
        elements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.reasoning,
          ConversationElementKind.text,
        ],
      );
      expect(elements[0].text, 'Need to inspect first.');
      expect(elements[1].text, 'Final answer.');
      expect(message.copyText, 'Final answer.');
    });

    test('splits close-only vLLM </think> template into reasoning and answer',
        () {
      final message = ChatMessage.assistant(
        'Need to inspect first.\n</think>\nFinal answer.',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      final elements = message.displayElements;
      expect(
        elements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.reasoning,
          ConversationElementKind.text,
        ],
      );
      expect(elements[0].text, 'Need to inspect first.');
      expect(elements[1].text, 'Final answer.');
      expect(message.copyText, 'Final answer.');
    });

    test(
        'splits close-only vLLM </thinking> template into reasoning and answer',
        () {
      final message = ChatMessage.assistant(
        'Need to inspect first.\n</thinking>\nFinal answer.',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      final elements = message.displayElements;
      expect(
        elements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.reasoning,
          ConversationElementKind.text,
        ],
      );
      expect(elements[0].text, 'Need to inspect first.');
      expect(elements[1].text, 'Final answer.');
      expect(message.copyText, 'Final answer.');
    });

    test('preserves reasoning, streamed text, tool, and final answer order',
        () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendReasoning('Need to inspect workspace.');
      message.appendText('I will inspect first.');
      message.upsertTool(RuntimeTool(
        id: 'call-1',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/workspace',
        isError: false,
        running: false,
      ));
      message.appendText('The workspace is /workspace.');
      message.markTurnDone();

      expect(
        message.displayElements.map((e) => e.kind),
        containsAllInOrder([
          ConversationElementKind.reasoning,
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ]),
      );
      expect(message.displayElements[0].text, 'Need to inspect workspace.');
      expect(message.displayElements[1].text, 'I will inspect first.');
      expect(message.displayElements[2].tool?.name, 'bash');
      expect(message.displayElements[3].text, 'The workspace is /workspace.');
      expect(message.turnDone, isTrue);
      expect(message.tools.values.single.running, isFalse);
    });

    test('keeps late vLLM reasoning in stream chronology', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      // The active conversation path can force-flush pending text before
      // applying a later reasoning event. vLLM reasoning must remain at its
      // actual arrival position instead of being hoisted above the earlier
      // assistant answer, otherwise alternating thinking/text/tool groups appear
      // different from the line above and no longer read chronologically.
      message.appendText('Here is the answer.');
      message.appendReasoning('I should explain how I got there.');

      expect(
        message.displayElements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.reasoning,
        ],
      );
      expect(message.displayElements[0].text, 'Here is the answer.');
      expect(
          message.displayElements[1].text, 'I should explain how I got there.');
    });

    test('preserves alternating vLLM thinking text and inline tool chronology',
        () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendReasoning('Think before first call.');
      message.appendText('I will inspect.');
      message.upsertTool(RuntimeTool(
        id: '',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));
      message.appendReasoning('Think before second call.');
      message.appendText('Now list files.');
      message.upsertTool(RuntimeTool(
        id: '',
        name: 'bash',
        input: '{"command":"ls"}',
        output: 'README.md\nlib',
        isError: false,
        running: false,
      ));

      final elements = message.displayElements;
      expect(
        elements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.reasoning,
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.reasoning,
          ConversationElementKind.text,
          ConversationElementKind.tool,
        ],
      );
      expect(elements[0].text, 'Think before first call.');
      expect(elements[1].text, 'I will inspect.');
      expect(elements[2].tool?.input, '{"command":"pwd"}');
      expect(elements[3].text, 'Think before second call.');
      expect(elements[4].text, 'Now list files.');
      expect(elements[5].tool?.input, '{"command":"ls"}');
    });

    test('updates a streamed name-keyed tool in place when vLLM later sends id',
        () {
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.upsertTool(RuntimeTool(
        id: '',
        name: 'bash',
        input: '{"command":',
        output: '',
        isError: false,
        running: true,
      ));
      message.upsertTool(RuntimeTool(
        id: 'call-1',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));

      final toolElements = message.displayElements
          .where((e) => e.kind == ConversationElementKind.tool)
          .toList();
      expect(toolElements, hasLength(1));
      expect(toolElements.single.tool?.id, 'call-1');
      expect(toolElements.single.tool?.input, contains('pwd'));
      expect(toolElements.single.tool?.output, '/repo');
      expect(message.tools, isNot(contains('bash')));
      expect(message.tools, contains('call-1'));
    });

    test('merges same-input tool call when vLLM changes the id', () {
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.upsertTool(RuntimeTool(
        id: 'call_b3f5b23607326d11',
        name: 'bash',
        input: '{"command":"git status --short"}',
        output: '',
        isError: false,
        running: true,
      ));
      message.upsertTool(RuntimeTool(
        id: 'chatcmpl-tool-a79402277007788a',
        name: 'bash',
        input: '{ "command" : "git status --short" }',
        output: '{"stdout":"","stderr":""}',
        isError: false,
        running: false,
      ));

      final toolElements = message.displayElements
          .where((e) => e.kind == ConversationElementKind.tool)
          .toList();
      expect(toolElements, hasLength(1));
      expect(toolElements.single.tool?.id, 'call_b3f5b23607326d11');
      expect(toolElements.single.tool?.output, '{"stdout":"","stderr":""}');
      expect(message.tools, hasLength(1));
      expect(message.tools, contains('call_b3f5b23607326d11'));
      expect(message.tools, isNot(contains('chatcmpl-tool-a79402277007788a')));
    });

    test('appends later same-input tool call after completed prior call', () {
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText('First check.');
      message.upsertTool(RuntimeTool(
        id: 'call_1',
        name: 'bash',
        input: '{"command":"git status --short"}',
        output: '{"stdout":"","stderr":""}',
        isError: false,
        running: false,
      ));
      message.appendText('Checking again.');
      message.upsertTool(RuntimeTool(
        id: 'call_2',
        name: 'bash',
        input: '{ "command" : "git status --short" }',
        output: '',
        isError: false,
        running: true,
      ));

      expect(
        message.displayElements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
          ConversationElementKind.tool,
        ],
      );
      expect(message.displayElements[1].tool?.id, 'call_1');
      expect(message.displayElements[3].tool?.id, 'call_2');
      expect(message.tools, hasLength(2));
    });

    test('appends reused id tool call after new sub-turn content', () {
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText('First lookup.');
      message.upsertTool(RuntimeTool(
        id: 'call_reused',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));
      message.appendReasoning('Need another command in the next loop.');
      message.appendText('Now list files.');
      message.upsertTool(RuntimeTool(
        id: 'call_reused',
        name: 'bash',
        input: '{"command":"ls"}',
        output: 'README.md\nlib',
        isError: false,
        running: false,
      ));

      final elements = message.displayElements;
      expect(
        elements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.reasoning,
          ConversationElementKind.text,
          ConversationElementKind.tool,
        ],
      );
      expect(elements[1].tool?.input, '{"command":"pwd"}');
      expect(elements[4].tool?.input, '{"command":"ls"}');
      expect(message.tools, hasLength(2));
    });

    test(
        'keeps two in-flight same-name same-input tool calls as distinct elements',
        () {
      // Regression: when the model invokes the same tool twice with identical
      // input during a single turn (e.g. Bash "ls" then reasoning then Bash
      // "ls" again), both calls must render as separate tool groups. Previously
      // the second fresh start collided on the name key with the still-running
      // first call and overwrote its element, collapsing both into one group.
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.upsertTool(RuntimeTool(
        id: '',
        name: 'bash',
        input: '{"command":"ls"}',
        output: '',
        isError: false,
        running: true,
      ));
      message.appendReasoning('Reviewing the first listing before re-running.');
      message.upsertTool(RuntimeTool(
        id: '',
        name: 'bash',
        input: '{"command":"ls"}',
        output: '',
        isError: false,
        running: true,
      ));

      final toolElements = message.displayElements
          .where((e) => e.kind == ConversationElementKind.tool)
          .toList();
      expect(toolElements, hasLength(2));
      expect(message.tools, hasLength(2));
      // Both invocations survive as their own elements, with the reasoning
      // block sitting between them in arrival order.
      expect(
        message.displayElements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.tool,
          ConversationElementKind.reasoning,
          ConversationElementKind.tool,
        ],
      );
    });

    test('appends id-backed tool after completed name-keyed prior call', () {
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.upsertTool(RuntimeTool(
        id: '',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: 'first',
        isError: false,
        running: false,
      ));
      message.appendText('Need another read.');
      message.upsertTool(RuntimeTool(
        id: 'call_2',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: '',
        isError: false,
        running: true,
      ));

      expect(
        message.displayElements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.tool,
          ConversationElementKind.text,
          ConversationElementKind.tool,
        ],
      );
      expect(message.displayElements.first.tool?.id, isEmpty);
      expect(message.displayElements.last.tool?.id, 'call_2');
      expect(message.tools, hasLength(2));
    });

    test('appends later completed anonymous same-name vLLM tool calls', () {
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText('First I will inspect.');
      message.upsertTool(RuntimeTool(
        id: '',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));
      message.appendText('Now I will inspect files.');
      message.upsertTool(RuntimeTool(
        id: '',
        name: 'bash',
        input: '{"command":"ls"}',
        output: 'README.md\nlib',
        isError: false,
        running: false,
      ));

      final elements = message.displayElements;
      expect(
        elements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
          ConversationElementKind.tool,
        ],
      );
      final toolElements = elements
          .where((e) => e.kind == ConversationElementKind.tool)
          .toList();
      expect(toolElements, hasLength(2));
      expect(toolElements.first.tool?.input, '{"command":"pwd"}');
      expect(toolElements.first.tool?.output, '/repo');
      expect(toolElements.last.tool?.input, '{"command":"ls"}');
      expect(toolElements.last.tool?.output, 'README.md\nlib');
      expect(message.tools, hasLength(2));
    });

    test('splits inline vLLM XML tool calls into separate display tools', () {
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText('''I will inspect.
<tool_call>
<function=read_file>
<parameter=path>README.md</parameter>
</function>
</tool_call>
Then search.
<tool_call>
<function=grep_search>
<parameter=pattern>TODO</parameter>
<parameter=path>lib</parameter>
</function>
</tool_call>
Done.''');

      final elements = message.displayElements;
      expect(
        elements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ],
      );
      expect(elements[0].text, 'I will inspect.');
      expect(elements[1].tool?.name, 'read_file');
      expect(elements[1].tool?.input, '{"path":"README.md"}');
      expect(elements[2].text, 'Then search.');
      expect(elements[3].tool?.name, 'grep_search');
      expect(elements[3].tool?.input, '{"pattern":"TODO","path":"lib"}');
      expect(elements[4].text, 'Done.');
    });

    test('splits inline vLLM JSON tool call list into separate display tools',
        () {
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText(
        'Before <tool_calls>[{"name":"read_file","arguments":{"path":"README.md"}},{"function":{"name":"bash","arguments":"{\\"command\\":\\"pwd\\"}"}}]</tool_calls> after',
      );

      final elements = message.displayElements;
      expect(
        elements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ],
      );
      expect(elements[0].text, 'Before ');
      expect(elements[1].tool?.name, 'read_file');
      expect(elements[1].tool?.input, '{"path":"README.md"}');
      expect(elements[2].tool?.name, 'bash');
      expect(elements[2].tool?.input, '{"command":"pwd"}');
      expect(elements[3].text, 'after');
    });

    test('hides empty vLLM tool placeholder until input arrives', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText('I will inspect.');
      message.upsertTool(RuntimeTool(
        id: 'call_1',
        name: 'read_file',
        input: '',
        output: '',
        isError: false,
        running: true,
      ));
      message.appendText('Then summarize.');

      expect(
        message.displayElements.map((e) => e.kind).toList(),
        [ConversationElementKind.text],
      );
      expect(message.displayElements.single.text,
          'I will inspect.Then summarize.');

      message.upsertTool(RuntimeTool(
        id: 'call_1',
        name: 'read_file',
        input: '{"path":"README.md"}',
        output: '',
        isError: false,
        running: true,
      ));

      expect(
        message.displayElements.map((e) => e.kind).toList(),
        [
          ConversationElementKind.text,
          ConversationElementKind.tool,
          ConversationElementKind.text,
        ],
      );
      expect(message.displayElements[0].text, 'I will inspect.');
      expect(message.displayElements[1].tool?.input, '{"path":"README.md"}');
      expect(message.displayElements[2].text, 'Then summarize.');
    });

    test(
        'does not duplicate explicit reasoning when text also contains think XML',
        () {
      final message = ChatMessage.assistant(
        '<think>Plan carefully.</think>Final answer.',
        conversationDisplayMode: ConversationDisplayMode.vllm,
        reasoningText: 'Plan carefully.',
      );

      final reasoning = message.displayElements
          .where((e) => e.kind == ConversationElementKind.reasoning)
          .map((e) => e.text)
          .toList();
      final text = message.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join('\n');

      expect(reasoning, ['Plan carefully.']);
      expect(text, 'Final answer.');
      expect(message.displayElements.map((e) => e.text).join('\n'),
          isNot(contains('<think>')));
    });

    test(
        'does not duplicate streamed reasoning when later text repeats it in think XML',
        () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendReasoning('Plan carefully.');
      message.appendText('<think>Plan carefully.</think>Final answer.');

      expect(
        message.displayElements.map((e) => e.kind).toList(),
        [ConversationElementKind.reasoning, ConversationElementKind.text],
      );
      expect(message.displayElements[0].text, 'Plan carefully.');
      expect(message.displayElements[1].text, 'Final answer.');
      expect(
        message.displayElements.map((e) => e.text).join('\n'),
        isNot(contains('<think>')),
      );
    });

    test('copy text excludes vLLM reasoning, tool XML, and tool cards', () {
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      message.appendText(
        '<think>hidden plan</think>Visible answer. '
        '<tool_call><function=bash><parameter=command>pwd</parameter></function></tool_call>',
      );
      message.upsertTool(RuntimeTool(
        id: 'call-1',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));

      expect(message.copyText, 'Visible answer.');
      expect(message.copyText, isNot(contains('hidden plan')));
      expect(message.copyText, isNot(contains('tool_call')));
      expect(message.copyText, isNot(contains('/repo')));
    });

    test('final output suffix insertion only inserts missing post-stream text',
        () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      message.appendText('I will inspect first.');
      message.upsertTool(RuntimeTool(
        id: 'call-1',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));

      final suffix = finalAssistantOutputToInsert(
        message,
        'I will inspect first.\nFinal answer after tool.',
      );

      expect(suffix, 'Final answer after tool.');
    });

    test('final output insertion ignores duplicate vLLM visible text', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      message.appendText('Final answer.');

      final suffix = finalAssistantOutputToInsert(
        message,
        '<think>plan</think>Final answer. '
        '<function=bash><parameter=command>pwd</parameter></function>',
      );

      expect(suffix, isEmpty);
    });

    test(
        'final output insertion ignores full vLLM transcript already streamed around tool',
        () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      message.appendText('I will inspect first.');
      message.upsertTool(RuntimeTool(
        id: 'call-1',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));
      message.appendText('Final answer after tool.');

      final suffix = finalAssistantOutputToInsert(
        message,
        '<think>plan</think>I will inspect first.\n'
        '<function=bash><parameter=command>pwd</parameter></function>\n'
        'Final answer after tool.',
      );

      expect(suffix, isEmpty);
    });

    test('final output insertion appends only missing vLLM visible suffix', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      message.appendText('<think>plan</think>I will inspect first.');

      final suffix = finalAssistantOutputToInsert(
        message,
        '<think>plan</think>I will inspect first. '
        '<function=bash><parameter=command>pwd</parameter></function>'
        'Final answer after tool.',
      );

      expect(suffix, 'Final answer after tool.');
    });

    test('conversation summary for vLLM strips raw XML from preview', () {
      final chat = ChatConversation(
        id: 'chat-vllm',
        title: 'Inspect repo',
        modelRoute: const ChatModelRoute(
          providerId: 'vllm',
          providerLabel: 'vLLM',
          model: 'qwen-local',
          baseUrl: 'http://127.0.0.1:8000/v1',
          toolCallParser: 'qwen3xml',
        ),
      );
      chat.messages.add(ChatMessage.user('Inspect repo'));
      final assistant = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      assistant.appendText(
        '<think>plan</think>Done. '
        '<function=bash><parameter=command>pwd</parameter></function>',
      );
      chat.messages.add(assistant);

      final summary = ConversationSummary.fromChat(chat, active: true);

      expect(summary.preview, contains('Done.'));
      expect(summary.preview, isNot(contains('<think>')));
      expect(summary.preview, isNot(contains('function=bash')));
      expect(summary.modelRoute.providerId, 'vllm');
      expect(summary.modelRoute.toolCallParser, 'qwen3xml');
    });

    test('deduplicates identical text split by think tags within same text run',
        () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      // Single text append with identical text on both sides of a <think> block
      message.appendText('Hello<think>Let me think</think>Hello');

      final texts = message.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .toList();

      // 'Hello' should only appear once
      expect(texts, ['Hello']);
    });

    test('deduplicates adjacent repeated vLLM assistant sentence', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText(
        'Let me search for how assistant messages are displayed in the chat UI. '
        'Let me search for how assistant messages are displayed in the chat UI.',
      );

      final texts = message.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .toList();

      expect(texts, [
        'Let me search for how assistant messages are displayed in the chat UI.',
      ]);
      expect(message.copyText,
          'Let me search for how assistant messages are displayed in the chat UI.');
    });

    test('deduplicates repeated vLLM assistant text block', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText(
        'Good, I updated `_ArtifactLinkChip`. '
        'Now let me update `_InlineArtifactFileLink` to include a file icon. '
        'Good, I updated `_ArtifactLinkChip`. '
        'Now let me update `_InlineArtifactFileLink` to include a file icon.',
      );

      final text = message.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join('');

      expect(
        text,
        'Good, I updated `_ArtifactLinkChip`. '
        'Now let me update `_InlineArtifactFileLink` to include a file icon.',
      );
    });

    test('deduplicates repeated vLLM assistant colon preamble', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText(
        'Now let me update `_ToolDiffFilePreview` in `conversation_tool_details.dart`: '
        'Now let me update `_ToolDiffFilePreview` in `conversation_tool_details.dart`:',
      );

      final text = message.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join('');

      expect(
        text,
        'Now let me update `_ToolDiffFilePreview` in `conversation_tool_details.dart`:',
      );
    });

    test('preserves suffix from longer cumulative text segment', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText('Let me');
      message.appendReasoning('checking context');
      message.appendText('Let me search now.');

      final text = message.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join('');

      expect(text, 'Let me search now.');
      expect(message.copyText, contains('Let me search now.'));
    });

    test('vLLM route metadata round trips through JSON aliases', () {
      final route = ChatModelRoute.fromJson({
        'provider_id': 'vllm',
        'provider_name': 'vLLM Local',
        'model': 'qwen-local',
        'base_url': 'http://127.0.0.1:8000/v1',
        'tool_call_parser': 'qwen3xml',
      });

      expect(route.providerId, 'vllm');
      expect(route.providerLabel, 'vLLM Local');
      expect(route.baseUrl, 'http://127.0.0.1:8000/v1');
      expect(route.toolCallParser, 'qwen3xml');
      expect(route.toJson(), containsPair('toolCallParser', 'qwen3xml'));
      expect(route.displayLabel, 'vLLM Local • qwen-local');
    });

    // New tests for the flushTextRun dedup gap
    test(
        'deduplicates reasoning from think text against explicit reasoning before it',
        () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendReasoning('Need to inspect workspace.');
      message.appendText(
        '<think>Need to inspect workspace.</think>I will inspect first.',
      );

      final reasoning = message.displayElements
          .where((e) => e.kind == ConversationElementKind.reasoning)
          .toList();
      final text = message.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join('\n');

      expect(reasoning, hasLength(1));
      expect(reasoning.single.text, 'Need to inspect workspace.');
      expect(text, 'I will inspect first.');
    });

    test(
        'deduplicates reasoning from think text when explicit reasoning follows it',
        () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText(
        '<think>Need to inspect workspace.</think>I will inspect first.',
      );
      message.appendReasoning('Need to inspect workspace.');

      final reasoning = message.displayElements
          .where((e) => e.kind == ConversationElementKind.reasoning)
          .toList();
      final text = message.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join('\n');

      expect(reasoning, hasLength(1));
      expect(reasoning.single.text, 'Need to inspect workspace.');
      expect(text, 'I will inspect first.');
    });

    test('deduplicates text from think-parsed text run against prior text', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText('Hello');
      message.upsertTool(RuntimeTool(
        id: 'call-1',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));
      message.appendText('<think>checked</think>Hello');

      final elements = message.displayElements;
      final kinds = elements.map((e) => e.kind).toList();
      final toolIdx = kinds.indexOf(ConversationElementKind.tool);

      final postTool = elements.sublist(toolIdx + 1);
      final postTexts = postTool
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .toList();
      expect(postTexts, ['Hello']);
    });

    test('text after tool with think tags displays correctly', () {
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      message.appendText('Hello');
      message.upsertTool(RuntimeTool(
        id: 'call-1',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));
      message.appendText('<think>checked</think>World');

      final elements = message.displayElements;

      final kinds = elements.map((e) => e.kind).toList();
      final toolIdx = kinds.indexOf(ConversationElementKind.tool);
      expect(toolIdx, greaterThanOrEqualTo(0));

      final postTool = elements.sublist(toolIdx + 1);
      final postKinds = postTool.map((e) => e.kind).toList();
      expect(
        postKinds,
        containsAllInOrder([
          ConversationElementKind.reasoning,
          ConversationElementKind.text,
        ]),
      );
      expect(postTool.first.text, 'checked');
      expect(postTool.last.text, 'World');
    });

    test('uses vLLM conversation display mode from model route for history',
        () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-vllm-history',
        'providerId': 'vllm',
        'providerLabel': 'Local vLLM',
        'model': 'qwen3',
        'messages': [
          {
            'role': 'assistant',
            'text': 'hello from vllm',
            'createdAt': '2026-07-18T12:00:01Z',
          },
        ],
      });

      final conversation = state.toChatConversation();

      expect(conversation.modelRoute.isVllmProviderRoute, isTrue);
      expect(conversation.messages.single.conversationDisplayMode,
          ConversationDisplayMode.vllm);
    });

    test('uses vLLM conversation display mode from model route for active turn',
        () {
      final state = ChatDisplayState.fromJson({
        'chatId': 'chat-vllm-active',
        'running': true,
        'providerId': 'vllm',
        'providerLabel': 'Local vLLM',
        'model': 'qwen3',
        'activeTurn': {
          'text': 'streaming from vllm',
          'activity': 'streaming',
          'closed': false,
        },
      });

      final conversation = state.toChatConversation();

      expect(conversation.activeAssistant, isNotNull);
      expect(conversation.activeAssistant?.conversationDisplayMode,
          ConversationDisplayMode.vllm);
      expect(conversation.messages.single.conversationDisplayMode,
          ConversationDisplayMode.vllm);
    });

    test(
        'vLLM extracted_xml id reuse across iterations does not leave tool running',
        () {
      // Regression: vLLM/Qwen3XML emits tool calls with synthetic ids like
      // "extracted_xml_0". The id index resets per assistant message, so a
      // later iteration reuses "extracted_xml_0" for a different invocation.
      // The stream sends: placeholder(running:true) -> result(running:false)
      // for iteration 1, then placeholder(running:true) -> result(running:false)
      // for iteration 2, all keyed by "extracted_xml_0". After the turn ends,
      // no tool should remain in the running state.
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );

      // Iteration 1: placeholder then result, both id "extracted_xml_0".
      message.upsertTool(RuntimeTool(
        id: 'extracted_xml_0',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '',
        isError: false,
        running: true,
      ));
      message.upsertTool(RuntimeTool(
        id: 'extracted_xml_0',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '/repo',
        isError: false,
        running: false,
      ));
      // Iteration 2: same id reused for a different invocation.
      message.upsertTool(RuntimeTool(
        id: 'extracted_xml_0',
        name: 'bash',
        input: '{"command":"ls"}',
        output: '',
        isError: false,
        running: true,
      ));
      message.upsertTool(RuntimeTool(
        id: 'extracted_xml_0',
        name: 'bash',
        input: '{"command":"ls"}',
        output: 'README.md',
        isError: false,
        running: false,
      ));
      message.markTurnDone();

      final running = message.tools.values.where((t) => t.running).toList();
      expect(
        running,
        isEmpty,
        reason: 'No tool should remain running after markTurnDone',
      );
    });

    test('loaded completed vLLM history retires persisted running tool rows',
        () {
      final conversation = ProjectChatConversation.fromJson({
        'chatId': 'chat-vllm-history-running-tool',
        'providerId': 'vllm',
        'providerLabel': 'Local vLLM',
        'model': 'qwen3',
        'messages': [
          {
            'role': 'assistant',
            'text': 'Done.',
            'conversationDisplayMode': 'vllm',
            'tools': [
              {
                'id': 'extracted_xml_0',
                'name': 'bash',
                'input': '{"command":"pwd"}',
                'output': '',
                'running': true,
              },
            ],
          },
        ],
      }).toChatConversation();

      final assistant = conversation.messages.single;
      expect(assistant.turnDone, isTrue);
      expect(assistant.conversationDisplayMode, ConversationDisplayMode.vllm);
      expect(assistant.tools.values.single.running, isFalse);
      expect(assistant.displayElements.single.tool?.running, isFalse);
    });

    test(
        'markTurnDone retires a running tool placeholder that has no matching result',
        () {
      // Regression for the vLLM "tool call stuck running" bug. When the
      // backend dedupes a tool use after its running placeholder was already
      // streamed (same name + canonical input), or when a slow/proxied
      // transport holds the connection open after the terminal frame, the
      // per-tool result event may never arrive to retire the placeholder. The
      // materialized-view retirement path relies on markTurnDone /
      // finishRunningTools to clear the spinner in that case. This test pins
      // that invariant: a running placeholder with no result must be retired
      // by markTurnDone.
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      message.upsertTool(RuntimeTool(
        id: 'extracted_xml_0',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '',
        isError: false,
        running: true,
      ));
      // No result event retires the placeholder; only markTurnDone runs.
      message.markTurnDone();

      final running = message.tools.values.where((t) => t.running).toList();
      expect(
        running,
        isEmpty,
        reason:
            'A running placeholder with no result must be retired by markTurnDone',
      );
      expect(message.turnDone, isTrue);
    });

    test(
        'preserves reasoning after materialized view replaces think-tagged text',
        () {
      // Reproduces the "thinking clears, no output" bug: a vLLM turn streams
      // reasoning (captured via appendReasoning) and text containing
      // <think>...</think> followed by the answer. When the turn completes, a
      // materialized assistant view delivers only the clean answer text —
      // replacing the streamed text strips the <think> tags. The reasoning
      // must remain visible via the captured reasoning buffer (displayElements
      // should still surface the reasoning segment), not silently disappear.
      final message = ChatMessage.assistant(
        '',
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      message.appendReasoning('I should inspect the file first.');
      message.appendText(
        '<think>I should inspect the file first.</think>The answer is 42.',
      );
      // Sanity: while the think tags are present, reasoning is derived from text.
      expect(
        message.displayElements
            .where((e) => e.kind == ConversationElementKind.reasoning),
        isNotEmpty,
      );

      // Simulate the materialized-view replacement: clean answer, no <think>.
      message.replaceText('The answer is 42.');
      expect(message.text, 'The answer is 42.');
      expect(message.text, isNot(contains('<think>')));

      // The captured reasoning buffer must keep the reasoning block renderable.
      expect(message.hasNonWhitespaceReasoning, isTrue);
      final reasoningAfter = message.displayElements
          .where((e) => e.kind == ConversationElementKind.reasoning)
          .map((e) => e.text)
          .toList();
      expect(reasoningAfter, contains('I should inspect the file first.'));
      final textAfter = message.displayElements
          .where((e) => e.kind == ConversationElementKind.text)
          .map((e) => e.text)
          .join('\n');
      expect(textAfter, 'The answer is 42.');
    });

    test(
        'finishRunningTools finalizes spinners without dropping the activity transcript',
        () {
      // Reproduces the contract the materialized-view path relies on while a
      // vLLM turn is still busy: finalizing tool spinners must NOT collapse the
      // streamed activity transcript. Before the fix, the view path called
      // markTurnDone() while chat.busy, which set turnDone=true and tripped the
      // clearOldActivityForFinalOutput UI gate — hiding tool calls/results and
      // paged activity as soon as a per-completion finish_reason arrived, even
      // though the agent loop was still running.
      final message = ChatMessage.assistant(
        '',
        turnDone: false,
        conversationDisplayMode: ConversationDisplayMode.vllm,
      );
      final tool = RuntimeTool(
        id: 'call-1',
        name: 'bash',
        input: '{"command":"pwd"}',
        output: '',
        isError: false,
        running: true,
      );
      message.tools[tool.key] = tool;
      message.elements.add(ConversationElement.tool(tool));

      // Finalize spinners the way the busy materialized-view branch does — but
      // without marking the turn done.
      message.finishRunningTools();

      // Spinners are finalized...
      expect(message.tools.values.every((t) => !t.running), isTrue);
      expect(
        message.displayElements
            .where((e) => e.kind == ConversationElementKind.tool)
            .every((e) => !(e.tool?.running ?? false)),
        isTrue,
      );
      // ...but the turn is NOT done, so the activity transcript survives and the
      // UI compaction gate (which requires turnDone) cannot hide it.
      expect(message.turnDone, isFalse);
      final toolElements = message.displayElements
          .where((e) => e.kind == ConversationElementKind.tool)
          .toList();
      expect(toolElements, hasLength(1),
          reason: 'activity transcript must remain visible while turn is busy');
      expect(message.pagedActivity, isNull);
    });
  });
}
