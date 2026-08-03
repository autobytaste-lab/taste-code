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
    this.targetRequirement = '',
    this.loopEnabled = false,
    this.loopStopAt,
    this.loopIntervalMinutes = 240,
    this.runCount = 0,
    this.lastRunAt,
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
      targetRequirement: _scheduledString(json['targetRequirement']),
      loopEnabled: json['loopEnabled'] == true,
      loopStopAt: DateTime.tryParse(_scheduledString(json['loopStopAt'])),
      loopIntervalMinutes: _scheduledInt(json['loopIntervalMinutes'], 240),
      runCount: _scheduledInt(json['runCount'], 0),
      lastRunAt: DateTime.tryParse(_scheduledString(json['lastRunAt'])),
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
  final String targetRequirement;
  final bool loopEnabled;
  final DateTime? loopStopAt;
  final int loopIntervalMinutes;
  final int runCount;
  final DateTime? lastRunAt;
  final bool enabled;
  final bool triggered;
  final String createdChatId;
  final DateTime? createdAt;

  bool get pending => enabled && (loopEnabled || !triggered);

  bool get loopExpired {
    final stopAt = loopStopAt;
    return loopEnabled && stopAt != null && !DateTime.now().isBefore(stopAt);
  }

  DateTime get nextRunAt {
    if (!loopEnabled || lastRunAt == null) return scheduledAt;
    final interval = Duration(minutes: loopIntervalMinutes.clamp(15, 10080));
    return lastRunAt!.add(interval);
  }

  bool get due => pending && !loopExpired && !nextRunAt.isAfter(DateTime.now());

  ScheduledChatTask copyWith({
    String? title,
    String? prompt,
    String? assignee,
    DateTime? scheduledAt,
    String? workspacePath,
    String? targetRequirement,
    bool? loopEnabled,
    DateTime? loopStopAt,
    int? loopIntervalMinutes,
    int? runCount,
    DateTime? lastRunAt,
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
      targetRequirement: targetRequirement ?? this.targetRequirement,
      loopEnabled: loopEnabled ?? this.loopEnabled,
      loopStopAt: loopStopAt ?? this.loopStopAt,
      loopIntervalMinutes: loopIntervalMinutes ?? this.loopIntervalMinutes,
      runCount: runCount ?? this.runCount,
      lastRunAt: lastRunAt ?? this.lastRunAt,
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
        'targetRequirement': targetRequirement,
        'loopEnabled': loopEnabled,
        'loopStopAt': loopStopAt?.toIso8601String() ?? '',
        'loopIntervalMinutes': loopIntervalMinutes,
        'runCount': runCount,
        'lastRunAt': lastRunAt?.toIso8601String() ?? '',
        'enabled': enabled,
        'triggered': triggered,
        'createdChatId': createdChatId,
        'createdAt': createdAt?.toIso8601String() ?? '',
      };
}

String _scheduledString(Object? value) => value?.toString().trim() ?? '';

int _scheduledInt(Object? value, int fallback) {
  if (value is num) return value.toInt();
  return int.tryParse(_scheduledString(value)) ?? fallback;
}

String _scheduledTaskPrompt(ScheduledChatTask task) {
  final buffer = StringBuffer();
  final assignee = task.assignee.trim();
  final workspace = task.workspacePath.trim();
  final target = task.targetRequirement.trim();
  if (assignee.isNotEmpty) {
    buffer.writeln('Assigned to: $assignee');
    buffer.writeln();
  }
  if (workspace.isNotEmpty) {
    buffer.writeln('Workspace: $workspace');
  }
  if (target.isNotEmpty) {
    buffer.writeln('Target requirement/task: $target');
  }
  if (task.loopEnabled) {
    buffer.writeln('Autonomous scheduled loop: enabled');
    if (task.loopStopAt != null) {
      buffer.writeln('Stop loop at: ${task.loopStopAt!.toIso8601String()}');
    }
    buffer.writeln('Loop run number: ${task.runCount + 1}');
    buffer.writeln(
        'Loop interval minutes: ${task.loopIntervalMinutes.clamp(15, 10080)}');
    buffer.writeln();
    buffer.writeln(
        'Operate as an autonomous product-building loop. First inspect the workspace and current plan, then brainstorm the next highest-impact feature or fix, implement it end to end, run relevant checks, summarize what changed, and decide the next task for the following loop. Stop expanding scope once the target requirement is complete or the stop time is reached.');
  }
  if (buffer.isNotEmpty) {
    buffer.writeln();
  }
  buffer.write(task.prompt);
  return buffer.toString();
}

class ScheduledChatAssigneeOption {
  const ScheduledChatAssigneeOption({
    required this.value,
    required this.label,
    this.subtitle = '',
    this.group = '',
    this.icon = Icons.smart_toy_outlined,
  });

  final String value;
  final String label;
  final String subtitle;
  final String group;
  final IconData icon;
}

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
          .where(
            (task) =>
                task.id.isNotEmpty &&
                (task.prompt.isNotEmpty || task.targetRequirement.isNotEmpty),
          )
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
      if (a.loopExpired != b.loopExpired) {
        return a.loopExpired ? 1 : -1;
      }
      if (a.triggered != b.triggered) {
        return a.triggered ? 1 : -1;
      }
      return a.nextRunAt.compareTo(b.nextRunAt);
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

  ScheduledChatTask _taskAfterRun(
    ScheduledChatTask task, {
    required String chatId,
    required DateTime now,
    bool force = false,
  }) {
    final updated = task.copyWith(
      triggered: !task.loopEnabled,
      createdChatId: chatId,
      createdAt: task.createdAt ?? now,
      lastRunAt: now,
      runCount: task.runCount + 1,
    );
    final loopFinished = updated.loopEnabled && updated.loopExpired;
    return updated.copyWith(enabled: loopFinished ? false : updated.enabled);
  }

  Future<void> _runScheduledChatTaskNow(ScheduledChatTask task) async {
    final index = _scheduledChatTasks.indexWhere(
      (candidate) => candidate.id == task.id,
    );
    if (index == -1) return;
    final tasks = List<ScheduledChatTask>.from(_scheduledChatTasks);
    final chatId = _runScheduledChatTask(tasks[index], force: true);
    tasks[index] = _taskAfterRun(
      tasks[index],
      chatId: chatId,
      now: DateTime.now(),
      force: true,
    );
    _setHomeState(() {
      _scheduledChatTasks = _sortScheduledChatTasks(tasks);
    });
    await _persistScheduledChatTasks(tasks);
  }

  Future<void> _runDueScheduledChatTasks() async {
    final dueTasks = _scheduledChatTasks.where((task) => task.due).toList();
    if (dueTasks.isEmpty) return;

    final tasks = List<ScheduledChatTask>.from(_scheduledChatTasks);
    for (final task in dueTasks) {
      final index = tasks.indexWhere((candidate) => candidate.id == task.id);
      if (index == -1 || !tasks[index].due) continue;
      final chatId = _runScheduledChatTask(tasks[index]);
      tasks[index] = _taskAfterRun(
        tasks[index],
        chatId: chatId,
        now: DateTime.now(),
      );
      _setHomeState(() {
        _scheduledChatTasks = _sortScheduledChatTasks(tasks);
      });
      await _persistScheduledChatTasks(tasks);
    }
  }

  String _runScheduledChatTask(ScheduledChatTask task, {bool force = false}) {
    final workspace = task.workspacePath.trim();
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _schedulePageVisible = false;
      _selectedSkill = null;
      if (workspace.isNotEmpty && workspace != _activeWorkspacePath) {
        _activeWorkspacePath = workspace;
      }
      _createFreshLocalChat(activate: true);
      _workspaceTodos = const [];
    });
    final chatId = _activeChat.id;
    if (workspace.isNotEmpty) {
      unawaited(_loadWorkspacePanels());
    }
    final displayTitle = task.title.trim().isEmpty
        ? (task.loopEnabled ? 'Autonomous scheduled loop' : 'Scheduled chat')
        : task.title;
    unawaited(_submitPrompt(
      _scheduledTaskPrompt(task),
      displayText: force ? '$displayTitle — run now' : displayTitle,
    ));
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
      onRunNow: _runScheduledChatTaskNow,
      onRunDueNow: _runDueScheduledChatTasks,
      onClose: _closeScheduledChatTasksPage,
    );
  }

  List<ScheduledChatAssigneeOption> _scheduledChatAssigneeOptions() {
    final options = <ScheduledChatAssigneeOption>[];
    void addOption(
      String value, {
      String? label,
      String subtitle = '',
      String group = '',
      IconData icon = Icons.smart_toy_outlined,
    }) {
      final trimmed = value.trim();
      if (trimmed.isEmpty) return;
      final alreadyAdded = options.any(
        (option) => option.value.toLowerCase() == trimmed.toLowerCase(),
      );
      if (alreadyAdded) return;
      options.add(ScheduledChatAssigneeOption(
        value: trimmed,
        label: label?.trim().isNotEmpty == true ? label!.trim() : trimmed,
        subtitle: subtitle.trim(),
        group: group.trim(),
        icon: icon,
      ));
    }

    addOption(
      'TasteCode agent',
      subtitle: 'Default routing for the scheduled chat',
      group: 'Default',
      icon: Icons.auto_awesome_rounded,
    );
    final settings = _settings?.workspace.settings;
    if (settings != null) {
      for (final option in _scheduledChatAgentBrainOptions(settings)) {
        addOption(
          option.value,
          label: option.label,
          subtitle: option.subtitle,
          group: option.group,
          icon: option.icon,
        );
      }
    }
    final workforce = _activeChat.activeAssistant?.workforce;
    if (workforce != null && !workforce.isEmpty) {
      for (final team in workforce.teams) {
        for (final agent in team.agents) {
          addOption(
            agent.displayName,
            subtitle: agent.responsibility,
            group: team.displayName.isEmpty
                ? 'Current workforce'
                : team.displayName,
            icon: Icons.groups_2_rounded,
          );
          if (agent.responsibility.trim().isNotEmpty) {
            addOption(
              agent.responsibility,
              subtitle: agent.displayName,
              group: team.displayName.isEmpty
                  ? 'Current workforce'
                  : team.displayName,
              icon: Icons.assignment_ind_rounded,
            );
          }
        }
      }
      for (final agent in workforce.agents) {
        addOption(
          agent.displayName,
          subtitle: agent.responsibility,
          group: 'Current workforce',
          icon: Icons.groups_2_rounded,
        );
        if (agent.responsibility.trim().isNotEmpty) {
          addOption(
            agent.responsibility,
            subtitle: agent.displayName,
            group: 'Current workforce',
            icon: Icons.assignment_ind_rounded,
          );
        }
      }
    }
    for (final task in _scheduledChatTasks) {
      addOption(
        task.assignee,
        subtitle: 'Used by an existing scheduled task',
        group: 'Recent scheduled tasks',
        icon: Icons.history_rounded,
      );
    }
    return options;
  }

  List<ScheduledChatAssigneeOption> _scheduledChatAgentBrainOptions(
    WorkspaceSettingsBody settings,
  ) {
    final parsed = _providerDraftsFromSettings(
      settings,
      _settings?.workspace.secrets ?? const <String, SettingsSecretState>{},
    );
    final roleDrafts = _agentRoleDraftsFromRouting(
      settings.agentModelRouting,
      models: parsed.models,
    );
    final modelById = {for (final model in parsed.models) model.id: model};
    final providerById = {
      for (final provider in parsed.providers) provider.id: provider
    };
    final options = <ScheduledChatAssigneeOption>[];
    for (final draft in roleDrafts) {
      if (draft.modelEntryIds.isEmpty) continue;
      final primary = modelById[draft.modelEntryIds.first];
      final provider =
          primary == null ? null : providerById[primary.providerId];
      final modelLabel = primary == null
          ? draft.modelEntryIds.first
          : '${provider?.label.trim().isNotEmpty == true ? provider!.label.trim() : primary.providerId} · ${primary.model}';
      final label = '${draft.label} agent brain';
      options.add(ScheduledChatAssigneeOption(
        value: label,
        label: label,
        subtitle:
            '$modelLabel${draft.modelEntryIds.length > 1 ? ' · ${draft.modelEntryIds.length - 1} fallback${draft.modelEntryIds.length == 2 ? '' : 's'}' : ''}',
        group: 'Agent Brains',
        icon: Icons.psychology_alt_rounded,
      ));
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
    required this.onRunNow,
    required this.onRunDueNow,
    required this.onClose,
  });

  final List<ScheduledChatTask> tasks;
  final String workspacePath;
  final List<ScheduledChatAssigneeOption> assigneeOptions;
  final Future<void> Function(ScheduledChatTask) onAdd;
  final Future<void> Function(ScheduledChatTask) onToggle;
  final Future<void> Function(ScheduledChatTask) onDelete;
  final Future<void> Function(ScheduledChatTask) onRunNow;
  final Future<void> Function() onRunDueNow;
  final VoidCallback onClose;

  @override
  State<_ScheduledChatTasksPage> createState() =>
      _ScheduledChatTasksPageState();
}

class _ScheduledChatTasksPageState extends State<_ScheduledChatTasksPage> {
  final _titleController = TextEditingController();
  final _promptController = TextEditingController();
  final _targetRequirementController = TextEditingController();
  final _workspacePathController = TextEditingController();
  final _assigneeController = TextEditingController();
  DateTime _scheduledAt = DateTime.now().add(const Duration(hours: 1));
  int _loopDays = 3;
  int _loopIntervalHours = 4;
  DateTime? _loopStopAt;
  bool _loopEnabled = false;
  bool _saving = false;

  @override
  void dispose() {
    _titleController.dispose();
    _promptController.dispose();
    _targetRequirementController.dispose();
    _workspacePathController.dispose();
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

  DateTime get _defaultLoopStopAt =>
      _scheduledAt.add(Duration(days: _loopDays.clamp(1, 30)));

  DateTime get _effectiveLoopStopAt => _loopStopAt ?? _defaultLoopStopAt;

  Future<void> _pickLoopStopDate() async {
    final current = _effectiveLoopStopAt;
    final picked = await showDatePicker(
      context: context,
      initialDate: current,
      firstDate: _scheduledAt,
      lastDate: DateTime.now().add(const Duration(days: 365)),
    );
    if (picked == null || !mounted) return;
    setState(() {
      _loopStopAt = DateTime(
        picked.year,
        picked.month,
        picked.day,
        current.hour,
        current.minute,
      );
    });
  }

  Future<void> _pickLoopStopTime() async {
    final current = _effectiveLoopStopAt;
    final picked = await showTimePicker(
      context: context,
      initialTime: TimeOfDay.fromDateTime(current),
    );
    if (picked == null || !mounted) return;
    setState(() {
      _loopStopAt = DateTime(
        current.year,
        current.month,
        current.day,
        picked.hour,
        picked.minute,
      );
    });
  }

  Future<void> _save() async {
    final prompt = _promptController.text.trim();
    final targetRequirement = _targetRequirementController.text.trim();
    if (prompt.isEmpty && targetRequirement.isEmpty) {
      showTasteCodeToast(
          context, 'Add a prompt or target requirement to schedule');
      return;
    }
    setState(() => _saving = true);
    final title = _titleController.text.trim();
    final loopWasEnabled = _loopEnabled;
    try {
      await widget.onAdd(
        ScheduledChatTask(
          id: 'scheduled-${DateTime.now().microsecondsSinceEpoch}',
          title: title.isEmpty ? 'Scheduled chat' : title,
          prompt: prompt.isEmpty
              ? 'Build toward the target requirement and keep improving the product end to end.'
              : prompt,
          assignee: _assigneeController.text.trim(),
          scheduledAt: _scheduledAt,
          workspacePath: normalizeWorkspacePath(
            _workspacePathController.text.trim().isEmpty
                ? widget.workspacePath
                : _workspacePathController.text.trim(),
          ),
          targetRequirement: targetRequirement,
          loopEnabled: _loopEnabled,
          loopStopAt: _loopEnabled ? _effectiveLoopStopAt : null,
          loopIntervalMinutes: _loopIntervalHours.clamp(1, 24) * 60,
        ),
      );
      if (!mounted) return;
      _titleController.clear();
      _promptController.clear();
      _targetRequirementController.clear();
      _workspacePathController.clear();
      _assigneeController.clear();
      setState(() {
        _scheduledAt = DateTime.now().add(const Duration(hours: 1));
        _loopEnabled = false;
        _loopDays = 3;
        _loopIntervalHours = 4;
        _loopStopAt = null;
        _saving = false;
      });
      showTasteCodeToast(
        context,
        loopWasEnabled ? 'Autonomous loop scheduled' : 'Scheduled chat created',
      );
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
                child: CustomScrollView(
                  slivers: [
                    SliverPadding(
                      padding: const EdgeInsets.fromLTRB(24, 20, 24, 28),
                      sliver: SliverList(
                        delegate: SliverChildListDelegate([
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
                        ]),
                      ),
                    ),
                    if (widget.tasks.isEmpty)
                      SliverPadding(
                        padding: const EdgeInsets.fromLTRB(24, 0, 24, 28),
                        sliver: SliverToBoxAdapter(
                          child: _ScheduledEmptyState(onUseExample: () {
                            _titleController.text =
                                'Build ecommerce website loop';
                            _targetRequirementController.text =
                                'Build a production-ready ecommerce website end to end';
                            _promptController.text =
                                'Inspect the workspace, brainstorm and choose the next most valuable ecommerce feature, implement it, test it, and summarize progress.';
                            _workspacePathController.text =
                                widget.workspacePath;
                            _assigneeController.text = 'TasteCode agent';
                            setState(() {
                              _scheduledAt = DateTime.now().add(
                                const Duration(minutes: 1),
                              );
                              _loopEnabled = true;
                              _loopDays = 3;
                              _loopIntervalHours = 4;
                              _loopStopAt = _scheduledAt.add(
                                const Duration(days: 3),
                              );
                            });
                          }),
                        ),
                      )
                    else
                      SliverPadding(
                        padding: const EdgeInsets.fromLTRB(24, 0, 24, 28),
                        sliver: SliverList.builder(
                          itemCount: widget.tasks.length,
                          itemBuilder: (context, index) {
                            final task = widget.tasks[index];
                            return _ScheduledChatTaskTile(
                              key: ValueKey(task.id),
                              task: task,
                              onToggle: () => unawaited(widget.onToggle(task)),
                              onRunNow: () => unawaited(widget.onRunNow(task)),
                              onDelete: () => unawaited(widget.onDelete(task)),
                            );
                          },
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
            'Assign to an Agent Brain or workforce agent',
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
                Tooltip(
                  message: option.subtitle.isEmpty
                      ? option.label
                      : '${option.label}\n${option.subtitle}',
                  child: ChoiceChip(
                    avatar: Icon(option.icon, size: 15),
                    label: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(option.label),
                        if (option.subtitle.isNotEmpty)
                          Text(
                            option.subtitle,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: Theme.of(context)
                                .textTheme
                                .labelSmall
                                ?.copyWith(
                                  color: palette.muted,
                                  fontSize: 10,
                                ),
                          ),
                      ],
                    ),
                    selected:
                        selected.toLowerCase() == option.value.toLowerCase(),
                    onSelected: (_) => _selectAssignee(option.value),
                  ),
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
              hintText: 'e.g. Build ecommerce website loop',
            ),
          ),
          const SizedBox(height: 10),
          TextField(
            controller: _workspacePathController,
            decoration: InputDecoration(
              labelText: 'Workspace',
              hintText: widget.workspacePath.isEmpty
                  ? '/path/to/project'
                  : widget.workspacePath,
              helperText:
                  'Where the agent should work for this scheduled chat.',
            ),
          ),
          const SizedBox(height: 10),
          TextField(
            controller: _targetRequirementController,
            minLines: 2,
            maxLines: 4,
            decoration: const InputDecoration(
              labelText: 'Target requirement / task',
              alignLabelWithHint: true,
              hintText: 'e.g. Build a complete ecommerce website',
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
              labelText: 'Prompt / loop instructions',
              alignLabelWithHint: true,
              hintText: 'What should TasteCode do when this chat starts?',
            ),
          ),
          const SizedBox(height: 12),
          SwitchListTile.adaptive(
            contentPadding: EdgeInsets.zero,
            value: _loopEnabled,
            onChanged: (value) => setState(() => _loopEnabled = value),
            title: const Text('Autonomous loop until stop time'),
            subtitle: const Text(
              'TasteCode will keep creating scheduled agent chats that brainstorm, build, test, and choose the next feature until the duration ends.',
            ),
          ),
          if (_loopEnabled) ...[
            const SizedBox(height: 8),
            Wrap(
              spacing: 12,
              runSpacing: 8,
              children: [
                SizedBox(
                  width: 180,
                  child: DropdownButtonFormField<int>(
                    initialValue: _loopDays,
                    decoration: const InputDecoration(labelText: 'Stop after'),
                    items: const [1, 2, 3, 5, 7, 14, 30]
                        .map(
                          (days) => DropdownMenuItem(
                            value: days,
                            child: Text('$days day${days == 1 ? '' : 's'}'),
                          ),
                        )
                        .toList(),
                    onChanged: (value) =>
                        setState(() => _loopDays = value ?? _loopDays),
                  ),
                ),
                SizedBox(
                  width: 220,
                  child: DropdownButtonFormField<int>(
                    initialValue: _loopIntervalHours,
                    decoration: const InputDecoration(labelText: 'Run every'),
                    items: const [1, 2, 4, 6, 8, 12, 24]
                        .map(
                          (hours) => DropdownMenuItem(
                            value: hours,
                            child: Text('$hours hour${hours == 1 ? '' : 's'}'),
                          ),
                        )
                        .toList(),
                    onChanged: (value) => setState(
                      () => _loopIntervalHours = value ?? _loopIntervalHours,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                OutlinedButton.icon(
                  onPressed: _pickLoopStopDate,
                  icon: const Icon(Icons.event_busy_rounded, size: 18),
                  label: Text(
                    'Stop ${MaterialLocalizations.of(context).formatMediumDate(_effectiveLoopStopAt)}',
                  ),
                ),
                OutlinedButton.icon(
                  onPressed: _pickLoopStopTime,
                  icon: const Icon(Icons.timer_off_rounded, size: 18),
                  label: Text(
                    MaterialLocalizations.of(context).formatTimeOfDay(
                      TimeOfDay.fromDateTime(_effectiveLoopStopAt),
                    ),
                  ),
                ),
                if (_loopStopAt != null)
                  TextButton(
                    onPressed: () => setState(() => _loopStopAt = null),
                    child: const Text('Use duration'),
                  ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              'Choose a duration or exact stop date/time. TasteCode will stop scheduling new loop runs when the stop time is reached.',
              style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: palette.muted,
                  ),
            ),
          ],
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
            'Schedule a prompt once, or run an autonomous loop that keeps brainstorming and building until its stop time.',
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
    required this.onRunNow,
    required this.onDelete,
  });

  final ScheduledChatTask task;
  final VoidCallback onToggle;
  final VoidCallback onRunNow;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final statusColor = task.loopExpired || !task.enabled
        ? palette.muted
        : task.due
            ? palette.yellow
            : task.loopEnabled
                ? palette.green
                : task.triggered
                    ? palette.green
                    : palette.blue;
    final status = task.loopEnabled
        ? task.loopExpired
            ? 'Loop finished after ${task.runCount} run${task.runCount == 1 ? '' : 's'}'
            : task.due
                ? 'Loop due now · ${task.runCount} run${task.runCount == 1 ? '' : 's'} completed'
                : task.enabled
                    ? 'Next loop ${_formatScheduledDateTime(context, task.nextRunAt)} · stops ${task.loopStopAt == null ? 'manually' : _formatScheduledDateTime(context, task.loopStopAt!)}'
                    : 'Loop disabled'
        : task.triggered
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
                if (task.loopEnabled) ...[
                  const SizedBox(height: 4),
                  Text(
                    'Autonomous loop: every ${task.loopIntervalMinutes ~/ 60}h · runs ${task.runCount}',
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: palette.muted,
                        ),
                  ),
                ],
                if (task.workspacePath.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Text(
                    'Workspace: ${task.workspacePath}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: palette.muted,
                        ),
                  ),
                ],
                if (task.targetRequirement.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Text(
                    'Target: ${task.targetRequirement}',
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: palette.muted,
                        ),
                  ),
                ],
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
            tooltip: 'Run now',
            onPressed: task.loopExpired ? null : onRunNow,
            icon: const Icon(Icons.play_circle_outline_rounded),
          ),
          IconButton(
            tooltip: task.enabled ? 'Disable' : 'Enable',
            onPressed: task.triggered && !task.loopEnabled ? null : onToggle,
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
