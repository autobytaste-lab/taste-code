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
    this.account,
  });

  final TasteCodeApi api;
  final TasteCodeDeepLinkBridge? deepLinkBridge;
  final bool darkPanelsMode;
  final VoidCallback onTogglePaletteMode;
  final VoidCallback? onSignOut;
  final ClerkAccount? account;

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

class _RunningChatDisplaySession {
  _RunningChatDisplaySession({
    required this.chatId,
    required this.startedAt,
  });

  final String chatId;
  final DateTime startedAt;
  bool cancelled = false;
  bool allowRichContent = false;
  Timer? hydrationTimer;
  Timer? richContentTimer;

  bool get inInitialThrottleWindow =>
      DateTime.now().difference(startedAt) < const Duration(seconds: 2);

  void cancel() {
    cancelled = true;
    hydrationTimer?.cancel();
    richContentTimer?.cancel();
  }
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
  late final RunningChatConversationCache _runningChatCache;
  final _conversationSummariesRevision = ValueNotifier<int>(0);
  final _activeConversationRevision = ValueNotifier<int>(0);
  final _activeTurnRevision = ValueNotifier<int>(0);
  late final ChatPerformanceProbe _chatPerformanceProbe;
  final ChatPerformanceGovernor _chatPerformanceGovernor =
      const ChatPerformanceGovernor();
  late final DiagnosticsProbe _diagnosticsProbe;
  late final ProviderUsageProbe _providerUsageProbe;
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
  final _autoFollowedRunningChatIds = <String>{};
  final _chatHistoryLoadingWorkspaces = <String>{};
  final _hydratingChatIds = <String>{};
  final _refreshingChatDisplayStateIds = <String>{};
  final _reattachingRunningChatIds = <String>{};
  _RunningChatDisplaySession? _runningChatDisplaySession;
  final _loadingEarlierMessageIds = <String>{};
  final _loadingOlderActivityIds = <String>{};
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
  ProjectAutoByTasteState _projectAutoByTaste =
      const ProjectAutoByTasteState.inactive();
  StreamSubscription<ProjectAutoByTasteStreamEvent>? _autoByTasteSubscription;
  bool _autoByTasteConnected = false;
  bool _autoByTasteBusy = false;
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
  bool _settingsPageVisible = false;
  bool _schedulePageVisible = false;
  List<ScheduledChatTask> _scheduledChatTasks = const [];
  final ScheduledChatTaskStore _scheduledChatTaskStore =
      const ScheduledChatTaskStore();
  Timer? _scheduledChatTaskTimer;
  _SettingsDialogSection _settingsPageInitialSection =
      _SettingsDialogSection.all;
  bool _providerManagerSaving = false;
  bool _providerLoading = false;
  bool _modelLoading = false;
  bool _showProviderAndModel = true;
  bool _showThinkingBlocksInFullConversation = true;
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
  String _selectedXlsxArtifactPath = '';
  String _selectedFileViewerArtifactPath = '';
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
  int _scrollToBottomAttachRetries = 0;
  Timer? _scrollToBottomAttachRetryTimer;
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
  final _pendingInactiveAssistantText = <String, StringBuffer>{};
  final _pendingInactiveAssistantTextFirstWriteAt = <String, DateTime>{};
  Timer? _inactiveAssistantTextFlushTimer;
  static const _heldTextForceFlushTimeout = Duration(milliseconds: 500);

  /// Maximum in-memory conversations to retain. When exceeded the oldest
  /// non-active, non-running chat is dropped from the list (but its sidebar
  /// summary persists).  Helps prevent OOM when many chats accumulate.
  static const _maxChatsInMemory = 50;

  /// Size limit (bytes) for pending assistant text buffers. When exceeded,
  /// the oldest non-active buffers are truncated to prevent unbounded growth.
  static const _pendingAssistantTextSizeLimit = 50 * 1024; // 50 KB total
  /// Debounced notification state: coalesces multiple calls within the window
  /// into a single rebuild to prevent CPU spikes during fast streaming.
  final Set<String> _pendingNotifications = {};
  bool _notificationDrainScheduled = false;
  Timer? _notificationDebounceTimer;

  /// Queue a notification type for debounced dispatch. Multiple calls for the
  /// same type within the debounce window coalesce into a single dispatch.
  void _queueNotification(String type, {ChatConversation? chat}) {
    final normalizedType = switch (type) {
      'summaries' => 'conversationSummaries',
      'active' => 'activeConversation',
      'activeTurn' => 'activeTurn',
      _ when type.startsWith('turn:') => 'activeTurn',
      _ => type,
    };
    _pendingNotifications.add(normalizedType);
    final chatId = chat == null ? '' : canonicalChatHistoryId(chat.id);
    if (normalizedType == 'activeTurn' && chatId.isNotEmpty) {
      _pendingActiveTurnChatIds.add(chatId);
    }
    if (normalizedType == 'activeConversation') {
      final targetChatId =
          chatId.isNotEmpty ? chatId : canonicalChatHistoryId(_activeChatId);
      if (targetChatId.isNotEmpty) {
        _pendingActiveConversationChatIds.add(targetChatId);
      }
    }
    if (_notificationDrainScheduled) return;
    _notificationDrainScheduled = true;
    _notificationDebounceTimer = Timer(const Duration(milliseconds: 50), () {
      _notificationDrainScheduled = false;
      _drainNotifications();
    });
  }

  /// Pending chat ids for active conversation / turn notifications.
  ///
  /// These are intentionally keyed by conversation id instead of storing one
  /// mutable chat reference. Running turns can continue to enqueue updates while
  /// the user switches to a new chat. A delayed flush from the old chat must not
  /// rebuild the new active conversation surface or composer; otherwise the new
  /// chat appears to inherit the background chat's running state.
  final Set<String> _pendingActiveConversationChatIds = <String>{};
  final Set<String> _pendingActiveTurnChatIds = <String>{};

  /// Buffered stream event state mutations for debounced rebuild.
  /// Collects state changes from high-frequency events and applies them
  /// in a single setState call, preventing the rebuild storm.
  final List<_BufferedStreamEventUpdate> _streamEventStateUpdates = [];
  Timer? _streamingEventFlushTimer;
  bool _streamingEventFlushScheduled = false;

  /// Schedule a debounced rebuild that applies all buffered stream event
  /// state mutations in a single setState call.
  void _scheduleStreamEventFlush() {
    if (_streamingEventFlushScheduled) return;
    _streamingEventFlushScheduled = true;
    _streamingEventFlushTimer = Timer(
      const Duration(milliseconds: 100),
      () {
        _streamingEventFlushScheduled = false;
        _flushStreamEventState();
      },
    );
  }

  /// Apply all buffered stream event mutations in one batch.
  ///
  /// The vast majority of stream events only mutate conversation-surface state
  /// (message text/reasoning/tools, per-message `chat.status`). Those are
  /// applied directly and the conversation surface is refreshed via
  /// [_activeConversationRevision] (a ValueNotifier the surface listens to),
  /// avoiding a full home-shell rebuild ~10x/sec during tool loops.
  ///
  /// A minority of events also touch shell chrome (the `_session`/`_status`
  /// fields read by the title bar, or page-visibility flags that switch
  /// `mainSurface`). When any such update is in the batch we keep a real
  /// coalesced `setState` so that chrome refreshes too.
  void _flushStreamEventState() {
    if (_streamEventStateUpdates.isEmpty) return;
    final updates = List<_BufferedStreamEventUpdate>.from(
      _streamEventStateUpdates,
    );
    _streamEventStateUpdates.clear();
    if (!mounted) return;
    final affectsShellChrome =
        updates.any((update) => update.affectsShellChrome);
    void applyAll() {
      for (final update in updates) {
        update.mutate();
      }
    }

    if (affectsShellChrome) {
      // Shell chrome reads _status/_session/page flags from the home build, so
      // a real setState is required. The conversation surface rebuilds as part
      // of the same home build.
      setState(applyAll);
    } else {
      // Conversation-only mutation: run directly and refresh the surface via
      // its revision notifier instead of rebuilding the entire home shell.
      applyAll();
      _bumpActiveConversationRevisionForActiveChat();
    }
  }

  /// Buffer a state mutation from a stream event. Terminal events flush
  /// immediately via [forceFlush]. Set [affectsShellChrome] when the mutation
  /// touches home-shell chrome state (title bar `_status`/`_session`, page
  /// visibility flags) so the flush keeps a real setState for that batch.
  void _bufferStreamEventState(
    VoidCallback mutate, {
    bool forceFlush = false,
    bool affectsShellChrome = false,
  }) {
    _streamEventStateUpdates
        .add(_BufferedStreamEventUpdate(mutate, affectsShellChrome));
    if (forceFlush) {
      _flushStreamEventState();
    } else {
      _scheduleStreamEventFlush();
    }
  }

  /// Bump the active-conversation revision so the conversation surface (which
  /// listens to [_activeConversationRevision] via a ValueListenableBuilder)
  /// rebuilds without forcing a full home-shell setState. Stream-event flushes
  /// apply to the active chat, so we only bump when the active chat id is set.
  void _bumpActiveConversationRevisionForActiveChat() {
    if (!mounted) return;
    _chatPerformanceProbe.recordActiveConversationRevision();
    _activeConversationRevision.value += 1;
  }

  /// Drain all pending notifications without rebuilding the entire home shell.
  /// The affected subtrees listen to these revision notifiers directly; wrapping
  /// them in setState caused full-screen rebuilds for every stream tick when
  /// several chats were active.
  void _drainNotifications() {
    if (_pendingNotifications.isEmpty &&
        _pendingActiveConversationChatIds.isEmpty &&
        _pendingActiveTurnChatIds.isEmpty) {
      return;
    }
    final types = Set<String>.from(_pendingNotifications);
    _pendingNotifications.clear();
    final activeConversationChatIds = Set<String>.from(
      _pendingActiveConversationChatIds,
    );
    final activeTurnChatIds = Set<String>.from(_pendingActiveTurnChatIds);
    _pendingActiveConversationChatIds.clear();
    _pendingActiveTurnChatIds.clear();
    if (!mounted) return;
    final currentActiveChatId = canonicalChatHistoryId(_activeChatId);
    for (final type in types) {
      switch (type) {
        case 'conversationSummaries':
          _chatPerformanceProbe.recordSummaryRevision(
            reason: 'conversationSummary (batched)',
          );
          _conversationSummariesRevision.value += 1;
          break;
        case 'activeConversation':
          // Only rebuild the active conversation subtree when a notification was
          // queued for the conversation that is still active at drain time. This
          // keeps delayed updates from background/running chats isolated from a
          // newly selected empty chat.
          if (activeConversationChatIds.isEmpty ||
              activeConversationChatIds.contains(currentActiveChatId)) {
            _chatPerformanceProbe.recordActiveConversationRevision();
            _activeConversationRevision.value += 1;
          }
          break;
        case 'activeTurn':
          // activeTurn requires a chat id; applied below.
          break;
      }
    }
    if (activeTurnChatIds.contains(currentActiveChatId)) {
      _activeTurnRevision.value += 1;
    }
  }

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
  bool _providerUsageTabOpen = true;
  bool _googleWorkspaceTabOpen = false;
  bool _trellisTabOpen = true;
  bool _transcriberTabOpen = true;
  bool _gsdTabOpen = false;
  bool _sessionsTabOpen = false;
  bool _autoByTasteTabOpen = false;
  final _openPluginTabIds = <String>{};
  final _knownPluginTabIds = <String>{};
  final _markdownArtifactTabs = <_MarkdownArtifactTab>[];
  final _xlsxArtifactTabs = <_XlsxArtifactTab>[];
  final _fileViewerArtifactTabs = <_FileViewerArtifactTab>[];
  final _browserTabs = <_BrowserPanelTab>[];
  TasteCodeDeepLinkBridge? _deepLinkBridge;
  StreamSubscription<String>? _deepLinkSubscription;
  VoidCallback? _browserVisibilityListenerDisposer;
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
    enabled: kRealtimeVoiceEnabled,
  );
  String _pendingPronunciationMcpPrompt = '';
  final AudioPlayer _turnSummaryAudioPlayer = AudioPlayer();
  Timer? _cpuDiagnosticsTimer;
  ui.TimingsCallback? _cpuDiagnosticsFrameTimingsCallback;
  int _cpuDiagnosticsFrames = 0;
  int _cpuDiagnosticsSlowFrames16ms = 0;
  int _cpuDiagnosticsSlowFrames33ms = 0;
  int _cpuDiagnosticsSlowFrames100ms = 0;
  int _cpuDiagnosticsWorstFrameMs = 0;
  int _cpuDiagnosticsWorstBuildMs = 0;
  int _cpuDiagnosticsWorstRasterMs = 0;
  DateTime? _cpuDiagnosticsLastLogAt;
  ChatPerformanceCounters _cpuDiagnosticsLastCounters =
      const ChatPerformanceCounters();
  TasteCodeUiResourceSnapshot? _latestUiResourceSnapshot;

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
    _runningChatCache = RunningChatConversationCache();
    _chatPerformanceProbe = ChatPerformanceProbe();
    _diagnosticsProbe = DiagnosticsProbe();
    _providerUsageProbe = ProviderUsageProbe();
    _startCpuDiagnosticsLogging();
    _scrollController.addListener(_handleConversationScroll);
    _ensureLocalChat(activate: true);
    unawaited(_loadPersistedSidebarProjects());
    unawaited(_loadPersistedSidebarPinnedChats());
    unawaited(_loadPersistedSidebarUnreadCompletedChats());
    unawaited(_loadScheduledChatTasks());
    _startScheduledChatTaskPolling();
    unawaited(_restoreRunningChatsFromCache());
    _loadSession();
    _startServerStatusPolling();
    _startGitStatusRefreshPolling();
    _startDeepLinkBridge();
    // Register browser visibility change listener to detect when the tab
    // becomes visible again after being backgrounded. This is critical for
    // web because HTTP connections can silently die and timer throttling
    // delays server status checks.
    if (kIsWeb) {
      _browserVisibilityListenerDisposer =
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

  Future<void> _restoreRunningChatsFromCache() async {
    final snapshots = await _runningChatCache.load();
    if (!mounted || snapshots.isEmpty) {
      return;
    }
    var restoredAny = false;
    _setHomeState(() {
      for (final snapshot in snapshots) {
        final chat = snapshot.toConversation();
        final chatId = canonicalChatHistoryId(chat.id);
        if (chatId.isEmpty || _chatByIdAnyScope(chatId) != null) {
          continue;
        }
        _chats.add(chat);
        _conversationStore.activateHydrated(chat);
        _conversationStore.upsertSummary(
          ConversationSummary.fromChat(chat, active: false).copyWith(
            running: true,
            status: chat.status.trim().isEmpty ? 'running' : chat.status,
            hydrated: true,
          ),
        );
        restoredAny = true;
      }
      if (restoredAny) {
        _evictOldestInactiveChat();
      }
    });
    if (!restoredAny) {
      return;
    }
    _queueNotification('conversationSummaries');
    for (final snapshot in snapshots) {
      final chatId = canonicalChatHistoryId(snapshot.chatId);
      final chat = _chatByIdAnyScope(chatId);
      if (chat == null) {
        continue;
      }
      unawaited(_refreshChatDisplayState(chat.id, followLiveChat: true));
    }
  }

  void _persistRunningChatCache(ChatConversation chat) {
    final chatId = canonicalChatHistoryId(chat.id);
    if (chatId.isEmpty) {
      return;
    }
    if (chat.hasLiveWork) {
      unawaited(_runningChatCache.upsert(chat));
    } else {
      unawaited(_runningChatCache.remove(chatId));
    }
  }

  void _removeRunningChatCache(String chatId) {
    unawaited(_runningChatCache.remove(chatId));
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
    if (normalized.isEmpty || !mounted || !tasteCodePluginsEnabled) {
      return;
    }
    _setHomeState(() {
      _pendingMcpInstallDeepLink = normalized;
      _pluginsPageVisible = true;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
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

  void _startCpuDiagnosticsLogging() {
    if (_cpuDiagnosticsTimer != null) {
      return;
    }
    _cpuDiagnosticsLastLogAt = DateTime.now();
    _cpuDiagnosticsLastCounters = _chatPerformanceProbe.counters;
    void timingsCallback(List<ui.FrameTiming> timings) {
      for (final timing in timings) {
        final totalMs = timing.totalSpan.inMilliseconds;
        _cpuDiagnosticsFrames += 1;
        if (totalMs > 16) {
          _cpuDiagnosticsSlowFrames16ms += 1;
        }
        if (totalMs > 33) {
          _cpuDiagnosticsSlowFrames33ms += 1;
        }
        if (totalMs > 100) {
          _cpuDiagnosticsSlowFrames100ms += 1;
        }
        if (totalMs > _cpuDiagnosticsWorstFrameMs) {
          _cpuDiagnosticsWorstFrameMs = totalMs;
        }
        final buildMs = timing.buildDuration.inMilliseconds;
        if (buildMs > _cpuDiagnosticsWorstBuildMs) {
          _cpuDiagnosticsWorstBuildMs = buildMs;
        }
        final rasterMs = timing.rasterDuration.inMilliseconds;
        if (rasterMs > _cpuDiagnosticsWorstRasterMs) {
          _cpuDiagnosticsWorstRasterMs = rasterMs;
        }
      }
    }

    _cpuDiagnosticsFrameTimingsCallback = timingsCallback;
    WidgetsBinding.instance.addTimingsCallback(timingsCallback);
    _cpuDiagnosticsTimer = Timer.periodic(
      const Duration(seconds: 10),
      (_) => _emitCpuDiagnosticsLog(),
    );
    _emitCpuDiagnosticsLog(reason: 'start');
  }

  void _stopCpuDiagnosticsLogging() {
    _cpuDiagnosticsTimer?.cancel();
    _cpuDiagnosticsTimer = null;
    final timingsCallback = _cpuDiagnosticsFrameTimingsCallback;
    if (timingsCallback != null) {
      WidgetsBinding.instance.removeTimingsCallback(timingsCallback);
      _cpuDiagnosticsFrameTimingsCallback = null;
    }
    _emitCpuDiagnosticsLog(reason: 'stop');
  }

  void _emitCpuDiagnosticsLog({String reason = 'heartbeat'}) {
    final now = DateTime.now();
    final previousLogAt = _cpuDiagnosticsLastLogAt;
    final elapsed = previousLogAt == null
        ? const Duration(seconds: 10)
        : now.difference(previousLogAt);
    final elapsedSeconds =
        elapsed.inMilliseconds <= 0 ? 1.0 : elapsed.inMilliseconds / 1000.0;
    final counters = _chatPerformanceProbe.counters;
    final previousCounters = _cpuDiagnosticsLastCounters;
    final activeChat = _activeChat;
    final snapshot = _chatPerformanceSnapshotFor(activeChat);
    final activeTimers = <String>[
      if (_developerLogsTimer != null) 'developerLogs',
      if (_turnElapsedTimer != null) 'turnElapsed',
      if (_materializedAssistantViewFetchTimer != null) 'materializedViewFetch',
      if (_autoDiffRefreshTimer != null) 'autoDiffRefresh',
      if (_gitStatusRefreshTimer != null) 'gitStatusRefresh',
      if (_gitStatusRefreshDebounceTimer != null) 'gitStatusDebounce',
      if (_serverStatusTimer != null) 'serverStatus',
      if (_workforceSnapshotTimer != null) 'workforceSnapshot',
      if (_tabVisibilityCheckTimer != null) 'tabVisibilityCheck',
      if (_activeWorkforceUpdateTimer != null) 'activeWorkforceUpdate',
      if (_voiceRecordingTimer != null) 'voiceRecording',
    ];
    final resourceSnapshot = TasteCodeUiResourceSnapshot(
      timestamp: now,
      reason: reason,
      platform: kIsWeb ? 'web' : defaultTargetPlatform.name,
      elapsedSeconds: elapsedSeconds,
      frames: _cpuDiagnosticsFrames,
      fps: _cpuDiagnosticsFrames / elapsedSeconds,
      slowFrames16ms: _cpuDiagnosticsSlowFrames16ms,
      slowFrames33ms: _cpuDiagnosticsSlowFrames33ms,
      slowFrames100ms: _cpuDiagnosticsSlowFrames100ms,
      worstFrameMs: _cpuDiagnosticsWorstFrameMs,
      worstBuildMs: _cpuDiagnosticsWorstBuildMs,
      worstRasterMs: _cpuDiagnosticsWorstRasterMs,
      homeBuildsDelta: counters.homeBuilds - previousCounters.homeBuilds,
      conversationBuildsDelta: counters.conversationSurfaceBuilds -
          previousCounters.conversationSurfaceBuilds,
      messageBuildsDelta:
          counters.messageBuilds - previousCounters.messageBuilds,
      summaryRevisionsDelta:
          counters.summaryRevisions - previousCounters.summaryRevisions,
      activeTurnRevisionsDelta: counters.activeConversationRevisions -
          previousCounters.activeConversationRevisions,
      streamFlushesDelta:
          counters.streamTextFlushes - previousCounters.streamTextFlushes,
      chatEventsDelta:
          (counters.activeChatEvents + counters.inactiveChatEvents) -
              (previousCounters.activeChatEvents +
                  previousCounters.inactiveChatEvents),
      activeTimers: List.unmodifiable(activeTimers),
      workforceSubscriptions: _workforceSubscriptions.length,
      workforceReconnectTimers: _workforceReconnectTimers.length,
      hydratingChats: _hydratingChatIds.length,
      pendingAssistantBuffers: _pendingAssistantText.length,
      chats: _chats.length,
      memoryRssBytes: kIsWeb ? null : io.ProcessInfo.currentRss,
      snapshot: snapshot,
    );
    _latestUiResourceSnapshot = resourceSnapshot;
    final logLine = '[ui_resource_diag] ${resourceSnapshot.toLogFields()}';

    debugPrint(logLine);
    unawaited(_writeUiLog(logLine));

    _cpuDiagnosticsLastLogAt = now;
    _cpuDiagnosticsLastCounters = counters;
    _cpuDiagnosticsFrames = 0;
    _cpuDiagnosticsSlowFrames16ms = 0;
    _cpuDiagnosticsSlowFrames33ms = 0;
    _cpuDiagnosticsSlowFrames100ms = 0;
    _cpuDiagnosticsWorstFrameMs = 0;
    _cpuDiagnosticsWorstBuildMs = 0;
    _cpuDiagnosticsWorstRasterMs = 0;
  }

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
    _runningChatDisplaySession?.cancel();
    _runningChatDisplaySession = null;
    for (final chatId in _pendingAssistantText.keys.toList()) {
      final chat = _chatByIdAnyScope(chatId);
      if (chat != null) {
        _flushPendingAssistantText(chat: chat, force: true);
      }
    }
    for (final chatId in _pendingInactiveAssistantText.keys.toList()) {
      final chat = _chatByIdAnyScope(chatId);
      if (chat != null) {
        _flushInactiveAssistantText(chat: chat, force: true);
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
    _scrollToBottomAttachRetryTimer?.cancel();
    _autoDiffRefreshTimer?.cancel();
    _gitStatusRefreshTimer?.cancel();
    _gitStatusRefreshDebounceTimer?.cancel();
    _scheduledChatTaskTimer?.cancel();
    _browserVisibilityListenerDisposer?.call();
    _browserVisibilityListenerDisposer = null;
    WidgetsBinding.instance.removeObserver(this);
    _tabVisibilityCheckTimer?.cancel();
    _serverStatusTimer?.cancel();
    _workforceSnapshotTimer?.cancel();
    _activeWorkforceUpdateTimer?.cancel();
    _autoByTasteSubscription?.cancel();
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
    _stopCpuDiagnosticsLogging();
    _diagnosticsProbe.dispose();
    _providerUsageProbe.dispose();
    _notificationDebounceTimer?.cancel();
    _streamingEventFlushTimer?.cancel();
    _inactiveAssistantTextFlushTimer?.cancel();
    super.dispose();
  }

  /// Evicts the oldest non-active, non-running chat from [_chats] when the
  /// in-memory list exceeds [_maxChatsInMemory].  Sidebar summaries are
  /// preserved.
  void _evictOldestInactiveChat() {
    if (_chats.length <= _maxChatsInMemory) {
      return;
    }
    final activeId = canonicalChatHistoryId(_activeChatId);
    // Find the oldest chat that is not active, not running, and terminal.
    for (final chat in _chats) {
      final id = canonicalChatHistoryId(chat.id);
      if (id == activeId) continue;
      if (chat.hasLiveWork) continue;
      if (!isTerminalConversationStatus(chat.status)) continue;
      _chats.remove(chat);
      _hydrationBufferedEvents.remove(id);
      return;
    }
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
    final showPluginsPage = tasteCodePluginsEnabled && _pluginsPageVisible;
    final showProviderManagerPage = _providerManagerPageVisible;
    final showSettingsPage = _settingsPageVisible;
    final showScheduledPage = _schedulePageVisible;
    final showStandalonePage = showPluginsPage ||
        showProviderManagerPage ||
        showSettingsPage ||
        showScheduledPage;
    final activeChat = _activeChat;
    final activeChatId = canonicalChatHistoryId(activeChat.id);
    final showNewChatLanding = shouldShowNewChatLandingForChat(
      chat: activeChat,
      summary: _conversationStore.summaryFor(activeChatId),
      showStandalonePage: showStandalonePage,
      hydrating: _hydratingChatIds.contains(activeChatId),
    );
    final mobileLayout = isMobileLayout(context);
    return _TasteCodeHomeShell(
      state: _TasteCodeHomeShellState(
        scaffoldKey: _scaffoldKey,
        title: showSettingsPage
            ? 'Settings'
            : showProviderManagerPage
                ? 'Brain'
                : showScheduledPage
                    ? 'Scheduled chats'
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
        developerLogsAvailable: tasteCodeDeveloperLogsEnabled,
        developerLogsVisible:
            tasteCodeDeveloperLogsEnabled && _developerLogsVisible,
        developerLogsLoading:
            tasteCodeDeveloperLogsEnabled && _developerLogsLoading,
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
          if (!tasteCodeDeveloperLogsEnabled) {
            return;
          }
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
        onRefreshDeveloperLogs: tasteCodeDeveloperLogsEnabled
            ? () => _refreshDeveloperLogs()
            : () async {},
        onCloseDeveloperLogs: () => _setDeveloperLogsVisible(false),
      ),
      mobileProjectDrawer: _buildMobileProjectDrawer(),
      mobileReviewDrawer: _buildMobileReviewDrawer(),
      projectSidebarBuilder: (_) => _buildProjectSidebar(),
      reviewPanelBuilder: (_) => _buildReviewPanel(),
      mainSurface: showSettingsPage
          ? _buildSettingsPage()
          : showProviderManagerPage
              ? _buildProviderManagerPage()
              : showScheduledPage
                  ? _buildScheduledChatTasksPage()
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

/// A buffered stream-event mutation paired with whether it touches home-shell
/// chrome (title bar status/session, page-visibility flags). See
/// [_TasteCodeHomeState._flushStreamEventState].
class _BufferedStreamEventUpdate {
  const _BufferedStreamEventUpdate(this.mutate, this.affectsShellChrome);

  final VoidCallback mutate;
  final bool affectsShellChrome;
}
