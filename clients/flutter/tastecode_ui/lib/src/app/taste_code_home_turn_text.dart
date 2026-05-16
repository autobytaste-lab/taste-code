// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeTurnText on _TasteCodeHomeState {
  void _queueAssistantText(ChatConversation chat, String text) {
    if (text.isEmpty) {
      return;
    }
    final active = _chatIsActive(chat);
    _chatPerformanceProbe.recordChatEvent(
      chatId: chat.id,
      active: active,
      eventType: 'text',
    );
    if (!active) {
      _appendInactiveAssistantText(chat, text);
      _chatPerformanceProbe.recordStreamTextFlush(
        _chatPerformanceSnapshotFor(chat),
        active: false,
        chatId: chat.id,
      );
      return;
    }
    final buffer = _pendingAssistantText.putIfAbsent(
      chat.id,
      () => StringBuffer(),
    );
    buffer.write(text);
    _scheduleAssistantTextFlush();
  }

  void _scheduleAssistantTextFlush() {
    _streamTextFlushTimer ??= Timer(
      _assistantTextFlushDelay(),
      _flushPendingAssistantText,
    );
  }

  ChatConversation? get _activeStreamingChatForPerformance {
    final id = _activeChatId;
    if (id.isEmpty) {
      return null;
    }
    return _chatByIdAnyScope(id);
  }

  Duration _assistantTextFlushDelay() {
    final activeChat = _activeStreamingChatForPerformance;
    if (activeChat == null) {
      return const Duration(milliseconds: 80);
    }
    final decision = _chatPerformanceGovernor.evaluate(
      _chatPerformanceSnapshotFor(activeChat),
      eventKind: ChatPerformanceEventKind.text,
      chatActive: true,
      userNearBottom: _isScrollNearBottom(),
    );
    return decision.streamFlushDelay;
  }

  void _flushPendingAssistantText({ChatConversation? chat}) {
    if (_pendingAssistantText.isEmpty) {
      _streamTextFlushTimer?.cancel();
      _streamTextFlushTimer = null;
      return;
    }
    _streamTextFlushTimer?.cancel();
    _streamTextFlushTimer = null;
    final targetChatID = chat?.id;
    final entries = <MapEntry<String, String>>[];
    for (final entry in _pendingAssistantText.entries.toList()) {
      if (targetChatID != null && entry.key != targetChatID) {
        continue;
      }
      final text = entry.value.toString();
      if (text.isNotEmpty) {
        entries.add(MapEntry(entry.key, text));
      }
      _pendingAssistantText.remove(entry.key);
    }
    if (entries.isEmpty) {
      if (_pendingAssistantText.isNotEmpty) {
        _scheduleAssistantTextFlush();
      }
      return;
    }
    if (!mounted) {
      return;
    }
    var shouldScrollActive = false;
    final activeEntries = <MapEntry<ChatConversation, String>>[];
    for (final entry in entries) {
      final target = _chatByIdAnyScope(entry.key);
      if (target == null) {
        continue;
      }
      if (_chatIsActive(target)) {
        activeEntries.add(MapEntry(target, entry.value));
      } else {
        _appendInactiveAssistantText(target, entry.value);
      }
    }
    if (activeEntries.isNotEmpty) {
      for (final entry in activeEntries) {
        _ensureAssistantForChat(entry.key).appendText(entry.value);
        shouldScrollActive = true;
      }
      for (final entry in activeEntries) {
        _applyActiveAssistantTextToSummary(entry.key, entry.value);
      }
      if (activeEntries.isNotEmpty) {
        _chatPerformanceProbe.recordStreamTextFlush(
          _chatPerformanceSnapshotFor(activeEntries.last.key),
          active: true,
          chatId: activeEntries.last.key.id,
        );
      }
      _notifyActiveConversationChanged();
    }
    if (shouldScrollActive) {
      _scrollToBottomForStreamingOutput();
    }
    if (_pendingAssistantText.isNotEmpty) {
      _scheduleAssistantTextFlush();
    }
  }

  void _flushPendingAssistantTextForTerminal(ChatConversation chat) {
    if (!_pendingAssistantText.containsKey(chat.id)) {
      return;
    }
    _flushPendingAssistantText(chat: chat);
  }

  Future<void> _answerAsk(RuntimeAsk ask, String answer) async {
    final trimmed = answer.trim();
    if (trimmed.isEmpty || ask.answered) {
      return;
    }
    _setHomeState(() {
      _status = 'answering';
    });
    try {
      await _api.answerAsk(ask.id, trimmed);
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        ask.answer = trimmed;
        ask.answered = true;
        _status = _busy ? 'running' : 'ready';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        ask.error = error.toString();
        _status = 'answer failed';
      });
    }
  }

  ChatMessage _ensureAssistantForChat(ChatConversation chat) {
    if (chat.activeAssistant != null) {
      return chat.activeAssistant!;
    }
    if (chat.busy) {
      for (final message in chat.messages.reversed) {
        if (message.role == MessageRole.assistant && !message.turnDone) {
          chat.activeAssistant = message;
          return message;
        }
      }
    }
    final assistant = ChatMessage.assistant(
      '',
      turnDone: !chat.busy,
      conversationDisplayMode: _currentConversationDisplayMode(),
    );
    chat.activeAssistant = assistant;
    chat.messages.add(assistant);
    return assistant;
  }

  ConversationDisplayMode _currentConversationDisplayMode() {
    return resolveConversationDisplayMode(
      activeProviderChoice(_providerChoices, _session),
      session: _session,
    );
  }

  void _updateChatWorkforceStatus(
    ChatConversation chat,
    RuntimeWorkforce workforce,
  ) {
    if (chat.status == 'error' || chat.status == 'stopped') {
      return;
    }
    final count = workforce.totalAgents;
    if (count <= 0) {
      return;
    }
    if (workforce.failedAgents > 0) {
      chat.status = 'workforce ${workforce.failedAgents}/$count failed';
      return;
    }
    chat.status = workforce.hasActiveAgents
        ? 'workforce $count active'
        : 'workforce $count done';
  }

  void _upsertToolFeedForChat(ChatConversation chat, RuntimeTool tool) {
    final index = chat.toolFeed.indexWhere((item) => item.key == tool.key);
    if (index >= 0) {
      chat.toolFeed[index] = mergeRuntimeTool(chat.toolFeed[index], tool);
      return;
    }
    chat.toolFeed.insert(0, tool);
    if (chat.toolFeed.length > 30) {
      chat.toolFeed.removeLast();
    }
  }

  void _finishRunningToolsForChat(ChatConversation chat) {
    chat.activeAssistant?.finishRunningTools();
    for (var i = 0; i < chat.toolFeed.length; i += 1) {
      final tool = chat.toolFeed[i];
      if (tool.running) {
        chat.toolFeed[i] = tool.copyWith(running: false);
      }
    }
  }

  void _markTurnDoneForChat(ChatConversation chat, {DateTime? at}) {
    chat.activeAssistant?.markTurnDone(at);
    _finishRunningToolsForChat(chat);
  }

  void _scrollToBottomIfActive(
    ChatConversation chat, {
    bool immediate = false,
  }) {
    if (chat.id == _activeChatId) {
      _scrollToBottom(immediate: immediate);
    }
  }

  void _scrollToBottomForStreamingOutput() {
    final activeChat = _activeStreamingChatForPerformance;
    if (activeChat == null) {
      return;
    }
    final nearBottom = _isScrollNearBottom();
    final decision = _chatPerformanceGovernor.evaluate(
      _chatPerformanceSnapshotFor(activeChat),
      eventKind: ChatPerformanceEventKind.text,
      chatActive: true,
      userNearBottom: nearBottom,
    );
    switch (decision.scrollAction) {
      case ChatPerformanceScrollAction.followNow:
        _scrollToBottom(immediate: true);
        return;
      case ChatPerformanceScrollAction.coalesce:
        _scrollToBottom(immediate: false);
        return;
      case ChatPerformanceScrollAction.none:
        _chatPerformanceProbe.recordScrollToBottom(
          immediate: false,
          scheduledAlready: true,
          throttled: true,
        );
        return;
    }
  }

  void _scrollToBottom({bool immediate = false}) {
    final scheduledAlready = _scrollToBottomScheduled ||
        _scrollToBottomThrottleTimer?.isActive == true;
    _chatPerformanceProbe.recordScrollToBottom(
      immediate: immediate,
      scheduledAlready: scheduledAlready,
      throttled: scheduledAlready,
    );
    if (!_scrollController.hasClients) {
      return;
    }
    if (immediate && !_isScrollNearBottom()) {
      return;
    }
    _pendingScrollToBottomImmediate =
        _pendingScrollToBottomImmediate || immediate;
    final now = DateTime.now();
    final last = _lastScrollToBottomAt;
    final elapsed = last == null ? null : now.difference(last);
    const minInterval = Duration(milliseconds: 160);
    if (elapsed == null || elapsed >= minInterval) {
      _performScrollToBottom();
      return;
    }
    _scrollToBottomThrottleTimer ??= Timer(minInterval - elapsed, () {
      _scrollToBottomThrottleTimer = null;
      _performScrollToBottom();
    });
  }

  bool _isScrollNearBottom() {
    if (!_scrollController.hasClients) {
      return false;
    }
    final position = _scrollController.position;
    final distanceFromBottom = position.maxScrollExtent - position.pixels;
    return distanceFromBottom <= 220;
  }

  void _performScrollToBottom() {
    if (_scrollToBottomScheduled) {
      return;
    }
    _scrollToBottomScheduled = true;
    final immediate = _pendingScrollToBottomImmediate;
    _pendingScrollToBottomImmediate = false;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _scrollToBottomScheduled = false;
      if (!mounted) {
        return;
      }
      if (!_scrollController.hasClients) {
        return;
      }
      _lastScrollToBottomAt = DateTime.now();
      final target = _scrollController.position.maxScrollExtent;
      if (immediate) {
        _scrollController.jumpTo(target);
        return;
      }
      _scrollController.animateTo(
        target,
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOut,
      );
    });
  }
}
