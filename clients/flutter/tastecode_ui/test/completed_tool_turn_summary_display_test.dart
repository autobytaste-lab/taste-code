import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeTool _tool({
  String id = 'tool-1',
  String name = 'bash',
  bool running = false,
  bool isError = false,
  String output = 'RAW_TOOL_RESULT remains available in tool details',
}) {
  return RuntimeTool(
    id: id,
    name: name,
    input: '{"command":"echo visible"}',
    output: output,
    isError: isError,
    running: running,
  );
}

ChatMessage _completedToolMessage({
  String finalText = 'FINAL ASSISTANT MESSAGE remains visible',
}) {
  final message = ChatMessage.assistant('', turnDone: false);
  message.appendText('FULL ASSISTANT MESSAGE remains visible');
  message.upsertTool(_tool());
  message.appendText(finalText);
  message.markTurnDone();
  return message;
}

void main() {
  testWidgets(
    'completed assistant tool turn keeps full conversation chat visible',
    (tester) async {
      final message = _completedToolMessage();

      await tester.pumpWidget(ConversationMessageTestHarness(message: message));
      await tester.pumpAndSettle();

      expect(
        find.textContaining('FULL ASSISTANT MESSAGE remains visible'),
        findsOneWidget,
      );
      expect(
        find.textContaining('FINAL ASSISTANT MESSAGE remains visible'),
        findsOneWidget,
      );
      expect(
          find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
      expect(
        find.byKey(const ValueKey('turn-activity-assistant-summary')),
        findsNothing,
      );
    },
  );

  testWidgets('completed assistant tool turn shows long final answer fully',
      (tester) async {
    await tester.binding.setSurfaceSize(const Size(800, 1600));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    const tail = 'LAST SENTENCE MUST BE VISIBLE WITHOUT TRUNCATION.';
    final longFinalText =
        '${List.filled(80, 'Detailed final answer').join(' ')} $tail';
    final message = _completedToolMessage(finalText: longFinalText);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.text(longFinalText), findsOneWidget);
    expect(find.textContaining(tail), findsOneWidget);
    expect(find.textContaining('...'), findsNothing);
  });

  testWidgets('running assistant tool turn keeps live mixed rendering',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('Live assistant preface remains visible while running.');
    message.upsertTool(_tool(running: true, output: ''));

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(
      find.textContaining('Live assistant preface remains visible'),
      findsOneWidget,
    );
  });

  testWidgets('assistant turn without tools keeps normal assistant text',
      (tester) async {
    final message = ChatMessage.assistant(
      'Plain assistant response remains visible.',
      turnDone: true,
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsNothing);
    expect(
      find.textContaining('Plain assistant response remains visible'),
      findsOneWidget,
    );
  });

  test('completed tool turn copy text keeps assistant conversation text', () {
    final message = _completedToolMessage();
    final copyText = formatChatMessageCopyText(message);

    expect(copyText, contains('FULL ASSISTANT MESSAGE remains visible'));
    expect(copyText, contains('FINAL ASSISTANT MESSAGE remains visible'));
    expect(copyText, isNot(contains('RAW_TOOL_RESULT')));
  });
}
