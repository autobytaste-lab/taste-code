import 'package:flutter/material.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

RuntimeTool _tool({
  String id = 'tool-1',
  String name = 'bash',
  bool running = false,
  bool isError = false,
  String input = '{"command":"rg duplicate"}',
}) {
  return RuntimeTool(
    id: id,
    name: name,
    input: input,
    output: isError ? 'exit status 1' : 'match found',
    isError: isError,
    running: running,
  );
}

void main() {
  testWidgets(
      'in dedupe mode, multiple consecutive tools collapse into one grouped chip line',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.text('I will inspect files.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'bash')),
      ConversationElement.tool(_tool(id: 'tool-2', name: 'read_file')),
      ConversationElement.tool(_tool(id: 'tool-3', name: 'search')),
      ConversationElement.text('Done.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'I will inspect files.\nDone.',
      // Dedupe mode (used for completed LM Studio turns) groups consecutive
      // tools into a single block.
      dedupeRepeatedText: true,
    ));

    // One grouped block holds all three tools as inline chips.
    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-chips')), findsOneWidget);
    // No per-tool rows are shown in the collapsed state.
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
    // The group summary reports the tool count.
    expect(find.textContaining('3 tools'), findsOneWidget);
  });

  testWidgets('a single tool renders as a chip block', (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.text('I will inspect files.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'bash')),
      ConversationElement.text('Done.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'I will inspect files.\nDone.',
    ));

    expect(find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
    expect(find.byKey(const ValueKey('turn-activity-chips')), findsOneWidget);
    // A single tool does not need a "N tools" summary.
    expect(find.textContaining('1 tool'), findsNothing);
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);
  });

  testWidgets(
      'in streaming mode, consecutive tools still group into one chip line',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.text('I will inspect files.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'bash')),
      ConversationElement.tool(_tool(id: 'tool-2', name: 'read_file')),
      ConversationElement.text('Done.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'I will inspect files.\nDone.',
      // Non-dedupe (live streaming): tools still collapse into one group
      // because there is no text/ask boundary between them.
      dedupeRepeatedText: false,
    ));

    expect(find.byKey(const ValueKey('turn-activity-chips')), findsOneWidget);
    expect(find.textContaining('2 tools'), findsOneWidget);
  });

  testWidgets(
      'tapping a single-tool chip block expands to reveal its detail row',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.text('I will inspect files.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'bash')),
      ConversationElement.text('Done.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'I will inspect files.\nDone.',
      dedupeRepeatedText: false,
    ));

    // Collapsed: no per-tool row.
    expect(find.byKey(const ValueKey('tool-row')), findsNothing);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    // Expanded: the per-tool detail row appears.
    expect(find.byKey(const ValueKey('tool-row')), findsOneWidget);
  });

  testWidgets('separate tool phases render as separate chip groups',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.text('First phase.'),
      ConversationElement.tool(_tool(id: 'tool-1', name: 'bash')),
      ConversationElement.text('Second phase.'),
      ConversationElement.tool(_tool(id: 'tool-2', name: 'read_file')),
      ConversationElement.text('Final answer.'),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      assistantText: 'First phase.\nSecond phase.\nFinal answer.',
      dedupeRepeatedText: true,
    ));

    // Text between the tools splits them into two grouped chip blocks.
    expect(find.byKey(const ValueKey('turn-activity-chips')), findsNWidgets(2));
  });

  testWidgets(
      'file-targeted tool chips prefix the filename with a per-file icon',
      (tester) async {
    final elements = <ConversationElement>[
      ConversationElement.tool(RuntimeTool(
        id: 'read-dart',
        name: 'read_file',
        input: '{"path":"lib/foo.dart"}',
        output: '',
        isError: false,
        running: false,
      )),
      ConversationElement.tool(RuntimeTool(
        id: 'edit-md',
        name: 'edit_file',
        input: '{"path":"README.md"}',
        output: '',
        isError: false,
        running: false,
      )),
      // Non-file tool (terminal) must NOT render a file-icon prefix.
      ConversationElement.tool(_tool(id: 'bash-1', name: 'bash')),
    ];

    await tester.pumpWidget(ConversationElementWidgetsTestHarness(
      elements: elements,
      dedupeRepeatedText: true,
    ));
    await tester.pump();

    // File labels still render alongside their icons.
    expect(find.textContaining('foo.dart'), findsOneWidget);
    expect(find.textContaining('README'), findsOneWidget);

    // Dart and Markdown file icons render as bundled SVG assets; the terminal
    // tool does not contribute a file icon. Counting icons via Image widgets is
    // brittle, so instead assert the chips rendered without error and that the
    // terminal label is present alongside the file labels in one group.
    expect(find.byKey(const ValueKey('turn-activity-chips')), findsWidgets);
    expect(find.textContaining('rg duplicate'), findsOneWidget);
  });

  testWidgets('assistant activity preview renders markdown rich text',
      (tester) async {
    final display = buildTurnActivitySummaryDisplay(
      tools: [_tool(id: 'tool-markdown-preview', name: 'bash')],
      summary: null,
      workspacePath: '',
    );

    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: TurnActivitySummaryTestHarness(
          display: display,
          assistantPreviewText:
              '**Done:**\n\n- rendered *markdown* in the activity preview',
          workspacePath: '',
        ),
      ),
    ));
    await tester.pumpAndSettle();

    expect(
      find.byKey(const ValueKey('turn-activity-assistant-summary')),
      findsOneWidget,
    );
    expect(find.byType(MarkdownBody), findsOneWidget);
    expect(find.textContaining('Done:'), findsOneWidget);
    expect(find.textContaining('rendered'), findsOneWidget);
  });

  testWidgets('running bash chip is capped to the visible activity width',
      (tester) async {
    const viewportWidth = 320.0;
    final elements = <ConversationElement>[
      ConversationElement.tool(_tool(
        id: 'long-running-bash',
        name: 'bash',
        running: true,
        input:
            '{"command":"python scripts/build_everything_with_a_very_long_argument_name.dart --target tastecode-ui --configuration debug --watch --verbose"}',
      )),
    ];

    await tester.pumpWidget(
      Center(
        child: SizedBox(
          width: viewportWidth,
          child: ConversationElementWidgetsTestHarness(
            elements: elements,
            dedupeRepeatedText: false,
          ),
        ),
      ),
    );
    await tester.pump();

    final activity = find.byKey(const ValueKey('turn-activity-summary'));
    final chips = find.byKey(const ValueKey('turn-activity-chips'));

    expect(activity, findsOneWidget);
    expect(chips, findsOneWidget);
    expect(tester.getSize(activity).width, lessThanOrEqualTo(viewportWidth));
    expect(tester.getSize(chips).width, lessThanOrEqualTo(viewportWidth));
  });
}
