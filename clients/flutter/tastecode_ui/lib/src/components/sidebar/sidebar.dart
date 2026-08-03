// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../../tastecode_ui.dart';

class _ProjectSidebar extends StatelessWidget {
  const _ProjectSidebar({
    required this.projects,
    required this.standaloneChats,
    required this.historyByWorkspace,
    required this.expandedProjectPaths,
    required this.pinnedChatIds,
    required this.unreadCompletedChatIds,
    required this.historyLoadingWorkspaces,
    required this.searchController,
    required this.searchFocusNode,
    required this.searchQuery,
    required this.onSearchChanged,
    required this.onNewChat,
    required this.onNewStandaloneChat,
    required this.onAddProject,
    required this.onOpenProjectFolder,
    required this.onOpenProject,
    required this.onRevealProject,
    required this.onCloseProject,
    required this.onToggleProjectHistory,
    required this.onOpenHistory,
    required this.onOpenStandaloneChat,
    required this.onTogglePinnedChat,
    required this.isChatPinned,
    required this.onArchiveHistory,
    required this.onArchiveAllHistory,
    required this.onOpenSettings,
    required this.onOpenProviderManager,
    required this.onOpenScheduledChats,
    required this.onOpenPlugins,
    required this.onRefresh,
    required this.settings,
    this.account,
    this.performanceProbe,
  });

  final List<SidebarProject> projects;
  final List<ProjectChatHistoryItem> standaloneChats;
  final Map<String, List<ProjectChatHistoryItem>> historyByWorkspace;
  final Set<String> expandedProjectPaths;
  final Set<String> pinnedChatIds;
  final Set<String> unreadCompletedChatIds;
  final Set<String> historyLoadingWorkspaces;
  final TextEditingController searchController;
  final FocusNode searchFocusNode;
  final String searchQuery;
  final ValueChanged<String> onSearchChanged;
  final VoidCallback onNewChat;
  final VoidCallback onNewStandaloneChat;
  final VoidCallback onAddProject;
  final VoidCallback onOpenProjectFolder;
  final ValueChanged<SidebarProject> onOpenProject;
  final ValueChanged<SidebarProject> onRevealProject;
  final ValueChanged<SidebarProject> onCloseProject;
  final ValueChanged<SidebarProject> onToggleProjectHistory;
  final ValueChanged<ProjectChatHistoryItem> onOpenHistory;
  final ValueChanged<ProjectChatHistoryItem> onOpenStandaloneChat;
  final ValueChanged<ProjectChatHistoryItem> onTogglePinnedChat;
  final bool Function(ProjectChatHistoryItem) isChatPinned;
  final ValueChanged<ProjectChatHistoryItem> onArchiveHistory;
  final VoidCallback onArchiveAllHistory;
  final VoidCallback onOpenSettings;
  final VoidCallback onOpenProviderManager;
  final VoidCallback onOpenScheduledChats;
  final Future<void> Function() onOpenPlugins;
  final Future<void> Function() onRefresh;
  final RuntimeSettings? settings;
  final ClerkAccount? account;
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
    bool matchesQuery(ProjectChatHistoryItem item) {
      return item.title.toLowerCase().contains(query) ||
          item.preview.toLowerCase().contains(query) ||
          item.status.toLowerCase().contains(query);
    }

    final filteredStandaloneChats = sortProjectChatHistoryByCreatedDesc(
      query.isEmpty ? standaloneChats : standaloneChats.where(matchesQuery),
    );
    final pinnedChatsById = <String, ProjectChatHistoryItem>{};
    final standaloneChatIds = <String>{};
    for (final item in standaloneChats) {
      final chatId = canonicalChatHistoryId(item.chatId);
      standaloneChatIds.add(chatId);
      if (pinnedChatIds.contains(chatId)) {
        pinnedChatsById[chatId] = item;
      }
    }
    for (final history in historyByWorkspace.values) {
      for (final item in history) {
        final chatId = canonicalChatHistoryId(item.chatId);
        if (pinnedChatIds.contains(chatId)) {
          pinnedChatsById[chatId] = item;
        }
      }
    }
    final filteredPinnedChats = sortProjectChatHistoryByCreatedDesc(
      query.isEmpty
          ? pinnedChatsById.values
          : pinnedChatsById.values.where(matchesQuery),
    );
    final visibleStandaloneChats = filteredStandaloneChats
        .where(
          (item) =>
              !pinnedChatIds.contains(canonicalChatHistoryId(item.chatId)),
        )
        .toList(growable: false);
    final palette = context.tcPalette;
    return Container(
      color: palette.sidebarBackground,
      child: Column(
        children: [
          Expanded(
            child: CustomScrollView(
              key: const PageStorageKey<String>('project-sidebar-scroll'),
              primary: false,
              slivers: [
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(12, 10, 12, 0),
                  sliver: SliverList(
                    delegate: SliverChildListDelegate([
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
                      _SidebarAction(
                        icon: Icons.schedule_send_outlined,
                        label: 'Schedule',
                        onTap: onOpenScheduledChats,
                      ),
                      const SizedBox(height: 12),
                      _SidebarSearchField(
                        controller: searchController,
                        focusNode: searchFocusNode,
                        onChanged: onSearchChanged,
                      ),
                      if (filteredPinnedChats.isNotEmpty) ...[
                        const SizedBox(height: 18),
                        const _SidebarSectionHeader(title: 'Pinned'),
                      ],
                    ]),
                  ),
                ),
                if (filteredPinnedChats.isNotEmpty)
                  SliverPadding(
                    padding: const EdgeInsets.fromLTRB(12, 0, 12, 0),
                    sliver: SliverList.builder(
                      itemCount: filteredPinnedChats.length,
                      itemBuilder: (context, index) {
                        final item = filteredPinnedChats[index];
                        return _StandaloneChatRow(
                          key: ValueKey(
                            'pinned-history-${canonicalChatHistoryId(item.chatId)}',
                          ),
                          item: item,
                          unreadCompleted: unreadCompletedChatIds
                              .contains(canonicalChatHistoryId(item.chatId)),
                          pinned: true,
                          onTap: standaloneChatIds
                                  .contains(canonicalChatHistoryId(item.chatId))
                              ? onOpenStandaloneChat
                              : onOpenHistory,
                          onTogglePinned: onTogglePinnedChat,
                        );
                      },
                    ),
                  ),
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(12, 18, 12, 0),
                  sliver: SliverList(
                    delegate: SliverChildListDelegate([
                      _SidebarSectionHeader(
                        title: 'Projects',
                        onRefresh: onRefresh,
                        onAdd: onAddProject,
                        onOpenProjectFolder: onOpenProjectFolder,
                      ),
                    ]),
                  ),
                ),
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(12, 0, 12, 0),
                  sliver: SliverList.builder(
                    itemCount: projects.length,
                    itemBuilder: (context, index) {
                      final project = projects[index];
                      final projectPath = normalizeWorkspacePath(project.path);
                      final history = historyByWorkspace[projectPath] ?? [];
                      final visibleHistory = history
                          .where(
                            (item) => !pinnedChatIds
                                .contains(canonicalChatHistoryId(item.chatId)),
                          )
                          .toList(growable: false);
                      final filteredHistory = query.isEmpty
                          ? visibleHistory
                          : visibleHistory
                              .where(matchesQuery)
                              .toList(growable: false);
                      final expanded =
                          expandedProjectPaths.contains(projectPath);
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
                              history: visibleHistory,
                              filteredHistory: filteredHistory,
                              loading: loading,
                              onNewChat: onNewChat,
                              onOpenHistory: onOpenHistory,
                              onArchiveHistory: onArchiveHistory,
                              onArchiveAllHistory: onArchiveAllHistory,
                              unreadCompletedChatIds: unreadCompletedChatIds,
                              onTogglePinned: onTogglePinnedChat,
                              isPinned: isChatPinned,
                            ),
                        ],
                      );
                    },
                  ),
                ),
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(12, 12, 12, 0),
                  sliver: SliverList(
                    delegate: SliverChildListDelegate([
                      _SidebarSectionHeader(
                        title: 'Standalone chats',
                        onAdd: onNewStandaloneChat,
                      ),
                      InkWell(
                        key: const ValueKey('sidebar-new-standalone-chat'),
                        borderRadius: BorderRadius.circular(10),
                        onTap: onNewStandaloneChat,
                        child: Padding(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 6, vertical: 8),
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
                                      color: context.tcPalette.muted,
                                      fontSize: 13),
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                      if (visibleStandaloneChats.isNotEmpty)
                        const SizedBox(height: 6)
                      else if (standaloneChats.isNotEmpty)
                        Padding(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 6, vertical: 6),
                          child: Align(
                            alignment: Alignment.centerLeft,
                            child: Text(
                              'No matching chats.',
                              style: TextStyle(
                                  color: context.tcPalette.muted, fontSize: 13),
                            ),
                          ),
                        ),
                    ]),
                  ),
                ),
                if (visibleStandaloneChats.isNotEmpty)
                  SliverPadding(
                    padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
                    sliver: SliverList.builder(
                      itemCount: visibleStandaloneChats.length,
                      itemBuilder: (context, index) {
                        final item = visibleStandaloneChats[index];
                        return _StandaloneChatRow(
                          key: ValueKey(
                            'standalone-history-${canonicalChatHistoryId(item.chatId)}',
                          ),
                          item: item,
                          unreadCompleted: unreadCompletedChatIds
                              .contains(canonicalChatHistoryId(item.chatId)),
                          pinned: isChatPinned(item),
                          onTap: onOpenStandaloneChat,
                          onTogglePinned: onTogglePinnedChat,
                        );
                      },
                    ),
                  )
                else
                  const SliverPadding(
                    padding: EdgeInsets.only(bottom: 12),
                  ),
              ],
            ),
          ),
          _SettingsFooter(
            account: account,
            onOpenSettings: onOpenSettings,
          ),
        ],
      ),
    );
  }
}
