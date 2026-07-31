import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeTool _tool({
  String id = 'tool-1',
  String name = 'bash',
}) {
  return RuntimeTool(
    id: id,
    name: name,
    input: '{"command":"echo hi"}',
    output: 'hi',
    isError: false,
    running: false,
  );
}

void main() {
  // The animated "Thinking" indicator shown at the start of every streaming
  // assistant turn, before any reasoning/text/tool content has arrived.
  Finder thinkingIndicator() => find.text('Thinking');

  testWidgets(
      'a fresh streaming assistant turn shows the Thinking indicator before any content arrives',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(thinkingIndicator(), findsOneWidget);
  });

  testWidgets(
      'placeholder three-dot line does not also show bottom Thinking shimmer',
      (tester) async {
    final message = ChatMessage.assistant('Thinking...', turnDone: false);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(thinkingIndicator(), findsNothing);
    expect(
      find.bySemanticsLabel('Assistant is waiting to respond'),
      findsOneWidget,
    );
  });

  testWidgets(
      'conversation running dots are hidden when latest assistant shows inline placeholder dots',
      (tester) async {
    final messages = [
      ChatMessage.user('Hello'),
      ChatMessage.assistant('Thinking...', turnDone: false),
    ];

    await tester.pumpWidget(
      ConversationSurfaceTestHarness(
        messages: messages,
        running: true,
      ),
    );
    await tester.pump();

    expect(
      find.bySemanticsLabel('Assistant is waiting to respond'),
      findsOneWidget,
    );
    expect(
      find.bySemanticsLabel('Chat conversation is running'),
      findsNothing,
    );
  });

  testWidgets(
      'the standalone Thinking indicator is replaced once reasoning streams',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendReasoning('I should inspect the workspace first.');

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    // The reasoning block keeps a compact "Thinking" header while streaming,
    // but the empty-turn placeholder has been replaced by real content.
    expect(thinkingIndicator(), findsOneWidget);
    expect(find.byKey(const ValueKey('reasoning-block')), findsOneWidget);
    expect(
      find.textContaining('I should inspect the workspace first.',
          findRichText: true),
      findsWidgets,
    );
  });

  testWidgets('vLLM streaming reasoning shows only Thinking text, not a block',
      (tester) async {
    final message = ChatMessage.assistant(
      '',
      turnDone: false,
      conversationDisplayMode: ConversationDisplayMode.vllm,
    );
    message.appendReasoning('private chain of thought token stream');

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(thinkingIndicator(), findsOneWidget);
    expect(find.byKey(const ValueKey('reasoning-block')), findsNothing);
    expect(
      find.textContaining('private chain of thought', findRichText: true),
      findsNothing,
    );
  });

  testWidgets('vLLM completed reasoning stays redacted when tapped',
      (tester) async {
    final message = ChatMessage.assistant(
      'Final answer.',
      turnDone: true,
      conversationDisplayMode: ConversationDisplayMode.vllm,
    );
    message.appendReasoning('private completed reasoning tokens');

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    // vLLm reasoning blocks are skipped entirely — no block widget or
    // redacted content should appear.
    expect(find.byKey(const ValueKey('reasoning-block')), findsNothing);
    expect(
      find.textContaining('private completed reasoning', findRichText: true),
      findsNothing,
    );
  });

  testWidgets('the Thinking indicator disappears once assistant text streams',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('Here is the answer.');

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    // Streaming assistant text is intentionally hidden until the turn
    // completes, but the Thinking placeholder must no longer be shown once
    // content has started arriving.
    expect(thinkingIndicator(), findsNothing);
  });

  testWidgets('the Thinking indicator disappears once a tool call is underway',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.upsertTool(_tool());

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(thinkingIndicator(), findsNothing);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
  });

  testWidgets('a completed turn never shows the Thinking indicator',
      (tester) async {
    final message = ChatMessage.assistant('Final answer.', turnDone: true);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(thinkingIndicator(), findsNothing);
  });

  testWidgets('a completed thinking block renders rich markdown when expanded',
      (tester) async {
    final message = ChatMessage.assistant('Final answer.', turnDone: true);
    message.appendReasoning('''# Plan

- inspect **state**
- patch `widget`
''');

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.byKey(const ValueKey('reasoning-block')), findsOneWidget);
    expect(find.textContaining('Plan'), findsNothing);

    await tester.tap(find.byKey(const ValueKey('reasoning-block')));
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.textContaining('Plan', findRichText: true), findsOneWidget);
    expect(find.textContaining('inspect', findRichText: true), findsOneWidget);
    expect(find.textContaining('widget', findRichText: true), findsOneWidget);
  });

  testWidgets('hydrated vLLM thinking block renders plain markdown text',
      (tester) async {
    const reasoning = '''# Plan

- inspect **state**
- patch `widget`
''';
    final conversation = ProjectChatConversation.fromJson({
      'chatId': 'chat-vllm-thinking',
      'title': 'vLLM thinking',
      'modelRoute': {
        'providerId': 'vllm',
        'providerLabel': 'vLLM',
        'model': 'qwen3',
      },
      'messages': [
        {
          'role': 'assistant',
          'text': 'Final answer.',
          'conversationDisplayMode': 'vllm',
          'elements': [
            {'kind': 'reasoning', 'text': reasoning},
            {'kind': 'text', 'text': 'Final answer.'},
          ],
        },
      ],
    }).toChatConversation();
    final message = conversation.messages.single;

    expect(message.conversationDisplayMode, ConversationDisplayMode.codex);
    expect(message.renderReasoningTextAsRaw, isTrue);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.byKey(const ValueKey('reasoning-block')), findsOneWidget);
    expect(find.textContaining('Plan'), findsNothing);

    await tester.tap(find.byKey(const ValueKey('reasoning-block')));
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.text(reasoning.trim(), findRichText: true), findsOneWidget);
    expect(find.text('Plan'), findsNothing);
    expect(find.text('state'), findsNothing);
    expect(find.text('widget'), findsNothing);
  });
}
