import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('assistant message does not render workforce monitor inline',
      (tester) async {
    final message = ChatMessage.assistant('I am coordinating the team.');
    message.workforce = RuntimeWorkforce.fromJson({
      'source': 'test',
      'teams': [
        {
          'team_id': 'team-1',
          'name': 'Feature Team',
          'status': 'running',
          'agents': [
            {
              'agent_id': 'builder-1',
              'name': 'Builder',
              'status': 'running',
              'current_activity': 'Editing the app UI',
            },
          ],
        },
      ],
    });

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.text('I am coordinating the team.'), findsOneWidget);
    expect(find.byKey(const ValueKey('conversation-workforce-card')),
        findsNothing);
    expect(find.text('Team is working'), findsNothing);
    expect(find.text('Builder'), findsNothing);
    expect(find.text('View team details'), findsNothing);
  });
}
