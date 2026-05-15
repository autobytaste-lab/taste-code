import 'dart:convert';

import 'dart:io' as io;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:tastecode_ui/main.dart';
// webview_flutter exposes this platform interface transitively for tests.
// ignore: depend_on_referenced_packages
import 'package:webview_flutter_platform_interface/webview_flutter_platform_interface.dart';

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
    final webViews = _installWebViewPlatform();

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(mermaidMessage)],
        assistantText: mermaidMessage,
      ),
    );

    expect(find.text('Mermaid diagram'), findsOneWidget);
    expect(find.text('Rendering diagram…'), findsOneWidget);
    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsNothing);
    expect(webViews.loadedHtml, hasLength(1));
    expect(webViews.loadedHtml.single, contains('mermaid@11'));
    expect(webViews.loadedHtml.single, contains('window.mermaid.render'));
    expect(webViews.loadedHtml.single, contains('graph TD'));
    expect(find.textContaining('```mermaid'), findsNothing);

    webViews.emitRendered();
    await tester.pump();

    expect(find.byType(SvgPicture), findsOneWidget);
    expect(find.text('Rendering diagram…'), findsNothing);
  });

  testWidgets('streaming assistant markdown renders complete Mermaid diagrams',
      (tester) async {
    final webViews = _installWebViewPlatform();

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(mermaidMessage)],
        assistantText: mermaidMessage,
        selectableText: false,
      ),
    );

    expect(find.text('Mermaid diagram'), findsOneWidget);
    expect(find.text('Rendering diagram…'), findsOneWidget);
    expect(webViews.loadedHtml, hasLength(1));
    expect(webViews.loadedHtml.single, contains('window.mermaid.render'));
    expect(webViews.loadedHtml.single, contains('A[Start] --> B[Done]'));
  });

  testWidgets('generated flowchart markdown is normalized before rendering',
      (tester) async {
    final webViews = _installWebViewPlatform();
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
    expect(webViews.loadedHtml, hasLength(1));
    final html = webViews.loadedHtml.single;
    expect(html, contains('Check -- Yes --> Done'));
    expect(html, isNot(contains('alt Check -- Yes --> Done')));
    expect(html, contains('subgraph configSteps[\\"configSteps\\"]'));
    expect(
      html,
      contains('subgraph SubgraphError[\\"Error handling in flow\\"]'),
    );
    expect(html, contains("securityLevel: 'antiscript'"));
    expect(html, contains('htmlLabels: true'));
  });

  testWidgets('sequence diagram alt blocks are preserved', (tester) async {
    final webViews = _installWebViewPlatform();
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
    expect(webViews.loadedHtml, hasLength(1));
    expect(webViews.loadedHtml.single, contains('alt Slash command'));
    expect(webViews.loadedHtml.single, contains('else Normal conversation'));
  });

  testWidgets('MCP video tool output surfaces a browser preview action',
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

    expect(find.byKey(const ValueKey('tool-open-browser-preview')),
        findsOneWidget);
    expect(find.textContaining('generated-demo.mp4'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('tool-open-browser-preview')));
    await tester.pump();

    expect(openedTargets, [videoUrl]);
  });

  testWidgets(
      'linked markdown artifacts render inline in the main conversation',
      (tester) async {
    final webViews = _installWebViewPlatform();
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
    expect(find.text('Chat conversation flow'), findsOneWidget);
    expect(find.text('Inline document body.'), findsOneWidget);
    expect(find.text('Mermaid diagram'), findsOneWidget);
    expect(find.text('Fake Mermaid WebView'), findsOneWidget);
    expect(webViews.loadedHtml, hasLength(1));
    expect(webViews.loadedHtml.single,
        contains('User[User] --> UI[Main conversation]'));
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

_TestWebViewPlatform _installWebViewPlatform() {
  final previous = WebViewPlatform.instance;
  final webViews = _TestWebViewPlatform();
  WebViewPlatform.instance = webViews;
  if (previous != null) {
    addTearDown(() {
      WebViewPlatform.instance = previous;
    });
  }
  return webViews;
}

class _TestWebViewPlatform extends WebViewPlatform {
  final loadedHtml = <String>[];
  JavaScriptChannelParams? channel;

  void emitRendered() {
    channel?.onMessageReceived(
      JavaScriptMessage(
        message: jsonEncode({
          'status': 'rendered',
          'height': 180,
          'width': 240,
          'svg':
              '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 240 180"><rect width="240" height="180" fill="#111827"/></svg>',
        }),
      ),
    );
  }

  @override
  PlatformWebViewController createPlatformWebViewController(
    PlatformWebViewControllerCreationParams params,
  ) {
    return _TestWebViewController(params, this);
  }

  @override
  PlatformNavigationDelegate createPlatformNavigationDelegate(
    PlatformNavigationDelegateCreationParams params,
  ) {
    return _TestNavigationDelegate(params);
  }

  @override
  PlatformWebViewWidget createPlatformWebViewWidget(
    PlatformWebViewWidgetCreationParams params,
  ) {
    return _TestWebViewWidget(params);
  }
}

class _TestWebViewController extends PlatformWebViewController {
  _TestWebViewController(super.params, this.platform) : super.implementation();

  final _TestWebViewPlatform platform;

  @override
  Future<void> loadHtmlString(String html, {String? baseUrl}) async {
    platform.loadedHtml.add(html);
  }

  @override
  Future<void> setPlatformNavigationDelegate(
    PlatformNavigationDelegate handler,
  ) async {}

  @override
  Future<void> setJavaScriptMode(JavaScriptMode javaScriptMode) async {}

  @override
  Future<void> setBackgroundColor(Color color) async {}

  @override
  Future<void> addJavaScriptChannel(
    JavaScriptChannelParams javaScriptChannelParams,
  ) async {
    platform.channel = javaScriptChannelParams;
  }
}

class _TestNavigationDelegate extends PlatformNavigationDelegate {
  _TestNavigationDelegate(super.params) : super.implementation();

  @override
  Future<void> setOnNavigationRequest(
    NavigationRequestCallback onNavigationRequest,
  ) async {}

  @override
  Future<void> setOnWebResourceError(
    WebResourceErrorCallback onWebResourceError,
  ) async {}
}

class _TestWebViewWidget extends PlatformWebViewWidget {
  _TestWebViewWidget(super.params) : super.implementation();

  @override
  Widget build(BuildContext context) {
    return const ColoredBox(
      color: Color(0x11000000),
      child: Center(child: Text('Fake Mermaid WebView')),
    );
  }
}
