import 'dart:io' as io;
import 'dart:convert';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

Duration _assistantRevealSettleDuration(int textLength) {
  return assistantRevealProfileForTextLength(textLength).duration +
      const Duration(milliseconds: 1);
}

void main() {
  setUp(clearAssistantRevealMemoryForTest);

  testWidgets('hydrating empty conversation paints stable background',
      (tester) async {
    await tester.pumpWidget(
      const ConversationSurfaceTestHarness(
        messages: [],
        hydrating: true,
      ),
    );

    final statusContainer = tester.widget<Container>(
      find
          .ancestor(
            of: find.text('Loading conversation details…'),
            matching: find.byType(Container),
          )
          .first,
    );
    expect(statusContainer.color, isNot(equals(const Color(0xffffffff))));
    expect(find.text('Loading conversation details…'), findsOneWidget);
  });

  testWidgets('running empty conversation paints stable loading background',
      (tester) async {
    await tester.pumpWidget(
      const ConversationSurfaceTestHarness(
        messages: [],
        running: true,
      ),
    );

    final statusContainer = tester.widget<Container>(
      find
          .ancestor(
            of: find.text('Loading conversation details…'),
            matching: find.byType(Container),
          )
          .first,
    );
    expect(statusContainer.color, isNot(equals(const Color(0xffffffff))));
    expect(find.text('Loading conversation details…'), findsOneWidget);
    expect(find.text('Start a TasteCode turn or run a slash command.'),
        findsNothing);
  });

  testWidgets(
      'scrolling near top requests older running activity once per cursor',
      (tester) async {
    final messages = <ChatMessage>[
      for (var i = 0; i < 24; i++)
        ChatMessage.user(
          'message $i\n${'filler line\n' * 4}',
          startedAt: DateTime(2026, 1, 1, 0, i),
        ),
      ChatMessage.assistant(
        'running response\n${'activity visible\n' * 4}',
        turnDone: false,
        startedAt: DateTime(2026, 1, 1, 1),
      )..setPagedActivity(PagedActivityState(
          items: [ConversationElement.text('newest activity')],
          itemIds: {'activity-20'},
          hasOlderActivity: true,
          olderActivityCursor: 'before:20',
        )),
    ];
    var loadCount = 0;

    await tester.pumpWidget(
      ConversationSurfaceTestHarness(
        messages: messages,
        running: true,
        onLoadOlderActivity: () => loadCount += 1,
      ),
    );
    await tester.pumpAndSettle();

    final list = tester.widget<ListView>(find.byType(ListView));
    final controller = list.controller!;
    expect(controller.hasClients, isTrue);
    controller.jumpTo(controller.position.maxScrollExtent);
    await tester.pump();
    expect(loadCount, 0);

    controller.jumpTo(controller.position.minScrollExtent);
    await tester.pump();
    expect(loadCount, 1);

    controller.jumpTo(controller.position.minScrollExtent);
    await tester.pump();
    expect(loadCount, 1);
  });

  testWidgets('inspect user message renders compact text without full prompt',
      (tester) async {
    const fullInspectPrompt = '''
Update the selected browser preview element:

User request:
Make this primary.

Selected browser element context:
- Selector: #save-button
- Text: Save changes
''';

    await tester.pumpWidget(
      ConversationMessageTestHarness(
        message: ChatMessage.user('Inspect Save project'),
      ),
    );

    expect(find.text('Inspect Save project'), findsOneWidget);
    expect(
        find.textContaining('Selected browser element context'), findsNothing);
    expect(find.textContaining(fullInspectPrompt), findsNothing);
  });

  testWidgets('AutoByTaste workflow prompt renders as compact chip',
      (tester) async {
    const rawWorkflowPrompt =
        '/AutoByTaste Build a focused roadmap for the selected project';

    await tester.pumpWidget(
      ConversationMessageTestHarness(
        message: ChatMessage.user(rawWorkflowPrompt),
      ),
    );

    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text(rawWorkflowPrompt), findsNothing);
    expect(find.byIcon(Icons.bolt_outlined), findsOneWidget);
  });

  testWidgets(
      'markdown-formatted assistant text renders without dark background panel',
      (tester) async {
    const panelKey = ValueKey('conversation-markdown-dark-background');

    Widget build(String text) {
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: text,
            selectable: true,
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Plain assistant response.'));
    expect(find.byKey(panelKey), findsNothing);

    await tester.pumpWidget(build('## Heading\n\n- item one\n- item two'));
    await tester.pump();

    expect(find.byKey(panelKey), findsNothing);
    expect(find.text('Heading'), findsOneWidget);
    expect(find.text('item one'), findsOneWidget);
  });

  testWidgets('vLLM chat-completion markdown chunk renders as rich text',
      (tester) async {
    final event = RuntimeEvent.fromSseFrame(
      'data: ${jsonEncode({
            'id': 'chatcmpl-markdown',
            'object': 'chat.completion.chunk',
            'choices': [
              {
                'index': 0,
                'delta': {
                  'role': 'assistant',
                  'content': '## vLLM Markdown\n\n- rich item',
                },
                'finish_reason': null,
              },
            ],
          })}',
    );

    expect(event.type, 'text');

    await tester.pumpWidget(
      MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: event.text,
            selectable: true,
          ),
        ),
      ),
    );
    await tester.pump();

    expect(find.text('vLLM Markdown'), findsOneWidget);
    expect(find.text('rich item'), findsOneWidget);
    expect(find.textContaining('## vLLM Markdown'), findsNothing);
  });

  testWidgets('inline markdown artifact preview uses transparent container',
      (tester) async {
    final workspace = io.Directory(
      '${io.Directory.current.path}/.dart_tool/test_markdown_preview',
    );
    if (workspace.existsSync()) {
      workspace.deleteSync(recursive: true);
    }
    workspace.createSync(recursive: true);
    addTearDown(() {
      if (workspace.existsSync()) {
        workspace.deleteSync(recursive: true);
      }
    });
    final docs = io.Directory('${workspace.path}/docs')..createSync();
    final markdownFile = io.File('${docs.path}/preview.md')
      ..writeAsStringSync('# Artifact preview\n\nPreview body.');

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        workspacePath: workspace.path,
        elements: [
          ConversationElement.text(
            'Created ${markdownFile.path} for review.',
          ),
        ],
      ),
    );
    await tester.pump();
    await tester.pump();

    final containerFinder =
        find.byKey(const ValueKey('inline-markdown-artifact-dark-container'));
    expect(containerFinder, findsOneWidget);
    final container = tester.widget<Container>(containerFinder);
    final containerDecoration = container.decoration as BoxDecoration;
    expect(containerDecoration.color, Colors.transparent);

    final headerFinder =
        find.byKey(const ValueKey('inline-markdown-artifact-dark-header'));
    expect(headerFinder, findsOneWidget);
    expect(tester.widget<Material>(headerFinder).color, Colors.transparent);
    expect(find.text('Artifact preview'), findsNothing);
    expect(find.byIcon(Icons.expand_more), findsOneWidget);

    await tester.tap(headerFinder);
    await tester.pumpAndSettle();

    expect(find.byIcon(Icons.expand_less), findsOneWidget);
    expect(find.text('Artifact preview'), findsOneWidget);
  });

  testWidgets('streaming assistant placeholder shows Thinking shimmer',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: 'Starting an incomplete thought',
            selectable: false,
          ),
        ),
      ),
    );

    expect(find.textContaining('Thinking', findRichText: true), findsOneWidget);
    expect(find.text('Writing…'), findsNothing);
    expect(find.byType(ShaderMask), findsOneWidget);
  });

  testWidgets(
      'reasoning block suppresses duplicate streaming text Thinking shimmer',
      (tester) async {
    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        selectableText: false,
        renderReasoningBlocks: true,
        elements: [
          ConversationElement.text('<think>'),
          ConversationElement.reasoning('Inspect the workspace first.'),
        ],
      ),
    );
    await tester.pump();

    expect(find.byKey(const ValueKey('reasoning-block')), findsOneWidget);
    expect(find.text('Thinking'), findsOneWidget);
  });

  testWidgets(
      'active vLLM reasoning suppresses following dangling think placeholder',
      (tester) async {
    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        selectableText: false,
        renderReasoningBlocks: true,
        assistantText: '<think',
        elements: [
          ConversationElement.reasoning('Inspect the workspace first.'),
          ConversationElement.text('<think'),
        ],
      ),
    );
    await tester.pump();

    expect(find.byKey(const ValueKey('reasoning-block')), findsOneWidget);
    expect(find.textContaining('<think', findRichText: true), findsNothing);
    expect(find.byType(ShaderMask), findsNothing);
  });

  testWidgets(
      'active vLLM reasoning message suppresses duplicate dangling think shimmer',
      (tester) async {
    final message = ChatMessage.assistant(
      '',
      turnDone: false,
      conversationDisplayMode: ConversationDisplayMode.vllm,
    )
      ..appendReasoning('Inspect the workspace first.')
      ..appendText('<think');

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump();

    expect(find.byKey(const ValueKey('reasoning-block')), findsOneWidget);
    final thinkingFinder = find.text('Thinking');
    expect(thinkingFinder, findsOneWidget);
    expect(find.textContaining('<think', findRichText: true), findsNothing);
    expect(find.byType(ShaderMask), findsOneWidget);
  });

  testWidgets('AssistantBlurryReveal starts blurred and settles sharp',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('stream-1'),
            textLength: 80,
            isStreaming: true,
            child: Text('hello assistant'),
          ),
        ),
      ),
    );

    ImageFiltered filter() => tester.widget<ImageFiltered>(
          find.descendant(
            of: find.byType(AssistantBlurryReveal),
            matching: find.byType(ImageFiltered),
          ),
        );

    expect(filter().imageFilter, isA<ui.ImageFilter>());
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, lessThan(1));
    expect(assistantRevealProfileForTextLength(80).duration,
        greaterThan(const Duration(milliseconds: 500)));

    const midRevealSample = Duration(milliseconds: 300);
    await tester.pump(midRevealSample);
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, lessThan(1));

    await tester.pump(_assistantRevealSettleDuration(80) - midRevealSample);

    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });

  testWidgets('AssistantBlurryReveal restarts when reveal key changes',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('stream-1'),
            textLength: 80,
            isStreaming: true,
            child: Text('hello assistant'),
          ),
        ),
      ),
    );
    await tester.pump(_assistantRevealSettleDuration(120));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('stream-2'),
            textLength: 90,
            isStreaming: true,
            child: Text('hello assistant again'),
          ),
        ),
      ),
    );

    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, lessThan(1));
  });
  testWidgets(
      'AssistantBlurryReveal keeps artifact widgets outside caller control',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: Column(
            children: [
              AssistantBlurryReveal(
                revealKey: ValueKey('assistant-text'),
                textLength: 30,
                isStreaming: true,
                child: Text('assistant text'),
              ),
              Text('artifact preview outside reveal'),
            ],
          ),
        ),
      ),
    );

    final revealFinder = find.byType(AssistantBlurryReveal);
    expect(revealFinder, findsOneWidget);
    expect(
      find.descendant(of: revealFinder, matching: find.text('assistant text')),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: revealFinder,
        matching: find.text('artifact preview outside reveal'),
      ),
      findsNothing,
    );
  });

  testWidgets('AssistantBlurryReveal accepts final selectable markdown profile',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('final-markdown'),
            textLength: 28,
            isStreaming: false,
            child: SelectableText('final assistant markdown'),
          ),
        ),
      ),
    );

    expect(find.byType(AssistantBlurryReveal), findsOneWidget);
    expect(find.text('final assistant markdown'), findsOneWidget);
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
    expect(
      find.descendant(
        of: find.byType(AssistantBlurryReveal),
        matching: find.byType(ImageFiltered),
      ),
      findsNothing,
    );
  });

  testWidgets('completed assistant reveal does not restart for same reveal key',
      (tester) async {
    Widget build(String label) {
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: Column(
            children: [
              Text(label),
              const AssistantBlurryReveal(
                revealKey: ValueKey('final-same-text'),
                textLength: 120,
                isStreaming: false,
                child: Text('completed assistant text'),
              ),
            ],
          ),
        ),
      );
    }

    await tester.pumpWidget(build('first'));
    await tester.pump(_assistantRevealSettleDuration(80));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(build('second'));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });

  testWidgets('streaming assistant reveal stays sharp after remount',
      (tester) async {
    const revealKey = ValueKey('running-conversation-message');

    Widget buildReveal() {
      return const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: revealKey,
            textLength: 80,
            isStreaming: true,
            child: Text('running assistant response'),
          ),
        ),
      );
    }

    Opacity revealOpacity() => tester.widget<Opacity>(
          find.descendant(
            of: find.byType(AssistantBlurryReveal),
            matching: find.byKey(
              const ValueKey('assistant-blurry-reveal-opacity'),
            ),
          ),
        );

    await tester.pumpWidget(buildReveal());
    await tester.pump(_assistantRevealSettleDuration(80));
    expect(revealOpacity().opacity, 1);

    await tester.pumpWidget(const SizedBox.shrink());
    await tester.pumpWidget(buildReveal());

    expect(revealOpacity().opacity, 1);
    expect(
      find.descendant(
        of: find.byType(AssistantBlurryReveal),
        matching: find.byType(ImageFiltered),
      ),
      findsNothing,
    );
  });

  testWidgets('streaming word reveal stays complete after conversation remount',
      (tester) async {
    Widget buildConversationText() {
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: ConversationElementWidgetsTestHarness(
            selectableText: false,
            elements: [
              ConversationElement.text(
                'Running assistant response is visible after switching away.',
              ),
            ],
          ),
        ),
      );
    }

    await tester.pumpWidget(buildConversationText());
    await tester.pump(const Duration(seconds: 2));
    expect(
      find.textContaining('switching away.', findRichText: true),
      findsOneWidget,
    );

    await tester.pumpWidget(const SizedBox.shrink());
    await tester.pumpWidget(buildConversationText());

    expect(
      find.textContaining('switching away.', findRichText: true),
      findsOneWidget,
    );
  });

  testWidgets('assistant id hydration does not restart active reveal',
      (tester) async {
    final startedAt = DateTime(2025, 1, 1, 12);
    final message = ChatMessage.assistant(
      'Complete assistant response.\n\n',
      turnDone: false,
      startedAt: startedAt,
    );

    Opacity revealOpacity() => tester.widget<Opacity>(
          find.descendant(
            of: find.byType(AssistantBlurryReveal),
            matching: find.byKey(
              const ValueKey('assistant-blurry-reveal-opacity'),
            ),
          ),
        );

    await tester.pumpWidget(ConversationMessageTestHarness(message: message));
    await tester.pump(_assistantRevealSettleDuration(message.text.length));
    expect(revealOpacity().opacity, 1);

    message.id = 'msg-hydrated-after-first-paint';
    message.seq = 42;
    await tester.pumpWidget(ConversationMessageTestHarness(message: message));

    expect(revealOpacity().opacity, 1);
    expect(
      find.textContaining('Complete assistant response.', findRichText: true),
      findsOneWidget,
    );
  });

  testWidgets('streaming assistant text uses a single word reveal layer',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: 'Complete assistant response.\n\n',
            selectable: false,
          ),
        ),
      ),
    );

    expect(find.byType(AssistantBlurryReveal), findsNothing);
    expect(find.byType(ImageFiltered), findsWidgets);
    expect(find.textContaining('Complete', findRichText: true), findsOneWidget);
  });

  testWidgets(
      'streaming to completed assistant text does not flash reveal again',
      (tester) async {
    Widget build({required bool selectable}) {
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: 'Complete assistant response.\n\n',
            selectable: selectable,
          ),
        ),
      );
    }

    await tester.pumpWidget(build(selectable: false));
    expect(find.byType(AssistantBlurryReveal), findsNothing);

    await tester.pumpWidget(build(selectable: true));

    expect(find.byType(AssistantBlurryReveal), findsNothing);
    expect(find.byType(ImageFiltered), findsNothing);
    expect(find.textContaining('Complete assistant response.'), findsOneWidget);
  });

  testWidgets('hidden incomplete streaming chunks do not restart reveal',
      (tester) async {
    Widget build(String rawText) {
      final visibleText = assistantVisibleStreamingText(rawText);
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: assistantRevealKey(messageRevealKey: 'message-1'),
            textLength: visibleText.length,
            isStreaming: true,
            child: Text(visibleText),
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Complete paragraph.\n\nHidden'));
    await tester.pump(_assistantRevealSettleDuration(80));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(
      build('Complete paragraph.\n\nHidden chunk keeps growing'),
    );
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });

  testWidgets(
      'completed streaming paragraph does not restart reveal for same message',
      (tester) async {
    Widget build(String rawText) {
      final visibleText = assistantVisibleStreamingText(rawText);
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: assistantRevealKey(messageRevealKey: 'message-1'),
            textLength: visibleText.length,
            isStreaming: true,
            child: Text(visibleText),
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Complete paragraph.\n\nHidden'));
    await tester.pump(_assistantRevealSettleDuration(80));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(
      build('Complete paragraph.\n\nHidden chunk is complete.\n\n'),
    );
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
    expect(
        find.textContaining(
            'Complete paragraph.\n\nHidden chunk is complete.\n\n',
            findRichText: true),
        findsOneWidget);
  });

  testWidgets('streaming placeholder appears before first complete sentence',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: 'Partial paragraph',
            selectable: false,
          ),
        ),
      ),
    );

    expect(find.textContaining('Partial paragraph', findRichText: true),
        findsNothing);
    expect(find.textContaining('Thinking', findRichText: true), findsOneWidget);
  });

  testWidgets('streaming placeholder is replaced by completed visible block',
      (tester) async {
    Widget build(String text) {
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: text,
            selectable: false,
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Partial paragraph'));
    expect(find.textContaining('Thinking', findRichText: true), findsOneWidget);
    expect(find.textContaining('Partial paragraph', findRichText: true),
        findsNothing);

    await tester.pumpWidget(build('Complete paragraph.\n\nHidden tail'));
    await tester.pump();

    expect(find.text('Writing…'), findsNothing);
    expect(find.textContaining('Complete', findRichText: true), findsOneWidget);
    expect(
        find.textContaining('paragraph.', findRichText: true), findsOneWidget);
    expect(find.textContaining('Hidden', findRichText: true), findsNothing);
    expect(find.textContaining('tail', findRichText: true), findsNothing);
  });

  testWidgets('streaming placeholder follows later tool activity',
      (tester) async {
    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        selectableText: false,
        elements: [
          ConversationElement.text('Partial paragraph'),
          ConversationElement.tool(RuntimeTool(
            id: 'tool-1',
            name: 'bash',
            input: 'echo ok',
            output: '',
            isError: false,
            running: true,
          )),
        ],
      ),
    );
    await tester.pump();

    final activity = find.byKey(const ValueKey('turn-activity-summary'));
    final thinking = find.textContaining('Thinking', findRichText: true);

    expect(activity, findsOneWidget);
    expect(thinking, findsNothing);
    final partial = find.textContaining('Partial', findRichText: true);
    expect(partial, findsOneWidget);
    expect(
        find.textContaining('paragraph', findRichText: true), findsOneWidget);
    expect(
      tester.getTopLeft(partial).dy,
      lessThan(tester.getTopLeft(activity).dy),
    );
  });

  testWidgets('final selectable assistant text bypasses streaming placeholder',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: 'Only paragraph without trailing blank line',
            selectable: true,
          ),
        ),
      ),
    );

    expect(find.text('Writing…'), findsNothing);
    expect(find.text('Only paragraph without trailing blank line'),
        findsOneWidget);
  });

  testWidgets('first streaming sentence reveals and updates by sentence',
      (tester) async {
    Widget build(String rawText) {
      final visibleText = assistantVisibleStreamingText(rawText);
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: assistantRevealKey(messageRevealKey: 'message-1'),
            textLength: visibleText.length,
            isStreaming: true,
            child: Text(visibleText),
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Partial'));
    await tester.pump(_assistantRevealSettleDuration(80));
    expect(find.text('Partial'), findsNothing);
    expect(find.text(''), findsOneWidget);

    await tester.pumpWidget(build('Partial sentence. Keeps growing'));
    expect(find.textContaining('Partial sentence. ', findRichText: true),
        findsOneWidget);
    expect(find.textContaining('Keeps growing'), findsNothing);
  });
}
