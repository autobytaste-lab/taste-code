import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('detectLocalPreviewUrls', () {
    test('detects localhost URLs from Vite-style output', () {
      final urls = detectLocalPreviewUrls('''
  VITE v5.0.0 ready in 312 ms

  ➜  Local:   http://localhost:5173/
  ➜  Network: http://192.168.1.12:5173/
''');

      expect(urls, hasLength(1));
      expect(urls.single.uri.toString(), 'http://localhost:5173/');
      expect(urls.single.reason, 'vite');
      expect(urls.single.displayLabel, 'localhost:5173');
    });

    test('detects loopback URLs from Next.js-style output', () {
      final urls = detectLocalPreviewUrls('''
▲ Next.js 15.0.0
- Local:        http://127.0.0.1:3000
- Network:      http://10.0.0.5:3000
''');

      expect(urls.map((url) => url.uri.toString()), [
        'http://127.0.0.1:3000/',
      ]);
      expect(urls.single.reason, 'next');
    });

    test('detects localhost URLs from Flutter web-style output', () {
      final urls = detectLocalPreviewUrls(
        'Flutter run key commands.\nAn Observatory debugger and profiler on Chrome is available at: http://localhost:58022/',
      );

      expect(urls, hasLength(1));
      expect(urls.single.uri.toString(), 'http://localhost:58022/');
      expect(urls.single.reason, 'flutter-web');
    });

    test('ignores remote and private network URLs', () {
      final urls = detectLocalPreviewUrls('''
Docs: https://example.com
Network: http://192.168.1.55:5173/
LAN: http://10.0.0.8:3000/
''');

      expect(urls, isEmpty);
    });

    test('normalizes duplicates', () {
      final urls = detectLocalPreviewUrls(
        'Local: http://localhost:3000 and again http://localhost:3000/',
      );

      expect(urls, hasLength(1));
      expect(urls.single.uri.toString(), 'http://localhost:3000/');
    });

    test('keeps multiple distinct local URLs in source order', () {
      final urls = detectLocalPreviewUrls(
        'Vite http://localhost:5173/ API docs http://127.0.0.1:8080/docs',
      );

      expect(urls.map((url) => url.uri.toString()), [
        'http://localhost:5173/',
        'http://127.0.0.1:8080/docs',
      ]);
    });
  });

  group('detectConversationHttpUrls', () {
    test('detects http and https URLs from assistant summary text', () {
      final urls = detectConversationHttpUrls(
        'Done. Open https://example.com/docs and http://localhost:5173/ to review.',
      );

      expect(urls.map((url) => url.uri.toString()), [
        'https://example.com/docs',
        'http://localhost:5173/',
      ]);
      expect(urls.every((url) => url.reason == 'conversation'), isTrue);
    });

    test('normalizes duplicates and trims trailing punctuation', () {
      final urls = detectConversationHttpUrls(
        'Preview: https://example.com/path, then https://example.com/path.',
      );

      expect(urls, hasLength(1));
      expect(urls.single.uri.toString(), 'https://example.com/path');
      expect(urls.single.displayLabel, 'example.com/path');
    });
  });

  group('TurnActivitySummary browser preview actions', () {
    RuntimeTool toolWithOutput(String output) {
      return RuntimeTool(
        id: 'tool-1',
        name: 'bash',
        input: 'npm run dev',
        output: output,
        isError: false,
        running: false,
      );
    }

    TurnActivitySummaryDisplay displayFor(RuntimeTool tool) {
      return buildTurnActivitySummaryDisplay(
        tools: [tool],
        summary: null,
        workspacePath: '',
      );
    }

    Future<void> pumpSummary(
      WidgetTester tester, {
      required TurnActivitySummaryDisplay display,
      required String assistantText,
      required ValueChanged<String> onOpenBrowserTarget,
      Future<void> Function(String path, ArtifactOpenAction action)?
          onOpenArtifact,
      String workspacePath = '',
    }) async {
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: Directionality(
              textDirection: TextDirection.ltr,
              child: TurnActivitySummaryTestHarness(
                display: display,
                assistantText: assistantText,
                workspacePath: workspacePath,
                onOpenBrowserTarget: onOpenBrowserTarget,
                onOpenArtifact: onOpenArtifact,
              ),
            ),
          ),
        ),
      );
    }

    testWidgets('tool-output-only URL does not render browser preview action',
        (tester) async {
      final opened = <String>[];
      final display =
          displayFor(toolWithOutput('Local: http://localhost:5173/'));

      await pumpSummary(
        tester,
        display: display,
        assistantText: 'Started the dev server.',
        onOpenBrowserTarget: opened.add,
      );

      expect(
          find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(opened, isEmpty);

      await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
      await tester.pumpAndSettle();

      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(opened, isEmpty);
    });

    testWidgets('search tool result URL does not render browser preview action',
        (tester) async {
      final opened = <String>[];
      final searchTool = RuntimeTool(
        id: 'search-tool-1',
        name: 'mcp.web_search',
        input: '{"query":"TasteCode browser preview"}',
        output: '''
Search results:
1. TasteCode docs - https://example.com/tastecode/docs
2. Browser preview guide - https://docs.example.com/browser-preview
''',
        isError: false,
        running: false,
      );
      final display = displayFor(searchTool);

      await pumpSummary(
        tester,
        display: display,
        assistantText: 'I found two relevant search results.',
        onOpenBrowserTarget: opened.add,
      );

      expect(
          find.byKey(const ValueKey('turn-activity-summary')), findsOneWidget);
      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(opened, isEmpty);

      await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
      await tester.pumpAndSettle();

      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(opened, isEmpty);
    });

    testWidgets('assistant URL does not render browser preview action',
        (tester) async {
      final opened = <String>[];
      final searchTool = RuntimeTool(
        id: 'search-tool-2',
        name: 'web_search',
        input: '{"query":"TasteCode docs"}',
        output: 'Result: https://example.com/tastecode/docs',
        isError: false,
        running: false,
      );
      final display = displayFor(searchTool);

      await pumpSummary(
        tester,
        display: display,
        assistantText: 'Open https://example.com/tastecode/docs to review.',
        onOpenBrowserTarget: opened.add,
      );

      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
          findsNothing);
      expect(opened, isEmpty);
    });

    testWidgets(
        'non-search MCP tool URL does not render browser preview action',
        (tester) async {
      final opened = <String>[];
      final tool = RuntimeTool(
        id: 'mcp-browser-tool',
        name: 'mcp.browser_snapshot',
        input: '{"url":"https://example.com/app"}',
        output: 'Snapshot captured from https://example.com/app',
        isError: false,
        running: false,
      );
      final display = displayFor(tool);

      await pumpSummary(
        tester,
        display: display,
        assistantText: 'Captured the page snapshot.',
        onOpenBrowserTarget: opened.add,
      );

      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(opened, isEmpty);

      await tester.tap(find.byKey(const ValueKey('turn-activity-summary')));
      await tester.pumpAndSettle();

      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(opened, isEmpty);
    });

    testWidgets(
        'expanded tool rows do not display image assets from tool results',
        (tester) async {
      final tool = RuntimeTool(
        id: 'image-tool-row',
        name: 'local_image_tool',
        input: '',
        output: '{"path":"/tmp/generated-preview.png"}',
        imagePaths: const ['/tmp/generated-preview.png'],
        isError: false,
        running: false,
      );

      await tester.pumpWidget(
        ConversationElementWidgetsTestHarness(
          elements: [ConversationElement.tool(tool)],
        ),
      );

      expect(find.text('Image asset: generated-preview.png'), findsOneWidget);
      expect(find.textContaining('generated-preview.png'), findsWidgets);
    });

    testWidgets('turn summary still displays image assets from tool results',
        (tester) async {
      final tool = RuntimeTool(
        id: 'image-turn-summary',
        name: 'local_image_tool',
        input: '',
        output: '{"path":"/tmp/generated-preview.png"}',
        imagePaths: const ['/tmp/generated-preview.png'],
        isError: false,
        running: false,
      );
      final display = displayFor(tool);

      await pumpSummary(
        tester,
        display: display,
        assistantText: 'Generated an image.',
        onOpenBrowserTarget: (_) {},
      );

      expect(find.text('Image asset: generated-preview.png'), findsOneWidget);
      expect(find.textContaining('generated-preview.png'), findsWidgets);
    });

    testWidgets('tool-output image paths only display in turn summary',
        (tester) async {
      final tool = RuntimeTool(
        id: 'image-tool-output',
        name: 'local_image_tool',
        input: '',
        output: '{"path":"/tmp/output-only-preview.png"}',
        isError: false,
        running: false,
      );

      await tester.pumpWidget(
        ConversationElementWidgetsTestHarness(
          elements: [ConversationElement.tool(tool)],
        ),
      );

      expect(find.text('Image asset: output-only-preview.png'), findsOneWidget);
      expect(find.textContaining('output-only-preview.png'), findsWidgets);
    });

    testWidgets('turn summary renders video files as playable rows',
        (tester) async {
      final opened = <String>[];
      final actions = <ArtifactOpenAction>[];
      final display = buildTurnActivitySummaryDisplay(
        tools: const [],
        summary: const TurnToolSummary(
          changedFiles: [
            DiffFileSummary(
              path: '/workspace/.tastecode/videos/generated-preview.MP4',
              added: 0,
              removed: 0,
            ),
          ],
        ),
        workspacePath: '/workspace',
      );

      await pumpSummary(
        tester,
        display: display,
        workspacePath: '/workspace',
        assistantText: 'Generated a video.',
        onOpenBrowserTarget: (_) {},
        onOpenArtifact: (path, action) async {
          opened.add(path);
          actions.add(action);
        },
      );

      expect(find.byKey(const ValueKey('turn-summary-video-file-row')),
          findsNothing);
      expect(find.byKey(const ValueKey('turn-summary-video-file-path')),
          findsNothing);
      expect(find.text('Tap to play video'), findsNothing);
      expect(find.textContaining('generated-preview.MP4'), findsNothing);
      expect(opened, isEmpty);
      expect(actions, isEmpty);
    });

    testWidgets('assistant-summary URL does not render browser preview action',
        (tester) async {
      final opened = <String>[];
      final display = displayFor(toolWithOutput('Server started.'));

      await pumpSummary(
        tester,
        display: display,
        assistantText: 'Preview is ready at http://localhost:5173/.',
        onOpenBrowserTarget: opened.add,
      );

      expect(find.byKey(const ValueKey('tool-open-browser-preview')),
          findsNothing);
      expect(find.byKey(const ValueKey('tool-open-browser-preview-menu')),
          findsNothing);
      expect(opened, isEmpty);
    });
  });

  group('normalizeBrowserAddressInput', () {
    test('accepts complete http and https URLs', () {
      expect(
        normalizeBrowserAddressInput('http://localhost:5173').uri.toString(),
        'http://localhost:5173/',
      );
      expect(
        normalizeBrowserAddressInput('https://example.com/docs').uri.toString(),
        'https://example.com/docs',
      );
    });

    test('normalizes loopback bare hosts to http', () {
      expect(
        normalizeBrowserAddressInput('localhost:5173').uri.toString(),
        'http://localhost:5173/',
      );
      expect(
        normalizeBrowserAddressInput('127.0.0.1:3000/path').uri.toString(),
        'http://127.0.0.1:3000/path',
      );
    });

    test('normalizes remote bare hosts to https', () {
      expect(
        normalizeBrowserAddressInput('example.com').uri.toString(),
        'https://example.com/',
      );
      expect(
        normalizeBrowserAddressInput('docs.example.com/a?q=1').uri.toString(),
        'https://docs.example.com/a?q=1',
      );
    });

    test('rejects unsupported schemes and empty input', () {
      expect(normalizeBrowserAddressInput('').isValid, isFalse);
      expect(
        normalizeBrowserAddressInput('file:///tmp/index.html').error,
        'Enter an http:// or https:// URL.',
      );
      expect(
        normalizeBrowserAddressInput('javascript:alert(1)').error,
        'Enter an http:// or https:// URL.',
      );
    });

    test('rejects invalid host input', () {
      final result = normalizeBrowserAddressInput('not a url');

      expect(result.isValid, isFalse);
      expect(result.error, 'Enter a valid URL.');
    });
  });

  group('BrowserNavigationState', () {
    test('starts from an initial uri', () {
      final state = BrowserNavigationState.initial(
        Uri.parse('http://localhost:5173/'),
      );

      expect(state.currentUri.toString(), 'http://localhost:5173/');
      expect(state.addressText, 'http://localhost:5173/');
      expect(state.loading, isFalse);
      expect(state.errorText, isEmpty);
    });

    test('records navigation start and success', () {
      final state = BrowserNavigationState.initial(
        Uri.parse('http://localhost:5173/'),
      );

      final loading = state.startNavigation(Uri.parse('https://example.com/'));
      final loaded =
          loading.finishNavigation(Uri.parse('https://example.com/docs'));

      expect(loading.loading, isTrue);
      expect(loading.addressText, 'https://example.com/');
      expect(loaded.loading, isFalse);
      expect(loaded.currentUri.toString(), 'https://example.com/docs');
      expect(loaded.addressText, 'https://example.com/docs');
    });

    test('records validation and load errors', () {
      final state = BrowserNavigationState.initial(
        Uri.parse('http://localhost:5173/'),
      );

      expect(
        state.withAddressError('Enter a valid URL.').errorText,
        'Enter a valid URL.',
      );
      expect(state.withLoadError('Preview load failed').loading, isFalse);
      expect(
        state.withLoadError('Preview load failed').errorText,
        'Preview load failed',
      );
    });
  });

  group('BrowserElementContext', () {
    test('parses selected element JSON with optional source hints absent', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': 'main > button.primary',
        'text': 'Save changes',
        'tagName': 'button',
        'id': 'save',
        'classes': ['primary', 'large'],
        'attributes': {'type': 'button', 'aria-label': 'Save changes'},
        'domSnippet':
            '<button id="save" class="primary large">Save changes</button>',
        'rect': {'x': 10, 'y': 20, 'width': 120, 'height': 36},
        'viewport': {'width': 1440, 'height': 900, 'devicePixelRatio': 2},
        'computedStyles': {'color': 'rgb(255, 255, 255)', 'display': 'flex'},
        'selectionPoint': {
          'available': true,
          'viewportX': 42,
          'viewportY': 64,
          'pageX': 42,
          'pageY': 84,
          'elementX': 32,
          'elementY': 44,
          'eventType': 'pointerdown',
        },
        'hitTargetPath': ['#save [text="Save changes"]', 'main'],
      });

      expect(context.url, 'http://localhost:5173/');
      expect(context.selector, 'main > button.primary');
      expect(context.classes, ['primary', 'large']);
      expect(context.selectionPoint.available, isTrue);
      expect(context.selectionPoint.viewportX, 42);
      expect(context.selectionPoint.eventType, 'pointerdown');
      expect(context.hitTargetPath, ['#save [text="Save changes"]', 'main']);
      expect(context.sourceFile, isEmpty);
      expect(context.hasMinimumSendContext, isTrue);

      final summary = browserInspectorDiagnosticsSummary(context);
      expect(summary, contains('- Selected node: Save changes'));
      expect(
          summary, contains('- DOM tree: #save [text="Save changes"] ← main'));
      expect(summary, contains('- Layout: bounds 10,20,120,36; display flex'));
      expect(summary, contains('- Properties: aria-label=Save changes'));
    });

    test('parses Flutter web surface and semantics context', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:58022/',
        'selector': 'flt-glass-pane',
        'tagName': 'flt-glass-pane',
        'flutterContext': {
          'detected': true,
          'renderer': 'canvaskit',
          'semanticLabel': 'Increment counter',
          'semanticRole': 'button',
          'semanticValue': '0',
          'semanticHint': 'Double tap to activate',
          'surfaceSelector': 'flt-glass-pane',
          'surfaceDescription': 'flt-glass-pane',
          'nearestSemanticsPath': [
            'flt-semantics role=button label="Increment counter"',
          ],
        },
      });

      expect(context.flutterContext.hasContext, isTrue);
      expect(context.flutterContext.detected, isTrue);
      expect(context.flutterContext.renderer, 'canvaskit');
      expect(context.flutterContext.semanticLabel, 'Increment counter');
      expect(context.flutterContext.semanticRole, 'button');
      expect(context.hasMinimumSendContext, isTrue);

      final summary = browserInspectorDiagnosticsSummary(context);
      expect(summary, contains('- Selected node: Increment counter'));
      expect(
        summary,
        contains('- Widget/semantics: Flutter button — Increment counter'),
      );
      expect(
        summary,
        contains(
          '- Widget tree: flt-semantics role=button label="Increment counter"',
        ),
      );
    });

    test('uses selection point as minimum send context', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'tagName': 'flt-glass-pane',
        'selectionPoint': {
          'available': true,
          'viewportX': 500,
          'viewportY': 320
        },
      });

      expect(context.hasMinimumSendContext, isTrue);
    });

    test('requires selector, visible text, or selected point context', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'tagName': 'div',
      });

      expect(context.hasMinimumSendContext, isFalse);
    });
  });

  group('browserElementTargetTechStack', () {
    test('identifies Vite TypeScript DOM context without Flutter guidance', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': '#root button.primary',
        'text': 'Save changes',
        'tagName': 'button',
        'attributes': {
          'data-framework': 'vite',
          'data-testid': 'save-button',
        },
        'domSnippet':
            '<button data-testid="save-button" class="primary">Save changes</button>',
        'sourceFile': 'src/components/SaveButton.tsx',
      });

      expect(
        browserElementTargetTechStack(context),
        'Vite client-side web app / TypeScript',
      );

      final prompt = formatBrowserElementChatPrompt(
        userRequest: 'make it blue',
        context: context,
        sourceTrace: const BrowserSourceTraceContext(
          status: 'available',
          method: BrowserSourceTraceMethod.sourceMap,
          confidence: BrowserSourceTraceConfidence.high,
          sourceFile: 'src/components/SaveButton.tsx',
          componentName: 'SaveButton',
        ),
      );

      expect(prompt,
          contains('Target technology: Vite client-side web app / TypeScript'));
      expect(prompt, contains('Do not assume Flutter'));
      expect(prompt, isNot(contains('Flutter widget context:')));
      expect(prompt, isNot(contains('- Flutter web surface:')));
    });

    test('identifies Flutter only when Flutter context is present', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:58022/',
        'selector': 'flt-semantics',
        'tagName': 'flt-semantics',
        'flutterContext': {
          'detected': true,
          'renderer': 'canvaskit',
          'semanticLabel': 'Increment counter',
        },
      });

      expect(browserElementTargetTechStack(context), 'Flutter web / Dart');
    });
  });

  group('browserElementInspectionScript', () {
    test('selects Flutter web canvas surfaces through pointer events', () {
      expect(browserElementInspectionScript,
          contains("document.addEventListener('pointerdown'"));
      expect(browserElementInspectionScript,
          contains("document.addEventListener('touchstart'"));
      expect(browserElementInspectionScript, contains('composedPath'));
      expect(browserElementInspectionScript, contains('elementFromPoint'));
      expect(browserElementInspectionScript, contains('elementsFromPoint'));
      expect(browserElementInspectionScript, contains('elementsFromPointDeep'));
      expect(
          browserElementInspectionScript, contains('bestInspectionCandidate'));
      expect(browserElementInspectionScript,
          contains('Match Flutter DevTools inspector semantics'));
      expect(browserElementInspectionScript, contains('shadowRoot'));
      expect(browserElementInspectionScript, contains('selectionPoint'));
      expect(browserElementInspectionScript, contains('hitTargetPath'));
      expect(browserElementInspectionScript, contains('flutterContext'));
      expect(browserElementInspectionScript, contains('closestFlutterSurface'));
      expect(browserElementInspectionScript,
          contains('nearestFlutterSemanticsPath'));
    });

    test('keeps selector fallback for page-level Flutter targets', () {
      expect(browserElementInspectionScript,
          contains("if (element === document.body) return 'body';"));
      expect(browserElementInspectionScript,
          contains("if (element === document.documentElement) return 'html';"));
    });
  });

  group('BrowserSourceTraceContext', () {
    test('formats unavailable trace status explicitly', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': '#save',
        'text': 'Save',
        'tagName': 'button',
      });

      final message = formatBrowserElementChatPrompt(
        userRequest: 'Make this primary.',
        context: context,
        sourceTrace: BrowserSourceTraceContext.unavailable(
          'No Flutter Inspector target matched this page.',
        ),
      );

      expect(message, contains('Source trace context:'));
      expect(message, contains('- Status: unavailable'));
      expect(message, contains('- Confidence: unavailable'));
      expect(
          message, contains('No Flutter Inspector target matched this page.'));
    });

    test('formats Flutter web surface context from browser inspection', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:58022/',
        'selector': 'flt-glass-pane',
        'text': '',
        'tagName': 'flt-glass-pane',
        'selectionPoint': {
          'available': true,
          'viewportX': 320,
          'viewportY': 240,
          'elementX': 320,
          'elementY': 240,
          'eventType': 'pointerdown',
        },
        'flutterContext': {
          'detected': true,
          'renderer': 'html',
          'semanticLabel': 'Increment counter',
          'semanticRole': 'button',
          'surfaceSelector': 'flutter-view > flt-glass-pane',
          'surfaceDescription': 'flt-glass-pane',
          'nearestSemanticsPath': [
            'flt-semantics role=button label="Increment counter"',
          ],
        },
      });

      final message = formatBrowserElementChatPrompt(
        userRequest: 'Make this button bigger.',
        context: context,
      );

      expect(message, contains('- Flutter web surface: detected'));
      expect(message, contains('- Flutter renderer: html'));
      expect(
          message,
          contains(
              '- Flutter surface selector: flutter-view > flt-glass-pane'));
      expect(
          message,
          contains(
              '- Flutter semantics: label="Increment counter"; role=button'));
      expect(message,
          contains('flt-semantics role=button label="Increment counter"'));
      expect(
          message,
          contains(
              'use the selected point, Flutter context, and hit-test path'));
    });

    test('formats exact Flutter inspector source context', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': 'flt-glass-pane',
        'text': 'Counter',
        'tagName': 'flt-glass-pane',
      });

      final message = formatBrowserElementChatPrompt(
        userRequest: 'Move the counter down.',
        context: context,
        sourceTrace: const BrowserSourceTraceContext(
          status: 'available',
          method: BrowserSourceTraceMethod.flutterInspector,
          confidence: BrowserSourceTraceConfidence.exact,
          sourceFile: 'lib/main.dart',
          sourceLine: 42,
          sourceColumn: 13,
          componentName: 'CounterPage',
          packageName: 'demo_app',
          widgetTreeSnippet: 'CounterPage ← Scaffold ← Text',
          statusMessage: 'Matched selected render object.',
        ),
      );

      expect(message, contains('- Method: flutter-inspector'));
      expect(message, contains('- Source: lib/main.dart:42:13'));
      expect(message, contains('- Component/widget: CounterPage'));
      expect(message, contains('CounterPage ← Scaffold ← Text'));
    });
  });

  group('traceBrowserElementSource', () {
    test('returns DOM-only unavailable trace without a target', () async {
      final context = BrowserElementContext.fromJson({
        'url': 'https://example.com/',
        'selector': 'main',
        'text': 'Hello',
      });

      final trace = await traceBrowserElementSource(context);

      expect(trace.status, 'unavailable');
      expect(trace.method, BrowserSourceTraceMethod.unavailable);
      expect(trace.confidence, BrowserSourceTraceConfidence.unavailable);
      expect(trace.statusMessage, contains('No inspector target configured'));
    });

    test('returns partial manual target trace when configured', () async {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': '#counter',
        'text': 'Counter',
      });

      final trace = await traceBrowserElementSource(
        context,
        target: FlutterInspectorTarget(
          id: 'vm-1',
          label: 'Flutter web app',
          vmServiceUri: 'ws://127.0.0.1:12345/ws',
          pageUri: Uri.parse('http://localhost:5173/'),
        ),
      );

      expect(trace.status, 'partial');
      expect(trace.method, BrowserSourceTraceMethod.manualTarget);
      expect(trace.confidence, BrowserSourceTraceConfidence.low);
      expect(trace.componentName, 'Flutter web app');
      expect(trace.statusMessage, contains('exact DOM-to-widget mapping'));
    });

    test('matches inspector targets by page host and port', () {
      final target = FlutterInspectorTarget(
        id: 'vm-1',
        label: 'Flutter web app',
        vmServiceUri: 'ws://127.0.0.1:12345/ws',
        pageUri: Uri.parse('http://localhost:5173/'),
        discovered: true,
      );

      expect(target.matchesPage(Uri.parse('http://LOCALHOST:5173/counter')),
          isTrue);
      expect(target.matchesPage(Uri.parse('http://localhost:3000/')), isFalse);
    });
  });

  group('FlutterInspectorTarget', () {
    test('matches page by host and port', () {
      final target = FlutterInspectorTarget(
        id: 'vm-1',
        label: 'Flutter web',
        vmServiceUri: 'http://127.0.0.1:54321/abc=/',
        pageUri: Uri(scheme: 'http', host: 'localhost', port: 5173),
        discovered: true,
      );

      expect(target.matchesPage(Uri.parse('http://localhost:5173/counter')),
          isTrue);
      expect(target.matchesPage(Uri.parse('http://localhost:3000/')), isFalse);
    });
  });

  group('formatBrowserElementChatPrompt', () {
    test('formats user request and rich element context', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': '#hero-title',
        'text': 'Welcome',
        'tagName': 'h1',
        'id': 'hero-title',
        'classes': ['headline'],
        'domSnippet': '<h1 id="hero-title" class="headline">Welcome</h1>',
        'rect': {'x': 24, 'y': 80, 'width': 640, 'height': 72},
        'viewport': {'width': 1280, 'height': 800, 'devicePixelRatio': 1},
        'computedStyles': {'font-size': '56px', 'color': 'rgb(255, 255, 255)'},
        'selectionPoint': {
          'available': true,
          'viewportX': 344,
          'viewportY': 116,
          'pageX': 344,
          'pageY': 116,
          'elementX': 320,
          'elementY': 36,
          'eventType': 'pointerdown',
        },
        'hitTargetPath': [
          '#hero-title [text="Welcome"]',
          'main',
        ],
      });

      final message = formatBrowserElementChatPrompt(
        userRequest: 'Make this headline shorter and blue.',
        context: context,
      );

      expect(message, contains('Update the selected browser preview element:'));
      expect(message, contains('Make this headline shorter and blue.'));
      expect(message, contains('- URL: http://localhost:5173/'));
      expect(message, contains('- Selector: #hero-title'));
      expect(message, contains('- Element: h1#hero-title.headline'));
      expect(message, contains('font-size: 56px'));
      expect(message, contains('- Selection source: pointerdown'));
      expect(
          message,
          contains(
              '- Selected point: viewport 344,116 (26.9% across, 14.5% down viewport); inside element 320,36 (50% across, 50% down element)'));
      expect(message,
          contains('- Hit test path: #hero-title [text="Welcome"] -> main'));
      expect(message, contains('<h1 id="hero-title"'));
      expect(message, contains('Source trace context:'));
      expect(message, contains('Source tracing was not configured.'));
    });

    test('notes partial context when extraction is partial', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'text': 'Only text',
      });

      final message = formatBrowserElementChatPrompt(
        userRequest: 'Update this copy.',
        context: context,
      );

      expect(message, contains('Context extraction was partial.'));
    });

    test('marks Flutter render surfaces as point-based selections', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': 'flt-glass-pane',
        'tagName': 'flt-glass-pane',
        'rect': {'x': 0, 'y': 0, 'width': 1200, 'height': 800},
        'viewport': {'width': 1200, 'height': 800, 'devicePixelRatio': 1},
        'selectionPoint': {
          'available': true,
          'viewportX': 840,
          'viewportY': 260,
          'elementX': 840,
          'elementY': 260,
          'eventType': 'pointerdown',
        },
      });

      final message = formatBrowserElementChatPrompt(
        userRequest: 'Move this button.',
        context: context,
      );

      expect(message, contains('rendered Flutter surface'));
      expect(message, contains('70% across, 32.5% down viewport'));
    });

    test('formats compact display text from accessible labels first', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': '#save-button',
        'text': 'Save changes',
        'tagName': 'button',
        'id': 'save-button',
        'classes': ['primary'],
        'attributes': {
          'aria-label': 'Save project',
          'title': 'Save title fallback',
        },
        'domSnippet':
            '<button id="save-button" aria-label="Save project">Save changes</button>',
      });

      final displayText = formatBrowserElementChatDisplayText(
        userRequest: 'Make this primary.',
        context: context,
      );

      expect(displayText, 'Inspect Save project');
      expect(displayText, isNot(contains('Make this primary.')));
      expect(displayText, isNot(contains('Selected browser element context')));
      expect(displayText, isNot(contains('<button')));
    });

    test(
        'display text falls back through title text selector tag and generic label',
        () {
      final titleContext = BrowserElementContext.fromJson({
        'tagName': 'button',
        'attributes': {'title': 'Open settings'},
      });
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: titleContext,
        ),
        'Inspect Open settings',
      );

      final textContext = BrowserElementContext.fromJson({
        'tagName': 'span',
        'text': 'Account menu',
      });
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: textContext,
        ),
        'Inspect Account menu',
      );

      final selectorContext = BrowserElementContext.fromJson({
        'selector': 'main > button.primary',
        'tagName': 'button',
      });
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: selectorContext,
        ),
        'Inspect main > button.primary',
      );

      final tagContext = BrowserElementContext.fromJson({
        'tagName': 'section',
      });
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: tagContext,
        ),
        'Inspect section',
      );

      final genericContext = BrowserElementContext.fromJson({});
      expect(
        formatBrowserElementChatDisplayText(
          userRequest: 'Update this.',
          context: genericContext,
        ),
        'Inspect selected element',
      );
    });

    test(
        'inspect submission pair keeps full input separate from compact display text',
        () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selector': '#save-button',
        'text': 'Save changes',
        'tagName': 'button',
        'attributes': {'aria-label': 'Save project'},
        'domSnippet': '<button id="save-button">Save changes</button>',
        'selectionPoint': {
          'available': true,
          'viewportX': 100,
          'viewportY': 50,
          'elementX': 20,
          'elementY': 10,
          'eventType': 'pointerdown',
        },
      });

      final fullInput = formatBrowserElementChatPrompt(
        userRequest: 'Make this primary.',
        context: context,
      );
      final displayText = formatBrowserElementChatDisplayText(
        userRequest: 'Make this primary.',
        context: context,
      );

      expect(
          fullInput, contains('Update the selected browser preview element:'));
      expect(fullInput, contains('Selected browser element context:'));
      expect(fullInput, contains('Make this primary.'));
      expect(displayText, 'Inspect Save project');
      expect(displayText, isNot(contains('Make this primary.')));
      expect(displayText, isNot(contains('Selected browser element context:')));
    });

    test('partial pointer context remains sendable and includes precise point',
        () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'selectionPoint': {
          'available': true,
          'viewportX': 300,
          'viewportY': 200,
          'pageX': 300,
          'pageY': 200,
          'elementX': 20,
          'elementY': 10,
          'eventType': 'pointerdown',
        },
        'hitTargetPath': ['flt-glass-pane', 'body'],
      });

      expect(context.hasMinimumSendContext, isTrue);

      final message = formatBrowserElementChatPrompt(
        userRequest: 'Fix the clicked item.',
        context: context,
      );

      expect(message, contains('Fix the clicked item.'));
      expect(message, contains('- Selection source: pointerdown'));
      expect(message, contains('- Selected point: viewport 300,200'));
      expect(message, contains('- Hit test path: flt-glass-pane -> body'));
      expect(message, contains('Context extraction was partial.'));
    });
  });

  group('browserPreviewActionLabel', () {
    test('uses direct label for one URL', () {
      final urls = detectLocalPreviewUrls('http://localhost:5173/');

      expect(browserPreviewActionLabel(urls), 'Open Browser');
    });

    test('mentions count for multiple URLs', () {
      final urls = detectLocalPreviewUrls(
        'http://localhost:5173/ and http://127.0.0.1:3000/',
      );

      expect(browserPreviewActionLabel(urls), 'Open Browser (2)');
    });
  });
}
