// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeRuntime on _TasteCodeHomeState {
  Future<void> _loadSession() async {
    final generation = ++_sessionLoadGeneration;
    _setHomeState(() {
      _status = 'connecting';
    });
    try {
      final session = await _api.fetchSession();
      if (!mounted || generation != _sessionLoadGeneration) {
        return;
      }
      _markServerOnline(session);
      late final String workspaceToHydrate;
      _setHomeState(() {
        _session = session;
        if (_activeWorkspacePath.trim().isEmpty) {
          final runtimeWorkspace = _defaultRuntimeWorkspacePath(session.cwd);
          if (runtimeWorkspace.isNotEmpty) {
            _activeWorkspacePath = runtimeWorkspace;
          }
        }
        workspaceToHydrate = _workspacePath;
        final normalizedWorkspace = normalizeWorkspacePath(workspaceToHydrate);
        if (normalizedWorkspace.isNotEmpty && _expandedProjectPaths.isEmpty) {
          _expandedProjectPaths.add(normalizedWorkspace);
        }
        final activeChat = _activeChat;
        activeChat.context = activeChat.isReusableEmptyChat
            ? freshChatRuntimeContext(session)
            : RuntimeContext(
                used: session.contextUsed,
                max: session.contextMax,
              );
        _status = 'ready';
      });
      unawaited(_loadWorkspacePanels());
      unawaited(_hydrateWorkforceSnapshotForWorkspace(workspaceToHydrate));
      unawaited(_loadSettings());
      unawaited(_loadOnboardingStatus());
      unawaited(_loadProviders());
      unawaited(_loadPlugins().catchError((_) => <PluginSummaryItem>[]));
      unawaited(_loadSkills().catchError((_) {}));
      unawaited(_loadWorkspaces());
    } catch (error) {
      if (!mounted || generation != _sessionLoadGeneration) {
        return;
      }
      _markServerOffline(error);
      // Show admin login dialog for 401 auth errors (with proper error handling).
      _tryAdminLoginOnAuthError(error);
      _setHomeState(() {
        _status = 'runtime offline';
        _messages
            .add(ChatMessage.assistant('Runtime connection failed: $error'));
      });
    }
  }

  Future<void> _tryAdminLoginOnAuthError(Object error) async {
    // Avoid showing multiple dialogs.
    if (_adminLoginAttempted) return;
    // Show login for HTTP 401 (auth required) or any connection error
    // (e.g. remembered LAN IP is unreachable from the browser).
    final is401 = error is TasteCodeApiException && error.statusCode == 401;
    final isConnectionError =
        !is401 && error.toString().contains('connection') ||
            !is401 && error.toString().contains('timeout') ||
            !is401 && error.toString().contains('Failed host lookup') ||
            !is401 && error.toString().contains('SocketException');
    if (!is401 && !isConnectionError) return;
    _adminLoginAttempted = true;
    if (!mounted) return;
    try {
      await _showAdminLoginDialog();
    } catch (dialogError) {
      // If the dialog fails to show, reset so another path can retry.
      _adminLoginAttempted = false;
      _reportTasteCodeUIError(
        kind: 'admin-login-dialog',
        message: 'Failed to show admin login dialog: $dialogError',
      );
    }
  }

  Future<void> _loadSkills() async {
    if (!tasteCodeSkillsEnabled) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _skills = const [];
        _selectedSkill = null;
        _skillsLoading = false;
        _skillsSaving = false;
        _skillsError = '';
        _inputController.skills = const [];
        for (final chat in _chats) {
          chat.activeSkills = const [];
        }
      });
      return;
    }
    _setHomeState(() {
      _skillsLoading = true;
      _skillsError = '';
    });
    try {
      final skills = await _api.fetchSkills(cwd: _activeWorkspacePath);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _skills = skills;
        _inputController.skills = skills;
        _skillsLoading = false;
        if (_selectedSkill != null &&
            !skills.any((skill) => skill.id == _selectedSkill!.id)) {
          _selectedSkill = null;
        }
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _skillsLoading = false;
        _skillsError = 'Failed to load skills: $error';
      });
    }
  }

  Future<void> _selectSkill(SkillCatalogEntry skill) async {
    if (!tasteCodeSkillsEnabled) {
      return;
    }
    _setHomeState(() {
      _skillsLoading = true;
      _skillsError = '';
    });
    try {
      final detail = await _api.fetchSkill(skill.id, cwd: _activeWorkspacePath);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _selectedSkill = detail;
        _skillsLoading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _skillsLoading = false;
        _skillsError = 'Failed to load skill: $error';
      });
    }
  }

  Future<void> _createSkill(String name, String markdown) async {
    if (!tasteCodeSkillsEnabled) {
      return;
    }
    _setHomeState(() {
      _skillsSaving = true;
      _skillsError = '';
    });
    try {
      final entry = await _api.createSkill(
        name: name,
        markdown: markdown,
        cwd: _activeWorkspacePath,
      );
      await _loadSkills();
      await _selectSkill(entry);
    } catch (error) {
      if (mounted) {
        _setHomeState(() => _skillsError = 'Failed to create skill: $error');
      }
    } finally {
      if (mounted) {
        _setHomeState(() => _skillsSaving = false);
      }
    }
  }

  Future<void> _saveSkill(String id, String markdown) async {
    if (!tasteCodeSkillsEnabled) {
      return;
    }
    _setHomeState(() {
      _skillsSaving = true;
      _skillsError = '';
    });
    try {
      final detail = await _api.updateSkill(
        id: id,
        markdown: markdown,
        cwd: _activeWorkspacePath,
      );
      await _loadSkills();
      if (mounted) {
        _setHomeState(() => _selectedSkill = detail);
      }
    } catch (error) {
      if (mounted) {
        _setHomeState(() => _skillsError = 'Failed to save skill: $error');
      }
    } finally {
      if (mounted) {
        _setHomeState(() => _skillsSaving = false);
      }
    }
  }

  Future<void> _deleteSkill(String id) async {
    if (!tasteCodeSkillsEnabled) {
      return;
    }
    _setHomeState(() {
      _skillsSaving = true;
      _skillsError = '';
    });
    try {
      await _api.deleteSkill(id, cwd: _activeWorkspacePath);
      await _loadSkills();
      if (mounted) {
        _setHomeState(() => _selectedSkill = null);
      }
    } catch (error) {
      if (mounted) {
        _setHomeState(() => _skillsError = 'Failed to delete skill: $error');
      }
    } finally {
      if (mounted) {
        _setHomeState(() => _skillsSaving = false);
      }
    }
  }

  Future<void> _copySkill(String id, String name) async {
    if (!tasteCodeSkillsEnabled) {
      return;
    }
    _setHomeState(() {
      _skillsSaving = true;
      _skillsError = '';
    });
    try {
      final entry = await _api.copySkill(
        id: id,
        name: name,
        cwd: _activeWorkspacePath,
      );
      await _loadSkills();
      await _selectSkill(entry);
    } catch (error) {
      if (mounted) {
        _setHomeState(() => _skillsError = 'Failed to copy skill: $error');
      }
    } finally {
      if (mounted) {
        _setHomeState(() => _skillsSaving = false);
      }
    }
  }

  void _startPluginSetupPrompt(String prompt) {
    _insertPrompt(prompt);
    _focusNode.requestFocus();
  }

  Future<void> _runSkillInNewChat(SkillCatalogEntry skill) async {
    if (!tasteCodeSkillsEnabled) {
      return;
    }
    final ref = skill.toActiveRef(primary: true);
    final chat = ChatConversation(
      id: newLocalChatId(_nextChatId++),
      title: skill.name.trim().isEmpty ? 'Skill chat' : skill.name.trim(),
      workspacePath: _workspacePath,
      context: freshChatRuntimeContext(_session),
      activeSkills: [ref],
    );
    chat.messages.add(
      ChatMessage.assistant(
        'Skill ${skill.name} is active for this chat. Future prompts include its Markdown context.',
      ),
    );
    _setHomeState(() {
      _chats.insert(0, chat);
      _activeChatId = chat.id;
      _conversationStore.activateHydrated(chat);
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _status = _busy ? 'running' : 'ready';
    });
    _focusNode.requestFocus();
  }

  Future<void> _addSkillToCurrentChat(SkillCatalogEntry skill) async {
    if (!tasteCodeSkillsEnabled) {
      return;
    }
    final chat = _activeChat;
    if (chat.activeSkills.any((existing) => existing.id == skill.id)) {
      _setHomeState(() {
        _status = _busy ? 'running' : 'ready';
      });
      _focusNode.requestFocus();
      return;
    }
    _setHomeState(() {
      chat.activeSkills.add(
        skill.toActiveRef(primary: chat.activeSkills.isEmpty),
      );
      chat.messages.add(
          ChatMessage.assistant('Added skill ${skill.name} to this chat.'));
      _conversationStore.activateHydrated(chat);
      _status = _busy ? 'running' : 'ready';
    });
    _focusNode.requestFocus();
  }

  void _removeActiveSkillFromChat(ActiveSkillRef skill) {
    if (!tasteCodeSkillsEnabled) {
      return;
    }
    final chat = _activeChat;
    _setHomeState(() {
      chat.activeSkills.removeWhere((item) => item.id == skill.id);
      for (var i = 0; i < chat.activeSkills.length; i++) {
        final current = chat.activeSkills[i];
        chat.activeSkills[i] = ActiveSkillRef(
          id: current.id,
          name: current.name,
          source: current.source,
          path: current.path,
          primary: i == 0,
        );
      }
      _conversationStore.activateHydrated(chat);
    });
  }

  List<PluginSummaryItem> _releasedPlugins(List<PluginSummaryItem> plugins) =>
      plugins
          .where((plugin) =>
              tasteCodePluginReleased(id: plugin.id, name: plugin.name))
          .toList();

  Future<List<PluginSummaryItem>> _loadPlugins() async {
    if (!tasteCodePluginsEnabled) {
      if (mounted) {
        _setHomeState(() => _applyPluginSummaries(const []));
      }
      return const <PluginSummaryItem>[];
    }
    final plugins = _releasedPlugins(await _api.fetchPlugins());
    if (!mounted) {
      return plugins;
    }
    _setHomeState(() => _applyPluginSummaries(plugins));
    return plugins;
  }

  Future<List<PluginSummaryItem>> _setPluginEnabled(
    String id,
    bool enabled,
  ) async {
    if (!tasteCodePluginsEnabled) {
      return const <PluginSummaryItem>[];
    }
    final plugins = _releasedPlugins(await _api.setPluginEnabled(id, enabled));
    if (!mounted) {
      return plugins;
    }
    _setHomeState(() => _applyPluginSummaries(plugins));
    return plugins;
  }

  Future<PluginMcpGuideResult> _createPluginMcpGuide(
    PluginMcpGuideRequest request,
  ) async {
    if (!tasteCodePluginsEnabled) {
      return PluginMcpGuideResult(
        pluginId: '',
        manifestPath: '',
        sourceKind: '',
        serverName: '',
        plugins: const [],
      );
    }
    final result = await _api.createPluginMcpGuide(request);
    final plugins = _releasedPlugins(result.plugins);
    if (!mounted) {
      return PluginMcpGuideResult(
        pluginId: result.pluginId,
        manifestPath: result.manifestPath,
        sourceKind: result.sourceKind,
        serverName: result.serverName,
        plugins: plugins,
      );
    }
    _setHomeState(() => _applyPluginSummaries(plugins));
    return PluginMcpGuideResult(
      pluginId: result.pluginId,
      manifestPath: result.manifestPath,
      sourceKind: result.sourceKind,
      serverName: result.serverName,
      plugins: plugins,
    );
  }

  Future<McpProvidersResponse> _loadMcpProviders() {
    if (!tasteCodePluginsEnabled) {
      return Future.value(
        const McpProvidersResponse(providers: [], failures: []),
      );
    }
    return _api.fetchMcpProviders();
  }

  Future<McpProviderInstallTemplateResponse> _installMcpProviderTemplate(
    McpProviderInstallTemplateRequest request,
  ) async {
    final response = await _api.installMcpProviderTemplate(request);
    await _loadPlugins();
    return response;
  }

  Future<McpProvidersResponse> _setMcpProviderEnabled(
    String id,
    bool enabled,
  ) async {
    if (!tasteCodePluginsEnabled) {
      return const McpProvidersResponse(providers: [], failures: []);
    }
    final response = await _api.setMcpProviderEnabled(id, enabled);
    await _loadPlugins();
    return response;
  }

  Future<McpProvidersResponse> _setMcpProviderApprovalPolicy(
    String id,
    String approvalPolicy,
  ) async {
    if (!tasteCodePluginsEnabled) {
      return const McpProvidersResponse(providers: [], failures: []);
    }
    final response = await _api.setMcpProviderApprovalPolicy(
      id,
      approvalPolicy,
    );
    await _loadPlugins();
    return response;
  }

  Future<McpProvidersResponse> _setMcpProviderSecret({
    required String id,
    required String key,
    required String value,
  }) async {
    if (!tasteCodePluginsEnabled) {
      return const McpProvidersResponse(providers: [], failures: []);
    }
    final response = await _api.setMcpProviderSecret(
      id: id,
      key: key,
      value: value,
    );
    await _loadPlugins();
    return response;
  }

  Future<McpProvidersResponse> _retryMcpProvider(String id) async {
    if (!tasteCodePluginsEnabled) {
      return const McpProvidersResponse(providers: [], failures: []);
    }
    final response = await _api.retryMcpProvider(id);
    await _loadPlugins();
    return response;
  }

  void _applyPluginSummaries(List<PluginSummaryItem> plugins) {
    _plugins = plugins
        .where((plugin) => !plugin.isMcpConnectGeneratedClient)
        .toList(growable: false);
    final validKeys = <String>{};
    final defaultOpenKeys = <String>{};
    for (final plugin in _plugins) {
      if (!plugin.enabled) {
        continue;
      }
      for (final tab in plugin.ui.rightSidebarTabs) {
        if (isDedicatedBuiltinPluginTab(plugin, tab)) {
          continue;
        }
        final key = pluginRightSidebarTabKey(plugin, tab);
        validKeys.add(key);
        if (tab.defaultOpen && !_knownPluginTabIds.contains(key)) {
          defaultOpenKeys.add(key);
        }
      }
    }
    _openPluginTabIds
      ..removeWhere((key) => !validKeys.contains(key))
      ..addAll(defaultOpenKeys);
    _knownPluginTabIds
      ..clear()
      ..addAll(validKeys);
    if (!validKeys.contains(_selectedPluginTabId) ||
        !_openPluginTabIds.contains(_selectedPluginTabId)) {
      _selectedPluginTabId =
          _openPluginTabIds.isEmpty ? '' : _openPluginTabIds.first;
    }
    if (_reviewMode == ReviewPanelMode.plugin && _selectedPluginTabId.isEmpty) {
      _selectFirstOpenRightPanelTab();
    }
  }

  void _startServerStatusPolling() {
    _serverStatusTimer?.cancel();
    _serverStatusTimer = Timer.periodic(const Duration(seconds: 4), (_) {
      unawaited(_refreshServerStatus());
    });
    unawaited(_refreshServerStatus());
  }

  Future<void> _refreshServerStatus() async {
    try {
      final session = await _api.fetchSession();
      if (!mounted) {
        return;
      }
      _markServerOnline(session);
    } catch (error) {
      if (!mounted) {
        return;
      }
      _tryAdminLoginOnAuthError(error);
      _markServerOffline(error);
    }
  }

  void _markServerOnline([RuntimeSession? session]) {
    if (!mounted) {
      return;
    }
    _adminLoginAttempted = false;
    final endpointLabel =
        _api.baseUrl.isEmpty ? 'browser proxy (/api)' : _api.baseUrl;
    final detail = session == null
        ? 'Runtime connected at $endpointLabel'
        : 'Runtime connected at $endpointLabel\n${session.model} via ${session.provider}';
    _setHomeState(() {
      _serverOnline = true;
      _serverStatusDetail = detail;
      if (session != null) {
        _session = session;
        _applyRuntimeAutoByTasteStatus(session.AutoByTaste);
      }
      if (_status == 'runtime offline' || _status == 'reconnecting') {
        _status = _busy ? 'running' : 'ready';
      }
    });
    _diagnosticsProbe.setConnection(
      online: true,
      detail: session == null
          ? _api.baseUrl
          : '${session.provider} · ${session.model}',
    );
  }

  void _markServerOffline(Object error) {
    if (!mounted) {
      return;
    }
    _setHomeState(() {
      _serverOnline = false;
      final endpointLabel =
          _api.baseUrl.isEmpty ? 'browser proxy (/api)' : _api.baseUrl;
      _serverStatusDetail = 'Runtime unavailable at $endpointLabel\n$error';
    });
    _diagnosticsProbe.setConnection(
      online: false,
      detail: 'Runtime unavailable at ${_api.baseUrl}',
    );
  }
}
