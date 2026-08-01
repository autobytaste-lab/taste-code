// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeWorkspace on _TasteCodeHomeState {
  Future<void> _loadWorkspacePanels() async {
    final generation = ++_workspacePanelsLoadGeneration;
    final workspacePath = _workspacePath;
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.trim().isEmpty) {
      if (!mounted || generation != _workspacePanelsLoadGeneration) {
        return;
      }
      _setHomeState(() {
        _projectRoot = null;
        _workspaceTodos = const [];
        _diff = null;
        _gitStatus = null;
      });
      return;
    }
    try {
      final activeChatId = _activeChat.id;
      _setHomeState(() {
        _chatHistoryLoadingWorkspaces.add(workspace);
      });
      final files = await _api.fetchFiles(cwd: workspacePath);
      if (!mounted || generation != _workspacePanelsLoadGeneration) {
        return;
      }
      if (!sameWorkspacePath(workspacePath, _workspacePath)) {
        _setHomeState(() {
          _chatHistoryLoadingWorkspaces.remove(workspace);
        });
        return;
      }
      final chatHistory = await _fetchVisibleProjectChatHistory(workspacePath);
      var todos = _workspaceTodos;
      try {
        todos = await _api.fetchTodos(
          chatId: activeChatId,
          cwd: workspacePath,
        );
      } catch (_) {
        // Older web UI bridges may not expose persisted todos yet.
      }
      final diff = await _api.fetchDiff(cwd: workspacePath);
      RuntimeGitStatus? gitStatus = _gitStatus;
      try {
        gitStatus = await _api.fetchGitStatus(
          fallbackCwd: workspacePath,
          cwd: workspacePath,
        );
      } catch (_) {
        // Git status is optional for the composer branch control.
      }
      if (!mounted || generation != _workspacePanelsLoadGeneration) {
        return;
      }
      if (!sameWorkspacePath(workspacePath, _workspacePath)) {
        _setHomeState(() {
          _chatHistoryLoadingWorkspaces.remove(workspace);
        });
        return;
      }
      unawaited(_loadProjectAutoByTaste());
      if (tasteCodePluginsEnabled) {
        unawaited(_loadPlugins().catchError((_) => <PluginSummaryItem>[]));
      } else {
        _applyPluginSummaries(const []);
      }
      _setHomeState(() {
        _projectRoot = files;
        _setSavedChatHistoryForWorkspace(workspacePath, chatHistory);
        _workspaceTodos = todos;
        _diff = diff;
        _gitStatus = gitStatus;
      });
      _autoFollowRunningChatForWorkspace(workspacePath);
    } catch (error) {
      if (!mounted || generation != _workspacePanelsLoadGeneration) {
        return;
      }
      _setHomeState(() {
        _chatHistoryLoadingWorkspaces.remove(workspace);
        _status = 'workspace panel error';
      });
      unawaited(_loadProjectChatHistoryForWorkspace(workspace));
    }
  }

  Future<List<ProjectChatHistoryItem>> _fetchVisibleProjectChatHistory(
    String workspacePath,
  ) async {
    final history = await _chatApi.fetchProjectChatHistory(cwd: workspacePath);
    return _visibleSavedChatHistoryForWorkspace(workspacePath, history);
  }

  Future<void> _loadProjectChatHistoryForWorkspace(String workspacePath) async {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty ||
        _chatHistoryLoadingWorkspaces.contains(workspace)) {
      return;
    }
    final generation = (_projectHistoryLoadGeneration[workspace] ?? 0) + 1;
    _projectHistoryLoadGeneration[workspace] = generation;
    _setHomeState(() {
      _chatHistoryLoadingWorkspaces.add(workspace);
    });
    try {
      final history = await _fetchVisibleProjectChatHistory(workspace);
      if (!mounted || _projectHistoryLoadGeneration[workspace] != generation) {
        return;
      }
      _setHomeState(() {
        _setSavedChatHistoryForWorkspace(workspace, history);
      });
      _autoFollowRunningChatForWorkspace(workspace);
    } catch (_) {
      if (!mounted || _projectHistoryLoadGeneration[workspace] != generation) {
        return;
      }
      _setHomeState(() {
        _chatHistoryLoadingWorkspaces.remove(workspace);
        // Preserve the last known sidebar history on transient failures instead
        // of replacing it with an empty list and making chats disappear.
        _chatHistoryByWorkspace.putIfAbsent(workspace, () => const []);
      });
    }
  }

  void _setSavedChatHistoryForWorkspace(
    String workspacePath,
    List<ProjectChatHistoryItem> history,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty) {
      return;
    }
    final existing = _chatHistoryByWorkspace[workspace] ?? const [];
    _chatHistoryByWorkspace[workspace] = mergeProjectChatHistoryRefresh(
      existing: existing,
      refreshed: history,
      archivedIds: _archivedChatHistoryIdsForWorkspace(workspace),
    );
    _chatHistoryLoadingWorkspaces.remove(workspace);
  }

  void _autoFollowRunningChatForWorkspace(String workspacePath) {
    if (!mounted ||
        _pluginsPageVisible ||
        _providerManagerPageVisible ||
        _settingsPageVisible) {
      return;
    }
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty || !sameWorkspacePath(workspace, _workspacePath)) {
      return;
    }
    final activeChat = _activeChat;
    final activeSummary = _conversationStore.summaryFor(_activeChatId);
    final userHasSelectedChat = !activeChat.isReusableEmptyChat ||
        activeChat.hasLiveWork ||
        activeSummary?.running == true;
    if (userHasSelectedChat) {
      return;
    }
    final history = _chatHistoryByWorkspace[workspace] ?? const [];
    final running = history
        .where((item) =>
            item.running && canonicalChatHistoryId(item.chatId).isNotEmpty)
        .toList(growable: false);
    if (running.isEmpty) {
      return;
    }
    running.sort((a, b) => b.updatedAt.compareTo(a.updatedAt));
    final item = running.first;
    final chatId = canonicalChatHistoryId(item.chatId);
    if (!_autoFollowedRunningChatIds.add('$workspace|$chatId')) {
      return;
    }
    debugPrint(
      '[TasteCode ChatHistory] auto-following running chat: '
      'chatId=$chatId workspace=$workspace status=${item.status}',
    );
    unawaited(_hydrateProjectChat(
      item,
      showLoading: false,
      followLiveChat: true,
    ));
  }

  Future<void> _refreshGitStatus({bool force = false}) async {
    if (_gitStatusRefreshInFlight) {
      return;
    }
    final now = DateTime.now();
    final lastRefresh = _lastGitStatusRefreshAt;
    if (!force &&
        lastRefresh != null &&
        now.difference(lastRefresh) < const Duration(seconds: 3)) {
      return;
    }
    final workspacePath = _workspacePath;
    if (workspacePath.trim().isEmpty) {
      return;
    }
    _gitStatusRefreshInFlight = true;
    try {
      final status = await _api.fetchGitStatus(
        fallbackCwd: workspacePath,
        cwd: workspacePath,
      );
      if (!mounted || !sameWorkspacePath(workspacePath, _workspacePath)) {
        return;
      }
      _setHomeState(() {
        _gitStatus = status;
        _lastGitStatusRefreshAt = DateTime.now();
      });
    } catch (_) {
      // Git status is best-effort; keep the last visible branch instead of
      // flashing an error while the runtime or workspace is temporarily busy.
    } finally {
      _gitStatusRefreshInFlight = false;
    }
  }

  void _scheduleGitStatusRefresh({bool force = false}) {
    _gitStatusRefreshDebounceTimer?.cancel();
    _gitStatusRefreshDebounceTimer = Timer(
      const Duration(milliseconds: 250),
      () {
        _gitStatusRefreshDebounceTimer = null;
        if (!mounted) {
          return;
        }
        unawaited(_refreshGitStatus(force: force));
      },
    );
  }

  void _startGitStatusRefreshPolling() {
    _gitStatusRefreshTimer?.cancel();
    _gitStatusRefreshTimer = Timer.periodic(
      const Duration(seconds: 15),
      (_) => _scheduleGitStatusRefresh(),
    );
  }

  Future<void> _refreshDiff() async {
    try {
      final diff = await _api.fetchDiff(cwd: _workspacePath);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _diff = diff;
      });
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'diff refresh failed';
      });
    }
  }

  void _scheduleAutoDiffRefresh() {
    _autoDiffRefreshTimer?.cancel();
    _autoDiffRefreshTimer = Timer(const Duration(milliseconds: 450), () {
      _autoDiffRefreshTimer = null;
      if (!mounted) {
        return;
      }
      unawaited(_refreshDiff());
    });
  }

  bool _eventShouldRefreshDiff(RuntimeEvent event) {
    if (event.type == 'done' || event.type == 'error') {
      final summary = event.result?.turnSummary ?? event.turnSummary;
      if (summary?.hasChanges ?? false) {
        return true;
      }
      final result = event.result;
      if (result != null) {
        return result.tools.any(_toolShouldRefreshDiff);
      }
    }
    final tool = event.tool;
    return tool != null && _toolShouldRefreshDiff(tool);
  }

  bool _toolShouldRefreshDiff(RuntimeTool tool) {
    if (tool.running) {
      return false;
    }
    if (extractChangedFileSummaries(
          tool,
          workspacePath: _workspacePath,
        ).isNotEmpty ||
        extractToolRawDiff(tool, workspacePath: _workspacePath)
            .trim()
            .isNotEmpty) {
      return true;
    }
    final simple = simplifyToolName(tool.name);
    return simple == 'edit' ||
        simple == 'write' ||
        simple == 'create' ||
        simple == 'update';
  }

  Future<void> _checkoutGitBranch(String branch) async {
    final trimmed = branch.trim();
    if (trimmed.isEmpty) {
      return;
    }
    _setHomeState(() {
      _status = 'switching branch';
    });
    try {
      final workspacePath = _workspacePath;
      final status = await _api.checkoutGitBranch(
        trimmed,
        fallbackCwd: workspacePath,
        cwd: workspacePath,
      );
      final diff = await _api.fetchDiff(cwd: workspacePath);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _gitStatus = status;
        _diff = diff;
        _status = 'branch switched';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'branch switch failed';
      });
    }
  }

  Future<void> _runGitAction(RuntimeGitAction action) async {
    final workspacePath = _workspacePath;
    final label = runtimeGitActionLabel(action).toLowerCase();
    _setHomeState(() {
      _status = '$label…';
    });
    try {
      final result = await _api.runGitAction(
        action,
        fallbackCwd: workspacePath,
        cwd: workspacePath,
      );
      final diff = await _api.fetchDiff(cwd: workspacePath);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _gitStatus = result.status;
        _diff = diff;
        _status = runtimeGitActionDoneLabel(action);
      });
      final detail = result.message.trim().isNotEmpty
          ? '${runtimeGitActionDoneLabel(action)}: ${result.message.trim()}'
          : runtimeGitActionDoneLabel(action);
      showTasteCodeToast(context, detail);
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = '${runtimeGitActionLabel(action).toLowerCase()} failed';
      });
      showTasteCodeToast(
        context,
        '${runtimeGitActionLabel(action)} failed: $error',
        error: true,
      );
    }
  }

  Future<void> _toggleTurnChangePatch(ChatMessage message) async {
    if (_activeChat.busy) {
      showTasteCodeToast(
        context,
        'Wait for the active turn to finish before changing files.',
        error: true,
      );
      return;
    }
    if (!identical(message, _latestAssistantMessage)) {
      showTasteCodeToast(
        context,
        'Only the latest assistant turn can be changed.',
        error: true,
      );
      return;
    }
    final summary = message.turnSummary ??
        (message.tools.isEmpty
            ? null
            : buildTurnToolSummary(
                message.tools.values.toList(),
                workspacePath: _workspacePath,
              ));
    final patch = buildTurnPatchForApply(
      summary: summary,
      tools: message.tools.values.toList(),
      workspacePath: _workspacePath,
    );
    if (patch.trim().isEmpty) {
      showTasteCodeToast(
        context,
        'No reversible patch is available for the latest turn.',
        error: true,
      );
      return;
    }
    final reverse = !message.turnChangesReverted;
    _setHomeState(() {
      message.turnChangeActionRunning = true;
      message.turnChangeActionError = '';
      _status = reverse ? 'undoing latest turn' : 'reapplying latest turn';
    });
    try {
      final workspacePath = _workspacePath;
      final result = await _api.applyGitPatch(
        patch,
        reverse: reverse,
        fallbackCwd: workspacePath,
        cwd: workspacePath,
      );
      RuntimeDiff? diff;
      try {
        diff = await _api.fetchDiff(cwd: workspacePath);
      } catch (_) {}
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        message.turnChangesReverted = reverse;
        message.turnChangeActionRunning = false;
        message.turnChangeActionError = '';
        _gitStatus = result.status;
        if (diff != null) {
          _diff = diff;
        }
        _reviewDiffScope = ReviewDiffScope.latestTurn;
        _reviewTabOpen = true;
        _status = reverse ? 'latest turn undone' : 'latest turn reapplied';
      });
      showTasteCodeToast(
        context,
        reverse
            ? 'Latest turn changes undone'
            : 'Latest turn changes reapplied',
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      final detail = _turnChangePatchErrorText(error);
      _setHomeState(() {
        message.turnChangeActionRunning = false;
        message.turnChangeActionError = detail;
        _status =
            reverse ? 'latest turn undo failed' : 'latest turn reapply failed';
      });
      showTasteCodeToast(
        context,
        reverse
            ? 'Undo latest turn failed: $detail'
            : 'Reapply latest turn failed: $detail',
        error: true,
      );
    }
  }

  String _turnChangePatchErrorText(Object error) {
    if (error is TasteCodeApiException) {
      try {
        final decoded = jsonDecode(error.body);
        final body = decoded is Map
            ? decoded.map((key, value) => MapEntry('$key', value))
            : const <String, Object?>{};
        final message = body['error']?.toString().trim() ?? '';
        if (message.isNotEmpty) {
          return message;
        }
      } catch (_) {}
      return error.userMessage;
    }
    return error.toString();
  }

  Future<void> _refreshTodos() async {
    try {
      final activeChat = _activeChat;
      final workspacePath = normalizeWorkspacePath(activeChat.workspacePath);
      if (workspacePath.isEmpty) {
        _setHomeState(() {
          _workspaceTodos = const [];
        });
        return;
      }
      final todos = await _api.fetchTodos(
        chatId: activeChat.id,
        cwd: workspacePath,
      );
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _workspaceTodos = todos;
      });
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'todo refresh failed';
      });
    }
  }

  Future<void> _createTerminal() async {
    final name = 'Terminal ${_nextEmbeddedTerminalId++}';
    EmbeddedTerminalSession? terminal;
    _setHomeState(() {
      _terminalVisible = true;
      _status = 'terminal connecting';
    });
    try {
      final runtimeTerminal = await _api.createTerminal(
        name: name,
        cwd: _terminalWorkspaceCWD,
      );
      terminal = EmbeddedTerminalSession(
        id: runtimeTerminal.id,
        name: runtimeTerminal.name,
        cwd: runtimeTerminal.cwd,
      );
      if (!mounted) {
        terminal.dispose();
        return;
      }
      final session = terminal;
      _setHomeState(() {
        _embeddedTerminals.add(session);
        _activeEmbeddedTerminalId = session.id;
      });
      await terminal.connect(_api, onExit: (code) {
        if (!mounted) {
          return;
        }
        _setHomeState(() {
          _status =
              code >= 0 ? 'terminal exited $code' : 'terminal disconnected';
        });
      });
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'terminal ready';
      });
    } catch (error) {
      terminal?.dispose();
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        if (terminal != null) {
          _embeddedTerminals.removeWhere((item) => item.id == terminal!.id);
        }
        _status = 'terminal create failed';
      });
    }
  }

  void _clearActiveTerminalHistory() {
    final terminal = _activeEmbeddedTerminal;
    if (terminal == null) {
      return;
    }
    _setHomeState(() {
      terminal.clear();
      _status = 'terminal cleared';
    });
  }

  void _closeTerminal(String id) {
    EmbeddedTerminalSession? closed;
    _setHomeState(() {
      final index = _embeddedTerminals.indexWhere((item) => item.id == id);
      if (index < 0) {
        return;
      }
      closed = _embeddedTerminals.removeAt(index);
      if (_activeEmbeddedTerminalId == id) {
        if (_embeddedTerminals.isEmpty) {
          _activeEmbeddedTerminalId = null;
          _terminalVisible = false;
        } else {
          final nextIndex = math.min(index, _embeddedTerminals.length - 1);
          _activeEmbeddedTerminalId = _embeddedTerminals[nextIndex].id;
        }
      }
      _status =
          _embeddedTerminals.isEmpty ? 'terminal closed' : 'terminal closed';
    });
    closed?.dispose();
  }

  void _setDeveloperLogsVisible(bool visible) {
    if (visible && !tasteCodeDeveloperLogsEnabled) {
      return;
    }
    _setHomeState(() {
      _developerLogsVisible = visible;
      if (visible) {
        _terminalVisible = false;
      }
    });
    if (visible) {
      _startDeveloperLogPolling();
      unawaited(_refreshDeveloperLogs());
    } else {
      _developerLogsTimer?.cancel();
      _developerLogsTimer = null;
    }
  }

  void _startDeveloperLogPolling() {
    if (!tasteCodeDeveloperLogsEnabled) {
      _developerLogsTimer?.cancel();
      _developerLogsTimer = null;
      return;
    }
    _developerLogsTimer?.cancel();
    _developerLogsTimer = Timer.periodic(const Duration(seconds: 2), (_) {
      if (!mounted ||
          !_developerLogsVisible ||
          !tasteCodeDeveloperLogsEnabled) {
        return;
      }
      unawaited(_refreshDeveloperLogs(quiet: true));
    });
  }

  Future<void> _refreshDeveloperLogs({bool quiet = false}) async {
    if (!tasteCodeDeveloperLogsEnabled) {
      _developerLogsTimer?.cancel();
      _developerLogsTimer = null;
      if (mounted) {
        _setHomeState(() {
          _developerLogsVisible = false;
          _developerLogsLoading = false;
          _developerLogsError = '';
          _developerLogs = const [];
          _developerLogSources = const [];
          _developerLogScope = RuntimeLogScope.empty();
        });
      }
      return;
    }
    if (!quiet && mounted) {
      _setHomeState(() {
        _developerLogsLoading = true;
        _developerLogsError = '';
      });
    }
    try {
      final chat = _activeChat;
      final snapshot = await _api.fetchLogs(
        limit: 600,
        chatId: chat.id,
        cwd: chat.workspacePath,
      );
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _developerLogSources = snapshot.sources;
        _developerLogs = snapshot.lines;
        _developerLogScope = snapshot.scope;
        _developerLogsError = snapshot.error;
        _developerLogsLoading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _developerLogsError = error.toString();
        _developerLogsLoading = false;
      });
    }
  }

  EmbeddedTerminalSession? get _activeEmbeddedTerminal {
    final id = _activeEmbeddedTerminalId;
    if (id == null) {
      return _embeddedTerminals.isEmpty ? null : _embeddedTerminals.first;
    }
    for (final terminal in _embeddedTerminals) {
      if (terminal.id == id) {
        return terminal;
      }
    }
    return _embeddedTerminals.isEmpty ? null : _embeddedTerminals.first;
  }

  static const _standaloneChatWorkspaceMarker = '/.tastecode/standalone-chat/';

  String get _runtimeWorkspacePath {
    final sessionCWD = _session?.cwd.trim();
    if (sessionCWD != null && sessionCWD.isNotEmpty) {
      return _defaultRuntimeWorkspacePath(sessionCWD);
    }
    final rootPath = _projectRoot?.path.trim();
    if (rootPath != null && rootPath.isNotEmpty) {
      return normalizeWorkspacePath(rootPath);
    }
    if (kIsWeb) {
      return '';
    }
    return _defaultRuntimeWorkspacePath(io.Directory.current.path);
  }

  String _defaultRuntimeWorkspacePath(String path) {
    final normalized = normalizeWorkspacePath(path);
    if (normalized.isEmpty || _isPackagedAppRuntimePath(normalized)) {
      return '';
    }
    return normalized;
  }

  bool _isPackagedAppRuntimePath(String path) {
    if (kIsWeb) {
      return false;
    }
    final normalized = normalizeWorkspacePath(path).replaceAll('\\', '/');
    if (normalized.isEmpty) {
      return false;
    }
    final lower = normalized.toLowerCase();
    return lower.contains('.app/contents') ||
        lower.endsWith('.app') ||
        lower.contains('/build/macos/') ||
        lower.contains('/build/windows/') ||
        lower.contains('/build/linux/') ||
        lower.contains('/flutter/ephemeral/') ||
        lower.contains('/runner.app/') ||
        lower.contains('/release/');
  }

  bool _isStandaloneChatWorkspacePath(String path) {
    final normalized = normalizeWorkspacePath(path).replaceAll('\\', '/');
    return normalized.contains(_standaloneChatWorkspaceMarker);
  }

  /// True for any chat that belongs to the standalone (no-project) scope.
  ///
  /// Desktop standalone chats get a real on-disk workspace path containing
  /// [_standaloneChatWorkspaceMarker], while web standalone chats use an empty
  /// path. Treat both as the same scope so a chat created on one platform can
  /// still be reselected on the other, and so switching to a standalone chat
  /// finds it regardless of how its workspace was represented at creation time.
  bool _chatIsStandaloneScope(String workspacePath) {
    final normalized = normalizeWorkspacePath(workspacePath);
    return normalized.isEmpty || _isStandaloneChatWorkspacePath(normalized);
  }

  String _standaloneChatWorkspacePath() {
    if (kIsWeb) {
      return '';
    }
    final home = io.Platform.environment['HOME']?.trim();
    final base =
        (home == null || home.isEmpty) ? io.Directory.systemTemp.path : home;
    final timestamp = DateTime.now().toUtc().microsecondsSinceEpoch;
    final path = [
      base,
      '.tastecode',
      'standalone-chat',
      'chat-$timestamp-${_nextChatId.toString()}',
    ].join(io.Platform.pathSeparator);
    io.Directory(path).createSync(recursive: true);
    return normalizeWorkspacePath(path);
  }

  String get _workspacePath {
    final active = _activeWorkspacePath.trim();
    if (active.isNotEmpty) {
      return normalizeWorkspacePath(active);
    }
    return _runtimeWorkspacePath;
  }

  String get _terminalWorkspaceCWD {
    return _workspacePath;
  }
}
