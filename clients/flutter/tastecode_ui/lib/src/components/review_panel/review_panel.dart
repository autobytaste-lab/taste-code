// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../../tastecode_ui.dart';

class _ReviewPanel extends StatelessWidget {
  const _ReviewPanel({
    required this.diff,
    required this.todos,
    required this.latestTurnSummary,
    required this.latestTurnChangeControls,
    required this.selectedArtifactPath,
    required this.selectedMarkdownArtifactPath,
    required this.selectedXlsxArtifactPath,
    required this.selectedFileViewerArtifactPath,
    required this.markdownTabs,
    required this.xlsxTabs,
    required this.fileViewerTabs,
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
    required this.workforce,
    required this.turnWorkSummaries,
    required this.workforceTabOpen,
    required this.onStopTeam,
    required this.settingsTabOpen,
    required this.tailscaleTabOpen,
    required this.monitorTabOpen,
    required this.diagnosticsTabOpen,
    required this.providerUsageTabOpen,
    required this.googleWorkspaceTabOpen,
    required this.trellisTabOpen,
    required this.transcriberTabOpen,
    required this.diagnosticsProbe,
    required this.runtimeSession,
    required this.runtimeServerOnline,
    required this.runtimeServerStatusDetail,
    required this.runtimeActiveContext,
    required this.runtimePerformanceCounters,
    required this.runtimeResourceSnapshot,
    required this.providerUsageProbe,
    required this.providerUsageActiveModelRoute,
    required this.providerUsageProviderChoices,
    required this.providerUsageModelChoices,
    required this.onRefreshProviderUsage,
    required this.gsdTabAvailable,
    required this.gsdTabOpen,
    required this.projectName,
    required this.workspacePath,
    required this.projectRoot,
    required this.settings,
    required this.onboardingStatus,
    required this.onboardingLoading,
    required this.onboardingError,
    required this.permissionMode,
    required this.showProviderAndModel,
    required this.showThinkingBlocksInFullConversation,
    required this.onReloadSettings,
    required this.onRefreshOnboarding,
    required this.onOpenProviderSetup,
    required this.onFetchTailnetStatus,
    required this.onFetchTailnetDevices,
    required this.onFetchTailnetUsers,
    required this.onFetchTailnetPolicyPreview,
    required this.onFetchSessionPersistence,
    required this.onRunSessionPersistenceAction,
    required this.onValidateRawSettings,
    required this.onSaveRawSettings,
    required this.onSaveWorkspaceSettings,
    required this.onFetchProviderModelsForConfig,
    required this.onFetchVLLMMonitorStatus,
    required this.onShowProviderAndModelChanged,
    required this.onShowThinkingBlocksInFullConversationChanged,
    required this.onInsertGsdPrompt,
    required this.onRunGsdPrompt,
    required this.autoByTasteState,
    required this.autoByTasteConnected,
    required this.autoByTasteBusy,
    required this.autoByTasteTabAvailable,
    required this.autoByTasteTabOpen,
    required this.onModeChanged,
    required this.onReviewDiffScopeChanged,
    required this.onSelectMarkdown,
    required this.onSelectXlsx,
    required this.onSelectFileViewer,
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
    required this.onStartAutoByTaste,
    required this.onStartTransformerAutoByTaste,
    required this.onRequestAutoByTasteMilestone,
    required this.onApproveAutoByTaste,
    required this.onRefreshAutoByTaste,
    required this.onRunPluginAction,
    required this.onCloseMarkdown,
    required this.onCloseXlsx,
    required this.onCloseFileViewer,
    required this.onRefresh,
    required this.onCollapseRightPanel,
    required this.rightPanelExpanded,
    required this.rightPanelExpandable,
    required this.onToggleRightPanelExpanded,
    required this.onReadMarkdownArtifact,
    required this.onReadXlsxArtifact,
    required this.onSaveXlsxArtifact,
    required this.onRefreshWorkspaceFiles,
    required this.onOpenWorkspaceFile,
    this.performanceProbe,
    this.onSignOut,
  });

  final RuntimeDiff? diff;
  final List<TodoListItem> todos;
  final TurnToolSummary? latestTurnSummary;
  final TurnChangeSummaryControls? latestTurnChangeControls;
  final String selectedArtifactPath;
  final String selectedMarkdownArtifactPath;
  final String selectedXlsxArtifactPath;
  final String selectedFileViewerArtifactPath;
  final List<_MarkdownArtifactTab> markdownTabs;
  final List<_XlsxArtifactTab> xlsxTabs;
  final List<_FileViewerArtifactTab> fileViewerTabs;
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
  final RuntimeWorkforce? workforce;
  final List<ChatTurnWorkSummary> turnWorkSummaries;
  final bool workforceTabOpen;
  final ValueChanged<String> onStopTeam;
  final bool settingsTabOpen;
  final bool tailscaleTabOpen;
  final bool monitorTabOpen;
  final bool diagnosticsTabOpen;
  final bool providerUsageTabOpen;
  final bool googleWorkspaceTabOpen;
  final bool trellisTabOpen;
  final bool transcriberTabOpen;
  final DiagnosticsProbe diagnosticsProbe;
  final RuntimeSession? runtimeSession;
  final bool runtimeServerOnline;
  final String runtimeServerStatusDetail;
  final RuntimeContext? runtimeActiveContext;
  final ChatPerformanceCounters? runtimePerformanceCounters;
  final TasteCodeUiResourceSnapshot? runtimeResourceSnapshot;
  final ProviderUsageProbe providerUsageProbe;
  final ChatModelRoute providerUsageActiveModelRoute;
  final List<RuntimeProviderChoice> providerUsageProviderChoices;
  final List<String> providerUsageModelChoices;
  final Future<void> Function() onRefreshProviderUsage;
  final bool gsdTabAvailable;
  final bool gsdTabOpen;
  final String projectName;
  final String workspacePath;
  final FileEntry? projectRoot;
  final RuntimeSettings? settings;
  final RuntimeOnboardingStatus? onboardingStatus;
  final bool onboardingLoading;
  final String onboardingError;
  final String permissionMode;
  final bool showProviderAndModel;
  final bool showThinkingBlocksInFullConversation;
  final Future<RuntimeSettings?> Function() onReloadSettings;
  final Future<void> Function() onRefreshOnboarding;
  final VoidCallback onOpenProviderSetup;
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
  final Future<List<String>> Function(RuntimeProviderModelFetchRequest)
      onFetchProviderModelsForConfig;
  final Future<VLLMMonitorMetrics> Function({
    String host,
    int? port,
    String user,
    String password,
    String identityFile,
  }) onFetchVLLMMonitorStatus;
  final ValueChanged<bool> onShowProviderAndModelChanged;
  final ValueChanged<bool> onShowThinkingBlocksInFullConversationChanged;
  final ValueChanged<String> onInsertGsdPrompt;
  final Future<void> Function(String) onRunGsdPrompt;
  final ProjectAutoByTasteState autoByTasteState;
  final bool autoByTasteConnected;
  final bool autoByTasteBusy;
  final bool autoByTasteTabAvailable;
  final bool autoByTasteTabOpen;
  final ValueChanged<ReviewPanelMode> onModeChanged;
  final ValueChanged<ReviewDiffScope> onReviewDiffScopeChanged;
  final ValueChanged<String> onSelectMarkdown;
  final ValueChanged<String> onSelectXlsx;
  final ValueChanged<String> onSelectFileViewer;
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
    BrowserInspectTargetLanguage targetLanguage,
  ) onSubmitBrowserElementPrompt;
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
  final ValueChanged<String> onCloseXlsx;
  final ValueChanged<String> onCloseFileViewer;
  final Future<void> Function() onRefresh;
  final VoidCallback onCollapseRightPanel;
  final bool rightPanelExpanded;
  final bool rightPanelExpandable;
  final VoidCallback onToggleRightPanelExpanded;
  final Future<String> Function(_MarkdownArtifactTab tab)
      onReadMarkdownArtifact;
  final Future<Uint8List> Function(_XlsxArtifactTab tab) onReadXlsxArtifact;
  final Future<void> Function(_XlsxArtifactTab tab, Uint8List bytes)
      onSaveXlsxArtifact;
  final Future<FileEntry> Function() onRefreshWorkspaceFiles;
  final Future<void> Function(String path, String app) onOpenWorkspaceFile;
  final ChatPerformanceProbe? performanceProbe;
  final VoidCallback? onSignOut;

  static final GlobalKey _trellisPanelKey = GlobalKey(
    debugLabel: 'right-panel-trellis-body',
  );
  static final GlobalKey _transcriberPanelKey = GlobalKey(
    debugLabel: 'right-panel-transcriber-body',
  );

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
    final selectedXlsxTab = _selectedXlsxTab(
      xlsxTabs,
      selectedXlsxArtifactPath,
    );
    final selectedFileViewerTab = _selectedFileViewerTab(
      fileViewerTabs,
      selectedFileViewerArtifactPath,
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
      workforceTabOpen: workforceTabOpen,
      settingsTabOpen: settingsTabOpen,
      tailscaleTabOpen: tailscaleTabOpen,
      monitorTabOpen: monitorTabOpen,
      diagnosticsTabOpen: diagnosticsTabOpen,
      providerUsageTabOpen: providerUsageTabOpen,
      googleWorkspaceTabOpen: googleWorkspaceTabOpen,
      trellisTabOpen: trellisTabOpen,
      transcriberTabOpen: transcriberTabOpen,
      gsdTabAvailable: gsdTabAvailable,
      gsdTabOpen: gsdTabOpen,
      hasPluginTabs: visiblePluginTabs.isNotEmpty,
      hasMarkdownTabs: markdownTabs.isNotEmpty,
      hasXlsxTabs: xlsxTabs.isNotEmpty,
      hasFileViewerTabs: fileViewerTabs.isNotEmpty,
      hasBrowserTabs: browserTabs.isNotEmpty || mode == ReviewPanelMode.browser,
      autoByTasteTabAvailable: autoByTasteTabAvailable,
      autoByTasteTabOpen: autoByTasteTabOpen,
    );
    final headerTotals = effectiveMode == ReviewPanelMode.review
        ? (reviewDiffScope == ReviewDiffScope.latestTurn
            ? reviewTotals
            : totals)
        : totals;
    final todoProgress = buildTodoProgress(todos);
    final rawRightSidebarTabs = <RightSidebarTabDescriptor<ReviewPanelMode>>[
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
        id: 'workforce',
        mode: ReviewPanelMode.workforce,
        label: 'Workforce',
        icon: Icons.groups_2_outlined,
        open: workforceTabOpen,
        selected: effectiveMode == ReviewPanelMode.workforce,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Live team monitor',
        useCase: 'Monitor child-agent teams independently from chat messages.',
        guide:
            'Use Workforce to watch running team agents, current activity, waiting states, and completion status without scrolling the conversation.',
        pinned: true,
        onTap: () => onModeChanged(ReviewPanelMode.workforce),
        onClose: () => onCloseMode(ReviewPanelMode.workforce),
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
        id: 'monitor',
        mode: ReviewPanelMode.monitor,
        label: 'Monitor',
        icon: Icons.monitor_heart_outlined,
        open: monitorTabOpen,
        selected: effectiveMode == ReviewPanelMode.monitor,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'vLLM host metrics',
        useCase:
            'Watch CPU, memory, temperature, and NVIDIA GPU load on the remote vLLM host.',
        guide:
            'Monitor polls 192.168.100.103 over SSH as dev and refreshes every few seconds. Use it to see whether vLLM is CPU, memory, or GPU bound.',
        onTap: () => onModeChanged(ReviewPanelMode.monitor),
        onClose: () => onCloseMode(ReviewPanelMode.monitor),
      ),
      RightSidebarTabDescriptor(
        id: 'diagnostics',
        mode: ReviewPanelMode.diagnostics,
        label: 'Diagnostics',
        icon: Icons.bug_report_outlined,
        open: diagnosticsTabOpen,
        selected: effectiveMode == ReviewPanelMode.diagnostics,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Streaming pipeline & session',
        useCase:
            'Watch the live LLM provider → Go runtime → client event stream, connection health, token speed, and render counters.',
        guide:
            'Diagnostics captures runtime events as they arrive over SSE so you can spot where streaming stalls or errors. Session fields, context usage, token throughput and compaction events are shown alongside render-performance counters.',
        onTap: () => onModeChanged(ReviewPanelMode.diagnostics),
        onClose: () => onCloseMode(ReviewPanelMode.diagnostics),
      ),
      RightSidebarTabDescriptor(
        id: 'provider-usage',
        mode: ReviewPanelMode.providerUsage,
        label: 'Token Usage',
        icon: Icons.query_stats_outlined,
        open: providerUsageTabOpen,
        selected: effectiveMode == ReviewPanelMode.providerUsage,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Provider tokens & history',
        useCase:
            'Monitor realtime provider token usage and all-time input/output history.',
        guide:
            'Token Usage polls provider counters, persists positive deltas locally, and charts input vs output token totals so you can track provider spend while conversations run.',
        onTap: () => onModeChanged(ReviewPanelMode.providerUsage),
        onClose: () => onCloseMode(ReviewPanelMode.providerUsage),
      ),
      RightSidebarTabDescriptor(
        id: 'trellis',
        mode: ReviewPanelMode.trellis,
        label: 'TRELLIS',
        icon: Icons.view_in_ar_outlined,
        open: trellisTabOpen,
        selected: effectiveMode == ReviewPanelMode.trellis,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Image to 3D asset generator',
        useCase:
            'Upload a reference image and generate a downloadable 3D GLB using TRELLIS.2 on the remote GPU host.',
        guide:
            'Use TRELLIS for image-to-3D asset generation. Pick an image, select resolution, generate, then open or download the resulting GLB.',
        onTap: () => onModeChanged(ReviewPanelMode.trellis),
        onClose: () => onCloseMode(ReviewPanelMode.trellis),
      ),
      RightSidebarTabDescriptor(
        id: 'transcriber',
        mode: ReviewPanelMode.transcriber,
        label: 'Employee Seller Sample',
        icon: Icons.record_voice_over_outlined,
        open: transcriberTabOpen,
        selected: effectiveMode == ReviewPanelMode.transcriber,
        restorable: true,
        group: RightSidebarTabGroup.defaultTabs,
        subtitle: 'Voice feature embedding',
        useCase:
            'Upload a consented employee seller sample recording to extract voice features and store a speaker embedding.',
        guide:
            'Point this tab at the Vietnamese voice feature service, choose an employee seller reference sample, then extract and store the speaker embedding for later sales-call speaker identification.',
        onTap: () => onModeChanged(ReviewPanelMode.transcriber),
        onClose: () => onCloseMode(ReviewPanelMode.transcriber),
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
        id: 'AutoByTaste',
        mode: ReviewPanelMode.AutoByTaste,
        label: 'AutoByTaste',
        icon: Icons.bolt,
        available: autoByTasteTabAvailable,
        open: autoByTasteTabOpen,
        selected: effectiveMode == ReviewPanelMode.AutoByTaste,
        restorable: true,
        group: RightSidebarTabGroup.workflow,
        subtitle: 'AutoByTaste workflow',
        useCase: 'Run skill-driven workflows with milestones and approvals.',
        guide:
            'Start a AutoByTaste when you want a disciplined workflow. Use milestones for checkpoints and approve when the planned step is ready.',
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
      for (final tab in xlsxTabs)
        RightSidebarTabDescriptor(
          id: 'xlsx:${tab.reviewPath}',
          mode: ReviewPanelMode.xlsx,
          label: tab.title,
          icon: Icons.table_chart_outlined,
          group: RightSidebarTabGroup.artifact,
          subtitle: tab.reviewPath,
          useCase: 'Display and edit workbook cells in the right panel.',
          guide:
              'XLSX tabs open from generated artifacts or workspace files. Edit visible cells, add rows/columns, then Save to write the workbook back to disk.',
          selected: effectiveMode == ReviewPanelMode.xlsx &&
              tab.reviewPath == selectedXlsxTab?.reviewPath,
          restorable: false,
          onTap: () => onSelectXlsx(tab.reviewPath),
          onClose: () => onCloseXlsx(tab.reviewPath),
        ),
      for (final tab in fileViewerTabs)
        RightSidebarTabDescriptor(
          id: 'file-viewer:${tab.reviewPath}',
          mode: ReviewPanelMode.fileViewer,
          label: tab.title,
          icon: Icons.insert_drive_file_outlined,
          group: RightSidebarTabGroup.artifact,
          subtitle: tab.reviewPath,
          useCase: 'Preview workspace files inline in the right panel.',
          guide:
              'File tabs open from chat file paths and use universal_file_viewer for images, video, PDF, Office, spreadsheets, CSV, text, and markdown with external fallback for unsupported formats.',
          selected: effectiveMode == ReviewPanelMode.fileViewer &&
              tab.reviewPath == selectedFileViewerTab?.reviewPath,
          restorable: false,
          onTap: () => onSelectFileViewer(tab.reviewPath),
          onClose: () => onCloseFileViewer(tab.reviewPath),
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
    final rightSidebarTabs = rawRightSidebarTabs.where((tab) {
      final releaseId = switch (tab.mode) {
        ReviewPanelMode.todos => 'todos',
        ReviewPanelMode.review => 'review',
        ReviewPanelMode.files => 'files',
        ReviewPanelMode.workforce => 'workforce',
        ReviewPanelMode.settings => 'settings',
        ReviewPanelMode.tailscale => 'tailscale',
        ReviewPanelMode.monitor => 'monitor',
        ReviewPanelMode.diagnostics => 'diagnostics',
        ReviewPanelMode.providerUsage => 'provider-usage',
        ReviewPanelMode.googleWorkspace => 'google-workspace',
        ReviewPanelMode.trellis => 'trellis',
        ReviewPanelMode.transcriber => 'transcriber',
        ReviewPanelMode.gsd => 'gsd',
        ReviewPanelMode.AutoByTaste => 'AutoByTaste',
        ReviewPanelMode.plugin => 'plugin',
        ReviewPanelMode.sessions => 'sessions',
        ReviewPanelMode.markdown => 'markdown',
        ReviewPanelMode.xlsx => 'xlsx',
        ReviewPanelMode.fileViewer => 'file-viewer',
        ReviewPanelMode.browser => 'browser',
      };
      return tasteCodeRightPanelTabReleased(releaseId);
    }).toList();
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
                            'File Changes · ${headerTotals.files} files',
                            style: TextStyle(
                              color: context.tcPalette.muted,
                              fontSize: tcRightPanelSmallFontSize,
                            ),
                          ),
                          const SizedBox(width: 6),
                          _RightPanelIconButton(
                            tooltip: 'Refresh diff',
                            onPressed: onRefresh,
                            icon: Icons.refresh,
                          ),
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
                    else if (effectiveMode == ReviewPanelMode.transcriber)
                      const _TranscriberPanelHeader()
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
                    else if (effectiveMode == ReviewPanelMode.workforce)
                      _WorkforceMonitorHeader(
                        workforce: workforce,
                        turnWorkSummaries: turnWorkSummaries,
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
                    else if (effectiveMode == ReviewPanelMode.monitor)
                      Row(
                        children: [
                          Icon(Icons.monitor_heart_outlined,
                              size: 14, color: context.tcPalette.text),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'vLLM monitor',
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
                              'dev@192.168.100.103',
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
                    else if (effectiveMode == ReviewPanelMode.providerUsage)
                      Row(
                        children: [
                          const Icon(Icons.query_stats_outlined,
                              size: 14, color: tcGreen),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'Token Usage',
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
                              'input • output • total',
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
                    else if (effectiveMode == ReviewPanelMode.googleWorkspace)
                      Row(
                        children: [
                          Icon(Icons.apps_outlined,
                              size: 14, color: context.tcPalette.text),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'Google Workspace CLI',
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
                              'Gmail • Sheets • Docs',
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
                    else if (effectiveMode == ReviewPanelMode.diagnostics)
                      Row(
                        children: [
                          Icon(
                            runtimeServerOnline
                                ? Icons.sensors
                                : Icons.sensors_off,
                            size: 14,
                            color: runtimeServerOnline ? tcGreen : tcRed,
                          ),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'Diagnostics',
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
                              runtimeSession?.provider.isEmpty ?? true
                                  ? (runtimeSession?.model.isNotEmpty ?? false
                                      ? runtimeSession!.model
                                      : 'runtime')
                                  : '${runtimeSession!.provider} · ${runtimeSession?.model ?? "runtime"}',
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
                    else if (effectiveMode == ReviewPanelMode.trellis)
                      const _TrellisPanelHeader()
                    else if (effectiveMode == ReviewPanelMode.transcriber)
                      const _TranscriberPanelHeader()
                    else if (effectiveMode == ReviewPanelMode.AutoByTaste)
                      Row(
                        children: [
                          Icon(Icons.bolt,
                              size: 14, color: context.tcPalette.text),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'AutoByTaste workflow',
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
                              autoByTasteState.active
                                  ? autoByTasteState.status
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
                    else if (effectiveMode == ReviewPanelMode.xlsx &&
                        selectedXlsxTab != null)
                      _MarkdownArtifactHeader(
                        tab: _MarkdownArtifactTab.fromPath(
                          reviewPath: selectedXlsxTab.reviewPath,
                          absolutePath: selectedXlsxTab.absolutePath,
                        ),
                      )
                    else if (effectiveMode == ReviewPanelMode.fileViewer &&
                        selectedFileViewerTab != null)
                      _FileViewerArtifactHeader(tab: selectedFileViewerTab)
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
                child: Stack(
                  children: [
                    Positioned.fill(
                      child: !hasOpenTabs
                          ? const _EmptyRightPanelTabsView()
                          : effectiveMode == ReviewPanelMode.todos
                              ? _TodoSidebarView(
                                  todos: todos, progress: todoProgress)
                              : effectiveMode == ReviewPanelMode.review
                                  ? _ReviewDiffView(
                                      scope: reviewDiffScope,
                                      summary: reviewSummary,
                                      diff: diff,
                                      selectedArtifactPath:
                                          selectedArtifactPath,
                                      onRefresh: onRefresh,
                                    )
                                  : effectiveMode == ReviewPanelMode.files
                                      ? _WorkspaceFilesPanel(
                                          root: projectRoot,
                                          workspacePath: workspacePath,
                                          onRefresh: onRefreshWorkspaceFiles,
                                          onOpenFile: onOpenWorkspaceFile,
                                        )
                                      : effectiveMode ==
                                              ReviewPanelMode.workforce
                                          ? _WorkforceMonitorView(
                                              workforce: workforce,
                                              turnWorkSummaries:
                                                  turnWorkSummaries,
                                              onStopTeam: onStopTeam,
                                            )
                                          : effectiveMode == ReviewPanelMode.gsd
                                              ? SingleChildScrollView(
                                                  key: const ValueKey(
                                                      'gsd-sidebar-body'),
                                                  padding:
                                                      const EdgeInsets.all(12),
                                                  child:
                                                      _GSDProductBuilderLanding(
                                                    projectName: projectName,
                                                    workspacePath:
                                                        workspacePath,
                                                    projectRoot: projectRoot,
                                                    onInsertPrompt:
                                                        onInsertGsdPrompt,
                                                    onRunPrompt: onRunGsdPrompt,
                                                    compact: true,
                                                  ),
                                                )
                                              : effectiveMode ==
                                                      ReviewPanelMode.settings
                                                  ? _SettingsDialogStyle(
                                                      child: _SettingsDialog(
                                                        settings: settings,
                                                        onboardingStatus:
                                                            onboardingStatus,
                                                        onboardingLoading:
                                                            onboardingLoading,
                                                        onboardingError:
                                                            onboardingError,
                                                        permissionMode:
                                                            permissionMode,
                                                        showProviderAndModel:
                                                            showProviderAndModel,
                                                        showThinkingBlocksInFullConversation:
                                                            showThinkingBlocksInFullConversation,
                                                        onReload:
                                                            onReloadSettings,
                                                        onRefreshOnboarding:
                                                            onRefreshOnboarding,
                                                        onOpenProviderSetup:
                                                            onOpenProviderSetup,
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
                                                        onFetchProviderModelsForConfig:
                                                            onFetchProviderModelsForConfig,
                                                        onShowProviderAndModelChanged:
                                                            onShowProviderAndModelChanged,
                                                        onShowThinkingBlocksInFullConversationChanged:
                                                            onShowThinkingBlocksInFullConversationChanged,
                                                        embedded: true,
                                                        onSignOut: onSignOut,
                                                      ),
                                                    )
                                                  : effectiveMode ==
                                                          ReviewPanelMode
                                                              .monitor
                                                      ? _VLLMMonitorPanel(
                                                          onFetchStatus:
                                                              onFetchVLLMMonitorStatus,
                                                        )
                                                      : effectiveMode ==
                                                              ReviewPanelMode
                                                                  .providerUsage
                                                          ? ListenableBuilder(
                                                              listenable:
                                                                  providerUsageProbe,
                                                              builder: (context,
                                                                      _) =>
                                                                  _ProviderTokenUsagePanel(
                                                                probe:
                                                                    providerUsageProbe,
                                                                activeModelRoute:
                                                                    providerUsageActiveModelRoute,
                                                                providerChoices:
                                                                    providerUsageProviderChoices,
                                                                modelChoices:
                                                                    providerUsageModelChoices,
                                                                onRefresh:
                                                                    onRefreshProviderUsage,
                                                              ),
                                                            )
                                                          : effectiveMode ==
                                                                  ReviewPanelMode
                                                                      .googleWorkspace
                                                              ? const GoogleWorkspaceCliPanel()
                                                              : effectiveMode ==
                                                                      ReviewPanelMode
                                                                          .diagnostics
                                                                  ? ListenableBuilder(
                                                                      listenable:
                                                                          diagnosticsProbe,
                                                                      builder: (context,
                                                                              _) =>
                                                                          _DiagnosticsPanel(
                                                                        probe:
                                                                            diagnosticsProbe,
                                                                        session:
                                                                            runtimeSession,
                                                                        serverOnline:
                                                                            runtimeServerOnline,
                                                                        serverStatusDetail:
                                                                            runtimeServerStatusDetail,
                                                                        activeContext:
                                                                            runtimeActiveContext,
                                                                        performanceCounters:
                                                                            runtimePerformanceCounters,
                                                                        resourceSnapshot:
                                                                            runtimeResourceSnapshot,
                                                                      ),
                                                                    )
                                                                  : effectiveMode ==
                                                                          ReviewPanelMode
                                                                              .trellis
                                                                      ? const SizedBox
                                                                          .shrink()
                                                                      : effectiveMode ==
                                                                              ReviewPanelMode.transcriber
                                                                          ? const SizedBox.shrink()
                                                                          : effectiveMode == ReviewPanelMode.tailscale
                                                                              ? _SettingsDialogStyle(
                                                                                  child: _SettingsDialog(
                                                                                    settings: settings,
                                                                                    onboardingStatus: onboardingStatus,
                                                                                    onboardingLoading: onboardingLoading,
                                                                                    onboardingError: onboardingError,
                                                                                    permissionMode: permissionMode,
                                                                                    showProviderAndModel: showProviderAndModel,
                                                                                    showThinkingBlocksInFullConversation: showThinkingBlocksInFullConversation,
                                                                                    onReload: onReloadSettings,
                                                                                    onRefreshOnboarding: onRefreshOnboarding,
                                                                                    onOpenProviderSetup: onOpenProviderSetup,
                                                                                    onFetchTailnetStatus: onFetchTailnetStatus,
                                                                                    onFetchTailnetDevices: onFetchTailnetDevices,
                                                                                    onFetchTailnetUsers: onFetchTailnetUsers,
                                                                                    onFetchTailnetPolicyPreview: onFetchTailnetPolicyPreview,
                                                                                    onFetchSessionPersistence: onFetchSessionPersistence,
                                                                                    onRunSessionPersistenceAction: onRunSessionPersistenceAction,
                                                                                    onValidateRawSettings: onValidateRawSettings,
                                                                                    onSaveRawSettings: onSaveRawSettings,
                                                                                    onSaveWorkspaceSettings: onSaveWorkspaceSettings,
                                                                                    onFetchProviderModelsForConfig: onFetchProviderModelsForConfig,
                                                                                    onShowProviderAndModelChanged: onShowProviderAndModelChanged,
                                                                                    onShowThinkingBlocksInFullConversationChanged: onShowThinkingBlocksInFullConversationChanged,
                                                                                    embedded: true,
                                                                                    initialSection: _SettingsDialogSection.tailscale,
                                                                                    onSignOut: onSignOut,
                                                                                  ),
                                                                                )
                                                                              : effectiveMode == ReviewPanelMode.AutoByTaste
                                                                                  ? AutoByTastePanel(
                                                                                      state: autoByTasteState,
                                                                                      connected: autoByTasteConnected,
                                                                                      busy: autoByTasteBusy,
                                                                                      onStart: onStartAutoByTaste,
                                                                                      onStartTransformer: onStartTransformerAutoByTaste,
                                                                                      onRequestMilestone: onRequestAutoByTasteMilestone,
                                                                                      onApprove: onApproveAutoByTaste,
                                                                                      onRefresh: onRefreshAutoByTaste,
                                                                                    )
                                                                                  : effectiveMode == ReviewPanelMode.plugin
                                                                                      ? selectedPluginTab == null
                                                                                          ? const _EmptyRightPanelTabsView()
                                                                                          : PluginWorkflowPanel(
                                                                                              item: selectedPluginTab,
                                                                                              onRunAction: onRunPluginAction,
                                                                                            )
                                                                                      : effectiveMode == ReviewPanelMode.xlsx
                                                                                          ? selectedXlsxTab == null
                                                                                              ? const _EmptyRightPanelTabsView()
                                                                                              : _XlsxArtifactView(
                                                                                                  tab: selectedXlsxTab,
                                                                                                  onReadBytes: onReadXlsxArtifact,
                                                                                                  onSaveBytes: onSaveXlsxArtifact,
                                                                                                )
                                                                                          : effectiveMode == ReviewPanelMode.fileViewer
                                                                                              ? selectedFileViewerTab == null
                                                                                                  ? const _EmptyRightPanelTabsView()
                                                                                                  : _UniversalFileArtifactView(
                                                                                                      tab: selectedFileViewerTab,
                                                                                                    )
                                                                                              : effectiveMode == ReviewPanelMode.browser
                                                                                                  ? selectedBrowserTab == null
                                                                                                      ? _BrowserLauncherView(
                                                                                                          onOpen: onOpenBrowserTarget,
                                                                                                        )
                                                                                                      : _BrowserPanelView(
                                                                                                          tab: selectedBrowserTab,
                                                                                                          onOpenExternalUri: (uri) => onOpenBrowserTabExternally(
                                                                                                            _BrowserPanelTab(
                                                                                                              id: uri.toString(),
                                                                                                              uri: uri,
                                                                                                              title: uri.host.isEmpty ? 'Browser' : uri.host,
                                                                                                            ),
                                                                                                          ),
                                                                                                          onSubmitElementPrompt: onSubmitBrowserElementPrompt,
                                                                                                        )
                                                                                                  : selectedMarkdownTab == null
                                                                                                      ? const _EmptyRightPanelTabsView()
                                                                                                      : _MarkdownArtifactView(
                                                                                                          tab: selectedMarkdownTab,
                                                                                                          onRead: onReadMarkdownArtifact,
                                                                                                        ),
                    ),
                    Positioned.fill(
                      child: Offstage(
                        offstage: effectiveMode != ReviewPanelMode.trellis,
                        child: _TrellisImageTo3DPanel(
                          key: _trellisPanelKey,
                        ),
                      ),
                    ),
                    Positioned.fill(
                      child: Offstage(
                        offstage: effectiveMode != ReviewPanelMode.transcriber,
                        child: _VietnameseConversationTranscriberPanel(
                          key: _transcriberPanelKey,
                        ),
                      ),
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
