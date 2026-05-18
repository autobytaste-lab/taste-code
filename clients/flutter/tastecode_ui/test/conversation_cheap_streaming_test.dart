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

    expect(find.text(text), findsOneWidget);
    expect(find.text('First streaming paragraph remains visible.\n\n'),
        findsNothing);
    expect(
      find.text(
          'Second streaming paragraph remains visible in the same assistant output.'),
      findsNothing,
    );
  });

  testWidgets('streaming tool activity does not split assistant text',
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

    final assistantText = find.text('$first$second');
    final activity = find.byKey(const ValueKey('turn-activity-summary'));

    expect(assistantText, findsOneWidget);
    expect(find.text(first), findsNothing);
    expect(find.text(second), findsNothing);
    expect(activity, findsOneWidget);
    expect(
      tester.getTopLeft(assistantText).dy,
      lessThan(tester.getTopLeft(activity).dy),
    );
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
}
