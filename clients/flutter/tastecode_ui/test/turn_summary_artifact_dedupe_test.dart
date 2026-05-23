import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeTool _tool({
  String id = 'tool-1',
  String name = 'bash',
  String output = 'RAW_TOOL_RESULT should stay hidden',
}) {
  return RuntimeTool(
    id: id,
    name: name,
    input: '{"command":"echo visible"}',
    output: output,
    isError: false,
    running: false,
  );
}

void main() {
  testWidgets(
      'completed final answer does not duplicate turn summary files as artifact block',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.upsertTool(_tool());
    message.appendText('Changed files:\n'
        '- go/plugins/tiktok/plugin.json\n'
        '- go/plugins/tiktok/tools/tiktok.py\n'
        '- go/plugins/tiktok/tools/tiktok_test.py');
    message.turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(
          path: 'go/plugins/tiktok/plugin.json',
          added: 2,
          removed: 2,
        ),
        DiffFileSummary(
          path: 'go/plugins/tiktok/tools/tiktok.py',
          added: 4,
          removed: 4,
        ),
        DiffFileSummary(
          path: 'go/plugins/tiktok/tools/tiktok_test.py',
          added: 4,
          removed: 4,
        ),
      ],
    );
    message.markTurnDone();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining('3 files changed'), findsOneWidget);
    expect(find.byIcon(Icons.insert_drive_file_outlined), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.text('go/plugins/tiktok/plugin.json'), findsWidgets);
    expect(find.text('go/plugins/tiktok/tools/tiktok.py'), findsWidgets);
    expect(find.text('go/plugins/tiktok/tools/tiktok_test.py'), findsWidgets);
  });
}
