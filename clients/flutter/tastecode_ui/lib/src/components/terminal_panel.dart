// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../tastecode_ui.dart';

class _TerminalPanel extends StatelessWidget {
  const _TerminalPanel({
    required this.terminals,
    required this.activeTerminalId,
    required this.onSelectTerminal,
    required this.onCreateTerminal,
    required this.onCloseTerminal,
    required this.onClear,
    required this.onResizeHeight,
    this.readOnly = false,
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final ValueChanged<String> onSelectTerminal;
  final VoidCallback onCreateTerminal;
  final ValueChanged<String> onCloseTerminal;
  final VoidCallback onClear;
  final ValueChanged<double> onResizeHeight;
  final bool readOnly;

  EmbeddedTerminalSession? get activeTerminal {
    for (final terminal in terminals) {
      if (terminal.id == activeTerminalId) {
        return terminal;
      }
    }
    return terminals.isEmpty ? null : terminals.first;
  }

  @override
  Widget build(BuildContext context) {
    final terminal = activeTerminal;
    final cwd = terminal?.cwd ?? '';
    return DecoratedBox(
      decoration: const BoxDecoration(
        color: tcSurface,
        border: Border(top: BorderSide(color: tcLine)),
      ),
      child: Column(
        children: [
          if (!readOnly) _TerminalResizeHandle(onDragDelta: onResizeHeight),
          _TerminalTopBar(
            terminals: terminals,
            activeTerminalId: terminal?.id,
            cwd: cwd,
            onSelectTerminal: onSelectTerminal,
            onCreateTerminal: onCreateTerminal,
            onCloseTerminal: onCloseTerminal,
            onClear: onClear,
            readOnly: readOnly,
          ),
          const Divider(height: 1, color: tcLine),
          Expanded(
            child: _TerminalSplitView(
              terminals: terminals,
              activeTerminalId: terminal?.id,
              onSelectTerminal: onSelectTerminal,
            ),
          ),
        ],
      ),
    );
  }
}

class _TerminalResizeHandle extends StatelessWidget {
  const _TerminalResizeHandle({required this.onDragDelta});

  final ValueChanged<double> onDragDelta;

  @override
  Widget build(BuildContext context) {
    return MouseRegion(
      cursor: SystemMouseCursors.resizeUpDown,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onVerticalDragUpdate: (details) => onDragDelta(details.delta.dy),
        child: SizedBox(
          height: 8,
          child: Center(
            child: Container(
              width: 46,
              height: 3,
              decoration: BoxDecoration(
                color: const Color(0x55ffffff),
                borderRadius: BorderRadius.circular(999),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _TerminalSplitView extends StatelessWidget {
  const _TerminalSplitView({
    required this.terminals,
    required this.activeTerminalId,
    required this.onSelectTerminal,
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final ValueChanged<String> onSelectTerminal;

  @override
  Widget build(BuildContext context) {
    if (terminals.isEmpty) {
      return const Center(
        child: Text('No terminal active.',
            style: TextStyle(color: Color(0xffa8b0c0))),
      );
    }
    if (terminals.length == 1) {
      return _TerminalPane(
        terminal: terminals.first,
        active: true,
        onTap: () => onSelectTerminal(terminals.first.id),
      );
    }
    if (terminals.length == 2) {
      return Row(
        children: [
          Expanded(
            child: _TerminalPane(
              terminal: terminals[0],
              active: terminals[0].id == activeTerminalId,
              onTap: () => onSelectTerminal(terminals[0].id),
            ),
          ),
          const _TerminalSplitDivider(axis: Axis.vertical),
          Expanded(
            child: _TerminalPane(
              terminal: terminals[1],
              active: terminals[1].id == activeTerminalId,
              onTap: () => onSelectTerminal(terminals[1].id),
            ),
          ),
        ],
      );
    }
    final active = terminals.firstWhere(
      (item) => item.id == activeTerminalId,
      orElse: () => terminals.first,
    );
    final secondary =
        terminals.where((item) => item.id != active.id).toList(growable: false);
    return Row(
      children: [
        Expanded(
          flex: 3,
          child: _TerminalPane(
            terminal: active,
            active: true,
            onTap: () => onSelectTerminal(active.id),
          ),
        ),
        const _TerminalSplitDivider(axis: Axis.vertical),
        Expanded(
          flex: 2,
          child: Column(
            children: [
              for (var index = 0; index < secondary.length; index++) ...[
                Expanded(
                  child: _TerminalPane(
                    terminal: secondary[index],
                    active: false,
                    compact: true,
                    onTap: () => onSelectTerminal(secondary[index].id),
                  ),
                ),
                if (index != secondary.length - 1)
                  const _TerminalSplitDivider(axis: Axis.horizontal),
              ],
            ],
          ),
        ),
      ],
    );
  }
}

class _TerminalSplitDivider extends StatelessWidget {
  const _TerminalSplitDivider({required this.axis});

  final Axis axis;

  @override
  Widget build(BuildContext context) {
    if (axis == Axis.vertical) {
      return const VerticalDivider(
        width: 1,
        thickness: 1,
        color: tcLine,
      );
    }
    return const Divider(
      height: 1,
      thickness: 1,
      color: tcLine,
    );
  }
}

class _TerminalPane extends StatelessWidget {
  const _TerminalPane({
    required this.terminal,
    required this.active,
    required this.onTap,
    this.compact = false,
  });

  final EmbeddedTerminalSession terminal;
  final bool active;
  final bool compact;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.translucent,
      onTap: onTap,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color:
              tcTerminalPaneBackground.withValues(alpha: active ? 0.95 : 0.82),
          border: Border.all(
            color: active ? const Color(0x5578e4c4) : tcLine,
          ),
        ),
        child: ClipRect(
          child: Column(
            children: [
              _TerminalPaneHeader(terminal: terminal, active: active),
              Expanded(
                child: TerminalView(
                  terminal.terminal,
                  controller: terminal.controller,
                  autofocus: active,
                  backgroundOpacity: active ? 0.9 : 0.82,
                  theme: tasteCodeTerminalTheme,
                  textStyle: TerminalStyle(
                    fontSize: compact ? 12 : 13,
                    height: 1.22,
                    fontFamily: 'Menlo',
                    fontFamilyFallback: const [
                      'Monaco',
                      'SF Mono',
                      'Courier New',
                      'monospace',
                    ],
                  ),
                  padding: EdgeInsets.symmetric(
                    horizontal: compact ? 9 : 12,
                    vertical: compact ? 7 : 10,
                  ),
                  deleteDetection: isMobileLayout(context),
                  onSecondaryTapDown: (details, offset) async {
                    final selection = terminal.controller.selection;
                    if (selection != null) {
                      final text = terminal.terminal.buffer.getText(selection);
                      terminal.controller.clearSelection();
                      await Clipboard.setData(ClipboardData(text: text));
                      return;
                    }
                    final data = await Clipboard.getData('text/plain');
                    final text = data?.text;
                    if (text != null && text.isNotEmpty) {
                      terminal.terminal.paste(text);
                    }
                  },
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _TerminalPaneHeader extends StatelessWidget {
  const _TerminalPaneHeader({
    required this.terminal,
    required this.active,
  });

  final EmbeddedTerminalSession terminal;
  final bool active;

  @override
  Widget build(BuildContext context) {
    final title = terminal.title.trim().isNotEmpty
        ? terminal.title.trim()
        : terminal.name;
    return Container(
      height: 28,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      color: const Color(0x361f2430),
      child: Row(
        children: [
          Icon(
            terminal.running ? Icons.circle : Icons.circle_outlined,
            size: 9,
            color: active ? tcTerminalAccent : tcMuted,
          ),
          const SizedBox(width: 7),
          Expanded(
            child: Text(
              title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: active ? tcTerminalText : tcMuted,
                fontSize: 11,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _TerminalTopBar extends StatelessWidget {
  const _TerminalTopBar({
    required this.terminals,
    required this.activeTerminalId,
    required this.cwd,
    required this.onSelectTerminal,
    required this.onCreateTerminal,
    required this.onCloseTerminal,
    required this.onClear,
    required this.readOnly,
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final String cwd;
  final ValueChanged<String> onSelectTerminal;
  final VoidCallback onCreateTerminal;
  final ValueChanged<String> onCloseTerminal;
  final VoidCallback onClear;
  final bool readOnly;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 30,
      child: Row(
        children: [
          const SizedBox(width: 10),
          const Text(
            'Terminal',
            style: TextStyle(
              color: tcTerminalText,
              fontSize: 11,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                children: [
                  for (final item in terminals)
                    _TerminalTab(
                      terminal: item,
                      selected: item.id == activeTerminalId,
                      onTap: () => onSelectTerminal(item.id),
                      onClose: readOnly ? null : () => onCloseTerminal(item.id),
                    ),
                ],
              ),
            ),
          ),
          if (cwd.trim().isNotEmpty)
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 220),
              child: Text(
                cwd,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: tcMuted, fontSize: 11),
              ),
            ),
          const SizedBox(width: 6),
          if (readOnly)
            const Padding(
              padding: EdgeInsets.symmetric(horizontal: 8),
              child: Text(
                'Read-only output',
                style: TextStyle(color: tcMuted, fontSize: 11),
              ),
            )
          else ...[
            _TerminalToolbarButton(
              tooltip: 'Split terminal',
              icon: Icons.call_split,
              onPressed: onCreateTerminal,
            ),
            _TerminalToolbarButton(
              tooltip: 'Clear scrollback',
              icon: Icons.delete_sweep_outlined,
              onPressed: onClear,
            ),
          ],
          const SizedBox(width: 8),
        ],
      ),
    );
  }
}

class _TerminalTab extends StatelessWidget {
  const _TerminalTab({
    required this.terminal,
    required this.selected,
    required this.onTap,
    required this.onClose,
  });

  final EmbeddedTerminalSession terminal;
  final bool selected;
  final VoidCallback onTap;
  final VoidCallback? onClose;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      child: Container(
        height: 24,
        margin: const EdgeInsets.only(right: 5),
        padding: const EdgeInsets.symmetric(horizontal: 8),
        decoration: BoxDecoration(
          color: selected ? const Color(0x22ffffff) : const Color(0x0dffffff),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected ? const Color(0x55ffffff) : Colors.transparent,
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              terminal.running ? Icons.circle : Icons.circle_outlined,
              size: 9,
              color: selected ? tcTerminalAccent : tcMuted,
            ),
            const SizedBox(width: 6),
            Text(
              terminal.name,
              style: TextStyle(
                color: selected ? tcTerminalText : tcMuted,
                fontSize: 11,
                fontWeight: selected ? tcAppFontWeight : tcAppFontWeight,
              ),
            ),
            if (onClose != null) ...[
              const SizedBox(width: 4),
              Tooltip(
                message: 'Close terminal',
                child: InkResponse(
                  onTap: onClose,
                  radius: 9,
                  child: Icon(
                    Icons.close,
                    size: 12,
                    color: selected
                        ? tcTerminalText.withValues(alpha: 0.72)
                        : tcMuted.withValues(alpha: 0.72),
                  ),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _TerminalToolbarButton extends StatelessWidget {
  const _TerminalToolbarButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: InkResponse(
        onTap: onPressed,
        radius: 16,
        borderRadius: BorderRadius.circular(7),
        child: SizedBox(
          width: 26,
          height: 26,
          child: Icon(
            icon,
            size: 15,
            color: tcTerminalText.withValues(alpha: 0.68),
          ),
        ),
      ),
    );
  }
}

class _DeveloperLogsPanel extends StatefulWidget {
  const _DeveloperLogsPanel({
    required this.logs,
    required this.sources,
    required this.scope,
    required this.error,
    required this.loading,
    required this.onRefresh,
    required this.onClose,
  });

  final List<RuntimeLogEntry> logs;
  final List<RuntimeLogSource> sources;
  final RuntimeLogScope scope;
  final String error;
  final bool loading;
  final Future<void> Function() onRefresh;
  final VoidCallback onClose;

  @override
  State<_DeveloperLogsPanel> createState() => _DeveloperLogsPanelState();
}

class _DeveloperLogsPanelState extends State<_DeveloperLogsPanel> {
  final Set<String> _levelFilters = <String>{};

  void _toggleLevelFilter(String level) {
    setState(() {
      if (!_levelFilters.add(level)) {
        _levelFilters.remove(level);
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final visibleLogs = widget.logs
        .where((entry) => developerLogMatchesLevelFilter(entry, _levelFilters))
        .toList(growable: false);
    return Material(
      color: Colors.transparent,
      elevation: 28,
      borderRadius: BorderRadius.circular(8),
      child: Container(
        decoration: BoxDecoration(
          color: tcTerminalBackground,
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: tcLine),
          boxShadow: const [
            BoxShadow(
              color: Color(0x66000000),
              blurRadius: 28,
              offset: Offset(0, 12),
            ),
          ],
        ),
        child: Column(
          children: [
            _DeveloperLogsTopBar(
              loading: widget.loading,
              sourceCount:
                  widget.sources.where((source) => source.exists).length,
              visibleLogCount: visibleLogs.length,
              totalLogCount: widget.logs.length,
              scope: widget.scope,
              selectedLevels: _levelFilters,
              onToggleLevel: _toggleLevelFilter,
              onCopyAll: visibleLogs.isEmpty
                  ? null
                  : () => copyDeveloperLogs(context, visibleLogs),
              onRefresh: widget.onRefresh,
              onClose: widget.onClose,
            ),
            const Divider(height: 1, color: tcLine),
            if (widget.error.trim().isNotEmpty)
              Padding(
                padding: const EdgeInsets.fromLTRB(14, 8, 14, 0),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Text(
                    widget.error,
                    style: const TextStyle(color: tcRed, fontSize: 12),
                  ),
                ),
              ),
            Expanded(
              child: widget.logs.isEmpty
                  ? _DeveloperLogsEmptyState(
                      sources: widget.sources,
                      error: widget.error,
                    )
                  : visibleLogs.isEmpty
                      ? const _DeveloperLogsFilteredEmptyState()
                      : ListView.builder(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 14, vertical: 10),
                          itemCount: visibleLogs.length,
                          itemBuilder: (context, index) {
                            return _DeveloperLogLineView(
                              entry: visibleLogs[index],
                              onCopy: () => copyDeveloperLogEntry(
                                  context, visibleLogs[index]),
                            );
                          },
                        ),
            ),
          ],
        ),
      ),
    );
  }
}

class _DeveloperLogsTopBar extends StatelessWidget {
  const _DeveloperLogsTopBar({
    required this.loading,
    required this.sourceCount,
    required this.visibleLogCount,
    required this.totalLogCount,
    required this.scope,
    required this.selectedLevels,
    required this.onToggleLevel,
    required this.onCopyAll,
    required this.onRefresh,
    required this.onClose,
  });

  final bool loading;
  final int sourceCount;
  final int visibleLogCount;
  final int totalLogCount;
  final RuntimeLogScope scope;
  final Set<String> selectedLevels;
  final ValueChanged<String> onToggleLevel;
  final VoidCallback? onCopyAll;
  final Future<void> Function() onRefresh;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 74,
      color: const Color(0xff151923),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Row(
            children: [
              const SizedBox(width: 10),
              const Icon(Icons.bug_report_outlined, size: 17, color: tcYellow),
              const SizedBox(width: 8),
              const Text(
                'Developer logs',
                style: TextStyle(
                  color: tcText,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
              const SizedBox(width: 10),
              Text(
                developerLogScopeLabel(
                    scope, sourceCount, visibleLogCount, totalLogCount),
                style: const TextStyle(color: tcMuted, fontSize: 11),
              ),
              const Spacer(),
              if (loading)
                const SizedBox(
                  width: 13,
                  height: 13,
                  child: CircularProgressIndicator(strokeWidth: 2),
                ),
              if (onCopyAll != null)
                _TerminalToolbarButton(
                  tooltip: 'Copy visible logs',
                  icon: Icons.copy_all_outlined,
                  onPressed: onCopyAll!,
                ),
              _TerminalToolbarButton(
                tooltip: 'Refresh logs',
                icon: Icons.refresh,
                onPressed: () => unawaited(onRefresh()),
              ),
              _TerminalToolbarButton(
                tooltip: 'Close developer logs',
                icon: Icons.close,
                onPressed: onClose,
              ),
              const SizedBox(width: 6),
            ],
          ),
          SizedBox(
            height: 28,
            child: ListView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 10),
              children: [
                _DeveloperLogFilterButton(
                  label: 'Error',
                  level: 'error',
                  selected: selectedLevels.contains('error'),
                  onToggle: onToggleLevel,
                ),
                const SizedBox(width: 6),
                _DeveloperLogFilterButton(
                  label: 'Info',
                  level: 'info',
                  selected: selectedLevels.contains('info'),
                  onToggle: onToggleLevel,
                ),
                const SizedBox(width: 6),
                _DeveloperLogFilterButton(
                  label: 'Warning',
                  level: 'warning',
                  selected: selectedLevels.contains('warning'),
                  onToggle: onToggleLevel,
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _DeveloperLogFilterButton extends StatelessWidget {
  const _DeveloperLogFilterButton({
    required this.label,
    required this.level,
    required this.selected,
    required this.onToggle,
  });

  final String label;
  final String level;
  final bool selected;
  final ValueChanged<String> onToggle;

  @override
  Widget build(BuildContext context) {
    return FilterChip(
      label: Text(label),
      selected: selected,
      visualDensity: VisualDensity.compact,
      materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
      showCheckmark: false,
      backgroundColor: tcTerminalBackground,
      selectedColor: tcSoftBlue,
      side: BorderSide(color: selected ? tcBlue : tcLine),
      labelStyle: TextStyle(
        color: selected ? tcBlue : tcMuted,
        fontSize: 11,
      ),
      onSelected: (_) => onToggle(level),
    );
  }
}

class _DeveloperLogsFilteredEmptyState extends StatelessWidget {
  const _DeveloperLogsFilteredEmptyState();

  @override
  Widget build(BuildContext context) {
    return const Center(
      child: Text(
        'No logs match the selected levels.',
        style: TextStyle(color: tcMuted, fontSize: 13),
      ),
    );
  }
}

class _DeveloperLogsEmptyState extends StatelessWidget {
  const _DeveloperLogsEmptyState({
    required this.sources,
    required this.error,
  });

  final List<RuntimeLogSource> sources;
  final String error;

  @override
  Widget build(BuildContext context) {
    final existing = sources.where((source) => source.exists).toList();
    final unavailable = isDeveloperLogsEndpointUnavailable(error);
    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
        Text(
          unavailable
              ? 'Developer logs are not available in the running TasteCode backend.'
              : existing.isEmpty
                  ? 'No TasteCode log files found yet.'
                  : 'No log lines found in active sources.',
          style: const TextStyle(color: tcMuted, fontSize: 13),
        ),
        if (unavailable) ...[
          const SizedBox(height: 8),
          const Text(
            'Restart the TasteCode runtime to use the live logs endpoint.',
            style: TextStyle(color: tcMuted, fontSize: 12),
          ),
        ],
        const SizedBox(height: 10),
        for (final source in sources)
          Padding(
            padding: const EdgeInsets.only(bottom: 5),
            child: SelectableText(
              formatDeveloperLogSource(source),
              style: TextStyle(
                color: source.exists ? tcTerminalText : tcMuted,
                fontSize: 11,
                fontFamily: 'monospace',
              ),
            ),
          ),
      ],
    );
  }
}

class _DeveloperLogLineView extends StatelessWidget {
  const _DeveloperLogLineView({
    required this.entry,
    required this.onCopy,
  });

  final RuntimeLogEntry entry;
  final VoidCallback onCopy;

  @override
  Widget build(BuildContext context) {
    final levelColor = logLevelColor(entry.level);
    final issue = developerLogIssueSummary(entry);
    final contextLine = developerLogContextSummary(entry);
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: const Color(0xff111620),
        border: Border.all(color: tcLine),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: 8,
                  runSpacing: 4,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(
                      entry.timestamp.isEmpty
                          ? 'time unavailable'
                          : compactLogTimestamp(entry.timestamp),
                      style: const TextStyle(
                        color: tcMuted,
                        fontSize: 11,
                        fontFamily: 'monospace',
                      ),
                    ),
                    Text(
                      entry.level.isEmpty ? entry.kind : entry.level,
                      style: TextStyle(
                        color: levelColor,
                        fontSize: 11,
                        fontFamily: 'monospace',
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    Text(
                      formatDeveloperLogKind(entry.kind),
                      style: const TextStyle(
                        color: tcMuted,
                        fontSize: 11,
                        fontFamily: 'monospace',
                      ),
                    ),
                  ],
                ),
                if (issue.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  SelectableText(
                    issue,
                    style: const TextStyle(
                      color: tcTerminalText,
                      fontSize: 13,
                      height: 1.35,
                    ),
                  ),
                ],
                if (contextLine.trim().isNotEmpty) ...[
                  const SizedBox(height: 5),
                  SelectableText(
                    contextLine,
                    style: const TextStyle(
                      color: tcMuted,
                      fontSize: 11,
                      height: 1.35,
                    ),
                  ),
                ],
                if (entry.line.trim().isNotEmpty) ...[
                  const SizedBox(height: 6),
                  Theme(
                    data: Theme.of(context).copyWith(
                      dividerColor: Colors.transparent,
                    ),
                    child: ExpansionTile(
                      tilePadding: EdgeInsets.zero,
                      childrenPadding: EdgeInsets.zero,
                      visualDensity: VisualDensity.compact,
                      dense: true,
                      title: const Text(
                        'Raw log line',
                        style: TextStyle(color: tcMuted, fontSize: 11),
                      ),
                      children: [
                        Align(
                          alignment: Alignment.centerLeft,
                          child: SelectableText(
                            entry.line,
                            style: const TextStyle(
                              color: Color(0xffc7ccd8),
                              fontSize: 11,
                              height: 1.35,
                              fontFamily: 'monospace',
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(width: 6),
          Tooltip(
            message: 'Copy log line',
            child: IconButton(
              visualDensity: VisualDensity.compact,
              padding: EdgeInsets.zero,
              constraints: const BoxConstraints.tightFor(width: 28, height: 28),
              onPressed: onCopy,
              icon: const Icon(Icons.copy, size: 14, color: tcMuted),
            ),
          ),
        ],
      ),
    );
  }
}
