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

  bool get hasMinimumSendContext =>
      selector.trim().isNotEmpty || text.trim().isNotEmpty;

  bool get isPartial =>
      selector.trim().isEmpty ||
      tagName.trim().isEmpty ||
      domSnippet.trim().isEmpty ||
      computedStyles.isEmpty ||
      rect.isEmpty;

  String get elementLabel {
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

String formatBrowserElementChatPrompt({
  required String userRequest,
  required BrowserElementContext context,
  BrowserSourceTraceContext? sourceTrace,
}) {
  final request = userRequest.trim();
  final trace = sourceTrace ??
      BrowserSourceTraceContext.unavailable(
          'Source tracing was not configured.');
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

String formatBrowserElementChatDisplayText({
  required String userRequest,
  required BrowserElementContext context,
}) {
  final item = _browserElementDisplayItem(context);
  final request = _browserInspectDisplayCompact(userRequest);
  final prefix = item.isEmpty ? 'Inspect item' : 'Inspect item $item';
  if (request.isEmpty) {
    return prefix;
  }
  return '$prefix: $request';
}

String _browserElementDisplayItem(BrowserElementContext context) {
  final id = _browserInspectDisplayCompact(context.id);
  if (id.isNotEmpty) {
    return '#${_browserInspectDisplayPreview(id, 48)}';
  }
  final label = _browserInspectDisplayCompact(context.elementLabel);
  if (label.isNotEmpty && label != 'element') {
    return _browserInspectDisplayPreview(label, 48);
  }
  final selector = _browserInspectDisplayCompact(context.selector);
  if (selector.isNotEmpty) {
    return _browserInspectDisplayPreview(selector, 48);
  }
  final text = _browserInspectDisplayCompact(context.text);
  if (text.isNotEmpty) {
    return '"${_browserInspectDisplayPreview(text, 42)}"';
  }
  return '';
}

String _browserInspectDisplayCompact(String value) {
  return value.trim().replaceAll(RegExp(r'\s+'), ' ');
}

String _browserInspectDisplayPreview(String value, int max) {
  if (value.length <= max) {
    return value;
  }
  if (max <= 3) {
    return value.substring(0, max);
  }
  return '${value.substring(0, max - 3)}...';
}

double _browserDouble(Object? value, {double fallback = 0}) {
  if (value is num) {
    return value.toDouble();
  }
  return double.tryParse(value?.toString() ?? '') ?? fallback;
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
      sourceFile: '', sourceLine: 0, sourceColumn: 0, componentName: '', sourceMapConfidence: ''
    };
  }
  function onMove(event) {
    if (!enabled) return;
    const target = event.target;
    if (!target || target === hovered || target === document.documentElement || target === document.body) return;
    clearHover(); hovered = target; if (hovered !== selected) setOutline(hovered, hoverOutline);
  }
  function onClick(event) {
    if (!enabled) return;
    const target = event.target;
    if (!target || target === document.documentElement || target === document.body) return;
    event.preventDefault(); event.stopPropagation(); clearHover(); clearSelected(); selected = target;
    setOutline(selected, selectedOutline);
    BrowserElementSelected.postMessage(JSON.stringify(payloadFor(selected)));
  }
  window.__tasteCodeInspectorSetEnabled = function(next) {
    enabled = !!next;
    if (!enabled) { clearHover(); clearSelected(); }
  };
  document.addEventListener('mousemove', onMove, true);
  document.addEventListener('click', onClick, true);
})();
''';
