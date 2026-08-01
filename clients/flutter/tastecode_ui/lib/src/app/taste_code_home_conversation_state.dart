// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeConversationState on _TasteCodeHomeState {
  ChatConversation get _activeChat {
    if (_chats.isEmpty) {
      return _ensureLocalChat(activate: true);
    }
    final activeId = canonicalChatHistoryId(_activeChatId);
    for (final chat in _chats) {
      if (canonicalChatHistoryId(chat.id) == activeId &&
          (normalizeWorkspacePath(chat.workspacePath).isEmpty ||
              _isStandaloneChatWorkspacePath(chat.workspacePath) ||
              _chatBelongsToActiveWorkspace(chat))) {
        return chat;
      }
    }
    // The active id is set but its chat isn't loaded yet (e.g. hydration is in
    // flight). Previously this fallback silently rewrote _activeChatId to an
    // arbitrary workspace chat, which made the UI display the wrong
    // conversation after switching. Keep a placeholder under the selected id so
    // the surface stays keyed to the row the user clicked until hydration lands.
    if (activeId.isNotEmpty) {
      return _ensureSelectedChatPlaceholder(activeId);
    }
    for (final chat in _chats) {
      if (_chatBelongsToActiveWorkspace(chat)) {
        _activeChatId = chat.id;
        _conversationStore.activeChatId = chat.id;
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

  ChatConversation _ensureLocalChat({required bool activate}) {
    final workspacePath = _workspacePath;
    final reusable = findReusableEmptyChatForWorkspace(_chats, workspacePath);
    if (reusable != null) {
      _removeDuplicateEmptyChats(reusable);
      reusable.context = freshChatRuntimeContext(_session);
      // Only update modelRoute if the chat doesn't already have one set.
      if (reusable.modelRoute.isEmpty) {
        reusable.modelRoute = _currentGlobalModelRoute();
      }
      if (activate || _activeChatId.isEmpty) {
        _activeChatId = reusable.id;
        _conversationStore.activateHydrated(reusable);
      }
      return reusable;
    }
    return _createFreshLocalChat(activate: activate);
  }

  ChatConversation _ensureSelectedChatPlaceholder(String activeId) {
    for (final chat in _chats) {
      if (canonicalChatHistoryId(chat.id) == activeId) {
        return chat;
      }
    }
    final summary = _conversationStore.summaryFor(activeId);
    final workspacePath =
        summary == null || normalizeWorkspacePath(summary.workspacePath).isEmpty
            ? _workspacePath
            : summary.workspacePath;
    final chat = ChatConversation(
      id: activeId,
      title: summary?.title.trim().isNotEmpty == true
          ? summary!.title
          : 'Chat history',
      workspacePath: workspacePath,
      status: 'loading chat',
      createdAt: summary?.createdAt,
      context: freshChatRuntimeContext(_session),
      modelRoute: summary?.modelRoute ?? ChatModelRoute.empty,
    );
    _chats.add(chat);
    _evictOldestInactiveChat();
    return chat;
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
      workspacePath: _standaloneChatWorkspacePath(),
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

  /// Soft cap on how many inactive chats keep their full message bodies in
  /// memory. Chats beyond this cap have their [ChatConversation.messages] /
  /// tool feed cleared (a title/preview snapshot is retained for the sidebar)
  /// and re-hydrate from the conversation store when reopened. Active, busy,
  /// or live-work chats are always protected.
  static const int _maxInactiveChatsWithBodies = 20;

  /// Compacts the oldest inactive chats once the in-memory body count exceeds
  /// [_maxInactiveChatsWithBodies]. Safe to call frequently: it short-circuits
  /// when under the cap. The currently active chat and any chat with live work
  /// in flight are never compacted.
  void _compactInactiveChats() {
    final activeId = canonicalChatHistoryId(_activeChatId);
    // Collect compaction candidates: chats with bodies that are not active and
    // have no live work. Ordered oldest-first by updatedAt so we evict the
    // least-recently-used bodies first.
    final candidates = <ChatConversation>[];
    for (final chat in _chats) {
      if (chat.isBodyCompacted) continue;
      if (canonicalChatHistoryId(chat.id) == activeId) continue;
      if (chat.hasLiveWork) continue;
      candidates.add(chat);
    }
    final excess = candidates.length - _maxInactiveChatsWithBodies;
    if (excess <= 0) return;
    candidates.sort((a, b) => a.updatedAt.compareTo(b.updatedAt));
    for (var i = 0; i < excess; i++) {
      candidates[i].compactBody();
    }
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
      final chat = _chatByIdAnyScope(_activeChatId);
      if (!(chat?.busy ?? false)) {
        _turnElapsedTimer?.cancel();
        _turnElapsedTimer = null;
        return;
      }
      if (chat != null) {
        _queueNotification('activeTurn', chat: chat);
      }
    });
  }

  void _attachRestoredWorkforceToChat(
    ChatConversation chat,
    RuntimeWorkforce workforce,
  ) {
    if (workforce.isEmpty) {
      return;
    }
    final assistant = trackedWorkforceMessageForChat(chat) ??
        chat.activeAssistant ??
        ChatMessage.assistant(
          '',
          turnDone: !workforce.hasActiveAgents,
          startedAt: DateTime.now(),
        );
    assistant.workforce = scopedWorkforceForChatUpdate(
      chat: chat,
      workforce: workforce,
    );
    if (assistant.workforce == null || assistant.workforce!.isEmpty) {
      assistant.workforce = workforce;
    }
    if (!chat.messages.contains(assistant)) {
      chat.messages.add(assistant);
    }
    chat.activeAssistant = assistant;
    _appendWorkforceCompletionReportIfReady(
      chat,
      assistant,
      assistant.workforce ?? workforce,
    );
    _updateChatWorkforceStatus(chat, assistant.workforce ?? workforce);
  }

  Future<void> _hydrateWorkforceSnapshotForWorkspace(
      String workspacePath) async {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty) {
      return;
    }
    final chat = _activeChat;
    if (!sameWorkspacePath(chat.workspacePath, workspace)) {
      return;
    }

    // On page reload the current chat often has no in-memory workforce message
    // yet. Query the workspace-wide runtime/ledger state first so the right
    // panel can recover active teams even before chat history detail is opened.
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
      _setHomeState(() {
        _attachRestoredWorkforceToChat(_activeChat, workforce);
        _rightPanelVisible = true;
        _workforceTabOpen = true;
      });
      _upsertSummaryForChat(_activeChat);
      _syncWorkforceSubscriptions();
      return;
    } catch (_) {
      // Fall back to the scope-specific hydration path below.
    }

    final scopes = _workforceScopesForChat(chat).where(
      (scope) => sameWorkspacePath(scope.workspacePath, workspace),
    );
    if (scopes.isEmpty) {
      final workspace = normalizeWorkspacePath(workspacePath);
      final chatId = chat.id.trim();
      if (workspace.isEmpty || chatId.isEmpty) {
        return;
      }
      unawaited(_hydrateWorkforceSnapshotForScope(_WorkforceSubscriptionScope(
        workspacePath: workspace,
        chatId: chatId,
      )));
      return;
    }
    for (final scope in scopes) {
      unawaited(_hydrateWorkforceSnapshotForScope(scope));
    }
  }

  Future<void> _hydrateWorkforceSnapshotForScope(
    _WorkforceSubscriptionScope scope,
  ) async {
    final workspace = normalizeWorkspacePath(scope.workspacePath);
    if (workspace.isEmpty ||
        !scope.hasSpecificTarget ||
        _workforceSnapshotHydrationScopes.contains(scope.key)) {
      return;
    }
    _workforceSnapshotHydrationScopes.add(scope.key);
    try {
      final queryChatId = _workforceQueryChatId(scope);
      RuntimeWorkforce liveWorkforce;
      try {
        liveWorkforce = await _api.fetchWorkforce(
          chatId: queryChatId,
          cwd: workspace,
          teamId: scope.teamId,
          agentId: scope.agentId,
        );
      } catch (_) {
        liveWorkforce = RuntimeWorkforce(
          source: 'live',
          teams: const [],
          agents: const [],
        );
      }
      final workforce = liveWorkforce.isEmpty
          ? await _api.fetchWorkforceSnapshot(
              chatId: queryChatId,
              cwd: workspace,
              teamId: scope.teamId,
              agentId: scope.agentId,
            )
          : liveWorkforce;
      if (!mounted ||
          workforce.isEmpty ||
          !sameWorkspacePath(workspace, _workspacePath)) {
        return;
      }
      if (_scopeHasTrackedWorkforce(scope)) {
        _applySubscribedWorkforce(scope, workforce);
        return;
      }
      _setHomeState(() {
        final chat = _activeChat;
        if (!_chatMatchesWorkforceScope(chat, scope)) {
          return;
        }
        final assistant = chat.activeAssistant;
        if (assistant == null) {
          return;
        }
        final scopedWorkforce = scopedWorkforceForChatUpdate(
          chat: chat,
          workforce: workforce,
        );
        if (scopedWorkforce.isEmpty) {
          return;
        }
        assistant.workforce = scopedWorkforce;
        _appendWorkforceCompletionReportIfReady(
            chat, assistant, scopedWorkforce);
        _updateChatWorkforceStatus(chat, scopedWorkforce);
      });
      _upsertSummaryForChat(_activeChat);
      _syncWorkforceSubscriptions();
    } catch (_) {
      // Snapshot hydration is opportunistic; live turns and SSE updates remain authoritative.
    } finally {
      _workforceSnapshotHydrationScopes.remove(scope.key);
    }
  }

  void _startWorkforceSubscription(ChatConversation chat) {
    if (!_chatNeedsWorkforceSubscription(chat) && !chat.busy) {
      _syncWorkforceSubscriptions();
      return;
    }
    for (final scope in _workforceScopesForChat(chat)) {
      _startWorkforceSubscriptionForScope(scope);
    }
  }

  void _startWorkforceSubscriptionForScope(_WorkforceSubscriptionScope scope) {
    final workspace = normalizeWorkspacePath(scope.workspacePath);
    if (workspace.isEmpty ||
        !scope.hasSpecificTarget ||
        _workforceSubscriptions.containsKey(scope.key)) {
      return;
    }
    _workforceReconnectTimers.remove(scope.key)?.cancel();
    _workforceSubscriptions[scope.key] = _api
        .streamWorkforceEvents(
      cwd: workspace,
      chatId: _workforceQueryChatId(scope),
      teamId: scope.teamId,
      agentId: scope.agentId,
      liveMonitor: true,
    )
        .listen(
      (event) {
        if (!mounted ||
            (event.type != 'workforce' &&
                !event.type.startsWith('team.') &&
                !event.type.startsWith('agent.'))) {
          return;
        }
        final workforce = event.workforce;
        if (workforce == null) {
          return;
        }
        _lastWorkforceSseEventAt = DateTime.now();
        _applySubscribedWorkforce(scope, workforce);
      },
      onError: (_) {
        _workforceSubscriptions.remove(scope.key);
        _scheduleWorkforceSubscriptionReconnect(scope);
      },
      onDone: () {
        _workforceSubscriptions.remove(scope.key);
        _scheduleWorkforceSubscriptionReconnect(scope);
      },
    );
  }

  void _scheduleWorkforceSubscriptionReconnect(
    _WorkforceSubscriptionScope scope,
  ) {
    if (!mounted ||
        _workforceReconnectTimers.containsKey(scope.key) ||
        !_scopeHasTrackedWorkforce(scope)) {
      return;
    }
    _workforceReconnectTimers[scope.key] =
        Timer(const Duration(seconds: 2), () {
      _workforceReconnectTimers.remove(scope.key);
      if (!mounted || !_scopeHasTrackedWorkforce(scope)) {
        return;
      }
      _startWorkforceSubscriptionForScope(scope);
    });
  }

  void _syncWorkforceSubscriptions() {
    final trackedScopes = _trackedWorkforceScopes();
    final trackedKeys = trackedScopes.map((scope) => scope.key).toSet();
    final scopesChanged =
        !_setEquals(_workforceSubscriptionScopeKeys, trackedKeys);
    _workforceSubscriptionScopeKeys = trackedKeys;
    for (final key in _workforceSubscriptions.keys.toList()) {
      if (trackedKeys.contains(key)) {
        continue;
      }
      unawaited(_workforceSubscriptions.remove(key)?.cancel());
      _workforceReconnectTimers.remove(key)?.cancel();
    }
    for (final scope in trackedScopes) {
      _startWorkforceSubscriptionForScope(scope);
    }
    if (scopesChanged || _workforceSnapshotTimer == null) {
      _syncWorkforceSnapshotPolling(trackedScopes);
    }
  }

  bool _setEquals(Set<String> a, Set<String> b) {
    if (a.length != b.length) {
      return false;
    }
    for (final value in a) {
      if (!b.contains(value)) {
        return false;
      }
    }
    return true;
  }

  Set<_WorkforceSubscriptionScope> _trackedWorkforceScopes() {
    final chat = _activeChat;
    if (!_chatNeedsWorkforceSubscription(chat) && !chat.busy) {
      return const <_WorkforceSubscriptionScope>{};
    }
    return _workforceScopesForChat(chat);
  }

  Set<_WorkforceSubscriptionScope> _workforceScopesForChat(
    ChatConversation chat,
  ) {
    final workspace = normalizeWorkspacePath(chat.workspacePath);
    if (workspace.isEmpty) {
      return const <_WorkforceSubscriptionScope>{};
    }
    final chatId = chat.id.trim();
    final workforce = trackedWorkforceForChat(chat);
    final scopes = <_WorkforceSubscriptionScope>{};
    if (workforce != null && !workforce.isEmpty) {
      for (final team in workforce.teams) {
        final teamId = team.teamId.trim();
        if (teamId.isNotEmpty) {
          scopes.add(_WorkforceSubscriptionScope(
            workspacePath: workspace,
            chatId: chatId,
            teamId: teamId,
          ));
        }
        for (final agent in team.agents) {
          final agentId = agent.agentId.trim();
          if (teamId.isEmpty && agentId.isNotEmpty) {
            scopes.add(_WorkforceSubscriptionScope(
              workspacePath: workspace,
              chatId: chatId,
              agentId: agentId,
            ));
          }
        }
      }
      for (final agent in workforce.agents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          scopes.add(_WorkforceSubscriptionScope(
            workspacePath: workspace,
            chatId: chatId,
            agentId: agentId,
          ));
        }
      }
    }
    if (scopes.isEmpty && chatId.isNotEmpty) {
      scopes.add(_WorkforceSubscriptionScope(
        workspacePath: workspace,
        chatId: chatId,
      ));
    }
    return scopes;
  }

  void _syncWorkforceSnapshotPolling([
    Set<_WorkforceSubscriptionScope>? trackedScopes,
  ]) {
    final scopes = trackedScopes ?? _trackedWorkforceScopes();
    if (scopes.isEmpty) {
      _workforceSnapshotTimer?.cancel();
      _workforceSnapshotTimer = null;
      return;
    }
    if (_workforceSnapshotTimer != null) {
      return;
    }
    _workforceSnapshotTimer = Timer.periodic(const Duration(seconds: 15), (_) {
      if (!mounted) {
        return;
      }
      final currentScopes = _trackedWorkforceScopes();
      if (currentScopes.isEmpty) {
        _workforceSnapshotTimer?.cancel();
        _workforceSnapshotTimer = null;
        return;
      }
      final lastSseEventAt = _lastWorkforceSseEventAt;
      if (lastSseEventAt != null &&
          DateTime.now().difference(lastSseEventAt) <
              const Duration(seconds: 12)) {
        return;
      }
      for (final scope in currentScopes) {
        unawaited(_hydrateWorkforceSnapshotForScope(scope));
      }
    });
    for (final scope in scopes) {
      unawaited(_hydrateWorkforceSnapshotForScope(scope));
    }
  }

  bool _scopeHasTrackedWorkforce(_WorkforceSubscriptionScope scope) {
    return _trackedWorkforceScopes().contains(scope);
  }

  bool _chatMatchesWorkforceScope(
    ChatConversation chat,
    _WorkforceSubscriptionScope scope,
  ) {
    if (!sameWorkspacePath(chat.workspacePath, scope.workspacePath)) {
      return false;
    }
    if (scope.chatId.isNotEmpty) {
      return chat.id == scope.chatId;
    }
    final workforce = trackedWorkforceForChat(chat);
    if (workforce == null || workforce.isEmpty) {
      return chat.busy && scope.teamId.isEmpty && scope.agentId.isEmpty;
    }
    if (scope.teamId.isNotEmpty) {
      return workforce.teams
              .any((team) => team.teamId.trim() == scope.teamId) ||
          workforce.agents.any((agent) => agent.teamId.trim() == scope.teamId);
    }
    if (scope.agentId.isNotEmpty) {
      for (final team in workforce.teams) {
        if (team.agents.any((agent) => agent.agentId.trim() == scope.agentId)) {
          return true;
        }
      }
      return workforce.agents
          .any((agent) => agent.agentId.trim() == scope.agentId);
    }
    return chat.busy || chatHasWorkforceTracking(chat);
  }

  bool _chatNeedsWorkforceSubscription(ChatConversation chat) {
    final workforce = trackedWorkforceForChat(chat);
    return workforce != null && !workforce.isEmpty;
  }

  void _appendWorkforceCompletionReportIfReady(
    ChatConversation chat,
    ChatMessage assistant,
    RuntimeWorkforce workforce,
  ) {
    if (workforce.isEmpty) {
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
    _WorkforceSubscriptionScope scope,
    RuntimeWorkforce workforce,
  ) {
    final updates = <ChatConversation, RuntimeWorkforce>{};
    for (final chat in _chats) {
      if (!_chatMatchesWorkforceScope(chat, scope) ||
          !chatHasWorkforceTracking(chat) && !chat.busy) {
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
        final assistant = trackedWorkforceMessageForChat(chat);
        if (assistant != null) {
          assistant.workforce = scopedWorkforce;
          _appendWorkforceCompletionReportIfReady(
              chat, assistant, scopedWorkforce);
        }
        _updateChatWorkforceStatus(chat, scopedWorkforce);
        _upsertSummaryForChat(chat);
      });
      _queueNotification('conversationSummaries');
    }
    if (activeUpdates.isNotEmpty) {
      _queueActiveWorkforceUpdates(activeUpdates);
    }
    if (backgroundUpdates.isNotEmpty && _workforceScopesChangedAfterApply()) {
      _syncWorkforceSubscriptions();
    }
  }

  bool _workforceScopesChangedAfterApply() {
    final nextKeys =
        _trackedWorkforceScopes().map((scope) => scope.key).toSet();
    return !_setEquals(_workforceSubscriptionScopeKeys, nextKeys);
  }

  void _queueActiveWorkforceUpdates(
    Map<ChatConversation, RuntimeWorkforce> updates,
  ) {
    if (updates.isEmpty) {
      return;
    }
    _pendingActiveWorkforceUpdates.addAll(updates);
    if (_activeWorkforceUpdateTimer != null) {
      return;
    }
    _activeWorkforceUpdateTimer = Timer(
      const Duration(milliseconds: 900),
      _flushActiveWorkforceUpdates,
    );
  }

  void _flushActiveWorkforceUpdates() {
    _activeWorkforceUpdateTimer?.cancel();
    _activeWorkforceUpdateTimer = null;
    if (!mounted || _pendingActiveWorkforceUpdates.isEmpty) {
      _pendingActiveWorkforceUpdates.clear();
      return;
    }
    final updates = Map<ChatConversation, RuntimeWorkforce>.from(
      _pendingActiveWorkforceUpdates,
    );
    _pendingActiveWorkforceUpdates.clear();
    updates.removeWhere(
      (chat, scopedWorkforce) =>
          !_chatIsActive(chat) ||
          !shouldApplyWorkforceUpdateToChat(
            chat: chat,
            workforce: scopedWorkforce,
          ),
    );
    if (updates.isEmpty) {
      return;
    }
    final appliedChats = <ChatConversation>[];
    _setHomeState(() {
      updates.forEach((chat, scopedWorkforce) {
        final assistant = trackedWorkforceMessageForChat(chat) ??
            _ensureAssistantForChat(chat);
        assistant.workforce = scopedWorkforce;
        _appendWorkforceCompletionReportIfReady(
            chat, assistant, scopedWorkforce);
        _updateChatWorkforceStatus(chat, scopedWorkforce);
        _showWorkforceInRightPanel();
        appliedChats.add(chat);
      });
    });
    for (final chat in appliedChats) {
      _upsertSummaryForChat(chat);
    }
    if (_workforceScopesChangedAfterApply()) {
      _syncWorkforceSubscriptions();
    }
  }

  String _workforceQueryChatId(_WorkforceSubscriptionScope scope) {
    // Runtime workforce snapshots can be reliably filtered by team/agent id,
    // while many persisted team snapshots do not carry a chat id. Keep chat
    // ownership in the Flutter scope and only send chatId for chat-only probes.
    if (scope.teamId.trim().isNotEmpty || scope.agentId.trim().isNotEmpty) {
      return '';
    }
    return scope.chatId;
  }
}
