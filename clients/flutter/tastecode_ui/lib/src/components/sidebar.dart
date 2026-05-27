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
    final palette = context.tcPalette;
    return Container(
      color: palette.sidebarBackground,
      child: Column(
        children: [
          Expanded(
            child: ListView(
              key: const PageStorageKey<String>('project-sidebar-scroll'),
              primary: false,
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
              children: [
                _SidebarAction(
                  key: const ValueKey('sidebar-new-workspace-chat'),
                  icon: Icons.edit_square,
                  label: 'New chat',
                  dense: true,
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
                  label: 'Brain',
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
                    final history = historyByWorkspace[projectPath] ?? [];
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
                  child: Padding(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 6, vertical: 8),
                    child: Row(
                      children: [
                        Icon(Icons.add_comment_outlined,
                            size: 17, color: context.tcPalette.muted),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            'Create standalone chat',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                                color: context.tcPalette.muted, fontSize: 13),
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
                      key: ValueKey(
                        'standalone-history-${canonicalProjectChatHistoryId(item.chatId)}',
                      ),
                      item: item,
                      onTap: onOpenStandaloneChat,
                    ),
                ] else if (standaloneChats.isNotEmpty)
                  Padding(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 6, vertical: 6),
                    child: Align(
                      alignment: Alignment.centerLeft,
                      child: Text(
                        'No matching chats.',
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 13),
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
