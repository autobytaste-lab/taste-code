// Extracted from composer.dart to keep composer UI maintainable.
part of '../../main.dart';

class _QueuedInputPopup extends StatelessWidget {
  const _QueuedInputPopup({
    required this.queuedInputs,
    required this.onRemove,
  });

  final List<QueuedChatInput> queuedInputs;
  final ValueChanged<QueuedChatInput> onRemove;

  @override
  Widget build(BuildContext context) {
    final visible = queuedInputs.take(5).toList();
    return ConstrainedBox(
      constraints: const BoxConstraints(maxHeight: 210),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(Icons.playlist_add, size: 16, color: _muted),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Queued messages',
                    style: TextStyle(
                      color: _text,
                      fontWeight: _appFontWeight,
                      fontSize: 12,
                    ),
                  ),
                ),
                Text(
                  '${queuedInputs.length}',
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Flexible(
              child: ListView.builder(
                shrinkWrap: true,
                itemCount: visible.length,
                itemBuilder: (context, index) {
                  final item = visible[index];
                  return Padding(
                    padding: const EdgeInsets.only(bottom: 6),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        SizedBox(
                          width: 19,
                          height: 19,
                          child: Center(
                            child: Text(
                              '${index + 1}',
                              style: const TextStyle(
                                color: _muted,
                                fontSize: 10,
                                fontWeight: _appFontWeight,
                              ),
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            item.preview,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              color: _text,
                              fontSize: 12,
                              height: 1.25,
                              fontWeight: _appFontWeight,
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        if (item.attachments.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(top: 2, right: 4),
                            child: Text(
                              '${item.attachments.length} files',
                              style: const TextStyle(
                                color: _muted,
                                fontSize: 10,
                                fontWeight: _appFontWeight,
                              ),
                            ),
                          ),
                        InkWell(
                          borderRadius: BorderRadius.circular(999),
                          onTap: () => onRemove(item),
                          child: const Padding(
                            padding: EdgeInsets.all(3),
                            child: Icon(Icons.close, color: _muted, size: 15),
                          ),
                        ),
                      ],
                    ),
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

class _TodoPopup extends StatefulWidget {
  const _TodoPopup({required this.todos});

  final List<TodoListItem> todos;

  @override
  State<_TodoPopup> createState() => _TodoPopupState();
}

class _TodoPopupState extends State<_TodoPopup> {
  late final ScrollController _scrollController;

  @override
  void initState() {
    super.initState();
    _scrollController = ScrollController();
  }

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final progress = buildTodoProgress(widget.todos);
    final percent = (progress.percent * 100).round();
    final progressColor =
        progress.completed >= progress.total ? _green : _yellow;
    return ConstrainedBox(
      constraints: const BoxConstraints(maxHeight: 220),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(Icons.task_alt, size: 16, color: _muted),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Todos',
                    style: TextStyle(
                      color: _text,
                      fontWeight: _appFontWeight,
                      fontSize: 12,
                    ),
                  ),
                ),
                Text(
                  '${progress.completed}/${progress.total} $percent%',
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Align(
              alignment: Alignment.centerLeft,
              child: SizedBox(
                width: 128,
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(999),
                  child: LinearProgressIndicator(
                    minHeight: 5,
                    value: progress.percent,
                    backgroundColor: const Color(0x303b4352),
                    valueColor: AlwaysStoppedAnimation(progressColor),
                  ),
                ),
              ),
            ),
            const SizedBox(height: 8),
            Flexible(
              child: Scrollbar(
                controller: _scrollController,
                thumbVisibility: widget.todos.length > 6,
                child: ListView.builder(
                  controller: _scrollController,
                  primary: false,
                  shrinkWrap: true,
                  itemCount: widget.todos.length,
                  itemBuilder: (context, index) {
                    final todo = widget.todos[index];
                    final done = todo.status == TodoStatus.completed;
                    final active = todo.status == TodoStatus.inProgress;
                    final color = done
                        ? _green
                        : active
                            ? _yellow
                            : _muted;
                    final textColor = done ? _muted : _text;
                    return Padding(
                      padding: const EdgeInsets.only(bottom: 6),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Icon(
                            done
                                ? Icons.check_circle
                                : active
                                    ? Icons.radio_button_checked
                                    : Icons.radio_button_unchecked,
                            size: 15,
                            color: color,
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              todo.content,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: textColor,
                                fontSize: 12,
                                fontWeight:
                                    active ? _appFontWeight : _appFontWeight,
                                decoration: done
                                    ? TextDecoration.lineThrough
                                    : TextDecoration.none,
                              ),
                            ),
                          ),
                        ],
                      ),
                    );
                  },
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
