// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../tastecode_ui.dart';

class _ReviewPanel extends StatelessWidget {
  const _ReviewPanel({
    required this.diff,
    required this.todos,
    required this.latestTurnSummary,
    required this.latestTurnChangeControls,
    required this.selectedArtifactPath,
    required this.selectedMarkdownArtifactPath,
    required this.markdownTabs,
    required this.browserTabs,
    required this.selectedBrowserTabId,
    required this.plugins,
    required this.openPluginTabIds,
    required this.selectedPluginTabId,
    required this.mode,
    required this.reviewDiffScope,
    required this.todosTabOpen,
    required this.reviewTabOpen,
    required this.settingsTabOpen,
    required this.tailscaleTabOpen,
    required this.gsdTabAvailable,
    required this.gsdTabOpen,
    required this.projectName,
    required this.workspacePath,
    required this.projectRoot,
    required this.settings,
    required this.permissionMode,
    required this.onReloadSettings,
    required this.onFetchTailnetStatus,
    required this.onFetchTailnetDevices,
    required this.onFetchTailnetUsers,
    required this.onFetchTailnetPolicyPreview,
    required this.onSaveRawSettings,
    required this.onSaveWorkspaceSettings,
    required this.onInsertGsdPrompt,
    required this.onRunGsdPrompt,
    required this.superpowerState,
    required this.superpowerConnected,
    required this.superpowerBusy,
    required this.superpowerTabAvailable,
    required this.superpowerTabOpen,
    required this.onModeChanged,
    required this.onReviewDiffScopeChanged,
    required this.onSelectMarkdown,
    required this.onSelectBrowserTab,
    required this.onSelectPluginTab,
    required this.onCloseBrowserTab,
    required this.onClosePluginTab,
    required this.onRestorePluginTab,
    required this.onOpenBrowserTabExternally,
    required this.onSubmitBrowserElementPrompt,
    required this.onCloseMode,
    required this.onRestoreMode,
    required this.onStartSuperpower,
    required this.onStartTransformerSuperpower,
    required this.onRequestSuperpowerMilestone,
    required this.onApproveSuperpower,
    required this.onRefreshSuperpower,
    required this.onRunPluginAction,
    required this.onCloseMarkdown,
    required this.onRefresh,
    required this.onCollapseRightPanel,
    required this.onReadMarkdownArtifact,
  });

  final RuntimeDiff? diff;
  final List<TodoListItem> todos;
  final TurnToolSummary? latestTurnSummary;
  final TurnChangeSummaryControls? latestTurnChangeControls;
  final String selectedArtifactPath;
  final String selectedMarkdownArtifactPath;
  final List<_MarkdownArtifactTab> markdownTabs;
  final List<_BrowserPanelTab> browserTabs;
  final String selectedBrowserTabId;
  final List<PluginSummaryItem> plugins;
  final Set<String> openPluginTabIds;
  final String selectedPluginTabId;
  final ReviewPanelMode mode;
  final ReviewDiffScope reviewDiffScope;
  final bool todosTabOpen;
  final bool reviewTabOpen;
  final bool settingsTabOpen;
  final bool tailscaleTabOpen;
  final bool gsdTabAvailable;
  final bool gsdTabOpen;
  final String projectName;
  final String workspacePath;
  final FileEntry? projectRoot;
  final RuntimeSettings? settings;
  final String permissionMode;
  final Future<RuntimeSettings?> Function() onReloadSettings;
  final Future<TailnetRuntimeStatus> Function() onFetchTailnetStatus;
  final Future<List<TailnetDevice>> Function() onFetchTailnetDevices;
  final Future<List<TailnetUser>> Function() onFetchTailnetUsers;
  final Future<TailnetPolicyPreview> Function() onFetchTailnetPolicyPreview;
  final Future<void> Function(String scope, String rawJson) onSaveRawSettings;
  final Future<void> Function(WorkspaceSettingsPatch) onSaveWorkspaceSettings;
  final ValueChanged<String> onInsertGsdPrompt;
  final Future<void> Function(String) onRunGsdPrompt;
  final ProjectSuperpowerState superpowerState;
  final bool superpowerConnected;
  final bool superpowerBusy;
  final bool superpowerTabAvailable;
  final bool superpowerTabOpen;
  final ValueChanged<ReviewPanelMode> onModeChanged;
  final ValueChanged<ReviewDiffScope> onReviewDiffScopeChanged;
  final ValueChanged<String> onSelectMarkdown;
  final ValueChanged<String> onSelectBrowserTab;
  final ValueChanged<String> onSelectPluginTab;
  final ValueChanged<String> onCloseBrowserTab;
  final ValueChanged<String> onClosePluginTab;
  final ValueChanged<String> onRestorePluginTab;
  final ValueChanged<_BrowserPanelTab> onOpenBrowserTabExternally;
  final Future<void> Function(
    String prompt,
    BrowserElementContext context,
    BrowserSourceTraceContext sourceTrace,
  ) onSubmitBrowserElementPrompt;
  final ValueChanged<ReviewPanelMode> onCloseMode;
  final ValueChanged<ReviewPanelMode> onRestoreMode;
  final Future<void> Function(String requirement) onStartSuperpower;
  final Future<void> Function(String requirement) onStartTransformerSuperpower;
  final Future<void> Function(String milestone) onRequestSuperpowerMilestone;
  final Future<void> Function() onApproveSuperpower;
  final Future<void> Function() onRefreshSuperpower;
  final Future<void> Function(
    PluginSummaryItem plugin,
    PluginRightSidebarTabItem tab,
    PluginRightSidebarActionItem action,
    String input,
  ) onRunPluginAction;
  final ValueChanged<String> onCloseMarkdown;
  final Future<void> Function() onRefresh;
  final VoidCallback onCollapseRightPanel;
  final Future<String> Function(_MarkdownArtifactTab tab)
      onReadMarkdownArtifact;

  @override
  Widget build(BuildContext context) {
    final totals = _diffTotals(diff);
    final reviewSummary = latestTurnSummary;
    final reviewTotals = reviewSummary == null
        ? const _DiffTotals(files: 0, added: 0, removed: 0)
        : _DiffTotals(
            files: reviewSummary.changedFiles.length,
            added: reviewSummary.totalAdded,
            removed: reviewSummary.totalRemoved,
          );
    final selectedMarkdownTab = _selectedMarkdownTab(
      markdownTabs,
      selectedMarkdownArtifactPath,
    );
    final selectedBrowserTab = _selectedBrowserTab(
      browserTabs,
      selectedBrowserTabId,
    );
    final pluginTabs = pluginRightSidebarTabs(plugins);
    final visiblePluginTabs = pluginTabs
        .where((item) => openPluginTabIds.contains(item.key))
        .toList();
    final selectedPluginTab = _selectedPluginTab(
      visiblePluginTabs,
      selectedPluginTabId,
    );
    final effectiveMode = effectiveReviewPanelMode(
      mode: mode,
      todosTabOpen: todosTabOpen,
      reviewTabOpen: reviewTabOpen,
      settingsTabOpen: settingsTabOpen,
      tailscaleTabOpen: tailscaleTabOpen,
      gsdTabAvailable: gsdTabAvailable,
      gsdTabOpen: gsdTabOpen,
      hasPluginTabs: visiblePluginTabs.isNotEmpty,
      hasMarkdownTabs: markdownTabs.isNotEmpty,
      hasBrowserTabs: browserTabs.isNotEmpty,
      superpowerTabAvailable: superpowerTabAvailable,
      superpowerTabOpen: superpowerTabOpen,
    );
    final headerTotals = effectiveMode == ReviewPanelMode.review
        ? (reviewDiffScope == ReviewDiffScope.latestTurn
            ? reviewTotals
            : totals)
        : totals;
    final todoProgress = buildTodoProgress(todos);
    final rightSidebarTabs = <RightSidebarTabDescriptor<ReviewPanelMode>>[
      RightSidebarTabDescriptor(
        id: 'todos',
        mode: ReviewPanelMode.todos,
        label: 'Todos',
        icon: Icons.task_alt,
        open: todosTabOpen,
        selected: effectiveMode == ReviewPanelMode.todos,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Task checklist',
        useCase: 'Track what the agent is doing and what still needs review.',
        guide:
            'Use Todos to follow the active plan. Completed items stay visible so you can understand progress without reading the full chat.',
        pinned: true,
        onTap: () => onModeChanged(ReviewPanelMode.todos),
        onClose: () => onCloseMode(ReviewPanelMode.todos),
      ),
      RightSidebarTabDescriptor(
        id: 'review',
        mode: ReviewPanelMode.review,
        label: 'Review',
        icon: Icons.fact_check_outlined,
        open: reviewTabOpen,
        selected: effectiveMode == ReviewPanelMode.review,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Diff and tool review',
        useCase: 'Review changed files, tool activity, and latest-turn impact.',
        guide:
            'Switch scope between latest-turn and workspace review. Use this tab before approving changes, committing, or asking the agent to fix a specific file.',
        pinned: true,
        onTap: () => onModeChanged(ReviewPanelMode.review),
        onClose: () => onCloseMode(ReviewPanelMode.review),
      ),
      RightSidebarTabDescriptor(
        id: 'settings',
        mode: ReviewPanelMode.settings,
        label: 'Settings',
        icon: Icons.settings_outlined,
        open: settingsTabOpen,
        selected: effectiveMode == ReviewPanelMode.settings,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Runtime and workspace settings',
        useCase:
            'Tune runtime, permissions, workspace behavior, and network settings.',
        guide:
            'Settings is for real configuration. It is separate from guides so help text only appears when you press an info icon.',
        onTap: () => onModeChanged(ReviewPanelMode.settings),
        onClose: () => onCloseMode(ReviewPanelMode.settings),
      ),
      RightSidebarTabDescriptor(
        id: 'tailscale',
        mode: ReviewPanelMode.tailscale,
        label: 'Tailscale',
        icon: Icons.vpn_lock_outlined,
        open: tailscaleTabOpen,
        selected: effectiveMode == ReviewPanelMode.tailscale,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Remote access configuration',
        useCase:
            'Configure tailnet access, device inventory, and policy preview.',
        guide:
            'Use Tailscale to make this runtime reachable over a private tailnet. Enable runtime serving, configure tags/admin API, then refresh status and policy preview.',
        onTap: () => onModeChanged(ReviewPanelMode.tailscale),
        onClose: () => onCloseMode(ReviewPanelMode.tailscale),
      ),
      RightSidebarTabDescriptor(
        id: 'gsd',
        mode: ReviewPanelMode.gsd,
        label: 'GSD',
        icon: Icons.route_outlined,
        available: gsdTabAvailable,
        open: gsdTabOpen,
        selected: effectiveMode == ReviewPanelMode.gsd,
        restorable: true,
        group: RightSidebarTabGroup.workflow,
        subtitle: 'Product builder workflow',
        useCase:
            'Turn product ideas into scoped plans, prompts, and build steps.',
        guide:
            'Use GSD when you want a guided product-builder flow: describe the goal, insert a prompt, or run a structured builder prompt.',
        onTap: () => onModeChanged(ReviewPanelMode.gsd),
        onClose: () => onCloseMode(ReviewPanelMode.gsd),
      ),
      RightSidebarTabDescriptor(
        id: 'superpower',
        mode: ReviewPanelMode.superpower,
        label: 'Superpower',
        icon: Icons.bolt,
        available: superpowerTabAvailable,
        open: superpowerTabOpen,
        selected: effectiveMode == ReviewPanelMode.superpower,
        restorable: true,
        group: RightSidebarTabGroup.workflow,
        subtitle: 'Superpower workflow',
        useCase: 'Run skill-driven workflows with milestones and approvals.',
        guide:
            'Start a Superpower when you want a disciplined workflow. Use milestones for checkpoints and approve when the planned step is ready.',
        onTap: () => onModeChanged(ReviewPanelMode.superpower),
        onClose: () => onCloseMode(ReviewPanelMode.superpower),
      ),
      for (final item in pluginTabs)
        RightSidebarTabDescriptor(
          id: item.key,
          mode: ReviewPanelMode.plugin,
          label: item.tab.title,
          icon: pluginSidebarIcon(item.tab.icon),
          available: item.plugin.enabled,
          open: openPluginTabIds.contains(item.key),
          group: RightSidebarTabGroup.plugin,
          subtitle: item.plugin.name,
          useCase: pluginTabUseCase(item),
          guide: pluginTabGuide(item),
          selected: effectiveMode == ReviewPanelMode.plugin &&
              item.key == selectedPluginTab?.key,
          restorable: true,
          onTap: () => onSelectPluginTab(item.key),
          onClose: () => onClosePluginTab(item.key),
          onRestore: () => onRestorePluginTab(item.key),
        ),
      for (final tab in markdownTabs)
        RightSidebarTabDescriptor(
          id: 'markdown:${tab.reviewPath}',
          mode: ReviewPanelMode.markdown,
          label: tab.title,
          icon: Icons.description_outlined,
          group: RightSidebarTabGroup.artifact,
          subtitle: tab.reviewPath,
          useCase:
              'Read generated markdown artifacts without leaving the chat.',
          guide:
              'Artifact tabs open when the agent creates or references markdown. Close previews you no longer need from the tab manager.',
          selected: effectiveMode == ReviewPanelMode.markdown &&
              tab.reviewPath == selectedMarkdownTab?.reviewPath,
          restorable: false,
          onTap: () => onSelectMarkdown(tab.reviewPath),
          onClose: () => onCloseMarkdown(tab.reviewPath),
        ),
      for (final tab in browserTabs)
        RightSidebarTabDescriptor(
          id: 'browser:${tab.id}',
          mode: ReviewPanelMode.browser,
          label: tab.title,
          icon: Icons.web_asset_outlined,
          group: RightSidebarTabGroup.browser,
          subtitle: tab.uri.toString(),
          useCase: 'Preview local web apps or external pages inside TasteCode.',
          guide:
              'Use Browser tabs to inspect running previews. Open externally when you need full browser tools, or close stale previews from the tab manager.',
          selected: effectiveMode == ReviewPanelMode.browser &&
              tab.id == selectedBrowserTab?.id,
          restorable: false,
          onTap: () => onSelectBrowserTab(tab.id),
          onClose: () => onCloseBrowserTab(tab.id),
        ),
    ];
    final hasOpenTabs = hasOpenRightSidebarTabs(rightSidebarTabs);
    final activeTab = _activeRightSidebarTab(rightSidebarTabs, effectiveMode);
    return Container(
      color: tcSidebarBackground,
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(18, 16, 14, 12),
            child: Column(
              children: [
                _RightSidebarTabStrip<ReviewPanelMode>(
                  tabs: rightSidebarTabs,
                  onRestore: onRestoreMode,
                  onRefresh: onRefresh,
                  onCollapse: onCollapseRightPanel,
                ),
                const SizedBox(height: 12),
                if (activeTab != null)
                  _RightSidebarUseCaseHeader<ReviewPanelMode>(tab: activeTab),
                const SizedBox(height: 12),
                if (effectiveMode == ReviewPanelMode.todos)
                  _TodoProgressHeader(progress: todoProgress)
                else if (effectiveMode == ReviewPanelMode.review)
                  Row(
                    children: [
                      _ReviewDiffScopeSelector(
                        value: reviewDiffScope,
                        onChanged: onReviewDiffScopeChanged,
                      ),
                      if (reviewDiffScope == ReviewDiffScope.latestTurn &&
                          latestTurnChangeControls != null) ...[
                        const SizedBox(width: 8),
                        _TurnChangeSummaryButton(
                          controls: latestTurnChangeControls!,
                        ),
                      ],
                      const Spacer(),
                      const Icon(Icons.more_horiz, size: 18, color: tcMuted),
                      const SizedBox(width: 12),
                      Text(
                        '${headerTotals.files} files',
                        style: const TextStyle(color: tcMuted, fontSize: 12),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        '+${headerTotals.added}',
                        style: const TextStyle(
                            color: tcGreen, fontWeight: tcAppFontWeight),
                      ),
                      const SizedBox(width: 4),
                      Text(
                        '-${headerTotals.removed}',
                        style: const TextStyle(
                            color: tcRed, fontWeight: tcAppFontWeight),
                      ),
                    ],
                  )
                else if (effectiveMode == ReviewPanelMode.gsd)
                  const Row(
                    children: [
                      Icon(Icons.route_outlined, size: 16, color: tcYellow),
                      SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          'GSD Product Builder',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: tcText,
                            fontWeight: tcAppFontWeight,
                            fontSize: 14,
                          ),
                        ),
                      ),
                      SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          'plan • build • ship',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          textAlign: TextAlign.end,
                          style: TextStyle(color: tcMuted, fontSize: 12),
                        ),
                      ),
                    ],
                  )
                else if (effectiveMode == ReviewPanelMode.settings)
                  const Row(
                    children: [
                      Icon(Icons.settings_outlined, size: 16, color: tcBlue),
                      SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          'Settings',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: tcText,
                            fontWeight: tcAppFontWeight,
                            fontSize: 14,
                          ),
                        ),
                      ),
                      SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          'user • project',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          textAlign: TextAlign.end,
                          style: TextStyle(color: tcMuted, fontSize: 12),
                        ),
                      ),
                    ],
                  )
                else if (effectiveMode == ReviewPanelMode.tailscale)
                  const Row(
                    children: [
                      Icon(Icons.vpn_lock_outlined, size: 16, color: tcBlue),
                      SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          'Tailscale remote access',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: tcText,
                            fontWeight: tcAppFontWeight,
                            fontSize: 14,
                          ),
                        ),
                      ),
                      SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          'tailnet • policy',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          textAlign: TextAlign.end,
                          style: TextStyle(color: tcMuted, fontSize: 12),
                        ),
                      ),
                    ],
                  )
                else if (effectiveMode == ReviewPanelMode.superpower)
                  Row(
                    children: [
                      const Icon(Icons.bolt, size: 16, color: tcBlue),
                      const SizedBox(width: 8),
                      const Expanded(
                        child: Text(
                          'Superpower workflow',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: tcText,
                            fontWeight: tcAppFontWeight,
                            fontSize: 14,
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          superpowerState.active
                              ? superpowerState.status
                              : 'inactive',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          textAlign: TextAlign.end,
                          style: const TextStyle(color: tcMuted, fontSize: 12),
                        ),
                      ),
                    ],
                  )
                else if (effectiveMode == ReviewPanelMode.plugin &&
                    selectedPluginTab != null)
                  _PluginSidebarHeader(item: selectedPluginTab)
                else if (effectiveMode == ReviewPanelMode.browser &&
                    selectedBrowserTab != null)
                  _BrowserPanelHeader(
                    tab: selectedBrowserTab,
                    onOpenExternal: () =>
                        onOpenBrowserTabExternally(selectedBrowserTab),
                  )
                else if (selectedMarkdownTab != null)
                  _MarkdownArtifactHeader(tab: selectedMarkdownTab)
                else
                  const SizedBox.shrink(),
              ],
            ),
          ),
          const Divider(height: 1, color: tcLine),
          Expanded(
            child: !hasOpenTabs
                ? const _EmptyRightPanelTabsView()
                : effectiveMode == ReviewPanelMode.todos
                    ? _TodoSidebarView(todos: todos, progress: todoProgress)
                    : effectiveMode == ReviewPanelMode.review
                        ? _ReviewDiffView(
                            scope: reviewDiffScope,
                            summary: reviewSummary,
                            diff: diff,
                            selectedArtifactPath: selectedArtifactPath,
                            onRefresh: onRefresh,
                          )
                        : effectiveMode == ReviewPanelMode.gsd
                            ? SingleChildScrollView(
                                key: const ValueKey('gsd-sidebar-body'),
                                padding: const EdgeInsets.all(16),
                                child: _GSDProductBuilderLanding(
                                  projectName: projectName,
                                  workspacePath: workspacePath,
                                  projectRoot: projectRoot,
                                  onInsertPrompt: onInsertGsdPrompt,
                                  onRunPrompt: onRunGsdPrompt,
                                  compact: true,
                                ),
                              )
                            : effectiveMode == ReviewPanelMode.settings
                                ? _SettingsDialog(
                                    settings: settings,
                                    permissionMode: permissionMode,
                                    onReload: onReloadSettings,
                                    onFetchTailnetStatus: onFetchTailnetStatus,
                                    onFetchTailnetDevices:
                                        onFetchTailnetDevices,
                                    onFetchTailnetUsers: onFetchTailnetUsers,
                                    onFetchTailnetPolicyPreview:
                                        onFetchTailnetPolicyPreview,
                                    onSaveRawSettings: onSaveRawSettings,
                                    onSaveWorkspaceSettings:
                                        onSaveWorkspaceSettings,
                                    embedded: true,
                                  )
                                : effectiveMode == ReviewPanelMode.tailscale
                                    ? _SettingsDialog(
                                        settings: settings,
                                        permissionMode: permissionMode,
                                        onReload: onReloadSettings,
                                        onFetchTailnetStatus:
                                            onFetchTailnetStatus,
                                        onFetchTailnetDevices:
                                            onFetchTailnetDevices,
                                        onFetchTailnetUsers:
                                            onFetchTailnetUsers,
                                        onFetchTailnetPolicyPreview:
                                            onFetchTailnetPolicyPreview,
                                        onSaveRawSettings: onSaveRawSettings,
                                        onSaveWorkspaceSettings:
                                            onSaveWorkspaceSettings,
                                        embedded: true,
                                        initialSection:
                                            _SettingsDialogSection.tailscale,
                                      )
                                    : effectiveMode ==
                                            ReviewPanelMode.superpower
                                        ? SuperpowerPanel(
                                            state: superpowerState,
                                            connected: superpowerConnected,
                                            busy: superpowerBusy,
                                            onStart: onStartSuperpower,
                                            onStartTransformer:
                                                onStartTransformerSuperpower,
                                            onRequestMilestone:
                                                onRequestSuperpowerMilestone,
                                            onApprove: onApproveSuperpower,
                                            onRefresh: onRefreshSuperpower,
                                          )
                                        : effectiveMode ==
                                                ReviewPanelMode.plugin
                                            ? selectedPluginTab == null
                                                ? const _EmptyRightPanelTabsView()
                                                : _PluginWorkflowPanel(
                                                    item: selectedPluginTab,
                                                    onRunAction:
                                                        onRunPluginAction,
                                                  )
                                            : effectiveMode ==
                                                    ReviewPanelMode.browser
                                                ? selectedBrowserTab == null
                                                    ? const _EmptyRightPanelTabsView()
                                                    : _BrowserPanelView(
                                                        tab: selectedBrowserTab,
                                                        onOpenExternalUri: (uri) =>
                                                            onOpenBrowserTabExternally(
                                                          _BrowserPanelTab(
                                                            id: uri.toString(),
                                                            uri: uri,
                                                            title:
                                                                uri.host.isEmpty
                                                                    ? 'Browser'
                                                                    : uri.host,
                                                          ),
                                                        ),
                                                        onSubmitElementPrompt:
                                                            onSubmitBrowserElementPrompt,
                                                      )
                                                : selectedMarkdownTab == null
                                                    ? const _EmptyRightPanelTabsView()
                                                    : _MarkdownArtifactView(
                                                        tab:
                                                            selectedMarkdownTab,
                                                        onRead:
                                                            onReadMarkdownArtifact,
                                                      ),
          ),
        ],
      ),
    );
  }
}

enum ReviewPanelMode {
  todos,
  review,
  settings,
  tailscale,
  gsd,
  markdown,
  browser,
  superpower,
  plugin,
}

enum ReviewDiffScope { latestTurn, defaultBranch }

extension ReviewDiffScopePresentation on ReviewDiffScope {
  String get label {
    switch (this) {
      case ReviewDiffScope.latestTurn:
        return 'Latest turn';
      case ReviewDiffScope.defaultBranch:
        return 'Default branch';
    }
  }

  String get tooltip {
    switch (this) {
      case ReviewDiffScope.latestTurn:
        return 'Show file changes from the latest assistant turn';
      case ReviewDiffScope.defaultBranch:
        return 'Show workspace diff compared with the default branch';
    }
  }
}

ReviewDiffScope reviewScopeForSelectedArtifact({
  required ReviewDiffScope currentScope,
  required String selectedPath,
  required TurnToolSummary? latestTurnSummary,
}) {
  final trimmed = selectedPath.trim();
  final summary = latestTurnSummary;
  if (trimmed.isEmpty || summary == null || !summary.hasChanges) {
    return currentScope;
  }
  final latestDiffFiles = parseReviewDiffFiles(summary.rawDiff);
  if (latestDiffFiles
          .any((file) => artifactPathMatchesDiff(trimmed, file.path)) ||
      summary.changedFiles
          .any((file) => artifactPathMatchesDiff(trimmed, file.path))) {
    return ReviewDiffScope.latestTurn;
  }
  return currentScope;
}

class _BrowserPanelTab extends BrowserPanelTabData {
  const _BrowserPanelTab({
    required super.id,
    required super.uri,
    required super.title,
  });

  factory _BrowserPanelTab.fromTarget(String target, String workspacePath) {
    final uri = browserUriForTarget(target, workspacePath);
    final title = isHttpUrl(target)
        ? (uri.host.isEmpty ? target : uri.host)
        : basenamePath(target).trim();
    return _BrowserPanelTab(
      id: uri.toString(),
      uri: uri,
      title: title.isEmpty ? 'Browser' : title,
    );
  }
}

class _MarkdownArtifactTab {
  const _MarkdownArtifactTab({
    required this.reviewPath,
    required this.absolutePath,
    required this.title,
  });

  factory _MarkdownArtifactTab.fromPath({
    required String reviewPath,
    required String absolutePath,
  }) {
    final title = basenamePath(reviewPath).trim();
    return _MarkdownArtifactTab(
      reviewPath: reviewPath,
      absolutePath: absolutePath,
      title: title.isEmpty ? 'Markdown' : title,
    );
  }

  final String reviewPath;
  final String absolutePath;
  final String title;
}

class PluginRightSidebarTabBinding {
  const PluginRightSidebarTabBinding({
    required this.plugin,
    required this.tab,
    required this.key,
  });

  final PluginSummaryItem plugin;
  final PluginRightSidebarTabItem tab;
  final String key;
}

bool isDedicatedSuperpowerPluginTab(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
) {
  final pluginName = plugin.name.trim().toLowerCase();
  final tabId = tab.id.trim().toLowerCase();
  return pluginName == 'superpower' && tabId == 'superpower';
}

List<PluginRightSidebarTabBinding> pluginRightSidebarTabs(
  List<PluginSummaryItem> plugins,
) {
  final items = <PluginRightSidebarTabBinding>[];
  for (final plugin in plugins) {
    if (!plugin.enabled) {
      continue;
    }
    for (final tab in plugin.ui.rightSidebarTabs) {
      if (isDedicatedSuperpowerPluginTab(plugin, tab)) {
        continue;
      }
      items.add(
        PluginRightSidebarTabBinding(
          plugin: plugin,
          tab: tab,
          key: pluginRightSidebarTabKey(plugin, tab),
        ),
      );
    }
  }
  return items;
}

PluginRightSidebarTabBinding? _selectedPluginTab(
  List<PluginRightSidebarTabBinding> tabs,
  String selectedId,
) {
  if (tabs.isEmpty) {
    return null;
  }
  for (final tab in tabs) {
    if (tab.key == selectedId) {
      return tab;
    }
  }
  return tabs.first;
}

IconData pluginSidebarIcon(String value) {
  switch (value.trim().toLowerCase()) {
    case 'movie':
    case 'video':
      return Icons.movie_outlined;
    case 'mic':
    case 'voice':
      return Icons.mic_none_outlined;
    case 'route':
    case 'workflow':
      return Icons.route_outlined;
    case 'bolt':
      return Icons.bolt_outlined;
    case 'music':
    case 'audio':
      return Icons.graphic_eq;
    case 'image':
      return Icons.image_outlined;
    case 'web':
      return Icons.web_asset_outlined;
    default:
      return Icons.extension_outlined;
  }
}

ReviewPanelMode effectiveReviewPanelMode({
  required ReviewPanelMode mode,
  required bool todosTabOpen,
  required bool reviewTabOpen,
  bool settingsTabOpen = false,
  bool tailscaleTabOpen = false,
  required bool gsdTabAvailable,
  required bool gsdTabOpen,
  bool hasPluginTabs = false,
  required bool hasMarkdownTabs,
  required bool hasBrowserTabs,
  required bool superpowerTabAvailable,
  required bool superpowerTabOpen,
}) {
  return effectiveRightSidebarMode(
    mode: mode,
    fallback: ReviewPanelMode.browser,
    tabs: [
      RightSidebarTabDescriptor(
        id: 'todos',
        mode: ReviewPanelMode.todos,
        label: 'Todos',
        icon: Icons.task_alt,
        open: todosTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'review',
        mode: ReviewPanelMode.review,
        label: 'Review',
        icon: Icons.fact_check_outlined,
        open: reviewTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'settings',
        mode: ReviewPanelMode.settings,
        label: 'Settings',
        icon: Icons.settings_outlined,
        open: settingsTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'tailscale',
        mode: ReviewPanelMode.tailscale,
        label: 'Tailscale',
        icon: Icons.vpn_lock_outlined,
        open: tailscaleTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'gsd',
        mode: ReviewPanelMode.gsd,
        label: 'GSD',
        icon: Icons.route_outlined,
        available: gsdTabAvailable,
        open: gsdTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'superpower',
        mode: ReviewPanelMode.superpower,
        label: 'Superpower',
        icon: Icons.bolt,
        available: superpowerTabAvailable,
        open: superpowerTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'plugin',
        mode: ReviewPanelMode.plugin,
        label: 'Plugin',
        icon: Icons.extension_outlined,
        open: hasPluginTabs,
      ),
      RightSidebarTabDescriptor(
        id: 'markdown',
        mode: ReviewPanelMode.markdown,
        label: 'Markdown',
        icon: Icons.description_outlined,
        open: hasMarkdownTabs,
      ),
      RightSidebarTabDescriptor(
        id: 'browser',
        mode: ReviewPanelMode.browser,
        label: 'Browser',
        icon: Icons.web_asset_outlined,
        open: hasBrowserTabs,
      ),
    ],
  );
}

_BrowserPanelTab? _selectedBrowserTab(
  List<_BrowserPanelTab> tabs,
  String selectedId,
) {
  if (tabs.isEmpty) {
    return null;
  }
  for (final tab in tabs) {
    if (tab.id == selectedId) {
      return tab;
    }
  }
  return tabs.last;
}

_MarkdownArtifactTab? _selectedMarkdownTab(
  List<_MarkdownArtifactTab> tabs,
  String selectedPath,
) {
  if (tabs.isEmpty) {
    return null;
  }
  for (final tab in tabs) {
    if (tab.reviewPath == selectedPath) {
      return tab;
    }
  }
  return tabs.last;
}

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
      color: tcSurface,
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
                  color: scope == value ? tcYellow : tcMuted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    scope.label,
                    style: TextStyle(
                      color: scope == value ? tcText : tcMuted,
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
              color: tcText,
              fontWeight: tcAppFontWeight,
              fontSize: 14,
            ),
          ),
          const SizedBox(width: 2),
          const Icon(Icons.expand_more, size: 16, color: tcMuted),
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
            color: tcText,
            fontWeight: tcAppFontWeight,
            fontSize: 14,
          ),
        ),
        const Spacer(),
        Text(
          '${progress.completed}/${progress.total}',
          style: const TextStyle(
            color: tcGreen,
            fontSize: 12,
            fontWeight: tcAppFontWeight,
          ),
        ),
        const _TerminalSplitDivider(axis: Axis.vertical),
        Text(
          '$percent%',
          style: const TextStyle(color: tcMuted, fontSize: 12),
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
            style: TextStyle(color: tcMuted, height: 1.35),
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
    final progressColor = complete ? tcGreen : tcYellow;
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
                color: complete ? tcGreen : tcMuted,
              ),
              const SizedBox(width: 8),
              const Expanded(
                child: Text(
                  'Current plan',
                  style: TextStyle(
                    color: tcText,
                    fontWeight: tcAppFontWeight,
                    fontSize: 12,
                  ),
                ),
              ),
              Text(
                '${(progress.percent * 100).round()}%',
                style: TextStyle(
                  color: progressColor,
                  fontSize: 12,
                  fontWeight: tcAppFontWeight,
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
                color: tcGreen,
              ),
              _SummaryPill(
                label: 'active',
                value: '${progress.inProgress}',
                color: tcYellow,
              ),
              _SummaryPill(
                label: 'pending',
                value: '${progress.pending}',
                color: tcMuted,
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
    final contentColor = todo.status == TodoStatus.completed ? tcMuted : tcText;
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
                        ? tcAppFontWeight
                        : tcAppFontWeight,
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
                      color: tcMuted,
                      fontSize: 11,
                      height: 1.25,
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

RightSidebarTabDescriptor<T>? _activeRightSidebarTab<T>(
  List<RightSidebarTabDescriptor<T>> tabs,
  T mode,
) {
  for (final tab in tabs) {
    if (tab.visible && tab.selected && tab.mode == mode) {
      return tab;
    }
  }
  for (final tab in tabs) {
    if (tab.visible && tab.mode == mode) {
      return tab;
    }
  }
  return null;
}

String pluginTabUseCase(PluginRightSidebarTabBinding item) {
  final description = item.tab.description.trim();
  if (description.isNotEmpty) {
    return description;
  }
  final actionCount = item.tab.actions.length;
  if (actionCount > 1) {
    return 'Run ${item.plugin.name} ${item.tab.title} features from focused sub-tabs.';
  }
  return 'Run ${item.plugin.name} ${item.tab.title} from the right panel.';
}

String pluginTabGuide(PluginRightSidebarTabBinding item) {
  final actions = item.tab.actions;
  if (actions.isEmpty) {
    return 'Use the action button to check status for this plugin feature.';
  }
  final lines = <String>[
    'Enter optional context in the request field, then choose a feature action.',
    if (actions.length > 1)
      'Multiple actions are separated into sub-tabs so each feature has a focused control.',
  ];
  for (final action in actions) {
    final description = action.description.trim();
    lines
        .add('• ${action.label}${description.isEmpty ? '' : ': $description'}');
  }
  return lines.join('\n');
}

class _PluginSidebarHeader extends StatelessWidget {
  const _PluginSidebarHeader({required this.item});

  final PluginRightSidebarTabBinding item;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(pluginSidebarIcon(item.tab.icon), size: 16, color: tcBlue),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            item.tab.title,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: tcText,
              fontWeight: tcAppFontWeight,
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
            style: const TextStyle(color: tcMuted, fontSize: 12),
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

  final PluginRightSidebarTabBinding item;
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
  var _selectedActionId = '';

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
      _selectedActionId = '';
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
    final selectedAction = actions.firstWhere(
      (action) => action.id == _selectedActionId,
      orElse: () => actions.first,
    );
    return ListView(
      key: ValueKey('plugin-sidebar-body-${widget.item.key}'),
      padding: const EdgeInsets.all(16),
      children: [
        if (tab.description.trim().isNotEmpty) ...[
          Text(
            tab.description,
            style: const TextStyle(color: tcMuted, fontSize: 13, height: 1.35),
          ),
          const SizedBox(height: 14),
        ],
        if (actions.length > 1) ...[
          _PluginActionSubTabs(
            actions: actions,
            selectedActionId: selectedAction.id,
            onSelected: (id) => setState(() => _selectedActionId = id),
          ),
          const SizedBox(height: 14),
        ],
        Text(
          tab.inputLabel,
          style: const TextStyle(color: tcMuted, fontSize: 12),
        ),
        const SizedBox(height: 6),
        TextField(
          key: ValueKey('plugin-sidebar-input-${widget.item.key}'),
          controller: _inputController,
          minLines: 1,
          maxLines: 4,
          style: const TextStyle(color: tcText, fontSize: 13),
          decoration: InputDecoration(
            hintText: tab.inputHint.trim().isEmpty ? null : tab.inputHint,
            border: const UnderlineInputBorder(),
          ),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 14),
        _PluginActionButton(
          action: selectedAction,
          busy: _busyActionId == selectedAction.id,
          disabled: _busyActionId.isNotEmpty,
          onRun: () => unawaited(_run(selectedAction)),
        ),
        if (selectedAction.description.trim().isNotEmpty) ...[
          const SizedBox(height: 8),
          Text(
            selectedAction.description,
            style: const TextStyle(color: tcMuted, fontSize: 12, height: 1.3),
          ),
        ],
        const SizedBox(height: 14),
        Text(
          'Runs through ${widget.item.plugin.name} plugin tool `${tab.tool.isEmpty ? widget.item.plugin.name : tab.tool}`.',
          style: const TextStyle(color: tcMuted, fontSize: 11, height: 1.3),
        ),
      ],
    );
  }
}

class _PluginActionSubTabs extends StatelessWidget {
  const _PluginActionSubTabs({
    required this.actions,
    required this.selectedActionId,
    required this.onSelected,
  });

  final List<PluginRightSidebarActionItem> actions;
  final String selectedActionId;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (var i = 0; i < actions.length; i += 1) ...[
            if (i > 0) const SizedBox(width: 8),
            ChoiceChip(
              key: ValueKey('plugin-action-subtab-${actions[i].id}'),
              selected: actions[i].id == selectedActionId,
              showCheckmark: false,
              onSelected: (_) => onSelected(actions[i].id),
              label: Text(actions[i].label),
              labelStyle: TextStyle(
                color: actions[i].id == selectedActionId ? tcText : tcMuted,
                fontWeight: tcAppFontWeight,
              ),
              selectedColor: const Color(0xff242426),
              backgroundColor: Colors.transparent,
              side: BorderSide.none,
              shape: const StadiumBorder(),
            ),
          ],
        ],
      ),
    );
  }
}

class _PluginActionButton extends StatelessWidget {
  const _PluginActionButton({
    required this.action,
    required this.busy,
    required this.disabled,
    required this.onRun,
  });

  final PluginRightSidebarActionItem action;
  final bool busy;
  final bool disabled;
  final VoidCallback onRun;

  @override
  Widget build(BuildContext context) {
    final icon = busy
        ? const SizedBox(
            width: 16,
            height: 16,
            child: CircularProgressIndicator(strokeWidth: 2),
          )
        : Icon(action.primary ? Icons.play_arrow : Icons.playlist_play);
    if (action.primary) {
      return ElevatedButton.icon(
        onPressed: disabled ? null : onRun,
        icon: icon,
        label: Text(action.label),
      );
    }
    return OutlinedButton.icon(
      onPressed: disabled ? null : onRun,
      icon: icon,
      label: Text(action.label),
    );
  }
}

class _BrowserPanelHeader extends StatelessWidget {
  const _BrowserPanelHeader({
    required this.tab,
    required this.onOpenExternal,
  });

  final _BrowserPanelTab tab;
  final VoidCallback onOpenExternal;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        const Icon(Icons.web_asset_outlined, size: 16, color: tcBlue),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            tab.uri.toString(),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: tcText,
              fontWeight: tcAppFontWeight,
              fontSize: 13,
            ),
          ),
        ),
        IconButton(
          tooltip: 'Open in external browser',
          onPressed: onOpenExternal,
          icon: const Icon(Icons.open_in_browser, size: 18, color: tcMuted),
        ),
      ],
    );
  }
}

class _BrowserPreviewToolbar extends StatelessWidget {
  const _BrowserPreviewToolbar({
    required this.tab,
    required this.addressController,
    required this.addressErrorText,
    required this.addressLoading,
    required this.inspecting,
    required this.busy,
    required this.statusText,
    required this.selectedSourceTrace,
    required this.onAddressChanged,
    required this.onSubmitAddress,
    required this.onToggleInspect,
    required this.onReload,
    required this.onOpenExternal,
  });

  final _BrowserPanelTab tab;
  final TextEditingController addressController;
  final String addressErrorText;
  final bool addressLoading;
  final bool inspecting;
  final bool busy;
  final String statusText;
  final BrowserSourceTraceContext? selectedSourceTrace;
  final ValueChanged<String> onAddressChanged;
  final ValueChanged<String> onSubmitAddress;
  final VoidCallback? onToggleInspect;
  final VoidCallback onReload;
  final VoidCallback onOpenExternal;

  @override
  Widget build(BuildContext context) {
    final addressHasError = addressErrorText.trim().isNotEmpty;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      decoration: const BoxDecoration(
        color: tcSurface,
        border: Border(bottom: BorderSide(color: tcLine)),
      ),
      child: Row(
        children: [
          const Icon(Icons.web_asset_outlined, size: 15, color: tcBlue),
          const SizedBox(width: 8),
          Expanded(
            child: TextField(
              key: const ValueKey('browser-address-field'),
              controller: addressController,
              enabled: true,
              onChanged: onAddressChanged,
              onSubmitted: onSubmitAddress,
              textInputAction: TextInputAction.done,
              keyboardType: TextInputType.url,
              maxLines: 1,
              style: const TextStyle(color: tcText, fontSize: 12),
              decoration: InputDecoration(
                isDense: true,
                prefixIcon: addressLoading
                    ? const Padding(
                        padding: EdgeInsets.all(10),
                        child: SizedBox(
                          width: 12,
                          height: 12,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                      )
                    : const Icon(Icons.link, size: 14, color: tcMuted),
                prefixIconConstraints:
                    const BoxConstraints(minWidth: 30, minHeight: 30),
                hintText: 'Enter URL',
                hintStyle: const TextStyle(color: tcMuted),
                errorText: addressHasError ? addressErrorText : null,
                errorMaxLines: 1,
                filled: true,
                fillColor: tcSidebarBackground,
                contentPadding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: const BorderSide(color: tcLine),
                ),
                enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: const BorderSide(color: tcLine),
                ),
                focusedBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: const BorderSide(color: tcBlue),
                ),
              ),
            ),
          ),
          if (statusText.trim().isNotEmpty) ...[
            const SizedBox(width: 8),
            Flexible(
              child: Text(
                statusText,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: statusText.toLowerCase().contains('failed')
                      ? tcRed
                      : tcMuted,
                  fontSize: 12,
                ),
              ),
            ),
          ],
          if (selectedSourceTrace != null) ...[
            const SizedBox(width: 8),
            Tooltip(
              message: selectedSourceTrace!.statusMessage.isEmpty
                  ? selectedSourceTrace!.method.label
                  : selectedSourceTrace!.statusMessage,
              child: Chip(
                visualDensity: VisualDensity.compact,
                backgroundColor: tcSidebarBackground,
                side: const BorderSide(color: tcLine),
                label: Text(
                  selectedSourceTrace!.confidence ==
                          BrowserSourceTraceConfidence.unavailable
                      ? 'DOM only'
                      : selectedSourceTrace!.confidence.name,
                  style: const TextStyle(color: tcMuted, fontSize: 11),
                ),
              ),
            ),
          ],
          const SizedBox(width: 8),
          TextButton.icon(
            key: const ValueKey('browser-inspect-toggle'),
            onPressed: onToggleInspect,
            icon: Icon(
              inspecting ? Icons.ads_click : Icons.ads_click_outlined,
              size: 14,
            ),
            label: const Text('Inspect'),
          ),
          IconButton(
            tooltip: 'Reload preview',
            onPressed: busy ? null : onReload,
            icon: const Icon(Icons.refresh, size: 18, color: tcMuted),
          ),
          IconButton(
            tooltip: 'Open in external browser',
            onPressed: onOpenExternal,
            icon: const Icon(Icons.open_in_browser, size: 18, color: tcMuted),
          ),
        ],
      ),
    );
  }
}

class _BrowserElementPromptCard extends StatelessWidget {
  const _BrowserElementPromptCard({
    required this.context,
    required this.controller,
    required this.sending,
    required this.errorText,
    required this.onSend,
    required this.onCancel,
  });

  final BrowserElementContext context;
  final TextEditingController controller;
  final bool sending;
  final String errorText;
  final Future<void> Function() onSend;
  final VoidCallback onCancel;

  @override
  Widget build(BuildContext buildContext) {
    final left = context.rect.x.clamp(12.0, 360.0).toDouble();
    final top = (context.rect.y + context.rect.height + 10)
        .clamp(12.0, 420.0)
        .toDouble();
    return Positioned(
      left: left,
      top: top,
      child: Material(
        color: Colors.transparent,
        child: Container(
          width: 320,
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: tcSurface,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: tcYellow.withValues(alpha: 0.75)),
            boxShadow: const [
              BoxShadow(
                color: Color(0x99000000),
                blurRadius: 18,
                offset: Offset(0, 10),
              ),
            ],
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Modify ${context.elementLabel}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: tcText,
                  fontWeight: tcAppFontWeight,
                  fontSize: 13,
                ),
              ),
              const SizedBox(height: 8),
              TextField(
                key: const ValueKey('browser-element-prompt-field'),
                controller: controller,
                enabled: !sending,
                minLines: 2,
                maxLines: 4,
                autofocus: true,
                style: const TextStyle(color: tcText, fontSize: 13),
                decoration: const InputDecoration(
                  hintText: 'Describe the change to make…',
                  hintStyle: TextStyle(color: tcMuted),
                  isDense: true,
                  border: OutlineInputBorder(),
                ),
                onSubmitted: (_) {
                  if (!sending) {
                    unawaited(onSend());
                  }
                },
              ),
              if (errorText.trim().isNotEmpty) ...[
                const SizedBox(height: 6),
                Text(
                  errorText,
                  style: const TextStyle(color: tcRed, fontSize: 12),
                ),
              ],
              const SizedBox(height: 10),
              Row(
                mainAxisAlignment: MainAxisAlignment.end,
                children: [
                  TextButton(
                    onPressed: sending ? null : onCancel,
                    child: const Text('Cancel'),
                  ),
                  const SizedBox(width: 8),
                  FilledButton.icon(
                    onPressed: sending ? null : () => unawaited(onSend()),
                    icon: sending
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.send, size: 14),
                    label: const Text('Send'),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

Future<void> _loadBrowserPreviewUri(
  WebViewController controller,
  Uri uri,
) {
  if (uri.scheme.toLowerCase() == 'file') {
    return controller.loadFile(uri.toFilePath());
  }
  return controller.loadRequest(uri);
}

WebViewController _createBrowserPreviewController() {
  PlatformWebViewControllerCreationParams params =
      const PlatformWebViewControllerCreationParams();
  if (WebViewPlatform.instance is WebKitWebViewPlatform) {
    params = WebKitWebViewControllerCreationParams(
      allowsInlineMediaPlayback: true,
      mediaTypesRequiringUserAction: const <PlaybackMediaTypes>{},
      javaScriptCanOpenWindowsAutomatically: true,
    );
  }
  return WebViewController.fromPlatformCreationParams(params);
}

class _BrowserPanelView extends StatefulWidget {
  const _BrowserPanelView({
    required this.tab,
    required this.onOpenExternalUri,
    required this.onSubmitElementPrompt,
  });

  final _BrowserPanelTab tab;
  final ValueChanged<Uri> onOpenExternalUri;
  final Future<void> Function(
    String prompt,
    BrowserElementContext context,
    BrowserSourceTraceContext sourceTrace,
  ) onSubmitElementPrompt;

  @override
  State<_BrowserPanelView> createState() => _BrowserPanelViewState();
}

class _BrowserPanelViewState extends State<_BrowserPanelView> {
  late final WebViewController _controller;
  late final TextEditingController _addressController;
  late BrowserNavigationState _navigation;
  bool _inspectEnabled = false;
  bool _bridgeBusy = false;
  String _statusText = '';
  BrowserElementContext? _selectedElement;
  final _elementPromptController = TextEditingController();
  BrowserSourceTraceContext? _selectedSourceTrace;
  bool _sendingElementPrompt = false;
  String _elementPromptError = '';

  @override
  void initState() {
    super.initState();
    _navigation = BrowserNavigationState.initial(widget.tab.uri);
    _addressController = TextEditingController(text: _navigation.addressText);
    _controller = _createBrowserPreviewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..addJavaScriptChannel(
        'BrowserElementSelected',
        onMessageReceived: (message) {
          final context = decodeBrowserElementContextPayload(message.message);
          if (!context.hasMinimumSendContext) {
            setState(() {
              _statusText = 'Inspection returned partial data';
            });
            return;
          }
          setState(() {
            _selectedElement = context;
            _selectedSourceTrace = BrowserSourceTraceContext.unavailable(
              'Source tracing is pending.',
            );
            _statusText = 'Tracing selected element…';
          });
          unawaited(_traceSelectedElement(context));
        },
      )
      ..setNavigationDelegate(
        NavigationDelegate(
          onPageStarted: (url) {
            final uri = Uri.tryParse(url);
            if (uri == null || !mounted) {
              return;
            }
            setState(() {
              _navigation = _navigation.startNavigation(uri);
              _syncAddressController(_navigation.addressText);
            });
          },
          onPageFinished: (url) {
            final uri = Uri.tryParse(url);
            if (mounted && uri != null) {
              setState(() {
                _navigation = _navigation.finishNavigation(uri);
                _syncAddressController(_navigation.addressText);
              });
            }
            if (_inspectEnabled) {
              unawaited(_enableInspection());
            }
          },
          onWebResourceError: (error) {
            setState(() {
              _navigation = _navigation.withLoadError('Preview load failed');
              _statusText = 'Preview load failed';
            });
          },
        ),
      );
    unawaited(_navigateBrowserPreview(widget.tab.uri));
  }

  @override
  void dispose() {
    _addressController.dispose();
    _elementPromptController.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant _BrowserPanelView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.tab.uri != widget.tab.uri) {
      _navigation = BrowserNavigationState.initial(widget.tab.uri);
      _syncAddressController(_navigation.addressText);
      unawaited(_navigateBrowserPreview(widget.tab.uri));
    }
  }

  void _syncAddressController(String value) {
    if (_addressController.text == value) {
      return;
    }
    _addressController.value = TextEditingValue(
      text: value,
      selection: TextSelection.collapsed(offset: value.length),
    );
  }

  void _handleAddressChanged(String value) {
    setState(() {
      _navigation = _navigation.withAddressText(value);
    });
  }

  Future<void> _submitAddress(String value) async {
    final result = normalizeBrowserAddressInput(value);
    if (!result.isValid) {
      setState(() {
        _navigation = _navigation.withAddressError(result.error);
      });
      return;
    }
    await _navigateBrowserPreview(result.uri);
  }

  Future<void> _navigateBrowserPreview(Uri uri) async {
    setState(() {
      _navigation = _navigation.startNavigation(uri);
      _statusText = '';
      _selectedElement = null;
      _selectedSourceTrace = null;
      _syncAddressController(_navigation.addressText);
    });
    try {
      await _loadBrowserPreviewUri(_controller, uri);
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _navigation = _navigation.withLoadError('Preview load failed');
        _statusText = 'Preview load failed';
      });
    }
  }

  Future<void> _reloadBrowserPreview() async {
    await _navigateBrowserPreview(_navigation.currentUri);
  }

  Future<void> _toggleInspection() async {
    if (_bridgeBusy) {
      return;
    }
    if (_inspectEnabled) {
      await _disableInspection();
      return;
    }
    await _enableInspection();
  }

  Future<void> _enableInspection() async {
    setState(() {
      _bridgeBusy = true;
      _statusText = 'Enabling inspect…';
    });
    try {
      await _controller.runJavaScript(browserElementInspectionScript);
      if (!mounted) {
        return;
      }
      setState(() {
        _inspectEnabled = true;
        _bridgeBusy = false;
        _statusText = 'Inspect mode on';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _inspectEnabled = false;
        _bridgeBusy = false;
        _statusText = 'Inspect failed; open externally';
      });
    }
  }

  Future<void> _disableInspection() async {
    setState(() {
      _bridgeBusy = true;
      _selectedElement = null;
      _selectedSourceTrace = null;
    });
    try {
      await _controller.runJavaScript(
        'window.__tasteCodeInspectorSetEnabled && window.__tasteCodeInspectorSetEnabled(false);',
      );
    } catch (_) {}
    if (!mounted) {
      return;
    }
    setState(() {
      _inspectEnabled = false;
      _bridgeBusy = false;
      _statusText = '';
    });
  }

  void _cancelElementPrompt() {
    setState(() {
      _selectedElement = null;
      _selectedSourceTrace = null;
      _elementPromptController.clear();
      _elementPromptError = '';
    });
  }

  Future<void> _traceSelectedElement(BrowserElementContext context) async {
    final trace = await traceBrowserElementSource(context);
    if (!mounted || _selectedElement != context) {
      return;
    }
    setState(() {
      _selectedSourceTrace = trace;
      _statusText = trace.status == 'unavailable'
          ? 'DOM context selected'
          : 'Source context selected';
    });
  }

  Future<void> _sendElementPrompt() async {
    final context = _selectedElement;
    final prompt = _elementPromptController.text.trim();
    if (context == null || prompt.isEmpty || !context.hasMinimumSendContext) {
      setState(() {
        _elementPromptError = 'Select an element and enter a request.';
      });
      return;
    }
    setState(() {
      _sendingElementPrompt = true;
      _elementPromptError = '';
    });
    try {
      final trace = _selectedSourceTrace ??
          BrowserSourceTraceContext.unavailable(
            'Source tracing was unavailable.',
          );
      await widget.onSubmitElementPrompt(prompt, context, trace);
      if (!mounted) {
        return;
      }
      setState(() {
        _sendingElementPrompt = false;
        _selectedElement = null;
        _selectedSourceTrace = null;
        _elementPromptController.clear();
        _statusText = 'Sent to chat';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _sendingElementPrompt = false;
        _elementPromptError = 'Send failed: $error';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        _BrowserPreviewToolbar(
          tab: widget.tab,
          addressController: _addressController,
          addressErrorText: _navigation.errorText,
          addressLoading: _navigation.loading,
          inspecting: _inspectEnabled,
          busy: _bridgeBusy,
          statusText: _statusText,
          selectedSourceTrace: _selectedSourceTrace,
          onAddressChanged: _handleAddressChanged,
          onSubmitAddress: (value) => unawaited(_submitAddress(value)),
          onToggleInspect: _toggleInspection,
          onReload: () => unawaited(_reloadBrowserPreview()),
          onOpenExternal: () =>
              widget.onOpenExternalUri(_navigation.currentUri),
        ),
        Expanded(
          child: Stack(
            children: [
              Positioned.fill(child: WebViewWidget(controller: _controller)),
              if (_selectedElement != null)
                _BrowserElementPromptCard(
                  context: _selectedElement!,
                  controller: _elementPromptController,
                  sending: _sendingElementPrompt,
                  errorText: _elementPromptError,
                  onSend: _sendElementPrompt,
                  onCancel: _cancelElementPrompt,
                ),
            ],
          ),
        ),
      ],
    );
  }
}

class _MarkdownArtifactHeader extends StatelessWidget {
  const _MarkdownArtifactHeader({required this.tab});

  final _MarkdownArtifactTab tab;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        const Icon(Icons.description_outlined, size: 16, color: tcBlue),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            tab.reviewPath,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: tcText,
              fontWeight: tcAppFontWeight,
              fontSize: 13,
            ),
          ),
        ),
      ],
    );
  }
}

class _EmptyRightPanelTabsView extends StatelessWidget {
  const _EmptyRightPanelTabsView();

  @override
  Widget build(BuildContext context) {
    return const Center(
      child: Padding(
        padding: EdgeInsets.all(24),
        child: Text(
          'No tabs open. Use + to reopen Todo or Review.',
          textAlign: TextAlign.center,
          style: TextStyle(color: tcMuted, height: 1.35),
        ),
      ),
    );
  }
}

class _MarkdownArtifactView extends StatefulWidget {
  const _MarkdownArtifactView({
    required this.tab,
    required this.onRead,
  });

  final _MarkdownArtifactTab tab;
  final Future<String> Function(_MarkdownArtifactTab tab) onRead;

  @override
  State<_MarkdownArtifactView> createState() => _MarkdownArtifactViewState();
}

class _MarkdownArtifactViewState extends State<_MarkdownArtifactView> {
  late Future<String> _content;

  @override
  void initState() {
    super.initState();
    _content = _readMarkdownFile();
  }

  @override
  void didUpdateWidget(covariant _MarkdownArtifactView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.tab.absolutePath != widget.tab.absolutePath) {
      _content = _readMarkdownFile();
    }
  }

  Future<String> _readMarkdownFile() async {
    return widget.onRead(widget.tab);
  }

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<String>(
      future: _content,
      builder: (context, snapshot) {
        if (snapshot.connectionState != ConnectionState.done) {
          return const Center(
            child: SizedBox(
              width: 22,
              height: 22,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          );
        }
        if (snapshot.hasError) {
          return Center(
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Text(
                'Could not read ${widget.tab.reviewPath}: ${snapshot.error}',
                textAlign: TextAlign.center,
                style: const TextStyle(color: tcRed, height: 1.35),
              ),
            ),
          );
        }
        final data = snapshot.data ?? '';
        if (data.trim().isEmpty) {
          return Center(
            child: Text(
              '${widget.tab.reviewPath} is empty.',
              style: const TextStyle(color: tcMuted),
            ),
          );
        }
        return _MarkdownArtifactDocument(data: data);
      },
    );
  }
}

class _MarkdownArtifactDocument extends StatefulWidget {
  const _MarkdownArtifactDocument({required this.data});

  final String data;

  @override
  State<_MarkdownArtifactDocument> createState() =>
      _MarkdownArtifactDocumentState();
}

class _MarkdownArtifactDocumentState extends State<_MarkdownArtifactDocument> {
  final _scrollController = ScrollController();

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final blocks = _splitMarkdownArtifactBlocks(widget.data);
    final styleSheet = _assistantMarkdownStyleSheet(
      context,
      const TextStyle(
        color: tcText,
        height: 1.5,
        fontSize: 13,
      ),
    );
    return Scrollbar(
      controller: _scrollController,
      child: ListView(
        controller: _scrollController,
        primary: false,
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 28),
        children: [
          for (final block in blocks)
            if (block.isMermaid)
              _MermaidDiagramCard(source: block.content)
            else if (block.content.trim().isNotEmpty)
              MarkdownBody(
                data: block.content,
                selectable: true,
                softLineBreak: true,
                fitContent: false,
                styleSheet: styleSheet,
                syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(),
                onTapLink: (_, href, __) => _copyMarkdownHref(href),
              ),
        ],
      ),
    );
  }
}

class _MarkdownArtifactBlock {
  const _MarkdownArtifactBlock({
    required this.content,
    required this.isMermaid,
  });

  final String content;
  final bool isMermaid;
}

List<_MarkdownArtifactBlock> _splitMarkdownArtifactBlocks(String data) {
  final blocks = <_MarkdownArtifactBlock>[];
  final buffer = StringBuffer();
  final mermaid = StringBuffer();
  var inFence = false;
  var mermaidFence = false;

  void flushMarkdown() {
    final text = buffer.toString();
    if (text.trim().isNotEmpty) {
      blocks.add(_MarkdownArtifactBlock(content: text, isMermaid: false));
    }
    buffer.clear();
  }

  void flushMermaid() {
    final text = mermaid.toString().trim();
    if (text.isNotEmpty) {
      blocks.add(_MarkdownArtifactBlock(content: text, isMermaid: true));
    }
    mermaid.clear();
  }

  for (final line in data.split('\n')) {
    final trimmed = line.trimRight();
    final fenceStart =
        RegExp(r'^```\s*([A-Za-z0-9_-]+)?\s*$').firstMatch(trimmed);
    if (!inFence && fenceStart != null) {
      inFence = true;
      mermaidFence = (fenceStart.group(1) ?? '').toLowerCase() == 'mermaid';
      if (mermaidFence) {
        flushMarkdown();
      } else {
        buffer.writeln(line);
      }
      continue;
    }
    if (inFence && trimmed == '```') {
      if (mermaidFence) {
        flushMermaid();
      } else {
        buffer.writeln(line);
      }
      inFence = false;
      mermaidFence = false;
      continue;
    }
    if (inFence && mermaidFence) {
      mermaid.writeln(line);
    } else {
      buffer.writeln(line);
    }
  }
  if (mermaidFence) {
    flushMermaid();
  }
  flushMarkdown();
  return blocks;
}

class _MermaidDiagramCard extends StatelessWidget {
  const _MermaidDiagramCard({required this.source});

  final String source;

  @override
  Widget build(BuildContext context) {
    final diagram = _parseMermaidDiagram(source);
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: const Color(0xff11151d),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0x553b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Icon(Icons.account_tree_outlined, size: 16, color: tcBlue),
              const SizedBox(width: 8),
              Text(
                diagram.title,
                style: const TextStyle(
                  color: tcYellow,
                  fontSize: 12,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          _MermaidDiagramView(diagram: diagram),
          const SizedBox(height: 10),
          Theme(
            data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
            child: ExpansionTile(
              tilePadding: EdgeInsets.zero,
              childrenPadding: EdgeInsets.zero,
              iconColor: tcMuted,
              collapsedIconColor: tcMuted,
              title: const Text(
                'Source',
                style: TextStyle(color: tcMuted, fontSize: 12),
              ),
              children: [
                Align(
                  alignment: Alignment.centerLeft,
                  child: SelectableText(
                    source,
                    style: const TextStyle(
                      color: Color(0xfff7f2d4),
                      fontFamily: 'Menlo',
                      fontSize: 11.5,
                      height: 1.35,
                    ),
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

class _MermaidDiagram {
  const _MermaidDiagram({
    required this.title,
    required this.nodes,
    required this.edges,
    this.sequence = false,
  });

  final String title;
  final List<_MermaidNode> nodes;
  final List<_MermaidEdge> edges;
  final bool sequence;
}

class _MermaidNode {
  const _MermaidNode(this.id, this.label);

  final String id;
  final String label;
}

class _MermaidEdge {
  const _MermaidEdge(this.from, this.to, this.label);

  final String from;
  final String to;
  final String label;
}

_MermaidDiagram _parseMermaidDiagram(String source) {
  final lines = source.split('\n').map((line) => line.trim()).where((line) {
    return line.isNotEmpty && !line.startsWith('subgraph ') && line != 'end';
  }).toList();
  if (lines.isNotEmpty && lines.first.startsWith('sequenceDiagram')) {
    return _parseMermaidSequence(lines.skip(1));
  }
  return _parseMermaidFlowchart(lines);
}

_MermaidDiagram _parseMermaidSequence(Iterable<String> lines) {
  final labels = <String, String>{};
  final edges = <_MermaidEdge>[];
  for (final line in lines) {
    final participant =
        RegExp(r'^participant\s+(\S+)\s+as\s+(.+)$').firstMatch(line);
    if (participant != null) {
      labels[participant.group(1)!] = _cleanMermaidLabel(participant.group(2)!);
      continue;
    }
    final edge = RegExp(r'^(\S+)\s*[-.]+>>\s*(\S+):\s*(.+)$').firstMatch(line);
    if (edge != null) {
      final from = edge.group(1)!;
      final to = edge.group(2)!;
      labels.putIfAbsent(from, () => from);
      labels.putIfAbsent(to, () => to);
      edges.add(_MermaidEdge(from, to, _cleanMermaidLabel(edge.group(3)!)));
    }
  }
  return _MermaidDiagram(
    title: 'Sequence diagram',
    sequence: true,
    nodes: [
      for (final entry in labels.entries) _MermaidNode(entry.key, entry.value),
    ],
    edges: edges,
  );
}

_MermaidDiagram _parseMermaidFlowchart(List<String> lines) {
  final labels = <String, String>{};
  final edges = <_MermaidEdge>[];
  for (final line in lines
      .skip(lines.isNotEmpty && lines.first.startsWith('flowchart') ? 1 : 0)) {
    final edge =
        RegExp(r'^(.+?)\s*--(?:>|\s*\|(.+?)\|\s*)\s*(.+)$').firstMatch(line);
    if (edge == null) {
      _collectMermaidNode(line, labels);
      continue;
    }
    final fromExpr = edge.group(1)!.trim();
    final toExpr = edge.group(3)!.trim();
    final from = _collectMermaidNode(fromExpr, labels);
    final to = _collectMermaidNode(toExpr, labels);
    if (from.isNotEmpty && to.isNotEmpty) {
      edges
          .add(_MermaidEdge(from, to, _cleanMermaidLabel(edge.group(2) ?? '')));
    }
  }
  return _MermaidDiagram(
    title: 'Flowchart diagram',
    nodes: [
      for (final entry in labels.entries) _MermaidNode(entry.key, entry.value),
    ],
    edges: edges,
  );
}

String _collectMermaidNode(String expression, Map<String, String> labels) {
  final text = expression.trim();
  if (text.isEmpty) {
    return '';
  }
  final match = RegExp(r'^(\w+)\s*(?:\[(.+)\])?$').firstMatch(text);
  if (match == null) {
    final id = text.split(RegExp(r'\s+')).first;
    labels.putIfAbsent(id, () => id);
    return id;
  }
  final id = match.group(1)!;
  final label = match.group(2);
  labels.putIfAbsent(id, () => _cleanMermaidLabel(label ?? id));
  return id;
}

String _cleanMermaidLabel(String value) {
  return value
      .trim()
      .replaceAll(RegExp(r'^"|"$'), '')
      .replaceAll('\\n', ' ')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
}

class _MermaidDiagramView extends StatelessWidget {
  const _MermaidDiagramView({required this.diagram});

  final _MermaidDiagram diagram;

  @override
  Widget build(BuildContext context) {
    if (diagram.nodes.isEmpty) {
      return const Text('Diagram has no parsed nodes.',
          style: TextStyle(color: tcMuted));
    }
    if (diagram.sequence) {
      return _SequenceDiagramView(diagram: diagram);
    }
    return _FlowchartDiagramView(diagram: diagram);
  }
}

class _FlowchartDiagramView extends StatelessWidget {
  const _FlowchartDiagramView({required this.diagram});

  final _MermaidDiagram diagram;

  @override
  Widget build(BuildContext context) {
    final outgoing = <String, List<_MermaidEdge>>{};
    for (final edge in diagram.edges) {
      outgoing.putIfAbsent(edge.from, () => <_MermaidEdge>[]).add(edge);
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final node in diagram.nodes) _MermaidNodeChip(node: node),
          ],
        ),
        const SizedBox(height: 12),
        for (final edge in diagram.edges)
          _MermaidEdgeRow(
            from: _nodeLabel(diagram, edge.from),
            to: _nodeLabel(diagram, edge.to),
            label: edge.label,
          ),
      ],
    );
  }
}

class _SequenceDiagramView extends StatelessWidget {
  const _SequenceDiagramView({required this.diagram});

  final _MermaidDiagram diagram;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final node in diagram.nodes) _MermaidNodeChip(node: node),
          ],
        ),
        const SizedBox(height: 12),
        for (final edge in diagram.edges)
          _MermaidEdgeRow(
            from: _nodeLabel(diagram, edge.from),
            to: _nodeLabel(diagram, edge.to),
            label: edge.label,
            sequence: true,
          ),
      ],
    );
  }
}

class _MermaidNodeChip extends StatelessWidget {
  const _MermaidNodeChip({required this.node});

  final _MermaidNode node;

  @override
  Widget build(BuildContext context) {
    return Container(
      constraints: const BoxConstraints(maxWidth: 210),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0x187dd3fc),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x557dd3fc)),
      ),
      child: Text(
        node.label,
        style: const TextStyle(color: tcText, fontSize: 12, height: 1.25),
      ),
    );
  }
}

class _MermaidEdgeRow extends StatelessWidget {
  const _MermaidEdgeRow({
    required this.from,
    required this.to,
    required this.label,
    this.sequence = false,
  });

  final String from;
  final String to;
  final String label;
  final bool sequence;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 7),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
              child: Text(from,
                  style: const TextStyle(color: tcText, fontSize: 12))),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8),
            child: Icon(
              sequence
                  ? Icons.keyboard_double_arrow_right
                  : Icons.arrow_forward,
              color: tcYellow,
              size: 16,
            ),
          ),
          Expanded(
              child: Text(to,
                  style: const TextStyle(color: tcText, fontSize: 12))),
          if (label.isNotEmpty) ...[
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                label,
                style: const TextStyle(
                    color: tcMuted, fontSize: 11.5, height: 1.25),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

String _nodeLabel(_MermaidDiagram diagram, String id) {
  for (final node in diagram.nodes) {
    if (node.id == id) {
      return node.label;
    }
  }
  return id;
}

class _ReviewDiffView extends StatelessWidget {
  const _ReviewDiffView({
    required this.scope,
    required this.summary,
    required this.diff,
    required this.selectedArtifactPath,
    required this.onRefresh,
  });

  final ReviewDiffScope scope;
  final TurnToolSummary? summary;
  final RuntimeDiff? diff;
  final String selectedArtifactPath;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    if (scope == ReviewDiffScope.defaultBranch) {
      final workspaceDiff = diff;
      if (workspaceDiff == null) {
        return Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Text(
                  'Default branch diff is not loaded yet.',
                  textAlign: TextAlign.center,
                  style: TextStyle(color: tcMuted, height: 1.35),
                ),
                const SizedBox(height: 12),
                OutlinedButton.icon(
                  onPressed: onRefresh,
                  icon: const Icon(Icons.refresh, size: 16),
                  label: const Text('Refresh diff'),
                ),
              ],
            ),
          ),
        );
      }
      return _DiffCodeReviewView(
        diff: workspaceDiff,
        fallbackFiles: const [],
        emptyLabel: 'No changes compared with the default branch.',
        showFullFileNotice: false,
        selectedArtifactPath: selectedArtifactPath,
        onRefresh: onRefresh,
      );
    }

    final current = summary;
    final turnDiffText = current?.rawDiff.trim() ?? '';
    final currentDiff = turnDiffText.isNotEmpty
        ? RuntimeDiff(
            diff: turnDiffText,
            hasChanges: true,
            truncated: false,
            error: '',
          )
        : null;
    final diffFiles = parseReviewDiffFiles(currentDiff?.diff ?? '');
    if (currentDiff != null && diffFiles.isNotEmpty) {
      return _DiffCodeReviewView(
        diff: currentDiff,
        fallbackFiles: current?.changedFiles ?? const [],
        emptyLabel: 'No file changes in the latest turn.',
        showFullFileNotice: false,
        selectedArtifactPath: selectedArtifactPath,
        onRefresh: onRefresh,
      );
    }
    if (current == null) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No assistant turn yet.',
            textAlign: TextAlign.center,
            style: TextStyle(color: tcMuted, height: 1.35),
          ),
        ),
      );
    }
    if (!current.hasChanges) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No file changes in the latest turn.',
            textAlign: TextAlign.center,
            style: TextStyle(color: tcMuted, height: 1.35),
          ),
        ),
      );
    }
    final displayedFiles = current.changedFiles.isNotEmpty
        ? current.changedFiles
        : [
            DiffFileSummary(
              path: 'Latest turn changes',
              added: current.totalAdded,
              removed: current.totalRemoved,
            ),
          ];
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        if (selectedArtifactPath.trim().isNotEmpty)
          _SelectedArtifactNotice(path: selectedArtifactPath),
        for (final file in orderDiffSummariesBySelection(
          displayedFiles,
          selectedArtifactPath,
        ))
          _DiffFileCard(
            file: file,
            selected: artifactPathMatchesDiff(selectedArtifactPath, file.path),
          ),
      ],
    );
  }
}

class _DiffCodeReviewView extends StatefulWidget {
  const _DiffCodeReviewView({
    required this.diff,
    required this.fallbackFiles,
    required this.emptyLabel,
    required this.showFullFileNotice,
    required this.selectedArtifactPath,
    required this.onRefresh,
  });

  final RuntimeDiff diff;
  final List<DiffFileSummary> fallbackFiles;
  final String emptyLabel;
  final bool showFullFileNotice;
  final String selectedArtifactPath;
  final Future<void> Function() onRefresh;

  @override
  State<_DiffCodeReviewView> createState() => _DiffCodeReviewViewState();
}

class _DiffCodeReviewViewState extends State<_DiffCodeReviewView> {
  final _scrollController = ScrollController();

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final files = parseReviewDiffFiles(widget.diff.diff);
    final fallbackFiles = widget.fallbackFiles;
    final selectedArtifactPath = widget.selectedArtifactPath;
    final orderedFiles = orderReviewDiffFilesBySelection(
      files,
      selectedArtifactPath,
    );
    final orderedFallbackFiles = orderDiffSummariesBySelection(
      fallbackFiles,
      selectedArtifactPath,
    );
    final selectedHasMatch = selectedArtifactPath.trim().isNotEmpty &&
        (files.any((file) =>
                artifactPathMatchesDiff(selectedArtifactPath, file.path)) ||
            fallbackFiles.any((file) =>
                artifactPathMatchesDiff(selectedArtifactPath, file.path)));
    final baselineWarning = widget.diff.warning.trim();
    final baselineLabel = _reviewDiffBaselineLabel(widget.diff);
    if (files.isEmpty && fallbackFiles.isEmpty) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(12, 14, 12, 24),
        children: [
          if (baselineWarning.isNotEmpty)
            _ReviewDiffNotice(
              message: baselineWarning,
              color: tcYellow,
              icon: Icons.warning_amber_outlined,
            ),
          if (baselineLabel.isNotEmpty)
            _ReviewDiffBaselineNotice(message: baselineLabel),
          Center(
            child: Padding(
              padding: const EdgeInsets.only(top: 24),
              child: Text(widget.emptyLabel,
                  style: const TextStyle(color: tcMuted)),
            ),
          ),
        ],
      );
    }
    return Scrollbar(
      controller: _scrollController,
      child: ListView(
        controller: _scrollController,
        primary: false,
        padding: const EdgeInsets.fromLTRB(12, 14, 12, 24),
        children: [
          if (baselineWarning.isNotEmpty)
            _ReviewDiffNotice(
              message: baselineWarning,
              color: tcYellow,
              icon: Icons.warning_amber_outlined,
            ),
          if (baselineLabel.isNotEmpty)
            _ReviewDiffBaselineNotice(message: baselineLabel),
          if (selectedArtifactPath.trim().isNotEmpty)
            _SelectedArtifactNotice(
              path: selectedArtifactPath,
              matched: selectedHasMatch,
            ),
          if (widget.diff.truncated || widget.diff.error.trim().isNotEmpty)
            Container(
              margin: const EdgeInsets.only(bottom: 14),
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: const Color(0x22ff6b8a),
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: const Color(0x55ff6b8a)),
              ),
              child: Text(
                widget.diff.error.trim().isNotEmpty
                    ? widget.diff.error
                    : 'Diff output was truncated.',
                style: const TextStyle(color: tcRed, fontSize: 12),
              ),
            ),
          if (orderedFiles.isNotEmpty)
            for (final file in orderedFiles)
              _DiffCodeFileView(
                file: file,
                showFullFileNotice: widget.showFullFileNotice,
                selected:
                    artifactPathMatchesDiff(selectedArtifactPath, file.path),
                onRefresh: widget.onRefresh,
              )
          else
            for (final file in orderedFallbackFiles)
              _DiffFileCard(
                file: file,
                selected: artifactPathMatchesDiff(
                  selectedArtifactPath,
                  file.path,
                ),
              ),
        ],
      ),
    );
  }
}

String _reviewDiffBaselineLabel(RuntimeDiff diff) {
  final defaultBranch = diff.defaultBranch.trim();
  final baseRef = diff.baseRef.trim();
  final headRef = diff.headRef.trim();
  if (defaultBranch.isEmpty && baseRef.isEmpty && headRef.isEmpty) {
    return '';
  }
  final parts = <String>[];
  if (defaultBranch.isNotEmpty) {
    parts.add('default $defaultBranch');
  }
  if (baseRef.isNotEmpty) {
    parts.add('base ${_shortGitRef(baseRef)}');
  }
  if (headRef.isNotEmpty) {
    parts.add('head ${_shortGitRef(headRef)}');
  }
  return 'Review baseline: ${parts.join(' · ')}';
}

String _shortGitRef(String value) {
  final trimmed = value.trim();
  if (trimmed.length > 12 && RegExp(r'^[0-9a-fA-F]+$').hasMatch(trimmed)) {
    return trimmed.substring(0, 12);
  }
  return trimmed;
}

class _ReviewDiffBaselineNotice extends StatelessWidget {
  const _ReviewDiffBaselineNotice({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Icon(
            Icons.account_tree_outlined,
            size: 13,
            color: tcMuted,
          ),
          const SizedBox(width: 6),
          Expanded(
            child: Text(
              message,
              style: const TextStyle(
                color: tcMuted,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
                height: 1.25,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ReviewDiffNotice extends StatelessWidget {
  const _ReviewDiffNotice({
    required this.message,
    required this.color,
    required this.icon,
  });

  final String message;
  final Color color;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.10),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: color.withValues(alpha: 0.28)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: 15, color: color),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              message,
              style: TextStyle(
                color: color,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
                height: 1.3,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _SelectedArtifactNotice extends StatelessWidget {
  const _SelectedArtifactNotice({
    required this.path,
    this.matched = true,
  });

  final String path;
  final bool matched;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0x123b82f6),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x383b82f6)),
      ),
      child: Row(
        children: [
          Icon(
            matched ? Icons.visibility_outlined : Icons.info_outline,
            size: 15,
            color: matched ? tcBlue : tcMuted,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              matched ? 'Reviewing $path' : 'No diff found for $path',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: matched ? tcBlue : tcMuted,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _DiffCodeFileView extends StatefulWidget {
  const _DiffCodeFileView({
    required this.file,
    required this.showFullFileNotice,
    required this.selected,
    required this.onRefresh,
  });

  final ReviewDiffFile file;
  final bool showFullFileNotice;
  final bool selected;
  final Future<void> Function() onRefresh;

  @override
  State<_DiffCodeFileView> createState() => _DiffCodeFileViewState();
}

class _DiffCodeFileViewState extends State<_DiffCodeFileView> {
  var _expanded = true;

  @override
  Widget build(BuildContext context) {
    final file = widget.file;
    return Padding(
      padding: const EdgeInsets.only(bottom: 22),
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: widget.selected ? const Color(0x0f3b82f6) : Colors.transparent,
          borderRadius: BorderRadius.circular(9),
          border: Border.all(
            color:
                widget.selected ? const Color(0x663b82f6) : Colors.transparent,
          ),
        ),
        child: Padding(
          padding: EdgeInsets.all(widget.selected ? 8 : 0),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              InkWell(
                borderRadius: BorderRadius.circular(8),
                onTap: () => setState(() => _expanded = !_expanded),
                child: Padding(
                  padding:
                      const EdgeInsets.symmetric(vertical: 5, horizontal: 2),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          file.path,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: widget.selected ? tcBlue : tcText,
                            fontSize: 13,
                            fontWeight: tcAppFontWeight,
                          ),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Text(
                        '+${file.added}',
                        style: const TextStyle(
                          color: Color(0xff35df8c),
                          fontSize: 13,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        '-${file.removed}',
                        style: const TextStyle(
                          color: Color(0xffff4f61),
                          fontSize: 13,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                      const SizedBox(width: 12),
                      Icon(
                        _expanded
                            ? Icons.keyboard_arrow_up
                            : Icons.keyboard_arrow_down,
                        color: tcMuted,
                        size: 18,
                      ),
                    ],
                  ),
                ),
              ),
              if (_expanded) ...[
                if (widget.showFullFileNotice) ...[
                  const SizedBox(height: 10),
                  _DiffFullFileNotice(onRefresh: widget.onRefresh),
                ],
                const SizedBox(height: 9),
                _DiffCodeBlock(lines: file.lines),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _DiffFullFileNotice extends StatelessWidget {
  const _DiffFullFileNotice({required this.onRefresh});

  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        const Expanded(
          child: Text(
            'Full file content failed to load',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: tcMuted,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ),
        const SizedBox(width: 10),
        InkWell(
          borderRadius: BorderRadius.circular(18),
          onTap: onRefresh,
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
            decoration: BoxDecoration(
              color: const Color(0xff242426),
              borderRadius: BorderRadius.circular(18),
              border: Border.all(color: const Color(0xff3a3a3d)),
            ),
            child: const Text(
              'Retry',
              style: TextStyle(
                color: tcText,
                fontSize: 13,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class _DiffCodeBlock extends StatelessWidget {
  const _DiffCodeBlock({required this.lines});

  final List<ReviewDiffLine> lines;

  @override
  Widget build(BuildContext context) {
    final preferredWidth = _diffCodePreferredWidth(lines);
    final gutterWidth = _diffLineNumberGutterWidth(lines);
    return LayoutBuilder(
      builder: (context, constraints) {
        final width = constraints.maxWidth > preferredWidth
            ? constraints.maxWidth
            : preferredWidth;
        return SizedBox(
          width: double.infinity,
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: const Color(0xff141414),
              borderRadius: BorderRadius.circular(7),
            ),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(7),
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: SizedBox(
                  width: width,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      for (final line in lines)
                        _DiffCodeLineView(
                          line: line,
                          gutterWidth: gutterWidth,
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        );
      },
    );
  }
}

class _DiffCodeLineView extends StatelessWidget {
  const _DiffCodeLineView({
    required this.line,
    required this.gutterWidth,
  });

  final ReviewDiffLine line;
  final double gutterWidth;

  @override
  Widget build(BuildContext context) {
    if (line.kind == ReviewDiffLineKind.collapsed) {
      return Container(
        margin: const EdgeInsets.symmetric(vertical: 6),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
        decoration: BoxDecoration(
          color: const Color(0xff1d2025),
          borderRadius: BorderRadius.circular(6),
        ),
        child: Text(
          line.text,
          style: const TextStyle(
            color: tcMuted,
            fontSize: 12,
            fontWeight: tcAppFontWeight,
          ),
        ),
      );
    }

    final added = line.kind == ReviewDiffLineKind.added;
    final removed = line.kind == ReviewDiffLineKind.removed;
    final number = added
        ? line.newNumber
        : removed
            ? line.oldNumber
            : line.newNumber ?? line.oldNumber;
    final foreground = added
        ? const Color(0xff39e58b)
        : removed
            ? const Color(0xffff4f61)
            : tcMuted;
    final rowColor = added
        ? const Color(0x3018a058)
        : removed
            ? const Color(0x30ef4444)
            : Colors.transparent;
    final gutterColor = added
        ? const Color(0x3318a058)
        : removed
            ? const Color(0x33ef4444)
            : const Color(0xff141414);
    final stripeColor = added
        ? const Color(0xff35df8c)
        : removed
            ? const Color(0xffff4f61)
            : Colors.transparent;

    return Container(
      constraints: const BoxConstraints(minHeight: 24),
      decoration: BoxDecoration(
        color: rowColor,
        border: Border(left: BorderSide(color: stripeColor, width: 3)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: gutterWidth,
            padding: const EdgeInsets.only(top: 4, right: 7, bottom: 4),
            color: gutterColor,
            alignment: Alignment.topRight,
            child: Text(
              number == null ? '' : '$number',
              style: TextStyle(
                color: foreground,
                fontFamily: 'Menlo',
                fontSize: tcReviewDiffFontSize,
                height: tcReviewDiffLineHeight,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          Expanded(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(8, 4, 10, 4),
              child: RichText(
                softWrap: false,
                overflow: TextOverflow.visible,
                text: TextSpan(
                  style: const TextStyle(
                    color: Color(0xfff2f4f8),
                    fontFamily: 'Menlo',
                    fontSize: tcReviewDiffFontSize,
                    height: tcReviewDiffLineHeight,
                    fontWeight: tcAppFontWeight,
                  ),
                  children: _diffCodeSpans(line.text),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _DiffFileCard extends StatelessWidget {
  const _DiffFileCard({
    required this.file,
    this.selected = false,
  });

  final DiffFileSummary file;
  final bool selected;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 8),
      decoration: BoxDecoration(
        color: selected ? const Color(0x0f3b82f6) : Colors.transparent,
        borderRadius: BorderRadius.circular(8),
        border: selected
            ? Border.all(color: const Color(0x663b82f6))
            : Border.all(color: Colors.transparent),
      ),
      child: Row(
        children: [
          Icon(
            file.added == 0 && file.removed > 0
                ? Icons.remove_circle_outline
                : Icons.description_outlined,
            size: 16,
            color: tcMuted,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              file.path,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: selected ? tcBlue : tcText,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Text(
            '+${file.added}',
            style: const TextStyle(color: tcGreen, fontWeight: tcAppFontWeight),
          ),
          const SizedBox(width: 6),
          Text(
            '-${file.removed}',
            style: const TextStyle(color: tcRed, fontWeight: tcAppFontWeight),
          ),
        ],
      ),
    );
  }
}

class _DiffTotals {
  const _DiffTotals({
    required this.files,
    required this.added,
    required this.removed,
  });

  final int files;
  final int added;
  final int removed;
}

enum ReviewDiffLineKind { context, added, removed, meta, collapsed }

class ReviewDiffLine {
  const ReviewDiffLine({
    required this.kind,
    required this.text,
    this.oldNumber,
    this.newNumber,
  });

  final ReviewDiffLineKind kind;
  final String text;
  final int? oldNumber;
  final int? newNumber;
}

class ReviewDiffFile {
  const ReviewDiffFile({
    required this.path,
    required this.added,
    required this.removed,
    required this.lines,
  });

  final String path;
  final int added;
  final int removed;
  final List<ReviewDiffLine> lines;
}

List<ReviewDiffFile> orderReviewDiffFilesBySelection(
  List<ReviewDiffFile> files,
  String selectedPath,
) {
  if (selectedPath.trim().isEmpty) {
    return files;
  }
  return [
    for (final file in files)
      if (artifactPathMatchesDiff(selectedPath, file.path)) file,
    for (final file in files)
      if (!artifactPathMatchesDiff(selectedPath, file.path)) file,
  ];
}

List<DiffFileSummary> orderDiffSummariesBySelection(
  List<DiffFileSummary> files,
  String selectedPath,
) {
  if (selectedPath.trim().isEmpty) {
    return files;
  }
  return [
    for (final file in files)
      if (artifactPathMatchesDiff(selectedPath, file.path)) file,
    for (final file in files)
      if (!artifactPathMatchesDiff(selectedPath, file.path)) file,
  ];
}

List<ReviewDiffFile> parseReviewDiffFiles(String rawDiff) {
  final files = <ReviewDiffFile>[];
  String? currentPath;
  var added = 0;
  var removed = 0;
  var rows = <ReviewDiffLine>[];
  int? oldLine;
  int? newLine;
  int? lastNewLine;

  void flush() {
    final path = currentPath?.trim();
    if (path == null || path.isEmpty) {
      return;
    }
    files.add(ReviewDiffFile(
      path: path,
      added: added,
      removed: removed,
      lines: List<ReviewDiffLine>.unmodifiable(rows),
    ));
    currentPath = null;
    added = 0;
    removed = 0;
    rows = <ReviewDiffLine>[];
    oldLine = null;
    newLine = null;
    lastNewLine = null;
  }

  void addCollapsed(int count) {
    if (count <= 0) {
      return;
    }
    rows.add(ReviewDiffLine(
      kind: ReviewDiffLineKind.collapsed,
      text: '$count unmodified ${count == 1 ? 'line' : 'lines'}',
    ));
  }

  for (final line in rawDiff.split('\n')) {
    if (line.startsWith('diff --git ')) {
      flush();
      currentPath = _reviewDiffPathFromGitLine(line);
      continue;
    }
    if (line.startsWith('+++ ')) {
      final path = _reviewDiffPathFromFileMarker(line.substring(4));
      if (path.isNotEmpty) {
        currentPath = path;
      }
      continue;
    }
    if (line.startsWith('@@ ')) {
      final hunk = RegExp(
        r'^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@',
      ).firstMatch(line);
      if (hunk == null) {
        rows.add(ReviewDiffLine(
          kind: ReviewDiffLineKind.meta,
          text: line,
        ));
        continue;
      }
      oldLine = int.tryParse(hunk.group(1) ?? '');
      newLine = int.tryParse(hunk.group(2) ?? '');
      final nextLine = newLine;
      if (nextLine != null) {
        final hiddenBefore =
            rows.isEmpty ? nextLine - 1 : nextLine - (lastNewLine ?? 0) - 1;
        addCollapsed(hiddenBefore);
      }
      continue;
    }
    if (currentPath == null || oldLine == null || newLine == null) {
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      final number = newLine!;
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.added,
        newNumber: number,
        text: line.substring(1),
      ));
      newLine = number + 1;
      lastNewLine = number;
      added++;
      continue;
    }
    if (line.startsWith('-') && !line.startsWith('---')) {
      final number = oldLine!;
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.removed,
        oldNumber: number,
        text: line.substring(1),
      ));
      oldLine = number + 1;
      removed++;
      continue;
    }
    if (line.startsWith(' ')) {
      final oldNumber = oldLine!;
      final newNumber = newLine!;
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.context,
        oldNumber: oldNumber,
        newNumber: newNumber,
        text: line.substring(1),
      ));
      oldLine = oldNumber + 1;
      newLine = newNumber + 1;
      lastNewLine = newNumber;
      continue;
    }
    if (line.startsWith('\\')) {
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.meta,
        text: line,
      ));
    }
  }
  flush();
  return files
      .where(
          (file) => file.lines.isNotEmpty || file.added > 0 || file.removed > 0)
      .toList();
}

String _reviewDiffPathFromGitLine(String line) {
  final marker = RegExp(r' b/(.+)$').firstMatch(line);
  if (marker != null) {
    return marker.group(1)?.replaceAll('"', '').trim() ?? '';
  }
  return line.replaceFirst('diff --git ', '').replaceAll('"', '').trim();
}

String _reviewDiffPathFromFileMarker(String marker) {
  final path = marker.trim().replaceAll('"', '');
  if (path == '/dev/null') {
    return '';
  }
  if (path.startsWith('b/')) {
    return path.substring(2);
  }
  if (path.startsWith('a/')) {
    return path.substring(2);
  }
  return path;
}

double _diffCodePreferredWidth(List<ReviewDiffLine> lines) {
  final gutterWidth = _diffLineNumberGutterWidth(lines);
  var width = 620.0;
  for (final line in lines) {
    final candidate = gutterWidth + 24 + (line.text.length * 7.4);
    if (candidate > width) {
      width = candidate;
    }
  }
  if (width > 2200) {
    return 2200;
  }
  return width;
}

double _diffLineNumberGutterWidth(List<ReviewDiffLine> lines) {
  var maxNumber = 0;
  for (final line in lines) {
    maxNumber = math.max(maxNumber, line.oldNumber ?? 0);
    maxNumber = math.max(maxNumber, line.newNumber ?? 0);
  }
  final digits = maxNumber <= 0 ? 1 : maxNumber.toString().length;
  return (20 + (digits * 7)).clamp(34.0, 58.0).toDouble();
}

List<TextSpan> _diffCodeSpans(String code) {
  final text = code.isEmpty ? ' ' : code;
  final pattern = RegExp(
    r'''(`[^`]*`|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|//.*|\b(?:package|import|func|type|struct|interface|return|if|else|for|range|switch|case|default|var|const|final|class|extends|required|async|await|try|catch|new|nil|null|true|false)\b|\b[A-Z][A-Za-z0-9_]*\??\b|\b\d+(?:\.\d+)?\b)''',
  );
  final spans = <TextSpan>[];
  var index = 0;
  for (final match in pattern.allMatches(text)) {
    if (match.start > index) {
      spans.add(TextSpan(text: text.substring(index, match.start)));
    }
    final token = match.group(0) ?? '';
    spans.add(TextSpan(
      text: token,
      style: TextStyle(color: _diffCodeTokenColor(token)),
    ));
    index = match.end;
  }
  if (index < text.length) {
    spans.add(TextSpan(text: text.substring(index)));
  }
  return spans;
}

Color _diffCodeTokenColor(String token) {
  if (token.startsWith('"') || token.startsWith("'") || token.startsWith('`')) {
    return const Color(0xff8ef28e);
  }
  if (token.startsWith('//')) {
    return const Color(0xff7f8792);
  }
  if (RegExp(r'^\d').hasMatch(token)) {
    return tcBlue;
  }
  if (RegExp(r'^[A-Z]').hasMatch(token)) {
    return const Color(0xffb875ff);
  }
  return const Color(0xffff7b7b);
}

_DiffTotals _diffTotals(RuntimeDiff? diff) {
  if (diff == null || diff.diff.trim().isEmpty) {
    return const _DiffTotals(files: 0, added: 0, removed: 0);
  }
  final files = parseDiffFileSummaries(diff.diff);
  final added = files.fold<int>(0, (sum, file) => sum + file.added);
  final removed = files.fold<int>(0, (sum, file) => sum + file.removed);
  return _DiffTotals(files: files.length, added: added, removed: removed);
}
