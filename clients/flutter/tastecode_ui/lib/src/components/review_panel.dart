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
    required this.filesTabOpen,
    required this.settingsTabOpen,
    required this.tailscaleTabOpen,
    required this.gsdTabAvailable,
    required this.gsdTabOpen,
    required this.projectName,
    required this.workspacePath,
    required this.projectRoot,
    required this.settings,
    required this.permissionMode,
    required this.showProviderAndModel,
    required this.onReloadSettings,
    required this.onFetchTailnetStatus,
    required this.onFetchTailnetDevices,
    required this.onFetchTailnetUsers,
    required this.onFetchTailnetPolicyPreview,
    required this.onFetchSessionPersistence,
    required this.onRunSessionPersistenceAction,
    required this.onValidateRawSettings,
    required this.onSaveRawSettings,
    required this.onSaveWorkspaceSettings,
    required this.onShowProviderAndModelChanged,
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
    required this.onOpenBrowserTarget,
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
    required this.rightPanelExpanded,
    required this.rightPanelExpandable,
    required this.onToggleRightPanelExpanded,
    required this.onReadMarkdownArtifact,
    required this.onRefreshWorkspaceFiles,
    required this.onOpenWorkspaceFile,
    this.performanceProbe,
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
  final bool filesTabOpen;
  final bool settingsTabOpen;
  final bool tailscaleTabOpen;
  final bool gsdTabAvailable;
  final bool gsdTabOpen;
  final String projectName;
  final String workspacePath;
  final FileEntry? projectRoot;
  final RuntimeSettings? settings;
  final String permissionMode;
  final bool showProviderAndModel;
  final Future<RuntimeSettings?> Function() onReloadSettings;
  final Future<TailnetRuntimeStatus> Function() onFetchTailnetStatus;
  final Future<List<TailnetDevice>> Function() onFetchTailnetDevices;
  final Future<List<TailnetUser>> Function() onFetchTailnetUsers;
  final Future<TailnetPolicyPreview> Function() onFetchTailnetPolicyPreview;
  final Future<SessionPersistenceStatus> Function() onFetchSessionPersistence;
  final Future<SessionPersistenceActionResult> Function(String)
      onRunSessionPersistenceAction;
  final Future<RuntimeSettingsValidationResult> Function(
    String scope,
    String rawJson,
  ) onValidateRawSettings;
  final Future<void> Function(String scope, String rawJson) onSaveRawSettings;
  final Future<void> Function(WorkspaceSettingsPatch) onSaveWorkspaceSettings;
  final ValueChanged<bool> onShowProviderAndModelChanged;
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
  final ValueChanged<String> onOpenBrowserTarget;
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
  final bool rightPanelExpanded;
  final bool rightPanelExpandable;
  final VoidCallback onToggleRightPanelExpanded;
  final Future<String> Function(_MarkdownArtifactTab tab)
      onReadMarkdownArtifact;
  final Future<FileEntry> Function() onRefreshWorkspaceFiles;
  final Future<void> Function(String path, String app) onOpenWorkspaceFile;
  final ChatPerformanceProbe? performanceProbe;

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
      filesTabOpen: filesTabOpen,
      settingsTabOpen: settingsTabOpen,
      tailscaleTabOpen: tailscaleTabOpen,
      gsdTabAvailable: gsdTabAvailable,
      gsdTabOpen: gsdTabOpen,
      hasPluginTabs: visiblePluginTabs.isNotEmpty,
      hasMarkdownTabs: markdownTabs.isNotEmpty,
      hasBrowserTabs: browserTabs.isNotEmpty || mode == ReviewPanelMode.browser,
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
        id: 'files',
        mode: ReviewPanelMode.files,
        label: 'Files',
        icon: Icons.folder_open_outlined,
        open: filesTabOpen,
        selected: effectiveMode == ReviewPanelMode.files,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Workspace file browser',
        useCase:
            'Browse project files and open them with VS Code or your OS default app.',
        guide:
            'Click a file to open it with the system default app. Use the row actions to reveal it, open in VS Code, or open a terminal in its folder.',
        pinned: true,
        onTap: () => onModeChanged(ReviewPanelMode.files),
        onClose: () => onCloseMode(ReviewPanelMode.files),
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
      if (browserTabs.isEmpty || mode == ReviewPanelMode.browser)
        RightSidebarTabDescriptor(
          id: 'browser',
          mode: ReviewPanelMode.browser,
          label: 'Browser',
          icon: Icons.web_asset_outlined,
          group: RightSidebarTabGroup.browser,
          subtitle: 'Open a URL',
          useCase: 'Open a web page in the right panel.',
          guide:
              'Enter an http:// or https:// URL. Localhost defaults to http://; other bare domains default to https://.',
          selected: effectiveMode == ReviewPanelMode.browser &&
              selectedBrowserTab == null,
          restorable: mode != ReviewPanelMode.browser,
          open: mode == ReviewPanelMode.browser || browserTabs.isEmpty,
          onTap: () => onModeChanged(ReviewPanelMode.browser),
          onRestore: () => onModeChanged(ReviewPanelMode.browser),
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
    performanceProbe?.recordRightPanelBuild(
      tabCount: visibleRightSidebarTabs(rightSidebarTabs).length,
      selectedMode: effectiveMode.name,
    );
    final palette = context.tcPalette;
    return Container(
      key: const ValueKey('right-panel'),
      color: palette.sidebarBackground,
      child: DefaultTextStyle.merge(
        style: const TextStyle(
          fontSize: tcRightPanelBaseFontSize,
          height: 1.25,
        ),
        child: IconTheme.merge(
          data: const IconThemeData(size: tcRightPanelIconSize),
          child: Column(
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(10, 7, 8, 6),
                child: Column(
                  children: [
                    _RightSidebarTabStrip<ReviewPanelMode>(
                      tabs: rightSidebarTabs,
                      expanded: rightPanelExpanded && rightPanelExpandable,
                      onRestore: onRestoreMode,
                      onRefresh: onRefresh,
                      onToggleExpanded: rightPanelExpandable
                          ? onToggleRightPanelExpanded
                          : null,
                      onCollapse: onCollapseRightPanel,
                    ),
                    const SizedBox(height: 4),
                    if (activeTab != null)
                      _RightSidebarUseCaseHeader<ReviewPanelMode>(
                        tab: activeTab,
                      ),
                    const SizedBox(height: 6),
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
                            const SizedBox(width: 6),
                            _TurnChangeSummaryButton(
                              controls: latestTurnChangeControls!,
                            ),
                          ],
                          const Spacer(),
                          Icon(
                            Icons.more_horiz,
                            size: 15,
                            color: context.tcPalette.muted,
                          ),
                          const SizedBox(width: 8),
                          Text(
                            '${headerTotals.files} files',
                            style: TextStyle(
                              color: context.tcPalette.muted,
                              fontSize: tcRightPanelSmallFontSize,
                            ),
                          ),
                          const SizedBox(width: 6),
                          Text(
                            '+${headerTotals.added}',
                            style: const TextStyle(
                              color: tcGreen,
                              fontSize: tcRightPanelSmallFontSize,
                              fontWeight: tcAppFontWeight,
                            ),
                          ),
                          const SizedBox(width: 3),
                          Text(
                            '-${headerTotals.removed}',
                            style: const TextStyle(
                              color: tcRed,
                              fontSize: tcRightPanelSmallFontSize,
                              fontWeight: tcAppFontWeight,
                            ),
                          ),
                        ],
                      )
                    else if (effectiveMode == ReviewPanelMode.gsd)
                      Row(
                        children: [
                          Icon(Icons.route_outlined,
                              size: 14, color: context.tcPalette.text),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'GSD Product Builder',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: context.tcPalette.text,
                                fontWeight: tcAppFontWeight,
                                fontSize: tcRightPanelBaseFontSize,
                              ),
                            ),
                          ),
                          const SizedBox(width: 6),
                          Flexible(
                            child: Text(
                              'plan • build • ship',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              textAlign: TextAlign.end,
                              style: TextStyle(
                                color: context.tcPalette.muted,
                                fontSize: tcRightPanelSmallFontSize,
                              ),
                            ),
                          ),
                        ],
                      )
                    else if (effectiveMode == ReviewPanelMode.files)
                      Row(
                        children: [
                          Icon(Icons.folder_open_outlined,
                              size: 14, color: context.tcPalette.text),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'Workspace files',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: context.tcPalette.text,
                                fontWeight: tcAppFontWeight,
                                fontSize: tcRightPanelBaseFontSize,
                              ),
                            ),
                          ),
                          const SizedBox(width: 6),
                          Flexible(
                            child: Text(
                              projectRoot?.path.isEmpty ?? true
                                  ? workspacePath
                                  : projectRoot!.path,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              textAlign: TextAlign.end,
                              style: TextStyle(
                                color: context.tcPalette.muted,
                                fontSize: tcRightPanelSmallFontSize,
                              ),
                            ),
                          ),
                        ],
                      )
                    else if (effectiveMode == ReviewPanelMode.settings)
                      Row(
                        children: [
                          Icon(Icons.settings_outlined,
                              size: 14, color: context.tcPalette.text),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'Settings',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: context.tcPalette.text,
                                fontWeight: tcAppFontWeight,
                                fontSize: tcRightPanelBaseFontSize,
                              ),
                            ),
                          ),
                          const SizedBox(width: 6),
                          Flexible(
                            child: Text(
                              'user • project',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              textAlign: TextAlign.end,
                              style: TextStyle(
                                color: context.tcPalette.muted,
                                fontSize: tcRightPanelSmallFontSize,
                              ),
                            ),
                          ),
                        ],
                      )
                    else if (effectiveMode == ReviewPanelMode.tailscale)
                      const SizedBox.shrink()
                    else if (effectiveMode == ReviewPanelMode.superpower)
                      Row(
                        children: [
                          Icon(Icons.bolt,
                              size: 14, color: context.tcPalette.text),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'Superpower workflow',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: context.tcPalette.text,
                                fontWeight: tcAppFontWeight,
                                fontSize: tcRightPanelBaseFontSize,
                              ),
                            ),
                          ),
                          const SizedBox(width: 6),
                          Flexible(
                            child: Text(
                              superpowerState.active
                                  ? superpowerState.status
                                  : 'inactive',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              textAlign: TextAlign.end,
                              style: TextStyle(
                                color: context.tcPalette.muted,
                                fontSize: tcRightPanelSmallFontSize,
                              ),
                            ),
                          ),
                        ],
                      )
                    else if (effectiveMode == ReviewPanelMode.plugin &&
                        selectedPluginTab != null)
                      PluginSidebarHeader(item: selectedPluginTab)
                    else if (effectiveMode == ReviewPanelMode.browser)
                      selectedBrowserTab == null
                          ? const _BrowserLauncherHeader()
                          : _BrowserPanelHeader(
                              tab: selectedBrowserTab,
                              onOpenExternal: () => onOpenBrowserTabExternally(
                                  selectedBrowserTab),
                            )
                    else if (selectedMarkdownTab != null)
                      _MarkdownArtifactHeader(tab: selectedMarkdownTab)
                    else
                      const SizedBox.shrink(),
                  ],
                ),
              ),
              Divider(height: 1, color: palette.line),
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
                            : effectiveMode == ReviewPanelMode.files
                                ? _WorkspaceFilesPanel(
                                    root: projectRoot,
                                    workspacePath: workspacePath,
                                    onRefresh: onRefreshWorkspaceFiles,
                                    onOpenFile: onOpenWorkspaceFile,
                                  )
                                : effectiveMode == ReviewPanelMode.gsd
                                    ? SingleChildScrollView(
                                        key: const ValueKey('gsd-sidebar-body'),
                                        padding: const EdgeInsets.all(12),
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
                                            showProviderAndModel:
                                                showProviderAndModel,
                                            onReload: onReloadSettings,
                                            onFetchTailnetStatus:
                                                onFetchTailnetStatus,
                                            onFetchTailnetDevices:
                                                onFetchTailnetDevices,
                                            onFetchTailnetUsers:
                                                onFetchTailnetUsers,
                                            onFetchTailnetPolicyPreview:
                                                onFetchTailnetPolicyPreview,
                                            onFetchSessionPersistence:
                                                onFetchSessionPersistence,
                                            onRunSessionPersistenceAction:
                                                onRunSessionPersistenceAction,
                                            onValidateRawSettings:
                                                onValidateRawSettings,
                                            onSaveRawSettings:
                                                onSaveRawSettings,
                                            onSaveWorkspaceSettings:
                                                onSaveWorkspaceSettings,
                                            onShowProviderAndModelChanged:
                                                onShowProviderAndModelChanged,
                                            embedded: true,
                                          )
                                        : effectiveMode ==
                                                ReviewPanelMode.tailscale
                                            ? _SettingsDialog(
                                                settings: settings,
                                                permissionMode: permissionMode,
                                                showProviderAndModel:
                                                    showProviderAndModel,
                                                onReload: onReloadSettings,
                                                onFetchTailnetStatus:
                                                    onFetchTailnetStatus,
                                                onFetchTailnetDevices:
                                                    onFetchTailnetDevices,
                                                onFetchTailnetUsers:
                                                    onFetchTailnetUsers,
                                                onFetchTailnetPolicyPreview:
                                                    onFetchTailnetPolicyPreview,
                                                onFetchSessionPersistence:
                                                    onFetchSessionPersistence,
                                                onRunSessionPersistenceAction:
                                                    onRunSessionPersistenceAction,
                                                onValidateRawSettings:
                                                    onValidateRawSettings,
                                                onSaveRawSettings:
                                                    onSaveRawSettings,
                                                onSaveWorkspaceSettings:
                                                    onSaveWorkspaceSettings,
                                                onShowProviderAndModelChanged:
                                                    onShowProviderAndModelChanged,
                                                embedded: true,
                                                initialSection:
                                                    _SettingsDialogSection
                                                        .tailscale,
                                              )
                                            : effectiveMode ==
                                                    ReviewPanelMode.superpower
                                                ? SuperpowerPanel(
                                                    state: superpowerState,
                                                    connected:
                                                        superpowerConnected,
                                                    busy: superpowerBusy,
                                                    onStart: onStartSuperpower,
                                                    onStartTransformer:
                                                        onStartTransformerSuperpower,
                                                    onRequestMilestone:
                                                        onRequestSuperpowerMilestone,
                                                    onApprove:
                                                        onApproveSuperpower,
                                                    onRefresh:
                                                        onRefreshSuperpower,
                                                  )
                                                : effectiveMode ==
                                                        ReviewPanelMode.plugin
                                                    ? selectedPluginTab == null
                                                        ? const _EmptyRightPanelTabsView()
                                                        : PluginWorkflowPanel(
                                                            item:
                                                                selectedPluginTab,
                                                            onRunAction:
                                                                onRunPluginAction,
                                                          )
                                                    : effectiveMode ==
                                                            ReviewPanelMode
                                                                .browser
                                                        ? selectedBrowserTab ==
                                                                null
                                                            ? _BrowserLauncherView(
                                                                onOpen:
                                                                    onOpenBrowserTarget,
                                                              )
                                                            : _BrowserPanelView(
                                                                tab:
                                                                    selectedBrowserTab,
                                                                onOpenExternalUri:
                                                                    (uri) =>
                                                                        onOpenBrowserTabExternally(
                                                                  _BrowserPanelTab(
                                                                    id: uri
                                                                        .toString(),
                                                                    uri: uri,
                                                                    title: uri
                                                                            .host
                                                                            .isEmpty
                                                                        ? 'Browser'
                                                                        : uri
                                                                            .host,
                                                                  ),
                                                                ),
                                                                onSubmitElementPrompt:
                                                                    onSubmitBrowserElementPrompt,
                                                              )
                                                        : selectedMarkdownTab ==
                                                                null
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
        ),
      ),
    );
  }
}

class _WorkspaceFilesPanel extends StatefulWidget {
  const _WorkspaceFilesPanel({
    required this.root,
    required this.workspacePath,
    required this.onRefresh,
    required this.onOpenFile,
  });

  final FileEntry? root;
  final String workspacePath;
  final Future<FileEntry> Function() onRefresh;
  final Future<void> Function(String path, String app) onOpenFile;

  @override
  State<_WorkspaceFilesPanel> createState() => _WorkspaceFilesPanelState();
}

class _WorkspaceFilesPanelState extends State<_WorkspaceFilesPanel> {
  FileEntry? _root;
  bool _loading = false;
  String _error = '';
  final Set<String> _expanded = <String>{''};

  @override
  void initState() {
    super.initState();
    _root = widget.root;
    if (_root == null) {
      unawaited(_refresh());
    }
  }

  @override
  void didUpdateWidget(_WorkspaceFilesPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.workspacePath != oldWidget.workspacePath) {
      _root = widget.root;
      _expanded
        ..clear()
        ..add('');
      if (_root == null) {
        unawaited(_refresh());
      }
    } else if (widget.root != null && _root == null) {
      _root = widget.root;
    }
  }

  Future<void> _refresh() async {
    if (_loading) {
      return;
    }
    setState(() {
      _loading = true;
      _error = '';
    });
    try {
      final root = await widget.onRefresh();
      if (!mounted) {
        return;
      }
      setState(() {
        _root = root;
        _loading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = error.toString();
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final root = _root;
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 8, 10, 6),
          child: Row(
            children: [
              Icon(Icons.folder_open_outlined, size: 15, color: palette.muted),
              const SizedBox(width: 6),
              Expanded(
                child: Text(
                  widget.workspacePath.isEmpty
                      ? 'Workspace'
                      : widget.workspacePath,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: tcRightPanelSmallFontSize,
                  ),
                ),
              ),
              _RightPanelIconButton(
                tooltip: 'Refresh files',
                onPressed: _loading ? null : _refresh,
                icon: Icons.refresh,
              ),
            ],
          ),
        ),
        if (_loading) const LinearProgressIndicator(minHeight: 1),
        if (_error.trim().isNotEmpty)
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 6, 12, 0),
            child: Text(
              _error,
              style: const TextStyle(
                color: tcRed,
                fontSize: tcRightPanelSmallFontSize,
              ),
            ),
          ),
        Expanded(
          child: root == null
              ? Center(
                  child: Text(
                    _loading
                        ? 'Loading workspace files…'
                        : 'No workspace files loaded.',
                    style: TextStyle(color: palette.muted),
                    textAlign: TextAlign.center,
                  ),
                )
              : ListView(
                  padding: const EdgeInsets.fromLTRB(6, 4, 6, 12),
                  children: [
                    _WorkspaceFileNode(
                      entry: root,
                      depth: 0,
                      expanded: _expanded,
                      onToggle: _toggleExpanded,
                      onOpenFile: widget.onOpenFile,
                    ),
                  ],
                ),
        ),
      ],
    );
  }

  void _toggleExpanded(FileEntry entry) {
    setState(() {
      if (_expanded.contains(entry.path)) {
        _expanded.remove(entry.path);
      } else {
        _expanded.add(entry.path);
      }
    });
  }
}

class _WorkspaceFileNode extends StatelessWidget {
  const _WorkspaceFileNode({
    required this.entry,
    required this.depth,
    required this.expanded,
    required this.onToggle,
    required this.onOpenFile,
  });

  final FileEntry entry;
  final int depth;
  final Set<String> expanded;
  final ValueChanged<FileEntry> onToggle;
  final Future<void> Function(String path, String app) onOpenFile;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final isExpanded = expanded.contains(entry.path);
    final children = entry.children;
    final isRoot = depth == 0;
    final row = InkWell(
      borderRadius: BorderRadius.circular(7),
      onTap: entry.isDir
          ? () => onToggle(entry)
          : () => onOpenFile(_workspaceEntryOpenPath(entry), 'default'),
      child: Padding(
        padding: EdgeInsets.only(left: math.min(depth * 12.0, 72.0)),
        child: SizedBox(
          height: 30,
          child: Row(
            children: [
              SizedBox(
                width: 18,
                child: entry.isDir
                    ? Icon(
                        isExpanded
                            ? Icons.expand_more_rounded
                            : Icons.chevron_right_rounded,
                        size: 17,
                        color: palette.muted,
                      )
                    : const SizedBox.shrink(),
              ),
              Icon(
                entry.isDir
                    ? (isExpanded
                        ? Icons.folder_open_outlined
                        : Icons.folder_outlined)
                    : _workspaceFileIcon(entry.name),
                size: 16,
                color: entry.isDir ? palette.text : palette.muted,
              ),
              const SizedBox(width: 7),
              Expanded(
                child: Text(
                  isRoot && entry.name.isEmpty ? 'workspace' : entry.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontSize: tcRightPanelBaseFontSize,
                    fontWeight: entry.isDir ? tcAppFontWeight : FontWeight.w500,
                  ),
                ),
              ),
              if (!entry.isDir && entry.size > 0)
                Text(
                  _formatWorkspaceFileSize(entry.size),
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: 10,
                  ),
                ),
              const SizedBox(width: 4),
              _WorkspaceFileActions(entry: entry, onOpenFile: onOpenFile),
            ],
          ),
        ),
      ),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        row,
        if (entry.isDir && isExpanded)
          for (final child in children)
            _WorkspaceFileNode(
              entry: child,
              depth: depth + 1,
              expanded: expanded,
              onToggle: onToggle,
              onOpenFile: onOpenFile,
            ),
        if (entry.isDir && isExpanded && children.isEmpty)
          Padding(
            padding:
                EdgeInsets.only(left: math.min((depth + 1) * 12.0, 84.0) + 25),
            child: Text(
              'No files loaded',
              style: TextStyle(
                color: palette.muted,
                fontSize: tcRightPanelSmallFontSize,
              ),
            ),
          ),
      ],
    );
  }
}

class _WorkspaceFileActions extends StatelessWidget {
  const _WorkspaceFileActions({required this.entry, required this.onOpenFile});

  final FileEntry entry;
  final Future<void> Function(String path, String app) onOpenFile;

  @override
  Widget build(BuildContext context) {
    return PopupMenuButton<String>(
      tooltip: 'Open file options',
      color: context.tcPalette.surface,
      padding: EdgeInsets.zero,
      icon: Icon(Icons.more_horiz, size: 16, color: context.tcPalette.muted),
      onSelected: (app) => onOpenFile(_workspaceEntryOpenPath(entry), app),
      itemBuilder: (context) => [
        const PopupMenuItem(
            value: 'default', child: Text('Open with default app')),
        const PopupMenuItem(value: 'vscode', child: Text('Open in VS Code')),
        PopupMenuItem(
          value: 'finder',
          child: Text(entry.isDir ? 'Open folder' : 'Reveal in file manager'),
        ),
        const PopupMenuItem(
            value: 'terminal', child: Text('Open terminal here')),
      ],
    );
  }
}

String _workspaceEntryOpenPath(FileEntry entry) {
  final path = entry.path.trim();
  return path.isEmpty ? '.' : path;
}

IconData _workspaceFileIcon(String name) {
  final lower = name.toLowerCase();
  if (lower.endsWith('.md') || lower.endsWith('.txt')) {
    return Icons.description_outlined;
  }
  if (lower.endsWith('.png') ||
      lower.endsWith('.jpg') ||
      lower.endsWith('.jpeg') ||
      lower.endsWith('.gif') ||
      lower.endsWith('.webp')) {
    return Icons.image_outlined;
  }
  if (lower.endsWith('.json') ||
      lower.endsWith('.yaml') ||
      lower.endsWith('.yml')) {
    return Icons.data_object;
  }
  if (lower.endsWith('.dart') ||
      lower.endsWith('.go') ||
      lower.endsWith('.js') ||
      lower.endsWith('.ts') ||
      lower.endsWith('.py')) {
    return Icons.code;
  }
  return Icons.insert_drive_file_outlined;
}

String _formatWorkspaceFileSize(int bytes) {
  if (bytes < 1024) {
    return '${bytes}B';
  }
  final kb = bytes / 1024;
  if (kb < 1024) {
    return '${kb.toStringAsFixed(kb >= 10 ? 0 : 1)}KB';
  }
  final mb = kb / 1024;
  return '${mb.toStringAsFixed(mb >= 10 ? 0 : 1)}MB';
}

enum ReviewPanelMode {
  todos,
  review,
  files,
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

bool isDedicatedTailscalePluginTab(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
) {
  final pluginName = plugin.name.trim().toLowerCase();
  final tabId = tab.id.trim().toLowerCase();
  return pluginName == 'tailscale' && tabId == 'tailscale';
}

bool isDedicatedBuiltinPluginTab(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
) {
  return isDedicatedSuperpowerPluginTab(plugin, tab) ||
      isDedicatedTailscalePluginTab(plugin, tab);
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
      if (isDedicatedBuiltinPluginTab(plugin, tab)) {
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
  bool filesTabOpen = false,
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
        id: 'files',
        mode: ReviewPanelMode.files,
        label: 'Files',
        icon: Icons.folder_open_outlined,
        open: filesTabOpen,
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
        open: hasBrowserTabs || mode == ReviewPanelMode.browser,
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
      color: context.tcPalette.surface,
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
                  color: scope == value
                      ? context.tcPalette.text
                      : context.tcPalette.muted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    scope.label,
                    style: TextStyle(
                      color: scope == value ? tcText : tcMuted,
                      fontSize: tcRightPanelBaseFontSize,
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
            style: TextStyle(
              color: context.tcPalette.text,
              fontWeight: tcAppFontWeight,
              fontSize: tcRightPanelBaseFontSize,
            ),
          ),
          const SizedBox(width: 2),
          Icon(Icons.expand_more, size: 14, color: context.tcPalette.muted),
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
        Text(
          'Todo progress',
          style: TextStyle(
            color: context.tcPalette.text,
            fontWeight: tcAppFontWeight,
            fontSize: tcRightPanelBaseFontSize,
          ),
        ),
        const Spacer(),
        Text(
          '${progress.completed}/${progress.total}',
          style: const TextStyle(
            color: tcGreen,
            fontSize: tcRightPanelSmallFontSize,
            fontWeight: tcAppFontWeight,
          ),
        ),
        const _TerminalSplitDivider(axis: Axis.vertical),
        Text(
          '$percent%',
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: tcRightPanelSmallFontSize,
          ),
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
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Text(
            'No todos yet. .tastecode-todos.json has no tasks.',
            textAlign: TextAlign.center,
            style: TextStyle(color: context.tcPalette.muted, height: 1.35),
          ),
        ),
      );
    }
    return ListView(
      padding: const EdgeInsets.all(10),
      children: [
        _TodoProgressCard(progress: progress),
        const SizedBox(height: 8),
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
                size: 14,
                color: complete ? tcGreen : tcMuted,
              ),
              const SizedBox(width: 6),
              Expanded(
                child: Text(
                  'Current plan',
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontWeight: tcAppFontWeight,
                    fontSize: tcRightPanelSmallFontSize,
                  ),
                ),
              ),
              Text(
                '${(progress.percent * 100).round()}%',
                style: TextStyle(
                  color: progressColor,
                  fontSize: tcRightPanelSmallFontSize,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          ClipRRect(
            borderRadius: BorderRadius.circular(999),
            child: LinearProgressIndicator(
              minHeight: 6,
              value: progress.percent,
              backgroundColor: const Color(0x303b4352),
              valueColor: AlwaysStoppedAnimation(progressColor),
            ),
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              _SummaryPill(
                label: 'done',
                value: '${progress.completed}',
                color: tcGreen,
              ),
              _SummaryPill(
                label: 'active',
                value: '${progress.inProgress}',
                color: context.tcPalette.text,
              ),
              _SummaryPill(
                label: 'pending',
                value: '${progress.pending}',
                color: context.tcPalette.muted,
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
      padding: const EdgeInsets.fromLTRB(2, 0, 2, 8),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(todoStatusIcon(todo.status), size: 14, color: statusColor),
          const SizedBox(width: 6),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  todo.content,
                  style: TextStyle(
                    color: contentColor,
                    fontSize: 11.5,
                    height: 1.28,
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
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 10.5,
                      height: 1.2,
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

class _BrowserLauncherHeader extends StatelessWidget {
  const _BrowserLauncherHeader();

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(Icons.web_asset_outlined, size: 14, color: context.tcPalette.text),
        const SizedBox(width: 6),
        Expanded(
          child: Text(
            'Browser',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.text,
              fontWeight: tcAppFontWeight,
              fontSize: tcRightPanelBaseFontSize,
            ),
          ),
        ),
        const SizedBox(width: 6),
        Flexible(
          child: Text(
            'open a URL',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.end,
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: tcRightPanelSmallFontSize,
            ),
          ),
        ),
      ],
    );
  }
}

class _BrowserLauncherView extends StatefulWidget {
  const _BrowserLauncherView({required this.onOpen});

  final ValueChanged<String> onOpen;

  @override
  State<_BrowserLauncherView> createState() => _BrowserLauncherViewState();
}

class _BrowserLauncherViewState extends State<_BrowserLauncherView> {
  late final TextEditingController _controller;
  String _errorText = '';

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController(text: 'http://localhost:3000');
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _open(String value) {
    final result = normalizeBrowserAddressInput(value);
    if (!result.isValid) {
      setState(() {
        _errorText = result.error;
      });
      return;
    }
    setState(() {
      _errorText = '';
      _controller.text = result.uri.toString();
      _controller.selection = TextSelection.collapsed(
        offset: _controller.text.length,
      );
    });
    widget.onOpen(result.uri.toString());
  }

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Icon(Icons.web_asset_outlined,
              size: 30, color: context.tcPalette.text),
          const SizedBox(height: 10),
          Text(
            'Open Browser',
            textAlign: TextAlign.center,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 16,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            'Preview a local app or web page in this right-panel tab.',
            textAlign: TextAlign.center,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
          ),
          const SizedBox(height: 14),
          TextField(
            key: const ValueKey('browser-launcher-address-field'),
            controller: _controller,
            autofocus: true,
            keyboardType: TextInputType.url,
            textInputAction: TextInputAction.go,
            maxLines: 1,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: tcRightPanelBaseFontSize,
            ),
            onChanged: (_) {
              if (_errorText.isNotEmpty) {
                setState(() => _errorText = '');
              }
            },
            onSubmitted: _open,
            decoration: InputDecoration(
              labelText: 'URL',
              hintText: 'localhost:3000 or https://example.com',
              errorText: _errorText.isEmpty ? null : _errorText,
              prefixIcon:
                  Icon(Icons.link, size: 16, color: context.tcPalette.muted),
              filled: true,
              fillColor: context.tcPalette.surface,
              border: OutlineInputBorder(
                borderRadius: BorderRadius.circular(12),
              ),
            ),
          ),
          const SizedBox(height: 12),
          FilledButton.icon(
            key: const ValueKey('browser-launcher-open-button'),
            onPressed: () => _open(_controller.text),
            icon: const Icon(Icons.open_in_browser),
            label: const Text('Open in right panel'),
          ),
        ],
      ),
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
        Icon(Icons.web_asset_outlined, size: 14, color: context.tcPalette.text),
        const SizedBox(width: 6),
        Expanded(
          child: Text(
            tab.uri.toString(),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.text,
              fontWeight: tcAppFontWeight,
              fontSize: tcRightPanelBaseFontSize,
            ),
          ),
        ),
        IconButton(
          tooltip: 'Open in external browser',
          onPressed: onOpenExternal,
          visualDensity: VisualDensity.compact,
          padding: EdgeInsets.zero,
          constraints: const BoxConstraints.tightFor(
            width: tcRightPanelControlSize,
            height: tcRightPanelControlSize,
          ),
          icon: Icon(
            Icons.open_in_browser,
            size: tcRightPanelIconSize,
            color: context.tcPalette.muted,
          ),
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
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        border: Border(bottom: BorderSide(color: context.tcPalette.line)),
      ),
      child: Row(
        children: [
          Icon(Icons.web_asset_outlined,
              size: 13, color: context.tcPalette.text),
          const SizedBox(width: 6),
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
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: tcRightPanelSmallFontSize,
              ),
              decoration: InputDecoration(
                isDense: true,
                prefixIcon: addressLoading
                    ? const Padding(
                        padding: EdgeInsets.all(10),
                        child: SizedBox(
                          width: 10,
                          height: 10,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                      )
                    : Icon(Icons.link,
                        size: 13, color: context.tcPalette.muted),
                prefixIconConstraints:
                    const BoxConstraints(minWidth: 26, minHeight: 26),
                hintText: 'Enter URL',
                hintStyle: TextStyle(color: context.tcPalette.muted),
                errorText: addressHasError ? addressErrorText : null,
                errorMaxLines: 1,
                filled: true,
                fillColor: context.tcPalette.sidebarBackground,
                contentPadding:
                    const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: BorderSide(color: context.tcPalette.line),
                ),
                enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: BorderSide(color: context.tcPalette.line),
                ),
                focusedBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: BorderSide(color: context.tcPalette.text),
                ),
              ),
            ),
          ),
          if (statusText.trim().isNotEmpty) ...[
            const SizedBox(width: 6),
            Flexible(
              child: Text(
                statusText,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: statusText.toLowerCase().contains('failed')
                      ? tcRed
                      : tcMuted,
                  fontSize: tcRightPanelSmallFontSize,
                ),
              ),
            ),
          ],
          if (selectedSourceTrace != null) ...[
            const SizedBox(width: 6),
            Tooltip(
              message: selectedSourceTrace!.statusMessage.isEmpty
                  ? selectedSourceTrace!.method.label
                  : selectedSourceTrace!.statusMessage,
              child: Chip(
                visualDensity: VisualDensity.compact,
                backgroundColor: context.tcPalette.sidebarBackground,
                side: BorderSide(color: context.tcPalette.line),
                label: Text(
                  selectedSourceTrace!.confidence ==
                          BrowserSourceTraceConfidence.unavailable
                      ? 'DOM only'
                      : selectedSourceTrace!.confidence.name,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: tcRightPanelTinyFontSize,
                  ),
                ),
              ),
            ),
          ],
          const SizedBox(width: 6),
          TextButton.icon(
            key: const ValueKey('browser-inspect-toggle'),
            onPressed: onToggleInspect,
            icon: Icon(
              inspecting ? Icons.ads_click : Icons.ads_click_outlined,
              size: 13,
            ),
            label: const Text('Inspect'),
          ),
          IconButton(
            tooltip: 'Reload preview',
            onPressed: busy ? null : onReload,
            visualDensity: VisualDensity.compact,
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints.tightFor(
              width: tcRightPanelControlSize,
              height: tcRightPanelControlSize,
            ),
            icon: Icon(
              Icons.refresh,
              size: tcRightPanelIconSize,
              color: context.tcPalette.muted,
            ),
          ),
          IconButton(
            tooltip: 'Open in external browser',
            onPressed: onOpenExternal,
            visualDensity: VisualDensity.compact,
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints.tightFor(
              width: tcRightPanelControlSize,
              height: tcRightPanelControlSize,
            ),
            icon: Icon(
              Icons.open_in_browser,
              size: tcRightPanelIconSize,
              color: context.tcPalette.muted,
            ),
          ),
        ],
      ),
    );
  }
}

class _BrowserInspectorDetailsCard extends StatelessWidget {
  const _BrowserInspectorDetailsCard({required this.elementContext});

  final BrowserElementContext elementContext;

  @override
  Widget build(BuildContext context) {
    final summary = browserInspectorDiagnosticsSummary(elementContext);
    if (summary.trim().isEmpty) {
      return const SizedBox.shrink();
    }
    final lines = summary
        .split('\n')
        .map((line) => line.replaceFirst(RegExp(r'^-\s*'), '').trim())
        .where((line) => line.isNotEmpty)
        .toList();
    return Positioned(
      left: 12,
      right: 12,
      bottom: 12,
      child: IgnorePointer(
        ignoring: true,
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: context.tcPalette.surface.withValues(alpha: 0.94),
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: context.tcPalette.selectedBorder),
            boxShadow: const [
              BoxShadow(
                color: Color(0x88000000),
                blurRadius: 16,
                offset: Offset(0, 8),
              ),
            ],
          ),
          child: Padding(
            padding: const EdgeInsets.all(10),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(Icons.account_tree_outlined,
                        size: 14, color: context.tcPalette.text),
                    const SizedBox(width: 6),
                    Text(
                      'Inspector',
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontWeight: tcAppFontWeight,
                        fontSize: tcRightPanelSmallFontSize,
                      ),
                    ),
                    const SizedBox(width: 8),
                    Text(
                      elementContext.flutterContext.hasContext
                          ? 'Flutter semantics'
                          : 'DOM diagnostics',
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: tcRightPanelTinyFontSize,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 6),
                for (final line in lines.take(5))
                  Padding(
                    padding: const EdgeInsets.only(top: 3),
                    child: Text(
                      line,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: tcRightPanelTinyFontSize,
                        height: 1.2,
                      ),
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
            color: buildContext.tcPalette.surface,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: buildContext.tcPalette.selectedBorder),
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
                style: TextStyle(
                  color: buildContext.tcPalette.text,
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
                style:
                    TextStyle(color: buildContext.tcPalette.text, fontSize: 13),
                decoration: InputDecoration(
                  hintText: 'Describe the change to make…',
                  hintStyle: TextStyle(color: buildContext.tcPalette.muted),
                  isDense: true,
                  border: const OutlineInputBorder(),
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
  final _previewKey = GlobalKey();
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
    if (kIsWeb) {
      if (!mounted) {
        return;
      }
      setState(() {
        _inspectEnabled = true;
        _bridgeBusy = false;
        _statusText = 'Inspect mode on — click the preview';
      });
      return;
    }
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

  void _handleWebInspectTap(TapDownDetails details) {
    if (!kIsWeb || !_inspectEnabled || _bridgeBusy) {
      return;
    }
    final renderObject =
        _previewKey.currentContext?.findRenderObject() as RenderBox?;
    final size = renderObject?.size ?? Size.zero;
    if (size.width <= 0 || size.height <= 0) {
      return;
    }
    final local = details.localPosition;
    final hitSize = math.max(44.0, math.min(size.shortestSide, 96.0));
    final rectLeft = (local.dx - hitSize / 2).clamp(0.0, size.width);
    final rectTop = (local.dy - hitSize / 2).clamp(0.0, size.height);
    final rectWidth = math.min(hitSize, size.width - rectLeft);
    final rectHeight = math.min(hitSize, size.height - rectTop);
    final elementContext = BrowserElementContext(
      url: _navigation.currentUri.toString(),
      selector: 'flutter-web-preview',
      text: 'Flutter web preview at ${local.dx.round()},${local.dy.round()}',
      tagName: 'flt-glass-pane',
      id: '',
      classes: const [],
      attributes: const {
        'data-tastecode-inspect': 'overlay',
        'data-framework': 'flutter-web',
      },
      domSnippet:
          '<flt-glass-pane><!-- Flutter web preview --></flt-glass-pane>',
      rect: BrowserElementRect(
        x: rectLeft.toDouble(),
        y: rectTop.toDouble(),
        width: rectWidth.toDouble(),
        height: rectHeight.toDouble(),
      ),
      viewport: BrowserViewportContext(
        width: size.width,
        height: size.height,
        devicePixelRatio: MediaQuery.devicePixelRatioOf(context),
      ),
      computedStyles: const {'renderer': 'flutter-web'},
      selectionPoint: BrowserSelectionPoint(
        available: true,
        viewportX: local.dx,
        viewportY: local.dy,
        pageX: local.dx,
        pageY: local.dy,
        elementX: local.dx - rectLeft,
        elementY: local.dy - rectTop,
        eventType: 'tap',
      ),
      hitTargetPath: const ['Flutter web preview', 'right sidebar browser'],
      flutterContext: const BrowserFlutterElementContext(
        detected: true,
        renderer: 'flutter-web-iframe',
        semanticLabel: 'Selected point in Flutter web preview',
        semanticRole: 'preview',
        semanticValue: '',
        semanticHint:
            'Use the click position and screenshot context to modify the Flutter UI.',
        surfaceSelector: 'flt-glass-pane',
        surfaceDescription:
            'Flutter web app embedded in TasteCode browser preview.',
        nearestSemanticsPath: ['Flutter web preview'],
      ),
      sourceMapConfidence: 'manual-point',
    );
    setState(() {
      _selectedElement = elementContext;
      _selectedSourceTrace = const BrowserSourceTraceContext(
        status: 'available',
        method: BrowserSourceTraceMethod.flutterInspector,
        confidence: BrowserSourceTraceConfidence.low,
        statusMessage:
            'Flutter web iframe selected by overlay; DOM injection is unavailable in web builds.',
      );
      _statusText = 'Flutter preview point selected';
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
            key: _previewKey,
            children: [
              Positioned.fill(child: WebViewWidget(controller: _controller)),
              if (kIsWeb && _inspectEnabled)
                Positioned.fill(
                  child: GestureDetector(
                    behavior: HitTestBehavior.opaque,
                    onTapDown: _handleWebInspectTap,
                    child: DecoratedBox(
                      decoration: BoxDecoration(
                        color: context.tcPalette.selectedFill,
                        border:
                            Border.all(color: context.tcPalette.selectedBorder),
                      ),
                      child: Align(
                        alignment: Alignment.topCenter,
                        child: Container(
                          margin: const EdgeInsets.only(top: 10),
                          padding: const EdgeInsets.symmetric(
                            horizontal: 10,
                            vertical: 6,
                          ),
                          decoration: BoxDecoration(
                            color: context.tcPalette.surface
                                .withValues(alpha: 0.92),
                            borderRadius: BorderRadius.circular(999),
                            border: Border.all(color: context.tcPalette.line),
                          ),
                          child: Text(
                            'Click a point in the Flutter preview to inspect',
                            style: TextStyle(
                              color: context.tcPalette.text,
                              fontSize: 11,
                              fontWeight: tcAppFontWeight,
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              if (_selectedElement != null)
                _BrowserInspectorDetailsCard(elementContext: _selectedElement!),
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
        Icon(Icons.description_outlined,
            size: 16, color: context.tcPalette.text),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            tab.reviewPath,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.text,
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
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Text(
          'No tabs open. Use + to reopen Todo or Review.',
          textAlign: TextAlign.center,
          style: TextStyle(color: context.tcPalette.muted, height: 1.35),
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
              style: TextStyle(color: context.tcPalette.muted),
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
      TextStyle(
        color: context.tcPalette.text,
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
                syntaxHighlighter:
                    _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette),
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
  var fenceMarker = '';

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
    final fenceStart = RegExp(r'^\s{0,3}(```|~~~)\s*([A-Za-z0-9_-]+)?\s*$')
        .firstMatch(trimmed);
    if (!inFence && fenceStart != null) {
      inFence = true;
      fenceMarker = fenceStart.group(1) ?? '';
      mermaidFence = (fenceStart.group(2) ?? '').toLowerCase() == 'mermaid';
      if (mermaidFence) {
        flushMarkdown();
      } else {
        buffer.writeln(line);
      }
      continue;
    }
    if (inFence &&
        fenceMarker.isNotEmpty &&
        RegExp(r'^\s{0,3}' + RegExp.escape(fenceMarker) + r'\s*$')
            .hasMatch(trimmed)) {
      if (mermaidFence) {
        flushMermaid();
      } else {
        buffer.writeln(line);
      }
      inFence = false;
      mermaidFence = false;
      fenceMarker = '';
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

const _mermaidDiagramBackgroundColor = Color(0xff0b1118);
const _mermaidMinHeight = 160.0;
const _mermaidPreviewMaxHeight = 420.0;
const _mermaidDefaultZoom = 1.0;
const _mermaidMinZoom = 0.5;
const _mermaidMaxZoom = 2.5;
const _mermaidZoomStep = 0.2;

class _MermaidDiagramCard extends StatefulWidget {
  const _MermaidDiagramCard({required this.source});

  final String source;

  @override
  State<_MermaidDiagramCard> createState() => _MermaidDiagramCardState();
}

class _MermaidDiagramCardState extends State<_MermaidDiagramCard> {
  var _zoom = _mermaidDefaultZoom;

  void _setZoom(double value) {
    setState(() {
      _zoom = _clampMermaidZoom(value);
    });
  }

  void _openFullscreen(
      _MermaidRenderSource renderSource, _MermaidDiagram diagram) {
    unawaited(
      showDialog<void>(
        context: context,
        builder: (context) => _MermaidDiagramFullscreen(
          renderSource: renderSource,
          diagram: diagram,
          initialZoom: _zoom,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final renderSource = _mermaidRenderSource(widget.source);
    final diagram = _parseMermaidDiagram(renderSource.source);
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
              Icon(Icons.account_tree_outlined,
                  size: 16, color: context.tcPalette.text),
              const SizedBox(width: 8),
              Text(
                'Mermaid diagram',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 12,
                  fontWeight: tcConversationFontWeight,
                ),
              ),
              if (renderSource.normalized) ...[
                const SizedBox(width: 8),
                Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                  decoration: BoxDecoration(
                    color: const Color(0x187dd3fc),
                    borderRadius: BorderRadius.circular(999),
                    border: Border.all(color: const Color(0x337dd3fc)),
                  ),
                  child: Text(
                    'normalized',
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 10,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
              ],
            ],
          ),
          const SizedBox(height: 8),
          _MermaidDiagramToolbar(
            zoom: _zoom,
            keyPrefix: 'mermaid-diagram',
            onZoomOut: () => _setZoom(_zoom - _mermaidZoomStep),
            onZoomIn: () => _setZoom(_zoom + _mermaidZoomStep),
            onResetZoom: () => _setZoom(_mermaidDefaultZoom),
            onFullscreen: () => _openFullscreen(renderSource, diagram),
          ),
          const SizedBox(height: 12),
          ClipRRect(
            borderRadius: BorderRadius.circular(8),
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 160),
              curve: Curves.easeOutCubic,
              constraints: const BoxConstraints(
                minHeight: _mermaidMinHeight,
                maxHeight: _mermaidPreviewMaxHeight,
              ),
              decoration: BoxDecoration(
                color: _mermaidDiagramBackgroundColor,
                border: Border.all(color: const Color(0x553b4352)),
              ),
              child: Padding(
                padding: const EdgeInsets.all(10),
                child: _MermaidDiagramView(
                  diagram: diagram,
                  zoom: _zoom,
                ),
              ),
            ),
          ),
          const SizedBox(height: 10),
          Theme(
            data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
            child: ExpansionTile(
              tilePadding: EdgeInsets.zero,
              childrenPadding: EdgeInsets.zero,
              iconColor: tcMuted,
              collapsedIconColor: tcMuted,
              title: Text(
                'Source',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
              ),
              children: [
                Align(
                  alignment: Alignment.centerLeft,
                  child: SelectableText(
                    widget.source,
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

class _MermaidDiagramToolbar extends StatelessWidget {
  const _MermaidDiagramToolbar({
    required this.zoom,
    required this.keyPrefix,
    required this.onZoomOut,
    required this.onZoomIn,
    required this.onResetZoom,
    required this.onFullscreen,
    this.fullscreen = false,
  });

  final double zoom;
  final String keyPrefix;
  final VoidCallback onZoomOut;
  final VoidCallback onZoomIn;
  final VoidCallback onResetZoom;
  final VoidCallback onFullscreen;
  final bool fullscreen;

  @override
  Widget build(BuildContext context) {
    final canZoomOut = zoom > _mermaidMinZoom + 0.01;
    final canZoomIn = zoom < _mermaidMaxZoom - 0.01;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _MermaidToolbarButton(
          buttonKey: ValueKey('$keyPrefix-zoom-out'),
          icon: Icons.zoom_out,
          tooltip: 'Zoom out',
          onPressed: canZoomOut ? onZoomOut : null,
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 2),
          child: TextButton(
            key: ValueKey('$keyPrefix-zoom-reset'),
            onPressed: onResetZoom,
            style: TextButton.styleFrom(
              minimumSize: const Size(40, 28),
              padding: const EdgeInsets.symmetric(horizontal: 8),
              foregroundColor: context.tcPalette.muted,
              textStyle: const TextStyle(
                fontSize: 11,
                fontWeight: tcAppFontWeight,
              ),
            ),
            child: Text('${(zoom * 100).round()}%'),
          ),
        ),
        _MermaidToolbarButton(
          buttonKey: ValueKey('$keyPrefix-zoom-in'),
          icon: Icons.zoom_in,
          tooltip: 'Zoom in',
          onPressed: canZoomIn ? onZoomIn : null,
        ),
        const SizedBox(width: 4),
        _MermaidToolbarButton(
          buttonKey: ValueKey('$keyPrefix-fullscreen'),
          icon: fullscreen ? Icons.close_fullscreen : Icons.open_in_full,
          tooltip: fullscreen ? 'Exit full screen' : 'Full screen',
          onPressed: onFullscreen,
        ),
      ],
    );
  }
}

class _MermaidToolbarButton extends StatelessWidget {
  const _MermaidToolbarButton({
    required this.buttonKey,
    required this.icon,
    required this.tooltip,
    required this.onPressed,
  });

  final Key buttonKey;
  final IconData icon;
  final String tooltip;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null;
    return Tooltip(
      message: tooltip,
      child: GestureDetector(
        key: buttonKey,
        behavior: HitTestBehavior.opaque,
        onTap: onPressed,
        child: SizedBox(
          width: 30,
          height: 30,
          child: Icon(
            icon,
            size: 18,
            color: enabled ? tcMuted : const Color(0x664b5563),
          ),
        ),
      ),
    );
  }
}

class _MermaidDiagramFullscreen extends StatefulWidget {
  const _MermaidDiagramFullscreen({
    required this.renderSource,
    required this.diagram,
    required this.initialZoom,
  });

  final _MermaidRenderSource renderSource;
  final _MermaidDiagram diagram;
  final double initialZoom;

  @override
  State<_MermaidDiagramFullscreen> createState() =>
      _MermaidDiagramFullscreenState();
}

class _MermaidDiagramFullscreenState extends State<_MermaidDiagramFullscreen> {
  late double _zoom;

  @override
  void initState() {
    super.initState();
    _zoom = _clampMermaidZoom(widget.initialZoom);
  }

  void _setZoom(double value) {
    setState(() {
      _zoom = _clampMermaidZoom(value);
    });
  }

  @override
  Widget build(BuildContext context) {
    return Dialog.fullscreen(
      key: const ValueKey('mermaid-diagram-fullscreen-dialog'),
      backgroundColor: const Color(0xff0b1118),
      child: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(
              padding: const EdgeInsets.fromLTRB(16, 10, 12, 10),
              decoration: const BoxDecoration(
                color: Color(0xff11151d),
                border: Border(bottom: BorderSide(color: Color(0x553b4352))),
              ),
              child: Row(
                children: [
                  Icon(
                    Icons.account_tree_outlined,
                    size: 17,
                    color: context.tcPalette.text,
                  ),
                  const SizedBox(width: 8),
                  Text(
                    'Mermaid diagram',
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 13,
                      fontWeight: tcConversationFontWeight,
                    ),
                  ),
                  if (widget.renderSource.normalized) ...[
                    const SizedBox(width: 8),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 6,
                        vertical: 2,
                      ),
                      decoration: BoxDecoration(
                        color: const Color(0x187dd3fc),
                        borderRadius: BorderRadius.circular(999),
                        border: Border.all(color: const Color(0x337dd3fc)),
                      ),
                      child: Text(
                        'normalized',
                        style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: 10,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                    ),
                  ],
                  const Spacer(),
                  _MermaidDiagramToolbar(
                    zoom: _zoom,
                    keyPrefix: 'mermaid-fullscreen',
                    fullscreen: true,
                    onZoomOut: () => _setZoom(_zoom - _mermaidZoomStep),
                    onZoomIn: () => _setZoom(_zoom + _mermaidZoomStep),
                    onResetZoom: () => _setZoom(_mermaidDefaultZoom),
                    onFullscreen: () => Navigator.of(context).maybePop(),
                  ),
                ],
              ),
            ),
            Expanded(
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: _mermaidDiagramBackgroundColor,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: const Color(0x553b4352)),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(12),
                    child: _MermaidDiagramView(
                      diagram: widget.diagram,
                      zoom: _zoom,
                    ),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

double _clampMermaidZoom(double value) {
  return value.clamp(_mermaidMinZoom, _mermaidMaxZoom).toDouble();
}

class _MermaidDiagram {
  const _MermaidDiagram({
    required this.title,
    required this.nodes,
    required this.edges,
    this.direction = 'TD',
    this.sequence = false,
  });

  final String title;
  final List<_MermaidNode> nodes;
  final List<_MermaidEdge> edges;
  final String direction;
  final bool sequence;

  bool get horizontal => direction == 'LR' || direction == 'RL';
  bool get reversed => direction == 'RL' || direction == 'BT';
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
    final trimmed = line.trim();
    return trimmed.isNotEmpty &&
        !trimmed.startsWith('%%') &&
        !trimmed.startsWith('subgraph ') &&
        !trimmed.startsWith('classDef ') &&
        !trimmed.startsWith('class ') &&
        !trimmed.startsWith('style ') &&
        !trimmed.startsWith('linkStyle ') &&
        !trimmed.startsWith('click ') &&
        trimmed != 'end';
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
        RegExp(r'^(?:participant|actor)\s+(\S+)(?:\s+as\s+(.+))?$')
            .firstMatch(line);
    if (participant != null) {
      final id = _cleanMermaidSequenceParticipantId(participant.group(1)!);
      labels[id] = _cleanMermaidLabel(participant.group(2) ?? id);
      continue;
    }
    final edge = RegExp(r'^(\S+)\s*[-.=]+(?:>>|>|x|\))?[+-]?\s*(\S+):\s*(.+)$')
        .firstMatch(line);
    if (edge != null) {
      final from = _cleanMermaidSequenceParticipantId(edge.group(1)!);
      final to = _cleanMermaidSequenceParticipantId(edge.group(2)!);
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

String _cleanMermaidSequenceParticipantId(String value) {
  return value.trim().replaceAll(RegExp(r'^[+-]+|[+-]+$'), '');
}

_MermaidDiagram _parseMermaidFlowchart(List<String> lines) {
  final labels = <String, String>{};
  final edges = <_MermaidEdge>[];
  final direction = _mermaidFlowchartDirection(lines);
  final body = lines.skip(
    lines.isNotEmpty &&
            (lines.first.startsWith('flowchart') ||
                lines.first.startsWith('graph'))
        ? 1
        : 0,
  );
  for (final line in body) {
    final edge = RegExp(
      r'^(.+?)\s*(?:--(?:\s*\|(.+?)\|\s*)?>|--\s+(.+?)\s+-->|---|==>|-.->)\s*(.+)$',
    ).firstMatch(line);
    if (edge == null) {
      _collectMermaidNode(line, labels);
      continue;
    }
    final fromExpr = edge.group(1)!.trim();
    final toExpr = edge.group(4)!.trim();
    final from = _collectMermaidNode(fromExpr, labels);
    final to = _collectMermaidNode(toExpr, labels);
    final label = edge.group(2) ?? edge.group(3) ?? '';
    if (from.isNotEmpty && to.isNotEmpty) {
      edges.add(_MermaidEdge(from, to, _cleanMermaidLabel(label)));
    }
  }
  return _MermaidDiagram(
    title: 'Flowchart diagram',
    direction: direction,
    nodes: [
      for (final entry in labels.entries) _MermaidNode(entry.key, entry.value),
    ],
    edges: edges,
  );
}

String _mermaidFlowchartDirection(List<String> lines) {
  if (lines.isEmpty) {
    return 'TD';
  }
  final match =
      RegExp(r'^(?:flowchart|graph)\s+([A-Za-z]{2})\b').firstMatch(lines.first);
  final direction = (match?.group(1) ?? 'TD').toUpperCase();
  return switch (direction) {
    'LR' || 'RL' || 'TD' || 'TB' || 'BT' => direction,
    _ => 'TD',
  };
}

String _collectMermaidNode(String expression, Map<String, String> labels) {
  final text = expression.trim();
  if (text.isEmpty) {
    return '';
  }
  final idMatch = RegExp(r'^([A-Za-z_][\w-]*)').firstMatch(text);
  if (idMatch == null) {
    final id = text.split(RegExp(r'\s+')).first;
    labels.putIfAbsent(id, () => _cleanMermaidLabel(id));
    return id;
  }
  final id = idMatch.group(1)!;
  final rest = text.substring(id.length).trim();
  final label = _mermaidInlineNodeLabel(rest);
  labels.putIfAbsent(id, () => _cleanMermaidLabel(label ?? id));
  return id;
}

String? _mermaidInlineNodeLabel(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return null;
  }
  final patterns = [
    RegExp(r'^\[\[(.+)\]\]$'),
    RegExp(r'^\[\((.+)\)\]$'),
    RegExp(r'^\[/(.+)/\]$'),
    RegExp(r'^\[\\(.+)\\\]$'),
    RegExp(r'^\[(.+)\]$'),
    RegExp(r'^\(\((.+)\)\)$'),
    RegExp(r'^\((.+)\)$'),
    RegExp(r'^\{\{(.+)\}\}$'),
    RegExp(r'^\{(.+)\}$'),
  ];
  for (final pattern in patterns) {
    final match = pattern.firstMatch(trimmed);
    if (match != null) {
      return match.group(1);
    }
  }
  return null;
}

String _cleanMermaidLabel(String value) {
  return value
      .trim()
      .replaceAll(RegExp(r'^["`]|["`]$'), '')
      .replaceAll(r'\n', ' ')
      .replaceAll('<br/>', ' ')
      .replaceAll('<br>', ' ')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
}

class _MermaidDiagramView extends StatelessWidget {
  const _MermaidDiagramView({
    required this.diagram,
    this.zoom = _mermaidDefaultZoom,
  });

  final _MermaidDiagram diagram;
  final double zoom;

  @override
  Widget build(BuildContext context) {
    if (diagram.nodes.isEmpty) {
      return const _MermaidRenderStatus(
        error:
            'Diagram has no parsed nodes. Open Source to inspect the Mermaid text.',
      );
    }
    return _MermaidTwoAxisScrollView(
      child: diagram.sequence
          ? _SequenceDiagramView(
              diagram: diagram,
              zoom: zoom,
            )
          : _FlowchartDiagramView(
              diagram: diagram,
              zoom: zoom,
            ),
    );
  }
}

class _MermaidTwoAxisScrollView extends StatefulWidget {
  const _MermaidTwoAxisScrollView({required this.child});

  final Widget child;

  @override
  State<_MermaidTwoAxisScrollView> createState() =>
      _MermaidTwoAxisScrollViewState();
}

class _MermaidTwoAxisScrollViewState extends State<_MermaidTwoAxisScrollView> {
  final _horizontalController = ScrollController();
  final _verticalController = ScrollController();

  @override
  void dispose() {
    _horizontalController.dispose();
    _verticalController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scrollbar(
      controller: _verticalController,
      thumbVisibility: true,
      notificationPredicate: (notification) =>
          notification.metrics.axis == Axis.vertical,
      child: SingleChildScrollView(
        key: const ValueKey('mermaid-diagram-vertical-scroll'),
        controller: _verticalController,
        child: Scrollbar(
          controller: _horizontalController,
          thumbVisibility: true,
          notificationPredicate: (notification) =>
              notification.metrics.axis == Axis.horizontal,
          child: SingleChildScrollView(
            key: const ValueKey('mermaid-diagram-horizontal-scroll'),
            controller: _horizontalController,
            scrollDirection: Axis.horizontal,
            child: widget.child,
          ),
        ),
      ),
    );
  }
}

class _FlowchartDiagramView extends StatelessWidget {
  const _FlowchartDiagramView({
    required this.diagram,
    required this.zoom,
  });

  final _MermaidDiagram diagram;
  final double zoom;

  @override
  Widget build(BuildContext context) {
    final layout = _layoutMermaidFlowchart(diagram);
    return _ScaledMermaidCanvas(
      canvasKey: const ValueKey('mermaid-flowchart-graph'),
      size: layout.size,
      zoom: zoom,
      child: Stack(
        children: [
          Positioned.fill(
            child: CustomPaint(
              painter: _FlowchartEdgePainter(
                diagram: diagram,
                layout: layout,
              ),
            ),
          ),
          for (final edge in diagram.edges)
            if (edge.label.trim().isNotEmpty)
              if (_mermaidEdgeLabelCenter(layout, edge) case final center?)
                Positioned(
                  left: center.dx - 66,
                  top: center.dy - 13,
                  width: 132,
                  child: _MermaidEdgeLabelBadge(label: edge.label),
                ),
          for (final node in diagram.nodes)
            if (layout.nodeRects[node.id] case final rect?)
              Positioned.fromRect(
                rect: rect,
                child: _MermaidGraphNodeBlock(node: node),
              ),
        ],
      ),
    );
  }
}

class _ScaledMermaidCanvas extends StatelessWidget {
  const _ScaledMermaidCanvas({
    required this.canvasKey,
    required this.size,
    required this.zoom,
    required this.child,
  });

  final Key canvasKey;
  final Size size;
  final double zoom;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final scale = _clampMermaidZoom(zoom);
    return SizedBox(
      key: canvasKey,
      width: size.width * scale,
      height: size.height * scale,
      child: Transform.scale(
        scale: scale,
        alignment: Alignment.topLeft,
        child: SizedBox(
          width: size.width,
          height: size.height,
          child: child,
        ),
      ),
    );
  }
}

class _FlowchartGraphLayout {
  const _FlowchartGraphLayout({
    required this.size,
    required this.nodeRects,
    required this.horizontal,
  });

  final Size size;
  final Map<String, Rect> nodeRects;
  final bool horizontal;
}

const _mermaidNodeWidth = 176.0;
const _mermaidNodeHeight = 58.0;
const _mermaidCanvasMargin = 18.0;
const _mermaidLaneGap = 28.0;
const _mermaidLevelGap = 86.0;

_FlowchartGraphLayout _layoutMermaidFlowchart(_MermaidDiagram diagram) {
  final levels = _mermaidFlowchartLevels(diagram);
  final maxLevel = levels.values.fold<int>(0, math.max);
  final groups = List.generate(maxLevel + 1, (_) => <_MermaidNode>[]);
  for (final node in diagram.nodes) {
    final level = levels[node.id] ?? 0;
    groups[level.clamp(0, maxLevel)].add(node);
  }
  final orderedGroups = diagram.reversed ? groups.reversed.toList() : groups;
  final maxLaneCount = orderedGroups.fold<int>(
    1,
    (value, group) => math.max(value, group.length),
  );
  final levelCount = math.max(1, orderedGroups.length);
  final nodeRects = <String, Rect>{};

  if (diagram.horizontal) {
    final width = math.max(
      _mermaidNodeWidth + (_mermaidCanvasMargin * 2),
      (_mermaidCanvasMargin * 2) +
          (levelCount * _mermaidNodeWidth) +
          ((levelCount - 1) * _mermaidLevelGap),
    );
    final height = math.max(
      _mermaidMinHeight,
      (_mermaidCanvasMargin * 2) +
          (maxLaneCount * _mermaidNodeHeight) +
          ((maxLaneCount - 1) * _mermaidLaneGap),
    );
    for (var level = 0; level < orderedGroups.length; level += 1) {
      final group = orderedGroups[level];
      final groupHeight = (group.length * _mermaidNodeHeight) +
          (math.max(0, group.length - 1) * _mermaidLaneGap);
      final startY = (height - groupHeight) / 2;
      for (var index = 0; index < group.length; index += 1) {
        final x = _mermaidCanvasMargin +
            level * (_mermaidNodeWidth + _mermaidLevelGap);
        final y = startY + index * (_mermaidNodeHeight + _mermaidLaneGap);
        nodeRects[group[index].id] =
            Rect.fromLTWH(x, y, _mermaidNodeWidth, _mermaidNodeHeight);
      }
    }
    return _FlowchartGraphLayout(
      size: Size(width, height),
      nodeRects: nodeRects,
      horizontal: true,
    );
  }

  final width = math.max(
    _mermaidNodeWidth + (_mermaidCanvasMargin * 2),
    (_mermaidCanvasMargin * 2) +
        (maxLaneCount * _mermaidNodeWidth) +
        ((maxLaneCount - 1) * _mermaidLaneGap),
  );
  final height = math.max(
    _mermaidMinHeight,
    (_mermaidCanvasMargin * 2) +
        (levelCount * _mermaidNodeHeight) +
        ((levelCount - 1) * _mermaidLevelGap),
  );
  for (var level = 0; level < orderedGroups.length; level += 1) {
    final group = orderedGroups[level];
    final groupWidth = (group.length * _mermaidNodeWidth) +
        (math.max(0, group.length - 1) * _mermaidLaneGap);
    final startX = (width - groupWidth) / 2;
    for (var index = 0; index < group.length; index += 1) {
      final x = startX + index * (_mermaidNodeWidth + _mermaidLaneGap);
      final y = _mermaidCanvasMargin +
          level * (_mermaidNodeHeight + _mermaidLevelGap);
      nodeRects[group[index].id] =
          Rect.fromLTWH(x, y, _mermaidNodeWidth, _mermaidNodeHeight);
    }
  }
  return _FlowchartGraphLayout(
    size: Size(width, height),
    nodeRects: nodeRects,
    horizontal: false,
  );
}

Map<String, int> _mermaidFlowchartLevels(_MermaidDiagram diagram) {
  final nodeIds = diagram.nodes.map((node) => node.id).toList(growable: false);
  final knownIds = nodeIds.toSet();
  final incoming = {for (final id in nodeIds) id: 0};
  final outgoing = {for (final id in nodeIds) id: <String>[]};
  for (final edge in diagram.edges) {
    if (!knownIds.contains(edge.from) || !knownIds.contains(edge.to)) {
      continue;
    }
    outgoing[edge.from]!.add(edge.to);
    incoming[edge.to] = (incoming[edge.to] ?? 0) + 1;
  }
  final levels = <String, int>{};
  void visit(String id, int level, Set<String> path) {
    if (path.contains(id)) {
      return;
    }
    final current = levels[id];
    if (current != null && current >= level) {
      return;
    }
    levels[id] = level;
    final nextPath = {...path, id};
    for (final to in outgoing[id] ?? const <String>[]) {
      visit(to, level + 1, nextPath);
    }
  }

  final roots =
      nodeIds.where((id) => (incoming[id] ?? 0) == 0).toList(growable: false);
  for (final root
      in roots.isEmpty && nodeIds.isNotEmpty ? [nodeIds.first] : roots) {
    visit(root, 0, const <String>{});
  }
  for (final id in nodeIds) {
    levels.putIfAbsent(id, () => 0);
  }
  return levels;
}

Offset? _mermaidEdgeLabelCenter(
  _FlowchartGraphLayout layout,
  _MermaidEdge edge,
) {
  final from = layout.nodeRects[edge.from];
  final to = layout.nodeRects[edge.to];
  if (from == null || to == null) {
    return null;
  }
  final anchors = _mermaidEdgeAnchors(from, to, layout.horizontal);
  return Offset(
    (anchors.start.dx + anchors.end.dx) / 2,
    (anchors.start.dy + anchors.end.dy) / 2,
  );
}

class _MermaidGraphNodeBlock extends StatelessWidget {
  const _MermaidGraphNodeBlock({required this.node});

  final _MermaidNode node;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: node.label,
      child: Container(
        key: ValueKey('mermaid-flowchart-node-${node.id}'),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(
          color: const Color(0xff172033),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: const Color(0xcc7dd3fc)),
          boxShadow: const [
            BoxShadow(
              color: Color(0x33000000),
              blurRadius: 10,
              offset: Offset(0, 4),
            ),
          ],
        ),
        alignment: Alignment.center,
        child: Text(
          node.label,
          maxLines: 3,
          overflow: TextOverflow.ellipsis,
          textAlign: TextAlign.center,
          style: TextStyle(
            color: context.tcPalette.conversationText,
            fontSize: 12,
            height: 1.22,
            fontWeight: tcConversationFontWeight,
          ),
        ),
      ),
    );
  }
}

class _MermaidEdgeLabelBadge extends StatelessWidget {
  const _MermaidEdgeLabelBadge({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
        decoration: BoxDecoration(
          color: _mermaidDiagramBackgroundColor,
          borderRadius: BorderRadius.circular(6),
          border:
              Border.all(color: context.tcPalette.line.withValues(alpha: 0.75)),
        ),
        child: Text(
          label,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          textAlign: TextAlign.center,
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: 11,
            height: 1.1,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

class _FlowchartEdgePainter extends CustomPainter {
  const _FlowchartEdgePainter({
    required this.diagram,
    required this.layout,
  });

  final _MermaidDiagram diagram;
  final _FlowchartGraphLayout layout;

  @override
  void paint(Canvas canvas, Size size) {
    final linePaint = Paint()
      ..color = const Color(0xff4b5563).withValues(alpha: 0.82)
      ..strokeWidth = 1.6
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round;
    for (final edge in diagram.edges) {
      final from = layout.nodeRects[edge.from];
      final to = layout.nodeRects[edge.to];
      if (from == null || to == null) {
        continue;
      }
      final anchors = _mermaidEdgeAnchors(from, to, layout.horizontal);
      final path =
          _mermaidEdgePath(anchors.start, anchors.end, anchors.horizontal);
      canvas.drawPath(path, linePaint);
      _drawMermaidArrowHead(canvas, anchors.start, anchors.end, linePaint);
    }
  }

  @override
  bool shouldRepaint(covariant _FlowchartEdgePainter oldDelegate) {
    return oldDelegate.diagram != diagram || oldDelegate.layout != layout;
  }
}

class _MermaidEdgeAnchors {
  const _MermaidEdgeAnchors({
    required this.start,
    required this.end,
    required this.horizontal,
  });

  final Offset start;
  final Offset end;
  final bool horizontal;
}

_MermaidEdgeAnchors _mermaidEdgeAnchors(
  Rect from,
  Rect to,
  bool preferHorizontal,
) {
  final sameRank = preferHorizontal
      ? (from.center.dx - to.center.dx).abs() < 1
      : (from.center.dy - to.center.dy).abs() < 1;
  final horizontal = preferHorizontal || sameRank;
  if (horizontal) {
    final forward = to.center.dx >= from.center.dx;
    return _MermaidEdgeAnchors(
      start: forward
          ? Offset(from.right, from.center.dy)
          : Offset(from.left, from.center.dy),
      end: forward
          ? Offset(to.left, to.center.dy)
          : Offset(to.right, to.center.dy),
      horizontal: true,
    );
  }
  final forward = to.center.dy >= from.center.dy;
  return _MermaidEdgeAnchors(
    start: forward
        ? Offset(from.center.dx, from.bottom)
        : Offset(from.center.dx, from.top),
    end: forward
        ? Offset(to.center.dx, to.top)
        : Offset(to.center.dx, to.bottom),
    horizontal: false,
  );
}

Path _mermaidEdgePath(Offset start, Offset end, bool horizontal) {
  final path = Path()..moveTo(start.dx, start.dy);
  if (horizontal) {
    final midX = (start.dx + end.dx) / 2;
    path.cubicTo(midX, start.dy, midX, end.dy, end.dx, end.dy);
  } else {
    final midY = (start.dy + end.dy) / 2;
    path.cubicTo(start.dx, midY, end.dx, midY, end.dx, end.dy);
  }
  return path;
}

void _drawMermaidArrowHead(
  Canvas canvas,
  Offset start,
  Offset end,
  Paint paint,
) {
  final angle = math.atan2(end.dy - start.dy, end.dx - start.dx);
  const arrowSize = 7.0;
  final path = Path()
    ..moveTo(end.dx, end.dy)
    ..lineTo(
      end.dx - arrowSize * math.cos(angle - math.pi / 6),
      end.dy - arrowSize * math.sin(angle - math.pi / 6),
    )
    ..moveTo(end.dx, end.dy)
    ..lineTo(
      end.dx - arrowSize * math.cos(angle + math.pi / 6),
      end.dy - arrowSize * math.sin(angle + math.pi / 6),
    );
  canvas.drawPath(path, paint);
}

class _SequenceDiagramView extends StatelessWidget {
  const _SequenceDiagramView({
    required this.diagram,
    required this.zoom,
  });

  final _MermaidDiagram diagram;
  final double zoom;

  @override
  Widget build(BuildContext context) {
    final layout = _layoutMermaidSequence(diagram);
    return _ScaledMermaidCanvas(
      canvasKey: const ValueKey('mermaid-sequence-diagram'),
      size: layout.size,
      zoom: zoom,
      child: Stack(
        children: [
          Positioned.fill(
            child: CustomPaint(
              painter: _SequenceDiagramPainter(
                diagram: diagram,
                layout: layout,
              ),
            ),
          ),
          for (final node in diagram.nodes)
            if (layout.participantRects[node.id] case final rect?)
              Positioned.fromRect(
                rect: rect,
                child: _MermaidSequenceParticipantBlock(node: node),
              ),
          for (var index = 0; index < diagram.edges.length; index += 1)
            if (_mermaidSequenceMessageRect(
              layout,
              diagram.edges[index],
              index,
            )
                case final rect?)
              Positioned.fromRect(
                rect: rect,
                child: _MermaidSequenceMessageBadge(
                  label: diagram.edges[index].label,
                ),
              ),
        ],
      ),
    );
  }
}

class _SequenceDiagramLayout {
  const _SequenceDiagramLayout({
    required this.size,
    required this.participantRects,
    required this.lifelineX,
  });

  final Size size;
  final Map<String, Rect> participantRects;
  final Map<String, double> lifelineX;
}

const _sequenceParticipantWidth = 154.0;
const _sequenceParticipantHeight = 48.0;
const _sequenceParticipantGap = 64.0;
const _sequenceCanvasMargin = 18.0;
const _sequenceHeaderTop = 10.0;
const _sequenceLifelineTop = 64.0;
const _sequenceMessageStartY = 96.0;
const _sequenceMessageRowGap = 58.0;
const _sequenceMessageBadgeWidth = 184.0;
const _sequenceMessageBadgeHeight = 28.0;

_SequenceDiagramLayout _layoutMermaidSequence(_MermaidDiagram diagram) {
  final participantCount = math.max(1, diagram.nodes.length);
  final width = math.max(
    _sequenceParticipantWidth + (_sequenceCanvasMargin * 2),
    (_sequenceCanvasMargin * 2) +
        (participantCount * _sequenceParticipantWidth) +
        ((participantCount - 1) * _sequenceParticipantGap),
  );
  final messageRows = math.max(1, diagram.edges.length);
  final height = math.max(
    _mermaidMinHeight,
    _sequenceMessageStartY +
        (messageRows * _sequenceMessageRowGap) +
        _sequenceCanvasMargin,
  );
  final participantRects = <String, Rect>{};
  final lifelineX = <String, double>{};
  for (var index = 0; index < diagram.nodes.length; index += 1) {
    final node = diagram.nodes[index];
    final left = _sequenceCanvasMargin +
        index * (_sequenceParticipantWidth + _sequenceParticipantGap);
    final rect = Rect.fromLTWH(
      left,
      _sequenceHeaderTop,
      _sequenceParticipantWidth,
      _sequenceParticipantHeight,
    );
    participantRects[node.id] = rect;
    lifelineX[node.id] = rect.center.dx;
  }
  return _SequenceDiagramLayout(
    size: Size(width, height),
    participantRects: participantRects,
    lifelineX: lifelineX,
  );
}

Rect? _mermaidSequenceMessageRect(
  _SequenceDiagramLayout layout,
  _MermaidEdge edge,
  int index,
) {
  final fromX = layout.lifelineX[edge.from];
  final toX = layout.lifelineX[edge.to];
  if (fromX == null || toX == null) {
    return null;
  }
  final y = _sequenceMessageStartY + index * _sequenceMessageRowGap;
  final centerX = fromX == toX ? fromX + 54 : (fromX + toX) / 2;
  final left = (centerX - (_sequenceMessageBadgeWidth / 2)).clamp(
    _sequenceCanvasMargin,
    layout.size.width - _sequenceCanvasMargin - _sequenceMessageBadgeWidth,
  );
  return Rect.fromLTWH(
    left.toDouble(),
    y - 24,
    _sequenceMessageBadgeWidth,
    _sequenceMessageBadgeHeight,
  );
}

class _MermaidSequenceParticipantBlock extends StatelessWidget {
  const _MermaidSequenceParticipantBlock({required this.node});

  final _MermaidNode node;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: node.label,
      child: Container(
        key: ValueKey('mermaid-sequence-participant-${node.id}'),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(
          color: const Color(0xff172033),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: const Color(0xcc7dd3fc)),
        ),
        alignment: Alignment.center,
        child: Text(
          node.label,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          textAlign: TextAlign.center,
          style: TextStyle(
            color: context.tcPalette.conversationText,
            fontSize: 12,
            height: 1.18,
            fontWeight: tcConversationFontWeight,
          ),
        ),
      ),
    );
  }
}

class _MermaidSequenceMessageBadge extends StatelessWidget {
  const _MermaidSequenceMessageBadge({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 4),
        decoration: BoxDecoration(
          color: _mermaidDiagramBackgroundColor,
          borderRadius: BorderRadius.circular(7),
          border: Border.all(color: const Color(0x553b4352)),
        ),
        child: Text(
          label,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          textAlign: TextAlign.center,
          style: TextStyle(
            color: context.tcPalette.conversationText,
            fontSize: 11,
            height: 1.1,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

class _SequenceDiagramPainter extends CustomPainter {
  const _SequenceDiagramPainter({
    required this.diagram,
    required this.layout,
  });

  final _MermaidDiagram diagram;
  final _SequenceDiagramLayout layout;

  @override
  void paint(Canvas canvas, Size size) {
    final lifelinePaint = Paint()
      ..color = const Color(0x667dd3fc)
      ..strokeWidth = 1
      ..style = PaintingStyle.stroke;
    for (final x in layout.lifelineX.values) {
      _drawDashedVerticalLine(
        canvas,
        x,
        _sequenceLifelineTop,
        size.height - _sequenceCanvasMargin,
        lifelinePaint,
      );
    }

    final messagePaint = Paint()
      ..color = const Color(0xff4b5563).withValues(alpha: 0.86)
      ..strokeWidth = 1.6
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round;
    for (var index = 0; index < diagram.edges.length; index += 1) {
      final edge = diagram.edges[index];
      final fromX = layout.lifelineX[edge.from];
      final toX = layout.lifelineX[edge.to];
      if (fromX == null || toX == null) {
        continue;
      }
      final y = _sequenceMessageStartY + index * _sequenceMessageRowGap;
      if (fromX == toX) {
        final loopRight =
            math.min(fromX + 56, size.width - _sequenceCanvasMargin);
        final path = Path()
          ..moveTo(fromX, y)
          ..lineTo(loopRight, y)
          ..lineTo(loopRight, y + 24)
          ..lineTo(fromX, y + 24);
        canvas.drawPath(path, messagePaint);
        _drawMermaidArrowHead(
          canvas,
          Offset(loopRight, y + 24),
          Offset(fromX, y + 24),
          messagePaint,
        );
      } else {
        final start = Offset(fromX, y);
        final end = Offset(toX, y);
        canvas.drawLine(start, end, messagePaint);
        _drawMermaidArrowHead(canvas, start, end, messagePaint);
      }
    }
  }

  @override
  bool shouldRepaint(covariant _SequenceDiagramPainter oldDelegate) {
    return oldDelegate.diagram != diagram || oldDelegate.layout != layout;
  }
}

void _drawDashedVerticalLine(
  Canvas canvas,
  double x,
  double startY,
  double endY,
  Paint paint,
) {
  const dashHeight = 7.0;
  const dashGap = 6.0;
  var y = startY;
  while (y < endY) {
    final nextY = math.min(y + dashHeight, endY);
    canvas.drawLine(Offset(x, y), Offset(x, nextY), paint);
    y += dashHeight + dashGap;
  }
}

class _MermaidRenderStatus extends StatelessWidget {
  const _MermaidRenderStatus({required this.error});

  final String error;

  @override
  Widget build(BuildContext context) {
    final hasError = error.trim().isNotEmpty;
    return Padding(
      padding: const EdgeInsets.all(12),
      child: Align(
        alignment: Alignment.topLeft,
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (hasError)
              const Icon(Icons.error_outline, size: 16, color: tcRed)
            else
              const SizedBox(
                width: 16,
                height: 16,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                hasError ? error : 'Rendering diagram…',
                style: TextStyle(
                  color: hasError ? tcRed : tcMuted,
                  fontSize: 12,
                  height: 1.35,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _MermaidRenderSource {
  const _MermaidRenderSource({
    required this.source,
    required this.normalized,
  });

  final String source;
  final bool normalized;
}

_MermaidRenderSource _mermaidRenderSource(String source) {
  if (!_mermaidSourceLooksLikeFlowchart(source)) {
    return _MermaidRenderSource(source: source, normalized: false);
  }

  var changed = false;
  var generatedGroupIndex = 0;
  final lines = source.split('\n');
  final normalized = <String>[];
  for (final line in lines) {
    final leading = RegExp(r'^\s*').firstMatch(line)?.group(0) ?? '';
    final trimmed = line.trim();
    if (trimmed.isEmpty) {
      normalized.add(line);
      continue;
    }

    if (trimmed.startsWith('alt ')) {
      final rest = trimmed.substring(4).trim();
      if (_mermaidLooksLikeFlowchartEdge(rest)) {
        normalized.add('$leading$rest');
      } else {
        generatedGroupIndex += 1;
        final id = _mermaidGeneratedId('Alt', rest, generatedGroupIndex);
        normalized.add(
          '$leading subgraph $id["${_escapeMermaidQuotedLabel(rest)}"]',
        );
      }
      changed = true;
      continue;
    }

    final shorthandSubgraph =
        RegExp(r'^sub\s+([A-Za-z_][\w-]*)\s*$').firstMatch(trimmed);
    if (shorthandSubgraph != null) {
      final id = shorthandSubgraph.group(1)!;
      normalized
          .add('$leading subgraph $id["${_escapeMermaidQuotedLabel(id)}"]');
      changed = true;
      continue;
    }

    final generatedSubgraph =
        RegExp(r'^(Subgraph[A-Za-z0-9_-]*)\s*\[(.+)\]\s*$').firstMatch(trimmed);
    if (generatedSubgraph != null) {
      final id = generatedSubgraph.group(1)!;
      final label = generatedSubgraph.group(2)!;
      normalized.add('$leading subgraph $id[$label]');
      changed = true;
      continue;
    }

    normalized.add(line);
  }

  return _MermaidRenderSource(
    source: changed ? normalized.join('\n') : source,
    normalized: changed,
  );
}

bool _mermaidSourceLooksLikeFlowchart(String source) {
  for (final line in source.split('\n')) {
    final trimmed = line.trim();
    if (trimmed.isEmpty || trimmed.startsWith('%%')) {
      continue;
    }
    return trimmed.startsWith('flowchart') || trimmed.startsWith('graph');
  }
  return false;
}

bool _mermaidLooksLikeFlowchartEdge(String value) {
  return value.contains('-->') ||
      value.contains('---') ||
      value.contains('-.') ||
      value.contains('==>');
}

String _mermaidGeneratedId(String prefix, String label, int index) {
  final safe = label
      .replaceAll(RegExp(r'[^A-Za-z0-9_]+'), '_')
      .replaceAll(RegExp(r'^_+|_+$'), '');
  final suffix = safe.isEmpty ? index.toString() : safe;
  return '$prefix${index}_$suffix';
}

String _escapeMermaidQuotedLabel(String value) {
  return value.replaceAll('\\', r'\\').replaceAll('"', r'\"');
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
                Text(
                  'Default branch diff is not loaded yet.',
                  textAlign: TextAlign.center,
                  style:
                      TextStyle(color: context.tcPalette.muted, height: 1.35),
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
        fallbackFiles: current?.changedFiles ?? [],
        emptyLabel: 'No file changes in the latest turn.',
        showFullFileNotice: false,
        selectedArtifactPath: selectedArtifactPath,
        onRefresh: onRefresh,
      );
    }
    if (current == null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Text(
            'No assistant turn yet.',
            textAlign: TextAlign.center,
            style: TextStyle(color: context.tcPalette.muted, height: 1.35),
          ),
        ),
      );
    }
    if (!current.hasChanges) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Text(
            'No file changes in the latest turn.',
            textAlign: TextAlign.center,
            style: TextStyle(color: context.tcPalette.muted, height: 1.35),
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
              color: context.tcPalette.text,
              icon: Icons.warning_amber_outlined,
            ),
          if (baselineLabel.isNotEmpty)
            _ReviewDiffBaselineNotice(message: baselineLabel),
          Center(
            child: Padding(
              padding: const EdgeInsets.only(top: 24),
              child: Text(widget.emptyLabel,
                  style: TextStyle(color: context.tcPalette.muted)),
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
              color: context.tcPalette.text,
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
          Icon(
            Icons.account_tree_outlined,
            size: 13,
            color: context.tcPalette.muted,
          ),
          const SizedBox(width: 6),
          Expanded(
            child: Text(
              message,
              style: TextStyle(
                color: context.tcPalette.muted,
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
            color: matched ? context.tcPalette.text : context.tcPalette.muted,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              matched ? 'Reviewing $path' : 'No diff found for $path',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color:
                    matched ? context.tcPalette.text : context.tcPalette.muted,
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
                            color: widget.selected
                                ? context.tcPalette.text
                                : context.tcPalette.text,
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
                        color: context.tcPalette.muted,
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
        Expanded(
          child: Text(
            'Full file content failed to load',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.muted,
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
            child: Text(
              'Retry',
              style: TextStyle(
                color: context.tcPalette.text,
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
  const _DiffCodeBlock({
    required this.lines,
    this.transparentBackground = false,
  });

  final List<ReviewDiffLine> lines;
  final bool transparentBackground;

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
              color: transparentBackground
                  ? Colors.transparent
                  : const Color(0xff141414),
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
                          transparentBackground: transparentBackground,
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
    required this.transparentBackground,
  });

  final ReviewDiffLine line;
  final double gutterWidth;
  final bool transparentBackground;

  @override
  Widget build(BuildContext context) {
    if (line.kind == ReviewDiffLineKind.collapsed) {
      return Container(
        margin: const EdgeInsets.symmetric(vertical: 6),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
        decoration: BoxDecoration(
          color: transparentBackground
              ? Colors.transparent
              : const Color(0xff1d2025),
          borderRadius: BorderRadius.circular(6),
        ),
        child: Text(
          line.text,
          style: TextStyle(
            color: context.tcPalette.muted,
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
    final rowColor = transparentBackground
        ? Colors.transparent
        : added
            ? const Color(0x3018a058)
            : removed
                ? const Color(0x30ef4444)
                : Colors.transparent;
    final gutterColor = transparentBackground
        ? Colors.transparent
        : added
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
            color: context.tcPalette.muted,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              file.path,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color:
                    selected ? context.tcPalette.text : context.tcPalette.text,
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
    return const Color(0xff4b5563);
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
