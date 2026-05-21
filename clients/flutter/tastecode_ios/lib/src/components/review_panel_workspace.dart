// Extracted from review_panel.dart to keep review UI maintainable.
part of '../../main.dart';

class _ReviewDiffScopeSelector extends StatelessWidget {
  const _ReviewDiffScopeSelector({
    required this.value,
    required this.onChanged,
  });

  final ReviewDiffScope value;
  final ValueChanged<ReviewDiffScope> onChanged;

  @override
  Widget build(BuildContext context) {
    return PopupMenuButton<ReviewDiffScope>(
      tooltip: value.tooltip,
      color: _surface,
      initialValue: value,
      onSelected: onChanged,
      itemBuilder: (context) => [
        for (final scope in ReviewDiffScope.values)
          PopupMenuItem<ReviewDiffScope>(
            value: scope,
            child: Row(
              children: [
                Icon(
                  scope == ReviewDiffScope.latestTurn
                      ? Icons.history_toggle_off
                      : Icons.account_tree_outlined,
                  size: 16,
                  color: scope == value ? _yellow : _muted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    scope.label,
                    style: TextStyle(
                      color: scope == value ? _text : _muted,
                      fontSize: 13,
                    ),
                  ),
                ),
              ],
            ),
          ),
      ],
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            value.label,
            style: const TextStyle(
              color: _text,
              fontWeight: _appFontWeight,
              fontSize: 14,
            ),
          ),
          const SizedBox(width: 2),
          const Icon(Icons.expand_more, size: 16, color: _muted),
        ],
      ),
    );
  }
}

class _TodoProgressHeader extends StatelessWidget {
  const _TodoProgressHeader({required this.progress});

  final TodoProgress progress;

  @override
  Widget build(BuildContext context) {
    final percent = (progress.percent * 100).round();
    return Row(
      children: [
        const Text(
          'Todo progress',
          style: TextStyle(
            color: _text,
            fontWeight: _appFontWeight,
            fontSize: 14,
          ),
        ),
        const Spacer(),
        Text(
          '${progress.completed}/${progress.total}',
          style: const TextStyle(
            color: _green,
            fontSize: 12,
            fontWeight: _appFontWeight,
          ),
        ),
        const _TerminalSplitDivider(axis: Axis.vertical),
        Text(
          '$percent%',
          style: const TextStyle(color: _muted, fontSize: 12),
        ),
      ],
    );
  }
}

class _TodoSidebarView extends StatelessWidget {
  const _TodoSidebarView({
    required this.todos,
    required this.progress,
  });

  final List<TodoListItem> todos;
  final TodoProgress progress;

  @override
  Widget build(BuildContext context) {
    if (todos.isEmpty) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No todos yet. .tastecode-todos.json has no tasks.',
            textAlign: TextAlign.center,
            style: TextStyle(color: _muted, height: 1.35),
          ),
        ),
      );
    }
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        _TodoProgressCard(progress: progress),
        const SizedBox(height: 10),
        for (final todo in todos) _TodoSidebarTile(todo: todo),
      ],
    );
  }
}

class _TodoProgressCard extends StatelessWidget {
  const _TodoProgressCard({required this.progress});

  final TodoProgress progress;

  @override
  Widget build(BuildContext context) {
    final complete = progress.total > 0 && progress.completed == progress.total;
    final progressColor = complete ? _green : _yellow;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                complete ? Icons.check_circle : Icons.task_alt,
                size: 16,
                color: complete ? _green : _muted,
              ),
              const SizedBox(width: 8),
              const Expanded(
                child: Text(
                  'Current plan',
                  style: TextStyle(
                    color: _text,
                    fontWeight: _appFontWeight,
                    fontSize: 12,
                  ),
                ),
              ),
              Text(
                '${(progress.percent * 100).round()}%',
                style: TextStyle(
                  color: progressColor,
                  fontSize: 12,
                  fontWeight: _appFontWeight,
                ),
              ),
            ],
          ),
          const SizedBox(height: 10),
          ClipRRect(
            borderRadius: BorderRadius.circular(999),
            child: LinearProgressIndicator(
              minHeight: 8,
              value: progress.percent,
              backgroundColor: const Color(0x303b4352),
              valueColor: AlwaysStoppedAnimation(progressColor),
            ),
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              _SummaryPill(
                label: 'done',
                value: '${progress.completed}',
                color: _green,
              ),
              _SummaryPill(
                label: 'active',
                value: '${progress.inProgress}',
                color: _yellow,
              ),
              _SummaryPill(
                label: 'pending',
                value: '${progress.pending}',
                color: _muted,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _TodoSidebarTile extends StatelessWidget {
  const _TodoSidebarTile({required this.todo});

  final TodoListItem todo;

  @override
  Widget build(BuildContext context) {
    final statusColor = todoStatusColor(todo.status);
    final contentColor = todo.status == TodoStatus.completed ? _muted : _text;
    final activeForm = todo.activeForm.trim();
    return Padding(
      padding: const EdgeInsets.fromLTRB(2, 0, 2, 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(todoStatusIcon(todo.status), size: 16, color: statusColor),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  todo.content,
                  style: TextStyle(
                    color: contentColor,
                    fontSize: 12,
                    height: 1.35,
                    fontWeight: todo.status == TodoStatus.inProgress
                        ? _appFontWeight
                        : _appFontWeight,
                    decoration: todo.status == TodoStatus.completed
                        ? TextDecoration.lineThrough
                        : TextDecoration.none,
                  ),
                ),
                if (activeForm.isNotEmpty && activeForm != todo.content) ...[
                  const SizedBox(height: 3),
                  Text(
                    activeForm,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 11,
                      height: 1.25,
                      fontWeight: _appFontWeight,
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

class _PluginSidebarHeader extends StatelessWidget {
  const _PluginSidebarHeader({required this.item});

  final _PluginRightSidebarTabBinding item;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(pluginSidebarIcon(item.tab.icon), size: 16, color: _blue),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            item.tab.title,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: _text,
              fontWeight: _appFontWeight,
              fontSize: 14,
            ),
          ),
        ),
        const SizedBox(width: 8),
        Flexible(
          child: Text(
            item.plugin.name,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.end,
            style: const TextStyle(color: _muted, fontSize: 12),
          ),
        ),
      ],
    );
  }
}

class _PluginWorkflowPanel extends StatefulWidget {
  const _PluginWorkflowPanel({
    required this.item,
    required this.onRunAction,
  });

  final _PluginRightSidebarTabBinding item;
  final Future<void> Function(
    PluginSummaryItem plugin,
    PluginRightSidebarTabItem tab,
    PluginRightSidebarActionItem action,
    String input,
  ) onRunAction;

  @override
  State<_PluginWorkflowPanel> createState() => _PluginWorkflowPanelState();
}

class _PluginWorkflowPanelState extends State<_PluginWorkflowPanel> {
  final _inputController = TextEditingController();
  var _busyActionId = '';

  @override
  void dispose() {
    _inputController.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant _PluginWorkflowPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.item.key != widget.item.key) {
      _busyActionId = '';
      _inputController.clear();
    }
  }

  Future<void> _run(PluginRightSidebarActionItem action) async {
    setState(() => _busyActionId = action.id);
    try {
      await widget.onRunAction(
        widget.item.plugin,
        widget.item.tab,
        action,
        _inputController.text,
      );
    } finally {
      if (mounted) {
        setState(() => _busyActionId = '');
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final tab = widget.item.tab;
    final actions = tab.actions.isEmpty
        ? [
            const PluginRightSidebarActionItem(
              id: 'status',
              label: 'Status',
              description: '',
              tool: '',
              action: 'status',
              promptTemplate: '',
              primary: true,
            ),
          ]
        : tab.actions;
    return ListView(
      key: ValueKey('plugin-sidebar-body-${widget.item.key}'),
      padding: const EdgeInsets.all(16),
      children: [
        if (tab.description.trim().isNotEmpty) ...[
          Text(
            tab.description,
            style: const TextStyle(color: _muted, fontSize: 13, height: 1.35),
          ),
          const SizedBox(height: 14),
        ],
        Text(
          tab.inputLabel,
          style: const TextStyle(color: _muted, fontSize: 12),
        ),
        const SizedBox(height: 6),
        TextField(
          key: ValueKey('plugin-sidebar-input-${widget.item.key}'),
          controller: _inputController,
          minLines: 1,
          maxLines: 4,
          style: const TextStyle(color: _text, fontSize: 13),
          decoration: InputDecoration(
            hintText: tab.inputHint.trim().isEmpty ? null : tab.inputHint,
            border: const UnderlineInputBorder(),
          ),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 14),
        for (final action in actions) ...[
          if (action.primary)
            ElevatedButton.icon(
              onPressed:
                  _busyActionId.isEmpty ? () => unawaited(_run(action)) : null,
              icon: _busyActionId == action.id
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.play_arrow),
              label: Text(action.label),
            )
          else
            OutlinedButton.icon(
              onPressed:
                  _busyActionId.isEmpty ? () => unawaited(_run(action)) : null,
              icon: const Icon(Icons.playlist_play),
              label: Text(action.label),
            ),
          if (action.description.trim().isNotEmpty) ...[
            const SizedBox(height: 5),
            Text(
              action.description,
              style: const TextStyle(color: _muted, fontSize: 11, height: 1.25),
            ),
          ],
          const SizedBox(height: 8),
        ],
        const SizedBox(height: 8),
        Text(
          'Runs through ${widget.item.plugin.name} plugin tool `${tab.tool.isEmpty ? widget.item.plugin.name : tab.tool}`.',
          style: const TextStyle(color: _muted, fontSize: 11, height: 1.3),
        ),
      ],
    );
  }
}
