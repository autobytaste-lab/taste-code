// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _StandaloneChatRow extends StatefulWidget {
  const _StandaloneChatRow({
    super.key,
    required this.item,
    required this.pinned,
    required this.unreadCompleted,
    required this.onTap,
    required this.onTogglePinned,
  });

  final ProjectChatHistoryItem item;
  final bool pinned;
  final bool unreadCompleted;
  final ValueChanged<ProjectChatHistoryItem> onTap;
  final ValueChanged<ProjectChatHistoryItem> onTogglePinned;

  @override
  State<_StandaloneChatRow> createState() => _StandaloneChatRowState();
}

class _StandaloneChatRowState extends State<_StandaloneChatRow> {
  bool _hovered = false;

  void _setHovered(bool value) {
    if (_hovered == value) {
      return;
    }
    setState(() {
      _hovered = value;
    });
  }

  @override
  Widget build(BuildContext context) {
    debugPrint(
        '[TasteCode Sidebar] Rendering standalone chat row: ${widget.item.chatId} (${widget.item.title})');
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        MouseRegion(
          onEnter: (_) => _setHovered(true),
          onExit: (_) => _setHovered(false),
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 100),
            curve: Curves.easeOut,
            decoration: BoxDecoration(
              color: _sidebarChatRowBackgroundColor(context, hovered: _hovered),
              borderRadius: BorderRadius.circular(6),
            ),
            child: InkWell(
              borderRadius: BorderRadius.circular(6),
              hoverColor: Colors.transparent,
              onTap: () {
                debugPrint(
                    '[TasteCode Sidebar] Tapped standalone chat row: ${widget.item.chatId}');
                widget.onTap(widget.item);
              },
              child: Padding(
                padding: const EdgeInsets.fromLTRB(6, 6, 4, 6),
                child: Row(
                  children: [
                    _InlineChatStatusIndicator(
                      item: widget.item,
                      unreadCompleted: widget.unreadCompleted,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        widget.item.promptSummary,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.text,
                          fontSize: 13,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                    ),
                    _SidebarChatOverflowMenu(
                      item: widget.item,
                      pinned: widget.pinned,
                      onTogglePinned: widget.onTogglePinned,
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

Color _sidebarChatRowBackgroundColor(
  BuildContext context, {
  required bool hovered,
}) {
  return hovered ? context.tcPalette.softGrey : Colors.transparent;
}

class _InlineChatStatusIndicator extends StatelessWidget {
  const _InlineChatStatusIndicator({
    required this.item,
    this.unreadCompleted = false,
  });

  final ProjectChatHistoryItem item;
  final bool unreadCompleted;

  @override
  Widget build(BuildContext context) {
    if (item.running) {
      return SizedBox(
        width: 14,
        height: 14,
        child: _SlowSpinningIndicator(
          color: context.tcPalette.text,
          backgroundColor: const Color(0x223b4352),
          strokeWidth: 2,
        ),
      );
    }
    if (unreadCompleted) {
      return Tooltip(
        message: 'Completed while you were away',
        child: Icon(
          Icons.check_circle_rounded,
          size: 14,
          color: context.tcPalette.green,
        ),
      );
    }
    final status = item.status.trim().toLowerCase();
    if (status.contains('error') || status.contains('failed')) {
      return const Icon(
        Icons.error_outline,
        size: 14,
        color: Color(0xffd32f2f),
      );
    }
    return const SizedBox.shrink();
  }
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
    required this.unreadCompletedChatIds,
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
  final Set<String> unreadCompletedChatIds;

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
        padding: const EdgeInsets.only(left: 4, bottom: 8),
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
    );
  }

  List<Widget> _buildGroupedHistoryRows(
    BuildContext context,
    List<ProjectChatHistoryItem> items,
  ) {
    final rows = <Widget>[];
    var lastGroup = '';
    for (final item in items) {
      final group = _projectHistoryDateGroup(item.createdAt);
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
          unreadCompleted: widget.unreadCompletedChatIds.contains(
            canonicalProjectChatHistoryId(item.chatId),
          ),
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
    required this.unreadCompleted,
    required this.onTogglePinned,
  });

  final ProjectChatHistoryItem item;
  final ValueChanged<ProjectChatHistoryItem> onTap;
  final ValueChanged<ProjectChatHistoryItem> onArchive;
  final bool pinned;
  final bool unreadCompleted;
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
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        MouseRegion(
          onEnter: (_) => _setHovered(true),
          onExit: (_) {
            _setHovered(false);
            _setPointerInArchiveAction(false);
          },
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 100),
            curve: Curves.easeOut,
            decoration: BoxDecoration(
              color: _sidebarChatRowBackgroundColor(context, hovered: _hovered),
              borderRadius: BorderRadius.circular(6),
            ),
            child: InkWell(
              borderRadius: BorderRadius.circular(6),
              hoverColor: Colors.transparent,
              onTap: () => _handleRowTap(item),
              child: Padding(
                padding: const EdgeInsets.fromLTRB(6, 6, 4, 6),
                child: Row(
                  children: [
                    _InlineChatStatusIndicator(
                      item: item,
                      unreadCompleted: widget.unreadCompleted,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        item.promptSummary,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.text,
                          fontSize: 13,
                          fontWeight: tcAppFontWeight,
                        ),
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
                              onTapDown: (_) =>
                                  _setPointerInArchiveAction(true),
                              onTapCancel: () =>
                                  _setPointerInArchiveAction(false),
                              child: Tooltip(
                                message: item.running
                                    ? 'Chat is running'
                                    : 'Archive chat',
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
          ),
        ),
      ],
    );
  }
}


class _SlowSpinningIndicator extends StatefulWidget {
  const _SlowSpinningIndicator({
    required this.color,
    required this.backgroundColor,
    required this.strokeWidth,
  });

  final Color color;
  final Color backgroundColor;
  final double strokeWidth;

  @override
  State<_SlowSpinningIndicator> createState() => _SlowSpinningIndicatorState();
}

class _SlowSpinningIndicatorState extends State<_SlowSpinningIndicator> with SingleTickerProviderStateMixin {
  late AnimationController _controller;

  @override
  void initState() {
    super.initState();
    // Rotate at a moderate pace (1.5 seconds per full rotation)
    _controller = AnimationController(
      duration: const Duration(milliseconds: 1500),
      vsync: this,
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        return CustomPaint(
          size: const Size(14, 14),
          painter: _CycleProgressPainter(
            progress: _controller.value,
            color: widget.color,
            backgroundColor: widget.backgroundColor,
            strokeWidth: widget.strokeWidth,
          ),
        );
      },
    );
  }
}

class _CycleProgressPainter extends CustomPainter {
  _CycleProgressPainter({
    required this.progress,
    required this.color,
    required this.backgroundColor,
    required this.strokeWidth,
  });

  final double progress;
  final Color color;
  final Color backgroundColor;
  final double strokeWidth;

  @override
  void paint(Canvas canvas, Size size) {
    final center = Offset(size.width / 2, size.height / 2);
    final radius = (size.width - strokeWidth) / 2;

    // Draw background circle
    final bgPaint = Paint()
      ..color = backgroundColor
      ..style = PaintingStyle.stroke
      ..strokeWidth = strokeWidth;
    canvas.drawCircle(center, radius, bgPaint);

    // Draw spinning arc (270 degrees for the classic spinner look)
    final arcPaint = Paint()
      ..color = color.withValues(alpha: 1.0)
      ..style = PaintingStyle.stroke
      ..strokeWidth = strokeWidth
      ..strokeCap = StrokeCap.round;

    const startAngle = -math.pi / 2; // Start from top (12 o'clock)

    // Draw an arc that rotates continuously (full circle sweep each rotation)
    canvas.drawArc(
      Rect.fromCircle(center: center, radius: radius),
      startAngle + progress * math.pi * 2,
      math.pi * 1.5, // 270 degrees arc length (like CircularProgressIndicator)
      false,
      arcPaint,
    );
  }

  @override
  bool shouldRepaint(_CycleProgressPainter oldDelegate) {
    return oldDelegate.progress != progress ||
        oldDelegate.color != color ||
        oldDelegate.backgroundColor != backgroundColor ||
        oldDelegate.strokeWidth != strokeWidth;
  }
}
