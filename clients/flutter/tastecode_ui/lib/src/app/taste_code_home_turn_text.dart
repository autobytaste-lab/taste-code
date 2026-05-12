// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeTurnText on _TasteCodeHomeState {
  void _queueAssistantText(ChatConversation chat, String text) {
    if (text.isEmpty) {
      return;
    }
    if (!_chatIsActive(chat)) {
      _appendInactiveAssistantText(chat, text);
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
      const Duration(milliseconds: 64),
      _flushPendingAssistantText,
    );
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
      final target = _chatById(entry.key);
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
        );
      }
      _notifyActiveConversationChanged();
    }
    if (shouldScrollActive) {
      _scrollToBottom(immediate: true);
    }
    if (_pendingAssistantText.isNotEmpty) {
      _scheduleAssistantTextFlush();
    }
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
    final assistant = ChatMessage.assistant('', turnDone: !chat.busy);
    chat.activeAssistant = assistant;
    chat.messages.add(assistant);
    return assistant;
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

  void _scrollToBottomIfActive(
    ChatConversation chat, {
    bool immediate = false,
  }) {
    if (chat.id == _activeChatId) {
      _scrollToBottom(immediate: immediate);
    }
  }

  void _scrollToBottom({bool immediate = false}) {
    final scheduledAlready = _scrollToBottomScheduled;
    _chatPerformanceProbe.recordScrollToBottom(
      immediate: immediate,
      scheduledAlready: scheduledAlready,
    );
    if (scheduledAlready) {
      return;
    }
    _scrollToBottomScheduled = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _scrollToBottomScheduled = false;
      if (!mounted) {
        return;
      }
      if (!_scrollController.hasClients) {
        return;
      }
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
