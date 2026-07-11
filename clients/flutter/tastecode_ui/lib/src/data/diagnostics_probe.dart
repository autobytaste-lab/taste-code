import 'package:flutter/foundation.dart';

import 'runtime_models.dart';

/// A single captured [RuntimeEvent] row kept for the Diagnostics panel.
///
/// The raw [RuntimeEvent] is not retained directly because the panel only
/// needs a compact preview (type, seq, timestamp, a short payload excerpt) and
/// the full event map can be large. Keeping an immutable snapshot avoids
/// holding references to the streaming map after the turn completes.
@immutable
class DiagnosticsEventEntry {
  const DiagnosticsEventEntry({
    required this.seq,
    required this.type,
    required this.timestamp,
    required this.chatId,
    required this.active,
    required this.preview,
  });

  final int seq;
  final String type;
  final DateTime timestamp;
  final String chatId;
  final bool active;
  final String preview;

  /// A short, single-line preview derived from the event payload. Anything
  /// longer than [previewMaxChars] is truncated with an ellipsis.
  static const int previewMaxChars = 120;

  static String previewFor(RuntimeEvent event) {
    String value;
    switch (event.type) {
      case 'text':
        value = event.text;
        break;
      case 'reasoning':
        value = event.reasoning;
        break;
      case 'error':
        value = event.error;
        break;
      case 'status':
        value = event.status;
        break;
      case 'finish':
        value = event.finishReason.isEmpty
            ? 'finish'
            : 'finish: ${event.finishReason}';
        break;
      case 'tool':
        final tool = event.tool;
        value = tool == null ? 'tool' : 'tool: ${tool.name}';
        break;
      case 'ask':
        final ask = event.ask;
        value = ask == null ? 'ask' : 'ask: ${ask.question}';
        break;
      case 'token_speed':
        final speed = event.tokenSpeed;
        value = speed == null
            ? 'token_speed'
            : 'tok/s ${speed.tokensPerSecond.toStringAsFixed(1)} · ttft ${speed.timeToFirstTokenMs}ms';
        break;
      case 'context':
        final context = event.context;
        value = context == null
            ? 'context'
            : 'context ${context.used}/${context.max}';
        break;
      case 'compaction':
        final compaction = event.compaction;
        value = compaction == null
            ? 'compaction'
            : 'compaction ${compaction.beforeTokens}→${compaction.afterTokens} tokens';
        break;
      case 'provider':
        final provider = event.provider;
        value = provider == null
            ? 'provider'
            : 'provider ${provider.provider} · ${provider.model}';
        break;
      case 'workforce':
        value = 'workforce';
        break;
      default:
        value = event.type.isEmpty ? 'event' : event.type;
    }
    final trimmed = value.replaceAll(RegExp(r'\s+'), ' ').trim();
    if (trimmed.length <= previewMaxChars) {
      return trimmed;
    }
    return '${trimmed.substring(0, previewMaxChars - 1)}…';
  }
}

/// Snapshot of the runtime connection health shown at the top of the panel.
@immutable
class DiagnosticsConnectionSnapshot {
  const DiagnosticsConnectionSnapshot({
    this.online = false,
    this.detail = '',
    this.lastEventAt,
    this.connectAttempts = 0,
    this.maxConnectAttempts = 0,
    this.lastError = '',
  });

  final bool online;
  final String detail;
  final DateTime? lastEventAt;
  final int connectAttempts;
  final int maxConnectAttempts;
  final String lastError;

  DiagnosticsConnectionSnapshot copyWith({
    bool? online,
    String? detail,
    DateTime? lastEventAt,
    int? connectAttempts,
    int? maxConnectAttempts,
    String? lastError,
    bool clearLastError = false,
  }) {
    return DiagnosticsConnectionSnapshot(
      online: online ?? this.online,
      detail: detail ?? this.detail,
      lastEventAt: lastEventAt ?? this.lastEventAt,
      connectAttempts: connectAttempts ?? this.connectAttempts,
      maxConnectAttempts: maxConnectAttempts ?? this.maxConnectAttempts,
      lastError: clearLastError ? '' : (lastError ?? this.lastError),
    );
  }
}

/// Captures observability data for the Diagnostics right-panel tab.
///
/// The app already ingests every [RuntimeEvent] through
/// `_TasteCodeHomeState._applyEventToChat` and tracks connection state on the
/// home state, but none of it is surfaced — it only flows to `debugPrint` via
/// [ChatPerformanceProbe]. This probe is the in-memory display layer: a rolling
/// ring buffer of recent events plus the last token-speed/compaction/connection
/// snapshots, exposed to the UI as a [ChangeNotifier] so the panel rebuilds
/// live without polling.
///
/// It is observability-only: recording never throws and never alters existing
/// turn handling. Callers guard nothing — the probe swallows work when there
/// are no listeners (see [notifyConditionally]).
class DiagnosticsProbe extends ChangeNotifier {
  DiagnosticsProbe({int maxEvents = 200}) : _maxEvents = maxEvents;

  final int _maxEvents;
  final List<DiagnosticsEventEntry> _events = [];

  List<DiagnosticsEventEntry> get events =>
      List<DiagnosticsEventEntry>.unmodifiable(_events);

  DiagnosticsConnectionSnapshot connection =
      const DiagnosticsConnectionSnapshot();
  RuntimeTokenSpeed? lastTokenSpeed;
  RuntimeCompaction? lastCompaction;

  /// Records a streamed [RuntimeEvent] for the panel. Safe to call from the
  /// SSE ingestion hot path; does not retain the event map itself.
  void recordEvent(RuntimeEvent event,
      {String chatId = '', bool active = true}) {
    final entry = DiagnosticsEventEntry(
      seq: event.seq,
      type: event.type,
      timestamp: DateTime.now(),
      chatId: chatId,
      active: active,
      preview: DiagnosticsEventEntry.previewFor(event),
    );
    _events.add(entry);
    while (_events.length > _maxEvents) {
      _events.removeAt(0);
    }
    if (event.type == 'token_speed') {
      final speed = event.tokenSpeed;
      if (speed != null) {
        lastTokenSpeed = speed;
      }
    } else if (event.type == 'compaction') {
      final compaction = event.compaction;
      if (compaction != null) {
        lastCompaction = compaction;
      }
    } else if (event.type == 'error' && event.error.isNotEmpty) {
      connection = connection.copyWith(lastError: event.error);
    }
    connection = connection.copyWith(lastEventAt: entry.timestamp);
    notifyConditionally();
  }

  /// Marks the runtime connection online/offline with an optional detail line
  /// (e.g. the provider/model or the offline error).
  void setConnection({required bool online, String detail = ''}) {
    connection = connection.copyWith(
      online: online,
      detail: detail,
      clearLastError: online,
    );
    notifyConditionally();
  }

  /// Tracks reconnect attempts from the turn-stream retry loop.
  void recordConnectAttempt(int attempt, int maxAttempts) {
    connection = connection.copyWith(
      connectAttempts: attempt,
      maxConnectAttempts: maxAttempts,
    );
    notifyConditionally();
  }

  /// Clears the recorded events and token/compaction snapshots (keeps the
  /// connection snapshot so the banner still reflects live status).
  void clearEvents() {
    _events.clear();
    lastTokenSpeed = null;
    lastCompaction = null;
    notifyConditionally();
  }

  /// Only notifies when there are listeners — the probe is always recording
  /// (even when the tab is closed) so the buffer is ready when opened, but we
  /// avoid scheduling frame callbacks for an invisible panel.
  void notifyConditionally() {
    if (hasListeners) {
      notifyListeners();
    }
  }
}
