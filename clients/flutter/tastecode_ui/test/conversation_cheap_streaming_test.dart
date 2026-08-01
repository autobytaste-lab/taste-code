import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('deferred latest assistant rendering uses cheap plain text',
      (tester) async {
    const text = '## Streaming Heading\n\n- first item\n- second item';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: false,
        deferRichContent: true,
      ),
    );
    await tester.pump();

    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsOneWidget);
    expect(find.text(text), findsOneWidget);
    expect(find.text('Streaming Heading'), findsNothing);
    expect(find.text('first item'), findsNothing);
  });

  testWidgets('streaming conversation chat renders full assistant text',
      (tester) async {
    const fullText =
        'Streaming assistant response that must remain fully visible in the '
        'conversation chat instead of being shortened to a sidebar preview. '
        'This trailing sentence would be missing from a summarized message.';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(fullText)],
        assistantText: fullText,
        selectableText: false,
      ),
    );
    await tester.pump();

    expect(find.text(fullText), findsOneWidget);
    expect(find.text(previewText(fullText, max: 140)), findsNothing);
    expect(
      find.textContaining('This trailing sentence would be missing'),
      findsOneWidget,
    );
  });

  testWidgets('large completed assistant markdown renders as rich markdown',
      (tester) async {
    final largeMarkdown = '# Rich Assistant Markdown Heading\n\n'
        '${'Long markdown body line with **bold** content. ' * 1200}\n\n'
        '- final rich markdown bullet';
    expect(largeMarkdown.length, greaterThan(kChatRichMarkdownMaxChars));

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(largeMarkdown)],
        assistantText: largeMarkdown,
        selectableText: true,
      ),
    );
    await tester.pump();

    expect(
      find.byKey(const ValueKey('large-completed-assistant-plain-text')),
      findsNothing,
    );
    expect(find.text('Rich Assistant Markdown Heading'), findsOneWidget);
    expect(find.text('final rich markdown bullet'), findsOneWidget);
  });

  testWidgets(
      'streaming assistant shows incomplete text without waiting for punctuation',
      (tester) async {
    const text =
        'Streaming assistant response is still being generated and has no final punctuation yet';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: false,
      ),
    );
    await tester.pump();

    expect(find.text(text), findsOneWidget);
    expect(find.text('Thinking'), findsNothing);
  });

  testWidgets(
      'streaming assistant renders multi-paragraph plain text as one full block',
      (tester) async {
    const text = 'First streaming paragraph remains visible.\n\n'
        'Second streaming paragraph remains visible in the same assistant output.';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: false,
      ),
    );
    await tester.pump();

    expect(find.textContaining('First streaming paragraph remains visible.'),
        findsOneWidget);
    expect(
      find.textContaining(
          'Second streaming paragraph remains visible in the same assistant output.'),
      findsOneWidget,
    );
  });

  testWidgets('streaming tool activity splits assistant text by turn phase',
      (tester) async {
    const first = 'I will inspect the workspace. ';
    const second = 'The issue is in the conversation renderer.';
    final tool = RuntimeTool(
      id: 'tool-1',
      name: 'bash',
      input: '{"command":"rg conversation"}',
      output: '',
      isError: false,
      running: true,
    );

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [
          ConversationElement.text(first),
          ConversationElement.tool(tool),
          ConversationElement.text(second),
        ],
        assistantText: '$first$second',
        selectableText: false,
      ),
    );
    await tester.pump();

    final firstAssistantText =
        find.textContaining('I will inspect the workspace.');
    final secondAssistantText = find.textContaining(second);
    final activity = find.byKey(const ValueKey('turn-activity-summary'));

    expect(find.text('$first$second'), findsNothing);
    expect(firstAssistantText, findsOneWidget);
    expect(secondAssistantText, findsOneWidget);
    expect(activity, findsOneWidget);
    expect(
      tester.getTopLeft(firstAssistantText).dy,
      lessThan(tester.getTopLeft(activity).dy),
    );
    expect(
      tester.getTopLeft(activity).dy,
      lessThan(tester.getTopLeft(secondAssistantText).dy),
    );
  });

  testWidgets('consecutive Codex tool calls group into one chip line',
      (tester) async {
    final firstTool = RuntimeTool(
      id: 'tool-read',
      name: 'read_file',
      input: '{"path":"README.md"}',
      output: '{"content":"hello"}',
      isError: false,
      running: false,
    );
    final secondTool = RuntimeTool(
      id: 'tool-search',
      name: 'grep_search',
      input: '{"pattern":"TurnActivitySummary"}',
      output: '{"numMatches":1,"numFiles":1}',
      isError: false,
      running: false,
    );

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [
          ConversationElement.tool(firstTool),
          ConversationElement.tool(secondTool),
        ],
        selectableText: true,
      ),
    );
    await tester.pump();

    // Consecutive tools collapse into a single grouped chip line.
    expect(
      find.byKey(const ValueKey('turn-activity-summary')),
      findsOneWidget,
    );
    expect(find.byKey(const ValueKey('turn-activity-chips')), findsOneWidget);
    expect(find.textContaining('2 tools'), findsOneWidget);
  });

  testWidgets('tool call after reasoning starts below the reasoning block',
      (tester) async {
    final tool = RuntimeTool(
      id: 'tool-after-reasoning',
      name: 'grep_search',
      input: '{"pattern":"conversation"}',
      output: '{"numMatches":1,"numFiles":1}',
      isError: false,
      running: false,
    );

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [
          ConversationElement.reasoning('I finished deciding what to inspect.'),
          ConversationElement.tool(tool),
        ],
        selectableText: true,
        renderReasoningBlocks: true,
      ),
    );
    await tester.pump();

    final reasoningRect =
        tester.getRect(find.byKey(const ValueKey('reasoning-block')));
    final toolRect =
        tester.getRect(find.byKey(const ValueKey('turn-activity-summary')));

    expect(toolRect.top, greaterThanOrEqualTo(reasoningRect.bottom + 6));
  });

  // Regression: a tool group buffered before a newer reasoning block must stay
  // below the thinking block that preceded it, not jump under the newer one.
  testWidgets(
      'tool group before a new reasoning block stays below its thinking block',
      (tester) async {
    final firstTool = RuntimeTool(
      id: 'tool-before-second-reasoning',
      name: 'grep_search',
      input: '{"pattern":"ordering"}',
      output: '{"numMatches":1,"numFiles":1}',
      isError: false,
      running: false,
    );

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [
          ConversationElement.reasoning('First I will plan my approach.'),
          ConversationElement.tool(firstTool),
          ConversationElement.reasoning('Now I have the results to review.'),
        ],
        selectableText: true,
        renderReasoningBlocks: true,
      ),
    );
    await tester.pump();

    // Both reasoning blocks share ValueKey('reasoning-block'); collect them in
    // layout order (top-to-bottom) so we can compare positions to the tool chip.
    final reasoningRects = tester
        .widgetList<Widget>(find.byKey(const ValueKey('reasoning-block')))
        .map((w) => tester
            .getRect(find.byWidgetPredicate((other) => identical(other, w))))
        .toList()
      ..sort((a, b) => a.top.compareTo(b.top));
    expect(reasoningRects.length, 2);
    final firstReasoningRect = reasoningRects[0];
    final secondReasoningRect = reasoningRects[1];

    final toolRect =
        tester.getRect(find.byKey(const ValueKey('turn-activity-summary')));

    // The tool group must sit between the two reasoning blocks: below the
    // first, above the second.
    expect(toolRect.top, greaterThanOrEqualTo(firstReasoningRect.bottom + 6));
    expect(toolRect.bottom, lessThanOrEqualTo(secondReasoningRect.top - 6));
  });

  testWidgets(
      'streaming assistant line before tool call remains visible when incomplete',
      (tester) async {
    const text = 'I will inspect the workspace';
    final tool = RuntimeTool(
      id: 'tool-incomplete',
      name: 'bash',
      input: '{"command":"pwd"}',
      output: '',
      isError: false,
      running: true,
    );

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [
          ConversationElement.text(text),
          ConversationElement.tool(tool),
        ],
        assistantText: text,
        selectableText: false,
      ),
    );
    await tester.pump();

    final assistantLine = find.text(text);
    final activity = find.byKey(const ValueKey('turn-activity-summary'));

    expect(assistantLine, findsOneWidget);
    expect(activity, findsOneWidget);
    expect(find.text('Thinking'), findsNothing);
    expect(
      tester.getTopLeft(assistantLine).dy,
      lessThan(tester.getTopLeft(activity).dy),
    );
  });

  testWidgets('streaming assistant keeps period-only sentence inline',
      (tester) async {
    const expected = 'Fixed an error.';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [
          ConversationElement.text('Fixed an error'),
          ConversationElement.text('.'),
        ],
        assistantText: expected,
        selectableText: false,
      ),
    );
    await tester.pump();

    expect(find.text(expected), findsOneWidget);
    expect(find.text('Fixed an error\n.'), findsNothing);
    expect(find.text('.'), findsNothing);
  });

  testWidgets('completed assistant rendering upgrades back to rich markdown',
      (tester) async {
    const text = '## Completed Heading\n\n- first item\n- second item';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: true,
        deferRichContent: false,
      ),
    );
    await tester.pump();

    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsNothing);
    expect(find.text(text), findsNothing);
    expect(find.text('Completed Heading'), findsOneWidget);
    expect(find.text('first item'), findsOneWidget);
  });

  testWidgets('completed rich display survives row containment',
      (tester) async {
    const text = '## Stable Heading\n\n- stable item';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: true,
        deferRichContent: false,
      ),
    );
    await tester.pump();

    expect(find.text('Stable Heading'), findsOneWidget);
    expect(find.text('stable item'), findsOneWidget);
    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsNothing);
  });

  testWidgets('full hydrated assistant response renders rich markdown',
      (tester) async {
    const markdown = '## Full Hydrated Heading\n\n- full hydrated item';
    final conversation = ProjectChatConversation.fromJson({
      'chatId': 'chat-full-markdown',
      'title': 'Full markdown chat',
      'loadedThrough': 'full',
      'messages': [
        {'role': 'user', 'text': 'Show the formatted response', 'seq': 1},
        {'role': 'assistant', 'text': markdown, 'seq': 2},
      ],
      'totalMessages': 2,
    }).toChatConversation();

    await tester.pumpWidget(
      ConversationSurfaceTestHarness(
        messages: conversation.messages,
        deferLatestAssistantRichContent: true,
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Full Hydrated Heading'), findsOneWidget);
    expect(find.text('full hydrated item'), findsOneWidget);
    expect(find.text(markdown), findsNothing);
    expect(find.byKey(const ValueKey('deferred-static-assistant-text')),
        findsNothing);
    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsNothing);
  });

  testWidgets('running cheap text upgrades to rich markdown after completion',
      (tester) async {
    const text = '## Upgrade Heading\n\n- rendered after done';
    final message = ChatMessage.assistant(text, turnDone: false);

    await tester.pumpWidget(ConversationMessageTestHarness(
      message: message,
    ));
    await tester.pump();

    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsOneWidget);
    expect(find.text(text), findsOneWidget);
    expect(find.text('Upgrade Heading'), findsNothing);

    message.markTurnDone();
    await tester.pumpWidget(ConversationMessageTestHarness(
      message: message,
    ));
    await tester.pumpAndSettle();

    expect(find.text('Upgrade Heading'), findsOneWidget);
    expect(find.text('rendered after done'), findsOneWidget);
  });

  testWidgets('large completed assistant response renders rich markdown',
      (tester) async {
    final text = List.generate(
      52000,
      (index) => index == 0 ? '## Huge Completed Heading' : 'line-$index',
    ).join('\n');

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: true,
      ),
    );
    await tester.pump();

    expect(
      find.byKey(const ValueKey('large-completed-assistant-plain-text')),
      findsNothing,
    );
    expect(find.text(text), findsNothing);
    expect(find.text('Huge Completed Heading'), findsOneWidget);
    expect(
      find.textContaining('line-51999', findRichText: true),
      findsOneWidget,
    );
  });
}
