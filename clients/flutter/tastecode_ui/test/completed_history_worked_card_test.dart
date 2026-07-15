import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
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
      expect(find.text('ok'), findsOneWidget);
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
