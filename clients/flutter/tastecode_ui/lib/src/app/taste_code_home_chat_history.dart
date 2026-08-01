// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeChatHistory on _TasteCodeHomeState {
  void _startNewLocalChat() {
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _schedulePageVisible = false;
      _selectedSkill = null;
      _createFreshLocalChat(activate: true);
      _workspaceTodos = const [];
    });
    unawaited(_refreshTodos());
    _focusNode.requestFocus();
  }

  void _startNewStandaloneChat() {
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _schedulePageVisible = false;
      _createFreshStandaloneChat(activate: true);
      _workspaceTodos = const [];
    });
    _focusNode.requestFocus();
  }

  bool _isSidebarChatPinned(ProjectChatHistoryItem item) {
    return _pinnedSidebarChatIds.contains(
      canonicalChatHistoryId(item.chatId),
    );
  }

  void _toggleSidebarChatPinned(ProjectChatHistoryItem item) {
    final chatId = canonicalChatHistoryId(item.chatId);
    if (chatId.trim().isEmpty) {
      return;
    }
    late final bool pinned;
    _setHomeState(() {
      final next = Set<String>.from(_pinnedSidebarChatIds);
      pinned = !next.remove(chatId);
      if (pinned) {
        next.add(chatId);
      }
      _pinnedSidebarChatIds = next;
    });
    unawaited(_persistSidebarPinnedChats(_pinnedSidebarChatIds));
    if (mounted) {
      showTasteCodeToast(
        context,
        pinned ? 'Pinned chat' : 'Unpinned chat',
      );
    }
  }

  void _clearSidebarUnreadCompletedChat(String chatId) {
    final canonical = canonicalChatHistoryId(chatId);
    if (canonical.isEmpty ||
        !_unreadCompletedSidebarChatIds.contains(canonical)) {
      return;
    }
    _setHomeState(() {
      final next = Set<String>.from(_unreadCompletedSidebarChatIds)
        ..remove(canonical);
      _unreadCompletedSidebarChatIds = next;
    });
    unawaited(
      _persistSidebarUnreadCompletedChats(_unreadCompletedSidebarChatIds),
    );
  }

  void _markSidebarChatUnreadCompleted(String chatId) {
    final canonical = canonicalChatHistoryId(chatId);
    if (canonical.isEmpty ||
        canonical == canonicalChatHistoryId(_activeChatId)) {
      return;
    }
    _setHomeState(() {
      final next = Set<String>.from(_unreadCompletedSidebarChatIds)
        ..add(canonical);
      _unreadCompletedSidebarChatIds = next;
    });
    unawaited(
      _persistSidebarUnreadCompletedChats(_unreadCompletedSidebarChatIds),
    );
  }

  void _insertPrompt(String prompt) {
    if (_pluginsPageVisible ||
        _providerManagerPageVisible ||
        _settingsPageVisible) {
      _setHomeState(() {
        _pluginsPageVisible = false;
        _providerManagerPageVisible = false;
        _settingsPageVisible = false;
      });
    }
    _inputController.text = prompt;
    _inputController.selection = TextSelection.collapsed(
      offset: _inputController.text.length,
    );
    _focusNode.requestFocus();
  }

  Future<void> _submitPrompt(String prompt, {String? displayText}) async {
    final trimmed = prompt.trim();
    if (trimmed.isEmpty) {
      return;
    }
    if (_pluginsPageVisible ||
        _providerManagerPageVisible ||
        _settingsPageVisible) {
      _setHomeState(() {
        _pluginsPageVisible = false;
        _providerManagerPageVisible = false;
        _settingsPageVisible = false;
      });
    }
    final display = displayText?.trim();
    if (display != null) {
      if (isAutoByTastelashPrompt(trimmed)) {
        _activeChat.AutoByTasteBootstrapped = true;
      }
      await _queueInputForActiveChat(
        input: trimmed,
        displayText: display.isEmpty ? 'Start AutoByTaste workflow' : display,
        attachments: const [],
      );
      return;
    }
    _inputController.text = trimmed;
    _inputController.selection = TextSelection.collapsed(
      offset: _inputController.text.length,
    );
    await _sendCurrentInput();
  }

  Future<void> _submitBrowserElementPrompt(
    String prompt,
    BrowserElementContext context,
    BrowserSourceTraceContext sourceTrace,
    BrowserInspectTargetLanguage targetLanguage,
  ) async {
    final trimmed = prompt.trim();
    if (trimmed.isEmpty || !context.hasMinimumSendContext) {
      return;
    }
    final message = formatBrowserElementChatPrompt(
      userRequest: trimmed,
      context: context,
      sourceTrace: sourceTrace,
      targetLanguage: targetLanguage,
    );
    final displayText = formatBrowserElementChatDisplayText(
      userRequest: trimmed,
      context: context,
    );
    await _submitPrompt(message, displayText: displayText);
  }

  ChatConversation? _chatById(String id) {
    final target = canonicalChatHistoryId(id);
    if (target.isEmpty) {
      return null;
    }
    for (final chat in _chats) {
      if (canonicalChatHistoryId(chat.id) == target &&
          _chatBelongsToActiveWorkspace(chat)) {
        return chat;
      }
    }
    return null;
  }

  ChatConversation? _chatByIdAnyScope(String id) {
    final target = canonicalChatHistoryId(id);
    if (target.isEmpty) {
      return null;
    }
    for (final chat in _chats) {
      if (canonicalChatHistoryId(chat.id) == target) {
        return chat;
      }
    }
    return null;
  }

  void _openProjectHistory(ProjectChatHistoryItem item) {
    final chatId = canonicalChatHistoryId(item.chatId);
    if (chatId.isNotEmpty) {
      _clearSidebarUnreadCompletedChat(chatId);
      debugPrint(
          '[TasteCode ChatHistory] _openProjectHistory fetching backend state: chatId=$chatId, item.title=${item.title}, item.chatId=${item.chatId}');
      if (item.running) {
        _openRunningProjectHistory(item);
        return;
      }
      _runningChatDisplaySession?.cancel();
      _runningChatDisplaySession = null;
      // Select the clicked history row synchronously before kicking off the
      // async hydration. This prevents a one-frame gap where the shell has left
      // the landing/previous surface but the selected conversation placeholder
      // has not painted yet, which showed up as a white empty flash when
      // opening a running conversation.
      final alreadyHydrating = _hydratingChatIds.contains(chatId);
      _setHomeState(() {
        _pluginsPageVisible = false;
        _providerManagerPageVisible = false;
        _settingsPageVisible = false;
        final selected = _ensureHistoryPlaceholder(item);
        _activeChatId = chatId;
        _conversationStore.activate(
          chatId,
          preserveHydratedDetail: selected.hasLiveWork ||
              (item.running && selected.messages.isNotEmpty),
        );
        _chatHydrationErrors.remove(chatId);
        if (!alreadyHydrating) {
          _hydratingChatIds.add(chatId);
          _hydrationBufferedEvents.remove(chatId);
        }
        if (selected.messages.isEmpty) {
          selected.status = currentHydrationStatus;
        }
        _workspaceTodos = const [];
      });
      _queueNotification('conversationSummaries');
      _queueNotification('activeConversation');
      _resetConversationScrollForSelectedChat(
        scrollToBottom: item.running,
      );
      final selectionAlreadyPrimed = !alreadyHydrating;
      unawaited(_hydrateProjectChat(
        item,
        followLiveChat: item.running,
        selectionAlreadyPrimed: selectionAlreadyPrimed,
      ));
      _focusNode.requestFocus();
      return;
    }
    debugPrint(
        '[TasteCode ChatHistory] _openProjectHistory chatId empty, inserting prompt instead');
    _insertPrompt(
      'Continue from project chat "${item.title}" and use the current project context.',
    );
  }

  void _openStandaloneChat(ProjectChatHistoryItem item) {
    final chatId = canonicalChatHistoryId(item.chatId);
    if (chatId.isEmpty) {
      return;
    }
    _clearSidebarUnreadCompletedChat(chatId);
    // A standalone chat's workspace path is either empty (web) or carries the
    // standalone marker (desktop on-disk path). Match on the scope, not on an
    // empty path, so desktop standalone chats can be reselected after they have
    // been hydrated. Without this, the lookup silently missed every desktop
    // standalone chat and the click did nothing while the row fell out of the
    // derived sidebar list.
    ChatConversation? chat;
    for (final candidate in _chats) {
      if (canonicalChatHistoryId(candidate.id) == chatId &&
          _chatIsStandaloneScope(candidate.workspacePath)) {
        chat = candidate;
        break;
      }
    }
    final cached = _conversationStore.detailFor(chatId)?.chat;
    if (chat == null &&
        cached != null &&
        _chatIsStandaloneScope(cached.workspacePath)) {
      chat = cached;
    }
    // If the chat isn't materialized yet (e.g. it only exists as a saved history
    // row and hydration hasn't run), keep a placeholder under the selected id so
    // the surface stays keyed to the row the user clicked. Previously we bailed
    // out here, which left _activeChatId pointing at the previous chat (so the
    // prompt looked "lost") and let the clicked chat fall out of the sidebar
    // because its summary stayed inactive with no messages.
    final selectedChat = chat ?? _ensureSelectedChatPlaceholder(chatId);
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _schedulePageVisible = false;
      final existingIndex = _chats.indexWhere(
        (candidate) => canonicalChatHistoryId(candidate.id) == chatId,
      );
      if (existingIndex >= 0) {
        _chats[existingIndex] = selectedChat;
      } else {
        _chats.add(selectedChat);
      }
      _evictOldestInactiveChat();
      _activeChatId = chatId;
      if (item.running && !selectedChat.busy) {
        selectedChat
          ..busy = true
          ..status =
              item.status.trim().isEmpty ? selectedChat.status : item.status;
      }
      _conversationStore.activateHydrated(selectedChat);
      _flushPendingAssistantText(chat: selectedChat, force: true);
      _workspaceTodos = const [];
      _status = selectedChat.busy ? selectedChat.status : 'ready';
    });
    const shouldFollowLiveChat = false;
    _queueNotification('conversationSummaries');
    _queueNotification('activeConversation');
    _syncTurnElapsedTimer();
    _resetConversationScrollForSelectedChat(
      scrollToBottom: shouldFollowLiveChat,
    );
    _focusNode.requestFocus();
    // Standalone history rows can be backed only by a lightweight sidebar
    // summary or a stale in-memory placeholder. When a background turn has just
    // completed, the unread/completed badge may already be correct while the
    // cached conversation body still contains only the prompt. Fetch the latest
    // display state after selecting the row so the final assistant response is
    // visible immediately instead of only after a browser reload/full hydrate.
    unawaited(_refreshChatDisplayState(
      chatId,
      followLiveChat: shouldFollowLiveChat,
    ));
    // Now that the active chat has switched, reclaim memory from the oldest
    // inactive chats that exceed the in-memory body cap.
    _compactInactiveChats();
  }

  _RunningChatDisplaySession _startRunningChatDisplaySession(String chatId) {
    final normalized = canonicalChatHistoryId(chatId);
    final previous = _runningChatDisplaySession;
    if (previous != null &&
        previous.chatId == normalized &&
        !previous.cancelled &&
        chatIdsReferToSameActiveConversation(
          chatId: normalized,
          activeChatId: _activeChatId,
        )) {
      return previous;
    }
    previous?.cancel();
    final session = _RunningChatDisplaySession(
      chatId: normalized,
      startedAt: DateTime.now(),
    );
    _runningChatDisplaySession = session;
    session.richContentTimer = Timer(const Duration(milliseconds: 900), () {
      if (!mounted ||
          session.cancelled ||
          !identical(_runningChatDisplaySession, session) ||
          !chatIdsReferToSameActiveConversation(
            chatId: normalized,
            activeChatId: _activeChatId,
          )) {
        return;
      }
      session.allowRichContent = true;
      _queueNotification('activeTurn', chat: _chatByIdAnyScope(normalized));
    });
    return session;
  }

  bool _isSwitchingToRunningChat(String chatId) {
    final session = _runningChatDisplaySession;
    if (session == null || session.cancelled || session.allowRichContent) {
      return false;
    }
    final normalized = canonicalChatHistoryId(chatId);
    return normalized.isNotEmpty &&
        session.chatId == normalized &&
        chatIdsReferToSameActiveConversation(
          chatId: normalized,
          activeChatId: _activeChatId,
        );
  }

  bool _runningChatSwitchThrottleActive(String chatId) {
    final session = _runningChatDisplaySession;
    if (session == null || session.cancelled) {
      return false;
    }
    final normalized = canonicalChatHistoryId(chatId);
    return normalized.isNotEmpty &&
        session.chatId == normalized &&
        session.inInitialThrottleWindow;
  }

  bool _runningChatDisplaySessionStillCurrent(
    _RunningChatDisplaySession session,
  ) {
    return mounted &&
        !session.cancelled &&
        identical(_runningChatDisplaySession, session) &&
        chatIdsReferToSameActiveConversation(
          chatId: session.chatId,
          activeChatId: _activeChatId,
        );
  }

  void _openRunningProjectHistory(ProjectChatHistoryItem item) {
    final chatId = canonicalChatHistoryId(item.chatId);
    if (chatId.isEmpty) {
      return;
    }
    _clearSidebarUnreadCompletedChat(chatId);
    final session = _startRunningChatDisplaySession(chatId);
    final alreadyHydrating = _hydratingChatIds.contains(chatId);
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _schedulePageVisible = false;
      final selected = _ensureHistoryPlaceholder(item);
      selected
        ..busy = true
        ..status = item.status.trim().isEmpty ? 'running' : item.status;
      _activeChatId = chatId;
      _conversationStore.activate(
        chatId,
        preserveHydratedDetail: true,
      );
      _chatHydrationErrors.remove(chatId);
      if (!alreadyHydrating) {
        _hydrationBufferedEvents.remove(chatId);
      }
      _workspaceTodos = const [];
      _status = selected.status;
    });
    _queueNotification('conversationSummaries');
    _queueNotification('activeConversation');
    _resetConversationScrollForSelectedChat(scrollToBottom: false);
    unawaited(_refreshChatDisplayState(
      chatId,
      followLiveChat: false,
    ));
    session.hydrationTimer?.cancel();
    session.hydrationTimer = Timer(const Duration(milliseconds: 700), () {
      if (!_runningChatDisplaySessionStillCurrent(session)) {
        return;
      }
      unawaited(_hydrateProjectChat(
        item,
        followLiveChat: false,
        selectionAlreadyPrimed: true,
      ));
    });
    _focusNode.requestFocus();
    _compactInactiveChats();
  }

  ChatConversation _ensureHistoryPlaceholder(ProjectChatHistoryItem item) {
    final chatId = canonicalChatHistoryId(item.chatId);
    final title =
        item.title.trim().isEmpty ? 'Chat history' : item.title.trim();
    final status = item.running && item.status.trim().isNotEmpty
        ? item.status
        : currentHydrationStatus;
    final existingIndex = _chats.indexWhere(
      (chat) =>
          canonicalChatHistoryId(chat.id) == chatId &&
          _chatBelongsToActiveWorkspace(chat),
    );
    final existing = existingIndex >= 0 ? _chats[existingIndex] : null;
    final cached = _conversationStore.detailFor(chatId)?.chat;
    final reusable = existing?.hasLiveWork == true
        ? existing
        : cached != null &&
                _chatBelongsToActiveWorkspace(cached) &&
                (cached.hasLiveWork ||
                    (item.running && cached.messages.isNotEmpty))
            ? cached
            : null;
    // Preserve the existing updatedAt timestamp so that selecting a chat
    // doesn't jump its position in the timestamp-sorted sidebar list.
    final existingSummary =
        _conversationStore.summaryFor(canonicalChatHistoryId(item.chatId));
    final preservedUpdatedAt = existingSummary?.updatedAt;
    if (reusable != null) {
      reusable
        ..busy = item.running || reusable.busy
        ..status = status.trim().isEmpty ? reusable.status : status;
      if (existingIndex >= 0) {
        _chats[existingIndex] = reusable;
      } else {
        _chats.add(reusable);
      }
      _evictOldestInactiveChat();
      _conversationStore.upsertSummary(
        ConversationSummary.fromChat(reusable, active: chatId == _activeChatId)
            .copyWith(
          title: reusable.resolvedTitle,
          preview: reusable.preview,
          messageCount: math.max(item.messageCount, reusable.messageCount),
          userCount: math.max(item.userCount, reusable.userCount),
          assistantCount:
              math.max(item.assistantCount, reusable.assistantCount),
          running: item.running || reusable.hasLiveWork,
          status: item.status.trim().isEmpty ? reusable.status : item.status,
          hydrated: true,
          updatedAt: preservedUpdatedAt,
        ),
      );
      return reusable;
    }
    // Restore the chat-specific provider/model selection so the composer
    // displays the correct provider for this conversation when the user
    // switches between chat history items.
    final restoredModelRoute =
        existingSummary?.modelRoute ?? ChatModelRoute.empty;
    final chat = ChatConversation(
      id: chatId,
      title: title,
      workspacePath: _workspacePath,
      status: status,
      createdAt: item.createdAt,
      context: freshChatRuntimeContext(_session),
      modelRoute: restoredModelRoute,
    )..busy = item.running;
    if (existingIndex >= 0) {
      _chats[existingIndex] = chat;
    } else {
      _chats.add(chat);
    }
    _evictOldestInactiveChat();
    _conversationStore.upsertSummary(
      ConversationSummary.fromChat(chat, active: chatId == _activeChatId)
          .copyWith(
        title: title,
        preview: item.preview,
        messageCount: item.messageCount,
        userCount: item.userCount,
        assistantCount: item.assistantCount,
        running: item.running,
        status: item.status,
        hydrated: false,
        updatedAt: preservedUpdatedAt,
      ),
    );
    return chat;
  }

  Future<void> _refreshChatDisplayState(
    String chatId, {
    bool followLiveChat = false,
  }) async {
    final id = canonicalChatHistoryId(chatId);
    if (id.isEmpty ||
        _hydratingChatIds.contains(id) ||
        !_refreshingChatDisplayStateIds.add(id)) {
      return;
    }
    try {
      await _refreshChatDisplayStateOnce(id, followLiveChat: followLiveChat);
    } finally {
      _refreshingChatDisplayStateIds.remove(id);
    }
  }

  Future<void> _refreshChatDisplayStateOnce(
    String id, {
    required bool followLiveChat,
  }) async {
    final requestedChat = _chatByIdAnyScope(id);
    final workspacePath = requestedChat?.workspacePath.trim().isNotEmpty == true
        ? requestedChat!.workspacePath
        : _workspacePath;
    try {
      final displayState = await _chatApi.fetchChatDisplayState(
        id,
        cwd: workspacePath,
      );
      final runningSession = _runningChatDisplaySession;
      if (runningSession != null &&
          runningSession.chatId == id &&
          (runningSession.cancelled ||
              !chatIdsReferToSameActiveConversation(
                chatId: id,
                activeChatId: _activeChatId,
              ))) {
        return;
      }
      if (!mounted || canonicalChatHistoryId(displayState.chatId) != id) {
        return;
      }
      final existing = _chatByIdAnyScope(id);
      final title = existing?.title ??
          _conversationStore.summaryFor(id)?.title ??
          'Chat history';
      final refreshed = displayState.toChatConversation(
        title: title,
        activeSkills: existing?.activeSkills ?? const [],
        fallbackContext: existing?.context ?? freshChatRuntimeContext(_session),
        fallbackWorkspacePath: existing?.workspacePath ?? workspacePath,
      );
      final refreshedOrder = chatMessageOrderSummary(refreshed.messages);
      unawaited(_writeUiLogTrace(
        'message-trace phase=display-refresh-fetched chat=$id '
        '$refreshedOrder trace=${chatMessageOrderTrace(refreshed.messages)}',
      ));
      final existingDetail = _conversationStore.detailFor(id);
      if (existingDetail != null &&
          _displayStateWouldDowngradeHydratedChat(
            existingDetail,
            displayState,
            refreshed,
          )) {
        final wasActive = refreshedChatMayUpdateActiveConversation(
          refreshedChatId: id,
          activeChatIdAtApplyTime: _activeChatId,
        );
        if (!wasActive) {
          if (displayState.running) {
            existingDetail.chat
              ..busy = true
              ..status = displayState.status;
          } else {
            markConversationRuntimeIdle(existingDetail.chat);
          }
          _chatHydrationErrors.remove(id);
          _upsertSummaryForChat(existingDetail.chat);
          _queueNotification('conversationSummaries');
          return;
        }
        _setHomeState(() {
          if (displayState.running) {
            existingDetail.chat
              ..busy = true
              ..status = displayState.status;
          } else {
            markConversationRuntimeIdle(existingDetail.chat);
          }
          if (wasActive) {
            _activeChatId = id;
            _status = existingDetail.chat.status;
          }
          _chatHydrationErrors.remove(id);
        });
        _upsertSummaryForChat(existingDetail.chat);
        _queueNotification('conversationSummaries');
        if (refreshedChatMayUpdateActiveConversation(
          refreshedChatId: id,
          activeChatIdAtApplyTime: _activeChatId,
        )) {
          _queueNotification('activeConversation');
        }
        if (displayState.running && existingDetail.chat.hasLiveWork) {
          unawaited(_reattachRunningChatStream(
            existingDetail.chat,
            afterSeq: math.max(
              displayState.loadedThroughSeq,
              displayState.activeTurn?.seq ?? 0,
            ),
          ));
        }
        return;
      }
      final resolved = existing == null
          ? refreshed
          : reconcileRefreshedChatInPlace(
              existing,
              refreshed,
              backendRunning: displayState.running,
            );
      final detail = ConversationDetail(
        chat: resolved,
        hydratedThroughSeq: displayState.loadedThroughSeq,
        originalMessageCount: displayState.metrics.messageCount,
      );
      final wasActive = refreshedChatMayUpdateActiveConversation(
        refreshedChatId: id,
        activeChatIdAtApplyTime: _activeChatId,
      );
      if (!wasActive) {
        final existingIndex = _chats.indexWhere(
          (chat) => canonicalChatHistoryId(chat.id) == id,
        );
        if (existingIndex >= 0) {
          _chats[existingIndex] = resolved;
        } else {
          _chats.add(resolved);
        }
        _evictOldestInactiveChat();
        _conversationStore.cacheHydratedDetail(detail);
        _chatHydrationErrors.remove(id);
        _queueNotification('conversationSummaries');
        return;
      }
      _setHomeState(() {
        final existingIndex = _chats.indexWhere(
          (chat) => canonicalChatHistoryId(chat.id) == id,
        );
        if (existingIndex >= 0) {
          _chats[existingIndex] = resolved;
        } else {
          _chats.add(resolved);
        }
        _evictOldestInactiveChat();
        if (wasActive) {
          _conversationStore.hydrate(detail);
          _activeChatId = id;
          _status = resolved.busy ? resolved.status : 'ready';
        } else {
          _conversationStore.cacheHydratedDetail(detail);
        }
        _chatHydrationErrors.remove(id);
      });
      _queueNotification('conversationSummaries');
      if (refreshedChatMayUpdateActiveConversation(
        refreshedChatId: id,
        activeChatIdAtApplyTime: _activeChatId,
      )) {
        _queueNotification('activeConversation');
        if (followLiveChat && resolved.hasLiveWork) {
          _scrollToBottom();
        }
      }
      if (displayState.running && resolved.hasLiveWork) {
        unawaited(_reattachRunningChatStream(
          resolved,
          afterSeq: math.max(
            displayState.loadedThroughSeq,
            displayState.activeTurn?.seq ?? 0,
          ),
        ));
      }
    } on UnsupportedError {
      // Some transports do not expose the bounded display-state endpoint yet.
      // Leave the current live or cached projection untouched rather than
      // forcing a full history hydration from an opportunistic refresh.
    } catch (_) {
      // Display-state refresh is opportunistic; live stream state remains
      // authoritative and the full hydration path is still available when the
      // user explicitly opens a history item.
    }
  }

  bool _displayStateWouldDowngradeHydratedChat(
    ConversationDetail existingDetail,
    ChatDisplayState displayState,
    ChatConversation refreshed,
  ) {
    return refreshedConversationWouldDowngradeHydratedDetail(
      existingDetail,
      refreshed: refreshed,
      refreshedTruncated: displayState.truncated,
      refreshedOmittedMessages: displayState.omittedMessages,
      backendRunning: displayState.running,
    );
  }

  Future<void> _hydrateProjectChat(
    ProjectChatHistoryItem item, {
    bool showLoading = true,
    bool followLiveChat = false,
    bool selectionAlreadyPrimed = false,
  }) async {
    final chatId = canonicalChatHistoryId(item.chatId);
    debugPrint(
        '[TasteCode ChatHistory] _hydrateProjectChat called: chatId=$chatId, item.chatId=${item.chatId}, item.title=${item.title}');
    if (chatId.isEmpty) {
      debugPrint(
          '[TasteCode ChatHistory] _hydrateProjectChat skipped: chat id is empty');
      return;
    }
    final workspacePath = _workspacePath;
    final alreadyHydrating =
        _hydratingChatIds.contains(chatId) && !selectionAlreadyPrimed;
    _setHomeState(() {
      _pluginsPageVisible = false;
      _providerManagerPageVisible = false;
      _settingsPageVisible = false;
      _schedulePageVisible = false;
      final selected = _ensureHistoryPlaceholder(item);
      _activeChatId = chatId;
      _conversationStore.activate(
        chatId,
        preserveHydratedDetail: selected.hasLiveWork ||
            (item.running && selected.messages.isNotEmpty),
      );
      _chatHydrationErrors.remove(chatId);
      if (!alreadyHydrating) {
        _hydratingChatIds.add(chatId);
        _hydrationBufferedEvents.remove(chatId);
      }
      if (showLoading && selected.messages.isEmpty) {
        selected.status = currentHydrationStatus;
      }
      _workspaceTodos = const [];
    });
    _queueNotification('conversationSummaries');
    _queueNotification('activeConversation');
    _resetConversationScrollForSelectedChat(
      scrollToBottom: followLiveChat && item.running,
    );
    if (alreadyHydrating && !selectionAlreadyPrimed) {
      debugPrint(
          '[TasteCode ChatHistory] _hydrateProjectChat reselected while hydration is in flight: $chatId');
      _focusNode.requestFocus();
      return;
    }
    debugPrint(
        '[TasteCode ChatHistory] _hydrateProjectChat starting hydration for: $chatId');
    final hydrationStartedAt = DateTime.now();
    debugPrint(
        '[TasteCode ChatHistory] _hydrateProjectChat calling API: fetchProjectChatConversation(chatId=$chatId, cwd=$workspacePath)');
    try {
      final conversation = await _chatApi.fetchProjectChatConversation(
        chatId,
        cwd: workspacePath,
      );
      final runningSession = _runningChatDisplaySession;
      if (runningSession != null &&
          runningSession.chatId == chatId &&
          (runningSession.cancelled ||
              !chatIdsReferToSameActiveConversation(
                chatId: chatId,
                activeChatId: _activeChatId,
              ))) {
        return;
      }
      debugPrint(
          '[TasteCode ChatHistory] _hydrateProjectChat API response received: chatId=$chatId, messageCount=${conversation.messages.length}');
      if (!mounted) {
        debugPrint(
            '[TasteCode ChatHistory] _hydrateProjectChat widget not mounted, returning');
        return;
      }
      debugPrint(
          '[TasteCode ChatHistory] _hydrateProjectChat creating ConversationDetail...');
      var detail = ConversationDetail.fromProjectConversation(
        conversation,
        workspacePath: workspacePath,
        context: freshChatRuntimeContext(_session),
      );
      final existingLiveChat = _chatByIdAnyScope(chatId);
      if (existingLiveChat != null) {
        final backendRunning = conversation.running || item.running;
        final resolved = backendRunning ||
                existingLiveChat.hasActiveTurnBoundary
            ? mergeHydratedHistoryWithLiveSuffix(existingLiveChat, detail.chat)
            : reconcileRefreshedChatInPlace(
                existingLiveChat,
                detail.chat,
                backendRunning: backendRunning || existingLiveChat.hasLiveWork,
              );
        detail = ConversationDetail(
          chat: resolved,
          hydratedThrough: detail.hydratedThrough,
          hydratedThroughSeq: math.max(
            detail.hydratedThroughSeq,
            resolved.loadedThroughSeq,
          ),
          originalMessageCount: detail.originalMessageCount,
          isFullyLoaded: detail.isFullyLoaded,
          lastAccessedAt: detail.lastAccessedAt,
        );
      }
      final hydratedFeedPage = ConversationFeedPage.messages(
        conversationId: chatId,
        messages: detail.chat.messages,
        olderCursor: conversation.displayWindowFrom.toString(),
        hasOlder: detail.chat.hasMoreBefore,
      );
      if (!detail.chat.hasLiveWork || detail.chat.isHydratedThroughActiveTurn) {
        detail.chat.replaceMessagesFromFeed(hydratedFeedPage);
      } else {
        detail.chat.feedController.mergeNewestPage(hydratedFeedPage);
        detail.chat.messages
          ..clear()
          ..addAll(detail.chat.feedController.visibleMessages);
      }
      debugPrint(
          '[TasteCode ChatHistory] _hydrateProjectChat ConversationDetail created: hydratedThroughSeq=${detail.hydratedThroughSeq}, messageCount=${detail.chat.messages.length}');
      // Structured trace of the hydrated message seq range for display-order diagnostics.
      var hydrateMinSeq = 0;
      var hydrateMaxSeq = 0;
      for (final m in detail.chat.messages) {
        if (m.seq > 0) {
          if (hydrateMinSeq == 0 || m.seq < hydrateMinSeq) {
            hydrateMinSeq = m.seq;
          }
          if (m.seq > hydrateMaxSeq) {
            hydrateMaxSeq = m.seq;
          }
        }
      }
      unawaited(_writeUiLogTrace(
        'message-trace phase=hydrated chat=$chatId '
        '${chatMessageOrderSummary(detail.chat.messages)} '
        'loadedThroughSeq=${detail.hydratedThroughSeq} '
        'trace=${chatMessageOrderTrace(detail.chat.messages)}',
      ));
      final retainedTextChars = detail.chat.messages.fold<int>(
        0,
        (total, message) => total + message.text.length,
      );
      _chatPerformanceProbe.recordHistoryHydration(
        chatId: chatId,
        messageCount: detail.chat.messages.length,
        retainedTextChars: retainedTextChars,
        duration: DateTime.now().difference(hydrationStartedAt),
      );
      debugPrint(
          '[TasteCode ChatHistory] _hydrateProjectChat updating state: chatId=$chatId, messageCount=${detail.chat.messages.length}');
      _setHomeState(() {
        final wasActive = chatIdsReferToSameActiveConversation(
          chatId: chatId,
          activeChatId: _activeChatId,
        );
        final existingIndex = _chats.indexWhere(
          (chat) => canonicalChatHistoryId(chat.id) == chatId,
        );
        debugPrint(
            '[TasteCode ChatHistory] _hydrateProjectChat existingIndex=$existingIndex, wasActive=$wasActive');
        if (existingIndex >= 0) {
          _chats[existingIndex] = detail.chat;
        } else {
          _chats.add(detail.chat);
        }
        if (wasActive) {
          _conversationStore.hydrate(detail);
          _activeChatId = chatId;
          _workspaceTodos = const [];
          _status = detail.chat.busy ? detail.chat.status : 'ready';
        } else {
          _conversationStore.cacheHydratedDetail(detail);
        }
        _hydratingChatIds.remove(chatId);
      });
      _queueNotification('conversationSummaries');
      if (chatIdsReferToSameActiveConversation(
        chatId: chatId,
        activeChatId: _activeChatId,
      )) {
        _queueNotification('activeConversation');
        _syncTurnElapsedTimer();
      }
      debugPrint(
          '[TasteCode ChatHistory] _hydrateProjectChat replaying buffered events for: $chatId');
      _replayBufferedHydrationEvents(
        detail.chat,
        loadedThroughSeq: detail.hydratedThroughSeq,
      );
      if (chatIdsReferToSameActiveConversation(
        chatId: chatId,
        activeChatId: _activeChatId,
      )) {
        debugPrint(
            '[TasteCode ChatHistory] _hydrateProjectChat refreshing todos and scrolling to bottom');
        unawaited(_refreshTodos());
        if (followLiveChat && detail.chat.hasLiveWork) {
          _scrollToBottom();
        }
        _focusNode.requestFocus();
      }
      if (item.running || detail.chat.hasLiveWork) {
        // Full history hydration reads the persisted transcript. A chat that is
        // still running in the background can have newer live turn data only in
        // the runtime display-state endpoint, so apply that projection after the
        // persisted body lands. Without this, clicking a running background
        // project chat can show only the historical messages/status until a
        // later stream/display refresh arrives.
        unawaited(_refreshChatDisplayState(
          chatId,
          followLiveChat: followLiveChat,
        ));
      }
      debugPrint(
          '[TasteCode ChatHistory] _hydrateProjectChat completed successfully: $chatId (${DateTime.now().difference(hydrationStartedAt).inMilliseconds}ms)');
    } catch (error) {
      debugPrint(
          '[TasteCode ChatHistory] _hydrateProjectChat exception: chatId=$chatId, error=$error');
      if (!mounted) {
        return;
      }
      // Newly created chats with no messages yet will fail to fetch details.
      // The placeholder was already activated above, so just ensure it stays active.
      final isNoMessagesError = error.toString().contains('404') ||
          error.toString().contains('not found');
      if (isNoMessagesError) {
        debugPrint(
            '[TasteCode ChatHistory] _hydrateProjectChat no messages yet, activating placeholder: $chatId');
        _setHomeState(() {
          _hydratingChatIds.remove(chatId);
          _chatHydrationErrors.remove(chatId);
          final placeholder = _chatById(chatId);
          if (placeholder != null) {
            final wasActive = chatIdsReferToSameActiveConversation(
              chatId: chatId,
              activeChatId: _activeChatId,
            );
            _conversationStore.upsertSummary(
              ConversationSummary.fromChat(placeholder, active: wasActive)
                  .copyWith(hydrated: true),
            );
            if (wasActive && showLoading) {
              _status = placeholder.busy ? placeholder.status : 'ready';
            }
          }
        });
        final placeholder = _chatByIdAnyScope(chatId);
        if (placeholder != null) {
          _replayBufferedHydrationEvents(placeholder, loadedThroughSeq: 0);
        } else {
          _hydrationBufferedEvents.remove(chatId);
        }
        _queueNotification('conversationSummaries');
        if (chatIdsReferToSameActiveConversation(
          chatId: chatId,
          activeChatId: _activeChatId,
        )) {
          _queueNotification('activeConversation');
        }
        return;
      }
      _setHomeState(() {
        final wasActive = chatIdsReferToSameActiveConversation(
          chatId: chatId,
          activeChatId: _activeChatId,
        );
        _hydratingChatIds.remove(chatId);
        _chatHydrationErrors[chatId] = error.toString();
        final failed = _chatById(chatId);
        if (failed != null) {
          applyChatHydrationFailureState(failed, error.toString());
          _conversationStore.upsertSummary(
            ConversationSummary.fromChat(failed, active: wasActive)
                .copyWith(hydrated: false, status: 'chat load failed'),
          );
        }
        if (wasActive && showLoading) {
          _status = 'chat load failed';
        }
      });
      final failed = _chatByIdAnyScope(chatId);
      if (failed != null) {
        _replayBufferedHydrationEvents(failed, loadedThroughSeq: 0);
      } else {
        _hydrationBufferedEvents.remove(chatId);
      }
    }
  }

  ChatMessage? _messageWithOlderActivity(ChatConversation chat) {
    for (final message in chat.messages.reversed) {
      final activity = message.pagedActivity;
      if (activity != null && activity.hasOlderActivity) {
        return message;
      }
    }
    return null;
  }

  Future<void> _loadOlderActivityForActiveChat() async {
    final chatId = canonicalChatHistoryId(_activeChatId);
    if (chatId.isEmpty || _loadingOlderActivityIds.contains(chatId)) {
      return;
    }
    final currentChat = _chatByIdAnyScope(chatId);
    final target =
        currentChat == null ? null : _messageWithOlderActivity(currentChat);
    final activity = target?.pagedActivity;
    final cursor = activity?.olderActivityCursor.trim() ?? '';
    if (currentChat == null ||
        target == null ||
        activity == null ||
        cursor.isEmpty) {
      return;
    }
    _setHomeState(() {
      _loadingOlderActivityIds.add(chatId);
      activity.loadingOlderActivity = true;
      activity.olderActivityError = '';
      _chatHydrationErrors.remove(chatId);
      _status = 'loading older activity';
    });
    try {
      final page = await _chatApi.fetchOlderChatActivity(
        chatId,
        cursor: cursor,
        cwd: _workspacePath,
      );
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        final beforeMaxScrollExtent = _scrollController.hasClients
            ? _scrollController.position.maxScrollExtent
            : 0.0;
        final beforePixels = _scrollController.hasClients
            ? _scrollController.position.pixels
            : 0.0;
        target.prependOlderPagedActivity(page);
        _loadingOlderActivityIds.remove(chatId);
        if (canonicalChatHistoryId(_activeChatId) == chatId) {
          _status = currentChat.busy ? currentChat.status : 'ready';
        }
        if (_scrollController.hasClients && page.items.isNotEmpty) {
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (!mounted || !_scrollController.hasClients) {
              return;
            }
            final position = _scrollController.position;
            final insertedExtent =
                position.maxScrollExtent - beforeMaxScrollExtent;
            if (insertedExtent <= 0) {
              return;
            }
            final targetPixels = (beforePixels + insertedExtent)
                .clamp(position.minScrollExtent, position.maxScrollExtent);
            _scrollController.jumpTo(targetPixels);
          });
        }
      });
      _queueNotification('activeConversation');
      _queueNotification('activeTurn', chat: currentChat);
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _loadingOlderActivityIds.remove(chatId);
        activity.loadingOlderActivity = false;
        activity.olderActivityError = error.toString();
        _status = 'load older activity failed';
      });
    }
  }

  Future<void> _loadEarlierMessagesForActiveChat() async {
    final chatId = canonicalChatHistoryId(_activeChatId);
    if (chatId.isEmpty ||
        _loadingEarlierMessageIds.contains(chatId) ||
        _hydratingChatIds.contains(chatId)) {
      return;
    }
    final currentChat = _chatByIdAnyScope(chatId);
    if (currentChat == null || !currentChat.hasMoreBefore) {
      return;
    }
    final loadStartedAt = DateTime.now();
    _setHomeState(() {
      _loadingEarlierMessageIds.add(chatId);
      _chatHydrationErrors.remove(chatId);
      _status = 'loading earlier messages';
    });
    try {
      final conversation = await _chatApi.fetchProjectChatConversation(
        chatId,
        cwd: _workspacePath,
        full: true,
      );
      if (!mounted) {
        return;
      }
      final detail = ConversationDetail.fromProjectConversation(
        conversation,
        workspacePath: _workspacePath,
        context: currentChat.context ?? freshChatRuntimeContext(_session),
      );
      detail.chat
        ..activeSkills = currentChat.activeSkills
        ..busy = currentChat.busy
        ..stopRequested = currentChat.stopRequested
        ..activeInput = currentChat.activeInput
        ..status = currentChat.busy ? currentChat.status : detail.chat.status
        ..queuedInputs = currentChat.queuedInputs
        ..activeTurnSubscription = currentChat.activeTurnSubscription
        ..activeTurnDone = currentChat.activeTurnDone
        ..activeAssistant = currentChat.activeAssistant
        ..AutoByTasteBootstrapped = currentChat.AutoByTasteBootstrapped ||
            detail.chat.AutoByTasteBootstrapped;
      detail.chat.replaceMessagesFromFeed(ConversationFeedPage.messages(
        conversationId: chatId,
        messages: detail.chat.messages,
        olderCursor: conversation.displayWindowFrom.toString(),
        hasOlder: detail.chat.hasMoreBefore,
      ));
      final retainedTextChars = detail.chat.messages.fold<int>(
        0,
        (total, message) => total + message.text.length,
      );
      _chatPerformanceProbe.recordHistoryHydration(
        chatId: chatId,
        messageCount: detail.chat.messages.length,
        retainedTextChars: retainedTextChars,
        duration: DateTime.now().difference(loadStartedAt),
      );
      _setHomeState(() {
        final wasActive = canonicalChatHistoryId(_activeChatId) == chatId;
        final existingIndex = _chats.indexWhere(
          (chat) => canonicalChatHistoryId(chat.id) == chatId,
        );
        if (existingIndex >= 0) {
          _chats[existingIndex] = detail.chat;
        } else {
          _chats.add(detail.chat);
        }
        _evictOldestInactiveChat();
        if (wasActive) {
          _conversationStore.hydrate(detail);
          _activeChatId = chatId;
          _status = detail.chat.busy ? detail.chat.status : 'ready';
        } else {
          _conversationStore.cacheHydratedDetail(detail);
        }
        _loadingEarlierMessageIds.remove(chatId);
      });
      _queueNotification('conversationSummaries');
      if (canonicalChatHistoryId(_activeChatId) == chatId) {
        _queueNotification('activeConversation');
      }
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _loadingEarlierMessageIds.remove(chatId);
        _chatHydrationErrors[chatId] = error.toString();
        _status = 'load earlier messages failed';
      });
    }
  }

  Future<void> _archiveProjectChatHistory(ProjectChatHistoryItem item) async {
    final chatId = canonicalChatHistoryId(item.chatId);
    if (chatId.isEmpty) {
      return;
    }
    final local = _chatById(chatId);
    if (item.running || local?.hasLiveWork == true) {
      _setHomeState(() {
        _status = 'chat is running';
      });
      return;
    }
    final confirmed = await _confirmChatHistoryAction(
      title: 'Archive chat?',
      message:
          'Hide "${item.title}" from this project chat history and keep it in archive storage.',
      action: 'Archive',
    );
    if (confirmed != true) {
      return;
    }
    final activeChatBeforeArchive = _activeChatId;
    _setHomeState(() {
      _status = 'archiving chat';
    });
    try {
      var archived = 0;
      if (!chatId.startsWith('local-')) {
        final result = await _chatApi.archiveProjectChatHistory(
          chatId,
          cwd: _workspacePath,
        );
        archived += result.archived;
      }
      _finishProjectChatHistoryArchive(
        chatId,
        archived,
        activeChatBeforeArchive: activeChatBeforeArchive,
      );
    } catch (error) {
      if (isArchiveFallbackError(error)) {
        try {
          final archived = await archiveLocalProjectChatHistoryFiles(
            workspacePath: _workspacePath,
            chatId: chatId,
          );
          if (!mounted) {
            return;
          }
          _finishProjectChatHistoryArchive(
            chatId,
            archived,
            activeChatBeforeArchive: activeChatBeforeArchive,
          );
          return;
        } catch (_) {}
      }
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'archive chat failed';
        _messages.add(ChatMessage.assistant('Archive chat failed: $error'));
      });
    }
  }

  Future<void> _archiveAllProjectChatHistory() async {
    final history = _projectChatHistory;
    if (history.isEmpty) {
      _setHomeState(() {
        _status = 'chat history empty';
      });
      return;
    }
    final runningCount = history.where((item) => item.running).length;
    final confirmed = await _confirmChatHistoryAction(
      title: 'Archive project chat history?',
      message: runningCount > 0
          ? 'Archive saved chat history for this project. $runningCount running chat${runningCount == 1 ? '' : 's'} will stay in the sidebar.'
          : 'Archive all saved chat history for this project. Archived chats are hidden from the sidebar but kept on disk.',
      action: 'Archive all',
    );
    if (confirmed != true) {
      return;
    }
    final archivedIds = history
        .where((item) => !item.running)
        .map((item) => item.chatId)
        .where((id) => id.trim().isNotEmpty)
        .toList();
    _setHomeState(() {
      _status = 'archiving history';
    });
    try {
      final result =
          await _chatApi.archiveAllProjectChatHistory(cwd: _workspacePath);
      _finishProjectChatHistoryArchiveAll(result.archived, archivedIds);
    } catch (error) {
      if (isArchiveFallbackError(error)) {
        try {
          final archived = await archiveLocalProjectChatHistoryFiles(
            workspacePath: _workspacePath,
          );
          if (!mounted) {
            return;
          }
          _finishProjectChatHistoryArchiveAll(archived, archivedIds);
          return;
        } catch (_) {}
      }
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _status = 'archive history failed';
        _messages.add(ChatMessage.assistant('Archive history failed: $error'));
      });
    }
  }

  void _finishProjectChatHistoryArchive(
    String chatId,
    int archived, {
    required String activeChatBeforeArchive,
  }) {
    _setHomeState(() {
      _markChatHistoryArchived(_workspacePath, [chatId]);
      final totalArchived = archived + _removeLocalChatHistoryById(chatId);
      final nextActiveChatId = projectArchiveNextActiveChatId(
        archivedChatId: chatId,
        activeChatBeforeArchive: activeChatBeforeArchive,
        activeChatStillExists: _chatById(activeChatBeforeArchive) != null,
      );
      if (nextActiveChatId == null) {
        _activateFreshChatAfterArchive();
      } else {
        _activeChatId = nextActiveChatId;
        _conversationStore.activeChatId = nextActiveChatId;
      }
      _setSavedChatHistoryForWorkspace(
        _workspacePath,
        _visibleSavedChatHistoryForWorkspace(
          _workspacePath,
          _savedChatHistoryForWorkspace(_workspacePath),
        ),
      );
      _workspaceTodos = const [];
      _status = totalArchived > 0 ? 'chat archived' : 'chat not found';
    });
    unawaited(_loadWorkspacePanels());
    unawaited(_refreshTodos());
    _focusNode.requestFocus();
  }

  void _finishProjectChatHistoryArchiveAll(
    int archived,
    Iterable<String> archivedIds,
  ) {
    _setHomeState(() {
      final activeChatBeforeArchive = _activeChatId;
      _markChatHistoryArchived(_workspacePath, archivedIds);
      final totalArchived =
          archived + _removeLocalChatHistoryForActiveWorkspace();
      _setSavedChatHistoryForWorkspace(
        _workspacePath,
        _visibleSavedChatHistoryForWorkspace(
          _workspacePath,
          _savedChatHistoryForWorkspace(_workspacePath),
        ),
      );
      if (_chatById(activeChatBeforeArchive) == null) {
        _activateFreshChatAfterArchive();
      }
      _workspaceTodos = const [];
      _status =
          totalArchived > 0 ? 'chat history archived' : 'chat history empty';
    });
    unawaited(_loadWorkspacePanels());
    unawaited(_refreshTodos());
    _focusNode.requestFocus();
  }

  Future<bool?> _confirmChatHistoryAction({
    required String title,
    required String message,
    required String action,
    bool destructive = false,
  }) {
    return showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: context.tcPalette.surface,
        title: Text(title, style: TextStyle(color: context.tcPalette.text)),
        content:
            Text(message, style: TextStyle(color: context.tcPalette.muted)),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            style: destructive
                ? FilledButton.styleFrom(backgroundColor: tcRed)
                : null,
            onPressed: () => Navigator.of(context).pop(true),
            child: Text(action),
          ),
        ],
      ),
    );
  }

  int _removeLocalChatHistoryById(String chatId) {
    final target = canonicalChatHistoryId(chatId);
    var removed = 0;
    final removedChats = <ChatConversation>[];
    _chats.removeWhere((chat) {
      if (canonicalChatHistoryId(chat.id) != target ||
          !_chatBelongsToActiveWorkspace(chat) ||
          chat.hasLiveWork) {
        return false;
      }
      removed++;
      removedChats.add(chat);
      return true;
    });
    for (final chat in removedChats) {
      _conversationStore.remove(chat.id);
      unawaited(deleteTemporaryChatAttachmentsForChat(chat));
    }
    return removed;
  }

  int _removeLocalChatHistoryForActiveWorkspace() {
    var removed = 0;
    final removedChats = <ChatConversation>[];
    _chats.removeWhere((chat) {
      if (!_chatBelongsToActiveWorkspace(chat) ||
          chat.hasLiveWork ||
          chat.isReusableEmptyChat) {
        return false;
      }
      removed++;
      removedChats.add(chat);
      return true;
    });
    for (final chat in removedChats) {
      _conversationStore.remove(chat.id);
      unawaited(deleteTemporaryChatAttachmentsForChat(chat));
    }
    return removed;
  }

  void _markChatHistoryArchived(String workspacePath, Iterable<String> ids) {
    final workspace = normalizeWorkspacePath(workspacePath);
    if (workspace.isEmpty) {
      return;
    }
    final archived = _archivedChatHistoryIds.putIfAbsent(
      workspace,
      () => <String>{},
    );
    for (final id in ids) {
      final canonical = canonicalChatHistoryId(id);
      if (canonical.isNotEmpty) {
        archived.add(canonical);
      }
    }
  }

  Set<String> _archivedChatHistoryIdsForWorkspace(String workspacePath) {
    return _archivedChatHistoryIds[normalizeWorkspacePath(workspacePath)] ??
        const <String>{};
  }

  List<ProjectChatHistoryItem> _visibleSavedChatHistoryForWorkspace(
    String workspacePath,
    Iterable<ProjectChatHistoryItem> history,
  ) {
    return filterArchivedChatHistory(
      history,
      _archivedChatHistoryIdsForWorkspace(workspacePath),
    );
  }

  List<ProjectChatHistoryItem> _savedChatHistoryForWorkspace(
    String workspacePath,
  ) {
    return _chatHistoryByWorkspace[normalizeWorkspacePath(workspacePath)] ??
        const [];
  }

  void _activateFreshChatAfterArchive() {
    final reusable = findReusableEmptyChatForWorkspace(_chats, _workspacePath);
    if (reusable != null) {
      _removeDuplicateEmptyChats(reusable);
      reusable.context = freshChatRuntimeContext(_session);
      _activeChatId = reusable.id;
      _conversationStore.activateHydrated(reusable);
      return;
    }
    _createFreshLocalChat(activate: true);
  }

  String get _activeChatTitle {
    return _activeChat.resolvedTitle;
  }

  List<ProjectChatHistoryItem> _projectChatHistoryForWorkspace(
    String workspacePath,
  ) {
    final workspace = normalizeWorkspacePath(workspacePath);
    final localById = <String, ProjectChatHistoryItem>{};
    for (final summary in _conversationStore.summaries.values) {
      if (!sameWorkspacePath(summary.workspacePath, workspace)) {
        continue;
      }
      if (summary.messageCount == 0 &&
          !summary.running &&
          canonicalChatHistoryId(summary.chatId) !=
              canonicalChatHistoryId(_conversationStore.activeChatId)) {
        continue;
      }
      final item = ProjectChatHistoryItem.fromSummary(summary);
      localById[canonicalChatHistoryId(item.chatId)] = item;
    }
    // Keep in-memory project chat drafts visible in the sidebar even before
    // their first prompt creates durable backend history. Previously the list
    // was derived only from summaries, and empty chats were retained there only
    // while active; switching away made a newly-created chat row disappear.
    for (final chat in _chats) {
      if (!sameWorkspacePath(chat.workspacePath, workspace)) {
        continue;
      }
      final item = ProjectChatHistoryItem.fromChat(
        chat,
        active: _chatIsActive(chat),
      );
      final chatId = canonicalChatHistoryId(item.chatId);
      final existing = localById[chatId];
      localById[chatId] = existing == null
          ? item
          : mergeProjectChatHistoryItemPreservingOrder(
              existing: existing,
              replacement: item,
            );
    }
    return mergeProjectChatHistory(
      local: localById.values,
      saved: _savedChatHistoryForWorkspace(workspace),
      archivedIds: _archivedChatHistoryIdsForWorkspace(workspace),
    );
  }

  List<ProjectChatHistoryItem> get _projectChatHistory {
    return _projectChatHistoryForWorkspace(_workspacePath);
  }

  String get _projectName {
    if (normalizeWorkspacePath(_activeChat.workspacePath).isEmpty) {
      return 'No workspace';
    }
    final activeProject = _activeSidebarProject;
    if (activeProject.name.trim().isNotEmpty) {
      return activeProject.name.trim();
    }
    return projectNameFromPath(_workspacePath, fallback: 'taste-code');
  }

  List<ProjectChatHistoryItem> get _standaloneChatHistory {
    final byId = <String, ProjectChatHistoryItem>{};
    for (final summary in _conversationStore.summaries.values) {
      final workspacePath = normalizeWorkspacePath(summary.workspacePath);
      if (workspacePath.isNotEmpty &&
          !_isStandaloneChatWorkspacePath(workspacePath)) {
        continue;
      }
      if (!summary.active && summary.messageCount == 0 && !summary.running) {
        continue;
      }
      final item = ProjectChatHistoryItem.fromSummary(summary);
      byId[canonicalChatHistoryId(item.chatId)] = item;
    }
    for (final chat in _chats) {
      final workspacePath = normalizeWorkspacePath(chat.workspacePath);
      if (workspacePath.isNotEmpty &&
          !_isStandaloneChatWorkspacePath(workspacePath)) {
        continue;
      }
      if (!chat.isReusableEmptyChat || _chatIsActive(chat)) {
        final item = ProjectChatHistoryItem.fromChat(
          chat,
          active: _chatIsActive(chat),
        );
        final chatId = canonicalChatHistoryId(item.chatId);
        final existing = byId[chatId];
        byId[chatId] = existing == null
            ? item
            : mergeProjectChatHistoryItemPreservingOrder(
                existing: existing,
                replacement: item,
              );
      }
    }
    return sortProjectChatHistoryByCreatedDesc(byId.values);
  }

  SidebarProject get _activeSidebarProject {
    final path = _workspacePath;
    for (final project in _extraProjects) {
      if (sameWorkspacePath(project.path, path)) {
        return SidebarProject(
          name: project.name,
          path: normalizeWorkspacePath(project.path),
          active: true,
          runtime: sameWorkspacePath(project.path, _runtimeWorkspacePath),
        );
      }
    }
    final rootName = _projectRoot?.name.trim() ?? '';
    return SidebarProject(
      name: rootName.isEmpty
          ? projectNameFromPath(path, fallback: 'taste-code')
          : rootName,
      path: path,
      active: true,
      runtime: sameWorkspacePath(path, _runtimeWorkspacePath),
    );
  }

  List<SidebarProject> get _sidebarProjects {
    return mergeSidebarProjects(
      runtimeWorkspacePath: _runtimeWorkspacePath,
      activeWorkspacePath: _workspacePath,
      savedProjects: _extraProjects,
    );
  }

  List<TodoListItem> get _visibleTodos {
    return mergeTodoLists(_workspaceTodos, _currentTurnTodos);
  }

  List<TodoListItem> get _currentTurnTodos {
    final tools = _toolFeed.isNotEmpty
        ? _toolFeed.toList()
        : (_activeAssistant?.tools.values.toList() ??
            (_messages.isNotEmpty
                ? _messages.last.tools.values.toList()
                : <RuntimeTool>[]));
    return extractTodoListItems(tools);
  }

  List<TodoListItem> get _activeTodoPopupTodos {
    return activeTodoPopupTodos(
      _currentTurnTodos,
      turnActive: _busy && (_activeAssistant?.turnDone == false),
    );
  }

  TurnToolSummary? get _latestTurnChangeSummary {
    return latestTurnChangeSummary(
      _activeChat.messages,
      workspacePath: _activeChat.workspacePath,
    );
  }

  TurnToolSummary? get _composerTurnChangeSummary {
    if (_busy && _activeAssistant == null) {
      return null;
    }
    final message = _activeAssistant ?? _latestAssistantMessage;
    if (message == null) {
      return null;
    }
    final summary = message.turnSummary ??
        (message.tools.isEmpty
            ? null
            : buildTurnToolSummary(
                message.tools.values.toList(),
                workspacePath: _activeChat.workspacePath,
              ));
    if ((summary?.hasChanges ?? false) &&
        !_messageShowsTurnActivitySummary(message, summary)) {
      return summary;
    }
    return null;
  }

  bool _messageShowsTurnActivitySummary(
    ChatMessage message,
    TurnToolSummary? summary,
  ) {
    if (message.displayElements.any(
      (element) => element.kind == ConversationElementKind.tool,
    )) {
      return true;
    }
    return message.turnDone && (summary?.hasChanges ?? false);
  }

  ChatMessage? get _latestAssistantMessage {
    for (final message in _activeChat.messages.reversed) {
      if (message.role == MessageRole.assistant) {
        return message;
      }
    }
    return null;
  }

  TurnChangeSummaryControls? get _latestTurnChangeControls {
    final message = _latestAssistantMessage;
    if (message == null) {
      return null;
    }
    return _turnChangeControlsForMessage(message);
  }

  TurnChangeSummaryControls? _turnChangeControlsForMessage(
    ChatMessage message,
  ) {
    if (_activeChat.busy) {
      return null;
    }
    if (!identical(message, _latestAssistantMessage)) {
      return null;
    }
    if (!message.turnDone) {
      return null;
    }
    final summary = message.turnSummary ??
        (message.tools.isEmpty
            ? null
            : buildTurnToolSummary(
                message.tools.values.toList(),
                workspacePath: _activeChat.workspacePath,
              ));
    if (!(summary?.hasChanges ?? false)) {
      return null;
    }
    final patch = buildTurnPatchForApply(
      summary: summary,
      tools: message.tools.values.toList(),
      workspacePath: _activeChat.workspacePath,
    );
    if (patch.trim().isEmpty) {
      return null;
    }
    return TurnChangeSummaryControls(
      reverted: message.turnChangesReverted,
      busy: message.turnChangeActionRunning,
      error: message.turnChangeActionError,
      onPressed: () => unawaited(_toggleTurnChangePatch(message)),
    );
  }
}
