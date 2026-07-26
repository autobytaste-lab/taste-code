import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

ProjectAutoByTasteState activeAutoByTasteState({
  String nextRequired = 'context_explored',
  Map<String, bool>? milestones,
  AutoByTasteValidationError? error,
}) {
  var state = ProjectAutoByTasteState.fromJson({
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

Future<void> pumpAutoByTastePanel(
  WidgetTester tester, {
  required ProjectAutoByTasteState state,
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
      body: AutoByTastePanel(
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
  testWidgets('AutoByTaste panel renders status, milestone, and action',
      (tester) async {
    final state = ProjectAutoByTasteState.fromJson({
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
    await pumpAutoByTastePanel(
      tester,
      state: state,
      onRequestMilestone: (milestone) async {
        requested = milestone;
      },
    );

    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text('brainstorming'), findsOneWidget);
    expect(find.text('Active'), findsOneWidget);
    expect(find.text('Context explored'), findsOneWidget);
    await tester.tap(find.text('Mark complete'));
    expect(requested, 'context_explored');
  });

  testWidgets('AutoByTaste panel renders transformer mode and stage',
      (tester) async {
    final state = ProjectAutoByTasteState.fromJson({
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

    await pumpAutoByTastePanel(tester, state: state);
    await tester.tap(find.text('Details'));
    await tester.pump();

    expect(find.text('Mode: transformer'), findsOneWidget);
    expect(find.text('Stage: planning'), findsOneWidget);
    expect(find.text('Requirement: build pairing recovery'), findsOneWidget);
    expect(
        find.text('Transformer auto-clears final spec review'), findsOneWidget);
  });

  testWidgets('AutoByTaste panel invokes start callback from start button',
      (tester) async {
    const state = ProjectAutoByTasteState.inactive();
    var startedRequirement = '';

    await pumpAutoByTastePanel(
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

  testWidgets('AutoByTaste panel passes requirement to brainstorming start',
      (tester) async {
    const state = ProjectAutoByTasteState.inactive();
    var startedRequirement = '';

    await pumpAutoByTastePanel(
      tester,
      state: state,
      onStart: (requirement) async {
        startedRequirement = requirement;
      },
    );

    await tester.enterText(
      find.byKey(const ValueKey('AutoByTaste-transformer-requirement')),
      'make sign-in easier',
    );
    await tester.pump();
    await tester.tap(find.text('Start brainstorming'));
    await tester.pump();

    expect(startedRequirement, 'make sign-in easier');
  });

  testWidgets('AutoByTaste panel starts transformer mode with requirement',
      (tester) async {
    const state = ProjectAutoByTasteState.inactive();
    var startedRequirement = '';

    await pumpAutoByTastePanel(
      tester,
      state: state,
      onStartTransformer: (requirement) async {
        startedRequirement = requirement;
      },
    );

    expect(find.text('Start brainstorming'), findsOneWidget);
    expect(find.text('Start Transformer mode'), findsOneWidget);
    await tester.enterText(
      find.byKey(const ValueKey('AutoByTaste-transformer-requirement')),
      'build pairing recovery',
    );
    await tester.pump();
    await tester.tap(find.text('Start Transformer mode'));
    await tester.pump();

    expect(startedRequirement, 'build pairing recovery');
  });

  testWidgets('AutoByTaste panel shows current milestone before full checklist',
      (tester) async {
    final state = activeAutoByTasteState(
      nextRequired: 'visual_companion_decided',
      milestones: {
        'context_explored': true,
        'visual_companion_decided': false,
        'clarifying_questions_complete': false,
      },
    );

    await pumpAutoByTastePanel(tester, state: state);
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

  testWidgets('AutoByTaste panel hides disconnected warning when connected',
      (tester) async {
    await pumpAutoByTastePanel(
      tester,
      state: activeAutoByTasteState(),
      connected: true,
    );

    expect(
      find.text('Live updates disconnected. Use refresh to reload state.'),
      findsNothing,
    );
  });

  testWidgets('AutoByTaste panel shows disconnected warning when disconnected',
      (tester) async {
    await pumpAutoByTastePanel(
      tester,
      state: activeAutoByTasteState(),
      connected: false,
    );

    expect(
      find.text('Live updates disconnected. Use refresh to reload state.'),
      findsOneWidget,
    );
  });

  testWidgets('AutoByTaste panel renders validation errors inline',
      (tester) async {
    await pumpAutoByTastePanel(
      tester,
      state: activeAutoByTasteState(
        error: const AutoByTasteValidationError(
          code: 'AutoByTaste_refresh_failed',
          message: 'AutoByTaste refresh failed',
        ),
      ),
    );

    expect(find.byIcon(Icons.warning_amber_rounded), findsOneWidget);
    expect(find.text('AutoByTaste refresh failed'), findsOneWidget);
  });

  testWidgets('AutoByTaste panel allows requirement input while workflow active',
      (tester) async {
    var startedRequirement = '';

    await pumpAutoByTastePanel(
      tester,
      state: activeAutoByTasteState(),
      onStart: (requirement) async {
        startedRequirement = requirement;
      },
    );

    final requirementField =
        find.byKey(const ValueKey('AutoByTaste-transformer-requirement'));
    expect(requirementField, findsOneWidget);

    await tester.enterText(requirementField, 'add offline pairing recovery');
    await tester.pump();
    await tester.tap(find.text('Start brainstorming'));
    await tester.pump();

    expect(startedRequirement, 'add offline pairing recovery');
  });

  testWidgets('AutoByTaste requirement field remains editable while busy',
      (tester) async {
    await pumpAutoByTastePanel(
      tester,
      state: const ProjectAutoByTasteState.inactive(),
      busy: true,
    );

    final requirementField =
        find.byKey(const ValueKey('AutoByTaste-transformer-requirement'));
    expect(requirementField, findsOneWidget);

    await tester.enterText(
        requirementField, 'capture the idea before starting');
    await tester.pump();

    expect(find.text('capture the idea before starting'), findsOneWidget);
  });
}
