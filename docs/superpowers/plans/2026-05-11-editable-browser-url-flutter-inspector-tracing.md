# Editable Browser URL and Inspector Source Tracing Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add in-place editable HTTP/HTTPS navigation to the right-panel Browser tab and enrich selected browser element chat prompts with structured source tracing status.

**Architecture:** Keep `_BrowserPanelView` as the WebView owner, but move URL normalization, navigation state, trace models, and chat formatting into focused helpers in `browser_preview.dart`. Implement source tracing as a best-effort data model and formatter first, with DOM-only fallback and explicit `unavailable` trace status; wire runtime/VM discovery as a later task behind small interfaces so the Browser UX works for all pages immediately.

**Tech Stack:** Flutter/Dart, `webview_flutter`, `webview_flutter_wkwebview`, existing `part of '../../main.dart'` domain files, Flutter widget/unit tests via `flutter test`.

---

## File Structure

- Modify `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
  - Add browser address normalization helpers.
  - Add `BrowserNavigationState`.
  - Add `BrowserSourceTraceContext`, `BrowserSourceTraceConfidence`, and `BrowserSourceTraceMethod`.
  - Extend `formatBrowserElementChatPrompt` to accept optional source trace context.
- Modify `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Keep `_BrowserPanelTab.id` stable while typed navigation changes the displayed/current URI.
  - Replace static toolbar URL text with address field, go/reload/external/inspect controls, inline errors, and load status.
  - Update `_BrowserPanelViewState` to track current URI, address input, loading/error state, and selected trace context.
- Modify `clients/flutter/tastecode_ui/lib/main.dart`
  - Update `_submitBrowserElementPrompt` to pass source trace context once `_BrowserPanelView` exposes it.
  - Add a callback shape only if private widget boundaries require it; otherwise keep existing callback and attach trace context before calling the formatter inside `_BrowserPanelView`.
- Modify `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
  - Add unit tests for address normalization, navigation state, source trace parsing/formatting.
- Modify `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add Browser toolbar widget tests for editable address field, invalid input, and in-place tab identity behavior.

---

### Task 1: Browser Address Normalization Helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [x] **Step 1: Write failing address normalization tests**

Add this group to `clients/flutter/tastecode_ui/test/browser_preview_test.dart` after the `detectLocalPreviewUrls` tests:

```dart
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
    expect(normalizeBrowserAddressInput('file:///tmp/index.html').error,
        'Enter an http:// or https:// URL.');
    expect(normalizeBrowserAddressInput('javascript:alert(1)').error,
        'Enter an http:// or https:// URL.');
  });

  test('rejects invalid host input', () {
    final result = normalizeBrowserAddressInput('not a url');

    expect(result.isValid, isFalse);
    expect(result.error, 'Enter a valid URL.');
  });
});
```

- [x] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name normalizeBrowserAddressInput
```

Expected: FAIL with `Method not found: 'normalizeBrowserAddressInput'` or equivalent undefined symbol errors.

- [x] **Step 3: Implement minimal address helper**

Add this code near `BrowserPanelTabData` in `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`:

```dart
class BrowserAddressResult {
  const BrowserAddressResult._({
    required this.uri,
    required this.error,
  });

  factory BrowserAddressResult.valid(Uri uri) =>
      BrowserAddressResult._(uri: uri, error: '');

  factory BrowserAddressResult.invalid(String error) =>
      BrowserAddressResult._(uri: Uri(), error: error);

  final Uri uri;
  final String error;

  bool get isValid => error.isEmpty;
}

BrowserAddressResult normalizeBrowserAddressInput(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty) {
    return BrowserAddressResult.invalid('Enter a URL.');
  }

  final withScheme = _browserAddressWithDefaultScheme(trimmed);
  final uri = Uri.tryParse(withScheme);
  if (uri == null || uri.host.trim().isEmpty) {
    return BrowserAddressResult.invalid('Enter a valid URL.');
  }

  final scheme = uri.scheme.toLowerCase();
  if (scheme != 'http' && scheme != 'https') {
    return BrowserAddressResult.invalid('Enter an http:// or https:// URL.');
  }

  final normalizedPath = uri.path.isEmpty ? '/' : uri.path;
  return BrowserAddressResult.valid(
    uri.replace(
      scheme: scheme,
      host: uri.host.toLowerCase(),
      path: normalizedPath,
    ),
  );
}

String _browserAddressWithDefaultScheme(String input) {
  final parsed = Uri.tryParse(input);
  if (parsed != null && parsed.scheme.isNotEmpty) {
    return input;
  }
  final firstSlash = input.indexOf('/');
  final authority = firstSlash == -1 ? input : input.substring(0, firstSlash);
  final host = authority.split(':').first.toLowerCase();
  final local = host == 'localhost' || host == '127.0.0.1' || host == '[::1]';
  return '${local ? 'http' : 'https'}://$input';
}
```

- [x] **Step 4: Run tests to verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name normalizeBrowserAddressInput
```

Expected: PASS.

- [x] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart
git commit -m "feat: normalize browser address input"
```

---

### Task 2: Browser Navigation State Model

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [x] **Step 1: Write failing navigation state tests**

Add this group after the address normalization group:

```dart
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
    final loaded = loading.finishNavigation(Uri.parse('https://example.com/docs'));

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

    expect(state.withAddressError('Enter a valid URL.').errorText,
        'Enter a valid URL.');
    expect(state.withLoadError('Preview load failed').loading, isFalse);
    expect(state.withLoadError('Preview load failed').errorText,
        'Preview load failed');
  });
});
```

- [x] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name BrowserNavigationState
```

Expected: FAIL with `Undefined name 'BrowserNavigationState'`.

- [x] **Step 3: Implement immutable navigation state**

Add this below `BrowserAddressResult` in `browser_preview.dart`:

```dart
class BrowserNavigationState {
  const BrowserNavigationState({
    required this.currentUri,
    required this.addressText,
    required this.loading,
    required this.errorText,
  });

  factory BrowserNavigationState.initial(Uri uri) {
    return BrowserNavigationState(
      currentUri: uri,
      addressText: uri.toString(),
      loading: false,
      errorText: '',
    );
  }

  final Uri currentUri;
  final String addressText;
  final bool loading;
  final String errorText;

  BrowserNavigationState copyWith({
    Uri? currentUri,
    String? addressText,
    bool? loading,
    String? errorText,
  }) {
    return BrowserNavigationState(
      currentUri: currentUri ?? this.currentUri,
      addressText: addressText ?? this.addressText,
      loading: loading ?? this.loading,
      errorText: errorText ?? this.errorText,
    );
  }

  BrowserNavigationState startNavigation(Uri uri) {
    return copyWith(
      currentUri: uri,
      addressText: uri.toString(),
      loading: true,
      errorText: '',
    );
  }

  BrowserNavigationState finishNavigation(Uri uri) {
    return copyWith(
      currentUri: uri,
      addressText: uri.toString(),
      loading: false,
      errorText: '',
    );
  }

  BrowserNavigationState withAddressText(String value) {
    return copyWith(addressText: value, errorText: '');
  }

  BrowserNavigationState withAddressError(String value) {
    return copyWith(loading: false, errorText: value);
  }

  BrowserNavigationState withLoadError(String value) {
    return copyWith(loading: false, errorText: value);
  }
}
```

- [x] **Step 4: Run tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name BrowserNavigationState
```

Expected: PASS.

- [x] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart
git commit -m "feat: track browser navigation state"
```

---

### Task 3: Source Trace Context Model and Formatter

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [x] **Step 1: Write failing source trace formatter tests**

Add to `browser_preview_test.dart` inside the `BrowserElementContext` or formatter group:

```dart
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
    expect(message, contains('No Flutter Inspector target matched this page.'));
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
```

- [x] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name BrowserSourceTraceContext
```

Expected: FAIL because `BrowserSourceTraceContext` and `sourceTrace` are undefined.

- [x] **Step 3: Implement trace model and extend formatter**

Add this above `formatBrowserElementChatPrompt` in `browser_preview.dart`:

```dart
enum BrowserSourceTraceMethod {
  sourceMap,
  flutterInspector,
  manualTarget,
  runtimeDiscoveredTarget,
  unavailable,
}

enum BrowserSourceTraceConfidence { exact, high, medium, low, unavailable }

extension BrowserSourceTraceMethodLabel on BrowserSourceTraceMethod {
  String get label {
    switch (this) {
      case BrowserSourceTraceMethod.sourceMap:
        return 'source-map';
      case BrowserSourceTraceMethod.flutterInspector:
        return 'flutter-inspector';
      case BrowserSourceTraceMethod.manualTarget:
        return 'manual-target';
      case BrowserSourceTraceMethod.runtimeDiscoveredTarget:
        return 'runtime-discovered-target';
      case BrowserSourceTraceMethod.unavailable:
        return 'unavailable';
    }
  }
}

class BrowserSourceTraceContext {
  const BrowserSourceTraceContext({
    required this.status,
    required this.method,
    required this.confidence,
    this.sourceFile = '',
    this.sourceLine = 0,
    this.sourceColumn = 0,
    this.componentName = '',
    this.packageName = '',
    this.widgetTreeSnippet = '',
    this.statusMessage = '',
  });

  factory BrowserSourceTraceContext.unavailable(String message) {
    return BrowserSourceTraceContext(
      status: 'unavailable',
      method: BrowserSourceTraceMethod.unavailable,
      confidence: BrowserSourceTraceConfidence.unavailable,
      statusMessage: message,
    );
  }

  final String status;
  final BrowserSourceTraceMethod method;
  final BrowserSourceTraceConfidence confidence;
  final String sourceFile;
  final int sourceLine;
  final int sourceColumn;
  final String componentName;
  final String packageName;
  final String widgetTreeSnippet;
  final String statusMessage;

  bool get hasSourceLocation => sourceFile.trim().isNotEmpty;

  String get sourceLocation {
    if (!hasSourceLocation) {
      return 'unavailable';
    }
    final line = sourceLine > 0 ? ':$sourceLine' : '';
    final column = sourceColumn > 0 ? ':$sourceColumn' : '';
    return '$sourceFile$line$column';
  }
}
```

Change the formatter signature and append source trace output:

```dart
String formatBrowserElementChatPrompt({
  required String userRequest,
  required BrowserElementContext context,
  BrowserSourceTraceContext? sourceTrace,
}) {
  final request = userRequest.trim();
  final trace = sourceTrace ??
      BrowserSourceTraceContext.unavailable('Source tracing was not configured.');
  final styles = context.computedStyles.entries
      .take(16)
      .map((entry) => '${entry.key}: ${entry.value}')
      .join('; ');
  final buffer = StringBuffer()
    ..writeln('Update the selected browser preview element:')
    ..writeln()
    ..writeln('User request:')
    ..writeln(request)
    ..writeln()
    ..writeln('Selected browser element context:')
    ..writeln('- URL: ${context.url.isEmpty ? 'unknown' : context.url}')
    ..writeln(
      '- Selector: ${context.selector.isEmpty ? 'unavailable' : context.selector}',
    )
    ..writeln('- Element: ${context.elementLabel}')
    ..writeln('- Text: ${context.text.isEmpty ? 'unavailable' : context.text}')
    ..writeln(
      '- Bounds: ${context.rect.summary} in viewport ${context.viewport.summary}',
    )
    ..writeln('- Key styles: ${styles.isEmpty ? 'unavailable' : styles}');
  if (context.isPartial) {
    buffer.writeln(
      '- Note: Context extraction was partial. Use the available selector/text and inspect the codebase before editing.',
    );
  }
  buffer
    ..writeln()
    ..writeln('DOM snippet:')
    ..writeln(context.domSnippet.isEmpty ? 'unavailable' : context.domSnippet)
    ..writeln()
    ..writeln('Source trace context:')
    ..writeln('- Status: ${trace.status.trim().isEmpty ? 'unavailable' : trace.status}')
    ..writeln('- Method: ${trace.method.label}')
    ..writeln('- Confidence: ${trace.confidence.name}')
    ..writeln('- Source: ${trace.sourceLocation}');
  if (trace.componentName.trim().isNotEmpty) {
    buffer.writeln('- Component/widget: ${trace.componentName.trim()}');
  }
  if (trace.packageName.trim().isNotEmpty) {
    buffer.writeln('- Package/library: ${trace.packageName.trim()}');
  }
  if (trace.statusMessage.trim().isNotEmpty) {
    buffer.writeln('- Trace note: ${trace.statusMessage.trim()}');
  }
  if (trace.widgetTreeSnippet.trim().isNotEmpty) {
    buffer
      ..writeln()
      ..writeln('Flutter widget context:')
      ..writeln(trace.widgetTreeSnippet.trim());
  }
  return buffer.toString().trimRight();
}
```

- [x] **Step 4: Run formatter tests and existing browser tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: PASS. If existing tests still assert `Selected element context:`, update them to `Selected browser element context:` because this matches the approved spec wording.

- [x] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart
git commit -m "feat: format browser source trace context"
```

---

### Task 4: Editable Browser Toolbar UI

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Write failing widget test for address field presence**

Add a test near existing right-panel Browser tests in `widget_test.dart`:

```dart
testWidgets('Browser tab shows editable address field', (tester) async {
  await pumpTasteCodeAppWithBrowserTab(
    tester,
    browserUri: Uri.parse('http://localhost:5173/'),
  );

  expect(find.byKey(const ValueKey('browser-address-field')), findsOneWidget);
  expect(find.widgetWithText(TextField, 'http://localhost:5173/'), findsOneWidget);
  expect(find.byTooltip('Navigate browser preview'), findsOneWidget);
});
```

If the test harness does not already have `pumpTasteCodeAppWithBrowserTab`, add this helper in the same test file using the existing app pump helper and trigger the existing **Open Browser** action from a detected localhost assistant message:

```dart
Future<void> pumpTasteCodeAppWithBrowserTab(
  WidgetTester tester, {
  required Uri browserUri,
}) async {
  await pumpTasteCodeApp(
    tester,
    initialAssistantText: 'Preview ready at ${browserUri.toString()}',
  );
  await tester.tap(find.text('Open Browser'));
  await tester.pumpAndSettle();
}
```

- [x] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "Browser tab shows editable address field"
```

Expected: FAIL because the toolbar currently renders URL as `Text`, not `TextField`.

- [x] **Step 3: Update toolbar constructor and UI**

In `_BrowserPreviewToolbar`, replace `final _BrowserPanelTab tab;` with navigation/address fields:

```dart
final BrowserNavigationState navigationState;
final TextEditingController addressController;
final FocusNode addressFocusNode;
final ValueChanged<String> onAddressChanged;
final VoidCallback onNavigate;
```

Replace the static URL `Expanded(child: Text(tab.uri.toString(), ...))` with:

```dart
Expanded(
  flex: 3,
  child: TextField(
    key: const ValueKey('browser-address-field'),
    controller: addressController,
    focusNode: addressFocusNode,
    enabled: !busy,
    minLines: 1,
    maxLines: 1,
    textInputAction: TextInputAction.go,
    style: const TextStyle(color: _text, fontSize: 12),
    decoration: InputDecoration(
      isDense: true,
      prefixIcon: const Icon(Icons.language, size: 15, color: _muted),
      prefixIconConstraints: const BoxConstraints(minWidth: 30),
      hintText: 'https://example.com',
      hintStyle: const TextStyle(color: _muted),
      errorText: navigationState.errorText.trim().isEmpty
          ? null
          : navigationState.errorText,
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(9)),
      contentPadding: const EdgeInsets.symmetric(horizontal: 8, vertical: 8),
    ),
    onChanged: onAddressChanged,
    onSubmitted: (_) => onNavigate(),
  ),
),
const SizedBox(width: 8),
IconButton(
  tooltip: 'Navigate browser preview',
  onPressed: busy ? null : onNavigate,
  icon: const Icon(Icons.arrow_forward, size: 18, color: _muted),
),
```

Keep status text, Inspect, Reload, and external buttons after the navigate button. Add `navigationState`, `addressController`, `addressFocusNode`, `onAddressChanged`, and `onNavigate` to the `_BrowserPreviewToolbar` constructor.

- [x] **Step 4: Update `_BrowserPanelViewState` to own the address controller**

Add fields:

```dart
late BrowserNavigationState _navigationState;
late final TextEditingController _addressController;
final _addressFocusNode = FocusNode();
```

In `initState`, before creating the WebView controller:

```dart
_navigationState = BrowserNavigationState.initial(widget.tab.uri);
_addressController = TextEditingController(text: _navigationState.addressText);
```

In `dispose`:

```dart
_addressController.dispose();
_addressFocusNode.dispose();
```

Pass these values to `_BrowserPreviewToolbar`:

```dart
_BrowserPreviewToolbar(
  navigationState: _navigationState,
  addressController: _addressController,
  addressFocusNode: _addressFocusNode,
  inspecting: _inspectEnabled,
  busy: _bridgeBusy || _navigationState.loading,
  statusText: _statusText,
  onAddressChanged: _handleAddressChanged,
  onNavigate: () => unawaited(_navigateAddress()),
  onToggleInspect: _toggleInspection,
  onReload: () => unawaited(_reloadCurrentPage()),
  onOpenExternal: widget.onOpenExternal,
),
```

- [x] **Step 5: Add temporary handlers that compile**

Add methods in `_BrowserPanelViewState`:

```dart
void _handleAddressChanged(String value) {
  setState(() {
    _navigationState = _navigationState.withAddressText(value);
  });
}

Future<void> _navigateAddress() async {
  final result = normalizeBrowserAddressInput(_addressController.text);
  if (!result.isValid) {
    setState(() {
      _navigationState = _navigationState.withAddressError(result.error);
    });
    return;
  }
  setState(() {
    _navigationState = _navigationState.startNavigation(result.uri);
    _statusText = 'Loading…';
    _selectedElement = null;
  });
  await _loadBrowserPreviewUri(_controller, result.uri);
}

Future<void> _reloadCurrentPage() async {
  setState(() {
    _navigationState = _navigationState.startNavigation(_navigationState.currentUri);
    _statusText = 'Reloading…';
  });
  await _loadBrowserPreviewUri(_controller, _navigationState.currentUri);
}
```

- [x] **Step 6: Run widget test**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "Browser tab shows editable address field"
```

Expected: PASS.

- [x] **Step 7: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add editable browser address bar"
```

---

### Task 5: In-Place Navigation and WebView URL Synchronization

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Write failing invalid URL widget test**

Add this test near the previous Browser toolbar test:

```dart
testWidgets('Browser address bar rejects unsupported schemes in place',
    (tester) async {
  await pumpTasteCodeAppWithBrowserTab(
    tester,
    browserUri: Uri.parse('http://localhost:5173/'),
  );

  await tester.enterText(
    find.byKey(const ValueKey('browser-address-field')),
    'file:///tmp/index.html',
  );
  await tester.testTextInput.receiveAction(TextInputAction.go);
  await tester.pumpAndSettle();

  expect(find.text('Enter an http:// or https:// URL.'), findsOneWidget);
  expect(find.textContaining('http://localhost:5173/'), findsWidgets);
});
```

- [x] **Step 2: Run test to verify behavior**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "Browser address bar rejects unsupported schemes in place"
```

Expected before Task 4 completion: FAIL. Expected after Task 4 partial implementation: PASS or FAIL only if the existing test harness cannot construct WebView on the current platform; if WebView platform errors occur, move toolbar rendering into a smaller widget test by extracting `_BrowserPreviewToolbar` test harness in the same file.

- [x] **Step 3: Update WebView navigation delegate for success/error URL sync**

In `_BrowserPanelViewState.initState`, replace the `NavigationDelegate` callbacks with:

```dart
NavigationDelegate(
  onPageStarted: (url) {
    final uri = Uri.tryParse(url);
    setState(() {
      if (uri != null) {
        _navigationState = _navigationState.startNavigation(uri);
        if (!_addressFocusNode.hasFocus) {
          _addressController.text = uri.toString();
        }
      } else {
        _navigationState = _navigationState.copyWith(loading: true);
      }
      _statusText = 'Loading…';
    });
  },
  onPageFinished: (url) {
    final uri = Uri.tryParse(url) ?? _navigationState.currentUri;
    setState(() {
      _navigationState = _navigationState.finishNavigation(uri);
      if (!_addressFocusNode.hasFocus) {
        _addressController.text = uri.toString();
      }
      _statusText = _inspectEnabled ? 'Inspect mode on' : '';
    });
    if (_inspectEnabled) {
      unawaited(_enableInspection());
    }
  },
  onUrlChange: (change) {
    final next = change.url;
    final uri = next == null ? null : Uri.tryParse(next);
    if (uri == null) {
      return;
    }
    setState(() {
      _navigationState = _navigationState.copyWith(
        currentUri: uri,
        addressText: uri.toString(),
      );
      if (!_addressFocusNode.hasFocus) {
        _addressController.text = uri.toString();
      }
    });
  },
  onWebResourceError: (error) {
    setState(() {
      _navigationState = _navigationState.withLoadError('Preview load failed');
      _statusText = 'Preview load failed';
    });
  },
)
```

- [x] **Step 4: Update reload and external-open behavior to current URI**

Change `_BrowserPanelView` constructor callback from `VoidCallback onOpenExternal` to `ValueChanged<Uri> onOpenExternalUri`, or keep the public callback and add a local external button callback that calls a new parent callback. Minimal private widget change:

```dart
final ValueChanged<Uri> onOpenExternalUri;
```

Update the call site in `_ReviewPanel.build`:

```dart
_BrowserPanelView(
  tab: selectedBrowserTab,
  onOpenExternalUri: (uri) => onOpenBrowserTabExternally(
    _BrowserPanelTab(id: uri.toString(), uri: uri, title: uri.host),
  ),
  onSubmitElementPrompt: onSubmitBrowserElementPrompt,
)
```

In toolbar pass:

```dart
onOpenExternal: () => widget.onOpenExternalUri(_navigationState.currentUri),
```

- [x] **Step 5: Run focused widget/browser tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart test/widget_test.dart --plain-name Browser
```

Expected: PASS for Browser-named tests.

- [x] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: navigate browser tab in place"
```

---

### Task 6: DOM-Only Trace Service Hook

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [x] **Step 1: Write failing trace service tests**

Add to `browser_preview_test.dart`:

```dart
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
});
```

- [x] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name traceBrowserElementSource
```

Expected: FAIL because `traceBrowserElementSource` is undefined.

- [x] **Step 3: Add v1 trace service fallback**

Add this below `BrowserSourceTraceContext`:

```dart
Future<BrowserSourceTraceContext> traceBrowserElementSource(
  BrowserElementContext context, {
  FlutterInspectorTarget? target,
}) async {
  if (target == null || target.vmServiceUri.trim().isEmpty) {
    return BrowserSourceTraceContext.unavailable(
      'No inspector target configured; using DOM-only browser context.',
    );
  }
  return BrowserSourceTraceContext(
    status: 'partial',
    method: target.discovered
        ? BrowserSourceTraceMethod.runtimeDiscoveredTarget
        : BrowserSourceTraceMethod.manualTarget,
    confidence: BrowserSourceTraceConfidence.low,
    componentName: target.label,
    statusMessage:
        'Inspector target is configured, but exact DOM-to-widget mapping is not available yet.',
  );
}

class FlutterInspectorTarget {
  const FlutterInspectorTarget({
    required this.id,
    required this.label,
    required this.vmServiceUri,
    required this.pageUri,
    this.discovered = false,
  });

  final String id;
  final String label;
  final String vmServiceUri;
  final Uri pageUri;
  final bool discovered;

  bool matchesPage(Uri uri) {
    return pageUri.host.toLowerCase() == uri.host.toLowerCase() &&
        pageUri.port == uri.port;
  }
}
```

- [x] **Step 4: Wire trace service before showing prompt card**

In `_BrowserPanelViewState`, add:

```dart
BrowserSourceTraceContext? _selectedSourceTrace;
```

In `BrowserElementSelected` channel callback, replace direct `setState` with:

```dart
setState(() {
  _selectedElement = context;
  _selectedSourceTrace = BrowserSourceTraceContext.unavailable(
    'Source tracing is pending.',
  );
  _statusText = 'Tracing selected element…';
});
unawaited(_traceSelectedElement(context));
```

Add method:

```dart
Future<void> _traceSelectedElement(BrowserElementContext context) async {
  final trace = await traceBrowserElementSource(context);
  if (!mounted || _selectedElement != context) {
    return;
  }
  setState(() {
    _selectedSourceTrace = trace;
    _statusText = trace.status == 'unavailable'
        ? 'DOM context selected'
        : 'Source context selected';
  });
}
```

Clear `_selectedSourceTrace` in `_cancelElementPrompt`, `_disableInspection`, and successful send.

- [x] **Step 5: Run tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: PASS.

- [x] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart
git commit -m "feat: attach browser trace fallback"
```

---

### Task 7: Submit Element Prompt With Trace Context

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [x] **Step 1: Update callback signatures**

Change `ReviewPanel.onSubmitBrowserElementPrompt` in `review_panel.dart` from:

```dart
final Future<void> Function(String prompt, BrowserElementContext context)
    onSubmitBrowserElementPrompt;
```

to:

```dart
final Future<void> Function(
  String prompt,
  BrowserElementContext context,
  BrowserSourceTraceContext sourceTrace,
) onSubmitBrowserElementPrompt;
```

Update `_BrowserPanelView.onSubmitElementPrompt` to the same signature.

- [x] **Step 2: Update `_sendElementPrompt` to pass trace**

In `_sendElementPrompt`, before calling the callback:

```dart
final trace = _selectedSourceTrace ??
    BrowserSourceTraceContext.unavailable('Source tracing was unavailable.');
await widget.onSubmitElementPrompt(prompt, context, trace);
```

- [x] **Step 3: Update `main.dart` callback implementation**

Change `_submitBrowserElementPrompt` in `clients/flutter/tastecode_ui/lib/main.dart` to:

```dart
Future<void> _submitBrowserElementPrompt(
  String prompt,
  BrowserElementContext context,
  BrowserSourceTraceContext sourceTrace,
) async {
  final trimmed = prompt.trim();
  if (trimmed.isEmpty || !context.hasMinimumSendContext) {
    return;
  }
  final message = formatBrowserElementChatPrompt(
    userRequest: trimmed,
    context: context,
    sourceTrace: sourceTrace,
  );
  await _submitPrompt(message);
}
```

Update every `ReviewPanel(` constructor call in `main.dart` tests or app code to pass the new callback shape; the existing `_submitBrowserElementPrompt` method reference will satisfy it after the method signature changes.

- [x] **Step 4: Add regression test for formatter default compatibility**

In `browser_preview_test.dart`, update existing formatter tests so one calls without `sourceTrace` and asserts fallback text:

```dart
test('includes source trace fallback when no trace is provided', () {
  final context = BrowserElementContext.fromJson({
    'url': 'http://localhost:5173/',
    'selector': '#title',
    'text': 'Title',
  });

  final message = formatBrowserElementChatPrompt(
    userRequest: 'Rename this.',
    context: context,
  );

  expect(message, contains('Source trace context:'));
  expect(message, contains('Source tracing was not configured.'));
});
```

- [x] **Step 5: Run analyzer and tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
flutter test test/browser_preview_test.dart test/widget_test.dart
```

Expected: analyzer clean and tests PASS.

- [x] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: send browser trace context to chat"
```

---

### Task 8: Manual Inspector Target Matching UI State

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [x] **Step 1: Write target matching tests**

Add:

```dart
group('FlutterInspectorTarget', () {
  test('matches page by host and port', () {
    const target = FlutterInspectorTarget(
      id: 'vm-1',
      label: 'Flutter web',
      vmServiceUri: 'http://127.0.0.1:54321/abc=/',
      pageUri: Uri(scheme: 'http', host: 'localhost', port: 5173),
      discovered: true,
    );

    expect(target.matchesPage(Uri.parse('http://localhost:5173/counter')), isTrue);
    expect(target.matchesPage(Uri.parse('http://localhost:3000/')), isFalse);
  });
});
```

- [x] **Step 2: Run target tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart --plain-name FlutterInspectorTarget
```

Expected: PASS if Task 6 was completed exactly; FAIL if `matchesPage` has not been added.

- [x] **Step 3: Add lightweight target status chip to toolbar**

Add constructor parameter to `_BrowserPreviewToolbar`:

```dart
final BrowserSourceTraceContext? selectedSourceTrace;
```

Before the Inspect button, add:

```dart
if (selectedSourceTrace != null) ...[
  const SizedBox(width: 8),
  Tooltip(
    message: selectedSourceTrace!.statusMessage.isEmpty
        ? selectedSourceTrace!.method.label
        : selectedSourceTrace!.statusMessage,
    child: Chip(
      visualDensity: VisualDensity.compact,
      label: Text(
        selectedSourceTrace!.confidence == BrowserSourceTraceConfidence.unavailable
            ? 'DOM only'
            : selectedSourceTrace!.confidence.name,
        style: const TextStyle(fontSize: 11),
      ),
    ),
  ),
],
```

Pass `_selectedSourceTrace` from `_BrowserPanelViewState.build`.

- [x] **Step 4: Keep v1 manual target non-blocking**

Do not add a settings persistence path in this task. The v1 trace service must continue to return DOM-only unavailable context unless a `FlutterInspectorTarget` is passed. This preserves the shipped Browser UX and avoids storing sensitive VM Service URLs before a dedicated settings flow exists.

- [x] **Step 5: Run tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
flutter test test/browser_preview_test.dart
```

Expected: analyzer clean and tests PASS.

- [x] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart
git commit -m "feat: show browser inspector trace status"
```

---

### Task 9: Full Regression and Polish

**Files:**
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify as needed: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify as needed: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
- Modify as needed: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Run full Flutter test suite for `tastecode_ui`**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS.

- [x] **Step 2: Run analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: `No issues found!`.

- [ ] **Step 3: Manually verify local preview flow**

Run the app using the normal local command for this repo, then verify:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter run -d macos
```

Manual checks:

1. Send or load an assistant message containing `http://localhost:5173/`.
2. Click **Open Browser**.
3. Confirm the right-panel Browser tab opens.
4. Confirm the address field shows `http://localhost:5173/`.
5. Type `example.com` and press Enter.
6. Confirm the field normalizes to `https://example.com/` after load starts or finishes.
7. Type `file:///tmp/index.html` and press Enter.
8. Confirm the inline error says `Enter an http:// or https:// URL.` and the previous page remains the current Browser tab.
9. Click **Inspect** on a page that allows script injection.
10. Select an element and send a prompt.
11. Confirm the chat message includes `Selected browser element context:` and `Source trace context:`.

- [x] **Step 4: Fix any analyzer/test failures with targeted edits**

Only make edits directly tied to failures from Steps 1–3. Examples of acceptable fixes:

```dart
// If a private constructor parameter remains unused, remove it from the constructor and call sites.
// If a test pump needs settling after TextInputAction.go, add:
await tester.pump();
await tester.pump(const Duration(milliseconds: 100));
```

- [x] **Step 5: Final commit**

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git add clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: cover editable browser inspector flow"
```

---

## Self-Review

**Spec coverage:**
- Editable address field: Tasks 1, 2, 4, 5.
- Any HTTP/HTTPS URL and bare host normalization: Task 1.
- In-place current-tab navigation and stable tab identity: Tasks 4 and 5.
- Preserve existing detected local-preview flow: Task 5 updates only Browser tab internals and leaves detection/upsert flow intact.
- Explicit per-tab inspect/select: Existing `_inspectEnabled` retained; Tasks 6–8 add tracing status without enabling inspection globally.
- DOM context capture: Existing `BrowserElementContext` and JS bridge retained.
- Structured source trace context: Tasks 3, 6, 7, 8.
- Flutter Inspector/manual target path: Task 6 adds `FlutterInspectorTarget` and best-effort target hook; Task 8 surfaces status. Exact VM Service querying is intentionally not implemented in this first shippable slice because the spec allows best-effort fallback and no existing runtime endpoint was identified in the current code scan.
- Chat format separation: Task 3 and Task 7.
- Error handling: Task 1 rejects invalid/schemes, Task 5 handles WebView load errors and retry/reload state, Task 6 falls back to DOM-only context.

**Placeholder scan:** No `TBD`, `TODO`, or unnamed edge-case steps remain. Every code-changing step includes concrete code or exact commands.

**Type consistency:** `BrowserSourceTraceContext`, `BrowserSourceTraceMethod`, `BrowserSourceTraceConfidence`, `FlutterInspectorTarget`, `BrowserNavigationState`, and `normalizeBrowserAddressInput` are introduced before later tasks use them. The `onSubmitBrowserElementPrompt` callback is updated consistently in Task 7.
