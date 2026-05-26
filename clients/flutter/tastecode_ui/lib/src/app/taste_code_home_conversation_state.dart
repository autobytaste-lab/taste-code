// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeConversationState on _TasteCodeHomeState {
  ChatConversation get _activeChat {
    if (_chats.isEmpty) {
      return _ensureLocalChat(activate: true);
    }
    for (final chat in _chats) {
      if (chat.id == _activeChatId &&
          (normalizeWorkspacePath(chat.workspacePath).isEmpty ||
              _chatBelongsToActiveWorkspace(chat))) {
        return chat;
      }
    }
    for (final chat in _chats) {
      if (_chatBelongsToActiveWorkspace(chat)) {
        _activeChatId = chat.id;
        return chat;
      }
    }
    return _ensureLocalChat(activate: true);
  }

  List<ChatMessage> get _messages => _activeChat.messages;
  List<RuntimeTool> get _toolFeed => _activeChat.toolFeed;
  List<QueuedChatInput> get _queuedInputs => _activeChat.queuedInputs;
  set _queuedInputs(List<QueuedChatInput> value) {
    _activeChat.queuedInputs = value;
  }

  ChatMessage? get _activeAssistant => _activeChat.activeAssistant;

  bool get _busy => _activeChat.busy;

  String get _status => _activeChat.status;
  set _status(String value) {
    _activeChat.status = value;
  }

  RuntimeContext? get _context => _activeChat.context;

  void _notifyConversationSummariesChanged() {
    if (!mounted) {
      return;
    }
    _chatPerformanceProbe.recordSummaryRevision(reason: 'conversationSummary');
    _conversationSummariesRevision.value += 1;
  }

  void _notifyActiveConversationChanged() {
    if (!mounted) {
      return;
    }
    _chatPerformanceProbe.recordActiveConversationRevision();
    _activeConversationRevision.value += 1;
  }

  void _notifyActiveTurnChanged(ChatConversation chat) {
    if (!mounted || !_chatIsActive(chat)) {
      return;
    }
    _activeTurnRevision.value += 1;
  }

  ChatConversation _ensureLocalChat({required bool activate}) {
    final workspacePath = _workspacePath;
    final reusable = findReusableEmptyChatForWorkspace(_chats, workspacePath);
    if (reusable != null) {
      _removeDuplicateEmptyChats(reusable);
      reusable.context = freshChatRuntimeContext(_session);
      reusable.modelRoute = _currentGlobalModelRoute();
      if (activate || _activeChatId.isEmpty) {
        _activeChatId = reusable.id;
        _conversationStore.activateHydrated(reusable);
      }
      return reusable;
    }
    return _createFreshLocalChat(activate: activate);
  }

  ChatModelRoute _currentGlobalModelRoute() {
    final session = _session;
    final choice = activeProviderChoice(_providerChoices, session);
    return chatModelRouteForProviderSelection(
      session: session,
      choice: choice,
    );
  }

  ChatConversation _createFreshLocalChat({required bool activate}) {
    final chat = createFreshLocalChat(
      chats: _chats,
      workspacePath: _workspacePath,
      nextId: () => newLocalChatId(_nextChatId++),
      context: freshChatRuntimeContext(_session),
      modelRoute: _currentGlobalModelRoute(),
    );
    if (activate || _activeChatId.isEmpty) {
      _activeChatId = chat.id;
      _conversationStore.activateHydrated(chat);
    }
    return chat;
  }

  ChatConversation _createFreshStandaloneChat({required bool activate}) {
    final chat = createFreshLocalChat(
      chats: _chats,
      workspacePath: '',
      nextId: () => newLocalChatId(_nextChatId++),
      context: freshChatRuntimeContext(_session),
      modelRoute: _currentGlobalModelRoute(),
    );
    if (activate || _activeChatId.isEmpty) {
      _activeChatId = chat.id;
      _conversationStore.activateHydrated(chat);
    }
    return chat;
  }

  void _removeDuplicateEmptyChats(ChatConversation keep) {
    _chats.removeWhere((chat) {
      return chat.id != keep.id &&
          chat.isReusableEmptyChat &&
          sameWorkspacePath(chat.workspacePath, keep.workspacePath);
    });
  }

  bool _chatBelongsToActiveWorkspace(ChatConversation chat) {
    return sameWorkspacePath(chat.workspacePath, _workspacePath);
  }

  void _syncTurnElapsedTimer() {
    final hasRunningVisibleTurn =
        _chatByIdAnyScope(_activeChatId)?.busy ?? false;
    if (!hasRunningVisibleTurn) {
      _turnElapsedTimer?.cancel();
      _turnElapsedTimer = null;
      return;
    }
    if (_turnElapsedTimer != null) {
      return;
    }
    _turnElapsedTimer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (!mounted) {
        return;
      }
      if (!(_chatByIdAnyScope(_activeChatId)?.busy ?? false)) {
        _turnElapsedTimer?.cancel();
        _turnElapsedTimer = null;
        return;
      }
      _setHomeState(() {});
    });
  }

  Future<void> _hydrateWorkforceSnapshotForWorkspace(
      String workspacePath) async {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty ||
        _workforceSnapshotHydrationWorkspaces.contains(workspace)) {
      return;
    }
    _workforceSnapshotHydrationWorkspaces.add(workspace);
    try {
      RuntimeWorkforce liveWorkforce;
      try {
        liveWorkforce = await _api.fetchWorkforce(cwd: workspace);
      } catch (_) {
        liveWorkforce = RuntimeWorkforce(
          source: 'live',
          teams: const [],
          agents: const [],
        );
      }
      final workforce = liveWorkforce.isEmpty
          ? await _api.fetchWorkforceSnapshot(cwd: workspace)
          : liveWorkforce;
      if (!mounted ||
          workforce.isEmpty ||
          !sameWorkspacePath(workspace, _workspacePath)) {
        return;
      }
      if (_workspaceHasTrackedWorkforce(workspace)) {
        _applySubscribedWorkforce(workspace, workforce);
        return;
      }
      _setHomeState(() {
        final chat = _activeChat;
        if (!sameWorkspacePath(chat.workspacePath, workspace)) {
          return;
        }
        final assistant = chat.activeAssistant;
        if (assistant == null) {
          return;
        }
        assistant.workforce = workforce;
        _appendWorkforceCompletionReportIfReady(chat, assistant, workforce);
        _updateChatWorkforceStatus(chat, workforce);
      });
      _upsertSummaryForChat(_activeChat);
      _syncWorkforceSubscriptions();
    } catch (_) {
      // Snapshot hydration is opportunistic; live turns and SSE updates remain authoritative.
    } finally {
      _workforceSnapshotHydrationWorkspaces.remove(workspace);
    }
  }

  void _startWorkforceSubscription(ChatConversation chat) {
    if (!_chatNeedsWorkforceSubscription(chat)) {
      _syncWorkforceSubscriptions();
      return;
    }
    _startWorkforceSubscriptionForWorkspace(
      normalizeWorkspacePath(chat.workspacePath),
      chatId: chat.id,
    );
  }

  void _startWorkforceSubscriptionForWorkspace(
    String workspacePath, {
    String chatId = '',
  }) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty || _workforceSubscriptions.containsKey(workspace)) {
      return;
    }
    _workforceReconnectTimers.remove(workspace)?.cancel();
    _workforceSubscriptions[workspace] = _api
        .streamWorkforceEvents(
      cwd: workspace,
      chatId: chatId,
    )
        .listen(
      (event) {
        if (!mounted || event.type != 'workforce') {
          return;
        }
        final workforce = event.workforce;
        if (workforce == null) {
          return;
        }
        _applySubscribedWorkforce(workspace, workforce);
      },
      onError: (_) {
        _workforceSubscriptions.remove(workspace);
        _scheduleWorkforceSubscriptionReconnect(workspace);
      },
      onDone: () {
        _workforceSubscriptions.remove(workspace);
        _scheduleWorkforceSubscriptionReconnect(workspace);
      },
    );
  }

  void _scheduleWorkforceSubscriptionReconnect(String workspace) {
    if (!mounted ||
        _workforceReconnectTimers.containsKey(workspace) ||
        !_workspaceHasTrackedWorkforce(workspace)) {
      return;
    }
    _workforceReconnectTimers[workspace] =
        Timer(const Duration(seconds: 2), () {
      _workforceReconnectTimers.remove(workspace);
      if (!mounted || !_workspaceHasTrackedWorkforce(workspace)) {
        return;
      }
      _startWorkforceSubscriptionForWorkspace(workspace);
    });
  }

  void _syncWorkforceSubscriptions() {
    for (final workspace in _workforceSubscriptions.keys.toList()) {
      if (_workspaceHasTrackedWorkforce(workspace)) {
        continue;
      }
      unawaited(_workforceSubscriptions.remove(workspace)?.cancel());
      _workforceReconnectTimers.remove(workspace)?.cancel();
    }
    final trackedWorkspaces = _trackedWorkforceWorkspaces();
    for (final workspace in trackedWorkspaces) {
      _startWorkforceSubscriptionForWorkspace(workspace);
    }
    _syncWorkforceSnapshotPolling(trackedWorkspaces);
  }

  Set<String> _trackedWorkforceWorkspaces() {
    final trackedWorkspaces = <String>{};
    for (final chat in _chats) {
      if (!_chatNeedsWorkforceSubscription(chat)) {
        continue;
      }
      final workspace = normalizeWorkspacePath(chat.workspacePath);
      if (workspace.isNotEmpty) {
        trackedWorkspaces.add(workspace);
      }
    }
    return trackedWorkspaces;
  }

  void _syncWorkforceSnapshotPolling([Set<String>? trackedWorkspaces]) {
    final workspaces = trackedWorkspaces ?? _trackedWorkforceWorkspaces();
    if (workspaces.isEmpty) {
      _workforceSnapshotTimer?.cancel();
      _workforceSnapshotTimer = null;
      return;
    }
    if (_workforceSnapshotTimer != null) {
      return;
    }
    _workforceSnapshotTimer = Timer.periodic(const Duration(seconds: 2), (_) {
      if (!mounted) {
        return;
      }
      final currentWorkspaces = _trackedWorkforceWorkspaces();
      if (currentWorkspaces.isEmpty) {
        _workforceSnapshotTimer?.cancel();
        _workforceSnapshotTimer = null;
        return;
      }
      for (final workspace in currentWorkspaces) {
        unawaited(_hydrateWorkforceSnapshotForWorkspace(workspace));
      }
    });
    for (final workspace in workspaces) {
      unawaited(_hydrateWorkforceSnapshotForWorkspace(workspace));
    }
  }

  bool _workspaceHasTrackedWorkforce(String workspacePath) {
    final workspace = normalizeWorkspacePath(workspacePath);
    return _chats.any((chat) =>
        sameWorkspacePath(chat.workspacePath, workspace) &&
        _chatNeedsWorkforceSubscription(chat));
  }

  bool _chatNeedsWorkforceSubscription(ChatConversation chat) {
    final workforce = chat.activeAssistant?.workforce;
    return workforce != null &&
        !workforce.isEmpty &&
        (chat.busy || workforce.hasActiveAgents);
  }

  void _appendWorkforceCompletionReportIfReady(
    ChatConversation chat,
    ChatMessage assistant,
    RuntimeWorkforce workforce,
  ) {
    if (workforce.isEmpty || workforce.hasActiveAgents) {
      return;
    }
    final report = workforceCompletionReport(workforce);
    if (report.trim().isEmpty) {
      return;
    }
    if (assistant.text.contains('## Team agent report')) {
      return;
    }
    assistant.appendText('\n$report\n');
    assistant.markTurnDone(DateTime.now());
    chat.inactiveStreamTextCompacted = false;
  }

  void _applySubscribedWorkforce(
    String workspacePath,
    RuntimeWorkforce workforce,
  ) {
    final updates = <ChatConversation, RuntimeWorkforce>{};
    for (final chat in _chats) {
      if (!sameWorkspacePath(chat.workspacePath, workspacePath) ||
          !chatHasWorkforceTracking(chat)) {
        continue;
      }
      final scopedWorkforce = scopedWorkforceForChatUpdate(
        chat: chat,
        workforce: workforce,
      );
      if (shouldApplyWorkforceUpdateToChat(
        chat: chat,
        workforce: scopedWorkforce,
      )) {
        updates[chat] = scopedWorkforce;
      }
    }
    if (updates.isEmpty) {
      return;
    }
    final activeUpdates = <ChatConversation, RuntimeWorkforce>{};
    final backgroundUpdates = <ChatConversation, RuntimeWorkforce>{};
    updates.forEach((chat, scopedWorkforce) {
      if (_chatIsActive(chat)) {
        activeUpdates[chat] = scopedWorkforce;
      } else {
        backgroundUpdates[chat] = scopedWorkforce;
      }
    });
    if (backgroundUpdates.isNotEmpty) {
      backgroundUpdates.forEach((chat, scopedWorkforce) {
        final assistant = chat.activeAssistant;
        if (assistant != null) {
          assistant.workforce = scopedWorkforce;
          _appendWorkforceCompletionReportIfReady(
              chat, assistant, scopedWorkforce);
        }
        _updateChatWorkforceStatus(chat, scopedWorkforce);
        _upsertSummaryForChat(chat);
      });
      _notifyConversationSummariesChanged();
    }
    if (activeUpdates.isNotEmpty) {
      _setHomeState(() {
        activeUpdates.forEach((chat, scopedWorkforce) {
          final assistant = _ensureAssistantForChat(chat);
          assistant.workforce = scopedWorkforce;
          _appendWorkforceCompletionReportIfReady(
              chat, assistant, scopedWorkforce);
          _updateChatWorkforceStatus(chat, scopedWorkforce);
        });
      });
      for (final chat in activeUpdates.keys) {
        _upsertSummaryForChat(chat);
      }
    }
    _syncWorkforceSubscriptions();
    if (activeUpdates.isNotEmpty) {
      _scrollToBottomIfActive(_activeChat);
    }
  }
}
