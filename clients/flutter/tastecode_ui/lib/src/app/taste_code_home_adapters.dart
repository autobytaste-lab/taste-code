// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeAdapters on _TasteCodeHomeState {
  Widget _buildProjectSidebar() {
    return ValueListenableBuilder<int>(
      valueListenable: _conversationSummariesRevision,
      builder: (context, _, __) => _buildProjectSidebarContent(),
    );
  }

  Widget _buildProjectSidebarContent() {
    return _ProjectSidebar(
      projects: _sidebarProjects,
      standaloneChats: _standaloneChatHistory,
      historyByWorkspace: {
        for (final project in _sidebarProjects)
          normalizeWorkspacePath(project.path):
              _projectChatHistoryForWorkspace(project.path),
      },
      expandedProjectPaths: _expandedProjectPaths,
      pinnedChatIds: _pinnedSidebarChatIds,
      unreadCompletedChatIds: _unreadCompletedSidebarChatIds,
      historyLoadingWorkspaces: _chatHistoryLoadingWorkspaces,
      searchController: _sidebarSearchController,
      searchFocusNode: _sidebarSearchFocusNode,
      searchQuery: _sidebarSearch,
      onSearchChanged: (value) {
        _setHomeState(() {
          _sidebarSearch = value;
        });
      },
      onNewChat: _startNewLocalChat,
      onNewStandaloneChat: _startNewStandaloneChat,
      onAddProject: _openAddProjectDialog,
      onOpenProjectFolder: _openProjectFolderDialog,
      onOpenProject: _openSidebarProject,
      onRevealProject: _revealSidebarProject,
      onCloseProject: _closeSidebarProject,
      onToggleProjectHistory: _toggleProjectHistory,
      onOpenHistory: _openProjectHistory,
      onOpenStandaloneChat: _openStandaloneChat,
      onTogglePinnedChat: _toggleSidebarChatPinned,
      isChatPinned: _isSidebarChatPinned,
      onArchiveHistory: _archiveProjectChatHistory,
      onArchiveAllHistory: _archiveAllProjectChatHistory,
      onOpenSettings: _openSettingsTab,
      onOpenProviderManager: _openProviderManagerPage,
      onOpenScheduledChats: _openScheduledChatTasksPage,
      onOpenPlugins: tasteCodePluginsEnabled ? _openPluginsPage : () async {},
      onRefresh: _loadWorkspacePanels,
      settings: _settings,
      account: widget.account,
      performanceProbe: _chatPerformanceProbe,
    );
  }

  Widget _buildProviderManagerPage() {
    return _ProviderManagerPage(
      settings:
          _settings?.workspace.settings ?? WorkspaceSettingsBody.defaults(),
      secrets:
          _settings?.workspace.secrets ?? const <String, SettingsSecretState>{},
      parseError: _settings?.parseError.trim() ?? '',
      saving: _providerManagerSaving,
      onSave: _saveProviderManagerSettings,
      onFetchModels: _brainConfigApi.fetchProviderModelsForConfig,
      probe: _providerUsageProbe,
      api: _api,
    );
  }

  Widget _buildSettingsPage() {
    return _SettingsDialogStyle(
      child: _SettingsDialog(
        settings: _settings,
        onboardingStatus: _onboardingStatus,
        onboardingLoading: _onboardingLoading,
        onboardingError: _onboardingError,
        permissionMode: _activePermissionMode,
        showProviderAndModel: _showProviderAndModel,
        showThinkingBlocksInFullConversation:
            _showThinkingBlocksInFullConversation,
        onReload: _fetchAndApplySettings,
        onRefreshOnboarding: _refreshOnboardingStatus,
        onOpenProviderSetup: _openProviderManagerPage,
        onFetchTailnetStatus: _fetchTailnetStatus,
        onFetchTailnetDevices: _fetchTailnetDevices,
        onFetchTailnetUsers: _fetchTailnetUsers,
        onFetchTailnetPolicyPreview: _fetchTailnetPolicyPreview,
        onFetchSessionPersistence: _fetchSessionPersistenceStatus,
        onRunSessionPersistenceAction: _runSessionPersistenceAction,
        onValidateRawSettings: _validateRawSettingsJSON,
        onSaveRawSettings: _saveRawSettingsJSON,
        onSaveWorkspaceSettings: _saveWorkspaceSettings,
        onFetchProviderModelsForConfig:
            _brainConfigApi.fetchProviderModelsForConfig,
        onShowProviderAndModelChanged: _setShowProviderAndModel,
        onShowThinkingBlocksInFullConversationChanged:
            _setShowThinkingBlocksInFullConversation,
        embedded: true,
        initialSection: _settingsPageInitialSection,
        showTechnicalSettings: true,
        onSignOut: widget.onSignOut,
      ),
    );
  }

  Widget _buildPluginsPage() {
    return _PluginMarketplacePage(
      plugins: tasteCodePluginsEnabled && tasteCodePluginRightPanelEnabled
          ? List.unmodifiable(_plugins)
          : const [],
      skills: tasteCodeSkillsEnabled ? List.unmodifiable(_skills) : const [],
      selectedSkill: _selectedSkill,
      skillsLoading: tasteCodeSkillsEnabled && _skillsLoading,
      skillsSaving: _skillsSaving,
      skillsError: _skillsError,
      runtimeBaseUrl: _api.baseUrl,
      onRefresh: _loadPlugins,
      onSetEnabled: _setPluginEnabled,
      onCreateMcpGuide: _createPluginMcpGuide,
      onSetPluginMcpValue: _api.setPluginMcpSecret,
      onCallPluginMcpTool: ({
        required pluginId,
        required serverName,
        required toolName,
        arguments,
      }) =>
          _api.callPluginMcpTool(
        pluginId: pluginId,
        serverName: serverName,
        toolName: toolName,
        arguments: arguments ?? const {},
      ),
      onBeginMcpOAuth: _api.beginPluginMcpOAuth,
      onFetchTikTokMcpOAuthCallback: _api.fetchTikTokMcpOAuthCallback,
      onFetchMcpProviders: _loadMcpProviders,
      onFetchMcpDoctor: _api.fetchMcpDoctor,
      onFetchMcpProviderCatalog: _api.fetchMcpProviderCatalog,
      onPreviewMcpProviderDeepLink: _api.previewMcpProviderDeepLink,
      onInstallMcpProviderTemplate: _installMcpProviderTemplate,
      onInstallMcpProviderCustom: _api.installMcpProviderCustom,
      onSetMcpProviderEnabled: _setMcpProviderEnabled,
      onSetMcpProviderApprovalPolicy: _setMcpProviderApprovalPolicy,
      onSetMcpProviderSecret: _setMcpProviderSecret,
      onRetryMcpProvider: _retryMcpProvider,
      onBeginMcpProviderOAuth: _api.beginMcpProviderOAuth,
      mcpInstallDeepLink: _pendingMcpInstallDeepLink,
      onConsumeMcpInstallDeepLink: _consumeMcpInstallDeepLink,
      onRefreshSkills: tasteCodeSkillsEnabled ? _loadSkills : () async {},
      onFetchSkillMarketplaceCatalog: ({
        required repository,
        ref = '',
      }) =>
          _api.fetchSkillMarketplaceCatalog(
        repository: repository,
        ref: ref,
        cwd: _activeWorkspacePath,
      ),
      onInstallSkillMarketplaceSkills: ({
        required repository,
        required skills,
        ref = '',
        force = false,
      }) =>
          _api.installSkillMarketplaceSkills(
        repository: repository,
        skills: skills,
        ref: ref,
        force: force,
        cwd: _activeWorkspacePath,
      ),
      onSelectSkill: _selectSkill,
      onCreateSkill: _createSkill,
      onSaveSkill: _saveSkill,
      onDeleteSkill: _deleteSkill,
      onCopySkill: _copySkill,
      onRunSkill: _runSkillInNewChat,
      onAddSkillToChat: _addSkillToCurrentChat,
      onStartPluginSetup: _startPluginSetupPrompt,
      onReturnToChat: () {
        _setHomeState(() {
          _pluginsPageVisible = false;
          _providerManagerPageVisible = false;
          _settingsPageVisible = false;
          _schedulePageVisible = false;
          _status = _busy ? 'running' : 'ready';
        });
        _focusNode.requestFocus();
      },
    );
  }

  Widget _buildReviewPanel() {
    return _ReviewPanel(
      diff: _diff,
      todos: _visibleTodos,
      latestTurnSummary: _latestTurnChangeSummary,
      latestTurnChangeControls: _latestTurnChangeControls,
      selectedArtifactPath: _selectedArtifactPath,
      selectedMarkdownArtifactPath: _selectedMarkdownArtifactPath,
      selectedXlsxArtifactPath: _selectedXlsxArtifactPath,
      selectedFileViewerArtifactPath: _selectedFileViewerArtifactPath,
      markdownTabs: List.unmodifiable(_markdownArtifactTabs),
      xlsxTabs: List.unmodifiable(_xlsxArtifactTabs),
      fileViewerTabs: List.unmodifiable(_fileViewerArtifactTabs),
      browserTabs: List.unmodifiable(_browserTabs),
      selectedBrowserTabId: _selectedBrowserTabId,
      plugins: List.unmodifiable(_plugins),
      openPluginTabIds:
          tasteCodePluginsEnabled && tasteCodePluginRightPanelEnabled
              ? Set.unmodifiable(_openPluginTabIds)
              : const <String>{},
      selectedPluginTabId:
          tasteCodePluginsEnabled && tasteCodePluginRightPanelEnabled
              ? _selectedPluginTabId
              : '',
      mode: _reviewMode,
      reviewDiffScope: _reviewDiffScope,
      todosTabOpen: _todosTabOpen,
      reviewTabOpen: _reviewTabOpen,
      filesTabOpen: _filesTabOpen,
      workforce: trackedWorkforceForChat(_activeChat),
      turnWorkSummaries: turnWorkSummariesForReviewPanel(_activeChat),
      workforceTabOpen: _workforceTabOpen,
      onStopTeam: _stopWorkforceTeam,
      settingsTabOpen: _settingsTabOpen,
      tailscaleTabOpen: _tailscaleTabOpen,
      monitorTabOpen: _monitorTabOpen,
      diagnosticsTabOpen: tasteCodeDeveloperLogsEnabled && _diagnosticsTabOpen,
      providerUsageTabOpen: _providerUsageTabOpen,
      googleWorkspaceTabOpen: _googleWorkspaceTabOpen,
      providerUsageProbe: _providerUsageProbe,
      providerUsageActiveModelRoute: _activeChat.modelRoute,
      providerUsageProviderChoices: _providerChoices,
      providerUsageModelChoices: _modelChoices,
      onRefreshProviderUsage: () => _providerUsageProbe.refresh(_api),
      trellisTabOpen: _trellisTabOpen,
      transcriberTabOpen: _transcriberTabOpen,
      diagnosticsProbe: _diagnosticsProbe,
      runtimeSession: _session,
      runtimeServerOnline: _serverOnline,
      runtimeServerStatusDetail: _serverStatusDetail,
      runtimeActiveContext: _activeChat.context,
      runtimePerformanceCounters:
          _chatPerformanceProbe.enabled ? _chatPerformanceProbe.counters : null,
      runtimeResourceSnapshot: _latestUiResourceSnapshot,
      gsdTabAvailable: _gsdTabAvailable,
      gsdTabOpen: _gsdTabOpen,
      projectName: _projectName,
      workspacePath: _workspacePath,
      projectRoot: _projectRoot,
      settings: _settings,
      onboardingStatus: _onboardingStatus,
      onboardingLoading: _onboardingLoading,
      onboardingError: _onboardingError,
      permissionMode: _activePermissionMode,
      showProviderAndModel: _showProviderAndModel,
      showThinkingBlocksInFullConversation:
          _showThinkingBlocksInFullConversation,
      onReloadSettings: _fetchAndApplySettings,
      onRefreshOnboarding: _refreshOnboardingStatus,
      onOpenProviderSetup: _openProviderManagerPage,
      onFetchTailnetStatus: _fetchTailnetStatus,
      onFetchTailnetDevices: _fetchTailnetDevices,
      onFetchTailnetUsers: _fetchTailnetUsers,
      onFetchTailnetPolicyPreview: _fetchTailnetPolicyPreview,
      onFetchSessionPersistence: _fetchSessionPersistenceStatus,
      onRunSessionPersistenceAction: _runSessionPersistenceAction,
      onValidateRawSettings: _validateRawSettingsJSON,
      onSaveRawSettings: _saveRawSettingsJSON,
      onSaveWorkspaceSettings: _saveWorkspaceSettings,
      onFetchProviderModelsForConfig:
          _brainConfigApi.fetchProviderModelsForConfig,
      onFetchVLLMMonitorStatus: _api.fetchVLLMMonitorStatus,
      onShowProviderAndModelChanged: _setShowProviderAndModel,
      onShowThinkingBlocksInFullConversationChanged:
          _setShowThinkingBlocksInFullConversation,
      onInsertGsdPrompt: _insertPrompt,
      onRunGsdPrompt: _submitPrompt,
      autoByTasteState: _projectAutoByTaste,
      autoByTasteConnected: _autoByTasteConnected,
      autoByTasteBusy: _autoByTasteBusy,
      autoByTasteTabAvailable: _autoByTasteTabAvailable,
      autoByTasteTabOpen: _autoByTasteTabOpen,
      onModeChanged: (mode) {
        if (mode == ReviewPanelMode.settings) {
          _openSettingsTab();
          return;
        }
        _setHomeState(() {
          _reviewMode = mode;
          if (mode == ReviewPanelMode.todos) {
            _todosTabOpen = true;
          } else if (mode == ReviewPanelMode.review) {
            _reviewTabOpen = true;
          } else if (mode == ReviewPanelMode.files) {
            _filesTabOpen = true;
          } else if (mode == ReviewPanelMode.workforce) {
            _workforceTabOpen = true;
          } else if (mode == ReviewPanelMode.tailscale) {
            _tailscaleTabOpen = true;
          } else if (mode == ReviewPanelMode.monitor) {
            _monitorTabOpen = true;
          } else if (mode == ReviewPanelMode.diagnostics) {
            if (!tasteCodeDeveloperLogsEnabled) {
              return;
            }
            _diagnosticsTabOpen = true;
          } else if (mode == ReviewPanelMode.providerUsage) {
            _providerUsageTabOpen = true;
          } else if (mode == ReviewPanelMode.googleWorkspace) {
            _googleWorkspaceTabOpen = true;
          } else if (mode == ReviewPanelMode.trellis) {
            _trellisTabOpen = true;
          } else if (mode == ReviewPanelMode.transcriber) {
            _transcriberTabOpen = true;
          } else if (mode == ReviewPanelMode.sessions) {
            _sessionsTabOpen = true;
          } else if (mode == ReviewPanelMode.gsd) {
            _gsdTabOpen = true;
          } else if (mode == ReviewPanelMode.AutoByTaste) {
            _autoByTasteTabOpen = true;
          }
        });
      },
      onReviewDiffScopeChanged: (scope) {
        _setHomeState(() {
          _reviewDiffScope = scope;
          _reviewTabOpen = true;
          _reviewMode = ReviewPanelMode.review;
          _rightPanelVisible = true;
        });
        if (scope == ReviewDiffScope.defaultBranch) {
          unawaited(_refreshDiff());
        }
      },
      onSelectMarkdown: (path) {
        _setHomeState(() {
          _selectedMarkdownArtifactPath = path;
          _reviewMode = ReviewPanelMode.markdown;
        });
      },
      onSelectXlsx: (path) {
        _setHomeState(() {
          _selectedXlsxArtifactPath = path;
          _reviewMode = ReviewPanelMode.xlsx;
        });
      },
      onSelectFileViewer: (path) {
        _setHomeState(() {
          _selectedFileViewerArtifactPath = path;
          _reviewMode = ReviewPanelMode.fileViewer;
        });
      },
      onSelectBrowserTab: (id) {
        _setHomeState(() {
          _selectedBrowserTabId = id;
          _reviewMode = ReviewPanelMode.browser;
        });
      },
      onSelectPluginTab: _selectPluginSidebarTab,
      onOpenBrowserTarget: (target) {
        _showBrowserInRightPanel(target);
      },
      onCloseBrowserTab: (id) {
        _closeRightPanelCapability('browser', tabId: id);
      },
      onClosePluginTab: _closePluginSidebarTab,
      onRestorePluginTab: _restorePluginSidebarTab,
      onOpenBrowserTabExternally: (tab) {
        unawaited(_openExternalBrowserTarget(tab.uri.toString()));
      },
      onSubmitBrowserElementPrompt: _submitBrowserElementPrompt,
      onCloseMode: _closeRightPanelMode,
      onRestoreMode: _restoreRightPanelMode,
      onStartAutoByTaste: _startProjectAutoByTaste,
      onStartTransformerAutoByTaste: _startProjectTransformerAutoByTaste,
      onRequestAutoByTasteMilestone: _requestProjectAutoByTasteMilestone,
      onApproveAutoByTaste: _approveProjectAutoByTaste,
      onRefreshAutoByTaste: _loadProjectAutoByTaste,
      onRunPluginAction: _runPluginSidebarAction,
      onCloseMarkdown: (path) {
        _closeRightPanelCapability('markdown', tabId: path);
      },
      onCloseXlsx: (path) {
        _closeRightPanelCapability('xlsx', tabId: path);
      },
      onCloseFileViewer: (path) {
        _closeRightPanelCapability('file-viewer', tabId: path);
      },
      onRefresh: _refreshDiff,
      onCollapseRightPanel: () {
        _setHomeState(() {
          _rightPanelVisible = false;
          _rightPanelExpanded = false;
        });
      },
      rightPanelExpanded: _rightPanelExpanded,
      rightPanelExpandable: !isMobileLayout(context),
      onToggleRightPanelExpanded: () {
        _setHomeState(() {
          _rightPanelVisible = true;
          _rightPanelExpanded = !_rightPanelExpanded;
        });
      },
      performanceProbe: _chatPerformanceProbe,
      onReadMarkdownArtifact: (tab) {
        return _api.fetchFileContent(
          tab.reviewPath,
          cwd: _workspacePath,
        );
      },
      onReadXlsxArtifact: (tab) {
        return _api.fetchWorkspaceFileBytes(
          tab.reviewPath,
          cwd: _workspacePath,
        );
      },
      onSaveXlsxArtifact: (tab, bytes) async {
        await _api.saveWorkspaceFileBytes(
          tab.reviewPath,
          bytes,
          cwd: _workspacePath,
        );
        if (mounted) {
          showTasteCodeToast(context, 'Saved ${tab.reviewPath}');
        }
      },
      onRefreshWorkspaceFiles: () => _api.fetchFiles(
        depth: 6,
        cwd: _workspacePath,
      ),
      onOpenWorkspaceFile: (path, app) => _openWorkspaceFile(path, app),
      onSignOut: widget.onSignOut,
    );
  }

  Widget _buildMobileProjectDrawer() {
    final width = MediaQuery.sizeOf(context).width;
    return SafeArea(
      bottom: false,
      child: SizedBox(
        width: math.min(width * 0.88, 360.0),
        child: _buildProjectSidebar(),
      ),
    );
  }

  Widget _buildMobileReviewDrawer() {
    final width = MediaQuery.sizeOf(context).width;
    return SafeArea(
      bottom: false,
      child: SizedBox(
        width: math.min(width * 0.94, 420.0),
        child: _buildReviewPanel(),
      ),
    );
  }

  Future<void> _openMobileTerminalSheet() async {
    if (_embeddedTerminals.isEmpty) {
      await _createTerminal();
    }
    if (!mounted) {
      return;
    }
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (context) {
        final size = MediaQuery.sizeOf(context);
        return SafeArea(
          top: false,
          child: SizedBox(
            height: size.height * 0.72,
            child: _TerminalPanel(
              terminals: _embeddedTerminals,
              activeTerminalId: _activeEmbeddedTerminal?.id,
              onSelectTerminal: (id) {
                _setHomeState(() {
                  _activeEmbeddedTerminalId = id;
                });
              },
              onCreateTerminal: _createTerminal,
              onCloseTerminal: _closeTerminal,
              onClear: _clearActiveTerminalHistory,
              onResizeHeight: (_) {},
              readOnly: true,
            ),
          ),
        );
      },
    );
  }

  Future<void> _openMobileDeveloperLogsSheet() async {
    await _refreshDeveloperLogs();
    if (!mounted) {
      return;
    }
    Timer? mobileLogsTimer;
    try {
      await showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        backgroundColor: Colors.transparent,
        builder: (context) {
          return StatefulBuilder(
            builder: (context, setSheetState) {
              mobileLogsTimer ??=
                  Timer.periodic(const Duration(seconds: 2), (_) async {
                if (!mounted || !context.mounted) {
                  return;
                }
                await _refreshDeveloperLogs(quiet: true);
                if (context.mounted) {
                  setSheetState(() {});
                }
              });
              final size = MediaQuery.sizeOf(context);
              return SafeArea(
                top: false,
                child: SizedBox(
                  height: size.height * 0.72,
                  child: _DeveloperLogsPanel(
                    logs: _developerLogs,
                    sources: _developerLogSources,
                    scope: _developerLogScope,
                    error: _developerLogsError,
                    loading: _developerLogsLoading,
                    onRefresh: () async {
                      await _refreshDeveloperLogs();
                      if (context.mounted) {
                        setSheetState(() {});
                      }
                    },
                    onClose: () => Navigator.of(context).maybePop(),
                  ),
                ),
              );
            },
          );
        },
      );
    } finally {
      mobileLogsTimer?.cancel();
    }
  }

  RuntimeAsk? get _activePendingQuizAsk {
    if (_activeChatId.isEmpty) {
      return null;
    }
    for (final message in _activeChat.messages.reversed) {
      if (message.role != MessageRole.assistant) {
        continue;
      }
      for (final ask in message.asks.reversed) {
        if (!ask.answered &&
            (ask.options.isNotEmpty ||
                askQuickAnswerSuggestions(ask, assistantText: message.copyText)
                    .isNotEmpty)) {
          return ask;
        }
      }
    }
    return null;
  }

  String get _activePendingQuizAskAssistantText {
    final pending = _activePendingQuizAsk;
    if (pending == null) {
      return '';
    }
    for (final message in _activeChat.messages.reversed) {
      if (message.role != MessageRole.assistant) {
        continue;
      }
      if (message.asks.any((ask) =>
          identical(ask, pending) ||
          (pending.id.trim().isNotEmpty && ask.id == pending.id))) {
        return message.copyText;
      }
    }
    return '';
  }

  Widget _buildComposer({
    EdgeInsetsGeometry padding = const EdgeInsets.fromLTRB(28, 8, 28, 20),
    bool mobileLayout = false,
  }) {
    final isNewChat = _activeChatId.isEmpty;
    return _Composer(
      controller: _inputController,
      focusNode: _focusNode,
      busy: _busy,
      session: _session,
      activeModelRoute: _activeChat.modelRoute,
      gitStatus: _gitStatus,
      turnChangeSummary: _composerTurnChangeSummary,
      permissionMode: _activePermissionMode,
      turnEconomyMode: _turnEconomyMode,
      chatThinkingMode: _chatThinkingMode,
      vllmTemperature: _vllmTemperature,
      contextWindow: _context,
      status: _status,
      providerChoices: _providerChoices,
      modelChoices: _modelChoices,
      providerLoading: _providerLoading,
      modelLoading: _modelLoading,
      providerError: _providerError,
      modelError: _modelError,
      showProviderAndModel: _showProviderAndModel,
      isNewChat: isNewChat,
      todos: _activeTodoPopupTodos,
      pendingAsk: _activePendingQuizAsk,
      pendingAskAssistantText: _activePendingQuizAskAssistantText,
      attachments: _pendingAttachments,
      queuedInputs: _queuedInputs,
      skills: tasteCodeSkillsEnabled ? List.unmodifiable(_skills) : const [],
      activeSkills: tasteCodeSkillsEnabled
          ? List.unmodifiable(_activeChat.activeSkills)
          : const [],
      skillsLoading: tasteCodeSkillsEnabled && _skillsLoading,
      dropActive: !mobileLayout && _attachmentDropActive,
      voiceRecording: _voiceRecording,
      voiceTranscribing: _voiceTranscribing,
      voiceComposerStatus: _voiceComposerStatus,
      mobileLayout: mobileLayout,
      padding: padding,
      uiMode: _uiMode,
      onSelectUIMode: _setUIMode,
      onInsertQuickPrompt: _insertPrompt,
      onPickAttachments: _pickAttachments,
      onPickVoiceAudio: _toggleVoiceRecording,
      onOpenPlugins: tasteCodePluginsEnabled ? _openPluginsPage : () async {},
      onRefreshSkills: tasteCodeSkillsEnabled ? _loadSkills : () async {},
      onAddSkillToChat: (skill) => unawaited(_addSkillToCurrentChat(skill)),
      onFilesDropped: (files) => unawaited(_addAttachmentFiles(files)),
      onPasteImage: _pasteClipboardImage,
      onRemoveAttachment: _removeAttachment,
      onRemoveQueuedInput: _removeQueuedInput,
      onSendQueuedInputAsSteer: _sendQueuedInputAsSteer,
      onAnswerAsk: _answerAsk,
      onRemoveActiveSkill: _removeActiveSkillFromChat,
      onDropActiveChanged: _setAttachmentDropActive,
      onSelectPermissionMode: _setPermissionMode,
      onSelectTurnEconomyMode: _setTurnEconomyMode,
      onSelectChatThinkingMode: _setChatThinkingMode,
      onSelectVllmTemperature: _setVllmTemperature,
      onSelectProvider: _switchProvider,
      onSelectModel: _switchModel,
      onCheckoutBranch: _checkoutGitBranch,
      onStopTurn: _stopActiveChatTurn,
      onSubmit: _sendCurrentInput,
    );
  }

  Widget _buildNewChatLanding() {
    return _TasteCodeNewChatLanding(
      projectName: _projectName,
      composer: _buildComposer(
        padding: EdgeInsets.zero,
        mobileLayout: isMobileLayout(context),
      ),
      onInsertPrompt: _insertPrompt,
    );
  }

  Widget _buildConversation() {
    // The conversation surface listens to [_activeConversationRevision] so it
    // can rebuild on its own cadence (driven by stream-event flushes) without
    // forcing a full home-shell setState ~10x/sec during tool loops. Shell-level
    // state (title/status/page flags) still rebuilds the home via its own
    // setState; only the conversation subtree is decoupled here.
    return ValueListenableBuilder<int>(
      valueListenable: _activeConversationRevision,
      builder: (context, _, __) {
        final chat = _activeChat;
        final performanceDecision = _evaluateChatPerformance(chat);
        if (chat.hasLiveWork || chat.busy) {
          _recordConversationOrderTrace(
            chat: chat,
            phase: 'active-running-build',
          );
          _recordRunningVsHydratedConversationTrace(
            chat: chat,
            phase: 'active-running-build',
          );
        }
        final completedHistoryReplay = !chat.hasLiveWork &&
            !chat.busy &&
            chat.messages.any(chatMessageHasCompletedHistoryWork);
        return _TasteCodeConversationSurface(
          chatId: canonicalChatHistoryId(chat.id),
          hydrationError: _chatHydrationErrors[_activeChatId],
          hydrating:
              _hydratingChatIds.contains(canonicalChatHistoryId(chat.id)),
          running: chat.busy || chat.hasLiveWork,
          messages: chat.messages,
          compactAssistantHistory: true,
          completedHistoryReplay: completedHistoryReplay,
          showCompletedHistoryThinkingBlocks:
              _showThinkingBlocksInFullConversation,
          activeTurnRevision: _activeTurnRevision,
          scrollController: _scrollController,
          showScrollToBottomButton: _showScrollToBottomButton,
          workspacePath: chat.workspacePath,
          runtimeBaseUrl: _api.baseUrl,
          onAnswerAsk: _answerAsk,
          onStopTurn: _stopActiveChatTurn,
          onScrollToBottom: _jumpToLatestMessage,
          onRightPanelCommand: _handleRightPanelCommand,
          onOpenArtifact: _openArtifact,
          turnChangeControlsForMessage: _turnChangeControlsForMessage,
          performanceProbe: _chatPerformanceProbe,
          deferLatestAssistantRichContent:
              performanceDecision.deferLatestAssistantRichContent ||
                  _isSwitchingToRunningChat(chat.id),
          // Disable the streaming word-reveal blur under governor high pressure
          // to cut raster cost; the fade/slide reveal remains. Derived from the
          // same decision evaluated above (no second evaluation).
          reduceRevealMotion: performanceDecision.highPressure,
          hasMoreBefore: chat.hasMoreBefore,
          loadingEarlierMessages: _loadingEarlierMessageIds
              .contains(canonicalChatHistoryId(_activeChatId)),
          onLoadEarlierMessages: _loadEarlierMessagesForActiveChat,
          loadingOlderActivity: _loadingOlderActivityIds
              .contains(canonicalChatHistoryId(_activeChatId)),
          onLoadOlderActivity: _loadOlderActivityForActiveChat,
        );
      },
    );
  }

  _BrowserPanelTab? _showBrowserInRightPanel(String target) {
    if (!isBrowserPreviewableTarget(target)) {
      return null;
    }
    final tab = _BrowserPanelTab.fromTarget(target, _workspacePath);
    _setHomeState(() {
      final updatedTabs = upsertBrowserPanelTab(_browserTabs, tab);
      _browserTabs
        ..clear()
        ..addAll(updatedTabs);
      _selectedBrowserTabId = tab.id;
      _rightPanelVisible = true;
      _reviewMode = ReviewPanelMode.browser;
    });
    _openMobileRightPanelIfNeeded();
    return tab;
  }

  Future<void> _openExternalBrowserTarget(String target) async {
    try {
      await openExternalBrowser(target);
      if (!mounted) {
        return;
      }
      showTasteCodeToast(context, 'Opened in external browser');
    } catch (error) {
      if (!mounted) {
        return;
      }
      showTasteCodeToast(
        context,
        'Open browser failed: $error',
        error: true,
      );
    }
  }

  String _showArtifactInReview(String path) {
    final reviewPath = artifactReviewPath(path, _workspacePath);
    if (reviewPath.trim().isEmpty) {
      return '';
    }
    if (isBrowserPreviewablePath(reviewPath)) {
      return _showBrowserInRightPanel(reviewPath) == null ? '' : 'browser';
    }
    if (isMarkdownArtifactPath(reviewPath)) {
      final absolutePath = artifactAbsolutePath(reviewPath, _workspacePath);
      if (absolutePath.trim().isEmpty) {
        return '';
      }
      _setHomeState(() {
        final tab = _MarkdownArtifactTab.fromPath(
          reviewPath: reviewPath,
          absolutePath: absolutePath,
        );
        _markdownArtifactTabs
          ..removeWhere((item) => item.reviewPath == reviewPath)
          ..add(tab);
        _selectedMarkdownArtifactPath = reviewPath;
        _rightPanelVisible = true;
        _reviewMode = ReviewPanelMode.markdown;
      });
      _openMobileRightPanelIfNeeded();
      return 'markdown';
    }
    if (isXlsxArtifactPath(reviewPath)) {
      final absolutePath = artifactAbsolutePath(reviewPath, _workspacePath);
      if (absolutePath.trim().isEmpty) {
        return '';
      }
      _setHomeState(() {
        final tab = _XlsxArtifactTab.fromPath(
          reviewPath: reviewPath,
          absolutePath: absolutePath,
        );
        _xlsxArtifactTabs
          ..removeWhere((item) => item.reviewPath == reviewPath)
          ..add(tab);
        _selectedXlsxArtifactPath = reviewPath;
        _rightPanelVisible = true;
        _reviewMode = ReviewPanelMode.xlsx;
      });
      _openMobileRightPanelIfNeeded();
      return 'xlsx';
    }
    final absolutePath = artifactAbsolutePath(reviewPath, _workspacePath);
    if (absolutePath.trim().isEmpty) {
      return '';
    }
    _setHomeState(() {
      final tab = _FileViewerArtifactTab.fromPath(
        reviewPath: reviewPath,
        absolutePath: absolutePath,
      );
      _fileViewerArtifactTabs
        ..removeWhere((item) => item.reviewPath == reviewPath)
        ..add(tab);
      _selectedFileViewerArtifactPath = reviewPath;
      _rightPanelVisible = true;
      _reviewMode = ReviewPanelMode.fileViewer;
    });
    _openMobileRightPanelIfNeeded();
    return 'file-viewer';
  }

  String _showFileInReviewDiff(String path) {
    final reviewPath = artifactReviewPath(path, _workspacePath);
    if (reviewPath.trim().isEmpty) {
      return '';
    }
    _setHomeState(() {
      _selectedArtifactPath = reviewPath;
      _reviewDiffScope = reviewScopeForSelectedArtifact(
        currentScope: _reviewDiffScope,
        selectedPath: reviewPath,
        latestTurnSummary: _latestTurnChangeSummary,
      );
      _reviewTabOpen = true;
      _rightPanelVisible = true;
      _reviewMode = ReviewPanelMode.review;
    });
    if (_reviewDiffScope == ReviewDiffScope.defaultBranch && _diff == null) {
      unawaited(_refreshDiff());
    }
    _openMobileRightPanelIfNeeded();
    return 'review';
  }

  Future<void> _openWorkspaceFile(String path, String app) async {
    if (app == 'panel' || (app == 'default' && isXlsxArtifactPath(path))) {
      final opened = _showArtifactInReview(path);
      if (opened == 'xlsx') {
        return;
      }
    }
    try {
      final message = await _api.openWorkspaceFile(
        path,
        app: app,
        cwd: _workspacePath,
      );
      if (!mounted) {
        return;
      }
      showTasteCodeToast(context, message);
    } catch (error) {
      if (!mounted) {
        return;
      }
      showTasteCodeToast(
        context,
        'Open file failed: $error',
        error: true,
      );
    }
  }

  Future<void> _openArtifact(
    String path,
    ArtifactOpenAction action,
  ) async {
    final absolutePath = artifactAbsolutePath(path, _workspacePath);
    if (absolutePath.trim().isEmpty) {
      return;
    }
    if (action == ArtifactOpenAction.browserTab) {
      await _executeRightPanelCommand(
        RightPanelCommand.openArtifact(
          path: path,
          source: RightPanelCommandSource.userPanel,
          preferredSurface: 'browser',
        ),
      );
      return;
    }
    if (action == ArtifactOpenAction.finder) {
      final opened = _showArtifactInReview(path);
      if (opened.trim().isNotEmpty) {
        return;
      }
    }
    if (action == ArtifactOpenAction.externalBrowser) {
      await _openExternalBrowserTarget(Uri.file(absolutePath).toString());
      return;
    }
    if (action == ArtifactOpenAction.copyPath) {
      await Clipboard.setData(ClipboardData(text: absolutePath));
      if (mounted) {
        showTasteCodeToast(context, 'Artifact path copied');
      }
      return;
    }
    try {
      final result = await openArtifactPath(
        absolutePath,
        action,
      );
      if (!mounted) {
        return;
      }
      if (result.trim().isNotEmpty) {
        showTasteCodeToast(context, result);
      }
    } catch (error) {
      if (!mounted) {
        return;
      }
      showTasteCodeToast(
        context,
        'Open artifact failed: $error',
        error: true,
      );
    }
  }
}
