// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeRuntime on _TasteCodeHomeState {
  Future<void> _loadSession() async {
    _setHomeState(() {
      _status = 'connecting';
    });
    try {
      final session = await _api.fetchSession();
      if (!mounted) {
        return;
      }
      _markServerOnline(session);
      _setHomeState(() {
        _session = session;
        if (_activeWorkspacePath.trim().isEmpty) {
          _activeWorkspacePath = normalizeWorkspacePath(session.cwd);
        }
        _expandedProjectPaths
          ..clear()
          ..add(_workspacePath);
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
      unawaited(_loadSettings());
      unawaited(_loadProviders());
      unawaited(_loadPlugins().catchError((_) => <PluginSummaryItem>[]));
      unawaited(_loadWorkspaces());
    } catch (error) {
      if (!mounted) {
        return;
      }
      _markServerOffline(error);
      _setHomeState(() {
        _status = 'runtime offline';
        _messages
            .add(ChatMessage.assistant('Runtime connection failed: $error'));
      });
    }
  }

  Future<List<PluginSummaryItem>> _loadPlugins() async {
    final plugins = await _api.fetchPlugins();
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
    final plugins = await _api.setPluginEnabled(id, enabled);
    if (!mounted) {
      return plugins;
    }
    _setHomeState(() => _applyPluginSummaries(plugins));
    return plugins;
  }

  Future<PluginMcpGuideResult> _createPluginMcpGuide(
    PluginMcpGuideRequest request,
  ) async {
    final result = await _api.createPluginMcpGuide(request);
    if (!mounted) {
      return result;
    }
    _setHomeState(() => _applyPluginSummaries(result.plugins));
    return result;
  }

  void _applyPluginSummaries(List<PluginSummaryItem> plugins) {
    _plugins = plugins;
    final validKeys = <String>{};
    final defaultOpenKeys = <String>{};
    for (final plugin in plugins) {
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
      _markServerOffline(error);
    }
  }

  void _markServerOnline([RuntimeSession? session]) {
    if (!mounted) {
      return;
    }
    final detail = session == null
        ? 'Runtime connected at ${_api.baseUrl}'
        : 'Runtime connected at ${_api.baseUrl}\n${session.model} via ${session.provider}';
    _setHomeState(() {
      _serverOnline = true;
      _serverStatusDetail = detail;
      if (session != null) {
        _session = session;
        _applyRuntimeSuperpowerStatus(session.superpower);
      }
      if (_status == 'runtime offline' || _status == 'reconnecting') {
        _status = _busy ? 'running' : 'ready';
      }
    });
  }

  void _markServerOffline(Object error) {
    if (!mounted) {
      return;
    }
    _setHomeState(() {
      _serverOnline = false;
      _serverStatusDetail = 'Runtime unavailable at ${_api.baseUrl}\n$error';
    });
  }
}
