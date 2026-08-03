// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

enum ReviewPanelMode {
  todos,
  review,
  files,
  workforce,
  settings,
  tailscale,
  monitor,
  diagnostics,
  providerUsage,
  googleWorkspace,
  trellis,
  transcriber,
  gsd,
  markdown,
  xlsx,
  fileViewer,
  browser,
  AutoByTaste,
  plugin,
  sessions,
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

class _FileViewerArtifactTab {
  const _FileViewerArtifactTab({
    required this.reviewPath,
    required this.absolutePath,
    required this.title,
  });

  factory _FileViewerArtifactTab.fromPath({
    required String reviewPath,
    required String absolutePath,
  }) {
    final title = basenamePath(reviewPath).trim();
    return _FileViewerArtifactTab(
      reviewPath: reviewPath,
      absolutePath: absolutePath,
      title: title.isEmpty ? 'File' : title,
    );
  }

  final String reviewPath;
  final String absolutePath;
  final String title;
}

class _XlsxArtifactTab {
  const _XlsxArtifactTab({
    required this.reviewPath,
    required this.absolutePath,
    required this.title,
  });

  factory _XlsxArtifactTab.fromPath({
    required String reviewPath,
    required String absolutePath,
  }) {
    final title = basenamePath(reviewPath).trim();
    return _XlsxArtifactTab(
      reviewPath: reviewPath,
      absolutePath: absolutePath,
      title: title.isEmpty ? 'Spreadsheet' : title,
    );
  }

  final String reviewPath;
  final String absolutePath;
  final String title;
}

bool isXlsxArtifactPath(String path) {
  final lower = path.trim().toLowerCase();
  return lower.endsWith('.xlsx') ||
      lower.endsWith('.xlsm') ||
      lower.endsWith('.xls');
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

bool isDedicatedAutoByTastePluginTab(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
) {
  final pluginName = plugin.name.trim().toLowerCase();
  final tabId = tab.id.trim().toLowerCase();
  return pluginName == 'autobytaste' && tabId == 'autobytaste';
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
  return isDedicatedAutoByTastePluginTab(plugin, tab) ||
      isDedicatedTailscalePluginTab(plugin, tab);
}

List<PluginRightSidebarTabBinding> pluginRightSidebarTabs(
  List<PluginSummaryItem> plugins,
) {
  if (!tasteCodePluginsEnabled || !tasteCodePluginRightPanelEnabled) {
    return const [];
  }
  final items = <PluginRightSidebarTabBinding>[];
  for (final plugin in plugins) {
    if (!plugin.enabled ||
        !tasteCodePluginReleased(id: plugin.id, name: plugin.name)) {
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
  bool workforceTabOpen = false,
  bool settingsTabOpen = false,
  bool tailscaleTabOpen = false,
  bool monitorTabOpen = false,
  bool diagnosticsTabOpen = false,
  bool providerUsageTabOpen = false,
  bool googleWorkspaceTabOpen = false,
  bool trellisTabOpen = false,
  bool transcriberTabOpen = false,
  bool sessionsTabOpen = false,
  required bool gsdTabAvailable,
  required bool gsdTabOpen,
  bool hasPluginTabs = false,
  required bool hasMarkdownTabs,
  bool hasXlsxTabs = false,
  bool hasFileViewerTabs = false,
  required bool hasBrowserTabs,
  required bool autoByTasteTabAvailable,
  required bool autoByTasteTabOpen,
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
        available: tasteCodeRightPanelTabReleased('todos'),
        open: todosTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'review',
        mode: ReviewPanelMode.review,
        label: 'Review',
        icon: Icons.fact_check_outlined,
        available: tasteCodeRightPanelTabReleased('review'),
        open: reviewTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'files',
        mode: ReviewPanelMode.files,
        label: 'Files',
        icon: Icons.folder_open_outlined,
        available: tasteCodeRightPanelTabReleased('files'),
        open: filesTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'workforce',
        mode: ReviewPanelMode.workforce,
        label: 'Workforce',
        icon: Icons.groups_2_outlined,
        available: tasteCodeRightPanelTabReleased('workforce'),
        open: workforceTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'settings',
        mode: ReviewPanelMode.settings,
        label: 'Settings',
        icon: Icons.settings_outlined,
        available: tasteCodeRightPanelTabReleased('settings'),
        open: settingsTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'tailscale',
        mode: ReviewPanelMode.tailscale,
        label: 'Tailscale',
        icon: Icons.vpn_lock_outlined,
        available: tasteCodeRightPanelTabReleased('tailscale'),
        open: tailscaleTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'monitor',
        mode: ReviewPanelMode.monitor,
        label: 'Monitor',
        icon: Icons.monitor_heart_outlined,
        available: tasteCodeRightPanelTabReleased('monitor'),
        open: monitorTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'diagnostics',
        mode: ReviewPanelMode.diagnostics,
        label: 'Diagnostics',
        icon: Icons.bug_report_outlined,
        available: tasteCodeRightPanelTabReleased('diagnostics'),
        open: diagnosticsTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'provider-usage',
        mode: ReviewPanelMode.providerUsage,
        label: 'Token Usage',
        icon: Icons.query_stats_outlined,
        available: tasteCodeRightPanelTabReleased('provider-usage'),
        open: providerUsageTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'google-workspace',
        mode: ReviewPanelMode.googleWorkspace,
        label: 'Google Workspace',
        icon: Icons.apps_outlined,
        available: tasteCodeRightPanelTabReleased('google-workspace'),
        open: googleWorkspaceTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'trellis',
        mode: ReviewPanelMode.trellis,
        label: 'TRELLIS',
        icon: Icons.view_in_ar_outlined,
        available: tasteCodeRightPanelTabReleased('trellis'),
        open: trellisTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'transcriber',
        mode: ReviewPanelMode.transcriber,
        label: 'Employee Seller Sample',
        icon: Icons.record_voice_over_outlined,
        available: tasteCodeRightPanelTabReleased('transcriber'),
        open: transcriberTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'sessions',
        mode: ReviewPanelMode.sessions,
        label: 'Sessions',
        icon: Icons.storage_outlined,
        available: tasteCodeRightPanelTabReleased('sessions'),
        open: sessionsTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'gsd',
        mode: ReviewPanelMode.gsd,
        label: 'GSD',
        icon: Icons.route_outlined,
        available: gsdTabAvailable && tasteCodeRightPanelTabReleased('gsd'),
        open: gsdTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'AutoByTaste',
        mode: ReviewPanelMode.AutoByTaste,
        label: 'AutoByTaste',
        icon: Icons.bolt,
        available: autoByTasteTabAvailable &&
            tasteCodeRightPanelTabReleased('AutoByTaste'),
        open: autoByTasteTabOpen,
      ),
      RightSidebarTabDescriptor(
        id: 'plugin',
        mode: ReviewPanelMode.plugin,
        label: 'Plugin',
        icon: Icons.extension_outlined,
        available: tasteCodeRightPanelTabReleased('plugin'),
        open: hasPluginTabs,
      ),
      RightSidebarTabDescriptor(
        id: 'markdown',
        mode: ReviewPanelMode.markdown,
        label: 'Markdown',
        icon: Icons.description_outlined,
        available: tasteCodeRightPanelTabReleased('markdown'),
        open: hasMarkdownTabs,
      ),
      RightSidebarTabDescriptor(
        id: 'xlsx',
        mode: ReviewPanelMode.xlsx,
        label: 'XLSX',
        icon: Icons.table_chart_outlined,
        available: tasteCodeRightPanelTabReleased('xlsx'),
        open: hasXlsxTabs,
      ),
      RightSidebarTabDescriptor(
        id: 'file-viewer',
        mode: ReviewPanelMode.fileViewer,
        label: 'File',
        icon: Icons.insert_drive_file_outlined,
        available: tasteCodeRightPanelTabReleased('file-viewer'),
        open: hasFileViewerTabs,
      ),
      RightSidebarTabDescriptor(
        id: 'browser',
        mode: ReviewPanelMode.browser,
        label: 'Browser',
        icon: Icons.web_asset_outlined,
        available: tasteCodeRightPanelTabReleased('browser'),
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

_XlsxArtifactTab? _selectedXlsxTab(
  List<_XlsxArtifactTab> tabs,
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

_FileViewerArtifactTab? _selectedFileViewerTab(
  List<_FileViewerArtifactTab> tabs,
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
    return ListView.builder(
      padding: const EdgeInsets.all(10),
      cacheExtent: 500,
      itemCount: 1 + todos.length, // progress card + todo tiles
      itemBuilder: (context, index) {
        if (index == 0) {
          return _TodoProgressCard(progress: progress);
        }
        return Padding(
          padding: const EdgeInsets.only(top: 8),
          child: _TodoSidebarTile(todo: todos[index - 1]),
        );
      },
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
