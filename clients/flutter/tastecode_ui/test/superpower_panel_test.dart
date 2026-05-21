import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

ProjectSuperpowerState activeSuperpowerState({
  String nextRequired = 'context_explored',
  Map<String, bool>? milestones,
  SuperpowerValidationError? error,
}) {
  var state = ProjectSuperpowerState.fromJson({
    'project_id': 'proj-1',
    'active': true,
    'skill': 'brainstorming',
    'status': 'active',
    'blocked': true,
    'next_required': nextRequired,
    'milestones': milestones ??
        {
          'context_explored': false,
          'visual_companion_decided': false,
          'clarifying_questions_complete': false,
        },
  });
  if (error != null) {
    state = state.withError(error);
  }
  return state;
}

Future<void> pumpSuperpowerPanel(
  WidgetTester tester, {
  required ProjectSuperpowerState state,
  bool connected = true,
  bool busy = false,
  Future<void> Function(String requirement)? onStart,
  Future<void> Function(String requirement)? onStartTransformer,
  Future<void> Function(String milestone)? onRequestMilestone,
  Future<void> Function()? onApprove,
  Future<void> Function()? onRefresh,
}) async {
  tester.view.devicePixelRatio = 1.0;
  tester.view.physicalSize = const Size(1000, 1200);
  addTearDown(() {
    tester.view.resetDevicePixelRatio();
    tester.view.resetPhysicalSize();
  });

  await tester.pumpWidget(MaterialApp(
    home: Scaffold(
      body: SuperpowerPanel(
        state: state,
        connected: connected,
        busy: busy,
        onStart: onStart ?? (_) async {},
        onStartTransformer: onStartTransformer ?? (_) async {},
        onRequestMilestone: onRequestMilestone ?? (_) async {},
        onApprove: onApprove ?? () async {},
        onRefresh: onRefresh ?? () async {},
      ),
    ),
  ));
}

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
    await pumpSuperpowerPanel(
      tester,
      state: state,
      onRequestMilestone: (milestone) async {
        requested = milestone;
      },
    );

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

    await pumpSuperpowerPanel(tester, state: state);
    await tester.tap(find.text('Details'));
    await tester.pump();

    expect(find.text('Mode: transformer'), findsOneWidget);
    expect(find.text('Stage: planning'), findsOneWidget);
    expect(find.text('Requirement: build pairing recovery'), findsOneWidget);
    expect(
        find.text('Transformer auto-clears final spec review'), findsOneWidget);
  });

  testWidgets('Superpower panel invokes start callback from start button',
      (tester) async {
    const state = ProjectSuperpowerState.inactive();
    var startedRequirement = '';

    await pumpSuperpowerPanel(
      tester,
      state: state,
      onStart: (requirement) async {
        startedRequirement = requirement;
      },
    );

    await tester.tap(find.text('Start brainstorming'));
    await tester.pump();

    expect(startedRequirement, '');
  });

  testWidgets('Superpower panel passes requirement to brainstorming start',
      (tester) async {
    const state = ProjectSuperpowerState.inactive();
    var startedRequirement = '';

    await pumpSuperpowerPanel(
      tester,
      state: state,
      onStart: (requirement) async {
        startedRequirement = requirement;
      },
    );

    await tester.enterText(
      find.byKey(const ValueKey('superpower-transformer-requirement')),
      'make sign-in easier',
    );
    await tester.pump();
    await tester.tap(find.text('Start brainstorming'));
    await tester.pump();

    expect(startedRequirement, 'make sign-in easier');
  });

  testWidgets('Superpower panel starts transformer mode with requirement',
      (tester) async {
    const state = ProjectSuperpowerState.inactive();
    var startedRequirement = '';

    await pumpSuperpowerPanel(
      tester,
      state: state,
      onStartTransformer: (requirement) async {
        startedRequirement = requirement;
      },
    );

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

  testWidgets('Superpower panel shows current milestone before full checklist',
      (tester) async {
    final state = activeSuperpowerState(
      nextRequired: 'visual_companion_decided',
      milestones: {
        'context_explored': true,
        'visual_companion_decided': false,
        'clarifying_questions_complete': false,
      },
    );

    await pumpSuperpowerPanel(tester, state: state);
    await tester.tap(find.text('Steps'));
    await tester.pump();

    expect(find.text('Current milestone'), findsOneWidget);
    expect(find.text('Visual companion decided'), findsOneWidget);
    expect(find.text('Show all milestones'), findsOneWidget);
    expect(find.text('Context explored'), findsNothing);
    expect(find.text('Clarifying questions complete'), findsNothing);

    await tester.tap(find.text('Show all milestones'));
    await tester.pump();

    expect(find.text('Hide milestones'), findsOneWidget);
    expect(find.text('Context explored'), findsOneWidget);
    expect(find.text('Clarifying questions complete'), findsOneWidget);
  });

  testWidgets('Superpower panel hides disconnected warning when connected',
      (tester) async {
    await pumpSuperpowerPanel(
      tester,
      state: activeSuperpowerState(),
      connected: true,
    );

    expect(
      find.text('Live updates disconnected. Use refresh to reload state.'),
      findsNothing,
    );
  });

  testWidgets('Superpower panel shows disconnected warning when disconnected',
      (tester) async {
    await pumpSuperpowerPanel(
      tester,
      state: activeSuperpowerState(),
      connected: false,
    );

    expect(
      find.text('Live updates disconnected. Use refresh to reload state.'),
      findsOneWidget,
    );
  });

  testWidgets('Superpower panel renders validation errors inline',
      (tester) async {
    await pumpSuperpowerPanel(
      tester,
      state: activeSuperpowerState(
        error: const SuperpowerValidationError(
          code: 'superpower_refresh_failed',
          message: 'Superpower refresh failed',
        ),
      ),
    );

    expect(find.byIcon(Icons.warning_amber_rounded), findsOneWidget);
    expect(find.text('Superpower refresh failed'), findsOneWidget);
  });

  testWidgets('Superpower panel allows requirement input while workflow active',
      (tester) async {
    var startedRequirement = '';

    await pumpSuperpowerPanel(
      tester,
      state: activeSuperpowerState(),
      onStart: (requirement) async {
        startedRequirement = requirement;
      },
    );

    final requirementField =
        find.byKey(const ValueKey('superpower-transformer-requirement'));
    expect(requirementField, findsOneWidget);

    await tester.enterText(requirementField, 'add offline pairing recovery');
    await tester.pump();
    await tester.tap(find.text('Start brainstorming'));
    await tester.pump();

    expect(startedRequirement, 'add offline pairing recovery');
  });

  testWidgets('Superpower requirement field remains editable while busy',
      (tester) async {
    await pumpSuperpowerPanel(
      tester,
      state: const ProjectSuperpowerState.inactive(),
      busy: true,
    );

    final requirementField =
        find.byKey(const ValueKey('superpower-transformer-requirement'));
    expect(requirementField, findsOneWidget);

    await tester.enterText(
        requirementField, 'capture the idea before starting');
    await tester.pump();

    expect(find.text('capture the idea before starting'), findsOneWidget);
  });
}
