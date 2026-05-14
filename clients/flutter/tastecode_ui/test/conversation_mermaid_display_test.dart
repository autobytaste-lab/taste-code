import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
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
    expect(find.text('Fake Mermaid WebView'), findsOneWidget);
    expect(webViews.loadedHtml, hasLength(1));
    expect(webViews.loadedHtml.single, contains('mermaid@11'));
    expect(webViews.loadedHtml.single, contains('window.mermaid.render'));
    expect(webViews.loadedHtml.single, contains('graph TD'));
    expect(find.textContaining('```mermaid'), findsNothing);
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
    expect(find.text('Fake Mermaid WebView'), findsOneWidget);
    expect(webViews.loadedHtml, hasLength(1));
    expect(webViews.loadedHtml.single, contains('window.mermaid.render'));
    expect(webViews.loadedHtml.single, contains('A[Start] --> B[Done]'));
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

  @override
  PlatformWebViewController createPlatformWebViewController(
    PlatformWebViewControllerCreationParams params,
  ) {
    return _TestWebViewController(params, loadedHtml);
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
  _TestWebViewController(super.params, this.loadedHtml)
      : super.implementation();

  final List<String> loadedHtml;

  @override
  Future<void> loadHtmlString(String html, {String? baseUrl}) async {
    loadedHtml.add(html);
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
  ) async {}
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
