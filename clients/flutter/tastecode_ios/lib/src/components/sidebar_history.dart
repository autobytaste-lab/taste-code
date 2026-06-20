part of '../../main.dart';

class _ProjectHistoryRow extends StatefulWidget {
  const _ProjectHistoryRow({
    required this.item,
    required this.onTap,
    required this.onArchive,
  });

  final ProjectChatHistoryItem item;
  final ValueChanged<ProjectChatHistoryItem> onTap;
  final ValueChanged<ProjectChatHistoryItem> onArchive;

  @override
  State<_ProjectHistoryRow> createState() => _ProjectHistoryRowState();
}

class _ProjectHistoryRowState extends State<_ProjectHistoryRow> {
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
    final item = widget.item;
    return MouseRegion(
      onEnter: (_) => _setHovered(true),
      onExit: (_) => _setHovered(false),
      child: InkWell(
        borderRadius: BorderRadius.circular(6),
        onTap: () => widget.onTap(item),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(4, 1, 2, 1),
          child: Row(
            children: [
              Expanded(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      item.title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: _text,
                        fontSize: 12,
                        height: 1.0,
                        fontWeight: _appFontWeight,
                      ),
                    ),
                    if (item.preview.trim().isNotEmpty) ...[
                      const SizedBox(height: 1),
                      Text(
                        item.preview,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: _muted,
                          fontSize: 11,
                          height: 1.0,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              if (item.running) ...[
                const SizedBox(width: 8),
                Tooltip(
                  message: item.status.trim().isEmpty
                      ? 'Running'
                      : item.status.trim(),
                  child: const SizedBox(
                    width: 14,
                    height: 14,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: _yellow,
                      backgroundColor: Color(0x223b4352),
                    ),
                  ),
                ),
              ],
              const SizedBox(width: 4),
              _HoverReveal(
                visible: _hovered,
                child: Tooltip(
                  message: item.running ? 'Chat is running' : 'Archive chat',
                  child: IconButton(
                    visualDensity: VisualDensity.compact,
                    constraints: const BoxConstraints.tightFor(
                      width: 20,
                      height: 20,
                    ),
                    padding: EdgeInsets.zero,
                    onPressed: item.running
                        ? null
                        : () => widget.onArchive(item),
                    icon: Icon(
                      Icons.archive_outlined,
                      size: 15,
                      color: item.running ? _line : _muted,
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
