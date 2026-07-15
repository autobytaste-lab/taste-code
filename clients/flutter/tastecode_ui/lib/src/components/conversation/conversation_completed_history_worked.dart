// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _CompletedHistoryWorkedCard extends StatefulWidget {
  const _CompletedHistoryWorkedCard({
    required this.turn,
  });

  final CompletedHistoryTurn turn;

  @override
  State<_CompletedHistoryWorkedCard> createState() =>
      _CompletedHistoryWorkedCardState();
}

class _CompletedHistoryWorkedCardState
    extends State<_CompletedHistoryWorkedCard> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final items = widget.turn.workedItems;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Align(
        alignment: Alignment.centerLeft,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 640),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: palette.elevatedPanel.withValues(alpha: 0.72),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: palette.line.withValues(alpha: 0.72)),
            ),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                InkWell(
                  borderRadius: BorderRadius.circular(14),
                  onTap: items.isEmpty
                      ? null
                      : () => setState(() => _expanded = !_expanded),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 14,
                      vertical: 11,
                    ),
                    child: Row(
                      children: [
                        Icon(
                          Icons.task_alt_rounded,
                          size: 17,
                          color: items.isEmpty ? palette.muted : tcGreen,
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            widget.turn.counts.label,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: palette.text,
                              fontWeight: tcAppStrongFontWeight,
                              fontSize: 13,
                            ),
                          ),
                        ),
                        if (items.isNotEmpty) ...[
                          const SizedBox(width: 8),
                          Icon(
                            _expanded
                                ? Icons.expand_less_rounded
                                : Icons.expand_more_rounded,
                            size: 19,
                            color: palette.muted,
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
                AnimatedCrossFade(
                  firstChild: const SizedBox.shrink(),
                  secondChild: _CompletedHistoryWorkedTimeline(items: items),
                  crossFadeState: _expanded
                      ? CrossFadeState.showSecond
                      : CrossFadeState.showFirst,
                  duration: const Duration(milliseconds: 160),
                  sizeCurve: Curves.easeOutCubic,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _CompletedHistoryWorkedTimeline extends StatelessWidget {
  const _CompletedHistoryWorkedTimeline({required this.items});

  final List<CompletedHistoryWorkedItem> items;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Padding(
      padding: const EdgeInsets.fromLTRB(14, 0, 14, 12),
      child: Column(
        children: [
          Divider(height: 1, color: palette.line.withValues(alpha: 0.72)),
          const SizedBox(height: 10),
          for (var index = 0; index < items.length; index++)
            _CompletedHistoryWorkedTimelineRow(
              item: items[index],
              last: index == items.length - 1,
            ),
        ],
      ),
    );
  }
}

class _CompletedHistoryWorkedTimelineRow extends StatelessWidget {
  const _CompletedHistoryWorkedTimelineRow({
    required this.item,
    required this.last,
  });

  final CompletedHistoryWorkedItem item;
  final bool last;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final color = _completedHistoryWorkedItemColor(item.kind);
    return Padding(
      padding: EdgeInsets.only(bottom: last ? 0 : 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Icon(
              _completedHistoryWorkedItemIcon(item.kind),
              size: 15,
              color: color,
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontWeight: tcAppFontWeight,
                    fontSize: 12.5,
                  ),
                ),
                if (item.detail.trim().isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    item.detail.trim(),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: palette.muted,
                      fontSize: 11.5,
                      height: 1.25,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

IconData _completedHistoryWorkedItemIcon(CompletedHistoryWorkedItemKind kind) {
  switch (kind) {
    case CompletedHistoryWorkedItemKind.tool:
      return Icons.build_rounded;
    case CompletedHistoryWorkedItemKind.agent:
      return Icons.smart_toy_rounded;
    case CompletedHistoryWorkedItemKind.testRun:
      return Icons.science_rounded;
    case CompletedHistoryWorkedItemKind.status:
      return Icons.info_outline_rounded;
    case CompletedHistoryWorkedItemKind.summary:
      return Icons.summarize_rounded;
    case CompletedHistoryWorkedItemKind.other:
      return Icons.circle_rounded;
  }
}

Color _completedHistoryWorkedItemColor(CompletedHistoryWorkedItemKind kind) {
  switch (kind) {
    case CompletedHistoryWorkedItemKind.testRun:
      return tcBlue;
    case CompletedHistoryWorkedItemKind.agent:
      return tcBlue;
    case CompletedHistoryWorkedItemKind.summary:
      return tcGreen;
    case CompletedHistoryWorkedItemKind.status:
      return tcYellow;
    case CompletedHistoryWorkedItemKind.tool:
    case CompletedHistoryWorkedItemKind.other:
      return tcMuted;
  }
}
