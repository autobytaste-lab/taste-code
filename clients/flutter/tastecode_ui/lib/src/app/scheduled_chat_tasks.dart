// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

class ScheduledChatTask {
  const ScheduledChatTask({
    required this.id,
    required this.title,
    required this.prompt,
    required this.assignee,
    required this.scheduledAt,
    required this.workspacePath,
    this.enabled = true,
    this.triggered = false,
    this.createdChatId = '',
    this.createdAt,
  });

  factory ScheduledChatTask.fromJson(Map<String, dynamic> json) {
    return ScheduledChatTask(
      id: _scheduledString(json['id']),
      title: _scheduledString(json['title']),
      prompt: _scheduledString(json['prompt']),
      assignee: _scheduledString(json['assignee']),
      scheduledAt: DateTime.tryParse(_scheduledString(json['scheduledAt'])) ??
          DateTime.now(),
      workspacePath: normalizeWorkspacePath(
        _scheduledString(json['workspacePath']),
      ),
      enabled: json['enabled'] != false,
      triggered: json['triggered'] == true,
      createdChatId: _scheduledString(json['createdChatId']),
      createdAt: DateTime.tryParse(_scheduledString(json['createdAt'])),
    );
  }

  final String id;
  final String title;
  final String prompt;
  final String assignee;
  final DateTime scheduledAt;
  final String workspacePath;
  final bool enabled;
  final bool triggered;
  final String createdChatId;
  final DateTime? createdAt;

  bool get pending => enabled && !triggered;
  bool get due => pending && !scheduledAt.isAfter(DateTime.now());

  ScheduledChatTask copyWith({
    String? title,
    String? prompt,
    String? assignee,
    DateTime? scheduledAt,
    String? workspacePath,
    bool? enabled,
    bool? triggered,
    String? createdChatId,
    DateTime? createdAt,
  }) {
    return ScheduledChatTask(
      id: id,
      title: title ?? this.title,
      prompt: prompt ?? this.prompt,
      assignee: assignee ?? this.assignee,
      scheduledAt: scheduledAt ?? this.scheduledAt,
      workspacePath: workspacePath ?? this.workspacePath,
      enabled: enabled ?? this.enabled,
      triggered: triggered ?? this.triggered,
      createdChatId: createdChatId ?? this.createdChatId,
      createdAt: createdAt ?? this.createdAt,
    );
  }

  Map<String, dynamic> toJson() => {
        'id': id,
        'title': title,
        'prompt': prompt,
        'assignee': assignee,
        'scheduledAt': scheduledAt.toIso8601String(),
        'workspacePath': workspacePath,
        'enabled': enabled,
        'triggered': triggered,
        'createdChatId': createdChatId,
        'createdAt': createdAt?.toIso8601String() ?? '',
      };
}

String _scheduledString(Object? value) => value?.toString().trim() ?? '';

class ScheduledChatTaskStore {
  const ScheduledChatTaskStore();

  Future<List<ScheduledChatTask>> load() async {
    final prefs = await SharedPreferences.getInstance();
    final raw = prefs.getString(scheduledChatTasksKey) ?? '[]';
    try {
      final decoded = jsonDecode(raw);
      if (decoded is! List) return const [];
      return decoded
          .whereType<Map>()
          .map((item) => ScheduledChatTask.fromJson(
                item.map((key, value) => MapEntry(key.toString(), value)),
              ))
          .where((task) => task.id.isNotEmpty && task.prompt.isNotEmpty)
          .toList(growable: false);
    } catch (_) {
      return const [];
    }
  }

  Future<void> save(List<ScheduledChatTask> tasks) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(
      scheduledChatTasksKey,
      jsonEncode(tasks.map((task) => task.toJson()).toList()),
    );
  }
}

extension _TasteCodeHomeScheduledChats on _TasteCodeHomeState {
  Future<void> _loadScheduledChatTasks() async {
    final tasks = await _scheduledChatTaskStore.load();
    if (!mounted) return;
    _setHomeState(() {
      _scheduledChatTasks = _sortScheduledChatTasks(tasks);
    });
    unawaited(_runDueScheduledChatTasks());
  }

  void _startScheduledChatTaskPolling() {
    _scheduledChatTaskTimer?.cancel();
    _scheduledChatTaskTimer = Timer.periodic(
      const Duration(seconds: 30),
      (_) => unawaited(_runDueScheduledChatTasks()),
    );
  }

  List<ScheduledChatTask> _sortScheduledChatTasks(
    Iterable<ScheduledChatTask> tasks,
  ) {
    final sorted = tasks.toList(growable: false);
    sorted.sort((a, b) {
      if (a.triggered != b.triggered) {
        return a.triggered ? 1 : -1;
      }
      return a.scheduledAt.compareTo(b.scheduledAt);
    });
    return sorted;
  }

  Future<void> _persistScheduledChatTasks(
    List<ScheduledChatTask> tasks,
  ) async {
    await _scheduledChatTaskStore.save(_sortScheduledChatTasks(tasks));
  }

  void _openScheduledChatTasksPage() {
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _schedulePageVisible = true;
      _status = _busy ? 'running' : 'ready';
    });
  }

  void _closeScheduledChatTasksPage() {
    _setHomeState(() {
      _schedulePageVisible = false;
      _status = _busy ? 'running' : 'ready';
    });
    _focusNode.requestFocus();
  }

  Future<void> _addScheduledChatTask(ScheduledChatTask task) async {
    final next = _sortScheduledChatTasks([..._scheduledChatTasks, task]);
    _setHomeState(() {
      _scheduledChatTasks = next;
    });
    await _persistScheduledChatTasks(next);
    unawaited(_runDueScheduledChatTasks());
  }

  Future<void> _toggleScheduledChatTask(ScheduledChatTask task) async {
    final next = _scheduledChatTasks
        .map(
          (candidate) => candidate.id == task.id
              ? candidate.copyWith(enabled: !candidate.enabled)
              : candidate,
        )
        .toList(growable: false);
    _setHomeState(() {
      _scheduledChatTasks = _sortScheduledChatTasks(next);
    });
    await _persistScheduledChatTasks(next);
  }

  Future<void> _deleteScheduledChatTask(ScheduledChatTask task) async {
    final next = _scheduledChatTasks
        .where((candidate) => candidate.id != task.id)
        .toList(growable: false);
    _setHomeState(() {
      _scheduledChatTasks = _sortScheduledChatTasks(next);
    });
    await _persistScheduledChatTasks(next);
  }

  Future<void> _runDueScheduledChatTasks() async {
    final dueTasks = _scheduledChatTasks.where((task) => task.due).toList();
    if (dueTasks.isEmpty) return;

    var tasks = List<ScheduledChatTask>.from(_scheduledChatTasks);
    for (final task in dueTasks) {
      final index = tasks.indexWhere((candidate) => candidate.id == task.id);
      if (index == -1 || !tasks[index].due) continue;
      final chatId = _runScheduledChatTask(tasks[index]);
      tasks[index] = tasks[index].copyWith(
        triggered: true,
        createdChatId: chatId,
        createdAt: DateTime.now(),
      );
      _setHomeState(() {
        _scheduledChatTasks = _sortScheduledChatTasks(tasks);
      });
      await _persistScheduledChatTasks(tasks);
    }
  }

  String _runScheduledChatTask(ScheduledChatTask task) {
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _schedulePageVisible = false;
      _selectedSkill = null;
      _createFreshLocalChat(activate: true);
      _workspaceTodos = const [];
    });
    final chatId = _activeChat.id;
    final assignee = task.assignee.trim();
    final displayTitle =
        task.title.trim().isEmpty ? 'Scheduled chat' : task.title;
    final prompt = assignee.isEmpty
        ? task.prompt
        : 'Assigned to: $assignee\n\n${task.prompt}';
    unawaited(_submitPrompt(prompt, displayText: displayTitle));
    return chatId;
  }

  Widget _buildScheduledChatTasksPage() {
    return _ScheduledChatTasksPage(
      tasks: _scheduledChatTasks,
      workspacePath: _activeWorkspacePath,
      assigneeOptions: _scheduledChatAssigneeOptions(),
      onAdd: _addScheduledChatTask,
      onToggle: _toggleScheduledChatTask,
      onDelete: _deleteScheduledChatTask,
      onRunDueNow: _runDueScheduledChatTasks,
      onClose: _closeScheduledChatTasksPage,
    );
  }

  List<String> _scheduledChatAssigneeOptions() {
    final options = <String>[];
    void addOption(String value) {
      final trimmed = value.trim();
      if (trimmed.isEmpty) return;
      final alreadyAdded = options.any(
        (option) => option.toLowerCase() == trimmed.toLowerCase(),
      );
      if (!alreadyAdded) options.add(trimmed);
    }

    addOption('TasteCode agent');
    final workforce = _activeChat.activeAssistant?.workforce;
    if (workforce != null && !workforce.isEmpty) {
      for (final team in workforce.teams) {
        for (final agent in team.agents) {
          addOption(agent.displayName);
          if (agent.responsibility.trim().isNotEmpty) {
            addOption(agent.responsibility);
          }
        }
      }
      for (final agent in workforce.agents) {
        addOption(agent.displayName);
        if (agent.responsibility.trim().isNotEmpty) {
          addOption(agent.responsibility);
        }
      }
    }
    for (final task in _scheduledChatTasks) {
      addOption(task.assignee);
    }
    return options;
  }
}

class _ScheduledChatTasksPage extends StatefulWidget {
  const _ScheduledChatTasksPage({
    required this.tasks,
    required this.workspacePath,
    required this.assigneeOptions,
    required this.onAdd,
    required this.onToggle,
    required this.onDelete,
    required this.onRunDueNow,
    required this.onClose,
  });

  final List<ScheduledChatTask> tasks;
  final String workspacePath;
  final List<String> assigneeOptions;
  final Future<void> Function(ScheduledChatTask) onAdd;
  final Future<void> Function(ScheduledChatTask) onToggle;
  final Future<void> Function(ScheduledChatTask) onDelete;
  final Future<void> Function() onRunDueNow;
  final VoidCallback onClose;

  @override
  State<_ScheduledChatTasksPage> createState() =>
      _ScheduledChatTasksPageState();
}

class _ScheduledChatTasksPageState extends State<_ScheduledChatTasksPage> {
  final _titleController = TextEditingController();
  final _promptController = TextEditingController();
  final _assigneeController = TextEditingController();
  DateTime _scheduledAt = DateTime.now().add(const Duration(hours: 1));
  bool _saving = false;

  @override
  void dispose() {
    _titleController.dispose();
    _promptController.dispose();
    _assigneeController.dispose();
    super.dispose();
  }

  Future<void> _pickDate() async {
    final picked = await showDatePicker(
      context: context,
      initialDate: _scheduledAt,
      firstDate: DateTime.now().subtract(const Duration(days: 1)),
      lastDate: DateTime.now().add(const Duration(days: 365)),
    );
    if (picked == null || !mounted) return;
    setState(() {
      _scheduledAt = DateTime(
        picked.year,
        picked.month,
        picked.day,
        _scheduledAt.hour,
        _scheduledAt.minute,
      );
    });
  }

  Future<void> _pickTime() async {
    final picked = await showTimePicker(
      context: context,
      initialTime: TimeOfDay.fromDateTime(_scheduledAt),
    );
    if (picked == null || !mounted) return;
    setState(() {
      _scheduledAt = DateTime(
        _scheduledAt.year,
        _scheduledAt.month,
        _scheduledAt.day,
        picked.hour,
        picked.minute,
      );
    });
  }

  Future<void> _save() async {
    final prompt = _promptController.text.trim();
    if (prompt.isEmpty) {
      showTasteCodeToast(context, 'Add a prompt to schedule');
      return;
    }
    setState(() => _saving = true);
    final title = _titleController.text.trim();
    try {
      await widget.onAdd(
        ScheduledChatTask(
          id: 'scheduled-${DateTime.now().microsecondsSinceEpoch}',
          title: title.isEmpty ? 'Scheduled chat' : title,
          prompt: prompt,
          assignee: _assigneeController.text.trim(),
          scheduledAt: _scheduledAt,
          workspacePath: normalizeWorkspacePath(widget.workspacePath),
        ),
      );
      if (!mounted) return;
      _titleController.clear();
      _promptController.clear();
      _assigneeController.clear();
      setState(() {
        _scheduledAt = DateTime.now().add(const Duration(hours: 1));
        _saving = false;
      });
      showTasteCodeToast(context, 'Scheduled chat created');
    } finally {
      if (mounted && _saving) {
        setState(() => _saving = false);
      }
    }
  }

  void _selectAssignee(String assignee) {
    setState(() {
      _assigneeController.text = assignee;
    });
  }

  void _clearAssignee() {
    setState(_assigneeController.clear);
  }

  Widget _buildTopBar() {
    final palette = context.tcPalette;
    final pendingCount = widget.tasks.where((task) => task.pending).length;
    final dueCount = widget.tasks.where((task) => task.due).length;
    return Container(
      height: 44,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: palette.appBackground,
        border: Border(
          bottom: BorderSide(
            color: palette.lineSubtle.withValues(alpha: 0.65),
          ),
        ),
      ),
      child: Row(
        children: [
          Icon(Icons.schedule_send_rounded, color: palette.yellow, size: 18),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              'Scheduled chats',
              style: Theme.of(context).textTheme.titleMedium?.copyWith(
                    color: palette.text,
                    fontWeight: FontWeight.w800,
                  ),
            ),
          ),
          TextButton.icon(
            onPressed: widget.onRunDueNow,
            icon: const Icon(Icons.play_arrow_rounded, size: 16),
            label: Text(dueCount == 0 ? 'Check now' : 'Run $dueCount due'),
          ),
          const SizedBox(width: 8),
          Text(
            '$pendingCount pending · ${widget.tasks.length} total',
            style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: palette.muted,
                ),
          ),
          const SizedBox(width: 8),
          IconButton(
            tooltip: 'Return to chat',
            onPressed: widget.onClose,
            icon: const Icon(Icons.close_rounded, size: 20),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Column(
      children: [
        _buildTopBar(),
        Expanded(
          child: Container(
            color: palette.appBackground,
            padding: const EdgeInsets.fromLTRB(24, 20, 24, 28),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(18),
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: palette.surface,
                  borderRadius: BorderRadius.circular(18),
                  border: Border.all(
                    color: palette.lineSubtle.withValues(alpha: 0.65),
                    width: 0.5,
                  ),
                ),
                child: ListView(
                  padding: const EdgeInsets.fromLTRB(24, 20, 24, 28),
                  children: [
                    Row(
                      children: [
                        Icon(Icons.schedule_send_rounded,
                            color: palette.yellow),
                        const SizedBox(width: 10),
                        Expanded(
                          child: Text(
                            'Scheduled chats',
                            style: Theme.of(context)
                                .textTheme
                                .headlineSmall
                                ?.copyWith(
                                  color: palette.text,
                                  fontWeight: FontWeight.w800,
                                ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 18),
                    _buildComposerCard(context),
                    const SizedBox(height: 18),
                    if (widget.tasks.isEmpty)
                      _ScheduledEmptyState(onUseExample: () {
                        _titleController.text = 'Daily project review';
                        _promptController.text =
                            'Review the current workspace changes, summarize risks, and suggest the next best task.';
                        _assigneeController.text = 'TasteCode agent';
                      })
                    else
                      for (final task in widget.tasks)
                        _ScheduledChatTaskTile(
                          key: ValueKey(task.id),
                          task: task,
                          onToggle: () => unawaited(widget.onToggle(task)),
                          onDelete: () => unawaited(widget.onDelete(task)),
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

  Widget _buildAssigneePicker(BuildContext context) {
    final palette = context.tcPalette;
    final selected = _assigneeController.text.trim();
    final options = widget.assigneeOptions;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(
              child: TextField(
                controller: _assigneeController,
                onChanged: (_) => setState(() {}),
                decoration: const InputDecoration(
                  labelText: 'Assignee',
                  hintText: 'Select an agent or type a custom assignee',
                ),
              ),
            ),
            if (selected.isNotEmpty) ...[
              const SizedBox(width: 8),
              IconButton(
                tooltip: 'Clear assignee',
                onPressed: _clearAssignee,
                icon: const Icon(Icons.close_rounded, size: 18),
              ),
            ],
          ],
        ),
        if (options.isNotEmpty) ...[
          const SizedBox(height: 8),
          Text(
            'Assign to',
            style: Theme.of(context).textTheme.labelSmall?.copyWith(
                  color: palette.muted,
                  fontWeight: FontWeight.w700,
                ),
          ),
          const SizedBox(height: 6),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final option in options)
                ChoiceChip(
                  label: Text(option),
                  selected: selected.toLowerCase() == option.toLowerCase(),
                  onSelected: (_) => _selectAssignee(option),
                ),
            ],
          ),
        ],
      ],
    );
  }

  Widget _buildComposerCard(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: palette.elevatedPanel,
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: palette.line.withValues(alpha: 0.72)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Create a scheduled chat',
            style: Theme.of(context).textTheme.titleMedium?.copyWith(
                  color: palette.text,
                  fontWeight: FontWeight.w800,
                ),
          ),
          const SizedBox(height: 12),
          TextField(
            controller: _titleController,
            decoration: const InputDecoration(
              labelText: 'Title',
              hintText: 'e.g. Morning project check-in',
            ),
          ),
          const SizedBox(height: 10),
          _buildAssigneePicker(context),
          const SizedBox(height: 10),
          TextField(
            controller: _promptController,
            minLines: 4,
            maxLines: 8,
            decoration: const InputDecoration(
              labelText: 'Prompt',
              alignLabelWithHint: true,
              hintText: 'What should TasteCode do when this chat starts?',
            ),
          ),
          const SizedBox(height: 12),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              OutlinedButton.icon(
                onPressed: _pickDate,
                icon: const Icon(Icons.calendar_month_rounded, size: 18),
                label: Text(MaterialLocalizations.of(context).formatMediumDate(
                  _scheduledAt,
                )),
              ),
              OutlinedButton.icon(
                onPressed: _pickTime,
                icon: const Icon(Icons.schedule_rounded, size: 18),
                label: Text(MaterialLocalizations.of(context).formatTimeOfDay(
                  TimeOfDay.fromDateTime(_scheduledAt),
                )),
              ),
              FilledButton.icon(
                onPressed: _saving ? null : _save,
                icon: _saving
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.add_task_rounded, size: 18),
                label: const Text('Schedule chat'),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _ScheduledEmptyState extends StatelessWidget {
  const _ScheduledEmptyState({required this.onUseExample});

  final VoidCallback onUseExample;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(
        color: palette.elevatedPanel.withValues(alpha: 0.72),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: palette.line),
      ),
      child: Column(
        children: [
          Icon(Icons.event_available_rounded, color: palette.muted, size: 32),
          const SizedBox(height: 8),
          Text(
            'No scheduled chats yet',
            style: Theme.of(context).textTheme.titleMedium?.copyWith(
                  color: palette.text,
                  fontWeight: FontWeight.w800,
                ),
          ),
          const SizedBox(height: 6),
          Text(
            'Schedule a prompt and TasteCode will create a new chat when it is due.',
            textAlign: TextAlign.center,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: palette.muted,
                ),
          ),
          const SizedBox(height: 12),
          TextButton.icon(
            onPressed: onUseExample,
            icon: const Icon(Icons.auto_awesome_rounded, size: 18),
            label: const Text('Use example'),
          ),
        ],
      ),
    );
  }
}

class _ScheduledChatTaskTile extends StatelessWidget {
  const _ScheduledChatTaskTile({
    super.key,
    required this.task,
    required this.onToggle,
    required this.onDelete,
  });

  final ScheduledChatTask task;
  final VoidCallback onToggle;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final statusColor = task.triggered
        ? palette.green
        : task.due
            ? palette.yellow
            : task.enabled
                ? palette.blue
                : palette.muted;
    final status = task.triggered
        ? 'Created ${_formatScheduledDateTime(context, task.createdAt ?? task.scheduledAt)}'
        : task.due
            ? 'Due now'
            : task.enabled
                ? 'Scheduled ${_formatScheduledDateTime(context, task.scheduledAt)}'
                : 'Disabled';
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: palette.elevatedPanel,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: palette.line.withValues(alpha: 0.72)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.schedule_send_rounded, color: statusColor, size: 20),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  task.title.trim().isEmpty ? 'Scheduled chat' : task.title,
                  style: Theme.of(context).textTheme.titleSmall?.copyWith(
                        color: palette.text,
                        fontWeight: FontWeight.w800,
                      ),
                ),
                const SizedBox(height: 4),
                Text(
                  status,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                        color: statusColor,
                        fontWeight: FontWeight.w700,
                      ),
                ),
                if (task.assignee.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Text(
                    'Assignee: ${task.assignee}',
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: palette.muted,
                        ),
                  ),
                ],
                const SizedBox(height: 8),
                Text(
                  task.prompt,
                  maxLines: 3,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                        color: palette.text,
                        height: 1.3,
                      ),
                ),
              ],
            ),
          ),
          const SizedBox(width: 8),
          IconButton(
            tooltip: task.enabled ? 'Disable' : 'Enable',
            onPressed: task.triggered ? null : onToggle,
            icon: Icon(
              task.enabled ? Icons.toggle_on_rounded : Icons.toggle_off_rounded,
            ),
          ),
          IconButton(
            tooltip: 'Delete',
            onPressed: onDelete,
            icon: const Icon(Icons.delete_outline_rounded),
          ),
        ],
      ),
    );
  }
}

String _formatScheduledDateTime(BuildContext context, DateTime value) {
  final localizations = MaterialLocalizations.of(context);
  return '${localizations.formatMediumDate(value)} ${localizations.formatTimeOfDay(TimeOfDay.fromDateTime(value))}';
}
