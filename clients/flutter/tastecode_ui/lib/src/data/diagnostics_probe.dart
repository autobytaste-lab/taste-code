// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:convert';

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

@immutable
class DiagnosticsToolTraceEntry {
  const DiagnosticsToolTraceEntry({
    required this.seq,
    required this.phase,
    required this.timestamp,
    required this.chatId,
    required this.active,
    required this.toolId,
    required this.toolName,
    required this.toolKey,
    required this.inputFingerprint,
    required this.running,
    required this.inputChars,
    required this.outputChars,
    required this.displayToolCount,
    required this.matchingDisplayToolCount,
    required this.feedToolCount,
    required this.matchingFeedToolCount,
    required this.samePhaseFingerprintCount,
    required this.samePhaseIdCount,
    required this.duplicateSuspected,
    required this.note,
  });

  final int seq;
  final String phase;
  final DateTime timestamp;
  final String chatId;
  final bool active;
  final String toolId;
  final String toolName;
  final String toolKey;
  final String inputFingerprint;
  final bool running;
  final int inputChars;
  final int outputChars;
  final int displayToolCount;
  final int matchingDisplayToolCount;
  final int feedToolCount;
  final int matchingFeedToolCount;
  final int samePhaseFingerprintCount;
  final int samePhaseIdCount;
  final bool duplicateSuspected;
  final String note;

  String get statusLabel {
    if (duplicateSuspected) {
      return 'duplicate?';
    }
    return running ? 'running' : 'done';
  }

  String get summary {
    final parts = <String>[
      phase,
      toolName.isEmpty ? 'tool' : toolName,
      if (toolId.isNotEmpty) toolId,
      if (inputFingerprint.isNotEmpty) 'fp $inputFingerprint',
      'display $matchingDisplayToolCount/$displayToolCount',
      'feed $matchingFeedToolCount/$feedToolCount',
      if (samePhaseFingerprintCount > 1)
        'same phase+input x$samePhaseFingerprintCount',
      if (samePhaseIdCount > 1) 'same phase+id x$samePhaseIdCount',
      'in $inputChars',
      'out $outputChars',
      if (note.isNotEmpty) note,
    ];
    return parts.join(' · ');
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
  DiagnosticsProbe({int maxEvents = 200, int maxToolTraces = 120})
      : _maxEvents = maxEvents,
        _maxToolTraces = maxToolTraces,
        _monitoringEnabled = false;

  final int _maxEvents;
  final int _maxToolTraces;
  final List<DiagnosticsEventEntry> _events = [];
  final List<DiagnosticsToolTraceEntry> _toolTraces = [];

  bool get monitoringEnabled => _monitoringEnabled;
  bool _monitoringEnabled;

  /// Toggles the monitoring state. When disabled, events/tool traces are
  /// still accepted by the public methods (so callers don't need to guard)
  /// but the probe silently drops work until monitoring is re-enabled.
  void toggleMonitoring() {
    _monitoringEnabled = !_monitoringEnabled;
    notifyConditionally();
  }

  List<DiagnosticsEventEntry> get events =>
      List<DiagnosticsEventEntry>.unmodifiable(_events);
  List<DiagnosticsToolTraceEntry> get toolTraces =>
      List<DiagnosticsToolTraceEntry>.unmodifiable(_toolTraces);

  int get duplicateToolTraceCount =>
      _toolTraces.where((entry) => entry.duplicateSuspected).length;

  DiagnosticsConnectionSnapshot connection =
      const DiagnosticsConnectionSnapshot();
  RuntimeTokenSpeed? lastTokenSpeed;
  RuntimeCompaction? lastCompaction;

  /// Records a streamed [RuntimeEvent] for the panel. Safe to call from the
  /// SSE ingestion hot path; does not retain the event map itself.
  void recordEvent(RuntimeEvent event,
      {String chatId = '', bool active = true}) {
    if (!_monitoringEnabled) return;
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

  void recordToolTrace({
    required int seq,
    required String phase,
    required String chatId,
    required bool active,
    required RuntimeTool tool,
    required int displayToolCount,
    required int matchingDisplayToolCount,
    required int feedToolCount,
    required int matchingFeedToolCount,
    bool duplicateSuspected = false,
    String note = '',
  }) {
    if (!_monitoringEnabled) return;
    final inputFingerprint = diagnosticsToolInputFingerprint(tool);
    final samePhaseFingerprintCount = 1 +
        _toolTraces.where((entry) {
          return entry.chatId == chatId &&
              entry.phase == phase &&
              entry.toolName == tool.name &&
              entry.inputFingerprint == inputFingerprint &&
              inputFingerprint.isNotEmpty;
        }).length;
    final samePhaseIdCount = tool.id.trim().isEmpty
        ? 1
        : 1 +
            _toolTraces.where((entry) {
              return entry.chatId == chatId &&
                  entry.phase == phase &&
                  entry.toolId == tool.id;
            }).length;
    final entry = DiagnosticsToolTraceEntry(
      seq: seq,
      phase: phase,
      timestamp: DateTime.now(),
      chatId: chatId,
      active: active,
      toolId: tool.id,
      toolName: tool.name,
      toolKey: tool.key,
      inputFingerprint: inputFingerprint,
      running: tool.running,
      inputChars: tool.input.length,
      outputChars: tool.output.length,
      displayToolCount: displayToolCount,
      matchingDisplayToolCount: matchingDisplayToolCount,
      feedToolCount: feedToolCount,
      matchingFeedToolCount: matchingFeedToolCount,
      samePhaseFingerprintCount: samePhaseFingerprintCount,
      samePhaseIdCount: samePhaseIdCount,
      duplicateSuspected: duplicateSuspected ||
          matchingDisplayToolCount > 1 ||
          matchingFeedToolCount > 1 ||
          samePhaseFingerprintCount > 1 ||
          samePhaseIdCount > 1,
      note: note,
    );
    _toolTraces.add(entry);
    while (_toolTraces.length > _maxToolTraces) {
      _toolTraces.removeAt(0);
    }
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
    _toolTraces.clear();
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

String diagnosticsToolInputFingerprint(RuntimeTool tool) {
  final normalizedInput = _diagnosticsNormalizeToolInput(tool.input);
  if (normalizedInput.isEmpty) {
    return '';
  }
  var hash = 0x811c9dc5;
  final value = '${tool.name.trim().toLowerCase()}\x00$normalizedInput';
  for (final unit in value.codeUnits) {
    hash ^= unit;
    hash = (hash * 0x01000193) & 0xffffffff;
  }
  return hash.toRadixString(16).padLeft(8, '0');
}

String _diagnosticsNormalizeToolInput(String input) {
  final trimmed = input.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  try {
    return jsonEncode(jsonDecode(trimmed));
  } catch (_) {
    return trimmed.replaceAll(RegExp(r'\s+'), ' ');
  }
}

bool diagnosticsToolTraceMatches(
  RuntimeTool target,
  RuntimeTool candidate, {
  String candidateKey = '',
}) {
  final targetId = target.id.trim();
  if (targetId.isNotEmpty && candidate.id.trim() == targetId) {
    return true;
  }

  final targetKey = target.key.trim();
  if (targetKey.isNotEmpty && candidateKey.trim() == targetKey) {
    return true;
  }

  final targetFingerprint = diagnosticsToolInputFingerprint(target);
  if (targetFingerprint.isNotEmpty &&
      diagnosticsToolInputFingerprint(candidate) == targetFingerprint) {
    return true;
  }

  if (targetId.isEmpty && targetFingerprint.isEmpty) {
    final targetName = target.name.trim();
    return targetName.isNotEmpty && candidate.name.trim() == targetName;
  }
  return false;
}
