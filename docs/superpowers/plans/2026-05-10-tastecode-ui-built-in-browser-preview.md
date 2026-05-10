# Built-In Browser Preview Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build local/dev-server Browser preview tabs with explicit element Inspect/select mode that sends selected-element change requests directly to chat.

**Architecture:** Reuse the existing right-panel `Browser` tab model and add focused helpers for local-preview URL detection, selected-element context, JavaScript inspection, and chat-message formatting. Terminal/tool rows expose non-intrusive **Open Browser** actions when their output contains supported local URLs; Browser tabs remain normal WebViews by default and opt into inspection per tab.

**Tech Stack:** Flutter/Dart, `webview_flutter`, existing TasteCode right-panel tab system, Flutter widget/unit tests.

---

## Scope and sequencing

This plan implements the approved spec at `docs/superpowers/specs/2026-05-10-tastecode-ui-built-in-browser-preview-design.md` as one feature. It touches only the Flutter UI and tests. It does not implement source-map/source-file mapping, arbitrary remote browsing, manual address-bar entry, or localhost port probing.

Work on the existing branch and avoid mixing unrelated modified files into commits. Before each commit, run `git -C /Users/dev/autobytaste/taste-code status --short` and stage only files listed in that task.

## File structure

Create or modify these files:

- Create: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
  - Owns local preview URL detection, selected element data models, prompt formatting, and the browser inspection JavaScript string.
  - Kept as a `part of '../../main.dart';` file to match current project structure.
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Adds `part 'src/domain/browser_preview.dart';`.
  - Wires Browser element prompt submission into `_ReviewPanel` via `_submitPrompt`.
  - Keeps `_showBrowserInRightPanel` as the single tab open/select path.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
  - Detects local preview URLs from terminal/tool input/output.
  - Renders **Open Browser** actions on tool rows that contain detected local preview URLs.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Adds Browser tab toolbar controls.
  - Adds per-tab Inspect/select mode UI, WebView JavaScript channel, selected element prompt overlay, reload, load error, and external-browser fallback wiring.
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`
  - Unit tests for URL detection, context parsing, and chat prompt formatting.
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart` or a new focused widget test file if smaller
  - Widget coverage for **Open Browser** action rendering and inspect failure/status UI where feasible.
- Modify if needed: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
  - Add or adjust right-panel fallback/dedup behavior tests only if a helper becomes public/testable.

## Verification commands

Run from the Flutter project directory:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
flutter test test/widget_test.dart
flutter test test/right_panel_tabs_test.dart
flutter test
```

If platform WebView behavior cannot be fully exercised by widget tests, run a manual check in the macOS app after automated tests pass.

---

### Task 1: Browser preview domain helpers

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart:13-28`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [ ] **Step 1: Add the failing URL detection tests**

Create `clients/flutter/tastecode_ui/test/browser_preview_test.dart` with these tests:

```dart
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

      expect(urls.map((url) => url.uri.toString()), ['http://127.0.0.1:3000/']);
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

      expect(
        urls.map((url) => url.uri.toString()),
        ['http://localhost:5173/', 'http://127.0.0.1:8080/docs'],
      );
    });
  });
}
```

- [ ] **Step 2: Run the detection tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: FAIL with errors like `Method not found: 'detectLocalPreviewUrls'`.

- [ ] **Step 3: Add the browser preview part file and implementation**

Modify `clients/flutter/tastecode_ui/lib/main.dart` near the existing `part` lines by adding:

```dart
part 'src/domain/browser_preview.dart';
```

Place it after `part 'src/domain/right_panel_protocol.dart';` so domain helpers stay together:

```dart
part 'src/domain/right_panel_protocol.dart';
part 'src/domain/browser_preview.dart';
part 'src/domain/presentation_helpers.dart';
```

Create `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`:

```dart
// Local Browser preview detection, element context, and prompt formatting.
part of '../../main.dart';

class DetectedPreviewUrl {
  const DetectedPreviewUrl({
    required this.uri,
    required this.displayLabel,
    required this.reason,
    this.sourceKey = '',
  });

  final Uri uri;
  final String displayLabel;
  final String reason;
  final String sourceKey;

  String get key => uri.toString();
}

List<DetectedPreviewUrl> detectLocalPreviewUrls(
  String text, {
  String sourceKey = '',
}) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return const [];
  }
  final reason = _previewDetectionReason(trimmed);
  final seen = <String>{};
  final urls = <DetectedPreviewUrl>[];
  final matches = RegExp(
    r'''https?://[^\s\])}'"<>]+''',
    caseSensitive: false,
  ).allMatches(trimmed);
  for (final match in matches) {
    final raw = match.group(0)?.trim() ?? '';
    final uri = _normalizedLocalPreviewUri(raw);
    if (uri == null) {
      continue;
    }
    final key = uri.toString();
    if (!seen.add(key)) {
      continue;
    }
    urls.add(
      DetectedPreviewUrl(
        uri: uri,
        displayLabel: _previewUrlDisplayLabel(uri),
        reason: reason,
        sourceKey: sourceKey,
      ),
    );
  }
  return urls;
}

Uri? _normalizedLocalPreviewUri(String raw) {
  var candidate = raw.trim();
  while (candidate.endsWith('.') ||
      candidate.endsWith(',') ||
      candidate.endsWith(';') ||
      candidate.endsWith(':')) {
    candidate = candidate.substring(0, candidate.length - 1);
  }
  final uri = Uri.tryParse(candidate);
  if (uri == null || !_isSupportedLocalPreviewUri(uri)) {
    return null;
  }
  final normalizedPath = uri.path.isEmpty ? '/' : uri.path;
  return uri.replace(
    scheme: uri.scheme.toLowerCase(),
    host: uri.host.toLowerCase(),
    path: normalizedPath,
  );
}

bool _isSupportedLocalPreviewUri(Uri uri) {
  final scheme = uri.scheme.toLowerCase();
  if (scheme != 'http' && scheme != 'https') {
    return false;
  }
  final host = uri.host.toLowerCase();
  if (host == 'localhost' || host == '127.0.0.1' || host == '::1') {
    return true;
  }
  return false;
}

String _previewDetectionReason(String text) {
  final lower = text.toLowerCase();
  if (lower.contains('vite')) {
    return 'vite';
  }
  if (lower.contains('next.js') || lower.contains('nextjs') || lower.contains('next ')) {
    return 'next';
  }
  if (lower.contains('flutter') || lower.contains('observatory debugger')) {
    return 'flutter-web';
  }
  return 'localhost';
}

String _previewUrlDisplayLabel(Uri uri) {
  final host = uri.host.isEmpty ? 'localhost' : uri.host;
  final port = uri.hasPort ? ':${uri.port}' : '';
  final path = uri.path.isNotEmpty && uri.path != '/' ? uri.path : '';
  return '$host$port$path';
}
```

- [ ] **Step 4: Run the detection tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: PASS.

- [ ] **Step 5: Format and commit Task 1**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/main.dart lib/src/domain/browser_preview.dart test/browser_preview_test.dart
flutter test test/browser_preview_test.dart
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): detect local browser preview urls"
```

Expected: commit succeeds with only the three Task 1 files staged.

---

### Task 2: Element context model and chat formatter

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [ ] **Step 1: Add failing tests for context parsing and chat formatting**

Append these groups to `clients/flutter/tastecode_ui/test/browser_preview_test.dart` inside `main()` after the URL detection group:

```dart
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
        'domSnippet': '<button id="save" class="primary large">Save changes</button>',
        'rect': {'x': 10, 'y': 20, 'width': 120, 'height': 36},
        'viewport': {'width': 1440, 'height': 900, 'devicePixelRatio': 2},
        'computedStyles': {'color': 'rgb(255, 255, 255)', 'display': 'flex'},
      });

      expect(context.url, 'http://localhost:5173/');
      expect(context.selector, 'main > button.primary');
      expect(context.classes, ['primary', 'large']);
      expect(context.sourceFile, isEmpty);
      expect(context.hasMinimumSendContext, isTrue);
    });

    test('requires selector or visible text for minimum send context', () {
      final context = BrowserElementContext.fromJson({
        'url': 'http://localhost:5173/',
        'tagName': 'div',
      });

      expect(context.hasMinimumSendContext, isFalse);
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
      expect(message, contains('<h1 id="hero-title"'));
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
  });
```

- [ ] **Step 2: Run the formatter tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: FAIL with missing `BrowserElementContext` and `formatBrowserElementChatPrompt`.

- [ ] **Step 3: Add element context and formatter code**

Append this code to `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`:

```dart
class BrowserElementContext {
  const BrowserElementContext({
    required this.url,
    required this.selector,
    required this.text,
    required this.tagName,
    required this.id,
    required this.classes,
    required this.attributes,
    required this.domSnippet,
    required this.rect,
    required this.viewport,
    required this.computedStyles,
    this.sourceFile = '',
    this.sourceLine = 0,
    this.sourceColumn = 0,
    this.componentName = '',
    this.sourceMapConfidence = '',
  });

  factory BrowserElementContext.fromJson(Map<String, dynamic> json) {
    return BrowserElementContext(
      url: _string(json['url']),
      selector: _string(json['selector'], fallback: _string(json['cssSelector'])),
      text: _string(json['text'], fallback: _string(json['visibleText'])),
      tagName: _string(json['tagName'], fallback: _string(json['tag'])).toLowerCase(),
      id: _string(json['id']),
      classes: _stringList(json['classes']),
      attributes: _stringMap(json['attributes']),
      domSnippet: _string(json['domSnippet'], fallback: _string(json['outerHTML'])),
      rect: BrowserElementRect.fromJson(_jsonMap(json['rect'])),
      viewport: BrowserViewportContext.fromJson(_jsonMap(json['viewport'])),
      computedStyles: _stringMap(json['computedStyles']),
      sourceFile: _string(json['sourceFile']),
      sourceLine: _int(json['sourceLine']),
      sourceColumn: _int(json['sourceColumn']),
      componentName: _string(json['componentName']),
      sourceMapConfidence: _string(json['sourceMapConfidence']),
    );
  }

  final String url;
  final String selector;
  final String text;
  final String tagName;
  final String id;
  final List<String> classes;
  final Map<String, String> attributes;
  final String domSnippet;
  final BrowserElementRect rect;
  final BrowserViewportContext viewport;
  final Map<String, String> computedStyles;
  final String sourceFile;
  final int sourceLine;
  final int sourceColumn;
  final String componentName;
  final String sourceMapConfidence;

  bool get hasMinimumSendContext => selector.trim().isNotEmpty || text.trim().isNotEmpty;

  bool get isPartial =>
      selector.trim().isEmpty ||
      tagName.trim().isEmpty ||
      domSnippet.trim().isEmpty ||
      computedStyles.isEmpty ||
      rect.isEmpty;

  String get elementLabel {
    final buffer = StringBuffer(tagName.trim().isEmpty ? 'element' : tagName.trim());
    if (id.trim().isNotEmpty) {
      buffer.write('#${id.trim()}');
    }
    for (final className in classes.take(4)) {
      final clean = className.trim();
      if (clean.isNotEmpty) {
        buffer.write('.$clean');
      }
    }
    return buffer.toString();
  }
}

class BrowserElementRect {
  const BrowserElementRect({
    required this.x,
    required this.y,
    required this.width,
    required this.height,
  });

  factory BrowserElementRect.fromJson(Map<String, dynamic> json) {
    return BrowserElementRect(
      x: _double(json['x']),
      y: _double(json['y']),
      width: _double(json['width']),
      height: _double(json['height']),
    );
  }

  final double x;
  final double y;
  final double width;
  final double height;

  bool get isEmpty => width <= 0 || height <= 0;

  String get summary =>
      '${_formatDouble(x)},${_formatDouble(y)},${_formatDouble(width)},${_formatDouble(height)}';
}

class BrowserViewportContext {
  const BrowserViewportContext({
    required this.width,
    required this.height,
    required this.devicePixelRatio,
  });

  factory BrowserViewportContext.fromJson(Map<String, dynamic> json) {
    return BrowserViewportContext(
      width: _double(json['width']),
      height: _double(json['height']),
      devicePixelRatio: _double(json['devicePixelRatio'], fallback: 1),
    );
  }

  final double width;
  final double height;
  final double devicePixelRatio;

  String get summary =>
      '${_formatDouble(width)}x${_formatDouble(height)}, DPR ${_formatDouble(devicePixelRatio)}';
}

String formatBrowserElementChatPrompt({
  required String userRequest,
  required BrowserElementContext context,
}) {
  final request = userRequest.trim();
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
    ..writeln('Selected element context:')
    ..writeln('- URL: ${context.url.isEmpty ? 'unknown' : context.url}')
    ..writeln('- Selector: ${context.selector.isEmpty ? 'unavailable' : context.selector}')
    ..writeln('- Element: ${context.elementLabel}')
    ..writeln('- Text: ${context.text.isEmpty ? 'unavailable' : context.text}')
    ..writeln('- Bounds: ${context.rect.summary} in viewport ${context.viewport.summary}')
    ..writeln('- Key styles: ${styles.isEmpty ? 'unavailable' : styles}');
  if (context.isPartial) {
    buffer.writeln('- Note: Context extraction was partial. Use the available selector/text and inspect the codebase before editing.');
  }
  buffer
    ..writeln()
    ..writeln('DOM snippet:')
    ..writeln(context.domSnippet.isEmpty ? 'unavailable' : context.domSnippet);
  return buffer.toString().trimRight();
}

Map<String, String> _stringMap(Object? value) {
  final map = _jsonMap(value);
  if (map.isEmpty) {
    return const {};
  }
  return {
    for (final entry in map.entries)
      if (entry.key.trim().isNotEmpty && entry.value != null)
        entry.key.trim(): entry.value.toString(),
  };
}

double _double(Object? value, {double fallback = 0}) {
  if (value is num) {
    return value.toDouble();
  }
  return double.tryParse(value?.toString() ?? '') ?? fallback;
}

int _int(Object? value, {int fallback = 0}) {
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value?.toString() ?? '') ?? fallback;
}

String _formatDouble(double value) {
  if (value.isNaN || value.isInfinite) {
    return '0';
  }
  if (value == value.roundToDouble()) {
    return value.round().toString();
  }
  return value.toStringAsFixed(1);
}
```

- [ ] **Step 4: Run the formatter tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: PASS.

- [ ] **Step 5: Format and commit Task 2**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/domain/browser_preview.dart test/browser_preview_test.dart
flutter test test/browser_preview_test.dart
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): format browser element chat context"
```

Expected: commit succeeds with only Task 2 files staged.

---

### Task 3: Open Browser actions on terminal/tool output

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart` for helper behavior, plus existing widget tests if available.

- [ ] **Step 1: Add failing tests for action label helper**

Append this group to `clients/flutter/tastecode_ui/test/browser_preview_test.dart`:

```dart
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
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: FAIL with missing `browserPreviewActionLabel`.

- [ ] **Step 3: Add action label helper**

Append to `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`:

```dart
String browserPreviewActionLabel(List<DetectedPreviewUrl> urls) {
  if (urls.length <= 1) {
    return 'Open Browser';
  }
  return 'Open Browser (${urls.length})';
}
```

- [ ] **Step 4: Render Open Browser actions in `_ToolRow`**

Modify `clients/flutter/tastecode_ui/lib/src/components/conversation.dart` inside `_ToolRowState.build` after `final hasDetails = ...;`:

```dart
    final previewUrls = detectLocalPreviewUrls(
      '${tool.input}\n${_runToolDisplayOutput(tool)}',
      sourceKey: tool.key,
    );
```

Then in the `Column` children, after the top `Row(...)` and before `if (_expanded || imageRefs.isNotEmpty)`, insert:

```dart
            if (previewUrls.isNotEmpty) ...[
              const SizedBox(height: 6),
              _ToolBrowserPreviewActions(
                urls: previewUrls,
                onOpenBrowserTarget: widget.onOpenBrowserTarget,
              ),
            ],
```

Add this widget near `_ToolStopButton` in the same file:

```dart
class _ToolBrowserPreviewActions extends StatelessWidget {
  const _ToolBrowserPreviewActions({
    required this.urls,
    required this.onOpenBrowserTarget,
  });

  final List<DetectedPreviewUrl> urls;
  final ValueChanged<String> onOpenBrowserTarget;

  @override
  Widget build(BuildContext context) {
    if (urls.isEmpty) {
      return const SizedBox.shrink();
    }
    if (urls.length == 1) {
      final url = urls.single;
      return Align(
        alignment: Alignment.centerLeft,
        child: TextButton.icon(
          key: const ValueKey('tool-open-browser-preview'),
          onPressed: () => onOpenBrowserTarget(url.uri.toString()),
          icon: const Icon(Icons.web_asset_outlined, size: 14),
          label: Text('${browserPreviewActionLabel(urls)} · ${url.displayLabel}'),
        ),
      );
    }
    return Align(
      alignment: Alignment.centerLeft,
      child: PopupMenuButton<String>(
        key: const ValueKey('tool-open-browser-preview-menu'),
        tooltip: 'Open Browser preview',
        color: _surface,
        onSelected: onOpenBrowserTarget,
        itemBuilder: (context) => [
          for (final url in urls)
            PopupMenuItem<String>(
              value: url.uri.toString(),
              child: _ArtifactMenuRow(
                icon: Icons.web_asset_outlined,
                label: url.displayLabel,
              ),
            ),
        ],
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.web_asset_outlined, size: 14, color: _blue),
              const SizedBox(width: 6),
              Text(
                browserPreviewActionLabel(urls),
                style: const TextStyle(color: _blue, fontSize: 13),
              ),
              const SizedBox(width: 4),
              const Icon(Icons.arrow_drop_down, size: 16, color: _blue),
            ],
          ),
        ),
      ),
    );
  }
}
```

- [ ] **Step 5: Run focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/conversation.dart lib/src/domain/browser_preview.dart test/browser_preview_test.dart
flutter test test/browser_preview_test.dart
flutter test test/widget_test.dart
```

Expected: tests pass. If `widget_test.dart` fails because existing golden/text expectations did not account for the new action, update only the affected expectation to include or ignore the new **Open Browser** action.

- [ ] **Step 6: Commit Task 3**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/lib/src/components/conversation.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): show browser preview actions for local urls"
```

Expected: commit succeeds. Do not stage unrelated files.

---

### Task 4: Browser tab submission callback and toolbar shell

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`

- [ ] **Step 1: Add the ReviewPanel callback plumbing**

Modify `_ReviewPanel` in `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`:

1. Add this constructor parameter near `onOpenBrowserTabExternally`:

```dart
    required this.onSubmitBrowserElementPrompt,
```

2. Add this field near `onOpenBrowserTabExternally`:

```dart
  final Future<void> Function(String prompt, BrowserElementContext context)
      onSubmitBrowserElementPrompt;
```

3. Change the Browser view creation from:

```dart
: _BrowserPanelView(tab: selectedBrowserTab)
```

to:

```dart
: _BrowserPanelView(
    tab: selectedBrowserTab,
    onOpenExternal: () => onOpenBrowserTabExternally(selectedBrowserTab),
    onSubmitElementPrompt: onSubmitBrowserElementPrompt,
  )
```

- [ ] **Step 2: Add the main app submit handler**

Modify `_buildReviewPanel()` in `clients/flutter/tastecode_ui/lib/main.dart` and pass the new callback after `onOpenBrowserTabExternally`:

```dart
      onSubmitBrowserElementPrompt: _submitBrowserElementPrompt,
```

Add this method near `_submitPrompt`:

```dart
  Future<void> _submitBrowserElementPrompt(
    String prompt,
    BrowserElementContext context,
  ) async {
    final trimmed = prompt.trim();
    if (trimmed.isEmpty || !context.hasMinimumSendContext) {
      return;
    }
    final message = formatBrowserElementChatPrompt(
      userRequest: trimmed,
      context: context,
    );
    await _submitPrompt(message);
  }
```

- [ ] **Step 3: Replace `_BrowserPanelView` constructor and add toolbar shell**

Modify `_BrowserPanelView` in `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart` from:

```dart
class _BrowserPanelView extends StatefulWidget {
  const _BrowserPanelView({required this.tab});

  final _BrowserPanelTab tab;
```

to:

```dart
class _BrowserPanelView extends StatefulWidget {
  const _BrowserPanelView({
    required this.tab,
    required this.onOpenExternal,
    required this.onSubmitElementPrompt,
  });

  final _BrowserPanelTab tab;
  final VoidCallback onOpenExternal;
  final Future<void> Function(String prompt, BrowserElementContext context)
      onSubmitElementPrompt;
```

Replace the `build` method with this toolbar shell. The inspect toggle can be disabled until Task 5 adds the bridge:

```dart
  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        _BrowserPreviewToolbar(
          tab: widget.tab,
          inspecting: false,
          busy: false,
          statusText: '',
          onToggleInspect: null,
          onReload: () => _controller.loadRequest(widget.tab.uri),
          onOpenExternal: widget.onOpenExternal,
        ),
        Expanded(
          child: WebViewWidget(controller: _controller),
        ),
      ],
    );
  }
```

Add `_BrowserPreviewToolbar` above `_BrowserPanelView`:

```dart
class _BrowserPreviewToolbar extends StatelessWidget {
  const _BrowserPreviewToolbar({
    required this.tab,
    required this.inspecting,
    required this.busy,
    required this.statusText,
    required this.onToggleInspect,
    required this.onReload,
    required this.onOpenExternal,
  });

  final _BrowserPanelTab tab;
  final bool inspecting;
  final bool busy;
  final String statusText;
  final VoidCallback? onToggleInspect;
  final VoidCallback onReload;
  final VoidCallback onOpenExternal;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      decoration: const BoxDecoration(
        color: _surface,
        border: Border(bottom: BorderSide(color: _line)),
      ),
      child: Row(
        children: [
          const Icon(Icons.web_asset_outlined, size: 15, color: _blue),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              tab.uri.toString(),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
          ),
          if (statusText.trim().isNotEmpty) ...[
            const SizedBox(width: 8),
            Flexible(
              child: Text(
                statusText,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: statusText.toLowerCase().contains('failed') ? _red : _muted,
                  fontSize: 12,
                ),
              ),
            ),
          ],
          const SizedBox(width: 8),
          TextButton.icon(
            key: const ValueKey('browser-inspect-toggle'),
            onPressed: onToggleInspect,
            icon: Icon(
              inspecting ? Icons.ads_click : Icons.ads_click_outlined,
              size: 14,
            ),
            label: const Text('Inspect'),
          ),
          IconButton(
            tooltip: 'Reload preview',
            onPressed: busy ? null : onReload,
            icon: const Icon(Icons.refresh, size: 18, color: _muted),
          ),
          IconButton(
            tooltip: 'Open in external browser',
            onPressed: onOpenExternal,
            icon: const Icon(Icons.open_in_browser, size: 18, color: _muted),
          ),
        ],
      ),
    );
  }
}
```

- [ ] **Step 4: Run compile-focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/main.dart lib/src/components/review_panel.dart
flutter test test/browser_preview_test.dart
flutter test test/right_panel_tabs_test.dart
```

Expected: PASS.

- [ ] **Step 5: Commit Task 4**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): add browser preview toolbar plumbing"
```

Expected: commit succeeds with only Task 4 files staged.

---

### Task 5: JavaScript inspection bridge

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/browser_preview_test.dart`

- [ ] **Step 1: Add failing tests for inspection payload decoding**

Append this group to `clients/flutter/tastecode_ui/test/browser_preview_test.dart`:

```dart
  group('decodeBrowserElementContextPayload', () {
    test('decodes JSON payload into BrowserElementContext', () {
      final context = decodeBrowserElementContextPayload('''
{
  "url":"http://localhost:5173/",
  "selector":"button.primary",
  "text":"Save",
  "tagName":"button",
  "classes":["primary"],
  "rect":{"x":1,"y":2,"width":3,"height":4},
  "viewport":{"width":800,"height":600,"devicePixelRatio":2},
  "computedStyles":{"display":"inline-flex"}
}
''');

      expect(context.selector, 'button.primary');
      expect(context.rect.summary, '1,2,3,4');
    });

    test('returns empty context for invalid payload', () {
      final context = decodeBrowserElementContextPayload('not json');

      expect(context.hasMinimumSendContext, isFalse);
      expect(context.url, isEmpty);
    });
  });
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
```

Expected: FAIL with missing `decodeBrowserElementContextPayload`.

- [ ] **Step 3: Add payload decoder and inspection JavaScript**

Append to `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`:

```dart
BrowserElementContext decodeBrowserElementContextPayload(String payload) {
  try {
    final decoded = jsonDecode(payload);
    return BrowserElementContext.fromJson(_jsonMap(decoded));
  } catch (_) {
    return BrowserElementContext.fromJson(const {});
  }
}

const browserElementInspectionScript = r'''
(function() {
  if (window.__tasteCodeInspectorInstalled) {
    window.__tasteCodeInspectorSetEnabled && window.__tasteCodeInspectorSetEnabled(true);
    return;
  }
  window.__tasteCodeInspectorInstalled = true;
  let enabled = true;
  let hovered = null;
  let selected = null;
  const hoverOutline = '2px solid rgba(125, 211, 252, 0.95)';
  const selectedOutline = '2px solid rgba(240, 211, 90, 0.98)';
  const previousOutline = new WeakMap();

  function rememberOutline(element) {
    if (element && !previousOutline.has(element)) {
      previousOutline.set(element, element.style.outline || '');
    }
  }

  function restoreOutline(element) {
    if (!element) return;
    element.style.outline = previousOutline.get(element) || '';
    previousOutline.delete(element);
  }

  function setOutline(element, outline) {
    if (!element) return;
    rememberOutline(element);
    element.style.outline = outline;
    element.style.outlineOffset = '2px';
  }

  function clearHover() {
    if (hovered && hovered !== selected) restoreOutline(hovered);
    hovered = null;
  }

  function clearSelected() {
    if (selected) restoreOutline(selected);
    selected = null;
  }

  function cssEscapeValue(value) {
    if (window.CSS && window.CSS.escape) return window.CSS.escape(value);
    return String(value).replace(/[^a-zA-Z0-9_-]/g, '\\$&');
  }

  function selectorFor(element) {
    if (!element || !element.tagName) return '';
    if (element.id) return '#' + cssEscapeValue(element.id);
    const parts = [];
    let current = element;
    while (current && current.nodeType === Node.ELEMENT_NODE && current !== document.body) {
      let part = current.tagName.toLowerCase();
      if (current.classList && current.classList.length) {
        part += '.' + Array.from(current.classList).slice(0, 3).map(cssEscapeValue).join('.');
      }
      const parent = current.parentElement;
      if (parent) {
        const siblings = Array.from(parent.children).filter(function(child) {
          return child.tagName === current.tagName;
        });
        if (siblings.length > 1) {
          part += ':nth-of-type(' + (siblings.indexOf(current) + 1) + ')';
        }
      }
      parts.unshift(part);
      current = current.parentElement;
    }
    return parts.join(' > ');
  }

  function safeAttributes(element) {
    const allowed = ['aria-label', 'aria-labelledby', 'aria-describedby', 'role', 'type', 'name', 'title', 'alt', 'placeholder', 'data-testid', 'data-test', 'data-cy'];
    const attrs = {};
    for (const name of allowed) {
      const value = element.getAttribute && element.getAttribute(name);
      if (value && String(value).length < 240) attrs[name] = value;
    }
    return attrs;
  }

  function styleSubset(element) {
    const computed = window.getComputedStyle(element);
    const names = ['display','position','width','height','margin','padding','color','background-color','font-size','font-family','font-weight','line-height','border','border-radius','flex-direction','align-items','justify-content','gap','grid-template-columns','z-index'];
    const result = {};
    for (const name of names) result[name] = computed.getPropertyValue(name);
    return result;
  }

  function domSnippet(element) {
    const html = element.outerHTML || '';
    return html.length > 1600 ? html.slice(0, 1600) + '…' : html;
  }

  function payloadFor(element) {
    const rect = element.getBoundingClientRect();
    return {
      url: window.location.href,
      selector: selectorFor(element),
      text: (element.innerText || element.textContent || '').trim().slice(0, 800),
      tagName: (element.tagName || '').toLowerCase(),
      id: element.id || '',
      classes: element.classList ? Array.from(element.classList).slice(0, 12) : [],
      attributes: safeAttributes(element),
      domSnippet: domSnippet(element),
      rect: {x: rect.x, y: rect.y, width: rect.width, height: rect.height},
      viewport: {width: window.innerWidth, height: window.innerHeight, devicePixelRatio: window.devicePixelRatio || 1},
      computedStyles: styleSubset(element),
      sourceFile: '',
      sourceLine: 0,
      sourceColumn: 0,
      componentName: '',
      sourceMapConfidence: ''
    };
  }

  function onMove(event) {
    if (!enabled) return;
    const target = event.target;
    if (!target || target === hovered || target === document.documentElement || target === document.body) return;
    clearHover();
    hovered = target;
    if (hovered !== selected) setOutline(hovered, hoverOutline);
  }

  function onClick(event) {
    if (!enabled) return;
    const target = event.target;
    if (!target || target === document.documentElement || target === document.body) return;
    event.preventDefault();
    event.stopPropagation();
    clearHover();
    clearSelected();
    selected = target;
    setOutline(selected, selectedOutline);
    BrowserElementSelected.postMessage(JSON.stringify(payloadFor(selected)));
  }

  window.__tasteCodeInspectorSetEnabled = function(next) {
    enabled = !!next;
    if (!enabled) {
      clearHover();
      clearSelected();
    }
  };

  document.addEventListener('mousemove', onMove, true);
  document.addEventListener('click', onClick, true);
})();
''';
```

- [ ] **Step 4: Wire WebView JavaScript channel and inspect toggle**

Modify `_BrowserPanelViewState` in `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`:

1. Add state fields:

```dart
  bool _inspectEnabled = false;
  bool _bridgeBusy = false;
  String _statusText = '';
  BrowserElementContext? _selectedElement;
```

2. Change controller initialization to include channel and navigation delegate:

```dart
    _controller = WebViewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..addJavaScriptChannel(
        'BrowserElementSelected',
        onMessageReceived: (message) {
          final context = decodeBrowserElementContextPayload(message.message);
          if (!context.hasMinimumSendContext) {
            setState(() {
              _statusText = 'Inspection returned partial data';
            });
            return;
          }
          setState(() {
            _selectedElement = context;
            _statusText = 'Element selected';
          });
        },
      )
      ..setNavigationDelegate(
        NavigationDelegate(
          onPageFinished: (_) {
            if (_inspectEnabled) {
              unawaited(_enableInspection());
            }
          },
          onWebResourceError: (error) {
            setState(() {
              _statusText = 'Preview load failed';
            });
          },
        ),
      )
      ..loadRequest(widget.tab.uri);
```

3. Add helper methods to `_BrowserPanelViewState`:

```dart
  Future<void> _toggleInspection() async {
    if (_bridgeBusy) {
      return;
    }
    if (_inspectEnabled) {
      await _disableInspection();
      return;
    }
    await _enableInspection();
  }

  Future<void> _enableInspection() async {
    setState(() {
      _bridgeBusy = true;
      _statusText = 'Enabling inspect…';
    });
    try {
      await _controller.runJavaScript(browserElementInspectionScript);
      if (!mounted) {
        return;
      }
      setState(() {
        _inspectEnabled = true;
        _bridgeBusy = false;
        _statusText = 'Inspect mode on';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _inspectEnabled = false;
        _bridgeBusy = false;
        _statusText = 'Inspect failed; open externally';
      });
    }
  }

  Future<void> _disableInspection() async {
    setState(() {
      _bridgeBusy = true;
      _selectedElement = null;
    });
    try {
      await _controller.runJavaScript(
        'window.__tasteCodeInspectorSetEnabled && window.__tasteCodeInspectorSetEnabled(false);',
      );
    } catch (_) {}
    if (!mounted) {
      return;
    }
    setState(() {
      _inspectEnabled = false;
      _bridgeBusy = false;
      _statusText = '';
    });
  }
```

4. Update `_BrowserPreviewToolbar` usage:

```dart
        _BrowserPreviewToolbar(
          tab: widget.tab,
          inspecting: _inspectEnabled,
          busy: _bridgeBusy,
          statusText: _statusText,
          onToggleInspect: _toggleInspection,
          onReload: () => _controller.loadRequest(widget.tab.uri),
          onOpenExternal: widget.onOpenExternal,
        ),
```

- [ ] **Step 5: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/domain/browser_preview.dart lib/src/components/review_panel.dart test/browser_preview_test.dart
flutter test test/browser_preview_test.dart
flutter test test/right_panel_tabs_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit Task 5**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): add browser element inspection bridge"
```

Expected: commit succeeds.

---

### Task 6: Inline selected-element prompt overlay

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`

- [ ] **Step 1: Add prompt state to `_BrowserPanelViewState`**

Add fields:

```dart
  final _elementPromptController = TextEditingController();
  bool _sendingElementPrompt = false;
  String _elementPromptError = '';
```

Add dispose method if `_BrowserPanelViewState` does not already have one:

```dart
  @override
  void dispose() {
    _elementPromptController.dispose();
    super.dispose();
  }
```

- [ ] **Step 2: Add send/cancel methods**

Add methods to `_BrowserPanelViewState`:

```dart
  void _cancelElementPrompt() {
    setState(() {
      _selectedElement = null;
      _elementPromptController.clear();
      _elementPromptError = '';
    });
  }

  Future<void> _sendElementPrompt() async {
    final context = _selectedElement;
    final prompt = _elementPromptController.text.trim();
    if (context == null || prompt.isEmpty || !context.hasMinimumSendContext) {
      setState(() {
        _elementPromptError = 'Select an element and enter a request.';
      });
      return;
    }
    setState(() {
      _sendingElementPrompt = true;
      _elementPromptError = '';
    });
    try {
      await widget.onSubmitElementPrompt(prompt, context);
      if (!mounted) {
        return;
      }
      setState(() {
        _sendingElementPrompt = false;
        _selectedElement = null;
        _elementPromptController.clear();
        _statusText = 'Sent to chat';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _sendingElementPrompt = false;
        _elementPromptError = 'Send failed: $error';
      });
    }
  }
```

- [ ] **Step 3: Render WebView in a Stack with prompt card**

Replace the `Expanded(child: WebViewWidget(...))` portion in `_BrowserPanelViewState.build` with:

```dart
        Expanded(
          child: Stack(
            children: [
              Positioned.fill(child: WebViewWidget(controller: _controller)),
              if (_selectedElement != null)
                _BrowserElementPromptCard(
                  context: _selectedElement!,
                  controller: _elementPromptController,
                  sending: _sendingElementPrompt,
                  errorText: _elementPromptError,
                  onSend: _sendElementPrompt,
                  onCancel: _cancelElementPrompt,
                ),
            ],
          ),
        ),
```

Add `_BrowserElementPromptCard` above `_BrowserPanelView`:

```dart
class _BrowserElementPromptCard extends StatelessWidget {
  const _BrowserElementPromptCard({
    required this.context,
    required this.controller,
    required this.sending,
    required this.errorText,
    required this.onSend,
    required this.onCancel,
  });

  final BrowserElementContext context;
  final TextEditingController controller;
  final bool sending;
  final String errorText;
  final Future<void> Function() onSend;
  final VoidCallback onCancel;

  @override
  Widget build(BuildContext context) {
    final left = this.context.rect.x.clamp(12.0, 360.0).toDouble();
    final top = (this.context.rect.y + this.context.rect.height + 10)
        .clamp(12.0, 420.0)
        .toDouble();
    return Positioned(
      left: left,
      top: top,
      child: Material(
        color: Colors.transparent,
        child: Container(
          width: 320,
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: _surface,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: _yellow.withOpacity(0.75)),
            boxShadow: const [
              BoxShadow(
                color: Color(0x99000000),
                blurRadius: 18,
                offset: Offset(0, 10),
              ),
            ],
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Modify ${this.context.elementLabel}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: _text,
                  fontWeight: _appFontWeight,
                  fontSize: 13,
                ),
              ),
              const SizedBox(height: 8),
              TextField(
                key: const ValueKey('browser-element-prompt-field'),
                controller: controller,
                enabled: !sending,
                minLines: 2,
                maxLines: 4,
                autofocus: true,
                style: const TextStyle(color: _text, fontSize: 13),
                decoration: const InputDecoration(
                  hintText: 'Describe the change to make…',
                  hintStyle: TextStyle(color: _muted),
                  isDense: true,
                  border: OutlineInputBorder(),
                ),
                onSubmitted: (_) {
                  if (!sending) {
                    unawaited(onSend());
                  }
                },
              ),
              if (errorText.trim().isNotEmpty) ...[
                const SizedBox(height: 6),
                Text(errorText, style: const TextStyle(color: _red, fontSize: 12)),
              ],
              const SizedBox(height: 10),
              Row(
                mainAxisAlignment: MainAxisAlignment.end,
                children: [
                  TextButton(
                    onPressed: sending ? null : onCancel,
                    child: const Text('Cancel'),
                  ),
                  const SizedBox(width: 8),
                  FilledButton.icon(
                    onPressed: sending ? null : () => unawaited(onSend()),
                    icon: sending
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.send, size: 14),
                    label: const Text('Send'),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
```

- [ ] **Step 4: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/review_panel.dart
flutter test test/browser_preview_test.dart
flutter test test/right_panel_tabs_test.dart
```

Expected: PASS. If analyzer complains about `context` name shadowing in `_BrowserElementPromptCard.build`, rename the local parameter to `buildContext` and rerun formatting/tests.

- [ ] **Step 5: Commit Task 6**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/src/components/review_panel.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat(ui): add browser element prompt overlay"
```

Expected: commit succeeds.

---

### Task 7: Browser tab dedupe and integration tests

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
- Modify if needed: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify if needed: `clients/flutter/tastecode_ui/lib/main.dart`

- [ ] **Step 1: Add pure helper for Browser tab upsert if needed**

If `_showBrowserInRightPanel` remains hard to test because it is inside the state class, add this helper to `clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart`:

```dart
List<_BrowserPanelTab> upsertBrowserPanelTab(
  List<_BrowserPanelTab> current,
  _BrowserPanelTab tab,
) {
  return [
    for (final item in current)
      if (item.id != tab.id) item,
    tab,
  ];
}
```

Then change `_showBrowserInRightPanel` in `main.dart` from:

```dart
      _browserTabs
        ..removeWhere((item) => item.id == tab.id)
        ..add(tab);
```

to:

```dart
      _browserTabs
        ..clear()
        ..addAll(upsertBrowserPanelTab(_browserTabs, tab));
```

If direct tests already cover dedupe through widget behavior, skip this helper and test through the UI instead.

- [ ] **Step 2: Add fallback/dedupe test when helper is used**

If `upsertBrowserPanelTab` is added, append this test to `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`:

```dart
  group('upsertBrowserPanelTab', () {
    test('replaces an existing tab for the same URL instead of duplicating', () {
      final first = _BrowserPanelTab.fromTarget('http://localhost:3000', '');
      final second = _BrowserPanelTab.fromTarget('http://localhost:3000/', '');
      final other = _BrowserPanelTab.fromTarget('http://localhost:5173/', '');

      final tabs = upsertBrowserPanelTab([first, other], second);

      expect(tabs, hasLength(2));
      expect(tabs.where((tab) => tab.id == second.id), hasLength(1));
      expect(tabs.last.id, second.id);
    });
  });
```

- [ ] **Step 3: Run right-panel tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/main.dart lib/src/domain/browser_preview.dart test/right_panel_tabs_test.dart
flutter test test/right_panel_tabs_test.dart
flutter test test/browser_preview_test.dart
```

Expected: PASS.

- [ ] **Step 4: Commit Task 7**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test(ui): cover browser preview tab dedupe"
```

Expected: commit succeeds. If no code or test changes were needed because existing behavior was already covered, do not create an empty commit; note that in the final implementation summary.

---

### Task 8: End-to-end verification and polish

**Files:**
- Modify only files needed to fix issues found by tests/manual verification.
- Test: all Flutter tests.

- [ ] **Step 1: Run full Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS.

- [ ] **Step 2: Run static formatting check**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format --set-exit-if-changed lib test
```

Expected: no files changed and command exits 0. If files are formatted, inspect them and commit with the fixes in Step 5.

- [ ] **Step 3: Manual verification in the app**

Run the app according to the repository's normal Flutter UI workflow. If no project-specific command is documented, use:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter run -d macos
```

Manual checks:

1. Start or simulate a tool/terminal output containing `http://localhost:5173/`.
2. Confirm the tool row shows **Open Browser**.
3. Click **Open Browser** and confirm a right-panel tab labeled `Browser` opens.
4. Confirm clicking **Open Browser** again selects/reuses the existing tab instead of duplicating it.
5. Confirm normal page clicks work before Inspect/select is enabled.
6. Enable Inspect/select and confirm hover outline appears.
7. Click an element and confirm the inline prompt appears.
8. Type a request and click `Send`.
9. Confirm the active chat receives a message containing the request, URL, selector, element label, bounds, styles, and DOM snippet.
10. Test a page or condition where injection fails if feasible, and confirm **Open in external browser** remains available.

- [ ] **Step 4: Fix any verification issues with targeted commits**

For each issue, make the smallest fix and rerun the relevant test. Example commands:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/browser_preview_test.dart
flutter test test/right_panel_tabs_test.dart
flutter test
```

- [ ] **Step 5: Commit final polish if needed**

Only if Step 4 changed files, run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/domain/browser_preview.dart clients/flutter/tastecode_ui/lib/src/components/conversation.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart clients/flutter/tastecode_ui/test/browser_preview_test.dart clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "fix(ui): polish browser preview inspection"
```

Expected: commit succeeds if there were fixes. If no files changed, skip this commit.

- [ ] **Step 6: Final implementation summary**

Report:

```text
Implemented built-in Browser preview planning scope.
Tests run:
- flutter test test/browser_preview_test.dart
- flutter test test/right_panel_tabs_test.dart
- flutter test test/widget_test.dart
- flutter test
Manual checks:
- Open Browser action: pass/fail
- Browser tab dedupe: pass/fail
- Inspect/select: pass/fail
- Inline prompt send to chat: pass/fail
Known limitations:
- Source mapping intentionally not implemented in v1.
- WebView inspection behavior may vary by platform; macOS manually verified.
```
