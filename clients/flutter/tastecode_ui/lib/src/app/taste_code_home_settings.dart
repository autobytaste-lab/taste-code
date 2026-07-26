// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeSettings on _TasteCodeHomeState {
  void _setShowProviderAndModel(bool value) {
    _setHomeState(() {
      _showProviderAndModel = value;
    });
  }

  void _setShowThinkingBlocksInFullConversation(bool value) {
    _setHomeState(() {
      _showThinkingBlocksInFullConversation = value;
    });
  }

  Future<RuntimeSettings?> _fetchAndApplySettings() async {
    try {
      final settings = await _brainConfigApi.fetchSettings();
      if (!mounted) {
        return settings;
      }
      _setHomeState(() {
        _settings = settings;
        _turnEconomyMode = _turnEconomyModeFromSettings(settings);
        _showThinkingBlocksInFullConversation = settings.workspace.settings
            .chatDisplay.showThinkingBlocksInFullConversation;
      });
      return settings;
    } catch (_) {
      // Settings are optional for older runtime servers.
      return null;
    }
  }

  Future<void> _showSettingsDialog({
    _SettingsDialogSection initialSection = _SettingsDialogSection.all,
  }) async {
    if (!mounted) {
      return;
    }
    await showDialog<void>(
      context: context,
      barrierColor: Colors.black.withValues(alpha: 0.46),
      builder: (context) => _SettingsDialogStyle(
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
          initialSection: initialSection,
          onSignOut: widget.onSignOut,
        ),
      ),
    );
  }

  void _openProviderManagerPage() {
    _setHomeState(() {
      _providerManagerPageVisible = true;
      _pluginsPageVisible = false;
      _status = 'brain settings';
    });
  }

  Future<TailnetRuntimeStatus> _fetchTailnetStatus() {
    return _api.fetchTailnetStatus();
  }

  Future<List<TailnetDevice>> _fetchTailnetDevices() {
    return _api.fetchTailnetDevices();
  }

  Future<List<TailnetUser>> _fetchTailnetUsers() {
    return _api.fetchTailnetUsers();
  }

  Future<TailnetPolicyPreview> _fetchTailnetPolicyPreview() {
    return _api.fetchTailnetPolicyPreview();
  }

  Future<SessionPersistenceStatus> _fetchSessionPersistenceStatus() {
    return _api.fetchSessionPersistence(cwd: _workspacePath);
  }

  Future<SessionPersistenceActionResult> _runSessionPersistenceAction(
    String action,
  ) async {
    _setHomeState(() {
      _status = action == sessionPersistenceActionRestoreSQLiteToJSONL
          ? 'restoring sessions'
          : 'migrating sessions';
    });
    try {
      final result = await _api.runSessionPersistenceAction(
        action,
        cwd: _workspacePath,
      );
      if (mounted) {
        _setHomeState(() {
          _status =
              'sessions updated: ${result.imported} imported, ${result.skipped} skipped';
        });
      }
      unawaited(_loadWorkspacePanels());
      return result;
    } catch (error) {
      if (mounted) {
        _setHomeState(() {
          _status = 'session persistence failed';
          _messages.add(
            ChatMessage.assistant('Session persistence failed: $error'),
          );
        });
      }
      rethrow;
    }
  }

  Future<void> _loadWorkspaces() async {
    final generation = ++_workspaceRegistryLoadGeneration;
    try {
      final workspaceList = await _api.fetchWorkspaces();
      if (!mounted || generation != _workspaceRegistryLoadGeneration) {
        return;
      }
      // Filter out the default session.cwd workspace from both the server list
      // and any locally persisted sidebar projects. This prevents the default
      // project from re-appearing after the user closes it.
      final defaultPath = _activeWorkspacePath.trim();
      final filteredRuntimeWorkspaces = workspaceList.workspaces.where((entry) {
        final entryPath = normalizeWorkspacePath(entry.path);
        if (defaultPath.isEmpty) {
          return true;
        }
        return !sameWorkspacePath(entryPath, defaultPath);
      }).toList();
      // Also exclude the default path from persisted sidebar projects.
      final filteredPersistedProjects = defaultPath.isEmpty
          ? _extraProjects
          : _extraProjects.where((project) {
              return !sameWorkspacePath(
                normalizeWorkspacePath(project.path),
                defaultPath,
              );
            });
      final runtimeProjects =
          sidebarProjectsFromRuntimeWorkspaces(filteredRuntimeWorkspaces);
      final mergedProjects = _mergeSidebarProjectLists(
        runtimeProjects,
        filteredPersistedProjects,
      );
      if (!mounted || generation != _workspaceRegistryLoadGeneration) {
        return;
      }
      _setHomeState(() {
        _extraProjects = mergedProjects;
      });
      unawaited(_persistSidebarProjects(mergedProjects));
    } catch (_) {
      // Workspace registry is optional for older runtimes. Keep the current
      // sidebar projects instead of clearing user-persisted entries.
    }
  }

  Future<void> _loadPersistedSidebarProjects() async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final raw = preferences.getString(sidebarProjectsKey) ?? '';
      if (raw.trim().isEmpty) {
        return;
      }
      final decoded = jsonDecode(raw);
      if (decoded is! List) {
        return;
      }
      final projects = decoded
          .whereType<Map>()
          .map((item) => item.map((key, value) => MapEntry('$key', value)))
          .map((item) => SidebarProject(
                name: item['name']?.toString() ?? '',
                path: normalizeWorkspacePath(item['path']?.toString() ?? ''),
              ))
          .where((project) => project.path.trim().isNotEmpty)
          .toList();
      if (!mounted || projects.isEmpty) {
        return;
      }
      _setHomeState(() {
        _extraProjects = _mergeSidebarProjectLists(_extraProjects, projects);
      });
    } catch (_) {
      // Ignore malformed local project cache.
    }
  }

  Future<void> _loadPersistedSidebarPinnedChats() async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final raw = preferences.getString(sidebarPinnedChatsKey) ?? '';
      if (raw.trim().isEmpty) {
        return;
      }
      final decoded = jsonDecode(raw);
      if (decoded is! List) {
        return;
      }
      final pinned = decoded
          .map((item) => canonicalChatHistoryId('$item'))
          .where((id) => id.trim().isNotEmpty)
          .toSet();
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _pinnedSidebarChatIds = pinned;
      });
    } catch (_) {
      // Ignore malformed local pinned-chat cache.
    }
  }

  Future<void> _loadPersistedSidebarUnreadCompletedChats() async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final raw = preferences.getString(sidebarUnreadCompletedChatsKey) ?? '';
      if (raw.trim().isEmpty) {
        return;
      }
      final decoded = jsonDecode(raw);
      if (decoded is! List) {
        return;
      }
      final unread = decoded
          .map((item) => canonicalChatHistoryId('$item'))
          .where((id) => id.trim().isNotEmpty)
          .toSet();
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _unreadCompletedSidebarChatIds = unread;
      });
    } catch (_) {
      // Ignore malformed local unread-completed cache.
    }
  }

  Future<void> _persistSidebarPinnedChats(Set<String> chatIds) async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final payload = chatIds
          .map(canonicalChatHistoryId)
          .where((id) => id.trim().isNotEmpty)
          .toList()
        ..sort();
      await preferences.setString(sidebarPinnedChatsKey, jsonEncode(payload));
    } catch (_) {
      // Pinned chats are a local convenience; ignore preference failures.
    }
  }

  Future<void> _persistSidebarUnreadCompletedChats(Set<String> chatIds) async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final payload = chatIds
          .map(canonicalChatHistoryId)
          .where((id) => id.trim().isNotEmpty)
          .toList()
        ..sort();
      await preferences.setString(
        sidebarUnreadCompletedChatsKey,
        jsonEncode(payload),
      );
    } catch (_) {
      // Unread completion badges are local UI state; ignore preference failures.
    }
  }

  Future<void> _persistSidebarProjects(List<SidebarProject> projects) async {
    try {
      final preferences = await SharedPreferences.getInstance();
      final payload = [
        for (final project in projects)
          if (project.path.trim().isNotEmpty)
            {
              'name': project.name,
              'path': normalizeWorkspacePath(project.path),
            },
      ];
      await preferences.setString(sidebarProjectsKey, jsonEncode(payload));
    } catch (_) {
      // The runtime registry remains the source of truth when preferences fail.
    }
  }

  List<SidebarProject> _mergeSidebarProjectLists(
    Iterable<SidebarProject> primary,
    Iterable<SidebarProject> secondary,
  ) {
    final merged = <SidebarProject>[];
    final seen = <String>{};
    void addProject(SidebarProject project) {
      final path = normalizeWorkspacePath(project.path);
      if (path.isEmpty) {
        return;
      }
      final key = path.toLowerCase();
      if (!seen.add(key)) {
        return;
      }
      merged.add(SidebarProject(
        name: project.name.trim().isEmpty
            ? projectNameFromPath(path, fallback: 'Project')
            : project.name.trim(),
        path: path,
      ));
    }

    for (final project in primary) {
      addProject(project);
    }
    for (final project in secondary) {
      addProject(project);
    }
    return merged;
  }

  Future<void> _loadOnboardingStatus() async {
    _setHomeState(() {
      _onboardingLoading = true;
      _onboardingError = '';
    });
    try {
      final status = await _brainConfigApi.fetchOnboardingStatus();
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _onboardingStatus = status;
        _onboardingLoading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _onboardingLoading = false;
        _onboardingError = 'Onboarding status unavailable: $error';
      });
    }
  }

  Future<void> _refreshOnboardingStatus() async {
    await _loadOnboardingStatus();
    unawaited(_loadSettings());
    unawaited(_loadProviders());
    unawaited(_loadPlugins().catchError((_) => <PluginSummaryItem>[]));
  }

  Future<void> _loadSettings() async {
    await _fetchAndApplySettings();
  }

  Future<RuntimeSettingsValidationResult> _validateRawSettingsJSON(
    String scope,
    String rawJson,
  ) {
    return _api.validateRawSettings(rawJson, scope: scope);
  }

  Future<void> _saveRawSettingsJSON(String scope, String rawJson) async {
    _setHomeState(() {
      _status = 'saving settings';
    });
    try {
      final settings = await _api.updateRawSettings(rawJson, scope: scope);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _settings = settings;
        _session = _session?.copyWith(permissionMode: settings.permissionMode);
        _status = 'settings saved';
      });
      unawaited(_loadProviders());
      unawaited(_loadWorkspacePanels());
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'settings failed';
        _messages.add(ChatMessage.assistant('Settings save failed: $error'));
      });
      rethrow;
    }
  }

  Future<void> _saveWorkspaceSettings(WorkspaceSettingsPatch patch) async {
    _setHomeState(() {
      _status = 'saving runtime settings';
    });
    try {
      final settings = await _brainConfigApi.updateWorkspaceSettings(patch);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _settings = settings;
        _session = _session?.copyWith(permissionMode: settings.permissionMode);
        final warningText = settings.warnings.join('\n').toLowerCase();
        _status = settings.restartRequired
            ? 'runtime settings saved; restart required'
            : warningText.contains('restart')
                ? 'runtime settings saved; restart may be required'
                : 'runtime settings saved';
      });
      unawaited(_loadProviders());
      unawaited(_loadWorkspacePanels());
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'runtime settings failed';
        _messages
            .add(ChatMessage.assistant('Runtime settings save failed: $error'));
      });
      rethrow;
    }
  }

  Future<void> _saveProviderManagerSettings(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
    Map<String, dynamic> agentModelRouting,
    ActiveRuntimeSettings activeRuntime,
  ) async {
    final current =
        _settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final body = WorkspaceSettingsBody(
      teamAgent: current.teamAgent,
      monitor: current.monitor,
      tailscale: current.tailscale,
      audioInference: current.audioInference,
      activeRuntime: activeRuntime,
      agentModelRouting: agentModelRouting,
      providers: providers,
      models: models,
      performance: current.performance,
    );
    _setHomeState(() {
      _providerManagerSaving = true;
    });
    try {
      await _saveWorkspaceSettings(WorkspaceSettingsPatch(settings: body));
      await _loadProviders();
      if (!mounted) {
        return;
      }
      _syncReusableChatModelRouteWithProviderManager();
    } finally {
      if (mounted) {
        _setHomeState(() {
          _providerManagerSaving = false;
        });
      }
    }
  }

  void _syncReusableChatModelRouteWithProviderManager() {
    final route = _currentGlobalModelRoute();
    _setHomeState(() {
      // Provider-manager saves/refreshes should only seed reusable empty chats.
      // Open chats may already carry an explicit route selected in the
      // composer; rewriting them here makes the composer appear to
      // auto-switch back to the globally active provider (for example
      // Anthropic) and its default model after unrelated settings refreshes.
      _syncChatModelRoutesForCurrentProvider(route, includeOpenChats: false);
      _status = 'provider settings saved';
    });
  }

  void _syncChatModelRoutesForCurrentProvider(
    ChatModelRoute route, {
    required bool includeOpenChats,
  }) {
    for (final chat in _chats) {
      // Only sync truly empty reusable chats or non-busy open chats that don't
      // already have a model route set, or whose existing route belongs to a
      // different provider (stale route). This prevents overwriting a user's
      // explicit model selection while still cleaning up stale provider
      // references that leak across provider switches.
      if (chat.isReusableEmptyChat || (includeOpenChats && !chat.busy)) {
        // A route is stale when it has provider info but it doesn't match
        // the current provider being synced (indicated by [route]).
        final isStaleRoute = chat.modelRoute.providerId.isNotEmpty &&
            chat.modelRoute.providerId.trim().toLowerCase() !=
                route.providerId.trim().toLowerCase();
        if (chat.modelRoute.isEmpty || isStaleRoute) {
          chat.modelRoute = route;
        }
      }
    }
  }

  ChatModelRoute _modelRouteForProviderChoice(
    RuntimeProviderChoice choice, {
    String? model,
  }) {
    return chatModelRouteForProviderSelection(
      session: _session,
      choice: choice,
    ).copyWith(
      model: firstNonEmpty([
        model ?? '',
        choice.model,
      ]),
    );
  }

  Future<void> _setActiveChatModelRoute(
    RuntimeProviderChoice choice, {
    String? model,
  }) async {
    if (!choice.available) {
      if (model == null && choice.canReauthorizeOAuth) {
        await _reauthorizeOpenAIGPTProvider(choice);
        return;
      }
      _setHomeState(() {
        _status = choice.detail.trim().isEmpty
            ? '${choice.label} unavailable'
            : choice.detail;
      });
      return;
    }
    final route = _modelRouteForProviderChoice(choice, model: model);
    _setHomeState(() {
      final chat = _activeChat;
      chat.modelRoute = route;
      _session = _session?.copyWith(
        provider: firstNonEmpty([
          route.providerId,
          choice.id,
          choice.provider,
        ]),
        model: route.model,
      );
      if (chat.isReusableEmptyChat) {
        _syncChatModelRoutesForCurrentProvider(route, includeOpenChats: false);
      }
      _providerChoices = markActiveProviderChoice(_providerChoices, choice.id);
      _status = model == null ? 'provider selected' : 'model selected';
    });
    if (model == null) {
      unawaited(_refreshModelsForProviderChoice(choice));
    }
  }

  Future<void> _refreshModelsForProviderChoice(
    RuntimeProviderChoice choice,
  ) async {
    _setHomeState(() {
      _modelChoices = const [];
      _modelLoading = true;
      _modelError = '';
    });
    try {
      final models = await _fetchModelsForProviderChoice(choice);
      if (!mounted || !_activeChatRouteUsesProviderChoice(choice)) {
        return;
      }
      _setHomeState(() {
        _modelChoices = models;
        _modelLoading = false;
        _modelError = '';
      });
    } catch (error) {
      if (!mounted || !_activeChatRouteUsesProviderChoice(choice)) {
        return;
      }
      _setHomeState(() {
        _modelChoices = const [];
        _modelLoading = false;
        _modelError = error.toString();
      });
    }
  }

  String get _activePermissionMode {
    final settingsMode = _settings?.permissionMode.trim() ?? '';
    if (settingsMode.isNotEmpty) {
      return normalizePermissionMode(settingsMode);
    }
    final sessionMode = _session?.permissionMode.trim() ?? '';
    if (sessionMode.isNotEmpty) {
      return normalizePermissionMode(sessionMode);
    }
    return tcPermissionModeDangerFullAccess;
  }

  String _turnEconomyModeFromSettings(RuntimeSettings settings) {
    final performance = settings.workspace.settings.performance;
    final rawTurnEconomy = performance['turnEconomy'];
    final turnEconomy = rawTurnEconomy is Map
        ? rawTurnEconomy.map((key, value) => MapEntry(key.toString(), value))
        : const <String, dynamic>{};
    return normalizeTurnEconomyMode(turnEconomy['mode']?.toString() ?? '');
  }

  void _setChatThinkingMode(ChatThinkingMode mode) {
    _setHomeState(() {
      _chatThinkingMode = mode;
    });
  }

  void _setVllmTemperature(double value) {
    _setHomeState(() {
      _vllmTemperature = value.clamp(0.0, 2.0).toDouble();
      _status = 'vLLM temperature ${_vllmTemperature.toStringAsFixed(2)}';
    });
  }

  void _setTurnEconomyMode(String mode) {
    _setHomeState(() {
      _turnEconomyMode = normalizeTurnEconomyMode(mode);
      _status =
          'turn economy ${turnEconomyModeShortLabel(_turnEconomyMode).toLowerCase()}';
    });
  }

  Future<void> _setPermissionMode(String mode) async {
    final next = normalizePermissionMode(mode);
    final current = _activePermissionMode;
    if (next == current) {
      _setHomeState(() {
        _status = 'permission unchanged';
      });
      return;
    }
    if (next == tcPermissionModeDangerFullAccess) {
      final allowed = await _requestMacOSFullDiskAccess();
      if (!allowed) {
        return;
      }
    }
    _setHomeState(() {
      _status = 'updating permission';
    });
    try {
      final settings = await _api.updatePermissionMode(next);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _settings = settings;
        _session = _session?.copyWith(permissionMode: settings.permissionMode);
        _status = 'permission updated';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'permission failed';
        _messages.add(
          ChatMessage.assistant('Permission mode update failed: $error'),
        );
      });
    }
  }

  Future<void> _loadProviders({bool refreshModels = true}) async {
    _setHomeState(() {
      _providerLoading = true;
      _modelLoading = refreshModels;
      _providerError = '';
      _modelError = refreshModels ? '' : _modelError;
    });
    List<String> models = _modelChoices;
    String modelError = _modelError;
    try {
      final providers = await _brainConfigApi.fetchProviders();
      if (refreshModels) {
        try {
          final fetchedModels = await _brainConfigApi.fetchProviderModels();
          models = fetchedModels;
          modelError = '';
        } catch (error) {
          models = const [];
          modelError = error.toString();
        }
      }
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _providerChoices = providers;
        _modelChoices = models;
        _providerLoading = false;
        _modelLoading = false;
        _modelError = modelError;
      });
      await _normalizeSelectedProviderAfterProviderLoad(providers);
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _providerChoices = const [];
        _providerError = error.toString();
        _providerLoading = false;
        _modelLoading = false;
      });
    }
  }

  Future<void> _normalizeSelectedProviderAfterProviderLoad(
    List<RuntimeProviderChoice> providers,
  ) async {
    if (!mounted) {
      return;
    }
    final preferred = preferredEnabledProviderChoice(
      providers,
      _session,
    );
    if (preferred == null) {
      if ((_session?.provider.trim().isEmpty ?? true) &&
          (_session?.model.trim().isEmpty ?? true)) {
        return;
      }
      _setHomeState(() {
        final session = _session;
        if (session != null) {
          _session = session.copyWith(provider: '', model: '');
        }
        _status = 'No enabled LLM providers. Enable a provider in Settings.';
      });
      return;
    }
    if (sessionUsesProviderChoice(_session, preferred)) {
      final chat = _activeChat;
      final expectedRoute = _modelRouteForProviderChoice(preferred);
      final routeUsesPreferred = _activeChatRouteUsesProviderChoice(preferred);
      final routeModelMatches = chat.modelRoute.model.trim().toLowerCase() ==
          expectedRoute.model.trim().toLowerCase();
      if (chat.isReusableEmptyChat &&
          (!routeUsesPreferred || !routeModelMatches)) {
        await _setActiveChatModelRoute(preferred);
      }
      return;
    }
    if (!preferred.available) {
      _setHomeState(() {
        _status = preferred.detail.trim().isEmpty
            ? '${preferred.label} unavailable'
            : preferred.detail;
      });
      return;
    }
    await _switchProvider(preferred, refreshProviders: false);
  }

  bool _activeChatRouteUsesProviderChoice(RuntimeProviderChoice choice) {
    final route = _activeChat.modelRoute;
    final routeKeys = [
      route.providerId,
      route.providerLabel,
      route.baseUrl,
    ]
        .map((value) => value.trim().toLowerCase())
        .where((value) => value.isNotEmpty)
        .toSet();
    if (routeKeys.isEmpty) {
      return false;
    }
    final choiceKeys = [
      choice.id,
      choice.label,
      choice.provider,
      choice.displayName,
      choice.baseUrl,
    ]
        .map((value) => value.trim().toLowerCase())
        .where((value) => value.isNotEmpty);
    return choiceKeys.any(routeKeys.contains);
  }

  Future<List<String>> _fetchModelsForProviderChoice(
    RuntimeProviderChoice choice,
  ) async {
    if (choice.baseUrl.trim().isEmpty) {
      return _brainConfigApi.fetchProviderModels();
    }
    return _brainConfigApi.fetchProviderModelsForConfig(
      RuntimeProviderModelFetchRequest(
        id: choice.id,
        type: choice.type.trim().isEmpty ? 'openai-compatible' : choice.type,
        baseUrl: choice.baseUrl,
        openAIAPI: choice.openAIAPI,
        auth: choice.auth,
        model: choice.model,
      ),
    );
  }

  Future<void> _switchProvider(
    RuntimeProviderChoice choice, {
    String? model,
    bool refreshProviders = true,
  }) async {
    await _setActiveChatModelRoute(choice, model: model);
  }

  Future<void> _reauthorizeOpenAIGPTProvider(
      RuntimeProviderChoice choice) async {
    _setHomeState(() {
      _providerLoading = true;
      _modelLoading = true;
      _providerError = '';
      _modelError = '';
      _status = 'waiting for OAuth';
    });
    try {
      await _api.reauthorizeOpenAIGPTOAuth();
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'OAuth complete';
      });
      await _loadProviders();
      final refreshed = _providerChoices.firstWhere(
        (candidate) => candidate.id == choice.id,
        orElse: () => choice,
      );
      if (!refreshed.available) {
        _setHomeState(() {
          _providerLoading = false;
          _modelLoading = false;
          _status = refreshed.detail.trim().isEmpty
              ? 'OAuth unavailable'
              : refreshed.detail;
        });
        return;
      }
      await _switchProvider(refreshed);
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _providerLoading = false;
        _modelLoading = false;
        _providerError = error.toString();
        _status = 'OAuth failed';
        _messages.add(
          ChatMessage.assistant('OpenAI GPT OAuth failed: $error'),
        );
      });
    }
  }

  Future<void> _switchModel(String model) async {
    final trimmed = model.trim();
    if (trimmed.isEmpty) {
      return;
    }
    final activeRoute = _activeChat.modelRoute;
    final routeProviderKey = firstNonEmpty([
      activeRoute.providerId,
      activeRoute.providerLabel,
    ]).trim().toLowerCase();
    RuntimeProviderChoice? choice;
    if (routeProviderKey.isNotEmpty) {
      for (final candidate in _providerChoices) {
        final keys = [
          candidate.id,
          candidate.label,
          candidate.provider,
          candidate.displayName,
        ].map((value) => value.trim().toLowerCase());
        if (keys.contains(routeProviderKey)) {
          choice = candidate;
          break;
        }
      }
    }
    choice ??= activeProviderChoice(_providerChoices, _session);
    if (choice == null) {
      _setHomeState(() {
        _status = 'provider missing';
        _messages.add(ChatMessage.assistant(
            'Select a provider before switching the model.'));
      });
      return;
    }
    await _switchProvider(choice, model: trimmed);
  }

  Future<bool> _requestMacOSFullDiskAccess() async {
    if (kIsWeb || !io.Platform.isMacOS) {
      return true;
    }
    final proceed = await showDialog<bool>(
      context: context,
      builder: (context) => _SettingsDialogStyle(
        child: _SettingsModalScaffold(
          title: 'Allow full disk access',
          subtitle: 'macOS needs this before TasteCode can read some folders.',
          icon: Icons.folder_open_outlined,
          actions: [
            TextButton(
              onPressed: () => Navigator.of(context).pop(false),
              style: tcMiniTextButtonStyle(context),
              child: const Text('Cancel'),
            ),
            FilledButton(
              onPressed: () => Navigator.of(context).pop(true),
              style: tcMiniFilledButtonStyle(context),
              child: const Text('Open System Settings'),
            ),
          ],
          child: Text(
            'Enable TasteCode, tastecode_ui, or the terminal app that started '
            'the runtime in Privacy & Security, then return here.',
            style: TextStyle(color: context.tcPalette.muted, height: 1.35),
          ),
        ),
      ),
    );
    if (proceed != true) {
      return false;
    }
    try {
      final result = await io.Process.run('/usr/bin/open', const [
        'x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles',
      ]);
      if (result.exitCode != 0 && mounted) {
        showTasteCodeToast(
          context,
          'Unable to open System Settings: $result',
          error: true,
        );
      }
    } catch (error) {
      if (mounted) {
        showTasteCodeToast(
          context,
          'Unable to open System Settings: $error',
          error: true,
        );
      }
    }
    return true;
  }
}
