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
