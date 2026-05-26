import 'package:flutter/widgets.dart';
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
  List<RuntimeWorkforceLaneEvent> laneEvents = const [],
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
    laneEvents: laneEvents,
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

    await tester.tap(find.text('View team details'));
    await tester.pump();

    expect(find.text('Team details'), findsOneWidget);
    expect(find.text('Builder · Working'), findsOneWidget);
    expect(find.text('Editing the app UI'), findsOneWidget);
    expect(find.text('Technical details'), findsNWidgets(4));
    expect(find.text('Feature Team'), findsNothing);
    expect(find.text('openai · gpt-test'), findsNothing);

    await tester.tap(find.text('Technical details').first);
    await tester.pump();

    expect(find.textContaining('Feature Team'), findsOneWidget);
    expect(find.textContaining('openai · gpt-test'), findsOneWidget);
  });

  testWidgets('partial workforce data keeps friendly loading fallback',
      (tester) async {
    final message = _assistantWithWorkforce(
      RuntimeWorkforce(
        source: 'test',
        teams: [
          RuntimeWorkforceTeam(
            teamId: 'team-loading',
            name: 'Loading Team',
            status: 'running',
            taskCount: 1,
            agentCount: 3,
            summary: RuntimeWorkforceSummary(
              running: 1,
              completed: 0,
              failed: 0,
              unknown: 2,
            ),
            orchestration: RuntimeWorkforceOrchestration(
              status: 'waiting',
              activity: '',
              resultSummary: '',
              resultFile: '',
              error: '',
              verificationStatus: '',
              mergedCount: 0,
              skippedCount: 0,
            ),
            agents: const [],
          ),
        ],
        agents: const [],
      ),
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.text('Team is working'), findsOneWidget);
    expect(find.textContaining('3 agents'), findsOneWidget);
    expect(find.textContaining('1 working'), findsOneWidget);
    expect(find.textContaining('2 unknown'), findsOneWidget);
    expect(find.textContaining('status details loading'), findsOneWidget);
    expect(find.text('Builder'), findsNothing);
    expect(find.text('Working'), findsNothing);
    expect(find.text('View team details'), findsOneWidget);

    await tester.tap(find.text('View team details'));
    await tester.pump();

    expect(find.text('Team details'), findsOneWidget);
    expect(
        find.text('Agent status details are still loading.'), findsOneWidget);
    expect(find.text('Loading Team'), findsNothing);
  });

  testWidgets('compact card renders lane-event fallback and blocker activity',
      (tester) async {
    final message = _assistantWithWorkforce(
      _workforce(
        agents: [
          _agent(
            id: 'builder-1',
            responsibility: 'implement',
            status: 'running',
            laneEvents: [
              RuntimeWorkforceLaneEvent(
                name: 'file_edit',
                at: '2026-05-26T12:00:00Z',
                detail: 'editing conversation_workforce.dart',
                data: const {},
              ),
            ],
          ),
          _agent(
            id: 'qa-1',
            responsibility: 'qa',
            status: 'failed',
            blocker: 'Test runner lost connection',
          ),
        ],
      ),
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.byKey(const ValueKey('conversation-workforce-card')),
        findsOneWidget);
    expect(
      find.byKey(
          const ValueKey('conversation-workforce-active-agent-builder-1')),
      findsOneWidget,
    );
    expect(find.textContaining('Builder: editing conversation_workforce.dart'),
        findsOneWidget);
    expect(find.textContaining('Tester: Test runner lost connection'),
        findsOneWidget);

    await tester.tap(
        find.byKey(const ValueKey('conversation-workforce-details-button')));
    await tester.pump();

    expect(find.text('Team details'), findsOneWidget);
    expect(
        find.textContaining('file_edit: editing conversation_workforce.dart'),
        findsOneWidget);
    expect(find.text('Needs help'), findsOneWidget);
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
