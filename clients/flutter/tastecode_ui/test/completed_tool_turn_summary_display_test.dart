import 'dart:convert';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeTool _tool({
  String id = 'tool-1',
  String name = 'bash',
  bool running = false,
  bool isError = false,
  String output = 'RAW_TOOL_RESULT should stay hidden',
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
  String finalText = 'FINAL ASSISTANT OUTPUT should be clear',
  bool withFileChanges = true,
  DateTime? startedAt,
  DateTime? completedAt,
}) {
  final message = ChatMessage.assistant(
    '',
    turnDone: false,
    startedAt: startedAt,
  );
  message.appendText('OLD ASSISTANT ACTIVITY CONTEXT should be hidden');
  message.upsertTool(_tool(output: 'RAW_TOOL_RESULT should stay hidden'));
  message.appendText(finalText);
  if (withFileChanges) {
    message.turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/generated.dart', added: 12, removed: 0),
      ],
    );
  }
  message.markTurnDone(completedAt);
  return message;
}

ChatMessage _completedWorkedForTranscriptMessage() {
  final startedAt = DateTime(2026, 7, 15, 12, 0, 0);
  final completedAt = startedAt.add(const Duration(minutes: 1, seconds: 24));
  final message = ChatMessage.assistant(
    '',
    turnDone: false,
    startedAt: startedAt,
  );
  message.appendText('OLD ASSISTANT ACTIVITY CONTEXT should be hidden');
  message.appendReasoning('THINKING DETAIL should appear after expansion');
  message.upsertTool(_tool(
    id: 'tool-worked-for',
    output: 'RAW_TOOL_RESULT should stay hidden until expansion',
  ));
  message.appendText('FINAL ASSISTANT OUTPUT should be clear');
  message.turnSummary = const TurnToolSummary(
    changedFiles: [
      DiffFileSummary(path: 'lib/generated.dart', added: 12, removed: 0),
    ],
  );
  message.markTurnDone(completedAt);
  return message;
}

ChatMessage _completedFileSummaryMessage() {
  return ChatMessage.assistant('', turnDone: true)
    ..turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/generated.dart', added: 12, removed: 0),
      ],
    );
}

ChatMessage _completedExpandableToolMessage() {
  final message = ChatMessage.assistant('', turnDone: false);
  message.upsertTool(_tool(
    id: 'tool-expandable',
    running: false,
    output: 'RAW_TOOL_RESULT can be viewed after expanding details',
  ));
  message.markTurnDone();
  return message;
}

ChatMessage _completedExpandableEditToolMessage() {
  final message = ChatMessage.assistant('', turnDone: false);
  message.upsertTool(RuntimeTool(
    id: 'tool-edit-file',
    name: 'edit_file',
    input:
        '{"path":"lib/edited_file.dart","old_string":"old","new_string":"new"}',
    output: '{"status":"success"}',
    isError: false,
    running: false,
  ));
  message.markTurnDone();
  return message;
}

double _topOf(WidgetTester tester, Finder finder) {
  expect(finder, findsOneWidget);
  return tester.getTopLeft(finder).dy;
}

void main() {
  testWidgets(
      'completed assistant tool turn clears old activity when final output is visible',
      (tester) async {
    final message = _completedToolMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
      findsOneWidget,
    );
    expect(
      find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'),
      findsNothing,
    );
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(
      find.byKey(const ValueKey('turn-activity-assistant-summary')),
      findsNothing,
    );
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(
      find.textContaining('RAW_TOOL_RESULT', findRichText: true),
      findsNothing,
    );
  });

  testWidgets(
      'completed qualifying tool turn shows edited-files card while collapsed',
      (tester) async {
    final message = _completedWorkedForTranscriptMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
      findsOneWidget,
    );
    expect(find.text('Edited 1 file'), findsOneWidget);
    expect(find.textContaining('echo visible'), findsNothing);

    final summaryTop = _topOf(tester, find.text('Edited 1 file'));
    final finalAnswerTop = _topOf(
      tester,
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
    );
    expect(summaryTop, lessThan(finalAnswerTop));
    expect(find.textContaining('1 file changed'), findsNothing);
    expect(find.text('+12'), findsWidgets);
    expect(find.text('-0'), findsWidgets);
    expect(find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'), findsNothing);
    expect(find.textContaining('THINKING DETAIL'), findsNothing);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(
      find.textContaining('RAW_TOOL_RESULT', findRichText: true),
      findsNothing,
    );
  });

  testWidgets(
      'collapsed edited-files card owns old assistant and tool activity',
      (tester) async {
    final message = _completedWorkedForTranscriptMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.text('Edited 1 file'), findsOneWidget);
    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
      findsOneWidget,
    );
    expect(find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'), findsNothing);
    expect(find.textContaining('THINKING DETAIL'), findsNothing);
    expect(find.textContaining('echo visible'), findsNothing);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);

    final summaryTop = _topOf(tester, find.text('Edited 1 file'));
    final finalAnswerTop = _topOf(
      tester,
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
    );
    expect(summaryTop, lessThan(finalAnswerTop));
  });

  testWidgets(
      'edited-files card keeps old assistant activity hidden when tapped',
      (tester) async {
    final message = _completedWorkedForTranscriptMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump(compactSummaryRevealSettleDuration);

    expect(find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'), findsNothing);
    expect(find.textContaining('THINKING DETAIL'), findsNothing);
    expect(find.textContaining('echo visible'), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pump(const Duration(milliseconds: 260));

    expect(find.text('Edited 1 file'), findsOneWidget);
    expect(find.byKey(const ValueKey('reasoning-block')), findsNothing);
    expect(find.textContaining('echo visible'), findsNothing);
    expect(find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'), findsNothing);

    final summaryTop = _topOf(tester, find.text('Edited 1 file'));
    final finalAnswerTop = _topOf(
      tester,
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
    );
    expect(summaryTop, lessThan(finalAnswerTop));
  });

  testWidgets('edited-files card does not change assistant copy text',
      (tester) async {
    final message = _completedWorkedForTranscriptMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(message.copyText, 'FINAL ASSISTANT OUTPUT should be clear');
    expect(message.copyText.contains('Worked for'), isFalse);
    expect(message.copyText.contains('THINKING DETAIL'), isFalse);
    expect(message.copyText.contains('RAW_TOOL_RESULT'), isFalse);
  });

  testWidgets('edited-files card keeps undo control reachable', (tester) async {
    var pressed = false;
    final message = _completedWorkedForTranscriptMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(
      message: message,
      turnChangeControls: TurnChangeSummaryControls(
        reverted: false,
        busy: false,
        error: '',
        onPressed: () {
          pressed = true;
        },
      ),
    ));
    await tester.pumpAndSettle();

    expect(find.text('Edited 1 file'), findsOneWidget);
    expect(find.byIcon(Icons.undo), findsOneWidget);

    await tester.tap(find.byIcon(Icons.undo));
    await tester.pump();

    expect(pressed, isTrue);
  });

  testWidgets(
      'completed assistant tool turn without file changes keeps inline activity summary',
      (tester) async {
    final message = _completedToolMessage(withFileChanges: false);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
      findsOneWidget,
    );
    expect(
      find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'),
      findsNothing,
    );
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(
      find.textContaining('RAW_TOOL_RESULT', findRichText: true),
      findsNothing,
    );
  });

  testWidgets(
      'non-worked-for completed tool turn keeps inline activity before final text',
      (tester) async {
    final message = _completedToolMessage(withFileChanges: false);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.text('Worked for 1m 24s'), findsNothing);
    expect(find.textContaining('echo visible'), findsOneWidget);
    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
      findsOneWidget,
    );
  });

  testWidgets(
      'completed assistant tool turn clears post-tool reasoning when final output is visible',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('OLD ASSISTANT ACTIVITY CONTEXT should be hidden');
    message.upsertTool(_tool(output: 'RAW_TOOL_RESULT should stay hidden'));
    message.appendReasoning(
      'POST-TOOL THINKING BLOCK should be cleared before the final answer',
    );
    message.appendText('FINAL ASSISTANT OUTPUT should be clear');
    message.turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/generated.dart', added: 12, removed: 0),
      ],
    );
    message.markTurnDone();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
      findsOneWidget,
    );
    expect(find.byKey(const ValueKey('reasoning-block')), findsNothing);
    expect(
      find.textContaining('POST-TOOL THINKING BLOCK'),
      findsNothing,
    );
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
  });

  testWidgets(
      'completed assistant tool turn falls back to canonical final text',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('OLD ASSISTANT ACTIVITY CONTEXT should be hidden');
    message.upsertTool(_tool(output: 'RAW_TOOL_RESULT should stay hidden'));
    message.text = 'FINAL ASSISTANT OUTPUT should be clear';
    message.turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/generated.dart', added: 12, removed: 0),
      ],
    );
    message.markTurnDone();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT should be clear'),
      findsOneWidget,
    );
    expect(
      find.textContaining('OLD ASSISTANT ACTIVITY CONTEXT'),
      findsNothing,
    );
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(
      find.textContaining('RAW_TOOL_RESULT', findRichText: true),
      findsNothing,
    );
  });

  testWidgets('completed assistant tool turn keeps long final answer visible', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(800, 1600));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    const tail = 'LAST SENTENCE MUST REMAIN VISIBLE AFTER TURN COMPLETE.';
    final longFinalText =
        '${List.filled(80, 'Detailed final answer').join(' ')} $tail';
    final message = _completedToolMessage(finalText: longFinalText);

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.textContaining('Detailed final answer'), findsOneWidget);
    expect(find.textContaining(tail), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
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

  testWidgets(
      'running assistant tool turn does not use completed summary reveal',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.upsertTool(_tool(running: true, output: ''));

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byType(CompactSummaryBlurryReveal), findsNothing);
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

  testWidgets('plain completed assistant response does not show worked-for row',
      (tester) async {
    final message = ChatMessage.assistant(
      'Plain assistant response remains visible.',
      turnDone: true,
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsNothing);
    expect(find.textContaining('Worked for'), findsNothing);
    expect(
      find.textContaining('Plain assistant response remains visible'),
      findsOneWidget,
    );
  });

  testWidgets(
      'light mode keeps status words hidden but allows tool details expansion',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.upsertTool(_tool(
      isError: true,
      output: 'RAW_TOOL_RESULT can be viewed after expanding details',
    ));
    message.markTurnDone();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining('success', findRichText: true), findsNothing);
    expect(find.textContaining('failed', findRichText: true), findsNothing);
    expect(find.textContaining('fail', findRichText: true), findsNothing);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(
      find.textContaining('RAW_TOOL_RESULT', findRichText: true),
      findsNothing,
    );

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('tool-row')), findsOneWidget);
    expect(
      find.textContaining('RAW_TOOL_RESULT', findRichText: true),
      findsNothing,
    );

    await tester.tap(find.byKey(const ValueKey('tool-row')));
    await tester.pumpAndSettle();

    expect(
      find.textContaining('RAW_TOOL_RESULT', findRichText: true),
      findsOneWidget,
    );
  });

  testWidgets('dark mode keeps completed tool status words hidden',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.upsertTool(_tool(
      output: '{"status":"success"}',
    ));
    message.markTurnDone();

    await tester.pumpWidget(TasteCodePaletteScope(
      palette: tasteCodeDarkPanelsPalette,
      child: ConversationMessageTestHarness(message: message),
    ));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining('success', findRichText: true), findsNothing);
    expect(find.textContaining('failed', findRichText: true), findsNothing);
    expect(find.textContaining('fail', findRichText: true), findsNothing);
  });

  testWidgets('expanding completed summary does not restart compact reveal',
      (tester) async {
    final message = _completedExpandableToolMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();
    await tester.pump(compactSummaryRevealSettleDuration);

    expect(find.byType(CompactSummaryBlurryReveal), findsOneWidget);
    expect(tester.widget<Opacity>(find.byType(Opacity).first).opacity, 1);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pump();

    expect(find.byKey(const ValueKey('tool-row')), findsOneWidget);
    expect(find.byType(CompactSummaryBlurryReveal), findsOneWidget);
    expect(tester.widget<Opacity>(find.byType(Opacity).first).opacity, 1);
  });

  testWidgets('expanded empty bash tool hides implementation JSON arguments',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.upsertTool(RuntimeTool(
      id: 'tool-empty-bash',
      name: 'bash',
      input: jsonEncode({
        'allowedMounts': [],
        'autoInstallMissingTools': true,
        'command': 'python3 tools/smoke_test.py',
        'dangerouslyDisableSandbox': false,
        'filesystemMode': 'workspace-only',
      }),
      output: '',
      isError: false,
      running: false,
    ));
    message.markTurnDone();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('tool-row')));
    await tester.pumpAndSettle();

    expect(
        find.textContaining(r'$ python3 tools/smoke_test.py'), findsOneWidget);
    expect(
        find.textContaining('allowedMounts', findRichText: true), findsNothing);
    expect(
      find.textContaining('autoInstallMissingTools', findRichText: true),
      findsNothing,
    );
    expect(find.textContaining('dangerouslyDisableSandbox'), findsNothing);
    expect(find.textContaining('{"allowedMounts"'), findsNothing);
  });

  testWidgets('expanded edit tool row colors the edited file name',
      (tester) async {
    final message = _completedExpandableEditToolMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.text('edited '), findsOneWidget);
    final fileTexts =
        tester.widgetList<Text>(find.text('lib/edited_file.dart'));
    expect(
      fileTexts.any((text) => text.style?.color == tcYellow),
      isTrue,
    );
  });

  testWidgets(
      'completed file-only turn summary starts blurred and settles sharp',
      (tester) async {
    final message = _completedFileSummaryMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.byType(CompactSummaryBlurryReveal), findsOneWidget);
    expect(find.byType(ImageFiltered), findsOneWidget);
    expect(
      tester.widget<ImageFiltered>(find.byType(ImageFiltered)).imageFilter,
      isA<ui.ImageFilter>(),
    );
    expect(tester.widget<Opacity>(find.byType(Opacity).first).opacity,
        lessThan(1));

    await tester.pump(compactSummaryRevealSettleDuration);

    expect(find.byType(CompactSummaryBlurryReveal), findsOneWidget);
    expect(find.text('Edited 1 file'), findsOneWidget);
    expect(find.text('generated.dart'), findsOneWidget);
    expect(tester.widget<Opacity>(find.byType(Opacity).first).opacity, 1);
  });

  testWidgets('completed file-only turn summary renders final change controls',
      (tester) async {
    var pressed = 0;
    final message = _completedFileSummaryMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(
      message: message,
      turnChangeControls: TurnChangeSummaryControls(
        reverted: false,
        busy: false,
        error: '',
        onPressed: () => pressed++,
      ),
    ));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.text('Edited 1 file'), findsOneWidget);
    expect(find.text('+12'), findsWidgets);
    expect(find.text('-0'), findsWidgets);
    expect(find.text('Review'), findsOneWidget);
    expect(find.byIcon(Icons.undo), findsOneWidget);

    await tester.tap(find.byIcon(Icons.undo));
    expect(pressed, 1);

    await tester.pumpWidget(ConversationMessageTestHarness(
      message: message,
      turnChangeControls: TurnChangeSummaryControls(
        reverted: true,
        busy: false,
        error: '',
        onPressed: () => pressed++,
      ),
    ));
    await tester.pumpAndSettle();

    expect(find.byIcon(Icons.redo), findsOneWidget);
    await tester.tap(find.byIcon(Icons.redo));
    expect(pressed, 2);
  });

  testWidgets(
      'completed file-only turn summary opens Review diff from controls',
      (tester) async {
    final reviewFiles = <String>[];
    final artifactFiles = <String>[];
    final message = _completedFileSummaryMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(
      message: message,
      onShowArtifactInReview: artifactFiles.add,
      onShowFileInReview: reviewFiles.add,
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Review'));
    await tester.pump();

    expect(reviewFiles, ['lib/generated.dart']);
    expect(artifactFiles, isEmpty);
  });

  testWidgets(
      'completed file-only turn summary opens Review diff from file row',
      (tester) async {
    final reviewFiles = <String>[];
    final artifactFiles = <String>[];
    final message = _completedFileSummaryMessage();

    await tester.pumpWidget(ConversationMessageTestHarness(
      message: message,
      onShowArtifactInReview: artifactFiles.add,
      onShowFileInReview: reviewFiles.add,
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.text('generated.dart'));
    await tester.pump();

    expect(reviewFiles, ['lib/generated.dart']);
    expect(artifactFiles, isEmpty);
  });

  testWidgets('completed file-only turn summary renders total line counts',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: true)
      ..turnSummary = const TurnToolSummary(
        changedFiles: [
          DiffFileSummary(path: 'lib/one.dart', added: 3, removed: 2),
          DiffFileSummary(path: 'lib/two.dart', added: 7, removed: 5),
        ],
      );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.text('Edited 2 files'), findsOneWidget);
    expect(find.text('+10'), findsOneWidget);
    expect(find.text('-7'), findsOneWidget);
  });

  testWidgets('completed file-only turn summary expands extra files',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: true)
      ..turnSummary = const TurnToolSummary(
        changedFiles: [
          DiffFileSummary(path: 'lib/one.dart', added: 1, removed: 0),
          DiffFileSummary(path: 'lib/two.dart', added: 2, removed: 0),
          DiffFileSummary(path: 'lib/three.dart', added: 3, removed: 0),
          DiffFileSummary(path: 'lib/four.dart', added: 4, removed: 0),
          DiffFileSummary(path: 'lib/five.dart', added: 5, removed: 0),
        ],
      );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.text('Edited 5 files'), findsOneWidget);
    expect(find.text('one.dart'), findsOneWidget);
    expect(find.text('three.dart'), findsOneWidget);
    expect(find.text('four.dart'), findsNothing);
    expect(find.text('Show 2 more files'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('turn-change-more-files')));
    await tester.pumpAndSettle();

    expect(find.text('four.dart'), findsOneWidget);
    expect(find.text('five.dart'), findsOneWidget);
    expect(find.text('Show fewer files'), findsOneWidget);
  });

  testWidgets('expanded edit summary does not repeat changed file name',
      (tester) async {
    final message = _completedExpandableEditToolMessage()
      ..turnSummary = const TurnToolSummary(
        changedFiles: [
          DiffFileSummary(path: 'lib/edited_file.dart', added: 1, removed: 1),
        ],
      );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.textContaining('1 file changed'), findsOneWidget);
    expect(find.textContaining('lib/edited_file.dart'), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('tool-row')), findsOneWidget);
    expect(find.textContaining('lib/edited_file.dart'), findsOneWidget);
  });

  test('unknown tool summary displays the actual tool name', () {
    final summary = buildToolLineSummary(RuntimeTool(
      id: 'custom-tool-1',
      name: 'plugin.weather_lookup',
      input: '{}',
      output: '',
      isError: false,
      running: false,
    ));

    expect(summary.title, 'used plugin.weather_lookup');
  });

  test('running unknown tool summary displays the actual tool name', () {
    final summary = buildToolLineSummary(RuntimeTool(
      id: 'custom-tool-2',
      name: 'plugin.weather_lookup',
      input: '{}',
      output: '',
      isError: false,
      running: true,
    ));

    expect(summary.title, 'using plugin.weather_lookup');
  });

  testWidgets('completed assistant tool turn without final text keeps summary',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.upsertTool(_tool());
    message.markTurnDone();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(find.textContaining('RAW_TOOL_RESULT', findRichText: true),
        findsNothing);
  });

  test('completed tool turn copy text keeps assistant conversation text', () {
    final message = _completedToolMessage();
    final copyText = formatChatMessageCopyText(message);

    expect(copyText, contains('OLD ASSISTANT ACTIVITY CONTEXT'));
    expect(copyText, contains('FINAL ASSISTANT OUTPUT should be clear'));
    expect(copyText, isNot(contains('RAW_TOOL_RESULT')));
  });

  test(
      'collapsed completed tool turn copy text keeps final assistant output only',
      () {
    final message = _completedWorkedForTranscriptMessage();
    message.collapseInlineText();

    expect(formatChatMessageCopyText(message),
        'FINAL ASSISTANT OUTPUT should be clear');
    expect(formatChatMessageCopyText(message), isNot(contains('Worked for')));
    expect(formatChatMessageCopyText(message),
        isNot(contains('OLD ASSISTANT ACTIVITY CONTEXT')));
    expect(
        formatChatMessageCopyText(message), isNot(contains('RAW_TOOL_RESULT')));
  });

  test('streaming assistant continuation after tool starts new text element',
      () {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('I will inspect the files and ');
    message.upsertTool(_tool(running: true, output: ''));
    message.appendText('summarize the issue.');

    final textElements = message.displayElements
        .where((element) => element.kind == ConversationElementKind.text)
        .toList();

    expect(textElements, hasLength(2));
    expect(textElements.first.text, 'I will inspect the files and ');
    expect(textElements.last.text, 'summarize the issue.');
    expect(formatChatMessageCopyText(message),
        'I will inspect the files and\n\nsummarize the issue.');
  });

  test('new assistant sentence after tool remains a separate text element', () {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('I inspected the files.');
    message.upsertTool(_tool(running: true, output: ''));
    message.appendText('Next I will summarize the issue.');

    final textElements = message.displayElements
        .where((element) => element.kind == ConversationElementKind.text)
        .toList();

    expect(textElements, hasLength(2));
    expect(textElements.first.text, 'I inspected the files.');
    expect(textElements.last.text, 'Next I will summarize the issue.');
  });

  testWidgets('streaming assistant after tool renders in display order',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('I will inspect the files and ');
    message.upsertTool(_tool(running: true, output: ''));
    message.appendText('summarize the issue.');

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(
      find.textContaining('I will inspect the files and'),
      findsOneWidget,
    );
    expect(find.textContaining('summarize the issue.'), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
  });

  testWidgets('running scoped tool turn finalizes to completed summary safely',
      (tester) async {
    final message = ChatMessage.assistant('', turnDone: false);
    message.appendText('Inspecting before tool.');
    message.upsertTool(_tool(
      id: 'tool-finalize',
      running: true,
      output: '',
    ));

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.textContaining('Inspecting before tool.'), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);

    message.upsertTool(_tool(
      id: 'tool-finalize',
      running: false,
      output: 'RAW_TOOL_RESULT should stay hidden after finalize',
    ));
    message.appendText('Final answer after tool.');
    message.markTurnDone();

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pumpAndSettle();

    expect(find.textContaining('Final answer after tool.'), findsOneWidget);
    expect(find.textContaining('RAW_TOOL_RESULT', findRichText: true),
        findsNothing);
  });

  testWidgets(
      'compact conversation keeps latest completed assistant work visible under prompt',
      (tester) async {
    final assistant = _completedToolMessage(
      finalText: 'FINAL ASSISTANT OUTPUT remains visible in compact mode',
    );
    assistant.turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/generated.dart', added: 12, removed: 0),
      ],
    );

    await tester.pumpWidget(
      ConversationSurfaceTestHarness(
        compactAssistantHistory: true,
        messages: [
          ChatMessage.user('Build the generated file.'),
          assistant,
        ],
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Build the generated file.'), findsOneWidget);
    expect(find.textContaining('Worked · tap'), findsNothing);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(
      find.textContaining('FINAL ASSISTANT OUTPUT remains visible'),
      findsOneWidget,
    );
    expect(find.textContaining('RAW_TOOL_RESULT', findRichText: true),
        findsNothing);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
  });

  testWidgets(
      'compact conversation renders all completed assistant final outputs',
      (tester) async {
    final first = _completedToolMessage(finalText: 'FIRST FINAL visible');
    first.turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/first.dart', added: 1, removed: 0),
      ],
    );
    final second = _completedToolMessage(finalText: 'SECOND FINAL visible');
    second.turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/second.dart', added: 2, removed: 0),
      ],
    );

    await tester.pumpWidget(
      ConversationSurfaceTestHarness(
        compactAssistantHistory: true,
        messages: [
          ChatMessage.user('First prompt'),
          first,
          ChatMessage.user('Second prompt'),
          second,
        ],
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('First prompt'), findsOneWidget);
    expect(find.text('Second prompt'), findsOneWidget);
    expect(find.textContaining('Worked · tap'), findsNothing);
    expect(
        find.byKey(const ValueKey('turn-activity-summary')), findsNWidgets(2));
    expect(find.textContaining('FIRST FINAL visible'), findsOneWidget);
    expect(find.textContaining('SECOND FINAL visible'), findsOneWidget);
  });

  testWidgets(
      'compact conversation keeps loaded assistant history visible without prompt owner',
      (tester) async {
    final orphan = _completedToolMessage(finalText: 'ORPHAN FINAL visible');
    orphan.turnSummary = const TurnToolSummary(
      changedFiles: [
        DiffFileSummary(path: 'lib/orphan.dart', added: 3, removed: 0),
      ],
    );

    await tester.pumpWidget(
      ConversationSurfaceTestHarness(
        compactAssistantHistory: true,
        messages: [orphan],
      ),
    );
    await tester.pumpAndSettle();

    expect(find.textContaining('Worked · tap'), findsNothing);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining('ORPHAN FINAL visible'), findsOneWidget);
  });

  testWidgets(
      'completed history replay keeps distinct user prompts after hydration update',
      (tester) async {
    final initialMessages = <ChatMessage>[
      ChatMessage.user(
        'latest user prompt should not replace older prompts',
        id: 'user-latest',
        seq: 5,
        startedAt: DateTime(2026, 7, 15, 12, 4),
      ),
      ChatMessage.assistant(
        'latest assistant response',
        id: 'assistant-latest',
        seq: 6,
        startedAt: DateTime(2026, 7, 15, 12, 5),
      ),
    ];

    await tester.pumpWidget(ConversationSurfaceTestHarness(
      messages: initialMessages,
      completedHistoryReplay: true,
    ));
    await tester.pumpAndSettle();

    final hydratedMessages = <ChatMessage>[
      ChatMessage.user(
        'first user prompt from history',
        id: 'user-first',
        seq: 1,
        startedAt: DateTime(2026, 7, 15, 12),
      ),
      ChatMessage.assistant(
        'first assistant response',
        id: 'assistant-first',
        seq: 2,
        startedAt: DateTime(2026, 7, 15, 12, 1),
      ),
      ChatMessage.user(
        'second user prompt from history',
        id: 'user-second',
        seq: 3,
        startedAt: DateTime(2026, 7, 15, 12, 2),
      ),
      ChatMessage.assistant(
        'second assistant response',
        id: 'assistant-second',
        seq: 4,
        startedAt: DateTime(2026, 7, 15, 12, 3),
      ),
      ChatMessage.user(
        'latest user prompt should not replace older prompts',
        id: 'user-latest',
        seq: 5,
        startedAt: DateTime(2026, 7, 15, 12, 4),
      ),
      ChatMessage.assistant(
        'latest assistant response',
        id: 'assistant-latest',
        seq: 6,
        startedAt: DateTime(2026, 7, 15, 12, 5),
      ),
    ];

    await tester.pumpWidget(ConversationSurfaceTestHarness(
      messages: hydratedMessages,
      completedHistoryReplay: true,
    ));
    await tester.pumpAndSettle();

    expect(find.text('first user prompt from history'), findsOneWidget);
    expect(find.text('second user prompt from history'), findsOneWidget);
    expect(
      find.text('latest user prompt should not replace older prompts'),
      findsOneWidget,
    );
  });
}
