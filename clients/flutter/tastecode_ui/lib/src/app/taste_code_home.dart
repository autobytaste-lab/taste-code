// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from main.dart to keep the app entrypoint small.
part of '../tastecode_ui.dart';

enum VoiceInputMode { voice, record }

class TasteCodeHome extends StatefulWidget {
  const TasteCodeHome({
    super.key,
    required this.api,
    this.deepLinkBridge,
    required this.darkPanelsMode,
    required this.onTogglePaletteMode,
    this.onSignOut,
  });

  final TasteCodeApi api;
  final TasteCodeDeepLinkBridge? deepLinkBridge;
  final bool darkPanelsMode;
  final VoidCallback onTogglePaletteMode;
  final VoidCallback? onSignOut;

  @override
  State<TasteCodeHome> createState() => _TasteCodeHomeState();
}

class _WorkforceSubscriptionScope {
  const _WorkforceSubscriptionScope({
    required this.workspacePath,
    this.chatId = '',
    this.teamId = '',
    this.agentId = '',
  });

  final String workspacePath;
  final String chatId;
  final String teamId;
  final String agentId;

  String get key {
    final workspace = normalizeWorkspacePath(workspacePath);
    final team = teamId.trim();
    final agent = agentId.trim();
    if (team.isNotEmpty) {
      return '$workspace|team:$team';
    }
    if (agent.isNotEmpty) {
      return '$workspace|agent:$agent';
    }
    final chat = chatId.trim();
    if (chat.isNotEmpty) {
      return '$workspace|chat:$chat';
    }
    return '$workspace|workspace';
  }

  bool get hasSpecificTarget =>
      chatId.trim().isNotEmpty ||
      teamId.trim().isNotEmpty ||
      agentId.trim().isNotEmpty;

  _WorkforceSubscriptionScope normalized() => _WorkforceSubscriptionScope(
        workspacePath: normalizeWorkspacePath(workspacePath),
        chatId: chatId.trim(),
        teamId: teamId.trim(),
        agentId: agentId.trim(),
      );

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is _WorkforceSubscriptionScope && other.key == key;

  @override
  int get hashCode => key.hashCode;
}

class _TasteCodeHomeState extends State<TasteCodeHome>
    with WidgetsBindingObserver, TickerProviderStateMixin {
  final _scaffoldKey = GlobalKey<ScaffoldState>();
  final _inputController = _SkillMentionTextEditingController();
  final _steerPromptController = TextEditingController();
  final _sidebarSearchController = TextEditingController();
  final _scrollController = ScrollController();
  final _focusNode = FocusNode();
  final _sidebarSearchFocusNode = FocusNode();
  final _chats = <ChatConversation>[];

  late TasteCodeApi _api;
  late RuntimeChatApiClient _chatApi;
  late RuntimeBrainConfigApiClient _brainConfigApi;
  late RuntimeAudioInferenceApiClient _audioInferenceApi;
  late RuntimeTurnApiClient _turnApi;
  late RuntimeApiClientBundle _runtimeClients;
  late final ConversationStore _conversationStore;
  final _conversationSummariesRevision = ValueNotifier<int>(0);
  final _activeConversationRevision = ValueNotifier<int>(0);
  final _activeTurnRevision = ValueNotifier<int>(0);
  late final ChatPerformanceProbe _chatPerformanceProbe;
  final ChatPerformanceGovernor _chatPerformanceGovernor =
      const ChatPerformanceGovernor();
  late final DiagnosticsProbe _diagnosticsProbe;
  int _workspacePanelsLoadGeneration = 0;
  final _projectHistoryLoadGeneration = <String, int>{};
  int _workspaceRegistryLoadGeneration = 0;
  int _sessionLoadGeneration = 0;
  RuntimeSession? _session;
  RuntimeSettings? _settings;
  RuntimeOnboardingStatus? _onboardingStatus;
  bool _onboardingLoading = false;
  String _onboardingError = '';
  FileEntry? _projectRoot;
  RuntimeDiff? _diff;
  RuntimeGitStatus? _gitStatus;
  final _chatHistoryByWorkspace = <String, List<ProjectChatHistoryItem>>{};
  final _chatHistoryLoadingWorkspaces = <String>{};
  final _hydratingChatIds = <String>{};
  final _loadingEarlierMessageIds = <String>{};
  final _hydrationBufferedEvents = <String, List<RuntimeEvent>>{};
  final RuntimeTurnViewCache _turnViewCache = RuntimeTurnViewCache();
  final _materializedAssistantViewChats = <String>{};
  final _pendingMaterializedAssistantInvalidations =
      <RuntimeTurnViewKey, RuntimeTurnViewInvalidation>{};
  Timer? _materializedAssistantViewFetchTimer;
  final _chatHydrationErrors = <String, String>{};
  final _expandedProjectPaths = <String>{};
  List<RuntimeProviderChoice> _providerChoices = const [];
  List<String> _modelChoices = const [];
  List<TodoListItem> _workspaceTodos = const [];
  List<SidebarProject> _extraProjects = const [];
  Set<String> _pinnedSidebarChatIds = const {};
  Set<String> _unreadCompletedSidebarChatIds = const {};
  List<PluginSummaryItem> _plugins = const [];
  List<SkillCatalogEntry> _skills = const [];
  SkillDetail? _selectedSkill;
  bool _skillsLoading = false;
  bool _skillsSaving = false;
  String _skillsError = '';
  List<ChatAttachment> _pendingAttachments = const [];
  bool _clipboardImagePasteInFlight = false;
  final AudioRecorder _voiceRecorder = AudioRecorder();
  final RuntimeRealtimeVoiceApiClient _realtimeVoiceApi =
      FakeRealtimeVoiceApiClient();
  StreamController<RealtimeVoiceClientMessage>? _realtimeVoiceInput;
  StreamSubscription<RealtimeVoiceEvent>? _realtimeVoiceSubscription;
  final _embeddedTerminals = <EmbeddedTerminalSession>[];
  List<RuntimeLogEntry> _developerLogs = const [];
  ProjectAutoByTastetate _projectAutoByTaste =
      const ProjectAutoByTastetate.inactive();
  StreamSubscription<ProjectAutoByTastetreamEvent>? _AutoByTasteubscription;
  bool _AutoByTasteConnected = false;
  bool _AutoByTasteBusy = false;
  List<RuntimeLogSource> _developerLogSources = const [];
  RuntimeLogScope _developerLogScope = RuntimeLogScope.empty();
  final _archivedChatHistoryIds = <String, Set<String>>{};
  String _activeChatId = '';
  String _activeWorkspacePath = '';
  String? _activeEmbeddedTerminalId;
  int _nextChatId = 1;
  int _nextQueuedInputId = 1;
  int _nextEmbeddedTerminalId = 1;
  bool _leftSidebarVisible = true;
  double _sidebarAnimatedWidth = tcDefaultLeftSidebarWidth;
  late final AnimationController _sidebarAnimationController;
  bool _rightPanelVisible = true;
  bool _rightPanelExpanded = false;
  bool _terminalVisible = false;
  bool _developerLogsVisible = false;
  bool _developerLogsLoading = false;
  bool _pluginsPageVisible = false;
  bool _providerManagerPageVisible = false;
  bool _providerManagerSaving = false;
  bool _providerLoading = false;
  bool _modelLoading = false;
  bool _showProviderAndModel = true;
  bool _attachmentDropActive = false;
  double _leftSidebarWidth = tcDefaultLeftSidebarWidth;
  double _rightPanelWidth = tcDefaultRightPanelWidth;
  double _terminalPanelHeight = tcDefaultTerminalPanelHeight;
  double _terminalPanelWidth = tcDefaultTerminalPanelWidth;
  String _sidebarSearch = '';
  String _developerLogsError = '';
  String _providerError = '';
  String _modelError = '';
  String _selectedArtifactPath = '';
  String _selectedMarkdownArtifactPath = '';
  String _selectedBrowserTabId = '';
  String _selectedPluginTabId = '';
  String _turnEconomyMode = tcTurnEconomyModeOff;
  ChatThinkingMode _chatThinkingMode = ChatThinkingMode.general;
  double _vllmTemperature = 0.7;
  Timer? _developerLogsTimer;
  Timer? _turnElapsedTimer;
  final ChatStreamUiBatcher _streamTextBatcher = ChatStreamUiBatcher();
  bool _conversationAutoScrollAttached = true;
  bool _showScrollToBottomButton = false;
  bool _scrollToBottomScheduled = false;
  Timer? _autoDiffRefreshTimer;
  Timer? _gitStatusRefreshTimer;
  Timer? _gitStatusRefreshDebounceTimer;
  bool _gitStatusRefreshInFlight = false;
  DateTime? _lastGitStatusRefreshAt;
  Timer? _serverStatusTimer;
  Timer? _workforceSnapshotTimer;
  Timer? _tabVisibilityCheckTimer;
  final _workforceSubscriptions = <String, StreamSubscription<RuntimeEvent>>{};
  final _workforceReconnectTimers = <String, Timer>{};
  final _pendingActiveWorkforceUpdates = <ChatConversation, RuntimeWorkforce>{};
  Timer? _activeWorkforceUpdateTimer;
  final _workforceSnapshotHydrationScopes = <String>{};
  Set<String> _workforceSubscriptionScopeKeys = const <String>{};
  DateTime? _lastWorkforceSseEventAt;
  final _pendingAssistantText = <String, StringBuffer>{};
  final _pendingAssistantTextFirstWriteAt = <String, DateTime>{};
  static const _heldTextForceFlushTimeout = Duration(milliseconds: 500);
  io.Directory? _uploadRoot;
  ReviewPanelMode _reviewMode = ReviewPanelMode.todos;
  ReviewDiffScope _reviewDiffScope = ReviewDiffScope.latestTurn;
  bool _todosTabOpen = true;
  bool _reviewTabOpen = true;
  bool _filesTabOpen = true;
  bool _workforceTabOpen = true;
  bool _settingsTabOpen = false;
  bool _tailscaleTabOpen = false;
  bool _monitorTabOpen = true;
  bool _diagnosticsTabOpen = false;
  bool _trellisTabOpen = true;
  bool _transcriberTabOpen = true;
  bool _gsdTabOpen = false;
  bool _sessionsTabOpen = false;
  bool _AutoByTasteTabOpen = false;
  final _openPluginTabIds = <String>{};
  final _knownPluginTabIds = <String>{};
  final _markdownArtifactTabs = <_MarkdownArtifactTab>[];
  final _browserTabs = <_BrowserPanelTab>[];
  TasteCodeDeepLinkBridge? _deepLinkBridge;
  StreamSubscription<String>? _deepLinkSubscription;
  String _pendingMcpInstallDeepLink = '';
  TasteCodeUIMode _uiMode = TasteCodeUIMode.defaultMode;
  bool _serverOnline = false;
  String _serverStatusDetail = 'Checking runtime';
  bool _adminLoginAttempted = false;
  bool _voiceRecording = false;
  bool _voiceTranscribing = false;
  final VoiceInputMode _voiceInputMode = VoiceInputMode.voice;
  DateTime? _voiceRecordingStartedAt;
  DateTime? _voiceLastHeardAt;
  StreamSubscription<Amplitude>? _voiceAmplitudeSubscription;
  Timer? _voiceRecordingTimer;
  String _voiceComposerStatus = '';
  RealtimeVoiceSnapshot _realtimeVoiceSnapshot = const RealtimeVoiceSnapshot(
    enabled: bool.fromEnvironment('TASTECODE_REALTIME_VOICE_ENABLED'),
  );
  String _pendingPronunciationMcpPrompt = '';
  final AudioPlayer _turnSummaryAudioPlayer = AudioPlayer();

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _sidebarAnimationController = AnimationController(
      duration: const Duration(milliseconds: 250),
      reverseDuration: const Duration(milliseconds: 250),
      vsync: this,
    );
    _sidebarAnimationController.addListener(() {
      if (mounted) {
        setState(() {
          _sidebarAnimatedWidth =
              tcDefaultLeftSidebarWidth * _sidebarAnimationController.value;
        });
      }
    });
    _installRuntimeApi(widget.api);
    _conversationStore = ConversationStore(
      cachePolicy: defaultTargetPlatform == TargetPlatform.iOS
          ? ConversationDetailCachePolicy.forMobile()
          : ConversationDetailCachePolicy.forDesktop(),
    );
    _chatPerformanceProbe = ChatPerformanceProbe();
    _diagnosticsProbe = DiagnosticsProbe();
    _scrollController.addListener(_handleConversationScroll);
    _ensureLocalChat(activate: true);
    unawaited(_loadPersistedSidebarProjects());
    unawaited(_loadPersistedSidebarPinnedChats());
    unawaited(_loadPersistedSidebarUnreadCompletedChats());
    _loadSession();
    _startServerStatusPolling();
    _startGitStatusRefreshPolling();
    _startDeepLinkBridge();
    // Register browser visibility change listener to detect when the tab
    // becomes visible again after being backgrounded. This is critical for
    // web because HTTP connections can silently die and timer throttling
    // delays server status checks.
    if (kIsWeb) {
      browser.registerVisibilityChangeListener(_onBrowserTabVisible);
    }
  }

  /// Called when the browser tab becomes visible again.
  void _onBrowserTabVisible() {
    if (!mounted) return;
    _restoreVisibleRunningChatScroll();
    // Force an immediate server status check to detect any connection that
    // silently died while the tab was backgrounded. This also triggers
    // reconnect logic in the turn stream for active conversations.
    unawaited(_refreshServerStatus());
  }

  void _restoreVisibleRunningChatScroll() {
    if (!mounted) {
      return;
    }
    final chatId = canonicalChatHistoryId(_activeChatId);
    final chat = _chatByIdAnyScope(chatId);
    final summary = _conversationStore.summaryFor(chatId);
    if (chat == null || !(chat.hasLiveWork || summary?.running == true)) {
      return;
    }
    _flushPendingAssistantText(chat: chat, force: true);
    _conversationAutoScrollAttached = true;
    _resetConversationScrollForSelectedChat(scrollToBottom: true);
    unawaited(_refreshChatDisplayState(
      chat.id,
      followLiveChat: true,
    ));
  }

  void _startDeepLinkBridge() {
    final bridge = widget.deepLinkBridge ?? TasteCodeDeepLinkBridge();
    _deepLinkBridge = bridge;
    _deepLinkSubscription = bridge.links.listen(_handleDeepLink);
    unawaited(
      bridge.start().then((links) {
        for (final link in links) {
          _handleDeepLink(link);
        }
      }).catchError((_) {
        return null;
      }),
    );
  }

  void _handleDeepLink(String link) {
    final normalized = link.trim();
    if (normalized.isEmpty || !mounted) {
      return;
    }
    _setHomeState(() {
      _pendingMcpInstallDeepLink = normalized;
      _pluginsPageVisible = true;
      _providerManagerPageVisible = false;
      _status = 'mcp install';
    });
  }

  void _consumeMcpInstallDeepLink() {
    if (_pendingMcpInstallDeepLink.isEmpty || !mounted) {
      return;
    }
    _setHomeState(() {
      _pendingMcpInstallDeepLink = '';
    });
  }

  void _setHomeState(VoidCallback update) => setState(update);

  ChatPerformanceSnapshot _chatPerformanceSnapshotFor(ChatConversation chat) {
    final pendingText =
        _pendingAssistantText[canonicalChatHistoryId(chat.id)]?.length ?? 0;
    return ChatPerformanceSnapshot.fromChat(
      chat,
      pendingStreamTextChars: pendingText,
      hydratedConversationCount: _conversationStore.hydratedDetailCount,
      cachedSummaryCount: _conversationStore.cachedSummaryCount,
    );
  }

  ChatPerformanceDecision _evaluateChatPerformance(ChatConversation chat) {
    final snapshot = _chatPerformanceSnapshotFor(chat);
    final governorDecision = _chatPerformanceGovernor.evaluate(
      snapshot,
      eventKind: ChatPerformanceEventKind.other,
      chatActive: _chatIsActive(chat),
      userNearBottom: _isScrollNearBottom(),
    );
    final decision = governorDecision.policy;
    _conversationStore.enforceCachePressure(
      activeChatId: chat.id,
      highPressure: governorDecision.evictInactiveDetails,
      protectedChatIds: _hydratingChatIds,
    );
    _chatPerformanceProbe.recordPolicyDecision(
      decision,
      snapshot: snapshot,
      cheapStreamingRenderActive: decision.deferLatestAssistantRichContent,
    );
    _chatPerformanceProbe.recordDetailEvictions(
      _conversationStore.detailEvictionCount,
    );
    return decision;
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    super.didChangeAppLifecycleState(state);
    if (state == AppLifecycleState.resumed) {
      _scheduleGitStatusRefresh(force: true);
      _restoreVisibleRunningChatScroll();
      // When the browser tab becomes interactive again, force an immediate
      // server status check to detect any connection that silently died while
      // the tab was backgrounded. This also triggers reconnect logic in the
      // turn stream for active conversations.
      unawaited(_refreshServerStatus());
    } else if (state == AppLifecycleState.inactive ||
        state == AppLifecycleState.hidden) {
      _scheduleTabVisibilityCheck();
    }
  }

  /// Schedule a deferred visibility check when the tab becomes inactive/hidden.
  /// This helps detect browser-specific visibility changes that may not always
  /// fire [AppLifecycleState.resumed] reliably in all browsers.
  void _scheduleTabVisibilityCheck() {
    _tabVisibilityCheckTimer?.cancel();
    // Defer the check until after the tab becomes visible again.
    // We'll use a short delay to let any pending visibility change events fire.
    _tabVisibilityCheckTimer = Timer(const Duration(milliseconds: 500), () {
      if (_tabVisibilityCheckTimer != null) {
        _tabVisibilityCheckTimer?.cancel();
        _tabVisibilityCheckTimer = null;
      }
    });
  }

  @override
  void dispose() {
    for (final chatId in _pendingAssistantText.keys.toList()) {
      final chat = _chatByIdAnyScope(chatId);
      if (chat != null) {
        _flushPendingAssistantText(chat: chat, force: true);
      }
    }
    _inputController.dispose();
    _steerPromptController.dispose();
    _sidebarSearchController.dispose();
    _sidebarAnimationController.dispose();
    _scrollController.removeListener(_handleConversationScroll);
    _scrollController.dispose();
    _focusNode.dispose();
    _sidebarSearchFocusNode.dispose();
    unawaited(_voiceRecorder.dispose());
    unawaited(_realtimeVoiceSubscription?.cancel());
    unawaited(_realtimeVoiceInput?.close());
    unawaited(_turnSummaryAudioPlayer.dispose());
    _conversationSummariesRevision.dispose();
    _activeConversationRevision.dispose();
    _activeTurnRevision.dispose();
    _developerLogsTimer?.cancel();
    _turnElapsedTimer?.cancel();
    _materializedAssistantViewFetchTimer?.cancel();
    _voiceRecordingTimer?.cancel();
    unawaited(_voiceAmplitudeSubscription?.cancel());
    _streamTextBatcher.cancel();
    _autoDiffRefreshTimer?.cancel();
    _gitStatusRefreshTimer?.cancel();
    _gitStatusRefreshDebounceTimer?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    _tabVisibilityCheckTimer?.cancel();
    _serverStatusTimer?.cancel();
    _workforceSnapshotTimer?.cancel();
    _activeWorkforceUpdateTimer?.cancel();
    _AutoByTasteubscription?.cancel();
    unawaited(_deepLinkSubscription?.cancel());
    if (widget.deepLinkBridge == null) {
      _deepLinkBridge?.dispose();
    }
    for (final subscription in _workforceSubscriptions.values) {
      unawaited(subscription.cancel());
    }
    for (final timer in _workforceReconnectTimers.values) {
      timer.cancel();
    }
    for (final terminal in _embeddedTerminals) {
      terminal.dispose();
    }
    for (final chat in _chats) {
      unawaited(chat.activeTurnSubscription?.cancel());
    }
    final attachments = <ChatAttachment>[
      ..._pendingAttachments,
      for (final chat in _chats) ...chatTemporaryAttachments(chat),
    ];
    unawaited(deleteTemporaryChatAttachments(attachments));
    final uploadRoot = _uploadRoot;
    if (uploadRoot != null) {
      unawaited(
          uploadRoot.delete(recursive: true).catchError((_) => uploadRoot));
    }
    unawaited(_runtimeClients.disposeTransports());
    _api.dispose();
    _diagnosticsProbe.dispose();
    super.dispose();
  }

  RuntimeApiClientBundle _installRuntimeApi(TasteCodeApi api) {
    _api = api;
    final clients = runtimeApiClientsFor(api);
    _runtimeClients = clients;
    _chatApi = clients.chat;
    _brainConfigApi = clients.brainConfig;
    _audioInferenceApi = clients.audioInference;
    _turnApi = clients.turn;
    return clients;
  }

  void _replaceRuntimeApi(TasteCodeApi api) {
    final oldApi = _api;
    final oldClients = _runtimeClients;
    _installRuntimeApi(api);
    unawaited(oldClients.disposeTransports());
    oldApi.dispose();
  }

  @override
  Widget build(BuildContext context) {
    _chatPerformanceProbe.recordHomeBuild();
    final showPluginsPage = _pluginsPageVisible;
    final showProviderManagerPage = _providerManagerPageVisible;
    final showStandalonePage = showPluginsPage || showProviderManagerPage;
    final activeChat = _activeChat;
    final activeChatId = canonicalChatHistoryId(activeChat.id);
    final showNewChatLanding = !showStandalonePage &&
        activeChat.messages.isEmpty &&
        activeChat.isReusableEmptyChat &&
        !_hydratingChatIds.contains(activeChatId);
    final mobileLayout = isMobileLayout(context);
    return _TasteCodeHomeShell(
      state: _TasteCodeHomeShellState(
        scaffoldKey: _scaffoldKey,
        title: showProviderManagerPage
            ? 'Brain'
            : showPluginsPage
                ? 'Plugins'
                : _activeChatTitle,
        projectName: _projectName,
        status: _status,
        AutoByTaste: _session?.AutoByTaste,
        serverOnline: _serverOnline,
        serverStatusDetail: _serverStatusDetail,
        darkPanelsMode: widget.darkPanelsMode,
        showPluginsPage: showStandalonePage,
        showNewChatLanding: showNewChatLanding,
        mobileLayout: mobileLayout,
        appleMobile: isAppleMobileDevice(context),
        mobilePadding: MediaQuery.paddingOf(context),
        titleBarInset: !kIsWeb &&
                !mobileLayout &&
                defaultTargetPlatform == TargetPlatform.macOS
            ? 72.0
            : 0.0,
        leftSidebarVisible: _leftSidebarVisible,
        rightPanelVisible: _rightPanelVisible,
        rightPanelExpanded: _rightPanelExpanded,
        terminalVisible: _terminalVisible,
        developerLogsVisible: _developerLogsVisible,
        developerLogsLoading: _developerLogsLoading,
        leftSidebarWidth: _leftSidebarWidth,
        leftSidebarAnimatedWidth: _sidebarAnimatedWidth,
        rightPanelWidth: _rightPanelWidth,
        terminalPanelHeight: _terminalPanelHeight,
        terminalPanelWidth: _terminalPanelWidth,
        terminals: _embeddedTerminals,
        activeTerminalId: _activeEmbeddedTerminal?.id,
        developerLogs: _developerLogs,
        developerLogSources: _developerLogSources,
        developerLogScope: _developerLogScope,
        developerLogsError: _developerLogsError,
      ),
      actions: _TasteCodeHomeShellActions(
        onToggleLeftSidebar: () {
          if (mobileLayout) {
            _scaffoldKey.currentState?.openDrawer();
            return;
          }
          setState(() {
            _leftSidebarVisible = !_leftSidebarVisible;

            // Animate sidebar width change with smooth easing
            if (_leftSidebarVisible) {
              // Opening: animate from current value to full (1.0)
              _sidebarAnimationController.forward();
            } else {
              // Closing: animate from current value to 0
              _sidebarAnimationController.reverse();
            }
          });
        },
        onToggleReviewPanel: () {
          if (mobileLayout) {
            _scaffoldKey.currentState?.openEndDrawer();
            return;
          }
          setState(() {
            if (_rightPanelVisible) {
              _rightPanelVisible = false;
              _rightPanelExpanded = false;
            } else {
              _rightPanelVisible = true;
            }
          });
        },
        onNewChat: _startNewLocalChat,
        onRefreshWorkspace: _loadWorkspacePanels,
        onPrepareCommit: () => _insertPrompt(
          'Review the current workspace changes and prepare a concise commit summary.',
        ),
        onRunGitAction: (action) => unawaited(_runGitAction(action)),
        onToggleTerminal: () {
          if (mobileLayout) {
            _openMobileTerminalSheet();
            return;
          }
          setState(() {
            _terminalVisible = !_terminalVisible;
            if (_terminalVisible) {
              _developerLogsVisible = false;
              _developerLogsTimer?.cancel();
              _developerLogsTimer = null;
            }
            if (_terminalVisible && _embeddedTerminals.isEmpty) {
              unawaited(_createTerminal());
            }
          });
        },
        onToggleDeveloperLogs: () {
          if (mobileLayout) {
            _openMobileDeveloperLogsSheet();
            return;
          }
          _setDeveloperLogsVisible(!_developerLogsVisible);
        },
        onTogglePaletteMode: widget.onTogglePaletteMode,
        onOpenServerControl: _showServerControlDialog,
        onPairRuntime: _showPairRuntimeDialog,
        onLeftSidebarDrag: (width) {
          setState(() {
            _leftSidebarWidth = width;
          });
        },
        onLeftSidebarReset: () {
          setState(() {
            _leftSidebarWidth = tcDefaultLeftSidebarWidth;
          });
        },
        onRightPanelDrag: (width) {
          setState(() {
            _rightPanelWidth = width;
          });
        },
        onRightPanelReset: () {
          setState(() {
            _rightPanelWidth = tcDefaultRightPanelWidth;
          });
        },
        onSelectTerminal: (id) {
          setState(() {
            _activeEmbeddedTerminalId = id;
          });
        },
        onCreateTerminal: _createTerminal,
        onCloseTerminal: _closeTerminal,
        onClearTerminal: _clearActiveTerminalHistory,
        onTerminalWidthDrag: (width) {
          setState(() {
            _terminalPanelWidth = width;
          });
        },
        onTerminalWidthReset: () {
          setState(() {
            _terminalPanelWidth = tcDefaultTerminalPanelWidth;
          });
        },
        onTerminalHeightDrag: (height) {
          setState(() {
            _terminalPanelHeight = height;
          });
        },
        onRefreshDeveloperLogs: () => _refreshDeveloperLogs(),
        onCloseDeveloperLogs: () => _setDeveloperLogsVisible(false),
      ),
      mobileProjectDrawer: _buildMobileProjectDrawer(),
      mobileReviewDrawer: _buildMobileReviewDrawer(),
      projectSidebarBuilder: (_) => _buildProjectSidebar(),
      reviewPanelBuilder: (_) => _buildReviewPanel(),
      mainSurface: showProviderManagerPage
          ? _buildProviderManagerPage()
          : showPluginsPage
              ? _buildPluginsPage()
              : showNewChatLanding
                  ? _buildNewChatLanding()
                  : _buildConversation(),
      composerBuilder: ({
        required padding,
        required mobileLayout,
      }) =>
          _buildComposer(
        padding: padding,
        mobileLayout: mobileLayout,
      ),
    );
  }
}
