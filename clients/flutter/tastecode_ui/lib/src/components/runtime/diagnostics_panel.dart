// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

/// Right-panel tab that surfaces live diagnostics for the
/// LLM-provider → Go-runtime → client streaming pipeline.
///
/// Everything shown here is already flowing through the app (captured by
/// [DiagnosticsProbe], [ChatPerformanceCounters], [RuntimeSession] and the
/// connection-state setters) but otherwise only reaches `debugPrint`. The
/// panel is a read-only display layer over that telemetry, rebuilt live via
/// [ListenableBuilder] on the probe.
class _DiagnosticsPanel extends StatefulWidget {
  const _DiagnosticsPanel({
    required this.probe,
    required this.session,
    required this.serverOnline,
    required this.serverStatusDetail,
    required this.activeContext,
    required this.performanceCounters,
    required this.resourceSnapshot,
  });

  final DiagnosticsProbe probe;
  final RuntimeSession? session;
  final bool serverOnline;
  final String serverStatusDetail;
  final RuntimeContext? activeContext;
  final ChatPerformanceCounters? performanceCounters;
  final TasteCodeUiResourceSnapshot? resourceSnapshot;

  @override
  State<_DiagnosticsPanel> createState() => _DiagnosticsPanelState();
}

class _DiagnosticsPanelState extends State<_DiagnosticsPanel> {
  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final probe = widget.probe;
    final connection = probe.connection;
    final session = widget.session;
    final context$ = widget.activeContext;
    final speed = probe.lastTokenSpeed;
    final compaction = probe.lastCompaction;
    final events = probe.events;
    final toolTraces = probe.toolTraces;
    final offline = !widget.serverOnline || !connection.online;
    final lastError = connection.lastError;

    return Column(
      children: [
        // Header: online/offline pill + last-event age + monitoring toggle + clear button.
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 8, 10, 6),
          child: Row(
            children: [
              Icon(
                offline ? Icons.sensors_off : Icons.sensors,
                size: 16,
                color: offline ? tcRed : tcGreen,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  _connectionLabel(connection, widget.serverStatusDetail),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              Text(
                _lastEventAge(connection.lastEventAt),
                style: TextStyle(
                  color: palette.muted,
                  fontSize: tcRightPanelSmallFontSize,
                ),
              ),
              const SizedBox(width: 6),
              _RightPanelIconButton(
                tooltip: probe.monitoringEnabled
                    ? 'Pause diagnostics monitoring'
                    : 'Start diagnostics monitoring',
                onPressed: probe.toggleMonitoring,
                icon: probe.monitoringEnabled
                    ? Icons.pause_circle_outline
                    : Icons.play_circle_outline,
              ),
              const SizedBox(width: 2),
              _RightPanelIconButton(
                tooltip: 'Clear diagnostics buffer',
                onPressed: probe.clearEvents,
                icon: Icons.delete_sweep_outlined,
              ),
            ],
          ),
        ),
        Expanded(
          child: CustomScrollView(
            slivers: [
              SliverPadding(
                padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                sliver: SliverList(
                  delegate: SliverChildListDelegate([
                    if (offline || lastError.isNotEmpty)
                      _VLLMMonitorNotice(
                        icon: Icons.error_outline,
                        color: tcRed,
                        text: lastError.isNotEmpty
                            ? lastError
                            : (widget.serverStatusDetail.isEmpty
                                ? 'Runtime offline'
                                : widget.serverStatusDetail),
                      ),
                    const _DiagnosticsSectionTitle(text: 'Session'),
                    _DiagnosticsKvBlock(entries: _sessionEntries(session)),
                    const SizedBox(height: 10),
                    const _DiagnosticsSectionTitle(text: 'Provider & tokens'),
                    if (context$ != null || speed != null || compaction != null)
                      _DiagnosticsProviderBlock(
                        context: context$,
                        speed: speed,
                        compaction: compaction,
                      )
                    else
                      _VLLMMonitorNotice(
                        icon: Icons.hourglass_empty,
                        color: palette.muted,
                        text:
                            'No provider metrics yet — run a turn to populate.',
                      ),
                    const SizedBox(height: 10),
                    _DiagnosticsSectionTitle(
                      text: probe.duplicateToolTraceCount > 0
                          ? 'Tool calls (${toolTraces.length}, ${probe.duplicateToolTraceCount} duplicate?)'
                          : 'Tool calls (${toolTraces.length})',
                    ),
                    _DiagnosticsToolTraceBlock(entries: toolTraces),
                    const SizedBox(height: 10),
                    _DiagnosticsSectionTitle(
                        text: 'Recent events (${events.length})'),
                  ]),
                ),
              ),
              if (events.isEmpty)
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                  sliver: SliverToBoxAdapter(
                    child: _VLLMMonitorNotice(
                      icon: Icons.bolt,
                      color: palette.muted,
                      text: 'Waiting for the first runtime event…',
                    ),
                  ),
                )
              else
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                  sliver: SliverList.builder(
                    itemCount: events.length,
                    itemBuilder: (context, index) => _DiagnosticsEventRow(
                      entry: events[events.length - 1 - index],
                    ),
                  ),
                ),
              SliverPadding(
                padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                sliver: SliverList(
                  delegate: SliverChildListDelegate([
                    const SizedBox(height: 10),
                    const _DiagnosticsSectionTitle(text: 'UI CPU & memory'),
                    _DiagnosticsResourceBlock(
                        snapshot: widget.resourceSnapshot),
                    const SizedBox(height: 10),
                    const _DiagnosticsSectionTitle(text: 'Render counters'),
                    _DiagnosticsCountersBlock(
                      counters: widget.performanceCounters,
                    ),
                  ]),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  String _connectionLabel(
    DiagnosticsConnectionSnapshot connection,
    String fallbackDetail,
  ) {
    if (connection.connectAttempts > 0 &&
        connection.connectAttempts < connection.maxConnectAttempts) {
      return 'Reconnecting ${connection.connectAttempts}/${connection.maxConnectAttempts}';
    }
    final detail =
        connection.detail.isNotEmpty ? connection.detail : fallbackDetail;
    if (detail.isEmpty) {
      return connection.online ? 'Runtime online' : 'Runtime offline';
    }
    return detail.replaceAll(RegExp(r'\s+'), ' ').trim();
  }

  String _lastEventAge(DateTime? lastEventAt) {
    final at = lastEventAt;
    if (at == null) {
      return '';
    }
    final delta = DateTime.now().difference(at);
    if (delta.inSeconds < 1) {
      return 'now';
    }
    if (delta.inMinutes < 1) {
      return '${delta.inSeconds}s ago';
    }
    if (delta.inHours < 1) {
      return '${delta.inMinutes}m ago';
    }
    return '${delta.inHours}h ago';
  }

  List<_DiagnosticsKvEntry> _sessionEntries(RuntimeSession? session) {
    if (session == null) {
      return const [];
    }
    final entries = <_DiagnosticsKvEntry>[
      if (session.sessionId.isNotEmpty)
        _DiagnosticsKvEntry(label: 'sessionId', value: session.sessionId),
      if (session.provider.isNotEmpty)
        _DiagnosticsKvEntry(label: 'provider', value: session.provider),
      if (session.model.isNotEmpty)
        _DiagnosticsKvEntry(label: 'model', value: session.model),
      if (session.sessionBackend.isNotEmpty)
        _DiagnosticsKvEntry(label: 'backend', value: session.sessionBackend),
      if (session.sessionUri.isNotEmpty)
        _DiagnosticsKvEntry(label: 'uri', value: session.sessionUri),
      if (session.permissionMode.isNotEmpty)
        _DiagnosticsKvEntry(label: 'permission', value: session.permissionMode),
      if (session.cwd.isNotEmpty)
        _DiagnosticsKvEntry(label: 'cwd', value: session.cwd),
      if (session.providerHealth.isNotEmpty)
        _DiagnosticsKvEntry(
          label: 'health',
          value: session.providerHealth,
          valueColor: _healthColor(session.providerHealth),
        ),
      if (session.providerError.isNotEmpty)
        _DiagnosticsKvEntry(
          label: 'error',
          value: session.providerError,
          valueColor: tcRed,
        ),
    ];
    return entries;
  }

  Color _healthColor(String health) {
    switch (health.trim().toLowerCase()) {
      case '':
      case 'ok':
      case 'healthy':
      case 'ready':
        return tcGreen;
      case 'error':
      case 'unhealthy':
      case 'failed':
        return tcRed;
      default:
        return context.tcPalette.muted;
    }
  }
}

@immutable
class _DiagnosticsKvEntry {
  const _DiagnosticsKvEntry({
    required this.label,
    required this.value,
    this.valueColor,
  });

  final String label;
  final String value;
  final Color? valueColor;
}

class _DiagnosticsSectionTitle extends StatelessWidget {
  const _DiagnosticsSectionTitle({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(top: 4, bottom: 6),
      child: Text(
        text,
        style: TextStyle(
          color: context.tcPalette.text,
          fontWeight: tcAppFontWeight,
          fontSize: tcRightPanelBaseFontSize,
        ),
      ),
    );
  }
}

class _DiagnosticsKvBlock extends StatelessWidget {
  const _DiagnosticsKvBlock({required this.entries});

  final List<_DiagnosticsKvEntry> entries;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    if (entries.isEmpty) {
      return _VLLMMonitorNotice(
        icon: Icons.info_outline,
        color: palette.muted,
        text: 'No session loaded yet.',
      );
    }
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: palette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (final entry in entries)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 2),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    entry.label,
                    style: TextStyle(
                      color: palette.muted,
                      fontSize: tcRightPanelSmallFontSize,
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: SelectableText(
                      entry.value,
                      style: TextStyle(
                        color: entry.valueColor ?? palette.text,
                        fontSize: tcRightPanelSmallFontSize,
                      ),
                    ),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

class _DiagnosticsProviderBlock extends StatelessWidget {
  const _DiagnosticsProviderBlock({
    required this.context,
    required this.speed,
    required this.compaction,
  });

  final RuntimeContext? context;
  final RuntimeTokenSpeed? speed;
  final RuntimeCompaction? compaction;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final ctx = this.context;
    final speed = this.speed;
    final compaction = this.compaction;
    final chips = <Widget>[];

    if (ctx != null) {
      final over = ctx.overLimit;
      chips.add(_DiagnosticsChip(
        label: 'context',
        value: ctx.max > 0 ? '${ctx.used}/${ctx.max}' : '${ctx.used}',
        color: over ? tcRed : palette.text,
      ));
      if (over) {
        chips.add(const _DiagnosticsChip(
          label: '',
          value: 'over limit',
          color: tcRed,
        ));
      }
    }
    if (speed != null) {
      if (speed.tokensPerSecond > 0) {
        chips.add(_DiagnosticsChip(
          label: 'tok/s',
          value: speed.tokensPerSecond.toStringAsFixed(1),
        ));
      }
      if (speed.timeToFirstTokenMs > 0) {
        chips.add(_DiagnosticsChip(
          label: 'ttft',
          value: '${speed.timeToFirstTokenMs}ms',
        ));
      }
      if (speed.promptProcessingMs > 0) {
        chips.add(_DiagnosticsChip(
          label: 'prompt',
          value: '${speed.promptProcessingMs}ms',
        ));
      }
      if (speed.outputTokens > 0) {
        chips.add(_DiagnosticsChip(
          label: 'out',
          value: '${speed.outputTokens}',
        ));
      }
    }
    if (compaction != null) {
      chips.add(_DiagnosticsChip(
        label: 'compaction',
        value:
            '${compaction.beforeTokens}→${compaction.afterTokens} (-${compaction.removedMessageCount} msgs)',
      ));
    }

    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: palette.line),
      ),
      child: Wrap(
        spacing: 10,
        runSpacing: 6,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: chips,
      ),
    );
  }
}

class _DiagnosticsChip extends StatelessWidget {
  const _DiagnosticsChip({
    required this.label,
    required this.value,
    this.color,
  });

  final String label;
  final String value;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return RichText(
      maxLines: 1,
      softWrap: false,
      overflow: TextOverflow.ellipsis,
      text: TextSpan(
        style: DefaultTextStyle.of(context).style.copyWith(
              fontSize: tcRightPanelSmallFontSize,
            ),
        children: [
          if (label.isNotEmpty) ...[
            TextSpan(
              text: '$label ',
              style: TextStyle(color: palette.muted),
            ),
          ],
          TextSpan(
            text: value,
            style: TextStyle(
              color: color ?? palette.text,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ],
      ),
    );
  }
}

class _DiagnosticsToolTraceBlock extends StatelessWidget {
  const _DiagnosticsToolTraceBlock({required this.entries});

  final List<DiagnosticsToolTraceEntry> entries;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    if (entries.isEmpty) {
      return _VLLMMonitorNotice(
        icon: Icons.construction_outlined,
        color: palette.muted,
        text: 'No tool-call trace yet. Run a tool turn to populate.',
      );
    }
    final visible = entries.reversed.take(16).toList();
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: palette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 10,
            runSpacing: 6,
            children: [
              _DiagnosticsChip(
                label: 'records',
                value: '${entries.length}',
              ),
              _DiagnosticsChip(
                label: 'duplicates',
                value:
                    '${entries.where((entry) => entry.duplicateSuspected).length}',
                color: entries.any((entry) => entry.duplicateSuspected)
                    ? tcRed
                    : tcGreen,
              ),
              _DiagnosticsChip(
                label: 'running',
                value: '${entries.where((entry) => entry.running).length}',
              ),
            ],
          ),
          const SizedBox(height: 8),
          for (final entry in visible) _DiagnosticsToolTraceRow(entry: entry),
        ],
      ),
    );
  }
}

class _DiagnosticsToolTraceRow extends StatelessWidget {
  const _DiagnosticsToolTraceRow({required this.entry});

  final DiagnosticsToolTraceEntry entry;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final time = entry.timestamp.toLocal();
    final timeLabel =
        '${time.hour.toString().padLeft(2, '0')}:${time.minute.toString().padLeft(2, '0')}:'
        '${time.second.toString().padLeft(2, '0')}.${(time.millisecond ~/ 100)}';
    final statusColor = entry.duplicateSuspected
        ? tcRed
        : entry.running
            ? const Color(0xffe0a84b)
            : tcGreen;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            entry.duplicateSuspected
                ? Icons.warning_amber_outlined
                : entry.running
                    ? Icons.play_circle_outline
                    : Icons.check_circle_outline,
            size: 13,
            color: statusColor,
          ),
          const SizedBox(width: 6),
          Text(
            timeLabel,
            style: TextStyle(
              color: palette.muted,
              fontSize: 10,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
          const SizedBox(width: 6),
          Container(
            constraints: const BoxConstraints(maxWidth: 98),
            child: Text(
              entry.phase,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: palette.text,
                fontSize: 10,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 6),
          Expanded(
            child: SelectableText(
              entry.summary,
              maxLines: 3,
              style: TextStyle(
                color: entry.duplicateSuspected ? tcRed : palette.muted,
                fontSize: 10,
                height: 1.25,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _DiagnosticsEventRow extends StatelessWidget {
  const _DiagnosticsEventRow({required this.entry});

  final DiagnosticsEventEntry entry;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final typeColor = _typeColor(entry.type, palette);
    final time = entry.timestamp.toLocal();
    final timeLabel =
        '${time.hour.toString().padLeft(2, '0')}:${time.minute.toString().padLeft(2, '0')}:'
        '${time.second.toString().padLeft(2, '0')}.${(time.millisecond ~/ 100)}';
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            timeLabel,
            style: TextStyle(
              color: palette.muted,
              fontSize: 10,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
          const SizedBox(width: 6),
          if (entry.seq > 0) ...[
            Text(
              '#${entry.seq}',
              style: TextStyle(
                color: palette.muted,
                fontSize: 10,
                fontFeatures: const [FontFeature.tabularFigures()],
              ),
            ),
            const SizedBox(width: 6),
          ],
          Container(
            constraints: const BoxConstraints(maxWidth: 70),
            child: Text(
              entry.type.isEmpty ? 'event' : entry.type,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: typeColor,
                fontSize: 10,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 6),
          Expanded(
            child: SelectableText(
              entry.preview,
              maxLines: 2,
              style: TextStyle(
                color: palette.muted,
                fontSize: 10,
                height: 1.25,
              ),
            ),
          ),
        ],
      ),
    );
  }

  Color _typeColor(String type, TasteCodePalette palette) {
    switch (type) {
      case 'error':
        return tcRed;
      case 'done':
        return tcGreen;
      case 'tool':
      case 'workforce':
        return const Color(0xff6ab0ff);
      case 'ask':
        return const Color(0xffe0a84b);
      case 'reasoning':
        return const Color(0xffb488e0);
      case 'text':
        return palette.muted;
      default:
        return palette.text;
    }
  }
}

class _DiagnosticsResourceBlock extends StatelessWidget {
  const _DiagnosticsResourceBlock({required this.snapshot});

  final TasteCodeUiResourceSnapshot? snapshot;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final data = snapshot;
    if (data == null) {
      return _VLLMMonitorNotice(
        icon: Icons.monitor_heart_outlined,
        color: palette.muted,
        text: 'Waiting for the first UI resource heartbeat. Samples are '
            'logged every 10 seconds as [ui_resource_diag].',
      );
    }
    final memory =
        data.memoryRssBytes == null ? 'n/a' : '${data.memoryRssMiB} MiB';
    final last = data.timestamp.toLocal();
    final timeLabel = '${last.hour.toString().padLeft(2, '0')}:'
        '${last.minute.toString().padLeft(2, '0')}:'
        '${last.second.toString().padLeft(2, '0')}';
    final cpuPressureLabel = data.cpuPressureHigh ? 'high' : 'normal';
    final activeTimersLabel = data.activeTimers.isEmpty
        ? 'none'
        : data.activeTimers.take(6).join(', ');
    final rows = <MapEntry<String, String>>[
      MapEntry('last sample', '$timeLabel (${data.reason})'),
      MapEntry('cpu pressure', cpuPressureLabel),
      MapEntry('memory RSS', memory),
      MapEntry('fps', data.fps.toStringAsFixed(1)),
      MapEntry('slow >16ms',
          '${data.slowFrames16ms}/${data.frames} (${(data.slowFrame16Rate * 100).toStringAsFixed(1)}%)'),
      MapEntry('slow >33ms',
          '${data.slowFrames33ms}/${data.frames} (${(data.slowFrame33Rate * 100).toStringAsFixed(1)}%)'),
      MapEntry('worst frame', '${data.worstFrameMs} ms'),
      MapEntry('worst build/raster',
          '${data.worstBuildMs}/${data.worstRasterMs} ms'),
      MapEntry('build deltas',
          'home ${data.homeBuildsDelta}, conv ${data.conversationBuildsDelta}, msg ${data.messageBuildsDelta}'),
      MapEntry('stream/revision deltas',
          'flush ${data.streamFlushesDelta}, activeTurn ${data.activeTurnRevisionsDelta}'),
      MapEntry('buffers/chats',
          'pending ${data.pendingAssistantBuffers}, hydrating ${data.hydratingChats}, chats ${data.chats}'),
      MapEntry('timers', activeTimersLabel),
    ];
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: data.cpuPressureHigh ? tcRed : palette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (final row in rows)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 2),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SizedBox(
                    width: 92,
                    child: Text(
                      row.key,
                      style: TextStyle(
                        color: palette.muted,
                        fontSize: 10,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                  Expanded(
                    child: SelectableText(
                      row.value,
                      maxLines: 3,
                      style: TextStyle(
                        color: row.key == 'cpu pressure' && data.cpuPressureHigh
                            ? tcRed
                            : palette.text,
                        fontSize: 10,
                        height: 1.25,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

class _DiagnosticsCountersBlock extends StatelessWidget {
  const _DiagnosticsCountersBlock({required this.counters});

  final ChatPerformanceCounters? counters;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final data = counters;
    if (data == null) {
      return _VLLMMonitorNotice(
        icon: Icons.info_outline,
        color: palette.muted,
        text: 'Performance counters are disabled. Set the TASTECODE_CHAT_PERF '
            'Dart-define and run in debug/profile to collect them.',
      );
    }
    final pairs = <MapEntry<String, int>>[
      MapEntry('home', data.homeBuilds),
      MapEntry('conv', data.conversationSurfaceBuilds),
      MapEntry('msg', data.messageBuilds),
      MapEntry('revisions', data.activeConversationRevisions),
      MapEntry('flushes', data.streamTextFlushes),
      MapEntry('scrolls', data.scrollToBottomRequests),
      MapEntry('skipped', data.skippedScrollToBottomRequests),
      MapEntry('active', data.activeChatEvents),
      MapEntry('inactive', data.inactiveChatEvents),
      MapEntry('summaries', data.summaryRevisions),
      MapEntry('evictions', data.detailEvictions),
      MapEntry('policy', data.policyDecisions),
      MapEntry('hydration+',
          data.hydrationBufferedEvents + data.hydrationReplayedEvents),
      MapEntry('hydration-', data.hydrationSkippedEvents),
    ];
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: palette.line),
      ),
      child: Wrap(
        spacing: 8,
        runSpacing: 6,
        children: [
          for (final pair in pairs)
            _SummaryPill(
                label: pair.key, value: '${pair.value}', color: palette.text),
        ],
      ),
    );
  }
}
