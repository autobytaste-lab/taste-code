import 'dart:io' as io;

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  const mermaidMessage = '''
Here is the flow:

```mermaid
graph TD
A[Start] --> B[Done]
```

The flow is ready.
''';

  testWidgets('completed assistant markdown renders Mermaid diagrams',
      (tester) async {
    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(mermaidMessage)],
        assistantText: mermaidMessage,
      ),
    );

    expect(find.text('Mermaid diagram'), findsOneWidget);
    expect(
        find.byKey(const ValueKey('mermaid-flowchart-graph')), findsOneWidget);
    expect(
        find.byKey(const ValueKey('mermaid-flowchart-node-A')), findsOneWidget);
    expect(find.text('Start'), findsWidgets);
    expect(find.text('Done'), findsWidgets);
    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsNothing);
    expect(find.textContaining('```mermaid'), findsNothing);
    expect(find.text('Rendering diagram…'), findsNothing);
  });

  testWidgets('streaming assistant markdown renders complete Mermaid diagrams',
      (tester) async {
    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(mermaidMessage)],
        assistantText: mermaidMessage,
        selectableText: false,
      ),
    );

    expect(find.text('Mermaid diagram'), findsOneWidget);
    expect(find.text('Start'), findsWidgets);
    expect(find.text('Done'), findsWidgets);
  });

  testWidgets('Mermaid diagrams render native content without WebView',
      (tester) async {
    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(mermaidMessage)],
        assistantText: mermaidMessage,
      ),
    );

    expect(find.text('Start'), findsWidgets);
    expect(find.text('Done'), findsWidgets);
    expect(
        find.byKey(const ValueKey('mermaid-flowchart-graph')), findsOneWidget);
    expect(find.textContaining('```mermaid'), findsNothing);
    expect(find.text('Rendering diagram…'), findsNothing);
  });

  testWidgets('Mermaid diagram controls zoom and fullscreen preview',
      (tester) async {
    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(mermaidMessage)],
        assistantText: mermaidMessage,
      ),
    );

    expect(
        find.byKey(const ValueKey('mermaid-diagram-zoom-out')), findsOneWidget);
    expect(
        find.byKey(const ValueKey('mermaid-diagram-zoom-in')), findsOneWidget);
    expect(find.byKey(const ValueKey('mermaid-diagram-fullscreen')),
        findsOneWidget);

    final zoomIn = tester.widget<GestureDetector>(
      find.byKey(const ValueKey('mermaid-diagram-zoom-in')),
    );
    expect(zoomIn.onTap, isNotNull);
    zoomIn.onTap?.call();
    await tester.pumpAndSettle();

    expect(
        find.byKey(const ValueKey('mermaid-flowchart-graph')), findsOneWidget);

    tester
        .widget<GestureDetector>(
          find.byKey(const ValueKey('mermaid-diagram-zoom-out')),
        )
        .onTap
        ?.call();
    await tester.pumpAndSettle();

    expect(
        find.byKey(const ValueKey('mermaid-flowchart-graph')), findsOneWidget);

    tester
        .widget<GestureDetector>(
          find.byKey(const ValueKey('mermaid-diagram-fullscreen')),
        )
        .onTap
        ?.call();
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('mermaid-diagram-fullscreen-dialog')),
        findsOneWidget);
    expect(find.byKey(const ValueKey('mermaid-fullscreen-zoom-out')),
        findsOneWidget);
    expect(find.byKey(const ValueKey('mermaid-fullscreen-zoom-in')),
        findsOneWidget);
    expect(find.byKey(const ValueKey('mermaid-fullscreen-fullscreen')),
        findsOneWidget);
    expect(find.text('Start'), findsWidgets);

    tester
        .widget<GestureDetector>(
          find.byKey(const ValueKey('mermaid-fullscreen-fullscreen')),
        )
        .onTap
        ?.call();
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('mermaid-diagram-fullscreen-dialog')),
        findsNothing);
  });

  testWidgets('Mermaid diagrams provide horizontal and vertical scrolling',
      (tester) async {
    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(mermaidMessage)],
        assistantText: mermaidMessage,
      ),
    );

    final verticalScroll = tester.widget<SingleChildScrollView>(
      find.byKey(const ValueKey('mermaid-diagram-vertical-scroll')),
    );
    final horizontalScroll = tester.widget<SingleChildScrollView>(
      find.byKey(const ValueKey('mermaid-diagram-horizontal-scroll')),
    );

    expect(verticalScroll.scrollDirection, Axis.vertical);
    expect(horizontalScroll.scrollDirection, Axis.horizontal);
  });

  testWidgets('updated Mermaid source renders the latest native diagram',
      (tester) async {
    const firstMarkdown = '''
```mermaid
graph TD
A[Start] --> B[First]
```
''';
    const secondMarkdown = '''
```mermaid
graph TD
A[Start] --> C[Second]
```
''';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(firstMarkdown)],
        assistantText: firstMarkdown,
      ),
    );
    expect(find.text('First'), findsWidgets);

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(secondMarkdown)],
        assistantText: secondMarkdown,
      ),
    );
    await tester.pump();

    expect(find.text('Second'), findsWidgets);
    expect(find.text('First'), findsNothing);
    expect(find.text('Rendering diagram…'), findsNothing);
  });

  testWidgets('generated flowchart markdown is normalized before rendering',
      (tester) async {
    const generatedMarkdown = '''
```mermaid
flowchart TD
    Start --> Check
    alt Check -- Yes --> Done
    sub configSteps
        ResolveModel --> CheckAuth
    end
    SubgraphError["Error handling in flow"]
        E1["Send stream failed"]
    end
```
''';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(generatedMarkdown)],
        assistantText: generatedMarkdown,
      ),
    );

    expect(find.text('normalized'), findsOneWidget);
    expect(find.text('Check'), findsWidgets);
    expect(find.text('Done'), findsWidgets);
    expect(find.text('Yes'), findsWidgets);
    expect(find.text('Send stream failed'), findsWidgets);
  });

  testWidgets('sequence diagram alt blocks are preserved', (tester) async {
    const sequenceMarkdown = '''
```mermaid
sequenceDiagram
    participant U as User
    participant C as Client
    alt Slash command
        U->>C: /help
        C-->>U: Output result
    else Normal conversation
        U->>C: Send message
    end
```
''';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(sequenceMarkdown)],
        assistantText: sequenceMarkdown,
      ),
    );

    expect(find.text('normalized'), findsNothing);
    expect(
        find.byKey(const ValueKey('mermaid-sequence-diagram')), findsOneWidget);
    expect(find.byKey(const ValueKey('mermaid-sequence-participant-U')),
        findsOneWidget);
    expect(find.text('User'), findsWidgets);
    expect(find.text('Client'), findsWidgets);
    expect(find.text('Output result'), findsWidgets);
  });

  testWidgets('sequence diagrams render participant blocks from messages',
      (tester) async {
    const sequenceMarkdown = '''
```mermaid
sequenceDiagram
    User->>API: Request menu
    API-->>User: Return recommendations
```
''';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(sequenceMarkdown)],
        assistantText: sequenceMarkdown,
      ),
    );

    expect(
        find.byKey(const ValueKey('mermaid-sequence-diagram')), findsOneWidget);
    expect(find.byKey(const ValueKey('mermaid-sequence-participant-User')),
        findsOneWidget);
    expect(find.byKey(const ValueKey('mermaid-sequence-participant-API')),
        findsOneWidget);
    expect(find.text('Request menu'), findsWidgets);
    expect(find.text('Return recommendations'), findsWidgets);
    expect(find.text('Rendering diagram…'), findsNothing);
  });

  testWidgets('MCP video tool output does not surface a browser preview action',
      (tester) async {
    const videoUrl = 'https://cdn.example.test/videos/generated-demo.mp4';
    final openedTargets = <String>[];

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [
          ConversationElement.tool(
            RuntimeTool(
              id: 'tool-call-video',
              name: 'mcp_higgsfield_generate_video',
              input: '{"prompt":"make a short product demo"}',
              output: '{"video_url":"$videoUrl","status":"completed"}',
              isError: false,
              running: false,
            ),
          ),
        ],
        onOpenBrowserTarget: openedTargets.add,
      ),
    );

    expect(
        find.byKey(const ValueKey('tool-open-browser-preview')), findsNothing);
    expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
        findsNothing);
    expect(openedTargets, isEmpty);

    await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
    await tester.pumpAndSettle();

    expect(
        find.byKey(const ValueKey('tool-open-browser-preview')), findsNothing);
    expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
        findsNothing);
    expect(openedTargets, isEmpty);
  });

  testWidgets(
      'linked markdown artifacts render inline in the main conversation',
      (tester) async {
    final directory = io.Directory.systemTemp.createTempSync('tc-md-preview-');
    addTearDown(() {
      if (directory.existsSync()) {
        directory.deleteSync(recursive: true);
      }
    });
    final file = io.File('${directory.path}/chat-conversation-flow.md');
    file.writeAsStringSync('''
# Chat conversation flow

Inline document body.

```mermaid
graph TD
User[User] --> UI[Main conversation]
```
''');

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text('Created ${file.path}')],
        assistantText: 'Created ${file.path}',
        workspacePath: directory.path,
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 250));

    expect(find.text('chat-conversation-flow.md'), findsWidgets);
    expect(find.text('Chat conversation flow'), findsNothing);
    expect(find.text('Inline document body.'), findsNothing);
    expect(find.text('Mermaid diagram'), findsNothing);

    await tester.tap(
      find.byKey(const ValueKey('inline-markdown-artifact-dark-header')),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 250));

    expect(find.text('Chat conversation flow'), findsOneWidget);
    expect(find.text('Inline document body.'), findsOneWidget);
    expect(find.text('Mermaid diagram'), findsOneWidget);
    expect(
        find.byKey(const ValueKey('mermaid-diagram-zoom-in')), findsOneWidget);
    expect(find.byKey(const ValueKey('mermaid-diagram-fullscreen')),
        findsOneWidget);
    expect(find.text('User'), findsWidgets);
    expect(find.text('Main conversation'), findsWidgets);
  });

  testWidgets('linked markdown artifact body is hidden when response has it',
      (tester) async {
    final directory =
        io.Directory.systemTemp.createTempSync('tc-md-duplicate-preview-');
    addTearDown(() {
      if (directory.existsSync()) {
        directory.deleteSync(recursive: true);
      }
    });
    final file = io.File('${directory.path}/duplicate-response.md');
    const duplicateBody =
        'This paragraph is already present in the assistant response and should only render once.';
    file.writeAsStringSync('''
# Duplicate response

$duplicateBody
''');
    final assistantText = '''
Created ${file.path}

# Duplicate response

$duplicateBody
''';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(assistantText)],
        assistantText: assistantText,
        workspacePath: directory.path,
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 250));

    expect(find.text('duplicate-response.md'), findsWidgets);
    expect(find.text(duplicateBody), findsOneWidget);
  });

  testWidgets(
      'linked markdown artifact body is hidden across split assistant blocks',
      (tester) async {
    final directory =
        io.Directory.systemTemp.createTempSync('tc-md-split-duplicate-');
    addTearDown(() {
      if (directory.existsSync()) {
        directory.deleteSync(recursive: true);
      }
    });
    final file = io.File('${directory.path}/split-duplicate-response.md');
    const duplicateBody =
        'This split response paragraph is already visible after a tool row and should not render again in the artifact preview.';
    file.writeAsStringSync('''
# Split duplicate response

$duplicateBody
''');
    final intro = 'Created ${file.path}';
    const finalText = '''
# Split duplicate response

$duplicateBody
''';
    final assistantText = '$intro\n\n$finalText';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [
          ConversationElement.text(intro),
          ConversationElement.tool(
            RuntimeTool(
              id: 'tool-call-read',
              name: 'read_file',
              input: '{"path":"${file.path}"}',
              output: '{"status":"ok"}',
              isError: false,
              running: false,
            ),
          ),
          ConversationElement.text(finalText),
        ],
        assistantText: assistantText,
        workspacePath: directory.path,
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 250));

    expect(find.text('split-duplicate-response.md'), findsWidgets);
    expect(find.text(duplicateBody), findsOneWidget);
  });
}
