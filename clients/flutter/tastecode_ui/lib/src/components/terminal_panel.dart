// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../../main.dart';

class _TerminalPanel extends StatelessWidget {
  const _TerminalPanel({
    required this.terminals,
    required this.activeTerminalId,
    required this.onSelectTerminal,
    required this.onCreateTerminal,
    required this.onCloseTerminal,
    required this.onClear,
    required this.onResizeHeight,
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final ValueChanged<String> onSelectTerminal;
  final VoidCallback onCreateTerminal;
  final ValueChanged<String> onCloseTerminal;
  final VoidCallback onClear;
  final ValueChanged<double> onResizeHeight;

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
        color: _surface,
        border: Border(top: BorderSide(color: _line)),
      ),
      child: Column(
        children: [
          _TerminalResizeHandle(onDragDelta: onResizeHeight),
          _TerminalTopBar(
            terminals: terminals,
            activeTerminalId: terminal?.id,
            cwd: cwd,
            onSelectTerminal: onSelectTerminal,
            onCreateTerminal: onCreateTerminal,
            onCloseTerminal: onCloseTerminal,
            onClear: onClear,
          ),
          const Divider(height: 1, color: _line),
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
        color: _line,
      );
    }
    return const Divider(
      height: 1,
      thickness: 1,
      color: _line,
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
              _terminalPaneBackground.withValues(alpha: active ? 0.95 : 0.82),
          border: Border.all(
            color: active ? const Color(0x5578e4c4) : _line,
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
                  theme: _tasteCodeTerminalTheme,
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
                  deleteDetection: _isMobileLayout(context),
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
            color: active ? _terminalAccent : _muted,
          ),
          const SizedBox(width: 7),
          Expanded(
            child: Text(
              title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: active ? _terminalText : _muted,
                fontSize: 11,
                fontWeight: FontWeight.w400,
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
  });

  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final String cwd;
  final ValueChanged<String> onSelectTerminal;
  final VoidCallback onCreateTerminal;
  final ValueChanged<String> onCloseTerminal;
  final VoidCallback onClear;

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
              color: _terminalText,
              fontSize: 11,
              fontWeight: FontWeight.w400,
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
                      onClose: () => onCloseTerminal(item.id),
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
                style: const TextStyle(color: _muted, fontSize: 11),
              ),
            ),
          const SizedBox(width: 6),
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
  final VoidCallback onClose;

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
              color: selected ? _terminalAccent : _muted,
            ),
            const SizedBox(width: 6),
            Text(
              terminal.name,
              style: TextStyle(
                color: selected ? _terminalText : _muted,
                fontSize: 11,
                fontWeight: selected ? FontWeight.w400 : FontWeight.w400,
              ),
            ),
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
                      ? _terminalText.withValues(alpha: 0.72)
                      : _muted.withValues(alpha: 0.72),
                ),
              ),
            ),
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
            color: _terminalText.withValues(alpha: 0.68),
          ),
        ),
      ),
    );
  }
}

class _DeveloperLogsPanel extends StatelessWidget {
  const _DeveloperLogsPanel({
    required this.logs,
    required this.sources,
    required this.error,
    required this.loading,
    required this.onRefresh,
    required this.onClose,
  });

  final List<RuntimeLogEntry> logs;
  final List<RuntimeLogSource> sources;
  final String error;
  final bool loading;
  final Future<void> Function() onRefresh;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      elevation: 28,
      borderRadius: BorderRadius.circular(8),
      child: Container(
        decoration: BoxDecoration(
          color: _terminalBackground,
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: _line),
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
              loading: loading,
              sourceCount: sources.where((source) => source.exists).length,
              logCount: logs.length,
              onCopyAll:
                  logs.isEmpty ? null : () => copyDeveloperLogs(context, logs),
              onRefresh: onRefresh,
              onClose: onClose,
            ),
            const Divider(height: 1, color: _line),
            if (error.trim().isNotEmpty)
              Padding(
                padding: const EdgeInsets.fromLTRB(14, 8, 14, 0),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Text(
                    error,
                    style: const TextStyle(color: _red, fontSize: 12),
                  ),
                ),
              ),
            Expanded(
              child: logs.isEmpty
                  ? _DeveloperLogsEmptyState(sources: sources, error: error)
                  : ListView.builder(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 14, vertical: 10),
                      itemCount: logs.length,
                      itemBuilder: (context, index) {
                        return _DeveloperLogLineView(
                          entry: logs[index],
                          onCopy: () =>
                              copyDeveloperLogEntry(context, logs[index]),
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
    required this.logCount,
    required this.onCopyAll,
    required this.onRefresh,
    required this.onClose,
  });

  final bool loading;
  final int sourceCount;
  final int logCount;
  final VoidCallback? onCopyAll;
  final Future<void> Function() onRefresh;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 42,
      color: const Color(0xff151923),
      child: Row(
        children: [
          const SizedBox(width: 10),
          const Icon(Icons.bug_report_outlined, size: 17, color: _yellow),
          const SizedBox(width: 8),
          const Text(
            'Developer logs',
            style: TextStyle(
              color: _text,
              fontSize: 13,
              fontWeight: FontWeight.w400,
            ),
          ),
          const SizedBox(width: 10),
          Text(
            '$sourceCount sources · $logCount lines',
            style: const TextStyle(color: _muted, fontSize: 11),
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
          style: const TextStyle(color: _muted, fontSize: 13),
        ),
        if (unavailable) ...[
          const SizedBox(height: 8),
          const Text(
            'Restart the TasteCode runtime to use the live logs endpoint.',
            style: TextStyle(color: _muted, fontSize: 12),
          ),
        ],
        const SizedBox(height: 10),
        for (final source in sources)
          Padding(
            padding: const EdgeInsets.only(bottom: 5),
            child: SelectableText(
              formatDeveloperLogSource(source),
              style: TextStyle(
                color: source.exists ? _terminalText : _muted,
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
    return Container(
      padding: const EdgeInsets.only(bottom: 12),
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
                          ? 'no timestamp'
                          : entry.timestamp,
                      style: const TextStyle(
                        color: _muted,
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
                        fontWeight: FontWeight.w400,
                      ),
                    ),
                    Text(
                      entry.kind,
                      style: const TextStyle(
                        color: _muted,
                        fontSize: 11,
                        fontFamily: 'monospace',
                      ),
                    ),
                    Text(
                      entry.source,
                      style: const TextStyle(
                        color: _muted,
                        fontSize: 11,
                        fontFamily: 'monospace',
                      ),
                    ),
                  ],
                ),
                if (entry.message.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  SelectableText(
                    entry.message,
                    style: const TextStyle(
                      color: _terminalText,
                      fontSize: 12,
                      height: 1.35,
                      fontFamily: 'monospace',
                    ),
                  ),
                ],
                if (entry.line.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  SelectableText(
                    entry.line,
                    style: const TextStyle(
                      color: Color(0xffc7ccd8),
                      fontSize: 11,
                      height: 1.35,
                      fontFamily: 'monospace',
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
              icon: const Icon(Icons.copy, size: 14, color: _muted),
            ),
          ),
        ],
      ),
    );
  }
}
