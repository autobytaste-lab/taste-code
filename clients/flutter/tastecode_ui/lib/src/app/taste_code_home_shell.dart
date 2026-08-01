// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to isolate responsive shell layout.
part of '../tastecode_ui.dart';

class _TasteCodeHomeShellState {
  const _TasteCodeHomeShellState({
    required this.scaffoldKey,
    required this.title,
    required this.projectName,
    required this.status,
    required this.AutoByTaste,
    required this.serverOnline,
    required this.serverStatusDetail,
    required this.darkPanelsMode,
    required this.showPluginsPage,
    required this.showNewChatLanding,
    required this.mobileLayout,
    required this.appleMobile,
    required this.mobilePadding,
    required this.titleBarInset,
    required this.leftSidebarVisible,
    required this.rightPanelVisible,
    required this.rightPanelExpanded,
    required this.terminalVisible,
    required this.developerLogsAvailable,
    required this.developerLogsVisible,
    required this.developerLogsLoading,
    required this.leftSidebarWidth,
    required this.leftSidebarAnimatedWidth,
    required this.rightPanelWidth,
    required this.terminalPanelHeight,
    required this.terminalPanelWidth,
    required this.terminals,
    required this.activeTerminalId,
    required this.developerLogs,
    required this.developerLogSources,
    required this.developerLogScope,
    required this.developerLogsError,
  });

  final GlobalKey<ScaffoldState> scaffoldKey;
  final String title;
  final String projectName;
  final String status;
  final RuntimeAutoByTasteStatus? AutoByTaste;
  final bool serverOnline;
  final String serverStatusDetail;
  final bool darkPanelsMode;
  final bool showPluginsPage;
  final bool showNewChatLanding;
  final bool mobileLayout;
  final bool appleMobile;
  final EdgeInsets mobilePadding;
  final double titleBarInset;
  final bool leftSidebarVisible;
  final bool rightPanelVisible;
  final bool rightPanelExpanded;
  final bool terminalVisible;
  final bool developerLogsAvailable;
  final bool developerLogsVisible;
  final bool developerLogsLoading;
  final double leftSidebarWidth;
  final double leftSidebarAnimatedWidth;
  final double rightPanelWidth;
  final double terminalPanelHeight;
  final double terminalPanelWidth;
  final List<EmbeddedTerminalSession> terminals;
  final String? activeTerminalId;
  final List<RuntimeLogEntry> developerLogs;
  final List<RuntimeLogSource> developerLogSources;
  final RuntimeLogScope developerLogScope;
  final String developerLogsError;
}

class _TasteCodeHomeShellActions {
  const _TasteCodeHomeShellActions({
    required this.onToggleLeftSidebar,
    required this.onToggleReviewPanel,
    required this.onNewChat,
    required this.onRefreshWorkspace,
    required this.onPrepareCommit,
    required this.onRunGitAction,
    required this.onToggleTerminal,
    required this.onToggleDeveloperLogs,
    required this.onTogglePaletteMode,
    required this.onOpenServerControl,
    required this.onPairRuntime,
    required this.onLeftSidebarDrag,
    required this.onLeftSidebarReset,
    required this.onRightPanelDrag,
    required this.onRightPanelReset,
    required this.onSelectTerminal,
    required this.onCreateTerminal,
    required this.onCloseTerminal,
    required this.onClearTerminal,
    required this.onTerminalWidthDrag,
    required this.onTerminalWidthReset,
    required this.onTerminalHeightDrag,
    required this.onRefreshDeveloperLogs,
    required this.onCloseDeveloperLogs,
  });

  final VoidCallback onToggleLeftSidebar;
  final VoidCallback onToggleReviewPanel;
  final VoidCallback onNewChat;
  final Future<void> Function() onRefreshWorkspace;
  final VoidCallback onPrepareCommit;
  final ValueChanged<RuntimeGitAction> onRunGitAction;
  final VoidCallback onToggleTerminal;
  final VoidCallback onToggleDeveloperLogs;
  final VoidCallback onTogglePaletteMode;
  final VoidCallback onOpenServerControl;
  final VoidCallback onPairRuntime;
  final ValueChanged<double> onLeftSidebarDrag;
  final VoidCallback onLeftSidebarReset;
  final ValueChanged<double> onRightPanelDrag;
  final VoidCallback onRightPanelReset;
  final ValueChanged<String> onSelectTerminal;
  final Future<void> Function() onCreateTerminal;
  final ValueChanged<String> onCloseTerminal;
  final VoidCallback onClearTerminal;
  final ValueChanged<double> onTerminalWidthDrag;
  final VoidCallback onTerminalWidthReset;
  final ValueChanged<double> onTerminalHeightDrag;
  final Future<void> Function() onRefreshDeveloperLogs;
  final VoidCallback onCloseDeveloperLogs;
}

class _TasteCodeHomeShell extends StatelessWidget {
  const _TasteCodeHomeShell({
    required this.state,
    required this.actions,
    required this.mobileProjectDrawer,
    required this.mobileReviewDrawer,
    required this.projectSidebarBuilder,
    required this.reviewPanelBuilder,
    required this.mainSurface,
    required this.composerBuilder,
  });

  final _TasteCodeHomeShellState state;
  final _TasteCodeHomeShellActions actions;
  final Widget? mobileProjectDrawer;
  final Widget? mobileReviewDrawer;
  final WidgetBuilder projectSidebarBuilder;
  final WidgetBuilder reviewPanelBuilder;
  final Widget mainSurface;
  final Widget Function({
    required EdgeInsetsGeometry padding,
    required bool mobileLayout,
  }) composerBuilder;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Scaffold(
      key: state.scaffoldKey,
      backgroundColor: palette.appBackground,
      drawerEnableOpenDragGesture: state.mobileLayout,
      endDrawerEnableOpenDragGesture: state.mobileLayout,
      drawer: state.mobileLayout ? mobileProjectDrawer : null,
      endDrawer: state.mobileLayout ? mobileReviewDrawer : null,
      body: SafeArea(
        bottom: false,
        child: state.mobileLayout
            ? Column(
                children: [
                  _HomeShellHeader(state: state, actions: actions),
                  Expanded(
                    child: LayoutBuilder(
                      builder: (context, constraints) {
                        return _TasteCodeWorkspaceShell(
                          state: state,
                          actions: actions,
                          constraints: constraints,
                          projectSidebar: projectSidebarBuilder(context),
                          reviewPanel: reviewPanelBuilder(context),
                          mainSurface: mainSurface,
                          composerBuilder: composerBuilder,
                        );
                      },
                    ),
                  ),
                ],
              )
            : LayoutBuilder(
                builder: (context, constraints) {
                  return _TasteCodeWorkspaceShell(
                    state: state,
                    actions: actions,
                    constraints: constraints,
                    projectSidebar: projectSidebarBuilder(context),
                    reviewPanel: reviewPanelBuilder(context),
                    mainSurface: mainSurface,
                    composerBuilder: composerBuilder,
                  );
                },
              ),
      ),
    );
  }
}

class _HomeShellHeader extends StatelessWidget {
  const _HomeShellHeader({required this.state, required this.actions});

  final _TasteCodeHomeShellState state;
  final _TasteCodeHomeShellActions actions;

  @override
  Widget build(BuildContext context) {
    return _Header(
      title: state.title,
      projectName: state.projectName,
      status: state.status,
      AutoByTaste: state.AutoByTaste,
      serverOnline: state.serverOnline,
      serverStatusDetail: state.serverStatusDetail,
      darkPanelsMode: state.darkPanelsMode,
      leftSidebarVisible: state.mobileLayout || state.leftSidebarVisible,
      rightPanelVisible: state.mobileLayout || state.rightPanelVisible,
      terminalVisible: !state.mobileLayout && state.terminalVisible,
      developerLogsAvailable: state.developerLogsAvailable,
      developerLogsVisible: state.developerLogsVisible,
      titleBarInset: state.mobileLayout || !state.leftSidebarVisible
          ? state.titleBarInset
          : 0.0,
      mobileLayout: state.mobileLayout,
      onToggleLeftSidebar: actions.onToggleLeftSidebar,
      onToggleReviewPanel: actions.onToggleReviewPanel,
      onNewChat: actions.onNewChat,
      onRefreshWorkspace: actions.onRefreshWorkspace,
      onPrepareCommit: actions.onPrepareCommit,
      onRunGitAction: actions.onRunGitAction,
      onToggleTerminal: actions.onToggleTerminal,
      onToggleDeveloperLogs: actions.onToggleDeveloperLogs,
      onTogglePaletteMode: actions.onTogglePaletteMode,
      onOpenServerControl: actions.onOpenServerControl,
      onPairRuntime: actions.onPairRuntime,
      showSidebarToggle: state.mobileLayout || !state.leftSidebarVisible,
      showBrand: state.mobileLayout,
    );
  }
}

class _DesktopSidebarHeader extends StatelessWidget {
  const _DesktopSidebarHeader({
    required this.onToggleLeftSidebar,
    required this.onRefreshWorkspace,
    required this.titleBarInset,
  });

  final VoidCallback onToggleLeftSidebar;
  final Future<void> Function() onRefreshWorkspace;
  final double titleBarInset;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return DragToMoveArea(
      child: Container(
        height: 38,
        padding: EdgeInsets.only(
          left: math.max(10, titleBarInset + 10),
          right: 10,
        ),
        decoration: BoxDecoration(
          color: palette.sidebarBackground,
          border: Border(bottom: BorderSide(color: palette.line)),
        ),
        child: Row(
          children: [
            _HeaderIconButton(
              tooltip: 'Toggle sidebar',
              icon: Icons.view_sidebar,
              selected: true,
              onPressed: onToggleLeftSidebar,
            ),
            const SizedBox(width: 8),
            Flexible(
              child: _HeaderBrandButton(
                controlHeight: 24,
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                radius: 6,
                fontSize: 11,
                background: palette.headerBrandBackground,
                onPressed: onRefreshWorkspace,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _TasteCodeWorkspaceShell extends StatelessWidget {
  const _TasteCodeWorkspaceShell({
    required this.state,
    required this.actions,
    required this.constraints,
    required this.projectSidebar,
    required this.reviewPanel,
    required this.mainSurface,
    required this.composerBuilder,
  });

  final _TasteCodeHomeShellState state;
  final _TasteCodeHomeShellActions actions;
  final BoxConstraints constraints;
  final Widget projectSidebar;
  final Widget reviewPanel;
  final Widget mainSurface;
  final Widget Function({
    required EdgeInsetsGeometry padding,
    required bool mobileLayout,
  }) composerBuilder;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final showRight = !state.showPluginsPage &&
        !state.mobileLayout &&
        constraints.maxWidth >= tcDesktopReviewBreakpoint &&
        state.rightPanelVisible;
    final rightPanelExpanded = showRight && state.rightPanelExpanded;
    final showLeft = !rightPanelExpanded &&
        !state.mobileLayout &&
        constraints.maxWidth >= tcTabletBreakpoint &&
        state.leftSidebarVisible;
    final maxSidebarWidth = _sidebarMaxWidth(
      constraints.maxWidth,
      showRight: showRight,
    );
    final sidebarWidth = state.leftSidebarWidth
        .clamp(tcMinLeftSidebarWidth, maxSidebarWidth)
        .toDouble();
    final maxRightPanelWidth = _rightPanelMaxWidth(
      constraints.maxWidth,
      showLeft: showLeft,
      leftSidebarWidth: sidebarWidth,
    );
    final rightPanelWidth = state.rightPanelWidth
        .clamp(tcMinRightPanelWidth, maxRightPanelWidth)
        .toDouble();
    final maxTerminalHeight = math.max(180.0, constraints.maxHeight - 96);
    final minTerminalHeight =
        math.min(tcMinTerminalPanelHeight, maxTerminalHeight);
    final terminalHeight = state.terminalPanelHeight
        .clamp(minTerminalHeight, maxTerminalHeight)
        .toDouble();
    final maxTerminalWidth = constraints.maxWidth;
    final minTerminalWidth =
        math.min(tcMinTerminalPanelWidth, maxTerminalWidth);
    final terminalWidth = state.terminalPanelWidth
        .clamp(minTerminalWidth, maxTerminalWidth)
        .toDouble();
    final contentBottomPadding = state.mobileLayout
        ? math.max(
            state.appleMobile ? 10.0 : 8.0,
            state.mobilePadding.bottom,
          )
        : 0.0;
    return Column(
      children: [
        Expanded(
          child: Stack(
            children: [
              Positioned.fill(
                child: Row(
                  children: [
                    if (showLeft)
                      AnimatedContainer(
                        duration: const Duration(milliseconds: 250),
                        curve: Curves.easeInOutCubic,
                        width: state.leftSidebarAnimatedWidth,
                        child: Column(
                          children: [
                            _DesktopSidebarHeader(
                              onToggleLeftSidebar: actions.onToggleLeftSidebar,
                              onRefreshWorkspace: actions.onRefreshWorkspace,
                              titleBarInset: state.titleBarInset,
                            ),
                            Expanded(child: projectSidebar),
                          ],
                        ),
                      ),
                    if (showLeft)
                      AnimatedContainer(
                        duration: const Duration(milliseconds: 250),
                        curve: Curves.easeInOutCubic,
                        width: state.leftSidebarAnimatedWidth >
                                tcMinLeftSidebarWidth
                            ? 8.0
                            : 0.0,
                        child: state.leftSidebarAnimatedWidth >
                                tcMinLeftSidebarWidth
                            ? _SidebarResizeHandle(
                                showInactiveLine: true,
                                onDragDelta: (delta) {
                                  actions.onLeftSidebarDrag(
                                    (state.leftSidebarWidth + delta)
                                        .clamp(tcMinLeftSidebarWidth,
                                            maxSidebarWidth)
                                        .toDouble(),
                                  );
                                },
                                onReset: actions.onLeftSidebarReset,
                              )
                            : null,
                      ),
                    if (!rightPanelExpanded)
                      Expanded(
                        child: ClipRRect(
                          borderRadius: const BorderRadius.only(
                            topLeft: Radius.circular(12),
                            bottomLeft: Radius.circular(12),
                          ),
                          child: ColoredBox(
                            // Keep the clipped workspace area painted while
                            // chat-history selection swaps in a placeholder and
                            // hydrates the real conversation. Without an
                            // explicit layer here, a rebuild can briefly expose
                            // Flutter's default white background before the
                            // conversation surface paints its first frame.
                            color: palette.conversationBackground,
                            child: Column(
                              children: [
                                if (!state.mobileLayout)
                                  _HomeShellHeader(
                                    state: state,
                                    actions: actions,
                                  ),
                                Expanded(child: mainSurface),
                                if (!state.showNewChatLanding &&
                                    !state.showPluginsPage)
                                  composerBuilder(
                                    padding: state.mobileLayout
                                        ? EdgeInsets.fromLTRB(
                                            14,
                                            8,
                                            14,
                                            contentBottomPadding + 12,
                                          )
                                        : const EdgeInsets.fromLTRB(
                                            28, 8, 28, 22),
                                    mobileLayout: state.mobileLayout,
                                  ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    if (showRight && !rightPanelExpanded)
                      _SidebarResizeHandle(
                        showInactiveLine: true,
                        onDragDelta: (delta) {
                          actions.onRightPanelDrag(
                            (state.rightPanelWidth - delta)
                                .clamp(
                                  tcMinRightPanelWidth,
                                  maxRightPanelWidth,
                                )
                                .toDouble(),
                          );
                        },
                        onReset: actions.onRightPanelReset,
                      ),
                    if (showRight)
                      rightPanelExpanded
                          ? Expanded(child: reviewPanel)
                          : AnimatedContainer(
                              duration: const Duration(milliseconds: 220),
                              curve: Curves.easeOutCubic,
                              width: rightPanelWidth,
                              child: reviewPanel,
                            ),
                  ],
                ),
              ),
              if (!state.mobileLayout &&
                  state.developerLogsAvailable &&
                  state.developerLogsVisible)
                Positioned(
                  left: 16,
                  right: 16,
                  bottom: 16,
                  height: terminalHeight,
                  child: _DeveloperLogsPanel(
                    logs: state.developerLogs,
                    sources: state.developerLogSources,
                    scope: state.developerLogScope,
                    error: state.developerLogsError,
                    loading: state.developerLogsLoading,
                    onRefresh: actions.onRefreshDeveloperLogs,
                    onClose: actions.onCloseDeveloperLogs,
                  ),
                ),
            ],
          ),
        ),
        if (!state.mobileLayout && state.terminalVisible)
          Align(
            alignment: Alignment.bottomRight,
            child: SizedBox(
              height: terminalHeight,
              width: terminalWidth,
              child: Row(
                children: [
                  _SidebarResizeHandle(
                    onDragDelta: (delta) {
                      final currentWidth = terminalWidth.isFinite
                          ? terminalWidth
                          : maxTerminalWidth;
                      actions.onTerminalWidthDrag(
                        (currentWidth - delta)
                            .clamp(minTerminalWidth, maxTerminalWidth)
                            .toDouble(),
                      );
                    },
                    onReset: actions.onTerminalWidthReset,
                  ),
                  Expanded(
                    child: _TerminalPanel(
                      terminals: state.terminals,
                      activeTerminalId: state.activeTerminalId,
                      onSelectTerminal: actions.onSelectTerminal,
                      onCreateTerminal: actions.onCreateTerminal,
                      onCloseTerminal: actions.onCloseTerminal,
                      onClear: actions.onClearTerminal,
                      onResizeHeight: (deltaY) {
                        actions.onTerminalHeightDrag(
                          (state.terminalPanelHeight - deltaY)
                              .clamp(minTerminalHeight, maxTerminalHeight)
                              .toDouble(),
                        );
                      },
                    ),
                  ),
                ],
              ),
            ),
          ),
      ],
    );
  }
}
