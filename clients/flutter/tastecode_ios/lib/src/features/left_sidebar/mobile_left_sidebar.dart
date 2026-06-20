part of '../../../main.dart';

extension _TasteCodeIosMobileLeftSidebar on _TasteCodeIosHomeState {
  Future<void> _openMobileLeftSidebar() async {
    await showGeneralDialog<void>(
      context: context,
      barrierColor: Colors.black45,
      barrierDismissible: true,
      barrierLabel: MaterialLocalizations.of(context).modalBarrierDismissLabel,
      transitionDuration: const Duration(milliseconds: 220),
      pageBuilder: (dialogContext, _, __) {
        return StatefulBuilder(
          builder: (context, setPanelState) {
            void closeSidebar() {
              Navigator.of(dialogContext).maybePop();
            }

            void openRightPanel(_IosMobileRightPanelMode mode) {
              closeSidebar();
              WidgetsBinding.instance.addPostFrameCallback((_) {
                if (!mounted) {
                  return;
                }
                unawaited(_openMobileRightPanel(mode: mode));
              });
            }

            Future<void> refreshRuntime() async {
              setPanelState(() {});
              await _refreshRuntime();
            }

            return _IosLeftSidebarSheet(
              status: _status,
              runtimeUrl: _api.baseUrl,
              session: _session,
              refreshing: _refreshing,
              activeWorkspace: _activeWorkspace,
              standaloneSelected: _standaloneChatActive,
              standaloneHasMessages: _standaloneMessages.isNotEmpty,
              activeWorkspacePath: _activeMobileChatWorkspacePath,
              workspaces: _workspaceEntries,
              messages: List.unmodifiable(_messages),
              historyByWorkspace: Map.unmodifiable(
                _chatHistory.historyByWorkspace,
              ),
              historyLoadingWorkspaces: Set.unmodifiable(
                _chatHistoryLoadingWorkspaces,
              ),
              historyErrorByWorkspace: Map.unmodifiable(
                _chatHistoryErrorByWorkspace,
              ),
              onClose: closeSidebar,
              onRefresh: _refreshing ? null : () => unawaited(refreshRuntime()),
              onNewChat: () {
                _startNewMobileChat();
                closeSidebar();
              },
              onSelectStandaloneChat: () {
                _selectStandaloneMobileChat();
                closeSidebar();
              },
              onOpenPluginsManager: () {
                openRightPanel(_IosMobileRightPanelMode.settings);
              },
              onOpenProjectManager: () {
                openRightPanel(_IosMobileRightPanelMode.runtime);
              },
              onSelectWorkspace: (workspace) {
                _selectMobileWorkspace(workspace);
                closeSidebar();
              },
              onOpenHistory: (workspace, item) {
                closeSidebar();
                unawaited(_openMobileProjectHistory(workspace, item));
              },
              onArchiveHistory: (workspace, item) {
                unawaited(() async {
                  await _archiveMobileProjectHistory(workspace, item);
                  if (mounted) {
                    setPanelState(() {});
                  }
                }());
              },
              onOpenRuntime: () {
                openRightPanel(_IosMobileRightPanelMode.runtime);
              },
            );
          },
        );
      },
      transitionBuilder: (_, animation, __, child) {
        final curved = CurvedAnimation(
          parent: animation,
          curve: Curves.easeOutCubic,
          reverseCurve: Curves.easeInCubic,
        );
        return SlideTransition(
          position: Tween<Offset>(
            begin: const Offset(-1, 0),
            end: Offset.zero,
          ).animate(curved),
          child: child,
        );
      },
    );
  }
}

class _IosLeftSidebarSheet extends StatelessWidget {
  const _IosLeftSidebarSheet({
    required this.status,
    required this.runtimeUrl,
    required this.session,
    required this.refreshing,
    required this.activeWorkspace,
    required this.standaloneSelected,
    required this.standaloneHasMessages,
    required this.activeWorkspacePath,
    required this.workspaces,
    required this.messages,
    required this.historyByWorkspace,
    required this.historyLoadingWorkspaces,
    required this.historyErrorByWorkspace,
    required this.onClose,
    required this.onRefresh,
    required this.onNewChat,
    required this.onSelectStandaloneChat,
    required this.onOpenPluginsManager,
    required this.onOpenProjectManager,
    required this.onSelectWorkspace,
    required this.onOpenHistory,
    required this.onArchiveHistory,
    required this.onOpenRuntime,
  });

  final String status;
  final String runtimeUrl;
  final RuntimeSession? session;
  final bool refreshing;
  final RuntimeWorkspaceEntry? activeWorkspace;
  final bool standaloneSelected;
  final bool standaloneHasMessages;
  final String activeWorkspacePath;
  final List<RuntimeWorkspaceEntry> workspaces;
  final List<ChatMessage> messages;
  final Map<String, List<ProjectChatHistoryItem>> historyByWorkspace;
  final Set<String> historyLoadingWorkspaces;
  final Map<String, String> historyErrorByWorkspace;
  final VoidCallback onClose;
  final VoidCallback? onRefresh;
  final VoidCallback onNewChat;
  final VoidCallback onSelectStandaloneChat;
  final VoidCallback onOpenPluginsManager;
  final VoidCallback onOpenProjectManager;
  final ValueChanged<RuntimeWorkspaceEntry> onSelectWorkspace;
  final void Function(
    RuntimeWorkspaceEntry workspace,
    ProjectChatHistoryItem item,
  )
  onOpenHistory;
  final void Function(
    RuntimeWorkspaceEntry workspace,
    ProjectChatHistoryItem item,
  )
  onArchiveHistory;
  final VoidCallback onOpenRuntime;

  @override
  Widget build(BuildContext context) {
    final screenWidth = MediaQuery.sizeOf(context).width;
    final drawerWidth = math.min(screenWidth * 0.88, 360.0);
    return Align(
      alignment: Alignment.centerLeft,
      child: Material(
        color: Colors.transparent,
        child: Container(
          key: const ValueKey('ios-left-sidebar'),
          width: drawerWidth,
          height: double.infinity,
          decoration: const BoxDecoration(
            color: _sidebarBackground,
            border: Border(right: BorderSide(color: _line)),
          ),
          child: SafeArea(
            right: false,
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(20, 14, 8, 8),
                  child: Row(
                    children: [
                      const Expanded(
                        child: Text(
                          'TasteCode',
                          style: TextStyle(
                            color: _text,
                            fontSize: 22,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      IconButton(
                        tooltip: 'Close',
                        onPressed: onClose,
                        icon: const Icon(
                          Icons.close_rounded,
                          color: _muted,
                          size: _iosActionIconSize,
                        ),
                      ),
                    ],
                  ),
                ),
                Expanded(
                  child: SingleChildScrollView(
                    padding: const EdgeInsets.fromLTRB(10, 0, 10, 22),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        _IosLeftSidebarRuntimeCard(
                          status: status,
                          runtimeUrl: runtimeUrl,
                          session: session,
                          refreshing: refreshing,
                          onRefresh: onRefresh,
                        ),
                        const SizedBox(height: 18),
                        _IosLeftSidebarAction(
                          key: const ValueKey('ios-left-sidebar-new-chat'),
                          icon: Icons.edit_note_outlined,
                          title: 'New Chat',
                          subtitle: standaloneSelected
                              ? 'Standalone conversation'
                              : activeWorkspace?.name ?? 'Project conversation',
                          onPressed: onNewChat,
                        ),
                        _IosStandaloneChatRow(
                          selected: standaloneSelected,
                          hasMessages: standaloneHasMessages,
                          messageCount: standaloneSelected
                              ? messages.length
                              : 0,
                          onTap: onSelectStandaloneChat,
                        ),
                        const SizedBox(height: 18),
                        const _IosLeftSidebarSectionHeader(title: 'Projects'),
                        const SizedBox(height: 6),
                        if (workspaces.isEmpty)
                          const _IosLeftSidebarEmptyState(
                            icon: Icons.folder_off_outlined,
                            title: 'No projects loaded',
                            body:
                                'Refresh the runtime to load desktop workspaces.',
                          )
                        else
                          for (final workspace in workspaces) ...[
                            _IosProjectHistorySection(
                              workspace: workspace,
                              selected:
                                  activeWorkspacePath.isNotEmpty &&
                                  sameWorkspacePath(
                                    workspace.path,
                                    activeWorkspacePath,
                                  ),
                              messages: messages,
                              history:
                                  historyByWorkspace[normalizeWorkspacePath(
                                    workspace.path,
                                  )] ??
                                  const [],
                              loading: historyLoadingWorkspaces.contains(
                                normalizeWorkspacePath(workspace.path),
                              ),
                              errorText:
                                  historyErrorByWorkspace[normalizeWorkspacePath(
                                    workspace.path,
                                  )] ??
                                  '',
                              onSelectWorkspace: () =>
                                  onSelectWorkspace(workspace),
                              onOpenHistory: (item) =>
                                  onOpenHistory(workspace, item),
                              onArchiveHistory: (item) =>
                                  onArchiveHistory(workspace, item),
                            ),
                            const SizedBox(height: 16),
                          ],
                        const SizedBox(height: 8),
                        _IosLeftSidebarAction(
                          icon: Icons.extension_outlined,
                          title: 'Plugins Manager',
                          subtitle: 'Manage available tools',
                          onPressed: onOpenPluginsManager,
                        ),
                        _IosLeftSidebarAction(
                          icon: Icons.folder_copy_outlined,
                          title: 'Project Manager',
                          subtitle: 'Switch desktop workspaces',
                          onPressed: onOpenProjectManager,
                        ),
                      ],
                    ),
                  ),
                ),
                SafeArea(
                  top: false,
                  child: _IosLeftSidebarAction(
                    icon: Icons.dns_outlined,
                    title: 'Runtime',
                    subtitle: status,
                    onPressed: onOpenRuntime,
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

class _IosLeftSidebarRuntimeCard extends StatelessWidget {
  const _IosLeftSidebarRuntimeCard({
    required this.status,
    required this.runtimeUrl,
    required this.session,
    required this.refreshing,
    required this.onRefresh,
  });

  final String status;
  final String runtimeUrl;
  final RuntimeSession? session;
  final bool refreshing;
  final VoidCallback? onRefresh;

  @override
  Widget build(BuildContext context) {
    final online =
        status.toLowerCase().contains('online') ||
        status.toLowerCase().contains('ready') ||
        status.toLowerCase().contains('using');
    final provider = [
      if (session?.provider.trim().isNotEmpty == true) session!.provider,
      if (session?.model.trim().isNotEmpty == true) session!.model,
    ].join(' / ');
    return SizedBox(
      width: double.infinity,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                _IosLeftSidebarStatusDot(
                  color: online ? _green : _yellow,
                  refreshing: refreshing,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    status,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 15,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                IconButton(
                  tooltip: refreshing ? 'Refreshing' : 'Refresh runtime',
                  onPressed: onRefresh,
                  visualDensity: VisualDensity.compact,
                  icon: refreshing
                      ? const SizedBox(
                          width: _iosSmallIconSize,
                          height: _iosSmallIconSize,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(
                          Icons.refresh_rounded,
                          color: _muted,
                          size: _iosSmallIconSize,
                        ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              runtimeUrl,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
            if (provider.trim().isNotEmpty) ...[
              const SizedBox(height: 8),
              Text(
                provider,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: Color(0xffc8ced9), fontSize: 12),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _IosLeftSidebarStatusDot extends StatelessWidget {
  const _IosLeftSidebarStatusDot({
    required this.color,
    required this.refreshing,
  });

  final Color color;
  final bool refreshing;

  @override
  Widget build(BuildContext context) {
    if (refreshing) {
      return SizedBox(
        width: _iosTinyIconSize,
        height: _iosTinyIconSize,
        child: CircularProgressIndicator(strokeWidth: 2, color: color),
      );
    }
    return Container(
      width: 8,
      height: 8,
      decoration: BoxDecoration(color: color, shape: BoxShape.circle),
    );
  }
}

class _IosLeftSidebarAction extends StatelessWidget {
  const _IosLeftSidebarAction({
    super.key,
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.onPressed,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onPressed,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 11),
          child: Row(
            children: [
              Icon(icon, color: _yellow, size: _iosActionIconSize),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: _text,
                        fontSize: 14,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    const SizedBox(height: 3),
                    Text(
                      subtitle,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 12),
                    ),
                  ],
                ),
              ),
              const Icon(
                Icons.chevron_right_rounded,
                color: Color(0xff5e6470),
                size: _iosActionIconSize,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _IosStandaloneChatRow extends StatelessWidget {
  const _IosStandaloneChatRow({
    required this.selected,
    required this.hasMessages,
    required this.messageCount,
    required this.onTap,
  });

  final bool selected;
  final bool hasMessages;
  final int messageCount;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final subtitle = selected && messageCount > 0
        ? '$messageCount messages'
        : hasMessages
        ? 'Saved standalone conversation'
        : 'Chat without a project workspace';
    return Material(
      color: Colors.transparent,
      child: InkWell(
        key: const ValueKey('ios-left-sidebar-standalone-chat'),
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
          child: Row(
            children: [
              Icon(
                selected ? Icons.chat_rounded : Icons.chat_outlined,
                color: selected ? _yellow : _muted,
                size: _iosActionIconSize,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'Standalone Chat',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: selected ? _yellow : _text,
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      subtitle,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 11),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _IosLeftSidebarSectionHeader extends StatelessWidget {
  const _IosLeftSidebarSectionHeader({required this.title});

  final String title;

  @override
  Widget build(BuildContext context) {
    return Text(
      title.toUpperCase(),
      style: const TextStyle(
        color: Color(0xff7f8796),
        fontSize: 11,
        fontWeight: FontWeight.w800,
        letterSpacing: 0,
      ),
    );
  }
}

class _IosProjectHistorySection extends StatelessWidget {
  const _IosProjectHistorySection({
    required this.workspace,
    required this.selected,
    required this.messages,
    required this.history,
    required this.loading,
    required this.errorText,
    required this.onSelectWorkspace,
    required this.onOpenHistory,
    required this.onArchiveHistory,
  });

  final RuntimeWorkspaceEntry workspace;
  final bool selected;
  final List<ChatMessage> messages;
  final List<ProjectChatHistoryItem> history;
  final bool loading;
  final String errorText;
  final VoidCallback onSelectWorkspace;
  final ValueChanged<ProjectChatHistoryItem> onOpenHistory;
  final ValueChanged<ProjectChatHistoryItem> onArchiveHistory;

  @override
  Widget build(BuildContext context) {
    final hasCurrentChat = selected && messages.isNotEmpty;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _IosProjectHeaderRow(
          workspace: workspace,
          selected: selected,
          onTap: onSelectWorkspace,
        ),
        const SizedBox(height: 4),
        if (hasCurrentChat)
          Padding(
            padding: const EdgeInsets.only(left: 34),
            child: _IosHistoryPreviewRow(
              icon: Icons.chat_bubble_outline,
              title: _currentChatTitle(messages),
              subtitle: '${messages.length} messages',
              active: true,
              onTap: onSelectWorkspace,
            ),
          ),
        if (loading)
          const Padding(
            padding: EdgeInsets.only(left: 34, top: 8, bottom: 6),
            child: Text(
              'Loading history...',
              style: TextStyle(color: _muted, fontSize: 12),
            ),
          )
        else if (errorText.trim().isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(left: 34, top: 8, bottom: 6),
            child: Text(
              'History unavailable',
              style: TextStyle(
                color: _red.withValues(alpha: 0.85),
                fontSize: 12,
              ),
            ),
          )
        else if (history.isEmpty && !hasCurrentChat)
          const Padding(
            padding: EdgeInsets.only(left: 34, top: 8, bottom: 6),
            child: Text(
              'No chat history yet',
              style: TextStyle(color: _muted, fontSize: 12),
            ),
          )
        else
          for (final item in history.take(8))
            Padding(
              padding: const EdgeInsets.only(left: 34),
              child: _IosHistoryPreviewRow(
                key: ValueKey(
                  'ios-left-sidebar-history-${workspace.path}-${item.chatId}',
                ),
                icon: item.running
                    ? Icons.sync_rounded
                    : Icons.chat_bubble_outline,
                title: item.title.trim().isEmpty ? 'Chat history' : item.title,
                subtitle: item.preview.trim().isEmpty
                    ? '${item.turnCount} turns'
                    : item.preview,
                active: item.active,
                archiveTooltip: item.running
                    ? 'Chat is running'
                    : 'Archive chat',
                onArchive: item.running ? null : () => onArchiveHistory(item),
                onTap: () => onOpenHistory(item),
              ),
            ),
      ],
    );
  }

  static String _currentChatTitle(List<ChatMessage> messages) {
    for (final message in messages) {
      if (message.role == MessageRole.user && message.text.trim().isNotEmpty) {
        return previewText(message.text, max: 42);
      }
    }
    return 'Current Chat';
  }
}

class _IosProjectHeaderRow extends StatelessWidget {
  const _IosProjectHeaderRow({
    required this.workspace,
    required this.selected,
    required this.onTap,
  });

  final RuntimeWorkspaceEntry workspace;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final path = normalizeWorkspacePath(workspace.path);
    return Material(
      color: Colors.transparent,
      child: InkWell(
        key: ValueKey('ios-left-sidebar-project-$path'),
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
          child: Row(
            children: [
              Icon(
                selected
                    ? Icons.folder_special_outlined
                    : Icons.folder_outlined,
                color: selected ? _yellow : _muted,
                size: _iosActionIconSize,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      workspace.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: selected ? _yellow : _text,
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      path,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 11),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _IosHistoryPreviewRow extends StatelessWidget {
  const _IosHistoryPreviewRow({
    super.key,
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.active,
    this.archiveTooltip,
    this.onArchive,
    required this.onTap,
  });

  final IconData icon;
  final String title;
  final String subtitle;
  final bool active;
  final String? archiveTooltip;
  final VoidCallback? onArchive;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 7),
          child: Row(
            children: [
              Icon(
                icon,
                color: active ? _yellow : _muted,
                size: _iosSmallIconSize,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: active ? _yellow : _text,
                        fontSize: 13,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                    if (subtitle.trim().isNotEmpty) ...[
                      const SizedBox(height: 2),
                      Text(
                        subtitle,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: _muted, fontSize: 11),
                      ),
                    ],
                  ],
                ),
              ),
              if (archiveTooltip != null)
                IconButton(
                  tooltip: archiveTooltip,
                  onPressed: onArchive,
                  visualDensity: VisualDensity.compact,
                  icon: Icon(
                    Icons.archive_outlined,
                    color: onArchive == null ? const Color(0xff5e6470) : _muted,
                    size: _iosSmallIconSize,
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _IosLeftSidebarEmptyState extends StatelessWidget {
  const _IosLeftSidebarEmptyState({
    required this.icon,
    required this.title,
    required this.body,
  });

  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(14),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, color: _muted, size: _iosActionIconSize),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 14,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  body,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 12,
                    height: 1.3,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
