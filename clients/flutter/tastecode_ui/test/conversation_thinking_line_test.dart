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

  testWidgets('the Thinking indicator disappears once reasoning streams',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendReasoning('I should inspect the workspace first.');

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(thinkingIndicator(), findsNothing);
    expect(
      find.textContaining('I should inspect the workspace first.'),
      findsWidgets,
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
}
