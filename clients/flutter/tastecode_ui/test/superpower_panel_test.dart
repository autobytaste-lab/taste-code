import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('Superpower panel renders status, milestone, and action',
      (tester) async {
    final state = ProjectSuperpowerState.fromJson({
      'project_id': 'proj-1',
      'active': true,
      'skill': 'brainstorming',
      'status': 'active',
      'blocked': true,
      'next_required': 'context_explored',
      'milestones': {'context_explored': false},
      'available_actions': [
        {
          'id': 'start_brainstorming',
          'label': 'Start brainstorming',
          'skill': 'brainstorming'
        }
      ]
    });
    var requested = '';
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: SuperpowerPanel(
          state: state,
          connected: true,
          busy: false,
          onStart: () async {},
          onRequestMilestone: (milestone) async {
            requested = milestone;
          },
          onApprove: () async {},
          onRefresh: () async {},
        ),
      ),
    ));

    expect(find.text('Superpower'), findsOneWidget);
    expect(find.text('brainstorming'), findsOneWidget);
    expect(find.text('Active'), findsOneWidget);
    expect(find.text('Context explored'), findsOneWidget);
    await tester.tap(find.text('Mark complete'));
    expect(requested, 'context_explored');
  });
}
