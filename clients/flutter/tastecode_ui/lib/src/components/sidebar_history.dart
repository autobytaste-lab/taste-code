part of '../tastecode_ui.dart';

class _StandaloneChatRow extends StatelessWidget {
  const _StandaloneChatRow({
    super.key,
    required this.item,
    required this.pinned,
    required this.onTap,
    required this.onTogglePinned,
  });

  final ProjectChatHistoryItem item;
  final bool pinned;
  final ValueChanged<ProjectChatHistoryItem> onTap;
  final ValueChanged<ProjectChatHistoryItem> onTogglePinned;

  @override
  Widget build(BuildContext context) {
    final active = item.active;
    return InkWell(
      borderRadius: BorderRadius.circular(8),
      onTap: () => onTap(item),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(6, 7, 4, 7),
        child: Row(
          children: [
            Icon(
              pinned
                  ? Icons.push_pin_rounded
                  : active
                      ? Icons.chat_bubble
                      : Icons.chat_bubble_outline,
              size: 16,
              color: active ? context.tcPalette.text : context.tcPalette.muted,
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    item.promptSummary,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 13,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                  _ConversationStatusLine(item: item),
                ],
              ),
            ),
            _SidebarChatOverflowMenu(
              item: item,
              pinned: pinned,
              onTogglePinned: onTogglePinned,
            ),
          ],
        ),
      ),
    );
  }
}

class _ConversationStatusLine extends StatelessWidget {
  const _ConversationStatusLine({required this.item});

  final ProjectChatHistoryItem item;

  @override
  Widget build(BuildContext context) {
    final label = _sidebarConversationStatusLabel(item);
    if (label.isEmpty) {
      return const SizedBox.shrink();
    }
    final color = _sidebarConversationStatusColor(item);
    return Padding(
      padding: const EdgeInsets.only(top: 4),
      child: Row(
        key: ValueKey('sidebar-conversation-status-${item.chatId}'),
        mainAxisSize: MainAxisSize.min,
        children: [
          if (item.running) ...[
            SizedBox(
              width: 11,
              height: 11,
              child: CircularProgressIndicator(
                strokeWidth: 1.8,
                color: context.tcPalette.text,
                backgroundColor: const Color(0x223b4352),
              ),
            ),
            const SizedBox(width: 6),
          ] else ...[
            Icon(
              _sidebarConversationStatusIcon(item),
              size: 12,
              color: color,
            ),
            const SizedBox(width: 5),
          ],
          Flexible(
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: color,
                fontSize: 11.5,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

String _sidebarConversationStatusLabel(ProjectChatHistoryItem item) {
  final status = item.status.trim();
  final normalized = status.toLowerCase().replaceAll('_', ' ');
  if (item.running) {
    if (normalized.isEmpty || normalized == 'active') {
      return 'Running';
    }
    return status;
  }
  if (normalized.isEmpty || normalized == 'ready' || normalized == 'saved') {
    return '';
  }
  return status;
}

Color _sidebarConversationStatusColor(ProjectChatHistoryItem item) {
  final status = item.status.trim().toLowerCase();
  if (item.running || status == 'waiting' || status.contains('queued')) {
    return const Color(0xff111111);
  }
  if (status.contains('error') || status.contains('failed')) {
    return tcRed;
  }
  return tcMuted;
}

IconData _sidebarConversationStatusIcon(ProjectChatHistoryItem item) {
  final status = item.status.trim().toLowerCase();
  if (status.contains('error') || status.contains('failed')) {
    return Icons.error_outline;
  }
  return Icons.info_outline;
}

class _SidebarChatOverflowMenu extends StatelessWidget {
  const _SidebarChatOverflowMenu({
    required this.item,
    required this.pinned,
    required this.onTogglePinned,
  });

  final ProjectChatHistoryItem item;
  final bool pinned;
  final ValueChanged<ProjectChatHistoryItem> onTogglePinned;

  @override
  Widget build(BuildContext context) {
    return PopupMenuButton<_SidebarChatMenuAction>(
      tooltip: 'Chat actions',
      padding: EdgeInsets.zero,
      iconSize: 17,
      constraints: const BoxConstraints(minWidth: 180),
      icon: Icon(Icons.more_horiz, size: 17, color: context.tcPalette.muted),
      onSelected: (action) {
        switch (action) {
          case _SidebarChatMenuAction.togglePinned:
            onTogglePinned(item);
            break;
        }
      },
      itemBuilder: (context) => [
        PopupMenuItem(
          value: _SidebarChatMenuAction.togglePinned,
          child: Row(
            children: [
              Icon(
                pinned ? Icons.push_pin_outlined : Icons.push_pin_rounded,
                size: 17,
                color: context.tcPalette.text,
              ),
              const SizedBox(width: 10),
              Text(pinned ? 'Unpin chat' : 'Pin chat'),
            ],
          ),
        ),
      ],
    );
  }
}

enum _SidebarChatMenuAction { togglePinned }

class _ProjectHistoryTree extends StatefulWidget {
  const _ProjectHistoryTree({
    required this.history,
    required this.filteredHistory,
    required this.loading,
    required this.onNewChat,
    required this.onOpenHistory,
    required this.onArchiveHistory,
    required this.onArchiveAllHistory,
    required this.onTogglePinned,
    required this.isPinned,
  });

  final List<ProjectChatHistoryItem> history;
  final List<ProjectChatHistoryItem> filteredHistory;
  final bool loading;
  final VoidCallback onNewChat;
  final ValueChanged<ProjectChatHistoryItem> onOpenHistory;
  final ValueChanged<ProjectChatHistoryItem> onArchiveHistory;
  final VoidCallback onArchiveAllHistory;
  final ValueChanged<ProjectChatHistoryItem> onTogglePinned;
  final bool Function(ProjectChatHistoryItem) isPinned;

  @override
  State<_ProjectHistoryTree> createState() => _ProjectHistoryTreeState();
}

class _ProjectHistoryTreeState extends State<_ProjectHistoryTree> {
  static const int _collapsedHistoryLimit = 5;

  bool _hovered = false;
  bool _showAllHistory = false;

  void _setHovered(bool value) {
    if (_hovered == value) {
      return;
    }
    setState(() {
      _hovered = value;
    });
  }

  void _toggleShowAllHistory() {
    setState(() {
      _showAllHistory = !_showAllHistory;
    });
  }

  @override
  Widget build(BuildContext context) {
    final history = widget.history;
    final filteredHistory = widget.filteredHistory;
    final loading = widget.loading;
    final canToggleHistory = filteredHistory.length > _collapsedHistoryLimit;
    final visibleHistory = canToggleHistory && !_showAllHistory
        ? filteredHistory.take(_collapsedHistoryLimit).toList()
        : filteredHistory;
    final hiddenHistoryCount = filteredHistory.length - visibleHistory.length;
    return MouseRegion(
      onEnter: (_) => _setHovered(true),
      onExit: (_) => _setHovered(false),
      child: Padding(
        padding: const EdgeInsets.only(left: 22, bottom: 8),
        child: DecoratedBox(
          decoration: BoxDecoration(
            border: Border(left: BorderSide(color: context.tcPalette.line)),
          ),
          child: Padding(
            padding: const EdgeInsets.only(left: 10, top: 2),
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(0, 0, 2, 2),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          'Chat history',
                          style: TextStyle(
                              color: context.tcPalette.muted, fontSize: 12),
                        ),
                      ),
                      Tooltip(
                        message: 'New project chat',
                        child: IconButton(
                          key: const ValueKey('project-history-new-chat'),
                          visualDensity: VisualDensity.compact,
                          constraints: const BoxConstraints.tightFor(
                              width: 28, height: 28),
                          padding: EdgeInsets.zero,
                          onPressed: widget.onNewChat,
                          icon: Icon(Icons.add_comment_outlined,
                              size: 16, color: context.tcPalette.muted),
                        ),
                      ),
                      if (history.isNotEmpty)
                        Tooltip(
                          message: 'Archive project chat history',
                          child: _HoverReveal(
                            visible: _hovered,
                            child: IconButton(
                              visualDensity: VisualDensity.compact,
                              constraints: const BoxConstraints.tightFor(
                                  width: 28, height: 28),
                              padding: EdgeInsets.zero,
                              onPressed: widget.onArchiveAllHistory,
                              icon: Icon(Icons.archive_outlined,
                                  size: 16, color: context.tcPalette.muted),
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
                if (loading && history.isEmpty)
                  Align(
                    alignment: Alignment.centerLeft,
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 0, vertical: 4),
                      child: Text(
                        'Loading chat history...',
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 13),
                      ),
                    ),
                  )
                else if (history.isEmpty || filteredHistory.isEmpty)
                  Align(
                    alignment: Alignment.centerLeft,
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 0, vertical: 4),
                      child: Text(
                        history.isEmpty
                            ? 'No project chat history yet.'
                            : 'No matching project chats.',
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 13),
                      ),
                    ),
                  )
                else ...[
                  ..._buildGroupedHistoryRows(context, visibleHistory),
                  if (canToggleHistory)
                    Align(
                      alignment: Alignment.centerLeft,
                      child: TextButton.icon(
                        style: TextButton.styleFrom(
                          foregroundColor: context.tcPalette.muted,
                          visualDensity: VisualDensity.compact,
                          padding: const EdgeInsets.fromLTRB(4, 2, 8, 2),
                          minimumSize: const Size(0, 30),
                          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                          textStyle: const TextStyle(
                            fontSize: 12,
                            fontWeight: tcAppFontWeight,
                          ),
                        ),
                        onPressed: _toggleShowAllHistory,
                        icon: Icon(
                          _showAllHistory
                              ? Icons.expand_less
                              : Icons.expand_more,
                          size: 16,
                        ),
                        label: Text(
                          _showAllHistory
                              ? 'Show less'
                              : 'Show more ($hiddenHistoryCount)',
                        ),
                      ),
                    ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }

  List<Widget> _buildGroupedHistoryRows(
    BuildContext context,
    List<ProjectChatHistoryItem> items,
  ) {
    final rows = <Widget>[];
    var lastGroup = '';
    for (final item in items) {
      final group = _projectHistoryDateGroup(item.updatedAt);
      if (group != lastGroup) {
        rows.add(_ProjectHistoryGroupLabel(label: group));
        lastGroup = group;
      }
      rows.add(
        _ProjectHistoryRow(
          key: ValueKey(
            'project-history-${canonicalProjectChatHistoryId(item.chatId)}',
          ),
          item: item,
          onTap: widget.onOpenHistory,
          onArchive: widget.onArchiveHistory,
          pinned: widget.isPinned(item),
          onTogglePinned: widget.onTogglePinned,
        ),
      );
    }
    return rows;
  }
}

class _ProjectHistoryGroupLabel extends StatelessWidget {
  const _ProjectHistoryGroupLabel({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(6, 9, 4, 3),
        child: Text(
          label,
          style: TextStyle(
            color: context.tcPalette.neutralTertiary,
            fontSize: 10.5,
            fontWeight: tcAppStrongFontWeight,
          ),
        ),
      ),
    );
  }
}

String _projectHistoryDateGroup(DateTime updatedAt) {
  final now = DateTime.now();
  final today = DateTime(now.year, now.month, now.day);
  final day = DateTime(updatedAt.year, updatedAt.month, updatedAt.day);
  final diff = today.difference(day).inDays;
  if (diff <= 0) {
    return 'Today';
  }
  if (diff == 1) {
    return 'Yesterday';
  }
  if (diff < 7) {
    return 'Previous 7 days';
  }
  return 'Older';
}

class _ProjectHistoryRow extends StatefulWidget {
  const _ProjectHistoryRow({
    super.key,
    required this.item,
    required this.onTap,
    required this.onArchive,
    required this.pinned,
    required this.onTogglePinned,
  });

  final ProjectChatHistoryItem item;
  final ValueChanged<ProjectChatHistoryItem> onTap;
  final ValueChanged<ProjectChatHistoryItem> onArchive;
  final bool pinned;
  final ValueChanged<ProjectChatHistoryItem> onTogglePinned;

  @override
  State<_ProjectHistoryRow> createState() => _ProjectHistoryRowState();
}

class _ProjectHistoryRowState extends State<_ProjectHistoryRow> {
  bool _hovered = false;
  bool _pointerInArchiveAction = false;

  void _setHovered(bool value) {
    if (_hovered == value) {
      return;
    }
    setState(() {
      _hovered = value;
    });
  }

  void _setPointerInArchiveAction(bool value) {
    if (_pointerInArchiveAction == value) {
      return;
    }
    setState(() {
      _pointerInArchiveAction = value;
    });
  }

  void _handleRowTap(ProjectChatHistoryItem item) {
    if (_pointerInArchiveAction) {
      return;
    }
    widget.onTap(item);
  }

  void _handleArchiveTap(ProjectChatHistoryItem item) {
    _setPointerInArchiveAction(true);
    widget.onArchive(item);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        _setPointerInArchiveAction(false);
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final item = widget.item;
    return MouseRegion(
      onEnter: (_) => _setHovered(true),
      onExit: (_) {
        _setHovered(false);
        _setPointerInArchiveAction(false);
      },
      child: InkWell(
        borderRadius: BorderRadius.circular(6),
        onTap: () => _handleRowTap(item),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(6, 6, 4, 6),
          child: Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      item.promptSummary,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 13,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    _ConversationStatusLine(item: item),
                  ],
                ),
              ),
              const SizedBox(width: 4),
              _HoverReveal(
                visible: _hovered || widget.pinned,
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    _SidebarChatOverflowMenu(
                      item: item,
                      pinned: widget.pinned,
                      onTogglePinned: widget.onTogglePinned,
                    ),
                    MouseRegion(
                      onEnter: (_) => _setPointerInArchiveAction(true),
                      onExit: (_) => _setPointerInArchiveAction(false),
                      child: GestureDetector(
                        behavior: HitTestBehavior.opaque,
                        onTapDown: (_) => _setPointerInArchiveAction(true),
                        onTapCancel: () => _setPointerInArchiveAction(false),
                        child: Tooltip(
                          message:
                              item.running ? 'Chat is running' : 'Archive chat',
                          child: IconButton(
                            visualDensity: VisualDensity.compact,
                            constraints: const BoxConstraints.tightFor(
                                width: 28, height: 28),
                            padding: EdgeInsets.zero,
                            onPressed: item.running
                                ? null
                                : () => _handleArchiveTap(item),
                            icon: Icon(
                              Icons.archive_outlined,
                              size: 15,
                              color: item.running ? tcLine : tcMuted,
                            ),
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
