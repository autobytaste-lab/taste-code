import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeWorkforceAgent _agent({
  required String id,
  required String responsibility,
  required String status,
  String name = '',
  String activity = '',
  String error = '',
  String blocker = '',
  String resultSummary = '',
  String resultDetail = '',
  String provider = 'openai',
  String model = 'gpt-test',
  List<RuntimeWorkforceConversationLine> conversation = const [],
  List<RuntimeWorkforceConversationLine> fullConversation = const [],
}) {
  return RuntimeWorkforceAgent(
    agentId: id,
    name: name,
    status: status,
    activity: activity,
    responsibility: responsibility,
    model: model,
    provider: provider,
    workspaceMode: 'managed',
    error: error,
    blocker: blocker,
    derivedState: '',
    resultSummary: resultSummary,
    resultDetail: resultDetail,
    conversation: conversation,
    fullConversation: fullConversation,
  );
}

RuntimeWorkforce _workforce({
  required List<RuntimeWorkforceAgent> agents,
  String teamStatus = 'running',
  RuntimeWorkforceSummary? summary,
}) {
  return RuntimeWorkforce(
    source: 'test',
    teams: [
      RuntimeWorkforceTeam(
        teamId: 'team-1',
        name: 'Feature Team',
        status: teamStatus,
        taskCount: 1,
        agentCount: agents.length,
        summary: summary ?? RuntimeWorkforceSummary.fromAgents(agents),
        orchestration: RuntimeWorkforceOrchestration(
          status: teamStatus == 'completed' ? 'completed' : 'waiting',
          activity: '',
          resultSummary: '',
          resultFile: '',
          error: '',
          verificationStatus: '',
          mergedCount: 0,
          skippedCount: 0,
        ),
        agents: agents,
      ),
    ],
    agents: const [],
  );
}

ChatMessage _assistantWithWorkforce(RuntimeWorkforce workforce,
    {bool done = false}) {
  final message = ChatMessage.assistant(
    done ? 'Finished the requested work.' : 'I am coordinating the team.',
    turnDone: done,
  );
  message.workforce = workforce;
  if (done) {
    message.markTurnDone();
  }
  return message;
}

void main() {
  testWidgets('assistant message shows calm friendly workforce summary',
      (tester) async {
    final message = _assistantWithWorkforce(
      _workforce(
        agents: [
          _agent(
            id: 'builder-1',
            responsibility: 'implement',
            status: 'running',
            activity: 'Editing the app UI',
          ),
          _agent(id: 'tester-1', responsibility: 'qa', status: 'pending'),
          _agent(id: 'reviewer-1', responsibility: 'review', status: 'pending'),
          _agent(
              id: 'researcher-1',
              responsibility: 'research',
              status: 'pending'),
        ],
      ),
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.text('Team is working'), findsOneWidget);
    expect(find.textContaining('4 agents'), findsOneWidget);
    expect(find.textContaining('1 working'), findsOneWidget);
    expect(find.textContaining('3 waiting'), findsOneWidget);
    expect(find.text('Builder'), findsOneWidget);
    expect(find.text('Working'), findsOneWidget);
    expect(find.text('Tester'), findsOneWidget);
    expect(find.text('Reviewer'), findsOneWidget);
    expect(find.text('Researcher'), findsOneWidget);
    expect(find.text('Waiting'), findsNWidgets(3));
    expect(find.text('View team details'), findsOneWidget);
    expect(find.text('Team agents'), findsNothing);
    expect(find.text('Feature Team'), findsNothing);
    expect(find.text('openai · gpt-test'), findsNothing);
  });

  testWidgets('completed workforce remains visible as compact receipt',
      (tester) async {
    final message = _assistantWithWorkforce(
      _workforce(
        teamStatus: 'completed',
        agents: [
          _agent(
              id: 'builder-1',
              responsibility: 'implement',
              status: 'completed'),
          _agent(id: 'tester-1', responsibility: 'qa', status: 'completed'),
        ],
      ),
      done: true,
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.text('Team finished'), findsOneWidget);
    expect(find.textContaining('2 agents'), findsOneWidget);
    expect(find.textContaining('all done'), findsOneWidget);
    expect(find.text('Builder'), findsOneWidget);
    expect(find.text('Tester'), findsOneWidget);
    expect(find.text('Done'), findsNWidgets(2));
    expect(find.text('View team details'), findsOneWidget);
  });
}
