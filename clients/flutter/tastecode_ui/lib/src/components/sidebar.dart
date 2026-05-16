// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../tastecode_ui.dart';

class _ProjectSidebar extends StatelessWidget {
  const _ProjectSidebar({
    required this.projects,
    required this.standaloneChats,
    required this.historyByWorkspace,
    required this.expandedProjectPaths,
    required this.historyLoadingWorkspaces,
    required this.searchController,
    required this.searchFocusNode,
    required this.searchQuery,
    required this.onSearchChanged,
    required this.onNewChat,
    required this.onNewStandaloneChat,
    required this.onAddProject,
    required this.onOpenProject,
    required this.onRevealProject,
    required this.onCloseProject,
    required this.onToggleProjectHistory,
    required this.onOpenHistory,
    required this.onOpenStandaloneChat,
    required this.onArchiveHistory,
    required this.onArchiveAllHistory,
    required this.onOpenSettings,
    required this.onOpenProviderManager,
    required this.onOpenPlugins,
    required this.onRefresh,
    required this.settings,
    this.performanceProbe,
  });

  final List<SidebarProject> projects;
  final List<ProjectChatHistoryItem> standaloneChats;
  final Map<String, List<ProjectChatHistoryItem>> historyByWorkspace;
  final Set<String> expandedProjectPaths;
  final Set<String> historyLoadingWorkspaces;
  final TextEditingController searchController;
  final FocusNode searchFocusNode;
  final String searchQuery;
  final ValueChanged<String> onSearchChanged;
  final VoidCallback onNewChat;
  final VoidCallback onNewStandaloneChat;
  final VoidCallback onAddProject;
  final ValueChanged<SidebarProject> onOpenProject;
  final ValueChanged<SidebarProject> onRevealProject;
  final ValueChanged<SidebarProject> onCloseProject;
  final ValueChanged<SidebarProject> onToggleProjectHistory;
  final ValueChanged<ProjectChatHistoryItem> onOpenHistory;
  final ValueChanged<ProjectChatHistoryItem> onOpenStandaloneChat;
  final ValueChanged<ProjectChatHistoryItem> onArchiveHistory;
  final VoidCallback onArchiveAllHistory;
  final VoidCallback onOpenSettings;
  final VoidCallback onOpenProviderManager;
  final Future<void> Function() onOpenPlugins;
  final Future<void> Function() onRefresh;
  final RuntimeSettings? settings;
  final ChatPerformanceProbe? performanceProbe;

  @override
  Widget build(BuildContext context) {
    final totalHistoryCount = standaloneChats.length +
        historyByWorkspace.values.fold<int>(
          0,
          (total, history) => total + history.length,
        );
    performanceProbe?.recordSidebarBuild(
      projectCount: projects.length,
      historyCount: totalHistoryCount,
    );
    final query = searchQuery.trim().toLowerCase();
    final filteredStandaloneChats = query.isEmpty
        ? standaloneChats
        : standaloneChats.where((item) {
            return item.title.toLowerCase().contains(query) ||
                item.preview.toLowerCase().contains(query);
          }).toList();
    return Container(
      color: tcSidebarBackground,
      child: Column(
        children: [
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
              children: [
                _SidebarAction(
                  key: const ValueKey('sidebar-new-workspace-chat'),
                  icon: Icons.edit_square,
                  label: 'New chat',
                  onTap: onNewChat,
                ),
                _SidebarAction(
                  icon: Icons.search,
                  label: 'Search',
                  onTap: () => searchFocusNode.requestFocus(),
                ),
                _SidebarAction(
                  icon: Icons.grid_view_rounded,
                  label: 'Plugins',
                  onTap: () => unawaited(onOpenPlugins()),
                ),
                _SidebarAction(
                  icon: Icons.hub_outlined,
                  label: 'Provider Manager',
                  onTap: onOpenProviderManager,
                ),
                const SizedBox(height: 12),
                _SidebarSearchField(
                  controller: searchController,
                  focusNode: searchFocusNode,
                  onChanged: onSearchChanged,
                ),
                const SizedBox(height: 18),
                _SidebarSectionHeader(
                  title: 'Projects',
                  onRefresh: onRefresh,
                  onAdd: onAddProject,
                ),
                for (final project in projects) ...[
                  Builder(builder: (context) {
                    final projectPath = normalizeWorkspacePath(project.path);
                    final history = historyByWorkspace[projectPath] ?? const [];
                    final filteredHistory = query.isEmpty
                        ? history
                        : history.where((item) {
                            return item.title.toLowerCase().contains(query) ||
                                item.preview.toLowerCase().contains(query);
                          }).toList();
                    final expanded = expandedProjectPaths.contains(projectPath);
                    final loading =
                        historyLoadingWorkspaces.contains(projectPath);
                    return Column(
                      children: [
                        _ProjectRow(
                          project: project,
                          historyExpanded: expanded,
                          onTap: project.active
                              ? () => onToggleProjectHistory(project)
                              : () => onOpenProject(project),
                          onRevealInFinder: () => onRevealProject(project),
                          onCloseProject: () => onCloseProject(project),
                        ),
                        if (expanded)
                          _ProjectHistoryTree(
                            history: history,
                            filteredHistory: filteredHistory,
                            loading: loading,
                            onNewChat: onNewChat,
                            onOpenHistory: onOpenHistory,
                            onArchiveHistory: onArchiveHistory,
                            onArchiveAllHistory: onArchiveAllHistory,
                          ),
                      ],
                    );
                  }),
                ],
                const SizedBox(height: 12),
                _SidebarSectionHeader(
                  title: 'Standalone chats',
                  onAdd: onNewStandaloneChat,
                ),
                InkWell(
                  key: const ValueKey('sidebar-new-standalone-chat'),
                  borderRadius: BorderRadius.circular(10),
                  onTap: onNewStandaloneChat,
                  child: const Padding(
                    padding: EdgeInsets.symmetric(horizontal: 6, vertical: 8),
                    child: Row(
                      children: [
                        Icon(Icons.add_comment_outlined,
                            size: 17, color: tcMuted),
                        SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            'Create standalone chat',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(color: tcMuted, fontSize: 13),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                if (filteredStandaloneChats.isNotEmpty) ...[
                  const SizedBox(height: 6),
                  for (final item in filteredStandaloneChats)
                    _StandaloneChatRow(
                      item: item,
                      onTap: onOpenStandaloneChat,
                    ),
                ] else if (standaloneChats.isNotEmpty)
                  const Padding(
                    padding: EdgeInsets.symmetric(horizontal: 6, vertical: 6),
                    child: Align(
                      alignment: Alignment.centerLeft,
                      child: Text(
                        'No matching chats.',
                        style: TextStyle(color: tcMuted, fontSize: 13),
                      ),
                    ),
                  ),
              ],
            ),
          ),
          _SettingsFooter(
            settings: settings,
            onOpenSettings: onOpenSettings,
          ),
        ],
      ),
    );
  }
}

class _StandaloneChatRow extends StatelessWidget {
  const _StandaloneChatRow({
    required this.item,
    required this.onTap,
  });

  final ProjectChatHistoryItem item;
  final ValueChanged<ProjectChatHistoryItem> onTap;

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
              active ? Icons.chat_bubble : Icons.chat_bubble_outline,
              size: 16,
              color: active ? tcYellow : tcMuted,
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
                      color: active ? tcYellow : tcText,
                      fontSize: 13,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                  if (item.preview.trim().isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Text(
                      item.preview,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: tcMuted, fontSize: 12),
                    ),
                  ],
                  _ConversationStatusLine(item: item),
                ],
              ),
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
            const SizedBox(
              width: 11,
              height: 11,
              child: CircularProgressIndicator(
                strokeWidth: 1.8,
                color: tcYellow,
                backgroundColor: Color(0x223b4352),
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
    return tcYellow;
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

class _SettingsFooter extends StatelessWidget {
  const _SettingsFooter({
    required this.settings,
    required this.onOpenSettings,
  });

  final RuntimeSettings? settings;
  final VoidCallback onOpenSettings;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onOpenSettings,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 14),
          child: Row(
            children: [
              const Icon(Icons.settings_outlined, size: 18, color: tcText),
              const SizedBox(width: 8),
              const Expanded(
                child: Text(
                  'Settings',
                  style: TextStyle(color: tcText, fontWeight: tcAppFontWeight),
                ),
              ),
              Text(
                settings == null
                    ? 'Load'
                    : permissionModeLabel(settings!.permissionMode),
                style: const TextStyle(color: tcMuted, fontSize: 12),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SettingsSection extends StatelessWidget {
  const _SettingsSection({required this.title, required this.child});

  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) => Container(
        margin: const EdgeInsets.only(bottom: 14),
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: const Color(0xff181818),
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: const Color(0xff2a2a2d)),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              title,
              style: const TextStyle(
                color: tcText,
                fontSize: 13,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(height: 10),
            child,
          ],
        ),
      );
}

enum _SettingsDialogSection { all, tailscale }

class _SettingsDialog extends StatefulWidget {
  const _SettingsDialog({
    required this.settings,
    required this.permissionMode,
    required this.onReload,
    required this.onFetchTailnetStatus,
    required this.onFetchTailnetDevices,
    required this.onFetchTailnetUsers,
    required this.onFetchTailnetPolicyPreview,
    required this.onFetchSessionPersistence,
    required this.onRunSessionPersistenceAction,
    required this.onSaveRawSettings,
    required this.onSaveWorkspaceSettings,
    this.embedded = false,
    this.initialSection = _SettingsDialogSection.all,
  });

  final RuntimeSettings? settings;
  final String permissionMode;
  final Future<RuntimeSettings?> Function() onReload;
  final Future<TailnetRuntimeStatus> Function() onFetchTailnetStatus;
  final Future<List<TailnetDevice>> Function() onFetchTailnetDevices;
  final Future<List<TailnetUser>> Function() onFetchTailnetUsers;
  final Future<TailnetPolicyPreview> Function() onFetchTailnetPolicyPreview;
  final Future<SessionPersistenceStatus> Function() onFetchSessionPersistence;
  final Future<SessionPersistenceActionResult> Function(String)
      onRunSessionPersistenceAction;
  final Future<void> Function(String, String) onSaveRawSettings;
  final Future<void> Function(WorkspaceSettingsPatch) onSaveWorkspaceSettings;
  final bool embedded;
  final _SettingsDialogSection initialSection;

  @override
  State<_SettingsDialog> createState() => _SettingsDialogState();
}

class _SettingsDialogState extends State<_SettingsDialog> {
  final Map<String, TextEditingController> _fieldControllers = {};
  final _settingsScrollController = ScrollController();
  final _teamLaneCountController = TextEditingController();
  final _teamTimeoutController = TextEditingController();
  final _teamProviderController = TextEditingController();
  final _teamModelController = TextEditingController();
  final _teamBaseUrlController = TextEditingController();
  final _teamResponsibilityController = TextEditingController();
  final _teamComplexityController = TextEditingController();
  final _monitorCoordinatorController = TextEditingController();
  final _monitorRuntimeIdController = TextEditingController();
  final _monitorNameController = TextEditingController();
  final _monitorSnapshotIntervalController = TextEditingController();
  final _monitorQueueSizeController = TextEditingController();
  final _tailscaleHostnameController = TextEditingController();
  final _tailscaleStateDirController = TextEditingController();
  final _tailscaleClientIdController = TextEditingController();
  final _tailscaleTagsController = TextEditingController();
  final _tailscaleListenPortController = TextEditingController();
  final _tailscaleAdminTailnetController = TextEditingController();
  final _tailscaleAdminOAuthClientIdController = TextEditingController();
  final _tailscaleAdminScopesController = TextEditingController();
  final Map<String, Map<String, dynamic>> _settingsForms = {};
  final Map<String, String> _settingsPaths = {};
  String _settingsScope = _settingsScopeUser;
  bool _saving = false;
  bool _structuredDirty = false;
  bool _teamIsolateWorkspace = true;
  String _teamPrivacy = 'allow_cloud';
  bool _monitorEnabled = false;
  bool _tailscaleEnabled = false;
  bool _tailscaleEphemeral = true;
  bool _tailscaleServeRuntimeAPI = true;
  bool _tailscaleServeMonitor = false;
  bool _tailscaleAllowFunnel = false;
  bool _tailscaleAdminEnabled = false;
  TailnetRuntimeStatus? _tailnetStatus;
  List<TailnetDevice> _tailnetDevices = const [];
  List<TailnetUser> _tailnetUsers = const [];
  TailnetPolicyPreview? _tailnetPolicyPreview;
  SessionPersistenceStatus? _sessionPersistenceStatus;
  SessionPersistenceActionResult? _sessionPersistenceLastResult;
  bool _tailnetStatusLoading = false;
  bool _tailnetInventoryLoading = false;
  bool _tailnetPolicyLoading = false;
  bool _sessionPersistenceLoading = false;
  bool _sessionPersistenceRunning = false;
  String? _tailnetError;
  String? _sessionPersistenceError;
  String? _error;

  Map<String, dynamic> get _settingsForm =>
      _settingsForms.putIfAbsent(_settingsScope, () => <String, dynamic>{});

  set _settingsForm(Map<String, dynamic> value) {
    _settingsForms[_settingsScope] = value;
  }

  String get _settingsPath => _settingsPaths[_settingsScope] ?? '';

  @override
  void initState() {
    super.initState();
    _replaceSettingsForm(widget.settings);
    if (widget.initialSection == _SettingsDialogSection.all) {
      unawaited(_refreshSessionPersistenceStatus());
    }
  }

  @override
  void dispose() {
    _settingsScrollController.dispose();
    _teamLaneCountController.dispose();
    _teamTimeoutController.dispose();
    _teamProviderController.dispose();
    _teamModelController.dispose();
    _teamBaseUrlController.dispose();
    _teamResponsibilityController.dispose();
    _teamComplexityController.dispose();
    _monitorCoordinatorController.dispose();
    _monitorRuntimeIdController.dispose();
    _monitorNameController.dispose();
    _monitorSnapshotIntervalController.dispose();
    _monitorQueueSizeController.dispose();
    _tailscaleHostnameController.dispose();
    _tailscaleStateDirController.dispose();
    _tailscaleClientIdController.dispose();
    _tailscaleTagsController.dispose();
    _tailscaleListenPortController.dispose();
    _tailscaleAdminTailnetController.dispose();
    _tailscaleAdminOAuthClientIdController.dispose();
    _tailscaleAdminScopesController.dispose();
    _disposeFieldControllers();
    super.dispose();
  }

  void _replaceSettingsForm(RuntimeSettings? settings) {
    _disposeFieldControllers();
    _settingsPaths
      ..clear()
      ..[_settingsScopeUser] = settings?.userSettingsPath.trim() ?? ''
      ..[_settingsScopeProject] = settings?.projectSettingsPath.trim() ??
          settings?.settingsPath.trim() ??
          '';
    _settingsForms
      ..clear()
      ..[_settingsScopeUser] = _settingsMapFromSettings(
        settings,
        widget.permissionMode,
        scope: _settingsScopeUser,
      )
      ..[_settingsScopeProject] = _settingsMapFromSettings(
        settings,
        widget.permissionMode,
        scope: _settingsScopeProject,
      );
    if (_settingsScope != _settingsScopeUser &&
        _settingsScope != _settingsScopeProject) {
      _settingsScope = _settingsScopeUser;
    }
    final workspace =
        settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final team = workspace.teamAgent;
    _teamLaneCountController.text = '${team.laneCount}';
    _teamTimeoutController.text = '${team.timeoutSeconds}';
    _teamProviderController.text = team.defaultProvider;
    _teamModelController.text = team.defaultModel;
    _teamBaseUrlController.text = team.defaultBaseURL;
    _teamResponsibilityController.text = team.defaultResponsibility;
    _teamComplexityController.text = team.defaultComplexity;
    _teamIsolateWorkspace = team.isolateWorkspace;
    _teamPrivacy = const {'local_only', 'allow_cloud', 'cloud_preferred'}
            .contains(team.privacy)
        ? team.privacy
        : 'allow_cloud';
    final monitor = workspace.monitor;
    _monitorEnabled = monitor.enabled;
    _monitorCoordinatorController.text = monitor.coordinatorURL;
    _monitorRuntimeIdController.text = monitor.runtimeID;
    _monitorNameController.text = monitor.name;
    _monitorSnapshotIntervalController.text = '${monitor.snapshotIntervalMs}';
    _monitorQueueSizeController.text = '${monitor.queueSize}';
    final tailscale = workspace.tailscale;
    _tailscaleEnabled = tailscale.enabled;
    _tailscaleHostnameController.text = tailscale.hostname;
    _tailscaleStateDirController.text = tailscale.stateDir;
    _tailscaleClientIdController.text = tailscale.clientID;
    _tailscaleEphemeral = tailscale.ephemeral;
    _tailscaleTagsController.text = tailscale.tags.join(', ');
    _tailscaleServeRuntimeAPI = tailscale.serveRuntimeAPI;
    _tailscaleServeMonitor = tailscale.serveMonitor;
    _tailscaleAllowFunnel = tailscale.allowFunnel;
    _tailscaleListenPortController.text = '${tailscale.listenPort}';
    _tailscaleAdminEnabled = tailscale.adminAPI.enabled;
    _tailscaleAdminTailnetController.text = tailscale.adminAPI.tailnet;
    _tailscaleAdminOAuthClientIdController.text =
        tailscale.adminAPI.oauthClientID;
    _tailscaleAdminScopesController.text = tailscale.adminAPI.scopes.join(', ');
    _structuredDirty = false;
  }

  void _disposeFieldControllers() {
    for (final controller in _fieldControllers.values) {
      controller.dispose();
    }
    _fieldControllers.clear();
  }

  TextEditingController _controllerFor(List<Object> path, Object? value) {
    final key = _settingsControllerKey(path);
    return _fieldControllers.putIfAbsent(
      key,
      () => TextEditingController(text: value?.toString() ?? ''),
    );
  }

  dynamic _valueAtPath(List<Object> path) {
    dynamic current = _settingsForm;
    for (final segment in path) {
      if (segment is String && current is Map<String, dynamic>) {
        current = current[segment];
      } else if (segment is int &&
          current is List &&
          segment < current.length) {
        current = current[segment];
      } else {
        return null;
      }
    }
    return current;
  }

  void _setValueAtPath(List<Object> path, dynamic value) {
    final parent = _valueAtPath(path.sublist(0, path.length - 1));
    final last = path.last;
    if (last is String && parent is Map<String, dynamic>) {
      parent[last] = value;
    } else if (last is int && parent is List && last < parent.length) {
      parent[last] = value;
    }
  }

  Map<String, dynamic>? _collectSettingsForm() {
    try {
      final collected = _collectSettingsValue(_settingsForm, const []);
      if (collected is! Map<String, dynamic>) {
        throw const FormatException('settings must be a JSON object');
      }
      setState(() {
        _settingsForm = collected;
        _error = null;
      });
      return collected;
    } catch (error) {
      setState(() {
        _error = error.toString();
      });
      return null;
    }
  }

  dynamic _collectSettingsValue(dynamic value, List<Object> path) {
    if (value is Map<String, dynamic>) {
      return <String, dynamic>{
        for (final entry in value.entries)
          entry.key: _collectSettingsValue(entry.value, [...path, entry.key]),
      };
    }
    if (value is List) {
      return [
        for (var index = 0; index < value.length; index++)
          _collectSettingsValue(value[index], [...path, index]),
      ];
    }
    if (value is bool) return value;
    final controller = _fieldControllers[_settingsControllerKey(path)];
    if (value is num) {
      final raw = controller?.text.trim() ?? '$value';
      if (raw.isEmpty) {
        throw FormatException('${_settingsPathLabel(path)} must be a number');
      }
      if (value is int) {
        final parsed = int.tryParse(raw);
        if (parsed == null) {
          throw FormatException(
              '${_settingsPathLabel(path)} must be an integer');
        }
        return parsed;
      }
      final parsed = double.tryParse(raw);
      if (parsed == null) {
        throw FormatException('${_settingsPathLabel(path)} must be a number');
      }
      return parsed;
    }
    return controller?.text ?? (value?.toString() ?? '');
  }

  bool _materializeForStructureEdit() {
    final collected = _collectSettingsForm();
    if (collected == null) return false;
    _disposeFieldControllers();
    _settingsForm = collected;
    return true;
  }

  Future<void> _saveStructuredSettings() async {
    final laneCount = int.tryParse(_teamLaneCountController.text.trim());
    final timeout = int.tryParse(_teamTimeoutController.text.trim());
    final snapshot =
        int.tryParse(_monitorSnapshotIntervalController.text.trim());
    final queue = int.tryParse(_monitorQueueSizeController.text.trim());
    final tailnetPort =
        int.tryParse(_tailscaleListenPortController.text.trim());
    if (laneCount == null || laneCount <= 0) {
      setState(
          () => _error = 'Team agent lane count must be a positive integer.');
      return;
    }
    if (timeout == null || timeout <= 0) {
      setState(() => _error = 'Team agent timeout must be a positive integer.');
      return;
    }
    if (snapshot == null || snapshot < 0) {
      setState(() => _error =
          'Monitor snapshot interval must be zero or a positive integer.');
      return;
    }
    if (queue == null || queue < 0) {
      setState(() =>
          _error = 'Monitor queue size must be zero or a positive integer.');
      return;
    }
    if (tailnetPort == null || tailnetPort <= 0 || tailnetPort > 65535) {
      setState(() =>
          _error = 'Tailscale listen port must be an integer from 1 to 65535.');
      return;
    }
    final current =
        widget.settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final body = WorkspaceSettingsBody(
      teamAgent: TeamAgentSettings(
        laneCount: laneCount,
        isolateWorkspace: _teamIsolateWorkspace,
        privacy: _teamPrivacy,
        timeoutSeconds: timeout,
        defaultProvider: _teamProviderController.text.trim(),
        defaultModel: _teamModelController.text.trim(),
        defaultBaseURL: _teamBaseUrlController.text.trim(),
        defaultResponsibility: _teamResponsibilityController.text.trim(),
        defaultComplexity: _teamComplexityController.text.trim(),
      ),
      monitor: MonitorSettingsView(
        enabled: _monitorEnabled,
        coordinatorURL: _monitorCoordinatorController.text.trim(),
        runtimeID: _monitorRuntimeIdController.text.trim(),
        name: _monitorNameController.text.trim(),
        labels: current.monitor.labels,
        snapshotIntervalMs: snapshot,
        queueSize: queue,
      ),
      tailscale: TailscaleSettingsView(
        enabled: _tailscaleEnabled,
        hostname: _tailscaleHostnameController.text.trim(),
        stateDir: _tailscaleStateDirController.text.trim(),
        clientID: _tailscaleClientIdController.text.trim(),
        ephemeral: _tailscaleEphemeral,
        tags: _splitSettingsList(_tailscaleTagsController.text),
        serveRuntimeAPI: _tailscaleServeRuntimeAPI,
        serveMonitor: _tailscaleServeMonitor,
        listenPort: tailnetPort,
        allowFunnel: _tailscaleAllowFunnel,
        adminAPI: TailscaleAdminSettingsView(
          enabled: _tailscaleAdminEnabled,
          tailnet: _tailscaleAdminTailnetController.text.trim(),
          oauthClientID: _tailscaleAdminOAuthClientIdController.text.trim(),
          scopes: _splitSettingsList(_tailscaleAdminScopesController.text),
        ),
      ),
      agentModelRouting: current.agentModelRouting,
      providers: current.providers,
      models: current.models,
      performance: current.performance,
    );
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await widget
          .onSaveWorkspaceSettings(WorkspaceSettingsPatch(settings: body));
      if (mounted) {
        setState(() => _structuredDirty = false);
      }
    } catch (error) {
      if (mounted) {
        setState(() => _error = error.toString());
      }
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  Future<void> _saveProviderSettings(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
  ) async {
    final current =
        widget.settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final body = WorkspaceSettingsBody(
      teamAgent: current.teamAgent,
      monitor: current.monitor,
      tailscale: current.tailscale,
      agentModelRouting: current.agentModelRouting,
      providers: providers,
      models: models,
      performance: current.performance,
    );
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await widget
          .onSaveWorkspaceSettings(WorkspaceSettingsPatch(settings: body));
    } catch (error) {
      if (mounted) {
        setState(() => _error = error.toString());
      }
      rethrow;
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  Future<void> _saveSettingsForm() async {
    final collected = _collectSettingsForm();
    if (collected == null) return;
    final formatted = const JsonEncoder.withIndent('  ').convert(collected);
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await widget.onSaveRawSettings(_settingsScope, '$formatted\n');
      if (mounted && !widget.embedded) Navigator.of(context).pop();
    } catch (error) {
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _saving = false;
        });
      }
    }
  }

  Future<void> _reloadSettings() async {
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      final settings = await widget.onReload();
      if (!mounted) return;
      if (settings == null) {
        setState(() {
          _error = 'Settings reload failed.';
        });
        return;
      }
      setState(() {
        _replaceSettingsForm(settings);
      });
    } finally {
      if (mounted) {
        setState(() {
          _saving = false;
        });
      }
    }
  }

  Future<void> _refreshTailnetStatus() async {
    setState(() {
      _tailnetStatusLoading = true;
      _tailnetError = null;
    });
    try {
      final status = await widget.onFetchTailnetStatus();
      if (!mounted) return;
      setState(() {
        _tailnetStatus = status;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _tailnetError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _tailnetStatusLoading = false);
      }
    }
  }

  Future<void> _refreshTailnetInventory() async {
    setState(() {
      _tailnetInventoryLoading = true;
      _tailnetError = null;
    });
    try {
      final devicesFuture = widget.onFetchTailnetDevices();
      final usersFuture = widget.onFetchTailnetUsers();
      final devices = await devicesFuture;
      final users = await usersFuture;
      if (!mounted) return;
      setState(() {
        _tailnetDevices = devices;
        _tailnetUsers = users;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _tailnetError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _tailnetInventoryLoading = false);
      }
    }
  }

  Future<void> _refreshTailnetPolicyPreview() async {
    setState(() {
      _tailnetPolicyLoading = true;
      _tailnetError = null;
    });
    try {
      final preview = await widget.onFetchTailnetPolicyPreview();
      if (!mounted) return;
      setState(() {
        _tailnetPolicyPreview = preview;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _tailnetError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _tailnetPolicyLoading = false);
      }
    }
  }

  Future<void> _refreshSessionPersistenceStatus() async {
    setState(() {
      _sessionPersistenceLoading = true;
      _sessionPersistenceError = null;
    });
    try {
      final status = await widget.onFetchSessionPersistence();
      if (!mounted) return;
      setState(() {
        _sessionPersistenceStatus = status;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _sessionPersistenceError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _sessionPersistenceLoading = false);
      }
    }
  }

  Future<void> _runSessionPersistenceAction(String action) async {
    setState(() {
      _sessionPersistenceRunning = true;
      _sessionPersistenceError = null;
      _sessionPersistenceLastResult = null;
    });
    try {
      final result = await widget.onRunSessionPersistenceAction(action);
      if (!mounted) return;
      setState(() {
        _sessionPersistenceLastResult = result;
        _sessionPersistenceStatus = result.status;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _sessionPersistenceError = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() => _sessionPersistenceRunning = false);
      }
    }
  }

  void _switchSettingsScope(String scope) {
    final next = scope.trim();
    if (next == _settingsScope || next.isEmpty) {
      return;
    }
    final collected = _collectSettingsForm();
    if (collected == null) {
      return;
    }
    _settingsForms[_settingsScope] = collected;
    _disposeFieldControllers();
    setState(() {
      _settingsScope = next;
      _error = null;
    });
  }

  Future<void> _showAddObjectFieldDialog(List<Object> objectPath) async {
    final result = await _showSettingsValueDialog(title: 'Add setting');
    if (result == null || !mounted) return;
    if (!_materializeForStructureEdit()) return;
    final object = _valueAtPath(objectPath);
    if (object is! Map<String, dynamic>) return;
    if (object.containsKey(result.key)) {
      setState(() {
        _error = '${result.key} already exists.';
      });
      return;
    }
    setState(() {
      object[result.key] = result.value;
      _error = null;
    });
  }

  Future<_SettingsAddedValue?> _showSettingsValueDialog({
    required String title,
  }) {
    final keyController = TextEditingController();
    final valueController = TextEditingController();
    var type = _SettingsValueType.string;
    var boolValue = false;
    return showDialog<_SettingsAddedValue>(
      context: context,
      builder: (context) => StatefulBuilder(
        builder: (context, setLocalState) {
          return AlertDialog(
            backgroundColor: tcSurface,
            title: Text(title, style: const TextStyle(color: tcText)),
            content: SizedBox(
              width: 420,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  TextField(
                    controller: keyController,
                    style: const TextStyle(color: tcText),
                    decoration: const InputDecoration(
                      labelText: 'Key',
                      labelStyle: TextStyle(color: tcMuted),
                    ),
                  ),
                  const SizedBox(height: 12),
                  DropdownButtonFormField<_SettingsValueType>(
                    dropdownColor: tcSurface,
                    initialValue: type,
                    decoration: const InputDecoration(
                      labelText: 'Type',
                      labelStyle: TextStyle(color: tcMuted),
                    ),
                    items: const [
                      DropdownMenuItem(
                          value: _SettingsValueType.string,
                          child: Text('Text')),
                      DropdownMenuItem(
                          value: _SettingsValueType.number,
                          child: Text('Number')),
                      DropdownMenuItem(
                          value: _SettingsValueType.boolean,
                          child: Text('Boolean')),
                      DropdownMenuItem(
                          value: _SettingsValueType.object,
                          child: Text('Object')),
                      DropdownMenuItem(
                          value: _SettingsValueType.list, child: Text('List')),
                    ],
                    onChanged: (value) {
                      if (value == null) return;
                      setLocalState(() {
                        type = value;
                      });
                    },
                  ),
                  const SizedBox(height: 12),
                  if (type == _SettingsValueType.boolean)
                    SwitchListTile(
                      value: boolValue,
                      activeThumbColor: tcYellow,
                      onChanged: (value) {
                        setLocalState(() {
                          boolValue = value;
                        });
                      },
                      title: const Text('Enabled',
                          style: TextStyle(color: tcText)),
                    )
                  else if (type == _SettingsValueType.string ||
                      type == _SettingsValueType.number)
                    TextField(
                      controller: valueController,
                      keyboardType: type == _SettingsValueType.number
                          ? const TextInputType.numberWithOptions(
                              decimal: true, signed: false)
                          : TextInputType.text,
                      style: const TextStyle(color: tcText),
                      decoration: const InputDecoration(
                        labelText: 'Value',
                        labelStyle: TextStyle(color: tcMuted),
                      ),
                    ),
                ],
              ),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(context).pop(),
                child: const Text('Cancel'),
              ),
              FilledButton(
                onPressed: () {
                  final key = keyController.text.trim();
                  if (key.isEmpty) return;
                  dynamic value;
                  switch (type) {
                    case _SettingsValueType.string:
                      value = valueController.text;
                      break;
                    case _SettingsValueType.number:
                      final raw = valueController.text.trim();
                      value = int.tryParse(raw) ?? double.tryParse(raw);
                      if (value == null) return;
                      break;
                    case _SettingsValueType.boolean:
                      value = boolValue;
                      break;
                    case _SettingsValueType.object:
                      value = <String, dynamic>{};
                      break;
                    case _SettingsValueType.list:
                      value = <dynamic>[];
                      break;
                  }
                  Navigator.of(context)
                      .pop(_SettingsAddedValue(key: key, value: value));
                },
                child: const Text('Add'),
              ),
            ],
          );
        },
      ),
    ).whenComplete(() {
      keyController.dispose();
      valueController.dispose();
    });
  }

  void _removeValue(List<Object> path) {
    if (!_materializeForStructureEdit()) return;
    final parent = _valueAtPath(path.sublist(0, path.length - 1));
    final last = path.last;
    setState(() {
      if (last is String && parent is Map<String, dynamic>) {
        parent.remove(last);
      } else if (last is int && parent is List && last < parent.length) {
        parent.removeAt(last);
      }
      _error = null;
    });
  }

  void _addListItem(List<Object> listPath) {
    if (!_materializeForStructureEdit()) return;
    final list = _valueAtPath(listPath);
    if (list is! List) return;
    setState(() {
      list.add(_defaultListItemValue(list));
      _error = null;
    });
  }

  dynamic _defaultListItemValue(List<dynamic> list) {
    if (list.isEmpty) return '';
    final first = list.first;
    if (first is bool) return false;
    if (first is int) return 0;
    if (first is double) return 0.0;
    if (first is Map<String, dynamic>) return <String, dynamic>{};
    if (first is List) return <dynamic>[];
    return '';
  }

  @override
  Widget build(BuildContext context) {
    if (widget.embedded) {
      return Container(
        color: tcSidebarBackground,
        child: Column(
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 14, 12, 10),
              child: Row(
                children: [
                  Container(
                    width: 28,
                    height: 28,
                    decoration: BoxDecoration(
                      color: tcBlue.withValues(alpha: 0.10),
                      borderRadius: BorderRadius.circular(10),
                    ),
                    child: Icon(
                      widget.initialSection == _SettingsDialogSection.tailscale
                          ? Icons.vpn_lock_outlined
                          : Icons.tune_outlined,
                      size: 16,
                      color: tcBlue,
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          widget.initialSection ==
                                  _SettingsDialogSection.tailscale
                              ? 'Tailscale remote access'
                              : 'TasteCode settings',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            color: tcText,
                            fontSize: 14,
                            fontWeight: tcAppFontWeight,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          widget.initialSection ==
                                  _SettingsDialogSection.tailscale
                              ? 'Configure tailnet access, inventory, and policy preview.'
                              : 'Small, safe project preferences.',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(color: tcMuted, fontSize: 11),
                        ),
                      ],
                    ),
                  ),
                  _SettingsMiniButton(
                    tooltip: 'Reload settings',
                    icon: Icons.refresh,
                    onPressed: _saving ? null : _reloadSettings,
                  ),
                  const SizedBox(width: 4),
                  _SettingsCompactSaveButton(
                    saving: _saving,
                    onPressed: _saving ? null : _saveSettingsForm,
                  ),
                ],
              ),
            ),
            const Divider(height: 1, color: tcLine),
            Expanded(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(14, 14, 14, 10),
                child: _buildSettingsContent(),
              ),
            ),
          ],
        ),
      );
    }
    return AlertDialog(
      backgroundColor: tcSurface,
      title: const Text('TasteCode settings', style: TextStyle(color: tcText)),
      content: SizedBox(
        width: 760,
        height: 660,
        child: _buildSettingsContent(),
      ),
      actions: [
        TextButton(
            onPressed: _saving ? null : _reloadSettings,
            child: const Text('Reload')),
        TextButton(
            onPressed: _saving ? null : () => Navigator.of(context).pop(),
            child: const Text('Cancel')),
        FilledButton(
            onPressed: _saving ? null : _saveSettingsForm,
            child: Text(_saving ? 'Saving…' : 'Save settings')),
      ],
    );
  }

  Widget _buildSettingsContent() {
    if (widget.initialSection == _SettingsDialogSection.tailscale) {
      return _buildTailscaleOnlySettingsContent();
    }
    final helperText = _settingsScope == _settingsScopeUser
        ? 'Applies to all TasteCode workspaces on this device.'
        : 'Applies only to this project and can override user settings.';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Container(
          padding: const EdgeInsets.all(4),
          decoration: BoxDecoration(
            color: tcSoftGrey.withValues(alpha: 0.35),
            border: Border.all(color: tcLine.withValues(alpha: 0.55)),
            borderRadius: BorderRadius.circular(14),
          ),
          child: Row(
            children: [
              Expanded(
                child: _SettingsScopeChip(
                  label: 'User',
                  path: widget.settings?.userSettingsPath ?? '',
                  selected: _settingsScope == _settingsScopeUser,
                  onSelected: _saving
                      ? null
                      : () => _switchSettingsScope(_settingsScopeUser),
                ),
              ),
              const SizedBox(width: 4),
              Expanded(
                child: _SettingsScopeChip(
                  label: 'Project',
                  path: widget.settings?.projectSettingsPath ??
                      widget.settings?.settingsPath ??
                      '',
                  selected: _settingsScope == _settingsScopeProject,
                  onSelected: _saving
                      ? null
                      : () => _switchSettingsScope(_settingsScopeProject),
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 10),
        Text(helperText, style: const TextStyle(color: tcMuted, fontSize: 12)),
        if (_settingsPath.isNotEmpty) ...[
          const SizedBox(height: 8),
          _SettingsPathHint(path: _settingsPath),
        ],
        const SizedBox(height: 8),
        const Wrap(
          spacing: 6,
          runSpacing: 6,
          children: [
            _SettingsMetaPill(label: 'Team Agents'),
            _SettingsMetaPill(label: 'LLM Providers'),
            _SettingsMetaPill(label: 'Model Routing'),
            _SettingsMetaPill(label: 'Monitor / Runtime'),
            _SettingsMetaPill(label: 'Session Persistence'),
            _SettingsMetaPill(label: 'Tailscale'),
            _SettingsMetaPill(label: 'Advanced JSON'),
          ],
        ),
        const SizedBox(height: 12),
        Expanded(
          child: Scrollbar(
            controller: _settingsScrollController,
            child: ListView(
              controller: _settingsScrollController,
              primary: false,
              children: [
                ..._buildStructuredSettingsSections(),
                const SizedBox(height: 8),
                const Text(
                  'Advanced JSON',
                  style: TextStyle(
                    color: tcText,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                const SizedBox(height: 8),
                for (final entry in _settingsForm.entries)
                  _buildSettingsValue(
                    entry.key,
                    entry.value,
                    [entry.key],
                    depth: 0,
                    removable: false,
                  ),
                const SizedBox(height: 4),
                Align(
                  alignment: Alignment.centerLeft,
                  child: TextButton.icon(
                    onPressed: _saving
                        ? null
                        : () => _showAddObjectFieldDialog(const []),
                    icon: const Icon(Icons.add, size: 15),
                    label: const Text('Add setting'),
                    style: TextButton.styleFrom(foregroundColor: tcBlue),
                  ),
                ),
              ],
            ),
          ),
        ),
        if (_error != null) ...[
          const SizedBox(height: 8),
          _SettingsInlineMessage(
            icon: Icons.error_outline,
            text: _error!,
            color: tcRed,
          ),
        ] else ...[
          const SizedBox(height: 8),
          const _SettingsInlineMessage(
            icon: Icons.info_outline,
            text: 'Tip: keep only the preferences you need here.',
            color: tcMuted,
          ),
        ],
      ],
    );
  }

  Widget _buildTailscaleOnlySettingsContent() {
    final parseError = widget.settings?.parseError.trim() ?? '';
    final structuredDisabled = parseError.isNotEmpty;
    final tailscaleSecrets = (widget.settings?.workspace.secrets ??
            const <String, SettingsSecretState>{})
        .entries
        .where((entry) => entry.key.startsWith('tailscale.'))
        .toList();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (parseError.isNotEmpty) ...[
          _SettingsInlineMessage(
            icon: Icons.error_outline,
            text: 'Settings JSON parse error: $parseError',
            color: tcRed,
          ),
          const SizedBox(height: 10),
        ],
        Expanded(
          child: Scrollbar(
            controller: _settingsScrollController,
            child: ListView(
              controller: _settingsScrollController,
              primary: false,
              children: [
                _buildTailscaleOverviewCard(
                  structuredDisabled: structuredDisabled,
                  secrets: tailscaleSecrets,
                ),
                const SizedBox(height: 10),
                _buildTailnetStatusPanel(
                    structuredDisabled: structuredDisabled),
                const SizedBox(height: 12),
                _buildTailnetInventoryPanel(
                    structuredDisabled: structuredDisabled),
                const SizedBox(height: 12),
                _buildTailnetPolicyPanel(
                    structuredDisabled: structuredDisabled),
                const SizedBox(height: 12),
                _buildTailscaleAdvancedSettingsSection(
                  secrets: tailscaleSecrets,
                  structuredDisabled: structuredDisabled,
                ),
              ],
            ),
          ),
        ),
        if (_error != null) ...[
          const SizedBox(height: 8),
          _SettingsInlineMessage(
            icon: Icons.error_outline,
            text: _error!,
            color: tcRed,
          ),
        ],
      ],
    );
  }

  List<Widget> _buildStructuredSettingsSections() {
    final settings = widget.settings;
    final routing = settings?.workspace.settings.agentModelRouting ?? const {};
    final routingEnabled = routing['enabled'] == true;
    final parseError = settings?.parseError.trim() ?? '';
    final structuredDisabled = parseError.isNotEmpty;
    final secretMap =
        settings?.workspace.secrets ?? const <String, SettingsSecretState>{};
    final monitorSecrets = secretMap.entries
        .where((entry) => entry.key.startsWith('monitor.'))
        .toList();
    final tailscaleSecrets = secretMap.entries
        .where((entry) => entry.key.startsWith('tailscale.'))
        .toList();
    return [
      if (parseError.isNotEmpty)
        Container(
          width: double.infinity,
          margin: const EdgeInsets.only(bottom: 12),
          padding: const EdgeInsets.all(10),
          decoration: BoxDecoration(
            color: const Color(0x24ff4f61),
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: const Color(0x66ff4f61)),
          ),
          child: Text(
            'Settings JSON parse error: $parseError',
            style: const TextStyle(color: Color(0xffff8a95), fontSize: 12),
          ),
        ),
      const Text(
        'Changes apply after restarting the runtime/app.',
        style: TextStyle(color: tcMuted, fontSize: 12),
      ),
      const SizedBox(height: 10),
      _SettingsSection(
        title: 'Team Agents',
        child: Column(
          children: [
            _settingsTextField('Lane count', _teamLaneCountController,
                keyboardType: TextInputType.number),
            SwitchListTile(
              title: const Text('Isolate workspace',
                  style: TextStyle(color: tcText)),
              value: _teamIsolateWorkspace,
              activeThumbColor: tcYellow,
              onChanged: _saving
                  ? null
                  : (value) => setState(() {
                        _teamIsolateWorkspace = value;
                        _structuredDirty = true;
                      }),
            ),
            DropdownButtonFormField<String>(
              dropdownColor: tcSurface,
              initialValue: _teamPrivacy,
              decoration: const InputDecoration(
                labelText: 'Privacy',
                labelStyle: TextStyle(color: tcMuted),
              ),
              items: const [
                DropdownMenuItem(
                    value: 'local_only', child: Text('local_only')),
                DropdownMenuItem(
                    value: 'allow_cloud', child: Text('allow_cloud')),
                DropdownMenuItem(
                    value: 'cloud_preferred', child: Text('cloud_preferred')),
              ],
              onChanged: _saving
                  ? null
                  : (value) {
                      if (value == null) return;
                      setState(() {
                        _teamPrivacy = value;
                        _structuredDirty = true;
                      });
                    },
            ),
            const SizedBox(height: 8),
            _settingsTextField('Timeout seconds', _teamTimeoutController,
                keyboardType: TextInputType.number),
            _settingsTextField('Default provider', _teamProviderController),
            _settingsTextField('Default model', _teamModelController),
            _settingsTextField('Default base URL', _teamBaseUrlController),
            _settingsTextField(
                'Default responsibility', _teamResponsibilityController),
            _settingsTextField('Default complexity', _teamComplexityController),
          ],
        ),
      ),
      _SettingsSection(
        title: 'LLM Providers',
        child: _ProviderSettingsPanel(
          settings:
              settings?.workspace.settings ?? WorkspaceSettingsBody.defaults(),
          secrets: secretMap,
          saving: _saving,
          disabled: structuredDisabled,
          onSave: _saveProviderSettings,
        ),
      ),
      _SettingsSection(
        title: 'Model Routing',
        child: Text(
          'Agent model routing: ${routingEnabled ? 'enabled' : 'disabled'}\nAdvanced route editing remains available in Advanced JSON.',
          style: const TextStyle(color: tcMuted, fontSize: 12),
        ),
      ),
      _SettingsSection(
        title: 'Monitor / Runtime',
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SwitchListTile(
              title: const Text('Enabled', style: TextStyle(color: tcText)),
              value: _monitorEnabled,
              activeThumbColor: tcYellow,
              onChanged: _saving
                  ? null
                  : (value) => setState(() {
                        _monitorEnabled = value;
                        _structuredDirty = true;
                      }),
            ),
            _settingsTextField(
                'Coordinator URL', _monitorCoordinatorController),
            _settingsTextField('Runtime ID', _monitorRuntimeIdController),
            _settingsTextField('Runtime name', _monitorNameController),
            _settingsTextField(
                'Snapshot interval ms', _monitorSnapshotIntervalController,
                keyboardType: TextInputType.number),
            _settingsTextField('Queue size', _monitorQueueSizeController,
                keyboardType: TextInputType.number),
            if (monitorSecrets.isNotEmpty) ...[
              const SizedBox(height: 8),
              for (final entry in monitorSecrets) _settingsSecretRow(entry),
            ],
          ],
        ),
      ),
      _buildSessionPersistenceSettingsSection(),
      _buildTailscaleSettingsSection(
        secrets: tailscaleSecrets,
        structuredDisabled: structuredDisabled,
      ),
      Align(
        alignment: Alignment.centerLeft,
        child: FilledButton.icon(
          onPressed:
              _saving || structuredDisabled ? null : _saveStructuredSettings,
          icon: const Icon(Icons.save_outlined, size: 16),
          label: Text(_saving
              ? 'Saving…'
              : _structuredDirty
                  ? 'Save Runtime Settings'
                  : 'Save Runtime Settings'),
        ),
      ),
    ];
  }

  Widget _buildSessionPersistenceSettingsSection() {
    final status = _sessionPersistenceStatus;
    final busy = _sessionPersistenceLoading || _sessionPersistenceRunning;
    final error = _sessionPersistenceError?.trim() ?? '';
    final last = _sessionPersistenceLastResult;
    return _SettingsSection(
      title: 'Session Persistence',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              const Icon(Icons.storage_outlined, color: tcBlue, size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  status == null
                      ? 'Status not loaded'
                      : 'Backend: ${status.backend}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: tcText,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              if (busy)
                const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                ),
            ],
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _SettingsMetaPill(
                label: 'JSONL ${status?.jsonlSessions ?? 0}',
              ),
              _SettingsMetaPill(
                label: 'SQLite ${status?.sqliteSessions ?? 0}',
              ),
              _SettingsMetaPill(
                label: status?.postgresConfigured == true
                    ? 'Postgres env set'
                    : 'Postgres env missing',
              ),
            ],
          ),
          if ((status?.sqlitePath.trim() ?? '').isNotEmpty) ...[
            const SizedBox(height: 10),
            _settingsInfoRow('SQLite', status!.sqlitePath),
          ],
          if ((status?.workspaceRoot.trim() ?? '').isNotEmpty) ...[
            const SizedBox(height: 6),
            _settingsInfoRow('Workspace', status!.workspaceRoot),
          ],
          if (last != null) ...[
            const SizedBox(height: 10),
            _SettingsInlineMessage(
              icon: Icons.check_circle_outline,
              text:
                  '${last.imported} imported, ${last.skipped} skipped (${last.from} -> ${last.to}).',
              color: tcGreen,
            ),
          ],
          if (error.isNotEmpty) ...[
            const SizedBox(height: 10),
            _SettingsInlineMessage(
              icon: Icons.error_outline,
              text: error,
              color: tcRed,
            ),
          ] else if (status?.hasError == true) ...[
            const SizedBox(height: 10),
            _SettingsInlineMessage(
              icon: Icons.error_outline,
              text: firstNonEmpty([
                status!.activeError,
                status.jsonlError,
                status.sqliteError,
              ]),
              color: tcRed,
            ),
          ],
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              OutlinedButton.icon(
                onPressed: busy ? null : _refreshSessionPersistenceStatus,
                icon: Icon(
                  _sessionPersistenceLoading
                      ? Icons.hourglass_empty
                      : Icons.refresh,
                  size: 15,
                ),
                label: const Text('Refresh'),
              ),
              FilledButton.icon(
                onPressed: busy
                    ? null
                    : () => _runSessionPersistenceAction(
                          sessionPersistenceActionMigrateJSONLToSQLite,
                        ),
                icon: const Icon(Icons.move_to_inbox_outlined, size: 15),
                label: const Text('Migrate to SQLite'),
              ),
              OutlinedButton.icon(
                onPressed: busy
                    ? null
                    : () => _runSessionPersistenceAction(
                          sessionPersistenceActionRestoreSQLiteToJSONL,
                        ),
                icon: const Icon(Icons.restore_page_outlined, size: 15),
                label: const Text('Restore JSONL'),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _settingsInfoRow(String label, String value) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SizedBox(
          width: 76,
          child: Text(
            label,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(color: tcMuted, fontSize: 11),
          ),
        ),
        Expanded(
          child: Text(
            value,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(color: tcText, fontSize: 11, height: 1.25),
          ),
        ),
      ],
    );
  }

  Widget _buildTailscaleOverviewCard({
    required bool structuredDisabled,
    required List<MapEntry<String, SettingsSecretState>> secrets,
  }) {
    final status = _tailnetStatus;
    final state =
        status?.state ?? (_tailscaleEnabled ? 'not loaded' : 'disabled');
    final color = _tailnetStatusColor(state);
    final configuredSecrets =
        secrets.where((entry) => entry.value.configured).length;
    final remoteUrl = status?.remoteUrl.trim() ?? '';
    final hostname = status?.hostname.trim().isNotEmpty == true
        ? status!.hostname.trim()
        : _tailscaleHostnameController.text.trim();
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: const Color(0xff181818),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: tcLine.withValues(alpha: 0.65)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.vpn_lock_outlined, color: color, size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  _tailscaleEnabled
                      ? 'Tailnet runtime access'
                      : 'Tailscale is off',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: tcText,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              _SettingsMetaPill(label: state),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            _tailscaleEnabled
                ? 'Private runtime access uses the configured tailnet tags and requires an app restart after settings changes.'
                : 'Enable Tailscale below when this workspace should be reachable from your private tailnet.',
            style: const TextStyle(color: tcMuted, fontSize: 12, height: 1.25),
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _SettingsMetaPill(
                  label: _tailscaleServeRuntimeAPI ? 'Runtime API' : 'API off'),
              _SettingsMetaPill(
                  label: _tailscaleEphemeral ? 'Ephemeral' : 'Persistent'),
              if (_tailscaleAllowFunnel)
                const _SettingsMetaPill(label: 'Funnel'),
              _SettingsMetaPill(
                  label: _tailscaleAdminEnabled ? 'Admin API' : 'Admin off'),
              if (configuredSecrets > 0)
                _SettingsMetaPill(label: '$configuredSecrets secrets'),
            ],
          ),
          if (hostname.isNotEmpty || remoteUrl.isNotEmpty) ...[
            const SizedBox(height: 10),
            if (hostname.isNotEmpty) _tailnetInfoRow('Hostname', hostname),
            if (remoteUrl.isNotEmpty) _tailnetInfoRow('Runtime URL', remoteUrl),
          ],
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              OutlinedButton.icon(
                onPressed: _tailnetStatusLoading || structuredDisabled
                    ? null
                    : _refreshTailnetStatus,
                icon: Icon(
                  _tailnetStatusLoading ? Icons.hourglass_empty : Icons.refresh,
                  size: 15,
                ),
                label: const Text('Refresh Status'),
              ),
              OutlinedButton.icon(
                onPressed: structuredDisabled ||
                        _tailnetInventoryLoading ||
                        !_tailscaleAdminEnabled
                    ? null
                    : _refreshTailnetInventory,
                icon: Icon(
                  _tailnetInventoryLoading
                      ? Icons.hourglass_empty
                      : Icons.devices_other_outlined,
                  size: 15,
                ),
                label: const Text('Inventory'),
              ),
              OutlinedButton.icon(
                onPressed: structuredDisabled ||
                        _tailnetPolicyLoading ||
                        !_tailscaleAdminEnabled
                    ? null
                    : _refreshTailnetPolicyPreview,
                icon: Icon(
                  _tailnetPolicyLoading
                      ? Icons.hourglass_empty
                      : Icons.policy_outlined,
                  size: 15,
                ),
                label: const Text('Policy'),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildTailscaleAdvancedSettingsSection({
    required List<MapEntry<String, SettingsSecretState>> secrets,
    required bool structuredDisabled,
  }) {
    return Theme(
      data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
      child: Container(
        decoration: BoxDecoration(
          color: const Color(0xff181818),
          borderRadius: BorderRadius.circular(12),
          border: Border.all(color: tcLine.withValues(alpha: 0.65)),
        ),
        child: ExpansionTile(
          initiallyExpanded: !_tailscaleEnabled,
          tilePadding: const EdgeInsets.symmetric(horizontal: 12),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          iconColor: tcMuted,
          collapsedIconColor: tcMuted,
          title: const Text(
            'Configuration',
            style: TextStyle(
              color: tcText,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
          subtitle: const Text(
            'Settings, admin API, and secret status',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: tcMuted, fontSize: 11),
          ),
          children: [
            const Text(
              'Changes apply after restarting the runtime/app. Secrets are shown only as configured/not configured.',
              style: TextStyle(color: tcMuted, fontSize: 12),
            ),
            const SizedBox(height: 10),
            _buildTailscaleSettingsForm(
              secrets: secrets,
              includeRuntimePanels: false,
            ),
            Align(
              alignment: Alignment.centerLeft,
              child: FilledButton.icon(
                onPressed: _saving || structuredDisabled
                    ? null
                    : _saveStructuredSettings,
                icon: const Icon(Icons.save_outlined, size: 16),
                label: Text(_saving ? 'Saving…' : 'Save Tailscale Settings'),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildTailscaleSettingsSection({
    required List<MapEntry<String, SettingsSecretState>> secrets,
    required bool structuredDisabled,
  }) {
    return _SettingsSection(
      title: 'Tailscale Remote Access',
      child: _buildTailscaleSettingsForm(
        secrets: secrets,
        includeRuntimePanels: true,
        structuredDisabled: structuredDisabled,
      ),
    );
  }

  Widget _buildTailscaleSettingsForm({
    required List<MapEntry<String, SettingsSecretState>> secrets,
    bool includeRuntimePanels = true,
    bool structuredDisabled = false,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SwitchListTile(
          title: const Text('Enabled', style: TextStyle(color: tcText)),
          value: _tailscaleEnabled,
          activeThumbColor: tcYellow,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleEnabled = value;
                    _structuredDirty = true;
                  }),
        ),
        _settingsTextField('Hostname', _tailscaleHostnameController),
        _settingsTextField('State directory', _tailscaleStateDirController),
        _settingsTextField(
            'Runtime OAuth client ID', _tailscaleClientIdController),
        _settingsTextField('Tags', _tailscaleTagsController),
        _settingsTextField('Listen port', _tailscaleListenPortController,
            keyboardType: TextInputType.number),
        SwitchListTile(
          title: const Text('Ephemeral node', style: TextStyle(color: tcText)),
          value: _tailscaleEphemeral,
          activeThumbColor: tcYellow,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleEphemeral = value;
                    _structuredDirty = true;
                  }),
        ),
        SwitchListTile(
          title:
              const Text('Serve runtime API', style: TextStyle(color: tcText)),
          value: _tailscaleServeRuntimeAPI,
          activeThumbColor: tcYellow,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleServeRuntimeAPI = value;
                    _structuredDirty = true;
                  }),
        ),
        SwitchListTile(
          title: const Text('Serve monitor', style: TextStyle(color: tcText)),
          value: _tailscaleServeMonitor,
          activeThumbColor: tcYellow,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleServeMonitor = value;
                    _structuredDirty = true;
                  }),
        ),
        SwitchListTile(
          title: const Text('Public Funnel', style: TextStyle(color: tcText)),
          value: _tailscaleAllowFunnel,
          activeThumbColor: tcYellow,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleAllowFunnel = value;
                    _structuredDirty = true;
                  }),
        ),
        const Divider(height: 20, color: tcLine),
        SwitchListTile(
          title: const Text('Admin API', style: TextStyle(color: tcText)),
          value: _tailscaleAdminEnabled,
          activeThumbColor: tcYellow,
          onChanged: _saving
              ? null
              : (value) => setState(() {
                    _tailscaleAdminEnabled = value;
                    _structuredDirty = true;
                  }),
        ),
        _settingsTextField('Tailnet', _tailscaleAdminTailnetController),
        _settingsTextField(
            'Admin OAuth client ID', _tailscaleAdminOAuthClientIdController),
        _settingsTextField('Admin scopes', _tailscaleAdminScopesController),
        if (secrets.isNotEmpty) ...[
          const SizedBox(height: 6),
          for (final entry in secrets) _settingsSecretRow(entry),
        ],
        if (includeRuntimePanels) ...[
          const SizedBox(height: 12),
          _buildTailnetStatusPanel(structuredDisabled: structuredDisabled),
          const SizedBox(height: 12),
          _buildTailnetInventoryPanel(structuredDisabled: structuredDisabled),
          const SizedBox(height: 12),
          _buildTailnetPolicyPanel(structuredDisabled: structuredDisabled),
        ],
      ],
    );
  }

  Widget _settingsSecretRow(MapEntry<String, SettingsSecretState> entry) {
    final configured = entry.value.configured;
    final source = entry.value.source.trim();
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Row(
        children: [
          Icon(
            configured
                ? Icons.check_circle_outline
                : Icons.radio_button_unchecked,
            size: 14,
            color: configured ? tcGreen : tcMuted,
          ),
          const SizedBox(width: 7),
          Expanded(
            child: Text(
              '${entry.key}: ${configured ? 'Configured' : 'Not configured'}${source.isEmpty ? '' : ' via $source'}',
              style: const TextStyle(color: tcMuted, fontSize: 12),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildTailnetStatusPanel({required bool structuredDisabled}) {
    final status = _tailnetStatus;
    final state = status?.state ?? 'not loaded';
    final color = _tailnetStatusColor(state);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Icon(Icons.vpn_lock_outlined, color: color, size: 16),
            const SizedBox(width: 7),
            const Expanded(
              child: Text(
                'Remote Access',
                style: TextStyle(
                  color: tcText,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
            _SettingsMiniButton(
              tooltip: 'Refresh remote access status',
              icon:
                  _tailnetStatusLoading ? Icons.hourglass_empty : Icons.refresh,
              onPressed: _tailnetStatusLoading || structuredDisabled
                  ? null
                  : _refreshTailnetStatus,
            ),
          ],
        ),
        const SizedBox(height: 8),
        _tailnetInfoRow('State', state, valueColor: color),
        if (status != null) ...[
          _tailnetInfoRow('Hostname', status.hostname),
          _tailnetInfoRow('IPv4', status.tailscaleIPv4),
          _tailnetInfoRow('IPv6', status.tailscaleIPv6),
          _tailnetInfoRow('Runtime URL', status.remoteUrl),
          _tailnetInfoRow('Funnel URL', status.funnelUrl),
          _tailnetInfoRow('Funnel', status.allowFunnel ? 'enabled' : ''),
          _tailnetInfoRow('Auth URL', status.authUrl),
          _tailnetInfoRow('Auth mode', status.authMode),
          if (status.lastError.trim().isNotEmpty)
            _tailnetInfoRow('Last error', status.lastError, valueColor: tcRed),
        ],
        if (_tailnetError != null) ...[
          const SizedBox(height: 6),
          _SettingsInlineMessage(
            icon: Icons.error_outline,
            text: _tailnetError!,
            color: tcRed,
          ),
        ],
      ],
    );
  }

  Widget _buildTailnetInventoryPanel({required bool structuredDisabled}) {
    final disabled = structuredDisabled ||
        _tailnetInventoryLoading ||
        !_tailscaleAdminEnabled;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            const Icon(Icons.devices_other_outlined, color: tcMuted, size: 16),
            const SizedBox(width: 7),
            const Expanded(
              child: Text(
                'Devices and Users',
                style: TextStyle(
                  color: tcText,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
            _SettingsMiniButton(
              tooltip: 'Refresh devices and users',
              icon: _tailnetInventoryLoading
                  ? Icons.hourglass_empty
                  : Icons.refresh,
              onPressed: disabled ? null : _refreshTailnetInventory,
            ),
          ],
        ),
        const SizedBox(height: 8),
        if (!_tailscaleAdminEnabled)
          const Text(
            'Admin API: disabled',
            style: TextStyle(color: tcMuted, fontSize: 12),
          )
        else if (_tailnetDevices.isEmpty && _tailnetUsers.isEmpty)
          const Text(
            'No inventory loaded',
            style: TextStyle(color: tcMuted, fontSize: 12),
          )
        else ...[
          if (_tailnetDevices.isNotEmpty) ...[
            const Text('Devices',
                style: TextStyle(color: tcMuted, fontSize: 11)),
            const SizedBox(height: 5),
            for (final device in _tailnetDevices.take(5))
              _tailnetInfoRow(
                device.hostname.isEmpty ? device.name : device.hostname,
                [
                  if (device.user.isNotEmpty) device.user,
                  if (device.addresses.isNotEmpty) device.addresses.first,
                  if (device.tags.isNotEmpty) device.tags.join(' '),
                ].join('  '),
              ),
          ],
          if (_tailnetUsers.isNotEmpty) ...[
            const SizedBox(height: 8),
            const Text('Users', style: TextStyle(color: tcMuted, fontSize: 11)),
            const SizedBox(height: 5),
            for (final user in _tailnetUsers.take(5))
              _tailnetInfoRow(
                user.displayName.isEmpty ? user.loginName : user.displayName,
                [
                  if (user.loginName.isNotEmpty) user.loginName,
                  if (user.role.isNotEmpty) user.role,
                  '${user.deviceCount} devices',
                ].join('  '),
              ),
          ],
        ],
      ],
    );
  }

  Widget _buildTailnetPolicyPanel({required bool structuredDisabled}) {
    final disabled =
        structuredDisabled || _tailnetPolicyLoading || !_tailscaleAdminEnabled;
    final preview = _tailnetPolicyPreview;
    final parseError = preview?.policyParseError.trim() ?? '';
    final missingTags = preview?.missingTags ?? const <String>[];
    final tagOwnershipChecks =
        preview?.tagOwnershipChecks ?? const <TailnetPolicyTagOwnershipCheck>[];
    final missingGroups = preview?.missingReferencedGroups ?? const <String>[];
    final accessChecks =
        preview?.accessChecks ?? const <TailnetPolicyAccessCheck>[];
    final labelTagMappings =
        preview?.labelTagMappings ?? const <TailnetPolicyLabelTagMapping>[];
    final proposedPatch = preview?.proposedPatch;
    final unexpectedDevices =
        preview?.devicesWithUnexpectedTags ?? const <TailnetDeviceTagPreview>[];
    final hasIssues = parseError.isNotEmpty ||
        missingTags.isNotEmpty ||
        tagOwnershipChecks.any((check) => !check.explicitlyAssignable) ||
        missingGroups.isNotEmpty ||
        accessChecks.any((check) => !check.allowed) ||
        labelTagMappings.any((mapping) => !mapping.assignable) ||
        unexpectedDevices.isNotEmpty;
    final iconColor = preview == null
        ? tcMuted
        : parseError.isNotEmpty
            ? tcRed
            : hasIssues
                ? tcYellow
                : tcGreen;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Icon(Icons.policy_outlined, color: iconColor, size: 16),
            const SizedBox(width: 7),
            const Expanded(
              child: Text(
                'Policy Preview',
                style: TextStyle(
                  color: tcText,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
            _SettingsMiniButton(
              tooltip: 'Refresh policy preview',
              icon:
                  _tailnetPolicyLoading ? Icons.hourglass_empty : Icons.refresh,
              onPressed: disabled ? null : _refreshTailnetPolicyPreview,
            ),
          ],
        ),
        const SizedBox(height: 8),
        if (!_tailscaleAdminEnabled)
          const Text(
            'Admin API: disabled',
            style: TextStyle(color: tcMuted, fontSize: 12),
          )
        else if (preview == null)
          const Text(
            'No policy preview loaded',
            style: TextStyle(color: tcMuted, fontSize: 12),
          )
        else ...[
          _tailnetInfoRow('Policy ETag', preview.policyETag),
          _tailnetInfoRow('Required tags', preview.requiredTags.join(' ')),
          _tailnetInfoRow('Declared tags', preview.declaredTags.join(' ')),
          _tailnetInfoRow('Declared groups', preview.declaredGroups.join(' ')),
          if (parseError.isNotEmpty) ...[
            const SizedBox(height: 4),
            _SettingsInlineMessage(
              icon: Icons.error_outline,
              text: parseError,
              color: tcRed,
            ),
          ] else if (!hasIssues) ...[
            const SizedBox(height: 4),
            const _SettingsInlineMessage(
              icon: Icons.check_circle_outline,
              text: 'Policy tags match runtime settings',
              color: tcGreen,
            ),
          ],
          if (missingTags.isNotEmpty)
            _tailnetInfoRow('Missing tags', missingTags.join(' '),
                valueColor: tcYellow),
          if (tagOwnershipChecks.isNotEmpty) ...[
            const SizedBox(height: 8),
            const Text('Tag ownership',
                style: TextStyle(color: tcMuted, fontSize: 11)),
            const SizedBox(height: 5),
            for (final check in tagOwnershipChecks.take(5))
              _tailnetInfoRow(
                check.tag,
                _tailnetTagOwnershipValue(check),
                valueColor: check.explicitlyAssignable ? tcGreen : tcYellow,
              ),
          ],
          if (missingGroups.isNotEmpty)
            _tailnetInfoRow('Missing groups', missingGroups.join(' '),
                valueColor: tcYellow),
          if (accessChecks.isNotEmpty) ...[
            const SizedBox(height: 8),
            const Text('Access checks',
                style: TextStyle(color: tcMuted, fontSize: 11)),
            const SizedBox(height: 5),
            for (final check in accessChecks.take(5))
              _tailnetInfoRow(
                check.name,
                _tailnetAccessCheckValue(check),
                valueColor: check.allowed ? tcGreen : tcYellow,
              ),
          ],
          if (labelTagMappings.isNotEmpty) ...[
            const SizedBox(height: 8),
            const Text('Label tag mapping',
                style: TextStyle(color: tcMuted, fontSize: 11)),
            const SizedBox(height: 5),
            for (final mapping in labelTagMappings.take(5))
              _tailnetInfoRow(
                '${mapping.labelKey}:${mapping.labelValue}',
                _tailnetLabelTagMappingValue(mapping),
                valueColor: mapping.assignable ? tcGreen : tcYellow,
              ),
          ],
          if (proposedPatch != null) ...[
            const SizedBox(height: 8),
            const Text('Patch proposal',
                style: TextStyle(color: tcMuted, fontSize: 11)),
            const SizedBox(height: 5),
            for (final update in proposedPatch.tagOwnerUpdates.take(4))
              _tailnetInfoRow(
                update.tag,
                'owners ${update.owners.join(' ')}',
                valueColor: tcYellow,
              ),
            for (final rule in proposedPatch.accessRules.take(4))
              _tailnetInfoRow(
                'ACL',
                [
                  rule.action,
                  'src ${rule.source.join(' ')}',
                  'dst ${rule.destination.join(' ')}',
                ].join('  '),
                valueColor: tcYellow,
              ),
            for (final group in proposedPatch.missingGroups.take(4))
              _tailnetInfoRow('Group', group, valueColor: tcYellow),
            for (final note in proposedPatch.notes.take(2))
              _SettingsInlineMessage(
                icon: Icons.info_outline,
                text: note,
                color: tcMuted,
              ),
            if (proposedPatch.hujsonSnippet.trim().isNotEmpty) ...[
              const SizedBox(height: 6),
              SelectableText(
                proposedPatch.hujsonSnippet,
                maxLines: 8,
                style: const TextStyle(
                  color: tcMuted,
                  fontFamily: 'monospace',
                  fontSize: 11,
                  height: 1.25,
                ),
              ),
            ],
          ],
          if (unexpectedDevices.isNotEmpty) ...[
            const SizedBox(height: 8),
            const Text('Unexpected device tags',
                style: TextStyle(color: tcMuted, fontSize: 11)),
            const SizedBox(height: 5),
            for (final device in unexpectedDevices.take(5))
              _tailnetInfoRow(
                device.hostname.isEmpty ? device.name : device.hostname,
                device.unexpectedTags.join(' '),
                valueColor: tcYellow,
              ),
          ],
        ],
      ],
    );
  }

  String _tailnetTagOwnershipValue(TailnetPolicyTagOwnershipCheck check) {
    if (!check.declared) {
      return 'Missing tag owner entry';
    }
    if (check.selfOwned) {
      return 'Self-owned';
    }
    if (check.ownedByConfiguredTag) {
      return 'Owned by configured tag';
    }
    final owners = check.owners.join(' ');
    return [
      'Exact tag-set match required',
      if (owners.isNotEmpty) owners,
    ].join(' ');
  }

  String _tailnetAccessCheckValue(TailnetPolicyAccessCheck check) {
    final target = [
      check.destinationTag,
      if (check.port > 0) '${check.port}',
    ].join(':');
    if (!check.allowed) {
      return 'Missing $target';
    }
    final matchedBy = check.matchedBy.trim();
    final sources = check.matchedSources.join(' ');
    return [
      'Allowed',
      if (matchedBy.isNotEmpty) 'by $matchedBy',
      target,
      if (sources.isNotEmpty) sources,
    ].join(' ');
  }

  String _tailnetLabelTagMappingValue(TailnetPolicyLabelTagMapping mapping) {
    if (mapping.assignable) {
      return 'Assignable ${mapping.tag}';
    }
    if (!mapping.declared) {
      return 'Missing ${mapping.tag}';
    }
    return 'Not assignable ${mapping.tag}';
  }

  Widget _tailnetInfoRow(String label, String value, {Color? valueColor}) {
    final display = value.trim().isEmpty ? '—' : value.trim();
    return Padding(
      padding: const EdgeInsets.only(bottom: 5),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 96,
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: tcMuted, fontSize: 11),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: SelectableText(
              display,
              maxLines: 2,
              style: TextStyle(
                color: valueColor ?? tcText,
                fontSize: 12,
                height: 1.25,
              ),
            ),
          ),
        ],
      ),
    );
  }

  Color _tailnetStatusColor(String state) {
    switch (state.trim().toLowerCase()) {
      case 'online':
        return tcGreen;
      case 'starting':
      case 'connecting':
      case 'waiting_for_auth':
        return tcYellow;
      case 'failed':
        return tcRed;
      case 'disabled':
        return tcMuted;
      default:
        return tcMuted;
    }
  }

  Widget _settingsTextField(
    String label,
    TextEditingController controller, {
    TextInputType? keyboardType,
  }) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: TextField(
        controller: controller,
        keyboardType: keyboardType,
        style: const TextStyle(color: tcText, fontSize: 13),
        decoration: InputDecoration(
          labelText: label,
          labelStyle: const TextStyle(color: tcMuted),
          isDense: true,
          enabledBorder: const OutlineInputBorder(
            borderSide: BorderSide(color: tcLine),
          ),
          focusedBorder: const OutlineInputBorder(
            borderSide: BorderSide(color: tcBlue),
          ),
        ),
        onChanged: (_) => setState(() => _structuredDirty = true),
      ),
    );
  }

  Widget _buildSettingsValue(
    String label,
    dynamic value,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    if (value is Map<String, dynamic>) {
      return _buildSettingsObject(label, value, path,
          depth: depth, removable: removable);
    }
    if (value is List) {
      return _buildSettingsList(label, value, path,
          depth: depth, removable: removable);
    }
    if (value is bool) {
      return _buildBoolSetting(label, value, path, removable: removable);
    }
    if (_settingsPathLabel(path) == 'permissionMode') {
      return _buildPermissionModeSetting(
        label,
        value?.toString() ?? '',
        path,
        removable: removable,
      );
    }
    return _buildTextSetting(label, value, path, removable: removable);
  }

  Widget _buildSettingsObject(
    String label,
    Map<String, dynamic> object,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    return Container(
      margin: EdgeInsets.only(bottom: depth == 0 ? 10 : 6),
      decoration: BoxDecoration(
        color: depth == 0
            ? tcSoftGrey.withValues(alpha: 0.30)
            : tcSoftGrey.withValues(alpha: 0.16),
        border: Border.all(color: tcLine.withValues(alpha: 0.45)),
        borderRadius: BorderRadius.circular(12),
      ),
      child: Theme(
        data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
        child: ExpansionTile(
          initiallyExpanded: depth < 1,
          tilePadding: const EdgeInsets.symmetric(horizontal: 12),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 10),
          iconColor: tcMuted,
          collapsedIconColor: tcMuted,
          title: Row(
            children: [
              Expanded(
                child: Text(
                  _settingsFieldTitle(label),
                  style: const TextStyle(
                    color: tcText,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              _SettingsMetaPill(label: '${object.length} fields'),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: const Icon(Icons.close, size: 15, color: tcMuted),
                ),
            ],
          ),
          children: [
            if (object.isEmpty)
              const Align(
                alignment: Alignment.centerLeft,
                child: Padding(
                  padding: EdgeInsets.only(bottom: 8),
                  child: Text('No settings yet.',
                      style: TextStyle(color: tcMuted, fontSize: 12)),
                ),
              ),
            for (final entry in object.entries)
              _buildSettingsValue(
                entry.key,
                entry.value,
                [...path, entry.key],
                depth: depth + 1,
                removable: true,
              ),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                onPressed:
                    _saving ? null : () => _showAddObjectFieldDialog(path),
                icon: const Icon(Icons.add, size: 15),
                label: const Text('Add field'),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildSettingsList(
    String label,
    List<dynamic> list,
    List<Object> path, {
    required int depth,
    required bool removable,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(12, 9, 12, 9),
      decoration: BoxDecoration(
        color: tcSoftGrey.withValues(alpha: depth == 0 ? 0.28 : 0.16),
        border: Border.all(color: tcLine.withValues(alpha: 0.42)),
        borderRadius: BorderRadius.circular(12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  _settingsFieldTitle(label),
                  style: const TextStyle(
                    color: tcText,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              _SettingsMetaPill(label: '${list.length} items'),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: const Icon(Icons.close, size: 15, color: tcMuted),
                ),
            ],
          ),
          if (list.isEmpty)
            const Padding(
              padding: EdgeInsets.only(bottom: 6),
              child: Text('No items.', style: TextStyle(color: tcMuted)),
            ),
          for (var index = 0; index < list.length; index++)
            Padding(
              padding: const EdgeInsets.only(bottom: 7),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SizedBox(
                    width: 28,
                    child: Padding(
                      padding: const EdgeInsets.only(top: 12),
                      child: Text(
                        '${index + 1}',
                        style: const TextStyle(color: tcMuted, fontSize: 11),
                      ),
                    ),
                  ),
                  Expanded(
                    child: _buildSettingsValue(
                      'item',
                      list[index],
                      [...path, index],
                      depth: depth + 1,
                      removable: false,
                    ),
                  ),
                  IconButton(
                    tooltip: 'Remove item',
                    onPressed: () => _removeValue([...path, index]),
                    icon: const Icon(Icons.close, color: tcMuted, size: 15),
                  ),
                ],
              ),
            ),
          TextButton.icon(
            onPressed: _saving ? null : () => _addListItem(path),
            icon: const Icon(Icons.add, size: 15),
            label: const Text('Add item'),
          ),
        ],
      ),
    );
  }

  Widget _buildTextSetting(
    String label,
    dynamic value,
    List<Object> path, {
    required bool removable,
  }) {
    final isNumber = value is num;
    return _SettingsFormTextField(
      label: _settingsFieldTitle(label),
      controller: _controllerFor(path, value),
      keyboardType: isNumber
          ? const TextInputType.numberWithOptions(decimal: true, signed: false)
          : TextInputType.text,
      meta: isNumber ? 'number' : 'text',
      removable: removable,
      onRemove: () => _removeValue(path),
    );
  }

  Widget _buildPermissionModeSetting(
    String label,
    String value,
    List<Object> path, {
    required bool removable,
  }) {
    final normalized = normalizePermissionMode(value);
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
      decoration: BoxDecoration(
        color: tcSoftGrey.withValues(alpha: 0.18),
        border: Border.all(color: tcLine.withValues(alpha: 0.38)),
        borderRadius: BorderRadius.circular(12),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Text(
              _settingsFieldTitle(label),
              style: const TextStyle(color: tcText, fontSize: 13),
            ),
          ),
          Expanded(
            flex: 3,
            child: DropdownButtonFormField<String>(
              dropdownColor: tcSurface,
              initialValue: permissionModeOptions.contains(normalized)
                  ? normalized
                  : tcPermissionModeDangerFullAccess,
              decoration: const InputDecoration(
                isDense: true,
                border: InputBorder.none,
              ),
              items: [
                for (final option in permissionModeOptions)
                  DropdownMenuItem(
                    value: option,
                    child: Text(permissionModeLabel(option),
                        style: const TextStyle(color: tcText)),
                  ),
              ],
              onChanged: (next) {
                if (next == null) return;
                setState(() {
                  _setValueAtPath(path, next);
                });
              },
            ),
          ),
          if (removable)
            IconButton(
              tooltip: 'Remove ${_settingsPathLabel(path)}',
              onPressed: () => _removeValue(path),
              icon: const Icon(Icons.close, color: tcMuted, size: 15),
            ),
        ],
      ),
    );
  }

  Widget _buildBoolSetting(
    String label,
    bool value,
    List<Object> path, {
    required bool removable,
  }) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      decoration: BoxDecoration(
        color: tcSoftGrey.withValues(alpha: 0.18),
        border: Border.all(color: tcLine.withValues(alpha: 0.38)),
        borderRadius: BorderRadius.circular(12),
      ),
      child: SwitchListTile(
        dense: true,
        value: value,
        activeThumbColor: tcYellow,
        onChanged: (next) {
          setState(() {
            _setValueAtPath(path, next);
          });
        },
        title: Text(
          _settingsFieldTitle(label),
          style: const TextStyle(color: tcText, fontSize: 13),
        ),
        subtitle: Text(
          _settingsPathLabel(path),
          style: const TextStyle(color: tcMuted, fontSize: 11),
        ),
        secondary: removable
            ? IconButton(
                tooltip: 'Remove ${_settingsPathLabel(path)}',
                onPressed: () => _removeValue(path),
                icon: const Icon(Icons.close, color: tcMuted, size: 15),
              )
            : null,
      ),
    );
  }
}

class _SettingsFormTextField extends StatelessWidget {
  const _SettingsFormTextField({
    required this.label,
    required this.controller,
    required this.keyboardType,
    required this.meta,
    required this.removable,
    required this.onRemove,
  });

  final String label;
  final TextEditingController controller;
  final TextInputType keyboardType;
  final String meta;
  final bool removable;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
      decoration: BoxDecoration(
        color: tcSoftGrey.withValues(alpha: 0.18),
        border: Border.all(color: tcLine.withValues(alpha: 0.38)),
        borderRadius: BorderRadius.circular(12),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(label,
                    style: const TextStyle(color: tcText, fontSize: 13)),
                Text(meta,
                    style: const TextStyle(color: tcMuted, fontSize: 10)),
              ],
            ),
          ),
          Expanded(
            flex: 3,
            child: TextField(
              controller: controller,
              keyboardType: keyboardType,
              style: const TextStyle(color: tcText, fontSize: 13),
              decoration: const InputDecoration(
                isDense: true,
                border: InputBorder.none,
              ),
            ),
          ),
          if (removable)
            IconButton(
              tooltip: 'Remove setting',
              onPressed: onRemove,
              icon: const Icon(Icons.close, color: tcMuted, size: 15),
            ),
        ],
      ),
    );
  }
}

class _SettingsScopeChip extends StatelessWidget {
  const _SettingsScopeChip({
    required this.label,
    required this.path,
    required this.selected,
    required this.onSelected,
  });

  final String label;
  final String path;
  final bool selected;
  final VoidCallback? onSelected;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: path.trim().isEmpty ? label : path,
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: onSelected,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 160),
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
          decoration: BoxDecoration(
            color: selected
                ? tcYellow.withValues(alpha: 0.14)
                : Colors.transparent,
            borderRadius: BorderRadius.circular(10),
            border: Border.all(
              color: selected
                  ? tcYellow.withValues(alpha: 0.35)
                  : Colors.transparent,
            ),
          ),
          child: Center(
            child: Text(
              label,
              style: TextStyle(
                color: selected ? tcYellow : tcMuted,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _SettingsMiniButton extends StatelessWidget {
  const _SettingsMiniButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          borderRadius: BorderRadius.circular(9),
          onTap: onPressed,
          child: Padding(
            padding: const EdgeInsets.all(7),
            child: Icon(icon,
                size: 17, color: onPressed == null ? tcLine : tcMuted),
          ),
        ),
      ),
    );
  }
}

class _SettingsCompactSaveButton extends StatelessWidget {
  const _SettingsCompactSaveButton({
    required this.saving,
    required this.onPressed,
  });

  final bool saving;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    return FilledButton.icon(
      onPressed: onPressed,
      icon: Icon(saving ? Icons.hourglass_empty : Icons.check, size: 14),
      label: Text(saving ? 'Saving…' : 'Save'),
      style: FilledButton.styleFrom(
        minimumSize: const Size(0, 30),
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 0),
        textStyle: const TextStyle(fontSize: 12, fontWeight: tcAppFontWeight),
      ),
    );
  }
}

class _SettingsPathHint extends StatelessWidget {
  const _SettingsPathHint({required this.path});

  final String path;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      decoration: BoxDecoration(
        color: tcSurface.withValues(alpha: 0.55),
        border: Border.all(color: tcLine.withValues(alpha: 0.35)),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Row(
        children: [
          const Icon(Icons.description_outlined, size: 14, color: tcMuted),
          const SizedBox(width: 7),
          Expanded(
            child: SelectableText(
              path,
              maxLines: 1,
              style: const TextStyle(color: tcMuted, fontSize: 11),
            ),
          ),
        ],
      ),
    );
  }
}

class _SettingsInlineMessage extends StatelessWidget {
  const _SettingsInlineMessage({
    required this.icon,
    required this.text,
    required this.color,
  });

  final IconData icon;
  final String text;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(icon, size: 14, color: color),
        const SizedBox(width: 7),
        Expanded(
          child: Text(
            text,
            style: TextStyle(color: color, fontSize: 12, height: 1.35),
          ),
        ),
      ],
    );
  }
}

class _SettingsMetaPill extends StatelessWidget {
  const _SettingsMetaPill({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: tcSurface.withValues(alpha: 0.7),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: tcLine.withValues(alpha: 0.35)),
      ),
      child: Text(
        label,
        style: const TextStyle(color: tcMuted, fontSize: 10),
      ),
    );
  }
}

const _settingsScopeUser = 'user';
const _settingsScopeProject = 'project';

enum _SettingsValueType { string, number, boolean, object, list }

class _SettingsAddedValue {
  const _SettingsAddedValue({required this.key, required this.value});

  final String key;
  final dynamic value;
}

Map<String, dynamic> _settingsMapFromSettings(
  RuntimeSettings? settings,
  String permissionMode, {
  String scope = _settingsScopeProject,
}) {
  final raw = scope == _settingsScopeUser
      ? settings?.userRawJson.trim() ?? ''
      : (settings?.projectRawJson.trim().isNotEmpty == true
          ? settings!.projectRawJson.trim()
          : settings?.rawJson.trim() ?? '');
  if (raw.isNotEmpty) {
    try {
      final decoded = jsonDecode(raw);
      final normalized = _normalizeSettingsValue(decoded);
      if (normalized is Map<String, dynamic>) {
        return normalized;
      }
    } catch (_) {
      // Fall back to structured fields below when older runtimes send invalid raw data.
    }
  }
  return <String, dynamic>{
    'permissionMode': normalizePermissionMode(permissionMode),
  };
}

dynamic _normalizeSettingsValue(dynamic value) {
  if (value is Map) {
    return <String, dynamic>{
      for (final entry in value.entries)
        entry.key.toString(): _normalizeSettingsValue(entry.value),
    };
  }
  if (value is List) {
    return [for (final item in value) _normalizeSettingsValue(item)];
  }
  return value;
}

List<String> _splitSettingsList(String raw) {
  return raw
      .split(RegExp(r'[\s,]+'))
      .map((value) => value.trim())
      .where((value) => value.isNotEmpty)
      .toList();
}

String _settingsControllerKey(List<Object> path) => jsonEncode(path);

String _settingsPathLabel(List<Object> path) {
  final parts = <String>[];
  for (final segment in path) {
    if (segment is int) {
      if (parts.isEmpty) {
        parts.add('[$segment]');
      } else {
        parts[parts.length - 1] = '${parts.last}[$segment]';
      }
    } else {
      parts.add(segment.toString());
    }
  }
  return parts.join('.');
}

String _settingsFieldTitle(String key) {
  final spaced = key
      .replaceAll('_', ' ')
      .replaceAllMapped(RegExp(r'([a-z0-9])([A-Z])'),
          (match) => '${match.group(1)} ${match.group(2)}')
      .trim();
  if (spaced.isEmpty) return key;
  return spaced[0].toUpperCase() + spaced.substring(1);
}

class _ProjectRow extends StatefulWidget {
  const _ProjectRow({
    required this.project,
    required this.historyExpanded,
    required this.onTap,
    required this.onRevealInFinder,
    required this.onCloseProject,
  });

  final SidebarProject project;
  final bool historyExpanded;
  final VoidCallback onTap;
  final VoidCallback onRevealInFinder;
  final VoidCallback onCloseProject;

  @override
  State<_ProjectRow> createState() => _ProjectRowState();
}

class _ProjectRowState extends State<_ProjectRow> {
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
    final project = widget.project;
    final active = project.active;
    return MouseRegion(
      onEnter: (_) => _setHovered(true),
      onExit: (_) => _setHovered(false),
      child: Tooltip(
        message: active
            ? 'Click to ${widget.historyExpanded ? 'hide' : 'show'} chat history'
            : 'Click to open project and show chat history',
        child: InkWell(
          borderRadius: BorderRadius.circular(6),
          onTap: widget.onTap,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
            child: Row(
              children: [
                Icon(
                  active ? Icons.folder_open_outlined : Icons.folder_outlined,
                  size: 16,
                  color: tcMuted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    project.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: tcText,
                      fontSize: 13,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
                if (active) ...[
                  const SizedBox(width: 6),
                  Icon(
                    widget.historyExpanded
                        ? Icons.keyboard_arrow_down
                        : Icons.keyboard_arrow_right,
                    color: tcMuted,
                    size: 18,
                  ),
                ],
                if (project.path.trim().isNotEmpty) ...[
                  const SizedBox(width: 2),
                  _HoverReveal(
                    visible: _hovered,
                    child: Tooltip(
                      message: !kIsWeb && io.Platform.isMacOS
                          ? 'Open in Finder'
                          : 'Open folder',
                      child: IconButton(
                        visualDensity: VisualDensity.compact,
                        constraints: const BoxConstraints.tightFor(
                            width: 26, height: 26),
                        padding: EdgeInsets.zero,
                        onPressed: widget.onRevealInFinder,
                        icon: Icon(
                          !kIsWeb && io.Platform.isMacOS
                              ? Icons.folder_open_outlined
                              : Icons.open_in_new,
                          size: 15,
                          color: tcMuted,
                        ),
                      ),
                    ),
                  ),
                  _HoverReveal(
                    visible: _hovered,
                    child: Tooltip(
                      message: 'Close project',
                      child: IconButton(
                        visualDensity: VisualDensity.compact,
                        constraints: const BoxConstraints.tightFor(
                            width: 26, height: 26),
                        padding: EdgeInsets.zero,
                        onPressed: widget.onCloseProject,
                        icon: const Icon(Icons.close, size: 15, color: tcMuted),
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
}

class _ProjectHistoryTree extends StatefulWidget {
  const _ProjectHistoryTree({
    required this.history,
    required this.filteredHistory,
    required this.loading,
    required this.onNewChat,
    required this.onOpenHistory,
    required this.onArchiveHistory,
    required this.onArchiveAllHistory,
  });

  final List<ProjectChatHistoryItem> history;
  final List<ProjectChatHistoryItem> filteredHistory;
  final bool loading;
  final VoidCallback onNewChat;
  final ValueChanged<ProjectChatHistoryItem> onOpenHistory;
  final ValueChanged<ProjectChatHistoryItem> onArchiveHistory;
  final VoidCallback onArchiveAllHistory;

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
          decoration: const BoxDecoration(
            border: Border(left: BorderSide(color: tcLine)),
          ),
          child: Padding(
            padding: const EdgeInsets.only(left: 10, top: 2),
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(0, 0, 2, 2),
                  child: Row(
                    children: [
                      const Expanded(
                        child: Text(
                          'Chat history',
                          style: TextStyle(color: tcMuted, fontSize: 12),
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
                          icon: const Icon(Icons.add_comment_outlined,
                              size: 16, color: tcMuted),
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
                              icon: const Icon(Icons.archive_outlined,
                                  size: 16, color: tcMuted),
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
                if (loading && history.isEmpty)
                  const Align(
                    alignment: Alignment.centerLeft,
                    child: Padding(
                      padding: EdgeInsets.symmetric(horizontal: 0, vertical: 4),
                      child: Text(
                        'Loading chat history...',
                        style: TextStyle(color: tcMuted, fontSize: 13),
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
                        style: const TextStyle(color: tcMuted, fontSize: 13),
                      ),
                    ),
                  )
                else ...[
                  for (final item in visibleHistory)
                    _ProjectHistoryRow(
                      item: item,
                      onTap: widget.onOpenHistory,
                      onArchive: widget.onArchiveHistory,
                    ),
                  if (canToggleHistory)
                    Align(
                      alignment: Alignment.centerLeft,
                      child: TextButton.icon(
                        style: TextButton.styleFrom(
                          foregroundColor: tcMuted,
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
}

class _AddProjectDialog extends StatefulWidget {
  const _AddProjectDialog({this.validateLocalPath = true});

  final bool validateLocalPath;

  @override
  State<_AddProjectDialog> createState() => _AddProjectDialogState();
}

class _AddProjectDialogState extends State<_AddProjectDialog> {
  final _nameController = TextEditingController();
  final _pathController = TextEditingController();
  bool _choosingFolder = false;
  String? _error;

  @override
  void dispose() {
    _nameController.dispose();
    _pathController.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final path = _pathController.text.trim();
    var name = _nameController.text.trim();
    if (path.isEmpty || !path.startsWith('/')) {
      setState(() {
        _error = 'Enter an absolute project folder path.';
      });
      return;
    }
    if (!kIsWeb &&
        widget.validateLocalPath &&
        !await io.Directory(path).exists()) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = 'Project folder does not exist';
      });
      return;
    }
    if (name.isEmpty) {
      name = projectNameFromPath(path);
    }
    if (!mounted) {
      return;
    }
    Navigator.of(context).pop(SidebarProject(name: name, path: path));
  }

  Future<void> _chooseFolder() async {
    setState(() {
      _choosingFolder = true;
      _error = null;
    });
    try {
      final path = await getDirectoryPath(confirmButtonText: 'Open Project');
      if (!mounted) {
        return;
      }
      if (path == null || path.trim().isEmpty) {
        setState(() {
          _choosingFolder = false;
        });
        return;
      }
      if (!kIsWeb &&
          widget.validateLocalPath &&
          !await io.Directory(path).exists()) {
        if (!mounted) {
          return;
        }
        setState(() {
          _choosingFolder = false;
          _error = 'Project folder does not exist';
        });
        return;
      }
      _pathController.text = path;
      if (_nameController.text.trim().isEmpty) {
        _nameController.text = projectNameFromPath(path);
      }
      setState(() {
        _choosingFolder = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _choosingFolder = false;
        _error = 'Unable to open folder picker: $error';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: tcSurface,
      title: const Text('Add project', style: TextStyle(color: tcText)),
      content: SizedBox(
        width: 460,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(
              controller: _pathController,
              autofocus: true,
              style: const TextStyle(color: tcText),
              decoration: const InputDecoration(
                labelText: 'Folder path',
                hintText: '/Users/dev/workspace/my-project',
                labelStyle: TextStyle(color: tcMuted),
                enabledBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: tcLine)),
                focusedBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: tcYellow)),
              ),
              onSubmitted: (_) => _submit(),
            ),
            if (widget.validateLocalPath) ...[
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: OutlinedButton.icon(
                  onPressed: _choosingFolder ? null : _chooseFolder,
                  icon: Icon(
                    !kIsWeb && io.Platform.isMacOS
                        ? Icons.folder_open_outlined
                        : Icons.folder_outlined,
                    size: 16,
                  ),
                  label: Text(_choosingFolder
                      ? 'Opening...'
                      : !kIsWeb && io.Platform.isMacOS
                          ? 'Choose in Finder'
                          : 'Choose folder'),
                ),
              ),
            ] else ...[
              const SizedBox(height: 8),
              const Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'Enter the absolute folder path on the paired Mac. The iPhone cannot browse or validate Mac folders locally.',
                  style: TextStyle(color: tcMuted, fontSize: 12),
                ),
              ),
            ],
            const SizedBox(height: 10),
            TextField(
              controller: _nameController,
              style: const TextStyle(color: tcText),
              decoration: const InputDecoration(
                labelText: 'Display name',
                labelStyle: TextStyle(color: tcMuted),
                enabledBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: tcLine)),
                focusedBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: tcYellow)),
              ),
              onSubmitted: (_) => _submit(),
            ),
            if (_error != null) ...[
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: Text(_error!, style: const TextStyle(color: tcRed)),
              ),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _submit,
          child: const Text('Add'),
        ),
      ],
    );
  }
}

enum _PluginMarketplaceTab {
  plugins,
  skills,
}

enum _PluginAvailabilityFilter {
  all,
  enabled,
  available,
}

enum _PluginBuilderFilter {
  tasteCode,
  all,
}

class _PluginMarketplacePage extends StatefulWidget {
  const _PluginMarketplacePage({
    required this.plugins,
    required this.skills,
    required this.selectedSkill,
    required this.skillsLoading,
    required this.skillsSaving,
    required this.skillsError,
    required this.onRefresh,
    required this.onSetEnabled,
    required this.onCreateMcpGuide,
    required this.onBeginMcpOAuth,
    required this.onReturnToChat,
    required this.onRefreshSkills,
    required this.onSelectSkill,
    required this.onCreateSkill,
    required this.onSaveSkill,
    required this.onDeleteSkill,
    required this.onCopySkill,
    required this.onRunSkill,
    required this.onAddSkillToChat,
  });

  final List<PluginSummaryItem> plugins;
  final List<SkillCatalogEntry> skills;
  final SkillDetail? selectedSkill;
  final bool skillsLoading;
  final bool skillsSaving;
  final String skillsError;
  final Future<List<PluginSummaryItem>> Function() onRefresh;
  final Future<List<PluginSummaryItem>> Function(String id, bool enabled)
      onSetEnabled;
  final Future<PluginMcpGuideResult> Function(PluginMcpGuideRequest request)
      onCreateMcpGuide;
  final Future<PluginMcpOAuthBeginResult> Function({
    required String pluginId,
    required String serverName,
  }) onBeginMcpOAuth;
  final VoidCallback onReturnToChat;
  final Future<void> Function() onRefreshSkills;
  final Future<void> Function(SkillCatalogEntry skill) onSelectSkill;
  final Future<void> Function(String name, String markdown) onCreateSkill;
  final Future<void> Function(String id, String markdown) onSaveSkill;
  final Future<void> Function(String id) onDeleteSkill;
  final Future<void> Function(String id, String name) onCopySkill;
  final Future<void> Function(SkillCatalogEntry skill) onRunSkill;
  final Future<void> Function(SkillCatalogEntry skill) onAddSkillToChat;

  @override
  State<_PluginMarketplacePage> createState() => _PluginMarketplacePageState();
}

class _PluginMarketplacePageState extends State<_PluginMarketplacePage> {
  final _searchController = TextEditingController();
  late List<PluginSummaryItem> _plugins;
  _PluginMarketplaceTab _tab = _PluginMarketplaceTab.plugins;
  _PluginAvailabilityFilter _availability = _PluginAvailabilityFilter.all;
  _PluginBuilderFilter _builder = _PluginBuilderFilter.tasteCode;
  String _selectedPluginId = '';
  String? _busyId;
  String? _error;

  @override
  void initState() {
    super.initState();
    _plugins = widget.plugins;
    _searchController.addListener(_handleSearchChanged);
    if (_plugins.isEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) {
          unawaited(_refresh());
        }
      });
    }
  }

  @override
  void didUpdateWidget(covariant _PluginMarketplacePage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (_pluginListsDiffer(widget.plugins, _plugins)) {
      _plugins = widget.plugins;
      _clearMissingSelectedPlugin();
    }
  }

  @override
  void dispose() {
    _searchController
      ..removeListener(_handleSearchChanged)
      ..dispose();
    super.dispose();
  }

  void _handleSearchChanged() {
    setState(() {});
  }

  Future<void> _refresh() async {
    if (_busyId != null) {
      return;
    }
    setState(() {
      _busyId = '__refresh__';
      _error = null;
    });
    try {
      final plugins = await widget.onRefresh();
      if (!mounted) {
        return;
      }
      setState(() {
        _plugins = plugins;
        _clearMissingSelectedPlugin();
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  Future<void> _toggle(PluginSummaryItem plugin) async {
    if (_busyId != null) {
      return;
    }
    setState(() {
      _busyId = plugin.id;
      _error = null;
    });
    try {
      final plugins = await widget.onSetEnabled(plugin.id, !plugin.enabled);
      if (!mounted) {
        return;
      }
      setState(() {
        _plugins = plugins;
        _clearMissingSelectedPlugin();
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  Future<void> _openMcpGuideDialog() async {
    if (_busyId != null) {
      return;
    }
    final request = await showDialog<PluginMcpGuideRequest>(
      context: context,
      builder: (context) => const _PluginMcpGuideDialog(),
    );
    if (request == null || !mounted) {
      return;
    }
    setState(() {
      _busyId = '__mcp_guide__';
      _error = null;
    });
    try {
      final result = await widget.onCreateMcpGuide(request);
      if (!mounted) {
        return;
      }
      setState(() {
        _plugins = result.plugins;
        _selectedPluginId = result.pluginId;
        _tab = _PluginMarketplaceTab.plugins;
        _clearMissingSelectedPlugin();
      });
      showTasteCodeToast(
        context,
        'Created ${result.serverName} MCP plugin bundle',
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  Future<void> _beginMcpOAuth(
    PluginSummaryItem plugin,
    PluginMcpServerStatus server,
  ) async {
    if (_busyId != null) {
      return;
    }
    final busyKey = 'mcp-oauth:${plugin.id}:${server.declaredName}';
    setState(() {
      _busyId = busyKey;
      _error = null;
    });
    try {
      final result = await widget.onBeginMcpOAuth(
        pluginId: plugin.id,
        serverName: server.declaredName,
      );
      if (!mounted) {
        return;
      }
      final plugins = await widget.onRefresh();
      if (!mounted) {
        return;
      }
      setState(() {
        _plugins = plugins;
        _clearMissingSelectedPlugin();
      });
      final message = result.opened
          ? 'Opened OAuth authorization in your browser'
          : 'OAuth authorization URL is ready';
      showTasteCodeToast(context, message);
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  List<PluginSummaryItem> _filteredPlugins() {
    final query = _searchController.text.trim().toLowerCase();
    final items = _plugins.where((plugin) {
      final matchesAvailability = switch (_availability) {
        _PluginAvailabilityFilter.all => true,
        _PluginAvailabilityFilter.enabled => plugin.enabled,
        _PluginAvailabilityFilter.available => !plugin.enabled,
      };
      if (!matchesAvailability) {
        return false;
      }
      if (query.isEmpty) {
        return true;
      }
      final haystack = [
        plugin.id,
        plugin.name,
        plugin.description,
        plugin.kind,
        plugin.state,
      ].join(' ').toLowerCase();
      return haystack.contains(query);
    }).toList();
    items.sort((a, b) {
      if (a.enabled != b.enabled) {
        return a.enabled ? -1 : 1;
      }
      return a.name.toLowerCase().compareTo(b.name.toLowerCase());
    });
    return items;
  }

  PluginSummaryItem? _heroPlugin(List<PluginSummaryItem> visiblePlugins) {
    for (final plugin in visiblePlugins) {
      if (plugin.enabled) {
        return plugin;
      }
    }
    if (visiblePlugins.isNotEmpty) {
      return visiblePlugins.first;
    }
    if (_plugins.isNotEmpty) {
      return _plugins.first;
    }
    return null;
  }

  PluginSummaryItem? _selectedPlugin() {
    final id = _selectedPluginId.trim();
    if (id.isEmpty) {
      return null;
    }
    for (final plugin in _plugins) {
      if (plugin.id == id) {
        return plugin;
      }
    }
    return null;
  }

  void _clearMissingSelectedPlugin() {
    if (_selectedPluginId.trim().isEmpty) {
      return;
    }
    if (_plugins.any((plugin) => plugin.id == _selectedPluginId)) {
      return;
    }
    _selectedPluginId = '';
  }

  @override
  Widget build(BuildContext context) {
    final visiblePlugins = _filteredPlugins();
    final selectedPlugin = _selectedPlugin();
    final loading = _busyId == '__refresh__' && _plugins.isEmpty;
    return Material(
      color: tcConversationBackground,
      child: Column(
        children: [
          _buildTopBar(context),
          Expanded(
            child: LayoutBuilder(
              builder: (context, constraints) {
                final compact = constraints.maxWidth < 760;
                final horizontalPadding = compact ? 14.0 : 28.0;
                if (_tab == _PluginMarketplaceTab.skills) {
                  return Padding(
                    padding: EdgeInsets.fromLTRB(
                      horizontalPadding,
                      compact ? 14 : 8,
                      horizontalPadding,
                      24,
                    ),
                    child: Align(
                      alignment: Alignment.topCenter,
                      child: ConstrainedBox(
                        constraints: const BoxConstraints(maxWidth: 920),
                        child: _buildSkillsContent(compact: compact),
                      ),
                    ),
                  );
                }
                final content = selectedPlugin != null
                    ? _buildPluginDetailContent(
                        plugin: selectedPlugin,
                        compact: compact,
                      )
                    : _buildPluginsContent(
                        context: context,
                        compact: compact,
                        visiblePlugins: visiblePlugins,
                        loading: loading,
                      );
                return SingleChildScrollView(
                  padding: EdgeInsets.fromLTRB(
                    horizontalPadding,
                    compact ? 14 : 8,
                    horizontalPadding,
                    24,
                  ),
                  child: Align(
                    alignment: Alignment.topCenter,
                    child: ConstrainedBox(
                      constraints: const BoxConstraints(maxWidth: 920),
                      child: content,
                    ),
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildTopBar(BuildContext context) {
    final refreshing = _busyId == '__refresh__';
    return Container(
      height: 44,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: const BoxDecoration(
        color: tcConversationBackground,
        border: Border(bottom: BorderSide(color: Color(0x403b4352))),
      ),
      child: Row(
        children: [
          _PluginTabButton(
            label: 'Plugins',
            selected: _tab == _PluginMarketplaceTab.plugins,
            onTap: () => setState(() => _tab = _PluginMarketplaceTab.plugins),
          ),
          const SizedBox(width: 4),
          _PluginTabButton(
            label: 'Skills',
            selected: _tab == _PluginMarketplaceTab.skills,
            onTap: () {
              setState(() {
                _tab = _PluginMarketplaceTab.skills;
                _selectedPluginId = '';
              });
              if (!widget.skillsLoading && widget.skills.isEmpty) {
                unawaited(widget.onRefreshSkills());
              }
            },
          ),
          const Spacer(),
          _PluginTopButton(
            icon: refreshing ? null : Icons.settings_outlined,
            label: 'Manage',
            busy: refreshing,
            onTap: refreshing ? null : () => unawaited(_refresh()),
          ),
          const SizedBox(width: 8),
          PopupMenuButton<String>(
            tooltip: 'Create plugin',
            color: const Color(0xff242424),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(10),
              side: const BorderSide(color: Color(0xff393939)),
            ),
            onSelected: (value) {
              if (value == 'mcp') {
                unawaited(_openMcpGuideDialog());
              } else {
                showTasteCodeToast(context, 'Create plugin is not wired yet');
              }
            },
            itemBuilder: (context) => const [
              PopupMenuItem(
                value: 'mcp',
                child: Text('MCP server'),
              ),
              PopupMenuItem(
                value: 'local',
                child: Text('Local plugin'),
              ),
              PopupMenuItem(
                value: 'import',
                child: Text('Import folder'),
              ),
            ],
            child: _PluginTopButton(
              icon: Icons.expand_more,
              label: _busyId == '__mcp_guide__' ? 'Creating' : 'Create',
              busy: _busyId == '__mcp_guide__',
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildPluginsContent({
    required BuildContext context,
    required bool compact,
    required List<PluginSummaryItem> visiblePlugins,
    required bool loading,
  }) {
    final heroPlugin = _heroPlugin(visiblePlugins);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(
          child: Text(
            'Make TasteCode work your way',
            textAlign: TextAlign.center,
            style: TextStyle(
              color: tcText,
              fontSize: compact ? 16 : 18,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
              height: 1.08,
            ),
          ),
        ),
        SizedBox(height: compact ? 16 : 22),
        _buildSearchAndFilters(compact: compact),
        SizedBox(height: compact ? 16 : 22),
        _PluginHeroBanner(
          plugin: heroPlugin,
          compact: compact,
          onTryInChat: widget.onReturnToChat,
        ),
        SizedBox(height: compact ? 18 : 24),
        const _PluginSectionHeader(label: 'Featured'),
        if (_error != null) ...[
          const SizedBox(height: 14),
          _PluginErrorBanner(message: _error!),
        ],
        if (loading) ...[
          const SizedBox(height: 28),
          const Center(
            child: SizedBox(
              width: 26,
              height: 26,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          ),
        ] else if (visiblePlugins.isEmpty) ...[
          const SizedBox(height: 22),
          const _PluginEmptyState(label: 'No plugins found.'),
        ] else ...[
          const SizedBox(height: 10),
          _PluginFeaturedGrid(
            plugins: visiblePlugins,
            busyId: _busyId,
            compact: compact,
            onOpen: (plugin) => setState(() => _selectedPluginId = plugin.id),
            onToggle: (plugin) => unawaited(_toggle(plugin)),
          ),
        ],
      ],
    );
  }

  Widget _buildSkillsContent({required bool compact}) {
    return SkillsManagerPage(
      skills: List.unmodifiable(widget.skills),
      selectedSkill: widget.selectedSkill,
      loading: widget.skillsLoading,
      saving: widget.skillsSaving,
      error: widget.skillsError,
      onRefresh: widget.onRefreshSkills,
      onSelectSkill: widget.onSelectSkill,
      onCreateSkill: widget.onCreateSkill,
      onSaveSkill: widget.onSaveSkill,
      onDeleteSkill: widget.onDeleteSkill,
      onCopySkill: widget.onCopySkill,
      onRunSkill: widget.onRunSkill,
      onAddSkillToChat: widget.onAddSkillToChat,
    );
  }

  Widget _buildSearchAndFilters({required bool compact}) {
    final searchField = SizedBox(
      height: 34,
      child: TextField(
        controller: _searchController,
        style: const TextStyle(color: tcText, fontSize: 13),
        cursorColor: tcText,
        decoration: InputDecoration(
          hintText: 'Search plugins',
          hintStyle: const TextStyle(color: Color(0xff8f8f8f)),
          prefixIcon: const Icon(
            Icons.search,
            color: Color(0xff9a9a9a),
            size: 17,
          ),
          filled: true,
          fillColor: tcSurface,
          contentPadding: const EdgeInsets.symmetric(vertical: 0),
          border: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: tcLine),
          ),
          enabledBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: tcLine),
          ),
          focusedBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: tcMuted),
          ),
        ),
      ),
    );
    final filters = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        PopupMenuButton<_PluginBuilderFilter>(
          tooltip: 'Filter builders',
          color: const Color(0xff242424),
          initialValue: _builder,
          onSelected: (value) => setState(() => _builder = value),
          itemBuilder: (context) => const [
            PopupMenuItem(
              value: _PluginBuilderFilter.tasteCode,
              child: Text('Built by TasteCode'),
            ),
            PopupMenuItem(
              value: _PluginBuilderFilter.all,
              child: Text('All builders'),
            ),
          ],
          child: _PluginFilterPill(label: _builderLabel(_builder)),
        ),
        const SizedBox(width: 8),
        PopupMenuButton<_PluginAvailabilityFilter>(
          tooltip: 'Filter plugins',
          color: const Color(0xff242424),
          initialValue: _availability,
          onSelected: (value) => setState(() => _availability = value),
          itemBuilder: (context) => const [
            PopupMenuItem(
              value: _PluginAvailabilityFilter.all,
              child: Text('All'),
            ),
            PopupMenuItem(
              value: _PluginAvailabilityFilter.enabled,
              child: Text('Enabled'),
            ),
            PopupMenuItem(
              value: _PluginAvailabilityFilter.available,
              child: Text('Available'),
            ),
          ],
          child: _PluginFilterPill(label: _availabilityLabel(_availability)),
        ),
      ],
    );
    if (compact) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          searchField,
          const SizedBox(height: 10),
          Align(alignment: Alignment.centerLeft, child: filters),
        ],
      );
    }
    return Row(
      children: [
        Expanded(child: searchField),
        const SizedBox(width: 12),
        filters,
      ],
    );
  }

  Widget _buildPluginDetailContent({
    required PluginSummaryItem plugin,
    required bool compact,
  }) {
    final busy = _busyId == plugin.id;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Align(
          alignment: Alignment.centerLeft,
          child: _PluginBackButton(
            onTap: () => setState(() => _selectedPluginId = ''),
          ),
        ),
        const SizedBox(height: 14),
        _PluginDetailHeader(
          plugin: plugin,
          busy: busy,
          onToggle: () => unawaited(_toggle(plugin)),
        ),
        const SizedBox(height: 18),
        if (plugin.lastError.trim().isNotEmpty) ...[
          _PluginErrorBanner(message: plugin.lastError.trim()),
          const SizedBox(height: 14),
        ],
        if (compact)
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _PluginDetailMain(
                plugin: plugin,
                busyId: _busyId,
                onConnectOAuth: (server) =>
                    unawaited(_beginMcpOAuth(plugin, server)),
              ),
              const SizedBox(height: 14),
              _PluginDetailMeta(plugin: plugin),
            ],
          )
        else
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                flex: 3,
                child: _PluginDetailMain(
                  plugin: plugin,
                  busyId: _busyId,
                  onConnectOAuth: (server) =>
                      unawaited(_beginMcpOAuth(plugin, server)),
                ),
              ),
              const SizedBox(width: 18),
              Expanded(flex: 2, child: _PluginDetailMeta(plugin: plugin)),
            ],
          ),
      ],
    );
  }
}

class _PluginMcpGuideDialog extends StatefulWidget {
  const _PluginMcpGuideDialog();

  @override
  State<_PluginMcpGuideDialog> createState() => _PluginMcpGuideDialogState();
}

class _PluginMcpGuideDialogState extends State<_PluginMcpGuideDialog> {
  final _sourceController = TextEditingController();
  final _serverController = TextEditingController();
  final _bundleController = TextEditingController(text: 'user-mcp');
  final _secretKeyController = TextEditingController();
  final _secretPromptController = TextEditingController();
  final _smokeNameController = TextEditingController(text: 'list tools');
  final _smokeToolController = TextEditingController();
  String? _error;

  @override
  void dispose() {
    _sourceController.dispose();
    _serverController.dispose();
    _bundleController.dispose();
    _secretKeyController.dispose();
    _secretPromptController.dispose();
    _smokeNameController.dispose();
    _smokeToolController.dispose();
    super.dispose();
  }

  void _submit() {
    final source = _sourceController.text.trim();
    final serverName = _serverController.text.trim();
    final smokeTool = _smokeToolController.text.trim();
    if (source.isEmpty || serverName.isEmpty || smokeTool.isEmpty) {
      setState(() {
        _error = 'Source, server name, and smoke-test tool are required.';
      });
      return;
    }
    final secretKey = _secretKeyController.text.trim();
    final secrets = <String, String>{};
    if (secretKey.isNotEmpty) {
      secrets[secretKey] = _secretPromptController.text.trim().isEmpty
          ? secretKey
          : _secretPromptController.text.trim();
    }
    Navigator.of(context).pop(
      PluginMcpGuideRequest(
        source: source,
        serverName: serverName,
        bundleName: _bundleController.text.trim().isEmpty
            ? 'user-mcp'
            : _bundleController.text.trim(),
        requiredSecrets: secrets,
        smokeTests: [
          PluginMcpSmokeTestSpec(
            name: _smokeNameController.text.trim().isEmpty
                ? smokeTool
                : _smokeNameController.text.trim(),
            tool: smokeTool,
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: tcSurface,
      title: const Text('Add MCP server', style: TextStyle(color: tcText)),
      content: SizedBox(
        width: 520,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const Text(
                'Create a user plugin bundle from an install command, local project path, or repository URL. Secret values are never requested here.',
                style: TextStyle(color: tcMuted, fontSize: 12, height: 1.35),
              ),
              const SizedBox(height: 12),
              _PluginGuideTextField(
                controller: _sourceController,
                label: 'Source',
                hint: 'npx -y @modelcontextprotocol/server-github',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _serverController,
                label: 'Server name',
                hint: 'github',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _bundleController,
                label: 'Plugin bundle',
                hint: 'user-mcp',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _secretKeyController,
                label: 'Required secret key (optional)',
                hint: 'GITHUB_TOKEN',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _secretPromptController,
                label: 'Secret prompt (optional)',
                hint: 'GitHub token',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _smokeNameController,
                label: 'Smoke test name',
                hint: 'list tools',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _smokeToolController,
                label: 'Smoke test tool',
                hint: 'search_repositories',
              ),
              if (_error != null) ...[
                const SizedBox(height: 10),
                Text(_error!,
                    style: const TextStyle(color: tcRed, fontSize: 12)),
              ],
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).maybePop(),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _submit,
          child: const Text('Create MCP plugin'),
        ),
      ],
    );
  }
}

class _PluginGuideTextField extends StatelessWidget {
  const _PluginGuideTextField({
    required this.controller,
    required this.label,
    required this.hint,
  });

  final TextEditingController controller;
  final String label;
  final String hint;

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      style: const TextStyle(color: tcText, fontSize: 13),
      decoration: InputDecoration(
        labelText: label,
        labelStyle: const TextStyle(color: tcMuted),
        hintText: hint,
        hintStyle: const TextStyle(color: Color(0xff777777)),
        isDense: true,
        filled: true,
        fillColor: tcSidebarBackground,
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: const BorderSide(color: tcLine),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: const BorderSide(color: tcLine),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: const BorderSide(color: tcBlue),
        ),
      ),
    );
  }
}

class _PluginTabButton extends StatelessWidget {
  const _PluginTabButton({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: selected ? tcSoftGrey.withValues(alpha: 0.62) : Colors.transparent,
      borderRadius: BorderRadius.circular(8),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: SizedBox(
          height: 32,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10),
            child: Center(
              child: Text(
                label,
                style: TextStyle(
                  color: selected ? tcText : const Color(0xff8f8f8f),
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginTopButton extends StatelessWidget {
  const _PluginTopButton({
    required this.label,
    this.icon,
    this.onTap,
    this.busy = false,
  });

  final String label;
  final IconData? icon;
  final VoidCallback? onTap;
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final child = Container(
      height: 32,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: tcSurface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: tcLine),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (busy) ...[
            const SizedBox(
              width: 16,
              height: 16,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
            const SizedBox(width: 8),
          ] else if (icon != null) ...[
            Icon(icon, size: 15, color: tcText),
            const SizedBox(width: 6),
          ],
          Text(
            label,
            style: const TextStyle(
              color: tcText,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ],
      ),
    );
    if (onTap == null) {
      return child;
    }
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: child,
      ),
    );
  }
}

class _PluginFilterPill extends StatelessWidget {
  const _PluginFilterPill({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 34,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: tcSurface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: tcLine),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            label,
            style: const TextStyle(
              color: tcText,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(width: 4),
          const Icon(Icons.keyboard_arrow_down, color: tcMuted, size: 16),
        ],
      ),
    );
  }
}

class _PluginBackButton extends StatelessWidget {
  const _PluginBackButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: const SizedBox(
          height: 30,
          child: Padding(
            padding: EdgeInsets.symmetric(horizontal: 8),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.arrow_back, color: tcMuted, size: 15),
                SizedBox(width: 6),
                Text(
                  'Plugins',
                  style: TextStyle(
                    color: tcMuted,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginDetailHeader extends StatelessWidget {
  const _PluginDetailHeader({
    required this.plugin,
    required this.busy,
    required this.onToggle,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.fromLTRB(4, 0, 4, 14),
      decoration: const BoxDecoration(
        border: Border(bottom: BorderSide(color: Color(0x403b4352))),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _PluginLogoMark(plugin: plugin, size: 46),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  plugin.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: tcText,
                    fontSize: 16,
                    height: 1.15,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                const SizedBox(height: 5),
                Text(
                  _pluginSubtitle(plugin),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: tcMuted,
                    fontSize: 12,
                    height: 1.3,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                const SizedBox(height: 9),
                Wrap(
                  spacing: 7,
                  runSpacing: 7,
                  children: [
                    _PluginDetailPill(
                      label: plugin.enabled ? 'Enabled' : 'Available',
                      color: plugin.enabled ? tcGreen : tcMuted,
                    ),
                    if (plugin.kind.trim().isNotEmpty)
                      _PluginDetailPill(label: plugin.kind, color: tcBlue),
                    _PluginDetailPill(
                      label: '${plugin.toolCount} tools',
                      color: tcMuted,
                    ),
                    if (plugin.version.trim().isNotEmpty)
                      _PluginDetailPill(
                        label: 'v${plugin.version}',
                        color: tcMuted,
                      ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          _PluginInstallControl(
            enabled: plugin.enabled,
            busy: busy,
            onTap: onToggle,
          ),
        ],
      ),
    );
  }
}

class _PluginDetailMain extends StatelessWidget {
  const _PluginDetailMain({
    required this.plugin,
    required this.busyId,
    required this.onConnectOAuth,
  });

  final PluginSummaryItem plugin;
  final String? busyId;
  final ValueChanged<PluginMcpServerStatus> onConnectOAuth;

  @override
  Widget build(BuildContext context) {
    final features = _pluginFeatureItems(plugin);
    final includes = _pluginIncludeItems(plugin);
    final guide = _pluginGuideItems(plugin);
    final useCases = _pluginUseCaseItems(plugin);
    final mcpServers = plugin.mcp.servers;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (includes.isNotEmpty) ...[
          _PluginDetailSection(
            title: 'Includes',
            children: [
              for (final item in includes) _PluginIncludeRow(item: item),
            ],
          ),
          const SizedBox(height: 14),
        ],
        _PluginDetailSection(
          title: 'Features',
          children: [
            for (final item in features)
              _PluginDetailBullet(title: item.title, body: item.body),
          ],
        ),
        const SizedBox(height: 14),
        if (mcpServers.isNotEmpty) ...[
          _PluginDetailSection(
            title: 'MCP Client Servers',
            children: [
              for (var i = 0; i < mcpServers.length; i += 1) ...[
                _PluginMcpServerDetailCard(
                  server: mcpServers[i],
                  busy: busyId ==
                      'mcp-oauth:${plugin.id}:${mcpServers[i].declaredName}',
                  onConnectOAuth: () => onConnectOAuth(mcpServers[i]),
                ),
                if (i != mcpServers.length - 1) const SizedBox(height: 10),
              ],
            ],
          ),
          const SizedBox(height: 14),
        ],
        _PluginDetailSection(
          title: 'User Guide',
          children: [
            for (var i = 0; i < guide.length; i += 1)
              _PluginDetailStep(number: i + 1, text: guide[i]),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Use Cases',
          children: [
            for (final item in useCases)
              _PluginDetailBullet(title: item.title, body: item.body),
          ],
        ),
      ],
    );
  }
}

class _PluginMcpServerDetailCard extends StatelessWidget {
  const _PluginMcpServerDetailCard({
    required this.server,
    required this.busy,
    required this.onConnectOAuth,
  });

  final PluginMcpServerStatus server;
  final bool busy;
  final VoidCallback onConnectOAuth;

  @override
  Widget build(BuildContext context) {
    final name = server.declaredName.trim().isEmpty
        ? server.runtimeName.trim()
        : server.declaredName.trim();
    final transport =
        server.transport.trim().isEmpty ? 'stdio' : server.transport.trim();
    final url = server.url.trim();
    final oauthLabel = _pluginMcpOAuthLabel(server);
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: const Color(0xff151923),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x663b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.center,
            children: [
              Expanded(
                child: Text(
                  name.isEmpty ? 'MCP server' : name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: tcText,
                    fontSize: 12,
                    height: 1.25,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              if (server.usesOAuth) ...[
                const SizedBox(width: 8),
                _PluginMcpOAuthButton(
                  label: _pluginMcpOAuthButtonLabel(server),
                  busy: busy,
                  enabled: server.canOAuthConnect && !busy,
                  onPressed: onConnectOAuth,
                ),
              ],
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _PluginDetailPill(label: transport, color: tcMuted),
              _PluginDetailPill(
                label: _pluginMcpAuthLabel(server),
                color: server.usesOAuth ? const Color(0xff9fc1ff) : tcMuted,
              ),
              if (oauthLabel.isNotEmpty)
                _PluginDetailPill(label: oauthLabel, color: tcMuted),
              _PluginDetailPill(
                label: _pluginMcpServerStateLabel(server),
                color: server.isReady ? const Color(0xff88c999) : tcMuted,
              ),
            ],
          ),
          if (url.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text(
              url,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: tcMuted,
                fontSize: 11,
                height: 1.3,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _PluginMcpOAuthButton extends StatelessWidget {
  const _PluginMcpOAuthButton({
    required this.label,
    required this.busy,
    required this.enabled,
    required this.onPressed,
  });

  final String label;
  final bool busy;
  final bool enabled;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 30,
      child: TextButton.icon(
        onPressed: enabled ? onPressed : null,
        icon: busy
            ? const SizedBox(
                width: 14,
                height: 14,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            : const Icon(Icons.login, size: 15),
        label: Text(
          busy ? 'Connecting' : label,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
        style: TextButton.styleFrom(
          backgroundColor: const Color(0xff242424),
          foregroundColor: tcText,
          disabledForegroundColor: tcMuted,
          padding: const EdgeInsets.symmetric(horizontal: 10),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(8),
            side: const BorderSide(color: Color(0x663b4352)),
          ),
          textStyle: const TextStyle(
            fontSize: 12,
            height: 1,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

String _pluginMcpAuthLabel(PluginMcpServerStatus server) {
  final authType = server.authType.trim().toLowerCase();
  if (authType == 'oauth') {
    return 'OAuth';
  }
  if (authType == 'headers') {
    return 'Headers';
  }
  if (authType == 'env') {
    return 'Env';
  }
  return server.authRequired ? 'Auth required' : 'No auth';
}

String _pluginMcpOAuthLabel(PluginMcpServerStatus server) {
  if (!server.usesOAuth) {
    return '';
  }
  final status = server.oauthStatus.trim().toLowerCase();
  if (status == 'authenticated') {
    return 'Authenticated';
  }
  if (status == 'auth_required') {
    return 'Needs auth';
  }
  if (status == 'not_configured' || !server.canOAuthConnect) {
    return 'Not configured';
  }
  if (status == 'error') {
    return 'Auth error';
  }
  if (status.isEmpty) {
    return 'Needs auth';
  }
  return status.replaceAll('_', ' ');
}

String _pluginMcpOAuthButtonLabel(PluginMcpServerStatus server) {
  if (!server.canOAuthConnect) {
    return 'Not configured';
  }
  return server.oauthStatus.trim().toLowerCase() == 'authenticated'
      ? 'Reconnect'
      : 'Connect';
}

String _pluginMcpServerStateLabel(PluginMcpServerStatus server) {
  if (server.isReady) {
    return 'Ready';
  }
  if (server.isBlocked) {
    return 'Blocked';
  }
  final state = server.state.trim();
  if (state.isEmpty) {
    return 'Declared';
  }
  return state.replaceAll('_', ' ');
}

class _PluginDetailMeta extends StatelessWidget {
  const _PluginDetailMeta({required this.plugin});

  final PluginSummaryItem plugin;

  @override
  Widget build(BuildContext context) {
    final actions = _pluginActionItems(plugin);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _PluginDetailSection(
          title: 'Information',
          children: [
            _PluginInfoRow(label: 'Plugin ID', value: plugin.id),
            _PluginInfoRow(label: 'Author', value: _pluginAuthor(plugin)),
            _PluginInfoRow(label: 'Origin', value: _pluginOrigin(plugin)),
            _PluginInfoRow(label: 'Kind', value: _pluginKindLabel(plugin)),
            _PluginInfoRow(
              label: 'Right Panel',
              value: plugin.hasRightSidebarTabs ? 'Supported' : 'Not declared',
            ),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Privacy',
          children: [
            Text(
              _pluginPrivacyText(plugin),
              style: const TextStyle(
                color: tcMuted,
                fontSize: 12,
                height: 1.35,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Actions',
          children: actions.isEmpty
              ? const [
                  Text(
                    'No plugin actions are declared for this UI.',
                    style: TextStyle(
                      color: tcMuted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ]
              : [
                  for (final item in actions)
                    _PluginDetailBullet(title: item.title, body: item.body),
                ],
        ),
      ],
    );
  }
}

class _PluginDetailSection extends StatelessWidget {
  const _PluginDetailSection({
    required this.title,
    required this.children,
  });

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: tcSurface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x663b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: const TextStyle(
              color: tcText,
              fontSize: 13,
              height: 1.2,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(height: 10),
          ...children,
        ],
      ),
    );
  }
}

class _PluginIncludeRow extends StatelessWidget {
  const _PluginIncludeRow({required this.item});

  final _PluginIncludeItem item;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 34,
            height: 34,
            decoration: BoxDecoration(
              color: const Color(0xff151923),
              shape: BoxShape.circle,
              border: Border.all(color: const Color(0x663b4352)),
            ),
            child: Icon(item.icon, color: tcMuted, size: 17),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text.rich(
                  TextSpan(
                    children: [
                      TextSpan(text: item.title),
                      TextSpan(
                        text: '  ${item.kind}',
                        style: const TextStyle(color: tcMuted),
                      ),
                    ],
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: tcText,
                    fontSize: 12,
                    height: 1.25,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (item.body.trim().isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    item.body,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: tcMuted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: tcAppFontWeight,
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

class _PluginDetailBullet extends StatelessWidget {
  const _PluginDetailBullet({
    required this.title,
    required this.body,
  });

  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Padding(
            padding: EdgeInsets.only(top: 5),
            child: Icon(Icons.circle, size: 5, color: tcMuted),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: const TextStyle(
                    color: tcText,
                    fontSize: 12,
                    height: 1.25,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (body.trim().isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    body,
                    style: const TextStyle(
                      color: tcMuted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: tcAppFontWeight,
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

class _PluginDetailStep extends StatelessWidget {
  const _PluginDetailStep({required this.number, required this.text});

  final int number;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 18,
            height: 18,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: const Color(0xff191d26),
              borderRadius: BorderRadius.circular(9),
              border: Border.all(color: const Color(0x663b4352)),
            ),
            child: Text(
              '$number',
              style: const TextStyle(
                color: tcMuted,
                fontSize: 10,
                height: 1,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: const TextStyle(
                color: tcMuted,
                fontSize: 12,
                height: 1.35,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginInfoRow extends StatelessWidget {
  const _PluginInfoRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final displayValue = value.trim().isEmpty ? 'Unknown' : value.trim();
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 86,
            child: Text(
              label,
              style: const TextStyle(
                color: tcMuted,
                fontSize: 11,
                height: 1.25,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          Expanded(
            child: Text(
              displayValue,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: tcText,
                fontSize: 12,
                height: 1.25,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginDetailPill extends StatelessWidget {
  const _PluginDetailPill({
    required this.label,
    required this.color,
  });

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.24)),
      ),
      child: Text(
        label,
        style: TextStyle(
          color: color,
          fontSize: 10,
          height: 1.1,
          fontWeight: tcAppFontWeight,
        ),
      ),
    );
  }
}

class _PluginHeroBanner extends StatelessWidget {
  const _PluginHeroBanner({
    required this.plugin,
    required this.compact,
    required this.onTryInChat,
  });

  final PluginSummaryItem? plugin;
  final bool compact;
  final VoidCallback onTryInChat;

  @override
  Widget build(BuildContext context) {
    final currentPlugin = plugin;
    return ClipRRect(
      borderRadius: BorderRadius.circular(20),
      child: SizedBox(
        height: compact ? 150 : 170,
        child: Stack(
          fit: StackFit.expand,
          children: [
            const CustomPaint(painter: _PluginAbstractBannerPainter()),
            Container(color: const Color(0x33101016)),
            Align(
              alignment: Alignment.center,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 24),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    _PluginHeroPrompt(plugin: currentPlugin),
                    const SizedBox(height: 24),
                    _PluginTryButton(onTap: onTryInChat),
                  ],
                ),
              ),
            ),
            Positioned(
              right: 24,
              top: 0,
              bottom: 0,
              child: Center(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: List.generate(5, (index) {
                    return Container(
                      width: 7,
                      height: 7,
                      margin: const EdgeInsets.symmetric(vertical: 4),
                      decoration: BoxDecoration(
                        color: index == 0
                            ? const Color(0xff050505)
                            : const Color(0x55111118),
                        shape: BoxShape.circle,
                      ),
                    );
                  }),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _PluginHeroPrompt extends StatelessWidget {
  const _PluginHeroPrompt({required this.plugin});

  final PluginSummaryItem? plugin;

  @override
  Widget build(BuildContext context) {
    final currentPlugin = plugin;
    final title = currentPlugin?.name.trim().isNotEmpty == true
        ? currentPlugin!.name.trim()
        : 'Plugins';
    final action = _pluginHeroAction(currentPlugin);
    return Container(
      constraints: const BoxConstraints(maxWidth: 540),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0xee17171d),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: const Color(0x555c5c68)),
        boxShadow: const [
          BoxShadow(
            color: Color(0x66000000),
            blurRadius: 18,
            offset: Offset(0, 10),
          ),
        ],
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          _PluginLogoMark(plugin: currentPlugin, size: 20, compact: true),
          const SizedBox(width: 7),
          Flexible(
            child: Text.rich(
              TextSpan(
                children: [
                  TextSpan(
                    text: '$title ',
                    style: const TextStyle(
                      color: Color(0xffffa9a1),
                      fontWeight: tcAppStrongFontWeight,
                    ),
                  ),
                  TextSpan(text: action),
                ],
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: tcText,
                fontSize: 13,
                height: 1.1,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginTryButton extends StatelessWidget {
  const _PluginTryButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.white,
      borderRadius: BorderRadius.circular(9),
      child: InkWell(
        borderRadius: BorderRadius.circular(9),
        onTap: onTap,
        child: const SizedBox(
          height: 34,
          child: Padding(
            padding: EdgeInsets.symmetric(horizontal: 14),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.forum_outlined, color: Color(0xff242424), size: 16),
                SizedBox(width: 6),
                Text(
                  'Try in chat',
                  style: TextStyle(
                    color: Color(0xff242424),
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginSectionHeader extends StatelessWidget {
  const _PluginSectionHeader({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: const TextStyle(
            color: tcText,
            fontSize: 14,
            fontWeight: tcAppFontWeight,
          ),
        ),
        const SizedBox(height: 9),
        const Divider(color: Color(0xff272727), height: 1),
      ],
    );
  }
}

class _PluginFeaturedGrid extends StatelessWidget {
  const _PluginFeaturedGrid({
    required this.plugins,
    required this.busyId,
    required this.compact,
    required this.onOpen,
    required this.onToggle,
  });

  final List<PluginSummaryItem> plugins;
  final String? busyId;
  final bool compact;
  final ValueChanged<PluginSummaryItem> onOpen;
  final ValueChanged<PluginSummaryItem> onToggle;

  @override
  Widget build(BuildContext context) {
    if (compact) {
      return Column(
        children: [
          for (final plugin in plugins)
            _PluginFeaturedRow(
              plugin: plugin,
              busy: busyId == plugin.id,
              onOpen: () => onOpen(plugin),
              onToggle: () => onToggle(plugin),
            ),
        ],
      );
    }
    final left = <PluginSummaryItem>[];
    final right = <PluginSummaryItem>[];
    for (var i = 0; i < plugins.length; i += 1) {
      (i.isEven ? left : right).add(plugins[i]);
    }
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          child: Column(
            children: [
              for (final plugin in left)
                _PluginFeaturedRow(
                  plugin: plugin,
                  busy: busyId == plugin.id,
                  onOpen: () => onOpen(plugin),
                  onToggle: () => onToggle(plugin),
                ),
            ],
          ),
        ),
        const SizedBox(width: 24),
        Expanded(
          child: Column(
            children: [
              for (final plugin in right)
                _PluginFeaturedRow(
                  plugin: plugin,
                  busy: busyId == plugin.id,
                  onOpen: () => onOpen(plugin),
                  onToggle: () => onToggle(plugin),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

class _PluginFeaturedRow extends StatelessWidget {
  const _PluginFeaturedRow({
    required this.plugin,
    required this.busy,
    required this.onOpen,
    required this.onToggle,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final VoidCallback onOpen;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final subtitle = plugin.lastError.trim().isNotEmpty
        ? plugin.lastError.trim()
        : _pluginSubtitle(plugin);
    final subtitleColor =
        plugin.lastError.trim().isNotEmpty ? tcRed : const Color(0xffababab);
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onOpen,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 60),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 8),
            child: Row(
              children: [
                _PluginLogoMark(plugin: plugin, size: 38),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        plugin.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: tcText,
                          fontSize: 13,
                          fontWeight: tcAppFontWeight,
                          height: 1.1,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        subtitle,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: subtitleColor,
                          fontSize: 12,
                          fontWeight: tcAppFontWeight,
                          height: 1.16,
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                _PluginInstallControl(
                  enabled: plugin.enabled,
                  busy: busy,
                  onTap: onToggle,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginInstallControl extends StatelessWidget {
  const _PluginInstallControl({
    required this.enabled,
    required this.busy,
    required this.onTap,
  });

  final bool enabled;
  final bool busy;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    if (busy) {
      return const SizedBox(
        width: 32,
        height: 32,
        child: Center(
          child: SizedBox(
            width: 16,
            height: 16,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
        ),
      );
    }
    if (enabled) {
      return Tooltip(
        message: 'Disable plugin',
        child: InkResponse(
          radius: 22,
          onTap: onTap,
          child: const SizedBox(
            width: 32,
            height: 32,
            child: Icon(Icons.check, color: Color(0xff777777), size: 18),
          ),
        ),
      );
    }
    return Tooltip(
      message: 'Enable plugin',
      child: InkResponse(
        radius: 22,
        onTap: onTap,
        child: Container(
          width: 32,
          height: 32,
          decoration: const BoxDecoration(
            color: Color(0xff242424),
            shape: BoxShape.circle,
          ),
          child: const Icon(Icons.add, color: tcText, size: 20),
        ),
      ),
    );
  }
}

class _PluginLogoMark extends StatelessWidget {
  const _PluginLogoMark({
    required this.plugin,
    required this.size,
    this.compact = false,
  });

  final PluginSummaryItem? plugin;
  final double size;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final style = _pluginLogoStyle(plugin);
    final radius = compact ? 5.0 : 9.0;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: style.background,
        borderRadius: BorderRadius.circular(radius),
        border: Border.all(color: style.border),
      ),
      child: Center(
        child: Icon(style.icon, color: style.foreground, size: size * 0.56),
      ),
    );
  }
}

class _PluginErrorBanner extends StatelessWidget {
  const _PluginErrorBanner({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: const Color(0x22ff6b8a),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x55ff6b8a)),
      ),
      child: Text(
        message,
        maxLines: 3,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(color: tcRed, fontSize: 12),
      ),
    );
  }
}

class _PluginEmptyState extends StatelessWidget {
  const _PluginEmptyState({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 30),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.extension_outlined, color: Color(0xff777777)),
            const SizedBox(height: 10),
            Text(
              label,
              style: const TextStyle(
                color: Color(0xff9a9a9a),
                fontSize: 13,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _PluginAbstractBannerPainter extends CustomPainter {
  const _PluginAbstractBannerPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final rect = Offset.zero & size;
    final base = Paint()
      ..shader = ui.Gradient.linear(
        rect.topLeft,
        rect.bottomRight,
        const [
          Color(0xff11306d),
          Color(0xff22218c),
          Color(0xff72507e),
        ],
        const [0, 0.56, 1],
      );
    canvas.drawRect(rect, base);

    final leftBand = Path()
      ..moveTo(-size.width * 0.12, size.height * 0.08)
      ..cubicTo(
        size.width * 0.22,
        size.height * 0.12,
        size.width * 0.28,
        size.height * 0.7,
        size.width * 0.57,
        size.height * 0.84,
      )
      ..lineTo(size.width * 0.38, size.height * 1.15)
      ..cubicTo(
        size.width * 0.06,
        size.height * 0.88,
        -size.width * 0.08,
        size.height * 0.58,
        -size.width * 0.12,
        size.height * 0.08,
      )
      ..close();
    canvas.drawPath(
      leftBand,
      Paint()
        ..shader = ui.Gradient.linear(
          Offset(0, size.height * 0.1),
          Offset(size.width * 0.55, size.height),
          const [
            Color(0x8cd5dfd4),
            Color(0x2d89a8ff),
            Color(0x00000000),
          ],
          const [0, 0.56, 1],
        ),
    );

    final topRibbon = Path()
      ..moveTo(size.width * 0.35, -size.height * 0.08)
      ..cubicTo(
        size.width * 0.55,
        size.height * 0.22,
        size.width * 0.72,
        size.height * 0.3,
        size.width * 1.08,
        size.height * 0.12,
      )
      ..lineTo(size.width * 1.08, size.height * 0.52)
      ..cubicTo(
        size.width * 0.75,
        size.height * 0.64,
        size.width * 0.6,
        size.height * 0.42,
        size.width * 0.44,
        size.height * 0.22,
      )
      ..close();
    canvas.drawPath(
      topRibbon,
      Paint()
        ..shader = ui.Gradient.linear(
          Offset(size.width * 0.38, 0),
          Offset(size.width, size.height * 0.46),
          const [
            Color(0x666668b8),
            Color(0x4a4a2c84),
            Color(0x00000000),
          ],
          const [0, 0.62, 1],
        ),
    );

    final rightVeil = Path()
      ..moveTo(size.width * 0.82, -size.height * 0.1)
      ..cubicTo(
        size.width * 0.78,
        size.height * 0.28,
        size.width * 0.86,
        size.height * 0.66,
        size.width * 0.96,
        size.height * 1.1,
      )
      ..lineTo(size.width * 1.12, size.height * 1.1)
      ..lineTo(size.width * 1.12, -size.height * 0.1)
      ..close();
    canvas.drawPath(
      rightVeil,
      Paint()
        ..shader = ui.Gradient.linear(
          Offset(size.width * 0.78, 0),
          Offset(size.width, size.height),
          const [
            Color(0x3ffff1df),
            Color(0x23d3c6ff),
            Color(0x00000000),
          ],
          const [0, 0.5, 1],
        ),
    );

    canvas.drawRect(rect, Paint()..color = const Color(0x20020b20));
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}

class _PluginLogoStyle {
  const _PluginLogoStyle({
    required this.icon,
    required this.background,
    required this.foreground,
    required this.border,
  });

  final IconData icon;
  final Color background;
  final Color foreground;
  final Color border;
}

class _PluginDetailItem {
  const _PluginDetailItem({required this.title, required this.body});

  final String title;
  final String body;
}

class _PluginIncludeItem {
  const _PluginIncludeItem({
    required this.title,
    required this.kind,
    required this.body,
    required this.icon,
  });

  final String title;
  final String kind;
  final String body;
  final IconData icon;
}

bool _pluginListsDiffer(
  List<PluginSummaryItem> left,
  List<PluginSummaryItem> right,
) {
  if (left.length != right.length) {
    return true;
  }
  for (var i = 0; i < left.length; i += 1) {
    if (left[i].id != right[i].id ||
        left[i].enabled != right[i].enabled ||
        left[i].state != right[i].state ||
        left[i].lastError != right[i].lastError) {
      return true;
    }
  }
  return false;
}

List<_PluginIncludeItem> _pluginIncludeItems(PluginSummaryItem plugin) {
  final items = <_PluginIncludeItem>[];
  for (final tool in plugin.mcp.tools) {
    final title = tool.name.trim();
    if (title.isEmpty) {
      continue;
    }
    items.add(_PluginIncludeItem(
      title: title,
      kind: 'MCP Tool',
      body: _pluginMcpToolBody(plugin, tool),
      icon: Icons.hub_outlined,
    ));
  }
  if (items.isEmpty && plugin.mcp.toolCount > 0) {
    items.add(_PluginIncludeItem(
      title:
          '${plugin.mcp.toolCount} MCP tool${plugin.mcp.toolCount == 1 ? '' : 's'}',
      kind: 'MCP',
      body: 'Provided by this plugin\'s MCP server.',
      icon: Icons.hub_outlined,
    ));
  }
  final client = plugin.mcpClient;
  if (items.isEmpty &&
      client.isMcpConnectClient &&
      client.discoveredToolCount > 0) {
    items.add(_PluginIncludeItem(
      title:
          '${client.discoveredToolCount} MCP tool${client.discoveredToolCount == 1 ? '' : 's'}',
      kind: 'MCP',
      body: client.serverKey.trim().isEmpty
          ? 'Discovered through this MCP client.'
          : 'Discovered through ${client.serverKey.trim()}.',
      icon: Icons.hub_outlined,
    ));
  }
  return items.take(20).toList();
}

String _pluginMcpToolBody(PluginSummaryItem plugin, PluginMcpToolItem tool) {
  final description = tool.description.trim();
  if (description.isNotEmpty &&
      _pluginToolLabelKey(description) != _pluginToolLabelKey(tool.name)) {
    return description;
  }
  final server = tool.serverName.trim();
  if (server.isNotEmpty) {
    return 'Provided by the $server MCP server.';
  }
  if (plugin.mcp.declaredCount > 1) {
    return 'Provided by one of this plugin\'s MCP servers.';
  }
  return 'Provided by this plugin\'s MCP server.';
}

String _pluginToolLabelKey(String value) {
  return value.toLowerCase().replaceAll(RegExp(r'[^a-z0-9]+'), '');
}

List<_PluginDetailItem> _pluginFeatureItems(PluginSummaryItem plugin) {
  final items = <_PluginDetailItem>[];
  for (final tab in plugin.ui.rightSidebarTabs) {
    final body = tab.description.trim().isNotEmpty
        ? tab.description.trim()
        : tab.actions.isEmpty
            ? 'Adds a ${tab.title.trim()} workflow surface.'
            : 'Includes ${tab.actions.length} workflow action${tab.actions.length == 1 ? '' : 's'}.';
    items.add(_PluginDetailItem(title: tab.title.trim(), body: body));
  }
  if (items.isEmpty && plugin.description.trim().isNotEmpty) {
    items.add(_PluginDetailItem(
      title: plugin.name.trim(),
      body: plugin.description.trim(),
    ));
  }
  if (items.isEmpty) {
    items.add(_PluginDetailItem(
      title: 'Workspace extension',
      body: plugin.toolCount > 0
          ? 'Provides ${plugin.toolCount} runtime tool${plugin.toolCount == 1 ? '' : 's'} for this workspace.'
          : 'Extends TasteCode with plugin-defined behavior.',
    ));
  }
  return items;
}

List<String> _pluginGuideItems(PluginSummaryItem plugin) {
  final guide = <String>[
    plugin.enabled
        ? 'The plugin is enabled for this workspace.'
        : 'Enable the plugin with the plus button before using its tools.',
  ];
  if (plugin.hasRightSidebarTabs) {
    guide.add(
      'Open the plugin tab from the right panel when you want guided actions.',
    );
  }
  final firstAction = _firstPluginAction(plugin);
  if (firstAction != null) {
    guide.add(
      'Start with "${firstAction.label}" for the most direct workflow.',
    );
  } else if (plugin.toolCount > 0) {
    guide.add('Ask TasteCode to use ${plugin.name} in chat.');
  }
  guide.add(
    'Review plugin output before applying changes to files, services, or connected accounts.',
  );
  return guide;
}

List<_PluginDetailItem> _pluginUseCaseItems(PluginSummaryItem plugin) {
  final items = <_PluginDetailItem>[];
  for (final tab in plugin.ui.rightSidebarTabs) {
    for (final action in tab.actions) {
      items.add(_PluginDetailItem(
        title: action.label.trim(),
        body: action.description.trim().isNotEmpty
            ? action.description.trim()
            : 'Run this from the ${tab.title.trim()} workflow.',
      ));
    }
  }
  if (items.isEmpty && plugin.description.trim().isNotEmpty) {
    items.add(_PluginDetailItem(
      title: 'Use in chat',
      body: plugin.description.trim(),
    ));
  }
  if (items.isEmpty) {
    items.add(const _PluginDetailItem(
      title: 'Extend a workspace',
      body: 'Use this plugin when the current project needs its runtime tools.',
    ));
  }
  return items.take(6).toList();
}

List<_PluginDetailItem> _pluginActionItems(PluginSummaryItem plugin) {
  final items = <_PluginDetailItem>[];
  for (final tab in plugin.ui.rightSidebarTabs) {
    for (final action in tab.actions) {
      final tool = action.tool.trim().isNotEmpty
          ? action.tool.trim()
          : tab.tool.trim().isNotEmpty
              ? tab.tool.trim()
              : plugin.name.trim();
      items.add(_PluginDetailItem(
        title: action.label.trim(),
        body: [
          if (action.description.trim().isNotEmpty) action.description.trim(),
          if (tool.isNotEmpty) 'Tool: $tool',
        ].join(' '),
      ));
    }
  }
  return items.take(8).toList();
}

PluginRightSidebarActionItem? _firstPluginAction(PluginSummaryItem plugin) {
  for (final tab in plugin.ui.rightSidebarTabs) {
    if (tab.actions.isNotEmpty) {
      return tab.actions.first;
    }
  }
  return null;
}

String _pluginAuthor(PluginSummaryItem plugin) {
  final id = plugin.id.trim();
  final root = plugin.root.trim();
  if (id.endsWith('@bundled') || root.contains('/go/plugins/')) {
    return 'TasteCode bundled';
  }
  if (id.contains('@')) {
    final suffix = id.split('@').last.trim();
    if (suffix.isNotEmpty) {
      return suffix;
    }
  }
  if (root.isNotEmpty) {
    return 'Local plugin';
  }
  return 'Runtime registry';
}

String _pluginOrigin(PluginSummaryItem plugin) {
  final root = plugin.root.trim();
  if (root.isEmpty) {
    return 'Runtime plugin registry';
  }
  if (root.contains('/go/plugins/')) {
    return 'Bundled with TasteCode';
  }
  return root;
}

String _pluginKindLabel(PluginSummaryItem plugin) {
  final kind = plugin.kind.trim();
  if (kind.isNotEmpty) {
    return kind;
  }
  return plugin.root.trim().isNotEmpty ? 'Local' : 'Plugin';
}

String _pluginPrivacyText(PluginSummaryItem plugin) {
  final origin = _pluginOrigin(plugin);
  return 'This UI reads manifest metadata from $origin. Enabling the plugin updates workspace settings. Plugin tools run through the TasteCode runtime and may access files or connected services according to the plugin implementation.';
}

String _builderLabel(_PluginBuilderFilter filter) {
  switch (filter) {
    case _PluginBuilderFilter.tasteCode:
      return 'Built by TasteCode';
    case _PluginBuilderFilter.all:
      return 'All builders';
  }
}

String _availabilityLabel(_PluginAvailabilityFilter filter) {
  switch (filter) {
    case _PluginAvailabilityFilter.all:
      return 'All';
    case _PluginAvailabilityFilter.enabled:
      return 'Enabled';
    case _PluginAvailabilityFilter.available:
      return 'Available';
  }
}

String _pluginHeroAction(PluginSummaryItem? plugin) {
  if (plugin == null) {
    return 'Find the workspace tools you need';
  }
  for (final tab in plugin.ui.rightSidebarTabs) {
    if (tab.actions.isNotEmpty) {
      final label = tab.actions.first.label.trim();
      if (label.isNotEmpty) {
        return label;
      }
    }
    if (tab.title.trim().isNotEmpty) {
      return tab.title.trim();
    }
  }
  if (plugin.description.trim().isNotEmpty) {
    return plugin.description.trim();
  }
  if (plugin.toolCount == 1) {
    return 'Add 1 workspace tool';
  }
  if (plugin.toolCount > 1) {
    return 'Add ${plugin.toolCount} workspace tools';
  }
  return 'Extend the current workspace';
}

String _pluginSubtitle(PluginSummaryItem plugin) {
  final description = plugin.description.trim();
  if (description.isNotEmpty) {
    return description;
  }
  if (plugin.toolCount == 1) {
    return '1 workspace tool';
  }
  if (plugin.toolCount > 1) {
    return '${plugin.toolCount} workspace tools';
  }
  final kind = plugin.kind.trim();
  if (kind.isNotEmpty) {
    return kind;
  }
  return 'Workspace plugin';
}

_PluginLogoStyle _pluginLogoStyle(PluginSummaryItem? plugin) {
  final label = '${plugin?.id ?? ''} ${plugin?.name ?? ''}'.toLowerCase();
  if (label.contains('github')) {
    return const _PluginLogoStyle(
      icon: Icons.code,
      background: Colors.white,
      foreground: Colors.black,
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('slack')) {
    return const _PluginLogoStyle(
      icon: Icons.tag,
      background: Colors.white,
      foreground: Color(0xff20c997),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('notion')) {
    return const _PluginLogoStyle(
      icon: Icons.article_outlined,
      background: Colors.white,
      foreground: Colors.black,
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('linear')) {
    return const _PluginLogoStyle(
      icon: Icons.stacked_line_chart,
      background: Color(0xff23242a),
      foreground: Colors.white,
      border: Color(0xff3d3f47),
    );
  }
  if (label.contains('gmail') || label.contains('email')) {
    return const _PluginLogoStyle(
      icon: Icons.mail_outline,
      background: Colors.white,
      foreground: Color(0xffea4335),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('calendar')) {
    return const _PluginLogoStyle(
      icon: Icons.calendar_month_outlined,
      background: Colors.white,
      foreground: Color(0xff4285f4),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('drive') || label.contains('sharepoint')) {
    return const _PluginLogoStyle(
      icon: Icons.cloud_outlined,
      background: Colors.white,
      foreground: Color(0xff1a73e8),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('team')) {
    return const _PluginLogoStyle(
      icon: Icons.groups_outlined,
      background: Colors.white,
      foreground: Color(0xff6264a7),
      border: Color(0x22ffffff),
    );
  }
  if (label.contains('superpower')) {
    return const _PluginLogoStyle(
      icon: Icons.bolt,
      background: Color(0xff202124),
      foreground: tcYellow,
      border: Color(0xff34363a),
    );
  }
  if (label.contains('voice')) {
    return const _PluginLogoStyle(
      icon: Icons.mic_none,
      background: Color(0xff1e2a27),
      foreground: Color(0xff78e4c4),
      border: Color(0xff31463f),
    );
  }
  if (label.contains('video')) {
    return const _PluginLogoStyle(
      icon: Icons.videocam_outlined,
      background: Color(0xff1f2533),
      foreground: tcBlue,
      border: Color(0xff313b52),
    );
  }
  if (label.contains('gsd')) {
    return const _PluginLogoStyle(
      icon: Icons.route_outlined,
      background: Color(0xff28251a),
      foreground: tcYellow,
      border: Color(0xff4d4320),
    );
  }
  return const _PluginLogoStyle(
    icon: Icons.extension_outlined,
    background: Color(0xfff5f5f5),
    foreground: Color(0xff303030),
    border: Color(0x22ffffff),
  );
}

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
                      item.title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: tcText,
                        fontSize: 13,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    if (item.preview.trim().isNotEmpty) ...[
                      const SizedBox(height: 3),
                      Text(
                        item.preview,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: tcMuted, fontSize: 12),
                      ),
                    ],
                    _ConversationStatusLine(item: item),
                  ],
                ),
              ),
              const SizedBox(width: 4),
              _HoverReveal(
                visible: _hovered,
                child: MouseRegion(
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
                        onPressed:
                            item.running ? null : () => _handleArchiveTap(item),
                        icon: Icon(
                          Icons.archive_outlined,
                          size: 15,
                          color: item.running ? tcLine : tcMuted,
                        ),
                      ),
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
