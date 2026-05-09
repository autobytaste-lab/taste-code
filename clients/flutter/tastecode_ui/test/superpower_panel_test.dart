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
          onStartTransformer: (_) async {},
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

  testWidgets('Superpower panel renders transformer mode and stage',
      (tester) async {
    final state = ProjectSuperpowerState.fromJson({
      'project_id': 'proj-1',
      'active': true,
      'skill': 'brainstorming',
      'mode': 'transformer',
      'requirement': 'build pairing recovery',
      'auto_clear_spec_gate': true,
      'workflow_stage': 'planning',
      'status': 'cleared',
      'blocked': false,
      'next_required': 'writing_plans_ready',
      'milestones': {
        'spec_written': true,
        'spec_committed': true,
        'spec_self_reviewed': true,
        'user_review_approved': true,
        'writing_plans_ready': true,
      },
      'message':
          'Transformer mode auto-cleared the spec gate; writing-plans is allowed.',
    });

    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: SuperpowerPanel(
          state: state,
          connected: true,
          busy: false,
          onStart: () async {},
          onStartTransformer: (_) async {},
          onRequestMilestone: (_) async {},
          onApprove: () async {},
          onRefresh: () async {},
        ),
      ),
    ));

    expect(find.text('Mode: transformer'), findsOneWidget);
    expect(find.text('Stage: planning'), findsOneWidget);
    expect(find.text('Requirement: build pairing recovery'), findsOneWidget);
    expect(
        find.text('Transformer auto-clears final spec review'), findsOneWidget);
  });

  testWidgets('Superpower panel starts transformer mode with requirement',
      (tester) async {
    const state = ProjectSuperpowerState.inactive();
    var startedRequirement = '';

    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: SuperpowerPanel(
          state: state,
          connected: true,
          busy: false,
          onStart: () async {},
          onStartTransformer: (requirement) async {
            startedRequirement = requirement;
          },
          onRequestMilestone: (_) async {},
          onApprove: () async {},
          onRefresh: () async {},
        ),
      ),
    ));

    expect(find.text('Start brainstorming'), findsOneWidget);
    expect(find.text('Start Transformer mode'), findsOneWidget);
    await tester.enterText(
      find.byKey(const ValueKey('superpower-transformer-requirement')),
      'build pairing recovery',
    );
    await tester.pump();
    await tester.tap(find.text('Start Transformer mode'));
    await tester.pump();

    expect(startedRequirement, 'build pairing recovery');
  });
}
