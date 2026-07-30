// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Local Browser preview detection, element context, and prompt formatting.
import 'dart:convert';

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

class BrowserPanelTabData {
  const BrowserPanelTabData({
    required this.id,
    required this.uri,
    required this.title,
  });

  final String id;
  final Uri uri;
  final String title;
}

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

BrowserAddressResult normalizeBrowserAddressInput(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty) {
    return BrowserAddressResult.invalid('Enter a URL.');
  }
  if (RegExp(r'\s').hasMatch(trimmed)) {
    return BrowserAddressResult.invalid('Enter a valid URL.');
  }

  final withScheme = _browserAddressWithDefaultScheme(trimmed);
  final uri = Uri.tryParse(withScheme);
  if (uri == null) {
    return BrowserAddressResult.invalid('Enter a valid URL.');
  }

  final scheme = uri.scheme.toLowerCase();
  if (scheme != 'http' && scheme != 'https') {
    return BrowserAddressResult.invalid('Enter an http:// or https:// URL.');
  }
  if (uri.host.trim().isEmpty) {
    return BrowserAddressResult.invalid('Enter a valid URL.');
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
  final lower = input.toLowerCase();
  if (lower.startsWith('http://') || lower.startsWith('https://')) {
    return input;
  }
  if (RegExp(r'^[a-zA-Z][a-zA-Z0-9+.-]*:').hasMatch(input) &&
      !RegExp(r'^[^/:?#]+:\d+(?:[/?#].*)?$').hasMatch(input)) {
    return input;
  }
  final firstSlash = input.indexOf('/');
  final authority = firstSlash == -1 ? input : input.substring(0, firstSlash);
  final host = authority.split(':').first.toLowerCase();
  final local = host == 'localhost' || host == '127.0.0.1' || host == '[::1]';
  return '${local ? 'http' : 'https'}://$input';
}

List<T> upsertBrowserPanelTab<T extends BrowserPanelTabData>(
  List<T> current,
  T tab,
) {
  return [
    for (final item in current)
      if (item.id != tab.id) item,
    tab,
  ];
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
  return _detectHttpUrls(
    trimmed,
    sourceKey: sourceKey,
    reason: reason,
    localOnly: true,
  );
}

List<DetectedPreviewUrl> detectConversationHttpUrls(
  String text, {
  String sourceKey = '',
}) {
  final trimmed = text.trim();
  if (trimmed.isEmpty) {
    return const [];
  }
  return _detectHttpUrls(
    trimmed,
    sourceKey: sourceKey,
    reason: 'conversation',
    localOnly: false,
  );
}

List<DetectedPreviewUrl> _detectHttpUrls(
  String text, {
  required String sourceKey,
  required String reason,
  required bool localOnly,
}) {
  final seen = <String>{};
  final urls = <DetectedPreviewUrl>[];
  final matches = RegExp(
    r'''https?://[^\s\])}'"<>]+''',
    caseSensitive: false,
  ).allMatches(text);
  for (final match in matches) {
    final raw = match.group(0)?.trim() ?? '';
    final uri =
        localOnly ? _normalizedLocalPreviewUri(raw) : _normalizedHttpUri(raw);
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

Uri? _normalizedHttpUri(String raw) {
  var candidate = raw.trim();
  while (candidate.endsWith('.') ||
      candidate.endsWith(',') ||
      candidate.endsWith(';') ||
      candidate.endsWith(':')) {
    candidate = candidate.substring(0, candidate.length - 1);
  }
  final uri = Uri.tryParse(candidate);
  if (uri == null) {
    return null;
  }
  final scheme = uri.scheme.toLowerCase();
  if (scheme != 'http' && scheme != 'https') {
    return null;
  }
  if (uri.host.trim().isEmpty) {
    return null;
  }
  final normalizedPath = uri.path.isEmpty ? '/' : uri.path;
  return uri.replace(
    scheme: scheme,
    host: uri.host.toLowerCase(),
    path: normalizedPath,
  );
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
  if (lower.contains('next.js') ||
      lower.contains('nextjs') ||
      lower.contains('next ')) {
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
    this.selectionPoint = BrowserSelectionPoint.empty,
    this.hitTargetPath = const [],
    this.flutterContext = BrowserFlutterElementContext.empty,
    this.sourceFile = '',
    this.sourceLine = 0,
    this.sourceColumn = 0,
    this.componentName = '',
    this.sourceMapConfidence = '',
  });

  factory BrowserElementContext.fromJson(Map<String, dynamic> json) {
    return BrowserElementContext(
      url: _string(json['url']),
      selector:
          _string(json['selector'], fallback: _string(json['cssSelector'])),
      text: _string(json['text'], fallback: _string(json['visibleText'])),
      tagName: _string(
        json['tagName'],
        fallback: _string(json['tag']),
      ).toLowerCase(),
      id: _string(json['id']),
      classes: _stringList(json['classes']),
      attributes: _stringMap(json['attributes']),
      domSnippet: _string(
        json['domSnippet'],
        fallback: _string(json['outerHTML']),
      ),
      rect: BrowserElementRect.fromJson(_jsonMap(json['rect'])),
      viewport: BrowserViewportContext.fromJson(_jsonMap(json['viewport'])),
      computedStyles: _stringMap(json['computedStyles']),
      selectionPoint:
          BrowserSelectionPoint.fromJson(_jsonMap(json['selectionPoint'])),
      hitTargetPath: _stringList(json['hitTargetPath']),
      flutterContext: BrowserFlutterElementContext.fromJson(
          _jsonMap(json['flutterContext'])),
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
  final BrowserSelectionPoint selectionPoint;
  final List<String> hitTargetPath;
  final BrowserFlutterElementContext flutterContext;
  final String sourceFile;
  final int sourceLine;
  final int sourceColumn;
  final String componentName;
  final String sourceMapConfidence;

  bool get hasMinimumSendContext =>
      selector.trim().isNotEmpty ||
      text.trim().isNotEmpty ||
      selectionPoint.available ||
      hitTargetPath.isNotEmpty ||
      flutterContext.hasContext;

  bool get isPartial =>
      selector.trim().isEmpty ||
      tagName.trim().isEmpty ||
      domSnippet.trim().isEmpty ||
      computedStyles.isEmpty ||
      rect.isEmpty;

  String get elementLabel {
    if (flutterContext.hasContext) {
      final semanticParts = <String>[
        if (flutterContext.semanticRole.trim().isNotEmpty)
          flutterContext.semanticRole.trim(),
        if (flutterContext.semanticLabel.trim().isNotEmpty)
          '"${flutterContext.semanticLabel.trim()}"',
        if (flutterContext.semanticValue.trim().isNotEmpty)
          'value="${flutterContext.semanticValue.trim()}"',
      ];
      if (semanticParts.isNotEmpty) {
        return 'Flutter ${semanticParts.join(' ')}';
      }
      if (flutterContext.nearestSemanticsPath.isNotEmpty) {
        return 'Flutter ${flutterContext.nearestSemanticsPath.first}';
      }
    }
    final buffer = StringBuffer(
      tagName.trim().isEmpty ? 'element' : tagName.trim(),
    );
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

class BrowserFlutterElementContext {
  const BrowserFlutterElementContext({
    required this.detected,
    required this.renderer,
    required this.semanticLabel,
    required this.semanticRole,
    required this.semanticValue,
    required this.semanticHint,
    required this.surfaceSelector,
    required this.surfaceDescription,
    required this.nearestSemanticsPath,
  });

  static const empty = BrowserFlutterElementContext(
    detected: false,
    renderer: '',
    semanticLabel: '',
    semanticRole: '',
    semanticValue: '',
    semanticHint: '',
    surfaceSelector: '',
    surfaceDescription: '',
    nearestSemanticsPath: [],
  );

  factory BrowserFlutterElementContext.fromJson(Map<String, dynamic> json) {
    if (json.isEmpty) {
      return BrowserFlutterElementContext.empty;
    }
    return BrowserFlutterElementContext(
      detected: _bool(json['detected']),
      renderer: _string(json['renderer']),
      semanticLabel: _string(json['semanticLabel']),
      semanticRole: _string(json['semanticRole']),
      semanticValue: _string(json['semanticValue']),
      semanticHint: _string(json['semanticHint']),
      surfaceSelector: _string(json['surfaceSelector']),
      surfaceDescription: _string(json['surfaceDescription']),
      nearestSemanticsPath: _stringList(json['nearestSemanticsPath']),
    );
  }

  final bool detected;
  final String renderer;
  final String semanticLabel;
  final String semanticRole;
  final String semanticValue;
  final String semanticHint;
  final String surfaceSelector;
  final String surfaceDescription;
  final List<String> nearestSemanticsPath;

  bool get hasContext =>
      detected ||
      semanticLabel.trim().isNotEmpty ||
      semanticRole.trim().isNotEmpty ||
      surfaceSelector.trim().isNotEmpty ||
      nearestSemanticsPath.isNotEmpty;
}

class BrowserSelectionPoint {
  const BrowserSelectionPoint({
    required this.available,
    required this.viewportX,
    required this.viewportY,
    required this.pageX,
    required this.pageY,
    required this.elementX,
    required this.elementY,
    required this.eventType,
  });

  static const empty = BrowserSelectionPoint(
    available: false,
    viewportX: 0,
    viewportY: 0,
    pageX: 0,
    pageY: 0,
    elementX: 0,
    elementY: 0,
    eventType: '',
  );

  factory BrowserSelectionPoint.fromJson(Map<String, dynamic> json) {
    if (json.isEmpty) {
      return BrowserSelectionPoint.empty;
    }
    return BrowserSelectionPoint(
      available: _bool(json['available'], fallback: true),
      viewportX: _double(json['viewportX']),
      viewportY: _double(json['viewportY']),
      pageX: _double(json['pageX']),
      pageY: _double(json['pageY']),
      elementX: _double(json['elementX']),
      elementY: _double(json['elementY']),
      eventType: _string(json['eventType']),
    );
  }

  final bool available;
  final double viewportX;
  final double viewportY;
  final double pageX;
  final double pageY;
  final double elementX;
  final double elementY;
  final String eventType;

  String viewportSummary(BrowserViewportContext viewport) {
    final xPercent = _percentOf(viewportX, viewport.width);
    final yPercent = _percentOf(viewportY, viewport.height);
    final percent = xPercent.isEmpty || yPercent.isEmpty
        ? ''
        : ' ($xPercent across, $yPercent down viewport)';
    return '${_formatDouble(viewportX)},${_formatDouble(viewportY)}$percent';
  }

  String elementSummary(BrowserElementRect rect) {
    final xPercent = _percentOf(elementX, rect.width);
    final yPercent = _percentOf(elementY, rect.height);
    final percent = xPercent.isEmpty || yPercent.isEmpty
        ? ''
        : ' ($xPercent across, $yPercent down element)';
    return '${_formatDouble(elementX)},${_formatDouble(elementY)}$percent';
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
      devicePixelRatio: _browserDouble(json['devicePixelRatio'], fallback: 1),
    );
  }

  final double width;
  final double height;
  final double devicePixelRatio;

  String get summary =>
      '${_formatDouble(width)}x${_formatDouble(height)}, DPR ${_formatDouble(devicePixelRatio)}';
}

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

String browserElementTargetTechStack(
  BrowserElementContext context, {
  BrowserSourceTraceContext? sourceTrace,
}) {
  final trace = sourceTrace;
  final source = [
    context.url,
    context.selector,
    context.tagName,
    context.id,
    context.classes.join(' '),
    context.domSnippet,
    context.attributes.entries
        .map((entry) => '${entry.key}=${entry.value}')
        .join(' '),
    context.computedStyles.entries
        .map((entry) => '${entry.key}=${entry.value}')
        .join(' '),
    context.sourceFile,
    context.componentName,
    context.sourceMapConfidence,
    trace?.sourceFile ?? '',
    trace?.componentName ?? '',
    trace?.packageName ?? '',
    trace?.method.label ?? '',
    trace?.statusMessage ?? '',
  ].join('\n').toLowerCase();

  if (context.flutterContext.hasContext ||
      source.contains('flutter') ||
      source.contains('flt-glass-pane') ||
      source.contains('flutter-view') ||
      source.contains('.dart')) {
    return 'Flutter web / Dart';
  }
  if (source.contains('next.js') ||
      source.contains('nextjs') ||
      source.contains('/_next/') ||
      source.contains('next-route')) {
    return 'Next.js / React / TypeScript';
  }
  if (source.contains('vite') ||
      source.contains('/@vite/') ||
      source.contains('vite client')) {
    return 'Vite client-side web app / TypeScript';
  }
  if (source.contains('react') ||
      source.contains('jsx') ||
      source.contains('tsx') ||
      source.contains('data-reactroot')) {
    return 'React client-side web app / TypeScript';
  }
  if (source.contains('vue') || source.contains('.vue')) {
    return 'Vue client-side web app / TypeScript';
  }
  if (source.contains('svelte')) {
    return 'Svelte client-side web app / TypeScript';
  }
  if (source.contains('.ts') || source.contains('typescript')) {
    return 'Client-side TypeScript web app';
  }
  return 'Client-side web app (HTML/CSS/JavaScript or TypeScript)';
}

class BrowserInspectTargetLanguage {
  const BrowserInspectTargetLanguage({
    required this.id,
    required this.label,
    required this.techStack,
  });

  final String id;
  final String label;
  final String techStack;
}

const browserInspectTargetLanguageAuto = BrowserInspectTargetLanguage(
  id: 'auto',
  label: 'Auto',
  techStack: '',
);

const browserInspectTargetLanguages = <BrowserInspectTargetLanguage>[
  browserInspectTargetLanguageAuto,
  BrowserInspectTargetLanguage(
    id: 'dart',
    label: 'Dart / Flutter',
    techStack: 'Flutter / Dart application',
  ),
  BrowserInspectTargetLanguage(
    id: 'typescript',
    label: 'TypeScript',
    techStack: 'Client-side TypeScript web app',
  ),
  BrowserInspectTargetLanguage(
    id: 'reactjs',
    label: 'React.js',
    techStack: 'React.js client-side web app / TypeScript or JavaScript',
  ),
];

BrowserInspectTargetLanguage browserInspectTargetLanguageById(String id) {
  final trimmed = id.trim().toLowerCase();
  for (final language in browserInspectTargetLanguages) {
    if (language.id == trimmed) {
      return language;
    }
  }
  return browserInspectTargetLanguageAuto;
}

String formatBrowserElementChatPrompt({
  required String userRequest,
  required BrowserElementContext context,
  BrowserSourceTraceContext? sourceTrace,
  BrowserInspectTargetLanguage targetLanguage =
      browserInspectTargetLanguageAuto,
}) {
  final request = userRequest.trim();
  final trace = sourceTrace ??
      BrowserSourceTraceContext.unavailable(
          'Source tracing was not configured.');
  final selectedTargetLanguage =
      browserInspectTargetLanguageById(targetLanguage.id);
  final detectedTargetTechStack = browserElementTargetTechStack(
    context,
    sourceTrace: trace,
  );
  final targetTechStack =
      selectedTargetLanguage.id == browserInspectTargetLanguageAuto.id
          ? detectedTargetTechStack
          : selectedTargetLanguage.techStack;
  final styles = context.computedStyles.entries
      .take(16)
      .map((entry) => '${entry.key}: ${entry.value}')
      .join('; ');
  final diagnosticsSummary = browserInspectorDiagnosticsSummary(context);
  final buffer = StringBuffer()
    ..writeln('Update the selected browser preview element:')
    ..writeln()
    ..writeln('Target technology: $targetTechStack')
    ..writeln(
      selectedTargetLanguage.id == browserInspectTargetLanguageAuto.id
          ? 'Use this technology stack when deciding which files, components, and framework conventions to inspect or edit. Do not assume Flutter unless the context below explicitly says Flutter was detected.'
          : 'The user selected ${selectedTargetLanguage.label}; prefer ${selectedTargetLanguage.techStack} files, components, and framework conventions when inspecting or editing. Only override this if the repository evidence clearly points elsewhere.',
    )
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
  if (diagnosticsSummary.isNotEmpty) {
    buffer
      ..writeln()
      ..writeln('DevTools-style inspector summary:')
      ..writeln(diagnosticsSummary);
  }
  if (context.selectionPoint.available) {
    final point = context.selectionPoint;
    final eventType = point.eventType.trim().isEmpty
        ? 'browser pointer event'
        : point.eventType.trim();
    buffer
      ..writeln('- Selection source: $eventType')
      ..writeln(
        '- Selected point: viewport ${point.viewportSummary(context.viewport)}; inside element ${point.elementSummary(context.rect)}',
      );
    if (_browserElementIsRenderedSurface(context)) {
      buffer.writeln(
        '- Selection note: DOM target is a rendered Flutter surface; use the selected point, Flutter context, and hit-test path as the precise user target.',
      );
    }
  }
  if (context.hitTargetPath.isNotEmpty) {
    buffer.writeln(
      '- Hit test path: ${context.hitTargetPath.take(8).join(' -> ')}',
    );
  }
  final flutterContext = context.flutterContext;
  if (flutterContext.hasContext) {
    buffer
      ..writeln(
          '- Flutter web surface: ${flutterContext.detected ? 'detected' : 'possible'}')
      ..writeln(
        '- Flutter renderer: ${flutterContext.renderer.trim().isEmpty ? 'unknown' : flutterContext.renderer.trim()}',
      );
    if (flutterContext.surfaceSelector.trim().isNotEmpty) {
      buffer.writeln(
          '- Flutter surface selector: ${flutterContext.surfaceSelector.trim()}');
    }
    if (flutterContext.surfaceDescription.trim().isNotEmpty) {
      buffer.writeln(
          '- Flutter surface: ${flutterContext.surfaceDescription.trim()}');
    }
    final semanticParts = <String>[
      if (flutterContext.semanticLabel.trim().isNotEmpty)
        'label="${flutterContext.semanticLabel.trim()}"',
      if (flutterContext.semanticRole.trim().isNotEmpty)
        'role=${flutterContext.semanticRole.trim()}',
      if (flutterContext.semanticValue.trim().isNotEmpty)
        'value="${flutterContext.semanticValue.trim()}"',
      if (flutterContext.semanticHint.trim().isNotEmpty)
        'hint="${flutterContext.semanticHint.trim()}"',
    ];
    if (semanticParts.isNotEmpty) {
      buffer.writeln('- Flutter semantics: ${semanticParts.join('; ')}');
    }
    if (flutterContext.nearestSemanticsPath.isNotEmpty) {
      buffer.writeln(
        '- Flutter semantics path: ${flutterContext.nearestSemanticsPath.take(8).join(' -> ')}',
      );
    }
  }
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
    ..writeln(
        '- Status: ${trace.status.trim().isEmpty ? 'unavailable' : trace.status}')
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

String browserInspectorDiagnosticsSummary(BrowserElementContext context) {
  final lines = <String>[];
  final selected = _browserElementDisplayName(context);
  if (selected.isNotEmpty) {
    lines.add('- Selected node: $selected');
  }
  if (context.flutterContext.hasContext) {
    final flutter = context.flutterContext;
    final type = flutter.semanticRole.trim().isEmpty
        ? 'Flutter surface'
        : 'Flutter ${flutter.semanticRole.trim()}';
    final label = flutter.semanticLabel.trim().isEmpty
        ? flutter.surfaceDescription.trim()
        : flutter.semanticLabel.trim();
    lines.add(
      '- Widget/semantics: ${label.isEmpty ? type : '$type — $label'}',
    );
    if (flutter.nearestSemanticsPath.isNotEmpty) {
      lines.add(
        '- Widget tree: ${flutter.nearestSemanticsPath.take(6).join(' ← ')}',
      );
    }
  } else if (context.hitTargetPath.isNotEmpty) {
    lines.add('- DOM tree: ${context.hitTargetPath.take(6).join(' ← ')}');
  }
  final layout = <String>[];
  if (!context.rect.isEmpty) {
    layout.add('bounds ${context.rect.summary}');
  }
  final display = context.computedStyles['display']?.trim() ?? '';
  final position = context.computedStyles['position']?.trim() ?? '';
  if (display.isNotEmpty) {
    layout.add('display $display');
  }
  if (position.isNotEmpty) {
    layout.add('position $position');
  }
  if (layout.isNotEmpty) {
    lines.add('- Layout: ${layout.join('; ')}');
  }
  final attrs = <String>[];
  for (final key in const [
    'role',
    'aria-label',
    'data-testid',
    'data-test-id',
    'title',
    'alt',
  ]) {
    final value = context.attributes[key]?.trim() ?? '';
    if (value.isNotEmpty) {
      attrs.add('$key=$value');
    }
  }
  if (attrs.isNotEmpty) {
    lines.add('- Properties: ${attrs.take(6).join('; ')}');
  }
  return lines.join('\n');
}

bool _browserElementIsRenderedSurface(BrowserElementContext context) {
  final tag = context.tagName.toLowerCase();
  final selector = context.selector.toLowerCase();
  return context.flutterContext.hasContext ||
      tag == 'canvas' ||
      tag.startsWith('flt-') ||
      selector.contains('flt-glass-pane') ||
      selector.contains('flt-scene-host') ||
      selector.contains('flt-semantics') ||
      selector.contains('flutter-view');
}

String formatBrowserElementChatDisplayText({
  required String userRequest,
  required BrowserElementContext context,
}) {
  final label = _browserElementDisplayName(context);
  return 'Inspect $label';
}

String _browserElementDisplayName(BrowserElementContext context) {
  final semantic = _firstNonEmpty([
    context.flutterContext.semanticLabel,
    context.flutterContext.semanticValue,
    context.attributes['aria-label'],
    context.attributes['title'],
    context.attributes['alt'],
    context.attributes['data-testid'],
    context.attributes['data-test-id'],
    context.attributes['name'],
  ]);
  if (semantic.isNotEmpty) {
    return _compactBrowserDisplayName(semantic);
  }

  final role = context.attributes['role']?.trim() ?? '';
  final text = _compactBrowserDisplayName(context.text);
  if (role.isNotEmpty && text.isNotEmpty) {
    return _compactBrowserDisplayName('$text $role');
  }
  if (text.isNotEmpty) {
    return text;
  }

  final selector = _compactBrowserDisplayName(context.selector);
  if (selector.isNotEmpty) {
    return selector;
  }

  final tag = _compactBrowserDisplayName(context.tagName);
  if (tag.isNotEmpty && tag != 'element') {
    return tag;
  }

  return 'selected element';
}

String _firstNonEmpty(Iterable<String?> values) {
  for (final value in values) {
    final trimmed = value?.trim() ?? '';
    if (trimmed.isNotEmpty) {
      return trimmed;
    }
  }
  return '';
}

String _compactBrowserDisplayName(String value, {int max = 80}) {
  final compact = value.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.length <= max) {
    return compact;
  }
  return '${compact.substring(0, max).trim()}…';
}

double _browserDouble(Object? value, {double fallback = 0}) {
  if (value is num) {
    return value.toDouble();
  }
  return double.tryParse(value?.toString() ?? '') ?? fallback;
}

String _percentOf(double value, double total) {
  if (total <= 0 || value.isNaN || value.isInfinite) {
    return '';
  }
  final percent = (value / total) * 100;
  return '${_formatDouble(percent)}%';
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

String browserPreviewActionLabel(List<DetectedPreviewUrl> urls) {
  if (urls.length <= 1) {
    return 'Open Browser';
  }
  return 'Open Browser (${urls.length})';
}

BrowserElementContext decodeBrowserElementContextPayload(String payload) {
  try {
    final decoded = jsonDecode(payload);
    return BrowserElementContext.fromJson(_jsonMap(decoded));
  } catch (_) {
    return BrowserElementContext.fromJson(const {});
  }
}

Map<String, dynamic> _jsonMap(Object? value) {
  if (value is Map<String, dynamic>) {
    return value;
  }
  if (value is Map) {
    return value.map((key, item) => MapEntry(key.toString(), item));
  }
  return <String, dynamic>{};
}

Map<String, String> _stringMap(Object? value) {
  final map = _jsonMap(value);
  return {
    for (final entry in map.entries)
      if (entry.value != null && entry.value.toString().trim().isNotEmpty)
        entry.key: entry.value.toString(),
  };
}

List<Object?> _list(Object? value) {
  if (value is List) {
    return value;
  }
  return const [];
}

List<String> _stringList(Object? value) {
  return _list(value).map((item) => item.toString()).toList();
}

String _string(Object? value, {String fallback = ''}) {
  if (value == null) {
    return fallback;
  }
  final text = value.toString();
  return text.isEmpty ? fallback : text;
}

int _int(Object? value, {int fallback = 0}) {
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value?.toString() ?? '') ?? fallback;
}

bool _bool(Object? value, {bool fallback = false}) {
  if (value is bool) {
    return value;
  }
  final normalized = value?.toString().trim().toLowerCase();
  if (normalized == 'true' || normalized == '1' || normalized == 'yes') {
    return true;
  }
  if (normalized == 'false' || normalized == '0' || normalized == 'no') {
    return false;
  }
  return fallback;
}

double _double(Object? value) {
  if (value is double) {
    return value;
  }
  if (value is num) {
    return value.toDouble();
  }
  return double.tryParse(value?.toString() ?? '') ?? 0;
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
    if (element && !previousOutline.has(element)) previousOutline.set(element, element.style.outline || '');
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
  function clearHover() { if (hovered && hovered !== selected) restoreOutline(hovered); hovered = null; }
  function clearSelected() { if (selected) restoreOutline(selected); selected = null; }
  function cssEscapeValue(value) {
    if (window.CSS && window.CSS.escape) return window.CSS.escape(value);
    return String(value).replace(/[^a-zA-Z0-9_-]/g, '\\$&');
  }
  function selectorFor(element) {
    if (!element || !element.tagName) return '';
    if (element === document.body) return 'body';
    if (element === document.documentElement) return 'html';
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
        const siblings = Array.from(parent.children).filter(function(child) { return child.tagName === current.tagName; });
        if (siblings.length > 1) part += ':nth-of-type(' + (siblings.indexOf(current) + 1) + ')';
      }
      parts.unshift(part);
      current = current.parentElement;
    }
    return parts.join(' > ');
  }
  function safeAttributes(element) {
    const attrs = {};
    if (!element || !element.attributes) return attrs;
    Array.from(element.attributes).slice(0, 24).forEach(function(attr) { attrs[attr.name] = String(attr.value).slice(0, 240); });
    return attrs;
  }
  function styleSubset(element) {
    const computed = window.getComputedStyle(element);
    const names = ['display','position','width','height','color','background-color','font-size','font-family','font-weight','line-height','border','border-radius','flex-direction','align-items','justify-content','gap','grid-template-columns','z-index'];
    const result = {};
    for (const name of names) result[name] = computed.getPropertyValue(name);
    return result;
  }
  function domSnippet(element) {
    const html = element.outerHTML || '';
    return html.length > 1600 ? html.slice(0, 1600) + '…' : html;
  }
  function compactText(value, max) {
    return String(value || '').trim().replace(/\s+/g, ' ').slice(0, max);
  }
  function describeElement(element) {
    if (!element || !element.tagName) return '';
    const label = selectorFor(element) || element.tagName.toLowerCase();
    const details = [];
    const role = element.getAttribute && element.getAttribute('role');
    const aria = element.getAttribute && (
      element.getAttribute('aria-label') ||
      element.getAttribute('aria-roledescription') ||
      element.getAttribute('title') ||
      element.getAttribute('alt') ||
      element.getAttribute('data-semantics-label') ||
      element.getAttribute('data-testid') ||
      element.getAttribute('data-test-id')
    );
    const text = compactText(element.innerText || element.textContent || '', 80);
    if (role) details.push('role=' + compactText(role, 40));
    if (aria) details.push('label="' + compactText(aria, 80) + '"');
    if (text && text !== aria) details.push('text="' + text + '"');
    return details.length ? label + ' [' + details.join(', ') + ']' : label;
  }
  function isFlutterElement(element) {
    if (!element || !element.tagName) return false;
    const tag = element.tagName.toLowerCase();
    const id = String(element.id || '').toLowerCase();
    const cls = element.className && typeof element.className === 'string' ? element.className.toLowerCase() : '';
    return tag.indexOf('flt-') === 0 ||
      tag === 'flutter-view' ||
      tag === 'canvas' ||
      id.indexOf('flt-') >= 0 ||
      cls.indexOf('flt-') >= 0 ||
      cls.indexOf('flutter') >= 0 ||
      !!(element.getAttribute && (
        element.getAttribute('flt-semantics-identifier') ||
        element.getAttribute('data-semantics-label')
      ));
  }
  function closestFlutterSurface(element) {
    let current = element;
    while (current && current.nodeType === Node.ELEMENT_NODE) {
      if (isFlutterElement(current)) return current;
      current = current.parentElement || (current.getRootNode && current.getRootNode().host) || null;
    }
    return document.querySelector('flutter-view, flt-glass-pane, flt-scene-host, flt-semantics-host, canvas');
  }
  function flutterRendererFor(surface) {
    if (!surface) return '';
    const tag = (surface.tagName || '').toLowerCase();
    if (tag === 'canvas' || document.querySelector('flt-canvas, canvas')) return 'canvas';
    if (document.querySelector('flt-semantics-host, flt-semantics, flutter-view, flt-glass-pane')) return 'html';
    return tag.indexOf('flt-') === 0 || tag === 'flutter-view' ? 'html' : '';
  }
  function semanticValue(element, names) {
    if (!element || !element.getAttribute) return '';
    for (const name of names) {
      const value = element.getAttribute(name);
      if (value) return compactText(value, 160);
    }
    return '';
  }
  function nearestFlutterSemanticsPath(element, event) {
    const result = [];
    const seen = new Set();
    function push(node) {
      const candidate = normalizeElement(node);
      if (!candidate || seen.has(candidate)) return;
      const role = semanticValue(candidate, ['role', 'aria-role']);
      const label = semanticValue(candidate, ['aria-label', 'data-semantics-label', 'aria-roledescription', 'title']);
      const identifier = semanticValue(candidate, ['flt-semantics-identifier', 'data-semantics-identifier']);
      const tag = (candidate.tagName || '').toLowerCase();
      if (label || role || identifier || tag.indexOf('flt-semantics') === 0) {
        seen.add(candidate);
        const parts = [];
        if (tag) parts.push(tag);
        if (role) parts.push('role=' + role);
        if (label) parts.push('label="' + label + '"');
        if (identifier) parts.push('id=' + identifier);
        result.push(parts.join(' '));
      }
    }
    push(element);
    let current = element && element.parentElement;
    while (current && result.length < 8) { push(current); current = current.parentElement; }
    if (event && typeof event.composedPath === 'function') {
      for (const node of event.composedPath()) { if (result.length >= 8) break; push(node); }
    }
    return result.slice(0, 8);
  }
  function flutterContextFor(element, event) {
    const surface = closestFlutterSurface(element);
    const semanticElement = element && element.getAttribute ? element : null;
    const semanticLabel = semanticValue(semanticElement, ['aria-label', 'data-semantics-label', 'title', 'alt']);
    const semanticRole = semanticValue(semanticElement, ['role', 'aria-roledescription']);
    const semanticValueText = semanticValue(semanticElement, ['aria-valuetext', 'aria-value', 'value']);
    const semanticHint = semanticValue(semanticElement, ['aria-description', 'data-semantics-hint']);
    const path = nearestFlutterSemanticsPath(element, event);
    return {
      detected: !!surface || isFlutterElement(element),
      renderer: flutterRendererFor(surface),
      semanticLabel: semanticLabel,
      semanticRole: semanticRole,
      semanticValue: semanticValueText,
      semanticHint: semanticHint,
      surfaceSelector: surface ? selectorFor(surface) : '',
      surfaceDescription: surface ? describeElement(surface) : '',
      nearestSemanticsPath: path
    };
  }
  function selectionPointFor(element, event) {
    const point = pointerPoint(event);
    if (!point) return {available: false};
    const rect = element.getBoundingClientRect();
    return {
      available: true,
      viewportX: point.x,
      viewportY: point.y,
      pageX: point.pageX,
      pageY: point.pageY,
      elementX: point.x - rect.left,
      elementY: point.y - rect.top,
      eventType: event && event.type ? String(event.type) : ''
    };
  }
  function hitTargetPathFor(event, selected) {
    const result = [];
    const seen = new Set();
    function push(node) {
      const element = normalizeElement(node);
      if (!element || seen.has(element)) return;
      seen.add(element);
      const label = describeElement(element);
      if (label) result.push(label);
    }
    push(selected);
    push(elementFromPointDeep(pointerPoint(event)));
    if (event && typeof event.composedPath === 'function') {
      for (const node of event.composedPath()) push(node);
    }
    push(event && event.target);
    return result.slice(0, 12);
  }
  function payloadFor(element, event) {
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
      selectionPoint: selectionPointFor(element, event),
      hitTargetPath: hitTargetPathFor(event, element),
      flutterContext: flutterContextFor(element, event),
      sourceFile: '', sourceLine: 0, sourceColumn: 0, componentName: '', sourceMapConfidence: ''
    };
  }
  function pointerPoint(event) {
    if (!event) return null;
    const touch = event.changedTouches && event.changedTouches.length ? event.changedTouches[0] : null;
    if (touch) return {x: touch.clientX, y: touch.clientY, pageX: touch.pageX, pageY: touch.pageY};
    if (typeof event.clientX === 'number' && typeof event.clientY === 'number') {
      return {x: event.clientX, y: event.clientY, pageX: event.pageX || event.clientX + window.scrollX, pageY: event.pageY || event.clientY + window.scrollY};
    }
    return null;
  }
  function elementFromPointDeep(point) {
    const elements = elementsFromPointDeep(point);
    return elements.length ? elements[0] : null;
  }
  function elementsFromPointDeep(point) {
    if (!point) return [];
    const result = [];
    const seen = new Set();
    function add(element) {
      const normalized = normalizeElement(element);
      if (!normalized || seen.has(normalized)) return;
      seen.add(normalized);
      result.push(normalized);
    }
    function collect(root) {
      if (!root || typeof root.elementsFromPoint !== 'function') return;
      const stack = root.elementsFromPoint(point.x, point.y) || [];
      for (const element of stack) {
        add(element);
        if (element && element.shadowRoot) collect(element.shadowRoot);
      }
    }
    collect(document);
    if (!result.length && typeof document.elementFromPoint === 'function') {
      add(document.elementFromPoint(point.x, point.y));
    }
    return result;
  }
  function elementFromComposedPath(event) {
    if (typeof event.composedPath !== 'function') return null;
    const path = event.composedPath();
    for (const node of path) {
      if (node && node.nodeType === Node.ELEMENT_NODE &&
          node !== document.documentElement && node !== document.body) {
        return node;
      }
    }
    for (const node of path) {
      if (node && node.nodeType === Node.ELEMENT_NODE) return node;
    }
    return null;
  }
  function elementsFromComposedPath(event) {
    if (!event || typeof event.composedPath !== 'function') return [];
    const result = [];
    const seen = new Set();
    for (const node of event.composedPath()) {
      const element = normalizeElement(node);
      if (!element || seen.has(element)) continue;
      seen.add(element);
      result.push(element);
    }
    return result;
  }
  function normalizeElement(node) {
    if (!node) return null;
    if (node.nodeType === Node.TEXT_NODE) node = node.parentElement;
    if (!node || node.nodeType !== Node.ELEMENT_NODE) return null;
    return node;
  }
  function isPageShellElement(element) {
    if (!element || !element.tagName) return true;
    const tag = element.tagName.toLowerCase();
    return tag === 'html' || tag === 'body' || tag === 'head' || tag === 'script' || tag === 'style' || tag === 'meta' || tag === 'link';
  }
  function hasSemanticSignal(element) {
    if (!element || !element.getAttribute) return false;
    return !!(
      element.getAttribute('aria-label') ||
      element.getAttribute('aria-roledescription') ||
      element.getAttribute('aria-valuetext') ||
      element.getAttribute('aria-description') ||
      element.getAttribute('data-semantics-label') ||
      element.getAttribute('flt-semantics-identifier') ||
      element.getAttribute('data-semantics-identifier') ||
      element.getAttribute('role') ||
      element.getAttribute('title') ||
      element.getAttribute('alt') ||
      element.getAttribute('data-testid') ||
      element.getAttribute('data-test-id')
    );
  }
  function isInteractiveElement(element) {
    if (!element || !element.tagName) return false;
    const tag = element.tagName.toLowerCase();
    const role = element.getAttribute && String(element.getAttribute('role') || '').toLowerCase();
    return ['a','button','input','select','textarea','summary','option'].indexOf(tag) >= 0 ||
      ['button','link','checkbox','radio','switch','tab','menuitem','textbox','slider','combobox'].indexOf(role) >= 0 ||
      !!(element.getAttribute && element.getAttribute('onclick'));
  }
  function isBroadFlutterSurface(element) {
    if (!element || !element.tagName) return false;
    const tag = element.tagName.toLowerCase();
    const surfaceTag = tag === 'flutter-view' || tag === 'flt-glass-pane' || tag === 'flt-scene-host' || tag === 'flt-semantics-host' || tag === 'canvas';
    if (!surfaceTag) return false;
    const rect = element.getBoundingClientRect();
    return rect.width >= window.innerWidth * 0.5 && rect.height >= window.innerHeight * 0.5;
  }
  function inspectionCandidateScore(element, point) {
    if (!element || isPageShellElement(element)) return -100000;
    let score = 0;
    const tag = (element.tagName || '').toLowerCase();
    if (hasSemanticSignal(element)) score += 1000;
    if (tag.indexOf('flt-semantics') === 0) score += 900;
    if (isInteractiveElement(element)) score += 500;
    if (isFlutterElement(element)) score += 120;
    if (tag === 'canvas') score += 40;
    const text = compactText(element.innerText || element.textContent || '', 120);
    if (text) score += 80;
    if (isBroadFlutterSurface(element) && !hasSemanticSignal(element)) score -= 700;
    const rect = element.getBoundingClientRect();
    const area = Math.max(1, rect.width * rect.height);
    const viewportArea = Math.max(1, window.innerWidth * window.innerHeight);
    if (area >= viewportArea * 0.85 && !hasSemanticSignal(element)) score -= 250;
    if (point && rect.width > 0 && rect.height > 0 && point.x >= rect.left && point.x <= rect.right && point.y >= rect.top && point.y <= rect.bottom) score += 20;
    return score;
  }
  function bestInspectionCandidate(event) {
    const point = pointerPoint(event);
    const candidates = [];
    const seen = new Set();
    function add(element) {
      const normalized = normalizeElement(element);
      if (!normalized || seen.has(normalized)) return;
      seen.add(normalized);
      candidates.push(normalized);
    }
    // Match Flutter DevTools inspector semantics: the selected widget is the
    // object under the pointer, not the first DOM node that received/bubbled
    // the event. This matters for Flutter web, where flt-glass-pane,
    // flutter-view, and canvas nodes can cover the real semantics target.
    for (const element of elementsFromPointDeep(point)) add(element);
    for (const element of elementsFromComposedPath(event)) add(element);
    add(event && event.target);
    if (!candidates.length) return null;
    let best = candidates[0];
    let bestScore = inspectionCandidateScore(best, point);
    for (const candidate of candidates.slice(1)) {
      const score = inspectionCandidateScore(candidate, point);
      if (score > bestScore) { best = candidate; bestScore = score; }
    }
    return best;
  }
  function targetForEvent(event) {
    return bestInspectionCandidate(event);
  }
  function onMove(event) {
    if (!enabled) return;
    const target = targetForEvent(event);
    if (!target || target === hovered) return;
    clearHover(); hovered = target; if (hovered !== selected) setOutline(hovered, hoverOutline);
  }
  function onSelect(event) {
    if (!enabled) return;
    if (typeof event.button === 'number' && event.button !== 0) return;
    const target = targetForEvent(event);
    if (!target) return;
    if (event.cancelable) event.preventDefault();
    event.stopPropagation(); clearHover(); clearSelected(); selected = target;
    setOutline(selected, selectedOutline);
    BrowserElementSelected.postMessage(JSON.stringify(payloadFor(selected, event)));
  }
  window.__tasteCodeInspectorSetEnabled = function(next) {
    enabled = !!next;
    if (!enabled) { clearHover(); clearSelected(); }
  };
  document.addEventListener('mousemove', onMove, true);
  document.addEventListener('pointermove', onMove, true);
  document.addEventListener('pointerdown', onSelect, true);
  document.addEventListener('mousedown', onSelect, true);
  document.addEventListener('touchstart', onSelect, true);
  document.addEventListener('click', onSelect, true);
})();
''';
