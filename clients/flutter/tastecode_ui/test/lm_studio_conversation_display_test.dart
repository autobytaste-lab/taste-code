import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeTool _tool({
  String id = 'tool-1',
  String name = 'bash',
  bool running = false,
  bool isError = false,
}) {
  return RuntimeTool(
    id: id,
    name: name,
    input: '{"command":"rg duplicate"}',
    output: isError ? 'exit status 1' : 'match found',
    isError: isError,
    running: running,
  );
}

Finder _compactReasoningPreview(String text) {
  return find.byWidgetPredicate(
    (widget) =>
        widget is Text &&
        (widget.data?.contains(text) ?? false) &&
        widget.maxLines == 1 &&
        widget.overflow == TextOverflow.ellipsis,
  );
}

void main() {
  test('LM Studio final output does not duplicate already visible suffix', () {
    const planningText = 'I will inspect the workspace first.';
    const finalText = 'The final answer is ready.';
    final message = ChatMessage.assistant(
      '',
      turnDone: false,
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );
    message.appendText(planningText);
    message.upsertTool(_tool(id: 'tool-1', name: 'settings_json'));
    message.appendText(finalText);

    final outputToInsert = finalAssistantOutputToInsert(
      message,
      '$planningText\n$finalText',
    );

    expect(outputToInsert, isEmpty);
    expect(
      visibleLMStudioAssistantTextBlocks(message.displayElements),
      contains(finalText),
    );
  });

  test('LM Studio final output appends genuinely missing suffix', () {
    const planningText = 'I will inspect the workspace first.';
    const streamedFinalText = 'The final answer is ready.';
    const missingFinalText = 'One more concluding sentence.';
    final message = ChatMessage.assistant(
      '',
      turnDone: false,
      conversationDisplayMode: ConversationDisplayMode.lmstudio,
    );
    message.appendText(planningText);
    message.upsertTool(_tool(id: 'tool-1', name: 'settings_json'));
    message.appendText(streamedFinalText);

    final outputToInsert = finalAssistantOutputToInsert(
      message,
      '$planningText\n$streamedFinalText\n$missingFinalText',
    );

    expect(outputToInsert, missingFinalText);
  });

  testWidgets('LM Studio renderer hides assistant text before inline tools',
      (tester) async {
    const intro = 'I will inspect the workspace before making changes.';
    const finalText = 'The issue is caused by repeated final output.';
    final elements = <ConversationElement>[
      ConversationElement.text(intro),
      ConversationElement.tool(_tool()),
      ConversationElement.text(finalText),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: '$intro\n$finalText',
      dedupeRepeatedText: true,
      suppressAssistantText: true,
    ));

    expect(find.textContaining(intro), findsNothing);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining(finalText), findsNothing);
  });

  testWidgets('LM Studio renderer hides repeated assistant text after tools',
      (tester) async {
    const repeated = 'I will inspect the workspace before making changes.';
    const finalText = 'The issue is caused by repeated final output.';
    final elements = <ConversationElement>[
      ConversationElement.text(repeated),
      ConversationElement.tool(_tool()),
      ConversationElement.text('$repeated\n$finalText'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: '$repeated\n$finalText',
      dedupeRepeatedText: true,
      suppressAssistantText: true,
    ));

    expect(find.textContaining(repeated), findsNothing);
    expect(find.textContaining(finalText), findsNothing);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
  });

  testWidgets('LM Studio renderer shows separate reasoning phases',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.reasoning('I compare the available files.'),
      ConversationElement.tool(_tool()),
      ConversationElement.reasoning('I inspect the command result.'),
      ConversationElement.text('The duplicate display is fixed.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'The duplicate display is fixed.',
      dedupeRepeatedText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
    ));

    expect(find.text('Reasoning'), findsNothing);
    expect(
        find.textContaining('I compare the available files.'), findsOneWidget);
    expect(
        find.textContaining('I inspect the command result.'), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(
        find.textContaining('The duplicate display is fixed.'), findsNothing);
  });

  testWidgets('assistant conversation message renders DeepSeek reasoning',
      (tester) async {
    final message = ChatMessage.assistant(
      'The final answer is ready.',
      conversationDisplayMode: ConversationDisplayMode.codex,
      reasoningText: 'I compare the available options before answering.',
    );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));

    expect(
        find.textContaining(
            'I compare the available options before answering.'),
        findsOneWidget);
    expect(find.textContaining('The final answer is ready.'), findsOneWidget);
  });
  testWidgets('LM Studio latest turn summary shows assistant preview',
      (tester) async {
    const planningText = 'I will inspect the workspace first.';
    const finalText = 'The duplicate display is fixed.';
    final elements = <ConversationElement>[
      ConversationElement.text(planningText),
      ConversationElement.reasoning('I compare the available files.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'settings_json')),
      ConversationElement.reasoning('I inspect the command result.'),
      ConversationElement.tool(_tool(id: 'tool-2', name: 'search_browser')),
      ConversationElement.text(finalText),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: '$planningText\n\n$finalText',
      assistantSummaryText: '$planningText\n\n$finalText',
      dedupeRepeatedText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
      showAssistantTextInTurnSummary: true,
    ));

    expect(
        find.byKey(const ValueKey('turn-activity-summary')), findsNWidgets(2));
    expect(find.byKey(const ValueKey('turn-activity-assistant-summary')),
        findsOneWidget);
    expect(find.text(finalText), findsOneWidget);
    expect(find.textContaining(planningText), findsNothing);
  });

  testWidgets('LM Studio completed tool turn hides unfinished assignment text',
      (tester) async {
    const planningText = 'I will inspect the workspace first.';
    final elements = <ConversationElement>[
      ConversationElement.text(planningText),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'settings_json')),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: planningText,
      assistantSummaryText: planningText,
      dedupeRepeatedText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
      showAssistantTextInTurnSummary: true,
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-assistant-summary')),
        findsNothing);
    expect(find.textContaining(planningText), findsNothing);
  });

  testWidgets('LM Studio completed text-only turn shows assistant summary',
      (tester) async {
    const finalText = 'The direct answer is ready.';
    final elements = <ConversationElement>[
      ConversationElement.text(finalText),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: finalText,
      dedupeRepeatedText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
      showAssistantTextInTurnSummary: true,
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsNothing);
    expect(find.byKey(const ValueKey('turn-activity-assistant-summary')),
        findsOneWidget);
    expect(find.text(finalText), findsOneWidget);
  });

  testWidgets('LM Studio streaming turn summary hides assistant preview',
      (tester) async {
    const finalText = 'The duplicate display is fixed.';
    final elements = <ConversationElement>[
      ConversationElement.reasoning('I compare the available files.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'settings_json')),
      ConversationElement.text(finalText),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: finalText,
      assistantSummaryText: finalText,
      selectableText: false,
      dedupeRepeatedText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
      showAssistantTextInTurnSummary: true,
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-assistant-summary')),
        findsNothing);
    expect(find.text(finalText), findsNothing);
  });

  testWidgets('LM Studio streaming text-only turn hides assistant summary',
      (tester) async {
    const finalText = 'The direct answer is still streaming.';
    final elements = <ConversationElement>[
      ConversationElement.text(finalText),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: finalText,
      selectableText: false,
      dedupeRepeatedText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
      showAssistantTextInTurnSummary: true,
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsNothing);
    expect(find.byKey(const ValueKey('turn-activity-assistant-summary')),
        findsNothing);
    expect(find.text(finalText), findsNothing);
  });

  testWidgets('LM Studio renderer shows final answer after tools',
      (tester) async {
    const planningText = 'I will inspect the workspace first.';
    const finalText = 'The final answer is ready.';
    final elements = <ConversationElement>[
      ConversationElement.text(planningText),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'settings_json')),
      ConversationElement.text(finalText),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: '$planningText\n\n$finalText',
      dedupeRepeatedText: true,
      renderReasoningBlocks: true,
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining(planningText), findsOneWidget);
    expect(find.text(finalText), findsOneWidget);
  });

  testWidgets('LM Studio reasoning is compact by default', (tester) async {
    const reasoning = 'I compare options.\nThen inspect files.';
    final elements = <ConversationElement>[
      ConversationElement.reasoning(reasoning),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      selectableText: false,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
    ));

    const reasoningBodyColor = Color(0xffaeb9c2);
    final label = tester.widget<Text>(find.text('Reasoning'));
    expect(label.style?.fontSize, tcToolCallFontSize);
    expect(label.style?.color, reasoningBodyColor);
    expect(find.text('streaming'), findsNothing);
    expect(find.textContaining('chars'), findsNothing);
    expect(find.byIcon(Icons.psychology_alt_outlined), findsNothing);
    expect(find.byType(ShaderMask), findsOneWidget);
    final compactBody =
        tester.widget<Text>(_compactReasoningPreview('I compare options.'));
    expect(compactBody.style?.color, reasoningBodyColor);
    expect(compactBody.style?.fontSize, tcToolCallFontSize);
    expect(compactBody.maxLines, 1);
    expect(compactBody.softWrap, isFalse);
    expect(compactBody.overflow, TextOverflow.ellipsis);
    expect(find.textContaining('Then inspect files.'), findsOneWidget);

    await tester.tap(find.text('Reasoning'));
    await tester.pump(const Duration(milliseconds: 200));

    expect(find.byType(SelectableText), findsOneWidget);
    expect(_compactReasoningPreview('I compare options.'), findsNothing);
    final body = tester.widget<SelectableText>(find.byType(SelectableText));
    expect(body.style?.color, reasoningBodyColor);
    expect(body.style?.fontSize, tcToolCallFontSize);
    expect(find.textContaining('I compare options.'), findsOneWidget);
    expect(find.textContaining('Then inspect files.'), findsOneWidget);
  });

  testWidgets('LM Studio hides reasoning header label after streaming',
      (tester) async {
    const reasoning = 'I compare options.\nThen inspect files.';
    final elements = <ConversationElement>[
      ConversationElement.reasoning(reasoning),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      selectableText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
    ));

    expect(find.text('Reasoning'), findsNothing);
    expect(find.text('streaming'), findsNothing);
    expect(find.textContaining('chars'), findsNothing);
    expect(find.byType(ShaderMask), findsNothing);
    expect(find.textContaining('I compare options.'), findsOneWidget);
  });

  testWidgets('LM Studio reasoning normalizes empty streamed chars',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.reasoning(
          '  I compare   options.  \n\n\n   \nThen   inspect files.   \u200B'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
    ));

    expect(find.textContaining('chars'), findsNothing);
    expect(find.textContaining('I compare options.'), findsOneWidget);

    await tester.tap(find.textContaining('I compare options.'));
    await tester.pumpAndSettle();

    expect(find.byType(SelectableText), findsOneWidget);
    expect(_compactReasoningPreview('I compare options.'), findsNothing);
    expect(find.textContaining('I compare options.'), findsOneWidget);
    expect(find.textContaining('Then inspect files.'), findsOneWidget);
  });

  testWidgets('local provider tool summary hides details in light mode',
      (tester) async {
    const prompt =
        'first local provider tool argument line\nsecond local provider tool argument line\nthird local provider tool argument line';
    final tool = RuntimeTool(
      id: 'local-tool-1',
      name: 'settings_json',
      input: jsonEncode({
        'prompt': prompt,
        'target': 'local provider display',
      }),
      output: 'success',
      isError: false,
      running: false,
    );
    final display = buildTurnActivitySummaryDisplay(
      tools: [tool],
      summary: null,
      workspacePath: '',
    );

    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: SizedBox(
          width: 360,
          child: TurnActivitySummaryTestHarness(display: display),
        ),
      ),
    ));

    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(find.textContaining('first local provider tool argument line'),
        findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(find.textContaining('first local provider tool argument line'),
        findsNothing);
  });

  testWidgets('LM Studio flow keeps one row for consecutive tool calls',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.reasoning('I decide which files to inspect.'),
      ConversationElement.text(
          'I will inspect the workspace before making changes.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'settings_json')),
      ConversationElement.text('I will run one more command.'),
      ConversationElement.tool(_tool(id: 'tool-2', name: 'search_browser')),
      ConversationElement.reasoning('The commands finished.'),
      ConversationElement.text('The final answer is ready.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'The final answer is ready.',
      dedupeRepeatedText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-chips')), findsOneWidget);
    expect(find.textContaining('I will inspect the workspace'), findsNothing);
    expect(find.textContaining('I will run one more command.'), findsNothing);
    expect(find.textContaining('The commands finished.'), findsOneWidget);
    expect(find.textContaining('The final answer is ready.'), findsNothing);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
  });

  testWidgets('LM Studio groups tools after reasoning despite empty reasoning',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.reasoning('I decide which commands to run.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'settings_json')),
      ConversationElement.reasoning('   \n\n\u200B  '),
      ConversationElement.tool(_tool(id: 'tool-2', name: 'search_browser')),
      ConversationElement.text('The final answer is ready.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'The final answer is ready.',
      dedupeRepeatedText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
    ));

    final reasoningFinder =
        find.textContaining('I decide which commands to run.');
    final summaryFinder = find.byKey(const ValueKey('turn-activity-summary'));

    expect(find.text('Reasoning'), findsNothing);
    expect(reasoningFinder, findsOneWidget);
    expect(summaryFinder, findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-chips')), findsOneWidget);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(tester.getTopLeft(reasoningFinder).dy,
        lessThan(tester.getTopLeft(summaryFinder).dy));

    await tester.tap(summaryFinder);
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
  });

  testWidgets('LM Studio keeps separate tool phases in one turn',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.reasoning('I plan the first check.'),
      ConversationElement.text('I will inspect project settings.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'settings_json')),
      ConversationElement.tool(_tool(id: 'tool-2', name: 'read_file')),
      ConversationElement.reasoning('I plan the follow-up check.'),
      ConversationElement.text('I will search for the UI renderer.'),
      ConversationElement.tool(_tool(id: 'tool-3', name: 'search_browser')),
      ConversationElement.text('The final answer is ready.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'The final answer is ready.',
      dedupeRepeatedText: true,
      suppressAssistantText: true,
      renderReasoningBlocks: true,
    ));

    expect(
        find.byKey(const ValueKey('turn-activity-summary')), findsNWidgets(2));
    expect(
        find.textContaining('I will inspect project settings.'), findsNothing);
    expect(find.textContaining('I will search for the UI renderer.'),
        findsNothing);
    expect(find.textContaining('The final answer is ready.'), findsNothing);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
  });

  testWidgets('consecutive tools render as one grouped chip line',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.text('I will inspect files.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'bash')),
      ConversationElement.tool(_tool(id: 'tool-2', name: 'read_file')),
      ConversationElement.text('I found the issue.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'I will inspect files.\nI found the issue.',
      dedupeRepeatedText: true,
    ));

    // Both tools collapse into a single grouped block rendered as inline
    // chips on one wrapping line, rather than stacked per-tool rows.
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-chips')), findsOneWidget);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    expect(find.textContaining('2 tools'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    // With dedupe mode, expanded details stay suppressed.
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
  });

  testWidgets('failed tool loop stays compact and expandable', (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.text('I will run the command.'),
      ConversationElement.tool(_tool(isError: true)),
      ConversationElement.text('The command failed.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'I will run the command.\nThe command failed.',
      dedupeRepeatedText: true,
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.textContaining('failed'), findsWidgets);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
  });
}
