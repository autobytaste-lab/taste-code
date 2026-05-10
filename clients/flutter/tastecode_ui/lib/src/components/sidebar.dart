// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../../main.dart';

class _ProjectSidebar extends StatelessWidget {
  const _ProjectSidebar({
    required this.projects,
    required this.historyByWorkspace,
    required this.expandedProjectPaths,
    required this.historyLoadingWorkspaces,
    required this.searchController,
    required this.searchFocusNode,
    required this.searchQuery,
    required this.onSearchChanged,
    required this.onNewChat,
    required this.onAddProject,
    required this.onOpenProject,
    required this.onRevealProject,
    required this.onCloseProject,
    required this.onToggleProjectHistory,
    required this.onOpenHistory,
    required this.onArchiveHistory,
    required this.onArchiveAllHistory,
    required this.onOpenSettings,
    required this.onOpenPlugins,
    required this.onRefresh,
    required this.settings,
  });

  final List<SidebarProject> projects;
  final Map<String, List<ProjectChatHistoryItem>> historyByWorkspace;
  final Set<String> expandedProjectPaths;
  final Set<String> historyLoadingWorkspaces;
  final TextEditingController searchController;
  final FocusNode searchFocusNode;
  final String searchQuery;
  final ValueChanged<String> onSearchChanged;
  final VoidCallback onNewChat;
  final VoidCallback onAddProject;
  final ValueChanged<SidebarProject> onOpenProject;
  final ValueChanged<SidebarProject> onRevealProject;
  final ValueChanged<SidebarProject> onCloseProject;
  final ValueChanged<SidebarProject> onToggleProjectHistory;
  final ValueChanged<ProjectChatHistoryItem> onOpenHistory;
  final ValueChanged<ProjectChatHistoryItem> onArchiveHistory;
  final VoidCallback onArchiveAllHistory;
  final VoidCallback onOpenSettings;
  final Future<void> Function() onOpenPlugins;
  final Future<void> Function() onRefresh;
  final RuntimeSettings? settings;

  @override
  Widget build(BuildContext context) {
    final query = searchQuery.trim().toLowerCase();
    return Container(
      color: _sidebarBackground,
      child: Column(
        children: [
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
              children: [
                _SidebarAction(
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
                  title: 'Chats',
                  onAdd: onNewChat,
                ),
                InkWell(
                  borderRadius: BorderRadius.circular(10),
                  onTap: onNewChat,
                  child: const Padding(
                    padding: EdgeInsets.symmetric(horizontal: 6, vertical: 8),
                    child: Row(
                      children: [
                        Icon(Icons.add_comment_outlined,
                            size: 17, color: _muted),
                        SizedBox(width: 8),
                        Text(
                          'Create new chat',
                          style: TextStyle(color: _muted, fontSize: 13),
                        ),
                      ],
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
              const Icon(Icons.settings_outlined, size: 18, color: _text),
              const SizedBox(width: 8),
              const Expanded(
                child: Text(
                  'Settings',
                  style: TextStyle(color: _text, fontWeight: _appFontWeight),
                ),
              ),
              Text(
                settings == null
                    ? 'Load'
                    : '${settings!.webUI.host}:${settings!.webUI.port}',
                style: const TextStyle(color: _muted, fontSize: 12),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SettingsDialog extends StatefulWidget {
  const _SettingsDialog({
    required this.settings,
    required this.permissionMode,
    required this.onReload,
    required this.onSaveRawSettings,
    this.embedded = false,
  });

  final RuntimeSettings? settings;
  final String permissionMode;
  final Future<RuntimeSettings?> Function() onReload;
  final Future<void> Function(String, String) onSaveRawSettings;
  final bool embedded;

  @override
  State<_SettingsDialog> createState() => _SettingsDialogState();
}

class _SettingsDialogState extends State<_SettingsDialog> {
  final Map<String, TextEditingController> _fieldControllers = {};
  final _settingsScrollController = ScrollController();
  final Map<String, Map<String, dynamic>> _settingsForms = {};
  final Map<String, String> _settingsPaths = {};
  String _settingsScope = _settingsScopeUser;
  bool _saving = false;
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
  }

  @override
  void dispose() {
    _settingsScrollController.dispose();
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
            backgroundColor: _surface,
            title: Text(title, style: const TextStyle(color: _text)),
            content: SizedBox(
              width: 420,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  TextField(
                    controller: keyController,
                    style: const TextStyle(color: _text),
                    decoration: const InputDecoration(
                      labelText: 'Key',
                      labelStyle: TextStyle(color: _muted),
                    ),
                  ),
                  const SizedBox(height: 12),
                  DropdownButtonFormField<_SettingsValueType>(
                    dropdownColor: _surface,
                    initialValue: type,
                    decoration: const InputDecoration(
                      labelText: 'Type',
                      labelStyle: TextStyle(color: _muted),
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
                      activeThumbColor: _yellow,
                      onChanged: (value) {
                        setLocalState(() {
                          boolValue = value;
                        });
                      },
                      title:
                          const Text('Enabled', style: TextStyle(color: _text)),
                    )
                  else if (type == _SettingsValueType.string ||
                      type == _SettingsValueType.number)
                    TextField(
                      controller: valueController,
                      keyboardType: type == _SettingsValueType.number
                          ? const TextInputType.numberWithOptions(
                              decimal: true, signed: false)
                          : TextInputType.text,
                      style: const TextStyle(color: _text),
                      decoration: const InputDecoration(
                        labelText: 'Value',
                        labelStyle: TextStyle(color: _muted),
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
        color: _sidebarBackground,
        child: Column(
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 14, 16, 10),
              child: Row(
                children: [
                  const Icon(Icons.settings_outlined, size: 18, color: _blue),
                  const SizedBox(width: 8),
                  const Expanded(
                    child: Text(
                      'TasteCode settings',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: _text,
                        fontSize: 14,
                        fontWeight: _appFontWeight,
                      ),
                    ),
                  ),
                  IconButton(
                    tooltip: 'Reload settings',
                    onPressed: _saving ? null : _reloadSettings,
                    icon: const Icon(Icons.refresh, size: 18, color: _muted),
                  ),
                ],
              ),
            ),
            const Divider(height: 1, color: _line),
            Expanded(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: _buildSettingsContent(),
              ),
            ),
            const Divider(height: 1, color: _line),
            Padding(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
              child: Row(
                children: [
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: _saving ? null : _reloadSettings,
                      icon: const Icon(Icons.refresh, size: 16),
                      label: const Text('Reload'),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: FilledButton(
                      onPressed: _saving ? null : _saveSettingsForm,
                      child: Text(_saving ? 'Saving…' : 'Save settings'),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      );
    }
    return AlertDialog(
      backgroundColor: _surface,
      title: const Text('TasteCode settings', style: TextStyle(color: _text)),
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
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            _SettingsScopeChip(
              label: 'User',
              path: widget.settings?.userSettingsPath ?? '',
              selected: _settingsScope == _settingsScopeUser,
              onSelected: _saving
                  ? null
                  : () => _switchSettingsScope(_settingsScopeUser),
            ),
            _SettingsScopeChip(
              label: 'Project',
              path: widget.settings?.projectSettingsPath ??
                  widget.settings?.settingsPath ??
                  '',
              selected: _settingsScope == _settingsScopeProject,
              onSelected: _saving
                  ? null
                  : () => _switchSettingsScope(_settingsScopeProject),
            ),
          ],
        ),
        const SizedBox(height: 10),
        if (_settingsPath.isNotEmpty) ...[
          SelectableText(
            _settingsPath,
            style: const TextStyle(color: _muted, fontSize: 11),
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
                for (final entry in _settingsForm.entries)
                  _buildSettingsValue(
                    entry.key,
                    entry.value,
                    [entry.key],
                    depth: 0,
                    removable: false,
                  ),
                Align(
                  alignment: Alignment.centerLeft,
                  child: TextButton.icon(
                    onPressed: _saving
                        ? null
                        : () => _showAddObjectFieldDialog(const []),
                    icon: const Icon(Icons.add, size: 16),
                    label: const Text('Add top-level setting'),
                  ),
                ),
              ],
            ),
          ),
        ),
        if (_error != null) ...[
          const SizedBox(height: 8),
          Text(_error!, style: const TextStyle(color: _red, fontSize: 12)),
        ],
        const SizedBox(height: 8),
        Text(
          _settingsScope == _settingsScopeUser
              ? 'Edits are saved to the user settings file. Provider/model defaults in ~/.tastecode/settings.json apply after restarting the runtime.'
              : 'Edits are saved to the project settings file. Project settings can override user settings for this workspace.',
          style: const TextStyle(color: _muted, fontSize: 12),
        ),
      ],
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
      margin: EdgeInsets.only(bottom: depth == 0 ? 12 : 8),
      decoration: BoxDecoration(
        color: depth == 0 ? _softGrey.withValues(alpha: 0.62) : _surface,
        border: Border.all(color: _line.withValues(alpha: 0.7)),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Theme(
        data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
        child: ExpansionTile(
          initiallyExpanded: depth < 1,
          tilePadding: const EdgeInsets.symmetric(horizontal: 12),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          iconColor: _muted,
          collapsedIconColor: _muted,
          title: Row(
            children: [
              Expanded(
                child: Text(
                  _settingsFieldTitle(label),
                  style: const TextStyle(
                    color: _text,
                    fontSize: 13,
                    fontWeight: _appFontWeight,
                  ),
                ),
              ),
              const Text('object',
                  style: TextStyle(color: _muted, fontSize: 11)),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: const Icon(Icons.close, size: 15, color: _muted),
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
                      style: TextStyle(color: _muted, fontSize: 12)),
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
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
      decoration: BoxDecoration(
        color: _softGrey.withValues(alpha: depth == 0 ? 0.55 : 0.25),
        border: Border.all(color: _line.withValues(alpha: 0.55)),
        borderRadius: BorderRadius.circular(9),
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
                    color: _text,
                    fontSize: 13,
                    fontWeight: _appFontWeight,
                  ),
                ),
              ),
              const Text('list', style: TextStyle(color: _muted, fontSize: 11)),
              if (removable)
                IconButton(
                  tooltip: 'Remove ${_settingsPathLabel(path)}',
                  onPressed: () => _removeValue(path),
                  icon: const Icon(Icons.close, size: 15, color: _muted),
                ),
            ],
          ),
          if (list.isEmpty)
            const Padding(
              padding: EdgeInsets.only(bottom: 6),
              child: Text('No items.', style: TextStyle(color: _muted)),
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
                        style: const TextStyle(color: _muted, fontSize: 11),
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
                    icon: const Icon(Icons.close, color: _muted, size: 15),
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
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: _softGrey.withValues(alpha: 0.45),
        border: Border.all(color: _line.withValues(alpha: 0.55)),
        borderRadius: BorderRadius.circular(9),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Text(
              _settingsFieldTitle(label),
              style: const TextStyle(color: _text, fontSize: 13),
            ),
          ),
          Expanded(
            flex: 3,
            child: DropdownButtonFormField<String>(
              dropdownColor: _surface,
              initialValue: permissionModeOptions.contains(normalized)
                  ? normalized
                  : _permissionModeDangerFullAccess,
              decoration: const InputDecoration(
                isDense: true,
                border: InputBorder.none,
              ),
              items: [
                for (final option in permissionModeOptions)
                  DropdownMenuItem(
                    value: option,
                    child: Text(permissionModeLabel(option),
                        style: const TextStyle(color: _text)),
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
              icon: const Icon(Icons.close, color: _muted, size: 15),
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
        color: _softGrey.withValues(alpha: 0.45),
        border: Border.all(color: _line.withValues(alpha: 0.55)),
        borderRadius: BorderRadius.circular(9),
      ),
      child: SwitchListTile(
        dense: true,
        value: value,
        activeThumbColor: _yellow,
        onChanged: (next) {
          setState(() {
            _setValueAtPath(path, next);
          });
        },
        title: Text(
          _settingsFieldTitle(label),
          style: const TextStyle(color: _text, fontSize: 13),
        ),
        subtitle: Text(
          _settingsPathLabel(path),
          style: const TextStyle(color: _muted, fontSize: 11),
        ),
        secondary: removable
            ? IconButton(
                tooltip: 'Remove ${_settingsPathLabel(path)}',
                onPressed: () => _removeValue(path),
                icon: const Icon(Icons.close, color: _muted, size: 15),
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
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: _softGrey.withValues(alpha: 0.45),
        border: Border.all(color: _line.withValues(alpha: 0.55)),
        borderRadius: BorderRadius.circular(9),
      ),
      child: Row(
        children: [
          Expanded(
            flex: 2,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(label, style: const TextStyle(color: _text, fontSize: 13)),
                Text(meta, style: const TextStyle(color: _muted, fontSize: 10)),
              ],
            ),
          ),
          Expanded(
            flex: 3,
            child: TextField(
              controller: controller,
              keyboardType: keyboardType,
              style: const TextStyle(color: _text, fontSize: 13),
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
              icon: const Icon(Icons.close, color: _muted, size: 15),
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
      child: ChoiceChip(
        label: Text(label),
        selected: selected,
        onSelected: onSelected == null ? null : (_) => onSelected!(),
        selectedColor: _yellow.withValues(alpha: 0.18),
        backgroundColor: _softGrey,
        labelStyle: TextStyle(
          color: selected ? _yellow : _text,
          fontWeight: _appFontWeight,
        ),
        side: BorderSide(
          color: selected ? _yellow.withValues(alpha: 0.55) : _line,
        ),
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
    'webUI': (settings?.webUI ?? WebUISettings.defaults()).toJson(),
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

class _SidebarResizeHandle extends StatefulWidget {
  const _SidebarResizeHandle({
    required this.onDragDelta,
    required this.onReset,
    this.showInactiveLine = true,
  });

  final ValueChanged<double> onDragDelta;
  final VoidCallback onReset;
  final bool showInactiveLine;

  @override
  State<_SidebarResizeHandle> createState() => _SidebarResizeHandleState();
}

class _SidebarResizeHandleState extends State<_SidebarResizeHandle> {
  bool _hovered = false;
  bool _dragging = false;

  @override
  Widget build(BuildContext context) {
    final active = _hovered || _dragging;
    return MouseRegion(
      cursor: SystemMouseCursors.resizeColumn,
      onEnter: (_) {
        setState(() {
          _hovered = true;
        });
      },
      onExit: (_) {
        setState(() {
          _hovered = false;
        });
      },
      child: GestureDetector(
        behavior: HitTestBehavior.translucent,
        onHorizontalDragStart: (_) {
          setState(() {
            _dragging = true;
          });
        },
        onHorizontalDragUpdate: (details) {
          widget.onDragDelta(details.delta.dx);
        },
        onHorizontalDragEnd: (_) {
          setState(() {
            _dragging = false;
          });
        },
        onHorizontalDragCancel: () {
          setState(() {
            _dragging = false;
          });
        },
        onDoubleTap: widget.onReset,
        child: SizedBox(
          width: 8,
          child: Center(
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 100),
              width: active ? 3 : 1,
              height: double.infinity,
              margin: const EdgeInsets.symmetric(vertical: 8),
              decoration: BoxDecoration(
                color: active
                    ? _yellow
                    : widget.showInactiveLine
                        ? _line
                        : Colors.transparent,
                borderRadius: BorderRadius.circular(999),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _SidebarAction extends StatelessWidget {
  const _SidebarAction({
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(6),
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
        child: Row(
          children: [
            Icon(icon, size: 16, color: _muted),
            const SizedBox(width: 10),
            Text(
              label,
              style: const TextStyle(
                color: _text,
                fontSize: 13,
                fontWeight: _appFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _SidebarSearchField extends StatelessWidget {
  const _SidebarSearchField({
    required this.controller,
    required this.focusNode,
    required this.onChanged,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      focusNode: focusNode,
      minLines: 1,
      maxLines: 1,
      style: const TextStyle(color: _text, fontSize: 13),
      decoration: InputDecoration(
        isDense: true,
        hintText: 'Search project chats',
        hintStyle: const TextStyle(color: _muted, fontSize: 12),
        prefixIcon: const Icon(Icons.search, color: _muted, size: 17),
        prefixIconConstraints: const BoxConstraints(minWidth: 34),
        filled: true,
        fillColor: const Color(0xff11151f),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: _line),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: _line),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: _yellow),
        ),
      ),
      onChanged: onChanged,
    );
  }
}

class _SidebarSectionHeader extends StatelessWidget {
  const _SidebarSectionHeader({
    required this.title,
    this.onRefresh,
    this.onAdd,
  });

  final String title;
  final Future<void> Function()? onRefresh;
  final VoidCallback? onAdd;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(4, 4, 0, 6),
      child: Row(
        children: [
          Expanded(
            child: Text(
              title,
              style: const TextStyle(
                color: _muted,
                fontSize: 12,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
          if (onRefresh != null) ...[
            IconButton(
              visualDensity: VisualDensity.compact,
              constraints: const BoxConstraints.tightFor(width: 28, height: 28),
              padding: EdgeInsets.zero,
              tooltip: 'Refresh project',
              onPressed: onRefresh,
              icon: const Icon(Icons.filter_list, size: 16, color: _muted),
            ),
          ],
          if (onAdd != null) ...[
            IconButton(
              visualDensity: VisualDensity.compact,
              constraints: const BoxConstraints.tightFor(width: 28, height: 28),
              padding: EdgeInsets.zero,
              tooltip: 'Add',
              onPressed: onAdd,
              icon: const Icon(Icons.create_new_folder_outlined,
                  size: 16, color: _muted),
            ),
          ],
        ],
      ),
    );
  }
}

class _HoverReveal extends StatelessWidget {
  const _HoverReveal({
    required this.visible,
    required this.child,
  });

  final bool visible;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return IgnorePointer(
      ignoring: !visible,
      child: AnimatedOpacity(
        opacity: visible ? 1 : 0,
        duration: const Duration(milliseconds: 120),
        curve: Curves.easeOut,
        child: child,
      ),
    );
  }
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
                  color: _muted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    project.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 13,
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ),
                if (active) ...[
                  const SizedBox(width: 6),
                  Icon(
                    widget.historyExpanded
                        ? Icons.keyboard_arrow_down
                        : Icons.keyboard_arrow_right,
                    color: _muted,
                    size: 18,
                  ),
                ],
                if (project.path.trim().isNotEmpty) ...[
                  const SizedBox(width: 2),
                  _HoverReveal(
                    visible: _hovered,
                    child: Tooltip(
                      message: io.Platform.isMacOS
                          ? 'Open in Finder'
                          : 'Open folder',
                      child: IconButton(
                        visualDensity: VisualDensity.compact,
                        constraints: const BoxConstraints.tightFor(
                            width: 26, height: 26),
                        padding: EdgeInsets.zero,
                        onPressed: widget.onRevealInFinder,
                        icon: Icon(
                          io.Platform.isMacOS
                              ? Icons.folder_open_outlined
                              : Icons.open_in_new,
                          size: 15,
                          color: _muted,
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
                        icon: const Icon(Icons.close, size: 15, color: _muted),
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
    required this.onOpenHistory,
    required this.onArchiveHistory,
    required this.onArchiveAllHistory,
  });

  final List<ProjectChatHistoryItem> history;
  final List<ProjectChatHistoryItem> filteredHistory;
  final bool loading;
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
            border: Border(left: BorderSide(color: _line)),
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
                          style: TextStyle(color: _muted, fontSize: 12),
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
                                  size: 16, color: _muted),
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
                        style: TextStyle(color: _muted, fontSize: 13),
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
                        style: const TextStyle(color: _muted, fontSize: 13),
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
                          foregroundColor: _muted,
                          visualDensity: VisualDensity.compact,
                          padding: const EdgeInsets.fromLTRB(4, 2, 8, 2),
                          minimumSize: const Size(0, 30),
                          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                          textStyle: const TextStyle(
                            fontSize: 12,
                            fontWeight: _appFontWeight,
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
    if (widget.validateLocalPath && !await io.Directory(path).exists()) {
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
      if (widget.validateLocalPath && !await io.Directory(path).exists()) {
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
      backgroundColor: _surface,
      title: const Text('Add project', style: TextStyle(color: _text)),
      content: SizedBox(
        width: 460,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(
              controller: _pathController,
              autofocus: true,
              style: const TextStyle(color: _text),
              decoration: const InputDecoration(
                labelText: 'Folder path',
                hintText: '/Users/dev/workspace/my-project',
                labelStyle: TextStyle(color: _muted),
                enabledBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _line)),
                focusedBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _yellow)),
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
                    io.Platform.isMacOS
                        ? Icons.folder_open_outlined
                        : Icons.folder_outlined,
                    size: 16,
                  ),
                  label: Text(_choosingFolder
                      ? 'Opening...'
                      : io.Platform.isMacOS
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
                  style: TextStyle(color: _muted, fontSize: 12),
                ),
              ),
            ],
            const SizedBox(height: 10),
            TextField(
              controller: _nameController,
              style: const TextStyle(color: _text),
              decoration: const InputDecoration(
                labelText: 'Display name',
                labelStyle: TextStyle(color: _muted),
                enabledBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _line)),
                focusedBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _yellow)),
              ),
              onSubmitted: (_) => _submit(),
            ),
            if (_error != null) ...[
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: Text(_error!, style: const TextStyle(color: _red)),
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

class SidebarProject {
  const SidebarProject({
    required this.name,
    required this.path,
    this.active = false,
    this.runtime = false,
  });

  final String name;
  final String path;
  final bool active;
  final bool runtime;
}

class _PluginManagerDialog extends StatefulWidget {
  const _PluginManagerDialog({
    required this.initialPlugins,
    required this.onRefresh,
    required this.onSetEnabled,
  });

  final List<PluginSummaryItem> initialPlugins;
  final Future<List<PluginSummaryItem>> Function() onRefresh;
  final Future<List<PluginSummaryItem>> Function(String id, bool enabled)
      onSetEnabled;

  @override
  State<_PluginManagerDialog> createState() => _PluginManagerDialogState();
}

class _PluginManagerDialogState extends State<_PluginManagerDialog> {
  late List<PluginSummaryItem> _plugins;
  String? _busyId;
  String? _error;

  @override
  void initState() {
    super.initState();
    _plugins = widget.initialPlugins;
  }

  Future<void> _refresh() async {
    setState(() {
      _busyId = '__refresh__';
      _error = null;
    });
    try {
      final plugins = await widget.onRefresh();
      if (!mounted) return;
      setState(() {
        _plugins = plugins;
      });
    } catch (error) {
      if (!mounted) return;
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

  Future<void> _toggle(PluginSummaryItem plugin, bool enabled) async {
    setState(() {
      _busyId = plugin.id;
      _error = null;
    });
    try {
      final plugins = await widget.onSetEnabled(plugin.id, enabled);
      if (!mounted) return;
      setState(() {
        _plugins = plugins;
      });
    } catch (error) {
      if (!mounted) return;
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

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: _surface,
      title: Row(
        children: [
          const Expanded(
            child: Text('Plugins', style: TextStyle(color: _text)),
          ),
          IconButton(
            tooltip: 'Refresh plugins',
            onPressed: _busyId == null ? () => unawaited(_refresh()) : null,
            icon: const Icon(Icons.refresh, color: _muted),
          ),
        ],
      ),
      content: SizedBox(
        width: 620,
        height: 430,
        child: Column(
          children: [
            if (_error != null) ...[
              Container(
                width: double.infinity,
                margin: const EdgeInsets.only(bottom: 10),
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: const Color(0x22ff6b8a),
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(color: const Color(0x55ff6b8a)),
                ),
                child: Text(_error!,
                    style: const TextStyle(color: _red, fontSize: 12)),
              ),
            ],
            Expanded(
              child: _plugins.isEmpty
                  ? const Center(
                      child: Text(
                        'No plugins found for this workspace.',
                        style: TextStyle(color: _muted),
                      ),
                    )
                  : ListView.builder(
                      itemCount: _plugins.length,
                      itemBuilder: (context, index) {
                        final plugin = _plugins[index];
                        final busy = _busyId == plugin.id;
                        return _PluginManagerTile(
                          plugin: plugin,
                          busy: busy,
                          onToggle: (enabled) =>
                              unawaited(_toggle(plugin, enabled)),
                        );
                      },
                    ),
            ),
            const SizedBox(height: 8),
            const Align(
              alignment: Alignment.centerLeft,
              child: Text(
                'Enablement changes are saved to workspace settings. Restart the runtime to reload plugin tools already loaded in this session.',
                style: TextStyle(color: _muted, fontSize: 12),
              ),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Close'),
        ),
      ],
    );
  }
}

class _PluginManagerTile extends StatelessWidget {
  const _PluginManagerTile({
    required this.plugin,
    required this.busy,
    required this.onToggle,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final ValueChanged<bool> onToggle;

  @override
  Widget build(BuildContext context) {
    final stateColor = plugin.enabled ? _green : _muted;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: const Color(0xff171c28),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: plugin.enabled ? const Color(0x4483d982) : _line,
        ),
      ),
      child: Row(
        children: [
          Icon(Icons.extension_outlined, color: stateColor, size: 20),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        plugin.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: _text,
                          fontWeight: _appFontWeight,
                        ),
                      ),
                    ),
                    Text(
                      plugin.version,
                      style: const TextStyle(color: _muted, fontSize: 12),
                    ),
                  ],
                ),
                if (plugin.description.isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Text(
                    plugin.description,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _muted, fontSize: 12),
                  ),
                ],
                const SizedBox(height: 6),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    _PluginBadge(label: plugin.id, color: _yellow),
                    if (plugin.kind.isNotEmpty)
                      _PluginBadge(label: plugin.kind, color: _blue),
                    _PluginBadge(
                      label: '${plugin.toolCount} tools',
                      color: _muted,
                    ),
                    if (plugin.state.isNotEmpty)
                      _PluginBadge(label: plugin.state, color: stateColor),
                  ],
                ),
                if (plugin.lastError.isNotEmpty) ...[
                  const SizedBox(height: 6),
                  Text(
                    plugin.lastError,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _red, fontSize: 11),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(width: 10),
          busy
              ? const SizedBox(
                  width: 24,
                  height: 24,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : Switch(
                  value: plugin.enabled,
                  activeThumbColor: _green,
                  onChanged: onToggle,
                ),
        ],
      ),
    );
  }
}

class _PluginBadge extends StatelessWidget {
  const _PluginBadge({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.28)),
      ),
      child: Text(
        label,
        style: TextStyle(
          color: color,
          fontSize: 10,
          fontWeight: _appFontWeight,
        ),
      ),
    );
  }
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
                        color: _text,
                        fontSize: 13,
                        fontWeight: _appFontWeight,
                      ),
                    ),
                    if (item.preview.trim().isNotEmpty) ...[
                      const SizedBox(height: 3),
                      Text(
                        item.preview,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: _muted, fontSize: 12),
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
                    constraints:
                        const BoxConstraints.tightFor(width: 28, height: 28),
                    padding: EdgeInsets.zero,
                    onPressed:
                        item.running ? null : () => widget.onArchive(item),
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
