// Extracted from review_panel.dart to keep review UI maintainable.
part of '../../main.dart';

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
    required this.AutoByTastetate,
    required this.AutoByTasteConnected,
    required this.AutoByTasteBusy,
    required this.AutoByTasteTabAvailable,
    required this.AutoByTasteTabOpen,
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
    required this.onStartAutoByTaste,
    required this.onStartTransformerAutoByTaste,
    required this.onRequestAutoByTasteMilestone,
    required this.onApproveAutoByTaste,
    required this.onRefreshAutoByTaste,
    required this.onRunPluginAction,
    required this.onCloseMarkdown,
    required this.onRefresh,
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
  final ProjectAutoByTastetate AutoByTastetate;
  final bool AutoByTasteConnected;
  final bool AutoByTasteBusy;
  final bool AutoByTasteTabAvailable;
  final bool AutoByTasteTabOpen;
  final ValueChanged<ReviewPanelMode> onModeChanged;
  final ValueChanged<ReviewDiffScope> onReviewDiffScopeChanged;
  final ValueChanged<String> onSelectMarkdown;
  final ValueChanged<String> onSelectBrowserTab;
  final ValueChanged<String> onSelectPluginTab;
  final ValueChanged<String> onCloseBrowserTab;
  final ValueChanged<String> onClosePluginTab;
  final ValueChanged<String> onRestorePluginTab;
  final ValueChanged<_BrowserPanelTab> onOpenBrowserTabExternally;
  final Future<void> Function(String prompt, BrowserElementContext context)
      onSubmitBrowserElementPrompt;
  final ValueChanged<ReviewPanelMode> onCloseMode;
  final ValueChanged<ReviewPanelMode> onRestoreMode;
  final Future<void> Function(String requirement) onStartAutoByTaste;
  final Future<void> Function(String requirement) onStartTransformerAutoByTaste;
  final Future<void> Function(String milestone) onRequestAutoByTasteMilestone;
  final Future<void> Function() onApproveAutoByTaste;
  final Future<void> Function() onRefreshAutoByTaste;
  final Future<void> Function(
    PluginSummaryItem plugin,
    PluginRightSidebarTabItem tab,
    PluginRightSidebarActionItem action,
    String input,
  ) onRunPluginAction;
  final ValueChanged<String> onCloseMarkdown;
  final Future<void> Function() onRefresh;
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
    final pluginTabs = _pluginRightSidebarTabs(plugins);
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
      gsdTabAvailable: gsdTabAvailable,
      gsdTabOpen: gsdTabOpen,
      hasPluginTabs: visiblePluginTabs.isNotEmpty,
      hasMarkdownTabs: markdownTabs.isNotEmpty,
      hasBrowserTabs: browserTabs.isNotEmpty,
      AutoByTasteTabAvailable: AutoByTasteTabAvailable,
      AutoByTasteTabOpen: AutoByTasteTabOpen,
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
        onTap: () => onModeChanged(ReviewPanelMode.settings),
        onClose: () => onCloseMode(ReviewPanelMode.settings),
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
        onTap: () => onModeChanged(ReviewPanelMode.gsd),
        onClose: () => onCloseMode(ReviewPanelMode.gsd),
      ),
      RightSidebarTabDescriptor(
        id: 'AutoByTaste',
        mode: ReviewPanelMode.AutoByTaste,
        label: 'AutoByTaste',
        icon: Icons.bolt,
        available: AutoByTasteTabAvailable,
        open: AutoByTasteTabOpen,
        selected: effectiveMode == ReviewPanelMode.AutoByTaste,
        restorable: true,
        onTap: () => onModeChanged(ReviewPanelMode.AutoByTaste),
        onClose: () => onCloseMode(ReviewPanelMode.AutoByTaste),
      ),
      for (final item in pluginTabs)
        RightSidebarTabDescriptor(
          id: item.key,
          mode: ReviewPanelMode.plugin,
          label: item.tab.title,
          icon: pluginSidebarIcon(item.tab.icon),
          available: item.plugin.enabled,
          open: openPluginTabIds.contains(item.key),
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
          selected: effectiveMode == ReviewPanelMode.browser &&
              tab.id == selectedBrowserTab?.id,
          restorable: false,
          onTap: () => onSelectBrowserTab(tab.id),
          onClose: () => onCloseBrowserTab(tab.id),
        ),
    ];
    final hasOpenTabs = hasOpenRightSidebarTabs(rightSidebarTabs);
    return Container(
      color: _sidebarBackground,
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
                ),
                const SizedBox(height: 16),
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
                      const Icon(Icons.more_horiz, size: 18, color: _muted),
                      const SizedBox(width: 12),
                      Text(
                        '${headerTotals.files} files',
                        style: const TextStyle(color: _muted, fontSize: 12),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        '+${headerTotals.added}',
                        style: const TextStyle(
                            color: _green, fontWeight: _appFontWeight),
                      ),
                      const SizedBox(width: 4),
                      Text(
                        '-${headerTotals.removed}',
                        style: const TextStyle(
                            color: _red, fontWeight: _appFontWeight),
                      ),
                    ],
                  )
                else if (effectiveMode == ReviewPanelMode.gsd)
                  const Row(
                    children: [
                      Icon(Icons.route_outlined, size: 16, color: _yellow),
                      SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          'GSD Product Builder',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: _text,
                            fontWeight: _appFontWeight,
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
                          style: TextStyle(color: _muted, fontSize: 12),
                        ),
                      ),
                    ],
                  )
                else if (effectiveMode == ReviewPanelMode.settings)
                  const Row(
                    children: [
                      Icon(Icons.settings_outlined, size: 16, color: _blue),
                      SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          'Settings',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: _text,
                            fontWeight: _appFontWeight,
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
                          style: TextStyle(color: _muted, fontSize: 12),
                        ),
                      ),
                    ],
                  )
                else if (effectiveMode == ReviewPanelMode.AutoByTaste)
                  Row(
                    children: [
                      const Icon(Icons.bolt, size: 16, color: _blue),
                      const SizedBox(width: 8),
                      const Expanded(
                        child: Text(
                          'AutoByTaste workflow',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: _text,
                            fontWeight: _appFontWeight,
                            fontSize: 14,
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          AutoByTastetate.active
                              ? AutoByTastetate.status
                              : 'inactive',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          textAlign: TextAlign.end,
                          style: const TextStyle(color: _muted, fontSize: 12),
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
          const Divider(height: 1, color: _line),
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
                                : effectiveMode == ReviewPanelMode.AutoByTaste
                                    ? AutoByTastePanel(
                                        state: AutoByTastetate,
                                        connected: AutoByTasteConnected,
                                        busy: AutoByTasteBusy,
                                        onStart: onStartAutoByTaste,
                                        onStartTransformer:
                                            onStartTransformerAutoByTaste,
                                        onRequestMilestone:
                                            onRequestAutoByTasteMilestone,
                                        onApprove: onApproveAutoByTaste,
                                        onRefresh: onRefreshAutoByTaste,
                                      )
                                    : effectiveMode == ReviewPanelMode.plugin
                                        ? selectedPluginTab == null
                                            ? const _EmptyRightPanelTabsView()
                                            : _PluginWorkflowPanel(
                                                item: selectedPluginTab,
                                                onRunAction: onRunPluginAction,
                                              )
                                        : effectiveMode ==
                                                ReviewPanelMode.browser
                                            ? selectedBrowserTab == null
                                                ? const _EmptyRightPanelTabsView()
                                                : _BrowserPanelView(
                                                    tab: selectedBrowserTab,
                                                    onOpenExternal: () =>
                                                        onOpenBrowserTabExternally(
                                                      selectedBrowserTab,
                                                    ),
                                                    onSubmitElementPrompt:
                                                        onSubmitBrowserElementPrompt,
                                                  )
                                            : selectedMarkdownTab == null
                                                ? const _EmptyRightPanelTabsView()
                                                : _MarkdownArtifactView(
                                                    tab: selectedMarkdownTab,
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
  gsd,
  markdown,
  browser,
  AutoByTaste,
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
        : _basename(target).trim();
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
    final title = _basename(reviewPath).trim();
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

class _PluginRightSidebarTabBinding {
  const _PluginRightSidebarTabBinding({
    required this.plugin,
    required this.tab,
    required this.key,
  });

  final PluginSummaryItem plugin;
  final PluginRightSidebarTabItem tab;
  final String key;
}

List<_PluginRightSidebarTabBinding> _pluginRightSidebarTabs(
  List<PluginSummaryItem> plugins,
) {
  final items = <_PluginRightSidebarTabBinding>[];
  for (final plugin in plugins) {
    if (!plugin.enabled) {
      continue;
    }
    for (final tab in plugin.ui.rightSidebarTabs) {
      items.add(
        _PluginRightSidebarTabBinding(
          plugin: plugin,
          tab: tab,
          key: pluginRightSidebarTabKey(plugin, tab),
        ),
      );
    }
  }
  return items;
}

_PluginRightSidebarTabBinding? _selectedPluginTab(
  List<_PluginRightSidebarTabBinding> tabs,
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
  required bool gsdTabAvailable,
  required bool gsdTabOpen,
  bool hasPluginTabs = false,
  required bool hasMarkdownTabs,
  required bool hasBrowserTabs,
  required bool AutoByTasteTabAvailable,
  required bool AutoByTasteTabOpen,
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
        id: 'gsd',
        mode: ReviewPanelMode.gsd,
        label: 'GSD',
        icon: Icons.route_outlined,
        available: gsdTabAvailable,
        open: gsdTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'AutoByTaste',
        mode: ReviewPanelMode.AutoByTaste,
        label: 'AutoByTaste',
        icon: Icons.bolt,
        available: AutoByTasteTabAvailable,
        open: AutoByTasteTabOpen,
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
